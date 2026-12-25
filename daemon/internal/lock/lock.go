package lock

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

const maxAcquireAttempts = 5

type PIDFile struct {
	PID       int    `json:"pid"`
	CreatedAt string `json:"createdAt"`
	Command   string `json:"command"`
}

type Handle struct {
	mu       sync.Mutex
	path     string
	pid      int
	file     *os.File
	released bool
}

// Acquire takes an OS-level exclusive lock (flock on Unix, LockFileEx on Windows)
// on {dataDir}/daemon.pid and writes the current PID metadata. It never recurses,
// never deletes another live process's lock file, and automatically recovers from
// crashed processes or OS PID reuse after host reboot.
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

	for attempt := 0; attempt < maxAcquireAttempts; attempt++ {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, fsperm.File)
		if err != nil {
			return nil, err
		}
		fsperm.ChmodFile(lockPath)

		locked, lockErr := tryLockFile(f)
		if lockErr != nil {
			_ = f.Close()
			return nil, lockErr
		}
		if !locked {
			_ = f.Close()
			if existing, readErr := readPID(lockPath); readErr == nil && existing.PID > 0 {
				return nil, fmt.Errorf("daemon already running (PID %d)", existing.PID)
			}
			return nil, errors.New("daemon already running")
		}

		// On Unix, verify our locked descriptor still matches the path on disk
		// in case a releasing holder unlinked daemon.pid between OpenFile and Flock.
		if runtime.GOOS != "windows" {
			fStat, err1 := f.Stat()
			pStat, err2 := os.Stat(lockPath)
			if err1 != nil || err2 != nil || !os.SameFile(fStat, pStat) {
				_ = unlockFile(f)
				_ = f.Close()
				continue
			}
		}

		info := PIDFile{
			PID:       os.Getpid(),
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
			Command:   strings.Join(os.Args, " "),
		}
		data, err := json.MarshalIndent(info, "", "  ")
		if err != nil {
			_ = unlockFile(f)
			_ = f.Close()
			return nil, err
		}
		if err := f.Truncate(0); err != nil {
			_ = unlockFile(f)
			_ = f.Close()
			return nil, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			_ = unlockFile(f)
			_ = f.Close()
			return nil, err
		}
		if _, err := f.Write(data); err != nil {
			_ = unlockFile(f)
			_ = f.Close()
			return nil, err
		}
		_ = f.Sync()
		fsperm.ChmodFile(lockPath)

		return &Handle{
			path: lockPath,
			pid:  os.Getpid(),
			file: f,
		}, nil
	}

	return nil, errors.New("failed to acquire daemon lock after retries")
}

func (h *Handle) Release() error {
	if h == nil {
		return errors.New("lock handle is nil")
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.released {
		return errors.New("lock already released")
	}

	existing, readErr := readPID(h.path)
	if h.file == nil {
		if readErr != nil {
			return readErr
		}
		if existing.PID != h.pid {
			return errors.New("lock file owned by another process")
		}
		h.released = true
		return os.Remove(h.path)
	}

	if readErr == nil && existing.PID != 0 && existing.PID != h.pid {
		return errors.New("lock file owned by another process")
	}

	h.released = true
	if runtime.GOOS == "windows" {
		_ = unlockFile(h.file)
		_ = h.file.Close()
		h.file = nil
		return os.Remove(h.path)
	}

	removeErr := os.Remove(h.path)
	_ = unlockFile(h.file)
	_ = h.file.Close()
	h.file = nil
	return removeErr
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

func ReadPIDFile(dataDir string) (*PIDFile, error) {
	return readPID(filepath.Join(dataDir, "daemon.pid"))
}
