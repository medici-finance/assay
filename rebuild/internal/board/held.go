package board

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// A row that says HELD or could-not-check refuses a PASS until a later run answers it or the line itself routes it onward. A line is
// excused only when it plainly says something else, so each test here leans towards refusing.

var (
	heldWordRe    = regexp.MustCompile(`(?i)\b(HELD|could-not-check)\b`)
	heldCommentRe = regexp.MustCompile(`(?s)<!--(?:>|->|.*?-->)`)

	noCueRe      = regexp.MustCompile(`(?i)\b(?:no|not|zero)[ \t]+$`)
	zeroCueRe    = regexp.MustCompile(`\b0[ \t]+$`)
	countLabelRe = regexp.MustCompile(`(?i)\b(?:summary|totals?|counts?|tally):$`)
	listMarkRe   = regexp.MustCompile(`^(?:[-+*]|\d+[.)])$`)
	countItemRe  = regexp.MustCompile(`(?i)\b\d+[ \t]+(?:pass(?:ed|es)?|fail(?:ed|s|ures?)?|held|could-not-check|checked-clean|checked-failed|unrun|` +
		`skip(?:ped|s)?|rows?|checks?)[,;]$`)
	countRatioRe  = regexp.MustCompile(`(?i)\b(\d+)[ \t]+of[ \t]+(\d+)[ \t]+(?:[a-z]+[ \t]+)?(?:rows?|checks?)[ \t]+(?:pass(?:ed)?|ran|green)[,;]$`)
	cueWordRe     = regexp.MustCompile(`(?i)\b(?:is|are|was|were|has|have|had|with|and|but|otherwise|means)$`)
	reasonAfterRe = regexp.MustCompile(`(?i)^[\s\p{Z}*_,;:.()→–—-]*(?:pending|awaiting|waiting|until|because|blocked|due|for)(?:\b|_)`)
	valueAfterRe  = regexp.MustCompile(`^[\s\p{Z}*_]*:`)
	bareWordRe    = regexp.MustCompile(`(?i)^[^\pL\pN]*(?:held|could-not-check)[^\pL\pN]*$`)

	exitAfterRe   = regexp.MustCompile(`(?i)^[ \t*_]*(?:→|->|=>|=)[ \t*_]*exit(?:[ \t]+code)?[ \t]*\d`)
	exitBeforeRe  = regexp.MustCompile(`(?i)\bexit(?:[ \t]+code)?[ \t]*\d+[ \t]*\([ \t*_]*$`)
	namesRowRe    = regexp.MustCompile(`(?i)\brows?\b|#[ \t]*\d`)
	namesRowNumRe = regexp.MustCompile(`(?i)\b(?:rows?[ \t]*\d+|r\d+)\b`)
	stateLineRe   = regexp.MustCompile(`\b(?:RISK-VALUE|VERIFY):`)
)

const (
	codeByte  = '\x00'
	struckCut = "\x00"
)

// codeMask blanks code spans, line by line, for as long as it is sure where they start and end.
type codeMask struct {
	para    bool   // a paragraph is open whose code spans may run on
	htmlEnd string // the text an open HTML block runs to
}

func (m *codeMask) fence(line string) {
	if !opensFence(line) {
		m.para = true
	}
}

func bareCR(line string) bool { return strings.Contains(strings.TrimSuffix(line, "\r"), "\r") }

func definesLink(line string) bool {
	line = strings.TrimLeft(line, " \t")
	return strings.HasPrefix(line, "[") && strings.Contains(line, "]:")
}

func (m *codeMask) mask(line string) string {
	if m.htmlEnd != "" {
		if at := strings.Index(strings.ToLower(line), m.htmlEnd); at >= 0 {
			at += len(m.htmlEnd)
			m.htmlEnd, m.para = "", true
			m.angles(line, at)
		}
		return line
	}
	m.para = m.para || bareCR(line) || definesLink(line)
	if !strings.ContainsAny(line, "`<]") {
		return line
	}
	if m.para {
		m.angles(line, 0)
		return line
	}
	b, start := []byte(line), 0
	for i := 0; i <= len(line); i++ {
		if i < len(line) && line[i] == '\\' {
			i++
			continue
		}
		if i < len(line) && line[i] != '|' {
			continue
		}
		if stop := maskCode(b, line, start, min(i, len(line))); stop >= 0 {
			m.para = line[stop] != '<' || strings.ContainsAny(line[stop:], "`]")
			m.angles(line, stop)
			break
		}
		start = i + 1
	}
	return string(b)
}

