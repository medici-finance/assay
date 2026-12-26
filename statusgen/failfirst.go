package main

// Fail-first audit (verify-integrity/03).
//
// A Verify row that has never been seen to fail is not a check. `verifyrun
// --fail-first` therefore runs each RISK-BEARING row twice: first on the
// merge-base, checked out into a temporary worktree, then on the head. The
// witness row records both in a trailing Base cell —
//
//	base=<sha12> red rc=1 · head=<sha12>
//	base=<sha12> red rc=1 · head=<sha12> · delivering=<sha12>
//
// — the second form when the verifier named the delivering commit — and a row that is green at base and passes at head is non-discriminating:
// it would have passed without the change it is meant to prove.
//
// SINGLE POINT OF FAILURE, and the layers behind it. The red at base means
// something only if "base" is the tree WITHOUT this change. A run against a
// sibling tree, against HEAD's own commit, or against a commit of the branch
// reds (or greens) for reasons that have nothing to do with the change. So the
// witness records the base SHA it ran against, and the closure gate
// (failFirstGateChecks) accepts a fail-first witness only when
//   - with no delivering commit recorded, its base is EXACTLY the merge-base of
//     HEAD and the default branch (so HEAD's own commit, any branch commit and
//     any older ancestor are refused);
//   - with a delivering commit recorded (verifyrun --delivering-commit, the
//     post-merge case where the merge-base already holds the change), that
//     commit is HEAD or an ancestor of HEAD and is the merge-base or an
//     ancestor of it (on the default branch's history, not only HEAD's), and
//     the base is exactly its first parent (medici-finance/assay#2721, option 2);
//   - on every arm, the base is not the head the row ran on (after a merge the
//     merge-base is HEAD, and a red there is not a red without the change);
//   - the brief file is held at its current path by the base, or by the
//     delivering commit when one is recorded (a brief the delivering change
//     itself added), so a base where NEITHER holds it is refused. With no
//     delivering commit that refuses a base older than the brief, such as the
//     repository's root commit, where every row reds for reasons that have
//     nothing to do with any change. With one, a pre-brief base (the root
//     commit included) is accepted when the delivering commit holds the brief
//     and its first parent does not: the widening THE LIMIT below states; and
//   - it is the LATEST witness for the row and was run for the row's CURRENT
//     command (the sibling check checkWitnesses applies the same two rules).
//
// verifyrun's own --base check mirrors the first two rules. A cross-repository
// run (version 2 receipt) replaces both with one tighter rule: its base is a
// deliverable commit, which never holds the tracking brief, so the base must
// equal the deliverable merge-base exactly, and the run is refused when that
// merge-base cannot be resolved or is HEAD itself (failFirstCrossRepoBaseRev).
// Neither resolver accepts a --base it cannot check: with no merge-base both
// refuse. Neither accepts HEAD for a brief that no tracked tree holds: the
// same-repository resolver refuses a HEAD base when the brief does not resolve
// under the root (baseHeadOutsideBrief).
//
// THE LIMIT, stated here and wherever the guarantee is claimed (the doc's
// Fail-first section, the verify-desk step, the PR body): the gate binds the
// base to the delivering commit the witness records, in code. It does NOT
// prove that the recorded commit is the one that delivered THIS change: which
// commit on HEAD's history is "the delivering commit" is the verifier's
// attestation, read from the forge, and the Base cell is self-attested
// Evidence text like every witness cell. Two consequences, both accepted under
// the #2721 option-2 ruling and stated in the doc:
//   - an Evidence branch cut from main after the merge has a merge-base that
//     already holds the change but is not HEAD, so a witness recording that
//     base with no delivering commit passes; the verify-desk procedure, not the
//     code, requires --delivering-commit after a merge;
//   - when only the delivering commit holds the brief (a brief its own change
//     added), the base is the tree from before the brief existed, a base main's
//     brief-held rule refuses; naming the commit that added only the brief puts
//     the same pre-brief base on record as `delivering=`, for a reviewer to
//     check against the PR.
//
// The ancestry question lives in failfirst_ancestry.go, the one file in this
// package that asks git for commit ancestry; it is NOT a witness-applicability
// judgement (#2026 forbids judging whether a witness still speaks for a tree by
// ancestry, because a squash merge breaks ancestry without changing a byte).
// Closures already on main are grandfathered by closedAtBase before it runs.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

// Base-run states. "unproven" (the row could not run at base) deliberately
// avoids the UNRUN marker words unrunMarkerRe reads in Evidence prose.
const (
	baseRed         = "red"
	baseGreen       = "green"
	baseUnproven    = "unproven"
	baseNotSelected = "not-selected"
	// baseAbsent (failfirst_absent.go) is red by proof, not by a run.
)

// witnessCellBase is the Base column's position in a fail-first witness row:
// the 7th cell, after every positional cell an ordinary witness has, so an
// ordinary row's reader (witnessCells needs >= 6 cells) is undisturbed.
const witnessCellBase = 6

