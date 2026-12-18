package textdiff

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func countKinds(lines []Line) (ctx, del, ins int) {
	for _, l := range lines {
		switch l.Kind {
		case Context:
			ctx++
		case Delete:
			del++
		case Insert:
			ins++
		}
	}
	return
}

// rebuild returns the old and new texts a diff describes.
func rebuild(lines []Line) (a, b []string) {
	for _, l := range lines {
		if l.Kind != Insert {
			a = append(a, l.Text)
		}
		if l.Kind != Delete {
			b = append(b, l.Text)
		}
	}
	return
}

func lcsLen(a, b []string) int {
	dp := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		prev := 0
		for j := 1; j <= len(b); j++ {
			cur := dp[j]
			if a[i-1] == b[j-1] {
				dp[j] = prev + 1
			} else if dp[j-1] > dp[j] {
				dp[j] = dp[j-1]
			}
			prev = cur
		}
	}
	return dp[len(b)]
}

// TestUnifiedFarApartChanges is the case the old N·M cap gave up on: two
// edits far apart leave a middle of thousands of lines on each side, which
// used to be shown as every line deleted and re-inserted.
func TestUnifiedFarApartChanges(t *testing.T) {
	var a []string
	for i := 0; i < 5000; i++ {
		a = append(a, fmt.Sprintf(`  "key%d": %d,`, i, i))
	}
	b := append([]string(nil), a...)
	b[10] = `  "key10": "changed",`
	b[4990] = `  "key4990": "changed",`
	got := Unified(strings.Join(a, "\n"), strings.Join(b, "\n"))
	ctx, del, ins := countKinds(got)
	if del != 2 || ins != 2 || ctx != 4998 {
		t.Fatalf("context=%d delete=%d insert=%d, want 4998/2/2", ctx, del, ins)
	}
}

// TestUnifiedOptimalRandom checks the diff against an exact LCS on small
// random inputs with a tiny alphabet (lots of repeated lines, like "}," in
// pretty-printed JSON).
func TestUnifiedOptimalRandom(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	alpha := []string{"{", "}", "},", "[", "]", `"a": 1,`, `"b": 2`}
	gen := func() []string {
		n := r.Intn(60)
		out := make([]string, n)
		for i := range out {
			out[i] = alpha[r.Intn(len(alpha))]
		}
		return out
	}
	for iter := 0; iter < 2000; iter++ {
		a, b := gen(), gen()
		if r.Intn(2) == 0 {
			// Make b a mutation of a, the realistic case.
			b = append([]string(nil), a...)
			for k := r.Intn(6); k > 0 && len(b) > 0; k-- {
				i := r.Intn(len(b))
				b[i] = alpha[r.Intn(len(alpha))]
			}
		}
		got := Unified(strings.Join(a, "\n"), strings.Join(b, "\n"))
		if len(a) == 0 || len(b) == 0 {
			continue // splitLines reads "" as one empty line
		}
		ra, rb := rebuild(got)
		if strings.Join(ra, "\n") != strings.Join(a, "\n") || strings.Join(rb, "\n") != strings.Join(b, "\n") {
			t.Fatalf("iter %d: diff does not rebuild inputs\na=%q\nb=%q", iter, a, b)
		}
		ctx, _, _ := countKinds(got)
		if want := lcsLen(a, b); ctx != want {
			t.Fatalf("iter %d: %d context lines, want LCS %d\na=%q\nb=%q", iter, ctx, want, a, b)
		}
	}
}

// TestUnifiedLargeFast keeps big inputs, similar or unrelated, well under a
// frame budget of work instead of the old "delete all, insert all".
func TestUnifiedLargeFast(t *testing.T) {
	var a, b, c []string
	for i := 0; i < 200_000; i++ {
		a = append(a, fmt.Sprintf(`    "id": %d,`, i))
		c = append(c, fmt.Sprintf(`    "other": %d,`, i))
	}
	b = append([]string(nil), a...)
	for i := 0; i < len(b); i += 997 {
		b[i] = "    \"edited\": true,"
	}
	sa, sb, sc := strings.Join(a, "\n"), strings.Join(b, "\n"), strings.Join(c, "\n")

	start := time.Now()
	_, del, ins := countKinds(Unified(sa, sb))
	if want := (len(a) + 996) / 997; del != want || ins != want {
		t.Fatalf("similar: delete=%d insert=%d, want %d each", del, ins, want)
	}
	_, del, ins = countKinds(Unified(sa, sc))
	if del != len(a) || ins != len(c) {
		t.Fatalf("unrelated: delete=%d insert=%d", del, ins)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("large diffs took %s", d)
	}
}

// TestInlineSegsMinified: a one-character change in a long single-line
// (minified) document highlights that character, not the whole line.
func TestInlineSegsMinified(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("{")
	for i := 0; i < 20_000; i++ {
		fmt.Fprintf(&sb, `"k%d":%d,`, i, i)
	}
	a := sb.String() + `"end":1}`
	b := strings.Replace(a, `"k10":10,`, `"k10":11,`, 1)
	b = strings.Replace(b, `"k19990":19990,`, `"k19990":19991,`, 1)
	del, ins := InlineSegs(a, b)
	changed := func(segs []Seg) int {
		n := 0
		for _, s := range segs {
			if s.Changed {
				n += len(s.Text)
			}
		}
		return n
	}
	if d, i := changed(del), changed(ins); d > 4 || i > 4 || d == 0 || i == 0 {
		t.Fatalf("changed del=%d ins=%d, want a few characters each", d, i)
	}
	var ra, rb strings.Builder
	for _, s := range del {
		ra.WriteString(s.Text)
	}
	for _, s := range ins {
		rb.WriteString(s.Text)
	}
	if ra.String() != a || rb.String() != b {
		t.Fatal("segments do not rebuild the inputs")
	}
}

// TestSplitHeuristicValid forces the cost-limit split on every step: the
// alignment may be longer than minimal, but it must stay a valid one that
// keeps both sequences in order.
func TestSplitHeuristicValid(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for iter := 0; iter < 3000; iter++ {
		a := make([]int, r.Intn(80))
		b := make([]int, r.Intn(80))
		for i := range a {
			a[i] = r.Intn(4)
		}
		for i := range b {
			b[i] = r.Intn(4)
		}
		m := &myers{a: a, b: b, ca: make([]bool, len(a)), cb: make([]bool, len(b)), limit: r.Intn(3)}
		m.compare(0, len(a), 0, len(b))
		var ka, kb []int
		for i, c := range m.ca {
			if !c {
				ka = append(ka, a[i])
			}
		}
		for j, c := range m.cb {
			if !c {
				kb = append(kb, b[j])
			}
		}
		if fmt.Sprint(ka) != fmt.Sprint(kb) {
			t.Fatalf("iter %d: kept %v vs %v\na=%v\nb=%v", iter, ka, kb, a, b)
		}
	}
}
