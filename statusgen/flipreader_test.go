package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// flipreader_test.go: the run reader's own layers (statusgen/49), outside the
// corpus: the Runner grammar against its writers, the held layer's reading of
// Result cells, and the flip / outcome record ordering.

const (
	frSHA    = "3cc6967ba3da"
	frLogin  = "assay-verifier-app[bot]"
	frModel  = "claude-opus-5-5"
	frPrince = "on-behalf-of human:ian"
)

// frDescExamples renders one example of every descriptive form in the table:
// what a writer stamps for that form.
func frDescExamples(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, f := range runnerDescForms {
		switch f.name {
		case "model verifier":
			out = append(out, "model verifier")
		case "model verifier <model>":
			out = append(out, "model verifier "+frModel)
		case "<model> verifier":
			out = append(out, frModel+" verifier")
		case "<model>, <tier> tier":
			for _, tier := range runnerExecTiers() {
				q := runnerVerifierQual(frModel, tier)
				if q == "" {
					t.Fatalf("runnerVerifierQual(%q, %q) renders nothing for a tier in the vocabulary", frModel, tier)
				}
				out = append(out, q)
			}
		default:
			t.Fatalf("descriptive form %q has no example: add one here when the table grows", f.name)
		}
	}
	return out
}

// TestRunnerGrammarWriters: every form the writers emit parses, and a
// qualifier no writer emits refuses. The witness writer's cells
// (runnerCellWithReads) agree with a row carrying any descriptive form of the
// table, rows on one principal agree whatever description each carries, and
// a near-miss of each identity part refuses.
// regression: #5530
// regression: #4451
func TestRunnerGrammarWriters(t *testing.T) {
	descs := frDescExamples(t)
	for _, d := range descs {
		if !runnerDescQualRe.MatchString(d) {
			t.Errorf("descriptive form %q, as a writer renders it, does not parse", d)
		}
	}
	for _, bad := range []string{
		frModel + ", ultra tier",
		frModel + ", strong tier, re-run after fix",
		frModel + " strong tier",
		"strong tier",
		frModel,
		"verifier",
		"Model Verifier",
	} {
		if runnerDescQualRe.MatchString(bad) {
			t.Errorf("%q parses as a descriptive qualifier, but no writer emits it", bad)
		}
	}
	if q := runnerVerifierQual(frModel, "ultra"); q != "" {
		t.Errorf("runnerVerifierQual renders %q for a tier outside the vocabulary", q)
	}

	// The witness writer's cells: every read-set token and identity source it
	// renders, with the principal.
	var written []string
	for _, reads := range []string{
		"",
		evaluation.ReadSetCellToken(strings.Repeat("0123456789abcdef", 4), ""),
		evaluation.ReadSetCellToken("", evaluation.ReasonNoRecorder),
		readSetOffLinuxToken("darwin"),
		evaluation.ReadSetCellToken("", reasonBriefOutsideTree),
	} {
		for _, src := range []string{"", runnerSourceForge, runnerSourceCIEnv, runnerSourceGitConfig} {
			written = append(written, runnerCellWithReads(frLogin, frSHA, reads, frPrince, src))
		}
	}
	written = append(written, runnerCellText(frLogin, frSHA, frPrince, runnerSourceForge))
	hand := func(desc string) string {
		return fmt.Sprintf("%s @ %s (%s) (%s)", frLogin, frSHA, desc, frPrince)
	}
	for _, w := range written {
		if _, ok := readRunnerCell(w); !ok {
			t.Errorf("writer cell %q does not read as a Runner cell", w)
		}
		// The run reader lifts the read-set entry off a cell before it compares
		// runners (flipDateRunnerRows), so the pair is compared as read.
		read := stripLeadingReadSetToken(w, writerReadsAtRe)
		for _, d := range descs {
			if _, _, _, err := runnerCellsAgree([]string{read, hand(d)}); err != nil {
				t.Errorf("writer cell %q and hand row %q refuse: %v", w, hand(d), err)
			}
		}
	}
	// Rows differing only in description agree among themselves.
	for _, a := range descs {
		for _, b := range descs {
			if _, _, _, err := runnerCellsAgree([]string{hand(a), hand(b)}); err != nil {
				t.Errorf("descriptions %q and %q refuse: %v", a, b, err)
			}
		}
	}

	base := runnerCellWithReads(frLogin, frSHA, "", frPrince, runnerSourceForge)
	tier := runnerVerifierQual(frModel, "strong")
	for name, near := range map[string]string{
		"unwritten qualifier":  fmt.Sprintf("%s @ %s (%s, re-run after fix) (%s)", frLogin, frSHA, tier, frPrince),
		"unknown tier":         fmt.Sprintf("%s @ %s (%s, ultra tier) (%s)", frLogin, frSHA, frModel, frPrince),
		"other login":          fmt.Sprintf("assay-reviewer-app[bot] @ %s (%s) (%s)", frSHA, tier, frPrince),
		"other sha":            fmt.Sprintf("%s @ 3cc6967ba3db (%s) (%s)", frLogin, tier, frPrince),
		"other principal":      fmt.Sprintf("%s @ %s (%s) (on-behalf-of human:alex)", frLogin, frSHA, tier),
		"dirty tree":           fmt.Sprintf("%s @ %s+dirty (%s) (%s)", frLogin, frSHA, tier, frPrince),
		"contradicting source": fmt.Sprintf("%s @ %s (%s) (%s) (%s)", frLogin, frSHA, tier, frPrince, runnerSourceGitConfig),
		"no sha":               fmt.Sprintf("%s (%s) (%s)", frLogin, tier, frPrince),
	} {
		if _, _, _, err := runnerCellsAgree([]string{base, near}); err == nil {
			t.Errorf("%s: %q agrees with the writer cell %q", name, near, base)
		}
	}
}

