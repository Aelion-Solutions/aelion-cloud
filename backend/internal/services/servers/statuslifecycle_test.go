// Table-driven port of the field transitions asserted against
// backend/rpc/server-status-lifecycle.ts's buildServerStatusLifecycleUpdate.
package servers

import (
	"testing"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestBuildServerStatusLifecycleUpdate(t *testing.T) {
	now := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	bootMs := int64(4500)

	cases := []struct {
		name   string
		status types.ServerStatus
		opts   StatusLifecycleOpts

		wantStatus    db.ServerStatus
		wantSetStart  bool
		wantStartAt   *time.Time
		wantSetStop   bool
		wantStopAt    *time.Time
		wantSetBootMs bool
		wantBootMs    *int32
	}{
		{
			name:          "running sets startedAt, clears stoppedAt, sets boot duration",
			status:        types.ServerStatus_SERVER_STATUS_RUNNING,
			opts:          StatusLifecycleOpts{Now: now, BootDurationMs: &bootMs},
			wantStatus:    db.ServerStatusRUNNING,
			wantSetStart:  true,
			wantStartAt:   &now,
			wantSetStop:   true,
			wantStopAt:    nil,
			wantSetBootMs: true,
			wantBootMs:    int32Ptr(4500),
		},
		{
			name:         "running without boot duration leaves lastBootDurationMs untouched",
			status:       types.ServerStatus_SERVER_STATUS_RUNNING,
			opts:         StatusLifecycleOpts{Now: now},
			wantStatus:   db.ServerStatusRUNNING,
			wantSetStart: true,
			wantStartAt:  &now,
			wantSetStop:  true,
			wantStopAt:   nil,
		},
		{
			name:        "stopped sets stoppedAt only",
			status:      types.ServerStatus_SERVER_STATUS_STOPPED,
			opts:        StatusLifecycleOpts{Now: now},
			wantStatus:  db.ServerStatusSTOPPED,
			wantSetStop: true,
			wantStopAt:  &now,
		},
		{
			name:        "crashed sets stoppedAt",
			status:      types.ServerStatus_SERVER_STATUS_CRASHED,
			opts:        StatusLifecycleOpts{Now: now},
			wantStatus:  db.ServerStatusCRASHED,
			wantSetStop: true,
			wantStopAt:  &now,
		},
		{
			name:        "error sets stoppedAt",
			status:      types.ServerStatus_SERVER_STATUS_ERROR,
			opts:        StatusLifecycleOpts{Now: now},
			wantStatus:  db.ServerStatusERROR,
			wantSetStop: true,
			wantStopAt:  &now,
		},
		{
			name:       "starting touches neither startedAt nor stoppedAt",
			status:     types.ServerStatus_SERVER_STATUS_STARTING,
			opts:       StatusLifecycleOpts{Now: now},
			wantStatus: db.ServerStatusSTARTING,
		},
		{
			name:       "stopping touches neither startedAt nor stoppedAt",
			status:     types.ServerStatus_SERVER_STATUS_STOPPING,
			opts:       StatusLifecycleOpts{Now: now},
			wantStatus: db.ServerStatusSTOPPING,
		},
		{
			name:       "restarting touches neither startedAt nor stoppedAt",
			status:     types.ServerStatus_SERVER_STATUS_RESTARTING,
			opts:       StatusLifecycleOpts{Now: now},
			wantStatus: db.ServerStatusRESTARTING,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := BuildServerStatusLifecycleUpdate(c.status, c.opts)

			if got.Status != c.wantStatus {
				t.Errorf("Status = %v, want %v", got.Status, c.wantStatus)
			}
			if got.SetStartedAt != c.wantSetStart {
				t.Errorf("SetStartedAt = %v, want %v", got.SetStartedAt, c.wantSetStart)
			}
			if !timePtrEqual(got.StartedAt, c.wantStartAt) {
				t.Errorf("StartedAt = %v, want %v", got.StartedAt, c.wantStartAt)
			}
			if got.SetStoppedAt != c.wantSetStop {
				t.Errorf("SetStoppedAt = %v, want %v", got.SetStoppedAt, c.wantSetStop)
			}
			if !timePtrEqual(got.StoppedAt, c.wantStopAt) {
				t.Errorf("StoppedAt = %v, want %v", got.StoppedAt, c.wantStopAt)
			}
			if got.SetLastBootDurationMs != c.wantSetBootMs {
				t.Errorf("SetLastBootDurationMs = %v, want %v", got.SetLastBootDurationMs, c.wantSetBootMs)
			}
			if !int32PtrEqual(got.LastBootDurationMs, c.wantBootMs) {
				t.Errorf("LastBootDurationMs = %v, want %v", got.LastBootDurationMs, c.wantBootMs)
			}
		})
	}
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func int32Ptr(v int32) *int32 { return &v }

func int32PtrEqual(a, b *int32) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
