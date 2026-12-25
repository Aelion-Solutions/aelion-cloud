package startup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func TestW3StartupDisplayAndSelfCheckBranches(t *testing.T) {
	origPaths := config.C.Paths
	t.Cleanup(func() { config.C.Paths = origPaths })

	// Display helpers must not panic.
	DisplayBanner()
	DisplayCompactBanner()
	DisplaySeparator()
	DisplayConnectionInfo("node-a", "id-1", "http://127.0.0.1:8080")
	DisplayStartupComplete()

	// 1. Blocked dataDir + blocked Servers/Templates dirs -> CriticalFailure + warn checks.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.C.Paths.Servers = filepath.Join(blocker, "servers")
	config.C.Paths.Templates = filepath.Join(blocker, "templates")

	outcome, err := RunSelfChecks(filepath.Join(blocker, "data"))
	if err != nil {
		t.Fatalf("RunSelfChecks: %v", err)
	}
	if !outcome.CriticalFailure || outcome.Passed {
		t.Fatalf("expected critical failure for blocked dataDir: %+v", outcome)
	}

	// 2. Incomplete credentials (JSON without nodeId) -> CriticalFailure.
	dataDir := t.TempDir()
	config.C.Paths.Servers = filepath.Join(t.TempDir(), "servers")
	config.C.Paths.Templates = filepath.Join(t.TempDir(), "templates")
	if err := os.WriteFile(auth.CredentialsPath(dataDir), []byte(`{"nodeName":"only"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	outcome, err = RunSelfChecks(dataDir)
	if err != nil || !outcome.CriticalFailure {
		t.Fatalf("expected critical failure for incomplete creds: outcome=%+v err=%v", outcome, err)
	}

	// 3. Valid credentials with empty nodeName falls back to nodeId + passes all checks.
	if err := os.WriteFile(auth.CredentialsPath(dataDir), []byte(`{"nodeId":"node-fallback-id"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	outcome, err = RunSelfChecks(dataDir)
	if err != nil || !outcome.Passed || outcome.CriticalFailure {
		t.Fatalf("expected pass with nodeId fallback: outcome=%+v err=%v", outcome, err)
	}
}