// witnessHeaderFailFirst is witnessHeader with the Base column.
const witnessHeaderFailFirst = "| # | Command | Result | Output | Date | Runner | Base |\n" +
	"|---|---------|--------|--------|------|--------|------|"

// failFirst is one row's base-run record.
type failFirst struct {
	Comparison, Historical string
	Base                   string // short base SHA, "" when the row was not run at base
	State                  string // red | green | absent | unproven | not-selected
	Head                   string // the head tree token the same witness row ran on
	Exit                   int    // base exit code, -1 when nothing ran
	Delivering             string // short delivering commit SHA, "" when none was recorded
	OutputDigest           string // full sha256 of opt-in retained primary output
	LogName                string // generated filename within the caller's base-log directory
}

// failFirstCellRe reads a Base cell back.
var failFirstCellRe = regexp.MustCompile(`\bbase=([0-9a-f]{7,40}|-)\s+(red|green|absent|unproven|not-selected)\b(?:\s+rc=(-|\d+))?(?:\s*·\s*head=([^\s|]+))?`)

// deliveringCellRe reads the delivering commit a Base cell records after its
// head token.
var deliveringCellRe = regexp.MustCompile(`·\s*delivering=([0-9a-f]{7,40})(?:\s|$)`)

var comparisonCellRe = regexp.MustCompile(` · comparison=([a-f0-9]{40}):([a-f0-9]{64}) historical=(green|unproven|red) · delivering=([a-f0-9]{12}) `)
var baseOutputCellRe = regexp.MustCompile(`\soutput=(sha256:[0-9a-f]{64}) log=(row-[0-9]{6}\.log)$`)

// failFirstCell renders a Base cell.
func failFirstCell(base, state string, exit int, head string) string {
	if base == "" {
		base = "-"
	}
	s := "base=" + base + " " + state
	if state == baseRed || state == baseGreen {
		s += " rc=" + exitCell(exit)
	}
	return s + " · head=" + head
}

// failFirstOf lifts the Base cell of a witness row; ok is false for an
// ordinary witness (no Base cell) or a row that is not a witness.
func failFirstOf(text string) (failFirst, bool) {
	cells := witnessCells(text)
	if len(cells) <= witnessCellBase {
		return failFirst{}, false
	}
	// A second result or exit must not be hidden behind a valid red prefix.
	// The adoption and retained-output suffixes are checked separately.
	cell := strings.TrimSpace(cells[witnessCellBase])
	if !strings.HasPrefix(cell, "base=") || strings.Count(cell, "base=") != 1 || strings.Count(cell, "rc=") > 1 || strings.Count(cell, "head=") > 1 {
		return failFirst{}, false
	}
	m := failFirstCellRe.FindStringSubmatch(cell)
	if m == nil || (len(m[0]) < len(cell) && !strings.HasPrefix(cell[len(m[0]):], " ")) {
		return failFirst{}, false
	}
	f := failFirst{State: m[2], Head: m[4], Exit: -1}
	if m[1] != "-" {
		f.Base = m[1]
	}
	if m[3] != "" && m[3] != "-" {
		fmt.Sscanf(m[3], "%d", &f.Exit)
	}
	if strings.Contains(cells[witnessCellBase], "output=") || strings.Contains(cells[witnessCellBase], "log=") {
		metadata := baseOutputCellRe.FindStringSubmatch(strings.TrimSpace(cells[witnessCellBase]))
		if metadata == nil || (f.State != baseRed && f.State != baseGreen && f.State != baseUnproven) || strings.Count(cells[witnessCellBase], "output=") != 1 || strings.Count(cells[witnessCellBase], "log=") != 1 {
			return failFirst{}, false
		}
		f.OutputDigest, f.LogName = metadata[1], metadata[2]
	}
	if strings.Contains(cell, "comparison=") {
		return parseProofCell(cell, f)
	}
	if strings.Contains(cells[witnessCellBase], "delivering=") {
		d := deliveringCellRe.FindStringSubmatch(cells[witnessCellBase])
		if d == nil || (f.State != baseRed && f.State != baseGreen && f.State != baseAbsent) || strings.Count(cells[witnessCellBase], "delivering=") != 1 {
			return failFirst{}, false
		}
		f.Delivering = d[1]
	}
	if f.State == baseRed {
		f.State = legacyFailureState(witnessRowCommand(cells), strings.TrimSpace(cells[0]), f)
	}
	return f, true
}

func parseProofCell(cell string, f failFirst) (failFirst, bool) {
	match := comparisonCellRe.FindStringSubmatch(cell)
	if match == nil || match[1] != f.Head || f.State != baseUnproven || f.OutputDigest != "sha256:"+match[2] {
		return failFirst{}, false
	}
	f.Comparison, f.Historical, f.Delivering = match[2], match[3], match[4]
	return f, cell == f.proofCell()
}

