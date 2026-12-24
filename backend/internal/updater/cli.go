package updater

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

// RunCLI parses `aelion-panel upgrade [flags]` and executes the updater.
func RunCLI(binaryName string, args []string, currentVersion string, stdout, stderr io.Writer) error {
	return pkgupdater.ExecuteCLI(context.Background(), args, pkgupdater.CLIRunConfig{
		Parse: pkgupdater.CLIParseConfig{
			UsageHeader:        fmt.Sprintf("\nUsage:\n  %s upgrade [flags]\n\nFlags:\n", binaryName),
			CurrentVersion:     currentVersion,
			DefaultServiceName: DefaultServiceName,
			DefaultHealthURL:   defaultPanelHealthURL(),
			HealthURLHelp:      "Health check URL to poll after restart",
			CheckHelp:          "Check for available updates without modifying the binary",
			DryRunHelp:         "Download and verify signature + checksum without replacing the binary",
			NoRestartHelp:      "Replace binary without restarting the systemd service or running health checks",
			Stderr:             stderr,
		},
		Subject:     binaryName,
		RestartHint: "Restart the service manually to activate.",
		Stdout:      stdout,
		Run: func(ctx context.Context, opts Options) (*Result, string, error) {
			res, err := Run(ctx, opts, "")
			if err != nil {
				return nil, "", err
			}
			binKey := PanelBinaryName(pkgupdater.FirstNonEmpty(opts.GOOS, runtime.GOOS))
			return res, "backup: " + res.BackupPaths[binKey], nil
		},
	})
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
