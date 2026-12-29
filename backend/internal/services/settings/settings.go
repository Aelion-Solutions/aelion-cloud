// Package settings ports backend/services/settings.ts: typed system
// settings with defaults, category access, change history and the public
// settings projection.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Product constants mirrored from spec/project.tsp (generated Go/TS outputs).
const (
	ProductNameShort          = "Aelion Cloud"
	ProductTagline            = "Cloud Infrastructure Manager"
	RedactedSecretPlaceholder = "[redacted]"
)

var sensitiveSettingSuffixes = []string{
	".password",
	".secret",
	".token",
	".apikey",
	".privatekey",
	".secretaccesskey",
}

// IsSensitiveKey reports whether key stores a secret that must be redacted in
// API reads, change history, and audit logs.
func IsSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "plugins.customsources" || lower == "mail.password" {
		return true
	}
	for _, suffix := range sensitiveSettingSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// Defaults sourced from spec/project.tsp via generated project.DefaultColors.
var (
	defaultColors = map[string]string{
		"primary": project.DefaultColors.Primary,
		"accent":  project.DefaultColors.Accent,
		"success": project.DefaultColors.Success,
		"warning": project.DefaultColors.Warning,
		"danger":  project.DefaultColors.Danger,
	}
)

// DefaultSecurity mirrors DEFAULT_SECURITY from @aelion/shared.
var DefaultSecurity = struct {
	SessionTimeout           int
	RefreshTokenDays         int
	MaxLoginAttempts         int
	LockoutDuration          int
	RequireEmailVerification bool
	AllowRegistration        bool
	TwoFactorEnabled         bool
	APIRateLimit             int
}{15, 7, 5, 15, false, false, false, 100}

type defaultSetting struct {
	Value    string
	Type     string
	Category string
}

func jsonArr(values ...string) string {
	raw, _ := json.Marshal(values)
	return string(raw)
}

