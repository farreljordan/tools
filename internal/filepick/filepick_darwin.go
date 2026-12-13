package filepick

import (
	"os/exec"
	"strings"
)

func command(title string, f Filter) (*exec.Cmd, error) {
	script := "tell me to activate\nPOSIX path of (choose file with prompt " + quoteAS(title)
	if len(f.UTIs) > 0 {
		q := make([]string, len(f.UTIs))
		for i, u := range f.UTIs {
			q[i] = quoteAS(u)
		}
		script += " of type {" + strings.Join(q, ", ") + "}"
	}
	script += ")"
	return exec.Command("osascript", "-e", script), nil
}

func open(title string, f Filter) (string, error) {
	cmd, err := command(title, f)
	if err != nil {
		return "", err
	}
	return runCommand(cmd)
}
