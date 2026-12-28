package file

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

const (
	maxReadSize    = 5 * 1024 * 1024   // editor ReadFile
	maxChunkSize   = 1 * 1024 * 1024   // transfer ReadChunk
	maxFileSize    = 512 * 1024 * 1024 // WriteChunk / CopyFile total
	maxCopyEntries = 10000             // CopyFile recursive entry cap
)

var (
	errProtectedInternalPath = errors.New("access denied: protected internal file")
	errSymlinkNotAllowed     = errors.New("access denied: symlinks are not allowed")
	errInvalidServerRootPath = errors.New("access denied: cannot modify server root directory")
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

func resolveBasePath(resolvedBase string) (realBase string, exists bool, err error) {
	realBase, err = filepath.EvalSymlinks(resolvedBase)
	if err == nil {
		return realBase, true, nil
	}
	if !os.IsNotExist(err) {
		return "", false, err
	}
	// Walk up from resolvedBase to its nearest existing ancestor so we canonicalize
	// OS-level ancestor symlinks (e.g. /var -> /private/var) while rejecting any
	// dangling symlink sitting at resolvedBase or along its missing suffix.
	var missing []string
	cur := resolvedBase
	for {
		realCur, evalErr := filepath.EvalSymlinks(cur)
		if evalErr == nil {
			parts := make([]string, 0, len(missing)+1)
			parts = append(parts, realCur)
			for i := len(missing) - 1; i >= 0; i-- {
				parts = append(parts, missing[i])
			}
			return filepath.Join(parts...), false, nil
		}
		if !os.IsNotExist(evalErr) {
			return "", false, evalErr
		}
		// Only reject when cur itself exists as a dangling symlink (EvalSymlinks
		// returned IsNotExist while Lstat sees ModeSymlink). Valid symlinked
		// ancestor roots (e.g. SERVERS_PATH -> /mnt/nvme/servers) resolve above.
		if linfo, lerr := os.Lstat(cur); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
			return "", false, errors.New("access denied: symlink points outside server directory")
		} else if lerr != nil && !os.IsNotExist(lerr) {
			return "", false, lerr
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return resolvedBase, false, nil
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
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
	realBase, baseExists, err := resolveBasePath(resolvedBase)
	if err != nil {
		return "", err
	}
	if !baseExists {
		// Reject invalid OS path characters (e.g. NUL bytes) even before basePath exists.
		if strings.ContainsRune(resolvedTarget, '\x00') {
			return "", errors.New("invalid path: contains NUL byte")
		}
		rel, relErr := filepath.Rel(resolvedBase, resolvedTarget)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return "", errors.New("access denied: path outside server directory")
		}
		joined := filepath.Join(realBase, rel)
		if !pathWithin(realBase, joined) {
			return "", errors.New("access denied: path outside server directory")
		}
		return joined, nil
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
		if linfo, lerr := os.Lstat(cur); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
			log.Warn("dangling symlink escape attempt blocked", "target", resolvedTarget, "link", cur)
			return "", errSymlinkNotAllowed
		} else if lerr != nil && !os.IsNotExist(lerr) {
			return "", lerr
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

func checkProtectedTarget(basePath, relativePath, validatedPath string) error {
	if IsProtectedInternalPath(relativePath) {
		return errProtectedInternalPath
	}
	realBase, err := filepath.EvalSymlinks(basePath)
	if err != nil {
		realBase, _ = filepath.Abs(basePath)
	}
	if realBase != "" {
		if rel, err := filepath.Rel(realBase, validatedPath); err == nil && IsProtectedInternalPath(rel) {
			return errProtectedInternalPath
		}
	}
	return nil
}

func isRootRelativePath(relativePath string) bool {
	trimmed := strings.TrimSpace(relativePath)
	if trimmed == "" {
		return true
	}
	norm := filepath.ToSlash(filepath.Clean(filepath.FromSlash(trimmed)))
	return norm == "" || norm == "." || norm == "/"
}

func (m *Manager) resolve(serverID, relativePath string) (basePath, fullPath string, err error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return "", "", err
	}
	basePath = m.Root(serverID)
	fullPath = filepath.Join(basePath, filepath.FromSlash(relativePath))
	validated, err := validatePath(basePath, fullPath)
	if err != nil {
		return "", "", err
	}
	if err := checkProtectedTarget(basePath, relativePath, validated); err != nil {
		return "", "", err
	}
	return basePath, fullPath, nil
}

// ResolvePath returns an absolute path under the server root after symlink evaluation.
// Callers that open the path directly (e.g. SFTP) must use this instead of Join alone.
func (m *Manager) ResolvePath(serverID, relativePath string) (string, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return "", err
	}
	basePath := m.Root(serverID)
	fullPath := filepath.Join(basePath, filepath.FromSlash(relativePath))
	validated, err := validatePath(basePath, fullPath)
	if err != nil {
		return "", err
	}
	if err := checkProtectedTarget(basePath, relativePath, validated); err != nil {
		return "", err
	}
	return validated, nil
}

func (m *Manager) openServerRoot(serverID string) (*os.Root, string, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return nil, "", err
	}
	basePath := m.Root(serverID)
	realBase, err := filepath.EvalSymlinks(basePath)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(realBase)
	if err != nil {
		return nil, "", err
	}
	return root, realBase, nil
}

