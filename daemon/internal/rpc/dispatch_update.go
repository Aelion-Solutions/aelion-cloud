package rpc

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	daemonupdater "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/updater"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

// TriggerDaemonUpdateResult is the structured JSON payload returned to the
// Panel in ControlResponse.payload_json for trigger_daemon_update.
type TriggerDaemonUpdateResult struct {
	CurrentVersion    string `json:"currentVersion"`
	TargetVersion     string `json:"targetVersion"`
	Channel           string `json:"channel"`
	UpdateAvailable   bool   `json:"updateAvailable"`
	ReleaseURL        string `json:"releaseUrl,omitempty"`
	ArchiveName       string `json:"archiveName,omitempty"`
	VerifiedSignature bool   `json:"verifiedSignature"`
	VerifiedChecksum  bool   `json:"verifiedChecksum"`
	DryRun            bool   `json:"dryRun"`
	Applied           bool   `json:"applied"`
	RestartScheduled  bool   `json:"restartScheduled"`
	Status            string `json:"status"`
}

const daemonCompleteRestartTimeout = 120 * time.Second

var (
	daemonUpdateInProgress atomic.Bool

	// Test-injectable hooks for unit tests (production uses real updater/systemd).
	daemonUpdateOS = func() string { return runtime.GOOS }

	runDaemonUpdaterFn = func(ctx context.Context, opts daemonupdater.Options) (*daemonupdater.Result, error) {
		daemonPath, ctlPath := resolveDaemonUpgradeBinaryPaths()
		return daemonupdater.Run(ctx, opts, daemonPath, ctlPath)
	}
	resolveDaemonUpgradePathsFn = resolveDaemonUpgradeBinaryPaths

	// restartDaemonServiceFn is nil by default in production so non-Linux hosts
	// do not report "restarting" while no-oping. Tests may inject a hook here.
	restartDaemonServiceFn      func(ctx context.Context, serviceName string) error
	checkDaemonHealthFn         func(ctx context.Context, healthURL string) error
	launchDaemonRestartHelperFn func(ctx context.Context, helperBin string, opts pkgupdater.CompleteRestartOptions) error
	daemonUpdateRestartDelay    = 500 * time.Millisecond
)

func resolveDaemonUpgradeBinaryPaths() (daemonPath, ctlPath string) {
	exe, err := pkgupdater.ResolveCurrentExecutable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return "", ""
	}
	dir := filepath.Dir(exe)
	goos := runtime.GOOS
	return exe, filepath.Join(dir, daemonupdater.CtlBinaryName(goos))
}

func isSafeDaemonVersionTag(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 128 || strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r == '.', r == '-', r == '_', r == '+':
		default:
			return false
		}
	}
	return true
}

func sanitizeUpdateLog(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), "\r", ""), "\n", "")
}

func handleTriggerDaemonUpdate(ctx context.Context, ev *services.ControlEvent_TriggerDaemonUpdate, respond respondFn) {
	req := ev.TriggerDaemonUpdate
	rawChannel := strings.TrimSpace(req.GetChannel())
	var ch pkgupdater.Channel
	var err error
	if rawChannel == "" {
		ch = pkgupdater.DetectChannel(version.Version)
	} else {
		ch, err = pkgupdater.ParseChannel(rawChannel)
		if err != nil {
			respond(false, err.Error(), nil)
			return
		}
	}

	targetVer := strings.TrimSpace(req.GetTargetVersion())
	if targetVer != "" && !isSafeDaemonVersionTag(targetVer) {
		respond(false, "invalid targetVersion format", nil)
		return
	}
	if targetVer != "" && strings.TrimSpace(version.Version) != "" &&
		strings.Contains(version.Version, ".") &&
		pkgupdater.CompareSemver(targetVer, version.Version) < 0 {
		respond(false, pkgupdater.ErrDowngradeNotAllowed.Error(), nil)
		return
	}

	if !daemonUpdateInProgress.CompareAndSwap(false, true) {
		respond(false, "daemon update already in progress", nil)
		return
	}
	releaseLock := true
	defer func() {
		if releaseLock {
			daemonUpdateInProgress.Store(false)
		}
	}()

	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	opts := daemonupdater.Options{
		CurrentVersion: version.Version,
		Channel:        ch,
		Version:        targetVer,
		DryRun:         req.GetDryRun(),
		AllowDowngrade: false,
		NoRestart:      true,
		ServiceName:    daemonupdater.DefaultServiceName,
		Stdout:         io.Discard,
		Stderr:         io.Discard,
	}

	res, err := runDaemonUpdaterFn(runCtx, opts)
	if err != nil {
		log.Warn("remote daemon update failed",
			"channel", sanitizeUpdateLog(string(ch)),
			"targetVersion", sanitizeUpdateLog(targetVer),
			"dryRun", req.GetDryRun(),
			"error", sanitizeUpdateLog(err.Error()))
		respond(false, err.Error(), nil)
		return
	}

	payload := TriggerDaemonUpdateResult{
		CurrentVersion:    res.CurrentVersion,
		TargetVersion:     res.TargetVersion,
		Channel:           string(res.Channel),
		UpdateAvailable:   res.UpdateAvailable,
		ReleaseURL:        res.ReleaseURL,
		ArchiveName:       res.ArchiveName,
		VerifiedSignature: res.VerifiedSignature,
		VerifiedChecksum:  res.VerifiedChecksum,
		DryRun:            req.GetDryRun(),
		Applied:           res.Applied,
	}

	switch {
	case !res.UpdateAvailable && targetVer == "":
		payload.Status = "up_to_date"
		respond(true, "", payload)
		return
	case req.GetDryRun():
		payload.Status = "verified_dry_run"
		respond(true, "", payload)
		return
	case res.Applied:
		if scheduleDaemonRestartWithRollback(res.BackupPaths) {
			payload.RestartScheduled = true
			payload.Status = "restarting"
			releaseLock = false
			respond(true, "", payload)
			return
		}
		payload.Status = "applied"
		respond(true, "", payload)
		return
	default:
		payload.Status = "checked"
		respond(true, "", payload)
	}
}

