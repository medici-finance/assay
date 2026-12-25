package gate

import (
	"errors"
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
