package shell

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
	"github.com/farreljordan/tools/internal/update"
	"github.com/farreljordan/tools/internal/version"
)

// The shell checks GitHub for a newer release shortly after start and then
// once a day (unless turned off in Settings → Updates), announces it with a
// toast, and installs it from the Updates section: download, verify, swap
// the app in place, start the new one, quit this one.

type updState int

const (
	updIdle updState = iota
	updChecking
	updCurrent
	updAvailable
	updDownloading
	updInstalling
	updFailed
)

const (
	updFirstCheck = 5 * time.Second
	updInterval   = 24 * time.Hour
	updToastTTL   = 8 * time.Second
)

// updView is what the Settings page draws; updater guards it with mu.
type updView struct {
	state     updState
	rel       update.Release
	err       string
	done      int64
	total     int64
	checkedAt time.Time
	autoOff   bool
}

type updater struct {
	mu sync.Mutex
	updView
	notified string // tag already announced with a toast
	// canInstall is why this copy cannot replace itself (nil if it can).
	canInstall     error
	canInstallOnce sync.Once
}

func (u *updater) snapshot() updView {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.updView
}

func (u updView) busy() bool {
	return u.state == updChecking || u.state == updDownloading || u.state == updInstalling
}

func (a *App) installable() error {
	a.upd.canInstallOnce.Do(func() { a.upd.canInstall = update.CanInstall() })
	return a.upd.canInstall
}

// startUpdates removes leftovers of a previous update and, for release
// builds, starts the background check loop.
func (a *App) startUpdates() {
	update.Cleanup()
	if !version.IsRelease() || os.Getenv("TOOLS_NO_UPDATE_CHECK") != "" {
		return
	}
	go func() {
		time.Sleep(updFirstCheck)
		for {
			a.upd.mu.Lock()
			off := a.upd.autoOff
			a.upd.mu.Unlock()
			if !off {
				a.checkForUpdate(false)
			}
			time.Sleep(updInterval)
		}
	}()
}

// checkForUpdate asks GitHub for the latest release. Background checks stay
// quiet on errors (offline is normal); manual ones report them.
func (a *App) checkForUpdate(manual bool) {
	a.upd.mu.Lock()
	if a.upd.busy() {
		a.upd.mu.Unlock()
		return
	}
	prev := a.upd.state
	a.upd.state = updChecking
	a.upd.err = ""
	a.upd.mu.Unlock()
	a.Invalidate()

	rel, newer, err := update.Check(context.Background(), version.Current())

	a.upd.mu.Lock()
	a.upd.checkedAt = time.Now()
	toast := ""
	switch {
	case err != nil:
		slog.Warn("update: check failed", "err", err, "manual", manual)
		if manual {
			a.upd.state = updFailed
			a.upd.err = err.Error()
		} else if prev == updAvailable {
			a.upd.state = updAvailable // keep offering what we already found
		} else {
			a.upd.state = updIdle
		}
	case newer:
		a.upd.state = updAvailable
		a.upd.rel = rel
		if a.upd.notified != rel.Tag {
			a.upd.notified = rel.Tag
			toast = fmt.Sprintf("Tools %s is available · Update from the bottom of the sidebar", rel.Tag)
		}
		slog.Info("update: available", "current", version.Current(), "latest", rel.Tag)
	default:
		a.upd.state = updCurrent
		if manual {
			toast = "Tools is up to date"
		}
	}
	a.upd.mu.Unlock()
	if toast != "" {
		a.notifyFor(toast, ui.LevelInfo, updToastTTL)
	}
	a.Invalidate()
}

