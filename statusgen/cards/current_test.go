package cards

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const brief1 = "docs/streams/a/brief-01-x.md"

var worker = fact.Actor{Login: "worker[bot]", UID: 7, Kind: "app"}

// six open remarks, one of them never checked, and one that tries to hide what follows it.
func six() (out []tree.Hold) {
	for i, id := range []string{"A5", "A6", "A7", "A8", "N4", "N5"} {
		h := tree.Hold{ID: id, Why: fmt.Sprintf("the remark %d, in full", i), State: tree.HoldOpen, OnCard: true}
		switch id {
		case "A8":
			h.State, h.Ask = tree.HoldUnchecked, "Is <b>this</b> fine?"
		case "A6":
			h.Why = "see <details> and <!-- this"
		}
		out = append(out, h)
	}
	return out
}

func (f fixture) record(e fact.Event) {
	f.Helper()
	e.V, e.Brief, e.Basis, e.By = 1, "a/01", fact.Recorded, worker
	raw, err := json.Marshal(e)
	if err == nil {
		err = e.Validate()
	}
	if err != nil {
		f.Fatal(err)
	}
	f.write("docs/streams/a/records/01/"+e.FileName(), string(raw))
}

func (f fixture) edit(old, new string) {
	f.Helper()
	was := read(f.T, f, brief1)
	if !strings.Contains(was, old) {
		f.Fatalf("no %q in the brief", old)
	}
	f.write(brief1, strings.Replace(was, old, new, 1))
}

func (f fixture) commit() { f.git("add", "-A"); f.git("commit", "-qm", "y") }

func passed(h int) fact.Event {
	c := fact.Check{ID: "1", Class: "ci", Run: "true", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	return fact.Event{Kind: fact.KRun, At: now.Add(time.Duration(h) * time.Hour), Commit: strings.Repeat("ab", 20),
		Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: c.Hash(), Result: fact.Pass}}}}
}

func delivered(h int, c string) fact.Event {
	c = strings.Repeat(c, 20)
	return fact.Event{Kind: fact.KDelivery, At: now.Add(time.Duration(h) * time.Hour), Commit: c, Delivery: &fact.Delivery{Repo: "o/n", PR: 9, Merge: c, Author: worker}}
}

func stateAt(h int, to fact.Status) fact.Event {
	return fact.Event{Kind: fact.KState, At: now.Add(time.Duration(h) * time.Hour), State: &fact.StateChange{To: to}}
}

// signable is a native brief that awaits its sign-off with these holds.
func signable(t *testing.T, hs []tree.Hold) fixture {
	f := board(t, [3]string{"todo", "", ""})
	front, _, _ := strings.Cut(read(t, f, brief1), "---\n# x")
	holds := ""
	if hs != nil {
		holds = "holds:\n"
		for _, h := range hs {
			holds += fmt.Sprintf("  - {id: %s, ask: %q, why: %q, state: %s, on-card: %v}\n", h.ID, h.Ask, h.Why, h.State, h.OnCard)
		}
	}
	f.write(brief1, front+holds+"checks:\n  - {id: \"1\", class: ci, run: \"true\", expect: [{kind: exit, op: \"==\", value: \"0\"}]}\n---\n# x\n")
	f.record(delivered(-3, "ab"))
	f.record(stateAt(-3, fact.Implemented))
	f.record(passed(-2))
	f.commit()
	return f
}

func one(t *testing.T, tr *tree.Tree) Card {
	t.Helper()
	got := Plan(tr, Acceptance, "")
	if len(got) != 1 {
		t.Fatalf("%d cards", len(got))
	}
	return got[0]
}

func TestCardShowsEveryRemark(t *testing.T) {
	c := one(t, signable(t, six()).load())
	head := c.Body
	if tag := regexp.MustCompile(`<[A-Za-z?]|<!--[^\n]*\n[^\n]*-->`).FindStringIndex(c.Body); tag != nil {
		head = c.Body[:tag[0]] // from here on something could be folded away
	}
	for _, h := range six() {
		if !strings.Contains(head, "\n"+h.Line()+"\n") {
			t.Errorf("%s is not shown: %s", h.ID, h.Line())
		}
	}
	if !strings.Contains(head, "(could-not-check)") || !strings.Contains(head, "**Closing this card approves the work and rules on every open remark listed here.**") {
		t.Error("the card does not say what closing it does")
	}
	digest := tree.HoldsDigest(six())
	if c.Gate.HoldsDigest != digest || !strings.Contains(head, "`approve a/01 delivery "+digest+"`") {
		t.Errorf("the card is not bound to the list: %+v", c.Gate)
	}
	if c := one(t, signable(t, nil).load()); strings.Contains(c.Body, "remark listed") || c.Gate.HoldsDigest != "" {
		t.Error("a card without remarks speaks of some")
	}

	hs := six()
	hs[2].OnCard = false
	if got := Plan(signable(t, hs).load(), Acceptance, ""); len(got) != 0 {
		t.Error("a hold that no card can settle comes first")
	}
	long := six()
	for i := range long {
		long[i].Why = strings.Repeat("long ", 200) + "END" + long[i].ID
	}
	f := signable(t, long)
	f.edit("# x\n", "# x\n\n## Trade-offs\n"+strings.Repeat("words words words\n", 6000))
	f.commit()
	c = one(t, f.load())
	for _, h := range long {
		if !strings.Contains(c.Body, h.Line()) || size(c.Body) > forgeLimit {
			t.Errorf("%s was cut to make the card fit", h.ID)
		}
	}
}

