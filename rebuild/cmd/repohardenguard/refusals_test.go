package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestOpeningRefusesWhatItCannotName(t *testing.T) {
	_, _, err := openForge("noslash")
	if kit.ExitCodeOf(err) != kit.ExitUnverifiable || !strings.Contains(err.Error(), "repohardenguard: bad repo noslash") {
		t.Errorf("%v; want could-not-check for a bad repo", err)
	}
	_, err = auditorToken("o/r", " \n", nil)
	if kit.ExitCodeOf(err) != kit.ExitUnverifiable || !strings.Contains(err.Error(), "auditor token minted for o/r is empty") {
		t.Errorf("%v; want could-not-check for an empty token", err)
	}
	if tok, err := auditorToken("o/r", " x\n", nil); tok != "x" || err != nil {
		t.Errorf("%q, %v; want x", tok, err)
	}
}

func TestSummaryOfNothing(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	printRows(nil, nil, kit.ExitUnverifiable)
	os.Stdout = old
	w.Close()
	if out, _ := io.ReadAll(r); !strings.Contains(string(out), "summary: no rows (0 rows)\nRED: ") {
		t.Errorf("printed %q", out)
	}
}
