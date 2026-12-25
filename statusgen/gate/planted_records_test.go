package gate

import (
	"strconv"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// As in planted_test.go, for design records and for answers on a card.

func TestTheOptionThatALineNames(t *testing.T) {
	for line, want := range map[string]string{
		"x/1: 1a": "x/1=1a", "**x/1: Option B**": "x/1=Option B", "x/1: a, b": "x/1=a, b", "x/1: 2.": "x/1=2",
		"c:x:1: b": "c:x:1=b", "`x/1`: 12": "x/1=12",
		"x/1:": "", "x/1": "", "x/1: option": "", "x/1: maybe 1": "", "x/1: n": "", "x/1: Y": "", "x/1: 1?": "",
		"x/1: 1ab": "", "x/1: no: b": "",
	} {
		got := ""
		if name, option, ok := picked(line); ok {
			got = name + "=" + option
		}
		if got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func TestAnAnswerAndWhatIsWrittenAfterIt(t *testing.T) {
	remark := tree.Hold{ID: "N4", Why: "the limit was not measured", State: tree.HoldUnchecked, OnCard: true}
	again := remark
	again.Why = "nor was the other"
	for name, c := range map[string]struct {
		holds []tree.Hold
		do    func(w *world, b *tree.Brief, i *tree.Issue)
	}{
		"quoted later": {asking(), func(w *world, b *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q1\naccept Q10")
			w.comment(i, ada, "> accept Q1\n\n```\naccept Q1\n```")
			w.close(i, ada)
		}},
		"a remark, signed off on the decision issue": {[]tree.Hold{remark}, func(w *world, b *tree.Brief, i *tree.Issue) {
			w.Forge.Issues[7].History, w.Forge.Issues[7].Body = true, remark.Line()+"\n"+remark.Quote()
			w.say(b, ada, "approve x/01 delivery "+tree.HoldsDigest([]tree.Hold{remark}))
		}},
		"two remarks of one name": {[]tree.Hold{remark, again}, func(w *world, b *tree.Brief, i *tree.Issue) { w.close(i, ada) }},
	} {
		w, b, i := closable(c.holds...)
		c.do(w, b, i)
		allowed(t, w, b.ID, fact.Done)
		if t.Failed() {
			t.Fatal(name)
		}
	}
}

func TestWhoDecidedARecord(t *testing.T) {
	const at = "https://github.com/" + repo + "/issues/7#issuecomment-"
	for name, c := range map[string]struct {
		by, says string
		linked   bool
		code     string
	}{
		"a person of the roster":              {"human:ada", "approve DR-a", true, ""},
		"with words after the name":           {"human:ada (by phone)", "approve DR-a", true, ""},
		"a name that is kept back":            {"human:<private>", "approve DR-a", true, ""},
		"the same, without a link":            {"human:<private>", "approve DR-a", false, "needs-design"},
		"somebody else":                       {"human:bob", "approve DR-a", true, "needs-design"},
		"not said to be a person":             {"ada", "approve DR-a", true, "needs-design"},
		"nobody":                              {"", "approve DR-a", true, "needs-design"},
		"a link that leads nowhere":           {"human:ada", "", true, "no-such-comment"},
		"the ruling of a brief that cites it": {"human:ada", "approve DR-a", false, ""},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Design, b.Authored = "DR-a", t0 })
		f := map[string]any{"decided-by": c.by}
		w.say(b, ada, "good")
		id := int64(999)
		if c.says != "" {
			id = w.say(b, ada, c.says).ID
		}
		link := at + strconv.FormatInt(id, 10)
		if c.linked {
			f["ruling"] = link
		} else if c.by == "human:ada" {
			b.Ruling = link
		}
		w = w.branch()
		b = w.ByID[b.ID]
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: f}}
		if got := codes(New(w.Tree).subject(b).recorded()); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}

	// A record whose own link is bad does not fall back on the ruling of a brief.
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Design, b.Authored = "DR-a", t0 })
	b.Ruling = at + strconv.FormatInt(w.say(b, ada, "approve DR-a").ID, 10)
	w = w.branch()
	b = w.ByID[b.ID]
	w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada", "ruling": at + "999"}}}
	if got := codes(New(w.Tree).subject(b).recorded()); got != "no-such-comment" {
		t.Errorf("a bad link: %q", got)
	}
}

func TestWhichBriefsOweADesign(t *testing.T) {
	for name, c := range map[string]struct {
		guarded bool
		late    bool
		want    bool
	}{
		"guarded and new": {true, true, true}, "guarded and old": {true, false, false}, "plain and new": {false, true, false},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) {
			if c.guarded {
				guardedBrief(b)
			}
			if b.Authored = designCutover; c.late {
				b.Authored = designCutover.AddDate(0, 0, 1)
			}
		})
		if New(w.Tree).subject(b).needsDesign() != c.want {
			t.Errorf("%s: not %v", name, c.want)
		}
	}
}

func TestACommentThatPicksAnOption(t *testing.T) {
	is := func(name string) bool { return name == "DR-a" }
	for body, want := range map[string]bool{
		"DR-a: 1a": true, "DR-a: b\nRuling-Subject: x/1@1 card=none\n": true, "\nDR-a: option 2\n\n": true,
		"DR-b: 1a": false, "DR-a: 1a\nDR-a: 1b": false, "DR-a: 1a\nand soon": false, "DR-a: maybe": false, "": false,
		"Ruling-Subject: x/1@1 card=none": false, "`DR-a: 1": false, "> DR-a: 1": false,
	} {
		if got := picks(&tree.Comment{Body: body}, is); got != want {
			t.Errorf("%q: %v", body, got)
		}
	}
}

// Before the cutover a comment that named the record was its ruling; since then it has to answer.
func TestARecordThatACommentOnlyNames(t *testing.T) {
	for _, c := range []struct {
		body string
		late bool
		code string
	}{
		{"DR-a it is", false, ""}, {"DR-a it is", true, "needs-design"},
		{"DR-a: 1", true, ""}, {"DR-a: 1", false, ""}, {"we do it", false, "needs-design"},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Design, b.Authored = "DR-a", t0 })
		w.Now = t0.AddDate(0, 3, 0)
		s := w.say(b, ada, c.body)
		if s.At = t0.AddDate(0, 0, 10); c.late {
			s.At = t0.AddDate(0, 0, 40)
		}
		w = w.branch()
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada",
			"ruling": "https://github.com/" + repo + "/issues/7#issuecomment-" + strconv.FormatInt(s.ID, 10)}}}
		if got := codes(New(w.Tree).subject(w.ByID[b.ID]).recorded()); got != c.code {
			t.Errorf("%q, late %v: %q, want %q", c.body, c.late, got, c.code)
		}
	}
}