// defaultSettings ports DEFAULT_SETTINGS exactly.
var defaultSettings = map[string]defaultSetting{
	// Branding
	"branding.siteName":        {ProductNameShort, "string", "branding"},
	"branding.siteDescription": {ProductTagline, "string", "branding"},
	"branding.logoUrl":         {"", "string", "branding"},
	"branding.faviconUrl":      {"", "string", "branding"},
	"branding.primaryColor":    {defaultColors["primary"], "string", "branding"},
	"branding.accentColor":     {defaultColors["accent"], "string", "branding"},
	"branding.successColor":    {defaultColors["success"], "string", "branding"},
	"branding.warningColor":    {defaultColors["warning"], "string", "branding"},
	"branding.dangerColor":     {defaultColors["danger"], "string", "branding"},
	"branding.customCss":       {"", "string", "branding"},

	// UI settings
	"ui.dateFormat":         {"relative", "string", "ui"},
	"ui.timeZone":           {"UTC", "string", "ui"},
	"ui.defaultTheme":       {"system", "string", "ui"},
	"ui.compactMode":        {"false", "boolean", "ui"},
	"ui.showServerPreviews": {"true", "boolean", "ui"},
	"ui.consoleLineLimit":   {"1000", "number", "ui"},
	"ui.refreshInterval":    {"5000", "number", "ui"},

	// Mail
	"mail.enabled":  {"false", "boolean", "mail"},
	"mail.host":     {"", "string", "mail"},
	"mail.port":     {"587", "number", "mail"},
	"mail.secure":   {"false", "boolean", "mail"},
	"mail.user":     {"", "string", "mail"},
	"mail.password": {"", "string", "mail"},
	"mail.from":     {"noreply@example.com", "string", "mail"},

	// Security
	"security.sessionTimeout":           {"15", "number", "security"},
	"security.refreshTokenDays":         {"7", "number", "security"},
	"security.maxLoginAttempts":         {"5", "number", "security"},
	"security.lockoutDuration":          {"15", "number", "security"},
	"security.requireEmailVerification": {"false", "boolean", "security"},
	"security.allowRegistration":        {"false", "boolean", "security"},
	"security.twoFactorEnabled":         {"false", "boolean", "security"},
	"security.apiRateLimit":             {"100", "number", "security"},

	// Role permissions (JSON arrays of default permissions per role)
	"roles.developerPermissions": {jsonArr(
		"servers.read", "servers.create", "servers.update", "servers.delete", "servers.execute",
		"server_groups.read", "server_groups.create", "server_groups.update",
		"nodes.read",
		"templates.read", "templates.create", "templates.update",
		"api_keys.read", "api_keys.create", "api_keys.delete",
		"users.read",
	), "json", "roles"},
	"roles.operatorPermissions": {jsonArr(
		"servers.read", "servers.update", "servers.execute",
		"server_groups.read",
		"nodes.read",
		"api_keys.read", "api_keys.create", "api_keys.delete",
		"templates.read",
	), "json", "roles"},
	"roles.viewerPermissions": {jsonArr(
		"servers.read",
		"server_groups.read",
		"api_keys.read", "api_keys.create", "api_keys.delete",
	), "json", "roles"},

	// Server defaults
	"servers.defaultMemory":             {"2048", "number", "servers"},
	"servers.maxMemory":                 {"8192", "number", "servers"},
	"servers.defaultDisk":               {"10240", "number", "servers"},
	"servers.defaultJavaPath":           {"java", "string", "servers"},
	"servers.defaultMinecraftVersion":   {"1.21.1", "string", "servers"},
	"servers.defaultServerSoftware":     {"paper", "string", "servers"},
	"servers.backupRetention":           {"7", "number", "servers"},
	"servers.softwareStartingResources": {"{}", "json", "servers"},

	// Features (public feature flags)
	"features.maintenanceMode":    {"false", "boolean", "features"},
	"features.maintenanceMessage": {"System is under maintenance. Please check back later.", "string", "features"},
	"features.announcementBanner": {"", "string", "features"},
	"features.announcementType":   {"info", "string", "features"},

	// Public URLs (set during setup; used by Aero plugin panel-url injection)
	"urls.frontendUrl": {"", "string", "urls"},
	"urls.backendUrl":  {"", "string", "urls"},

	// Aelion Aero / first-party plugin defaults
	"aero.controlPort":      {"25580", "number", "aero"},
	"aero.panelInsecureSsl": {"false", "boolean", "aero"},
	"aero.plugins.enabled":  {"true", "boolean", "aero"},
	// Off: listed modules that are also normal plugins go to the plugins folder.
	"aero.modules.enabled": {"true", "boolean", "aero"},
	// Version per module id that servers with a module list get.
	"aero.modules.versions":                  {"{}", "json", "aero"},
	"aero.pluginVersion":                     {"", "string", "aero"},
	"aero.minPluginVersion":                  {"", "string", "aero"},
	"aero.githubRepo":                        {"Aelion-Solutions/aelion-aero", "string", "aero"},
	"plugins.signs.githubRepo":               {"Aelion-Solutions/aelion-aero-modules", "string", "aero"},
	"plugins.signs.pluginVersion":            {"", "string", "aero"},
	"plugins.aelion-luckperms.githubRepo":    {"Aelion-Solutions/aelion-aero-modules", "string", "aero"},
	"plugins.aelion-luckperms.pluginVersion": {"", "string", "aero"},
	"plugins.party.githubRepo":               {"Aelion-Solutions/aelion-aero-modules", "string", "aero"},
	"plugins.party.pluginVersion":            {"", "string", "aero"},
	"plugins.proxy.githubRepo":               {"Aelion-Solutions/aelion-aero-modules", "string", "aero"},
	"plugins.proxy.pluginVersion":            {"", "string", "aero"},
	"plugins.npcs.githubRepo":                {"Aelion-Solutions/aelion-aero-modules", "string", "aero"},
	"plugins.npcs.pluginVersion":             {"", "string", "aero"},
	// Operator-configured custom/private GitHub Release plugin sources (JSON array).
	// Prefer tokenEnv (referencing a *_TOKEN or *_PAT env var) over inline token.
	"plugins.customSources": {"[]", "json", "aero"},

	// Node authentication settings
	"node.registrationTokenExpiry": {"3600", "number", "nodes"},
	"node.keyRotationDays":         {"90", "number", "nodes"},
	"node.maxAuthFailures":         {"5", "number", "nodes"},
	"node.lockoutDuration":         {"900", "number", "nodes"},

	// Job worker throttling
	"jobs.maxInFlight":      {"20", "number", "jobs"},
	"jobs.queueMaxInFlight": {"8", "number", "jobs"},
	"jobs.nodeMaxInFlight":  {"4", "number", "jobs"},
}

