// Package ports shows which app is using a TCP port and can stop it.
package ports

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
	"github.com/farreljordan/tools/tools/ports/netproc"
)

const (
	refreshEvery = 3 * time.Second
	stopWait     = 5 * time.Second
	maxPort      = 65535
)

type Tool struct {
	in   widget.Editor
	host tool.Host
	list widget.List

	refresh, clear, yes, no widget.Clickable
	stops                   map[rowID]*widget.Clickable

	// What the last look found. Looking happens off the UI goroutine.
	ports    []netproc.Listener
	err      error
	loaded   bool
	reserved bool // the asked port is free but the system keeps it
	at       time.Time
	took     time.Duration

	seen     string // text the last look was for
	looking  bool
	again    bool              // look now, whatever the clock says
	confirm  *netproc.Listener // asked "Stop it?"
	force    bool              // it was asked to close and did not
	reveal   bool              // scroll the question into view once
	stopping *netproc.Listener

	mu   sync.Mutex
	done []func() // results waiting for the next frame

	// Replaced in tests.
	look func() ([]netproc.Listener, error)
	stop func(l netproc.Listener, force bool, wait time.Duration) error
}

// rowID names a row by process, so a click can never land on whatever took
// its place after a refresh.
type rowID struct {
	port, pid int
	start     uint64
}

func idOf(l netproc.Listener) rowID { return rowID{l.Port, l.Proc.PID, l.Proc.Start} }

func New() tool.Tool { return newTool() }

func newTool() *Tool {
	t := &Tool{stops: map[rowID]*widget.Clickable{}, look: netproc.List, stop: netproc.Stop}
	t.in.SingleLine, t.in.Submit = true, true
	t.in.MaxLen = 4096 // a whole error line may be pasted
	t.list.Axis = layout.Vertical
	return t
}

func (t *Tool) ID() string            { return "ports" }
func (t *Tool) Name() string          { return "Ports" }
func (t *Tool) Hint() string          { return "See which app is using a port, and stop it" }
func (t *Tool) Icon() tool.Icon       { return tool.Icon{Glyph: ":"} }
func (t *Tool) Search() tool.Searcher { return nil }

func (t *Tool) View(env tool.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return t.layout(gtx, env) }
}

var (
	named   = regexp.MustCompile(`(?i)\bport[:=]?\s*(\d{1,5})\b`)
	afterCo = regexp.MustCompile(`:\s*(\d{2,5})\b`)
	clock   = regexp.MustCompile(`\b\d{2}:\d{2}:\d{2}\b`)
)

// ask reads the input: a port number, text that names one (an address or an
// error like "Port 8080 was already in use"), or part of an app's name.
// port is -1 for a number no port can have.
func ask(s string) (port int, name string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ""
	}
	if strings.Trim(s, "0123456789") == "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= maxPort {
			return n, ""
		}
		return -1, ""
	}
	s2 := clock.ReplaceAllString(s, " ")
	for _, re := range []*regexp.Regexp{named, afterCo} {
		if m := re.FindAllStringSubmatch(s2, -1); m != nil {
			if n, _ := strconv.Atoi(m[len(m)-1][1]); n >= 1 && n <= maxPort {
				return n, ""
			}
		}
	}
	return 0, s
}

// rows splits the list into what was asked for and, for a port, others that
// start with the same digits.
func rows(ls []netproc.Listener, port int, name string) (hits, similar []netproc.Listener) {
	name = strings.ToLower(name)
	for _, l := range ls {
		switch {
		case port == 0:
			title, _ := l.Proc.Title()
			if strings.Contains(strings.ToLower(title+"\n"+l.Proc.Exe+"\n"+l.User), name) {
				hits = append(hits, l)
			}
		case l.Port == port:
			hits = append(hits, l)
		case port > 0 && strings.HasPrefix(strconv.Itoa(l.Port), strconv.Itoa(port)):
			similar = append(similar, l)
		}
	}
	return hits, similar
}

// title is the name a row, question or toast uses for l's app.
func title(l netproc.Listener) string {
	if name, _ := l.Proc.Title(); name != "" {
		return name
	}
	return "Unknown app"
}

