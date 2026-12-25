package backups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ErrInvalidBackup indicates a backup payload failed structural or security validation.
var ErrInvalidBackup = errors.New("invalid backup data")

var (
	backupRoleSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`)
	backupRolePermRE = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
)

var reservedBackupRoleSlugs = map[string]struct{}{
	"admin":     {},
	"developer": {},
	"operator":  {},
	"viewer":    {},
}

func parseRestoreRoleHierarchy(raw any) (int32, error) {
	if raw == nil {
		return 50, nil
	}
	h, ok := raw.(float64)
	if !ok || math.Trunc(h) != h || h < 1 || h > 999 {
		return 0, fmt.Errorf("%w: role hierarchy must be an integer between 1 and 999", ErrInvalidBackup)
	}
	return int32(h), nil
}

func decodeRawRolePermissions(raw any) ([]string, error) {
	switch p := raw.(type) {
	case string:
		var list []string
		if err := json.Unmarshal([]byte(p), &list); err != nil {
			return nil, fmt.Errorf("%w: role permissions must be a JSON string array", ErrInvalidBackup)
		}
		return list, nil
	case []string:
		return p, nil
	case []any:
		list := make([]string, 0, len(p))
		for _, item := range p {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%w: role permissions must contain only strings", ErrInvalidBackup)
			}
			list = append(list, s)
		}
		return list, nil
	default:
		return nil, fmt.Errorf("%w: role permissions must be an array", ErrInvalidBackup)
	}
}

func parseRestoreRolePermissions(raw any) ([]byte, error) {
	list, err := decodeRawRolePermissions(raw)
	if err != nil {
		return nil, err
	}
	cleaned := make([]string, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for _, entry := range list {
		perm := strings.TrimSpace(entry)
		if perm == "*" {
			return nil, fmt.Errorf("%w: restored custom role cannot grant wildcard '*' permission", ErrInvalidBackup)
		}
		if !backupRolePermRE.MatchString(perm) {
			return nil, fmt.Errorf("%w: invalid role permission %q", ErrInvalidBackup, entry)
		}
		if _, dup := seen[perm]; dup {
			continue
		}
		seen[perm] = struct{}{}
		cleaned = append(cleaned, perm)
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func validateRestoreRole(m map[string]any) (db.UpsertRoleFromBackupParams, error) {
	id, _ := m["id"].(string)
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 128 {
		return db.UpsertRoleFromBackupParams{}, fmt.Errorf("%w: role id is required", ErrInvalidBackup)
	}
	name, _ := m["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return db.UpsertRoleFromBackupParams{}, fmt.Errorf("%w: role name must be 1-100 characters", ErrInvalidBackup)
	}
	slug, _ := m["slug"].(string)
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !backupRoleSlugRE.MatchString(slug) {
		return db.UpsertRoleFromBackupParams{}, fmt.Errorf("%w: invalid role slug %q", ErrInvalidBackup, slug)
	}
	if _, reserved := reservedBackupRoleSlugs[slug]; reserved {
		return db.UpsertRoleFromBackupParams{}, fmt.Errorf("%w: reserved system role slug %q cannot be restored", ErrInvalidBackup, slug)
	}
	hierarchy, err := parseRestoreRoleHierarchy(m["hierarchy"])
	if err != nil {
		return db.UpsertRoleFromBackupParams{}, err
	}
	perms, err := parseRestoreRolePermissions(m["permissions"])
	if err != nil {
		return db.UpsertRoleFromBackupParams{}, err
	}
	color, _ := m["color"].(string)
	color = strings.TrimSpace(color)
	if color == "" {
		color = "#6b7280"
	}
	isDefault, _ := m["isDefault"].(bool)
	return db.UpsertRoleFromBackupParams{
		ID:          id,
		Name:        name,
		Slug:        slug,
		Description: strPtrField(m, "description"),
		Color:       color,
		Permissions: perms,
		Hierarchy:   hierarchy,
		IsDefault:   isDefault,
	}, nil
}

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
		params, err := validateRestoreRole(m)
		if err != nil {
			return count, err
		}
		if err := q.UpsertRoleFromBackup(ctx, params); err != nil {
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
