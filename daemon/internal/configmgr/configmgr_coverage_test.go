package configmgr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func i32Ptr(v int32) *int32 { return &v }
func bPtr(v bool) *bool     { return &v }

func TestManagerDefaultsAndGetters(t *testing.T) {
	log.InitTest()
	m := &Manager{}

	if m.GetConfig() != nil {
		t.Fatal("expected nil config before initialize")
	}
	if m.GetLastFetchTime() != nil {
		t.Fatal("expected nil lastFetch before ApplyConfig")
	}
	if raw, err := m.ExportJSON(); err != nil || string(raw) != "null" {
		t.Fatalf("ExportJSON nil = %q, %v", string(raw), err)
	}

	// Default values when config is nil.
	if rt := m.GetResourceThresholds(); rt.CPUWarningThreshold != 80 || rt.MemoryWarningThreshold != 85 || rt.DiskWarningThreshold != 90 {
		t.Fatalf("default thresholds = %+v", rt)
	}
	if hb := m.GetHeartbeatConfig(); hb.Interval != 30000 || hb.Timeout != 90000 {
		t.Fatalf("default heartbeat = %+v", hb)
	}
	if cc := m.GetConsoleConfig(); cc.BufferSize != 1000 || cc.FlushInterval != 100 {
		t.Fatalf("default console = %+v", cc)
	}
	if bc := m.GetBackupConfig(); bc.AutoBackup || bc.Interval != 86400000 || bc.MaxBackups != 5 || !bc.Compress {
		t.Fatalf("default backup = %+v", bc)
	}
	if ff := m.GetFeatureFlags(); ff.AutoUpdate || !ff.MetricsCollection || ff.DebugMode {
		t.Fatalf("default features = %+v", ff)
	}

	// saveLocked without configPath or with nil config is a no-op.
	if err := m.saveLocked(); err != nil {
		t.Fatalf("saveLocked empty path: %v", err)
	}
	m.configPath = filepath.Join(t.TempDir(), "remote-config.ae")
	if err := m.saveLocked(); err != nil {
		t.Fatalf("saveLocked nil config: %v", err)
	}
}

func TestManagerApplyConfigOverridesAndExportJSON(t *testing.T) {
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
	if m.GetLastFetchTime() == nil || m.GetConfig().GetVersion() != 7 {
		t.Fatalf("state after apply invalid: config=%+v lastFetch=%v", m.GetConfig(), m.GetLastFetchTime())
	}

	// Re-applying identical config reports Changed=false.
	res2, err := m.ApplyConfig(cfg)
	if err != nil {
		t.Fatalf("second ApplyConfig: %v", err)
	}
	if res2.Changed {
		t.Fatal("expected Changed=false on identical apply")
	}

	if rt := m.GetResourceThresholds(); rt.CPUWarningThreshold != 70 || rt.MemoryWarningThreshold != 75 || rt.DiskWarningThreshold != 80 {
		t.Fatalf("thresholds = %+v", rt)
	}
	if hb := m.GetHeartbeatConfig(); hb.Interval != 15000 || hb.Timeout != 45000 {
		t.Fatalf("heartbeat = %+v", hb)
	}
	if cc := m.GetConsoleConfig(); cc.BufferSize != 250 || cc.FlushInterval != 50 {
		t.Fatalf("console = %+v", cc)
	}
	if bc := m.GetBackupConfig(); !bc.AutoBackup || bc.Interval != 3600000 || bc.MaxBackups != 12 || bc.Compress {
		t.Fatalf("backup = %+v", bc)
	}
	if ff := m.GetFeatureFlags(); !ff.AutoUpdate || ff.MetricsCollection || !ff.DebugMode {
		t.Fatalf("features = %+v", ff)
	}

	raw, err := m.ExportJSON()
	if err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("ExportJSON invalid JSON: %v", err)
	}
	if decoded["version"] != float64(7) {
		t.Fatalf("ExportJSON version = %v, want 7", decoded["version"])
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
