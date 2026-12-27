package updater

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(val string) error {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		*s = append(*s, trimmed)
	}
	return nil
}

// CLIFlags holds parsed standard flags for panel and daemon upgrade subcommands.
type CLIFlags struct {
	Repo                string
	Channel             Channel
	Version             string
	CheckOnly           bool
	DryRun              bool
	AllowUnsigned       bool
	NoRestart           bool
	CompleteRestart     bool
	Delay               time.Duration
	RollbackTargets     []string
	HealthURL           string
	HealthTLSServerName string
	ServiceName         string
	PublicKeyBase64     string
}

// CLIParseConfig customizes help text and default values for ParseCLIFlags.
type CLIParseConfig struct {
	UsageHeader                string
	CurrentVersion             string
	DefaultServiceName         string
	DefaultHealthURL           string
	DefaultHealthTLSServerName string
	HealthURLHelp              string
	CheckHelp                  string
	DryRunHelp                 string
	NoRestartHelp              string
	Stderr                     io.Writer
}

// CLIRunConfig drives ExecuteCLI for both panel and daemon upgrade commands.
type CLIRunConfig struct {
	Parse          CLIParseConfig
	Subject        string
	RestartHint    string
	Stdout         io.Writer
	RestartService func(ctx context.Context, serviceName string) error
	CheckHealth    func(ctx context.Context, healthURL string) error
	Restorecon     func(path string) error
	Run            func(ctx context.Context, opts Options) (res *Result, backupSummary string, err error)
}

// ParseCLIFlags parses standard `upgrade` CLI flags. Returns (nil, nil) when --help is requested.
func ParseCLIFlags(args []string, cfg CLIParseConfig) (*CLIFlags, error) {
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.SetOutput(stderr)

	defaultChannel := string(DetectChannel(cfg.CurrentVersion))
	channelFlag := fs.String("channel", defaultChannel, "Release channel: stable, rc, or nightly")
	versionFlag := fs.String("version", "", "Upgrade to a specific release tag (e.g. v0.8.0)")
	checkFlag := fs.Bool("check", false, FirstNonEmpty(cfg.CheckHelp, "Check for available updates without modifying binaries"))
	allowUnsigned := fs.Bool("allow-unsigned", false, "Allow upgrade without verifying Ed25519 signature (SHA256 is still verified)")
	noRestart := fs.Bool("no-restart", false, FirstNonEmpty(cfg.NoRestartHelp, "Replace binary without restarting the service or running health checks"))
	healthURL := fs.String("health-url", cfg.DefaultHealthURL, FirstNonEmpty(cfg.HealthURLHelp, "Health check URL to poll after restart"))
	healthTLSServerName := fs.String("health-tls-server-name", cfg.DefaultHealthTLSServerName, "Expected TLS server name (SNI) when polling a loopback HTTPS health URL")
	completeRestart := fs.Bool("complete-restart", false, "Restart service, verify health, and roll back .bak binaries on failure")
	delayFlag := fs.Duration("delay", 0, "Optional delay before restarting when --complete-restart is set")
	var rollbackTargets stringSliceFlag
	fs.Var(&rollbackTargets, "rollback-target", "Binary path whose .bak sibling should be restored if --complete-restart fails (repeatable)")
	dryRun := fs.Bool("dry-run", false, FirstNonEmpty(cfg.DryRunHelp, "Download and verify signature + checksum without replacing binaries"))
	pubKeyFlag := fs.String("public-key", "", "Override Ed25519 release public key (base64 or PEM)")
	serviceFlag := fs.String("service", cfg.DefaultServiceName, "Systemd service name to restart")
	repoFlag := fs.String("repo", DefaultRepo, "GitHub repository (owner/repo)")

	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, cfg.UsageHeader)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil, nil
		}
		return nil, err
	}

	ch, err := ParseChannel(*channelFlag)
	if err != nil {
		return nil, err
	}

	return &CLIFlags{
		Repo:                *repoFlag,
		Channel:             ch,
		Version:             strings.TrimSpace(*versionFlag),
		CheckOnly:           *checkFlag,
		DryRun:              *dryRun,
		AllowUnsigned:       *allowUnsigned,
		NoRestart:           *noRestart,
		CompleteRestart:     *completeRestart,
		Delay:               *delayFlag,
		RollbackTargets:     []string(rollbackTargets),
		HealthURL:           strings.TrimSpace(*healthURL),
		HealthTLSServerName: strings.TrimSpace(*healthTLSServerName),
		ServiceName:         strings.TrimSpace(*serviceFlag),
		PublicKeyBase64:     strings.TrimSpace(*pubKeyFlag),
	}, nil
}

