package gate

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// As in planted_test.go, for holds, moves and what a change brings in.

func TestWhatACardShows(t *testing.T) {
	for line, want := range map[string][2]bool{ // a fold, a tag
		"<details>":                          {true, true},
		"</details>":                         {true, true},
		"<summary>why</summary>":             {true, true},
		"<summary>why":                       {false, true},
		"why</summary>":                      {false, true},
		"<summary><b>why</b></summary>":      {false, true},
		"plain":                              {false, false},
		"1 < 2":                              {false, false},
		"a <- b, a <= b, <1>, <_x>, <{y}>":   {false, false},
		"<B>":                                {false, true},
		"<a":                                 {false, true},
		"<z>":                                {false, true},
		"<!-- a":                             {false, true},
		"<?php":                              {false, true},
		"</b":                                {false, true},
		"ends with <":                        {false, false},
		"<@x> <[y]> <`z`>":                   {false, false},
		"<<b>":                               {false, true},
		"<details> <summary>why</summary>":   {false, true},
		"<details open>":                     {false, true},
		"<summary>a</summary></details> <hr": {false, true},
	} {
		if got := [2]bool{folds(line), opensTag(line)}; got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
	for text, want := range map[string]bool{"b\nc": true, "b\n\nc": true, "c\nb": false, "b\nd": false, " b \n c ": true, "": true, "b c": false} {
		if shows([]string{"a", "b", "", "c", "d"}, text) != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
}

// A brief that is where it was, or past it, is not held there, unless the change took it there.
func TestAHoldStopsNoStateThatWas(t *testing.T) {
	for at, want := range map[fact.Status]string{
		fact.Todo: "todo", fact.InProgress: "in-progress", fact.Implemented: "in-progress,implemented",
	} {
		for _, landed := range []bool{true, false} {
			w := newWorld()
			b := w.brief("1", nil)
			if !landed {
				w = w.branch()
				b = w.ByID[b.ID]
			}
			w.state(b, at)
			s := New(w.Tree).subject(b)
			var got []string
			for _, to := range []fact.Status{fact.Todo, fact.InProgress, fact.Implemented, fact.Verified} {
				if s.settled(to) {
					got = append(got, string(to))
				}
			}
			if landed && strings.Join(got, ",") != want || !landed && got != nil {
				t.Errorf("at %s, landed %t: %v", at, landed, got)
			}
		}
	}
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Holds = []tree.Hold{{ID: "A", Why: "wait"}} })
	if why := New(w.Tree).subject(b).onHold(fact.Withdrawn); len(why) != 1 || strings.Contains(why[0].Detail, "()") {
		t.Errorf("%+v", why)
	}
	b.Holds[0].Ruling = "https://h/1"
	if why := New(w.Tree).subject(b).onHold(fact.Withdrawn); len(why) != 1 || !strings.Contains(why[0].Detail, "(https://h/1)") {
		t.Errorf("%+v", why)
	}
}

// A question that asks for a typed answer now is still the same question; one that asks for less is not.
func TestAskingMoreTakesNothingAway(t *testing.T) {
	for name, c := range map[string]struct {
		was, now []tree.Hold
		taken    int
	}{
		"as it was":    {[]tree.Hold{{ID: "A"}}, []tree.Hold{{ID: "A"}}, 0},
		"typed now":    {[]tree.Hold{{ID: "A"}}, []tree.Hold{{ID: "A", Typed: true}}, 0},
		"typed before": {[]tree.Hold{{ID: "A", Typed: true}}, []tree.Hold{{ID: "A"}}, 1},
		"gone":         {[]tree.Hold{{ID: "A"}}, nil, 1},
		"reworded":     {[]tree.Hold{{ID: "A", Why: "x"}}, []tree.Hold{{ID: "A", Why: "y"}}, 1},
	} {
		s := &subject{b: &tree.Brief{Holds: c.now}, was: &tree.Brief{Holds: c.was}}
		if got := s.taken(); len(got) != c.taken {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestTheQuestionsOfABrief(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) {
		b.Holds = []tree.Hold{{ID: "A"}, {ID: "B", OnCard: true}}
		b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "well?"})
	})
	w = w.branch()
	b = w.ByID[b.ID]
	b.Holds = []tree.Hold{{ID: "C", OnCard: true}}
	s := New(w.Tree).subject(b)
	var got []string
	for _, h := range s.answerable() {
		got = append(got, h.ID)
	}
	if strings.Join(got, ",") != "2,design,C,B" {
		t.Errorf("%v", got)
	}
}

