package shell

import (
	"strings"

	"gioui.org/layout"

	"github.com/farreljordan/tools/internal/theme"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// The palette (Cmd/Ctrl+K) lists commands above search results: first what
// the open tool can do, then switching tools and the shell's own settings.
// With an empty field it is a menu of everything; typing filters it.

type command = tool.Command

// maxCommands keeps results in view when a query matches both.
const maxCommands = 5

// commands returns the commands for a query, best matches first.
func (a *App) commands(q string) []command {
	var all []command
	if c, ok := a.tool().(tool.Commander); ok {
		for _, cmd := range c.Commands() {
			run := cmd.Run
			cmd.Run = func(gtx layout.Context) {
				a.settings.open = false
				run(gtx)
			}
			all = append(all, cmd)
		}
	}
	all = append(all, a.shellCommands()...)
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return all
	}
	var starts, contains []command
	for _, c := range all {
		if c.Disabled {
			continue
		}
		label := strings.ToLower(c.Label)
		switch {
		case strings.HasPrefix(label, q):
			starts = append(starts, c)
		case strings.Contains(label, " "+q):
			contains = append(contains, c)
		}
	}
	out := append(starts, contains...)
	return out[:min(len(out), maxCommands)]
}

func (a *App) shellCommands() []command {
	var cmds []command
	for _, t := range a.visibleTools() {
		if t.ID() == a.selID && !a.settings.open {
			continue
		}
		id := t.ID()
		cmds = append(cmds, command{Label: "Go to " + t.Name(), Icon: ui.IconInside, Run: func(layout.Context) {
			a.settings.open = false
			a.SelectTool(id)
		}})
	}
	themeLabel, themeIcon := "Light mode", ui.IconSun
	if a.mode == theme.Light {
		themeLabel, themeIcon = "Dark mode", ui.IconMoon
	}
	return append(cmds,
		command{Label: "Settings", Shortcut: ui.Key(","), Icon: ui.IconSettings, Run: func(layout.Context) { a.openSettings() }},
		command{Label: themeLabel, Shortcut: ui.Key("Shift+L"), Icon: themeIcon, Run: func(layout.Context) { a.toggleTheme() }},
		command{Label: "Larger text", Shortcut: ui.Key("+"), Icon: ui.IconTextSize, Run: func(layout.Context) { a.stepFont(1) }},
		command{Label: "Smaller text", Shortcut: ui.Key("−"), Icon: ui.IconTextSize, Run: func(layout.Context) { a.stepFont(-1) }},
		command{Label: "Customize sidebar", Icon: ui.IconEdit, Run: func(layout.Context) {
			a.settings.open = false
			a.startCustomize()
		}},
	)
}
