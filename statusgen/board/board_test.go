package board

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

var now = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func ago(days int) time.Time { return now.AddDate(0, 0, -days) }

func human(login string) fact.Actor { return fact.Actor{Login: login, Kind: "human"} }

// brief is a brief at a status it reached some days ago.
func brief(id string, s fact.Status, days int, edit ...func(*tree.Brief)) *tree.Brief {
	b := &tree.Brief{ID: fact.ID(id), Title: "T " + id, Gate: "model", Path: "docs/streams/" + id + ".md",
		Events: []fact.Event{{V: 1, Kind: fact.KState, Brief: fact.ID(id), At: ago(days), State: &fact.StateChange{To: s}}}}
	for _, e := range edit {
		e(b)
	}
	return b
}

func depends(on ...string) func(*tree.Brief) {
	return func(b *tree.Brief) { b.Depends = on }
}

func checks(cs ...fact.Check) func(*tree.Brief) {
	return func(b *tree.Brief) { b.Checks = cs }
}

func event(e fact.Event) func(*tree.Brief) {
	return func(b *tree.Brief) {
		e.V, e.Brief = 1, b.ID
		b.Events = append(b.Events, e)
	}
}

// ran records one run that gives every check so far the same result.
func ran(days int, r fact.Result, blocker *fact.Blocker) func(*tree.Brief) {
	return func(b *tree.Brief) {
		zero := 0
		run := &fact.Run{Verdict: r, Blocker: blocker}
		for _, c := range b.Checks {
			run.Checks = append(run.Checks, fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: r, Exit: &zero, Output: "sha256:0"})
		}
		event(fact.Event{Kind: fact.KRun, At: ago(days), By: human("ann"), Run: run})(b)
	}
}

func stream(name, priority string, bs ...*tree.Brief) *tree.Stream {
	s := &tree.Stream{Name: name, Native: true, Priority: priority, Status: "active", Path: "docs/streams/" + name, Briefs: bs, LastTouch: now}
	for _, b := range bs {
		b.Stream = s
	}
	return s
}

func world(ss ...*tree.Stream) *tree.Tree {
	t := &tree.Tree{Now: now, Repo: "o/here", Streams: ss, ByID: map[fact.ID]*tree.Brief{}, Forge: &tree.Forge{}, Git: &tree.Git{}}
	for _, s := range ss {
		for _, b := range s.Briefs {
			b.State = fact.Reduce(b.Checks, b.Events)
			t.ByID[b.ID] = b
		}
	}
	return t
}

func queued(b *Board) string {
	var ids []string
	for _, d := range b.Queue {
		ids = append(ids, string(d.ID))
	}
	return strings.Join(ids, " ")
}

func codes(d *Decision) string {
	var out []string
	for _, r := range d.Reasons {
		out = append(out, fmt.Sprintf("%s:%s", r.Code, r.State))
	}
	return strings.Join(out, " ")
}

func TestReasons(t *testing.T) {
	pass := fact.Check{ID: "1", Class: "ci", Run: "true"}
	signed := func(b *tree.Brief) { b.Gate = "human" }
	edge := func(ref string) func(*tree.Brief) {
		return func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: ref, Type: "build-dep"}} }
	}
	feather := func(b *tree.Brief) { b.Feathers = []fact.Edge{{Ref: "a/01"}} }
	for _, c := range []struct {
		name  string
		need  *tree.Brief // a/01
		edit  func(*tree.Brief)
		want  string
		ready bool
	}{
		{"nothing in the way", brief("a/01", fact.Done, 1), depends("a/01"), "", true},
		{"dependency open", brief("a/01", fact.Todo, 1), depends("a/01"), "depends:fail", false},
		{"dependency missing", brief("a/01", fact.Todo, 1), depends("a/77"), "depends:unknown", false},
		{"human gate passed, unsigned", brief("a/01", fact.Implemented, 1, signed, checks(pass), ran(0, fact.Pass, nil)), depends("a/01"), "", true},
		{"human gate, checks pass but the run is held", brief("a/01", fact.Implemented, 1, signed, checks(pass), ran(0, fact.Pass, nil),
			func(b *tree.Brief) { b.Events[1].Run.Verdict = fact.Held }), depends("a/01"), "depends:fail", false},
		{"human gate passed on edited files", brief("a/01", fact.Implemented, 1, signed, checks(pass), ran(0, fact.Pass, nil),
			func(b *tree.Brief) { b.Events[1].Run.Tree = "0a1b2c3+dirty" }), depends("a/01"), "depends:fail", false},
		{"human gate, no run", brief("a/01", fact.Implemented, 1, signed, checks(pass)), depends("a/01"), "depends:fail", false},
		{"model gate passed, not verified", brief("a/01", fact.Implemented, 1, checks(pass), ran(0, fact.Pass, nil)), depends("a/01"), "depends:fail", false},
		{"a gate edge waits for the signature", brief("a/01", fact.Implemented, 1, signed, checks(pass), ran(0, fact.Pass, nil)), edge("a/01"), "gate:fail", false},
		{"a feather only advises", brief("a/01", fact.Todo, 1), feather, "feather:fail", true},
		{"unknown alias", brief("a/01", fact.Todo, 1), edge("other:x/01"), "gate:unknown", false},
		{"unread issue", brief("a/01", fact.Todo, 1), edge("#12"), "gate:unknown", false},
		{"open issue", brief("a/01", fact.Todo, 1), edge("#7"), "gate:fail", false},
		{"closed issue", brief("a/01", fact.Todo, 1), edge("#8"), "", true},
		{"closed issue, by this repository's alias", brief("a/01", fact.Todo, 1), edge("me#8"), "", true},
		{"issue of a sibling", brief("a/01", fact.Todo, 1), edge("sib#8"), "gate:unknown", false},
		{"sibling done", brief("a/01", fact.Todo, 1), edge("sib:x/01"), "", true},
		{"sibling open", brief("a/01", fact.Todo, 1), edge("sib:x/02"), "gate:fail", false},
		{"sibling not checked out", brief("a/01", fact.Todo, 1), edge("gone:x/02"), "gate:unknown", false},
		{"homed elsewhere", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.HomedIn = "other" }, "homed-elsewhere:fail", false},
		{"blocked by the environment", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.BlockedBy = "env" }, "environment:fail", false},
		{"no file", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.Path = "" }, "no-brief-file:unknown", false},
		{"untriaged issue", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.Intake = "classification-needed" }, "untriaged:fail", false},
		{"claimed", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.ID = "a/09" }, "claimed:fail", false},
		{"open finding", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.ID = "a/08" }, "open-finding:fail", false},
		{"landed already", brief("a/01", fact.Todo, 1), event(fact.Event{Kind: fact.KDelivery, At: ago(0), Delivery: &fact.Delivery{PR: 4}}), "delivered-not-recorded:fail", false},
		{"landed next door", brief("a/01", fact.Todo, 1), func(b *tree.Brief) { b.ID = "a/07" }, "merged-next-door:fail", false},
		{"landed next door in part, and in work", brief("a/01", fact.Todo, 1), func(b *tree.Brief) {
			b.ID = "a/07"
			event(fact.Event{Kind: fact.KState, At: ago(0), State: &fact.StateChange{From: fact.Todo, To: fact.InProgress}})(b)
		}, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := brief("a/02", fact.Todo, 1, c.edit)
			w := world(stream("a", "P1", c.need, b))
			w.Forge = &tree.Forge{Branches: tree.Read("feat/a-09-thing"), Issues: map[int]*tree.Issue{7: {State: "open"}, 8: {State: "closed", States: tree.Read(tree.StateEvent{Closed: true})}}}
			w.Reg.Findings = []tree.Record{{ID: "F1", Affects: []string{"a/08"}}, {ID: "F2", Status: "resolved", Affects: []string{"a/02"}}}
			w.Reg.Aliases = map[string]tree.Alias{"gone": {Repo: "o/gone"}, "me": {Repo: w.Repo},
				"sib": {Repo: "o/sib", Streams: world(stream("x", "P1", brief("x/01", fact.Done, 1), brief("x/02", fact.Todo, 1))).Streams}}
			w.NextDoorBy(func() (map[fact.ID][]tree.Landing, []string) {
				return map[fact.ID][]tree.Landing{"a/07": {{Cite: tree.Cite{Repo: "o/far", PR: 9}}}}, nil
			})
			d := Build(w, Options{}).Decision(b.ID)
			if codes(d) != c.want || d.Offered != c.ready {
				t.Errorf("got %q offered=%v, want %q offered=%v", codes(d), d.Offered, c.want, c.ready)
			}
		})
	}
}

func TestWorkUnderWayIsNotTakenBack(t *testing.T) {
	b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.InProgress, 1, depends("a/01")))), Options{})
	if d := b.Decision("a/02"); !d.Offered || codes(d) != "depends:fail" {
		t.Errorf("offered=%v %s", d.Offered, codes(d))
	}
}

// landing puts the merge that the handoff tests name on the default branch, where it still stands.
func landing(t *tree.Tree) *tree.Tree {
	c := &tree.Commit{Hash: strings.Repeat("a", 40), Parents: []string{strings.Repeat("0", 40)}, At: ago(5), PR: 4, Files: []string{"x.go"}, Code: true}
	t.Git = &tree.Git{Head: c.Hash, Commits: []*tree.Commit{c}, ByHash: map[string]*tree.Commit{c.Hash: c}, Landing: map[*tree.Commit]*tree.Commit{c: c}}
	t.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) { return tree.Since{Revision: 1}, nil })
	return t
}

// What becomes of a delivery after it landed counts for whoever would build on it.
func TestHandoffOfWorkThatStands(t *testing.T) {
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4, Merge: strings.Repeat("a", 40)}})
	calls := func(covers string) func(*tree.Brief) {
		return func(b *tree.Brief) {
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": "o/here#4", "covers": covers}}}
		}
	}
	for name, c := range map[string]struct {
		since tree.Since
		err   error
		with  func(*tree.Brief)
		want  string
	}{
		"it stands":               {tree.Since{Revision: 2}, nil, calls("full"), ""},
		"it was taken back":       {tree.Since{Revision: 2, Undone: "abc"}, nil, calls("full"), "handoff:fail receipt-stale"},
		"the brief asks for more": {tree.Since{Revision: 1}, nil, calls("full"), "handoff:fail receipt-stale"},
		"it is a part":            {tree.Since{Revision: 2}, nil, calls("partial"), "handoff:fail awaiting-delivery"},
		"the brief came later":    {tree.Since{}, nil, calls("full"), "handoff:unknown the brief was not there"},
		"nobody read what came":   {tree.Since{}, errors.New("cut off"), calls("full"), "handoff:unknown whether the delivery still stands is not known: cut off"},
		"which part, nobody knows": {tree.Since{Revision: 2}, nil, func(b *tree.Brief) {
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": "zz#4", "covers": "partial"}}}
		}, "handoff:unknown whether a delivery holds the whole work"},
	} {
		p := brief("a/01", fact.Implemented, 5, checks(fact.Check{ID: "3", Class: "ci", Run: "true"}), landed, ran(4, fact.Pass, nil), c.with)
		p.Revision, p.Handoffs = 2, []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
		w := landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01")))))
		w.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) { return c.since, c.err })
		d := Build(w, Options{}).Decision("a/02")
		got := codes(d)
		if len(d.Reasons) > 0 {
			got += " " + d.Reasons[0].Detail
		}
		if c.want == "" && got != "" || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// A run by an account on GitLab leaves the handoff open.