// The design text without the parts that are written later, and which record it is about.
func TestTheTextOfADesign(t *testing.T) {
	ask := func(do func(b *tree.Brief), page string) string {
		w := newWorld()
		b := w.brief("1", guardedBrief)
		b.Title = "The one"
		do(b)
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/a.md", Title: "By path", Fields: map[string]any{"title": "Two logs."}}, {ID: "DR-b", Path: "docs/b.md", Title: "By path"}}
		w.ReadBy(func(p string) ([]byte, error) { return []byte(page + strings.TrimPrefix(p, b.Path)), nil })
		d := New(w.Tree).subject(b).designText()
		if d == nil {
			return ""
		}
		return d.Path + "\n" + d.Ask.Ask + "\n" + d.Ask.Why
	}
	none := func(*tree.Brief) {}
	one := ask(none, "---\na: 1\n---\nbody\n## Evidence\none\n## More\nx\n")
	if two := ask(none, "---\na: 2\n---\nbody\n## Evidence\ntwo\n## More\nx\n"); one != two || one == "" {
		t.Errorf("what is written later is part of the design:\n%s\n%s", one, two)
	}
	for _, other := range []string{ask(none, "---\na: 1\n---\nbody\n## Evidence\none\n## More\ny\n"), ask(func(b *tree.Brief) { b.Title = "Another" }, "---\na: 1\n---\nbody\n## Evidence\none\n## More\nx\n")} {
		if one == other {
			t.Error("another design is the same one")
		}
	}
	if strings.Contains(one, "It decides") {
		t.Errorf("%s", one)
	}
	for id, title := range map[string]string{"DR-a": "It decides: Two logs. The work", "DR-b": "It decides: By path. The work"} {
		if got := ask(func(b *tree.Brief) { b.Design = id }, "x"); !strings.Contains(got, title) {
			t.Errorf("%s: %s", id, got)
		}
	}
	if got := ask(func(b *tree.Brief) { b.Design = "DR-none" }, "x"); got != "" {
		t.Errorf("%s", got)
	}
}

// What anybody may count on, and what is in doubt.
func TestWhatIsCovered(t *testing.T) {
	why := func(id, s string) []Reason {
		return []Reason{{Code: "forge-unread", Detail: "check " + id + ": " + s, Result: fact.Unknown}}
	}
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2"), testCheck("3")) })
	w.deliver(b, builder)
	w.pass(b)
	for name, c := range map[string]struct {
		doubt map[string][]Reason
		is    fact.Result
		says  string
	}{
		"all is read":     {nil, fact.Pass, ""},
		"one is in doubt": {map[string][]Reason{"2": why("2", "not read")}, fact.Unknown, "check 2: not read"},
		"two, for one reason": {map[string][]Reason{"1": why("1", "not read"), "3": why("3", "not read"), "2": why("2", "too old")}, fact.Unknown,
			"checks 1, 3: not read|check 2: too old"},
	} {
		is, open := Counted{Brief: b, Doubt: c.doubt}.Covered()
		if is != c.is || strings.Join(open, "|") != c.says {
			t.Errorf("%s: %s %q", name, is, open)
		}
	}
	w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
	if is, _ := (Counted{Brief: b, Doubt: map[string][]Reason{"2": why("2", "not read")}}).Covered(); is != fact.Fail {
		t.Errorf("a failure is hidden by a doubt: %s", is)
	}
}

