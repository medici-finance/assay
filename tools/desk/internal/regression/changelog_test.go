package regression

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// regression: #2686
func TestChangelogReconcile(t *testing.T) {
	shellFloor(t, "tools/changelog/reconcile_test.sh")
}

// TestChangelogAggregate runs the offline release-aggregation suite. No workflow step
// invoked it, so a change to aggregate.py could break it with every check green.
// regression: #5793
func TestChangelogAggregate(t *testing.T) {
	shellFloor(t, "tools/changelog/aggregate_test.sh")
}

// changelogGoRunners names, for each tools/changelog suite a Go test runs, that test in this
// file. The test must name the suite in a string literal inside its own body.
var changelogGoRunners = map[string]string{
	"aggregate_test.sh": "TestChangelogAggregate",
	"reconcile_test.sh": "TestChangelogReconcile",
}

// wrapperRunsSuite reports whether script has a line that is exactly the invocation of suite:
// bash "$here/<name>", or python3 for a .py suite. A commented, echoed, indented or suffixed
// line does not count. Shell control flow around the line is not followed.
func wrapperRunsSuite(script []byte, suite string) bool {
	interp := "bash"
	if strings.HasSuffix(suite, ".py") {
		interp = "python3"
	}
	want := interp + ` "$here/` + suite + `"`
	for _, line := range strings.Split(string(script), "\n") {
		if strings.TrimSuffix(line, "\r") == want {
			return true
		}
	}
	return false
}

// unrunChangelogSuites returns every *_test.sh / *_test.py under dir, and those among them
// that nothing runs: the test goRunners lists for it does not name it in its own body
// (runnerNamesSuite over goFiles), and wrapper has no line invoking it. A suite nobody runs
// reports nothing, which is the failure #5793 found.
func unrunChangelogSuites(t *testing.T, dir string, goFiles map[string][]byte, goRunners map[string]string, wrapper []byte) (suites, unrun []string) {
	t.Helper()
	for _, pattern := range []string{"*_test.sh", "*_test.py"} {
		found, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range found {
			suites = append(suites, filepath.Base(f))
		}
	}
	sort.Strings(suites)
	for _, s := range suites {
		if !runnerNamesSuite(goFiles, goRunners[s], s) && !wrapperRunsSuite(wrapper, s) {
			unrun = append(unrun, s)
		}
	}
	return suites, unrun
}

// TestChangelogSuitesAreRun closes the class behind #5793: a test script added under
// tools/changelog that nothing executes. A suite is run by a test in this file listed in
// changelogGoRunners, or by reconcile_test.sh, which runs reconcile_test.py and check_test.sh.
// regression: #5793
func TestChangelogSuitesAreRun(t *testing.T) {
	changelog := filepath.Join("..", "..", "..", "changelog")
	self, err := os.ReadFile("changelog_test.go")
	if err != nil {
		t.Fatal(err)
	}
	wrapper, err := os.ReadFile(filepath.Join(changelog, "reconcile_test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	goFiles := map[string][]byte{"changelog_test.go": self}
	suites, unrun := unrunChangelogSuites(t, changelog, goFiles, changelogGoRunners, wrapper)
	for _, want := range []string{"aggregate_test.sh", "check_test.sh", "reconcile_test.sh", "reconcile_test.py"} {
		found := false
		for _, s := range suites {
			found = found || s == want
		}
		if !found {
			t.Errorf("suite %s not found under tools/changelog: the matcher no longer sees it (found %v)", want, suites)
		}
	}
	if len(unrun) > 0 {
		t.Errorf("tools/changelog suites that nothing runs: %v; add a test here and list it in changelogGoRunners", unrun)
	}
}

// TestChangelogSuitesAreRunPlanted holds the positive controls: a suite nobody names, and
// suites that are only mentioned (a Go comment, a table, a shell comment, an echo, a trailing
// comment) must be flagged, while a real Go call and real wrapper lines must not.
// regression: #5793
func TestChangelogSuitesAreRunPlanted(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"echoed_test.sh", "gocall_test.sh", "gocomment_test.sh", "planted_test.sh", "shcall_test.py",
		"shcall_test.sh", "shcomment_test.sh", "table_test.sh", "tail_test.sh",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	goFiles := map[string][]byte{"r_test.go": []byte("package p\n" +
		"var listed = \"tools/changelog/table_test.sh\"\n" +
		"func TestCall(t *T) { run(\"tools/changelog/gocall_test.sh\") }\n" +
		"func TestComment(t *T) {\n\t// run(\"tools/changelog/gocomment_test.sh\")\n}\n" +
		"func TestTable(t *T) { _ = listed }\n")}
	goRunners := map[string]string{
		"gocall_test.sh": "TestCall", "gocomment_test.sh": "TestComment", "table_test.sh": "TestTable",
	}
	wrapper := []byte("python3 \"$here/shcall_test.py\"\n" +
		"bash \"$here/shcall_test.sh\"\r\n" +
		"# bash \"$here/shcomment_test.sh\"\n" +
		"echo bash \"$here/echoed_test.sh\"\n" +
		"true # bash \"$here/tail_test.sh\"\n")
	_, unrun := unrunChangelogSuites(t, dir, goFiles, goRunners, wrapper)
	want := "echoed_test.sh gocomment_test.sh planted_test.sh shcomment_test.sh table_test.sh tail_test.sh"
	if got := strings.Join(unrun, " "); got != want {
		t.Fatalf("planted controls: flagged %q, want %q", got, want)
	}
}
