package startup_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/startup"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()
	_ = w.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func writeTestCredentials(t *testing.T, dataDir string) {
	t.Helper()
	if err := fsperm.MkdirAll(dataDir); err != nil {
		t.Fatal(err)
	}
	creds := map[string]any{"nodeId": "n1", "nodeName": "test-node"}
	raw, err := json.Marshal(creds)
	if err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dataDir, "daemon-credentials.ae"), raw); err != nil {
		t.Fatal(err)
	}
}

func TestDisplayBannerIncludesProduct(t *testing.T) {
	out := captureStdout(t, startup.DisplayBanner)
	if !strings.Contains(out, "AELION CLOUD DAEMON") {
		t.Fatalf("banner missing product name: %q", out)
	}
	if !strings.Contains(out, "Version") {
		t.Fatalf("banner missing version: %q", out)
	}
}

func TestDisplayCompactBanner(t *testing.T) {
	out := captureStdout(t, startup.DisplayCompactBanner)
	if !strings.Contains(out, "Daemon v") {
		t.Fatalf("compact banner = %q", out)
	}
}

func TestDisplayConnectionInfo(t *testing.T) {
	out := captureStdout(t, func() {
		startup.DisplayConnectionInfo("node-a", "id-1", "https://backend")
	})
	for _, want := range []string{"node-a", "id-1", "https://backend"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %q", want, out)
		}
	}
}

func TestIsTTY(t *testing.T) {
	t.Helper()
	// Under `go test`, stdout is usually not a TTY - just ensure it does not panic.
	_ = startup.IsTTY()
}

func TestRunSelfChecksUnregistered(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)
	config.Load()

	dataDir := filepath.Join(dataRoot, "daemon")
	out := captureStdout(t, func() {
		outcome, err := startup.RunSelfChecks(dataDir)
		if err != nil {
			t.Fatal(err)
		}
		if outcome.Passed {
			t.Fatal("expected failure when unregistered")
		}
		if !outcome.CriticalFailure {
			t.Fatal("expected critical failure")
		}
	})
	if !strings.Contains(out, "Not registered") && !strings.Contains(out, "Registration") {
		t.Fatalf("expected registration failure in output: %q", out)
	}
}

func TestRunSelfChecksRegistered(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)
	config.Load()

	dataDir := filepath.Join(dataRoot, "daemon")
	writeTestCredentials(t, dataDir)

	var outcome startup.SelfCheckOutcome
	var checkErr error
	_ = captureStdout(t, func() {
		outcome, checkErr = startup.RunSelfChecks(dataDir)
	})
	if checkErr != nil {
		t.Fatal(checkErr)
	}
	if !outcome.Passed || outcome.CriticalFailure {
		t.Fatalf("expected registered self-check to pass: %#v", outcome)
	}
	foundReg := false
	for _, r := range outcome.Results {
		if r.Name == "Registration" && r.Status == "pass" && strings.Contains(r.Message, "test-node") {
			foundReg = true
		}
	}
	if !foundReg {
		t.Fatalf("missing registration pass: %#v", outcome.Results)
	}
}
