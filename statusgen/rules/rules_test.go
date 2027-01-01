package rules

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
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
		Stream: s, InTable: true, Files: []string{"x.go"}, Sources: []string{"docs/spec.md"}, Legacy: &tree.Legacy{},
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

// leftOpen adds a check without a command that a conversion brought in.
func leftOpen(list, review string) func(*tree.Tree) {
	return func(t *tree.Tree) {
		c, b := fact.Check{ID: "c2", Class: "ci", Text: "it works"}, t.ByID["alpha/01"]
		check(c)(t)
		b.Events = append(slices.Clone(b.Events), fact.Event{Kind: fact.KCheckChange, Basis: fact.Imported, Change: &fact.CheckChange{Check: "c2", New: c.Hash(), List: list, Review: review}})
	}
}

var blindCheck = fact.Check{ID: "c2", Class: "ci", Run: "! grep -q 'x|zzz' src/<name>.txt", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}

var (
	nextDoorCheck = fact.Check{ID: "c2", Class: "host", Run: `test -s x/a.go && cd "${FAR:-../far}" && make`, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
	linuxCheck    = fact.Check{ID: "c2", Class: "host", Run: "test -s x/a.go && date -d yesterday", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
	goRunCheck    = fact.Check{ID: "c2", Class: "ci", Run: "go run ./x", Expect: []fact.Expect{{Kind: "exit", Value: "1"}}}
)

// closedOn closes a brief on a check that was there.
func closedOn(c fact.Check) func(*tree.Tree) {
	return func(t *tree.Tree) {
		c.ID = "c1"
		t.ByID["alpha/04"].Checks[0] = c
		if t.Base != nil {
			t.Base.ByID["alpha/04"].Checks[0] = c
			t.Base.ByID["alpha/04"].State.Status = fact.Implemented
		}
	}
}

// clean is a small repository in which every rule has something to look at and nothing to say.
func clean() *tree.Tree {
	s := &tree.Stream{Name: "alpha", Path: "docs/streams/alpha", Status: "active", Priority: "P1", Spec: "docs/spec.md",
		Meta: m{"stream": "alpha", "status": "active", "priority": "P1", "spec": "docs/spec.md"}}
	secret := &tree.Stream{Name: "example-track-private", Path: "docs/streams/example-track-private", Status: "parked",
		Meta: m{"stream": "example-track-private", "status": "parked"}}
	old := &tree.Stream{Name: "gone", Path: "docs/archive/gone"}
	t := &tree.Tree{Now: now, Repo: "org/here", ByID: map[fact.ID]*tree.Brief{}, Git: &tree.Git{Delivered: map[fact.ID][]*tree.Commit{}, Touched: map[string]*tree.Commit{"x/a.go": {Hash: "aaa", At: ago(5)}}},
		Streams: []*tree.Stream{s, secret}, Archived: []*tree.Stream{old},
		Config: &tree.Config{Humans: map[string]fact.Actor{"ann": {Login: "ann", UID: 7}}, StreamCap: 1},
		Paths: map[string]tree.PathKind{"x/a.go": tree.File, "docs/streams/alpha/verify.d/ok.sh": tree.Exec, "docs/streams/alpha/verify.d/plain.sh": tree.File,
			"docs/roadmap/drives/push.yaml": tree.File, "docs/roadmap/drives/push.md": tree.File,
			"docs/reports/daily/" + on(9) + "/opmetrics.json": tree.File, "docs/reports/daily/" + on(1) + "/opmetrics.json": tree.File},
		Docs: []*tree.Doc{{Path: "docs/spec.md", State: "approved", Links: []tree.Link{{Line: 3, Target: "spec.md", OK: fact.Pass}}},
			{Path: "docs/notes.md", Links: []tree.Link{{Line: 1, Target: "streams/findings/F-01.md", Text: "F-01", OK: fact.Pass}}},
			{Path: "CLAUDE.md", Words: 100}},
	}
	t.Reg = tree.Registers{Cell: "cell", Self: "here", Aliases: map[string]tree.Alias{"here": {Repo: "org/here", Cell: "cell"}, "far": {Repo: "org/far", Cell: "cell"}},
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
	{name: "examples left out", rule: "examples-left-out", subject: "docs/streams/alpha/runs", key: tree.ExamplesFile, do: func(t *tree.Tree) {
		t.Paths["docs/streams/alpha/runs/"+tree.ExamplesFile], t.Paths["docs/streams/alpha/runs/a.md"] = tree.File, tree.File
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
	{name: "measures nothing", rule: "brief-schema", subject: "alpha/01", key: "measures", do: setMeta("alpha/01", "measures", "")},
	{name: "v4 that an old reader takes for its own", rule: "brief-schema", subject: "alpha/01", key: "reader-requirements", do: setMeta("alpha/01", "schema", "brief-v4", "reader-requirements", m{"schema": "reader-requirements-v1", "required": []any{}})},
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
	{name: "typed off the card", rule: "brief-schema", subject: "alpha/01", key: "holds", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Holds = []tree.Hold{{ID: "A5", Why: "ask", Typed: true}}
	}},
	{name: "typed with an id nobody can type", rule: "brief-schema", subject: "alpha/02", key: "holds", do: func(t *tree.Tree) {
		t.ByID["alpha/02"].Gate = "human"
		t.ByID["alpha/02"].Holds = []tree.Hold{{ID: "the log", Why: "ask", OnCard: true, Typed: true}}
	}},
	{name: "two holds of one id", rule: "brief-schema", subject: "alpha/01", key: "holds", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Holds = []tree.Hold{{ID: "Q1", Why: "ask"}, {ID: "q1", Why: "more"}}
	}},
	{name: "unreadable budget", rule: "brief-schema", subject: "alpha/01", key: "budget", do: setMeta("alpha/01", "budget", "a lot")},
	{name: "readers nobody can read", rule: "brief-schema", subject: "alpha/01", key: "reader-requirements", do: setMeta("alpha/01", "schema", "brief-v4", "reader-requirements", "banana")},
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
	{name: "mission without its version", rule: "stream-schema", subject: alpha, key: "mission.version", do: func(t *tree.Tree) { t.Streams[0].Meta["mission"] = m{"outcome": "It holds."} }},
	{name: "mission of another version", rule: "stream-schema", subject: alpha, key: "mission.version", do: func(t *tree.Tree) { t.Streams[0].Meta["mission"] = m{"outcome": "It holds.", "version": 2} }},
	{name: "check that reads past the inputs", rule: "check-inputs", subject: "alpha/01", key: "c2", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Inputs = []string{"x/b/"}
		check(fact.Check{ID: "c2", Class: "ci", Run: "cat x/a.go"})(t)
	}},
	{name: "unknown tag", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "ci", Run: "x", Tags: []string{"mutations"}})},
	{name: "unknown class", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "vibes"})},
	{name: "environment of another class", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "ci", Env: "host", Run: "x"})},
	{name: "service without its address", rule: "check-address", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "service", Env: "service:disposable-postgres", Run: "x"})},
	{name: "new service without its address", rule: "check-address-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "service", Env: "service:disposable-postgres", Run: "x"})},
	{name: "check that asks for a credential", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "service", Env: "service:db:HOME", Run: "x"})},
	{name: "pattern that does not compile", rule: "check-decidable", subject: "alpha/01", key: "checks", do: check(fact.Check{ID: "c2", Class: "ci", Run: "x", Expect: []fact.Expect{{Kind: "stdout", Op: "regex", Value: "("}}})},
	{name: "check that names a repository its readers may not know", rule: "check-schema", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "ci", Run: "x", Repos: []string{"o/secret"}})},
	{name: "check that would lay another repository over this one", rule: "check-schema", subject: "alpha/01", key: "c2", do: func(t *tree.Tree) {
		t.Repo = "o/here"
		check(fact.Check{ID: "c2", Class: "ci", Run: "x", Repos: []string{"o/here"}})(t)
	}},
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

	{name: "number of v4 in an older brief", rule: "brief-identity", subject: "alpha/01", key: "brief", do: setMeta("alpha/01", "schema", "brief-v2", "brief", "cell:here:alpha:b-01")},
	{name: "number of old in a v4 brief", rule: "brief-identity", subject: "alpha/01", key: "brief", do: setMeta("alpha/01", "schema", "brief-v4", "brief", "cell:here:alpha:01")},
	{name: "work gone to a repository nobody lists", rule: "ref-resolves", subject: "docs/streams/graph-repos.yaml", key: "lost", unknown: true, do: func(t *tree.Tree) {
		state("alpha/01", fact.Withdrawn)(t)
		t.ByID["alpha/01"].Withdrawal = &tree.Withdrawal{SupersededBy: []string{"cell:lost:x:01"}}
	}},
	{name: "a withdrawal with a context", rule: "ended-form", subject: "alpha/01", key: "withdrawal-context", do: func(t *tree.Tree) {
		state("alpha/01", fact.Withdrawn)(t)
		setMeta("alpha/01", "schema", "brief-v3", "withdrawal-context", m{"path": "docs/none.json", "digest": "sha256:0"})(t)
	}},
	{name: "a row that cites a rule", rule: "ended-form", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "ci", Run: "DR-a/r-1", Text: "holds rule `DR-a/r-1`"})},
	{name: "dependency on nothing", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha/77", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/77"} }},
	{name: "unknown alias", rule: "ref-resolves", subject: "alpha/01", key: "gates lost:x/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Gates = []fact.Edge{{Ref: "lost:x/01"}} }},
	{name: "dependency on itself", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/01"} }},
	{name: "repository without a checkout", rule: "ref-resolves", subject: "docs/streams/graph-repos.yaml", key: "far", unknown: true, do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"far:x/01"} }},
	{name: "requirement nobody made", rule: "ref-resolves", subject: "alpha/01", key: "REQ-never-asked-for", do: func(t *tree.Tree) { t.ByID["alpha/01"].Satisfies = []string{"REQ-never-asked-for"} }},
	{name: "decision nobody took", rule: "ref-resolves", subject: "alpha/01", key: "design", do: func(t *tree.Tree) { t.ByID["alpha/01"].Design = "DR-never-decided" }},
	{name: "milestone nobody declared", rule: "milestone-resolves", subject: "alpha/01", key: "alpha:m-02@1", do: func(t *tree.Tree) { t.ByID["alpha/01"].Milestones = []string{"alpha:m-02@1"} }},
	{name: "milestone of a repository nobody knows", rule: "milestone-resolves", subject: "alpha/01", key: "lost:x:m-01@1", do: func(t *tree.Tree) { t.ByID["alpha/01"].Milestones = []string{"lost:x:m-01@1"} }},
	{name: "milestone of another cell", rule: "milestone-resolves", subject: "alpha/01", key: "else:here:alpha:m-01@1", do: func(t *tree.Tree) { t.ByID["alpha/01"].Milestones = []string{"else:here:alpha:m-01@1"} }},
	{name: "dependency on another cell", rule: "ref-resolves", subject: "alpha/01", key: "depends else:here:alpha:02", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"else:here:alpha:02"} }},
	{name: "one milestone in two versions", rule: "milestone-resolves", subject: "alpha/01", key: "here:alpha:m-01@2", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Milestones = []string{"alpha:m-01@1", "here:alpha:m-01@2"}
	}},
	{name: "milestone of a repository that is not checked out", rule: "milestone-resolves", subject: "alpha/01", key: "far:x:m-01@1", unknown: true, do: func(t *tree.Tree) { t.ByID["alpha/01"].Milestones = []string{"far:x:m-01@1"} }},
	{name: "one dependency in two spellings", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha:b-02", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/02", "alpha:b-02"} }},
	{name: "only the later brief names it", rule: "one-sided", subject: "alpha/01", key: "depends alpha/02", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha/02"} }},
	{name: "only the earlier brief names it", rule: "one-sided", subject: "alpha/02", key: "unblocks alpha/01", do: func(t *tree.Tree) { t.ByID["alpha/02"].Unblocks = []string{"alpha/01"} }},
	{name: "dependency on a milestone", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha:m-01@1", do: func(t *tree.Tree) { t.ByID["alpha/01"].Depends = []string{"alpha:m-01@1"} }},
	{name: "dependency on an earlier version", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha/02@1", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Depends, t.ByID["alpha/02"].Revision = []string{"alpha/02@1"}, 2
	}},
	{name: "dependency on a later version", rule: "ref-resolves", subject: "alpha/01", key: "depends alpha/02@3", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Depends, t.ByID["alpha/02"].Revision = []string{"alpha/02@3"}, 2
	}},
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

	{name: "status nobody defined", rule: "table-agreement", subject: alpha, key: "01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Legacy.Status = "nearly" }},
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
	{name: "delivered next door", rule: "landed", subject: "alpha/02", key: "next-door", do: func(t *tree.Tree) {
		t.NextDoorBy(func() (map[fact.ID][]tree.Landing, []string) {
			return map[fact.ID][]tree.Landing{"alpha/02": {{Cite: tree.Cite{Repo: "o/far", PR: 9}, Hash: "abc"}}}, nil
		})
	}},
	{name: "nobody could look next door", rule: "landed", subject: "docs/streams/graph-repos.yaml", unknown: true, do: func(t *tree.Tree) {
		t.NextDoorBy(func() (map[fact.ID][]tree.Landing, []string) { return nil, []string{"no clone"} })
	}},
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
	{name: "work traced to its requirement", rule: "requirement-traced", subject: "docs/streams/requirements", key: "satisfies", do: func(t *tree.Tree) {
		t.ByID["alpha/01"].Satisfies = []string{"REQ-keep-it-whole"}
	}},
	{name: "work that serves nothing named", rule: "untraced-brief", subject: "alpha/01", key: "satisfies", do: func(t *tree.Tree) { t.Streams[0].Traced = true }},
	{name: "requirement nobody works on", rule: "requirement-waits", subject: req, do: func(t *tree.Tree) {
		for _, b := range t.ByID {
			b.Meta["outcome"] = "none"
		}
	}},
	{name: "deploy of unverified work", rule: "deploy-ready", subject: dep, key: "brief", do: func(t *tree.Tree) { set(t.Reg.Deploys, 0, "brief", "alpha/02") }},
	{name: "runbook without a drill", rule: "deploy-ready", subject: back, key: "drills", do: func(t *tree.Tree) { t.Reg.Deploys[1].Drills = 0 }},
	{name: "drill nobody held", rule: "drill-missing", subject: back, do: func(t *tree.Tree) { t.Reg.Deploys[1].Undrilled = 1 }},
	{name: "drive plan without its drive", rule: "drive-manifest", subject: "docs/roadmap/drives/other.md", do: func(t *tree.Tree) { t.Paths["docs/roadmap/drives/other.md"] = tree.File }},
	{name: "order that does not read", rule: "order-reads", subject: "docs/orders/x.yaml", key: "order", do: order("x.yaml", "kind: allow\n")},
	{name: "order under another ending", rule: "order-reads", subject: "docs/orders/x.yml", key: "order", do: order("x.yml", orderFor("org/here:alpha/01"))},
	{name: "folder among the orders", rule: "order-reads", subject: "docs/orders/old", key: "order", do: func(t *tree.Tree) { t.Paths["docs/orders/old"] = tree.Dir }},
	{name: "order about no brief", rule: "order-reads", subject: "docs/orders/x.yaml", key: "org/here:alpha/66", do: order("x.yaml", orderFor("org/here:alpha/66"))},
	{name: "order about no stream", rule: "order-reads", subject: "docs/orders/x.yaml", key: "org/here:nowhere/*", do: order("x.yaml", orderFor("org/here:nowhere/*"))},
	{name: "drive for nothing", rule: "drive-refs", subject: drive, key: "alpha/66", do: func(t *tree.Tree) { set(t.Reg.Drives, 0, "items", []any{m{"brief": "alpha/66"}}) }},

	{name: "nothing to check", rule: "no-check", subject: "alpha/01", do: func(t *tree.Tree) { t.ByID["alpha/01"].Checks = nil }},
	{name: "check without a command", rule: "check-decidable", subject: "alpha/01", key: "checks", do: check(fact.Check{ID: "c2", Class: "ci", Text: "it works"})},
	{name: "new check without a command", rule: "check-decidable-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "ci", Text: "it works"})},
	{name: "part a reviewed list left open", rule: "check-decidable", subject: "alpha/01", key: "checks", base: true, do: leftOpen("list", "review")},
	{name: "part a list left open unread", rule: "check-decidable-new", subject: "alpha/01", key: "c2", base: true, do: leftOpen("list", "")},
	{name: "check only a reader can decide", rule: "check-decidable", subject: "alpha/01", key: "checks", do: check(fact.Check{ID: "c2", Class: "ci", Run: "ls", Text: "looks right"})},
	{name: "new check only a reader can decide", rule: "check-decidable-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "ci", Run: "ls", Text: "looks right"})},
	{name: "script that is not there", rule: "check-script", subject: "alpha/01", key: "c2", do: script("no.sh")},
	{name: "new check that hides its result", rule: "check-hides-new", subject: "alpha/01", key: "c2", base: true, do: check(fact.Check{ID: "c2", Class: "ci", Run: "make x; echo $?", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})},
	{name: "new check whose words prove nothing", rule: "check-blind-new", subject: "alpha/01", key: "c2", base: true, do: check(blindCheck)},
	{name: "brief closed on a check that proves nothing", rule: "check-blind-new", subject: "alpha/04", key: "c1", base: true, do: closedOn(blindCheck)},
	{name: "new check that hides its neighbour", rule: "check-neighbour-new", subject: "alpha/01", key: "c2", base: true, do: check(nextDoorCheck)},
	{name: "brief closed on a check that hides its neighbour", rule: "check-neighbour-new", subject: "alpha/04", key: "c1", base: true, do: closedOn(nextDoorCheck)},
	{name: "new check for Linux only", rule: "check-linux-new", subject: "alpha/01", key: "c2", base: true, do: check(linuxCheck)},
	{name: "brief closed on a check for Linux only", rule: "check-linux-new", subject: "alpha/04", key: "c1", base: true, do: closedOn(linuxCheck)},
	{name: "new check that wants go run to fail", rule: "check-go-run-new", subject: "alpha/01", key: "c2", base: true, do: check(goRunCheck)},
	{name: "brief closed on a check that wants go run to fail", rule: "check-go-run-new", subject: "alpha/04", key: "c1", base: true, do: closedOn(goRunCheck)},
	{name: "script that cannot run", rule: "check-script", subject: "alpha/01", key: "c2", do: script("plain.sh")},
	{name: "cluster check without a script", rule: "cluster-probe", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "cluster", Run: "kubectl get pods", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})},
	{name: "cluster check nobody can run", rule: "cluster-probe", subject: "alpha/01", key: "c2", do: check(fact.Check{ID: "c2", Class: "cluster", Run: "sh probe-other.sh", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})},
	{name: "listed script that is not here", rule: "cluster-probe-list", subject: "docs/streams/.pod-probes", key: "probes", do: func(t *tree.Tree) { t.Reg.Probes = []string{"docs/streams/alpha/verify.d/ok.sh", "bare.sh"} }},
	{name: "file that never came", rule: "files-missing", subject: "alpha/03", key: "files", do: func(t *tree.Tree) { t.ByID["alpha/03"].Files = []string{"x/a.go", "x/b.go"} }},

	{name: "files on a risk path", rule: "risk-files-crossread", subject: "alpha/01", key: "risk", do: func(t *tree.Tree) { t.ByID["alpha/01"].Files = []string{"docs/a.md", "secrets/key"} }},
	{name: "no files to compare", rule: "risk-files-crossread", subject: "alpha/01", key: "files", unknown: true, do: func(t *tree.Tree) { t.ByID["alpha/01"].Files = nil }},

	{name: "board edited by hand", rule: "generated-edited", subject: "STATUS.md", base: true, do: func(t *tree.Tree) { t.Changed = []string{"STATUS.md"} }},
	{name: "brief table edited by hand", rule: "generated-edited", subject: "docs/streams/alpha/README.md", key: "briefs", base: true, do: table("| 01 | Mine | 0 | S | in-progress |  |  |")},
	{name: "brief table that does not read", rule: "generated-edited", subject: "docs/streams/alpha/README.md", key: "briefs", base: true, do: func(t *tree.Tree) {
		table("| 01 |")(t)
		t.ReadBy(func(string) ([]byte, error) { return nil, errors.New("gone") })
	}},
	{name: "new guard that nobody saw refuse", rule: "guard-unproven", subject: "alpha/01", key: "mutation", base: true, do: change([]string{"tools/desk/"}, "docs/streams/alpha/brief-01-x.md", "tools/desk/cmd/x/main.go")},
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
	{name: "spec that leads nowhere", rule: "spec-route", subject: "docs/spec.md", key: "routes-to", do: func(t *tree.Tree) { t.Docs[0].Lost = true }},
	{name: "nobody measured the load", rule: "opmetrics-stale", subject: "docs/reports/daily/" + on(9) + "/opmetrics.json", key: "date", do: func(t *tree.Tree) {
		delete(t.Paths, "docs/reports/daily/"+on(1)+"/opmetrics.json")
	}},
	{name: "too long to read", rule: "word-budget", subject: "CLAUDE.md", do: func(t *tree.Tree) { t.Docs[2].Words = 9000 }},
}

