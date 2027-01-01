package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// getwd is the seam for the tool's working directory (the worktree it runs in).
// Production uses os.Getwd; tests point it at a scratch worktree fixture without
// os.Chdir (which would race parallel processes).
var getwd = os.Getwd

// tmpBaseDir is the parent directory of the `/private/tmp/tracker-*` sanctioned prefix.
// It is a package var ONLY so white-box tests can point it at a temp
// dir; production keeps the compiled-in `/private/tmp`. It is deliberately NOT wired to
// any env var or flag — an operator-relocatable prefix would defeat the point of a
// fixed allowlist.
var tmpBaseDir = deskkit.SanctionedWorktreeTmpBase

// goos is the seam for the host OS. Production reads runtime.GOOS; white-box tests set
// it to "windows" to exercise the portable-prefix target selection without a Windows
// runner. It selects WHICH sanctioned prefix `add`/`role-init` build their target under
// (worktreeTarget), never WHETHER a path is sanctioned — the allowlist in `allowed`
// still gates both prefixes on every platform.
var goos = runtime.GOOS

var (
	// nameRe bounds the worktree <name>: a single path segment, no slashes, no leading
	// dash (arg-injection) or dot. The worktree dir is `tracker-<name>`.
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// branchRe / refRe bound the --branch and --base VALUES so a constructed git argv can
	// never smuggle an option (no leading dash) — "constructed argv only".
	branchRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	refRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
)

// auditCtx accumulates the fields for the ONE audit line every invocation emits.
// finalize is deferred so exactly one line is written no matter which branch
// returns. deskwt has no PR / head, so those stay null in the schema.
type auditCtx struct {
	verb          string
	repo          string
	detail        string
	successResult string // ResultOK unless a noop set it to ResultNoop
}

func (a *auditCtx) log(result, detail string) {
	_ = deskkit.Log(deskkit.Entry{
		Tool:       "deskwt",
		Verb:       a.verb,
		Result:     result,
		Detail:     detail,
		Repo:       a.repo,
		ArgsDigest: deskkit.ArgsDigest(os.Args[1:]),
	})
}

// finalize maps the terminal error (or success) to exactly one audit result.
func (a *auditCtx) finalize(err error) {
	// A help screen is not an invocation of the verb, so it appends NO row. The ledger this
	// would land in is append-only, never rotated, and counted per tool for the write budget
	// and the circuit breaker (deskkit/audit.go, ratelimit.go) — see helprequest.go.
	if deskkit.IsHelpRequest(err) {
		return
	}
	if err == nil {
		result := a.successResult
		if result == "" {
			result = deskkit.ResultOK
		}
		a.log(result, a.detail)
		return
	}
	var result string
	switch deskkit.ExitCodeOf(err) {
	case deskkit.ExitDisabled:
		result = deskkit.ResultDisabled
	case deskkit.ExitRateLimited:
		result = deskkit.ResultRateLimited
	case deskkit.ExitRefused:
		result = deskkit.ResultRefused
	default:
		result = deskkit.ResultUnverifiable
	}
	a.log(result, err.Error())
}

// pathGuard holds the RESOLVED (EvalSymlinks) sanctioned locations for one invocation,
// computed once from the shared git-common-dir.
type pathGuard struct {
	sharedCheckout string // resolved main-checkout root (git-common-dir's parent) — identity refusal
	commonDir      string // resolved git-common-dir itself — where the per-worktree admin dirs live
	tmpDir         string // resolved tmpBaseDir (parent of the tracker-* prefix)
	worktreesDir   string // resolved <repo-root>/.claude/worktrees
}

// newPathGuard resolves the sanctioned prefixes from the shared git-common-dir. Being
// outside a git repo (git-common-dir unresolvable) is unverifiable (exit 6), never a
// silent "assume anywhere is fine".
func newPathGuard(dir string) (*pathGuard, error) {
	commonDir, err := gitcore.CommonDir(dir)
	if err != nil || commonDir == "" {
		return nil, deskkit.Unverifiable("cannot resolve the shared git-common-dir (are we in a git repo?)", err)
	}
	root := filepath.Dir(commonDir)
	return &pathGuard{
		sharedCheckout: resolvePath(root),
		commonDir:      resolvePath(commonDir),
		tmpDir:         resolvePath(tmpBaseDir),
		worktreesDir:   resolvePath(filepath.Join(root, ".claude", "worktrees")),
	}, nil
}

// check enforces the path allowlist on a candidate path: it refuses the shared checkout BY IDENTITY,
// then requires the RESOLVED path to sit under a sanctioned prefix. It returns the
// resolved path for the caller to use as the git working dir.
func (g *pathGuard) check(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", deskkit.Unverifiable("cannot make path absolute: "+path, err)
	}
	rt := resolvePath(abs)
	if rt == g.sharedCheckout {
		return "", deskkit.Refused("refused: " + path + " is the shared checkout (" + g.sharedCheckout +
			") — refused by identity, never removed")
	}
	if !g.allowed(rt) {
		return "", deskkit.Refused("refused: " + path + " resolves to " + rt +
			", outside the sanctioned worktree prefixes (/private/tmp/tracker-* or <repo-root>/.claude/worktrees/)")
	}
	return rt, nil
}

// worktreeTarget builds the sanctioned target path for a new worktree whose leaf directory
// is `leaf` (e.g. "tracker-<name>"), choosing the prefix that is PORTABLE on the host OS:
//
//   - POSIX hosts: `<tmpBaseDir>/<leaf>` — the compiled `/private/tmp/tracker-*` prefix.
//   - Windows: `<repo-root>/.claude/worktrees/<leaf>` — the other DOCUMENTED sanctioned
//     prefix (see README + `allowed`). `/private/tmp` is not a usable absolute path on
//     Windows: filepath.Abs turns it into a drive-rooted `<drive>\private\tmp\...` that
//     resolves nowhere near the resolved tmp dir, so `allowed` refuses it and no desk
//     worktree can be created (#656). The `.claude/worktrees/` prefix lives inside the
//     repo, so it is drive-correct on every platform.
//
// This picks WHICH sanctioned prefix to target; it never widens or bypasses the allowlist —
// the returned path is still handed to `check`/`allowed`, which gates it the same on both
// platforms. The isolation guarantee is unchanged: both prefixes were already sanctioned.
func (g *pathGuard) worktreeTarget(leaf string) string {
	if goos == "windows" {
		return filepath.Join(g.worktreesDir, leaf)
	}
	return filepath.Join(tmpBaseDir, leaf)
}

// allowed reports whether a RESOLVED path is a sanctioned worktree location: a direct
// `tracker-*` child of the resolved tmp dir, or strictly under the resolved worktrees dir. The rule
// itself lives in deskkit (InSanctionedWorktreePrefix) so a tool that CREATES worktrees places them
// where this check accepts them, against the same code rather than a copy of it.
func (g *pathGuard) allowed(rt string) bool {
	return deskkit.InSanctionedWorktreePrefix(rt, g.tmpDir, g.worktreesDir)
}

// worktreePaths returns the set of registered worktree roots (resolved) for the repo
// rooted at dir. A git error is propagated so callers fail CLOSED rather than
// treat an unreadable list as "not registered" / "already gone".
func (g *pathGuard) worktreePaths(dir string) (map[string]bool, error) {
	roots, err := g.worktreeRoots(dir)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(roots))
	for _, rt := range roots {
		set[rt] = true
	}
	return set, nil
}

