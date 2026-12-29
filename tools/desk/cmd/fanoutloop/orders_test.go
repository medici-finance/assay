package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	format "github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// useOrders gives the tool these standing orders; stops says why they could not be read.
func useOrders(t *testing.T, stops []string, os ...format.Order) {
	t.Helper()
	list := &orders.List{Stops: stops, Roots: []deskkit.RootConfig{{Repo: "example-org/app"}}}
	for _, o := range os {
		o.Name, o.Why = o.Kind, "The repair comes first."
		list.Orders = append(list.Orders, orders.Order{Order: o, Repo: "example-org/orders", Waits: "the repair"})
	}
	standingOrders = func(string) *orders.List { return list }
	t.Cleanup(func() { standingOrders = nil })
}

func TestPlanFollowsTheOrders(t *testing.T) {
	setupDeskHome(t)
	const repo = "example-org/app"
	plan := func(orphans ...OrphanPR) string {
		row := func(num string) BoardRow {
			return BoardRow{Stream: "alpha", Num: num, Status: "todo", BriefPath: "docs/streams/alpha/brief-" + num + "-x.md"}
		}
		f := &FanoutLoop{Root: t.TempDir(), TargetSHA: "deadbeef", Orders: standingOrders(""), ordersRepo: repo,
			Board:             func() ([]BoardRow, error) { return []BoardRow{row("01"), row("02"), row("03")}, nil },
			Rework:            func() ([]BoardRow, error) { return nil, nil },
			Orphans:           func() ([]OrphanPR, error) { return orphans, nil },
			RepairObligations: func() ([]deskkit.RepairObligation, error) { return nil, nil },
			InFlight:          func() ([]loopengine.Item, error) { return nil, nil },
			Emit:              io.Discard}
		var out bytes.Buffer
		if err := renderPlan(f, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{repo + ":alpha/01", repo + "#7"}},
		format.Order{Kind: format.First, Items: format.Words{repo + ":alpha/03"}, For: format.Words{workerDesk}},
		format.Order{Kind: format.Job, Text: "Sweep the porch.", For: format.Words{workerDesk}})
	s := plan(OrphanPR{Repo: repo, Number: 7, ID: openResumeID(7)}, OrphanPR{Repo: repo, Number: 8, ID: openResumeID(8)})
	if strings.Contains(s, "=== DISPATCH alpha/01") || strings.Contains(s, "=== DISPATCH resume:pr-7") || strings.Count(s, "ORDER HOLD alpha/01: ") != 1 {
		t.Errorf("held work is offered, or nobody says why:\n%s", s)
	}
	third, second := strings.Index(s, "=== DISPATCH alpha/03"), strings.Index(s, "=== DISPATCH alpha/02")
	if third < 0 || second < third || !strings.Contains(s, "=== DISPATCH resume:pr-8") || !strings.Contains(s, "| Sweep the porch.") {
		t.Errorf("the order of work or the job is missing:\n%s", s)
	}
	resumed := OrphanPR{Repo: repo, Number: 8, ID: openResumeID(8)}
	for n, capped := range map[int]string{3: "fresh capped at 1 by reservation; order:example-org/orders:docs/orders/limit.yaml", 1: "fresh capped at 0 by", 99: "fresh capped at 6 by reservation)"} {
		useOrders(t, nil, format.Order{Kind: format.Limit, AtOnce: n, For: format.Words{workerDesk}})
		if s := plan(resumed); !strings.Contains(s, capped) {
			t.Errorf("limit %d:\n%s", n, s)
		}
	}
	useOrders(t, []string{"the forge is down"})
	if s := plan(); strings.Contains(s, "=== DISPATCH") || !strings.Contains(s, "ORDERS UNREAD") {
		t.Errorf("work is offered though the orders are unread:\n%s", s)
	}
}

// Work without a name, of a repository that is not read here, could be held there.
func TestUnnamedWorkOfAnUnreadRepository(t *testing.T) {
	useOrders(t, nil)
	for repo, want := range map[string]int{"example-org/app": 1, "example-org/web": 0, "": 0} {
		f := &FanoutLoop{Orders: standingOrders(""), ordersRepo: repo}
		if kept, held := f.followOrders([]loopengine.Item{{ID: "sweep"}}); len(kept) != want {
			t.Errorf("%q: kept %v, held %v", repo, kept, held)
		}
	}
	// the repository that the work lands in, and the one of the board
	for board, lands := range map[string]string{"example-org/app": "example-org/web", "example-org/web": "example-org/app"} {
		f := &FanoutLoop{Orders: standingOrders(""), ordersRepo: board}
		if kept, _ := f.followOrders([]loopengine.Item{{ID: "sweep", Payload: map[string]string{"repo": lands}}}); len(kept) != 0 {
			t.Errorf("board %s, lands in %s: kept %v", board, lands, kept)
		}
	}
}

// A brief whose open pull request is taken up again is still the brief that an order names.
func TestResumedBriefIsHeld(t *testing.T) {
	useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{"example-org/app:alpha/01"}})
	f := &FanoutLoop{Orders: standingOrders(""), ordersRepo: "example-org/app"}
	kept, held := f.followOrders([]loopengine.Item{openResumeItem(BoardRow{Stream: "alpha", Num: "01"}, 9)})
	if len(kept) != 0 || len(held) != 1 {
		t.Errorf("kept %v, held %v", kept, held)
	}
}