func TestHandoffRunOnGitLab(t *testing.T) {
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4, Merge: strings.Repeat("a", 40)}})
	for login, want := range map[string]string{"checker": "handoff:unknown", "checker[bot]": ""} {
		p := brief("a/01", fact.Implemented, 5, checks(fact.Check{ID: "3", Class: "ci", Run: "true"}), landed, ran(4, fact.Pass, nil))
		p.Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
		by := fact.Actor{Login: login, UID: 7, Kind: "app"}
		p.Events[len(p.Events)-1].By = by
		w := landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01")))))
		w.Config = &tree.Config{Bots: map[string]fact.Actor{"verifier": by}}
		if got := codes(Build(w, Options{}).Decision("a/02")); got != want {
			t.Errorf("%s: %q, want %q", login, got, want)
		}
	}
}

func TestHandoff(t *testing.T) {
	contract := fact.Check{ID: "3", Class: "ci", Run: "true"}
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4, Merge: strings.Repeat("a", 40)}})
	seals := map[string]bool{}
	for _, c := range []struct {
		name string
		with []func(*tree.Brief)
		want string
	}{
		{"not landed", nil, "handoff:fail"},
		{"landed, contract not run", []func(*tree.Brief){landed}, "handoff:fail"},
		{"run is older than the landing", []func(*tree.Brief){landed, ran(6, fact.Pass, nil)}, "handoff:fail"},
		{"contract failed", []func(*tree.Brief){landed, ran(4, fact.Fail, nil)}, "handoff:fail"},
		{"contract not finished", []func(*tree.Brief){landed, ran(4, fact.Held, nil)}, "handoff:unknown"},
		{"only a list says it landed", []func(*tree.Brief){event(fact.Event{Kind: fact.KDelivery, At: ago(5), Basis: fact.Inferred, Delivery: &fact.Delivery{PR: 4}}), ran(4, fact.Pass, nil)}, "handoff:fail"},
		{"contract passed", []func(*tree.Brief){landed, ran(4, fact.Pass, nil)}, ""},
		{"contract passed again", []func(*tree.Brief){landed, ran(4, fact.Pass, nil), ran(3, fact.Pass, nil)}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := brief("a/01", fact.Implemented, 5, append([]func(*tree.Brief){checks(contract)}, c.with...)...)
			p.Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
			b := Build(landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01"))))), Options{})
			if got := codes(b.Decision("a/02")); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			// What a worker is handed: one line for each edge, and the commit to start from when it is open.
			hs := b.Eligibility(b.Decision("a/02")).Handoffs
			if len(hs) != 1 || hs[0].Producer != "a/01" || hs[0].Needs != "landed" || hs[0].Contract != "3" || (hs[0].State == "satisfied") != (c.want == "") {
				t.Fatalf("handed over: %+v", hs)
			}
			if h := hs[0]; c.want != "" && h.Landing+h.Digest+h.Result != "" {
				t.Errorf("a start without a proof: %+v", h)
			} else if c.want == "" && (h.Landing != strings.Repeat("a", 40) || h.Result != "pass" || !regexp.MustCompile(`^cr1-[0-9a-f]{24}$`).MatchString(h.Digest) || seals[h.Digest]) {
				t.Errorf("proven: %+v", h)
			} else {
				seals[h.Digest] = c.want == ""
			}
		})
	}
	// Nothing is handed to a brief that waits for the producer itself, needs no early start or is finished.
	for name, bs := range map[string][]*tree.Brief{
		"the producer is verified": {brief("a/01", fact.Verified, 5, checks(contract), landed, ran(4, fact.Pass, nil)), brief("a/02", fact.Todo, 1, depends("a/01"))},
		"it is delivered already":  {brief("a/01", fact.Implemented, 5, checks(contract), landed, ran(4, fact.Pass, nil)), brief("a/02", fact.Implemented, 1, depends("a/01"))},
		"for another brief":        {brief("a/01", fact.Implemented, 5, checks(contract), landed, ran(4, fact.Pass, nil)), brief("a/03", fact.Todo, 1, depends("a/01"))},
	} {
		bs[0].Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
		b := Build(landing(world(stream("a", "P1", bs...))), Options{})
		if hs := b.Transfers(b.Decision(bs[1].ID)); len(hs) != 0 {
			t.Errorf("%s: %+v", name, hs)
		}
	}
}

