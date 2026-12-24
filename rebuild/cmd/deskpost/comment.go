package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

func comment(args []string) error {
	kind := ""
	a, err := parse("comment", "<owner/repo> <number> --body-file F   (<number> = a PR or an issue)", "number", args, func(fs *flag.FlagSet, a *act) {
		fs.StringVar(&a.bodyFile, "body-file", "", "path to the comment body file (required)")
		fs.StringVar(&a.wantHead, "head", "", "assert the PR head the comment was written against — FULL 40- (or 64-) char "+
			"lowercase hex; refuses if the head has moved (optional; not valid on an issue)")
		fs.StringVar(&kind, "kind", "", "force the object kind for <number>: issue or mr (pr is "+
			"accepted as an alias of mr) — matters when GitLab's separate issue/MR sequences both "+
			"have a match at this number; default resolves automatically")
	})
	switch {
	case err != nil:
		return err
	case a.bodyFile == "":
		return misuse(" comment: --body-file is required")
	case a.wantHead != "" && !fullHead.MatchString(a.wantHead):
		return misuse(" comment: %s", badHead(a.wantHead))
	}
	if kind != "" {
		if a.kind, err = kit.ParseTargetKind(kind); err != nil {
			return misuse(" comment: --kind: %s", err)
		}
	}
	if a.body, err = os.ReadFile(a.bodyFile); err != nil {
		return misuse(" comment: cannot read --body-file: %s", err)
	}
	return kit.Exit(a.run(a.comment))
}

// subject is what a comment goes to. Only a pull request has a head.
type subject struct {
	issue  bool
	author forge.Account
	head   string
	labels []string
}

func (a *act) comment() outcome {
	a.digest = kit.Sha256Hex(a.body)
	a.verb = "comment:" + a.digest
	role, loop, err := cred.SessionRole("deskpost comment")
	if err != nil {
		return failed(err)
	}
	if role != reviewer {
		return refuse("deskpost comment uses reviewer credentials, but loop %q acts as %q; refusing to post as another role. "+
			"For issue comments use deskfile attach -R %s --to %d --kind issue --body-file F; "+
			"for your own PR use deskreply %[3]s %[4]d --body-file F. Keep your own DESK_LOOP identity.", loop, role, a.repo, a.number)
	}
	if !kit.IsAllowedRepo(a.repo) {
		a.digest = ""
		return a.notAllowed()
	}
	if err = a.checkSize(); err == nil {
		err = a.scanBody(scan.KindComment)
	}
	if err != nil {
		kit.MaybeExplain(os.Stderr, a.explain, err)
		return failed(err)
	}
	text, err := change.WithOnBehalfOf(string(a.body), "", a.repo)
	if err != nil {
		return failed(err)
	}
	if a.forge, err = connect(a.target); err != nil {
		return failed(err)
	}
	to, err := a.findSubject()
	if err != nil {
		return failed(err)
	}
	kind, at := forge.TargetChange, fmt.Sprintf("PR #%d at %s", a.number, short(to.head))
	if to.issue {
		kind, at = forge.TargetIssue, fmt.Sprintf("issue #%d", a.number)
		a.verb = "comment:issue:" + a.digest
	}
	if a.wantHead != "" && to.issue {
		return refuse("--head was given but #%d is an ISSUE, which has no head — drop the flag", a.number)
	}
	a.head = to.head
	if a.wantHead != "" && a.wantHead != a.head {
		return refuse("--head %s != current head %s — the comment was written against a commit that is no longer "+
			"the head; re-read the PR at %[2]s before posting", short(a.wantHead), short(a.head))
	}
	if (to.issue || a.head != "") && a.postedBefore(func(e kit.Entry) bool { return e.Result == kit.ResultOK || e.Result == kit.ResultNoop }) {
		return noop("identical comment already posted on " + at + " (idempotent no-op)")
	}
	if to.issue && !kit.VerifyGateCardCommentAdmitted(to.author.Login, to.labels) {
		if err := a.checkTrust(kind, to.author); err != nil {
			return failed(err)
		}
	}
	if err := change.PublicRepoGate(a.forge, a.target); err != nil {
		return failedAfter(err)
	}
	if a.dry {
		lines := strings.Split(strings.TrimSpace(text), "\n")
		return rehearsed("comment body passed the size cap and secret scan, repo is in the desk set, " +
			"author-trust gate cleared (enforced on issue comments only), public-repo gate passed, " +
			"no identical comment on " + at + " — stopped before POST — trailer: " + lines[len(lines)-1])
	}
	f, err := open(a.target)
	if err == nil && a.kind != "" {
		_, err = f.PostCommentTyped(a.target, a.number, a.kind, text)
	} else if err == nil {
		_, err = f.PostComment(a.target, a.number, text)
	}
	if err != nil {
		return failedAfter(err)
	}
	return done("posted comment as " + reviewerName() + " on " + at)
}

// findSubject asks the forge what the number names. Without --kind a pull request is looked for first.
func (a *act) findSubject() (*subject, error) {
	cannotSee := func(err error, format string) (*subject, error) {
		if !hasStatus(err, 404) && (a.kind == "" || !forge.NotFound(err)) {
			return nil, err
		}
		return nil, kit.Unverifiablef(nil, format+" (or this App installation cannot see it) — check the number and the repo", a.number, a.repo)
	}
	var missing error
	if a.kind != forge.TargetIssue {
		pr, err := a.forge.GetPullRequest(a.target, a.number)
		if err == nil {
			return &subject{author: pr.Author, head: pr.HeadSHA}, nil
		}
		if a.kind != "" {
			return cannotSee(err, "--kind mr was given but #%d is not a merge request (pull request) in %s")
		}
		if missing = err; !hasStatus(err, 404) {
			return nil, err
		}
	}
	var is *forge.Issue
	var err error
	if a.kind != "" {
		if is, err = a.forge.GetIssueTyped(a.target, a.number, a.kind); err != nil {
			return cannotSee(err, "--kind issue was given but #%d is not an issue in %s")
		}
	} else if is, err = a.forge.GetIssue(a.target, a.number); err != nil {
		return cannotSee(err, "#%d is neither a pull request nor an issue in %s")
	} else if is.IsPullRequest {
		return nil, missing
	}
	to := &subject{issue: true, author: is.Author}
	if a.forge.github != nil { // on GitLab the labels were never looked at
		to.labels = is.Labels
	}
	return to, nil
}
