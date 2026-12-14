package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ----- register integrity (Task 6 — re-homed anti-falsification guarantee) -----

// registerIntegrityProblems replaces the old registerSequenceProblems (contiguous-
// numbering gap/dup check on the single-file registers). The new check:
//   - Flags duplicate ids across per-entry files.
//   - Flags any register entry file that has ever existed on main (per git history)
//     but is absent from the working tree — a deletion where only a tombstone
//     (disposition: rejected / resolved: yes) is allowed (F-05/F-08 lineage).
func registerIntegrityProblems(root string) []string {
	return registerMsgs(registerIntegrityEntries(root))
}

// registerProblem pairs a register-integrity PROBLEM message with the register
// entry file(s) it concerns. It exists so the PR-side gate (`--lint --changed`)
// can path-scope this check the same way the DAR/product-scope checks already
// honour --changed: a problem whose owning file the diff actually touches stays
// a hard PROBLEM, while a pre-existing main-side defect on a file the diff never
// changed demotes to a NOTICE. That removes the cross-PR coupling whereby one
// unrelated register defect on main hard-failed every open PR that touched
// docs/streams/** and stayed red until the unrelated defect was fixed. See
// registerIntegrityScoped.
//
// paths are repo-relative, slash-form register entry file paths — or a
// directory prefix ending in "/" for a whole-subdir fault. EMPTY paths means
// the problem is not attributable to a specific changed file (a read error, a
// degraded check) and is therefore NEVER scoped away: it fails closed and stays
// a PROBLEM on every run, changed-set or not.
type registerProblem struct {
	msg   string
	paths []string
}

// registerMsgs projects the messages out of a structured problem list, in
// order — the flat form the whole-tree callers and the existing tests consume.
func registerMsgs(ps []registerProblem) []string {
	if len(ps) == 0 {
		return nil // preserve the nil-vs-empty distinction leaf callers assert on
	}
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.msg)
	}
	return out
}

// intakeRelPath renders an intake file location as a repo-relative, slash-form
// path (e.g. docs/streams/intake/new/2026-07-08-x.md).
func intakeRelPath(loc intakeFileLoc) string {
	return "docs/streams/intake/" + intakeFileLabel(loc)
}

// intakeIDToPaths indexes every intake entry file by its frontmatter id →
// repo-relative path(s). A duplicate id (two files claiming it) appears under
// both, so a duplicate-id problem is attributed to every file that carries it.
func intakeIDToPaths(root string) map[string][]string {
	out := map[string][]string{}
	for _, loc := range listIntakeFiles(root) {
		raw, err := os.ReadFile(filepath.Join(loc.Dir, loc.Name))
		if err != nil {
			continue
		}
		if id := extractIDFromYAMLFrontmatter(raw); id != "" {
			out[id] = append(out[id], intakeRelPath(loc))
		}
	}
	return out
}

// findingIDToPaths is the findings-register counterpart of intakeIDToPaths.
func findingIDToPaths(root string) map[string][]string {
	out := map[string][]string{}
	dir := filepath.Join(root, "docs", "streams", "findings")
	files, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") || f.Name() == "README.md" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			continue
		}
		if id := extractIDFromYAMLFrontmatter(raw); id != "" {
			out[id] = append(out[id], "docs/streams/findings/"+f.Name())
		}
	}
	return out
}

// normalizeChangedPath renders a --changed line as a slash-form, repo-relative
// path comparable to the owning paths above (dropping a leading "./").
func normalizeChangedPath(p string) string {
	return strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "./")
}

// registerPathInScope reports whether a register problem owning `paths` is in
// scope for a diff whose (normalized) changed set is `set`/`list`. Empty paths
// → always in scope (fail-closed). An owning path ending in "/" is a directory
// prefix and matches any changed path beneath it; otherwise it is an exact
// file match.
func registerPathInScope(paths []string, set map[string]bool, list []string) bool {
	if len(paths) == 0 {
		return true
	}
	for _, op := range paths {
		if strings.HasSuffix(op, "/") {
			for _, c := range list {
				if strings.HasPrefix(c, op) {
					return true
				}
			}
			continue
		}
		if set[op] {
			return true
		}
	}
	return false
}

// registerIntegrityScoped is the --lint entry point for the register-integrity
// check. With NO changed set (a full-tree / main-side regen run) it behaves
// exactly as before: every problem is a hard PROBLEM. With a --changed set (the
// PR-side gate) it partitions: a problem whose owning register file the diff
// introduces or touches stays a PROBLEM; a pre-existing defect on a file the
// diff never changed demotes to a NOTICE (surfaced, never silently dropped),
// because that defect is already red on main's own status-regen, which owns it.
//
// This deliberately does NOT weaken the gate for the case it exists for: a PR
// that adds or edits a defective register entry lands that file in the changed
// set, so its defect is still a hard PROBLEM. Only defects on paths OUTSIDE the
// changed set — which this PR cannot have introduced — are exempted.
func registerIntegrityScoped(root string, changed []string) (problems, notices []string) {
	entries := registerIntegrityEntries(root)
	if len(changed) == 0 {
		return registerMsgs(entries), nil
	}
	set := make(map[string]bool, len(changed))
	list := make([]string, 0, len(changed))
	for _, c := range changed {
		n := normalizeChangedPath(c)
		if n == "" {
			continue
		}
		if !set[n] {
			set[n] = true
			list = append(list, n)
		}
	}
	for _, e := range entries {
		if registerPathInScope(e.paths, set, list) {
			problems = append(problems, e.msg)
		} else {
			notices = append(notices, "pre-existing register defect on a path outside this PR's --changed set (owned by main's status-regen, not introduced by this diff — fix it on main): "+e.msg)
		}
	}
	return problems, notices
}