// A run loses the passes that count for nothing, and no other answer.
func TestARunWithoutWhatDoesNotCount(t *testing.T) {
	for name, c := range map[string]struct {
		by   fact.Actor
		do   func(b *tree.Brief, e *fact.Event)
		want string // verdict and checks; "" when nothing is left
	}{
		"the verifier's":            {verifier, func(*tree.Brief, *fact.Event) {}, "pass 1,2"},
		"the builder's":             {builder, func(*tree.Brief, *fact.Event) {}, ""},
		"one failed":                {builder, func(_ *tree.Brief, e *fact.Event) { e.Run.Checks[1].Result, e.Run.Verdict = fact.Fail, fact.Fail }, "fail 2"},
		"one is unknown":            {builder, func(_ *tree.Brief, e *fact.Event) { e.Run.Checks[1].Result = fact.Unknown }, "unknown 2"},
		"a check that is gone":      {verifier, func(b *tree.Brief, _ *fact.Event) { b.Checks = b.Checks[:1] }, "pass 1,2"},
		"the builder's, and gone":   {builder, func(b *tree.Brief, _ *fact.Event) { b.Checks = b.Checks[:1] }, ""},
		"a check that changed":      {verifier, func(b *tree.Brief, _ *fact.Event) { b.Checks[0].Run += " -v" }, "pass 1,2"},
		"the builder's, on another": {builder, func(b *tree.Brief, _ *fact.Event) { b.Checks[0].Run, b.Checks[1].Run = "a", "b" }, ""},
		"for a person": {verifier, func(b *tree.Brief, e *fact.Event) {
			b.Checks[1].Class = "human"
			e.Run.Checks[1].Hash = b.Checks[1].Hash()
		}, "unknown 1"},
		"it was blocked": {builder, func(_ *tree.Brief, e *fact.Event) { e.Run.Blocker = &fact.Blocker{Kind: "human-action"} }, "unknown "},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Checks = append(b.Checks, testCheck("2")) })
		w.deliver(b, builder)
		w.add(b, w.result(b, fact.Pass, w.Git.Head), c.by)
		e := &b.Events[len(b.Events)-1]
		c.do(b, e)
		w.fold()
		got := ""
		if r := New(w.Tree).subject(b).counts(e); r != nil {
			var ids []string
			for _, x := range r.Checks {
				ids = append(ids, x.ID)
			}
			got = r.Verdict.String() + " " + strings.Join(ids, ",")
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestTheWorstReasonDecides(t *testing.T) {
	rs := []Reason{{Code: "a", Result: fact.Unknown}, {Code: "b", Result: fact.Fail}, {Code: "blocked", Result: fact.Held}, {Code: "c", Result: fact.Unknown}}
	if v := verdict(rs); v.Result != fact.Fail || codes(v.Reasons) != "blocked,a,b,c" {
		t.Errorf("%+v", v)
	}
	if v := verdict(nil); v.Result != fact.Pass || v.Reasons != nil {
		t.Errorf("%+v", v)
	}
}

func TestOneNumberInEverySpelling(t *testing.T) {
	for id, want := range map[fact.ID]fact.ID{"x/7": "x/7", "x/07": "x/7", "x/007": "x/7", "x/0": "x/0", "x/00": "x/0", "x/09b": "x/9b", "x/0b": "x/0b", "x/00b": "x/0b", "x/70": "x/70"} {
		if got := normID(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
}

// A brief is known again under a new number by its uuid, when that names one brief on both sides.
func TestABriefWithANewNumber(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		want bool
	}{
		"renumbered":      {func(*world, *tree.Brief) {}, true},
		"without a uuid":  {func(_ *world, b *tree.Brief) { b.UUID = "" }, false},
		"in other case":   {func(_ *world, b *tree.Brief) { b.UUID = strings.ToUpper(b.UUID) }, true},
		"and a copy":      {func(w *world, b *tree.Brief) { w.brief("3", func(x *tree.Brief) { x.UUID = b.UUID }) }, false},
		"the old is left": {func(w *world, _ *tree.Brief) { w.brief("1", nil) }, false},
		"a copy there": {func(w *world, b *tree.Brief) {
			x := *b
			x.ID = "x/9"
			w.Base.Streams[0].Briefs = append(w.Base.Streams[0].Briefs, &x)
		}, false},
	} {
		w := newWorld()
		w.brief("1", func(b *tree.Brief) { b.UUID = "uuid-1" })
		w = w.branch()
		b := w.Streams[0].Briefs[0]
		delete(w.ByID, b.ID)
		b.ID = "x/2"
		w.ByID[b.ID] = b
		c.do(w, b)
		if was := New(w.Tree).before(b); (was != nil) != c.want {
			t.Errorf("%s: %v", name, was)
		}
		if ids := New(w.Tree).subject(b).ids; (len(ids) == 2) != c.want {
			t.Errorf("%s: %v", name, ids)
		}
	}
}

// Each kind of event carries its own payload and no other.
func TestThePayloadOfAnEvent(t *testing.T) {
	parts := map[fact.Kind]func(e *fact.Event){
		fact.KState: func(e *fact.Event) { e.State = &fact.StateChange{} }, fact.KRun: func(e *fact.Event) { e.Run = &fact.Run{} },
		fact.KDelivery: func(e *fact.Event) { e.Delivery = &fact.Delivery{} }, fact.KApproval: func(e *fact.Event) { e.Approval = &fact.Approval{} },
		fact.KCheckChange: func(e *fact.Event) { e.Change = &fact.CheckChange{} },
	}
	for _, k := range []fact.Kind{fact.KState, fact.KRun, fact.KDelivery, fact.KApproval, fact.KCheckChange, fact.KNote, fact.KReview, "else"} {
		_, carries := parts[k]
		if e := (&fact.Event{Kind: k}); payload(e) != (k == fact.KNote || k == fact.KReview) {
			t.Errorf("%s with nothing: %t", k, payload(e))
		}
		for p, put := range parts {
			e := &fact.Event{Kind: k}
			put(e)
			if want := p == k || k == fact.KReview && p == fact.KApproval; payload(e) != want {
				t.Errorf("%s with the payload of %s: %t", k, p, !want)
			}
			if other := parts[fact.KRun]; p != fact.KRun {
				if other(e); payload(e) {
					t.Errorf("%s with two payloads, %t", k, carries)
				}
			}
		}
	}
}

func TestBriefsThatAValueNames(t *testing.T) {
	b := &tree.Brief{ID: "x/1"}
	for want, v := range map[string]any{"x/2": "2", "x/2,x/3": "2, 3", "y/2": "y/2", "y:2": "y:2", "x/2,y/3": []any{"2", []any{"y/3"}}, "": 2} {
		var got []string
		for _, id := range refsIn(v, b) {
			got = append(got, string(id))
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%v: %v", v, got)
		}
	}
}

// What a new brief says it was split from hands its flags on, whatever side it is found on.
func TestABriefSplitFromAnother(t *testing.T) {
	for name, c := range map[string]struct {
		from string
		do   func(b *tree.Brief)
		code string
	}{
		"its flags are gone":  {"1", func(*tree.Brief) {}, "flag-lost"},
		"they are kept":       {"1", guardedBrief, ""},
		"some of them":        {"1", func(b *tree.Brief) { b.Gate = "human" }, "flag-lost"},
		"of an unguarded one": {"2", func(*tree.Brief) {}, ""},
		"of nobody":           {"", func(*tree.Brief) {}, ""},
		"of one next door":    {"other:x:1", func(*tree.Brief) {}, ""},
	} {
		w := newWorld()
		w.brief("1", guardedBrief)
		w.brief("2", nil)
		w = w.branch()
		b := w.brief("3", func(b *tree.Brief) { b.Meta = map[string]any{"split-from": c.from} })
		c.do(b)
		if c.code != "" {
			stopped(t, w, c.code)
		} else if fs := Transitions(w.Tree); slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == "gate-flag-lost" }) {
			t.Errorf("%s: %v", name, fs)
		}
	}
}

