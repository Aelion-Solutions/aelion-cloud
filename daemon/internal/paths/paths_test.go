package paths

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestJoinUnder(t *testing.T) {
	base := t.TempDir()
	got, err := JoinUnder(base, "daemon.log")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "daemon.log")
	if got != want {
		t.Fatalf("JoinUnder() = %q, want %q", got, want)
	}

	if _, err := JoinUnder(base, "../escape"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestJoinUnderPath(t *testing.T) {
	base := t.TempDir()
	got, err := JoinUnderPath(base, "snapshots/world.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "snapshots", "world.tar.gz")
	if got != want {
		t.Fatalf("JoinUnderPath() = %q, want %q", got, want)
	}
	if _, err := JoinUnderPath(base, "../escape"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestDaemonBinary_devFallback(t *testing.T) {
	t.Setenv("AELION_DAEMON_BINARY", "")

	binDir := filepath.Join(RepoRoot(), "daemon", "bin")
	name := "aelion-daemon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidate := filepath.Join(binDir, name)

	if !fileExists(candidate) {
		t.Skip("daemon binaries not built; run yarn build:daemon")
	}

	got := DaemonBinary()
	if got != candidate {
		t.Fatalf("DaemonBinary() = %q, want %q", got, candidate)
	}
}

func TestDaemonBinary_envOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom-daemon.exe")
	if err := fsperm.WriteFile(want, []byte("stub")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_DAEMON_BINARY", want)
	if got := DaemonBinary(); got != want {
		t.Fatalf("DaemonBinary() = %q, want %q", got, want)
	}
}

func TestReadFileUnder(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "nested", "file.txt")
	if err := fsperm.MkdirAll(filepath.Dir(target)); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(target, []byte("ok")); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFileUnder(base, "nested/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ok" {
		t.Fatalf("ReadFileUnder() = %q, want ok", got)
	}
	if _, err := ReadFileUnder(base, "../escape"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestLinuxXDGLayout(t *testing.T) {
	home := filepath.FromSlash("/home/u")
	d := layoutFor("linux", "daemon", func(string) string { return "" }, home, false)
	if d.DataRoot != filepath.Join(home, ".local", "share", "aelion") {
		t.Fatalf("data root %q", d.DataRoot)
	}
	if d.Config != filepath.Join(home, ".config", "aelion", "daemon") {
		t.Fatalf("config %q", d.Config)
	}
	if d.Logs != filepath.Join(home, ".local", "state", "aelion", "daemon") {
		t.Fatalf("logs %q", d.Logs)
	}
	if strings.Contains(d.DataRoot, ".config") || strings.Contains(d.Logs, ".config") {
		t.Fatal("data/logs must not use ~/.config")
	}
}

func TestLinuxFHSLayoutForService(t *testing.T) {
	d := layoutFor("linux", "daemon", func(string) string {
		t.Fatal("FHS layout must not read XDG")
		return ""
	}, filepath.FromSlash("/home/u"), true)
	if d.DataRoot != filepath.FromSlash("/var/lib/aelion") {
		t.Fatalf("data root %q", d.DataRoot)
	}
	if d.EnvFile != filepath.Join(filepath.FromSlash("/etc/aelion"), "daemon.env") {
		t.Fatalf("env %q", d.EnvFile)
	}
	if d.Logs != filepath.Join(filepath.FromSlash("/var/log/aelion"), "daemon") {
		t.Fatalf("logs %q", d.Logs)
	}
}

func TestWindowsProgramDataLayoutForService(t *testing.T) {
	pd := filepath.Join("C:", "ProgramData")
	d := layoutFor("windows", "daemon", func(k string) string {
		if k == "ProgramData" {
			return pd
		}
		return ""
	}, filepath.Join("C:", "Users", "u"), true)
	if d.DataRoot != filepath.Join(pd, "Aelion") {
		t.Fatalf("data root %q", d.DataRoot)
	}
	if d.Logs != filepath.Join(pd, "Aelion", "daemon", "logs") {
		t.Fatalf("logs %q", d.Logs)
	}
}

func TestDataRootDirEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dir)
	if got := DataRootDir(); got != dir {
		t.Fatalf("DataRootDir() = %q, want %q", got, dir)
	}
}
