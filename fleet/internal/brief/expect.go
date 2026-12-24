package brief

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// expectation is what can be decided by machine from an Expect cell. The exit status is always checked.
type expectation struct {
	exit       int
	line       string // some output line must equal this
	min        int    // the last number on the last output line must be at least this
	hasMin     bool
	claims     []claim
	unreadable bool // it names output text that is not quoted, so no run can settle it
}

type claim struct {
	text   string
	absent bool
}

var (
	outputIs    = regexp.MustCompile("(?i)output\\s+is\\s+`([^`]*)`")
	exitIs      = regexp.MustCompile(`(?i)\bexit(?:\s+code)?\s*=?\s*(\d+)`)
	atLeast     = regexp.MustCompile("(?i)(?:≥|>=|at least)\\s*`?(\\d+)`?")
	lastNumber  = regexp.MustCompile(`(\d+)\D*$`)
	quoted      = regexp.MustCompile("`[^`]*`")
	contains    = regexp.MustCompile(`(?i)\b(?:output|stdout|stderr)\s+(?:line\s+)?(?:(?:must|should|will)\s+)?(?:(does\s+not|doesn't|do\s+not|not|never)\s+)?contains?\b`)
	goTestLine  = regexp.MustCompile(`^--- (?:PASS|FAIL|SKIP): (\S+)$`)
	notALiteral = words("it this that them these those no nothing a an one two each every all only exactly some")
)

func parseExpect(cell string) expectation {
	var e expectation
	rest := cell
	if m := outputIs.FindStringSubmatch(cell); m != nil {
		e.line = strings.TrimSpace(m[1])
		e.unreadable = e.line == ""
		rest = outputIs.ReplaceAllString(cell, " ")
	}
	// A quoted `exit=1` is text the command prints, not the exit status it must have.
	if m := exitIs.FindStringSubmatch(quoted.ReplaceAllString(rest, " ")); m != nil {
		n, err := strconv.Atoi(m[1])
		e.exit, e.unreadable = n, e.unreadable || err != nil
	}
	if m := atLeast.FindStringSubmatch(rest); m != nil {
		n, err := strconv.Atoi(m[1])
		e.min, e.hasMin, e.unreadable = n, true, e.unreadable || err != nil
	}
	for _, m := range contains.FindAllStringSubmatchIndex(cell, -1) {
		texts := claimTexts(cell[m[1]:])
		if len(texts) == 0 || otherSubject(cell[:m[0]]) {
			e.unreadable = true
			continue
		}
		for _, t := range texts {
			e.claims = append(e.claims, claim{t, m[2] >= 0})
		}
	}
	return e
}

// Judge decides a check row from its exit status and complete output. settled is false when the run gives no
// verdict (a number was expected and none was printed, or the expected text cannot be read); that is never a pass.
// The caller must not call it for a command that did not run.
func Judge(expect string, exit int, output []byte) (pass, settled bool, note string) {
	e := parseExpect(expect)
	if exit != e.exit {
		return false, true, fmt.Sprintf("exit %d, expected %d", exit, e.exit)
	}
	if e.line != "" && !hasLine(output, e.line) {
		return false, true, fmt.Sprintf("no output line equals %q", e.line)
	}
	if e.hasMin {
		n, ok := finalNumber(output)
		if !ok {
			return false, false, fmt.Sprintf("a count of at least %d was expected and the output ends without a number", e.min)
		}
		if n < e.min {
			return false, true, fmt.Sprintf("count %d is below %d", n, e.min)
		}
	}
	for _, c := range e.claims {
		if c.absent && bytes.Contains(output, []byte(c.text)) {
			return false, true, fmt.Sprintf("output contains %q, which is forbidden", c.text)
		}
		if !c.absent && !hasText(output, c.text) {
			return false, true, fmt.Sprintf("output does not contain %q", c.text)
		}
	}
	if e.unreadable {
		return false, false, "the expected output text is not quoted, so it cannot be read"
	}
	return true, true, ""
}

func hasLine(out []byte, want string) bool {
	for _, l := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(l) == want {
			return true
		}
	}
	return false
}

