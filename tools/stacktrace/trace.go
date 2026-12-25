package stacktrace

import (
	"strconv"
	"strings"
)

// Frame is one "at …" line.
type Frame struct {
	Class  string // full name, without the module
	Method string
	File   string // "BookingService.java", or "" when unknown
	Line   int    // 0 when unknown
	where  string // what stood in the brackets, for copying it back
	jar    string // "[classes/:na]" and the like, when the logger adds it
}

func (f Frame) String() string { return f.Class + "." + f.Method + "(" + f.where + ")" }

// pkg is the package of the class, "" for the default package.
func (f Frame) pkg() string {
	if i := strings.LastIndexByte(f.Class, '.'); i >= 0 {
		return f.Class[:i]
	}
	return ""
}

// place is the "BookingService.java:142" an IDE can jump to.
func (f Frame) place() string {
	switch {
	case f.File == "":
		return ""
	case f.Line == 0:
		return f.File
	}
	return f.File + ":" + strconv.Itoa(f.Line)
}

// Exception is one exception of a trace, with what caused it.
type Exception struct {
	Class      string
	Message    string
	brief      string // Message without the cause's text in it
	Frames     []Frame
	Cause      *Exception
	Suppressed []*Exception

	more    int // "... 23 more": lines shared with the exception around it
	dropped int // lines the logger says it left out

	parent       *Exception
	isSuppressed bool
	indent       int
	weak         bool // the name was found inside a line, not at its start
	sealed       bool // the message has ended
	missing      int  // shared lines that are nowhere in the text
	full         []Frame
}

// Trace is one printed stack trace.
type Trace struct {
	Top     *Exception
	Context string // the log line it belongs to
	Count   int    // how often the same trace is in the text

	CutStart bool // no exception name before the first line
	CutEnd   bool // the text ends in the middle
	Unread   int  // lines that look like stack lines but are not
	Dropped  int  // lines the logger left out

	last  *Exception // where the next line goes
	gap   bool       // other text since the last stack line
	age   int        // lines of other text since the header
	again bool       // the same lines are about to be printed again
	done  bool       // the last exception ended with its own last line
}

// Root is the deepest cause.
func (t *Trace) Root() *Exception {
	e := t.Top
	for e.Cause != nil {
		e = e.Cause
	}
	return e
}

func (t *Trace) each(f func(*Exception)) {
	var walk func(e *Exception)
	walk = func(e *Exception) {
		for ; e != nil; e = e.Cause {
			f(e)
			for _, s := range e.Suppressed {
				walk(s)
			}
		}
	}
	walk(t.Top)
}

func (t *Trace) frames() int {
	n := 0
	t.each(func(e *Exception) { n += len(e.Frames) })
	return n
}

// finish resolves "... 23 more" and finds out what is missing.
func (t *Trace) finish(textEnd bool) {
	t.each(func(e *Exception) {
		e.Message = strings.TrimSpace(e.Message)
		if e.Message == "null" {
			e.Message = "" // some loggers print that
		}
		t.Dropped += e.dropped
		e.full = e.Frames
		p := e.parent
		if p == nil {
			return
		}
		if e.more == 0 && e.dropped == 0 {
			return
		}
		if e.more > len(p.full) || p.dropped > 0 || p.missing > 0 {
			e.missing = e.more
			return
		}
		e.full = append(e.Frames[:len(e.Frames):len(e.Frames)], p.full[len(p.full)-e.more:]...)
	})
	t.each(func(e *Exception) { e.brief = withoutCause(e) })
	// Only the last trace of a text can be cut by the end of the text.
	if l := t.last; textEnd && !t.CutEnd && !t.gap && l != nil && l.more == 0 && l.dropped == 0 && len(l.Frames) > 0 && len(l.Frames) < 1000 {
		t.CutEnd = !bottom(l.Frames[len(l.Frames)-1]) && l.parent != nil && commonTail(l.Frames, l.parent.full) == 0
	}
}

// withoutCause removes the cause's text that a wrapper repeats in its own
// message: new X(cause) and Spring's "; nested exception is …".
func withoutCause(e *Exception) string {
	if e.Cause == nil || e.Cause.Class == "" {
		return e.Message
	}
	c, m := e.Cause.Class, e.Message
	if e.Cause.Message != "" {
		c += ": " + strings.TrimSpace(e.Cause.Message)
	}
	if m == c {
		return ""
	}
	if s, ok := strings.CutSuffix(m, "; nested exception is "+c); ok {
		return s
	}
	return m
}

// bottom reports whether a thread's stack can end with f.
func bottom(f Frame) bool {
	if f.Method == "main" {
		return true
	}
	return strings.HasPrefix(f.Method, "run") && (strings.Contains(f.Class, "Thread") || strings.Contains(f.Class, "Worker"))
}

func commonTail(a, b []Frame) int {
	n := 0
	for n < len(a) && n < len(b) {
		x, y := a[len(a)-1-n], b[len(b)-1-n]
		if x.Class != y.Class || x.Method != y.Method || x.where != y.where {
			break
		}
		n++
	}
	return n
}

// Part is one exception as the reader shows it: the root cause with its whole
// stack, everything around it with only the lines that are not above already.
type Part struct {
	Label  string
	Ex     *Exception
	Frames []Frame
	Shared int // further lines, already shown above
}

