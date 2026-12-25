package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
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
			old, oldQueue := decisionsFn, queueFn
			t.Cleanup(func() { decisionsFn, queueFn = old, oldQueue })
			decisionsFn = func(string, string) ([]briefstore.Decision, error) {
				if !c.converted {
					t.Error("statusgen was asked about a repository without records")
				}
				if c.fail != nil {
					return nil, c.fail
				}
				return ds, nil
			}
			queueFn = func(string, string) ([]string, error) {
				if c.unread {
					return nil, errors.New("the claims were not read")
				}
				return []string{"made/01", "made/03"}, nil
			}
			next, err1 := readNextUp(root, "sha")
			rework, err2 := readAwaitingRework(root)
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
