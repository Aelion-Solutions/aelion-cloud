// zip_extract.go ports extractZipToTemplate from file-manager.ts.
package templates

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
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
func ExtractZipToTemplate(templateID, zipPath, targetPath string) error {
	if !IsPathSafe(templateID, targetPath) {
		return &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid target path"}
	}
	destDir := filepath.Clean(filepath.Join(StorageDir, filepath.Base(templateID), filepath.FromSlash(targetPath)))
	zipInfo, err := os.Stat(zipPath)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(maxZipExtractionTime)

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	state := &zipExtractState{
		destDir:  destDir,
		zipSize:  zipInfo.Size(),
		deadline: deadline,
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
	target, err := resolveSafeZipTarget(st.destDir, f.Name)
	if err != nil {
		return err
	}
	st.extracted++
	if st.extracted > maxZipFileCount {
		return &ZipSecurityError{Code: "FILE_COUNT_LIMIT", Message: fmt.Sprintf("ZIP contains too many files (max %d)", maxZipFileCount)}
	}
	if err := checkDeclaredZipSizes(f, st); err != nil {
		return err
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	return writeZipFileBounded(f, target, st)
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

func resolveSafeZipTarget(destDir, rawName string) (string, error) {
	if strings.ContainsRune(rawName, '\x00') {
		return "", &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	slashed := strings.ReplaceAll(rawName, "\\", "/")
	if strings.HasPrefix(slashed, "/") || strings.Contains(slashed, ":") {
		return "", &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	normalized := filepath.ToSlash(filepath.Clean(slashed))
	if normalized == "." || normalized == ".." || strings.HasPrefix(normalized, "../") || filepath.IsAbs(normalized) {
		return "", &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	segments := strings.Split(normalized, "/")
	if len(segments) > maxPathDepth {
		return "", &ZipSecurityError{Code: "INVALID_PATH", Message: "Path depth exceeds limit in ZIP: " + rawName}
	}
	for _, seg := range segments {
		for _, p := range dangerousFilenamePatterns {
			if p.MatchString(seg) {
				return "", &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
			}
		}
	}
	target := filepath.Clean(filepath.Join(destDir, filepath.FromSlash(normalized)))
	if target != destDir && !strings.HasPrefix(target, destDir+string(filepath.Separator)) {
		return "", &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + rawName}
	}
	return target, nil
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

func writeZipFileBounded(f *zip.File, target string, st *zipExtractState) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	remainingTemplate := int64(MaxTemplateSize) - st.writtenTotal
	perFileCap := int64(MaxFileSize)
	if remainingTemplate < perFileCap {
		perFileCap = remainingTemplate
	}
	if perFileCap < 0 {
		_ = out.Close()
		_ = os.Remove(target)
		return &ZipSecurityError{Code: "SIZE_LIMIT", Message: "ZIP contents exceed the maximum allowed size"}
	}

	written, copyErr := io.Copy(out, io.LimitReader(rc, perFileCap+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	if written > int64(MaxFileSize) {
		_ = os.Remove(target)
		return &ZipSecurityError{Code: "FILE_TOO_LARGE", Message: "ZIP entry exceeds maximum allowed file size"}
	}
	if st.writtenTotal+written > int64(MaxTemplateSize) {
		_ = os.Remove(target)
		return &ZipSecurityError{Code: "SIZE_LIMIT", Message: "ZIP contents exceed the maximum allowed size"}
	}
	st.writtenTotal += written
	if st.zipSize > 0 && float64(st.writtenTotal)/float64(st.zipSize) > maxZipCompressionRatio {
		_ = os.Remove(target)
		return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP compression ratio is suspiciously high"}
	}
	return nil
}

// BuildExtractStagingName ports buildExtractStagingName.
func BuildExtractStagingName() string {
	return fmt.Sprintf(".extract-staging-%d", time.Now().UnixMilli())
}

func compressTemplatePaths(root, templateID string, paths []string) (string, []byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var entryCount int
	var totalBytes int64
	addFile := func(absPath, zipName string) error {
		info, err := os.Lstat(absPath)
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
		f, err := os.Open(absPath)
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
		if !IsPathSafe(templateID, rel) {
			_ = zw.Close()
			return "", nil, fmt.Errorf("invalid path: %s", p)
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Lstat(abs)
		if err != nil {
			_ = zw.Close()
			return "", nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			_ = zw.Close()
			return "", nil, fmt.Errorf("symlinks cannot be compressed: %s", p)
		}
		if !info.IsDir() {
			if err := addFile(abs, filepath.Base(rel)); err != nil {
				_ = zw.Close()
				return "", nil, err
			}
			continue
		}
		err = filepath.Walk(abs, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlinks cannot be compressed: %s", path)
			}
			if info.IsDir() {
				return nil
			}
			relInside, err := filepath.Rel(abs, path)
			if err != nil {
				return err
			}
			return addFile(path, filepath.Join(filepath.Base(rel), relInside))
		})
		if err != nil {
			_ = zw.Close()
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	name := "files.zip"
	if len(paths) == 1 {
		base := filepath.Base(paths[0])
		if base != "" && base != "." {
			name = base + ".zip"
		}
	}
	return name, buf.Bytes(), nil
}