// Service reads and writes system settings.
type Service struct {
	q   *db.Queries
	cfg *config.Config
	log *slog.Logger
}

func NewService(st *store.Store, cfg *config.Config) *Service {
	return &Service{q: st.Queries, cfg: cfg, log: applog.With("settings")}
}

func parseValue(value, typ string) any {
	switch typ {
	case "number":
		// TS parseInt: leading integer, NaN handling collapses to 0-ish; keep simple.
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			f, ferr := strconv.ParseFloat(value, 64)
			if ferr != nil {
				return nil
			}
			return int(f)
		}
		return n
	case "boolean":
		return value == "true"
	case "json":
		var out any
		if err := json.Unmarshal([]byte(value), &out); err != nil {
			return map[string]any{}
		}
		return out
	default:
		return value
	}
}

// Initialize creates any missing default settings (idempotent).
func (s *Service) Initialize(ctx context.Context) error {
	for key, def := range defaultSettings {
		_, err := s.q.GetSetting(ctx, key)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := s.q.UpsertSetting(ctx, db.UpsertSettingParams{
			ID:       store.NewID(),
			Key:      key,
			Value:    def.Value,
			Type:     def.Type,
			Category: def.Category,
		}); err != nil {
			return fmt.Errorf("create default setting %s: %w", key, err)
		}
	}
	s.migrateRolePermissions(ctx)
	s.log.Info("System settings initialized")
	return nil
}

// migrateRolePermissions ports the TS migration renaming legacy 'groups.*'
// permissions and back-filling required permissions per role setting.
func (s *Service) migrateRolePermissions(ctx context.Context) {
	permissionMigrations := map[string]string{
		"groups.read":   "server_groups.read",
		"groups.write":  "server_groups.create",
		"groups.create": "server_groups.create",
		"groups.update": "server_groups.update",
		"groups.delete": "server_groups.delete",
	}
	requiredPermissions := map[string][]string{
		"roles.developerPermissions": {
			"servers.read", "servers.create", "servers.update", "servers.delete", "servers.execute",
			"server_groups.read", "server_groups.create", "server_groups.update",
			"nodes.read",
			"templates.read", "templates.create", "templates.update",
			"api_keys.read", "api_keys.create", "api_keys.delete",
			"users.read",
		},
		"roles.operatorPermissions": {
			"servers.read", "servers.update", "servers.execute",
			"server_groups.read",
			"nodes.read",
			"api_keys.read", "api_keys.create", "api_keys.delete",
			"templates.read",
		},
		"roles.viewerPermissions": {
			"servers.read",
			"server_groups.read",
			"api_keys.read", "api_keys.create", "api_keys.delete",
		},
	}

	for _, key := range []string{"roles.developerPermissions", "roles.operatorPermissions", "roles.viewerPermissions"} {
		setting, err := s.q.GetSetting(ctx, key)
		if err != nil {
			continue
		}
		var permissions []string
		if err := json.Unmarshal([]byte(setting.Value), &permissions); err != nil {
			continue
		}

		changed := false
		deduped := make([]string, 0, len(permissions))
		seen := map[string]struct{}{}
		for _, perm := range permissions {
			if replacement, ok := permissionMigrations[perm]; ok {
				perm = replacement
				changed = true
			}
			if _, ok := seen[perm]; ok {
				continue
			}
			seen[perm] = struct{}{}
			deduped = append(deduped, perm)
		}
		for _, reqPerm := range requiredPermissions[key] {
			if _, ok := seen[reqPerm]; !ok {
				seen[reqPerm] = struct{}{}
				deduped = append(deduped, reqPerm)
				changed = true
			}
		}

		if changed {
			raw, _ := json.Marshal(deduped)
			if _, err := s.q.UpsertSetting(ctx, db.UpsertSettingParams{
				ID:       store.NewID(),
				Key:      key,
				Value:    string(raw),
				Type:     setting.Type,
				Category: setting.Category,
			}); err != nil {
				s.log.Warn("Failed to migrate permissions for "+key, "error", err)
				continue
			}
			s.log.Info(fmt.Sprintf("Migrated permissions for %s: %s -> %s",
				key, strings.Join(permissions, ", "), strings.Join(deduped, ", ")))
		}
	}
}

