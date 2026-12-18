package update

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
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

// install swaps the exe. Windows will not overwrite a running exe but does
// allow renaming it, so the current one becomes Tools.exe.old (deleted on
// the next start by cleanup) and the new one takes its name.
func install(asset string) (func() error, error) {
	exe, err := exePath()
	if err != nil {
		return nil, err
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return nil, fmt.Errorf("could not move the current app aside: %w", err)
	}
	if err := copyFile(asset, exe); err != nil {
		os.Remove(exe)
		if rerr := os.Rename(old, exe); rerr != nil {
			return nil, fmt.Errorf("update failed (%v) and the old app could not be restored from %s: %v", err, old, rerr)
		}
		return nil, fmt.Errorf("could not put the new app in place: %w", err)
	}
	return func() error {
		cmd := exec.Command(exe)
		cmd.Dir = filepath.Dir(exe)
		return cmd.Start()
	}, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func cleanup() {
	exe, err := exePath()
	if err != nil {
		return
	}
	old := exe + ".old"
	if _, err := os.Stat(old); err != nil {
		return
	}
	// The previous process may still be exiting right after a relaunch.
	go func() {
		for i := 0; i < 10; i++ {
			if os.Remove(old) == nil || !fileExists(old) {
				return
			}
			time.Sleep(time.Second)
		}
	}()
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// uninstallKey is where the Windows installer (packaging/windows/Tools.iss,
// AppId 6B32EBC9-…) registers Tools in "Installed apps" for this user.
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{6B32EBC9-4EB9-45FA-9480-3A83BA3D947A}_is1`

// recordVersion keeps the version shown in Settings → Apps → Installed apps
// in step after an in-app update. Copies not installed with the setup have
// no such entry, and nothing is created for them.
func recordVersion(tag string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("DisplayVersion", strings.TrimPrefix(tag, "v"))
}
