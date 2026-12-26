package main

import (
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// regression: #9527. Recreate a previously credited Base cell independently of
// the writer. A passing head cannot repair a refusal on the parent.
func TestFailFirstRefusalGuard(t *testing.T) {
	fixture, parent := ffAbsentRepo(t)
	if !absentAtBase(fixture, parent, "", absentPassRow("TestNew")) || absentAtBase(fixture, parent, "", "go test -run TestNew") {
		t.Fatal("named PASS boundary")
	}

	withBase(t, true)
	withAncestry(t, func(string, string, string) (bool, string) { return true, "" })
	for _, tc := range []struct {
		name, cmd string
		exit      int
	}{
		{"masked missing script", "./missing.sh; exit 1", 1},
		{"empty selection", "go test -run TestMissing", 0},
		{"untagged error", "sh check.sh", 1},
		{"pinned", "statusgen --consumers --delivery abc --base def", 2},
		{"masked", "(statusgen --root . --consumers --delivery abc --base def; exit 1)", 1},
		{"unavailable", "./missing.sh", 127},
		{"not executable", "./check.sh", 126},
		{"untyped", "./check.sh", 2},
		{"quoted flag", "statusgen '--consumers' --delivery abc; exit 1", 1},
		{"nested shell", "sh -c 'statusgen --consumers; exit 1'", 1},
		{"copied coordinator command", adoptControl, 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cell := failFirstCell("bbbbbbbbbbbb", baseRed, tc.exit, "aaaaaaaaaaaa")
			row := witness{ID: "1", Command: tc.cmd, State: statePass, Exit: 0, OutHash: "0123456789ab", Date: "2026-12-22", Runner: "human:fixture", Tree: "aaaaaaaaaaaa", Base: cell}
			if f, ok := failFirstOf(row.row()); !ok || f.State != baseUnproven || f.Exit != tc.exit {
				t.Errorf("import of %q: %+v ok=%v", cell, f, ok)
			}
			verify := "| # | Command | Expect |\n|---|---------|--------|\n| 1 | `" + tc.cmd + "` | exit 0 |\n"
			root := t.TempDir()
			streams := ffStreamBrief(t, root, ffBriefRaw("yes", verify, witnessTable([]witness{row})))
			if issues, _ := failFirstGateChecks(root, streams); len(issues) == 0 {
				t.Error("fresh closure accepted a refused comparison")
			}
		})
	}
}

// regression: #9527
func TestFailFirstShellRefusal(t *testing.T) {
	root, _, parent, _, _, _ := ffRepo(t)
	rows := []verifyRow{
		{ID: "1", Command: "exit 2", Expect: "exit 0"},
		{ID: "2", Command: "./unavailable.sh", Expect: "exit 0"},
		{ID: "3", Command: "grep -q new flag.txt", Expect: "exit 0"},
		{ID: "4", Command: "test -f flag.txt", Expect: "exit 0"},
	}
	risky := map[string]bool{"1": true, "2": true, "3": true, "4": true}
	got, err := runFailFirstBase(resolveShellPlan(), sandboxUnshare, root, parent, rows, risky, time.Minute, false)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"1": baseUnproven, "2": baseUnproven, "3": baseRed, "4": baseGreen} {
		if got[id].State != want {
			t.Errorf("row %s: got %+v want %s", id, got[id], want)
		}
	}
}

// regression: #9527. The pinned delivery exists in the object store even
// after checking out its parent. Its range cannot be checked there.
func TestDeliveryProofBoundary(t *testing.T) {
	for _, tc := range []struct {
		route string
		want  evaluation.BaseObservation
	}{
		{"web/fixed.go: fixed-here", evaluation.BaseMatch},
		{"web/untouched.go: fixed-here", evaluation.BaseMismatch},
	} {
		root, parent, delivery := deliveryFixture(t, []string{tc.route})
		observe := func() evaluation.BaseObservation {
			return runDeliveryConsumers(root, parent, "alpha/01", delivery, nil)
		}
		if got := observe(); got != tc.want {
			t.Fatalf("delivery %s: %v", tc.route, got)
		}
		runGit(t, root, "checkout", "--detach", "-q", parent)
		if got := observe(); got != evaluation.BaseParentRefusal || consumerExit(got) != 2 || evaluation.BaseProofState(got) != baseUnproven {
			t.Fatalf("parent credited: %v", got)
		}
		runGit(t, root, "checkout", "--detach", "-q", delivery)
		if got := observe(); got != tc.want {
			t.Fatalf("restored %s: %v", tc.route, got)
		}
	}
}

// regression: #9527. A second outcome cannot hide behind an earlier red.
func TestFailFirstConflictingCell(t *testing.T) {
	good := failFirstCell("bbbbbbbbbbbb", baseRed, 1, "aaaaaaaaaaaa")
	row := witness{ID: "1", Command: "grep -q delivered file", State: statePass, Exit: 0, OutHash: "0123456789ab", Date: "2026-12-22", Runner: "human:fixture", Tree: "aaaaaaaaaaaa", Base: good}
	if f, ok := failFirstOf(row.row()); !ok || f.State != baseRed {
		t.Fatal("valid control refused")
	}
	for _, cell := range []string{good + " rc=2", good + " · head=cccccccccccc", good + " base=dddddddddddd unproven", "copied " + good, "base=bbbbbbbbbbbb red rc=1x · head=aaaaaaaaaaaa"} {
		row.Base = cell
		if f, ok := failFirstOf(row.row()); ok && f.State == baseRed {
			t.Fatalf("accepted conflicting cell %q", cell)
		}
	}
}
