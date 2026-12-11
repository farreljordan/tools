//go:build !darwin

package shell

func shortcutLabel() string { return "Ctrl+K" }
func themeShortcut() string { return "Ctrl+Shift+L" }
func isDarwin() bool        { return false }
