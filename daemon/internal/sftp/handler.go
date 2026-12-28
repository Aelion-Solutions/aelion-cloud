package sftp

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
	"github.com/pkg/sftp"
)

// maxSFTPFileSize matches the File Manager single-file size cap (512 MiB).
// Overridable in tests.
var maxSFTPFileSize int64 = 512 * 1024 * 1024

type sftpHandler struct {
	username string
	server   *Server
	jails    []Jail
}

func (h *sftpHandler) currentJails() []Jail {
	if h.server != nil && h.username != "" {
		acct, ok := h.server.accountByUsername(h.username)
		if !ok {
			return nil
		}
		return acct.Jails
	}
	return h.jails
}

type resolved struct {
	root bool
	jail *Jail
	rel  string
}

func (h *sftpHandler) resolve(p string) (resolved, error) {
	rel, err := cleanRel(p)
	if err != nil {
		return resolved{}, err
	}
	if rel == "" {
		return resolved{root: true}, nil
	}
	folder, rest, _ := strings.Cut(rel, "/")
	jails := h.currentJails()
	for i := range jails {
		if jails[i].Folder == folder {
			return resolved{jail: &jails[i], rel: rest}, nil
		}
	}
	return resolved{}, fmt.Errorf("not found")
}

func (h *sftpHandler) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	loc, err := h.resolve(r.Filepath)
	if err != nil {
		return nil, err
	}
	if loc.root || loc.rel == "" {
		return nil, fmt.Errorf("is a directory")
	}
	if file.IsProtectedInternalPath(loc.rel) {
		return nil, fmt.Errorf("access denied: protected internal file")
	}
	if _, err := resolveAbs(loc.jail.ServerID, loc.rel); err != nil {
		return nil, err
	}
	serverRootAbs, err := resolveAbs(loc.jail.ServerID, "")
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(serverRootAbs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	nativeRel := filepath.FromSlash(loc.rel)
	st, err := root.Lstat(nativeRel)
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("symlinks are not allowed")
	}
	if st.IsDir() {
		return nil, fmt.Errorf("is a directory")
	}
	return root.Open(nativeRel)
}

func (h *sftpHandler) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	loc, err := h.resolve(r.Filepath)
	if err != nil {
		return nil, err
	}
	if loc.root || loc.jail == nil || !loc.jail.Writable {
		return nil, fmt.Errorf("permission denied")
	}
	if loc.rel == "" {
		return nil, fmt.Errorf("is a directory")
	}
	if file.IsProtectedInternalPath(loc.rel) {
		return nil, fmt.Errorf("access denied: protected internal file")
	}
	if _, err := resolveAbs(loc.jail.ServerID, loc.rel); err != nil {
		return nil, err
	}
	serverRootAbs, err := resolveAbs(loc.jail.ServerID, "")
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(serverRootAbs)
	if err != nil {
		return nil, err
	}

	nativeRel := filepath.FromSlash(loc.rel)
	if parent := filepath.Dir(nativeRel); parent != "." && parent != "" {
		if err := mkdirAllInRoot(root, parent); err != nil {
			_ = root.Close()
			return nil, err
		}
	}
	if st, statErr := root.Lstat(nativeRel); statErr == nil && st.Mode()&os.ModeSymlink != 0 {
		_ = root.Close()
		return nil, fmt.Errorf("symlinks are not allowed")
	}

	if file.IsServerPropertiesPath(loc.rel) && file.IsProxyManagedServerRoot(root) {
		var initial []byte
		pf := r.Pflags()
		if !pf.Trunc {
			if existing, openErr := root.Open(nativeRel); openErr == nil {
				initial, _ = io.ReadAll(io.LimitReader(existing, 256*1024))
				_ = existing.Close()
			}
		}
		return &proxyModePropertiesWriter{
			root:       root,
			rel:        nativeRel,
			buf:        initial,
			maxSize:    256 * 1024,
			appendMode: pf.Append,
		}, nil
	}

	defer func() { _ = root.Close() }()
	flags := openFlags(r.Pflags())
	f, err := root.OpenFile(nativeRel, flags, 0o644)
	if err != nil {
		return nil, err
	}
	return &boundedFileWriter{
		f:          f,
		maxSize:    maxSFTPFileSize,
		appendMode: flags&os.O_APPEND != 0,
	}, nil
}

