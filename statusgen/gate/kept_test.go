package gate

import (
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// alike is a board whose briefs ask the same check and differ in everything that decides them.
func alike() (*world, []*tree.Brief) {
	w := newWorld()
	edited, unread := map[fact.ID]bool{}, map[fact.ID]bool{}
	w.AroundBy(func(b *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
		if unread[b.ID] {
			return nil, nil, errors.New("the page is not there")
		} else if edited[b.ID] {
			return nil, b.Checks, nil // who delivered it wrote its checks as well
		}
		return b.Checks, b.Checks, nil
	})
	is := func(i, bit int) bool { return i>>bit&1 == 1 }
	for i := range 128 {
		b := w.brief(strconv.Itoa(i+1), func(b *tree.Brief) {
			if b.DecisionIssue = 500 + i; is(i, 0) {
				guardedBrief(b)
			}
		})
		edited[b.ID], unread[b.ID] = is(i, 1), is(i, 6) && !is(i, 1)
		by := builder
		if is(i, 5) {
			by = verifier // who then judges its own work
		}
		c := w.deliver(b, by)
		if is(i, 2) {
			w.say(b, ada, ApproveChecks(b))
		}
		r := fact.Pass
		if is(i, 3) {
			r = fact.Fail
		}
		if is(i, 6) { // an older run that never came to the check, which a person may take
			e := w.result(b, fact.Held, c.Hash)
			e.Run.Checks[0].Blocker, e.Run.Checks[0].Output = noLogin.Blocker, ""
			w.add(b, e, verifier)
			if is(i, 1) {
				w.Forge.PRs[c.PR].Comments = tree.List[tree.Comment]{} // nobody read whether somebody agreed
			}
		}
		w.add(b, w.result(b, r, c.Hash), verifier)
		if is(i, 4) {
			w.review(b, reviewer)
			w.approval(b, w.say(b, ada, "approve "+string(b.ID)+" delivery"), scopeDelivery)
		}
	}
	return w, w.Streams[0].Briefs
}

// questions are what the board, the cards and the checks of a change ask about one brief.
var questions = []func(g *Gate, b *tree.Brief) any{
	func(g *Gate, b *tree.Brief) any { return g.BeforeYes(b) },
	func(g *Gate, b *tree.Brief) any { return g.Decide(b.ID, fact.Done) },
	func(g *Gate, b *tree.Brief) any { return g.Decide(b.ID, fact.Verified) },
	func(g *Gate, b *tree.Brief) any { return g.YesFinishes(b) },
	func(g *Gate, b *tree.Brief) any { v, despite := g.Closure(b); return []any{v, despite} },
	func(g *Gate, b *tree.Brief) any { us, why := g.Unsettled(b); return []any{us, why} },
	func(g *Gate, b *tree.Brief) any { return g.Answers(b) },
	func(g *Gate, b *tree.Brief) any { return g.Untaken(b) },
	func(g *Gate, b *tree.Brief) any { return g.OpenActions(b) },
	func(g *Gate, b *tree.Brief) any { r, why := g.Rework(b); return []any{r, why} },
	func(g *Gate, b *tree.Brief) any { return g.Counted(b).State.Status },
	func(g *Gate, b *tree.Brief) any { return g.Hinges(b) },
}

func said(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A gate keeps what it looked up. Whatever it was asked before, about this brief or another, and on
// however many cores, it answers like one that was never asked anything.
func TestAGateAnswersLikeANewOne(t *testing.T) {
	w, bs := alike()
	want, answers, differs := map[[2]int]string{}, map[string]bool{}, 0
	for i, b := range bs {
		for q, ask := range questions {
			want[[2]int{i, q}] = said(t, ask(New(w.Tree), b))
			answers[want[[2]int{i, q}]] = true
		}
		if v := New(w.Tree).Decide(b.ID, fact.Done); len(v.Reasons) != len(New(w.Tree).BeforeYes(b)) {
			differs++
		}
	}
	if len(answers) < 60 || differs < 16 {
		t.Fatalf("%d answers, and a yes changes %d of them: the briefs are too much alike to show a mix-up", len(answers), differs)
	}
	see := func(how string, i, q int, got string) {
		if got != want[[2]int{i, q}] {
			t.Errorf("%s, brief %s, question %d:\n got %s\nwant %s", how, bs[i].ID, q, got, want[[2]int{i, q}])
		}
	}
	g, back := New(w.Tree), New(w.Tree)
	for range 2 {
		for i, b := range bs {
			for q, ask := range questions {
				see("one after the other", i, q, said(t, ask(g, b)))
			}
		}
		for q, ask := range slices.Backward(questions) {
			for i, b := range slices.Backward(bs) {
				see("backwards", i, q, said(t, ask(back, b)))
			}
		}
	}

	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(8))
	for range 4 {
		all := New(w.Tree)
		got := make([]string, len(bs)*len(questions))
		all.Each(len(got), func(own *Gate, n int) { // several cores ask about one brief
			got[n] = said(t, questions[n%len(questions)](own, bs[n/len(questions)]))
		})
		for n, s := range got {
			see("on eight cores", n/len(questions), n%len(questions), s)
			see("afterwards", n/len(questions), n%len(questions), said(t, questions[n%len(questions)](all, bs[n/len(questions)])))
		}
	}
}

// Whoever gets reasons may write on in them. What is kept stays as it was.
func TestWhatIsKeptIsNotHandedOut(t *testing.T) {
	w, bs := alike()
	kinds := map[string]bool{}
	for _, b := range bs {
		s := New(w.Tree).subject(b)
		c := b.Checks[0]
		for name, get := range map[string]func() []Reason{
			"fitted": func() []Reason { return s.fitted(c, "") },
			"found":  func() []Reason { why, _ := s.found(c); return why },
		} {
			first := get()
			was := said(t, first)
			for i := range first {
				first[i].Detail += "; and more"
			}
			if now := said(t, get()); now != was {
				t.Errorf("%s of %s: %s, and before %s", name, b.ID, now, was)
			}
			kinds[name+" "+codes(first)] = true
		}
	}
	for _, k := range []string{"fitted history-unread", "fitted forge-unread", "fitted author-added", "fitted ", "found check-fail"} {
		if !kinds[k] {
			t.Errorf("no brief here has %q: %v", k, kinds)
		}
	}
}

// Two checks may have one id: the one in the brief, and what it read before.
func TestWhatIsKeptIsOfOneCheck(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.pass(b)
	now, s := b.Checks[0], New(w.Tree).subject(b)
	if why, _ := s.found(now); len(why) > 0 {
		t.Fatalf("it passed: %v", why)
	}
	for name, change := range map[string]func(c *fact.Check){
		"command": func(c *fact.Check) { c.Run = "test other" },
		"class":   func(c *fact.Check) { c.Class = "human" },
		"waits":   func(c *fact.Check) { c.Waits = "a person has to be there" },
	} {
		other := now
		change(&other)
		got, _ := s.found(other)
		if want, _ := New(w.Tree).subject(b).found(other); said(t, got) != said(t, want) || len(want) == 0 {
			t.Errorf("another %s: %v, and asked alone %v", name, got, want)
		}
	}
}
