package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Differential register lint.
//
// `--lint` is the PR-side gate, but the register lint walks the whole product
// scope regardless of the diff: any register defect already sitting on main
// hard-fails the check on EVERY open PR that touches docs/streams/**, no matter
// what that PR changed, and the stale red never clears when main is fixed
// because nothing re-evaluates a pull_request check when the base moves.
//
// `--diff-base <ref>` turns `--lint` differential: it evaluates the register at
// the base (the merge-base of HEAD and <ref>) AND at the working tree, then
// emits PROBLEM: only for problems the diff INTRODUCES. A problem that is
// already present at the base is demoted to NOTICE: — it is already red on
// main's own status-regen, which is where it has an owner — so the gate keeps
// its teeth for the case it exists for (a PR that adds an unbacked `verified`
// row) while shedding the cross-PR coupling. It always prints a summary line
// distinguishing base-side from diff-side problems, so a reviewer or desk can
// route in one read rather than reconstructing the merge state by hand.
//
// Implementation mirrors the lint-audit self-shell (lintaudit.go): the current
// binary is re-invoked as `--lint` against a materialised base worktree and
// against the head tree, and the two PROBLEM sets are compared. The inner runs
// never carry --diff-base, so there is no recursion.
//
// The same comparison also covers NOTICEs on the briefs the diff adds or edits
// (noticeratchet.go): an actionable finding there that the merge-base did not
// carry at that brief is promoted to PROBLEM, so new verification debt cannot
// merge behind a green lint. Unavailable inputs report could-not-check instead
// of a clean comparison.
//
// Fail-safe direction: whenever the base cannot be resolved or materialised (a
// shallow CI checkout lacking the base commit, an unresolvable ref, a
// git-archive export with no history), NOTHING is demoted — every head problem
// stays a PROBLEM (identical to a plain `--lint`) and a could-not-check NOTICE
// says the differential was unavailable. An inner lint that did not complete
// (head or base; see collectInnerLint) instead stops the run as could-not-check,
// naming the tree it could not read, and no comparison is made. A three-state
// instrument that did not look never rounds up to green
// (docs/three-state-instrument-rule.md).
//
// Inert on main itself: when the base resolves to HEAD (nothing to diff against,
// e.g. a run on main or a branch not ahead of it), the run falls back to a
// full-teeth `--lint` with a NOTICE — demoting against an identical tree would
// silence every real problem, which is exactly backwards for main, whose job is
// to catch them.

type diffLintConfig struct {
	root    string
	baseRef string
	budget  []string
	changed string // path to the --changed file, passed through verbatim
	scope   string

	// Injectable seams (production wiring in diffLintProductionConfig; fakes in
	// the tests). resolveBase returns the base and head SHAs; when they are
	// equal the caller treats the run as inert.
	resolveBase func(root, baseRef string) (baseSHA, headSHA string, err error)
	relFromTop  func(root string) (string, error)
	worktreeFn  func(root, sha string) (dir string, cleanup func(), err error)
	lintRunner  func(treeRoot string, budget []string, changed, scope string) (problems, notices []string, err error)
	// baseLintRunner lints the BASE tree; nil falls back to lintRunner. It is
	// separate because the base run must not see the pull request's event: the
	// decision-gate delivery check reads the PR from GITHUB_EVENT_NAME and
	// GITHUB_EVENT_PATH, and applied to the base tree it would report the same
	// delivery problems there, demoting the head's as "pre-existing on base".
	baseLintRunner func(treeRoot string, budget []string, changed, scope string) (problems, notices []string, err error)
	// changedBriefs lists the brief files the head tree adds or edits relative
	// to baseSHA (head path -> base path, "" when added). A nil seam or an error
	// makes the notice ratchet could-not-check, never a clean comparison.
	changedBriefs func(root, baseSHA string) (map[string]string, error)
	// historicalBriefs names the brief records ("<streamdir>/<file>") whose
	// findings the head lint summarised as historical, so they are not counted
	// as compared. Nil means none are.
	historicalBriefs func(root, baseSHA string) (map[string]bool, error)
}

// diffLintResult is the parsed outcome of one root's differential run.
type diffLintResult struct {
	introduced    []string // diff-introduced problems (relative form) — these fire
	demoted       []string // pre-existing (base-side) problems — demoted to NOTICE
	notices       []string // head-side NOTICE lines, passed through
	couldNotCheck string   // non-empty => differential unavailable, full teeth applied

	// Notice ratchet (statusgen/27): actionable findings the diff introduces on
	// added or edited briefs are promoted from NOTICE to PROBLEM.
	ratchetIntroduced  []string // head NOTICE lines promoted to PROBLEM
	ratchetCarried     int      // actionable findings on changed briefs already at the base (stay NOTICE)
	ratchetExamined    int      // changed briefs the comparison covered
	ratchetHistorical  int      // changed briefs left out: closed at the base, findings summarised
	ratchetCountNote   string   // non-empty => the compared count could not be established
	ratchetUnavailable string   // non-empty => no new-notice comparison was made (never a clean read)
}

