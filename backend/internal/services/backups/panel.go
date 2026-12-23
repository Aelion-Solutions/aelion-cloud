package backups

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// PanelService ports backend/routes/backup.ts panel export/restore.
type PanelService struct {
	Q        *db.Queries
	Settings *settings.Service
	Roles    *roles.Service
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
		"settings":   allSettings,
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
			"defaultConfig": jsonRawString(t.DefaultConfig),
			"defaultRam":    t.DefaultRam,
			"defaultDisk":   t.DefaultDisk,
			"defaultCores":  t.DefaultCores,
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
			"serverConfig":       jsonValueOrNil(g.ServerConfig),
			"nodeSelector":       jsonValueOrNil(g.NodeSelector),
			"playerDistribution": string(g.PlayerDistribution),
			"status":             string(g.Status),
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
	if opts.RestoreSettings {
		if settingsMap, ok := backup["settings"].(map[string]any); ok {
			if err := s.Settings.SetMany(ctx, settingsMap, changedBy); err != nil {
				return results, err
			}
			results["settings"] = len(settingsMap)
		}
	}
	if s.Q == nil {
		return results, nil
	}
	if opts.RestoreRoles {
		if rows, ok := backup["roles"].([]any); ok {
			n, err := restoreRoles(ctx, s.Q, rows)
			if err != nil {
				return results, err
			}
			results["roles"] = n
		}
	}
	if opts.RestoreTemplates {
		if rows, ok := backup["templates"].([]any); ok {
			n, err := restoreTemplates(ctx, s.Q, rows)
			if err != nil {
				return results, err
			}
			results["templates"] = n
		}
	}
	if opts.RestoreGroups {
		if rows, ok := backup["groups"].([]any); ok {
			n, err := restoreGroups(ctx, s.Q, rows)
			if err != nil {
				return results, err
			}
			results["groups"] = n
		}
	}
	return results, nil
}
