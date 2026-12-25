package stacktrace

import (
	"encoding/json"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Reading is everything found in a pasted text.
type Reading struct {
	Traces   []*Trace // in the order of the text, equal ones once
	Lines    int
	Reversed bool   // the newest line was first
	Bare     bool   // only exception names, no stack lines
	Other    string // the language of a trace that is not Java's
}

// read finds the Java stack traces in any text: one error, or a whole log
// with other lines around it. It looks for the lines Java prints and does not
// care what the logger, the container or the terminal put around them.
func read(src string) Reading {
	src = unwrap(clean(src))
	r := Reading{Lines: strings.Count(strings.TrimSpace(src), "\n") + 1}
	if newestFirst(src) {
		ls := strings.Split(src, "\n")
		for i, j := 0, len(ls)-1; i < j; i, j = i+1, j-1 {
			ls[i], ls[j] = ls[j], ls[i]
		}
		src, r.Reversed = strings.Join(ls, "\n"), true
	}
	p := &parser{}
	p.text(src, 0)
	var bare []*Trace
	seen := map[string]*Trace{}
	add := func(to *[]*Trace, t *Trace, k string) {
		if o := seen[k]; o != nil {
			o.Count++
			return
		}
		t.Count = 1
		seen[k] = t
		*to = append(*to, t)
	}
	for i, t := range p.traces {
		t.finish(i == len(p.traces)-1 && !p.after)
		if t.frames() > 0 {
			add(&r.Traces, t, t.key())
		} else if known(t.Top.Class) {
			add(&bare, t, "bare\n"+t.Top.header())
		}
	}
	if len(r.Traces) == 0 {
		r.Other = otherLanguage(src)
		if r.Other == "" && len(bare) > 0 {
			r.Traces, r.Bare = bare, true
		}
	}
	return r
}

var (
	ansi     = regexp.MustCompile(`(?:\x1b|\\+u001[bB]|\\+x1[bB]|\\+033|\^\[|\x{241b})\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	ansiBare = regexp.MustCompile(`\[(?:\d{1,3}(?:;\d{1,3})*)?m`) // the escape character got lost on the way
)

// clean removes terminal colours and evens out line ends.
func clean(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.Contains(s, "\x1b") || strings.Contains(s, "\u241b[") || strings.Contains(s, "^[[") || strings.Contains(s, "u001b[") || strings.Contains(s, "u001B[") || strings.Contains(s, "x1b[") || strings.Contains(s, "x1B[") || strings.Contains(s, `\033[`) {
		s = ansi.ReplaceAllString(s, "")
	}
	if strings.Contains(s, "[0") || strings.Contains(s, "[3") {
		s = ansiBare.ReplaceAllString(s, "")
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if strings.Contains(s, "&lt;init&gt;") || strings.Contains(s, "&#9;at ") || strings.Contains(s, "&#x9;at ") {
		s = html.UnescapeString(s)
	}
	return strings.ReplaceAll(s, "\u00a0", " ")
}

// parser walks the lines and builds traces from what it recognises.
type parser struct {
	traces  []*Trace
	cur     *Trace
	context string // the last ordinary line
	lead    string // the text before a stack that is on one line
	fresh   bool
	near    bool // context is the line right before this one
	after   bool // ordinary text follows the last trace
}

// newestFirst reports whether the lines are upside down, as Grafana lists
// them: a name comes after its stack lines and "... 23 more" before them.
func newestFirst(src string) bool {
	const (
		other = iota
		stack
		name
		more
	)
	lines := strings.Split(src, "\n")
	stripPrefixes(lines)
	up, down, prev := 0, 0, other
	for _, l := range lines[:min(len(lines), 3000)] {
		k := other
		if len(l) > 2000 {
			prev = k
			continue
		}
		if len(framesIn(l)) > 0 {
			k = stack
		} else if t := strings.TrimSpace(l); strings.HasPrefix(t, "... ") && leftOut.MatchString(t) {
			k = more
		} else if h := headerIn(l); h != nil && h.atStart && known(h.class) {
			k = name
		}
		switch {
		case prev == stack && k == more, prev == name && k == stack:
			down++
		case prev == more && k == stack, prev == stack && k == name:
			up++
		}
		prev = k
	}
	return up > down
}

const maxDepth = 5

func (p *parser) text(src string, depth int) {
	if depth < maxDepth {
		if t := strings.TrimSpace(src); len(t) > 1 && (t[0] == '{' || t[0] == '[') && strings.Contains(t, "\n") && json.Valid([]byte(t)) {
			if p.document(t, depth) {
				return
			}
		}
	}
	lines := strings.Split(src, "\n")
	stripPrefixes(lines)
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if n := joinWrapped(lines[i:]); n > 1 {
			l = strings.TrimRight(lines[i], " ")
			for _, m := range lines[i+1 : i+n] {
				l += strings.TrimLeft(m, " \t")
			}
			i += n - 1
		}
		p.line(l, depth, i == len(lines)-1 || strings.TrimSpace(strings.Join(lines[i+1:min(len(lines), i+4)], "")) == "" && len(lines) <= i+4)
	}
}

var (
	container = regexp.MustCompile(`^(?:[\w./-]+\s*\|(?:\s|$)|\[pod/[^\]]*\]\s|\d{4}-\d\d-\d\dT[\d:.]+(?:Z|[+-]\d\d:\d\d) std(?:out|err) [FP](?:\s|$)|>\s)`)
	stamp     = regexp.MustCompile(`^\[?\d{4}-\d\d-\d\d[T ][\d:.,]+(?:Z|[+-]\d\d:?\d\d)?\]?(?:\s|$)`)
	stampedAt = regexp.MustCompile(stamp.String() + `\s*at\s\S+\(`)
)

// stripPrefixes removes what Docker, Kubernetes and the like put before every
// line, so names and messages start where Java started them.
func stripPrefixes(lines []string) {
	stamped := false
	for i, l := range lines {
		if strings.HasPrefix(l, `{"log":`) {
			// Docker's own files: one line of the log in each entry.
			var d struct{ Log, Stream string }
			if json.Unmarshal([]byte(l), &d) == nil && d.Stream != "" {
				l = clean(strings.TrimRight(d.Log, "\n"))
				lines[i] = l
			}
		}
		if n := len(container.FindString(l)); n > 0 {
			l = l[n:]
			lines[i] = l
		}
		stamped = stamped || len(l) > 0 && (l[0] == '[' || l[0] == '2') && stampedAt.MatchString(l)
	}
	if !stamped {
		return
	}
	for i, l := range lines {
		// A log line of the app keeps its own time.
		if n := len(stamp.FindString(l)); n > 0 && !logLine.MatchString(l[n:]) {
			lines[i] = l[n:]
		}
	}
}

var (
	escapedBreak = regexp.MustCompile(`(?:\\+r)?(?:\\+n|\\+u000[aA]|#012)(?:\\+t|\\+u0009|#011|[ \t])*(?:at |Caused by: |Suppressed: |Wrapped by: |\.\.\. \d)`)
	escapedTab   = regexp.MustCompile(`(?:\\+t|\\+u0009|#011)+at `)
)

func (p *parser) line(l string, depth int, last bool) {
	p.near = p.context != "" && p.fresh
	p.fresh = false
	if depth < maxDepth {
		if i := strings.IndexByte(l, '{'); i >= 0 && strings.IndexByte(l[i:], '"') > 0 && headerIn(l[:i]) == nil && p.document(l[i:], depth) {
			return
		}
		if strings.ContainsAny(l, `\#`) {
			if escapedBreak.MatchString(l) {
				p.text(clean(unescape(l)), depth+1)
				return
			}
			l = escapedTab.ReplaceAllString(l, "\tat ")
		}
	}
	p.plain(l, last)
}

// unescape undoes one level of JSON or Java string escaping. Anything that is
// not an escape stays.
func unescape(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "#012", "\n"), "#011", "\t")
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
		case '"', '\\', '/', '\'':
			b.WriteByte(s[i])
		case 'u':
			if i+5 <= len(s) {
				if v, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					b.WriteRune(rune(v))
					i += 4
					continue
				}
			}
			b.WriteString(`\u`)
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// document reads a JSON log entry. It reports false when s is not JSON or
// holds nothing to read, and the caller treats it as plain text.
func (p *parser) document(s string, depth int) bool {
	n, ok := p.value(s, depth)
	found := ok
	// One entry can follow another without a new line.
	for ok {
		rest := s[n:]
		i := strings.IndexByte(rest, '{')
		if i < 0 || strings.Trim(rest[:i], " \t\r\n,") != "" {
			break
		}
		s = rest[i:]
		n, ok = p.value(s, depth)
	}
	return found
}

// value reads the JSON value s starts with and returns its length.
func (p *parser) value(s string, depth int) (int, bool) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return 0, false
	}
	size := int(dec.InputOffset())
	if list, ok := v.([]any); ok && len(list) > 0 {
		if _, ok := list[0].(map[string]any); ok && elements(list) == "" {
			for _, e := range list {
				if b, err := json.Marshal(e); err == nil {
					p.document(string(b), depth+1)
				}
			}
			return size, true
		}
	}
	best, score := "", 0
	walk(v, 0, func(s string) {
		n := 3*strings.Count(s, "at ") + strings.Count(s, "Exception") + strings.Count(s, "Error")
		if n > score && (looksLikeFrame(s) || headerIn(s) != nil) {
			best, score = s, n
		}
	})
	if best == "" {
		// A collector's entry can hold one harmless line of the log.
		if m, ok := v.(map[string]any); ok {
			if c := summary(m); c != "" {
				p.plain(c, false)
				return size, true
			}
		}
		return 0, false
	}
	if !strings.Contains(strings.TrimSpace(best), "\n") && !escapedBreak.MatchString(best) {
		p.line(strings.TrimRight(best, "\n"), depth+1, false)
		return size, true
	}
	if m, ok := v.(map[string]any); ok {
		if c := summary(m); c != "" {
			p.context, p.after = c, true
			p.breakOff()
		}
	}
	p.text(clean(best), depth+1)
	p.after = true // a whole JSON value was not cut off
	return size, true
}

// summary is a JSON log entry as one readable line.
func summary(m map[string]any) string {
	get := func(names ...string) string {
		for _, n := range names {
			if s, ok := m[n].(string); ok && strings.TrimSpace(s) != "" {
				s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
				return s
			}
		}
		return ""
	}
	var out []string
	for _, s := range []string{
		get("@timestamp", "timestamp", "time", "ts", "date"),
		get("level", "severity", "log.level", "levelname", "lvl"),
		get("message", "msg", "log", "body", "line", "textPayload"),
	} {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}

// walk calls f for every text in a JSON value. Traces that are stored as a
// list of lines or of stack trace elements arrive as one text.
func walk(v any, depth int, f func(string)) {
	if depth > 12 {
		return
	}
	switch v := v.(type) {
	case string:
		f(v)
	case []any:
		if s := elements(v); s != "" {
			f(s)
			return
		}
		for _, e := range v {
			walk(e, depth+1, f)
		}
	case map[string]any:
		if s := structured(v, 0); s != "" {
			f(s)
			return
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walk(v[k], depth+1, f)
		}
	}
}

func str(m map[string]any, names ...string) string {
	for _, n := range names {
		switch s := m[n].(type) {
		case string:
			return s
		case json.Number:
			return s.String()
		}
	}
	return ""
}

// elements joins a list of lines, or of {class, method, file, line} objects.
func elements(v []any) string {
	var b strings.Builder
	for _, e := range v {
		switch e := e.(type) {
		case string:
			b.WriteString(e + "\n")
		case map[string]any:
			class, method := str(e, "className", "class", "declaringClass", "module"), str(e, "methodName", "method", "function")
			if class == "" || method == "" {
				return ""
			}
			file, line := str(e, "fileName", "file", "filename"), str(e, "lineNumber", "line", "lineno")
			switch {
			case file == "":
				file = "Unknown Source"
			case line == "-2":
				file = "Native Method"
			case line != "" && line != "-1":
				file += ":" + line
			}
			b.WriteString("\tat " + class + "." + method + "(" + file + ")\n")
		default:
			return ""
		}
	}
	if !looksLikeFrame(b.String()) {
		return ""
	}
	return b.String()
}

// structured prints a throwable that a logger stored as an object.
func structured(m map[string]any, depth int) string {
	for _, k := range []string{"extendedStackTrace", "stackTrace", "stackTraceElements", "stackTraceElementProxyArray", "stack_trace", "stacktrace", "frames", "stack"} {
		list, ok := m[k].([]any)
		if !ok {
			continue
		}
		s := elements(list)
		if s == "" {
			continue
		}
		first, _, _ := strings.Cut(s, "\n")
		if headerIn(first) == nil {
			name := str(m, "name", "className", "class", "exceptionClass", "exception_class", "type", "error.type")
			if name == "" {
				name = "java.lang.Throwable"
			}
			if msg := str(m, "message", "localizedMessage", "exception_message", "value"); msg != "" {
				name += ": " + msg
			}
			s = name + "\n" + s
		}
		if c, ok := m["cause"].(map[string]any); ok && depth < 20 {
			if cs := structured(c, depth+1); cs != "" {
				s += "Caused by: " + cs
			}
		}
		return s
	}
	return ""
}

// Stack lines.

var (
	bareFrame = regexp.MustCompile(`(^|[\s\[,|;"'>])((?:[\w$@.-]*/{1,2})*(?:[\p{L}_$][\w$]*\.)+[\p{L}_$<][\w$<>-]*)\((Native Method|Unknown Source|<generated>|[\w$-]+\.(?:java|kt|scala|groovy)(?::\d+)?)\)`)
	noParens  = regexp.MustCompile(`^(\s*)at\s+((?:[\p{L}_$][\w$]*\.)+[\p{L}_$<][\w$<>-]*)(?::(\d+))?\s*$`)
	inParens  = regexp.MustCompile(`^(?:Native Method|Unknown Source|<\w+>|[^\s:/\\]+\.\w+(?::-?\d+)?|[^\s:/\\.]+:\d+|SourceFile|Unknown)$`)
	className = regexp.MustCompile(`^(?:[\p{L}_$][\p{L}\w$-]*\.)*[\p{L}_$][\p{L}\w$-]*(?:/0x[0-9a-f]+|/\d+)?$`)
	jarInfo   = regexp.MustCompile(`^\s*~?\[([^\]\s]*)\]`)
	jsonField = regexp.MustCompile(`"([\w@.]+)"\s*:\s*"([^"\\]*)"`)
	unread    = regexp.MustCompile(`^\s*at\s+(?:[\w$]+[./])+[\w$<>]+`)
)

type match struct {
	from, to int
	f        Frame
	indent   int
	bare     bool // without "at"
}

func looksLikeFrame(s string) bool {
	if !strings.Contains(s, "(") {
		return false
	}
	for _, l := range strings.Split(s, "\n") {
		if len(framesIn(l)) > 0 || escapedBreak.MatchString(l) {
			return true
		}
	}
	return false
}

func framesIn(l string) []match {
	if strings.IndexByte(l, '(') < 0 {
		return nil
	}
	var out []match
	// "at name(where)": the brackets hold neither spaces nor brackets, except
	// for "Native Method" and "Unknown Source".
	for i := 0; i < len(l); {
		open := strings.IndexByte(l[i:], '(')
		if open < 0 {
			break
		}
		open += i
		end := strings.IndexAny(l[open+1:], "()")
		if end < 0 {
			break
		}
		end += open + 1
		if l[end] == '(' {
			i = end
			continue
		}
		if from := lastAt(l[i:open]); from >= 0 && end-open < 200 {
			from += i
			if f, ok := frame(strings.TrimSpace(l[from+2:open]), l[open+1:end]); ok {
				out = append(out, match{from: from, to: end + 1, f: f, indent: spaceBefore(l, from)})
			}
		}
		i = end + 1
	}
	if len(out) == 0 && (strings.Contains(l, ".java") || strings.Contains(l, ".kt") || strings.Contains(l, ".scala") || strings.Contains(l, ".groovy") || strings.Contains(l, "(Native Method)") || strings.Contains(l, "(Unknown Source)")) {
		// StackTraceElement's own text has no "at". One of them inside a
		// sentence is not a trace.
		ms := bareFrame.FindAllStringSubmatchIndex(l, -1)
		if len(ms) == 1 && (strings.Trim(l[:ms[0][4]], " \t[|>\"'") != "" || strings.Trim(jarInfo.ReplaceAllString(l[ms[0][1]:], ""), " \t],;|\"'") != "") {
			ms = nil
		}
		for _, m := range ms {
			if f, ok := frame(l[m[4]:m[5]], l[m[6]:m[7]]); ok {
				out = append(out, match{from: m[4], to: m[1], f: f, indent: spaceBefore(l, m[4]), bare: true})
			}
		}
	}
	for i := range out {
		if j := jarInfo.FindStringSubmatchIndex(l[out[i].to:]); j != nil {
			out[i].f.jar = l[out[i].to+j[2] : out[i].to+j[3]]
			out[i].to += j[1]
		}
	}
	return out
}

// lastAt finds the last word "at" in s.
func lastAt(s string) int {
	for {
		i := max(strings.LastIndex(s, "at "), strings.LastIndex(s, "at\t"))
		if i <= 0 {
			return i
		}
		if c := s[i-1]; c != '.' && c != '$' && c != '_' && !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') {
			return i
		}
		s = s[:i]
	}
}

// frame takes "java.base/java.lang.Thread.run" and "Thread.java:840" apart.
func frame(name, where string) (Frame, bool) {
	where = strings.TrimSpace(where)
	if !inParens.MatchString(where) {
		return Frame{}, false
	}
	// app//, java.base@17/ and the like. A lambda's class has a slash too.
	head, _, _ := strings.Cut(name, "$$Lambda")
	if i := strings.LastIndexByte(head, '/'); i >= 0 {
		name = name[i+1:]
	}
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return Frame{}, false
	}
	f := Frame{Class: name[:i], Method: name[i+1:], where: where}
	if !className.MatchString(f.Class) || !strings.HasPrefix(f.Method, "<") && strings.ContainsAny(f.Method, "/\\[]{}\"") {
		return Frame{}, false
	}
	if n, line, ok := strings.Cut(where, ":"); ok || strings.Contains(n, ".") {
		f.File = n
		if v, err := strconv.Atoi(line); err == nil && v > 0 {
			f.Line = v
		}
	}
	return f, true
}

// spaceBefore is the width of the white space before i.
func spaceBefore(l string, i int) int {
	n := 0
	for i--; i >= 0; i-- {
		if l[i] == '\t' {
			n += 8
		} else if l[i] == ' ' {
			n++
		} else {
			break
		}
	}
	return n
}

// Exception names.

const fqcn = `((?:[\p{L}_$][\p{L}\w$-]*\.)+[\p{L}_$][\p{L}\w$]*)`

var (
	startHeader = regexp.MustCompile(`^(\s*)(?:Exception in thread "([^"]*)" )?` + fqcn + `(?::(?:\s|$)|\s*$)`)
	linePrefix  = regexp.MustCompile(`^(?:\[?[\w./-]+\]?\s*\|\s?|\[pod/[^\]]*\]\s|[\w-]+(?:\s[\w-]+)?\s+(?:\d{4}-\d\d-\d\dT\S+)\s|>\s)?(?:\[?\d{4}-\d\d-\d\d[T ][\d:.,]+(?:Z|[+-]\d\d:?\d\d)?\]?(?:\s+std(?:out|err) [FP])?\s)?`)
	inLine      = regexp.MustCompile(fqcn + `(:\s|:$|[^\w.$]|$)`)
	related     = regexp.MustCompile(`(Caused by|Suppressed|Wrapped by): (?:\[CIRCULAR REFERENCE: ?)?` + fqcn + `(?::\s?|\s*$|\])`)
	leftOut     = regexp.MustCompile(`(?:\.\.\.|…) ?(\d+) (?:more|(?:common |lines |stack )?(?:frames?|lines?)\b([a-z ]*)(?:\(including (\d+) common frames?\))?)`)
	logLine     = regexp.MustCompile(`^\s*(?:\[?\d{4}[-/]\d\d[-/]\d\d[T ]|\[?\d\d:\d\d:\d\d|\[?(?:TRACE|DEBUG|INFO|WARN|WARNING|ERROR|SEVERE|FATAL)\b|\d\d[-/ ]\w{3}[-/ ]\d{4}|\w{3} \d\d?,? (?:\d{4}|\d\d:)|\d{10,13}[\s,]|\{"|(?:ts|time|timestamp|level|lvl|severity|msg)=)`)
	// unusual is an exception whose name does not say that it is one.
	unusual = regexp.MustCompile(`(?:^|[\s"'\[(])` + fqcn + `: +\S`)
)

type header struct {
	class, message, thread string
	from                   int
	atStart                bool
	indent                 int
}

// known reports whether a class name says that it is an exception.
func known(class string) bool {
	for _, s := range []string{"Exception", "Error", "Throwable", "Failure", "Fault"} {
		if strings.HasSuffix(class, s) {
			return true
		}
	}
	return false
}

func headerIn(l string) *header {
	if strings.IndexByte(l, '.') < 0 {
		return nil
	}
	for _, skip := range []int{0, len(linePrefix.FindString(l))} {
		if m := startHeader.FindStringSubmatchIndex(l[skip:]); m != nil {
			c := l[skip+m[6] : skip+m[7]]
			if strings.HasSuffix(c, "Thread.State") || !upperClass(c) {
				continue
			}
			h := &header{class: c, message: l[skip+m[1]:], from: skip + m[6], atStart: true, indent: spaceBefore(l, skip+m[3])}
			if m[4] >= 0 {
				h.thread = l[skip+m[4] : skip+m[5]]
			}
			return h
		}
	}
	if !strings.Contains(l, "Exception") && !strings.Contains(l, "Error") && !strings.Contains(l, "Throwable") && !strings.Contains(l, "Failure") && !strings.Contains(l, "Fault") {
		return nil
	}
	for i := 0; i < len(l); {
		m := inLine.FindStringSubmatchIndex(l[i:])
		if m == nil {
			return nil
		}
		c := l[i+m[2] : i+m[3]]
		if known(c) && upperClass(c) && (i+m[2] == 0 || !strings.ContainsRune("/\\$@", rune(l[i+m[2]-1]))) {
			h := &header{class: c, from: i + m[2]}
			if l[i+m[4]:i+m[5]] != "" && l[i+m[4]] == ':' {
				h.message = l[i+m[5]:]
			}
			return h
		}
		i += m[3]
	}
	return nil
}

// nameBefore finds the exception in text that stands right before a stack
// line. Java always prints one there, so a name of any kind will do.
func nameBefore(l string) *header {
	ms := unusual.FindAllStringSubmatchIndex(l, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		if m := ms[i]; upperClass(l[m[2]:m[3]]) {
			return &header{class: l[m[2]:m[3]], message: l[m[3]+1:], from: m[2]}
		}
	}
	return nil
}

func upperClass(c string) bool {
	s := simple(c)
	return s != "" && s[0] >= 'A' && s[0] <= 'Z' || s != "" && s[0] >= 0x80
}

// plain handles one line of text without any escaping left in it.
func (p *parser) plain(l string, last bool) {
	ms := framesIn(l)
	if len(ms) > 0 && (ms[0].bare || strings.Contains(l, "⇢")) && p.cur != nil && len(p.cur.last.Frames) == 0 && strings.HasSuffix(p.cur.last.Class, "OnAssemblyException") {
		ms = nil // Reactor's message says where the chain was built
	}
	if len(ms) == 0 {
		if m := noParens.FindStringSubmatch(l); m != nil && p.cur != nil {
			if last && m[3] == "" {
				p.cur.CutEnd = true // half a line
				return
			}
			i := strings.LastIndexByte(m[2], '.')
			f := Frame{Class: m[2][:i], Method: m[2][i+1:], where: "Unknown Source"}
			if m[3] != "" {
				f.File, _, _ = strings.Cut(simple(f.Class), "$")
				f.File += ".java"
				f.Line, _ = strconv.Atoi(m[3])
				f.where = f.place()
			}
			p.frame(f)
			return
		}
		p.words(l, last, false)
		return
	}
	at := 0
	p.lead = ""
	if s := strings.TrimSpace(l[:ms[0].from]); len(ms) > 1 && s != "" {
		p.lead = s // a whole stack on one line, with its log line
	}
	for i, m := range ms {
		if s := l[at:m.from]; strings.Trim(s, " \t,|;") != "" {
			s = strings.TrimRight(s, " \t|")
			// Text before a stack line is a prefix unless it names something.
			if h := nameBefore(s); h != nil && i == 0 && headerIn(s) == nil && !related.MatchString(s) {
				p.start(h, s)
			} else {
				p.words(s, false, i == 0)
			}
		}
		p.frame(m.f)
		at = m.to
	}
	if s := l[at:]; strings.Trim(s, " \t,|;]") != "" {
		p.words(s, last, true)
	}
}

// words handles text without stack lines in it. With only set, text that
// names no exception is dropped: it is a prefix or the end of a field.
func (p *parser) words(l string, last, only bool) {
	type piece struct {
		at int
		do func(rest string)
	}
	var ps []piece
	if !strings.Contains(l, "Caused by: ") && !strings.Contains(l, "Suppressed: ") && !strings.Contains(l, "Wrapped by: ") && !strings.Contains(l, "...") && !strings.Contains(l, "… ") {
		p.sentence(l, last, only)
		return
	}
	for _, m := range related.FindAllStringSubmatchIndex(l, -1) {
		m := m
		if class := l[m[4]:m[5]]; upperClass(class) {
			ps = append(ps, piece{m[0], func(rest string) {
				msg := rest[m[1]-m[0]:]
				if strings.Contains(l[m[0]:m[4]], "[CIRCULAR") {
					msg = strings.TrimSuffix(strings.TrimSpace(msg), "]")
				}
				p.related(l[m[2]:m[3]], &header{class: class, message: msg, indent: spaceBefore(l, m[0])})
			}})
		}
	}
	for _, m := range leftOut.FindAllStringSubmatchIndex(l, -1) {
		m := m
		ps = append(ps, piece{m[0], func(string) {
			n, _ := strconv.Atoi(l[m[2]:m[3]])
			what := l[m[0]:m[1]]
			switch {
			case m[6] >= 0:
				c, _ := strconv.Atoi(l[m[6]:m[7]])
				p.more(c, n-c)
			case strings.Contains(what, "more") || strings.Contains(what, "common"):
				p.more(n, 0)
			default:
				p.more(0, n)
			}
		}})
	}
	if len(ps) > 0 && p.cur == nil && ps[0].at > 0 && strings.HasPrefix(l[ps[0].at:], "... ") {
		ps = nil // "and ... 3 more" in some sentence
	}
	if len(ps) == 0 {
		p.sentence(l, last, only)
		return
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].at < ps[j].at })
	if s := l[:ps[0].at]; strings.TrimSpace(s) != "" {
		p.sentence(s, false, true)
	}
	for i, x := range ps {
		end := len(l)
		if i+1 < len(ps) {
			end = ps[i+1].at
		}
		x.do(l[x.at:end])
	}
}

