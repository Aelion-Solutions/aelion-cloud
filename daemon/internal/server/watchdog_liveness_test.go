package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestManagerCheckLiveness(t *testing.T) {
	t.Run("nil manager returns error", func(t *testing.T) {
		var m *Manager
		if err := m.CheckLiveness(context.Background()); err == nil {
			t.Fatal("expected error for nil manager")
		}
	})

	t.Run("healthy manager succeeds", func(t *testing.T) {
		m := &Manager{servers: make(map[string]*runningServer)}
		if err := m.CheckLiveness(context.Background()); err != nil {
			t.Fatalf("CheckLiveness healthy = %v", err)
		}
	})

	t.Run("deadlocked state lock times out", func(t *testing.T) {
		m := &Manager{servers: make(map[string]*runningServer)}
		m.mu.Lock()
		defer m.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		err := m.CheckLiveness(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "state lock") {
			t.Fatalf("CheckLiveness(mu locked) = %v, want state lock DeadlineExceeded", err)
		}
	})

	t.Run("deadlocked callback lock times out", func(t *testing.T) {
		m := &Manager{servers: make(map[string]*runningServer)}
		m.cbMu.Lock()
		defer m.cbMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		err := m.CheckLiveness(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "callback lock") {
			t.Fatalf("CheckLiveness(cbMu locked) = %v, want callback lock DeadlineExceeded", err)
		}
	})
}
