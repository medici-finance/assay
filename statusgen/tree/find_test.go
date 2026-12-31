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
