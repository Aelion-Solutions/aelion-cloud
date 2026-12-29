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

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// principalFromContext extracts the authenticated caller from ctx (overridable
// in unit tests since auth's context key is unexported).
var principalFromContext = auth.FromContext

// ErrInvalidPayload is wrapped by CreateFromREST when a client supplies a
// disallowed, oversized, or malformed REST job payload or unsupported type.
var ErrInvalidPayload = errors.New("invalid job payload")

// ErrForbidden is wrapped by CreateFromREST when the caller lacks required
// secondary permissions (e.g. templates.read) or template-to-node access.
var ErrForbidden = errors.New("forbidden")

// ErrTooManyPendingJobs is wrapped by CreateFromREST when a user exceeds the
// active pending-job quota.
var ErrTooManyPendingJobs = errors.New("too many pending jobs")

// Resource bounds enforced on REST job creation (CLD-P1-06).
const (
	defaultMaxAttempts     = 3
	MinJobMaxAttempts      = 1
	MaxJobMaxAttempts      = 10
	MinJobPriority         = 0
	MaxJobPriority         = 10
	MaxRESTJobPayloadBytes = 64 << 10
	MaxUserPendingJobs     = 20
)

// NormalizeRESTOptions clamps caller-supplied MaxAttempts to [1, 10] and
// Priority to [0, 10] so REST clients cannot pin River retry slots or abuse
// queue scheduling.
func NormalizeRESTOptions(opts DispatchOptions) DispatchOptions {
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = defaultMaxAttempts
	}
	if opts.MaxAttempts < MinJobMaxAttempts {
		opts.MaxAttempts = MinJobMaxAttempts
	}
	if opts.MaxAttempts > MaxJobMaxAttempts {
		opts.MaxAttempts = MaxJobMaxAttempts
	}
	if opts.Priority < MinJobPriority {
		opts.Priority = MinJobPriority
	}
	if opts.Priority > MaxJobPriority {
		opts.Priority = MaxJobPriority
	}
	return opts
}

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

// isKnownTrackingJobType lists the valid Postgres job_type enum values that
// are tracking-only (no River worker). Any other non-executable job type
// supplied via REST is rejected as unknown.
func isKnownTrackingJobType(jobType db.JobType) bool {
	switch jobType {
	case db.JobTypeSERVERRESTORE,
		db.JobTypeSERVERDEPLOY,
		db.JobTypeNODESYNC,
		db.JobTypeNODECLEANUP,
		db.JobTypeSYSTEMBACKUP:
		return true
	default:
		return false
	}
}

// CreateFromREST routes a POST /api/jobs request to either the matching River
// worker or a known tracking-only job type after enforcing payload size limits,
// option bounds, secondary authorization (e.g. templates.read + template-to-node
// access for TEMPLATE_DEPLOY), and the per-user active pending-job quota.
// Unknown or unspecified job types are rejected on REST creation.
func (d *Dispatcher) CreateFromREST(ctx context.Context, jobType db.JobType, payload map[string]any, opts DispatchOptions) (db.Job, error) {
	gate := CreateGateFor(jobType)
	if !gate.Executable && !isKnownTrackingJobType(jobType) {
		return db.Job{}, fmt.Errorf("%w: unsupported job type %q", ErrInvalidPayload, jobType)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return db.Job{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if len(raw) > MaxRESTJobPayloadBytes {
		return db.Job{}, fmt.Errorf("%w: payload exceeds maximum size of %d bytes", ErrInvalidPayload, MaxRESTJobPayloadBytes)
	}

	opts = NormalizeRESTOptions(opts)

	if len(gate.AdditionalPerms) > 0 {
		if p := principalFromContext(ctx); p != nil && !HasAllRequiredPerms(p, gate) {
			return db.Job{}, fmt.Errorf("%w: missing required permission(s): %s", ErrForbidden, strings.Join(gate.AdditionalPerms, ", "))
		}
	}

	checkQuota := func() error {
		if opts.CreatedBy == nil || strings.TrimSpace(*opts.CreatedBy) == "" {
			return nil
		}
		return d.enforceUserPendingJobCap(ctx, strings.TrimSpace(*opts.CreatedBy), opts.MessageID)
	}

	switch jobType {
	case db.JobTypeSERVERSTART:
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args := ServerStartArgs{ServerActionArgs: ServerActionArgs{ServerID: opts.ResourceIDOrEmpty()}}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSERVERSTOP:
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args := ServerStopArgs{ServerActionArgs: ServerActionArgs{ServerID: opts.ResourceIDOrEmpty()}}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSERVERRESTART:
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args := ServerRestartArgs{ServerActionArgs: ServerActionArgs{ServerID: opts.ResourceIDOrEmpty()}}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSERVERBACKUP:
		args := ServerBackupArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid backup payload: %v", ErrInvalidPayload, err)
		}
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		// Bind identity from resourceId only - payload must not override ACL target.
		args.ServerID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeSYSTEMCLEANUP:
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args := SystemCleanupArgs{}
		_ = json.Unmarshal(raw, &args)
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeTEMPLATESYNC:
		args := TemplateSyncArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid template sync payload: %v", ErrInvalidPayload, err)
		}
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args.TemplateID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeTEMPLATEDEPLOY:
		args := TemplateDeployArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid template deploy payload: %v", ErrInvalidPayload, err)
		}
		args.TemplateID = strings.TrimSpace(args.TemplateID)
		if args.TemplateID == "" {
			return db.Job{}, fmt.Errorf("%w: templateId is required for TEMPLATE_DEPLOY", ErrInvalidPayload)
		}
		args.ServerID = opts.ResourceIDOrEmpty()
		if err := d.validateTemplateDeployAccess(ctx, args.TemplateID, args.ServerID); err != nil {
			return db.Job{}, err
		}
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeGROUPTEMPLATEROLLOUT:
		args := GroupTemplateRolloutArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid group rollout payload: %v", ErrInvalidPayload, err)
		}
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args.GroupID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypePLUGINPREFETCH:
		args := PluginPrefetchArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid plugin prefetch payload: %v", ErrInvalidPayload, err)
		}
		if err := checkQuota(); err != nil {
			return db.Job{}, err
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
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		// Never accept caller-supplied filesystem paths; worker resolves snapshot from DB.
		args.SourcePath = nil
		args.ServerID = opts.ResourceIDOrEmpty()
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeLOGRETENTIONCLEANUP:
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		args := LogRetentionCleanupArgs{}
		_ = json.Unmarshal(raw, &args)
		return Enqueue(ctx, d, jobType, args, opts)
	case db.JobTypeEMAILRETRY:
		args := EmailRetryArgs{}
		if err := json.Unmarshal(raw, &args); err != nil {
			return db.Job{}, fmt.Errorf("%w: invalid email retry payload: %v", ErrInvalidPayload, err)
		}
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		return Enqueue(ctx, d, jobType, args, opts)
	default:
		if err := checkQuota(); err != nil {
			return db.Job{}, err
		}
		return d.CreateTrackingOnly(ctx, jobType, payload, opts)
	}
}

