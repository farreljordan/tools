package shell

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/farreljordan/tools/internal/theme"
)

// TestPortsChild is the app that TestPortsFlow stops.
func TestPortsChild(t *testing.T) {
	if os.Getenv("TOOLS_PORTS_CHILD") == "" {
		t.Skip("only runs as a child process")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(l.Addr().(*net.TCPAddr).Port)
	time.Sleep(time.Minute)
}

// until settles frames while the tool works in the background.
func (d *driver) until(what string, ok func() bool) {
	d.t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			d.t.Fatalf("[%s] waited for %s; have: %s; toast %q", d.tag, what, d.labels(), d.toast())
		}
		d.settle()
	}
}

func TestPortsFlow(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
	cmd := exec.Command(os.Args[0], "-test.run", "^TestPortsChild$")
	cmd.Env = append(os.Environ(), "TOOLS_PORTS_CHILD=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	t.Cleanup(func() { cmd.Process.Kill(); <-exited })
	line, _ := bufio.NewReader(out).ReadString('\n')
	go func() { cmd.Wait(); close(exited) }()
	port := strings.TrimSpace(line)
	if _, err := strconv.Atoi(port); err != nil {
		t.Fatalf("child printed %q", line)
	}
	running := func() bool {
		select {
		case <-exited:
			return false
		default:
			return true
		}
	}

	d := newDriver(t, 900, 600, theme.Dark, 1.25, t.TempDir(), "ports")
	d.click("Ports")
	d.typeText(port)
	d.until("the app on the port", func() bool { return d.hasLabel("Port " + port + " is in use") })
	question := fmt.Sprintf("(PID %d)?", cmd.Process.Pid)
	asking := func() bool { return strings.Contains(d.labels(), question) }

	// Every way in only asks, and Escape and Cancel call it off.
	d.click("Stop")
	if !asking() {
		t.Fatalf("Stop did not ask first: %s", d.labels())
	}
	d.click("Cancel")
	if asking() {
		t.Fatal("Cancel left the question open")
	}
	d.key(key.NameReturn, 0)
	d.key(key.NameReturn, 0) // a second Enter must not confirm
	if !asking() || !running() {
		t.Fatalf("Enter: asking %v, running %v", asking(), running())
	}
	d.key(key.NameEscape, 0)
	if asking() {
		t.Fatal("Escape left the question open")
	}
	d.key("K", key.ModShortcut)
	d.typeText("stop")
	d.key(key.NameReturn, 0)
	d.settle()
	if !asking() || !running() {
		t.Fatalf("palette: asking %v, running %v: %s", asking(), running(), d.labels())
	}

	d.key(key.NameReturn, key.ModShortcut)
	d.until("the app to stop", func() bool { return !running() && d.toast() != "" })
	d.expectToast("port " + port + " is free")
	d.until("the port to be free", func() bool { return d.hasLabel("Port " + port + " is free") })

	d.selectAllAndType("70000")
	if !d.hasLabel("Ports go from 1 to 65535") {
		t.Fatalf("no word about an impossible port: %s", d.labels())
	}
}

// TestPortsShots renders the tool with whatever listens on this machine; have
// something on 8080 first:
//
//	TOOLS_GALLERY=<dir> go test ./internal/shell -run TestPortsShots
func TestPortsShots(t *testing.T) {
	dir := os.Getenv("TOOLS_GALLERY")
	if dir == "" {
		t.Skip("set TOOLS_GALLERY=<dir> to render the ports tool")
	}
	runtime.LockOSThread()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []theme.Mode{theme.Dark, theme.Light} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Setenv("TOOLS_CONFIG_DIR", t.TempDir())
			d := newDriver(t, 2560, 1640, mode, 1, dir, mode.String())
			d.pxPerDp = 2
			d.settle()
			d.click("Ports")
			d.until("the list", func() bool { return !d.hasLabel("Looking…") })
			d.page("28-ports")
			d.typeText("8080")
			d.page("29-ports-in-use")
			d.key(key.NameReturn, 0)
			d.page("30-ports-stop")
			d.key(key.NameEscape, 0)
			d.selectAllAndType("java")
			d.page("31-ports-by-name")
			d.selectAllAndType("8090")
			d.page("32-ports-free")
		})
	}
}