const (
	maxMessage = 200 // lines
	maxGap     = 40  // ordinary lines between a name and its stack
)

func (p *parser) sentence(l string, last, only bool) {
	if t := p.cur; t != nil && strings.TrimSpace(l) == "Original Stack Trace:" && t.last.parent != nil {
		// Reactor puts the lines of the exception itself inside a
		// suppressed one.
		t.last, t.done, t.gap, t.again = t.last.parent, false, false, true
		return
	}
	log := logLine.MatchString(l)
	h := headerIn(l)
	if h != nil && !known(h.class) && (p.cur != nil && len(p.cur.last.Frames) == 0 && !p.cur.last.sealed) {
		h = nil // "com.acme.Thing: 3" inside a message
	}
	if h != nil && p.cur != nil && !p.cur.last.sealed && len(p.cur.last.Frames) == 0 && !log && h.class != p.cur.last.Class {
		// Another name before any stack line. A name at the start of its
		// line beats one that was only mentioned; otherwise it is part of
		// the message.
		if !(p.cur.last.weak && p.cur.last.parent == nil && h.atStart) {
			h = nil
		}
	}
	if h != nil {
		p.start(h, l)
		return
	}
	if only {
		return
	}
	if t := p.cur; t != nil {
		e := t.last
		switch {
		case len(e.Frames) == 0 && e.more == 0 && !e.sealed && !log && strings.Count(e.Message, "\n") < maxMessage:
			e.Message += "\n" + strings.TrimRight(l, " \t")
			return
		case strings.TrimSpace(l) == "":
			return
		case len(e.Frames) == 0:
			e.sealed = true
		case unread.MatchString(l):
			if last {
				t.CutEnd = true
			} else {
				t.Unread++
			}
			return
		case strings.HasPrefix(strings.TrimSpace(l), "- "), strings.HasPrefix(strings.TrimSpace(l), "*__checkpoint"):
			return // locks in a thread dump
		}
		t.gap = true
		t.age++
	}
	if strings.TrimSpace(l) != "" {
		p.context, p.after, p.fresh = strings.TrimSpace(l), true, true
	}
}

