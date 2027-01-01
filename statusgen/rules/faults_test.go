package rules

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func on1(id fact.ID, f func(*tree.Brief)) func(*tree.Tree) {
	return func(t *tree.Tree) { f(t.ByID[id]) }
}

func both(fs ...func(*tree.Tree)) func(*tree.Tree) {
	return func(t *tree.Tree) {
		for _, f := range fs {
			f(t)
		}
	}
}

// change to the event that leftOpen adds.
func leftOpenBut(f func(*fact.Event)) func(*tree.Tree) {
	return both(leftOpen("list", "review"), on1("alpha/01", func(b *tree.Brief) { f(&b.Events[len(b.Events)-1]) }))
}

func dependsOn(id fact.ID, refs ...string) func(*tree.Tree) {
	return on1(id, func(b *tree.Brief) { b.Depends, b.Wave, b.Legacy.Wave = refs, 1, 1 })
}

func finding(k string, v any) func(*tree.Tree) {
	return func(t *tree.Tree) { set(t.Reg.Findings, 1, k, v) }
}

var settled = both(finding("resolved", true), finding("effectiveness", "go test ./x"), finding("effectiveness-date", on(1)), finding("effectiveness-by", "ann"))

func exit0(run string) fact.Check {
	return fact.Check{ID: "c2", Class: "ci", Run: run, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
}

type saying struct {
	name string
	base bool // the clean tree is the merge base
	do   func(*tree.Tree)
	says string
}

// everySaying is all that the lint says after an edit, one "rule subject key" a line. What stands
// after " | " is a part of the message.
var everySaying = []saying{
	{"a person is told what to look at", true, check(fact.Check{ID: "c2", Class: "human", Text: "the page reads well"}), ""},
	{"a model is given a target", true, check(fact.Check{ID: "c2", Class: "model", Target: "x/a.go"}), ""},
	{"a person is given a command", true, check(fact.Check{ID: "c2", Class: "human", Run: "less x/a.go"}), ""},
	{"a person is told nothing", true, check(fact.Check{ID: "c2", Class: "human"}), "check-decidable alpha/01 checks | 1 of its 2 checks\ncheck-decidable-new alpha/01 c2"},
	{"left open by a reviewed list", true, leftOpen("list", "review"), "check-decidable alpha/01 checks"},
	{"left open, but recorded by hand", true, leftOpenBut(func(e *fact.Event) { e.Basis = fact.Recorded }), "check-decidable alpha/01 checks\ncheck-decidable-new alpha/01 c2"},
	{"left open for another check", true, leftOpenBut(func(e *fact.Event) { e.Change.Check = "c1" }), "check-decidable alpha/01 checks\ncheck-decidable-new alpha/01 c2"},
	{"left open in other words", true, leftOpenBut(func(e *fact.Event) { e.Change.New = "0" }), "check-decidable alpha/01 checks\ncheck-decidable-new alpha/01 c2"},
	{"left open by no list", true, leftOpen("", "review"), "check-decidable alpha/01 checks\ncheck-decidable-new alpha/01 c2"},
	{"one left open beside a new one", true, both(leftOpen("list", "review"), check(fact.Check{ID: "c3", Class: "ci", Text: "it works"}), on1("alpha/01", func(b *tree.Brief) {
		b.Events = append([]fact.Event{{Kind: fact.KState, Basis: fact.Imported, State: &fact.StateChange{To: fact.Todo}}}, b.Events...)
	})), "check-decidable alpha/01 checks | 2 of its 3 checks\ncheck-decidable-new alpha/01 c3"},
	{"it hides its exit and expects a line too", true, check(fact.Check{ID: "c2", Class: "ci", Run: "make x; echo $?", Expect: []fact.Expect{{Kind: "exit", Value: "0"}, {Kind: "stdout", Op: "contains", Value: "0"}}}), ""},
	{"a person sees the hidden exit", true, check(fact.Check{ID: "c2", Class: "human", Run: "make x; echo $?", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}), ""},
	{"a closed brief keeps an old check that proves nothing", true, func(t *tree.Tree) {
		for _, x := range []*tree.Tree{t, t.Base} {
			x.ByID["alpha/04"].Checks[0].Run = blindCheck.Run
		}
	}, ""},
	{"a script to come", true, on1("alpha/02", func(b *tree.Brief) { b.Checks = append(b.Checks, exit0("docs/streams/alpha/verify.d/no.sh")) }), ""},
	{"a script from elsewhere", true, check(exit0("tools/verify.d/no.sh")), ""},
	{"files of finished work are gone", false, on1("alpha/04", func(b *tree.Brief) { b.Files = []string{"x/never.go"} }), ""},
	{"files that no commit has yet", false, func(t *tree.Tree) {
		t.ByID["alpha/03"].Files, t.Paths["x/new.go"] = []string{"x/new.go"}, tree.File
	}, ""},
	{"files that were removed since", false, func(t *tree.Tree) {
		t.ByID["alpha/03"].Files, t.Git.Touched["x/old.go"] = []string{"x/old.go"}, &tree.Commit{Hash: "bbb", At: ago(4)}
	}, ""},

	{"over the limit as before", true, func(t *tree.Tree) { t.Streams[1].Status, t.Base.Streams[1].Status = "active", "active" }, "stream-cap docs/streams cap"},
	{"over the limit now", true, func(t *tree.Tree) { t.Streams[1].Status, t.Streams[1].Spec = "active", "docs/spec.md" }, "stream-cap-new " + beta + " cap"},
	{"a stream without a spec", true, func(t *tree.Tree) { t.Streams[1].Status, t.Config.StreamCap = "active", 2 }, "stream-source " + beta + " spec | names the spec it carries out"},
	{"a stream of scanned issues", true, func(t *tree.Tree) {
		t.Streams[1].Status, t.Config.StreamCap = "active", 2
		t.Streams[1].Briefs = []*tree.Brief{{ID: "beta/issue-7", Path: "docs/streams/beta/issue-7.md", Stream: t.Streams[1], Placeholder: true, State: fact.State{Status: fact.Todo}}}
	}, ""},
	{"a stream of scanned issues that names a lost spec", true, func(t *tree.Tree) {
		t.Streams[1].Status, t.Streams[1].Spec, t.Config.StreamCap = "active", "docs/lost.md", 2
		t.Streams[1].Briefs = []*tree.Brief{{ID: "beta/issue-7", Path: "docs/streams/beta/issue-7.md", Stream: t.Streams[1], Placeholder: true, State: fact.State{Status: fact.Todo}}}
	}, "stream-source " + beta + " spec | was not found"},
	{"a stream of a scanned issue and a brief", true, func(t *tree.Tree) {
		t.Streams[1].Status, t.Config.StreamCap = "active", 2
		t.Streams[1].Briefs = append(t.Streams[1].Briefs, &tree.Brief{ID: "beta/issue-7", Path: "docs/streams/beta/issue-7.md", Stream: t.Streams[1], Placeholder: true, State: fact.State{Status: fact.Todo}},
			&tree.Brief{ID: "beta/09", Path: "docs/streams/beta/brief-09-x.md", Stream: t.Streams[1], State: fact.State{Status: fact.Todo}})
	}, "stream-source " + beta + " spec | names the spec it carries out"},
	{"a stream of a spec that is lost", true, func(t *tree.Tree) {
		t.Streams[1].Status, t.Streams[1].Spec, t.Config.StreamCap = "active", "docs/lost.md", 2
	}, "stream-source " + beta + " spec | was not found"},
	{"another budget", false, func(t *tree.Tree) { t.Config.Opts = map[string]string{optBudget: "CLAUDE.md:99, docs/lost.md:5"} }, "word-budget CLAUDE.md budget | it has 100 words and the budget is 99\nword-budget docs/lost.md budget | not found"},
	{"a budget for a file that is no document", false, func(t *tree.Tree) {
		t.Paths["tool/role.md"], t.Sizes = tree.File, map[string]int{"tool/role.md": 7}
		t.Config.Opts = map[string]string{optBudget: "tool/role.md:6"}
	}, "word-budget tool/role.md budget | it has 7 words and the budget is 6"},
	{"a budget that such a file keeps", false, func(t *tree.Tree) {
		t.Paths["tool/role.md"], t.Sizes = tree.File, map[string]int{"tool/role.md": 6}
		t.Config.Opts = map[string]string{optBudget: "tool/role.md:6"}
	}, ""},

	{"a dependency", false, dependsOn("alpha/01", "alpha/02"), ""},
	{"a dependency on the version it has", false, both(dependsOn("alpha/01", "alpha/02@2"), on1("alpha/02", func(b *tree.Brief) { b.Revision = 2 })), ""},
	{"a milestone of a neighbour", false, on1("alpha/01", func(b *tree.Brief) { b.Milestones = []string{"far:x:m-01@1"} }), "milestone-resolves alpha/01 far:x:m-01@1 | far could not be followed"},
	{"a dependency on an issue", false, dependsOn("alpha/01", "org/here#4"), "ref-resolves alpha/01 depends org/here#4 | is an issue"},
	{"a gate that is an issue", false, on1("alpha/01", func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "org/here#4"}} }), ""},
	{"an outcome that is none", false, setMeta("alpha/01", "outcome", "none"), ""},
	{"an outcome that is no reference", false, setMeta("alpha/01", "outcome", "sometimes"), "brief-schema alpha/01 outcome"},
	{"handoffs that agree", false, both(dependsOn("alpha/01", "alpha/02"), on1("alpha/02", func(b *tree.Brief) {
		b.Checks = append(b.Checks, fact.Check{ID: "c0", Class: "model", Text: "x"})
		b.Handoffs = []fact.Handoff{{Consumer: "alpha/01", Contract: "c1"}, {Consumer: "far:x/02", Contract: "c0"}}
	})), "ref-resolves docs/streams/graph-repos.yaml far | 1 reference into far"},
	{"a consumer named twice", false, both(dependsOn("alpha/01", "alpha/04", "alpha/02"), on1("alpha/02", func(b *tree.Brief) {
		b.Handoffs = []fact.Handoff{{Consumer: "alpha/01", Contract: "c1"}, {Consumer: "alpha/01"}}
	})), "handoff alpha/02 alpha/01 | twice"},
	{"finished work does not wait", false, both(dependsOn("alpha/01", "alpha/04"), dependsOn("alpha/04", "alpha/01")), ""},
	{"a dead path in backticks", false, func(t *tree.Tree) {
		t.Docs[0].Links = append(t.Docs[0].Links, tree.Link{Target: "x/b.go", Tick: true, OK: fact.Fail})
	}, "dead-link docs/spec.md x/b.go | (planned)"},
	{"a dead link", false, func(t *tree.Tree) {
		t.Docs[0].Links = append(t.Docs[0].Links, tree.Link{Target: "x/b.go", OK: fact.Fail})
	}, "dead-link docs/spec.md x/b.go | correct it."},
	{"links that show ids", false, func(t *tree.Tree) {
		t.Docs[1].Links = []tree.Link{{Target: "streams/findings/F-01.md", Text: "F-slow-to-start"}, {Target: "spec.md", Text: "F-01", OK: fact.Pass}, {Target: "streams/FINDINGS.md", Text: "F-01"}, {Target: "../a.md", Text: "F-02", Tick: true}}
		for i := range t.Docs[1].Links {
			t.Docs[1].Links[i].OK = fact.Pass
		}
	}, "register-link docs/notes.md F-01 | is not a register entry"},
	{"a follow-up without a reference", false, consumer("the reader: follow-up (later on)"), "consumer-route alpha/03 the reader: follow-up (later on) | is not there: name"},
	{"a follow-up that is gone", false, consumer("the reader: follow-up alpha/77"), "consumer-route alpha/03 the reader: follow-up alpha/77 | is not there (alpha/77 names no brief): name"},
	{"a follow-up that is an issue", false, consumer("the reader: follow-up org/here#12."), ""},
	{"finished work said to change a file", false, func(t *tree.Tree) {
		t.ByID["alpha/04"].Consumers = []string{"docs/streams/alpha/verify.d/ok.sh: fixed-here"}
	}, ""},
	{"a file left for later", false, consumer("docs/streams/alpha/verify.d/ok.sh: follow-up alpha/01"), ""},

	{"a runbook without a way back", false, func(t *tree.Tree) { set(t.Reg.Deploys, 1, "rollback", "none-accepted") }, ""},
	{"a requirement of the old form", false, func(t *tree.Tree) { t.Reg.Requirements[0].ID, t.Reg.Requirements[0].Fields["id"] = "R-01", "R-01" },
		"ref-resolves alpha/01 REQ-keep-it-whole\nref-resolves alpha/02 REQ-keep-it-whole\nref-resolves alpha/03 REQ-keep-it-whole\nref-resolves alpha/04 REQ-keep-it-whole\nregister-schema " + req + " id\nrequirement-waits " + req + " briefs"},
	{"a finding with an id of no form", false, func(t *tree.Tree) { t.Reg.Findings[1].ID, t.Reg.Findings[1].Fields["id"] = "F-Slow", "F-Slow" }, "register-schema " + fSlow + " id"},
	{"an old finding without a verdict", false, func(t *tree.Tree) { delete(t.Reg.Findings[0].Fields, "resolved") }, "finding-standing " + fOld + " open\nregister-schema " + fOld + " resolved"},
	{"a rule that replaces another", false, rules(m{"id": "two", "statement": "Turn.", "judged": "prose", "supersedes": []any{"DR-one-way-to-go/one"}}), ""},
	{"a rule that replaces itself", false, rules(m{"id": "two", "statement": "Turn.", "judged": "prose", "supersedes": []any{"DR-one-way-to-go/two"}}), "register-schema " + drDoc + " two | supersedes itself\nrule-cycle " + drDoc + " DR-one-way-to-go/two"},
	{"a rule that replaces one of no decision", false, rules(m{"id": "two", "statement": "Turn.", "judged": "prose", "supersedes": []any{"DR-never-was-there/one"}}), "register-schema " + drDoc + " two | does not exist"},
	{"a rule that replaces no rule", false, rules(m{"id": "two", "statement": "Turn.", "judged": "prose", "supersedes": []any{"DR-one-way-to-go/One"}}), "register-schema " + drDoc + " rules[2].supersedes\nregister-schema " + drDoc + " two | does not exist"},
	{"a finding against no stream", false, finding("affects", []any{"zeta"}), "finding-affects " + fSlow + " zeta"},
	{"a settled finding against no stream", false, both(settled, finding("affects", []any{"zeta/brief-02"})), ""},
	{"work over a settled finding", false, both(settled, state("alpha/02", fact.InProgress)), ""},
	{"work over a finding", false, state("alpha/02", fact.InProgress), "finding-blocks alpha/02 F-slow-to-start | settle the finding"},
	{"work over a finding nobody took", false, both(state("alpha/02", fact.InProgress), finding("ack", "")), "finding-unclaimed alpha/02 F-slow-to-start | nobody has taken it on"},
	{"delivered over a finding", false, finding("affects", []any{"alpha/03", "alpha/04"}), "finding-blocks alpha/03 F-slow-to-start"},
	{"a control that is no brief", false, finding("control", "alpha/77"), "finding-recurring " + fSlow + " control"},
	{"a finding of one time", false, both(finding("class", "one-off"), finding("control", "")), ""},
	{"a fix nobody tried", false, finding("resolved", true), "finding-unproven " + fSlow + " effectiveness"},
	{"an old fix nobody tried", false, both(finding("resolved", true), finding("date", "2026-10-07")), "finding-unproven-old " + fSlow + " effectiveness"},
	{"settled by somebody who may", true, both(settled, finding("authorized-by", "human:ann, on the call")), ""},
	{"settled by a tool", true, both(settled, finding("authorized-by", "ann")), "register-loosened " + fSlow + " resolves it"},
	{"settled by a name without an account", true, both(settled, finding("authorized-by", "human:bob"), func(t *tree.Tree) { t.Config.Humans["bob"] = fact.Actor{Login: "bob"} }), "register-loosened " + fSlow + " resolves it"},
	{"settled where no roster is", true, both(settled, finding("authorized-by", "human:zed"), func(t *tree.Tree) { t.Config = nil }), ""},
	{"nobody has it any more", true, finding("ack", ""), "register-loosened " + fSlow + " drops its ack"},
	{"parked by somebody who may", true, park(-90), ""},
	{"parked one day too long", true, park(-91), "register-loosened " + fSlow + " parked-until"},
	{"a drive that ended", true, func(t *tree.Tree) { t.Reg.Drives, t.Paths = nil, map[string]tree.PathKind{} }, ""},
	{"intake that is dealt with", false, func(t *tree.Tree) {
		t.Reg.Intake = []tree.Record{entry("intake/watching", "I-look-at-it-later", 30, m{"disposition": "watching"}), entry("intake/completed", "I-taken-over-now", 30, m{"disposition": "adopted", "scoped-to": "zeta"}),
			entry("intake/completed", "I-made-a-stream-of", 30, m{"disposition": "scoped", "scoped-to": "alpha (all of it)"}), entry("intake/completed", "I-no-stream-as-yet", 30, m{"disposition": "scoped", "scoped-to": "zeta"})}
	}, "intake-waits docs/streams/intake/completed/I-no-stream-as-yet.md scoped-to"},
	{"a deploy of no kind", false, func(t *tree.Tree) { delete(t.Reg.Deploys[0].Fields, "kind") }, "register-schema " + dep + " kind"},
	{"a deploy under the id of a runbook", false, func(t *tree.Tree) { set(t.Reg.Deploys, 0, "kind", "runbook") }, "deploy-ready " + dep + " drills\ndeploy-ready " + dep + " id\nregister-schema " + dep + " cadence\nregister-schema " + dep + " trigger"},
	{"a runbook that names a brief", false, func(t *tree.Tree) { set(t.Reg.Deploys, 1, "brief", "alpha/02") }, ""},
	{"a drive for no stream", false, func(t *tree.Tree) { set(t.Reg.Drives, 0, "items", []any{m{"stream": "zeta"}, m{"stream": "gone"}}) }, "drive-refs " + drive + " zeta"},
	{"a page below the drives", false, func(t *tree.Tree) { t.Paths["docs/roadmap/drives/old/plan.md"] = tree.File }, ""},

	{"an old fault in a renamed file", true, func(t *tree.Tree) {
		check(fact.Check{ID: "c2", Class: "ci", Text: "it works"})(t)
		check(fact.Check{ID: "c2", Class: "ci", Text: "it works"})(t.Base)
		t.ByID["alpha/01"].Path = "docs/streams/alpha/brief-01-renamed.md"
	}, "check-decidable alpha/01 checks"},
	{"no list and an empty one", false, both(setMeta("alpha/01", "depends", nil), func(t *tree.Tree) { delete(t.ByID["alpha/01"].Meta, "unblocks") }), "brief-schema alpha/01 unblocks | want a list of text"},
	{"what is wanted", false, func(t *tree.Tree) {
		for _, k := range []string{"title", "effort", "sources", "wave"} {
			delete(t.ByID["alpha/01"].Meta, k)
		}
	}, "brief-schema alpha/01 effort | want one of S, M, L\nbrief-schema alpha/01 sources | want at least one source\nbrief-schema alpha/01 title | want text\nbrief-schema alpha/01 wave | want a whole number"},
	{"a field left blank", false, setMeta("alpha/01", "value", " ", "title", " "), "brief-schema alpha/01 title | is missing"},
	{"answers about risk", false, func(t *tree.Tree) {
		for k, v := range (m{"customer": "maybe", "irreversible": true, "regulatory": "yes"}) {
			t.ByID["alpha/01"].Meta["risk"].(m)[k] = v
		}
		setMeta("alpha/01", "gate", "human", "gate-why", "it is final")(t)
	}, "brief-schema alpha/01 risk.customer | want yes or no"},
	{"a risk that a model may take", false, func(t *tree.Tree) { t.ByID["alpha/01"].Meta["risk"].(m)["customer"] = "yes" }, "brief-schema alpha/01 gate\nbrief-schema alpha/01 gate-why"},
	{"numbers for texts", false, setMeta("alpha/01", "depends", []any{7}, "issues", []any{7, "8"}, "why", []any{"a"}, "risk", 7), "brief-advice alpha/01 why\nbrief-schema alpha/01 depends\nbrief-schema alpha/01 issues\nbrief-schema alpha/01 risk | is not a mapping\nbrief-schema alpha/01 why"},
	{"an outcome of a revision", false, setMeta("alpha/01", "outcome-revision", "r1.2_a"), ""},
	{"handoffs of the first schema", false, setMeta("alpha/01", "schema", "brief-v1", "brief", "alpha/01", "handoffs", []any{}), "brief-schema alpha/01 handoffs"},
	{"handoffs", false, setMeta("alpha/01", "schema", "brief-v2", "handoffs", []any{}), ""},
	{"holds without an id", false, on1("alpha/01", func(b *tree.Brief) {
		b.Holds = []tree.Hold{{Why: "a"}, {Why: "b"}, {ID: "Q1", Why: "c"}, {ID: "Q2", Why: "d"}}
	}), ""},
	{"a question on the card", false, both(setMeta("alpha/01", "holds", []any{m{"id": "Q1", "why": "a", "on-card": true, "typed": true}, m{"why": "b", "on-card": false}}), on1("alpha/01", func(b *tree.Brief) {
		b.Gate, b.DecisionIssue = "human", 4
		b.Holds = []tree.Hold{{ID: "Q1", Why: "a", OnCard: true, Typed: true}, {Why: "b"}}
	})), ""},
	{"withdrawn", false, both(state("alpha/01", fact.Withdrawn), setMeta("alpha/01", "withdrawn-date", on(1), "withdrawn-reason", "no need")), ""},
	{"withdrawn without a date", false, both(state("alpha/01", fact.Withdrawn), setMeta("alpha/01", "withdrawn-reason", "no need")), "brief-schema alpha/01 withdrawn-date"},
	{"withdrawn under an old schema", false, both(state("alpha/01", fact.Withdrawn), setMeta("alpha/01", "schema", "brief-v2", "withdrawn-date", on(1), "withdrawn-reason", "no need")), "brief-schema alpha/01 schema"},
	{"withdrawn by a record", false, both(state("alpha/01", fact.Withdrawn), func(t *tree.Tree) { t.Streams[0].Native = true }), ""},
	{"live work with a date of withdrawal", false, setMeta("alpha/01", "withdrawn-date", on(1)), "brief-schema alpha/01 withdrawn-reason"},
	{"old live work with a date of withdrawal", false, setMeta("alpha/01", "schema", "brief-v2", "withdrawn-date", on(1)), ""},
	{"readers and feathers", false, setMeta("alpha/01", "consumers", "in prose", "feathers", []any{"alpha/02", m{"ref": "alpha/02", "type": "build-dep"}, m{"type": "build-dep"}, 7}), "brief-schema alpha/01 feathers | a feathers entry is a reference\nbrief-schema alpha/01 feathers.ref"},
	{"readers that are no list", false, setMeta("alpha/01", "consumers", 7, "feathers", "alpha/02"), "brief-schema alpha/01 consumers\nbrief-schema alpha/01 feathers"},
	{"parts of a brief", false, setMeta("alpha/01", "parallel-streams", []any{m{"name": "a", "files": []any{"x/a.go", "x/a.go"}}, m{"name": "b", "files": []any{"x/b.go"}}}), ""},
	{"two parts of one name", false, setMeta("alpha/01", "parallel-streams", []any{m{"name": "a", "files": []any{"x/a.go"}}, m{"name": "a", "files": []any{"x/a.go"}}}), "brief-schema alpha/01 parallel-streams | named a"},
}

