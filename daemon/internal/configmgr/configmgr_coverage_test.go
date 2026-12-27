package configmgr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func i32Ptr(v int32) *int32 { return &v }
func bPtr(v bool) *bool     { return &v }

func TestManagerSaveLockedNoops(t *testing.T) {
	log.InitTest()
	m := &Manager{}

	// saveLocked without configPath or with nil config is a no-op.
	if err := m.saveLocked(); err != nil {
		t.Fatalf("saveLocked empty path: %v", err)
	}
	m.configPath = filepath.Join(t.TempDir(), "remote-config.ae")
	if err := m.saveLocked(); err != nil {
		t.Fatalf("saveLocked nil config: %v", err)
	}
}

func TestManagerApplyConfigChangesAndIdempotency(t *testing.T) {
	log.InitTest()
	dir := t.TempDir()
	m := &Manager{}
	if err := m.Initialize(dir); err != nil {
		t.Fatal(err)
	}

	cfg := &cloudv2.NodeRemoteConfig{
		Version: 7,
		Resources: &cloudv2.NodeResourceLimits{
			CpuWarningThreshold:    i32Ptr(70),
			MemoryWarningThreshold: i32Ptr(75),
			DiskWarningThreshold:   i32Ptr(80),
		},
		Heartbeat: &cloudv2.NodeHeartbeatConfig{
			Interval: i32Ptr(15000),
			Timeout:  i32Ptr(45000),
		},
		Console: &cloudv2.NodeConsoleConfig{
			BufferSize:    i32Ptr(250),
			FlushInterval: i32Ptr(50),
		},
		Backups: &cloudv2.NodeBackupConfig{
			AutoBackup: bPtr(true),
			Interval:   i32Ptr(3600000),
			MaxBackups: i32Ptr(12),
			Compress:   bPtr(false),
		},
		Features: &cloudv2.NodeFeatureFlags{
			AutoUpdate:        bPtr(true),
			MetricsCollection: bPtr(false),
			DebugMode:         bPtr(true),
		},
	}

	res1, err := m.ApplyConfig(cfg)
	if err != nil {
		t.Fatalf("first ApplyConfig: %v", err)
	}
	if !res1.Changed {
		t.Fatal("expected Changed=true on first apply")
	}
	if m.currentConfig == nil || m.currentConfig.GetVersion() != 7 {
		t.Fatalf("state after apply invalid: config=%+v", m.currentConfig)
	}

	// Re-applying identical config reports Changed=false.
	res2, err := m.ApplyConfig(cfg)
	if err != nil {
		t.Fatalf("second ApplyConfig: %v", err)
	}
	if res2.Changed {
		t.Fatal("expected Changed=false on identical apply")
	}
}

func TestInitialize_InvalidJSONReturnsError(t *testing.T) {
	log.InitTest()
	dir := t.TempDir()
	if err := fsperm.WriteFile(filepath.Join(dir, "remote-config.ae"), []byte("{not valid")); err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	if err := m.Initialize(dir); err == nil {
		t.Fatal("expected error for invalid cached config JSON")
	}
	if _, err := os.Stat(filepath.Join(dir, "remote-config.ae")); err != nil {
		t.Fatal(err)
	}
}
