package loops

import (
	"context"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
)

// DefaultPluginUpdateCheckInterval is the default 6-hour cadence for checking
// built-in and custom plugin sources for newer remote releases (F7).
const DefaultPluginUpdateCheckInterval = 6 * time.Hour

// PluginUpdateChecker periodically polls configured plugin sources and caches
// latestRemoteVersion + lastCheckedAt metadata (with optional auto-prefetch).
type PluginUpdateChecker struct {
	svc      *plugins.Service
	leader   *ha.Manager
	interval time.Duration
	log      *slog.Logger
}

// SetLeader attaches an optional HA distributed leader manager.
func (p *PluginUpdateChecker) SetLeader(leader *ha.Manager) {
	if p != nil {
		p.leader = leader
	}
}

// NewPluginUpdateChecker constructs a background plugin update checker loop.
func NewPluginUpdateChecker(svc *plugins.Service, interval time.Duration) *PluginUpdateChecker {
	if interval <= 0 {
		interval = DefaultPluginUpdateCheckInterval
	}
	return &PluginUpdateChecker{
		svc:      svc,
		interval: interval,
		log:      applog.With("plugins"),
	}
}

// StartLoop launches the background ticker until ctx is cancelled.
func (p *PluginUpdateChecker) StartLoop(ctx context.Context) {
	if p == nil || p.svc == nil {
		return
	}
	Start(ctx, p.interval, p.Tick)
}

// Tick executes a single plugin update check pass.
func (p *PluginUpdateChecker) Tick(ctx context.Context) {
	if p == nil || p.svc == nil || ctx.Err() != nil {
		return
	}
	defer recoverPanic(p.log, "plugin-update-checker")
	leaseCtx, releaseLease, ok := p.leader.AcquireOrHoldContext(ctx, ha.LockPluginUpdateChecker, ha.TTLPluginUpdateChecker)
	if !ok {
		return
	}
	defer releaseLease()
	tickCtx, cancel := context.WithTimeout(leaseCtx, 2*time.Minute)
	defer cancel()
	summary := p.svc.CheckForUpdates(tickCtx, false)
	if summary.UpdatesAvailable > 0 {
		p.log.Info("Plugin updates available",
			"updatesAvailable", summary.UpdatesAvailable,
			"checkedAt", summary.CheckedAt)
	}
}