// notRun takes the runs of a brief away.
func notRun(b *tree.Brief) { b.Events = b.Events[:1]; b.State = fact.Reduce(b.Checks, b.Events) }

func failedAt(days int, files ...string) func(*tree.Brief) {
	return func(b *tree.Brief) {
		run := *b.State.LastRun.Run
		run.Verdict = fact.Fail
		b.State.LastRun = &fact.Event{Kind: fact.KRun, At: ago(days), Run: &run}
		b.Files = files
	}
}

// calledPass is failedAt for a run in which a check failed and that calls itself a pass.
func calledPass(days int, files ...string) func(*tree.Brief) {
	return func(b *tree.Brief) {
		failedAt(days, files...)(b)
		b.State.LastRun.Run.Verdict = fact.Pass
		b.State.LastRun.Run.Checks = []fact.CheckResult{{ID: "1", Result: fact.Fail}}
	}
}

// forAPerson is on1 for a brief that a person decides.
func forAPerson(id fact.ID, f func(*tree.Brief)) func(*tree.Tree) {
	return both(on1(id, func(b *tree.Brief) { b.Gate = "human" }), on1(id, f))
}

func part(num, of string, edit func(*tree.Brief)) func(*tree.Tree) {
	return func(t *tree.Tree) {
		b := newBrief(t.Streams[0], num, fact.Todo)
		b.SplitFrom = of
		edit(b)
		addBrief(t, b)
	}
}

