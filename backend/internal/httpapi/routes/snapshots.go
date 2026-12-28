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

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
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
	if body.OffsiteConfig != nil {
		if ep, ok := body.OffsiteConfig["endpoint"].(string); ok && strings.TrimSpace(ep) != "" {
			target := "s3"
			if body.OffsiteTarget != nil && *body.OffsiteTarget != "" {
				target = *body.OffsiteTarget
			}
			if _, _, err := serverssvc.ValidateOffsiteEndpoint(target, ep, serverssvc.OffsiteAllowPrivateFromEnv()); err != nil {
				return "invalid offsite endpoint: " + err.Error()
			}
		}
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

func snapshotSettingsResponseFromValues(
	scheduleEnabled bool, intervalMinutes *int32,
	includeWorlds, includeLogs, includeCache bool,
	lastRunAt *time.Time,
	offsiteEnabled bool, offsiteTarget *string, offsiteConfig []byte,
) snapshotSettingsResponse {
	return snapshotSettingsResponse{
		ScheduleEnabled: scheduleEnabled,
		IntervalMinutes: intervalMinutes,
		IncludeWorlds:   includeWorlds,
		IncludeLogs:     includeLogs,
		IncludeCache:    includeCache,
		LastRunAt:       isoPtrFromTime(lastRunAt),
		OffsiteEnabled:  offsiteEnabled,
		OffsiteTarget:   offsiteTarget,
		OffsiteConfig:   serverssvc.SanitizeOffsiteConfigForResponse(serverssvc.ParseOffsiteConfig(offsiteConfig)),
	}
}

func (d *Deps) requestSnapshotControlData(w http.ResponseWriter, r *http.Request, nodeID string, builder controls.Builder, errCode, fallbackMsg string) (json.RawMessage, bool) {
	result := d.Nodes.Manager().RequestNodeControl(r.Context(), nodeID, builder, 0, false)
	if result == nil {
		respond.Error(w, http.StatusInternalServerError, "BACKUP_NODE_UNAVAILABLE", "Node is unavailable for snapshot operations")
		return nil, false
	}
	if !result.Success {
		respond.Error(w, http.StatusInternalServerError, errCode, firstNonEmpty(result.Error, fallbackMsg))
		return nil, false
	}
	return result.Data, true
}

func (d *Deps) syncDaemonSnapshotsForServer(w http.ResponseWriter, r *http.Request, q *db.Queries, server db.Server, builder controls.Builder, errCode, errMsg string) bool {
	data, ok := d.requestSnapshotControlData(w, r, server.NodeID, builder, errCode, errMsg)
	if !ok {
		return false
	}
	if err := serverssvc.SyncSnapshotsFromDaemon(r.Context(), d.Store.Pool, q, server, decodeSnapshotArray(data)); err != nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to sync server snapshots")
		return false
	}
	return true
}

func upsertDaemonSnapshotRecord(r *http.Request, q *db.Queries, server db.Server, snapshotID string, raw map[string]any, metadataObj map[string]any) (*string, *int64, error) {
	snapshotSize := serverssvc.ParseDaemonSnapshotSize(raw["size"])
	var snapshotPathPtr *string
	if p, ok := raw["path"].(string); ok && p != "" {
		snapshotPathPtr = &p
	}
	serverName := server.Name
	if name, ok := raw["serverName"].(string); ok && name != "" {
		serverName = name
	}
	var compressed *bool
	if c, ok := raw["compressed"].(bool); ok {
		compressed = &c
	}
	metadata, _ := json.Marshal(metadataObj)
	err := q.UpsertServerSnapshot(r.Context(), db.UpsertServerSnapshotParams{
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
	})
	return snapshotPathPtr, snapshotSize, err
}

func collectBackupSettingsParams(serverID string, body snapshotSettingsUpdatePayload) (db.UpdateServerBackupSettingsParams, []string) {
	params := db.UpdateServerBackupSettingsParams{
		ID:              serverID,
		ScheduleEnabled: body.ScheduleEnabled,
		IntervalMinutes: body.IntervalMinutes,
		IncludeWorlds:   body.IncludeWorlds,
		IncludeLogs:     body.IncludeLogs,
		IncludeCache:    body.IncludeCache,
		OffsiteEnabled:  body.OffsiteEnabled,
		OffsiteTarget:   body.OffsiteTarget,
	}
	updatedFields := []string{}
	addIf := func(cond bool, name string) {
		if cond {
			updatedFields = append(updatedFields, name)
		}
	}
	addIf(body.ScheduleEnabled != nil, "snapshotScheduleEnabled")
	addIf(body.IntervalMinutes != nil, "snapshotScheduleIntervalMinutes")
	addIf(body.IncludeWorlds != nil, "snapshotScheduleIncludeWorlds")
	addIf(body.IncludeLogs != nil, "snapshotScheduleIncludeLogs")
	addIf(body.IncludeCache != nil, "snapshotScheduleIncludeCache")
	addIf(body.OffsiteEnabled != nil, "snapshotOffsiteEnabled")
	addIf(body.OffsiteTarget != nil, "snapshotOffsiteTarget")
	if body.OffsiteConfig != nil {
		raw, _ := json.Marshal(body.OffsiteConfig)
		params.OffsiteConfig = raw
		updatedFields = append(updatedFields, "snapshotOffsiteConfig")
	}
	return params, updatedFields
}