// table is a change of the brief table of alpha from an empty one to one with a row.
func table(row string) func(*tree.Tree) {
	return func(t *tree.Tree) {
		p, head := "docs/streams/alpha/README.md", "<!-- statusgen:briefs:begin -->\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n"
		page := func(row string) func(string) ([]byte, error) {
			return func(string) ([]byte, error) { return []byte(head + row + "\n<!-- statusgen:briefs:end -->\n"), nil }
		}
		t.Streams[0].Native = true
		t.Changed = []string{p}
		t.ReadBy(page(row))
		if t.Base != nil {
			t.Base.Paths[p] = tree.File
			t.Base.ReadBy(page(""))
		}
	}
}

func orderFor(item string) string {
	return "kind: hold\nitems: [\"" + item + "\"]\nuntil: {closed: \"org/far#1\"}\nwhy: It waits.\n"
}

func order(name, text string) func(*tree.Tree) {
	return func(t *tree.Tree) {
		t.Paths["docs/orders"], t.Paths["docs/orders/"+name] = tree.Dir, tree.File
		t.ReadBy(func(string) ([]byte, error) { return []byte(text), nil })
	}
}

// What an order may name: work that exists here, any work elsewhere; and the page that explains the
// folder is none.
func TestOrdersThatRead(t *testing.T) {
	for name, text := range map[string]string{"x.yaml": orderFor("org/here:alpha/01"), "all.yaml": orderFor("org/here:alpha/*"),
		"far.yaml": orderFor("org/far:gone/66"), "pr.yaml": orderFor("org/here#3"), "README.md": "# Orders"} {
		tr := clean()
		order(name, text)(tr)
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == "order-reads" {
				t.Errorf("%s: %s", name, f.Msg)
			}
		}
	}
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

