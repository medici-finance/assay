package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

func (a *act) update(args []string) error {
	fs := a.flags()
	number := fs.Int("pr", 0, "")
	branch := fs.String("branch", "", "")
	apply, reason := scan.RegisterOverride(fs, "deskpr", "update")
	if err := parse(fs, args); err != nil {
		return err
	}
	byNumber := *number > 0
	switch {
	case fs.NArg() != 0:
		return kit.Refused("refused: update takes no arguments")
	case *number < 0:
		return kit.Refusedf("refused: --pr must be a positive PR number, got %d", *number)
	case byNumber && *branch != "":
		return kit.Refused("refused: --pr and --branch both name the target PR — give one")
	case *branch != "" && !branchName.MatchString(*branch):
		return kit.Refusedf("refused: --branch %q is not a valid branch name", *branch)
	case isMain(*branch):
		return kit.Refused("refused: --branch names the default branch (" + *branch + ") — deskpr only pushes feature branches")
	}
	if err := a.allowOverride(apply, *reason); err != nil {
		return err
	}
	if err := a.enter(); err != nil {
		return err
	}
	detached := detachedHead
	if byNumber {
		detached = ""
	}
	if err := a.preflight("", detached, true); err != nil {
		return err
	}
	if *branch != "" {
		a.branch = *branch
	}
	if err := a.checkDestination(); err != nil {
		return err
	}
	if err := a.checkTransport(); err != nil {
		return err
	}
	if !byNumber {
		tip, why := change.TrackedTip(a.dir, a.branch)
		if err := a.checkIdentity(a.mainName, tip, why); err != nil {
			return err
		}
	} else if a.offline {
		if err := a.checkIdentity(a.mainName, "", ""); err != nil {
			return wholeRangeNote(err)
		}
	}
	if err := a.scanPush("", a.branch); err != nil {
		return err
	}
	if a.offline {
		return a.done(kit.ResultDryRun, "check: every local gate passed",
			"check: ok — every local gate passed; no connection opened, nothing pushed. "+
				"Not checked (needs the forge, not run here): the Brief:/Authors:/Issue: trailer on the existing "+
				"PR's current body, whether an open PR exists for this branch, the outward-write rate "+
				"limit, the public-repo authorization gate, and the publish-identity range against the "+
				"PR's LIVE head (judged here against the local remote-tracking ref — with --pr N, the whole range "+
				"from the default branch; the real run re-judges it against the live head).")
	}
	if err := a.connect(); err != nil {
		return err
	}
	pr, err := a.toUpdate(*number)
	if err != nil {
		return err
	}
	a.row.PR = &pr.Number
	full, err := a.forge.GetPullRequest(a.target, pr.Number)
	if err != nil {
		return kit.Unverifiable("cannot read PR body for trailer check", err)
	}
	if _, err := a.checkTrailer(full.Body); err != nil {
		return err
	}
	p := push{source: "refs/heads/" + a.branch, branch: a.branch, head: a.head}
	if byNumber || *branch != "" {
		p.source, p.branch = "HEAD", full.HeadRef
		if err := a.checkNamed(full, pr.Number, *branch); err != nil {
			return err
		}
	}
	if err := a.checkIdentity(a.mainName, full.HeadSHA, ""); err != nil {
		return err
	}
	if change.AlreadyDone(a.repo, pr.Number, a.head, "update") {
		return a.done(kit.ResultNoop, "head already pushed to "+pr.URL, "noop: %s already pushed to %s", short(a.head), pr.URL)
	}
	if err := kit.AllowWrite("deskpr", a.repo, pr.Number); err != nil {
		return err
	}
	if err := change.PublicRepoGate(a.forge, a.target); err != nil {
		return err
	}
	a.wrote = true
	moved, err := a.push(p)
	if err != nil {
		return err
	}
	if !moved {
		return a.done(kit.ResultNoop, "head already on the remote for "+pr.URL, "noop: %s already on the remote for %s", short(a.head), pr.URL)
	}
	return a.done(kit.ResultOK, "pushed to "+pr.URL+a.warnIfConflicting(pr.Number), "%s", pr.URL)
}

func (a *act) toUpdate(number int) (*forge.PullRequest, error) {
	if number > 0 {
		return a.openPR(number, "deskpr update only pushes to open PRs")
	}
	pr, err := a.forge.OpenChangeForBranch(a.target, a.branch)
	if err != nil {
		return nil, kit.Unverifiable("cannot check for an open PR on the branch", err)
	}
	if pr == nil {
		return nil, kit.Refused("refused: no open PR for " + a.branch + " — run `deskpr create` first")
	}
	return pr, nil
}

