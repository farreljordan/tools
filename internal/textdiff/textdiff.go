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
	if len(a)*len(b) > 1_000_000 {
		out := make([]Line, 0, len(a)+len(b))
		for _, s := range a {
			out = append(out, Line{Kind: Delete, Text: s})
		}
		for _, s := range b {
			out = append(out, Line{Kind: Insert, Text: s})
		}
		return out
	}
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	var rev []Line
	i, j := len(a), len(b)
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && a[i-1] == b[j-1]:
			rev = append(rev, Line{Kind: Context, Text: a[i-1]})
			i--
			j--
		case i > 0 && (j == 0 || dp[i-1][j] > dp[i][j-1]):
			rev = append(rev, Line{Kind: Delete, Text: a[i-1]})
			i--
		default:
			rev = append(rev, Line{Kind: Insert, Text: b[j-1]})
			j--
		}
	}
	out := make([]Line, 0, len(rev))
	for k := len(rev) - 1; k >= 0; k-- {
		out = append(out, rev[k])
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
// and suffixes are matched before the LCS so a change at the end of a line is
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

	if len(midA)*len(midB) > 4_000_000 {
		add(&del, string(midA), true)
		add(&ins, string(midB), true)
	} else {
		// dp LCS over the middle runes.
		dp := make([][]int, len(midA)+1)
		for i := range dp {
			dp[i] = make([]int, len(midB)+1)
		}
		for i := 1; i <= len(midA); i++ {
			for j := 1; j <= len(midB); j++ {
				if midA[i-1] == midB[j-1] {
					dp[i][j] = dp[i-1][j-1] + 1
				} else if dp[i-1][j] >= dp[i][j-1] {
					dp[i][j] = dp[i-1][j]
				} else {
					dp[i][j] = dp[i][j-1]
				}
			}
		}
		type raw struct {
			r       rune
			changed bool
		}
		var ra, rb []raw
		i, j := len(midA), len(midB)
		for i > 0 || j > 0 {
			switch {
			case i > 0 && j > 0 && midA[i-1] == midB[j-1]:
				ra = append(ra, raw{midA[i-1], false})
				rb = append(rb, raw{midB[j-1], false})
				i--
				j--
			case i > 0 && (j == 0 || dp[i-1][j] > dp[i][j-1]):
				ra = append(ra, raw{midA[i-1], true})
				i--
			default:
				rb = append(rb, raw{midB[j-1], true})
				j--
			}
		}
		for k := len(ra) - 1; k >= 0; k-- {
			add(&del, string(ra[k].r), ra[k].changed)
		}
		for k := len(rb) - 1; k >= 0; k-- {
			add(&ins, string(rb[k].r), rb[k].changed)
		}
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