// ExecuteCLI parses args, builds shared Options, invokes cfg.Run, and prints the summary.
func ExecuteCLI(ctx context.Context, args []string, cfg CLIRunConfig) error {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := cfg.Parse.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	cfg.Parse.Stderr = stderr

	flags, err := ParseCLIFlags(args, cfg.Parse)
	if err != nil || flags == nil {
		return err
	}

	if flags.CompleteRestart {
		targets := make([]RollbackTarget, 0, len(flags.RollbackTargets))
		for _, targetPath := range flags.RollbackTargets {
			targets = append(targets, RollbackTarget{TargetPath: targetPath})
		}
		var checkHealth func(context.Context, string) error
		if flags.HealthURL == "" && cfg.CheckHealth != nil {
			checkHealth = cfg.CheckHealth
		}
		if err := CompleteRestart(ctx, CompleteRestartOptions{
			Delay:               flags.Delay,
			ServiceName:         flags.ServiceName,
			Targets:             targets,
			HealthURL:           flags.HealthURL,
			HealthTLSServerName: flags.HealthTLSServerName,
			Restorecon:          cfg.Restorecon,
			RestartService:      cfg.RestartService,
			CheckHealth:         checkHealth,
		}); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "Restarted %s (%s) and verified health.\n", cfg.Subject, flags.ServiceName)
		return nil
	}

	opts := Options{
		Repo:                flags.Repo,
		CurrentVersion:      cfg.Parse.CurrentVersion,
		Channel:             flags.Channel,
		Version:             flags.Version,
		CheckOnly:           flags.CheckOnly,
		DryRun:              flags.DryRun,
		AllowUnsigned:       flags.AllowUnsigned,
		NoRestart:           flags.NoRestart,
		HealthURL:           flags.HealthURL,
		HealthTLSServerName: flags.HealthTLSServerName,
		ServiceName:         flags.ServiceName,
		PublicKeyBase64:     flags.PublicKeyBase64,
		Stdout:              stdout,
		Stderr:              stderr,
	}

	res, backupSummary, err := cfg.Run(ctx, opts)
	if err != nil {
		return err
	}
	PrintCLIResult(stdout, cfg.Subject, res, flags, backupSummary, cfg.RestartHint)
	return nil
}

// PrintCLIResult writes standard human-readable output after Run succeeds.
func PrintCLIResult(stdout io.Writer, subject string, res *Result, flags *CLIFlags, backupSummary, restartHint string) {
	if stdout == nil {
		stdout = os.Stdout
	}
	switch {
	case res.UpdateAvailable && flags.CheckOnly:
		_, _ = fmt.Fprintf(stdout, "Update available (%s channel): %s -> %s\nRelease: %s\n",
			res.Channel, res.CurrentVersion, res.TargetVersion, res.ReleaseURL)
	case flags.CheckOnly:
		_, _ = fmt.Fprintf(stdout, "Up to date (%s channel): current=%s latest=%s\n",
			res.Channel, res.CurrentVersion, res.TargetVersion)
	case res.DryRun:
		_, _ = fmt.Fprintf(stdout, "Dry run succeeded: verified %s (signature=%v, sha256=%v); no changes made.\n",
			res.ArchiveName, res.VerifiedSignature, res.VerifiedChecksum)
	case flags.NoRestart || res.RestartSkipped:
		_, _ = fmt.Fprintf(stdout, "Upgraded %s to %s (%s). %s\n",
			subject, res.TargetVersion, backupSummary, restartHint)
	default:
		_, _ = fmt.Fprintf(stdout, "Successfully upgraded %s to %s (%s; health check passed).\n",
			subject, res.TargetVersion, backupSummary)
	}
}
