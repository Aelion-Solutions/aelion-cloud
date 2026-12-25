package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSystemModeEnvTriggers(t *testing.T) {
	t.Setenv("AELION_SYSTEM", "")
	t.Setenv("INVOCATION_ID", "")
	t.Setenv("NOTIFY_SOCKET", "")

	for _, val := range []string{"1", "true", "yes", " TRUE "} {
		t.Setenv("AELION_SYSTEM", val)
		if !SystemMode() {
			t.Fatalf("SystemMode() should be true for AELION_SYSTEM=%q", val)
		}
	}

	t.Setenv("AELION_SYSTEM", "0")
	t.Setenv("INVOCATION_ID", "unit-123")
	if !SystemMode() {
		t.Fatal("SystemMode() should be true when INVOCATION_ID is set")
	}

	t.Setenv("INVOCATION_ID", "")
	t.Setenv("NOTIFY_SOCKET", "/run/systemd/notify")
	if !SystemMode() {
		t.Fatal("SystemMode() should be true when NOTIFY_SOCKET is set")
	}

	t.Setenv("NOTIFY_SOCKET", "")
	if runtime.GOOS == "windows" || os.Geteuid() != 0 {
		if SystemMode() {
			t.Fatal("SystemMode() should be false for unprivileged console without env vars")
		}
	}
}

func TestWindowsAndXDGFallbacks(t *testing.T) {
	t.Parallel()

	// Windows system fallback: SystemDrive when ProgramData is empty.
	dDrive := windowsSystem("panel", func(k string) string {
		if k == "SystemDrive" {
			return "D:"
		}
		return ""
	}, "")
	wantDriveBase := filepath.Join("D:", "ProgramData", "Aelion", "panel")
	if dDrive.Config != wantDriveBase || dDrive.Cache != filepath.Join(wantDriveBase, "cache") {
		t.Fatalf("windowsSystem SystemDrive fallback: %+v", dDrive)
	}

	// Windows system fallback: default C: when no env and POSIX home (no volume).
	dDefault := windowsSystem("panel", func(string) string { return "" }, "/home/u")
	if dDefault.Config != filepath.Join("C:", "ProgramData", "Aelion", "panel") {
		t.Fatalf("windowsSystem C: fallback: %+v", dDefault)
	}

	// Windows system fallback: volume from home on Windows.
	if runtime.GOOS == "windows" {
		dVol := windowsSystem("panel", func(string) string { return "" }, `E:\Users\u`)
		if dVol.Config != filepath.Join("E:", "ProgramData", "Aelion", "panel") {
			t.Fatalf("windowsSystem home volume fallback: %+v", dVol)
		}
	}

	// Windows console fallback when LOCALAPPDATA is empty.
	home := filepath.Join("C:", "Users", "alice")
	dWinUser := layoutFor("windows", "panel", func(string) string { return "" }, home, false)
	if dWinUser.Config != filepath.Join(home, "AppData", "Local", "Aelion", "panel") {
		t.Fatalf("windows console fallback: %+v", dWinUser)
	}

	// xdgBase fallback when home and env are empty.
	if got := xdgBase(func(string) string { return "" }, "", "XDG_CONFIG_HOME", ".config"); got != filepath.FromSlash(".config") {
		t.Fatalf("xdgBase empty home = %q", got)
	}
}

func TestCurrentAccessorsInstallPathAndRepoDetection(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", "")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	if LaunchedFromGoTool() {
		if got := ConfigDir(); got != cwd {
			t.Fatalf("ConfigDir() = %q, want cwd %q", got, cwd)
		}
		if got := CacheDir(); got != filepath.Join(cwd, ".cache") {
			t.Fatalf("CacheDir() = %q", got)
		}
		if got := InstallPath(); got != cwd {
			t.Fatalf("InstallPath() = %q, want cwd %q", got, cwd)
		}
	} else {
		if ConfigDir() == "" || CacheDir() == "" || InstallPath() == "" {
			t.Fatal("expected non-empty dirs for non-go-tool binary")
		}
	}

	// isCloudRepo negative and positive checks.
	tmp := t.TempDir()
	if isCloudRepo(tmp) {
		t.Fatal("empty dir is not a cloud repo")
	}
	if err := os.MkdirAll(filepath.Join(tmp, "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "backend", "go.mod"), []byte("module test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isCloudRepo(tmp) {
		t.Fatal("dir without package.json is not a cloud repo")
	}
	if err := os.WriteFile(filepath.Join(tmp, "package.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !isCloudRepo(tmp) {
		t.Fatal("dir with backend/go.mod and package.json should be recognized as cloud repo")
	}
}

func TestEnsurePropagatesMkdirErrors(t *testing.T) {
	for _, blocked := range []string{"data", "logs", ".cache"} {
		t.Run("blocked_"+blocked, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("AELION_DATA_DIR", root)
			if err := os.WriteFile(filepath.Join(root, blocked), []byte("file"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := ensure(true); err == nil {
				t.Fatalf("expected ensure error when %s is a regular file", blocked)
			}
		})
	}

	// Blocked ConfigDir itself.
	fileRoot := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(fileRoot, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_DATA_DIR", fileRoot)
	if err := ensure(true); err == nil {
		t.Fatal("expected ensure error when AELION_DATA_DIR is a regular file")
	}
}
