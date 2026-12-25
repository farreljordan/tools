package stacktrace

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

type rowKind uint8

const (
	rowProblems rowKind = iota
	rowContext
	rowHead
	rowMessage
	rowFrame
	rowFold
	rowNote
)

// row is one line of the reader.
type row struct {
	kind  rowKind
	id    int // stays the same while groups open and close
	text  string
	more  string // the quieter second half
	part  Part
	first bool
	frame Frame
	own   bool
	open  bool
	long  bool // the message is longer than what is shown
}

// build turns the selected trace into rows.
func (t *Tool) build() {
	t.rows = t.rows[:0]
	x := t.trace()
	if x != nil {
		if t.got.Bare || len(problems(x)) > 0 {
			t.rows = append(t.rows, row{kind: rowProblems})
		}
		if x.Context != "" {
			t.rows = append(t.rows, row{kind: rowContext, text: x.Context})
		}
		id := 0
		for i, p := range x.Parts() {
			id = t.buildPart(p, i == 0, id)
		}
	}
	for len(t.clicks) < len(t.rows) {
		t.clicks = append(t.clicks, widget.Clickable{})
	}
}

func (t *Tool) buildPart(p Part, first bool, id int) int {
	t.rows = append(t.rows, row{kind: rowHead, part: p, first: first})
	if m := p.Ex.brief; m != "" {
		id++
		long := len(m) > 500 || strings.Count(m, "\n") > 5
		t.rows = append(t.rows, row{kind: rowMessage, id: id, text: m, long: long, open: t.open[id]})
	}
	var folded []Frame
	count := 0
	flush := func() {
		if len(folded) == 0 {
			return
		}
		id++
		open := t.all != t.open[id]
		fold := count > 1 || generated(folded[0])
		if fold {
			t.rows = append(t.rows, row{kind: rowFold, id: id, text: plural(count, "library line"), more: names(folded), open: open})
		}
		if open || !fold {
			for _, f := range folded {
				t.rows = append(t.rows, row{kind: rowFrame, frame: f})
			}
		}
		folded, count = nil, 0
	}
	blocks, reps := cycles(p.Frames)
	for n, bl := range blocks {
		if reps[n] > 1 {
			flush()
		}
		for j, f := range bl {
			own := t.who.own(f)
			// Where it was thrown matters even inside a library.
			if own || first && n == 0 && j == 0 {
				flush()
				t.rows = append(t.rows, row{kind: rowFrame, frame: f, own: own})
				continue
			}
			folded = append(folded, f)
			count++
		}
		if reps[n] > 1 {
			flush()
			what := "These " + strconv.Itoa(len(bl)) + " lines repeat "
			if len(bl) == 1 {
				what = "This line repeats "
			}
			t.rows = append(t.rows, row{kind: rowNote, text: what + plural(reps[n]-1, "more time")})
		}
	}
	flush()
	switch {
	case len(p.Frames) == 0 && p.Shared == 0:
		t.rows = append(t.rows, row{kind: rowNote, text: "No stack lines"})
	case p.Shared > 0:
		t.rows = append(t.rows, row{kind: rowNote, text: "Then the same " + plural(p.Shared, "line") + " as above"})
	}
	return id
}

const padX = 20

func (t *Tool) reader(gtx layout.Context, env tool.Env, body image.Rectangle) {
	th := env.Theme
	if t.loading != nil {
		return
	}
	if len(t.got.Traces) == 0 {
		t.nothing(gtx, env, body)
		return
	}
	if len(t.got.Traces) > 1 {
		w := min(gtx.Dp(260), body.Dx()/3)
		side := image.Rect(body.Min.X, body.Min.Y, body.Min.X+w, body.Max.Y)
		ui.Region(gtx, side, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(side.Size())
			ui.Fill(gtx, th.Palette.Panel, image.Rectangle{Max: side.Size()})
			el := func(gtx layout.Context, i int) layout.Dimensions { return t.errorRow(gtx, env, i) }
			if n := len(t.got.Traces); n*gtx.Dp(errorH) <= side.Dy() {
				return t.errors.List.Layout(gtx, n, el) // no room kept for a scrollbar
			}
			return env.UI.List(gtx, &t.errors, len(t.got.Traces), el)
		})
		ui.Fill(gtx, th.Palette.BorderSoft, image.Rect(side.Max.X, body.Min.Y, side.Max.X+1, body.Max.Y))
		body.Min.X = side.Max.X + 1
	}
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(body.Size())
		return env.UI.List(gtx, &t.list, len(t.rows), func(gtx layout.Context, i int) layout.Dimensions {
			in := layout.Inset{Left: padX, Right: padX}
			if i == 0 {
				in.Top = 16
			}
			if i == len(t.rows)-1 {
				in.Bottom = 24
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return t.row(gtx, env, i)
			})
		})
	})
}

