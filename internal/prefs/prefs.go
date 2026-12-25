// Package prefs stores the tiny amount of app metadata that must survive
// restarts. It is deliberately versioned and written atomically so future
// schema changes can migrate old files instead of corrupting them.
package prefs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const CurrentVersion = 1

type Settings struct {
	Version        int      `json:"version"`
	Theme          string   `json:"theme,omitempty"`
	LastSaveFolder string   `json:"last_save_folder,omitempty"`
	RailWidth      int      `json:"rail_width,omitempty"`
	RailCollapsed  bool     `json:"rail_collapsed,omitempty"`
	ToolOrder      []string `json:"tool_order,omitempty"`
	ToolHidden     []string `json:"tool_hidden,omitempty"`
	DetailWidth    int      `json:"detail_width,omitempty"`
	FontScale      int      `json:"font_scale,omitempty"`
	IndentWidth    int      `json:"indent_width,omitempty"`
	JSONView       string   `json:"json_view,omitempty"`
	JSONEditable   bool     `json:"json_editable,omitempty"`
	// JSONHideLineNumbers is stored inverted so line numbers default to on.
	JSONHideLineNumbers bool `json:"json_hide_line_numbers,omitempty"`
	// Base64 defaults. Stored so the zero value is the default (URL-safe,
	// no wrapping, no line numbers, panel shown).
	Base64Standard    bool `json:"base64_standard,omitempty"`
	Base64Wrap        bool `json:"base64_wrap,omitempty"`
	Base64LineNumbers bool `json:"base64_line_numbers,omitempty"`
	Base64PanelWidth  int  `json:"base64_panel_width,omitempty"`
	// TimestampUTC reads dates that name no zone as UTC instead of Jakarta.
	TimestampUTC bool `json:"timestamp_utc,omitempty"`
	// StackTracePackages are the user's own packages, separated by commas.
	// Empty means the Stack trace tool finds them itself.
	StackTracePackages string `json:"stack_trace_packages,omitempty"`
	// UpdateCheckOff is stored inverted so automatic update checks default on.
	UpdateCheckOff bool `json:"update_check_off,omitempty"`
	// AnimationsOff is stored inverted so animations default to on.
	AnimationsOff bool `json:"animations_off,omitempty"`
}

// Dir returns the app's config folder. TOOLS_CONFIG_DIR overrides it, which
// keeps tests and screenshot runs away from the user's real settings and
// library on every OS (os.UserConfigDir ignores XDG_CONFIG_HOME on macOS and
// Windows).
func Dir() (string, error) {
	if d := os.Getenv("TOOLS_CONFIG_DIR"); d != "" {
		return d, os.MkdirAll(d, 0o755)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "tools")
	return dir, os.MkdirAll(dir, 0o755)
}

func path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// Load returns defaults when no file exists. A corrupt or newer file is
// reported, never overwritten silently.
func Load() (Settings, error) {
	var s Settings
	p, err := path()
	if err != nil {
		return s, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{Version: CurrentVersion}, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return Settings{Version: CurrentVersion}, err
	}
	if s.Version == 0 {
		s.Version = CurrentVersion
	}
	if s.Version > CurrentVersion {
		return s, errors.New("settings were written by a newer version")
	}
	if s.Version < CurrentVersion {
		s = migrate(s)
	}
	return s, nil
}

// migrate is the single place future schema changes are applied, in order.
func migrate(s Settings) Settings {
	if s.Version < 1 {
		s.Version = 1
	}
	return s
}

// Save replaces the settings file atomically: a crash leaves either the old
// file or the new one, never a partial write.
func Save(s Settings) error {
	p, err := path()
	if err != nil {
		return err
	}
	s.Version = CurrentVersion
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
