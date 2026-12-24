package board

import (
	"regexp"
	"slices"
	"strings"
)

// Evidence is Markdown that people and tools read differently. These are the parts of Markdown that decide whether a line is
// shown at all, or is part of an earlier element; every doubt is answered so that a refused row stays refused.

type htmlKind int

const (
	notHTML htmlKind = iota
	htmlComment
	htmlOther
)

// record is an Evidence section read line by line.
type record struct {
	lines        []string
	live, fenced []bool // shown as text by every reader; inside a code fence or its mark
	html         []htmlKind
	starts       []int // the lines each entry starts on; the first is 0
}

func readRecord(lines []string) *record {
	r := &record{lines: lines, live: liveLines(lines), fenced: make([]bool, len(lines)), starts: []int{0}}
	inside := false
	for i, l := range lines {
		mark := fenceMark(l)
		r.fenced[i] = inside || mark
		inside = inside != mark
		if i > 0 && r.live[i] && entryHeading(l) {
			r.starts = append(r.starts, i)
		}
	}
	r.html = r.htmlKinds()
	return r
}

// upto is the record cut before a line.
func (r *record) upto(at int) *record {
	return &record{lines: r.lines[:at], live: r.live[:at], fenced: r.fenced[:at], html: r.html[:at]}
}

// end is the line after entry e.
func (r *record) end(e int) int {
	if e+1 < len(r.starts) {
		return r.starts[e+1]
	}
	return len(r.lines)
}

func (r *record) last() int { return r.starts[len(r.starts)-1] }

func blank(line string) bool { return strings.Trim(line, " \t\r") == "" }

func entryHeading(line string) bool {
	t := strings.TrimRight(line, "\r")
	return t == "###" || strings.HasPrefix(t, "### ") || strings.HasPrefix(t, "###\t")
}

func fenceMark(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")
}

