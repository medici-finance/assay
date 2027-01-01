package board

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// handed is a producer a/01 that landed and is not verified, with a pass for the check that its handoffs
// to these consumers name.
func handed(to ...string) *tree.Brief {
	p := brief("a/01", fact.Implemented, 5, checks(fact.Check{ID: "3", Class: "ci", Run: "true"}),
		event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4, Merge: strings.Repeat("a", 40)}}), ran(4, fact.Pass, nil))
	for _, c := range to {
		p.Handoffs = append(p.Handoffs, fact.Handoff{Consumer: c, Needs: "landed", Contract: "3"})
	}
	return p
}

// Nothing showed that Next-up and a drive go by the answer that the verdict gives about a handoff,
// and a board that had not asked the forge did not say so in the word that the desks look for.
// regression: #8982
func TestEligibilityHandoffEdge(t *testing.T) {
	gated := func(on string) func(*tree.Brief) {
		return func(b *tree.Brief) { b.Gates = append(b.Gates, fact.Edge{Ref: on, Type: "release-gate"}) }
	}
	both := func(b *tree.Brief) { depends("a/01")(b); gated("a/01")(b) }
	undecided := func(b *tree.Brief) {
		depends("a/01")(b)
		b.Gates = []fact.Edge{{Ref: "o/here#9", Type: "human-gate"}}
	}
	for name, c := range map[string]struct {
		to      string // whom the handoff of a/01 names
		edit    func(*tree.Brief)
		unread  bool   // nobody asked the forge, and nothing else ties the landing to the brief
		verdict string // with what holds it
		handoff string
		starts  bool // in Next-up and in the drive
	}{
		"no handoff":               {"", depends("a/01"), false, "held a/01 build-dep unsatisfied it is implemented", "", false},
		"a handoff to another":     {"a/04", depends("a/01"), false, "held a/01 build-dep unsatisfied it is implemented", "", false},
		"a receipt":                {"a/03", depends("a/01"), false, "eligible", "satisfied", true},
		"a second edge":            {"a/03", depends("a/01", "a/02"), false, "held a/02 build-dep unsatisfied it is todo", "satisfied", false},
		"a gate on the same brief": {"a/03", both, false, "held a/01 release-gate unsatisfied it is implemented", "satisfied", false},
		"only a gate":              {"a/03", gated("a/01"), false, "held a/01 release-gate unsatisfied it is implemented", "", false},
		"nobody has decided":       {"a/03", undecided, false, "held o/here#9 human-gate unsatisfied the issue is open", "satisfied", false},
		"nobody asked the forge":   {"a/03", depends("a/01"), true, "could-not-check a/01 build-dep could-not-check receipt-unavailable-offline", "could-not-check receipt-unavailable-offline", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := handed()
			if c.to != "" {
				p = handed(c.to)
			}
			w := landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1), brief("a/03", fact.Todo, 1, c.edit), brief("a/04", fact.Withdrawn, 1))))
			w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"brief": "a/03"})}
			w.Forge.Issues = map[int]*tree.Issue{9: {Number: 9, State: "open"}}
			if c.unread {
				w.Forge = nil
				p.Events[1].Basis = fact.Recorded // of the delivery
			}
			b := Build(w, Options{})
			e := b.Eligibility(b.Decision("a/03"))
			verdict, handoff := e.Verdict, ""
			for _, h := range e.Holds {
				verdict += " " + strings.Join([]string{h.Ref, h.Type, h.State, h.Reason}, " ")
			}
			for _, h := range e.Handoffs {
				handoff = strings.TrimSpace(h.State + " " + h.Reason)
				if (h.Digest != "") != (h.State == "satisfied") || (h.Landing != "") != (h.State == "satisfied") {
					t.Errorf("only a receipt has something to start from: %+v", h)
				}
			}
			if verdict != c.verdict || handoff != c.handoff || len(e.Handoffs) > 1 {
				t.Errorf("%q and %q, want %q and %q", verdict, handoff, c.verdict, c.handoff)
			}
			next := slices.Contains(strings.Fields(queued(b)), "a/03")
			drives := slices.Equal(b.Drives.Status[0].Briefs["ready"], []string{"a/03"})
			_, page, _ := strings.Cut(b.Drive("go"), "**Frontier next:**")
			if next != c.starts || drives != c.starts || strings.Contains(page, "- a/03") != c.starts {
				t.Errorf("in Next-up %v, ready in the drive %v, on its page %q; want %v (%s)", next, drives, page, c.starts, codes(b.Decision("a/03")))
			}
		})
	}
}

// The board listed the handoffs that still wait and dropped the ones that somebody can pick up.
// regression: #8982
func TestBoardDeliveryWaits(t *testing.T) {
	page := func(with bool) string {
		q := brief("a/05", fact.Implemented, 5)
		p := handed()
		if with {
			p = handed("a/03")
			q.Handoffs = []fact.Handoff{{Consumer: "a/04", Needs: "landed", Contract: "1"}}
			q.Checks = []fact.Check{{ID: "1", Class: "ci", Run: "true"}}
		}
		w := landing(world(stream("a", "P1", p, q, brief("a/03", fact.Todo, 1, depends("a/01")), brief("a/04", fact.Todo, 1, depends("a/05")))))
		return Build(w, Options{}).Status()
	}
	const title = "## Waiting on a delivery\n"
	_, got, _ := strings.Cut(page(true), title)
	got, _, _ = strings.Cut(got, "\n## ")
	got = regexp.MustCompile("cr1-[0-9a-f]{24}").ReplaceAllString(got, "cr1-X")
	want := `
| Consumer | Producer | Receipt or hold | Owner |
|---|---|---|---|
| a/03 | a/01 | receipt ` + "`cr1-X` @ `aaaaaaaaaaaa`" + ` (check 3 pass) | consumer's worker |
| a/04 | a/05 | awaiting-delivery | producer's worker |
`
	if got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	// Written with WRITE_PAGE=1 by the code from before this section listed receipts.
	const golden = "testdata/no-handoff.md"
	without := page(false)
	if os.Getenv("WRITE_PAGE") != "" {
		if err := os.WriteFile(golden, []byte(without), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if raw, err := os.ReadFile(golden); err != nil || string(raw) != without {
		t.Errorf("no handoff is declared, and the page is another one than before: %v\n%s", err, without)
	}
}
