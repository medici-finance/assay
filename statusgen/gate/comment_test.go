package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// on posts a comment on a pull request.
func (w *world) on(pr int, by fact.Actor, body string) *tree.Comment {
	w.n++
	w.Forge.PRs[pr].Comments.Add(tree.Comment{ID: int64(1000 + w.n), Author: by, Body: body, At: w.at(w.n)})
	return last(w.Forge.PRs[pr].Comments)
}

// TestTheLastWordOfAPersonDecides, wherever it stands: on the issue, on a card or on any pull request
// that delivered the work.
func TestTheLastWordOfAPersonDecides(t *testing.T) {
	const yes, no = "approve x/1 delivery", "reject x/1 delivery"
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, first, second int)
		code string
	}{
		"nobody says no": {func(w *world, b *tree.Brief, _, _ int) { w.approval(b, w.say(b, ada, yes), scopeDelivery) }, ""},
		"no on the first pull request, though later": {func(w *world, b *tree.Brief, first, second int) {
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
			w.on(first, ada, no)
			w.on(second, ada, "thanks")
		}, "approval-refused"},
		"no on the last pull request": {func(w *world, b *tree.Brief, _, second int) {
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
			w.on(second, ada, no)
		}, "approval-refused"},
		"no there, then a yes": {func(w *world, b *tree.Brief, first, _ int) {
			w.on(first, ada, no)
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
		}, ""},
		"a yes that was made a no later": {func(w *world, b *tree.Brief, first, _ int) {
			c := w.on(first, ada, no)
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
			w.n++
			c.Edited, c.EditedAt = true, w.at(w.n)
		}, "approval-refused"},
		"a no of an account": {func(w *world, b *tree.Brief, first, _ int) {
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
			w.on(first, builder, no)
			w.on(first, mallory, no)
		}, ""},
		"the first pull request is unread": {func(w *world, b *tree.Brief, first, _ int) {
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
			w.Forge.PRs[first].Comments = tree.List[tree.Comment]{}
		}, "forge-unread"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", guardedBrief)
			w.approval(b, w.say(b, ada, "approve x/1 design"), scopeDesign)
			first, second := w.deliver(b, builder).PR, w.deliver(b, builder).PR
			w.review(b, reviewer)
			w.pass(b)
			c.do(w, b, first, second)
			if c.code == "" {
				allowed(t, w, b.ID, fact.Done)
			} else {
				refused(t, w, b.ID, fact.Done, c.code)
			}
		})
	}
}

// TestNoAccountOutweighsAPerson: a run whose record the forge proves, or whose runner says so again,
// still does not count once a person said no to it.
func TestNoAccountOutweighsAPerson(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief, first, second int, this string)
		code string
	}{
		"a no, and the runner repeats its yes": {func(w *world, _ *tree.Brief, first, second int, this string) {
			w.on(second, verifier, "approve x/1 run "+this)
			w.on(first, ada, "reject x/1 run "+this)
			w.on(second, verifier, "approve x/1 run "+this)
		}, "approval-refused"},
		"a no on the issue": {func(w *world, b *tree.Brief, _, second int, this string) {
			w.say(b, ada, "reject x/1 run")
			w.on(second, verifier, "approve x/1 run "+this)
		}, "approval-refused"},
		"a person takes the no back": {func(w *world, _ *tree.Brief, first, second int, this string) {
			w.on(first, ada, "reject x/1 run "+this)
			w.on(second, ada, "approve x/1 run "+this)
		}, ""},
		"a no to another record": {func(w *world, _ *tree.Brief, first, _ int, _ string) {
			w.on(first, ada, "reject x/1 run 0123456789abcdef0123456789abcdef01234567")
		}, ""},
		"a pull request is unread": {func(w *world, _ *tree.Brief, first, second int, this string) {
			w.on(second, verifier, "approve x/1 run "+this)
			w.Forge.PRs[first].Comments = tree.List[tree.Comment]{}
		}, "forge-unread"},
	} {
		for _, signs := range []bool{true, false} {
			w := newWorld()
			b := w.brief("1", nil)
			first, second := w.deliver(b, builder).PR, w.deliver(b, builder).PR
			w.review(b, reviewer)
			w.pass(b)
			e := &b.Events[len(b.Events)-1]
			if !signs {
				w.Forge.Commits[w.Git.Head].Verified = false
				if c.code == "" { // then somebody has to speak for the record
					w.on(second, verifier, "approve x/1 run "+recordDigest(e))
				}
			}
			c.do(w, b, first, second, recordDigest(e))
			t.Run(name, func(t *testing.T) {
				if c.code == "" {
					allowed(t, w, b.ID, fact.Verified)
				} else {
					refused(t, w, b.ID, fact.Verified, c.code)
				}
			})
		}
	}
}

