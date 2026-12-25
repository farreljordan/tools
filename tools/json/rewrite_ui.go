package json

import (
	"encoding/json"
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/internal/ui"
)

// The Replace tab of the side panel: replace text, replace values by key and
// redact values (all, or by key). Choices are dropdowns (keys are picked from
// the document, each type's redacted value from a list); free text is only
// for the text to find/write and for "Custom…" entries. Apply changes the
// document (undoable); Copy result leaves it as is, the quick way to hand a
// scrubbed copy to someone else or to an AI.

const rightTabReplace = 2

// keyPicker is a list of chosen key names / paths.
type keyPicker struct {
	sel   []string
	other widget.Editor // "type a key" field for anything not in the list
}

func (k *keyPicker) has(spec string) bool {
	for _, s := range k.sel {
		if s == spec {
			return true
		}
	}
	return false
}

func (k *keyPicker) toggle(spec string) {
	for i, s := range k.sel {
		if s == spec {
			k.sel = append(k.sel[:i], k.sel[i+1:]...)
			return
		}
	}
	k.sel = append(k.sel, spec)
}

// addTyped moves what was typed into the list. It reports an error for a
// malformed path.
func (k *keyPicker) addTyped() error {
	for _, spec := range parseKeySpecs(k.other.Text()) {
		if strings.HasPrefix(spec, "$") {
			if _, err := parsePathSpec(spec); err != nil {
				return err
			}
		}
		if !k.has(spec) {
			k.sel = append(k.sel, spec)
		}
	}
	k.other.SetText("")
	return nil
}

// specs is the chosen keys plus anything still typed in the field.
func (k *keyPicker) specs() []string {
	out := append([]string(nil), k.sel...)
	for _, spec := range parseKeySpecs(k.other.Text()) {
		if !k.has(spec) {
			out = append(out, spec)
		}
	}
	return out
}

// What Value mode writes.
const (
	vkText = iota
	vkNumber
	vkTrue
	vkFalse
	vkNull
	vkJSON
)

var valueKinds = []struct {
	label, hint string
}{
	vkText:   {"Text", "e.g. [REDACTED]"},
	vkNumber: {"Number", "e.g. 0 or -1"},
	vkTrue:   {"true", ""},
	vkFalse:  {"false", ""},
	vkNull:   {"null", ""},
	vkJSON:   {"JSON (object, array…)", `e.g. {"a":1} or []`},
}

// Redact rows: one dropdown per original type.
const (
	rtText = iota
	rtNumber
	rtBool
	rtNull
	rtObject
	rtArray
	rtCount
)

var redactTypeLabels = [rtCount]string{"Text", "Number", "true/false", "null", "Object", "Array"}

// redactChoice is one dropdown entry. lit is the JSON written; an empty lit
// without custom keeps the value (scalars) or redacts inside (containers).
type redactChoice struct {
	label  string
	lit    string
	custom bool
}

var redactChoices = [rtCount][]redactChoice{
	rtText:   {{label: `""  (empty text)`, lit: `""`}, {label: `"[REDACTED]"`, lit: `"[REDACTED]"`}, {label: `"***"`, lit: `"***"`}, {label: "Custom text…", custom: true}, {label: "Keep as is"}},
	rtNumber: {{label: "0", lit: "0"}, {label: "-1", lit: "-1"}, {label: "null", lit: "null"}, {label: "Custom number…", custom: true}, {label: "Keep as is"}},
	rtBool:   {{label: "false", lit: "false"}, {label: "true", lit: "true"}, {label: "null", lit: "null"}, {label: "Keep as is"}},
	rtNull:   {{label: "Keep null"}, {label: `""  (empty text)`, lit: `""`}, {label: `"[REDACTED]"`, lit: `"[REDACTED]"`}},
	rtObject: {{label: "Redact inside"}, {label: "{}  (empty)", lit: "{}"}, {label: "null", lit: "null"}},
	rtArray:  {{label: "Redact inside"}, {label: "[]  (empty)", lit: "[]"}, {label: "null", lit: "null"}},
}

