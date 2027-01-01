package main

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// admissionPreview asks deskkit.EvaluateAdmission, the evaluator deskdispatch enforces, what it
// would answer now for a fresh item and for a repair, and names the waiting repair. It reads the
// gate's own inputs and holds nothing back: the gate stays the one place that refuses.
func (f *FanoutLoop) admissionPreview() string {
	on, policy := deskkit.RepairAdmissionEnabled()
	gate := "gate off, nothing is refused"
	if on {
		gate = "gate on"
	}
	head := fmt.Sprintf("admission preview (%s, %s): ", policy, gate)
	unread := func(what string, err error) string {
		return fmt.Sprintf("%scould-not-check: %s: %s\n", head, what, loopengine.PlanField(err.Error()))
	}

	read := f.RepairObligations
	if read == nil {
		read = func() ([]deskkit.RepairObligation, error) { return deskkit.AdmissionObligations(f.Root) }
	}
	obligs, err := read()
	if err != nil {
		return unread("waiting repairs", err)
	}
	n, waiting := deskkit.RunnableRepairs(obligs, f.clock(), repairLeaseTTL)
	if n == 0 {
		return head + "no repair is waiting, so no slot is kept for one\n"
	}
	waiting = loopengine.PlanField(waiting)
	head += fmt.Sprintf("%d waiting, first %s: ", n, waiting)

	width, _, err := deskkit.ResolvedWidth(workerDesk)
	if err != nil {
		return unread("width", err)
	}
	reserve, _, err := deskkit.ResolvedReserve(workerDesk)
	if err != nil {
		return unread("reservation", err)
	}
	if f.Orders != nil {
		width, _, _ = f.Orders.Width(workerDesk, width)
	}
	if f.Occupancy == nil {
		return unread("live claims", fmt.Errorf("this build reads none"))
	}
	occupied, err := f.Occupancy(cmp.Or(f.issueBoardRepo, f.ordersRepo))
	if err != nil {
		return unread("live claims", err)
	}

	var b strings.Builder
	b.WriteString(strings.TrimSuffix(head, ": ") + "\n")
	for _, class := range []deskkit.AdmissionClass{deskkit.AdmissionFresh, deskkit.AdmissionRework} {
		verdict, reason := deskkit.EvaluateAdmission(deskkit.AdmissionInputs{
			Class:          class,
			Width:          width,
			Reserve:        reserve,
			Occupancy:      occupied,
			RunnableDemand: map[string]int{string(deskkit.AdmissionRework): n},
			WaitingItem:    waiting,
		})
		word := "ADMIT"
		if verdict == deskkit.AdmissionHold {
			word = "HOLD"
		}
		fmt.Fprintf(&b, "  %s: %s: %s\n", class, word, reason)
	}
	return b.String()
}

// planOccupancy is cmdPlan's live claim count, read from the checkout at root. main() sets it; nil
// in tests.
var planOccupancy func(root, repo string) (int, error)

const occupancyTimeout = 60 * time.Second

// liveOccupancy counts repo's live dispatch claims the way the admission gate does: from the claim
// tool's own listing, read with this session's role credential. A partial listing is an error.
func liveOccupancy(root, repo string) (int, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return 0, fmt.Errorf("the board's repo did not resolve to owner/name (%q): pass --repo", repo)
	}
	role, _, err := deskkit.SessionTokenRole("fanoutloop")
	if err != nil {
		return 0, err
	}
	cred, err := deskkit.ResolveRoleCredential(role, deskkit.ForgeRepo{Owner: owner, Name: name}, "")
	if err != nil {
		return 0, err
	}
	// It is handed a credential, so it comes from this tool's own folder.
	bin, err := deskkit.OwnProgram("deskclaim-ref")
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), occupancyTimeout)
	defer cancel()
	r := deskkit.Run(deskkit.ToolCall{Dir: root, Name: bin,
		Args:  []string{"list", "--repo", repo, "--token-file", cred.Path},
		Start: func(_ string, args ...string) *exec.Cmd { return exec.CommandContext(ctx, bin, args...) }})
	if r.Failed() {
		return 0, r.Fail(deskkit.ExitUnverifiable, "cannot list dispatch claims in %s", repo)
	}
	return deskkit.CountLiveClaims(r.Stdout, deskkit.AdmissionLeaseKey(repo, workerDesk)), nil
}