// registerIntegrityEntries is the register-integrity check body, producing every
// problem paired with the register entry file(s) it concerns (see
// registerProblem / registerIntegrityScoped). registerIntegrityProblems flattens
// this to the historical []string form; the scoped gate consumes the paths.
//
// registerIntegrityProblems replaces the old registerSequenceProblems (contiguous-
// numbering gap/dup check on the single-file registers). The check:
//   - Flags duplicate ids across per-entry files.
//   - Flags any register entry file that has ever existed on main (per git history)
//     but is absent from the working tree — a deletion where only a tombstone
//     (disposition: rejected / resolved: yes) is allowed (F-05/F-08 lineage).
func registerIntegrityEntries(root string) []registerProblem {
	var problems []registerProblem
	intakeIdx := intakeIDToPaths(root)
	add := func(msg string, paths ...string) {
		problems = append(problems, registerProblem{msg: msg, paths: paths})
	}

	// intake duplicate-id check
	intakeEntries, err := parseIntakeDir(root)
	if err != nil {
		return []registerProblem{{msg: fmt.Sprintf("register integrity: reading intake: %v", err)}}
	}
	if dups := duplicateIDs(entriesToKeyed(intakeEntries)); len(dups) > 0 {
		for _, d := range dups {
			add(fmt.Sprintf("intake register: duplicate id %s (two or more per-entry files claim this id)", d), intakeIdx[d]...)
		}
	}

	// intake field-quality checks: unparseable dates and missing disposition key
	// are a lint problem — they make the untriaged-age alarm partially blind.
	intakeDir := filepath.Join(root, "docs", "streams", "intake")
	for _, e := range intakeEntries {
		// date parse check: a malformed date makes an entry permanently age-invisible
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(e.Date)); err != nil {
			add(fmt.Sprintf(
				"intake register: %s: unparseable date %q — age not computable; fix the date: field",
				e.ID, e.Date), intakeIdx[e.ID]...)
		}
		// triage-stamp check (desk-supervision/33): a present triaged / triaged-by /
		// triager-tier must be valid. triaged-by is checked for MEMBERSHIP in the closed
		// role set, never against a pattern — the register is committed, and a pattern that
		// admits a role slug admits a person's login too.
		for _, msg := range intakeStampProblems(e) {
			add(msg, intakeIdx[e.ID]...)
		}
	}

	// disposition-key check: parse each raw file's frontmatter and look for the
	// "disposition" YAML key directly — after the parser defaults an absent key
	// to "new", the frontmatter is invisible to the alarm but the source is
	// still incomplete. This used to raw-substring-scan the frontmatter text for
	// "\ndisposition:", which is only safe if the fence
	// split it operates on is itself reliable; parsing the key structurally
	// via splitFrontmatter + yaml.Unmarshal removes that fragility outright —
	// no text scan, no risk of matching a line that merely starts with
	// "disposition:" inside a body/code-fence example.
	//
	// issue-loop/15: walks root-level PLUS the five known disposition subdirs
	// (listIntakeFiles), not just the flat root — a split-layout repo's
	// entries live one level deeper and must not go unchecked.
	for _, loc := range listIntakeFiles(root) {
		raw, err := os.ReadFile(filepath.Join(loc.Dir, loc.Name))
		if err != nil {
			continue
		}
		fm, _, err := splitFrontmatter(string(raw))
		if err != nil {
			continue // malformed frontmatter is reported by the field-quality/parse checks elsewhere
		}
		var keys map[string]any
		if err := yaml.Unmarshal([]byte(fm), &keys); err != nil {
			continue
		}
		if _, ok := keys["disposition"]; !ok {
			// Extract the ID from the frontmatter for the problem message
			var entry intakeEntry
			if err := yaml.Unmarshal([]byte(fm), &entry); err != nil || entry.ID == "" {
				continue
			}
			add(fmt.Sprintf(
				"intake register: %s: missing disposition key — add 'disposition: new' (or another valid disposition) to the frontmatter",
				entry.ID), intakeRelPath(loc))
		}
	}

	// dir↔disposition mismatch check (issue-loop/15): a file living under a
	// known subdir whose disposition maps to a DIFFERENT subdir is a
	// PROBLEM — e.g. a `disposition: new` file sitting in completed/. Root-
	// level files (flat-layout compat, Subdir == "") are not checked here;
	// their placement carries no disposition claim. A disposition value with
	// no defined subdir mapping (intakeSubdirForDisposition's ok == false) is
	// a separate quality concern already covered elsewhere and is not
	// double-reported here.
	for _, e := range intakeEntries {
		if e.Subdir == "" {
			continue
		}
		expected, ok := intakeSubdirForDisposition(e.Disposition)
		if !ok || expected == e.Subdir {
			continue
		}
		add(fmt.Sprintf(
			"intake register: %s: file under intake/%s/ but disposition %q maps to intake/%s/ — dir↔disposition mismatch (issue-loop/15)",
			e.ID, e.Subdir, e.Disposition, expected), intakeIdx[e.ID]...)
	}

	// unknown-subdir check (issue-loop/15): any directory directly under
	// intake/ whose name is not one of the five known disposition subdirs is
	// a PROBLEM, not a silent skip — parseIntakeDir/listIntakeFiles never
	// descend into it, so an entry filed there is otherwise invisible to
	// every other check in this file. Owning path is the subdir prefix, so a
	// changed-set-scoped run flags it only when the diff touches that subdir.
	if topLevel, err := os.ReadDir(intakeDir); err == nil {
		known := make(map[string]bool, len(intakeKnownSubdirs))
		for _, s := range intakeKnownSubdirs {
			known[s] = true
		}
		for _, d := range topLevel {
			if !d.IsDir() || known[d.Name()] {
				continue
			}
			add(fmt.Sprintf(
				"intake register: unknown subdir intake/%s/ — must be one of new, decision-needed, watching, completed, rejected (issue-loop/15)",
				d.Name()), "docs/streams/intake/"+d.Name()+"/")
		}
	}

	// findings duplicate-id check
	findingIdx := findingIDToPaths(root)
	findingEntries, err := parseFindingsDir(root)
	if err != nil {
		return append(problems, registerProblem{msg: fmt.Sprintf("register integrity: reading findings: %v", err)})
	}
	if dups := duplicateIDs(entriesToKeyed(findingEntries)); len(dups) > 0 {
		for _, d := range dups {
			add(fmt.Sprintf("findings register: duplicate id %s (two or more per-entry files claim this id)", d), findingIdx[d]...)
		}
	}

	// file-presence-vs-git-history check: any entry file ever added on main
	// that is now absent from the working tree is a tombstone-not-delete
	// violation. Only meaningful in a git checkout; silently skip otherwise.
	// The deleted path is itself the owning path (a deletion shows in the diff
	// as the removed path), so a PR that deletes a landed entry still fails.
	if deleted := deletedRegisterFiles(root); len(deleted) > 0 {
		for _, d := range deleted {
			add(fmt.Sprintf("register entry removed (tombstone-not-delete): %s — a register entry file that was landed as of the merge-base with origin/main has been deleted; withdraw in-place (disposition: rejected or resolved: yes), never delete the file", d), normalizeChangedPath(d))
		}
	}

	// in-place field-gutting check: deleting a
	// whole entry is caught above, but silently GUTTING the load-bearing fields
	// of a finding that survives in the tree is the same falsification by a
	// subtler route. Fires as a HARD problem unless a verified-human anchor
	// authorizes it. Each gutting is attributed to the finding file it mutates.
	problems = append(problems, guttedRegisterFieldsEntries(root)...)

	// bounded-park schema check (statusgen/06): a park (any parked-* field set)
	// must carry all three fields — parked-until (a parseable bounded expiry),
	// parked-by (human:<name> authority), parked-reason — or it silences the
	// standing alarm without a bounded, attributed, reasoned decision. Read error
	// here is already surfaced above as could-not-check, so a failed re-parse just
	// skips this check rather than double-reporting. Each malformed park is
	// attributed to its finding file (parkFieldProblems run per-finding).
	if findings, ferr := parseFindings(root); ferr == nil {
		for _, f := range findings {
			for _, msg := range parkFieldProblems([]Finding{f}) {
				add(msg, findingIdx[f.ID]...)
			}
			// Effectiveness triple (iso-9001/03): all three keys or none.
			for _, msg := range effectivenessTripleProblems([]Finding{f}) {
				add(msg, findingIdx[f.ID]...)
			}
		}
	}

	// ID format validation: every entry must use either the new
	// slug form ([FI]-<slug>, 10-20 chars after prefix, [a-z0-9-]) or a
	// grandfathered legacy numeric form ([FI]-NN(-a)?). New entries using the
	// numeric form are a PROBLEM (regression to the counter).
	problems = append(problems, idFormatProblemsEntries(root)...)

	return problems
}

type keyedEntry interface {
	GetID() string
}

func (e intakeEntry) GetID() string  { return e.ID }
func (e findingEntry) GetID() string { return e.ID }

func entriesToKeyed[T keyedEntry](entries []T) []keyedEntry {
	out := make([]keyedEntry, len(entries))
	for i, e := range entries {
		out[i] = e
	}
	return out
}

func duplicateIDs(entries []keyedEntry) []string {
	seen := map[string]int{}
	for _, e := range entries {
		seen[e.GetID()]++
	}
	var dups []string
	for id, n := range seen {
		if n > 1 {
			dups = append(dups, id)
		}
	}
	sort.Strings(dups)
	return dups
}

