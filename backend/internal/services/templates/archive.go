// archive.go ports backend/services/templates/archive.ts.
package templates

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// BuildTemplateArchive returns a cached .archives/<checksum>.tar.gz path.
func BuildTemplateArchive(templateID, checksum string) (string, error) {
	if checksum == "" {
		return "", nil
	}
	templatePath := filepath.Join(StorageDir, templateID)
	archiveDir := filepath.Join(templatePath, ".archives")
	archivePath := filepath.Join(archiveDir, checksum+".tar.gz")

	if _, err := os.Stat(templatePath); err != nil {
		return "", fmt.Errorf("template directory not found: %w", err)
	}
	if _, err := os.Stat(archivePath); err == nil {
		return archivePath, nil
	}

	entries, err := collectArchiveEntries(templatePath, "")
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		return "", err
	}

	out, err := os.Create(archivePath)
	if err != nil {
		return "", err
	}
	defer func() { _ = out.Close() }()

	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for _, rel := range entries {
		full := filepath.Join(templatePath, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return "", err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return "", err
		}
		hdr.Name = rel
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return "", err
		}
		if info.IsDir() {
			continue
		}
		f, err := os.Open(full)
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return "", err
		}
		if _, err := io.Copy(tw, f); err != nil {
			_ = f.Close()
			_ = tw.Close()
			_ = gz.Close()
			return "", err
		}
		_ = f.Close()
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return "", err
	}
	if err := gz.Close(); err != nil {
		return "", err
	}
	return archivePath, nil
}

func collectArchiveEntries(templatePath, relativePath string) ([]string, error) {
	entries, err := os.ReadDir(templatePath)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if _, hidden := HiddenTemplateEntries[entry.Name()]; hidden {
			continue
		}
		rel := entry.Name()
		if relativePath != "" {
			rel = relativePath + "/" + entry.Name()
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			out = append(out, rel)
			nested, err := collectArchiveEntries(filepath.Join(templatePath, entry.Name()), rel)
			if err != nil {
				return nil, err
			}
			out = append(out, nested...)
			continue
		}
		out = append(out, rel)
	}
	return out, nil
}
