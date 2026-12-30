package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func whys(v Verdict) string {
	var out []string
	for _, r := range v.Reasons {
		out = append(out, r.Detail)
	}
	return strings.Join(out, "\n")
}

func stopsFor(w *world, code string) bool {
	for _, f := range Transitions(w.Tree) {
		if f.Rule == "gate-"+code {
			return true
		}
	}
	return false
}

// A run is the verifier's when the verifier's account committed it. Committed by the builder it is
// refused, and the refusal names the builder. When the history was cut off before that commit nobody
// can say, and then it is called neither.
func TestWhoCommittedARun(t *testing.T) {
	for _, inChange := range []bool{false, true} {
		run := func(by fact.Actor) (*world, *tree.Brief) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			e := w.result(b, fact.Pass, w.Git.Head)
			if inChange {
				w = w.branch()
				b = w.ByID["x/1"]
			}
			w.add(b, e, by)
			return w, b
		}
		w, b := run(verifier)
		allowed(t, w, b.ID, fact.Verified)
		if stopsFor(w, "actor-forged") {
			t.Errorf("in a change %t: the verifier's own run was stopped", inChange)
		}

		w, b = run(builder)
		refused(t, w, b.ID, fact.Verified, "actor-forged")
		if v := Decide(w.Tree, b.ID, fact.Verified); v.Result != fact.Fail || !strings.Contains(whys(v), "builder[bot] committed it") {
			t.Errorf("in a change %t: %s, %s", inChange, v.Result, whys(v))
		}
		if inChange {
			stopped(t, w, "actor-forged")
		}

		w, b = run(verifier)
		w.Git.Commits[0].Wrote = nil
		delete(w.Git.Records, written(b.Events[len(b.Events)-1].Src))
		w.Git.Shallow = true
		refused(t, w, b.ID, fact.Verified, "event-unlanded")
		if v := Decide(w.Tree, b.ID, fact.Verified); v.Result != fact.Unknown || has(v.Reasons, "actor-forged") || has(v.Reasons, "own-work") {
			t.Errorf("in a change %t, cut off: %s, %s", inChange, v.Result, whys(v))
		}
	}
}

// What a run calls its runner makes nobody independent. The account does.
func TestALabelMakesNobodyIndependent(t *testing.T) {
	for _, name := range []string{builder.Login, verifier.Login, "non-implementer", "builder[bot] (non-implementer)"} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.By = fact.Actor{Login: name, UID: builder.UID, Kind: "app"}
		w.add(b, e, builder)
		refused(t, w, b.ID, fact.Verified, "own-work")
	}
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.pass(b)
	allowed(t, w, b.ID, fact.Verified)
}

// A run that calls itself a pass does not cover a check that could not run in it.
func TestAPassOverACheckThatDidNotRun(t *testing.T) {
	for r, code := range map[fact.Result]string{fact.Pass: "", fact.Held: "check-held", fact.Unknown: "check-unknown"} {
		for _, reviewed := range []bool{false, true} {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2")) })
			w.deliver(b, builder)
			if reviewed {
				w.review(b, reviewer)
			}
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[1].Result = r
			w.add(b, e, verifier)
			if code == "" {
				allowed(t, w, b.ID, fact.Verified)
				continue
			}
			refused(t, w, b.ID, fact.Verified, code)
			if v := Decide(w.Tree, b.ID, fact.Verified); !strings.Contains(whys(v), "check 2 ") || strings.Contains(whys(v), "check 1 ") {
				t.Errorf("%s: %s", r, whys(v))
			}
		}
	}
}

// Guarded work starts from an approved design record. Other work needs none, and what has not
// started is not asked yet.
func TestWhichWorkNeedsADesign(t *testing.T) {
	record := []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada 2026-11-01", "ruling": ""}}}
	for name, c := range map[string]struct {
		change func(*tree.Brief)
		detail string // "" when it may start
	}{
		"guarded, with its record":          {func(b *tree.Brief) { guardedBrief(b); b.Design = "DR-a" }, ""},
		"guarded, without a record":         {guardedBrief, "cites an approved design record before work starts"},
		"guarded, a record nobody can find": {func(b *tree.Brief) { guardedBrief(b); b.Design = "DR-b" }, "the design record DR-b does not exist"},
		"not guarded":                       {nil, ""},
	} {
		w := newWorld()
		w.Reg.Decisions = record
		b := w.brief("1", func(b *tree.Brief) {
			b.Authored = designCutover.AddDate(0, 0, 1)
			if c.change != nil {
				c.change(b)
			}
		})
		if c.detail == "" {
			allowed(t, w, b.ID, fact.InProgress)
		} else if refused(t, w, b.ID, fact.InProgress, "needs-design"); !strings.Contains(whys(Decide(w.Tree, b.ID, fact.InProgress)), c.detail) {
			t.Errorf("%s: %s", name, whys(Decide(w.Tree, b.ID, fact.InProgress)))
		}
		w = w.branch()
		if stopsFor(w, "needs-design") {
			t.Errorf("%s: stopped before it started", name)
		}
		w.state(w.ByID[b.ID], fact.InProgress)
		if got := stopsFor(w, "needs-design"); got != (c.detail != "") {
			t.Errorf("%s: its start was stopped: %t", name, got)
		}
	}
}
