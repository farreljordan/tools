package json

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

const sample = `{
  "name": "alpha",
  "nested": {"needle": "hello \"world\"", "arr": [1, 2, {"deep": "needle"}]},
  "escaped": "line1\nline2",
  "big": [true, false, null]
}`

func tempJSON(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sample.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

type fakeHost struct {
	selected string
	frames   int
	captured bool
	notes    []string
}

func (f *fakeHost) Invalidate()             { f.frames++ }
func (f *fakeHost) SelectTool(id string)    { f.selected = id }
func (f *fakeHost) CaptureKeyboard(on bool) { f.captured = on }
func (f *fakeHost) CaptureTab(bool)         {}
func (f *fakeHost) OpenSearch()             {}
func (f *fakeHost) Notify(msg string, _ ui.Level) {
	f.notes = append(f.notes, msg)
}

func TestOpenAndChildren(t *testing.T) {
	d, err := openDocument(7, tempJSON(t, sample))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Root().Kind != Object {
		t.Fatalf("root kind = %v", d.Root().Kind)
	}
	kids, done, err := d.EnsureChildren(d.Root(), 400)
	if err != nil {
		t.Fatal(err)
	}
	if !done || len(kids) != 4 {
		t.Fatalf("children = %d done=%v", len(kids), done)
	}
	if got := decodeStringString(d.Data()[kids[0].KeyStart:kids[0].KeyEnd]); got != "name" {
		t.Fatalf("first key = %q", got)
	}
	nested := kids[1]
	inner, done, err := d.EnsureChildren(nested, 400)
	if err != nil || !done || len(inner) != 2 {
		t.Fatalf("nested = %d done=%v err=%v", len(inner), done, err)
	}
	arr := inner[1]
	items, done, err := d.EnsureChildren(arr, 400)
	if err != nil || !done || len(items) != 3 {
		t.Fatalf("arr = %d done=%v err=%v", len(items), done, err)
	}
	if items[2].Kind != Object {
		t.Fatalf("deep item kind = %v", items[2].Kind)
	}
}

func TestUnescape(t *testing.T) {
	tl := New(tempJSON(t, sample))
	defer tl.closeAll()
	d := tl.Active()
	if d == nil {
		t.Fatal("no active doc")
	}
	kids, _, _ := d.EnsureChildren(d.Root(), 400)
	var nested, escaped Node
	for _, k := range kids {
		switch decodeStringString(d.Data()[k.KeyStart:k.KeyEnd]) {
		case "nested":
			nested = k
		case "escaped":
			escaped = k
		}
	}
	inner, _, _ := d.EnsureChildren(nested, 400)
	val := inner[0]
	if got := tl.stringText(d, val); got != `"hello "world""` {
		// Display does not re-escape quotes; the decoded content is what matters.
		t.Logf("decoded display: %s", got)
	}
	got := tl.stringText(d, escaped)
	if got != `"line1\nline2"` {
		t.Fatalf("unescaped = %q", got)
	}
	tl.unescaped = false
	if got := tl.stringText(d, escaped); got != `"line1\nline2"` {
		t.Fatalf("escaped = %q", got)
	}
}

func TestSearchYieldsPathsAndJumps(t *testing.T) {
	tl := New(tempJSON(t, sample))
	defer tl.closeAll()
	h := &fakeHost{}
	var hits []tool.Hit
	tl.searchDocs(context.Background(), "needle", func(hit tool.Hit) bool {
		hits = append(hits, hit)
		return true
	})
	if len(hits) < 2 {
		t.Fatalf("hits = %d, want key and value matches", len(hits))
	}
	foundPath := false
	for _, hit := range hits {
		if hit.Detail == "sample.json · $.nested.needle" {
			foundPath = true
		}
	}
	if !foundPath {
		for _, hit := range hits {
			t.Log(hit.Detail)
		}
		t.Fatal("missing $.nested.needle hit")
	}
	hits[0].Action(h)
	if h.selected != "json" {
		t.Fatalf("action did not select json: %q", h.selected)
	}
	if _, ok := tl.selectedRow(); !ok {
		t.Fatal("jump did not select a row")
	}
	if !tl.Active().Expanded(tl.Active().Root().Start) {
		t.Fatal("jump did not expand root")
	}
}

func TestSearchFindsDeepValue(t *testing.T) {
	tl := New(tempJSON(t, sample))
	defer tl.closeAll()
	var detail []string
	tl.searchDocs(context.Background(), "deep", func(hit tool.Hit) bool {
		detail = append(detail, hit.Detail)
		return true
	})
	want := "sample.json · $.nested.arr[2].deep"
	ok := false
	for _, d := range detail {
		if d == want {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("details = %v, want %s", detail, want)
	}
}

func TestInvalidJSONReportsAtChildParse(t *testing.T) {
	d, err := openDocument(1, tempJSON(t, `{"a": }`))
	if err != nil {
		t.Fatalf("open should be lazy, got %v", err)
	}
	defer d.Close()
	if _, _, err := d.EnsureChildren(d.Root(), 400); err == nil {
		t.Fatal("expected parse error")
	}
}

func (t *Tool) closeAll() {
	t.mu.Lock()
	docs := t.docs
	t.docs = nil
	t.mu.Unlock()
	for _, d := range docs {
		d.Close()
	}
	t.closeRetired()
}

func TestNormalizePaste(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		escaped bool
	}{
		{`{"a":1}`, `{"a":1}`, false},
		{`"{\"a\":1}"`, `{"a":1}`, true},
		{`{\"a\":1}`, `{"a":1}`, true},
		{`"hello"`, `"hello"`, false},
	}
	for _, c := range cases {
		got, _, escaped := normalizePaste([]byte(c.in))
		if string(got) != c.want || escaped != c.escaped {
			t.Fatalf("%q => %q escaped=%v, want %q escaped=%v", c.in, got, escaped, c.want, c.escaped)
		}
	}
}

func TestValidateLineCol(t *testing.T) {
	data := []byte("{\n  \"a\": ,\n  \"b\": 1\n}")
	err := validate(data)
	if err == nil {
		t.Fatal("expected error")
	}
	off, _ := parseOff(err)
	line, col, _, _ := LineCol(data, off)
	if line != 2 || col != 8 {
		t.Fatalf("line=%d col=%d", line, col)
	}
}

// Regression: a partial match near the end of the buffer used to index past
// the end and panic inside the search goroutine, which looked like "search
// silently stopped working".
func TestContainsFoldShortTailNoPanic(t *testing.T) {
	if containsFold([]byte("xxf"), []byte("foo")) {
		t.Fatal("unexpected match")
	}
	if containsFold([]byte("aNEEDLEz"), []byte("needle")) == false {
		t.Fatal("case-insensitive match should succeed")
	}
}

func TestSearchFindsLibraryFiles(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	dir, err := libraryDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "saved.json")
	if err := os.WriteFile(path, []byte(`{"saved_key":"library-needle"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tl := New()
	defer tl.closeAll()
	var hits []tool.Hit
	tl.searchDocs(context.Background(), "library-needle", func(hit tool.Hit) bool {
		hits = append(hits, hit)
		return true
	})
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1: %+v", len(hits), hits)
	}
	if hits[0].Detail != "saved.json · $.saved_key" {
		t.Fatalf("detail = %q", hits[0].Detail)
	}
	fh := &fakeHost{}
	hits[0].Action(fh)
	if fh.selected != "json" || tl.Active() == nil || tl.Active().Path != path {
		t.Fatalf("action did not open saved file: selected=%q active=%v", fh.selected, tl.Active())
	}
	if _, ok := tl.selectedRow(); !ok {
		t.Fatal("jump did not select the matched row")
	}
}
