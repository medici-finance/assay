package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// standingOrders reads the driver's standing orders. main() sets it; nil in tests.
var standingOrders func(tool string) *orders.List

var kitDesk = map[string]string{"worker": "worker-desk", "reviewer": "review-desk", "verifier": "verify-desk"}

// namesOf spells the work of a dispatch as an order would. A key can have a part before its brief or issue
// and one after it, as in repo--stream--NN--rr2, so every place is looked at. That can only hold more.
func namesOf(repo string, o dispatchOpts) []string {
	names := orders.Items(repo, briefIDFromItem(o.item))
	if _, id, ok := streamBriefID(o.brief); ok {
		names = append(names, orders.Items(repo, id)...)
	}
	key := o.item[strings.LastIndex(o.item, ":")+1:]
	parts := strings.Split(strings.ReplaceAll(strings.Trim(key, "/ "), "/", "--"), "--")
	for i, p := range parts {
		names = append(names, orders.Items(repo, p)...)
		if i > 0 {
			names = append(names, orders.Items(repo, parts[i-1]+"/"+p)...)
		}
	}
	return names
}

// orderForge is the forge that heldPull reads the pull request from. Tests replace it.
var orderForge = func(repo deskkit.ForgeRepo, kit string) (deskkit.Forge, error) {
	f, _, err := deskkit.ResolveForge(repo, stampRoleForKit(kit))
	return f, err
}

func heldPull(list *orders.List, o dispatchOpts, desk, repo string) ([]string, error) {
	fr, err := forgeRepoOf(repo)
	if err != nil {
		return nil, deskkit.Unverifiable(err.Error(), err)
	}
	return list.HoldPull(desk, fr, o.pr, func() (deskkit.Forge, error) { return orderForge(fr, o.kit) })
}

// orderAdmit refuses, before the claim, work that an order holds, and any work while the orders cannot
// be read. A dry run reads no forge, so it says nothing about them.
func orderAdmit(o dispatchOpts, plan dispatchPlan) error {
	if standingOrders == nil || o.dryRun {
		return nil
	}
	// The brief belongs to the repository that tracks it, the pull request to the one it lands in.
	tracking := plan.claimNamespace()
	if plan.dl.trackingRepo != "" {
		tracking = plan.dl.trackingRepo
	}
	names := namesOf(tracking, o)
	if o.pr > 0 {
		names = append(names, orders.Items(plan.repo, "", strconv.Itoa(o.pr))...)
	}
	role, _ := kitRole(o.kit)
	list := standingOrders(toolName)
	_, _ = fmt.Fprint(os.Stderr, list.NotRead())
	err := list.Start(kitDesk[role], []string{tracking, plan.repo}, names...)
	if err == nil && o.pr > 0 {
		// What the pull request says it is about can be held, too. A mere mention only gets a line here.
		var about []string
		about, err = heldPull(list, o, kitDesk[role], plan.repo)
		for _, why := range about {
			_, _ = fmt.Fprintf(os.Stderr, "ORDERS %s#%d: %s\n", plan.repo, o.pr, why)
		}
	}
	if err != nil {
		e := deskkit.Refused(fmt.Sprintf("step %s: %v Nothing was claimed and no worktree was created.", stepClaimAcquire, err))
		e.Code = deskkit.ExitCodeOf(err)
		return e
	}
	return nil
}
