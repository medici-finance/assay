package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A worker proposes that an item is superseded. A reviewer confirms, which closes it, or disputes, which hands it to a human.
const (
	proposedLabel  = "superseded?"
	proposalMarker = "<!-- desk-superseded-proposal v1 -->"
	verdictMarker  = "<!-- desk-superseded-verdict v1 -->"
	confirmed      = "SUPERSEDED-CONFIRMED"
	disputed       = "SUPERSEDED-DISPUTED"
)

func runSuperseded(args []string) error {
	c := newCall(superseded)
	by := c.String("by", "", "the issue or change that supersedes this item "+
		"(N | #N | !N | owner/repo#N | owner/repo!N | web URL)")
	byKind := c.String("by-kind", "", "which kind of object --by names: issue | mr (pr is an alias of mr). "+
		"Equivalent to writing it as `!N`")
	dispute := c.String("dispute", "", "reviewer role only: dispute the standing proposal for this reason — applies "+
		needsDecision+" and never closes")
	if err := c.item(args); err != nil {
		return err
	}
	if strings.TrimSpace(*by) == "" {
		return kit.Refused("refused: superseded requires --by <ref> (an issue or change). " + itemref.Forms)
	}
	target, kind, err := statedTarget("--by", *by, *byKind)
	if err != nil {
		return err
	}
	login, err := oneOfTwoRoles(c.repo)
	if err != nil {
		return err
	}
	a, reason := c.act(), strings.TrimSpace(*dispute)
	switch {
	case session.role == worker && reason != "":
		return kit.Refusedf("refused: the token in use is the %s role, and a worker only PROPOSES. Confirming and "+
			"disputing a supersession belong to the %s role — drop --dispute; the review desk answers "+
			"the proposal.", worker, reviewer)
	case session.role == worker:
		return a.propose(target, kind, login)
	case reason != "":
		return a.dispute(target, login, kit.StripControl(reason))
	}
	return a.confirm(target, kind, login, c.rulings)
}

// oneOfTwoRoles gives the login this session acts as, once worker and reviewer are two different Apps.
func oneOfTwoRoles(repo string) (string, error) {
	if _, _, err := open(repo); err != nil {
		return "", err
	}
	w, err := boundLogin(worker)
	if err != nil {
		return "", err
	}
	r, err := boundLogin(reviewer)
	if err != nil {
		return "", err
	}
	switch {
	case forge.SameActor(w, r):
		return "", kit.Refusedf("refused: the roster binds the %s and %s roles to the same App (%s). The superseded lane is "+
			"TWO-role — a proposal and its confirmation must come from different identities — and with "+
			"one App behind both roles that property cannot be enforced, so the lane refuses rather "+
			"than pretending to.", worker, reviewer, r)
	case session.role == worker:
		return w, nil
	case session.role == reviewer:
		return r, nil
	}
	return "", kit.Refusedf("refused: this session's App role is %s, which is neither the %s role (%s) nor the %s role (%s). "+
		"The superseded lane is role-keyed on the SESSION identity: a worker proposes, a reviewer "+
		"confirms or disputes, and nothing else runs it. A human closes on the forge directly.",
		kit.StripControl(session.role), worker, w, reviewer, r)
}

func (a *act) propose(target string, targetKind kit.TargetKind, login string) error {
	it, done, err := a.readOpen("already closed — nothing to propose")
	if err != nil || done {
		return err
	}
	var record dispositionRead
	if it.IsPullRequest {
		if record, err = settled(a.repo, a.number, target); err != nil {
			return a.fail(err)
		}
	}
	by, err := resolve(a.repo, target, targetKind)
	if err != nil {
		return a.fail(err, kit.ResultRefused)
	}
	found, err := fetch(by.Repo, by.Number, by.Kind)
	if err != nil {
		return a.fail(err, kit.ResultUnwritten)
	}
	if found.closed() {
		if !found.IsPullRequest {
			return a.fail(kit.Refusedf("refused: the superseding target %s#%d is a closed issue — proposing that a live item is "+
				"superseded by a retired one retires both", by.Repo, by.Number))
		}
		if err := requireMerged(by.Repo, by.Number); err != nil {
			return a.fail(err)
		}
	}
	standing, err := a.lastProposal()
	if err != nil {
		return a.fail(err, kit.ResultUnwritten)
	}
	canon := shownRef(by)
	if standing != nil && standing.target != nil && it.has(proposedLabel) && sameItem(standing.shown(), canon) {
		a.noop("a proposal for the same target already stands",
			fmt.Sprintf("proposal for %s already stands — awaiting the %s role", canon, reviewer))
		return nil
	}
	body := fmt.Sprintf("%s\nSuperseded-By: %s\nProposed-By: %s\nProposed-At: %s\n\n"+
		"**Proposal — superseded by %s.** The %s role records that this item's scope landed "+
		"through %s. This is a PROPOSAL, not a close: the item stays open, labelled `%s`, until the %s "+
		"role confirms it (`%s` — the reviewer closes) or disputes it (`%s` — `%s` is applied and the "+
		"close is a human's).\n", proposalMarker, canon, login, time.Now().UTC().Format(time.DateOnly),
		canon, worker, canon, proposedLabel, reviewer, confirmed, disputed, needsDecision)
	if line := record.line(a.repo); line != "" {
		body += "\n" + line
	}
	if a.dry {
		a.dryRun("", "propose\ttarget=%s", canon)
		a.say("%s", body)
		return nil
	}
	if err := a.write("", func() error {
		return a.addLabel(forge.LabelSpec{Name: proposedLabel, Color: "FBCA04",
			Description: "worker proposes this item is superseded; the review desk owes it a confirm or dispute"})
	}); err != nil {
		return err
	}
	if err := a.write("label applied, proposal comment deferred: ", func() error { return a.comment(body) }); err != nil {
		return err
	}
	a.log(kit.ResultOK, fmt.Sprintf("proposed superseded by %s as %s (no close)", canon, worker))
	a.say("proposed\t%s\tsuperseded-by=%s\tawaiting the %s role's confirm or dispute — this tool did not close it", a.shown(), canon, reviewer)
	return nil
}

