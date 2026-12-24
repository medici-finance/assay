package board

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	outputIsRe   = regexp.MustCompile("(?i)output\\s+is\\s+`([^`]*)`")
	orMoreRe     = regexp.MustCompile(`(?i)^\s+or\s+more\b`)
	atLeastRe    = regexp.MustCompile("(?i)(?:≥|>=|at least)\\s*`?(\\d+)`?")
	anyCodeRe    = regexp.MustCompile("`[^`]*`")
	exitRe       = regexp.MustCompile(`(?i)\bexit(?:\s+code)?\s*=?\s*(\d+)`)
	onlyExitRe   = regexp.MustCompile(`(?i)^exit(?:\s+code)?\s*=?\s*(\d+)$`)
	unknownRe    = regexp.MustCompile(`(?i)^exit(?:\s+code)?\s*=?\s*(\d+)[*_]*\s*\(\s*could[- ]not[- ]check\s*\)`)
	digitsOnlyRe = regexp.MustCompile(`^\d+$`)
)

// expectation is what an Expect cell asks of a run.
type expectation struct {
	exit     int    // the exit it states, -1 when it states none
	line     string // the one output it must equal
	atLeast  int    // the count it must reach, -1 for none
	claims   []outputClaim
	unread   bool   // an output clause whose literal cannot be read
	invalid  bool   // a number too large to read
	loose    string // an exit named only in prose, so nothing is decided by it
	unknowns []int  // exits that mean could-not-check
}

func (e expectation) decidable() bool {
	return e.exit >= 0 || e.line != "" || e.atLeast >= 0 || len(e.claims) > 0 || e.unread
}

// owed is the exit a run must have.
func (e expectation) owed() int { return max(e.exit, 0) }

func (e expectation) undecided() bool { return e.loose != "" && !e.decidable() }

// unknownExit reads a clause that opens `exit N (could-not-check)`.
func unknownExit(clause string) string {
	m := unknownRe.FindStringSubmatch(strings.TrimLeft(clause, " \t\r\n*_"))
	if m == nil || strings.Trim(m[1], "0") == "" {
		return ""
	}
	return m[1]
}

// statedExit is the exit a cell leads with, or that is a clause of its own, and where.
func statedExit(text string) (digits string, at int) {
	const trim = " \t\r\n*_().,:"
	lead := len(text) - len(strings.TrimLeft(text, trim))
	if m := exitRe.FindStringSubmatchIndex(text[lead:]); m != nil && m[0] == 0 && unknownExit(text[lead:]) == "" {
		return text[lead+m[2] : lead+m[3]], lead
	}
	for _, sp := range clauses(text) {
		clause := text[sp[0]:sp[1]]
		trimmed := strings.Trim(clause, trim)
		if m := onlyExitRe.FindStringSubmatch(trimmed); m != nil {
			return m[1], sp[0] + strings.Index(clause, trimmed)
		}
	}
	return "", -1
}

func withoutOutput(expect string) string { return outputIsRe.ReplaceAllString(expect, " ") }

// looseExits are the exits named in prose that set nothing.
func looseExits(expect string) (out []string) {
	text := anyCodeRe.ReplaceAllString(withoutOutput(expect), " ")
	_, at := statedExit(text)
	skip := map[int]bool{at: true}
	if at >= 0 {
		for _, sp := range clauses(text) {
			clause := text[sp[0]:sp[1]]
			if unknownExit(clause) != "" {
				skip[sp[0]+len(clause)-len(strings.TrimLeft(clause, " \t\r\n*_"))] = true
			}
		}
	}
	for _, m := range exitRe.FindAllStringSubmatchIndex(text, -1) {
		if !skip[m[0]] && strings.Trim(text[m[2]:m[3]], "0") != "" {
			out = append(out, strings.Join(strings.Fields(text[m[0]:m[1]]), " "))
		}
	}
	return out
}