func TestInputs(t *testing.T) {
	for _, c := range []struct {
		inputs    []string
		run, want string
	}{
		{nil, "cat x/a.go", ""},
		{[]string{}, "cat x/a.go", "inputs"},
		{[]string{"x/a.go"}, "cat x/a.go y/new.go", ""},
		{[]string{"x/"}, "cd x && cat a.go", ""},
		{[]string{"x/a.go"}, "ls x", ""},
		{[]string{"y/"}, "cd x && cat a.go", "c2 c2"},
		{[]string{"x/a.go"}, "go test ./y/...", "c2"},
		{[]string{"x/a.go"}, "x --lint docs/streams/alpha", ""},
		{[]string{"x/*.go"}, "cat y/b.go", "inputs"},
		{[]string{"/x/a.go"}, "true", "inputs"},
		{[]string{"../x"}, "true", "inputs"},
		{[]string{"STATUS.md", "y/"}, "cat x/a.go", "inputs c2"},
		{[]string{"y/"}, "git -C y grep -q z -- b.go", ""},
		{[]string{"x/a.go"}, "git -C y grep -q z -- b.go", "c2 c2"},
		{[]string{"y/"}, "go -C y run . <x/a.go", "c2"},
		{[]string{"x/a.go"}, `git -C "$(git rev-parse --show-toplevel)" grep -q z -- y/b.go`, "c2"},
		{[]string{"x/a.go"}, `t=$(git rev-parse --show-toplevel); git -C "$t" grep -q z -- y/b.go`, "c2"},
	} {
		tr := clean()
		tr.Paths["x"], tr.Paths["y"], tr.Paths["y/b.go"] = tree.Dir, tree.Dir, tree.File
		b := tr.ByID["alpha/01"]
		b.Inputs = c.inputs
		check(fact.Check{ID: "c2", Class: "ci", Run: c.run, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})(tr)
		var got []string
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == "check-inputs" && f.Key != "c1" { // c1 is the check of the clean tree
				got = append(got, f.Key)
			}
		}
		slices.Sort(got)
		want := strings.Fields(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q, %q: %q, want %q", c.inputs, c.run, got, want)
		}
	}
}

