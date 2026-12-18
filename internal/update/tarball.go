package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
)

// linuxBinary is the program inside a Linux release archive
// (Tools-linux-<arch>.tar.gz holds Tools/tools, Tools/install.sh, ...).
const linuxBinary = "tools"

// extractBinary copies the file named name (at any depth) out of the gzipped
// tar archive into dst with mode 0755. It refuses archives without exactly
// such a regular file, and caps its size like downloads.
func extractBinary(archive, name, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("update archive is not gzip: %w", err)
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("update archive has no %s", name)
		}
		if err != nil {
			return fmt.Errorf("update archive is damaged: %w", err)
		}
		if h.Typeflag != tar.TypeReg || path.Base(h.Name) != name {
			continue
		}
		if h.Size <= 0 || h.Size > maxAssetSize {
			return fmt.Errorf("update archive's %s has an unexpected size", name)
		}
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, io.LimitReader(tr, h.Size)); err != nil {
			out.Close()
			return err
		}
		if err := out.Sync(); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		return os.Chmod(dst, 0o755)
	}
}
