package netproc

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// TestMain doubles as the process under test: with NETPROC_CHILD set the
// binary listens on a port, prints it and waits to be stopped.
func TestMain(m *testing.M) {
	mode := os.Getenv("NETPROC_CHILD")
	if mode == "" {
		os.Exit(m.Run())
	}
	if mode == "stubborn" {
		signal.Ignore(syscall.SIGTERM)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	fmt.Println(l.Addr().(*net.TCPAddr).Port)
	if mode == "closes" {
		time.Sleep(300 * time.Millisecond)
		l.Close()
	}
	time.Sleep(time.Minute)
}

// child starts a listening process and returns it as List sees it.
func child(t *testing.T, mode string) Listener {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "NETPROC_CHILD="+mode)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	sc := bufio.NewScanner(out)
	if !sc.Scan() {
		t.Fatal("child printed no port")
	}
	port, err := strconv.Atoi(string(trimCR(sc.Bytes())))
	if err != nil {
		t.Fatal(err)
	}
	l, ok := on(t, port)
	if !ok || l.Proc.PID != cmd.Process.Pid {
		t.Fatalf("port %d belongs to %+v (found %v), want pid %d", port, l, ok, cmd.Process.Pid)
	}
	return l
}

func trimCR(b []byte) []byte {
	if n := len(b); n > 0 && b[n-1] == '\r' {
		return b[:n-1]
	}
	return b
}

func on(t *testing.T, port int) (Listener, bool) {
	t.Helper()
	ls, err := List()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(ls, func(l Listener) bool { return l.Port == port })
	if i < 0 {
		return Listener{}, false
	}
	return ls[i], true
}

