package loops

import (
	"context"
	"testing"
	"time"
)

func TestLoopsWaitDrainsAndRespectsTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	entered := make(chan struct{})
	release := make(chan struct{})

	Start(ctx, time.Hour, func(c context.Context) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
	})

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		cancel()
		t.Fatal("loop function did not start")
	}

	// While a loop tick is blocked, Wait returns DeadlineExceeded when its ctx expires.
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer shortCancel()
	if err := Wait(shortCtx); err != context.DeadlineExceeded {
		close(release)
		cancel()
		t.Fatalf("Wait(shortCtx) = %v, want context.DeadlineExceeded", err)
	}

	// Cancel and release tick; Wait returns nil once goroutines exit.
	cancel()
	close(release)

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	if err := Wait(waitCtx); err != nil {
		t.Fatalf("Wait after cancel failed: %v", err)
	}
}
