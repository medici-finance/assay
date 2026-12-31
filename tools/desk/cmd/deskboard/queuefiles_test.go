package main

import (
	"reflect"
	"testing"
)

// A cold sweep of a queue whose file lists the snapshot carries asks nothing per PR, and says of
// every PR what the sweep that reads each list says. The PR with a renamed file is read on its
// own: its old path, a workflow file, is what makes it risk-classed.
func TestActionsReadsFileListsWithTheQueue(t *testing.T) {
	const prs, renamed = 50, 7
	perPR := newEtagForge(t, prs)
	perPR.renamed = renamed
	before := perPR.sweep(t)
	want := boardRows(t, before)

	queued := newEtagForge(t, prs)
	queued.renamed, queued.queueFiles = renamed, true
	after := queued.sweep(t)
	got := boardRows(t, after)

	for n, row := range want {
		g := got[n]
		row.OpenAge, g.OpenAge, row.ApprovedAge, g.ApprovedAge = "", "", "", ""
		if !reflect.DeepEqual(g, row) {
			t.Errorf("PR #%d: %+v\nwith a read per PR: %+v", n, g, row)
		}
	}
	if len(got) != prs || !got[renamed].RiskClassed || got[renamed+1].RiskClassed {
		t.Errorf("%d rows; the renamed workflow file must risk-class #%d alone", len(got), renamed)
	}
	if on := perPRPaths(after.all); !reflect.DeepEqual(on, []int{renamed}) {
		t.Errorf("the sweep read PRs %v on their own, want [%d]", on, renamed)
	}
	t.Logf("cold sweep of %d PRs: %d requests with a read per PR, %d with the queue's lists", prs, len(before.all), len(after.all))
	if limit := 7; len(after.all) > limit {
		t.Errorf("%d requests, the ceiling is %d: %v", len(after.all), limit, after.all)
	}
}
