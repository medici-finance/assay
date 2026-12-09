package main

import (
	"errors"
	"testing"

	"github.com/medici-finance/assay/statusgen/consumerreceipt"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// regression: graph-execution/45 — `statusgen receipt` exits 0 only when the receipt
// reached its reader: an outcome whose write failed is could-not-check (exit 2).
func TestPrintReceiptOutcomeWriteFailure(t *testing.T) {
	o := consumerreceipt.Outcome{Receipt: &consumerreceipt.Receipt{}}
	for _, jsonOut := range []bool{false, true} {
		if got := printReceiptOutcome(failingWriter{}, o, jsonOut); got != 2 {
			t.Errorf("json=%v: a receipt whose write failed exited %d, want 2", jsonOut, got)
		}
	}
}
