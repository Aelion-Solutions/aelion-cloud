package routes

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/health"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestRoutesCoreHelpers(t *testing.T) {
	t.Run("decodeJSON nil body and malformed JSON", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Body = nil
		var dst map[string]any
		assert.False(t, decodeJSON(rec, req, &dst))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{bad"))
		assert.False(t, decodeJSON(rec2, req2, &dst))
		assert.Equal(t, http.StatusBadRequest, rec2.Code)
	})

	t.Run("validationFailed and expressField helpers", func(t *testing.T) {
		rec := httptest.NewRecorder()
		validationFailed(rec, expressFieldErrors(expressField("name", "")))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		env := parseEnvelope(t, rec)
		require.NotNil(t, env.Error)
		assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
		assert.NotNil(t, env.Error.Details)
	})

	t.Run("handleServiceErr status mappings", func(t *testing.T) {
		cases := []struct {
			code       string
			msg        string
			wantStatus int
		}{
			{"NOT_FOUND", "User not found", http.StatusNotFound},
			{"CONFLICT", "Duplicate", http.StatusConflict},
			{"INVALID_PASSWORD", "Wrong", http.StatusUnauthorized},
			{"PROTECTED_USER", "Protected", http.StatusForbidden},
			{"GROUP_MANAGED_SERVER", "Managed", http.StatusForbidden},
			{"FILE_NODE_UNAVAILABLE", "Offline", http.StatusServiceUnavailable},
			{"VALIDATION_ERROR", "Bad", http.StatusBadRequest},
			{"NO_AVAILABLE_PORTS", "None", http.StatusBadRequest},
			{"ONLINE_MODE_BLOCKED", "Blocked", http.StatusBadRequest},
			{"UNEXPECTED_CODE", "Boom", http.StatusInternalServerError},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			handleServiceErr(rec, common.Err(tc.msg, tc.code))
			assert.Equal(t, tc.wantStatus, rec.Code, "code=%s", tc.code)
		}
	})

	t.Run("isValidEmail", func(t *testing.T) {
		assert.True(t, isValidEmail("user@example.com"))
		assert.False(t, isValidEmail("not-an-email"))
	})

	t.Run("maybeInitSecrets generates once for admin and skips otherwise", func(t *testing.T) {
		env := newRouteTestEnv(t)
		assert.Nil(t, env.deps.maybeInitSecrets("viewer"))

		key := env.deps.maybeInitSecrets("admin")
		require.NotNil(t, key)
		assert.NotEmpty(t, *key)

		// Second call sees existing secrets file and returns nil.
		assert.Nil(t, env.deps.maybeInitSecrets("admin"))
	})
}

func TestHealthRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	health.ClearCache()

	// Nil guard does not panic.
	(&Deps{}).RegisterHealth(chi.NewRouter())

	r := env.router(func(api chi.Router) { env.deps.RegisterHealth(api) })
	adminTok := env.adminToken()
	viewerTok := env.viewerToken()

	t.Run("public liveness and root", func(t *testing.T) {
		rec := doReq(r, http.MethodGet, "/api/health", "", nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"status":"ok"`)

		recLive := doReq(r, http.MethodGet, "/api/health/live", "", nil)
		assert.Equal(t, http.StatusOK, recLive.Code)
		assert.Contains(t, recLive.Body.String(), `"alive"`)
	})

	t.Run("readiness reflects offline test DB pool as 503", func(t *testing.T) {
		env.db.onRow("CountNodes", int64(0), nil)
		rec := doReq(r, http.MethodGet, "/api/health/ready", "", nil)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		envBody := parseEnvelope(t, rec)
		require.NotNil(t, envBody.Error)
		assert.Equal(t, "NOT_READY", envBody.Error.Code)
	})

	t.Run("authenticated health diagnostics and cache clear", func(t *testing.T) {
		now := time.Now().UTC()
		status := db.PersistedNodeStatusMAINTENANCE
		env.db.onRows("ListNodesHealth", []db.ListNodesHealthRow{
			{ID: "n1", Name: "Node 1", Status: &status, LastHeartbeat: &now, IsRegistered: true},
		}, nil)
		env.db.onRow("CountNodes", int64(1), nil)
		env.db.onRow("CountServers", int64(2), nil)

		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/health/nodes", "", nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/health/nodes", viewerTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/health/system", viewerTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/health/detailed", viewerTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/health/cache", viewerTok, nil).Code)

		// Cache clear requires settings.update.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/health/cache/clear", viewerTok, map[string]any{"cache": "all"}).Code)
		recClear := doReq(r, http.MethodPost, "/api/health/cache/clear", adminTok, map[string]any{"cache": "detailed"})
		assert.Equal(t, http.StatusOK, recClear.Code)
		assert.Contains(t, recClear.Body.String(), "detailed")

		// NodeHealth DB error returns 500.
		env.db.onRows("ListNodesHealth", nil, errors.New("db fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/health/nodes", viewerTok, nil).Code)
	})
}

func TestBackupAndSoftwareVersionRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	(&Deps{}).RegisterBackup(chi.NewRouter())

	r := env.router(func(api chi.Router) {
		env.deps.RegisterBackup(api)
		env.deps.RegisterSoftwareVersions(api)
	})
	adminTok := env.adminToken()
	viewerTok := env.viewerToken()

	t.Run("lenSlice helper", func(t *testing.T) {
		assert.Equal(t, 2, lenSlice([]any{"a", "b"}))
		assert.Equal(t, 0, lenSlice("not-a-slice"))
	})

	t.Run("backup export, validate, and restore", func(t *testing.T) {
		// Export full succeeds with empty tables.
		rec := doReq(r, http.MethodGet, "/api/backup/full", adminTok, nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/backup/full", viewerTok, nil).Code)

		// Validate backup.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/backup/validate", adminTok, "{bad").Code)
		recVal := doReq(r, http.MethodPost, "/api/backup/validate", adminTok, map[string]any{
			"backup": map[string]any{"version": "1.0", "exportedAt": time.Now().UTC().Format(time.RFC3339)},
		})
		assert.Equal(t, http.StatusOK, recVal.Code)

		// Restore rejects invalid JSON or missing version/exportedAt.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/backup/restore", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/backup/restore", adminTok, map[string]any{
			"backup": map[string]any{"version": "1.0"},
		}).Code)

		// Restore succeeds with valid backup header.
		recRest := doReq(r, http.MethodPost, "/api/backup/restore", adminTok, map[string]any{
			"backup": map[string]any{
				"version": "1.0", "exportedAt": "2026-01-01T00:00:00Z", "exportedBy": "admin",
			},
			"options": map[string]any{},
		})
		assert.Equal(t, http.StatusOK, recRest.Code)
		assert.Contains(t, recRest.Body.String(), "Backup restored successfully")

		// Export error path when DB fails.
		env.db.onRows("ListUsersWithRole", nil, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/backup/full", adminTok, nil).Code)
	})

	t.Run("software versions cache hit and unsupported software", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodGet, "/api/software-versions/unknown-engine", "", nil).Code)

		// Pre-populate Redis cache so CachedList returns deterministically without upstream network.
		cached, _ := json.Marshal([]map[string]string{{"version": "1.21.4", "label": "Minecraft 1.21.4"}})
		require.NoError(t, env.mr.Set("software-versions:paper", string(cached)))
		rec := doReq(r, http.MethodGet, "/api/software-versions/paper", "", nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "1.21.4")
	})
}

func TestClientHealthRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	(&Deps{}).RegisterClientHealth(chi.NewRouter())

	r := env.router(func(api chi.Router) { env.deps.RegisterClientHealth(api) })
	adminTok := env.adminToken()
	viewerTok := env.viewerToken()

	t.Run("ingest single event and batch", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/client-health/event", adminTok, "{bad").Code)
		recInvalid := doReq(r, http.MethodPost, "/api/client-health/event", adminTok, map[string]any{"eventType": "bogus"})
		assert.Equal(t, http.StatusBadRequest, recInvalid.Code)

		recOK := doReq(r, http.MethodPost, "/api/client-health/event", adminTok, map[string]any{
			"eventType": "error", "endpoint": "/api/servers", "errorMessage": "timeout",
		})
		assert.Equal(t, http.StatusCreated, recOK.Code)

		// Batch validation + success + error.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/client-health/batch", adminTok, map[string]any{"events": []any{}}).Code)
		recBatch := doReq(r, http.MethodPost, "/api/client-health/batch", adminTok, map[string]any{
			"events": []map[string]any{{"eventType": "warning", "endpoint": "/api/nodes"}},
		})
		assert.Equal(t, http.StatusCreated, recBatch.Code)

		env.db.onExec("InsertClientHealthEvent", 0, errors.New("write fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/client-health/event", adminTok, map[string]any{"eventType": "error"}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/client-health/batch", adminTok, map[string]any{
			"events": []map[string]any{{"eventType": "error"}},
		}).Code)
	})

	t.Run("stats and cleanup", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/client-health/stats?period=24h", viewerTok, nil).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/client-health/cleanup", viewerTok, nil).Code)

		env.db.onExec("DeleteClientHealthEventsBefore", 7, nil)
		recClean := doReq(r, http.MethodDelete, "/api/client-health/cleanup?olderThan=30d", adminTok, nil)
		assert.Equal(t, http.StatusOK, recClean.Code)
		assert.Contains(t, recClean.Body.String(), `"deleted":7`)

		env.db.onExec("DeleteClientHealthEventsBefore", 0, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/client-health/cleanup", adminTok, nil).Code)
	})
}

func TestTagsRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	(&Deps{}).RegisterTags(chi.NewRouter())

	r := env.router(func(api chi.Router) { env.deps.RegisterTags(api) })
	adminTok := env.adminToken()
	now := time.Now().UTC()

	t.Run("handleTagsErr status mapping", func(t *testing.T) {
		for code, want := range map[string]int{
			"NOT_FOUND":        http.StatusNotFound,
			"CONFLICT":         http.StatusConflict,
			"VALIDATION_ERROR": http.StatusBadRequest,
			"INTERNAL":         http.StatusInternalServerError,
		} {
			rec := httptest.NewRecorder()
			handleTagsErr(rec, code, "Tag not found")
			assert.Equal(t, want, rec.Code)
		}
	})

	t.Run("CRUD lifecycle and error branches", func(t *testing.T) {
		env.db.onRows("ListTags", []db.Tag{{ID: "t1", Name: "prod", Color: "#ff0000", CreatedAt: now, UpdatedAt: now}}, nil)
		recList := doReq(r, http.MethodGet, "/api/tags", adminTok, nil)
		assert.Equal(t, http.StatusOK, recList.Code)
		assert.Contains(t, recList.Body.String(), "prod")

		env.db.onRows("ListTags", nil, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/tags", adminTok, nil).Code)

		// Create validation + success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/tags", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/tags", adminTok, map[string]any{"name": "prod", "color": "nothex"}).Code)

		env.db.onRow("InsertTag", db.Tag{ID: "t1", Name: "prod", Color: "#d73a4a", CreatedAt: now, UpdatedAt: now}, nil)
		recCreate := doReq(r, http.MethodPost, "/api/tags", adminTok, map[string]any{"name": "prod", "color": "#d73a4a"})
		assert.Equal(t, http.StatusCreated, recCreate.Code)

		// Get missing & found.
		env.db.onRow("GetTagByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/tags/missing", adminTok, nil).Code)
		env.db.onRow("GetTagByID", db.Tag{ID: "t1", Name: "prod", Color: "#d73a4a", CreatedAt: now, UpdatedAt: now}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/tags/t1", adminTok, nil).Code)

		// Update validation + success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/tags/t1", adminTok, "{bad").Code)
		env.db.onRow("UpdateTag", db.Tag{ID: "t1", Name: "staging", Color: "#00ff00", CreatedAt: now, UpdatedAt: now}, nil)
		recUpd := doReq(r, http.MethodPut, "/api/tags/t1", adminTok, map[string]any{"name": "staging", "color": "#00ff00"})
		assert.Equal(t, http.StatusOK, recUpd.Code)

		// Delete not found & success.
		env.db.onRow("GetTagByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/tags/missing", adminTok, nil).Code)
		env.db.onRow("GetTagByID", db.Tag{ID: "t1", Name: "staging", Color: "#00ff00", CreatedAt: now, UpdatedAt: now}, nil)
		env.db.onExec("DeleteTag", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/tags/t1", adminTok, nil).Code)
	})
}

func TestLogsRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	(&Deps{}).RegisterLogs(chi.NewRouter())

	r := env.router(func(api chi.Router) { env.deps.RegisterLogs(api) })
	adminTok := env.adminToken()

	t.Run("query helpers", func(t *testing.T) {
		q := map[string][]string{"limit": {"25"}, "bad": {"abc"}, "multi": {"a,b"}, "arr": {"x", "y"}}
		assert.Equal(t, 25, queryInt(q, "limit", 50))
		assert.Equal(t, 50, queryInt(q, "bad", 50))
		assert.Equal(t, 50, queryInt(q, "missing", 50))
		assert.Equal(t, []string{"a", "b"}, queryMulti(q, "multi"))
		assert.Equal(t, []string{"x", "y"}, queryMulti(q, "arr"))
		assert.Nil(t, queryMulti(q, "none"))
		assert.Equal(t, `{"k":1}`, string(mustJSON(map[string]int{"k": 1})))
	})

	t.Run("audit, system, create, cleanup, and export endpoints", func(t *testing.T) {
		now := time.Now().UTC()
		env.db.onRow("CountAuditLogs", int64(1), nil)
		env.db.onRow("CountAuditLogsTotal", int64(1), nil)
		env.db.onRow("CountAuditLogsSince", int64(1), nil)
		env.db.onRows("ListAuditLogs", []db.AuditLog{{ID: "a1", Action: "login", Resource: "auth", CreatedAt: now}}, nil)
		env.db.onRow("CountSystemLogs", int64(1), nil)
		env.db.onRow("CountSystemLogsTotal", int64(1), nil)
		env.db.onRow("CountSystemLogsSinceByLevel", int64(0), nil)
		env.db.onRows("ListSystemLogs", []db.SystemLog{{ID: "s1", Source: db.LogSourceAPI, Level: db.LogLevelINFO, Message: "started", Timestamp: now}}, nil)
		env.db.onRow("InsertSystemLog", db.SystemLog{ID: "s2", Source: db.LogSourceAPI, Level: db.LogLevelINFO, Message: "hi", Timestamp: now}, nil)
		env.db.onExec("DeleteAuditLogsBefore", 4, nil)
		env.db.onExec("DeleteSystemLogsBefore", 9, nil)

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/logs/audit?action=login,logout&limit=10", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/logs/audit/stats", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/logs/system?source=api&level=info", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/logs/system/stats", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/logs/system", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/logs/system", adminTok, map[string]any{
			"source": "api", "level": "info", "message": "hi",
		}).Code)

		recDelAudit := doReq(r, http.MethodDelete, "/api/logs/audit?olderThanDays=30", adminTok, nil)
		assert.Equal(t, http.StatusOK, recDelAudit.Code)
		assert.Contains(t, recDelAudit.Body.String(), `"deleted":4`)

		recDelSys := doReq(r, http.MethodDelete, "/api/logs/system?olderThanDays=14", adminTok, nil)
		assert.Equal(t, http.StatusOK, recDelSys.Code)
		assert.Contains(t, recDelSys.Body.String(), `"deleted":9`)

		// Export JSON and CSV.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/logs/export", adminTok, "{bad").Code)
		recJSON := doReq(r, http.MethodPost, "/api/logs/export", adminTok, map[string]any{
			"format": "json", "includeAudit": true, "includeSystem": true,
		})
		assert.Equal(t, http.StatusOK, recJSON.Code)
		assert.Contains(t, recJSON.Body.String(), "auditLogs")

		recCSV := doReq(r, http.MethodPost, "/api/logs/export", adminTok, map[string]any{
			"format": "csv", "includeAudit": true, "includeSystem": true,
		})
		assert.Equal(t, http.StatusOK, recCSV.Code)
		assert.Equal(t, "text/csv", recCSV.Header().Get("Content-Type"))

		// Error paths.
		env.db.onRows("ListAuditLogs", nil, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/logs/audit", adminTok, nil).Code)
		env.db.onRows("ListSystemLogs", nil, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/logs/system", adminTok, nil).Code)
		env.db.onExec("DeleteAuditLogsBefore", 0, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/logs/audit", adminTok, nil).Code)
		env.db.onExec("DeleteSystemLogsBefore", 0, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/logs/system", adminTok, nil).Code)
	})
}

func TestPluginsAelionEndpoints(t *testing.T) {
	env := newRouteTestEnv(t)
	dataDir := t.TempDir()
	env.deps.Plugins = plugins.NewService(env.store.Queries, env.deps.Nodes.Manager(), env.deps.Settings, "", dataDir)
	r := env.router(func(api chi.Router) { env.deps.RegisterPlugins(api) })
	adminTok := env.adminToken()

	t.Run("GET /api/plugins/aelion lists packages and cache status", func(t *testing.T) {
		rec := doReq(r, http.MethodGet, "/api/plugins/aelion", adminTok, nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"packages"`)
	})

	t.Run("POST /api/plugins/aelion/{packageId}/prefetch unknown vs enqueued", func(t *testing.T) {
		recUnknown := doReq(r, http.MethodPost, "/api/plugins/aelion/unknown/prefetch", adminTok, nil)
		assert.Equal(t, http.StatusNotFound, recUnknown.Code)

		// Enqueue with offline test pool returns 500 JOB_CREATE_FAILED cleanly.
		recFail := doReq(r, http.MethodPost, "/api/plugins/aelion/aero/prefetch", adminTok, nil)
		assert.Equal(t, http.StatusInternalServerError, recFail.Code)
	})

	t.Run("DELETE cache version and clear cache", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/plugins/aelion/unknown/cache/1.0.0", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/plugins/aelion/aero/cache/..bad", adminTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/plugins/aelion/aero/cache/9.9.9", adminTok, nil).Code)

		// Seed a cached version dir and delete it cleanly.
		verDir := filepath.Join(dataDir, "aero-plugins", "aero", "1.0.0")
		require.NoError(t, os.MkdirAll(verDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(verDir, "aero-paper-1.0.0.jar"), []byte("jar"), 0o600))
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/plugins/aelion/aero/cache/1.0.0", adminTok, nil).Code)

		// Clear cache invalid mode, unknown package, and valid mode.
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/plugins/aelion/unknown/cache?mode=all", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/plugins/aelion/aero/cache?mode=bogus", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/plugins/aelion/aero/cache?mode=all", adminTok, nil).Code)
	})
}