func (t *Tool) layout(gtx layout.Context, env tool.Env) layout.Dimensions {
	t.host = env.Host
	t.settle()
	t.events(gtx, env)
	if t.host != nil {
		t.host.CaptureTab(false)
		t.host.CaptureKeyboard(t.confirm != nil) // Escape answers the question
	}
	if env.Active && !gtx.Focused(&t.in) {
		gtx.Execute(key.FocusCmd{Tag: &t.in})
	}
	t.schedule(gtx)

	size := gtx.Constraints.Max
	ui.Fill(gtx, env.Theme.Palette.Bg, image.Rectangle{Max: size})
	barH, sH := gtx.Dp(ui.ToolbarH), gtx.Dp(ui.StatusH)
	t.toolbar(gtx, env, image.Rect(0, 0, size.X, barH))
	if body := image.Rect(0, barH, size.X, size.Y-sH); body.Dy() > 0 {
		ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions { return t.body(gtx, env) })
	}
	t.statusBar(gtx, env, image.Rect(0, size.Y-sH, size.X, size.Y))
	return layout.Dimensions{Size: size}
}

// post hands a result from another goroutine to the next frame.
func (t *Tool) post(host tool.Host, f func()) {
	t.mu.Lock()
	t.done = append(t.done, f)
	t.mu.Unlock()
	if host != nil {
		host.Invalidate()
	}
}

func (t *Tool) settle() {
	t.mu.Lock()
	done := t.done
	t.done = nil
	t.mu.Unlock()
	for _, f := range done {
		f()
	}
}

// schedule looks again when the text changed or the list is getting old. It
// only runs while the tool is on screen, and looks less often where looking
// is slow, so it never takes more than a twentieth of the time.
func (t *Tool) schedule(gtx layout.Context) {
	if t.looking || t.stopping != nil {
		return
	}
	text := t.in.Text()
	every := max(refreshEvery, 20*t.took)
	if t.loaded && !t.again && text == t.seen && gtx.Now.Sub(t.at) < every {
		gtx.Execute(op.InvalidateCmd{At: t.at.Add(every)})
		return
	}
	t.looking, t.again, t.seen = true, false, text
	port, _ := ask(text)
	host, now := t.host, gtx.Now
	go func() {
		t0 := time.Now()
		ls, err := t.look()
		took := time.Since(t0)
		held := false
		if err == nil && port > 0 && !slices.ContainsFunc(ls, func(l netproc.Listener) bool { return l.Port == port }) {
			held = netproc.Reserved(port)
		}
		t.post(host, func() {
			t.looking, t.at, t.took, t.reserved = false, now.Add(took), took, held
			t.found(ls, err)
		})
	}()
}

// found takes in a new list. A question about a process that is gone goes
// with it.
func (t *Tool) found(ls []netproc.Listener, err error) {
	t.loaded, t.err = true, err
	if err != nil {
		t.confirm = nil
		return
	}
	t.ports = ls
	live := map[rowID]bool{}
	for _, l := range ls {
		live[idOf(l)] = true
	}
	for id := range t.stops {
		if !live[id] {
			delete(t.stops, id)
		}
	}
	if t.confirm != nil && !live[idOf(*t.confirm)] {
		t.confirm = nil
	}
}

func (t *Tool) events(gtx layout.Context, env tool.Env) {
	for {
		ev, ok := t.in.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			t.confirm = nil
			t.list.Position = layout.Position{}
		case widget.SubmitEvent:
			if l, ok := t.target(); ok && t.confirm == nil {
				t.question(l, false)
			}
		}
	}
	for t.refresh.Clicked(gtx) {
		t.again = true
	}
	for t.clear.Clicked(gtx) {
		t.reset()
	}
	for _, l := range t.ports {
		if c := t.stops[idOf(l)]; c != nil && c.Clicked(gtx) {
			t.question(l, false)
		}
	}
	for t.yes.Clicked(gtx) {
		t.end()
	}
	for t.no.Clicked(gtx) {
		t.confirm = nil
	}
	if !env.Active {
		return
	}
	filters := []key.Filter{{Name: "R", Required: key.ModShortcut}}
	if t.confirm != nil {
		filters = append(filters,
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameReturn, Required: key.ModShortcut},
			key.Filter{Name: key.NameEnter, Required: key.ModShortcut})
	}
	for _, f := range filters {
		for {
			ev, ok := gtx.Event(f)
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); !ok || e.State != key.Press {
				continue
			}
			switch f.Name {
			case "R":
				t.again = true
			case key.NameEscape:
				t.confirm = nil
			default:
				t.end()
			}
		}
	}
}