// recorded is a repository with one stream and a record for each milestone of recs.
func recorded(t *testing.T, recs map[string]struct{ contributes, needs string }, bs ...*tree.Brief) *tree.Tree {
	t.Helper()
	raw, err := os.ReadFile("../testdata/milestone-support/13/tree/docs/streams/stream-y/milestones/m-01-y-capability.md")
	if err != nil {
		t.Fatal(err)
	}
	s := stream("a", "P1", bs...)
	s.Meta = map[string]any{"reader-requirements": map[string]any{"schema": "reader-requirements-v1",
		"required": []any{map[string]any{"operation": "syntax", "schemas": []any{"milestone-v1"}, "semantics": []any{}}}}}
	w := world(s)
	w.Root, w.Reg = t.TempDir(), tree.Registers{Cell: "assay", Self: "assay", Aliases: map[string]tree.Alias{"assay": {Repo: w.Repo, Cell: "assay"}}}
	dir := filepath.Join(w.Root, s.Path, "milestones")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for n, r := range recs {
		if r.needs != "" {
			r.needs = `"` + r.needs + `"`
		}
		page := strings.NewReplacer("assay:assay:stream-y:b-01", r.contributes, "stream-y:m-01", "a:"+n, "requires-milestones: []", "requires-milestones: ["+r.needs+"]").Replace(string(raw))
		if err := os.WriteFile(filepath.Join(dir, n+"-x.md"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// What the records of the milestones say holds a brief, whichever field names them.
func TestMilestone(t *testing.T) {
	type record = struct{ contributes, needs string }
	for name, c := range map[string]struct {
		first, second record
		want          string
	}{
		"nothing is left, and nobody can say that it was accepted": {record{"a:b-01", ""}, record{"a:b-01", ""}, "unknown whether a:m-01@1 was accepted could not be checked"},
		"a brief is left":   {record{"a:b-02", ""}, record{"a:b-02", ""}, "fail a/02 is todo"},
		"it needs a circle": {record{"a:b-01", "a:m-02@1"}, record{"a:b-01", "a:m-02@1"}, "fail a:m-02@1 waits for itself"},
	} {
		b3 := brief("a/03", fact.Todo, 1, func(b *tree.Brief) { b.Milestones, b.Gates = []string{"a:m-01@1"}, []fact.Edge{{Ref: "a:m-01@1"}} })
		w := recorded(t, map[string]record{"m-01": c.first, "m-02": c.second}, brief("a/01", fact.Done, 1), brief("a/02", fact.Todo, 1), b3)
		d := Build(w, Options{}).Decision("a/03")
		if len(d.Reasons) != 2 || d.Reasons[0].Code != Gate || d.Reasons[1].Code != Milestone {
			t.Errorf("%s: %+v", name, d.Reasons)
			continue
		}
		for _, r := range d.Reasons {
			if got := r.State.String() + " " + r.Detail; got != c.want {
				t.Errorf("%s: %s: %q, want %q", name, r.Code, got, c.want)
			}
		}
	}
}

// Every milestone that is not known to be reached holds the brief, and the board says why.
func TestMilestoneStates(t *testing.T) {
	type record = struct{ contributes, needs string }
	for ref, want := range map[string]string{
		"a:m-01@1":       "fail a/02 is todo",
		"a:m-02@1":       "fail a/02 is todo", // through the one it needs
		"a:m-03@1":       "unknown whether a:m-03@1 was accepted could not be checked",
		"assay:a:m-01@1": "fail a/02 is todo",
		"a:m-01@2":       "unknown there is no record of a:m-01@2: no m-01-<name>.md with contract-version 2 in docs/streams/a/milestones",
		"b:m-01@1":       "unknown there is no record of b:m-01@1: no such stream",
		"far:b:m-01@1":   "unknown alias far could not be followed: nothing here says that readers of this repository may see it",
		"lost:b:m-01@1":  "unknown alias lost is not in docs/streams/graph-repos.yaml",
		"a:m-01":         "unknown not a versioned milestone reference",
	} {
		w := recorded(t, map[string]record{"m-01": {"a:b-02", ""}, "m-02": {"a:b-01", "a:m-01@1"}, "m-03": {"a:b-01", ""}},
			brief("a/01", fact.Done, 1), brief("a/02", fact.Todo, 1), brief("a/03", fact.Todo, 1, func(b *tree.Brief) { b.Milestones = []string{ref} }))
		w.Reg.Aliases["far"] = tree.Alias{Repo: "o/far", Cell: "assay"}
		d := Build(w, Options{}).Decision("a/03")
		if len(d.Reasons) != 1 || d.Reasons[0].Code != Milestone || d.Reasons[0].Ref != ref {
			t.Errorf("%s: %+v", ref, d.Reasons)
		} else if got := d.Reasons[0].State.String() + " " + d.Reasons[0].Detail; got != want {
			t.Errorf("%s: %q, want %q", ref, got, want)
		}
	}
}

func TestScoreAndOrder(t *testing.T) {
	valued := func(v string) func(*tree.Brief) { return func(b *tree.Brief) { b.Value = v } }
	b := Build(world(
		stream("p0", "P0", brief("p0/01", fact.Todo, 0)),
		stream("p1", "P1", brief("p1/01", fact.Todo, 3), brief("p1/02", fact.Todo, 90, valued("low")),
			brief("p1/03", fact.Todo, 0, depends("p1/01")), brief("p1/04", fact.Todo, 0, depends("p1/03"))),
		stream("p2", "P2", brief("p2/01", fact.Todo, 0, valued("high")), brief("p2/02", fact.Todo, 0, valued("high"))),
	), Options{})
	want := map[fact.ID]int{"p0/01": 3000, "p1/01": 2000 + 30 + 2*500, "p1/02": 2000 + 300 - 200, "p1/03": 2500, "p2/01": 1200}
	for id, n := range want {
		if d := b.Decision(id); d.Score != n {
			t.Errorf("%s scores %d, want %d", id, d.Score, n)
		}
	}
	if got := queued(b); got != "p1/01 p0/01 p1/02 p2/01 p2/02" {
		t.Errorf("order: %s", got)
	}
	for i, d := range b.Queue {
		if d.Rank != i+1 {
			t.Errorf("%s has rank %d at %d", d.ID, d.Rank, i+1)
		}
	}
}

func many(stream string, n int) (out []*tree.Brief) {
	for i := range n {
		out = append(out, brief(fmt.Sprintf("%s/%02d", stream, i+1), fact.Todo, 1))
	}
	return out
}

func TestCaps(t *testing.T) {
	serial := stream("c", "P1", many("c", 3)...)
	serial.MaxConcurrent = 1
	w := world(stream("a", "P0", many("a", 6)...), stream("b", "P1", many("b", 6)...), serial)
	w.Forge.Branches = tree.Read("feat/a-01-x")
	b := Build(w, Options{Limits: Limits{Span: 6}})
	if got := queued(b); got != "a/02 a/03 a/04 b/01 b/02 b/03" {
		t.Errorf("queue: %s", got)
	}
	for id, want := range map[fact.ID]string{"a/01": "claimed:fail", "a/05": "stream-cap:fail", "b/04": "span-cap:fail", "c/01": "span-cap:fail"} {
		if got := codes(b.Decision(id)); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	if got := queued(Build(w, Options{})); !strings.HasSuffix(got, " c/01") {
		t.Errorf("a serial stream offers one: %s", got)
	}
	w.Forge = nil
	b = Build(w, Options{})
	if got := codes(b.Decision("c/01")); b.Claims.Known || got != "in-flight-unknown:unknown" {
		t.Errorf("claims unread: known=%v c/01 %s", b.Claims.Known, got)
	}
}

func drive(slug string, fields map[string]any, items ...any) tree.Record {
	f := map[string]any{"state": "active", "declared-by": "ann", "intensity": "push", "starts": "2026-11-25", "expires": "2026-12-05", "items": items}
	for k, v := range fields {
		f[k] = v
	}
	return tree.Record{ID: slug, Fields: f}
}

func TestDrives(t *testing.T) {
	build := func(ds ...tree.Record) *Board {
		w := world(stream("a", "P0", many("a", 2)...), stream("b", "P1", many("b", 8)...), stream("c", "P2", many("c", 2)...))
		w.Reg.Drives = ds
		return Build(w, Options{})
	}
	b := build(drive("go", nil, map[string]any{"stream": "c"}))
	if got := queued(b); !strings.HasPrefix(got, "a/01 a/02 c/01 c/02 b/01") || b.Decision("c/01").Boost != 1500 || b.Decision("c/01").Drive != "go" {
		t.Errorf("boosted: %s, %+v", got, b.Decision("c/01"))
	}
	if s := b.Drives.Status[0]; s.State != "ROLLING" || s.Progress != [2]int{0, 2} {
		t.Errorf("status %+v", s)
	}
	b = build(drive("wide", nil, map[string]any{"stream": "b", "drive-stream-cap": 1}))
	if got := b.Decision("b/01").Boost; got != 899 && got != 900 {
		t.Errorf("a drive over two thirds of the board gives %d", got)
	}
	if got := codes(b.Decision("b/02")); got != "stream-cap:fail" {
		t.Errorf("the drive's own cap: %s", got)
	}
	one := map[string]any{"stream": "c"}
	for name, ds := range map[string][]tree.Record{
		"expired":        {drive("d", map[string]any{"expires": "2026-11-29"}, one)},
		"too long":       {drive("d", map[string]any{"starts": "2026-11-01"}, one)},
		"undeclared":     {drive("d", map[string]any{"declared-by": ""}, one)},
		"bad intensity":  {drive("d", map[string]any{"intensity": "max"}, one)},
		"unknown stream": {drive("d", nil, map[string]any{"stream": "zz"})},
		"bare issue":     {drive("d", nil, map[string]any{"issue": "#4"})},
		"three at once":  {drive("d", nil, one), drive("e", nil, one), drive("f", nil, one)},
	} {
		if b := build(ds...); len(b.Drives.Refused) != len(ds) || b.Decision("c/01").Boost != 0 {
			t.Errorf("%s: refused %v, boost %d", name, b.Drives.Refused, b.Decision("c/01").Boost)
		}
	}
	for _, f := range []map[string]any{{"state": "ended"}, {"starts": "2026-12-01"}} {
		if b := build(drive("d", f, one)); len(b.Drives.Refused)+len(b.Drives.Active) != 0 {
			t.Errorf("%v should be quiet: %+v", f, b.Drives)
		}
	}
}

func TestBuckets(t *testing.T) {
	ci := fact.Check{ID: "1", Class: "ci", Run: "go test ./..."}
	kube := fact.Check{ID: "2", Class: "cluster", Run: "kubectl get pods"}
	judged := fact.Check{ID: "3", Class: "model"}
	gate := func(b *tree.Brief) { b.Gate = "human" }
	blocked := func(kind, ref string) *fact.Blocker { return &fact.Blocker{Kind: kind, Ref: ref} }
	parked := func(b *tree.Brief) { b.Title = "parked" }
	edited := func(b *tree.Brief) { b.Checks = []fact.Check{{ID: "1", Class: "ci", Run: "go test -count=1 ./..."}} }
	calledPass := func(b *tree.Brief) { b.Events[len(b.Events)-1].Run.Verdict = fact.Pass }
	calledFail := func(b *tree.Brief) { b.Events[len(b.Events)-1].Run.Verdict = fact.Fail }
	calledHeld := func(b *tree.Brief) { b.Events[len(b.Events)-1].Run.Verdict = fact.Held }
	two := fact.Check{ID: "2", Class: "ci", Run: "go vet ./..."}
	rest := func(b *tree.Brief) { // check 1 passes, and one that only a person answers stays open
		b.Checks = append(slices.Clone(b.Checks), fact.Check{ID: "9", Class: "human"})
		ran(1, fact.Held, nil)(b)
		b.Events[len(b.Events)-1].Run.Checks = []fact.CheckResult{{ID: "1", Hash: b.Checks[0].Hash(), Result: fact.Pass}, {ID: "9", Result: fact.Held}}
	}
	gone := fact.Check{ID: "0", Class: "ci", Run: "make"}
	failedOn := func(id string) func(*tree.Brief) { // and the other checks pass
		return func(b *tree.Brief) {
			ran(2, fact.Pass, nil)(b)
			calledFail(b)
			for i, c := range b.Checks {
				if c.ID == id {
					b.Events[len(b.Events)-1].Run.Checks[i].Result = fact.Fail
				}
			}
		}
	}
	textLost := func(b *tree.Brief) { b.Events[len(b.Events)-1].Run.Checks[0].Hash = "" }
	stopped := ran(1, fact.Held, nil)
	for _, c := range []struct {
		name string
		at   fact.Status
		with []func(*tree.Brief)
		want string
	}{
		{"never run", fact.Implemented, []func(*tree.Brief){checks(ci)}, "runner-pending|verify runner|verify-run"},
		{"needs a cluster", fact.Implemented, []func(*tree.Brief){checks(kube)}, "environment-blocked|operator|run-check"},
		{"needs a cluster, the rest passed", fact.Implemented, []func(*tree.Brief){checks(ci, kube), ran(1, fact.Pass, nil), func(b *tree.Brief) {
			b.Events[1].Run.Checks = b.Events[1].Run.Checks[:1]
			b.Events[1].Run.Verdict = fact.Held
		}}, "environment-blocked|operator|run-check"},
		{"needs a cluster, the rest never ran", fact.Implemented, []func(*tree.Brief){checks(ci, kube)}, "desk-actionable|verify-desk|run-unanswered"},
		{"needs a cluster, the rest could not run", fact.Implemented, []func(*tree.Brief){checks(ci, kube), ran(1, fact.Held, nil)}, "environment-blocked|operator|run-check"},
		{"needs a judge", fact.Implemented, []func(*tree.Brief){checks(judged)}, "desk-actionable|verify-desk|judge"},
		{"failed with an issue", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("implementation", "o/r#3"))}, "implementer rework|worker|fix"},
		{"failed, reason unrecorded", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, nil)}, "implementer rework|worker|mend-failure"},
		{"failed, and the blocker is an empty one", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("", "none"))}, "implementer rework|worker|mend-failure"},
		{"failed, and nobody knows the kind of its issue", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("unknown", "o/r#3"))}, "desk-actionable|verify-desk|judge"},
		{"failed, and the rest needs a cluster", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, nil), checks(ci, kube)}, "implementer rework|worker|mend-failure"},
		{"failed, and the check was edited since", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, nil), edited}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"failed, and what replaced the check needs a cluster", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, nil), checks(kube)}, "environment-blocked|operator|repeat-failed-check"},
		{"failed, and was held after an edit", fact.Implemented, []func(*tree.Brief){checks(ci), ran(2, fact.Fail, nil), edited, ran(1, fact.Held, nil)}, "environment-blocked|operator|repeat-failed-check"},
		{"mended, and only a person's check is open", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(2, fact.Fail, nil), rest, onHold}, "only a person|driver|lift-hold"},
		{"failed twice, and only one of them mended", fact.Implemented, []func(*tree.Brief){checks(ci, two), ran(2, fact.Fail, nil), rest}, "implementer rework|worker|mend-failure"},
		{"passed, then failed in a held run, then mended", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(3, fact.Pass, nil), ran(2, fact.Fail, nil), calledHeld, rest}, "implementer rework|worker|satisfy-gate"},
		{"failed without saying where, and its checks passed in a held run", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(3, fact.Pass, nil), calledFail, rest}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"failed, was replaced, and the rest passed", fact.Implemented, []func(*tree.Brief){gate, checks(gone, ci), failedOn("0"), checks(ci), rest, onHold}, "only a person|driver|lift-hold"},
		{"failed, was replaced, and the rest did not pass again", fact.Implemented, []func(*tree.Brief){checks(gone, ci), failedOn("0"), checks(ci)}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"failed, was replaced, and only one of the rest passed", fact.Implemented, []func(*tree.Brief){checks(gone, ci, two), failedOn("0"), checks(ci, two), rest}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"failed, was replaced, and the rest passed before an edit", fact.Implemented, []func(*tree.Brief){checks(gone, ci), failedOn("0"), checks(ci), rest, edited}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"failed, was replaced, and nobody knows which text of the rest passed", fact.Implemented, []func(*tree.Brief){checks(gone, ci), failedOn("0"), checks(ci), rest, textLost}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"failed without saying where, and on hold", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil), calledFail, onHold}, "desk-actionable|verify-desk|repeat-failed-run"},
		{"called a pass over a failed check, no blocker", fact.Verified, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, nil), calledPass}, "implementer rework|worker|mend-failure"},
		{"waits on a person", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("human-action", "o/r#3"))}, "environment-blocked|operator|read-human-action"},
		{"environment", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("environment", "o/r#3"))}, "environment-blocked|operator|environment"},
		{"passed at a human gate, not delivered", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil)}, "implementer rework|worker|satisfy-gate"},
		{"passed, then blocked", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(2, fact.Pass, nil), ran(1, fact.Held, blocked("environment", "x"))}, "environment-blocked|operator|environment"},
		{"verified at a human gate", fact.Verified, []func(*tree.Brief){gate, checks(ci)}, "desk-actionable|verify-desk|run-unanswered"},
		{"verified, review pending", fact.Verified, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, "runner-pending|CI auto-flip|auto-flip"},
		{"held, reason unrecorded", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Held, nil)}, "environment-blocked|operator|run-check"},
		{"edited since it was held", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Held, nil), edited}, "environment-blocked|operator|run-check"},
		{"stopped before any check", fact.Implemented, []func(*tree.Brief){stopped, checks(ci)}, "desk-actionable|verify-desk|run-unanswered"},
		{"called a pass over a failed check", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Fail, blocked("check-definition", "o/r#3")), calledPass}, "implementer rework|worker|fix"},
		{"passed, then a check failed", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(2, fact.Pass, nil), ran(1, fact.Fail, blocked("human-action", "o/r#3"))}, "environment-blocked|operator|read-human-action"},
		{"signed for, but an edited check is owed", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil), edited}, "desk-actionable|verify-desk|gather-witness"},
		{"passed, but on hold", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil), onHold}, "only a person|driver|lift-hold"},
		{"no run yet, with open remarks", fact.Implemented, []func(*tree.Brief){gate, checks(ci), remarks}, "desk-actionable|verify-desk|run-unanswered"},
		{"parked stream", fact.Implemented, []func(*tree.Brief){parked, checks(ci)}, "shelved||"},
	} {
		t.Run(c.name, func(t *testing.T) {
			br := brief("a/01", c.at, 3, c.with...)
			s := stream("a", "P1", br)
			if br.Title == "parked" {
				s.Status = "parked"
			}
			w := Build(world(s), Options{}).Waiting[0]
			if got := fmt.Sprintf("%s|%s|%s", w.Bucket, w.Owner, w.Act.Kind); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// TestABlockerStands: what stops a brief stays on the board, with its issue, until the checks it
// stopped have passed.
func TestABlockerStands(t *testing.T) {
	one, two := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}
	run := func(days int, v fact.Result, b *fact.Blocker, basis fact.Basis, results ...fact.Result) func(*tree.Brief) {
		e := fact.Event{Kind: fact.KRun, At: ago(days), Basis: basis, Run: &fact.Run{Verdict: v, Blocker: b}}
		for i, r := range results {
			c := []fact.Check{one, two}[i]
			e.Run.Checks = append(e.Run.Checks, fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: r, Output: "sha256:1"})
		}
		return event(e)
	}
	const p, f, h, table, tool = fact.Pass, fact.Fail, fact.Held, fact.Imported, fact.Recorded
	at := &fact.Blocker{Kind: "environment", Ref: "o/r#3"}
	signed := func(b *tree.Brief) { b.Gate = "human"; b.Risk.Customer = true }
	for _, c := range []struct {
		name, want string
		with       []func(*tree.Brief)
	}{
		{"the check it stopped passed", "satisfy-gate|no merged change has delivered this brief, and this one carries no work|", []func(*tree.Brief){run(2, h, at, tool, p, h), run(1, p, nil, table, p, p)}},
		{"passed in two runs", "satisfy-gate|no merged change has delivered this brief, and this one carries no work|", []func(*tree.Brief){run(3, h, at, tool, h, h), run(2, h, nil, table, p), run(1, p, nil, table, p, p)}},
		{"another check passed", "environment|o/r#3|run checks 2 again", []func(*tree.Brief){run(2, h, at, tool, p, h), run(1, h, nil, table, p)}},
		{"it stopped no check, and a table came later", "environment|o/r#3|", []func(*tree.Brief){run(2, h, at, tool, p, p), run(1, p, nil, table, p, p)}},
		{"it stopped no check, and a tool ran again", "satisfy-gate|no merged change has delivered this brief, and this one carries no work|", []func(*tree.Brief){run(2, p, at, tool, p, p), run(1, p, nil, tool, p, p)}},
		{"it stopped the run before any check", "environment|o/r#3|run checks 2 again", []func(*tree.Brief){run(2, h, at, tool), run(1, h, nil, table, p)}},
		{"a later run says no more than that it passed", "environment|o/r#3|run checks 1, 2 again", []func(*tree.Brief){run(2, h, at, tool, h, h), run(1, p, nil, table)}},
		{"a pass for the whole table", "verify-run||", []func(*tree.Brief){run(2, f, at, tool, f, h), run(1, p, nil, table, fact.Unknown, fact.Unknown)}},
		{"a blocker without an issue", "file-blocker|reword row 2|run checks 2 again", []func(*tree.Brief){run(1, f, &fact.Blocker{Kind: "check-definition", Ref: "reword row 2"}, tool, p, f)}},
		{"the other lane of the same run", "environment|o/r#3|", []func(*tree.Brief){run(1, h, at, tool, p, h), run(1, h, nil, tool, p, p)}},
		{"it was moved on since", "auto-flip||", []func(*tree.Brief){run(2, p, at, tool, p, p), event(fact.Event{Kind: fact.KState, At: ago(1), State: &fact.StateChange{From: fact.Implemented, To: fact.Verified}})}},
		{"it still fails", "environment|o/r#3|run checks 2 again", []func(*tree.Brief){run(3, f, at, tool, p, f), run(2, p, nil, table), run(1, f, nil, table, p, f)}},
		{"at a signature, the witness comes after", "environment|o/r#3|run checks 1, 2 again with a witness", []func(*tree.Brief){signed, run(1, p, at, tool, p, p)}},
		{"a hold that nobody explained", "explain-hold||", []func(*tree.Brief){run(1, h, nil, tool, p, p)}},
		{"a failure of the whole run", "repeat-failed-run|1, 2|", []func(*tree.Brief){run(1, f, nil, tool, p, p)}},
		{"a failure of the whole run, beside a check for a person", "repeat-failed-run|1, 2|", []func(*tree.Brief){run(1, f, nil, tool, p, p), checks(one, two, fact.Check{ID: "9", Class: "human"})}},
		{"a failure of the whole run, and all is for a person", "repeat-failed-run|9|", []func(*tree.Brief){run(1, f, nil, tool), checks(fact.Check{ID: "9", Class: "human"})}},
		{"a failure of the run beside a check not run", "repeat-failed-run|2|", []func(*tree.Brief){run(1, f, nil, tool, p)}},
		{"a failure that nobody explained", "mend-failure|2|", []func(*tree.Brief){run(2, p, nil, tool, p, p), run(1, h, nil, tool, p, f)}},
	} {
		w := Build(world(stream("a", "P1", brief("a/01", fact.Implemented, 1, append([]func(*tree.Brief){checks(one, two)}, c.with...)...))), Options{}).Waiting[0]
		if got := w.Act.Kind + "|" + w.Act.Ref + "|" + w.Act.Then; got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if w.Act.Ref != "" && (!strings.Contains(w.Act.String(), w.Act.Ref) || !strings.HasSuffix(w.Act.String(), w.Act.Then)) {
			t.Errorf("%s: reads %q", c.name, w.Act)
		}
	}
}

// TestCleared: a brief that passed waits for whoever the gate names, or for the next flip.
func TestCleared(t *testing.T) {
	at := func(owner string, r fact.Result) gate.Reason {
		return gate.Reason{Owner: owner, Detail: "it", Result: r}
	}
	for _, c := range []struct {
		why  []gate.Reason
		want string
	}{
		{nil, "runner-pending|CI auto-flip|next-flip"},
		{[]gate.Reason{at("human", fact.Held)}, "only a person|driver|satisfy-gate"},
		{[]gate.Reason{at("human", fact.Held), at("operator", fact.Unknown)}, "environment-blocked|operator|satisfy-gate"},
		{[]gate.Reason{at("human", fact.Held), at("reviewer", fact.Fail)}, "desk-actionable|verify-desk|satisfy-gate"},
		{[]gate.Reason{at("author", fact.Fail)}, "implementer rework|worker|satisfy-gate"},
		{[]gate.Reason{at("verifier", fact.Fail)}, "desk-actionable|verify-desk|satisfy-gate"},
	} {
		b, o, a := cleared(c.why)
		if got := fmt.Sprintf("%s|%s|%s", b, o, a.Kind); got != c.want {
			t.Errorf("%v: %s, want %s", c.why, got, c.want)
		}
	}
}

func TestDebtHoldsTheWorkThatWouldAddToIt(t *testing.T) {
	bs := many("a", 1)
	q := "verification-debt"
	bs[0].Measures = &q
	for i := range debtLimit + 1 {
		bs = append(bs, brief(fmt.Sprintf("a/%02d", i+50), fact.Implemented, 1, checks(fact.Check{ID: "1", Class: "model"})))
	}
	b := Build(world(stream("a", "P1", bs...)), Options{})
	if got := codes(b.Decision("a/01")); got != "drain-first:fail" || !b.Debt.Breached() {
		t.Errorf("%s with debt %+v", got, b.Debt)
	}
}

func TestOwed(t *testing.T) {
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(1), Delivery: &fact.Delivery{PR: 4}})
	mk := func(id string, edit func(*tree.Brief)) *tree.Brief {
		return brief(id, fact.Todo, 3, landed, func(b *tree.Brief) { b.Gate, b.Authored = "human", now }, edit)
	}
	w := world(stream("a", "P1",
		mk("a/01", func(b *tree.Brief) {}),
		mk("a/02", func(b *tree.Brief) { b.DecisionIssue = 9 }),
		mk("a/03", func(b *tree.Brief) { b.DecisionIssue, b.Ruling, b.Design = 9, "x", "DR-x" }),
		mk("a/04", func(b *tree.Brief) { b.Authored = time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC) }),
		mk("a/05", func(b *tree.Brief) { b.Authored, b.DecisionIssue = time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC), 9 }),
		mk("a/06", func(b *tree.Brief) {
			b.Authored, b.DecisionIssue, b.HomedIn = time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC), 9, "o/far"
		}),
		brief("a/09", fact.Todo, 1, depends("a/01", "a/02", "a/03", "a/05", "a/06"))))
	w.Config = &tree.Config{Humans: map[string]fact.Actor{"ada": human("ada")}}
	w.Reg.Decisions = []tree.Record{{ID: "DR-x", Path: "docs/streams/decisions/DR-x.md", // approved, so a/03 lacks nothing
		Fields: map[string]any{"decided-by": "human:ada", "ruling": "https://github.com/o/here/issues/9#issuecomment-1"}}}
	b := Build(w, Options{})
	want := []string{"a/01 desk file-decision-issue  [design record decision issue]", "a/02 worker satisfy-gate a guarded brief cites an approved design record before work starts [design record ruling]",
		"a/03 desk record-delivery  []", "a/04  none  [decision issue]", "a/05 driver rule #9 [ruling]",
		"a/06 driver rule the decision issue (in another repository, not named) [ruling]"}
	for i, o := range b.Owed {
		if got := fmt.Sprintf("%s %s %s %s %v", o.ID, o.Owner, o.Act.Kind, o.Act.Ref, o.Missing); got != want[i] {
			t.Errorf("got %q, want %q", got, want[i])
		}
	}
	if len(b.Owed) != len(want) {
		t.Errorf("%d rows", len(b.Owed))
	}
}

