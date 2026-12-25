package stacktrace

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const booking = `java.lang.RuntimeException: Booking 881 failed
	at com.acme.booking.BookingService.confirm(BookingService.java:142)
	at org.springframework.web.servlet.FrameworkServlet.service(FrameworkServlet.java:883)
	at java.base/java.lang.Thread.run(Thread.java:840)
Caused by: com.mongodb.MongoTimeoutException: Timed out after 30000 ms
	at com.mongodb.internal.connection.BaseCluster.selectServer(BaseCluster.java:177)
	at com.acme.booking.BookingRepository.find(BookingRepository.java:58)
	at com.acme.booking.BookingService.confirm(BookingService.java:139)
	... 2 more
`

// outline is a trace in one line: exceptions from the outside in, with their
// stack lines, and what the reader has to say about it.
func outline(t *Trace) string {
	var walk func(e *Exception) string
	walk = func(e *Exception) string {
		s := fmt.Sprintf("%s:%d", e.title(), len(e.full))
		if e.missing > 0 {
			s += fmt.Sprintf("+%d", e.missing)
		}
		for _, x := range e.Suppressed {
			s += " (" + walk(x) + ")"
		}
		if e.Cause != nil {
			s += " > " + walk(e.Cause)
		}
		return s
	}
	s := walk(t.Top)
	if t.Count > 1 {
		s += fmt.Sprintf(" x%d", t.Count)
	}
	if t.CutStart {
		s += " cut-start"
	}
	if t.CutEnd {
		s += " cut-end"
	}
	if t.Unread > 0 {
		s += fmt.Sprintf(" unread%d", t.Unread)
	}
	if t.Dropped > 0 {
		s += fmt.Sprintf(" dropped%d", t.Dropped)
	}
	return s
}

