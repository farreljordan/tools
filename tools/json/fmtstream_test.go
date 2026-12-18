package json

import (
	"bytes"
	stdjson "encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func randJSON(r *rand.Rand, depth int) string {
	ws := func() string { return []string{"", " ", "\n  ", "\t", "\r\n"}[r.Intn(5)] }
	if depth > 4 {
		return fmt.Sprint(r.Intn(1000))
	}
	switch r.Intn(7) {
	case 0:
		n := r.Intn(4)
		parts := make([]string, n)
		for i := range parts {
			parts[i] = ws() + fmt.Sprintf(`"k%d\"\\u00e9 x"`, i) + ws() + ":" + ws() + randJSON(r, depth+1) + ws()
		}
		return "{" + ws() + strings.Join(parts, ",") + ws() + "}"
	case 1:
		n := r.Intn(4)
		parts := make([]string, n)
		for i := range parts {
			parts[i] = ws() + randJSON(r, depth+1) + ws()
		}
		return "[" + ws() + strings.Join(parts, ",") + ws() + "]"
	case 2:
		return `"a, b: {c} [d]\n"`
	case 3:
		return []string{"true", "false", "null"}[r.Intn(3)]
	case 4:
		return "-12.5e+3"
	default:
		return fmt.Sprint(r.Intn(100))
	}
}

// formatTo matches encoding/json's Indent and Compact on valid JSON.
func TestFormatToMatchesStdlib(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for iter := 0; iter < 3000; iter++ {
		src := []byte(" " + randJSON(r, 0))
		if !stdjson.Valid(src) {
			t.Fatalf("generator made invalid JSON: %s", src)
		}
		for _, pretty := range []bool{true, false} {
			var want bytes.Buffer
			if pretty {
				stdjson.Indent(&want, src, "", "  ")
			} else {
				stdjson.Compact(&want, src)
			}
			var got bytes.Buffer
			if err := formatTo(&got, src, pretty); err != nil {
				t.Fatal(err)
			}
			if got.String() != want.String() {
				t.Fatalf("pretty=%v\nsrc:  %q\ngot:  %q\nwant: %q", pretty, src, got.String(), want.String())
			}
		}
	}
}

func TestSameWriter(t *testing.T) {
	var sink bytes.Buffer
	s := newSameWriter(&sink, []byte(`{"a":1}`))
	formatTo(s, []byte(`{"a":1}`), false)
	if !s.equal() {
		t.Fatal("identical output not detected")
	}
	s = newSameWriter(&sink, []byte(`{"a": 1}`))
	formatTo(s, []byte(`{"a": 1}`), false)
	if s.equal() {
		t.Fatal("changed output reported as identical")
	}
}