// frRun is a one-table run with the given Result cells for rows 1 and 2, and
// prose after it.
func frRun(r1, r2, prose string) string {
	row := func(id, result string) string {
		return fmt.Sprintf("| %s | `true` | %s | sha256:0123456789ab | 2026-12-03 | %s @ %s |", id, result, frLogin, frSHA)
	}
	return "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n" +
		row("1", r1) + "\n" + row("2", r2) + "\n\n" + prose + "\n\n**VERIFY: PASS** — rows pass."
}

// TestFlipRunHeldReadsResultCells: the held layer reads the Result cell of
// rows keyed to a Verify row, and nothing else. Prose naming a hold decides
// nothing; a held Result cell refuses; an unknown token refuses as
// could-not-check; a supplemental row keyed to no Verify row decides nothing.
// regression: #4721
// regression: #7910
func TestFlipRunHeldReadsResultCells(t *testing.T) {
	verify := "| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check | `true` | exit 0 |\n| 2 | check | `true` | exit 0 |\n"
	for _, tc := range []struct {
		name, run, want string
	}{
		{"prose naming holds", frRun("pass exit=0", "pass exit=0", "Row 2 was held as could-not-check earlier; blocked pending a fix, now pending nothing."), ""},
		{"held result cell", frRun("pass exit=0", "held", ""), "held: brief"},
		{"blocked result cell", frRun("**blocked**", "pass exit=0", ""), "held: brief"},
		{"could-not-check result cell", frRun("pass exit=0", "could-not-check", ""), "held: brief"},
		{"unknown token", frRun("pass exit=0", "maybe", ""), "could-not-check: brief"},
		{"empty result", frRun("pass exit=0", " ", ""), "could-not-check: brief"},
		{"decided tokens", frRun("could-not-run", "deferred", ""), ""},
		{"protected author-added row", frRun("pass exit=0", "author-added; execution exit=0; no acceptance credit", ""), ""},
		{"author-added past the lead", frRun("pass exit=0", "maybe author-added", ""), "could-not-check: brief"},
		{"supplemental row", frRun("pass exit=0", "pass exit=0", "| # | Probe | Result |\n|---|---|---|\n| S1 | `x` | held |"), ""},
	} {
		err := flipRunHeldRefusal("t/01", verify, tc.run)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: refuses: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.want)
		}
	}
}

