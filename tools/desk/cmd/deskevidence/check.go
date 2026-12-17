package main

// check.go — `deskevidence check <record-file>` (#8548).
//
// A verifier writes an outcome record by hand, and the landing refused its schema defects one at
// a time, after admission and often after its Evidence had landed. This runs the landing's
// record-only rules where the record is written: no token, forge, admission or write. It calls
// the landing's own functions and states no rule of its own, so it is neither stricter nor
// looser. A pass is not a landing verdict, and the output says what was not checked.

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const checkUsage = `deskevidence check <record-file>

Runs on one verify-outcome record the gates the --outcome-record landing applies to the record's
own bytes: JSON and keys, brief, ts, outcome, the run's join keys, attempts, row_results and row
counts, and, for a verify-fail or blocked record, blocker_kind, blocker_ref and the wake receipt.
It reads that file only: no token, forge, admission or write. It names the first refusal, as the
landing would.

A pass is not a landing verdict: admission, forge reads, Evidence binding and board closure run
only at landing.

Exit: 0 passed · 3 disabled · 5 refused · 6 unreadable.`

const checkNotChecked = "not checked (the landing still does): admission and verifier_tier against it, prs " +
	"and blocker_ref on the forge, receipt inputs, the Evidence commit and board closure, the " +
	"--flip-verified and --outcome-only rules, redaction, size and outbound scans"

func runCheck(args []string, out io.Writer) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return deskkit.Refused("refused: usage: deskevidence check <record-file>")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return deskkit.Unverifiable("cannot read the outcome record "+args[0], err)
	}
	shape, err := checkRecordShape(raw, false)
	if err != nil {
		return err
	}
	// The landing applies these to a non-pass record only once it has derived or accepted its
	// receipt (deriveOutcomeReceipt, then checkCompleteRecord). The derivation fills the
	// receipt fields; what the record itself must supply is judged here.
	if r := shape.submitted; r.IsFailedOrBlocked() {
		if r.Schema == deskkit.SchemaWakeV1 {
			if err := deskkit.CheckSuppliedReceipt(r); err != nil {
				return err
			}
		} else {
			if err := deskkit.CheckNonPassBlocker(r); err != nil {
				return err
			}
			if err := deskkit.CheckWakeV1RunFields(shape.join); err != nil {
				return err
			}
		}
	}
	// The verifier writes the record before its Evidence commit exists, so an absent sha is
	// reported as owed. A sha that is present is held to the landing's rule.
	sha := shape.submitted.SHA
	if sha != "" {
		if err := checkEvidenceSHA(sha); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(out, "deskevidence check: %s: the record-only gates passed. This is not a landing verdict.\n", args[0])
	if sha == "" {
		_, _ = fmt.Fprintln(out, "owed: sha is absent; the landing refuses a record without its full commit SHA "+
			"(the Evidence commit, or under --outcome-only the admitted observation commit)")
	}
	_, _ = fmt.Fprintln(out, checkNotChecked)
	return nil
}