// Get returns the parsed setting value, falling back to the default (nil if unknown).
func (s *Service) Get(ctx context.Context, key string) any {
	setting, err := s.q.GetSetting(ctx, key)
	if err != nil {
		if def, ok := defaultSettings[key]; ok {
			return parseValue(def.Value, def.Type)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Error("Failed to get setting "+key, "error", err)
		}
		return nil
	}
	return parseValue(setting.Value, setting.Type)
}

// GetString / GetNumber / GetBool port the typed getters.
func (s *Service) GetString(ctx context.Context, key, fallback string) string {
	if v, ok := s.Get(ctx, key).(string); ok {
		return v
	}
	return fallback
}

func (s *Service) GetNumber(ctx context.Context, key string, fallback int) int {
	if v, ok := s.Get(ctx, key).(int); ok {
		return v
	}
	return fallback
}

func (s *Service) GetBool(ctx context.Context, key string, fallback bool) bool {
	if v, ok := s.Get(ctx, key).(bool); ok {
		return v
	}
	return fallback
}

func sanitizeLog(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}

// ByCategory returns parsed settings for a category with the prefix stripped.
func (s *Service) ByCategory(ctx context.Context, category string) (map[string]any, error) {
	rows, err := s.q.ListSettingsByCategory(ctx, category)
	if err != nil {
		s.log.Error("Failed to get settings for category", "category", sanitizeLog(category), "error", err)
		return map[string]any{}, err
	}
	out := make(map[string]any, len(rows))
	for _, row := range rows {
		shortKey := strings.TrimPrefix(row.Key, category+".")
		out[shortKey] = redactSettingValue(row.Key, parseValue(row.Value, row.Type))
	}
	return out, nil
}

// rawByCategory returns unredacted parsed settings for internal service callers
// (such as outbound SMTP delivery) that need secret values.
func (s *Service) rawByCategory(ctx context.Context, category string) (map[string]any, error) {
	rows, err := s.q.ListSettingsByCategory(ctx, category)
	if err != nil {
		s.log.Error("Failed to get raw settings for category", "category", sanitizeLog(category), "error", err)
		return map[string]any{}, err
	}
	out := make(map[string]any, len(rows))
	for _, row := range rows {
		shortKey := strings.TrimPrefix(row.Key, category+".")
		out[shortKey] = parseValue(row.Value, row.Type)
	}
	return out, nil
}

// All returns every setting keyed by full key.
func (s *Service) All(ctx context.Context) (map[string]any, error) {
	rows, err := s.q.ListSettings(ctx)
	if err != nil {
		return map[string]any{}, err
	}
	out := make(map[string]any, len(rows))
	for _, row := range rows {
		out[row.Key] = redactSettingValue(row.Key, parseValue(row.Value, row.Type))
	}
	return out, nil
}

func redactSettingValue(key string, val any) any {
	if strings.EqualFold(strings.TrimSpace(key), "plugins.customSources") {
		return redactCustomSources(val)
	}
	if !IsSensitiveKey(key) {
		return val
	}
	if s, ok := val.(string); ok {
		if s == "" {
			return ""
		}
		return RedactedSecretPlaceholder
	}
	if val == nil {
		return nil
	}
	return RedactedSecretPlaceholder
}

