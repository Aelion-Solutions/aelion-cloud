package loops

import (
	"context"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ConsoleLogPruneInterval is how often old persisted console_logs rows are pruned.
const ConsoleLogPruneInterval = 1 * time.Hour

// DefaultRevokedRefreshTokenRetention keeps recently revoked refresh tokens briefly
// so token-family reuse detection remains active while preventing unbounded growth.
const DefaultRevokedRefreshTokenRetention = 24 * time.Hour

// ConsoleLogPruner periodically removes persisted console_logs rows older than
// the configured retention window (and expired/revoked refresh_tokens) so tables
// do not grow without bound.
type ConsoleLogPruner struct {
	console           *console.Service
	queries           *db.Queries
	revokedTokenGrace time.Duration
	leader            *ha.Manager
	interval          time.Duration
	retention         time.Duration
	log               *slog.Logger
}

// SetRefreshTokenPruner enables periodic pruning of expired and old revoked
// refresh_tokens alongside console log retention pruning.
func (p *ConsoleLogPruner) SetRefreshTokenPruner(q *db.Queries, revokedGrace time.Duration) {
	if p == nil {
		return
	}
	if revokedGrace <= 0 {
		revokedGrace = DefaultRevokedRefreshTokenRetention
	}
	p.queries = q
	p.revokedTokenGrace = revokedGrace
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
	leaseCtx, releaseLease, ok := p.leader.AcquireOrHoldContext(ctx, ha.LockConsoleLogPruner, ha.TTLConsoleLogPruner)
	if !ok {
		return
	}
	defer releaseLease()
	ctx = leaseCtx
	pruned, err := p.console.PruneOldMessages(ctx, p.retention)
	if err != nil {
		p.log.Warn("Console log pruning failed", "error", err)
	} else if pruned > 0 {
		p.log.Info("Pruned old console log entries", "deleted", pruned)
	}
	if p.queries != nil {
		now := time.Now().UTC()
		grace := p.revokedTokenGrace
		if grace <= 0 {
			grace = DefaultRevokedRefreshTokenRetention
		}
		deletedTokens, err := p.queries.DeleteExpiredOrRevokedRefreshTokensBefore(ctx, db.DeleteExpiredOrRevokedRefreshTokensBeforeParams{
			ExpiredBefore: now,
			RevokedBefore: now.Add(-grace),
		})
		if err != nil {
			p.log.Warn("Refresh token pruning failed", "error", err)
		} else if deletedTokens > 0 {
			p.log.Info("Pruned expired or revoked refresh tokens", "deleted", deletedTokens)
		}
	}
}
