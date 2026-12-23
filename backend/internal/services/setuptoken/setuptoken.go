package setuptoken

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

func TokenPath(dataDir string) string {
	return filepath.Join(dataDir, "setup.token")
}

func EnsureToken(dataDir string) (string, error) {
	path := TokenPath(dataDir)
	existing, err := os.ReadFile(path)
	if err == nil {
		return strings.TrimSpace(string(existing)), nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		return "", err
	}
	return token, nil
}

func Verify(dataDir, provided string) bool {
	if provided == "" {
		return false
	}
	stored, err := os.ReadFile(TokenPath(dataDir))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(string(stored))), []byte(provided)) == 1
}

func Clear(dataDir string) error {
	err := os.Remove(TokenPath(dataDir))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
