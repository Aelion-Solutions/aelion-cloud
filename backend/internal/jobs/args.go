// Package jobs wires the River job queue (Postgres-native; replaces
// RabbitMQ) and ports the tracking-row semantics of
// backend/services/jobs/*.ts. River is the execution engine; the `jobs`
// table (internal/store/db, jobs.sql) remains the user-facing history row
// that phase-6's REST API will read, linked to its River job via
// river_job_id.
package jobs

import (
	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Tracked is embedded (by value, so its field is promoted into the parent's
// JSON encoding) by every JobArgs struct in this package. It carries the
// `jobs.id` tracking row's ID so the global tracking hooks (tracking.go) can
// find and update it without a river_job_id -> jobs.id reverse lookup on
// every hook invocation.
type Tracked struct {
	TrackingID string `json:"trackingId"`
}

// setTrackingID is called generically by Dispatcher.Enqueue via the
// ptrJobArgs constraint (dispatch.go); it never needs to be called
// directly.
func (t *Tracked) setTrackingID(id string) { t.TrackingID = id }

// Kind string constants equal the `job_type` Postgres enum values (and the
// DbJobType strings from shared generated mappers) so the tracking row's
// `type` column and the River job's `kind` column always agree, and so a
// tracking row can be joined back to the worker that will process it
// without a separate naming scheme.
const (
	KindServerStart          = string(db.JobTypeSERVERSTART)
	KindServerStop           = string(db.JobTypeSERVERSTOP)
	KindServerRestart        = string(db.JobTypeSERVERRESTART)
	KindServerBackup         = string(db.JobTypeSERVERBACKUP)
	KindSystemCleanup        = string(db.JobTypeSYSTEMCLEANUP)
	KindTemplateSync         = string(db.JobTypeTEMPLATESYNC)
	KindTemplateDeploy       = string(db.JobTypeTEMPLATEDEPLOY)
	KindGroupTemplateRollout = string(db.JobTypeGROUPTEMPLATEROLLOUT)
	KindPluginPrefetch       = string(db.JobTypePLUGINPREFETCH)

	// New job kinds (phase 5 debt fixes - no TS/Prisma equivalent existed).
	KindOffsiteBackupUpload = string(db.JobTypeOFFSITEBACKUPUPLOAD)
	KindLogRetentionCleanup = string(db.JobTypeLOGRETENTIONCLEANUP)
	KindEmailRetry          = string(db.JobTypeEMAILRETRY)

	// UNSPECIFIED, SERVER_RESTORE, SERVER_DEPLOY, NODE_SYNC, NODE_CLEANUP and
	// SYSTEM_BACKUP exist in the job_type enum (ported 1:1 from Prisma) but
	// have no TS processor registered under backend/services/jobs/
	// processors/ either - SERVER_DEPLOY in particular is only ever created
	// with queueName: 'jobs.tracking' (see routes/crud.ts, routes/actions.ts),
	// i.e. as a tracking-only row with no queue consumer. No River kind/
	// worker is registered for these types in this phase; Dispatcher's
	// tracking-only path (CreateTrackingOnly) still supports recording them.
)

// ServerActionArgs is embedded by the three server-lifecycle args types
// (one per River kind - Start/Stop/Restart) so their shared Work() logic
// (worker_serveraction.go) can operate on a single argument shape.
type ServerActionArgs struct {
	Tracked
	ServerID string `json:"serverId"`
}

// ServerStartArgs ports the JobType.SERVER_START payload.
type ServerStartArgs struct{ ServerActionArgs }

func (ServerStartArgs) Kind() string                 { return KindServerStart }
func (ServerStartArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueServer} }

// ServerStopArgs ports the JobType.SERVER_STOP payload.
type ServerStopArgs struct{ ServerActionArgs }

func (ServerStopArgs) Kind() string                 { return KindServerStop }
func (ServerStopArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueServer} }

// ServerRestartArgs ports the JobType.SERVER_RESTART payload.
type ServerRestartArgs struct{ ServerActionArgs }

func (ServerRestartArgs) Kind() string                 { return KindServerRestart }
func (ServerRestartArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueServer} }

