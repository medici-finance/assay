package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// expect.go — judge a probed command against the row's own Expect cell, the way the
// statusgen witness does (statusgen/verifyrun.go parseExpect / verdict). statusgen is a
// separate module, so the reader is mirrored here and held to the same vectors in
// expect_test.go. Before #1953 the probe read any non-zero exit as a changed result, so a row
// whose Expect IS `exit 1` was refused as behaviour-changed while it still passed.
//
// One deliberate difference: statusgen passes a row whose Expect names no checkable
// constraint on its exit status alone (and says so in its run log). Here that run is
// judgeUndecided, never judgePass, because a pass is the proof a re-baseline rests on. An
// Expect that says the exit is "non-zero" without naming a number is undecided too: it has no number to
// compare, and defaulting to 0 would pass the very run the row forbids.

// judgement is the three-state result of one probed row.
type judgement string

const (
	judgePass        judgement = "pass"
	judgeFail        judgement = "fail"
	judgeCouldNotRun judgement = "could-not-run"
	// judgeUndecided — the command ran but its Expect names nothing the reader can check.
	judgeUndecided judgement = "undecided"
)

// expectSpec is the machine-decidable part of an Expect cell: the process exit (default 0),
// an "output is" line, and a "≥ N" floor on the last output line's trailing integer.
type expectSpec struct {
	exitCode int
	invalid  bool // a named numeric constraint overflowed; never proof
	exitFrom bool // the Expect named the exit explicitly
	nonZero  bool // the Expect says the exit is non-zero, which names no number to check
	wantLine string
	minCount int
	minSet   bool
	// claims / claimsUnreadable: the output-containment clauses (expectcontains.go, #7389).
	claims           []outputClaim
	claimsUnreadable bool
	// cncExits: the exits the Expect declares its command returns when it could not check
	// (`exit 0; exit 4 (could-not-check) when …`, statusgen expectexit.go). A probe that
	// returns one is could-not-run, never a changed result.
	cncExits []int
}

// decidable reports whether the Expect names a constraint the judge can check (statusgen's
// decidable), and does not leave the exit open as "non-zero". A containment clause does not
// make a row decidable here: it only adds a way to fail, so #7389 turns no undecided probe
// into a pass, and a re-baseline never rests on a reading this change introduced.
func (e expectSpec) decidable() bool {
	return !e.invalid && !e.nonZero && (e.exitFrom || e.wantLine != "" || e.minSet)
}

var (
	expectOutputIsRe = regexp.MustCompile("(?i)output\\s+is\\s+`([^`]*)`")
	expectOrMoreRe   = regexp.MustCompile(`(?i)^\s+or\s+more\b`)
	bareCountRe      = regexp.MustCompile(`^\d+$`)
	expectExitRe     = regexp.MustCompile(`(?i)\bexit(?:\s+code)?\s*=?\s*(\d+)`)
	expectMinRe      = regexp.MustCompile("(?i)(?:≥|>=|at least)\\s*`?(\\d+)`?")
	expectCodeSpanRe = regexp.MustCompile("`[^`]*`")
	expectNonZeroRe  = regexp.MustCompile(`(?i)\bnon[- ]?zero\b`)
	trailingIntRe    = regexp.MustCompile(`(\d+)\D*$`)
)

// parseExpect reads the RAW Expect cell. The output convention is read and removed first, and
// the exit is read only from text outside code spans: a backticked `exit=1` is a printed
// token, not the row's required exit.
func parseExpect(cell string) expectSpec {
	spec, rest := expectSpec{}, cell
	if m := expectOutputIsRe.FindStringSubmatchIndex(cell); m != nil {
		lit := strings.TrimSpace(cell[m[2]:m[3]])
		// `output is `1` or more` is a floor, as in statusgen (#1702).
		if bareCountRe.MatchString(lit) && expectOrMoreRe.MatchString(cell[m[1]:]) {
			n, err := strconv.Atoi(lit)
			spec.minCount, spec.minSet = n, true
			spec.invalid = err != nil
		} else {
			spec.wantLine = lit
		}
		rest = expectOutputIsRe.ReplaceAllString(cell, " ")
	}
	exitRest := expectCodeSpanRe.ReplaceAllString(rest, " ")
	if digits, ok := requiredExit(exitRest); ok {
		if n, err := strconv.Atoi(digits); err == nil {
			spec.exitCode, spec.exitFrom = n, true
		} else {
			spec.invalid = true
		}
	}
	if spec.exitFrom {
		codes, invalid := declaredCNCExits(exitRest)
		spec.cncExits = codes
		spec.invalid = spec.invalid || invalid
	}
	spec.nonZero = !spec.exitFrom && expectNonZeroRe.MatchString(exitRest)
	// A `≥ N` beside an `output is `M` or more` floor: the stricter (larger) one binds
	// (statusgen parseExpect). Keeping only the first would let the looser floor pass.
	if m := expectMinRe.FindStringSubmatch(rest); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			spec.minSet, spec.invalid = true, true
		} else if !spec.minSet || n > spec.minCount {
			spec.minCount, spec.minSet = n, true
		}
	}
	// Containment clauses only add constraints (statusgen parseExpect, #7389).
	spec.claims, spec.claimsUnreadable = parseOutputClaims(cell)
	return spec
}

