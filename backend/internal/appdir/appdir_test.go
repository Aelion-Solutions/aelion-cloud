package appdir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigDirHonorsAELION_DATA_DIR(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dir)
	if got := ConfigDir(); got != dir {
		t.Fatalf("ConfigDir() = %q, want %q", got, dir)
	}
	if got := DataDir(); got != filepath.Join(dir, "data") {
		t.Fatalf("DataDir() = %q", got)
	}
	if got := LogFile(); got != filepath.Join(dir, "logs", "aelion.log") {
		t.Fatalf("LogFile() = %q", got)
	}
}

func TestLinuxXDGLayoutRespectsEnv(t *testing.T) {
	getenv := func(k string) string {
		switch k {
		case "XDG_CONFIG_HOME":
			return filepath.FromSlash("/xdg/config")
		case "XDG_DATA_HOME":
			return filepath.FromSlash("/xdg/data")
		case "XDG_STATE_HOME":
			return filepath.FromSlash("/xdg/state")
		case "XDG_CACHE_HOME":
			return filepath.FromSlash("/xdg/cache")
		default:
			return ""
		}
	}
	d := layoutFor("linux", "panel", getenv, filepath.FromSlash("/home/u"), false)
	if d.Config != filepath.Join(filepath.FromSlash("/xdg/config"), "aelion", "panel") {
		t.Fatalf("config %q", d.Config)
	}
	if d.Data != filepath.Join(filepath.FromSlash("/xdg/data"), "aelion", "panel") {
		t.Fatalf("data %q - must not live under .config", d.Data)
	}
	if d.Logs != filepath.Join(filepath.FromSlash("/xdg/state"), "aelion", "panel") {
		t.Fatalf("logs %q - must not live under .config", d.Logs)
	}
	if strings.Contains(d.Data, ".config") || strings.Contains(d.Logs, ".config") {
		t.Fatal("data/logs must not use XDG_CONFIG_HOME")
	}
}

func TestLinuxXDGDefaults(t *testing.T) {
	home := filepath.FromSlash("/home/u")
	d := layoutFor("linux", "panel", func(string) string { return "" }, home, false)
	if d.Config != filepath.Join(home, ".config", "aelion", "panel") {
		t.Fatalf("config %q", d.Config)
	}
	if d.Data != filepath.Join(home, ".local", "share", "aelion", "panel") {
		t.Fatalf("data %q", d.Data)
	}
	if d.Logs != filepath.Join(home, ".local", "state", "aelion", "panel") {
		t.Fatalf("logs %q", d.Logs)
	}
}

func TestWindowsLayoutUsesLocalNotRoaming(t *testing.T) {
	local := filepath.Join("C:", "Users", "u", "AppData", "Local")
	getenv := func(k string) string {
		if k == "LOCALAPPDATA" {
			return local
		}
		if k == "APPDATA" {
			t.Fatal("must not read Roaming APPDATA for panel data")
		}
		return ""
	}
	d := layoutFor("windows", "panel", getenv, filepath.Join("C:", "Users", "u"), false)
	base := filepath.Join(local, "Aelion", "panel")
	if d.Config != base || d.Data != filepath.Join(base, "data") || d.Logs != filepath.Join(base, "logs") {
		t.Fatalf("%+v", d)
	}
	if d.EnvFile != filepath.Join(base, ".env") {
		t.Fatalf("env %q", d.EnvFile)
	}
}

func TestLinuxFHSLayoutForService(t *testing.T) {
	d := layoutFor("linux", "panel", func(string) string {
		t.Fatal("FHS layout must not read XDG")
		return ""
	}, filepath.FromSlash("/home/u"), true)
	if d.Config != filepath.FromSlash("/etc/aelion") {
		t.Fatalf("config %q", d.Config)
	}
	if d.EnvFile != filepath.Join(filepath.FromSlash("/etc/aelion"), "panel.env") {
		t.Fatalf("env %q", d.EnvFile)
	}
	if d.Data != filepath.Join(filepath.FromSlash("/var/lib/aelion"), "panel") {
		t.Fatalf("data %q", d.Data)
	}
	if d.Logs != filepath.Join(filepath.FromSlash("/var/log/aelion"), "panel") {
		t.Fatalf("logs %q", d.Logs)
	}
	if d.Cache != filepath.Join(filepath.FromSlash("/var/cache/aelion"), "panel") {
		t.Fatalf("cache %q", d.Cache)
	}
	if d.DataRoot != filepath.FromSlash("/var/lib/aelion") {
		t.Fatalf("data root %q", d.DataRoot)
	}
}

func TestWindowsProgramDataLayoutForService(t *testing.T) {
	pd := filepath.Join("C:", "ProgramData")
	getenv := func(k string) string {
		if k == "ProgramData" {
			return pd
		}
		if k == "LOCALAPPDATA" {
			t.Fatal("service layout must not use LOCALAPPDATA")
		}
		return ""
	}
	d := layoutFor("windows", "panel", getenv, filepath.Join("C:", "Users", "u"), true)
	base := filepath.Join(pd, "Aelion", "panel")
	if d.Config != base || d.Data != filepath.Join(base, "data") || d.Logs != filepath.Join(base, "logs") {
		t.Fatalf("%+v", d)
	}
	if d.EnvFile != filepath.Join(base, "panel.env") {
		t.Fatalf("env %q", d.EnvFile)
	}
	if d.DataRoot != filepath.Join(pd, "Aelion") {
		t.Fatalf("data root %q", d.DataRoot)
	}
}

func TestEnsureCreatesDirs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dir)
	if err := Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{DataDir(), LogsDir()} {
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			t.Fatalf("missing dir %s: %v", p, err)
		}
	}
}

func TestEnsureSeedsEnvForBinaryLayout(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dir)
	if err := ensure(false); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(EnvFile())
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("expected starter .env")
	}
	if err := os.WriteFile(EnvFile(), []byte("PORT=9999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensure(false); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(EnvFile())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "PORT=9999\n" {
		t.Fatalf("overwrote .env: %q", got)
	}
}

func TestEnsureSkipsSeedUnderGoTool(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dir)
	if err := ensure(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(EnvFile()); err == nil {
		t.Fatal("go run/test should not seed .env")
	}
}

func TestDetectRepoRoot(t *testing.T) {
	root, ok := DetectRepoRoot()
	if !ok {
		t.Fatal("expected to find the cloud repo from go test")
	}
	if _, err := os.Stat(filepath.Join(root, "backend", "go.mod")); err != nil {
		t.Fatalf("repo root %q: %v", root, err)
	}
}
