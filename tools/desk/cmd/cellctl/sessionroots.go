package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Per-session verifier roots.
//
// The verifier's queue read refuses a stream root whose HEAD is not that root's fetched
// refs/remotes/origin/main (deskkit VerifierAssociationPass.Snapshot). A shared operator checkout
// sits on a branch the operator moves, and any other session's fetch moves origin/main in the
// shared object database, so the shared root is stale again minutes after anyone repaired it.
//
// A house verify-desk window therefore never reads the shared checkouts. At boot it cuts one
// detached worktree per CELL_ROOTS entry, under the cell, at that root's freshly fetched
// origin/main, and exports DESK_ROOTS pointing at those trees (names unchanged). Before every
// cadence pass the trees are fetched and moved to origin/main again. The shared checkouts are
// read (to fetch into their database) and never moved. CELL_VERIFY_SHARED_ROOTS=1 opts out.

const (
	verifyRootsRole   = "verify-desk"
	verifyRootsDir    = "verify-desk-roots"
	verifyRootsOptOut = "CELL_VERIFY_SHARED_ROOTS"
)

// sessionRoot is one CELL_ROOTS entry and the per-session tree that stands in for it. WT is
// empty when the entry is not a git checkout and DESK_ROOTS keeps its shared path.
type sessionRoot struct {
	Name, Src, WT string
	// LockReason is the reason cellctl locks WT with. It names the cell, and is how a lock is
	// known for cellctl's own.
	LockReason string
	// Wire gives the tree at WT the verifier App's worktree-scoped identity, origin transport
	// and credential helper. It is required: a tree no one wired is never used.
	Wire func(wt string) error
	// Git fetches with the cell's own credential, where it has one: the person's git may ask.
	Git func(args ...string) *exec.Cmd
}

// wire runs the root's wiring step, failing closed when none is configured or it fails. A
// tree that cannot be wired is never handed to a window: with no worktree-scoped config git
// resolves the operator's global credential helper and commit identity inside the root.
func (r sessionRoot) wire() error {
	if r.Wire == nil {
		return fmt.Errorf("verify root %s has no App identity wiring configured, so %s would run on the operator's global credential helper and commit identity — refused", r.Name, r.WT)
	}
	if err := r.Wire(r.WT); err != nil {
		return fmt.Errorf("verify root %s: could not give %s the verifier App identity and credential helper (%v) — refused rather than leave it on the operator's global ones", r.Name, r.WT, err)
	}
	return nil
}

// wireSessionRootTool is `deskwt wire-role <wt> --role verifier`, run as the cell's own helper
// identity: the one writer of the identity, transport and helper that `deskwt add --role`
// also uses. Package var ONLY as a test seam.
var wireSessionRootTool = wireSessionRootReal

func wireSessionRootReal(c *Cell, wt string) error {
	bin, err := c.gcDeskwtPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	env := c.deskHelperEnv(envUnset(os.Environ(), cellcache.EnvPolicy), verifyRootsRole, "")
	out, code, err := gcRunTool(ctx, wireRootArgv(bin, wt), env, wt)
	if err != nil || code != 0 {
		return fmt.Errorf("deskwt wire-role failed (exit %d %s %s): if the installed deskwt predates wire-role (an \"unknown command\" error), upgrade the installed desk-tools; or set %s=1 to opt out of per-session verify roots", code, errOrEmpty(err), lastLine([]byte(out)), verifyRootsOptOut)
	}
	return nil
}

// wireRootArgv is the exact command wired onto a verify root: the verifier App's identity,
// never another role's.
func wireRootArgv(bin, wt string) []string {
	return []string{bin, "wire-role", wt, "--role", "verifier"}
}

func (c *Cell) wireSessionRoot(wt string) error { return wireSessionRootTool(c, wt) }

// wantsSessionRoots: a house cell's verify-desk window, unless the cell opted out.
func (c *Cell) wantsSessionRoots(role string) bool {
	return c.houseMechanics() && role == verifyRootsRole && c.Env.Get(verifyRootsOptOut) != "1"
}

// sessionRootPath is where an entry's per-session tree lives: one directory per root, named
// from `<owner>/<repo>` with the slash spelled `--`.
func (c *Cell) sessionRootPath(name string) string {
	return filepath.Join(c.Dir, "worktrees", verifyRootsDir, strings.ReplaceAll(name, "/", "--"))
}

// sessionRootsPlan maps CELL_ROOTS to the per-session trees without touching disk — what a
// dry run prints.
func (c *Cell) sessionRootsPlan(roots string) string {
	var out []string
	for _, e := range rootEntries(roots) {
		out = append(out, e[0]+"="+c.sessionRootPath(e[0]))
	}
	return strings.Join(out, ",")
}

