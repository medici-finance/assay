package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const maxBody = 16 * 1024

// reviewOrRecipe posts the verdict, and when the budget is spent prints how to post a correctness verdict by hand.
func (a *act) reviewOrRecipe() int {
	if a.shape.state == "" {
		words := strings.Split(verdictWords[a.shape.verb], "|")
		note(": %s --verdict must be '%s' or '%s'", a.shape.verb, words[0], words[1])
		return misused
	}
	code := a.run(a.review)
	if code == kit.ExitRateLimited && a.shape.kind == correctness {
		fmt.Fprintf(os.Stderr, `
deskpost review: RATE-LIMITED — the verdict was NOT posted.

If you fall back to the raw command, note that `+"`gh pr review`"+` has NO head-pinning flag
(#197): it attaches to whatever the head is at post time, so a verdict formed
against %s can silently land on a commit nobody reviewed. Re-assert the head and ABORT on
mismatch — do not post a stale verdict:

  cur=$(gh api repos/%s/pulls/%d --jq .head.sha)
  [ "$cur" = "%s" ] || { echo "HEAD MOVED ($cur) — re-review at the new head; DO NOT post"; exit 1; }
  GH_TOKEN=... gh pr review %[3]d -R %[2]s --%[5]s --body-file %[6]s

Preferred: sleep the stated retry-after and attempt ONCE more through deskpost, which
pins the head itself.
`, short(a.wantHead), a.repo, a.number, a.wantHead, a.verdict, a.bodyFile)
	}
	return code
}

func (a *act) review() outcome {
	a.verb, a.digest = "review:"+a.shape.flag, kit.Sha256Hex(a.body)
	if out := a.checkLoop(); out.err != nil {
		return out
	}
	if !kit.IsAllowedRepo(a.repo) {
		a.digest = ""
		return a.notAllowed()
	}
	text, err := a.checkReview()
	if err != nil {
		kit.MaybeExplain(os.Stderr, a.explain, err)
		return failed(err)
	}
	a.verb = "review:" + a.shape.kind + ":" + a.shape.flag
	a.head = a.wantHead
	if a.postedBefore(func(e kit.Entry) bool { return e.Result == kit.ResultOK && e.BodyDigest == a.digest }) {
		return noop("already posted " + a.verb + " with this exact body at " + short(a.head) + " (idempotent no-op)")
	}
	a.head = ""
	if a.forge, err = connect(a.target); err != nil {
		return failed(err)
	}
	pr, err := a.pullRequest()
	if err != nil {
		return failed(err)
	}
	if a.head = pr.HeadSHA; a.head != a.wantHead {
		return refuse("--head %s != current head %s — a verdict must not land on unreviewed code", short(a.wantHead), short(a.head))
	}
	if _, out := a.checkFloor(func() ([]string, error) {
		return a.changedPaths(pr.ChangedFiles, "the risk-class determination behind the model floor")
	}); out.err != nil {
		return out
	}
	reviews, err := a.forge.ReviewsAtHead(a.target, a.number)
	if err != nil {
		return failed(err)
	}
	gates := func() outcome { return a.writeGates(forge.TargetChange, pr.Author) }
	at, why := a.findRecorded(reviews)
	if at >= 0 {
		found := "equivalent " + a.verb + " by " + reviewerName() + " already present at " + short(a.head) + " (idempotent no-op; " + why + ")"
		if a.shape.kind != correctness {
			return noop(found)
		}
		return a.holdForRecorded(reviews[at+1:], found, gates)
	}
	if why != "" {
		note(": WARNING: %s", why)
	}
	if out := gates(); out.err != nil {
		return out
	}
	if err := a.checkNotAuthor(pr.Author.Login); err != nil {
		return failedAfter(err)
	}
	if a.dry {
		return rehearsed("review body passed the verdict schema, size cap and secret scan (kind=" + a.shape.kind +
			"), --head matches the current head " + short(a.head) + ", trust gate passed, public-repo " +
			"gate passed, no equivalent verdict already at head — stopped before POST")
	}
	return a.post(text, pr.ChangedFiles)
}

