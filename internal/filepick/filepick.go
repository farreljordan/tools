// Package filepick opens the operating system's own "choose a file" dialog.
// It uses AppleScript on macOS, the native Common Item Dialog (IFileDialog) on
// Windows, and zenity or kdialog elsewhere. The macOS and Linux helpers run in
// another process, so Open blocks there; call it from a goroutine.
package filepick

import (
	"errors"
	"os/exec"
	"strings"
)

// ErrCancelled is returned when the user closes the dialog without a file.
var ErrCancelled = errors.New("cancelled")

// ErrUnavailable is returned when no dialog program is installed.
var ErrUnavailable = errors.New("no file dialog available on this system")

// Filter limits the dialog to some file types.
type Filter struct {
	Name string   // e.g. "Images"
	Exts []string // without dot, e.g. "png"
	UTIs []string // macOS type identifiers, e.g. "public.png"
}

// Override, when set, replaces the dialog (tests use it so no window opens).
var Override func(title string, f Filter) (string, error)

// Images is the filter for PNG, JPEG and GIF files.
var Images = Filter{
	Name: "Images",
	Exts: []string{"png", "jpg", "jpeg", "gif"},
	UTIs: []string{"public.png", "public.jpeg", "com.compuserve.gif"},
}

// JSON is the filter for JSON files.
var JSON = Filter{Name: "JSON", Exts: []string{"json"}, UTIs: []string{"public.json"}}

// Open shows the dialog and returns the chosen absolute path.
func Open(title string, f Filter) (string, error) {
	if Override != nil {
		return Override(title, f)
	}
	return open(title, f)
}

// runCommand runs a platform helper and returns the trimmed path it printed.
func runCommand(cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	path := strings.TrimSpace(string(out))
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			// Every helper exits non-zero when the dialog is cancelled.
			return "", ErrCancelled
		}
		return "", err
	}
	if path == "" {
		return "", ErrCancelled
	}
	return path, nil
}

func quoteAS(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// Async runs Open on another goroutine. The returned channel receives exactly
// one result; invalidate is called once it is ready so the UI picks it up.
func Async(title string, f Filter, invalidate func()) <-chan Result {
	ch := make(chan Result, 1)
	go func() {
		p, err := Open(title, f)
		ch <- Result{Path: p, Err: err}
		if invalidate != nil {
			invalidate()
		}
	}()
	return ch
}

// Result is what Async delivers.
type Result struct {
	Path string
	Err  error
}