// worktreeRoots returns the ORDERED list of registered worktree roots (resolved) for the
// repo rooted at dir, preserving `git worktree list` order (main checkout first). A git
// error is propagated so callers fail CLOSED rather than treat an unreadable list
// as "no worktrees".
func (g *pathGuard) worktreeRoots(dir string) ([]string, error) {
	out, err := runGit(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read `git worktree list`", err)
	}
	var roots []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "worktree ") {
			wt := strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			roots = append(roots, resolvePath(wt))
		}
	}
	return roots, nil
}

// lockedWorktrees returns resolved-path → lock-reason for every LOCKED registered worktree
// under the repo rooted at dir (empty reason = locked with no `--reason`). A locked worktree
// is one git will REFUSE to remove or prune: `git worktree list --porcelain` emits a `locked`
// line — bare, or `locked <reason>` — inside that worktree's block. prune MUST consult this
// BEFORE the destructive step, otherwise it deletes the working directory and then cannot
// deregister the now-dangling admin entry (git honours the lock), leaving the worktree
// half-destroyed — directory gone, registration stranded (issue #264). Parsing is line-based
// over the porcelain block stream: a `worktree ` line opens a block, a `locked` line inside it
// marks the current path locked. Path resolution mirrors worktreeRoots (resolvePath) so keys
// compare equal to the roots the caller iterates. A git error propagates so callers fail
// CLOSED (treat unknown lock state as unsafe), never as "nothing is locked".
func (g *pathGuard) lockedWorktrees(dir string) (map[string]string, error) {
	out, err := runGit(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read `git worktree list` for lock state", err)
	}
	locked := make(map[string]string)
	var cur string
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			cur = resolvePath(strings.TrimSpace(strings.TrimPrefix(line, "worktree ")))
		case line == "locked" || strings.HasPrefix(line, "locked "):
			if cur != "" {
				locked[cur] = strings.TrimSpace(strings.TrimPrefix(line, "locked"))
			}
		}
	}
	return locked, nil
}

// dirtyTracked returns the porcelain listing of a worktree's uncommitted TRACKED changes
// (empty string = clean). Untracked files are left out: the loose-file check (loosefiles.go)
// judges them, with the ignored ones, once this gate has passed. This is the SINGLE
// implementation of the tracked-clean gate, shared by `remove` and `prune` so neither can
// drift from the other.
func dirtyTracked(rt string) (string, error) {
	repo, err := gitcore.Open(rt)
	if err != nil {
		return "", deskkit.Unverifiable("cannot check the worktree's tracked status", err)
	}
	return dirtyTrackedFrom(repo)
}

// dirtyTrackedFrom is the same gate over an ALREADY-OPEN repository handle. `prune` sweeps
// many worktrees in one pass and opens each exactly once (sweepCtx), so it reaches the gate
// through this form rather than opening the worktree a second time; `remove` opens one
// worktree and reaches it through dirtyTracked. Both run the identical check — the single
// implementation the two verbs must not drift apart on is here.
func dirtyTrackedFrom(repo *gitcore.Repo) (string, error) {
	out, err := repo.DirtyTrackedPorcelain()
	if err != nil {
		return "", deskkit.Unverifiable("cannot check the worktree's tracked status", err)
	}
	return out, nil
}

// worktreePathsFn is the seam for the registration listing the deregistration check reads.
// Production calls the guard's own method; a test replaces it to simulate the one state the
// batched form must still catch — a tree deleted from disk whose admin entry survives the
// prune — which cannot be produced with real git inside a fixture.
var worktreePathsFn = func(g *pathGuard, dir string) (map[string]bool, error) {
	return g.worktreePaths(dir)
}

// removeWorktreeDir deletes a proven-safe worktree directory and drops its now-dangling
// admin entry, then positively verifies it is gone. The delete is a plain recursive
// remove — there is NO --force and no code path that overrides a failed guard. Callers MUST
// have already passed the path/identity + tracked-clean + loose-file + pushed/merged gates; this helper
// performs the destructive step only, and is the SINGLE implementation shared by `remove`
// and `prune`.
//
// Whatever would keep git from dropping the entry is asked first, so that a refusal leaves the
// tree whole.
func removeWorktreeDir(guard *pathGuard, dir, rt string) error {
	entries := []string{entryOf(guard, rt)}
	if err := secureBeforeDelete(guard, survivingGitDir(guard, dir, nil), entries); err != nil {
		return deskkit.Unverifiable("the worktree directory "+rt+" is left whole, because its entry could not be dropped after the delete", err)
	}
	if rerr := removeWorktreeTree(guard, rt); rerr != nil {
		return rerr
	}
	return deregisterWorktrees(guard, dir, []string{rt}, entries)
}

// removeWorktreeTree performs ONLY the destructive step of a removal: the plain recursive
// delete of a path a caller has already proven safe. It drops no admin entry and verifies
// nothing — deregisterWorktrees is the other half, and every caller must run it.
//
// The split exists because the deregistration half is REPO-WIDE, not per-path: `git
// worktree prune` drops every dangling admin entry in one call, and `git worktree list
// --porcelain` reports every registration in one read. Running both per removal is an
// O(N^2) term in the worktree count (measured at ~1 s per listing on a repo with ~675
// worktrees), so `prune`, which removes many paths in one sweep, deletes inside its loop
// and deregisters ONCE afterwards. `remove` removes exactly one operator-named path and
// keeps both halves back to back, via removeWorktreeDir, exactly as it always has.
//
// It finishes, or it leaves the tree whole (removetree.go).
func removeWorktreeTree(guard *pathGuard, rt string) error {
	if rerr := deleteWorktreeTree(guard, rt); rerr != nil {
		return deskkit.Unverifiable("cannot remove the worktree directory "+rt, rerr)
	}
	return nil
}

// deregisterWorktrees drops the now-dangling admin entries of already-deleted worktree
// directories and POSITIVELY verifies that each named path is gone from the registration
// list. It runs `git worktree prune` once and `git worktree list --porcelain` once,
// however many paths it is given — the verification is BATCHED, never dropped.
//
// A path still registered after the prune is reported by name. Callers treat that as the
// removal having failed for that path (it is not counted as removed), which is the same
// verdict the per-path form reached; only the number of git invocations differs.
//
// entries are the ids of these worktrees, whose commits the caller has proven safe.
func deregisterWorktrees(guard *pathGuard, dir string, paths, entries []string) error {
	if len(paths) == 0 {
		return nil
	}
	stranded, err := strandedAfterDeregister(guard, dir, paths, entries)
	if err != nil {
		return err
	}
	if len(stranded) != 0 {
		return deskkit.Unverifiable("worktree removed from disk but "+strings.Join(stranded, ", ")+" is still registered after prune", nil)
	}
	return nil
}

// strandedAfterDeregister runs the same single prune + single listing as
// deregisterWorktrees and returns the SUBSET of paths that are still registered, rather
// than one error for the batch. prune needs the subset: a sweep that deleted 20 trees and
// could not deregister 1 must still count the other 19 as removed and report that one by
// name, so the batching cannot turn a per-path verdict into an all-or-nothing one.
func strandedAfterDeregister(guard *pathGuard, dir string, paths, entries []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	gitDir := survivingGitDir(guard, dir, paths)
	out, prErr := pruneRegistrations(guard, gitDir, entries, false)
	reportSecured(gitDir, out)
	if prErr != nil {
		return nil, deskkit.Unverifiable("git worktree prune failed after removing "+strings.Join(paths, ", "), prErr)
	}
	set, lerr := worktreePathsFn(guard, gitDir)
	if lerr != nil {
		return nil, lerr
	}
	var stranded []string
	for _, rt := range paths {
		if set[rt] {
			stranded = append(stranded, rt)
		}
	}
	return stranded, nil
}

