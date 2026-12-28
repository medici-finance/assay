package main

import (
	"fmt"
	"strconv"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// standingOrders reads the driver's standing orders. main() sets it; nil in tests.
var standingOrders func(tool string) *orders.List

var kitDesk = map[string]string{"worker": "worker-desk", "reviewer": "review-desk", "verifier": "verify-desk"}

// orderAdmit refuses, before the claim, work that an order holds, and any work while the orders cannot
// be read. A dry run reads no forge, so it says nothing about them.
func orderAdmit(o dispatchOpts, plan dispatchPlan) error {
	if standingOrders == nil || o.dryRun {
		return nil
	}
	key := briefIDFromItem(o.item)
	if _, id, ok := streamBriefID(o.brief); ok {
		key = id
	}
	if n, ok := issueNumFromItem(o.item); ok {
		key = "issue-" + strconv.Itoa(n)
	}
	// The brief belongs to the repository that tracks it, the pull request to the one it lands in.
	tracking := plan.claimNamespace()
	if plan.dl.trackingRepo != "" {
		tracking = plan.dl.trackingRepo
	}
	names := orders.Items(tracking, key)
	if o.pr > 0 {
		names = append(names, orders.Items(plan.repo, "", strconv.Itoa(o.pr))...)
	}
	role, _ := kitRole(o.kit)
	if err := standingOrders(toolName).Hold(kitDesk[role], names...); err != nil {
		e := deskkit.Refused(fmt.Sprintf("step %s: %v Nothing was claimed and no worktree was created.", stepClaimAcquire, err))
		e.Code = deskkit.ExitCodeOf(err)
		return e
	}
	return nil
}
