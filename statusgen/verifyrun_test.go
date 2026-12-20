package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Expect parsing
// ---------------------------------------------------------------------------

func TestParseExpectReadsTheCorpusConventions(t *testing.T) {
	cases := []struct {
		name     string
		expect   string
		wantExit int
		wantLine string
		wantMin  int
		minSet   bool
	}{
		{"bare exit 0", "exit 0", 0, "", 0, false},
		{"explicit non-zero exit", "exit 1 (the gate refuses)", 1, "", 0, false},
		{"output is", "output is `rc=0`", 0, "rc=0", 0, false},
		{"exit plus minimum", "exit 0; output ≥ `1`", 0, "", 1, true},
		{"ascii minimum", "exit 0; >= 4 (doc index present)", 0, "", 4, true},
		{"at least", "at least 2 rows", 0, "", 2, true},
		{"prose only", "the reviewer weighs the residue", 0, "", 0, false},
		// The digit inside the expected OUTPUT must never be read as an
		// expected exit code — this is the row-4 shape from ground-truth/01's
		// own Verify table, where `rc=2` is what the command prints.
		{"digit in expected output", "output is `rc=2` (could-not-run is its own exit, not pass)", 0, "rc=2", 0, false},
		// "its own exit, not pass" has no digits after `exit`; a looser regex
		// would have swallowed a number from elsewhere in the sentence.
		{"exit word without a code", "exit code is its own, not pass", 0, "", 0, false},
		// The `(...) ; echo exit=$?` control-row shape (#955). The compound always
		// exits 0; the exit it is asserting is written as a BACKTICKED stdout
		// token, which must NOT be read as the row's required process exit — or
		// every such row reddens. The expected exit stays the default 0.
		{"printed exit token in an output phrasing", "output contains `checked-clean` and `exit=0`", 0, "", 0, false},
		{"printed non-zero exit token", "`exit=1`; output names the leaked marker", 0, "", 0, false},
		{"printed exit token beside a NOT-clause", "`exit=0`; output contains a `note:` line, NOT the string `could-not-check`", 0, "", 0, false},
		// An UNQUOTED exit is still the row's required process exit — the quoting
		// is the whole signal, so the two forms must read differently.
		{"unquoted exit stays a process-exit expectation", "exit 1 (the compound really exits non-zero)", 1, "", 0, false},
		// Backticks are stripped only for the exit read; a quoted min-count floor
		// beside a printed exit token still reads the floor.
		{"printed exit token beside a quoted floor", "`exit=0`; output ≥ `2`", 0, "", 2, true},
		// #1702: `output is `N` or more` is a floor, never the exact line `N`.
		{"output is N or more", "output is `1` or more", 0, "", 1, true},
		{"exit then output is N or more", "exit 0; output is `3` or more (each ground)", 0, "", 3, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseExpect(tc.expect)
			if got.exitCode != tc.wantExit {
				t.Errorf("exitCode = %d, want %d", got.exitCode, tc.wantExit)
			}
			if got.wantLine != tc.wantLine {
				t.Errorf("wantLine = %q, want %q", got.wantLine, tc.wantLine)
			}
			if got.minSet != tc.minSet || (tc.minSet && got.minCount != tc.wantMin) {
				t.Errorf("min = (%d, %v), want (%d, %v)", got.minCount, got.minSet, tc.wantMin, tc.minSet)
			}
		})
	}
}

func TestVerdictThreeState(t *testing.T) {
	cases := []struct {
		name   string
		expect string
		res    runResult
		want   string
	}{
		{"exit 0 with nothing else decidable", "exit 0", runResult{exit: 0}, statePass},
		{"wrong exit", "exit 0", runResult{exit: 1}, stateFail},
		{"expected output present", "output is `rc=0`", runResult{output: []byte("noise\nrc=0\n")}, statePass},
		{"expected output absent", "output is `rc=0`", runResult{output: []byte("rc=1\n")}, stateFail},
		{"count meets the floor", "≥ `3`", runResult{output: []byte("3\n")}, statePass},
		{"count below the floor", "≥ `3`", runResult{output: []byte("2\n")}, stateFail},
		// grep's multi-file form: the count is the trailing integer of the
		// last line, not the whole line.
		{"count in grep multi-file form", "≥ `1`", runResult{output: []byte("a.go:2\nb_test.go:5\n")}, statePass},
		// A declared numeric floor with no number to read against it is NOT a
		// pass on the exit status. This is the invariant the whole brief exists
		// for, in its subtlest form: the command ran, but no verdict came out.
		{"declared floor, unreadable output", "≥ `1`", runResult{output: []byte("no numbers here\n")}, stateCouldNotRun},
		{"could-not-run beats a matching exit", "exit 127", runResult{exit: 127, couldNotRun: true, reason: "not found"}, stateCouldNotRun},
		// #955: a `(...) ; echo exit=$?` control row. The compound exited 0 (the
		// trailing echo succeeds); the exit it asserts is the backticked stdout
		// token. Reading that token as a required non-zero process exit scored the
		// row `fail (exit=0, expected 1)` — the exact regression this fixes. It
		// must score pass on the compound's real exit 0.
		{"printed non-zero exit token, compound exits 0", "`exit=1`; output names the leaked marker", runResult{exit: 0, output: []byte("exit=1\n")}, statePass},
		{"printed exit token in output phrasing, compound exits 0", "output contains `checked-clean` and `exit=0`", runResult{exit: 0, output: []byte("checked-clean\nexit=0\n")}, statePass},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := parseExpect(tc.expect).verdict(tc.res)
			if got != tc.want {
				t.Errorf("verdict = %q, want %q", got, tc.want)
			}
		})
	}
}

// regression: #1702
// TestOutputIsOrMoreIsFloor — `output is `N` or more` is a floor on the count,
// not the exact line `N`. desk-supervision/04 row 7 printed 4 against
// `output is `1` or more` and was scored "no output line equals "1"".
func TestOutputIsOrMoreIsFloor(t *testing.T) {
	cases := []struct {
		name   string
		expect string
		out    string
		want   string
	}{
		{"count above the floor", "output is `1` or more", "4\n", statePass},
		{"count at the floor", "output is `1` or more", "1\n", statePass},
		{"count below the floor", "output is `1` or more", "0\n", stateFail},
		{"floor with prose after it", "output is `2` or more (positive control)", "a\n3\n", statePass},
		{"floor beside an exit", "exit 0; output is `3` or more (each ground)", "2\n", stateFail},
		{"floor with no number", "output is `1` or more", "none\n", stateCouldNotRun},
		// A literal that is not a bare count keeps the exact-line reading.
		{"non-count literal stays a line", "output is `rc=1` or more", "rc=2\n", stateFail},
		// A later `N or more` elsewhere in prose does not turn the first
		// exact clause into a floor (forge-neutral/18 row 3's shape).
		{"exact clause, later floor prose", "output is `2`, while they remain the output is `4` or more", "4\n", stateFail},
		{"exact clause, later floor prose, exact", "output is `2`, while they remain the output is `4` or more", "2\n", statePass},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, note := parseExpect(tc.expect).verdict(runResult{output: []byte(tc.out)})
			if got != tc.want {
				t.Errorf("verdict = %q (%s), want %q", got, note, tc.want)
			}
		})
	}
}