func outlines(src string) string {
	var out []string
	for _, t := range read(src).Traces {
		out = append(out, outline(t))
	}
	return strings.Join(out, " | ")
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestReadAnyFormat(t *testing.T) {
	const want = "RuntimeException:3 > MongoTimeoutException:5"
	escaped := strings.Trim(quoted(booking), `"`)
	prefixed := func(prefix string) string {
		return prefix + strings.ReplaceAll(strings.TrimSpace(booking), "\n", "\n"+prefix)
	}
	log := "2026-12-24 15:05:05.001  INFO 1 --- [main] c.a.b.App : starting\n"
	for name, src := range map[string]string{
		"plain":               booking,
		"thread":              `Exception in thread "main" ` + booking,
		"quoted":              prefixed("> "),
		"no tabs":             strings.ReplaceAll(booking, "\t", ""),
		"spaces":              strings.ReplaceAll(booking, "\t", "    "),
		"log around":          log + log + "2026-12-24 15:05:06.123 ERROR 1 --- [exec-1] c.a.b.App : oh no\n\n" + booking + log + log,
		"name in the line":    log + "2026-12-24 15:05:06.123 ERROR [exec-1] c.a.b.App - oh no: " + booking + log,
		"other threads":       strings.ReplaceAll(booking, "883)\n", "883)\n"+log),
		"named twice":         "15:05:06 ERROR Servlet.service() threw exception [Request failed: java.lang.RuntimeException: Booking 881 failed] with root cause\n" + booking,
		"escaped":             escaped,
		"escaped twice":       strings.Trim(quoted(escaped), `"`),
		"escaped tabs":        strings.ReplaceAll(booking, "\t", `\t`),
		"crlf escaped":        strings.ReplaceAll(escaped, `\n`, `\r\n`),
		"log line, escaped":   "2026-12-24T08:05:06Z ERROR oh no " + escaped + " traceId=1f",
		"logfmt":              `level=error ts=2026-12-24T08:05:06Z msg="oh no" stack="` + escaped + `"`,
		"json":                `{"@timestamp":"2026-12-24T08:05:06Z","level":"ERROR","message":"oh no","stack_trace":"` + escaped + `","thread_name":"exec-1"}`,
		"json lines":          `{"message":"up"}` + "\n" + `{"message":"oh no","stack_trace":"` + escaped + `"}` + "\n" + `{"message":"bye"}`,
		"json, nested":        `{"labels":{"app":"booking"},"line":` + quoted(`{"message":"oh no","error":{"stack_trace":"`+escaped+`"}}`) + `}`,
		"json, pretty":        "{\n  \"error\": {\n    \"stack_trace\": \"" + escaped + "\"\n  }\n}",
		"json, cut":           `{"message":"oh no","stack_trace":"` + escaped + `","thread_na`,
		"json, prefix":        `2026-12-24T08:05:06Z booking-7f {"message":"oh no","stack_trace":"` + escaped + `"}`,
		"json, list of lines": `{"message":"oh no","error.stack_trace":["` + strings.Join(strings.Split(strings.TrimSuffix(escaped, `\n`), `\n`), `","`) + `"]}`,
		"json array":          `[{"line":"up"},{"line":"` + escaped + `"}]`,
		"csv":                 "time,line\n1798099506,\"oh no " + strings.ReplaceAll(booking, `"`, `""`) + "\"\n",
		"syslog":              "Dec 24 15:05:06 host app[7]: " + strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(booking), "\n", "#012"), "\t", "#011"),
		"html":                strings.ReplaceAll(booking, "\t", "&#9;"),
		"one line":            "ERROR oh no " + strings.Join(strings.Fields(booking), " "),
		"pipes":               strings.ReplaceAll(strings.TrimSpace(booking), "\n", "|"),
		"compose":             prefixed("booking-1  | "),
		"kubectl":             prefixed("[pod/booking-7f9/app] "),
		"cri":                 prefixed("2026-12-24T08:05:06.123456789Z stderr F "),
		"timestamps":          prefixed("2026-12-24T08:05:06.123456789Z "),
		"colours":             "\x1b[31mERROR\x1b[0;39m oh no\n\x1b[31m" + strings.ReplaceAll(booking, "\n", "\x1b[m\n"),
		"colours, no escape":  "[31mERROR[0;39m oh no\n" + booking,
		"logback jars":        strings.ReplaceAll(booking, ")\n", ") ~[app.jar!/:1.0]\n"),
		"logback omitted":     strings.ReplaceAll(booking, "... 2 more", "... 2 common frames omitted"),
		"nbsp":                strings.ReplaceAll(booking, "\t", "\u00a0\u00a0\u00a0"),
		"grafana, reversed": "2026-12-24 15:05:07 INFO x\n" + func() string {
			ls := strings.Split(strings.TrimSpace(booking), "\n")
			for i, j := 0, len(ls)-1; i < j; i, j = i+1, j-1 {
				ls[i], ls[j] = ls[j], ls[i]
			}
			return strings.Join(ls, "\n")
		}(),
	} {
		if got := outlines(src); got != want {
			t.Errorf("%s: %s, want %s\n%s", name, got, want, src)
			continue
		}
		root := read(src).Traces[0].Root()
		if root.Message != "Timed out after 30000 ms" {
			t.Errorf("%s: root message %q", name, root.Message)
		}
	}
}

