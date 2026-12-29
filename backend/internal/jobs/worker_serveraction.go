// worker_serveraction.go ports server-lifecycle.ts and server-backup.ts.
// REST POST /servers/{id}/{action} stays on sync LifecycleService.PerformAction
// (immediate UX, no River tracking row). These workers handle Jobs API creates
// for SERVER_START/STOP/RESTART/BACKUP. Both paths share servers.BuildStartConfig.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// ServerActionDeps are the dependencies shared by the server lifecycle and
// backup workers.
type ServerActionDeps struct {
	Queries *db.Queries
	Nodes   *nodes.Manager
	Modules servers.ModuleSyncer
	Pub     events.Publisher
	Log     *slog.Logger
}

type serverActionKind string

const (
	serverActionStart   serverActionKind = "start"
	serverActionStop    serverActionKind = "stop"
	serverActionRestart serverActionKind = "restart"
)

// runServerAction ports runServerActionJob.
func (d ServerActionDeps) runServerAction(ctx context.Context, trackingID, serverID string, action serverActionKind) error {
	server, err := d.Queries.GetServerByID(ctx, serverID)
	if err != nil {
		return fmt.Errorf("load server for job: %w", err)
	}

	if err := UpdateJobProgress(ctx, d.Queries, d.Pub, db.UpdateJobProgressParams{ID: trackingID, Progress: 25}); err != nil {
		d.Log.Warn("failed to update job progress", "trackingId", trackingID, "error", err)
	}

	var builder controls.Builder
	switch action {
	case serverActionStart:
		builder = controls.StartServerFromConfig(servers.BuildStartConfig(server))
	case serverActionStop:
		builder = controls.StopServer(server.ID)
	case serverActionRestart:
		builder = controls.RestartServer(server.ID)
	}

	if action != serverActionStop && d.Modules != nil {
		if err := d.Modules.SyncBeforeStart(ctx, server.ID); err != nil {
			d.Log.Warn("Module sync before start failed", "serverId", server.ID, "error", err)
		}
	}
	result := d.Nodes.RequestNodeControl(ctx, server.NodeID, builder, 0, true)
	if result == nil {
		return fmt.Errorf("node %s unavailable or timed out for server:%s", server.NodeID, action)
	}
	if !result.Success {
		if result.Error != "" {
			return errors.New(result.Error)
		}
		return fmt.Errorf("daemon rejected server:%s", action)
	}

	if action == serverActionStart {
		if err := d.Queries.UpdateServerStatusStarting(ctx, server.ID); err != nil {
			return fmt.Errorf("update server status: %w", err)
		}
		return nil
	}

	nextStatus := db.ServerStatusSTOPPING
	if action == serverActionRestart {
		nextStatus = db.ServerStatusRESTARTING
	}
	if err := d.Queries.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: server.ID, Status: nextStatus}); err != nil {
		return fmt.Errorf("update server status: %w", err)
	}
	return nil
}

// ServerStartWorker ports the JobType.SERVER_START processor.
type ServerStartWorker struct {
	river.WorkerDefaults[ServerStartArgs]
	Deps ServerActionDeps
}

func (w *ServerStartWorker) Work(ctx context.Context, job *river.Job[ServerStartArgs]) error {
	return w.Deps.runServerAction(ctx, job.Args.TrackingID, job.Args.ServerID, serverActionStart)
}

// ServerStopWorker ports the JobType.SERVER_STOP processor.
type ServerStopWorker struct {
	river.WorkerDefaults[ServerStopArgs]
	Deps ServerActionDeps
}

func (w *ServerStopWorker) Work(ctx context.Context, job *river.Job[ServerStopArgs]) error {
	return w.Deps.runServerAction(ctx, job.Args.TrackingID, job.Args.ServerID, serverActionStop)
}

// ServerRestartWorker ports the JobType.SERVER_RESTART processor.
type ServerRestartWorker struct {
	river.WorkerDefaults[ServerRestartArgs]
	Deps ServerActionDeps
}

func (w *ServerRestartWorker) Work(ctx context.Context, job *river.Job[ServerRestartArgs]) error {
	return w.Deps.runServerAction(ctx, job.Args.TrackingID, job.Args.ServerID, serverActionRestart)
}

// ServerBackupWorker ports the JobType.SERVER_BACKUP processor
// (server-backup.ts).
type ServerBackupWorker struct {
	river.WorkerDefaults[ServerBackupArgs]
	Deps ServerActionDeps
}

const serverBackupControlTimeout = 120 * time.Second

func (w *ServerBackupWorker) Timeout(*river.Job[ServerBackupArgs]) time.Duration {
	return LongRunningJobTimeout
}

func (w *ServerBackupWorker) Work(ctx context.Context, job *river.Job[ServerBackupArgs]) error {
	args := job.Args
	server, err := w.Deps.Queries.GetServerByID(ctx, args.ServerID)
	if err != nil {
		return fmt.Errorf("load server for job: %w", err)
	}

	if args.TrackingID != "" {
		if err := UpdateJobProgress(ctx, w.Deps.Queries, w.Deps.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 30}); err != nil {
			w.Deps.Log.Warn("failed to update job progress", "trackingId", args.TrackingID, "error", err)
		}
	}

	compress := args.Compress
	result := w.Deps.Nodes.RequestNodeControl(ctx, server.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
		ServerId:      server.ID,
		IncludeWorlds: args.IncludeWorlds,
		IncludeLogs:   args.IncludeLogs,
		IncludeCache:  args.IncludeCache,
		Compressed:    &compress,
	}), serverBackupControlTimeout, true)

	if result == nil {
		return fmt.Errorf("node %s unavailable or timed out for snapshot:create", server.NodeID)
	}
	if !result.Success {
		if result.Error != "" {
			return errors.New(result.Error)
		}
		return errors.New("backup creation rejected by daemon")
	}
	return nil
}