// rewriteState is the Replace tab's form.
type rewriteState struct {
	mode      rewriteMode
	findEd    widget.Editor
	withEd    widget.Editor
	valueEd   widget.Editor // Value mode: the new value
	strCustom widget.Editor // Redact: custom text
	numCustom widget.Editor // Redact: custom number
	keys      keyPicker     // Redact by keys
	valKeys   keyPicker     // Value: keys whose value is replaced
	scope     keyPicker     // Text: only under these keys
	valKind   int
	red       [rtCount]int // chosen redactChoices index per type
	matchCase bool
	inKeys    bool
	first     bool
	byKeys    bool // redact: by keys instead of every value
	err       string
	focus     *widget.Editor // focus this editor next frame
}

func (s *rewriteState) init() {
	for _, ed := range s.editors() {
		ed.SingleLine = true
		ed.Submit = true
		ed.InputHint = key.HintText
	}
	s.strCustom.SetText("[REDACTED]")
}

func (s *rewriteState) editors() []*widget.Editor {
	return []*widget.Editor{&s.findEd, &s.withEd, &s.valueEd, &s.strCustom, &s.numCustom, &s.keys.other, &s.valKeys.other, &s.scope.other}
}

// focused reports whether one of the form's fields has keyboard focus.
func (s *rewriteState) focused(gtx layout.Context) bool {
	for _, ed := range s.editors() {
		if gtx.Focused(ed) {
			return true
		}
	}
	return false
}

// options builds rewrite options from the form.
func (s *rewriteState) options() (rewriteOpts, error) {
	o := rewriteOpts{Mode: s.mode, MatchCase: s.matchCase, FirstOnly: s.first}
	switch s.mode {
	case rewriteText:
		o.Find, o.With, o.InKeys, o.Keys = s.findEd.Text(), s.withEd.Text(), s.inKeys, s.scope.specs()
		if o.Find == "" {
			return o, fmt.Errorf("Enter the text to find")
		}
	case rewriteValue:
		o.Keys = s.valKeys.specs()
		if len(o.Keys) == 0 {
			return o, fmt.Errorf("Choose at least one key")
		}
		v, err := s.literal()
		if err != nil {
			return o, err
		}
		o.Value = v
	case rewriteRedact:
		if s.byKeys {
			o.Keys = s.keys.specs()
			if len(o.Keys) == 0 {
				return o, fmt.Errorf("Choose at least one key, or redact all values")
			}
		}
		to, err := s.redactTo()
		if err != nil {
			return o, err
		}
		o.To = to
	}
	for _, k := range o.Keys {
		if strings.HasPrefix(k, "$") {
			if _, err := parsePathSpec(k); err != nil {
				return o, err
			}
		}
	}
	return o, nil
}

func numberLiteral(txt string) ([]byte, error) {
	t := strings.TrimSpace(txt)
	if t == "" || !(t[0] == '-' || t[0] >= '0' && t[0] <= '9') || !json.Valid([]byte(t)) {
		return nil, fmt.Errorf("Enter a number, e.g. 0, -1 or 3.5")
	}
	return []byte(t), nil
}

// literal is Value mode's new value as a JSON token.
func (s *rewriteState) literal() ([]byte, error) {
	txt := s.valueEd.Text()
	switch s.valKind {
	case vkNumber:
		return numberLiteral(txt)
	case vkTrue:
		return []byte("true"), nil
	case vkFalse:
		return []byte("false"), nil
	case vkNull:
		return []byte("null"), nil
	case vkJSON:
		t := strings.TrimSpace(txt)
		if t == "" || !json.Valid([]byte(t)) {
			return nil, fmt.Errorf(`Enter valid JSON, e.g. {"a":1} or []`)
		}
		return []byte(t), nil
	}
	return escapeString([]byte(txt))
}

// literalPreview says exactly what Value mode will write.
func (s *rewriteState) literalPreview() (string, bool) {
	v, err := s.literal()
	if err != nil {
		return err.Error(), false
	}
	return "Writes " + ui.Ellipsis(string(v), 40), true
}