// nothing explains why there is no trace to show.
func (t *Tool) nothing(gtx layout.Context, env tool.Env, body image.Rectangle) {
	u, p := env.UI, env.Theme.Palette
	title := "No Java stack trace found"
	text := "None of the " + count(t.got.Lines, "line") + " looks like a stack line, such as\nat com.example.Booking.confirm(Booking.java:42)\nPaste the part of the log where the error is printed."
	if t.got.Lines == 1 {
		text = "The text has no stack line, such as\nat com.example.Booking.confirm(Booking.java:42)\nPaste the part of the log where the error is printed."
	}
	if t.got.Other != "" {
		title = "This is not a Java stack trace"
		text = "It looks like one from " + t.got.Other + ". Only Java, Kotlin and Scala traces can be read."
	}
	ui.Region(gtx, body, func(gtx layout.Context) layout.Dimensions {
		return ui.CenterBox(gtx, body.Size(), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(2*padX), gtx.Dp(460))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							d := ui.IconBox(gtx, ui.IconError, p.Error, 20)
							d.Size.X += gtx.Dp(8)
							return d
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Strong(gtx, title, env.Theme.Type.Large, p.Fg, false)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LabelMax(gtx, text, env.Theme.Type.Body, p.Muted, false, 0)
				}),
				layout.Rigid(layout.Spacer{Height: 16}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &t.edit, ui.ButtonStyle{Label: "Show the text", Icon: ui.IconFile})
				}),
			)
		})
	})
}

// clickable lays out a row that reacts to the pointer.
func clickable(gtx layout.Context, c *widget.Clickable, label string, w func(gtx layout.Context, hot bool) layout.Dimensions) layout.Dimensions {
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if c.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		d := w(gtx, c.Hovered())
		semantic.ClassOp(semantic.Button).Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return d
	})
}

// errorRow is one trace in the list on the left: its root cause, and where in
// the reader's code it happened.
func (t *Tool) errorRow(gtx layout.Context, env tool.Env, i int) layout.Dimensions {
	u, th := env.UI, env.Theme
	p := th.Palette
	x := t.got.Traces[i]
	root := x.Root()
	where := root.brief
	for _, part := range x.Parts() {
		if f := t.firstOwn(part.Frames); f != nil {
			where = f.place()
			if where == "" {
				where = simple(f.Class)
			}
			break
		}
	}
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(errorH))
	return clickable(gtx, &t.errClicks[i], root.title()+" "+where, func(gtx layout.Context, hot bool) layout.Dimensions {
		title := p.Fg
		switch {
		case i == t.sel:
			ui.Fill(gtx, p.AccentSoft, rect)
			title = p.AccentText
		case hot:
			ui.Fill(gtx, p.PanelRaised, rect)
		}
		ui.CenterRow(gtx, rect, 14, 12, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Label(gtx, root.title(), th.Type.Body, title, false)
						}),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Label(gtx, oneLine(where), th.Type.Micro, p.Muted, false)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(problems(x)) == 0 {
						return layout.Dimensions{}
					}
					d := ui.IconBox(gtx, ui.IconWarning, p.Warning, 14)
					d.Size.X += gtx.Dp(4)
					return d
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if x.Count < 2 {
						return layout.Dimensions{}
					}
					return u.Label(gtx, "×"+strconv.Itoa(x.Count), th.Type.Small, p.Muted, false)
				}),
			)
		})
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) firstOwn(fs []Frame) *Frame {
	for i := range fs {
		if t.who.own(fs[i]) {
			return &fs[i]
		}
	}
	return nil
}

func oneLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return ui.Ellipsis(s, 300)
}

func (t *Tool) row(gtx layout.Context, env tool.Env, i int) layout.Dimensions {
	u, th := env.UI, env.Theme
	p := th.Palette
	r := &t.rows[i]
	switch r.kind {
	case rowProblems:
		return t.problemBox(gtx, env)
	case rowContext:
		return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Label(gtx, oneLine(r.text), th.Type.Small, p.Faint, true)
		})
	case rowHead:
		return t.head(gtx, env, r)
	case rowMessage:
		lines := 6
		if r.open {
			lines = 0
		}
		draw := func(gtx layout.Context) layout.Dimensions {
			return u.LabelMax(gtx, r.text, th.Type.Body, p.Fg, false, lines)
		}
		return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if !r.long {
				return draw(gtx)
			}
			label := "Show the whole message"
			if r.open {
				label = "Show less"
			}
			return clickable(gtx, &t.clicks[i], label, func(gtx layout.Context, hot bool) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(draw),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Label(gtx, label, th.Type.Small, p.AccentText, false)
						})
					}),
				)
			})
		})
	case rowFrame:
		return t.frameRow(gtx, env, i)
	case rowFold:
		return t.foldRow(gtx, env, i)
	}
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(rowH))
	ui.CenterRow(gtx, rect, indentX, 0, func(gtx layout.Context) layout.Dimensions {
		return u.Label(gtx, r.text, th.Type.Small, p.Faint, false)
	})
	return layout.Dimensions{Size: rect.Size()}
}

const (
	rowH    unit.Dp = 25
	errorH  unit.Dp = 50
	indentX unit.Dp = 24 // room for the arrow of a folded group
)

// head names an exception: how it relates to the others, its class and, more
// quietly, its package.
func (t *Tool) head(gtx layout.Context, env tool.Env, r *row) layout.Dimensions {
	u, th := env.UI, env.Theme
	p := th.Palette
	top := unit.Dp(18)
	size, col := th.Type.Medium, p.Fg
	if r.first {
		top, size, col = 0, th.Type.Title, p.Error
	}
	pkg := ""
	if e := r.part.Ex; e.Class != "" {
		pkg = strings.TrimSuffix(e.Class[:len(e.Class)-len(e.title())], ".")
	}
	return layout.Inset{Top: top, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.part.Label == "" {
					return layout.Dimensions{}
				}
				return u.Label(gtx, r.part.Label, th.Type.Small, p.Muted, false)
			}),
			layout.Rigid(layout.Spacer{Height: 2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Strong(gtx, nested(r.part.Ex.title()), size, col, false)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Label(gtx, pkg, th.Type.Small, p.Faint, false)
					}),
				)
			}),
		)
	})
}

