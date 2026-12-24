package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// request is a close on a recorded finding: a duplicate, something superseded, or a finished review request.
type request struct {
	*act
	target     string
	targetKind kit.TargetKind
	mined      string
	grant      grant
	verdict    string // of the two roles on a supersession: a line and the record
	backRef    string // is posted on the target
}

func (r request) reason() string {
	if r.lane == reviewRequest {
		return completed
	}
	return notPlanned
}

func runDuplicate(args []string) error {
	c := newCall(duplicate)
	of := c.String("of", "", "the canonical item this duplicates (N | #N | !N | owner/repo#N | owner/repo!N | web URL)")
	ofKind := c.String("of-kind", "", "which kind of object --of names: issue | mr (pr is an alias of mr)")
	mined := c.String("mined", "", "one-line summary of the unique value folded into --of, or 'nothing-unique'")
	if err := c.item(args); err != nil {
		return err
	}
	if strings.TrimSpace(*of) == "" {
		return kit.Refused("refused: duplicate requires --of <M>, the canonical item")
	}
	target, kind, err := statedTarget("--of", *of, *ofKind)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*mined) == "" {
		return kit.Refused("refused: duplicate requires --mined <summary> — a one-line statement of what unique value " +
			"was folded into the canonical item, or the literal 'nothing-unique'. It is echoed into " +
			"the close comment, so the claim is on the record and falsifiable.")
	}
	g, err := authorize(c.rulings)
	if err != nil {
		return err
	}
	if !g.duplicateLane {
		return kit.Refusedf("refused: the duplicate lane is NOT the desk's to run. %s leaves it with the "+
			"two-role duplicate procedure: a strong-tier worker reviews both items and folds "+
			"the loser's unique content into the FIRST-FILED survivor, and then a REVIEWER closes the "+
			"duplicate — only after agreeing the content moved. Two roles, and neither is a batch tool.\n"+
			"  Fold the content, then have the reviewer close %s#%d.\n"+
			"  This unlocks only if %s's sign-off says %q; accepting %s as written does not widen it.",
			rulingID, c.repo, c.number, rulingID, widensDuplicate, rulingID)
	}
	return request{act: c.act(), target: target, targetKind: kind, mined: strings.TrimSpace(*mined), grant: g}.close()
}

func statedTarget(flagName, ref, kindFlag string) (string, kit.TargetKind, error) {
	ref = strings.TrimSpace(ref)
	r, err := itemref.Parse(ref)
	if err != nil {
		return "", "", err
	}
	kind, err := statedKind(flagName, r, flagName+"-kind", kindFlag)
	return ref, kind, err
}

func runReviewRequest(args []string) error {
	c := newCall(reviewRequest)
	if err := c.item(args); err != nil {
		return err
	}
	g, err := authorize(c.rulings)
	if err != nil {
		return err
	}
	return request{act: c.act(), grant: g}.close()
}

func (r request) close() error {
	it, done, err := r.readOpen(alreadyClosed)
	if err != nil || done {
		return err
	}
	target, record, err := r.verify(it)
	if err != nil {
		return r.fail(err)
	}
	r.target = shownRef(target.Ref)
	body := r.body(record)
	if r.dry {
		r.dryRun("", "%s\ttarget=%s", r.lane, r.target)
		r.say("%s", body)
		return nil
	}
	if err := r.write("", func() error { return r.comment(body) }); err != nil {
		return err
	}
	r.log(kit.ResultOK, "posted the pre-close comment")
	if r.backRef != "" {
		if err := r.allow(target.Repo, target.Number, "comment posted, cross-reference and close deferred: "); err != nil {
			return err
		}
		if err := comment(target.Repo, target.Number, target.is, r.backRef); err != nil {
			return r.fail(err, kit.ResultUnverifiable)
		}
		r.log(kit.ResultOK, fmt.Sprintf("posted the back-reference on %s#%d", target.Repo, target.Number))
	}
	if err := r.act.close(r.reason()); err != nil {
		return err
	}
	r.log(kit.ResultOK, fmt.Sprintf("closed as %s via lane %s (target %s)", r.reason(), r.lane, r.target))
	r.say("closed\t%s\t%s\ttarget=%s\treason=%s", r.shown(), r.lane, r.target, r.reason())
	return nil
}

// foundTarget is the target as named, and which kind of item the forge has there.
type foundTarget struct {
	itemref.Ref
	is kit.TargetKind
}