// RegisterServerSnapshots mounts /api/servers/{id}/backups* (ports
// snapshots.ts's router).
func (d *Deps) RegisterServerSnapshots(r chi.Router) {
	access := d.ServersAccess
	q := d.q()
	uploader := d.OffsiteUploader
	if uploader == nil {
		uploader = serverssvc.FailClosedOffsiteUploader{}
	} else if s3u, ok := uploader.(*serverssvc.S3OffsiteUploader); ok && d.Secrets != nil {
		s3u.SetSecrets(d.Secrets)
	}

	// GET /api/servers/{id}/backups
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER)
		if !ok {
			return
		}
		if !d.syncDaemonSnapshotsForServer(w, r, q, server, controls.ListSnapshots(&types.ListSnapshotsRequest{ServerId: server.ID}), "BACKUP_LIST_FAILED", "Failed to list server snapshots") {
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
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER)
		if !ok {
			return
		}
		if !d.syncDaemonSnapshotsForServer(w, r, q, server, controls.SnapshotStats(&types.SnapshotStatsRequest{ServerId: server.ID}), "BACKUP_STATS_FAILED", "Failed to fetch snapshot stats") {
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
		respond.Success(w, snapshotSettingsResponseFromValues(
			settings.SnapshotScheduleEnabled, settings.SnapshotScheduleIntervalMinutes,
			settings.SnapshotScheduleIncludeWorlds, settings.SnapshotScheduleIncludeLogs, settings.SnapshotScheduleIncludeCache,
			settings.SnapshotScheduleLastRunAt, settings.SnapshotOffsiteEnabled, settings.SnapshotOffsiteTarget, settings.SnapshotOffsiteConfig,
		))
	})

	// PUT /api/servers/{id}/backups/settings
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Put("/{id}/backups/settings", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OWNER)
		if !ok {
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
		if body.OffsiteConfig != nil {
			var existingCfg map[string]any
			if cur, err := q.GetServerBackupSettings(r.Context(), server.ID); err == nil {
				existingCfg = serverssvc.ParseOffsiteConfig(cur.SnapshotOffsiteConfig)
			}
			sealedCfg, err := serverssvc.MergeAndSealOffsiteConfig(body.OffsiteConfig, existingCfg, server.ID, d.Secrets)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to secure snapshot offsite credentials")
				return
			}
			body.OffsiteConfig = sealedCfg
		}
		params, updatedFields := collectBackupSettingsParams(server.ID, body)
		updated, err := q.UpdateServerBackupSettings(r.Context(), params)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update snapshot settings")
			return
		}
		d.auditServer(r, "backup.settings.update", server.ID, map[string]any{"updates": updatedFields})
		respond.Success(w, snapshotSettingsResponseFromValues(
			updated.SnapshotScheduleEnabled, updated.SnapshotScheduleIntervalMinutes,
			updated.SnapshotScheduleIncludeWorlds, updated.SnapshotScheduleIncludeLogs, updated.SnapshotScheduleIncludeCache,
			updated.SnapshotScheduleLastRunAt, updated.SnapshotOffsiteEnabled, updated.SnapshotOffsiteTarget, updated.SnapshotOffsiteConfig,
		))
	})

	// POST /api/servers/{id}/backups
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/{id}/backups", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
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
		data, ok := d.requestSnapshotControlData(w, r, server.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
			ServerId:      server.ID,
			IncludeWorlds: opts.IncludeWorlds,
			IncludeLogs:   opts.IncludeLogs,
			IncludeCache:  opts.IncludeCache,
			Compressed:    opts.Compress,
		}), "BACKUP_CREATE_FAILED", "Failed to create snapshot")
		if !ok {
			return
		}
		raw := decodeSnapshotObject(data)
		if snapshotID, _ := raw["id"].(string); snapshotID != "" {
			snapshotPathPtr, snapshotSize, err := upsertDaemonSnapshotRecord(r, q, server, snapshotID, raw, map[string]any{
				"source": "daemon:create", "options": opts, "raw": raw,
			})
			if err != nil {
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
		d.auditServer(r, "backup.create", server.ID, map[string]any{"serverName": server.Name, "options": opts})
		if len(data) > 0 {
			respond.Created(w, json.RawMessage(data))
		} else {
			respond.Created(w, map[string]any{"success": true})
		}
	})

	// POST /api/servers/{id}/backups/{snapshotId}/restore
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/{id}/backups/{snapshotId}/restore", func(w http.ResponseWriter, r *http.Request) {
		handleSnapshotRestore(w, r, d, q, access, uploader, d.auditServer)
	})

	// DELETE /api/servers/{id}/backups/{snapshotId}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Delete("/{id}/backups/{snapshotId}", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
			return
		}
		snapshotID := chi.URLParam(r, "snapshotId")
		if _, ok := d.requestSnapshotControlData(w, r, server.NodeID,
			controls.DeleteSnapshot(&types.DeleteSnapshotRequest{ServerId: server.ID, SnapshotId: snapshotID}),
			"BACKUP_DELETE_FAILED", "Failed to delete snapshot"); !ok {
			return
		}
		now := time.Now()
		_ = q.SetSnapshotDeleted(r.Context(), db.SetSnapshotDeletedParams{ServerID: server.ID, SnapshotID: snapshotID, DeletedAt: &now})
		d.auditServer(r, "backup.delete", server.ID, map[string]any{"serverName": server.Name, "snapshotId": snapshotID})
		respond.OK(w, "Snapshot deleted successfully")
	})
}

