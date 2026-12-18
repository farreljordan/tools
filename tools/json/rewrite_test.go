package json

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gioui.org/layout"
)

const rwDoc = `{
  "user": {"name": "Ana", "Email": "ana@x.io", "age": 31, "admin": true, "tags": ["a", "b"], "note": null},
  "items": [
    {"id": 1, "token": "t-1", "price": 9.5},
    {"id": 2, "token": "t-2", "price": 1e3}
  ],
  "email": "root@x.io"
}`

func TestRewrite(t *testing.T) {
	cases := []struct {
		name  string
		o     rewriteOpts
		want  string // compact form of the expected result
		count int
	}{
		{
			name:  "redact all by type keeps structure",
			o:     rewriteOpts{Mode: rewriteRedact},
			want:  `{"user":{"name":"","Email":"","age":0,"admin":false,"tags":["",""],"note":null},"items":[{"id":0,"token":"","price":0},{"id":0,"token":"","price":0}],"email":""}`,
			count: 13,
		},
		{
			name:  "redact all to custom",
			o:     rewriteOpts{Mode: rewriteRedact, To: &redactTo{Str: customValue("[REDACTED]"), Num: customValue("[REDACTED]"), Bool: customValue("[REDACTED]"), Null: customValue("[REDACTED]")}},
			want:  `{"user":{"name":"[REDACTED]","Email":"[REDACTED]","age":"[REDACTED]","admin":"[REDACTED]","tags":["[REDACTED]","[REDACTED]"],"note":"[REDACTED]"},"items":[{"id":"[REDACTED]","token":"[REDACTED]","price":"[REDACTED]"},{"id":"[REDACTED]","token":"[REDACTED]","price":"[REDACTED]"}],"email":"[REDACTED]"}`,
			count: 14,
		},
		{
			name:  "redact by keys any depth, case-insensitive",
			o:     rewriteOpts{Mode: rewriteRedact, Keys: []string{"email", "token"}},
			want:  `{"user":{"name":"Ana","Email":"","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"","price":9.5},{"id":2,"token":"","price":1e3}],"email":""}`,
			count: 4,
		},
		{
			name:  "redact by keys, match case",
			o:     rewriteOpts{Mode: rewriteRedact, Keys: []string{"email"}, MatchCase: true},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"t-1","price":9.5},{"id":2,"token":"t-2","price":1e3}],"email":""}`,
			count: 1,
		},
		{
			name:  "redact container by type",
			o:     rewriteOpts{Mode: rewriteRedact, Keys: []string{"user", "items"}},
			want:  `{"user":{},"items":[],"email":"root@x.io"}`,
			count: 2,
		},
		{
			name:  "redact container keeping structure",
			o:     rewriteOpts{Mode: rewriteRedact, Keys: []string{"tags"}, To: &redactTo{Str: []byte(`""`)}},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["",""],"note":null},"items":[{"id":1,"token":"t-1","price":9.5},{"id":2,"token":"t-2","price":1e3}],"email":"root@x.io"}`,
			count: 2,
		},
		{
			name:  "replace value first match",
			o:     rewriteOpts{Mode: rewriteValue, Keys: []string{"token"}, Value: customValue("x"), FirstOnly: true},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"x","price":9.5},{"id":2,"token":"t-2","price":1e3}],"email":"root@x.io"}`,
			count: 1,
		},
		{
			name:  "replace all values with JSON literal",
			o:     rewriteOpts{Mode: rewriteValue, Keys: []string{"id"}, Value: customValue("null")},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":null,"token":"t-1","price":9.5},{"id":null,"token":"t-2","price":1e3}],"email":"root@x.io"}`,
			count: 2,
		},
		{
			name:  "replace value by path with wildcard",
			o:     rewriteOpts{Mode: rewriteValue, Keys: []string{"$.items[*].price"}, Value: customValue("0")},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"t-1","price":0},{"id":2,"token":"t-2","price":0}],"email":"root@x.io"}`,
			count: 2,
		},
		{
			name:  "replace value by exact path",
			o:     rewriteOpts{Mode: rewriteValue, Keys: []string{"$.items[1].token", `$["email"]`}, Value: customValue(`{"a":1}`)},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"t-1","price":9.5},{"id":2,"token":{"a":1},"price":1e3}],"email":{"a":1}}`,
			count: 2,
		},
		{
			name:  "replace text everywhere, case-insensitive",
			o:     rewriteOpts{Mode: rewriteText, Find: "X.IO", With: "example.com"},
			want:  `{"user":{"name":"Ana","Email":"ana@example.com","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"t-1","price":9.5},{"id":2,"token":"t-2","price":1e3}],"email":"root@example.com"}`,
			count: 2,
		},
		{
			name:  "replace text only under keys, never numbers",
			o:     rewriteOpts{Mode: rewriteText, Find: "t-", With: "tok_", Keys: []string{"items"}},
			want:  `{"user":{"name":"Ana","Email":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"tok_1","price":9.5},{"id":2,"token":"tok_2","price":1e3}],"email":"root@x.io"}`,
			count: 2,
		},
		{
			name:  "replace text in keys",
			o:     rewriteOpts{Mode: rewriteText, Find: "mail", With: "MAIL", MatchCase: true, InKeys: true},
			want:  `{"user":{"name":"Ana","EMAIL":"ana@x.io","age":31,"admin":true,"tags":["a","b"],"note":null},"items":[{"id":1,"token":"t-1","price":9.5},{"id":2,"token":"t-2","price":1e3}],"eMAIL":"root@x.io"}`,
			count: 2,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := rewrite([]byte(rwDoc), c.o)
			if err != nil {
				t.Fatal(err)
			}
			if !json.Valid(res.out()) {
				t.Fatalf("invalid output: %s", res.out())
			}
			if got := compact(t, res.out()); got != c.want {
				t.Fatalf("got\n%s\nwant\n%s", got, c.want)
			}
			if res.Count != c.count {
				t.Fatalf("count = %d, want %d", res.Count, c.count)
			}
			// Formatting outside the edits is kept.
			if !strings.HasPrefix(string(res.out()), "{\n  \"user\": ") || !strings.Contains(string(res.out()), "\n  \"items\": [") {
				t.Fatalf("layout changed:\n%s", res.out())
			}
		})
	}
}

