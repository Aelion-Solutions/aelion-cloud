package servers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type ProxyModeService struct {
	q     *db.Queries
	nodes *nodes.Manager
	mods  ModuleSyncer
	pub   events.Publisher
	log   *slog.Logger
}

// SetModuleSyncer wires the module list check before the start after a proxy mode change.
func (s *ProxyModeService) SetModuleSyncer(m ModuleSyncer) { s.mods = m }

func NewProxyModeService(q *db.Queries, nodeManager *nodes.Manager, pub events.Publisher) *ProxyModeService {
	if pub == nil {
		pub = events.NopPublisher{}
	}
	return &ProxyModeService{
		q:     q,
		nodes: nodeManager,
		pub:   pub,
		log:   applog.With("proxy-mode"),
	}
}

func (s *ProxyModeService) ResolveProxyForwardingOptions(ctx context.Context, proxyServerID string) (ProxyForwardingOptions, error) {
	proxy, err := s.q.GetServerByID(ctx, proxyServerID)
	if err != nil {
		return ProxyForwardingOptions{}, fmt.Errorf("group's assigned proxy no longer exists (%s)", proxyServerID)
	}
	software := mappers.ServerSoftwareFromDb(string(proxy.Software))
	if software == types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD {
		return ProxyForwardingOptions{LegacyBungee: true}, nil
	}
	secret, err := s.ensureProxyForwardingSecret(ctx, proxy.ID, proxy.NodeID, string(proxy.Software))
	if err != nil {
		return ProxyForwardingOptions{}, err
	}
	if strings.TrimSpace(secret) == "" {
		return ProxyForwardingOptions{}, fmt.Errorf("velocity forwarding secret missing from proxy %q", proxy.Name)
	}
	return ProxyForwardingOptions{ForwardingSecret: secret, VelocityOnlineMode: true}, nil
}

func (s *ProxyModeService) ensureProxyForwardingSecret(ctx context.Context, proxyServerID, nodeID, software string) (string, error) {
	if mappers.ServerSoftwareFromDb(software) != types.ServerSoftware_SERVER_SOFTWARE_VELOCITY {
		return "", nil
	}
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.EnsureVelocityForwarding(proxyServerID), 30*time.Second, true)
	if result == nil {
		return "", errProxyNodeOffline
	}
	if !result.Success {
		msg := result.Error
		if msg == "" {
			msg = "Failed to enable Velocity forwarding"
		}
		return "", errors.New(msg)
	}
	var body struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(result.Data, &body); err != nil {
		return "", errors.New("velocity forwarding secret missing from daemon response")
	}
	secret := strings.TrimSpace(body.Secret)
	if secret == "" {
		return "", errors.New("velocity forwarding secret missing from daemon response")
	}
	return secret, nil
}

func (s *ProxyModeService) Enable(ctx context.Context, childServerID, proxyServerID string) error {
	opts, err := s.ResolveProxyForwardingOptions(ctx, proxyServerID)
	if err != nil {
		return err
	}
	if svcErr := s.enableProxyModeOnServer(ctx, childServerID, opts); svcErr != nil {
		if isMissingProxyConfigFiles(svcErr) {
			s.log.Info("Deferring proxyMode file config until server files exist",
				"childServerId", childServerID, "proxyServerId", proxyServerID, "error", svcErr)
			return nil
		}
		s.log.Warn("Failed to enable proxyMode after attach", "childServerId", childServerID, "proxyServerId", proxyServerID, "error", svcErr)
		return svcErr
	}
	return nil
}

func isMissingProxyConfigFiles(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "server.properties") ||
		strings.Contains(msg, "cannot find the file") ||
		strings.Contains(msg, "no such file") ||
		strings.Contains(msg, "the system cannot find")
}

func (s *ProxyModeService) ResolveForChild(ctx context.Context, childServerID string) (ProxyForwardingOptions, bool, error) {
	parents, err := s.q.ListParentsOfServer(ctx, childServerID)
	if err != nil {
		return ProxyForwardingOptions{}, false, err
	}
	if len(parents) == 0 {
		return ProxyForwardingOptions{}, false, nil
	}
	opts, err := s.ResolveProxyForwardingOptions(ctx, parents[0].ParentID)
	if err != nil {
		return ProxyForwardingOptions{}, false, err
	}
	return opts, true, nil
}

