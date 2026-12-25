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
		// Admission reads a backslash as a separator, so this route must too.
		"backslash-path": {record, []string{"--evidence-file", `docs\streams\verify-outcomes\example-stream\14-direct.json`}},
		// And it keeps refusing what it refused when a backslash is only a file-name byte.
		"backslash-dots": {record, []string{"--evidence-file", `docs/streams/verify-outcomes/x\..\..\14.json`}},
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

// oddBrief is a bound brief whose file name isBriefFile does not recognise.
const oddBrief = "docs/streams/x/attested.md"

// admitOnPlan makes admission return a receipt bound to staleTarget at plan.
func admitOnPlan(plan string) deskkit.VerifierReceipt { return admitBrief(staleTarget, plan) }

// admitBrief makes admission return a receipt bound to brief at plan.
func admitBrief(brief, plan string) deskkit.VerifierReceipt {
	receipt := deskkit.VerifierReceipt{Issue: 77, Binding: deskkit.VerifierBinding{
		Repo: "example-org/tracker", Run: strings.Repeat("a", 64), Source: strings.Repeat("b", 40),
		Brief: brief, PlanSHA256: planDigest(plan), Model: "gpt-6-astra", Tier: "strong"}}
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
		target string
	}{
		"plan-changed":         {newerPlan + "\n\n## Evidence\n", true, false, staleTarget},
		"dry-run":              {newerPlan + "\n\n## Evidence\n", true, true, staleTarget},
		"section-after":        {stalePlan + "\n\n## Evidence\n\n## Notes\nadded later\n", true, false, staleTarget},
		"receipt-has-no-brief": {newerPlan + "\n\n## Evidence\n", false, false, staleTarget},
		"unrecognised-name":    {newerPlan + "\n\n## Evidence\n", true, false, oddBrief},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			local := stalePlan + staleRow
			if tc.admit {
				if err := admitBrief(tc.target, stalePlan).CheckEvidenceContent(tc.target, []byte(local), nil); err != nil {
					t.Fatalf("fixture: the receipt check alone must pass: %v", err)
				}
			}
			f.setFile(tc.target, tc.branch)
			args := []string{"example-org/tracker", "main", "--evidence-file", tc.target, "--root", rootWithFile(t, tc.target, local)}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			code := run(args)
			if code != deskkit.ExitRefused || len(f.writes) != 0 || len(f.changes) != 0 || f.files[tc.target] != tc.branch {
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

// evidenceOf is the admitted brief with rows under ## Evidence, one per line.
func evidenceOf(rows ...string) string {
	return stalePlan + "\n\n## Evidence\n" + strings.Join(rows, "\n") + "\n"
}

const (
	rowOne   = "| 1 | fixture | 0 | ok |"
	rowTwo   = "| 2 | landed later | 0 | ok |"
	rowThree = "| 3 | this run | 0 | ok |"
)

// The local copy matches the branch everywhere outside ## Evidence, so only the section
// itself shows that writing the whole file would remove a row the branch gained. The first
// case holds as many rows as the branch, so comparing counts alone would pass it.
//
// regression: #9677
func TestWholeFileKeepsRows(t *testing.T) {
	both := evidenceOf(rowOne, rowTwo)
	for name, tc := range map[string]struct {
		target, branch, local string
		args                  []string
	}{
		"equal-row-count":   {staleTarget, both, evidenceOf(rowOne, rowThree), nil},
		"append-only-flag":  {staleTarget, both, evidenceOf(rowOne, rowThree), []string{"--append-only"}},
		"dry-run":           {staleTarget, both, evidenceOf(rowOne, rowThree), []string{"--dry-run"}},
		"fewer-rows":        {staleTarget, both, evidenceOf(rowOne), nil},
		"row-edited":        {staleTarget, both, evidenceOf(rowOne, "| 2 | landed later | 1 | no |"), nil},
		"one-of-two-twins":  {staleTarget, evidenceOf(rowOne, rowOne), evidenceOf(rowOne, rowThree), nil},
		"prose-line":        {staleTarget, evidenceOf(rowOne, "- RISK-VALUE: none"), evidenceOf(rowOne, rowThree), nil},
		"unrecognised-name": {oddBrief, both, evidenceOf(rowOne, rowThree), nil},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			admitBrief(tc.target, stalePlan)
			f.setFile(tc.target, tc.branch)
			args := []string{"example-org/tracker", "main", "--evidence-file", tc.target,
				"--root", rootWithFile(t, tc.target, tc.local)}
			code := run(append(args, tc.args...))
			if code != deskkit.ExitRefused || len(f.writes) != 0 || len(f.changes) != 0 || f.files[tc.target] != tc.branch {
				t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
			}
			for _, want := range []string{"under ## Evidence", "--brief-path", "--allow-shrink"} {
				if !strings.Contains(errBuf.String(), want) {
					t.Fatalf("refusal does not say %q: %s", want, errBuf)
				}
			}
		})
	}
}