func TestMission(t *testing.T) {
	tr := clean()
	tr.Streams[0].Meta["mission"] = m{"version": 1, "outcome": "It holds.", "success": []any{m{"criterion": "it does", "evidence": []any{"x/a.go"}}}}
	for _, f := range tree.Run(tr, Table) {
		if f.Rule == "stream-schema" {
			t.Errorf("%v", f)
		}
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

// TestNoSpellingEscapesARule: each word asks for something else, which is missing here. In capitals it is
// asked for just the same, or the spelling is itself the problem.
func TestNoSpellingEscapesARule(t *testing.T) {
	deploy := func(key, drop string) func(*tree.Tree, string) {
		return func(t *tree.Tree, v string) { set(t.Reg.Deploys, 0, key, v); delete(t.Reg.Deploys[0].Fields, drop) }
	}
	for _, c := range []struct {
		word, rule, subject, key string
		say                      func(*tree.Tree, string)
	}{
		{"none-accepted", "register-schema", dep, "rollback-approver", deploy("rollback", "")},
		{"deploy", "register-schema", dep, "environment", deploy("kind", "environment")},
		{"deploy", "register-schema", dep, "authority", deploy("kind", "authority")},
		{"runbook", "register-schema", "docs/streams/deploys/RUNBOOK-bring-it-back.md", "cadence", func(t *tree.Tree, v string) {
			set(t.Reg.Deploys, 1, "kind", v)
			delete(t.Reg.Deploys[1].Fields, "cadence")
		}},
		{"satisfied", "register-schema", req, "satisfied-by", func(t *tree.Tree, v string) { set(t.Reg.Requirements, 0, "status", v) }},
		{"accepted", "requirement-waits", req, "briefs", func(t *tree.Tree, v string) {
			set(t.Reg.Requirements, 0, "status", v)
			for _, b := range t.ByID {
				b.Satisfies = nil
				delete(b.Meta, "outcome")
			}
		}},
		{"recurring", "finding-recurring", fSlow, "control", func(t *tree.Tree, v string) { both(finding("class", v), finding("control", ""))(t) }},
		{"decision-needed", "intake-waits", "docs/streams/intake/new/I-something-new.md", "decision-issue", func(t *tree.Tree, v string) { set(t.Reg.Intake, 0, "disposition", v) }},
		{"human", "brief-schema", "alpha/01", "gate-why", func(t *tree.Tree, v string) { setMeta("alpha/01", "gate", v)(t) }},
		{"yes", "brief-schema", "alpha/01", "gate", func(t *tree.Tree, v string) {
			t.ByID["alpha/01"].Meta["risk"] = m{"regulatory": "no", "customer": "no", "irreversible": v, "sensitive-data": "no"}
		}},
		{"active", "stream-schema", "docs/streams/alpha/README.md", "priority", func(t *tree.Tree, v string) { t.Streams[0].Meta["status"] = v; delete(t.Streams[0].Meta, "priority") }},
		{"active", "drive-refs", drive, "zeta", func(t *tree.Tree, v string) {
			set(t.Reg.Drives, 0, "state", v)
			set(t.Reg.Drives, 0, "items", []any{m{"stream": "zeta"}})
		}},
	} {
		for _, v := range []string{c.word, strings.ToUpper(c.word), strings.ToUpper(c.word[:1]) + c.word[1:], " " + c.word + " "} {
			tr := clean()
			c.say(tr, v)
			if fs := tree.Run(tr, Table); !slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == c.rule && subject(f) == c.subject && f.Key == c.key }) {
				t.Errorf("%s: %q asks for no %s: %v", c.rule, v, c.key, fs)
			}
		}
	}
	for key, v := range map[string]any{"schema": "Brief-v3", "gate": "humen", "blocked-by": "Env", "exec-tier": "Strong", "delivery": []any{m{"in": "o/n#4", "covers": "most"}},
		"risk": m{"regulatory": "no", "customer": "no", "irreversible": "maybe", "sensitive-data": "no"}} {
		tr := clean()
		tr.ByID["alpha/01"].Meta[key] = v
		if fs := tree.Run(tr, Table); !slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == "brief-schema" && strings.HasPrefix(f.Key, key) }) {
			t.Errorf("%s: %v is taken for a word that the list has: %v", key, v, fs)
		}
	}
}

