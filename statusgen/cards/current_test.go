package cards

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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
			if h.Typed {
				holds = strings.TrimSuffix(holds, "}\n") + ", typed: true}\n"
			}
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
	got := Plan(tr, Acceptance, "", trust)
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
		if !strings.Contains(head, "\n"+h.Line()+"\n") || !strings.Contains(c.Body, "\n"+h.Quote()) {
			t.Errorf("%s is not shown: %s", h.ID, h.Line())
		}
	}
	if !strings.Contains(head, "(nobody could check this)") || !strings.Contains(head, "### Closing also says yes to\n") {
		t.Error("the card does not say what closing it does")
	}
	digest := tree.HoldsDigest(six())
	if c.Gate.HoldsDigest != digest || !strings.Contains(c.Body, "`approve a/01 delivery "+digest+"`") {
		t.Errorf("the card is not bound to the list: %+v", c.Gate)
	}
	if c := one(t, signable(t, nil).load()); strings.Contains(c.Body, "says yes to") || c.Gate.HoldsDigest != "" {
		t.Error("a card without remarks speaks of some")
	}

	hs := six()
	hs[2].OnCard = false
	if got := Plan(signable(t, hs).load(), Acceptance, "", trust); len(got) != 0 {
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
		if !strings.Contains(c.Body, h.Line()+"\n") || !strings.Contains(c.Body, h.Quote()+"\n") || size(c.Body) > forgeLimit {
			t.Errorf("%s was cut to make the card fit", h.ID)
		}
	}
}

// The questions that a close does not answer come first, each once, with the line to copy.
func TestCardAsksForTypedAnswers(t *testing.T) {
	hs := six()
	hs[1].Typed, hs[3].Typed = true, true
	c := one(t, signable(t, hs).load())
	at := func(s string) int {
		t.Helper()
		if n := strings.Count(c.Body, s); n != 1 {
			t.Errorf("%q is there %d times", s, n)
		}
		return strings.Index(c.Body, s)
	}
	order := []int{at("## T 01\n\n**Answer A6, A8 in a comment first, then close this card."), at("\n" + hs[1].Line() + "\n"), at("\n" + hs[3].Line() + "\n"),
		at("\n```\naccept " + hs[1].ID + " " + hs[3].ID + "\n```\n"), at("`send back " + hs[1].ID + "`"), at("### Closing also says yes to"),
		at("\n" + hs[0].Line() + "\n"), at("\n" + hs[5].Line() + "\n"), at("<details>\n<summary>The questions"), at("\n" + hs[3].Quote() + "\n"),
		at("### Why it needs you"), at("### Results"), at("`approve a/01 delivery " + tree.HoldsDigest(hs) + "`")}
	if !slices.IsSorted(order) {
		t.Errorf("the order is %v", order)
	}
	if strings.Contains(c.Body, "Closing this card marks") {
		t.Error("the card says that the close alone does something")
	}
	for i := range hs {
		hs[i].Typed = true
	}
	if c = one(t, signable(t, hs).load()); strings.Contains(c.Body, "says yes to") {
		t.Error("the card lists remarks, and has only questions")
	}
}