// joinSessionRoots renders DESK_ROOTS from the prepared entries: the per-session tree where one
// exists, else the shared path.
func joinSessionRoots(rs []sessionRoot) string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		p := r.Src
		if r.WT != "" {
			p = r.WT
		}
		out = append(out, r.Name+"="+p)
	}
	return strings.Join(out, ",")
}

// prepareSessionRoots cuts or refreshes every entry's tree and returns the DESK_ROOTS value the
// window gets. A root that cannot be brought to origin/main stops the boot: a verify window on a
// stale root is the refusal this exists to remove, so it is never launched silently.
func (c *Cell) prepareSessionRoots(roots string) string {
	var rs []sessionRoot
	for _, e := range rootEntries(roots) {
		r := sessionRoot{Name: e[0], Src: e[1], LockReason: "cellctl " + c.Name + "/" + verifyRootsRole + " session root", Wire: c.wireSessionRoot}
		if c.Forge == "gitlab" && isReadable(c.Env.Get("DESKD_GITLAB_TOKEN_FILE")) {
			r.Git = c.gitlabGit
		}
		if !isRootCheckout(r.Src) {
			fmt.Fprintf(os.Stderr, "[roots] %s: %s is not a git checkout — DESK_ROOTS keeps the shared path\n", r.Name, r.Src)
			rs = append(rs, r)
			continue
		}
		r.WT = c.sessionRootPath(r.Name)
		sha, err := refreshSessionRoot(r)
		if err != nil {
			die("desk: verify root %s: %v. Fix it, or set %s=1 in cell.env to read the shared checkouts", r.Name, err, verifyRootsOptOut)
		}
		r.lock()
		fmt.Printf("[roots] %s: session tree %s @ %s (origin/main, locked)\n", r.Name, r.WT, short8(sha))
		rs = append(rs, r)
	}
	c.sessionRoots = rs
	return joinSessionRoots(rs)
}

// lock keeps a prune from taking the tree from under the window. A tree that is locked already
// refuses quietly, which is the same state.
func (r sessionRoot) lock() {
	_ = exec.Command("git", "-C", r.Src, "worktree", "lock", "--reason", r.LockReason, r.WT).Run()
}

// lostTree decides what `git worktree add` needs for a tree whose folder is missing: nothing when
// git does not know it, else the force that replaces git's record of it. The record is replaced
// only when nobody loses by it: a tree locked for any reason but cellctl's own for this cell is
// refused, and so is one whose HEAD origin/main (sha) does not contain, as a tree that is still
// there would be.
func (r sessionRoot) lostTree(sha string) ([]string, error) {
	known, err := gitcore.LinkedWorktrees(r.Src)
	if err != nil {
		return nil, fmt.Errorf("%s is missing, and the worktrees of %s cannot be read: %v — left as is", r.WT, r.Src, err)
	}
	// git records the path with its links resolved; the folder itself is missing.
	at := r.WT
	if dir, err := filepath.EvalSymlinks(filepath.Dir(r.WT)); err == nil {
		at = filepath.Join(dir, filepath.Base(r.WT))
	}
	var force []string
	for _, w := range known { // git can have two records of one path; each has to allow it
		if w.Path != r.WT && w.Path != at {
			continue
		}
		if w.Locked && (r.LockReason == "" || w.LockReason != r.LockReason) {
			return nil, fmt.Errorf("%s is missing, and git holds it locked for another reason (%q) — left as is", r.WT, w.LockReason)
		}
		repo, err := gitcore.Open(r.Src)
		if err != nil {
			return nil, fmt.Errorf("cannot open %s: %v", r.Src, err)
		}
		head := w.Head
		if w.Branch != "" {
			h, err := repo.Resolve(w.Branch)
			if err != nil {
				return nil, fmt.Errorf("%s is missing, and %s, which it was on, cannot be read: %v — left as is", r.WT, w.Branch, err)
			}
			head = h.String()
		}
		if head == "" {
			return nil, fmt.Errorf("%s is missing, and git's record does not say at which commit it was — left as is", r.WT)
		}
		if ok, err := repo.IsAncestor(head, sha); err != nil || !ok {
			return nil, fmt.Errorf("%s is missing and was at %s, which origin/main does not contain — left as is", r.WT, short8(head))
		}
		if w.Locked {
			force = []string{"--force", "--force"} // git asks for two to replace a locked one
		} else if force == nil {
			force = []string{"--force"}
		}
	}
	return force, nil
}

// refreshSessionRootsPass moves every per-session tree to the root's freshly fetched
// origin/main. It runs before each cadence pass; the first failure is returned.
func (c *Cell) refreshSessionRootsPass() error {
	for _, r := range c.sessionRoots {
		if r.WT == "" {
			continue
		}
		if _, err := refreshSessionRoot(r); err != nil {
			return fmt.Errorf("verify root %s: %w", r.Name, err)
		}
	}
	return nil
}

