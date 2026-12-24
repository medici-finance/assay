package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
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
	s := &tree.Stream{Name: name, Priority: priority, Status: "active", Path: "docs/streams/" + name, Briefs: bs, LastTouch: now}
	for _, b := range bs {
		b.Stream = s
	}
	return s
}

func world(ss ...*tree.Stream) *tree.Tree {
	t := &tree.Tree{Now: now, Repo: "o/here", Streams: ss, ByID: map[fact.ID]*tree.Brief{}, Forge: &tree.Forge{}}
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
	} {
		t.Run(c.name, func(t *testing.T) {
			b := brief("a/02", fact.Todo, 1, c.edit)
			w := world(stream("a", "P1", c.need, b))
			w.Forge = &tree.Forge{Branches: []string{"feat/a-09-thing"}, Issues: map[int]*tree.Issue{7: {State: "open"}, 8: {State: "closed"}}}
			w.Reg.Findings = []tree.Record{{ID: "F1", Affects: []string{"a/08"}}, {ID: "F2", Status: "resolved", Affects: []string{"a/02"}}}
			w.Reg.Aliases = map[string]tree.Alias{"gone": {Repo: "o/gone"}, "me": {Repo: w.Repo},
				"sib": {Repo: "o/sib", Streams: world(stream("x", "P1", brief("x/01", fact.Done, 1), brief("x/02", fact.Todo, 1))).Streams}}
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

func TestHandoff(t *testing.T) {
	contract := fact.Check{ID: "3", Class: "ci", Run: "true"}
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4}})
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
	} {
		t.Run(c.name, func(t *testing.T) {
			p := brief("a/01", fact.Implemented, 5, append([]func(*tree.Brief){checks(contract)}, c.with...)...)
			p.Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
			b := Build(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01")))), Options{})
			if got := codes(b.Decision("a/02")); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMilestone(t *testing.T) {
	m := func(id string, accepted bool, brief string, needs ...any) map[string]any {
		return map[string]any{"id": id, "version": 1, "accepted": accepted, "contributes": []any{brief}, "requires-milestones": needs}
	}
	for want, ms := range map[string][]any{
		"":                  {m("m-01", true, "a:01@1")},
		"milestone:fail":    {m("m-01", true, "a:02@1")},
		"milestone:unknown": {m("m-01", false, "a:01@1")},
	} {
		b3 := brief("a/03", fact.Todo, 1)
		b3.Milestones = []string{"a:m-01@1"}
		s := stream("a", "P1", brief("a/01", fact.Done, 1), brief("a/02", fact.Todo, 1), b3)
		s.Extra = map[string]any{"milestones": ms}
		if got := codes(Build(world(s), Options{}).Decision("a/03")); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	cyclic := stream("a", "P1", brief("a/01", fact.Done, 1), brief("a/03", fact.Todo, 1))
	cyclic.Briefs[1].Milestones = []string{"a:m-01@1"}
	cyclic.Extra = map[string]any{"milestones": []any{m("m-01", true, "a:01@1", "a:m-02@1"), m("m-02", true, "a:01@1", "a:m-01@1")}}
	if got := codes(Build(world(cyclic), Options{}).Decision("a/03")); got != "milestone:fail" {
		t.Errorf("a cycle: got %q", got)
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
	w.Forge.Branches = []string{"feat/a-01-x"}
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
		{"failed, reason unrecorded", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, nil)}, "could-not-check|verify-desk|record-blocker"},
		{"waits on a person", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("human-action", "o/r#3"))}, "human gate|driver|human-action"},
		{"environment", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Fail, blocked("environment", "o/r#3"))}, "environment-blocked|operator|environment"},
		{"passed at a human gate", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil)}, "human gate|driver|close-card"},
		{"passed, then blocked", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(2, fact.Pass, nil), ran(1, fact.Held, blocked("environment", "x"))}, "human gate|driver|resolve-blocker"},
		{"verified at a human gate", fact.Verified, []func(*tree.Brief){gate, checks(ci)}, "human gate|driver|close-card"},
		{"verified, review pending", fact.Verified, []func(*tree.Brief){checks(ci), ran(1, fact.Pass, nil)}, "runner-pending|CI auto-flip|auto-flip"},
		{"held, reason unrecorded", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Held, nil)}, "environment-blocked|operator|run-check"},
		{"edited since it was held", fact.Implemented, []func(*tree.Brief){checks(ci), ran(1, fact.Held, nil), edited}, "environment-blocked|operator|run-check"},
		{"stopped before any check", fact.Implemented, []func(*tree.Brief){stopped, checks(ci)}, "desk-actionable|verify-desk|run-unanswered"},
		{"called a pass over a failed check", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Fail, blocked("check-definition", "o/r#3")), calledPass}, "implementer rework|worker|fix"},
		{"passed, then a check failed", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(2, fact.Pass, nil), ran(1, fact.Fail, blocked("human-action", "o/r#3"))}, "human gate|driver|human-action"},
		{"signed for, but an edited check is owed", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil), edited}, "desk-actionable|verify-desk|gather-witness"},
		{"passed, but on hold", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil), onHold}, "human gate|driver|lift-hold"},
		{"passed, with open remarks", fact.Implemented, []func(*tree.Brief){gate, checks(ci), ran(1, fact.Pass, nil), remarks}, "human gate|driver|close-card-and-rule"},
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
		{"at a signature, the witness comes after", "resolve-blocker|o/r#3|run checks 1, 2 again with a witness", []func(*tree.Brief){signed, run(1, p, at, tool, p, p)}},
		{"a hold that nobody explained", "explain-hold||", []func(*tree.Brief){run(1, h, nil, tool, p, p)}},
		{"a failure that nobody explained", "explain-failure|2|", []func(*tree.Brief){run(2, p, nil, tool, p, p), run(1, h, nil, tool, p, f)}},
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
		{[]gate.Reason{at("operator", fact.Unknown)}, "runner-pending|CI auto-flip|next-flip"},
		{[]gate.Reason{at("operator", fact.Unknown), at("human", fact.Held)}, "human gate|driver|satisfy-gate"},
		{[]gate.Reason{at("author", fact.Fail)}, "implementer rework|worker|satisfy-gate"},
		{[]gate.Reason{at("verifier", fact.Fail)}, "desk-actionable|verify-desk|satisfy-gate"},
	} {
		b, o, a := cleared(gate.Verdict{Reasons: c.why})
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
		bs = append(bs, brief(fmt.Sprintf("a/%02d", i+50), fact.Implemented, 1, checks(fact.Check{ID: "1", Class: "human"})))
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
	b := Build(world(stream("a", "P1",
		mk("a/01", func(b *tree.Brief) {}),
		mk("a/02", func(b *tree.Brief) { b.DecisionIssue = 9 }),
		mk("a/03", func(b *tree.Brief) { b.DecisionIssue, b.Ruling, b.Design = 9, "x", "DR-x" }),
		mk("a/04", func(b *tree.Brief) { b.Authored = time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC) }),
		brief("a/09", fact.Todo, 1, depends("a/01", "a/02", "a/03")))), Options{})
	want := []string{"a/01 desk file-decision-issue  [design record decision issue]", "a/02 driver rule #9 [design record ruling]",
		"a/03 desk record-delivery  []", "a/04  none  [decision issue]"}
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
		if got := MarksOf(c.b).String(); got != c.want {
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
		{ID: "I2", Title: "Two", Status: "new", Date: ago(1), Path: "docs/streams/intake/2.md", Fields: map[string]any{"body": "see [x](../a/README.md#top) and [y](https://e.org) and [z](#here)"}},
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
		"no pull request": {&tree.Forge{Missing: map[string]string{"prs": "x"}}, true, true},
		"read":            {&tree.Forge{}, true, false},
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
	gate := func(b *tree.Brief) { b.Gate = "human" }
	b := Build(world(stream("a", "P1", brief("a/01", fact.Implemented, 1, gate, checks(fact.Check{ID: "1", Class: "ci", Run: "x"}), ran(1, fact.Pass, nil), remarks))), Options{})
	if s := b.Status(); !strings.Contains(s, "A5, N4") {
		t.Error("the board does not name the remarks")
	}
	if len(b.Decisions[0].Holds) != 2 {
		t.Errorf("holds: %v", b.Decisions[0].Holds)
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