// frLayout is one row layout the held layer reads. row holds %s where the
// Result word goes; the row is keyed to Verify row 2.
type frLayout struct {
	name, header, row string
	// witness is whether the row, with an `exit=` Result, is a witness row.
	witness bool
	// column is whether the word goes in a Result column that is not the
	// witness reader's own Result cell, which passes.
	column bool
}

// frLayouts is the row layouts the tests cover, by header and row shape.
func frLayouts() []frLayout {
	who := frLogin + " @ " + frSHA
	hash := "sha256:0123456789ab"
	return []frLayout{
		{"witness", "| # | Command | Result | Output | Date | Runner |", "| 2 | `true` | %s | " + hash + " | 2026-12-03 | " + who + " |", true, false},
		{"witness, Base column", "| # | Command | Result | Output | Date | Runner | Base |", "| 2 | `true` | %s | " + hash + " | 2026-12-03 | " + who + " | base=- |", true, false},
		{"witness wider than its header", "| # | Command | Result | Output | Date | Runner |", "| 2 | `true` | %s | " + hash + " | 2026-12-03 | pass | " + who + " |", true, false},
		{"witness, no Result column", "| # | Command | Outcome | Output | Date | Runner |", "| 2 | `true` | %s | " + hash + " | 2026-12-03 | " + who + " |", true, false},
		{"witness, key column last", "| Step | Command | Result | Output | Date | Runner | # |", "| a | `true` | %s | " + hash + " | 2026-12-03 | " + who + " | 2 |", true, false},
		{"witness, blank key", "| # | Command | Result | Output | Date | Runner |", "| 1 | `true` | pass exit=0 | " + hash + " | 2026-12-03 | " + who + " |\n|  | `true` | %s | " + hash + " | 2026-12-03 | " + who + " |", true, false},
		{"witness, blank key after a line with no cell", "| # | Command | Result | Output | Date | Runner |", "| 1 | `true` | pass exit=0 | " + hash + " | 2026-12-03 | " + who + " |\n|\n|  | `true` | %s | " + hash + " | 2026-12-03 | " + who + " |", true, false},
		{"witness, Result column between others", "| # | Command | Run | Output | Result | Date | Runner |", "| 2 | `true` | pass exit=0 | " + hash + " | %s | 2026-12-03 | " + who + " |", true, true},
		{"witness, Result column elsewhere", "| # | Command | Run | Output | Date | Runner | Result |", "| 2 | `true` | pass exit=0 | " + hash + " | 2026-12-03 | " + who + " | %s |", true, true},
		{"plain", "| # | Observed | Result | Date | Runner |", "| 2 | read | %s | 2026-12-03 | " + who + " |", false, false},
		{"plain, pipe before Result", "| # | Observed | Result | Date | Runner |", "| 2 | a | b | %s | 2026-12-03 | " + who + " |", false, false},
	}
}

