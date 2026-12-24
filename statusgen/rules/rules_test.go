package rules

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var now = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func ago(days int) time.Time { return now.AddDate(0, 0, -days) }
func on(days int) string     { return ago(days).Format(time.DateOnly) }

type m = map[string]any

// newBrief is a complete brief in the given state, with one check that a passing run answers.
func newBrief(s *tree.Stream, num string, status fact.Status) *tree.Brief {
	id := fact.ID(s.Name + "/" + num)
	b := &tree.Brief{
		ID: id, Name: "cell:here:" + s.Name + ":" + num, Schema: "brief-v3", Title: "Brief " + num, Revision: 1,
		Effort: "M", Gate: "model", RiskSet: true, Authored: ago(20), Path: s.Path + "/brief-" + num + "-x.md",
		Stream: s, InTable: true, Sources: []string{"docs/spec.md"}, Legacy: &tree.Legacy{},
		Meta: m{"schema": "brief-v3", "brief": "cell:here:" + s.Name + ":" + num, "title": "Brief " + num, "wave": 0,
			"depends": []any{}, "unblocks": []any{}, "effort": "M", "gate": "model", "issues": []any{}, "authored": on(20) + " by a planner",
			"sources": []any{"docs/spec.md"}, "why": "It keeps the example whole.", "outcome": "REQ-keep-it-whole",
			"risk": m{"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": false}},
		Checks: []fact.Check{{ID: "c1", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}},
	}
	b.Events = []fact.Event{{Kind: fact.KState, Brief: id, At: ago(1), Basis: fact.Recorded, State: &fact.StateChange{To: status}}}
	if status.Rank() >= fact.Implemented.Rank() {
		b.Events = append(b.Events, passed(b, ago(1)))
	}
	b.State = fact.Reduce(b.Checks, b.Events)
	return b
}

func passed(b *tree.Brief, at time.Time) fact.Event {
	run := &fact.Run{Verdict: fact.Pass}
	for _, c := range b.Checks {
		run.Checks = append(run.Checks, fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: fact.Pass})
	}
	return fact.Event{Kind: fact.KRun, Brief: b.ID, At: at, Basis: fact.Recorded, Run: run}
}

func entry(dir, id string, days int, f m) tree.Record {
	f = maps.Clone(f)
	f["id"], f["date"], f["title"] = id, on(days), "Entry "+id
	return tree.Record{ID: id, Path: "docs/streams/" + dir + "/" + id + ".md", Date: ago(days), Fields: f,
		Affects: texts(f["affects"]), Status: meta(f).str("status")}
}

// clean is a small repository in which every rule has something to look at and nothing to say.
func clean() *tree.Tree {
	s := &tree.Stream{Name: "alpha", Path: "docs/streams/alpha", Status: "active", Priority: "P1", Spec: "docs/spec.md",
		Meta:  m{"stream": "alpha", "status": "active", "priority": "P1", "spec": "docs/spec.md"},
		Extra: m{"milestones": []any{m{"id": "m-01"}}}}
	secret := &tree.Stream{Name: "example-track-private", Path: "docs/streams/example-track-private", Status: "parked",
		Meta: m{"stream": "example-track-private", "status": "parked"}}
	old := &tree.Stream{Name: "gone", Path: "docs/archive/gone"}
	t := &tree.Tree{Now: now, Repo: "org/here", ByID: map[fact.ID]*tree.Brief{}, Git: &tree.Git{Delivered: map[fact.ID][]*tree.Commit{}, Touched: map[string]*tree.Commit{"x/a.go": {Hash: "aaa", At: ago(5)}}},
		Streams: []*tree.Stream{s, secret}, Archived: []*tree.Stream{old},
		Config: &tree.Config{Humans: map[string]fact.Actor{"ann": {Login: "ann", UID: 7}}, StreamCap: 1},
		Paths:  map[string]tree.PathKind{"x/a.go": tree.File, "docs/streams/alpha/verify.d/ok.sh": tree.Exec, "docs/streams/alpha/verify.d/plain.sh": tree.File},
		Docs: []*tree.Doc{{Path: "docs/spec.md", State: "approved", Links: []tree.Link{{Line: 3, Target: "spec.md", OK: fact.Pass}}},
			{Path: "docs/notes.md", Links: []tree.Link{{Line: 1, Target: "streams/findings/F-01.md", Text: "F-01", OK: fact.Pass}}},
			{Path: "CLAUDE.md", Words: 100}},
	}
	t.Reg = tree.Registers{Cell: "cell", Self: "here", Aliases: map[string]tree.Alias{"here": {Repo: "org/here"}, "far": {Repo: "org/far"}},
		Pins:        []tree.Pin{{Artifact: "assay", Tag: "v2"}, {Artifact: "tool-a", Tag: "v1"}, {Artifact: "tool-b", Tag: "v1"}, {Artifact: "tool-c", Tag: "v0", Exempt: true}},
		Publication: []tree.Publication{{Path: "docs/", Disposition: "copy"}, {Path: "docs/streams/example-track-private/", Disposition: "do-not-copy"}},
		Findings: []tree.Record{
			entry("findings", "F-01", 90, m{"affects": []any{"alpha"}, "resolved": true, "effectiveness": "go test ./x", "effectiveness-date": on(1), "effectiveness-by": "ann"}),
			entry("findings", "F-slow-to-start", 2, m{"affects": []any{"alpha/brief-02"}, "resolved": false, "ack": on(1) + " ann", "class": "recurring", "control": "tools/check"})},
		Intake:       []tree.Record{entry("intake/new", "I-something-new", 1, m{"disposition": "new"})},
		Requirements: []tree.Record{entry("requirements", "REQ-keep-it-whole", 30, m{"asked-by": "ann", "impact": "minor", "status": "accepted", "acceptance": []any{"it is whole"}})},
		Decisions: []tree.Record{entry("decisions", "DR-one-way-to-go", 9, m{"consequence": "minor", "decided-by": "human:ann", "alternatives": []any{"none"}, "accepted": []any{"cost"},
			"ruling": "https://forge.example/org/here/issues/4#issuecomment-99",
			"rules":  []any{m{"id": "one", "statement": "Go one way.", "judged": "prose"}}})},
		Deploys: []tree.Record{
			entry("deploys", "DEPLOY-first-release", 3, m{"kind": "deploy", "environment": "live", "brief": "alpha/04", "authority": "human:ann", "rollback": "deploy the last one"}),
			entry("deploys", "RUNBOOK-bring-it-back", 3, m{"kind": "runbook", "trigger": "it is down", "cadence": "monthly"})},
		Drives: []tree.Record{{ID: "push", Path: "docs/roadmap/drives/push.yaml", Fields: m{"declared-by": "human:ann", "starts": on(1), "expires": on(-9), "state": "active",
			"items": []any{m{"stream": "alpha"}, m{"brief": "alpha/01"}}}}},
	}
	t.Reg.Deploys[1].Drills = 2
	for i, st := range []fact.Status{fact.InProgress, fact.Todo, fact.Implemented, fact.Done} {
		s.Briefs = append(s.Briefs, newBrief(s, "0"+string(rune('1'+i)), st))
	}
	s.Briefs[0].Meta["holds"] = []any{m{"id": "Q1", "ask": "May it stay?", "why": "a quote of\ntwo lines", "ruling": "https://forge.example/org/here/pull/4#issuecomment-99"}}
	s.Briefs[2].Consumers = []string{"`x/a.go` (the caller: one line): fixed-here", "the reader: Follow-up alpha/01, once that starts", "the docs: out-of-scope (they never name it)"}
	s.Briefs = append(s.Briefs, &tree.Brief{ID: "alpha/issue-9", Path: s.Path + "/issue-9.md", Stream: s, Placeholder: true, State: fact.State{Status: fact.Todo},
		Meta: m{"schema": "placeholder-v1", "brief": "alpha/issue-9", "issue": 9, "repo": "org/here"}})
	t.ByID["alpha/issue-8"] = &tree.Brief{ID: "alpha/issue-8", Path: s.Path + "/done/issue-8.md", Stream: s, Placeholder: true, Archived: true,
		State: fact.State{Status: fact.Done}, Meta: m{}}
	old.Briefs = []*tree.Brief{newBrief(old, "01", fact.Done)}
	for _, x := range []*tree.Stream{s, old} {
		for _, b := range x.Briefs {
			b.Archived = x == old
			t.ByID[b.ID] = b
		}
	}
	return t
}

