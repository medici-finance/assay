package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func holdsLine(t *testing.T, name, page, line string) {
	t.Helper()
	if !strings.Contains(page, line) {
		t.Errorf("%s: the page does not say %q", name, line)
	}
}

// What does not fit into the queue is counted on the page, and a queue with room says nothing of it.
func TestAFullQueueSaysWhatItHoldsBack(t *testing.T) {
	build := func(streams, more int) *Board {
		var ss []*tree.Stream
		for i := range streams {
			name, n := fmt.Sprintf("s%02d", i), 2
			if i < more {
				n = 1
			}
			ss = append(ss, stream(name, "P1", many(name, n)...))
		}
		return Build(world(ss...), Options{Limits: Limits{Span: 7, PerStream: 7}})
	}
	b := build(12, 1) // 23 briefs
	if len(b.Queue) != 7 {
		t.Errorf("offered %d", len(b.Queue))
	}
	holdsLine(t, "full", b.Status(), "_Next-up: 7 of 23 that could start; held back: span-cap (16).")
	b = build(4, 1) // 7 briefs: exactly full
	if page := b.Status(); len(b.Queue) != 7 || strings.Contains(page, "held back") {
		t.Errorf("offered %d of 7, held back: %t", len(b.Queue), strings.Contains(page, "held back"))
	}
	b = build(3, 1)
	if page := b.Status(); len(b.Queue) != 5 || strings.Contains(page, "held back") {
		t.Errorf("offered %d of 5, held back: %t", len(b.Queue), strings.Contains(page, "held back"))
	}
	holdsLine(t, "with room", b.Status(), "_Next-up: 5 of 5 that could start. At most 7 at a time")
}