// TestFlipResultLayouts: each layout in frLayouts gives its Result cell's
// leading word, in both directions. A word that holds, or that is not known, refuses
// whatever follows it; the words the writers lead with do not. In a layout whose
// Result column is not the witness reader's cell, only a pass does not refuse.
// regression: #9653
func TestFlipResultLayouts(t *testing.T) {
	verify := "| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check | `true` | exit 0 |\n| 2 | check | `true` | exit 0 |\n"
	words := []struct{ result, want string }{
		{"held - pass exit=0", "held: brief"},
		{"could-not-check (would pass) exit=0", "held: brief"},
		{"blocked: pass exit=0", "held: brief"},
		{"nonsense pass exit=0", "could-not-check: brief"},
		{"**held** - pass exit=0", "held: brief"},
		{"pass exit=0 sandbox=container-netns", ""},
		{"fail exit=1", ""},
		{"could-not-run exit=127 — the shell could not execute the command (exit 127)", ""},
		{"author-added; execution exit=0; no acceptance credit", ""},
	}
	for _, l := range frLayouts() {
		for _, w := range words {
			row := fmt.Sprintf(l.row, w.result)
			last := row[strings.LastIndex(row, "\n")+1:]
			if isWitnessRow(last) != l.witness {
				t.Fatalf("%s: isWitnessRow(%q) is not %v", l.name, last, l.witness)
			}
			run := l.header + "\n|" + strings.Repeat("---|", strings.Count(l.header, "|")-1) + "\n" + row + "\n\n**VERIFY: PASS** — rows pass."
			want := w.want
			if want == "" && l.column && !strings.HasPrefix(w.result, statePass) {
				want = "could-not-check: brief"
			}
			err := flipRunHeldRefusal("t/01", verify, run)
			switch {
			case want == "" && err != nil:
				t.Errorf("%s: %q refuses: %v", l.name, w.result, err)
			case want != "" && (err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), `row "2"`)):
				t.Errorf("%s: %q: got %v, want %q on row 2", l.name, w.result, err, want)
			}
		}
	}
}

// TestFlipResultWriters: every Result form the witness writer renders is a
// decided row. The rows come from witness.row() itself, so a new form that the
// held layer does not know fails here.
// regression: #9653
func TestFlipResultWriters(t *testing.T) {
	verify := "| # | Class | Command | Expect |\n|---|---|---|---|\n| 2 | check | `true` | exit 0 |\n"
	for _, state := range []string{statePass, stateFail, stateCouldNotRun, stateAuthorAdded} {
		for _, sandbox := range []string{"", sandboxUnshare, sandboxContainerNetns} {
			for _, base := range []string{"", "base=- not-selected"} {
				w := witness{ID: "2", Command: "true", State: state, Exit: 1, OutHash: "0123456789ab", Date: "2026-12-03",
					Runner: frLogin, Tree: frSHA, Sandbox: sandbox, Note: "held as could-not-check; would pass", Base: base}
				header := witnessHeader
				if base != "" {
					header = witnessHeaderFailFirst
				}
				row := w.row()
				if !isWitnessRow(row) {
					t.Fatalf("writer row %q is not a witness row", row)
				}
				if err := flipRunHeldRefusal("t/01", verify, header+"\n"+row+"\n"); err != nil {
					t.Errorf("writer row %q refuses: %v", row, err)
				}
			}
		}
	}
}

