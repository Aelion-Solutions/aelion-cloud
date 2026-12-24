package events

import (
	"context"
	"testing"
	"time"
)

func TestNopEvents(t *testing.T) {
	ctx := context.Background()
	var n Nop
	n.OnHeartbeat(ctx, "n1", nil, time.Now())
	n.OnServerStatusChanged(ctx, "n1", nil)
	n.OnServerStats(ctx, "n1", nil)
	n.OnConsoleOutput(ctx, "n1", nil)
	n.OnConsoleOutputBatch(ctx, "n1", nil)
	n.OnProvisionProgress(ctx, "n1", nil)
	n.OnTemplateSyncProgress(ctx, "n1", nil)
	n.OnTemplateApplyProgress(ctx, "n1", nil)
	n.OnHardwareUpdate(ctx, "n1", nil)
	n.OnNodeConnected("n1")
	n.OnNodeDisconnected("n1")
	if err := n.OnNodeConnectSync(ctx, "n1", nil); err != nil {
		t.Fatalf("OnNodeConnectSync = %v, want nil", err)
	}
	n.OnNodeUpdated(ctx, "n1")
	n.OnNodeRegistered("n1", "host")
	n.OnNodeLocked("n1", "reason", time.Now())
}
