package main

import (
	"strings"
	"testing"

	format "github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// useOrders gives the tool these standing orders; stops says why they could not be read.
func useOrders(t *testing.T, stops []string, os ...format.Order) {
	t.Helper()
	list := &orders.List{Stops: stops}
	for _, o := range os {
		o.Name, o.Why = o.Kind, "The repair comes first."
		list.Orders = append(list.Orders, orders.Order{Order: o, Repo: "example-org/orders", Waits: "the repair"})
	}
	standingOrders = func(string) *orders.List { return list }
	t.Cleanup(func() { standingOrders = nil })
}

func TestBootTellsTheOrders(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = happyStub(t, writeToken(t, home))
	useOrders(t, []string{"the forge is down"}, format.Order{Kind: format.Job, Text: "Sweep the porch.", For: format.Words{"the-desk"}},
		format.Order{Kind: format.Job, Text: "Not yours.", For: format.Words{"worker-desk"}})
	out := captureStdout(t, func() {
		if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitOK {
			t.Errorf("exit %d", rc)
		}
	})
	if !strings.Contains(out, "| Sweep the porch.") || !strings.Contains(out, "ORDERS UNREAD") || strings.Contains(out, "Not yours") {
		t.Errorf("%s", out)
	}
}
