package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type ResolvedGroupProvision struct {
	Version                   string
	Software                  types.ServerSoftware
	Memory                    int32
	MaxPlayers                int32
	Disk                      int64
	Cores                     float64
	JavaPath                  string
	JvmArgs                   []string
	ServerArgs                []string
	Environment               map[string]string
	AutoStart                 bool
	RestartOnCrash            bool
	MaxRestarts               int32
	CustomJarURL              *string
	ProxyMode                 bool
	UsesTemplateEntryPointJar bool
}

type provisionLayer struct {
	Version        string
	Software       string
	Memory         *int32
	MaxPlayers     *int32
	Disk           *int64
	Cores          *float64
	JavaPath       string
	JvmArgs        []string
	ServerArgs     []string
	Environment    map[string]string
	AutoStart      *bool
	RestartOnCrash *bool
	MaxRestarts    *int32
	CustomJarURL   *string
	ProxyMode      *bool
}

func mergeLayers(base, overlay provisionLayer) provisionLayer {
	out := base
	if overlay.Version != "" {
		out.Version = overlay.Version
	}
	if overlay.Software != "" {
		out.Software = overlay.Software
	}
	if overlay.Memory != nil {
		out.Memory = overlay.Memory
	}
	if overlay.MaxPlayers != nil {
		out.MaxPlayers = overlay.MaxPlayers
	}
	if overlay.Disk != nil {
		out.Disk = overlay.Disk
	}
	if overlay.Cores != nil {
		out.Cores = overlay.Cores
	}
	if overlay.JavaPath != "" {
		out.JavaPath = overlay.JavaPath
	}
	if len(overlay.JvmArgs) > 0 {
		out.JvmArgs = overlay.JvmArgs
	}
	if len(overlay.ServerArgs) > 0 {
		out.ServerArgs = overlay.ServerArgs
	}
	if len(overlay.Environment) > 0 {
		out.Environment = overlay.Environment
	}
	if overlay.AutoStart != nil {
		out.AutoStart = overlay.AutoStart
	}
	if overlay.RestartOnCrash != nil {
		out.RestartOnCrash = overlay.RestartOnCrash
	}
	if overlay.MaxRestarts != nil {
		out.MaxRestarts = overlay.MaxRestarts
	}
	if overlay.CustomJarURL != nil {
		out.CustomJarURL = overlay.CustomJarURL
	}
	if overlay.ProxyMode != nil {
		out.ProxyMode = overlay.ProxyMode
	}
	return out
}

func parseTemplateDefaultConfig(raw []byte) provisionLayer {
	if len(raw) == 0 {
		return provisionLayer{}
	}
	var parsed map[string]any
	if json.Unmarshal(raw, &parsed) != nil {
		return provisionLayer{}
	}
	return mapToLayer(parsed)
}

func groupConfigToLayer(cfg ServerConfig) provisionLayer {
	return mapToLayer(cfg)
}

