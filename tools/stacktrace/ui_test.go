package stacktrace

import (
	"strings"
	"testing"
)

func texts(t *Tool) string {
	var b strings.Builder
	for _, r := range t.rows {
		switch r.kind {
		case rowProblems:
			b.WriteString("! " + strings.Join(problems(t.trace()), " "))
		case rowHead:
			b.WriteString("# " + r.part.Label + " " + r.part.Ex.title())
		case rowFrame:
			b.WriteString("- " + r.frame.place())
			if r.own {
				b.WriteString(" own")
			}
		case rowContext:
			continue
		default:
			b.WriteString("  " + r.text + " " + r.more)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestRows(t *testing.T) {
	x := New().(*Tool)
	x.load(booking)
	const want = `# Root cause MongoTimeoutException
  Timed out after 30000 ms 
- BaseCluster.java:177
- BookingRepository.java:58 own
- BookingService.java:139 own
  2 library lines Java, Spring
# Wrapped by RuntimeException
  Booking 881 failed 
- BookingService.java:142 own
  Then the same 2 lines as above 
`
	if got := texts(x); got != want {
		t.Errorf("rows:\n%s", got)
	}
	x.toggleAll()
	if got := texts(x); !strings.Contains(got, "- FrameworkServlet.java:883\n- Thread.java:840\n") {
		t.Errorf("unfolded:\n%s", got)
	}
	x.load("java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\tat com.acme.B.lo")
	if got := texts(x); !strings.HasPrefix(got, "! The end is cut off") {
		t.Errorf("cut off:\n%s", got)
	}
	if msg, _ := x.status(); !strings.Contains(msg, "1 trace only partly read") {
		t.Errorf("status %q", msg)
	}
	x.load("java.lang.StackOverflowError\n" + strings.Repeat("\tat com.acme.A.a(A.java:1)\n", 1024))
	if got := texts(x); !strings.Contains(got, "This line repeats 1023 more times") || len(x.rows) > 4 {
		t.Errorf("overflow:\n%s", got)
	}
}

func TestCount(t *testing.T) {
	for n, want := range map[int]string{1: "1 line", 5029: "5,029 lines", 10000: "10,000 lines", 123456: "123,456 lines"} {
		if got := count(n, "line"); got != want {
			t.Errorf("count(%d) = %q", n, got)
		}
	}
}
