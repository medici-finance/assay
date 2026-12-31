package tree

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Every brief comes once, also one that ByID does not give: a brief in the archive whose name a brief on
// the board has too. A finished placeholder is only in ByID.
func TestAllBriefs(t *testing.T) {
	now, namesake, old, done := &Brief{ID: "a/1"}, &Brief{ID: "a/1", Archived: true}, &Brief{ID: "b/1", Archived: true}, &Brief{ID: "a/issue-2", Archived: true}
	tr := &Tree{Streams: []*Stream{{Name: "a", Briefs: []*Brief{now}}}, Archived: []*Stream{{Name: "a", Briefs: []*Brief{namesake}}, {Name: "b", Briefs: []*Brief{old}}},
		ByID: map[fact.ID]*Brief{now.ID: now, old.ID: old, done.ID: done, "c/1": nil}}
	want := []*Brief{now, namesake, old, done}
	if got := slices.Collect(tr.All()); !slices.Equal(got, want) {
		t.Errorf("%d briefs, want %d", len(got), len(want))
	}
	for n := range want {
		var got []*Brief
		for b := range tr.All() {
			if got = append(got, b); len(got) > n {
				break
			}
		}
		if !slices.Equal(got, want[:n+1]) {
			t.Errorf("stopped after %d: %d briefs", n+1, len(got))
		}
	}
}

// A design record is judged by its own link, also a bad one, and by those of the briefs that cite it only where
// it has none.
func TestRulingsOfARecord(t *testing.T) {
	brief := func(id fact.ID, design, ruling string) *Brief { return &Brief{ID: id, Design: design, Ruling: ruling} }
	done := brief("a/0", "DR-a", "in done")
	tr := &Tree{Streams: []*Stream{{Briefs: []*Brief{brief("b/2", "DR-a", "on the board"), brief("b/3", "DR-b", "another"), brief("b/4", "DR-a", "")}}},
		Archived: []*Stream{{Briefs: []*Brief{brief("b/1", "DR-a", "in the archive")}}}, ByID: map[fact.ID]*Brief{done.ID: done}}
	for own, want := range map[string][]string{"": {"in done", "in the archive", "on the board"}, "its own": {"its own"}} {
		if got := tr.Rulings(&Record{ID: "DR-a", Fields: map[string]any{"ruling": own}}); !slices.Equal(got, want) {
			t.Errorf("with the link %q: %q, want %q", own, got, want)
		}
	}
	if got := tr.Rulings(&Record{ID: "DR-c"}); got != nil {
		t.Errorf("one that nobody cites: %q", got)
	}
}
