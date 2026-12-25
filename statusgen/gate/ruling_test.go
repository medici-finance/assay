package gate

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// ruling is a brief that waits for a person's word on its design; say writes one after or before
// the cutover, and links it if so asked.
func ruling(late, linked bool, version int) (w *world, b *tree.Brief, say func(string)) {
	w = newWorld()
	b = w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Revision = version })
	w.say(b, writer, "a question")
	w.Now = t0.AddDate(0, 3, 0)
	w.deliver(b, builder)
	return w, b, func(body string) {
		c := w.say(b, ada, body)
		if c.At = t0.AddDate(0, 0, 10); late {
			c.At = t0.AddDate(0, 0, 40)
		}
		if linked {
			b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + strconv.FormatInt(c.ID, 10)
		}
	}
}

func TestARulingIsAboutOneRevision(t *testing.T) {
	const yes = "approve x/1 design\n"
	for name, c := range map[string]struct {
		body    string
		version int
		early   string // what holds it when it was written before the cutover
		late    string // and after it
	}{
		"this revision":              {yes + "Ruling-Subject: x/1@1 card=none", 1, "", ""},
		"in full":                    {yes + "Ruling-Subject: c:self:x:b-01@2 card=none", 2, "", ""},
		"no version in the brief":    {yes + "Ruling-Subject: x/1@1 card=none", 0, "", ""},
		"the one before":             {yes + "Ruling-Subject: x/1@1 card=none", 2, "ruling-elsewhere", "ruling-elsewhere"},
		"another brief":              {yes + "Ruling-Subject: x/2@1 card=none", 1, "ruling-elsewhere", "ruling-elsewhere"},
		"another cell":               {yes + "Ruling-Subject: d:self:x:b-01@1 card=none", 1, "ruling-elsewhere", "ruling-elsewhere"},
		"no revision":                {yes + "Ruling-Subject: x/1 card=none", 1, "ruling-elsewhere", "ruling-elsewhere"},
		"a card that is not there":   {yes + "Ruling-Subject: x/1@1 card=sha256:" + strings.Repeat("0", 64), 1, "ruling-elsewhere", "ruling-elsewhere"},
		"a line that nobody reads":   {yes + "Ruling-Subject: x/1@1", 1, "ruling-unbound", "ruling-unbound"},
		"two of them":                {yes + "Ruling-Subject: x/1@1 card=none\nRuling-Subject: x/1@1 card=none", 1, "ruling-unbound", "ruling-unbound"},
		"none":                       {yes, 1, "", "ruling-unbound"},
		"none, to a later revision":  {yes, 2, "", "ruling-unbound"},
		"of the delivery, with none": {"approve x/1 delivery", 1, "", ""},
		"of the delivery of another": {"approve x/1 delivery", 2, "", "ruling-unbound"},
	} {
		for late, code := range map[bool]string{false: c.early, true: c.late} {
			w, b, say := ruling(late, false, c.version)
			w.Reg.Cell, w.Reg.Self, w.Reg.Aliases = "c", "self", map[string]tree.Alias{"self": {Repo: repo}}
			if say(c.body); code == "" {
				allowed(t, w, b.ID, fact.Implemented)
			} else {
				refused(t, w, b.ID, fact.Implemented, code)
			}
			if t.Failed() {
				t.Fatalf("%s, late: %v", name, late)
			}
		}
	}
}

