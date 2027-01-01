package deskkit

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// labelscut.go: GitHub cuts the label events of a shared answer short and does not say so.
//
// Observed on 1 January 2027: asked by an app, one GraphQL answer holds at most 310 label events
// (LabeledEvent and UnlabeledEvent of timelineItems) over all the issues in it, whatever else is asked.
// The others are left out with HTTP 200, without an error and with hasNextPage false: the later issues
// have none at all, and some earlier ones lack a few. Of 100 issues with 421 events, 49 came back short;
// of 60 with 288, none. totalCount is cut as well. A user account gets them all, and other lists
// (comments, reviews, cross-references, current labels, commits) go beyond that number.
//
// So every shared query for label events obeys labelEventsCut, and asks for each half of its issues again
// where that says so. The issues of ReadItems must also prove their history: its events, one after the
// other, must lead to the labels that the issue has.

// labelEventsSafe is how many label events an answer may not reach: the cap is 310.
const labelEventsSafe = 250

// labelEventsCut says whether the label events of these issues, which one answer gave under the name of
// list, may not be all. One issue alone has one page of them, which is less.
func labelEventsCut(issues map[string]json.RawMessage, list string) bool {
	n := 0
	for _, raw := range issues {
		var is map[string]json.RawMessage
		var events struct{ Nodes []json.RawMessage }
		if json.Unmarshal(raw, &is) == nil && json.Unmarshal(is[list], &events) == nil {
			n += len(events.Nodes)
		}
	}
	return n >= labelEventsSafe
}

// errCut says that an answer may lack label events.
type errCut struct{ error }

func (e errCut) Unwrap() error { return e.error }

// Why a label history is not taken from a shared answer.
const (
	LabelsNotAnswered = "no shared answer held the issue"
	labelsLong        = "the timeline is long, or its length is not certain"
	labelsNoIssue     = "the labels of the issue were not read"
	labelsUntold      = "the page could not tell (an edited label, an unknown account, or more than one page)"
	labelsOther       = "the events do not lead to the labels that the issue has"
	labelsNothing     = "no events and no labels, which proves nothing"
)

// labelDoubt says why the events of h may not be all of them, or "". carried are the labels that the
// issue has.
func labelDoubt(h *LabelHistory, carried []string) string {
	on := map[string]bool{}
	for _, e := range h.Events {
		// The forge can name one label twice as put on, so this is a set.
		if on[e.Name] = true; e.Removed {
			delete(on, e.Name)
		}
	}
	has := map[string]bool{}
	for _, name := range carried {
		has[name] = true
	}
	if !maps.Equal(on, has) {
		return labelsOther
	}
	if len(h.Events) == 0 {
		return labelsNothing // it looks like an issue whose events were all cut
	}
	return ""
}

// proved is the history of labels if it leads to the labels that the issue carries, or else the reason.
func (r ItemRead) proved(carried []string) (*LabelHistory, string) {
	if r.marks == nil {
		return nil, cmp.Or(r.untold, LabelsNotAnswered)
	}
	if why := labelDoubt(r.marks, carried); why != "" {
		return nil, why
	}
	return r.marks, ""
}

// labelsAlone counts, by reason, the histories that a shared answer was asked for and did not give.
var labelsAlone struct {
	sync.Mutex
	by map[string]int
}

// NoteLabelsAlone counts n more.
func NoteLabelsAlone(why string, n int) {
	if n == 0 {
		return
	}
	labelsAlone.Lock()
	defer labelsAlone.Unlock()
	if labelsAlone.by == nil {
		labelsAlone.by = map[string]int{}
	}
	labelsAlone.by[why] += n
}

// ResetLabelsAlone starts that count for a new run.
func ResetLabelsAlone() {
	labelsAlone.Lock()
	defer labelsAlone.Unlock()
	labelsAlone.by = nil
}

// LabelsAlone is that count, and what to say of it.
func LabelsAlone() (int, string) {
	labelsAlone.Lock()
	defer labelsAlone.Unlock()
	total, why := 0, []string{}
	for _, reason := range slices.Sorted(maps.Keys(labelsAlone.by)) {
		total += labelsAlone.by[reason]
		why = append(why, fmt.Sprintf("%d: %s", labelsAlone.by[reason], reason))
	}
	what := "label histories were"
	if total == 1 {
		what = "label history was"
	}
	return total, fmt.Sprintf("%d %s not taken from a shared answer: %s", total, what, strings.Join(why, "; "))
}
