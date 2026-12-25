package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr, prodEnv()))
}

// lintMain runs one parsed lint: load the closed vocabulary, then check the bodies or
// the bindings, and report the three-state verdict.
func lintMain(o options, stdout, stderr io.Writer) int {
	vocab, err := loadVocabulary(o.Vocab)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "could-not-check: %v\n", err)
		return exitCannot
	}

	switch o.Mode {
	case "bodies":
		banned, err := loadBanned()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "could-not-check: %v\n", err)
			return exitCannot
		}
		violations, err := checkBodies(o.Dir, vocab, banned)
		return report(stdout, stderr, "bodies", err, violations)
	case "bindings":
		skillsDir := filepath.Join(o.Dir, "..", "skills")
		violations, skipped, err := checkBindings(o.Dir, skillsDir, vocab)
		// Announce every declared non-matrix reference BEFORE the verdict, and
		// announce it whatever the verdict is: a file the check chose not to look
		// at is a could-not-check for that file, and the three-state rule reports
		// it as itself rather than folding it into the clean line.
		for _, s := range skipped {
			_, _ = fmt.Fprintf(stderr, "skipped (declared non-matrix-reference): %s\n", s)
		}
		return report(stdout, stderr, "bindings", err, violations)
	default:
		_, _ = fmt.Fprintf(stderr, "could-not-check: unknown mode %q (want bodies|bindings)\n", o.Mode)
		return exitUsage
	}
}

func report(stdout, stderr io.Writer, mode string, err error, violations []string) int {
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "could-not-check: %v\n", err)
		return exitCannot
	}
	if len(violations) > 0 {
		for _, v := range violations {
			_, _ = fmt.Fprintln(stderr, v)
		}
		_, _ = fmt.Fprintf(stderr, "checked-failed: %s — %d violation(s)\n", mode, len(violations))
		return exitFailed
	}
	_, _ = fmt.Fprintf(stdout, "checked-clean: %s — no violations\n", mode)
	return exitClean
}
