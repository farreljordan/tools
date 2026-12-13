package textdiff

import "testing"

func TestUnified(t *testing.T) {
	got := Unified("a\nb\nc", "a\nx\nc")
	var kinds []Kind
	var texts []string
	for _, l := range got {
		kinds = append(kinds, l.Kind)
		texts = append(texts, l.Text)
	}
	wantKinds := []Kind{Context, Delete, Insert, Context}
	wantTexts := []string{"a", "b", "x", "c"}
	if len(kinds) != len(wantKinds) {
		t.Fatalf("kinds = %v, want %v", kinds, wantKinds)
	}
	for i := range wantKinds {
		if kinds[i] != wantKinds[i] || texts[i] != wantTexts[i] {
			t.Fatalf("line %d = %v %q, want %v %q", i, kinds[i], texts[i], wantKinds[i], wantTexts[i])
		}
	}
}

func TestUnifiedIdentical(t *testing.T) {
	if got := Unified("a\nb", "a\nb"); len(got) != 2 || got[0].Kind != Context || got[1].Kind != Context {
		t.Fatalf("identical diff = %+v", got)
	}
}

func TestInlineSegs(t *testing.T) {
	del, ins := InlineSegs("abcde", "vwxyz")
	// No shared characters: all five differ.
	var d, i int
	for _, s := range del {
		if s.Changed {
			d += len(s.Text)
		}
	}
	for _, s := range ins {
		if s.Changed {
			i += len(s.Text)
		}
	}
	if d != 5 || i != 5 {
		t.Fatalf("changed del=%d ins=%d, want 5/5", d, i)
	}
}

// TestInlineSegsTrailingChange guards the common-prefix match: aaa -> aaA
// changes the last character, not the first one.
func TestInlineSegsTrailingChange(t *testing.T) {
	del, ins := InlineSegs("aaa", "aaA")
	if len(del) != 2 || del[0] != (Seg{Text: "aa"}) || del[1] != (Seg{Text: "a", Changed: true}) {
		t.Fatalf("del = %+v", del)
	}
	if len(ins) != 2 || ins[0] != (Seg{Text: "aa"}) || ins[1] != (Seg{Text: "A", Changed: true}) {
		t.Fatalf("ins = %+v", ins)
	}
}

func TestUnifiedInlinePairs(t *testing.T) {
	lines := UnifiedInline("a\nhello world", "a\nhello there")
	// One delete line and one insert line carry inline segments.
	var del, ins bool
	for _, l := range lines {
		if l.Kind == Delete && len(l.Del) > 0 {
			del = true
		}
		if l.Kind == Insert && len(l.Ins) > 0 {
			ins = true
		}
	}
	if !del || !ins {
		t.Fatalf("inline pair missing: %+v", lines)
	}
}
