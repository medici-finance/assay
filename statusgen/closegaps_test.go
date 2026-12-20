package main

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The verify planner's sign-off routing and the close gate share one witness
// predicate (closeWitnessGaps, witnessgate.go). A human-gated or irreversible
// PASS that the close gate would refuse is Evidence work for the verify desk,
// never a driver sign-off ask; with every witness present it still goes to the
// driver.

// regression: #9453
func TestCloseGapsRouteEvidence(t *testing.T) {
	_, rows := flowQueueRows(t, flowQueueRoot)
	by := map[string]flowQueueRow{}
	for _, r := range rows {
		by[r.Brief] = r
	}
	for _, c := range []struct{ brief, path string }{
		{"flowq/11", "docs/streams/flowq/brief-11-human-gate-unwitnessed.md"},
		{"flowq/12", "docs/streams/flowq/brief-12-irreversible-no-base.md"},
	} {
		r := by[c.brief]
		if r.QueueClass != queueClassEvidence || r.QueueOwner != ownerVerifyDesk {
			t.Errorf("%s: class/owner = %q/%q, want %q/%q", c.brief, r.QueueClass, r.QueueOwner, queueClassEvidence, ownerVerifyDesk)
		}
		for _, want := range []string{"statusgen verifyrun --fail-first --brief " + c.path, "#1"} {
			if !strings.Contains(r.QueueNextAct, want) {
				t.Errorf("%s: next act %q does not name %q", c.brief, r.QueueNextAct, want)
			}
		}
	}
	// Witnesses present (flowq/01: execution witness; flowq/10: plus a red
	// Base cell on its risk-bearing row): still the driver's sign-off.
	for _, b := range []string{"flowq/01", "flowq/10"} {
		if r := by[b]; r.QueueClass != queueClassHuman || r.QueueOwner != ownerDriver {
			t.Errorf("%s: class/owner = %q/%q, want %q/%q", b, r.QueueClass, r.QueueOwner, queueClassHuman, ownerDriver)
		}
	}
}

// regression: #9453
func TestCloseGapsMatchLint(t *testing.T) {
	withBase(t, true)
	withAncestry(t, func(string, string, string) (bool, string) { return true, "" })
	red := failFirstCell("bbbbbbbbbbbb", baseRed, 1, "aaaaaaaaaaaa")
	verify := "| # | Command | Expect |\n|---|---------|--------|\n" +
		"| 1 | `grep -q new flag.txt` | exit 0 (live check) |\n" +
		"| 2 | `test -f flag.txt` | exit 0 |\n"
	one := func(base string) string {
		return witnessTable([]witness{{ID: "1", Command: "grep -q new flag.txt", State: statePass, Exit: 0,
			OutHash: "0123456789ab", Date: "2026-10-08", Runner: "human:fixture", Tree: "aaaaaaaaaaaa", Base: base}})
	}
	cases := []struct {
		name, risk, evidence string
		want                 []string
	}{
		{"no witness at all", "no", "**VERIFY: PASS**", []string{"1", "2"}},
		{"witnessed, no Base", "no", ffTable("", ""), []string{"1"}},
		{"witnessed, red Base", "no", ffTable(red, ""), nil},
		{"brief-wide risk", "yes", ffTable(red, ""), []string{"2"}},
		{"row 2 unwitnessed", "no", one(red), []string{"2"}},
	}
	rowRe := regexp.MustCompile(`row\(s\) ((?:#\d+(?:, )?)+)|row #(\d+) (?:has no fail-first|: its latest witness records)`)
	for _, c := range cases {
		root := t.TempDir()
		streams := ffStreamBrief(t, root, ffBriefRaw(c.risk, verify, c.evidence))
		art, ok := loadBriefArtifacts(streams[0], "01")
		if !ok {
			t.Fatalf("%s: brief not found", c.name)
		}
		plan, refusal := protectedAcceptance(art.Verify, art.Evidence, art.Path)
		if refusal != "" {
			t.Fatalf("%s: %s", c.name, refusal)
		}
		// The close gate's own findings for this brief, as it closes.
		lint, _ := failFirstClosureChecks(root, "ff/brief-01", "verified", art, plan)
		if len(briefVerifyRows(art.Verify)) > 0 {
			if miss := unwitnessedRows(art); len(miss) > 0 {
				lint = append(lint, "row(s) #"+strings.Join(miss, ", #"))
			}
		}
		set := map[string]bool{}
		for _, p := range lint {
			for _, m := range rowRe.FindAllStringSubmatch(p, -1) {
				for _, id := range strings.Split(m[1]+m[2], ",") {
					if id = strings.TrimPrefix(strings.TrimSpace(id), "#"); id != "" {
						set[id] = true
					}
				}
			}
		}
		var fromLint []string
		for id := range set {
			fromLint = append(fromLint, id)
		}
		sort.Strings(fromLint)
		got := closeWitnessGaps(art)
		if strings.Join(got, ",") != strings.Join(c.want, ",") || strings.Join(fromLint, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: planner gaps %v, close-gate rows %v, want %v", c.name, got, fromLint, c.want)
		}
	}
}
