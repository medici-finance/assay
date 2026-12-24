package board

import (
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

func TestDerive(t *testing.T) {
	merged := namingPull{brief: "a/01", number: 7, state: pullMerged, merge: "abcdef0123456789"}
	partial := merged
	partial.partial = true
	open := namingPull{brief: "a/01", number: 9, state: pullOpen, head: "1234567890"}
	ran := map[string]verifiedRun{"a/01": {version: 1, released: true}}
	for _, c := range []struct {
		name, gate string
		in         lifecycleInput
		want       string
	}{
		{"not asked", "model", lifecycleInput{reason: "offline"}, "unknown pr offline"},
		{"nothing", "model", lifecycleInput{lookedAt: true}, "todo pr PR search ran; no open or merged PR carries this brief's trailer"},
		{"open", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{open}}, "in-progress pr "},
		{"merged", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{open, merged}}, "implemented pr "},
		{"a part", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{partial}}, "in-progress pr "},
		{"verified", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{merged}, runs: ran}, "verified witness "},
		{"another version", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{merged}, runs: map[string]verifiedRun{"a/01": {version: 2, released: true}}},
			"unknown witness witness for v2, brief is v1"},
		{"not released", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{merged}, runs: map[string]verifiedRun{"a/01": {version: 1}}},
			"unknown witness verifyrun witness passed but evidence coverage is not released"},
		{"approved", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{merged}, runs: ran, approved: map[string]string{"a/01": "x"}}, "done witness "},
		{"an approval is no sign-off", "human", lifecycleInput{lookedAt: true, pulls: []namingPull{merged}, runs: ran, approved: map[string]string{"a/01": "x"}},
			"verified witness "},
		{"run without a merge", "model", lifecycleInput{lookedAt: true, runs: ran}, "unknown witness " + passUnmerged},
		{"unread", "model", lifecycleInput{lookedAt: true, pulls: []namingPull{merged}, undecided: map[string]string{"a/01": "x"}}, "unknown witness x"},
		{"held by a label", "model", lifecycleInput{lookedAt: true, labels: map[string][]string{"a/01": {"question"}}}, "blocked none linked issue carries a blocking label"},
	} {
		c.in.briefs = []foldedBrief{{id: "a/01", gate: c.gate, version: 1}}
		got := c.in.derive()[0]
		if have := got.Cell + " " + got.Source + " " + got.Reason; have != c.want {
			t.Errorf("%s: %q, want %q", c.name, have, c.want)
		}
	}
}

func TestPlanHistory(t *testing.T) {
	const one, two = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
	day := func(n int) time.Time { return time.Date(2026, 7, n, 12, 0, 0, 0, time.UTC) }
	h := &planHistory{seen: []*membership{
		{ref: "m", revision: "a", at: day(2), known: true, members: []string{one}},
		{ref: "m", revision: "b", at: day(4), known: true, members: []string{one, two + "@3"}},
		{ref: "m", revision: "c", at: day(6)},
	}, moves: map[string][]historyEvent{one: {{TS: "2026-07-01T00:00:00Z", To: "todo"}, {TS: "2026-07-03T00:00:00Z", To: "done"}},
		two: {{TS: "2026-07-01T00:00:00Z", To: "blocked"}}}}
	for _, c := range []struct {
		day                     int
		total, remaining, stuck int
		unknown                 string
	}{
		{1, 0, 0, 0, "m: no membership observation at or before this point"},
		{2, 1, 1, 0, ""},
		{3, 1, 0, 0, ""},
		{5, 2, 1, 1, ""},
		{7, 0, 0, 0, "m: membership unknown at c"},
	} {
		p := planPoint{}
		h.count(&p, h.plan("m", day(c.day)), day(c.day))
		if p.Counts == nil {
			p.Counts = &planCounts{}
		}
		if p.Counts.TotalWork != c.total || p.Counts.Remaining != c.remaining || p.Counts.Blocked != c.stuck || strings.Join(p.Unknown, "") != c.unknown {
			t.Errorf("day %d: %+v %v", c.day, *p.Counts, p.Unknown)
		}
	}
	var got []string
	for _, c := range h.changes("m", day(1), day(8), func(ids []string) []string { return ids }) {
		got = append(got, c.Revision+" "+c.Coverage)
	}
	if want := "a observed,b observed,c unknown"; strings.Join(got, ",") != want {
		t.Errorf("changes %v, want %s", got, want)
	}
	if _, err := h.points("m", "Local", day(5)); err == nil {
		t.Error("the zone of the machine was taken")
	}
}

func TestCriticalPath(t *testing.T) {
	r := &milestoneReport{Selected: "m", Unfinished: []reportNode{{Ref: "a", Status: "todo", Effort: "S"},
		{Ref: "b", Status: "todo", Effort: "L", Gate: "human"}, {Ref: "c", Status: "implemented"}},
		Edges: []reportEdge{{"a", "m", ""}, {"b", "c", ""}, {"c", "m", ""}}}
	if p := r.criticalPath(); strings.Join(p.Nodes, " ") != "b c m" || p.Weight != 5 {
		t.Errorf("%+v", p)
	}
	r.Edges = append(r.Edges, reportEdge{"m", "b", ""})
	if p := r.criticalPath(); len(p.Nodes) != 0 || len(p.Reasons) != 2 {
		t.Errorf("a cycle gives %+v", p)
	}
}

func TestPlanName(t *testing.T) {
	owner := &workref.Context{Cell: "c", Repo: "r"}
	known, err := workref.NewRegistry([]workref.Root{{Cell: "c", Repo: "r"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := workref.Resolve("s:m-01@2", owner, known, workref.Milestone)
	if got := planName(r); err != nil || got != "c:r:s:m-01@2" {
		t.Errorf("%q %v", got, err)
	}
}
