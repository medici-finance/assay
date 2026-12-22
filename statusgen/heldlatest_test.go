package main

import (
	"strings"
	"testing"
)

// Regression tests for the maintainer's scope ruling on #4294: verifyflip's
// held / could-not-check scan and its run boundary read only the latest PASS
// run, so an older, superseded run cannot block the flip. Older Evidence is
// never amended to get there. These tests use only identifiers the code had
// before the fix, so they run red on it unchanged (the PR's Fail-first).

// vlOldSHA is the sha of the older, superseded run in these fixtures.
const vlOldSHA = "0123456789ab"

// vlOld returns the fixture rows re-dated to an older run at vlOldSHA.
func vlOld(rows ...string) string {
	t := witnessTableFor(rows...)
	t = strings.ReplaceAll(t, vfSHA, vlOldSHA)
	return strings.ReplaceAll(t, "2026-08-13", "2026-08-10")
}

// vlVerify is a Verify table whose rows both expect exit 0, so the latest
// run's results rows read clean to the cover. (A verifyrun "pass exit=1"
// row reads clean too since #5541; these fixtures predate that.)
const vlVerify = "| # | Command | Expect |\n|---|---------|--------|\n" +
	"| 1 | `true` | exit 0 |\n| 2 | `true` | exit 0 |\n"

// vlRow2 is row 2 of vlVerify, passing at the fixture's run.
const vlRow2 = "| 2 | `true` | pass exit=0 | sha256:aa11bb22cc33 | 2026-08-13 | " + vfRunner + " @ " + vfSHA + " |"

// vlOpts is vfDefaults over vlVerify.
func vlOpts() vfOpts {
	o := vfDefaults()
	o.verify = vlVerify
	return o
}

// vlLatest is the latest run as its own entry: both rows re-run clean in a
// dated witness table under an entry heading, closed by the strict PASS.
const vlLatest = "### Non-implementer re-run — 2026-08-13\n\n"

func vlLatestRun() string {
	return vlLatest + witnessTableFor(vfRow1, vlRow2) + "\n\n" + vfPass
}

// vlFlips asserts that verifyflip, run dry, admits the fixture's PASS.
func vlFlips(t *testing.T, o vfOpts) {
	t.Helper()
	root, _ := vfFixture(t, o)
	if code, out, errOut := runVF(t, root, "--dry-run"); code != verifyflipExitOK {
		t.Fatalf("exit = %d, want 0; out=%q err=%q", code, out, errOut)
	}
}

// vlHeldRow is an older run's results row that reads could-not-check: the
// first shape #4294 reports.
var vlHeldRow = "| 2 | `true` | could-not-check exit=-1 | sha256:aa11bb22cc33 | 2026-08-13 | " + vfRunner + " @ " + vfSHA + " |"

// vlOldHeldRow is vlHeldRow as older entries often wrote it: an unescaped
// "|" in the command cell splits the row, so no row key can be read from it
// and the row cover (rule 3a) cannot match it to the later re-run.
var vlOldHeldRow = "| 2 | `true | cat` | could-not-check exit=-1 | sha256:aa11bb22cc33 | 2026-08-13 | " + vfRunner + " @ " + vfSHA + " |"

// vlProbe is a side table an older entry may carry beside its results: its
// rows are keyed by a probe, not by a Verify row, so no later run re-runs
// them and the whole-entry cover (rule 3b) cannot discharge that entry.
const vlProbe = "| Probe | Observed | Date | Runner |\n|-------|----------|------|--------|\n" +
	"| row 2 at the parent commit | exit 0 | 2026-08-10 | " + vfRunner + " |"

// vlBlockedBullet is an older run's verdict bullet: the second shape.
const vlBlockedBullet = "- BLOCKED. Rows 1-6 and 8 pass; row 7 could-not-check (rc=2)."

// TestVerifyflipSupersededHeldRow: an older entry whose results row reads
// could-not-check, then a later entry that re-ran every row clean with Date
// and Runner and closes on the strict PASS, flips.
// regression: #4294
func TestVerifyflipSupersededHeldRow(t *testing.T) {
	o := vlOpts()
	o.evidence = "### Non-implementer run — 2026-08-10\n\n" + vlOld(vfRow1, vlOldHeldRow) +
		"\n\n**VERIFY: BLOCKED** — row 2 could not run.\n\n" + vlLatestRun()
	vlFlips(t, o)
}