func (a *act) notAllowed() outcome {
	return refuse("repo %s is not in the fixed desk repo set", a.repo)
}

func (a *act) checkLoop() outcome {
	verb := "deskpost " + a.shape.verb
	role, loop, err := cred.SessionRole(verb)
	if err != nil {
		return failed(err)
	}
	if role == reviewer {
		return outcome{}
	}
	var loops []string
	for _, l := range cred.RoleLoops() {
		if r, _ := cred.RoleForLoop(l); r == reviewer {
			loops = append(loops, l)
		}
	}
	return refuse("%s posts a review verdict as the reviewer, but loop %q acts as %q; refusing to post another role's verdict (#6069). "+
		"Verdicts come from the %s window. Keep your own DESK_LOOP identity.", verb, loop, role, strings.Join(loops, " or "))
}

func (a *act) checkSize() error {
	if len(a.body) > maxBody {
		return kit.Refusedf("refused: body is %d bytes; the limit is %d (16 KiB)", len(a.body), maxBody)
	}
	return nil
}

func (a *act) scanBody(kind string) error {
	return scan.Check(scan.Write{Repo: a.repo, Kind: kind, NumberHint: a.number, Fields: []scan.Field{{Name: "body", Text: string(a.body)}}})
}

// checkReview returns the text to post.
func (a *act) checkReview() (text string, err error) {
	body := string(a.body)
	if err := a.checkSize(); err != nil {
		return "", err
	}
	malformed := func(msg string) (string, error) {
		return "", kit.Refused("refused: review body has " + msg + " (see tools/desk/README.md verdict-format)" + change.OfflineHint("deskpost", "--dry-run"))
	}
	if !heading.MatchString(body) {
		return malformed("no '## ' heading — the verdict schema requires at least one Markdown H2 section")
	}
	if !verdictLine.MatchString(body) {
		return malformed("no verdict line — it must carry a line 'Verdict: approve|request-changes' or 'Security-Review: pass|fail'")
	}
	if err := a.scanBody(scan.KindReview); err != nil {
		return "", err
	}
	if err := change.CheckFindings(body, false); err != nil {
		return "", err
	}
	if text, err = change.WithOnBehalfOf(body, "", a.repo); err != nil {
		return "", err
	}
	return text, a.checkLane(body)
}

// checkLane refuses a body that speaks for another lane, or against the verdict on the command line.
func (a *act) checkLane(body string) error {
	lane, err := laneOfVerdict(body)
	got := markOf(body)
	switch {
	case err != nil:
		return err
	case lane != a.shape.kind && lane == correctness:
		return kit.Refused("refused: `security-review` posts the SECURITY verdict, but this body carries a " +
			"correctness verdict line — post a correctness verdict with `deskpost review --verdict approve|request-changes`")
	case lane != a.shape.kind:
		return kit.Refused("refused: `review` posts the CORRECTNESS verdict, but this body carries a " +
			"security verdict line — post a security verdict with `deskpost security-review --verdict pass|fail` " +
			"(a security PASS must land as a COMMENTED review, never APPROVED)")
	case lane == correctness && got != noMark:
		return kit.Refusedf("refused: `review` posts the CORRECTNESS verdict, but this body also carries a "+
			"'Security-Review: %s' marker that the flip gate reads as a security verdict "+
			"(emphasis such as `**Security-Review: pass**` counts) — a review posts exactly ONE "+
			"verdict kind: post the security verdict with `deskpost security-review --verdict pass|fail`, "+
			"or quote the other lane's line (prefix '> ') when citing it", got)
	case lane == securityLn && got != a.shape.mark:
		return kit.Refusedf("refused: --verdict %s does not match the body, which reads as %s — the flag and the "+
			"'Security-Review:' line must agree, or the posted artifact misstates its own verdict", a.shape.flag, got)
	}
	findings, _, err := change.ParseFindings(body)
	if err != nil {
		return err
	}
	for _, f := range findings {
		stated := strings.ToLower(strings.TrimSpace(f.Lane))
		if stated == "" || stated == lane {
			continue
		}
		hint := fmt.Sprintf("drop the lane or state %q", lane)
		if stated == securityLn {
			hint = "post security findings with `deskpost security-review`"
		}
		return kit.Refusedf("refused: `%s` posts the %s lane, but finding %s states lane %q — a reviewer speaks only for its own lane, "+
			"and the record this verb writes carries only the %[2]s lane; %[5]s", a.shape.verb, lane, f.ID, stated, hint)
	}
	return nil
}

