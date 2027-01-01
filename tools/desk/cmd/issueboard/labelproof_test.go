package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A shared answer can lack label events and not say so. Such a history is not used: the issue is read by
// itself, and its row is the one of single reads.
// regression: class issueboard-read-ahead
func TestReadAheadUsesOnlyAHistoryThatProvesItself(t *testing.T) {
	const day = "2026-01-04T00:00:00Z"
	event := func(name string, removed bool) snapshotEvent {
		return snapshotEvent{name, name, "2025-01-01T00:00:00Z", day, removed}
	}
	bug, put, off := event("bug", false), event("needs-decision", false), event("needs-decision", true)
	const hold = `label history holds an event for "needs-decision"`
	const count, labels, nothing = "not as many events as the forge counts", "do not lead to the labels", "proves nothing"
	for _, c := range []struct {
		name   string
		labels []string
		has    []snapshotEvent
		given  []snapshotEvent
		count  int    // that the forge says, -1 for none
		why    string // the history is left out, "" when it is used
		row    string
	}{
		{"both events of a pair are missing", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug}, 3, count, hold},
		{"the removal is missing", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug, put}, 3, count, hold},
		{"the removal is missing in the count too", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug, put}, 2, labels, hold},
		{"the application is missing", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug, off}, 3, count, hold},
		{"the newest events are missing", []string{"bug"}, []snapshotEvent{put, off, bug}, []snapshotEvent{}, 0, labels, hold},
		{"all are missing", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{}, 3, count, hold},
		{"all are missing in the count too", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{}, 0, labels, hold},
		{"all are missing of an issue without labels", nil, []snapshotEvent{put, off}, []snapshotEvent{}, 0, nothing, hold},
		{"no count", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug}, -1, count, hold},
		{"a label without an event", []string{"bug", "area"}, []snapshotEvent{bug}, []snapshotEvent{bug}, 1, labels, "CREATE-PLACEHOLDER"},
		{"more than the page, and the count does not say so", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug}, 1, "more than one page", hold},
		{"a whole history", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug, put, off}, 3, "", hold},
		{"a label that was put on twice", []string{"bug"}, []snapshotEvent{put, bug, put, bug, off}, []snapshotEvent{put, bug, put, bug, off}, 5, "", hold},
		{"no event for a hold", []string{"bug"}, []snapshotEvent{bug}, []snapshotEvent{bug}, 1, "", "CREATE-PLACEHOLDER"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSnapshotForge(t, 240)
			s.issues[100].labels, s.issues[100].events = c.labels, c.has
			_, want, _ := s.board(true)
			if s.f.alone != "" {
				t.Errorf("a board of single reads says %q", s.f.alone)
			}
			s.alter = func(node map[string]any) {
				if node["number"] != 100 {
					return
				}
				marks := s.marks(&snapshotIssue{events: c.given}).(map[string]any)
				if marks["filteredCount"] = c.count; c.count < 0 {
					delete(marks, "filteredCount")
				}
				if strings.HasPrefix(c.name, "more than the page") {
					marks["pageInfo"] = map[string]bool{"hasNextPage": true}
				}
				node["marks"] = marks
			}
			code, got, _ := s.board(false)
			if code != 0 || got != want || !strings.Contains(rowOf(got, 100), c.row) {
				t.Fatalf("exit %d, row %q, want %q in it; differs at %s", code, rowOf(got, 100), c.row, firstDifference(want, got))
			}
			alone := 1
			if c.why == "" {
				alone = 0
			}
			if s.asked["timeline"] != alone {
				t.Errorf("%d histories were read one by one, want %d: %v", s.asked["timeline"], alone, s.asked)
			}
			if c.why == "" && s.f.alone != "" || c.why != "" && !strings.HasPrefix(s.f.alone, "issueboard: 1 label histories") || !strings.Contains(s.f.alone, c.why) {
				t.Errorf("the run said %q, want %q", s.f.alone, c.why)
			}
		})
	}
}

// Every history that is read by itself is counted, also those that were never asked for together.
// regression: class issueboard-read-ahead
func TestReadAheadCountsWhatItReadsByItself(t *testing.T) {
	s := newSnapshotForge(t, 240)
	s.fault = func(kind string, _ []int) (int, map[int]string) {
		if kind == "labels" {
			return 403, nil
		}
		return 0, nil
	}
	s.message = "Resource not accessible by integration"
	code, _, _ := s.board(false)
	if n := s.asked["timeline"]; code != 0 || n < 101 || !strings.Contains(s.f.alone, deskkit.LabelsNotAnswered) || !slices.Contains(strings.Fields(s.f.alone), strconv.Itoa(n)) {
		t.Errorf("exit %d, %d histories were read one by one, and the run said %q", code, n, s.f.alone)
	}
}