func opensAngle(line string, i int) bool {
	return line[i] == '<' && i+1 < len(line) && (alphanumeric(line[i+1]) || strings.Contains("/!?.#$%&'*+=^_`{|}~-", line[i+1:i+2]))
}

// angles notes the HTML a line opens after from.
func (m *codeMask) angles(line string, from int) {
	low := strings.ToLower(line)
	for i := from; i < len(line); i++ {
		if !opensAngle(line, i) {
			continue
		}
		end := ""
		for _, b := range htmlBlocks {
			n := i + len(b[0])
			if strings.HasPrefix(low[i:], b[0]) && (b[1][1] != '/' || n >= len(line) || strings.Contains(" \t>", line[n:n+1])) {
				end = b[1]
				break
			}
		}
		if end == "" && i+2 < len(line) && line[i+1] == '!' && letter(line[i+2]) {
			end = ">"
		}
		if end == "" {
			m.para = true
			continue
		}
		at := strings.Index(low[i+2:], end)
		if at < 0 {
			m.htmlEnd, m.para = end, true
			return
		}
		m.para = m.para || end != "-->"
		i += 2 + at + len(end) - 1
	}
}

// linkEnd is where the link target or label opened at open ends, or -1 when that is not plain.
func linkEnd(line string, open, hi int) int {
	end := strings.IndexAny(line[open+1:hi], map[byte]string{'(': ")", '[': "]"}[line[open]]+"`<\\\"'(")
	if end >= 0 && (line[open+1+end] == ')' && line[open] == '(' || line[open+1+end] == ']') {
		return open + 1 + end
	}
	return -1
}

// inAddress is whether the text just before at is part of a web or mail address.
func inAddress(line string, at int) bool {
	word := strings.ToLower(line[strings.LastIndexAny(line[:at], " \t\v\f\r\n")+1 : at])
	return slices.ContainsFunc([]string{"://", "www.", "mailto:", "xmpp:"}, func(s string) bool { return strings.Contains(word, s) })
}

// maskCode blanks the code spans of one table cell and returns where it stopped being sure, or -1.
func maskCode(b []byte, line string, lo, hi int) int {
	ticks := func(at int) int { return leading(line[at:hi], func(c byte) bool { return c == '`' }) }
	for i := lo; i < hi; {
		switch c := line[i]; {
		case c == '\\':
			i += 2
			continue
		case c == '<' && opensAngle(line, i), c == '`' && inAddress(line, i):
			return i
		case c == ']' && i+1 < hi && (line[i+1] == '(' || line[i+1] == '['):
			end := linkEnd(line, i+1, hi)
			if end < 0 {
				return i
			}
			i = end + 1
			continue
		case c != '`':
			i++
			continue
		}
		open, n := i, ticks(i)
		end := -1
		for j := i + n; j < hi && end < 0; {
			m := ticks(j)
			if m == n {
				end = j
			}
			j += max(m, 1)
		}
		if end < 0 {
			return open
		}
		if !bareWordRe.MatchString(line[open+n : end]) {
			for k := open; k < end+n; k++ {
				b[k] = codeByte
			}
		}
		i = end + n
	}
	return -1
}

// dropStruck takes the struck text out of a line and its masked form; cuts are where text was taken from the masked one.
func dropStruck(line, masked string) (clean, view string, cuts []int) {
	raw := briefdoc.StrikethroughRe.FindAllStringIndex(line, -1)
	at := 0
	for _, s := range briefdoc.StrikethroughRe.FindAllStringIndex(masked, -1) {
		if slices.ContainsFunc(raw, func(r []int) bool { return r[0] == s[0] && r[1] == s[1] }) {
			clean, view = clean+masked[at:s[0]], view+line[at:s[0]]
			cuts = append(cuts, len(clean))
			at = s[1]
		}
	}
	return clean + masked[at:], view + line[at:], cuts
}

func blankSpans(s string, spans [][2]int) string {
	b := []byte(s)
	for _, r := range spans {
		for k := r[0]; k < min(r[1], len(b)); k++ {
			b[k] = ' '
		}
	}
	return string(b)
}