type proxyModePropertiesWriter struct {
	mu         sync.Mutex
	root       *os.Root
	rel        string
	buf        []byte
	maxSize    int64
	appendMode bool
	closed     bool
}

func (w *proxyModePropertiesWriter) WriteAt(p []byte, off int64) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if off < 0 {
		return 0, fmt.Errorf("invalid negative write offset")
	}
	if w.appendMode {
		off = int64(len(w.buf))
	}
	end := off + int64(len(p))
	if end > w.maxSize {
		return 0, fmt.Errorf("file size exceeds maximum limit (%d bytes)", w.maxSize)
	}
	if int(end) > len(w.buf) {
		grown := make([]byte, end)
		copy(grown, w.buf)
		w.buf = grown
	}
	copy(w.buf[off:], p)
	return len(p), nil
}

func (w *proxyModePropertiesWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	defer func() { _ = w.root.Close() }()
	if file.PropertiesRequestsOnlineModeTrue(w.buf) {
		return file.ErrOnlineModeBlocked
	}
	f, err := w.root.OpenFile(w.rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(w.buf)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func mkdirAllInRoot(root *os.Root, rel string) error {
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
		info, err := root.Lstat(cur)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlinks are not allowed")
			}
			if !info.IsDir() {
				return fmt.Errorf("path component is not a directory")
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err := root.Mkdir(cur, 0o755); err != nil {
			return err
		}
	}
	return nil
}

type boundedFileWriter struct {
	mu         sync.Mutex
	f          *os.File
	maxSize    int64
	appendMode bool
}

func (w *boundedFileWriter) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("invalid negative write offset")
	}
	if w.appendMode {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.maxSize > 0 {
			st, err := w.f.Stat()
			if err != nil {
				return 0, err
			}
			if st.Size() > w.maxSize || int64(len(p)) > w.maxSize-st.Size() {
				return 0, fmt.Errorf("file size exceeds maximum limit (%d bytes)", w.maxSize)
			}
		}
		// Go's (*os.File).WriteAt explicitly rejects files opened with O_APPEND;
		// Write appends atomically via the OS kernel O_APPEND descriptor.
		return w.f.Write(p)
	}
	if w.maxSize > 0 {
		if off > w.maxSize || int64(len(p)) > w.maxSize-off {
			return 0, fmt.Errorf("file size exceeds maximum limit (%d bytes)", w.maxSize)
		}
	}
	return w.f.WriteAt(p, off)
}

func (w *boundedFileWriter) Close() error {
	return w.f.Close()
}

