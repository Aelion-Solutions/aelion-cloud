package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/app"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/ctl"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/osservice"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/rpc"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/status"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
	"github.com/kardianos/service"
)

var daemonServiceStartFn = app.StartDaemonContext

type daemonProgram struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan error
	// failed receives an error that ends the daemon without a stop request.
	failed func(error)
}

func (p *daemonProgram) Start(_ service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	p.mu.Lock()
	p.cancel = cancel
	p.done = done
	p.mu.Unlock()
	go func() {
		err := daemonServiceStartFn(ctx)
		done <- err
		if err != nil && ctx.Err() == nil && p.failed != nil {
			p.failed(err)
		}
	}()
	return nil
}

func (p *daemonProgram) Stop(_ service.Service) error {
	p.mu.Lock()
	cancel := p.cancel
	done := p.done
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	app.RequestShutdown()
	if done == nil {
		return nil
	}
	timer := time.NewTimer(90 * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return nil
	}
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "service", "install":
			_ = os.Setenv("AELION_SYSTEM", "1")
		}
	}
	config.Load()
	log.Init()

	args := os.Args[1:]
	cmd := "start"
	if len(args) > 0 {
		cmd = args[0]
	}

	dataDir := paths.DataDir()
	var err error

	switch cmd {
	case "register":
		token, panelURL, force := parseRegisterFlags(args[1:])
		if token == "" {
			fatal("Error: --token is required")
		}
		if panelURL == "" {
			fatal("Error: --panel-url is required")
		}
		err = auth.HandleRegister(token, panelURL, dataDir, force)
	case "status":
		err = status.PrintWithKeyRotation(dataDir)
	case "unregister":
		var ok bool
		ok, err = ctl.Unregister(dataDir)
		if err == nil {
			fmt.Println()
			if ok {
				fmt.Println("  Daemon unregistered successfully.")
			} else {
				fmt.Println("  Daemon is not registered.")
			}
			fmt.Println()
		}
	case "rotate-keys":
		err = rpc.RotateKeys(dataDir)
	case "install":
		if err = paths.EnsureLayout(); err == nil {
			err = osservice.Install(osservice.DaemonConfig())
		}
		if err == nil {
			fmt.Println("Service installed.")
		}
	case "uninstall":
		err = osservice.Uninstall(osservice.DaemonConfig())
		if err == nil {
			fmt.Println("Service uninstalled.")
		}
	case "service":
		err = osservice.Run(osservice.DaemonConfig(), &daemonProgram{
			// The service manager only waits for a stop signal, so exit here.
			// The log also reaches the log file, a Windows service has no stderr.
			failed: func(err error) {
				log.Error("Daemon stopped", "error", err)
				fatal("Error: " + err.Error())
			},
		})
	case "help", "--help", "-h":
		printHelp()
		os.Exit(0)
	case "version", "--version", "-v":
		fmt.Printf("aelion-daemon %s\n", version.Resolved())
		os.Exit(0)
	case "start":
		err = app.StartDaemon()
	default:
		fmt.Printf("Unknown command: %s\n", cmd)
		printHelp()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "\n  Error: %s\n\n", err.Error())
		os.Exit(1)
	}
}

func parseRegisterFlags(args []string) (token, panelURL string, force bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--token", "-t":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				token = args[i]
			}
		case "--panel-url", "-u":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				panelURL = args[i]
			}
		case "--force", "-f":
			force = true
		}
	}
	if token == "" {
		token = os.Getenv("AELION_TOKEN")
	}
	if panelURL == "" {
		panelURL = os.Getenv("AELION_PANEL_URL")
	}
	return token, panelURL, force
}

func printHelp() {
	fmt.Print(`
  Aelion Cloud Daemon (AEmon)

  Usage:
    aelion-daemon                Start daemon in the foreground (must be registered)
    aelion-daemon register       Register with the panel
    aelion-daemon status         Show registration status
    aelion-daemon rotate-keys    Rotate authentication keys
    aelion-daemon unregister     Remove registration
    aelion-daemon install        Install as an OS service
    aelion-daemon uninstall      Remove the OS service

  Linux production is a systemd service (aelion-daemon install).
  Data and logs follow the host conventions unless AELION_DATA_DIR is set:
    Linux service:  /etc/aelion/daemon.env
                    /var/lib/aelion  (daemon/, servers/)
                    /var/log/aelion/daemon
                    binary: /opt/aelion/bin/aelion-daemon
    Linux console:  XDG (~/.config/aelion/daemon, ~/.local/share/aelion)
    Windows service: %ProgramData%\Aelion
    Windows console: %LOCALAPPDATA%\Aelion
                     binary: %ProgramFiles%\Aelion\aelion-daemon.exe

  Register options:
    --token, -t <TOKEN>          Registration token from the panel
    --panel-url, -u <URL>        Panel origin (same host as the dashboard)

`)
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
