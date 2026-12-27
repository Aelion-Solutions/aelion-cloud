// Package fsperm defines default POSIX permissions for daemon-created paths.
package fsperm

import (
	"io"
	"os"
	"path/filepath"
)

const (
	// Dir is the default mode for directories (owner+group, no world access).
	Dir = 0o750
	// File is the default mode for regular files (owner rw, group r).
	File = 0o640
	// Socket is the default mode for unix domain sockets (owner only).
	Socket = 0o600
	// PrivateDir is owner-only directory mode (traverse/execute required; 0600 cannot be entered).
	PrivateDir = 0o700
	// PrivateFile is owner-only file mode.
	PrivateFile = 0o600
)

// ChmodDir best-effort tightens an existing directory to Dir.
func ChmodDir(path string) {
	_ = os.Chmod(path, Dir)
}

// ChmodFile best-effort tightens an existing file to File.
func ChmodFile(path string) {
	_ = os.Chmod(path, File)
}

// MkdirAll creates path with Dir and best-effort tightens that directory's mode.
// Chmod after create covers umask and existing paths (MkdirAll is a no-op when present).
func MkdirAll(path string) error {
	if err := os.MkdirAll(path, Dir); err != nil {
		return err
	}
	ChmodDir(path)
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	_ = os.Chmod(path, perm)
	return nil
}

// WriteFile atomically writes data with File permissions (temp file + Sync + Chmod + Rename).
func WriteFile(path string, data []byte) error {
	return writeFileAtomic(path, data, File)
}

// CreateFile creates or truncates path with File and best-effort tightens permissions.
func CreateFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, File)
	if err != nil {
		return nil, err
	}
	ChmodFile(path)
	return f, nil
}

// OpenAppendFile opens path for append with File and best-effort tightens permissions.
func OpenAppendFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, File)
	if err != nil {
		return nil, err
	}
	ChmodFile(path)
	return f, nil
}

// MkdirPrivate creates path with owner-only directory permissions (PrivateDir).
// Unlike MkdirAll, it does not widen group access to Dir (0750).
// Existing paths (e.g. t.TempDir) are tightened after create.
func MkdirPrivate(path string) error {
	if err := os.MkdirAll(path, PrivateDir); err != nil {
		return err
	}
	_ = os.Chmod(path, PrivateDir)
	return nil
}

// WriteFilePrivate atomically writes data with owner-only file permissions (PrivateFile).
func WriteFilePrivate(path string, data []byte) error {
	return writeFileAtomic(path, data, PrivateFile)
}

// CopyFile copies src to dst, creating parent directories with Dir and dst with File.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := MkdirAll(filepath.Dir(dst)); err != nil {
		return err
	}
	out, err := CreateFile(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}