// negated is whether the words before a refusal say there is none: "no rows held", "3 passed, 0 held".
func negated(clean string, cuts []int, h []int) bool {
	if after := clean[h[1]:]; reasonAfterRe.MatchString(after) || valueAfterRe.MatchString(after) {
		return false
	}
	before, at := "", 0
	for _, c := range cuts {
		if c <= h[0] {
			before, at = before+clean[at:c]+struckCut, c
		}
	}
	before += clean[at:h[0]]
	trim := func(s string) string {
		return strings.TrimRightFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '*' || r == '_' })
	}
	starts := func(s string) bool { return s == "" || listMarkRe.MatchString(s) || countLabelRe.MatchString(s) }
	if cue := noCueRe.FindStringIndex(before); cue != nil {
		s := trim(before[:cue[0]])
		last, _ := utf8.DecodeLastRuneInString(s)
		return starts(s) || cueWordRe.MatchString(s) || strings.ContainsRune(",;.(—–→", last)
	}
	if cue := zeroCueRe.FindStringIndex(before); cue != nil {
		s := trim(before[:cue[0]])
		m := countRatioRe.FindStringSubmatch(s)
		return m != nil && fullCount(m[1:]) || starts(s) || countItemRe.MatchString(s)
	}
	return false
}

func textLine(line string, l evidenceLine) bool {
	return l.key == "" && len(l.aside) == 0 && !strings.Contains(line, "|") && !tableTagRe.MatchString(line)
}

func shouted(word string) bool { return strings.ToLower(word) != word }

// stillWord is whether a refusal word in running text means a row: it is in capitals, or the line names one.
func stillWord(clean string, h []int) bool {
	return shouted(clean[h[0]:h[1]]) || namesRowNumRe.MatchString(clean) || stateLineRe.MatchString(clean)
}

// mapsExit is whether the word names what an exit code means.
func mapsExit(clean string, h []int) bool {
	return !namesRowRe.MatchString(clean) && (exitAfterRe.MatchString(clean[h[1]:]) || exitBeforeRe.MatchString(clean[:h[0]]))
}

// quotedOutput is whether the word stands inside quotes that are surely quotes, as part of longer text.
func quotedOutput(clean string, h []int, row, alone bool) bool {
	if bareCR(clean) || definesLink(clean) {
		return false
	}
	lo, hi := 0, len(clean)
	for i := 0; i < hi; i++ {
		if clean[i] == '\\' {
			i++
		} else if clean[i] == '|' && i < h[0] {
			lo = i + 1
		} else if clean[i] == '|' && i >= h[1] {
			hi = i
		}
	}
	return quotedIn(clean, h, lo, hi) && (row || alone && quotedIn(clean, h, 0, len(clean)))
}

func quotedIn(clean string, h []int, lo, hi int) (inside bool) {
	cell := clean[lo:hi]
	if strings.Contains(cell, `\"`) || strings.ContainsAny(cell, "<&") || strings.Contains(cell, "](") || strings.Count(cell, `"`)%2 != 0 {
		return false
	}
	at := func(i int) byte {
		if i < lo || i >= hi {
			return ' '
		}
		return clean[i]
	}
	space := func(c byte) bool { return strings.IndexByte(" \t\n\v\f\r", c) >= 0 }
	open := -1
	for q := lo; q < hi; q++ {
		if clean[q] != '"' {
			continue
		}
		b, a := at(q-1), at(q+1)
		if b >= 0x80 || a >= 0x80 || space(b) && space(a) || strings.IndexByte("*_", b) >= 0 || strings.IndexByte("*_", a) >= 0 {
			return false
		}
		if open < 0 {
			if alphanumeric(b) {
				return false
			}
			open = q
			continue
		}
		if alphanumeric(a) {
			return false
		}
		if h[0] > open && h[1] <= q {
			inside = !bareWordRe.MatchString(clean[open+1 : q])
		}
		open = -1
	}
	return inside
}

// quotedMessage is whether running text quotes a message that has the word in its middle.
func quotedMessage(clean string, h []int, alone bool) bool {
	if shouted(clean[h[0]:h[1]]) || stateLineRe.MatchString(clean) || !quotedOutput(clean, h, false, alone) {
		return false
	}
	open, end := strings.LastIndexByte(clean[:h[0]], '"'), strings.IndexByte(clean[h[1]:], '"')
	some := func(s string) bool { return leading(s, func(c byte) bool { return !alphanumeric(c) }) < len(s) }
	return open >= 0 && end >= 0 && some(clean[open+1:h[0]]) && some(clean[h[1]:h[1]+end])
}

