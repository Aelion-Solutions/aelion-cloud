// create.go ports backend/services/aero/create.ts: in-game create
// helpers for Aero Bearer-authenticated panel routes.
//
// Creator is deliberately a separate type from Service: it depends on
// servers.Service / servers.AccessService / topology.Service, which
// themselves depend on (or are constructed alongside) the AeroInjector /
// FleetNotifier interfaces Service implements - folding create-from-Aero
// into Service would create an import cycle at construction time in
// cmd/aelion-backend/modules.go. Wire both against the same underlying
// *db.Queries.
package aero

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// proxyRoles ports PROXY_ROLES.
var proxyRoles = map[string]bool{"backend": true, "lobby": true, "try": true}

// Creator implements createServerFromAero and createGroupFromAero.
type Creator struct {
	q        *db.Queries
	servers  *servers.Service
	groups   GroupCreator
	access   *servers.AccessService
	topology *topology.Service
	audit    *audit.Logger
	log      *slog.Logger
}

func NewCreator(q *db.Queries, serversSvc *servers.Service, groupsSvc GroupCreator, access *servers.AccessService, topologySvc *topology.Service, auditLog *audit.Logger) *Creator {
	return &Creator{q: q, servers: serversSvc, groups: groupsSvc, access: access, topology: topologySvc, audit: auditLog, log: applog.With("aero")}
}

// CreateServerBody ports AeroCreateServerBody.
type CreateServerBody struct {
	Name            string            `json:"name"`
	Type            string            `json:"type"`
	Software        string            `json:"software"`
	Version         string            `json:"version"`
	NodeID          string            `json:"nodeId"`
	GroupID         string            `json:"groupId"`
	TemplateID      string            `json:"templateId"`
	Template        string            `json:"template"`
	Role            string            `json:"role"`
	CustomJarURL    string            `json:"customJarUrl"`
	Memory          *int32            `json:"memory"`
	Disk            *int64            `json:"disk"`
	Cores           *float64          `json:"cores"`
	Port            *int32            `json:"port"`
	MaxPlayers      *int32            `json:"maxPlayers"`
	JavaPath        string            `json:"javaPath"`
	JvmArgs         []string          `json:"jvmArgs"`
	ServerArgs      []string          `json:"serverArgs"`
	Environment     map[string]string `json:"environment"`
	AutoStart       *bool             `json:"autoStart"`
	AutoStartOnBoot *bool             `json:"autoStartOnBoot"`
	RestartOnCrash  *bool             `json:"restartOnCrash"`
	MaxRestarts     *int32            `json:"maxRestarts"`
}

