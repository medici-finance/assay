package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const abandoned = "abandoned"

// runSelfWithdraw closes a draft for the App that opened it.
func runSelfWithdraw(args []string) error {
	c := newCall(selfWithdraw)
	because := c.String("because", "", "why the author withdraws its own draft: "+
		superseded+" (requires --by) | "+abandoned+" (refuses --by)")
	by := c.String("by", "", "with --because "+superseded+": the item that replaces this draft "+
		"(N | #N | !N | owner/repo#N | owner/repo!N | web URL) — recorded in the close comment, not verified")
	if err := c.item(args); err != nil {
		return err
	}
	why, target := strings.TrimSpace(*because), strings.TrimSpace(*by)
	switch {
	case c.kind == kit.TargetIssue:
		return kit.Refusedf("refused: %s acts on a pull request / merge request of your own authorship, and the item was "+
			"stated as an issue (--kind issue). An issue is not this lane's business; state the change "+
			"(`!N` or --kind mr) or omit the kind.", selfWithdraw)
	case why == "":
		return kit.Refusedf("refused: %s requires --because {%s|%s}", selfWithdraw, superseded, abandoned)
	case why != superseded && why != abandoned:
		return kit.Refusedf("refused: %s --because %q is not a withdrawal reason this lane records; the set is CLOSED: %s | %s",
			selfWithdraw, kit.StripControl(why), superseded, abandoned)
	case why == superseded && target == "":
		return kit.Refusedf("refused: %s --because %s requires --by <ref>, the item that replaces this draft. It is "+
			"recorded, not verified: the author's own statement about its own proposal.", selfWithdraw, superseded)
	case why == abandoned && target != "":
		return kit.Refusedf("refused: %s --because %s takes no --by — an abandoned draft is replaced by nothing; if "+
			"something replaces it, say --because %s.", selfWithdraw, abandoned, superseded)
	}
	if target != "" {
		r, err := resolve(c.repo, target, "")
		if err != nil {
			return err
		}
		target = r.String()
	}
	c.kind = kit.TargetChange
	return c.act().withdraw(why, target)
}

func (a *act) withdraw(why, by string) error {
	f, repo, err := open(a.repo)
	if err != nil {
		return a.fail(err, kit.ResultUnwritten)
	}
	pr, err := f.GetPullRequest(repo, a.number)
	if err != nil {
		return a.fail(kit.Unverifiablef(err, "could-not-check: cannot read %s#%d as a pull request — %s acts only on a change of the "+
			"caller's own authorship, and an issue number, or a change whose draft flag, author and "+
			"labels could not be read, is not one", a.repo, a.number, selfWithdraw), kit.ResultUnwritten)
	}
	a.title = pr.Title
	if strings.EqualFold(pr.State, "closed") || pr.Merged {
		a.noop(alreadyClosed, "already closed")
		return nil
	}
	if err := refuseDecision(a.repo, item{&forge.Issue{Number: pr.Number, Labels: pr.Labels}}); err != nil {
		return a.fail(err)
	}
	if !pr.Draft {
		return a.fail(kit.Refusedf("refused: %s#%d is not a draft. %s closes a DRAFT of your own authorship; a PR out for review "+
			"is not this lane's business — it has reviewers whose findings decide its fate, and the "+
			"lanes that retire it (superseded, review-request) run on a recorded finding under R-1.", a.repo, a.number, selfWithdraw))
	}
	login, err := a.ownDraft(pr)
	if err != nil {
		return a.fail(err)
	}
	receipt := fmt.Sprintf("%s\tbecause=%s\tby=%s", selfWithdraw, why, by)
	replaced := ""
	if by != "" {
		replaced = "- Replaced by: " + by + " (recorded as the author's own statement; not verified merged)\n"
	}
	body := fmt.Sprintf("Closing via the **%s** lane.\n\n- Because: %s\n%s"+
		"- Withdrawn by: %s (the draft's own author, pinned by login and numeric id)\n"+
		"- State reason: %s (carried here; a change records no state reason on either forge)\n"+
		"\nNo ruling artifact is cited — this is the item's own author withdrawing its own proposal, "+
		"the same authority a human already has over their own pull request. Nothing here is "+
		"irreversible: reopen it if the withdrawal is wrong.\n", selfWithdraw, why, replaced, login, notPlanned)
	if a.dry {
		a.dryRun("", "%s", receipt)
		a.say("%s", body)
		return nil
	}
	if err := a.write("", func() error { return a.comment(body) }); err != nil {
		return err
	}
	a.log(kit.ResultOK, "posted the withdrawal comment")
	if err := a.close(notPlanned); err != nil {
		return err
	}
	a.log(kit.ResultOK, fmt.Sprintf("closed via lane %s (because %s, by %s) as %s", selfWithdraw, why, by, login))
	a.say("closed\t%s\t%s", a.shown(), receipt)
	return nil
}

