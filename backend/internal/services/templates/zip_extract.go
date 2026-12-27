// zip_extract.go ports extractZipToTemplate from file-manager.ts.
package templates

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxZipFileCount        = 10000
	maxZipExtractionTime   = 5 * time.Minute
	maxZipCompressionRatio = 100
	maxCompressZipBytes    = MaxFileSize
)

// ExtractZipToTemplate extracts zipPath into templateID/targetPath with security checks.
// All directory creation and file writes execute through an os.Root handle
// anchored at the validated destination directory to prevent Zip Slip and
// symlink traversal races.
func ExtractZipToTemplate(templateID, zipPath, targetPath string) error {
	if !IsPathSafe(templateID, targetPath) {
		return &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid target path"}
	}
	storageAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return err
	}
	destDir := filepath.Clean(filepath.Join(storageAbs, filepath.Base(templateID), filepath.FromSlash(targetPath)))
	if destDir != storageAbs && !strings.HasPrefix(destDir, storageAbs+string(filepath.Separator)) {
		return &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid target path"}
	}
	zipInfo, err := os.Stat(zipPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	destRoot, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer func() { _ = destRoot.Close() }()

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	state := &zipExtractState{
		destRoot: destRoot,
		destDir:  destDir,
		zipSize:  zipInfo.Size(),
		deadline: time.Now().Add(maxZipExtractionTime),
	}

	for _, f := range r.File {
		if err := extractZipEntry(f, state); err != nil {
			return err
		}
	}
	_ = os.Remove(zipPath)
	return nil
}

type zipExtractState struct {
	destRoot      *os.Root
	destDir       string
	zipSize       int64
	deadline      time.Time
	extracted     int
	declaredTotal uint64
	writtenTotal  int64
}

func extractZipEntry(f *zip.File, st *zipExtractState) error {
	if time.Now().After(st.deadline) {
		return &ZipSecurityError{Code: "EXTRACTION_TIMEOUT", Message: "ZIP extraction timed out"}
	}
	if err := validateZipEntryMode(f); err != nil {
		return err
	}
	cleanRel, skip, err := resolveSafeZipRelPath(st.destDir, f.Name)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}
	st.extracted++
	if st.extracted > maxZipFileCount {
		return &ZipSecurityError{Code: "FILE_COUNT_LIMIT", Message: fmt.Sprintf("ZIP contains too many files (max %d)", maxZipFileCount)}
	}
	if err := checkDeclaredZipSizes(f, st); err != nil {
		return err
	}
	if f.FileInfo().IsDir() {
		return mkdirAllInRoot(st.destRoot, cleanRel)
	}
	if ext := strings.ToLower(filepath.Ext(cleanRel)); ext != "" {
		if _, ok := AllowedExtensions[ext]; !ok {
			return &ZipSecurityError{Code: "INVALID_FILE", Message: "File type " + ext + " is not allowed in template archives"}
		}
	}
	return writeZipFileBounded(f, cleanRel, st)
}

func validateZipEntryMode(f *zip.File) error {
	mode := f.Mode()
	if mode&os.ModeSymlink != 0 {
		return &ZipSecurityError{Code: "INVALID_PATH", Message: "Symlinks are not allowed in ZIP archives"}
	}
	if mode&(os.ModeDevice|os.ModeCharDevice|os.ModeNamedPipe|os.ModeSocket) != 0 {
		return &ZipSecurityError{Code: "INVALID_PATH", Message: "Special files are not allowed in ZIP archives"}
	}
	return nil
}