// deletedRegisterFiles returns register entry file paths (relative to repo root)
// that were landed as of the shared history with main but are absent from the
// working tree — a tombstone-not-delete violation. The "landed" cut is the
// MERGE-BASE of HEAD and origin/main, not HEAD and not origin/main's tip:
//   - a feature branch that ADDS a register file and then removes/renames it (a
//     correction of its own not-yet-landed work) is added AFTER the merge-base,
//     so it is NOT flagged;
//   - a file main gained AFTER the merge-base (a branch simply behind main that
//     hasn't merged yet) is likewise not in the merge-base history, so NOT
//     flagged;
//   - only a file that existed at the shared merge-base and is now gone from the
//     working tree — an actual deletion of landed history — fires.
//
// Falls back to HEAD when origin/main can't be resolved (main's own CI after the
// fetch/reset, where HEAD IS the authoritative tip, or a fixture with no remote).
// That fallback is STRICTER, not weaker, so the #2012 no-base ruling (item 3) does
// not refuse here: every add in HEAD's first-parent history counts as landed, a
// committed deletion still fires (TestDeletedNoBaseCommittedFires), and a branch's
// own add-then-delete over-fires rather than passing.
//
// "Landed" is measured on main's FIRST-PARENT line (--first-parent in the add
// enumeration below), so post-merge strictness holds regardless of squash vs
// merge: a squash collapses a branch's transient add+delete into
// nothing; a non-squash merge keeps both in main's full history but nets them to
// nothing along the merge commit's first-parent diff — so neither smuggles a
// never-landed entry into the "landed" set. A file only counts as landed once it
// appears in a first-parent main snapshot; deleting such a file fires. Scoping to
// the merge-base additionally relaxes the check for a branch deleting its OWN
// not-yet-landed add; it never weakens protection for anything landed on main.
//
// (Earlier this check ran WITHOUT --first-parent, on the theory that strictness
// held "regardless of squash vs merge" — that was false: a non-squash merge of a
// transient add+delete then fired a tombstone PROBLEM on main for branch-local
// churn that never landed. Scoping to the first-parent line is the fix.)
func deletedRegisterFiles(root string) []string {
	// Only meaningful in a git checkout.
	if _, err := os.Stat(filepath.Join(root, ".git")); os.IsNotExist(err) {
		return nil
	}

	// Cut at the merge-base of HEAD and origin/main: files added up to that
	// shared point are landed; files added on either side after it are not
	// violations. Fall back to HEAD when origin/main can't be resolved — the
	// exact ref, never a decoy git would read its full name as (mergeBaseExact).
	base := "HEAD"
	if mb := mergeBaseExact(root, remoteMainRef); mb != "" {
		base = mb
	}

	var deleted []string
	for _, dir := range []string{"docs/streams/intake", "docs/streams/findings"} {
		// Enumerate files ADDED on main's first-parent line up to the landed
		// merge-base. --first-parent is load-bearing: "landed" must mean
		// "appeared in a main first-parent snapshot", not "added in any ancestor
		// commit". Without it, a non-squash merge of a branch that ADDS a register
		// file and then deletes/renames it before merging smuggles that transient
		// add into main's full history; the file is absent from the tree, so the
		// check fires on main for a branch-local churn that was never a landed
		// entry (the escape this guards against). Along the merge's first-parent
		// diff the add+delete net to nothing, so it is correctly not counted.
		cmd := exec.Command("git", "-C", root, "log", "--diff-filter=A", "--first-parent",
			"--name-only", "--format=", base, "--", dir+"/")
		out, err := cmd.Output()
		if err != nil {
			continue // git unavailable or no history — skip
		}
		seen := map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			seen[line] = true
		}
		// T8: build a set of register IDs present in the current working tree,
		// so a RENAMED file (same ID, new path) is not flagged as deleted.
		// issue-loop/15: for the intake register this is id-IDENTITY, not
		// path-identity — a git mv between docs/streams/intake/ and any of
		// its five disposition subdirs (or between two subdirs) is a
		// disposition TRANSITION, not a delete, so the scan walks the SAME
		// set listIntakeFiles does (root + known subdirs), not just the flat
		// root. The findings register is unaffected (no subdir split;
		// Task 6, out of scope) and keeps the flat, single-level scan.
		idInTree := map[string]bool{}
		if dir == "docs/streams/intake" {
			for _, loc := range listIntakeFiles(root) {
				raw, readErr := os.ReadFile(filepath.Join(loc.Dir, loc.Name))
				if readErr != nil {
					continue
				}
				if id := extractIDFromYAMLFrontmatter(raw); id != "" {
					idInTree[id] = true
				}
			}
		} else {
			fsDir := filepath.Join(root, dir)
			if treeFiles, readErr := os.ReadDir(fsDir); readErr == nil {
				for _, f := range treeFiles {
					if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
						continue
					}
					raw, readErr := os.ReadFile(filepath.Join(fsDir, f.Name()))
					if readErr != nil {
						continue
					}
					id := extractIDFromYAMLFrontmatter(raw)
					if id != "" {
						idInTree[id] = true
					}
				}
			}
		}
		// Check each ever-added file against the working tree.
		for f := range seen {
			if _, err := os.Stat(filepath.Join(root, f)); err == nil {
				continue // still exists — not a deletion
			}
			// T8: the file is gone from its old path, but if a file with the
			// same register ID exists in the current tree, it was RENAMED —
			// not deleted. Parse the ID from the landed base tree.
			showOut, showErr := gitShowObject(root, base, f)
			if showErr == nil {
				landedID := extractIDFromYAMLFrontmatter(showOut)
				if landedID != "" && idInTree[landedID] {
					continue // rename: same ID exists at a new path — not a deletion
				}
			}
			deleted = append(deleted, f)
		}
	}
	sort.Strings(deleted)
	return deleted
}

// ----- in-place field-gutting guard -----

// registerLandedBase returns the git ref whose tree holds the LANDED version of a
// register entry: the merge-base of HEAD and origin/main (mirroring
// deletedRegisterFiles). The second return reports whether that merge-base
// actually resolved. When it did NOT, the returned base is "HEAD", and a mutation
// that is already COMMITTED would be compared against itself and pass — so a
// caller that gates on the result must not judge against it: the offline gutting
// guard refuses register transitions instead (#2012 ruling item 3), and the online
// lane fails closed on its own base. The merge-base is taken only from the exact
// remote-tracking ref (mergeBaseExact): with that ref absent, a decoy git would
// read its full name as is not a base, so it is unresolved too.
func registerLandedBase(root string) (base string, resolved bool) {
	if mb := mergeBaseExact(root, remoteMainRef); mb != "" {
		return mb, true
	}
	return "HEAD", false
}

// registerBaseFallbackNotices emits a NOTICE when the field-gutting guard did not
// run at all because the tree has NO .git directory (a `git archive` export) while
// there are findings to guard. guttedRegisterFields skips outright there — it has
// no ref to compare with, so nothing is silently compared against itself — but the
// guard still did not run, and a silent difference in which checks ran is what
// makes a differential lint comparison across two trees unsound.
//
// A real checkout whose exact origin/main does not resolve is NOT reported here
// any more. It used to be: the guard then fell back to base=HEAD, where a
// COMMITTED gutting is compared against itself and passes, and this NOTICE was
// the only signal. Under the #2012 ruling (item 3) that case fails CLOSED instead —
// guttedRegisterFieldsEntries returns a PROBLEM refusing the register transitions —
// so a CI lint job that stops fetching the base branch goes red rather than quiet.
func registerBaseFallbackNotices(root string) []string {
	// An unresolvable base in a real checkout is no longer a NOTICE: the guard
	// refuses register transitions there as a PROBLEM (guttedRegisterFieldsEntries,
	// #2012 ruling item 3). Only the no-.git case, where the guard is skipped
	// outright rather than compared against HEAD, is still reported here.
	if !hasNoGitDir(root) {
		return nil
	}
	cause := "this tree has no .git directory at all (e.g. a `git archive` export), so the guard could not read a landed base at all and was skipped entirely"
	// Only worth saying when there is actually a findings register to guard.
	n := findingsEntryCount(root)
	if n == 0 {
		return nil
	}
	return []string{fmt.Sprintf(
		"register field-gutting guard is running degraded: %s (%d finding entr%s affected). If this is CI, fetch origin/main before the lint step; if this is a git-archive export, lint a real worktree instead (`git worktree add`) for a result comparable to CI.",
		cause, n, map[bool]string{true: "y is", false: "ies are"}[n == 1])}
}