// regression: S1 (expect-constraint-dropped)
// TestExpectOverflowNotPass — a number in Expect that does not fit an int is a
// declared constraint the reader cannot hold. The row is could-not-run, never a
// pass on what is left of the cell, and it is not in the rule-51 class.
func TestExpectOverflowNotPass(t *testing.T) {
	const big = "99999999999999999999"
	for _, expect := range []string{
		"output is `" + big + "` or more",
		"exit 0; output is `" + big + "` or more",
		"output ≥ `" + big + "`",
		"exit " + big,
	} {
		got, note := parseExpect(expect).verdict(runResult{output: []byte("4\n")})
		if got != stateCouldNotRun {
			t.Errorf("verdict(%q) = %q (%s), want %q", expect, got, note, stateCouldNotRun)
		}
	}
	if rule51Class("statusgen --lint", "output is `"+big+"` or more") {
		t.Error("rule51Class admitted an Expect whose floor overflows")
	}
	if rule51Class("statusgen --lint", "exit "+big) {
		t.Error("rule51Class admitted an Expect whose exit code overflows")
	}
	// An overflowing exit also sets proseExit since #8389, so exitUndecided
	// excludes it too; a `≥` overflow sets only invalid and pins that term.
	if rule51Class("statusgen --lint", "≥ `"+big+"`") {
		t.Error("rule51Class admitted an Expect whose ≥ floor overflows")
	}
	// An overflowing exit beside a decidable clause: exitUndecided does not
	// hold it, so only the invalid flag on the exit read keeps it from passing
	// on exit 0 or entering the rule-51 class.
	for _, expect := range []string{
		"exit " + big + "; output is `ok`",
		"output is `ok`; exit " + big,
	} {
		got, note := parseExpect(expect).verdict(runResult{output: []byte("ok\n")})
		if got != stateCouldNotRun {
			t.Errorf("verdict(%q) = %q (%s), want %q", expect, got, note, stateCouldNotRun)
		}
	}
	if rule51Class("statusgen --lint", "exit "+big+"; output is `LINT: PASS`") {
		t.Error("rule51Class admitted an overflowing exit beside an output clause")
	}
}

// regression: S2 (expect-constraint-dropped)
// TestExpectStricterFloorWins — a cell that declares both an `or more` floor
// and a `≥` floor is held to the larger of the two, in either order.
func TestExpectStricterFloorWins(t *testing.T) {
	cases := []struct {
		expect string
		min    int
		out    string
		want   string
	}{
		{"output is `1` or more; ≥ `5`", 5, "2\n", stateFail},
		{"output is `1` or more; at least 5", 5, "5\n", statePass},
		{"output is `5` or more; ≥ `1`", 5, "2\n", stateFail},
		{"output is `5` or more; >= 1", 5, "7\n", statePass},
	}
	for _, tc := range cases {
		spec := parseExpect(tc.expect)
		if !spec.minSet || spec.minCount != tc.min {
			t.Errorf("parseExpect(%q) floor = %d (set %v), want %d", tc.expect, spec.minCount, spec.minSet, tc.min)
		}
		if got, note := spec.verdict(runResult{output: []byte(tc.out)}); got != tc.want {
			t.Errorf("verdict(%q, %q) = %q (%s), want %q", tc.expect, tc.out, got, note, tc.want)
		}
	}
}

// TestCouldNotRunIsNeverPass is the invariant stated as its own test, because it
// is the one property every other part of the design is arranged to protect.
func TestCouldNotRunIsNeverPass(t *testing.T) {
	for _, expect := range []string{"exit 0", "exit 127", "output is `x`", "≥ `1`", "anything at all"} {
		res := runResult{exit: 127, couldNotRun: true, reason: "command not found"}
		if got, _ := parseExpect(expect).verdict(res); got == statePass {
			t.Fatalf("Expect %q turned a could-not-run into a pass", expect)
		}
	}
}

// ---------------------------------------------------------------------------
// Execution
// ---------------------------------------------------------------------------

func TestRunVerifyCommandClassifiesCouldNotRun(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name        string
		command     string
		wantCouldNo bool
	}{
		{"ordinary success", "true", false},
		{"ordinary failure", "false", false},
		{"command not found", "definitely-not-a-real-binary-9f3a", true},
		{"empty command", "   ", true},
		{"unsubstituted placeholder", "cat <path-to-file>", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runVerifyCommand(root, tc.command, 30*time.Second)
			if got.couldNotRun != tc.wantCouldNo {
				t.Errorf("couldNotRun = %v (reason %q), want %v", got.couldNotRun, got.reason, tc.wantCouldNo)
			}
			if got.couldNotRun && got.reason == "" {
				t.Error("a could-not-run result must say why")
			}
		})
	}
}

func TestRunVerifyCommandTimesOutAsCouldNotRun(t *testing.T) {
	got := runVerifyCommand(t.TempDir(), "sleep 5", 100*time.Millisecond)
	if !got.couldNotRun {
		t.Fatalf("a timed-out row must be could-not-run, got %+v", got)
	}
	if !strings.Contains(got.reason, "timed out") {
		t.Errorf("reason = %q, want it to name the timeout", got.reason)
	}
}

func TestRunVerifyCommandRunsAtTheRootAndUnescapesPipes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "marker.txt"), []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := runVerifyCommand(root, `cat marker.txt \| grep -c .`, 30*time.Second)
	if got.couldNotRun || got.exit != 0 {
		t.Fatalf("unexpected result %+v", got)
	}
	if strings.TrimSpace(string(got.output)) != "2" {
		t.Errorf("output = %q, want %q — the `\\|` must reach the shell as a pipe", got.output, "2")
	}
}

