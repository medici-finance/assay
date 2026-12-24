package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func gitOut(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return trim(string(out)), err
}

// flipper commits one README line, and takes the commit back when a later check fails.
type flipper struct {
	root, rel, commit string
	before            []byte
}

func (f *flipper) restore() {
	_ = os.WriteFile(filepath.Join(f.root, filepath.FromSlash(f.rel)), f.before, 0o644)
}

// undo leaves the branch, the index and the README as they were, and gives why; or says that it could not.
func (f *flipper) undo(why error) error {
	if f.commit == "" {
		f.restore()
		return why
	}
	if head, err := gitOut(f.root, "rev-parse", "HEAD"); err != nil || head != f.commit {
		return kit.Unverifiable("flip: HEAD moved off the flip commit "+f.commit+" — inspect the branch before any push", err)
	}
	if _, err := gitOut(f.root, "reset", "-q", "--soft", "HEAD~1"); err != nil {
		return kit.Unverifiable("flip: cannot take the flip commit "+f.commit+" back — drop it before any push", err)
	}
	if _, err := gitOut(f.root, "reset", "-q", "--", f.rel); err != nil {
		return kit.Unverifiable("flip: cannot unstage "+f.rel+" — inspect the index before any push", err)
	}
	f.restore()
	return why
}

func flip(args []string, a auditor) error {
	fs := flag.NewFlagSet("flip", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	given := map[string]*string{}
	for _, name := range []string{"root", "brief", "sha"} {
		given[name] = fs.String(name, "", "")
	}
	base, dry := fs.String("base", "main", ""), fs.Bool("dry-run", false, "")
	if err := fs.Parse(args); kit.IsHelpRequest(err) {
		return tell(flipUsage, nil)
	} else if err != nil {
		return kit.Refused("flip: " + err.Error() + "\n" + flipUsage)
	}
	brief, sha := *given["brief"], *given["sha"]
	if fs.NArg() > 0 || *given["root"] == "" || brief == "" || sha == "" || *base == "" {
		return kit.Refused("flip: --root, --brief and --sha are required\n" + flipUsage)
	}
	root, err := filepath.Abs(*given["root"])
	if err != nil {
		return kit.Unverifiable("flip: cannot resolve --root", err)
	}
	branch, err := flipBranch(root, *base)
	if err != nil {
		return err
	}
	from := change.Publish{Dir: root, Base: strings.TrimPrefix(*base, "refs/heads/"), Role: role}
	from.RemoteTip, from.TipWhy = change.TrackedTip(root, branch)
	if err := from.CheckIdentity(); err != nil {
		return err
	}
	name, email, err := kit.RoleCommitIdentity(role)
	if err != nil {
		return err
	}
	if err := a.flipCredential(root); err != nil {
		return err
	}
	rel, stamp, err := a.flip(root, brief, sha, name, true)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(rel, "docs/streams/") || filepath.Base(rel) != "README.md" || filepath.Clean(rel) != filepath.FromSlash(rel) {
		return kit.Unverifiablef(nil, "flip: statusgen named an unexpected README path %q", rel)
	}
	f := &flipper{root: root, rel: rel}
	if _, err := gitOut(root, "diff", "--quiet", "HEAD", "--", rel); err != nil {
		return kit.Refused("flip: " + rel + " differs from HEAD — commit or discard that change before the flip")
	}
	if f.before, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		return kit.Unverifiable("flip: cannot read "+rel, err)
	}
	before, err := a.lint(root)
	if err != nil {
		return err
	}
	if _, again, err := a.flip(root, brief, sha, name, false); err != nil {
		return f.undo(err)
	} else if again != stamp {
		return f.undo(kit.Unverifiable("flip: statusgen derived two different stamps for one tree", nil))
	}
	if _, err := a.closure(root, brief); err != nil {
		return f.undo(err)
	}
	if stat, err := gitOut(root, "diff", "--numstat"); err != nil || stat != "1\t1\t"+rel {
		return f.undo(kit.Refusedf("flip: the working-tree change is not exactly one line of %s (numstat %q)", rel, stat))
	}
	if err := f.write(brief, stamp, name, email); err != nil {
		return err
	}
	if err := from.CheckIdentity(); err != nil {
		return f.undo(err)
	}
	after, err := a.lint(root)
	if err != nil {
		return f.undo(err)
	}
	if added := introduced(rel, before, after, flipScope(rel, brief)); added != nil {
		return f.undo(kit.Refused("flip: the flip would introduce statusgen PROBLEM(s) — the commit was taken back:\n" + strings.Join(added, "\n")))
	}
	did, next := "committed "+f.commit, "next: open the draft PR from this worktree with deskpr (nothing was pushed)\n"
	if *dry {
		if err := f.undo(nil); err != nil {
			return err
		}
		did, next = "dry-run — "+rel+" would be committed", ""
	}
	fmt.Printf("deskevidence flip: %s on %s as %s <%s>\nverified-stamp: %s\nlint: no statusgen PROBLEM introduced (%d before, %d after)\n%s",
		did, branch, name, email, stamp, len(before), len(after), next)
	return nil
}