// findingsEntryCount returns how many findings-register entry files (.md directly
// under docs/streams/findings/) the tree at root holds; 0 when there is no such
// directory.
func findingsEntryCount(root string) int {
	files, err := os.ReadDir(filepath.Join(root, "docs", "streams", "findings"))
	if err != nil {
		return 0
	}
	n := 0
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
			n++
		}
	}
	return n
}

// guttedRegisterFields flags any finding entry whose LOAD-BEARING fields were
// mutated in place, relative to the version landed at the merge-base with
// origin/main, in a way that silently unblocks a brief the finding was demoting —
// unless a verified-human anchor authorizes the change.
//
// Three gutting shapes are caught. The first two are the original guard's; the third closes a
// hole found by the security review:
//   - resolved: no -> yes — flipping a finding resolved erases its brief demotion.
//   - affects: losing any entry (narrowed or emptied) — statusgen keys the
//     stale-knowledge block on affects, so dropping a stream/brief unblocks it.
//   - ack: non-empty -> empty — check() reads a THIRD load-bearing field. With a
//     well-formed ack, an unresolved finding on an in-progress/implemented brief
//     is a hard PROBLEM ("demote to todo (re-gate) or resolve the finding",
//     checks.go); with ack absent it degrades to a mere NOTICE ("awaits desk
//     ack"). Note the asymmetry that makes removal silent: CORRUPTING ack is
//     caught by the malformed-ack check, but that check is guarded by
//     `f.Ack != ""`, so REMOVING it is not caught anywhere else.
//
// The opposite moves (re-opening a finding, WIDENING affects, ADDING an ack) are
// never gutting — they add caution, not remove it — so they are not flagged.
//
// HARD GATE (human-gate lineage): a detected gutting is a lint PROBLEM
// unless the CURRENT entry carries a verified-human anchor in its frontmatter
// `authorized-by:` key (see authorizedByVerifiedHuman) — or, for a park add/extend,
// in its `parked-by:` key and only there (parkAuthorizedByVerifiedHuman). An unknown
// name or a bare agent-written justification does NOT authorize. A park added or
// extended past parkHorizonDays after the commit that sets it is a PROBLEM however
// it is authorized.
//
// That anchor is verified online at PR time only where a pull_request job runs
// `statusgen --corroborate --pr <pr>`; this offline check cannot tell whether one
// does, and a repo whose CI does not run it gets no online verification at all
// (TestCorroborateIsWiredIntoStatusgenWorkflow pins the wiring wherever a workflow
// carries it). Where it runs, it gates the anchor in TWO lanes: the stamp lane
// checks a human:<name> token ADDED in the PR diff, and the register-transition
// lane (corroborateRegisterTransitions, statusgen/06) re-derives every transition
// this function detects against the PR merge-base and requires a human named in
// the authorizing key to have ACTED on the PR (an APPROVED review or an approval
// comment from their own account) — so an anchor that was ALREADY on the entry
// before the PR, which adds no diff line for the stamp lane to see, cannot be
// reused to authorize a fresh gutting. The residual is stated here rather than omitted because a reader needs the gate's
// real reach: corroboration proves the human acted on the PR, not that they
// executed whatever deferred live check the sign-off MEANS, and — like --lint — it
// runs against the adopter-configured ASSAY_HUMAN_LOGIN_MAP, so an unmapped name is
// MISSING-CORROBORATION (fail-closed) rather than a pass. The ruling on
// I-corroborate-lint ALSO took a STRICTER arm for a different surface: the
// human-allowlist workflow is the sole permitted writer of the human:<name> stamp in
// the Verified/Reviewed cells of stream README tables, and --lint rejects that
// stamp added anywhere else. That arm deliberately does NOT govern this
// `authorized-by:` frontmatter key, whose design is precisely that a PR adds it — a
// blanket rule would forbid the token this gate depends on — which is exactly why
// the --corroborate wiring above is what closes the online-verification gap for it.
//
// What remains enforced meanwhile is not nothing: the gutting itself is detected
// against a merge-base the branch author cannot forge, which nothing did before, and
// removing caution now costs a deliberate, attributable line in the diff instead of
// a silent field edit a reviewer never sees. The residual is that the line is
// self-issuable — not that the detection is.
//
// The comparison base is measured with `git show <base>:<path>`: an entry absent at
// the base is a not-yet-landed add (not a mutation of landed history) and is
// skipped, and a deleted entry (absent from the working tree) is left to
// deletedRegisterFiles — this function never double-reports it. Only meaningful in
// a git checkout; skips otherwise (a tree with no .git is reported as a degraded
// NOTICE by registerBaseFallbackNotices). When the exact origin/main ref does not
// resolve to a merge-base in a real checkout, the guard fails CLOSED: it refuses
// register transitions with one PROBLEM rather than comparing the working tree
// against HEAD, which would pass any committed mutation (#2012 ruling item 3).
//
// Two further fail-opens are documented but NOT fixed here, both carried from the
// review:
//   - A branch whose merge-base PREDATES the finding sees `git show base:rel` fail
//     and skips. The backstop is git, not statusgen: main added that path after the
//     merge-base and the branch adds it too, so the merge is an add/add CONFLICT;
//     resolving it means merging origin/main, which advances the merge-base and
//     re-arms this guard on the next push.
//   - The INTAKE register gets no in-place guard: this scans findings only.
//     Intake entries have the deletion/tombstone guard (deletedRegisterFiles) but
//     an in-place `disposition:` flip is not caught. Intake disposition drives only
//     NOTICE-level output (untriaged-age alarm, decision-issue notice), so no hard
//     gate is bypassed — an asymmetry, not a hole.
func guttedRegisterFields(root string) []string {
	return registerMsgs(guttedRegisterFieldsEntries(root))
}

