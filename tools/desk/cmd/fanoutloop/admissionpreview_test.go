package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// previewLoop has one waiting repair, one fresh row and a pool of 8 that keeps one slot for rework.
func previewLoop(t *testing.T) *FanoutLoop {
	t.Helper()
	setupDeskHome(t)
	now := at(t, "2026-09-20T12:00:00Z")
	o := deskkit.NewRepairObligation("example-org/app", "example-stream/17", "wr", []int{1},
		deskkit.BlockerImplementation, "r", "e", "", "2026-09-20T00:00:00Z")
	f := repairOnlyLoop(t, []deskkit.RepairObligation{o}, now)
	f.Board = func() ([]BoardRow, error) { return []BoardRow{briefRow("fresh", "01", "M", "", "model", false)}, nil }
	return f
}

func planText(t *testing.T, f *FanoutLoop) string {
	t.Helper()
	var out bytes.Buffer
	if err := renderPlan(f, &out); err != nil {
		t.Fatalf("renderPlan: %v", err)
	}
	return out.String()
}

// TestPlanNamesWaitingRepair: the plan previews the admission decision and names the waiting
// repair, and says could-not-check when it has no count of the live claims.
//
// regression: #1923
func TestPlanNamesWaitingRepair(t *testing.T) {
	s := planText(t, previewLoop(t))
	for _, want := range []string{"admission preview (repair-admission-v1, gate off", "1 waiting, first repair example-stream/17: could-not-check: live claims"} {
		if !strings.Contains(s, want) {
			t.Fatalf("the plan does not print %q:\n%s", want, s)
		}
	}
}

// TestPlanPreviewVerdicts: the preview prints the shared evaluator's answer on the gate's inputs. A
// pool of 8 with one slot kept for rework has room for a fresh item at 6 claims, keeps the last slot
// for the repair at 7, and is full at 8.
//
// regression: #1923
func TestPlanPreviewVerdicts(t *testing.T) {
	for _, c := range []struct {
		occupied      int
		fresh, rework string
	}{
		{6, "fresh: ADMIT", "rework: ADMIT"},
		{7, "fresh: HOLD", "rework: ADMIT"},
		{8, "fresh: HOLD", "rework: HOLD"},
	} {
		f := previewLoop(t)
		if err := deskkit.SaveWidth(&deskkit.WidthEntry{Loop: workerDesk, Width: 8, Reserve: map[string]int{"rework": 1}, SetBy: "test", Updated: time.Now().UTC().Format(time.RFC3339)}); err != nil {
			t.Fatal(err)
		}
		f.ordersRepo = "example-org/app"
		f.Occupancy = func(repo string) (int, error) {
			if repo != "example-org/app" {
				t.Errorf("the count was taken in %q, not the board's repo", repo)
			}
			return c.occupied, nil
		}
		s := planText(t, f)
		for _, want := range []string{"1 waiting, first repair example-stream/17\n", "\n  " + c.fresh, "\n  " + c.rework} {
			if !strings.Contains(s, want) {
				t.Errorf("at %d claims the plan does not print %q:\n%s", c.occupied, want, s)
			}
		}
		if !strings.Contains(s, "=== DISPATCH fresh/01") {
			t.Errorf("the preview dropped a queue row:\n%s", s)
		}
	}
}

// TestPlanPreviewUnread: an input that was not read prints could-not-check and no verdict, and with
// no repair waiting the claims are not read at all.
//
// regression: #1923
func TestPlanPreviewUnread(t *testing.T) {
	f := previewLoop(t)
	f.Occupancy = func(string) (int, error) { return 0, errors.New("list was\npartial") }
	s := f.admissionPreview()
	if !strings.Contains(s, "could-not-check: live claims: list was") || strings.Count(s, "\n") != 1 || strings.Contains(s, "ADMIT") {
		t.Errorf("a failed claim count must be one could-not-check line, got:\n%s", s)
	}

	f.RepairObligations = func() ([]deskkit.RepairObligation, error) { return nil, errors.New("repair log x line 2: no brief") }
	if s := f.admissionPreview(); !strings.Contains(s, "could-not-check: waiting repairs: repair log x line 2") {
		t.Errorf("an unread repair log must be could-not-check, got:\n%s", s)
	}

	f.RepairObligations = func() ([]deskkit.RepairObligation, error) { return nil, nil }
	f.Occupancy = func(string) (int, error) { t.Error("claims were read with no repair waiting"); return 0, nil }
	if s := f.admissionPreview(); !strings.Contains(s, "no repair is waiting") {
		t.Errorf("got:\n%s", s)
	}
}

// TestPlanUnreadRepair: the rework lane stops on a repair row it cannot read, instead of planning
// without that repair.
//
// regression: #1923
func TestPlanUnreadRepair(t *testing.T) {
	setupDeskHome(t)
	for name, row := range map[string]string{
		"broken JSON": `{"brief":"example-stream/17","obligation_id":`,
		"no brief":    `{"obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"implementation"}`,
		"no id":       `{"brief":"example-stream/17","repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"implementation"}`,
	} {
		root := t.TempDir()
		t.Setenv(deskkit.RootsEnv, "medici-finance/assay="+root)
		writeFile(t, root, "docs/streams/repair-obligations.jsonl", row+"\n")
		f := &FanoutLoop{Root: root, Board: func() ([]BoardRow, error) { return nil, nil }, Rework: noRework}
		err := renderPlan(f, &bytes.Buffer{})
		if err == nil || deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || !strings.Contains(err.Error(), "repair-obligations.jsonl line 1") {
			t.Errorf("%s: want exit 6 naming line 1, got %v", name, err)
		}
	}
}
