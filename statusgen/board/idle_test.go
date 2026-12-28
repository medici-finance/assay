package board

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A brief that nobody ever moved has waited since its stream was last touched, and one that was
// moved has waited since then, however busy its stream is.
func TestABriefWithoutHistoryAgesWithItsStream(t *testing.T) {
	never := func(b *tree.Brief) { b.Events = nil }
	quiet, busy := stream("a", "P1", brief("a/01", fact.Todo, 0, never)), stream("b", "P1", brief("b/01", fact.Todo, 0, never), brief("b/02", fact.Todo, 4))
	quiet.LastTouch = ago(7)
	b := Build(world(quiet, busy), Options{})
	for id, want := range map[fact.ID]int{"a/01": 2070, "b/01": 2000, "b/02": 2040} {
		if got := b.Decision(id).Score; got != want {
			t.Errorf("%s scores %d, want %d", id, got, want)
		}
	}
}

// A finding on a whole stream says something about its state. Only one that names a brief holds it.
func TestAFindingOnAStreamHoldsNoBrief(t *testing.T) {
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Todo, 1)))
	w.Reg.Findings = []tree.Record{{ID: "F1", Affects: []string{"a"}}, {ID: "F2", Affects: []string{"a/brief-02"}}}
	if got := queued(Build(w, Options{})); got != "a/01" {
		t.Errorf("on offer: %q, want only a/01", got)
	}
}
