package stacktrace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type truth struct {
	Class, Message string
	Frames         []string
	Cause          *truth
	Suppressed     []*truth
}

func noModule(s string) string {
	h, _, _ := strings.Cut(s, "$$Lambda")
	h, _, _ = strings.Cut(h, "(")
	return s[strings.LastIndexByte(h, '/')+1:]
}

func diffTruth(t *testing.T, where string, e *Exception, w *truth) {
	t.Helper()
	if e == nil || w == nil {
		if (e == nil) != (w == nil) {
			t.Errorf("%s: got %v want %v", where, e, w)
		}
		return
	}
	m := strings.TrimSpace(w.Message)
	if e.Class != w.Class || strings.Join(strings.Fields(e.Message), " ") != strings.Join(strings.Fields(m), " ") && !(e.Message == "null" && m == "") {
		t.Errorf("%s: header\n got %q\nwant %q", where, e.header(), w.Class+": "+m)
	}
	if len(e.full) != len(w.Frames) {
		t.Errorf("%s %s: %d frames (own %d more %d), want %d", where, e.Class, len(e.full), len(e.Frames), e.more, len(w.Frames))
	} else {
		for i, f := range e.full {
			if f.String() != noModule(w.Frames[i]) {
				t.Errorf("%s %s frame %d: %s want %s", where, e.Class, i, f, w.Frames[i])
				break
			}
		}
	}
	if len(e.Suppressed) != len(w.Suppressed) {
		t.Errorf("%s %s: %d suppressed want %d", where, e.Class, len(e.Suppressed), len(w.Suppressed))
	} else {
		for i := range e.Suppressed {
			diffTruth(t, where+"/s", e.Suppressed[i], w.Suppressed[i])
		}
	}
	diffTruth(t, where+"/c", e.Cause, w.Cause)
}

// TestRealLogs compares a log with what the JVM says it threw. The log is from
// a Spring Boot 3.3 app with MongoDB and Kafka clients that could not connect.
// STACK_LOGS=<dir> adds more logs of the same run.
func TestRealLogs(t *testing.T) {
	b, err := os.ReadFile("testdata/thrown.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []struct {
		Msg string
		Ex  *truth
	}
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	// .txt, because .gitignore drops *.log.
	files := []string{"testdata/spring-boot.log.txt"}
	if dir := os.Getenv("STACK_LOGS"); dir != "" {
		for _, f := range strings.Fields("boot xex rex oneline json") {
			files = append(files, filepath.Join(dir, f+".log"))
		}
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		f = strings.TrimSuffix(strings.TrimSuffix(filepath.Base(f), ".txt"), ".log")
		src := string(b)
		variants := map[string]string{"": src}
		if f == "xex" || f == "spring-boot" {
			var pre, dock, crio, rev []string
			for _, l := range strings.Split(strings.TrimSpace(src), "\n") {
				pre = append(pre, "booking-1  | "+l)
				crio = append(crio, "2026-12-24T08:05:06.123456789Z stderr F "+l)
				j, _ := json.Marshal(map[string]string{"log": l + "\n", "stream": "stdout", "time": "2026-12-24T08:05:06Z"})
				dock = append(dock, string(j))
				rev = append([]string{l}, rev...)
			}
			variants["compose"], variants["crio"], variants["docker"], variants["newest"] = strings.Join(pre, "\n"), strings.Join(crio, "\n"), strings.Join(dock, "\n"), strings.Join(rev, "\n")
			variants["crlf"] = strings.ReplaceAll(src, "\n", "\r\n")
			one, _ := json.Marshal(src)
			two, _ := json.Marshal(string(one))
			variants["escaped"], variants["twice"] = string(one), string(two)
			variants["pretty"] = "{\n \"level\": \"ERROR\",\n \"log\": " + string(one) + "\n}"
			var wrap strings.Builder
			for _, l := range strings.Split(src, "\n") {
				for len(l) >= 120 {
					wrap.WriteString(l[:120] + "\n")
					l = l[120:]
				}
				wrap.WriteString(l + "\n")
			}
			variants["wrapped"] = wrap.String()
		}
		for v, src := range variants {
			r := read(src)
			where := f + v
			t.Logf("%s: %d traces, %d lines, reversed %v", where, len(r.Traces), r.Lines, r.Reversed)
			for _, tr := range r.Traces {
				if tr.CutEnd || tr.CutStart && !strings.Contains(tr.Context, "array") || tr.Unread > 0 {
					t.Errorf("%s: %s cutEnd %v cutStart %v unread %d", where, tr.Top.Class, tr.CutEnd, tr.CutStart, tr.Unread)
				}
			}
			for _, w := range all {
				var best *Trace
				for _, tr := range r.Traces {
					if tr.Top.Class == w.Ex.Class && strings.HasPrefix(strings.Join(strings.Fields(tr.Top.Message), " ")+" ", firstWords(w.Ex.Message)) && !strings.Contains(tr.Context, "exec-1") {
						best = tr
						break
					}
				}
				if best == nil {
					t.Errorf("%s: %s not found", where, w.Msg)
					continue
				}
				if f == "oneline" && w.Msg == "suppressed" {
					continue // without line breaks nothing says whose cause it is
				}
				diffTruth(t, where+" "+w.Msg, best.Top, w.Ex)
			}
		}
	}
}

func firstWords(s string) string {
	f := strings.Fields(s)
	return strings.Join(f[:min(3, len(f))], " ")
}