func (t *Tool) reset() {
	t.in.SetText("")
	t.confirm = nil
	t.list.Position = layout.Position{}
}

// target is the app to stop on the asked port, if there is one.
func (t *Tool) target() (netproc.Listener, bool) {
	port, _ := ask(t.in.Text())
	if port <= 0 || t.err != nil || t.stopping != nil {
		return netproc.Listener{}, false
	}
	hits, _ := rows(t.ports, port, "")
	if i := slices.IndexFunc(hits, netproc.Listener.CanStop); i >= 0 {
		return hits[i], true
	}
	return netproc.Listener{}, false
}

func (t *Tool) question(l netproc.Listener, force bool) {
	if t.stopping == nil {
		t.confirm, t.force, t.reveal = &l, force, true
	}
}

// end stops the process the question was about: the one read when the
// question was asked, not whatever has the port by now.
func (t *Tool) end() {
	if t.confirm == nil || t.stopping != nil {
		return
	}
	l, force, host := *t.confirm, t.force, t.host
	t.confirm, t.stopping = nil, &l
	go func() {
		err := t.stop(l, force, stopWait)
		ls, lerr := t.look()
		if msg, level := outcome(l, err, ls, lerr); host != nil {
			host.Notify(msg, level)
		}
		t.post(host, func() {
			t.stopping = nil
			t.found(ls, lerr)
			t.again = true
			if errors.Is(err, netproc.ErrRunning) && t.err == nil && t.confirm == nil {
				if i := slices.IndexFunc(ls, func(n netproc.Listener) bool { return idOf(n) == idOf(l) }); i >= 0 {
					t.question(ls[i], true)
				}
			}
		})
	}()
}

// outcome says what really happened, from a look taken afterwards.
func outcome(l netproc.Listener, err error, ls []netproc.Listener, lerr error) (string, ui.Level) {
	name := title(l)
	switch {
	case errors.Is(err, netproc.ErrChanged):
		return fmt.Sprintf("Nothing stopped · %s no longer uses port %d", name, l.Port), ui.LevelInfo
	case errors.Is(err, netproc.ErrDenied):
		return fmt.Sprintf("Not allowed to stop %s · it needs admin rights", name), ui.LevelError
	case errors.Is(err, netproc.ErrRunning):
		return name + " is still running", ui.LevelWarning
	case err != nil:
		return fmt.Sprintf("Could not stop %s · %v", name, err), ui.LevelError
	case lerr != nil:
		return "Stopped " + name, ui.LevelSuccess
	}
	if i := slices.IndexFunc(ls, func(n netproc.Listener) bool { return n.Port == l.Port }); i >= 0 {
		if next := title(ls[i]); next != name {
			return fmt.Sprintf("Stopped %s · %s now has port %d", name, next, l.Port), ui.LevelWarning
		}
		return fmt.Sprintf("%s stopped, but something started it again", name), ui.LevelWarning
	}
	return fmt.Sprintf("Stopped %s · port %d is free", name, l.Port), ui.LevelSuccess
}

func (t *Tool) toolbar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	u := env.UI
	u.Toolbar(gtx, rect, []ui.ToolbarItem{
		u.ButtonItem(gtx, 0, 0, &t.refresh, ui.ButtonStyle{Label: "Refresh", Shortcut: ui.Key("R"), Compact: true, Icon: ui.IconRefresh}),
		u.ButtonItem(gtx, 0, gtx.Dp(6), &t.clear, ui.ButtonStyle{Label: "Clear", Compact: true, Variant: ui.BtnGhost, Icon: ui.IconClear, IconOnly: true, Disabled: t.in.Len() == 0}),
	}, nil)
}

const (
	pad     = 20
	rowPad  = 10
	contMax = 720 // values stay near their names in a wide window
)