// isRootCheckout: the path is the top of a git work tree — not merely a directory somewhere
// inside one, whose fetch would land in an unrelated repository.
func isRootCheckout(p string) bool {
	top, err := gitcore.Toplevel(p)
	return err == nil && samePath(top, p)
}

// refreshSessionRoot fetches the root's main into its remote-tracking ref (an explicit refspec,
// so a narrowed fetch configuration cannot leave the ref behind), then creates the detached tree
// at it or moves the existing one. An existing tree is moved only when that loses nothing: a
// tree with tracked changes, or a HEAD that is not an ancestor of origin/main, is refused. A tree
// that is gone from disk while git still has it is made again on the same terms (lostTree).
func refreshSessionRoot(r sessionRoot) (string, error) {
	args := []string{"-C", r.Src, "fetch", "--no-tags", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main"}
	fetch := exec.Command("git", args...)
	fetch.Stderr = os.Stderr
	fetch.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if r.Git != nil && r.Git(args...).Run() == nil {
		// main is there
	} else if err := fetch.Run(); err != nil {
		return "", fmt.Errorf("fetch of origin main in %s failed: %v", r.Src, err)
	}
	sha, err := remoteMainCommit(r.Src)
	if err != nil || sha == "" {
		return "", fmt.Errorf("%s has no refs/remotes/origin/main after the fetch", r.Src)
	}
	if _, err := os.Lstat(r.WT); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(r.WT), 0o755); err != nil {
			return "", err
		}
		force, err := r.lostTree(sha)
		if err != nil {
			return "", errors.New(deskkit.GraphicText(err.Error())) // it names what git's record holds
		}
		args := append([]string{"-C", r.Src, "worktree", "add", "--quiet", "--detach"}, force...)
		if out, err := exec.Command("git", append(args, r.WT, sha)...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("could not create %s: %v: %s", r.WT, err, strings.TrimSpace(string(out)))
		}
		if len(force) > 0 {
			fmt.Printf("[roots] %s: %s was gone from disk; made again\n", deskkit.GraphicText(r.Name), deskkit.GraphicText(r.WT))
		}
		r.lock()
		if err := r.wire(); err != nil {
			return "", err
		}
		return sha, nil
	}
	if err := sameRepository(r.Src, r.WT); err != nil {
		return "", err
	}
	// An existing tree is wired on every refresh, before anything else is read from it: a tree
	// whose admin directory was re-created (a prune and re-add, a restored directory) carries
	// no config.worktree, and this is what puts the App identity back.
	if err := r.wire(); err != nil {
		return "", err
	}
	wt, err := gitcore.Open(r.WT)
	if err != nil {
		return "", fmt.Errorf("cannot open %s: %v", r.WT, err)
	}
	if st, err := wt.DirtyTrackedPorcelain(); err != nil || st != "" {
		return "", fmt.Errorf("%s has uncommitted changes (or its status is unreadable) — left as is", r.WT)
	}
	head, err := wt.HeadID()
	if err != nil {
		return "", fmt.Errorf("cannot read HEAD of %s: %v", r.WT, err)
	}
	if head == sha {
		return sha, nil
	}
	if ok, err := wt.IsAncestor(head, sha); err != nil || !ok {
		return "", fmt.Errorf("%s is at %s, which origin/main does not contain — left as is", r.WT, short8(head))
	}
	if out, err := exec.Command("git", "-C", r.WT, "checkout", "--quiet", "--detach", sha).CombinedOutput(); err != nil {
		return "", fmt.Errorf("could not move %s to %s: %v: %s", r.WT, short8(sha), err, strings.TrimSpace(string(out)))
	}
	return sha, nil
}

// sameRepository refuses a path at the tree's location that is not a worktree of the root's
// own repository — a stray directory is never adopted or moved.
func sameRepository(src, wt string) error {
	a, err1 := gitcore.CommonDir(src)
	b, err2 := gitcore.CommonDir(wt)
	top, err3 := gitcore.Toplevel(wt)
	if err1 != nil || err2 != nil || err3 != nil || a == "" || a != b || !samePath(top, wt) {
		return fmt.Errorf("%s exists and is not a worktree of %s — move it aside", wt, src)
	}
	return nil
}

// remoteMainCommit is `git rev-parse --verify -q refs/remotes/origin/main^{commit}`, read
// in-process: the full ref name, so a local branch of that name never shadows it.
func remoteMainCommit(dir string) (string, error) {
	repo, err := gitcore.Open(dir)
	if err != nil {
		return "", err
	}
	const ref = "refs/remotes/origin/main"
	if ok, _ := repo.CommitVerifyQuiet(ref); !ok {
		return "", fmt.Errorf("%s does not name a commit", ref)
	}
	h, err := repo.Resolve(ref)
	if err != nil {
		return "", err
	}
	return h.String(), nil
}

func samePath(a, b string) bool {
	ea, err1 := filepath.EvalSymlinks(a)
	eb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ea == eb
}
