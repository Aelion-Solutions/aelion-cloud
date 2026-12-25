package main

import (
	"context"
	"testing"
	"time"
)

func TestParseRegisterFlags(t *testing.T) {
	t.Setenv("AELION_TOKEN", "")
	t.Setenv("AELION_PANEL_URL", "")

	token, panelURL, force := parseRegisterFlags([]string{
		"--token", "tok-1",
		"--panel-url", "https://panel.example.com",
		"--force",
	})
	if token != "tok-1" {
		t.Fatalf("token = %q, want tok-1", token)
	}
	if panelURL != "https://panel.example.com" {
		t.Fatalf("panelURL = %q", panelURL)
	}
	if !force {
		t.Fatal("expected force=true")
	}

	token, panelURL, force = parseRegisterFlags([]string{"-t", "short", "-u", "http://x", "-f"})
	if token != "short" || panelURL != "http://x" || !force {
		t.Fatalf("short flags: token=%q panelURL=%q force=%v", token, panelURL, force)
	}
}

func TestParseRegisterFlagsFromEnv(t *testing.T) {
	t.Setenv("AELION_TOKEN", "env-token")
	t.Setenv("AELION_PANEL_URL", "https://env.example.com")

	token, panelURL, force := parseRegisterFlags(nil)
	if token != "env-token" {
		t.Fatalf("token = %q, want env-token", token)
	}
	if panelURL != "https://env.example.com" {
		t.Fatalf("panelURL = %q", panelURL)
	}
	if force {
		t.Fatal("expected force=false")
	}
}

func TestParseRegisterFlagsRejectsFlagAsValue(t *testing.T) {
	t.Setenv("AELION_TOKEN", "")
	t.Setenv("AELION_PANEL_URL", "")

	token, panelURL, _ := parseRegisterFlags([]string{"--token", "--panel-url"})
	if token != "" {
		t.Fatalf("token = %q, want empty (flag must not be consumed as value)", token)
	}
	if panelURL != "" {
		t.Fatalf("panelURL = %q, want empty", panelURL)
	}
}

func TestDaemonProgram_EarlyStopDoesNotHang(t *testing.T) {
	origStart := daemonServiceStartFn
	t.Cleanup(func() { daemonServiceStartFn = origStart })

	// Simulate StartDaemonContext still in early startup (before setProcessCancel
	// would have run in the old code) waiting on its parent context.
	started := make(chan struct{})
	daemonServiceStartFn = func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return nil
	}

	// Stop before Start is safe and returns immediately.
	var empty daemonProgram
	if err := empty.Stop(nil); err != nil {
		t.Fatalf("empty Stop returned error: %v", err)
	}

	var prog daemonProgram
	if err := prog.Start(nil); err != nil {
		t.Fatalf("Start: %v", err)
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- prog.Stop(nil)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("daemon start stub was not invoked")
	}

	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("early Stop() hung instead of canceling startup context immediately")
	}
}