func as(*tree.Brief) {}

// What is near a problem and is none, and the other half of rules with two.
var everySayingBeside = []saying{
	{"a command without an expectation hides nothing", true, check(fact.Check{ID: "c2", Class: "ci", Run: "make x; echo $?"}), "check-decidable alpha/01 checks\ncheck-decidable-new alpha/01 c2"},
	{"a consumer that waits for others", false, both(on1("alpha/01", func(b *tree.Brief) { b.Handoffs = []fact.Handoff{{Consumer: "alpha/02"}} }), dependsOn("alpha/02", "alpha/03")), "handoff alpha/01 alpha/02"},
	{"finished work waited for its reader", false, both(dependsOn("alpha/04", "alpha/02"), dependsOn("alpha/02", "alpha/04")), ""},
	{"it waits for itself", false, dependsOn("alpha/02", "alpha/02"), "ref-resolves alpha/02 depends alpha/02\nwave-order alpha/02 alpha/02"},
	{"a folder nobody ever made", false, on1("alpha/03", func(b *tree.Brief) { b.Files = []string{"y/z/"} }), "files-missing alpha/03 files | y/z"},
	{"a folder that went", false, both(on1("alpha/03", func(b *tree.Brief) { b.Files = []string{"y/z/"} }), func(t *tree.Tree) { t.Git.Touched["y/z/a.go"] = &tree.Commit{Hash: "b", At: ago(3)} }), ""},
	{"a folder with a longer name went", false, both(on1("alpha/03", func(b *tree.Brief) { b.Files = []string{"y/z"} }), func(t *tree.Tree) { t.Git.Touched["y/zz/a.go"] = &tree.Commit{Hash: "b", At: ago(3)} }), "files-missing alpha/03 files | y/z"},
	{"changed, and it is not said to be done yet", false, on1("alpha/02", func(b *tree.Brief) { b.Consumers = []string{"`x/no.go`: fixed-here"} }), ""},
	{"a finding against another stream's brief", false, finding("control", "alpha/brief-04"), ""},
	{"a finding stopped by open work", false, finding("control", "alpha/02"), "finding-recurring docs/streams/findings/F-slow-to-start.md control"},
	{"a finding stopped by a brief that is gone", false, finding("control", "alpha/77"), "finding-recurring docs/streams/findings/F-slow-to-start.md control"},
	{"a settled finding needs no control", false, both(settled, finding("control", "")), ""},
	{"no publication is stated for a neighbour", false, func(t *tree.Tree) {
		t.Reg.Publication = append(t.Reg.Publication, tree.Publication{Path: "docs/streams/example-track", Disposition: "copy"}, tree.Publication{Path: "docs/streams/example-track-private/x/", Disposition: "copy"})
	}, ""},
	{"a row without a file among files", false, both(on1("alpha/02", func(b *tree.Brief) { b.Path, b.Meta = "", nil })), "table-agreement docs/streams/alpha/README.md 02"},
	{"a check of a kind of place that has no variables", false, check(fact.Check{ID: "c2", Class: "host", Env: "host:disposable-postgres", Run: "make x", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}), ""},
	{"an outcome of none", false, setMeta("alpha/01", "outcome", "none"), ""},
	{"files that are still to be made", false, on1("alpha/02", func(b *tree.Brief) { b.Files = []string{"y/z.go"} }), ""},
	{"left to an issue", false, consumer("`x/no.go`: follow-up #12"), ""},
	{"left to an issue and to a brief that is gone", false, consumer("`x/no.go`: follow-up alpha/77, or #12"), ""},
	{"decided by whoever will", false, func(t *tree.Tree) { set(t.Reg.Decisions, 0, "decided-by", "human:<name>") }, ""},
}

