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
	list := &orders.List{Stops: stops, Roots: []deskkit.RootConfig{{Repo: "example-org/app"}}}
	for _, o := range os {
		o.Name, o.Why = o.Kind, "The repair comes first."
		list.Orders = append(list.Orders, orders.Order{Order: o, Repo: "example-org/orders", Waits: "the repair"})
	}
	standingOrders = func(string) *orders.List { return list }
	t.Cleanup(func() { standingOrders = nil })
}

func TestVerifyPlanFollowsTheOrders(t *testing.T) {
	const repo = "example-org/app"
	root := t.TempDir()
	writeFixtureStream(t, root, "sample", briefTable("01", "02", "03"), map[string]string{
		"01": briefBody("no", "model", ""), "02": briefBody("no", "human", ""), "03": briefBody("no", "model", "")})
	plan := func() (*planDoc, string) {
		p, err := buildPlan(&VerifyLoop{Root: root, RootRepo: repo, TargetSHA: "deadbeef"}, planOpts{root: root, sha: "deadbeef"})
		if err != nil {
			t.Fatal(err)
		}
		return p, captureStdout(t, func() { renderPlanText(p) })
	}
	useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{repo + ":sample/01", repo + ":sample/02"}, For: format.Words{"verify-desk"}},
		format.Order{Kind: format.Limit, AtOnce: 1, For: format.Words{"verify-desk"}})
	p, text := plan()
	if p.Counts.Dispatchable != 1 || p.Counts.ForEvidence != 0 || p.Counts.Bucketed != 2 || strings.Contains(text, "=== DISPATCH sample/01") {
		t.Errorf("counts %+v\n%s", p.Counts, text)
	}
	if !strings.Contains(text, "The repair comes first") || !strings.Contains(text, "no more than 1 at once") {
		t.Errorf("the reason or the limit is missing:\n%s", text)
	}
	useOrders(t, nil, format.Order{Kind: format.First, Items: format.Words{repo + ":sample/03"}, For: format.Words{"verify-desk"}})
	if p, _ := plan(); p.Items[0].ID != "sample/03" {
		t.Errorf("first is %s", p.Items[0].ID)
	}
	useOrders(t, []string{"the forge is down"})
	if p, text := plan(); p.Counts.Dispatchable+p.Counts.ForEvidence != 0 || p.Counts.CouldNotCheck != 3 || !strings.Contains(text, "ORDERS UNREAD") {
		t.Errorf("counts %+v\n%s", p.Counts, text)
	}
	// a brief whose repository is unknown has no name, and one of another repository could be held there
	useOrders(t, nil)
	for of, free := range map[string]int{repo: 3, "": 0, "example-org/web": 0} {
		p, err := buildPlan(&VerifyLoop{Root: root, RootRepo: of, TargetSHA: "deadbeef"}, planOpts{root: root, sha: "deadbeef"})
		if err != nil || p.Counts.Dispatchable+p.Counts.ForEvidence != free {
			t.Errorf("%q: %v, counts %+v", of, err, p.Counts)
		}
	}
}
