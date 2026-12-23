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
			root := t.TempDir()
			dir := filepath.Join(root, "docs", "streams", "demo")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			brief := "---\nbrief: demo/01\ntitle: Demo\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\n" +
				"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\n" +
				"authored: 2026-12-23 by fixture\nsources: [\"fixture\"]\n---\n\n# Demo\n\n## Verify\n" +
				verifyTable("| 13 | "+c.cell+" | exit 0; no PROBLEM line naming this brief |") +
				"\n## Evidence\n\n## Review\nGate: model.\n"
			if err := os.WriteFile(filepath.Join(dir, "brief-01-demo.md"), []byte(brief), 0o644); err != nil {
				t.Fatal(err)
			}
			s := &Stream{Name: "demo", Root: root, Dir: dir, Briefs: []Brief{{Num: "01", Status: "implemented"}}}
			notices := unfailableRowNotices([]*Stream{s})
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
