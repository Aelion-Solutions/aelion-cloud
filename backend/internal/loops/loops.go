// Package loops hosts the context-cancellable goroutine tickers that port
// TS's setInterval-based background jobs (backend/services/backups/
// scheduler.ts, reconciliation.ts, jobs/tracking-recovery.ts). Loops already
// ported alongside their owning domain - provisioning-recovery
// (internal/services/servers/recovery.go) and the node security enforcer
// (internal/services/nodes/enforcer.go) - are not duplicated here; see
// main.go for the full startup wiring.
package loops

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

var activeWG sync.WaitGroup

// Start runs fn immediately and then again every interval inside a single
// goroutine until ctx is cancelled so initial and periodic ticks never overlap.
func Start(ctx context.Context, interval time.Duration, fn func(context.Context)) {
	activeWG.Add(1)
	go func() {
		defer activeWG.Done()
		if ctx.Err() != nil {
			return
		}
		fn(ctx)
		if ctx.Err() != nil {
			return
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				fn(ctx)
			}
		}
	}()
}

// Wait blocks until all goroutines started via Start have exited or ctx expires.
func Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		activeWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// recoverPanic ports the try/catch-all-and-log pattern every TS loop body
// uses (`.catch((error) => logger.error(...))`) so one bad tick can't kill
// the goroutine.
func recoverPanic(log *slog.Logger, name string) {
	if r := recover(); r != nil {
		log.Error("loop tick panicked", "loop", name, "panic", r)
	}
}
