package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// `deskwt stranded` (#8074) is the READ-ONLY report on worktrees no desk verb can clear: a
// registered worktree outside the sanctioned prefixes whose lock names no session. `remove`
// refuses it (outside the prefixes), and `prune` keeps it (protected, and the lock names no
// owner to judge). Both refusals are right and stay. Until this report, a person found such
// trees, and judged them, by hand.
//
// The report widens nothing. It unlocks, removes and resets nothing, and the path guard
// still refuses every one of these trees to every verb that acts. For each tree it judges:
//
//   - clean: no tracked change, no untracked file, no operation in progress (holderClean),
//     and no ignored file, because `git worktree remove` deletes ignored files without asking;
//   - pushed: HEAD on a branch whose configured upstream resolves to the same commit.
//
// A tree that passes both gets the two git commands a person runs. A tree that fails, or
// cannot be checked, is listed as KEEP with the reason. Neither gate shows whether a process
// still has the directory open, and the report says so.

const strandedLong = `stranded is a read-only report. It lists every registered worktree outside the sanctioned
prefixes whose lock names no session: the trees ` + "`remove` refuses and `prune` keeps" + `. Each one is
judged clean (no tracked change, no untracked or ignored file, no operation in progress) and
pushed (HEAD on a branch equal to its upstream). For a tree that passes, it prints the
` + "`git worktree unlock`" + ` and ` + "`git worktree remove`" + ` commands a person runs; every other tree
is listed as KEEP with the reason. It changes nothing.`

// strandedVerdict is the report's judgement of one out-of-prefix, ownerless-locked worktree.
type strandedVerdict struct {
	path, branch, head, upstream string
	clear                        bool
	why                          string // the KEEP reason; "" when clear
	lockReason                   string // the lock reason as git records it, shown on every row
}

// strandedCandidate reports whether rt is in the report's scope: registered, outside the
// sanctioned prefixes, not the shared checkout, and locked with a reason that names no session
// (and is not git's in-flight add lock).
func strandedCandidate(guard *pathGuard, locked map[string]string, rt string) bool {
	if rt == guard.sharedCheckout || guard.allowed(rt) {
		return false
	}
	reason, ok := locked[rt]
	if !ok || reason == gitInitLockReason {
		return false
	}
	return sessionFromLockReason(reason) == ""
}

// judgeStranded runs the report's two gates on one candidate. Any check it cannot make keeps
// the tree, exactly as one that failed.
func judgeStranded(rt string) strandedVerdict {
	v := strandedVerdict{path: rt}
	if _, err := os.Stat(rt); err != nil {
		v.why = "its directory cannot be read (" + errText(err) + ")"
		return v
	}
	if c := holderClean(rt); c.state != checkPass {
		v.why = "not clean: " + c.state + " (" + c.why + ")"
		return v
	}
	ignored, err := ignoredReviewFiles(rt)
	if err != nil {
		v.why = "not clean: could-not-check ignored files (" + errText(err) + ")"
		return v
	}
	if ignored != "" {
		v.why = "not clean: it has ignored files, which `git worktree remove` would delete"
		return v
	}
	repo, err := gitcore.Open(rt)
	if err != nil {
		v.why = "not pushed: could-not-check (" + errText(err) + ")"
		return v
	}
	branch, err := repo.AbbrevRefHEAD()
	if err != nil {
		v.why = "not pushed: could-not-check its branch (" + errText(err) + ")"
		return v
	}
	if branch == "HEAD" {
		v.why = "not pushed: HEAD is detached, so it has no upstream to compare"
		return v
	}
	v.branch = branch
	upstream, err := repo.UpstreamRef()
	if err != nil {
		v.why = "not pushed: branch " + branch + " has no upstream, so its HEAD cannot be proven pushed"
		return v
	}
	v.upstream = upstream
	head, err := repo.Resolve("HEAD")
	if err != nil {
		v.why = "not pushed: could-not-check HEAD (" + errText(err) + ")"
		return v
	}
	up, err := repo.Resolve(upstream)
	if err != nil {
		v.why = "not pushed: could-not-check " + upstream + " (" + errText(err) + ")"
		return v
	}
	v.head = head.String()
	if head != up {
		v.why = "not pushed: HEAD is not its upstream (" + shortSHA(v.head) + " vs " + upstream + " at " + shortSHA(up.String()) + ")"
		return v
	}
	v.clear = true
	return v
}