// plant is one defect: what is done to a clean tree, and the finding that must follow.
type plant struct {
	name, rule string
	subject    string // brief id, or path
	key        string
	do         func(t *tree.Tree)
	base       bool // the clean tree is the merge base
	unknown    bool
}

func setMeta(id fact.ID, kv ...any) func(*tree.Tree) {
	return func(t *tree.Tree) {
		for i := 0; i < len(kv); i += 2 {
			t.ByID[id].Meta[kv[i].(string)] = kv[i+1]
		}
	}
}

func set(rs []tree.Record, i int, k string, v any) {
	rs[i].Fields[k] = v
	rs[i].Affects = texts(rs[i].Fields["affects"])
}

func check(c fact.Check) func(*tree.Tree) {
	return func(t *tree.Tree) { t.ByID["alpha/01"].Checks = append(t.ByID["alpha/01"].Checks, c) }
}

func script(name string) func(*tree.Tree) {
	return check(fact.Check{ID: "c2", Class: "ci", Run: "docs/streams/alpha/verify.d/" + name, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})
}

func state(id fact.ID, s fact.Status) func(*tree.Tree) {
	return func(t *tree.Tree) { t.ByID[id].State.Status = s }
}

func addBrief(t *tree.Tree, b *tree.Brief) {
	t.Streams[0].Briefs = append(t.Streams[0].Briefs, b)
	t.ByID[b.ID] = b
}

func rules(more ...any) func(*tree.Tree) {
	return func(t *tree.Tree) {
		set(t.Reg.Decisions, 0, "rules", append(t.Reg.Decisions[0].Fields["rules"].([]any), more...))
	}
}

func park(days int) func(*tree.Tree) {
	return func(t *tree.Tree) {
		set(t.Reg.Findings, 1, "parked-until", on(days))
		set(t.Reg.Findings, 1, "parked-by", "human:ann")
		set(t.Reg.Findings, 1, "parked-reason", "later")
	}
}

const (
	alpha = "docs/streams/alpha/README.md"
	beta  = "docs/streams/example-track-private/README.md"
	fSlow = "docs/streams/findings/F-slow-to-start.md"
	fOld  = "docs/streams/findings/F-01.md"
	drDoc = "docs/streams/decisions/DR-one-way-to-go.md"
	dep   = "docs/streams/deploys/DEPLOY-first-release.md"
	back  = "docs/streams/deploys/RUNBOOK-bring-it-back.md"
	inNew = "docs/streams/intake/new/I-something-new.md"
	req   = "docs/streams/requirements/REQ-keep-it-whole.md"
	drive = "docs/roadmap/drives/push.yaml"
)

