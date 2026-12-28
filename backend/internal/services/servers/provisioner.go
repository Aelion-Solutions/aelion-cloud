package servers

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type Provisioner interface {
	StartProvision(ctx context.Context, serverID string, seedTemplateID *string) error
}

type NoopProvisioner struct{}

func (NoopProvisioner) StartProvision(context.Context, string, *string) error {
	return nil
}

type AeroInjector interface {
	ProvisionEnvironment(ctx context.Context, serverID string) map[string]string
	EnsureRuntimeConfig(ctx context.Context, serverID string) error
}

// ModuleSyncer sends a server's module list to its node before it starts. It is a
// no-op for servers without a list.
type ModuleSyncer interface {
	SyncBeforeStart(ctx context.Context, serverID string) error
}

// syncModulesBeforeStart never blocks a start: the node keeps the last list it got.
func syncModulesBeforeStart(ctx context.Context, syncer ModuleSyncer, log *slog.Logger, serverID string) {
	if syncer == nil {
		return
	}
	if err := syncer.SyncBeforeStart(ctx, serverID); err != nil {
		log.Warn("Module sync before start failed", "source", "server", "serverId", serverID, "error", err)
	}
}

type PluginInstaller interface {
	InstallAllOnDaemon(ctx context.Context, serverID string) error
}

type NopPluginInstaller struct{}

func (NopPluginInstaller) InstallAllOnDaemon(context.Context, string) error { return nil }

type GroupScalerTrigger interface {
	TriggerOnNodeConnect()
	TriggerForGroup(groupID, reason string)
}

type EphemeralPurgeLifecycle interface {
	ScheduleEphemeralPurge(nodeID string)
	CancelEphemeralPurge(nodeID string)
}

type OfflineEphemeralPurger interface {
	PurgeOfflineEphemeral(ctx context.Context, connectedNodeIDs []string) error
}

type NodeTemplateReconciler interface {
	ReconcileNodeTemplates(ctx context.Context, nodeID string)
}

type NopAeroInjector struct{}

func (NopAeroInjector) ProvisionEnvironment(context.Context, string) map[string]string { return nil }
func (NopAeroInjector) EnsureRuntimeConfig(context.Context, string) error              { return nil }

type DaemonProvisioner struct {
	q          *db.Queries
	nodes      *nodes.Manager
	aero       AeroInjector
	forwarding ChildProxyForwardingResolver
	log        *slog.Logger
}

type ChildProxyForwardingResolver interface {
	ResolveForChild(ctx context.Context, childServerID string) (ProxyForwardingOptions, bool, error)
}

type NopChildProxyForwardingResolver struct{}

func (NopChildProxyForwardingResolver) ResolveForChild(context.Context, string) (ProxyForwardingOptions, bool, error) {
	return ProxyForwardingOptions{}, false, nil
}

func NewDaemonProvisioner(q *db.Queries, nodeManager *nodes.Manager, aero AeroInjector, forwarding ChildProxyForwardingResolver) *DaemonProvisioner {
	if aero == nil {
		aero = NopAeroInjector{}
	}
	if forwarding == nil {
		forwarding = NopChildProxyForwardingResolver{}
	}
	return &DaemonProvisioner{q: q, nodes: nodeManager, aero: aero, forwarding: forwarding, log: applog.With("server")}
}

var _ Provisioner = (*DaemonProvisioner)(nil)

