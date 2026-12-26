package profile

import (
	"os"
	"path/filepath"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

// readServerFile reads a path relative to serverPath after sandboxing traversal.
func readServerFile(serverPath, rel string) ([]byte, error) {
	return paths.ReadFileUnder(serverPath, rel)
}

// writeServerFile writes a path relative to serverPath after sandboxing traversal.
func writeServerFile(serverPath, rel string, data []byte) error {
	target, err := paths.JoinUnderPath(serverPath, rel)
	if err != nil {
		return err
	}
	return fsperm.WriteFile(target, data)
}

// writeServerFileAtomic writes data to a sibling temp file, fsyncs, and renames
// it into place so concurrent readers or abrupt restarts never observe a
// truncated/empty config file.
func writeServerFileAtomic(serverPath, rel string, data []byte) error {
	target, err := paths.JoinUnderPath(serverPath, rel)
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := fsperm.MkdirAll(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	fsperm.ChmodFile(tmpPath)
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// mkdirServer creates a directory relative to serverPath after sandboxing traversal.
func mkdirServer(serverPath, rel string) error {
	target, err := paths.JoinUnderPath(serverPath, rel)
	if err != nil {
		return err
	}
	return fsperm.MkdirAll(target)
}

// readServerFileOptional returns nil data when the file does not exist.
func readServerFileOptional(serverPath, rel string) ([]byte, error) {
	data, err := readServerFile(serverPath, rel)
	if err != nil && os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}
