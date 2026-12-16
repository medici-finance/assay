package main

import (
	"regexp"
	"strconv"
	"strings"
)

// expectexit.go — which `exit N` in an Expect cell is the row's required exit
// (#8389).
//
// An Expect cell is an assertion followed by prose, and the prose often names
// exit codes that the PROGRAM UNDER TEST returns: "refuses (exit 5, text begins
// …)", "a deny printed on exit 6 … fails the row". The row's own command is a
// test run that exits 0 when those refusals happen as described. Reading the
// first unquoted `exit N` anywhere in the cell as the required exit made such
// rows fail while the obligation held. So the required exit is read only from:
//
//   - the LEADING clause: the cell begins with it (`exit 1 (the gate refuses)`,
//     `**exit 0**; output …`), after markdown emphasis or an opening parenthesis;
//   - a MARKED clause: a clause of its own, holding nothing but the exit
//     (`…; exit 0`, `… . Exit 1.`), split by the same breaks expectClause uses.
//
// Any other unquoted `exit N` is prose and sets nothing. Text in code spans
// stays a quoted literal, as before (#955). The `exit-in-prose` lint lists every
// non-zero mention this reading leaves out, so a cell that really means "the
// command exits N" is visible and can be re-authored to lead with it.
//
// A cell that names its required exit may also DECLARE the exit its command
// returns when it could not check: a clause that begins `exit N
// (could-not-check)` (`could not check` and any letter case are read the same),
// followed by any prose — `exit 0; exit 4 (could-not-check) when no model is
// logged in`. A run that returns a declared exit is could-not-run, never fail
// and never pass; every other exit that is not the required one still fails.
// Such a clause is never the required exit, even at the head of the cell. The
// declaration is read only where it is unambiguous: in a cell that also names
// its required exit, and for a non-zero code other than that exit. A marker on
// exit 0 or on the required exit declares nothing, because that code decides
// the row; a marker in a cell with no required exit declares nothing either,
// and that cell stays undecided as above.

// expectExitMarkedRe is a clause that is the exit and nothing else.
var expectExitMarkedRe = regexp.MustCompile(`(?i)^exit(?:\s+code)?\s*=?\s*(\d+)$`)

// expectExitTrim is what may surround a leading or marked exit clause.
const expectExitTrim = " \t\r\n*_().,:"

// expectCNCExitRe is a clause that declares a could-not-check exit: it begins
// `exit N (could-not-check)`, the marker directly after the code, and any prose
// may follow.
var expectCNCExitRe = regexp.MustCompile(`(?i)^exit(?:\s+code)?\s*=?\s*(\d+)[*_]*\s*\(\s*could[- ]not[- ]check\s*\)`)

// expectCNCLeadTrim is what may precede a could-not-check clause.
const expectCNCLeadTrim = " \t\r\n*_"

// cncExitClause reports whether text begins with a could-not-check clause for
// a non-zero exit, and returns its digits. A marker on exit 0 is not one: exit
// 0 is the default required exit, so the clause stays what it was before.
func cncExitClause(text string) (digits string, ok bool) {
	m := expectCNCExitRe.FindStringSubmatch(strings.TrimLeft(text, expectCNCLeadTrim))
	if m == nil || strings.TrimLeft(m[1], "0") == "" {
		return "", false
	}
	return m[1], true
}

// declaredCNCExits returns each could-not-check exit text declares, with the
// byte offset of its `exit` in text. A code too large to read sets invalid. A
// declaration naming the required exit is inert: verdict settles that exit
// before it reads these.
func declaredCNCExits(text string) (codes, offsets []int, invalid bool) {
	for _, sp := range expectClauseSpans(text) {
		clause := text[sp[0]:sp[1]]
		digits, ok := cncExitClause(clause)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(digits)
		if err != nil {
			invalid = true
			continue
		}
		codes = append(codes, n)
		offsets = append(offsets, sp[0]+len(clause)-len(strings.TrimLeft(clause, expectCNCLeadTrim)))
	}
	return codes, offsets, invalid
}

// expectClauseSpans splits s at expectClauseBreaks and returns each clause's
// [start, end) byte range in s.
func expectClauseSpans(s string) [][2]int {
	var out [][2]int
	start := 0
	for {
		cut, width := len(s), 0
		for _, brk := range expectClauseBreaks {
			if i := strings.Index(s[start:], brk); i >= 0 && start+i < cut {
				cut, width = start+i, len(brk)
			}
		}
		out = append(out, [2]int{start, cut})
		if width == 0 {
			return out
		}
		start = cut + width
	}
}

// requiredExitMatch finds the exit clause that sets the required exit in text,
// which is the Expect cell with code spans and the `output is` clause already
// blanked out. It returns the digits and the byte offset of the match in text;
// ok is false when the cell carries no leading or marked exit clause.
func requiredExitMatch(text string) (digits string, at int, ok bool) {
	lead := len(text) - len(strings.TrimLeft(text, expectExitTrim))
	if m := expectExitRe.FindStringSubmatchIndex(text[lead:]); m != nil && m[0] == 0 {
		// A cell that begins with a declared could-not-check exit does not
		// require that exit: a run returning it must never pass.
		if _, cnc := cncExitClause(text[lead:]); !cnc {
			return text[lead+m[2] : lead+m[3]], lead, true
		}
	}
	for _, sp := range expectClauseSpans(text) {
		clause := text[sp[0]:sp[1]]
		trimmed := strings.Trim(clause, expectExitTrim)
		if m := expectExitMarkedRe.FindStringSubmatch(trimmed); m != nil {
			return m[1], sp[0] + strings.Index(clause, trimmed), true
		}
	}
	return "", 0, false
}

// expectExitText is the text the exit is read from: the cell without its
// `output is` clause and with every code span blanked (see parseExpect).
func expectExitText(expect string) string {
	rest := expect
	if expectOutputIsRe.MatchString(expect) {
		rest = expectOutputIsRe.ReplaceAllString(expect, " ")
	}
	return expectCodeSpanRe.ReplaceAllString(rest, " ")
}

// exitMentionsInProse returns each unquoted non-zero `exit N` in the Expect
// cell that is not the required exit clause, as written ("exit 5"). These are
// the mentions an earlier reader took as the required exit when one came first.
func exitMentionsInProse(expect string) []string {
	text := expectExitText(expect)
	_, at, ok := requiredExitMatch(text)
	declared := map[int]bool{}
	if ok {
		_, offsets, _ := declaredCNCExits(text)
		for _, off := range offsets {
			declared[off] = true
		}
	}
	var out []string
	for _, m := range expectExitRe.FindAllStringSubmatchIndex(text, -1) {
		if ok && m[0] == at || declared[m[0]] {
			continue
		}
		if strings.TrimLeft(text[m[2]:m[3]], "0") == "" {
			continue // exit 0 is the default: leaving it out loosens nothing
		}
		out = append(out, strings.Join(strings.Fields(text[m[0]:m[1]]), " "))
	}
	return out
}