func (t *Tool) body(gtx layout.Context, env tool.Env) layout.Dimensions {
	u, th := env.UI, env.Theme
	size := gtx.Constraints.Max
	left := gtx.Dp(pad)
	w := min(size.X-2*left, gtx.Dp(contMax))
	if w <= 0 {
		return layout.Dimensions{Size: size}
	}
	y := left
	place := func(h int, f layout.Widget) {
		ui.Region(gtx, image.Rect(left, y, left+w, y+h), f)
		y += h
	}
	place(gtx.Dp(46), func(gtx layout.Context) layout.Dimensions { return t.input(gtx, env) })
	y += gtx.Dp(18)

	port, name := ask(t.in.Text())
	hits, similar := rows(t.ports, port, name)
	place(gtx.Dp(26), func(gtx layout.Context) layout.Dimensions {
		msg, col := t.headline(env, port, name, len(hits))
		return layout.Inset{Left: rowPad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Strong(gtx, msg, th.Type.Large, col, false)
		})
	})
	y += gtx.Dp(8)
	if y >= size.Y || !t.loaded || t.err != nil {
		return layout.Dimensions{Size: size}
	}
	n := len(hits) + len(similar)
	if len(similar) > 0 {
		n++ // its title
	}
	enter, _ := t.target()
	ui.Region(gtx, image.Rect(0, y, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		d := u.List(gtx, &t.list, n, func(gtx layout.Context, i int) layout.Dimensions {
			in := layout.Inset{Left: pad}
			if i == n-1 {
				in.Bottom = 16
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
				switch {
				case i < len(hits):
					return t.row(gtx, env, hits[i], port > 0, idOf(hits[i]) == idOf(enter))
				case i == len(hits):
					return layout.Inset{Top: 16, Left: rowPad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.SectionHeader(gtx, "Similar ports in use")
					})
				}
				return t.row(gtx, env, similar[i-len(hits)-1], false, false)
			})
		})
		// The last visible row's question may open below the edge.
		if pos := &t.list.Position; t.reveal && t.confirm != nil {
			t.reveal = false
			i := pos.First + pos.Count - 1 // in hits, or after them and the title
			if i > len(hits) {
				i--
			}
			all := append(slices.Clip(hits), similar...)
			if i >= 0 && i < len(all) && idOf(all[i]) == idOf(*t.confirm) && pos.OffsetLast < 0 {
				pos.Offset -= pos.OffsetLast
				pos.BeforeEnd = true
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		return d
	})
	return layout.Dimensions{Size: size}
}

// headline answers the question in one line.
func (t *Tool) headline(env tool.Env, port int, name string, hits int) (string, color.NRGBA) {
	p := env.Theme.Palette
	switch {
	case !t.loaded:
		return "Looking…", p.Muted
	case t.err != nil:
		return "The ports could not be read", p.Error
	case port < 0:
		return fmt.Sprintf("Ports go from 1 to %d", maxPort), p.Error
	case port > 0 && hits > 0:
		return fmt.Sprintf("Port %d is in use", port), p.Fg
	case port > 0 && t.reserved && t.seen == t.in.Text():
		return fmt.Sprintf("Port %d is set aside by the system", port), p.Warning
	case port > 0:
		return fmt.Sprintf("Port %d is free", port), p.Success
	case name != "" && hits == 0:
		return "No app with a port matches “" + ui.Ellipsis(name, 40) + "”", p.Fg
	case name != "" && hits == 1:
		return "1 port matches “" + ui.Ellipsis(name, 40) + "”", p.Fg
	case name != "":
		return fmt.Sprintf("%d ports match “%s”", hits, ui.Ellipsis(name, 40)), p.Fg
	case hits == 0:
		return "No ports in use", p.Fg
	case hits == 1:
		return "1 port in use", p.Fg
	}
	return fmt.Sprintf("%d ports in use", hits), p.Fg
}

