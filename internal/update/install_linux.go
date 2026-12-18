package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func exePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func canInstall() error {
	exe, err := exePath()
	if err != nil {
		return err
	}
	probe, err := os.CreateTemp(filepath.Dir(exe), ".tools-update-*")
	if err != nil {
		return fmt.Errorf("%w: no permission to replace %s", ErrUnsupported, exe)
	}
	probe.Close()
	os.Remove(probe.Name())
	return nil
}

// install unpacks the new binary next to the running one and renames it over
// it. Linux keeps the running program's file open after the rename, so the
// current process is unaffected and the next start runs the new version.
func install(asset string) (func() error, error) {
	exe, err := exePath()
	if err != nil {
		return nil, err
	}
	next := filepath.Join(filepath.Dir(exe), ".tools-update-new")
	_ = os.Remove(next)
	if err := extractBinary(asset, linuxBinary, next); err != nil {
		os.Remove(next)
		return nil, err
	}
	if err := os.Rename(next, exe); err != nil {
		os.Remove(next)
		return nil, fmt.Errorf("could not put the new app in place: %w", err)
	}
	return func() error {
		cmd := exec.Command(exe)
		cmd.Dir = filepath.Dir(exe)
		return cmd.Start()
	}, nil
}

func cleanup() {
	exe, err := exePath()
	if err != nil {
		return
	}
	os.Remove(filepath.Join(filepath.Dir(exe), ".tools-update-new"))
}

func recordVersion(string) {}