func (a *act) openPR(number int, rule string) (*forge.PullRequest, error) {
	pr, err := a.forge.GetPullRequest(a.target, number)
	if err != nil {
		return nil, kit.Unverifiable(fmt.Sprintf("cannot read PR #%d", number), err)
	}
	if !strings.EqualFold(strings.TrimSpace(pr.State), "open") {
		return nil, kit.Refusedf("refused: PR #%d is %s, not OPEN — %s", number, pr.State, rule)
	}
	return pr, nil
}

func wholeRangeNote(err error) error {
	var de *kit.DeskError
	if !errors.As(err, &de) || de.Code != kit.ExitRefused {
		return err
	}
	out := *de
	out.Msg += " With --pr N the PR's head branch is unknown offline, so --check judged " +
		"the whole range; a real `update --pr N` judges only the commits the push adds beyond the PR's head. " +
		"To check that offline, name the head branch: `deskpr update --branch <head-branch> --check`."
	return &out
}

// checkNamed admits a push to a pull request that --pr or --branch names: its head branch is a feature branch of this
// repository, stands where the forge says on the remote too, and HEAD descends from it.
func (a *act) checkNamed(pr *forge.PullRequest, number int, branch string) error {
	switch {
	case pr.HeadRef == "":
		return kit.Unverifiable(fmt.Sprintf("the forge did not report PR #%d's head branch — cannot choose a push destination", number), nil)
	case isMain(pr.HeadRef):
		return kit.Refusedf("refused: PR #%d's head branch is the default branch (%s) — deskpr only pushes feature branches", number, pr.HeadRef)
	case branch != "" && pr.HeadRef != branch:
		return kit.Refusedf("refused: the open PR #%d's head branch is %q, not %q", number, pr.HeadRef, branch)
	case pr.CrossRepo == forge.CrossRepoFork:
		return kit.Refusedf("refused: PR #%d's head branch lives in a fork — deskpr update pushes only "+
			"to a PR whose head branch is in the base repository", number)
	case pr.CrossRepo != forge.CrossRepoSame:
		return kit.Unverifiable(fmt.Sprintf("could-not-check: PR #%d did not report which repository its head "+
			"branch lives in — deskpr update pushes only to a branch it has established is in the base repository", number), nil)
	}
	if err := a.scanPush("", pr.HeadRef); err != nil {
		return err
	}
	if err := a.checkLineage(pr, number); err != nil {
		return err
	}
	dest, err := a.run("remote", "get-url", "--push", "origin")
	if err != nil || dest == "" {
		return kit.Unverifiable("cannot resolve origin's push URL to read the PR head branch", err)
	}
	ref := "refs/heads/" + pr.HeadRef
	out, err := a.run("ls-remote", "--refs", dest, ref)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("cannot read %s from the push destination", ref), err)
	}
	held := ""
	for line := range strings.SplitSeq(out, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == ref {
			held = f[0]
		}
	}
	if held == "" {
		return kit.Refusedf("refused: the push destination holds no %s, the head branch the forge reports "+
			"for PR #%d — pushing would create a new branch rather than update the PR", ref, number)
	}
	if !strings.EqualFold(held, strings.TrimSpace(pr.HeadSHA)) {
		return kit.Refusedf("refused: the push destination's %s is at %s but the forge reports PR #%d's "+
			"head as %s — re-run once they agree (fetch, merge, never rebase)", ref, short(held), number, short(pr.HeadSHA))
	}
	return nil
}

func (a *act) checkLineage(pr *forge.PullRequest, number int) error {
	if strings.TrimSpace(pr.HeadSHA) == "" {
		return kit.Refusedf("refused: the forge reported no head commit for PR #%d — cannot prove HEAD descends from it", number)
	}
	head := short(pr.HeadSHA)
	ok, err := a.git.IsAncestor(pr.HeadSHA, "HEAD")
	if err != nil {
		return kit.Refusedf("refused: cannot prove HEAD descends from PR #%d's head commit %s (%v) — "+
			"`git fetch origin %s` and merge it into this branch, then re-run", number, head, err, pr.HeadRef)
	}
	if !ok {
		return kit.Refusedf("refused: HEAD does not descend from PR #%d's head commit %s on %q — "+
			"merge origin/%[3]s into this branch (never rebase), then re-run", number, head, pr.HeadRef)
	}
	merged, err := a.git.IsAncestor(pr.HeadSHA, a.mainRef)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("cannot check whether PR #%d's head commit is already in %s", number, a.mainRef), err)
	}
	if merged {
		return kit.Refusedf("refused: PR #%d's head commit %s is already contained in %s — the PR carries "+
			"nothing of its own, so descending from it does not show this is the PR you meant; check the PR number", number, head, a.mainRef)
	}
	return nil
}
