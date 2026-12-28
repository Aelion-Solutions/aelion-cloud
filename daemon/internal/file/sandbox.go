package file

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrOnlineModeBlocked is returned when a write attempts to set online-mode=true
// on a server.properties file belonging to a proxy-managed backend server.
var ErrOnlineModeBlocked = errors.New("ONLINE_MODE_BLOCKED: cannot set online-mode=true while server is behind a proxy")

var (
	onlineModeTrueRe = regexp.MustCompile(`(?im)^online-mode\s*=\s*true\s*$`)
	bungeeTrueRe     = regexp.MustCompile(`(?im)^\s*bungeecord\s*:\s*true\b`)
	velocitySecRe    = regexp.MustCompile(`(?ims)(?:velocity-support|velocity)\s*:\s*(?:[^\n]*\n)(?:[ \t]+[^\n]*\n)*?[ \t]+enabled\s*:\s*true\b`)
)

// SandboxFS is the path-validated filesystem API for a single server root
// under {SERVERS_PATH}/{serverID}. Control-event handlers and the SFTP
// listener should both use this interface - never raw os paths.
type SandboxFS interface {
	Root(serverID string) string
	List(serverID, relativePath string) ([]Entry, error)
	ReadFile(serverID, relativePath string) (*Content, error)
	WriteFile(serverID, relativePath, content, encoding string) error
	WriteChunk(serverID, relativePath string, offset int64, data []byte, final bool) error
	ReadChunk(serverID, relativePath string, offset, length int64) (*Chunk, error)
	Mkdir(serverID, relativePath string) error
	Remove(serverID, relativePath string) error
	Rename(serverID, source, dest string) error
	CopyFile(serverID, sourcePath, destPath string) error
	Compress(serverID string, paths []string) (filename string, zipBytes []byte, err error)
	ExtractZip(serverID, targetPath string, zipData []byte, clearExisting bool) error
	ExtractZipFile(serverID, targetPath, zipRelativePath string, clearExisting bool) error
}

// Chunk is one slice of a file for transfer (download) over the control channel.
type Chunk struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Encoding  string `json:"encoding"`
	Offset    int64  `json:"offset"`
	Length    int64  `json:"length"`
	TotalSize int64  `json:"totalSize"`
	EOF       bool   `json:"eof"`
}

// CompressResult is the JSON payload returned by CompressFiles control events.
type CompressResult struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
	Filename string `json:"filename"`
}

// IsProtectedInternalPath reports whether a server-relative path refers to an
// Aelion-managed internal metadata or credential file that must never be
// listed, read, written, deleted, moved, copied, compressed, or overwritten
// through the File Manager or SFTP.
//
// Protected patterns:
//   - .aelion-*.ae (e.g. .aelion-aero.ae, .aelion-runtime.ae, .aelion-start.ae,
//     .aelion-environment.ae, .aelion-server.ae) anywhere in the server tree
//   - plugins/*/aero.ae (Aero plugin identity & tokens) and any aero.ae file
//   - forwarding.secret (Velocity modern forwarding secret) anywhere in the tree
func IsProtectedInternalPath(relPath string) bool {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || trimmed == "." || trimmed == "/" {
		return false
	}
	norm := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(filepath.FromSlash(trimmed))), "/")
	if norm == "" || norm == "." {
		return false
	}
	parts := strings.Split(norm, "/")
	for _, part := range parts {
		lower := strings.ToLower(part)
		if strings.HasPrefix(lower, ".aelion-") && strings.HasSuffix(lower, ".ae") {
			return true
		}
	}
	last := strings.ToLower(parts[len(parts)-1])
	return last == "aero.ae" || last == "forwarding.secret"
}

// IsServerPropertiesPath reports whether relPath canonicalizes to root server.properties.
func IsServerPropertiesPath(relPath string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	norm = strings.TrimPrefix(path.Clean("/"+norm), "/")
	return strings.EqualFold(norm, "server.properties")
}

// PropertiesRequestsOnlineModeTrue reports whether server.properties content sets online-mode=true.
func PropertiesRequestsOnlineModeTrue(content []byte) bool {
	normalized := bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	return onlineModeTrueRe.Match(normalized)
}

// IsProxyManagedServerRoot reports whether the server root has Velocity or
// BungeeCord proxy forwarding enabled in Paper/Spigot config.
func IsProxyManagedServerRoot(root *os.Root) bool {
	if root == nil {
		return false
	}
	readSmall := func(rel string) []byte {
		f, err := root.Open(filepath.FromSlash(rel))
		if err != nil {
			return nil
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, 256*1024))
		if err != nil {
			return nil
		}
		return data
	}
	if data := readSmall("config/paper-global.yml"); len(data) > 0 && velocitySecRe.Match(data) {
		return true
	}
	if data := readSmall("paper.yml"); len(data) > 0 && velocitySecRe.Match(data) {
		return true
	}
	if data := readSmall("spigot.yml"); len(data) > 0 && bungeeTrueRe.Match(data) {
		return true
	}
	return false
}

var _ SandboxFS = (*Manager)(nil)
