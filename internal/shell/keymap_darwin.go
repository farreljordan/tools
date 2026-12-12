//go:build darwin

package shell

func shortcutLabel() string { return "Cmd+K" }
func themeShortcut() string { return "Cmd+Shift+L" }
func isDarwin() bool        { return true }