// flipBranch gives the branch checked out at root, which must be a clean one that is not landed on directly.
func flipBranch(root, base string) (string, error) {
	top, err := gitOut(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", kit.Unverifiable("flip: --root is not a git worktree", err)
	}
	real, err := filepath.EvalSymlinks(root)
	realTop, topErr := filepath.EvalSymlinks(top)
	if err != nil || topErr != nil || real != realTop {
		return "", kit.Refused("flip: --root must be the worktree's toplevel (" + top + ")")
	}
	branch, err := gitOut(root, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil || branch == "" {
		return "", kit.Refused("flip: HEAD is detached — check out a branch for the flip PR first")
	}
	if slices.Contains([]string{"main", "master", base}, branch) {
		return "", kit.Refused("flip: refusing to commit on " + branch + " — the flip lands on a branch and reaches " + base + " by a reviewed PR")
	}
	if _, err := gitOut(root, "diff", "--cached", "--quiet"); err != nil {
		return "", kit.Refused("flip: the index has staged changes — the flip commit carries the README alone")
	}
	return branch, nil
}

func flipScope(readme, brief string) scope {
	s := scopeOf(readme).brief(brief)
	if stream, _, ok := strings.Cut(trim(brief), "/"); ok {
		s = s.stream(stream)
	}
	return s
}

// write commits the README and reads back who the commit is by.
func (f *flipper) write(brief, stamp, name, email string) error {
	message := "verify(" + brief + "): implemented → verified\n\nVerified: " + stamp +
		"\nStamp derived by deskevidence flip from the recorded strict VERIFY: PASS."
	commit := exec.Command("git", "-C", f.root, "-c", "commit.gpgsign=false", "commit", "-q", "-m", message, "--", f.rel)
	commit.Env = append(os.Environ(), "GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email, "GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email)
	if out, err := commit.CombinedOutput(); err != nil {
		return f.undo(kit.Unverifiable("flip: git commit failed: "+trim(string(out)), err))
	}
	got, err := gitOut(f.root, "log", "-1", "--format=%an%x00%ae%x00%cn%x00%ce%x00%H")
	parts := strings.Split(got, "\x00")
	if err != nil || len(parts) != 5 {
		return kit.Unverifiable(fmt.Sprintf("flip: cannot read back the flip commit (%q) — inspect HEAD before any push", got), err)
	}
	f.commit = parts[4]
	if !slices.Equal(parts[:4], []string{name, email, name, email}) {
		return f.undo(kit.Unverifiable(fmt.Sprintf("flip: the commit did not carry the verifier identity (%q) — taken back", got), nil))
	}
	return nil
}

// flipCredential gives the audits of a local flip a credential, for the repository that the checkout comes from.
func (a *auditor) flipCredential(root string) error {
	if !a.acceptance {
		return nil
	}
	as, _, err := cred.SessionRole("deskevidence flip approval")
	if err != nil {
		return err
	}
	if as != role {
		return kit.Refused("flip approval requires the verifier session's own forge-read authority")
	}
	origin, err := originOf(root)
	if err != nil {
		return kit.Unverifiable("flip approval requires proven repository authority", err)
	}
	repo, err := forge.RemoteSlug(origin)
	if err != nil || !kit.IsAllowedRepo(repo) {
		return kit.Refused("flip approval repository is not authorized")
	}
	a.cred, err = mint(repo)
	return err
}

// originOf is the checkout's origin, or an error that says no more than that it proves none.
func originOf(root string) (string, error) {
	r, err := git.Open(root)
	if err != nil {
		return "", git.NoAuthority("repository is unreadable")
	}
	origin, err := r.OriginAuthority()
	var none git.NoAuthority
	if err != nil && !errors.As(err, &none) {
		err = git.NoAuthority("config is unreadable")
	}
	return origin, err
}