var plants = []plant{
	{name: "file that cannot be read", rule: "unreadable", subject: "docs/bad.md", do: func(t *tree.Tree) {
		t.Gaps = []tree.Gap{{Path: "docs/bad.md", Why: "bad yaml", Blocks: true}}
	}},
	{name: "history missing", rule: "not-checked", subject: ".git", unknown: true, do: func(t *tree.Tree) { t.Gaps = []tree.Gap{{Path: ".git", Why: "no history"}} }},
	{name: "old record that does not read", rule: "not-checked", subject: "docs/streams", key: "row-width", unknown: true, do: func(t *tree.Tree) {
		t.Gaps = []tree.Gap{{Path: t.ByID["alpha/04"].Path, Why: "row-width: row 1"}, {Path: t.ByID["alpha/03"].Path, Why: "row-width: row 2"}}
	}},
	{name: "wrong directory", rule: "empty-root", subject: "docs/streams", do: func(t *tree.Tree) { t.Streams = nil }},

	{name: "missing field", rule: "brief-schema", subject: "alpha/01", key: "effort", do: func(t *tree.Tree) { delete(t.ByID["alpha/01"].Meta, "effort") }},
	{name: "value out of range", rule: "brief-schema", subject: "alpha/01", key: "gate", do: setMeta("alpha/01", "gate", "nobody")},
	{name: "wrong type", rule: "brief-schema", subject: "alpha/01", key: "wave", do: setMeta("alpha/01", "wave", "two")},
	{name: "list of the wrong thing", rule: "brief-schema", subject: "alpha/01", key: "issues", do: setMeta("alpha/01", "issues", []any{"seven"})},
	{name: "no sources", rule: "brief-schema", subject: "alpha/01", key: "sources", do: setMeta("alpha/01", "sources", []any{})},
	{name: "risk answer missing", rule: "brief-schema", subject: "alpha/01", key: "risk.customer", do: func(t *tree.Tree) { delete(t.ByID["alpha/01"].Meta["risk"].(m), "customer") }},
	{name: "unknown risk", rule: "brief-schema", subject: "alpha/01", key: "risk.weather", do: func(t *tree.Tree) { t.ByID["alpha/01"].Meta["risk"].(m)["weather"] = "no" }},
	{name: "risk without a person", rule: "brief-schema", subject: "alpha/01", key: "gate", do: func(t *tree.Tree) { t.ByID["alpha/01"].Meta["risk"].(m)["customer"] = "yes" }},
	{name: "person without a reason", rule: "brief-schema", subject: "alpha/01", key: "gate-why", do: setMeta("alpha/01", "gate", "human")},
	{name: "unknown schema", rule: "brief-schema", subject: "alpha/01", key: "schema", do: setMeta("alpha/01", "schema", "brief-v9")},
	{name: "revision of no outcome", rule: "brief-schema", subject: "alpha/01", key: "outcome-revision", do: setMeta("alpha/01", "outcome", "none", "outcome-revision", "r1")},
	{name: "edge without a reason", rule: "brief-schema", subject: "alpha/01", key: "gates[1].reason", do: setMeta("alpha/01", "gates", []any{m{"on": "alpha/02", "type": "build-dep"}})},
	{name: "a hold in no known state", rule: "brief-schema", subject: "alpha/01", key: "holds[1].state", do: setMeta("alpha/01", "holds", []any{m{"why": "ask", "state": "closed"}})},
	{name: "a hold asked for nowhere", rule: "brief-schema", subject: "alpha/01", key: "holds[1].ruling", do: setMeta("alpha/01", "holds", []any{m{"why": "ask", "ruling": "https://forge.example/org/here/pull/4"}})},
	{name: "a hold that says nothing", rule: "brief-schema", subject: "alpha/01", key: "holds[1].why", do: setMeta("alpha/01", "holds", []any{m{"id": "A5"}})},
	{name: "a hold with a question of two lines", rule: "brief-schema", subject: "alpha/01", key: "holds[1].ask", do: setMeta("alpha/01", "holds", []any{m{"why": "ask", "ask": "May it?\nOr not?"}})},
	{name: "a card hold without an id", rule: "brief-schema", subject: "alpha/01", key: "holds", do: setMeta("alpha/01", "holds", []any{m{"why": "ask", "on-card": true}})},
	{name: "a card hold where no card is raised", rule: "brief-schema", subject: "alpha/01", key: "holds", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Holds = []tree.Hold{{ID: "A5", Why: "ask", OnCard: true}}
	}},
	{name: "unreadable budget", rule: "brief-schema", subject: "alpha/01", key: "budget", do: setMeta("alpha/01", "budget", "a lot")},
	{name: "v4 without its id", rule: "brief-schema", subject: "alpha/01", key: "id", do: setMeta("alpha/01", "schema", "brief-v4", "version", 1, "reader-requirements", []any{})},
	{name: "withdrawn without a reason", rule: "brief-schema", subject: "alpha/01", key: "withdrawn-reason", do: func(t *tree.Tree) {
		setMeta("alpha/01", "withdrawn-date", on(1))(t)
		state("alpha/01", fact.Withdrawn)(t)
	}},
	{name: "withdrawal fields on live work", rule: "brief-schema", subject: "alpha/01", key: "withdrawn-reason", do: setMeta("alpha/01", "withdrawn-reason", "changed our mind")},
	{name: "two shards own a file", rule: "brief-schema", subject: "alpha/01", key: "parallel-streams", do: setMeta("alpha/01", "parallel-streams",
		[]any{m{"name": "a", "files": []any{"x/a.go"}}, m{"name": "b", "files": []any{"x/a.go"}}})},
	{name: "id of another file", rule: "brief-identity", subject: "alpha/01", key: "brief", do: setMeta("alpha/01", "brief", "cell:here:alpha:02")},
	{name: "id of another cell", rule: "brief-identity", subject: "alpha/01", key: "brief", do: setMeta("alpha/01", "brief", "jail:here:alpha:01")},
	{name: "unknown repository", rule: "brief-identity", subject: "alpha/01", key: "brief", do: setMeta("alpha/01", "brief", "cell:lost:alpha:01")},
	{name: "no reason why", rule: "brief-advice", subject: "alpha/01", key: "why", do: setMeta("alpha/01", "why", "")},
	{name: "no outcome", rule: "brief-advice", subject: "alpha/01", key: "outcome", do: func(t *tree.Tree) { delete(t.ByID["alpha/01"].Meta, "outcome") }},
	{name: "placeholder of another issue", rule: "placeholder-schema", subject: "alpha/issue-9", key: "issue", do: setMeta("alpha/issue-9", "issue", 8)},
	{name: "placeholder blocked since when", rule: "placeholder-schema", subject: "alpha/issue-9", key: "blockedAt", do: setMeta("alpha/issue-9", "blocked", "awaiting-issue-response")},
	{name: "active stream without a priority", rule: "stream-schema", subject: alpha, key: "priority", do: func(t *tree.Tree) { delete(t.Streams[0].Meta, "priority") }},
	{name: "stream in another directory", rule: "stream-schema", subject: alpha, key: "stream", do: func(t *tree.Tree) { t.Streams[0].Meta["stream"] = "omega" }},
	{name: "too many at once", rule: "stream-schema", subject: alpha, key: "max-concurrent", do: func(t *tree.Tree) { t.Streams[0].Meta["max-concurrent"] = 9 }},
	{name: "unknown class", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "vibes"})},
	{name: "environment of another class", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "ci", Env: "host", Run: "x"})},
	{name: "service without its address", rule: "check-address", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "service", Env: "service:disposable-postgres", Run: "x"})},
	{name: "new service without its address", rule: "check-address-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "service", Env: "service:disposable-postgres", Run: "x"})},
	{name: "check that asks for a credential", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "service", Env: "service:db:HOME", Run: "x"})},
	{name: "pattern that does not compile", rule: "check-decidable", subject: "alpha/01", key: "checks", do: check(fact.Check{ID: "c2", Class: "ci", Run: "x", Expect: []fact.Expect{{Kind: "stdout", Op: "regex", Value: "("}}})},
	{name: "two checks with one id", rule: "check-schema", subject: "alpha/01", key: "c1", do: check(fact.Check{ID: "c1", Class: "ci", Run: "x"})},
	{name: "one number, two files", rule: "unique-id", subject: "alpha/1", key: "number", do: func(t *tree.Tree) {
		b := *t.ByID["alpha/01"]
		b.ID = "alpha/1"
		t.Streams[0].Briefs = append(t.Streams[0].Briefs, &b)
	}},
	{name: "id minted twice", rule: "unique-id", subject: "alpha/02", key: "id", do: func(t *tree.Tree) { t.ByID["alpha/01"].UUID, t.ByID["alpha/02"].UUID = "u", "u" }},
	{name: "two repositories in one root", rule: "unique-id", subject: beta, key: "repo", do: func(t *tree.Tree) { t.Streams[0].Repo, t.Streams[1].Repo = "org/here", "org/far" }},
	{name: "mixed release", rule: "pins", subject: ".assay-versions", key: "tool-b", do: func(t *tree.Tree) { t.Reg.Pins[2].Tag = "v3" }},
	{name: "private stream published", rule: "private-stream", subject: beta, do: func(t *tree.Tree) { t.Reg.Publication = t.Reg.Publication[:1] }},

	{name: "dependency on nothing", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha/77", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/77"} }},
	{name: "unknown alias", rule: "ref-resolves", subject: "alpha/01", key: "gates lost:x/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Gates = []fact.Edge{{Ref: "lost:x/01"}} }},
	{name: "dependency on itself", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/01"} }},
	{name: "repository without a checkout", rule: "ref-resolves", subject: "docs/streams/graph-repos.yaml", key: "far", unknown: true, do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"far:x/01"} }},
	{name: "requirement nobody made", rule: "ref-resolves", subject: "alpha/01", key: "REQ-never-asked-for", do: func(t *tree.Tree) { t.ByID["alpha/01"].Satisfies = []string{"REQ-never-asked-for"} }},
	{name: "decision nobody took", rule: "ref-resolves", subject: "alpha/01", key: "design", do: func(t *tree.Tree) { t.ByID["alpha/01"].Design = "DR-never-decided" }},
	{name: "milestone nobody declared", rule: "milestone-resolves", subject: "alpha/01", key: "alpha:m-02@1", do: func(t *tree.Tree) { t.ByID["alpha/01"].Milestones = []string{"alpha:m-01@1", "alpha:m-02@1"} }},
	{name: "consumer that does not know", rule: "handoff", subject: "alpha/01", key: "alpha/02", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Handoffs = []fact.Handoff{{Consumer: "alpha/02", Contract: "c1"}}
	}},
	{name: "handoff nothing proves", rule: "handoff", subject: "alpha/01", key: "c9", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Handoffs = []fact.Handoff{{Consumer: "alpha/02", Contract: "c9"}}
		t.ByID["alpha/02"].Depends = []string{"alpha/01"}
	}},
	{name: "waiting for each other", rule: "cycle", subject: "alpha/02", key: "depends", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Depends, t.ByID["alpha/02"].Depends = []string{"alpha/02"}, []string{"alpha/01"}
	}},
	{name: "dead link", rule: "dead-link", subject: "docs/spec.md", key: "gone.md", do: func(t *tree.Tree) {
		t.Docs[0].Links = append(t.Docs[0].Links, tree.Link{Line: 4, Target: "gone.md", OK: fact.Fail})
	}},
	{name: "id linked to another entry", rule: "register-link", subject: "docs/notes.md", key: "F-01", do: func(t *tree.Tree) { t.Docs[1].Links[0].Target = "streams/findings/F-slow-to-start.md" }},

	{name: "status nobody defined", rule: "table-agreement", subject: alpha, key: "01", do: state("alpha/01", "nearly")},
	{name: "row without a file", rule: "table-agreement", subject: alpha, key: "01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Path = "" }},
	{name: "file without a row", rule: "table-agreement", subject: alpha, key: "01", do: func(t *tree.Tree) { t.ByID["alpha/01"].InTable = false }},
	{name: "table says another wave", rule: "table-agreement", subject: alpha, key: "01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Legacy.Wave = 3 }},
	{name: "done without a record", rule: "closed-without-record", subject: "alpha/04", do: func(t *tree.Tree) { t.ByID["alpha/04"].State.LastRun = nil }},
	{name: "open work in the archive", rule: "archived-open", subject: "gone/01", do: state("gone/01", fact.Todo)},
	{name: "consumer without a route", rule: "consumer-route", subject: "alpha/03", do: consumer("the reader: unchanged")},
	{name: "follow-up nobody owns", rule: "consumer-route", subject: "alpha/03", do: consumer("the reader: follow-up (later)")},
	{name: "follow-up that is not there", rule: "consumer-route", subject: "alpha/03", do: consumer("the reader: follow-up alpha/77")},
	{name: "left out without a reason", rule: "consumer-route", subject: "alpha/03", do: consumer("the reader: out-of-scope")},
	{name: "new consumer without a route", rule: "consumer-route-new", subject: "alpha/03", base: true, do: consumer("the reader")},
	{name: "consumer said to be changed", rule: "consumer-undone", subject: "alpha/03", do: consumer("`docs/streams/alpha/verify.d/ok.sh` (the script): fixed-here")},
	{name: "delivery without a consumer it promised", rule: "consumer-undone-new", subject: "alpha/03", base: true, do: consumer("docs/streams/alpha/verify.d/ok.sh: fixed-here")},
	{name: "open work moved to the archive", rule: "archived-open-new", subject: "gone/01", base: true, do: state("gone/01", fact.Todo)},
	{name: "open issue placed in done", rule: "issue-hidden", subject: "alpha/issue-7", do: func(t *tree.Tree) {
		t.ByID["alpha/issue-7"] = &tree.Brief{ID: "alpha/issue-7", Path: "docs/streams/alpha/done/issue-7.md", Stream: t.Streams[0],
			Placeholder: true, Archived: true, State: fact.State{Status: fact.InProgress}}
	}},
	{name: "part safer than the whole", rule: "split-flags", subject: "alpha/01b", key: "gate", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Gate = "human"
		addBrief(t, newBrief(t.Streams[0], "01b", fact.Todo))
	}},
	{name: "part safer than its sister", rule: "split-flags", subject: "alpha/08b", key: "risk.customer", do: func(t *tree.Tree) {
		a := newBrief(t.Streams[0], "08a", fact.Todo)
		a.Risk.Customer = true
		addBrief(t, a)
		addBrief(t, newBrief(t.Streams[0], "08b", fact.Todo))
	}},
	{name: "finished stream", rule: "archive-ready", subject: alpha, do: func(t *tree.Tree) {
		for _, b := range t.Streams[0].Briefs {
			b.State.Status = fact.Done
		}
	}},
	{name: "closed issue", rule: "placeholder-done", subject: "alpha/issue-9", do: state("alpha/issue-9", fact.Done)},
	{name: "delivered and never checked", rule: "unproven", subject: "alpha/03", do: func(t *tree.Tree) {
		b := t.ByID["alpha/03"]
		b.Events = b.Events[:1]
		b.Events[0].At = ago(9)
		b.State = fact.Reduce(b.Checks, b.Events)
	}},
	{name: "failed, then changed", rule: "failed-then-changed", subject: "alpha/03", do: func(t *tree.Tree) {
		t.ByID["alpha/03"].State.LastRun.Run.Verdict = fact.Fail
		t.Git.Delivered["alpha/03"] = []*tree.Commit{{Hash: "abc", At: now}}
	}},
	{name: "failed, then repaired by other work", rule: "failed-then-changed", subject: "alpha/03", do: func(t *tree.Tree) {
		b := t.ByID["alpha/03"]
		b.State.LastRun.Run.Verdict, b.Files = fact.Fail, []string{"tools/a.go"}
		t.Git.Touched = map[string]*tree.Commit{"tools/a.go": {Hash: "abc", At: now}}
	}},
	{name: "failed, then changed, then converted", rule: "failed-then-changed", subject: "alpha/03", do: func(t *tree.Tree) {
		b, page := t.ByID["alpha/03"], "docs/streams/alpha/README.md"
		b.State.LastRun.Run.Verdict, b.Files = fact.Fail, []string{page}
		converted := &tree.Commit{Hash: "def", At: now, Files: []string{page, "docs/streams/alpha/records/03/import.jsonl"}}
		t.Git.Commits = []*tree.Commit{converted, {Hash: "abc", At: now, Files: []string{page}}}
		t.Git.Touched = map[string]*tree.Commit{page: converted}
	}},
	{name: "delivered but still on offer", rule: "landed", subject: "alpha/02", do: func(t *tree.Tree) { t.Git.Delivered["alpha/02"] = []*tree.Commit{{Hash: "abc"}} }},
	{name: "nobody was asked", rule: "decision-unfiled", subject: "alpha/03", do: func(t *tree.Tree) { t.ByID["alpha/03"].Gate, t.ByID["alpha/03"].DecisionIssue = "human", 0 }},
	{name: "nobody was asked before the start", rule: "decision-unfiled", subject: "alpha/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Gate, t.ByID["alpha/01"].Depends = "human", nil }},
	{name: "waiting for withdrawn work", rule: "depends-withdrawn", subject: "alpha/01", key: "alpha/02", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Depends = []string{"alpha/02"}
		state("alpha/02", fact.Withdrawn)(t)
	}},
	{name: "dependency in the same wave", rule: "wave-order", subject: "alpha/01", key: "alpha/02", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/02"} }},

	{name: "finding without a verdict", rule: "register-schema", subject: fSlow, key: "resolved", do: func(t *tree.Tree) { delete(t.Reg.Findings[1].Fields, "resolved") }},
	{name: "half a park", rule: "register-schema", subject: fSlow, key: "parked-by", do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "parked-until", on(-5)) }},
	{name: "requirement without a test", rule: "register-schema", subject: req, key: "acceptance", do: func(t *tree.Tree) { set(t.Reg.Requirements, 0, "acceptance", []any{}) }},
	{name: "decision by a tool", rule: "register-schema", subject: drDoc, key: "decided-by", do: func(t *tree.Tree) { set(t.Reg.Decisions, 0, "decided-by", "the planner") }},
	{name: "ruling that links nowhere", rule: "register-schema", subject: drDoc, key: "ruling", do: func(t *tree.Tree) { set(t.Reg.Decisions, 0, "ruling", "https://forge.example/org/here/issues/4") }},
	{name: "deploy without a way back", rule: "register-schema", subject: dep, key: "rollback-approver", do: func(t *tree.Tree) { set(t.Reg.Deploys, 0, "rollback", "none-accepted") }},
	{name: "drive nobody declared", rule: "register-schema", subject: drive, key: "declared-by", do: func(t *tree.Tree) { set(t.Reg.Drives, 0, "declared-by", "the board") }},
	{name: "new entry with the next number", rule: "register-schema", subject: "docs/streams/findings/F-02.md", key: "id", base: true, do: func(t *tree.Tree) {
		t.Reg.Findings = append(t.Reg.Findings, entry("findings", "F-02", 1, m{"affects": []any{}, "resolved": false}))
	}},
	{name: "entry with a used id", rule: "register-schema", subject: "docs/copy.md", key: "id", do: func(t *tree.Tree) {
		r := t.Reg.Intake[0]
		r.Path = "docs/copy.md"
		t.Reg.Intake = append(t.Reg.Intake, r)
	}},
	{name: "rule judged by nothing", rule: "register-schema", subject: drDoc, key: "two", do: rules(m{"id": "two", "statement": "Turn."})},
	{name: "rule that replaces nothing", rule: "register-schema", subject: drDoc, key: "two", do: rules(m{"id": "two", "statement": "Turn.", "judged": "prose", "supersedes": []any{"DR-one-way-to-go/ten"}})},
	{name: "rules that replace each other", rule: "rule-cycle", subject: drDoc, key: "DR-one-way-to-go/two", do: rules(
		m{"id": "two", "statement": "Turn.", "judged": "prose", "supersedes": []any{"DR-one-way-to-go/six"}},
		m{"id": "six", "statement": "Stay.", "judged": "prose", "supersedes": []any{"DR-one-way-to-go/two"}})},
	{name: "finding about nothing", rule: "finding-affects", subject: fSlow, key: "alpha/brief-66", do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "affects", []any{"alpha/brief-66"}) }},
	{name: "work over a finding", rule: "finding-blocks", subject: "alpha/02", key: "F-slow-to-start", do: state("alpha/02", fact.InProgress)},
	{name: "work over an unread finding", rule: "finding-unclaimed", subject: "alpha/02", key: "F-slow-to-start", do: func(t *tree.Tree) {
		state("alpha/02", fact.InProgress)(t)
		delete(t.Reg.Findings[1].Fields, "ack")
	}},
	{name: "old finding", rule: "finding-standing", subject: fSlow, key: "open", do: func(t *tree.Tree) { t.Reg.Findings[1].Date = ago(9) }},
	{name: "park that ran out", rule: "finding-standing", subject: fSlow, key: "parked", do: park(1)},
	{name: "too many findings", rule: "finding-standing", subject: "docs/streams/findings", key: "flood", do: func(t *tree.Tree) {
		for i := range 8 {
			t.Reg.Findings = append(t.Reg.Findings, entry("findings", "F-one-of-many-"+string(rune('a'+i)), 1, m{"affects": []any{}, "resolved": false}))
		}
	}},
	{name: "it keeps happening", rule: "finding-recurring", subject: fSlow, key: "control", do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "control", "alpha/02") }},
	{name: "fix nobody tried", rule: "finding-unproven", subject: fSlow, do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "resolved", true) }},
	{name: "old fix nobody tried", rule: "finding-unproven-old", subject: fOld, do: func(t *tree.Tree) {
		for _, k := range []string{"effectiveness", "effectiveness-date", "effectiveness-by"} {
			delete(t.Reg.Findings[0].Fields, k)
		}
	}},
	{name: "finding settled quietly", rule: "register-loosened", subject: fSlow, key: "resolves it", base: true, do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "resolved", true) }},
	{name: "finding settled by a stranger", rule: "register-loosened", subject: fSlow, key: "resolves it", base: true, do: func(t *tree.Tree) {
		set(t.Reg.Findings, 1, "resolved", true)
		set(t.Reg.Findings, 1, "authorized-by", "human:zed")
	}},
	{name: "finding narrowed", rule: "register-loosened", subject: fSlow, key: "narrows what it affects", base: true, do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "affects", []any{}) }},
	{name: "parked for a year", rule: "register-loosened", subject: fSlow, key: "parked-until", base: true, do: park(-365)},
	{name: "entry deleted", rule: "register-deleted", subject: fOld, base: true, do: func(t *tree.Tree) { t.Reg.Findings = t.Reg.Findings[1:] }},
	{name: "intake in the wrong place", rule: "intake-place", subject: inNew, key: "directory", do: func(t *tree.Tree) { set(t.Reg.Intake, 0, "disposition", "rejected") }},
	{name: "intake nobody read", rule: "intake-waits", subject: inNew, key: "triage", do: func(t *tree.Tree) { t.Reg.Intake[0].Date = ago(5) }},
	{name: "requirement nobody works on", rule: "requirement-waits", subject: req, do: func(t *tree.Tree) {
		for _, b := range t.ByID {
			b.Meta["outcome"] = "none"
		}
	}},
	{name: "deploy of unverified work", rule: "deploy-ready", subject: dep, key: "brief", do: func(t *tree.Tree) { set(t.Reg.Deploys, 0, "brief", "alpha/02") }},
	{name: "runbook without a drill", rule: "deploy-ready", subject: back, key: "drills", do: func(t *tree.Tree) { t.Reg.Deploys[1].Drills = 0 }},
	{name: "drill nobody held", rule: "drill-missing", subject: back, do: func(t *tree.Tree) { t.Reg.Deploys[1].Undrilled = 1 }},
	{name: "drive for nothing", rule: "drive-refs", subject: drive, key: "alpha/66", do: func(t *tree.Tree) { set(t.Reg.Drives, 0, "items", []any{m{"brief": "alpha/66"}}) }},

	{name: "nothing to check", rule: "no-check", subject: "alpha/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Checks = nil }},
	{name: "check without a command", rule: "check-decidable", subject: "alpha/01", key: "checks", do: check(fact.Check{ID: "c2", Class: "ci", Text: "it works"})},
	{name: "new check without a command", rule: "check-decidable-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "ci", Text: "it works"})},
	{name: "check only a reader can decide", rule: "check-decidable", subject: "alpha/01", key: "checks", do: check(fact.Check{ID: "c2", Class: "ci", Run: "ls", Text: "looks right"})},
	{name: "new check only a reader can decide", rule: "check-decidable-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "ci", Run: "ls", Text: "looks right"})},
	{name: "script that is not there", rule: "check-script", subject: "alpha/01", key: "c2", do: script("no.sh")},
	{name: "new check that hides its result", rule: "check-hides-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "ci", Run: "make x; echo $?", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})},
	{name: "script that cannot run", rule: "check-script", subject: "alpha/01", key: "c2", do: script("plain.sh")},
	{name: "file that never came", rule: "files-missing", subject: "alpha/03", key: "files", do: func(t *tree.Tree) { t.ByID["alpha/03"].Files = []string{"x/a.go", "x/b.go"} }},

	{name: "board edited by hand", rule: "generated-edited", subject: "STATUS.md", base: true, do: func(t *tree.Tree) { t.Changed = []string{"STATUS.md"} }},
	{name: "record rewritten", rule: "history-edited", subject: "alpha/04", base: true, do: func(t *tree.Tree) { t.ByID["alpha/04"].Events[1].Run.Verdict = fact.Fail }},
	{name: "too many streams", rule: "stream-cap", subject: "docs/streams", do: func(t *tree.Tree) { t.Streams[1].Status = "active" }},
	{name: "one stream too many", rule: "stream-cap-new", subject: beta, base: true, do: func(t *tree.Tree) { t.Streams[1].Status = "active" }},
	{name: "stream from nowhere", rule: "stream-source", subject: beta, key: "spec", base: true, do: func(t *tree.Tree) { t.Streams[1].Status = "active" }},
	{name: "stream from a draft", rule: "stream-source", subject: beta, key: "spec", base: true, do: func(t *tree.Tree) {
		t.Streams[1].Status, t.Streams[1].Spec = "active", "docs/notes.md"
	}},
	{name: "spec nobody planned", rule: "spec-waits", subject: "docs/spec.md", do: func(t *tree.Tree) {
		for _, b := range t.ByID {
			b.Sources = nil
		}
	}},
	{name: "too long to read", rule: "word-budget", subject: "CLAUDE.md", do: func(t *tree.Tree) { t.Docs[2].Words = 9000 }},
}

func consumer(entry string) func(*tree.Tree) {
	return func(t *tree.Tree) { t.ByID["alpha/03"].Consumers = append(t.ByID["alpha/03"].Consumers, entry) }
}

func subject(f tree.Finding) string {
	if f.Brief != "" {
		return string(f.Brief)
	}
	return f.Path
}

func TestCleanTreeIsSilent(t *testing.T) {
	for _, base := range []*tree.Tree{nil, clean()} {
		tr := clean()
		tr.Base = base
		for _, f := range tree.Run(tr, Table) {
			t.Errorf("%s %s %s: %s", f.Rule, subject(f), f.Key, f.Msg)
		}
	}
}

func TestAConversionIsNoWork(t *testing.T) {
	const page, code = "docs/streams/alpha/README.md", "tools/a.go"
	c := &tree.Commit{Hash: "abc", At: now, Files: []string{page, code, "docs/streams/alpha/records/03/import.jsonl"}}
	g := &tree.Git{Commits: []*tree.Commit{c}, Touched: map[string]*tree.Commit{page: c, code: c}}
	if lastWork(g, page) != nil || lastWork(g, code) != c {
		t.Error("the commit that converts a repository changes no work under docs/, and may change code")
	}
}

func TestPlantedDefects(t *testing.T) {
	for _, p := range plants {
		t.Run(p.rule+"/"+p.name, func(t *testing.T) {
			tr := clean()
			if p.base {
				tr.Base = clean()
			}
			p.do(tr)
			fs := tree.Run(tr, Table)
			if !slices.ContainsFunc(fs, func(f tree.Finding) bool {
				return f.Rule == p.rule && subject(f) == p.subject && f.Unknown == p.unknown && (p.key == "" || f.Key == p.key)
			}) {
				t.Errorf("no %s finding on %s %s; got %v", p.rule, p.subject, p.key, fs)
			}
		})
	}
}

// A check that hides its exit is refused when it is new and expects nothing else.
func TestHiddenResults(t *testing.T) {
	zero, printed := fact.Expect{Kind: "exit", Op: "==", Value: "0"}, fact.Expect{Kind: "stdout", Op: "contains", Value: "ok"}
	for _, c := range []struct {
		run    string
		expect []fact.Expect
		want   bool
	}{
		{"make x; echo $?", []fact.Expect{zero}, true},
		{"make x || true", []fact.Expect{zero, {Kind: "exit", Op: "unknown", Value: "3"}}, true},
		{"make x; echo $?", []fact.Expect{zero, printed}, false},
		{"set -e; make x; echo done", []fact.Expect{zero}, false},
		{"make x && echo done", []fact.Expect{zero}, false},
		{"make x", []fact.Expect{zero}, false},
	} {
		ck := fact.Check{ID: "c2", Class: "ci", Run: c.run, Expect: c.expect}
		for _, there := range []bool{false, true} {
			tr := clean()
			tr.Base = clean()
			check(ck)(tr)
			if there {
				check(ck)(tr.Base)
			}
			got := slices.ContainsFunc(tree.Run(tr, Table), func(f tree.Finding) bool { return f.Rule == "check-hides-new" })
			if got != (c.want && !there) {
				t.Errorf("%q, there before %v: refused %v", c.run, there, got)
			}
		}
	}
}

func TestVariablesOfACheck(t *testing.T) {
	for _, c := range []struct {
		class, env string
		needs      []string
		ok         bool
	}{
		{"host", "host::ASSAY_DELIVERY_COMMIT,ASSAY_DELIVERY_BASE", nil, true},
		{"ci", "", nil, true},
		{"host", "host::ENGINE_ENDPOINT", []string{"ENGINE_ENDPOINT"}, true},
		{"host", "host", []string{"containers", "ENGINE_ENDPOINT"}, true},
		{"host", "host::ENGINE_ENDPOINT", nil, false},
		{"host", "host::ENGINE_ENDPOINT", []string{"containers"}, false},
		{"host", "host::ENGINE_ENDPOINT,ENGINE_ENDPOINT", []string{"ENGINE_ENDPOINT"}, false},
		{"host", "host::GH_TOKEN", []string{"GH_TOKEN"}, false},
		{"host", "host::PATH", []string{"PATH"}, false},
		{"host", "host::LD_PRELOAD", []string{"LD_PRELOAD"}, false},
		{"host", "host::SIGNING_KEY", []string{"SIGNING_KEY"}, false},
		{"host", "host::ASSAY_ROLE_SECRET_X", []string{"ASSAY_ROLE_SECRET_X"}, false},
		{"host", "host::ASSAY_TEST_DOCKER_HOST", []string{"ASSAY_TEST_DOCKER_HOST"}, false},
		{"ci", "", []string{"ENGINE_ENDPOINT"}, false},
		{"service", "service:db:DEVENV_PGHOST", nil, true},
		{"service", "service:db:PGHOST", nil, false},
		{"host", "host:lab:ASSAY_INPUT_FIXTURE_DIR=dir", nil, true},
		{"host", "host:lab:ASSAY_INPUT_TOKEN=dir", nil, false},
		{"host", "host:lab:ASSAY_INPUT_FIXTURE_DIR=file", nil, false},
	} {
		tr := clean()
		check(fact.Check{ID: "c2", Class: c.class, Env: c.env, Needs: c.needs, Run: "x", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})(tr)
		var got []string
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == "check-schema" {
				got = append(got, f.Msg)
			}
		}
		if (len(got) == 0) != c.ok {
			t.Errorf("%s %q %v: %v", c.class, c.env, c.needs, got)
		}
	}
}

func TestEveryRuleHasAPlantedDefect(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Table {
		if seen[r.ID] || r.Doc == "" {
			t.Errorf("%s: ids are unique and documented", r.ID)
		}
		seen[r.ID] = true
		if !slices.ContainsFunc(plants, func(p plant) bool { return p.rule == r.ID }) {
			t.Errorf("%s has no planted defect", r.ID)
		}
	}
}

// Nothing is said about a record nobody will edit again.
func TestClosedBriefsGetNoAdvice(t *testing.T) {
	tr := clean()
	b := tr.ByID["alpha/04"]
	b.Gate, b.Files, b.Depends = "human", []string{"x/none.go"}, []string{"alpha/02"}
	delete(b.Meta, "why")
	b.Checks[0].Expect = nil
	for _, f := range tree.Run(tr, Table) {
		if f.Brief == b.ID && f.Sev == tree.Notice {
			t.Errorf("%s: %s", f.Rule, f.Msg)
		}
	}
}

func TestShapes(t *testing.T) {
	for _, c := range []struct {
		name     string
		is       func(string) bool
		yes, not []string
	}{
		{"slug", slug("REQ"), []string{"REQ-keep-it-up", "REQ-0123456789"}, []string{"REQ-short", "REQ-ends-with-dash-", "REQ-Upper-Case-", "F-keep-it-up-", "REQ-this-one-is-far-too-long"}},
		{"old numeric", oldNumeric, []string{"F-01", "I-12-b"}, []string{"F-", "F-one", "FF-01", "F-01-bc"}},
		{"brief number", briefNum, []string{"07", "07b", "issue-12", "repo-issue-12"}, []string{"", "b", "7bb", "issue-"}},
		{"uuid", uuid4, []string{"0b7e8c1a-7d0f-4c53-9a4e-2f6d1c3b5a70"}, []string{"", "0b7e8c1a-7d0f-1c53-9a4e-2f6d1c3b5a70", "0B7E8C1A-7D0F-4C53-9A4E-2F6D1C3B5A70"}},
		{"comment link", commentURL, []string{"https://forge.example/o/r/issues/1#issuecomment-2", "https://lab.example/o/r/-/issues/1#note_2"},
			[]string{"http://forge.example/o/r/issues/1#issuecomment-2", "https://forge.example/o/r/issues/1", "https://forge.example/o/r/pull/1#issuecomment-2"}},
		{"link to who asked", threadURL, []string{"https://forge.example/o/r/issues/1#issuecomment-2", "https://forge.example/o/r/pull/1#issuecomment-2", "https://lab.example/o/r/-/merge_requests/1#note_2"},
			[]string{"http://forge.example/o/r/pull/1#issuecomment-2", "https://forge.example/o/r/pull/1", "https://forge.example/pull/1#issuecomment-2", "https://forge.example/o/r/pull/1/files#issuecomment-2", "https://forge.example/o/r/commit/1#issuecomment-2"}},
		{"amount", amount, []string{"400k tokens", "1.5M tokens", "25 USD"}, []string{"", "400k", "-3 USD", "0 tokens", "25 dollars"}},
		{"person", human, []string{"human:ann", "human:Ann (by comment)"}, []string{"ann", "human:", "human: ann", "model:x"}},
		{"revision", milestoneRef, []string{"alpha:m-01@2", "c:r:alpha:m-01@2"}, []string{"alpha:m-01", "alpha/01"}},
		{"digest", sha256Hex, []string{"sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}, []string{"sha256:00", "md5:00"}},
	} {
		for _, s := range c.yes {
			if !c.is(s) {
				t.Errorf("%s refuses %q", c.name, s)
			}
		}
		for _, s := range c.not {
			if c.is(s) {
				t.Errorf("%s accepts %q", c.name, s)
			}
		}
	}
}

func TestLoops(t *testing.T) {
	g := map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"b", "d"}, "d": nil, "e": {"e"}}
	if got := loops(g); !maps.Equal(got, map[string]bool{"b": true, "c": true, "e": true}) {
		t.Errorf("loops = %v", got)
	}
}
