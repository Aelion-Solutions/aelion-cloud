package updater

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompleteRestart_RollsBackOnHealthFailureAndRestartFailure(t *testing.T) {
	t.Run("rolls back target binary and restarts when health check fails", func(t *testing.T) {
		dir := t.TempDir()
		binPath := filepath.Join(dir, "aelion-daemon")
		bakPath := binPath + ".bak"
		if err := os.WriteFile(binPath, []byte("broken-v2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bakPath, []byte("healthy-v1"), 0o755); err != nil {
			t.Fatal(err)
		}

		var restarts atomic.Int32
		err := CompleteRestart(context.Background(), CompleteRestartOptions{
			Delay:          time.Millisecond,
			ServiceName:    "aelion-daemon",
			Targets:        []RollbackTarget{{TargetPath: binPath, BackupPath: bakPath}},
			HealthTimeout:  40 * time.Millisecond,
			HealthInterval: 10 * time.Millisecond,
			Restorecon:     func(string) error { return nil },
			RestartService: func(_ context.Context, _ string) error {
				restarts.Add(1)
				return nil
			},
			CheckHealth: func(_ context.Context, _ string) error {
				return errors.New("service unhealthy")
			},
		})
		if !errors.Is(err, ErrHealthCheckFailed) {
			t.Fatalf("expected ErrHealthCheckFailed, got %v", err)
		}
		if restarts.Load() != 2 {
			t.Fatalf("expected 2 restarts (initial + rollback), got %d", restarts.Load())
		}
		restored, err := os.ReadFile(binPath)
		if err != nil || string(restored) != "healthy-v1" {
			t.Fatalf("restored binary = %q (err=%v), want healthy-v1", string(restored), err)
		}
	})

	t.Run("rolls back when initial restart fails", func(t *testing.T) {
		dir := t.TempDir()
		binPath := filepath.Join(dir, "aelion-panel")
		bakPath := binPath + ".bak"
		if err := os.WriteFile(binPath, []byte("broken-v2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bakPath, []byte("healthy-v1"), 0o755); err != nil {
			t.Fatal(err)
		}

		var calls atomic.Int32
		err := CompleteRestart(context.Background(), CompleteRestartOptions{
			ServiceName: "aelion-panel",
			Targets:     []RollbackTarget{{TargetPath: binPath}},
			Restorecon:  func(string) error { return nil },
			RestartService: func(_ context.Context, _ string) error {
				if calls.Add(1) == 1 {
					return errors.New("exit status 1")
				}
				return nil
			},
		})
		if err == nil || !strings.Contains(err.Error(), "rolled back") {
			t.Fatalf("expected rollback error, got %v", err)
		}
		restored, _ := os.ReadFile(binPath)
		if string(restored) != "healthy-v1" {
			t.Fatalf("restored binary = %q, want healthy-v1", string(restored))
		}
	})

	t.Run("BuildCompleteRestartArgs and ExecuteCLI --complete-restart", func(t *testing.T) {
		args := BuildCompleteRestartArgs(CompleteRestartOptions{
			Delay:               250 * time.Millisecond,
			ServiceName:         "aelion-panel",
			HealthURL:           "https://127.0.0.1/api/health",
			HealthTLSServerName: "panel.example.com",
			Targets:             []RollbackTarget{{TargetPath: "/usr/local/bin/aelion-panel"}},
		})
		flags, err := ParseCLIFlags(args[1:], CLIParseConfig{DefaultServiceName: "aelion-panel"})
		if err != nil {
			t.Fatalf("ParseCLIFlags: %v", err)
		}
		if !flags.CompleteRestart || flags.ServiceName != "aelion-panel" ||
			flags.HealthTLSServerName != "panel.example.com" ||
			len(flags.RollbackTargets) != 1 || flags.RollbackTargets[0] != "/usr/local/bin/aelion-panel" {
			t.Fatalf("unexpected parsed flags: %+v", flags)
		}

		var stdout, stderr bytes.Buffer
		var restarted atomic.Int32
		err = ExecuteCLI(context.Background(), []string{
			"--complete-restart",
			"--service", "aelion-daemon",
			"--health-url", "",
		}, CLIRunConfig{
			Parse:   CLIParseConfig{DefaultServiceName: "aelion-daemon", Stderr: &stderr},
			Subject: "aelion-daemon",
			Stdout:  &stdout,
			RestartService: func(_ context.Context, svc string) error {
				if svc != "aelion-daemon" {
					return errors.New("unexpected service")
				}
				restarts := restarted.Add(1)
				_ = restarts
				return nil
			},
			CheckHealth: func(_ context.Context, _ string) error { return nil },
			Restorecon:  func(string) error { return nil },
		})
		if err != nil {
			t.Fatalf("ExecuteCLI --complete-restart: %v", err)
		}
		if restarted.Load() != 1 || !strings.Contains(stdout.String(), "verified health") {
			t.Fatalf("restarted=%d stdout=%q", restarted.Load(), stdout.String())
		}
	})
}

func TestWrapHealthHTTPClient_SetsTLSServerNameForLoopbackHTTPS(t *testing.T) {
	parsed, err := url.Parse("https://127.0.0.1:8443/api/health")
	if err != nil {
		t.Fatal(err)
	}
	client := wrapHealthHTTPClient(nil, "panel.example.com", parsed)
	tr, ok := client.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil {
		t.Fatalf("expected *http.Transport with TLSClientConfig, got %T", client.Transport)
	}
	if tr.TLSClientConfig.ServerName != "panel.example.com" {
		t.Fatalf("TLSClientConfig.ServerName = %q, want panel.example.com", tr.TLSClientConfig.ServerName)
	}
	if tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("TLS verification must remain strictly enabled (InsecureSkipVerify=false)")
	}

	// Non-loopback or plain HTTP should not override TLS ServerName.
	httpParsed, _ := url.Parse("http://127.0.0.1:8080/api/health")
	httpClient := wrapHealthHTTPClient(&http.Client{Transport: &http.Transport{}}, "panel.example.com", httpParsed)
	if htr, ok := httpClient.Transport.(*http.Transport); ok && htr.TLSClientConfig != nil && htr.TLSClientConfig.ServerName != "" {
		t.Fatalf("unexpected ServerName on plain HTTP transport: %q", htr.TLSClientConfig.ServerName)
	}
}