// ServerBackupArgs ports server-backup.ts's payload (serverId + options).
type ServerBackupArgs struct {
	Tracked
	ServerID      string `json:"serverId"`
	Compress      bool   `json:"compress,omitempty"`
	IncludeWorlds *bool  `json:"includeWorlds,omitempty"`
	IncludeLogs   *bool  `json:"includeLogs,omitempty"`
	IncludeCache  *bool  `json:"includeCache,omitempty"`
}

func (ServerBackupArgs) Kind() string                 { return KindServerBackup }
func (ServerBackupArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueServer} }

// SystemCleanupArgs ports system-cleanup.ts's payload (no fields; the
// retention window is a worker constant like the TS `cleanup(30)` call).
type SystemCleanupArgs struct {
	Tracked
	OlderThanDays int `json:"olderThanDays,omitempty"`
}

func (SystemCleanupArgs) Kind() string                 { return KindSystemCleanup }
func (SystemCleanupArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueSystem} }

// TemplateSyncArgs ports template-sync.ts's payload.
type TemplateSyncArgs struct {
	Tracked
	TemplateID string   `json:"templateId"`
	NodeIDs    []string `json:"nodeIds,omitempty"`
	GroupID    string   `json:"groupId,omitempty"`
}

func (TemplateSyncArgs) Kind() string                 { return KindTemplateSync }
func (TemplateSyncArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueTemplate} }

// TemplateDeployArgs ports template-deploy.ts's payload.
type TemplateDeployArgs struct {
	Tracked
	ServerID          string `json:"serverId"`
	TemplateID        string `json:"templateId"`
	OverwriteFiles    bool   `json:"overwriteFiles"`
	RestartAfterApply bool   `json:"restartAfterApply"`
	CreateSnapshot    bool   `json:"createSnapshot"`
}

func (TemplateDeployArgs) Kind() string { return KindTemplateDeploy }
func (TemplateDeployArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueTemplate}
}

// GroupTemplateRolloutArgs ports group-template-rollout.ts's payload.
type GroupTemplateRolloutArgs struct {
	Tracked
	GroupID string `json:"groupId"`
	// LastAttempt is set by the worker when the job will not run again after an error.
	LastAttempt bool `json:"-"`
}

func (GroupTemplateRolloutArgs) Kind() string { return KindGroupTemplateRollout }
func (GroupTemplateRolloutArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueTemplate}
}

// PluginPrefetchArgs ports plugin-prefetch.ts's payload.
type PluginPrefetchArgs struct {
	Tracked
	PackageID string `json:"packageId"`
}

func (PluginPrefetchArgs) Kind() string                 { return KindPluginPrefetch }
func (PluginPrefetchArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueNode} }

// OffsiteBackupUploadArgs is a new job kind (phase 5 debt fix): uploading a
// snapshot to S3/MinIO used to happen inline from the snapshot-create
// request path and the backup scheduler (backend/services/backups/
// offsite.ts's runOffsiteUploadScaffold, called synchronously with no
// retry). It now runs as a retried background job.
type OffsiteBackupUploadArgs struct {
	Tracked
	ServerID   string  `json:"serverId"`
	SnapshotID string  `json:"snapshotId"`
	SourcePath *string `json:"sourcePath,omitempty"`
	SizeBytes  *int64  `json:"sizeBytes,omitempty"`
}

func (OffsiteBackupUploadArgs) Kind() string { return KindOffsiteBackupUpload }
func (OffsiteBackupUploadArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueServer}
}

// LogRetentionCleanupArgs is a new job kind (phase 5 debt fix): TS never
// purged system_logs/console_logs at all (DeleteSystemLogsBefore existed in
// the Go store from the log-sink port but had no caller). Retention window
// defaults to DefaultLogRetentionDays when zero.
type LogRetentionCleanupArgs struct {
	Tracked
	OlderThanDays int `json:"olderThanDays,omitempty"`
}

func (LogRetentionCleanupArgs) Kind() string { return KindLogRetentionCleanup }
func (LogRetentionCleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueSystem}
}

// EmailRetryArgs is a new job kind (phase 5 debt fix): outbound email sends
// (2FA/invite/reset mail) are currently best-effort/inline with no retry on
// transient SMTP failure. The domain call is shelled behind EmailSender
// pending the phase-6 email service port.
type EmailRetryArgs struct {
	Tracked
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func (EmailRetryArgs) Kind() string                 { return KindEmailRetry }
func (EmailRetryArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{Queue: QueueDefault} }