// pullRequest reads it, and says so when the number is an issue's.
func (a *act) pullRequest() (*forge.PullRequest, error) {
	pr, err := a.forge.GetPullRequest(a.target, a.number)
	if err == nil {
		pr.Number = a.number
		return pr, nil
	}
	if hasStatus(err, 404) {
		if is, ierr := a.forge.GetIssue(a.target, a.number); ierr == nil && !is.IsPullRequest {
			return nil, kit.Refusedf("refused: #%d is an ISSUE, not a pull request — `review` and `ready` act only on PRs. "+
				"To comment on it: deskpost comment %s %[1]d --body-file F", a.number, a.repo)
		}
	}
	return nil, err
}

func (a *act) liveness() change.ClaimLiveness {
	families := claimref.ReviewFamilies(a.repo, a.number)
	f := a.forge.Forge
	if len(families) == 0 {
		return change.ClaimUnknown
	}
	if a.forge.github != nil {
		var err error
		if f, err = open(a.target); err != nil {
			return change.ClaimUnknown
		}
	}
	live := change.ClaimReleased
	for _, family := range families {
		refs, err := f.MatchingRefs(a.target, family)
		if err != nil {
			live = change.ClaimUnknown
			continue
		}
		for _, ref := range refs {
			if claimref.InFamily(family, ref) {
				return change.ClaimHeld
			}
		}
	}
	return live
}

// checkFloor judges the dispatch stamps. files, when given, are read only for a pull request without a readable one.
func (a *act) checkFloor(files func() ([]string, error)) (change.Timeline, outcome) {
	tl, err := a.forge.stamps(a.number)
	if err != nil {
		return tl, failed(err)
	}
	claim := a.liveness()
	d := change.Floor(tl, change.FloorOverridden(), claim, change.NotRiskClassed)
	if files != nil && d.Outcome == change.FloorNoticeAllow {
		paths, err := files()
		if err != nil {
			return tl, failed(err)
		}
		if change.PathRisk(a.repo, paths) != "" {
			d = change.Floor(tl, change.FloorOverridden(), claim, change.RiskClassed)
		}
	}
	if claim == change.ClaimReleased {
		d.Message += fmt.Sprintf(" No live claim matched the searched review families [%s] (exact key or --<lane> suffix). "+
			"Unconfigured historical aliases are not searched; no claim is renamed.", strings.Join(claimref.ReviewFamilies(a.repo, a.number), ", "))
	}
	switch d.Outcome {
	case change.FloorRefuse:
		return tl, refuse("%s", d.Message)
	case change.FloorOverrideAllow, change.FloorNoticeAllow:
		note(": %s", d.Message)
	}
	return tl, outcome{}
}

// changedPaths lists every path of the diff, old names too. what is the thing that a partial list would make unverifiable.
func (a *act) changedPaths(reported int, what string) (paths []string, err error) {
	files, err := a.forge.ListChangedFiles(a.target, a.number)
	if err != nil {
		return nil, err
	}
	if reported > 0 && len(files) < reported {
		return nil, kit.Unverifiablef(nil, "read %d changed files but GitHub reports %d for PR #%d — the diff could not be "+
			"read in full, so %s is unverifiable", len(files), reported, a.number, what)
	}
	return pathsOf(files), nil
}