// Apply the same veto when producing a Base cell and when importing an
// independently supplied one. Command inspection can only withhold credit.
// Do not infer the checker's result from a shell wrapper or its output.
func legacyFailureState(command, id string, f failFirst) string {
	// Preserve only the coordinator's existing declaration probe. Its
	// separate adoption checks still bind the exact source and retained log.
	control := id == "10" && f.Base == ffShort(adoptParent) && command == adoptControl
	_, _, literal := literalSubject(command)
	// The two original protected inventories have their own exact command,
	// output and tree checks. Do not generalize their exception to other rows.
	pinned := f.Base == ffShort(adoptParent) || f.Base == ffShort(contractParent)
	if evaluation.HoldLegacyFailure(f.Exit, mayRunConsumers(command), control) || (!pinned && (!literal || f.Exit != 1)) {
		return baseUnproven
	}
	return baseRed
}

func executedFailure(root, base, command, id string, f failFirst) string {
	state := legacyFailureState(command, id, f)
	if state != baseRed || base == adoptParent || base == contractParent {
		return state
	}
	if literalObservation(root, base, command) != evaluation.BaseMismatch {
		return baseUnproven
	}
	return evaluation.BaseProofState(evaluation.BaseMismatch)
}

// This conservative screen includes nested shell scripts and quoted flags.
// It can deny a legacy result, never attest that a consumer check ran.
func mayRunConsumers(command string) bool {
	if strings.Contains(command, "-consumers") {
		return true
	}
	for _, part := range splitSimpleCommands(tokenizeCommand(command)) {
		for _, word := range cmdWords(part.toks) {
			if strings.Contains(word, "-consumers") {
				return true
			}
		}
	}
	return false
}

// failFirstRiskyIDs returns the Verify row ids that are risk-bearing: every
// row when the brief-wide risk block has a `yes`, else the rows whose text
// carries a risk-bearing|live|mutating|end-to-end tag (unrun.go's definition).
// The rows are briefVerifyRows' — the SAME enumeration the runner executes and
// the closure gate holds, so no row is run and witnessed that this selection
// never saw.
func failFirstRiskyIDs(risk map[string]string, rows []verifyRow) map[string]bool {
	all := anyRiskYes(risk)
	out := map[string]bool{}
	for _, r := range rows {
		if all || riskBearingRowRe.MatchString(r.RiskText) {
			out[r.ID] = true
		}
	}
	return out
}

// verifyUnplacedRows describes what a Verify section holds that verifyRowTable
// (the runner's enumeration) cannot place AND that is shaped like Verify rows:
// a data row too short to reach the Command cell, a Verify-shaped table whose
// header names no Command column (it has an Expect column, e.g. `# | Cmd |
// Expect`), and a headerless table whose first line is already a numbered row
// (a prose paragraph split the Verify table, so its later rows lost the header
// and the runner takes the first of them for one). Such text is never run and
// never witnessed, so a closure the branch makes must not pass over it in
// silence (failFirstGateChecks reports each as a PROBLEM).
//
// A table that is NOT Verify-shaped is not reported: the author-brief skill's
// B5 step sanctions a `Failure mode of the work | Caught by` map "beside the
// table", and a brief may keep a `Row | The mutation that must redden it` map or
// a legend in ## Verify. A table is Verify-shaped when its header has an
// Expect/Expected column, or its first line is a data row whose first cell is a
// row id (`1`, `#1`, `R1`); the map and legend headers have neither.
func verifyUnplacedRows(section string) []string {
	var out []string
	cmdIdx := -1
	first := ""
	flush := func() {
		if cmdIdx < 0 && first != "" && verifyShapedHeader(first) {
			out = append(out, "a table that looks like Verify rows but whose header names no `Command` column ("+truncateRunes(first, 60)+")")
		}
		cmdIdx, first = -1, ""
	}
	for _, raw := range strings.Split(section, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			flush()
			continue
		}
		if separatorRowRe.MatchString(strings.Trim(line, "|")) {
			continue
		}
		cells := briefdoc.SplitRowEscaped(line)
		if cmdIdx < 0 {
			if first == "" {
				first = line
			}
			for j, c := range cells {
				if strings.ToLower(strings.TrimSpace(c)) == "command" {
					cmdIdx = j
				}
			}
			continue
		}
		if cmdIdx >= len(cells) {
			out = append(out, "a table row with no `Command` cell ("+truncateRunes(line, 60)+")")
		}
	}
	flush()
	return out
}

// verifyRowIDCellRe is a Verify row id as authors write it: `1`, `#1`, `R1`,
// `1a`.
var verifyRowIDCellRe = regexp.MustCompile(`^(?i)#?r?[0-9]+[a-z]?$`)

