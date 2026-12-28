package backups

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// BackupTxBeginner abstracts pgxpool.Pool.Begin for transactional backup restores.
type BackupTxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

var secretKeyNormReplacer = strings.NewReplacer("_", "", "-", "")

const redactedBackupValue = "[redacted]"

var sensitiveSettingSuffixes = []string{
	".password", ".secret", ".token", ".apikey", ".privatekey", ".secretaccesskey",
}

var sensitiveFieldNames = map[string]struct{}{
	"password":         {},
	"smtppassword":     {},
	"secret":           {},
	"secretaccesskey":  {},
	"accesskeyid":      {},
	"token":            {},
	"apikey":           {},
	"privatekey":       {},
	"aeropaneltoken":   {},
	"aerocontroltoken": {},
	"encryptionkey":    {},
}

func normalizeSecretKeyName(k string) string {
	return secretKeyNormReplacer.Replace(strings.ToLower(strings.TrimSpace(k)))
}

func isSensitiveSettingKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "mail.password" {
		return true
	}
	norm := normalizeSecretKeyName(lower)
	for _, suffix := range sensitiveSettingSuffixes {
		if strings.HasSuffix(lower, suffix) || strings.HasSuffix(norm, strings.TrimPrefix(suffix, ".")) {
			return true
		}
	}
	return false
}

func redactNestedSecrets(val any) any {
	switch t := val.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, v := range t {
			if _, sensitive := sensitiveFieldNames[normalizeSecretKeyName(k)]; sensitive {
				continue
			}
			out[k] = redactNestedSecrets(v)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = redactNestedSecrets(item)
		}
		return out
	default:
		return val
	}
}

func redactBackupSettings(all map[string]any) map[string]any {
	out := make(map[string]any, len(all))
	for k, v := range all {
		if isSensitiveSettingKey(k) {
			continue
		}
		out[k] = redactNestedSecrets(v)
	}
	return out
}

func sanitizeRestoreSettings(raw map[string]any) map[string]any {
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(s) == redactedBackupValue {
			continue
		}
		if isSensitiveSettingKey(k) {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
		}
		out[k] = v
	}
	return out
}

// PanelService ports backend/routes/backup.ts panel export/restore.
type PanelService struct {
	Q        *db.Queries
	Pool     BackupTxBeginner
	Settings *settings.Service
	Roles    *roles.Service
}

func mergePreservedCustomSourceTokens(existingRaw, incoming any) any {
	incomingSlice, ok := incoming.([]any)
	if !ok || existingRaw == nil {
		return incoming
	}
	var existingSlice []any
	switch e := existingRaw.(type) {
	case []any:
		existingSlice = e
	case string:
		_ = json.Unmarshal([]byte(e), &existingSlice)
	default:
		if raw, err := json.Marshal(e); err == nil {
			_ = json.Unmarshal(raw, &existingSlice)
		}
	}
	if len(existingSlice) == 0 {
		return incoming
	}
	existingByID := make(map[string]map[string]any, len(existingSlice))
	for _, item := range existingSlice {
		if m, ok := item.(map[string]any); ok {
			if id, ok := m["id"].(string); ok && id != "" {
				existingByID[id] = m
			}
		}
	}
	out := make([]any, 0, len(incomingSlice))
	for _, item := range incomingSlice {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, item)
			continue
		}
		cloned := make(map[string]any, len(m))
		for k, v := range m {
			cloned[k] = v
		}
		id, _ := cloned["id"].(string)
		if prev, found := existingByID[id]; found && sameCustomSourceTarget(prev, cloned) {
			for _, field := range []string{"token", "username", "password"} {
				curVal, _ := cloned[field].(string)
				if strings.TrimSpace(curVal) == "" || strings.TrimSpace(curVal) == redactedBackupValue {
					if prevVal, ok := prev[field].(string); ok && prevVal != "" {
						cloned[field] = prevVal
					}
				}
			}
		}
		out = append(out, cloned)
	}
	return out
}

func sameCustomSourceTarget(a, b map[string]any) bool {
	for _, k := range []string{"provider", "baseUrl", "mavenRepoUrl", "githubRepo"} {
		av, _ := a[k].(string)
		bv, _ := b[k].(string)
		if strings.TrimSpace(av) != strings.TrimSpace(bv) {
			return false
		}
	}
	return true
}