// runDiffLintRoots is the --diff-base entry point. It applies the differential
// per root (each root is its own git repo, exactly as the multi-root lint
// treats them) and returns a process exit code: 1 if any root has a
// diff-introduced problem OR could not be linted at all, 0 otherwise.
func runDiffLintRoots(roots []string, baseRef string, budget []string, changed, scope string) int {
	return runDiffLintRootsWith(roots, func(root string) diffLintConfig {
		return diffLintProductionConfig(root, baseRef, budget, changed, scope)
	})
}

// runDiffLintRootsWith is the testable core of runDiffLintRoots: cfgFor builds
// the per-root differential config, so tests can drive the aggregation loop
// (the exit-code contract and the PASS/FAIL summary) through in-memory seams
// rather than a real git tree.
func runDiffLintRootsWith(roots []string, cfgFor func(root string) diffLintConfig) int {
	if len(roots) == 0 {
		roots = []string{"."}
	}
	exit := 0
	total := 0
	failedRoots := 0
	for _, root := range roots {
		if len(roots) > 1 {
			fmt.Fprintf(os.Stderr, "statusgen: === root %s ===\n", root)
		}
		res, err := runDiffLintOne(cfgFor(root))
		if err != nil {
			// A lint that did not complete is a genuine failure, not a demotable
			// problem: report it and fail the root.
			fmt.Fprintln(os.Stderr, "statusgen: --diff-base:", err)
			exit = 1
			failedRoots++
			continue
		}
		n := emitDiffLintResult(res)
		total += n
		if n > 0 {
			exit = 1
		}
	}
	// The stdout summary must never contradict the process exit code. A root
	// whose lint did not complete sets exit=1 without contributing to
	// `total`, so gating PASS on `total == 0` alone would print `LINT: PASS` on a
	// run that returns 1 (reviewer finding on #172). Fold
	// execution failures into the summary so stdout and the exit code agree.
	switch {
	case total > 0:
		fmt.Printf("LINT: FAIL %d problem(s)\n", total)
	case failedRoots > 0:
		fmt.Printf("LINT: FAIL %d root(s) could not be linted\n", failedRoots)
	default:
		fmt.Println("LINT: PASS")
	}
	return exit
}

