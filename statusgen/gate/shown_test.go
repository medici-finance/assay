package gate

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// asked is a check that a model answers in words, and what the run says of it.
func asked(tags ...string) fact.Check {
	return fact.Check{ID: "2", Class: "model", Text: "is it sound?", Tags: tags}
}

func (w *world) judged(b *tree.Brief, base fact.Result) {
	e := w.result(b, fact.Pass, w.Git.Head)
	for i, c := range b.Checks {
		if r := &e.Run.Checks[i]; c.Class == "model" {
			r.Base, r.Output, r.Exit, r.Answer = fact.Unknown, "", nil, &fact.Answer{Asked: c.Asked(), Path: "app/main.go", Lines: "1", Reason: "it is"}
		} else {
			r.Base = base
		}
	}
	w.add(b, e, verifier)
}

// TestWordsAloneVerifyNothing: where a risk or a tag asks for the proof, one command at least must
// have failed without the work. Without one only a person can say that the work did anything.
func TestWordsAloneVerifyNothing(t *testing.T) {
	const sentence = "no check shows that this work made a difference"
	for name, c := range map[string]struct {
		gate   string
		risk   bool
		checks []fact.Check
		base   fact.Result
		person bool
		code   string // that keeps it from verified
		says   bool   // the card says that nothing shows it
	}{
		"a risk, and only a model":           {"human", true, []fact.Check{asked()}, fact.Fail, false, "no-difference", true},
		"the same, and a person said yes":    {"human", true, []fact.Check{asked()}, fact.Fail, true, "", true},
		"a tag, and only a model":            {"human", false, []fact.Check{asked("risk-bearing")}, fact.Fail, false, "no-difference", true},
		"a risk that no person was asked of": {"model", true, []fact.Check{asked()}, fact.Fail, false, "no-difference", true},
		"a command without the tag":          {"human", false, []fact.Check{testCheck("1"), asked("risk-bearing")}, fact.Pass, false, "no-difference", true},
		"the same, seen to fail":             {"human", false, []fact.Check{testCheck("1"), asked("risk-bearing")}, fact.Fail, false, "", false},
		"a command that failed before":       {"human", true, []fact.Check{testCheck("1"), asked()}, fact.Fail, false, "", false},
		"a command that never failed":        {"human", true, []fact.Check{testCheck("1"), asked()}, fact.Pass, false, "proves-nothing", true},
		"nobody saw it fail":                 {"human", true, []fact.Check{testCheck("1"), asked()}, fact.Unknown, false, "not-fail-first", true},
		"no risk and no tag":                 {"human", false, []fact.Check{testCheck("1"), asked()}, fact.Pass, false, "", true},
		"no risk, no tag, only a model":      {"human", false, []fact.Check{asked()}, fact.Fail, false, "", true},
		"no risk, no tag, seen to fail":      {"human", false, []fact.Check{testCheck("1")}, fact.Fail, false, "", false},
		"nothing guards it":                  {"model", false, []fact.Check{asked("risk-bearing")}, fact.Fail, false, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, old := closable()
			delete(w.Forge.Issues, old.Number)
			b.Gate, b.Risk, b.Checks = c.gate, fact.Risk{Customer: c.risk}, c.checks
			b.Events = b.Events[:len(b.Events)-1]
			w.judged(b, c.base)
			if c.person {
				w.say(b, ada, "approve x/01 delivery")
			}
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
			why := Decide(w.Tree, b.ID, fact.Verified).Reasons
			if i := slices.IndexFunc(why, func(r Reason) bool { return r.Code == "no-difference" }); i >= 0 && !strings.Contains(why[i].Detail, sentence) {
				t.Errorf("it says %q", why[i].Detail)
			}
			if c.gate == "model" && !c.risk {
				return
			}
			if !c.person {
				if v := Decide(w.Tree, b.ID, fact.Done); v.Result == fact.Pass {
					t.Error("it is done without a person")
				}
			}
			if got := New(w.Tree).Counted(b).Unshown; got != (c.says && !c.person) {
				t.Errorf("work may build on it: %v", !got)
			}
			if plan := cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree)); len(plan) == 1 {
				if says := strings.Contains(strings.ToLower(plan[0].Body), sentence); says != c.says {
					t.Errorf("the card says so: %v", says)
				}
			} else if !c.person && (c.code == "" || c.code == "no-difference") {
				t.Error("there is no card for the person")
			}
		})
	}
}

// A card that hides what is missing is no card, and what a person closed for it counts for nothing.
func TestACardCannotClaimADifference(t *testing.T) {
	w, b, card := closable()
	b.Risk = fact.Risk{}
	w.fold()
	card.Body = cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree))[0].Body
	if r, why := cards.Current(w.Tree, b, card.Body, New(w.Tree)); r != fact.Pass || !strings.Contains(card.Body, `"fell":true`) {
		t.Fatalf("%v %s", r, why)
	}
	b.Events[len(b.Events)-1].Run.Checks[0].Base = fact.Pass
	w.fold()
	if r, _ := cards.Current(w.Tree, b, card.Body, New(w.Tree)); r != fact.Fail {
		t.Errorf("the card still says that a check failed without the work: %v", r)
	}
}