func redactCustomSources(val any) any {
	items, ok := val.([]any)
	if !ok {
		return val
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		cp := make(map[string]any, len(m)+1)
		for k, v := range m {
			if k == "token" {
				if tok, isStr := v.(string); isStr && strings.TrimSpace(tok) != "" {
					cp["tokenConfigured"] = true
				}
				continue
			}
			cp[k] = v
		}
		out = append(out, cp)
	}
	return out
}

// Set upserts a setting and records history when the value changed.
func (s *Service) Set(ctx context.Context, key string, value any, changedBy string) error {
	if err := validateSetting(key, value); err != nil {
		return err
	}

	typ, category := "string", "general"
	if def, ok := defaultSettings[key]; ok {
		typ, category = def.Type, def.Category
	}

	var stringValue string
	switch v := value.(type) {
	case string:
		stringValue = v
	case bool:
		stringValue = strconv.FormatBool(v)
	case float64:
		// JSON numbers decode as float64; render integers without decimals.
		if v == float64(int64(v)) {
			stringValue = strconv.FormatInt(int64(v), 10)
		} else {
			stringValue = strconv.FormatFloat(v, 'f', -1, 64)
		}
	case int:
		stringValue = strconv.Itoa(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		stringValue = string(raw)
	}

	var previous *string
	if existing, err := s.q.GetSetting(ctx, key); err == nil {
		previous = &existing.Value
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	// Preserve existing secret when a client submits back the redacted placeholder
	// (e.g. editing SMTP host/port without changing mail.password).
	if IsSensitiveKey(key) && !strings.EqualFold(strings.TrimSpace(key), "plugins.customSources") && stringValue == RedactedSecretPlaceholder {
		if previous != nil {
			return nil
		}
		stringValue = ""
	}

	if _, err := s.q.UpsertSetting(ctx, db.UpsertSettingParams{
		ID:       store.NewID(),
		Key:      key,
		Value:    stringValue,
		Type:     typ,
		Category: category,
	}); err != nil {
		return err
	}

	if previous == nil || *previous != stringValue {
		var changedByPtr *string
		if changedBy != "" {
			changedByPtr = &changedBy
		}
		historyOld := previous
		historyNew := stringValue
		if IsSensitiveKey(key) {
			redacted := RedactedSecretPlaceholder
			if previous != nil {
				historyOld = &redacted
			}
			historyNew = redacted
		}
		if err := s.q.InsertSettingHistory(ctx, db.InsertSettingHistoryParams{
			ID:        store.NewID(),
			Key:       key,
			Category:  category,
			OldValue:  historyOld,
			NewValue:  historyNew,
			ChangedBy: changedByPtr,
		}); err != nil {
			return err
		}
	}
	s.log.Debug("Setting updated", "key", sanitizeLog(key))
	return nil
}

// SetMany applies multiple settings sequentially (ports setSettings).
func (s *Service) SetMany(ctx context.Context, values map[string]any, changedBy string) error {
	// Validate every value before persisting any, so a rejected value in the
	// batch doesn't leave earlier keys already written (map iteration order is
	// random, and there is no surrounding transaction).
	for key, value := range values {
		if err := validateSetting(key, value); err != nil {
			return err
		}
	}
	for key, value := range values {
		if err := s.Set(ctx, key, value, changedBy); err != nil {
			return err
		}
	}
	return nil
}

// HistoryEntry mirrors the settings history REST shape.
type HistoryEntry struct {
	ID                string  `json:"id"`
	Key               string  `json:"key"`
	Category          string  `json:"category"`
	OldValue          *string `json:"oldValue"`
	NewValue          string  `json:"newValue"`
	ChangedBy         *string `json:"changedBy"`
	ChangedByUsername *string `json:"changedByUsername"`
	CreatedAt         string  `json:"createdAt"`
}

// History ports getSettingsHistory (default limit 100).
func (s *Service) History(ctx context.Context, key, category string, limit int32) ([]HistoryEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	var keyPtr, categoryPtr *string
	if key != "" {
		keyPtr = &key
	}
	if category != "" {
		categoryPtr = &category
	}
	rows, err := s.q.ListSettingHistoryWithUser(ctx, db.ListSettingHistoryWithUserParams{
		Key:      keyPtr,
		Category: categoryPtr,
		RowLimit: limit,
	})
	if err != nil {
		s.log.Error("Failed to get settings history", "error", err)
		return []HistoryEntry{}, nil
	}
	out := make([]HistoryEntry, 0, len(rows))
	for _, row := range rows {
		oldVal := row.OldValue
		newVal := row.NewValue
		if IsSensitiveKey(row.Key) {
			if oldVal != nil && *oldVal != "" {
				redacted := RedactedSecretPlaceholder
				oldVal = &redacted
			}
			if newVal != "" {
				newVal = RedactedSecretPlaceholder
			}
		}
		out = append(out, HistoryEntry{
			ID:                row.ID,
			Key:               row.Key,
			Category:          row.Category,
			OldValue:          oldVal,
			NewValue:          newVal,
			ChangedBy:         row.ChangedBy,
			ChangedByUsername: row.ChangedByUsername,
			CreatedAt:         common.ISO(row.CreatedAt),
		})
	}
	return out, nil
}

// Public ports getPublicSettings (branding, ui, features, security projection).
func (s *Service) Public(ctx context.Context) map[string]any {
	branding, err1 := s.ByCategory(ctx, "branding")
	ui, err2 := s.ByCategory(ctx, "ui")
	security, err3 := s.ByCategory(ctx, "security")
	features, err4 := s.ByCategory(ctx, "features")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return publicFallback()
	}

	return map[string]any{
		"branding": branding,
		"ui": map[string]any{
			"dateFormat":         orDefault(ui["dateFormat"], "relative"),
			"timeZone":           orDefault(ui["timeZone"], "UTC"),
			"defaultTheme":       orDefault(ui["defaultTheme"], "system"),
			"compactMode":        orDefault(ui["compactMode"], false),
			"showServerPreviews": orDefault(ui["showServerPreviews"], true),
			"consoleLineLimit":   orDefault(ui["consoleLineLimit"], 1000),
			"refreshInterval":    orDefault(ui["refreshInterval"], 5000),
		},
		"features": map[string]any{
			"allowRegistration":        orDefault(security["allowRegistration"], false),
			"requireEmailVerification": orDefault(security["requireEmailVerification"], false),
			"maintenanceMode":          orDefault(features["maintenanceMode"], false),
			"maintenanceMessage":       orDefault(features["maintenanceMessage"], ""),
			"announcementBanner":       orDefault(features["announcementBanner"], ""),
			"announcementType":         orDefault(features["announcementType"], "info"),
		},
		"security": map[string]any{
			"twoFactorEnabled": orDefault(security["twoFactorEnabled"], DefaultSecurity.TwoFactorEnabled),
		},
	}
}

func orDefault(v, fallback any) any {
	if v == nil {
		return fallback
	}
	return v
}

func publicFallback() map[string]any {
	return map[string]any{
		"branding": map[string]any{
			"siteName":        ProductNameShort,
			"siteDescription": ProductTagline,
			"primaryColor":    defaultColors["primary"],
			"accentColor":     defaultColors["accent"],
		},
		"ui": map[string]any{
			"dateFormat":         "relative",
			"timeZone":           "UTC",
			"defaultTheme":       "system",
			"compactMode":        false,
			"showServerPreviews": true,
			"consoleLineLimit":   1000,
			"refreshInterval":    5000,
		},
		"features": map[string]any{
			"allowRegistration":        DefaultSecurity.AllowRegistration,
			"requireEmailVerification": DefaultSecurity.RequireEmailVerification,
			"maintenanceMode":          false,
			"maintenanceMessage":       "",
			"announcementBanner":       "",
			"announcementType":         "info",
		},
		"security": map[string]any{
			"twoFactorEnabled": DefaultSecurity.TwoFactorEnabled,
		},
	}
}