// expectClauseBreaks and expectExitMarkedRe mirror statusgen (verifyrows.go
// expectClauseBreaks, expectexit.go).
var (
	expectClauseBreaks = []string{". ", ".\n", " — ", " – ", " -- ", ";", "\n"}
	expectExitMarkedRe = regexp.MustCompile(`(?i)^exit(?:\s+code)?\s*=?\s*(\d+)$`)
)

const expectExitTrim = " \t\r\n*_().,:"

// expectCNCExitRe and expectCNCLeadTrim mirror statusgen's could-not-check exit clause
// (expectexit.go): a clause that begins `exit N (could-not-check)`.
var expectCNCExitRe = regexp.MustCompile(`(?i)^exit(?:\s+code)?\s*=?\s*(\d+)[*_]*\s*\(\s*could[- ]not[- ]check\s*\)`)

const expectCNCLeadTrim = " \t\r\n*_"

// cncExitClause mirrors statusgen's: text begins with a could-not-check clause for a
// non-zero exit.
func cncExitClause(text string) (string, bool) {
	m := expectCNCExitRe.FindStringSubmatch(strings.TrimLeft(text, expectCNCLeadTrim))
	if m == nil || strings.TrimLeft(m[1], "0") == "" {
		return "", false
	}
	return m[1], true
}

// declaredCNCExits mirrors statusgen's: each could-not-check exit the clauses of text
// declare. A code too large to read sets invalid.
func declaredCNCExits(text string) (codes []int, invalid bool) {
	rest := text
	for {
		cut, width := len(rest), 0
		for _, brk := range expectClauseBreaks {
			if i := strings.Index(rest, brk); i >= 0 && i < cut {
				cut, width = i, len(brk)
			}
		}
		if digits, ok := cncExitClause(rest[:cut]); ok {
			if n, err := strconv.Atoi(digits); err != nil {
				invalid = true
			} else {
				codes = append(codes, n)
			}
		}
		if width == 0 {
			return codes, invalid
		}
		rest = rest[cut+width:]
	}
}

// requiredExit mirrors statusgen's requiredExitMatch (#8389): only a leading
// clause (the cell begins `exit N`) or a marked clause (a clause that is `exit N`
// and nothing else) sets the required exit. An `exit N` in the prose names a code
// the program under test returns, not the row's own exit.
func requiredExit(text string) (string, bool) {
	lead := strings.TrimLeft(text, expectExitTrim)
	if m := expectExitRe.FindStringSubmatchIndex(lead); m != nil && m[0] == 0 {
		// A cell that begins with a declared could-not-check exit does not require it.
		if _, cnc := cncExitClause(lead); !cnc {
			return lead[m[2]:m[3]], true
		}
	}
	rest := text
	for {
		cut, width := len(rest), 0
		for _, brk := range expectClauseBreaks {
			if i := strings.Index(rest, brk); i >= 0 && i < cut {
				cut, width = i, len(brk)
			}
		}
		if m := expectExitMarkedRe.FindStringSubmatch(strings.Trim(rest[:cut], expectExitTrim)); m != nil {
			return m[1], true
		}
		if width == 0 {
			return "", false
		}
		rest = rest[cut+width:]
	}
}

// judge decides one probed run. A run that could not execute is never a pass or a fail, and
// a run against an Expect with nothing checkable is undecided whatever it returned.
func (e expectSpec) judge(ran bool, rc int, out string) judgement {
	if !ran {
		return judgeCouldNotRun
	}
	// A declared could-not-check exit: the command reported it did not look (statusgen
	// verdict). Never a changed result, never a pass.
	if rc != e.exitCode && slices.Contains(e.cncExits, rc) {
		return judgeCouldNotRun
	}
	for _, c := range e.claims {
		if c.absent && strings.Contains(out, c.literal) {
			return judgeFail
		}
		if !c.absent && !outputHasClaim([]byte(out), c.literal) {
			return judgeFail
		}
	}
	if !e.decidable() {
		return judgeUndecided
	}
	if rc != e.exitCode {
		return judgeFail
	}
	if e.wantLine != "" && !hasLine(out, e.wantLine) {
		return judgeFail
	}
	if e.minSet {
		n, ok := lastInt(out)
		if !ok {
			return judgeCouldNotRun
		}
		if n < e.minCount {
			return judgeFail
		}
	}
	if e.claimsUnreadable {
		return judgeUndecided
	}
	return judgePass
}

func hasLine(out, want string) bool {
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(l) == want {
			return true
		}
	}
	return false
}

// lastInt reads the trailing integer of the last non-empty output line.
func lastInt(out string) (int, bool) {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		m := trailingIntRe.FindStringSubmatch(l)
		if m == nil {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil
	}
	return 0, false
}