// shellSafe is the set of characters a path can carry unquoted in the printed commands.
var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)

// shellQuote renders p for a POSIX shell: bare when it is plain, else single-quoted.
func shellQuote(p string) string {
	if shellSafe.MatchString(p) {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// clearCommands are the two git commands a person runs to clear a stranded tree.
func clearCommands(shared, rt string) []string {
	sh, q := shellQuote(shared), shellQuote(rt)
	return []string{
		fmt.Sprintf("git -C %s worktree unlock %s", sh, q),
		fmt.Sprintf("git -C %s worktree remove %s", sh, q),
	}
}

// writeStranded renders the report and returns the clearable and kept counts.
func writeStranded(w io.Writer, shared string, verdicts []strandedVerdict) (int, int) {
	clearable, kept := 0, 0
	for _, v := range verdicts {
		if !v.clear {
			kept++
			_, _ = fmt.Fprintf(w, "  KEEP %s — %s (lock: %s)\n", v.path, v.why, lockReasonText(v.lockReason))
			continue
		}
		clearable++
		_, _ = fmt.Fprintf(w, "  CLEAR %s — branch %s at %s equals %s (lock: %s)\n", v.path, v.branch, shortSHA(v.head), v.upstream,
			lockReasonText(v.lockReason))
		for _, c := range clearCommands(shared, v.path) {
			_, _ = fmt.Fprintln(w, "    "+c)
		}
	}
	return clearable, kept
}

type strandedOpts struct{ repo string }

func runStranded(o strandedOpts) (err error) {
	ac := &auditCtx{verb: "stranded"}
	defer func() { ac.finalize(err) }()

	dir := o.repo
	if dir == "" {
		wd, gerr := getwd()
		if gerr != nil {
			return deskkit.Unverifiable("cannot resolve working directory", gerr)
		}
		dir = wd
	} else if info, serr := os.Stat(dir); serr != nil {
		return deskkit.Unverifiable("--repo path does not exist or is unreadable: "+dir, serr)
	} else if !info.IsDir() {
		return deskkit.Refused("refused: --repo path is not a directory: " + dir)
	}
	ac.repo = repoOrEmpty(dir)

	guard, err := newPathGuard(dir)
	if err != nil {
		return err
	}
	roots, err := guard.worktreeRoots(dir)
	if err != nil {
		return err
	}
	locked, err := guard.lockedWorktrees(dir)
	if err != nil {
		return err
	}
	var verdicts []strandedVerdict
	for _, rt := range roots {
		if strandedCandidate(guard, locked, rt) {
			v := judgeStranded(rt)
			v.lockReason = locked[rt]
			verdicts = append(verdicts, v)
		}
	}

	out := os.Stdout
	_, _ = fmt.Fprintln(out, "deskwt stranded: worktrees outside the sanctioned prefixes whose lock names no session "+
		"(read only; nothing was changed):")
	clearable, kept := writeStranded(out, guard.sharedCheckout, verdicts)
	_, _ = fmt.Fprintf(out, "deskwt stranded: %d clearable, %d kept. A CLEAR tree is clean (ignored files included) and "+
		"its HEAD equals its upstream; these checks do not show whether a process is still working there.\n",
		clearable, kept)
	ac.detail = fmt.Sprintf("%d clearable, %d kept", clearable, kept)
	return nil
}

// strandedHolderLine is what the held-branch refusal adds for a holder outside the prefixes
// (holderReport): when the report would offer it for clearing, it names the tree and the
// report; otherwise nothing, and the kept line before it stands alone.
func strandedHolderLine(guard *pathGuard, dir, holder string) string {
	rt := resolvePath(mustAbsOrRaw(holder))
	locked, err := guard.lockedWorktrees(dir)
	if err != nil || !strandedCandidate(guard, locked, rt) {
		return ""
	}
	if v := judgeStranded(rt); !v.clear {
		return ""
	}
	return "\n" + deskkit.HolderStrandedMarker + " " + rt + " is clean, its HEAD equals its upstream, and its lock " +
		"names no session. No desk verb removes a tree outside the sanctioned prefixes; `deskwt stranded` prints " +
		"the git commands a person runs to clear it."
}
