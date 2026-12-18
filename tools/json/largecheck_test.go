package json

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// largeFile writes a JSON array just over validateLimit. broken puts a stray
// comma near the end, after which a "needle" key still appears.
func largeFile(t *testing.T, broken bool) (path string, badOff int) {
	t.Helper()
	var b bytes.Buffer
	b.Grow(validateLimit + 1<<20)
	b.WriteString("[\n")
	row := `{"id":1,"name":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},` + "\n"
	for b.Len() < validateLimit+1<<10 {
		b.WriteString(row)
	}
	if broken {
		badOff = b.Len()
		b.WriteString(",\n")
	}
	b.WriteString(`{"needle":2}` + "\n]")
	path = filepath.Join(t.TempDir(), "large.json")
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, badOff
}

func waitChecked(t *testing.T, d *Document) {
	t.Helper()
	d.checkInBackground(nil) // no-op if it already started
	deadline := time.Now().Add(30 * time.Second)
	for !d.Checked() {
		if time.Now().After(deadline) {
			t.Fatal("background check did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLargeInvalidFileIsReported(t *testing.T) {
	path, bad := largeFile(t, true)
	d, err := openDocument(1, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Checked() {
		t.Fatal("a file over validateLimit should be checked in the background, not while opening")
	}
	tl := New()
	tl.addDocument(d)
	if label, _ := tl.docState(d); !strings.Contains(label, "checking") {
		t.Fatalf("status while checking = %q", label)
	}
	waitChecked(t, d)
	if !d.Checked() || d.Err() == nil {
		t.Fatalf("checked=%v err=%v, want the stray comma reported", d.Checked(), d.Err())
	}
	if off, _ := parseOff(d.Err()); off != bad {
		t.Fatalf("error at byte %d, want %d", off, bad)
	}
	label, level := tl.docState(d)
	if !strings.HasPrefix(label, "Invalid · line ") {
		t.Fatalf("status after check = %q (%v)", label, level)
	}
	_, line, _ := d.ErrPos()
	if want := 1 + bytes.Count(d.Data()[:bad], []byte{'\n'}); line != want {
		t.Fatalf("error line %d, want %d", line, want)
	}
}

func TestLargeValidFileIsConfirmed(t *testing.T) {
	path, _ := largeFile(t, false)
	d, err := openDocument(1, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	waitChecked(t, d)
	if d.Err() != nil {
		t.Fatalf("valid file reported invalid: %v", d.Err())
	}
	tl := New()
	tl.addDocument(d)
	if label, _ := tl.docState(d); label != "Valid JSON" {
		t.Fatalf("status = %q", label)
	}
}

// Closing a document while the background check runs must not unmap the
// bytes under it.
func TestLargeCheckSurvivesClose(t *testing.T) {
	path, _ := largeFile(t, true)
	d, err := openDocument(1, path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	d.checkInBackground(func() { close(done) })
	d.Close()
	<-done
}