// redactTo turns the per-type dropdowns into engine options.
func (s *rewriteState) redactTo() (*redactTo, error) {
	var vals [rtCount][]byte
	any := false
	for i := 0; i < rtCount; i++ {
		c := redactChoices[i][s.red[i]]
		switch {
		case c.custom && i == rtNumber:
			v, err := numberLiteral(s.numCustom.Text())
			if err != nil {
				return nil, err
			}
			vals[i] = v
		case c.custom:
			v, err := escapeString([]byte(s.strCustom.Text()))
			if err != nil {
				return nil, err
			}
			vals[i] = v
		case c.lit != "":
			vals[i] = []byte(c.lit)
		}
		if vals[i] != nil && (i < rtObject || s.byKeys) {
			any = true
		}
	}
	if !any {
		return nil, fmt.Errorf("Every type is set to keep · nothing would change")
	}
	to := &redactTo{Str: vals[rtText], Num: vals[rtNumber], Bool: vals[rtBool], Null: vals[rtNull]}
	if s.byKeys {
		to.Obj, to.Arr = vals[rtObject], vals[rtArray]
	}
	return to, nil
}

// openRewrite shows the Replace tab and focuses its first field.
func (t *Tool) openRewrite(gtx layout.Context) {
	if !t.rightOpen {
		t.rightOpen = true
	}
	t.rightTab = rightTabReplace
	t.rightList.Position = layout.Position{}
	if t.rw.mode == rewriteText {
		t.rw.focus = &t.rw.findEd
	}
	t.invalidate()
}

// keyMenuLimit is the most key names (and, separately, paths) the picker
// lists.
const keyMenuLimit = 10_000

// keyMenu lists the document's keys for a picker: names first (any depth),
// then exact paths. Chosen ones toggle off.
func (t *Tool) keyMenu(kp *keyPicker) []menuAction {
	src, ok := t.sourceText()
	if !ok {
		return nil
	}
	if err := validate(src); err != nil {
		t.notify("Fix the JSON first to list its keys · "+errorSummary(src, err), ui.LevelWarning)
		return nil
	}
	// The menu is a virtualized list, so it can offer every key; the cap
	// only guards against documents with millions of distinct generated keys.
	stats := discoverKeys(src, keyMenuLimit)
	if len(stats) == 0 {
		t.notify("This document has no keys · type one instead", ui.LevelInfo)
		return nil
	}
	items := []menuAction{{label: "Key names, anywhere", header: true}}
	pathsAt := len(items)
	for _, st := range stats {
		if st.Path && pathsAt == len(items) {
			items = append(items, menuAction{label: "Exact places", header: true})
			pathsAt = -1
		}
		st := st
		hint := ""
		if !st.Path && st.Count > 1 {
			hint = fmt.Sprintf("%d×", st.Count)
		}
		if kp.has(st.Spec) {
			hint = "added"
		}
		items = append(items, menuAction{label: ui.Ellipsis(st.Spec, 30), hint: hint, run: func(gtx layout.Context) {
			kp.toggle(st.Spec)
			t.rw.err = ""
		}})
	}
	return items
}

// applyRewrite runs the form on the active document. With copyOnly the result
// goes to the clipboard and the document is left untouched.
func (t *Tool) applyRewrite(gtx layout.Context, copyOnly bool) {
	d := t.Active()
	if d == nil {
		return
	}
	o, err := t.rw.options()
	if err != nil {
		t.rw.err = err.Error()
		return
	}
	t.rw.err = ""
	var src []byte
	if copyOnly {
		var ok bool
		if src, ok = t.sourceText(); !ok {
			return
		}
	} else {
		// Unsaved Raw edits become part of the document first, so Undo
		// can step back over the rewrite alone.
		if !t.commitRaw() {
			return
		}
		if d = t.Active(); d == nil {
			return
		}
		src = d.Data()
	}
	res, err := rewrite(src, o)
	if err != nil {
		t.rw.err = upperFirst(err.Error())
		t.notify(upperFirst(err.Error()), ui.LevelError)
		return
	}
	what := rewriteNoun(o, res.Count)
	if res.Count == 0 {
		t.notify("No matches · nothing changed", ui.LevelInfo)
		return
	}
	if copyOnly {
		if res.size() > clipboardLimit {
			t.notify(clipboardTooBig, ui.LevelWarning)
			return
		}
		out := res.out()
		label := "Copied result"
		if d.escapedView {
			if esc, err := escapeString(out); err == nil {
				out, label = esc, "Copied result as escaped string"
			}
		}
		t.writeClipboard(gtx, string(out))
		t.notify(fmt.Sprintf("%s · %s · %s · document unchanged", label, what, formatBytes(len(out))), ui.LevelSuccess)
		return
	}
	editing := t.editing
	if err := t.replaceWith(res.writeTo, nil, d.EscapedSource(), res.remap(), true); err != nil {
		t.notify("Could not apply: "+err.Error(), ui.LevelError)
		return
	}
	t.editing = editing
	t.rawArea.Editor.ReadOnly = !editing
	t.notify(fmt.Sprintf("%s · Undo with %s", what, ui.Key("Z")), ui.LevelSuccess)
}

