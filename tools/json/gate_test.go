package json

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/farreljordan/tools/internal/tool"
)

const gateDir = "/tmp/tools-gate"

func gateEnabled(t *testing.T) {
	t.Helper()
	if os.Getenv("TOOLS_GATE") == "" {
		t.Skip("set TOOLS_GATE=1 to run 2GB gates")
	}
}

func ensureBig(t *testing.T) string {
	t.Helper()
	if err := os.MkdirAll(gateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(gateDir, "big.json")
	const target = int64(2) << 30
	if st, err := os.Stat(path); err == nil && st.Size() > target-(8<<20) {
		return path
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriterSize(f, 4<<20)
	record := []byte(`{"id":123456789,"kind":"event","payload":"abcdefghijklmnopqrstuvwxyz0123456789ABCDEF","ok":true},`)
	block := bytes.Repeat(record, 8192)
	head := []byte(`{"meta":{"name":"gate","version":1,"needle-front":"front-target"},"items":[`)
	tail := []byte(`{"id":999999999,"name":"needle-tail","nested":{"deep":"needle-target"}}]}`)
	if _, err := w.Write(head); err != nil {
		t.Fatal(err)
	}
	var written int64 = int64(len(head))
	for written < target-int64(len(tail))-int64(len(block)) {
		n, err := w.Write(block)
		if err != nil {
			t.Fatal(err)
		}
		written += int64(n)
	}
	if _, err := w.Write(tail); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	return path
}

func rssMB() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				kb, _ := strconv.Atoi(f[1])
				return float64(kb) / 1024
			}
		}
	}
	return 0
}

func heapMB() float64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

// G1: 2GB through mmap, RSS under 100MB, expansion under 1ms.
func TestGate1BigMmap(t *testing.T) {
	gateEnabled(t)
	path := ensureBig(t)
	baseRSS := rssMB()
	baseHeap := heapMB()

	start := time.Now()
	d, err := openDocument(1, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	openDur := time.Since(start)
	if d.Size() < (2<<30)-(8<<20) {
		t.Fatalf("file too small: %d", d.Size())
	}

	rootStart := time.Now()
	rootKids, _, err := d.EnsureChildren(d.Root(), 8)
	if err != nil {
		t.Fatal(err)
	}
	var items Node
	for _, k := range rootKids {
		if decodeStringString(d.Data()[k.KeyStart:k.KeyEnd]) == "items" {
			items = k
		}
	}
	if items.Kind != Array {
		t.Fatalf("items kind = %v", items.Kind)
	}
	kids, done, err := d.EnsureChildren(items, indexChunk)
	if err != nil {
		t.Fatal(err)
	}
	rootDur := time.Since(rootStart)
	if done || len(kids) != indexChunk {
		t.Fatalf("items children = %d done=%v", len(kids), done)
	}

	// Expanding ordinary object nodes: cold cache for each.
	samples := len(kids)
	var total time.Duration
	var worst time.Duration
	for i := 0; i < samples; i++ {
		s := time.Now()
		if _, _, err := d.EnsureChildren(kids[i], 4); err != nil {
			t.Fatal(err)
		}
		el := time.Since(s)
		total += el
		if el > worst {
			worst = el
		}
	}
	avg := total / time.Duration(samples)
	afterRSS := rssMB()
	afterHeap := heapMB()
	t.Logf("G1 open=%s expandRoot=%s expandAvg=%s worst=%s heap=%.1fMB rss=%.1fMB (base rss %.1f heap %.1f)",
		openDur, rootDur, avg, worst, afterHeap, afterRSS, baseRSS, baseHeap)

	if afterRSS >= 100 {
		t.Fatalf("RSS %.1fMB >= 100MB", afterRSS)
	}
	if avg >= time.Millisecond {
		t.Fatalf("average expansion %s >= 1ms", avg)
	}
}

// G2: first search result under 200ms, jump without a re-scan.
func TestGate2Search(t *testing.T) {
	gateEnabled(t)
	path := ensureBig(t)
	tl := New()
	defer tl.closeAll()
	if err := tl.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	var first time.Duration
	var hit tool.Hit
	start := time.Now()
	tl.searchDocs(context.Background(), "needle-front", func(h tool.Hit) bool {
		if first == 0 {
			first = time.Since(start)
			hit = h
			return false
		}
		return true
	})
	t.Logf("G2 first result in %s: %s", first, hit.Detail)
	if first == 0 {
		t.Fatal("no result")
	}
	if first >= 200*time.Millisecond {
		t.Fatalf("first result %s >= 200ms", first)
	}

	h := &fakeHost{}
	jstart := time.Now()
	hit.Action(h)
	jump := time.Since(jstart)
	if h.selected != "json" {
		t.Fatalf("jump selected %q", h.selected)
	}
	if _, ok := tl.selectedRow(); !ok {
		t.Fatal("jump did not select a row after search")
	}
	t.Logf("G2 jump %s, rss=%.1fMB", jump, rssMB())
	if jump >= 100*time.Millisecond {
		t.Fatalf("jump took %s", jump)
	}

	// A query that only exists in the last record measures the full streaming
	// scan. It is reported, not asserted: a cold 2GB read is disk-bound.
	start = time.Now()
	var tail tool.Hit
	tl.searchDocs(context.Background(), "needle-tail", func(h tool.Hit) bool {
		tail = h
		return false
	})
	scan := time.Since(start)
	t.Logf("G2 full 2GB scan to last record: %s (%s)", scan, tail.Detail)
	_ = scan
}

// G3: five mapped files add no per-file heap beyond the mapping.
func TestGate3FiveFiles(t *testing.T) {
	gateEnabled(t)
	path := ensureBig(t)
	tl := New()
	defer tl.closeAll()
	base := heapMB()
	for i := 0; i < 5; i++ {
		// Hardlinks keep the gate cheap while still opening five documents.
		link := filepath.Join(gateDir, fmt.Sprintf("five-%d.json", i))
		_ = os.Remove(link)
		if err := os.Link(path, link); err != nil {
			t.Fatal(err)
		}
		if err := tl.OpenFile(link); err != nil {
			t.Fatal(err)
		}
	}
	after := heapMB()
	t.Logf("G3 heap %.2fMB -> %.2fMB for 5 files (%.3fMB/file), rss=%.1fMB", base, after, (after-base)/5, rssMB())
	if (after-base)/5 >= 1 {
		t.Fatalf("per-file heap grew %.2fMB", (after-base)/5)
	}
	if tl.DocCount() != 5 {
		t.Fatalf("docs = %d", tl.DocCount())
	}
}

// TestGate4ExpandAll: Expand all on the 2GB file stays interactive (its
// budget stops it) and Collapse all is instant.
func TestGate4ExpandAll(t *testing.T) {
	gateEnabled(t)
	path := ensureBig(t)
	d, err := openDocument(1, path)
	if err != nil {
		t.Fatal(err)
	}
	tl := New()
	tl.host = &fakeHost{}
	tl.addDocument(d)
	defer tl.closeAll()
	s := time.Now()
	n, all := tl.expandAll()
	exp := time.Since(s)
	s = time.Now()
	tl.collapseAll()
	col := time.Since(s)
	t.Logf("G4 expandAll=%s (%d containers, complete=%v, rows=%d) collapseAll=%s heap=%.1fMB", exp, n, all, len(tl.rows), col, heapMB())
	if exp > 500*time.Millisecond {
		t.Errorf("expandAll took %s", exp)
	}
}