// breakOff ends the current trace: nothing that follows belongs to it.
func (p *parser) breakOff() {
	if p.cur != nil {
		p.cur.done, p.cur.gap, p.cur.last.sealed = true, true, true
	}
}

func (p *parser) start(h *header, l string) {
	p.after = false
	context := p.context
	if !h.atStart {
		context = strings.TrimSpace(l)
		if fs := jsonField.FindAllStringSubmatch(l[:h.from], -1); fs != nil {
			// A JSON entry that is cut off still says when and what.
			m := map[string]any{}
			for _, f := range fs {
				m[f[1]] = f[2]
			}
			if s := summary(m); s != "" {
				context = s
			}
		}
	} else if h.thread != "" {
		context = "Thread " + h.thread
	}
	p.context = ""
	e := &Exception{Class: h.class, Message: h.message, weak: !h.atStart, indent: h.indent}
	if t := p.cur; t != nil && t.frames() == 0 && t.Top.weak && t.Top.Cause == nil && h.atStart && !t.Top.sealed {
		t.Top, t.last = e, e // the log line named it, now it is printed
		return
	}
	p.cur = &Trace{Top: e, last: e, Context: context}
	p.traces = append(p.traces, p.cur)
}

func (p *parser) related(word string, h *header) {
	p.after = false
	e := &Exception{Class: h.class, Message: h.message, indent: h.indent}
	t := p.cur
	if t == nil || t.done && t.gap && t.age > maxGap {
		t = &Trace{Top: &Exception{}, CutStart: true, Context: p.context}
		t.last = t.Top
		p.cur, p.traces = t, append(p.traces, t)
	}
	t.gap, t.done, t.age = false, false, 0
	switch word {
	case "Wrapped by":
		if in := t.last; in.isSuppressed && e.indent > 1 && e.indent >= in.indent {
			up := in.parent
			for i, s := range up.Suppressed {
				if s == in {
					up.Suppressed[i] = e
				}
			}
			e.Cause, e.parent, e.isSuppressed = in, up, true
			in.parent, in.isSuppressed = e, false
			t.last = e
			break
		}
		// Root cause first: this one goes around what came before.
		top := t.Top
		e.Cause, top.parent = top, e
		t.Top, t.last = e, e
	case "Suppressed":
		on := t.last
		for on.parent != nil && on.indent >= e.indent && e.indent > 0 {
			on = on.parent
		}
		if on.isSuppressed && on.indent >= e.indent {
			for on.isSuppressed && on.parent != nil {
				on = on.parent
			}
		}
		e.parent, e.isSuppressed = on, true
		on.Suppressed = append(on.Suppressed, e)
		t.last = e
	default:
		// Of a suppressed exception only if it is as deep as that one.
		on := t.last
		for on.parent != nil && (on.indent > e.indent || on.Cause != nil || on.isSuppressed && on.indent <= max(on.parent.indent, 1)) {
			on = on.parent
		}
		for on.Cause != nil {
			on = on.Cause
		}
		e.parent, on.Cause = on, e
		t.last = e
	}
}

