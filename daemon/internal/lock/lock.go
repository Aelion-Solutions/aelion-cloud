package lock

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

type PIDFile struct {
	PID       int    `json:"pid"`
	CreatedAt string `json:"createdAt"`
	Command   string `json:"command"`
}

type Handle struct {
	path string
	pid  int
}

func Acquire(dataDir string) (*Handle, error) {
	dataDir = filepath.Clean(dataDir)
	lockPath, err := paths.JoinUnder(dataDir, "daemon.pid")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, fsperm.Dir); err != nil {
		return nil, err
	}
	fsperm.ChmodDir(dataDir)

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fsperm.File)
	if err != nil {
		if !os.IsExist(err) {
			return nil, err
		}
		existing, readErr := readPID(lockPath)
		if readErr != nil {
			_ = os.Remove(lockPath)
			return Acquire(dataDir)
		}
		if processAlive(existing.PID) {
			return nil, fmt.Errorf("daemon already running (PID %d)", existing.PID)
		}
		_ = os.Remove(lockPath)
		return Acquire(dataDir)
	}

	info := PIDFile{
		PID:       os.Getpid(),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Command:   strings.Join(os.Args, " "),
	}
	data, _ := json.MarshalIndent(info, "", "  ")
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(lockPath)
		return nil, err
	}
	_ = f.Close()
	fsperm.ChmodFile(lockPath)
	return &Handle{path: lockPath, pid: os.Getpid()}, nil
}

func (h *Handle) Release() error {
	existing, err := readPID(h.path)
	if err != nil {
		return err
	}
	if existing.PID != h.pid {
		return errors.New("lock file owned by another process")
	}
	return os.Remove(h.path)
}

func readPID(path string) (*PIDFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var info PIDFile
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		return windowsProcessAlive(pid)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

func ReadPIDFile(dataDir string) (*PIDFile, error) {
	return readPID(filepath.Join(dataDir, "daemon.pid"))
}
