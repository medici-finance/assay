package gate

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// edited is a verified brief whose page a pull request changed after the delivery.
func edited(gate string, was, is map[string]any) (*world, *tree.Brief, *tree.PR) {
	w := newWorld()
	b := w.brief("01", func(b *tree.Brief) { b.Gate = gate })
	w.say(b, ada, "approve x/01 design")
	w.push(writer, b.Path)
	w.deliver(b, builder)
	w.review(b, reviewer)
	c := w.push(mallory, b.Path)
	c.PR = 100 + w.n
	w.squashed(c, mallory)
	pr := &tree.PR{Number: c.PR, Comments: tree.Read[tree.Comment](), State: "closed", Merge: c.Hash, HeadSHA: "head" + c.Hash, Author: mallory, MergedAt: c.At, BodyRead: true, Reviews: tree.Read[tree.Review]()}
	w.Forge.PRs[c.PR] = pr
	w.FieldsBy(func(_ *tree.Brief, at string) (map[string]any, error) {
		if at == c.Hash {
			return is, nil
		}
		return was, nil
	})
	b.Meta = is
	w.pass(b)
	return w, b, pr
}

func approved(pr *tree.PR, by fact.Actor) {
	pr.Reviews.Add(tree.Review{Author: by, State: "APPROVED", Commit: pr.HeadSHA, At: pr.MergedAt.Add(-time.Minute)})
}

func TestAChangeOfThePageNeedsAReviewToo(t *testing.T) {
	was := map[string]any{"title": "Do it", "files": []any{"a"}, "gate": "model", "version": 1}
	with := func(k string, v any) map[string]any {
		out := map[string]any{k: v}
		for o, x := range was {
			if o != k {
				out[o] = x
			}
		}
		return out
	}
	for field, is := range map[string]map[string]any{
		"files": with("files", []any{"a", "b"}), "risk": with("risk", map[string]any{"customer": "no"}), "gate": with("gate", "human"),
		"depends": with("depends", []any{"x/02"}), "handoffs": with("handoffs", []any{}), "a version taken back": with("version", 0), "authored": with("authored", "1 September 2026"), "outcome": with("outcome", "none"),
		"delivery": with("delivery", []any{map[string]any{"in": "#5", "covers": "full"}}), "gates": with("gates", "x"),
		"holds": with("holds", []any{}), "milestones": with("milestones", "m"), "one of tomorrow": with("later", "x"),
	} {
		w, b, pr := edited("model", was, is)
		allowed(t, w, b.ID, fact.Verified)
		refused(t, w, b.ID, fact.Done, "page-changed")
		approved(pr, mallory) // nobody approves their own
		refused(t, w, b.ID, fact.Done, "page-changed")
		approved(pr, reviewer)
		if v := Decide(w.Tree, b.ID, fact.Done); v.Result != fact.Pass {
			t.Errorf("%s, with a review: %v", field, v.Reasons)
		}
	}
	for name, is := range map[string]map[string]any{"nothing in the fields": was, "a title": with("title", "Do it well"), "a version that goes up, which takes approvals away": with("version", 2), "checks, which have a rule of their own": with("checks", "x")} {
		w, b, _ := edited("model", was, is)
		if v := Decide(w.Tree, b.ID, fact.Done); v.Result != fact.Pass {
			t.Errorf("%s: %v", name, v.Reasons)
		}
	}
	is := with("files", []any{"b"})
	w, b, _ := edited("model", nil, is) // the page came in after the work
	refused(t, w, b.ID, fact.Done, "page-changed")

	w, b, _ = edited("model", was, is)
	w.FieldsBy(func(*tree.Brief, string) (map[string]any, error) { return nil, errors.New("gone") })
	refused(t, w, b.ID, fact.Done, "page-changed")

	w, b, _ = edited("model", was, is)
	w.Git.Converted = w.Git.Commits[1] // the run is the newest
	allowed(t, w, b.ID, fact.Done)

	w, b, _ = edited("model", was, is)
	w.Forge = nil
	refused(t, w, b.ID, fact.Done, "forge-unread")

	w, b, _ = edited("human", was, is)
	refused(t, w, b.ID, fact.Done, "page-changed")
	w.say(b, ada, "approve x/01 delivery") // she signs the page as it is now
	allowed(t, w, b.ID, fact.Done)

	w, b, pr := edited("model", was, is) // the change under judgement cannot do it on the way
	approved(pr, reviewer)
	x := w.branch()
	x.ByID[b.ID].Meta = with("files", []any{"c"})
	refused(t, x, b.ID, fact.Done, "page-changed")
}

