package updater

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTriggerPanelUpdateValidationPreflightAndApply(t *testing.T) {
	t.Cleanup(func() { panelUpgradeActive.Store(false) })

	t.Run("invalid channel, targetVersion, and downgrade rejected", func(t *testing.T) {
		if _, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{Channel: "invalid"}, PanelUpgradeConfig{CurrentVersion: "0.8.0"}); err == nil {
			t.Fatal("expected error for invalid channel")
		}
		if _, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{TargetVersion: "../bad"}, PanelUpgradeConfig{CurrentVersion: "0.8.0"}); err == nil {
			t.Fatal("expected error for invalid targetVersion")
		}
		if _, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{TargetVersion: "v0.7.0"}, PanelUpgradeConfig{
			CurrentVersion: "0.8.0",
			RunUpdater: func(context.Context, Options, string) (*Result, error) {
				t.Fatal("RunUpdater must not be called on downgrade")
				return nil, nil
			},
		}); err == nil {
			t.Fatal("expected downgrade rejection for targetVersion v0.7.0 < 0.8.0")
		}
	})

	t.Run("preflight failure blocks non-dry-run upgrade", func(t *testing.T) {
		_, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{Channel: "stable"}, PanelUpgradeConfig{
			CurrentVersion:   "0.8.0",
			TargetBinaryPath: "/tmp/aelion-panel",
			PreflightCheck:   func(context.Context) error { return errors.New("database is unhealthy") },
			RunUpdater: func(context.Context, Options, string) (*Result, error) {
				t.Fatal("RunUpdater should not be invoked when preflight fails")
				return nil, nil
			},
		})
		if err == nil {
			t.Fatal("expected preflight failure error")
		}
	})

	t.Run("dryRun verifies release without restarting", func(t *testing.T) {
		res, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{Channel: "rc", DryRun: true}, PanelUpgradeConfig{
			CurrentVersion: "0.8.0",
			RunUpdater: func(_ context.Context, opts Options, _ string) (*Result, error) {
				if !opts.DryRun || !opts.NoRestart || opts.Channel != ChannelRC {
					return nil, errors.New("unexpected options")
				}
				return &Result{
					CurrentVersion:    "0.8.0",
					TargetVersion:     "v0.9.0-rc.1",
					Channel:           ChannelRC,
					UpdateAvailable:   true,
					VerifiedSignature: true,
					VerifiedChecksum:  true,
					DryRun:            true,
				}, nil
			},
			RestartService: func(context.Context, string) error {
				t.Fatal("dryRun must not restart service")
				return nil
			},
		})
		if err != nil {
			t.Fatalf("TriggerPanelUpdate dryRun: %v", err)
		}
		if res.Status != "verified_dry_run" || !res.VerifiedSignature || !res.VerifiedChecksum || res.RestartScheduled {
			t.Fatalf("unexpected dryRun result: %+v", res)
		}
	})

	t.Run("applied upgrade triggers deferred restart", func(t *testing.T) {
		restarted := make(chan string, 1)
		res, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{Channel: "stable"}, PanelUpgradeConfig{
			CurrentVersion:   "0.8.0",
			TargetBinaryPath: "/tmp/aelion-panel",
			RestartDelay:     5 * time.Millisecond,
			PreflightCheck:   func(context.Context) error { return nil },
			RunUpdater: func(_ context.Context, opts Options, target string) (*Result, error) {
				if target != "/tmp/aelion-panel" || !opts.NoRestart {
					return nil, errors.New("unexpected updater call")
				}
				return &Result{
					CurrentVersion:    "0.8.0",
					TargetVersion:     "v0.9.0",
					Channel:           ChannelStable,
					UpdateAvailable:   true,
					VerifiedSignature: true,
					VerifiedChecksum:  true,
					Applied:           true,
				}, nil
			},
			RestartService: func(_ context.Context, svcName string) error {
				restarted <- svcName
				return nil
			},
		})
		if err != nil {
			t.Fatalf("TriggerPanelUpdate apply: %v", err)
		}
		if !res.Applied || !res.RestartScheduled || res.Status != "restarting" {
			t.Fatalf("unexpected apply result: %+v", res)
		}
		select {
		case svc := <-restarted:
			if svc != DefaultServiceName {
				t.Fatalf("unexpected service name: %q", svc)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for deferred restart")
		}
	})
}