func finalNumber(out []byte) (int, bool) {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	m := lastNumber.FindStringSubmatch(strings.TrimSpace(lines[len(lines)-1]))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// hasText is a plain substring test, except that `--- PASS: TestX` must be that test's own result line.
func hasText(out []byte, text string) bool {
	m := goTestLine.FindStringSubmatch(text)
	if m == nil {
		return bytes.Contains(out, []byte(text))
	}
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimRight(l, "\r")
		if strings.Contains(m[1], "/") {
			l = strings.TrimLeft(l, " \t")
		}
		if strings.HasPrefix(l, text+" (") {
			return true
		}
	}
	return false
}

// claimTexts reads the literals after "output contains": quoted or single-word, joined by commas and "and".
// nil means they cannot be read ("or" and "/" offer a choice, which is not a checkable claim).
func claimTexts(s string) []string {
	s = strings.TrimLeft(s, " \t")
	for _, w := range []string{"both", "the", "literal", "lines", "line"} {
		s, _ = cutWord(s, w)
	}
	var out []string
	for {
		text, rest, ok := claimText(s)
		if !ok {
			return out
		}
		out = append(out, text)
		rest = strings.TrimLeft(rest, " \t")
		if _, or := cutWord(rest, "or"); or || strings.HasPrefix(rest, "/") {
			return nil
		}
		comma := strings.HasPrefix(rest, ",")
		if comma {
			rest = strings.TrimLeft(rest[1:], " \t")
		}
		next, and := cutWord(rest, "and")
		if !comma && !and {
			return out
		}
		s = next
	}
}

func cutWord(s, w string) (string, bool) {
	if len(s) > len(w) && strings.EqualFold(s[:len(w)], w) && isSpace(s[len(w)]) {
		return strings.TrimLeft(s[len(w):], " \t"), true
	}
	return s, false
}

func claimText(s string) (text, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if n := ticks(s, 0); n > 0 {
		end := strings.Index(s[n:], s[:n])
		if end < 0 {
			return "", s, false
		}
		text = s[n : n+end]
		if n > 1 && len(text) >= 2 && text[0] == ' ' && text[len(text)-1] == ' ' {
			text = text[1 : len(text)-1]
		}
		return text, s[n+end+n:], strings.TrimSpace(text) != ""
	}
	for _, q := range [][2]string{{`"`, `"`}, {"“", "”"}} {
		if body, found := strings.CutPrefix(s, q[0]); found {
			text, rest, ok = strings.Cut(body, q[1])
			return text, rest, ok && strings.TrimSpace(text) != ""
		}
	}
	tok, after := s, ""
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		tok, after = s[:i], s[i:]
	}
	if strings.ContainsAny(tok, "`\"“”|") {
		return "", s, false
	}
	word := strings.TrimRight(tok, ".;,)")
	if word == "" || notALiteral[strings.ToLower(word)] {
		return "", s, false
	}
	if word != tok {
		return word, tok[len(word):] + after, true
	}
	next := strings.TrimLeft(after, " \t")
	_, and := cutWord(next, "and")
	_, or := cutWord(next, "or")
	if next == "" || and || or || hasAnyPrefix(strings.ToLower(next), "(", ";", "<br") {
		return tok, after, true
	}
	return "", s, false // an unquoted word followed by more prose is prose
}

// otherSubject reports a clause about something else's output ("its output contains") or a negated one.
func otherSubject(before string) bool {
	fields := func(s string) []string { return strings.Fields(strings.ToLower(s)) }
	if w := fields(before); len(w) > 0 {
		last := w[len(w)-1]
		if last == "its" || last == "their" || last == "whose" || strings.HasSuffix(last, "'s") || strings.HasSuffix(last, "’s") {
			return true
		}
	}
	for _, w := range fields(before[strings.LastIndexAny(before, ".;|")+1:]) {
		if strings.Trim(w, ",()*`") == "exits" {
			return true
		}
	}
	for _, w := range fields(before[strings.LastIndexAny(before, ".;,:|(")+1:]) {
		switch strings.Trim(w, "()*`") {
		case "no", "nothing", "neither", "nor", "not", "never", "none":
			return true
		}
	}
	return false
}
