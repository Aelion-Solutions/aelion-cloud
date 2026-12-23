package config

import (
	"runtime"
	"testing"
)

func TestApplyDetectedResourceDefaultsUsesHostCPU(t *testing.T) {
	cfg := AppConfig{
		Resources: ResourcesConfig{
			CPUCores: 4,
		},
	}
	applyDetectedResourceDefaults(&cfg)

	want := runtime.NumCPU()
	if want < 1 {
		want = 4
	}
	if cfg.Resources.CPUCores != want {
		t.Fatalf("CPUCores = %d, want %d", cfg.Resources.CPUCores, want)
	}
}

func TestLoadIgnoresLegacyNodeCPUEnv(t *testing.T) {
	t.Setenv("NODE_CPU", "4")

	cfg := Load()

	want := runtime.NumCPU()
	if want < 1 {
		want = 4
	}
	if cfg.Resources.CPUCores != want {
		t.Fatalf("CPUCores = %d, want detected host %d (NODE_CPU must be ignored)", cfg.Resources.CPUCores, want)
	}
}