// TestRunVerifyCommandPipefailSurfacesLeftHandFailure is a REGRESSION test for
// the pipe-masked false clean: a Verify row shaped `<a check that fails> |
// <a reader that succeeds>` must FAIL, not score `pass exit=0` on the trailing
// reader's exit. Without `set -o pipefail` the pipeline reports only its last
// stage, so a failed left-hand command is invisible — the worst-direction
// witness (a check recorded as passing when it never really ran).
func TestRunVerifyCommandPipefailSurfacesLeftHandFailure(t *testing.T) {
	root := t.TempDir()

	// A failing left-hand command with a succeeding trailing reader. Pre-fix
	// this scored `pass exit=0` (cat's exit); with pipefail it must FAIL.
	if got := runVerifyCommand(root, `false \| cat`, 30*time.Second); got.couldNotRun || got.exit == 0 {
		t.Errorf("`false | cat` = %+v, want a failing (non-zero, not could-not-run) result — a failed left-hand stage must surface", got)
	}

	// The mirror: a genuinely passing pipeline still passes.
	if got := runVerifyCommand(root, `true \| cat`, 30*time.Second); got.couldNotRun || got.exit != 0 {
		t.Errorf("`true | cat` = %+v, want pass exit=0 — pipefail must not redden a pipeline whose every stage succeeds", got)
	}

	// A non-piped failing command is unchanged: it still fails on its own exit.
	if got := runVerifyCommand(root, `false`, 30*time.Second); got.couldNotRun || got.exit == 0 {
		t.Errorf("`false` = %+v, want a plain failing result", got)
	}

	// A non-piped passing command is unchanged.
	if got := runVerifyCommand(root, `true`, 30*time.Second); got.couldNotRun || got.exit != 0 {
		t.Errorf("`true` = %+v, want pass exit=0", got)
	}
}

// TestVerifyrunPipelineExit pins a measured pipe-masked false-clean directly:
// a piped Verify row shaped `<bad cmd> 2>/dev/null | head -c1` must score
// `fail`, not `pass exit=0` on the trailing reader's exit — head -c1 reads
// one byte and exits 0 regardless of whether the left-hand command ever
// produced anything. TestRunVerifyCommandPipefailSurfacesLeftHandFailure
// above already pins the general `false | cat` shape; this row adds the
// exact stderr-redirect-plus-byte-count-reader command as its own fixture.
func TestVerifyrunPipelineExit(t *testing.T) {
	root := t.TempDir()
	got := runVerifyCommand(root, `false 2>/dev/null \| head -c1`, 30*time.Second)
	if got.couldNotRun || got.exit == 0 {
		t.Errorf("`false 2>/dev/null | head -c1` = %+v, want a failing (non-zero, not could-not-run) result — pipefail must surface the left-hand failure through head's own exit", got)
	}
}

// TestRunVerifyCommandFreshShellPerRow pins the isolation claim: a row cannot
// leave shell state behind for the next one.
func TestRunVerifyCommandFreshShellPerRow(t *testing.T) {
	root := t.TempDir()
	if r := runVerifyCommand(root, "GT01_LEAK=leaked; export GT01_LEAK", 30*time.Second); r.exit != 0 {
		t.Fatalf("setup row failed: %+v", r)
	}
	got := runVerifyCommand(root, `printf '[%s]\n' "$GT01_LEAK"`, 30*time.Second)
	if strings.TrimSpace(string(got.output)) != "[]" {
		t.Errorf("output = %q — state leaked from the previous row's shell", got.output)
	}
}

// ---------------------------------------------------------------------------
// The witness row
// ---------------------------------------------------------------------------

func TestWitnessRowShapeAndRoundTrip(t *testing.T) {
	w := witness{
		ID: "2", Command: `go test ./... \| tee out`, State: statePass, Exit: 0,
		OutHash: "0123456789ab", Date: "2026-08-13", Runner: "human:alex", Tree: "b988d1753038",
	}
	row := w.row()
	want := "| 2 | `go test ./... \\| tee out` | pass exit=0 | sha256:0123456789ab | 2026-08-13 | human:alex @ b988d1753038 |"
	if row != want {
		t.Fatalf("row =\n%s\nwant\n%s", row, want)
	}
	if !isWitnessRow(row) {
		t.Error("a row verifyrun wrote must be recognised as a witness row")
	}
	if got := witnessStateOf(row); got != statePass {
		t.Errorf("state = %q, want pass", got)
	}
	// The escaped pipe must survive the table: splitting the row has to yield
	// the command back intact, not two shredded cells.
	if got := witnessCommandOf(row); got != w.Command {
		t.Errorf("command round-trip = %q, want %q", got, w.Command)
	}
}

// TestWitnessStateIsReadFromTheResultCellOnly is a REGRESSION test for a defect
// this brief's own Verify table caught. Row 5 of ground-truth/01 is
// `grep -c 'could-not-run' statusgen/verifyrun*.go` — a passing row whose
// COMMAND contains the literal text `could-not-run`. Reading the verdict by
// scanning the whole row found that token first and reported the green row as
// could-not-run, which flipped `--check` from 0 to 2. Verbatim content must
// never be able to impersonate a verdict.
func TestWitnessStateIsReadFromTheResultCellOnly(t *testing.T) {
	w := witness{ID: "5", Command: `grep -c 'could-not-run' statusgen/verifyrun*.go`,
		State: statePass, Exit: 0, OutHash: "70bfa9204c8b", Date: "2026-08-13",
		Runner: "app[bot]", Tree: "25156e9b2f3b"}
	if got := witnessStateOf(w.row()); got != statePass {
		t.Errorf("state = %q, want pass — a command mentioning could-not-run is not a could-not-run verdict", got)
	}
	// The mirror: `pass` appearing in a command must not green a failed row.
	w2 := witness{ID: "6", Command: `grep -c 'pass' verifyrun.go`, State: stateFail, Exit: 1,
		OutHash: "70bfa9204c8b", Date: "2026-08-13", Runner: "app[bot]", Tree: "25156e9b2f3b"}
	if got := witnessStateOf(w2.row()); got != stateFail {
		t.Errorf("state = %q, want fail", got)
	}
	// And a prose Evidence row that happens to say "exit=0" and quote a hash in
	// the wrong columns is not a witness.
	if isWitnessRow("| 1 | ran it, exit=0, sha256:aaaaaaaaaaaa | 2026-08-01 | human:alex |") {
		t.Error("a prose row was accepted as a witness")
	}
}