func TestALinkedRulingInProseEndsWithTheCutover(t *testing.T) {
	for body, c := range map[string]struct{ early, late string }{
		"Option A for x/1, go ahead.":                                      {"", "no-decision"},
		"approve x/1 design":                                               {"", "ruling-unbound"},
		"approve x/1 design\nRuling-Subject: x/1@1 card=none":              {"", ""},
		"approve x/1 design\nRuling-Subject: x/1@1 card=none\nFine by me.": {"", "comment-unclear"},
		"reject x/1, start again":                                          {"approval-refused", "approval-refused"},
		"x/1: 1a\nRuling-Subject: x/1@1 card=none":                         {"", ""},
		"x/1: **Option B**\n\nRuling-Subject: x/1@1 card=none\n":           {"", ""},
		"x/1: 1a": {"", "ruling-unbound"},
		"x/1: 1a\nRuling-Subject: x/1@2 card=none":                           {"ruling-elsewhere", "ruling-elsewhere"},
		"x/1: 1a\nif the log stays\nRuling-Subject: x/1@1 card=none":         {"", "comment-unclear"},
		"x/1: 1a\nx/1: 1b\nRuling-Subject: x/1@1 card=none":                  {"", "comment-unclear"},
		"x/1: <option>\nRuling-Subject: x/1@1 card=none":                     {"comment-unclear", "no-decision"},
		"x/2: 1a, unlike x/1\nRuling-Subject: x/1@1 card=none":               {"", "no-decision"},
		"x/1: 1a, 2b, 3a\nRuling-Subject: x/1@1 card=none":                   {"", ""},
		"x/1: not yet\nRuling-Subject: x/1@1 card=none":                      {"", "approval-refused"},
		"x/1: wait\nRuling-Subject: x/1@1 card=none":                         {"", "approval-refused"},
		"x/1: I reject this\nRuling-Subject: x/1@1 card=none":                {"", "approval-refused"},
		"x/1: n\nRuling-Subject: x/1@1 card=none":                            {"", "no-decision"},
		"x/1: neither\nRuling-Subject: x/1@1 card=none":                      {"", "no-decision"},
		"x/1: which one is cheaper?\nRuling-Subject: x/1@1 card=none":        {"", "no-decision"},
		"x/1: B, but only if the log stays\nRuling-Subject: x/1@1 card=none": {"", "no-decision"},
		"x/1: Option\nRuling-Subject: x/1@1 card=none":                       {"", "no-decision"},
		"x/1: B?\nRuling-Subject: x/1@1 card=none":                           {"", "no-decision"},
		"x/1: no, start again\nRuling-Subject: x/1@1 card=none":              {"approval-refused", "approval-refused"},
		"**x/1**: hold\nRuling-Subject: x/1@1 card=none":                     {"approval-refused", "approval-refused"},
	} {
		for late, code := range map[bool]string{false: c.early, true: c.late} {
			w, b, say := ruling(late, true, 1)
			if say(body); code == "" {
				allowed(t, w, b.ID, fact.Implemented)
			} else if v := Decide(w.Tree, b.ID, fact.Implemented); v.Result == fact.Pass || !has(v.Reasons, code) {
				t.Errorf("%q, late %v: %s (%s), want %s", body, late, v.Result, codes(v.Reasons), code)
			}
		}
	}
}

// A decision record is ruled by naming it, or a brief that cites it as any ruling on that brief.
func TestARulingOnARecord(t *testing.T) {
	const subject = "\nRuling-Subject: x/1@1 card=none"
	for body, ok := range map[string]bool{
		"approve DR-a": true, "DR-a: no (old)": false, "DR-a: hold (old)": false, "DR-a: rejected (old)": false, "Going with DR-a. (old)": true, "DR-a: no": false, "DR-a: n": false, "DR-a: 1a (old)": true,
		"Going with DR-a.": false, "approved dr-a": true, "DR-a: 1a": true, "DR-a is wrong, redo it": false, "I do not approve DR-a": false,
		"What does DR-a cost?": false, "approve DR-a\nbut only if the log stays": false, "reject dr-a": false, "x/1: 1a" + subject: true, "approve x/1 design" + subject: true,
		"x/1: 1a": false, "approve x/1 design": false, "x/1: no" + subject: false, "x/1: 1a\nRuling-Subject: x/1@2 card=none": false, "Going with x/1.": false, "reject DR-a": false,
	} {
		old := strings.HasSuffix(body, " (old)")
		body = strings.TrimSuffix(body, " (old)")
		w, b, say := ruling(!old, false, 1)
		b.Design, b.Authored = "DR-a", t0
		say(body)
		id := last(w.Forge.Issues[7].Comments).ID
		w = w.branch()
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada", "ruling": "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(id)}}}
		if v := Decide(w.Tree, b.ID, fact.InProgress); (v.Result == fact.Pass) != ok {
			t.Errorf("%q, old %t: %s (%s)", body, old, v.Result, codes(v.Reasons))
		}
	}
}

