package file

import (
	"path/filepath"
	"strings"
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
	return last == "aero.ae"
}

var _ SandboxFS = (*Manager)(nil)