func (h *sftpHandler) Filecmd(r *sftp.Request) error {
	loc, err := h.resolve(r.Filepath)
	if err != nil {
		return err
	}
	if loc.root {
		return fmt.Errorf("permission denied")
	}
	switch r.Method {
	case "Setstat":
		if loc.jail == nil || !loc.jail.Writable || loc.rel == "" {
			return fmt.Errorf("permission denied")
		}
		return applySetstat(loc.jail.ServerID, loc.rel, r)
	case "Rename":
		if loc.jail == nil || !loc.jail.Writable || loc.rel == "" {
			return fmt.Errorf("permission denied")
		}
		target, err := h.resolve(r.Target)
		if err != nil {
			return err
		}
		if target.root || target.jail == nil || target.jail.ServerID != loc.jail.ServerID || target.rel == "" {
			return fmt.Errorf("invalid rename target")
		}
		return file.Default.Rename(loc.jail.ServerID, loc.rel, target.rel)
	case "Rmdir":
		if loc.jail == nil || !loc.jail.Writable || loc.rel == "" {
			return fmt.Errorf("permission denied")
		}
		return file.Default.RemoveEmptyDir(loc.jail.ServerID, loc.rel)
	case "Remove":
		if loc.jail == nil || !loc.jail.Writable || loc.rel == "" {
			return fmt.Errorf("permission denied")
		}
		return file.Default.Remove(loc.jail.ServerID, loc.rel)
	case "Mkdir":
		if loc.jail == nil || !loc.jail.Writable || loc.rel == "" {
			return fmt.Errorf("permission denied")
		}
		return file.Default.Mkdir(loc.jail.ServerID, loc.rel)
	case "Symlink":
		return fmt.Errorf("symlinks are not allowed")
	default:
		return fmt.Errorf("unsupported: %s", r.Method)
	}
}

func (h *sftpHandler) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	loc, err := h.resolve(r.Filepath)
	if err != nil {
		return nil, err
	}
	switch r.Method {
	case "List":
		if loc.root {
			jails := h.currentJails()
			infos := make([]os.FileInfo, 0, len(jails))
			now := time.Now()
			for _, j := range jails {
				infos = append(infos, dirInfo{name: j.Folder, mod: now})
			}
			return listerAt(infos), nil
		}
		entries, err := file.Default.List(loc.jail.ServerID, loc.rel)
		if err != nil {
			return nil, err
		}
		infos := make([]os.FileInfo, 0, len(entries))
		for _, e := range entries {
			infos = append(infos, entryInfo{e})
		}
		return listerAt(infos), nil
	case "Stat", "Lstat":
		if loc.root {
			return listerAt{dirInfo{name: "/", mod: time.Now()}}, nil
		}
		if loc.rel == "" {
			abs, err := resolveAbs(loc.jail.ServerID, "")
			if err != nil {
				return nil, err
			}
			fi, err := os.Lstat(abs)
			if err != nil {
				return nil, err
			}
			return listerAt{namedFileInfo{FileInfo: fi, name: loc.jail.Folder}}, nil
		}
		abs, err := resolveAbs(loc.jail.ServerID, loc.rel)
		if err != nil {
			return nil, err
		}
		fi, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}
		return listerAt{fi}, nil
	default:
		return nil, fmt.Errorf("unsupported: %s", r.Method)
	}
}

func sanitizeSFTPMode(perm os.FileMode, isDir bool) os.FileMode {
	if isDir {
		return (perm & 0o755) | 0o700
	}
	return (perm & 0o644) | 0o600
}

