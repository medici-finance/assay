package gate

import (
	"fmt"
	"io/fs"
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
		"> reject x/1": false, "- > reject x/1": false, "nobody rejects x/1": false, "send x/1 back": true, "reject x/1 design": true,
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
		"I approve x/1, but wait for the log": true,
		"I say no to x/1":                     true, "Hi, no to x/1": true, "I refuse x/1": true, "Pause x/1": true, "cancel x/1": true, "abort x/1": true, "I disapprove x/1": true, "rejecting x/1": true, "Holding x/1": true, "x/1 is on-hold": true,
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
		if ds := New(newWorld().Tree).decisions(c, func(w string) bool { return w == "x/1" }, nil, false); len(ds) != 1 || ds[0].verdict != fact.Pass {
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

// A comment that opens with an approval, and in which a no may be a condition or a limit of it, is no
// refusal and no approval: it holds the brief until a person says what is meant. A no to the brief stays one.
func TestAYesWithANoBesideItIsForAPersonToRead(t *testing.T) {
	const wide = "Approve the following extension to DR-a D7 for x/1 and x/2: a skipped run is recorded, with no acceptance credit, and never counts as a failed assertion."
	ours := func(n string) bool { return strings.EqualFold(n, "x/1") || strings.EqualFold(n, "DR-a") }
	for body, both := range map[string]bool{
		wide: true, "approve x/1 delivery, do not wait": true, "Approve x/1. No key leaves the shed.": true, "Approved.\n- No acceptance credit\n- never on a Monday": true,
		"Ratified: option 1. A missing key refuses, never borrows.": true, "I approve x/1.\nThis does not open x/2.": true, "**Approved**: x/1, not the rest": true,
		"approve x/1, but do not build part B": true, "Approve x/1.\nNot in this change: the menu.": true, "Approve the DR-b extension.\nIt never deletes.": true,
		"Approve x/1. Hold times stay as they are.": true, "> no\n\nApprove x/1, never on a Monday": true, "Accepted for x/1. It cannot widen the roster.": true,

		"OK for x/1, but never on a Monday": true, "LGTM x/1. No key leaves the shed.": true, "Agreed: x/1, never on a Monday": true, "Go ahead with x/1, but no menu": true,
		"Yes to x/1, never on a Monday": true, "Okay for the design of x/1, not for part B": true, "x/1: approved, never on a Monday": true, "OK for x/1 delivery but never on a Monday": true, "LGTM x/1 only, not part B": true, "x/1: ok, but not part B": true,

		"Ok, x/1, not part B": false, "LGTM, but not the menu": false, "OK for x/2, not x/1": false, "Go ahead with x/2, not x/1": false, "Go ahead and drop x/1": false, "Go on with x/1, not x/2": false,
		"OK for x/1? Not yet": false, "Agreed that x/1 is not ready": false, "Agreed x/1 is not ready": false, "Agreed: x/1 still isn't ready": false, "Agreed: x/1 has not passed": false, "OK x/1 stays on hold": false, "OK for x/1 to wait, not to start": false, "OK for x/1. Hold it.": false, "Ok, hold x/1": false, "Agreed: x/1 never on a Monday": false,
		"x/1: ok, not yet": false, "x/1: ok it is not ready": false, "x/1: agreed, no": false, "To x/2, not x/1": false, "approve x/1.\nreject x/1 design": false,
		"I approve x/1, but wait for the log": false, "approve x/1. Hold it until Monday.": false, "Approve x/1.\nHold.": false, "Approve x/1.\nNot yet.": false,
		"approve x/1 design, but do not build it yet": false, "Approve x/1.\nDo not start x/1 before Monday.": false, "Approve x/1. On second thought, no.": false,
		"approve x/1 design; no to x/1": false, "Approve x/1.\nReject x/1.": false, "Approve DR-b, reject x/1": false, "approve x/2.\nx/1 is not ready": false,
		"Approve DR-b, x/1 is not ready": false, "Approve x/1? Not ready.": false, "Approved? No.": false, "Approve neither": false, "approve x/1.\nx/1: no": false,
		"approve x/1 design, and drop it": false, "Agreed, x/1 is not ready": false, "Ok. x/1 isn't ready": false, "x/1 is not approved": false, "No.": false, "": false, "I": false,
		"I would approve x/1, but it is not ready": false, "x/1: 1a, never on a Monday": false, "approve x/1.\nStop all of them": false, "approve x/1.\nDon't merge this": false, "Approve x/1.\nDo not merge.": false, "Approve x/1. Please don't start yet.": false,
	} {
		if got := yesAndNo(body, ours); got != both {
			t.Errorf("%q: %v", body, got)
		}
	}
	for body, code := range map[string]string{
		wide: "approval-mixed", "Approve x/1.\n- never on a Monday": "approval-mixed", "Approve x/1, never on a Monday": "approval-mixed", "approve x/1 delivery, do not wait": "approval-mixed",
		"OK for x/1, but never on a Monday": "approval-mixed", "LGTM x/1, but not part B": "approval-mixed", "Agreed: x/1, never on a Monday": "approval-mixed", "x/1: approved, not part B of x/1": "approval-mixed",
		"Agreed, x/1 is not ready": "approval-refused", "Ok. x/1 isn't ready": "approval-refused", "OK for x/2, not x/1": "approval-refused", "OK for x/1. Hold x/1.": "approval-refused",
		"Approve x/1, never on a Monday.\nHold it.": "approval-refused", "Approve x/2.\nx/1 is not ready": "approval-refused",
	} {
		w, b := ready()
		w.Now = t0.AddDate(0, 3, 0)
		w.say(b, ada, body).At = t0.AddDate(0, 0, 40)
		refused(t, w, b.ID, fact.Done, code) // alone it is no approval
		w, b = ready()
		w.Now = t0.AddDate(0, 3, 0)
		w.say(b, ada, "approve x/1 delivery")
		allowed(t, w, b.ID, fact.Done)
		w.say(b, mallory, body).At = t0.AddDate(0, 0, 40)
		allowed(t, w, b.ID, fact.Done)
		w.say(b, ada, body).At = t0.AddDate(0, 0, 41)
		refused(t, w, b.ID, fact.Done, code) // and it takes one back
		if v := Decide(w.Tree, b.ID, fact.Done); code == "approval-mixed" && (v.Result != fact.Held || has(v.Reasons, "approval-refused")) {
			t.Errorf("%q: %s (%s)", body, v.Result, codes(v.Reasons))
		}
		w.say(b, ada, "reject x/1").At = t0.AddDate(0, 0, 42)
		refused(t, w, b.ID, fact.Done, "approval-refused")
		w.say(b, ada, "approve x/1 delivery").At = t0.AddDate(0, 0, 43)
		allowed(t, w, b.ID, fact.Done)

		w = newWorld() // a run that an app verified
		w.Now = t0.AddDate(0, 3, 0)
		b = w.brief("1", nil)
		w.deliver(b, builder)
		w.pass(b)
		allowed(t, w, b.ID, fact.Verified)
		w.say(b, ada, body).At = t0.AddDate(0, 0, 40)
		refused(t, w, b.ID, fact.Verified, code)

		w = newWorld() // a brief that waits for its ruling
		w.Now = t0.AddDate(0, 3, 0)
		b = w.brief("1", guardedBrief)
		w.say(b, ada, body).At = t0.AddDate(0, 0, 40)
		if v := New(w.Tree).Ruled(b.ID); v.Result == fact.Pass || has(v.Reasons, "approval-refused") != (code == "approval-refused") {
			t.Errorf("%q, before the work: %s (%s)", body, v.Result, codes(v.Reasons))
		}
	}
}

// The desk tools end everything they post with a line that says for whom the account works. It neither
// spoils an approval by an app nor lends it anybody's name. Under a person's login it shows that software
// wrote the comment.
func TestALineOfTheToolIsNotPartOfTheComment(t *testing.T) {
	const by = "\n\nOn-behalf-of: human:ada"
	for name, c := range map[string]struct {
		body func(yes string) string
		code string // of the refusal
	}{
		"as the tool writes it":  {func(yes string) string { return yes + by + "\n" }, ""},
		"nobody at the session":  {func(yes string) string { return yes + by + " mode:unattended" }, ""},
		"from the website":       {func(yes string) string { return yes + "\r\n\r\nOn-behalf-of: human:ada" }, ""},
		"above the approval":     {func(yes string) string { return "On-behalf-of: human:ada\n\n" + yes }, "comment-unclear"},
		"in the middle":          {func(yes string) string { return yes + by + "\n\n" + yes }, "comment-unclear"},
		"twice":                  {func(yes string) string { return yes + by + by }, "comment-unclear"},
		"no empty line above it": {func(yes string) string { return yes + "\nOn-behalf-of: human:ada" }, "comment-unclear"},
		"with words behind it":   {func(yes string) string { return yes + by + " if it is green" }, "comment-unclear"},
		"for two":                {func(yes string) string { return yes + by + ", human:grace" }, "comment-unclear"},
		"for nobody":             {func(yes string) string { return yes + "\n\nOn-behalf-of: human:" }, "comment-unclear"},
		"for a placeholder":      {func(yes string) string { return yes + "\n\nOn-behalf-of: human:<name>" }, "comment-unclear"},
		"for an account":         {func(yes string) string { return yes + "\n\nOn-behalf-of: ada" }, "comment-unclear"},
		"another key":            {func(yes string) string { return yes + "\n\nApproved-by: human:ada" }, "comment-unclear"},
		"indented":               {func(yes string) string { return yes + "\n\n  On-behalf-of: human:ada" }, "comment-unclear"},
		"a condition above it":   {func(yes string) string { return yes + "\nif it is green" + by }, "comment-unclear"},
		"a quote":                {func(yes string) string { return "> " + yes + by }, "needs-second"},
		"a block of code":        {func(yes string) string { return "```\n" + yes + by }, "comment-unclear"},
		"a hidden comment":       {func(yes string) string { return "<!--\n" + yes + by }, "comment-unclear"},
		"nothing but the line":   {func(string) string { return by }, "needs-second"},
	} {
		t.Run(name, func(t *testing.T) {
			// A second agent may agree to this one.
			w := newWorld()
			w.brief("1", func(b *tree.Brief) { b.Design = "DR-1" })
			w = w.branch()
			b := w.ByID["x/1"]
			b.Design = ""
			w.push(builder, b.Path)
			said := w.say(b, reviewer, "")
			said.Body = c.body("approve x/1 relink " + fact.Digest([3]string{b.Design, b.Ruling, "7"}))
			if c.code == "" {
				clean(t, w)
				said.Edited = true
				stopped(t, w, "comment-edited")
				said.Edited, said.Author = false, builder // whoever made the change stays who made it
				stopped(t, w, "own-approval")
			} else {
				stopped(t, w, c.code)
			}

			// Only a person may agree to this one. An app stays an app, whomever the line names.
			w, b = ready()
			w = w.branch()
			b = w.ByID[b.ID]
			b.Checks = append(b.Checks, testCheck("2"))
			w.push(builder, b.Path)
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "2", New: b.Checks[1].Hash()}}, builder)
			said = w.say(b, reviewer, c.body("approve x/1 check-change "+ChecksDigest(b.Checks)))
			stopped(t, w, "needs-second")
			said.Author = mallory // nor does it make a stranger somebody
			stopped(t, w, "needs-second")
			// Nor is it the word of a person: software wrote it with their login.
			w.Config.Humans["grace"] = fact.Actor{Login: "grace-login", UID: 2, Kind: "human"}
			w.Config.Bless = ada
			for _, a := range w.Config.Humans {
				said.Author = a
				if c.code != "" {
					stopped(t, w, c.code)
				} else if stopped(t, w, "comment-unclear"); !strings.Contains(fmt.Sprint(Transitions(w.Tree)), "ends with a line that software writes") {
					t.Errorf("%s is not told what is wrong with it", a.Login)
				}
			}
			said.Author, said.Body = ada, "approve x/1 check-change "+ChecksDigest(b.Checks)
			clean(t, w)
		})
	}

	// A sign-off that ends with it counts neither as recorded nor as typed.
	w, b := ready()
	c := w.say(b, ada, "approve x/1 delivery"+by)
	refused(t, w, b.ID, fact.Done, "comment-unclear")
	w.approval(b, c, scopeDelivery)
	refused(t, w, b.ID, fact.Done, "comment-unclear")

	// It hides no refusal.
	for _, no := range []string{"reject x/1", "Please hold x/1"} {
		w, b := ready()
		w.say(b, ada, "approve x/1 delivery")
		w.say(b, ada, no+by).At = t0.AddDate(0, 0, 40)
		refused(t, w, b.ID, fact.Done, "approval-refused")
	}
}