// runDiffLintOne performs the differential for a single root.
func runDiffLintOne(cfg diffLintConfig) (diffLintResult, error) {
	// Head lint first — its problems and notices are the run's subject. A head
	// lint that does not complete is a hard error (returned to the caller); a
	// head lint that merely reports problems is the normal case.
	headProblems, headNotices, err := cfg.lintRunner(cfg.root, cfg.budget, cfg.changed, cfg.scope)
	if err != nil {
		return diffLintResult{}, fmt.Errorf("could-not-check: head lint of %s: %w — no base-vs-diff comparison was made", cfg.root, err)
	}
	res := diffLintResult{notices: headNotices}

	fail := func(reason string) (diffLintResult, error) {
		// Full teeth: nothing demoted, every head problem fires, plus a
		// could-not-check NOTICE naming why the differential was unavailable.
		res.introduced = headProblems
		res.couldNotCheck = reason
		res.ratchetUnavailable = "no base tree to compare against (see the diff-lint could-not-check above)"
		return res, nil
	}

	baseSHA, headSHA, err := cfg.resolveBase(cfg.root, cfg.baseRef)
	if err != nil || strings.TrimSpace(baseSHA) == "" {
		return fail(fmt.Sprintf("base ref %q could not be resolved to a merge-base with HEAD (%v) — every problem below is reported at full strength, none demoted", cfg.baseRef, err))
	}
	if baseSHA == headSHA {
		return fail(fmt.Sprintf("base (%s) resolves to HEAD — nothing to diff against, so this is a full `--lint` (demoting against an identical tree would silence every real problem)", short(baseSHA)))
	}

	rel, err := cfg.relFromTop(cfg.root)
	if err != nil {
		return fail(fmt.Sprintf("could not locate the root inside its worktree (%v) — full-strength lint, none demoted", err))
	}

	dir, cleanup, err := cfg.worktreeFn(cfg.root, baseSHA)
	if err != nil {
		return fail(fmt.Sprintf("base tree %s could not be materialised (%v) — a shallow checkout that lacks the base commit produces this; fetch enough history to reach the merge-base. Full-strength lint, none demoted", short(baseSHA), err))
	}
	defer cleanup()

	baseRoot := filepath.Join(dir, rel)
	baseRunner := cfg.lintRunner
	if cfg.baseLintRunner != nil {
		baseRunner = cfg.baseLintRunner
	}
	baseProblems, baseNotices, err := baseRunner(baseRoot, cfg.budget, cfg.changed, cfg.scope)
	if err != nil {
		return diffLintResult{}, fmt.Errorf("could-not-check: base lint of %s (commit %s): %w — no base-vs-diff comparison was made", baseRoot, short(baseSHA), err)
	}

	// Compare on the tree-relative form so absolute paths (which differ between
	// the head root and the temp base worktree) never make an identical problem
	// look diff-introduced. A base problem present at head is pre-existing =>
	// demoted; a head problem absent from base is diff-introduced => fires.
	baseSet := map[string]bool{}
	for _, p := range baseProblems {
		baseSet[normalizeDiffProblem(p, baseRoot)] = true
	}
	seen := map[string]bool{}
	for _, p := range headProblems {
		key := normalizeDiffProblem(p, cfg.root)
		if seen[key] {
			continue
		}
		seen[key] = true
		if baseSet[key] {
			res.demoted = append(res.demoted, p)
		} else {
			res.introduced = append(res.introduced, p)
		}
	}

	// Notice ratchet: PROBLEMs above are compared as before; the actionable
	// NOTICEs of the briefs this diff adds or edits are compared here, on the
	// structured finding (rule, path, row, subject), not the rendered line.
	// Unavailable inputs leave every notice a NOTICE and say so — the run never
	// claims a no-new-notices result it did not compute.
	if cfg.changedBriefs == nil {
		res.ratchetUnavailable = "no changed-brief source is wired for this run"
		return res, nil
	}
	changed, cerr := cfg.changedBriefs(cfg.root, baseSHA)
	if cerr != nil {
		res.ratchetUnavailable = fmt.Sprintf("the briefs this diff changes could not be listed (%v)", cerr)
		return res, nil
	}
	rr := evaluateNoticeRatchet(headNotices, baseNotices, cfg.root, baseRoot, changed)
	res.ratchetIntroduced = rr.introduced
	res.ratchetCarried = rr.carried
	res.ratchetExamined = rr.examined
	if cfg.historicalBriefs != nil {
		historical, herr := cfg.historicalBriefs(cfg.root, baseSHA)
		if herr != nil {
			res.ratchetCountNote = herr.Error()
		}
		for p := range changed {
			if isBriefPath(p) && historical[recordKeyOfPath(p)] {
				res.ratchetExamined--
				res.ratchetHistorical++
			}
		}
	}
	if len(rr.introduced) > 0 {
		promoted := map[string]bool{}
		for _, n := range rr.introduced {
			promoted[n] = true
		}
		kept := make([]string, 0, len(headNotices))
		for _, n := range headNotices {
			if !promoted[n] {
				kept = append(kept, n)
			}
		}
		res.notices = kept
	}
	return res, nil
}

