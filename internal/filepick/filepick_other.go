//go:build !darwin && !windows

package filepick

import (
	"os/exec"
	"strings"
)

func command(title string, f Filter) (*exec.Cmd, error) {
	if p, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--file-selection", "--title=" + title}
		if len(f.Exts) > 0 {
			pats := make([]string, len(f.Exts))
			for i, e := range f.Exts {
				pats[i] = "*." + e
			}
			args = append(args, "--file-filter="+f.Name+" | "+strings.Join(pats, " "))
		}
		return exec.Command(p, args...), nil
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		filter := ""
		if len(f.Exts) > 0 {
			pats := make([]string, len(f.Exts))
			for i, e := range f.Exts {
				pats[i] = "*." + e
			}
			filter = f.Name + " (" + strings.Join(pats, " ") + ")"
		}
		return exec.Command(p, "--title", title, "--getopenfilename", ".", filter), nil
	}
	return nil, ErrUnavailable
}

func open(title string, f Filter) (string, error) {
	cmd, err := command(title, f)
	if err != nil {
		return "", err
	}
	return runCommand(cmd)
}
