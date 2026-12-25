package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// regression: #9420
//
// The row the runner could not lift: one command and two single-word mentions,
// with no `cmd:` marker. The lint must name it on its NOTICE surface, and must
// stay quiet on the same cell once the command is marked.
func TestLintNamesUnliftedRow(t *testing.T) {
	const cell = "`statusgen --lint --root .` (built from this repo's `statusgen/`, not an older `PATH` binary)"
	for _, c := range []struct {
		name, cell, lifted string
		flagged            bool
	}{
		{"unmarked", cell, "", true},
		{"marked", strings.Replace(cell, "`statusgen", "`cmd: statusgen", 1), "statusgen --lint --root .", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := briefdoc.VerifyCommand(c.cell); got != c.lifted {
				t.Fatalf("runner lift = %q, want %q", got, c.lifted)
			}
			notices := liftNotices(t, c.cell, "exit 0; no PROBLEM line naming this brief")
			var flagged bool
			for _, n := range notices {
				if strings.Contains(n, "Verify row 13 ["+ruleCmdMarkerAmbiguous+"]") {
					flagged = true
				}
			}
			if flagged != c.flagged {
				t.Errorf("%s notice printed = %v, want %v: %q", ruleCmdMarkerAmbiguous, flagged, c.flagged, notices)
			}
		})
	}
}

// liftNotices lints a one-row brief and returns the row NOTICEs.
func liftNotices(t *testing.T, cell, expect string) []string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	brief := "---\nbrief: demo/01\ntitle: Demo\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\n" +
		"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\n" +
		"authored: 2026-12-23 by fixture\nsources: [\"fixture\"]\n---\n\n# Demo\n\n## Verify\n" +
		verifyTable("| 13 | "+cell+" | "+expect+" |") +
		"\n## Evidence\n\n## Review\nGate: model.\n"
	if err := os.WriteFile(filepath.Join(dir, "brief-01-demo.md"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Stream{Name: "demo", Root: root, Dir: dir, Briefs: []Brief{{Num: "01", Status: "implemented"}}}
	return unfailableRowNotices([]*Stream{s})
}

// regression: #9420
//
// An empty Command cell beside a non-empty Expect cell is a row the runner
// keeps and cannot run. The lint must name it, and stay quiet on a normal row
// and on a row the runner drops because both cells are empty.
func TestLintNamesEmptyCommand(t *testing.T) {
	for _, c := range []struct {
		name, cell, expect string
		flagged            bool
	}{
		{"empty", "", "exit 0", true},
		{"blank", "   ", "exit 0", true},
		{"normal", "`go test ./...`", "exit 0", false},
		{"both empty", "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := briefVerifyRows(verifyTable("| 13 | " + c.cell + " | " + c.expect + " |"))
			if refused := len(rows) == 1 && rows[0].Command == ""; refused != c.flagged {
				t.Fatalf("runner keeps a row with no command = %v, want %v: %+v", refused, c.flagged, rows)
			}
			notices := liftNotices(t, c.cell, c.expect)
			var flagged bool
			for _, n := range notices {
				if strings.Contains(n, "Verify row 13 ["+ruleCmdMarkerAmbiguous+"] has an empty Command cell") {
					flagged = true
				}
			}
			if flagged != c.flagged {
				t.Errorf("empty-cell notice printed = %v, want %v: %q", flagged, c.flagged, notices)
			}
		})
	}
}

// regression: class #9420
//
// Every shape of cell the runner lifts nothing from, on a row it keeps, must
// draw at least one row NOTICE, whichever rule names it.
func TestLintNamesEveryEmptyLift(t *testing.T) {
	for _, c := range []struct{ name, cell string }{
		{"empty", ""},
		{"two commands", "`go test ./...` then `go vet ./...`"},
		{"hidden markup", "go test ./... <!-- details -->"},
		{"empty span", "``"},
		{"unhonoured marker", "see <b>x</b> `cmd: go test ./...`"},
		{"cut at a pipe", "`ls | wc -l`"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := briefVerifyRows(verifyTable("| 13 | " + c.cell + " | exit 0 |"))
			if len(rows) != 1 || rows[0].Command != "" {
				t.Fatalf("fixture is not a kept row with no command: %+v", rows)
			}
			notices := liftNotices(t, c.cell, "exit 0")
			for _, n := range notices {
				if strings.Contains(n, "Verify row 13 [") {
					return
				}
			}
			t.Errorf("runner lifts nothing and lint names no row: %q", notices)
		})
	}
}
