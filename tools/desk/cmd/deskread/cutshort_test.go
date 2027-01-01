package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// GitHub leaves label events out of an answer that has more than 310, and says that it is whole. No
// record may hold such a history, and nearly every record still has its own.
// regression: class label-events-cut-short
func TestRecordsHoldNoHistoryThatWasCutShort(t *testing.T) {
	event := func(kind, name string) any { return labelled(kind, name, name, at(2), who("person", 7), nil) }
	pair := []any{event("LabeledEvent", "needs-decision"), event("UnlabeledEvent", "needs-decision")}
	for _, c := range []struct {
		name            string
		issues, pairs   int // how many, and how often the hold was put on and taken off
		most, leastRead int // queries, and whole histories
	}{
		{"few events", 100, 1, 2, 100},
		{"as many as live", 100, 3, 6, 100},
		{"very many", 100, 10, 30, 100},
		{"more than a page each", 3, 51, 5, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newFakeHub(t)
			for n := 1; n <= c.issues; n++ {
				h.issues[n] = hubIssue(n, obj{"timelineItems": append([]any{event("LabeledEvent", "bug")}, slices.Repeat(pair, c.pairs)...)})
			}
			ciSetup(t, &recSrv{Server: h.Server})
			nums := slices.Sorted(maps.Keys(h.issues))
			h.reset()
			got, partial := readCI(t, "issue-record", "--issue", nums...)
			rest, graph := h.sent()
			if len(partial) != 0 || len(got) != c.issues || rest != 0 || graph > c.most {
				t.Errorf("%d records, not read: %v; %d and %d requests, want at most %d", len(got), partial, rest, graph, c.most)
			}
			whole := 0
			for n, raw := range got {
				var is ItemResult
				_ = json.Unmarshal([]byte(raw), &is)
				if is.LabelEvents == nil {
					continue
				}
				if whole++; len(is.LabelEvents.Events) != 1+2*c.pairs {
					t.Errorf("#%d has %d label events of %d", n, len(is.LabelEvents.Events), 1+2*c.pairs)
				}
			}
			if whole < c.leastRead {
				t.Errorf("%d of %d records have their history", whole, c.issues)
			}
			t.Logf("%d queries, %d histories", graph, whole)
		})
	}
}

// The run says how many histories a record left out, and why.
func TestRecordsSayWhichHistoriesTheyLeaveOut(t *testing.T) {
	h := newFakeHub(t)
	h.issues[1], h.issues[2], h.issues[3] = hubIssue(1, nil), hubIssue(2, obj{"labels": []any{}}), hubIssue(3, nil)
	h.after = func(a obj) {
		if is, _ := a["data"].(obj)["repository"].(obj)["a2"].(obj); is != nil {
			is["marks"].(obj)["nodes"] = []any{}
		}
	}
	ciSetup(t, &recSrv{Server: h.Server})
	refused := false
	args := []string{"issue-record", "--ci-workflow-token"}
	for n := 1; n <= 3; n++ {
		args = append(args, "--issue", fmt.Sprintf("%s#%d", ciRepo, n))
	}
	h.before = func(w http.ResponseWriter, query string, _ obj) bool { // only for the second run
		if refused && strings.Contains(query, "fragment item") {
			refuse(w, http.StatusForbidden, "Resource not accessible by integration")
		}
		return refused && strings.Contains(query, "fragment item")
	}
	_, stderr, code := runCI(t, args...)
	for _, want := range []string{"deskread: 2 label histories were not taken from a shared answer", "1: no events and no labels", "1: the events do not lead to the labels"} {
		if code != 0 || !strings.Contains(stderr, want) {
			t.Errorf("exit %d, no %q in %q", code, want, stderr)
		}
	}
	h.after = func(a obj) { // the labels of the first issue are not given
		if is, _ := a["data"].(obj)["repository"].(obj)["a0"].(obj); is != nil && is["marks"] != nil {
			is["labels"] = nil
		}
	}
	h.issues[2] = hubIssue(2, nil)
	_, stderr, code = runCI(t, args...)
	if want := "deskread: 1 label history was not taken from a shared answer: 1: the labels of the issue were not read. The record leaves it out"; code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, no %q in %q", code, want, stderr)
	}
	refused = true
	_, stderr, code = runCI(t, args...)
	if want := "deskread: 3 label histories were not taken from a shared answer: 3: no shared answer held the issue. The records leave them out"; code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, no %q in %q", code, want, stderr)
	}
}

// The closes and reopens of many issues are cut in the same way. They have a field of their own, so those of
// a record are not counted with its label events.
// regression: class label-events-cut-short
func TestIssueStatesAreNotCutShort(t *testing.T) {
	h := newFakeHub(t)
	for n := 1; n <= 100; n++ {
		events := []any{}
		for i := range 4 {
			events = append(events, closing([]string{"ClosedEvent", "ReopenedEvent"}[i%2], who("person", 7), nil))
		}
		for _, kind := range []string{"LabeledEvent", "LabeledEvent", "UnlabeledEvent", "LabeledEvent"} {
			events = append(events, labelled(kind, "bug", "bug", at(2), who("person", 7), nil))
		}
		h.issues[n] = hubIssue(n, obj{"timelineItems": events})
	}
	ciSetup(t, &recSrv{Server: h.Server})
	nums := slices.Sorted(maps.Keys(h.issues))
	for kind, want := range map[string]int{"issue-states": 3, "issue-record": 2} {
		h.reset()
		got, partial := readCI(t, kind, "--issue", nums...)
		rest, graph := h.sent()
		if len(partial) != 0 || len(got) != 100 || rest != 0 || graph != want {
			t.Errorf("%s: %d answers, not read: %v; %d and %d requests, want %d", kind, len(got), partial, rest, graph, want)
		}
		for n, raw := range got {
			var is ItemResult
			_ = json.Unmarshal([]byte(raw), &is)
			if is.IssueStates == nil || len(is.IssueStates.Events) != 4 || kind == "issue-record" && (is.LabelEvents == nil || len(is.LabelEvents.Events) != 4) {
				t.Errorf("%s of #%d: %.300s", kind, n, raw)
			}
		}
	}
}