// Who takes a brief away with its history or its links has to say so.
func TestABriefThatIsGone(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		code string
	}{
		"nothing was said of it": {func(*world, *tree.Brief) {}, ""},
		"it has a history":       {func(w *world, b *tree.Brief) { w.state(b, fact.InProgress) }, "gate-history-rewritten"},
		"it has a design":        {func(_ *world, b *tree.Brief) { b.Design = "DR-a" }, "gate-history-rewritten"},
		"it has a ruling":        {func(_ *world, b *tree.Brief) { b.Ruling = "https://h/1" }, "gate-history-rewritten"},
		"it was asked about":     {func(_ *world, b *tree.Brief) { b.DecisionIssue = 7 }, "gate-history-rewritten"},
		"it is held":             {func(_ *world, b *tree.Brief) { b.Holds = []tree.Hold{{ID: "A"}} }, "gate-drop"},
		"it is guarded":          {func(_ *world, b *tree.Brief) { guardedBrief(b) }, "gate-drop"},
	} {
		w := newWorld()
		w.brief("2", nil)
		b := w.brief("1", func(b *tree.Brief) { b.Gate, b.Risk, b.Design, b.Ruling, b.DecisionIssue = "", fact.Risk{}, "", "", 0 })
		c.do(w, b)
		w = w.branch()
		w.Streams[0].Briefs = slices.DeleteFunc(w.Streams[0].Briefs, func(x *tree.Brief) bool { return x.ID == b.ID })
		delete(w.ByID, b.ID)
		var got []string
		for _, f := range Transitions(w.Tree) {
			if f.Brief == b.ID {
				got = append(got, f.Rule)
			}
		}
		if strings.Join(got, ",") != c.code {
			t.Errorf("%s: %v, want %s", name, got, c.code)
		}
	}
}

