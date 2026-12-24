package updater

import (
	"context"
	"fmt"
	"io"
	"runtime"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

// CLIConfig supplies host defaults when invoking `daemonctl upgrade`.
type CLIConfig struct {
	CurrentVersion   string
	DaemonBinaryPath string
	CtlBinaryPath    string
	RestartService   func(ctx context.Context, serviceName string) error
	CheckHealth      func(ctx context.Context, healthURL string) error
	Stdout           io.Writer
	Stderr           io.Writer
}

// RunCLI parses `daemonctl upgrade [flags]` and executes the daemon upgrader.
func RunCLI(args []string, cfg CLIConfig) error {
	return pkgupdater.ExecuteCLI(context.Background(), args, pkgupdater.CLIRunConfig{
		Parse: pkgupdater.CLIParseConfig{
			UsageHeader:        "\nUsage:\n  daemonctl upgrade [flags]\n\nUpgrades both aelion-daemon and daemonctl from the signed aelion-daemon release archive.\n\nFlags:\n",
			CurrentVersion:     cfg.CurrentVersion,
			DefaultServiceName: DefaultServiceName,
			HealthURLHelp:      "Optional HTTP health URL to poll after restart (defaults to daemon admin health check)",
			CheckHelp:          "Check for available updates without modifying binaries",
			DryRunHelp:         "Download and verify signature + checksum without replacing binaries",
			NoRestartHelp:      "Replace binaries without restarting aelion-daemon or running health checks",
			Stderr:             cfg.Stderr,
		},
		Subject:     "aelion-daemon and daemonctl",
		RestartHint: "Restart the daemon manually to activate.",
		Stdout:      cfg.Stdout,
		Run: func(ctx context.Context, opts Options) (*Result, string, error) {
			opts.RestartService = cfg.RestartService
			if opts.HealthURL == "" && cfg.CheckHealth != nil {
				opts.CheckHealth = cfg.CheckHealth
			}
			res, err := Run(ctx, opts, cfg.DaemonBinaryPath, cfg.CtlBinaryPath)
			if err != nil {
				return nil, "", err
			}
			goos := pkgupdater.FirstNonEmpty(opts.GOOS, runtime.GOOS)
			summary := fmt.Sprintf("backups: %s, %s",
				res.BackupPaths[DaemonBinaryName(goos)],
				res.BackupPaths[CtlBinaryName(goos)],
			)
			return res, summary, nil
		},
	})
}
