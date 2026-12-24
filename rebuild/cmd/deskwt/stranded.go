package main

import (
	"fmt"
	"os"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// strandedLock is true for a worktree that remove refuses and prune keeps, and whose lock names no session.
func (r *repo) strandedLock(locks map[string]string, rt string) bool {
	reason, locked := locks[rt]
	return locked && rt != r.shared && !r.allowed(rt) && reason != addLock && lockSession(reason) == ""
}

// strandedTree is one that a person may clear, unless why says otherwise.
type strandedTree struct{ branch, head, upstream, why string }

func judgeStranded(rt string) (v strandedTree) {
	keep := func(format string, args ...any) strandedTree {
		v.why = fmt.Sprintf(format, args...)
		return v
	}
	if _, err := os.Stat(rt); err != nil {
		return keep("its directory cannot be read (%v)", err)
	}
	if c := cleanCheck(rt); c.state != pass {
		return keep("not clean: %s (%s)", c.state, c.why)
	}
	ignored, err := ignoredFiles(rt)
	if err != nil {
		return keep("not clean: could-not-check ignored files (%v)", err)
	}
	if ignored != "" {
		return keep("not clean: it has ignored files, which `git worktree remove` would delete")
	}
	checkout, err := git.Open(rt)
	if err != nil {
		return keep("not pushed: could-not-check (%v)", err)
	}
	if v.branch, err = branchOf(checkout); err != nil {
		return keep("not pushed: could-not-check its branch (%v)", err)
	}
	if v.branch == "" {
		return keep("not pushed: HEAD is detached, so it has no upstream to compare")
	}
	if v.upstream, err = checkout.Upstream(); err != nil {
		return keep("not pushed: branch %s has no upstream, so its HEAD cannot be proven pushed", v.branch)
	}
	if v.head, err = checkout.Resolve("HEAD"); err != nil {
		return keep("not pushed: could-not-check HEAD (%v)", err)
	}
	tip, err := checkout.Resolve(v.upstream)
	if err != nil {
		return keep("not pushed: could-not-check %s (%v)", v.upstream, err)
	}
	if v.head != tip {
		return keep("not pushed: HEAD is not its upstream (%s vs %s at %s)", shortID(v.head), v.upstream, shortID(tip))
	}
	return v
}

func (a *act) stranded() error {
	dir, err := a.repoFlag()
	if err != nil {
		return err
	}
	a.row.Repo = slugOrEmpty(dir)
	r, err := openRepo(dir)
	if err != nil {
		return err
	}
	roots, err := r.roots()
	if err != nil {
		return err
	}
	locks, err := r.locks()
	if err != nil {
		return err
	}
	var lines []string
	clearable, kept := 0, 0
	for _, rt := range roots {
		if !r.strandedLock(locks, rt) {
			continue
		}
		v, lock := judgeStranded(rt), quoteReason(locks[rt])
		if v.why != "" {
			kept++
			lines = append(lines, "  KEEP "+rt+" — "+v.why+" (lock: "+lock+")")
			continue
		}
		clearable++
		lines = append(lines, "  CLEAR "+rt+" — branch "+v.branch+" at "+shortID(v.head)+" equals "+v.upstream+" (lock: "+lock+")")
		for _, verb := range []string{"unlock", "remove"} {
			lines = append(lines, "    git -C "+kit.ShellQuote(r.shared)+" worktree "+verb+" "+kit.ShellQuote(rt))
		}
	}
	fmt.Println("deskwt stranded: worktrees outside the sanctioned prefixes whose lock names no session (read only; nothing was changed):")
	for _, line := range lines {
		fmt.Println(line)
	}
	a.row.Detail = fmt.Sprintf("%d clearable, %d kept", clearable, kept)
	fmt.Println("deskwt stranded: " + a.row.Detail + ". A CLEAR tree is clean (ignored files included) and its HEAD equals its upstream; these " +
		"checks do not show whether a process is still working there.")
	return nil
}