func rewriteNoun(o rewriteOpts, n int) string {
	unit := "values"
	if n == 1 {
		unit = "value"
	}
	switch o.Mode {
	case rewriteText:
		if n == 1 {
			return "Replaced text in 1 string"
		}
		return fmt.Sprintf("Replaced text in %d strings", n)
	case rewriteValue:
		return fmt.Sprintf("Replaced %d %s", n, unit)
	}
	return fmt.Sprintf("Redacted %d %s", n, unit)
}

func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

// rewritePanel draws the Replace tab.
func (t *Tool) rewritePanel(gtx layout.Context, env tool.Env, d *Document) {
	th := env.Theme
	p := th.Palette
	s := &t.rw
	if s.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: s.focus})
		s.focus = nil
	}
	for _, ed := range s.editors() {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			switch ev.(type) {
			case widget.SubmitEvent:
				// Enter in a "type a key" field adds the key; anywhere
				// else it applies.
				switch ed {
				case &s.keys.other, &s.valKeys.other, &s.scope.other:
					kp := &s.keys
					switch ed {
					case &s.valKeys.other:
						kp = &s.valKeys
					case &s.scope.other:
						kp = &s.scope
					}
					if err := kp.addTyped(); err != nil {
						s.err = upperFirst(err.Error())
					}
				default:
					t.applyRewrite(gtx, false)
				}
			case widget.ChangeEvent:
				s.err = ""
			}
		}
	}
	if s.focused(gtx) && t.host != nil {
		t.host.CaptureKeyboard(true)
	}
	toggle := func(id string, v *bool) {
		for t.btn(id).Clicked(gtx) {
			*v = !*v
			s.err = ""
		}
	}
	set := func(id string, f func()) {
		for t.btn(id).Clicked(gtx) {
			f()
			s.err = ""
		}
	}
	set("r.m.text", func() { s.mode = rewriteText })
	set("r.m.value", func() { s.mode = rewriteValue })
	set("r.m.redact", func() { s.mode = rewriteRedact })
	set("r.all", func() { s.byKeys = false })
	set("r.bykeys", func() { s.byKeys = true })
	set("r.sc.all", func() { s.first = false })
	set("r.sc.first", func() { s.first = true })
	toggle("r.case", &s.matchCase)
	toggle("r.inkeys", &s.inKeys)
	for t.btn("r.apply").Clicked(gtx) {
		t.applyRewrite(gtx, false)
	}
	for t.btn("r.copy").Clicked(gtx) {
		t.applyRewrite(gtx, true)
	}
	// Dropdowns open the shared popup menu at the pointer.
	for t.btn("r.vk").Clicked(gtx) {
		var items []menuAction
		for i, k := range valueKinds {
			i := i
			hint := ""
			if i == s.valKind {
				hint = "current"
			}
			items = append(items, menuAction{label: k.label, hint: hint, run: func(gtx layout.Context) {
				s.valKind = i
				s.err = ""
				if valueKinds[i].hint != "" {
					s.focus = &s.valueEd
				}
			}})
		}
		t.openContextMenu(items)
	}
	for i := 0; i < rtCount; i++ {
		i := i
		for t.btn(fmt.Sprintf("r.rt.%d", i)).Clicked(gtx) {
			var items []menuAction
			for j, c := range redactChoices[i] {
				j, c := j, c
				hint := ""
				if j == s.red[i] {
					hint = "current"
				}
				items = append(items, menuAction{label: c.label, hint: hint, run: func(gtx layout.Context) {
					s.red[i] = j
					s.err = ""
					if c.custom {
						if i == rtNumber {
							s.focus = &s.numCustom
						} else {
							s.focus = &s.strCustom
						}
					}
				}})
			}
			t.openContextMenu(items)
		}
	}
	for id, kp := range map[string]*keyPicker{"r.keys": &s.keys, "r.vkeys": &s.valKeys, "r.scope": &s.scope} {
		id, kp := id, kp
		for t.btn(id + ".pick").Clicked(gtx) {
			t.openContextMenu(t.keyMenu(kp))
		}
		for t.btn(id + ".add").Clicked(gtx) {
			if err := kp.addTyped(); err != nil {
				s.err = upperFirst(err.Error())
			}
		}
		for i := len(kp.sel) - 1; i >= 0; i-- {
			if t.btn(id + ".rm." + kp.sel[i]).Clicked(gtx) {
				kp.sel = append(kp.sel[:i], kp.sel[i+1:]...)
			}
		}
	}

	gap := layout.Spacer{Height: unit.Dp(12)}.Layout
	small := layout.Spacer{Height: unit.Dp(6)}.Layout
	header := func(title string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.SectionHeader(gtx, title) })
	}
	input := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return env.UI.Input(gtx, ed, hint, true) })
	}
	note := func(txt string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return env.UI.LabelMax(gtx, txt, th.Type.Micro, p.Faint, false, 3)
		})
	}
	seg := func(active int, items ...ui.Segment) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return env.UI.Segmented(gtx, ui.ControlCompactH, 0, active, items...)
		})
	}
	check := func(id, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return env.UI.ToggleRow(gtx, t.btn(id), label, "", on)
		})
	}
	dropdown := func(id, label string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return env.UI.Dropdown(gtx, t.btn(id), label, false)
		}
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	// picker lays out a key picker: chosen keys (each removable), a
	// dropdown of the document's keys, and a field for anything else.
	picker := func(kp *keyPicker, id string) []layout.FlexChild {
		var kids []layout.FlexChild
		for _, spec := range kp.sel {
			spec := spec
			kind := "key name, anywhere"
			if strings.HasPrefix(spec, "$") {
				kind = "exact place"
			}
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return env.UI.LabelMax(gtx, spec, th.Type.Small, p.Fg, true, 1)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return env.UI.Label(gtx, kind, th.Type.Micro, p.Faint, false)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return env.UI.IconBtn(gtx, t.btn(id+".rm."+spec), ui.IconClose, "Remove "+spec, "", 24, false)
						}),
					)
				})
			}))
		}
		label := "Choose keys from this document"
		if len(kp.sel) > 0 {
			label = "Add more keys"
		}
		kids = append(kids,
			layout.Rigid(dropdown(id+".pick", label)),
			layout.Rigid(small),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				g := gtx.Dp(6)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: g}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return env.UI.Input(gtx, &kp.other, "or type a key", true)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return env.UI.Button(gtx, t.btn(id+".add"), ui.ButtonStyle{Label: "Add", Icon: ui.IconAdd, Disabled: strings.TrimSpace(kp.other.Text()) == ""})
					}),
				)
			}),
		)
		return kids
	}
	scope := []layout.FlexChild{
		layout.Rigid(gap),
		header("Matches"),
		seg(b2i(s.first), ui.Segment{Label: "All", Click: t.btn("r.sc.all")}, ui.Segment{Label: "First only", Click: t.btn("r.sc.first")}),
		layout.Rigid(small),
		check("r.case", "Match case", s.matchCase),
	}

	mode := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			header("What to change"),
			seg(int(s.mode),
				ui.Segment{Label: "Text", Click: t.btn("r.m.text")},
				ui.Segment{Label: "Value", Click: t.btn("r.m.value")},
				ui.Segment{Label: "Redact", Click: t.btn("r.m.redact")},
			),
		)
	}

	var form layout.Widget
	switch s.mode {
	case rewriteText:
		form = func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{
				header("Find"),
				input(&s.findEd, "Text in string values"),
				layout.Rigid(gap),
				header("Replace with"),
				input(&s.withEd, "Leave empty to delete it"),
				layout.Rigid(gap),
				header("Only under these keys (optional)"),
			}
			kids = append(kids, picker(&s.scope, "r.scope")...)
			kids = append(kids, layout.Rigid(small), note("No keys = the whole document. Numbers, true/false and null are never changed."))
			kids = append(kids, scope...)
			kids = append(kids, check("r.inkeys", "Also replace in key names", s.inKeys))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		}
	case rewriteValue:
		form = func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{header("Keys")}
			kids = append(kids, picker(&s.valKeys, "r.vkeys")...)
			kids = append(kids,
				layout.Rigid(gap),
				header("New value"),
				layout.Rigid(dropdown("r.vk", valueKinds[s.valKind].label)),
			)
			if hint := valueKinds[s.valKind].hint; hint != "" {
				kids = append(kids, layout.Rigid(small), input(&s.valueEd, hint))
			}
			kids = append(kids, layout.Rigid(small), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				msg, ok := s.literalPreview()
				col := p.Muted
				if !ok {
					col = p.Error
				}
				return env.UI.LabelMax(gtx, msg, th.Type.Small, col, true, 2)
			}))
			kids = append(kids, scope...)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		}
	default:
		form = func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{
				header("Redact"),
				seg(b2i(s.byKeys), ui.Segment{Label: "All values", Click: t.btn("r.all")}, ui.Segment{Label: "By keys", Click: t.btn("r.bykeys")}),
				layout.Rigid(small),
			}
			if s.byKeys {
				kids = append(kids, picker(&s.keys, "r.keys")...)
			} else {
				kids = append(kids, note("Every value is redacted; keys, nesting and array lengths stay, so the shape is still readable."))
			}
			kids = append(kids, layout.Rigid(gap), header("Each type becomes"))
			rows := rtObject
			if s.byKeys {
				rows = rtCount
			}
			for i := 0; i < rows; i++ {
				i := i
				c := redactChoices[i][s.red[i]]
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(unit.Dp(78))
								gtx.Constraints.Max.X = gtx.Constraints.Min.X
								return env.UI.Label(gtx, redactTypeLabels[i], th.Type.Small, p.Muted, false)
							}),
							layout.Flexed(1, dropdown(fmt.Sprintf("r.rt.%d", i), c.label)),
						)
					})
				}))
				if c.custom {
					ed, hint := &s.strCustom, "custom text"
					if i == rtNumber {
						ed, hint = &s.numCustom, "custom number, e.g. 0"
					}
					kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(78), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return env.UI.Input(gtx, ed, hint, true)
						})
					}))
				}
			}
			if s.byKeys {
				kids = append(kids, note("Object/Array apply when a chosen key holds one. Redact inside keeps its keys and length and redacts the values in it by the rows above."))
				kids = append(kids, scope...)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		}
	}
	help := func(gtx layout.Context) layout.Dimensions {
		return env.UI.LabelMax(gtx, "Apply changes this document (undo with "+ui.Key("Z")+"). Copy result copies the changed JSON and leaves the document as it is.", th.Type.Micro, p.Faint, false, 4)
	}
	// Apply and Copy result stay pinned under the form, so they are
	// reachable in a short window without scrolling.
	footer := func(gtx layout.Context) layout.Dimensions {
		ui.Fill(gtx, p.BorderSoft, image.Rect(0, 0, gtx.Constraints.Max.X, 1))
		return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(12), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s.err == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return env.UI.LabelMax(gtx, s.err, th.Type.Small, p.Error, false, 3)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					g := gtx.Dp(6)
					w := (gtx.Constraints.Max.X - g) / 2
					return layout.Flex{Axis: layout.Horizontal, Gap: g}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
							return env.UI.ActionRow(gtx, t.btn("r.apply"), ui.IconCheck, "Apply", "Enter", ui.BtnPrimary)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(ui.ControlH)))
							return env.UI.ActionRow(gtx, t.btn("r.copy"), ui.IconCopy, "Copy result", "", ui.BtnSecondary)
						}),
					)
				}),
			)
		})
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			t.panelList(gtx, env, []layout.Widget{mode, form, help})
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		layout.Rigid(footer),
	)
}
