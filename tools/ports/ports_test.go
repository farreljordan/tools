package ports

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/farreljordan/tools/internal/ui"
	"github.com/farreljordan/tools/tools/ports/netproc"
)

func TestAsk(t *testing.T) {
	for in, want := range map[string]struct {
		port int
		name string
	}{
		"":                           {0, ""},
		" 8080 ":                     {8080, ""},
		"0":                          {-1, ""},
		"65536":                      {-1, ""},
		"99999999999999999999":       {-1, ""},
		"localhost:9092":             {9092, ""},
		"http://127.0.0.1:80/health": {80, ""},
		"port 443":                   {443, ""},
		"kafka":                      {0, "kafka"},
		"order-service-2":            {0, "order-service-2"},
		"Caused by: java.net.BindException: Address already in use: 8080":       {8080, ""},
		"15:04:05.123 Web server failed to start. Port 8081 was already in use": {8081, ""},
		"15:04:05 kafka": {0, "15:04:05 kafka"},
	} {
		if port, name := ask(in); port != want.port || name != want.name {
			t.Errorf("ask(%q) = %d %q, want %d %q", in, port, name, want.port, want.name)
		}
	}
}

func app(port, pid int, name string) netproc.Listener {
	return netproc.Listener{Port: port, Proc: netproc.Proc{PID: pid, Start: 1, Exe: name}}
}

func TestRows(t *testing.T) {
	ls := []netproc.Listener{app(80, 10, "nginx"), app(8080, 11, "java"), app(8081, 12, "node"), app(9092, 11, "java")}
	hits, similar := rows(ls, 80, "")
	if len(hits) != 1 || len(similar) != 2 {
		t.Errorf("80: %d hits, %d similar", len(hits), len(similar))
	}
	if hits, similar = rows(ls, 0, "JAVA"); len(hits) != 2 || similar != nil {
		t.Errorf("java: %d hits, %d similar", len(hits), len(similar))
	}
	if hits, _ = rows(ls, -1, ""); len(hits) != 0 {
		t.Errorf("invalid port lists %d apps", len(hits))
	}
	if hits, _ = rows(ls, 0, ""); len(hits) != 4 {
		t.Errorf("nothing asked lists %d apps, want all", len(hits))
	}
}

func TestOutcome(t *testing.T) {
	l := app(8080, 11, "java")
	for _, c := range []struct {
		err   error
		after []netproc.Listener
		want  string
		level ui.Level
	}{
		{nil, nil, "Stopped java · port 8080 is free", ui.LevelSuccess},
		{nil, []netproc.Listener{app(8080, 99, "java")}, "java stopped, but something started it again", ui.LevelWarning},
		{nil, []netproc.Listener{app(8080, 99, "node")}, "Stopped java · node now has port 8080", ui.LevelWarning},
		{netproc.ErrChanged, nil, "Nothing stopped · java no longer uses port 8080", ui.LevelInfo},
		{netproc.ErrDenied, nil, "Not allowed to stop java · it needs admin rights", ui.LevelError},
		{netproc.ErrRunning, nil, "java is still running", ui.LevelWarning},
		{errors.New("boom"), nil, "Could not stop java · boom", ui.LevelError},
	} {
		if msg, level := outcome(l, c.err, c.after, nil); msg != c.want || level != c.level {
			t.Errorf("%v: %q (%d), want %q", c.err, msg, level, c.want)
		}
	}
}

// The question is about one process. When that process goes, so does the
// question, even if another app has the port by then.
func TestQuestionFollowsTheProcess(t *testing.T) {
	x := newTool()
	x.found([]netproc.Listener{app(8080, 11, "java")}, nil)
	x.question(x.ports[0], false)
	x.found([]netproc.Listener{app(8080, 11, "java"), app(9092, 11, "java")}, nil)
	if x.confirm == nil {
		t.Fatal("a refresh closed the question")
	}
	x.found([]netproc.Listener{app(8080, 12, "node")}, nil)
	if x.confirm != nil {
		t.Fatal("the question now points at another process")
	}
	x.question(x.ports[0], false)
	reused := app(8080, 12, "java")
	reused.Proc.Start = 2
	x.found([]netproc.Listener{reused}, nil)
	if x.confirm != nil {
		t.Fatal("the question survived a reused process id")
	}
}

func TestStopGetsWhatWasAsked(t *testing.T) {
	x := newTool()
	got := make(chan netproc.Listener, 1)
	x.stop = func(l netproc.Listener, force bool, _ time.Duration) error { got <- l; return netproc.ErrRunning }
	x.look = func() ([]netproc.Listener, error) { return []netproc.Listener{app(8080, 11, "java")}, nil }
	x.found([]netproc.Listener{app(8080, 11, "java"), app(8081, 12, "node")}, nil)
	x.question(x.ports[0], false)
	x.end()
	x.question(app(8081, 12, "node"), false) // ignored while one is stopping
	x.end()
	if l := <-got; l.Port != 8080 || l.Proc.PID != 11 {
		t.Fatalf("stopped %+v", l)
	}
	for i := 0; x.stopping != nil && i < 200; i++ {
		time.Sleep(5 * time.Millisecond)
		x.settle()
	}
	if x.stopping != nil || x.confirm == nil || !x.force {
		t.Fatalf("no force question after it kept running: %+v", x.confirm)
	}
}

func TestWords(t *testing.T) {
	x := newTool()
	docker := app(27017, 20, "com.docker.backend")
	x.found([]netproc.Listener{docker, app(6379, 20, "com.docker.backend"), app(8080, 11, "java")}, nil)
	head, body := x.words(docker)
	if head != "Stop com.docker.backend (PID 20)?" || !strings.Contains(body, "containers") || !strings.Contains(body, "also uses port 6379.") {
		t.Errorf("%q %q", head, body)
	}
}