// survivingGitDir picks the directory the deregistration git calls run in. It is the
// caller's dir, unless that dir is one of the trees just deleted or sits inside one: then
// it is the shared git-common-dir, which a worktree removal never touches. A worker that
// runs `deskwt remove` from inside its own home deletes its own working directory; git
// started there cannot chdir, prints nothing, and the registration stayed `prunable`
// until someone pruned by hand in the shared checkout (#4272). git works from inside the
// common dir for both `worktree prune` and `worktree list`, bare or not.
func survivingGitDir(guard *pathGuard, dir string, removed []string) string {
	rd := resolvePath(dir)
	for _, rt := range removed {
		if rd == rt || strings.HasPrefix(rd, rt+string(filepath.Separator)) {
			return guard.commonDir
		}
	}
	if _, err := os.Stat(dir); err != nil {
		return guard.commonDir
	}
	return dir
}

// runAdd implements `deskwt add <name> [--branch B | --detach] [--base origin/main]`: create a
// worktree at `<tmpBaseDir>/tracker-<name>` on a NEW branch that TRACKS the base (so a
// fresh worktree is immediately clean & up-to-date, satisfying remove's upstream check).
//
// --detach (#1309 item 6) cuts the worktree as a DETACHED HEAD at the base instead: no branch
// is created, named, or collided with. It is the verifier's shape — a verifier runs a Verify
// table against merged main and never pushes a branch, so a brief's still-existing feature
// branch (delivered, sitting in a stale worker worktree) must not be able to refuse it.
// `deskwt remove` already accepts a detached HEAD whose commit is proven on a remote (#851),
// so the lifecycle closes. --detach and --branch are mutually exclusive.
// semantic: S-worktree
func runAdd(o addOpts) (err error) {
	ac := &auditCtx{verb: "add"}
	defer func() { ac.finalize(err) }()

	// The one Cobra tree (cli.go) parsed every flag and the single <name> before this
	// handler ran. The body reads the parsed values through the names it always used.
	branch, detach, base, upstream := &o.branch, &o.detach, &o.base, &o.upstream
	role, dryRun, lockSession, adoptRun := &o.role, &o.dryRun, &o.lockSession, &o.adoptRun
	name := o.name
	if !nameRe.MatchString(name) || strings.Contains(name, "..") {
		return deskkit.Refused("refused: <name> must be a single safe segment (no slashes, no leading dash/dot, no '..')")
	}
	if *detach && *branch != "" {
		return deskkit.Refused("refused: --detach and --branch are mutually exclusive — a detached worktree names no branch")
	}
	// The session id lands in the lock reason, which sessionFromLockReason later parses
	// back to a roster beacon filename: the same single-safe-segment rule as <name>.
	if *lockSession != "" && (!nameRe.MatchString(*lockSession) || strings.Contains(*lockSession, "..")) {
		return deskkit.Refused("refused: --lock-session must be a single safe segment (no slashes, no leading dash/dot, no '..')")
	}
	br := *branch
	if br == "" {
		br = name
	}
	if !*detach && (!branchRe.MatchString(br) || strings.Contains(br, "..")) {
		return deskkit.Refused("refused: --branch must be a plain branch name (no leading dash, no '..')")
	}
	if !refRe.MatchString(*base) || strings.Contains(*base, "..") {
		return deskkit.Refused("refused: --base must be a plain ref (no leading dash, no '..')")
	}

	if *upstream != "" {
		if *detach || !pinnedHeadRe.MatchString(*base) || !strings.HasPrefix(*upstream, "refs/remotes/") || !refRe.MatchString(*upstream) || strings.Contains(*upstream, "..") {
			return deskkit.Refused("refused: --upstream requires a full commit --base and a fully qualified remote branch, without --detach")
		}
	}
	if o.handoffBrief && (*adoptRun == "" || *role != "worker" || *upstream != "refs/remotes/origin/"+br) {
		return deskkit.Refused("--handoff-brief requires --role worker, --adopt-run and the PR branch on origin as --upstream")
	}
	if *adoptRun != "" && (*upstream == "" || !nameRe.MatchString(*adoptRun) || strings.Contains(*adoptRun, "..")) {
		return deskkit.Refused("refused: --adopt-run requires --upstream and a single safe run key segment")
	}
	// --verify-parent (#7972): the verifier shape only — a detached home, never a resumed
	// or adopted one, whose siblings are snapshots this run alone owns.
	if o.verifyParent && (!*detach || *upstream != "" || *adoptRun != "") {
		return deskkit.Refused("refused: --verify-parent requires --detach and takes neither --upstream nor --adopt-run")
	}
	if len(o.siblings) > 0 && !o.verifyParent {
		return deskkit.Refused("refused: --sibling requires --verify-parent (a snapshot lives only in a per-run parent)")
	}
	if serr := checkSiblingNames(o.siblings, "tracker-"+name); serr != nil {
		return serr
	}

	// Resolve the commit identity to STAMP now, BEFORE any worktree exists, so an unbound
	// --role refuses fail-closed rather than leaving a half-provisioned worktree behind. When
	// --role is omitted, botName/botEmail stay empty and the worktree's identity is CLEARED
	// after creation instead (clearCommitIdentity) — the no-inherit floor: a worktree from a
	// bare `deskwt add` must never silently commit under the shared checkout's identity. The
	// role is folded from either vocabulary (token role or loop name) through the same
	// resolveRoleKey role-init uses, and the identity through the same shared deskkit resolver.
	var botName, botEmail, roleKey string
	if strings.TrimSpace(*role) != "" {
		key, ok := resolveRoleKey(*role)
		if !ok {
			return deskkit.Refused("refused: --role " + *role + " is not a desk role; must be one of: " + roleSpellings())
		}
		roleKey = key
		n, e, ierr := deskkit.RoleWorktreeCommitIdentity(key)
		if ierr != nil {
			return ierr
		}
		botName, botEmail = n, e
	}

	// --dry-run: report the after_create hook plan and touch nothing (no claim, no worktree).
	if *dryRun {
		line, herr := lifecyclePlan(deskkit.HookAfterCreate)
		if herr != nil {
			return herr
		}
		fmt.Fprintln(os.Stderr, line)
		ac.successResult = deskkit.ResultDryRun
		ac.detail = "dry-run add " + name + " (" + line + ")"
		return nil
	}

	dir, gerr := getwd()
	if gerr != nil {
		return deskkit.Unverifiable("cannot resolve working directory", gerr)
	}

	repo, rerr := currentRepo(dir)
	if rerr != nil {
		return rerr
	}
	ac.repo = repo
	if !deskkit.IsAllowedRepo(repo) {
		return deskkit.Refused("refused: origin " + repo + " is not in the desk-tools repo set")
	}

	// PUSH-transport custody gate (#861). The new worktree inherits THIS checkout's remote,
	// so an SSH push URL here is an SSH push URL there — and a bot session pushing over SSH
	// goes out under a human's key while its commits read as the App's. Refuse now, before
	// the branch and the worktree exist, rather than after an agent has filled them.
	//
	// With --role the worktree does NOT inherit the transport: wireRoleTransport (below,
	// transport.go) replaces it at worktree scope with the role App's https transport and
	// REFUSES — rolling the worktree back — unless git then resolves exactly that URL for
	// fetch and push — a stricter check than this gate's, on the transport the worktree will
	// actually use rather than the one it would have inherited.
	if roleKey == "" {
		if terr := pushTransportGate(dir, "add"); terr != nil {
			return terr
		}
	}

	// --base must resolve to EXACTLY ONE ref. An ambiguous short name is could-not-check,
	// not a coin flip: git resolves it at exit 0 with only a stderr warning, so this must
	// be checked BEFORE rev-parse, whose --quiet swallows that warning entirely
	// (see ambiguousbase.go; docs/three-state-instrument-rule.md sub-rule 1).
	if aerr := checkBaseUnambiguous(dir, *base); aerr != nil {
		return aerr
	}
	// --base must resolve to a commit, else exit 6.
	baseRepo, berr := gitcore.Open(dir)
	if berr != nil {
		return deskkit.Unverifiable("refused: --base "+*base+" does not resolve to a commit", berr)
	}
	if ok, verr := baseRepo.CommitVerifyQuiet(*base); verr != nil || !ok {
		return deskkit.Unverifiable("refused: --base "+*base+" does not resolve to a commit", verr)
	}

	if *upstream != "" {
		if err := checkPinnedUpstream(dir, *base, *upstream); err != nil {
			return err
		}
	}

	guard, perr := newPathGuard(dir)
	if perr != nil {
		return perr
	}
	target := guard.worktreeTarget("tracker-" + name)
	// A verifier home with --verify-parent sits one level down, in its own per-run parent
	// under <repo-root>/.claude/worktrees/ — a prefix the guard already admits. The path is
	// still checked below; nothing about the allowlist changes.
	parent := ""
	if o.verifyParent {
		parent = filepath.Join(guard.worktreesDir, verifyParentName(name))
		target = filepath.Join(parent, "tracker-"+name)
	}
	if _, cerr := guard.check(target); cerr != nil {
		return cerr
	}
	// adopt hands a proven-finished home back as this call's home (adoptfinished.go), or
	// keeps the refusal it was offered and says which clause of the proof failed.
	adopt := func(candidate, refusal string, report func() string) error {
		rt, why, aerr := adoptProof(guard, dir, candidate, br, *base, *adoptRun)
		if aerr != nil {
			return aerr
		}
		handoff := false
		if why != "" {
			refusal += " Not adopted as a finished home of run " + *adoptRun + ": " + why + "."
			if !o.handoffBrief {
				return deskkit.Refused(refusal + report())
			}
			rt, aerr = briefHandoff(guard, dir, candidate, repo, br, *base, *adoptRun)
			if aerr != nil {
				return fmt.Errorf("%s Brief handoff: %w%s", refusal, aerr, report())
			}
			handoff = true
		}
		detail, perr := adoptedHome{guard: guard, dir: dir, rt: rt, br: br, upstream: *upstream, runKey: *adoptRun,
			roleKey: roleKey, name: botName, email: botEmail, repo: repo, lockSession: *lockSession}.provision()
		if perr != nil {
			return perr
		}
		note := "adopted finished home " + rt + " of run " + *adoptRun + " (branch " + br + " at " + *base + "; clean, unlocked)"
		if handoff {
			note = "resumed the same session's brief checkout " + rt + " for " + *adoptRun
		}
		ac.detail = note + "; " + detail
		fmt.Fprintln(os.Stderr, "deskwt: "+note)
		fmt.Fprintln(os.Stderr, "deskwt: "+detail+" at "+rt)
		fmt.Println(rt)
		if handoff {
			fmt.Println(deskkit.BriefHandoffReceipt)
		}
		return nil
	}

	// Never clobber an existing target. Only --adopt-run's proof reuses one.
	if _, serr := os.Lstat(target); serr == nil {
		refusal := "refused: target already exists (never clobbered): " + target
		if *adoptRun != "" {
			return adopt(target, refusal, func() string { return "" })
		}
		return deskkit.Refused(refusal)
	} else if !os.IsNotExist(serr) {
		return deskkit.Unverifiable("cannot stat target "+target, serr)
	}
	// The per-run parent is never clobbered either: an existing one belongs to another run.
	// Every sibling's merged main is resolved before anything is created.
	var sources []siblingSource
	if parent != "" {
		if _, perr := os.Lstat(parent); perr == nil {
			return deskkit.Refused("refused: per-run parent already exists (never clobbered): " + parent)
		} else if !os.IsNotExist(perr) {
			return deskkit.Unverifiable("cannot stat per-run parent "+parent, perr)
		}
		var rerr error
		if sources, rerr = resolveSiblingSources(guard, o.siblings); rerr != nil {
			return rerr
		}
	}
	// A home of an EARLIER session holding the branch is the other shape a resume meets.
	if *adoptRun != "" {
		holders, herr := branchHolders(dir)
		if herr != nil {
			return herr
		}
		if wt, held := holders["refs/heads/"+br]; held {
			return adopt(wt, heldBranchRefusal(br, wt), func() string { return holderReport(guard, dir, wt, *adoptRun) })
		}
	}

	// A local branch of this name may already exist in the SHARED refs store — worktrees
	// share one — left behind by an abandoned dispatch. `git worktree add -b` dies on that
	// with a message no wrapper surfaces, so the collision is resolved HERE, by name:
	// reclaimed when it is a proven-empty leftover, refused (naming the holding worktree or
	// the unpushed commit count) when it is not. See branchcollision.go.
	// A detached worktree touches no branch, so there is no collision to resolve.
	reclaimed := ""
	if !*detach {
		var cerr error
		reclaimed, cerr = reclaimStaleBranch(guard, dir, br, *base)
		if cerr != nil {
			return cerr
		}
		if reclaimed != "" {
			fmt.Fprintln(os.Stderr, "deskwt: "+reclaimed)
		}
	}

	// Ensure the sanctioned parent prefix exists. On POSIX `/private/tmp` is already there;
	// the `<repo-root>/.claude/worktrees/` prefix (Windows target, and any first use) may not
	// be, and `git worktree add` does not create missing PARENT dirs — only the leaf. MkdirAll
	// touches only the sanctioned parent, never the never-clobbered leaf checked above.
	// A per-run parent is NOT made here: provisionVerifyParent creates it exclusively.
	if parent == "" {
		if merr := os.MkdirAll(filepath.Dir(target), 0o755); merr != nil {
			return deskkit.Unverifiable("cannot create the sanctioned worktree parent dir "+filepath.Dir(target), merr)
		}
	}
	// The per-run parent: an EXCLUSIVE mkdir (two runs can never share one), its marker,
	// each sibling's read-only snapshot and the empty module cache, all before the home
	// exists. Any failure removes the parent and creates no worktree.
	snapDetail := ""
	if parent != "" {
		if snapDetail, err = provisionVerifyParent(guard, parent, "tracker-"+name, sources); err != nil {
			return err
		}
		// The one choke point for the parent: from here on, ANY error return removes it,
		// whether or not the failing branch remembered to clean up after itself. Without this, a
		// failure branch that removed only the home left verify-<key>/ behind, and every
		// same-name re-dispatch was refused until prune's fresh-worktree window passed.
		defer func() {
			if err != nil {
				if perr := removeVerifyParent(parent); perr != nil {
					err = fmt.Errorf("%w; rollback of the per-run parent failed: %v", err, perr)
				}
			}
		}()
	}
	// Reserve the leaf exclusively before git can write it. One cleanup path owns
	// every subsequent failure; no caller can infer ownership from a path or stderr.
	// Deferred calls run last-in first-out, so the home is rolled back before the
	// per-run parent's own deferred removal above runs.
	owned, oerr := reserveAddTarget(target)
	if oerr != nil {
		return oerr
	}
	defer func() { _ = owned.root.Close() }()
	defer func() {
		if err != nil {
			if note := rollbackFailedAdd(guard, dir, target, owned); note != "" {
				err = fmt.Errorf("%w%s", err, note)
			}
		}
	}()
	// Local-only verb: NO AllowWrite (deskkit/ratelimit.go "Verb classes"). Constructed
	// argv only; no caller flag reaches git, and no --force exists.
	if *detach {
		if _, aerr := runGit(dir, "worktree", "add", "--detach", target, *base); aerr != nil {
			return deskkit.Unverifiable("git worktree add --detach failed: could not check out "+*base+" at "+target, aerr)
		}
	} else if *upstream != "" {
		// Checkout uses the immutable commit; tracking is configured separately.
		// --no-track also overrides branch.autoSetupMerge from operator config.
		if _, aerr := runGit(dir, "worktree", "add", "--no-track", "-b", br, target, *base); aerr != nil {
			return deskkit.Unverifiable("git worktree add failed at pinned commit "+*base, aerr)
		}
		if _, uerr := runGit(target, "branch", "--set-upstream-to", *upstream, br); uerr != nil {
			return deskkit.Unverifiable("cannot set pinned worktree upstream", uerr)
		}
	} else if _, aerr := runGit(dir, "worktree", "add", "--track", "-b", br, target, *base); aerr != nil {
		// Name what was attempted. A failure here is the operator's work item, and a message
		// that says only "it failed" sends them to raw git to find out what.
		return deskkit.Unverifiable("git worktree add failed: could not create branch "+br+" at "+target+
			" off "+*base, aerr)
	}
	// Positively verify the worktree now exists (prove success, don't assume it).
	set, lerr := guard.worktreePaths(dir)
	if lerr != nil {
		return lerr
	}
	if !set[resolvePath(target)] {
		return deskkit.Unverifiable("git worktree add reported success but "+target+" is not in `git worktree list`", nil)
	}

	// IDENTITY, worktree-scoped (#1490). A new linked worktree reads user.name/user.email
	// from the SHARED .git/config, so without this it commits under whatever identity the
	// shared checkout carries. With --role it is STAMPED to that role's App identity; without
	// --role it is CLEARED (shadowed with an empty worktree-scoped value), which fails a
	// commit closed rather than letting it inherit an unrelated identity. Both write only the
	// new worktree's own config (extensions.worktreeConfig), never the shared checkout's.
	identityDetail := ""
	if roleKey != "" {
		if serr := setCommitIdentity(resolvePath(target), botName, botEmail); serr != nil {
			return serr
		}
		identityDetail = "identity " + deskkit.RoleIdentityLabel(roleKey)
		// TRANSPORT, worktree-scoped (#861): the role App's own https fetch+push URL and its
		// credential helper, replacing whatever the shared checkout's origin carries. Refused
		// and rolled back when git does not then resolve exactly that transport.
		transportDetail, terr := wireRoleTransport(resolvePath(target), roleKey, repo)
		if terr != nil {
			return terr
		}
		identityDetail += "; " + transportDetail
	} else {
		if serr := clearCommitIdentity(resolvePath(target)); serr != nil {
			return serr
		}
		identityDetail = "identity CLEARED (no --role; a commit here fails closed until an identity is set)"
	}

	// after_create — runs on a NEWLY created worktree only (we are past the never-clobber
	// guard, so this is always a fresh path). FATAL failure class: a hook that fails ABORTS
	// creation, so the just-made worktree is rolled back rather than left half-provisioned
	// with, e.g., no credential helper. The hook runs with cwd = the new worktree.
	if _, herr := runLifecycleHook(deskkit.HookAfterCreate, deskkit.HookEnv{
		RunKey: name, Worktree: resolvePath(target), Repo: repo,
	}); herr != nil {
		return deskkit.Unverifiable("after_create hook failed at "+target, herr)
	}

	// LOCK last: the rollbacks above delete the tree and prune its registration, and git
	// never prunes a locked entry. A lock that cannot be taken rolls the worktree back —
	// a caller that asked for a session lock must never get an unlocked tree prune could
	// treat as ownerless.
	if *lockSession != "" {
		if lerr := lockForSession(guard, dir, resolvePath(target), *lockSession); lerr != nil {
			return lerr
		}
		identityDetail += "; locked for session " + *lockSession
	}

	ac.detail = "added " + target + " (branch " + br + " tracking " + *base + "; " + identityDetail + ")"
	if *detach {
		ac.detail = "added " + target + " (detached HEAD at " + *base + ", no branch; " + identityDetail + ")"
	}
	if reclaimed != "" {
		ac.detail += "; " + reclaimed
	}
	if snapDetail != "" {
		ac.detail += "; " + snapDetail
		fmt.Fprintln(os.Stderr, "deskwt: "+snapDetail)
	}
	// The identity line goes to STDERR: stdout stays the bare worktree path, the machine
	// contract deskdispatch and the launcher read as the home. A hand run still SEES which
	// identity (or the cleared state) its new worktree carries.
	fmt.Fprintln(os.Stderr, "deskwt: "+identityDetail+" at "+target)
	fmt.Println(target)
	return nil
}