func (p *DaemonProvisioner) buildProvisionRequest(ctx context.Context, server db.Server, seedTemplateID *string) *services.ProvisionServerRequest {
	environment := common.StringMapFromJSON(server.Environment)
	if extra := p.aero.ProvisionEnvironment(ctx, server.ID); extra != nil {
		for k, v := range extra {
			environment[k] = v
		}
	}

	javaPath := "java"
	if server.JavaPath != nil && *server.JavaPath != "" {
		javaPath = *server.JavaPath
	}

	templateID := server.TemplateID
	if seedTemplateID != nil && *seedTemplateID != "" {
		templateID = seedTemplateID
	}

	var groupName *string
	if server.GroupID != nil && *server.GroupID != "" && p.q != nil {
		if withGroup, err := p.q.GetServerByIDWithGroup(ctx, server.ID); err == nil && withGroup.GroupName != nil {
			name := strings.TrimSpace(*withGroup.GroupName)
			if name != "" {
				groupName = &name
			}
		}
	}

	req := &services.ProvisionServerRequest{
		ServerId:       server.ID,
		Name:           server.Name,
		Software:       mappers.ServerSoftwareFromDb(string(server.Software)),
		Version:        server.Version,
		Memory:         server.Memory,
		Port:           server.Port,
		TemplateId:     templateID,
		Environment:    environment,
		MaxPlayers:     &server.MaxPlayers,
		ManagementType: mappers.ServerManagementTypeFromDb(string(server.ManagementType)),
		CustomJarUrl:   server.CustomJarUrl,
		AutoStart:      server.AutoStart,
		JavaPath:       javaPath,
		JvmArgs:        common.StringsFromJSON(server.JvmArgs),
		ServerArgs:     common.StringsFromJSON(server.ServerArgs),
		RestartOnCrash: server.RestartOnCrash,
		MaxRestarts:    server.MaxRestarts,
		ProxyMode:      server.ProxyMode,
		GroupName:      groupName,
	}
	if p.forwarding != nil {
		if opts, ok, err := p.forwarding.ResolveForChild(ctx, server.ID); err != nil {
			p.log.Warn("Failed to resolve proxy forwarding for provision", "serverId", server.ID, "error", err)
		} else if ok {
			req.ProxyMode = true
			if opts.LegacyBungee {
				req.LegacyBungee = true
			}
			if secret := strings.TrimSpace(opts.ForwardingSecret); secret != "" {
				req.ForwardingSecret = &secret
			}
		}
	}
	return req
}

func (p *DaemonProvisioner) rollback(ctx context.Context, server db.Server, reason string) {
	if len(reason) > 2000 {
		reason = reason[:2000]
	}

	if err := p.nodes.SyncAllocatedResourcesFromServers(ctx, server.NodeID, server.ID); err != nil {
		p.log.Error("Failed to rollback server reservation:", "source", "server", "serverId", server.ID, "nodeId", server.NodeID, "reason", reason, "error", err)
	}
	if err := p.q.SetServerErrorStatus(ctx, db.SetServerErrorStatusParams{ID: server.ID, LastError: &reason}); err != nil {
		p.log.Error("Failed to rollback server reservation:", "source", "server", "serverId", server.ID, "nodeId", server.NodeID, "reason", reason, "error", err)
		return
	}

	p.log.Warn("Server reservation rolled back", "source", "server", "serverId", server.ID, "nodeId", server.NodeID, "reason", reason)
}

func (p *DaemonProvisioner) StartProvision(ctx context.Context, serverID string, seedTemplateID *string) error {
	server, err := p.q.GetServerByID(ctx, serverID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	req := p.buildProvisionRequest(ctx, server, seedTemplateID)

	p.log.Info("Triggering server provisioning on node", "source", "server", "nodeId", server.NodeID, "serverId", server.ID)

	result := p.nodes.RequestNodeControl(ctx, server.NodeID, controls.ProvisionServerFromRequest(req), 0, false)
	if result == nil {
		const reason = "provisioning rejected: daemon did not accept the action"
		p.rollback(ctx, server, reason)
		return errors.New(reason)
	}
	if !result.Success {
		reason := result.Error
		if reason == "" {
			reason = "daemon rejected request"
		}
		p.rollback(ctx, server, "provisioning rejected: "+reason)
		return errors.New("provisioning rejected: " + reason)
	}

	p.log.Info("Server provisioning request accepted", "source", "server", "serverId", server.ID, "nodeId", server.NodeID)
	return nil
}
