//go:build darwin

package shell

func shortcutLabel() string { return "⌘K" }
func themeShortcut() string { return "⌘⇧L" }
func isDarwin() bool        { return true }
