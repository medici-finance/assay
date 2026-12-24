package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// addition is one run of add.
type addition struct {
	*repo
	name, branch, base, upstream string
	adopt, session, slug         string
	detach, handoff              bool
	siblings                     []string
	id                           identity
	target, parent               string // parent is the per-run directory of --verify-parent
}

func (a *act) addition() (*addition, error) {
	n := &addition{name: a.args[0], branch: a.String("branch"), base: a.String("base"), upstream: a.String("upstream"),
		adopt: a.String("adopt-run"), session: a.String("lock-session"), detach: a.Bool("detach"), handoff: a.Bool("handoff-brief"),
		siblings: a.Strings("sibling")}
	ownParent := a.Bool("verify-parent")
	refuse := func(when bool, why string) error {
		if when {
			return kit.Refused(why)
		}
		return nil
	}
	named := n.branch != ""
	if !named {
		n.branch = n.name
	}
	for _, err := range []error{
		refuse(!plainName(n.name), "refused: <name> must be a single safe segment (no slashes, no leading dash/dot, no '..')"),
		refuse(n.detach && named, "refused: --detach and --branch are mutually exclusive — a detached worktree names no branch"),
		refuse(n.session != "" && !plainName(n.session),
			"refused: --lock-session must be a single safe segment (no slashes, no leading dash/dot, no '..')"),
		refuse(!n.detach && !plainRef(n.branch), "refused: --branch must be a plain branch name (no leading dash, no '..')"),
		refuse(!plainRef(n.base), "refused: --base must be a plain ref (no leading dash, no '..')"),
		refuse(n.upstream != "" && (n.detach || !fullCommit.MatchString(n.base) || !strings.HasPrefix(n.upstream, "refs/remotes/") ||
			!plainRef(n.upstream)),
			"refused: --upstream requires a full commit --base and a fully qualified remote branch, without --detach"),
		refuse(n.handoff && (n.adopt == "" || a.String("role") != "worker" || n.upstream != "refs/remotes/origin/"+n.branch),
			"--handoff-brief requires --role worker, --adopt-run and the PR branch on origin as --upstream"),
		refuse(n.adopt != "" && (n.upstream == "" || !plainName(n.adopt)),
			"refused: --adopt-run requires --upstream and a single safe run key segment"),
		refuse(ownParent && (!n.detach || n.upstream != "" || n.adopt != ""),
			"refused: --verify-parent requires --detach and takes neither --upstream nor --adopt-run"),
		refuse(len(n.siblings) > 0 && !ownParent,
			"refused: --sibling requires --verify-parent (a snapshot lives only in a per-run parent)"),
		checkSiblingNames(n.siblings, leaf+n.name),
	} {
		if err != nil {
			return nil, err
		}
	}
	if ownParent {
		n.parent = parentPrefix + strings.TrimPrefix(n.name, parentPrefix)
	}
	if role := a.String("role"); strings.TrimSpace(role) != "" {
		var err error
		if n.id, err = roleIdentity(role); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// planOnly prints the lifecycle hook that a dry run would have run.
func (a *act) planOnly(hook, what string) error {
	line, err := kit.HookDryRunLine(hook)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, line)
	a.row.Result, a.row.Detail = kit.ResultDryRun, "dry-run "+what+" ("+line+")"
	return nil
}

func (a *act) add() error {
	n, err := a.addition()
	if err != nil {
		return err
	}
	if a.Bool("dry-run") {
		return a.planOnly(kit.HookAfterCreate, "add "+n.name)
	}
	dir, err := workingDir()
	if err != nil {
		return err
	}
	if n.slug, err = slugOf(dir); err != nil {
		return err
	}
	a.row.Repo = n.slug
	if err := mustBeAllowed(n.slug); err != nil {
		return err
	}
	if n.id.role == "" {
		if err := pushGate(dir); err != nil {
			return err
		}
	}
	if err := unambiguous(dir, n.base); err != nil {
		return err
	}
	checkout, err := git.Open(dir)
	if err != nil || !checkout.HasCommit(n.base) {
		return kit.Unverifiable("refused: --base "+n.base+" does not resolve to a commit", err)
	}
	if n.upstream != "" {
		if tip, err := gitIn(dir, "rev-parse", "--verify", "--quiet", n.upstream+"^{commit}"); err != nil || tip != n.base {
			return kit.Unverifiable("refused: --upstream does not resolve to the pinned --base commit", err)
		}
	}
	if n.repo, err = openRepo(dir); err != nil {
		return err
	}
	if n.target = n.repo.target(leaf + n.name); n.parent != "" {
		n.parent = filepath.Join(n.trees, n.parent)
		n.target = filepath.Join(n.parent, leaf+n.name)
	}
	if _, err := n.check(n.target); err != nil {
		return err
	}
	if _, err := os.Lstat(n.target); err == nil {
		refusal := "refused: target already exists (never clobbered): " + n.target
		if n.adopt != "" {
			return a.adoptHome(n, n.target, refusal, func() string { return "" })
		}
		return kit.Refused(refusal)
	} else if !os.IsNotExist(err) {
		return kit.Unverifiable("cannot stat target "+n.target, err)
	}
	var snapshots []snapshot
	if n.parent != "" {
		if _, err := os.Lstat(n.parent); err == nil {
			return kit.Refused(parentExists + n.parent)
		} else if !os.IsNotExist(err) {
			return kit.Unverifiable("cannot stat per-run parent "+n.parent, err)
		}
		if snapshots, err = n.findSiblings(n.siblings); err != nil {
			return err
		}
	}
	if n.adopt != "" {
		holders, err := n.holders()
		if err != nil {
			return err
		}
		if holder, held := holders["refs/heads/"+n.branch]; held {
			return a.adoptHome(n, holder, heldBranch(n.branch, holder), func() string { return n.holderReport(holder, n.adopt) })
		}
	}
	var notes []string
	if !n.detach {
		note, err := n.reclaimBranch()
		if err != nil {
			return err
		}
		if note != "" {
			say("%s", note)
			notes = append(notes, note)
		}
	}
	what, extra, err := n.create(snapshots)
	if err != nil {
		return err
	}
	from := "branch " + n.branch + " tracking " + n.base
	if n.detach {
		from = "detached HEAD at " + n.base + ", no branch"
	}
	if extra != "" {
		notes = append(notes, extra)
		say("%s", extra)
	}
	a.row.Detail = strings.Join(append([]string{"added " + n.target + " (" + from + "; " + what + ")"}, notes...), "; ")
	say("%s at %s", what, n.target)
	fmt.Println(n.target)
	return nil
}

// create makes the worktree, or leaves nothing of it. what is its identity and lock, extra its per-run parent.
func (n *addition) create(snapshots []snapshot) (what, extra string, err error) {
	if n.parent == "" {
		err = makeParent(n.target)
	} else if extra, err = n.makeRunParent(n.parent, leaf+n.name, snapshots); err == nil {
		defer func() {
			if err != nil {
				err = withoutParent(n.parent, err)
			}
		}()
	}
	if err != nil {
		return "", "", err
	}
	if err := os.Mkdir(n.target, 0o700); os.IsExist(err) {
		return "", "", kit.Refused("refused: target already exists (never clobbered): " + n.target)
	} else if err != nil {
		return "", "", kit.Unverifiable("cannot reserve worktree target "+n.target, err)
	}
	reserved, err := os.OpenRoot(n.target)
	if err != nil {
		return "", "", kit.Unverifiable("cannot retain worktree target identity; inspect "+n.target, err)
	}
	defer reserved.Close()
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w%s", err, n.rollBack(reserved))
		}
	}()
	switch {
	case n.detach:
		if _, err := gitIn(n.dir, "worktree", "add", "--detach", n.target, n.base); err != nil {
			return "", "", kit.Unverifiable("git worktree add --detach failed: could not check out "+n.base+" at "+n.target, err)
		}
	case n.upstream != "":
		if _, err := gitIn(n.dir, "worktree", "add", "--no-track", "-b", n.branch, n.target, n.base); err != nil {
			return "", "", kit.Unverifiable("git worktree add failed at pinned commit "+n.base, err)
		}
		if _, err := gitIn(n.target, "branch", "--set-upstream-to", n.upstream, n.branch); err != nil {
			return "", "", kit.Unverifiable("cannot set pinned worktree upstream", err)
		}
	default:
		if _, err := gitIn(n.dir, "worktree", "add", "--track", "-b", n.branch, n.target, n.base); err != nil {
			return "", "", kit.Unverifiable("git worktree add failed: could not create branch "+n.branch+" at "+n.target+" off "+n.base, err)
		}
	}
	if err := n.mustList(n.target); err != nil {
		return "", "", err
	}
	rt := resolved(n.target)
	if what, err = n.id.equip(rt, n.slug); err != nil {
		return "", "", err
	}
	if _, err := kit.RunHook(kit.HookAfterCreate, kit.HookEnv{RunKey: n.name, Worktree: rt, Repo: n.slug}); err != nil {
		return "", "", kit.Unverifiable("after_create hook failed at "+n.target, err)
	}
	locked, err := n.lockIfAsked(rt)
	return what + locked, extra, err
}

