// Package jobs wires the River job queue (Postgres-native; replaces RabbitMQ).
// Workers and job args are registered by domain packages in later phases.
package jobs

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

// rescueStuckJobsAfter matches River's default and replaces TS's
// recoverStaleProcessingJobsByCutoff for jobs with a river_job_id.
const (
	rescueStuckJobsAfter    = 30 * time.Minute
	defaultJobTimeout       = 5 * time.Minute
	LongRunningJobTimeout   = 30 * time.Minute
	PeriodicCleanupInterval = 24 * time.Hour
)

// QueueDefault mirrors the previous routing split loosely; River queues are
// cheap so each domain gets one for fairness and observability.
const (
	QueueDefault  = "default"
	QueueServer   = "server"
	QueueNode     = "node"
	QueueSystem   = "system"
	QueueTemplate = "template"
)

// MigrateRiver applies River's own schema migrations (river_* tables).
func MigrateRiver(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

// PeriodicCleanupJobs returns the built-in River periodic schedules that
// bound growth across console_logs, audit_logs, system_logs, refresh_tokens,
// jobs, and metrics tables without requiring manual admin triggers.
func PeriodicCleanupJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(PeriodicCleanupInterval),
			func() (river.JobArgs, *river.InsertOpts) {
				return LogRetentionCleanupArgs{OlderThanDays: DefaultLogRetentionDays}, &river.InsertOpts{
					Queue:       QueueSystem,
					MaxAttempts: defaultMaxAttempts,
				}
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(PeriodicCleanupInterval),
			func() (river.JobArgs, *river.InsertOpts) {
				return SystemCleanupArgs{OlderThanDays: defaultCleanupRetentionDays}, &river.InsertOpts{
					Queue:       QueueSystem,
					MaxAttempts: defaultMaxAttempts,
				}
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
	}
}

// NewClient builds the River client with the shared worker registry, the
// tracking-row hooks (TrackingHooks) and error logging (ErrorHandler).
// RetryPolicy is left at River's default (DefaultClientRetryPolicy, capped
// exponential backoff with jitter) - a deliberate improvement over the TS
// system's requeueAfterFailure, which re-published a failed job for
// immediate redelivery with no delay at all.
func NewClient(pool *pgxpool.Pool, workers *river.Workers, hooks []rivertype.Hook, errorHandler river.ErrorHandler) (*river.Client[pgx.Tx], error) {
	cfg := &river.Config{
		Queues: map[string]river.QueueConfig{
			QueueDefault:  {MaxWorkers: 4},
			QueueServer:   {MaxWorkers: 8},
			QueueNode:     {MaxWorkers: 4},
			QueueSystem:   {MaxWorkers: 2},
			QueueTemplate: {MaxWorkers: 4},
		},
		Workers:              workers,
		PeriodicJobs:         PeriodicCleanupJobs(),
		JobTimeout:           defaultJobTimeout,
		Logger:               applog.With("jobs"),
		Hooks:                hooks,
		ErrorHandler:         errorHandler,
		RescueStuckJobsAfter: rescueStuckJobsAfter,
	}
	return river.NewClient(riverpgxv5.New(pool), cfg)
}
