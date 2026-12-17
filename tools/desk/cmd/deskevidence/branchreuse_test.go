package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// branchreuse_test.go — a landing never writes to a branch whose change is merged or closed
// (a second landing on one brief reused a merged Evidence change's branch).

const reuseBranch = "verify-desk/example-04-evidence-20261106"

func scriptChanges(f *fakeForge, incomplete bool, cs ...deskkit.ChangeRef) {
	f.changeList = &deskkit.ChangeList{Changes: cs, Incomplete: incomplete}
}

func landOn(t *testing.T, branch string) int {
	t.Helper()
	evidencePath := "docs/streams/x/brief.md"
	root := rootWithFile(t, evidencePath, "content\n")
	return run([]string{"example-org/tracker", branch, "--evidence-file", evidencePath, "--root", root})
}

// regression: a second landing on one brief reused a merged Evidence change's branch
func TestLandingRefusesMergedBranch(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, false, deskkit.ChangeRef{Number: 5722, State: "MERGED", HeadRef: reuseBranch})
	if code := landOn(t, reuseBranch); code != deskkit.ExitRefused {
		t.Fatalf("landing on a merged change's branch exit = %d, want %d (stderr %q)", code, deskkit.ExitRefused, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "#5722") || !strings.Contains(errBuf.String(), "merged") {
		t.Fatalf("refusal does not name the merged change: %q", errBuf.String())
	}
	if len(f.writes) != 0 || f.putCalls != 0 {
		t.Fatalf("a refused landing wrote: puts=%d writes=%d", f.putCalls, len(f.writes))
	}
}

func TestLandingRefusesClosedBranch(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, false, deskkit.ChangeRef{Number: 5789, State: "CLOSED", HeadRef: reuseBranch})
	if code := landOn(t, reuseBranch); code != deskkit.ExitRefused {
		t.Fatalf("landing on a closed change's branch exit = %d, want %d (stderr %q)", code, deskkit.ExitRefused, errBuf.String())
	}
	if f.putCalls != 0 {
		t.Fatalf("a refused landing wrote %d times", f.putCalls)
	}
}

func TestLandingAllowedBranches(t *testing.T) {
	other := deskkit.ChangeRef{Number: 1, State: "MERGED", HeadRef: "verify-desk/other-evidence-20261106"}
	cases := []struct {
		name string
		cs   []deskkit.ChangeRef
	}{
		{"no change on the branch", nil},
		{"only another branch merged", []deskkit.ChangeRef{other}},
		{"an open change is the live work", []deskkit.ChangeRef{{Number: 7, State: "OPEN", HeadRef: reuseBranch}}},
		{"a closed change beside an open one", []deskkit.ChangeRef{
			{Number: 6, State: "CLOSED", HeadRef: reuseBranch}, {Number: 7, State: "OPEN", HeadRef: reuseBranch}}},
		{"a fork's merged change of the same name", []deskkit.ChangeRef{
			{Number: 8, State: "MERGED", HeadRef: reuseBranch, CrossRepo: deskkit.CrossRepoFork}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.setFile("docs/streams/x/brief.md", "old\n")
			scriptChanges(f, false, tc.cs...)
			if code := landOn(t, reuseBranch); code != deskkit.ExitOK {
				t.Fatalf("exit = %d, want 0 (stderr %q)", code, errBuf.String())
			}
		})
	}
}

func TestLandingMergedBesideOpenStillRefuses(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, false,
		deskkit.ChangeRef{Number: 5722, State: "MERGED", HeadRef: reuseBranch},
		deskkit.ChangeRef{Number: 5748, State: "OPEN", HeadRef: reuseBranch})
	if code := landOn(t, reuseBranch); code != deskkit.ExitRefused {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, deskkit.ExitRefused, errBuf.String())
	}
}

func TestLandingMainSkipsTheRead(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, false, deskkit.ChangeRef{Number: 9, State: "MERGED", HeadRef: "main"})
	if code := landOn(t, "main"); code != deskkit.ExitOK {
		t.Fatalf("sanctioned main landing exit = %d (stderr %q)", code, errBuf.String())
	}
	if f.listChangesCalls != 0 {
		t.Fatalf("a main landing read the change list %d times", f.listChangesCalls)
	}
}

