package main

// flip.go — `deskevidence flip`: the sanctioned implemented → verified board flip
// for a gate: model brief (#2074).
//
// The flip lands as a LOCAL commit on a branch of the verifier's worktree,
// authored AND committed by the verifier App's bound bot identity
// (deskkit.RoleWorktreeCommitIdentity("verifier")), so the draft PR that
// carries it passes deskpr's publish-identity gate exactly as that gate stands.
// It never pushes, never opens the PR, and never runs on main/master — the
// Contents-API Evidence landing (the main verb) is unchanged and separate.
//
// The stamp is not typed by anyone: `statusgen verifyflip` derives it from the
// brief's recorded strict **VERIFY: PASS** and refuses on a verdict, sha or
// runner mismatch, gate: human, any risk: yes and irreversible. This verb adds
// the tree-level checks around that write: the verified-closure check, a diff
// that is exactly the one README line or the one new state record, the identity of the commit it made, the
// publish-identity gate over the branch, and the statusgen PROBLEM-diff (no
// PROBLEM introduced) judged on the COMMIT, since some checks read history.

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const flipUsage = `deskevidence flip — commit one gate: model brief's implemented → verified flip as the verifier App, on a branch.

USAGE:
  deskevidence flip --root <worktree> --brief <stream>/<NN> --sha <sha> [--base main] [--dry-run] [--acceptance-forge]

Runs ` + "`statusgen verifyflip`" + ` (the stamp is derived from the recorded strict
**VERIFY: PASS**; refused on a verdict/sha/runner mismatch, gate: human, any risk: yes,
irreversible), refuses if the flip introduces a statusgen PROBLEM or the tree does not
then present a verified closure, and commits the README — or, for a stream that keeps
records, the one new state record — alone as the verifier App's bot
identity on the current branch. Refused on main/master, a detached HEAD, staged changes,
a README or a record that differs from HEAD, or unpublished commits the publish-identity gate
would refuse. For a stream that keeps records flip asks the forge without
--acceptance-forge too, because only the forge knows who made the commit of the run record;
the flag stays accepted on GitHub. The worktree must hold that commit: fetch and merge it after
--run-record has landed it. Work that landed in another repository is read from its checkout,
which DESK_ROOTS or DESK_CHECKOUTS names or which lies beside the worktree. The offline range uses origin's tracking ref for this branch (never
its upstream); missing or divergent tips judge the whole branch, and a refusal
says why the tip was not used. Publication
rechecks the live destination. Nothing is pushed: open the draft PR from the worktree with deskpr.

The after-lint judges the COMMITTED flip (some checks read history, not the tree), so a
refusal there — and --dry-run — makes the commit and then takes it back off the branch
(reset --soft to the parent, README restored): the branch, index and tree end as they began.
If the change cannot be taken back, flip exits 6 and names what may have stayed changed.`

// verifyFlipFn runs `statusgen verifyflip` (seam: tests stub it). It returns the
// README path relative to root and the derived stamp.
var verifyFlipFn = statusgenVerifyFlip

// checkVerifiedFn is the verified-closure check (seam: tests stub it).
var checkVerifiedFn = checkVerifiedClosure

