package loops

import (
	"context"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func TestPluginUpdateCheckerDefaultsAndNilSafety(t *testing.T) {
	applog.InitTest()
	checker := NewPluginUpdateChecker(nil, 0)
	if checker.interval != DefaultPluginUpdateCheckInterval {
		t.Fatalf("interval = %v, want %v", checker.interval, DefaultPluginUpdateCheckInterval)
	}
	custom := NewPluginUpdateChecker(nil, 30*time.Minute)
	if custom.interval != 30*time.Minute {
		t.Fatalf("custom interval = %v, want 30m", custom.interval)
	}
	// Nil service must safely no-op.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	checker.StartLoop(ctx)
	checker.Tick(ctx)
}