func TestReadShapes(t *testing.T) {
	const at = "\tat com.acme.A.a(A.java:1)\n\tat com.acme.B.b(B.java:2)\n\tat com.acme.Main.main(Main.java:3)\n"
	for name, tc := range map[string][2]string{
		"custom name":       {"com.acme.BookingFailed: no seat\n" + at, "BookingFailed:3"},
		"custom in a line":  {"2026-12-24 15:05:06 ERROR com.acme.App - com.acme.BookingFailed: no seat\n" + at, "BookingFailed:3"},
		"several":           {"java.io.IOException: a\n" + at + "10:00:01 INFO x\njava.lang.Error\n" + at, "IOException:3 | Error:3"},
		"repeated":          {strings.Repeat("10:00:01 ERROR failed 7\njava.io.IOException: a\n"+at, 3), "IOException:3 x3"},
		"kotlin and jar":    {"java.lang.Error\n\tat app//com.acme.AKt.go-impl(A.kt:7)\n\tat com.acme.T.should do it(T.kt:9)\n", "Error:2"},
		"lambda and native": {"java.lang.Error\n\tat com.acme.A$$Lambda/0x00007f1.run(Unknown Source)\n\tat com.acme.A$$Lambda$14/12345.run(Unknown Source)\n\tat java.base@17.0.1/sun.nio.Net.poll(Native Method)\n\tat com.acme.A.<init>(A.java)\n", "Error:4"},
		"message like at":   {"com.acme.JsonException: bad\n at [Source: (String)\"{\"; line: 1, column: 5]\nmore text (see at docs)\n" + at, "JsonException:3"},
		"suppressed":        {"java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\tSuppressed: java.io.IOException: c\n\t\tat com.acme.R.close(R.java:5)\n\t\t... 1 more\n\tCaused by: java.lang.Exception: d\n\t\t... 2 more\nCaused by: java.lang.NullPointerException\n\tat com.acme.N.n(N.java:1)\n\t... 1 more\n", "Error:1 (IOException:2 > Exception:2) > NullPointerException:2"},
		"root cause first":  {"java.lang.NullPointerException: n\n\tat com.acme.N.n(N.java:1)\n\t... 1 common frames omitted\nWrapped by: java.lang.Error: x\n\tat com.acme.Main.main(Main.java:3)\n", "Error:1 > NullPointerException:2"},
		"array":             {"10:00:01 WARN stack [com.acme.A.a(A.java:1), java.base/java.lang.Thread.run(Thread.java:840)]", "Unknown exception:2 cut-start"},
		"log4j json": {`{"level":"ERROR","thrown":{"name":"java.lang.Error","message":"x","extendedStackTrace":[{"class":"com.acme.A","method":"a","file":"A.java","line":1}],"cause":{"name":"java.io.IOException","message":"y","extendedStackTrace":[{"class":"com.acme.B","method":"b","file":"B.java","line":2}]}}}`,
			"Error:1 > IOException:1"},
		"shortened":     {"java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\t... 12 frames truncated (including 10 common frames)\n", "Error:1 dropped2"},
		"no brackets":   {"java.lang.Error: x\n\tat com.acme.A.a:12\n\tat com.acme.Main.main(Main.java:3)\n", "Error:2"},
		"cut in a line": {"java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\tat com.acme.B.lo", "Error:1 cut-end"},
		"cut in bracks": {"java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\tat com.acme.B.long(B.ja", "Error:1 cut-end"},
		"cut json":      {`{"stack_trace":"java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\tat com.acme.B.lo`, "Error:1 cut-end"},
		"cut cause":     {"java.lang.Error: x\n" + at + "Caused by: java.io.IOException: y\n\tat com.acme.Z.z(Z.java:1)\n", "Error:3 > IOException:1 cut-end"},
		"cut top":       {at + "Caused by: java.io.IOException: y\n\tat com.acme.Z.z(Z.java:1)\n\t... 3 more\n", "Unknown exception:3 > IOException:4 cut-start"},
		"only a cause":  {"Caused by: java.io.IOException: y\n\tat com.acme.Z.z(Z.java:1)\n\t... 3 more\n", "Unknown exception:0 > IOException:1+3 cut-start"},
		"unreadable":    {"java.lang.Error: x\n\tat com.acme.A.a(A.java:1)\n\tat com.acme.B.b(line 2, col 3)\n\tat com.acme.Main.main(Main.java:3)\n", "Error:2 unread1"},
		"only a name":   {"10:00:01 ERROR java.lang.NullPointerException: null\n10:00:02 INFO x", "NullPointerException:0"},
		"nothing":       {"10:00:01 INFO started at 10:00 (see docs.html)\nSome Exception happened, look at foo (bar) com.acme.ErrorHandler", ""},
		"empty":         {"", ""},
	} {
		if got := outlines(tc[0]); got != tc[1] {
			t.Errorf("%s: %s, want %s", name, got, tc[1])
		}
	}
}

func TestReadWrappedByTheTerminal(t *testing.T) {
	src := "2026-12-24 15:05:06.123 ERROR 1 --- [exec-1] c.a.b.App : oh no\n" + booking
	for width := 60; width < 110; width++ {
		var b strings.Builder
		for _, l := range strings.Split(strings.ReplaceAll(src, "\t", "        "), "\n") {
			for len(l) > width {
				b.WriteString(l[:width] + "\n")
				l = l[width:]
			}
			b.WriteString(l + "\n")
		}
		if got := outlines(b.String()); got != "RuntimeException:3 > MongoTimeoutException:5" {
			t.Errorf("width %d: %s\n%s", width, got, b.String())
		}
	}
}

func TestReadOtherLanguages(t *testing.T) {
	for want, src := range map[string]string{
		"Python":     "Traceback (most recent call last):\n  File \"a.py\", line 3, in <module>\nValueError: x",
		"JavaScript": "TypeError: x is not a function\n    at foo (/srv/app.js:10:5)\n    at node:internal/main:1:2",
		".NET":       "System.NullReferenceException: x\n   at Acme.Booking.Confirm(Int32 id) in C:\\src\\Booking.cs:line 42",
		"Go":         "panic: x\n\ngoroutine 1 [running]:\nmain.main()\n\t/src/main.go:5 +0x1d",
	} {
		if r := read(src); r.Other != want || len(r.Traces) > 0 {
			t.Errorf("%s: got %q and %s", want, r.Other, outlines(src))
		}
	}
}

