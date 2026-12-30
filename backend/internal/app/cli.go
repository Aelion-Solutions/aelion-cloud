package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/osservice"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
	"github.com/kardianos/service"
)

type panelProgram struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan error
	// failed receives an error that ends Run without a stop request.
	failed func(error)
}

func (p *panelProgram) Start(_ service.Service) error {
	p.ctx, p.cancel = context.WithCancel(context.Background())
	p.done = make(chan error, 1)
	go func() {
		err := Run(p.ctx)
		p.done <- err
		if err != nil && p.ctx.Err() == nil && p.failed != nil {
			p.failed(err)
		}
	}()
	return nil
}

func (p *panelProgram) Stop(_ service.Service) error {
	if p.cancel != nil {
		p.cancel()
	}
	if p.done == nil {
		return nil
	}
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	select {
	case err := <-p.done:
		if err != nil && !errorsIsCanceled(err) {
			return err
		}
		return nil
	case <-timer.C:
		return nil
	}
}

func errorsIsCanceled(err error) bool {
	return err != nil && (err == context.Canceled || strings.Contains(err.Error(), "context canceled"))
}

// Main is the process entrypoint for aelion-panel and the aelion-backend alias.
func Main(binaryName string) {
	args, noUI := peelNoUI(os.Args[1:])
	if noUI {
		_ = os.Setenv("SERVE_UI", "false")
	}

	if handleInfoCommand(binaryName, args, os.Stdout) {
		return
	}

	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
	}

	svcCfg := osservice.PanelConfig(binaryName)

	switch cmd {
	case "install":
		_ = os.Setenv("AELION_SYSTEM", "1")
		if err := appdir.Ensure(); err != nil {
			fatal("install: create data dirs: %v", err)
		}
		if err := osservice.Install(svcCfg); err != nil {
			fatal("install: %v", err)
		}
		fmt.Println("Service installed. Start it with your OS service manager, or run this binary in the foreground.")
		return
	case "uninstall":
		if err := osservice.Uninstall(svcCfg); err != nil {
			fatal("uninstall: %v", err)
		}
		fmt.Println("Service uninstalled.")
		return
	case "service":
		_ = os.Setenv("AELION_SYSTEM", "1")
		if err := osservice.Run(svcCfg, &panelProgram{
			// The service manager only waits for a stop signal, so exit here.
			// Once logging is set up, slog also reaches the log file. A Windows
			// service has no stderr.
			failed: func(err error) {
				slog.Error("Panel stopped", "error", err)
				fatal("%v", err)
			},
		}); err != nil {
			fatal("%v", err)
		}
		return
	case "reset-password":
		if runtime.GOOS == "windows" {
			_ = os.Setenv("AELION_SYSTEM", "1")
		}
		if err := runResetPassword(args[1:], os.Stdout); err != nil {
			fatal("reset-password: %v", err)
		}
		return
	case "check-services":
		if err := runCheckServices(os.Stdout); err != nil {
			fatal("%v", err)
		}
		return
	case "upgrade":
		if err := updater.RunCLI(binaryName, args[1:], project.ResolvedVersion(), os.Stdout, os.Stderr); err != nil {
			fatal("upgrade: %v", err)
		}
		return
	}

	if err := Run(context.Background()); err != nil {
		fatal("%v", err)
	}
}

func peelNoUI(args []string) (rest []string, noUI bool) {
	rest = make([]string, 0, len(args))
	for _, a := range args {
		if a == "--no-ui" {
			noUI = true
			continue
		}
		rest = append(rest, a)
	}
	return rest, noUI
}

func handleInfoCommand(binaryName string, args []string, out io.Writer) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "help", "--help", "-h":
		printPanelHelpTo(out, binaryName)
		return true
	case "version", "--version", "-v":
		_, _ = fmt.Fprintf(out, "%s %s\n", binaryName, project.ResolvedVersion())
		return true
	default:
		return false
	}
}

func printPanelHelpTo(out io.Writer, name string) {
	_, _ = fmt.Fprintf(out, `
  Aelion Cloud Panel

  Usage:
    %s                 Start the panel in the foreground (console logs)
    %s --no-ui         API-only (no embedded dashboard)
    %s install         Install as an OS service (systemd / Windows SCM)
    %s uninstall       Remove the OS service
    %s reset-password <user>
                       Set a new random password when a login is lost
    %s check-services  Test DATABASE_URL and REDIS_URL from the environment
    %s upgrade         Upgrade panel binary from a signed GitHub release
    %s --version       Print panel version and exit

  Linux production is a systemd service (aelion-panel install).
  Data, logs, and a starter env file follow the host conventions
  unless AELION_DATA_DIR is set (then <dir>/{.env,data,logs}):
    Linux service:  /etc/aelion/panel.env
                    /var/lib/aelion/panel
                    /var/log/aelion/panel
                    binary: /opt/aelion/bin/aelion-panel
    Linux console:  XDG (~/.config, ~/.local/share, ~/.local/state)/aelion/panel
    Windows service: %%ProgramData%%\Aelion\panel
    Windows console: %%LOCALAPPDATA%%\Aelion\panel
                     binary: %%ProgramFiles%%\Aelion\aelion-panel.exe
  go run / yarn dev:backend keep repo-relative ./data and ./logs.

  The panel serves UI, REST /api, and Connect-RPC /rpc (including DaemonService)
  on PORT (dev default 8080, production 80). When TLS_CERT/TLS_KEY are set,
  HTTPS_PORT (443) terminates TLS and PORT redirects to HTTPS.

`, name, name, name, name, name, name, name, name)
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "fatal: "+format+"\n", args...)
	os.Exit(1)
}
