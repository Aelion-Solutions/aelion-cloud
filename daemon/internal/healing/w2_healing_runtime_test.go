package healing

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestW2HealingDetectsAndCleansRuntimeRecords(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	// 1. Daemon-private runtime directory: dead PID + corrupt JSON + live PID.
	rtDir := filepath.Join(dir, "runtime")
	if err := fsperm.MkdirPrivate(rtDir); err != nil {
		t.Fatal(err)
	}
	deadPrivate := filepath.Join(rtDir, "srv-dead-priv.ae")
	corruptPrivate := filepath.Join(rtDir, "srv-corrupt-priv.ae")
	livePrivate := filepath.Join(rtDir, "srv-live-priv.ae")
	if err := fsperm.WriteFilePrivate(deadPrivate, []byte(`{"serverId":"srv-dead-priv","pid":99999999}`)); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFilePrivate(corruptPrivate, []byte(`{not-json`)); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFilePrivate(livePrivate, []byte(fmt.Sprintf(`{"serverId":"srv-live-priv","pid":%d}`, os.Getpid()))); err != nil {
		t.Fatal(err)
	}

	// 2. Legacy per-server .aelion-runtime.ae: dead PID + live PID.
	deadSrvDir := filepath.Join(config.C.Paths.Servers, "srv-dead-legacy")
	liveSrvDir := filepath.Join(config.C.Paths.Servers, "srv-live-legacy")
	if err := fsperm.MkdirAll(deadSrvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(liveSrvDir); err != nil {
		t.Fatal(err)
	}
	deadLegacy := filepath.Join(deadSrvDir, legacyRuntimeFileName)
	liveLegacy := filepath.Join(liveSrvDir, legacyRuntimeFileName)
	if err := fsperm.WriteFile(deadLegacy, []byte(`{"serverId":"srv-dead-legacy","pid":99999998}`)); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(liveLegacy, []byte(fmt.Sprintf(`{"serverId":"srv-live-legacy","pid":%d}`, os.Getpid()))); err != nil {
		t.Fatal(err)
	}

	issues := mgr.checkStateFiles()
	if len(issues) != 3 {
		t.Fatalf("expected 3 orphaned runtime issues (dead priv, corrupt priv, dead legacy), got %d: %+v", len(issues), issues)
	}

	if !mgr.healOrphanedProcesses() {
		t.Fatal("expected healOrphanedProcesses to clean dead/corrupt runtime files")
	}

	for _, removed := range []string{deadPrivate, corruptPrivate, deadLegacy} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Fatalf("expected orphaned runtime file %s removed, err=%v", removed, err)
		}
	}
	for _, kept := range []string{livePrivate, liveLegacy} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("expected live runtime file %s preserved, err=%v", kept, err)
		}
	}

	// Non-positive PIDs are never considered alive.
	if processAlive(0) || processAlive(-1) {
		t.Fatal("processAlive must return false for pid <= 0")
	}
}