// TestWhatTheSpecsAskOfLint holds findings that look like others and are none, and the words that
// the specs want in a finding.
func TestWhatTheSpecsAskOfLint(t *testing.T) {
	said := func(rule string, edit func(*tree.Tree)) (out []string) {
		tr := clean()
		edit(tr)
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == rule {
				out = append(out, subject(f)+" "+f.Msg)
			}
		}
		return out
	}
	garble := func(i int) func(*tree.Tree) {
		return func(t *tree.Tree) { set(t.Reg.Findings, i, "ack", "yes real") }
	}
	if got := said("register-schema", garble(0)); got != nil { // registers-v1, 4.4
		t.Errorf("the ack of a settled finding: %q", got)
	}
	if got := said("register-schema", garble(1)); len(got) != 1 {
		t.Errorf("the ack of an open finding: %q", got)
	}
	untraced := func(edit func(*tree.Tree)) []string {
		return said("untraced-brief", func(t *tree.Tree) { t.Streams[0].Traced = true; edit(t) })
	}
	if got := untraced(func(*tree.Tree) {}); len(got) != 3 || !strings.HasPrefix(got[0], "alpha/01 ") { // registers-v1, 6.5: not the one at todo
		t.Errorf("untraced: %q", got)
	}
	if got := untraced(func(t *tree.Tree) { t.ByID["alpha/01"].Satisfies = []string{"far:REQ-of-others"} }); len(got) != 2 {
		t.Errorf("one of them traced: %q", got)
	}
	raw, err := os.ReadFile("../../spec/brief-v1.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(raw), "### 3.5 Schema versions")
	got := said("brief-schema", func(t *tree.Tree) {
		setMeta("alpha/01", "schema", "brief-v9")(t)
		t.Reg.Pins = append(t.Reg.Pins, tree.Pin{Artifact: "statusgen", Tag: "v1"})
	})
	if len(got) != 1 || !strings.Contains(got[0], `"brief-v9"`) || !strings.Contains(got[0], ".assay-versions pins statusgen v1") {
		t.Fatalf("a schema of a later build: %q", got)
	}
	for _, s := range Schemas {
		if !strings.Contains(table, "| `schemas/"+s.Name+".json` | "+cmp.Or(s.Since, "unreleased")) || !strings.Contains(got[0], s.Name+" (since "+cmp.Or(s.Since, "no release yet")+")") {
			t.Errorf("%s since %q: the message is %q", s.Name, s.Since, got[0])
		}
	}
}

// A check that hides its exit is refused when it is new and expects nothing else.
// Each part of a park that is missing or cannot be read is a problem, and the finding stays open.
func TestHalfAParkKeepsNothingQuiet(t *testing.T) {
	said := func(edit func(*tree.Tree)) (problems []string, open bool) {
		tr := clean()
		park(-30)(tr)
		tr.Reg.Findings[1].Date = ago(9)
		edit(tr)
		for _, f := range tree.Run(tr, Table) {
			switch f.Rule {
			case "register-schema":
				problems = append(problems, f.Key)
			case "finding-standing":
				open = f.Key == "open"
			}
		}
		return problems, open
	}
	if p, open := said(func(*tree.Tree) {}); len(p) > 0 || open {
		t.Errorf("a whole park: %q, open %v", p, open)
	}
	for _, c := range [][2]string{{"parked-until", ""}, {"parked-until", "next week"}, {"parked-by", ""}, {"parked-by", "the desk"},
		{"parked-by", "human:<name>"}, {"parked-by", "on-behalf-of human:ann"}, {"parked-reason", ""}, {"parked-reason", " "}} {
		if p, open := said(func(t *tree.Tree) { set(t.Reg.Findings, 1, c[0], c[1]) }); !slices.Equal(p, []string{c[0]}) || !open {
			t.Errorf("%s %q: problems %q, open %v", c[0], c[1], p, open)
		}
	}
}

func TestClusterProbes(t *testing.T) {
	b := &tree.Brief{Checks: []fact.Check{{ID: "1", Class: "cluster", Run: "sh k8s/probe-a.sh --all"}, {ID: "2", Class: "ci", Run: "ls"}}}
	probes(&tree.Tree{Reg: tree.Registers{Probes: []string{"k8s/probe-a.sh"}}}, b, func(key, f string, a ...any) { t.Errorf("%s: "+f, append([]any{key}, a...)...) })
}

// A rule about commands holds for a command whatever class its check has: one that a class escaped
// would let the command through as that class.
func TestNoClassEscapesTheRulesOfCommands(t *testing.T) {
	zero := []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	places := map[string][]fact.Check{ // where a command runs, and every way to write a check that does
		"":        {{Class: "ci"}, {Class: "host"}, {Class: "service", Env: "service:db:DEVENV_PGHOST"}, {Class: "model"}, {Class: "model", Env: "host"}, {Class: "model", Env: "service:db:DEVENV_PGHOST"}},
		"host":    {{Class: "host"}, {Class: "service", Env: "service:db:DEVENV_PGHOST"}, {Class: "model"}, {Class: "model", Env: "host"}},
		"cluster": {{Class: "host", Needs: []string{"cluster"}}, {Class: "service", Env: "service:db:DEVENV_PGHOST", Needs: []string{"cluster"}}, {Class: "model", Needs: []string{"cluster"}}, {Class: "cluster"}, {Class: "host", Env: "cluster:dev"}, {Class: "service", Env: "cluster:dev"}, {Class: "cluster", Env: "cluster:dev"}, {Class: "model", Env: "cluster:dev"}},
	}
	for rule, c := range map[string]struct {
		bad   func(*fact.Check)
		where []string
	}{
		"check-decidable-new": {func(c *fact.Check) { c.Run, c.Timeout = "make x", "soon" }, []string{"", "cluster"}},
		"check-hides-new":     {func(c *fact.Check) { c.Run = "make x; true" }, []string{"", "cluster"}},
		"check-blind-new":     {func(c *fact.Check) { c.Run = blindCheck.Run }, []string{"", "cluster"}},
		"check-go-run-new":    {func(c *fact.Check) { c.Run, c.Expect = goRunCheck.Run, goRunCheck.Expect }, []string{"", "cluster"}},
		"check-neighbour-new": {func(c *fact.Check) { c.Run = nextDoorCheck.Run }, []string{"", "cluster"}},
		"check-linux-new":     {func(c *fact.Check) { c.Run = linuxCheck.Run }, []string{"host", "cluster"}},
		"check-script":        {func(c *fact.Check) { c.Run = "docs/streams/alpha/verify.d/none.sh" }, []string{"", "cluster"}},
		"check-inputs":        {func(c *fact.Check) { c.Run = "cat src/a.go" }, []string{"", "cluster"}},
		"cluster-probe":       {func(c *fact.Check) { c.Run = "kubectl get pods" }, []string{"cluster"}},
	} {
		for _, where := range c.where {
			for _, k := range places[where] {
				k.ID, k.Expect, k.Text = "c2", zero, "is it so?"
				c.bad(&k)
				tr := clean()
				tr.Base = clean()
				if rule == "check-inputs" {
					tr.Paths["src/a.go"], tr.ByID["alpha/01"].Inputs = tree.File, []string{"docs/spec.md"}
				}
				check(k)(tr)
				if !slices.ContainsFunc(tree.Run(tr, Table), func(f tree.Finding) bool { return f.Rule == rule && f.Key == "c2" }) {
					t.Errorf("%s lets %q pass as class %s in %q", rule, k.Run, k.Class, k.Env)
				}
			}
		}
	}
}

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

// A check that was there stays as it is until the brief closes on it.
func TestCommandsThatWereThere(t *testing.T) {
	for rule, c := range map[string]fact.Check{"check-blind-new": blindCheck, "check-neighbour-new": nextDoorCheck, "check-linux-new": linuxCheck, "check-go-run-new": goRunCheck} {
		for name, do := range map[string]func(*tree.Tree){
			"unchanged":   func(t *tree.Tree) { check(c)(t.Base) },
			"converted":   func(t *tree.Tree) { leftOpenAs(t, c) },
			"read by one": func(t *tree.Tree) { t.ByID["alpha/01"].Checks[1].Class = "human" },
		} {
			tr := clean()
			tr.Base = clean()
			check(c)(tr)
			do(tr)
			if fs := tree.Run(tr, Table); slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == rule }) {
				t.Errorf("%s: %v", name, fs)
			}
		}
	}
}