var everySayingOfStates = []saying{
	{"a file whose name is no brief's", false, on1("alpha/01", func(b *tree.Brief) { b.Path = "docs/streams/alpha/notes.md" }), "brief-identity alpha/01 file"},
	{"a file without a number", false, on1("alpha/01", func(b *tree.Brief) { b.Path = "docs/streams/alpha/brief-first.md" }), "brief-identity alpha/01 file"},
	{"a brief without a slug", false, on1("alpha/01", func(b *tree.Brief) { b.Path = "docs/streams/alpha/brief-01.md" }), ""},
	{"the first schema", false, setMeta("alpha/01", "schema", "brief-v1", "brief", "alpha/01"), ""},
	{"the first schema, another id", false, setMeta("alpha/01", "schema", "brief-v1", "brief", "alpha/02"), "brief-identity alpha/01 brief"},
	{"no list of repositories", false, func(t *tree.Tree) { t.Reg.Aliases = nil }, "brief-identity alpha/01 brief | is missing\nbrief-identity alpha/02 brief\nbrief-identity alpha/03 brief\nbrief-identity alpha/04 brief"},
	{"an id with a version", false, setMeta("alpha/01", "brief", "cell:here:alpha:01@2"), "brief-identity alpha/01 brief | want <cell>"},
	{"a placeholder", false, setMeta("alpha/issue-9", "blocked", "awaiting-issue-response", "blockedAt", "2026-10-01T00:00:00Z"), ""},
	{"a placeholder of another id", false, setMeta("alpha/issue-9", "brief", "alpha/issue-8"), "placeholder-schema alpha/issue-9 brief"},
	{"a placeholder file of no issue", false, on1("alpha/issue-9", func(b *tree.Brief) { b.Path = "docs/streams/alpha/nine.md" }), "placeholder-schema alpha/issue-9 brief\nplaceholder-schema alpha/issue-9 issue"},
	{"a stream that is parked", false, func(t *tree.Tree) { t.Streams[1].Meta["tiering"], t.Streams[1].Meta["max-concurrent"] = "all", 4 }, ""},
	{"a stream with empty tiering", false, func(t *tree.Tree) { t.Streams[1].Meta["tiering"], t.Streams[1].Meta["max-concurrent"] = "", 0 }, "stream-schema " + beta + " max-concurrent\nstream-schema " + beta + " tiering"},
	{"checks that know their place", false, func(t *tree.Tree) {
		t.Repo, t.Config.Repos = "o/here", map[string]string{"o/here": "public", "o/open": "public"}
		for i, c := range []fact.Check{{Class: "ci", Run: "go run x", Repos: []string{"o/open"}, In: "open", Needs: []string{"containers"}, Tags: []string{"mutation", "shell:pwsh"}},
			{Class: "service", Env: "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN", Run: "x"}, {Class: "service", Env: "service:db:ASSAY_TEST_A,ASSAY_TEST_B", Run: "x"}, {Class: "host", Run: "x"}} {
			c.ID, c.Expect = "k"+string(rune('1'+i)), []fact.Expect{{Kind: "exit", Value: "0"}}
			check(c)(t)
		}
	}, "check-decidable alpha/01 checks | (k1)"},
	{"checks that do not", false, func(t *tree.Tree) {
		for i, c := range []fact.Check{{Class: "ci", Run: "x", Repos: []string{"o/r/x"}}, {Class: "ci", Run: "x", In: "beside"}, {Class: "ci", Run: "x", Needs: []string{"luck"}}, {Class: "ci", Run: "x", Env: "moon"},
			{Class: "service", Env: "service:db:ASSAY_TEST_A,ASSAY_TEST_A", Run: "x"}, {Class: "service", Env: "service:db:ASSAY_TEST_A=1", Run: "x"}, {Class: "host", Env: "host:box:ASSAY_TEST_A", Run: "x"}} {
			c.ID, c.Expect = "k"+string(rune('1'+i)), []fact.Expect{{Kind: "exit", Value: "0"}}
			check(c)(t)
		}
	}, "check-decidable alpha/01 checks | (k1, k2, k3, k4)\ncheck-schema alpha/01 k1 | want the name of a repository\ncheck-schema alpha/01 k2 | starts in\ncheck-schema alpha/01 k3 | needs\ncheck-schema alpha/01 k4 | has environment\ncheck-schema alpha/01 k5 | twice\ncheck-schema alpha/01 k6 | want service:\ncheck-schema alpha/01 k7"},
	{"a small brief in parts", false, both(on1("alpha/01", func(b *tree.Brief) { b.Effort = "S" }), setMeta("alpha/01", "effort", "S", "parallel-streams", []any{m{"name": "a", "files": []any{"x/a.go"}}})), "brief-advice alpha/01 parallel-streams"},
	{"a small brief that says it has no parts", false, both(on1("alpha/01", func(b *tree.Brief) { b.Effort = "S" }), setMeta("alpha/01", "effort", "S", "parallel-streams", []any{})), ""},
	{"a middling brief in parts", false, setMeta("alpha/01", "parallel-streams", []any{m{"name": "a", "files": []any{"x/a.go"}}}), ""},
	{"an old brief without an outcome", false, both(on1("alpha/01", func(b *tree.Brief) { b.Authored = outcomeFrom.AddDate(0, 0, -1); delete(b.Meta, "outcome") })), ""},
	{"streams that name their repository", false, func(t *tree.Tree) { t.Streams[1].Repo, t.Archived[0].Repo = "org/here", "org/here" }, ""},
	{"three with one number", false, func(t *tree.Tree) {
		for _, n := range []string{"1", "001"} {
			b := *t.ByID["alpha/01"]
			b.ID = fact.ID("alpha/" + n)
			b.Placeholder = true
			t.Archived[0].Briefs = append(t.Archived[0].Briefs, &b)
		}
	}, "archived-open alpha/001 state\narchived-open alpha/1 state\nunique-id alpha/001 number\nunique-id alpha/1 number"},
	{"gaps", false, func(t *tree.Tree) {
		t.Gaps = []tree.Gap{{Path: "docs/a.md", Why: "x: y", Blocks: true}, {Path: "docs/b.md", Why: "x: y"}, {Path: t.ByID["alpha/01"].Path, Why: "row: first"}, {Path: t.ByID["alpha/01"].Path, Why: "row: next"}, {Path: t.ByID["alpha/02"].Path, Why: "date: odd"}}
	}, "not-checked docs/b.md x: y\nnot-checked docs/streams date | 1 old record could not be read in full (date), the first in docs/streams/alpha/brief-02-x.md (odd)\nnot-checked docs/streams row | 2 old records could not be read in full (row), the first in docs/streams/alpha/brief-01-x.md (first)\nunreadable docs/a.md x: y"},
	{"a private stream below another rule", false, func(t *tree.Tree) {
		t.Reg.Publication = append(t.Reg.Publication, tree.Publication{Path: "docs/streams/", Disposition: "copy"}, tree.Publication{Path: "docs/streams/example-track-private/README.md", Disposition: "copy"}, tree.Publication{Path: "docs/streams/example-track", Disposition: "copy"}, tree.Publication{Path: "docs/streams/example-track-private/records/long/", Disposition: "copy"})
	}, ""},
	{"a private stream below a file's rule", false, func(t *tree.Tree) {
		t.Reg.Publication = []tree.Publication{{Path: "docs/", Disposition: "do-not-copy"}, {Path: "docs/streams/example-track", Disposition: "copy"}, {Path: "docs/streams/example-track-private-too/", Disposition: "copy"}}
	}, ""},
	{"examples", false, func(t *tree.Tree) {
		d := "docs/streams/alpha/runs"
		for p, k := range map[string]tree.PathKind{d: tree.Dir, d + "/" + tree.ExamplesFile: tree.File, d + "/a.md": tree.File, d + "/x.md": tree.Dir, d + "/b.txt": tree.File, "docs/streams/alpha/c.md": tree.File, "docs/x/y/" + tree.ExamplesFile: tree.File, "docs/streams/" + tree.ExamplesFile: tree.File} {
			t.Paths[p] = k
		}
	}, "examples-left-out docs/streams/alpha/runs " + tree.ExamplesFile + " | 1 document are"},

	{"a stream that keeps records needs no row", false, func(t *tree.Tree) { t.Streams[0].Native, t.ByID["alpha/01"].InTable = true, false }, ""},
	{"placeholders outside the table", false, on1("alpha/issue-9", func(b *tree.Brief) { b.Meta["schema"] = "placeholder-v1"; b.Legacy = &tree.Legacy{Wave: 4} }), ""},
	{"a table without files", false, func(t *tree.Tree) {
		t.Streams[1].Briefs = []*tree.Brief{{ID: "example-track-private/01", InTable: true, Stream: t.Streams[1], State: fact.State{Status: fact.Todo}}}
	}, ""},
	{"an old page without a row", false, func(t *tree.Tree) {
		t.Streams[1].Briefs = []*tree.Brief{{ID: "example-track-private/01", Path: "docs/streams/example-track-private/01.md", Stream: t.Streams[1], State: fact.State{Status: "odd"}, Legacy: &tree.Legacy{Wave: 3}}}
	}, ""},
	{"verified without a record", false, on1("alpha/04", func(b *tree.Brief) { b.State = fact.State{Status: fact.Verified} }), "closed-without-record alpha/04 state"},
	{"done by a review", false, on1("alpha/04", func(b *tree.Brief) { b.State = fact.State{Status: fact.Done, Review: &fact.Event{}} }), ""},
	{"done by an approval", false, on1("alpha/04", func(b *tree.Brief) { b.State = fact.State{Status: fact.Done, Approvals: []*fact.Event{{}}} }), ""},
	{"withdrawn work in the archive", false, both(state("gone/01", fact.Withdrawn), setMeta("gone/01", "x", "y")), ""},
	{"a page in the archive", false, func(t *tree.Tree) {
		t.Archived[0].Briefs = append(t.Archived[0].Briefs, &tree.Brief{ID: "gone/02", Path: "docs/archive/gone/x.md", Stream: t.Archived[0], State: fact.State{Status: fact.Todo}})
	}, ""},
	{"nothing but issues, all closed", false, func(t *tree.Tree) {
		t.Streams[1].Briefs = []*tree.Brief{{ID: "example-track-private/issue-1", Path: "docs/streams/example-track-private/done/issue-1.md", Placeholder: true, Archived: true, State: fact.State{Status: fact.Done}}}
	}, "placeholder-done example-track-private/issue-1 state"},
	{"delivered yesterday, not run", false, on1("alpha/03", notRun), ""},
	{"delivered long ago, not run", false, on1("alpha/03", func(b *tree.Brief) { b.Events[0].At = ago(9); notRun(b) }), "unproven alpha/03 checks | for 9 days"},
	{"begun long ago, delivered now", false, on1("alpha/03", func(b *tree.Brief) { b.Events[0].At = ago(9); notRun(b); b.State.Delivery = &fact.Event{At: ago(1)} }), ""},
	{"delivered nobody knows when", false, on1("alpha/03", func(b *tree.Brief) { b.Events[0].At = time.Time{}; notRun(b) }), ""},
	{"in work for long", false, on1("alpha/01", func(b *tree.Brief) { b.Events[0].At = ago(30); notRun(b) }), ""},
	{"failed after the last change", false, on1("alpha/03", failedAt(4, "x/a.go", "x/b.go")), "files-missing alpha/03 files"},
	{"failed before the last change", false, on1("alpha/03", failedAt(6, "x/a.go")), "failed-then-changed alpha/03 checks | on 2026-10-26 and aaa changed"},
	{"failed the same day", false, on1("alpha/03", func(b *tree.Brief) {
		failedAt(5, "x/a.go")(b)
		b.State.LastRun.At = ago(5).Add(-time.Hour)
		b.State.LastRun.DateOnly = true
	}), ""},
	{"passed before the last change", false, on1("alpha/03", func(b *tree.Brief) { failedAt(6, "x/a.go")(b); b.State.LastRun.Run.Verdict = fact.Pass }), ""},
	{"a check failed before the last change", false, on1("alpha/03", calledPass(6, "x/a.go")), "failed-then-changed alpha/03 checks | on 2026-10-26 and aaa changed"},
	{"failed before the change, verified since", false, on1("alpha/04", failedAt(6, "x/a.go")), ""},
	{"delivered and in work", false, func(t *tree.Tree) { t.Git.Delivered["alpha/01"] = []*tree.Commit{{Hash: "0123456789abc"}} }, "landed alpha/01 state | 012345678 on main"},
	{"delivered in part", false, func(t *tree.Tree) {
		t.Git.Delivered["alpha/01"], t.ByID["alpha/01"].Delivers = []*tree.Commit{{Hash: "0"}}, []tree.Delivers{{Covers: "all"}, {Covers: "partial"}}
	}, ""},
	{"delivered and recorded", false, func(t *tree.Tree) { t.Git.Delivered["alpha/03"] = []*tree.Commit{{Hash: "0"}} }, ""},
	{"a question that is not due", false, both(dependsOn("alpha/02", "alpha/01"), on1("alpha/02", func(b *tree.Brief) { b.Gate = "human" })), ""},
	{"a question behind nothing we see", false, both(dependsOn("alpha/02", "org/here#4"), on1("alpha/02", func(b *tree.Brief) { b.Gate = "human" })), "ref-resolves alpha/02 depends org/here#4"},
	{"a question behind finished work", false, both(dependsOn("alpha/02", "alpha/04"), on1("alpha/02", func(b *tree.Brief) { b.Gate = "human" })), "decision-unfiled alpha/02 decision-issue"},
	{"a question of work begun too early", false, both(dependsOn("alpha/01", "alpha/02"), on1("alpha/01", func(b *tree.Brief) { b.Gate = "human" })), "decision-unfiled alpha/01 decision-issue"},
	{"a question after a run that passed", false, forAPerson("alpha/03", as), "decision-unfiled alpha/03 decision-issue | the sign-off card is missing"},
	{"a question after a run that left a failure out", false, forAPerson("alpha/03", func(b *tree.Brief) {
		b.State.Result = map[string]fact.CheckResult{b.Checks[0].ID: {ID: b.Checks[0].ID, Result: fact.Fail}}
	}), "decision-unfiled alpha/03 decision-issue | open the issue"},
	{"a question after a failure that stands", false, forAPerson("alpha/03", failedAt(4, "x/a.go")), "decision-unfiled alpha/03 decision-issue | open the issue"},
	{"a question after a check failed", false, forAPerson("alpha/03", calledPass(4, "x/a.go")), "decision-unfiled alpha/03 decision-issue | open the issue"},
	{"a question after a check failed, now stale", false, forAPerson("alpha/03", calledPass(6, "x/a.go")), "decision-unfiled alpha/03 decision-issue | on 2026-10-26 and aaa changed"},
	{"a question after a stale failure", false, forAPerson("alpha/03", failedAt(6, "x/a.go")), "decision-unfiled alpha/03 decision-issue | on 2026-10-26 and aaa changed"},
	{"a stale failure of an issue", false, both(forAPerson("alpha/03", failedAt(4, "x/a.go")), on1("alpha/03", func(b *tree.Brief) { b.Issues = []string{"12"} }), func(t *tree.Tree) {
		t.Git.Commits = []*tree.Commit{{Hash: "d", Subject: "count again (#120)", At: ago(1), Code: true}, {Hash: "c", Subject: "tell of #12", At: ago(1)}, {Hash: "bbb", Subject: "mend #12", At: ago(2), Code: true}}
	}), "decision-unfiled alpha/03 decision-issue | on 2026-10-28 and bbb changed"},
	{"a failure in a cut history", false, both(forAPerson("alpha/03", failedAt(4, "x/a.go")), func(t *tree.Tree) { t.Git.Shallow = true }), "decision-unfiled alpha/03 decision-issue | is not known"},
	{"a cut commit that names the issue", false, cutHistory(&tree.Commit{Hash: "bbb", Subject: "mend #12", At: ago(1), Code: true}), "decision-unfiled alpha/03 decision-issue | is not known"},
	{"work above the cut", false, cutHistory(&tree.Commit{Hash: "ccc", Parents: []string{"bbb"}, At: ago(1), Files: []string{"x/a.go"}}), "decision-unfiled alpha/03 decision-issue | and ccc changed"},
	{"work above the cut and older than it", false, cutHistory(&tree.Commit{Hash: "bbb", At: ago(1), Files: []string{"x/a.go"}}, &tree.Commit{Hash: "ccc", Parents: []string{"aaa"}, At: ago(2), Files: []string{"x/a.go"}}), "decision-unfiled alpha/03 decision-issue | and ccc changed"},
	{"a delivery at the cut", false, both(cutHistory(&tree.Commit{Hash: "bbb", At: ago(1)}), broughtIn(0, 0)), "decision-unfiled alpha/03 decision-issue | and bbb changed"},
	{"a merge that brings a cut in", false, both(cutHistory(&tree.Commit{Hash: "ccc", Parents: []string{"aaa", "bbb"}, At: ago(1)}, &tree.Commit{Hash: "bbb", At: ago(9)}), broughtIn(0, 0, 1)), "decision-unfiled alpha/03 decision-issue | is not known"},
	{"a merge that brings a cut in and names the brief", false, both(cutHistory(&tree.Commit{Hash: "ccc", Parents: []string{"aaa", "bbb"}, At: ago(1), Briefs: []fact.ID{"alpha/03"}}, &tree.Commit{Hash: "bbb", At: ago(9)}), broughtIn(0, 0, 1)), "decision-unfiled alpha/03 decision-issue | and ccc changed"},
	{"a delivery above the cut", false, both(cutHistory(&tree.Commit{Hash: "ccc", Parents: []string{"bbb"}, At: ago(1)}, &tree.Commit{Hash: "bbb", At: ago(9)}), broughtIn(0, 0)), "decision-unfiled alpha/03 decision-issue | and ccc changed"},
	{"a question that was asked", false, on1("alpha/01", func(b *tree.Brief) { b.Gate, b.DecisionIssue = "human", 4 }), ""},
	{"in the wave of finished work", false, on1("alpha/01", func(b *tree.Brief) { b.Depends = []string{"alpha/04"} }), ""},
	{"a part of its own", false, part("05b", "", as), ""},
	{"a part that is as strict", false, both(on1("alpha/01", func(b *tree.Brief) {
		b.Risk.Customer, b.Risk.Regulatory, b.Risk.Irreversible, b.Risk.SensitiveData = true, true, true, true
	}), part("01b", "", func(b *tree.Brief) {
		b.Risk.Customer, b.Risk.Regulatory, b.Risk.Irreversible, b.Risk.SensitiveData = true, true, true, true
	})), ""},
	{"a part that forgets the regulator", false, both(on1("alpha/01", func(b *tree.Brief) { b.Risk.Regulatory = true }), part("05", "alpha/01", as)), "split-flags alpha/05 risk.regulatory"},
	{"a part that says it can be undone", false, both(on1("alpha/01", func(b *tree.Brief) { b.Risk.Irreversible = true }), part("05", "alpha/01", as)), "split-flags alpha/05 risk.irreversible"},
	{"a part that forgets the data", false, both(on1("alpha/01", func(b *tree.Brief) { b.Risk.SensitiveData = true }), part("05", "alpha/01", as)), "split-flags alpha/05 risk.sensitive-data"},
	{"a part that is stricter", false, part("01b", "", func(b *tree.Brief) { b.Risk.Customer, b.Risk.Irreversible, b.Risk.SensitiveData = true, true, true }), ""},
	{"a part of itself", false, part("05", "alpha/05", as), "split-flags alpha/05 split-from | itself"},
	{"a part of what is gone", false, part("05", "alpha/66", as), "split-flags alpha/05 split-from | is gone"},
}