// runRemove implements `deskwt remove <path>`: refuse unless the RESOLVED path is a
// sanctioned, registered worktree that is clean, holds no loose file, is fully pushed, and is NOT the
// shared checkout; then `git worktree remove` + prune. There is no --force flag.
func runRemove(o removeOpts) (err error) {
	ac := &auditCtx{verb: "remove"}
	defer func() { ac.finalize(err) }()

	// The flags are --dry-run (report the before_remove hook plan, touch nothing) and
	// --claim-repo (name the claim repository of a home that records none; it relaxes no gate).
	// A stray flag — e.g. --force — is a parse error in the Cobra tree (cli.go) before this
	// handler runs. There is NO force / override flag anywhere in this tool.
	dryRun := &o.dryRun
	path := o.path
	if o.claimRepo != "" && !deskkit.ValidRepoSlug(o.claimRepo) {
		return &deskkit.DeskError{Code: cli.ExitUsage, Msg: "deskwt remove: --claim-repo takes <owner>/<name>, got " + fmt.Sprintf("%q", o.claimRepo)}
	}

	// --dry-run: report the before_remove hook plan and touch nothing.
	if *dryRun {
		line, herr := lifecyclePlan(deskkit.HookBeforeRemove)
		if herr != nil {
			return herr
		}
		fmt.Fprintln(os.Stderr, line)
		ac.successResult = deskkit.ResultDryRun
		ac.detail = "dry-run remove " + path + " (" + line + ")"
		return nil
	}

	dir, gerr := getwd()
	if gerr != nil {
		return deskkit.Unverifiable("cannot resolve working directory", gerr)
	}

	guard, perr := newPathGuard(dir)
	if perr != nil {
		return perr
	}
	// Path safety FIRST — identity (shared checkout) then the RESOLVED-prefix match —
	// BEFORE registration/dirty/upstream, so a symlink resolving outside the prefix is
	// caught by the resolved-path logic itself, not incidentally by "not registered".
	rt, cerr := guard.check(path)
	if cerr != nil {
		return cerr
	}
	// Must be a registered worktree of this repo.
	set, lerr := guard.worktreePaths(dir)
	if lerr != nil {
		return lerr
	}
	if !set[rt] {
		return deskkit.Refused("refused: " + path + " is not a registered worktree (`git worktree list`)")
	}
	if _, statErr := os.Lstat(filepath.Join(rt, ".git")); !os.IsNotExist(statErr) {
		admin, err := ownAdminEntry(guard, rt)
		if err != nil {
			return err
		}
		if hasReviewReceipt(admin) {
			if wd := resolvePath(dir); wd == rt || strings.HasPrefix(wd, rt+string(filepath.Separator)) {
				return deskkit.Refused("cannot retire the current review checkout")
			}
			if why := retireReview(guard, newSweepCtx(dir), dir, rt, admin, "", pruneOpts{minIdle: defaultMinIdle}); why != "" {
				return deskkit.Refused("review retirement held: " + why)
			}
			ac.repo, ac.detail = repoOrEmpty(dir), "review checkout retired"
			_, _ = fmt.Fprintln(os.Stdout, ac.detail)
			return nil
		}
	}
	// A registration with NO git link left (an empty-directory husk, or a directory that is
	// already gone) cannot be opened, so the tracked-clean and pushed gates below cannot run
	// on it. huskremove.go clears it under its own, stricter bar — nothing in the directory,
	// nothing holding it open, a recoverable HEAD, the lock's owner matched — instead of
	// exiting 6 and leaving the branch registered forever (#1905).
	if handled, huskDetail, herr := removeHusk(guard, dir, rt); handled {
		if herr != nil {
			return herr
		}
		ac.repo = repoOrEmpty(dir)
		ac.detail = huskDetail
		pnote, perr := clearParentAfterRemove(guard, dir, rt)
		ac.detail += pnote
		if perr != nil {
			return perr
		}
		fmt.Println("removed " + path)
		return nil
	}
	// Dirty TRACKED tree blocks removal (the uncommitted-work guard). Untracked and ignored
	// files are asked about below, once the cheaper gates have passed.
	dirtyOut, derr := dirtyTracked(rt)
	if derr != nil {
		return derr
	}
	if dirtyOut != "" {
		return deskkit.Refused("refused: worktree has uncommitted TRACKED changes — commit or discard them first:\n" + dirtyOut)
	}
	// Pushed-work guard: a worktree carrying commits that are not PROVABLY on the remote is
	// refused. The invariant is "never remove unpushed work" — but "no upstream branch" and
	// "not present on the remote" are DIFFERENT questions, and only the second justifies a
	// refusal. Two worktree shapes, two proofs:
	//
	//   - A BRANCH proves pushed through its upstream: it must HAVE an upstream and be 0
	//     commits ahead of it.
	//   - A DETACHED HEAD has no upstream by construction — the review kit checks an MR/PR
	//     head out detached, because reviewing a head commit is exactly what that means. Such
	//     a worktree is never an ancestor of origin/main and has no @{u}, so the old blanket
	//     "detached ⇒ refuse" wedged the review lane permanently: prune skipped it (unmerged),
	//     remove refused it, and the next dispatch on the lane key could not create its
	//     worktree (#851). A detached HEAD proves pushed a different way: its commit is
	//     reachable from a remote-tracking ref (it was fetched FROM the remote), so removing
	//     the worktree loses nothing. A detached HEAD whose commit is on NO remote is
	//     genuinely-unpushed work and is STILL refused — the invariant is unchanged; only the
	//     provably-pushed reviewer case becomes removable, which unwedges the lane.
	wtRepo, wterr := gitcore.Open(rt)
	if wterr != nil {
		return deskkit.Unverifiable("cannot resolve the worktree's branch", wterr)
	}
	branch, berr := wtRepo.AbbrevRefHEAD()
	if berr != nil {
		return deskkit.Unverifiable("cannot resolve the worktree's branch", berr)
	}
	if branch == "HEAD" || branch == "" {
		pushed, perr := detachedHeadOnRemote(rt)
		if perr != nil {
			return perr
		}
		if !pushed {
			return deskkit.Refused("refused: worktree is in detached HEAD whose commit is on no remote " +
				"(cannot prove it is pushed) — refusing to remove")
		}
		// Provably pushed → past the guard. The upstream / ahead-count checks below are
		// branch-only (a detached HEAD has no @{u}), so they are skipped for this shape.
	} else {
		upstream, uerr := wtRepo.UpstreamRef()
		if uerr != nil {
			return deskkit.Refused("refused: branch " + branch + " has no upstream (cannot prove its commits are pushed) — refusing to remove")
		}
		aheadN, aerr := wtRepo.AheadCount(upstream, "HEAD")
		if aerr != nil {
			return deskkit.Unverifiable("cannot count unpushed commits", aerr)
		}
		if aheadN != 0 {
			return deskkit.Refused(fmt.Sprintf("refused: branch %s has %d unpushed commit(s) ahead of its upstream — refusing to remove", branch, aheadN))
		}
	}

	if err := startedInsideHold(guard, dir, rt); err != nil {
		return err
	}

	// Local-only verb: NO AllowWrite and NO --force anywhere. git's own `worktree remove` is
	// not the gate: it deletes ignored files without a word. The tool's OWN guards are: the
	// path is proven to be a sanctioned, registered worktree that is tracked-clean and fully
	// pushed, and refuseLooseFiles below proves it holds no untracked file and no ignored
	// file but rebuildable output. removeWorktreeDir does the plain recursive
	// remove + prune + positive-gone verification — the SAME primitive `prune` uses;
	// there is no code path that overrides a failed guard.

	// OWNER — judged BEFORE anything is deleted. git never prunes a locked registration, so
	// deleting a locked tree stranded its registration (exit 6, branch still held) — and did
	// so to a tree another live session had locked. A session's own end-of-PR remove of its
	// own locked home is the normal case: the caller's OWN session's lock is retired just
	// before the delete. Every other lock on the target is refused with the tree untouched — including one
	// whose roster beacon looks old: a beacon is stamped only when its session mutates the
	// roster, so a long-quiet beacon is no evidence the owner is gone, and this tree still
	// has no open-handle probe behind it. A dead session's tree goes through `deskwt prune --reap-dead-sessions`, which
	// holds on the same loose files. Because the session id is self-asserted and inherited, the
	// own-lock arm also refuses a tree whose `git status` lists anything. The lock check covers the
	// TARGET's lock only; a worktree nested inside it, under an ignored path or not, is a loose
	// file to the check below and refuses the removal.
	locked, lerr := guard.lockedWorktrees(dir)
	if lerr != nil {
		return lerr
	}
	lockReason, isLocked := locked[rt]
	lockNote := ""
	// The dispatch claim (claimfree.go): a home whose run's claim is still held — or cannot be
	// read — is a live run's, and is refused whether or not anything locked it. A home whose
	// claim is RELEASED has no owner left, so a lock its agent left behind no longer refuses
	// it; the untracked-inclusive status read below still does, exactly as for an own lock.
	claim, cerr := claimForRemove(guard, dir, rt, o.claimRepo)
	if cerr != nil {
		return cerr
	}
	if claim.holds() {
		if claim.state == claimUnknown {
			return deskkit.Unverifiable("cannot remove "+rt+": "+claim.why, nil)
		}
		return deskkit.Refused("refused: " + rt + " belongs to a live dispatched run: " + claim.why +
			" — release the claim first, or let `deskwt prune --reap-dead-sessions` clear it after release")
	}
	if isLocked {
		ok, why := ownLockOwner(lockReason)
		if !ok && claim.releasedOwner() && strings.TrimSpace(lockReason) != gitInitLockReason {
			ok, why = true, claim.why
		}
		if !ok {
			return deskkit.Refused("refused: " + rt + " is locked (" + lockReasonText(lockReason) + ") and " + why)
		}
		// The same read the recipe tells the session to run: git's own status, with untracked
		// files forced on whatever status.showUntrackedFiles says. A submodule's own files are
		// refuseLooseFiles' business below. go-git's status is NOT used here: it ignores
		// core.excludesFile and, in a linked worktree, info/exclude, so it refused a tree the
		// recipe's command reports clean.
		// The read is bound to the target: every inherited GIT_* variable (GIT_DIR,
		// GIT_WORK_TREE, GIT_CONFIG_*) is dropped, which would otherwise point this destructive
		// gate at another tree or another exclude file (deadsession.go states the rule). The
		// fsmonitor hook is turned off so the gate runs no configured program.
		dirty, derr := targetGitStatus(guard.commonDir, rt)
		if hold := (configHoldError{}); errors.As(derr, &hold) {
			return deskkit.Refused("refused: " + rt + " was not removed: " + hold.why)
		}
		if derr != nil {
			return deskkit.Unverifiable("cannot check "+rt+" for untracked files before retiring its lock", derr)
		}
		if rows := strings.Trim(dirty, "\r\n"); strings.TrimSpace(rows) != "" {
			return deskkit.Refused("refused: " + rt + " holds untracked or uncommitted files that removing it would delete — commit or move them first:\n" + capRows(rows, 10))
		}
		lockNote = "; lock retired: " + why
	}
	// Untracked files, and ignored files nothing rebuilds, exist only here (loosefiles.go).
	if err := refuseLooseFiles(guard.commonDir, rt); err != nil {
		return err
	}
	if claim.releasedOwner() {
		// The claim was read before the status gate above; a resume may have re-acquired it
		// since. Re-read the one key just before the unlock and the delete.
		if why := claimStillFree(dir, claim.remote, claim.key); why != "" {
			return deskkit.Unverifiable("cannot remove "+rt+": "+why, nil)
		}
	}

	// before_remove — runs before deletion. LOGGED failure class: a hook failure is reported
	// but the deletion PROCEEDS (a cleanup hook that fails must never strand a worktree the
	// caller asked to remove). The hook runs with cwd = the worktree about to be removed.
	// The repo is read BEFORE the delete: dir may be the home itself (#4272), gone after it.
	ac.repo = repoOrEmpty(dir)
	if _, herr := runLifecycleHook(deskkit.HookBeforeRemove, deskkit.HookEnv{
		RunKey: filepath.Base(rt), Worktree: rt, Repo: ac.repo,
	}); herr != nil {
		fmt.Fprintln(os.Stderr, "deskwt: before_remove hook failed (deletion proceeds): "+herr.Error())
	}

	// Asked again: the hook, or anything still running, may have written since. It comes before
	// the unlock, so a refusal leaves the lock as it was.
	if err := refuseLooseFiles(guard.commonDir, rt); err != nil {
		return err
	}
	if isLocked {
		if _, uerr := runGit(dir, "worktree", "unlock", rt); uerr != nil {
			return deskkit.Unverifiable("could not unlock "+rt+" before removing it", uerr)
		}
	}
	if rmErr := removeWorktreeDir(guard, dir, rt); rmErr != nil {
		if isLocked {
			if _, relErr := runGit(survivingGitDir(guard, dir, []string{rt}), "worktree", "lock", "--reason", lockReason, rt); relErr != nil {
				return deskkit.Unverifiable("could not remove "+rt+" and could not restore its lock: "+rmErr.Error(), relErr)
			}
			fmt.Fprintln(os.Stderr, "deskwt: removal failed; the original lock on "+rt+" was restored")
		}
		return rmErr
	}
	ac.detail = "removed " + rt + lockNote
	// A verifier home's per-run parent (#7972) holds its sibling snapshots and module
	// cache; with the home gone, the whole parent goes under verifyParentHold.
	pnote, perr := clearParentAfterRemove(guard, dir, rt)
	ac.detail += pnote
	if perr != nil {
		return perr
	}
	fmt.Println("removed " + path)
	return nil
}

