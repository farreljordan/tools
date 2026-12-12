package json

import (
	"strings"
	"testing"
)

// child returns the i-th child of the root container.
func childOf(t *testing.T, d *Document, parent Node, i int) Node {
	t.Helper()
	kids, _, err := d.EnsureChildren(parent, 1000)
	if err != nil || i >= len(kids) {
		t.Fatalf("child %d: %v (%d kids)", i, err, len(kids))
	}
	return kids[i]
}

func openStr(t *testing.T, s string) *Document {
	t.Helper()
	d, err := openPasted(1, []byte(s))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func TestTreeEditSplicesStayValid(t *testing.T) {
	pretty := "{\n  \"a\": 1,\n  \"b\": [\n    true\n  ],\n  \"c\": {}\n}"
	compact := `{"a":1,"b":[true],"c":{}}`
	for _, src := range []string{pretty, compact} {
		d := openStr(t, src)
		data := d.Data()
		root := d.Root()
		a := childOf(t, d, root, 0)
		b := childOf(t, d, root, 1)
		c := childOf(t, d, root, 2)
		check := func(name string, e spliceEdit, err error, want ...string) string {
			t.Helper()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			out := string(e.apply(data))
			if err := validate([]byte(out)); err != nil {
				t.Fatalf("%s produced invalid JSON %q: %v", name, out, err)
			}
			for _, w := range want {
				if !strings.Contains(strings.ReplaceAll(strings.ReplaceAll(out, " ", ""), "\n", ""), w) {
					t.Fatalf("%s: %q lacks %q", name, out, w)
				}
			}
			if e.selStart >= 0 && e.selStart < len(out) && name != "delete only" {
				if _, _, err := valueHeaderFast([]byte(out), e.selStart); err != nil {
					t.Fatalf("%s: selStart %d is not a value in %q", name, e.selStart, out)
				}
			}
			return out
		}
		e, err := editValue(data, a, []byte(`"x"`))
		check("value", e, err, `"a":"x"`)
		e, err = editKey(data, a, "renamed", map[string]bool{"b": true, "c": true})
		check("key", e, err, `"renamed":1`)
		if _, err := editKey(data, a, "b", map[string]bool{"b": true}); err == nil {
			t.Fatal("duplicate key accepted")
		}
		item, off := entry(Object, "n", keySep(data, a), []byte("null"))
		e, err = insertAfter(data, a, item, off)
		check("insert after", e, err, `"a":1,"n":null,"b"`)
		item, off = entry(Array, "", nil, []byte("2"))
		e, err = appendInto(data, b, item, off)
		check("append array", e, err, `[true,2]`)
		item, off = entry(Object, "k", keySep(data, a), []byte("null"))
		e, err = appendInto(data, c, item, off)
		check("append empty", e, err, `"c":{"k":null}`)
		e, err = appendInto(data, root, item, off)
		check("append root", e, err, `"c":{},"k":null}`)
		e, err = deleteEntry(data, root, a)
		check("delete first", e, err, `{"b":`)
		e, err = deleteEntry(data, root, c)
		check("delete last", e, err, `[true]}`)
		e, err = deleteEntry(data, b, childOf(t, d, b, 0))
		check("delete only", e, err, `"b":[]`)
	}
	// Pretty documents keep their indentation.
	d := openStr(t, pretty)
	a := childOf(t, d, d.Root(), 0)
	item, off := entry(Object, "n", keySep(d.Data(), a), []byte("null"))
	e, _ := insertAfter(d.Data(), a, item, off)
	if out := string(e.apply(d.Data())); !strings.Contains(out, "\"a\": 1,\n  \"n\": null,\n  \"b\"") {
		t.Fatalf("pretty insert = %q", out)
	}
}

func TestParseValueInput(t *testing.T) {
	for in, want := range map[string]string{
		"42": "42", "true": "true", "null": "null", `"hi"`: `"hi"`,
		"hello world": `"hello world"`, "": `""`, "{}": "{}", `[1,2]`: `[1,2]`,
		"01": `"01"`, `say "x"`: `"say \"x\""`,
	} {
		got, _, err := parseValueInput(in)
		if err != nil || string(got) != want {
			t.Errorf("parseValueInput(%q) = %s, %v; want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"{a", "[1,", `"open`} {
		if _, _, err := parseValueInput(bad); err == nil {
			t.Errorf("parseValueInput(%q) accepted", bad)
		}
	}
}

func TestDiffRemap(t *testing.T) {
	from := []byte(`{"a":1,"b":{"c":2}}`)
	to := []byte(`{"a":12345,"b":{"c":2}}`)
	m := diffRemap(from, to)
	if k, ok := m(11); !ok || k != 15 { // "b"'s object start moves by 4
		t.Fatalf("remap(11) = %d %v", k, ok)
	}
	if k, ok := m(0); !ok || k != 0 {
		t.Fatalf("remap(0) = %d %v", k, ok)
	}
}