// TestAYesStandsInPlainText: what a reader may see as quoted, hidden or code is no yes, and a no
// counts there all the same.
func TestAYesStandsInPlainText(t *testing.T) {
	const yes = "approve x/1 delivery"
	for name, body := range map[string]string{
		"a fence":                         "```\n" + yes + "\n```",
		"three do not close four":         "````\n```\n" + yes + "\n````",
		"a fence with a word":             "```\n```go\n" + yes + "\n```",
		"after a fence":                   "```\nx\n```\n" + yes,
		"a fence of four":                 "````\n" + yes + "\n````",
		"tildes":                          "~~~\n" + yes,
		"four tildes":                     "~~~~\n" + yes + "\n~~~~",
		"in backticks over lines":         "`a\n" + yes + "\nb`",
		"struck over lines":               "~~a\n" + yes + "\nb~~",
		"indented":                        "He wrote:\n\n    x\n" + yes,
		"by a tab":                        "\tx\n" + yes,
		"beside a quote":                  "> approve?\n\n" + yes,
		"beside a quote in a list":        "- > approve?\n\n" + yes,
		"beside a quote in a numbered":    "1. > approve?\n\n" + yes,
		"in a details block":              "<details>\n\n" + yes + "\n\n</details>",
		"in an open comment":              "<!-- a\n" + yes,
		"in a tag":                        "<pre>\n" + yes + "\n</pre>",
		"in a tag that spans two lines":   "<div\nclass=a>\n" + yes,
		"a tag further down":              yes + "\n\n<b>x</b>",
		"with the ends of lines of a Mac": "```\r" + yes + "\r```",
	} {
		t.Run(name, func(t *testing.T) {
			w, b := ready()
			w.approval(b, w.say(b, ada, body), scopeDelivery)
			refused(t, w, b.ID, fact.Done, "comment-unclear")

			w, b = ready()
			w.approval(b, w.say(b, ada, yes), scopeDelivery)
			w.say(b, ada, "```\nreject x/1 delivery\n```\n"+name)
			refused(t, w, b.ID, fact.Done, "approval-refused")
		})
	}
	for body, ok := range map[string]bool{
		yes: true, "\n**" + yes + ".**\r\n\n": true, yes + "\napprove x/2 delivery": true, yes + "\nRuling-Subject: x/1@1 card=none": true,
		yes + "\n\nThanks": false, "Looks good to me.\n\n" + yes: false, yes + "\nprovided that the limit is measured": false,
		yes + "\naccept Q7": false, yes + "\nwe approve x/1 delivery": false,
	} {
		w, b := ready()
		w.approval(b, w.say(b, ada, body), scopeDelivery)
		if ok {
			allowed(t, w, b.ID, fact.Done)
		} else {
			refused(t, w, b.ID, fact.Done, "comment-unclear")
			w.say(b, ada, yes)
			allowed(t, w, b.ID, fact.Done)
			w.say(b, ada, body) // and the same words take the yes back
			refused(t, w, b.ID, fact.Done, "comment-unclear")
		}
	}
}

