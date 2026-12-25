package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectoryHelpersWithDataDirEnv(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AELION_DATA_DIR", root)

	if got := DataRootDir(); got != root {
		t.Fatalf("DataRootDir() = %q, want %q", got, root)
	}
	if got := ConfigDir(); got != root {
		t.Fatalf("ConfigDir() = %q, want %q", got, root)
	}
	if got := CacheDir(); got != filepath.Join(root, ".cache") {
		t.Fatalf("CacheDir() = %q", got)
	}
	if got := LogsDir(); got != filepath.Join(root, "logs") {
		t.Fatalf("LogsDir() = %q", got)
	}
	if got := EnvFile(); got != filepath.Join(root, ".env") {
		t.Fatalf("EnvFile() = %q", got)
	}
	if got := DataDir(); got != filepath.Join(root, "daemon") {
		t.Fatalf("DataDir() = %q", got)
	}
	if got := AdminSocketPath(); got != filepath.Join(root, "daemon", "admin.sock") {
		t.Fatalf("AdminSocketPath() = %q", got)
	}
	if got := AdminTokenPath(); got != filepath.Join(root, "daemon", "admin.token") {
		t.Fatalf("AdminTokenPath() = %q", got)
	}
	if got := ServersDir(); got != filepath.Join(root, "servers") {
		t.Fatalf("ServersDir() = %q", got)
	}
	if got := TemplatesDir(); got != filepath.Join(root, "templates") {
		t.Fatalf("TemplatesDir() = %q", got)
	}
	if got := BackupsDir(); got != filepath.Join(root, "backups") {
		t.Fatalf("BackupsDir() = %q", got)
	}

	if err := EnsureLayout(); err != nil {
		t.Fatalf("EnsureLayout(): %v", err)
	}
	for _, dir := range []string{ConfigDir(), DataDir(), LogsDir(), CacheDir(), ServersDir()} {
		st, err := os.Stat(dir)
		if err != nil || !st.IsDir() {
			t.Fatalf("expected directory %q to exist: err=%v", dir, err)
		}
	}

	bind := DefaultAdminBind()
	if runtime.GOOS == "windows" {
		if bind != "tcp:127.0.0.1:9100" {
			t.Fatalf("DefaultAdminBind() = %q", bind)
		}
	} else {
		if !strings.HasPrefix(bind, "unix:") {
			t.Fatalf("DefaultAdminBind() = %q", bind)
		}
	}
}

func TestDataRootDirWithoutEnv(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", "")
	got := DataRootDir()
	if got == "" {
		t.Fatal("DataRootDir() returned empty")
	}
	_ = LaunchedFromGoTool()
	_ = currentLayout()
}

func TestSystemMode(t *testing.T) {
	t.Setenv("AELION_SYSTEM", "true")
	t.Setenv("INVOCATION_ID", "")
	t.Setenv("NOTIFY_SOCKET", "")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with AELION_SYSTEM=true")
	}

	t.Setenv("AELION_SYSTEM", "1")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with AELION_SYSTEM=1")
	}

	t.Setenv("AELION_SYSTEM", "yes")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with AELION_SYSTEM=yes")
	}

	t.Setenv("AELION_SYSTEM", "")
	t.Setenv("INVOCATION_ID", "unit-123")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with INVOCATION_ID")
	}

	t.Setenv("INVOCATION_ID", "")
	t.Setenv("NOTIFY_SOCKET", "/run/systemd/notify")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with NOTIFY_SOCKET")
	}

	t.Setenv("NOTIFY_SOCKET", "")
	// On non-root user this returns false; on root Linux it returns true. Just verify no panic.
	_ = SystemMode()
}

func TestLayoutVariants(t *testing.T) {
	// XDG overrides on Linux user mode.
	env := map[string]string{
		"XDG_CONFIG_HOME": "/custom/cfg",
		"XDG_DATA_HOME":   "/custom/data",
		"XDG_STATE_HOME":  "/custom/state",
		"XDG_CACHE_HOME":  "/custom/cache",
	}
	d := layoutFor("linux", "daemon", func(k string) string { return env[k] }, "/home/u", false)
	if d.Config != filepath.Join("/custom/cfg", "aelion", "daemon") {
		t.Fatalf("xdg config = %q", d.Config)
	}
	if d.Cache != filepath.Join("/custom/cache", "aelion", "daemon") {
		t.Fatalf("xdg cache = %q", d.Cache)
	}
	if got := xdgBase(func(string) string { return "" }, "", "XDG_DATA_HOME", ".local/share"); got != filepath.FromSlash(".local/share") {
		t.Fatalf("xdgBase empty home = %q", got)
	}

	// Windows user mode with and without LOCALAPPDATA.
	winUser := layoutFor("windows", "daemon", func(k string) string {
		if k == "LOCALAPPDATA" {
			return filepath.Join("C:", "LocalApp")
		}
		return ""
	}, filepath.Join("C:", "Users", "alice"), false)
	if winUser.DataRoot != filepath.Join("C:", "LocalApp", "Aelion") {
		t.Fatalf("win user dataRoot = %q", winUser.DataRoot)
	}
	winFallback := layoutFor("windows", "daemon", func(string) string { return "" }, filepath.Join("C:", "Users", "alice"), false)
	if !strings.Contains(winFallback.DataRoot, "AppData") {
		t.Fatalf("win fallback dataRoot = %q", winFallback.DataRoot)
	}

	// Windows system mode fallback branches (SystemDrive, home volume, default C:).
	ws1 := windowsSystem("daemon", func(k string) string {
		if k == "SystemDrive" {
			return "D:"
		}
		return ""
	}, "")
	if !strings.Contains(ws1.DataRoot, "D:") {
		t.Fatalf("ws1 = %q", ws1.DataRoot)
	}
	ws2 := windowsSystem("daemon", func(string) string { return "" }, "")
	if !strings.Contains(ws2.DataRoot, "C:") {
		t.Fatalf("ws2 = %q", ws2.DataRoot)
	}
	ws3 := windowsSystem("daemon", func(string) string { return "" }, `E:\Users\bob`)
	if ws3.DataRoot == "" {
		t.Fatal("ws3 empty")
	}
}

func TestJoinUnderAndJoinUnderPathEdgeCases(t *testing.T) {
	base := t.TempDir()
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`} {
		if _, err := JoinUnder(base, bad); err == nil {
			t.Errorf("JoinUnder(%q) expected error", bad)
		}
	}
	for _, bad := range []string{"", ".", "..", base, "a/../../outside"} {
		if _, err := JoinUnderPath(base, bad); err == nil {
			t.Errorf("JoinUnderPath(%q) expected error", bad)
		}
	}
	// Missing file under valid path returns os.ErrNotExist.
	if _, err := ReadFileUnder(base, "missing.txt"); !os.IsNotExist(err) {
		t.Fatalf("ReadFileUnder missing: got %v", err)
	}
}