func (s *ProxyModeService) EnsureChildForwarding(ctx context.Context, childServerID string) error {
	parents, err := s.q.ListParentsOfServer(ctx, childServerID)
	if err != nil {
		return err
	}
	var firstErr error
	for _, parent := range parents {
		if err := s.Enable(ctx, childServerID, parent.ParentID); err != nil {
			s.log.Warn("Failed to ensure proxy forwarding after provision", "childServerId", childServerID, "proxyServerId", parent.ParentID, "error", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (s *ProxyModeService) Disable(ctx context.Context, childServerID string) error {
	if svcErr := s.disableProxyModeOnServer(ctx, childServerID); svcErr != nil {
		s.log.Warn("Failed to disable proxyMode after detach", "childServerId", childServerID, "error", svcErr)
		return svcErr
	}
	return nil
}

func (s *ProxyModeService) enableProxyModeOnServer(ctx context.Context, serverID string, opts ProxyForwardingOptions) error {
	server, err := s.loadProxyConfigServer(ctx, serverID)
	if err != nil {
		if errors.Is(err, errUnsupportedProxySoftware) {
			return nil
		}
		return err
	}
	live := ComputeLiveStatus(server, s.nodes)
	needsRestart := live == types.ServerStatus_SERVER_STATUS_RUNNING

	if server.ProxyMode && needsRestart {
		if NeedsForwardingConfig(opts) {
			return s.applyProxyModeEnable(ctx, server, true, opts)
		}
		if err := SyncServerProxyModeFile(ctx, s.nodes, server.ID, server.NodeID, string(server.Software), true); err != nil {
			return err
		}
		s.publishProxyModeSnapshot(server.ID)
		return nil
	}

	if server.ProxyMode && !needsRestart && !NeedsForwardingConfig(opts) {
		return SyncServerProxyModeFile(ctx, s.nodes, server.ID, server.NodeID, string(server.Software), true)
	}

	return s.applyProxyModeEnable(ctx, server, needsRestart, opts)
}

func (s *ProxyModeService) disableProxyModeOnServer(ctx context.Context, serverID string) error {
	server, err := s.loadProxyConfigServer(ctx, serverID)
	if err != nil {
		if errors.Is(err, errUnsupportedProxySoftware) {
			return nil
		}
		return err
	}
	wasActive := isActiveLiveStatus(ComputeLiveStatus(server, s.nodes))

	if !server.ProxyMode && !wasActive {
		if err := SyncServerProxyModeFile(ctx, s.nodes, server.ID, server.NodeID, string(server.Software), false); err != nil {
			return err
		}
		return clearBackendForwarding(ctx, s.nodes, server)
	}

	if wasActive {
		if err := s.stopServerForProxyConfig(ctx, server); err != nil {
			return err
		}
	}

	if server.ProxyMode {
		if err := s.q.UpdateServerProxyMode(ctx, db.UpdateServerProxyModeParams{ID: server.ID, ProxyMode: false}); err != nil {
			return err
		}
		s.log.Info("Disabled proxyMode after detach", "serverId", server.ID, "name", server.Name)
	}

	if err := SyncServerProxyModeFile(ctx, s.nodes, server.ID, server.NodeID, string(server.Software), false); err != nil {
		return err
	}
	if err := clearBackendForwarding(ctx, s.nodes, server); err != nil {
		return err
	}
	s.publishProxyModeSnapshot(server.ID)

	if wasActive {
		return s.startServerAfterProxyConfig(ctx, server)
	}
	return nil
}

func (s *ProxyModeService) applyProxyModeEnable(ctx context.Context, server db.Server, wasActive bool, opts ProxyForwardingOptions) error {
	if wasActive {
		if err := s.stopServerForProxyConfig(ctx, server); err != nil {
			return err
		}
	}

	if !server.ProxyMode {
		if err := s.q.UpdateServerProxyMode(ctx, db.UpdateServerProxyModeParams{ID: server.ID, ProxyMode: true}); err != nil {
			return err
		}
		s.log.Info("Enabled proxyMode on attached backend", "serverId", server.ID, "name", server.Name)
	}

	if err := SyncServerProxyModeFile(ctx, s.nodes, server.ID, server.NodeID, string(server.Software), true); err != nil {
		return err
	}
	if NeedsForwardingConfig(opts) {
		if err := configureBackendForwarding(ctx, s.nodes, server, opts); err != nil {
			return err
		}
	}
	s.publishProxyModeSnapshot(server.ID)

	if wasActive {
		return s.startServerAfterProxyConfig(ctx, server)
	}
	return nil
}

var errUnsupportedProxySoftware = errors.New("unsupported proxy software")

func (s *ProxyModeService) loadProxyConfigServer(ctx context.Context, serverID string) (db.Server, error) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if err != nil {
		return db.Server{}, errors.New("server not found")
	}
	if !serverguards.SupportsProxyMode(mappers.ServerSoftwareFromDb(string(server.Software))) {
		return db.Server{}, errUnsupportedProxySoftware
	}
	return server, nil
}

func (s *ProxyModeService) stopServerForProxyConfig(ctx context.Context, server db.Server) error {
	if err := s.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: server.ID, Status: db.ServerStatusRESTARTING}); err != nil {
		return err
	}
	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.StopServer(server.ID), 15*time.Second, true)
	if result == nil {
		return errProxyNodeOffline
	}
	if !result.Success {
		msg := result.Error
		if msg == "" {
			msg = "Failed to stop server for proxyMode"
		}
		return errors.New(msg)
	}
	if !s.waitUntilInactive(ctx, server.ID, proxyStopWaitTimeout) {
		return errors.New("server did not stop in time; stop it and retry proxyMode change")
	}
	s.nodes.RemoveServerFromHeartbeat(server.NodeID, server.ID)
	time.Sleep(750 * time.Millisecond)
	return nil
}

