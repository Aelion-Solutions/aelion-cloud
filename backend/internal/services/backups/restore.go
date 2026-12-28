package backups

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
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

func prepareRestoreRoles(rows []any) ([]db.UpsertRoleFromBackupParams, error) {
	out := make([]db.UpsertRoleFromBackupParams, 0, len(rows))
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
			return nil, err
		}
		out = append(out, params)
	}
	return out, nil
}

func validateRestoredServerConfigJSON(label string, raw []byte) error {
	if len(raw) == 0 || string(raw) == "{}" {
		return nil
	}
	var cfg struct {
		JvmArgs     []string          `json:"jvmArgs"`
		ServerArgs  []string          `json:"serverArgs"`
		JavaPath    *string           `json:"javaPath"`
		Environment map[string]string `json:"environment"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("%w: invalid %s JSON: %v", ErrInvalidBackup, label, err)
	}
	if err := servers.ValidateJvmArgs(cfg.JvmArgs); err != nil {
		return fmt.Errorf("%w: %s jvmArgs invalid: %v", ErrInvalidBackup, label, err)
	}
	if err := servers.ValidateServerArgs(cfg.ServerArgs); err != nil {
		return fmt.Errorf("%w: %s serverArgs invalid: %v", ErrInvalidBackup, label, err)
	}
	if cfg.JavaPath != nil && strings.TrimSpace(*cfg.JavaPath) != "" {
		if err := servers.ValidateJavaPath(strings.TrimSpace(*cfg.JavaPath), ""); err != nil {
			return fmt.Errorf("%w: %s javaPath invalid: %v", ErrInvalidBackup, label, err)
		}
	}
	if err := servers.ValidateProcessEnvironment(cfg.Environment); err != nil {
		return fmt.Errorf("%w: %s environment invalid: %v", ErrInvalidBackup, label, err)
	}
	return nil
}

func prepareRestoreTemplates(rows []any) ([]db.UpsertTemplateFromBackupParams, error) {
	out := make([]db.UpsertTemplateFromBackupParams, 0, len(rows))
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, err := requiredStrField(m, "id")
		if err != nil {
			return nil, err
		}
		name, err := requiredStrField(m, "name")
		if err != nil {
			return nil, err
		}
		software := parseBackupServerSoftware(m["serverSoftware"])
		category := templateCategoryFromBackup(optionalStrField(m["category"], "game"))
		defaultConfig := []byte("{}")
		if dc := m["defaultConfig"]; dc != nil {
			switch v := dc.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					if !json.Valid([]byte(v)) {
						return nil, fmt.Errorf("%w: template defaultConfig must be valid JSON", ErrInvalidBackup)
					}
					defaultConfig = []byte(v)
				}
			default:
				b, mErr := json.Marshal(v)
				if mErr != nil {
					return nil, fmt.Errorf("%w: invalid template defaultConfig", ErrInvalidBackup)
				}
				defaultConfig = b
			}
		}
		if err := validateRestoredServerConfigJSON("template defaultConfig", defaultConfig); err != nil {
			return nil, err
		}
		defaultRam := int32(2048)
		if v, ok := m["defaultRam"].(float64); ok && v >= 256 && v <= 1048576 {
			defaultRam = int32(v)
		}
		defaultDisk := int64(10240)
		if v := m["defaultDisk"]; v != nil {
			if parsed := parseBackupDisk(v); parsed >= 256 && parsed <= 104857600 {
				defaultDisk = parsed
			}
		}
		defaultCores := 2.0
		if v, ok := m["defaultCores"].(float64); ok && v >= 0.25 && v <= 256 {
			defaultCores = v
		}
		modules, err := restoredModules(m["modules"], plugins.NormalizeModuleEntries)
		if err != nil {
			return nil, fmt.Errorf("%w: template modules: %w", ErrInvalidBackup, err)
		}
		out = append(out, db.UpsertTemplateFromBackupParams{
			ID:               id,
			Name:             name,
			Description:      strPtrField(m, "description"),
			ServerSoftware:   software,
			MinecraftVersion: strDefault(m["minecraftVersion"], "1.21"),
			Category:         category,
			DefaultConfig:    defaultConfig,
			DefaultRam:       defaultRam,
			DefaultDisk:      defaultDisk,
			DefaultCores:     defaultCores,
			Modules:          modules,
		})
	}
	return out, nil
}

func prepareRestoreGroups(rows []any) ([]db.UpsertServerGroupFromBackupParams, error) {
	out := make([]db.UpsertServerGroupFromBackupParams, 0, len(rows))
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, err := requiredStrField(m, "id")
		if err != nil {
			return nil, err
		}
		name, err := requiredStrField(m, "name")
		if err != nil {
			return nil, err
		}
		templateID, err := requiredStrField(m, "templateId")
		if err != nil {
			return nil, err
		}
		scaling := []byte("{}")
		if v := m["scaling"]; v != nil {
			if s, ok := v.(string); ok {
				if strings.TrimSpace(s) != "" {
					if !json.Valid([]byte(s)) {
						return nil, fmt.Errorf("%w: group scaling must be valid JSON", ErrInvalidBackup)
					}
					scaling = []byte(s)
				}
			} else if b, mErr := json.Marshal(v); mErr == nil {
				scaling = b
			}
		}
		serverConfig := []byte("{}")
		if v := m["serverConfig"]; v != nil {
			if s, ok := v.(string); ok {
				if strings.TrimSpace(s) != "" {
					if !json.Valid([]byte(s)) {
						return nil, fmt.Errorf("%w: group serverConfig must be valid JSON", ErrInvalidBackup)
					}
					serverConfig = []byte(s)
				}
			} else if b, mErr := json.Marshal(v); mErr == nil {
				serverConfig = b
			}
		}
		if err := validateRestoredServerConfigJSON("group serverConfig", serverConfig); err != nil {
			return nil, err
		}
		var nodeSelector []byte
		if v := m["nodeSelector"]; v != nil {
			if s, ok := v.(string); ok {
				if strings.TrimSpace(s) != "" {
					if !json.Valid([]byte(s)) {
						return nil, fmt.Errorf("%w: group nodeSelector must be valid JSON", ErrInvalidBackup)
					}
					nodeSelector = []byte(s)
				}
			} else if b, mErr := json.Marshal(v); mErr == nil {
				nodeSelector = b
			}
		}
		groupType := parseBackupServerType(m["type"])
		playerDist := parseBackupPlayerDistribution(m["playerDistribution"])
		status := parseBackupGroupStatus(m["status"])
		overrides, err := restoredModules(m["moduleOverrides"], plugins.NormalizeModuleOverrides)
		if err != nil {
			return nil, fmt.Errorf("%w: group moduleOverrides: %w", ErrInvalidBackup, err)
		}
		out = append(out, db.UpsertServerGroupFromBackupParams{
			ID:                 id,
			Name:               name,
			Description:        strPtrField(m, "description"),
			Type:               groupType,
			TemplateID:         templateID,
			Scaling:            scaling,
			ServerConfig:       serverConfig,
			NodeSelector:       nodeSelector,
			PlayerDistribution: playerDist,
			Status:             status,
			ModuleOverrides:    overrides,
		})
	}
	return out, nil
}

// restoredModules returns nil for a backup without module data, so a restore
// keeps the list that is already set.
func restoredModules[T any](raw any, normalize func(T) (T, error)) ([]byte, error) {
	if raw == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var value T
	if err := json.Unmarshal(encoded, &value); err != nil {
		return nil, err
	}
	if value, err = normalize(value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func optionalStrField(v any, fallback string) string {
	if s, ok := v.(string); ok {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			return trimmed
		}
	}
	return fallback
}

func parseBackupServerSoftware(v any) db.ServerSoftware {
	s := optionalStrField(v, "paper")
	if proto := mappers.ServerSoftwareFromDb(strings.ToUpper(s)); proto != types.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		return mappers.ServerSoftwareToDb(proto)
	}
	if proto := mappers.ServerSoftwareFromJSON(strings.ToLower(s)); proto != types.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		return mappers.ServerSoftwareToDb(proto)
	}
	return db.ServerSoftwarePAPER
}

func parseBackupServerType(v any) db.ServerType {
	s := optionalStrField(v, "java")
	if proto := mappers.ServerTypeFromDb(strings.ToUpper(s)); proto != types.ServerType_SERVER_TYPE_UNSPECIFIED {
		return mappers.ServerTypeToDb(proto)
	}
	if proto := mappers.ServerTypeFromJSON(strings.ToLower(s)); proto != types.ServerType_SERVER_TYPE_UNSPECIFIED {
		return mappers.ServerTypeToDb(proto)
	}
	return db.ServerTypeJAVA
}

func parseBackupPlayerDistribution(v any) db.PlayerDistributionStrategy {
	s := optionalStrField(v, "balance")
	if proto := mappers.PlayerDistributionStrategyFromDb(strings.ToUpper(s)); proto != types.PlayerDistributionStrategy_PLAYER_DISTRIBUTION_STRATEGY_UNSPECIFIED {
		return mappers.PlayerDistributionStrategyToDb(proto)
	}
	if proto := mappers.PlayerDistributionStrategyFromJSON(strings.ToLower(s)); proto != types.PlayerDistributionStrategy_PLAYER_DISTRIBUTION_STRATEGY_UNSPECIFIED {
		return mappers.PlayerDistributionStrategyToDb(proto)
	}
	return db.PlayerDistributionStrategyBALANCE
}

func parseBackupGroupStatus(v any) db.GroupStatus {
	s := optionalStrField(v, "paused")
	if proto := mappers.GroupStatusFromDb(strings.ToUpper(s)); proto != types.GroupStatus_GROUP_STATUS_UNSPECIFIED {
		return mappers.GroupStatusToDb(proto)
	}
	if proto := mappers.GroupStatusFromJSON(strings.ToLower(s)); proto != types.GroupStatus_GROUP_STATUS_UNSPECIFIED {
		return mappers.GroupStatusToDb(proto)
	}
	return db.GroupStatusPAUSED
}

func requiredStrField(m map[string]any, key string) (string, error) {
	v, ok := m[key].(string)
	if !ok || strings.TrimSpace(v) == "" {
		return "", fmt.Errorf("%w: missing required field %q", ErrInvalidBackup, key)
	}
	return strings.TrimSpace(v), nil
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
