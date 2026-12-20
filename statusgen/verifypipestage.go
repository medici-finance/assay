package main

// Per-stage exit statuses for a piped Verify row (#5826).
//
// THE PROBLEM. A row shaped `go test ... 2>&1 | grep -cE ...` (Expect `≥ 3`) runs
// under `bash -o pipefail`, so the row's one exit code is the LAST non-zero stage's.
// When the upstream command could not be run at all, grep matches nothing, prints
// `0` and exits 1, and the pipeline exits 1. The runner saw one exit code and one
// `0`, and recorded `fail`, the same record a real regression gets.
//
// THE MECHANISM. The row's shell is given an EXIT trap that writes bash's
// PIPESTATUS array (the stage statuses of the last pipeline it ran) to a file the
// runner owns. The runner reads it back and passes it to the verdict.
//
// THE RULE IS NARROW ON PURPOSE. Only an upstream stage that exited 126 or 127 moves
// a zero-count row to could-not-run. Those are the two statuses a POSIX shell gives a
// command it could not execute (126) or could not find (127), the same two
// classifyRowRun already reads as "the shell never ran the check". Every other
// non-zero upstream status stays fail: `go test` exits 1 both when a module cannot
// resolve and when a test runs and fails, and a filter such as `grep` exits 1 on a
// real no-match, so a status of 1 cannot show that the command under test did not
// run (security S1, correctness F1 on #8066).
//
// A stage record is a CLAIM THE RUNNER CHECKS, not a trusted input: it is used only
// when the pipefail fold of its stages equals the exit the shell really returned,
// so a record left by an earlier pipeline (`... | cat; exit 7`), a row that
// replaced the trap, or one that `exec`ed away (no trap ran) reads as UNKNOWN and
// the row is judged exactly as before.

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// pipeProbe is one row's stage-status file. A nil probe does nothing: every method
// is nil-safe so the caller needs no branch where the probe could not be made.
type pipeProbe struct{ path string }

// newPipeProbe makes the file the trap writes, under dir (the row's own scratch
// in an admitted run; "" is the runner's temp directory). nil when it cannot be
// made, or on Windows, where a bash path from Go is not a path bash reads.
func newPipeProbe(dir string) *pipeProbe {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.CreateTemp(dir, "verifyrun-stages-*")
	if err != nil {
		return nil
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return nil
	}
	return &pipeProbe{path: f.Name()}
}

// wrap prefixes command with the variable and EXIT trap. The prefix ends in `; `,
// not a newline, so a shell message that names `line 1` still names it.
func (p *pipeProbe) wrap(command string) string {
	if p == nil {
		return command
	}
	return "__assay_stages=" + shellQuoteArg(p.path) +
		`; trap '{ echo "${PIPESTATUS[*]}" >"$__assay_stages"; } 2>/dev/null' EXIT; ` + command
}

// stages reads the recorded statuses back; nil means unknown. exit is the code the
// shell returned, which the record must reproduce under pipefail to be believed.
func (p *pipeProbe) stages(exit int) []int {
	if p == nil {
		return nil
	}
	b, err := os.ReadFile(p.path)
	if err != nil {
		return nil
	}
	return parseStages(string(b), exit)
}

func (p *pipeProbe) close() {
	if p != nil {
		_ = os.Remove(p.path) // best effort: a leftover temp file is harmless
	}
}

// parseStages reads a space-separated status list and returns it only when its
// pipefail fold (the last non-zero status, else 0) equals exit.
func parseStages(raw string, exit int) []int {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return nil
	}
	out := make([]int, 0, len(fields))
	fold := 0
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 || n > 255 {
			return nil
		}
		out = append(out, n)
		if n != 0 {
			fold = n
		}
	}
	if fold != exit {
		return nil
	}
	return out
}

// shellCouldNotRun reports whether status is one a POSIX shell gives a command it
// could not execute (126) or could not find (127).
func shellCouldNotRun(status int) bool { return status == 126 || status == 127 }

// upstreamStageNotRun reports the first stage BEFORE the last that exited 126 or
// 127, as a 1-based index. ok is false for a single command, an unknown record,
// or a pipeline whose upstream stages exited any other way, 1 included.
func upstreamStageNotRun(stages []int) (idx, code int, ok bool) {
	for i := 0; i+1 < len(stages); i++ {
		if shellCouldNotRun(stages[i]) {
			return i + 1, stages[i], true
		}
	}
	return 0, 0, false
}

// upstreamNotRunNote is the could-not-run note for a count-floor row whose last
// stage counted nothing after an upstream stage exited 126 or 127. It states the
// statuses the runner read and what the shell's status means, and nothing more.
func upstreamNotRunNote(stages []int, minCount int) (string, bool) {
	idx, code, ok := upstreamStageNotRun(stages)
	if !ok {
		return "", false
	}
	parts := make([]string, len(stages))
	for i, s := range stages {
		parts[i] = strconv.Itoa(s)
	}
	meaning := "execute"
	if code == 127 {
		meaning = "find"
	}
	return fmt.Sprintf("pipeline stage %d of %d exited %d (stage exits %s) and the last stage counted 0 against a minimum of %d: exit %d is the status a POSIX shell gives a command it could not %s",
		idx, len(stages), code, strings.Join(parts, ","), minCount, code, meaning), true
}