// frameRow is one stack line: what ran, where, and on the right its package.
func (t *Tool) frameRow(gtx layout.Context, env tool.Env, i int) layout.Dimensions {
	u, th := env.UI, env.Theme
	p := th.Palette
	r := &t.rows[i]
	f := r.frame
	name, where := nested(f.Class)+"."+f.Method, f.place()
	if m, ok := strings.CutPrefix(f.Method, "lambda$"); ok {
		if m, _, ok = strings.Cut(m, "$"); ok && m != "" {
			name = nested(f.Class) + "." + m + " lambda"
		}
	}
	if where == "" {
		where = f.where
	}
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(rowH))
	return clickable(gtx, &t.clicks[i], name+" "+where, func(gtx layout.Context, hot bool) layout.Dimensions {
		fg, loc := p.Muted, p.Faint
		if r.own {
			fg, loc = p.Fg, p.AccentText
		}
		if hot {
			ui.RRect(gtx, p.PanelRaised, rect.Inset(0), gtx.Dp(th.RadiusSmall))
		}
		ui.CenterRow(gtx, rect, indentX, 8, func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X - gtx.Dp(12+30)
			nameW, whereW := u.Measure(gtx, name, th.Type.Code, true).X, u.Measure(gtx, where, th.Type.Code, true).X
			if nameW+whereW > width && f.Line > 0 {
				// The name says the file already; the line must stay.
				where = ":" + strconv.Itoa(f.Line)
				whereW = u.Measure(gtx, where, th.Type.Code, true).X
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = max(width-whereW, width/2)
					if r.own {
						return u.Strong(gtx, name, th.Type.Code, fg, true)
					}
					return u.Label(gtx, name, th.Type.Code, fg, true)
				}),
				layout.Rigid(layout.Spacer{Width: 12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, where, th.Type.Code, loc, true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(14)
					col := color.NRGBA{}
					if hot {
						col = p.AccentText
					}
					off := op.Offset(image.Pt(gtx.Dp(8), 0)).Push(gtx.Ops)
					u.CopyIcon(gtx, &t.clicks[i])(gtx, col, sz)
					off.Pop()
					return layout.Dimensions{Size: image.Pt(sz+gtx.Dp(16), sz)}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					w := gtx.Constraints.Max.X
					gtx.Constraints.Min.X = 0
					pkg := f.pkg()
					if u.Measure(gtx, pkg, th.Type.Micro, false).X > w {
						return layout.Dimensions{Size: image.Pt(w, 1)}
					}
					gtx.Constraints.Max.Y = gtx.Dp(rowH)
					return layout.E.Layout(exactX(gtx, w), func(gtx layout.Context) layout.Dimensions {
						return u.Label(gtx, pkg, th.Type.Micro, p.Faint, false)
					})
				}),
			)
		})
		return layout.Dimensions{Size: rect.Size()}
	})
}

func exactX(gtx layout.Context, w int) layout.Context {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	return gtx
}

// nested is the class without its package, and Outer.Inner the way the source
// says it. Generated names keep their dollars.
func nested(class string) string {
	s := simple(class)
	if strings.Contains(s, "$$") {
		return s
	}
	return strings.ReplaceAll(s, "$", ".")
}

func (t *Tool) foldRow(gtx layout.Context, env tool.Env, i int) layout.Dimensions {
	u, th := env.UI, env.Theme
	p := th.Palette
	r := &t.rows[i]
	rect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(rowH))
	return clickable(gtx, &t.clicks[i], r.text, func(gtx layout.Context, hot bool) layout.Dimensions {
		fg := p.Muted
		if hot {
			ui.RRect(gtx, p.PanelRaised, rect, gtx.Dp(th.RadiusSmall))
			fg = p.Fg
		}
		icon := ui.IconDown
		if r.open {
			icon = ui.IconUp
		}
		off := op.Offset(image.Pt(gtx.Dp(3), (rect.Dy()-gtx.Dp(16))/2)).Push(gtx.Ops)
		icon(gtx, p.Faint, gtx.Dp(16))
		off.Pop()
		ui.CenterRow(gtx, rect, indentX, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, r.text, th.Type.Small, fg, false)
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.Label(gtx, r.more, th.Type.Small, p.Faint, false)
				}),
			)
		})
		return layout.Dimensions{Size: rect.Size()}
	})
}

func (t *Tool) problemBox(gtx layout.Context, env tool.Env) layout.Dimensions {
	u, th := env.UI, env.Theme
	p := th.Palette
	lines := problems(t.trace())
	if t.got.Bare {
		lines = []string{"The text names this exception but has no stack lines. Java stops printing them for an error that keeps repeating, so look for the first time it happened, earlier in the log."}
	}
	return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := ui.IconBox(gtx, ui.IconWarning, p.Warning, 16)
					d.Size.X += gtx.Dp(9)
					return d
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.LabelMax(gtx, strings.Join(lines, "\n"), th.Type.Body, p.Fg, false, 0)
				}),
			)
		})
		call := m.Stop()
		d.Size.X = gtx.Constraints.Max.X
		ui.RRect(gtx, p.WarningSoft, image.Rectangle{Max: d.Size}, gtx.Dp(th.Radius))
		call.Add(gtx.Ops)
		return d
	})
}