func (p *parser) more(n, dropped int) {
	if p.cur == nil {
		p.headless()
	}
	e := p.cur.last
	if e.more == 0 {
		e.more = n
	}
	e.dropped += max(dropped, 0)
	p.cur.done, p.after = true, false
}

func (p *parser) headless() {
	if p.lead != "" {
		p.context, p.near = p.lead, false
	}
	if h := nameBefore(p.context); h != nil && p.near {
		p.start(h, p.context)
		return
	}
	e := &Exception{}
	p.cur = &Trace{Top: e, last: e, CutStart: true, Context: p.context}
	p.context = ""
	p.traces = append(p.traces, p.cur)
}

func (p *parser) frame(f Frame) {
	t := p.cur
	switch {
	case t == nil,
		len(t.last.Frames) == 0 && t.age > maxGap,
		len(t.last.Frames) > 0 && t.gap && (t.done || bottom(t.last.Frames[len(t.last.Frames)-1])):
		p.headless()
		t = p.cur
	}
	if t.again && len(t.last.Frames) > 0 && t.last.Frames[0].String() == f.String() {
		t.last.Frames = nil // printed once more, now in full
	}
	t.again = false
	t.gap, t.age, p.after = false, 0, false
	t.last.Frames = append(t.last.Frames, f)
}

