package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type daemonFileContent struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

func (s *Service) readProxyConfigFile(ctx context.Context, nodeID, serverID, path string) (string, error) {
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.ReadFile(&types.ReadFileRequest{
		ServerId: serverID,
		Path:     path,
	}), proxySyncControlTimeout, false)
	if result == nil {
		return "", fmt.Errorf("proxy node unavailable")
	}
	if !result.Success {
		if result.Error != "" {
			return "", fmt.Errorf("%s", result.Error)
		}
		return "", fmt.Errorf("failed to read %s", path)
	}
	var body daemonFileContent
	if err := json.Unmarshal(result.Data, &body); err != nil {
		return "", fmt.Errorf("failed to parse %s response", path)
	}
	if body.Encoding != "utf-8" {
		return "", fmt.Errorf("%s is not readable as text", path)
	}
	return body.Content, nil
}

func (s *Service) writeProxyConfigFile(ctx context.Context, nodeID, serverID, path, content string) error {
	encoding := "utf-8"
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.WriteFile(&types.WriteFileRequest{
		ServerId: serverID,
		Path:     path,
		Content:  content,
		Encoding: &encoding,
	}), proxySyncControlTimeout, false)
	if result == nil {
		return fmt.Errorf("proxy node unavailable")
	}
	if !result.Success {
		if result.Error != "" {
			return fmt.Errorf("%s", result.Error)
		}
		return fmt.Errorf("failed to write %s", path)
	}
	return nil
}

// writeProxyRegistryToDisk persists the full backend registry to the proxy's
// on-disk config via the daemon file API. Called after UpdateProxyBackends
// because the daemon control clears live entries from disk (Aero hot-apply).
// preSyncConfig, when non-empty, is the on-disk file captured before
// UpdateProxyBackends so panel-owned structure (e.g. [forced-hosts] table) is
// preserved across the daemon hygiene rewrite.
func (s *Service) writeProxyRegistryToDisk(ctx context.Context, proxy db.Server, children []Relation, preSyncConfig string) *common.ServiceError {
	sw := mappers.ServerSoftwareFromDb(string(proxy.Software))
	if !serverguards.IsProxySoftware(sw) {
		return nil
	}

	entries := registryEntriesFromRelations(children)
	var (
		filename string
		merge    func(string, []RegistryEntry) (string, error)
	)
	switch sw {
	case types.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		filename = "velocity.toml"
		merge = MergeVelocityRegistry
	case types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		filename = "config.yml"
		merge = MergeBungeeRegistry
	default:
		return nil
	}

	existing := preSyncConfig
	// Bungee first-start rewrite leaves a default lobby (localhost:25565). Merge
	// against the post-UpdateProxyBackends file so that stub is not resurrected.
	if sw == types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD {
		existing = ""
	}
	if strings.TrimSpace(existing) == "" {
		var err error
		existing, err = s.readProxyConfigFile(ctx, proxy.NodeID, proxy.ID, filename)
		if err != nil {
			return common.Err("Failed to read proxy config for registry write: "+err.Error(), "REGISTRY_DISK_READ")
		}
	}

	merged, err := merge(existing, entries)
	if err != nil {
		return common.Err("Failed to merge proxy registry: "+err.Error(), "REGISTRY_DISK_MERGE")
	}
	if strings.TrimSpace(merged) == "" {
		return common.Err("Merged proxy registry config is empty", "REGISTRY_DISK_MERGE")
	}

	if err := s.writeProxyConfigFile(ctx, proxy.NodeID, proxy.ID, filename, merged); err != nil {
		return common.Err("Failed to write proxy registry: "+err.Error(), "REGISTRY_DISK_WRITE")
	}
	return nil
}

func (s *Service) readPreSyncProxyConfig(ctx context.Context, proxy db.Server) string {
	sw := mappers.ServerSoftwareFromDb(string(proxy.Software))
	var filename string
	switch sw {
	case types.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		filename = "velocity.toml"
	case types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		filename = "config.yml"
	default:
		return ""
	}
	content, err := s.readProxyConfigFile(ctx, proxy.NodeID, proxy.ID, filename)
	if err != nil {
		return ""
	}
	return content
}