func (s *PanelService) ExportFull(ctx context.Context, exportedBy, _ string) (map[string]any, error) {
	if s.Q == nil {
		return nil, fmt.Errorf("backup store unavailable")
	}
	allSettings, err := s.Settings.All(ctx)
	if err != nil {
		return nil, err
	}
	roleRows, err := s.Roles.All(ctx)
	if err != nil {
		return nil, err
	}
	userRows, err := s.Q.ListUsersWithRole(ctx)
	if err != nil {
		return nil, err
	}
	nodeRows, err := s.Q.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	templateRows, err := s.Q.ListTemplates(ctx)
	if err != nil {
		return nil, err
	}
	groupRows, err := s.Q.ListServerGroups(ctx, nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"version": "2.0", "productVersion": aero.PanelVersion,
		"exportedAt": time.Now().UTC().Format(time.RFC3339Nano),
		"exportedBy": exportedBy,
		"settings":   redactBackupSettings(allSettings),
		"roles":      backupRoles(roleRows),
		"users":      backupUsers(userRows),
		"nodes":      backupNodes(nodeRows),
		"templates":  backupTemplates(templateRows),
		"groups":     backupGroups(groupRows),
	}, nil
}

func backupRoles(roles []roles.Role) []map[string]any {
	out := make([]map[string]any, 0, len(roles))
	for _, r := range roles {
		raw, _ := json.Marshal(r.Permissions)
		out = append(out, map[string]any{
			"id": r.ID, "name": r.Name, "slug": r.Slug, "description": r.Description,
			"color": r.Color, "permissions": string(raw), "hierarchy": r.Hierarchy,
			"isSystem": r.IsSystem, "isDefault": r.IsDefault,
		})
	}
	return out
}