func mkdirAllInServerRoot(root *os.Root, rel string) error {
	clean := filepath.Clean(rel)
	if clean == "" || clean == "." {
		return nil
	}
	parts := strings.Split(filepath.ToSlash(clean), "/")
	cur := ""
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if cur == "" {
			cur = p
		} else {
			cur = filepath.Join(cur, p)
		}
		info, err := root.Lstat(cur)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return errSymlinkNotAllowed
			}
			if !info.IsDir() {
				return errors.New("path component is not a directory")
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err := root.Mkdir(cur, fsperm.Dir); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) List(serverID, relativePath string) ([]Entry, error) {
	return m.ListDirectory(serverID, relativePath)
}

func (m *Manager) ListDirectory(serverID, relativePath string) ([]Entry, error) {
	_, fullPath, err := m.resolve(serverID, relativePath)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		entryPath := filepath.ToSlash(filepath.Join(relativePath, e.Name()))
		if IsProtectedInternalPath(entryPath) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		typ := "file"
		if e.IsDir() {
			typ = "directory"
		}
		out = append(out, Entry{
			Name:     e.Name(),
			Path:     entryPath,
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

func (m *Manager) resolveStat(serverID, relativePath string) (string, os.FileInfo, error) {
	validated, err := m.ResolvePath(serverID, relativePath)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(validated)
	if err != nil {
		return "", nil, err
	}
	return validated, info, nil
}

func (m *Manager) resolvePair(serverID, sourcePath, destPath string) (fullSource, fullDest string, err error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return "", "", err
	}
	basePath := m.Root(serverID)
	fullSource = filepath.Join(basePath, filepath.FromSlash(sourcePath))
	fullDest = filepath.Join(basePath, filepath.FromSlash(destPath))
	valSrc, err := validatePath(basePath, fullSource)
	if err != nil {
		return "", "", err
	}
	if err := checkProtectedTarget(basePath, sourcePath, valSrc); err != nil {
		return "", "", err
	}
	valDst, err := validatePath(basePath, fullDest)
	if err != nil {
		return "", "", err
	}
	if err := checkProtectedTarget(basePath, destPath, valDst); err != nil {
		return "", "", err
	}
	return valSrc, valDst, nil
}

func containsProtectedDescendant(dirPath, relPrefix string) bool {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		rel := filepath.ToSlash(filepath.Join(relPrefix, e.Name()))
		if IsProtectedInternalPath(rel) {
			return true
		}
		if e.IsDir() {
			if containsProtectedDescendant(filepath.Join(dirPath, e.Name()), rel) {
				return true
			}
		}
	}
	return false
}

func (m *Manager) ReadFile(serverID, relativePath string) (*Content, error) {
	validated, info, err := m.resolveStat(serverID, relativePath)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxReadSize {
		return nil, errors.New("file too large")
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(realBase, validated)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxReadSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxReadSize {
		return nil, errors.New("file too large")
	}
	if isTextFile(relativePath) {
		return &Content{Path: relativePath, Content: string(data), Encoding: "utf-8"}, nil
	}
	return &Content{Path: relativePath, Content: base64.StdEncoding.EncodeToString(data), Encoding: "base64"}, nil
}

func (m *Manager) WriteFile(serverID, relativePath, content, encoding string) error {
	if isRootRelativePath(relativePath) {
		return errInvalidServerRootPath
	}
	validated, err := m.ResolvePath(serverID, relativePath)
	if err != nil {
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
	if err := fsperm.MkdirAll(m.Root(serverID)); err != nil {
		return err
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(realBase, validated)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}
	if parent := filepath.Dir(rel); parent != "." {
		if err := mkdirAllInServerRoot(root, parent); err != nil {
			return err
		}
	}
	if linfo, lerr := root.Lstat(rel); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if IsServerPropertiesPath(filepath.ToSlash(rel)) && IsProxyManagedServerRoot(root) && PropertiesRequestsOnlineModeTrue(data) {
		return ErrOnlineModeBlocked
	}
	f, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fsperm.File)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	_ = root.Chmod(rel, fsperm.File)
	log.Info("file written", "path", validated)
	return nil
}

func (m *Manager) WriteChunk(serverID, relativePath string, offset int64, data []byte, final bool) error {
	if isRootRelativePath(relativePath) {
		return errInvalidServerRootPath
	}
	validated, err := m.ResolvePath(serverID, relativePath)
	if err != nil {
		return err
	}
	if offset < 0 {
		return errors.New("invalid chunk offset")
	}
	if offset+int64(len(data)) > maxFileSize {
		return errors.New("file too large")
	}
	if err := fsperm.MkdirAll(m.Root(serverID)); err != nil {
		return err
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(realBase, validated)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}
	if parent := filepath.Dir(rel); parent != "." {
		if err := mkdirAllInServerRoot(root, parent); err != nil {
			return err
		}
	}
	if linfo, lerr := root.Lstat(rel); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if IsServerPropertiesPath(filepath.ToSlash(rel)) && IsProxyManagedServerRoot(root) && PropertiesRequestsOnlineModeTrue(data) {
		return ErrOnlineModeBlocked
	}
	var f *os.File
	if offset == 0 {
		f, err = root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fsperm.File)
	} else {
		f, err = root.OpenFile(rel, os.O_RDWR, fsperm.File)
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
		_ = root.Chmod(rel, fsperm.File)
		log.Info("file chunk write complete", "path", validated, "size", offset+int64(len(data)))
	}
	return nil
}

func (m *Manager) ReadChunk(serverID, relativePath string, offset, length int64) (*Chunk, error) {
	validated, info, err := m.resolveStat(serverID, relativePath)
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
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(realBase, validated)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(rel)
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

func (m *Manager) resolveDeleteTarget(serverID, relativePath string) (*os.Root, string, string, os.FileInfo, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return nil, "", "", nil, err
	}
	if isRootRelativePath(relativePath) {
		return nil, "", "", nil, errInvalidServerRootPath
	}
	if IsProtectedInternalPath(relativePath) {
		return nil, "", "", nil, errProtectedInternalPath
	}
	basePath := m.Root(serverID)
	fullPath := filepath.Join(basePath, filepath.FromSlash(relativePath))
	resolvedBase, err := filepath.Abs(basePath)
	if err != nil {
		return nil, "", "", nil, err
	}
	resolvedTarget, err := filepath.Abs(fullPath)
	if err != nil {
		return nil, "", "", nil, err
	}
	if !pathWithin(resolvedBase, resolvedTarget) || resolvedTarget == resolvedBase {
		return nil, "", "", nil, errors.New("access denied: path outside server directory")
	}
	validatedParent, err := validatePath(basePath, filepath.Dir(resolvedTarget))
	if err != nil {
		return nil, "", "", nil, err
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return nil, "", "", nil, err
	}
	candidate := filepath.Join(validatedParent, filepath.Base(resolvedTarget))
	rel, err := filepath.Rel(realBase, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		_ = root.Close()
		return nil, "", "", nil, errors.New("access denied: path outside server directory")
	}
	if err := checkProtectedTarget(basePath, relativePath, candidate); err != nil {
		_ = root.Close()
		return nil, "", "", nil, err
	}
	linfo, err := root.Lstat(rel)
	if err != nil {
		_ = root.Close()
		return nil, "", "", nil, err
	}
	return root, realBase, rel, linfo, nil
}

func (m *Manager) DeleteFile(serverID, relativePath string) error {
	root, realBase, rel, linfo, err := m.resolveDeleteTarget(serverID, relativePath)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if linfo.Mode()&os.ModeSymlink != 0 {
		// Unlink the symlink itself without following or touching its target.
		if err := root.Remove(rel); err != nil {
			return err
		}
		log.Info("symlink unlinked", "path", filepath.Join(realBase, rel))
		return nil
	}
	targetAbs := filepath.Join(realBase, rel)
	if linfo.IsDir() {
		if containsProtectedDescendant(targetAbs, filepath.ToSlash(rel)) {
			return errProtectedInternalPath
		}
		err = root.RemoveAll(rel)
	} else {
		err = root.Remove(rel)
	}
	if err != nil {
		return err
	}
	log.Info("file deleted", "path", targetAbs)
	return nil
}

// RemoveEmptyDir removes an empty directory under the server root (used by SFTP Rmdir).
func (m *Manager) RemoveEmptyDir(serverID, relativePath string) error {
	root, realBase, rel, linfo, err := m.resolveDeleteTarget(serverID, relativePath)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if linfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if !linfo.IsDir() {
		return errors.New("not a directory")
	}
	if err := root.Remove(rel); err != nil {
		return err
	}
	log.Info("empty directory removed", "path", filepath.Join(realBase, rel))
	return nil
}

func (m *Manager) Mkdir(serverID, relativePath string) error {
	return m.CreateDirectory(serverID, relativePath)
}

func (m *Manager) CreateDirectory(serverID, relativePath string) error {
	if isRootRelativePath(relativePath) {
		return errInvalidServerRootPath
	}
	validated, err := m.ResolvePath(serverID, relativePath)
	if err != nil {
		return err
	}
	if err := fsperm.MkdirAll(m.Root(serverID)); err != nil {
		return err
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(realBase, validated)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}
	if err := mkdirAllInServerRoot(root, rel); err != nil {
		return err
	}
	log.Info("directory created", "path", validated)
	return nil
}

func (m *Manager) Rename(serverID, source, dest string) error {
	return m.MoveFile(serverID, source, dest)
}

func (m *Manager) MoveFile(serverID, sourcePath, destPath string) error {
	if isRootRelativePath(sourcePath) || isRootRelativePath(destPath) {
		return errInvalidServerRootPath
	}
	valSrc, valDst, err := m.resolvePair(serverID, sourcePath, destPath)
	if err != nil {
		return err
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	relSrc, err := filepath.Rel(realBase, valSrc)
	if err != nil || relSrc == "." || relSrc == ".." || strings.HasPrefix(relSrc, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}
	relDst, err := filepath.Rel(realBase, valDst)
	if err != nil || relDst == "." || relDst == ".." || strings.HasPrefix(relDst, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}
	srcInfo, err := root.Lstat(relSrc)
	if err != nil {
		return err
	}
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if srcInfo.IsDir() {
		if containsProtectedDescendant(filepath.Join(realBase, relSrc), filepath.ToSlash(relSrc)) {
			return errProtectedInternalPath
		}
	}
	if parent := filepath.Dir(relDst); parent != "." {
		if err := mkdirAllInServerRoot(root, parent); err != nil {
			return err
		}
	}
	if dstInfo, dstErr := root.Lstat(relDst); dstErr == nil && dstInfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if err := root.Rename(relSrc, relDst); err != nil {
		return err
	}
	log.Info("file moved", "from", valSrc, "to", valDst)
	return nil
}

func (m *Manager) CopyFile(serverID, sourcePath, destPath string) error {
	if isRootRelativePath(sourcePath) || isRootRelativePath(destPath) {
		return errInvalidServerRootPath
	}
	fullSource, fullDest, err := m.resolvePair(serverID, sourcePath, destPath)
	if err != nil {
		return err
	}
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	relSrc, err := filepath.Rel(realBase, fullSource)
	if err != nil || relSrc == "." || relSrc == ".." || strings.HasPrefix(relSrc, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}
	relDst, err := filepath.Rel(realBase, fullDest)
	if err != nil || relDst == "." || relDst == ".." || strings.HasPrefix(relDst, ".."+string(os.PathSeparator)) {
		return errors.New("access denied: path outside server directory")
	}

	linfo, err := root.Lstat(relSrc)
	if err != nil {
		return err
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if err := rejectSymlinkComponentsInRoot(root, relDst); err != nil {
		return err
	}
	if linfo.IsDir() {
		if isSameOrDescendantPath(fullSource, fullDest) {
			return errors.New("cannot copy directory into itself")
		}
		var entries int
		var totalBytes int64
		return copyDirInServerRoot(root, relSrc, relDst, sourcePath, true, &entries, &totalBytes)
	}
	var totalBytes int64
	return copyFileInServerRoot(root, relSrc, relDst, &totalBytes)
}

func rejectSymlinkComponentsInRoot(root *os.Root, rel string) error {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := ""
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if cur == "" {
			cur = p
		} else {
			cur = filepath.Join(cur, p)
		}
		st, err := root.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
	}
	return nil
}

func isSameOrDescendantPath(src, dst string) bool {
	absSrc, err1 := filepath.Abs(src)
	absDst, err2 := filepath.Abs(dst)
	if err1 != nil || err2 != nil {
		return false
	}
	if realSrc, err := filepath.EvalSymlinks(absSrc); err == nil {
		absSrc = realSrc
	}
	if realDst, err := filepath.EvalSymlinks(absDst); err == nil {
		absDst = realDst
	}
	if runtime.GOOS == "windows" {
		absSrc = strings.ToLower(absSrc)
		absDst = strings.ToLower(absDst)
	}
	return pathWithin(absSrc, absDst)
}

func copyDirInServerRoot(root *os.Root, srcRel, dstRel, relPrefix string, skipProtected bool, entryCount *int, totalBytes *int64) error {
	st, err := root.Lstat(srcRel)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if err := mkdirAllInServerRoot(root, dstRel); err != nil {
		return err
	}

	var walk func(curRel string) error
	walk = func(curRel string) error {
		curSrc := srcRel
		curDst := dstRel
		if curRel != "" {
			curSrc = filepath.Join(srcRel, curRel)
			curDst = filepath.Join(dstRel, curRel)
		}
		dirFile, err := root.Open(curSrc)
		if err != nil {
			return err
		}
		entries, readErr := dirFile.ReadDir(-1)
		_ = dirFile.Close()
		if readErr != nil {
			return readErr
		}
		for _, e := range entries {
			if e.Type()&os.ModeSymlink != 0 {
				return errSymlinkNotAllowed
			}
			entryRel := e.Name()
			if curRel != "" {
				entryRel = filepath.Join(curRel, e.Name())
			}
			logicalRel := filepath.ToSlash(filepath.Join(relPrefix, entryRel))
			if skipProtected && IsProtectedInternalPath(logicalRel) {
				continue
			}
			*entryCount++
			if *entryCount > maxCopyEntries {
				return errors.New("copy exceeds maximum entry limit")
			}
			childSrc := filepath.Join(curSrc, e.Name())
			childDst := filepath.Join(curDst, e.Name())
			childSt, statErr := root.Lstat(childSrc)
			if statErr != nil {
				return statErr
			}
			if childSt.Mode()&os.ModeSymlink != 0 {
				return errSymlinkNotAllowed
			}
			if childSt.IsDir() {
				if err := mkdirAllInServerRoot(root, childDst); err != nil {
					return err
				}
				if err := walk(entryRel); err != nil {
					return err
				}
			} else {
				if err := copyFileInServerRoot(root, childSrc, childDst, totalBytes); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk("")
}

func copyFileInServerRoot(root *os.Root, srcRel, dstRel string, totalBytes *int64) error {
	st, err := root.Lstat(srcRel)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if st.Size() > maxFileSize {
		return errors.New("file too large")
	}
	if parent := filepath.Dir(dstRel); parent != "." && parent != "" {
		if err := mkdirAllInServerRoot(root, parent); err != nil {
			return err
		}
	}
	if dstSt, dstErr := root.Lstat(dstRel); dstErr == nil {
		if dstSt.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
	} else if !os.IsNotExist(dstErr) {
		return dstErr
	}
	in, err := root.Open(srcRel)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	remaining := maxFileSize - *totalBytes
	if remaining < 0 {
		return errors.New("copy exceeds maximum size limit")
	}
	out, err := root.OpenFile(dstRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fsperm.File)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(in, remaining+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = root.Remove(dstRel)
		return copyErr
	}
	if written > remaining {
		_ = root.Remove(dstRel)
		return errors.New("file too large")
	}
	if closeErr != nil {
		return closeErr
	}
	*totalBytes += written
	_ = root.Chmod(dstRel, fsperm.File)
	log.Info("file copied", "from", srcRel, "to", dstRel)
	return nil
}

func copyFileBetweenRoots(srcRoot *os.Root, srcRel string, dstRoot *os.Root, dstRel string) error {
	st, err := srcRoot.Lstat(srcRel)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if st.Size() > maxFileSize {
		return errors.New("file too large")
	}
	if parent := filepath.Dir(dstRel); parent != "." && parent != "" {
		if err := mkdirAllInServerRoot(dstRoot, parent); err != nil {
			return err
		}
	}
	if dstSt, dstErr := dstRoot.Lstat(dstRel); dstErr == nil {
		if dstSt.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
	} else if !os.IsNotExist(dstErr) {
		return dstErr
	}
	in, err := srcRoot.Open(srcRel)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := dstRoot.OpenFile(dstRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fsperm.File)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(in, maxFileSize+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = dstRoot.Remove(dstRel)
		return copyErr
	}
	if written > maxFileSize {
		_ = dstRoot.Remove(dstRel)
		return errors.New("file too large")
	}
	if closeErr != nil {
		return closeErr
	}
	_ = dstRoot.Chmod(dstRel, fsperm.File)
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
