package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

func (a *act) edit(args []string) error {
	fs := a.flags()
	bodyFile := fs.String("body-file", "", "")
	title := fs.String("title", "", "")
	decided := fs.String("decided", "", "")
	number := fs.Int("pr", 0, "")
	var link relink
	fs.IntVar(&link.from, "relink-from", 0, "")
	fs.IntVar(&link.to, "relink-to", 0, "")
	fs.StringVar(&link.reason, "relink-reason", "", "")
	apply, reason := scan.RegisterOverride(fs, "deskpr", "edit")
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return kit.Refused("refused: edit takes no positional arguments — it edits the OPEN PR of the branch this worktree is on (or the one --pr N names)")
	}
	if *number < 0 {
		return kit.Refusedf("refused: --pr must be a positive PR number, got %d", *number)
	}
	if err := a.allowOverride(apply, *reason); err != nil {
		return err
	}
	if *bodyFile == "" {
		return kit.Refused("refused: --body-file is required — `deskpr edit` replaces the PR body with the contents of that file")
	}
	fs.Visit(func(f *flag.Flag) { link.wanted = link.wanted || strings.HasPrefix(f.Name, "relink-") })
	if err := link.check(); err != nil {
		return err
	}
	body, err := readBody(*bodyFile)
	if err != nil {
		return err
	}
	if body, err = a.decide(body, *decided); err != nil {
		return err
	}
	texts := []scan.Field{{Name: "PR body", Text: body}, {Name: "PR title", Text: *title}, {Name: "relink reason", Text: link.reason}}
	for i, t := range texts {
		if i > 0 && t.Text == "" {
			continue
		}
		if err := a.scan(t.Name, t.Text, scan.Surface); err != nil {
			return err
		}
	}
	if err := a.enter(); err != nil {
		return err
	}
	if _, err := a.checkTrailer(body); err != nil {
		return err
	}
	detached := "detached HEAD — deskpr edit finds its PR by branch; name the PR with --pr N " +
		"(admitted when HEAD is exactly that PR's head commit, or when that PR is in this repository and " +
		"already carries a link trailer), or check out the PR's head branch"
	if *number > 0 {
		detached = ""
	}
	if err := a.preflight("", detached, *number == 0); err != nil {
		return err
	}
	if err := link.checkBody(body, a.repo); err != nil {
		return err
	}
	if a.offline {
		unread := "whether an open PR exists for this branch"
		if *number > 0 {
			unread = fmt.Sprintf("PR #%d's state, head, repository and current link trailer (whether this checkout may edit it)", *number)
		}
		if link.wanted {
			unread += fmt.Sprintf(", --relink-from #%d against the PR's current trailer, issue #%d's existence, "+
				"state, trust and gates (--relink-to)", link.from, link.to)
		}
		return a.done(kit.ResultDryRun, "check: every local gate passed",
			"check: ok — every local gate passed; no connection opened, nothing pushed. "+
				"Not checked (needs the forge, not run here): trailer-immutability against the existing "+
				"PR's current body, the self-containment scan's bare-#N hint (which uses the PR's own "+
				"number), %s, the outward-write rate limit, and the public-repo authorization gate.", unread)
	}
	if err := a.connect(); err != nil {
		return err
	}
	pr, err := a.toEdit(*number, link.wanted)
	if err != nil {
		return err
	}
	a.row.PR = &pr.Number
	if link.wanted {
		if err := link.admit(pr.Body, body, a.repo); err != nil {
			return err
		}
		if err := a.checkRelinkTo(link.to); err != nil {
			return err
		}
	} else if was, linked := linkLine(pr.Body); linked {
		if now, _ := linkLine(body); was != now {
			return kit.Refusedf("refused: the replacement body changes the PR's link trailer (%s → %s) — a work item link is not "+
				"editable after the fact. Keep `%[1]s` in the body and re-run; a PR that genuinely delivers different "+
				"work is a different PR.", was, now)
		}
	}
	if err := a.selfContained(pr.Number, texts...); err != nil {
		return err
	}
	same := change.WithoutOnBehalfOfSuffix(pr.Body) == body && (*title == "" || *title == pr.Title)
	if same && (*decided == "" || slices.Contains(pr.Labels, change.DecidedLabel.Name)) {
		return a.done(kit.ResultNoop, "body/title already match "+pr.URL, "noop: %s already carries this body/title", pr.URL)
	}
	if err := kit.AllowWrite("deskpr", a.repo, pr.Number); err != nil {
		return err
	}
	if err := change.PublicRepoGate(a.forge, a.target); err != nil {
		return err
	}
	if same {
		a.wrote = true
		if err := a.labelDecided(pr.Number, pr.URL, "the body already carried its Desk-decided block"); err != nil {
			return err
		}
		return a.done(kit.ResultOK, "reconciled the "+change.DecidedLabel.Name+" label on "+pr.URL+" (body unchanged)",
			"reconciled: %s already carried this body; applied the missing %s label", pr.URL, change.DecidedLabel.Name)
	}
	in := forge.EditChangeInput{Title: *title}
	if in.Body, err = change.WithOnBehalfOf(body, "", a.repo); err != nil {
		return err
	}
	return a.write(pr, in, link, *decided != "")
}

