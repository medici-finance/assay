package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// verifyeditguard_test.go — the pull-request guard on delivered Verify
// tables (#7870).

// veFixture lays a one-brief brief-v2 stream whose row reads status, commits
// it, and returns the root and the base commit.
func veFixture(t *testing.T, status string) (root, base string) {
	t.Helper()
	o := vfDefaults()
	o.status = status
	o.schema = "brief-v2\nversion: 1"
	root, _ = vfFixture(t, o)
	return root, vfRev(t, root, "HEAD")
}

// veEdit rewrites the fixture brief through edit and commits it.
func veEdit(t *testing.T, root string, edit func(string) string) {
	t.Helper()
	raw, err := os.ReadFile(vfBrief(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vfBrief(root), []byte(edit(string(raw))), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailWorker)
}

// veSweep is a sweep-shaped edit: a delivered row's command is rewritten.
func veSweep(s string) string {
	return strings.Replace(s, "| 1 | `true` | exit 0 |", "| 1 | `true --quiet` | exit 0 |", 1)
}

// veBump raises the brief-v2 version by one.
func veBump(s string) string { return strings.Replace(s, "version: 1", "version: 2", 1) }

// vePR points the guard at a pull request with base and body.
func vePR(t *testing.T, base, body string) {
	t.Helper()
	old := verifyEditPRFn
	verifyEditPRFn = func() (verifyEditPR, bool, string) {
		return verifyEditPR{BaseSHA: base, Body: body}, true, ""
	}
	t.Cleanup(func() { verifyEditPRFn = old })
}

const veMarker = "<!-- acceptance-transition: " + vfBriefRel + " -->"

// regression: #7870
func TestVerifyEditSweepRefused(t *testing.T) {
	root, base := veFixture(t, "verified")
	veEdit(t, root, veSweep)
	vePR(t, base, "Tidy the Verify commands.")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") ||
		!strings.Contains(got[0], "version:") || !strings.Contains(got[0], veMarker) {
		t.Fatalf("a sweep-shaped edit of a delivered Verify table must be refused naming both missing parts, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditTransitionOK(t *testing.T) {
	root, base := veFixture(t, "done")
	veEdit(t, root, func(s string) string { return veBump(veSweep(s)) })
	vePR(t, base, "Amend the table.\n\n"+veMarker+"\n")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("a declared transition (version bump + marker) must pass, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditMarkerNoBump(t *testing.T) {
	root, base := veFixture(t, "implemented")
	veEdit(t, root, veSweep)
	vePR(t, base, veMarker)
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], "version:") || strings.Contains(got[0], "pull request body line") {
		t.Fatalf("a marker without a version bump must be refused for the bump alone, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditBumpNoMarker(t *testing.T) {
	root, base := veFixture(t, "verified")
	veEdit(t, root, func(s string) string { return veBump(veSweep(s)) })
	vePR(t, base, "")
	got := verifyEditGuardProblems(root)
	if len(got) != 1 || !strings.Contains(got[0], veMarker) || strings.Contains(got[0], "(base 1, head 2)") {
		t.Fatalf("a bump without the marker must be refused for the marker alone, got %q", got)
	}
}

func TestVerifyEditUndelivered(t *testing.T) {
	root, base := veFixture(t, "in-progress")
	veEdit(t, root, veSweep)
	vePR(t, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("an undelivered brief's table is not yet accepted, got %q", got)
	}
}

func TestVerifyEditOtherSections(t *testing.T) {
	root, base := veFixture(t, "verified")
	veEdit(t, root, func(s string) string { return strings.Replace(s, "Gate: model.", "Gate: model. Note.", 1) })
	vePR(t, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("an edit outside the Verify section must pass, got %q", got)
	}
}

func TestVerifyEditRoundTrip(t *testing.T) {
	root, _ := veFixture(t, "verified")
	veEdit(t, root, veSweep) // an earlier unapproved edit already on main
	base := vfRev(t, root, "HEAD")
	veEdit(t, root, func(s string) string {
		return strings.Replace(s, "| 1 | `true --quiet` | exit 0 |", "| 1 | `true` | exit 0 |", 1)
	})
	vePR(t, base, "")
	if got := verifyEditGuardProblems(root); len(got) != 0 {
		t.Fatalf("a byte-identical return to the delivered table must pass, got %q", got)
	}
}

// regression: #7870
func TestVerifyEditFailsClosed(t *testing.T) {
	old := verifyEditPRFn
	verifyEditPRFn = func() (verifyEditPR, bool, string) { return verifyEditPR{}, true, "GITHUB_EVENT_PATH is unset" }
	t.Cleanup(func() { verifyEditPRFn = old })
	got := verifyEditGuardProblems(t.TempDir())
	if len(got) != 1 || !strings.Contains(got[0], "failing closed") {
		t.Fatalf("an unreadable pull request event must fail closed, got %q", got)
	}
	root, _ := veFixture(t, "verified")
	vePR(t, "0000000000000000000000000000000000000001", "")
	if got := verifyEditGuardProblems(root); len(got) != 1 || !strings.Contains(got[0], "failing closed") {
		t.Fatalf("an unreadable base commit must fail closed, got %q", got)
	}
}

func TestVerifyEditOffPullRequest(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "push")
	if _, on, why := verifyEditPRFromEvent(); on || why != "" {
		t.Fatalf("outside a pull request the guard is inert, got on=%v why=%q", on, why)
	}
}

func TestVerifyEditEventPayload(t *testing.T) {
	p := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(p, []byte(`{"pull_request":{"body":"b","base":{"sha":"abc123"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	t.Setenv("GITHUB_EVENT_PATH", p)
	pr, on, why := verifyEditPRFromEvent()
	if !on || why != "" || pr.BaseSHA != "abc123" || pr.Body != "b" {
		t.Fatalf("payload read: pr=%+v on=%v why=%q", pr, on, why)
	}
	if err := os.WriteFile(p, []byte(`{"pull_request":{"body":"b"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, on, why := verifyEditPRFromEvent(); !on || why == "" {
		t.Fatalf("a payload with no base commit must fail closed, got on=%v why=%q", on, why)
	}
}