func (n *addition) lockIfAsked(rt string) (string, error) {
	if n.session == "" {
		return "", nil
	}
	return "; locked for session " + n.session, n.lockFor(n.session, rt)
}

// rollBack deletes the directory this run reserved, unless it can no longer tell that it is the same one.
func (n *addition) rollBack(reserved *os.Root) string {
	err := func() error {
		now, err := os.Lstat(n.target)
		if err != nil {
			return err
		}
		mine, err := reserved.Stat(".")
		if err != nil {
			return err
		}
		if !now.IsDir() || !os.SameFile(mine, now) {
			return errors.New("reserved directory was replaced")
		}
		rt, err := n.check(n.target)
		if err != nil {
			return err
		}
		if now, err = os.Lstat(rt); err != nil || !now.IsDir() || !os.SameFile(mine, now) {
			return errors.New("reserved directory no longer matches the checked target")
		}
		_ = reserved.Close()
		return n.deleteWorktree(rt)
	}()
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		return "; rollback of " + n.target + " stopped (" + err.Error() + "); target retained for inspection"
	}
	return "; worktree rolled back: " + n.target + " (ROLLED BACK; this add reserved it)"
}

// unambiguous refuses a name that more than one ref answers to: git would take the first and only warn.
func unambiguous(dir, base string) error {
	names := []string{base}
	if !strings.HasPrefix(base, "refs/") {
		names = []string{"refs/" + base, "refs/tags/" + base, "refs/heads/" + base, "refs/remotes/" + base, "refs/remotes/" + base + "/HEAD"}
	}
	out, err := gitIn(dir, append([]string{"for-each-ref", "--format=%(refname)"}, names...)...)
	if err != nil {
		return kit.Unverifiable("cannot enumerate refs matching --base "+base, err)
	}
	exists := map[string]bool{}
	for line := range strings.SplitSeq(out, "\n") {
		exists[strings.TrimSpace(line)] = true
	}
	var found []string
	for _, name := range names {
		if exists[name] {
			found = append(found, name)
		}
	}
	if len(found) < 2 {
		return nil
	}
	return kit.Unverifiable("refused: --base "+base+" is AMBIGUOUS — it matches "+strings.Join(found, " and ")+"; git would silently pick "+
		found[0]+" and warn only on stderr at exit 0. Re-run with the fully-qualified ref you mean.", nil)
}

