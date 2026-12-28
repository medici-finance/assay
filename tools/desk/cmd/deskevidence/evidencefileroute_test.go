package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// An outcome record handed to --evidence-file skips every gate --outcome-record runs, so the
// route refuses the whole records directory, however the path is spelled and whichever flag
// names it, before anything is minted.
//
// regression: #9565
func TestEvidenceFileRefusesRecords(t *testing.T) {
	const record = "docs/streams/verify-outcomes/example-stream/14-direct.json"
	// The recheck record #9285 made --outcome-record refuse: it names no repo or verifier.
	const incomplete = `{"ts":"2026-09-07T02:00:00Z","brief":"example-stream/14","outcome":"blocked",` +
		`"wake_schema":"verify-wake-v1","wake_condition":"explicit-recheck"}` + "\n"
	for name, tc := range map[string]struct {
		local string
		args  []string
	}{
		"incomplete-recheck": {record, []string{"--evidence-file", record}},
		"dry-run":            {record, []string{"--evidence-file", record, "--dry-run"}},
		"uncleaned-path":     {record, []string{"--evidence-file", "docs/streams/x/../verify-outcomes/./example-stream/14-direct.json"}},
		"other-depth":        {"docs/streams/verify-outcomes/14.json", []string{"--evidence-file", "docs/streams/verify-outcomes/14.json"}},
		"brief-path":         {"docs/streams/x/row.md", []string{"--evidence-file", "docs/streams/x/row.md", "--brief-path", record}},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			mint, minted := mintTokenFn, false
			mintTokenFn = func(repo string) (deskkit.RoleCredential, error) { minted = true; return mint(repo) }
			root := rootWithFile(t, tc.local, incomplete)
			code := run(append([]string{"example-org/tracker", "main", "--root", root}, tc.args...))
			if code != deskkit.ExitRefused || len(f.writes) != 0 || len(f.changes) != 0 {
				t.Fatalf("exit=%d writes=%+v changes=%+v: %s", code, f.writes, f.changes, errBuf)
			}
			if minted || len(f.hits) != 0 {
				t.Fatalf("a path-only refusal minted or read the forge: minted=%v hits=%v", minted, f.hits)
			}
			if !strings.Contains(errBuf.String(), "--outcome-record") {
				t.Fatalf("refusal does not name the route to use: %s", errBuf)
			}
		})
	}
}

// stalePlan is the brief as the run was admitted on it; newerPlan is what the branch holds now.
const (
	staleTarget = "docs/streams/x/brief-01-attested.md"
	stalePlan   = "# Brief\n\n## Verify\n| 1 | old command |"
	newerPlan   = "# Brief\n\n## Verify\n| 1 | corrected command |"
	staleRow    = "\n\n## Evidence\n| 1 | fixture | 0 | ok |\n"
)

// admitOnPlan makes admission return a receipt bound to staleTarget at plan.
func admitOnPlan(plan string) deskkit.VerifierReceipt {
	receipt := deskkit.VerifierReceipt{Issue: 77, Binding: deskkit.VerifierBinding{
		Repo: "example-org/tracker", Run: strings.Repeat("a", 64), Source: strings.Repeat("b", 40),
		Brief: staleTarget, PlanSHA256: planDigest(plan), Model: "gpt-6-astra", Tier: "strong"}}
	verifierEvidenceAdmissionFn = func(_, _, target string, _ deskkit.Forge) (deskkit.VerifierReceipt, error) {
		return receipt, receipt.CheckEvidenceTarget(target)
	}
	return receipt
}

// A run admitted on an older brief carries a local copy that matches its own receipt, so
// CheckEvidenceContent passes it; only the branch's copy shows the landing would undo an edit.
//
// regression: #9565
func TestStaleBriefWholeFileRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		branch string
		admit  bool // false: a receipt that binds no brief, where the receipt check is silent
		dryRun bool
	}{
		"plan-changed":         {newerPlan + "\n\n## Evidence\n", true, false},
		"dry-run":              {newerPlan + "\n\n## Evidence\n", true, true},
		"section-after":        {stalePlan + "\n\n## Evidence\n\n## Notes\nadded later\n", true, false},
		"receipt-has-no-brief": {newerPlan + "\n\n## Evidence\n", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			local := stalePlan + staleRow
			if tc.admit {
				if err := admitOnPlan(stalePlan).CheckEvidenceContent(staleTarget, []byte(local), nil); err != nil {
					t.Fatalf("fixture: the receipt check alone must pass: %v", err)
				}
			}
			f.setFile(staleTarget, tc.branch)
			args := []string{"example-org/tracker", "main", "--evidence-file", staleTarget, "--root", rootWithFile(t, staleTarget, local)}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			code := run(args)
			if code != deskkit.ExitRefused || len(f.writes) != 0 || len(f.changes) != 0 || f.files[staleTarget] != tc.branch {
				t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
			}
			if !strings.Contains(errBuf.String(), "outside ## Evidence") || !strings.Contains(errBuf.String(), "--brief-path") {
				t.Fatalf("refused for another reason: %s", errBuf)
			}
		})
	}
}

// The landings the two refusals must leave alone: a current brief whole, the same brief
// through --brief-path, a new brief, and an Evidence file that is neither brief nor record.
// Stream indexes (--row) and --outcome-record keep their own suites.
func TestEvidenceFileOrdinaryLandings(t *testing.T) {
	const other = "docs/streams/x/evidence-01.md"
	for name, tc := range map[string]struct{ target, branch, local string }{
		"current-brief":  {staleTarget, stalePlan + "\n\n## Evidence\n", stalePlan + staleRow},
		"new-brief":      {staleTarget, "", stalePlan + staleRow},
		"ordinary-file":  {other, "old text\n", "new text\n"},
		"new-ordinary":   {other, "", "new text\n"},
		"brief-fragment": {staleTarget, stalePlan + "\n\n## Evidence\n", "| 1 | fixture | 0 | ok |\n"},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			if tc.target == staleTarget {
				admitOnPlan(stalePlan)
			}
			if tc.branch != "" {
				f.setFile(tc.target, tc.branch)
			}
			args := []string{"example-org/tracker", "main", "--root"}
			if name == "brief-fragment" {
				args = append(args, rootWithFile(t, tc.target, tc.branch), "--brief-path", tc.target,
					"--evidence-file", writeRepoFile(t, "row.md", tc.local))
			} else {
				args = append(args, rootWithFile(t, tc.target, tc.local), "--evidence-file", tc.target)
			}
			if code := run(args); code != deskkit.ExitOK || len(f.writes) != 1 || f.writes[0].File != tc.target {
				t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
			}
			if !strings.Contains(f.files[tc.target], strings.TrimSpace(strings.TrimPrefix(tc.local, stalePlan))) {
				t.Fatalf("landed content lost the Evidence: %q", f.files[tc.target])
			}
		})
	}
}
