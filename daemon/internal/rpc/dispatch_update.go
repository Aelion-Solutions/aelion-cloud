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

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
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

var (
	daemonUpdateInProgress atomic.Bool

	// Test-injectable hooks for unit tests (production uses real updater/systemd).
	runDaemonUpdaterFn = func(ctx context.Context, opts daemonupdater.Options) (*daemonupdater.Result, error) {
		daemonPath, ctlPath := resolveDaemonUpgradeBinaryPaths()
		return daemonupdater.Run(ctx, opts, daemonPath, ctlPath)
	}
	restartDaemonServiceFn = func(ctx context.Context, serviceName string) error {
		if runtime.GOOS != "linux" {
			return nil
		}
		return pkgupdater.DefaultRestartService(ctx, serviceName)
	}
	daemonUpdateRestartDelay = 500 * time.Millisecond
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
		if runtime.GOOS == "linux" || restartDaemonServiceFn != nil {
			payload.RestartScheduled = true
			payload.Status = "restarting"
			releaseLock = false
			respond(true, "", payload)
			delay := daemonUpdateRestartDelay
			if delay <= 0 {
				delay = 500 * time.Millisecond
			}
			go func() {
				defer daemonUpdateInProgress.Store(false)
				time.Sleep(delay)
				restartCtx, rCancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer rCancel()
				if rErr := restartDaemonServiceFn(restartCtx, daemonupdater.DefaultServiceName); rErr != nil && !errors.Is(rErr, context.Canceled) {
					log.Error("post-update daemon service restart failed", "error", sanitizeUpdateLog(rErr.Error()))
				}
			}()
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
