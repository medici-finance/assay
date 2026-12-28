package main

import (
	"fmt"
	"path/filepath"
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

// An order stops a dispatch before the claim, by brief, pull request and issue, for its own desk only.
// Orders that cannot be read stop every one.
func TestOrdersStopADispatch(t *testing.T) {
	hold := func(item string, desks ...string) []format.Order {
		return []format.Order{{Kind: format.Hold, Items: format.Words{item}, For: desks}}
	}
	brief := []string{"example-stream--07", "--brief", "b.md"}
	for name, tc := range map[string]struct {
		args   []string
		orders []format.Order
		stops  []string
		code   int
	}{
		"its brief":         {args: brief, orders: hold(allowedRepo + ":example-stream/07"), code: deskkit.ExitRefused},
		"its stream":        {args: brief, orders: hold(allowedRepo+":example-stream/*", "worker-desk"), code: deskkit.ExitRefused},
		"its issue":         {args: []string{"issue-12"}, orders: hold(allowedRepo + "#12"), code: deskkit.ExitRefused},
		"its pull request":  {args: []string{"pr-5", "--kit", "review", "--pr", "5", "--model", "example-model-1", "--tier", "strong"}, orders: hold(allowedRepo+"#5", "review-desk"), code: deskkit.ExitRefused},
		"unread":            {args: brief, stops: []string{"the forge is down"}, code: deskkit.ExitUnverifiable},
		"another brief":     {args: brief, orders: hold(allowedRepo + ":example-stream/08")},
		"another desk":      {args: brief, orders: hold(allowedRepo+":example-stream/07", "verify-desk")},
		"unread, a dry run": {args: append([]string{"--dry-run"}, brief...), stops: []string{"the forge is down"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			plantScripts(t, root)
			plantBrief(t, root, "brief: example-stream/07\ngate: model\n")
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			useOrders(t, tc.stops, tc.orders...)
			err := cmdDispatch(append(tc.args, "--root", root, "--repo", allowedRepo, "--prompt-file", filepath.Join(t.TempDir(), "p.md")))
			if got := deskkit.ExitCodeOf(err); got != tc.code {
				t.Fatalf("exit %d (%v), want %d", got, err, tc.code)
			}
			if claimed := strings.Contains(fmt.Sprint(s.calls), "acquire"); claimed != (tc.code == 0 && tc.stops == nil) {
				t.Errorf("claimed: %v\n%v", claimed, s.calls)
			}
			if tc.code != 0 && !strings.Contains(err.Error(), "Nothing was claimed") {
				t.Errorf("it says %v", err)
			}
		})
	}
}