func TestLandingUnreadableChangeListRefuses(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	f.listChangesErr = deskkit.Unverifiable("forge down", nil)
	if code := landOn(t, reuseBranch); code == deskkit.ExitOK {
		t.Fatalf("an unreadable change list passed the gate (stderr %q)", errBuf.String())
	}
	if f.putCalls != 0 {
		t.Fatalf("landed %d times with the change list unread", f.putCalls)
	}
}

// regression: #8549
func TestLandingPartialReadRefuses(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, true)
	if code := landOn(t, reuseBranch); code != deskkit.ExitUnverifiable {
		t.Fatalf("exit = %d, want %d (stderr %q)", code, deskkit.ExitUnverifiable, errBuf.String())
	}
	if f.putCalls != 0 {
		t.Fatalf("landed %d times with the branch's change list unfinished", f.putCalls)
	}
}

// regression: #8549
func TestLandingSeesOldMergedChange(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	f.beyondWindow = []deskkit.ChangeRef{{Number: 12, State: "MERGED", HeadRef: reuseBranch}}
	if code := landOn(t, reuseBranch); code != deskkit.ExitRefused {
		t.Fatalf("a merged change older than the recent window was not seen: exit = %d (stderr %q)", code, errBuf.String())
	}
	if f.putCalls != 0 || len(f.writes) != 0 {
		t.Fatalf("a refused landing wrote: puts=%d writes=%d", f.putCalls, len(f.writes))
	}
}

// regression: #8549
func TestLandingOldHistoryDecides(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	f.beyondWindow = []deskkit.ChangeRef{{Number: 12, State: "MERGED", HeadRef: "feat/other"}}
	if code := landOn(t, reuseBranch); code != deskkit.ExitOK {
		t.Fatalf("exit = %d (stderr %q)", code, errBuf.String())
	}
	if strings.Contains(errBuf.String(), "could-not-check") {
		t.Fatalf("a repository longer than the window left the branch check undecided: %q", errBuf.String())
	}
}

// The class guard: every landing shape obtains its forge through admitLanding, so the choke
// point itself refuses — a landing shape added later is covered without its own check.
func TestAdmitLandingIsTheChokePoint(t *testing.T) {
	f, _ := setupFake(t)
	scriptChanges(f, false, deskkit.ChangeRef{Number: 5722, State: "MERGED", HeadRef: reuseBranch})
	_, _, _, err := admitLanding(t.TempDir(), "example-org/tracker", "example-org", "tracker", "docs/streams/x/brief.md", reuseBranch, &auditCtx{})
	if err == nil || !strings.Contains(err.Error(), "#5722") {
		t.Fatalf("admitLanding did not refuse a merged change's branch: %v", err)
	}
}

// regression: S2, the done-branch gate was read only at preparation
func TestLandingMergedBeforeWrite(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, false, deskkit.ChangeRef{Number: 5748, State: "OPEN", HeadRef: reuseBranch})
	f.changeListLater = &deskkit.ChangeList{Changes: []deskkit.ChangeRef{{Number: 5748, State: "MERGED", HeadRef: reuseBranch}}}
	if code := landOn(t, reuseBranch); code != deskkit.ExitRefused {
		t.Fatalf("a branch merged between admission and the write landed: exit = %d (stderr %q)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "#5748") {
		t.Fatalf("the write-window refusal does not name the merged change: %q", errBuf.String())
	}
	if f.listChangesCalls < 2 {
		t.Fatalf("the change list was read %d times; the write window did not re-read it", f.listChangesCalls)
	}
	if f.putCalls != 0 || len(f.writes) != 0 {
		t.Fatalf("a refused landing wrote: puts=%d writes=%d", f.putCalls, len(f.writes))
	}
}

func TestLandingRefsHeadsPrefix(t *testing.T) {
	f, errBuf := setupFake(t)
	f.setFile("docs/streams/x/brief.md", "old\n")
	scriptChanges(f, false, deskkit.ChangeRef{Number: 5722, State: "MERGED", HeadRef: reuseBranch})
	if code := landOn(t, "refs/heads/"+reuseBranch); code != deskkit.ExitRefused {
		t.Fatalf("a refs/heads/-spelled branch escaped the gate: exit = %d (stderr %q)", code, errBuf.String())
	}
}
