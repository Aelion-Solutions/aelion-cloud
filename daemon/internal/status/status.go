package status

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/ctl"
)

func formatTimestamp(iso string) string {
	if iso == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.Local().Format(time.RFC1123)
}

func connectionLabel(st *admin.RuntimeStatus, processRunning bool) string {
	if !processRunning {
		return "Process stopped"
	}
	if st == nil {
		return "Unknown (admin API unreachable)"
	}
	switch st.RpcStatus {
	case admin.RpcStatusConnected:
		return "Connected"
	case admin.RpcStatusConnecting:
		return "Connecting…"
	case admin.RpcStatusReconnecting:
		return "Reconnecting…"
	case admin.RpcStatusAuthFailed:
		if st.LastError != "" {
			return "Auth failed (" + st.LastError + ")"
		}
		return "Auth failed"
	case admin.RpcStatusShutdown:
		return "Shutting down"
	case admin.RpcStatusDisconnected:
		if st.LastError != "" {
			return "Disconnected (" + st.LastError + ")"
		}
		return "Disconnected"
	default:
		return "Unknown"
	}
}

func queryLiveStatus(ctx context.Context) *admin.RuntimeStatus {
	st, err := admin.GetStatus(ctx)
	if err != nil {
		return nil
	}
	return st
}

// PrintDaemonRuntimeStatus prints registration, process, and RPC session status.
func PrintDaemonRuntimeStatus(dataDir string) error {
	creds, _ := auth.LoadCredentials(dataDir)
	proc, _ := ctl.GetDaemonStatus()

	var live *admin.RuntimeStatus
	if proc.Running {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		live = queryLiveStatus(ctx)
		cancel()
	}

	fmt.Println()
	fmt.Println("  Daemon Status")
	fmt.Println("  ─────────────────────────────")

	if creds == nil {
		fmt.Println("  Registration: Not registered")
		fmt.Println()
		fmt.Println("  To register:")
		fmt.Println("    daemonctl register --token <TOKEN> --panel-url <URL>")
		fmt.Println()
		return nil
	}

	fmt.Printf("  Node ID:       %s\n", creds.NodeID)
	fmt.Printf("  Node Name:     %s\n", creds.NodeName)
	fmt.Printf("  Panel URL:     %s\n", creds.BackendURL)

	reachable := admin.ProbeBackendHealth(creds.BackendURL, 5*time.Second)
	if reachable {
		fmt.Println("  Panel API:     Reachable")
	} else {
		fmt.Println("  Panel API:     Unreachable")
	}

	fmt.Println()
	fmt.Println("  Process")
	if proc.Running {
		fmt.Printf("    Status:      Running (PID %d)\n", proc.PID)
		if proc.Uptime != "" {
			fmt.Printf("    Uptime:      %s\n", proc.Uptime)
		}
	} else {
		fmt.Println("    Status:      Stopped")
	}

	fmt.Println()
	fmt.Println("  RPC Session")
	fmt.Printf("    Status:      %s\n", connectionLabel(live, proc.Running))
	if live != nil && live.RpcURL != "" {
		fmt.Printf("    RPC URL:     %s\n", live.RpcURL)
	}
	if live != nil && live.RpcStatus == admin.RpcStatusConnected && live.ConnectedAt != "" {
		fmt.Printf("    Since:       %s\n", formatTimestamp(live.ConnectedAt))
	}
	if live != nil && live.LastError != "" && live.RpcStatus != admin.RpcStatusConnected {
		fmt.Printf("    Last error:  %s\n", live.LastError)
	}
	if live != nil && live.LastDisconnectAt != "" && live.RpcStatus != admin.RpcStatusConnected {
		fmt.Printf("    Last disconnect: %s\n", formatTimestamp(live.LastDisconnectAt))
	}
	fmt.Println()
	return nil
}

var errNeedsRoot = errors.New("the daemon runs as a system service, run this command with sudo")

const systemdUnit = "/etc/systemd/system/aelion-daemon.service"

// needsRoot tells a missing sudo from a missing registration: other users look
// in their own data directory and would report the service as not registered.
func needsRoot(euid int, registered bool, unit string) bool {
	if euid <= 0 || registered {
		return false
	}
	_, err := os.Stat(unit)
	return err == nil
}

// PrintWithKeyRotation prints runtime status plus key rotation info.
func PrintWithKeyRotation(dataDir string) error {
	if needsRoot(os.Geteuid(), auth.CredentialsExist(dataDir), systemdUnit) {
		return errNeedsRoot
	}
	if err := PrintDaemonRuntimeStatus(dataDir); err != nil {
		return err
	}
	creds, err := auth.LoadCredentials(dataDir)
	if err != nil || creds == nil {
		return nil
	}
	fmt.Println("  Key Rotation")
	if auth.KeysNeedRotation(creds) {
		fmt.Printf("    Due:         %s (OVERDUE)\n", creds.KeyRotationDue)
		fmt.Println()
		fmt.Println("  Run: aelion-daemon rotate-keys")
	} else {
		due, _ := time.Parse(time.RFC3339, creds.KeyRotationDue)
		days := int(time.Until(due).Hours() / 24)
		fmt.Printf("    Due:         %s (%d days)\n", creds.KeyRotationDue, days)
	}
	fmt.Println()
	return nil
}

// CheckHealth exits successfully only when the running daemon reports RPC connected.
func CheckHealth() error {
	proc, _ := ctl.GetDaemonStatus()
	if !proc.Running {
		if needsRoot(os.Geteuid(), false, systemdUnit) {
			return errNeedsRoot
		}
		return fmt.Errorf("daemon process is not running")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return admin.CheckHealth(ctx)
}