// detachedHeadOnRemote reports whether the worktree's DETACHED HEAD commit is provably
// present on the remote — reachable from at least one remote-tracking ref under
// refs/remotes/. A detached HEAD has no upstream branch to compare against (the review kit
// checks an MR/PR head out detached by construction), so "is this pushed?" cannot be
// answered by @{u}. It is answered here instead: a commit contained in a remote-tracking
// ref was fetched FROM the remote and so cannot be lost by removing the worktree. A commit
// on NO remote is genuinely-unpushed work and the caller refuses it — the
// never-remove-unpushed-work invariant. A git read that cannot be performed is Unverifiable
// so the caller fails CLOSED (leaves the worktree), never a silent "assume pushed".
func detachedHeadOnRemote(rt string) (bool, error) {
	repo, err := gitcore.Open(rt)
	if err != nil {
		return false, deskkit.Unverifiable("cannot resolve the detached HEAD commit", err)
	}
	head, err := repo.Resolve("HEAD")
	if err != nil {
		return false, deskkit.Unverifiable("cannot resolve the detached HEAD commit", err)
	}
	// Every remote-tracking ref that has <commit> as an ancestor; a non-empty result
	// means the commit is on the remote. Built on gitcore.Repo.Refs, which (unlike real
	// `for-each-ref`) does not surface the SYMBOLIC ref refs/remotes/<name>/HEAD — that
	// alias always mirrors another hash ref this DOES see (e.g. refs/remotes/origin/main),
	// so a commit reachable via the alias is always also reachable via the ref it mirrors;
	// see RefsContaining's doc comment.
	names, err := repo.RefsContaining(head.String(), "refs/remotes/")
	if err != nil {
		return false, deskkit.Unverifiable("cannot check whether the detached HEAD commit is present on any remote", err)
	}
	return len(names) != 0, nil
}