// installUpdate downloads, verifies and installs the found release, then
// starts it and closes this window.
func (a *App) installUpdate() {
	a.upd.mu.Lock()
	retry := a.upd.state == updFailed && a.upd.rel.Tag != ""
	if a.upd.busy() || (a.upd.state != updAvailable && !retry) {
		a.upd.mu.Unlock()
		return
	}
	rel := a.upd.rel
	a.upd.state = updDownloading
	a.upd.done, a.upd.total = 0, 0
	a.upd.mu.Unlock()
	a.Invalidate()

	fail := func(err error) {
		slog.Error("update: install failed", "tag", rel.Tag, "err", err)
		a.upd.mu.Lock()
		a.upd.state = updFailed
		a.upd.err = err.Error()
		a.upd.mu.Unlock()
		a.Notify("Update failed: "+err.Error(), ui.LevelError)
	}
	go func() {
		var last time.Time
		path, err := update.Download(context.Background(), rel, func(done, total int64) {
			a.upd.mu.Lock()
			a.upd.done, a.upd.total = done, total
			a.upd.mu.Unlock()
			if time.Since(last) > 100*time.Millisecond {
				last = time.Now()
				a.Invalidate()
			}
		})
		if err != nil {
			fail(err)
			return
		}
		defer os.RemoveAll(filepath.Dir(path))
		a.upd.mu.Lock()
		a.upd.state = updInstalling
		a.upd.mu.Unlock()
		a.Invalidate()
		relaunch, err := update.Install(path)
		if err != nil {
			fail(err)
			return
		}
		update.Installed(rel.Tag)
		slog.Info("update: installed, restarting", "tag", rel.Tag)
		if err := relaunch(); err != nil {
			// The new version is in place; it just did not start itself.
			a.Notify("Updated to "+rel.Tag+". Restart Tools to use it.", ui.LevelSuccess)
			return
		}
		if a.win != nil {
			a.win.Perform(system.ActionClose)
		}
	}()
}

func (a *App) setUpdateAutoCheck(on bool) {
	a.upd.mu.Lock()
	a.upd.autoOff = !on
	a.upd.mu.Unlock()
	a.savePrefs()
	if on {
		go a.checkForUpdate(false)
	}
	a.Invalidate()
}

func (a *App) updateSettings() []tool.Setting {
	s := a.upd.snapshot()
	return []tool.Setting{{
		Label: "Check for updates automatically",
		Hint:  "At start and once a day, from GitHub releases",
		Kind:  tool.SettingToggle,
		On:    !s.autoOff,
		Set:   func(v int) { a.setUpdateAutoCheck(v == 1) },
	}}
}

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS " + runtime.GOARCH
	case "windows":
		return "Windows " + runtime.GOARCH
	}
	return runtime.GOOS + " " + runtime.GOARCH
}

// updateStatus is the one-line description under the version.
func (a *App) updateStatus(s updView) string {
	cur := version.Current()
	if !version.IsRelease() {
		return "Development build. Release builds (made from a vX.Y.Z tag) check for updates."
	}
	switch s.state {
	case updChecking:
		return "Checking for updates…"
	case updCurrent:
		return "Up to date · checked " + s.checkedAt.Format("15:04")
	case updAvailable:
		msg := fmt.Sprintf("%s is available (you have %s)", s.rel.Tag, cur)
		if err := a.installable(); err != nil {
			msg += ". " + installHint(err)
		}
		return msg
	case updDownloading:
		if s.total > 0 {
			return fmt.Sprintf("Downloading %s… %d%%", s.rel.Tag, s.done*100/s.total)
		}
		return fmt.Sprintf("Downloading %s… %.1f MB", s.rel.Tag, float64(s.done)/(1<<20))
	case updInstalling:
		return "Installing " + s.rel.Tag + "… Tools will restart."
	case updFailed:
		return "Update failed: " + s.err
	}
	if s.autoOff {
		return "Automatic checks are off"
	}
	return "Not checked yet"
}

func installHint(err error) string {
	if errors.Is(err, update.ErrUnsupported) {
		if runtime.GOOS == "darwin" {
			return "Install with make install to update from here, or download it."
		}
		return "Download it from the release page."
	}
	return err.Error()
}

