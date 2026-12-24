package updater

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// RunCLI parses `aelion-panel upgrade [flags]` and executes the updater.
func RunCLI(binaryName string, args []string, currentVersion string, stdout, stderr io.Writer) error {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.SetOutput(stderr)

	defaultChannel := string(DetectChannel(currentVersion))
	channelFlag := fs.String("channel", defaultChannel, "Release channel: stable, rc, or nightly")
	versionFlag := fs.String("version", "", "Upgrade to a specific release tag (e.g. v0.8.0)")
	checkFlag := fs.Bool("check", false, "Check for available updates without modifying the binary")
	allowUnsigned := fs.Bool("allow-unsigned", false, "Allow upgrade without verifying Ed25519 signature (SHA256 is still verified)")
	noRestart := fs.Bool("no-restart", false, "Replace binary without restarting the systemd service or running health checks")
	healthURL := fs.String("health-url", defaultPanelHealthURL(), "Health check URL to poll after restart")
	dryRun := fs.Bool("dry-run", false, "Download and verify signature + checksum without replacing the binary")
	pubKeyFlag := fs.String("public-key", "", "Override Ed25519 release public key (base64 or PEM)")
	serviceFlag := fs.String("service", DefaultServiceName, "Systemd service name to restart")
	repoFlag := fs.String("repo", DefaultRepo, "GitHub repository (owner/repo)")

	fs.Usage = func() {
		_, _ = fmt.Fprintf(stderr, `
Usage:
  %s upgrade [flags]

Flags:
`, binaryName)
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
		Repo:            *repoFlag,
		CurrentVersion:  currentVersion,
		Channel:         ch,
		Version:         strings.TrimSpace(*versionFlag),
		CheckOnly:       *checkFlag,
		DryRun:          *dryRun,
		AllowUnsigned:   *allowUnsigned,
		NoRestart:       *noRestart,
		HealthURL:       strings.TrimSpace(*healthURL),
		ServiceName:     strings.TrimSpace(*serviceFlag),
		PublicKeyBase64: strings.TrimSpace(*pubKeyFlag),
		Stdout:          stdout,
		Stderr:          stderr,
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
		_, _ = fmt.Fprintf(stdout, "Upgraded %s to %s (backup: %s). Restart the service manually to activate.\n",
			binaryName, res.TargetVersion, res.BackupPath)
	default:
		_, _ = fmt.Fprintf(stdout, "Successfully upgraded %s to %s (backup: %s, health check passed).\n",
			binaryName, res.TargetVersion, res.BackupPath)
	}
	return nil
}

func defaultPanelHealthURL() string {
	if v := strings.TrimSpace(os.Getenv("AELION_HEALTH_URL")); v != "" {
		return v
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port != "" && port != "80" {
		return "http://127.0.0.1:" + port + "/api/health"
	}
	return "http://127.0.0.1/api/health"
}
