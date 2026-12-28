package file

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

const (
	maxZipFileCount        = 10000
	maxZipExtractionTime   = 5 * time.Minute
	maxZipCompressionRatio = 100
	maxZipUncompressedSize = 512 * 1024 * 1024
	maxZipOutputSize       = 100 * 1024 * 1024
)

var (
	errZipOutputLimitExceeded = errors.New("compressed archive exceeds size limit")
	// Bound concurrent Compress operations so parallel RPC handlers cannot
	// multiply in-memory archive buffers into host OOM.
	compressSem = make(chan struct{}, 2)
)

type limitedZipWriter struct {
	w        io.Writer
	written  int64
	maxBytes int64
}

func (l *limitedZipWriter) Write(p []byte) (int, error) {
	if l.maxBytes > 0 && l.written+int64(len(p)) > l.maxBytes {
		return 0, errZipOutputLimitExceeded
	}
	n, err := l.w.Write(p)
	l.written += int64(n)
	return n, err
}

type zipBuilder struct {
	buf               *bytes.Buffer
	zw                *zip.Writer
	basePath          string
	realBase          string
	root              *os.Root
	entryCount        int
	totalUncompressed int64
	maxUncompressed   int64
	maxOutput         int64
}

func (zb *zipBuilder) addFile(relFromBase, zipName string) error {
	st, err := zb.root.Lstat(relFromBase)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	if st.IsDir() {
		return nil
	}
	zb.entryCount++
	if zb.entryCount > maxZipFileCount {
		return fmt.Errorf("too many files to compress (max %d)", maxZipFileCount)
	}
	maxOut := zb.maxOutput
	if maxOut <= 0 {
		maxOut = maxZipOutputSize
	}
	maxUncomp := zb.maxUncompressed
	if maxUncomp <= 0 {
		maxUncomp = maxZipUncompressedSize
	}
	if int64(zb.buf.Len()) > maxOut {
		return errZipOutputLimitExceeded
	}
	remainingUncomp := maxUncomp - zb.totalUncompressed
	if remainingUncomp < 0 {
		return errZipOutputLimitExceeded
	}
	f, err := zb.root.Open(relFromBase)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w, err := zb.zw.Create(filepath.ToSlash(zipName))
	if err != nil {
		return err
	}
	written, err := io.Copy(w, io.LimitReader(f, remainingUncomp+1))
	if err != nil {
		return err
	}
	zb.totalUncompressed += written
	if zb.totalUncompressed > maxUncomp || int64(zb.buf.Len()) > maxOut {
		return errZipOutputLimitExceeded
	}
	return nil
}

func (zb *zipBuilder) addPath(rel string) error {
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	if IsProtectedInternalPath(rel) {
		return errProtectedInternalPath
	}
	abs := filepath.Join(zb.basePath, filepath.FromSlash(rel))
	validated, err := validatePath(zb.basePath, abs)
	if err != nil {
		return err
	}
	if err := checkProtectedTarget(zb.basePath, rel, validated); err != nil {
		return err
	}
	linfo, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	relFromBase, err := filepath.Rel(zb.realBase, validated)
	if err != nil {
		return err
	}
	if !linfo.IsDir() {
		return zb.addFile(relFromBase, filepath.Base(rel))
	}
	zipPrefix := filepath.Base(rel)
	if zipPrefix == "." || zipPrefix == "/" || zipPrefix == "" {
		zipPrefix = ""
	}
	return zb.walkDir(relFromBase, zipPrefix)
}

func (zb *zipBuilder) walkDir(relDir, zipPrefix string) error {
	absDir := zb.realBase
	if relDir != "." && relDir != "" {
		absDir = filepath.Join(zb.realBase, relDir)
	}
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
		childRel := entry.Name()
		if relDir != "." && relDir != "" {
			childRel = filepath.Join(relDir, entry.Name())
		}
		if IsProtectedInternalPath(childRel) {
			continue
		}
		st, err := zb.root.Lstat(childRel)
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
		childZip := entry.Name()
		if zipPrefix != "" {
			childZip = filepath.Join(zipPrefix, entry.Name())
		}
		if st.IsDir() {
			if err := zb.walkDir(childRel, childZip); err != nil {
				return err
			}
			continue
		}
		if err := zb.addFile(childRel, childZip); err != nil {
			return err
		}
	}
	return nil
}

func zipArchiveName(paths []string) string {
	if len(paths) == 1 {
		base := filepath.Base(paths[0])
		if base != "" && base != "." && base != "/" {
			return base + ".zip"
		}
	}
	return "files.zip"
}

