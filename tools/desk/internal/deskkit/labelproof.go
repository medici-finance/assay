package deskkit

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// labelproof.go: a label history out of a shared answer is used only if it proves itself.
//
// GitHub has answered a shared query with histories that lacked events, for the same issues each time,
// and with nothing in the answer to say so: the list had no next page. An event that is missing is a hold
// that nobody sees. So a history must have as many events as the forge counts for it, and its events,
// one after the other, must lead to the labels that the issue has. Any other history is left out, and
// whoever needs it reads it by IssueLabelHistory.
//
// What this cannot see: a label that was put on and taken off again, where the forge leaves both events
// out and out of its count as well.

// Why a label history is not taken from a shared answer.
const (
	LabelsNotAnswered = "no shared answer held the issue"
	labelsUntold      = "the page could not tell (an edited label, an unknown account, or more than one page)"
	labelsLong        = "the timeline is long, or its length was not said"
	labelsCount       = "not as many events as the forge counts"
	labelsOther       = "the events do not lead to the labels that the issue has"
	labelsNothing     = "no events and no labels, which proves nothing"
)

// labelDoubt says why h is no proof of itself, or "". counted is how many events the forge says that
// there are, nil where it does not say, and carried are the labels that the issue has.
func labelDoubt(h *LabelHistory, counted *int, carried []string) string {
	if counted == nil || *counted != len(h.Events) {
		return labelsCount
	}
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
		return labelsNothing
	}
	return ""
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

// LabelsAlone is that count in words, the most frequent reason first, or "" for none.
func LabelsAlone() string {
	labelsAlone.Lock()
	defer labelsAlone.Unlock()
	total, why := 0, []string{}
	for _, reason := range slices.SortedFunc(maps.Keys(labelsAlone.by), func(a, b string) int {
		return cmp.Or(labelsAlone.by[b]-labelsAlone.by[a], strings.Compare(a, b))
	}) {
		total += labelsAlone.by[reason]
		why = append(why, fmt.Sprintf("%d: %s", labelsAlone.by[reason], reason))
	}
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("%d label histories were not taken from a shared answer: %s", total, strings.Join(why, "; "))
}
