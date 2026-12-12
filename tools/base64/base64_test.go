package base64

import "testing"

func TestEncodeDecode(t *testing.T) {
	tl := New().(*Tool)
	tl.in.SetText("hello world")
	tl.encode()
	if got := tl.out.Editor.Text(); got != "aGVsbG8gd29ybGQ=" {
		t.Fatalf("encoded = %q", got)
	}
	tl.in.SetText(tl.out.Editor.Text())
	tl.encode()
	tl.decode()
	if got := tl.out.Editor.Text(); got != "hello world" {
		t.Fatalf("decoded = %q", got)
	}
}

func TestDecodeRejectsGarbage(t *testing.T) {
	tl := New().(*Tool)
	tl.in.SetText("not base64!!")
	tl.decode()
	if tl.err == "" {
		t.Fatal("expected an error")
	}
}

func TestWrap(t *testing.T) {
	if got := wrap76("abcdefghij"); got != "abcdefghij" {
		t.Fatalf("wrap = %q", got)
	}
}