// cutHistory is a failure that stands for a person, in a shallow clone with these commits, newest first.
// regression: #10705
func cutHistory(commits ...*tree.Commit) func(*tree.Tree) {
	return both(forAPerson("alpha/03", failedAt(4, "x/a.go")), on1("alpha/03", func(b *tree.Brief) { b.Issues = []string{"12"} }), func(t *tree.Tree) {
		t.Git.Shallow, t.Git.Commits, t.Git.Touched = true, commits, map[string]*tree.Commit{}
		for _, c := range slices.Backward(commits) {
			for _, f := range c.Files {
				t.Git.Touched[f] = c
			}
		}
	})
}

// broughtIn: the commit at this place delivered the brief, and brought these in.
func broughtIn(at int, brought ...int) func(*tree.Tree) {
	return func(t *tree.Tree) {
		m := t.Git.Commits[at]
		t.Git.Delivered["alpha/03"], t.Git.Landing = []*tree.Commit{m}, map[*tree.Commit]*tree.Commit{}
		for _, i := range brought {
			t.Git.Landing[t.Git.Commits[i]] = m
		}
	}
}

func TestAllThatIsSaid(t *testing.T) {
	for _, c := range slices.Concat(everySaying, everySayingBeside, everySayingOfStates) {
		tr := clean()
		if c.base {
			tr.Base = clean()
		}
		c.do(tr)
		var got []string
		for _, f := range tree.Run(tr, Table) {
			got = append(got, strings.TrimSpace(f.Rule+" "+subject(f)+" "+f.Key)+" | "+f.Msg)
		}
		slices.Sort(got)
		want := strings.FieldsFunc(c.says, func(r rune) bool { return r == '\n' })
		ok := len(got) == len(want)
		for i := 0; ok && i < len(got); i++ {
			what, words, _ := strings.Cut(want[i], " | ")
			ok = strings.HasPrefix(got[i], what+" | ") && strings.Contains(got[i], words)
		}
		if !ok {
			t.Errorf("%s:\n  %s\nwant\n  %s", c.name, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}
}
