package routes

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	schedsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestSchedulesRBACAndPerServerGroupACL(t *testing.T) {
	env := newRouteTestEnv(t)

	// Custom roles:
	// - settings-only: has settings.update only (NO servers.console / servers.execute / server_groups.update)
	// - scoped-op: has settings.update + servers.console + servers.execute, owns ONLY srv-a and grp-a.
	customRoles := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-settings", Slug: "settings-only", Permissions: []string{"settings.read", "settings.update"}, Hierarchy: 250},
		roles.Role{ID: "r-scoped-op", Slug: "scoped-op", Permissions: []string{"settings.read", "settings.update", "servers.console", "servers.execute"}, Hierarchy: 250},
	)
	env.deps.Roles = customRoles
	env.deps.Auth = auth.NewMiddleware(env.cfg, env.store, customRoles, env.deps.Audit)
	env.deps.ServersAccess = serverssvc.NewAccessService(env.store, customRoles)
	env.deps.Schedules = schedsvc.NewService(schedsvc.Deps{Queries: env.store.Queries})

	settingsOnlyID := "r-settings"
	settingsOnlySlug := "settings-only"
	scopedOpID := "r-scoped-op"
	scopedOpSlug := "scoped-op"
	ownerOp := "u-op"
	ownerVictim := "u-victim"

	env.db.onRowFn("GetUserWithRoleByID", func(args ...any) (any, error) {
		switch args[0].(string) {
		case "u-settings":
			return db.GetUserWithRoleByIDRow{ID: "u-settings", Username: "settings", IsActive: true, RoleID: &settingsOnlyID, RoleSlug: &settingsOnlySlug}, nil
		case "u-op":
			return db.GetUserWithRoleByIDRow{ID: "u-op", Username: "op", IsActive: true, RoleID: &scopedOpID, RoleSlug: &scopedOpSlug}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		switch args[0].(string) {
		case "u-settings":
			return []any{&settingsOnlySlug, []byte(`[]`)}, nil
		case "u-op":
			return []any{&scopedOpSlug, []byte(`[]`)}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetServerAccessContext", func(args ...any) (any, error) {
		srvID := args[1].(string)
		switch srvID {
		case "srv-a":
			return db.GetServerAccessContextRow{ServerOwnerID: &ownerOp}, nil
		case "srv-b":
			return db.GetServerAccessContextRow{ServerOwnerID: &ownerVictim}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetGroupAccessContext", func(args ...any) (any, error) {
		grpID := args[1].(string)
		switch grpID {
		case "grp-a":
			return db.GetGroupAccessContextRow{OwnerID: &ownerOp}, nil
		case "grp-b":
			return db.GetGroupAccessContextRow{OwnerID: &ownerVictim}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	tasks := map[string]db.ScheduledTask{}
	srvB := "srv-b"
	tasks["task-victim"] = db.ScheduledTask{
		ID:          "task-victim",
		Name:        "Victim Task",
		CronExpr:    "@hourly",
		Timezone:    "UTC",
		TargetType:  "server",
		TargetID:    &srvB,
		Action:      "console_command",
		PayloadJson: []byte(`{"command":"say hi"}`),
		Enabled:     true,
	}
	env.db.onRowFn("InsertScheduledTask", func(args ...any) (any, error) {
		t := db.ScheduledTask{
			ID: args[0].(string), Name: args[1].(string), CronExpr: args[2].(string),
			Timezone: args[3].(string), TargetType: args[4].(string), TargetID: args[5].(*string),
			Action: args[6].(string), PayloadJson: args[7].([]byte), Enabled: args[8].(bool),
		}
		tasks[t.ID] = t
		return t, nil
	})
	env.db.onRowFn("GetScheduledTaskByID", func(args ...any) (any, error) {
		t, ok := tasks[args[0].(string)]
		if !ok {
			return nil, pgx.ErrNoRows
		}
		return t, nil
	})

	r := env.router(func(api chi.Router) {
		env.deps.RegisterSchedules(api)
	})

	settingsTok := env.sign("u-settings", "settings-only", "r-settings", "settings.read", "settings.update")
	opTok := env.sign("u-op", "scoped-op", "r-scoped-op", "settings.read", "settings.update", "servers.console", "servers.execute")

	t.Run("user with only settings.update cannot create fleet console_command schedule", func(t *testing.T) {
		rec := doReq(r, http.MethodPost, "/api/schedules", settingsTok, map[string]any{
			"name":       "Fleet RCE",
			"cronExpr":   "@hourly",
			"timezone":   "UTC",
			"targetType": "fleet",
			"action":     "console_command",
			"payload":    map[string]any{"command": "op attacker"},
		})
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})

	t.Run("scoped operator cannot create fleet or tag schedule", func(t *testing.T) {
		for _, targetType := range []string{"fleet", "tag"} {
			body := map[string]any{
				"name":       "Broad Schedule",
				"cronExpr":   "@hourly",
				"timezone":   "UTC",
				"targetType": targetType,
				"action":     "console_command",
				"payload":    map[string]any{"command": "say hi"},
			}
			if targetType == "tag" {
				body["targetId"] = "tag-1"
			}
			rec := doReq(r, http.MethodPost, "/api/schedules", opTok, body)
			assert.Equal(t, http.StatusForbidden, rec.Code, "targetType=%s body=%s", targetType, rec.Body.String())
		}
	})

	t.Run("scoped operator can schedule owned server srv-a, denied on victim server srv-b and unauthorized transferGroupId", func(t *testing.T) {
		// Allowed on srv-a.
		recOK := doReq(r, http.MethodPost, "/api/schedules", opTok, map[string]any{
			"name":       "Owned Console",
			"cronExpr":   "@hourly",
			"timezone":   "UTC",
			"targetType": "server",
			"targetId":   "srv-a",
			"action":     "console_command",
			"payload":    map[string]any{"command": "say restart soon"},
		})
		assert.Equal(t, http.StatusCreated, recOK.Code, "body=%s", recOK.Body.String())

		// Denied on victim server srv-b.
		recVictim := doReq(r, http.MethodPost, "/api/schedules", opTok, map[string]any{
			"name":       "Victim Console",
			"cronExpr":   "@hourly",
			"timezone":   "UTC",
			"targetType": "server",
			"targetId":   "srv-b",
			"action":     "console_command",
			"payload":    map[string]any{"command": "stop"},
		})
		assert.Equal(t, http.StatusForbidden, recVictim.Code, "body=%s", recVictim.Body.String())

		// Denied when graceful_restart references unauthorized transferGroupId.
		recTransfer := doReq(r, http.MethodPost, "/api/schedules", opTok, map[string]any{
			"name":       "Cross Tenant Transfer",
			"cronExpr":   "@hourly",
			"timezone":   "UTC",
			"targetType": "server",
			"targetId":   "srv-a",
			"action":     "graceful_restart",
			"payload":    map[string]any{"evacuatePlayers": true, "transferGroupId": "grp-b"},
		})
		assert.Equal(t, http.StatusForbidden, recTransfer.Code, "body=%s", recTransfer.Body.String())

		// Denied template_rollout without server_groups.update permission.
		recRollout := doReq(r, http.MethodPost, "/api/schedules", opTok, map[string]any{
			"name":       "Unauthorized Rollout",
			"cronExpr":   "@hourly",
			"timezone":   "UTC",
			"targetType": "group",
			"targetId":   "grp-a",
			"action":     "template_rollout",
		})
		assert.Equal(t, http.StatusForbidden, recRollout.Code, "body=%s", recRollout.Body.String())
	})

	t.Run("scoped operator cannot trigger, patch, or delete victim schedule", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/schedules/task-victim/run", opTok, nil).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPatch, "/api/schedules/task-victim", opTok, map[string]any{"name": "Hijack"}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/schedules/task-victim", opTok, nil).Code)
	})
}
