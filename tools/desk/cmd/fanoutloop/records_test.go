package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func TestQueueOfRecords(t *testing.T) {
	ds := []briefstore.Decision{
		{ID: "made/03", Title: "Three", Status: "todo"},
		{ID: "made/01", Title: "One", Status: "in-progress"},
		{ID: "made/02", Status: "implemented", Bucket: briefstore.Rework, NextAct: "fix check 1"},
		{ID: "made/04", Status: "implemented", Bucket: "human gate"},
	}
	for _, c := range []struct {
		name         string
		converted    bool
		fail         error
		next, rework []string
		wantErr      bool
		unread       bool
	}{
		{name: "converted", converted: true, next: []string{"01", "03"}, rework: []string{"02"}},
		{name: "the claims were not read", converted: true, unread: true, rework: []string{"02"}},
		{name: "statusgen fails", converted: true, fail: errors.New("no"), wantErr: true},
		{name: "not converted", wantErr: true}, // no STATUS.md in this fixture either
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "docs/streams/made")
			if c.converted {
				dir = filepath.Join(dir, "records")
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			old := askFn
			t.Cleanup(func() { askFn = old })
			askFn = func(string, string) (*briefstore.Board, error) {
				if !c.converted {
					t.Error("statusgen was asked about a repository without records")
				}
				if c.fail != nil {
					return nil, c.fail
				}
				if c.unread {
					return &briefstore.Board{Decisions: ds, Unqueued: "the claims were not read"}, nil
				}
				return &briefstore.Board{Decisions: ds, Queue: []string{"made/01", "made/03"}}, nil
			}
			next, err1 := newPass(root, "sha").next()
			rework, err2 := newPass(root, "sha").rework()
			if (err1 != nil) != (c.wantErr || c.unread) || (err2 != nil) != c.wantErr {
				t.Fatalf("%v, %v", err1, err2)
			}
			for i, got := range [][]BoardRow{next, rework} {
				want := [][]string{c.next, c.rework}[i]
				var nums []string
				for _, r := range got {
					nums = append(nums, r.Num)
				}
				if len(nums) != len(want) {
					t.Fatalf("%v, want %v", nums, want)
				}
				for j := range want {
					if nums[j] != want[j] {
						t.Errorf("%v, want %v", nums, want)
					}
				}
			}
			if c.fail == nil && c.converted && rework[0].NextAct != "fix check 1" {
				t.Errorf("next act %q", rework[0].NextAct)
			}
		})
	}
}

// One pass judges every brief once, however many of its steps read the board; the next one judges anew.
func TestOnePassAsksOnce(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs/streams/made/records"), 0o755); err != nil {
		t.Fatal(err)
	}
	asked, first := 0, "made/01"
	old := askFn
	t.Cleanup(func() { askFn = old })
	askFn = func(string, string) (*briefstore.Board, error) {
		asked++
		return &briefstore.Board{Decisions: []briefstore.Decision{{ID: "made/01", Status: "todo"}, {ID: "made/02", Status: "todo"}}, Queue: []string{first}}, nil
	}
	f := &FanoutLoop{Root: root, TargetSHA: "sha", DryRun: true}
	f.Represented = func() (map[string]deskkit.RepresentedPR, error) {
		f.declaredPartials("o/r")
		_, err := f.candidateBriefIDs()
		return nil, err
	}
	for _, first = range []string{"made/01", "made/02"} {
		asked = 0
		items, err := f.SelectQueue()
		if err != nil || len(items) != 1 || !strings.Contains(items[0].ID, first) {
			t.Fatalf("%v, %v", items, err)
		}
		if asked != 1 {
			t.Fatalf("%s: asked %d times", first, asked)
		}
		if _, err := f.candidateBriefIDs(); err != nil { // after a pass; the next one must not see this answer
			t.Fatal(err)
		}
	}
}