func (t *Tool) input(gtx layout.Context, env tool.Env) layout.Dimensions {
	th := env.Theme
	rect := image.Rectangle{Max: gtx.Constraints.Max}
	border := th.Palette.Border
	if gtx.Focused(&t.in) {
		border = th.Palette.AccentText
	}
	ui.Box(gtx, rect, gtx.Dp(th.Radius), th.Palette.Panel, border)
	ui.CenterRow(gtx, rect, rowPad+4, rowPad+4, func(gtx layout.Context) layout.Dimensions {
		st := material.Editor(env.UI.Material, &t.in, "Type a port like 8080, or an app's name")
		st.Color, st.HintColor, st.SelectionColor = th.Palette.Fg, th.Palette.Faint, th.Palette.Selection
		st.TextSize = th.Type.Medium
		st.Font = ui.Face(t.in.Len() > 0)
		return st.Layout(gtx)
	})
	return layout.Dimensions{Size: rect.Size()}
}

// row is one app on one port. main rows answer the asked port and stand out.
func (t *Tool) row(gtx layout.Context, env tool.Env, l netproc.Listener, main, enter bool) layout.Dimensions {
	th, u := env.Theme, env.UI
	p := th.Palette
	w := gtx.Constraints.Max.X
	rect := image.Rect(0, 0, w, gtx.Dp(40))
	asked := t.confirm != nil && idOf(*t.confirm) == idOf(l)
	name, via := l.Proc.Title()
	nameCol := p.Fg
	var detail []string
	if name == "" {
		name, nameCol = "Unknown app", p.Muted
		if l.User != "" {
			detail = append(detail, "run by "+l.User)
		}
	}
	if via != "" {
		detail = append(detail, via)
	}
	if l.Proc.PID != 0 {
		detail = append(detail, "PID "+strconv.Itoa(l.Proc.PID))
	}
	reach := "Open to network"
	if l.Local {
		reach = "This computer only"
	}
	ui.CenterRow(gtx, rect, rowPad, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := u.Label(gtx, strconv.Itoa(l.Port), th.Type.Medium, p.AccentText, true)
				d.Size.X = max(d.Size.X, gtx.Dp(66))
				return d
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if main {
							return u.Strong(gtx, name, th.Type.Body, nameCol, false)
						}
						return u.Label(gtx, name, th.Type.Body, nameCol, false)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.Label(gtx, strings.Join(detail, " · "), th.Type.Small, p.Muted, false)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if w < gtx.Dp(540) {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, reach, th.Type.Small, p.Faint, false)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				// A fixed column, so the reach texts line up.
				size := image.Pt(gtx.Dp(118), gtx.Dp(ui.ControlCompactH))
				gtx.Constraints = layout.Exact(size)
				ui.AlignV(gtx, true, func(gtx layout.Context) layout.Dimensions {
					return t.stopButton(gtx, env, l, asked, enter)
				})
				return layout.Dimensions{Size: size}
			}),
		)
	})
	d := layout.Dimensions{Size: rect.Size()}
	if asked {
		off := op.Offset(image.Pt(0, d.Size.Y)).Push(gtx.Ops)
		q := t.card(gtx, env, l)
		off.Pop()
		d.Size.Y += q.Size.Y
	}
	return d
}

func (t *Tool) stopButton(gtx layout.Context, env tool.Env, l netproc.Listener, asked, enter bool) layout.Dimensions {
	th, u := env.Theme, env.UI
	switch {
	case asked:
		return layout.Dimensions{}
	case t.stopping != nil && idOf(*t.stopping) == idOf(l):
		return u.Label(gtx, "Stopping…", th.Type.Small, th.Palette.Muted, false)
	case !l.CanStop():
		return u.Label(gtx, "No access", th.Type.Small, th.Palette.Faint, false)
	}
	c := t.stops[idOf(l)]
	if c == nil {
		c = new(widget.Clickable)
		t.stops[idOf(l)] = c
	}
	st := ui.ButtonStyle{Label: "Stop", Compact: true, Variant: ui.BtnGhost, Disabled: t.stopping != nil}
	if enter && t.confirm == nil {
		st.Variant, st.Shortcut = ui.BtnDanger, "Enter"
	}
	return u.Button(gtx, c, st)
}