func mapToLayer(parsed map[string]any) provisionLayer {
	l := provisionLayer{}
	if v, ok := parsed["version"].(string); ok {
		l.Version = v
	}
	if v, ok := parsed["software"].(string); ok {
		l.Software = v
	}
	if v, ok := parsed["memory"].(float64); ok {
		m := int32(v)
		l.Memory = &m
	}
	if v, ok := parsed["maxPlayers"].(float64); ok {
		m := int32(v)
		l.MaxPlayers = &m
	}
	if v, ok := parsed["disk"].(float64); ok {
		d := int64(v)
		l.Disk = &d
	}
	if v, ok := parsed["cores"].(float64); ok {
		l.Cores = &v
	}
	if v, ok := parsed["javaPath"].(string); ok {
		l.JavaPath = v
	}
	if arr, ok := parsed["jvmArgs"].([]any); ok {
		for _, e := range arr {
			if s, ok := e.(string); ok {
				l.JvmArgs = append(l.JvmArgs, s)
			}
		}
	}
	if arr, ok := parsed["serverArgs"].([]any); ok {
		for _, e := range arr {
			if s, ok := e.(string); ok {
				l.ServerArgs = append(l.ServerArgs, s)
			}
		}
	}
	if env, ok := parsed["environment"].(map[string]any); ok {
		l.Environment = map[string]string{}
		for k, v := range env {
			if s, ok := v.(string); ok {
				l.Environment[k] = s
			}
		}
	}
	if v, ok := parsed["autoStart"].(bool); ok {
		l.AutoStart = &v
	}
	if v, ok := parsed["restartOnCrash"].(bool); ok {
		l.RestartOnCrash = &v
	}
	if v, ok := parsed["maxRestarts"].(float64); ok {
		m := int32(v)
		l.MaxRestarts = &m
	}
	if v, ok := parsed["customJarUrl"].(string); ok {
		l.CustomJarURL = &v
	}
	if v, ok := parsed["proxyMode"].(bool); ok {
		l.ProxyMode = &v
	}
	return l
}

func isGroupScalableSoftware(sw types.ServerSoftware) bool {
	return sw != types.ServerSoftware_SERVER_SOFTWARE_VELOCITY &&
		sw != types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD
}

func (s *Service) ResolveGroupServerProvision(ctx context.Context, templateID, groupType string, serverConfig []byte) (ResolvedGroupProvision, error) {
	tpl, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return ResolvedGroupProvision{}, err
	}
	return s.resolveProvisionFromTemplate(ctx, tpl, groupType, serverConfig)
}

