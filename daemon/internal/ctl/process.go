package ctl

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

type ProcessStatus struct {
	Running     bool
	PID         int
	Uptime      string
	StartedAt   string
	Command     string
	ErrorOutput string
}

type pidRecord struct {
	PID       int    `json:"pid"`
	StartedAt string `json:"startedAt"`
	CreatedAt string `json:"createdAt"`
	Command   string `json:"command"`
}

func pidFilePath() string {
	return filepath.Join(paths.DataDir(), "daemon.pid")
}

func logFilePath() (string, error) {
	return paths.JoinUnder(filepath.Clean(paths.LogsDir()), "daemon.log")
}

func errorLogPath() (string, error) {
	return paths.JoinUnder(filepath.Clean(paths.LogsDir()), "daemon-error.log")
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return processAliveOS(pid)
}

func readPIDFile() (*pidRecord, error) {
	data, err := os.ReadFile(pidFilePath())
	if err != nil {
		return nil, err
	}
	var rec pidRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, err
	}
	if rec.StartedAt == "" {
		rec.StartedAt = rec.CreatedAt
	}
	return &rec, nil
}

// StartDaemon spawns the aelion-daemon binary in the background.
func StartDaemon() (ProcessStatus, error) {
	if existing, err := readPIDFile(); err == nil && existing.PID > 0 && processAlive(existing.PID) {
		return ProcessStatus{
			Running: true, PID: existing.PID, StartedAt: existing.StartedAt, Command: existing.Command,
		}, nil
	}
	_ = os.Remove(pidFilePath())
	_ = fsperm.MkdirAll(paths.LogsDir())

	binary := paths.DaemonBinary()
	if _, err := os.Stat(binary); err != nil {
		return ProcessStatus{}, fmt.Errorf(
			"aelion-daemon not found at %q (run `yarn build:daemon` or set AELION_DAEMON_BINARY)",
			binary,
		)
	}
	logPath, err := logFilePath()
	if err != nil {
		return ProcessStatus{}, err
	}
	errPath, err := errorLogPath()
	if err != nil {
		return ProcessStatus{}, err
	}

	logOffset := fileSize(logPath)
	errOffset := fileSize(errPath)

	logFile, err := fsperm.OpenAppendFile(logPath)
	if err != nil {
		return ProcessStatus{}, err
	}
	errFile, err := fsperm.OpenAppendFile(errPath)
	if err != nil {
		_ = logFile.Close()
		return ProcessStatus{}, err
	}

	cmd := exec.Command(binary)
	cmd.Stdout = logFile
	cmd.Stderr = errFile
	configureDetachedCommand(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		_ = errFile.Close()
		return ProcessStatus{}, err
	}
	childPID := cmd.Process.Pid
	// Keep log handles open - closing them after Start() can terminate the child on Windows.
	_ = cmd.Process.Release()

	time.Sleep(1500 * time.Millisecond)
	if rec, err := readPIDFile(); err == nil && processAlive(rec.PID) {
		return ProcessStatus{Running: true, PID: rec.PID, StartedAt: rec.StartedAt, Command: "aelion-daemon"}, nil
	}
	if processAlive(childPID) {
		return ProcessStatus{Running: true, PID: childPID, Command: "aelion-daemon"}, nil
	}

	out := readNewBytes(logPath, logOffset)
	errOut := readNewBytes(errPath, errOffset)
	combined := strings.TrimSpace(strings.TrimSpace(out) + "\n" + strings.TrimSpace(errOut))
	return ProcessStatus{Running: false, PID: childPID, ErrorOutput: combined}, nil
}

// daemonShutdownWait is long enough for parallel per-server graceful stops (≈30s each)
// plus force-kill fallback and ephemeral cleanup.
const daemonShutdownWait = 2 * time.Minute