// A landing that keeps every line still lands, and --allow-shrink is the way past for a
// removal that is meant.
//
// regression: #9677
func TestWholeFileEvidenceLands(t *testing.T) {
	for name, tc := range map[string]struct {
		branch, local string
		args          []string
	}{
		"only-adds":    {evidenceOf(rowOne), evidenceOf(rowOne, rowTwo), nil},
		"blank-lines":  {evidenceOf(rowOne, "", rowTwo), evidenceOf(rowOne, rowTwo, rowThree), nil},
		"allow-shrink": {evidenceOf(rowOne, rowTwo), evidenceOf(rowOne), []string{"--allow-shrink"}},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			admitOnPlan(stalePlan)
			f.setFile(staleTarget, tc.branch)
			args := []string{"example-org/tracker", "main", "--evidence-file", staleTarget,
				"--root", rootWithFile(t, staleTarget, tc.local)}
			if code := run(append(args, tc.args...)); code != deskkit.ExitOK || len(f.writes) != 1 {
				t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
			}
		})
	}
}

// A branch copy the forge did not show whole is nothing to compare against, so a whole-file
// landing over it writes nothing.
func TestWholeFileUnreadRefuses(t *testing.T) {
	for _, target := range []string{staleTarget, "docs/streams/x/README.md"} {
		f, errBuf := setupFake(t)
		admitOnPlan(stalePlan)
		branch := evidenceOf(rowOne, rowTwo)
		f.setFile(target, branch)
		f.fileKinds = map[string]string{target: deskkit.FileKindUnproven}
		code := run([]string{"example-org/tracker", "main", "--evidence-file", target,
			"--root", rootWithFile(t, target, evidenceOf(rowOne)), "--allow-shrink"})
		if code != deskkit.ExitUnverifiable || len(f.writes) != 0 || f.files[target] != branch {
			t.Fatalf("%s: exit=%d writes=%+v: %s", target, code, f.writes, errBuf)
		}
	}
}

// plainIndex is a stream README without the briefs-table markers.
const (
	plainIndex = "docs/streams/x/README.md"
	indexTable = "# Stream\n\n| # | Brief | Status |\n|---|---|---|\n| 01 | a | todo |\n| 02 | b | todo |\n"
	indexNote  = "\nAdded on the branch.\n"
)

// Without the markers there is no row-scoped rebase, so the local copy is written whole and
// must still hold every line the branch holds, save the line of a row named with --row.
// These cases use a receipt that binds no brief: see TestPlainIndexStillAttested.
//
// regression: #9677
func TestPlainIndexKeepsLines(t *testing.T) {
	done := strings.Replace(indexTable, "| 01 | a | todo |", "| 01 | a | done |", 1)
	two := indexTable + "\n| # | Owner |\n|---|---|\n| 01 | ann |\n"
	for name, tc := range map[string]struct {
		branch, local string
		args          []string
	}{
		"stale-copy":        {indexTable + indexNote, indexTable, nil},
		"named-and-stale":   {indexTable + indexNote, done, []string{"--row", "01"}},
		"unnamed-row":       {indexTable, done, []string{"--row", "02"}},
		"no-row-flag":       {indexTable, done, nil},
		"named-row-removed": {indexTable, strings.Replace(indexTable, "| 01 | a | todo |\n", "", 1), []string{"--row", "01"}},
		"one-line-per-row":  {two, done + "\n| # | Owner |\n|---|---|\n| 01 | bo |\n", []string{"--row", "01"}},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.setFile(plainIndex, tc.branch)
			args := []string{"example-org/tracker", "main", "--evidence-file", plainIndex,
				"--root", rootWithFile(t, plainIndex, tc.local)}
			code := run(append(args, tc.args...))
			if code != deskkit.ExitRefused || len(f.writes) != 0 || len(f.changes) != 0 || f.files[plainIndex] != tc.branch {
				t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
			}
			if !strings.Contains(errBuf.String(), "--row") || !strings.Contains(errBuf.String(), "--allow-shrink") {
				t.Fatalf("refused for another reason: %s", errBuf)
			}
		})
	}
}

// What the rule leaves alone: the named row's own edit, added lines, and --allow-shrink.
//
// regression: #9677
func TestPlainIndexLands(t *testing.T) {
	done := strings.Replace(indexTable, "| 01 | a | todo |", "| 01 | a | done |", 1)
	for name, tc := range map[string]struct {
		branch, local string
		args          []string
	}{
		"named-row-only": {indexTable + indexNote, done + indexNote, []string{"--row", "01"}},
		"only-adds":      {indexTable, indexTable + indexNote, nil},
		"allow-shrink":   {indexTable + indexNote, indexTable, []string{"--allow-shrink"}},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.setFile(plainIndex, tc.branch)
			args := []string{"example-org/tracker", "main", "--evidence-file", plainIndex,
				"--root", rootWithFile(t, plainIndex, tc.local)}
			if code := run(append(args, tc.args...)); code != deskkit.ExitOK || len(f.writes) != 1 || f.files[plainIndex] != tc.local {
				t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
			}
		})
	}
}

// A run bound to a brief may land its stream index only through the marked table: admission
// refuses an unmarked one even with the right --row. The line rule above does not widen that.
func TestPlainIndexStillAttested(t *testing.T) {
	f, errBuf := setupFake(t)
	admitOnPlan(stalePlan)
	f.setFile(plainIndex, indexTable)
	local := strings.Replace(indexTable, "| 01 | a | todo |", "| 01 | a | done |", 1)
	code := run([]string{"example-org/tracker", "main", "--evidence-file", plainIndex, "--row", "01",
		"--root", rootWithFile(t, plainIndex, local)})
	if code != deskkit.ExitRefused || len(f.writes) != 0 || !strings.Contains(errBuf.String(), "attested brief's row") {
		t.Fatalf("exit=%d writes=%+v: %s", code, f.writes, errBuf)
	}
}
