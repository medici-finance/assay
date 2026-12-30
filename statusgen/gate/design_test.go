package gate

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const designPath = "docs/streams/decisions/DR-a.md"

// unruled is a delivered brief whose design no person ruled on. The text is that of its design
// record, or of the brief itself when it cites none.
func unruled(cites bool, hs ...tree.Hold) (w *world, b *tree.Brief, text *string) {
	w, b, _ = closable(hs...)
	w.Forge.Issues[7].Comments, text = tree.Read[tree.Comment](), new(string)
	*text = "---\nbrief: x/01\n---\n# Do it\n\n## Task\n\nOne reader.\n\n## Evidence\n\nnone\n"
	path := b.Path
	if cites {
		b.Design, b.Authored, path = "DR-a", t0, designPath
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: path, Fields: map[string]any{"title": "One reader reads all."}}}
	}
	w.ReadBy(func(p string) ([]byte, error) {
		switch p {
		case path:
			return []byte(*text), nil
		case b.Path:
			return []byte("---\nbrief: x/01\n---\n# Do it\n"), nil
		}
		return nil, fs.ErrNotExist
	})
	return w, b, text
}

func TestTheDesignIsAskedOnTheCard(t *testing.T) {
	for name, cites := range map[string]bool{"a record": true, "the brief alone": false} {
		t.Run(name, func(t *testing.T) {
			w, b, _ := unruled(cites, remarks()...)
			for _, forge := range []*tree.Forge{nil, w.Forge} { // the job that lists the cards reads none
				x := *w.Tree
				if x.Forge = forge; !New(&x).YesFinishes(b) {
					t.Fatal(New(&x).BeforeYes(b))
				}
			}
			card := w.card(b)
			for _, want := range []string{"**Answer the design question in a comment first", "Do you approve the design this was built on?", "The work was built before", "\n  Read it: [" + map[bool]string{true: designPath, false: b.Path}[cites], "\nyes design\n"} {
				if !strings.Contains(card.Body, want) {
					t.Errorf("the card lacks %q:\n%s", want, card.Body)
				}
			}
			if strings.Contains(card.Body, "It decides: ") != cites {
				t.Errorf("the card says what the design decides only when a record says it:\n%s", card.Body)
			}
			if open, _ := New(w.Tree).Questions(b); len(open) != 1 || open[0].ID != designID {
				t.Errorf("open: %v", open)
			}
			w.close(card, ada)
			refused(t, w, b.ID, fact.Done, noAnswer)
			refused(t, w, b.ID, fact.Verified, noAnswer)
			w.comment(card, ada, "yes design")
			allowed(t, w, b.ID, fact.Done)
			events, _ := Flip(w.Tree, writer)
			x := w.branch()
			for _, e := range events {
				x.add(x.ByID[b.ID], e, writer)
			}
			clean(t, x)
			if x.ByID[b.ID].State.Status != fact.Done {
				t.Errorf("the brief did not finish: %v", events)
			}
		})
	}
}

// The answer is about one text, and the design needs the approval as well as the work.
func TestTheDesignAnswerIsBound(t *testing.T) {
	for name, c := range map[string]struct {
		after func(w *world, b *tree.Brief, card *tree.Issue, text *string)
		code  string
	}{
		"nothing happens": {func(*world, *tree.Brief, *tree.Issue, *string) {}, ""},
		"the text changes": {func(_ *world, _ *tree.Brief, _ *tree.Issue, text *string) {
			*text = strings.Replace(*text, "One reader", "Two readers", 1)
		}, "card-outdated"},
		"an answer on the issue": {func(w *world, b *tree.Brief, _ *tree.Issue, _ *string) { w.say(b, ada, "approve x/01 design") }, ""},
		"a no on the issue":      {func(w *world, b *tree.Brief, _ *tree.Issue, _ *string) { w.say(b, ada, "hold x/01 design") }, "approval-refused"},
		"it is sent back": {func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) {
			w.comment(card, ada, "send back design: too wide")
		}, sentBack},
		"software takes it back": {func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) {
			w.comment(card, builder, "send back design")
		}, ""},
	} {
		for _, cites := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				w, b, text := unruled(cites)
				card := w.card(b)
				w.comment(card, ada, "yes design")
				refused(t, w, b.ID, fact.Done, "needs-human")
				w.close(card, ada)
				allowed(t, w, b.ID, fact.Done)
				c.after(w, b, card, text)
				if c.code == "" && (!cites || name != "an answer on the issue") {
					allowed(t, w, b.ID, fact.Done)
				} else if c.code != "" {
					refused(t, w, b.ID, fact.Done, c.code)
				}
			})
		}
	}
}

