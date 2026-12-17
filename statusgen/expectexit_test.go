package main

import (
	"strings"
	"testing"
	"time"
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

// regression: F-declared-cnc-exit
//
// TestDeclaredCNCExitNotFail — an Expect cell may declare, beside its required
// exit, the exit its command returns when it could not check: a clause that
// begins `exit N (could-not-check)`. A run that returns that exit is
// could-not-run, never fail and never pass. Any other exit that is not the
// required one still fails the row, and the required exit still passes it.
func TestDeclaredCNCExitNotFail(t *testing.T) {
	for _, expect := range []string{
		"exit 0; exit 4 (could-not-check) when no model is logged in",
		"exit 0. Exit 4 (COULD-NOT-CHECK) when no model is logged in",
		"**exit 0** — exit 4 (could not check) when no model is logged in",
		"output contains `ok`; exit 0; exit 4 (could-not-check) offline",
		"exit 4 (could-not-check) when no model is logged in; exit 0",
	} {
		t.Run(expect, func(t *testing.T) {
			e := parseExpect(expect)
			if st, note := e.verdict(runResult{exit: 4, output: []byte("ok\n")}); st != stateCouldNotRun || !strings.Contains(note, "exit 4") {
				t.Errorf("verdict at the declared exit 4 = %s (%s), want could-not-run naming exit 4", st, note)
			}
			if st, note := e.verdict(runResult{exit: 1, output: []byte("ok\n")}); st != stateFail {
				t.Errorf("verdict at exit 1 = %s (%s), want fail: only the declared exit is could-not-check", st, note)
			}
			if st, note := e.verdict(runResult{exit: 0, output: []byte("ok\n")}); st != statePass {
				t.Errorf("verdict at the required exit 0 = %s (%s), want pass", st, note)
			}
		})
	}
}

// regression: F-declared-cnc-exit
//
// TestCNCMarkerOnlyWhereDeclared — the marker is read only where the grammar
// allows it. An `exit N` with no marker stays prose and a run returning it
// fails. A marker on exit 0, or on the required exit, declares nothing: such a
// code cannot both decide the row and mean the check did not look. A marker in
// a cell that names no required exit declares nothing either, so the row is
// decided as before this clause existed.
func TestCNCMarkerOnlyWhereDeclared(t *testing.T) {
	for _, tc := range []struct {
		name, expect string
		exit         int
		want         string
	}{
		{"no marker stays prose", "exit 0; exit 4 when no model is logged in", 4, stateFail},
		{"marker on exit 0 refused", "exit 1; exit 0 (could-not-check) when offline", 0, stateFail},
		{"marker on exit 0 alone", "exit 0 (could-not-check)", 4, stateFail},
		{"marker on the required exit", "exit 3; exit 3 (could-not-check) when offline", 4, stateFail},
		{"required exit wins over its marker", "exit 3; exit 3 (could-not-check) when offline", 3, statePass},
		{"marker in a later sentence is prose", "exit 0; it may print exit 4 (could-not-check) on a cold cache", 4, stateFail},
		{"no required exit", "the gate passes; exit 2 (could-not-check) on a fully merged main", 2, stateCouldNotRun},
		{"no required exit, decidable output", "output contains `ok`; exit 2 (could-not-check) when offline", 2, stateFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if st, note := parseExpect(tc.expect).verdict(runResult{exit: tc.exit}); st != tc.want {
				t.Errorf("verdict(%q, exit %d) = %s (%s), want %s", tc.expect, tc.exit, st, note, tc.want)
			}
		})
	}
	if got := parseExpect("exit 0 (could-not-check)"); got.exitCode != 0 || !got.exitFrom {
		t.Errorf("a marker on a leading exit 0 changed the required exit: %+v", got)
	}
	if got := parseExpect("exit 3; exit 3 (could-not-check) when offline"); got.exitCode != 3 {
		t.Errorf("a marker on the required exit changed it: %+v", got)
	}
}

// regression: F-declared-cnc-exit
//
// TestCNCExitNeverPasses — end to end, a row whose command returns its
// declared could-not-check exit is witnessed could-not-run, and `--check`
// counts it as could-not-check (exit 2), never as a pass. The exit-in-prose
// lint stays quiet on the declared clause, and still lists an unmarked one.
func TestCNCExitNeverPasses(t *testing.T) {
	const verify = "| # | Command | Expect |\n|---|---|---|\n" +
		"| 1 | `exit 4` | exit 0; exit 4 (could-not-check) when no model is logged in |\n"
	rows := briefVerifyRows(verify)
	if len(rows) != 1 {
		t.Fatalf("fixture has %d rows, want 1", len(rows))
	}
	ws := runWitnesses(t.TempDir(), rows, "test-runner", "", "0000", "2026-12-15", 30*time.Second, false)
	if len(ws) != 1 || ws[0].State != stateCouldNotRun || ws[0].Exit != 4 {
		t.Fatalf("witness = %+v, want could-not-run at exit 4", ws)
	}
	fs := checkWitnesses(verify, witnessTable(ws)+"\n")
	if len(fs) != 1 || fs[0].State != stateCouldNotRun || checkExitCode(fs) != verifyrunExitCouldNot {
		t.Fatalf("checkWitnesses = %+v (exit %d), want one could-not-run finding and exit %d", fs, checkExitCode(fs), verifyrunExitCouldNot)
	}
	if got := exitMentionsInProse(rows[0].Expect); len(got) != 0 {
		t.Errorf("exitMentionsInProse(%q) = %q, want none: the clause is a declared could-not-check exit", rows[0].Expect, got)
	}
	if got := exitMentionsInProse("exit 0; exit 4 when no model is logged in"); strings.Join(got, "|") != "exit 4" {
		t.Errorf("exitMentionsInProse on an unmarked exit 4 = %q, want [exit 4]", got)
	}
}