func (m *Manager) Compress(serverID string, paths []string) (string, []byte, error) {
	return m.compressWithLimits(serverID, paths, maxZipUncompressedSize, maxZipOutputSize)
}

func (m *Manager) compressWithLimits(serverID string, paths []string, maxUncompressed, maxOutput int64) (string, []byte, error) {
	if len(paths) == 0 {
		return "", nil, errors.New("no paths to compress")
	}
	compressSem <- struct{}{}
	defer func() { <-compressSem }()

	basePath := m.Root(serverID)
	root, realBase, err := m.openServerRoot(serverID)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = root.Close() }()

	var buf bytes.Buffer
	lw := &limitedZipWriter{w: &buf, maxBytes: maxOutput}
	zw := zip.NewWriter(lw)
	zb := &zipBuilder{
		buf:             &buf,
		zw:              zw,
		basePath:        basePath,
		realBase:        realBase,
		root:            root,
		maxUncompressed: maxUncompressed,
		maxOutput:       maxOutput,
	}
	for _, p := range paths {
		if err := zb.addPath(p); err != nil {
			_ = zw.Close()
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	if maxOutput > 0 && int64(buf.Len()) > maxOutput {
		return "", nil, errZipOutputLimitExceeded
	}
	name := zipArchiveName(paths)
	log.Info("files compressed", "server", serverID, "entries", zb.entryCount, "bytes", buf.Len())
	return name, buf.Bytes(), nil
}

func (m *Manager) ExtractZip(serverID, targetPath string, zipData []byte, clearExisting bool) error {
	if len(zipData) == 0 {
		return errors.New("empty zip")
	}
	return m.extractZipReader(serverID, targetPath, bytes.NewReader(zipData), int64(len(zipData)), clearExisting)
}

func (m *Manager) ExtractZipFile(serverID, targetPath, zipRelativePath string, clearExisting bool) error {
	_, zipAbs, err := m.resolve(serverID, zipRelativePath)
	if err != nil {
		return err
	}
	info, err := os.Lstat(zipAbs)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errSymlinkNotAllowed
	}
	f, err := os.Open(zipAbs)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return m.extractZipReader(serverID, targetPath, f, info.Size(), clearExisting)
}