// guttedRegisterFieldsEntries is guttedRegisterFields' structured form: each
// detected gutting paired with the finding file it mutates, so the --changed
// gate can tell a gutting THIS PR makes (that file in the changed set) from a
// pre-existing one on a finding the diff never touched.
func guttedRegisterFieldsEntries(root string) []registerProblem {
	// Only meaningful in a git checkout.
	if _, err := os.Stat(filepath.Join(root, ".git")); os.IsNotExist(err) {
		return nil
	}
	base, resolved := registerLandedBase(root)
	if !resolved {
		// No-base fails CLOSED (#2012 ruling, item 3; #1855 F3). Without the exact
		// landed base the only comparison left is the working tree against HEAD,
		// which compares a COMMITTED transition with itself and passes it. So the
		// transitions are refused outright rather than judged against HEAD. Only
		// worth saying when there is a findings register to guard. No path: this
		// is not attributable to one changed file, so --changed never scopes it
		// away.
		if n := findingsEntryCount(root); n > 0 {
			problems := []registerProblem{{msg: fmt.Sprintf(
				"register transitions refused (fail-closed): the exact ref %s could not be resolved to a merge-base with HEAD, so the %d findings-register entr%s cannot be compared with the version landed at the merge-base, and a committed resolve/affects/ack/park change would compare with itself and pass. Fetch the base branch into %s (actions/checkout fetch-depth: 0, or `git fetch origin main`) and re-run; a `git archive` export or a clone with no origin remote cannot pass this check.",
				remoteMainRef, n, map[bool]string{true: "y", false: "ies"}[n == 1], remoteMainRef)}}
			return problems
		}
		return nil
	}

	var problems []registerProblem
	for _, tr := range registerFieldTransitions(root, base) {
		// The park horizon binds whoever authorizes the park: a parked-until past
		// it is a PROBLEM on its own, authorized or not (#2012 ruling, item 1).
		if tr.horizon != "" {
			problems = append(problems, registerProblem{
				msg: fmt.Sprintf(
					"register park beyond the %d-day horizon: %s — %s. A park is a bounded snooze, not a mute: set parked-until no later than %d days after the commit that sets or extends it, and extend it again (a fresh, authorized transition) if it is still needed when it expires.",
					parkHorizonDays, tr.rel, tr.horizon, parkHorizonDays),
				paths: []string{tr.rel},
			})
		}
		// Authorization is field-specific: a resolve/affects/ack gut needs an
		// `authorized-by: human:<name>` anchor; a park add/extend needs its own
		// `parked-by: human:<name>` (the authorizing party of the park) and NOTHING
		// else — `authorized-by` never authorizes a park (#2012 ruling, item 2;
		// #1855 F4). Both keys require a name mapped in ASSAY_HUMAN_LOGIN_MAP. Each
		// category is judged against its own authority, so an `authorized-by`
		// anchor for a resolve does not silently also authorize an unattributed
		// park in the same edit, and vice versa.
		var unauthorized []string
		if len(tr.guts) > 0 && !authorizedByVerifiedHuman(tr.curRaw) {
			unauthorized = append(unauthorized, tr.guts...)
		}
		if len(tr.parkGuts) > 0 && !parkAuthorizedByVerifiedHuman(tr.curRaw) {
			unauthorized = append(unauthorized, tr.parkGuts...)
		}
		if len(unauthorized) == 0 {
			continue
		}
		problems = append(problems, registerProblem{
			msg: fmt.Sprintf(
				"register field-gutting (unauthorized): %s — %s vs the version landed at the merge-base with origin/main, with no verified-human authorization. In-place gutting of a finding's load-bearing fields silently unblocks the brief it demoted, and adding/extending a park silently mutes its standing alarm. This is a HUMAN gate: add an `authorized-by: human:<name>` key (for a park, a `parked-by: human:<name>` key; `authorized-by` does not authorize a park) to the entry's YAML frontmatter whose name is mapped in the configured ASSAY_HUMAN_LOGIN_MAP; an agent-written justification is not sufficient. Know what this check does and does not do before you add that key: this offline --lint check does NOT itself read the PR. The authority is corroborated online only where `statusgen --corroborate --pr <pr>` runs in a pull_request job, and this check cannot tell whether yours does. Where it runs, it re-derives this same transition against the PR merge-base and fails the PR unless a human named in the authorizing key ACTED on the PR (an APPROVED review or an approval comment from their own account) — whether the key was written in this PR or was already on the entry. If your own CI runs --corroborate on PRs, writing the key on your own authority will NOT quietly pass; if it does not, this gutting gate is all that stands here — either way, get the named human to authorize the change.",
				tr.rel, strings.Join(unauthorized, "; ")),
			paths: []string{tr.rel},
		})
	}
	sort.Slice(problems, func(i, j int) bool { return problems[i].msg < problems[j].msg })
	return problems
}

// registerTransition is one finding whose load-bearing fields moved in the
// caution-REMOVING direction between a base commit and the working tree. guts are
// the resolve/affects/ack moves (authorized by `authorized-by:`); parkGuts are the
// park add/extend moves (authorized by `parked-by:` ONLY — #2012 ruling, item 2).
// horizon is non-empty when that park add/extend sets a parked-until past the
// park horizon (parkHorizonDays after the date of the commit that sets it): no
// authority can authorize that, so both halves fail it outright. curRaw is the
// entry as it stands now — where the authorizing key is read from.
type registerTransition struct {
	rel      string
	guts     []string
	parkGuts []string
	horizon  string
	curRaw   []byte
}

// parkHorizonDays is the longest a park may run: parked-until may be at most this
// many days after the date of the commit that sets or extends it (decision gate
// #2012, item 1). A park is a bounded snooze; a longer one has to be re-decided
// (extended again) when it expires, which is a fresh, corroborated transition.
const parkHorizonDays = 90

// parkHorizonNow is the clock the park horizon reads: the date an uncommitted
// park is set on, and the ceiling on a commit's own date. A package seam so tests
// pin it.
var parkHorizonNow = func() time.Time { return time.Now().UTC() }

// parkSetDate returns the UTC calendar date of the commit that set the entry's
// current parked-until value `until` — the newest run of commits in base..HEAD
// (path-limited to rel, ancestry order) that all carry that value, oldest of the
// run. A value not yet committed (the working tree differs from HEAD) is set
// today. A commit date LATER than today counts as today: a commit date is the
// committer's own claim, so a future-dated commit could otherwise stretch the
// horizon. A back-dated commit only shortens it, the safe direction.
func parkSetDate(root, base, rel, until string) time.Time {
	now := parkHorizonNow().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	untilAt := func(rev string) (string, bool) {
		raw, err := gitShowObject(root, rev, rel)
		if err != nil {
			return "", false
		}
		e, err := parseFindingFile(raw)
		if err != nil {
			return "", false
		}
		return strings.TrimSpace(e.ParkedUntil), true
	}
	if v, ok := untilAt("HEAD"); !ok || v != until {
		return today // uncommitted: set by this working tree, today
	}
	out, err := exec.Command("git", "-C", root, "log", "--topo-order", "--format=%H %ct",
		"--end-of-options", base+"..HEAD", "--", rel).Output()
	if err != nil {
		return today
	}
	var setAt int64
	found := false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			break
		}
		if v, ok := untilAt(f[0]); !ok || v != until {
			break
		}
		ts, perr := strconv.ParseInt(f[1], 10, 64)
		if perr != nil {
			break
		}
		setAt, found = ts, true
	}
	if !found {
		return today
	}
	t := time.Unix(setAt, 0).UTC()
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if d.After(today) {
		return today
	}
	return d
}

// parkHorizonViolation returns why a park add/extend to `until` breaks the
// horizon, or "" when it does not. An unparseable date fails closed here too (the
// malformed-park check PROBLEMs it separately offline; the online lane has no
// other place that would catch it).
func parkHorizonViolation(root, base, rel, until string) string {
	u, err := time.Parse("2006-01-02", until)
	if err != nil {
		return fmt.Sprintf("parked-until [%s] is not a YYYY-MM-DD date, so the %d-day park horizon cannot be checked", until, parkHorizonDays)
	}
	set := parkSetDate(root, base, rel, until)
	limit := set.AddDate(0, 0, parkHorizonDays)
	if !u.After(limit) {
		return ""
	}
	return fmt.Sprintf("parked-until [%s] is more than %d days after %s, the date of the commit that sets it (latest allowed: %s)",
		until, parkHorizonDays, set.Format("2006-01-02"), limit.Format("2006-01-02"))
}