// StopDaemon stops the background daemon. When force is false it asks the admin API
// to shut down gracefully (stopping managed servers), then force-kills if needed.
func StopDaemon(force bool) (ProcessStatus, error) {
	rec, err := readPIDFile()
	if err != nil || rec.PID == 0 {
		return ProcessStatus{Running: false}, nil
	}
	if !processAlive(rec.PID) {
		_ = os.Remove(pidFilePath())
		return ProcessStatus{Running: false}, nil
	}
	pid := rec.PID
	if force {
		_ = terminateProcess(pid)
	} else {
		requested := false
		reqCtx, reqCancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := admin.RequestShutdown(reqCtx); err != nil {
			// HTTP 404 usually means the running binary predates POST /shutdown - rebuild & restart once.
			log.Warn("admin shutdown request failed; falling back to OS signal", "error", err)
			_ = stopProcessGraceful(pid)
		} else {
			requested = true
		}
		reqCancel()

		deadline := time.Now().Add(daemonShutdownWait)
		for time.Now().Before(deadline) {
			if !processAlive(pid) {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if processAlive(pid) {
			if requested {
				log.Warn("daemon still alive after graceful shutdown wait; force-killing", "pid", pid)
			}
			_ = terminateProcess(pid)
		}
	}
	waitProcessExit(pid, 5*time.Second)
	still := processAlive(pid)
	if !still {
		_ = os.Remove(pidFilePath())
	} else if runtime.GOOS == "windows" {
		return ProcessStatus{Running: true, PID: pid}, fmt.Errorf(
			"daemon process %d still alive after force kill; try daemonctl kill", pid)
	}
	return ProcessStatus{Running: still, PID: pid}, nil
}

// WaitForLogRelease gives the OS time to close log file handles after stop/kill (mainly Windows).
func WaitForLogRelease() {
	time.Sleep(750 * time.Millisecond)
}

func GetDaemonStatus() (ProcessStatus, error) {
	rec, err := readPIDFile()
	if err != nil || rec.PID == 0 {
		return ProcessStatus{Running: false}, nil
	}
	if !processAlive(rec.PID) {
		_ = os.Remove(pidFilePath())
		return ProcessStatus{Running: false}, nil
	}
	uptime := formatUptime(rec.StartedAt)
	return ProcessStatus{
		Running: true, PID: rec.PID, Uptime: uptime, StartedAt: rec.StartedAt, Command: rec.Command,
	}, nil
}

func RestartDaemon() (ProcessStatus, error) {
	if _, err := StopDaemon(false); err != nil {
		return ProcessStatus{}, err
	}
	time.Sleep(time.Second)
	return StartDaemon()
}

func TailLogs(lines int) (string, error) {
	path, err := logFilePath()
	if err != nil {
		return "(No logs available)", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "(No logs available)", nil
	}
	all := strings.Split(string(data), "\n")
	if lines <= 0 {
		lines = 50
	}
	var slice []string
	if len(all) <= lines {
		slice = all
	} else {
		slice = all[len(all)-lines:]
	}
	return log.FormatLines(strings.Join(slice, "\n"), log.StdoutIsTTY()), nil
}

func FollowLogs(ctx context.Context, historyLines int) error {
	path, err := logFilePath()
	if err != nil {
		return err
	}
	var offset int64
	if st, err := os.Stat(path); err == nil {
		offset = st.Size()
		if historyLines > 0 {
			f, err := os.Open(path)
			if err == nil {
				scanner := bufio.NewScanner(f)
				var lines []string
				for scanner.Scan() {
					lines = append(lines, scanner.Text())
				}
				_ = f.Close()
				start := 0
				if len(lines) > historyLines {
					start = len(lines) - historyLines
				}
				fmt.Println(log.FormatLines(strings.Join(lines[start:], "\n"), log.StdoutIsTTY()))
			}
		}
	} else {
		fmt.Println("(No log file yet - waiting for daemon output...)")
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			st, err := os.Stat(path)
			if err != nil {
				continue
			}
			if st.Size() < offset {
				offset = st.Size()
				continue
			}
			if st.Size() > offset {
				f, err := os.Open(path)
				if err != nil {
					continue
				}
				section := make([]byte, st.Size()-offset)
				_, _ = f.ReadAt(section, offset)
				_ = f.Close()
				fmt.Print(log.FormatLines(string(section), log.StdoutIsTTY()))
				offset = st.Size()
			}
		}
	}
}

func formatUptime(startedAt string) string {
	t, err := time.Parse(time.RFC3339, startedAt)
	if err != nil {
		return ""
	}
	diff := time.Since(t)
	d := int(diff.Hours()) / 24
	h := int(diff.Hours()) % 24
	m := int(diff.Minutes()) % 60
	s := int(diff.Seconds()) % 60
	if d > 0 {
		return fmt.Sprintf("%dd %dh %dm", d, h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm %ds", m, s)
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func readNewBytes(path string, offset int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || st.Size() <= offset {
		return ""
	}
	buf := make([]byte, st.Size()-offset)
	n, _ := f.ReadAt(buf, offset)
	return string(buf[:n])
}
