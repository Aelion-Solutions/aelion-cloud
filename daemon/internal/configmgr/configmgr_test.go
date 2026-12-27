package configmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestInitialize_legacyBufbuildJSON(t *testing.T) {
	log.InitTest()
	dir := t.TempDir()
	legacy := `{
  "$typeName": "aelion.cloud.v2.NodeRemoteConfig",
  "version": 1,
  "resources": {
    "$typeName": "aelion.cloud.v2.NodeResourceLimits",
    "cpuWarningThreshold": 99
  }
}`
	path := filepath.Join(dir, "remote-config.ae")
	if err := fsperm.WriteFile(path, []byte(legacy)); err != nil {
		t.Fatal(err)
	}

	m := &Manager{}
	if err := m.Initialize(dir); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if m.currentConfig == nil || m.currentConfig.GetVersion() != 1 {
		t.Fatalf("config not loaded: %+v", m.currentConfig)
	}
	if got := m.currentConfig.GetResources().GetCpuWarningThreshold(); got != 99 {
		t.Fatalf("cpu threshold = %d, want 99", got)
	}

	rewritten, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rewritten), "$typeName") {
		t.Fatalf("expected migrated file without $typeName, got: %s", rewritten)
	}
}

func TestInitialize_missingFile(t *testing.T) {
	log.InitTest()
	m := &Manager{}
	if err := m.Initialize(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if m.currentConfig != nil {
		t.Fatal("expected nil config")
	}
}

func TestApplyConfig_roundTrip(t *testing.T) {
	log.InitTest()
	dir := t.TempDir()
	m := &Manager{}
	if err := m.Initialize(dir); err != nil {
		t.Fatal(err)
	}

	v := int32(42)
	cfg := &cloudv2.NodeRemoteConfig{
		Version: 2,
		Resources: &cloudv2.NodeResourceLimits{
			CpuWarningThreshold: &v,
		},
	}
	if _, err := m.ApplyConfig(cfg); err != nil {
		t.Fatal(err)
	}

	other := &Manager{}
	if err := other.Initialize(dir); err != nil {
		t.Fatal(err)
	}
	if other.currentConfig.GetVersion() != 2 {
		t.Fatalf("version = %d", other.currentConfig.GetVersion())
	}
}
