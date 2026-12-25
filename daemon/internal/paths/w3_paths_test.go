package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestW3PathsSystemModeBinaryAndErrors(t *testing.T) {
	// SystemMode via INVOCATION_ID and NOTIFY_SOCKET.
	t.Setenv("AELION_SYSTEM", "")
	t.Setenv("INVOCATION_ID", "unit-123")
	t.Setenv("NOTIFY_SOCKET", "")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with INVOCATION_ID")
	}
	t.Setenv("INVOCATION_ID", "")
	t.Setenv("NOTIFY_SOCKET", "/run/systemd/notify")
	if !SystemMode() {
		t.Fatal("expected SystemMode true with NOTIFY_SOCKET")
	}

	// DaemonBinary resolution: explicit env var vs fallback search.
	t.Setenv("AELION_DAEMON_BINARY", "/custom/aelion-daemon")
	if got := DaemonBinary(); got != "/custom/aelion-daemon" {
		t.Fatalf("DaemonBinary explicit = %q", got)
	}
	t.Setenv("AELION_DAEMON_BINARY", "")
	bin := DaemonBinary()
	if !strings.Contains(bin, "aelion-daemon") {
		t.Fatalf("DaemonBinary fallback = %q", bin)
	}

	// EnsureLayout error when AELION_DATA_DIR is blocked by a regular file.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_DATA_DIR", filepath.Join(blocker, "nested"))
	if err := EnsureLayout(); err == nil {
		t.Fatal("expected EnsureLayout error under regular file")
	}

	// pathWithin returns false when filepath.Rel fails (abs vs relative).
	absPath := "/abs/base"
	if runtime.GOOS == "windows" {
		absPath = `C:\abs\base`
	}
	if pathWithin(absPath, "relative/target") {
		t.Fatal("expected pathWithin false when base is absolute and target is relative")
	}

	// Exercise unset AELION_DATA_DIR getters under go test.
	t.Setenv("AELION_DATA_DIR", "")
	if DataRootDir() == "" || ConfigDir() == "" || CacheDir() == "" || LogsDir() == "" || EnvFile() == "" {
		t.Fatal("expected non-empty default dirs")
	}
	if DefaultAdminBind() == "" {
		t.Fatal("expected non-empty DefaultAdminBind")
	}
}
