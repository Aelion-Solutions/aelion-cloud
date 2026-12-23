// statuslifecycle.go ports backend/rpc/server-status-lifecycle.ts:
// buildServerStatusLifecycleUpdate builds the DB field set for a daemon
// serverStatusChanged event (startedAt/stoppedAt/lastBootDurationMs).
package servers

import (
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// StatusLifecycleUpdate mirrors ServerStatusLifecycleUpdate. Optional fields
// use presence flags because the DB writer must distinguish "leave as is"
// from "set to null" (StoppedAt on RUNNING transitions).
type StatusLifecycleUpdate struct {
	Status db.ServerStatus

	SetStartedAt bool
	StartedAt    *time.Time

	SetStoppedAt bool
	StoppedAt    *time.Time

	SetLastBootDurationMs bool
	LastBootDurationMs    *int32
}

// StatusLifecycleOpts mirrors the opts bag (bootDurationMs is untyped in TS
// - the daemon proto field is *int64, hence the pointer here).
type StatusLifecycleOpts struct {
	BootDurationMs *int64
	Now            time.Time
}

// BuildServerStatusLifecycleUpdate ports buildServerStatusLifecycleUpdate:
// boot duration is recorded only on RUNNING transitions when the daemon
// sends it.
func BuildServerStatusLifecycleUpdate(status types.ServerStatus, opts StatusLifecycleOpts) StatusLifecycleUpdate {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	update := StatusLifecycleUpdate{Status: mappers.ServerStatusToDb(status)}

	switch status {
	case types.ServerStatus_SERVER_STATUS_RUNNING:
		nowCopy := now
		update.SetStartedAt = true
		update.StartedAt = &nowCopy
		update.SetStoppedAt = true
		update.StoppedAt = nil
		if opts.BootDurationMs != nil {
			bootMs := int32(*opts.BootDurationMs)
			update.SetLastBootDurationMs = true
			update.LastBootDurationMs = &bootMs
		}
	case types.ServerStatus_SERVER_STATUS_STOPPED, types.ServerStatus_SERVER_STATUS_CRASHED, types.ServerStatus_SERVER_STATUS_ERROR:
		nowCopy := now
		update.SetStoppedAt = true
		update.StoppedAt = &nowCopy
	}

	return update
}
