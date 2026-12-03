package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// verifyStageRow runs a piped Verify row and judges it against expect, the way
// runWitnesses does: one run, one verdict.
func verifyStageRow(t *testing.T, command, expect string) (state, note string, res runResult) {
	t.Helper()
	return verifyStageRowIn(t, t.TempDir(), command, expect)
}

// verifyStageRowIn is verifyStageRow with the row run from root.
func verifyStageRowIn(t *testing.T, root, command, expect string) (state, note string, res runResult) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("PIPESTATUS needs a POSIX shell")
	}
	res = runVerifyCommand(root, command, 60*time.Second)
	if res.couldNotRun {
		t.Fatalf("row did not run: %+v", res)
	}
	state, note = parseExpect(expect).verdict(res)
	return state, note, res
}

// A count-floor row whose last stage counted nothing after an upstream stage
// exited 127 (not found) or 126 (not executable) is could-not-run: the shell
// reported that it never ran that command.
//
// regression: #5826
func TestPipedCountRowUpstreamFailureIsCouldNotRun(t *testing.T) {
	state, note, res := verifyStageRow(t,
		`no-such-command-5826 2>&1 \| grep -cE -e 'family.*6 manifests' -e 'team.*2 manifests'`,
		"≥ 3")
	if res.exit != 1 {
		t.Fatalf("exit = %d, want 1 (grep -c exits 1 on a zero count)", res.exit)
	}
	if state != stateCouldNotRun {
		t.Fatalf("state = %q (%s), want %q", state, note, stateCouldNotRun)
	}
	// The witness names which stage exited how, and what that status means.
	for _, want := range []string{"stage 1 of 2 exited 127", "stage exits 127,1", "could not find"} {
		if !strings.Contains(note, want) {
			t.Errorf("note %q does not contain %q", note, want)
		}
	}
	// A second instance of the class: a command found but not executable (126).
	state2, note2, _ := verifyStageRow(t, `: >notexec; ./notexec 2>&1 \| grep -c zzzz`, "≥ 1")
	if state2 != stateCouldNotRun || !strings.Contains(note2, "stage exits 126,1") || !strings.Contains(note2, "could not execute") {
		t.Errorf("exit 126: state = %q (%s), want could-not-run naming the stages", state2, note2)
	}
	row := witness{ID: "3", Command: "c", State: state, Exit: res.exit, Note: note}.row()
	if !strings.Contains(row, "could-not-run exit=1") || !strings.Contains(row, "stage exits 127,1") {
		t.Errorf("witness row %q must carry the state and the stage statuses", row)
	}
}