// registerFieldTransitions diffs every working-tree finding against its version
// at base and returns the entries whose resolved/affects/ack/parked-until moved in
// the caution-removing direction. It makes NO authorization judgement: the
// offline --lint gate (guttedRegisterFieldsEntries) judges the transitions against
// the frontmatter anchor, and the online --corroborate lane
// (corroborateRegisterTransitions) judges the SAME transitions against the PR's
// reviews and comments. One detector for both halves, so the two cannot disagree
// about what counts as a transition.
//
// base is any commit-ish: the offline gate passes the merge-base with origin/main
// (registerLandedBase); the online lane passes the PR merge-base. An entry absent
// at base by path AND by register ID is a not-yet-landed add and is skipped; a
// deleted entry is never listed (the walk is over the working tree) and is left to
// deletedRegisterFiles.
func registerFieldTransitions(root, base string) []registerTransition {
	const dir = "docs/streams/findings"
	fsDir := filepath.Join(root, "docs", "streams", "findings")
	files, err := os.ReadDir(fsDir)
	if err != nil {
		return nil // no findings dir — nothing to guard
	}

	// T8: build a map of register IDs to their landed base paths so a renamed
	// entry is still diffed against its landed version. Without this, a file
	// renamed from old-slug.md to new-slug.md causes git show base:new-slug.md
	// to fail (the base tree only knows the old path), and the entry is
	// silently skipped — see the S4/S5 bypass surfaced in an independent review.
	//
	// Scan the base tree for all .md files, read each one's YAML frontmatter,
	// and index by register ID. A working-tree entry whose path does not exist
	// at the base is resolved via this index: if its ID was landed at a
	// DIFFERENT path, diffs are computed against that base version — closing
	// the rename+gut one-commit window.
	landedByID := map[string]string{} // register ID -> base raw content string
	lsCmd := exec.Command("git", "-C", root, "ls-tree", "--name-only", "-r", base, dir+"/")
	if lsOut, lsErr := lsCmd.Output(); lsErr == nil {
		for _, line := range strings.Split(string(lsOut), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || !strings.HasSuffix(line, ".md") {
				continue
			}
			showOut, showErr := gitShowObject(root, base, line)
			if showErr != nil {
				continue
			}
			id := extractIDFromYAMLFrontmatter(showOut)
			if id != "" {
				landedByID[id] = string(showOut)
			}
		}
	}

	var out []registerTransition
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}
		rel := dir + "/" + f.Name()
		curRaw, err := os.ReadFile(filepath.Join(fsDir, f.Name()))
		if err != nil {
			// Deleted / unreadable — deletedRegisterFiles owns deletion and this
			// function must never double-report it. That property has TWO
			// independent guards, and mutation testing shows either one alone
			// still holds it: the loop enumerates the WORKING TREE, so a deleted
			// entry is never listed in the first place, AND this skip catches it
			// if the enumeration ever grows a base-side source. Keep both.
			continue
		}
		curE, err := parseFindingFile(curRaw)
		if err != nil {
			continue
		}

		// Landed (base) version. If the file at the SAME path exists at the
		// base, compare against it directly (the common case). If not, the
		// file may have been RENAMED — resolve by register ID via the
		// landedByID index (T8: closes the rename+gut bypass).
		var baseE *findingEntry
		baseRaw, pathErr := gitShowObject(root, base, rel)
		if pathErr == nil {
			baseE, err = parseFindingFile(baseRaw)
			if err != nil {
				continue
			}
		} else if landedRaw, ok := landedByID[curE.ID]; ok {
			// T8: same register ID exists at a different path in the base tree —
			// a rename. Diff against THAT version so a rename+gut in one commit
			// is still caught.
			baseE, err = parseFindingFile([]byte(landedRaw))
			if err != nil {
				continue
			}
		} else {
			// Not found by path or by ID — a not-yet-landed add, skip.
			continue
		}

		// Non-park guts — authorized by `authorized-by: human:<name>` only.
		var guts []string
		if !baseE.Resolved && curE.Resolved {
			guts = append(guts, "resolved flipped no->yes")
		}
		if dropped := removedAffects(baseE.Affects, curE.Affects); len(dropped) > 0 {
			guts = append(guts, fmt.Sprintf("affects dropped [%s]", strings.Join(dropped, ", ")))
		}
		if strings.TrimSpace(baseE.Ack) != "" && strings.TrimSpace(curE.Ack) == "" {
			guts = append(guts, "ack removed (downgrades the hard re-gate problem to a notice)")
		}

		// Park guts (statusgen/06) — ADDING a parked-until where the landed finding
		// had none, or EXTENDING it to a LATER date, mutes the standing alarm and
		// is the exact self-serving move a self-park enables (parked-until: 2099,
		// uncorroborated, muted for decades). Guarded like the deletion/gutting
		// siblings. NARROWING a park (an earlier date) re-exposes the alarm sooner,
		// so it is not an attack and is not guarded. YYYY-MM-DD sorts lexically ==
		// chronologically, so a string compare is the date compare.
		var parkGuts []string
		baseUntil := strings.TrimSpace(baseE.ParkedUntil)
		curUntil := strings.TrimSpace(curE.ParkedUntil)
		if baseUntil == "" && curUntil != "" {
			parkGuts = append(parkGuts, fmt.Sprintf("parked-until added [%s] (mutes the standing alarm until then)", curUntil))
		} else if baseUntil != "" && curUntil != "" && curUntil > baseUntil {
			parkGuts = append(parkGuts, fmt.Sprintf("parked-until extended [%s -> %s] (mutes the standing alarm longer)", baseUntil, curUntil))
		}
		// The park horizon (#2012 item 1) binds exactly the moves above: a park
		// that is added or extended may run at most parkHorizonDays past the date
		// of the commit that sets it. A landed park left as it is was judged when
		// it was set, and a narrowed one only shortens the snooze.
		var horizon string
		if len(parkGuts) > 0 {
			horizon = parkHorizonViolation(root, base, rel, curUntil)
		}

		if len(guts) == 0 && len(parkGuts) == 0 {
			continue
		}
		out = append(out, registerTransition{rel: rel, guts: guts, parkGuts: parkGuts, horizon: horizon, curRaw: curRaw})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out
}

// removedAffects returns the affects entries present in base but absent from cur —
// the set narrowing/emptying that unblocks a brief. Whitespace is trimmed and empty
// entries ignored; ordering of the inputs does not matter.
func removedAffects(base, cur []string) []string {
	curSet := map[string]bool{}
	for _, a := range cur {
		curSet[strings.TrimSpace(a)] = true
	}
	var removed []string
	for _, a := range base {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if !curSet[a] {
			removed = append(removed, a)
		}
	}
	sort.Strings(removed)
	return removed
}

// authorizedByVerifiedHuman reports whether raw carries a verified-human anchor —
// a human:<name> token whose name resolves to a real GitHub login in
// the configured ASSAY_HUMAN_LOGIN_MAP (corroborate.go's HumanLogin) — under the DESIGNATED
// `authorized-by:` key of the entry's YAML FRONTMATTER. A bare or unknown name (an
// agent-written justification token) never authorizes, and neither does anything
// in the entry's prose.
//
// The frontmatter/designated-key scoping is the fix for BLOCKER 1 of the
// security review. The upstream repo's version ran humanStampRe over `string(raw)` — the WHOLE
// FILE — so any finding whose PROSE merely mentions `human:alex` was permanently
// exempt from the guard. That was live, not theoretical: on the upstream repo's branch,
// docs/streams/findings/2026-07-17-human-stamps-never-corroborated-by-ci.md is an
// OPEN finding (resolved: false) demoting a live stream whose body says human:alex
// while DESCRIBING this very weakness — gutting it produced zero lint problems.
//
// Both halves of the intended design were blind to it: --corroborate only reads
// ADDED diff lines, so a PR that guts such a finding adds no human: token for the
// online check to corroborate, while --lint treats the weeks-old prose as
// authorization. Scoping the match to a designated frontmatter key is what the upstream repo's
// own tests already expressed as the convention, so closing the hole leaves every
// existing test outcome unchanged.
//
// Fails CLOSED: unparseable frontmatter, a missing key, or a non-scalar value all
// return false (no authorization).
func authorizedByVerifiedHuman(raw []byte) bool {
	fm, _, err := splitFrontmatter(string(raw))
	if err != nil {
		return false
	}
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(fm), &keys); err != nil {
		return false
	}
	v, ok := keys["authorized-by"]
	if !ok {
		return false
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	// An on-behalf-of relay is attribution, never the human's own authorization. The
	// online lane strips its marker, so it would pass there uncorroborated
	// (withoutOnBehalfOfRelays).
	for _, m := range humanStampRe.FindAllStringSubmatch(withoutOnBehalfOfRelays(s), -1) {
		if _, ok := HumanLogin(m[1]); ok {
			return true
		}
	}
	return false
}

