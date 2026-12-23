package osservice

import (
	"runtime"
	"strings"
	"testing"
)

func TestPanelConfigServiceArguments(t *testing.T) {
	cfg := PanelConfig("aelion-panel")
	if len(cfg.Arguments) != 1 || cfg.Arguments[0] != "service" {
		t.Fatalf("Arguments = %v, want [service]", cfg.Arguments)
	}
	if cfg.Name != "aelion-panel" {
		t.Fatalf("Name = %q", cfg.Name)
	}
	if cfg.EnvVars["AELION_SYSTEM"] != "1" {
		t.Fatal("service must set AELION_SYSTEM=1")
	}
	if runtime.GOOS == "linux" && cfg.WorkingDirectory != "/var/lib/aelion/panel" {
		t.Fatalf("WorkingDirectory = %q", cfg.WorkingDirectory)
	}
	if runtime.GOOS == "windows" && !strings.Contains(cfg.WorkingDirectory, `Aelion\panel`) {
		t.Fatalf("WorkingDirectory = %q", cfg.WorkingDirectory)
	}
}
