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
// aligned sequences; Changed marks the characters that differ.
func InlineSegs(a, b string) (del, ins []Seg) {
	ar, br := []rune(a), []rune(b)
	if len(ar)*len(br) > 4_000_000 {
		return []Seg{{a, true}}, []Seg{{b, true}}
	}
	// dp LCS over runes.
	dp := make([][]int, len(ar)+1)
	for i := range dp {
		dp[i] = make([]int, len(br)+1)
	}
	for i := 1; i <= len(ar); i++ {
		for j := 1; j <= len(br); j++ {
			if ar[i-1] == br[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	type raw struct {
		text    []rune
		changed bool
	}
	var ra, rb []raw
	i, j := len(ar), len(br)
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && ar[i-1] == br[j-1]:
			ra = append(ra, raw{[]rune{ar[i-1]}, false})
			rb = append(rb, raw{[]rune{br[j-1]}, false})
			i--
			j--
		case i > 0 && (j == 0 || dp[i-1][j] > dp[i][j-1]):
			ra = append(ra, raw{[]rune{ar[i-1]}, true})
			i--
		default:
			rb = append(rb, raw{[]rune{br[j-1]}, true})
			j--
		}
	}
	// Reverse.
	for k := len(ra) - 1; k >= 0; k-- {
		del = append(del, Seg{string(ra[k].text), ra[k].changed})
	}
	for k := len(rb) - 1; k >= 0; k-- {
		ins = append(ins, Seg{string(rb[k].text), rb[k].changed})
	}
	return del, ins
}

// UnifiedInline is Unified, but each Delete/Insert pair also carries its
// per-character alignment so renderers can highlight exactly what changed.
func UnifiedInline(a, b string) []Line {
	lines := Unified(a, b)
	for i := 0; i+1 < len(lines); i++ {
		if lines[i].Kind == Delete && lines[i+1].Kind == Insert {
			del, ins := InlineSegs(lines[i].Text, lines[i+1].Text)
			lines[i].Del = del
			lines[i+1].Ins = ins
		}
	}
	return lines
}
