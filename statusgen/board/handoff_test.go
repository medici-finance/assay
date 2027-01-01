package board

import (
	"encoding/json"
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
		forge   string // "unasked" or "failed": its pull requests are not known, and nothing else ties the landing to the brief
		verdict string // with what holds it
		handoff string
		starts  bool // in Next-up and in the drive
	}{
		"no handoff":               {"", depends("a/01"), "", "held a/01 build-dep unsatisfied it is implemented", "", false},
		"a handoff to another":     {"a/04", depends("a/01"), "", "held a/01 build-dep unsatisfied it is implemented", "", false},
		"a receipt":                {"a/03", depends("a/01"), "", "eligible", "satisfied", true},
		"a second edge":            {"a/03", depends("a/01", "a/02"), "", "held a/02 build-dep unsatisfied it is todo", "satisfied", false},
		"a gate on the same brief": {"a/03", both, "", "held a/01 release-gate unsatisfied it is implemented", "satisfied", false},
		"only a gate":              {"a/03", gated("a/01"), "", "held a/01 release-gate unsatisfied it is implemented", "", false},
		"nobody has decided":       {"a/03", undecided, "", "held o/here#9 human-gate unsatisfied the issue is open", "satisfied", false},
		"nobody asked the forge":   {"a/03", depends("a/01"), "unasked", "could-not-check a/01 build-dep could-not-check receipt-unavailable-offline", "could-not-check receipt-unavailable-offline", false},
		"the forge did not answer": {"a/03", depends("a/01"), "failed", "could-not-check a/01 build-dep could-not-check nothing that was read ties the merge to this brief; read the forge", "could-not-check nothing that was read ties the merge to this brief; read the forge", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := handed()
			if c.to != "" {
				p = handed(c.to)
			}
			w := landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1), brief("a/03", fact.Todo, 1, c.edit), brief("a/04", fact.Withdrawn, 1))))
			w.Reg.Drives = []tree.Record{drive("go", nil, map[string]any{"brief": "a/03"})}
			w.Forge.Issues = map[int]*tree.Issue{9: {Number: 9, State: "open"}}
			if c.forge != "" {
				p.Events[1].Basis = fact.Recorded // of the delivery
			}
			switch c.forge {
			case "unasked":
				w.Forge = nil
			case "failed":
				w.Forge.Missing = map[string]string{"prs": "timeout"}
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
| Consumer | Producer | Receipt or hold | Owner | Next act |
|---|---|---|---|---|
| a/03 | a/01 | receipt ` + "`cr1-X` @ `aaaaaaaaaaaa`" + ` (check 3 pass) | consumer's worker | pick up; the first consumer test runs against the landing commit |
| a/04 | a/05 | awaiting-delivery | producer's worker | land the producer's delivery |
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

// Two desk tools print the next act of a handoff, and the rows had none: each hold has its own, and
// so have a receipt and what nobody could check.
// regression: #8982
func TestHandoffNextAct(t *testing.T) {
	const mend = "fix the named reason, then derive the receipt again"
	contract := fact.Check{ID: "3", Class: "ci", Run: "true"}
	landed := event(fact.Event{Kind: fact.KDelivery, At: ago(5), Delivery: &fact.Delivery{PR: 4, Merge: strings.Repeat("a", 40)}})
	waits := contract
	waits.Waits = "a second file"
	for reason, c := range map[string]struct {
		with []func(*tree.Brief)
		next string
	}{
		"":                                  {[]func(*tree.Brief){landed, ran(4, fact.Pass, nil)}, "pick up; the first consumer test runs against the landing commit"},
		"awaiting-delivery":                 {nil, "land the producer's delivery"},
		"awaiting-contract-run":             {[]func(*tree.Brief){landed}, "record the contract row at the landing commit or a later commit on main's first-parent chain"},
		"receipt-stale":                     {[]func(*tree.Brief){landed, ran(6, fact.Pass, nil)}, "re-derive after the version bump, revert or later delivery"},
		"contract-failed":                   {[]func(*tree.Brief){landed, ran(4, fact.Fail, nil)}, "repair the producer through the verifier blocker route"},
		"contract-waits-for-a-builder":      {[]func(*tree.Brief){landed, checks(waits)}, "deliver what the contract check waits for, then take away its waits:"},
		"the contract check did not finish": {[]func(*tree.Brief){landed, ran(4, fact.Held, nil)}, mend},
		"contract check 3 is not one of the producer's checks": {[]func(*tree.Brief){landed, checks(fact.Check{ID: "4", Class: "ci", Run: "true"})}, mend},
	} {
		p := brief("a/01", fact.Implemented, 5, append([]func(*tree.Brief){checks(contract)}, c.with...)...)
		p.Handoffs = []fact.Handoff{{Consumer: "a/02", Needs: "landed", Contract: "3"}}
		b := Build(landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01"))))), Options{})
		row := told(t, b, "a/02")
		if why, _ := row["reason"].(string); why != reason || row["next"] != c.next {
			t.Errorf("%q has the next act %v, want %q of %q", why, row["next"], c.next, reason)
		}
	}
	w := landing(world(stream("a", "P1", handed("a/02"), brief("a/02", fact.Todo, 1, depends("a/01")))))
	w.Streams[0].Briefs[0].Events[1].Basis, w.Forge = fact.Recorded, nil
	if row := told(t, Build(w, Options{}), "a/02"); row["next"] != "derive receipts with --consumer-receipts --forge" {
		t.Errorf("without the forge: %v", row)
	}
}

// A receipt said which brief delivered and not which version of it, so neither did the digest.
// regression: #8982
func TestReceiptVersion(t *testing.T) {
	seen := map[any]int{}
	for version, want := range []float64{1, 1, 2} { // a brief that names none is at its first
		p := handed("a/02")
		p.Revision = version
		w := landing(world(stream("a", "P1", p, brief("a/02", fact.Todo, 1, depends("a/01")))))
		w.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) { return tree.Since{Revision: max(version, 1)}, nil })
		row := told(t, Build(w, Options{}), "a/02")
		if row["state"] != "satisfied" || row["producer_version"] != want {
			t.Errorf("version %d: %v", version, row)
		}
		seen[row["digest"]]++
	}
	if len(seen) != 2 {
		t.Errorf("two versions, and these digests: %v", seen)
	}
}

// told is the one handoff to the brief, by the names that other tools read.
func told(t *testing.T, b *Board, id fact.ID) (row map[string]any) {
	t.Helper()
	hs := b.Transfers(b.Decision(id))
	if len(hs) != 1 {
		t.Fatalf("not one handoff to %s: %+v", id, hs)
	}
	raw, err := json.Marshal(hs[0])
	if err == nil {
		err = json.Unmarshal(raw, &row)
	}
	if err != nil {
		t.Fatal(err)
	}
	return row
}