// TestFlipResultEdges: readings at the edge of a layout. A pipe after the
// Result cell cannot hide a hold; a struck word is void; a struck row key is
// not a blank key; a witness row keyed to no Verify row decides nothing; a
// witness row whose Result column cannot be placed, or that the witness reader
// reads differently, refuses as could-not-check with its cause; a row's position
// restarts at each table header; and the rows refused before the leading word was
// read on every layout still are.
// regression: #9653
func TestFlipResultEdges(t *testing.T) {
	verify := "| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check | `true` | exit 0 |\n| 2 | check | `true` | exit 0 |\n"
	plain := func(row string) string {
		return "| # | Observed | Result | Date | Runner |\n|---|---|---|---|---|\n" + row + "\n"
	}
	ran := " | pass exit=0 | sha256:0123456789ab | "
	stamp := "2026-12-03 | " + frLogin + " @ " + frSHA + " "
	table := func(header, row string) string {
		return header + "\n|" + strings.Repeat("---|", strings.Count(header, "|")-1) + "\n" + row + "\n"
	}
	inner := func(result string) string {
		return table("| # | Command | Run | Output | Result | Date | Runner |", "| 2 | `true`"+ran+result+" "+stamp+"|")
	}
	last := func(end string) string {
		return table("| # | Command | Run | Output | Date | Runner | Result |", "| 2 | `true`"+ran+stamp+end)
	}
	noted := func(start, notes string) string {
		return table("| # | Command | Result | Output | Date | Runner | Notes |", start+ran+stamp+"| "+notes)
	}
	unexecuted := witness{ID: "2", Command: "true", State: stateCouldNotRun, Exit: -1, Note: ruleProseLedCommand + ": not executed; a note", Date: "2026-12-03", Runner: frLogin, Tree: frSHA}
	for _, tc := range []struct{ name, run, want string }{
		{"pipe after a held Result", plain("| 2 | read | held | pass, later | 2026-12-03 | x |"), "held: brief"},
		{"pipe after a decided Result", plain("| 2 | read | pass | pass, later | 2026-12-03 | x |"), ""},
		{"narrow row", plain("| 2 | read | pass |"), "could-not-check: brief"},
		{"struck word", frRun("pass exit=0", "~~held~~ pass exit=0", ""), ""},
		{"struck key", strings.Replace(frRun("pass exit=0", "held - pass exit=0", ""), "| 2 |", "| ~~2~~ |", 1), ""},
		{"no Verify row", strings.Replace(frRun("pass exit=0", "held - pass exit=0", ""), "| 2 |", "| S2 |", 1), ""},
		{"no state after a known word", frRun("pass exit=0", "skip exit=0", ""), "could-not-check: brief"},
		{"upper-case state", frRun("pass exit=0", "PASS exit=0", ""), "could-not-check: brief"},
		{"witness row wider than its header, Result column inside", inner("pass | held |"), "could-not-check: brief"},
		{"witness row wider than its header, Result column last", last("| pass | later | held |"), "could-not-check: brief"},
		{"witness row too narrow for its Result column", last("|"), "could-not-check: brief"},
		{"struck witness row credited by position", noted("|  | ~~`true`", "replaced~~ |"), "could-not-check: brief"},
		{"struck witness row keyed to no Verify row", noted("| S1 | ~~`true`", "replaced~~ |"), ""},
		{"strike across a cell boundary", noted("| 2 | `true`", "~~a | b~~ |"), "could-not-check: brief"},
		{"strike inside a cell", noted("| 2 | ~~`false`~~ `true`", "~~a~~ b |"), ""},
		{"struck result before the current one", frRun("pass exit=0", "~~pass~~ fail exit=1", ""), flipCauseStruck},
		{"struck result with its exit", frRun("pass exit=0", "~~pass exit=0~~ could-not-run exit=127", ""), flipCauseStruck},
		{"struck result, no Result column", strings.Replace(frRun("pass exit=0", "~~pass~~ fail exit=1", ""), "| Result |", "| Outcome |", 1), flipCauseStruck},
		{"struck result, blank key", strings.Replace(frRun("pass exit=0", "~~pass~~ fail exit=1", ""), "| 2 |", "|  |", 1), flipCauseStruck},
		{"struck earlier word, same result", frRun("pass exit=0", "~~pass~~ pass exit=0", ""), ""},
		{"second result after the first", frRun("pass exit=0", "skip exit=0 (would pass)", ""), flipCauseLead},
		{"upper-case lead, second result", frRun("pass exit=0", "FAIL exit=1 (was pass)", ""), flipCauseLead},
		{"comment left after one strip", strings.Replace(frRun("pass exit=0", "pass exit=0", ""), "| 2 |", "| <!-- b --> |\n| 2 |", 1), flipCauseComment},
		{"Result column that does not pass", inner("fail |"), flipCauseColumn},
		{"Result column that passes", inner("pass |"), ""},
		{"Result column last that does not pass", last("| deferred |"), flipCauseColumn},
		{"unplaced Result column names its cause", inner("pass | held |"), flipCauseWidth},
		{"strike across a boundary names its cause", noted("| 2 | `true`", "~~a | b~~ |"), flipCauseStruck},
		{"adjacent tables", witnessHeader + "\n" + strings.Repeat("| S1 | `true`"+ran+stamp+"|\n", 2) + witnessHeader + "\n" + "|  | `true` | held - pass exit=0 | sha256:0123456789ab | " + stamp + "|\n", "held: brief"},
		{"struck plain row", plain("| ~~2 | read | held | 2026-12-03 | x~~ |"), ""},
		{"row never executed", witnessHeader + "\n" + unexecuted.row() + "\n", ""},
	} {
		err := flipRunHeldRefusal("t/01", verify, tc.run)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: refuses: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.want)
		}
		if err != nil && strings.HasPrefix(tc.want, "could-not-check") && strings.Contains(err.Error(), `Result ""`) {
			t.Errorf("%s: refuses without a cause: %v", tc.name, err)
		}
	}
}

