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
)

const (
	maxZipFileCount        = 10000
	maxZipExtractionTime   = 5 * time.Minute
	maxZipCompressionRatio = 100
	maxZipUncompressedSize = 512 * 1024 * 1024
	maxZipOutputSize       = 100 * 1024 * 1024
)

type zipBuilder struct {
	buf        *bytes.Buffer
	zw         *zip.Writer
	basePath   string
	entryCount int
}

func (zb *zipBuilder) addFile(absPath, zipName string) error {
	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return nil
	}
	zb.entryCount++
	if zb.entryCount > maxZipFileCount {
		return fmt.Errorf("too many files to compress (max %d)", maxZipFileCount)
	}
	if zb.buf.Len() > maxZipOutputSize {
		return errors.New("compressed archive exceeds size limit")
	}
	f, err := os.Open(absPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	w, err := zb.zw.Create(filepath.ToSlash(zipName))
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

func (zb *zipBuilder) addPath(rel string) error {
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	abs := filepath.Join(zb.basePath, filepath.FromSlash(rel))
	if _, err := validatePath(zb.basePath, abs); err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return zb.addFile(abs, filepath.Base(rel))
	}
	return filepath.Walk(abs, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		relInside, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		return zb.addFile(path, filepath.Join(filepath.Base(rel), relInside))
	})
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
	if len(paths) == 0 {
		return "", nil, errors.New("no paths to compress")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	zb := &zipBuilder{buf: &buf, zw: zw, basePath: m.Root(serverID)}
	for _, p := range paths {
		if err := zb.addPath(p); err != nil {
			_ = zw.Close()
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	if buf.Len() > maxZipOutputSize {
		return "", nil, errors.New("compressed archive exceeds size limit")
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
	info, err := os.Stat(zipAbs)
	if err != nil {
		return err
	}
	f, err := os.Open(zipAbs)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return m.extractZipReader(serverID, targetPath, f, info.Size(), clearExisting)
}

func (m *Manager) clearDirectoryContents(basePath, destDir string) error {
	entries, err := os.ReadDir(destDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		target := filepath.Join(destDir, entry.Name())
		if _, err := validatePath(basePath, target); err != nil {
			return err
		}
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFileEntry(basePath, destDir string, f *zip.File) error {
	normalized := filepath.ToSlash(filepath.Clean(f.Name))
	if strings.HasPrefix(normalized, "..") || filepath.IsAbs(normalized) || strings.Contains(normalized, ":") {
		return fmt.Errorf("invalid path in ZIP: %s", f.Name)
	}
	target := filepath.Join(destDir, filepath.FromSlash(normalized))
	if _, err := validatePath(basePath, target); err != nil {
		return fmt.Errorf("invalid path in ZIP: %s", f.Name)
	}
	if f.FileInfo().IsDir() {
		return fsperm.MkdirAll(target)
	}
	if err := fsperm.MkdirAll(filepath.Dir(target)); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := fsperm.CreateFile(target)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, rc)
	_ = out.Close()
	return copyErr
}

func (m *Manager) extractZipReader(serverID, targetPath string, r io.ReaderAt, size int64, clearExisting bool) error {
	basePath := m.Root(serverID)
	destDir := filepath.Join(basePath, filepath.FromSlash(targetPath))
	if _, err := validatePath(basePath, destDir); err != nil {
		return err
	}
	if err := fsperm.MkdirAll(destDir); err != nil {
		return err
	}
	if clearExisting {
		if err := m.clearDirectoryContents(basePath, destDir); err != nil {
			return err
		}
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(maxZipExtractionTime)
	var extractedCount int
	var totalUncompressed int64
	for _, f := range zr.File {
		if time.Now().After(deadline) {
			return errors.New("ZIP extraction timed out")
		}
		extractedCount++
		if extractedCount > maxZipFileCount {
			return fmt.Errorf("ZIP contains too many files (max %d)", maxZipFileCount)
		}
		totalUncompressed += int64(f.UncompressedSize64)
		if totalUncompressed > maxZipUncompressedSize {
			return errors.New("ZIP contents exceed the maximum allowed size")
		}
		if size > 0 && float64(totalUncompressed)/float64(size) > maxZipCompressionRatio {
			return errors.New("ZIP compression ratio is suspiciously high")
		}
		if err := extractZipFileEntry(basePath, destDir, f); err != nil {
			return err
		}
	}
	log.Info("zip extracted", "server", serverID, "target", targetPath, "entries", extractedCount, "clearExisting", clearExisting)
	return nil
}