func readExpect(expect string) expectation {
	e := expectation{exit: -1, atLeast: -1}
	number := func(s string) (n int) {
		n, err := strconv.Atoi(s)
		e.invalid = e.invalid || err != nil
		return n
	}
	if m := outputIsRe.FindStringSubmatchIndex(expect); m != nil {
		lit := strings.TrimSpace(expect[m[2]:m[3]])
		if digitsOnlyRe.MatchString(lit) && orMoreRe.MatchString(expect[m[1]:]) {
			e.atLeast = number(lit)
		} else {
			e.line = lit
		}
	}
	rest := withoutOutput(expect)
	text := anyCodeRe.ReplaceAllString(rest, " ")
	if digits, at := statedExit(text); at >= 0 {
		if n, err := strconv.Atoi(digits); err != nil {
			e.invalid = true
		} else {
			e.exit = n
			for _, sp := range clauses(text) {
				if d := unknownExit(text[sp[0]:sp[1]]); d != "" {
					if n, err := strconv.Atoi(d); err == nil {
						e.unknowns = append(e.unknowns, n)
					} else {
						e.invalid = true
					}
				}
			}
		}
	}
	if m := exitRe.FindStringSubmatch(text); e.exit < 0 && m != nil && strings.Trim(m[1], "0") != "" {
		e.loose = strings.Join(strings.Fields(m[0]), " ")
	}
	if m := atLeastRe.FindStringSubmatch(rest); m != nil {
		if n := number(m[1]); !e.invalid {
			e.atLeast = max(e.atLeast, n)
		}
	}
	e.claims, e.unread = outputClaims(expect)
	return e
}

// outputClaim is a literal the output must, or must not, contain.
type outputClaim struct {
	literal string
	absent  bool
}

var (
	containsRe = regexp.MustCompile(`(?i)\b(?:output|stdout|stderr)\s+(?:line\s+)?(?:(?:must|should|will)\s+)?` +
		`(?:(does\s+not|doesn't|do\s+not|not|never)\s+)?contains?\b`)
	notLiterals = strings.Fields("it this that them these those no nothing a an one two each every all only exactly some")
)

func outputClaims(expect string) (claims []outputClaim, unread bool) {
	for _, m := range containsRe.FindAllStringSubmatchIndex(expect, -1) {
		literals := claimLiterals(expect[m[1]:])
		if othersOutput(expect[:m[0]]) || len(literals) == 0 {
			unread = true
			continue
		}
		for _, l := range literals {
			claims = append(claims, outputClaim{l, m[2] >= 0})
		}
	}
	return claims, unread
}

// othersOutput is whether the words before "output contains" make it a negation or another program's output.
func othersOutput(before string) bool {
	words := func(s string) []string { return strings.Fields(strings.ToLower(s)) }
	if w := words(before); len(w) > 0 {
		last := w[len(w)-1]
		if in(last, "its", "their", "whose") || strings.HasSuffix(last, "'s") || strings.HasSuffix(last, "’s") {
			return true
		}
	}
	for _, w := range words(before[strings.LastIndexAny(before, ".;|")+1:]) {
		if strings.Trim(w, ",()*`") == "exits" {
			return true
		}
	}
	for _, w := range words(before[strings.LastIndexAny(before, ".;,:|(")+1:]) {
		if in(strings.Trim(w, "()*`"), "no", "nothing", "neither", "nor", "not", "never", "none") {
			return true
		}
	}
	return false
}

func cutWord(s, w string) (string, bool) {
	if len(s) > len(w) && strings.EqualFold(s[:len(w)], w) && (s[len(w)] == ' ' || s[len(w)] == '\t') {
		return strings.TrimLeft(s[len(w)+1:], " \t"), true
	}
	return s, false
}

// claimLiterals reads the list of literals that follows "contains"; nil when it cannot be read as one.
func claimLiterals(s string) (out []string) {
	s = strings.TrimLeft(s, " \t")
	for _, w := range []string{"both", "the", "literal", "lines", "line"} {
		s, _ = cutWord(s, w)
	}
	for {
		lit, rest, ok := claimLiteral(s)
		if !ok {
			return out
		}
		out = append(out, lit)
		rest = strings.TrimLeft(rest, " \t")
		if _, or := cutWord(rest, "or"); or || strings.HasPrefix(rest, "/") {
			return nil
		}
		after, comma := strings.CutPrefix(rest, ",")
		if comma {
			after = strings.TrimLeft(after, " \t")
		}
		after, and := cutWord(after, "and")
		if !comma && !and {
			return out
		}
		s = after
	}
}

