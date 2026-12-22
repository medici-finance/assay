package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// runStoppedLine is the stderr line run() prints when an internal error stops it
// before the checks. It, not a line count, tells collectInnerLint that the run
// did not complete: text from the tree (a directory name with a newline in it)
// can add lines to the output but cannot take this one away.
const runStoppedLine = "statusgen: stopped before the checks ran"

// collectInnerLint runs a prepared inner `--lint` and returns its PROBLEM and
// NOTICE lines, or an error when the run did not complete. A completed lint ends
// with one verdict that agrees with its exit status and with the PROBLEM lines
// it printed: "LINT: PASS" (exit 0, none) or "LINT: FAIL <n> problem(s)" (exit
// 1, exactly n), and never prints runStoppedLine. Anything else — that line, no
// verdict, a second one, another exit status, or a count that disagrees — means
// the tree was not read, which is never the same as a tree with no problems.
func collectInnerLint(cmd *exec.Cmd) (problems, notices []string, err error) {
	out, runErr := cmd.CombinedOutput()
	var exited *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exited) {
		return nil, nil, fmt.Errorf("exec %s --lint: %w", cmd.Path, runErr)
	}
	var verdicts []string
	stopped := false
	diag := "no diagnostic"
	for _, l := range strings.Split(string(out), "\n") {
		switch {
		case l == runStoppedLine:
			stopped = true
		case strings.HasPrefix(l, "PROBLEM:"):
			problems = append(problems, l)
		case strings.HasPrefix(l, "NOTICE:"):
			notices = append(notices, l)
		case strings.HasPrefix(l, "LINT: "):
			verdicts = append(verdicts, l)
		case strings.HasPrefix(l, "statusgen:"), strings.HasPrefix(l, "panic:"), strings.HasPrefix(l, "fatal error:"):
			diag = l
		}
	}
	verdict, code := "LINT: PASS", 0
	if n := len(problems); n > 0 {
		verdict, code = fmt.Sprintf("LINT: FAIL %d problem(s)", n), 1
	}
	if got := cmd.ProcessState.ExitCode(); stopped || got != code || len(verdicts) != 1 || verdicts[0] != verdict {
		return nil, nil, fmt.Errorf("the lint did not complete (exit %d, verdict line(s) %q, %d PROBLEM line(s)): %s",
			got, verdicts, len(problems), diag)
	}
	return problems, notices, nil
}
