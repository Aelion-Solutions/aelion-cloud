// Package updater wraps github.com/Aelion-Solutions/aelion-cloud/pkg/updater
// for aelion-panel release checks and self-upgrades.
package updater

import (
	"context"
	"runtime"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

const (
	DefaultServiceName = "aelion-panel"

	ChannelStable  = pkgupdater.ChannelStable
	ChannelRC      = pkgupdater.ChannelRC
	ChannelNightly = pkgupdater.ChannelNightly
)

// Channel identifies a release track.
type Channel = pkgupdater.Channel

// Release is the subset of the GitHub Releases API payload used by the updater.
type Release = pkgupdater.Release

// Options aliases the shared updater options.
type Options = pkgupdater.Options

// Result aliases the shared updater result.
type Result = pkgupdater.Result

// ParseChannel validates and normalizes a release channel name.
func ParseChannel(raw string) (Channel, error) { return pkgupdater.ParseChannel(raw) }

// PanelArchiveName returns the expected release archive filename for aelion-panel.
func PanelArchiveName(tag, goos, goarch string) string {
	return pkgupdater.ArchiveName("aelion-panel", tag, goos, goarch)
}

// PanelBinaryName returns the expected binary filename inside a panel archive.
func PanelBinaryName(goos string) string {
	return pkgupdater.BinaryName("aelion-panel", goos)
}

// Run executes a check, dry-run, or full signed upgrade of aelion-panel.
func Run(ctx context.Context, opts Options, targetBinaryPath string) (*Result, error) {
	goos := pkgupdater.FirstNonEmpty(opts.GOOS, runtime.GOOS)
	binName := PanelBinaryName(goos)

	opts.UserAgent = "aelion-panel-updater"
	opts.TempDirPrefix = "aelion-panel-upgrade-*"
	opts.ServiceName = pkgupdater.FirstNonEmpty(opts.ServiceName, DefaultServiceName)
	opts.GOOS = goos
	opts.ArchiveNameFunc = PanelArchiveName
	opts.WantedBinaries = []string{binName}
	if opts.HealthURL == "" {
		opts.CheckHealth = nil
	}
	opts.ResolveTargets = func(targetOS string) ([]pkgupdater.BinarySpec, error) {
		targetPath := targetBinaryPath
		if targetPath == "" {
			exe, err := pkgupdater.ResolveCurrentExecutable()
			if err != nil {
				return nil, err
			}
			targetPath = exe
		}
		return []pkgupdater.BinarySpec{
			{ArchiveName: PanelBinaryName(targetOS), TargetPath: targetPath},
		}, nil
	}
	return pkgupdater.Run(ctx, opts)
}
