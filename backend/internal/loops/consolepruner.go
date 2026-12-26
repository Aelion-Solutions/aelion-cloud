package loops

import (
	"context"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
)

// ConsoleLogPruneInterval is how often old persisted console_logs rows are pruned.
const ConsoleLogPruneInterval = 1 * time.Hour

// ConsoleLogPruner periodically removes persisted console_logs rows older than
// the configured retention window so the table does not grow without bound.
type ConsoleLogPruner struct {
	console   *console.Service
	leader    *ha.Manager
	interval  time.Duration
	retention time.Duration
	log       *slog.Logger
}

// SetLeader attaches an optional HA distributed leader manager.
func (p *ConsoleLogPruner) SetLeader(leader *ha.Manager) {
	if p != nil {
		p.leader = leader
	}
}

// NewConsoleLogPruner constructs a periodic console_logs retention pruner.
func NewConsoleLogPruner(consoleSvc *console.Service, interval, retention time.Duration) *ConsoleLogPruner {
	if interval <= 0 {
		interval = ConsoleLogPruneInterval
	}
	if retention <= 0 {
		retention = console.DefaultRetention
	}
	return &ConsoleLogPruner{
		console:   consoleSvc,
		interval:  interval,
		retention: retention,
		log:       applog.With("database"),
	}
}

// StartLoop launches the background pruning loop.
func (p *ConsoleLogPruner) StartLoop(ctx context.Context) {
	if p == nil || p.console == nil {
		return
	}
	Start(ctx, p.interval, p.tick)
	p.log.Info("Starting console log pruning loop",
		"intervalMs", p.interval.Milliseconds(),
		"retentionHours", int(p.retention.Hours()),
	)
}

func (p *ConsoleLogPruner) tick(ctx context.Context) {
	defer recoverPanic(p.log, "console-log-pruner")
	if !p.leader.AcquireOrHold(ctx, ha.LockConsoleLogPruner, ha.TTLConsoleLogPruner) {
		return
	}
	pruned, err := p.console.PruneOldMessages(ctx, p.retention)
	if err != nil {
		p.log.Warn("Console log pruning failed", "error", err)
		return
	}
	if pruned > 0 {
		p.log.Info("Pruned old console log entries", "deleted", pruned)
	}
}
