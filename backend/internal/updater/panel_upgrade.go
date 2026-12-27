package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

// ErrUpgradeInProgress is returned when another self-upgrade is already running.
var ErrUpgradeInProgress = errors.New("panel upgrade already in progress")

// PanelUpdateInput describes a remote Panel self-upgrade request.
type PanelUpdateInput struct {
	Channel       string `json:"channel,omitempty"`
	TargetVersion string `json:"targetVersion,omitempty"`
	DryRun        bool   `json:"dryRun,omitempty"`
}

// PanelUpdateResult is the structured JSON payload returned by POST /api/system/update.
type PanelUpdateResult struct {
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

// PanelUpgradeConfig configures TriggerPanelUpdate (and enables clean test injection).
type PanelUpgradeConfig struct {
	CurrentVersion   string
	ServiceName      string
	TargetBinaryPath string
	PreflightCheck   func(ctx context.Context) error
	RunUpdater       func(ctx context.Context, opts Options, targetBinaryPath string) (*Result, error)
	RestartService   func(ctx context.Context, serviceName string) error
	RestartDelay     time.Duration
}

var panelUpgradeActive atomic.Bool

// TriggerPanelUpdate validates inputs, runs pre-flight checks, verifies the
// signed release artifact via pkg/updater, and (when !DryRun) atomically swaps
// the panel binary and schedules a deferred systemd restart so the HTTP
// response can be delivered before the process restarts.
func TriggerPanelUpdate(ctx context.Context, input PanelUpdateInput, cfg PanelUpgradeConfig) (*PanelUpdateResult, error) {
	ch, err := resolveUpdateChannel(input.Channel, cfg.CurrentVersion)
	if err != nil {
		return nil, err
	}
	targetVer := strings.TrimSpace(input.TargetVersion)
	if targetVer != "" && !isSafeVersionTag(targetVer) {
		return nil, errors.New("invalid targetVersion format")
	}
	if targetVer != "" && strings.TrimSpace(cfg.CurrentVersion) != "" &&
		pkgupdater.CompareSemver(targetVer, cfg.CurrentVersion) < 0 {
		return nil, fmt.Errorf("%w: target %s is older than current %s", pkgupdater.ErrDowngradeNotAllowed, targetVer, cfg.CurrentVersion)
	}

	if !panelUpgradeActive.CompareAndSwap(false, true) {
		return nil, ErrUpgradeInProgress
	}
	releaseLock := true
	defer func() {
		if releaseLock {
			panelUpgradeActive.Store(false)
		}
	}()

	if !input.DryRun && cfg.PreflightCheck != nil {
		if err := cfg.PreflightCheck(ctx); err != nil {
			return nil, fmt.Errorf("pre-flight check failed: %w", err)
		}
	}

	serviceName := pkgupdater.FirstNonEmpty(cfg.ServiceName, DefaultServiceName)
	if !pkgupdater.IsValidServiceName(serviceName) {
		return nil, fmt.Errorf("invalid service name %q", serviceName)
	}

	targetPath := strings.TrimSpace(cfg.TargetBinaryPath)
	if targetPath == "" && !input.DryRun {
		exe, err := pkgupdater.ResolveCurrentExecutable()
		if err != nil {
			return nil, fmt.Errorf("pre-flight binary resolution failed: %w", err)
		}
		targetPath = exe
	}

	runFn := cfg.RunUpdater
	if runFn == nil {
		runFn = Run
	}

	opts := Options{
		CurrentVersion: cfg.CurrentVersion,
		Channel:        ch,
		Version:        targetVer,
		DryRun:         input.DryRun,
		AllowDowngrade: false,
		NoRestart:      true,
		ServiceName:    serviceName,
		Stdout:         io.Discard,
		Stderr:         io.Discard,
	}

	res, err := runFn(ctx, opts, targetPath)
	if err != nil {
		return nil, err
	}

	out := &PanelUpdateResult{
		CurrentVersion:    res.CurrentVersion,
		TargetVersion:     res.TargetVersion,
		Channel:           string(res.Channel),
		UpdateAvailable:   res.UpdateAvailable,
		ReleaseURL:        res.ReleaseURL,
		ArchiveName:       res.ArchiveName,
		VerifiedSignature: res.VerifiedSignature,
		VerifiedChecksum:  res.VerifiedChecksum,
		DryRun:            input.DryRun,
		Applied:           res.Applied,
	}

	if !res.UpdateAvailable && targetVer == "" {
		out.Status = "up_to_date"
		return out, nil
	}
	if input.DryRun {
		out.Status = "verified_dry_run"
		return out, nil
	}

	if res.Applied {
		restartFn := cfg.RestartService
		if restartFn == nil && runtime.GOOS == "linux" {
			restartFn = pkgupdater.DefaultRestartService
		}
		if restartFn != nil {
			delay := cfg.RestartDelay
			if delay <= 0 {
				delay = 500 * time.Millisecond
			}
			out.RestartScheduled = true
			out.Status = "restarting"
			releaseLock = false
			go func() {
				defer panelUpgradeActive.Store(false)
				time.Sleep(delay)
				restartCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = restartFn(restartCtx, serviceName)
			}()
			return out, nil
		}
		out.Status = "applied"
		return out, nil
	}

	out.Status = "checked"
	return out, nil
}

func resolveUpdateChannel(raw, currentVersion string) (Channel, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return pkgupdater.DetectChannel(currentVersion), nil
	}
	return ParseChannel(trimmed)
}

func isSafeVersionTag(raw string) bool {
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