// verifyShapedHeader reports whether the first line of a Command-less table
// looks like a Verify table's header (an Expect/Expected column) or like a
// Verify data row that lost its header (its first cell is a row id).
func verifyShapedHeader(line string) bool {
	cells := briefdoc.SplitRowEscaped(line)
	for j, c := range cells {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "expect" || c == "expected" {
			return true
		}
		if j == 0 && verifyRowIDCellRe.MatchString(c) {
			return true
		}
	}
	return false
}

// truncateRunes shortens s to at most n runes, marking the cut.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// failFirstBaseRev resolves the base the fail-first run checks out, and the
// full delivering commit the witness records ("" when none), for a
// same-repository run (a cross-repository run uses failFirstCrossRepoBaseRev).
//   - --delivering-commit <rev> (after the change has merged, when the
//     merge-base already holds it): the commit must be HEAD or an ancestor of
//     HEAD and the base is its first parent; a --base beside it must name that
//     same parent (medici-finance/assay#2721, option 2).
//   - --base <rev> alone: it must be the merge-base of HEAD and origin/main
//     itself.
//   - neither: the exact merge-base of HEAD and origin/main.
//
// The runner refuses here what the closure gate would refuse later
// (failFirstBaseProblem). An unresolvable merge-base fails closed on every arm,
// a recorded delivering commit included, because the gate refuses that witness
// too (ruling A, medici-finance/assay#5544). Every arm also passes
// baseHeadOutsideBrief: a HEAD base for a brief that does not resolve under the
// root is refused with its own reason, before the shared binding runs.
func failFirstBaseRev(root, rev, delivering, briefPath string) (base, deliveringFull string, err error) {
	for _, op := range []struct{ flag, v string }{{"--base", rev}, {"--delivering-commit", delivering}} {
		if strings.HasPrefix(op.v, "-") {
			return "", "", fmt.Errorf("%s %q is not a revision", op.flag, op.v)
		}
	}
	full := ""
	if rev != "" {
		full, err = resolveCommit(root, rev)
		if err != nil || !isObjectID(full) {
			return "", "", fmt.Errorf("--base %q names no commit in this clone", rev)
		}
	}
	if delivering != "" {
		d, err := resolveCommit(root, delivering)
		if err != nil || !isObjectID(d) {
			return "", "", fmt.Errorf("--delivering-commit %q names no commit in this clone", delivering)
		}
		d, parent, why := deliveringParent(root, d)
		if why != "" {
			return "", "", fmt.Errorf("--delivering-commit %q is refused: %s", delivering, why)
		}
		if full != "" && full != parent {
			return "", "", fmt.Errorf("--base %q is refused: it is not the parent of the delivering commit %s (its first parent is %s); omit --base, which then defaults to that parent", rev, ffShort(d), ffShort(parent))
		}
		full, deliveringFull = parent, d
	}
	mb := failFirstMergeBase(root)
	if full == "" {
		if mb == "" {
			return "", "", errors.New("the merge-base of HEAD and origin/main cannot be resolved (fetch origin/main, or pass --delivering-commit <the commit that delivered the change>)")
		}
		full = mb
	}
	flag, v := "the default base (the merge-base of HEAD and origin/main)", ffShort(full)
	switch {
	case deliveringFull != "":
		flag, v = "--delivering-commit", delivering
	case rev != "":
		flag, v = "--base", rev
	}
	if mb == "" {
		return "", "", fmt.Errorf("%s %q is refused: the merge-base of HEAD and origin/main cannot be resolved, so the base cannot be bound to it (fetch origin/main and re-run)", flag, v)
	}
	// HEAD is read here so the default arm and --base HEAD are held to the same
	// base-is-not-HEAD rule the gate applies to the witness's head token. An
	// unresolvable HEAD fails closed.
	head, herr := resolveCommit(root, "HEAD")
	if herr != nil || !isObjectID(head) {
		return "", "", fmt.Errorf("%s %q is refused: HEAD could not be resolved, so the base cannot be shown to differ from it", flag, v)
	}
	// A HEAD base for a brief outside the root keeps its own reason (no --base
	// can fix it), so it is asked before the shared binding, which refuses the
	// same base for being the head.
	if why := baseHeadOutsideBrief(root, briefPath, full); why != "" {
		return "", "", fmt.Errorf("%s %q is refused: %s", flag, v, why)
	}
	ancestry, held := failFirstBaseProblem(root, briefPath, full, deliveringFull, mb, head)
	if why := ancestry + held; why != "" {
		return "", "", fmt.Errorf("%s %q is refused: %s", flag, v, why)
	}
	return full, deliveringFull, nil
}

