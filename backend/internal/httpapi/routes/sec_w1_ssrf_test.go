package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type aeroStubGroups struct {
	res aerosvc.GroupCreateResult
}

func (g *aeroStubGroups) CreateGroup(_ context.Context, _ aerosvc.GroupCreateInput) (aerosvc.GroupCreateResult, *common.ServiceError) {
	return g.res, nil
}

func TestSecW1OffsiteSnapshotsSettingsAndJobsSourcePath(t *testing.T) {
	env := newRouteTestEnv(t)
	env.deps.Secrets.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	s3Uploader := &serverssvc.S3OffsiteUploader{}
	env.deps.OffsiteUploader = s3Uploader

	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerSnapshots(sr) })
		env.deps.RegisterJobs(api)
	})
	adminTok := env.adminToken()

	srv := db.Server{ID: "s1", Name: "Survival", NodeID: "n1", Status: db.ServerStatusSTOPPED}
	env.db.onRow("GetServerByID", srv, nil)

	// 1. SSRF endpoints rejected on PUT /api/servers/{id}/backups/settings.
	for _, badEP := range []string{
		"http://169.254.169.254",
		"http://127.0.0.1:9000",
		"http://metadata.google.internal",
		"file:///etc/passwd",
	} {
		rec := doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, map[string]any{
			"offsiteEnabled": true,
			"offsiteTarget":  "minio",
			"offsiteConfig": map[string]any{
				"bucket":          "backups",
				"endpoint":        badEP,
				"accessKeyId":     "ak",
				"secretAccessKey": "my-secret",
			},
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code, "endpoint=%s body=%s", badEP, rec.Body.String())
	}

	// 2. Saving offsiteConfig encrypts secretAccessKey at rest and redacts API response.
	var storedOffsiteRaw []byte
	env.db.onRow("GetServerBackupSettings", nil, pgx.ErrNoRows)
	env.db.onRowFn("UpdateServerBackupSettings", func(args ...any) (any, error) {
		storedOffsiteRaw = args[8].([]byte)
		return db.UpdateServerBackupSettingsRow{
			ID:                     "s1",
			SnapshotOffsiteEnabled: true,
			SnapshotOffsiteConfig:  storedOffsiteRaw,
		}, nil
	})
	recSave := doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, map[string]any{
		"offsiteEnabled": true,
		"offsiteTarget":  "s3",
		"offsiteConfig": map[string]any{
			"bucket":          "backups",
			"accessKeyId":     "ak",
			"secretAccessKey": "super-secret-s3-key",
		},
	})
	require.Equal(t, http.StatusOK, recSave.Code, recSave.Body.String())
	assert.NotContains(t, recSave.Body.String(), "super-secret-s3-key")
	assert.Contains(t, recSave.Body.String(), serverssvc.OffsiteSecretPlaceholder)

	storedMap := serverssvc.ParseOffsiteConfig(storedOffsiteRaw)
	storedCipher, _ := storedMap["secretAccessKey"].(string)
	assert.True(t, secrets.IsRecoverableSecretCiphertext(storedCipher), "stored secret must be encrypted, got %q", storedCipher)
	assert.NotContains(t, storedCipher, "super-secret-s3-key")

	// 3. Re-saving with placeholder preserves existing encrypted secret.
	env.db.onRow("GetServerBackupSettings", db.GetServerBackupSettingsRow{
		ID: "s1", SnapshotOffsiteConfig: storedOffsiteRaw,
	}, nil)
	recUpdate := doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, map[string]any{
		"offsiteConfig": map[string]any{
			"bucket":          "backups-renamed",
			"accessKeyId":     "ak",
			"secretAccessKey": serverssvc.OffsiteSecretPlaceholder,
		},
	})
	require.Equal(t, http.StatusOK, recUpdate.Code, recUpdate.Body.String())
	preservedMap := serverssvc.ParseOffsiteConfig(storedOffsiteRaw)
	assert.Equal(t, storedCipher, preservedMap["secretAccessKey"])

	// 4. POST /api/jobs with OFFSITE_BACKUP_UPLOAD rejects caller-supplied sourcePath with 400.
	recExfil := doReq(r, http.MethodPost, "/api/jobs", adminTok, map[string]any{
		"type":       string(db.JobTypeOFFSITEBACKUPUPLOAD),
		"resourceId": "s1",
		"payload": map[string]any{
			"snapshotId": "snap-1",
			"sourcePath": "/etc/passwd",
		},
	})
	assert.Equal(t, http.StatusBadRequest, recExfil.Code, recExfil.Body.String())
	assert.Equal(t, "VALIDATION_ERROR", parseEnvelope(t, recExfil).Error.Code)
}