// Who may review a later change of the page, and what the reason says where its review can't be judged.
func TestWhoReviewedAChangeOfThePage(t *testing.T) {
	was, is := map[string]any{"files": []any{"a"}, "gate": "model", "version": 1}, map[string]any{"files": []any{"a", "b"}, "gate": "model", "version": 1}
	const none, wrote, unsure = "no independent reviewer", "nobody but its author reviewed", "wrote part of it is not known"
	only := func(by fact.Actor, state, commit string) func(*world, *tree.PR) {
		return func(_ *world, pr *tree.PR) {
			pr.Reviews = tree.Read(tree.Review{Author: by, State: state, Commit: cmp.Or(commit, pr.HeadSHA), At: pr.MergedAt.Add(-time.Second)})
		}
	}
	then := func(state string) func(*world, *tree.PR) {
		return func(_ *world, pr *tree.PR) {
			pr.Reviews.Add(tree.Review{Author: reviewer, State: state, Commit: pr.HeadSHA, At: pr.MergedAt.Add(-time.Second)})
		}
	}
	parts := func(by ...fact.Actor) func(*world, *tree.PR) {
		return func(w *world, pr *tree.PR) { w.squashed(w.Git.ByHash[pr.Merge], mallory, by...) }
	}
	for name, c := range map[string]struct {
		as  func(*world, *tree.PR)
		is  fact.Result
		say string // of the reason; "" is a pass
	}{
		"all of it is read":          {func(*world, *tree.PR) {}, fact.Pass, ""},
		"a person of the roster":     {only(ada, "APPROVED", ""), fact.Pass, ""},
		"nobody":                     {func(_ *world, pr *tree.PR) { pr.Reviews = tree.Read[tree.Review]() }, fact.Held, none},
		"its author":                 {only(mallory, "APPROVED", ""), fact.Held, none},
		"a stranger":                 {only(fact.Actor{Login: "stranger", UID: 99, Kind: "human"}, "APPROVED", ""), fact.Held, none},
		"another of the same name":   {only(fact.Actor{Login: reviewer.Login, UID: 98, Kind: "app"}, "APPROVED", ""), fact.Held, none},
		"a name without an id":       {only(fact.Actor{Login: reviewer.Login, Kind: "app"}, "APPROVED", ""), fact.Held, none},
		"a remark":                   {only(reviewer, "COMMENTED", ""), fact.Held, none},
		"an earlier commit":          {only(reviewer, "APPROVED", "older"), fact.Fail, "earlier commit"},
		"it was taken back":          {then("DISMISSED"), fact.Held, none},
		"changes were asked for":     {then("CHANGES_REQUESTED"), fact.Fail, "asked for changes"},
		"the reviews are unread":     {func(_ *world, pr *tree.PR) { pr.Reviews = tree.List[tree.Review]{} }, fact.Unknown, "were not read"},
		"the text is unread":         {func(_ *world, pr *tree.PR) { pr.BodyRead = false }, fact.Unknown, "were not read"},
		"which commit is not said":   {func(_ *world, pr *tree.PR) { pr.HeadSHA = "" }, fact.Unknown, "which commit was merged"},
		"another commit":             {func(_ *world, pr *tree.PR) { pr.Merge = "x" }, fact.Unknown, "cannot be tied"},
		"no pull request":            {func(w *world, pr *tree.PR) { delete(w.Forge.PRs, pr.Number) }, fact.Unknown, "was not read from the forge"},
		"the reviewer opened it":     {func(_ *world, pr *tree.PR) { pr.Author = reviewer }, fact.Held, wrote},
		"the reviewer wrote a part":  {parts(mallory, reviewer), fact.Held, wrote},
		"a part is an address":       {parts(mallory, fact.Actor{Login: "x@example.org"}), fact.Unknown, unsure},
		"the commit is unread":       {func(w *world, pr *tree.PR) { delete(w.Forge.Commits, pr.Merge) }, fact.Unknown, unsure},
		"its parts are unread":       {func(w *world, pr *tree.PR) { w.Forge.Commits[pr.Merge].Parts = tree.List[tree.Signed]{} }, fact.Unknown, unsure},
		"it has no parts":            {func(w *world, pr *tree.PR) { w.Forge.Commits[pr.Merge].Parts = tree.Read[tree.Signed]() }, fact.Unknown, unsure},
		"its changes are unread":     {func(w *world, pr *tree.PR) { w.Forge.Commits[pr.Merge].Changes = tree.List[tree.Change]{} }, fact.Unknown, unsure},
		"the opener is a name alone": {func(_ *world, pr *tree.PR) { pr.Author = fact.Actor{Login: "x"} }, fact.Unknown, unsure},
		"there is no opener":         {func(_ *world, pr *tree.PR) { pr.Author = fact.Actor{} }, fact.Unknown, unsure},
	} {
		w, b, pr := edited("model", was, is)
		approved(pr, reviewer)
		c.as(w, pr)
		v := Decide(w.Tree, b.ID, fact.Done)
		said := slices.ContainsFunc(v.Reasons, func(r Reason) bool { return r.Code == "page-changed" && strings.Contains(r.Detail, c.say) })
		if v.Result != c.is || said != (c.say != "") {
			t.Errorf("%s: %v %v", name, v.Result, v.Reasons)
		}
		if (c.is == fact.Unknown && c.say == unsure) != slices.ContainsFunc(v.Reasons, func(r Reason) bool { return strings.HasSuffix(r.Detail, `"approve x/01 delivery"`) }) {
			t.Errorf("%s: who can settle it: %v", name, v.Reasons)
		}
		if c.say != "" {
			w.say(b, ada, "approve x/01 delivery") // a person can always take the page as it is
			allowed(t, w, b.ID, fact.Done)
		}
	}
}

// Of two reviewers the reason names the same one each time.
func TestTheReasonOfAReviewIsTheSameEachTime(t *testing.T) {
	said := map[string]bool{}
	for range 40 {
		w := newWorld()
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		pr := w.Forge.PRs[m.PR]
		for _, by := range []fact.Actor{reviewer, ada} {
			pr.Reviews.Add(tree.Review{Author: by, State: "APPROVED", Commit: pr.HeadSHA, At: pr.MergedAt.Add(-time.Second)})
		}
		w.Forge.Commits[m.Hash].Parts = tree.List[tree.Signed]{}
		s := New(w.Tree).subject(b)
		_, _, why := s.reviewOf(s.mergeAt(m))
		if codes(why) != "review-unproven" {
			t.Fatalf("%+v", why)
		}
		said[why[0].Detail] = true
	}
	if len(said) != 1 {
		t.Errorf("%d different reasons: %v", len(said), said)
	}
}