// parkAuthorizedByVerifiedHuman reports whether raw's `parked-by:` frontmatter key
// carries a verified-human anchor — a human:<name> token whose name resolves to a
// real GitHub login in the configured ASSAY_HUMAN_LOGIN_MAP. `parked-by` IS the
// authorizing party of a bounded park (statusgen/06), so it authorizes a park
// ADD/EXTEND exactly as `authorized-by` authorizes a resolve/affects gut. Same
// fail-closed discipline as authorizedByVerifiedHuman: unparseable frontmatter, a
// missing key, a non-scalar value, or a bare/unmapped name all return false. The
// ONLINE half (statusgen --corroborate --pr) re-derives the park add/extend against
// the PR merge-base and requires a human named in `parked-by` (and only there —
// `authorized-by` never authorizes a park, #2012 ruling item 2) to have ACTED on
// the PR (corroborateRegisterTransitions) — so writing the key on
// one's own authority, or reusing one already on the entry, does not silently pass
// where the gate runs. An agent cannot self-park.
func parkAuthorizedByVerifiedHuman(raw []byte) bool {
	fm, _, err := splitFrontmatter(string(raw))
	if err != nil {
		return false
	}
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(fm), &keys); err != nil {
		return false
	}
	v, ok := keys["parked-by"]
	if !ok {
		return false
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	// A relay never authorizes a park (withoutOnBehalfOfRelays).
	for _, m := range humanStampRe.FindAllStringSubmatch(withoutOnBehalfOfRelays(s), -1) {
		if _, ok := HumanLogin(m[1]); ok {
			return true
		}
	}
	return false
}

// ----- view generation (Task 5) -----

// intakeViewRebaseDir returns the directory rebaseEntryBodyLinks must treat
// an intake entry's body links as relative to, when hoisting the body into
// INTAKE.md (issue-loop/15). A root-level entry (flat-layout compat) keeps
// the pre-split depth "intake"; a split-layout entry is one directory
// deeper — "intake/<subdir>" — since rebaseEntryBodyLinks's rebase is
// depth-sensitive (viewlinks.go) and the generated view always lives at
// docs/streams/, regardless of how deep the source entry file sits.
func intakeViewRebaseDir(e intakeEntry) string {
	if e.Subdir == "" {
		return "intake"
	}
	return "intake/" + e.Subdir
}

