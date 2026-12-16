package main

import (
	"strings"
	"testing"
)

// regression: #8389
//
// TestExpectExitProseIsNotRequired — an `exit N` in an Expect cell's prose
// names a code the program under test returns; it is not the row's required
// exit. The first two cases are the shapes of desk-containers/41 rows 4 and 11,
// which recorded `fail exit=0` while their test commands passed: no longer a
// fail. A cell that decides nothing but that prose exit is not a pass on exit
// 0 either: it is could-not-run (TestProseExitCouldNotRun).
func TestExpectExitProseIsNotRequired(t *testing.T) {
	for _, tc := range []struct {
		name, expect string
		want         string
	}{
		{"refusal code in parentheses", "Named PASS (planned). With the marker set: the operator's `HOME` refuses (exit 5, text begins `refused: cell identity home`) before any file is read", stateCouldNotRun},
		{"deny code in a failure clause", "Named PASS (planned). Every case asserts the exit code and the output together. A deny printed on exit 6, an exit 6 with no envelope, or a free-form deny fails the row", stateCouldNotRun},
		{"code named in a later clause", "the gate passes; Exit 2 is COULD-NOT-CHECK and is a pass here", stateCouldNotRun},
		{"code inside a parenthetical", "output contains `ok` and the program reports a hard error (exit 2) on bad input", statePass},
		{"code named mid-sentence", "a bad brief makes it exit 1 and the suite catches that", stateCouldNotRun},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseExpect(tc.expect)
			if got.exitCode != 0 {
				t.Errorf("parseExpect(%q).exitCode = %d, want 0: a prose mention set the required exit", tc.expect, got.exitCode)
			}
			if v, note := got.verdict(runResult{exit: 0, output: []byte("ok\n")}); v != tc.want {
				t.Errorf("verdict on a command that exits 0 = %s (%s), want %s", v, note, tc.want)
			}
		})
	}
}

// regression: #8389
//
// TestProseExitCouldNotRun — a row whose Expect names a non-zero exit only in
// prose, and decides nothing else, is could-not-run on every run: the reader
// cannot tell whether the command had to exit with that code, so neither a
// command that prints its own status and exits 0 nor one that exits with the
// named code is a pass. The shapes are the affected rows': a self-reporting
// command (`; echo $?`, `echo rc=$?`) whose Expect names the could-not-check
// exit in a later clause. The pass witnesses those rows would yield are not
// credited (humangatewitness, protectedclosure), and the rule-51 class does
// not take them.
func TestProseExitCouldNotRun(t *testing.T) {
	for _, tc := range []struct{ name, expect, proseExit string }{
		{"later clause, echo status", "0 when the board is clean. Exit 2 is COULD-NOT-CHECK (a fully merged tree), reported as itself and never as a pass", "Exit 2"},
		{"rc= form, acceptable exit 2", "`rc=0` on the authoring branch; exit 2 (could-not-check) on a fully merged main is acceptable and must be recorded as such, never as pass", "exit 2"},
		{"exit 1 mid-sentence", "the verifier refuses an unsigned row and returns exit 1 so the lane holds", "exit 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := parseExpect(tc.expect)
			for _, res := range []runResult{
				{exit: 0, output: []byte("COULD-NOT-CHECK: no diff to take\n2\n")},
				{exit: 0, output: []byte("rc=2\n")},
				{exit: 0, output: []byte("0\n")},
				{exit: 2, output: []byte("COULD-NOT-CHECK\n")},
			} {
				v, note := e.verdict(res)
				if v != stateCouldNotRun || !strings.Contains(note, tc.proseExit) {
					t.Errorf("verdict(exit %d, %q) = %s (%s), want could-not-run naming %q", res.exit, res.output, v, note, tc.proseExit)
				}
			}
			// The clean-lint command, so only the Expect cell decides the class.
			if rule51Class("statusgen --root . --lint", tc.expect) {
				t.Errorf("rule51Class(lint, %q) = true, want false: an undecided exit is not a clean lint", tc.expect)
			}
		})
	}
	// Anything else the cell decides settles the row as before: an output
	// claim, a count floor, a leading or a marked exit, or a quoted code.
	for _, tc := range []struct {
		expect, out string
		exit        int
	}{
		{"output contains `ok`; the tool reports a hard error (exit 2) on bad input", "ok\n", 0},
		{"≥ 3 rows; a bad brief makes it exit 1", "3\n", 0},
		{"exit 0. A deny printed on exit 6 fails the row", "", 0},
		{"the gate passes and the tool reports exit 0", "", 0},
		{"the gate passes; the tool's own refusal (`exit 5`) is quoted", "", 0},
		{"the gate refuses; exit 3", "", 3},
	} {
		if v, note := parseExpect(tc.expect).verdict(runResult{exit: tc.exit, output: []byte(tc.out)}); v != statePass {
			t.Errorf("verdict(%q, exit %d) = %s (%s), want pass", tc.expect, tc.exit, v, note)
		}
	}
}

