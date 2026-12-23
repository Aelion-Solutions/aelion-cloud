// snapshots.go ports backend/services/servers/routes/snapshots.ts:
// per-server snapshot settings, list/stats, create/restore/delete via
// daemon control events. Offsite uploads use the wired OffsiteUploader
// (S3OffsiteUploader in production; fail-closed if unset).
package routes

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// snapshotSettingsResponse ports the settings GET/PUT response shape.
type snapshotSettingsResponse struct {
	ScheduleEnabled bool           `json:"scheduleEnabled"`
	IntervalMinutes *int32         `json:"intervalMinutes"`
	IncludeWorlds   bool           `json:"includeWorlds"`
	IncludeLogs     bool           `json:"includeLogs"`
	IncludeCache    bool           `json:"includeCache"`
	LastRunAt       *string        `json:"lastRunAt"`
	OffsiteEnabled  bool           `json:"offsiteEnabled"`
	OffsiteTarget   *string        `json:"offsiteTarget"`
	OffsiteConfig   map[string]any `json:"offsiteConfig"`
}

// snapshotSettingsUpdatePayload is the PUT /:id/backups/settings body,
// mirroring express-validator's rules on SnapshotSettingsPayload exactly:
// intervalMinutes in [5, 10080], offsiteTarget in {"s3","minio"} (or
// omitted), offsiteConfig must be a JSON object when present.
type snapshotSettingsUpdatePayload struct {
	ScheduleEnabled *bool          `json:"scheduleEnabled"`
	IntervalMinutes *int32         `json:"intervalMinutes"`
	IncludeWorlds   *bool          `json:"includeWorlds"`
	IncludeLogs     *bool          `json:"includeLogs"`
	IncludeCache    *bool          `json:"includeCache"`
	OffsiteEnabled  *bool          `json:"offsiteEnabled"`
	OffsiteTarget   *string        `json:"offsiteTarget"`
	OffsiteConfig   map[string]any `json:"offsiteConfig"`
}

// validateSnapshotSettingsPayload ports the express-validator chain on PUT
// /:id/backups/settings. Returns "" when valid, else a human-readable reason.
func validateSnapshotSettingsPayload(body snapshotSettingsUpdatePayload) string {
	if body.IntervalMinutes != nil && (*body.IntervalMinutes < 5 || *body.IntervalMinutes > 10080) {
		return "intervalMinutes must be between 5 and 10080"
	}
	if body.OffsiteTarget != nil && *body.OffsiteTarget != "s3" && *body.OffsiteTarget != "minio" {
		return `offsiteTarget must be "s3" or "minio"`
	}
	return ""
}

func isoPtrFromTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format("2006-01-02T15:04:05.000Z")
	return &s
}

