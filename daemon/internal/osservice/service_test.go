package osservice

import (
	"runtime"
	"strings"
	"testing"
)

func TestDaemonConfigServiceArguments(t *testing.T) {
	cfg := DaemonConfig()
	if len(cfg.Arguments) != 1 || cfg.Arguments[0] != "service" {
		t.Fatalf("Arguments = %v, want [service]", cfg.Arguments)
	}
	if cfg.EnvVars["AELION_SYSTEM"] != "1" {
		t.Fatal("service must set AELION_SYSTEM=1")
	}
	if runtime.GOOS == "linux" && cfg.WorkingDirectory != "/var/lib/aelion/daemon" {
		t.Fatalf("WorkingDirectory = %q", cfg.WorkingDirectory)
	}
	if runtime.GOOS == "windows" && !strings.Contains(cfg.WorkingDirectory, `Aelion\daemon`) {
		t.Fatalf("WorkingDirectory = %q", cfg.WorkingDirectory)
	}
}
