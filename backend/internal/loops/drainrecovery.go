package loops

import (
	"context"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

// DrainRecoveryInterval is how often interrupted drains are looked for.
const DrainRecoveryInterval = 10 * time.Second

// DrainRecovery continues node drains and graceful stops that lost their panel.
type DrainRecovery struct {
	nodes     *nodes.Service
	lifecycle *servers.LifecycleService
	log       *slog.Logger
}

func NewDrainRecovery(nodesSvc *nodes.Service, lifecycle *servers.LifecycleService) *DrainRecovery {
	return &DrainRecovery{nodes: nodesSvc, lifecycle: lifecycle, log: applog.With("node")}
}

func (r *DrainRecovery) StartLoop(ctx context.Context) {
	Start(ctx, DrainRecoveryInterval, r.tick)
}

func (r *DrainRecovery) tick(ctx context.Context) {
	defer recoverPanic(r.log, "drain-recovery")
	r.nodes.ResumeDrains(ctx)
	r.lifecycle.ResumeGracefulActions(ctx)
}
