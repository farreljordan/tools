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

// A block of changed lines pairs line by line, so each line's highlight
// covers only what changed in it.
func TestUnifiedInlinePairsBlocks(t *testing.T) {
	a := "{\n  \"name\": \"Ana\",\n  \"key\": \"DD6C-E64A\",\n  \"url\": \"api/v4/x\"\n}"
	b := "{\n  \"name\": \"\",\n  \"key\": \"\",\n  \"url\": \"\"\n}"
	lines := UnifiedInline(a, b)
	var dels, inss []Line
	for _, l := range lines {
		switch l.Kind {
		case Delete:
			dels = append(dels, l)
		case Insert:
			inss = append(inss, l)
		}
	}
	if len(dels) != 3 || len(inss) != 3 {
		t.Fatalf("got %d deletes, %d inserts", len(dels), len(inss))
	}
	for k, want := range []string{"Ana", "DD6C-E64A", "api/v4/x"} {
		var changed string
		for _, s := range dels[k].Del {
			if s.Changed {
				changed += s.Text
			}
		}
		if changed != want {
			t.Fatalf("line %d: changed %q, want %q (%+v)", k, changed, want, dels[k].Del)
		}
		for _, s := range inss[k].Ins {
			if s.Changed {
				t.Fatalf("insert line %d highlights %q; only the value was removed", k, s.Text)
			}
		}
	}
}

// Lines with almost nothing in common are not aligned character by
// character: the renderer tints them whole instead of scattering highlights.
func TestUnifiedInlineSkipsUnrelated(t *testing.T) {
	lines := UnifiedInline("x\nabcdefghij\ny", "x\nqrstuvwxyz\ny")
	for _, l := range lines {
		if len(l.Del) > 0 || len(l.Ins) > 0 {
			t.Fatalf("unrelated lines aligned: %+v", l)
		}
	}
}
