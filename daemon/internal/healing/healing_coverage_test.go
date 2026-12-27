package healing

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestSetDataDirAndCorruptedCredentials(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager("")
	mgr.SetDataDir(dir)

	// Corrupt credentials file (missing "nodeId") triggers critical IssueState.
	if err := fsperm.WriteFile(auth.CredentialsPath(dir), []byte(`{"bad":"data"}`)); err != nil {
		t.Fatal(err)
	}
	// Non-directory entry under servers/ is ignored.
	if err := fsperm.WriteFile(filepath.Join(config.C.Paths.Servers, "readme.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}
	// Server with live current PID should not be reported as orphaned.
	liveDir := filepath.Join(config.C.Paths.Servers, "live-srv")
	if err := fsperm.MkdirAll(liveDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(liveDir, "server.pid"), []byte(strconv.Itoa(os.Getpid()))); err != nil {
		t.Fatal(err)
	}

	st, err := mgr.PerformHealthCheck()
	if err != nil {
		t.Fatalf("PerformHealthCheck: %v", err)
	}
	if st.Healthy {
		t.Fatal("expected unhealthy due to corrupted credentials")
	}
	foundState := false
	for _, iss := range st.Issues {
		if iss.Type == IssueState && iss.Severity == SeverityCritical {
			foundState = true
		}
		if iss.Type == IssueProcess {
			t.Fatalf("did not expect live PID to be flagged: %+v", iss)
		}
	}
	if !foundState {
		t.Fatalf("expected critical IssueState, got %+v", st.Issues)
	}
}

func TestPerformHealthCheck_TriggersAutoHealing(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	srvDir := filepath.Join(config.C.Paths.Servers, "dead-srv")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	pidPath := filepath.Join(srvDir, "server.pid")
	if err := fsperm.WriteFile(pidPath, []byte("99999999")); err != nil {
		t.Fatal(err)
	}

	if _, err := mgr.PerformHealthCheck(); err != nil {
		t.Fatalf("PerformHealthCheck: %v", err)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatal("expected orphaned PID file removed by auto-healing")
	}
	mgr.mu.Lock()
	histLen := len(mgr.history)
	firstOK := histLen > 0 && mgr.history[0].Success
	mgr.mu.Unlock()
	if histLen != 1 || !firstOK {
		t.Fatalf("expected 1 successful history action, got len=%d ok=%v", histLen, firstOK)
	}
}

func TestAttemptHealingAllBranches(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	// Prepare an old log file so healDisk succeeds.
	oldLog := filepath.Join(config.C.Paths.Logs, "old.log")
	if err := fsperm.WriteFile(oldLog, []byte("old")); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-10 * 24 * time.Hour)
	if err := os.Chtimes(oldLog, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	// Re-entrancy guard when m.healing is already true.
	mgr.healing = true
	mgr.attemptHealing()
	mgr.healing = false

	// Seed issues covering Memory, Disk, Process (nothing to clean -> false), Connection (default), and non-auto-fixable.
	mgr.status = Status{
		Issues: []Issue{
			{Type: IssueMemory, Severity: SeverityCritical, AutoFixable: true},
			{Type: IssueDisk, Severity: SeverityCritical, AutoFixable: true},
			{Type: IssueProcess, Severity: SeverityWarning, AutoFixable: true},
			{Type: IssueConnection, Severity: SeverityWarning, AutoFixable: true},
			{Type: IssueState, Severity: SeverityCritical, AutoFixable: false},
		},
	}
	mgr.attemptHealing()
	mgr.mu.Lock()
	histLen := len(mgr.history)
	mgr.mu.Unlock()
	if histLen != 4 {
		t.Fatalf("expected 4 recorded actions, got %d", histLen)
	}

	// Direct healDisk and healOrphanedProcesses return false when nothing remains.
	if mgr.healDisk() {
		t.Fatal("expected healDisk false when no old logs remain")
	}
	if mgr.healOrphanedProcesses() {
		t.Fatal("expected healOrphanedProcesses false when no dead PIDs exist")
	}

	// checkDisk against missing directory returns warning issue.
	mgrMissing := newTestManager(filepath.Join(t.TempDir(), "does-not-exist", "nested"))
	if iss := mgrMissing.checkDisk(); iss == nil || iss.Type != IssueDisk {
		t.Fatalf("expected disk issue on nonexistent dir, got %+v", iss)
	}
}