// The branch of a finished pull request holds nothing back. Any doubt about that keeps the claim, and
// the page says so.
func TestTheBranchOfAFinishedPullRequestIsNoClaim(t *testing.T) {
	const branch = "fix/a-01-work"
	worker := fact.Actor{Login: "worker[bot]", UID: 21, Kind: "app"}
	pr := func(n int, state, commit, from string) tree.BranchPR {
		return tree.BranchPR{Number: n, Branch: branch, State: state, Commit: commit, From: from, Into: "main", Author: worker}
	}
	by := func(login string, id int64, p tree.BranchPR) tree.BranchPR {
		p.Author = fact.Actor{Login: login, UID: id, Kind: "human"}
		return p
	}
	into := func(b string, p tree.BranchPR) tree.BranchPR {
		p.Into = b
		return p
	}
	merged := pr(3, "MERGED", "aa", "same")
	made := func(commit string) tree.BranchPR { p := pr(3, "MERGED", "cc", "same"); p.Merge = commit; return p }
	for name, c := range map[string]struct {
		made    []tree.BranchPR
		unread  bool
		missing map[string]string
		tip     string
		over    bool
		said    string
	}{
		"merged":                         {made: []tree.BranchPR{merged}, tip: "aa", over: true},
		"closed":                         {made: []tree.BranchPR{pr(3, "CLOSED", "AA", "same")}, tip: "aa", over: true},
		"merged, older ones not read":    {made: []tree.BranchPR{merged}, missing: map[string]string{tree.OlderBranchPRs: "x"}, tip: "aa", over: true},
		"merged by a commit of its own":  {made: []tree.BranchPR{made("aa")}, tip: "cc", over: true},
		"merged, but not here":           {made: []tree.BranchPR{made("dd")}, tip: "cc", said: "the merge of pull request #3 is not in this history (a/01)"},
		"nobody read what it made":       {made: []tree.BranchPR{made("")}, tip: "cc", said: "the merge of pull request #3 made was not read, and the head of that request is not in this history (a/01)"},
		"an older one is open":           {made: []tree.BranchPR{pr(2, "OPEN", "aa", "same"), merged}, tip: "aa"},
		"one of unknown origin is open":  {made: []tree.BranchPR{merged, pr(4, "OPEN", "aa", "")}, tip: "aa"},
		"merged aside":                   {made: []tree.BranchPR{into("wip", merged)}, tip: "aa"},
		"merged aside, pushed after":     {made: []tree.BranchPR{into("wip", merged)}, tip: "bb"},
		"merged, nobody read where":      {made: []tree.BranchPR{into("", merged)}, tip: "aa", said: "into which branch pull request #3 was merged was not read (a/01)"},
		"merged aside, and then closed":  {made: []tree.BranchPR{into("wip", merged), pr(4, "CLOSED", "aa", "same")}, tip: "aa"},
		"merged aside, and then on main": {made: []tree.BranchPR{into("wip", merged), pr(4, "MERGED", "aa", "same")}, tip: "aa", over: true},
		"merged on main, and then aside": {made: []tree.BranchPR{merged, into("wip", pr(4, "MERGED", "aa", "same"))}, tip: "aa", over: true},
		"an older state merged aside":    {made: []tree.BranchPR{into("wip", pr(2, "MERGED", "bb", "same")), merged}, tip: "aa", over: true},
		"an older state on main":         {made: []tree.BranchPR{pr(2, "MERGED", "bb", "same"), into("wip", merged)}, tip: "aa"},
		"aside by a commit seen here":    {made: []tree.BranchPR{into("wip", made("aa"))}, tip: "cc"},
		"not here, and then closed":      {made: []tree.BranchPR{made("dd"), pr(4, "CLOSED", "cc", "same")}, tip: "cc", said: "the merge of pull request #3 is not in this history (a/01)"},
		"a fork's was merged aside":      {made: []tree.BranchPR{into("wip", pr(2, "MERGED", "aa", "fork")), pr(3, "CLOSED", "aa", "same")}, tip: "aa", over: true},
		"closed, for another branch":     {made: []tree.BranchPR{into("wip", pr(3, "CLOSED", "aa", "same"))}, tip: "aa", over: true},
		"a stranger's was closed":        {made: []tree.BranchPR{by("eve", 66, pr(3, "CLOSED", "aa", "same"))}, tip: "aa"},
		"a stranger's of that name":      {made: []tree.BranchPR{by("worker[bot]", 66, pr(3, "CLOSED", "aa", "same"))}, tip: "aa"},
		"nobody knows whose was closed":  {made: []tree.BranchPR{by("", 0, pr(3, "CLOSED", "aa", "same"))}, tip: "aa"},
		"closed, a stranger's beside it": {made: []tree.BranchPR{pr(3, "CLOSED", "aa", "same"), by("eve", 66, pr(4, "CLOSED", "bb", "same"))}, tip: "aa", over: true},
		"merged, a stranger's beside it": {made: []tree.BranchPR{merged, by("eve", 66, pr(4, "CLOSED", "bb", "same"))}, tip: "aa", over: true},
		"a stranger's was merged":        {made: []tree.BranchPR{by("eve", 66, merged)}, tip: "aa", over: true},
		"a stranger's is open":           {made: []tree.BranchPR{merged, by("eve", 66, pr(4, "OPEN", "aa", "same"))}, tip: "aa"},
		"one of a mapped person":         {made: []tree.BranchPR{by("Ann", 11, pr(3, "CLOSED", "aa", "same"))}, tip: "aa", over: true},
		"one of an author":               {made: []tree.BranchPR{by("bob", 12, pr(3, "CLOSED", "aa", "same"))}, tip: "aa", over: true},
		"pushed after the merge":         {made: []tree.BranchPR{merged}, tip: "bb"},
		"only an older one ended here":   {made: []tree.BranchPR{pr(4, "CLOSED", "bb", "same"), merged}, tip: "aa"},
		"the name in a fork":             {made: []tree.BranchPR{pr(3, "CLOSED", "aa", "fork")}, tip: "aa"},
		"a fork's beside it":             {made: []tree.BranchPR{merged, pr(4, "OPEN", "cc", "fork"), pr(5, "CLOSED", "cc", "fork")}, tip: "aa", over: true},
		"another branch":                 {made: []tree.BranchPR{{Number: 3, Branch: "fix/a-01", State: "MERGED", Commit: "aa", From: "same"}}, tip: "aa"},
		"another branch merged aside":    {made: []tree.BranchPR{{Number: 4, Branch: "wip-2", State: "MERGED", Commit: "aa", From: "same", Into: "wip"}, pr(3, "CLOSED", "aa", "same")}, tip: "aa", over: true},
		"none yet":                       {tip: "aa"},
		"none among those read":          {missing: map[string]string{tree.OlderBranchPRs: "only the last 500"}, tip: "aa", said: "only the last 500 (a/01)"},
		"of unknown origin":              {made: []tree.BranchPR{pr(3, "MERGED", "aa", "")}, tip: "aa", said: "whose branch pull request #3 was made from (a/01)"},
		"its commit is not read":         {made: []tree.BranchPR{merged}, said: "was not read (a/01)"},
		"the request's commit is not":    {made: []tree.BranchPR{pr(3, "MERGED", "", "same")}, tip: "aa", said: "was not read (a/01)"},
		"nobody read the pull requests":  {unread: true, tip: "aa", said: "were not read (a/01)"},
		"they could not be read":         {made: []tree.BranchPR{merged}, missing: map[string]string{tree.BranchPRs: "no answer"}, tip: "aa", said: "no answer (a/01)"},
		"they were not asked for at all": {unread: true, missing: map[string]string{tree.BranchPRs: tree.NotAsked}, tip: "aa", said: tree.NotAsked + " (a/01)"},
	} {
		w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Todo, 1)))
		w.Config = &tree.Config{Trusted: []fact.Actor{worker}, Humans: map[string]fact.Actor{"ann": {Login: "ann"}}, Authors: map[string]fact.Actor{"bob": {Login: "bob", UID: 12}}}
		w.Forge.Branches, w.Forge.Missing = tree.Read("main", branch), c.missing
		w.Git.ByHash = map[string]*tree.Commit{"aa": {}}
		if !c.unread {
			w.Forge.Made = tree.Read(c.made...)
		}
		if c.tip != "" {
			w.Forge.Tips = tree.Read(tree.Tip{Branch: branch, SHA: c.tip})
		}
		b, want := Build(w, Options{}), "a/02"
		if c.over {
			want = "a/01 a/02"
		}
		if got := queued(b); got != want || !b.Claims.Known {
			t.Errorf("%s: offered %q, want %q", name, got, want)
		}
		if !strings.HasSuffix(b.Claims.Stale, c.said) || (b.Claims.Stale == "") != (c.said == "") || strings.Contains(b.Status(), "COULD NOT CHECK — dead claims:") != (c.said != "") {
			t.Errorf("%s: said %q, want %q", name, b.Claims.Stale, c.said)
		}
	}
}

