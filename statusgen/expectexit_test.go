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
// which recorded `fail exit=0` while their test commands passed.
func TestExpectExitProseIsNotRequired(t *testing.T) {
	for _, tc := range []struct {
		name, expect string
	}{
		{"refusal code in parentheses", "Named PASS (planned). With the marker set: the operator's `HOME` refuses (exit 5, text begins `refused: cell identity home`) before any file is read"},
		{"deny code in a failure clause", "Named PASS (planned). Every case asserts the exit code and the output together. A deny printed on exit 6, an exit 6 with no envelope, or a free-form deny fails the row"},
		{"code named in a later clause", "the gate passes; Exit 2 is COULD-NOT-CHECK and is a pass here"},
		{"code inside a parenthetical", "prints `ok` and the program reports a hard error (exit 2) on bad input"},
		{"code named mid-sentence", "a bad brief makes it exit 1 and the suite catches that"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseExpect(tc.expect)
			if got.exitCode != 0 {
				t.Errorf("parseExpect(%q).exitCode = %d, want 0: a prose mention set the required exit", tc.expect, got.exitCode)
			}
			if v, note := got.verdict(runResult{exit: 0, output: []byte("ok\n")}); v != statePass {
				t.Errorf("verdict on a command that exits 0 = %s (%s), want pass", v, note)
			}
		})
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