func (a *act) confirm(target string, targetKind kit.TargetKind, login, rulings string) error {
	if _, done, err := a.readOpen(alreadyClosed); err != nil || done {
		return err
	}
	p, err := a.standing(target, login, "confirm")
	if err != nil {
		return a.fail(err)
	}
	g, err := authorize(rulings)
	if err != nil {
		return err
	}
	by, err := resolve(a.repo, p.shown(), targetKind)
	if err != nil {
		return a.fail(err, kit.ResultRefused)
	}
	author := kit.StripControl(p.author)
	return request{act: a, target: p.shown(), targetKind: by.Kind, grant: g,
		verdict: fmt.Sprintf("- Two-role verdict: **%s** — proposed by %s, confirmed by %s\n\n%s", confirmed, author, login, p.verdict(confirmed, login)),
		backRef: fmt.Sprintf("Supersedes %s#%d — %s by %s (proposed by %s). The superseded item's close comment "+
			"carries the verdict record; this note is the back-reference so the record reads in both directions.\n",
			a.repo, a.number, confirmed, login, author)}.close()
}

func (a *act) dispute(target, login, reason string) error {
	it, err := a.read()
	if err != nil {
		return err
	}
	a.kind = it.kind()
	if it.closed() {
		return a.fail(kit.Refusedf("refused: %s#%d is already closed — a dispute parks an OPEN proposal on the decision queue; "+
			"reopening a closed item is a human act on the forge, and this tool has no reopen verb", a.repo, a.number))
	}
	if on := it.pending(); len(on) > 0 {
		a.log(kit.ResultNoop, "already on the decision queue")
		if _, err := fmt.Printf("noop\t%s\talready carries %s — it is the human's\n", a.shown(), on[0]); err != nil {
			return fmt.Errorf("write dispute no-op: %w", err)
		}
		return nil
	}
	if err := refuseDecision(a.repo, it); err != nil {
		return a.fail(err)
	}
	p, err := a.standing(target, login, "dispute")
	if err != nil {
		return a.fail(err)
	}
	body := fmt.Sprintf("%sReason: %s\n\n**%s: %s**\n\n"+
		"The %s role does not agree that %s carries this item's scope. `%s` is applied: from "+
		"here the close is a human's — deskclose refuses every close on a decision-labelled item, in "+
		"every mode. The proposal by %s stands on the record above it; nothing here is irreversible.\n",
		p.verdict(disputed, login), reason, disputed, reason, reviewer, p.shown(), needsDecision, kit.StripControl(p.author))
	if a.dry {
		a.dryRun("", "dispute\ttarget=%s", p.shown())
		a.say("%s", body)
		return nil
	}
	if err := a.write("", func() error { return a.comment(body) }); err != nil {
		return err
	}
	if err := a.allow(a.repo, a.number, "dispute posted, needs-decision label deferred: "); err != nil {
		return err
	}
	if err := a.addLabel(forge.LabelSpec{Name: needsDecision}); err != nil {
		return kit.Unverifiablef(a.fail(err, kit.ResultUnverifiable), "could-not-check: the dispute was posted on %s#%d but the %q label did not apply — the item "+
			"is NOT yet human-only-close. Provision the label in the repo and re-run; the re-run is a "+
			"no-op on the comment.", a.repo, a.number, needsDecision)
	}
	a.log(kit.ResultOK, fmt.Sprintf("disputed the supersession by %s; %s applied (no close)", p.shown(), needsDecision))
	a.say("disputed\t%s\tsuperseded-by=%s\t%s applied — human-only close from here", a.shown(), p.shown(), needsDecision)
	return nil
}

// proposal is what the worker wrote on the item. target is nil when its text is no whole reference.
type proposal struct {
	target *itemref.Ref
	author string
}

func (p *proposal) shown() string {
	if p.target == nil {
		return unparseable
	}
	return shownRef(*p.target)
}