// unwrap joins the lines a terminal broke at its right edge. Such a text has
// several lines of exactly the longest length, and what follows them never
// looks like a new line of a log.
func unwrap(src string) string {
	lines := strings.Split(src, "\n")
	size := make([]int, len(lines))
	width := 0
	for i, l := range lines {
		size[i] = utf8.RuneCountInString(l)
		width = max(width, size[i])
	}
	if width < 60 || width > 500 {
		return src
	}
	full := map[string]bool{}
	for i, l := range lines[:len(lines)-1] {
		if size[i] != width {
			continue
		}
		if full[l] = true; strings.HasPrefix(strings.TrimSpace(lines[i+1]), "at ") && framesIn(lines[i+1]) != nil || related.MatchString(lines[i+1]) || logLine.MatchString(lines[i+1]) {
			return src
		}
	}
	if len(full) < 2 {
		return src
	}
	var b strings.Builder
	b.Grow(len(src))
	for i, l := range lines {
		b.WriteString(l)
		if size[i] != width && i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// joinWrapped reports how many lines make up the first one, when the terminal
// broke a long stack line or exception name in the middle.
func joinWrapped(ls []string) int {
	l := strings.TrimRight(ls[0], " ")
	if len(l) < 30 || len(ls) < 2 {
		return 1
	}
	if i := strings.LastIndex(l, "at "); i >= 0 && strings.Count(l[i:], "(") <= 1 && !strings.Contains(l[i:], ")") && unreadHead(l[i:]) {
		joined := l
		for n := 1; n < 4 && n < len(ls); n++ {
			next := strings.TrimLeft(ls[n], " \t")
			if strings.HasPrefix(next, "at ") || next == "" || logLine.MatchString(next) {
				return 1
			}
			joined += next
			if len(framesIn(joined)) > 0 {
				return n + 1
			}
		}
		return 1
	}
	if m := related.FindString(l); m != "" && strings.HasSuffix(l, m) && !strings.HasSuffix(m, ":") {
		class := l[strings.LastIndexByte(l, ' ')+1:]
		next := ls[1]
		if !known(class) && next != "" && next[0] != ' ' && next[0] != '\t' {
			if h := headerIn(class + next); h != nil && h.atStart && known(h.class) {
				return 2
			}
		}
	}
	return 1
}

var frameHead = regexp.MustCompile(`^at (?:[\w$.@-]*/{1,2})*[\w$.<>/-]+(?:\([^)]*)?$`)

func unreadHead(s string) bool { return strings.IndexByte(s, '.') > 0 && frameHead.MatchString(s) }

var (
	pythonTrace = regexp.MustCompile(`(?m)Traceback \(most recent call last\)|^\s*File ".+", line \d+`)
	nodeTrace   = regexp.MustCompile(`(?m)^\s*at .*\(?(?:[\w/\\.:-]+\.[cm]?[jt]sx?|node:[\w/]+):\d+:\d+\)?`)
	goTrace     = regexp.MustCompile(`(?m)^goroutine \d+ \[`)
	dotnetTrace = regexp.MustCompile(`(?m)^\s*at [\w.<>` + "`" + `]+\([^)]*\) in .+:line \d+`)
)

// otherLanguage names the language of a trace this reader is not for.
func otherLanguage(s string) string {
	switch {
	case pythonTrace.MatchString(s):
		return "Python"
	case nodeTrace.MatchString(s):
		return "JavaScript"
	case dotnetTrace.MatchString(s):
		return ".NET"
	case goTrace.MatchString(s):
		return "Go"
	}
	return ""
}
