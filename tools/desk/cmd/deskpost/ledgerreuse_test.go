package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func appendToLedger(t *testing.T, text string) {
	t.Helper()
	dir, err := deskDir()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "audit.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// The read under the lock parses what was written since the read before it, here nothing.
func TestLedgerIsParsedOncePerAttempt(t *testing.T) {
	f, errBuf := setupFake(t)
	f.status = greenStatus()
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	const rows = 40
	for range rows {
		if err := deskkit.Log(deskkit.Entry{Tool: "deskwt", Verb: "seed", Result: deskkit.ResultOK}); err != nil {
			t.Fatal(err)
		}
	}
	before := deskkit.LedgerRowsParsed()
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, errBuf)
	}
	if got := deskkit.LedgerRowsParsed() - before; got != rows {
		t.Errorf("%d rows parsed for a ledger of %d, want each once", got, rows)
	}
}

// A line that is damaged after preparation read the ledger stops the write, as it does when it was
// there from the start.
func TestLedgerDamagedDuringPreparationStopsTheWrite(t *testing.T) {
	f, _ := setupFake(t)
	old := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	code, errText := queueRun(t, f, readyArgs(exampleRepo), func() {
		// A row older than every meter's window follows the bad line, so the budget check, which
		// reads from the end, does not reach it.
		appendToLedger(t, "{damaged\n"+`{"ts":"`+old+`","tool":"deskwt","verb":"x","result":"ok"}`+"\n")
	})
	if code != deskkit.ExitUnverifiable || f.flips != 0 {
		t.Fatalf("exit = %d, flips = %d, want %d and none: %s", code, f.flips, deskkit.ExitUnverifiable, errText)
	}
}