func defaultDaemonHealthCheck(ctx context.Context, _ string) error {
	if auth.CredentialsExist(paths.DataDir()) {
		return admin.CheckHealth(ctx)
	}
	_, err := admin.GetStatus(ctx)
	return err
}

func buildDaemonRollbackTargets(daemonPath, ctlPath string, backupPaths map[string]string) []pkgupdater.RollbackTarget {
	goos := daemonUpdateOS()
	var targets []pkgupdater.RollbackTarget
	if strings.TrimSpace(daemonPath) != "" {
		targets = append(targets, pkgupdater.RollbackTarget{
			TargetPath: daemonPath,
			BackupPath: backupPaths[daemonupdater.DaemonBinaryName(goos)],
		})
	}
	if strings.TrimSpace(ctlPath) != "" {
		targets = append(targets, pkgupdater.RollbackTarget{
			TargetPath: ctlPath,
			BackupPath: backupPaths[daemonupdater.CtlBinaryName(goos)],
		})
	}
	return targets
}

func scheduleDaemonRestartWithRollback(backupPaths map[string]string) bool {
	delay := daemonUpdateRestartDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	daemonPath, ctlPath := resolveDaemonUpgradePathsFn()
	targets := buildDaemonRollbackTargets(daemonPath, ctlPath, backupPaths)

	// Custom restart hook (typically injected in unit tests): run CompleteRestart
	// so health check + rollback behavior is exercised deterministically.
	if restartDaemonServiceFn != nil {
		restartFn := restartDaemonServiceFn
		healthFn := checkDaemonHealthFn
		go func() {
			defer daemonUpdateInProgress.Store(false)
			restartCtx, rCancel := context.WithTimeout(context.Background(), daemonCompleteRestartTimeout)
			defer rCancel()
			if rErr := pkgupdater.CompleteRestart(restartCtx, pkgupdater.CompleteRestartOptions{
				Delay:          delay,
				ServiceName:    daemonupdater.DefaultServiceName,
				Targets:        targets,
				RestartService: restartFn,
				CheckHealth:    healthFn,
			}); rErr != nil && !errors.Is(rErr, context.Canceled) {
				log.Error("post-update daemon service restart failed", "error", sanitizeUpdateLog(rErr.Error()))
			}
		}()
		return true
	}

	if daemonUpdateOS() != "linux" && launchDaemonRestartHelperFn == nil {
		return false
	}

	healthFn := checkDaemonHealthFn
	if healthFn == nil {
		healthFn = defaultDaemonHealthCheck
	}
	launchFn := launchDaemonRestartHelperFn
	if launchFn == nil {
		launchFn = pkgupdater.LaunchDetachedCompleteRestart
	}
	completeOpts := pkgupdater.CompleteRestartOptions{
		Delay:          delay,
		ServiceName:    daemonupdater.DefaultServiceName,
		Targets:        targets,
		RestartService: pkgupdater.DefaultRestartService,
		CheckHealth:    healthFn,
	}

	go func() {
		defer daemonUpdateInProgress.Store(false)
		if strings.TrimSpace(ctlPath) != "" {
			launchCtx, launchCancel := context.WithTimeout(context.Background(), 15*time.Second)
			err := launchFn(launchCtx, ctlPath, completeOpts)
			launchCancel()
			if err == nil {
				return
			}
			log.Warn("detached daemon upgrade helper unavailable; falling back to in-process restart", "error", sanitizeUpdateLog(err.Error()))
		}
		restartCtx, rCancel := context.WithTimeout(context.Background(), daemonCompleteRestartTimeout)
		defer rCancel()
		if rErr := pkgupdater.CompleteRestart(restartCtx, completeOpts); rErr != nil && !errors.Is(rErr, context.Canceled) {
			log.Error("post-update daemon service restart failed", "error", sanitizeUpdateLog(rErr.Error()))
		}
	}()
	return true
}