// A later choice ends an earlier one, and counts only once the brief links to it.
func TestALaterOptionEndsAnEarlierOne(t *testing.T) {
	const subject = "\nRuling-Subject: x/1@1 card=none"
	for later, want := range map[string]string{"DR-a: 2b": "comment-unclear", "No.": "approval-refused", "DR-a: no": "approval-refused", "DR-a - no": "approval-refused", "Fine.": "", "reject x/9": ""} {
		w, b, say := ruling(true, false, 1)
		b.Design, b.Authored = "DR-a", t0
		say("approve DR-a")
		id := last(w.Forge.Issues[7].Comments).ID
		w.say(b, ada, later).At = t0.AddDate(0, 0, 41)
		w = w.branch()
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada", "ruling": "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(id)}}}
		if v := Decide(w.Tree, b.ID, fact.InProgress); (v.Result == fact.Pass) != (want == "") || want != "" && !has(v.Reasons, want) {
			t.Errorf("%q: %s (%s)", later, v.Result, codes(v.Reasons))
		}
	}
	for late, want := range map[bool]string{true: "comment-unclear", false: ""} {
		w, b, say := ruling(late, true, 1)
		say("x/1: 1a" + subject)
		allowed(t, w, b.ID, fact.Implemented)
		c := w.say(b, ada, "x/1: 2b"+subject)
		if c.At = t0.AddDate(0, 0, 11); late {
			c.At = t0.AddDate(0, 0, 41)
		}
		if want == "" {
			allowed(t, w, b.ID, fact.Implemented)
			continue
		}
		refused(t, w, b.ID, fact.Implemented, want)
		b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + strconv.FormatInt(c.ID, 10)
		allowed(t, w, b.ID, fact.Implemented)
	}
}

// What the gate and the card print is enough as printed.
func TestTheLinesToCopyAreEnough(t *testing.T) {
	w, b, say := ruling(true, false, 3)
	var line string
	for _, r := range Decide(w.Tree, b.ID, fact.Implemented).Reasons {
		if r.Code == "needs-ruling" {
			q := strings.Split(r.Detail, `"`)
			line = q[1] + "\n" + q[3]
		}
	}
	say(line)
	allowed(t, w, b.ID, fact.Implemented)

	w, b, say = ruling(true, false, 3)
	b.DecisionIssue, b.Name = 0, "x/1"
	w.state(b, fact.Implemented)
	card := cards.Plan(w.Tree, cards.Decision, "", New(w.Tree))
	if len(card) != 1 {
		t.Fatalf("%d cards", len(card))
	}
	b.DecisionIssue = 7
	i := w.Forge.Issues[7]
	i.Body = strings.ReplaceAll(card[0].Body, "\n", "\r\n")
	_, block, _ := strings.Cut(card[0].Body, "```text\n")
	block, _, _ = strings.Cut(block, "\n```")
	say(block)
	allowed(t, w, b.ID, fact.Implemented)
	i.Body = strings.Replace(i.Body, `"version":3`, `"version":4`, 1)
	refused(t, w, b.ID, fact.Implemented, "ruling-elsewhere")
}

// TestTheNumberOfAnIssueMayBeAPullRequestToo: where both are counted from one, an issue and the
// request of its number have nothing to do with each other.
func TestTheNumberOfAnIssueMayBeAPullRequestToo(t *testing.T) {
	w, b := ready()
	w.Forge.PRs[7] = &tree.PR{Number: 7}
	c := w.say(b, ada, "approve x/1 delivery")
	allowed(t, w, b.ID, fact.Done)
	w.Forge.PRs[7].Comments = tree.Read(tree.Comment{ID: 1, Author: ada, Body: "reject x/1", At: c.At.Add(time.Hour)})
	refused(t, w, b.ID, fact.Done, "approval-refused")
}

func TestAQuestionSentBackElsewhere(t *testing.T) {
	for _, on := range []string{"issue", "pull request"} {
		w, b, card := closable(asking()...)
		w.comment(card, ada, "accept Q1 Q10 N4")
		w.close(card, ada)
		allowed(t, w, b.ID, fact.Done)
		if on == "issue" {
			w.say(b, ada, "send back Q1, the log matters")
		} else {
			w.on(w.Forge.PRs[b.Events[deliveryOf(b)].Delivery.PR].Number, ada, "No to Q1.")
		}
		refused(t, w, b.ID, fact.Done, sentBack)
		w.comment(card, ada, "accept Q1")
		allowed(t, w, b.ID, fact.Done)
	}
}

// A no from before the card asked is no answer to the card.
func TestANoBeforeTheCard(t *testing.T) {
	for _, before := range []bool{true, false} {
		w, b, card := closable(asking()[2])
		c := w.say(b, ada, "send back N4")
		if c.At = card.Created.Add(time.Minute); before {
			c.At = card.Created.Add(-time.Minute)
		}
		w.close(card, ada)
		if before {
			allowed(t, w, b.ID, fact.Done)
		} else {
			refused(t, w, b.ID, fact.Done, sentBack)
		}
	}
}

func deliveryOf(b *tree.Brief) int {
	for i, e := range b.Events {
		if e.Delivery != nil {
			return i
		}
	}
	return -1
}