func TestResults(t *testing.T) {
	check := func(id, run, text string) fact.Check {
		return fact.Check{ID: id, Class: "ci", Run: run, Text: text, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
	}
	long := "It holds for every `file name here` " + strings.Repeat("and the next one ", 20)
	checks := []fact.Check{check("1", "go test", ""), check("2", "x", "— **the log is kept** for as long as the rule asks:"), check("3", "x", long),
		{ID: "4", Class: "human", Target: "read the page"}, {ID: "5"}, check("6", "a | b", "no | leak"), check("7", "c", ""), check("8", "d", "")}
	twice := "a guard must be shown to fail <first>"
	answers := []Answer{{ID: "1", Code: Passed, At: now}, {ID: "2", Code: "check-fail", Failed: true, At: now, Why: "last answered fail"}, {ID: "3", Code: "blocked", Why: "is blocked: no key", At: now},
		{ID: "4", Code: Yours}, {ID: "5", Code: "check-not-run", Why: "has not been run"}, {ID: "6", Code: Passed, At: now.AddDate(0, 0, -1)},
		{ID: "7", Code: "not-fail-first", Why: twice, At: now}, {ID: "8", Code: "not-fail-first", Why: twice, At: now}}
	got := results(checks, answers)
	shown, folded, _ := strings.Cut(got, "<details>")
	lines := strings.Split(shown, "\n")
	for i, want := range []string{"**2 of 8 checks passed.** The runs are of 3 Nov 2026 or the day in its row. The others:", "", "| # | Result | What it proves |", "|---|---|---|",
		"| 2 | **FAILED** | the log is kept for as long as the rule asks |", "", "| 4 | **YOU SAY IT** | asked above |", "| 5 | **NOT RUN** | no text says what it proves |",
		"| 7 | **DOES NOT COUNT** | c: exit 0 |", "| 8 | **DOES NOT COUNT** | d: exit 0 |", "", "- **3:** is blocked: no key", "- **7, 8:** a guard must be shown to fail &lt;first>"} {
		if want != "" && lines[i] != want {
			t.Errorf("%q, want %q", lines[i], want)
		}
	}
	if !strings.HasPrefix(lines[5], "| 3 | **BLOCKED** | It holds") || !strings.Contains(lines[5], "… |") || len(lines[5]) > 230 {
		t.Errorf("%q", lines[5])
	}
	if !strings.Contains(folded, "The 2 that passed") || !strings.Contains(folded, "| 1 | pass | go test: exit 0 |\n| 6 | pass<br>2&nbsp;Nov&nbsp;2026 | a \\| b: no \\| leak |") {
		t.Errorf("%q", folded)
	}
	if all := results(checks[:1], answers[:1]); !strings.HasPrefix(all, "**The one check passed, on 3 Nov 2026.**\n\n<details>") {
		t.Errorf("%q", all)
	}
	for _, missing := range []string{results(nil, nil), results(checks, answers[:1])} {
		if strings.Contains(missing, "passed") {
			t.Errorf("%q", missing)
		}
	}
}

// What a person accepted is no pass, to whoever reads the card and to whoever compares two of them.
func TestAccepted(t *testing.T) {
	check := fact.Check{ID: "1", Class: "host", Run: "x", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
	never, unproven := Answer{ID: "1", Code: NotRun, By: "ada", Why: "needs a cluster", At: now}, Answer{ID: "1", Code: Unproven, By: "ada", At: now}
	pass, open := Answer{ID: "1", Code: Passed, At: now}, Answer{ID: "1", Code: "check-held", At: now}
	for _, c := range []struct {
		as   []Answer
		want string
	}{{[]Answer{never}, "**None of 1 checks counts as passed.** A person accepted 1 "}, {[]Answer{pass, never}, "**1 of 2 checks passed.** A person accepted 1 "}, {[]Answer{unproven}, "**None of 1 checks counts"}} {
		got := results(slices.Repeat([]fact.Check{check}, len(c.as)), c.as)
		if !strings.HasPrefix(got, c.want) || !strings.Contains(got, "accepted by ada") {
			t.Errorf("%q", got)
		}
		if !counted(c.as) {
			t.Errorf("nothing is open: %q", got)
		}
	}
	if got := results([]fact.Check{check}, []Answer{never}); !strings.Contains(got, "NEVER RAN") || !strings.Contains(got, "needs a cluster") {
		t.Errorf("%q", got)
	}
	order := []Answer{open, never, unproven, pass}
	for i, gate := range order {
		for j, card := range order {
			if got := bears([]Answer{gate}, []Answer{card}) == fact.Pass; got != (i >= j) {
				t.Errorf("the gate says %s and the card %s: %v", gate.Code, card.Code, got)
			}
		}
	}
}

// The card counts what the gate counts, and stands only while the gate still says so.
func TestTheGateCounts(t *testing.T) {
	tr := signable(t, nil).load()
	b, code := tr.ByID["a/01"], "not-fail-first"
	judge := trusting{func(a []Answer) []Answer {
		a[0].Code = code
		return a
	}}
	if got := Plan(tr, Acceptance, "", judge); len(got) != 0 {
		t.Error("a person is asked before the checks count")
	}
	high := one(t, tr).Body
	got := Plan(tr, Acceptance, high, judge)
	if r, _ := Current(tr, b, high, judge); r != fact.Fail || len(got) != 1 {
		t.Fatal("a card that says too much stands")
	}
	low := got[0].Body
	if !strings.Contains(low, "**None of 1 checks counts as passed.**") || strings.Contains(low, "marks the work done") || !strings.Contains(low, "**DOES NOT COUNT**") {
		t.Error("the card calls a check passed that the gate does not count")
	}
	if again := Plan(tr, Acceptance, high+"\n"+low, judge); len(again) != 0 {
		t.Error("one replacement is enough")
	}
	code = Passed
	if r, why := Current(tr, b, low, judge); r != fact.Pass {
		t.Error("a card that said less than is true now is void: " + why)
	}
	if r, _ := Current(tr, b, high, trusting{func(a []Answer) []Answer { return append(a, Answer{ID: "9", Code: Passed}) }}); r != fact.Fail {
		t.Error("a card that leaves a check out stands")
	}
	b.State.Status, code = fact.Done, "not-fail-first"
	if got := Plan(tr, Acceptance, high, judge); len(got) != 0 {
		t.Error("a finished brief asks again")
	}
}

// What only a person can say is asked at the top, and the table says where.
func TestTheCardAsksWhatOnlyAPersonCanSay(t *testing.T) {
	f := signable(t, nil)
	f.edit("checks:\n", "checks:\n  - {id: \"2\", class: human, text: \"does <it> read well?\"}\n")
	f.commit()
	body := Plan(f.load(), Acceptance, "", trusting{func(a []Answer) []Answer {
		a[0].Code = Yours
		return a
	}})[0].Body
	line, table := strings.Index(body, "### Closing also says yes to\n\n- **Check 2** (only you can say this): does &lt;it> read well?\n"), strings.Index(body, "| 2 | **YOU SAY IT** | asked above |")
	if line < 0 || table < line || !strings.Contains(body, "`send back 2`") || !strings.Contains(body, "**1 of 2 checks passed.**") || !strings.Contains(body, "Closing this card marks the work done.") {
		t.Error(body)
	}
}

func TestNarrow(t *testing.T) {
	for s, want := range map[string]string{
		"a_b  <b> *c* & @ada #7": `a\_b &lt;b> \*c\* &amp; @<wbr>ada #<wbr>7`,
		"required_review_count":  `required\_<wbr>review\_<wbr>count`,
		"TestTheLogIsKept x/y":   "Test<wbr>The<wbr>Log<wbr>Is<wbr>Kept x/y",
	} {
		if got := narrow(s); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestClip(t *testing.T) {
	for s, want := range map[string]string{
		"One. Two. Three.": "One. Two.", "Only one": "Only one", "It is, e.g. this. And that. More.": "It is, e.g. this. And that.",
		"a `" + strings.Repeat("b ", 300) + "`": "a `" + strings.TrimSpace(strings.Repeat("b ", 238)) + "…",
	} {
		if got := lead(s); got != want {
			t.Errorf("%q, want %q", got, want)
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
		got, why := Current(tr, tr.ByID["a/01"], card.Body, trust)
		if got != c.want {
			t.Errorf("%s: %v (%s)", name, got, why)
		}
		i := &tree.Issue{Number: 4, State: "open", Labels: []string{"verify-gate"}, Body: strings.ReplaceAll(card.Body, "\n", "\r\n") + "\r\n"}
		if stale := Stale(tr, []*tree.Issue{i}, trust); (len(stale) == 1) != (c.want == fact.Fail) {
			t.Errorf("%s: stale %v", name, stale)
		}
		next := Plan(tr, Acceptance, "some issue\n"+card.Body+"\nanother\n", trust)
		if owed := c.want == fact.Fail && name != "a check changed"; (len(next) == 1) != owed { // that check has to run first
			t.Errorf("%s: %d new cards", name, len(next))
		}
		if len(next) == 1 { // the new one stands, beside the old
			if r, why := Current(tr, tr.ByID["a/01"], next[0].Body, trust); r != fact.Pass || len(Plan(tr, Acceptance, next[0].Body+"\n"+card.Body, trust)) != 0 {
				t.Errorf("%s: the new card is not current: %s", name, why)
			}
		}
	}
}

// A person's no takes away every pass on the card, and a second card would only ask them again.
func TestNoNewCardAfterANo(t *testing.T) {
	f := signable(t, nil)
	card := one(t, f.load())
	for code, want := range map[string]int{Refused: 0, Mixed: 0, "check-stale": 1} {
		said := trusting{func(a []Answer) []Answer { a[0].Code = code; return a }}
		if got := Plan(f.load(), Acceptance, card.Body, said); len(got) != want {
			t.Errorf("%s: %d new cards, want %d", code, len(got), want)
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
		"a question left out":            strings.Replace(body, "Is &lt;b>this&lt;/b> fine?", "", 1),
		"a question reworded":            strings.Replace(body, "&lt;/b> fine?", "&lt;/b> good?", 1),
		"a quote left out":               strings.Replace(body, six()[3].Quote()+"\n", "", 1),
		"a remark softened":              strings.Replace(body, "the remark 3", "the solved remark 3", 1),
		"a remark called open":           strings.Replace(body, " (nobody could check this)", "", 1),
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
		if r, _ := Current(tr, b, forged, trust); r != fact.Fail {
			t.Errorf("%s: %v", name, r)
		}
		if name != "words before" && name != "words after" && name != "another brief" && len(Plan(tr, Acceptance, forged, trust)) != 1 {
			t.Errorf("%s: it keeps the real card away", name)
		}
	}
	tr.Git.Shallow = true
	if r, _ := Current(tr, b, body, trust); r != fact.Unknown {
		t.Errorf("without history: %v", r)
	}
}

// waits is a gate for which a person still has to do these.
type waits struct {
	trusting
	refs []string
}

func (w waits) OpenActions(*tree.Brief) (out []tree.OpenAction) {
	for _, ref := range w.refs {
		out = append(out, tree.OpenAction{Ref: ref})
	}
	return out
}

// Whoever signs sees what a person still has to do, and something new makes a new card.
func TestCardNamesWhatIsStillOpen(t *testing.T) {
	hs := six()
	hs[1].Typed = true
	tr := signable(t, hs).load()
	b := tr.ByID["a/01"]
	on := func(refs ...string) waits { return waits{trust, refs} }
	card := func(refs ...string) string {
		t.Helper()
		got := Plan(tr, Acceptance, "", on(refs...))
		if len(got) != 1 {
			t.Fatalf("%d cards", len(got))
		}
		return got[0].Body
	}
	body := card("#31", "turn the <b>key</b>\nin --> room 2", "")
	open := body[:strings.Index(body, "<details>")]
	for _, a := range on("#31", "turn the <b>key</b>\nin --> room 2", "").OpenActions(b) {
		if strings.Count(open, "\n"+a.Line()+"\n") != 1 {
			t.Errorf("the open part does not name %q", a.Ref)
		}
	}
	if tag := regexp.MustCompile(`<[A-Za-z/]`).FindString(open); tag != "" || strings.Count(open, "<!--") != 2 {
		t.Error("an item writes more than its words")
	}
	if none := card(); strings.Contains(none, "Still to do") || strings.Contains(none, "open_items") {
		t.Error("a card speaks of open items, and there are none")
	}

	for name, c := range map[string]struct {
		was, is []string
		want    fact.Result
	}{
		"the same":                    {[]string{"#31", "x"}, []string{"#31", "x"}, fact.Pass},
		"in another order":            {[]string{"#31", "x"}, []string{"x", "#31"}, fact.Pass},
		"one is over":                 {[]string{"#31", "x"}, []string{"x"}, fact.Pass},
		"all are over":                {[]string{"#31"}, nil, fact.Pass},
		"a new one":                   {[]string{"#31"}, []string{"#31", "#32"}, fact.Fail},
		"the first one":               {nil, []string{"#31"}, fact.Fail},
		"other words":                 {[]string{"turn the key"}, []string{"turn the key twice"}, fact.Fail},
		"one that does not say what":  {nil, []string{""}, fact.Fail},
		"the same without any words ": {[]string{""}, []string{""}, fact.Pass},
	} {
		was := card(c.was...)
		if got, why := Current(tr, b, was, on(c.is...)); got != c.want {
			t.Errorf("%s: %v (%s)", name, got, why)
		}
		next := Plan(tr, Acceptance, was, on(c.is...))
		if (len(next) == 1) != (c.want == fact.Fail) {
			t.Errorf("%s: %d new cards", name, len(next))
		}
		if len(next) == 1 && len(Plan(tr, Acceptance, was+"\n"+next[0].Body, on(c.is...))) != 0 {
			t.Errorf("%s: the new card is not enough", name)
		}
	}
	line := tree.OpenAction{Ref: "#31"}.Line() + "\n"
	for name, forged := range map[string]string{
		"left out":    strings.Replace(card("#31"), line, "", 1),
		"in a fold":   strings.Replace(card("#31"), line, "<details>\n"+line+"</details>\n", 1),
		"called over": strings.Replace(card("#31"), line, strings.TrimSpace(line)+" (over)\n", 1),
	} {
		if r, _ := Current(tr, b, forged, on("#31")); r != fact.Fail {
			t.Errorf("%s: %v", name, r)
		}
	}
}

// trusting stands in for the gate: it believes the latest answer to every check.
type trusting struct{ change func([]Answer) []Answer }

var trust = trusting{func(a []Answer) []Answer { return a }}

func (g trusting) Answers(b *tree.Brief) (out []Answer) {
	for _, c := range b.Checks {
		a := Answer{ID: c.ID, Code: "check-not-run"}
		if e := b.State.ByCheck[c.ID]; e != nil {
			a.At, a.Commit = e.At.UTC(), e.Commit
			if a.Code = Passed; b.State.Result[c.ID].Result != fact.Pass {
				a.Code = "check-" + b.State.Result[c.ID].Result.String()
			}
		}
		out = append(out, a)
	}
	return g.change(out)
}

func (trusting) Later(*tree.Brief) []string { return nil }

func (trusting) OpenActions(*tree.Brief) []tree.OpenAction { return nil }

func (trusting) AskedElsewhere(*tree.Brief) string { return "" }

func (trusting) Design(*tree.Brief) (*Design, bool) { return nil, false }

func (g trusting) YesFinishes(b *tree.Brief) bool {
	return b.Gate == "human" && undone(b) && len(tree.OnCard(b.Holds)) == len(b.Holds) && counted(g.Answers(b))
}

// signs is a gate that wants a card for every brief.
type signs struct{ trusting }

func (signs) YesFinishes(*tree.Brief) bool { return true }
