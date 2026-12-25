package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ErrInvalidPayload is wrapped by CreateFromREST when a client supplies a
// disallowed or malformed REST job payload.
var ErrInvalidPayload = errors.New("invalid job payload")

// defaultMaxAttempts matches queue.ts's createJob default
// (`options.maxAttempts ?? 3`).
const defaultMaxAttempts = 3

// Dispatcher ports the transactional half of JobQueueService.createJob: it
// creates the panel-visible `jobs` tracking row and enqueues the River job
// in a single Postgres transaction. This is a debt fix over the TS
// implementation, which wrote the Postgres row and published to RabbitMQ as
// two separate, non-atomic operations (dispatchJobMessage could fail or be
// skipped - rabbitmq.isAvailable() - after the row was already committed).
type Dispatcher struct {
	st    *store.Store
	river *river.Client[pgx.Tx]
	pub   events.Publisher
}

func NewDispatcher(st *store.Store, riverClient *river.Client[pgx.Tx]) *Dispatcher {
	return &Dispatcher{st: st, river: riverClient, pub: events.NopPublisher{}}
}

// SetPublisher wires panel job-updated publishes (ports emitJobUpdate).
func (d *Dispatcher) SetPublisher(pub events.Publisher) {
	if pub == nil {
		pub = events.NopPublisher{}
	}
	d.pub = pub
}

// DispatchOptions mirrors CreateJobOptions from queue.ts, minus queueName
// (River derives the queue from the worker's registration) and messageId
// (River doesn't need one).
type DispatchOptions struct {
	// Priority uses the TS 0-10 scale (higher = more urgent); MapPriority
	// converts it to River's 1(highest)-4(lowest) scale.
	Priority int
	// MaxAttempts defaults to 3 when zero.
	MaxAttempts  int
	ResourceType *string
	ResourceID   *string
	// messageId (Idempotency-Key) is stored for REST dedupe; River does not
	// need it.
	MessageID *string
	CreatedBy *string
	// ScheduledAt delays the job's first availability; zero means "now".
	ScheduledAt time.Time
}

// ptrJobArgs constrains T so that *T both implements river.JobArgs (true of
// any T with a value-receiver Kind() method, which is how every JobArgs
// struct in this package is defined) and exposes the unexported
// setTrackingID setter promoted from an embedded Tracked. This lets Enqueue
// populate TrackingID generically without a type switch over every job kind.
type ptrJobArgs[T any] interface {
	*T
	river.JobArgs
	setTrackingID(string)
}

// Enqueue creates a tracking row and inserts the matching River job inside
// one transaction: if either write fails, neither is visible.
func Enqueue[T any, PT ptrJobArgs[T]](ctx context.Context, d *Dispatcher, jobType db.JobType, args T, opts DispatchOptions) (db.Job, error) {
	trackingID := store.NewID()
	PT(&args).setTrackingID(trackingID)

	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}

	payload, err := json.Marshal(args)
	if err != nil {
		return db.Job{}, err
	}

	tx, err := d.st.Pool.Begin(ctx)
	if err != nil {
		return db.Job{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := d.st.Queries.WithTx(tx)

	row, err := qtx.CreateJobIdempotent(ctx, db.CreateJobIdempotentParams{
		ID:           trackingID,
		Type:         jobType,
		Priority:     int32(opts.Priority),
		Payload:      payload,
		ResourceType: opts.ResourceType,
		ResourceID:   opts.ResourceID,
		MaxAttempts:  int32(maxAttempts),
		CreatedBy:    opts.CreatedBy,
		MessageID:    opts.MessageID,
	})
	if err != nil {
		return db.Job{}, err
	}

	// Idempotency replay: the conflict returned an existing row, so do not
	// insert a duplicate River job.
	if opts.MessageID != nil && *opts.MessageID != "" && row.ID != trackingID {
		_ = tx.Rollback(ctx)
		return row, nil
	}

	insertOpts := &river.InsertOpts{
		MaxAttempts: maxAttempts,
		Priority:    MapPriority(opts.Priority),
	}
	if !opts.ScheduledAt.IsZero() {
		insertOpts.ScheduledAt = opts.ScheduledAt
	}

	result, err := d.river.InsertTx(ctx, tx, PT(&args), insertOpts)
	if err != nil {
		return db.Job{}, err
	}
	riverJobID := result.Job.ID

	if err := qtx.SetJobRiverID(ctx, db.SetJobRiverIDParams{ID: trackingID, RiverJobID: &riverJobID}); err != nil {
		return db.Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return db.Job{}, err
	}

	row.RiverJobID = &riverJobID
	EmitJobUpdated(ctx, d.st.Queries, d.pub, trackingID)
	return row, nil
}

// CreateFromREST routes a POST /api/jobs request to either a River worker or
// the tracking-only path. Executable job types (SERVER_START, TEMPLATE_SYNC,
// etc.) are enqueued; all other types become tracking-only rows.
func (d *Dispatcher) CreateFromREST(ctx context.Context, jobType db.JobType, payload map[string]any, opts DispatchOptions) (db.Job, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return db.Job{}, err
	}

	switch jobType {
	case db.JobTypeSERVERSTART:
		args := ServerStartArgs{ServerActionArgs: ServerActionArgs{ServerID: opts.ResourceIDOrEmpty()}}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSERVERSTOP:
		args := ServerStopArgs{ServerActionArgs: ServerActionArgs{ServerID: opts.ResourceIDOrEmpty()}}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSERVERRESTART:
		args := ServerRestartArgs{ServerActionArgs: ServerActionArgs{ServerID: opts.ResourceIDOrEmpty()}}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSERVERBACKUP:
		args := ServerBackupArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("invalid backup payload: %w", err)
		}
		// Bind identity from resourceId only - payload must not override ACL target.
		args.ServerID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSYSTEMCLEANUP:
		args := SystemCleanupArgs{}
		_ = json.Unmarshal(raw, &args)
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeTEMPLATESYNC:
		args := TemplateSyncArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("invalid template sync payload: %w", err)
		}
		args.TemplateID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeTEMPLATEDEPLOY:
		args := TemplateDeployArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("invalid template deploy payload: %w", err)
		}
		args.ServerID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeGROUPTEMPLATEROLLOUT:
		args := GroupTemplateRolloutArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("invalid group rollout payload: %w", err)
		}
		args.GroupID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypePLUGINPREFETCH:
		args := PluginPrefetchArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("invalid plugin prefetch payload: %w", err)
		}
		args.PackageID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeOFFSITEBACKUPUPLOAD:
		args := OffsiteBackupUploadArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid offsite upload payload: %v", ErrInvalidPayload, err)
		}
		if args.SourcePath != nil && strings.TrimSpace(*args.SourcePath) != "" {
			return db.Job{}, fmt.Errorf("%w: sourcePath is not permitted in REST offsite upload payloads", ErrInvalidPayload)
		}
		// Never accept caller-supplied filesystem paths; worker resolves snapshot from DB.
		args.SourcePath = nil
		args.ServerID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeLOGRETENTIONCLEANUP:
		args := LogRetentionCleanupArgs{}
		_ = json.Unmarshal(raw, &args)
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeEMAILRETRY:
		args := EmailRetryArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("invalid email retry payload: %w", err)
		}
		return Enqueue(ctx, d, jobType, args, opts)
	default:
		return d.CreateTrackingOnly(ctx, jobType, payload, opts)
	}
}