// generateIntakeView renders docs/streams/INTAKE.md from the per-entry files.
// Output is byte-deterministic (entries sorted by date, then id). Returns "" when there
// are no entry files (empty register — don't write a header-only file).
func generateIntakeView(root string) (string, error) {
	entries, err := parseIntakeDir(root)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	// Split: decision-needed entries render in a distinct top section.
	// Both groups remain sorted by date, then id for byte-determinism.
	var decisionEntries, otherEntries []intakeEntry
	for _, e := range entries {
		if e.Disposition == "decision-needed" {
			decisionEntries = append(decisionEntries, e)
		} else {
			otherEntries = append(otherEntries, e)
		}
	}
	var b strings.Builder
	b.WriteString("# Intake\n\n")
	b.WriteString("Append-only front door for raw ideas (brainstorms, \"we should…\", strategy sessions)\n")
	b.WriteString("while they are neither rejected nor scoped. Entries are NOT briefs — no waves, no DoD.\n")
	b.WriteString("An idea becomes work only by becoming a stream (scoping doc + `author-brief`) or a\n")
	b.WriteString("brief in an existing stream; flip its disposition to `scoped → <stream>` then.\n")
	b.WriteString("Brainstorming sessions end by writing an entry here, never by creating a new ad-hoc\n")
	b.WriteString("docs/ directory. Deep strategic questions stay in `docs/v-next.md`.\n\n")
	b.WriteString("Format: heading `## I-<slug> — YYYY-MM-DD — title`, one paragraph, then a\n")
	b.WriteString("`Disposition: new | watching | scoped → <stream> | rejected — <why> | decision-needed → issue #NN` line.\n")
	b.WriteString("**IDs:** letter-prefixed slugs — `I-<slug>` where the slug is\n")
	b.WriteString("10–20 characters, `[a-z0-9-]`, derived from the title (example: `I-model-mix-tiers`).\n")
	b.WriteString("Older entries use numeric IDs (`I-01`) — those are frozen legacy and remain valid.\n")
	b.WriteString("New entries must use the slug form; a numeric ID on a new entry triggers a lint PROBLEM.\n")
	b.WriteString("**Tamper-wire:** sequential IDs carried a contiguity check to detect deletions — slugs\n")
	b.WriteString("trade contiguity for no-collision parallel write. Entry-file deletion is PR-diff-visible,\n")
	b.WriteString("this view is single-writer on main (a deletion shows as a view diff in the regen commit),\n")
	b.WriteString("and the tombstone rule (amend disposition to `rejected`, never delete the file) stays.\n\n")
	b.WriteString("**This register's source of truth is the per-entry files under\n")
	b.WriteString("`docs/streams/intake/`.** This `.md` file is a generated view (single-writer,\n")
	b.WriteString("main CI only — same discipline as `STATUS.md`). Do not edit it by hand.\n")
	b.WriteString("Deleting an entry file is a tombstone-not-delete violation and trips `--lint`.\n\n")

	// Decision queue section — pointer into the needs-decision queue.
	// Renders at the top because these are the humans-blocking list.
	if len(decisionEntries) > 0 {
		b.WriteString("## Decision queue — waiting on a human\n\n")
		b.WriteString("Entries flagged `decision-needed` — decisions routed through the single\n")
		b.WriteString("`needs-decision` GitHub issue queue. Each entry must link\n")
		b.WriteString("its decision issue below; this section is a pointer into that queue, not a\n")
		b.WriteString("second decision queue.\n\n")
		for _, e := range decisionEntries {
			b.WriteString(fmt.Sprintf("### %s — %s — %s\n", e.ID, e.Date, e.Title))
			if e.Body != "" {
				b.WriteString("\n")
				b.WriteString(rebaseEntryBodyLinks(e.Body, intakeViewRebaseDir(e)))
				b.WriteString("\n")
			}
			b.WriteString("\n")
			disp := "decision-needed"
			if e.DecisionIssue != "" {
				disp = fmt.Sprintf("decision-needed → issue #%s", e.DecisionIssue)
			}
			b.WriteString(fmt.Sprintf("Disposition: %s\n\n", disp))
		}
	}

	// Remaining entries (new, watching, scoped, rejected — everything that is not decision-needed).
	for _, e := range otherEntries {
		b.WriteString(fmt.Sprintf("## %s — %s — %s\n", e.ID, e.Date, e.Title))
		if e.Body != "" {
			b.WriteString("\n")
			b.WriteString(rebaseEntryBodyLinks(e.Body, intakeViewRebaseDir(e)))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		disp := e.Disposition
		switch disp {
		case "scoped":
			if e.ScopedTo != "" {
				disp = fmt.Sprintf("scoped → %s", e.ScopedTo)
			}
		case "rejected":
			if e.Why != "" {
				disp = fmt.Sprintf("rejected — %s", e.Why)
			}
		}
		b.WriteString(fmt.Sprintf("Disposition: %s\n\n", disp))
	}
	return b.String(), nil
}

// generateFindingsView renders docs/streams/FINDINGS.md from the per-entry files.
// Output is byte-deterministic (entries sorted by date, then id). Returns "" when there
// are no entry files (empty register — don't write a header-only file).
func generateFindingsView(root string) (string, error) {
	entries, err := parseFindingsDir(root)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("# Findings\n\n")
	b.WriteString("Append-only log of knowledge that invalidates or updates existing briefs. Each entry\n")
	b.WriteString("names the briefs it affects; statusgen flags affected briefs ⚠ stale-knowledge (and\n")
	b.WriteString("excludes them from Next-up) until the finding is `Resolved: yes`. Resolve a finding by\n")
	b.WriteString("updating the affected brief/README to reflect it, then flipping the flag.\n\n")
	b.WriteString("Format: each entry is a per-entry file under `docs/streams/findings/` with YAML\n")
	b.WriteString("frontmatter (id, date, title, affects, ack, resolved) and a body paragraph.\n")
	b.WriteString("An accepted-deferred finding may be **parked** (bounded shelving, ISA-18.2): add\n")
	b.WriteString("`parked-until` (a bounded YYYY-MM-DD expiry), `parked-by` (`human:<name>` authority),\n")
	b.WriteString("and `parked-reason` together — all three required. A park is a snooze, not a mute:\n")
	b.WriteString("it suppresses the standing alarm only until `parked-until`, then re-annunciates louder.\n")
	b.WriteString("**IDs:** letter-prefixed slugs — `F-<slug>` where the slug is\n")
	b.WriteString("10–20 characters, `[a-z0-9-]`, derived from the title (example: `F-ws-token-expiry`).\n")
	b.WriteString("Older entries use numeric IDs (`F-01`) — those are frozen legacy and remain valid.\n")
	b.WriteString("New entries must use the slug form; a numeric ID on a new entry triggers a lint PROBLEM.\n")
	b.WriteString("**Tamper-wire:** sequential IDs carried a contiguity check to detect deletions — slugs\n")
	b.WriteString("trade contiguity for no-collision parallel write. Entry-file deletion is PR-diff-visible,\n")
	b.WriteString("this view is single-writer on main (a deletion shows as a view diff in the regen commit),\n")
	b.WriteString("and the tombstone rule (amend `resolved: yes`, never delete the file) stays.\n\n")
	b.WriteString("This `.md` file is a generated view (single-writer, main CI only — same discipline as\n")
	b.WriteString("`STATUS.md`). Do not edit it by hand. Deleting an entry file is a\n")
	b.WriteString("tombstone-not-delete violation and trips `--lint`.\n\n")

	for _, e := range entries {
		b.WriteString(fmt.Sprintf("## %s — %s — %s\n", e.ID, e.Date, e.Title))
		if e.Body != "" {
			b.WriteString("\n")
			b.WriteString(rebaseEntryBodyLinks(e.Body, "findings"))
			b.WriteString("\n")
		}
		if len(e.Affects) > 0 {
			b.WriteString(fmt.Sprintf("\nAffects: %s\n", strings.Join(e.Affects, ", ")))
		}
		if e.Ack != "" {
			b.WriteString(fmt.Sprintf("Ack: %s\n", e.Ack))
		}
		if e.Resolved {
			b.WriteString("Resolved: yes\n")
		} else {
			b.WriteString("Resolved: no\n")
		}
		// Bounded shelving (statusgen/06): surface a park in the human view so an
		// accepted-deferred finding is visibly distinct from a neglected one.
		if strings.TrimSpace(e.ParkedUntil) != "" || strings.TrimSpace(e.ParkedBy) != "" || strings.TrimSpace(e.ParkedReason) != "" {
			b.WriteString(fmt.Sprintf("Parked-until: %s\n", strings.TrimSpace(e.ParkedUntil)))
			b.WriteString(fmt.Sprintf("Parked-by: %s\n", strings.TrimSpace(e.ParkedBy)))
			b.WriteString(fmt.Sprintf("Parked-reason: %s\n", strings.TrimSpace(e.ParkedReason)))
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

// intakeRootFileNotices returns advisory NOTICEs (issue-loop/15) for
// root-level intake entry files (flat-layout compat, Subdir == "") that
// coexist with an ALREADY-SPLIT layout — at least one of the five known
// disposition subdirs exists on disk. A repo mid-migration, or one that has
// simply never split, is not flagged (no subdir exists yet, so there is
// nothing to be inconsistent with); the notice only fires once the split is
// under way, naming each root file that has not yet moved. Advisory only —
// a NOTICE, not a PROBLEM: an in-progress migration legitimately has both
// for the length of exactly one commit's diff, and this repo's own register
// (docs/streams/INTAKE.md is a flat append-only file, not this per-entry
// layout) is a different mechanism entirely and never triggers it.
func intakeRootFileNotices(root string, entries []intakeEntry) []string {
	intakeDir := filepath.Join(root, "docs", "streams", "intake")
	splitInUse := false
	for _, s := range intakeKnownSubdirs {
		if info, err := os.Stat(filepath.Join(intakeDir, s)); err == nil && info.IsDir() {
			splitInUse = true
			break
		}
	}
	if !splitInUse {
		return nil
	}
	var notices []string
	for _, e := range entries {
		if e.Subdir != "" {
			continue
		}
		notices = append(notices, fmt.Sprintf(
			"intake register: %s: file under intake/ root while the disposition-subdir layout is in use — move to intake/<state>/ (issue-loop/15)",
			e.ID))
	}
	sort.Strings(notices)
	return notices
}

// intakeDecisionIssueNotices returns NOTICEs for decision-needed intake entries
// that lack a decision-issue field. Advisory only — exit code unchanged (the entry
// may have been flipped moments before the issue is filed). The convention is that
// every decision-needed entry links a needs-decision GitHub issue via decision-issue
// in the frontmatter, routing into the SINGLE decision queue.
func intakeDecisionIssueNotices(entries []intakeEntry) []string {
	var out []string
	for _, e := range entries {
		if e.Disposition != "decision-needed" {
			continue
		}
		if e.DecisionIssue == "" {
			out = append(out, fmt.Sprintf(
				"intake entry %s: disposition is decision-needed but has no decision-issue — file a needs-decision issue and add 'decision-issue: <NN>' to the frontmatter",
				e.ID))
		}
	}
	return out
}

// ----- write-mode hooks -----

// writeRegisterViews regenerates INTAKE.md and FINDINGS.md from per-entry files.
// Called by main CI write mode only — never on a branch (single-writer discipline).
// Missing or empty register directories are not an error.
func writeRegisterViews(root string) error {
	// Intake — skip if no per-entry files exist.
	intakeView, err := generateIntakeView(root)
	if err != nil {
		return fmt.Errorf("generating INTAKE.md view: %w", err)
	}
	if intakeView != "" {
		intakePath := filepath.Join(root, "docs", "streams", "INTAKE.md")
		if err := writeStreamOutput(root, intakePath, []byte(intakeView)); err != nil {
			return fmt.Errorf("writing INTAKE.md: %w", err)
		}
	}

	// Findings — skip if no per-entry files exist.
	findingsView, err := generateFindingsView(root)
	if err != nil {
		return fmt.Errorf("generating FINDINGS.md view: %w", err)
	}
	if findingsView != "" {
		findingsPath := filepath.Join(root, "docs", "streams", "FINDINGS.md")
		if err := writeStreamOutput(root, findingsPath, []byte(findingsView)); err != nil {
			return fmt.Errorf("writing FINDINGS.md: %w", err)
		}
	}
	return nil
}

// checkRegisterViews verifies the committed INTAKE.md/FINDINGS.md byte-match
// a fresh regen from the per-entry files (--check mode). Skips registers with
// no per-entry files (the commit may still have the old single-file format).
func checkRegisterViews(root string) []string {
	var problems []string

	intakeView, err := generateIntakeView(root)
	if err != nil {
		return []string{fmt.Sprintf("register view check: %v", err)}
	}
	if intakeView != "" {
		existing, err := os.ReadFile(filepath.Join(root, "docs", "streams", "INTAKE.md"))
		if err != nil {
			return []string{fmt.Sprintf("register view check: cannot read INTAKE.md: %v", err)}
		}
		if string(existing) != intakeView {
			problems = append(problems, staleGeneratedFileMsg("INTAKE.md", root))
		}
	}

	findingsView, err := generateFindingsView(root)
	if err != nil {
		return append(problems, fmt.Sprintf("register view check: %v", err))
	}
	if findingsView != "" {
		existing, err := os.ReadFile(filepath.Join(root, "docs", "streams", "FINDINGS.md"))
		if err != nil {
			return append(problems, fmt.Sprintf("register view check: cannot read FINDINGS.md: %v", err))
		}
		if string(existing) != findingsView {
			problems = append(problems, staleGeneratedFileMsg("FINDINGS.md", root))
		}
	}

	return problems
}