// A commit and a digest look alike. A line that refuses something, names no brief and holds the id of a
// commit is about that commit, as in the notice that a tool posts when it marks a pull request ready. A no
// that names the brief, or a digest that is no commit here, stays one.
//
// regression: #4276
func TestACommitIsNoDigest(t *testing.T) {
	const head = "647189cf43ad096e3bb010cd3eaf80574261b98a"
	const notice = "Could not check the forge's merge verdict after this change was marked ready, at head `" + head + "`: the forge reported BLOCKED."
	late := t0.AddDate(0, 0, 40)
	record := fact.Sum([]byte("a record"))
	for body, no := range map[string]bool{
		notice: false, strings.ReplaceAll(notice, head, strings.ToUpper(head)): false, "Hold: " + head + " is not built yet": false, "Not merged yet, at MERGE": false,

		"reject x/1": true, "Do not take x/1 at " + head: true, notice + "\nreject x/1": true, "x/1: no, " + head + " is red": true,
		"reject " + record: true, "I refuse the run " + record: true, "The run " + record + " did not start from " + head: true,
	} {
		t.Run(body, func(t *testing.T) {
			// A person says it on the pull request that delivered the work.
			w, b := ready()
			w.Now = t0.AddDate(0, 3, 0)
			c := w.deliver(b, builder)
			w.review(b, reviewer)
			w.pass(b)
			w.Forge.PRs[c.PR].HeadSHA = head
			first(w.Forge.PRs[c.PR].Reviews).Commit = head
			said := strings.ReplaceAll(body, "MERGE", c.Hash)
			w.say(b, ada, "approve x/1 delivery").At = t0.AddDate(0, 0, 39)
			allowed(t, w, b.ID, fact.Done)
			w.on(c.PR, ada, said).At = late
			if v := Decide(w.Tree, b.ID, fact.Done); (v.Result != fact.Pass) != no || no && !has(v.Reasons, "approval-refused") {
				t.Errorf("%q, by a person: %s (%s)", said, v.Result, codes(v.Reasons))
			}

			// An app of the roster says it where a second agent may agree.
			w = newWorld()
			w.Now = t0.AddDate(0, 3, 0)
			b = w.brief("1", func(b *tree.Brief) { b.Design = "DR-1" })
			c = w.deliver(b, builder)
			w.Forge.PRs[c.PR].HeadSHA = head
			w = w.branch()
			b = w.ByID["x/1"]
			b.Design = ""
			w.push(builder, b.Path)
			w.say(b, reviewer, strings.ReplaceAll(body, "MERGE", c.Hash)).At = late
			if no {
				stopped(t, w, "approval-refused")
			} else {
				stopped(t, w, "needs-second")
			}
			w.say(b, reviewer, "approve x/1 relink "+fact.Digest([3]string{b.Design, b.Ruling, "7"})).At = late.Add(1)
			clean(t, w)
		})
	}

	// Behind the brief's name a commit stays what the no is about.
	w := newWorld()
	b := w.brief("1", nil)
	merge := w.deliver(b, builder).Hash
	if ds := New(w.Tree).subject(b).decides(&tree.Comment{Body: "reject x/1 delivered-by " + merge, At: late}); len(ds) != 1 || ds[0].verdict != fact.Fail || ds[0].bound != merge {
		t.Errorf("%+v", ds)
	}
}

