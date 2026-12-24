package updater

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// CLIConfig supplies host defaults when invoking `daemonctl upgrade`.
type CLIConfig struct {
	CurrentVersion   string
	DaemonBinaryPath string
	RestartService   func(ctx context.Context, serviceName string) error
	CheckHealth      func(ctx context.Context, healthURL string) error
	Stdout           io.Writer
	Stderr           io.Writer
}

// RunCLI parses `daemonctl upgrade [flags]` and executes the daemon upgrader.
func RunCLI(args []string, cfg CLIConfig) error {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.SetOutput(stderr)

	defaultChannel := string(DetectChannel(cfg.CurrentVersion))
	channelFlag := fs.String("channel", defaultChannel, "Release channel: stable, rc, or nightly")
	versionFlag := fs.String("version", "", "Upgrade to a specific release tag (e.g. v0.8.0)")
	checkFlag := fs.Bool("check", false, "Check for available updates without modifying binaries")
	allowUnsigned := fs.Bool("allow-unsigned", false, "Allow upgrade without verifying Ed25519 signature (SHA256 is still verified)")
	noRestart := fs.Bool("no-restart", false, "Replace binaries without restarting aelion-daemon or running health checks")
	healthURL := fs.String("health-url", "", "Optional HTTP health URL to poll after restart (defaults to daemon admin health check)")
	dryRun := fs.Bool("dry-run", false, "Download and verify signature + checksum without replacing binaries")
	pubKeyFlag := fs.String("public-key", "", "Override Ed25519 release public key (base64 or PEM)")
	serviceFlag := fs.String("service", DefaultServiceName, "Systemd service name to restart")
	repoFlag := fs.String("repo", DefaultRepo, "GitHub repository (owner/repo)")

	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, `
Usage:
  daemonctl upgrade [flags]

Upgrades both aelion-daemon and daemonctl from the signed aelion-daemon release archive.

Flags:
`)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	ch, err := ParseChannel(*channelFlag)
	if err != nil {
		return err
	}

	opts := Options{
		Repo:             *repoFlag,
		CurrentVersion:   cfg.CurrentVersion,
		Channel:          ch,
		Version:          strings.TrimSpace(*versionFlag),
		CheckOnly:        *checkFlag,
		DryRun:           *dryRun,
		AllowUnsigned:    *allowUnsigned,
		NoRestart:        *noRestart,
		HealthURL:        strings.TrimSpace(*healthURL),
		ServiceName:      strings.TrimSpace(*serviceFlag),
		PublicKeyBase64:  strings.TrimSpace(*pubKeyFlag),
		DaemonBinaryPath: cfg.DaemonBinaryPath,
		RestartService:   cfg.RestartService,
		Stdout:           stdout,
		Stderr:           stderr,
	}
	if opts.HealthURL == "" && cfg.CheckHealth != nil {
		opts.CheckHealth = cfg.CheckHealth
	}

	res, err := Run(context.Background(), opts)
	if err != nil {
		return err
	}

	switch {
	case res.UpdateAvailable && opts.CheckOnly:
		_, _ = fmt.Fprintf(stdout, "Update available (%s channel): %s -> %s\nRelease: %s\n",
			res.Channel, res.CurrentVersion, res.TargetVersion, res.ReleaseURL)
	case opts.CheckOnly:
		_, _ = fmt.Fprintf(stdout, "Up to date (%s channel): current=%s latest=%s\n",
			res.Channel, res.CurrentVersion, res.TargetVersion)
	case res.DryRun:
		_, _ = fmt.Fprintf(stdout, "Dry run succeeded: verified %s (signature=%v, sha256=%v); no changes made.\n",
			res.ArchiveName, res.VerifiedSignature, res.VerifiedChecksum)
	case opts.NoRestart:
		_, _ = fmt.Fprintf(stdout, "Upgraded aelion-daemon and daemonctl to %s (backups: %s, %s). Restart the daemon manually to activate.\n",
			res.TargetVersion, res.DaemonBackupPath, res.CtlBackupPath)
	default:
		_, _ = fmt.Fprintf(stdout, "Successfully upgraded aelion-daemon and daemonctl to %s (backups: %s, %s; health check passed).\n",
			res.TargetVersion, res.DaemonBackupPath, res.CtlBackupPath)
	}
	return nil
}
