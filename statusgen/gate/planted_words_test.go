package gate

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// As in planted_test.go, for what people write.

func TestSpokenText(t *testing.T) {
	for body, want := range map[string]string{
		"a\n```\nb\n```\nc":                 "a,c",
		"a\n```\nb\n~~~\nc\n```\nd":         "a,d",
		"a\n````\nb\n```\nc\n````\nd":       "a,d",
		"a\n```go\nb\n``` c\nd\n```\ne":     "a,e",
		"a\n~~~\nb\n~~~\nc":                 "a,c",
		"a\n``b``\nc":                       "a,``b``,c",
		"a\n<!-- b\nc\nd -->\ne":            "a,e",
		"a\n<!-- b -->\nc":                  "a,c",
		"<!-- a\nb --> <!-- c\nd\ne -->\nf": "f",
		"> a\nb\n    c\n\td":                "b",
	} {
		if got := strings.Join(spoken(body), ","); got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
	if got := strings.Join(words("[x/1] {x/2} x/3@4 ~"+"x/4~ <x/5> a_b: x:6."), ","); got != "x/1,x/2,x/3,4,x/4,x/5,a_b,x:6" {
		t.Errorf("%q", got)
	}
	for w, want := range map[string]bool{"a/1": true, "a1/2b": true, "1/2": false, "a/b": false, "a/": false, "/1": false, "a": false, "a/:": false, "a//": false} {
		if namesBrief(w) != want {
			t.Errorf("%q: not %v", w, want)
		}
	}
}

func TestWhatALineDecides(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	s := New(w.Tree).subject(b)
	d := strings.Repeat("ab", 20)
	for line, want := range map[string]string{
		"approve x/1":                      "pass::",
		"approve x/1 delivery " + d:        "pass:delivery:" + d,
		"approve x/1 delivery if it holds": "held:delivery:",
		"approve x/1 nonsense":             "held::",
		"approve x/1 design " + d:          "held:design:",
		"approve x/1 run " + d:             "pass:run:" + d,
		"approve x/2":                      "",
		"approve":                          "",
		"reject x/1 design " + d:           "fail:design:",
		"reject x/1 run " + d:              "fail:run:" + d,
		"reject x/1 because it is slow":    "fail::",
		"reject " + d:                      "fail::",
		"reject x/2 " + d:                  "",
		"x/1: no":                          "fail::",
		"x/2: no":                          "",
	} {
		var got []string
		for _, d := range s.decides(&tree.Comment{Body: line, At: t0}) {
			got = append(got, d.verdict.String()+":"+d.scope+":"+d.bound)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	every := strings.Join(slices.Sorted(maps.Keys(kinds)), ",")
	for _, c := range []struct {
		d    decision
		want string
	}{
		{decision{verdict: fact.Fail}, every},
		{decision{verdict: fact.Held, mixed: true}, every},
		{decision{verdict: fact.Pass}, "delivery,design"},
		{decision{verdict: fact.Held}, "delivery,design"},
		{decision{verdict: fact.Pass, scope: scopeRun}, "run"},
		{decision{verdict: fact.Fail, scope: scopeRun}, "run"},
	} {
		var got []string
		for scope := range kinds {
			if c.d.covers(scope) {
				got = append(got, scope)
			}
		}
		slices.Sort(got)
		if strings.Join(got, ",") != c.want {
			t.Errorf("%+v covers %q, want %q", c.d, got, c.want)
		}
	}
}

func TestNamesOfThisBrief(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.Reg.Cell, w.Reg.Aliases = "home", map[string]tree.Alias{"ap": {Repo: repo}, "x": {Repo: repo}}
	s := New(w.Tree).subject(b)
	for name, want := range map[string]bool{
		"x/1": true, "x/01": true, "x:1": true, "ap:x:1": true, "app:x:1": true, "home:ap:x:1": true, "UUID-1": true,
		"x": false, "x/": false, "/1": false, "": false, "ap:zz:x:1": false, "home:x:1": false, "zz:x:1": false,
	} {
		if s.answersTo(name) != want {
			t.Errorf("%q: not %v", name, want)
		}
	}
}

func TestWhoseCommentItIs(t *testing.T) {
	w := newWorld()
	w.brief("1", nil)
	g := New(w.Tree)
	for name, c := range map[string]struct {
		by   fact.Actor
		apps bool
		code string
	}{
		"a person of the roster":          {ada, false, ""},
		"an app of the roster":            {reviewer, true, ""},
		"the same, where none may decide": {reviewer, false, "not-human"},
		"any other app":                   {fact.Actor{Login: "x[bot]", UID: 99, Kind: "app"}, true, "not-human"},
		"an app that calls itself human":  {fact.Actor{Login: "x[bot]", UID: 1, Kind: "human"}, false, "not-human"},
	} {
		if _, why := g.author(&tree.Comment{Author: c.by}, c.apps); codes(why) != c.code {
			t.Errorf("%s: %+v", name, why)
		}
	}
}

func TestFindingAComment(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	c := w.say(b, ada, "approve x/1")
	if got, _, why := New(w.Tree).find(ref{repo, 7, c.ID}); got == nil || why != nil {
		t.Errorf("%+v", why)
	}
	c.ID = 0
	if got, _, why := New(w.Tree).find(ref{repo, 7, 0}); got != nil || codes(why) != "no-such-comment" {
		t.Errorf("a comment without a number was found: %+v", why)
	}
	w.Repo = ""
	if _, _, why := New(w.Tree).find(ref{"", 7, 0}); codes(why) != "no-repository" {
		t.Errorf("%+v", why)
	}
}

// Where an approval event points is looked at, whatever kind of event it is; a close is none.
func TestWhereAnEventPoints(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.say(&tree.Brief{ID: b.ID, DecisionIssue: 50}, reviewer, "approve x/1 security")
	id := last(w.Forge.Issues[50].Comments).ID
	find := func() (*proven, []Reason) { return New(w.Tree).subject(b).approve(scopeSecurity, true, nil) }
	if p, _ := find(); p != nil {
		t.Error("it is on an issue that nobody links")
	}
	w.add(b, fact.Event{Kind: fact.KApproval, By: writer, Approval: &fact.Approval{Repo: repo, Issue: 50, Scope: scopeSecurity, Verdict: fact.Pass, Closed: true}}, writer)
	if p, why := find(); p != nil || why != nil {
		t.Errorf("%v %+v", p, why)
	}
	for _, k := range []fact.Kind{fact.KReview, fact.KApproval} {
		b.Events = b.Events[:1]
		w.add(b, fact.Event{Kind: k, By: writer, Approval: &fact.Approval{Repo: repo, Issue: 50, Comment: id, Scope: scopeSecurity, Verdict: fact.Pass}}, writer)
		if p, why := find(); p == nil {
			t.Errorf("%s: %+v", k, why)
		}
	}
}

// A person's no outlasts the later yes of an app.
func TestANoOfAPersonOutlastsAnApp(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.say(b, ada, "reject x/1 security")
	w.say(b, reviewer, "approve x/1 security")
	if p, _ := New(w.Tree).subject(b).approve(scopeSecurity, true, nil); p != nil {
		t.Error("an app overruled a person")
	}
	w.say(b, ada, "approve x/1 security")
	if p, why := New(w.Tree).subject(b).approve(scopeSecurity, true, nil); p == nil {
		t.Errorf("%+v", why)
	}
}

// A copy of a card is no place to approve anything.
func TestALineOnACopiedCard(t *testing.T) {
	for name, by := range map[string]fact.Actor{"the card app": writer, "a stranger": mallory, "nobody": {}} {
		w, b, card := closable()
		w.comment(card, ada, "approve x/01 delivery")
		card.Author = by
		if by.UID == 0 {
			delete(w.Config.Bots, cardApp)
		}
		if p, _ := New(w.Tree).subject(b).approve(scopeDelivery, false, nil); (p != nil) != (by == writer) {
			t.Errorf("opened by %s: %v", name, p)
		}
	}
}

// A comment that takes one record and refuses another is no plain yes, so it takes neither.
func TestAYesAndANoToTwoRecords(t *testing.T) {
	one, two := strings.Repeat("ab", 20), strings.Repeat("cd", 20)
	w := newWorld()
	b := w.brief("1", nil)
	c := w.say(b, ada, "approve x/1 run "+one+"\nreject x/1 run "+two)
	if p, why := New(w.Tree).subject(b).reads(c, ref{repo, 7, c.ID}, scopeRun, false, nil); p != nil || codes(why) != "approval-refused" {
		t.Errorf("%v %+v", p, why)
	}
}

// Since the cutover the delivery of a later revision is approved on its card, which shows it, or by
// naming it.
func TestALaterRevisionOnItsCard(t *testing.T) {
	w, b, _ := closable()
	w.Now = t0.AddDate(1, 0, 0)
	b.Revision = 2
	card := w.card(b)
	on := w.comment(card, ada, "approve x/01 delivery")
	off := w.say(b, ada, "approve x/01 delivery")
	on.At, off.At = t0.AddDate(0, 0, 40), t0.AddDate(0, 0, 40)
	s := New(w.Tree).subject(b)
	if why := s.sameRevision(on, ref{repo, card.Number, on.ID}, scopeDelivery); why != nil {
		t.Errorf("on the card: %+v", why)
	}
	if why := s.sameRevision(off, ref{repo, 7, off.ID}, scopeDelivery); codes(why) != "ruling-unbound" {
		t.Errorf("on the decision issue: %+v", why)
	}
}

// Who has answered is told why it does not count, and once.
func TestWhyARulingDoesNotCount(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		want string
	}{
		"nobody answered":  {func(*world, *tree.Brief) {}, "needs-ruling"},
		"with a condition": {func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1 design\nif the log stays") }, "comment-unclear"},
		"it was edited":    {func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1 design").Edited = true }, "needs-ruling,comment-edited"},
		"it is internal":   {func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1 design").Internal = true }, "needs-ruling,comment-internal"},
		"he said no":       {func(w *world, b *tree.Brief) { w.say(b, ada, "reject x/1") }, "approval-refused"},
		"a stranger did":   {func(w *world, b *tree.Brief) { w.say(b, mallory, "approve x/1 design") }, "needs-ruling"},
		"no issue is named": {func(_ *world, b *tree.Brief) {
			b.DecisionIssue, b.Ruling = 0, "https://h/acme/app/issues/7#issuecomment-1"
		}, "needs-ruling"},
		"nobody can ask": {func(w *world, b *tree.Brief) { b.DecisionIssue, w.Forge = 0, nil }, "needs-ruling"},
	} {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		w.say(b, writer, "a question")
		c.do(w, b)
		if got := codes(slices.CompactFunc(New(w.Tree).subject(b).ruled(fact.Implemented), func(a, b Reason) bool { return a.Code == b.Code })); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// A link may point to any answer of a person, also a no. That alone neither starts nor retires a brief.
func TestAnyAnswerMayBeLinked(t *testing.T) {
	w := newWorld()
	b := w.brief("1", guardedBrief)
	c := w.say(b, ada, "reject x/1")
	if why := New(w.Tree).subject(b).ruling(""); codes(why) != "needs-ruling" {
		t.Errorf("nobody links it: %+v", why)
	}
	b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(c.ID)
	s := New(w.Tree).subject(b)
	if why := s.ruling(""); why != nil {
		t.Errorf("%+v", why)
	}
	if why := s.ruling(scopeWithdraw); codes(why) != "needs-human" {
		t.Errorf("%+v", why)
	}
	if why := s.ruling(scopeDesign); codes(why) != "approval-refused" {
		t.Errorf("%+v", why)
	}
}

func TestWhichRecordIsCited(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.Reg.Decisions = []tree.Record{{ID: "DR-a"}, {ID: "DR-b"}, {ID: "DR-c"}, {ID: "DR-c"}}
	for id, code := range map[string]string{"DR-a": "", "DR-b": "", "DR-c": "ambiguous", "DR-d": "needs-design"} {
		b.Design = id
		if rec, why := New(w.Tree).subject(b).record(); codes(why) != code || code == "" && rec.ID != id {
			t.Errorf("%s: %v %+v", id, rec, why)
		}
	}
	if New(w.Tree).Missing(b) != nil || New(w.Tree).subject(b).needsDesign() {
		t.Error("nobody has to decide on it")
	}
}

// The last word about a design record, on the issue where it was ruled on.
func TestTheLastWordOnARecord(t *testing.T) {
	type said struct {
		by     fact.Actor
		at     int
		body   string
		edited int
	}
	for name, c := range map[string]struct {
		said []said
		no   bool
	}{
		"nothing since":                {[]said{{by: ada, at: 1, body: "reject DR-a"}}, false},
		"a no since":                   {[]said{{by: ada, at: 3, body: "reject DR-a"}}, true},
		"a no to another":              {[]said{{by: ada, at: 3, body: "reject DR-b"}}, false},
		"a stranger's no":              {[]said{{by: mallory, at: 3, body: "reject DR-a"}}, false},
		"a no, then a yes":             {[]said{{by: ada, at: 3, body: "reject DR-a"}, {by: ada, at: 4, body: "approve DR-a"}}, false},
		"a yes, then a no":             {[]said{{by: ada, at: 3, body: "approve DR-a"}, {by: ada, at: 4, body: "reject DR-a"}}, true},
		"a no, then an edited yes":     {[]said{{by: ada, at: 3, body: "reject DR-a"}, {by: ada, at: 4, body: "approve DR-a", edited: 5}}, true},
		"a no that was edited in":      {[]said{{by: ada, at: 1, body: "reject DR-a", edited: 3}}, true},
		"a no, then a yes to another":  {[]said{{by: ada, at: 3, body: "reject DR-a"}, {by: ada, at: 4, body: "approve DR-b"}}, true},
		"a no, then a yes with a hook": {[]said{{by: ada, at: 3, body: "reject DR-a"}, {by: ada, at: 4, body: "approve DR-a\nor so"}}, true},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		is := func(n string) bool { return strings.EqualFold(n, "DR-a") }
		for _, x := range c.said {
			k := w.say(b, x.by, x.body)
			if k.At = w.at(x.at); x.edited > 0 {
				k.Edited, k.EditedAt = true, w.at(x.edited)
			}
		}
		if why := New(w.Tree).declined(&tree.Record{ID: "DR-a"}, is, &tree.Comment{At: w.at(2), Body: "approve DR-a"}, 7); (why != nil) != c.no {
			t.Errorf("%s: %+v", name, why)
		}
		if c.said[0].at == 1 {
			if why := New(w.Tree).declined(&tree.Record{ID: "DR-a"}, is, &tree.Comment{At: w.at(2), Body: "What does DR-a cost?"}, 7); why == nil {
				t.Errorf("%s, and a question is no yes", name)
			}
		}
	}
}

// Words behind a yes may be a condition; a question that takes a typed answer sees to that itself.
func TestACommentOfAnswersOnly(t *testing.T) {
	hs := []tree.Hold{{ID: "A5", Ask: "May it go?", Typed: true}, {ID: "N4"}}
	for body, want := range map[string]bool{
		"accept A5": true, "accept A5 if it holds": true, "accept N4": true, "accept N4 if it holds": false, "accept A5 N4 if it holds": false,
		"accept A5\n\naccept N4": true, "accept A5\raccept N4": true, "accept A5\r\n\r\naccept N4\r\n": true, "accept A5\rfine": false,
		"send back A5, it is slow": true, "fine": false, "": true,
	} {
		if onlyAnswers(body, hs) != want {
			t.Errorf("%q: not %v", body, want)
		}
	}
}

// An approval that is asked for at two states is asked for once in each.
func TestAnIrreversibleBriefIsAskedForOnce(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Gate, b.Risk.Irreversible = "human", true })
	w.say(b, ada, "approve x/1 design")
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.pass(b)
	for _, to := range []fact.Status{fact.Verified, fact.Done} {
		if got := codes(Decide(w.Tree, b.ID, to).Reasons); got != "needs-human" {
			t.Errorf("%s: %s", to, got)
		}
	}
}

// A person is not sent to an issue that nobody has opened.
func TestAMissingIssueIsNamed(t *testing.T) {
	for number, missing := range map[int]bool{0: true, 7: false} {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		b.DecisionIssue = number
		if got := New(w.Tree).subject(b).theIssue(); strings.Contains(got, "decision-issue") != missing {
			t.Errorf("%d: %s", number, got)
		}
	}
}