// A real `go test` whose test runs and fails exits 1, the same status as a
// module that cannot resolve. Piped to a count of its own PASS line, the row
// must record fail: exit 1 does not show the test never ran.
//
// regression: #5826
func TestGoTestFatalUpstreamStaysFail(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PIPESTATUS needs a POSIX shell")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("go is not on PATH, so this guard cannot run: %v", err)
	}
	mod := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":        "module example.test/fatal\n\ngo 1.21\n",
		"fatal_test.go": "package fatal\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) { t.Fatal(\"planted failure\") }\n",
	} {
		if err := os.WriteFile(filepath.Join(mod, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Precondition: the module builds and its test runs and fails. Without this,
	// a module that could not build would also give stages [1 1].
	pre := exec.Command("go", "test", ".", "-count=1", "-v")
	pre.Dir, pre.Env = mod, append(os.Environ(), "GOWORK=off")
	if out, err := pre.CombinedOutput(); err == nil || !strings.Contains(string(out), "planted failure") || !strings.Contains(string(out), "--- FAIL: TestX") {
		t.Fatalf("the planted test did not run and fail (err %v): %s", err, out)
	}
	for _, c := range []struct{ command, expect string }{
		{`GOWORK=off go test . -run '^TestX$' -count=1 -v 2>&1 \| grep -c '^--- PASS: TestX'`, "≥ 1"},
		{`GOWORK=off go test . -count=1 -v 2>&1 \| grep -cE '^--- PASS'`, "≥ 3"},
	} {
		state, note, res := verifyStageRowIn(t, mod, c.command, c.expect)
		if len(res.stages) != 2 || res.stages[0] != 1 || res.stages[1] != 1 {
			t.Fatalf("%s: stages = %v, want [1 1] (output %q)", c.command, res.stages, res.output)
		}
		if state != stateFail {
			t.Errorf("%s: state = %q (%s), want %q: the test ran and failed", c.command, state, note, stateFail)
		}
	}
}

// A filter stage that matched nothing exits 1. The count of 0 is a real
// absence, so the row stays fail.
//
// regression: #5826
func TestFilterNoMatchUpstreamStaysFail(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("nothing here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		command string
		stages  []int
	}{
		{`grep -rn 'assay.roster.trust' . \| wc -l`, []int{1, 0}},
		{`printf x \| grep zzz \| wc -l`, []int{0, 1, 0}},
		{`(printf -- '--- FAIL: TestManifest\nFAIL\n'; exit 1) 2>&1 \| grep -c '^--- PASS'`, []int{1, 1}},
	} {
		state, note, res := verifyStageRowIn(t, root, c.command, "≥ 1")
		if fmt.Sprint(res.stages) != fmt.Sprint(c.stages) {
			t.Fatalf("%s: stages = %v, want %v", c.command, res.stages, c.stages)
		}
		if state != stateFail {
			t.Errorf("%s: state = %q (%s), want %q: an upstream exit of 1 stays fail", c.command, state, note, stateFail)
		}
	}
}

// Upstream succeeded and the count fell short: a real fail, as before.
//
// regression: #5826
func TestPipedCountRowUpstreamSuccessStaysFail(t *testing.T) {
	state, note, _ := verifyStageRow(t,
		`printf 'unrelated\n' \| grep -cE 'family.*6 manifests'`, "≥ 3")
	if state != stateFail {
		t.Fatalf("state = %q (%s), want %q: every upstream stage succeeded", state, note, stateFail)
	}
}

// Upstream failed but the last stage counted something: the command did run, so
// a count under the floor stays a fail.
//
// regression: #5826
func TestPipedCountRowUpstreamFailureWithPartialCountStaysFail(t *testing.T) {
	state, note, _ := verifyStageRow(t,
		`(echo family 6 manifests; exit 1) \| grep -cE 'family'`, "≥ 3")
	// grep counts 1 line (below 3) and exits 0, so the pipeline exit is the left
	// stage's 1.
	if state != stateFail {
		t.Fatalf("state = %q (%s), want %q: the last stage reported a non-zero count", state, note, stateFail)
	}
}

// A pipeline that meets its floor still passes, and a non-count piped row keeps
// its pre-existing verdict.
func TestPipedRowsOutsideTheClassAreUnchanged(t *testing.T) {
	if state, note, _ := verifyStageRow(t, `printf 'a\nb\nc\n' \| grep -c .`, "≥ 3"); state != statePass {
		t.Errorf("met floor: state = %q (%s), want pass", state, note)
	}
	// No count floor in Expect: an upstream failure is an ordinary fail.
	if state, note, _ := verifyStageRow(t, `(exit 1) \| cat`, "exit 0"); state != stateFail {
		t.Errorf("no count floor: state = %q (%s), want fail", state, note)
	}
	// A single command (one stage) is never reclassified.
	if state, note, _ := verifyStageRow(t, `grep -c nothing /dev/null`, "≥ 3"); state != stateFail {
		t.Errorf("single stage: state = %q (%s), want fail", state, note)
	}
}

// A record that does not reproduce the shell's own exit is not believed: the
// last pipeline ran earlier than a later `exit 7`.
//
// regression: #5826
func TestStaleStageRecordIsUnknown(t *testing.T) {
	_, _, res := verifyStageRow(t, `(exit 4) \| cat; exit 7`, "exit 7")
	if res.exit != 7 {
		t.Fatalf("exit = %d, want 7", res.exit)
	}
	if res.stages != nil {
		t.Errorf("stages = %v, want nil: the recorded pipeline is not the one that decided the exit", res.stages)
	}
}

func TestParseStagesFoldsLikePipefail(t *testing.T) {
	cases := []struct {
		raw  string
		exit int
		want []int
	}{
		{"1 1", 1, []int{1, 1}},
		{"0 1", 1, []int{0, 1}},
		{"3 0", 3, []int{3, 0}},
		{"0 0", 0, []int{0, 0}},
		{"3 1", 1, []int{3, 1}},
		{"1 1", 7, nil}, // does not reproduce the exit
		{"", 0, nil},
		{"a b", 0, nil},
		{"256", 0, nil},
	}
	for _, c := range cases {
		got := parseStages(c.raw, c.exit)
		if len(got) != len(c.want) {
			t.Errorf("parseStages(%q, %d) = %v, want %v", c.raw, c.exit, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("parseStages(%q, %d) = %v, want %v", c.raw, c.exit, got, c.want)
			}
		}
	}
}

// A row is never promoted by the record: the reclassification only moves a fail
// to could-not-run, and a result whose exit matched Expect is judged as before.
func TestStageRecordNeverCreatesAPass(t *testing.T) {
	res := runResult{exit: 1, output: []byte("0\n"), stages: []int{127, 1}}
	for _, expect := range []string{"≥ 3", "exit 0; ≥ `1`", "exit 0; output ≥ 2"} {
		if got, _ := parseExpect(expect).verdict(res); got == statePass {
			t.Errorf("Expect %q turned a failed pipeline into a pass", expect)
		}
	}
	// Expect names exit 1 itself: the record plays no part.
	if got, _ := parseExpect("exit 1; ≥ 3").verdict(res); got != stateFail {
		t.Errorf("an expected non-zero exit with a short count = %q, want fail", got)
	}
}

// An admitted run's stage file lives in the row's own scratch, not the runner's
// temp directory, and goes with it when the row ends (security S3 on #8066).
//
// regression: #5826
func TestAdmittedRowStageFileInScratch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PIPESTATUS needs a POSIX shell")
	}
	plan := resolveShellPlan()
	plan.rowScratch = t.TempDir()
	res := runVerifyCommandWith(t.TempDir(),
		`case "$__assay_stages" in "$TMPDIR"/*|"$HOME"/*) ;; "${TMPDIR%/tmp}"/*) echo inrow ;; esac; no-such-command-5826 2>&1 \| grep -c zzzz`,
		30*time.Second, nil, plan, rowShellSh)
	if fmt.Sprint(res.stages) != "[127 1]" {
		t.Fatalf("stages = %v, want [127 1] (output %q)", res.stages, res.output)
	}
	if !strings.Contains(string(res.output), "inrow") {
		t.Errorf("the stage file is not directly under the row's scratch (output %q)", res.output)
	}
	if left, _ := os.ReadDir(plan.rowScratch); len(left) != 0 {
		t.Errorf("row scratch not emptied: %v", left)
	}
}