// ownDraft gives the login of this session's App once it is the change's author by login and by id.
func (a *act) ownDraft(pr *forge.PullRequest) (string, error) {
	role := kit.StripControl(session.role)
	login, ok := kit.RoleAppLogin(session.role)
	if !ok {
		return "", kit.Unverifiablef(nil, "could-not-check: this session's App role %q is not bound to an App in the roster, so the "+
			"acting identity is unknown and no authorship can be established", role)
	}
	bot, ok := kit.EffectiveConfig().RoleBotIdentity(session.role)
	shownLogin, author := kit.StripControl(login), kit.StripControl(pr.Author.Login)
	if !ok || bot.ID == 0 {
		return "", kit.Unverifiablef(nil, "could-not-check: the roster binds role %q to %s but pins no numeric bot id for it — the "+
			"authorship pin is login AND id, and a login-only match is exactly the same-named-account "+
			"spoof the id exists to refuse; pin the id (`role=<slug>:<id>`) before this lane can run", role, shownLogin)
	}
	if !forge.SameActor(pr.Author.Login, login) {
		return "", kit.Refusedf("refused: %s#%d was authored by %s, and this session acts as the %s role (%s). %s withdraws "+
			"the acting App's OWN draft and nobody else's — a different author's item is not this "+
			"lane's business, whatever its state.", a.repo, a.number, author, role, shownLogin, selfWithdraw)
	}
	if pr.Author.ID != bot.ID {
		return "", kit.Refusedf("refused: %s#%d's author login %s matches the %s role's rendered login, but its numeric id %d is "+
			"not the roster-pinned bot id %d. The authorship pin is login AND id: a login match alone is "+
			"the same-named-account shape the id exists to refuse, so this is not the acting App's own draft.",
			a.repo, a.number, author, role, pr.Author.ID, bot.ID)
	}
	return shownLogin, nil
}

// runRefire reopens and closes a verify-gate card, so that its close event fires again.
func runRefire(args []string) error {
	c := newCall(refire)
	reason := c.String("reason", "", "why THIS re-fire cycle runs — mandatory free text, echoed into the "+
		"comment so the trail states it without the reader inferring it")
	if err := c.item(args); err != nil {
		return err
	}
	if c.kind == kit.TargetChange {
		return kit.Refusedf("refused: %s acts on an ISSUE carrying the %q label, and the item was stated as a change "+
			"(`!N` / --kind mr). A change is not a verify-gate card; state the issue (--kind issue) or "+
			"omit the kind.", refire, kit.VerifyGateLabel)
	}
	why := strings.TrimSpace(*reason)
	if why == "" {
		return kit.Refusedf("refused: %s requires --reason <text> — the audit trail states why this cycle ran; it is not "+
			"inferred from context", refire)
	}
	return c.act().refire(kit.StripControl(why))
}

func (a *act) refire(why string) error {
	login, err := a.asVerifier()
	if err != nil {
		return a.fail(err)
	}
	it, err := a.read()
	if err != nil {
		return err
	}
	if it.IsPullRequest {
		return a.fail(kit.Refusedf("refused: %s#%d is a pull request, not an issue — a verify-gate card is an issue, and %s "+
			"reopens nothing else", a.repo, a.number, refire))
	}
	a.kind = kit.TargetIssue
	if !it.closed() {
		a.noop("already open — nothing to re-fire; idempotent no-op", "already open")
		return nil
	}
	if err := refuseDecision(a.repo, it); err != nil {
		return a.fail(err)
	}
	if !it.has(kit.VerifyGateLabel) {
		return a.fail(kit.Refusedf("refused: %s#%d does not carry the %q label. %s is not a general reopen tool; it acts only on "+
			"issues already carrying %s.", a.repo, a.number, kit.VerifyGateLabel, refire, kit.VerifyGateLabel))
	}
	body := fmt.Sprintf("**%s** cycle on %s#%d, by %s.\n\n- Reopened — reason: %s\n- Re-closed — reason: %s\n"+
		"\nThis reopen+close is a verify-gate re-fire cycle, not the human sign-off — only an "+
		"allowlisted human's own close advances this brief to done; a bot's close of a verify-gate issue "+
		"is unconditionally reopened by verify-gate-close.yml.\n", refire, a.repo, a.number, login, why, why)
	if a.dry {
		a.dryRun("", "%s\treason=%s", refire, why)
		a.say("%s", body)
		return nil
	}
	for _, step := range []struct {
		deferred, done string
		do             func() error
	}{
		{"", "reopened for the re-fire cycle", a.reopen},
		{"reopened, comment and re-close deferred: ", "posted the re-fire comment", func() error { return a.comment(body) }},
		{"reopened and commented, re-close deferred: ", fmt.Sprintf("re-closed via lane %s as %s (reason: %s)", refire, login, why),
			func() error { return a.requestClose("") }},
	} {
		if err := a.write(step.deferred, step.do); err != nil {
			return err
		}
		a.log(kit.ResultOK, step.done)
	}
	a.say("refired\t%s\t%s\treason=%s", a.shown(), refire, why)
	return nil
}

func (a *act) reopen() error {
	f, repo, err := open(a.repo)
	if err != nil {
		return err
	}
	if err := f.ReopenIssue(repo, a.number); err != nil {
		return kit.Unverifiablef(err, "could-not-check: reopening %s#%d did not confirm", a.repo, a.number)
	}
	return nil
}

func (a *act) asVerifier() (string, error) {
	if _, _, err := open(a.repo); err != nil {
		return "", err
	}
	login, err := boundLogin(verifier)
	if err != nil {
		return "", err
	}
	if session.role != verifier {
		return "", kit.Refusedf("refused: this session's App role is %q, not the %s role (%s). %s is keyed on the verifier "+
			"session identity alone — a worker or reviewer session is refused by name, and no flag "+
			"claims the role. Run it from the verify-desk window.", kit.StripControl(session.role), verifier, login, refire)
	}
	return login, nil
}

func boundLogin(role string) (string, error) {
	login, ok := kit.RoleAppLogin(role)
	if !ok {
		return "", kit.Unverifiable("could-not-check: "+kit.RequireRole(role).Error(), nil)
	}
	return kit.StripControl(login), nil
}