// A check of class ci always runs on Linux, and a program that was built keeps its exit code.
func TestCommandsThatAreFine(t *testing.T) {
	x := func(of ...string) (out []fact.Expect) {
		for e := range slices.Chunk(of, 3) {
			out = append(out, fact.Expect{Kind: e[0], Op: e[1], Value: e[2]})
		}
		return out
	}
	for _, c := range []struct {
		class, run string
		expect     []fact.Expect
		want       string
	}{
		{"ci", linuxCheck.Run, x("exit", "", "0"), ""},
		{"host", linuxCheck.Run, x("exit", "", "0"), "check-linux-new"},
		{"host", "sed -i.bak s/a/b/ f", x("exit", "", "0"), ""},
		{"ci", "go run ./x", x("exit", "", "0"), ""},
		{"ci", "go run ./x", x("exit", "<=", "0"), ""},
		{"ci", "go run ./x", x("exit", ">=", "1"), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", ">=", "0"), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", "<=", "1"), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", "", "5"), "check-go-run-new"},
		{"ci", "go run ./x", x("stdout", "contains", "exit status 5"), ""},
		{"ci", "go run ./x; echo rc=$?", x("lines", "contains", "rc=5"), "check-go-run-new"},
		{"ci", "go run ./x; echo exit $?", x("stdout", "regex", `(?m)^exit [1-9]$`), "check-go-run-new"},
		{"ci", "go run ./x; echo rc=$?", x("lines", "contains", "rc=0"), ""},
		{"ci", "go run ./x; echo rc=$?", x("lines", "excludes", "rc=1"), ""},
		{"ci", "go build -o x ./x && ./x", x("exit", "", "5"), ""},
		{"ci", "go run ./x", x("exit", "", "1", "output", "contains", "FAIL: no such namespace"), ""},
		{"ci", "go run ./x | grep -c refused", x("exit", ">=", "1", "stdout", ">=", "1"), ""},
		{"ci", "go run ./x", x("output", "regex", "(?i)refused", "exit", "", "1"), ""},
		{"ci", "go run ./x", x("exit", "", "1", "lines", "contains", "refused"), ""},
		{"ci", "go run ./x", x("exit", "", "1", "jsonpath", "==", "fail"), ""},
		{"ci", "go run ./x", x("exit", "", "1", "stdout", "regex", `^\s*$`), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", "", "1", "file:want.txt", "contains", "refused"), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", "", "1", "output", "regex", `x\.go|refused`), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", "", "1", "output", "excludes", "panic"), "check-go-run-new"},
		{"ci", "go run ./x | grep -c refused", x("exit", "", "1", "stdout", "==", "0"), "check-go-run-new"},
		{"ci", "go run ./x 2>&1", x("exit", "", "1", "lines", ">=", "1"), "check-go-run-new"},
		{"ci", "go run ./x", x("exit", "", "1", "output", "contains", "exit status 1"), "check-go-run-new"},
		{"ci", "go run ./x || { echo it refused; exit 1; }", x("exit", "", "1", "stdout", "contains", "it refused"), "check-go-run-new"},
	} {
		tr := clean()
		tr.Base = clean()
		check(fact.Check{ID: "c2", Class: c.class, Run: c.run, Expect: c.expect})(tr)
		var got []string
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == "check-linux-new" || f.Rule == "check-go-run-new" {
				got = append(got, f.Rule)
			}
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %s, expecting %v: %q, want %q", c.class, c.run, c.expect, s, c.want)
		}
	}
}

// Only a repository that the register or the roster lists is known to be one, and this one is no neighbour.
func TestNeighboursThatNeedNoWord(t *testing.T) {
	for _, c := range []struct {
		run, slug string
		repos     []string
		want      bool
	}{
		{`cat ../far/x`, "", nil, true},
		{`cat ../far/x`, "", []string{"far"}, false},
		{`cat ../far/x`, "", []string{"org/far@" + strings.Repeat("a", 40)}, false},
		{`cat ../far/x`, "", []string{"near"}, true},
		{`cat ../here/x`, "", nil, false},
		{`cat ../near/x`, "", nil, false},
		{`cd x && ls ../.`, "", nil, false},
		{`cat ../near/x`, "org/near", nil, true},
	} {
		tr := clean()
		tr.Base = clean()
		tr.Config.Repos = map[string]string{c.slug: "private"}
		check(fact.Check{ID: "c2", Class: "host", Run: c.run, Repos: c.repos, Expect: nextDoorCheck.Expect})(tr)
		got := slices.ContainsFunc(tree.Run(tr, Table), func(f tree.Finding) bool { return f.Rule == "check-neighbour-new" })
		if got != c.want {
			t.Errorf("%s with %q, the roster lists %q: refused %v", c.run, c.repos, c.slug, got)
		}
	}
}

func leftOpenAs(t *tree.Tree, c fact.Check) {
	b := t.ByID["alpha/01"]
	b.Events = append(slices.Clone(b.Events), fact.Event{Kind: fact.KCheckChange, Basis: fact.Imported, Change: &fact.CheckChange{Check: c.ID, New: c.Hash()}})
}

func TestVariablesOfACheck(t *testing.T) {
	for _, c := range []struct {
		class, env string
		needs      []string
		ok         bool
	}{
		{"host", "host::ASSAY_DELIVERY_COMMIT,ASSAY_DELIVERY_BASE", nil, true},
		{"ci", "", nil, true},
		{"service", "service:db:DEVENV_PGHOST", nil, true},
		{"host", "service:db:ASSAY_TEST_ENDPOINT", []string{"containers"}, true},
		{"service", "service:db:DEVENV_PGHOST,DEVENV_PGHOST", nil, false},
		{"service", "service:db:PGHOST", nil, false},
		{"service", "service:db:ASSAY_TEST_DOCKER_HOST", nil, false},
		{"service", "service:db:ASSAY_ROLE_SECRET_X", nil, false},
		{"host", "host::ENGINE_ENDPOINT", nil, false},
		{"host", "host::ENGINE_ENDPOINT", []string{"ENGINE_ENDPOINT"}, false},
		{"host", "host", []string{"ENGINE_ENDPOINT"}, false},
		{"host", "host::DEVENV_PGHOST", nil, false},
		{"host", "host:lab:ASSAY_INPUT_FIXTURE_DIR=dir", nil, true},
		{"host", "host:lab:ASSAY_INPUT_A=dir,ASSAY_INPUT_B=map", nil, true},
		{"host", "host:lab:ASSAY_INPUT_A=dir,ASSAY_INPUT_A=map", nil, false},
		{"host", "host:lab:ASSAY_INPUT_A", nil, false},
		{"host", "host:lab:ASSAY_INPUT_A=file", nil, false},
		{"host", "host:lab:ASSAY_INPUT_a=dir", nil, false},
		{"host", "host:lab:ASSAY_INPUT_MY_TOKEN=dir", nil, false},
		{"host", "host:lab:ASSAY_DELIVERY_SHA=dir", nil, false},
		{"service", "service:lab:ASSAY_INPUT_A=dir", nil, false},
		{"host", "host::GH_TOKEN", nil, false},
		{"host", "host::PATH", nil, false},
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

// A rule that says nothing without a base must be known as one, or a run without it would look clean.
func TestRulesAboutAChangeAreMarked(t *testing.T) {
	says := map[string]bool{}
	for _, p := range plants {
		tr := clean()
		p.do(tr)
		for _, f := range tree.Run(tr, Table) {
			says[f.Rule] = true
		}
	}
	for _, r := range Table {
		if says[r.ID] == r.Change {
			t.Errorf("%s speaks without a base: %v, and its row says that it judges a change: %v", r.ID, says[r.ID], r.Change)
		}
	}
}

// A problem stops the step of the briefs that it is about, so what it is about must not be left out,
// lost, or put somewhere else than where the problem is.
func TestWhatAProblemIsAbout(t *testing.T) {
	everything := map[string]string{
		"empty-root":        "there is no brief to name",
		"finding-affects":   "the finding may be against any brief",
		"register-schema":   "a finding that does not say what it affects",
		"register-loosened": "the same, when a change edits it",
		"unreadable":        "a source that all briefs need",
	}
	elsewhere := []string{"table-agreement", "register-schema", "finding-affects", "finding-unproven", "register-loosened", "register-deleted"}
	more := []plant{
		{do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "affects", []any{"nowhere/01"}) }},
		{do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "affects", []any{}) }},
		{base: true, do: func(t *tree.Tree) { set(t.Reg.Findings, 1, "affects", []any{"nowhere/01"}) }},
	}
	seen := map[string]bool{}
	for _, p := range slices.Concat(plants, more) {
		tr := clean()
		if p.base {
			tr.Base = clean()
		}
		p.do(tr)
		for _, f := range tree.Run(tr, Table) {
			switch about := f.About; {
			case f.Sev != tree.Problem:
			case about.Everything():
				seen[f.Rule] = true
			case f.Brief != "" && !slices.Contains(about.Briefs, f.Brief), f.Brief == "" && !slices.Contains(about.Paths, f.Path) && !slices.Contains(elsewhere, f.Rule):
				t.Errorf("%s is shown at %s and about %v", f.Rule, subject(f), about)
			}
		}
	}
	if got, want := slices.Sorted(maps.Keys(seen)), slices.Sorted(maps.Keys(everything)); !slices.Equal(got, want) {
		t.Errorf("about everything: %v\nlisted:           %v", got, want)
	}
}