// quotesNearby marks the lines of a paragraph that has a double quote on another line.
func quotesNearby(lines []string) []bool {
	out := make([]bool, len(lines))
	for i := 0; i < len(lines); i++ {
		j, quoted := i, 0
		for ; j < len(lines) && strings.TrimSpace(lines[j]) != ""; j++ {
			if strings.Contains(lines[j], `"`) {
				quoted++
			}
		}
		for ; i < j; i++ {
			out[i] = quoted > 1 || quoted == 1 && !strings.Contains(lines[i], `"`)
		}
	}
	return out
}

const (
	outputVerbs = `prints?|printed|yields?|yielded|emits?|emitted|outputs?|lists?|listed|renders?|rendered`
	stateDecl   = `(?:Present = "present"|Missing = "missing"|(?:CouldNotCheck|Unavailable) = "could-not-check")`
	lineSpan    = `[1-9][0-9]*(?:-[1-9][0-9]*)?`
	sourceRef   = `[a-zA-Z0-9_./-]+:` + lineSpan + `(?:, *` + lineSpan + `)*`
	stateWord   = `[a-z][a-z-]*`
	codePair    = `[0-9]+ ` + stateWord + `(?: or ` + stateWord + `)?`
)

var (
	passLeadRe   = regexp.MustCompile("(?i)^[\\s\"'“”‘’*_`]*(?:pass(?:ed)?|ok)\\b(?:[ \\t]*:[ \\t]*(?:positive|negative)\\b)?")
	articleRe    = regexp.MustCompile(`(?i)(?:^|[^\pL\pN-])(?:a|an|the|its|their)[ \t]+$`)
	outputWordRe = regexp.MustCompile(`[\pL\pN]+(?:-[\pL\pN]+)*`)
	clauseRe     = regexp.MustCompile(`[;.!?—–]`)
	outputVerbRe = regexp.MustCompile(`(?i)\b(?:` + outputVerbs + `)\b`)
	isVerbRe     = regexp.MustCompile(`^(?:` + outputVerbs + `)$`)

	verbSubjects = []string{"the planted brief", "the product"}
	verbObjects  = words("a an the its and named diagnostic diagnostics lint problem problems")
	outputHeads  = words("section sections banner heading headings label labels mission")
	outputTails  = words("section sections banner heading headings label labels mission with no empty content once twice the a an its and as " +
		"expected correctly in output text lists listing printed shown")

	riskRecordRe     = regexp.MustCompile(`^(?:[-*+] )?RISK-VALUE: DERIVED — ([^@|\r\n]+) @ ` + sourceRef + `(?: and [a-z]+(?: [a-z]+)* @ ` + sourceRef + `)* — `)
	riskExitCodesRe  = regexp.MustCompile(`^exit codes = ([0-9]+(?:, *[0-9]+)+)$`)
	riskPositionalRe = regexp.MustCompile(`^(?:the )?(?:spec|contract) maps (` + stateWord + `(?:/` + stateWord + `)+) respectively\b`)
	riskNumberedRe   = regexp.MustCompile(`^(?:the )?(?:brief's |spec's |contract's )?(?:exit-code )?table: (` + codePair + `(?:, ` + codePair + `)+)(?:[.;]|$)`)
	riskStatesRe     = regexp.MustCompile(`^settled states = "` + stateWord + `"(?:, "` + stateWord + `")+$`)
	riskStateListRe  = regexp.MustCompile(`\b` + stateWord + `(?:, ` + stateWord + `)* or ` + stateWord + ` states stay presented\b`)
	riskLiteralRe    = regexp.MustCompile(`^` + stateDecl + `(?:(?:, | and )` + stateDecl + `)*$`)
	riskMeaningRe    = regexp.MustCompile(`(?i)\bmissing and could-not-check cannot release assessment\b|\ba timeout maps to could-not-check, never to permitted\b|` +
		`\bretirement may remain held separately\b|\bcomplete/retirement-held (?:must|to) stay distinct from complete\b`)
)