func compact(t *testing.T, b []byte) string {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, b); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRewriteEscapesAndUnicode(t *testing.T) {
	doc := `{"k\"ey":"a\"b é é","emoji":"😀 hi"}`
	res, err := rewrite([]byte(doc), rewriteOpts{Mode: rewriteText, Find: "é", With: "<e>", MatchCase: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(res.out()), `{"k\"ey":"a\"b <e> <e>","emoji":"😀 hi"}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	res, err = rewrite([]byte(doc), rewriteOpts{Mode: rewriteRedact, Keys: []string{`k"ey`}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(res.out()), `{"k\"ey":"","emoji":"😀 hi"}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	res, err = rewrite([]byte(doc), rewriteOpts{Mode: rewriteRedact, Keys: []string{`$["k\"ey"]`}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(res.out()), `{"k\"ey":"","emoji":"😀 hi"}`; got != want {
		t.Fatalf("path: got %s want %s", got, want)
	}
}

func TestRewriteScalarsAndRoot(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`"x"`, `""`},
		{` 12 `, ` 0 `},
		{`[]`, `[]`},
		{`{}`, `{}`},
		{`[[1,[true,null]],{"a":{}}]`, `[[0,[false,null]],{"a":{}}]`},
	} {
		res, err := rewrite([]byte(c.in), rewriteOpts{Mode: rewriteRedact})
		if err != nil {
			t.Fatal(err)
		}
		if string(res.out()) != c.want {
			t.Fatalf("%s: got %s want %s", c.in, res.out(), c.want)
		}
	}
	res, _ := rewrite([]byte(`{"a":1}`), rewriteOpts{Mode: rewriteValue, Keys: []string{"$"}, Value: []byte(`null`)})
	if string(res.out()) != `null` {
		t.Fatalf("root path: %s", res.out())
	}
}

func TestRewriteErrors(t *testing.T) {
	if _, err := rewrite([]byte(`{"a":`), rewriteOpts{Mode: rewriteRedact}); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	if _, err := rewrite([]byte(`{}`), rewriteOpts{Mode: rewriteValue, Value: []byte(`1`)}); err == nil {
		t.Fatal("replace value without keys accepted")
	}
	if _, err := rewrite([]byte(`{}`), rewriteOpts{Mode: rewriteText}); err == nil {
		t.Fatal("empty find accepted")
	}
	if _, err := rewrite([]byte(`{}`), rewriteOpts{Mode: rewriteRedact, Keys: []string{"$.a[x]"}}); err == nil {
		t.Fatal("bad path accepted")
	}
	res, err := rewrite([]byte(`{"a":"b"}`), rewriteOpts{Mode: rewriteText, Find: "zzz"})
	if err != nil || res.Count != 0 || string(res.out()) != `{"a":"b"}` {
		t.Fatalf("no-op: %v %d %s", err, res.Count, res.out())
	}
}

func TestRewriteRemap(t *testing.T) {
	in := []byte(`{"a":"long value","b":{"c":1},"d":[1,2]}`)
	res, err := rewrite(in, rewriteOpts{Mode: rewriteRedact, Keys: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	remap := res.remap()
	for _, key := range []string{`{"c"`, `[1,2]`} {
		old := strings.Index(string(in), key)
		nk, ok := remap(old)
		if !ok || !strings.HasPrefix(string(res.out()[nk:]), key) {
			t.Fatalf("remap %q: %d -> %d ok=%v", key, old, nk, ok)
		}
	}
	if _, ok := remap(strings.Index(string(in), "long")); ok {
		t.Fatal("offset inside a replaced span mapped")
	}
}

func TestParseKeySpecs(t *testing.T) {
	got := parseKeySpecs(" password, token \n$[\"a,b\"].c ,, api_key")
	want := []string{"password", "token", `$["a,b"].c`, "api_key"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

// customValue (test helper) turns text into a JSON literal: valid JSON is used as
// typed (42, true, null, "quoted", {"a":1}); anything else becomes a string.
func customValue(s string) []byte {
	t := strings.TrimSpace(s)
	if t != "" && json.Valid([]byte(t)) {
		return []byte(t)
	}
	out, _ := escapeString([]byte(s))
	return out
}

func BenchmarkRewriteRedactAll(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("[")
	for i := 0; i < 20000; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"id":123,"name":"some name here","email":"a@b.c","tags":["x","y"],"ok":true}`)
	}
	sb.WriteString("]")
	data := []byte(sb.String())
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := rewrite(data, rewriteOpts{Mode: rewriteRedact, Keys: []string{"email", "name"}}); err != nil {
			b.Fatal(err)
		}
	}
}

func TestApplyRewriteUndoAndCopy(t *testing.T) {
	const src = "{\n  \"user\": {\"name\": \"Ana\", \"password\": \"hunter2\"},\n  \"n\": 5\n}"
	tl, h := pastedTool(t, src)
	gtx := layout.Context{}
	tl.rw.mode = rewriteRedact
	tl.rw.byKeys = true
	tl.rw.keys.sel = []string{"password", "n"}
	tl.applyRewrite(gtx, false)
	tl.closeRetired()
	want := "{\n  \"user\": {\"name\": \"Ana\", \"password\": \"\"},\n  \"n\": 0\n}"
	if got := string(tl.Active().Data()); got != want {
		t.Fatalf("apply: %s", got)
	}
	if !strings.HasPrefix(lastNote(h), "Redacted 2 values") {
		t.Fatalf("note = %q", lastNote(h))
	}
	tl.undoAction(gtx, false)
	tl.closeRetired()
	if got := string(tl.Active().Data()); got != src {
		t.Fatalf("undo: %s", got)
	}
	tl.undoAction(gtx, true)
	tl.closeRetired()
	if got := string(tl.Active().Data()); got != want {
		t.Fatalf("redo: %s", got)
	}

	// Missing keys is a form error, not a toast or a change.
	tl.rw.keys.sel = nil
	tl.applyRewrite(gtx, false)
	if tl.rw.err == "" {
		t.Fatal("empty keys accepted")
	}

	// No matches leaves the document alone.
	tl.rw.keys.sel = []string{"nothing_here"}
	before := string(tl.Active().Data())
	tl.applyRewrite(gtx, false)
	tl.closeRetired()
	if string(tl.Active().Data()) != before || !strings.HasPrefix(lastNote(h), "No matches") {
		t.Fatalf("no-match changed the doc or note=%q", lastNote(h))
	}
}

func TestApplyRewriteKeepsRawEdits(t *testing.T) {
	tl, _ := pastedTool(t, `{"a":"x"}`)
	gtx := layout.Context{}
	tl.rawView, tl.editing, tl.editDirty = true, true, true
	tl.rawArea.Editor.SetText(`{"a":"x","b":"secret"}`)
	tl.rw.mode = rewriteValue
	tl.rw.valKeys.other.SetText("b") // typed, not yet added: still counts
	tl.rw.valueEd.SetText("***")
	tl.applyRewrite(gtx, false)
	tl.closeRetired()
	if got := string(tl.Active().Data()); got != `{"a":"x","b":"***"}` {
		t.Fatalf("got %s", got)
	}
}

func TestPreviewToken(t *testing.T) {
	long := `"` + strings.Repeat(`a\né\\`, 400) + `"`
	p := previewToken([]byte(long))
	if len(p) > previewLimit+1 || p[0] != '"' || p[len(p)-1] != '"' {
		t.Fatalf("bad preview len=%d", len(p))
	}
	var s string
	if err := json.Unmarshal(p, &s); err != nil {
		t.Fatalf("preview is not a valid string token: %v", err)
	}
	var full string
	_ = json.Unmarshal([]byte(long), &full)
	if !strings.HasPrefix(full, s) {
		t.Fatal("preview is not a prefix of the value")
	}
	if short := []byte(`"abc"`); string(previewToken(short)) != `"abc"` {
		t.Fatal("short token changed")
	}
}

func TestRewriteValueKinds(t *testing.T) {
	var s rewriteState
	s.init()
	for _, c := range []struct {
		kind int
		in   string
		want string
	}{
		{vkText, "[REDACTED]", `"[REDACTED]"`},
		{vkText, "42", `"42"`},
		{vkText, "", `""`},
		{vkNumber, " -1.5 ", `-1.5`},
		{vkTrue, "ignored", `true`},
		{vkFalse, "", `false`},
		{vkNull, "", `null`},
		{vkJSON, `{"a":1}`, `{"a":1}`},
	} {
		s.valKind = c.kind
		s.valueEd.SetText(c.in)
		v, err := s.literal()
		if err != nil || string(v) != c.want {
			t.Fatalf("kind %d %q: got %s %v", c.kind, c.in, v, err)
		}
	}
	for _, c := range []struct {
		kind int
		in   string
	}{{vkNumber, "abc"}, {vkNumber, ""}, {vkNumber, "true"}, {vkJSON, "{a:1}"}, {vkJSON, ""}} {
		s.valKind = c.kind
		s.valueEd.SetText(c.in)
		if _, err := s.literal(); err == nil {
			t.Fatalf("kind %d %q accepted", c.kind, c.in)
		}
	}
}

func TestRedactPerType(t *testing.T) {
	var s rewriteState
	s.init()
	s.mode = rewriteRedact
	// Defaults: empty by type, null kept.
	o, err := s.options()
	if err != nil {
		t.Fatal(err)
	}
	res, _ := rewrite([]byte(`{"s":"x","n":5,"b":true,"z":null,"o":{"k":"v"}}`), o)
	if got := string(res.out()); got != `{"s":"","n":0,"b":false,"z":null,"o":{"k":""}}` {
		t.Fatalf("defaults: %s", got)
	}
	// Text to custom, numbers kept, objects by key emptied.
	s.red[rtText] = 3 // Custom text…
	s.strCustom.SetText("<gone>")
	s.red[rtNumber] = 4 // Keep as is
	s.red[rtObject] = 1 // {}
	s.byKeys = true
	s.keys.sel = []string{"s", "n", "o"}
	o, err = s.options()
	if err != nil {
		t.Fatal(err)
	}
	res, _ = rewrite([]byte(`{"s":"x","n":5,"b":true,"o":{"k":"v"}}`), o)
	if got := string(res.out()); got != `{"s":"<gone>","n":5,"b":true,"o":{}}` {
		t.Fatalf("custom: %s", got)
	}
	// Custom number must be a number.
	s.red[rtNumber] = 3
	s.numCustom.SetText("abc")
	if _, err := s.options(); err == nil {
		t.Fatal("bad custom number accepted")
	}
	// Everything kept is an error, not a silent no-op.
	s.red = [rtCount]int{rtText: 4, rtNumber: 4, rtBool: 3, rtNull: 0, rtObject: 0, rtArray: 0}
	if _, err := s.options(); err == nil {
		t.Fatal("all-keep accepted")
	}
}

func TestDiscoverKeys(t *testing.T) {
	got := discoverKeys([]byte(`{"a":{"id":1,"odd key":2},"items":[{"id":3},{"id":4,"x":[]}]}`), 100)
	var specs []string
	for _, k := range got {
		specs = append(specs, fmt.Sprintf("%s:%d", k.Spec, k.Count))
	}
	want := "a:1 id:3 odd key:1 items:1 x:1 $.a:1 $.a.id:1 $.a[\"odd key\"]:1 $.items:1 $.items[*].id:2 $.items[*].x:1"
	if strings.Join(specs, " ") != want {
		t.Fatalf("got  %s\nwant %s", strings.Join(specs, " "), want)
	}
	// Every discovered path parses and selects what it came from.
	for _, k := range got {
		if k.Path {
			if _, err := parsePathSpec(k.Spec); err != nil {
				t.Fatalf("%s: %v", k.Spec, err)
			}
		}
	}
	if n := len(discoverKeys([]byte(`[1,2]`), 10)); n != 0 {
		t.Fatalf("array of numbers has %d keys", n)
	}
}

func TestKeyPicker(t *testing.T) {
	var k keyPicker
	k.toggle("a")
	k.toggle("b")
	k.toggle("a")
	k.other.SetText("c, $.d[*]")
	if got := strings.Join(k.specs(), "|"); got != "b|c|$.d[*]" {
		t.Fatalf("specs = %s", got)
	}
	if err := k.addTyped(); err != nil || strings.Join(k.sel, "|") != "b|c|$.d[*]" || k.other.Text() != "" {
		t.Fatalf("addTyped: %v %q", err, k.sel)
	}
	k.other.SetText("$.x[y]")
	if err := k.addTyped(); err == nil {
		t.Fatal("bad path accepted")
	}
}
