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
	const labels, nothing = "do not lead to the labels", "proves nothing"
	for _, c := range []struct {
		name   string
		labels []string
		has    []snapshotEvent
		given  []snapshotEvent
		why    string // the history is left out, "" when it is used
		row    string
	}{
		{"the removal is missing", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug, put}, labels, hold},
		{"the newest events are missing", []string{"bug"}, []snapshotEvent{put, off, bug}, []snapshotEvent{put, off}, labels, hold},
		{"all are missing", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{}, labels, hold},
		{"all are missing of an issue without labels", nil, []snapshotEvent{put, off}, []snapshotEvent{}, nothing, hold},
		{"a label without an event", []string{"bug", "area"}, []snapshotEvent{bug}, []snapshotEvent{bug}, labels, "CREATE-PLACEHOLDER"},
		{"more than the page", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug}, "more than one page", hold},
		{"more events than the timeline has entries", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug}, "length is not certain", hold},
		{"a whole history", []string{"bug"}, []snapshotEvent{bug, put, off}, []snapshotEvent{bug, put, off}, "", hold},
		{"a label that was put on twice", []string{"bug"}, []snapshotEvent{put, bug, put, bug, off}, []snapshotEvent{put, bug, put, bug, off}, "", hold},
		{"no event for a hold", []string{"bug"}, []snapshotEvent{bug}, []snapshotEvent{bug}, "", "CREATE-PLACEHOLDER"},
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
				if strings.HasPrefix(c.name, "more than the page") {
					marks["pageInfo"] = map[string]bool{"hasNextPage": true}
				}
				if strings.HasPrefix(c.name, "more events than") {
					node["all"] = map[string]any{"totalCount": 0}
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
			if c.why == "" && s.f.alone != "" || c.why != "" && !strings.HasPrefix(s.f.alone, "issueboard: 1 label history was not taken") || !strings.Contains(s.f.alone, c.why) {
				t.Errorf("the run said %q, want %q", s.f.alone, c.why)
			}
		})
	}
}

// Every label history that is read by itself is counted, also those that were never asked for together.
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

// GitHub gives an app at most 310 label events in one answer, and does not say that it left some out. The
// board is then still the one of single reads, and no history is read by itself for it.
// regression: class label-events-cut-short
func TestReadAheadAsksAgainWhereLabelEventsWereCut(t *testing.T) {
	event := func(name string, removed bool) snapshotEvent {
		return snapshotEvent{name, name, "2025-01-01T00:00:00Z", "2026-01-04T00:00:00Z", removed}
	}
	for _, c := range []struct{ pairs, most int }{{2, 8}, {6, 24}, {14, 60}} {
		s := newSnapshotForge(t, 240)
		for n, is := range s.issues {
			for i := range c.pairs { // one issue in three was on hold
				name := "area"
				if i == c.pairs-1 && n%3 == 0 {
					name = "needs-decision"
				}
				is.events = append(is.events, event(name, false), event(name, true))
			}
		}
		_, want, _ := s.board(true)
		code, got, _ := s.board(false)
		if code != 0 || got != want || s.asked["timeline"] != 0 || s.f.alone != "" || s.asked["labels"] > c.most {
			t.Errorf("%d pairs: exit %d, asked %v, want at most %d queries, said %q; the board changed at %s", c.pairs, code, s.asked, c.most, s.f.alone, firstDifference(want, got))
		}
		t.Logf("%d pairs: %v", c.pairs, s.asked)
	}
}