// observedOutput is whether a passed row tells of output that has "could-not-check" in its heading.
func observedOutput(line, clean string, l evidenceLine, h []int) bool {
	if l.key == "" || !strings.EqualFold(clean[h[0]:h[1]], "could-not-check") || holdWordRe.MatchString(line) {
		return false
	}
	at := slices.IndexFunc(l.observed, func(s [2]int) bool { return h[0] >= s[0] && h[1] <= s[1] })
	if at < 0 {
		return false
	}
	s := l.observed[at]
	before, after := clean[s[0]:h[0]], clean[h[1]:s[1]]
	lead := passLeadRe.FindStringIndex(line[s[0]:s[1]])
	if lead == nil || !articleRe.MatchString(before) || reasonAfterRe.MatchString(after) {
		return false
	}
	said := outputWordRe.FindAllString(strings.ToLower(line[s[0]+lead[1]:h[0]]), -1)
	verb := slices.IndexFunc(said, isVerbRe.MatchString)
	if verb < 0 || !in(strings.Join(said[:verb], " "), verbSubjects...) || slices.ContainsFunc(said[verb+1:], func(w string) bool { return !verbObjects[w] }) {
		return false
	}
	if c := clauseRe.FindAllStringIndex(before, -1); len(c) > 0 {
		before = before[c[len(c)-1][1]:]
	}
	tail := outputWordRe.FindAllString(strings.ToLower(after), -1)
	return outputVerbRe.MatchString(before) && len(tail) > 0 && outputHeads[tail[0]] &&
		!slices.ContainsFunc(tail, func(w string) bool { return !outputTails[w] })
}

// definesValue is whether a risk record uses the word as the name or meaning of a value.
func definesValue(clean string, h []int) bool {
	m := riskRecordRe.FindStringSubmatchIndex(clean)
	if m == nil {
		return false
	}
	declared, meaning := clean[m[2]:m[3]], clean[m[1]:]
	if h[1] <= m[3] {
		return riskLiteralRe.MatchString(declared)
	}
	if h[0] < m[1] || namesRowRe.MatchString(meaning) {
		return false
	}
	start, end := h[0]-m[1], h[1]-m[1]
	in := func(re *regexp.Regexp) bool {
		return slices.ContainsFunc(re.FindAllStringIndex(meaning, -1), func(s []int) bool { return s[0] <= start && end <= s[1] })
	}
	if codes := riskExitCodesRe.FindStringSubmatch(declared); codes != nil && meansExit(strings.Split(codes[1], ","), meaning, start, end) {
		return true
	}
	return in(riskMeaningRe) || riskStatesRe.MatchString(declared) && in(riskStateListRe)
}

func meansExit(codes []string, meaning string, start, end int) bool {
	if m := riskPositionalRe.FindStringSubmatchIndex(meaning); m != nil {
		return m[2] <= start && end <= m[3] && strings.Count(meaning[m[2]:m[3]], "/")+1 == len(codes)
	}
	m := riskNumberedRe.FindStringSubmatchIndex(meaning)
	if m == nil || start < m[2] || end > m[3] {
		return false
	}
	pairs := strings.Split(meaning[m[2]:m[3]], ", ")
	for i, pair := range pairs {
		if code, _, _ := strings.Cut(pair, " "); len(pairs) != len(codes) || code != strings.TrimSpace(codes[i]) {
			return false
		}
	}
	return true
}

// joinedLines finds the refusal words that only appear once comments are taken out, by the lines they span. ok is false when taking
// comments out keeps making new ones.
func joinedLines(evidence string) (joined map[int]bool, ok bool) {
	text, from := evidence, make([]int, len(evidence))
	for i := range from {
		from[i] = i
	}
	for n := 0; n < 8 && heldCommentRe.MatchString(text); n++ {
		next, src, at := "", []int(nil), 0
		for _, m := range append(heldCommentRe.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
			next, src = next+text[at:m[0]], append(src, from[at:m[0]]...)
			at = m[1]
		}
		text, from = next, src
	}
	if heldCommentRe.MatchString(text) {
		return nil, false
	}
	joined = map[int]bool{}
	for _, m := range heldWordRe.FindAllStringIndex(text, -1) {
		first, last := from[m[0]], from[m[1]-1]
		if last-first == m[1]-1-m[0] {
			continue
		}
		for l := strings.Count(evidence[:first], "\n"); l <= strings.Count(evidence[:last], "\n"); l++ {
			joined[l] = true
		}
	}
	return joined, true
}

// runnerLines marks the lines a runner wrote; when comments make that unclear, every line.
func runnerLines(evidence string) []bool {
	marks := make([]bool, strings.Count(evidence, "\n")+1)
	stripped, _ := stripComments(evidence)
	spans, ok := strippedSpans(evidence)
	if again, _ := stripComments(stripped); !ok || again != stripped {
		for i := range marks {
			marks[i] = true
		}
		return marks
	}
	for k, row := range strings.Split(stripped, "\n") {
		for i := spans[k][0]; i <= spans[k][1]; i++ {
			marks[i] = (EvidenceRow{Text: row}).witness() != nil
		}
	}
	return marks
}

