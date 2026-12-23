package backups

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func restoreRoles(ctx context.Context, q *db.Queries, rows []any) (int, error) {
	count := 0
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if isSystem, _ := m["isSystem"].(bool); isSystem {
			continue
		}
		perms := "{}"
		switch p := m["permissions"].(type) {
		case string:
			perms = p
		default:
			if b, err := json.Marshal(p); err == nil {
				perms = string(b)
			}
		}
		hierarchy := int32(50)
		if h, ok := m["hierarchy"].(float64); ok {
			hierarchy = int32(h)
		}
		isDefault, _ := m["isDefault"].(bool)
		if err := q.UpsertRoleFromBackup(ctx, db.UpsertRoleFromBackupParams{
			ID:          strField(m, "id"),
			Name:        strField(m, "name"),
			Slug:        strField(m, "slug"),
			Description: strPtrField(m, "description"),
			Color:       strField(m, "color"),
			Permissions: []byte(perms),
			Hierarchy:   hierarchy,
			IsDefault:   isDefault,
		}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func restoreTemplates(ctx context.Context, q *db.Queries, rows []any) (int, error) {
	count := 0
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		software := mappers.ServerSoftwareToDb(mappers.ServerSoftwareFromJSON(coerceWireOrDb(m["serverSoftware"], "paper")))
		category := templateCategoryFromBackup(coerceWireOrDb(m["category"], "game"))
		defaultConfig := []byte("{}")
		if dc := m["defaultConfig"]; dc != nil {
			switch v := dc.(type) {
			case string:
				defaultConfig = []byte(v)
			default:
				if b, err := json.Marshal(v); err == nil {
					defaultConfig = b
				}
			}
		}
		defaultRam := int32(2048)
		if v, ok := m["defaultRam"].(float64); ok {
			defaultRam = int32(v)
		}
		defaultDisk := int64(10240)
		if v := m["defaultDisk"]; v != nil {
			defaultDisk = parseBackupDisk(v)
		}
		defaultCores := 2.0
		if v, ok := m["defaultCores"].(float64); ok {
			defaultCores = v
		}
		if err := q.UpsertTemplateFromBackup(ctx, db.UpsertTemplateFromBackupParams{
			ID:               strField(m, "id"),
			Name:             strField(m, "name"),
			Description:      strPtrField(m, "description"),
			ServerSoftware:   software,
			MinecraftVersion: strDefault(m["minecraftVersion"], "1.21"),
			Category:         category,
			DefaultConfig:    defaultConfig,
			DefaultRam:       defaultRam,
			DefaultDisk:      defaultDisk,
			DefaultCores:     defaultCores,
		}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func restoreGroups(ctx context.Context, q *db.Queries, rows []any) (int, error) {
	count := 0
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		scaling := []byte("{}")
		if v := m["scaling"]; v != nil {
			if s, ok := v.(string); ok {
				scaling = []byte(s)
			} else if b, err := json.Marshal(v); err == nil {
				scaling = b
			}
		}
		serverConfig := []byte("{}")
		if v := m["serverConfig"]; v != nil {
			if s, ok := v.(string); ok {
				serverConfig = []byte(s)
			} else if b, err := json.Marshal(v); err == nil {
				serverConfig = b
			}
		}
		var nodeSelector []byte
		if v := m["nodeSelector"]; v != nil {
			if s, ok := v.(string); ok {
				nodeSelector = []byte(s)
			} else if b, err := json.Marshal(v); err == nil {
				nodeSelector = b
			}
		}
		groupType := mappers.ServerTypeToDb(mappers.ServerTypeFromJSON(coerceWireOrDb(m["type"], "java")))
		playerDist := mappers.PlayerDistributionStrategyToDb(mappers.PlayerDistributionStrategyFromJSON(coerceWireOrDb(m["playerDistribution"], "balance")))
		status := mappers.GroupStatusToDb(mappers.GroupStatusFromJSON(coerceWireOrDb(m["status"], "paused")))
		if err := q.UpsertServerGroupFromBackup(ctx, db.UpsertServerGroupFromBackupParams{
			ID:                 strField(m, "id"),
			Name:               strField(m, "name"),
			Description:        strPtrField(m, "description"),
			Type:               groupType,
			TemplateID:         strField(m, "templateId"),
			Scaling:            scaling,
			ServerConfig:       serverConfig,
			NodeSelector:       nodeSelector,
			PlayerDistribution: playerDist,
			Status:             status,
		}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func coerceWireOrDb(v any, fallback string) string {
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "" {
		return fallback
	}
	if s == strings.ToUpper(s) && strings.Contains(s, "_") {
		return mappers.ServerTypeToJSON(mappers.ServerTypeFromDb(s))
	}
	return s
}

func parseBackupDisk(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
			return n
		}
	}
	return 10240
}

func strField(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return fmt.Sprint(m[key])
}

func strPtrField(m map[string]any, key string) *string {
	if v, ok := m[key].(string); ok && v != "" {
		return &v
	}
	return nil
}

func strDefault(v any, def string) string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return def
}

func templateCategoryFromBackup(category string) db.TemplateCategory {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "lobby":
		return db.TemplateCategoryLOBBY
	case "survival":
		return db.TemplateCategorySURVIVAL
	case "creative":
		return db.TemplateCategoryCREATIVE
	case "proxy":
		return db.TemplateCategoryPROXY
	case "custom":
		return db.TemplateCategoryCUSTOM
	default:
		return db.TemplateCategoryGAME
	}
}
