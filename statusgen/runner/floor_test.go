package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The runner excuses check-floor.sh by its name and doesn't read what it does. So the script itself has to say
// each other failure in a way that keeps the check failed, whatever row was refused beside it. The test prints no
// output of it: the runner would read the words of a refusal there and excuse its own red test.
func TestTheFloorHidesNoOtherFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("check-floor.sh is for Linux and macOS")
	}
	const (
		here   = "statusgen/runner/testdata/floor/"
		denied = here + "plant TestRefused"
		fine   = here + "plant TestFine"
	)
	// ask runs the script over rows, each a package and a test, with program in the place of a tool.
	ask := func(tool, program string, rows ...string) string {
		dir := t.TempDir()
		var list strings.Builder
		for i, r := range rows {
			pkg, test, _ := strings.Cut(r, " ")
			fmt.Fprintf(&list, "| #%d | planted | %s | %s | 0000000 |\n", i+1, pkg, test)
		}
		manifest := filepath.Join(dir, "manifest.md")
		if err := os.WriteFile(manifest, []byte(list.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "../../tools/desk/internal/regression/check-floor.sh", manifest)
		if tool != "" {
			if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+program), 0o700); err != nil {
				t.Fatal(err)
			}
			cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		}
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); cmd.ProcessState == nil {
			t.Fatal(err)
		}
		e := evidence{Outcome: Outcome{Exit: cmd.ProcessState.ExitCode(), Stdout: []byte(stdout.String()), Stderr: []byte(stderr.String())}}
		switch {
		case e.Exit == 0:
			return "passed"
		case refused(one("1", "ci", floorRun), e) != "":
			return "excused"
		}
		return "failed"
	}
	for _, rows := range [][]string{{denied}, {fine, denied, fine}, {denied, denied}} {
		if got := ask("", "", rows...); got != "excused" {
			t.Errorf("%q, where nothing but refused rows fail: %s", rows, got)
		}
	}
	for name, row := range map[string]string{
		"a failed test":                           here + "plant TestFails",
		"a refused test with another error":       here + "plant TestRefusedAndFails",
		"the same with a line between them":       here + "plant TestRefusedPrintsAndFails",
		"the same with a printed PASS":            here + "plant TestRefusedPrintsAPassAndFails",
		"the same with a printed SKIP":            here + "plant TestRefusedPrintsASkipAndFails",
		"one that prints a PASS and skips itself": here + "plant TestPrintsAPassAndSkips",
		"the same behind an open line":            here + "plant TestPrintsAPassAndSkipsBehindAnOpenLine",
		"the same in one line":                    here + "plant TestSkipsBehindAPass",
		"one that prints a PASS and ends all":     here + "plant TestPrintsAPassAndEndsAll",
		"a test that passes behind an open line":  here + "plant TestPassesBehindAnOpenLine",
		"a refused test with a failed cleanup":    here + "plant TestRefusedAndCleanupFails",
		"a panic":                                 here + "plant TestPanics",
		"an exit":                                 here + "plant TestExits",
		"a test that skips itself":                here + "plant TestSkips",
		"a test that is not there":                here + "plant TestGone",
		"a package that fails behind it":          here + "leak TestRefused",
		"a package that does not build":           here + "broken TestRefused",
		"a package that is not there":             here + "gone TestRefused",
		"a package of another module":             "gitcore TestRefused",
		"a package outside of the repository":     here + "../../../../../x TestRefused",
	} {
		for _, rows := range [][]string{{row, denied}, {denied, row}} {
			if got := ask("", "", rows...); got != "failed" {
				t.Errorf("%s in %q: %s", name, rows, got)
			}
		}
	}
	for _, tool := range []string{"awk", "bash", "cat", "dirname", "go", "grep", "mktemp", "rm", "tail"} {
		if got := ask(tool, "echo '"+tool+": not found' >&2\nexit 127\n", denied, fine); got != "failed" {
			t.Errorf("%s is missing: %s", tool, got)
		}
	}
	// go is ended from outside between the test and its package: the next row must not finish its output.
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	cut := `case "$*" in *TestFine*) printf '=== RUN   TestFine\n    a_test.go:9: ASSAY_TEST_SANDBOX=required: could not start the sandbox: fork/exec /proc/self/exe: read-only file system\n--- FAIL: TestFine (0.00s)\n'; exit 137;; esac` + "\nexec '" + goTool + "' \"$@\"\n"
	if got := ask("go", cut, fine, denied); got != "failed" {
		t.Errorf("a row that was cut off: %s", got)
	}
}