// ResourceIDOrEmpty returns the string value of ResourceID or "" if nil.
func (o DispatchOptions) ResourceIDOrEmpty() string {
	if o.ResourceID == nil {
		return ""
	}
	return *o.ResourceID
}

// CreateTrackingOnly ports the TS `queueName: 'jobs.tracking'` pattern: a
// row created purely for progress/status visibility with no queue consumer
// (e.g. SERVER_DEPLOY, created directly by the servers domain as
// provisioning progresses). No River job is inserted, so river_job_id stays
// NULL; ListStaleTrackingOnlyJobs/FailTrackingJobsByResource are how these
// rows get resolved or recovered since River's own mechanisms never see
// them.
func (d *Dispatcher) CreateTrackingOnly(ctx context.Context, jobType db.JobType, payload any, opts DispatchOptions) (db.Job, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return db.Job{}, err
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	params := db.CreateJobParams{
		ID:           store.NewID(),
		Type:         jobType,
		Priority:     int32(opts.Priority),
		Payload:      raw,
		ResourceType: opts.ResourceType,
		ResourceID:   opts.ResourceID,
		MaxAttempts:  int32(maxAttempts),
		CreatedBy:    opts.CreatedBy,
		MessageID:    opts.MessageID,
	}
	var row db.Job
	if opts.MessageID != nil && *opts.MessageID != "" {
		row, err = d.st.Queries.CreateJobIdempotent(ctx, db.CreateJobIdempotentParams(params))
	} else {
		row, err = d.st.Queries.CreateJob(ctx, params)
	}
	if err != nil {
		return db.Job{}, err
	}
	EmitJobUpdated(ctx, d.st.Queries, d.pub, row.ID)
	return row, nil
}

// CancelJob ports cancelJobById: pending/tracking-only jobs are cancelled
// immediately, running jobs are flagged and left for the WorkEnd hook
// (tracking.go) to finalize once River's context cancellation propagates
// and the worker returns.
func (d *Dispatcher) CancelJob(ctx context.Context, jobID string, requestedBy *string) error {
	row, err := d.st.Queries.GetJobByID(ctx, jobID)
	if err != nil {
		return err
	}
	switch row.Status {
	case db.JobStatusCOMPLETED, db.JobStatusFAILED, db.JobStatusCANCELLED:
		return nil
	}

	reason := "cancelled by request"

	if row.RiverJobID == nil {
		if row.Status == db.JobStatusPENDING {
			return d.st.Queries.CancelJobRow(ctx, db.CancelJobRowParams{ID: jobID, Error: &reason})
		}
		return d.st.Queries.RequestJobCancellation(ctx, db.RequestJobCancellationParams{ID: jobID, CancelRequestedBy: requestedBy})
	}

	riverRow, err := d.river.JobCancel(ctx, *row.RiverJobID)
	if err != nil {
		return err
	}
	if riverRow.State == rivertype.JobStateRunning {
		return d.st.Queries.RequestJobCancellation(ctx, db.RequestJobCancellationParams{ID: jobID, CancelRequestedBy: requestedBy})
	}
	return d.st.Queries.CancelJobRow(ctx, db.CancelJobRowParams{ID: jobID, Error: &reason})
}
