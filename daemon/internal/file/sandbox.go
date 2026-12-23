package file

// SandboxFS is the path-validated filesystem API for a single server root
// under {SERVERS_PATH}/{serverID}. Control-event handlers and the SFTP
// listener should both use this interface - never raw os paths.
type SandboxFS interface {
	Root(serverID string) string
	List(serverID, relativePath string) ([]Entry, error)
	Read(serverID, relativePath string) (*Content, error)
	Write(serverID, relativePath, content, encoding string) error
	WriteChunk(serverID, relativePath string, offset int64, data []byte, final bool) error
	ReadChunk(serverID, relativePath string, offset, length int64) (*Chunk, error)
	Mkdir(serverID, relativePath string) error
	Remove(serverID, relativePath string) error
	Rename(serverID, source, dest string) error
	Copy(serverID, source, dest string) error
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

var _ SandboxFS = (*Manager)(nil)