// RegisterServerSnapshots mounts /api/servers/{id}/backups* (ports
// snapshots.ts's router).
func (d *Deps) RegisterServerSnapshots(r chi.Router) {
	access := d.ServersAccess
	q := d.q()
	uploader := d.OffsiteUploader
	if uploader == nil {
		uploader = serverssvc.FailClosedOffsiteUploader{}
	}

	loadServer := func(w http.ResponseWriter, r *http.Request) (db.Server, bool) {
		id := chi.URLParam(r, "id")
		server, err := q.GetServerByID(r.Context(), id)
		if err != nil {
			respond.NotFound(w, "Server")
			return db.Server{}, false
		}
		return server, true
	}

	serversAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", resourceID, details)
	}

	// GET /api/servers/{id}/backups
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}

		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.ListSnapshots(&types.ListSnapshotsRequest{ServerId: server.ID}), 0, false)
		if result == nil {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_NODE_UNAVAILABLE", "Node is unavailable for snapshot operations")
			return
		}
		if !result.Success {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_LIST_FAILED", firstNonEmpty(result.Error, "Failed to list server snapshots"))
			return
		}

		daemonSnapshots := decodeSnapshotArray(result.Data)
		if err := serverssvc.SyncSnapshotsFromDaemon(r.Context(), d.Store.Pool, q, server, daemonSnapshots); err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to sync server snapshots")
			return
		}

		rows, err := q.ListServerSnapshots(r.Context(), server.ID)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch server snapshots")
			return
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, serverssvc.MapSnapshotToResponse(row))
		}
		respond.Success(w, out)
	})

	// GET /api/servers/{id}/backups/stats
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/backups/stats", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}

		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.SnapshotStats(&types.SnapshotStatsRequest{ServerId: server.ID}), 0, false)
		if result == nil {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_NODE_UNAVAILABLE", "Node is unavailable for snapshot operations")
			return
		}
		if !result.Success {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_STATS_FAILED", firstNonEmpty(result.Error, "Failed to fetch snapshot stats"))
			return
		}

		daemonSnapshots := decodeSnapshotArray(result.Data)
		if err := serverssvc.SyncSnapshotsFromDaemon(r.Context(), d.Store.Pool, q, server, daemonSnapshots); err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to sync server snapshots")
			return
		}

		agg, err := q.CountAndSumServerSnapshots(r.Context(), server.ID)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch snapshot stats")
			return
		}
		respond.Success(w, map[string]any{"count": agg.Count, "totalSize": agg.TotalSize})
	})

	// GET /api/servers/{id}/backups/settings
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/backups/settings", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		settings, err := q.GetServerBackupSettings(r.Context(), serverID)
		if err != nil {
			respond.NotFound(w, "Server")
			return
		}
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		respond.Success(w, snapshotSettingsResponse{
			ScheduleEnabled: settings.SnapshotScheduleEnabled,
			IntervalMinutes: settings.SnapshotScheduleIntervalMinutes,
			IncludeWorlds:   settings.SnapshotScheduleIncludeWorlds,
			IncludeLogs:     settings.SnapshotScheduleIncludeLogs,
			IncludeCache:    settings.SnapshotScheduleIncludeCache,
			LastRunAt:       isoPtrFromTime(settings.SnapshotScheduleLastRunAt),
			OffsiteEnabled:  settings.SnapshotOffsiteEnabled,
			OffsiteTarget:   settings.SnapshotOffsiteTarget,
			OffsiteConfig:   serverssvc.SanitizeOffsiteConfigForResponse(serverssvc.ParseOffsiteConfig(settings.SnapshotOffsiteConfig)),
		})
	})

	// PUT /api/servers/{id}/backups/settings
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Put("/{id}/backups/settings", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OWNER) {
			return
		}

		var body snapshotSettingsUpdatePayload
		if !decodeJSON(w, r, &body) {
			return
		}
		if reason := validateSnapshotSettingsPayload(body); reason != "" {
			validationFailed(w, reason)
			return
		}

		params := db.UpdateServerBackupSettingsParams{
			ID:              server.ID,
			ScheduleEnabled: body.ScheduleEnabled,
			IntervalMinutes: body.IntervalMinutes,
			IncludeWorlds:   body.IncludeWorlds,
			IncludeLogs:     body.IncludeLogs,
			IncludeCache:    body.IncludeCache,
			OffsiteEnabled:  body.OffsiteEnabled,
			OffsiteTarget:   body.OffsiteTarget,
		}
		updatedFields := []string{}
		if body.ScheduleEnabled != nil {
			updatedFields = append(updatedFields, "snapshotScheduleEnabled")
		}
		if body.IntervalMinutes != nil {
			updatedFields = append(updatedFields, "snapshotScheduleIntervalMinutes")
		}
		if body.IncludeWorlds != nil {
			updatedFields = append(updatedFields, "snapshotScheduleIncludeWorlds")
		}
		if body.IncludeLogs != nil {
			updatedFields = append(updatedFields, "snapshotScheduleIncludeLogs")
		}
		if body.IncludeCache != nil {
			updatedFields = append(updatedFields, "snapshotScheduleIncludeCache")
		}
		if body.OffsiteEnabled != nil {
			updatedFields = append(updatedFields, "snapshotOffsiteEnabled")
		}
		if body.OffsiteTarget != nil {
			updatedFields = append(updatedFields, "snapshotOffsiteTarget")
		}
		if body.OffsiteConfig != nil {
			raw, _ := json.Marshal(body.OffsiteConfig)
			params.OffsiteConfig = raw
			updatedFields = append(updatedFields, "snapshotOffsiteConfig")
		}

		updated, err := q.UpdateServerBackupSettings(r.Context(), params)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update snapshot settings")
			return
		}

		serversAudit(r, "backup.settings.update", server.ID, map[string]any{"updates": updatedFields})
		respond.Success(w, snapshotSettingsResponse{
			ScheduleEnabled: updated.SnapshotScheduleEnabled,
			IntervalMinutes: updated.SnapshotScheduleIntervalMinutes,
			IncludeWorlds:   updated.SnapshotScheduleIncludeWorlds,
			IncludeLogs:     updated.SnapshotScheduleIncludeLogs,
			IncludeCache:    updated.SnapshotScheduleIncludeCache,
			LastRunAt:       isoPtrFromTime(updated.SnapshotScheduleLastRunAt),
			OffsiteEnabled:  updated.SnapshotOffsiteEnabled,
			OffsiteTarget:   updated.SnapshotOffsiteTarget,
			OffsiteConfig:   serverssvc.SanitizeOffsiteConfigForResponse(serverssvc.ParseOffsiteConfig(updated.SnapshotOffsiteConfig)),
		})
	})

	// POST /api/servers/{id}/backups
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		var body struct {
			Options *snapshotOptionsPayload `json:"options"`
		}
		_ = decodeJSONOptional(r, &body)
		opts := body.Options
		if opts == nil {
			opts = &snapshotOptionsPayload{}
		}

		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.CreateSnapshot(&types.CreateSnapshotRequest{
				ServerId:      server.ID,
				IncludeWorlds: opts.IncludeWorlds,
				IncludeLogs:   opts.IncludeLogs,
				IncludeCache:  opts.IncludeCache,
				Compressed:    opts.Compress,
			}), 0, false)
		if result == nil {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_NODE_UNAVAILABLE", "Node is unavailable for snapshot operations")
			return
		}
		if !result.Success {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_CREATE_FAILED", firstNonEmpty(result.Error, "Failed to create snapshot"))
			return
		}

		raw := decodeSnapshotObject(result.Data)
		snapshotID, _ := raw["id"].(string)
		snapshotSize := serverssvc.ParseDaemonSnapshotSize(raw["size"])
		snapshotPath, _ := raw["path"].(string)
		var snapshotPathPtr *string
		if snapshotPath != "" {
			snapshotPathPtr = &snapshotPath
		}

		if snapshotID != "" {
			serverName := server.Name
			if name, ok := raw["serverName"].(string); ok && name != "" {
				serverName = name
			}
			var compressed *bool
			if c, ok := raw["compressed"].(bool); ok {
				compressed = &c
			}
			metadata, _ := json.Marshal(map[string]any{"source": "daemon:create", "options": opts, "raw": raw})
			if err := q.UpsertServerSnapshot(r.Context(), db.UpsertServerSnapshotParams{
				ID:              store.NewID(),
				ServerID:        server.ID,
				NodeID:          server.NodeID,
				SnapshotID:      snapshotID,
				ServerName:      &serverName,
				BackupCreatedAt: serverssvc.ParseDaemonSnapshotTimestamp(raw["timestamp"]),
				SizeBytes:       snapshotSize,
				Compressed:      compressed,
				StoragePath:     snapshotPathPtr,
				Metadata:        metadata,
			}); err != nil {
				respond.Error(w, http.StatusInternalServerError, "BACKUP_CREATE_ERROR", "Failed to record server snapshot")
				return
			}

			if backupCfg, err := q.GetServerBackupSettings(r.Context(), server.ID); err == nil {
				_ = serverssvc.SyncOffsiteForSnapshot(r.Context(), q, uploader, serverssvc.SyncOffsiteInput{
					ServerID:       server.ID,
					SnapshotID:     snapshotID,
					SourcePath:     snapshotPathPtr,
					SizeBytes:      snapshotSize,
					OffsiteEnabled: backupCfg.SnapshotOffsiteEnabled,
					OffsiteTarget:  backupCfg.SnapshotOffsiteTarget,
					OffsiteConfig:  backupCfg.SnapshotOffsiteConfig,
				})
			}
		}

		serversAudit(r, "backup.create", server.ID, map[string]any{"serverName": server.Name, "options": opts})
		if len(result.Data) > 0 {
			respond.Created(w, json.RawMessage(result.Data))
		} else {
			respond.Created(w, map[string]any{"success": true})
		}
	})

	// POST /api/servers/{id}/backups/{snapshotId}/restore
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/{id}/backups/{snapshotId}/restore", func(w http.ResponseWriter, r *http.Request) {
		handleSnapshotRestore(w, r, d, q, access, uploader, serversAudit)
	})

	// DELETE /api/servers/{id}/backups/{snapshotId}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Delete("/{id}/backups/{snapshotId}", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		snapshotID := chi.URLParam(r, "snapshotId")
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.DeleteSnapshot(&types.DeleteSnapshotRequest{ServerId: server.ID, SnapshotId: snapshotID}), 0, false)
		if result == nil {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_NODE_UNAVAILABLE", "Node is unavailable for snapshot operations")
			return
		}
		if !result.Success {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_DELETE_FAILED", firstNonEmpty(result.Error, "Failed to delete snapshot"))
			return
		}

		now := time.Now()
		_ = q.SetSnapshotDeleted(r.Context(), db.SetSnapshotDeletedParams{ServerID: server.ID, SnapshotID: snapshotID, DeletedAt: &now})

		serversAudit(r, "backup.delete", server.ID, map[string]any{"serverName": server.Name, "snapshotId": snapshotID})
		respond.OK(w, "Snapshot deleted successfully")
	})
}