func applySetstat(serverID, rel string, r *sftp.Request) error {
	if _, err := resolveAbs(serverID, rel); err != nil {
		return err
	}
	serverRootAbs, err := resolveAbs(serverID, "")
	if err != nil {
		return err
	}
	flags := r.AttrFlags()
	attrs := r.Attributes()
	if attrs == nil {
		return nil
	}
	root, err := os.OpenRoot(serverRootAbs)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if rel == "" {
		// Root jail directory itself: reject symlink if swapped.
		st, err := os.Lstat(serverRootAbs)
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed")
		}
		if flags.Permissions {
			if err := os.Chmod(serverRootAbs, sanitizeSFTPMode(attrs.FileMode().Perm(), true)); err != nil {
				return err
			}
		}
		if flags.Acmodtime {
			if err := os.Chtimes(serverRootAbs, time.Unix(int64(attrs.Atime), 0), attrs.ModTime()); err != nil {
				return err
			}
		}
		return nil
	}

	nativeRel := filepath.FromSlash(rel)
	st, err := root.Lstat(nativeRel)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlinks are not allowed")
	}
	if flags.Permissions {
		if err := root.Chmod(nativeRel, sanitizeSFTPMode(attrs.FileMode().Perm(), st.IsDir())); err != nil {
			return err
		}
	}
	if flags.Acmodtime {
		mtime := attrs.ModTime()
		atime := time.Unix(int64(attrs.Atime), 0)
		if err := root.Chtimes(nativeRel, atime, mtime); err != nil {
			return err
		}
	}
	if flags.Size {
		if maxSFTPFileSize > 0 && attrs.Size > uint64(maxSFTPFileSize) {
			return fmt.Errorf("file size exceeds maximum limit (%d bytes)", maxSFTPFileSize)
		}
		f, err := root.OpenFile(nativeRel, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		truncErr := f.Truncate(int64(attrs.Size))
		closeErr := f.Close()
		if truncErr != nil {
			return truncErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func openFlags(pf sftp.FileOpenFlags) int {
	flags := os.O_WRONLY
	if pf.Read && pf.Write {
		flags = os.O_RDWR
	} else if pf.Read {
		flags = os.O_RDONLY
	}
	if pf.Append {
		flags |= os.O_APPEND
	}
	if pf.Creat {
		flags |= os.O_CREATE
	}
	if pf.Trunc {
		flags |= os.O_TRUNC
	}
	if pf.Excl {
		flags |= os.O_EXCL
	}
	if !pf.Read && !pf.Write && !pf.Append && !pf.Creat && !pf.Trunc && !pf.Excl {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	return flags
}

func cleanRel(p string) (string, error) {
	raw := strings.TrimSpace(filepath.ToSlash(p))
	raw = strings.TrimPrefix(raw, "/")
	if raw == "" || raw == "." {
		return "", nil
	}
	if strings.Contains(raw, "\\") || strings.Contains(raw, "\x00") {
		return "", fmt.Errorf("invalid path")
	}
	parts := strings.Split(raw, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", fmt.Errorf("invalid path")
		}
		out = append(out, part)
	}
	return strings.Join(out, "/"), nil
}

func resolveAbs(serverID, rel string) (string, error) {
	abs, err := file.Default.ResolvePath(serverID, rel)
	if err != nil {
		return "", fmt.Errorf("path escapes sandbox")
	}
	return abs, nil
}

type listerAt []os.FileInfo

func (l listerAt) ListAt(ls []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(ls, l[offset:])
	if n < len(ls) {
		return n, io.EOF
	}
	return n, nil
}

type entryInfo struct {
	e file.Entry
}

func (i entryInfo) Name() string { return i.e.Name }
func (i entryInfo) Size() int64  { return i.e.Size }
func (i entryInfo) Mode() os.FileMode {
	if i.e.Type == "directory" {
		return os.ModeDir | 0o755
	}
	return 0o644
}
func (i entryInfo) ModTime() time.Time {
	if i.e.Modified == "" {
		return time.Now()
	}
	t, err := time.Parse(time.RFC3339, i.e.Modified)
	if err != nil {
		return time.Now()
	}
	return t
}
func (i entryInfo) IsDir() bool { return i.e.Type == "directory" }
func (i entryInfo) Sys() any    { return nil }

type dirInfo struct {
	name string
	mod  time.Time
}

func (d dirInfo) Name() string       { return d.name }
func (d dirInfo) Size() int64        { return 0 }
func (d dirInfo) Mode() os.FileMode  { return os.ModeDir | 0o755 }
func (d dirInfo) ModTime() time.Time { return d.mod }
func (d dirInfo) IsDir() bool        { return true }
func (d dirInfo) Sys() any           { return nil }

type namedFileInfo struct {
	os.FileInfo
	name string
}

func (n namedFileInfo) Name() string { return n.name }

var (
	_ sftp.FileReader = (*sftpHandler)(nil)
	_ sftp.FileWriter = (*sftpHandler)(nil)
	_ sftp.FileCmder  = (*sftpHandler)(nil)
	_ sftp.FileLister = (*sftpHandler)(nil)
)