// On the brief's own issue and on its card a person means the brief, also when the line holds the id of a commit.
//
// regression: #4276
func TestANoWithACommitInIt(t *testing.T) {
	const head = "647189cf43ad096e3bb010cd3eaf80574261b98a"
	late := t0.AddDate(0, 0, 40)
	for _, no := range []string{"I reject the delivery", "I withdraw my approval", "I do not approve this", "I do not accept the delivery", "Do not merge this", "Do not ship this yet",
		"Please hold the delivery", "I revoke my yes", "Not approved", "Reject"} {
		for _, form := range []string{"", " at 647189c", " at ID", " ID", ": ID", " (ID)", ", ID is broken", " of `ID`", "\n\nSeen at ID"} {
			for name, id := range map[string]string{"a head": head, "a head in capitals": strings.ToUpper(head), "a merge": ""} {
				for _, card := range []bool{false, true} {
					line, _, _ := strings.Cut(form, "\n")
					if whole := strings.Contains(line, "ID"); !whole && (card || name != "a head") { // a line without one is for other tests
						continue
					}
					w, b, i := closable()
					w.ReadBy(func(string) ([]byte, error) { return nil, fs.ErrNotExist })
					c := w.Git.Delivered[b.ID][0]
					w.Now = t0.AddDate(0, 3, 0)
					w.Forge.PRs[c.PR].HeadSHA = head
					first(w.Forge.PRs[c.PR].Reviews).Commit = head
					w.say(b, ada, "approve x/01 delivery").At = t0.AddDate(0, 0, 39)
					allowed(t, w, b.ID, fact.Done)
					if id == "" {
						id = c.Hash
					}
					said := no + strings.ReplaceAll(form, "ID", id)
					if card {
						w.comment(i, ada, said).At = late
					} else {
						w.say(b, ada, said).At = late
					}
					if refused(t, w, b.ID, fact.Done, "approval-refused"); t.Failed() {
						t.Fatalf("%q, with %s, on the card: %v", said, name, card)
					}
					w.say(b, ada, "approve x/01 delivery").At = late.Add(1)
					allowed(t, w, b.ID, fact.Done)
				}
			}
		}
	}
}

