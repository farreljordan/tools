package json

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/farreljordan/tools/internal/prefs"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// Line numbers: Raw numbers the lines of the text (wrapped continuation
// lines get none, as in code editors); Tree numbers its rows. One setting,
// persisted, toggles both.

// setLineNumbers shows or hides the gutters and remembers the choice.
func (t *Tool) setLineNumbers(on bool) {
	t.lineNums = on
	if p, err := prefs.Load(); err == nil {
		p.JSONHideLineNumbers = !on
		_ = prefs.Save(p)
	}
	t.invalidate()
}

func (t *Tool) lineNumbersLabel() string {
	if t.lineNums {
		return "Hide line numbers"
	}
	return "Show line numbers"
}

// drawTreeLineNumber draws row i's number in the tree gutter.
func (t *Tool) drawTreeLineNumber(gtx layout.Context, env tool.Env, i, h int, selected bool) {
	if t.gutter == 0 {
		return
	}
	p := env.Theme.Palette
	ui.Fill(gtx, p.BorderSoft, image.Rect(t.gutter-1, 0, t.gutter, h))
	col := p.Faint
	if selected {
		col = p.Muted
	}
	num := strconv.Itoa(i + 1)
	w := env.UI.Measure(gtx, num, env.Theme.Type.Code, true).X
	t.text(gtx, env, t.gutter-gtx.Dp(unit.Dp(10))-w, 5, num, col, true, t.gutter)
}

// Settings is the JSON tool's section on the shell's Settings page.
func (t *Tool) Settings() []tool.Setting {
	b := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	view := b(t.defaultRaw)
	return []tool.Setting{
		{Label: "Line numbers", Hint: "Lines in Raw, rows in Tree · " + ui.Key("Shift+N"), Kind: tool.SettingToggle, On: t.lineNums,
			Set: func(v int) { t.setLineNumbers(v == 1) }},
		{Label: "Open documents in", Hint: "The view a document starts in", Kind: tool.SettingChoice, Options: []string{"Tree", "Raw"}, Choice: view,
			Set: func(v int) { t.setDefaultView(v == 1) }},
		{Label: "Raw starts in edit mode", Hint: "Otherwise Raw opens read-only; " + ui.Key("E") + " toggles", Kind: tool.SettingToggle, On: t.defaultEditable,
			Set: func(v int) { t.setDefaultEditable(v == 1) }},
	}
}
