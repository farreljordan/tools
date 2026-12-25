package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// fakeGitHub serves a "latest release" document plus its asset files.
func fakeGitHub(t *testing.T, tag string, payload []byte, sums string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	name := AssetName()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			http.Error(w, "GitHub requires a User-Agent", http.StatusForbidden)
			return
		}
		assets := []Asset{{Name: name, URL: srv.URL + "/dl/" + name, Size: int64(len(payload))}}
		if sums != "" {
			assets = append(assets, Asset{Name: checksumsName, URL: srv.URL + "/dl/" + checksumsName})
		}
		json.NewEncoder(w).Encode(Release{Tag: tag, URL: "https://github.com/" + Repo + "/releases/tag/" + tag, Assets: assets})
	})
	mux.HandleFunc("/dl/"+name, func(w http.ResponseWriter, r *http.Request) { w.Write(payload) })
	mux.HandleFunc("/dl/"+checksumsName, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, sums) })
	t.Setenv("TOOLS_UPDATE_URL", srv.URL+"/latest")
	return srv
}

func sumLine(b []byte, name string) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]) + "  " + name + "\n"
}

func TestCheck(t *testing.T) {
	if AssetName() == "" {
		t.Skip("no release asset for this OS")
	}
	fakeGitHub(t, "v1.2.0", nil, "")
	for _, tc := range []struct {
		current string
		newer   bool
		err     error
	}{
		{"v1.1.9", true, nil},
		{"v1.2.0", false, nil},
		{"v1.10.0", false, nil}, // semver, not string, comparison
		{"v1.2.0-rc.1", true, nil},
		{"dev", false, ErrDevBuild},
	} {
		rel, newer, err := Check(context.Background(), tc.current)
		if !errors.Is(err, tc.err) || newer != tc.newer {
			t.Errorf("Check(%q) = newer %v, err %v; want %v, %v", tc.current, newer, err, tc.newer, tc.err)
		}
		if err == nil && (rel.Tag != "v1.2.0" || !rel.HasAsset()) {
			t.Errorf("Check(%q) release = %+v", tc.current, rel)
		}
	}
}

func TestCheckNoReleases(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	t.Setenv("TOOLS_UPDATE_URL", srv.URL)
	t.Setenv("TOOLS_UPDATE_PAGE_URL", srv.URL)
	if _, _, err := Check(context.Background(), "v1.0.0"); err == nil {
		t.Fatal("want an error when no release exists")
	}
}

// A gateway error or rate limit from the anonymous API falls back to the
// release page redirect and reconstructs the downloadable asset URLs.
func TestCheckFallsBackToReleasePage(t *testing.T) {
	if AssetName() == "" {
		t.Skip("no release asset for this OS")
	}
	for _, status := range []int{http.StatusGatewayTimeout, http.StatusForbidden, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "nope", status)
			}))
			defer api.Close()
			page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/latest" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Location", "https://github.com/"+Repo+"/releases/tag/v1.2.0")
				w.WriteHeader(http.StatusFound)
			}))
			defer page.Close()
			t.Setenv("TOOLS_UPDATE_URL", api.URL+"/latest")
			t.Setenv("TOOLS_UPDATE_PAGE_URL", page.URL+"/latest")
			rel, newer, err := Check(context.Background(), "v1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			if !newer || rel.Tag != "v1.2.0" || !rel.HasAsset() {
				t.Fatalf("release = %+v, newer = %v", rel, newer)
			}
			a, ok := rel.asset(AssetName())
			if !ok || a.URL != "https://github.com/"+Repo+"/releases/download/v1.2.0/"+AssetName() {
				t.Fatalf("asset = %+v, ok = %v", a, ok)
			}
			if _, ok := rel.asset(checksumsName); !ok {
				t.Fatal("fallback release has no checksums.txt")
			}
			if rel2, newer2, err := Check(context.Background(), "v1.2.0"); err != nil || newer2 || rel2.Tag != "v1.2.0" {
				t.Fatalf("same version: %+v %v %v", rel2, newer2, err)
			}
		})
	}
}

func TestDownloadVerifiesChecksum(t *testing.T) {
	name := AssetName()
	if name == "" {
		t.Skip("no release asset for this OS")
	}
	payload := []byte("new app bytes")
	ctx := context.Background()

	t.Run("ok", func(t *testing.T) {
		fakeGitHub(t, "v2.0.0", payload, sumLine([]byte("other"), "Tools-other.zip")+sumLine(payload, name))
		rel, _, err := Check(ctx, "v1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		var last int64
		p, err := Download(ctx, rel, func(done, _ int64) { last = done })
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(filepath.Dir(p))
		got, _ := os.ReadFile(p)
		if string(got) != string(payload) || last != int64(len(payload)) {
			t.Fatalf("downloaded %q, progress %d", got, last)
		}
	})
	t.Run("corrupt", func(t *testing.T) {
		fakeGitHub(t, "v2.0.0", payload, sumLine([]byte("tampered"), name))
		rel, _, _ := Check(ctx, "v1.0.0")
		if _, err := Download(ctx, rel, nil); err == nil {
			t.Fatal("want checksum mismatch")
		}
	})
	t.Run("no checksums", func(t *testing.T) {
		fakeGitHub(t, "v2.0.0", payload, "")
		rel, _, _ := Check(ctx, "v1.0.0")
		if _, err := Download(ctx, rel, nil); err == nil {
			t.Fatal("want refusal without checksums.txt")
		}
	})
}