// The other places where a person rules read such a no in the same way.
//
// regression: #4276
func TestANoWithACommitElsewhere(t *testing.T) {
	for _, no := range []string{"I reject this", "I do not approve this", "Rejected"} {
		for _, form := range []string{"", " at ID", ": ID", " (ID)"} {
			// The design, after a yes to it.
			w, b, say := ruling(true, false, 1)
			id := w.Git.Head
			said := no + strings.ReplaceAll(form, "ID", id)
			say("approve x/1 design\nRuling-Subject: x/1@1 card=none")
			allowed(t, w, b.ID, fact.Implemented)
			w.say(b, ada, said).At = t0.AddDate(0, 0, 41)
			if v := Decide(w.Tree, b.ID, fact.Implemented); !has(v.Reasons, "approval-refused") {
				t.Errorf("%q, to a design: %s (%s)", said, v.Result, codes(v.Reasons))
			}

			// The ruling that a brief links to.
			w, b, say = ruling(true, true, 1)
			say(no + strings.ReplaceAll(form, "ID", w.Git.Head) + "\nRuling-Subject: x/1@1 card=none")
			if v := Decide(w.Tree, b.ID, fact.Implemented); !has(v.Reasons, "approval-refused") {
				t.Errorf("%q, as a ruling: %s (%s)", said, v.Result, codes(v.Reasons))
			}

			// A design record.
			w = newWorld()
			b = w.brief("1", nil)
			w.push(builder)
			w.say(b, ada, no+strings.ReplaceAll(form, "ID", w.Git.Head)).At = w.at(9)
			is := func(n string) bool { return n == "DR-a" }
			if why := New(w.Tree).declined(&tree.Record{ID: "DR-a"}, is, &tree.Comment{At: w.at(2), Body: "approve DR-a"}, 7); !has(why, "approval-refused") {
				t.Errorf("%q, to a record: %+v", said, why)
			}
		}
	}

	// An entry of a register, on the pull request that changes it.
	w := entered([]tree.Record{open}, []tree.Record{with(open, "resolved", true, "authorized-by", "human:ada")})
	w.on(12, ada, w.yes("F-a"))
	clean(t, w)
	w.on(12, ada, "reject "+w.Git.Head)
	stopped(t, w, "approval-refused")
}

