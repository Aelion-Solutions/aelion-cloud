//go:build integration

package integration_test

import (
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/lock"
)

// Port of e2e-daemon-failure-scenarios: singleton lock contention and stale recovery.
func TestSingletonLockScenarios(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "daemon")
	if err := fsperm.MkdirAll(dataDir); err != nil {
		t.Fatal(err)
	}

	h, err := lock.Acquire(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Acquire(dataDir); err == nil {
		t.Fatal("expected lock contention")
	}
	if err := h.Release(); err != nil {
		t.Fatal(err)
	}
	h2, err := lock.Acquire(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	_ = h2.Release()
}
