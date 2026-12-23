package profile

import (
	"os"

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