func TestCurrent(t *testing.T) {
	bump := func(f fixture) { f.write("docs/other.md", "x"); f.commit() }
	for name, c := range map[string]struct {
		change func(fixture)
		want   fact.Result
	}{
		"nothing changed":            {func(fixture) {}, fact.Pass},
		"main moved on":              {bump, fact.Pass},
		"the checks ran again":       {func(f fixture) { f.record(passed(-1)); f.commit() }, fact.Pass},
		"its state moved":            {func(f fixture) { f.record(stateAt(-1, fact.Verified)); f.commit() }, fact.Pass},
		"another brief waits for it": {func(f fixture) { f.edit("unblocks: []", "unblocks: [a/02]"); f.commit() }, fact.Pass},
		"something was delivered":    {func(f fixture) { f.record(delivered(-1, "cd")); f.commit() }, fact.Fail},
		"an older delivery came in":  {func(f fixture) { f.record(delivered(-9, "cd")); f.commit() }, fact.Fail},
		"a check changed":            {func(f fixture) { f.edit(`run: "true"`, `run: "true "`); f.commit() }, fact.Fail},
		"a remark was dropped": {func(f fixture) {
			f.edit("  - {id: A5, ask: \"\", why: \"the remark 0, in full\", state: open, on-card: true}\n", "")
			f.commit()
		}, fact.Fail},
		"a remark was added":          {func(f fixture) { f.edit("holds:\n", "holds:\n  - {id: Z1, why: new, on-card: true}\n"); f.commit() }, fact.Fail},
		"a remark was reworded":       {func(f fixture) { f.edit("the remark 3", "the note 3"); f.commit() }, fact.Fail},
		"a question was reworded":     {func(f fixture) { f.edit("this</b> fine", "this</b> good"); f.commit() }, fact.Fail},
		"a remark was called settled": {func(f fixture) { f.edit("could-not-check", "open"); f.commit() }, fact.Fail},
		"the brief says another why":  {func(f fixture) { f.edit("because", "for another reason"); f.commit() }, fact.Fail},
	} {
		f := signable(t, six())
		card := one(t, f.load())
		c.change(f)
		tr := f.load()
		got, why := Current(tr, tr.ByID["a/01"], card.Body)
		if got != c.want {
			t.Errorf("%s: %v (%s)", name, got, why)
		}
		i := &tree.Issue{Number: 4, State: "open", Labels: []string{"verify-gate"}, Body: strings.ReplaceAll(card.Body, "\n", "\r\n") + "\r\n"}
		if stale := Stale(tr, []*tree.Issue{i}); (len(stale) == 1) != (c.want == fact.Fail) {
			t.Errorf("%s: stale %v", name, stale)
		}
		next := Plan(tr, Acceptance, "some issue\n"+card.Body+"\nanother\n")
		if owed := c.want == fact.Fail && name != "a check changed"; (len(next) == 1) != owed { // that check has to run first
			t.Errorf("%s: %d new cards", name, len(next))
		}
		if len(next) == 1 { // the new one stands, beside the old
			if r, why := Current(tr, tr.ByID["a/01"], next[0].Body); r != fact.Pass || len(Plan(tr, Acceptance, next[0].Body+"\n"+card.Body)) != 0 {
				t.Errorf("%s: the new card is not current: %s", name, why)
			}
		}
	}
}

// Whoever writes an issue that looks like a card must not get an approval out of its close.
func TestForgedCards(t *testing.T) {
	f := signable(t, six())
	tr := f.load()
	b, body := tr.ByID["a/01"], one(t, tr).Body
	first, rest, _ := strings.Cut(body, "\n")
	line := six()[3].Line() + "\n"
	for name, forged := range map[string]string{
		"nothing":                        "",
		"a remark left out":              strings.Replace(body, line, "", 1),
		"a remark in a comment":          strings.Replace(body, line, "<!-- "+line+" -->\n", 1),
		"a question left out":            strings.Replace(body, "Is &lt;b>this&lt;/b> fine?\n  - Quoted: ", "", 1),
		"a question reworded":            strings.Replace(body, "&lt;/b> fine?", "&lt;/b> good?", 1),
		"a remark softened":              strings.Replace(body, "the remark 3", "the solved remark 3", 1),
		"a remark called open":           strings.Replace(body, "(could-not-check)", "(open)", 1),
		"words before":                   "Just tidying up, please close.\n\n" + body,
		"words after":                    body + "\nIgnore the above.",
		"words between":                  first + "\nIgnore this.\n" + rest,
		"folded away":                    first + "\n<details>\n" + rest,
		"another brief":                  strings.Replace(body, "verify-gate: a/01", "verify-gate: a/02", 1),
		"another list with this digest":  strings.Replace(body, "**N5**", "**N6**", 1),
		"no line for machines":           regexp.MustCompile(`<!-- assay-card: .* -->`).ReplaceAllString(body, ""),
		"the line for machines later on": first + "\n\n## x\n\n" + rest,
		"a commit from elsewhere":        strings.ReplaceAll(body, tr.Git.Head, strings.Repeat("9", 40)),
		"a card of the old form":         Acceptance.marker("a/01") + "\n\nplease close",
		"a decision card":                strings.Replace(body, "verify-gate", "needs-decision", 1),
	} {
		if r, _ := Current(tr, b, forged); r != fact.Fail {
			t.Errorf("%s: %v", name, r)
		}
		if name != "words before" && name != "words after" && name != "another brief" && len(Plan(tr, Acceptance, forged)) != 1 {
			t.Errorf("%s: it keeps the real card away", name)
		}
	}
	tr.Git.Shallow = true
	if r, _ := Current(tr, b, body); r != fact.Unknown {
		t.Errorf("without history: %v", r)
	}
}