// strippedSpans gives, for each line left once comments are out, the lines of the original it came from.
func strippedSpans(evidence string) (spans [][2]int, ok bool) {
	if _, open := stripComments(evidence); open >= 0 {
		return nil, false
	}
	line, first, at := 0, 0, 0
	for _, m := range append(commentRe.FindAllStringIndex(evidence, -1), []int{len(evidence), len(evidence)}) {
		for range strings.Count(evidence[at:m[0]], "\n") {
			spans = append(spans, [2]int{first, line})
			line++
			first = line
		}
		line += strings.Count(evidence[m[0]:m[1]], "\n")
		at = m[1]
	}
	return append(spans, [2]int{first, line}), true
}

// refusal is a line that holds a PASS back; the line counts from 1, or is 0 when the whole section does.
type refusal struct {
	line int
	text string
}

func (v *View) refusals(evidence string, latestRun bool) []refusal {
	live, _ := v.refusalsIn(evidence, latestRun, !latestRun)
	return live
}

// refusalsIn finds the refused lines that still stand, and those a plain later PASS has turned into history. latestRun reads only for
// what the latest run credits, and excuses quoted output; quoted excuses quoted messages in running text.
func (v *View) refusalsIn(evidence string, latestRun, quoted bool) (live, past []refusal) {
	joined, ok := joinedLines(evidence)
	if !ok {
		return []refusal{{text: "HTML comments that still change after repeated stripping"}}, nil
	}
	scope, lines := v.heldScope(evidence, latestRun), strings.Split(evidence, "\n")
	near, written := quotesNearby(lines), []bool(nil)
	if latestRun {
		written = runnerLines(evidence)
	}
	var code codeMask
	var hits []int
	var texts []string
	fenced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fenceMark(line) {
			fenced = !fenced
			code.fence(line)
			continue
		}
		if fenced {
			continue
		}
		if trimmed == "" {
			code.para = code.para && !blank(line)
			continue
		}
		masked, l := code.mask(line), scope.lines[i]
		if strings.HasPrefix(trimmed, ">") || l.skip {
			continue
		}
		if joined[i] {
			hits, texts = append(hits, i), append(texts, trimmed)
			continue
		}
		_, whole, _ := dropStruck(line, masked)
		line = blankSpans(line, l.aside)
		clean, view, cuts := dropStruck(line, blankSpans(masked, l.aside))
		if slices.ContainsFunc(heldWordRe.FindAllStringIndex(clean, -1), func(h []int) bool {
			text, asIs := textLine(line, l), cuts == nil
			after := func(re *regexp.Regexp) bool {
				return slices.ContainsFunc(re.FindAllStringIndex(view, -1), func(m []int) bool { return m[0] >= h[0] })
			}
			switch {
			case asIs && l.key == "" && len(l.aside) == 0 && definesValue(clean, h),
				negated(clean, cuts, h),
				text && !stillWord(clean, h),
				l.prose && mapsExit(clean, h),
				asIs && observedOutput(line, clean, l, h),
				latestRun && asIs && !written[i] && quotedOutput(clean, h, l.key != "", !near[i]),
				quoted && !latestRun && asIs && text && quotedMessage(clean, h, !near[i]),
				after(routedRe) && after(routeTargetRe):
				return false
			}
			return true
		}) {
			hits, texts = append(hits, i), append(texts, strings.TrimSpace(whole))
		}
	}
	answered := scope.answers(hits)
	for k, i := range hits {
		switch r := (refusal{i + 1, texts[k]}); {
		case answered && i < scope.from:
		case i < scope.pass:
			past = append(past, r)
		default:
			live = append(live, r)
		}
	}
	return live, past
}

func protectedTable(evidence string) bool {
	text, _ := stripComments(evidence)
	return slices.ContainsFunc([]string{verificationTable, "Acceptance-Transition:", "Re-Baseline:"},
		func(mark string) bool { return len(markedLines(text, mark)) > 0 })
}

func protectedRun(evidence string) bool {
	text, _ := stripComments(evidence)
	return len(verdictWords(strings.Split(text, "\n"))) > 0
}