func claimLiteral(s string) (lit, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	open, closer := "", ""
	switch {
	case strings.HasPrefix(s, "`"):
		open = s[:len(s)-len(strings.TrimLeft(s, "`"))]
		closer = open
	case strings.HasPrefix(s, `"`):
		open, closer = `"`, `"`
	case strings.HasPrefix(s, "“"):
		open, closer = "“", "”"
	}
	if open != "" {
		lit, rest, ok = strings.Cut(s[len(open):], closer)
		if n := len(lit); len(open) > 1 && open[0] == '`' && n >= 2 && lit[0] == ' ' && lit[n-1] == ' ' {
			lit = lit[1 : n-1]
		}
		return lit, rest, ok && strings.TrimSpace(lit) != ""
	}
	tok := s
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		tok = s[:i]
	}
	lit = strings.TrimRight(tok, ".;,)")
	if strings.ContainsAny(tok, "`\"“”|") || lit == "" || in(strings.ToLower(lit), notLiterals...) {
		return "", s, false
	}
	rest = s[len(lit):]
	if lit != tok {
		return lit, rest, true
	}
	next := strings.TrimLeft(rest, " \t")
	_, and := cutWord(next, "and")
	_, or := cutWord(next, "or")
	ends := next == "" || next[0] == '(' || next[0] == ';' || strings.HasPrefix(strings.ToLower(next), "<br")
	return lit, rest, ends || and || or
}

// RowExpect is an Expect cell as a tool that reruns one row reads it: a containment clause alone passes nothing.
type RowExpect struct {
	expectation
	nonZero bool // "non-zero" with no number to compare
}

const (
	RowPass      = "pass"
	RowFail      = "fail"
	RowNotRun    = "could-not-run"
	RowUndecided = "undecided"
)

var (
	nonZeroRe      = regexp.MustCompile(`(?i)\bnon[- ]?zero\b`)
	lastNumberRe   = regexp.MustCompile(`(\d+)\D*$`)
	goTestResultRe = regexp.MustCompile(`^--- (?:PASS|FAIL|SKIP): (\S+)$`)
)

func ReadRowExpect(cell string) RowExpect {
	e := readExpect(cell)
	return RowExpect{e, e.exit < 0 && nonZeroRe.MatchString(anyCodeRe.ReplaceAllString(withoutOutput(cell), " "))}
}

func (e RowExpect) decidable() bool {
	return !e.invalid && !e.nonZero && (e.exit >= 0 || e.line != "" || e.atLeast >= 0)
}

// Line is the exact output the cell pins for a run that ended with this exit, or "".
func (e RowExpect) Line(exit int) string {
	if !e.decidable() || e.atLeast >= 0 || exit != e.owed() {
		return ""
	}
	return e.line
}

func (e RowExpect) Judge(ran bool, exit int, output string) string {
	if !ran || exit != e.owed() && slices.Contains(e.unknowns, exit) {
		return RowNotRun
	}
	for _, c := range e.claims {
		if c.absent && strings.Contains(output, c.literal) || !c.absent && !hasClaim(output, c.literal) {
			return RowFail
		}
	}
	if !e.decidable() {
		return RowUndecided
	}
	hasLine := slices.ContainsFunc(strings.Split(output, "\n"), func(l string) bool { return strings.TrimSpace(l) == e.line })
	if exit != e.owed() || e.line != "" && !hasLine {
		return RowFail
	}
	if e.atLeast >= 0 {
		m := lastNumberRe.FindStringSubmatch(LastLine(output))
		if m == nil {
			return RowNotRun
		}
		if n, err := strconv.Atoi(m[1]); err != nil {
			return RowNotRun
		} else if n < e.atLeast {
			return RowFail
		}
	}
	if e.unread {
		return RowUndecided
	}
	return RowPass
}

// LastLine is the last line that is not blank, trimmed.
func LastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndexByte(s, '\n')+1:])
}

// hasClaim finds a literal. A go test result line counts only as a whole line, and for a top-level test only unindented.
func hasClaim(output, literal string) bool {
	m := goTestResultRe.FindStringSubmatch(literal)
	if m == nil {
		return strings.Contains(output, literal)
	}
	return slices.ContainsFunc(strings.Split(output, "\n"), func(line string) bool {
		if strings.Contains(m[1], "/") {
			line = strings.TrimLeft(line, " \t")
		}
		return strings.HasPrefix(line, literal+" (")
	})
}