func TestOwnCode(t *testing.T) {
	f := func(s string) Frame { return framesIn("\tat " + s)[0].f }
	auto := newOwner("", read("java.lang.Error\n\tat com.acme.A.a(A.java:1)\n").Traces)
	set := newOwner("com.acme.booking, org.springframework.samples.*", nil)
	for _, tc := range []struct {
		line      string
		auto, set bool
	}{
		{"com.acme.booking.B.confirm(B.java:1)", true, true},
		{"com.acme.bookings.B.confirm(B.java:1)", true, false},
		{"c.a.booking.B.confirm(B.java:1)", true, true},
		{"c.m.internal.X.y(X.java:1)", false, false},
		{"com.acme.booking.B$$SpringCGLIB$$0.confirm(<generated>)", false, false},
		{"org.springframework.samples.Pet.get(Pet.java:1)", false, true},
		{"o.s.web.servlet.DispatcherServlet.doGet(DispatcherServlet.java:1)", false, false},
		{"java.base/java.util.HashMap.get(HashMap.java:1)", false, false},
		{"com.mongodb.client.X.y(X.java:1)", false, false},
		{"com.mongodbtools.X.y(X.java:1)", true, false},
		{"Main.main(Main.java:1)", true, false},
	} {
		if g := auto.own(f(tc.line)); g != tc.auto {
			t.Errorf("found %s = %v", tc.line, g)
		}
		if g := set.own(f(tc.line)); g != tc.set {
			t.Errorf("set %s = %v", tc.line, g)
		}
	}
	// A logger that prints where classes come from settles it.
	jars := newOwner("", read("java.lang.Error\n\tat com.acme.A.a(A.java:1) ~[classes!/:1]\n\tat io.partner.Client.go(Client.java:1) ~[partner-1.jar:1]\n").Traces)
	if !jars.own(f("com.acme.x.B.b(B.java:1)")) || jars.own(f("io.partner.Client.go(Client.java:1)")) {
		t.Error("jar names ignored")
	}
}

func TestText(t *testing.T) {
	r := read(strings.Trim(quoted("ERROR oh no "+booking), `"`))
	if got := r.Traces[0].Text(); got != strings.ReplaceAll(booking, "java.base/", "") {
		t.Errorf("Text:\n%s", got)
	}
	want := `com.mongodb.MongoTimeoutException: Timed out after 30000 ms
	at com.mongodb.internal.connection.BaseCluster.selectServer(BaseCluster.java:177)
	at com.acme.booking.BookingRepository.find(BookingRepository.java:58)
	at com.acme.booking.BookingService.confirm(BookingService.java:139)
	... 2 library lines
Wrapped by: java.lang.RuntimeException: Booking 881 failed
	at com.acme.booking.BookingService.confirm(BookingService.java:142)
`
	if got := r.Traces[0].Short(newOwner("", r.Traces).own); got != want {
		t.Errorf("Short:\n%s", got)
	}
}

func TestRepeatedLinesAreShownOnce(t *testing.T) {
	src := "java.lang.StackOverflowError\n" + strings.Repeat("\tat com.acme.A.a(A.java:1)\n\tat com.acme.A.b(A.java:2)\n", 512)
	tr := read(src).Traces[0]
	if tr.CutEnd {
		t.Error("Java itself stops at 1024 lines")
	}
	blocks, reps := cycles(tr.Root().full)
	if len(blocks) != 1 || len(blocks[0]) != 2 || reps[0] != 512 {
		t.Errorf("cycles = %v %v", blocks, reps)
	}
}

// Whatever is pasted, reading it must not fail.
func FuzzRead(f *testing.F) {
	f.Add(booking)
	f.Add(quoted(booking))
	f.Add("... 3 more\nCaused by: a.B: c\n\tat a.b.C.d(E.java:1)\nSuppressed: a.B\nWrapped by: a.B")
	f.Fuzz(func(t *testing.T, s string) {
		r := read(s)
		o := newOwner("", r.Traces)
		for _, x := range r.Traces {
			_, _, _ = x.Short(o.own), x.Text(), x.Parts()
		}
	})
}