func (s *Service) resolveProvisionFromTemplate(ctx context.Context, tpl db.Template, groupType string, serverConfig []byte) (ResolvedGroupProvision, error) {
	groupCfg := parseServerConfigJSON(serverConfig)
	serverSettings, err := s.settings.ByCategory(ctx, "servers")
	if err != nil {
		return ResolvedGroupProvision{}, err
	}
	instanceLayer := provisionLayer{
		JavaPath:    "java",
		JvmArgs:     []string{"-Xms512M"},
		ServerArgs:  []string{"nogui"},
		Environment: map[string]string{},
	}
	autoStart := true
	restart := true
	maxRestarts := int32(3)
	instanceLayer.AutoStart = &autoStart
	instanceLayer.RestartOnCrash = &restart
	instanceLayer.MaxRestarts = &maxRestarts

	serverType := mappers.ServerTypeFromDb(groupType)
	if v, ok := serverSettings["defaultServerSoftware"].(string); ok {
		instanceLayer.Software = v
	} else {
		instanceLayer.Software = mappers.ServerSoftwareToJSON(serverguards.DefaultSoftwareForServerType(serverType))
	}
	if v, ok := serverSettings["defaultMinecraftVersion"].(string); ok {
		instanceLayer.Version = v
	}

	templateLayer := parseTemplateDefaultConfig(tpl.DefaultConfig)
	if templateLayer.Software == "" {
		templateLayer.Software = mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(string(tpl.ServerSoftware)))
	}
	if templateLayer.Version == "" {
		templateLayer.Version = tpl.MinecraftVersion
	}
	if templateLayer.Memory == nil && tpl.DefaultRam != 0 {
		mem := tpl.DefaultRam
		templateLayer.Memory = &mem
	}
	if templateLayer.Disk == nil && tpl.DefaultDisk != 0 {
		disk := tpl.DefaultDisk
		templateLayer.Disk = &disk
	}
	if templateLayer.Cores == nil && tpl.DefaultCores != 0 {
		cores := tpl.DefaultCores
		templateLayer.Cores = &cores
	}

	merged := mergeLayers(mergeLayers(instanceLayer, templateLayer), groupConfigToLayer(groupCfg))

	sw := mappers.ServerSoftwareFromJSON(merged.Software)
	if merged.Software != "" && strings.Contains(merged.Software, "_") {
		sw = mappers.ServerSoftwareFromDb(merged.Software)
	}
	if sw == types.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		sw = serverguards.DefaultSoftwareForServerType(serverType)
	}
	if !isGroupScalableSoftware(sw) {
		return ResolvedGroupProvision{}, fmt.Errorf("software %s is not supported for group-managed servers", mappers.ServerSoftwareToJSON(sw))
	}

	var overrides servers.SoftwareStartingResourcesMap
	if raw, ok := serverSettings["softwareStartingResources"].(map[string]any); ok {
		overrides = servers.ParseStartingResourcesOverrides(raw)
	}
	starting := servers.StartingResourcesForSoftware(sw, overrides)

	version := merged.Version
	if version == "" {
		version = serverguards.DefaultVersionForServerSoftware(sw)
	}
	memory := starting.Memory
	if merged.Memory != nil {
		memory = *merged.Memory
	}
	if mem, ok := groupCfg["memory"].(float64); ok && merged.Memory == nil {
		memory = int32(mem)
	}
	maxPlayers := int32(20)
	if merged.MaxPlayers != nil {
		maxPlayers = *merged.MaxPlayers
	}
	if mp, ok := groupCfg["maxPlayers"].(float64); ok && merged.MaxPlayers == nil {
		maxPlayers = int32(mp)
	}
	disk := starting.Disk
	if merged.Disk != nil {
		disk = *merged.Disk
	}
	cores := starting.Cores
	if merged.Cores != nil {
		cores = *merged.Cores
	}
	javaPath := merged.JavaPath
	if javaPath == "" {
		javaPath = "java"
	}
	jvmArgs := merged.JvmArgs
	if len(jvmArgs) == 0 {
		jvmArgs = []string{"-Xms512M"}
	}
	serverArgs := merged.ServerArgs
	if len(serverArgs) == 0 {
		serverArgs = []string{"nogui"}
	}
	env := merged.Environment
	if env == nil {
		env = map[string]string{}
	}
	auto := true
	if merged.AutoStart != nil {
		auto = *merged.AutoStart
	}
	restartCrash := true
	if merged.RestartOnCrash != nil {
		restartCrash = *merged.RestartOnCrash
	}
	maxR := int32(3)
	if merged.MaxRestarts != nil {
		maxR = *merged.MaxRestarts
	}
	proxyMode := false
	if merged.ProxyMode != nil {
		proxyMode = *merged.ProxyMode
	}
	usesEntry := tpl.EntryPointJar != nil && strings.TrimSpace(*tpl.EntryPointJar) != ""

	return ResolvedGroupProvision{
		Version:                   version,
		Software:                  sw,
		Memory:                    memory,
		MaxPlayers:                maxPlayers,
		Disk:                      disk,
		Cores:                     cores,
		JavaPath:                  javaPath,
		JvmArgs:                   jvmArgs,
		ServerArgs:                serverArgs,
		Environment:               env,
		AutoStart:                 auto,
		RestartOnCrash:            restartCrash,
		MaxRestarts:               maxR,
		CustomJarURL:              merged.CustomJarURL,
		ProxyMode:                 proxyMode,
		UsesTemplateEntryPointJar: usesEntry,
	}, nil
}

// CreateGroupManagedServer creates a server from the version that the group runs.
func (s *Service) CreateGroupManagedServer(ctx context.Context, group db.ListServerGroupsForScalerRow, name, nodeID string) (db.Server, *common.ServiceError) {
	return s.createGroupServerAtRevision(ctx, group, nil, name, nodeID)
}