// TestFlipOutcomeOrder: the one ordering rule for the flip and its record.
// A brief whose newest landed record is an older run's blocked record and
// whose credited PASS is at a later source reaches verified in one paired
// landing (the candidate record is judged), and outside it the refusal names
// the paired landing instead of a revision mismatch. A record at the credited
// source that disagrees refuses even when a later pass follows it. A record
// at a source that is not an ancestor keeps the revision-mismatch refusal.
// regression: #7048
// regression: #6734
func TestFlipOutcomeOrder(t *testing.T) {
	head := func(t *testing.T, root string) string {
		t.Helper()
		out, err := gitOut(root, "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	candidate := func(t *testing.T, outcome, source, ts string) *flipOutcomeCandidate {
		t.Helper()
		return &flipOutcomeCandidate{raw: []byte(fmt.Sprintf(`{"brief":"vf/01","ts":%q,"outcome":%q,"sha":"0000000000aa","source_sha":%q}`+"\n", ts, outcome, source))}
	}
	// older: a fixture whose first commit is an older run's source, a later
	// commit is the credited source, and the newest landed record is the older
	// run's blocked record.
	older := func(t *testing.T) (root, credited string) {
		t.Helper()
		o := vfDefaults()
		o.outcome = "none"
		root, _ = vfFixture(t, o)
		first := head(t, root)
		vfAppend(t, root, "\nA later delivery.\n")
		vfCommit(t, root, vfMailWorker)
		credited = head(t, root)
		vfOutcomeCommitted(t, root, "blocked", first, "2026-08-13T12:00:00Z")
		return root, credited
	}

	t.Run("paired landing over an older blocked record", func(t *testing.T) {
		root, credited := older(t)
		if err := flipOutcomeCheck(root, "vf/01", credited, candidate(t, "verified", credited, "2026-08-14T12:00:00Z")); err != nil {
			t.Fatalf("paired landing refuses: %v", err)
		}
	})
	t.Run("older blocked record outside the paired landing", func(t *testing.T) {
		root, credited := older(t)
		err := flipOutcomeCheck(root, "vf/01", credited, nil)
		if err == nil || !strings.Contains(err.Error(), "outcome record absent at the credited source") || !strings.Contains(err.Error(), "paired landing") {
			t.Fatalf("got %v, want the absent-at-source refusal naming the paired landing", err)
		}
	})
	t.Run("blocked record at the credited source", func(t *testing.T) {
		root, credited := older(t)
		vfOutcomeCommitted(t, root, "blocked", credited, "2026-08-14T12:00:00Z")
		err := flipOutcomeCheck(root, "vf/01", credited, candidate(t, "verified", credited, "2026-08-15T12:00:00Z"))
		if err == nil || !strings.Contains(err.Error(), "outcome record disagrees at the credited source") {
			t.Fatalf("got %v, want the disagreement refusal", err)
		}
	})
	t.Run("record at a source outside the history", func(t *testing.T) {
		root, credited := older(t)
		vfOutcomeCommitted(t, root, "blocked", strings.Repeat("ab", 20), "2026-08-14T12:00:00Z")
		err := flipOutcomeCheck(root, "vf/01", credited, nil)
		if err == nil || !strings.Contains(err.Error(), "outcome record revision mismatch") {
			t.Fatalf("got %v, want the revision-mismatch refusal", err)
		}
	})
}