func validateZipEntryRel(targetPath, rawName string) (cleanRel string, skip bool, err error) {
	if rawName == "" || strings.ContainsRune(rawName, '\x00') {
		return "", false, fmt.Errorf("invalid path in ZIP: %q", rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, `\`) || strings.Contains(rawName, `\`) || strings.Contains(rawName, ":") {
		return "", false, fmt.Errorf("invalid path in ZIP: %s", rawName)
	}
	normalized := filepath.ToSlash(filepath.Clean(rawName))
	if normalized == "." {
		return "", true, nil
	}
	if strings.HasPrefix(normalized, "..") || filepath.IsAbs(normalized) || strings.Contains(normalized, ":") {
		return "", false, fmt.Errorf("invalid path in ZIP: %s", rawName)
	}
	serverRel := filepath.ToSlash(filepath.Join(targetPath, normalized))
	if IsProtectedInternalPath(serverRel) {
		return "", false, fmt.Errorf("%w: %s", errProtectedInternalPath, rawName)
	}
	return filepath.FromSlash(normalized), false, nil
}

func mkdirAllInZipRoot(root *os.Root, stageDir, rel string) error {
	if rel == "" || rel == "." {
		return nil
	}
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
				return errSymlinkNotAllowed
			}
			if !info.IsDir() {
				return fmt.Errorf("path component is not a directory: %s", cur)
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err := root.Mkdir(cur, fsperm.Dir); err != nil {
			return err
		}
		fsperm.ChmodDir(filepath.Join(stageDir, cur))
	}
	return nil
}

func extractZipEntryToStage(
	stageRoot *os.Root,
	stageDir, targetPath string,
	f *zip.File,
	archiveSize int64,
	totalWritten *int64,
) error {
	if f.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", errSymlinkNotAllowed, f.Name)
	}
	rel, skip, err := validateZipEntryRel(targetPath, f.Name)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}
	if f.FileInfo().IsDir() {
		return mkdirAllInZipRoot(stageRoot, stageDir, rel)
	}
	parentRel := filepath.Dir(rel)
	if parentRel != "." && parentRel != "" {
		if err := mkdirAllInZipRoot(stageRoot, stageDir, parentRel); err != nil {
			return err
		}
	}

	remainingSize := maxZipUncompressedSize - *totalWritten
	if remainingSize < 0 {
		return errors.New("ZIP contents exceed the maximum allowed size")
	}
	allowed := remainingSize
	if archiveSize > 0 {
		maxByRatio := archiveSize * maxZipCompressionRatio
		if maxByRatio < 0 {
			maxByRatio = maxZipUncompressedSize
		}
		remainingRatio := maxByRatio - *totalWritten
		if remainingRatio < 0 {
			return errors.New("ZIP compression ratio is suspiciously high")
		}
		if remainingRatio < allowed {
			allowed = remainingRatio
		}
	}

	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	out, err := stageRoot.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fsperm.File)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(rc, allowed+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if written > allowed {
		if *totalWritten+written > maxZipUncompressedSize {
			return errors.New("ZIP contents exceed the maximum allowed size")
		}
		return errors.New("ZIP compression ratio is suspiciously high")
	}
	if closeErr != nil {
		return closeErr
	}
	fsperm.ChmodFile(filepath.Join(stageDir, rel))
	*totalWritten += written
	return nil
}

func checkDestPathCreatable(basePath, destDir string) error {
	cur := destDir
	for {
		st, err := os.Lstat(cur)
		if err == nil {
			if st.Mode()&os.ModeSymlink != 0 {
				return errSymlinkNotAllowed
			}
			if !st.IsDir() {
				return fmt.Errorf("destination path blocked by file: %s", cur)
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		if cur == basePath {
			return nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return nil
		}
		cur = parent
	}
}

func checkMergeCompatibility(stageDir, destDir string) error {
	return filepath.Walk(stageDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(stageDir, path)
		if err != nil || rel == "." {
			return err
		}
		dst := filepath.Join(destDir, rel)
		dstInfo, statErr := os.Lstat(dst)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				return nil
			}
			return statErr
		}
		if dstInfo.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
		if info.IsDir() != dstInfo.IsDir() {
			return fmt.Errorf("extraction conflict at %s", rel)
		}
		return nil
	})
}

func mergeStageIntoDest(stageDir, destDir string) error {
	stageRoot, err := os.OpenRoot(stageDir)
	if err != nil {
		return err
	}
	defer func() { _ = stageRoot.Close() }()

	if err := fsperm.MkdirAll(destDir); err != nil {
		return err
	}
	destRoot, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer func() { _ = destRoot.Close() }()

	return filepath.Walk(stageDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(stageDir, path)
		if err != nil || rel == "." {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
		if info.IsDir() {
			return mkdirAllInServerRoot(destRoot, rel)
		}
		return copyFileBetweenRoots(stageRoot, rel, destRoot, rel)
	})
}

func restoreProtectedFilesFromBackup(backupDir, destDir, relPrefix string) error {
	var walk func(curRel string) error
	walk = func(curRel string) error {
		curSrc := backupDir
		if curRel != "" {
			curSrc = filepath.Join(backupDir, curRel)
		}
		entries, err := os.ReadDir(curSrc)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		for _, e := range entries {
			if e.Type()&os.ModeSymlink != 0 {
				continue
			}
			entryRel := e.Name()
			if curRel != "" {
				entryRel = filepath.Join(curRel, e.Name())
			}
			logicalRel := filepath.ToSlash(filepath.Join(relPrefix, entryRel))
			if e.IsDir() {
				if err := walk(entryRel); err != nil {
					return err
				}
				continue
			}
			if !IsProtectedInternalPath(logicalRel) {
				continue
			}
			srcPath := filepath.Join(backupDir, entryRel)
			dstPath := filepath.Join(destDir, entryRel)
			if err := fsperm.MkdirAll(filepath.Dir(dstPath)); err != nil {
				return err
			}
			if err := fsperm.CopyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
		return nil
	}
	return walk("")
}

func swapDirWithRollback(stageDir, destDir, relPrefix string) error {
	if err := fsperm.MkdirAll(filepath.Dir(destDir)); err != nil {
		return err
	}
	_, statErr := os.Lstat(destDir)
	if os.IsNotExist(statErr) {
		return os.Rename(stageDir, destDir)
	}
	if statErr != nil {
		return statErr
	}
	backupDir := filepath.Join(filepath.Dir(destDir), fmt.Sprintf(".aelion-extract-prev-%d", time.Now().UnixNano()))
	if err := os.Rename(destDir, backupDir); err != nil {
		return err
	}
	if err := os.Rename(stageDir, destDir); err != nil {
		_ = os.Rename(backupDir, destDir)
		return err
	}
	if err := restoreProtectedFilesFromBackup(backupDir, destDir, relPrefix); err != nil {
		_ = os.RemoveAll(destDir)
		_ = os.Rename(backupDir, destDir)
		return err
	}
	_ = os.RemoveAll(backupDir)
	return nil
}

func replaceRootContentsWithRollback(stageDir, destDir string) error {
	backupDir, err := os.MkdirTemp(filepath.Dir(destDir), ".aelion-extract-prev-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(backupDir) }()

	existing, err := os.ReadDir(destDir)
	if err != nil {
		return err
	}
	movedExisting := make([]string, 0, len(existing))
	for _, entry := range existing {
		name := entry.Name()
		if IsProtectedInternalPath(name) {
			continue
		}
		src := filepath.Join(destDir, name)
		dst := filepath.Join(backupDir, name)
		if err := os.Rename(src, dst); err != nil {
			for _, prev := range movedExisting {
				_ = os.Rename(filepath.Join(backupDir, prev), filepath.Join(destDir, prev))
			}
			return err
		}
		movedExisting = append(movedExisting, name)
	}

	staged, err := os.ReadDir(stageDir)
	if err != nil {
		for _, prev := range movedExisting {
			_ = os.Rename(filepath.Join(backupDir, prev), filepath.Join(destDir, prev))
		}
		return err
	}
	placed := make([]string, 0, len(staged))
	for _, entry := range staged {
		name := entry.Name()
		if err := os.Rename(filepath.Join(stageDir, name), filepath.Join(destDir, name)); err != nil {
			for _, p := range placed {
				_ = os.RemoveAll(filepath.Join(destDir, p))
			}
			for _, prev := range movedExisting {
				_ = os.Rename(filepath.Join(backupDir, prev), filepath.Join(destDir, prev))
			}
			return err
		}
		placed = append(placed, name)
	}
	if err := restoreProtectedFilesFromBackup(backupDir, destDir, ""); err != nil {
		for _, p := range placed {
			_ = os.RemoveAll(filepath.Join(destDir, p))
		}
		for _, prev := range movedExisting {
			_ = os.Rename(filepath.Join(backupDir, prev), filepath.Join(destDir, prev))
		}
		return err
	}
	return nil
}

func (m *Manager) extractZipReader(serverID, targetPath string, r io.ReaderAt, size int64, clearExisting bool) error {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return err
	}
	basePath := m.Root(serverID)
	destDir := filepath.Join(basePath, filepath.FromSlash(targetPath))
	validatedDest, err := validatePath(basePath, destDir)
	if err != nil {
		return err
	}
	if err := checkProtectedTarget(basePath, targetPath, validatedDest); err != nil {
		return err
	}
	if err := checkDestPathCreatable(basePath, validatedDest); err != nil {
		return err
	}

	// Validate ZIP structure BEFORE mutating or clearing destination directory.
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return err
	}

	realBase, err := filepath.EvalSymlinks(basePath)
	if err != nil {
		realBase, _ = filepath.Abs(basePath)
	}
	stageParent := filepath.Dir(validatedDest)
	if validatedDest == realBase {
		stageParent = filepath.Dir(realBase)
	} else {
		if err := fsperm.MkdirAll(stageParent); err != nil {
			return err
		}
	}
	stageDir, err := os.MkdirTemp(stageParent, ".aelion-extract-stage-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stageDir) }()
	fsperm.ChmodDir(stageDir)

	stageRoot, err := os.OpenRoot(stageDir)
	if err != nil {
		return err
	}

	deadline := time.Now().Add(maxZipExtractionTime)
	var extractedCount int
	var totalWritten int64
	for _, f := range zr.File {
		if time.Now().After(deadline) {
			_ = stageRoot.Close()
			return errors.New("ZIP extraction timed out")
		}
		extractedCount++
		if extractedCount > maxZipFileCount {
			_ = stageRoot.Close()
			return fmt.Errorf("ZIP contains too many files (max %d)", maxZipFileCount)
		}
		if err := extractZipEntryToStage(stageRoot, stageDir, targetPath, f, size, &totalWritten); err != nil {
			_ = stageRoot.Close()
			return err
		}
	}
	if err := stageRoot.Close(); err != nil {
		return err
	}

	if clearExisting {
		if validatedDest == realBase {
			if err := replaceRootContentsWithRollback(stageDir, validatedDest); err != nil {
				return err
			}
		} else {
			if err := swapDirWithRollback(stageDir, validatedDest, filepath.ToSlash(targetPath)); err != nil {
				return err
			}
		}
	} else {
		if err := fsperm.MkdirAll(validatedDest); err != nil {
			return err
		}
		if err := checkMergeCompatibility(stageDir, validatedDest); err != nil {
			return err
		}
		if err := mergeStageIntoDest(stageDir, validatedDest); err != nil {
			return err
		}
	}

	log.Info("zip extracted", "server", serverID, "target", targetPath, "entries", extractedCount, "bytes", totalWritten, "clearExisting", clearExisting)
	return nil
}
