package archive

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"path/filepath"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

// ExtractTarGz streams a gzip-compressed tar archive into destPath.
func ExtractTarGz(reader io.Reader, destPath string) error {
	gr, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer func() { _ = gr.Close() }()

	tr := tar.NewReader(gr)
	cleanDest := filepath.Clean(destPath)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		target, err := paths.JoinUnderPath(cleanDest, hdr.Name)
		if err != nil {
			return fmt.Errorf("invalid tar path: %s: %w", hdr.Name, err)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := fsperm.MkdirAll(target); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := fsperm.MkdirAll(filepath.Dir(target)); err != nil {
				return err
			}
			out, err := fsperm.CreateFile(target)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			_ = out.Close()
		}
	}
}