// TestExpectExitMarkedStillEnforced — a leading or marked exit clause is still
// the required exit, and a run that returns another code fails the row.
func TestExpectExitMarkedStillEnforced(t *testing.T) {
	for _, tc := range []struct {
		name, expect string
		want         int
	}{
		{"leading clause", "exit 1 (the gate refuses)", 1},
		{"leading clause in emphasis", "**exit 3** — the lint names the row", 3},
		{"leading exit code form", "exit code 2; output names the brief", 2},
		{"marked clause after a semicolon", "output names the leaked marker; exit 1", 1},
		{"marked clause as its own sentence", "The verifier refuses the row. Exit 4.", 4},
		{"marked clause after an output-is clause", "output is `refused`; exit 6", 6},
		{"leading clause wins over a later mention", "exit 1; the program's own refusal is exit 5", 1},
		{"leading zero wins over a later mention", "exit 0. A deny printed on exit 6 fails the row", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseExpect(tc.expect)
			if got.exitCode != tc.want || !got.exitFrom {
				t.Fatalf("parseExpect(%q) = exit %d (named %v), want exit %d named", tc.expect, got.exitCode, got.exitFrom, tc.want)
			}
			other := tc.want + 1
			if v, _ := got.verdict(runResult{exit: other, output: []byte("refused\nleaked\n")}); v != stateFail {
				t.Errorf("verdict at exit %d = %s, want fail: the marked exit %d is not enforced", other, v, tc.want)
			}
		})
	}
}

// TestExitInProseLint — the lint lists each unquoted non-zero prose mention,
// and stays quiet on a leading, marked, quoted or zero exit.
func TestExitInProseLint(t *testing.T) {
	const cmd = "`go test ./x/ -run TestX -count=1`"
	for _, tc := range []struct {
		name, expect string
		want         []string
	}{
		{"desk-containers/41 row 4 before the quote", "Named PASS (planned). The operator's `HOME` refuses (exit 5, text begins `refused:`)", []string{"exit 5"}},
		{"desk-containers/41 row 11 before the quote", "Named PASS (planned). A deny printed on exit 6, an exit 6 with no envelope", []string{"exit 6", "exit 6"}},
		{"prose after a leading exit 0", "exit 0. A deny printed on exit 6 fails the row", []string{"exit 6"}},
		{"later clause", "the gate passes; Exit 2 is COULD-NOT-CHECK", []string{"Exit 2"}},
		{"leading exit is not prose", "exit 1 (the gate refuses)", nil},
		{"marked exit is not prose", "output names the marker; exit 1", nil},
		{"quoted code is not prose", "Named PASS (planned). The operator's `HOME` refuses (`exit 5`, text begins `refused:`)", nil},
		{"zero in prose loosens nothing", "the gate passes and the tool reports exit 0", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := exitMentionsInProse(tc.expect)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("exitMentionsInProse(%q) = %q, want %q", tc.expect, got, tc.want)
			}
			fired := false
			for _, f := range rowFindings(cmd, tc.expect) {
				if f.rule == ruleExitInProse {
					fired = true
				}
			}
			if fired != (len(tc.want) > 0) {
				t.Errorf("rowFindings fired %s = %v, want %v", ruleExitInProse, fired, len(tc.want) > 0)
			}
		})
	}
}
