package main

import (
	"strings"
	"testing"
)

// checkverifiedheld_test.go: `brief --check-verified` runs the run reader's
// held layer on every selected closure, whether or not verifyflip's selector
// credits a run. The class is a reader that applies the layer only when a run
// is credited, so each Evidence below credits none for a different reason.

const (
	// cvNote is a results table beside the witness table, with one row for
	// Verify row 1.
	cvNoteHead = "\n\n| # | Result |\n|---|--------|\n"
	cvHeld     = cvNoteHead + "| 1 | could-not-check |"
	cvClean    = cvNoteHead + "| 1 | pass |"
	// cvLoose is a PASS verdict in an older wording, which credits no run.
	cvLoose = "\n\nVERIFY: PASS"
)

// regression: #6767
func TestCheckVerifiedHeldLayer(t *testing.T) {
	rows := witnessTableFor(vfRow1, vfRow2)
	strict := "\n\n" + vfPass
	for _, c := range []struct {
		name, evidence string
		credited, held bool
	}{
		{"credited run", rows + cvHeld + strict, true, true},
		{"older verdict wording", rows + cvHeld + cvLoose, false, true},
		{"no verdict", rows + cvHeld, false, true},
		{"rows only in an earlier run", rows + cvHeld + strict + "\n\nRecorded again." + strict, false, true},
		{"credited clean run", rows + cvClean + strict, true, false},
		{"clean older wording", rows + cvClean + cvLoose, false, false},
		{"clean, no verdict", rows + cvClean, false, false},
		{"superseded by a full later run", rows + cvHeld + "\n\n**VERIFY: BLOCKED**\n\n" + rows + cvLoose, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := flipLatestPass(c.evidence); (err == nil) != c.credited {
				t.Fatalf("fixture: run credited = %v, want %v (%v)", err == nil, c.credited, err)
			}
			code, diag := shCheckVerified(t, c.evidence, vfStamp)
			if !c.held {
				if code != briefInfoExitOK {
					t.Fatalf("check-verified exit = %d on a clean record: %s", code, diag)
				}
				return
			}
			if code != briefInfoExitInvalid || !strings.Contains(diag, `row "1"`) || !strings.Contains(diag, "could-not-check") {
				t.Fatalf("check-verified exit = %d, want %d naming the held row: %s", code, briefInfoExitInvalid, diag)
			}
			// verifyflip and the reconcile fold never pass the same record.
			vfRefuses(t, shOpts(c.evidence), "refusing")
		})
	}
}
