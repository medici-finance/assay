package main

import (
	"bytes"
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

func TestOrdersOnTheBoard(t *testing.T) {
	report := func() *dispatchReport { // the repository of the fixture is asked for, not assumed
		return admissionReport(t.TempDir(), "01", "02", "03")
	}
	repo := report().Rows[0].Repo
	useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{repo + ":s/01"}},
		format.Order{Kind: format.First, Items: format.Words{repo + ":s/03"}, For: format.Words{workerDesk}},
		format.Order{Kind: format.Hold, Items: format.Words{repo + ":s/02"}, For: format.Words{"verify-desk"}})
	rep := report()
	applyOrders(rep)
	if got := rowBriefs(rep); got != "s/03,s/02" || len(rep.AdmissionHeld) != 1 || !strings.Contains(rep.AdmissionHeld[0].Reason, "The repair comes first") {
		t.Errorf("rows %s, held %+v", got, rep.AdmissionHeld)
	}
	if !strings.Contains(rep.Orders, "ORDER FIRST") || strings.Contains(rep.Orders, "s/02") {
		t.Errorf("what the desk is told:\n%s", rep.Orders)
	}
	useOrders(t, []string{"the forge is down"})
	rep = report()
	if applyOrders(rep); len(rep.Rows) != 0 || len(rep.AdmissionHeld) != 3 {
		t.Errorf("unread orders left %s", rowBriefs(rep))
	}
}

func TestOrdersVerb(t *testing.T) {
	guard := boardGuard
	boardGuard = func() error { return nil }
	t.Cleanup(func() { boardGuard = guard })
	useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{"example-org/app:release"}},
		format.Order{Kind: format.Limit, AtOnce: 1, For: format.Words{"verify-desk"}})
	for _, tc := range []struct {
		args, says string
		code       int
	}{
		{"", "ORDER HOLD example-org/orders:docs/orders/hold.yaml: example-org/app:release", 0},
		{"--desk verify-desk", "no more than 1 at once", 0},
		{"--json", `"kind": "limit"`, 0},
		{"--desk nobody", "is none of", deskkit.ExitRefused},
		{"--check example-org/app:release", "The repair comes first", deskkit.ExitRefused},
		{"--check example-org/web:release", "ORDER HOLD", 0},
		{"--check example-org/web:release --check example-org/app:release", "The repair comes first", deskkit.ExitRefused},
		{"--check nonsense", "no item", deskkit.ExitUnverifiable},
	} {
		var out, errs bytes.Buffer
		code := run(append([]string{"orders"}, strings.Fields(tc.args)...), &out, &errs)
		if code != tc.code || !strings.Contains(out.String()+errs.String(), tc.says) {
			t.Errorf("orders %s: exit %d, want %d and %q\n%s%s", tc.args, code, tc.code, tc.says, &out, &errs)
		}
	}
	useOrders(t, []string{"the forge is down"})
	var out bytes.Buffer
	if code := run([]string{"orders"}, &out, &out); code != deskkit.ExitUnverifiable || !strings.Contains(out.String(), "ORDERS UNREAD") {
		t.Errorf("exit %d\n%s", code, &out)
	}
}
