package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func writeTarGz(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	tw.Close()
	zw.Close()
	p := filepath.Join(t.TempDir(), "Tools-linux-amd64.tar.gz")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtractBinary(t *testing.T) {
	archive := writeTarGz(t, map[string]string{
		"Tools/install.sh":    "#!/bin/sh\n",
		"Tools/tools.desktop": "[Desktop Entry]\n",
		"Tools/tools":         "\x7fELF new build",
	})
	dst := filepath.Join(t.TempDir(), "tools")
	if err := extractBinary(archive, linuxBinary, dst); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dst)
	if err != nil || string(b) != "\x7fELF new build" {
		t.Fatalf("extracted %q, %v", b, err)
	}
	if fi, _ := os.Stat(dst); fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("extracted binary is not executable: %v", fi.Mode())
	}
}

func TestExtractBinaryMissing(t *testing.T) {
	archive := writeTarGz(t, map[string]string{"Tools/install.sh": "#!/bin/sh\n"})
	if err := extractBinary(archive, linuxBinary, filepath.Join(t.TempDir(), "tools")); err == nil {
		t.Fatal("an archive without the binary was accepted")
	}
}

func TestExtractBinaryNotGzip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.tar.gz")
	os.WriteFile(p, []byte("not an archive"), 0o644)
	if err := extractBinary(p, linuxBinary, filepath.Join(t.TempDir(), "tools")); err == nil {
		t.Fatal("a non-gzip file was accepted")
	}
}