// The archive takes what is finished, and of the rest only what nobody has to decide on.
func TestWhatMayBeArchived(t *testing.T) {
	for name, c := range map[string]struct {
		guarded, fresh bool
		at             fact.Status
		code           bool
	}{
		"guarded and open":      {true, false, fact.InProgress, true},
		"guarded, open and new": {true, true, fact.Todo, true},
		"guarded and done":      {true, false, fact.Done, false},
		"guarded and withdrawn": {true, false, fact.Withdrawn, false},
		"unguarded":             {false, false, fact.InProgress, false},
	} {
		w := newWorld()
		add := func(w *world) *tree.Brief {
			b := w.brief("1", nil)
			b.Gate, b.Risk = "", fact.Risk{}
			if c.guarded {
				guardedBrief(b)
			}
			if c.at != fact.Todo {
				w.state(b, c.at)
			}
			return b
		}
		if !c.fresh {
			add(w)
		}
		w = w.branch()
		if c.fresh {
			add(w)
		}
		w.ByID["x/1"].Archived = true
		if got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Rule == "gate-open-archive" }); got != c.code {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// A brief keeps its uuid once somebody has worked on it, or a person decides on it.
func TestWhenTheUUIDIsFixed(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		uuid string
		code bool
	}{
		"nobody has touched it": {func(*world, *tree.Brief) {}, "uuid-2", false},
		"it is guarded":         {func(_ *world, b *tree.Brief) { guardedBrief(b) }, "uuid-2", true},
		"it has a history":      {func(w *world, b *tree.Brief) { w.state(b, fact.InProgress) }, "uuid-2", true},
		"and the uuid is gone":  {func(w *world, b *tree.Brief) { w.state(b, fact.InProgress) }, "", true},
		"in other case":         {func(w *world, b *tree.Brief) { w.state(b, fact.InProgress) }, "UUID-1", false},
		"it had none":           {func(w *world, b *tree.Brief) { w.state(b, fact.InProgress); b.UUID = "" }, "uuid-2", false},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Gate, b.Risk, b.UUID = "", fact.Risk{}, "uuid-1" })
		c.do(w, b)
		w = w.branch()
		w.ByID[b.ID].UUID = c.uuid
		if got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Rule == "gate-identity-changed" }); got != c.code {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// A link to a ruling is judged once, when it comes in or changes.
func TestWhenALinkIsJudged(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(b *tree.Brief)
		want bool
	}{
		"untouched":           {func(*tree.Brief) {}, false},
		"another comment":     {func(b *tree.Brief) { b.Ruling = strings.Replace(b.Ruling, "-9", "-10", 1) }, true},
		"another issue":       {func(b *tree.Brief) { b.DecisionIssue = 8 }, true},
		"taken off":           {func(b *tree.Brief) { b.Ruling = "" }, false},
		"the title, and only": {func(b *tree.Brief) { b.Title = "New" }, false},
	} {
		w := newWorld()
		w.brief("1", func(b *tree.Brief) {
			b.Gate, b.Risk, b.Ruling = "", fact.Risk{}, "https://github.com/"+repo+"/issues/7#issuecomment-9"
		})
		w = w.branch()
		c.do(w.ByID["x/1"])
		if got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Key == "ruling" }); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// Two records behind one id are the change's doing only when they were not there, just so, before it.
