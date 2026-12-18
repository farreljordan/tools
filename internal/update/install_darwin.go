package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// bundlePath returns the .app the running binary lives in
// (.../Tools.app/Contents/MacOS/Tools).
func bundlePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	macos := filepath.Dir(exe)
	bundle := filepath.Dir(filepath.Dir(macos))
	if filepath.Base(macos) != "MacOS" || !strings.HasSuffix(bundle, ".app") {
		return "", fmt.Errorf("%w: run the installed Tools.app (make install) to update in place", ErrUnsupported)
	}
	return bundle, nil
}

func canInstall() error {
	bundle, err := bundlePath()
	if err != nil {
		return err
	}
	// The swap renames the bundle inside its folder, which needs write access.
	probe, err := os.MkdirTemp(filepath.Dir(bundle), ".tools-update-")
	if err != nil {
		return fmt.Errorf("%w: no permission to replace %s", ErrUnsupported, bundle)
	}
	os.Remove(probe)
	return nil
}

func install(asset string) (func() error, error) {
	bundle, err := bundlePath()
	if err != nil {
		return nil, err
	}
	// Stage next to the bundle so the final renames stay on one volume.
	stage, err := os.MkdirTemp(filepath.Dir(bundle), ".tools-update-")
	if err != nil {
		return nil, fmt.Errorf("no permission to replace %s: %w", bundle, err)
	}
	defer os.RemoveAll(stage)

	// ditto keeps the bundle's symlinks, permissions and code signature.
	if out, err := exec.Command("ditto", "-x", "-k", asset, stage).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("could not unpack the update: %v: %s", err, strings.TrimSpace(string(out)))
	}
	matches, _ := filepath.Glob(filepath.Join(stage, "*.app"))
	if len(matches) != 1 {
		return nil, errors.New("update archive does not contain one .app")
	}
	next := matches[0]
	if fi, err := os.Stat(filepath.Join(next, "Contents", "Info.plist")); err != nil || fi.IsDir() {
		return nil, errors.New("update archive is not a valid app")
	}
	// Downloads made by the app itself are not quarantined, but clear the flag
	// in case the zip carried one so Gatekeeper does not block the relaunch.
	_ = exec.Command("xattr", "-dr", "com.apple.quarantine", next).Run()

	prev := filepath.Join(stage, "previous.app")
	if err := os.Rename(bundle, prev); err != nil {
		return nil, fmt.Errorf("could not move the current app aside: %w", err)
	}
	if err := os.Rename(next, bundle); err != nil {
		if rerr := os.Rename(prev, bundle); rerr != nil {
			return nil, fmt.Errorf("update failed (%v) and the old app could not be restored from %s: %v", err, prev, rerr)
		}
		return nil, fmt.Errorf("could not put the new app in place: %w", err)
	}
	// The running process keeps its already-open binary; the old bundle is
	// removed with the staging folder.
	return func() error { return exec.Command("open", "-n", bundle).Start() }, nil
}

func cleanup() {
	bundle, err := bundlePath()
	if err != nil {
		return
	}
	// A crash mid-install can leave a staging folder next to the bundle.
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(bundle), ".tools-update-*"))
	for _, d := range old {
		os.RemoveAll(d)
	}
}

func recordVersion(string) {}
