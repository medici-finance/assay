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

// unrunChangelogSuites returns every *_test.sh / *_test.py under dir whose file name is
// not invoked by a runner: a Go test source or a suite script that executes it. A suite
// nobody runs reports nothing, which is the failure #5793 found.
func unrunChangelogSuites(t *testing.T, dir string, runners ...string) (suites, unrun []string) {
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
	var text strings.Builder
	for _, r := range runners {
		b, err := os.ReadFile(r)
		if err != nil {
			t.Fatal(err)
		}
		text.Write(b)
	}
	for _, s := range suites {
		// A call site, not a bare mention: the Go runner names a suite as
		// "tools/changelog/<name>" and a script runner as "$here/<name>".
		if !strings.Contains(text.String(), `"tools/changelog/`+s+`"`) && !strings.Contains(text.String(), `"$here/`+s+`"`) {
			unrun = append(unrun, s)
		}
	}
	return suites, unrun
}

// TestChangelogSuitesAreRun closes the class behind #5793: a test script added under
// tools/changelog that no Go test or wrapper suite executes. The wrappers are this
// file and reconcile_test.sh, which runs reconcile_test.py and check_test.sh.
// regression: #5793
func TestChangelogSuitesAreRun(t *testing.T) {
	changelog := filepath.Join("..", "..", "..", "changelog")
	runners := []string{"changelog_test.go", filepath.Join(changelog, "reconcile_test.sh")}
	suites, unrun := unrunChangelogSuites(t, changelog, runners...)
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
		t.Errorf("tools/changelog suites that no CI-run test executes: %v; wire each into changelog_test.go", unrun)
	}
}

// TestChangelogSuitesAreRunPlanted is the positive control: a planted suite that no
// runner names must be flagged, so a matcher that stopped matching fails here.
// regression: #5793
func TestChangelogSuitesAreRunPlanted(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"named_test.sh", "planted_test.sh"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runner := filepath.Join(dir, "runner.txt")
	if err := os.WriteFile(runner, []byte("bash \"$here/named_test.sh\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, unrun := unrunChangelogSuites(t, dir, runner)
	if len(unrun) != 1 || unrun[0] != "planted_test.sh" {
		t.Fatalf("planted unrun suite: got %v, want [planted_test.sh]", unrun)
	}
}
