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
