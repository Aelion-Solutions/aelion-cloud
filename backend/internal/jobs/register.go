package jobs

import (
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// WorkerDeps bundles every dependency needed by workers so wiring is a
// single RegisterWorkers call. TemplateDomain, PluginDomain, EmailSender,
// and OffsiteUploader should be provided by app wiring; missing domains
// fail at job runtime, and a missing offsite uploader fails closed.
type WorkerDeps struct {
	Queries         *db.Queries
	Nodes           *nodes.Manager
	OffsiteUploader servers.OffsiteUploader
	TemplateDomain  TemplateDomain
	PluginDomain    PluginDomain
	EmailSender     EmailSender
	Publisher       events.Publisher
	Log             *slog.Logger
}

// RegisterWorkers builds the *river.Workers bundle used by NewClient.
func RegisterWorkers(deps WorkerDeps) *river.Workers {
	if deps.OffsiteUploader == nil {
		deps.OffsiteUploader = servers.FailClosedOffsiteUploader{}
	}
	if deps.Log == nil {
		deps.Log = slog.Default()
	}
	if deps.Publisher == nil {
		deps.Publisher = events.NopPublisher{}
	}

	actionDeps := ServerActionDeps{Queries: deps.Queries, Nodes: deps.Nodes, Pub: deps.Publisher, Log: deps.Log}

	workers := river.NewWorkers()
	river.AddWorker(workers, &ServerStartWorker{Deps: actionDeps})
	river.AddWorker(workers, &ServerStopWorker{Deps: actionDeps})
	river.AddWorker(workers, &ServerRestartWorker{Deps: actionDeps})
	river.AddWorker(workers, &ServerBackupWorker{Deps: actionDeps})
	river.AddWorker(workers, &SystemCleanupWorker{Queries: deps.Queries, Pub: deps.Publisher, Log: deps.Log})
	river.AddWorker(workers, &LogRetentionCleanupWorker{Queries: deps.Queries, Log: deps.Log})
	river.AddWorker(workers, &OffsiteBackupUploadWorker{Queries: deps.Queries, Uploader: deps.OffsiteUploader, Log: deps.Log})
	river.AddWorker(workers, &TemplateSyncWorker{Domain: deps.TemplateDomain})
	river.AddWorker(workers, &TemplateDeployWorker{Domain: deps.TemplateDomain})
	river.AddWorker(workers, &GroupTemplateRolloutWorker{Domain: deps.TemplateDomain})
	river.AddWorker(workers, &PluginPrefetchWorker{Domain: deps.PluginDomain})
	river.AddWorker(workers, &EmailRetryWorker{Sender: deps.EmailSender})
	return workers
}