// A branch for a brief takes it off the queue, and without the branch it is back.
func TestAClaimedBriefComesBack(t *testing.T) {
	w := world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.Todo, 1)))
	for _, c := range []struct {
		branches []string
		queue    string
	}{{nil, "a/01 a/02"}, {[]string{"fix/a-01-work"}, "a/02"}, {[]string{"fix/b-01-work"}, "a/01 a/02"}, {nil, "a/01 a/02"}} {
		w.Forge.Branches = tree.Read(c.branches...)
		b := Build(w, Options{})
		if got := queued(b); got != c.queue || !b.Claims.Known {
			t.Errorf("%v: %s, claims known %t", c.branches, got, b.Claims.Known)
		}
	}
}

// Work waits until what it depends on is verified, not only delivered.
func TestWorkWaitsForAVerifiedDependency(t *testing.T) {
	for _, c := range []struct {
		name string
		dep  fact.Status
		on   []string
		want string
	}{
		{"nothing to wait for", fact.Todo, nil, ""},
		{"not begun", fact.Todo, []string{"a/01"}, "depends:fail"},
		{"under way", fact.InProgress, []string{"a/01"}, "depends:fail"},
		{"delivered", fact.Implemented, []string{"a/01"}, "depends:fail"},
		{"verified", fact.Verified, []string{"a/01"}, ""},
		{"done", fact.Done, []string{"a/01"}, ""},
		{"no such brief", fact.Done, []string{"a/09"}, "depends:unknown"},
	} {
		d := Build(world(stream("a", "P1", brief("a/01", c.dep, 1), brief("a/02", fact.Todo, 1, depends(c.on...)))), Options{}).Decision("a/02")
		if got := codes(d); got != c.want || d.Eligible() != (c.want == "") || d.Offered != (c.want == "") {
			t.Errorf("%s: %q, eligible %t, offered %t", c.name, got, d.Eligible(), d.Offered)
		}
	}
}