func backupUsers(rows []db.ListUsersWithRoleRow) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, u := range rows {
		roleSlug := "viewer"
		if u.RoleSlug != nil && *u.RoleSlug != "" {
			roleSlug = *u.RoleSlug
		}
		out = append(out, map[string]any{
			"id": u.ID, "username": u.Username, "email": u.Email,
			"firstName": u.FirstName, "lastName": u.LastName,
			"roleId": u.RoleID, "role": roleSlug,
			"isActive": u.IsActive, "twoFactorEnabled": u.TwoFactorEnabled,
			"createdAt": u.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

func backupNodes(rows []db.Node) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, n := range rows {
		status := ""
		if n.Status != nil {
			status = string(*n.Status)
		}
		var resources any
		out = append(out, map[string]any{
			"id": n.ID, "name": n.Name, "hostname": n.Hostname,
			"location": n.Location, "status": status,
			"resources": resources, "tags": jsonValueOrNil(n.Tags),
			"createdAt": n.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

func backupTemplates(rows []db.Template) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		sw := mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(string(t.ServerSoftware)))
		cat := string(t.Category)
		out = append(out, map[string]any{
			"id": t.ID, "name": t.Name, "description": t.Description,
			"serverSoftware": sw, "minecraftVersion": t.MinecraftVersion,
			"category":      cat,
			"defaultConfig": redactNestedSecrets(jsonRawString(t.DefaultConfig)),
			"defaultRam":    t.DefaultRam,
			"defaultDisk":   t.DefaultDisk,
			"defaultCores":  t.DefaultCores,
			"modules":       jsonValueOrNil(t.Modules),
			"createdAt":     t.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

func backupGroups(rows []db.ListServerGroupsRow) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, g := range rows {
		out = append(out, map[string]any{
			"id": g.ID, "name": g.Name, "description": g.Description,
			"type":               string(g.Type),
			"templateId":         g.TemplateID,
			"scaling":            jsonValueOrNil(g.Scaling),
			"serverConfig":       redactNestedSecrets(jsonValueOrNil(g.ServerConfig)),
			"nodeSelector":       jsonValueOrNil(g.NodeSelector),
			"playerDistribution": string(g.PlayerDistribution),
			"status":             string(g.Status),
			"moduleOverrides":    jsonValueOrNil(g.ModuleOverrides),
			"createdAt":          g.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

func jsonValueOrNil(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func jsonRawString(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return v
}

type RestoreOptions struct {
	RestoreSettings, RestoreRoles, RestoreUsers, RestoreNodes bool
	RestoreTemplates, RestoreGroups                           bool
}

func (s *PanelService) Validate(backup map[string]any) map[string]any {
	out := map[string]any{
		"valid": true, "warnings": []string{}, "errors": []string{},
	}
	errs := []string{}
	warns := []string{}
	if v, _ := backup["version"].(string); v == "" {
		out["valid"] = false
		errs = append(errs, "Missing backup version")
	} else {
		out["version"] = v
		if v == "1.0" {
			warns = append(warns, "Legacy backup format (v1.0) - only settings will be restored")
		}
	}
	if _, ok := backup["exportedAt"]; !ok {
		out["valid"] = false
		errs = append(errs, "Missing export timestamp")
	} else {
		out["exportedAt"] = backup["exportedAt"]
	}
	out["productVersion"] = backup["productVersion"]
	out["exportedBy"] = backup["exportedBy"]
	counts := map[string]int{}
	if settingsMap, ok := backup["settings"].(map[string]any); ok {
		counts["settings"] = len(settingsMap)
	}
	countSlice := func(key string) {
		if rows, ok := backup[key].([]any); ok {
			counts[key] = len(rows)
		}
	}
	countSlice("roles")
	countSlice("users")
	countSlice("nodes")
	countSlice("templates")
	countSlice("groups")
	if rows, ok := backup["templates"].([]any); ok {
		if _, err := prepareRestoreTemplates(rows); err != nil {
			out["valid"] = false
			errs = append(errs, err.Error())
		}
	}
	if rows, ok := backup["groups"].([]any); ok {
		if _, err := prepareRestoreGroups(rows); err != nil {
			out["valid"] = false
			errs = append(errs, err.Error())
		}
	}
	out["counts"] = counts
	out["errors"] = errs
	out["warnings"] = warns
	if pv, _ := backup["productVersion"].(string); pv != "" && pv != aero.PanelVersion {
		warns = append(warns, "Backup is from version "+pv+", current version is "+aero.PanelVersion)
		out["warnings"] = warns
	}
	return out
}

func (s *PanelService) Restore(ctx context.Context, backup map[string]any, opts RestoreOptions, changedBy string) (map[string]int, error) {
	results := map[string]int{}
	isV1 := false
	if v, _ := backup["version"].(string); strings.TrimSpace(v) == "1.0" {
		isV1 = true
	}

	// Pre-validate all requested entity payloads BEFORE mutating any database rows.
	var preparedRoles []db.UpsertRoleFromBackupParams
	var preparedTemplates []db.UpsertTemplateFromBackupParams
	var preparedGroups []db.UpsertServerGroupFromBackupParams
	var err error
	if !isV1 && opts.RestoreRoles {
		if rows, ok := backup["roles"].([]any); ok {
			preparedRoles, err = prepareRestoreRoles(rows)
			if err != nil {
				return results, err
			}
		}
	}
	if !isV1 && opts.RestoreTemplates {
		if rows, ok := backup["templates"].([]any); ok {
			preparedTemplates, err = prepareRestoreTemplates(rows)
			if err != nil {
				return results, err
			}
		}
	}
	if !isV1 && opts.RestoreGroups {
		if rows, ok := backup["groups"].([]any); ok {
			preparedGroups, err = prepareRestoreGroups(rows)
			if err != nil {
				return results, err
			}
		}
	}

	if opts.RestoreSettings {
		if settingsMap, ok := backup["settings"].(map[string]any); ok {
			sanitized := sanitizeRestoreSettings(settingsMap)
			if s.Settings != nil {
				for k, v := range sanitized {
					if strings.EqualFold(k, "plugins.customSources") {
						if existingVal := s.Settings.Get(ctx, k); existingVal != nil {
							sanitized[k] = mergePreservedCustomSourceTokens(existingVal, v)
						}
					}
				}
			}
			if len(sanitized) > 0 {
				if err := s.Settings.SetMany(ctx, sanitized, changedBy); err != nil {
					return results, err
				}
			}
			results["settings"] = len(sanitized)
		}
	}
	if s.Q == nil || isV1 {
		return results, nil
	}

	if s.Roles != nil {
		defer s.Roles.Invalidate()
	}

	q := s.Q
	var tx pgx.Tx
	if s.Pool != nil {
		tx, err = s.Pool.Begin(ctx)
		if err != nil {
			return results, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		q = s.Q.WithTx(tx)
	}

	if opts.RestoreRoles && len(preparedRoles) > 0 {
		for _, params := range preparedRoles {
			if err := q.UpsertRoleFromBackup(ctx, params); err != nil {
				return results, err
			}
		}
		results["roles"] = len(preparedRoles)
	}
	if opts.RestoreTemplates && len(preparedTemplates) > 0 {
		for _, params := range preparedTemplates {
			if err := q.UpsertTemplateFromBackup(ctx, params); err != nil {
				return results, err
			}
		}
		results["templates"] = len(preparedTemplates)
	}
	if opts.RestoreGroups && len(preparedGroups) > 0 {
		for _, params := range preparedGroups {
			if err := q.UpsertServerGroupFromBackup(ctx, params); err != nil {
				return results, err
			}
		}
		results["groups"] = len(preparedGroups)
	}

	if tx != nil {
		if err := tx.Commit(ctx); err != nil {
			return results, err
		}
	}
	return results, nil
}
