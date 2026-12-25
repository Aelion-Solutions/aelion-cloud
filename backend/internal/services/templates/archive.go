// archive.go ports backend/services/templates/archive.ts.
package templates

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// BuildTemplateArchive returns a cached .archives/<checksum>.tar.gz path.
func BuildTemplateArchive(templateID, checksum string) (string, error) {
	if checksum == "" {
		return "", nil
	}
	if templateID == "" || strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`+"\x00") || filepath.Base(templateID) != templateID {
		return "", fmt.Errorf("invalid template id")
	}
	if strings.Contains(checksum, "..") || strings.ContainsAny(checksum, `/\`+"\x00") || filepath.Base(checksum) != checksum {
		return "", fmt.Errorf("invalid template checksum")
	}
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return "", err
	}
	templatePath := filepath.Clean(filepath.Join(rootAbs, filepath.Base(templateID)))
	if !strings.HasPrefix(templatePath, rootAbs+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid template path")
	}
	archiveDir := filepath.Clean(filepath.Join(templatePath, ".archives"))
	if !strings.HasPrefix(archiveDir, templatePath+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid archive directory")
	}
	archivePath := filepath.Clean(filepath.Join(archiveDir, filepath.Base(checksum)+".tar.gz"))
	if !strings.HasPrefix(archivePath, archiveDir+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid archive path")
	}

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
		full := filepath.Clean(filepath.Join(templatePath, filepath.FromSlash(rel)))
		if !strings.HasPrefix(full, templatePath+string(filepath.Separator)) {
			_ = tw.Close()
			_ = gz.Close()
			return "", fmt.Errorf("invalid archive entry path")
		}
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
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return nil, err
	}
	cleanDir, err := filepath.Abs(templatePath)
	if err != nil || !strings.HasPrefix(cleanDir, rootAbs+string(filepath.Separator)) {
		return nil, fmt.Errorf("invalid template path")
	}
	entries, err := os.ReadDir(cleanDir)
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
			nested, err := collectArchiveEntries(filepath.Join(cleanDir, entry.Name()), rel)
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