func TestSecW1CustomPluginInstallIDORAndGroupManagedGuard(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterPlugins(api) })

	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "operator", "r-op", "servers.execute")
	viewerTok := env.sign("viewer-mem", "operator", "r-op", "servers.execute")
	operatorTok := env.sign("op-mem", "operator", "r-op", "servers.execute")

	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		slug := "operator"
		return []any{&slug, []byte(`[]`)}, nil
	})
	viewerLevel := db.ServerAccessLevelVIEWER
	opLevel := db.ServerAccessLevelOPERATOR
	env.db.onRowFn("GetServerAccessContext", func(args ...any) (any, error) {
		if len(args) < 2 {
			return nil, pgx.ErrNoRows
		}
		uid, sid := args[0].(string), args[1].(string)
		switch {
		case uid == "viewer-mem" && sid == "s-standalone":
			return db.GetServerAccessContextRow{ServerMemberLevel: &viewerLevel}, nil
		case uid == "op-mem" && (sid == "s-standalone" || sid == "s-group"):
			return db.GetServerAccessContextRow{ServerMemberLevel: &opLevel}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	env.db.onRowFn("GetServerByID", func(args ...any) (any, error) {
		if len(args) == 0 {
			return nil, pgx.ErrNoRows
		}
		switch args[0].(string) {
		case "s-standalone":
			return db.Server{ID: "s-standalone", Name: "Solo", NodeID: "n1", Software: db.ServerSoftwarePAPER, ManagementType: db.ServerManagementTypeSTANDALONE}, nil
		case "s-group":
			return db.Server{ID: "s-group", Name: "Ephemeral", NodeID: "n1", Software: db.ServerSoftwarePAPER, ManagementType: db.ServerManagementTypeGROUP}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	// Outsider with servers.execute -> 403 FORBIDDEN (IDOR blocked!).
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/plugins/custom/src1/install/s-standalone", outsiderTok, nil).Code)
	// Viewer-only member -> 403 FORBIDDEN (Operator access required!).
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/plugins/custom/src1/install/s-standalone", viewerTok, nil).Code)
	// Group-managed server -> 403 GROUP_MANAGED_SERVER (even for admin or operator!).
	recGrpOp := doReq(r, http.MethodPost, "/api/plugins/custom/src1/install/s-group", operatorTok, nil)
	assert.Equal(t, http.StatusForbidden, recGrpOp.Code)
	assert.Equal(t, "GROUP_MANAGED_SERVER", parseEnvelope(t, recGrpOp).Error.Code)
	recGrpAdm := doReq(r, http.MethodPost, "/api/plugins/custom/src1/install/s-group", adminTok, nil)
	assert.Equal(t, http.StatusForbidden, recGrpAdm.Code)
	// Missing server for admin -> 404 NOT_FOUND.
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/plugins/custom/src1/install/s-missing", adminTok, nil).Code)
	// Authorized operator on standalone server passes ACL (reaches PLUGIN_UNKNOWN -> 404).
	recAllowed := doReq(r, http.MethodPost, "/api/plugins/custom/missing-src/install/s-standalone", operatorTok, nil)
	assert.Equal(t, http.StatusNotFound, recAllowed.Code)
	assert.Equal(t, "PLUGIN_UNKNOWN", parseEnvelope(t, recAllowed).Error.Code)
}

func TestSecW1AeroGroupRouteRequiresProxySoftware(t *testing.T) {
	env := newRouteTestEnv(t)
	env.deps.AeroCreator = aerosvc.NewCreator(
		env.store.Queries,
		env.deps.Servers,
		&aeroStubGroups{res: aerosvc.GroupCreateResult{ID: "grp-1", Name: "Lobby", Status: "ACTIVE"}},
		env.deps.ServersAccess,
		env.deps.Topology,
		env.deps.Audit,
	)
	r := env.router(func(api chi.Router) { env.deps.RegisterAeroV1(api) })

	ownerID := "admin-1"
	payload := map[string]any{"name": "Lobby", "templateId": "tpl-1", "type": "LOBBY"}

	// Backend PAPER server token MUST receive 400 INVALID_PROXY.
	env.db.onRow("FindServerByAeroTokenHash", db.FindServerByAeroTokenHashRow{
		ID: "paper-1", Name: "Paper1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING,
	}, nil)
	env.db.onRow("GetServerByID", db.Server{
		ID: "paper-1", Name: "Paper1", Software: db.ServerSoftwarePAPER, OwnerID: &ownerID,
	}, nil)
	recBackend := doReq(r, http.MethodPost, "/api/aero/v1/groups", "paper-token", payload)
	assert.Equal(t, http.StatusBadRequest, recBackend.Code, recBackend.Body.String())
	assert.Contains(t, recBackend.Body.String(), "INVALID_PROXY")

	// Proxy VELOCITY server token succeeds with 201 Created.
	env.db.onRow("FindServerByAeroTokenHash", db.FindServerByAeroTokenHashRow{
		ID: "vel-1", Name: "Velocity1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING,
	}, nil)
	env.db.onRow("GetServerByID", db.Server{
		ID: "vel-1", Name: "Velocity1", Software: db.ServerSoftwareVELOCITY, OwnerID: &ownerID,
	}, nil)
	recProxy := doReq(r, http.MethodPost, "/api/aero/v1/groups", "vel-token", payload)
	assert.Equal(t, http.StatusCreated, recProxy.Code, recProxy.Body.String())
}

func TestSecW1JobsAPIKeyScopeOwnershipAndCleanupBounds(t *testing.T) {
	env := newRouteTestEnv(t)
	env.rolesSvc = roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-op", Slug: "operator", Permissions: []string{"jobs.read", "jobs.delete"}, Hierarchy: 200},
	)
	env.deps.Roles = env.rolesSvc
	env.deps.Auth = auth.NewMiddleware(env.cfg, env.store, env.rolesSvc, env.deps.Audit)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterJobs(api)
		env.deps.RegisterLogs(api)
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterOrphans(sr) })
	})

	now := time.Now().UTC()
	otherOwner := "other-user"
	opOwner := "op-1"
	otherJob := db.Job{ID: "j-other", Type: db.JobTypeNODESYNC, Status: db.JobStatusPENDING, Payload: []byte(`{}`), CreatedBy: &otherOwner, CreatedAt: now}
	opJob := db.Job{ID: "j-op", Type: db.JobTypeNODESYNC, Status: db.JobStatusPENDING, Payload: []byte(`{}`), CreatedBy: &opOwner, CreatedAt: now}

	env.db.onRowFn("GetJobByID", func(args ...any) (any, error) {
		if len(args) == 0 {
			return nil, pgx.ErrNoRows
		}
		switch args[0].(string) {
		case "j-other":
			return otherJob, nil
		case "j-op":
			return opJob, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	// Helper to authenticate as an admin-owned API key with explicit restricted permissions.
	registerAPIKey := func(rawKey string, perms []string) {
		keyHash := auth.HashAPIKey(auth.StripAPIKeyPrefix(rawKey))
		permsJSON, _ := json.Marshal(perms)
		adminSlug := "admin"
		adminRoleID := "r-admin"
		env.db.onRowFn("GetActiveAPIKeyByHash", func(args ...any) (any, error) {
			if len(args) > 0 && args[0] == keyHash {
				return db.ApiKey{ID: "k-1", UserID: "admin-1", KeyHash: keyHash, Permissions: permsJSON, IsActive: true}, nil
			}
			return nil, pgx.ErrNoRows
		})
		env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
			ID: "admin-1", Username: "admin", IsActive: true, RoleID: &adminRoleID, RoleSlug: &adminSlug, Permissions: []byte(`["*"]`),
		}, nil)
	}

	// P2-23a: Admin-owned API key scoped only to ["jobs.read"] CANNOT read another user's job!
	scopedReadKey := "ae_scoped_read_only_key"
	registerAPIKey(scopedReadKey, []string{"jobs.read"})
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/j-other", nil)
	req.Header.Set("X-API-Key", scopedReadKey)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	// Admin-owned API key with ["jobs.read", "jobs.read.all"] CAN read another user's job.
	allReadKey := "ae_read_all_jobs_key"
	registerAPIKey(allReadKey, []string{"jobs.read", "jobs.read.all"})
	req2 := httptest.NewRequest(http.MethodGet, "/api/jobs/j-other", nil)
	req2.Header.Set("X-API-Key", allReadKey)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code, rec2.Body.String())

	// P2-23b: DELETE /api/jobs/{id} enforces ownership for non-admin & scoped API keys.
	opDelTok := env.sign("op-1", "operator", "r-op", "jobs.delete")
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/jobs/j-other", opDelTok, nil).Code)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/jobs/j-op", opDelTok, nil).Code)

	// Admin API key scoped only to ["jobs.delete"] (no "*" / "jobs.manage_all") cannot cancel other user's job.
	scopedDelKey := "ae_scoped_del_key"
	registerAPIKey(scopedDelKey, []string{"jobs.delete"})
	reqDelKey := httptest.NewRequest(http.MethodDelete, "/api/jobs/j-other", nil)
	reqDelKey.Header.Set("X-API-Key", scopedDelKey)
	recDelKey := httptest.NewRecorder()
	r.ServeHTTP(recDelKey, reqDelKey)
	assert.Equal(t, http.StatusForbidden, recDelKey.Code, recDelKey.Body.String())

	// Admin JWT can cancel any user's job.
	adminTok := env.adminToken()
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/jobs/j-other", adminTok, nil).Code)

	// P2-24: Negative, zero, non-numeric, and excessive olderThanDays rejected across jobs & logs cleanup!
	for _, bad := range []string{"-1", "-90", "0", "abc", "3651"} {
		recJobClean := doReq(r, http.MethodPost, "/api/jobs/cleanup?olderThanDays="+bad, adminTok, nil)
		assert.Equal(t, http.StatusBadRequest, recJobClean.Code, "jobs cleanup olderThanDays=%s", bad)

		recAuditDel := doReq(r, http.MethodDelete, "/api/logs/audit?olderThanDays="+bad, adminTok, nil)
		assert.Equal(t, http.StatusBadRequest, recAuditDel.Code, "audit logs olderThanDays=%s", bad)

		recSysDel := doReq(r, http.MethodDelete, "/api/logs/system?olderThanDays="+bad, adminTok, nil)
		assert.Equal(t, http.StatusBadRequest, recSysDel.Code, "system logs olderThanDays=%s", bad)
	}
	// Valid bounds succeed.
	env.db.onExec("CleanupOldJobs", 1, nil)
	env.db.onExec("DeleteAuditLogsBefore", 1, nil)
	env.db.onExec("DeleteSystemLogsBefore", 1, nil)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/jobs/cleanup?olderThanDays=1", adminTok, nil).Code)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/logs/audit?olderThanDays=3650", adminTok, nil).Code)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/logs/system", adminTok, nil).Code)

	// P2-26: POST /api/servers/orphans/cleanup requires nodes.delete (bare servers.delete MUST be 403!).
	devWithServersDelete := env.sign("dev-1", "developer", "r-dev", "servers.delete", "nodes.read", "nodes.create")
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/orphans/cleanup", devWithServersDelete, map[string]any{"dryRun": true}).Code)

	bareServersDelKey := "ae_bare_servers_delete"
	registerAPIKey(bareServersDelKey, []string{"servers.delete"})
	reqOrph := httptest.NewRequest(http.MethodPost, "/api/servers/orphans/cleanup", strings.NewReader(`{"dryRun":true}`))
	reqOrph.Header.Set("Content-Type", "application/json")
	reqOrph.Header.Set("X-API-Key", bareServersDelKey)
	recOrph := httptest.NewRecorder()
	r.ServeHTTP(recOrph, reqOrph)
	assert.Equal(t, http.StatusForbidden, recOrph.Code, recOrph.Body.String())

	// Caller with live DB nodes.delete permission (or admin '*') succeeds.
	customSlug := "custom"
	env.db.onRowFn("GetUserWithRoleByID", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "node-mgr" {
			return db.GetUserWithRoleByIDRow{
				ID: "node-mgr", Username: "node-mgr", IsActive: true,
				RoleSlug: &customSlug, Permissions: []byte(`["nodes.delete"]`),
			}, nil
		}
		return nil, pgx.ErrNoRows
	})
	nodeAdminTok := env.sign("node-mgr", "custom", "", "nodes.delete")
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/orphans/cleanup", nodeAdminTok, map[string]any{"dryRun": true}).Code)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/orphans/cleanup", adminTok, map[string]any{"dryRun": true}).Code)
}