func (s *ProxyModeService) waitUntilInactive(ctx context.Context, serverID string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		server, err := s.q.GetServerByID(ctx, serverID)
		if err != nil || isInactiveLiveStatus(ComputeLiveStatus(server, s.nodes)) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(proxyStopPollInterval):
		}
	}
	server, err := s.q.GetServerByID(ctx, serverID)
	return err != nil || isInactiveLiveStatus(ComputeLiveStatus(server, s.nodes))
}

func (s *ProxyModeService) startServerAfterProxyConfig(ctx context.Context, server db.Server) error {
	if err := s.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: server.ID, Status: db.ServerStatusSTARTING}); err != nil {
		return err
	}
	syncModulesBeforeStart(ctx, s.mods, s.log, server.ID)
	var lastErr string
	for attempt := 1; attempt <= proxyStartRetryAttempts; attempt++ {
		result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.StartServerFromConfig(buildProxyStartConfig(server)), 15*time.Second, true)
		if result == nil {
			s.log.Warn("proxyMode updated but node unavailable to restart backend", "serverId", server.ID)
			return errors.New("config updated, but node is unavailable to restart the backend")
		}
		if result.Success {
			return nil
		}
		lastErr = result.Error
		if lastErr == "" {
			lastErr = "Failed to restart the backend"
		}
		busy := strings.Contains(strings.ToLower(lastErr), "already running") ||
			strings.Contains(strings.ToLower(lastErr), "queued start rejected")
		s.log.Warn("proxyMode restart attempt failed", "serverId", server.ID, "attempt", attempt, "error", lastErr, "willRetry", busy && attempt < proxyStartRetryAttempts)
		if !busy || attempt == proxyStartRetryAttempts {
			break
		}
		time.Sleep(proxyStartRetryDelay * time.Duration(attempt))
	}
	return errors.New(lastErr)
}

func (s *ProxyModeService) publishProxyModeSnapshot(serverID string) {
	s.pub.PublishServerUpdated(serverID)
}
