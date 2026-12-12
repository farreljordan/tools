package ui

import "runtime"

// Mod is the label of the platform shortcut modifier. The bundled Go fonts
// have no ⌘/⇧ glyphs, so macOS uses the word "Cmd" instead of drawing boxes.
func Mod() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}

// Key formats a shortcut with the platform modifier, e.g. Key("S") is
// "Cmd+S" on macOS and "Ctrl+S" elsewhere. Key("Shift+F") adds Shift.
func Key(k string) string { return Mod() + "+" + k }