func TestSentBackDesignIsAnAgentsAct(t *testing.T) {
	w, b, _ := unruled(true)
	card := w.card(b)
	w.comment(card, ada, "send back design: say who reads")
	if open, back := New(w.Tree).Questions(b); len(open) != 0 || len(back) != 1 || back[0].ID != designID {
		t.Errorf("open %v, back %v", open, back)
	}
	refused(t, w, b.ID, fact.Verified, sentBack)
	w.comment(card, ada, "yes design")
	w.close(card, ada)
	allowed(t, w, b.ID, fact.Done)
}

// An answer given on the decision issue is enough, and then no card asks for it.
func TestTheDesignIsNotAskedTwice(t *testing.T) {
	w, b, _ := unruled(false)
	asked := w.card(b)
	w.say(b, ada, "approve x/01 design")
	if card := w.card(b); strings.Contains(card.Body, "yes design") {
		t.Error("the card asks for what was answered")
	} else {
		delete(w.Forge.Issues, card.Number)
	}
	w.close(asked, ada) // the card that asked still stands
	allowed(t, w, b.ID, fact.Done)
}

// Who answers, where, and what else the answer could be made to stand for.
func TestTheDesignAnswerCannotBeBorrowed(t *testing.T) {
	yes := func(w *world, card *tree.Issue) { w.comment(card, ada, "yes design"); w.close(card, ada) }
	for name, do := range map[string]func(w *world, b *tree.Brief, card *tree.Issue, text *string) *world{
		"a stranger answers": func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) *world {
			w.comment(card, fact.Actor{Login: "ada-login", UID: 99, Kind: "human"}, "yes design")
			w.close(card, ada)
			return w
		},
		"software answers": func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) *world {
			w.comment(card, builder, "yes design")
			w.close(card, ada)
			return w
		},
		"it is edited": func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) *world {
			yes(w, card)
			c := first(card.Comments)
			c.Edited, c.EditedAt = true, c.At.Add(time.Second)
			return w
		},
		"it has a condition": func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) *world {
			w.comment(card, ada, "yes design if it stays small")
			w.close(card, ada)
			return w
		},
		"it is on the decision issue": func(w *world, b *tree.Brief, card *tree.Issue, _ *string) *world {
			w.say(b, ada, "yes design")
			w.close(card, ada)
			return w
		},
		"it is on the card of another brief": func(w *world, _ *tree.Brief, card *tree.Issue, _ *string) *world {
			other := *card
			other.Number, other.Comments = 900, tree.Read[tree.Comment]()
			other.Body = strings.ReplaceAll(card.Body, "x/01", "x/02")
			w.Forge.Issues[900] = &other
			w.comment(&other, ada, "yes design")
			w.close(card, ada)
			return w
		},
		"another record is cited": func(w *world, b *tree.Brief, card *tree.Issue, _ *string) *world {
			yes(w, card)
			w.Reg.Decisions = append(w.Reg.Decisions, tree.Record{ID: "DR-b", Path: b.Path, Fields: map[string]any{"title": "Two."}})
			b.Design = "DR-b"
			return w
		},
		"no record is cited any more": func(w *world, b *tree.Brief, card *tree.Issue, _ *string) *world {
			yes(w, card)
			b.Design = ""
			return w
		},
		"the change that finishes it rewrites the record": func(w *world, _ *tree.Brief, card *tree.Issue, text *string) *world {
			yes(w, card)
			x, old := w.branch(), *text
			read := func(s string) func(string) ([]byte, error) {
				return func(p string) ([]byte, error) {
					if p == designPath {
						return []byte(s), nil
					}
					return []byte("---\nbrief: x/01\n---\n# Do it\n"), nil
				}
			}
			x.Base.ReadBy(read(old))
			x.ReadBy(read(strings.Replace(old, "One reader", "Everybody", 1)))
			return x
		},
		"the no came before, on the issue": func(w *world, b *tree.Brief, card *tree.Issue, _ *string) *world {
			w.say(b, ada, "hold x/01 design")
			yes(w, card)
			return w
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, text := unruled(true)
			card := w.card(b)
			w = do(w, b, card, text)
			for _, to := range []fact.Status{fact.Verified, fact.Done} {
				if v := Decide(w.Tree, b.ID, to); v.Result == fact.Pass {
					t.Errorf("it is %s", to)
				}
			}
		})
	}
}