func letter(c byte) bool       { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func alphanumeric(c byte) bool { return letter(c) || c >= '0' && c <= '9' }

func leading(s string, is func(byte) bool) (n int) {
	for n < len(s) && is(s[n]) {
		n++
	}
	return n
}

// fence reads the run of marks a line starts with, after at most three spaces.
func fence(line string) (mark byte, n int, rest string) {
	indent := leading(line, func(c byte) bool { return c == ' ' })
	if indent > 3 || indent >= len(line) || line[indent] != '`' && line[indent] != '~' {
		return 0, 0, ""
	}
	mark = line[indent]
	n = leading(line[indent:], func(c byte) bool { return c == mark })
	return mark, n, line[indent+n:]
}

// opensFence is whether the line starts a fence by the letter of the Markdown rules.
func opensFence(line string) bool {
	mark, n, rest := fence(line)
	return n >= 3 && (mark == '~' || !strings.Contains(rest, "`"))
}

// htmlBlocks are the HTML that runs to a closing text and not to a blank line.
var htmlBlocks = [][2]string{{"<pre", "</pre>"}, {"<script", "</script>"}, {"<style", "</style>"}, {"<textarea", "</textarea>"},
	{"<!--", "-->"}, {"<?", "?>"}, {"<![cdata[", "]]>"}}

// opensHTML is whether the line starts an HTML block; end is the text it runs to when that is still to come, and closed whether it is here.
func opensHTML(line string) (html bool, end string, closed bool) {
	t := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(t, "<") {
		return false, "", false
	}
	low := strings.ToLower(t)
	for _, b := range htmlBlocks {
		n := len(b[0])
		if !strings.HasPrefix(low, b[0]) || b[1][1] == '/' && n < len(t) && !strings.Contains(" \t>\r", t[n:n+1]) {
			continue
		}
		closed = strings.Contains(low, b[1])
		if strings.Contains(low[n:], b[1]) {
			return true, "", closed
		}
		return true, b[1], closed
	}
	if len(t) > 2 && t[1] == '!' && letter(t[2]) {
		if strings.Contains(t[2:], ">") {
			return true, "", true
		}
		return true, ">", false
	}
	return true, "", false
}

func htmlEndOpened(line string) string { _, end, _ := opensHTML(line); return end }

// liveLines are the lines a lenient and a strict reader both show as text; from the first line they disagree on, none is.
func liveLines(lines []string) []bool {
	live := make([]bool, len(lines))
	var mark byte
	size, end, html := 0, "", false
	for i, l := range lines {
		toggle := fenceMark(l)
		if strings.Contains(l, "\r") {
			return live
		}
		if end != "" || html {
			switch {
			case html && blank(l):
				html = false
			case toggle:
				return live
			case !html && strings.Contains(strings.ToLower(l), end):
				end = ""
			case html:
				if end = htmlEndOpened(l); end != "" {
					html = false
				}
			}
			continue
		}
		m, n, rest := fence(l)
		strict := opensFence(l)
		if size > 0 {
			strict = m == mark && n >= size && strings.Trim(rest, " \t") == ""
		}
		if toggle != strict {
			return live
		}
		if toggle {
			if size > 0 {
				size = 0
			} else {
				mark, size = m, n
			}
			continue
		}
		if size > 0 || blank(l) {
			continue
		}
		if h, e, _ := opensHTML(l); h {
			html, end = e == "", e
			continue
		}
		live[i] = true
	}
	return live
}

func commentEnd(s string) (at, n int) {
	at, n = strings.Index(s, "-->"), 3
	if k := strings.Index(s, "--!>"); k >= 0 && (at < 0 || k < at) {
		return k, 4
	}
	return at, n
}

func (r *record) htmlKinds() []htmlKind {
	kind := make([]htmlKind, len(r.lines))
	end, open, comment := "", false, false
	// after is the kind of a comment line, by what follows the comment's end on it
	after := func(line string, at, n int) htmlKind {
		if strings.TrimSpace(line[at+n:]) != "" {
			return htmlOther
		}
		return htmlComment
	}
	for i, l := range r.lines {
		low := strings.ToLower(l)
		if end != "" {
			kind[i] = htmlOther
			if comment {
				at, n := commentEnd(low)
				if kind[i] = htmlComment; at < 0 {
					continue
				}
				kind[i], comment = after(low, at, n), false
			}
			if strings.Contains(low, end) {
				end = ""
			}
			continue
		}
		if open {
			if open = !blank(l); open {
				kind[i] = htmlOther
				end = htmlEndOpened(l)
				open = end == ""
			}
			continue
		}
		html, e, _ := opensHTML(l)
		if r.fenced[i] || !html {
			continue
		}
		kind[i] = htmlOther
		t := strings.TrimLeft(low, " \t")
		if !strings.HasPrefix(t, "<!--") {
			end, open = e, e == ""
			continue
		}
		at, n := commentEnd(t)
		if at < 0 {
			kind[i], end, comment = htmlComment, "-->", true
			continue
		}
		if kind[i] = after(t, at, n); !strings.Contains(t, "-->") {
			end = "-->"
		}
	}
	return kind
}

func words(s string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(s) {
		set[w] = true
	}
	return set
}

var (
	blockTags = words(`address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt
		fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe legend li link main menu
		menuitem nav noframes ol optgroup option p param section summary table tbody td tfoot th thead title tr track ul`)
	voidTags  = words("area base br col embed hr img input link meta source track wbr")
	rawTags   = words("script style textarea title xmp iframe noembed noframes noscript plaintext svg math")
	inlineTag = words("a b big code em font i nobr s small strike strong tt u del ins details template") // reach past a block
	cellTags  = words("table caption colgroup col tbody thead tfoot tr td th template select object applet marquee")
	verbatim  = words("pre script style textarea")

	tagStartRe   = regexp.MustCompile(`<[A-Za-z!?/]`)
	plainAttrsRe = regexp.MustCompile(`^(?:[ \t]+[A-Za-z_:][A-Za-z0-9_.:-]*(?:="[^"<>]*"|=[A-Za-z0-9_.:/-]+)?)*[ \t]*/?$`)
)

// startsBlock is whether the line starts with a tag that is a block of its own.
func startsBlock(line string) bool {
	t, ok := strings.CutPrefix(line, "<")
	t = strings.TrimPrefix(t, "/")
	n := leading(t, alphanumeric)
	return ok && blockTags[strings.ToLower(t[:n])] && (n == len(t) || strings.Contains(" \t>", t[n:n+1]) || strings.HasPrefix(t[n:], "/>"))
}

func tagName(s string) string {
	name := []byte(s)
	if at := strings.IndexAny(s, " \t\n\f\r/>"); at >= 0 {
		name = name[:at]
	}
	for i, c := range name {
		if c >= 'A' && c <= 'Z' {
			name[i] = c + 'a' - 'A'
		}
	}
	return string(name)
}

func tagLetters(s string) int {
	return leading(s, func(c byte) bool { return alphanumeric(c) || c == '-' })
}

// closes is the name of the closing tag s starts with, or "".
func closes(s string) string {
	if len(s) < 4 || s[1] != '/' || !letter(s[2]) {
		return ""
	}
	n := 2 + tagLetters(s[2:])
	if !strings.HasPrefix(strings.TrimLeft(s[n:], " \t"), ">") {
		return ""
	}
	return tagName(s[2:n])
}

// tag visits each tag that may start on a line, as the browser would name it.
func eachTag(line string, visit func(at int, name string, closing bool)) {
	for p := 0; p+1 < len(line); p++ {
		if line[p] != '<' {
			continue
		}
		if letter(line[p+1]) {
			visit(p, tagName(line[p+1:]), false)
		} else if name := closes(line[p:]); name != "" {
			visit(p, name, true)
		}
	}
}

type tagState int

const (
	outsideTag tagState = iota
	insideTag
	inDouble
	inSingle
	inComment
	inBang
)

// scan follows the browser's reading of tags over one line.
func (st tagState) scan(line string) tagState {
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch st {
		case outsideTag:
			if c != '<' || i+1 >= len(line) {
				continue
			}
			switch n, rest := line[i+1], line[i+1:]; {
			case letter(n) || n == '/' && len(rest) > 1 && letter(rest[1]):
				st = insideTag
			case strings.HasPrefix(rest, "!--"):
				i += 3
				if rest = line[i+1:]; !strings.HasPrefix(rest, ">") && !strings.HasPrefix(rest, "->") {
					st = inComment
				}
			case n == '!' || n == '?' || n == '/':
				st = inBang
			}
		case insideTag:
			switch c {
			case '"':
				st = inDouble
			case '\'':
				st = inSingle
			case '>':
				st = outsideTag
			}
		case inDouble:
			if c == '"' {
				st = insideTag
			}
		case inSingle:
			if c == '\'' {
				st = insideTag
			}
		case inComment:
			at, n := commentEnd(line[i:])
			if at < 0 {
				return st
			}
			st, i = outsideTag, i+at+n-1
		case inBang:
			if c == '>' {
				st = outsideTag
			}
		}
	}
	return st
}

