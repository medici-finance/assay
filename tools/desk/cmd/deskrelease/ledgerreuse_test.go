package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The read under the lock parses what was written since the read before it, here nothing.
func TestLedgerIsParsedOncePerCut(t *testing.T) {
	h := newHarness(t)
	const rows = 40
	for range rows {
		if err := deskkit.Log(deskkit.Entry{Tool: "deskwt", Verb: "seed", Result: deskkit.ResultOK}); err != nil {
			t.Fatal(err)
		}
	}
	before := deskkit.LedgerRowsParsed()
	if code := run([]string{"cut", goodTag}); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, h.combined())
	}
	if got := deskkit.LedgerRowsParsed() - before; got != rows {
		t.Errorf("%d rows parsed for a ledger of %d, want each once", got, rows)
	}
}

// A ledger that cannot be read is reported before anything is asked of the forge, wherever in it
// the bad line is.
func TestUnreadableLedgerLogsInNowhere(t *testing.T) {
	h := newHarness(t)
	dir, err := deskDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	body := "{damaged\n" + `{"ts":"` + old + `","tool":"deskwt","verb":"x","result":"ok"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "audit.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"cut", goodTag}); code != deskkit.ExitUnverifiable {
		t.Fatalf("exit = %d, want %d: %s", code, deskkit.ExitUnverifiable, h.combined())
	}
	if len(h.gh.calls()) != 0 || len(h.tok.all()) != 0 {
		t.Fatalf("requests %v, logins %v, want none", h.gh.calls(), h.tok.all())
	}
}