// words are the question's title and what follows from saying yes.
func (t *Tool) words(l netproc.Listener) (head, body string) {
	name := title(l)
	if t.force {
		return name + " is still running", "It was asked to close and hasn't yet. Force stop ends it at once; anything it hasn't saved is lost."
	}
	var also []string
	for _, o := range t.ports {
		if o.Proc.Same(l.Proc) && o.Port != l.Port {
			also = append(also, strconv.Itoa(o.Port))
		}
	}
	var out []string
	if l.Proc.Containers() {
		out = append(out, "This runs your containers, so more than one app may go down.")
	}
	switch n := len(also); {
	case n == 1:
		out = append(out, "It also uses port "+also[0]+".")
	case n > 4:
		out = append(out, fmt.Sprintf("It also uses %d other ports.", n))
	case n > 1:
		out = append(out, "It also uses ports "+strings.Join(also[:n-1], ", ")+" and "+also[n-1]+".")
	}
	if netproc.Graceful {
		out = append(out, "It is asked to close, so it can finish what it is doing.")
	} else {
		out = append(out, "It ends at once; anything it hasn't saved is lost.")
	}
	return fmt.Sprintf("Stop %s (PID %d)?", name, l.Proc.PID), strings.Join(out, " ")
}

// card draws the question under its row.
func (t *Tool) card(gtx layout.Context, env tool.Env, l netproc.Listener) layout.Dimensions {
	th, u := env.Theme, env.UI
	p := th.Palette
	head, body := t.words(l)
	yes, no := "Stop app", "Cancel"
	if t.force {
		yes, no = "Force stop", "Keep waiting"
	}
	w := gtx.Constraints.Max.X
	in := gtx.Dp(14)
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(w-2*in, gtx.Constraints.Max.Y)}
	d := layout.Flex{Axis: layout.Vertical}.Layout(cgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Strong(gtx, head, th.Type.Body, p.Fg, false)
		}),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LabelMax(gtx, body, th.Type.Small, p.Muted, false, 4)
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Gap: gtx.Dp(6)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &t.yes, ui.ButtonStyle{Label: yes, Shortcut: ui.Key("Enter"), Variant: ui.BtnDanger, Compact: true})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &t.no, ui.ButtonStyle{Label: no, Shortcut: "Esc", Variant: ui.BtnGhost, Compact: true})
				}),
			)
		}),
	)
	c := m.Stop()
	box := image.Rect(0, 0, w, d.Size.Y+2*in)
	ui.Box(gtx, box, gtx.Dp(th.Radius), p.Panel, p.Border)
	off := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(w, box.Dy()+gtx.Dp(unit.Dp(8)))}
}

func (t *Tool) statusBar(gtx layout.Context, env tool.Env, rect image.Rectangle) {
	msg, level := "Apps waiting for TCP connections, updated as they change", ui.LevelInfo
	port, name := ask(t.in.Text())
	hits, similar := rows(t.ports, port, name)
	nameless := func(l netproc.Listener) bool { return l.Proc.PID == 0 }
	switch {
	case t.err != nil:
		msg, level = t.err.Error(), ui.LevelError
	case port > 0 && t.reserved && t.seen == t.in.Text():
		msg, level = "No app has it, but apps can't use it either. Pick another port.", ui.LevelWarning
	case slices.ContainsFunc(hits, nameless) || slices.ContainsFunc(similar, nameless):
		msg = "Unknown apps belong to another user or the system"
	}
	env.UI.StatusBar(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		return env.UI.Chip(gtx, msg, level)
	})
}

// Commands lists what the search palette can run while this tool is open.
func (t *Tool) Commands() []tool.Command {
	stop := tool.Command{Label: "Stop the app on this port", Icon: ui.IconClose, Disabled: true}
	if l, ok := t.target(); ok {
		stop.Label, stop.Disabled = fmt.Sprintf("Stop %s on port %d", title(l), l.Port), false
		stop.Run = func(layout.Context) { t.question(l, false) }
	}
	return []tool.Command{
		stop,
		{Label: "Refresh", Shortcut: ui.Key("R"), Icon: ui.IconRefresh, Run: func(layout.Context) { t.again = true }},
		{Label: "Clear", Icon: ui.IconClear, Disabled: t.in.Len() == 0, Run: func(layout.Context) { t.reset() }},
	}
}
