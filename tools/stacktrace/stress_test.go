package stacktrace

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

// TestAnyOrder feeds pieces of traces in every kind of order: broken input
// must neither crash nor hang the reader.
func TestAnyOrder(t *testing.T) {
	pieces := []string{
		"java.lang.Error: x", "Caused by: java.io.IOException: y", "\tCaused by: a.b.C: z", "\tSuppressed: a.B: c", "\t\tSuppressed: a.B", "Wrapped by: a.B: d", "\tWrapped by: a.D",
		"\tat a.b.C.d(E.java:1)", "\tat a.b.C.e(E.java:2)", "\t\tat a.b.F.g(F.java:3)", "\t... 3 more", "\t... 1 more", "... 2 frames truncated", "10:00:01 INFO x", "text", "", "Original Stack Trace:",
		`\n\tat a.b.C.d(E.java:1)`, `{"log":"x\n\tat a.b.C.d(E.java:1)"}`, `{"a":[{"b":`, "Caused by: [CIRCULAR REFERENCE: a.B: x]", "a.b.C.d(E.java:1), a.b.C.d(E.java:1)", "\\", "(", "at ", "\x1b[0m",
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		var b strings.Builder
		for n := r.Intn(14); n >= 0; n-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
			if r.Intn(8) > 0 {
				b.WriteByte('\n')
			}
		}
		s, done := b.String(), make(chan any, 1)
		go func() {
			defer func() { done <- recover() }()
			g := read(s)
			o := newOwner("", g.Traces)
			for _, x := range g.Traces {
				_, _, _ = x.Short(o.own), x.Text(), x.Parts()
			}
		}()
		select {
		case p := <-done:
			if p != nil {
				t.Fatalf("panic %v on %q", p, s)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("hangs on %q", s)
		}
	}
}
