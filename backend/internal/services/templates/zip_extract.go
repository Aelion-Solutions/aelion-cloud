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
)

// ExtractZipToTemplate extracts zipPath into templateID/targetPath with security checks.
func ExtractZipToTemplate(templateID, zipPath, targetPath string) error {
	if !IsPathSafe(templateID, targetPath) {
		return &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid target path"}
	}
	destDir := filepath.Join(StorageDir, templateID, filepath.FromSlash(targetPath))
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

	var extractedCount int
	var totalUncompressed int64

	for _, f := range r.File {
		if time.Now().After(deadline) {
			return &ZipSecurityError{Code: "EXTRACTION_TIMEOUT", Message: "ZIP extraction timed out"}
		}
		normalized := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(normalized, "..") || filepath.IsAbs(normalized) {
			return &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + f.Name}
		}
		extractedCount++
		if extractedCount > maxZipFileCount {
			return &ZipSecurityError{Code: "FILE_COUNT_LIMIT", Message: fmt.Sprintf("ZIP contains too many files (max %d)", maxZipFileCount)}
		}
		totalUncompressed += int64(f.UncompressedSize64)
		if totalUncompressed > MaxTemplateSize {
			return &ZipSecurityError{Code: "SIZE_LIMIT", Message: "ZIP contents exceed the maximum allowed size"}
		}
		ratio := float64(totalUncompressed) / float64(zipInfo.Size())
		if zipInfo.Size() > 0 && ratio > maxZipCompressionRatio {
			return &ZipSecurityError{Code: "ZIP_BOMB_DETECTED", Message: "ZIP compression ratio is suspiciously high"}
		}

		target := filepath.Join(destDir, filepath.FromSlash(normalized))
		if !strings.HasPrefix(filepath.Clean(target), filepath.Clean(destDir)) {
			return &ZipSecurityError{Code: "INVALID_PATH", Message: "Invalid path in ZIP: " + f.Name}
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			_ = rc.Close()
			return err
		}
		if _, err := io.Copy(out, rc); err != nil {
			_ = out.Close()
			_ = rc.Close()
			return err
		}
		_ = out.Close()
		_ = rc.Close()
	}
	_ = os.Remove(zipPath)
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
	addFile := func(absPath, zipName string) error {
		info, err := os.Stat(absPath)
		if err != nil {
			return err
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
		if _, err := io.Copy(w, f); err != nil {
			return err
		}
		return nil
	}
	for _, p := range paths {
		rel := normalizeTemplatePath(p)
		if !IsPathSafe(templateID, rel) {
			return "", nil, fmt.Errorf("invalid path: %s", p)
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil {
			return "", nil, err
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
