package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestLongRunningWorkersDeclare30MinuteTimeout(t *testing.T) {
	t.Parallel()
	if got := (&TemplateSyncWorker{}).Timeout(&river.Job[TemplateSyncArgs]{}); got != 30*time.Minute {
		t.Fatalf("TemplateSyncWorker.Timeout() = %v, want 30m", got)
	}
	if got := (&TemplateDeployWorker{}).Timeout(&river.Job[TemplateDeployArgs]{}); got != 30*time.Minute {
		t.Fatalf("TemplateDeployWorker.Timeout() = %v, want 30m", got)
	}
	if got := (&GroupTemplateRolloutWorker{}).Timeout(&river.Job[GroupTemplateRolloutArgs]{}); got != 30*time.Minute {
		t.Fatalf("GroupTemplateRolloutWorker.Timeout() = %v, want 30m", got)
	}
	if got := (&OffsiteBackupUploadWorker{}).Timeout(&river.Job[OffsiteBackupUploadArgs]{}); got != 30*time.Minute {
		t.Fatalf("OffsiteBackupUploadWorker.Timeout() = %v, want 30m", got)
	}
	if got := (&ServerBackupWorker{}).Timeout(&river.Job[ServerBackupArgs]{}); got != 30*time.Minute {
		t.Fatalf("ServerBackupWorker.Timeout() = %v, want 30m", got)
	}
}

func TestPeriodicCleanupJobsScheduled(t *testing.T) {
	t.Parallel()
	periodic := PeriodicCleanupJobs()
	if len(periodic) < 2 {
		t.Fatalf("expected >= 2 periodic cleanup jobs, got %d", len(periodic))
	}
}

func TestTemplateDeployGateRequiresTemplatesRead(t *testing.T) {
	t.Parallel()
	gate := CreateGateFor(db.JobTypeTEMPLATEDEPLOY)
	if !gate.Executable || gate.ExtraPerm != "servers.execute" || gate.Scope != ResourceServer {
		t.Fatalf("unexpected TEMPLATE_DEPLOY gate: %+v", gate)
	}
	if len(gate.AdditionalPerms) != 1 || gate.AdditionalPerms[0] != "templates.read" {
		t.Fatalf("AdditionalPerms = %v, want [templates.read]", gate.AdditionalPerms)
	}

	// Operator with servers.execute but WITHOUT templates.read must be denied.
	noTplRead := &auth.Principal{
		UserID:      "u1",
		Role:        "operator",
		Method:      auth.MethodJWT,
		Permissions: []string{"jobs.create", "servers.execute"},
	}
	if HasAllRequiredPerms(noTplRead, gate) {
		t.Fatal("expected user without templates.read to be denied TEMPLATE_DEPLOY")
	}

	// Operator with both servers.execute and templates.read passes.
	withTplRead := &auth.Principal{
		UserID:      "u1",
		Role:        "operator",
		Method:      auth.MethodJWT,
		Permissions: []string{"jobs.create", "servers.execute", "templates.read"},
	}
	if !HasAllRequiredPerms(withTplRead, gate) {
		t.Fatal("expected user with servers.execute + templates.read to pass")
	}

	// API key with admin role must still carry explicit templates.read.
	apiKeyNoTplRead := &auth.Principal{
		UserID:      "u1",
		Role:        "admin",
		Method:      auth.MethodAPIKey,
		Permissions: []string{"jobs.create", "servers.execute"},
	}
	if HasAllRequiredPerms(apiKeyNoTplRead, gate) {
		t.Fatal("API key lacking templates.read must be denied even for admin user")
	}
}

func TestNormalizeRESTOptionsBounds(t *testing.T) {
	t.Parallel()
	got := NormalizeRESTOptions(DispatchOptions{MaxAttempts: 32767, Priority: 999})
	if got.MaxAttempts != MaxJobMaxAttempts {
		t.Fatalf("MaxAttempts = %d, want %d", got.MaxAttempts, MaxJobMaxAttempts)
	}
	if got.Priority != MaxJobPriority {
		t.Fatalf("Priority = %d, want %d", got.Priority, MaxJobPriority)
	}

	low := NormalizeRESTOptions(DispatchOptions{MaxAttempts: 0, Priority: -5})
	if low.MaxAttempts != defaultMaxAttempts {
		t.Fatalf("default MaxAttempts = %d, want %d", low.MaxAttempts, defaultMaxAttempts)
	}
	if low.Priority != MinJobPriority {
		t.Fatalf("clamped Priority = %d, want %d", low.Priority, MinJobPriority)
	}
}

type restLimitsStubDB struct {
	activeJobCount int32
	allowedNodeIDs []string
	serverNodeID   string
}