// The card is for work that is on the board as built already. It opens no way around the approval
// that has to come first.
func TestTheCardIsNoWayToStart(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.DecisionIssue = 7 })
	w.Forge.Issues[7] = &tree.Issue{Number: 7, Body: "<!-- decision-gate: x/1 -->", Comments: tree.Read[tree.Comment]()}
	w.ReadBy(func(string) ([]byte, error) { return []byte("---\nbrief: x/1\n---\n# Do it\n"), nil })
	w.merge(b, builder)
	for _, to := range []fact.Status{fact.Implemented, fact.Verified, fact.Done} {
		refused(t, w, b.ID, to, "needs-ruling")
	}
	if events, _ := Reconcile(w.Tree, writer); slices.ContainsFunc(events, func(e fact.Event) bool { return e.Kind == fact.KState }) {
		t.Errorf("the job moves it: %+v", events)
	}
	if New(w.Tree).YesFinishes(b) || len(cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree))) != 0 {
		t.Error("a card is raised for work that may not have started")
	}
	x := w.branch()
	x.push(builder, "app/main.go")
	x.carry(x.ByID["x/1"], builder)
	stopped(t, x, "needs-ruling")
}

// What an agent must mend comes first, and before the work is built the question has its own place.
func TestTheDesignIsNotAskedYet(t *testing.T) {
	for name, do := range map[string]func(*world, *tree.Brief){
		"no record is cited": func(_ *world, b *tree.Brief) { b.Design = "" },
		"the record is gone": func(w *world, _ *tree.Brief) { w.Reg.Decisions = nil },
		"the link is wrong":  func(_ *world, b *tree.Brief) { b.Ruling = "see the minutes" },
		"a person said no":   func(w *world, b *tree.Brief) { w.say(b, ada, "reject x/01") },
		"or half a yes":      func(w *world, b *tree.Brief) { w.say(b, ada, "Approve x/01 design, never on a Monday") },
		"not built":          func(w *world, b *tree.Brief) { b.State.Status = fact.InProgress; b.Events = nil },
	} {
		w, b, _ := unruled(true)
		do(w, b)
		g := New(w.Tree)
		if _, open := g.Design(b); open || g.YesFinishes(b) {
			t.Errorf("%s: the design is asked on a card", name)
		}
	}
}

// send back <check> hands the work back as it does for a question.
func TestSendBackACheck(t *testing.T) {
	for _, label := range []string{"human", "model"} {
		w, b, _ := closable()
		b.Gate, b.Risk = label, fact.Risk{Customer: label == "human"}
		b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "does it read well?"})
		w.fold()
		card := w.card(b)
		w.comment(card, ada, "send back 2: the second part is not clear")
		if open, back := New(w.Tree).Questions(b); len(open) != 0 || len(back) != 1 || back[0].ID != "2" {
			t.Errorf("%s: open %v, back %v", label, open, back)
		}
		refused(t, w, b.ID, fact.Verified, sentBack)
		for _, r := range Decide(w.Tree, b.ID, fact.Done).Reasons {
			if r.Code == sentBack && r.Owner != "implementer" {
				t.Errorf("the next act is for %s", r.Owner)
			}
		}
		w.close(card, ada)
		refused(t, w, b.ID, fact.Done, sentBack)
		w.comment(card, ada, "yes 2")
		allowed(t, w, b.ID, fact.Done)
	}
}

var _ cards.Judge = (*Gate)(nil)