// TestVerifyflipSupersededBlockedBullet: an older BLOCKED entry's verdict
// bullet, then a later full PASS re-run, flips.
// regression: #4294
func TestVerifyflipSupersededBlockedBullet(t *testing.T) {
	o := vlOpts()
	o.evidence = "### Non-implementer run — 2026-08-10\n\n" + vlOld(vfRow1, vlRow2) +
		"\n\n" + vlProbe + "\n\n" + vlBlockedBullet + "\n\nVERIFY: BLOCKED\n\n" + vlLatestRun()
	vlFlips(t, o)
}

// TestVerifyflipVerdictFirstTail: an older entry that records its verdict at
// its top and its rows below it leaves those rows between that verdict and
// the latest PASS. They are another run's (another date and sha), so the run
// is read from the latest entry heading on, and the PASS flips.
// regression: #4294
func TestVerifyflipVerdictFirstTail(t *testing.T) {
	o := vlOpts()
	o.evidence = "### Non-implementer run — VERIFY: BLOCKED — 2026-08-10\n\n" + vlOld(vfRow1, vlRow2) +
		"\n\n" + vlLatestRun()
	vlFlips(t, o)
}

// TestVerifyflipLatestHoldRefuses: a held Result cell inside the latest run
// still refuses. A verdict bullet in prose beside rows that all pass decides
// nothing since statusgen/49 (the reader reads holds from Result cells only),
// so that shape flips.
// regression: #4294
func TestVerifyflipLatestHoldRefuses(t *testing.T) {
	o := vlOpts()
	o.evidence = "### Non-implementer run — 2026-08-10\n\n" + vlOld(vfRow1, vlRow2) +
		"\n\n**VERIFY: PASS**\n\n" + vlLatest + witnessTableFor(vfRow1, vlRow2) + "\n\n" + vlBlockedBullet +
		"\n\n" + vfPass
	vlFlips(t, o)
	for name, ev := range map[string]string{
		"held row": vlLatest + witnessTableFor(vfRow1, vlHeldRow) + "\n\n" + vfPass,
	} {
		t.Run(name, func(t *testing.T) {
			o := vlOpts()
			o.evidence = "### Non-implementer run — 2026-08-10\n\n" + vlOld(vfRow1, vlRow2) +
				"\n\n**VERIFY: PASS**\n\n" + ev
			vfRefuses(t, o, "could-not-check")
		})
	}
}

// vlOldHeld is an older BLOCKED entry whose row 2 reads could-not-check in a
// row the row cover cannot key, so only the latest-run reading can discharge it.
func vlOldHeld() string {
	return "### Non-implementer run — 2026-08-10\n\n" + vlOld(vfRow1, vlOldHeldRow) +
		"\n\n**VERIFY: BLOCKED** — row 2 could not run.\n\n"
}

// TestVerifyflipLatestNotStrictRefuses: a latest run whose verdict is not a
// strict bold VERIFY: PASS still refuses, older hold or not.
// regression: #4294
func TestVerifyflipLatestNotStrictRefuses(t *testing.T) {
	o := vlOpts()
	o.evidence = vlOldHeld() + vlLatest + witnessTableFor(vfRow1, vlRow2) + "\n\nVERIFY: PASS. Both rows green."
	vfRefuses(t, o, "non-strict PASS")
}

// TestVerifyflipLatestUndatedRefuses: a latest run with a row missing its
// Date cell is not a PASS run: the run reader refuses it (the held scan's
// side of the same rule is TestHeldLatestScope's "undated" case).
// regression: #4294
func TestVerifyflipLatestUndatedRefuses(t *testing.T) {
	o := vlOpts()
	o.evidence = vlOldHeld() + vlLatest + witnessTableFor(vfRow1, strings.Replace(vlRow2, "| 2026-08-13 |", "|  |", 1)) +
		"\n\n" + vfPass
	vfRefuses(t, o, "no Date or Runner")
}

// TestVerifyflipLatestFailedRowRefuses: a latest run with a failed row reads
// no clean outcome, so the flip refuses. Rule 3d no longer reads the older
// hold (the latest strict PASS entry supersedes it), so the refusal is the
// witness check's on the failed row; with 3d off the older hold refuses first.
// regression: #4294
func TestVerifyflipLatestFailedRowRefuses(t *testing.T) {
	o := vlOpts()
	o.evidence = vlOldHeld() + vlLatest + witnessTableFor(vfRow1, strings.Replace(vlRow2, "pass exit=0", "fail exit=1", 1)) +
		"\n\n" + vfPass
	vfRefuses(t, o, "lack a passing execution witness (row 2: fail)")
	// Rule 3d is the whole-entry scan's; the flip has not read that scan
	// since statusgen/49, so turning 3d off leaves the refusal unchanged.
	defer func(on bool) { heldPassRule = on }(heldPassRule)
	heldPassRule = false
	vfRefuses(t, o, "lack a passing execution witness (row 2: fail)")
}

