package routes

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestServerFilesRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerFiles(sr) })
	})
	adminTok := env.adminToken()

	srv := db.Server{ID: "s1", Name: "Survival", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE}
	groupSrv := db.Server{ID: "sg", Name: "Ephemeral", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP}

	t.Run("helper functions", func(t *testing.T) {
		assert.Equal(t, json.RawMessage("[]"), rawJSONOr(nil, "[]"))
		assert.Equal(t, json.RawMessage(`{"a":1}`), rawJSONOr(json.RawMessage(`{"a":1}`), "[]"))
		assert.Equal(t, "b", firstNonEmpty("", "b", "c"))
		assert.Equal(t, "", firstNonEmpty("", ""))

		rec := httptest.NewRecorder()
		assert.True(t, rejectUnsafeFilePath(rec, "../etc/passwd"))
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		rec2 := httptest.NewRecorder()
		assert.True(t, rejectGroupManagedFiles(rec2, groupSrv))
		assert.Equal(t, http.StatusForbidden, rec2.Code)
	})

	t.Run("list, read, write, mkdir, move, copy, delete, upload, download, zip, extract, clear console", func(t *testing.T) {
		env.db.onRowFn("GetServerByID", func(args ...any) (any, error) {
			switch args[0] {
			case "s1":
				return srv, nil
			case "sg":
				return groupSrv, nil
			default:
				return nil, pgx.ErrNoRows
			}
		})

		// Missing server -> 404.
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/servers/missing/files", adminTok, nil).Code)

		// Daemon offline -> 503/500.
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodGet, "/api/servers/s1/files", adminTok, nil).Code)

		var ctrlFn func(ev *services.ControlEvent) (bool, string, []byte)
		env.registerDaemon("n1", func(ev *services.ControlEvent) (bool, string, []byte) {
			return ctrlFn(ev)
		})

		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
			return true, "", []byte(`[{"name":"server.properties"}]`)
		}
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1/files?path=.", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1/files/content?path=server.properties", adminTok, nil).Code)

		// Write, mkdir, move, copy, delete.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/files/content", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/servers/s1/files/content", adminTok, map[string]any{"path": "a.txt", "content": "hi", "encoding": "utf-8"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/directories", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/s1/files/directories", adminTok, map[string]any{"path": "plugins"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/move", adminTok, map[string]any{"sourcePath": "a.txt"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/s1/files/move", adminTok, map[string]any{"sourcePath": "a.txt", "destPath": "b.txt"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/s1/files/copy", adminTok, map[string]any{"from": "b.txt", "to": "c.txt"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/servers/s1/files?path=c.txt", adminTok, nil).Code)

		// Multipart upload (group blocked, non-multipart, no files, valid non-empty + empty file).
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/sg/files", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files", adminTok, "bad").Code)

		var upBuf bytes.Buffer
		upMW := multipart.NewWriter(&upBuf)
		_ = upMW.WriteField("targetPath", "plugins")
		_ = upMW.WriteField("relativePaths", `["a.txt","empty.txt"]`)
		p1, err := upMW.CreateFormFile("files", "a.txt")
		require.NoError(t, err)
		_, _ = p1.Write([]byte("payload"))
		_, err = upMW.CreateFormFile("files", "empty.txt")
		require.NoError(t, err)
		require.NoError(t, upMW.Close())
		reqUp := httptest.NewRequest(http.MethodPost, "/api/servers/s1/files", &upBuf)
		reqUp.Header.Set("Content-Type", upMW.FormDataContentType())
		reqUp.Header.Set("Authorization", "Bearer "+adminTok)
		recUp := httptest.NewRecorder()
		r.ServeHTTP(recUp, reqUp)
		assert.Equal(t, http.StatusOK, recUp.Code)
		assert.Contains(t, recUp.Body.String(), `"uploadedCount":2`)

		// Download single file (validation, unsafe path, valid chunked stream, bad chunk error).
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodGet, "/api/servers/s1/files/download", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=../x", adminTok, nil).Code)
		chunkData, _ := json.Marshal(fileChunkPayload{
			Path: "a.txt", Content: base64.StdEncoding.EncodeToString([]byte("hello-world")),
			Offset: 0, Length: 11, TotalSize: 11, EOF: true,
		})
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", chunkData }
		recDL := doReq(r, http.MethodGet, "/api/servers/s1/files/download?path=a.txt", adminTok, nil)
		assert.Equal(t, http.StatusOK, recDL.Code)
		assert.Equal(t, "hello-world", recDL.Body.String())

		// Download ZIP (validation, unsafe path, valid zip response).
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{}}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{"../x"}}).Code)
		zipPayload, _ := json.Marshal(compressPayload{Content: base64.StdEncoding.EncodeToString([]byte("PKzip")), Filename: ""})
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", zipPayload }
		recZip := doReq(r, http.MethodPost, "/api/servers/s1/files/download-zip", adminTok, map[string]any{"paths": []string{"a.txt"}})
		assert.Equal(t, http.StatusOK, recZip.Code)
		assert.Equal(t, "application/zip", recZip.Header().Get("Content-Type"))

		// Extract ZIP (group blocked, missing file, valid upload).
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/sg/files/extract-zip", adminTok, nil).Code)
		var ezBuf bytes.Buffer
		ezMW := multipart.NewWriter(&ezBuf)
		_ = ezMW.WriteField("clearExisting", "true")
		zp, err := ezMW.CreateFormFile("zipFile", "world.zip")
		require.NoError(t, err)
		_, _ = zp.Write([]byte("zipbytes"))
		require.NoError(t, ezMW.Close())
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", nil }
		reqEZ := httptest.NewRequest(http.MethodPost, "/api/servers/s1/files/extract-zip", &ezBuf)
		reqEZ.Header.Set("Content-Type", ezMW.FormDataContentType())
		reqEZ.Header.Set("Authorization", "Bearer "+adminTok)
		recEZ := httptest.NewRecorder()
		r.ServeHTTP(recEZ, reqEZ)
		assert.Equal(t, http.StatusOK, recEZ.Code)

		// Clear console history (success & error).
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/servers/s1/console", adminTok, nil).Code)
		env.db.onExec("DeleteServerConsoleHistory", 0, errors.New("db fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/servers/s1/console", adminTok, nil).Code)
	})
}

func TestSnapshotsRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerSnapshots(sr) })
	})
	adminTok := env.adminToken()
	now := time.Now().UTC()

	t.Run("snapshot helpers", func(t *testing.T) {
		assert.Nil(t, isoPtrFromTime(nil))
		assert.NotNil(t, isoPtrFromTime(&now))
		assert.True(t, *boolPtr(true))
		assert.True(t, hasSuffixFold("PAPER.JAR", ".jar"))
		assert.False(t, hasSuffixFold("a", ".jar"))
		assert.Nil(t, decodeSnapshotArray(nil))
		assert.Nil(t, decodeSnapshotArray([]byte("not-json")))
		assert.Len(t, decodeSnapshotArray([]byte(`[{"id":"1"}]`)), 1)
		assert.Empty(t, decodeSnapshotObject(nil))
		assert.Empty(t, decodeSnapshotObject([]byte("not-json")))
		assert.Equal(t, "s1", decodeSnapshotObject([]byte(`{"id":"s1"}`))["id"])
	})

	srv := db.Server{
		ID: "s1", Name: "Survival", NodeID: "n1", Status: db.ServerStatusRUNNING,
		Software: db.ServerSoftwarePAPER, Version: "1.21.4",
		JvmArgs: []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
	}
	backupSettings := db.GetServerBackupSettingsRow{
		ID: "s1", SnapshotScheduleEnabled: true, SnapshotScheduleIncludeWorlds: true,
		SnapshotScheduleLastRunAt: &now, SnapshotOffsiteConfig: []byte(`{}`),
	}

	t.Run("list, stats, settings, create, restore, and delete snapshots", func(t *testing.T) {
		env.db.onRow("GetServerByID", srv, nil)
		env.db.onRow("GetServerBackupSettings", backupSettings, nil)

		// Offline daemon errors.
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/backups", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/backups/stats", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/backups", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/servers/s1/backups/snap1", adminTok, nil).Code)

		// Settings GET & PUT.
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1/backups/settings", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, map[string]any{"intervalMinutes": 1}).Code)
		env.db.onRow("UpdateServerBackupSettings", db.UpdateServerBackupSettingsRow{
			ID: "s1", SnapshotScheduleEnabled: true, SnapshotOffsiteConfig: []byte(`{"bucket":"b"}`),
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, map[string]any{
			"scheduleEnabled": true, "intervalMinutes": 60, "includeWorlds": true,
			"includeLogs": false, "includeCache": false, "offsiteEnabled": false,
			"offsiteTarget": "s3", "offsiteConfig": map[string]any{"bucket": "b"},
		}).Code)

		// Connected daemon responses.
		var ctrlFn func(ev *services.ControlEvent) (bool, string, []byte)
		env.registerDaemon("n1", func(ev *services.ControlEvent) (bool, string, []byte) {
			return ctrlFn(ev)
		})

		// List & stats reach SyncSnapshotsFromDaemon (offline pool -> 500 FETCH_ERROR).
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", []byte(`[]`) }
		env.db.onRows("ListServerSnapshots", []db.ServerSnapshot{{ID: "id1", SnapshotID: "snap1", ServerID: "s1", NodeID: "n1", Metadata: []byte(`{}`), CreatedAt: now, BackupCreatedAt: &now}}, nil)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/backups", adminTok, nil).Code)
		env.db.onRow("CountAndSumServerSnapshots", db.CountAndSumServerSnapshotsRow{Count: 1, TotalSize: 4096}, nil)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/backups/stats", adminTok, nil).Code)

		// Create snapshot -> 201.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
			return true, "", []byte(`{"id":"snap2","size":2048,"compressed":true,"path":"/snaps/snap2.tar.gz","serverName":"Survival"}`)
		}
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/servers/s1/backups", adminTok, map[string]any{"options": map[string]any{"compress": true}}).Code)

		// Restore snapshot: full running -> stop -> pre-restore snapshot -> restore -> list files (verify jar) -> auto-start -> 200!
		step := 0
		ctrlFn = func(ev *services.ControlEvent) (bool, string, []byte) {
			step++
			switch step {
			case 1: // stop
				return true, "", nil
			case 2: // pre-restore create snapshot
				return true, "", []byte(`{"id":"pre-snap","size":1024,"compressed":true,"path":"/pre.tar.gz"}`)
			case 3: // restore
				return true, "", nil
			case 4: // list files -> has server.jar
				return true, "", []byte(`[{"name":"paper.jar"}]`)
			default: // auto-start
				return true, "", nil
			}
		}
		recRestore := doReq(r, http.MethodPost, "/api/servers/s1/backups/snap1/restore", adminTok, nil)
		assert.Equal(t, http.StatusOK, recRestore.Code)

		// Restore verification failure (no .jar).
		step = 0
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
			step++
			if step == 4 {
				return true, "", []byte(`[{"name":"readme.txt"}]`)
			}
			return true, "", nil
		}
		recNoJar := doReq(r, http.MethodPost, "/api/servers/s1/backups/snap1/restore", adminTok, nil)
		assert.Equal(t, http.StatusInternalServerError, recNoJar.Code)
		assert.Contains(t, recNoJar.Body.String(), "BACKUP_RESTORE_VERIFY_FAILED")

		// Delete snapshot -> 200.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", nil }
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/servers/s1/backups/snap1", adminTok, nil).Code)
	})
}

func TestAeroAndServerAeroRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterAeroV1(api)
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerAero(sr) })
	})
	adminTok := env.adminToken()

	t.Run("status mappers and self status decoder", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, aeroGetErrStatus("NOT_FOUND"))
		assert.Equal(t, http.StatusInternalServerError, aeroGetErrStatus("OTHER"))
		assert.Equal(t, http.StatusBadRequest, aeroCreateServerErrStatus("INVALID_PROXY"))
		assert.Equal(t, http.StatusNotFound, aeroCreateServerErrStatus("NOT_FOUND"))
		assert.Equal(t, http.StatusInternalServerError, aeroCreateServerErrStatus("OTHER"))

		assert.Equal(t, http.StatusNotFound, aeroPlayersListErrStatus("NOT_FOUND"))
		assert.Equal(t, http.StatusBadRequest, aeroPlayersListErrStatus("NO_NODE"))
		assert.Equal(t, http.StatusInternalServerError, aeroPlayersListErrStatus("OTHER"))
		assert.Equal(t, http.StatusNotFound, aeroKickErrStatus("NOT_FOUND"))
		assert.Equal(t, http.StatusBadRequest, aeroKickErrStatus("VALIDATION_ERROR"))
		assert.Equal(t, http.StatusInternalServerError, aeroKickErrStatus("OTHER"))
		assert.Equal(t, http.StatusNotFound, aeroTransferErrStatus("NO_CAPACITY"))
		assert.Equal(t, http.StatusBadRequest, aeroTransferErrStatus("VALIDATION_ERROR"))
		assert.Equal(t, http.StatusInternalServerError, aeroTransferErrStatus("OTHER"))

		body := decodeAeroSelfStatusBody(httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"motd":"Hi","currentPlayers":5,"maxPlayers":20}`)))
		require.NotNil(t, body.Motd)
		assert.Equal(t, "Hi", *body.Motd)
		assert.Equal(t, int32(5), *body.CurrentPlayers)
		assert.Equal(t, int32(20), *body.MaxPlayers)
	})

	t.Run("/api/aero/v1 authentication and endpoints", func(t *testing.T) {
		// Auth errors: missing header, empty bearer, unknown token, DB error.
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/aero/v1/health", "", nil).Code)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/aero/v1/health", "", nil, [2]string{"Authorization", "Bearer   "}).Code)

		env.db.onRow("FindServerByAeroTokenHash", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/aero/v1/health", "unknown-token", nil).Code)

		env.db.onRow("FindServerByAeroTokenHash", nil, errors.New("db fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/aero/v1/health", "tok", nil).Code)

		// Valid token resolves server p1.
		aeroTok := "aero-secret-token"
		sum := sha256.Sum256([]byte(aeroTok))
		_ = hex.EncodeToString(sum[:])
		env.db.onRow("FindServerByAeroTokenHash", db.FindServerByAeroTokenHashRow{
			ID: "p1", Name: "Velocity", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING,
		}, nil)
		ownerID := "admin-1"
		env.db.onRow("GetAeroActorByID", db.GetAeroActorByIDRow{
			ID: "p1", OwnerID: &ownerID,
		}, nil)

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/aero/v1/health", aeroTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/aero/v1/self/status", aeroTok, map[string]any{"motd": "Welcome", "currentPlayers": 3, "maxPlayers": 50}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/aero/v1/servers", aeroTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/aero/v1/groups", aeroTok, nil).Code)

		// Wrong server ID -> 403; own server ID -> 200.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/aero/v1/servers/other", aeroTok, nil).Code)
		env.db.onRow("GetServerByID", db.Server{ID: "p1", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING}, nil)
		env.db.onRow("GetServerByIDWithGroup", db.GetServerByIDWithGroupRow{ID: "p1", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/aero/v1/servers/p1", aeroTok, nil).Code)

		// POST /servers and /groups validation paths.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/aero/v1/servers", aeroTok, map[string]any{}).Code)
		assert.True(t, doReq(r, http.MethodPost, "/api/aero/v1/groups", aeroTok, map[string]any{}).Code >= 400)
	})

	t.Run("/api/servers/{id}/aero/* operator routes", func(t *testing.T) {
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/servers/missing/aero/players", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/aero/players/kick", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/aero/players/transfer", adminTok, map[string]any{}).Code)

		// Rotate tokens returns success even when daemon injection is best-effort.
		tokHash := "hash"
		tokPrefix := "aero_123"
		tokVal := "plain-tok"
		env.db.onRow("GetServerByID", db.Server{
			ID: "s1", Name: "Srv", NodeID: "n1", Software: db.ServerSoftwarePAPER, AeroEnabled: true,
			AeroTokenHash: &tokHash, AeroTokenPrefix: &tokPrefix, AeroPanelToken: &tokVal, AeroControlToken: &tokVal, AeroControlPort: 26000,
		}, nil)
		env.db.onRow("FindAeroControlPortAllocation", db.ServerPortAllocation{ID: "p1", ServerID: "s1", NodeID: "n1", Port: 26000, Kind: db.ServerPortKindAEROCONTROL}, nil)
		recRot := doReq(r, http.MethodPost, "/api/servers/s1/aero/rotate-tokens", adminTok, nil)
		assert.Equal(t, http.StatusOK, recRot.Code)
	})
}

func TestJobsRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	(&Deps{}).RegisterJobs(chi.NewRouter())

	r := env.router(func(api chi.Router) { env.deps.RegisterJobs(api) })
	adminTok := env.adminToken()
	opTok := env.opToken()
	now := time.Now().UTC()

	t.Run("helpers intOr, strPtrOrNil, max", func(t *testing.T) {
		v := 9
		assert.Equal(t, 9, intOr(&v, 5))
		assert.Equal(t, 5, intOr(nil, 5))
		assert.Nil(t, strPtrOrNil(""))
		assert.Equal(t, "x", *strPtrOrNil("x"))
		assert.Equal(t, 35, max(3, 35))
		assert.Equal(t, 50, max(50, 35))
	})

	t.Run("list, stats, maintenance, get, create, cancel, and cleanup", func(t *testing.T) {
		creator := "admin-1"
		jobRow := db.Job{
			ID: "j1", Type: db.JobTypeNODESYNC, Status: db.JobStatusPENDING,
			Payload: []byte(`{}`), CreatedBy: &creator, CreatedAt: now,
		}
		env.db.onRows("ListJobs", []db.Job{jobRow}, nil)
		env.db.onRow("CountJobs", int64(1), nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/jobs?type=NODE_SYNC&status=PENDING&limit=10", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/jobs", opTok, nil).Code)

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/jobs/stats", adminTok, nil).Code)

		// Maintenance actions + invalid action.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, map[string]any{"action": "nope"}).Code)
		for _, action := range []string{"recover-tracking", "recover-stale", "clear-terminal", "clear-tracking"} {
			rec := doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, map[string]any{"action": action, "staleMinutes": 0, "includeTerminal": true})
			assert.Equal(t, http.StatusOK, rec.Code, "action=%s", action)
		}

		// GET /{id}: 404, forbidden for non-owner without jobs.read.all, 200 for admin.
		env.db.onRow("GetJobByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/jobs/missing", adminTok, nil).Code)
		env.db.onRow("GetJobByID", jobRow, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/jobs/j1", opTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/jobs/j1", adminTok, nil).Code)

		// POST /api/jobs: validation, extra perm denial, missing resourceId, tracking-only creation.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/jobs", adminTok, "{bad").Code)
		noExecTok := env.sign("u-job", "custom", "", "jobs.create")
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/jobs", noExecTok, map[string]any{"type": "SERVER_STOP", "resourceId": "s1"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/jobs", adminTok, map[string]any{"type": "SERVER_STOP"}).Code)

		env.db.onRow("CreateJob", jobRow, nil)
		env.db.onRow("CreateJobIdempotent", jobRow, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/jobs", adminTok, map[string]any{
			"type": "NODE_SYNC", "resourceType": "node", "resourceId": "n1", "payload": map[string]any{"k": "v"},
		}, [2]string{"Idempotency-Key", "idem-1"}).Code)

		// DELETE /{id} (not found -> 400, success -> 200) and POST /cleanup.
		env.db.onRow("GetJobByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/jobs/missing", adminTok, nil).Code)
		env.db.onRow("GetJobByID", jobRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/jobs/j1", adminTok, nil).Code)

		env.db.onExec("CleanupOldJobs", 5, nil)
		recClean := doReq(r, http.MethodPost, "/api/jobs/cleanup?olderThanDays=15", adminTok, nil)
		assert.Equal(t, http.StatusOK, recClean.Code)
		assert.Contains(t, recClean.Body.String(), `"deleted":5`)
	})
}
