// Package updater wraps github.com/Aelion-Solutions/aelion-cloud/pkg/updater
// for atomic upgrades of aelion-daemon and daemonctl.
package updater

import (
	"context"
	"path/filepath"
	"runtime"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

const DefaultServiceName = "aelion-daemon"

// Channel identifies a release track.
type Channel = pkgupdater.Channel

// Options aliases the shared updater options.
type Options = pkgupdater.Options

// Result aliases the shared updater result.
type Result = pkgupdater.Result

// IsValidServiceName reports whether name is a safe systemd unit name.
func IsValidServiceName(name string) bool { return pkgupdater.IsValidServiceName(name) }

// DaemonArchiveName returns the expected release archive filename for aelion-daemon.
func DaemonArchiveName(tag, goos, goarch string) string {
	return pkgupdater.ArchiveName("aelion-daemon", tag, goos, goarch)
}

// DaemonBinaryName returns the daemon binary filename inside a daemon release archive.
func DaemonBinaryName(goos string) string {
	return pkgupdater.BinaryName("aelion-daemon", goos)
}

// CtlBinaryName returns the daemonctl binary filename inside a daemon release archive.
func CtlBinaryName(goos string) string {
	return pkgupdater.BinaryName("daemonctl", goos)
}

// Run executes a check, dry-run, or full signed upgrade of aelion-daemon and daemonctl.
func Run(ctx context.Context, opts Options, daemonBinaryPath, ctlBinaryPath string) (*Result, error) {
	goos := pkgupdater.FirstNonEmpty(opts.GOOS, runtime.GOOS)
	daemonName := DaemonBinaryName(goos)
	ctlName := CtlBinaryName(goos)

	opts.UserAgent = "aelion-daemon-updater"
	opts.TempDirPrefix = "aelion-daemon-upgrade-*"
	opts.ServiceName = pkgupdater.FirstNonEmpty(opts.ServiceName, DefaultServiceName)
	opts.GOOS = goos
	opts.ArchiveNameFunc = DaemonArchiveName
	opts.WantedBinaries = []string{daemonName, ctlName}
	opts.ResolveTargets = func(_ string) ([]pkgupdater.BinarySpec, error) {
		ctlTarget := ctlBinaryPath
		if ctlTarget == "" {
			exe, err := pkgupdater.ResolveCurrentExecutable()
			if err != nil {
				return nil, err
			}
			ctlTarget = exe
		}
		daemonTarget := daemonBinaryPath
		if daemonTarget == "" {
			daemonTarget = filepath.Join(filepath.Dir(ctlTarget), daemonName)
		}
		return []pkgupdater.BinarySpec{
			{ArchiveName: daemonName, TargetPath: daemonTarget},
			{ArchiveName: ctlName, TargetPath: ctlTarget},
		}, nil
	}
	return pkgupdater.Run(ctx, opts)
}