// TestCouldNotRunWitnessStaysUnrun pins the interlock with unrun.go: writing a
// could-not-run witness must not clear that row's UNRUN state on the board.
func TestCouldNotRunWitnessStaysUnrun(t *testing.T) {
	w := witness{ID: "1", Command: "flaky", State: stateCouldNotRun, Exit: -1,
		OutHash: "0123456789ab", Date: "2026-08-13", Runner: "human:alex", Tree: "abc123abc123"}
	row := w.row()
	if !strings.Contains(row, "exit=-") {
		t.Errorf("row = %q — a row that never ran must not show a numeric exit code", row)
	}
	rows := parseEvidenceRows(witnessHeader + "\n" + row)
	got := rows["1"]
	if len(got) != 1 {
		t.Fatalf("parseEvidenceRows found %d rows for id 1, want 1", len(got))
	}
	// The interlock: unrun.go must read a could-not-run witness as NOT proving
	// the row was run. If this ever passes, writing a could-not-run witness
	// would launder an unrunnable row into board coverage.
	if evidenceRowComplete(got[0]) {
		t.Error("a could-not-run witness cleared the UNRUN derivation — it must not")
	}
	// A passing witness, by contrast, must clear it.
	pass := witness{ID: "1", Command: "true", State: statePass, Exit: 0,
		OutHash: "0123456789ab", Date: "2026-08-13", Runner: "human:alex", Tree: "abc123abc123"}
	passRows := parseEvidenceRows(witnessHeader + "\n" + pass.row())
	if !evidenceRowComplete(passRows["1"][0]) {
		t.Error("a passing witness must count as a completed Evidence row")
	}
}

// ---------------------------------------------------------------------------
// --check
// ---------------------------------------------------------------------------

func TestCheckWitnessesThreeStatePerRow(t *testing.T) {
	verify := "| # | Command | Expect |\n" +
		"|---|---------|--------|\n" +
		"| 1 | `true` | exit 0 |\n" +
		"| 2 | `test -d statusgen` | exit 0 |\n" +
		"| 3 | `printf 'ok\\n'` | output is `ok` |\n" +
		"| 4 | `false` | exit 0 |\n"
	evidence := witnessHeader + "\n" +
		"| 1 | `true` | pass exit=0 | sha256:aaaaaaaaaaaa | 2026-08-13 | app[bot] @ 000000000000 |\n" +
		"| 2 | `test -d docs` | pass exit=0 | sha256:aaaaaaaaaaaa | 2026-08-13 | app[bot] @ 000000000000 |\n" +
		"| 4 | `false` | fail exit=1 | sha256:aaaaaaaaaaaa | 2026-08-13 | app[bot] @ 000000000000 |\n"

	got := checkWitnesses(verify, evidence)
	want := map[string]string{"1": statePass, "2": stateCouldNotRun, "3": stateCouldNotRun, "4": stateFail}
	if len(got) != len(want) {
		t.Fatalf("got %d findings, want %d: %+v", len(got), len(want), got)
	}
	for _, f := range got {
		if want[f.ID] != f.State {
			t.Errorf("row %s: state = %q, want %q (%s)", f.ID, f.State, want[f.ID], f.Detail)
		}
	}
	if code := checkExitCode(got); code != verifyrunExitCouldNot {
		t.Errorf("exit = %d, want %d — could-not-check must dominate a plain failure", code, verifyrunExitCouldNot)
	}
}

func TestCheckExitCodesAreThreeDistinctValues(t *testing.T) {
	cases := []struct {
		name     string
		findings []checkFinding
		want     int
	}{
		{"all pass", []checkFinding{{"1", statePass, ""}, {"2", statePass, ""}}, verifyrunExitPass},
		{"a failure", []checkFinding{{"1", statePass, ""}, {"2", stateFail, ""}}, verifyrunExitFail},
		{"a gap", []checkFinding{{"1", statePass, ""}, {"2", stateCouldNotRun, ""}}, verifyrunExitCouldNot},
		{"both", []checkFinding{{"1", stateFail, ""}, {"2", stateCouldNotRun, ""}}, verifyrunExitCouldNot},
	}
	seen := map[int]bool{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkExitCode(tc.findings); got != tc.want {
				t.Errorf("exit = %d, want %d", got, tc.want)
			}
		})
		seen[tc.want] = true
	}
	if len(seen) != 3 {
		t.Fatalf("the table exercises %d distinct exit codes, want 3 — 1 and 2 must not collapse", len(seen))
	}
}

// TestCheckStaleWitnessIsNotPass pins the anti-laundering rule: editing a Verify
// row after running it must not leave a green witness behind.
func TestCheckStaleWitnessIsNotPass(t *testing.T) {
	verify := "| # | Command | Expect |\n|---|---|---|\n| 1 | `go test ./... -run Everything` | exit 0 |\n"
	evidence := witnessHeader + "\n| 1 | `true` | pass exit=0 | sha256:aaaaaaaaaaaa | 2026-08-13 | app[bot] @ 0000 |\n"
	got := checkWitnesses(verify, evidence)
	if len(got) != 1 || got[0].State != stateCouldNotRun {
		t.Fatalf("stale witness = %+v, want a single could-not-run finding", got)
	}
}

// TestCheckIgnoresProseEvidence: the Evidence sections already on main are prose
// tables. They must read as "no witness", never as a witness.
func TestCheckIgnoresProseEvidence(t *testing.T) {
	verify := "| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n"
	evidence := "| # | Result | Date | Runner |\n|---|---|---|---|\n| 1 | ran it, all green | 2026-08-01 | human:alex |\n"
	got := checkWitnesses(verify, evidence)
	if len(got) != 1 || got[0].State != stateCouldNotRun {
		t.Fatalf("prose Evidence = %+v, want could-not-run (no witness)", got)
	}
}

// ---------------------------------------------------------------------------
// The shipped fixtures — the positive control and its red run
// ---------------------------------------------------------------------------