// baseHeadOutsideBrief returns the reason a same-repository base is refused
// because it is HEAD while the brief does not resolve under root, and "" when
// that rule does not apply. With the brief outside the clone no tracked file
// ties the base to the brief, and at HEAD the base rows run on the changed
// tree: a green says nothing and a red (a git-ignored file only this checkout
// holds is absent from the base worktree) would be false credit. This is the
// same-repository arm of ruling A on #5544, which the cross-repository
// resolver applies as its "HEAD itself" refusal. An unresolvable HEAD refuses.
func baseHeadOutsideBrief(root, briefPath, base string) string {
	if _, resolved := briefRelPath(root, briefPath); resolved {
		return ""
	}
	head, err := resolveCommit(root, "HEAD")
	if err != nil || !isObjectID(head) {
		return "the brief does not resolve under this clone and HEAD cannot be resolved, so the base cannot be shown to differ from it"
	}
	if base != head {
		return ""
	}
	return "the base is HEAD itself (" + head + ") and the brief does not resolve under this clone: the base rows would run on the changed tree and cannot show it failing, and no other base is accepted for a brief outside the root, so no --base can fix this; run from a clone whose origin/main does not yet hold the change, or on a cross-repository admission"
}

// ffShort is the witness-length prefix of a commit id.
func ffShort(s string) string {
	if len(s) > treeSHALen {
		return s[:treeSHALen]
	}
	return s
}

// failFirstBaseProblem is the one base binding the runner and the closure gate
// share (medici-finance/assay#2721, option 2; ruling A,
// medici-finance/assay#5544). head is the head the base run is compared with:
// the runner passes HEAD's full id, the gate the witness's recorded head
// token. It returns the ancestry problem and the brief-held problem, each ""
// when that half holds:
//   - a base that is the head itself is refused on every arm: a red there is
//     not a red without the change (after a merge the merge-base IS HEAD, so
//     the default base and --base HEAD both land here; name the delivering
//     commit instead);
//   - with no delivering commit, the base must be the merge-base itself
//     (commitIsMergeBase); the brief-held rule then holds trivially, and is
//     still asked so a stand-in merge-base cannot skip it;
//   - with one, the delivering commit must be HEAD or an ancestor of HEAD, the
//     base must be exactly its first parent, and the delivering commit must be
//     the merge-base or an ancestor of it, so it is on the default branch's
//     history and not merely on HEAD's (a commit merged into an Evidence branch
//     with `-s ours` is refused); the brief must be held by the base or by the
//     delivering commit (a brief its own delivering change added stays
//     closable after merge).
//
// What the code does not prove: an Evidence branch cut from main after the
// merge has a merge-base that already holds the change but is not HEAD, so a
// witness recording that base with no delivering commit is accepted. Which
// commit delivered the change is the verifier's attestation; the verify-desk
// procedure requires --delivering-commit after a merge.
func failFirstBaseProblem(root, briefPath, base, delivering, mergeBase, head string) (ancestry, held string) {
	if sameCommitID(base, head) {
		return "the base is the head the row ran on (" + ffShort(base) + "), so a red there is not a red without the change; after a merge the merge-base is HEAD itself, so pass --delivering-commit <the commit that delivered the change>", ""
	}
	if delivering == "" {
		if ok, why := commitIsMergeBase(root, base, mergeBase); !ok {
			return why, ""
		}
		return "", briefHeldAtBase(root, briefPath, base, mergeBase)
	}
	d, parent, why := deliveringParent(root, delivering)
	if why != "" {
		return "the delivering commit " + delivering + " is refused: " + why, ""
	}
	if b, why := witnessCommit(root, base); why != "" || b != parent {
		if why == "" {
			why = "its first parent is " + ffShort(parent)
		}
		return "it is not the parent of the delivering commit " + ffShort(d) + " (" + why + ")", ""
	}
	if ok, why := commitIsAncestor(root, d, mergeBase); !ok {
		return "the delivering commit " + ffShort(d) + " is refused: " + why + "; a delivering commit must be on the default branch's history, not only on HEAD's", ""
	}
	return "", briefHeldForDelivery(root, briefPath, parent, d)
}