// TestVerifyflipLatestRunSkippedRow: the latest run re-ran row 1 only. The
// older hold on row 2 is no longer read, but row 2 has no passing witness in
// the latest run, so the flip still refuses.
// regression: #4294
func TestVerifyflipLatestRunSkippedRow(t *testing.T) {
	o := vlOpts()
	o.evidence = vlOldHeld() + vlLatest + witnessTableFor(vfRow1) + "\n\n" + vfPass
	vfRefuses(t, o, "passing execution witness")
}

// TestVerifyflipSameRunBlockedRefuses: an earlier BLOCKED entry at the same
// date and sha as the latest run is read by verifyflip as part of that run, so
// its rows would count as the latest run's witnesses. Rule 3c must then not
// drop its hold: the latest run re-ran row 1 only, and the flip refuses.
// regression: #4294
func TestVerifyflipSameRunBlockedRefuses(t *testing.T) {
	cases := []struct{ name, ev, want string }{
		{"verdict-first BLOCKED heading", "### Non-implementer run — VERIFY: BLOCKED — 2026-08-13\n\n" +
			witnessTableFor(vfRow1, vlHeldRow) + "\n\n" + vlBlockedBullet + "\n\n" +
			vlLatest + witnessTableFor(vfRow1) + "\n\n" + vfPass, "could-not-check"},
		{"verdict-last BLOCKED line", "### Non-implementer run — 2026-08-13\n\n" + witnessTableFor(vfRow1, vlRow2) +
			"\n\n" + vlBlockedBullet + "\n\n**VERIFY: BLOCKED** — env.\n\n" +
			vlLatest + witnessTableFor(vfRow1) + "\n\n" + vfPass, "passing execution witness"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := vlOpts()
			o.evidence = c.ev
			vfRefuses(t, o, c.want)
		})
	}
}

// TestVerifyflipSplitRunHoldRefuses: one run written under two level-3
// headings with no verdict between them is one latest-PASS run to verifyflip,
// so a held Result cell under its first heading is a hold inside the latest
// PASS run and still refuses. Prose there decides nothing since statusgen/49:
// with row 2's Result cell a pass, the same prose holds flip.
// regression: #4294
func TestVerifyflipSplitRunHoldRefuses(t *testing.T) {
	part1 := "### Non-implementer run part 1 — 2026-08-13\n\n" + witnessTableFor(vfRow1, vlRow2) + "\n\n"
	part2 := "### Non-implementer run part 2 — 2026-08-13\n\n" + witnessTableFor(vfRow1) + "\n\n" + vfPass
	for name, hold := range map[string]string{
		"prose held row": "Row 2 is HELD: its pass above is from a stub, the real endpoint could not be reached.\n\n",
		"blocked bullet": vlBlockedBullet + "\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			o := vlOpts()
			o.evidence = strings.Replace(part1, vlRow2, vlHeldRow, 1) + hold + part2
			vfRefuses(t, o, "could-not-check")
			o.evidence = part1 + hold + part2
			vlFlips(t, o)
		})
	}
}

// TestVerifyflipAmbiguousBoundaryRefuses: an element left open before the
// latest heading (one the page may carry across it) makes the boundary
// uncertain, so the run reader does not narrow to it and the original
// refusal stands. A hold in an older run closed by its own BLOCKED verdict is
// outside the credited run whatever follows it, and since statusgen/49 the
// flip reads nothing outside that run, so that shape flips.
// regression: #4294
func TestVerifyflipAmbiguousBoundaryRefuses(t *testing.T) {
	for _, open := range []string{"<details>", "<s>"} {
		t.Run("held "+open, func(t *testing.T) {
			o := vlOpts()
			o.evidence = vlOldHeld() + open + "\n\n" + vlLatestRun()
			vlFlips(t, o)
		})
		t.Run("tail "+open, func(t *testing.T) {
			o := vlOpts()
			o.evidence = "### Non-implementer run — VERIFY: BLOCKED — 2026-08-10\n\n" + vlOld(vfRow1, vlRow2) +
				"\n\n" + open + "\n\n" + vlLatestRun()
			vfRefuses(t, o, "date mismatch")
		})
	}
}
