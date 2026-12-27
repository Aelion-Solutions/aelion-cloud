// metadata.go ports backend/services/templates/file-manager.ts scan and
// checksum helpers.
package templates

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ScanResult is the output of a template directory scan.
type ScanResult struct {
	Files     []FileMeta
	TotalSize int64
	FileCount int32
	Checksum  string
}

// ScanTemplateDirectory walks the on-disk template tree and builds metadata.
func ScanTemplateDirectory(templateID string) (ScanResult, error) {
	templateDir := filepath.Join(StorageDir, templateID)
	files := make([]FileMeta, 0)
	var totalSize int64

	var scanDir func(dir, relative string) error
	scanDir = func(dir, relative string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			if _, hidden := HiddenTemplateEntries[entry.Name()]; hidden || strings.HasPrefix(entry.Name(), ".extract-staging-") {
				continue
			}
			fullPath := filepath.Join(dir, entry.Name())
			relPath := entry.Name()
			if relative != "" {
				relPath = relative + "/" + entry.Name()
			}
			relPath = filepath.ToSlash(relPath)
			if entry.IsDir() {
				files = append(files, FileMeta{
					Path:        relPath,
					Size:        0,
					Checksum:    "",
					UploadedAt:  time.Now().UTC().Format(time.RFC3339),
					IsDirectory: true,
				})
				if err := scanDir(fullPath, relPath); err != nil {
					return err
				}
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			checksum, err := fileChecksum(fullPath)
			if err != nil {
				return err
			}
			files = append(files, FileMeta{
				Path:        relPath,
				Size:        info.Size(),
				Checksum:    checksum,
				UploadedAt:  info.ModTime().UTC().Format(time.RFC3339),
				IsDirectory: false,
			})
			totalSize += info.Size()
		}
		return nil
	}

	if err := scanDir(templateDir, ""); err != nil {
		return ScanResult{}, err
	}
	return ScanResult{
		Files:     files,
		TotalSize: totalSize,
		FileCount: int32(len(files)),
		Checksum:  ComputeManifestChecksum(files),
	}, nil
}

func fileChecksum(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func resolveEntryPointJar(current *string, files []FileMeta) *string {
	if current == nil || *current == "" {
		return nil
	}
	normalized := filepath.ToSlash(*current)
	if len(normalized) < 4 || normalized[len(normalized)-4:] != ".jar" {
		return nil
	}
	for _, f := range files {
		if !f.IsDirectory && filepath.ToSlash(f.Path) == normalized {
			return &normalized
		}
	}
	return nil
}
