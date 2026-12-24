package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/app"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/ctl"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/rpc"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/status"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/updater"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
)

func main() {
	config.Load()
	log.InitCLI()

	args := os.Args[1:]
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
	}
	var flagArgs []string
	if len(args) > 1 {
		flagArgs = args[1:]
	}
	flags := parseFlags(flagArgs)

	var err error
	switch cmd {
	case "register", "r":
		err = cmdRegister(flags)
	case "start", "s":
		err = cmdStart()
	case "stop":
		err = cmdStop()
	case "restart", "rs":
		err = cmdRestart()
	case "status", "st":
		err = status.PrintWithKeyRotation(paths.DataDir())
	case "health":
		err = status.CheckHealth()
	case "run":
		err = app.StartDaemon()
	case "logs", "l":
		err = cmdLogs(flags)
	case "reset", "clean":
		err = cmdReset(flags)
	case "kill", "k":
		err = cmdKill(flags)
	case "rotate-keys", "rotate":
		err = rpc.RotateKeys(paths.DataDir())
	case "unregister", "unreg":
		err = cmdUnregister()
	case "upgrade":
		err = cmdUpgrade(flagArgs)
	case "help", "h", "--help", "-h":
		showHelp()
	default:
		showHelp()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nError: %s\n\n", err.Error())
		os.Exit(1)
	}
}

func parseFlags(args []string) map[string]string {
	flags := make(map[string]string)
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") {
			key := strings.TrimPrefix(a, "--")
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				flags[key] = args[i+1]
				i++
			} else {
				flags[key] = "true"
			}
		} else if strings.HasPrefix(a, "-") && len(a) == 2 {
			key := a[1:]
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				flags[key] = args[i+1]
				i++
			} else {
				flags[key] = "true"
			}
		}
	}
	return flags
}

func cmdRegister(flags map[string]string) error {
	token := first(flags, "token", "t")
	if token == "" {
		token = os.Getenv("AELION_TOKEN")
	}
	panelURL := first(flags, "panel-url", "u")
	if panelURL == "" {
		panelURL = os.Getenv("AELION_PANEL_URL")
	}
	force := flags["force"] == "true" || flags["f"] == "true"
	if token == "" {
		var err error
		token, err = prompt("Registration token: ")
		if err != nil {
			return err
		}
	}
	if panelURL == "" {
		var err error
		panelURL, err = prompt("Panel URL: ")
		if err != nil {
			return err
		}
	}
	if token == "" || panelURL == "" {
		return fmt.Errorf("token and --panel-url are required")
	}
	return auth.HandleRegister(token, panelURL, paths.DataDir(), force)
}

func cmdStart() error {
	st, err := ctl.StartDaemon()
	if err != nil {
		return err
	}
	if st.Running {
		fmt.Printf("Daemon started (PID %d)\n", st.PID)
		return nil
	}
	if st.ErrorOutput != "" {
		fmt.Println(st.ErrorOutput)
	}
	return fmt.Errorf("failed to start daemon")
}

func cmdStop() error {
	st, err := ctl.StopDaemon(false)
	if err != nil {
		return err
	}
	if !st.Running {
		fmt.Println("Daemon stopped.")
		return nil
	}
	return fmt.Errorf("daemon did not stop gracefully; use daemonctl kill")
}

func cmdRestart() error {
	st, err := ctl.RestartDaemon()
	if err != nil {
		return err
	}
	if st.Running {
		fmt.Printf("Daemon restarted (PID %d)\n", st.PID)
		return nil
	}
	return fmt.Errorf("failed to restart daemon")
}

func cmdLogs(flags map[string]string) error {
	lines := 50
	if v := flags["lines"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			lines = n
		}
	}
	if flags["follow"] == "true" || flags["f"] == "true" {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return ctl.FollowLogs(ctx, lines)
	}
	out, err := ctl.TailLogs(lines)
	if err != nil {
		return err
	}
	fmt.Print(out)
	return nil
}

func cmdReset(flags map[string]string) error {
	explicitCredentials := flags["credentials"] == "true"
	skipCredentials := flags["no-credentials"] == "true"
	opts := ctl.CleanupOptions{
		Servers: flags["servers"] == "true", Logs: flags["logs"] == "true",
		Credentials: explicitCredentials, Templates: flags["templates"] == "true",
		Backups: flags["backups"] == "true", Runtime: flags["runtime"] == "true", All: flags["all"] == "true",
	}
	if !opts.Servers && !opts.Logs && !opts.Credentials && !opts.Templates && !opts.Backups && !opts.Runtime && !opts.All {
		opts.Servers, opts.Logs, opts.Runtime = true, true, true
	}
	fmt.Println("The following will be deleted:")
	for _, item := range ctl.DescribeCleanup(opts) {
		fmt.Printf("  • %s\n", item)
	}
	autoYes := flags["yes"] == "true" || flags["y"] == "true"
	if !autoYes {
		if !ctl.ConfirmDanger("Proceed?") {
			fmt.Println("Cancelled.")
			return nil
		}
	}
	if !opts.All && !explicitCredentials && !skipCredentials && auth.CredentialsExist(paths.DataDir()) {
		if autoYes {
			// --yes skips the unregister prompt; pass --credentials to include it.
		} else if ctl.Confirm("Also unregister (remove credentials)?") {
			opts.Credentials = true
			fmt.Println("  • Daemon credentials (unregister)")
		}
	}
	if opts.Logs || opts.All || opts.Runtime {
		fmt.Println("Stopping daemon before reset...")
		if _, err := ctl.StopDaemon(false); err != nil {
			return err
		}
		if st, _ := ctl.GetDaemonStatus(); st.Running {
			fmt.Println("Force-stopping daemon...")
			if _, err := ctl.StopDaemon(true); err != nil {
				return err
			}
		}
		ctl.WaitForLogRelease()
	}
	log.Close()
	result := ctl.PerformCleanup(opts)
	for _, p := range result.Deleted {
		fmt.Printf("Deleted: %s\n", p)
	}
	for _, e := range result.Errors {
		fmt.Printf("Error: %s: %s\n", e.Path, e.Error)
	}
	fmt.Println("Reset complete.")
	return nil
}