// A stream that allows one at a time offers one, none while that one is under way, and none when
// nobody could read what is under way. The streams beside it go on as before.
func TestAStreamThatAllowsOneAtATime(t *testing.T) {
	build := func(branches ...string) *tree.Tree {
		one := stream("one", "P0", many("one", 3)...)
		one.MaxConcurrent = 1
		w := world(one, stream("free", "P1", many("free", 3)...))
		w.Forge.Branches = tree.Read(branches...)
		return w
	}
	const rest = "free/01 free/02 free/03"
	b := Build(build(), Options{})
	if got := queued(b); !b.Claims.Known || got != "one/01 "+rest {
		t.Errorf("nothing under way: known %t, %s", b.Claims.Known, got)
	}
	if got := codes(b.Decision("one/02")); got != "stream-cap:fail" {
		t.Errorf("the second one: %s", got)
	}
	b = Build(build("feat/one-02-work"), Options{})
	if got := queued(b); got != rest {
		t.Errorf("one under way: %s", got)
	}
	if got := codes(b.Decision("one/02")) + ", " + codes(b.Decision("one/01")); got != "claimed:fail, stream-cap:fail" {
		t.Errorf("one under way: %s", got)
	}
	w := build()
	w.Forge = nil
	b = Build(w, Options{})
	if got := queued(b); b.Claims.Known || got != rest {
		t.Errorf("not read: known %t, %s", b.Claims.Known, got)
	}
	for _, id := range []fact.ID{"one/01", "one/02", "one/03"} {
		if got := codes(b.Decision(id)); got != "in-flight-unknown:unknown" {
			t.Errorf("not read, %s: %s", id, got)
		}
	}
	holdsLine(t, "not read", b.Status(), "**DEGRADED — claim filtering did not run:**")
}

var (
	runs   = fact.Check{ID: "1", Class: "ci", Run: "go test ./..."}
	judges = fact.Check{ID: "1", Class: "model"}
)

// The page says how much waits to be judged and for whom, and warns once that is over the limit.
// Only what the desk itself can do is its debt.
func TestTheDebtOfTheDesk(t *testing.T) {
	waiting := func(stream string, n int) (bs []*tree.Brief) {
		for i := range n {
			bs = append(bs, brief(fmt.Sprintf("%s/%02d", stream, i+1), fact.Implemented, 1, checks(judges)))
		}
		return bs
	}
	finished := func(stream string, n int) (bs []*tree.Brief) {
		for i := range n {
			bs = append(bs, brief(fmt.Sprintf("%s/%02d", stream, i+1), fact.Done, 1))
		}
		return bs
	}
	const over = "judgements against"
	for _, c := range []struct {
		name       string
		owed, done int
		warns      bool
	}{{"over", 11, 20, true}, {"at the limit", 10, 20, false}, {"more than was finished", 3, 2, true}, {"as much as was finished", 3, 3, false}, {"nothing", 0, 0, false}} {
		b := Build(world(stream("a", "P1", waiting("a", c.owed)...), stream("b", "P1", finished("b", c.done)...)), Options{})
		page := b.Status()
		if b.Debt != (Debt{Desk: c.owed, Done: c.done}) || b.Debt.Breached() != c.warns || strings.Contains(page, over) != c.warns {
			t.Errorf("%s: %+v, over %t, the page warns %t", c.name, b.Debt, b.Debt.Breached(), strings.Contains(page, over))
		}
		if c.warns {
			holdsLine(t, c.name, page, fmt.Sprintf("**The desk owes %d judgements against %d done.**", c.owed, c.done))
		}
	}

	desk := append(waiting("a", 3),
		brief("a/04", fact.Implemented, 1, checks(runs), ran(1, fact.Fail, &fact.Blocker{Kind: "environment", Ref: "o/r#3"})),
		brief("a/05", fact.Implemented, 1, checks(runs)))
	asleep := stream("c", "P1", waiting("c", 2)...)
	asleep.Status = "paused"
	b := Build(world(stream("a", "P1", desk...), stream("b", "P1", finished("b", 3)...)), Options{})
	if b.Debt != (Debt{Desk: 3, Done: 3}) || b.Debt.Breached() {
		t.Errorf("three for the desk: %+v", b.Debt)
	}
	holdsLine(t, "mixed", b.Status(), "## Awaiting verification / review (5: 0 for the driver · 0 for workers · 1 for an operator · 1 runner-pending · 3 for the desk)")
	if b = Build(world(stream("b", "P1", finished("b", 3)...), asleep), Options{}); b.Debt.Desk != 0 || len(b.Waiting) != 2 {
		t.Errorf("a paused stream: %+v, %d waiting", b.Debt, len(b.Waiting))
	}
	b = Build(world(stream("a", "P1", brief("a/01", fact.Implemented, 1, checks(runs), ran(1, fact.Fail, nil)))), Options{})
	if b.Debt.Desk != 0 || b.Waiting[0].Bucket != Rework {
		t.Errorf("a failure is a worker's, not the desk's: %+v, %s", b.Debt, b.Waiting[0].Bucket)
	}
}