// sameCommitID reports whether two commit ids (full or abbreviated, as a
// witness records them; a head token's +dirty/+unknown suffix ignored) name
// the same commit: both hex, at least 7 digits, one a prefix of the other.
func sameCommitID(a, b string) bool {
	if i := strings.IndexByte(b, '+'); i >= 0 {
		b = b[:i]
	}
	if !hexSHARe.MatchString(a) && !isObjectID(a) || !hexSHARe.MatchString(b) && !isObjectID(b) {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return strings.HasPrefix(b, a)
}

// briefHeldForDelivery is the brief-held rule for a witness that records its
// delivering commit: the base (its parent) or the delivering commit itself must
// hold the brief file at its current path. A brief the delivering change added
// is held by the delivering commit, so its base, the tree from before the
// brief existed (the root commit included), is accepted: the disclosed F8
// widening. A delivering commit from before the brief existed holds it at
// neither and is refused. It fails closed when the brief path does not resolve.
func briefHeldForDelivery(root, briefPath, base, delivering string) string {
	rel, resolved := briefRelPath(root, briefPath)
	if !resolved {
		return "the brief path does not resolve under this clone, so neither the base nor the delivering commit can be shown to hold it"
	}
	if pathHeldAt(root, base, rel) || pathHeldAt(root, delivering, rel) {
		return ""
	}
	return "neither the base nor the delivering commit " + ffShort(delivering) + " holds " + rel + ", so the Verify rows did not exist on either tree and a red there is not about this change (name the commit that delivered the change, after the brief existed)"
}

// failFirstCrossRepoBaseRev resolves the base for a cross-repository (version
// 2 receipt) run, where root is the deliverable repository and the brief lives
// in the tracking repository. A deliverable commit never holds the tracking
// brief, so briefHeldAtBase, the same-repository lower bound, cannot apply.
// In its place the base is bound EXACTLY (driver ruling A on #5544): it must
// be the deliverable merge-base of HEAD and origin/main and nothing else. An
// ancestor of it would predate the change (back to the root commit, where
// every row reds for unrelated reasons); a later commit would carry part of
// it. When that merge-base cannot be resolved the run is refused, with or
// without --base: there is no degraded arm. When it is HEAD itself (a
// post-merge clone, or the container, whose imported history anchors
// origin/main to the admitted source) the run is refused too: the base rows
// would run on the changed tree, so a green there says nothing and a red
// (an ignored file only the home holds) would be false credit. Every refusal
// comes before any row runs. Callers pick this only on an admitted version 2
// receipt, never because of where the brief file sits.
func failFirstCrossRepoBaseRev(root, rev string) (string, error) {
	if strings.HasPrefix(rev, "-") {
		return "", fmt.Errorf("--base %q is not a revision", rev)
	}
	mb := failFirstMergeBase(root)
	if mb == "" {
		return "", errors.New("a cross-repository base must be the deliverable merge-base of HEAD and origin/main exactly, and that merge-base cannot be resolved in the deliverable clone (fetch origin/main there); refusing rather than accept an unbounded base")
	}
	head, err := resolveCommit(root, "HEAD")
	if err != nil || !isObjectID(head) {
		return "", errors.New("a cross-repository base must be the deliverable merge-base of HEAD and origin/main exactly, and HEAD cannot be resolved in the deliverable clone; refusing")
	}
	if mb == head {
		return "", fmt.Errorf("the deliverable merge-base of HEAD and origin/main is HEAD itself (%s): origin/main already holds this change, so the base rows would run on the changed tree and cannot show it failing. A cross-repository run accepts no other base, so no --base can fix this; run from a deliverable clone whose HEAD is the delivering change and whose origin/main does not yet hold it (binding the base to the delivering change is #2721)", head)
	}
	if rev == "" {
		return mb, nil
	}
	full, err := resolveCommit(root, rev)
	if err != nil || !isObjectID(full) {
		return "", fmt.Errorf("--base %q names no commit in this clone", rev)
	}
	if full != mb {
		return "", fmt.Errorf("--base %q is refused: a cross-repository base must be the deliverable merge-base %s exactly (an ancestor of it predates the change; a later commit carries part of it)", rev, mb)
	}
	return full, nil
}

// pathHeldAt reports whether rev's tree holds the file rel (a slash path from
// the repository root). A package var so tests can stand in for git.
var pathHeldAt = func(root, rev, rel string) bool {
	_, err := gitOut(root, "cat-file", "-e", rev+":"+rel)
	return err == nil
}

// canonicalPath makes p absolute and resolves symlinks when it can (a macOS
// /tmp is /private/tmp), so two spellings of one file compare equal.
func canonicalPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

// briefHeldAtBase is the in-code half of the fail-first base binding: a base
// older than the brief is refused, so the repository's root commit (or any
// commit from before the brief was authored) cannot stand in for "the tree
// without this change". It returns "" when the base is acceptable and the
// reason otherwise.
//
// The rule has two arms and no exemption:
//   - the merge-base holds the brief file at its current path: the chosen base
//     must hold it too (any ancestor from the brief's creation up to the
//     merge-base passes);
//   - the merge-base does NOT hold it there (the brief was created, renamed or
//     moved on this branch, its path does not resolve under the root, or the
//     probe failed): no ancestor can be shown to hold the brief, so the only
//     base accepted is the merge-base itself. The check fails closed.
//
// With no delivering commit recorded the base must also be the merge-base
// itself (failFirstBaseProblem), so this rule is defence in depth there; a
// witness that records one is held by briefHeldForDelivery instead.
func briefHeldAtBase(root, briefPath, base, mergeBase string) string {
	if mergeBase == "" {
		return ""
	}
	rel, resolved := briefRelPath(root, briefPath)
	if resolved && pathHeldAt(root, mergeBase, rel) {
		if pathHeldAt(root, base, rel) {
			return ""
		}
		return "the base predates the brief: it does not hold " + rel + ", which the merge-base does, so the Verify rows did not exist on that tree and a red there is not about this change (use the default base, or --delivering-commit <the commit that delivered the change>)"
	}
	if sameCommit(root, base, mergeBase) {
		return ""
	}
	what := "the brief path does not resolve under this clone"
	if resolved {
		what = "the merge-base does not hold " + rel + " (the brief was created, renamed or moved on this branch, or the probe failed)"
	}
	return "the base cannot be shown to hold the brief: " + what + ", so no ancestor of the merge-base can be shown to hold it and only the merge-base itself is accepted as the base (use the default base)"
}

// briefRelPath returns the brief's slash path relative to the repository root,
// and false when it does not resolve to a file inside the root.
func briefRelPath(root, briefPath string) (string, bool) {
	if briefPath == "" {
		return "", false
	}
	rel, err := filepath.Rel(canonicalPath(root), canonicalPath(briefPath))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// sameCommit reports whether rev names the commit mergeBase names. An
// unresolvable rev is not the same commit (fail closed).
func sameCommit(root, rev, mergeBase string) bool {
	if rev == "" || mergeBase == "" {
		return false
	}
	if rev == mergeBase {
		return true
	}
	full, err := resolveCommit(root, rev)
	if err != nil || !isObjectID(full) {
		return false
	}
	return full == mergeBase
}

// runFailFirstBase checks base out into a temporary detached worktree, runs
// the risky rows there under the same sandbox mode and the same CI flag as the
// head run (a row --ci skips at head is skipped at base too, and recorded
// not-selected), and removes the worktree. Rows not in risky are recorded not-selected and never run.
func runFailFirstBase(plan shellPlan, sandbox, root, base string, rows []verifyRow, risky map[string]bool, timeout time.Duration, ci bool, logs ...*baseOutputLog) (map[string]failFirst, error) {
	short := base
	if len(short) > treeSHALen {
		short = short[:treeSHALen]
	}
	out := map[string]failFirst{}
	var sel []verifyRow
	cmdOf, shellOf := map[string]string{}, map[string]string{}
	for _, r := range rows {
		cmdOf[r.ID], shellOf[r.ID] = r.Command, r.Shell
		out[r.ID] = failFirst{State: baseNotSelected, Exit: -1}
		if risky[r.ID] {
			sel = append(sel, r)
		}
	}
	if len(sel) == 0 {
		return out, nil
	}
	tmp, err := os.MkdirTemp("", "verifyrun-base-")
	if err != nil {
		return nil, err
	}
	wt := filepath.Join(tmp, "tree")
	defer func() {
		_, _ = gitOut(root, "worktree", "remove", "--force", wt)
		_ = os.RemoveAll(tmp)
	}()
	if _, err := gitOut(root, "worktree", "add", "--detach", "--quiet", wt, base); err != nil {
		return nil, fmt.Errorf("checking out the base %s: %w", short, err)
	}
	var retained *baseOutputLog
	var captureErr error
	if len(logs) > 0 && logs[0] != nil {
		retained = logs[0]
		plan.captureOutput = func(id string, output []byte) error {
			captureErr = retained.record(id, output)
			return captureErr
		}
	}
	for _, w := range runWitnessesSandboxed(plan, sandbox, wt, sel, "", "", "", "", timeout, ci) {
		f := failFirst{Base: short, Exit: w.Exit}
		switch w.State {
		case stateSkipped:
			out[w.ID] = failFirst{State: baseNotSelected, Exit: -1}
			continue
		case statePass:
			f.State = evaluation.BaseProofState(evaluation.BaseMatch)
		case stateFail:
			f.State = executedFailure(root, base, cmdOf[w.ID], w.ID, f)
			if f.State == baseUnproven && absentAtBase(root, base, shellOf[w.ID], cmdOf[w.ID]) {
				f.State = evaluation.BaseProofState(evaluation.BaseRequiredAbsent)
			}
		default:
			f.State = baseUnproven
			// #7516: a row whose pass needs the PASS line of a test the base
			// tree does not name cannot pass there, whatever stopped it running.
			if absentAtBase(root, base, shellOf[w.ID], cmdOf[w.ID]) {
				f.State = evaluation.BaseProofState(evaluation.BaseRequiredAbsent)
			}
		}
		if retained != nil && (f.State == baseRed || f.State == baseGreen || (w.State == stateFail && f.State == baseUnproven)) {
			if record, ok := retained.rows[w.ID]; ok {
				f.OutputDigest, f.LogName = record.digest, record.name
			}
		}
		out[w.ID] = f
	}
	if captureErr != nil {
		return nil, fmt.Errorf("retaining base primary output: %w", captureErr)
	}
	return out, nil
}

// foldFailFirst reports each row's base verdict on the console and folds the
// fail-first outcome into the exit code: a risk-bearing row that is green at
// base and passes at head is non-discriminating (exit 1, the row is a defect);
// one that could not run at base is unproven (exit 2, nobody has the answer).
//
// crossRepo picks the hint: a same-repository run can name the delivering
// commit after a merge, a cross-repository one accepts only the deliverable
// merge-base.
func foldFailFirst(ws []witness, ff map[string]failFirst, risky map[string]bool, worst int, crossRepo bool, stdout *os.File) int {
	hint := "if the change is already merged, pass --delivering-commit <the commit that delivered it>"
	if crossRepo {
		hint = "a cross-repository run accepts only the deliverable merge-base as its base, so strengthen the row until it fails there"
	}
	for _, w := range ws {
		f, ok := ff[w.ID]
		if !ok || f.State == baseNotSelected || w.State == stateSkipped {
			continue
		}
		switch {
		case f.State == baseGreen && w.State == statePass:
			fmt.Fprintf(stdout, "row %s: non-discriminating — green at base %s and pass at head; it passes with or without the change (%s)\n", w.ID, f.Base, hint)
			if risky[w.ID] && worst == verifyrunExitPass {
				worst = verifyrunExitFail
			}
		case f.Comparison != "":
			_, _ = fmt.Fprintf(stdout, "row %s: original base %s was %s; comparison retained, independent closure required\n", w.ID, f.Base, f.Historical)
			if risky[w.ID] {
				worst = verifyrunExitCouldNot
			}
		case f.State == baseUnproven:
			fmt.Fprintf(stdout, "row %s: unproven at base %s — the row could not run there, so it was never shown to fail\n", w.ID, f.Base)
			if risky[w.ID] {
				worst = verifyrunExitCouldNot
			}
		case f.State == baseRed:
			fmt.Fprintf(stdout, "row %s: fail-first — red at base %s, %s at head\n", w.ID, f.Base, w.State)
		case f.State == baseAbsent:
			_, _ = fmt.Fprintf(stdout, "row %s: fail-first — absent at base %s: the row could not run there, but it needs the PASS line of a test that base does not name, so it cannot pass there; %s at head\n", w.ID, f.Base, w.State)
		}
	}
	return worst
}

// A failed command is insufficient. A missing Go package, an unavailable
// tool, the audit's exit 2 or an empty log never supplies a red witness.
func adoptBaseFailure(id string, f failFirst, output []byte, base adoptFacts) bool {
	if f.State != baseRed || f.OutputDigest == "" || f.LogName == "" || f.OutputDigest != "sha256:"+verifyTableSHA256(string(output)) {
		return false
	}
	if id == "10" {
		return base.readable && !base.coordinator && !base.gate && f.Exit == 42 && len(output) == 0
	}
	if f.Exit != 1 {
		return false
	}
	// This delivery's pinned commands test named refresh behaviours. A
	// setup failure or the failure of an unrelated test proves nothing.
	tests := map[string]string{"1": "JoinedFlow", "2": "SharedGate", "3": "FailureBackoff", "4": "ScopeEpochs", "5": "FairBudgets", "6": "WaiterCancel", "7": "GateFence", "8": "Boundary", "11": "ReleaseAuthority"}
	for _, l := range strings.Split(string(output), "\n") {
		if id == "12" && strings.Contains(l, ": forbidden import ") && strings.Contains(l, adoptRefreshDir+"/") {
			return true
		}
		for row, name := range tests {
			if (row == id || id == "9") && strings.HasPrefix(l, "--- FAIL: TestRefresh"+name+" (") {
				return true
			}
		}
	}
	return false
}

func adoptBaseEvidence(ff map[string]failFirst, logs *baseOutputLog, root, source string) error {
	if logs == nil || len(ff) != 12 {
		return fmt.Errorf("all twelve recorded base outputs required")
	}
	base, err := adoptTreeFacts(root, adoptParent)
	if err != nil {
		return err
	}
	head, err := adoptTreeFacts(root, source)
	if err != nil || !head.readable || !head.coordinator || !head.gate {
		return fmt.Errorf("production control unavailable at head")
	}
	for i := 1; i <= 12; i++ {
		id := strconv.Itoa(i)
		f := ff[id]
		if f.State != baseRed {
			continue
		}
		b, err := logs.dir.ReadFile(f.LogName)
		if err != nil || !adoptBaseFailure(id, f, b, base) {
			ff[id] = failFirst{Base: f.Base, Exit: -1, State: baseUnproven}
		}
	}
	return nil
}

// Parent evidence is never inferred from a faulted delivery.
func controlParent(base, head adoptFacts, b, h controlLog) bool {
	return base.readable && !base.coordinator && !base.gate && head.readable && head.coordinator && head.gate &&
		b.Step.Row == 10 && b.Step.Side == "base" && b.Step.Command == adoptControl && b.Step.Tree == adoptParent && b.Exit == 42 && len(b.Stdout)+len(b.Stderr) == 0 &&
		h.Step.Row == 10 && h.Step.Side == "head" && h.Step.Command == adoptControl && h.Exit == 0 && len(h.Stderr) == 0 && regexp.MustCompile(`(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, [0-9]+ brief\(s\) claiming nothing$`).Match(h.Stdout) && !strings.Contains(strings.ToLower(string(h.Stdout)), "could-not-check")
}