func (d *Dispatcher) enforceUserPendingJobCap(ctx context.Context, userID string, messageID *string) error {
	if d == nil || d.st == nil || d.st.Queries == nil {
		return nil
	}
	activeCount, err := d.st.Queries.CountJobs(ctx, db.CountJobsParams{
		CreatedBy: &userID,
		Statuses:  []db.JobStatus{db.JobStatusPENDING, db.JobStatusPROCESSING},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("check active job quota: %w", err)
	}
	if activeCount < MaxUserPendingJobs {
		return nil
	}
	// Allow idempotency replays to resolve to their existing job row.
	if messageID != nil && strings.TrimSpace(*messageID) != "" {
		if _, err := d.st.Queries.GetJobByMessageID(ctx, db.GetJobByMessageIDParams{
			MessageID: messageID,
			CreatedBy: &userID,
		}); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%w: active job limit (%d) reached for user", ErrTooManyPendingJobs, MaxUserPendingJobs)
}

func (d *Dispatcher) validateTemplateDeployAccess(ctx context.Context, templateID, serverID string) error {
	if d == nil || d.st == nil || d.st.Queries == nil {
		return nil
	}
	tpl, err := d.st.Queries.GetTemplateForApplyByID(ctx, templateID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: template %q not found", ErrInvalidPayload, templateID)
		}
		return fmt.Errorf("load template for deploy validation: %w", err)
	}
	var allowedNodes []string
	if len(tpl.AllowedNodeIds) > 0 {
		_ = json.Unmarshal(tpl.AllowedNodeIds, &allowedNodes)
	}
	if len(allowedNodes) == 0 || serverID == "" {
		return nil
	}
	srv, err := d.st.Queries.GetServerByID(ctx, serverID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: server %q not found", ErrInvalidPayload, serverID)
		}
		return fmt.Errorf("load server for deploy validation: %w", err)
	}
	for _, nid := range allowedNodes {
		if nid == srv.NodeID {
			return nil
		}
	}
	return fmt.Errorf("%w: template %q is not accessible on node %q", ErrForbidden, templateID, srv.NodeID)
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

// IsGroupRolloutQueued reports whether the job of a group's full rollout is running or
// will run again.
func (d *Dispatcher) IsGroupRolloutQueued(ctx context.Context, groupID string) (bool, error) {
	if d.river == nil {
		return true, nil
	}
	res, err := d.river.JobList(ctx, river.NewJobListParams().
		Kinds(KindGroupTemplateRollout).
		States(rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable,
			rivertype.JobStateRunning, rivertype.JobStateScheduled).
		Where("args->>'groupId' = @group_id", river.NamedArgs{"group_id": groupID}).
		First(1))
	if err != nil {
		return false, err
	}
	return len(res.Jobs) > 0, nil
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
