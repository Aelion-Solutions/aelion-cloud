package config

import (
	"path/filepath"
	"testing"
)

func TestEnvBool(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		fallback bool
		want     bool
	}{
		{"true string", "true", false, true},
		{"TRUE string", "TRUE", false, true},
		{"1 string", "1", false, true},
		{"yes string", "yes", false, true},
		{"false string", "false", true, false},
		{"FALSE string", "FALSE", true, false},
		{"0 string", "0", true, false},
		{"no string", "no", true, false},
		{"empty uses fallback true", "", true, true},
		{"empty uses fallback false", "", false, false},
		{"invalid uses fallback true", "maybe", true, true},
		{"invalid uses fallback false", "maybe", false, false},
		{"whitespace only uses fallback", " ", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := envBool(tt.input, tt.fallback)
			if got != tt.want {
				t.Errorf("envBool(%q, %v) = %v, want %v", tt.input, tt.fallback, got, tt.want)
			}
		})
	}
}

func TestEnvInt(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		fallback int
		want     int
	}{
		{"valid number", "42", 0, 42},
		{"zero", "0", 99, 0},
		{"negative", "-1", 0, -1},
		{"empty uses fallback", "", 10, 10},
		{"non-numeric uses fallback", "abc", 10, 10},
		{"float uses fallback", "3.14", 10, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := envInt(tt.input, tt.fallback)
			if got != tt.want {
				t.Errorf("envInt(%q, %d) = %d, want %d", tt.input, tt.fallback, got, tt.want)
			}
		})
	}
}

func TestLoad_DefaultPathsUnderDataRoot(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	cfg := Load()

	if cfg.Paths.Servers == "" {
		t.Error("Paths.Servers is empty")
	}
	if cfg.Paths.Templates == "" {
		t.Error("Paths.Templates is empty")
	}
	if cfg.Paths.Cache == "" {
		t.Error("Paths.Cache is empty")
	}
	if cfg.Paths.Backups == "" {
		t.Error("Paths.Backups is empty")
	}
	if cfg.Paths.Logs == "" {
		t.Error("Paths.Logs is empty")
	}
}

func TestLoad_DefaultCacheIsHidden(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	cfg := Load()

	// Cache path should start with a dot (hidden).
	base := filepath.Base(cfg.Paths.Cache)
	if len(base) == 0 || base[0] != '.' {
		t.Errorf("Cache path %q should be a hidden directory (start with dot)", cfg.Paths.Cache)
	}
}

func TestLoad_DefaultBackupSettings(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	cfg := Load()

	if cfg.Backups.MaxBackups != 5 {
		t.Errorf("MaxBackups = %d, want 5", cfg.Backups.MaxBackups)
	}
}
