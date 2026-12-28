package board

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// some is a gate that is satisfied but for a person's yes on the briefs it names.
type some struct {
	says
	ids []fact.ID
}

func (s some) YesFinishes(b *tree.Brief) bool { return slices.Contains(s.ids, b.ID) }
func (some) Later(*tree.Brief) []string       { return nil }

func (s some) AskedElsewhere(*tree.Brief) string               { return "" }
func (s some) Answers(*tree.Brief) []cards.Answer              { return nil }
func (s some) OpenActions(*tree.Brief) []tree.OpenAction       { return nil }
func (s some) Design(*tree.Brief) (d *cards.Design, open bool) { return nil, false }

// disagree is the briefs that wait for a person's yes on the board, and those with a card due.
func disagree(b *Board, judge cards.Judge) (board, due []string) {
	for _, w := range b.Waiting {
		if w.Bucket == HumanGate {
			board = append(board, string(w.ID))
		}
	}
	for _, c := range cards.Plan(b.t, cards.Acceptance, "", judge) {
		due = append(due, cards.About(c.Body))
	}
	slices.Sort(board)
	slices.Sort(due)
	return board, due
}

// TestBoardAndCardsAgree: a brief waits for a person's yes on the board exactly when its card is due.
func TestBoardAndCardsAgree(t *testing.T) {
	human := func(b *tree.Brief) { b.Gate, b.InTable, b.Name = "human", true, "x:"+string(b.ID) }
	ci := checks(fact.Check{ID: "1", Class: "ci", Run: "a"})
	parked := stream("b", "P1", brief("b/01", fact.Implemented, 1, human, ci), brief("b/02", fact.Verified, 1, human, ci))
	parked.Status = "parked"
	x := world(stream("a", "P1", brief("a/01", fact.Implemented, 1, human, ci, ran(1, fact.Pass, nil)), brief("a/02", fact.Implemented, 1, human, ci),
		brief("a/03", fact.Verified, 1, human, ci, onHold), brief("a/04", fact.Implemented, 1, human, ci, ran(1, fact.Fail, nil)),
		brief("a/05", fact.Implemented, 1, human, ci, ran(1, fact.Held, &fact.Blocker{Kind: "human-action", Ref: "#1"}))), parked)
	x.Git, x.Config = &tree.Git{}, &tree.Config{}
	all := slices.Collect(func(yield func(fact.ID) bool) {
		for id := range x.ByID {
			if !yield(id) {
				return
			}
		}
	})
	for n := range len(all) + 1 {
		judge := some{ids: all[:n]}
		b := Build(x, Options{})
		b.Waiting = nil
		b.wait(judge)
		if board, due := disagree(b, judge); len(due) != n || !slices.Equal(board, due) {
			t.Errorf("the board says %v, the cards %v", board, due)
		}
	}
	// ASSAY_TEST_BOARDS names repositories to compare with the real gate.
	for _, root := range filepath.SplitList(os.Getenv("ASSAY_TEST_BOARDS")) {
		x, err := tree.Load(context.Background(), tree.Options{Root: root, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		board, due := disagree(Build(x, Options{}), gate.New(x))
		t.Logf("%s: %s", root, strings.Join(board, " "))
		if len(due) == 0 || !slices.Equal(board, due) {
			t.Errorf("%s: the board says %v, the cards %v", root, board, due)
		}
	}
}