// createGroupServerAtRevision creates a server from the rollout target, or from the
// version that the group runs when target is nil.
func (s *Service) createGroupServerAtRevision(ctx context.Context, group db.ListServerGroupsForScalerRow, target *GroupTemplateRolloutTarget, name, nodeID string) (db.Server, *common.ServiceError) {
	version, err := s.resolveGroupVersion(ctx, group, target)
	if err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	provision, err := s.resolveProvisionFromTemplate(ctx, version.template, string(group.Type), group.ServerConfig)
	if err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	proxyServerID, proxyRole, hasProxy := topology.ExtractProxyConfig(group.ServerConfig)
	proxyMode := provision.ProxyMode || hasProxy
	mgmt := "GROUP"
	sw := mappers.ServerSoftwareToJSON(provision.Software)
	mem := provision.Memory
	disk := provision.Disk
	cores := provision.Cores
	maxP := provision.MaxPlayers
	customJar := provision.CustomJarURL
	javaPath := provision.JavaPath
	autoStart := provision.AutoStart
	restart := provision.RestartOnCrash
	maxRestarts := provision.MaxRestarts
	groupID := group.ID
	typeStr := mappers.ServerTypeToJSON(mappers.ServerTypeFromDb(string(group.Type)))
	created, svcErr := s.servers.Create(ctx, servers.CreateInput{
		Name:             name,
		GroupID:          &groupID,
		NodeID:           &nodeID,
		Type:             &typeStr,
		ManagementType:   &mgmt,
		TemplateID:       &version.template.ID,
		TemplateRevision: s.recordedRevision(version),
		Software:         &sw,
		Version:          &provision.Version,
		Memory:           &mem,
		Disk:             &disk,
		Cores:            &cores,
		MaxPlayers:       &maxP,
		CustomJarURL:     customJar,
		JavaPath:         &javaPath,
		JvmArgs:          provision.JvmArgs,
		ServerArgs:       provision.ServerArgs,
		Environment:      provision.Environment,
		AutoStart:        &autoStart,
		RestartOnCrash:   &restart,
		MaxRestarts:      &maxRestarts,
		ProxyMode:        &proxyMode,
		SkipProvision:    true,
	})
	if svcErr != nil {
		return db.Server{}, svcErr
	}
	if s.access != nil && group.OwnerID != nil {
		if ownerID := strings.TrimSpace(*group.OwnerID); ownerID != "" {
			if err := s.access.EnsureServerOwner(ctx, created.ID, ownerID); err != nil {
				s.log.Warn("Failed to inherit group owner on group-managed server",
					"groupId", group.ID,
					"serverId", created.ID,
					"ownerId", ownerID,
					"error", err,
				)
			} else {
				created.OwnerID = &ownerID
			}
		}
	}
	if hasProxy && s.topology != nil {
		role := proxyRole
		if _, attachErr := s.topology.AttachProxyChild(ctx, proxyServerID, created.ID, &role, apicommon.OptionalString{}); attachErr != nil {
			s.log.Error("Failed to register group member under proxy",
				"groupId", group.ID,
				"serverId", created.ID,
				"proxyServerId", proxyServerID,
				"role", role,
				"error", attachErr.Message,
			)
			s.discardServer(ctx, created.ID)
			msg := attachErr.Message
			if msg == "" {
				msg = "Failed to register group member under proxy"
			}
			return db.Server{}, common.Err(msg, "PROXY_ATTACH_FAILED")
		}
	}
	if err := s.provisionGroupServer(ctx, created, version); err != nil {
		s.log.Error("Failed to start provision for group member", "groupId", group.ID, "serverId", created.ID, "error", err)
		s.discardServer(ctx, created.ID)
		return db.Server{}, common.Err("Failed to provision group member: "+err.Error(), "CREATE_ERROR")
	}
	if target == nil {
		s.adoptVersion(ctx, group, version)
	}
	s.servers.PublishCreated(created.ID)
	return created, nil
}

// discardServer removes a server that was created but cannot be used, even when the
// caller has run out of time.
func (s *Service) discardServer(ctx context.Context, serverID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), discardServerTimeout)
	defer cancel()
	if err := s.servers.Delete(ctx, serverID, true); err != nil {
		s.log.Warn("Failed to remove an unused group server",
			"source", "groups", "serverId", serverID, "error", err)
	}
}