func pathsOf(files []forge.ChangedFile) (paths []string) {
	for _, f := range files {
		paths = append(paths, f.Filename)
		if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
			paths = append(paths, f.PreviousFilename)
		}
	}
	return paths
}

// checkTrust wants an author the roster trusts, or a blessing that nothing was written after.
func (a *act) checkTrust(kind forge.Target, author forge.Account) error {
	if kit.TrustedAuthorID(author.Login, author.ID) {
		return nil
	}
	name, events := "PR", a.forge.PRTrustEvents
	if kind == forge.TargetIssue {
		name, events = "issue", a.forge.IssueTrustEvents
	}
	trust, err := events(a.target, a.number)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("cannot read trust events for %s #%d (trust gate)", name, a.number), err)
	}
	if !trust.Complete || !kit.Blessed(trust.BodyEdited, trust.Events) {
		return kit.Refusedf("refused: %s #%d author %q is not a trusted desk identity and carries no current blessing "+
			"(trust gate) — a comment from the configured blessing authority on the %[1]s admits it; edits after a blessing re-quarantine",
			name, a.number, author.Login)
	}
	return nil
}

func (a *act) writeGates(kind forge.Target, author forge.Account) outcome {
	if err := a.checkTrust(kind, author); err != nil {
		return failed(err)
	}
	if err := change.PublicRepoGate(a.forge, a.target); err != nil {
		return failedAfter(err)
	}
	return outcome{}
}

// checkNotAuthor refuses a verdict by whoever wrote the head commit.
func (a *act) checkNotAuthor(opener string) error {
	author := ""
	commit, err := a.forge.GetCommit(a.target, a.head)
	if err == nil && commit != nil {
		author = commit.AuthorLogin
	}
	if strings.TrimSpace(author) == "" {
		why := "GitHub attributes the head commit to no account — falling back to the PR author for the non-author verdict check"
		if err != nil {
			why = "could not read head-commit author for the non-author verdict check (" + err.Error() + ") — falling back to the PR author"
		}
		note(": WARNING: %s", why)
		author = opener
	}
	poster := reviewerName()
	if strings.TrimSpace(poster) == "" || strings.TrimSpace(author) == "" {
		note(": WARNING: could not determine the head author for the non-author " +
			"verdict check — proceeding, but the poster-vs-author separation could NOT be verified")
	} else if forge.SameActor(poster, author) {
		return kit.Refusedf("refused: the identity posting this verdict (%q) is the SAME actor that authored the head "+
			"commit (%q). A verdict must be posted by an identity distinct from the one that wrote the "+
			"code it certifies — that separation is the property the whole review gate rests on. On the "+
			"full-Apps path the forge's own \"an author cannot approve their own PR\" refusal is the first "+
			"layer; this is the SECOND layer, applied at verdict time in the desk tool, for a collapsed "+
			"identity path where the forge's refusal may not fire. If you meant to certify someone else's "+
			"work, post from the reviewer identity, not the implementer's.", poster, author)
	}
	return nil
}

func (a *act) post(text string, reportedFiles int) outcome {
	said := ""
	err := a.forge.PostReview(a.target, a.number, forge.ReviewInput{HeadSHA: a.head, Event: a.shape.event, Body: text,
		Report: func(note string) { said = note }})
	if err != nil {
		return failedAfter(err)
	}
	detail := "posted " + a.shape.flag + " review as " + reviewerName() + " at " + short(a.head)
	if said != "" {
		note(": NOTE: %s", said)
		detail += " (" + said + ")"
	}
	if a.shape.kind == correctness {
		held, err := a.syncHold()
		if err != nil {
			return failedAfter(err)
		}
		if held != "" {
			note(": NOTE: %s", held)
			detail += "; " + held
		}
	}
	if did, err := a.label(reportedFiles); err != nil {
		note(": WARNING: verdict-time labeling (advisory): %s", err)
	} else if did != "" {
		note(": verdict-time labels: %s", did)
	}
	return done(detail)
}