func TestLandedWorkNobodyRecordedIsNotOffered(t *testing.T) {
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Implemented, 1)))
	b := Build(w, Options{Landed: []fact.Event{
		{Kind: fact.KDelivery, Brief: "a/01", Delivery: &fact.Delivery{Repo: "o/here", PR: 5}},
		{Kind: fact.KDelivery, Brief: "a/02", Delivery: &fact.Delivery{PR: 6}}}})
	if d := b.Decision("a/01"); d.Offered || codes(d) != "delivered-not-recorded:fail" || d.Reasons[0].Ref != "PR #5" {
		t.Errorf("%+v", d)
	}
	if len(b.Owed) != 1 {
		t.Errorf("only an open brief owes a record: %+v", b.Owed)
	}
}

func TestNobodyOwesWhatTheNextRunDoes(t *testing.T) {
	delivered := func(id fact.ID) fact.Event {
		return fact.Event{Kind: fact.KDelivery, Brief: id, Delivery: &fact.Delivery{Repo: "o/here", PR: 5}}
	}
	moves := fact.Event{Kind: fact.KState, Brief: "a/01", State: &fact.StateChange{From: fact.Todo, To: fact.Implemented}}
	b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Todo, 1))), Options{
		Landed: []fact.Event{delivered("a/01"), moves, delivered("a/02")}})
	for _, d := range b.Decisions {
		if d.Offered || codes(d) != "delivered-not-recorded:fail" {
			t.Errorf("%s is handed out again: %s", d.ID, codes(d))
		}
	}
	if len(b.Owed) != 1 || b.Owed[0].ID != "a/02" {
		t.Errorf("%+v", b.Owed)
	}
}