// CreatedServer ports createServerFromAero's success payload.
type CreatedServer struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// CreateServerFromAero ports createServerFromAero.
func (c *Creator) CreateServerFromAero(ctx context.Context, actorServerID string, body CreateServerBody) (*CreatedServer, *common.ServiceError) {
	actor, err := c.q.GetServerByID(ctx, actorServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Actor server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_CREATE_ERROR")
	}

	if !serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(actor.Software))) {
		return nil, common.Err("create-server is only available on proxy servers", "INVALID_PROXY")
	}

	name := strings.TrimSpace(body.Name)
	if name == "" {
		return nil, common.Err("name is required", "VALIDATION_ERROR")
	}

	templateName := strings.TrimSpace(body.Template)
	templateIDDirect := strings.TrimSpace(body.TemplateID)
	hasTemplate := templateName != "" || templateIDDirect != ""
	hasSoftware := strings.TrimSpace(body.Software) != ""
	hasVersion := strings.TrimSpace(body.Version) != ""

	if hasTemplate && (hasSoftware || hasVersion) {
		return nil, common.Err("Use either template= OR software=+version=, not both", "VALIDATION_ERROR")
	}
	if !hasTemplate && (!hasSoftware || !hasVersion) {
		return nil, common.Err("Provide template=<name> or both software= and version=", "VALIDATION_ERROR")
	}
	if !hasTemplate && hasSoftware && !hasVersion {
		return nil, common.Err("version is required when software is set", "VALIDATION_ERROR")
	}

	var resolvedTemplateID *string
	var templateSoftware *types.ServerSoftware
	var templateVersion string
	if templateIDDirect != "" {
		row, err := c.q.GetTemplateAeroFieldsByID(ctx, templateIDDirect)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Template not found", "NOT_FOUND")
		}
		if err != nil {
			return nil, common.Err(err.Error(), "AERO_CREATE_ERROR")
		}
		id := row.ID
		resolvedTemplateID = &id
		sw := mappers.ServerSoftwareFromDb(string(row.ServerSoftware))
		templateSoftware = &sw
		templateVersion = row.MinecraftVersion
	} else if templateName != "" {
		row, err := c.q.FindTemplateAeroFieldsByName(ctx, templateName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Template not found: "+templateName, "NOT_FOUND")
		}
		if err != nil {
			return nil, common.Err(err.Error(), "AERO_CREATE_ERROR")
		}
		id := row.ID
		resolvedTemplateID = &id
		sw := mappers.ServerSoftwareFromDb(string(row.ServerSoftware))
		templateSoftware = &sw
		templateVersion = row.MinecraftVersion
	}

	roleRaw := strings.ToLower(strings.TrimSpace(body.Role))
	if roleRaw == "" {
		roleRaw = "backend"
	}
	if !proxyRoles[roleRaw] {
		return nil, common.Err("role must be backend, lobby, or try", "VALIDATION_ERROR")
	}

	software := templateSoftware
	if strings.TrimSpace(body.Software) != "" {
		sw := mappers.ServerSoftwareFromJSON(strings.ToLower(strings.TrimSpace(body.Software)))
		if sw == types.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
			return nil, common.Err("Invalid software: "+body.Software, "VALIDATION_ERROR")
		}
		software = &sw
	}

	createIn := servers.CreateInput{
		Name:            name,
		TemplateID:      resolvedTemplateID,
		CustomJarURL:    strPtrOrNil(body.CustomJarURL),
		Memory:          body.Memory,
		Disk:            body.Disk,
		Cores:           body.Cores,
		Port:            body.Port,
		MaxPlayers:      body.MaxPlayers,
		JavaPath:        strPtrOrNil(body.JavaPath),
		JvmArgs:         body.JvmArgs,
		ServerArgs:      body.ServerArgs,
		Environment:     body.Environment,
		AutoStart:       boolPtrDefaultTrue(body.AutoStart),
		AutoStartOnBoot: body.AutoStartOnBoot,
		RestartOnCrash:  body.RestartOnCrash,
		MaxRestarts:     body.MaxRestarts,
	}
	if body.NodeID != "" {
		createIn.NodeID = &body.NodeID
	}
	if groupID := strings.TrimSpace(body.GroupID); groupID != "" {
		var actorOwnerID string
		if actor.OwnerID != nil {
			actorOwnerID = strings.TrimSpace(*actor.OwnerID)
		}
		if actorOwnerID == "" {
			return nil, common.Err("Proxy has no owner; cannot attach server to group", "FORBIDDEN")
		}
		grp, grpErr := c.q.GetServerGroupByID(ctx, groupID)
		if grpErr != nil {
			if errors.Is(grpErr, pgx.ErrNoRows) {
				return nil, common.Err("Server group not found", "NOT_FOUND")
			}
			return nil, common.Err("Failed to verify server group ownership", "CREATE_ERROR")
		}
		if grp.OwnerID == nil || strings.TrimSpace(*grp.OwnerID) != actorOwnerID {
			return nil, common.Err("Proxy owner does not own the target server group", "FORBIDDEN")
		}
		createIn.GroupID = &groupID
	}
	if software != nil {
		wire := mappers.ServerSoftwareToJSON(*software)
		createIn.Software = &wire
	}
	version := strings.TrimSpace(body.Version)
	if version == "" {
		version = templateVersion
	}
	if version != "" {
		createIn.Version = &version
	}

	created, svcErr := c.servers.Create(ctx, createIn)
	if svcErr != nil {
		return nil, svcErr
	}

	var ownerID string
	if actor.OwnerID != nil {
		ownerID = strings.TrimSpace(*actor.OwnerID)
	}
	if ownerID != "" {
		if err := c.access.EnsureServerOwner(ctx, created.ID, ownerID); err != nil {
			// Mirrors TS: an ensureServerOwner failure here is not rolled
			// back (createServerFromAero does not check its result either).
			c.log.Warn("Failed to set owner on Aero-created server", "serverId", created.ID, "ownerId", ownerID, "error", err)
		}
	}

	if _, attachErr := c.topology.AttachProxyChild(ctx, actor.ID, created.ID, &roleRaw, apicommon.OptionalString{}); attachErr != nil {
		if delErr := c.servers.Delete(ctx, created.ID, true); delErr != nil {
			c.log.Warn("Could not remove a server that was not attached to its proxy", "serverId", created.ID, "error", delErr.Message)
		}
		code := "INVALID_PROXY"
		if attachErr.Code == "NOT_FOUND" {
			code = "NOT_FOUND"
		}
		msg := attachErr.Message
		if msg == "" {
			msg = "Failed to attach server to proxy"
		}
		return nil, common.Err(msg, code)
	}

	if ownerID != "" {
		c.audit.Log(audit.Entry{
			UserID:     ownerID,
			Username:   "aero:" + actor.Name,
			Action:     "aero.create_server",
			Resource:   "servers",
			ResourceID: created.ID,
			Details: map[string]any{
				"actorServerId":   actorServerID,
				"actorServerName": actor.Name,
				"createdName":     created.Name,
				"role":            roleRaw,
			},
		})
	}

	return &CreatedServer{
		ID:     created.ID,
		Name:   created.Name,
		Status: mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(created.Status))),
	}, nil
}