// repoRootFromTest returns the repository root as seen from the statusgen
// package directory, which is where `go test` runs.
func repoRootFromTest(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestFixtureBriefPassRunsGreen(t *testing.T) {
	root := repoRootFromTest(t)
	verify, _, err := briefSections(filepath.Join(root, "statusgen/testdata/verifyrun/brief-pass.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := briefVerifyRows(verify)
	if len(rows) != 4 {
		t.Fatalf("fixture has %d Verify rows, want 4", len(rows))
	}
	ws := runWitnesses(root, rows, "test-runner", "", "0000", "2026-08-13", 60*time.Second, false)
	for _, w := range ws {
		if w.State != statePass {
			t.Errorf("row %s: %s (%s) — the positive-control fixture must run green at the repo root", w.ID, w.State, w.Note)
		}
	}
}

// TestFixtureBriefMissingWitnessIsRed is the "a check ships with proof it can
// fail" requirement, discharged: the shipped positive control must make --check
// exit 2, and it must exercise all three arms of that verdict.
func TestFixtureBriefMissingWitnessIsRed(t *testing.T) {
	root := repoRootFromTest(t)
	verify, evidence, err := briefSections(filepath.Join(root, "statusgen/testdata/verifyrun/brief-missing-witness.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := checkWitnesses(verify, evidence)
	if code := checkExitCode(got); code != verifyrunExitCouldNot {
		t.Fatalf("the positive control exited %d, want %d — if this ever goes green the check has stopped checking", code, verifyrunExitCouldNot)
	}
	states := map[string]string{}
	for _, f := range got {
		states[f.ID] = f.State
	}
	want := map[string]string{"1": statePass, "2": stateCouldNotRun, "3": stateCouldNotRun, "4": stateFail}
	for id, wantState := range want {
		if states[id] != wantState {
			t.Errorf("row %s: %q, want %q", id, states[id], wantState)
		}
	}
}

// ---------------------------------------------------------------------------
// Writing the witness back
// ---------------------------------------------------------------------------

func TestAppendWitnessTableAppendsRatherThanOverwrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "brief-01-x.md")
	original := "# Brief\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n\n" +
		"## Evidence\n| # | Command | Result | Output | Date | Runner |\n" +
		"|---|---|---|---|---|---|\n" +
		"| 1 | `true` | fail exit=1 | sha256:aaaaaaaaaaaa | 2026-08-01 | human:alex @ 0000 |\n\n" +
		"## Review\nGate: model.\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	w := witness{ID: "1", Command: "true", State: statePass, Exit: 0, OutHash: "bbbbbbbbbbbb",
		Date: "2026-08-13", Runner: "human:alex", Tree: "1111"}
	if err := appendWitnessTable(path, witnessTable([]witness{w})); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	// The earlier, RED run must still be there. A green re-run that erased it
	// would be editing the recorded basis of a past judgement.
	if !strings.Contains(got, "fail exit=1") {
		t.Error("the pre-existing witness was overwritten — Evidence is a log, not a slot")
	}
	if !strings.Contains(got, "sha256:bbbbbbbbbbbb") {
		t.Error("the new witness was not appended")
	}
	// It must land INSIDE the Evidence section, not after the next heading.
	evIdx := strings.Index(got, "## Evidence")
	revIdx := strings.Index(got, "## Review")
	newIdx := strings.Index(got, "sha256:bbbbbbbbbbbb")
	if !(evIdx < newIdx && newIdx < revIdx) {
		t.Errorf("witness landed outside the Evidence section (evidence=%d new=%d review=%d)", evIdx, newIdx, revIdx)
	}
	// And both runs must be readable by the shared Evidence parser.
	_, ev, err := briefSections(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(parseEvidenceRows(ev)["1"]); n != 2 {
		t.Errorf("parseEvidenceRows sees %d rows for id 1, want 2 (both runs)", n)
	}
}

func TestAppendWitnessTableRefusesWithoutAnEvidenceSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brief-01-x.md")
	if err := os.WriteFile(path, []byte("# Brief\n\n## Verify\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := appendWitnessTable(path, "| x |"); err == nil {
		t.Fatal("appending to a brief with no Evidence section must be an error, not a silent no-op")
	}
}

// ---------------------------------------------------------------------------
// Runner attribution — the security core
// ---------------------------------------------------------------------------

func TestRunnerFlagIsRefusedWithItsOwnMessage(t *testing.T) {
	for _, arg := range []string{"--runner=someone", "-runner", "--as", "--identity=x", "--attribution", "--who=me"} {
		out, errOut := captureVerifyrun(t, []string{arg, "--brief", "x.md"})
		if out.code != verifyrunExitUsageError {
			t.Errorf("%s: exit = %d, want %d", arg, out.code, verifyrunExitUsageError)
		}
		if !strings.Contains(errOut, "derived from the executing identity") {
			t.Errorf("%s: message = %q, want it to explain WHY the flag does not exist", arg, errOut)
		}
	}
}

func TestExecutingRunnerPrefersTheActionsIdentity(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_ACTOR", "assay-reviewer-app[bot]")
	got, _, ok := executingRunner(t.TempDir())
	if !ok || got != "assay-reviewer-app[bot]" {
		t.Fatalf("runner = (%q, %v), want the App slug verbatim", got, ok)
	}
}

func TestExecutingRunnerFallsBackToGitIdentity(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITHUB_ACTOR", "")
	root := t.TempDir()
	gitInit(t, root, "Alex Rivera", "alex@example.com")
	got, _, ok := executingRunner(root)
	if !ok || got != "human:alex" {
		t.Fatalf("runner = (%q, %v), want human:alex", got, ok)
	}
	// The token must be the shape the rest of the toolkit parses.
	if m := humanStampRe.FindStringSubmatch(" " + got); m == nil || m[1] != "alex" {
		t.Errorf("%q is not a parseable human stamp", got)
	}
}

func TestExecutingRunnerRecordsABotVerbatim(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITHUB_ACTOR", "")
	root := t.TempDir()
	gitInit(t, root, "assay-issue-loop-app[bot]", "1234+assay-issue-loop-app[bot]@users.noreply.github.com")
	got, _, ok := executingRunner(root)
	if !ok || got != "assay-issue-loop-app[bot]" {
		t.Fatalf("runner = (%q, %v), want the bot slug verbatim — a bot must not be rendered as human:", got, ok)
	}
	if strings.HasPrefix(got, "human:") {
		t.Error("a bot was recorded as a human")
	}
}

// TestExecutingRunnerFailsClosed: no derivable identity must yield NO runner, so
// the caller refuses rather than writing an unattributed witness.
func TestExecutingRunnerFailsClosed(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITHUB_ACTOR", "")
	t.Setenv("HOME", t.TempDir()) // no ~/.gitconfig to fall back on
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "absent"))
	t.Setenv("GIT_CONFIG_SYSTEM", filepath.Join(t.TempDir(), "absent"))
	root := t.TempDir()
	runGit(t, root, "init")
	if got, _, ok := executingRunner(root); ok {
		t.Fatalf("runner = %q, want a refusal — an unattributed witness is not a witness", got)
	}
}

// ---------------------------------------------------------------------------
// --lint NOTICE
// ---------------------------------------------------------------------------

func TestWitnessNoticesFireOnClosedBriefsWithoutWitnesses(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "wt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	brief := `---
brief: wt/01
title: A closed brief with no witness
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [284]
schema: brief-v1
authored: 2026-08-13 by fixture
sources: ["fixture"]
---

# Brief 01

## Verify
| # | Command | Expect |
|---|---------|--------|
| 1 | ` + "`true`" + ` | exit 0 |
| 2 | ` + "`false`" + ` | exit 1 |

## Evidence
| # | Result | Date | Runner |
|---|--------|------|--------|
| 1 | ran it, green | 2026-08-01 | human:alex |

## Review
Gate: model.
`
	if err := os.WriteFile(filepath.Join(dir, "brief-01-closed.md"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Stream{Name: "wt", Dir: dir, Root: root, Status: "active",
		Briefs: []Brief{{Num: "01", Status: "done"}}}

	notices := witnessNotices([]*Stream{s})
	if len(notices) != 1 {
		t.Fatalf("got %d notices, want 1: %v", len(notices), notices)
	}
	if !strings.Contains(notices[0], "01 (done, 2 of 2 rows)") {
		t.Errorf("notice = %q, want it to name the brief and BOTH unwitnessed rows (prose Evidence is not a witness)", notices[0])
	}

	// A brief still open is not the NOTICE's business — the witness is a
	// closure-time claim.
	s.Briefs[0].Status = "implemented"
	if n := witnessNotices([]*Stream{s}); len(n) != 0 {
		t.Errorf("an implemented brief produced %v, want no notices", n)
	}
}

func TestWitnessNoticesSilentWhenEveryRowIsWitnessed(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "wt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	brief := `---
brief: wt/01
title: A closed brief whose rows are witnessed
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [284]
schema: brief-v1
authored: 2026-08-13 by fixture
sources: ["fixture"]
---

# Brief 01

## Verify
| # | Command | Expect |
|---|---------|--------|
| 1 | ` + "`true`" + ` | exit 0 |

## Evidence
` + witnessHeader + `
| 1 | ` + "`true`" + ` | pass exit=0 | sha256:aaaaaaaaaaaa | 2026-08-13 | app[bot] @ 000000000000 |

## Review
Gate: model.
`
	if err := os.WriteFile(filepath.Join(dir, "brief-01-witnessed.md"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Stream{Name: "wt", Dir: dir, Root: root, Status: "active",
		Briefs: []Brief{{Num: "01", Status: "verified"}}}
	if n := witnessNotices([]*Stream{s}); len(n) != 0 {
		t.Errorf("a fully-witnessed brief produced %v, want no notices", n)
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

type verifyrunResult struct{ code int }

// captureVerifyrun runs the sub-command with stdout/stderr redirected to temp
// files and returns the exit code plus what landed on stderr.
func captureVerifyrun(t *testing.T, args []string) (verifyrunResult, string) {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "out")
	errPath := filepath.Join(t.TempDir(), "err")
	out, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errF, err := os.Create(errPath)
	if err != nil {
		t.Fatal(err)
	}
	defer errF.Close()
	code := runVerifyrun(args, out, errF)
	errF.Sync()
	raw, err := os.ReadFile(errPath)
	if err != nil {
		t.Fatal(err)
	}
	return verifyrunResult{code}, string(raw)
}

// gitInit scaffolds a repo with a pinned identity. It reuses gitinfo_test.go's
// runGit rather than adding a second one.
func gitInit(t *testing.T, root, name, email string) {
	t.Helper()
	runGit(t, root, "init")
	runGit(t, root, "config", "user.name", name)
	runGit(t, root, "config", "user.email", email)
}

// ---------------------------------------------------------------------------
// Shell bootstrap failure — issue #1418
// ---------------------------------------------------------------------------
//
// The Windows-specific behaviour (the WSL-launcher stderr signature, the shell
// probe, the Git-for-Windows / override shell selection) is exercised here
// ENTIRELY through a fake `bash` on PATH. No live Windows/WSL environment is used
// or available; the fake reproduces exactly what the WSL launcher does when no
// distro is installed — exit 1 with `CreateProcessCommon: execvpe(/bin/bash)
// failed` BEFORE the intended command runs.

// withFakeBashOnPath writes an executable `bash` whose body is `script` into a
// fresh temp dir, prepends that dir to PATH for the test (restored automatically),
// and returns the dir. POSIX-only: the interception relies on PATH resolution and
// a `#!/bin/sh` shebang, so it is skipped on Windows itself — which is fine,
// because it is the Windows CODE PATH that is under test, reproduced on a POSIX
// host, not a Windows host.
func withFakeBashOnPath(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake-bash-on-PATH interception is POSIX-only; the Windows code path is exercised through this fake on non-Windows hosts")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bash"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// TestRunWitnesses_WSLLauncher_BootstrapIsCouldNotRun is the core issue-1418
// regression. A `bash` on PATH that is really the Windows WSL launcher with no
// distro installed exits 1 with a launcher error BEFORE the row's own command
// runs. verifyrun must record every such row as could-not-run — never as an
// ordinary `fail exit=1`, which a human or closure process would then have to
// manually roll back — and it must NOT write a witness that claims a command ran.
func TestRunWitnesses_WSLLauncher_BootstrapIsCouldNotRun(t *testing.T) {
	withFakeBashOnPath(t, "#!/bin/sh\n"+
		"echo 'bash: CreateProcessCommon:669: execvpe(/bin/bash) failed: No such file or directory' 1>&2\n"+
		"exit 1\n")

	rows := []verifyRow{
		{ID: "1", Command: "go test ./...", Expect: "exit 0", Class: classCheck, Classed: false},
		{ID: "2", Command: "grep -c foo bar", Expect: "exit 0", Class: classCheck, Classed: false},
	}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)

	for _, w := range ws {
		if w.State != stateCouldNotRun {
			t.Errorf("row %s: state %q, want %q — a shell that never bootstrapped is could-not-run, not a product-check failure", w.ID, w.State, stateCouldNotRun)
		}
		if w.State == stateFail || w.State == statePass {
			t.Errorf("row %s: recorded %q — the WSL launcher exited before the row ran; nothing may claim it ran", w.ID, w.State)
		}
		if !strings.Contains(w.Note, "bootstrap") {
			t.Errorf("row %s: note %q does not explain the bootstrap failure", w.ID, w.Note)
		}
	}

	// The rendered witness table must not claim any command ran: no pass/fail
	// result cell may appear, only could-not-run.
	table := witnessTable(ws)
	if strings.Contains(table, "pass exit=") || strings.Contains(table, "fail exit=") {
		t.Errorf("witness table claims a command ran (must be could-not-run only):\n%s", table)
	}

	// The low-level executor classifies it the same way.
	if got := runVerifyCommand(t.TempDir(), "go test ./...", 30*time.Second); !got.couldNotRun {
		t.Errorf("runVerifyCommand under a WSL-launcher bash: %+v, want could-not-run (never fail)", got)
	}
}

// TestRunWitnesses_ProbesTheShellOncePerRunNotPerRow pins the cost contract: the
// shell bootstrap probe fires exactly ONCE per run (before any row's own command),
// not once per row — O(rows) probes would add real subprocess overhead. A counting
// fake `bash` logs every invocation's LAST argument; the probe's is the fixed
// `exit 0`, which isolates it from the rows' own commands.
func TestRunWitnesses_ProbesTheShellOncePerRunNotPerRow(t *testing.T) {
	dir := withFakeBashOnPath(t, "#!/bin/sh\n"+
		"last=\n"+
		"for a in \"$@\"; do last=$a; done\n"+
		"printf '%s\\n' \"$last\" >> \"$FAKE_BASH_LOG\"\n"+
		"exit 0\n")
	log := filepath.Join(dir, "invocations.log")
	t.Setenv("FAKE_BASH_LOG", log)

	rows := []verifyRow{
		{ID: "1", Command: "row-one-command", Expect: "exit 0", Class: classCheck, Classed: false},
		{ID: "2", Command: "row-two-command", Expect: "exit 0", Class: classCheck, Classed: false},
		{ID: "3", Command: "row-three-command", Expect: "exit 0", Class: classCheck, Classed: false},
	}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if len(ws) != 3 {
		t.Fatalf("got %d witnesses, want 3", len(ws))
	}

	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("reading the invocation log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	probes := 0
	for _, l := range lines {
		if strings.TrimSpace(l) == "exit 0" {
			probes++
		}
	}
	if probes != 1 {
		t.Errorf("shell probed %d time(s), want exactly 1 (one probe per run, not one per row); invocation log:\n%s", probes, strings.Join(lines, "\n"))
	}
	// And the probe must come FIRST — before any row's own command runs.
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "exit 0" {
		first := ""
		if len(lines) > 0 {
			first = lines[0]
		}
		t.Errorf("first shell invocation was %q, want the probe (`exit 0`) ahead of any row", first)
	}
}

// TestRunWitnesses_RealBashUnchanged guards the hard constraint that a working
// bash on PATH runs every row exactly as before — the probe adds one subprocess
// but changes no verdict. It uses the test-runner's own real bash (no fake): a
// passing row stays pass, and a genuinely failing row (`false`) stays fail, never
// could-not-run.
func TestRunWitnesses_RealBashUnchanged(t *testing.T) {
	rows := []verifyRow{
		{ID: "1", Command: "true", Expect: "exit 0", Class: classCheck, Classed: false},
		{ID: "2", Command: "false", Expect: "exit 0", Class: classCheck, Classed: false},
	}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if ws[0].State != statePass {
		t.Errorf("row 1 (`true`): %q, want pass — a working bash must run rows as before", ws[0].State)
	}
	if ws[1].State != stateFail {
		t.Errorf("row 2 (`false`): %q, want fail — a genuine non-zero exit is a failure, never could-not-run", ws[1].State)
	}
	if !strings.Contains(witnessTable(ws), "pass exit=0") {
		t.Error("a passing row was not recorded in the witness table — the witness must still be appended on the happy path")
	}
}

// ---------------------------------------------------------------------------
// Per-row shell dispatch — issue #1424
// ---------------------------------------------------------------------------
//
// A Verify row is executed under the shell it DECLARES (the optional `Shell`
// column: sh/cmd/pwsh, default sh). Some rows are authored in native-Windows
// syntax (`findstr /c:"…" docs\streams\…\spec.md`) that only means what the
// author intended under cmd.exe: under bash the quotes and backslash path are
// interpreted before the Windows tool sees them, so the row fails with a
// bash-level error while the identical row passes under `cmd /c`.
//
// Windows itself is UNAVAILABLE in this environment. As with the issue-#1418
// shell tests, the Windows behaviour is exercised ENTIRELY through fake
// interpreters on PATH plus a simulated OS (verifyOS), never a live Windows run:
// the DISPATCH (which shell a row is routed to) and the exit-code read are what
// is proven, not cmd.exe's own findstr implementation.

// fakeExecDir returns a fresh temp dir prepended to PATH for the test (restored
// automatically). POSIX-only: the interception relies on PATH resolution and a
// `#!/bin/sh` shebang, so it skips on Windows itself — it is the Windows CODE
// PATH under test, reproduced on a POSIX host, not a Windows host.
func fakeExecDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake-interpreter-on-PATH interception is POSIX-only; the Windows dispatch is exercised through the fake on non-Windows hosts")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// writeFakeExec writes an executable `name` with body `script` into dir.
func writeFakeExec(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// withVerifyOS overrides the OS the shell-availability policy is evaluated
// against (verifyOS), restoring it after the test. It lets a POSIX host exercise
// both the Windows `cmd`/`pwsh` dispatch and the off-Windows could-not-run path.
func withVerifyOS(t *testing.T, goos string) {
	t.Helper()
	saved := verifyOS
	verifyOS = goos
	t.Cleanup(func() { verifyOS = saved })
}

// TestVerifyRow_ShellColumn_ParsesAndDefaults pins the grammar: a `Shell` column
// resolves each row to sh/cmd/pwsh, an empty cell defaults to sh, and a table
// with NO `Shell` column resolves every row to sh — byte-for-byte the inherited
// corpus's behaviour (zero silent change for unmarked rows).
func TestVerifyRow_ShellColumn_ParsesAndDefaults(t *testing.T) {
	section := strings.Join([]string{
		"| # | Shell | Command | Expect |",
		"|---|-------|---------|--------|",
		"| 1 |       | `true`  | exit 0 |",
		`| 2 | cmd   | ` + "`findstr /c:\"x\" a\\b.md`" + ` | exit 0 |`,
		"| 3 | pwsh  | `Get-Content a` | exit 0 |",
	}, "\n")
	rows := briefVerifyRows(section)
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	want := []string{rowShellSh, rowShellCmd, rowShellPwsh}
	for i, w := range want {
		if rows[i].Shell != w {
			t.Errorf("row %d shell=%q, want %q", i+1, rows[i].Shell, w)
		}
	}

	legacy := strings.Join([]string{
		"| # | Command | Expect |",
		"|---|---------|--------|",
		"| 1 | `true`  | exit 0 |",
	}, "\n")
	lrows := briefVerifyRows(legacy)
	if len(lrows) != 1 || lrows[0].Shell != rowShellSh {
		t.Fatalf("legacy table with no Shell column: row shell=%q, want sh (backward compatible)", lrows[0].Shell)
	}
}

// TestRunWitnesses_CmdRow_BashFailsCmdPasses is the core issue-1424 regression
// AND the fail-first pairing. The SAME native-Windows `findstr` row:
//   - UNMARKED (defaults to sh) runs under bash and records fail exit=1 — the
//     defect (a fake `findstr` stands in for the real one choking on args bash
//     mangled before it ever saw them);
//   - marked `cmd` is dispatched to cmd (a fake cmd standing in for cmd.exe) and
//     passes, with the authored command reaching cmd INTACT (a dispatch, never a
//     rewrite).
func TestRunWitnesses_CmdRow_BashFailsCmdPasses(t *testing.T) {
	dir := fakeExecDir(t)
	// Fake Windows findstr: always exits 1 — the real findstr can never match once
	// bash has stripped the quotes and collapsed the backslash path.
	writeFakeExec(t, dir, "findstr", "#!/bin/sh\nexit 1\n")
	// Fake cmd: logs the command it was handed, exits FAKE_CMD_EXIT (default 0).
	writeFakeExec(t, dir, "cmd", "#!/bin/sh\n"+
		"last=\nfor a in \"$@\"; do last=$a; done\n"+
		"printf '%s\\n' \"$last\" >> \"$FAKE_CMD_LOG\"\n"+
		"exit \"${FAKE_CMD_EXIT:-0}\"\n")
	log := filepath.Join(dir, "cmd.log")
	t.Setenv("FAKE_CMD_LOG", log)
	withVerifyOS(t, "windows")

	const findstr = `findstr /c:"does not rotate" docs\streams\x\spec.md`

	// Fail-first: the SAME row, UNMARKED (shell defaults to sh → bash), fails.
	unmarked := []verifyRow{{ID: "1", Command: findstr, Expect: "exit 0", Class: classCheck, Shell: rowShellSh}}
	uw := runWitnesses(t.TempDir(), unmarked, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if uw[0].State != stateFail {
		t.Fatalf("unmarked findstr row under bash: state %q, want fail (the defect issue #1424 fixes) — note %q", uw[0].State, uw[0].Note)
	}

	// Marked cmd: dispatched to cmd, passes.
	marked := []verifyRow{{ID: "1", Command: findstr, Expect: "exit 0", Class: classCheck, Shell: rowShellCmd}}
	mw := runWitnesses(t.TempDir(), marked, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if mw[0].State != statePass {
		t.Fatalf("findstr row marked cmd: state %q, want pass — note %q", mw[0].State, mw[0].Note)
	}
	// The witness records WHICH shell actually ran the row.
	if !strings.Contains(mw[0].Note, "ran under `cmd`") {
		t.Errorf("witness note %q does not record that the row ran under cmd", mw[0].Note)
	}
	// The authored command reached cmd intact — a dispatch, not a rewrite.
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("reading cmd log: %v", err)
	}
	if !strings.Contains(string(raw), findstr) {
		t.Errorf("cmd was not handed the authored command intact; log:\n%s", raw)
	}
}

// TestRunWitnesses_CmdRow_NonWindows_CouldNotRun asserts a `cmd`-marked row on a
// simulated non-Windows run is could-not-run WITH the unavailable-shell reason,
// never a product `fail` and never a silent rewrite into another shell.
func TestRunWitnesses_CmdRow_NonWindows_CouldNotRun(t *testing.T) {
	withVerifyOS(t, "linux")
	rows := []verifyRow{{ID: "1", Command: `findstr /c:"x" a\b.md`, Expect: "exit 0", Class: classCheck, Shell: rowShellCmd}}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if ws[0].State == stateFail || ws[0].State == statePass {
		t.Fatalf("cmd row on non-Windows recorded %q — a shell the OS does not provide is could-not-run, never a product verdict", ws[0].State)
	}
	if ws[0].State != stateCouldNotRun {
		t.Fatalf("cmd row on non-Windows: state %q, want could-not-run", ws[0].State)
	}
	if !strings.Contains(ws[0].Note, "not available on this OS") {
		t.Errorf("could-not-run note %q does not name the unavailable-shell reason", ws[0].Note)
	}
}

// TestRunWitnesses_CmdRow_ExitCodeReadFaithfully guards that a `cmd` row's exit
// code is read from the process, not dropped or misread through the POSIX-shell
// 126/127 heuristics: a cmd that exits 1 makes the row fail, exit=1 recorded.
func TestRunWitnesses_CmdRow_ExitCodeReadFaithfully(t *testing.T) {
	dir := fakeExecDir(t)
	writeFakeExec(t, dir, "cmd", "#!/bin/sh\nexit \"${FAKE_CMD_EXIT:-0}\"\n")
	t.Setenv("FAKE_CMD_EXIT", "1")
	withVerifyOS(t, "windows")

	rows := []verifyRow{{ID: "1", Command: `some-windows-check`, Expect: "exit 0", Class: classCheck, Shell: rowShellCmd}}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if ws[0].State != stateFail {
		t.Fatalf("cmd row whose cmd exits 1: state %q, want fail (exit code read faithfully) — note %q", ws[0].State, ws[0].Note)
	}
	if ws[0].Exit != 1 {
		t.Errorf("recorded exit %d, want 1 — cmd's own exit code must be preserved", ws[0].Exit)
	}
}

// TestRunWitnesses_UnmarkedShellUnchanged is the hard backward-compat guard: an
// unmarked row (Shell empty, the whole inherited corpus) runs under bash exactly
// as before — a passing row passes, a genuinely failing row fails, none becomes
// could-not-run because of the new shell plumbing.
func TestRunWitnesses_UnmarkedShellUnchanged(t *testing.T) {
	rows := []verifyRow{
		{ID: "1", Command: "true", Expect: "exit 0", Class: classCheck, Shell: rowShellSh},
		{ID: "2", Command: "false", Expect: "exit 0", Class: classCheck, Shell: ""}, // empty resolves to sh
	}
	ws := runWitnesses(t.TempDir(), rows, "human:tester", "", "0000", "2026-09-21", 30*time.Second, false)
	if ws[0].State != statePass {
		t.Errorf("row 1 (`true`, unmarked): %q, want pass", ws[0].State)
	}
	if ws[1].State != stateFail {
		t.Errorf("row 2 (`false`, empty shell cell): %q, want fail — an empty cell is sh, unchanged", ws[1].State)
	}
}
