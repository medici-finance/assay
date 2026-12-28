package main

import (
	"strings"
	"testing"

	format "github.com/medici-finance/assay/statusgen/orders"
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

func TestWidthFollowsALimit(t *testing.T) {
	rosterSetup(t)
	width := func() string {
		return captureStdout(t, func() {
			if err := cmdWidth([]string{"--role", "verify-desk"}); err != nil {
				t.Fatal(err)
			}
		})
	}
	before := width()
	useOrders(t, nil, format.Order{Kind: format.Limit, AtOnce: 1, For: format.Words{"verify-desk"}})
	if s := width(); !strings.HasPrefix(s, "width=1 ") || !strings.Contains(s, "source=order:example-org/orders:docs/orders/limit.yaml") {
		t.Errorf("%s", s)
	}
	useOrders(t, nil, format.Order{Kind: format.Limit, AtOnce: 999, For: format.Words{"verify-desk"}},
		format.Order{Kind: format.Limit, AtOnce: 1, For: format.Words{"worker-desk"}})
	if s := width(); s != before {
		t.Errorf("a limit raised a width, or one for another desk counts: %s, before %s", s, before)
	}
}
