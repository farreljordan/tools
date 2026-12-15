package json

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/tool"
)

// siblingKeys must see every key, not just the first lazily indexed chunk.
func TestSiblingKeysLargeObject(t *testing.T) {
	var b strings.Builder
	b.WriteString("{")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&b, "\"k%d\":{\"x\":[1,\"}\"]},", i)
	}
	b.WriteString("\"newKey\":null}")
	tl, _ := pastedTool(t, b.String())
	d := tl.Active()
	keys := tl.siblingKeys(d, d.Root(), -1)
	if len(keys) != 1001 || !keys["newKey"] || uniqueKey("newKey", keys) == "newKey" {
		t.Fatalf("saw %d keys, newKey=%v", len(keys), keys["newKey"])
	}
}

// A search hit made before an edit must not jump into the new bytes.
func TestStaleSearchHitIgnored(t *testing.T) {
	tl, h := pastedTool(t, `{"first":{"x":1},"target":{"needle":2}}`)
	d := tl.Active()
	var hit tool.Hit
	searchDocument(tl, t.Context(), d, "needle", new([]byte), new([]byte), func(x tool.Hit) bool {
		hit = x
		return false
	}, func(s int, p []PathSeg, title string) tool.Hit { return tl.hit(d, s, p, title) })
	if hit.Action == nil {
		t.Fatal("no hit")
	}
	tl.rebuild()
	tl.selRow = tl.rowIndex(childOf(t, d, d.Root(), 0).Start)
	tl.deleteSelectedEntry()
	tl.closeRetired()
	hit.Action(h)
	nd := tl.Active()
	if nd.Err() != nil {
		t.Fatalf("stale jump broke the document: %v", nd.Err())
	}
	if !strings.Contains(lastNote(h), "out of date") {
		t.Fatalf("note = %q", lastNote(h))
	}
}

// Each tab keeps its own find bar: switching tabs shows that tab's query (or
// a closed, empty bar for a tab that never searched) and switching back
// restores the first one.
func TestFindIsPerTab(t *testing.T) {
	tl, _ := pastedTool(t, `{"alpha":1}`)
	gtx := layout.Context{}
	b, err := openPasted(2, []byte(`{"beta":2}`))
	if err != nil {
		t.Fatal(err)
	}
	tl.selectTab(0)
	tl.syncFindTab(gtx)
	tl.openFind(gtx)
	tl.findEditor.SetText("alpha")
	tl.startFind(gtx)

	tl.addDocument(b)
	tl.syncFindTab(gtx)
	if tl.findOpen || tl.findEditor.Text() != "" {
		t.Fatalf("new tab inherited the search: open=%v query=%q", tl.findOpen, tl.findEditor.Text())
	}
	tl.openFind(gtx)
	tl.findEditor.SetText("beta")

	tl.selectTab(0)
	tl.syncFindTab(gtx)
	if !tl.findOpen || tl.findEditor.Text() != "alpha" {
		t.Fatalf("first tab lost its search: open=%v query=%q", tl.findOpen, tl.findEditor.Text())
	}
	tl.selectTab(1)
	tl.syncFindTab(gtx)
	if !tl.findOpen || tl.findEditor.Text() != "beta" {
		t.Fatalf("second tab lost its search: open=%v query=%q", tl.findOpen, tl.findEditor.Text())
	}
	// Closing a tab forgets its search.
	tl.closeDoc(1)
	tl.syncFindTab(gtx)
	if _, ok := tl.findTabs[2]; ok {
		t.Fatal("closed tab's search kept")
	}
	if tl.findEditor.Text() != "alpha" {
		t.Fatalf("after close: query=%q", tl.findEditor.Text())
	}
}

// Library folders nest: rows show children under their parent, a new folder
// is created inside the selected one, saving and groupOf use the full path,
// and deleting a folder removes its subfolders.
func TestLibraryNestedFolders(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("TOOLS_CONFIG_DIR", cfg)
	tl, _ := pastedTool(t, `{"a":1}`)
	gtx := layout.Context{}
	dir, err := libraryDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "clients", "agoda"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "clients", "agoda", "map.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "My Stuff"), 0o755); err != nil {
		t.Fatal(err)
	}
	tl.refreshLibrary()
	tl.libOpen["clients"] = true
	tl.libOpen["clients/agoda"] = true
	tl.rebuildLibRows()
	var got []string
	for _, r := range tl.libRows {
		switch {
		case r.group:
			got = append(got, fmt.Sprintf("%d:%s/%d", r.depth, r.name, r.count))
		case r.empty:
			got = append(got, fmt.Sprintf("%d:(empty)", r.depth))
		default:
			got = append(got, fmt.Sprintf("%d:%s", r.depth, r.name))
		}
	}
	want := "0:Default/0 1:(empty) 0:My Stuff/0 0:clients/1 1:clients/agoda/1 2:map.json"
	if strings.Join(got, " ") != want {
		t.Fatalf("rows\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	if g := groupOf(filepath.Join(dir, "clients", "agoda", "map.json")); g != "clients/agoda" {
		t.Fatalf("groupOf = %q", g)
	}

	// New folder inside the selected folder.
	for i, r := range tl.libRows {
		if r.group && r.name == "clients/agoda" {
			tl.libSel = i
		}
	}
	tl.libFolderEd.SetText("v2")
	tl.tryCreateFolder(gtx)
	if st, err := os.Stat(filepath.Join(dir, "clients", "agoda", "v2")); err != nil || !st.IsDir() {
		t.Fatalf("nested folder not created: %v", err)
	}
	if r := tl.libRows[tl.libSel]; !r.group || r.name != "clients/agoda/v2" || r.depth != 2 {
		t.Fatalf("new folder not selected: %+v", r)
	}

	// Save into the nested folder, and into an existing folder with a space.
	if err := tl.saveActiveAs("clients/agoda/v2", "doc"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "clients", "agoda", "v2", "doc.json")); err != nil {
		t.Fatalf("not saved in nested folder: %v", err)
	}
	if g := tl.Active().libraryGroup; g != "clients/agoda/v2" {
		t.Fatalf("libraryGroup = %q", g)
	}
	if err := tl.saveActiveAs("My Stuff", "doc"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "My Stuff", "doc.json")); err != nil {
		t.Fatalf("not saved in existing spaced folder: %v", err)
	}
	if err := tl.saveActiveAs("../escape", "doc"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg, "escape")); err == nil {
		t.Fatal("saved outside the library")
	}

	// Deleting a folder removes its subfolders and unlinks open docs in them.
	if err := tl.saveActiveAs("clients/agoda/v2", "doc"); err != nil {
		t.Fatal(err)
	}
	tl.refreshLibrary()
	for i, r := range tl.libRows {
		if r.group && r.name == "clients" {
			tl.libSel = i
		}
	}
	tl.deleteLibSelected(gtx)
	tl.deleteLibSelected(gtx)
	if _, err := os.Stat(filepath.Join(dir, "clients")); !os.IsNotExist(err) {
		t.Fatalf("folder not deleted: %v", err)
	}
	if d := tl.Active(); d.libraryPath != "" {
		t.Fatalf("open doc still points into the deleted folder: %s", d.libraryPath)
	}
}