func TestADeliveryOfAnyBasisHoldsAnOpenBrief(t *testing.T) {
	for _, basis := range []fact.Basis{fact.Recorded, fact.Imported, fact.Inferred, ""} {
		for _, status := range []fact.Status{fact.Todo, fact.InProgress} {
			for _, how := range []fact.Delivery{{PR: 5}, {Merge: "0123456789ab"}, {}} {
				br := brief("a/01", status, 1)
				br.Events = append(br.Events, fact.Event{Kind: fact.KDelivery, Brief: br.ID, At: ago(3), Basis: basis, Delivery: &how})
				br.State = fact.Reduce(br.Checks, br.Events)
				br.State.Status = status
				b := Build(world(stream("a", "P1", br)), Options{})
				if d := b.Decision(br.ID); d.Offered || d.has(Delivered) == nil || len(b.Owed) != 1 {
					t.Errorf("%q %s %+v: offered %v, reasons %v, %d owed", basis, status, how, d.Offered, codes(d), len(b.Owed))
				}
			}
		}
	}
}

func TestUnprovenMergesHoldABrief(t *testing.T) {
	skip := func(id fact.ID) gate.Skip {
		return gate.Skip{Brief: id, To: fact.Implemented, Verdict: gate.Verdict{Result: fact.Unknown}}
	}
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Todo, 1), brief("a/03", fact.Implemented, 1), brief("a/04", fact.Todo, 1)))
	b := Build(w, Options{
		Landed:   []fact.Event{{Kind: fact.KDelivery, Brief: "a/02", Delivery: &fact.Delivery{PR: 6}}},
		Unproven: []gate.Skip{skip("a/01"), skip("a/02"), skip("a/03")}})
	for id, want := range map[fact.ID]string{
		"a/01": "merge-unproven:unknown", "a/02": "delivered-not-recorded:fail", "a/03": "not-open:fail", "a/04": ""} {
		if d := b.Decision(id); codes(d) != want || d.Offered != (want == "") {
			t.Errorf("%s: %q, want %q", id, codes(d), want)
		}
	}
	if len(b.Owed) != 1 {
		t.Errorf("an unproven merge owes no record yet: %+v", b.Owed)
	}
}

func TestMarks(t *testing.T) {
	ci := fact.Check{ID: "1", Class: "ci", Run: "true"}
	review := event(fact.Event{Kind: fact.KReview, At: ago(0), By: human("bob")})
	risky := func(b *tree.Brief) { b.Risk.Customer = true }
	for _, c := range []struct {
		name string
		b    *tree.Brief
		want string
	}{
		{"open", brief("a/01", fact.Implemented, 1, checks(ci)), ""},
		{"run and reviewed", brief("a/01", fact.Done, 1, checks(ci), ran(1, fact.Pass, nil), review), ""},
		{"never run", brief("a/01", fact.Done, 1, checks(ci), review), "*"},
		{"risky and never run", brief("a/01", fact.Verified, 1, risky, checks(ci)), "*‡"},
	} {
		c.b.State = fact.Reduce(c.b.Checks, c.b.Events)
		if got := marksOf(c.b).String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStatusIsStableAndHasItsSections(t *testing.T) {
	w := world(stream("a", "P0", many("a", 6)...), stream("b", "P1", brief("b/01", fact.Implemented, 4, checks(fact.Check{ID: "1", Class: "ci"}))))
	w.Streams[0].Briefs[0].Title = "A | B\nC"
	got := Build(w, Options{}).Status()
	if again := Build(w, Options{}).Status(); again != got {
		t.Error("two renders of one tree differ")
	}
	var sections []string
	for _, l := range strings.Split(got, "\n") {
		if s, ok := strings.CutPrefix(l, "## "); ok {
			s, _, _ = strings.Cut(s, " (")
			sections = append(sections, s)
		}
	}
	want := []string{"Roll-up", "Next up", "Intake queue", "Awaiting verification / review", "Age at the human gate", "Unresolved findings", "Totals"}
	if !slices.Equal(sections, want) {
		t.Errorf("sections %q", sections)
	}
	if !strings.Contains(got, `| a | 01 — A \| B C |`) {
		t.Error("a title must not break its table row")
	}
}

func TestRegisterViews(t *testing.T) {
	w := world()
	w.Reg.Intake = []tree.Record{
		{ID: "I2", Title: "Two", Status: "new", Date: ago(1), Path: "docs/streams/intake/2.md", Body: "see [x](../a/README.md#top) and [y](https://e.org) and [z](#here)"},
		{ID: "I1", Title: "One", Status: "scoped", Date: ago(9), Fields: map[string]any{"scoped-to": "a/01"}},
		{ID: "I3", Title: "Three", Status: "decision-needed", Date: ago(0), Fields: map[string]any{"decision-issue": 12}},
	}
	got := IntakeView(w)
	for _, want := range []string{"\nDisposition: new\n", "\nDisposition: scoped → a/01\n", "\nDisposition: decision-needed → issue #12\n", "[x](a/README.md#top) and [y](https://e.org) and [z](#here)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	at := func(s string) int { return strings.Index(got, s) }
	if at("### I3") >= at("## I1") || at("## I1") >= at("## I2") || at("### I3") < 0 {
		t.Error("the decision queue comes first, then date order")
	}
	if Findings(w) != "" {
		t.Error("an empty register has no view")
	}
	w.Reg.Findings = []tree.Record{{ID: "F-01", Title: "Old", Date: ago(3), Path: "docs/streams/FINDINGS.md"}}
	if Findings(w) != "" {
		t.Error("a register kept by hand on its page must not be written over")
	}
	if in := Build(w, Options{}).Intake; in.Untriaged != 1 || in.Oldest != "I2" || in.OldestAge != 1 {
		t.Errorf("%+v", in)
	}
}

// TestOnlyAnEditIsCalledAnEdit: a pass that does not say which text it answered is owed again too,
// but nobody changed the check.
func TestOnlyAnEditIsCalledAnEdit(t *testing.T) {
	old := func(id, hash string) fact.CheckResult { return fact.CheckResult{ID: id, Hash: hash, Result: fact.Pass} }
	const edited, unlinked = "check 1 changed after passing; run again", "the pass of check 2 is not linked to the check; run it again"
	for _, c := range []struct {
		answers []fact.CheckResult
		want    string
	}{
		{[]fact.CheckResult{old("1", "0123456789abcdef"), old("2", "")}, edited + "; " + unlinked},
		{[]fact.CheckResult{old("1", "0123456789abcdef")}, edited + "; still in the way: no pass for check 2"},
		{[]fact.CheckResult{old("2", "")}, unlinked + "; still in the way: no pass for check 1"},
	} {
		dep := brief("a/01", fact.Implemented, 1, checks(fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}),
			event(fact.Event{Kind: fact.KRun, At: ago(1), Run: &fact.Run{Verdict: fact.Pass, Checks: c.answers}}), func(b *tree.Brief) { b.Gate = "human" })
		b := Build(world(stream("a", "P1", dep, brief("a/02", fact.Todo, 1, depends("a/01")))), Options{})
		if got := b.Decision("a/02").Reasons[0]; got.Detail != c.want || len(got.Rerun) != len(c.answers) {
			t.Errorf("%q %v, want %q", got.Detail, got.Rerun, c.want)
		}
	}
}

func TestReruns(t *testing.T) {
	one, two := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}
	human := func(b *tree.Brief) { b.Gate = "human" }
	reword := func(id string) func(*tree.Brief) {
		return func(b *tree.Brief) {
			b.Checks = slices.Clone(b.Checks)
			for i := range b.Checks {
				if b.Checks[i].ID == id {
					b.Checks[i].Run += " -v"
				}
			}
		}
	}
	more := func(b *tree.Brief) {
		b.Checks = append(slices.Clone(b.Checks), fact.Check{ID: "3", Class: "ci", Run: "c"})
	}
	b := Build(world(stream("a", "P1",
		brief("a/01", fact.Implemented, 3, human, checks(one, two), ran(2, fact.Pass, nil), reword("2")),
		brief("a/02", fact.Implemented, 3, human, checks(one, two), ran(2, fact.Pass, nil), reword("1"), more),
		brief("a/03", fact.Implemented, 3, human, checks(one), ran(2, fact.Pass, nil)),
		brief("a/04", fact.Implemented, 3, human, checks(one), ran(2, fact.Fail, nil), reword("1")),
		brief("a/05", fact.Implemented, 3, checks(one), ran(2, fact.Pass, nil), reword("1")),
		brief("a/11", fact.Todo, 1, depends("a/01")),
		brief("a/12", fact.Todo, 1, depends("a/01", "a/02")),
		brief("a/13", fact.Todo, 1, depends("a/02")),
		brief("a/14", fact.Todo, 1, depends("a/03")),
		brief("a/15", fact.Todo, 1, depends("a/04", "a/05")),
		brief("a/16", fact.Done, 1, depends("a/01")),
		brief("a/17", fact.InProgress, 1, depends("a/01")),
	)), Options{})
	want := []string{"a/01 [2] frees 1 holds [a/11 a/12] also false", "a/02 [1] frees 0 holds [a/12 a/13] also true"}
	var got []string
	for _, r := range b.Reruns {
		got = append(got, fmt.Sprintf("%s %v frees %d holds %v also %t", r.ID, r.Checks, r.Frees, r.Holds, r.Also != ""))
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if r := b.Decision("a/11").Reasons[0]; r.Ref != "a/01" || !slices.Equal(r.Rerun, []string{"2"}) || r.Detail == "" {
		t.Errorf("the held brief does not say what to run: %+v", r)
	}
}

func TestAnUnreadForgeIsSaid(t *testing.T) {
	for name, c := range map[string]struct {
		forge           *tree.Forge
		claims, unknown bool
	}{
		"not asked":       {nil, false, true},
		"nothing read":    {&tree.Forge{Missing: map[string]string{"all": "x"}}, false, true},
		"no pull request": {&tree.Forge{Branches: tree.Read[string](), Missing: map[string]string{"prs": "x"}}, true, true},
		"read":            {&tree.Forge{Branches: tree.Read[string]()}, true, false},
	} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1)))
		w.Forge = c.forge
		b := Build(w, Options{})
		if b.Claims.Known != c.claims || b.Unlanded != "" != c.unknown {
			t.Errorf("%s: claims known %t, deliveries unknown %q", name, b.Claims.Known, b.Unlanded)
		}
		if said := strings.Contains(b.Status(), "## Delivered, record owed (0)"); said != c.unknown {
			t.Errorf("%s: the empty list is shown: %t", name, said)
		}
	}
}

func TestRiskNeedsTheRecordsOfAHumanGate(t *testing.T) {
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(1), Delivery: &fact.Delivery{PR: 4}})
	b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 3, landed, func(b *tree.Brief) { b.Risk.Customer = true }))), Options{})
	if got := fmt.Sprint(b.Owed[0].Missing); got != fmt.Sprint([]gate.Record{gate.DesignRecord, gate.DecisionIssue}) {
		t.Errorf("a risky brief with no readable date misses %s", got)
	}
}

func TestCloseGaps(t *testing.T) {
	judged := brief("a/01", fact.Implemented, 1, checks(fact.Check{ID: "1", Class: "human"}, fact.Check{ID: "2", Class: "ci", Run: "a"}), ran(0, fact.Pass, nil))
	for i := range judged.Events[1].Run.Checks {
		judged.Events[1].Run.Checks[i].Output = ""
	}
	judged.State = fact.Reduce(judged.Checks, judged.Events)
	if got := closeGaps(judged); !slices.Equal(got, []string{"2"}) {
		t.Errorf("gaps %v", got)
	}
}