func TestAnIdThatNamedTwoBefore(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world)
		want bool
	}{
		"as it was":    {func(*world) {}, false},
		"one moved on": {func(w *world) { w.state(w.Streams[0].Briefs[1], fact.InProgress) }, true},
		"a third came": {func(w *world) {
			y := *w.Streams[0].Briefs[1]
			y.Path = "z"
			w.Streams[0].Briefs = append(w.Streams[0].Briefs, &y)
		}, true},
		"one lost a flag":  {func(w *world) { w.Streams[0].Briefs[1].Gate = "" }, true},
		"one has new text": {func(w *world) { w.Streams[0].Briefs[1].Title = "New" }, false},
	} {
		w := newWorld()
		w.brief("1", guardedBrief)
		b := w.brief("1", guardedBrief)
		b.Path = "other.md"
		w = w.branch()
		c.do(w)
		if got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Rule == "gate-ambiguous" }); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// Pages that a job writes are not for a branch to edit; a register that nobody keeps has none.
func TestPagesThatAJobWrites(t *testing.T) {
	for file, want := range map[string]bool{"STATUS.md": true, "./STATUS.md": true, "docs/STATUS.md": false, "docs/streams/FINDINGS.md": true, "docs/streams/INTAKE.md": false} {
		w := newWorld()
		w.brief("1", nil)
		w = w.branch()
		w.Reg.Findings = []tree.Record{{ID: "F-1", Path: "docs/streams/findings/F-1.md"}}
		w.Reg.Intake = []tree.Record{{ID: "I-1", Path: "elsewhere/I-1.md"}}
		w.Changed = []string{file}
		if got := slices.ContainsFunc(Transitions(w.Tree), func(f tree.Finding) bool { return f.Rule == "gate-generated" }); got != want {
			t.Errorf("%s: %t", file, got)
		}
	}
}

func TestWhatTheConversionAnswers(t *testing.T) {
	good := fact.Event{Kind: fact.KNote, Basis: fact.Imported, Note: "Question 1\nAnswer: yes"}
	if !isAnswer(&good) {
		t.Error("an answer is none")
	}
	for _, do := range []func(e *fact.Event){
		func(e *fact.Event) { e.Kind = fact.KRun }, func(e *fact.Event) { e.Basis = fact.Recorded },
		func(e *fact.Event) { e.Note = "A " + e.Note }, func(e *fact.Event) { e.Note = "Question 1" },
	} {
		e := good
		if do(&e); isAnswer(&e) {
			t.Errorf("%+v", e)
		}
	}
}

