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
	list := &orders.List{Stops: stops, Roots: []deskkit.RootConfig{{Repo: "example-org/app"}, {Repo: "example-org/web"}, {Repo: "example-org/tracker"}}}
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

// A row without a name that an order could use is held when the orders of its repository are not read.
func TestUnnamedRowOfAnUnreadRepository(t *testing.T) {
	useOrders(t, nil)
	rep := &dispatchReport{Rows: []dispatchRow{{Repo: "example-org/web", Brief: "sweep"}, {Repo: "example-org/other", Brief: "sweep"}}}
	if applyOrders(rep); len(rep.Rows) != 1 || rep.Rows[0].Repo != "example-org/web" || len(rep.AdmissionHeld) != 1 {
		t.Errorf("rows %+v, held %+v", rep.Rows, rep.AdmissionHeld)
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
		{"--check example-org/other:release", "is no configured root", deskkit.ExitUnverifiable},
		{"--check example-org/web:release --check example-org/other#1", "is no configured root", deskkit.ExitUnverifiable},
		{"--check nonsense", "no item", deskkit.ExitUnverifiable},
	} {
		var out, errs bytes.Buffer
		code := run(append([]string{"orders"}, strings.Fields(tc.args)...), &out, &errs)
		if code != tc.code || !strings.Contains(out.String()+errs.String(), tc.says) {
			t.Errorf("orders %s: exit %d, want %d and %q\n%s%s", tc.args, code, tc.code, tc.says, &out, &errs)
		}
	}
	standingOrders = func(string) *orders.List {
		return &orders.List{Roots: []deskkit.RootConfig{{Repo: "example-org/app"}, {Repo: "example-org/web"}, {Repo: "example-org/console"}}, Absent: []string{"example-org/console"}}
	}
	var none, out bytes.Buffer
	if code := run([]string{"orders"}, &none, &none); code != 0 || !strings.Contains(none.String(), "no standing order is in force (2 configured root(s) read)\nORDERS NOT READ example-org/console") {
		t.Errorf("exit %d\n%s", code, &none)
	}
	if code := run([]string{"orders", "--check", "example-org/console#1"}, &out, &out); code != deskkit.ExitUnverifiable {
		t.Errorf("an item of a repository that is not here: exit %d\n%s", code, &out)
	}
	out.Reset()
	useOrders(t, []string{"the forge is down"})
	if code := run([]string{"orders"}, &out, &out); code != deskkit.ExitUnverifiable || !strings.Contains(out.String(), "ORDERS UNREAD") {
		t.Errorf("exit %d\n%s", code, &out)
	}
}

// A limit lowers the lanes and their ceiling, so that no advice goes above it. Unread orders blind the row.
func TestThroughputFollowsALimit(t *testing.T) {
	throughputFixture(t)
	before := stage(t, runThroughput(t), "verify")
	useOrders(t, nil, format.Order{Kind: format.Limit, AtOnce: 1, For: format.Words{"verify-desk"}})
	rep := runThroughput(t)
	if s := stage(t, rep, "verify"); s.Slots != 1 || s.MaxSlots != 1 || !strings.HasPrefix(s.SlotsSource, "order:") || s.BoundBy != s.SlotsSource || s.Blind != before.Blind {
		t.Errorf("%+v", s)
	}
	if s := stage(t, rep, "dispatch"); s.Slots < 2 {
		t.Errorf("a limit for another desk counts: %+v", s)
	}
	useOrders(t, []string{"the forge is down"})
	if s := stage(t, runThroughput(t), "verify"); !strings.Contains(s.Blind, "ORDERS UNREAD") {
		t.Errorf("%+v", s)
	}
}

// The whole verb follows the orders, not only the function above.
func TestDispatchFollowsTheOrders(t *testing.T) {
	installFakeGH(t)
	installCountingStatusgen(t)
	fiveRoots(t, nil)
	useOrders(t, []string{"the forge is down"})
	rep, err := cmdDispatch(Header{AsOf: "2026-01-01T00:00:00Z"}, "dispatch", "")
	if err != nil {
		t.Fatal(err)
	}
	if v := rep.value.(dispatchReport); len(v.Rows) != 0 || len(v.AdmissionHeld) == 0 || v.Shown != 0 {
		t.Errorf("rows %v, held %v", v.Rows, v.AdmissionHeld)
	}
	if text := reportBytes(t, rep); !strings.Contains(text, "ORDERS UNREAD") {
		t.Errorf("%s", text)
	}
}
