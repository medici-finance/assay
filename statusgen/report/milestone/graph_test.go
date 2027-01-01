package milestone

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

func key(n string) string    { return "assay:assay:delivery:b-" + n }
func mile(n string) string   { return "assay:assay:delivery:m-" + n + "@1" }
func work(at string) fact.ID { return fact.ID("delivery/" + at) }

// small is a graph of briefs and milestones that no file has to describe.
func small(t *testing.T, briefs []*tree.Brief, records map[string][2][]string) *graph {
	t.Helper()
	g := &graph{t: &tree.Tree{ByID: map[fact.ID]*tree.Brief{}}, sc: testScope(t), briefs: map[string]*tree.Brief{}, nodes: map[string]node{}, read: map[string]reading{}, accepted: map[string]Acceptance{}}
	for _, b := range briefs {
		g.t.ByID[b.ID], g.briefs[g.key(b.ID)] = b, b
	}
	for name, r := range records {
		var n node
		for i, list := range r {
			for _, ref := range list {
				kind := workref.TypedBrief
				if i == 1 {
					kind = workref.TypedMilestone
				}
				x, err := workref.Resolve(ref, g.sc.owner, g.sc.reg, kind)
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					n.contributes = append(n.contributes, x)
				} else {
					n.requires = append(n.requires, x)
				}
			}
		}
		n.stream = &tree.Stream{Status: "active"}
		g.nodes[name] = n
	}
	return g
}

func brief(at string, s fact.Status, on []string, starts ...string) *tree.Brief {
	return &tree.Brief{ID: work(at), State: fact.State{Status: s}, Depends: on, Milestones: starts}
}

func TestWhatLeadsBackToItself(t *testing.T) {
	g := small(t, []*tree.Brief{
		brief("01", fact.Todo, []string{"delivery/02"}), brief("02", fact.Todo, []string{"delivery/01"}), // these two only wait for one another
		brief("03", fact.Todo, []string{"delivery/04"}), brief("04", fact.Todo, nil, mile("02")),
		brief("05", fact.Todo, []string{"delivery/99", "elsewhere:x/01"}),
	}, map[string][2][]string{
		mile("01"): {{key("01")}, {mile("03")}}, mile("02"): {{key("03")}, nil}, mile("03"): {{key("05")}, {mile("04")}}, mile("04"): {nil, {mile("05")}}, mile("05"): {nil, {mile("04")}},
	})
	for ref, want := range map[string]bool{mile("01"): false, mile("02"): true, mile("03"): false, mile("04"): true, mile("05"): true, mile("09"): false} {
		if g.circular(ref) != want {
			t.Errorf("%s leads back to itself: not %v", ref, want)
		}
	}
	if h := g.reading(mile("02")).holds; !slices.ContainsFunc(h, func(h streamview.MilestoneHold) bool { return h.Kind == "cycle" }) {
		t.Errorf("a cycle through a brief's start is not held: %+v", h)
	}
}

func TestWhatHoldsAMilestone(t *testing.T) {
	old := brief("02", fact.Done, nil)
	old.Legacy = &tree.Legacy{Status: "nearly"}
	five := brief("05", fact.Done, nil)
	five.Meta, five.Revision = map[string]any{"version": 2}, 2
	g := small(t, []*tree.Brief{brief("01", fact.Done, nil), old, brief("03", fact.Verified, nil), five}, map[string][2][]string{
		mile("01"): {{key("01"), key("05") + "@2"}, nil}, mile("02"): {{key("02")}, nil}, mile("03"): {{key("03"), key("03") + "@1", key("05") + "@1", key("09")}, {mile("01")}},
		mile("04"): {{key("01")}, {mile("01"), mile("02"), mile("08")}},
	})
	g.accepted[mile("01")] = Acceptance{State: streamview.AcceptanceAccepted}
	g.accepted[mile("02")] = Acceptance{State: streamview.AcceptanceAccepted, Blockers: []string{"b"}}
	g.accepted[mile("04")] = Acceptance{State: streamview.AcceptanceOutstanding}
	show := func(ref string) (out []string) {
		for _, h := range g.reading(ref).holds {
			out = append(out, strings.TrimPrefix(h.Ref, "assay:assay:delivery:")+" "+h.Kind+" "+h.State)
		}
		return out
	}
	for ref, want := range map[string][]string{
		mile("01"): nil,
		mile("02"): {"b-02 coverage " + unchecked, "m-02@1 acceptance " + unsatisfied},
		mile("03"): {"b-03 work " + unsatisfied, "b-03 coverage " + unchecked, "b-05 coverage " + unchecked, "b-09 coverage " + unchecked, "m-01@1 prerequisite " + unchecked, "m-03@1 acceptance " + unchecked},
		mile("04"): {"b-02 coverage " + unchecked, "m-02@1 prerequisite " + unsatisfied, "m-08@1 coverage " + unchecked, "m-08@1 prerequisite " + unchecked, "m-04@1 acceptance " + unsatisfied},
	} {
		if got := show(ref); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", ref, got, want)
		}
	}
	for ref, want := range map[string]bool{mile("01"): false, mile("02"): true, mile("04"): true} {
		if r := g.reading(ref); r.unsure != want {
			t.Errorf("%s: whether all of it was checked is not %v: %+v", ref, want, r)
		}
	}
	for ref, want := range map[string]string{mile("01"): satisfied, mile("02"): unsatisfied, mile("03"): unchecked, mile("04"): unsatisfied} {
		if got, why := accepted(g.accepted, ref); got != want || (why == "") != (want == satisfied) {
			t.Errorf("%s: %s %q, want %s", ref, got, why, want)
		}
	}
}