func stopServerBeforeRestore(w http.ResponseWriter, r *http.Request, d *Deps, q *db.Queries, server db.Server, snapshotID string) bool {
	stopResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.StopServer(server.ID), 90*time.Second, false)
	if stopResult == nil || !stopResult.Success {
		stopErr := "Failed to stop server before restore"
		if stopResult != nil && stopResult.Error != "" {
			stopErr = stopResult.Error
		}
		_ = q.SetSnapshotFailed(r.Context(), db.SetSnapshotFailedParams{ServerID: server.ID, SnapshotID: snapshotID, LastError: &stopErr})
		respond.Error(w, http.StatusInternalServerError, "BACKUP_RESTORE_STOP_FAILED", stopErr)
		return false
	}
	_ = q.UpdateServerStatusOnly(r.Context(), db.UpdateServerStatusOnlyParams{ID: server.ID, Status: db.ServerStatusSTOPPING})
	return true
}

func createPreRestoreSnapshot(r *http.Request, d *Deps, q *db.Queries, server db.Server) *string {
	snapResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
		ServerId:      server.ID,
		IncludeWorlds: boolPtr(true),
		IncludeLogs:   boolPtr(false),
		IncludeCache:  boolPtr(false),
		Compressed:    boolPtr(true),
	}), 120*time.Second, false)
	if snapResult == nil || !snapResult.Success {
		return nil
	}
	raw := decodeSnapshotObject(snapResult.Data)
	id, ok := raw["id"].(string)
	if !ok || id == "" {
		return nil
	}
	_, _, _ = upsertDaemonSnapshotRecord(r, q, server, id, raw, map[string]any{"source": "restore-snapshot", "raw": raw})
	return &id
}

func verifyRestoredServerRoot(r *http.Request, d *Deps, server db.Server) bool {
	fileListResult := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID, controls.ListFiles(&types.ListFilesRequest{
		ServerId: server.ID, Path: "",
	}), 60*time.Second, false)
	if fileListResult == nil || !fileListResult.Success {
		return false
	}
	for _, entry := range decodeSnapshotArray(fileListResult.Data) {
		if name, ok := entry["name"].(string); ok && hasSuffixFold(name, ".jar") {
			return true
		}
	}
	return false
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

	_ = q.SetSnapshotPending(r.Context(), db.SetSnapshotPendingParams{ServerID: server.ID, SnapshotID: snapshotID})

	if wasRunning && !stopServerBeforeRestore(w, r, d, q, server, snapshotID) {
		return
	}

	var preRestoreSnapshotID *string
	if createSnapshot {
		preRestoreSnapshotID = createPreRestoreSnapshot(r, d, q, server)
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

	restoreVerified := verifyRestoredServerRoot(r, d, server)
	if !restoreVerified {
		verifyErr := "Restore verification failed: no server JAR found in server root"
		_ = q.SetSnapshotFailedIfNotDeleted(r.Context(), db.SetSnapshotFailedIfNotDeletedParams{ServerID: server.ID, SnapshotID: snapshotID, LastError: &verifyErr})
		respond.Error(w, http.StatusInternalServerError, "BACKUP_RESTORE_VERIFY_FAILED", "Snapshot restored but verification failed: no server JAR found in server root")
		return
	}

	if wasRunning && autoStart {
		if d.Plugins != nil {
			if err := d.Plugins.SyncBeforeStart(r.Context(), server.ID); err != nil {
				applog.With("server").Warn("Module sync before start failed", "serverId", server.ID, "error", err)
			}
		}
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