// The check reads as the conversion left it, or whoever changed it since started from there.
func TestAConvertedCheckThatMovedOn(t *testing.T) {
	c := testCheck("1")
	ch := &fact.CheckChange{Check: "1", Old: "a", New: "b"}
	later := func(k fact.Kind, basis fact.Basis, check, old string) []fact.Event {
		return []fact.Event{{Kind: k, Basis: basis, Change: &fact.CheckChange{Check: check, Old: old, New: c.Hash()}}}
	}
	for name, x := range map[string]struct {
		events []fact.Event
		want   bool
	}{
		"changed, and nobody says so": {nil, false},
		"changed on record":           {later(fact.KCheckChange, fact.Recorded, "1", "b"), true},
		"from something else":         {later(fact.KCheckChange, fact.Recorded, "1", "c"), false},
		"another check":               {later(fact.KCheckChange, fact.Recorded, "2", "b"), false},
		"by the conversion itself":    {later(fact.KCheckChange, fact.Imported, "1", "b"), false},
		"a note":                      {later(fact.KNote, fact.Recorded, "1", "b"), false},
		"an empty one":                {[]fact.Event{{Kind: fact.KCheckChange, Basis: fact.Recorded}}, false},
	} {
		s := &subject{b: &tree.Brief{Checks: []fact.Check{c}, Events: x.events}}
		if s.stands(ch) != x.want {
			t.Errorf("%s: not %t", name, x.want)
		}
	}
	if s := (&subject{b: &tree.Brief{Checks: []fact.Check{c}}}); !s.stands(&fact.CheckChange{Check: "1", New: c.Hash()}) || s.stands(&fact.CheckChange{Check: "2", New: c.Hash()}) {
		t.Error("only the check itself reads so")
	}
}

// When a delivered brief was taken back, and by which record.
func TestTheLastTimeItWasTakenBack(t *testing.T) {
	type move struct{ from, to fact.Status }
	for name, c := range map[string]struct {
		moves []move
		want  int
	}{
		"never":                 {[]move{{"", fact.InProgress}, {"", fact.Implemented}}, -1},
		"to do":                 {[]move{{"", fact.Implemented}, {"", fact.Todo}}, 1},
		"in progress":           {[]move{{"", fact.Verified}, {"", fact.InProgress}}, 1},
		"and delivered again":   {[]move{{"", fact.Implemented}, {"", fact.Todo}, {"", fact.Implemented}}, -1},
		"before the work":       {[]move{{"", fact.InProgress}, {"", fact.Todo}}, -1},
		"it says where from":    {[]move{{fact.Implemented, fact.Todo}}, 0},
		"withdrawn":             {[]move{{"", fact.Implemented}, {"", fact.Withdrawn}}, -1},
		"blocked":               {[]move{{"", fact.Implemented}, {"", fact.Blocked}}, -1},
		"twice, the first time": {[]move{{"", fact.Implemented}, {"", fact.InProgress}, {"", fact.Todo}}, 1},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		for _, m := range c.moves {
			w.add(b, fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{From: m.from, To: m.to}}, writer)
		}
		w.add(b, fact.Event{Kind: fact.KNote, By: writer, Note: "x"}, writer)
		got := New(w.Tree).subject(b).setBack()
		if c.want < 0 && got != nil || c.want >= 0 && got != &b.Events[c.want] {
			t.Errorf("%s: %+v", name, got)
		}
		// In a change it is the base that says so.
		x := w.branch()
		x.add(x.ByID[b.ID], fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{From: fact.Implemented, To: fact.Todo}}, writer)
		if got := New(x.Tree).subject(x.ByID[b.ID]).setBack(); (got != nil) != (c.want >= 0) {
			t.Errorf("%s, in a change: %+v", name, got)
		}
	}
}

