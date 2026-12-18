// Package textdiff computes a line-oriented unified diff between two texts.
package textdiff

import "strings"

type Kind int8

const (
	Context Kind = iota
	Delete
	Insert
)

type Line struct {
	Kind Kind
	Text string
	// Del/Ins carry the inline per-character alignment for Delete/Insert
	// lines that form a changed pair (see UnifiedInline).
	Del []Seg
	Ins []Seg
}

// Unified returns the diff of a and b as a sequence of lines. It is the same
// algorithm used by the JSON tool's Diff view.
func Unified(a, b string) []Line {
	al, bl := splitLines(a), splitLines(b)
	pre := 0
	for pre < len(al) && pre < len(bl) && al[pre] == bl[pre] {
		pre++
	}
	suf := 0
	for suf < len(al)-pre && suf < len(bl)-pre && al[len(al)-1-suf] == bl[len(bl)-1-suf] {
		suf++
	}
	midA := al[pre : len(al)-suf]
	midB := bl[pre : len(bl)-suf]

	var out []Line
	for i := 0; i < pre; i++ {
		out = append(out, Line{Kind: Context, Text: al[i]})
	}
	out = append(out, middle(midA, midB)...)
	for i := len(al) - suf; i < len(al); i++ {
		out = append(out, Line{Kind: Context, Text: al[i]})
	}
	return out
}

func splitLines(s string) []string {
	lines := strings.Split(s, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

func middle(a, b []string) []Line {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	if len(a) == 0 {
		out := make([]Line, 0, len(b))
		for _, s := range b {
			out = append(out, Line{Kind: Insert, Text: s})
		}
		return out
	}
	if len(b) == 0 {
		out := make([]Line, 0, len(a))
		for _, s := range a {
			out = append(out, Line{Kind: Delete, Text: s})
		}
		return out
	}
	ids := make(map[string]int, len(a)+len(b))
	intern := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, l := range lines {
			id, ok := ids[l]
			if !ok {
				id = len(ids)
				ids[l] = id
			}
			out[i] = id
		}
		return out
	}
	ca, cb := markChanges(intern(a), intern(b))
	out := make([]Line, 0, max(len(a), len(b)))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && ca[i]:
			out = append(out, Line{Kind: Delete, Text: a[i]})
			i++
		case j < len(b) && cb[j]:
			out = append(out, Line{Kind: Insert, Text: b[j]})
			j++
		default:
			out = append(out, Line{Kind: Context, Text: a[i]})
			i++
			j++
		}
	}
	return out
}

// Seg is one aligned run of an inline diff.
type Seg struct {
	Text    string
	Changed bool
}

// InlineSegs aligns a (old) and b (new) rune by rune and returns the two
// aligned sequences; Changed marks the characters that differ. Common prefixes
// and suffixes are matched before the alignment so a change at the end of a line is
// not reported at the start (e.g. aaa -> aaA changes the last a, not the first).
func InlineSegs(a, b string) (del, ins []Seg) {
	ar, br := []rune(a), []rune(b)
	pre := 0
	for pre < len(ar) && pre < len(br) && ar[pre] == br[pre] {
		pre++
	}
	suf := 0
	for suf < len(ar)-pre && suf < len(br)-pre && ar[len(ar)-1-suf] == br[len(br)-1-suf] {
		suf++
	}
	midA := ar[pre : len(ar)-suf]
	midB := br[pre : len(br)-suf]

	add := func(dst *[]Seg, text string, changed bool) {
		if text == "" {
			return
		}
		if n := len(*dst); n > 0 && (*dst)[n-1].Changed == changed {
			(*dst)[n-1].Text += text
			return
		}
		*dst = append(*dst, Seg{Text: text, Changed: changed})
	}
	add(&del, string(ar[:pre]), false)
	add(&ins, string(br[:pre]), false)

	runeIDs := func(rs []rune) []int {
		out := make([]int, len(rs))
		for i, r := range rs {
			out[i] = int(r)
		}
		return out
	}
	ca, cb := markChanges(runeIDs(midA), runeIDs(midB))
	for i := 0; i < len(midA); {
		j := i
		for j < len(midA) && ca[j] == ca[i] {
			j++
		}
		add(&del, string(midA[i:j]), ca[i])
		i = j
	}
	for i := 0; i < len(midB); {
		j := i
		for j < len(midB) && cb[j] == cb[i] {
			j++
		}
		add(&ins, string(midB[i:j]), cb[i])
		i = j
	}

	add(&del, string(ar[len(ar)-suf:]), false)
	add(&ins, string(br[len(br)-suf:]), false)
	return del, ins
}

// UnifiedInline is Unified, but each Delete/Insert pair also carries its
// per-character alignment so renderers can highlight exactly what changed.
//
// A run of deleted lines followed by a run of inserted lines is paired line
// by line (1st with 1st, 2nd with 2nd…). Pairing only the last deleted line
// with the first inserted one compared unrelated lines and highlighted
// scattered characters. Lines left over in the longer run, and pairs with
// almost nothing in common, are shown as wholly changed.
func UnifiedInline(a, b string) []Line {
	lines := Unified(a, b)
	for i := 0; i < len(lines); {
		if lines[i].Kind != Delete {
			i++
			continue
		}
		ds := i
		for i < len(lines) && lines[i].Kind == Delete {
			i++
		}
		is := i
		for i < len(lines) && lines[i].Kind == Insert {
			i++
		}
		n := min(is-ds, i-is)
		for k := 0; k < n; k++ {
			dl, il := &lines[ds+k], &lines[is+k]
			del, ins := InlineSegs(dl.Text, il.Text)
			if !similar(del, dl.Text, il.Text) {
				continue
			}
			dl.Del, il.Ins = del, ins
		}
	}
	return lines
}

// similar reports whether an inline alignment is worth showing: at least
// half of the shorter line (ignoring indentation) is unchanged.
func similar(del []Seg, a, b string) bool {
	same := 0
	for _, s := range del {
		if !s.Changed {
			same += len([]rune(strings.TrimSpace(s.Text)))
		}
	}
	short := min(len([]rune(strings.TrimSpace(a))), len([]rune(strings.TrimSpace(b))))
	return short == 0 || same*2 >= short
}
