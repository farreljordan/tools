package qr

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// maxLen is the most characters any QR code holds (digits only; plain text
// stops at 2953 bytes). Longer text is refused without trying to encode it.
const maxLen = 7089

var errTooLong = errors.New("too long for a QR code")

// encode returns the code for s as an image with one pixel per dot, including
// the white margin a scanner needs. It makes the code with the largest dots,
// then spends any room left in it on error correction, which costs nothing.
func encode(s string) (*image.Paletted, error) {
	if len(s) > maxLen {
		return nil, errTooLong
	}
	best, err := qrcode.New(s, qrcode.Low)
	if err != nil {
		return nil, errTooLong
	}
	for _, level := range []qrcode.RecoveryLevel{qrcode.Medium, qrcode.High, qrcode.Highest} {
		q, err := qrcode.New(s, level)
		if err != nil || q.VersionNumber > best.VersionNumber {
			break
		}
		best = q
	}
	dots := best.Bitmap()
	img := image.NewPaletted(image.Rect(0, 0, len(dots), len(dots)), color.Palette{color.White, color.Black})
	for y, row := range dots {
		for x, on := range row {
			if on {
				img.Pix[img.PixOffset(x, y)] = 1
			}
		}
	}
	return img, nil
}

// enlarge makes every dot n pixels wide.
func enlarge(src *image.Paletted, n int) *image.Paletted {
	size := src.Rect.Dx() * n
	dst := image.NewPaletted(image.Rect(0, 0, size, size), src.Palette)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dst.Pix[y*dst.Stride+x] = src.Pix[y/n*src.Stride+x/n]
		}
	}
	return dst
}

// pngSize is roughly how wide a saved image is, in pixels.
const pngSize = 1024

// save writes the code to the Downloads folder (or home, without one) under
// a name that is not taken yet, and returns its path.
func save(code *image.Paletted, now time.Time) (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if d := filepath.Join(dir, "Downloads"); isDir(d) {
		dir = d
	}
	base := "qr-" + now.Format("20060102-150405")
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		path := filepath.Join(dir, name+".png")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		err = errors.Join(png.Encode(f, enlarge(code, max(4, pngSize/code.Rect.Dx()))), f.Close())
		if err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// localOnly reports whether s is a link that only opens on this computer.
func localOnly(s string) bool {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasPrefix(h, "127.") || h == "::1" || h == "0.0.0.0"
}

// isLink reports whether a phone will offer to open s.
func isLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