func onHold(b *tree.Brief) {
	b.Holds = []tree.Hold{{ID: "h1", Why: "remarks are open", State: tree.HoldOpen, Ruling: "https://forge.example/o/r/issues/1#issuecomment-2"}}
}

func remarks(b *tree.Brief) {
	b.Holds = []tree.Hold{{ID: "A5", Why: "one", State: tree.HoldOpen, OnCard: true}, {ID: "N4", Why: "two", State: tree.HoldUnchecked, OnCard: true}}
}

// asks makes the second remark a question for a typed answer.
func asks(b *tree.Brief) { b.Holds[1].Typed = true }

// says is a gate whose answers a test sets.
type says struct {
	yes        bool
	before     []gate.Reason
	open, back []tree.Hold
	untaken    string
	enough     bool
	approved   bool
}

func (s says) YesFinishes(*tree.Brief) bool                   { return s.yes }
func (s says) BeforeYes(*tree.Brief) []gate.Reason            { return s.before }
func (s says) Questions(*tree.Brief) (open, back []tree.Hold) { return s.open, s.back }
func (s says) Counted(b *tree.Brief) gate.Counted             { return gate.Counted{Brief: b} }
func (s says) Handed(*tree.Brief) (fact.Result, string, string) {
	return fact.Pass, "", ""
}
func (s says) Ruled(fact.ID) gate.Verdict { return gate.Verdict{} }
func (s says) Untaken(*tree.Brief) string { return s.untaken }

func (s says) ApprovedSince(*tree.Brief, *fact.Event) bool { return s.approved }

func (s says) Decide(fact.ID, fact.Status) gate.Verdict {
	if s.enough {
		return gate.Verdict{Result: fact.Pass}
	}
	return gate.Verdict{Reasons: s.before}
}

// TestWaitingForYou: a brief waits for a person only when the gate says that a yes finishes it.
// Otherwise the board names what is missing.
func TestWaitingForYou(t *testing.T) {
	one, two := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}
	person := fact.Check{ID: "3", Class: "human", Text: "you looked at it"}
	human := func(b *tree.Brief) { b.Gate = "human" }
	risky := func(b *tree.Brief) { b.Risk.Irreversible = true }
	passed := func(ids ...string) func(*tree.Brief) {
		return func(b *tree.Brief) {
			ran(1, fact.Pass, nil)(b)
			run := b.Events[len(b.Events)-1].Run
			run.Checks = slices.DeleteFunc(run.Checks, func(c fact.CheckResult) bool { return !slices.Contains(ids, c.ID) })
			if len(run.Checks) < len(b.Checks) {
				run.Verdict = fact.Held
			}
		}
	}
	unreviewed := []gate.Reason{{Owner: "human", Detail: "a person", Result: fact.Held}, {Owner: "reviewer", Detail: "a review", Result: fact.Fail}}
	typed := brief("a/01", fact.Implemented, 1, remarks, asks).Holds
	for _, c := range []struct {
		name, want string
		gate       says
		with       []func(*tree.Brief)
	}{
		{"a yes finishes it", "human gate|close-card|", says{yes: true}, []func(*tree.Brief){human, checks(one), passed("1")}},
		{"a risk to sign for", "human gate|sign-off|", says{yes: true}, []func(*tree.Brief){risky, checks(one), passed("1")}},
		{"only a person's check is open", "human gate|close-card|", says{yes: true}, []func(*tree.Brief){checks(one, person), passed("1")}},
		{"questions on the card", "human gate|answer-card|N4", says{yes: true, open: typed}, []func(*tree.Brief){human, checks(one), passed("1"), remarks, asks}},
		{"the design is the question", "human gate|answer-card|design", says{yes: true, open: []tree.Hold{{ID: "design", Typed: true}}}, []func(*tree.Brief){human, checks(one), passed("1")}},
		{"the run names an issue", "human gate|close-card|o/r#3", says{yes: true}, []func(*tree.Brief){human, checks(one), ran(1, fact.Pass, &fact.Blocker{Kind: "human-action", Ref: "o/r#3"})}},
		{"no delivery on record", "implementer rework|satisfy-gate|no delivery", says{before: []gate.Reason{{Owner: "implementer", Detail: "no delivery", Result: fact.Unknown}}}, []func(*tree.Brief){human, checks(one), passed("1")}},
		{"nobody but the flip run can read it", "runner-pending|next-flip|", says{before: []gate.Reason{{Code: "forge-unread", Owner: "operator", Detail: "unread", Result: fact.Unknown}}}, []func(*tree.Brief){checks(one), passed("1")}},
		{"a check never ran", "desk-actionable|run-unanswered|2", says{}, []func(*tree.Brief){human, checks(one, two), passed("1")}},
		{"verified, a check never ran", "desk-actionable|run-unanswered|2", says{}, []func(*tree.Brief){human, checks(one, two), passed("1"),
			event(fact.Event{Kind: fact.KState, At: now, State: &fact.StateChange{From: fact.Implemented, To: fact.Verified}})}},
		{"a check never ran, one is a person's", "desk-actionable|run-unanswered|2", says{}, []func(*tree.Brief){human, checks(one, two, person), passed("1")}},
		{"on hold, a check never ran", "desk-actionable|run-unanswered|2", says{}, []func(*tree.Brief){human, checks(one, two), passed("1"), onHold}},
		{"on hold, all passed", "only a person|lift-hold|h1", says{}, []func(*tree.Brief){human, checks(one), passed("1"), onHold}},
		{"a person's act stops a check", "environment-blocked|read-human-action|o/r#3", says{}, []func(*tree.Brief){human, checks(one), ran(1, fact.Held, &fact.Blocker{Kind: "human-action", Ref: "o/r#3"})}},
		{"not reviewed", "desk-actionable|satisfy-gate|a review", says{before: unreviewed}, []func(*tree.Brief){human, checks(one), passed("1")}},
		{"not reviewed, one is a person's", "desk-actionable|satisfy-gate|a review", says{before: unreviewed}, []func(*tree.Brief){checks(one, person), passed("1")}},
	} {
		br := brief("a/01", fact.Implemented, 2, c.with...)
		br.State = fact.Reduce(br.Checks, br.Events)
		bucket, _, act := bucketOf(c.gate, world(), br, br.Holds)
		if got := fmt.Sprintf("%s|%s|%s", bucket, act.Kind, act.Ref); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestOnlyYou: a person's act is on the list while its issue is open and marked as a person's. Done,
// or never marked, it is work for an agent.
func TestOnlyYou(t *testing.T) {
	one := fact.Check{ID: "1", Class: "ci", Run: "a"}
	needs := func(ref string) func(*tree.Brief) {
		return ran(1, fact.Held, &fact.Blocker{Kind: "human-action", Ref: ref})
	}
	at := func(id, ref string) *tree.Brief { return brief(id, fact.Implemented, 2, checks(one), needs(ref)) }
	old := func(b *tree.Brief) { b.Gate, b.Authored = "human", time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC) }
	x := world(stream("a", "P1", at("a/01", "#1"), at("a/02", "#2"), at("a/03", "#3"), at("a/04", "#4"), at("a/05", "o/here#5"), at("a/06", "ask ann"),
		brief("a/07", fact.Todo, 1, old, func(b *tree.Brief) { b.DecisionIssue = 7 }), brief("a/08", fact.Todo, 1, old),
		brief("a/09", fact.Implemented, 1, checks(one), ran(1, fact.Pass, nil), onHold),
		brief("a/11", fact.Todo, 1, depends("a/05")), brief("a/12", fact.Todo, 1, depends("a/11")), brief("a/13", fact.Done, 1, depends("a/05"))))
	person := []string{tree.AsksAPerson}
	x.Forge.Issues = map[int]*tree.Issue{1: {Number: 1, Title: "Order the key", State: "open", Labels: person}, 2: {Number: 2, State: "closed", Labels: person},
		3: {Number: 3, State: "open"}, 5: {Number: 5, Title: "Turn on the rule", State: "open", Labels: person}, 7: {Number: 7, Title: "Decide a/07", State: "open", Labels: person, History: true, Comments: tree.Read[tree.Comment](), LabelLog: tree.Read[tree.LabelEvent]()}}
	b := Build(x, Options{})
	var got []string
	for _, w := range b.Waiting {
		got = append(got, fmt.Sprintf("%s %s %s", w.ID, w.Bucket, w.Act.Kind))
	}
	slices.Sort(got)
	want := []string{"a/01 only a person human-action", "a/02 desk-actionable run-after-act", "a/03 desk-actionable do-or-ask", "a/04 environment-blocked read-human-action",
		"a/05 only a person human-action", "a/06 environment-blocked run-check", "a/09 only a person lift-hold"}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Errorf("got %v, want %q at %d", got, want[i], i)
			break
		}
	}
	got = nil
	for _, a := range b.OnlyYou {
		got = append(got, fmt.Sprintf("%s|%s|%s|%s", a.ID, a.Act, a.Ref, a.unblocks()))
	}
	want = []string{"a/05|Turn on the rule|o/here#5|run checks 1 again; 2 briefs behind it, first a/11",
		"a/01|Order the key|#1|run checks 1 again; no other brief waits for it",
		`a/07|decide on #7: no human ruling is recorded; comment "approve a/07 design" on the decision issue, with "Ruling-Subject: a/07@1 card=none" on the next line and nothing else|#7|no other brief waits for it`,
		"a/09|rule on h1: remarks are open|https://forge.example/o/r/issues/1#issuecomment-2|no other brief waits for it"}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s := b.Status(); !strings.Contains(s, "## Something only you can do (4)") || !strings.Contains(s, "3 only a person can do") {
		t.Error("the board does not show the list")
	}
	x.Forge.Issues[5].State = "closed"
	if b = Build(x, Options{}); b.OnlyYou[0].ID == "a/05" {
		t.Error("an act that was done is still asked for")
	}
}

// One issue may ask for approvals of many briefs. Whether this one's are on record comes first, and
// what became of the issue after that, in whichever repository it is.
func TestAnActAskedForInAnotherRepository(t *testing.T) {
	br := brief("a/01", fact.Implemented, 1, checks(fact.Check{ID: "1", Class: "ci", Run: "x"}), ran(1, fact.Held, &fact.Blocker{Kind: "human-action", Ref: "acme/lib#7 - approve the checks"}))
	br.State = fact.Reduce(br.Checks, br.Events)
	person := []string{tree.AsksAPerson}
	closed := tree.Read(tree.StateEvent{Closed: true, Reason: "completed"})
	for name, c := range map[string]struct {
		issue    *tree.Issue
		approved bool
		want     string
		edge     fact.Result
	}{
		"open, and approved on record":     {&tree.Issue{State: "open", Labels: person}, true, "desk-actionable verify-desk run-after-approval", fact.Fail},
		"open, and nothing on record":      {&tree.Issue{State: "open", Labels: person}, false, "only a person driver human-action", fact.Fail},
		"open, and nobody asks a person":   {&tree.Issue{State: "open"}, false, "desk-actionable verify-desk do-or-ask", fact.Fail},
		"closed":                           {&tree.Issue{State: "closed", States: closed}, false, "desk-actionable verify-desk run-after-act", fact.Pass},
		"closed, and approved on record":   {&tree.Issue{State: "closed", States: closed}, true, "desk-actionable verify-desk run-after-act", fact.Pass},
		"not read":                         {nil, false, "environment-blocked operator read-human-action", fact.Unknown},
		"not read, and approved on record": {nil, true, "desk-actionable verify-desk run-after-approval", fact.Unknown},
	} {
		x := world(stream("a", "P1", br))
		x.Forge.Issues = map[int]*tree.Issue{7: {State: "closed"}} // the same number here says nothing
		x.Config = &tree.Config{Repos: map[string]string{"acme/lib": "public"}}
		if c.issue != nil {
			x.Forge.Elsewhere = map[string]*tree.Forge{"acme/lib": {Issues: map[int]*tree.Issue{7: c.issue}}}
		}
		bucket, owner, act := bucketOf(says{approved: c.approved}, x, br, nil)
		if got := fmt.Sprintf("%s %s %s", bucket, owner, act.Kind); got != c.want || act.Ref != "acme/lib#7" || act.Then != "run checks 1 again" {
			t.Errorf("%s: %s (%s), want %s", name, got, act, c.want)
		}
		if got, why := edgeState(says{}, milestone.NewWaits(x), x, "acme/lib#7"); got != c.edge {
			t.Errorf("%s: a brief that waits for it: %s %s", name, got, why)
		}
	}
}