// railUpdate draws the update button at the bottom of the rail, above the
// footer. It only appears once a newer release has been found (or while one
// is downloading or installing), so the rail stays quiet otherwise. Where
// this copy can replace itself it installs and restarts; otherwise (a copy
// not installed with make install, say) it opens the release page.
func (a *App) railUpdate(gtx layout.Context) layout.Dimensions {
	s := a.upd.snapshot()
	offered := s.state == updAvailable || (s.state == updFailed && s.rel.Tag != "")
	working := s.state == updDownloading || s.state == updInstalling
	if !offered && !working {
		return layout.Dimensions{}
	}
	canInstall := s.rel.HasAsset() && a.installable() == nil
	for a.updateClick.Clicked(gtx) {
		switch {
		case working:
		case canInstall:
			a.installUpdate()
		default:
			url := s.rel.URL
			if url == "" {
				url = update.ReleasesPage()
			}
			if err := update.OpenURL(url); err != nil {
				a.Notify("Could not open the release page: "+err.Error(), ui.LevelError)
			}
		}
	}
	label := "Update to " + s.rel.Tag
	switch {
	case s.state == updDownloading && s.total > 0:
		label = fmt.Sprintf("Downloading… %d%%", s.done*100/s.total)
	case s.state == updDownloading:
		label = "Downloading…"
	case s.state == updInstalling:
		label = "Installing…"
	case s.state == updFailed:
		label = "Retry update to " + s.rel.Tag
	case !canInstall:
		label = "Download " + s.rel.Tag
	}
	st := ui.ButtonStyle{
		Label:    label,
		Variant:  ui.BtnPrimary,
		Compact:  true,
		Stretch:  true,
		Disabled: working,
		Icon:     ui.IconUpdate,
		IconOnly: a.railCollapsed,
	}
	return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if a.railCollapsed {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				st.Stretch = false
				return a.ui.Button(gtx, &a.updateClick, st)
			})
		}
		return a.ui.Button(gtx, &a.updateClick, st)
	})
}

// updatesSection draws Settings → Updates: version, status and actions.
func (a *App) updatesSection(gtx layout.Context) layout.Dimensions {
	s := a.upd.snapshot()
	release := version.IsRelease()
	checkBtn := a.settings.btn("updates.check")
	installBtn := a.settings.btn("updates.install")
	notesBtn := a.settings.btn("updates.notes")
	for checkBtn.Clicked(gtx) {
		if release && !s.busy() {
			go a.checkForUpdate(true)
		}
	}
	offered := s.state == updAvailable || (s.state == updFailed && s.rel.Tag != "")
	canInstall := offered && s.rel.HasAsset() && a.installable() == nil
	for installBtn.Clicked(gtx) {
		if canInstall {
			a.installUpdate()
		}
	}
	for notesBtn.Clicked(gtx) {
		url := s.rel.URL
		if url == "" {
			url = update.ReleasesPage()
		}
		if err := update.OpenURL(url); err != nil {
			a.Notify("Could not open the release page: "+err.Error(), ui.LevelError)
		}
	}
	label := fmt.Sprintf("Tools %s", version.Current())
	return a.settingRow(gtx, label, "", a.updateStatus(s)+" · "+platformName(), func(gtx layout.Context) layout.Dimensions {
		var btns []layout.FlexChild
		if offered {
			if canInstall {
				label := "Install and restart"
				if s.state == updFailed {
					label = "Try again"
				}
				btns = append(btns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.ui.Button(gtx, installBtn, ui.ButtonStyle{Label: label, Icon: ui.IconUpdate, Compact: true, Variant: ui.BtnPrimary})
				}))
			}
			notes := "Release notes"
			if !canInstall {
				notes = "Download…"
			}
			btns = append(btns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.Button(gtx, notesBtn, ui.ButtonStyle{Label: notes, Compact: true, Variant: ui.BtnSecondary})
			}))
		}
		if s.state != updAvailable {
			btns = append(btns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ui.Button(gtx, checkBtn, ui.ButtonStyle{Label: "Check now", Icon: ui.IconRefresh, Compact: true, Disabled: !release || s.busy()})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx, btns...)
	})
}