// verify checks what the lane asks of the item and of its target.
func (r request) verify(it item) (target foundTarget, record dispositionRead, err error) {
	if r.lane == reviewRequest {
		n, err := namedChange(r.repo, it)
		if err != nil {
			return target, record, err
		}
		r.target, r.targetKind = fmt.Sprintf("#%d", n), kit.TargetChange
	}
	if it.IsPullRequest {
		if record, err = settled(r.repo, r.number, r.target); err != nil {
			return target, record, err
		}
		if r.target == "" {
			if r.target = echo(r.repo, record.Record.Evidence); r.target == unparseable {
				return target, record, kit.Refusedf("refused: the disposition record on %s#%d names Evidence that does not parse as a whole "+
					"item reference, so it cannot stand in for a target. The value is not repeated here; "+
					"declare the target, or re-record the disposition with a reference.", r.repo, r.number)
			}
		}
	}
	if target.Ref, err = resolve(r.repo, r.target, r.targetKind); err != nil {
		return target, record, err
	}
	found, err := fetch(target.Repo, target.Number, target.Kind)
	if err != nil {
		return target, record, err
	}
	target.is = found.kind()
	switch {
	case r.lane == duplicate:
		if found.closed() && !found.IsPullRequest {
			err = kit.Refusedf("refused: the canonical item %s#%d is itself closed — folding a duplicate into a closed "+
				"issue retires both", target.Repo, target.Number)
		}
	case found.IsPullRequest:
		err = requireMerged(target.Repo, target.Number)
	case r.lane == reviewRequest:
		err = kit.Refusedf("refused: %s#%d is an issue, not a pull request — the review-request lane closes on a "+
			"MERGED PR and nothing else", target.Repo, target.Number)
	}
	return target, record, err
}

func requireMerged(slug string, n int) error {
	f, repo, err := open(slug)
	if err != nil {
		return err
	}
	pr, err := f.GetPullRequest(repo, n)
	if err != nil {
		return kit.Unverifiablef(err, "could-not-check: cannot read %s#%d as a pull request — whether it MERGED is unknown, "+
			"so it cannot stand as the target of a close", slug, n)
	}
	if !pr.Merged && pr.MergedAt == "" {
		return kit.Refusedf("refused: %s#%d is a pull request in state %q that has NOT merged. Closed-unmerged never "+
			"satisfies a supersession or review-request lane: the work it carried did not land, so "+
			"closing an issue in its favour retires a live problem in favour of nothing.", slug, n, kit.StripControl(pr.State))
	}
	return change.RequireDefaultBranchMerge(f, repo, pr)
}

var changeRef = regexp.MustCompile(`(?:https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/pull/(\d+)\b)|(?:\B#(\d+)\b)`)

// namedChange is the one other number that a review request's text names.
func namedChange(repo string, it item) (int, error) {
	var named []int
	seen := map[int]bool{}
	for _, m := range changeRef.FindAllStringSubmatch(it.Body, -1) {
		n, err := strconv.Atoi(m[1] + m[2])
		if err == nil && n > 0 && n != it.Number && !seen[n] {
			seen[n] = true
			named = append(named, n)
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return 0, kit.Refusedf("refused: %s#%d names no pull request in its body, so the review-request lane has nothing "+
			"to verify as merged. Use `deskclose superseded -R %s %d --by <ref>` and state the target.", repo, it.Number, repo, it.Number)
	}
	return 0, kit.Refusedf("refused: %s#%d names %d distinct pull requests %v — ambiguous. Choosing one would be a "+
		"guess, and a guess here closes the wrong item; state the target with "+
		"`deskclose superseded --by <ref>`.", repo, it.Number, len(named), named)
}

func (r request) body(record dispositionRead) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Closing via the **%s** lane.\n\n- Canonical target: %s\n- State reason: %s\n- Authorizing ruling: %s — %s\n",
		r.lane, kit.StripControl(r.target), r.reason(), rulingID, r.grant.url)
	if r.mined != "" {
		fmt.Fprintf(&b, "- Mined for unique value first: %s\n", kit.StripControl(r.mined))
	}
	b.WriteString(record.line(r.repo) + r.verdict)
	b.WriteString("\nThis close is the propagation of a human-authorized event, not a judgement by the " +
		"tool that performed it. If it is wrong, reopen it — nothing here is irreversible, and the " +
		"lane, the target and the authorizing artifact are all named above so the decision is auditable.\n")
	return b.String()
}