// resolvePath returns p with symlinks resolved on its longest EXISTING ancestor and the
// non-existent tail preserved and cleaned. It is the load-bearing path primitive: the
// prefix/identity checks compare RESOLVED paths, so a symlink pointing outside a
// sanctioned prefix cannot masquerade as inside it. On a path whose ancestors are all
// unresolvable it returns the cleaned input (still subject to the prefix/identity check,
// which refuses it).
func resolvePath(p string) string {
	p = filepath.Clean(p)
	cur := p
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			full := resolved
			for i := len(tail) - 1; i >= 0; i-- {
				full = filepath.Join(full, tail[i])
			}
			return filepath.Clean(full)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// currentRepo verifies dir is inside a git worktree and returns its origin repo in
// owner/name form. Any state it cannot positively verify is unverifiable (exit 6).
func currentRepo(dir string) (string, error) {
	_, repo, err := currentOrigin(dir)
	return repo, err
}

// currentOrigin is currentRepo returning, beside the owner/name slug, the origin URL that
// slug was read from (the claim gate derives a sibling repository's address from it).
func currentOrigin(dir string) (url, repo string, err error) {
	gitRepo, err := gitcore.Open(dir)
	if err != nil || !gitRepo.InsideWorkTree() {
		return "", "", deskkit.Unverifiable("not inside a git worktree", err)
	}
	originURL, oerr := deskkit.SlugRemoteURL(gitRepo, "origin")
	if errors.Is(oerr, gitcore.ErrRemoteScopeUnmerged) {
		return "", "", deskkit.Unverifiable("origin could be changed by worktree-scope or include config", oerr)
	}
	if oerr != nil {
		return "", "", deskkit.Unverifiable("cannot read remote.origin.url", oerr)
	}
	repo, rerr := parseRepo(originURL)
	if rerr != nil {
		return "", "", deskkit.Unverifiable("cannot parse origin repo", rerr)
	}
	return originURL, repo, nil
}

// repoOrEmpty is a best-effort repo lookup for the audit line on the remove path (where
// repo is informational, not a gate); a lookup miss yields "" rather than a failure.
func repoOrEmpty(dir string) string {
	repo, err := currentRepo(dir)
	if err != nil {
		return ""
	}
	return repo
}

// parseRepo extracts owner/name from a git remote URL in every shape git accepts, plus the
// rewritten/hybrid forms an `insteadOf` config or a bad URL-composition bakes onto an ssh
// host-alias remote (issue 1470). It is a thin wrapper over the single shared parser in
// deskkit, so the ssh-alias/hybrid handling lives in exactly one place across deskwt,
// deskpr, deskreply and preflight and the class cannot recur from a drifted copy.
func parseRepo(raw string) (string, error) {
	return deskkit.RemoteRepoSlug(raw)
}

// addLockReason is the lock reason `deskwt add --lock-session` writes: role-init's shape
// ("<owner> live session (deskwt <verb> session=<id>)"), so sessionFromLockReason and
// judgeLock read it exactly as they read a role-init lock.
func addLockReason(session string) string {
	return "deskwt add live session (deskwt add session=" + session + ")"
}

// worktreeLockFn runs `git worktree lock --reason <reason> <rt>`. A package var only so
// the fixture suite can drive the two outcomes real git will not produce on demand — a
// lock that fails, and one that reports success without taking — and prove add rolls the
// tree back on both; production never assigns it.
//
// role-init's stale-registration recovery (recoverOwnStaleRegistration) restores a lock
// through it too, so that restore adds no git-exec site of its own.
var worktreeLockFn = func(dir, reason, rt string) error {
	_, err := runGit(dir, "worktree", "lock", "--reason", reason, rt)
	return err
}

// worktreeUnlock runs `git worktree unlock <rt>`. It is the one spelling of the unlock that
// role-clean, role-init's stale-registration recovery and the husk remover share, so the
// git-exec ratchet (scripts/count-git-exec.sh) counts one site for all three.
func worktreeUnlock(dir, rt string) error {
	_, err := runGit(dir, "worktree", "unlock", rt)
	return err
}

// lockForSession locks the worktree at rt for session and POSITIVELY verifies it: git's
// exit status alone is not taken as proof the lock exists.
func lockForSession(guard *pathGuard, dir, rt, session string) error {
	if err := worktreeLockFn(dir, addLockReason(session), rt); err != nil {
		return deskkit.Unverifiable("git worktree lock failed for "+rt, err)
	}
	locked, err := guard.lockedWorktrees(dir)
	if err != nil {
		return err
	}
	if _, ok := locked[rt]; !ok {
		return deskkit.Unverifiable("git worktree lock reported success but "+rt+" is not locked", nil)
	}
	return nil
}

// ownLockOwner decides whether `remove` may retire a live tree's lock: only when the lock is the
// caller's own session's. It never retires git's in-flight "initializing" lock, nor a lock naming
// no session, and it does not read the roster: a beacon's age says when its session last wrote
// the roster, not whether the session is alive, so no beacon state makes another session's lock
// the caller's to retire. The way out for a dead session's tree is `deskwt prune
// --reap-dead-sessions`.
func ownLockOwner(reason string) (bool, string) {
	if strings.TrimSpace(reason) == gitInitLockReason {
		return false, `it is git's in-flight "initializing" add lock — never retired`
	}
	sess := sessionFromLockReason(reason)
	if sess == "" {
		return false, "it names no session, so no owner can be matched"
	}
	if caller := resolveSession(""); caller == sess {
		return true, "the caller is the locking session " + sess
	}
	return false, "it belongs to session " + sess + ", not the caller — a roster beacon is not proof that session is gone (a clean, pushed tree of a dead session is reaped by `deskwt prune --reap-dead-sessions` once it has been idle past --min-idle, 1h by default, and with --lock-ttl if that session has no beacon in this HOME; try --dry-run first, it sweeps every ownerless tree)"
}

// capRows keeps the first n lines of a multi-line report and says how many it left out, so a
// refusal names the files without printing a whole build tree.
func capRows(rows string, n int) string {
	lines := strings.Split(rows, "\n")
	if len(lines) <= n {
		return rows
	}
	return strings.Join(lines[:n], "\n") + fmt.Sprintf("\n... and %d more (git status --porcelain)", len(lines)-n)
}

// targetGitStatus runs git's own `status --porcelain` in the target with the caller's GIT_*
// variables dropped, and returns the output UNTRIMMED: the first row's leading status column
// (" M vendor") is part of the row, and deskkit.Run would strip it.
//
// common is the repository's own common Git directory. A tree whose links lead to another
// repository is not read: that repository's configuration would apply (linkedAdminDir).
func targetGitStatus(common, rt string) (string, error) {
	admin, err := linkedAdminDir(common, rt)
	if err != nil {
		return "", err
	}
	out, _, err := targetGit(common, admin, rt, "status", "--porcelain", "--untracked-files=normal", "--ignore-submodules=dirty")
	if err != nil {
		return "", err
	}
	return out, nil
}

// targetGit is the one launch behind the reads a removal is decided on: git on the worktree rt,
// its admin directory and the repository's common directory, as linkedAdminDir checked them.
// Git is told all three, so it follows no .git file, no commondir and no core.worktree, and no
// inherited GIT_* variable reaches it.
//
// It starts nothing in a tree whose own configuration could name a program
// (worktreeConfigHold). It also turns off what no read here needs: the fsmonitor program,
// hooks, the index refresh (which would read as activity to the next sweep) and every remote
// protocol, so that a missing object cannot start a fetch. Callers must not ask for more of a
// submodule than --ignore-submodules=dirty: git would enter it and obey its configuration.
//
// The stat comparison is git's full default, so core.trustctime or core.checkStat cannot make
// an edit of the same size and time look unchanged. Both streams come back untrimmed.
func targetGit(common, admin, rt string, args ...string) (stdout, stderr string, err error) {
	if err := worktreeConfigHold(common, admin); err != nil {
		return "", "", err
	}
	var out, said bytes.Buffer
	cmd := execCommand("git", append([]string{"--no-optional-locks",
		"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.trustctime=true", "-c", "core.checkStat=default"}, args...)...)
	cmd.Dir, cmd.Env = rt, append(scrubbedGitEnv(), "LC_ALL=C", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none",
		"GIT_DIR="+admin, "GIT_COMMON_DIR="+common, "GIT_WORK_TREE="+rt)
	cmd.Stdout, cmd.Stderr = &out, &said
	err = cmd.Run()
	return out.String(), said.String(), err
}

var runLifecycleHook = deskkit.RunHook
var lifecyclePlan = deskkit.HookDryRunLine
