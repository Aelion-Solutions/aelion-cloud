// mapper.go maps DB rows to REST template objects.
package templates

import (
	"encoding/json"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func mapTemplate(row db.Template, nodeSync []NodeSyncInfo) Data {
	allowed := common.StringsFromJSON(row.AllowedNodeIds)
	defaultConfig := map[string]any{}
	if len(row.DefaultConfig) > 0 {
		_ = json.Unmarshal(row.DefaultConfig, &defaultConfig)
	}
	sw := mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(string(row.ServerSoftware)))
	cat := templateCategoryToJSON(templateCategoryFromDB(string(row.Category)))
	return Data{
		ID:               row.ID,
		Name:             row.Name,
		Description:      row.Description,
		ServerSoftware:   sw,
		MinecraftVersion: row.MinecraftVersion,
		Category:         cat,
		Type:             deriveTemplateType(sw, cat),
		Version:          row.MinecraftVersion,
		EntryPointJar:    row.EntryPointJar,
		TotalSize:        row.TotalSize,
		FileCount:        int(row.FileCount),
		Checksum:         row.Checksum,
		Revision:         row.Revision,
		AllowedNodeIDs:   allowed,
		DefaultConfig:    defaultConfig,
		NodeSync:         nodeSync,
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}
}

func deriveTemplateType(software, category string) string {
	if category == "proxy" {
		return "proxy"
	}
	if category == "lobby" {
		return "lobby"
	}
	if sw := mappers.ServerSoftwareFromJSON(software); sw == types.ServerSoftware_SERVER_SOFTWARE_VELOCITY || sw == types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD {
		return "proxy"
	}
	return "java"
}

func templateSyncStateToJSON(state db.TemplateSyncState) string {
	switch state {
	case db.TemplateSyncStatePENDING:
		return "pending"
	case db.TemplateSyncStateSYNCING:
		return "syncing"
	case db.TemplateSyncStateSYNCED:
		return "synced"
	case db.TemplateSyncStateERROR:
		return "error"
	case db.TemplateSyncStateOUTDATED:
		return "outdated"
	default:
		return "pending"
	}
}

func parseFilesJSON(raw json.RawMessage) []FileMeta {
	if len(raw) == 0 {
		return []FileMeta{}
	}
	var files []FileMeta
	if err := json.Unmarshal(raw, &files); err != nil {
		return []FileMeta{}
	}
	return files
}