// Only a commit that is known is one: with a pull request that was not read, its head may be a digest.
func TestAnUnreadHeadMayBeADigest(t *testing.T) {
	const head = "647189cf43ad096e3bb010cd3eaf80574261b98a"
	for known, body := range map[string]string{"": "Not ready, at " + head, "a pull request": "Not ready, at " + head, "the history": "Not ready, at " + strings.ToUpper(head)} {
		w, b := ready()
		w.Now = t0.AddDate(0, 3, 0)
		c := w.deliver(b, builder)
		w.review(b, reviewer)
		w.pass(b)
		w.say(b, ada, "approve x/1 delivery").At = t0.AddDate(0, 0, 39)
		w.on(c.PR, ada, body).At = t0.AddDate(0, 0, 40)
		switch known {
		case "":
			w.Forge.Missing["change 13"] = "no answer"
			refused(t, w, b.ID, fact.Done, "approval-refused")
			continue
		case "a pull request":
			w.Forge.PRs[13] = &tree.PR{Number: 13, HeadSHA: head, Comments: tree.Read[tree.Comment](), Reviews: tree.Read[tree.Review]()}
		case "the history":
			w.Git.ByHash[head] = &tree.Commit{Hash: head}
		}
		allowed(t, w, b.ID, fact.Done)
	}
}