func runFlip(args []string, options childOptions) error {
	fs := flag.NewFlagSet("flip", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "")
	brief := fs.String("brief", "", "")
	sha := fs.String("sha", "", "")
	base := fs.String("base", "main", "")
	dryRun := fs.Bool("dry-run", false, "")
	if err := fs.Parse(args); err != nil {
		if deskkit.IsHelpRequest(err) {
			fmt.Fprintln(stderr, flipUsage)
			return deskkit.ErrHelpRequested
		}
		return deskkit.Refused("flip: " + err.Error() + "\n" + flipUsage)
	}
	if fs.NArg() > 0 || *root == "" || *brief == "" || *sha == "" || *base == "" {
		return deskkit.Refused("flip: --root, --brief and --sha are required\n" + flipUsage)
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return deskkit.Unverifiable("flip: cannot resolve --root", err)
	}

	// The worktree: its own toplevel, on a named branch that is not the base.
	top, err := gitcore.Toplevel(abs)
	if err != nil {
		return deskkit.Unverifiable("flip: --root is not a git worktree", err)
	}
	if !samePath(top, abs) {
		return deskkit.Refused("flip: --root must be the worktree's toplevel (" + top + ")")
	}
	repo, err := gitcore.Open(abs)
	if err != nil {
		return deskkit.Unverifiable("flip: cannot read the git worktree", err)
	}
	branch, err := repo.SymbolicRefShortHEAD()
	if err != nil || branch == "" {
		return deskkit.Refused("flip: HEAD is detached — check out a branch for the flip PR first")
	}
	if branch == "main" || branch == "master" || branch == *base {
		return deskkit.Refused("flip: refusing to commit on " + branch + " — the flip lands on a branch and reaches " + *base + " by a reviewed PR")
	}
	if staged, err := repo.HasStagedChanges(); err != nil {
		return deskkit.Unverifiable("flip: cannot read what is staged", err)
	} else if staged {
		return deskkit.Refused("flip: the index has staged changes — the flip commit carries its own change alone")
	}
	// Freeze the explicit branch's offline tip across both checks. Already-landed
	// Evidence is not published again; every new commit must still match. deskpr
	// confirms the live destination before publishing this local result.
	remoteTip, tipWhy := deskkit.PublishTrackingTip(abs, branch)
	if err := publishIdentityGate(abs, *base, remoteTip, tipWhy); err != nil {
		return err
	}

	name, email, err := deskkit.RoleWorktreeCommitIdentity("verifier")
	if err != nil {
		return err
	}

	options, err = prepareFlipApproval(abs, options)
	if err != nil {
		return err
	}

	if briefstore.Converted(abs, strings.TrimSpace(*brief)) {
		// Who made the commit of a run record is known only to the forge, and what landed in
		// another repository only to its clone.
		options.asksForge = true
		if options.roots, err = deskkit.NeighbourRoots("", ""); err != nil {
			return err
		}
	}

	// Plan: every refusal statusgen owns, nothing written.
	rel, stamp, err := verifyFlipFn(abs, *brief, *sha, name, true, options)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(rel, "docs/streams/") || filepath.Base(rel) != "README.md" || filepath.Clean(rel) != filepath.FromSlash(rel) {
		return deskkit.Unverifiable(fmt.Sprintf("flip: statusgen named an unexpected README path %q", rel), nil)
	}
	written, restore, err := flipWrite(abs, rel, *brief)
	if err != nil {
		return err
	}

	// The PROBLEM baseline, read on the tree as it stands.
	before, err := statusgenLintFn(abs, options)
	if err != nil {
		return err
	}

	// The write: statusgen's own refusals run again on the live tree.
	if _, stamp2, err := verifyFlipFn(abs, *brief, *sha, name, false, options); err != nil {
		return stopped(restore(), err)
	} else if stamp2 != stamp {
		return stopped(restore(), deskkit.Unverifiable("flip: statusgen derived two different stamps for one tree", nil))
	}
	if _, err := checkVerifiedFn(abs, *brief, options); err != nil {
		return stopped(restore(), err)
	}
	if rel, err = written(); err != nil {
		return stopped(restore(), err)
	}
	unstage := func() error {
		var staged error
		if _, err := gitOut(abs, "reset", "-q", "--", rel); err != nil {
			staged = deskkit.Unverifiable("flip: cannot unstage "+rel+" — inspect the index before any push", err)
		}
		return errors.Join(staged, restore())
	}
	if _, err := gitOut(abs, "add", "--", rel); err != nil {
		return stopped(unstage(), deskkit.Unverifiable("flip: cannot stage "+rel, err))
	}

	// The commit. Several lint checks (the human-stamp gain gate among them) judge
	// COMMITTED history against the base, so the after-lint runs on the commit; a
	// refusal, or --dry-run, then takes that unpushed commit back off the branch.
	msg := fmt.Sprintf("verify(%s): implemented → verified\n\nVerified: %s\nStamp derived by deskevidence flip from the recorded strict VERIFY: PASS.", *brief, stamp)
	commit := exec.Command("git", "-C", abs, "-c", "commit.gpgsign=false", "commit", "-q", "-m", msg, "--", rel)
	commit.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email,
		"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email)
	if out, err := commit.CombinedOutput(); err != nil {
		return stopped(unstage(), deskkit.Unverifiable("flip: git commit failed: "+strings.TrimSpace(string(out)), err))
	}
	got, err := gitOut(abs, "log", "-1", "--format=%an%x00%ae%x00%cn%x00%ce%x00%H")
	parts := strings.Split(got, "\x00")
	if err != nil || len(parts) != 5 {
		return deskkit.Unverifiable(fmt.Sprintf("flip: cannot read back the flip commit (%q) — inspect HEAD before any push", got), err)
	}
	flipSHA := parts[4]
	uncommit := func() error {
		if head, herr := repo.HeadID(); herr != nil || head != flipSHA {
			return deskkit.Unverifiable("flip: HEAD moved off the flip commit "+flipSHA+" — inspect the branch before any push", herr)
		}
		if _, rerr := gitOut(abs, "reset", "-q", "--soft", "HEAD~1"); rerr != nil {
			return deskkit.Unverifiable("flip: cannot take the flip commit "+flipSHA+" back — drop it before any push", rerr)
		}
		return unstage()
	}
	if parts[0] != name || parts[1] != email || parts[2] != name || parts[3] != email {
		return stopped(uncommit(), deskkit.Unverifiable(fmt.Sprintf("flip: the commit did not carry the verifier identity (%q) — taken back", got), nil))
	}
	if err := publishIdentityGate(abs, *base, remoteTip, tipWhy); err != nil {
		return stopped(uncommit(), err)
	}
	after, err := statusgenLintFn(abs, options)
	if err != nil {
		return stopped(uncommit(), err)
	}
	introduced, excused := attributeIntroduced(before, after, flipScope(rel, *brief))
	printExcused(stderr, rel, excused)
	if len(introduced) > 0 {
		return stopped(uncommit(), deskkit.Refused("flip: the flip would introduce statusgen PROBLEM(s) — the commit was taken back:\n"+strings.Join(introduced, "\n")))
	}
	if *dryRun {
		if uerr := uncommit(); uerr != nil {
			return uerr
		}
		fmt.Fprintf(stdout, "deskevidence flip: dry-run — %s would be committed on %s as %s <%s>\nverified-stamp: %s\nlint: no statusgen PROBLEM introduced (%d before, %d after)\n",
			rel, branch, name, email, stamp, len(before), len(after))
		return nil
	}
	fmt.Fprintf(stdout, "deskevidence flip: committed %s on %s as %s <%s>\nverified-stamp: %s\nlint: no statusgen PROBLEM introduced (%d before, %d after)\nnext: open the draft PR from this worktree with deskpr (nothing was pushed)\n",
		flipSHA, branch, name, email, stamp, len(before), len(after))
	return nil
}

