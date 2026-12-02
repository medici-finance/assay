package main

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// verifyStageRow runs a piped Verify row and judges it against expect, the way
// runWitnesses does: one run, one verdict.
func verifyStageRow(t *testing.T, command, expect string) (state, note string, res runResult) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("PIPESTATUS needs a POSIX shell")
	}
	res = runVerifyCommand(t.TempDir(), command, 30*time.Second)
	if res.couldNotRun {
		t.Fatalf("row did not run: %+v", res)
	}
	state, note = parseExpect(expect).verdict(res)
	return state, note, res
}

// A count-floor row whose upstream stage failed while the last stage counted
// nothing is could-not-run: the same `0` a real regression leaves, but no test
// is shown to have failed.
//
// regression: #5826
func TestPipedCountRowUpstreamFailureIsCouldNotRun(t *testing.T) {
	// The command under test stops before it runs anything, as `go test` does on
	// a module it cannot resolve.
	state, note, res := verifyStageRow(t,
		`(echo 'go: module cache missing' >&2; exit 1) 2>&1 \| grep -cE -e 'family.*6 manifests' -e 'team.*2 manifests'`,
		"≥ 3")
	if res.exit != 1 {
		t.Fatalf("exit = %d, want 1 (grep -c exits 1 on a zero count)", res.exit)
	}
	if state != stateCouldNotRun {
		t.Fatalf("state = %q (%s), want %q", state, note, stateCouldNotRun)
	}
	// The witness names which stage failed.
	for _, want := range []string{"stage 1 of 2 exited 1", "stage exits 1,1"} {
		if !strings.Contains(note, want) {
			t.Errorf("note %q does not contain %q", note, want)
		}
	}
	// A second instance of the class, at a shape the first fixture does not touch:
	// a different upstream command failing a different way, same zero count.
	state2, note2, _ := verifyStageRow(t, `cat no-such-file-5826 2>&1 \| grep -c zzzz`, "≥ 1")
	if state2 != stateCouldNotRun || !strings.Contains(note2, "stage exits 1,1") {
		t.Errorf("second instance: state = %q (%s), want could-not-run naming the stages", state2, note2)
	}
	row := witness{ID: "3", Command: "c", State: state, Exit: res.exit, Note: note}.row()
	if !strings.Contains(row, "could-not-run exit=1") || !strings.Contains(row, "stage exits 1,1") {
		t.Errorf("witness row %q must carry the state and the stage statuses", row)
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
	res := runResult{exit: 1, output: []byte("0\n"), stages: []int{1, 1}}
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
