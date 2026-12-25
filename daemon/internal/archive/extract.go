package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

// ExtractLimits bounds archive extraction to defeat decompression bombs and inode DoS.
type ExtractLimits struct {
	MaxFiles      int
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// DefaultLimits permits large Minecraft worlds/backups while capping runaway bombs.
var DefaultLimits = ExtractLimits{
	MaxFiles:      100_000,
	MaxFileBytes:  4 * 1024 * 1024 * 1024,  // 4 GiB per file
	MaxTotalBytes: 20 * 1024 * 1024 * 1024, // 20 GiB total
}

// ExtractTarGz streams a gzip-compressed tar archive into destPath using DefaultLimits.
func ExtractTarGz(reader io.Reader, destPath string) error {
	return ExtractTarGzWithLimits(reader, destPath, DefaultLimits)
}

// ExtractTarGzWithLimits extracts a gzip-compressed tar archive safely into destPath
// via os.OpenRoot, rejecting symlinks/hardlinks/devices/traversal and enforcing real
// io.LimitReader byte counts plus out.Close() error checks.
func ExtractTarGzWithLimits(reader io.Reader, destPath string, limits ExtractLimits) error {
	if limits.MaxFiles <= 0 {
		limits.MaxFiles = DefaultLimits.MaxFiles
	}
	if limits.MaxFileBytes <= 0 {
		limits.MaxFileBytes = DefaultLimits.MaxFileBytes
	}
	if limits.MaxTotalBytes <= 0 {
		limits.MaxTotalBytes = DefaultLimits.MaxTotalBytes
	}

	gr, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer func() { _ = gr.Close() }()

	cleanDest := filepath.Clean(destPath)
	if err := fsperm.MkdirAll(cleanDest); err != nil {
		return err
	}
	root, err := os.OpenRoot(cleanDest)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	tr := tar.NewReader(gr)
	var entryCount int
	var totalWritten int64

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		entryCount++
		if entryCount > limits.MaxFiles {
			return fmt.Errorf("archive exceeds maximum entry count (%d)", limits.MaxFiles)
		}

		rel, target, skip, err := validateTarEntryPath(cleanDest, hdr.Name)
		if err != nil {
			return err
		}
		if skip {
			continue
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := mkdirAllInRoot(root, cleanDest, rel); err != nil {
				return err
			}
		case tar.TypeReg:
			if hdr.Size < 0 {
				return fmt.Errorf("invalid negative tar entry size for %s", hdr.Name)
			}
			remaining := limits.MaxTotalBytes - totalWritten
			if remaining < 0 {
				return errors.New("archive exceeds maximum total extracted size")
			}
			allowed := limits.MaxFileBytes
			if remaining < allowed {
				allowed = remaining
			}
			if hdr.Size > allowed {
				return fmt.Errorf("archive entry %s exceeds maximum extracted size limit", hdr.Name)
			}

			parentRel := filepath.Dir(rel)
			if parentRel != "." && parentRel != "" {
				if err := mkdirAllInRoot(root, cleanDest, parentRel); err != nil {
					return err
				}
			}

			out, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fsperm.File)
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(out, io.LimitReader(tr, allowed+1))
			closeErr := out.Close()
			if copyErr != nil {
				_ = root.Remove(rel)
				return copyErr
			}
			if written > allowed {
				_ = root.Remove(rel)
				return fmt.Errorf("archive entry %s exceeds maximum extracted size limit", hdr.Name)
			}
			if closeErr != nil {
				_ = root.Remove(rel)
				return closeErr
			}
			fsperm.ChmodFile(target)
			totalWritten += written
		case tar.TypeSymlink, tar.TypeLink, tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return fmt.Errorf("unsafe tar entry type %q for %s", hdr.Typeflag, hdr.Name)
		default:
			return fmt.Errorf("unsupported tar entry type %q for %s", hdr.Typeflag, hdr.Name)
		}
	}
}

func validateTarEntryPath(cleanDest, rawName string) (rel, target string, skip bool, err error) {
	if rawName == "" || strings.ContainsRune(rawName, '\x00') {
		return "", "", false, fmt.Errorf("invalid tar path: %q", rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, `\`) || strings.Contains(rawName, `\`) || strings.Contains(rawName, ":") {
		return "", "", false, fmt.Errorf("invalid tar path: %s", rawName)
	}
	cleaned := filepath.Clean(filepath.FromSlash(rawName))
	if cleaned == "." {
		return "", "", true, nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) || filepath.IsAbs(cleaned) {
		return "", "", false, fmt.Errorf("invalid tar path: %s", rawName)
	}
	target, err = paths.JoinUnderPath(cleanDest, cleaned)
	if err != nil {
		return "", "", false, fmt.Errorf("invalid tar path: %s: %w", rawName, err)
	}
	return cleaned, target, false, nil
}

func mkdirAllInRoot(root *os.Root, cleanDest, rel string) error {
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
				return fmt.Errorf("symlink not allowed in archive path: %s", cur)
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
		fsperm.ChmodDir(filepath.Join(cleanDest, cur))
	}
	return nil
}