func cmdUnregister() error {
	ok, err := ctl.Unregister(paths.DataDir())
	if err != nil {
		return err
	}
	if ok {
		fmt.Println("Daemon unregistered successfully.")
	} else {
		fmt.Println("Daemon is not registered.")
	}
	return nil
}

func cmdUpgrade(args []string) error {
	daemonBin := paths.DaemonBinary()
	if !filepath.IsAbs(daemonBin) {
		if exe, err := os.Executable(); err == nil {
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = resolved
			}
			daemonBin = filepath.Join(filepath.Dir(exe), updater.DaemonBinaryName(runtime.GOOS))
		}
	}

	restartFn := func(ctx context.Context, serviceName string) error {
		if !updater.IsValidServiceName(serviceName) {
			return fmt.Errorf("invalid service name %q", serviceName)
		}
		if runtime.GOOS == "linux" {
			if systemctl, err := exec.LookPath("systemctl"); err == nil {
				if exec.CommandContext(ctx, systemctl, "cat", serviceName+".service").Run() == nil {
					out, err := exec.CommandContext(ctx, systemctl, "restart", serviceName).CombinedOutput()
					if err != nil {
						return fmt.Errorf("systemctl restart %s: %w: %s", serviceName, err, strings.TrimSpace(string(out)))
					}
					return nil
				}
			}
		}
		st, err := ctl.RestartDaemon()
		if err != nil {
			return err
		}
		if !st.Running {
			return fmt.Errorf("daemon did not start after upgrade: %s", st.ErrorOutput)
		}
		return nil
	}

	healthFn := func(ctx context.Context, _ string) error {
		if auth.CredentialsExist(paths.DataDir()) {
			return admin.CheckHealth(ctx)
		}
		_, err := admin.GetStatus(ctx)
		return err
	}

	return updater.RunCLI(args, updater.CLIConfig{
		CurrentVersion:   version.Version,
		DaemonBinaryPath: daemonBin,
		RestartService:   restartFn,
		CheckHealth:      healthFn,
		Stdout:           os.Stdout,
		Stderr:           os.Stderr,
	})
}

func cmdKill(flags map[string]string) error {
	st, _ := ctl.GetDaemonStatus()
	if !st.Running {
		fmt.Println("Daemon is not running.")
		return nil
	}
	autoYes := flags["yes"] == "true" || flags["y"] == "true"
	force := flags["force"] == "true" || flags["f"] == "true"
	if !autoYes {
		prompt := fmt.Sprintf("Kill daemon (PID %d)?", st.PID)
		if force {
			prompt = fmt.Sprintf("Force kill daemon (PID %d)?", st.PID)
		}
		if !ctl.ConfirmDanger(prompt) {
			fmt.Println("Cancelled.")
			return nil
		}
	}
	_, err := ctl.StopDaemon(force)
	if err != nil {
		return err
	}
	if force {
		fmt.Println("Daemon killed.")
	} else {
		fmt.Println("Daemon stopped.")
	}
	return nil
}

func prompt(question string) (string, error) {
	fmt.Print(question)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	return strings.TrimSpace(line), err
}

func first(flags map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := flags[k]; v != "" {
			return v
		}
	}
	return ""
}

func showHelp() {
	fmt.Print(`
Aelion Daemon Control (daemonctl)

Usage:
  daemonctl <command> [options]

Commands:
  register     Register this node with the panel
  start        Start the daemon in the background
  stop         Gracefully stop the daemon (asks it to stop managed servers first)
  restart      Restart the daemon
  status       Show registration and process status
  health       Exit 0 when RPC session is connected (for Docker/scripts)
  run          Run the daemon in foreground (dev mode)
  logs         Show recent daemon logs (--follow/-f to stream)
  reset        Wipe data for testing (--credentials to unregister, --no-credentials to skip prompt)
  unregister   Remove local registration credentials
  kill         Stop the daemon, asking it to shut down managed servers first (--yes/-y to skip confirm, --force/-f to force)
  rotate-keys  Rotate authentication keys
  upgrade      Upgrade aelion-daemon and daemonctl from a signed GitHub release
  help         Show this help message

`)
}