type restLimitsRow struct {
	scan func(dest ...any) error
}

func (r restLimitsRow) Scan(dest ...any) error { return r.scan(dest...) }

func (s *restLimitsStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (s *restLimitsStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (s *restLimitsStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "CountJobs"):
		return restLimitsRow{scan: func(dest ...any) error {
			*dest[0].(*int32) = s.activeJobCount
			return nil
		}}
	case strings.Contains(sql, "GetJobByMessageID"):
		return restLimitsRow{scan: func(dest ...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetTemplateForApplyByID"):
		raw, _ := json.Marshal(s.allowedNodeIDs)
		return restLimitsRow{scan: func(dest ...any) error {
			*dest[0].(*string) = "tpl-secret"
			*dest[1].(*string) = "Secret Template"
			*dest[2].(*[]byte) = raw
			return nil
		}}
	case strings.Contains(sql, "GetServerByID"):
		return restLimitsRow{scan: func(dest ...any) error {
			// Scan NodeID into column index 3 of servers SELECT *
			if len(dest) > 3 {
				if p, ok := dest[3].(*string); ok {
					*p = s.serverNodeID
				}
			}
			return nil
		}}
	default:
		return restLimitsRow{scan: func(dest ...any) error { return pgx.ErrNoRows }}
	}
}

func TestCreateFromRESTSecurityAndResourceBounds(t *testing.T) {
	stub := &restLimitsStubDB{
		activeJobCount: 0,
		allowedNodeIDs: []string{"node-admin-only"},
		serverNodeID:   "node-user-1",
	}
	disp := NewDispatcher(&store.Store{Queries: db.New(stub)}, nil)

	// 1. Unknown / arbitrary tracking-only job types rejected on REST creation.
	for _, badType := range []db.JobType{db.JobType("CUSTOM_TRACKING"), db.JobTypeUNSPECIFIED, db.JobType("")} {
		if _, err := disp.CreateFromREST(context.Background(), badType, map[string]any{"k": "v"}, DispatchOptions{}); !errors.Is(err, ErrInvalidPayload) {
			t.Fatalf("unknown job type %q err = %v, want ErrInvalidPayload", badType, err)
		}
	}

	// 2. Payload > 64 KiB rejected.
	hugePayload := map[string]any{"blob": strings.Repeat("x", MaxRESTJobPayloadBytes+1024)}
	_, err := disp.CreateFromREST(context.Background(), db.JobTypeSERVERBACKUP, hugePayload, DispatchOptions{})
	if !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("oversized payload err = %v, want ErrInvalidPayload", err)
	}

	// 3. Per-user active pending-job cap (>= 20) rejected.
	stub.activeJobCount = MaxUserPendingJobs
	uid := "user-flood"
	_, err = disp.CreateFromREST(context.Background(), db.JobTypeSERVERSTART, map[string]any{}, DispatchOptions{CreatedBy: &uid})
	if !errors.Is(err, ErrTooManyPendingJobs) {
		t.Fatalf("pending-cap err = %v, want ErrTooManyPendingJobs", err)
	}
	stub.activeJobCount = 0

	// 4. TEMPLATE_DEPLOY without templates.read permission rejected with ErrForbidden.
	prevExtractor := principalFromContext
	t.Cleanup(func() { principalFromContext = prevExtractor })
	principalFromContext = func(context.Context) *auth.Principal {
		return &auth.Principal{
			UserID:      "u-op",
			Role:        "operator",
			Method:      auth.MethodJWT,
			Permissions: []string{"jobs.create", "servers.execute"},
		}
	}
	srvID := "srv-1"
	_, err = disp.CreateFromREST(context.Background(), db.JobTypeTEMPLATEDEPLOY, map[string]any{"templateId": "tpl-secret"}, DispatchOptions{
		ResourceID: &srvID,
		CreatedBy:  &uid,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("missing templates.read err = %v, want ErrForbidden", err)
	}

	// 5. TEMPLATE_DEPLOY with templates.read but targeting disallowed node rejected with ErrForbidden.
	principalFromContext = func(context.Context) *auth.Principal {
		return &auth.Principal{
			UserID:      "u-op",
			Role:        "operator",
			Method:      auth.MethodJWT,
			Permissions: []string{"jobs.create", "servers.execute", "templates.read"},
		}
	}
	_, err = disp.CreateFromREST(context.Background(), db.JobTypeTEMPLATEDEPLOY, map[string]any{"templateId": "tpl-secret"}, DispatchOptions{
		ResourceID: &srvID,
		CreatedBy:  &uid,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("template node restriction err = %v, want ErrForbidden", err)
	}
}