// statusgenVerifyFlip shells `statusgen verifyflip`: exit 1 is a refusal, any
// other failure is could-not-check.
func statusgenVerifyFlip(root, brief, sha, runner string, dryRun bool, options childOptions) (rel, stamp string, err error) {
	if _, lerr := exec.LookPath("statusgen"); lerr != nil {
		return "", "", deskkit.Unverifiable("flip: statusgen is not on PATH", lerr)
	}
	args := []string{"--brief", brief, "--sha", sha, "--runner", runner}
	if dryRun {
		args = append(args, "--dry-run")
	}
	cmd := statusgenAudit(context.Background(), auditFlip, root, options, args...)
	cmd.Dir = os.TempDir()
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if rerr := cmd.Run(); rerr != nil {
		if e, ok := rerr.(*exec.ExitError); ok && e.ExitCode() == 1 {
			return "", "", deskkit.Refused("flip: " + strings.TrimSpace(errb.String()))
		}
		return "", "", deskkit.Unverifiable("flip: statusgen verifyflip could not check: "+strings.TrimSpace(errb.String()), rerr)
	}
	for _, ln := range strings.Split(out.String(), "\n") {
		if v, ok := strings.CutPrefix(ln, "readme: "); ok {
			rel = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(ln, "verified-stamp: "); ok {
			stamp = strings.TrimSpace(v)
		}
	}
	if rel == "" || stamp == "" {
		return "", "", deskkit.Unverifiable("flip: statusgen verifyflip printed no readme/stamp (an older statusgen?)", nil)
	}
	return rel, stamp, nil
}

// flipScope is what a flip touches: the board README it commits (every brief of that
// stream) and the flipped brief's own stream, by statusgen's key as well as by directory.
// The flip's new-PROBLEM diff attributes by it exactly as a landing's does (lintdiff.go).
func flipScope(readme, brief string) landingScope {
	s := landingScopeOf(readme)
	s.addBrief(brief)
	if stream, _, ok := strings.Cut(strings.TrimSpace(brief), "/"); ok {
		s.addStream(stream)
	}
	return s
}

// stopped is why a flip ended. When back says that its change was not taken back, that comes first,
// and the end is could-not-check whatever the reason was.
func stopped(back, why error) error {
	if back == nil {
		return why
	}
	return deskkit.Unverifiable(back.Error()+"\nThe flip had stopped because: "+why.Error(), nil)
}

// flipWrite returns how the one change a flip makes is read back and taken back. On a stream
// that keeps records it is one new state record; on any other, one line of its README. An error of
// restore names what may have stayed changed.
func flipWrite(root, readme, brief string) (written func() (string, error), restore func() error, err error) {
	if key := strings.TrimSpace(brief); briefstore.Converted(root, key) {
		stream, num, _ := strings.Cut(key, "/")
		return recordFlipWrite(root, "docs/streams/"+stream+"/records/"+num)
	}
	file := filepath.Join(root, filepath.FromSlash(readme))
	if _, err := gitOut(root, "diff", "--quiet", "HEAD", "--", readme); err != nil {
		return nil, nil, deskkit.Refused("flip: " + readme + " differs from HEAD — commit or discard that change before the flip")
	}
	orig, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, deskkit.Unverifiable("flip: cannot read "+readme, err)
	}
	written = func() (string, error) {
		numstat, err := gitOut(root, "diff", "--numstat")
		if err != nil || numstat != "1\t1\t"+readme {
			return "", deskkit.Refused(fmt.Sprintf("flip: the working-tree change is not exactly one line of %s (numstat %q)", readme, numstat))
		}
		return readme, nil
	}
	return written, func() error {
		if now, err := os.ReadFile(file); err == nil && bytes.Equal(now, orig) {
			return nil
		}
		if err := os.WriteFile(file, orig, 0o644); err != nil {
			return deskkit.Unverifiable("flip: "+readme+" could not be put back as it was and may have stayed changed — restore it before anything else is done here", err)
		}
		return nil
	}, nil
}