// handleSnapshotRestore ports the POST /:id/backups/:snapshotId/restore
// handler: stop (if running) -> optional pre-restore snapshot -> restore ->
// verify -> optional auto-start -> mark RESTORED.
func handleSnapshotRestore(
	w http.ResponseWriter, r *http.Request, d *Deps, q *db.Queries,
	access *serverssvc.AccessService, uploader serverssvc.OffsiteUploader,
	audit func(r *http.Request, action, resourceID string, details map[string]any),
) {
	serverID := chi.URLParam(r, "id")
	snapshotID := chi.URLParam(r, "snapshotId")

	server, err := q.GetServerByID(r.Context(), serverID)
	if err != nil {
		respond.NotFound(w, "Server")
		return
	}
	if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
		return
	}

	var body struct {
		Options *struct {
			CreateSnapshot *bool `json:"createSnapshot"`
			AutoStart      *bool `json:"autoStart"`
		} `json:"options"`
	}
	_ = decodeJSONOptional(r, &body)

	createSnapshot := body.Options == nil || body.Options.CreateSnapshot == nil || *body.Options.CreateSnapshot
	autoStart := body.Options == nil || body.Options.AutoStart == nil || *body.Options.AutoStart
	wasRunning := server.Status == db.ServerStatusRUNNING || server.Status == db.ServerStatusSTARTING || server.Status == db.ServerStatusRESTARTING

	var preRestoreSnapshotID *string

	_ = q.SetSnapshotPending(r.Context(), db.SetSnapshotPendingParams{ServerID: server.ID, SnapshotID: snapshotID})

	if wasRunning {
		stopResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.StopServer(server.ID), 90*time.Second, false)
		if stopResult == nil || !stopResult.Success {
			stopErr := "Failed to stop server before restore"
			if stopResult != nil && stopResult.Error != "" {
				stopErr = stopResult.Error
			}
			_ = q.SetSnapshotFailed(r.Context(), db.SetSnapshotFailedParams{ServerID: server.ID, SnapshotID: snapshotID, LastError: &stopErr})
			respond.Error(w, http.StatusInternalServerError, "BACKUP_RESTORE_STOP_FAILED", stopErr)
			return
		}
		_ = q.UpdateServerStatusOnly(r.Context(), db.UpdateServerStatusOnlyParams{ID: server.ID, Status: db.ServerStatusSTOPPING})
	}

	if createSnapshot {
		snapResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
			ServerId:      server.ID,
			IncludeWorlds: boolPtr(true),
			IncludeLogs:   boolPtr(false),
			IncludeCache:  boolPtr(false),
			Compressed:    boolPtr(true),
		}), 120*time.Second, false)
		if snapResult != nil && snapResult.Success {
			raw := decodeSnapshotObject(snapResult.Data)
			if id, ok := raw["id"].(string); ok && id != "" {
				preRestoreSnapshotID = &id
				serverName := server.Name
				if name, ok := raw["serverName"].(string); ok && name != "" {
					serverName = name
				}
				var compressed *bool
				if c, ok := raw["compressed"].(bool); ok {
					compressed = &c
				}
				var storagePath *string
				if p, ok := raw["path"].(string); ok && p != "" {
					storagePath = &p
				}
				metadata, _ := json.Marshal(map[string]any{"source": "restore-snapshot", "raw": raw})
				_ = q.UpsertServerSnapshot(r.Context(), db.UpsertServerSnapshotParams{
					ID:              store.NewID(),
					ServerID:        server.ID,
					NodeID:          server.NodeID,
					SnapshotID:      id,
					ServerName:      &serverName,
					BackupCreatedAt: serverssvc.ParseDaemonSnapshotTimestamp(raw["timestamp"]),
					SizeBytes:       serverssvc.ParseDaemonSnapshotSize(raw["size"]),
					Compressed:      compressed,
					StoragePath:     storagePath,
					Metadata:        metadata,
				})
			}
		}
	}

	result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.RestoreSnapshot(&types.RestoreSnapshotRequest{
		ServerId: server.ID, SnapshotId: snapshotID,
	}), 0, false)
	if result == nil {
		respond.Error(w, http.StatusInternalServerError, "BACKUP_NODE_UNAVAILABLE", "Node is unavailable for backup operations")
		return
	}
	if !result.Success {
		restoreErr := firstNonEmpty(result.Error, "Failed to restore snapshot")
		_ = q.SetSnapshotFailedIfNotDeleted(r.Context(), db.SetSnapshotFailedIfNotDeletedParams{ServerID: server.ID, SnapshotID: snapshotID, LastError: &restoreErr})
		respond.Error(w, http.StatusInternalServerError, "BACKUP_RESTORE_FAILED", restoreErr)
		return
	}

	fileListResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.ListFiles(&types.ListFilesRequest{
		ServerId: server.ID, Path: "",
	}), 60*time.Second, false)
	restoreVerified := false
	if fileListResult != nil && fileListResult.Success {
		for _, entry := range decodeSnapshotArray(fileListResult.Data) {
			if name, ok := entry["name"].(string); ok && hasSuffixFold(name, ".jar") {
				restoreVerified = true
				break
			}
		}
	}
	if !restoreVerified {
		verifyErr := "Restore verification failed: no server JAR found in server root"
		_ = q.SetSnapshotFailedIfNotDeleted(r.Context(), db.SetSnapshotFailedIfNotDeletedParams{ServerID: server.ID, SnapshotID: snapshotID, LastError: &verifyErr})
		respond.Error(w, http.StatusInternalServerError, "BACKUP_RESTORE_VERIFY_FAILED", "Snapshot restored but verification failed: no server JAR found in server root")
		return
	}

	if wasRunning && autoStart {
		startResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.StartServerFromConfig(serverssvc.BuildStartConfig(server)), 90*time.Second, false)
		if startResult != nil && startResult.Success {
			_ = q.UpdateServerStatusStarting(r.Context(), server.ID)
		} else {
			errMsg := ""
			if startResult != nil {
				errMsg = startResult.Error
			}
			applog.With("server").Warn("Snapshot restore completed but auto-start failed", "serverId", server.ID, "error", errMsg)
		}
	}

	now := time.Now()
	metadata, _ := json.Marshal(map[string]any{
		"source": "restore", "preRestoreSnapshotId": preRestoreSnapshotID,
		"restoreVerified": restoreVerified, "wasRunning": wasRunning, "autoStart": autoStart,
	})
	_ = q.SetSnapshotRestored(r.Context(), db.SetSnapshotRestoredParams{ServerID: server.ID, SnapshotID: snapshotID, RestoredAt: &now, Metadata: metadata})

	audit(r, "backup.restore", server.ID, map[string]any{
		"serverName": server.Name, "snapshotId": snapshotID, "preRestoreSnapshotId": preRestoreSnapshotID,
		"restoreVerified": restoreVerified, "autoStart": autoStart,
	})
	respond.OK(w, "Snapshot restore completed successfully")
}

func boolPtr(b bool) *bool { return &b }

func hasSuffixFold(s, suffix string) bool {
	if len(s) < len(suffix) {
		return false
	}
	return strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

type snapshotOptionsPayload struct {
	Compress      *bool `json:"compress"`
	IncludeWorlds *bool `json:"includeWorlds"`
	IncludeLogs   *bool `json:"includeLogs"`
	IncludeCache  *bool `json:"includeCache"`
}

func decodeSnapshotArray(raw json.RawMessage) []map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	return arr
}

func decodeSnapshotObject(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return map[string]any{}
	}
	return obj
}