// openTag is whether a tag starts inside an HTML block and is not finished there.
func (r *record) openTag() bool {
	st, in, end, sure := outsideTag, false, "", false
	for i, l := range r.lines {
		closed := false
		html, e, c := opensHTML(l)
		switch {
		case !in:
			if r.fenced[i] || !html {
				continue
			}
			in, end, closed, sure = true, e, c, e != "" || startsBlock(l)
		case end != "":
		case e != "":
			end, sure = e, false
		case startsBlock(l):
			sure = true
		}
		st = st.scan(l)
		switch {
		case closed:
			in = false
		case end != "":
			in = !strings.Contains(strings.ToLower(l), end)
		default:
			in = !blank(l)
		}
		if (!in || !sure) && st != outsideTag {
			return true
		}
	}
	return st != outsideTag
}

// uncontained is the line without the quote and list marks it starts with.
func uncontained(line string) string {
	for {
		t := strings.TrimLeft(line, " \t")
		n := leading(t, func(c byte) bool { return c >= '0' && c <= '9' })
		spaced := func(at int) bool { return at < len(t) && (t[at] == ' ' || t[at] == '\t') }
		switch {
		case strings.HasPrefix(t, ">"):
			line = t[1:]
		case t != "" && strings.Contains("-*+", t[:1]) && spaced(1):
			line = t[2:]
		case n > 0 && n <= 9 && n+1 < len(t) && (t[n] == '.' || t[n] == ')') && spaced(n+1):
			line = t[n+2:]
		default:
			return t
		}
	}
}

// containedDoubt is whether a quote or a list item holds a fence or a tag.
func (r *record) containedDoubt() bool {
	for i, l := range r.lines {
		if t := uncontained(l); t != l && (fenceMark(t) || !r.fenced[i] && tagStartRe.MatchString(l)) {
			return true
		}
	}
	return false
}

func (r *record) containedFence() bool {
	return slices.ContainsFunc(r.lines, func(l string) bool { t := uncontained(l); return t != l && fenceMark(t) })
}

// rawRun is whether the paragraph this line starts is HTML and not text.
func rawRun(line string) bool {
	if startsBlock(line) {
		return true
	}
	t := strings.TrimRight(line, " \t")
	if name := closes(t); name != "" { // whatever the first character is
		return len(t) == strings.IndexByte(t, '>')+1 && !verbatim[name]
	}
	if len(t) < 3 || t[0] != '<' || !letter(t[1]) || t[len(t)-1] != '>' {
		return false
	}
	n := 1 + tagLetters(t[1:])
	return !verbatim[tagName(t[1:n])] && plainAttrsRe.MatchString(t[n:len(t)-1])
}

// unsureOfTags is whether the paragraph has marks that could hide a closing tag.
func unsureOfTags(lines []string) bool {
	for _, l := range lines {
		if blank(l) {
			return false
		}
		if slices.ContainsFunc([]string{"`", "](", "]:", "][", "![", "[^", "$", "|", "~"}, func(m string) bool { return strings.Contains(l, m) }) {
			return true
		}
	}
	return false
}