func (p *proposal) verdict(verdict, by string) string {
	return fmt.Sprintf("%s\nSuperseded-Verdict: %s\nSuperseded-By: %s\nProposed-By: %s\nVerdict-By: %s\n",
		verdictMarker, verdict, p.shown(), kit.StripControl(p.author), by)
}

// lastProposal is the newest visible proposal by the worker's pinned account, or nil.
func (a *act) lastProposal() (last *proposal, err error) {
	bot, bound := kit.EffectiveConfig().RoleBotIdentity(worker)
	if !bound || bot.ID <= 0 {
		return nil, kit.Unverifiable("could-not-check: superseded requires a worker login and numeric account ID in the roster", nil)
	}
	f, repo, err := open(a.repo)
	if err != nil {
		return nil, err
	}
	comments, err := f.ListCommentsTyped(repo, a.number, a.kind)
	if err != nil {
		return nil, kit.Unverifiablef(err, "could-not-check: cannot read the comment thread on %s#%d — whether a proposal stands is "+
			"unknown, so nothing is confirmed, disputed or re-proposed", a.repo, a.number)
	}
	for _, c := range comments {
		if c.Minimized || c.Author.ID != bot.ID || !forge.SameActor(c.Author.Login, bot.PrimaryLogin()) {
			continue
		}
		by := proposedTarget(c.Body)
		if by == "" {
			continue
		}
		last = &proposal{author: strings.TrimSpace(c.Author.Login)}
		if r, err := itemref.Parse(by); err == nil {
			if r.Repo == "" {
				r.Repo = a.repo
			}
			last.target = &r
		}
	}
	return last, nil
}

var proposalField = regexp.MustCompile(`(?i)^\s*(Superseded-By|Proposed-By|Proposed-At)\s*:\s*(.*)$`)

// proposedTarget reads the record that follows the marker, outside code fences.
func proposedTarget(body string) (target string) {
	fenced, inside := false, false
	for _, l := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		switch m := proposalField.FindStringSubmatch(l); {
		case strings.HasPrefix(strings.TrimSpace(l), "```"):
			fenced = !fenced
		case fenced:
		case strings.Contains(l, proposalMarker):
			inside = true
		case !inside || strings.TrimSpace(l) == "":
		case m == nil:
			return target
		case strings.EqualFold(m[1], "superseded-by"):
			target = strings.TrimSpace(m[2])
		}
	}
	return target
}

// standing is the proposal that login may answer, once the caller names the same target.
func (a *act) standing(target, login, half string) (*proposal, error) {
	p, err := a.lastProposal()
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, kit.Refusedf("refused: %s#%d carries no standing proposal (no visible %s comment from the pinned worker), so there is nothing to %s. "+
			"A %s answers a %s's proposal; it does not originate the supersession — the two-role "+
			"property is the point of the lane. Have the worker run `deskclose %s -R %s %d --by <ref>` first.",
			a.repo, a.number, proposalMarker, half, reviewer, worker, superseded, a.repo, a.number)
	}
	if forge.SameActor(p.author, login) {
		return nil, kit.Refusedf("refused: the standing proposal on %s#%d was posted by %s — the same identity now asking to %s "+
			"it. A proposal and its verdict must come from different actors; one identity doing both "+
			"is the single-actor close this lane exists to prevent.", a.repo, a.number, kit.StripControl(p.author), half)
	}
	if p.target == nil {
		return nil, kit.Refusedf("refused: the standing proposal on %s#%d names a superseding item that does not parse as a whole "+
			"item reference (want N, #N, owner/repo#N, or the object's web URL, and nothing else). The value "+
			"is not repeated here; re-propose against the right target, or dispute the proposal.", a.repo, a.number)
	}
	recorded, declared := plainRef(a.repo, p.shown()), plainRef(a.repo, target)
	switch {
	case recorded == "":
		return nil, kit.Refusedf("refused: the standing proposal on %s#%d names a superseding item that does not resolve to a "+
			"repository. The value is not repeated here; re-propose against the right target, or dispute "+
			"the proposal.", a.repo, a.number)
	case declared == "":
		return nil, kit.Refused("refused: the declared target does not parse as a whole item reference (want N, #N, " +
			"owner/repo#N, or the object's web URL, and nothing else); the value is not repeated here")
	case !strings.EqualFold(recorded, declared):
		return nil, kit.Refusedf("refused: the standing proposal on %s#%d names %s as the superseding item (recorded form: %s), "+
			"but this %s declares %s (expected form: %s). The record and the caller disagree about what "+
			"settled it; deskclose does not pick a winner — re-propose against the right target, or dispute "+
			"the proposal as it stands.", a.repo, a.number, p.shown(), recorded, half, kit.StripControl(target), kit.StripControl(declared))
	}
	return p, nil
}

// plainRef spells a reference as owner/repo#N, whatever its kind, or is empty.
func plainRef(repo, ref string) string {
	r, err := itemref.Parse(ref)
	if err != nil {
		return ""
	}
	if r.Repo == "" {
		r.Repo = repo
	}
	return fmt.Sprintf("%s#%d", r.Repo, r.Number)
}