// emitDiffLintResult prints one root's differential outcome and returns the
// number of diff-introduced problems (the exit-code contributors): the
// introduced PROBLEMs plus the actionable notices the ratchet promoted. Every
// other NOTICE (head-side, demoted, and the could-not-check lines) never
// affects the count.
func emitDiffLintResult(res diffLintResult) int {
	var notices []string
	notices = append(notices, res.notices...)
	if res.couldNotCheck != "" {
		notices = append(notices, "diff-lint could-not-check: "+res.couldNotCheck)
	}
	for _, d := range res.demoted {
		notices = append(notices, "[pre-existing on base] "+stripProblemPrefix(d))
	}
	sort.Strings(notices)
	for _, n := range notices {
		fmt.Fprintln(os.Stderr, "NOTICE:", n)
	}
	if res.ratchetUnavailable != "" {
		fmt.Fprintln(os.Stderr, "NOTICE: notice-ratchet could-not-check: "+res.ratchetUnavailable+" — actionable notices on changed briefs are reported as NOTICE only, none compared")
	}
	for _, p := range res.introduced {
		fmt.Fprintln(os.Stderr, "PROBLEM:", stripProblemPrefix(p))
	}
	for _, p := range res.ratchetIntroduced {
		fmt.Fprintln(os.Stderr, "PROBLEM: [notice-ratchet] new actionable finding on a changed brief, absent at the merge-base:", stripProblemPrefix(p))
	}
	// The summary line — always printed, so a reviewer or desk routes base-side
	// vs diff-side in one read (option 2, included even when option 1 fires).
	if res.couldNotCheck != "" {
		fmt.Fprintf(os.Stderr, "diff-lint: base-vs-diff comparison UNAVAILABLE — %d problem(s) reported at full strength, 0 demoted\n", len(res.introduced))
	} else {
		fmt.Fprintf(os.Stderr, "diff-lint: %d base-side problem(s) demoted to NOTICE, %d diff-introduced problem(s)\n", len(res.demoted), len(res.introduced))
	}
	if res.ratchetUnavailable != "" {
		fmt.Fprintln(os.Stderr, "diff-lint: notice-ratchet comparison UNAVAILABLE — no new-notice result is claimed")
	} else {
		fmt.Fprintf(os.Stderr, "diff-lint: notice-ratchet: %d new actionable notice(s) promoted to PROBLEM across %d compared changed brief(s), %d already at the base stay NOTICE\n", len(res.ratchetIntroduced), res.ratchetExamined, res.ratchetCarried)
		if res.ratchetHistorical > 0 {
			fmt.Fprintf(os.Stderr, "diff-lint: notice-ratchet: %d changed brief(s) closed at the base not counted as compared — their historical findings are summarised; --all compares them\n", res.ratchetHistorical)
		}
		if res.ratchetCountNote != "" {
			fmt.Fprintf(os.Stderr, "NOTICE: notice-ratchet could-not-check: which changed briefs are historical could not be read (%s) — the compared count may include them\n", res.ratchetCountNote)
		}
	}
	return len(res.introduced) + len(res.ratchetIntroduced)
}

// normalizeDiffProblem strips the PROBLEM:/NOTICE: prefix and the tree's own
// absolute root from a line so the same logical problem keys identically
// whether it came from the head root or the temp base worktree.
func normalizeDiffProblem(line, treeRoot string) string {
	s := stripProblemPrefix(line)
	for _, root := range rootSpellings(treeRoot) {
		s = strings.ReplaceAll(s, root, "")
	}
	// A stripped absolute root leaves a leading separator ("/repo/docs/..." ->
	// "/docs/..."); trim it so the key is a clean tree-relative path. Both trees
	// are normalised the same way, so this only affects legibility, not matching.
	return strings.TrimPrefix(strings.TrimSpace(s), "/")
}

// rootSpellings lists the ways one tree root can appear in a lint line: as
// given, absolute, and with symlinks resolved (git and go-git report that one,
// so a line can carry it when --root does not). Longest first, because one
// spelling can contain another ("/private/var/x" holds "/var/x").
//
// A "." (or empty, or "/") root is left out: replacing it as a string would
// delete every dot or separator in the line. Both trees are normalised alike, so
// matching is unchanged.
func rootSpellings(treeRoot string) []string {
	spellings := []string{treeRoot}
	if abs, err := filepath.Abs(treeRoot); err == nil {
		spellings = append(spellings, abs)
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			spellings = append(spellings, resolved)
		}
	}
	spellings = slices.DeleteFunc(spellings, func(s string) bool { return s == "" || s == "." || s == "/" })
	slices.SortStableFunc(spellings, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(spellings)
}