// openElement is whether any entry leaves an element open or closes one it did not open.
func (r *record) openElement() bool {
	type element struct {
		name string
		run  int
		raw  bool
	}
	st := outsideTag
	for e, lo := range r.starts {
		hi := r.end(e)
		var stack []element
		run, raw, unsure := -1, false, false
		for i := lo; i < hi; i++ {
			l := r.lines[i]
			if blank(l) {
				run = -1
				continue
			}
			if run < 0 || i == lo {
				run, raw, unsure = i, !r.fenced[i] && rawRun(l), unsureOfTags(r.lines[i:hi])
			}
			if r.fenced[i] {
				continue
			}
			from, at, bad := 0, st, false
			eachTag(l, func(p int, name string, closing bool) {
				switch {
				case bad || voidTags[name]:
					return
				case !closing && rawTags[name]:
					bad = true
					return
				case !closing:
					stack = append(stack, element{name, run, raw})
					return
				case unsure || p > 0 && l[p-1] == '\\':
					return
				}
				if at, from = at.scan(l[from:p]), p; at != outsideTag {
					return
				}
				if len(stack) == 0 {
					bad = true
					return
				}
				top := stack[len(stack)-1]
				switch {
				case top.run != run && !(top.raw && raw):
				case top.name != name:
					bad = true
				default:
					stack = stack[:len(stack)-1]
				}
			})
			if st = st.scan(l); bad || e == len(r.starts)-1 && len(stack) > 0 {
				return true
			}
		}
		if len(stack) > 0 {
			return true
		}
	}
	return false
}

// carries is whether an inline element opened in these lines is still open after them.
func (r *record) carries() bool {
	open := map[string]int{}
	for i, l := range r.carryView() {
		if r.fenced[i] {
			continue
		}
		eachTag(l, func(_ int, name string, closing bool) {
			switch {
			case !closing && (inlineTag[name] || rawTags[name]):
				open[name]++
			case closing && open[name] > 0:
				open[name]--
			}
		})
	}
	for _, n := range open {
		if n > 0 {
			return true
		}
	}
	return false
}

const (
	witnessHead     = "| # | Command | Result | Output | Date | Runner |"
	witnessRule     = "|---|---------|--------|--------|------|--------|"
	witnessHeadBase = witnessHead + " Base |"
	witnessRuleBase = witnessRule + "------|"
)

func runnerHead(line string) bool { return line == witnessHead || line == witnessHeadBase }

// carryView is the lines without code, and without the tags in a runner's own table, whose cells cannot hold an element open.
func (r *record) carryView() []string {
	out := slices.Clone(r.lines)
	code := codeMask{}
	inTable, cols := 0, 0
	for i, l := range r.lines {
		if r.fenced[i] || strings.TrimSpace(l) == "" {
			if r.fenced[i] && fenceMark(l) {
				code.fence(l)
			} else if !r.fenced[i] && blank(l) {
				code.para = false
			}
			inTable = 0
			continue
		}
		masked := code.mask(l)
		if r.live[i] {
			out[i] = masked
		}
		if runnerHead(l) && (i == 0 || blank(r.lines[i-1])) && i+1 < len(r.lines) && !r.fenced[i+1] && r.live[i] && r.live[i+1] &&
			r.lines[i+1] == map[string]string{witnessHead: witnessRule, witnessHeadBase: witnessRuleBase}[l] {
			inTable, cols = 1, strings.Count(l, "|")-1
			continue
		}
		if inTable == 1 {
			inTable = 2
			continue
		}
		escapes := false
		eachTag(l, func(_ int, name string, _ bool) { escapes = escapes || cellTags[name] })
		w := (EvidenceRow{Text: l}).witness()
		if inTable == 0 || !r.live[i] || !strings.HasPrefix(l, "|") || bareCR(l) || escapes || w == nil || len(w.cells) < cols {
			inTable = 0
			continue
		}
		b := []byte(out[i])
		eachTag(l, func(p int, name string, _ bool) {
			if inlineTag[name] {
				b[p] = codeByte
			}
		})
		out[i] = string(b)
	}
	return out
}

// doubtful is whether the line at does not surely start an entry of its own; headings up to hi that are not shown count against it.
func (r *record) doubtful(at, lo, hi int) bool {
	if at <= 0 || at >= len(r.lines) || !r.live[at] {
		return true
	}
	for i := max(lo, 1); i < hi; i++ {
		if !r.live[i] && !r.fenced[i] && r.html[i] != htmlComment && entryHeading(r.lines[i]) {
			return true
		}
	}
	above := r.upto(at)
	return above.openTag() || above.containedFence() || above.carries()
}

// runFrom is the last entry heading between two lines, or lo when there is none; ok is false when headings are there but not surely shown.
func runFrom(lines []string, lo, at int) (from int, ok bool) {
	r := readRecord(lines)
	from, inside, found := lo, false, false
	for i := max(lo, 1); i < at; i++ {
		if !r.fenced[i] && r.html[i] != htmlComment && entryHeading(r.lines[i]) {
			inside = true
			if r.live[i] {
				from, found = i, true
			}
		}
	}
	if !inside {
		return lo, true
	}
	return from, found && !r.doubtful(from, lo, at)
}