func heldBranch(branch, holder string) string {
	return "refused: branch " + branch + " already exists and is CHECKED OUT in the worktree " + holder + " — that worktree owns it, so it is not a " +
		"leftover. Finish and remove that worktree (`deskwt remove " + holder + "`), or dispatch this item under a different --branch."
}

// reclaimBranch deletes a leftover of this branch's name if no worktree has it and no commit is on it alone.
func (n *addition) reclaimBranch() (note string, err error) {
	ref := "refs/heads/" + n.branch
	id, err := gitIn(n.dir, "rev-parse", "--verify", "--quiet", ref)
	if err != nil || id == "" {
		return "", nil
	}
	holders, err := n.holders()
	if err != nil {
		return "", err
	}
	if holder, held := holders[ref]; held {
		return "", kit.Refused(heldBranch(n.branch, holder) + n.holderReport(holder, ""))
	}
	published := n.published()
	leftover := "branch " + n.branch
	ahead, err := gitIn(n.dir, "rev-list", "--count", published+".."+ref)
	if err != nil {
		return "", kit.Unverifiable(leftover+" already exists and no worktree holds it, but its commits ahead of "+published+
			" could not be counted — refusing to delete a branch whose contents cannot be proven redundant. "+
			"Inspect it (`git log "+published+".."+n.branch+"`) and delete it deliberately, or dispatch under a different --branch", err)
	}
	if ahead != "0" {
		return "", kit.Refused("refused: " + leftover + " already exists, is checked out in NO worktree, and carries " + ahead +
			" commit(s) not in " + published + " — that is unfinished work, not a leftover, so this tool will not delete it. Push it, or delete it " +
			"deliberately (`git branch -D " + n.branch + "`), or dispatch under a different --branch.")
	}
	if err := deleteRef(n.dir, ref, id); err != nil {
		return "", kit.Unverifiable(leftover+" is a stale leftover (0 commits ahead of "+published+
			", checked out in no worktree) but deleting its ref failed — it may have moved since the check", err)
	}
	if still, err := gitIn(n.dir, "rev-parse", "--verify", "--quiet", ref); err == nil && still != "" {
		return "", kit.Unverifiable(leftover+" still resolves after its ref was deleted", nil)
	}
	note = "reclaimed stale local " + leftover + " (was " + shortID(id) + ", 0 commits ahead of " + published + ", checked out in no worktree)"
	if published != n.base {
		note += "; it is recreated at " + n.base
	}
	return note, nil
}

// deleteRef deletes a ref only while it is still at id.
func deleteRef(dir, ref, id string) error {
	_, err := gitIn(dir, "update-ref", "-d", "--no-deref", ref, id)
	return err
}

// published is the ref that a leftover's commits must be on: the remote's branch of its name, its upstream, or the base.
func (n *addition) published() string {
	resolves := func(ref string) bool {
		_, err := gitIn(n.dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		return err == nil
	}
	remote := "origin"
	if name, err := gitIn(n.dir, "config", "--get", "branch."+n.branch+".remote"); err == nil && name != "" && !strings.ContainsAny(name, "/:") {
		remote = name
	}
	if ref := "refs/remotes/" + remote + "/" + n.branch; resolves(ref) {
		return ref
	}
	up, err := gitIn(n.dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", n.branch+"@{upstream}")
	if err != nil || up == "" || !resolves(up) {
		return n.base
	}
	return up
}