// A run may name a pull request as what it waits for: its merge ends the wait, and only a person merges.
func TestAnActThatIsAMerge(t *testing.T) {
	merged := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		pr   tree.PR
		want string
		edge string
	}{
		"open":           {tree.PR{Number: 7, State: "open"}, "only a person human-action", "fail the pull request is open"},
		"merged":         {tree.PR{Number: 7, State: "closed", MergedAt: merged, Into: "main"}, "desk-actionable run-after-act", "pass "},
		"merged aside":   {tree.PR{Number: 7, State: "closed", MergedAt: merged, Into: "wip"}, "desk-actionable run-after-act", "fail the pull request was merged into another branch than main"},
		"merged, unsaid": {tree.PR{Number: 7, State: "closed", MergedAt: merged}, "environment-blocked read-human-action", "unknown into which branch the pull request was merged was not read"},
		"closed":         {tree.PR{Number: 7, State: "closed"}, "desk-actionable run-after-act", "fail the pull request was closed without a merge"},
		"nobody says so": {tree.PR{Number: 7}, "environment-blocked read-human-action", "unknown the state of the pull request was not read"},
	} {
		for _, ref := range []string{"#7", "acme/lib#7"} {
			x := world(stream("a", "P1", brief("a/01", fact.Implemented, 1, checks(fact.Check{ID: "1", Class: "ci", Run: "x"}), ran(1, fact.Held, &fact.Blocker{Kind: "human-action", Ref: ref}))))
			x.Config = &tree.Config{Repos: map[string]string{"acme/lib": "public"}}
			prs := &tree.Forge{PRs: map[int]*tree.PR{7: &c.pr}}
			if x.Forge = prs; ref != "#7" {
				x.Forge = &tree.Forge{Elsewhere: map[string]*tree.Forge{"acme/lib": prs}}
			}
			b := Build(x, Options{})
			if w := b.Waiting[0]; string(w.Bucket)+" "+w.Act.Kind != c.want {
				t.Errorf("%s: %s: %s %s, want %s", name, ref, w.Bucket, w.Act.Kind, c.want)
			}
			if name == "open" && (len(b.OnlyYou) != 1 || b.OnlyYou[0].Act != "merge or close "+ref) {
				t.Errorf("%s: a person is asked for %+v", ref, b.OnlyYou)
			}
			if r, why := issueState(x, ref); r.String()+" "+why != c.edge {
				t.Errorf("%s: %s: a brief that waits for it: %s %s, want %s", name, ref, r, why, c.edge)
			}
		}
	}
}

// Where issues and pull requests are counted apart, a merge says nothing of the issue with its number.
func TestAnUnreadIssueIsNoPullRequest(t *testing.T) {
	x := world()
	x.Forge = &tree.Forge{PRs: map[int]*tree.PR{7: {Number: 7, State: "closed", Into: "main", MergedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}}, Missing: map[string]string{}}
	for why, want := range map[string]fact.Result{"timeout": fact.Unknown, "could-not-check: acme/app#7 " + tree.IsAChange: fact.Pass} {
		x.Forge.Missing["issue issue 7"] = why
		if got, _ := issueState(x, "#7"); got != want {
			t.Errorf("%s: %s, want %s", why, got, want)
		}
	}
}

func TestAQuestionSentBackIsWorkForAnAgent(t *testing.T) {
	br := brief("a/01", fact.Implemented, 1, func(b *tree.Brief) { b.Gate = "human" }, checks(fact.Check{ID: "1", Class: "ci", Run: "x"}), ran(1, fact.Pass, nil), remarks, asks)
	bucket, owner, act := bucketOf(says{yes: true, open: br.Holds[:1], back: br.Holds[1:]}, world(), br, br.Holds)
	if bucket != Rework || owner != "worker" || act.Ref != "N4" || !strings.Contains(act.String(), "N4") {
		t.Errorf("%s, %s: %s", bucket, owner, act)
	}
}

func TestAHeldBriefIsNotOffered(t *testing.T) {
	b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 1, onHold), brief("a/02", fact.Todo, 1), brief("a/03", fact.Todo, 1, remarks))), Options{})
	for i, want := range []string{"on-hold ", "", "on-hold advisory on-hold advisory "} {
		got := ""
		for _, r := range b.Decisions[i].Reasons {
			got += string(r.Code) + " "
			if r.Advisory {
				got += "advisory "
			}
		}
		if got != want || b.Decisions[i].Offered != (i > 0) {
			t.Errorf("%s: %q, want %q", b.Decisions[i].ID, got, want)
		}
	}
}

func TestOpenRemarksAreInTheNextStep(t *testing.T) {
	br := brief("a/01", fact.Implemented, 1, func(b *tree.Brief) { b.Gate = "human" }, checks(fact.Check{ID: "1", Class: "ci", Run: "x"}), ran(1, fact.Pass, nil), remarks)
	br.State = fact.Reduce(br.Checks, br.Events)
	if _, _, act := bucketOf(says{yes: true}, world(), br, br.Holds); act.Kind != actCardRemarks || !strings.Contains(act.String(), "A5, N4") {
		t.Errorf("the next step does not name the remarks: %s", act)
	}
}

// Only what cannot be read is could-not-check. A failure that was read stays one beside it.
func TestWhatCannotBeRead(t *testing.T) {
	c := checks(fact.Check{ID: "7", Class: "ci", Run: "x"})
	x := world(stream("a", "P1", brief("a/01", fact.Implemented, 1, c), brief("a/02", fact.Implemented, 1, c, ran(1, fact.Fail, nil)),
		brief("a/03", fact.Verified, 1, c, ran(1, fact.Pass, nil)), brief("a/04", fact.Implemented, 1, c, ran(1, fact.Fail, nil)), brief("a/05", fact.Implemented, 1, c)))
	for _, n := range []string{"01", "02", "03"} {
		x.Gaps = append(x.Gaps, tree.Gap{Path: path.Dir(x.ByID[fact.ID("a/"+n)].Path) + "/records/" + n + "/r.json", Why: "not JSON", Blocks: true})
	}
	b := Build(x, Options{})
	got := map[fact.ID]string{}
	for _, w := range b.Waiting {
		got[w.ID] = fmt.Sprintf("%s|%s|%s|%v", w.Bucket, w.Act.Kind, w.Act.Ref, strings.Contains(w.Act.String(), "r.json could not be read: not JSON"))
	}
	const unread = "could-not-check|mend-record|"
	for id, want := range map[fact.ID]string{"a/02": "implementer rework|mend-failure|7|true", "a/04": "implementer rework|mend-failure|7|false", "a/05": "runner-pending|verify-run||false"} {
		if got[id] != want {
			t.Errorf("%s: %s, want %s", id, got[id], want)
		}
	}
	for _, id := range []fact.ID{"a/01", "a/03"} {
		if !strings.HasPrefix(got[id], unread) || !strings.HasSuffix(got[id], "|true") {
			t.Errorf("%s: %s, want %s", id, got[id], unread)
		}
	}
	if b.Debt.Desk != 2 {
		t.Errorf("the desk owes %d, want the two that cannot be read", b.Debt.Desk)
	}
}

// What the reviewer owes does not hide that a check failed or that a record cannot be read.
func TestAReviewDoesNotHideAFailure(t *testing.T) {
	one, two := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}
	why := &fact.Blocker{Kind: "implementation", Ref: "o/r#3"}
	word, gap := gate.Reason{Code: "needs-review", Owner: "reviewer", Result: fact.Held}, gate.Reason{Code: "unreadable", Owner: "author", Detail: "it", Result: fact.Unknown}
	partly := func(b *tree.Brief) { // the later run answers check 1 alone
		ran(0, fact.Pass, nil)(b)
		b.Events[len(b.Events)-1].Run.Checks = b.Events[len(b.Events)-1].Run.Checks[:1]
	}
	for _, c := range []struct {
		want string
		with func(*tree.Brief)
		why  []gate.Reason
	}{
		{actGate, ran(1, fact.Pass, nil), []gate.Reason{word}},
		{actMend, func(b *tree.Brief) { ran(1, fact.Fail, nil)(b); partly(b) }, []gate.Reason{word}},
		{actRead, ran(1, fact.Pass, nil), []gate.Reason{word, gap}},
		{actFix, ran(1, fact.Fail, why), []gate.Reason{word, gap}},
		{actGate, ran(1, fact.Pass, nil), []gate.Reason{word, {Code: "unreadable", Owner: "operator", Detail: "an entry", Result: fact.Unknown}}}, // which is not the brief
	} {
		br := brief("a/01", fact.Verified, 3, checks(one, two), c.with)
		br.State = fact.Reduce(br.Checks, br.Events)
		_, _, act := bucketOf(says{before: c.why}, world(stream("a", "P1", br)), br, nil)
		if beside := act.Kind != actRead && slices.Contains(c.why, gap); act.Kind != c.want || strings.HasPrefix(act.Then, "mend the record") != beside {
			t.Errorf("%s, then %q; want %s", act.Kind, act.Then, c.want)
		}
	}
}

// The row of the table counts, not what the run calls itself.
func TestAPassOverAFailedCheckIsShownBesideTheSignOff(t *testing.T) {
	b := Build(world(stream("a", "P1", brief("a/01", fact.Done, 1, checks(fact.Check{ID: "7", Class: "ci", Run: "x"}), ran(1, fact.Fail, nil),
		func(b *tree.Brief) { b.Events[len(b.Events)-1].Run.Verdict = fact.Pass }))), Options{})
	if a := b.Decisions[0].Against; a == nil || a.Verdict != fact.Fail || b.Decisions[0].brief.State.Status != fact.Done {
		t.Errorf("%+v", a)
	}
}