// How long a brief has waited is counted from when it got there, and left out when nobody knows.
func TestHowLongABriefHasWaited(t *testing.T) {
	since := func(at time.Time) func(*tree.Brief) { return func(b *tree.Brief) { b.Events[0].At = at } }
	b := Build(world(stream("a", "P1",
		brief("a/01", fact.Implemented, 0, checks(judges), since(now.Add(-3*time.Hour))),
		brief("a/02", fact.Implemented, 2, checks(judges)),
		brief("a/03", fact.Implemented, 0, checks(judges), since(time.Time{})))), Options{})
	got := map[fact.ID]string{}
	for _, w := range b.Waiting {
		got[w.ID] = w.Age
	}
	if len(got) != 3 || got["a/01"] != "3h" || got["a/02"] != "2d" || got["a/03"] != "" {
		t.Errorf("%v", got)
	}
}

// A brief blocked by the environment is held and waits for an operator. Any other word holds nothing
// and moves it nowhere; lint names it.
func TestOnlyTheEnvironmentBlocks(t *testing.T) {
	by := func(s string) func(*tree.Brief) { return func(b *tree.Brief) { b.BlockedBy = s } }
	for word, want := range map[string]struct {
		codes  string
		bucket Bucket
	}{"env": {"environment:fail", EnvBlocked}, "network": {"", Runner}, "": {"", Runner}} {
		b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 1, by(word)), brief("a/02", fact.Implemented, 1, checks(runs), by(word)))), Options{})
		if got := codes(b.Decision("a/01")); got != want.codes || b.Decision("a/01").Offered != (want.codes == "") || b.Waiting[0].Bucket != want.bucket {
			t.Errorf("%q: %s, offered %t, %s", word, got, b.Decision("a/01").Offered, b.Waiting[0].Bucket)
		}
	}
}

// Work that measures a queue waits while that queue is over its limit, and while nobody knows it.
func TestWorkThatMeasuresAQueue(t *testing.T) {
	build := func(queue string, owed int) *Board {
		on := func(b *tree.Brief) { b.Measures = &queue }
		bs := []*tree.Brief{brief("a/01", fact.Todo, 1, on), brief("a/02", fact.InProgress, 1, on), brief("a/03", fact.Todo, 1)}
		var late []*tree.Brief
		for i := range owed {
			late = append(late, brief(fmt.Sprintf("b/%02d", i+1), fact.Implemented, 1, checks(judges)))
		}
		return Build(world(stream("a", "P1", bs...), stream("b", "P1", late...)), Options{})
	}
	const line = "**Measure a queue that is over its limit; drain it first (1):**"
	for _, c := range []struct {
		name, queue string
		owed        int
		want        string
	}{
		{"over its limit", "verification-debt", 11, "drain-first:fail"},
		{"within its limit", "verification-debt", 0, ""},
		{"a queue nobody knows", "lint-debt", 0, "drain-first:unknown"},
	} {
		b := build(c.queue, c.owed)
		ids := strings.Fields(queued(b))
		slices.Sort(ids)
		offered := "a/01 a/02 a/03"
		if c.want != "" {
			offered = "a/02 a/03"
		}
		if got := codes(b.Decision("a/01")); got != c.want || strings.Join(ids, " ") != offered {
			t.Errorf("%s: %q, offered %v", c.name, got, ids)
		}
		if page := b.Status(); strings.Contains(page, line+" a/01") != (c.want != "") {
			t.Errorf("%s: held on the page %t", c.name, c.want == "")
		}
	}
}