// TestANoIsHeardInAnyWords: it begins with a word that refuses and names the brief, or something of
// it. A no that does not say to what is about everything, until a person says yes again.
func TestANoIsHeardInAnyWords(t *testing.T) {
	const yes = "approve x/1 delivery"
	digest := fact.Sum(nil)
	for no, hold := range map[string]bool{
		"reject x/1": true, "Reject: the log of x/1 is empty.": true, "rejected x/1's delivery": true, "decline x/01, too early": true,
		"hold x/1 until Monday": true, "Hold on, x/1 is not measured": true, "No, x/1 still writes the file": true, "no — x/1 is wrong": true,
		"send back x/1": true, "Sent back: x/1 lacks a test": true, "- reject x/1": true, "1. reject x/1": true, "**Reject** `x/1`": true,
		"### Reject x/1": true, "```\nreject x/1\n```": true, "~~reject x/1~~": true, "Fine so far.\nhold x/1": true, "reject x:1": true,
		"reject " + digest: true, "reject x/1 delivery because": true, "reject x/2, and x/1 too": true,
		"reject x/2": false, "reject x/2 run " + digest: false, "reject x/10": false, "hold": false, "note x/1": false, "I reject x/1": false,
		"> reject x/1": false, "- > reject x/1": false, "nobody rejects x/1": false, "send x/1 back": true, "reject x/1 design": false,
	} {
		w, b := ready()
		w.say(b, ada, yes)
		allowed(t, w, b.ID, fact.Done)
		w.say(b, ada, no)
		if v := Decide(w.Tree, b.ID, fact.Done); (v.Result != fact.Pass) != hold || hold && !has(v.Reasons, "approval-refused") {
			t.Errorf("%q: %s (%s)", no, v.Result, codes(v.Reasons))
		}
		w.say(b, ada, yes)
		allowed(t, w, b.ID, fact.Done)
	}

	// Since the cutover the word may stand anywhere in a line that names the brief, and on the brief's
	// own issue a no needs no name.
	for no, hold := range map[string]bool{
		"I reject x/1": true, "Please hold x/1": true, "Do not start x/1": true, "Stop x/1": true, "not approved: x/1": true,
		"@desk hold x/1": true, "I take my approval of x/1 back": true, "x/1 isn't ready": true, "Don’t merge x/1": true, "x/1: not yet": true, "x/1: no": true,
		"I approve x/1, but wait for the log": true, "approve x/1 delivery, do not wait": true,
		"I say no to x/1": true, "Hi, no to x/1": true, "I refuse x/1": true, "Pause x/1": true, "cancel x/1": true, "abort x/1": true, "I disapprove x/1": true, "rejecting x/1": true, "Holding x/1": true, "x/1 is on-hold": true,
		"no": true, "Reject.": true, "Not yet.": true, "- hold": true, "No, the other way": true, "reject x/2": false, "Please hold x/2": false,
		"I cannot say": false, "What does x/1 cost?": false, "x/1 withholds nothing": false, "> stop x/1": false,
	} {
		for _, late := range []bool{true, false} {
			w, b := ready()
			w.Now = t0.AddDate(0, 3, 0)
			w.say(b, ada, yes)
			c := w.say(b, ada, no)
			if late {
				c.At = t0.AddDate(0, 0, 40)
			}
			v := Decide(w.Tree, b.ID, fact.Done)
			if late && (v.Result != fact.Pass) != hold || late && hold && !has(v.Reasons, "approval-refused") || !late && strings.HasPrefix(no, "I ") && v.Result != fact.Pass {
				t.Errorf("%q, late %t: %s (%s)", no, late, v.Result, codes(v.Reasons))
			}
			if w.say(b, ada, yes).At = t0.AddDate(0, 0, 41); hold {
				allowed(t, w, b.ID, fact.Done)
			}
		}
	}
	for _, scope := range []string{"", " design", " delivery", " withdraw", " drop", " lift-hold sha256:1"} {
		c := &tree.Comment{Body: "approve x/1" + scope, At: t0.AddDate(0, 0, 40)}
		if ds := New(newWorld().Tree).decisions(c, func(w string) bool { return w == "x/1" }, nil); len(ds) != 1 || ds[0].verdict != fact.Pass {
			t.Errorf("%q: %+v", c.Body, ds)
		}
	}
	w, b := ready() // an old comment that got its words later
	w.Now = t0.AddDate(0, 3, 0)
	w.say(b, ada, yes)
	c := w.say(b, ada, "Please hold x/1")
	c.Edited, c.EditedAt = true, t0.AddDate(0, 0, 40)
	refused(t, w, b.ID, fact.Done, "approval-refused")
	w, b = ready() // a stream whose name has such a word in it
	w.say(b, ada, yes)
	w.say(b, ada, "no-hold/1 is next, and so is x/1").At = t0.AddDate(0, 0, 40)
	allowed(t, w, b.ID, fact.Done)

	// A run needs no approval, and a no to the whole brief still holds it back.
	for lift, ok := range map[string]bool{"": false, "approve x/1 design": true, "approve x/1": true, "approve x/1 run": true, "approve x/2": false, "approve x/1 relink": false, "approve x/1\nif": false} {
		for _, no := range []string{"reject x/1", "reject x/1 run"} {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.pass(b)
			w.say(b, ada, no)
			refused(t, w, b.ID, fact.Verified, "approval-refused")
			w.say(b, verifier, "approve x/1 run "+recordDigest(&b.Events[len(b.Events)-1]))
			refused(t, w, b.ID, fact.Verified, "approval-refused")
			w.say(b, ada, lift)
			want := ok && (no == "reject x/1" || lift == "approve x/1 run") // a no that says to what ends with a yes to that
			if v := Decide(w.Tree, b.ID, fact.Verified); (v.Result == fact.Pass) != want {
				t.Errorf("%q, then %q: %s (%s)", no, lift, v.Result, codes(v.Reasons))
			}
		}
	}
}
