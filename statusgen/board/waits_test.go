package board

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestACheckThatWaitsIsABuildersMove(t *testing.T) {
	const mend = "the fixture needs a second file"
	cs := func(waits string) func(*tree.Brief) {
		return checks(fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b", Waits: waits})
	}
	act := func(i *tree.Issue, waits string, s fact.Status, with ...func(*tree.Brief)) (Bucket, string, string) {
		br := brief("a/01", s, 3, append([]func(*tree.Brief){cs(waits), ran(1, fact.Pass, nil)}, with...)...)
		w := world(stream("a", "P1", br))
		if i != nil {
			w.Forge = &tree.Forge{Issues: map[int]*tree.Issue{i.Number: i}}
		}
		bucket, owner, act := bucketOf(says{before: []gate.Reason{{Code: "needs-review", Owner: "reviewer", Result: fact.Held}}}, w, br, nil)
		return bucket, owner, act.String()
	}
	for _, s := range []fact.Status{fact.Implemented, fact.Verified} {
		for name, with := range map[string][]func(*tree.Brief){
			"passed":        nil,
			"a person ends": {func(b *tree.Brief) { b.Gate = "human" }},
			"it was held":   {ran(0, fact.Held, &fact.Blocker{Kind: "environment", Ref: "no login"})},
			"it fell":       {ran(0, fact.Fail, nil)},
		} {
			if bucket, owner, does := act(nil, mend, s, with...); bucket != Rework || owner != "worker" || !strings.Contains(does, "check 2: "+mend) || strings.Contains(does, "check 1") {
				t.Errorf("%s, %s: %s %s %q", s, name, bucket, owner, does)
			}
			if bucket, _, does := act(nil, "", s, with...); (bucket == Rework) != (name == "it fell") || strings.Contains(does, "builder") {
				t.Errorf("%s, %s, without the word: %s %q", s, name, bucket, does)
			}
		}
	}

	// What a person has to do does not leave their list, and says what comes after it.
	task := &tree.Issue{Number: 9, State: "open", Labels: []string{tree.AsksAPerson}}
	asks := ran(0, fact.Held, &fact.Blocker{Kind: "human-action", Ref: "#9"})
	if bucket, _, does := act(task, mend, fact.Implemented, asks); bucket != OnlyYou || !strings.HasSuffix(does, "check 2: "+mend) || strings.Contains(does, "run checks") {
		t.Errorf("%s %q", bucket, does)
	}
}

func TestTheBoardNamesEveryCheckThatWaits(t *testing.T) {
	waits := func(what string) func(*tree.Brief) {
		return checks(fact.Check{ID: "1", Class: "ci", Run: "a", Waits: what})
	}
	done := brief("a/01", fact.Done, 9, waits("a second file"))
	b := Build(world(stream("a", "P1", done, brief("a/02", fact.Withdrawn, 9, waits("nothing")), brief("a/03", fact.Todo, 1, waits("")))), Options{})
	page := b.Status()
	if !strings.Contains(page, "## Checks that wait for a builder (1)") || !strings.Contains(page, "| a/01 | done | 1 | a second file |") || strings.Contains(page, "a/02 | withdrawn") {
		t.Error(page)
	}
	if done.State.Status != fact.Done || b.Debt.Done != 1 || len(b.Waiting) != 0 {
		t.Errorf("a finished brief is open again: %+v", b.Waiting)
	}
	done.Checks[0].Waits = ""
	if page := Build(world(stream("a", "P1", done)), Options{}).Status(); strings.Contains(page, "wait for a builder") {
		t.Error(page)
	}
}

// Whoever starts early on a contract check waits for the builder too, and nobody is told to run it again.
func TestAContractThatWaits(t *testing.T) {
	for waits, want := range map[string]string{"": "the contract check did not finish", "a second file": "contract-waits-for-a-builder"} {
		p := brief("a/01", fact.Implemented, 5, func(b *tree.Brief) { b.Gate = "human" }, checks(fact.Check{ID: "3", Class: "ci", Run: "a"}), ran(4, fact.Pass, nil),
			checks(fact.Check{ID: "3", Class: "ci", Run: "a", Waits: waits}),
			event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4, Merge: strings.Repeat("a", 40)}}), ran(3, fact.Held, nil))
		p.Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
		b := Build(landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01"))))), Options{})
		if why := b.Decision("a/02").Reasons; len(why) != 1 || why[0].Detail != want {
			t.Errorf("waits %q: %+v", waits, why)
		}
	}
	reworded := fact.Check{ID: "3", Class: "ci", Run: "b"}
	for _, waits := range []string{"", "a second file"} {
		reworded.Waits = waits
		p := brief("a/01", fact.Implemented, 5, checks(fact.Check{ID: "3", Class: "ci", Run: "a"}), ran(4, fact.Pass, nil), checks(reworded))
		if again := len(lapses(p).again()) > 0; again != (waits == "") {
			t.Errorf("waits %q: run again: %t", waits, again)
		}
	}
}
