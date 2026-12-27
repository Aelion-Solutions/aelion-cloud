package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	daemonupdater "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/updater"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

func TestHandleTriggerDaemonUpdateFlows(t *testing.T) {
	origRun := runDaemonUpdaterFn
	origRestart := restartDaemonServiceFn
	origDelay := daemonUpdateRestartDelay
	t.Cleanup(func() {
		runDaemonUpdaterFn = origRun
		restartDaemonServiceFn = origRestart
		daemonUpdateRestartDelay = origDelay
		daemonUpdateInProgress.Store(false)
	})

	daemonUpdateRestartDelay = 5 * time.Millisecond

	t.Run("rejects invalid channel and targetVersion", func(t *testing.T) {
		badCh := "canary"
		var gotSuccess bool
		var gotErr string
		handleTriggerDaemonUpdate(context.Background(), &services.ControlEvent_TriggerDaemonUpdate{
			TriggerDaemonUpdate: &services.TriggerDaemonUpdateRequest{Channel: &badCh},
		}, func(success bool, errMsg string, _ any) {
			gotSuccess, gotErr = success, errMsg
		})
		if gotSuccess || gotErr == "" {
			t.Fatalf("expected invalid channel failure, got success=%v err=%q", gotSuccess, gotErr)
		}

		badVer := "../etc/passwd"
		handleTriggerDaemonUpdate(context.Background(), &services.ControlEvent_TriggerDaemonUpdate{
			TriggerDaemonUpdate: &services.TriggerDaemonUpdateRequest{TargetVersion: &badVer},
		}, func(success bool, errMsg string, _ any) {
			gotSuccess, gotErr = success, errMsg
		})
		if gotSuccess || gotErr == "" {
			t.Fatalf("expected invalid targetVersion failure, got success=%v err=%q", gotSuccess, gotErr)
		}

		// Downgrade must be rejected with AllowDowngrade=false.
		oldVer := "v0.0.1"
		runDaemonUpdaterFn = func(_ context.Context, opts daemonupdater.Options) (*daemonupdater.Result, error) {
			if opts.AllowDowngrade {
				t.Fatal("remote daemon update must never set AllowDowngrade=true")
			}
			return nil, pkgupdater.ErrDowngradeNotAllowed
		}
		handleTriggerDaemonUpdate(context.Background(), &services.ControlEvent_TriggerDaemonUpdate{
			TriggerDaemonUpdate: &services.TriggerDaemonUpdateRequest{TargetVersion: &oldVer},
		}, func(success bool, errMsg string, _ any) {
			gotSuccess, gotErr = success, errMsg
		})
		if gotSuccess || gotErr == "" {
			t.Fatalf("expected downgrade rejection, got success=%v err=%q", gotSuccess, gotErr)
		}
	})

	t.Run("dryRun verifies release without restarting", func(t *testing.T) {
		var restarted atomic.Int32
		restartDaemonServiceFn = func(context.Context, string) error {
			restarted.Add(1)
			return nil
		}
		runDaemonUpdaterFn = func(_ context.Context, opts daemonupdater.Options) (*daemonupdater.Result, error) {
			if !opts.DryRun || !opts.NoRestart || opts.Channel != pkgupdater.ChannelRC {
				return nil, errors.New("unexpected updater options")
			}
			return &daemonupdater.Result{
				CurrentVersion:    "0.8.0",
				TargetVersion:     "v0.9.0-rc.1",
				Channel:           opts.Channel,
				UpdateAvailable:   true,
				VerifiedSignature: true,
				VerifiedChecksum:  true,
				DryRun:            true,
			}, nil
		}

		ch := "rc"
		var payload TriggerDaemonUpdateResult
		var ok bool
		handleTriggerDaemonUpdate(context.Background(), &services.ControlEvent_TriggerDaemonUpdate{
			TriggerDaemonUpdate: &services.TriggerDaemonUpdateRequest{Channel: &ch, DryRun: true},
		}, func(success bool, _ string, p any) {
			ok = success
			raw, _ := json.Marshal(p)
			_ = json.Unmarshal(raw, &payload)
		})
		if !ok || payload.Status != "verified_dry_run" || !payload.VerifiedSignature || !payload.VerifiedChecksum || payload.RestartScheduled {
			t.Fatalf("unexpected dryRun result: ok=%v payload=%+v", ok, payload)
		}
		time.Sleep(20 * time.Millisecond)
		if restarted.Load() != 0 {
			t.Fatalf("dryRun must not restart service")
		}
	})

	t.Run("applied upgrade schedules deferred service restart", func(t *testing.T) {
		restartDone := make(chan string, 1)
		restartDaemonServiceFn = func(_ context.Context, svcName string) error {
			restartDone <- svcName
			return nil
		}
		runDaemonUpdaterFn = func(_ context.Context, opts daemonupdater.Options) (*daemonupdater.Result, error) {
			return &daemonupdater.Result{
				CurrentVersion:    "0.8.0",
				TargetVersion:     "v0.9.0",
				Channel:           opts.Channel,
				UpdateAvailable:   true,
				VerifiedSignature: true,
				VerifiedChecksum:  true,
				Applied:           true,
			}, nil
		}

		ch := "stable"
		var payload TriggerDaemonUpdateResult
		var ok bool
		handleTriggerDaemonUpdate(context.Background(), &services.ControlEvent_TriggerDaemonUpdate{
			TriggerDaemonUpdate: &services.TriggerDaemonUpdateRequest{Channel: &ch, DryRun: false},
		}, func(success bool, _ string, p any) {
			ok = success
			raw, _ := json.Marshal(p)
			_ = json.Unmarshal(raw, &payload)
		})
		if !ok || !payload.Applied || !payload.RestartScheduled || payload.Status != "restarting" {
			t.Fatalf("unexpected apply payload: ok=%v payload=%+v", ok, payload)
		}
		select {
		case svcName := <-restartDone:
			if svcName != daemonupdater.DefaultServiceName {
				t.Fatalf("unexpected service name: %q", svcName)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for deferred daemon restart")
		}
	})
}

func TestHandleScanServerPlugins(t *testing.T) {
	origScan := scanServerPluginsFn
	t.Cleanup(func() { scanServerPluginsFn = origScan })

	scanServerPluginsFn = func(serverID string) ([]server.ScannedPlugin, error) {
		if serverID == "missing" {
			return nil, errors.New("server directory not found")
		}
		return []server.ScannedPlugin{
			{Filename: "aero-paper-0.7.0.jar", Name: "AelionAero", Version: "0.7.0", SHA256: "abc", SizeBytes: 42},
		}, nil
	}

	var gotOK bool
	var gotPayload map[string]any
	handleScanServerPlugins(&services.ControlEvent_ScanServerPlugins{
		ScanServerPlugins: &services.ServerIdRequest{ServerId: "srv-1"},
	}, func(success bool, _ string, payload any) {
		gotOK = success
		raw, _ := json.Marshal(payload)
		_ = json.Unmarshal(raw, &gotPayload)
	})
	if !gotOK || gotPayload["serverId"] != "srv-1" {
		t.Fatalf("unexpected scan response: ok=%v payload=%+v", gotOK, gotPayload)
	}

	var errOK bool
	var errMsg string
	handleScanServerPlugins(&services.ControlEvent_ScanServerPlugins{
		ScanServerPlugins: &services.ServerIdRequest{ServerId: "missing"},
	}, func(success bool, msg string, _ any) {
		errOK, errMsg = success, msg
	})
	if errOK || errMsg == "" {
		t.Fatalf("expected error for missing server, got ok=%v msg=%q", errOK, errMsg)
	}
}
