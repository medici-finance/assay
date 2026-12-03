package main

// Per-stage exit statuses for a piped Verify row (#5826).
//
// THE PROBLEM. A row shaped `go test ... 2>&1 | grep -cE ...` (Expect `≥ 3`) runs
// under `bash -o pipefail`, so the row's one exit code is the LAST non-zero stage's.
// When `go test` stops before running a test (a module that cannot resolve), grep
// matches nothing, prints `0` and exits 1, and the pipeline exits 1 either way. The
// runner saw one exit code and one `0`, and recorded `fail` — the same record a
// real regression gets, though no test ran.
//
// THE MECHANISM. The row's shell is given an EXIT trap that writes bash's
// PIPESTATUS array (the stage statuses of the last pipeline it ran) to a file the
// runner owns. The runner reads it back and passes it to the verdict, which
// separates "an upstream stage failed and the last stage found nothing" (the
// command under test did not demonstrably run: could-not-run) from "every upstream
// stage succeeded and the count fell short" (a real fail).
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

// newPipeProbe makes the file the trap writes. nil when it cannot be made, or on
// Windows, where a bash path from Go is not a path bash reads.
func newPipeProbe() *pipeProbe {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.CreateTemp("", "verifyrun-stages-*")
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

// upstreamStageFailed reports the first stage BEFORE the last that exited
// non-zero, as a 1-based index. ok is false for a single command, an unknown
// record, or a pipeline whose every upstream stage succeeded.
func upstreamStageFailed(stages []int) (idx, code int, ok bool) {
	for i := 0; i+1 < len(stages); i++ {
		if stages[i] != 0 {
			return i + 1, stages[i], true
		}
	}
	return 0, 0, false
}

// upstreamNeverReported is the could-not-run note for a count-floor row whose
// pipeline had an upstream stage fail while the last stage counted nothing. The
// stage statuses are named so the Evidence cell shows which stage failed.
func upstreamNeverReported(stages []int, minCount int) (string, bool) {
	idx, code, ok := upstreamStageFailed(stages)
	if !ok {
		return "", false
	}
	parts := make([]string, len(stages))
	for i, s := range stages {
		parts[i] = strconv.Itoa(s)
	}
	return fmt.Sprintf("pipeline stage %d of %d exited %d (stage exits %s) and the last stage counted 0 against a minimum of %d: the command under test stopped before it produced a result, so no test is shown to have failed",
		idx, len(stages), code, strings.Join(parts, ","), minCount), true
}