func TestASignOffStandsBesideTheRunAgainstIt(t *testing.T) {
	c := checks(fact.Check{ID: "7", Class: "ci", Run: "x"})
	b := Build(world(stream("a", "P1", brief("a/01", fact.Done, 1, c, ran(1, fact.Fail, nil)), brief("a/02", fact.Verified, 1, c, ran(1, fact.Held, nil)),
		brief("a/03", fact.Done, 1, c, ran(1, fact.Pass, nil)), brief("a/04", fact.Implemented, 1, c, ran(1, fact.Fail, nil)))), Options{})
	for i, want := range []fact.Result{fact.Fail, fact.Held, fact.Unknown, fact.Unknown} {
		got := fact.Unknown
		if a := b.Decisions[i].Against; a != nil {
			got = a.Verdict
			if !slices.Equal(a.Checks, []string{"7"}) {
				t.Errorf("checks %v", a.Checks)
			}
		}
		if got != want {
			t.Errorf("%s: %s beside the sign-off, want %s", b.Decisions[i].ID, got, want)
		}
	}
	if s := b.Status(); !strings.Contains(s, "did not pass (2)") || b.Decisions[0].brief.State.Status != fact.Done {
		t.Error("the board does not show both")
	}
}

// unmoved is a gate that found no check which failed without the work, nor anybody who accepted it.
type unmoved struct{ says }

func (unmoved) Counted(b *tree.Brief) gate.Counted {
	return gate.Counted{Brief: b, Unshown: b.State.Status != fact.Done}
}

// Nothing builds on work that only words speak for, until a person has accepted it.
func TestNothingBuildsOnWhatNobodyShowed(t *testing.T) {
	pass := checks(fact.Check{ID: "1", Class: "ci", Run: "true"})
	signed := func(b *tree.Brief) { b.Gate = "human" }
	on := func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a/01", Type: "external-artifact"}} }
	for _, c := range []struct {
		at   fact.Status
		edit func(*tree.Brief)
		want string
	}{
		{fact.Implemented, depends("a/01"), "depends:fail"}, {fact.Verified, depends("a/01"), "depends:fail"}, {fact.Done, depends("a/01"), ""},
		{fact.Implemented, on, "gate:fail"}, {fact.Verified, on, "gate:fail"}, {fact.Done, on, ""},
	} {
		b := brief("a/02", fact.Todo, 1, c.edit)
		w := world(stream("a", "P1", brief("a/01", c.at, 1, signed, pass, ran(0, fact.Pass, nil)), b))
		got := &Decision{Reasons: edgeReasons(unmoved{}, milestone.NewWaits(w), w, b)}
		if codes(got) != c.want {
			t.Errorf("%s: held by %q, want %q", c.at, codes(got), c.want)
		}
		if strings.HasPrefix(c.want, "depends") && got.Reasons[0].Detail != unaccepted {
			t.Errorf("it says %q", got.Reasons[0].Detail)
		}
	}
}

// picky is a gate that refuses the passes of one person, and cannot judge those of another.
type picky struct{ says }

func (picky) Counted(b *tree.Brief) gate.Counted {
	seen, doubt := *b, map[string][]gate.Reason{}
	seen.Events = slices.DeleteFunc(slices.Clone(b.Events), func(e fact.Event) bool { return e.Kind == fact.KRun && e.By.Login == "author" })
	seen.State = fact.Reduce(seen.Checks, seen.Events)
	for id, e := range seen.State.ByCheck {
		if e.By.Login == "somebody" {
			doubt[id] = []gate.Reason{{Code: "forge-unread", Detail: "who ran it was not read", Owner: "operator"}}
		}
	}
	return gate.Counted{Brief: &seen, Doubt: doubt}
}

// Nothing is started, put to a person or taken off the list of what to run by a pass that the gate does not count.
func TestOnlyAPassThatCounts(t *testing.T) {
	one := fact.Check{ID: "1", Class: "ci", Run: "true"}
	signed := func(b *tree.Brief) { b.Gate = "human" }
	handed := func(b *tree.Brief) { b.Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "1"}} }
	by := func(who string, r fact.Result, days int) func(*tree.Brief) {
		return func(b *tree.Brief) {
			ran(days, r, nil)(b)
			b.Events[len(b.Events)-1].By = human(who)
		}
	}
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(4), Delivery: &fact.Delivery{PR: 4, Merge: "m"}})
	for name, c := range map[string]struct {
		with []func(*tree.Brief)
		edge string // what holds the brief that depends on it
		act  string // what is next for the brief itself
	}{
		"a pass":                         {[]func(*tree.Brief){signed, by("ann", fact.Pass, 1)}, "", "next-flip"},
		"its author's pass":              {[]func(*tree.Brief){signed, by("author", fact.Pass, 1)}, "depends:fail", "run-unanswered"},
		"its author's, after a failure":  {[]func(*tree.Brief){signed, by("ann", fact.Fail, 2), by("author", fact.Pass, 1)}, "depends:fail", "mend-failure"},
		"a pass by whom is not known":    {[]func(*tree.Brief){signed, by("somebody", fact.Pass, 1)}, "depends:unknown", "next-flip"},
		"handed over on a pass":          {[]func(*tree.Brief){handed, landed, by("ann", fact.Pass, 1)}, "", "next-flip"},
		"handed over on its author's":    {[]func(*tree.Brief){handed, landed, by("author", fact.Pass, 1)}, "handoff:fail", "verify-run"},
		"handed over, by whom not known": {[]func(*tree.Brief){handed, landed, by("somebody", fact.Pass, 1)}, "handoff:unknown", "next-flip"},
	} {
		p := brief("a/01", fact.Implemented, 5, append([]func(*tree.Brief){checks(one)}, c.with...)...)
		b := brief("a/02", fact.Todo, 1, depends("a/01"))
		w := world(stream("a", "P1", p, b))
		if got := codes(&Decision{Reasons: edgeReasons(picky{}, milestone.NewWaits(w), w, b)}); got != c.edge {
			t.Errorf("%s: held by %q, want %q", name, got, c.edge)
		}
		if _, _, act := bucketOf(picky{}, w, p, nil); act.Kind != c.act {
			t.Errorf("%s: next is %s, want %s", name, act.Kind, c.act)
		}
	}
}

func TestTheBoardSaysWhatAPersonAcceptedThatDidNotRun(t *testing.T) {
	who := func(id string) string { return map[string]string{"db": "a person"}[id] }
	for want, checks := range map[string][]string{"c1, db (accepted by a person, not run)": {"c1", "db"}, "c1": {"c1"}, "": nil} {
		a := (&Against{Checks: checks}).taking(who)
		if a.checks() != want || (len(a.Took) > 0) != strings.Contains(want, "a person") {
			t.Errorf("%q, want %q: %v", a.checks(), want, a.Took)
		}
	}
	b := brief("a/01", fact.Done, 1, checks(fact.Check{ID: "db"}, fact.Check{ID: "ran"}))
	taken := func(_ *tree.Brief, c fact.Check) *gate.Taken {
		return &gate.Taken{By: "ada", NotRun: map[string]string{"db": "needs a database"}[c.ID]}
	}
	if says := notRun(taken, b); says("db") != "a person" || says("ran") != "" || says("gone") != "" {
		t.Errorf("who accepted them: %q %q %q", says("db"), says("ran"), says("gone"))
	}
	if (*Against)(nil).taking(who) != nil {
		t.Error("nothing speaks against it")
	}
}

// A consumer report that failed at the parent proves nothing however often it runs, so its author
// is asked to change the check. Only a run that left no output is worth doing again.
// regression: #9527
func TestConsumerRefusalIsTheAuthors(t *testing.T) {
	consumers := fact.Check{ID: "6", Class: "ci", Run: "statusgen --consumers || exit 1", Tags: []string{"risk-bearing"}}
	file := fact.Check{ID: "7", Class: "ci", Run: "test -f file", Tags: []string{"risk-bearing"}}
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{Repo: "o/here", PR: 4, Merge: strings.Repeat("a", 40)}})
	for name, c := range map[string]struct {
		edit func(consumers, file *fact.CheckResult)
		want string
		says string
	}{
		"failed at the parent":      {func(_, _ *fact.CheckResult) {}, "implementer rework|worker|satisfy-gate", "check 6: a consumer report may refuse the range"},
		"unknown at the parent":     {func(c, _ *fact.CheckResult) { c.Base = fact.Unknown }, "implementer rework|worker|satisfy-gate", "check 6: a consumer report may refuse the range"},
		"passed at the parent":      {func(c, _ *fact.CheckResult) { c.Base = fact.Pass }, "implementer rework|worker|satisfy-gate", "check 6: it also passes without the delivery"},
		"no output":                 {func(c, _ *fact.CheckResult) { c.Output = "" }, "desk-actionable|verify-desk|gather-witness", "run checks 6 again"},
		"the other check has a gap": {func(_, f *fact.CheckResult) { f.Base = fact.Unknown }, "desk-actionable|verify-desk|gather-witness", "run checks 7 again"},
	} {
		br := brief("a/01", fact.Implemented, 3, checks(consumers, file), landed, ran(0, fact.Pass, nil))
		br.Gate, br.Authored = "human", ago(200)
		e := &br.Events[len(br.Events)-1]
		run := e.Run
		e.Commit = strings.Repeat("a", 40)
		run.Checks[0].Base, run.Checks[1].Base = fact.Fail, fact.Fail
		c.edit(&run.Checks[0], &run.Checks[1])
		x := landing(world(stream("a", "P1", br)))
		x.Forge.PRs = map[int]*tree.PR{4: {Number: 4, State: "closed", Merge: x.Git.Head, MergedAt: ago(5), Author: human("bob"), BodyRead: true,
			Comments: tree.Read[tree.Comment](), Reviews: tree.Read[tree.Review]()}}
		w := Build(x, Options{}).Waiting[0]
		if got := fmt.Sprintf("%s|%s|%s", w.Bucket, w.Owner, w.Act.Kind); got != c.want || !strings.Contains(w.Act.String(), c.says) {
			t.Errorf("%s: %s %q, want %s %q", name, got, w.Act, c.want, c.says)
		}
	}
}

// One number can be an issue and a pull request, and then the reference is to the issue.
func TestWhichNumberIsAPullRequest(t *testing.T) {
	w := world()
	w.Forge = &tree.Forge{PRs: map[int]*tree.PR{3: {Number: 3}, 4: {Number: 4}, 5: {Number: 5}, 6: {Number: 6}}, Issues: map[int]*tree.Issue{4: {Number: 4}},
		Missing: map[string]string{"issue issue 5": "timeout", "issue issue 6": "acme/app#6 " + tree.IsAChange}}
	for ref, want := range map[string]int{"#3": 3, "#4": 0, "#5": 0, "#6": 6, "#7": 0, "far#3": 0, "a/01": 0} {
		got := 0
		if p := pull(w, ref); p != nil {
			got = p.Number
		}
		if got != want {
			t.Errorf("%s: %d, want %d", ref, got, want)
		}
	}
}

// Only a check that still lacks a result can leave a brief waiting for a place to run it. One
// that a person answers is not run anywhere, whatever its last run recorded.
// regression: #9458
func TestOnlyAnUnrunCheckIsHeld(t *testing.T) {
	one := fact.Check{ID: "1", Class: "ci", Run: "make one"}
	for class, held := range map[string]bool{"ci": true, "human": false} {
		br := brief("a/01", fact.Implemented, 1, checks(one, fact.Check{ID: "9", Class: class, Text: "sign it"}), ran(1, fact.Held, nil),
			func(b *tree.Brief) { b.Events[1].Run.Checks[0].Result = fact.Pass })
		w := Build(world(stream("a", "P1", br)), Options{}).Waiting[0]
		if got := w.Bucket == EnvBlocked; got != held {
			t.Errorf("check 9 of class %s: %s, %s", class, w.Bucket, w.Act)
		}
	}
}