// Parts lists the exceptions, root cause first.
func (t *Trace) Parts() []Part {
	var chain []*Exception
	for e := t.Top; e != nil; e = e.Cause {
		chain = append(chain, e)
	}
	var out []Part
	for i := len(chain) - 1; i >= 0; i-- {
		e := chain[i]
		p := Part{Label: "Wrapped by", Ex: e, Frames: e.full}
		if i == len(chain)-1 {
			p.Label = "Root cause"
			switch {
			case t.CutEnd && !e.isSuppressed && t.last == e:
				p.Label = "Deepest cause in this text"
			case len(chain) == 1:
				p.Label = "" // there is only this one
			}
		} else {
			c := chain[i+1]
			p.Shared = c.more
			if c.missing > 0 {
				p.Shared = 0
			} else if p.Shared == 0 {
				p.Shared = commonTail(c.full, e.full)
			}
			p.Frames = e.full[:len(e.full)-min(p.Shared, len(e.full))]
		}
		out = append(out, p)
		out = appendSuppressed(out, e)
	}
	return out
}

func appendSuppressed(out []Part, e *Exception) []Part {
	for _, s := range e.Suppressed {
		label := "Suppressed"
		for ; s != nil; s = s.Cause {
			out = append(out, Part{Label: label, Ex: s, Frames: s.Frames, Shared: s.more - s.missing})
			out = appendSuppressed(out, s)
			label = "Cause of the suppressed exception"
		}
	}
	return out
}

func (e *Exception) title() string {
	if e.Class == "" {
		return "Unknown exception"
	}
	return simple(e.Class)
}

func simple(class string) string { return class[strings.LastIndexByte(class, '.')+1:] }

// key is equal for traces that differ only in their messages.
func (t *Trace) key() string {
	var b strings.Builder
	t.each(func(e *Exception) {
		b.WriteString(e.Class)
		b.WriteByte('\n')
		for _, f := range e.Frames {
			b.WriteString(f.String())
			b.WriteByte('\n')
		}
	})
	return b.String()
}

// Text prints the trace the way Java does, without anything a logger or a
// terminal added.
func (t *Trace) Text() string {
	var b strings.Builder
	var walk func(e *Exception, label, tab string)
	walk = func(e *Exception, label, tab string) {
		b.WriteString(tab + label + e.header() + "\n")
		for _, f := range e.Frames {
			b.WriteString(tab + "\tat " + f.String() + "\n")
		}
		if e.dropped > 0 {
			b.WriteString(tab + "\t... " + strconv.Itoa(e.dropped) + " lines left out by the logger\n")
		}
		if e.more > 0 {
			b.WriteString(tab + "\t... " + strconv.Itoa(e.more) + " more\n")
		}
		for _, s := range e.Suppressed {
			walk(s, "Suppressed: ", tab+"\t")
		}
		if e.Cause != nil {
			walk(e.Cause, "Caused by: ", tab)
		}
	}
	walk(t.Top, "", "")
	return b.String()
}

func (e *Exception) header() string {
	if e.Class == "" {
		return "(the start of the trace is missing)"
	}
	if e.Message == "" {
		return e.Class
	}
	return e.Class + ": " + e.Message
}

// Short is for a chat or a ticket: the root cause first and only the lines
// that are the reader's own code.
func (t *Trace) Short(own func(Frame) bool) string {
	var b strings.Builder
	for i, p := range t.Parts() {
		if p.Ex.isSuppressed || strings.HasPrefix(p.Label, "Cause of") {
			continue
		}
		if i > 0 {
			b.WriteString("Wrapped by: ")
		}
		b.WriteString(p.Ex.header() + "\n")
		skipped := 0
		flush := func() {
			if skipped > 0 {
				b.WriteString("\t... " + plural(skipped, "library line") + "\n")
			}
			skipped = 0
		}
		blocks, reps := cycles(p.Frames)
		for n, bl := range blocks {
			for j, f := range bl {
				// The very first line is where it was thrown.
				if own(f) || (i == 0 && n == 0 && j == 0) {
					flush()
					b.WriteString("\tat " + f.String() + "\n")
				} else {
					skipped += reps[n]
				}
			}
			if reps[n] > 1 {
				flush()
				b.WriteString("\t... the same " + plural(len(bl), "line") + " " + strconv.Itoa(reps[n]-1) + " more times\n")
			}
		}
		flush()
	}
	return b.String()
}

// cycles splits frames where a block repeats, as a StackOverflowError does:
// each block is to be shown once, reps says how often it is there.
func cycles(fs []Frame) (blocks [][]Frame, reps []int) {
	same := func(a, b Frame) bool { return a.Class == b.Class && a.Method == b.Method && a.where == b.where }
	start := 0
	for i := 0; i < len(fs); {
		found := false
		for p := 1; p <= 12 && i+3*p <= len(fs); p++ {
			n := i + p
			for n < len(fs) && same(fs[n], fs[n-p]) {
				n++
			}
			if r := (n - i) / p; r >= 3 {
				if start < i {
					blocks, reps = append(blocks, fs[start:i]), append(reps, 1)
				}
				blocks, reps = append(blocks, fs[i:i+p]), append(reps, r)
				i += r * p
				start, found = i, true
				break
			}
		}
		if !found {
			i++
		}
	}
	if start < len(fs) {
		blocks, reps = append(blocks, fs[start:]), append(reps, 1)
	}
	return blocks, reps
}

func plural(n int, s string) string {
	if n != 1 {
		s += "s"
	}
	return strconv.Itoa(n) + " " + s
}