func recordFlipWrite(root, dir string) (written func() (string, error), restore func() error, err error) {
	changed := func() ([]string, error) {
		out, err := gitOut(root, "status", "--porcelain", "-z", "--untracked-files=all", "--", "docs/streams")
		return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), err
	}
	if had, err := changed(); err != nil {
		return nil, nil, deskkit.Unverifiable("flip: cannot read the state of docs/streams", err)
	} else if len(had) > 0 {
		return nil, nil, deskkit.Refused(fmt.Sprintf("flip: docs/streams has changes that are not committed (%q) — commit or discard them before the flip", had))
	}
	added := func() (string, error) {
		now, err := changed()
		if err != nil || len(now) != 1 {
			return "", deskkit.Refused(fmt.Sprintf("flip: the working-tree change is not exactly one new state record in %s (%q)", dir, now))
		}
		file, isNew := strings.CutPrefix(now[0], "?? ")
		if _, ok := briefstore.RecordOf(file); !isNew || !ok || path.Dir(file) != dir || !strings.Contains(path.Base(file), "-"+string(fact.KState)+"-") {
			return "", deskkit.Refused(fmt.Sprintf("flip: the working-tree change is not exactly one new state record in %s (%q)", dir, now))
		}
		// No forge is asked here, so a repository other than this one is taken for a hidden one.
		register, _ := deskkit.OriginRepoSlug(root)
		return briefstore.HideReferencesIn(root, file, register, nil)
	}
	return added, func() error {
		// Nothing there differed from HEAD before, so every new record in dir is this flip's, and
		// whatever still differs afterwards has stayed changed.
		now, _ := changed()
		for _, f := range now {
			if file, isNew := strings.CutPrefix(f, "?? "); isNew && path.Dir(file) == dir {
				_ = os.Remove(filepath.Join(root, filepath.FromSlash(file)))
			}
		}
		left, err := changed()
		if err != nil {
			return deskkit.Unverifiable("flip: cannot read whether docs/streams is as it was; a new state record in "+dir+" may have stayed — inspect it before anything else is done here", err)
		}
		if len(left) > 0 {
			return deskkit.Unverifiable(fmt.Sprintf("flip: docs/streams could not be put back as it was, this has stayed changed: %q — restore it before anything else is done here", left), nil)
		}
		return nil
	}, nil
}

// gitOut runs git -C dir args and returns trimmed stdout.
func gitOut(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func samePath(a, b string) bool {
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	return ea == nil && eb == nil && ra == rb
}
