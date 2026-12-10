package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Tests for the brief-number freeness check (issue #8622): an explicit
// --number gets the same freeness test as the default path, and both count the
// brief files open pull requests already touch.

// nbOpenPRsOff is the open-PR seam's test default: no test reads the forge
// unless it installs a fake. It reports could-not-check, never a clean read.
var nbOpenPRsOff = func(string, string) (openPRBriefNums, error) {
	return openPRBriefNums{}, errors.New("open-PR read disabled in tests")
}

func init() { newBriefOpenPRs = nbOpenPRsOff }

// nbRisk is the four risk answers every run here passes.
var nbRisk = []string{"--regulatory", "no", "--customer", "no", "--irreversible", "no", "--sensitive-data", "no"}

func nbArgs(root string, extra ...string) []string {
	return append(append([]string{"--root", root, "--stream", "demo"}, extra...), nbRisk...)
}

// nbHeld installs a fake open-PR read that reports held, and counts calls.
func nbHeld(held map[string][]int) *int {
	calls := 0
	newBriefOpenPRs = func(repo, stream string) (openPRBriefNums, error) {
		calls++
		return openPRBriefNums{held: held, prs: 3}, nil
	}
	return &calls
}

func nbDemoFile(root, name string) string {
	return filepath.Join(root, "docs", "streams", "demo", name)
}

// regression: #8622
func TestNewBriefNumberTakenLocal(t *testing.T) {
	root := nbTree(t)
	newBriefFreshness = func(string) (string, string, error) { return "", "", os.ErrNotExist }
	// brief-01-first.md exists; an explicit 1 under a DIFFERENT title (so a
	// different file name) must still refuse: the number is taken, not the path.
	code, _, se := nbRun(t, nbArgs(root, "--number", "1", "--title", "Other")...)
	if code != newBriefExitRefuse {
		t.Fatalf("want refusal (exit %d) for a number brief-01-first.md carries; got %d, stderr=%s", newBriefExitRefuse, code, se)
	}
	if !strings.Contains(se, "brief-01-first.md") {
		t.Errorf("refusal should name the file holding the number; stderr=%s", se)
	}
	if _, err := os.Stat(nbDemoFile(root, "brief-01-other.md")); err == nil {
		t.Errorf("a refused run wrote brief-01-other.md")
	}
}

// regression: #8622
func TestNewBriefNumberHeldByPR(t *testing.T) {
	root := nbTree(t)
	newBriefFreshness = func(string) (string, string, error) { return "", "", os.ErrNotExist }
	nbHeld(map[string][]int{"2": {7876}})
	code, _, se := nbRun(t, nbArgs(root, "--number", "02", "--title", "Two")...)
	if code != newBriefExitRefuse {
		t.Fatalf("want refusal for a number open PR #7876 holds; got %d, stderr=%s", code, se)
	}
	if !strings.Contains(se, "#7876") {
		t.Errorf("refusal should name the holding PR; stderr=%s", se)
	}
	if _, err := os.Stat(nbDemoFile(root, "brief-02-two.md")); err == nil {
		t.Errorf("a refused run wrote brief-02-two.md")
	}
	// A free explicit number still passes, and the read is reported as checked.
	code, _, se = nbRun(t, nbArgs(root, "--number", "05", "--title", "Five")...)
	if code != newBriefExitOK {
		t.Fatalf("a free explicit number should pass; got %d, stderr=%s", code, se)
	}
}

// regression: #8622
func TestNewBriefSkipsPRHeld(t *testing.T) {
	root := nbTree(t)
	newBriefFreshness = func(string) (string, string, error) { return "", "", os.ErrNotExist }
	calls := nbHeld(map[string][]int{"2": {7876}, "3": {8599}})
	code, _, se := nbRun(t, nbArgs(root, "--title", "Next")...)
	if code != newBriefExitOK {
		t.Fatalf("auto-number run failed: %d, stderr=%s", code, se)
	}
	if *calls != 1 {
		t.Errorf("open-PR read ran %d times, want 1", *calls)
	}
	if _, err := os.Stat(nbDemoFile(root, "brief-04-next.md")); err != nil {
		t.Fatalf("want brief-04 (02 and 03 held by open PRs): %v; stderr=%s", err, se)
	}
	if !strings.Contains(se, "checked 3 open PR(s)") || !strings.Contains(se, "#8599") {
		t.Errorf("stderr should report the checked read and the skipped numbers; got %s", se)
	}
}

// regression: #8622
func TestNewBriefPRReadCouldNotCheck(t *testing.T) {
	root := nbTree(t)
	newBriefFreshness = func(string) (string, string, error) { return "", "", os.ErrNotExist }
	newBriefOpenPRs = func(string, string) (openPRBriefNums, error) {
		return openPRBriefNums{}, errors.New("gh: not logged in")
	}
	code, _, se := nbRun(t, nbArgs(root, "--title", "Two")...)
	if code != newBriefExitOK {
		t.Fatalf("a failed forge read must not block authoring; got %d, stderr=%s", code, se)
	}
	if !strings.Contains(se, "could-not-check: open pull requests in medici-finance/assay not read") {
		t.Errorf("a failed read must be reported as could-not-check; stderr=%s", se)
	}
	if _, err := os.Stat(nbDemoFile(root, "brief-02-two.md")); err != nil {
		t.Errorf("want local-only allotment brief-02: %v", err)
	}
}

// regression: #8622
func TestNewBriefOfflineSkipsPRRead(t *testing.T) {
	root := nbTree(t)
	calls := nbHeld(map[string][]int{"2": {7876}})
	code, _, se := nbRun(t, nbArgs(root, "--offline", "--title", "Two")...)
	if code != newBriefExitOK {
		t.Fatalf("offline run failed: %d, stderr=%s", code, se)
	}
	if *calls != 0 {
		t.Errorf("--offline must not read the forge; read ran %d times", *calls)
	}
	if !strings.Contains(se, "could-not-check: --offline") {
		t.Errorf("--offline must say the open-PR read was not made; stderr=%s", se)
	}
}

// regression: #8622
func TestParseOpenPRBriefs(t *testing.T) {
	doc := []byte(`[
	 {"number": 10, "changedFiles": 4, "files": [
	   {"path": "docs/streams/demo/brief-07-x.md"},
	   {"path": "docs/streams/demo/brief-07-x-contract.md"},
	   {"path": "docs/streams/demo/sub/brief-08-y.md"},
	   {"path": "docs/streams/other/brief-09-z.md"}]},
	 {"number": 11, "changedFiles": 150, "files": [
	   {"path": "docs/streams/demo/README.md"},
	   {"path": "docs/streams/demo/brief-007-dup.md"},
	   {"path": "docs/streams/demo/brief-12a-split.md"}]}
	]`)
	got, err := parseOpenPRBriefs(doc, "demo", 2)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{"7": {10, 11}, "12a": {11}}
	if !reflect.DeepEqual(got.held, want) {
		t.Errorf("held = %v, want %v", got.held, want)
	}
	if got.prs != 2 {
		t.Errorf("prs = %d, want 2", got.prs)
	}
	joined := strings.Join(got.partial, " | ")
	if !strings.Contains(joined, "its limit") || !strings.Contains(joined, "#11 (3 of 150 files listed)") {
		t.Errorf("partial should name the limit and the cut PR; got %q", joined)
	}
	if _, err := parseOpenPRBriefs([]byte("not json"), "demo", 2); err == nil {
		t.Errorf("malformed listing must be an error (could-not-check), not an empty read")
	}
}

func TestBriefNumKey(t *testing.T) {
	for in, want := range map[string]string{"07": "7", "7": "7", "007": "7", "12a": "12a", "012a": "12a", "0": "0", "00": "0", "44": "44"} {
		if got := briefNumKey(in); got != want {
			t.Errorf("briefNumKey(%q) = %q, want %q", in, got, want)
		}
	}
}