func TestListAndStop(t *testing.T) {
	l := child(t, "normal")
	if !l.Local || l.Proc.Start == 0 || l.Proc.Exe == "" || len(l.Proc.Args) == 0 || !l.CanStop() {
		t.Fatalf("incomplete listener: %+v", l)
	}
	if err := Stop(l, false, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if l, ok := on(t, l.Port); ok {
		t.Fatalf("still listening: %+v", l)
	}
	if err := Stop(l, false, time.Second); !errors.Is(err, ErrChanged) {
		t.Fatalf("stopping it again = %v, want ErrChanged", err)
	}
}

// A reused process id looks like the same id with another start time.
func TestStopRefusesAnotherProcess(t *testing.T) {
	l := child(t, "normal")
	old := l
	old.Proc.Start--
	if err := Stop(old, true, time.Second); !errors.Is(err, ErrChanged) {
		t.Errorf("Stop = %v, want ErrChanged", err)
	}
	if err := end(old.Proc, true); !errors.Is(err, ErrChanged) {
		t.Errorf("end = %v, want ErrChanged", err)
	}
	if !alive(l.Proc) {
		t.Fatal("the wrong process was stopped")
	}
}

func TestStopRefusesWhenPortWasGivenUp(t *testing.T) {
	l := child(t, "closes")
	time.Sleep(600 * time.Millisecond)
	if err := Stop(l, false, time.Second); !errors.Is(err, ErrChanged) || !alive(l.Proc) {
		t.Fatalf("Stop = %v, alive %v", err, alive(l.Proc))
	}
}

func TestForceStop(t *testing.T) {
	if !Graceful {
		t.Skip("every stop is immediate here")
	}
	l := child(t, "stubborn")
	if err := Stop(l, false, 300*time.Millisecond); !errors.Is(err, ErrRunning) {
		t.Fatalf("Stop = %v, want ErrRunning", err)
	}
	if err := Stop(l, true, 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestNeverStopsItselfOrTheSystem(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	self, ok := on(t, ln.Addr().(*net.TCPAddr).Port)
	if !ok || self.Proc.PID != os.Getpid() {
		t.Fatalf("own port not found: %+v", self)
	}
	for _, l := range []Listener{self, {Port: 80}, {Port: 80, Proc: Proc{PID: 1, Start: 1}}, {Port: 80, Proc: Proc{PID: 4321}}} {
		if l.CanStop() || !errors.Is(Stop(l, true, 0), ErrDenied) {
			t.Errorf("%+v may be stopped", l)
		}
	}
}

func TestTidy(t *testing.T) {
	master, worker := Proc{PID: 10, PPID: 1}, Proc{PID: 11, PPID: 10}
	got := tidy([]Listener{
		{Port: 443, Proc: worker}, {Port: 80, Proc: worker}, {Port: 80, Proc: master, Local: true},
		{Port: 80, Proc: master}, {Port: 22}, {Port: 22},
	})
	want := []Listener{{Port: 22}, {Port: 80, Proc: master}, {Port: 443, Proc: worker}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i].Port != want[i].Port || got[i].Proc.PID != want[i].Proc.PID || got[i].Local {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTitle(t *testing.T) {
	for _, c := range []struct {
		exe       string
		args      []string
		name, via string
	}{
		{"java", []string{"java", "-Xmx1g", "-jar", "/srv/order-service.jar", "--server.port=8080"}, "order-service.jar", "java"},
		{"java.exe", []string{"java", "-Dx=1", "-classpath", `C:\Program Files\idea_rt.jar;x`, "com.acme.OrderApplication"}, "OrderApplication", "java"},
		{"java", []string{"java", "-cp", "libs/*", "kafka.Kafka", "server.properties"}, "Kafka", "java"},
		{"java", []string{"java", "-p", "mods", "-m", "app/com.acme.Main"}, "Main", "java"},
		{"java", []string{"java", "@args"}, "java", ""},
		{"java", []string{"java", "-jar"}, "java", ""},
		{"node", []string{"node", "--inspect", "/x/node_modules/.bin/vite", "dev"}, "vite", "node"},
		{"node", []string{"node", "-e", "secret()"}, "node", ""},
		{"python3.12", []string{"python3", "-m", "http.server"}, "http.server", "python3.12"},
		{"mongod", []string{"mongod", "--port", "27017"}, "mongod", ""},
		{"Google Chrome", nil, "Google Chrome", ""},
		{"", nil, "", ""},
	} {
		if name, via := (Proc{Exe: c.exe, Args: c.args}).Title(); name != c.name || via != c.via {
			t.Errorf("%s %q = %q via %q, want %q via %q", c.exe, c.args, name, via, c.name, c.via)
		}
	}
}

func TestParseLsof(t *testing.T) {
	got := parseLsof([]byte("p501\ncGoogle\\x20Chrome\nf12\nn*:8080\nf13\nn[::1]:9090\np777\ncjava\nf5\nn127.0.0.1:5005\n"))
	want := []Listener{
		{Port: 8080, Proc: Proc{PID: 501, Exe: "Google Chrome"}},
		{Port: 9090, Local: true, Proc: Proc{PID: 501, Exe: "Google Chrome"}},
		{Port: 5005, Local: true, Proc: Proc{PID: 777, Exe: "java"}},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseNetstat(t *testing.T) {
	got := parseNetstat([]byte(`Active Internet connections (including servers)
Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)
tcp4       0      0  127.0.0.1.5005         *.*                    LISTEN
tcp46      0      0  *.8080                 *.*                    LISTEN
tcp6       0      0  ::1.631                *.*                    LISTEN
tcp4       0      0  192.168.1.4.52311      17.57.146.20.443       ESTABLISHED
tcp6       0      0  fe80::1%lo0.8021       *.*                    LISTEN
`))
	if len(got) != 4 || !got[0].Local || got[1].Local || got[1].Port != 8080 || !got[2].Local || got[2].Port != 631 || got[3].Port != 8021 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseProcArgs(t *testing.T) {
	exe, args := parseProcArgs([]byte("\x03\x00\x00\x00/usr/bin/java\x00\x00\x00\x00java\x00-jar\x00/My App/a.jar\x00SECRET=1\x00"))
	if exe != "/usr/bin/java" || !slices.Equal(args, []string{"java", "-jar", "/My App/a.jar"}) {
		t.Fatalf("got %q %q", exe, args)
	}
	for _, bad := range []string{"", "\x01", "\xff\xff\xff\xff", "\xff\xff\xff\xff/x\x00a"} {
		parseProcArgs([]byte(bad)) // must not panic or loop
	}
}
