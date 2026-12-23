package file

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

const (
	maxReadSize  = 5 * 1024 * 1024   // editor ReadFile
	maxChunkSize = 1 * 1024 * 1024   // transfer ReadChunk
	maxFileSize  = 512 * 1024 * 1024 // WriteChunk total
)

type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Type     string `json:"type"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

type Content struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

type Manager struct{}

var Default = &Manager{}

func (m *Manager) Root(serverID string) string {
	return filepath.Join(config.C.Paths.Servers, serverID)
}

func validatePath(basePath, targetPath string) (string, error) {
	resolvedBase, err := filepath.Abs(basePath)
	if err != nil {
		return "", err
	}
	resolvedTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return "", err
	}
	if !pathWithin(resolvedBase, resolvedTarget) {
		return "", errors.New("access denied: path outside server directory")
	}
	realBase, err := filepath.EvalSymlinks(resolvedBase)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if realBase == "" {
		realBase = resolvedBase
	}
	realTarget, err := filepath.EvalSymlinks(resolvedTarget)
	if err != nil {
		if os.IsNotExist(err) {
			return validateMissingTarget(realBase, resolvedTarget)
		}
		return "", err
	}
	if !pathWithin(realBase, realTarget) {
		log.Warn("symlink escape attempt blocked", "target", targetPath, "real", realTarget)
		return "", errors.New("access denied: symlink points outside server directory")
	}
	return realTarget, nil
}

// validateMissingTarget resolves symlinks on the nearest existing ancestor of
// a not-yet-created target so writes through a symlinked parent directory
// cannot escape the server sandbox.
func validateMissingTarget(realBase, resolvedTarget string) (string, error) {
	var missing []string
	cur := resolvedTarget
	for {
		realCur, err := filepath.EvalSymlinks(cur)
		if err == nil {
			if !pathWithin(realBase, realCur) {
				log.Warn("symlink ancestor escape attempt blocked", "target", resolvedTarget, "ancestor", realCur)
				return "", errors.New("access denied: symlink points outside server directory")
			}
			parts := make([]string, 0, len(missing)+1)
			parts = append(parts, realCur)
			for i := len(missing) - 1; i >= 0; i-- {
				parts = append(parts, missing[i])
			}
			joined := filepath.Join(parts...)
			if !pathWithin(realBase, joined) {
				return "", errors.New("access denied: path outside server directory")
			}
			return joined, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("access denied: path outside server directory")
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
}

func pathWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func (m *Manager) resolve(serverID, relativePath string) (basePath, fullPath string, err error) {
	basePath = m.Root(serverID)
	fullPath = filepath.Join(basePath, filepath.FromSlash(relativePath))
	if _, err = validatePath(basePath, fullPath); err != nil {
		return "", "", err
	}
	return basePath, fullPath, nil
}

// ResolvePath returns an absolute path under the server root after symlink evaluation.
// Callers that open the path directly (e.g. SFTP) must use this instead of Join alone.
func (m *Manager) ResolvePath(serverID, relativePath string) (string, error) {
	basePath := m.Root(serverID)
	fullPath := filepath.Join(basePath, filepath.FromSlash(relativePath))
	return validatePath(basePath, fullPath)
}

func (m *Manager) List(serverID, relativePath string) ([]Entry, error) {
	return m.ListDirectory(serverID, relativePath)
}

func (m *Manager) ListDirectory(serverID, relativePath string) ([]Entry, error) {
	basePath, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return nil, err
	}
	_ = basePath
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		entryPath := filepath.Join(relativePath, e.Name())
		typ := "file"
		if e.IsDir() {
			typ = "directory"
		}
		out = append(out, Entry{
			Name:     e.Name(),
			Path:     filepath.ToSlash(entryPath),
			Type:     typ,
			Size:     info.Size(),
			Modified: info.ModTime().UTC().Format("2006-01-02T15:04:05.000Z"),
		})
	}
	slices.SortFunc(out, func(a, b Entry) int {
		if a.Type != b.Type {
			if a.Type == "directory" {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out, nil
}

func (m *Manager) Read(serverID, relativePath string) (*Content, error) {
	return m.ReadFile(serverID, relativePath)
}

func (m *Manager) ReadFile(serverID, relativePath string) (*Content, error) {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return nil, err
	}
	validated, err := validatePath(m.Root(serverID), fullPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(validated)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxReadSize {
		return nil, errors.New("file too large")
	}
	data, err := os.ReadFile(validated)
	if err != nil {
		return nil, err
	}
	if isTextFile(relativePath) {
		return &Content{Path: relativePath, Content: string(data), Encoding: "utf-8"}, nil
	}
	return &Content{Path: relativePath, Content: base64.StdEncoding.EncodeToString(data), Encoding: "base64"}, nil
}

func (m *Manager) Write(serverID, relativePath, content, encoding string) error {
	return m.WriteFile(serverID, relativePath, content, encoding)
}

func (m *Manager) WriteFile(serverID, relativePath, content, encoding string) error {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return err
	}
	if err := fsperm.MkdirAll(filepath.Dir(fullPath)); err != nil {
		return err
	}
	var data []byte
	if encoding == "base64" {
		var decErr error
		data, decErr = base64.StdEncoding.DecodeString(content)
		if decErr != nil {
			return decErr
		}
	} else {
		data = []byte(content)
	}
	if err := fsperm.WriteFile(fullPath, data); err != nil {
		return err
	}
	log.Info("file written", "path", fullPath)
	return nil
}

func (m *Manager) WriteChunk(serverID, relativePath string, offset int64, data []byte, final bool) error {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return err
	}
	if offset < 0 {
		return errors.New("invalid chunk offset")
	}
	if offset+int64(len(data)) > maxFileSize {
		return errors.New("file too large")
	}
	if err := fsperm.MkdirAll(filepath.Dir(fullPath)); err != nil {
		return err
	}
	var f *os.File
	if offset == 0 {
		f, err = fsperm.CreateFile(fullPath)
	} else {
		f, err = os.OpenFile(fullPath, os.O_RDWR, 0o644)
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if offset == 0 {
		if err := f.Truncate(0); err != nil {
			return err
		}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if final {
		if err := f.Sync(); err != nil {
			return err
		}
		log.Info("file chunk write complete", "path", fullPath, "size", offset+int64(len(data)))
	}
	return nil
}

func (m *Manager) ReadChunk(serverID, relativePath string, offset, length int64) (*Chunk, error) {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return nil, err
	}
	validated, err := validatePath(m.Root(serverID), fullPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(validated)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("cannot read chunk from directory")
	}
	if offset < 0 || length <= 0 {
		return nil, errors.New("invalid chunk range")
	}
	if length > maxChunkSize {
		length = maxChunkSize
	}
	total := info.Size()
	if offset >= total {
		return &Chunk{
			Path: relativePath, Content: "", Encoding: "base64",
			Offset: offset, Length: 0, TotalSize: total, EOF: true,
		}, nil
	}
	if offset+length > total {
		length = total - offset
	}
	f, err := os.Open(validated)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, length)
	n, err := f.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return nil, err
	}
	buf = buf[:n]
	return &Chunk{
		Path:      relativePath,
		Content:   base64.StdEncoding.EncodeToString(buf),
		Encoding:  "base64",
		Offset:    offset,
		Length:    int64(n),
		TotalSize: total,
		EOF:       offset+int64(n) >= total,
	}, nil
}

func (m *Manager) Remove(serverID, relativePath string) error {
	return m.DeleteFile(serverID, relativePath)
}

func (m *Manager) DeleteFile(serverID, relativePath string) error {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return err
	}
	validated, err := validatePath(m.Root(serverID), fullPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(validated)
	if err != nil {
		return err
	}
	if info.IsDir() {
		err = os.RemoveAll(validated)
	} else {
		err = os.Remove(validated)
	}
	if err != nil {
		return err
	}
	log.Info("file deleted", "path", validated)
	return nil
}

func (m *Manager) Mkdir(serverID, relativePath string) error {
	return m.CreateDirectory(serverID, relativePath)
}

func (m *Manager) CreateDirectory(serverID, relativePath string) error {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return err
	}
	if err := fsperm.MkdirAll(fullPath); err != nil {
		return err
	}
	log.Info("directory created", "path", fullPath)
	return nil
}

func (m *Manager) Rename(serverID, source, dest string) error {
	return m.MoveFile(serverID, source, dest)
}

func (m *Manager) MoveFile(serverID, sourcePath, destPath string) error {
	basePath := m.Root(serverID)
	fullSource := filepath.Join(basePath, filepath.FromSlash(sourcePath))
	fullDest := filepath.Join(basePath, filepath.FromSlash(destPath))
	if _, err := validatePath(basePath, fullSource); err != nil {
		return err
	}
	if _, err := validatePath(basePath, fullDest); err != nil {
		return err
	}
	if err := fsperm.MkdirAll(filepath.Dir(fullDest)); err != nil {
		return err
	}
	if err := os.Rename(fullSource, fullDest); err != nil {
		return err
	}
	log.Info("file moved", "from", fullSource, "to", fullDest)
	return nil
}

func (m *Manager) Copy(serverID, source, dest string) error {
	return m.CopyFile(serverID, source, dest)
}

func (m *Manager) CopyFile(serverID, sourcePath, destPath string) error {
	basePath := m.Root(serverID)
	fullSource := filepath.Join(basePath, filepath.FromSlash(sourcePath))
	fullDest := filepath.Join(basePath, filepath.FromSlash(destPath))
	if _, err := validatePath(basePath, fullSource); err != nil {
		return err
	}
	if _, err := validatePath(basePath, fullDest); err != nil {
		return err
	}
	info, err := os.Stat(fullSource)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyDir(fullSource, fullDest)
	}
	return copyFile(fullSource, fullDest)
}

func copyDir(src, dst string) error {
	if err := fsperm.MkdirAll(dst); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(s, d); err != nil {
				return err
			}
		} else {
			if err := copyFile(s, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := fsperm.MkdirAll(filepath.Dir(dst)); err != nil {
		return err
	}
	out, err := fsperm.CreateFile(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	if err != nil {
		return err
	}
	log.Info("file copied", "from", src, "to", dst)
	return nil
}

func isTextFile(filename string) bool {
	lower := strings.ToLower(filename)
	exts := []string{
		".txt", ".log", ".yml", ".yaml", ".json", ".ae", ".properties",
		".cfg", ".conf", ".ini", ".xml", ".html", ".css", ".js",
		".java", ".md", ".sh", ".bat", ".cmd", ".toml", ".sk",
	}
	for _, ext := range exts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