// A converted state counts what was merged until then, also on its own day when it has no hour.
func TestWhatAConvertedStateCounted(t *testing.T) {
	for name, c := range map[string]struct {
		at    fact.Status
		basis fact.Basis
		day   bool
		after time.Duration
		want  bool
	}{
		"merged before":       {fact.Implemented, fact.Imported, false, -time.Hour, true},
		"at that time":        {fact.Implemented, fact.Imported, false, 0, true},
		"after":               {fact.Implemented, fact.Imported, false, time.Hour, false},
		"on that day":         {fact.Implemented, fact.Imported, true, time.Hour, true},
		"the next day":        {fact.Implemented, fact.Imported, true, 25 * time.Hour, false},
		"a state on record":   {fact.Implemented, fact.Recorded, false, -time.Hour, false},
		"it was not finished": {fact.InProgress, fact.Imported, false, -time.Hour, false},
	} {
		s := &subject{state: fact.State{Status: c.at, Since: &fact.Event{At: t0, Basis: c.basis, DateOnly: c.day}}}
		if got := s.counted(merge{at: t0.Add(c.after)}); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
	if (&subject{}).counted(merge{at: t0}) {
		t.Error("no state was converted")
	}
}

func TestADeliveryListThatSaysNothing(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	for name, c := range map[string]struct {
		in, covers string
		part, bad  bool
	}{
		"all of it": {"#5", "full", false, false}, "a part": {repo + "#5", "partial", true, false}, "a part, in capitals": {repo + "#5", "Partial", true, false}, "neither": {"#5", "most", false, true},
		"it says nothing": {"#5", "", false, true}, "which one": {"5", "full", false, true}, "no number": {"#x", "full", false, true},
	} {
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": c.in, "covers": c.covers}}}
		s := New(w.Tree).subject(b)
		part, why := s.partials(b)
		if (why != nil) != c.bad || !c.bad && part[s.citeOf("", 5)] != c.part {
			t.Errorf("%s: %v %+v", name, part, why)
		}
	}
}

// The forge can change the answer about a brief only while nothing else stops it.
func TestWhenTheForgeMatters(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		want bool
	}{
		"it waits for its review": {func(w *world, b *tree.Brief) { w.pass(b); w.state(b, fact.Verified) }, true},
		"it was not run":          {func(*world, *tree.Brief) {}, false},
		"it failed":               {func(w *world, b *tree.Brief) { w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier) }, false},
		"it is done":              {func(w *world, b *tree.Brief) { w.pass(b); w.state(b, fact.Done) }, true},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.state(b, fact.Implemented)
		c.do(w, b)
		w.fold()
		if got := New(w.Tree).Hinges(b); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
		w = w.branch()
		if New(w.Tree).Hinges(w.ByID[b.ID]) {
			t.Errorf("%s: the change does not touch it", name)
		}
		w.ByID[b.ID].Title = "New"
		if !New(w.Tree).Hinges(w.ByID[b.ID]) {
			t.Errorf("%s: the change touches it", name)
		}
		if x := w.brief("2", nil); !New(w.Tree).Hinges(x) {
			t.Errorf("%s: it is new", name)
		}
	}
}

// The name of the run that proves it is written only with the step to verified.
func TestTheRunBehindAState(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.state(b, fact.Implemented)
	w.pass(b)
	run := b.Events[len(b.Events)-1].FileName()
	w.review(b, reviewer)
	events, _ := Flip(w.Tree, writer)
	seen := map[fact.Status]string{}
	for _, e := range events {
		if e.State != nil {
			seen[e.State.To] = e.State.Run
		}
	}
	if seen[fact.Verified] != run || seen[fact.Done] != "" || len(seen) != 2 {
		t.Errorf("%v, want %s", seen, run)
	}
}
