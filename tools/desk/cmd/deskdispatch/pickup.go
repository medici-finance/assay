package main

// pickup.go — what is checked before the claim: every consumer receipt that admits the brief is
// derived again against main, and an OpenShell observation may only add a refusal.

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// pickupMaxReceipt bounds a file read from main before the claim.
const pickupMaxReceipt = 16 << 20

// pickupAdmit is the assessment before the claim. gate is o carrying the plan's brief key.
func pickupAdmit(o, gate dispatchOpts) ([]receiptHandoff, error) {
	if strings.TrimSpace(o.contextSnapshot) != "" || strings.TrimSpace(o.contextReceipt) != "" {
		return nil, refusePickup("context receipts are no longer made or checked. Dispatch without --context-snapshot and " +
			"--context-receipt; the worker reads the brief and what its sources name")
	}
	receipts, err := receiptPickupAdmit(gate)
	if err != nil {
		return nil, err
	}
	if err := openShellPickupAdmit(gate); err != nil {
		return nil, err
	}
	return receipts, nil
}

func readPickupFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, pickupMaxReceipt+1))
	if err != nil {
		return nil, err
	}
	if len(b) > pickupMaxReceipt {
		return nil, fmt.Errorf("larger than %d bytes", pickupMaxReceipt)
	}
	return b, nil
}

func refusePickup(why string) error {
	return deskkit.Refused(fmt.Sprintf("step %s: %s. Nothing was claimed and no worktree was created.", stepClaimAcquire, why))
}