// CreateGroupFromAero ports createGroupFromAero.
func (c *Creator) CreateGroupFromAero(ctx context.Context, actorServerID string, body map[string]any) (*CreatedServer, *common.ServiceError) {
	if c.groups == nil {
		return nil, common.Err("Group creation is not available", "NOT_IMPLEMENTED")
	}
	actor, err := c.q.GetServerByID(ctx, actorServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Actor server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_CREATE_ERROR")
	}

	if !serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(actor.Software))) {
		return nil, common.Err("create-group is only available on proxy servers", "INVALID_PROXY")
	}

	name := strFromMap(body, "name")
	if name == "" {
		return nil, common.Err("name is required", "VALIDATION_ERROR")
	}
	templateID := strFromMap(body, "templateId")
	if templateID == "" {
		return nil, common.Err("templateId is required", "VALIDATION_ERROR")
	}
	groupType := strFromMap(body, "type")
	if groupType == "" {
		return nil, common.Err("type is required", "VALIDATION_ERROR")
	}

	scalingMap, _ := body["scaling"].(map[string]any)
	minInstances := intFromMap(scalingMap, "minInstances", 0)
	maxInstances := intFromMap(scalingMap, "maxInstances", max(1, minInstances))
	cooldown := intFromMap(scalingMap, "cooldownPeriod", 60)
	enabled, _ := scalingMap["enabled"].(bool)

	serverConfig := map[string]any{}
	if sc, ok := body["serverConfig"].(map[string]any); ok {
		serverConfig = sc
	}
	var nodeSelector *GroupNodeSelectorInput
	if ns, ok := body["nodeSelector"].(map[string]any); ok {
		nodeSelector = &GroupNodeSelectorInput{}
		if tags, ok := ns["tags"].([]any); ok {
			for _, t := range tags {
				nodeSelector.Tags = append(nodeSelector.Tags, fmt.Sprint(t))
			}
		}
	}

	var creatorID string
	if actor.OwnerID != nil {
		creatorID = *actor.OwnerID
	}
	var desc *string
	if d := strFromMap(body, "description"); d != "" {
		desc = &d
	}

	created, svcErr := c.groups.CreateGroup(ctx, GroupCreateInput{
		Name:        name,
		Description: desc,
		Type:        groupType,
		TemplateID:  templateID,
		Scaling: GroupScalingInput{
			Enabled:        enabled,
			MinInstances:   minInstances,
			MaxInstances:   maxInstances,
			CooldownPeriod: cooldown,
		},
		ServerConfig:       serverConfig,
		NodeSelector:       nodeSelector,
		PlayerDistribution: strFromMap(body, "playerDistribution"),
		CreatorUserID:      creatorID,
	})
	if svcErr != nil {
		return nil, svcErr
	}

	if creatorID != "" {
		c.audit.Log(audit.Entry{
			UserID: creatorID, Username: "aero:" + actor.Name,
			Action: "aero.create_group", Resource: "groups", ResourceID: created.ID,
			Details: map[string]any{
				"actorServerId": actorServerID, "actorServerName": actor.Name, "createdName": created.Name,
			},
		})
	}

	return &CreatedServer{ID: created.ID, Name: created.Name, Status: created.Status}, nil
}

func strFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func intFromMap(m map[string]any, key string, def int) int {
	if m == nil {
		return def
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return def
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func strPtrOrNil(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func boolPtrDefaultTrue(b *bool) *bool {
	if b != nil {
		return b
	}
	v := true
	return &v
}