// write edits the pull request and posts the notice that asks for another review.
func (a *act) write(pr *forge.PullRequest, in forge.EditChangeInput, link relink, label bool) error {
	comment := func(text string) error {
		_, err := a.forge.PostCommentTyped(a.target, pr.Number, kit.TargetChange, text)
		return err
	}
	a.wrote = true
	if link.wanted {
		if err := comment(link.audit()); err != nil {
			return kit.Unverifiable("the link-correction audit comment could not be posted, so the body was NOT edited — "+
				"re-run once the forge is reachable", err)
		}
	}
	if err := a.forge.EditChange(a.target, pr.Number, in); err != nil {
		if link.wanted {
			return kit.Unverifiable(fmt.Sprintf("edit change failed after the link-correction audit comment was posted — the PR "+
				"may still carry %s; check the PR body: if it still carries %[1]s, re-run this verb to land "+
				"the correction; if it already carries %s, the edit landed and nothing is left to do", link.was, link.now), err)
		}
		return kit.Unverifiable("edit change failed", err)
	}
	changed := []string{"body"}
	if in.Title != "" {
		changed = append(changed, "title")
	}
	a.row.Detail = "edited " + strings.Join(changed, "+") + " of " + pr.URL
	if link.wanted {
		a.row.Detail += " (link " + link.was + " -> " + link.now + ")"
	}
	noticeErr := comment(fmt.Sprintf("PR %s edited by %s — re-review requested.\n\n"+
		"A body/title edit moves no head SHA, so a review monitor keyed on the head records no event for it. "+
		"This comment is that event: the PR's description changed, the commits did not.\n\n"+
		"Posted by `deskpr edit`, which ran the same trailer, secret-scan, self-containment and public-repo "+
		"gates as `deskpr create` and wrote an audit row.\n", strings.Join(changed, " and "), editor()))
	if label {
		notice := "the re-review notice WAS posted"
		if noticeErr != nil {
			notice = "the re-review notice could NOT be posted either (" + noticeErr.Error() + ") — post it by hand"
		}
		if err := a.labelDecided(pr.Number, pr.URL, "the edit landed and "+notice); err != nil {
			return err
		}
	}
	if noticeErr != nil {
		return kit.Unverifiable("the body/title edit LANDED at "+pr.URL+", but the re-review notice comment could NOT be posted. "+
			"An edit moves no head SHA, so nothing else will tell the review desk this PR changed — post the "+
			"notice by hand, or re-run this verb once the forge is reachable", noticeErr)
	}
	return a.done(kit.ResultOK, a.row.Detail, "%s", pr.URL)
}

func editor() string {
	if role, _, err := cred.SessionRole("deskpr"); err == nil {
		return "the " + role + " App"
	}
	return "the desk"
}

// toEdit finds the branch's pull request, or the one that --pr names: this checkout's own, or for an edit that keeps
// the link any of this repository that has one.
func (a *act) toEdit(number int, relinks bool) (*forge.PullRequest, error) {
	if number <= 0 {
		open, err := a.forge.OpenChangeForBranch(a.target, a.branch)
		if err != nil {
			return nil, kit.Unverifiable("cannot look up the open PR for the branch", err)
		}
		if open == nil {
			return nil, kit.Refused("refused: no OPEN PR for " + a.branch +
				" — `deskpr edit` corrects an existing open PR's text; a merged or closed PR is not editable through this verb, " +
				"and a branch with no PR yet wants `deskpr create` (a worktree at an open PR's head commit on another " +
				"branch name edits it with --pr N)")
		}
		pr, err := a.forge.GetPullRequest(a.target, open.Number)
		if err != nil {
			return nil, kit.Unverifiable("cannot read the PR's current body/title", err)
		}
		pr.Number, pr.URL = open.Number, open.URL
		return pr, nil
	}
	pr, err := a.openPR(number, "deskpr edit only writes to open PRs")
	if err != nil || change.CheckOwn("deskpr edit", change.Checkout{Branch: a.branch, Head: a.head}, pr) == nil {
		return pr, err
	}
	const cause = "its branch is not the PR's head branch and its HEAD is not the PR's head commit"
	if relinks {
		return nil, kit.Refusedf("refused: this worktree is not PR #%d's own (%s) — --relink-* changes a PR's link, so it "+
			"runs only from the PR's own checkout, never through the other-checkout admission that rests on the "+
			"link staying fixed", number, cause)
	}
	own := fmt.Sprintf("this worktree is not PR #%d's own (%s)", number, cause)
	if pr.CrossRepo == forge.CrossRepoFork {
		return nil, kit.Refused("refused: " + own + ", and the PR's head branch lives in a fork — from another checkout " +
			"deskpr edit --pr writes only to a same-repository PR; run it from a checkout of the PR's head")
	}
	if pr.CrossRepo != forge.CrossRepoSame {
		return nil, kit.Unverifiable("could-not-check: "+own+", and the forge did not report which repository the PR's "+
			"head branch lives in — from another checkout deskpr edit --pr writes only to a PR it has established "+
			"is in this repository", nil)
	}
	if _, linked := linkOf(pr.Body); !linked {
		return nil, kit.Refused("refused: " + own + ", and the PR's current body carries no Brief:/Authors:/Issue: link " +
			"trailer — from another checkout deskpr edit --pr writes only to a PR already linked to its work item " +
			"(the link then cannot change). Run it from a checkout of the PR's head, or check the PR number")
	}
	return pr, nil
}