func resolveSafeZipRelPath(destDir, rawName string) (string, bool, error) {
	if rawName == "" || strings.ContainsRune(rawName, '\x00') || strings.Contains(rawName, "..") {
		return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	slashed := strings.ReplaceAll(rawName, "\\", "/")
	if strings.HasPrefix(slashed, "/") || strings.Contains(slashed, ":") {
		return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	normalized := filepath.ToSlash(filepath.Clean(slashed))
	if normalized == "." {
		return "", true, nil
	}
	if normalized == ".." || strings.HasPrefix(normalized, "../") || filepath.IsAbs(normalized) {
		return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	if IsHiddenTemplatePath(normalized) {
		return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Hidden internal template entry is not allowed in ZIP: " + rawName}
	}
	segments := strings.Split(normalized, "/")
	if len(segments) > maxPathDepth {
		return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Path depth exceeds limit in ZIP: " + rawName}
	}
	for _, seg := range segments {
		for _, p := range dangerousFilenamePatterns {
			if p.MatchString(seg) {
				return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
			}
		}
	}
	cleanRel := filepath.FromSlash(normalized)
	target := filepath.Clean(filepath.Join(destDir, cleanRel))
	if target != destDir && !strings.HasPrefix(target, destDir+string(filepath.Separator)) {
		return "", false, &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	return cleanRel, false, nil
}

func mkdirAllInRoot(root *os.Root, rel string) error {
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
				return &ZipSecurityError{Code: "INVALID_PATH", Message: "Symlinks are not allowed in template paths"}
			}
			if !info.IsDir() {
				return fmt.Errorf("path component is not a directory: %s", cur)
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

func checkDeclaredZipSizes(f *zip.File, st *zipExtractState) error {
	declared := f.UncompressedSize64
	if declared > uint64(MaxFileSize) {
		return &ZipSecurityError{Code: "FILE_TOO_LARGE", Message: "ZIP entry exceeds maximum allowed file size"}
	}
	if declared > uint64(MaxTemplateSize)-st.declaredTotal {
		return &ZipSecurityError{Code: "SIZE_LIMIT", Message: "ZIP contents exceed the maximum allowed size"}
	}
	st.declaredTotal += declared
	if st.zipSize > 0 && float64(st.declaredTotal)/float64(st.zipSize) > maxZipCompressionRatio {
		return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP compression ratio is suspiciously high"}
	}
	return nil
}

func computeEntryByteCap(st *zipExtractState) (int64, bool) {
	perFileCap := min(int64(MaxFileSize), int64(MaxTemplateSize)-st.writtenTotal)
	if st.zipSize <= 0 {
		return perFileCap, false
	}
	maxRatioBytes := int64(MaxTemplateSize)
	if st.zipSize < int64(MaxTemplateSize)/maxZipCompressionRatio {
		maxRatioBytes = st.zipSize * maxZipCompressionRatio
	}
	if remainingRatio := maxRatioBytes - st.writtenTotal; remainingRatio < perFileCap {
		return remainingRatio, true
	}
	return perFileCap, false
}

func writeZipFileBounded(f *zip.File, cleanRel string, st *zipExtractState) error {
	if parent := filepath.Dir(cleanRel); parent != "." && parent != "" {
		if err := mkdirAllInRoot(st.destRoot, parent); err != nil {
			return err
		}
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	out, err := st.destRoot.OpenFile(cleanRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	perFileCap, ratioLimited := computeEntryByteCap(st)
	if perFileCap < 0 {
		_ = out.Close()
		_ = st.destRoot.Remove(cleanRel)
		if ratioLimited {
			return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP compression ratio is suspiciously high"}
		}
		return &ZipSecurityError{Code: "SIZE_LIMIT", Message: "ZIP contents exceed the maximum allowed size"}
	}

	written, copyErr := io.Copy(out, io.LimitReader(rc, perFileCap+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = st.destRoot.Remove(cleanRel)
		if errors.Is(copyErr, zip.ErrFormat) {
			return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP entry decompressed size exceeds declared header size"}
		}
		return copyErr
	}
	if closeErr != nil {
		_ = st.destRoot.Remove(cleanRel)
		return closeErr
	}
	if ratioLimited && written > perFileCap {
		_ = st.destRoot.Remove(cleanRel)
		return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP compression ratio is suspiciously high"}
	}
	if written > int64(MaxFileSize) {
		_ = st.destRoot.Remove(cleanRel)
		return &ZipSecurityError{Code: "FILE_TOO_LARGE", Message: "ZIP entry exceeds maximum allowed file size"}
	}
	if st.writtenTotal+written > int64(MaxTemplateSize) {
		_ = st.destRoot.Remove(cleanRel)
		return &ZipSecurityError{Code: "SIZE_LIMIT", Message: "ZIP contents exceed the maximum allowed size"}
	}
	st.writtenTotal += written
	if st.zipSize > 0 && float64(st.writtenTotal)/float64(st.zipSize) > maxZipCompressionRatio {
		_ = st.destRoot.Remove(cleanRel)
		return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP compression ratio is suspiciously high"}
	}
	return nil
}

// BuildExtractStagingName ports buildExtractStagingName.
func BuildExtractStagingName() string {
	return fmt.Sprintf(".extract-staging-%d", time.Now().UnixMilli())
}

type tempZipFile struct {
	*os.File
	path string
}

func (f *tempZipFile) Close() error {
	closeErr := f.File.Close()
	removeErr := os.Remove(f.path)
	if closeErr != nil {
		return closeErr
	}
	if removeErr != nil && !os.IsNotExist(removeErr) {
		return removeErr
	}
	return nil
}

// compressTemplatePathsToFile streams a ZIP of paths inside root into a temp
// file on disk rather than buffering the entire archive in Go heap. Closing the
// returned io.ReadCloser closes and removes the temp file.
func compressTemplatePathsToFile(root, templateID string, paths []string) (string, io.ReadCloser, int64, error) {
	if !IsPathSafe(templateID, "") {
		return "", nil, 0, fmt.Errorf("invalid template ID")
	}
	tplRoot, err := os.OpenRoot(root)
	if err != nil {
		return "", nil, 0, err
	}
	defer func() { _ = tplRoot.Close() }()

	tmp, err := os.CreateTemp("", "aelion-template-zip-*.zip")
	if err != nil {
		return "", nil, 0, err
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	zw := zip.NewWriter(tmp)
	var entryCount int
	var totalBytes int64
	addFile := func(relPath, zipName string) error {
		nativeRel := filepath.FromSlash(relPath)
		info, err := tplRoot.Lstat(nativeRel)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks cannot be compressed: %s", zipName)
		}
		if info.IsDir() {
			return nil
		}
		entryCount++
		if entryCount > maxZipFileCount {
			return fmt.Errorf("too many files to compress (max %d)", maxZipFileCount)
		}
		f, err := tplRoot.Open(nativeRel)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		w, err := zw.Create(filepath.ToSlash(zipName))
		if err != nil {
			return err
		}
		remaining := int64(maxCompressZipBytes) - totalBytes
		if remaining < 0 {
			return fmt.Errorf("selected files exceed maximum ZIP size")
		}
		n, err := io.Copy(w, io.LimitReader(f, remaining+1))
		if err != nil {
			return err
		}
		totalBytes += n
		if totalBytes > int64(maxCompressZipBytes) {
			return fmt.Errorf("selected files exceed maximum ZIP size")
		}
		return nil
	}
	for _, p := range paths {
		rel := normalizeTemplatePath(p)
		if !IsPathSafeDescendant(templateID, rel) || strings.Contains(rel, "..") || strings.HasPrefix(rel, "/") {
			_ = zw.Close()
			cleanupTmp()
			return "", nil, 0, fmt.Errorf("invalid path: %s", p)
		}
		fsRel := strings.TrimPrefix(rel, "./")
		info, err := tplRoot.Lstat(filepath.FromSlash(fsRel))
		if err != nil {
			_ = zw.Close()
			cleanupTmp()
			return "", nil, 0, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			_ = zw.Close()
			cleanupTmp()
			return "", nil, 0, fmt.Errorf("symlinks cannot be compressed: %s", p)
		}
		if !info.IsDir() {
			if err := addFile(fsRel, filepath.Base(rel)); err != nil {
				_ = zw.Close()
				cleanupTmp()
				return "", nil, 0, err
			}
			continue
		}
		err = fs.WalkDir(tplRoot.FS(), fsRel, func(walkPath string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlinks cannot be compressed: %s", walkPath)
			}
			if d.IsDir() {
				return nil
			}
			relInside := strings.TrimPrefix(strings.TrimPrefix(walkPath, fsRel), "/")
			return addFile(walkPath, filepath.Join(filepath.Base(rel), relInside))
		})
		if err != nil {
			_ = zw.Close()
			cleanupTmp()
			return "", nil, 0, err
		}
	}
	if err := zw.Close(); err != nil {
		cleanupTmp()
		return "", nil, 0, err
	}
	stat, err := tmp.Stat()
	if err != nil {
		cleanupTmp()
		return "", nil, 0, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		cleanupTmp()
		return "", nil, 0, err
	}
	name := "files.zip"
	if len(paths) == 1 {
		base := filepath.Base(paths[0])
		if base != "" && base != "." {
			name = base + ".zip"
		}
	}
	return name, &tempZipFile{File: tmp, path: tmpPath}, stat.Size(), nil
}

func compressTemplatePaths(root, templateID string, paths []string) (string, []byte, error) {
	name, rc, _, err := compressTemplatePathsToFile(root, templateID, paths)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil {
		return "", nil, err
	}
	return name, data, nil
}