func TestProblemsAboutMore(t *testing.T) {
	both := []fact.ID{"alpha/01", "alpha/02"}
	for _, c := range []struct {
		rule string
		base bool
		do   func(*tree.Tree)
		want tree.Subject
	}{
		{"unique-id", false, func(t *tree.Tree) { t.ByID["alpha/01"].UUID, t.ByID["alpha/02"].UUID = "u", "u" }, tree.Subject{Briefs: both}},
		{"handoff", false, func(t *tree.Tree) { t.ByID["alpha/01"].Handoffs = []fact.Handoff{{Consumer: "alpha/02"}} }, tree.Subject{Briefs: both}},
		{"table-agreement", false, func(t *tree.Tree) { t.ByID["alpha/01"].InTable = false }, tree.Subject{Briefs: both[:1]}},
		{"finding-unproven", false, func(t *tree.Tree) { set(t.Reg.Findings, 1, "resolved", true) }, tree.Subject{Briefs: both[1:]}},
		{"register-loosened", true, func(t *tree.Tree) { set(t.Reg.Findings, 1, "affects", []any{"alpha/01"}) }, tree.Subject{Briefs: both}},
		{"register-deleted", true, func(t *tree.Tree) { t.Reg.Findings = t.Reg.Findings[:1] }, tree.Subject{Briefs: both[1:]}},
		{"unreadable", false, func(t *tree.Tree) { t.Gaps = []tree.Gap{{Path: "docs/streams/alpha/records/01/x.json", Blocks: true}} }, tree.Subject{Paths: []string{"docs/streams/alpha/records/01/x.json"}}},
		{"unreadable", false, func(t *tree.Tree) { t.Gaps = []tree.Gap{{Path: "docs/streams/findings/F-x.md", Blocks: true}} }, tree.Subject{}},
	} {
		tr := clean()
		if c.base {
			tr.Base = clean()
		}
		c.do(tr)
		found := false
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == c.rule {
				found = true
				if !reflect.DeepEqual(f.About, c.want) {
					t.Errorf("%s %s: about %v, want %v", f.Rule, f.Key, f.About, c.want)
				}
			}
		}
		if !found {
			t.Errorf("%s found nothing", c.rule)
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

func TestAgeOfTheLoad(t *testing.T) {
	const dir = "docs/reports/daily/"
	edge := time.Date(2030, 1, 6, 0, 0, 0, 0, time.UTC) // the fourth day after the second
	day := map[string]tree.PathKind{dir + "2030-01-02/opmetrics.json": tree.File, dir + "2029-12-30/opmetrics.json": tree.File}
	for _, c := range []struct {
		what  string
		now   time.Time
		paths map[string]tree.PathKind
		old   bool
	}{
		{"the last second of the third day", edge.Add(-time.Second), day, false},
		{"three days are over", edge, day, true},
		{"never measured", edge, nil, false},
		{"another report of an old day", edge, map[string]tree.PathKind{dir + "2029-12-30": tree.Dir, dir + "2029-12-30/notes.md": tree.File}, false},
		{"a folder that is no day", edge, map[string]tree.PathKind{dir + "latest/opmetrics.json": tree.File}, false},
	} {
		var got []string
		loadIsOld(&tree.Tree{Now: c.now, Paths: c.paths}, func(f tree.Finding) { got = append(got, f.Path) })
		if want := []string{dir + "2030-01-02/opmetrics.json"}; c.old && !slices.Equal(got, want) || !c.old && got != nil {
			t.Errorf("%s: %v", c.what, got)
		}
	}
}

func TestDesignRecordIsDueWhenWorkStarts(t *testing.T) {
	for st, want := range map[fact.Status]bool{
		fact.Todo: false, fact.Blocked: false, fact.Withdrawn: false,
		fact.InProgress: true, fact.Implemented: true, fact.Verified: true, fact.Done: true,
	} {
		tr := clean()
		b := tr.ByID["alpha/02"]
		b.Design, b.State.Status = "DR-not-written-yet", st
		got := slices.ContainsFunc(tree.Run(tr, Table), func(f tree.Finding) bool {
			return f.Rule == "ref-resolves" && f.Brief == b.ID && f.Key == "design"
		})
		if got != want {
			t.Errorf("%s: reported %v, want %v", st, got, want)
		}
	}
}

// regression: #10133
func TestBothBriefsNameADependency(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(*tree.Tree)
		want string
	}{
		{"both name it", agreed("alpha/01", "alpha/02"), ""},
		{"both name it, one by its long name", both(agreed("alpha/01", "alpha/02"), on1("alpha/02", func(b *tree.Brief) { b.Unblocks = []string{"here:alpha/01"} })), ""},
		{"only the later", dependsOn("alpha/01", "alpha/02"), "notice one-sided alpha/01 depends alpha/02"},
		{"only the earlier", on1("alpha/02", func(b *tree.Brief) { b.Unblocks = []string{"alpha/01"} }), "notice one-sided alpha/02 unblocks alpha/01"},
		{"the earlier names another", both(agreed("alpha/01", "alpha/02"), on1("alpha/02", func(b *tree.Brief) { b.Unblocks = []string{"alpha/03"} })),
			"notice one-sided alpha/01 depends alpha/02\nnotice one-sided alpha/02 unblocks alpha/03"},
		{"the earlier is done", dependsOn("alpha/01", "alpha/04"), ""},
		{"there is no such brief", dependsOn("alpha/01", "alpha/77"), "problem ref-resolves alpha/01 depends alpha/77"},
		{"it names itself", on1("alpha/01", func(b *tree.Brief) { b.Depends = []string{"alpha/01"} }), "problem ref-resolves alpha/01 depends alpha/01"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := clean()
			c.do(tr)
			var got []string
			for _, f := range tree.Run(tr, Table) {
				if f.Rule == "one-sided" || f.Rule == "ref-resolves" {
					sev := "problem"
					if f.Sev == tree.Notice {
						sev = "notice"
					}
					got = append(got, strings.Join([]string{sev, f.Rule, subject(f), f.Key}, " "))
				}
			}
			slices.Sort(got)
			if s := strings.Join(got, "\n"); s != c.want {
				t.Errorf("got\n%s\nwant\n%s", s, c.want)
			}
		})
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
		{"slug", slug("REQ"), []string{"REQ-keep-it-up", "REQ-0123456789"}, []string{"REQ-short", "REQ-ends-with-dash-", "REQ-Upper-Case-", "F-keep-it-up-", "REQ-this-one-is-far-too-long", "REQ--starts-with-it", "REQ-has_other_signs", "keep-it-up-now"}},
		{"old numeric", oldNumeric, []string{"F-01", "I-12-b"}, []string{"F-", "F-one", "FF-01", "F-01-bc", "F-01-_"}},
		{"brief number", fact.BriefNum, []string{"07", "07b", "issue-12", "repo-issue-12"}, []string{"", "b", "7bb", "issue-"}},
		{"uuid", uuid4, []string{"0b7e8c1a-7d0f-4c53-9a4e-2f6d1c3b5a70"}, []string{"", "0b7e8c1a-7d0f-1c53-9a4e-2f6d1c3b5a70", "0B7E8C1A-7D0F-4C53-9A4E-2F6D1C3B5A70"}},
		{"comment link", commentURL, []string{"https://forge.example/o/r/issues/1#issuecomment-2", "https://lab.example/o/r/-/issues/1#note_2"},
			[]string{"http://forge.example/o/r/issues/1#issuecomment-2", "https://forge.example/o/r/issues/1", "https://forge.example/o/r/pull/1#issuecomment-2",
				"https://forge.example/o/r/issues/1#2", "https://forge.example/o/r/1#issuecomment-2", "https:///o/r/issues/1#issuecomment-2"}},
		{"link to who asked", threadURL, []string{"https://forge.example/o/r/issues/1#issuecomment-2", "https://forge.example/o/r/pull/1#issuecomment-2", "https://lab.example/o/r/-/merge_requests/1#note_2"},
			[]string{"http://forge.example/o/r/pull/1#issuecomment-2", "https://forge.example/o/r/pull/1", "https://forge.example/pull/1#issuecomment-2", "https://forge.example/o/r/pull/1/files#issuecomment-2", "https://forge.example/o/r/commit/1#issuecomment-2"}},
		{"amount", amount, []string{"400k tokens", "1.5M tokens", "25 USD"}, []string{"", "400k", "-3 USD", "0 tokens", "25 dollars", "much USD"}},
		{"person", human, []string{"human:ann", "human:Ann (by comment)"}, []string{"ann", "human:", "human: ann", "model:x", "human:<who>"}},
		{"revision", milestoneRef, []string{"alpha:m-01@2", "c:r:alpha:m-01@2"}, []string{"alpha:m-01", "alpha/01", "", "alpha/01@2"}},
		{"brief of this repository", localBriefRef, []string{"alpha/01"}, []string{"", "c:r:alpha:01", "alpha/01@2", "alpha:m-01", "alpha"}},
		{"issue", issueRef, []string{"#4", "o/r#4"}, []string{"4", "", "#", "#four"}},
		{"revision number", revision, []string{"1", "12"}, []string{"0", "-1", "", "x"}},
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

func TestNamedNeighbours(t *testing.T) {
	for name, c := range map[string]struct {
		repos map[string]string
		fits  bool
	}{
		"both public":             {map[string]string{"o/here": "public", "o/far": "public"}, true},
		"this one private":        {map[string]string{"o/here": "private"}, true},
		"this one internal":       {map[string]string{"O/Here": "internal", "o/far": "private"}, true},
		"that one private":        {map[string]string{"o/here": "public", "o/far": "private"}, false},
		"that one never stated":   {map[string]string{"o/here": "public", "o/far": "unknown"}, false},
		"this one never stated":   {map[string]string{"o/far": "private"}, false},
		"neither one on the list": {nil, false},
	} {
		said := 0
		tr := &tree.Tree{Repo: "o/here", Config: &tree.Config{Repos: c.repos}}
		b := &tree.Brief{Checks: []fact.Check{{ID: "1", Class: "ci", Run: "x", Repos: []string{"o/far"}}}}
		checkSchema(tr, b, func(_, format string, a ...any) {
			if said++; slices.Contains(a, any("o/far")) || strings.Contains(format, "far") {
				t.Errorf("%s: the message repeats the name", name)
			}
		})
		if said == 0 != c.fits {
			t.Errorf("%s: %d problems", name, said)
		}
	}
}

func TestRiskyFiles(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(*tree.Tree, *tree.Brief)
		hits int
	}{
		"built in":           {func(_ *tree.Tree, b *tree.Brief) { b.Files = []string{"x.go", ".github/workflows/ci.yml", "secrets/a"} }, 1},
		"a risk is answered": {func(_ *tree.Tree, b *tree.Brief) { b.Files, b.Risk.Customer = []string{"secrets/a"}, true }, 0},
		"no path of ours":    {func(_ *tree.Tree, b *tree.Brief) { b.Files = []string{"deploy/a", "ledger/a"} }, 0},
		"in topology.yaml": {func(t *tree.Tree, b *tree.Brief) {
			b.Files, t.RiskPaths = []string{"deploy/a"}, map[string][]string{"o/n": {"deploy/"}}
		}, 1},
		"of another repository": {func(t *tree.Tree, b *tree.Brief) {
			b.Files, t.RiskPaths = []string{"deploy/a"}, map[string][]string{"o/far": {"deploy/"}}
		}, 0},
		"the stream works there": {func(t *tree.Tree, b *tree.Brief) {
			b.Files, t.RiskPaths, b.Stream.Repo = []string{"deploy/a"}, map[string][]string{"o/far": {"deploy/"}}, "o/far"
		}, 1},
		"in the setting": {func(t *tree.Tree, b *tree.Brief) {
			b.Files, t.Config = []string{"ledger/a"}, &tree.Config{RiskPaths: []string{"ledger/"}}
		}, 1},
		"no files": {func(_ *tree.Tree, b *tree.Brief) { b.Files = nil }, 1},
		"finished": {func(_ *tree.Tree, b *tree.Brief) { b.Files, b.State.Status = []string{"secrets/a"}, fact.Done }, 0},
	} {
		tr := clean()
		tr.Repo = "o/n"
		c.do(tr, tr.ByID["alpha/01"])
		n := 0
		riskyFiles(tr, func(f tree.Finding) { n++ })
		if n != c.hits {
			t.Errorf("%s: %d findings, want %d", name, n, c.hits)
		}
	}
}

// Whoever follows the advice of ended-form may keep the old words beside the command or the question.
func TestARuleRowThatIsDecidedIsNoEndedForm(t *testing.T) {
	const text = "holds rule DR-a/r-1"
	for want, c := range map[string]fact.Check{
		"nothing decides it": {ID: "c2", Class: "ci", Run: "DR-a/r-1", Text: text},
		"a command decides":  {ID: "c2", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}, Text: text},
		"a model decides":    {ID: "c2", Class: "model", Text: text},
	} {
		said := 0
		ended(nil, &tree.Brief{Meta: m{"schema": "brief-v3"}, Checks: []fact.Check{c}}, func(string, string, ...any) { said++ })
		if (said == 1) != (want == "nothing decides it") {
			t.Errorf("%s: %d notices", want, said)
		}
	}
}