func TestLifecycleUnread(t *testing.T) {
	const log = "docs/streams/.history.jsonl"
	table, files := &tree.Stream{}, &tree.Stream{Native: true}
	there := map[string]tree.PathKind{log: tree.File}
	for name, c := range map[string]struct {
		tr   tree.Tree
		want bool
	}{
		"tables, and the log is there": {tree.Tree{Streams: []*tree.Stream{files, table}, Paths: there}, false},
		"tables without the log":       {tree.Tree{Streams: []*tree.Stream{files, table}}, true},
		"records only":                 {tree.Tree{Streams: []*tree.Stream{files}}, false},
		"the log does not read":        {tree.Tree{Streams: []*tree.Stream{table}, Paths: there, Gaps: []tree.Gap{{Path: log + ":3"}}}, true},
		"a record does not read":       {tree.Tree{Streams: []*tree.Stream{files}, Gaps: []tree.Gap{{Path: "docs/streams/a/records/01/x.json"}}}, true},
		"something else does not":      {tree.Tree{Streams: []*tree.Stream{files}, Gaps: []tree.Gap{{Path: "docs/streams/a/brief-01.md"}}}, false},
	} {
		if got := lifecycleUnread(&c.tr); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestMembershipAtOneTime(t *testing.T) {
	at1, at2 := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC)
	gone := membership{ref: "a", commit: "gone", at: at2}
	for name, c := range map[string]struct {
		ms   []membership
		want string
	}{
		"it left one name and came under another": {[]membership{{ref: "a", commit: "one", at: at1, known: true}, {ref: "a", commit: "two", at: at2, known: true}, gone}, "two"},
		"the other way round":                     {[]membership{gone, {ref: "a", commit: "two", at: at2, known: true}}, "two"},
		"it is gone":                              {[]membership{{ref: "a", commit: "one", at: at1, known: true}, gone}, "gone"},
		"another one":                             {[]membership{{ref: "a", commit: "one", at: at1, known: true}, {ref: "b", commit: "two", at: at2, known: true}}, "one"},
	} {
		if m := at(c.ms, "a", at2); m == nil || m.commit != c.want {
			t.Errorf("%s: %+v, want %s", name, m, c.want)
		}
	}
	if at([]membership{gone}, "a", at1) != nil {
		t.Error("what comes later is no membership yet")
	}
	// a change that touches the milestone itself explains it before one of the same time that does not
	ms := []membership{{ref: "b", commit: "other", at: at2, known: true}, {ref: "a", commit: "own", at: at2, known: true, members: []string{"u1"}}}
	if c := changes(ms, "a", at1, at2); len(c) != 1 || c[0].Revision != "own" {
		t.Errorf("%+v", c)
	}
	// and one that took a prerequisite away is named although it is no part of the milestone any more
	ms = []membership{{ref: "b", commit: "one", at: at1, known: true, members: []string{"u2"}}, {ref: "a", commit: "one", at: at1, known: true, members: []string{"u1"}, requires: []string{"b"}},
		{ref: "b", commit: "two", at: at2}}
	if c := changes(ms, "a", at1, at2); len(c) == 0 || c[len(c)-1].Coverage != "unknown" || c[len(c)-1].Revision != "two" {
		t.Errorf("%+v", c)
	}
}
