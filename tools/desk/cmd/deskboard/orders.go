package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// standingOrders reads the driver's standing orders. main() sets it; nil in tests.
var standingOrders func(tool string) *orders.List

const workerDesk = "worker-desk"

// applyOrders leaves out what an order holds, and puts first what the driver wants first.
func applyOrders(rep *dispatchReport) {
	if standingOrders == nil {
		return
	}
	list := standingOrders("deskboard")
	rep.Orders = list.Text(workerDesk)
	names := func(r dispatchRow) []string { return orders.Items(r.Repo, r.Brief) }
	rep.Rows = slices.DeleteFunc(rep.Rows, func(r dispatchRow) bool {
		err := list.Hold(workerDesk, names(r)...)
		if err != nil {
			rep.AdmissionHeld = append(rep.AdmissionHeld, dispatchAdmissionHeld{Repo: r.Repo, Brief: r.Brief, Reason: err.Error()})
		}
		return err != nil
	})
	slices.SortStableFunc(rep.Rows, func(a, b dispatchRow) int {
		return cmp.Compare(list.Rank(workerDesk, names(a)...), list.Rank(workerDesk, names(b)...))
	})
}

// cmdOrders shows the standing orders, all of them or those for one desk. With items to check it
// refuses (exit 5) when an order holds one of them, and exits 6 when that could not be checked.
func cmdOrders(desk string, check []string) (*Report, error) {
	if desk != "" {
		canonical, known := deskkit.CanonicalLoopName(desk)
		if !known {
			return nil, deskkit.Refused(fmt.Sprintf("deskboard orders: --desk %q is none of %s", desk, strings.Join(deskkit.KnownLoopNames(), ", ")))
		}
		desk = canonical
	}
	list := &orders.List{}
	if standingOrders != nil {
		list = standingOrders("deskboard")
	}
	if len(check) > 0 {
		if err := list.Hold(desk, check...); err != nil {
			return nil, err
		}
	}
	return &Report{value: list, unread: len(list.Stops) > 0, render: func(w io.Writer) {
		text := list.Text(desk)
		if text == "" {
			text = fmt.Sprintf("no standing order is in force (%d configured root(s) read)\n", len(list.Roots)-len(list.Absent))
		}
		_, _ = fmt.Fprint(w, text)
		for _, r := range list.Absent {
			_, _ = fmt.Fprintf(w, "NOT READ %s: this machine has no checkout of its main branch\n", r)
		}
	}}, nil
}
