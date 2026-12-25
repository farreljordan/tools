package qr

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEncode(t *testing.T) {
	for _, s := range []string{"a", "https://example.com/a?b=c", "Café 🎉", strings.Repeat("a", 2953), strings.Repeat("7", maxLen)} {
		img, err := encode(s)
		if err != nil {
			t.Fatalf("%d bytes: %v", len(s), err)
		}
		// Four white dots on every side, then the corner square.
		n := img.Rect.Dx()
		for i := 0; i < n; i++ {
			for m := 0; m < 4; m++ {
				if img.ColorIndexAt(i, m)+img.ColorIndexAt(m, i)+img.ColorIndexAt(i, n-1-m)+img.ColorIndexAt(n-1-m, i) != 0 {
					t.Fatalf("%d bytes: margin is not white", len(s))
				}
			}
		}
		if img.ColorIndexAt(4, 4) != 1 {
			t.Fatalf("%d bytes: no corner square after the margin", len(s))
		}
	}
	for _, s := range []string{strings.Repeat("a", 2954), strings.Repeat("7", maxLen+1)} {
		if _, err := encode(s); err == nil {
			t.Fatalf("%d bytes encoded", len(s))
		}
	}
}

func TestLinks(t *testing.T) {
	for s, want := range map[string][2]bool{ // isLink, localOnly
		"https://example.com/x":         {true, false},
		"http://localhost:8080/health":  {true, true},
		"http://127.0.0.1":              {true, true},
		"http://[::1]:9000/":            {true, true},
		"http://192.168.1.5:8080":       {true, false},
		"https://localhost.example.com": {true, false},
		"localhost is down":             {false, false},
		"https://":                      {false, false},
	} {
		if got := [2]bool{isLink(s), localOnly(s)}; got != want {
			t.Errorf("%q = %v, want %v", s, got, want)
		}
	}
}

func TestSave(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	code, err := encode("hello")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 15, 5, 6, 0, time.UTC)
	check := func(want string) {
		t.Helper()
		path, err := save(code, now)
		if err != nil || path != filepath.Join(home, want) {
			t.Fatalf("saved %q, %v; want %q", path, err, want)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		if w := img.Bounds().Dx(); w%code.Rect.Dx() != 0 || w < pngSize*3/4 {
			t.Fatalf("image is %d px wide for %d dots", w, code.Rect.Dx())
		}
	}
	check("qr-20261224-150506.png")
	if err := os.Mkdir(filepath.Join(home, "Downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	check(filepath.Join("Downloads", "qr-20261224-150506.png"))
	check(filepath.Join("Downloads", "qr-20261224-150506-2.png")) // never overwrites
}
