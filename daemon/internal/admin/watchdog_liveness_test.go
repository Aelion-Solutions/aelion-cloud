package admin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestServerCheckLiveness(t *testing.T) {
	t.Run("nil server returns error", func(t *testing.T) {
		var s *Server
		if err := s.CheckLiveness(context.Background()); err == nil {
			t.Fatal("expected error for nil admin server")
		}
	})

	t.Run("unstarted server is not listening", func(t *testing.T) {
		sock := testUnixSocketPath(t, "liveness-unstarted")
		srv, err := NewServer("unix:"+sock, RuntimeStatus{})
		if err != nil {
			t.Fatal(err)
		}
		if err := srv.CheckLiveness(context.Background()); err == nil || !strings.Contains(err.Error(), "not listening") {
			t.Fatalf("CheckLiveness(unstarted) = %v, want not listening", err)
		}
	})

	t.Run("listening server stays healthy regardless of panel RPC outage and fails on lock deadlock or stop", func(t *testing.T) {
		sock := testUnixSocketPath(t, "liveness-live")
		srv, err := NewServer("unix:"+sock, RuntimeStatus{
			NodeID:    "node-1",
			RpcStatus: RpcStatusDisconnected,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := srv.Start(); err != nil {
			t.Fatal(err)
		}

		// Panel outages / auth failures must NOT fail internal daemon liveness.
		for _, status := range []RpcStatus{RpcStatusDisconnected, RpcStatusReconnecting, RpcStatusAuthFailed, RpcStatusConnected} {
			srv.SetRpcStatus(status)
			if err := srv.CheckLiveness(context.Background()); err != nil {
				srv.Stop()
				t.Fatalf("CheckLiveness(rpc=%s) = %v, want nil", status, err)
			}
		}

		// Deadlocked internal mutex fails bounded by ctx.
		srv.mu.Lock()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		lockErr := srv.CheckLiveness(ctx)
		cancel()
		srv.mu.Unlock()
		if !errors.Is(lockErr, context.DeadlineExceeded) {
			srv.Stop()
			t.Fatalf("CheckLiveness(mu locked) = %v, want DeadlineExceeded", lockErr)
		}

		// Stopping admin server fails liveness cleanly.
		srv.Stop()
		if err := srv.CheckLiveness(context.Background()); err == nil || !strings.Contains(err.Error(), "not listening") {
			t.Fatalf("CheckLiveness(stopped) = %v, want not listening", err)
		}
	})
}
