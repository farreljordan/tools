package base64

import "testing"

func TestEncodeDecode(t *testing.T) {
	tl := New().(*Tool)
	tl.input.SetText("hello world")
	tl.encode()
	if got := tl.output.Text(); got != "aGVsbG8gd29ybGQ=" {
		t.Fatalf("encoded = %q", got)
	}
	tl.input.SetText(tl.output.Text())
	tl.encode()
	tl.decode()
	if got := tl.output.Text(); got != "hello world" {
		t.Fatalf("decoded = %q", got)
	}
}

func TestDecodeRejectsGarbage(t *testing.T) {
	tl := New().(*Tool)
	tl.input.SetText("not base64!!")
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