func stripProblemPrefix(line string) string {
	s := strings.TrimSpace(line)
	for _, p := range []string{"PROBLEM:", "NOTICE:"} {
		if strings.HasPrefix(s, p) {
			return strings.TrimSpace(strings.TrimPrefix(s, p))
		}
	}
	return s
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// ---- production wiring ----

func diffLintProductionConfig(root, baseRef string, budget []string, changed, scope string) diffLintConfig {
	// The merge-base is resolved once per run: the parent and both inner lints
	// read the same commit even if the ref moves while the run is going.
	var (
		once      sync.Once
		sha, head string
		resolved  error
	)
	resolve := func(string, string) (string, string, error) {
		once.Do(func() { sha, head, resolved = productionResolveBase(root, baseRef) })
		return sha, head, resolved
	}
	// Both inner runs decide "closed at the base" against the --diff-base
	// merge-base, not origin/main. An unresolvable one is passed on as such, so
	// the inner lookup fails and nothing is summarised as historical.
	recordBase := func() string {
		sha, _, err := resolve(root, baseRef)
		if err != nil || !isObjectID(sha) {
			return recordBaseUnresolved
		}
		return sha
	}
	return diffLintConfig{
		root:        root,
		baseRef:     baseRef,
		budget:      budget,
		changed:     changed,
		scope:       scope,
		resolveBase: resolve,
		relFromTop:  productionRelFromTop,
		worktreeFn:  productionWorktree, // shared with lintaudit.go
		lintRunner: func(treeRoot string, budget []string, changed, scope string) ([]string, []string, error) {
			return productionDiffLintRunner(treeRoot, budget, changed, scope, recordBase(), false)
		},
		baseLintRunner: func(treeRoot string, budget []string, changed, scope string) ([]string, []string, error) {
			return productionDiffLintRunner(treeRoot, budget, changed, scope, recordBase(), true)
		},

		changedBriefs:    productionChangedBriefs,
		historicalBriefs: productionHistoricalBriefs,
	}
}

// productionResolveBase returns the merge-base of HEAD and baseRef, and HEAD.
// baseRef defaults to the fully-qualified remote-main ref when empty.
func productionResolveBase(root, baseRef string) (string, string, error) {
	if strings.TrimSpace(baseRef) == "" {
		baseRef = remoteMainRef
	}
	head, err := gitHeadOutput(root)
	if err != nil {
		return "", "", fmt.Errorf("rev-parse HEAD: %w", err)
	}
	mb, err := gitMergeBaseOut(root, "HEAD", baseRef)
	if err != nil {
		return "", strings.TrimSpace(string(head)), fmt.Errorf("merge-base HEAD %s: %w", baseRef, err)
	}
	return strings.TrimSpace(string(mb)), strings.TrimSpace(string(head)), nil
}

// productionRelFromTop returns root's path relative to its git worktree top, so
// the same subpath can be addressed inside the materialised base worktree.
func productionRelFromTop(root string) (string, error) {
	top, err := repoTopLevel(root)
	if err != nil {
		return "", fmt.Errorf("rev-parse --show-toplevel: %w", err)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	// git reports the worktree top with symlinks resolved, so resolve the root
	// the same way: otherwise a symlinked --root yields "../.." segments that
	// point outside the materialised base tree.
	absRoot, err = filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(strings.TrimSpace(string(top)), absRoot)
	if err != nil {
		return "", err
	}
	return rel, nil
}

// productionDiffLintRunner self-shells the current binary as `--lint` against
// one tree and returns its PROBLEM/NOTICE lines. It never passes --diff-base,
// so the inner run is an ordinary lint (no recursion). A base or head tree
// legitimately reports problems (exit 1); a run that did not complete is an
// error (collectInnerLint).
//
// base marks the run against the BASE tree. That run gets the inherited
// environment minus the pull request event (withoutPREvent): the PR being
// linted is the head's delivery, never the base's. This only narrows the
// environment the function already inherits; it adds no new reader of it.
func productionDiffLintRunner(treeRoot string, budget []string, changed, scope, recordBase string, base bool) ([]string, []string, error) {
	exe, err := diffLintExeFn()
	if err != nil {
		exe = "statusgen"
	}
	args := []string{"--root", treeRoot, "--lint", "--record-base", recordBase}
	if lintDetailAll {
		// Forwarded only when the caller passed --all: the inner head lint's
		// notices are what this run prints, so without --all they are the bounded
		// historical report (its could-not-check lines are NOTICE-prefixed and
		// kept below). The base-vs-head comparison itself is over PROBLEM lines,
		// which --all never changes.
		args = append(args, "--all")
	}
	for _, b := range budget {
		args = append(args, "--budget", b)
	}
	if changed != "" {
		args = append(args, "--changed", changed)
	}
	if scope != "" {
		args = append(args, "--scope", scope)
	}
	// The forge read for acceptance transitions is an explicit opt-in of the
	// parent run. Both inner runs carry it exactly when the parent was given it,
	// so a differential lint reads the same recorded approvals as a whole-tree
	// `--lint --acceptance-forge`, and the two trees are judged alike. Without
	// the opt-in neither inner run reads the forge, and the transition stays
	// could-not-check as before.
	if transitionForge {
		args = append(args, "--acceptance-forge")
	}
	cmd := exec.Command(exe, args...)
	if base {
		cmd.Env = withoutPREvent(cmd.Environ())
	}
	return collectInnerLint(cmd)
}

// diffLintExeFn names the binary the differential re-runs; tests point it at a
// built statusgen so the parent side (this process) is the code under test.
var diffLintExeFn = os.Executable

// prEventVars are the variables the decision-gate delivery check reads the
// pull request from (prDeliveryFromEvent).
var prEventVars = []string{"GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH"}

// withoutPREvent returns env without the pull request event variables, so the
// base-tree lint of a differential run is never judged against the head's PR.
func withoutPREvent(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(prEventVars, name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}
