package main

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// superseded.go — the TWO-ROLE superseded lane.
//
// THE DEFECT. `deskdisposition set --verdict SUPERSEDED` records a worker's finding that
// a PR's scope landed through another PR, and `deskclose superseded` executed it. Both
// halves ran under whatever token the caller held, so ONE identity — the worker that
// authored the PR — could record the finding and close its own PR on it in one sitting.
// The one time it happened it was the right call (a 3-file PR closed in favour of a
// 41-file PR for the same brief), and it was unreviewed BY DESIGN: nothing in the tool
// forced a second pair of eyes onto "the other PR really does carry my scope".
//
// THE SHAPE OF THE FIX is the one the duplicate lane already has (see cmdDuplicate's
// refusal): two roles, and neither may do the other's half.
//
//	worker    PROPOSES  — label `superseded?` + a marker comment naming the target.
//	                      Closes nothing. Cannot confirm, cannot dispute.
//	reviewer  CONFIRMS  — reads the standing proposal, requires it was made by a
//	                      DIFFERENT actor, requires the target MERGED, posts the verdict
//	                      on the PR, a back-reference on the target, and closes.
//	reviewer  DISPUTES  — posts the verdict with the reason and applies `needs-decision`,
//	                      which the decision-label gate (refuseDecisionItem) then refuses
//	                      to close in every mode. From there the close is a human's.
//
// THE ROLE COMES FROM THE SESSION, NEVER FROM A FLAG. Since the write-verbs-C migration
// deskclose mints the session-role App token, so the acting role is the DESK_LOOP-selected role
// (mintedRole), and the login is that role's roster binding (RoleAppLogin) — an identity-layer
// answer, not a `viewer{login}` forge round-trip. A flag saying "--as reviewer" would be a claim;
// the session's minted role is a fact. A session role that is neither worker nor reviewer is
// refused, an unresolvable role is could-not-check, and a roster that binds both roles to one App
// is refused outright — with one App the two-role property is vacuous and the lane must say so
// rather than enforce nothing.
//
// The manifest lane is deliberately NOT role-keyed: a manifest row is authorized by a
// human whose comment carries the row set's digest (authorizeManifest), and that
// authorization is stronger than a reviewer's confirmation, not weaker.

// The two roster roles this lane keys on. The logins behind them are read from the
// roster at run time; neither is a literal anywhere in this package.
const (
	roleWorker   = "worker"
	roleReviewer = "reviewer"
)

// labelProposed is the index a queue reader and the orphan sweep filter on: "a worker
// has proposed this item is superseded; the review desk owes it a verdict".
const labelProposed = "superseded?"

// labelNeedsDecision is the label a dispute applies. It is the FIRST decision label the
// close gate refuses (decisionLabels), and TestDisputeLabelIsCloseRefused pins that the
// two agree — the dispute's whole effect is that every later close is refused.
const labelNeedsDecision = "needs-decision"

// labelDecisionNeeded is the older spelling of the pending-decision label. Adopters still
// carry it, so every read of "is this issue waiting on a human decision" goes through
// pendingDecisionLabels / hasPendingDecision, never a comparison with one spelling.
const labelDecisionNeeded = "decision-needed"

// pendingDecisionLabels are the labels that mean "a human decision is still owed". A
// human-decided close removes every one of them; a requeue under any of them opens a round.
var pendingDecisionLabels = []string{labelNeedsDecision, labelDecisionNeeded}

// The proposal and verdict envelopes. HTML comments so they render invisibly; versioned
// so a schema change is detectable rather than silently mis-parsed. Field lines are
// plain `Key: value` inside the envelope, tolerant of prose underneath (the same
// discipline as the deskdisposition marker, and for the same reasons).
const (
	proposalMarker   = "<!-- desk-superseded-proposal v1 -->"
	verdictMarker    = "<!-- desk-superseded-verdict v1 -->"
	verdictConfirmed = "SUPERSEDED-CONFIRMED"
	verdictDisputed  = "SUPERSEDED-DISPUTED"
)

// nowFunc is the clock seam; tests pin it so the recorded date is deterministic.
var nowFunc = time.Now

// ---------------------------------------------------------------- who is calling

// caller is the resolved identity of the token in use.
type caller struct {
	login string // as the forge reports it, e.g. "<slug>[bot]"
	role  string // roleWorker or roleReviewer
}

// resolveCaller reads the token's own identity from the forge and maps it to a role.
//
// Three answers, and they are different:
//
//	the read failed / returned no login  → Unverifiable (6). A role that could not be
//	                                       read is not a role; the lane does nothing.
//	the login is bound to neither role   → Refused (5). Not this lane's caller.
//	the login is the worker / reviewer   → that role.
//
// The roster must bind BOTH roles, to DIFFERENT Apps, before any answer is given: an
// unbound role turns the comparison into `login == ""` (the shape RoleAppLogin's ok
// return exists to forbid), and a roster that binds both roles to one App cannot host a
// two-role lane at all.
func resolveCaller(repo string) (caller, error) {
	// The ROLE comes from the SESSION (DESK_LOOP → mintedRole), never from a viewer read: since
	// the write-verbs-C migration deskclose mints the session-role App token, so the acting
	// identity is known from the mint, not from a `viewer{login}` forge round-trip. Building the
	// forge triggers the mint (setting mintedRole) and fails closed if the role cannot be
	// resolved or the token cannot be minted.
	if _, _, ferr := forgeForFn(repo); ferr != nil {
		return caller{}, ferr
	}

	worker, wok := deskkit.RoleAppLogin(roleWorker)
	reviewer, rok := deskkit.RoleAppLogin(roleReviewer)
	if !wok {
		return caller{}, deskkit.Unverifiable("could-not-check: "+deskkit.RequireRole(roleWorker).Error(), nil)
	}
	if !rok {
		return caller{}, deskkit.Unverifiable("could-not-check: "+deskkit.RequireRole(roleReviewer).Error(), nil)
	}
	if deskkit.SameActor(worker, reviewer) {
		return caller{}, deskkit.Refused(fmt.Sprintf(
			"refused: the roster binds the %s and %s roles to the same App (%s). The superseded lane is "+
				"TWO-role — a proposal and its confirmation must come from different identities — and with "+
				"one App behind both roles that property cannot be enforced, so the lane refuses rather "+
				"than pretending to.", roleWorker, roleReviewer, deskkit.StripControl(reviewer)))
	}
	switch mintedRole {
	case roleReviewer:
		return caller{login: reviewer, role: roleReviewer}, nil
	case roleWorker:
		return caller{login: worker, role: roleWorker}, nil
	default:
		return caller{}, deskkit.Refused(fmt.Sprintf(
			"refused: this session's App role is %s, which is neither the %s role (%s) nor the %s role (%s). "+
				"The superseded lane is role-keyed on the SESSION identity: a worker proposes, a reviewer "+
				"confirms or disputes, and nothing else runs it. A human closes on the forge directly.",
			deskkit.StripControl(mintedRole), roleWorker, deskkit.StripControl(worker),
			roleReviewer, deskkit.StripControl(reviewer)))
	}
}

// ---------------------------------------------------------------- the proposal record

// proposal is the standing record a worker leaves on the item.
//
// Author is the FORGE-ATTESTED comment author, read from the thread — never the
// self-reported Proposed-By line. The same-actor check that keeps one identity from
// proposing and confirming has to rest on something the proposer cannot write.
//
// Target is the PARSED Superseded-By value (parseRef), never the text it was read from:
// the record holds no raw copy, so no receipt, dry-run line, audit detail or comment can
// echo one. A marker whose value does not parse whole still STANDS (Parsed false) — the
// last marker wins, and a malformed latest proposal must be refused as itself rather than
// let an earlier proposal stand in for it.
type proposal struct {
	Target deskkit.ItemRef
	Parsed bool
	At     string
	Author string
}

// target renders the proposal's target for output: the canonical repository-qualified
// form (findProposal has already defaulted a repo-less reference to the item's repo), or a
// fixed placeholder when the marker's value did not parse — the value itself is not kept.
func (p proposal) target() string {
	if !p.Parsed {
		return unparseableRef
	}
	return itemRef(p.Target.Repo, p.Target.Number, p.Target.Kind)
}

// readThread fetches every comment on the item through the resolved forge (ListCommentsTyped, which
// paginates to exhaustion internally). A read failure is could-not-check — a proposal that could
// not be read is not an absent one.
func readThread(repo string, n int, kind deskkit.TargetKind) ([]deskkit.Comment, error) {
	fg, fr, ferr := forgeForFn(repo)
	if ferr != nil {
		return nil, ferr
	}
	// ListCommentsTyped, never the untyped read: the untyped one reads a CHANGE's thread on
	// both backends, so an ISSUE's proposal thread comes back empty (GitHub) or as another
	// object's notes (GitLab) — and an empty thread reads as "no proposal stands", which is
	// an unread precondition presented as a satisfied one.
	comments, err := taken[[]deskkit.Comment](fg, fr, askedFor{repo: repo, op: opThread, n: n, kind: kind})
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: cannot read the comment thread on %s#%d — whether a proposal stands is "+
				"unknown, so nothing is confirmed, disputed or re-proposed", repo, n), err)
	}
	return comments, nil
}

var proposalFieldRe = regexp.MustCompile(`(?i)^\s*(Superseded-By|Proposed-By|Proposed-At)\s*:\s*(.*)$`)

// parseProposalMarker extracts a proposal from one comment body. ok is false when the
// body carries no envelope or names no target. Lines inside a fenced code block are
// skipped, so a documentation example quoting the schema never reads as a live proposal
// on the PR that adds it.
func parseProposalMarker(body string) (proposal, bool) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	fenced, inRecord := false, false
	var p proposal
	named := false
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if strings.Contains(ln, proposalMarker) {
			inRecord = true
			continue
		}
		if !inRecord {
			continue
		}
		m := proposalFieldRe.FindStringSubmatch(ln)
		if m == nil {
			if strings.TrimSpace(ln) == "" {
				continue
			}
			break
		}
		switch strings.ToLower(m[1]) {
		case "superseded-by":
			raw := strings.TrimSpace(m[2])
			named = raw != ""
			p.Target, p.Parsed = parseRef(raw)
			if !p.Parsed {
				p.Target = deskkit.ItemRef{}
			}
		case "proposed-at":
			p.At = strings.TrimSpace(m[2])
		}
	}
	if !named {
		return proposal{}, false
	}
	return p, true
}

// findProposal selects the last visible worker proposal. A later eligible
// marker with an invalid target still supersedes an earlier valid one.
func findProposal(repo string, n int, kind deskkit.TargetKind) (proposal, bool, error) {
	worker, bound := deskkit.EffectiveConfig().RoleBotIdentity(roleWorker)
	if !bound || worker.ID <= 0 {
		return proposal{}, false, deskkit.Unverifiable(
			"could-not-check: superseded requires a worker login and numeric account ID in the roster", nil)
	}
	thread, err := readThread(repo, n, kind)
	if err != nil {
		return proposal{}, false, err
	}
	var found proposal
	ok := false
	for _, c := range thread {
		if c.Minimized || c.Author.ID != worker.ID || !deskkit.SameActor(c.Author.Login, worker.PrimaryLogin()) {
			continue
		}
		if p, isP := parseProposalMarker(c.Body); isP {
			p.Author = strings.TrimSpace(c.Author.Login)
			if p.Parsed && p.Target.Repo == "" {
				p.Target.Repo = repo
			}
			found, ok = p, true
		}
	}
	return found, ok, nil
}

func itemHasLabel(it item, want string) bool {
	for _, have := range it.labelNames() {
		if strings.EqualFold(strings.TrimSpace(have), want) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- the lane

// runSupersededLane is the item verb's entry: resolve the caller, then run that role's
// half. There is no path from a worker token to a close and no path from a reviewer
// token to a proposal; the role selects the half and the flags cannot override it.
func runSupersededLane(c common, n int, target string, targetKind deskkit.TargetKind, dispute string, out io.Writer) error {
	who, err := resolveCaller(c.repo)
	if err != nil {
		return err
	}
	if who.role == roleWorker {
		if strings.TrimSpace(dispute) != "" {
			return deskkit.Refused(fmt.Sprintf(
				"refused: the token in use is the %s role, and a worker only PROPOSES. Confirming and "+
					"disputing a supersession belong to the %s role — drop --dispute; the review desk answers "+
					"the proposal.", roleWorker, roleReviewer))
		}
		return propose(c, n, target, targetKind, who, out)
	}
	if strings.TrimSpace(dispute) != "" {
		return disputeProposal(c, n, target, targetKind, dispute, who, out)
	}
	return confirm(c, n, target, targetKind, who, out)
}

// propose is the worker's half. It writes the label and the marker comment and STOPS.
//
// Preconditions, in order: the item is readable and open; it is not on the decision
// queue; a PR target already carries its disposition record naming this target (the
// finding comes first — this tool executes findings, it does not make them); the
// superseding target exists, is in an allowed repo, and is not dead (a closed-unmerged
// PR or a closed issue). A standing proposal for the same target is an idempotent
// no-op, so a worker pass may re-run it freely.
func propose(c common, n int, target string, targetKind deskkit.TargetKind, who caller, out io.Writer) error {
	a := &auditCtx{verb: modeSuperseded, repo: c.repo, number: n}

	// The item and the target do not need each other (ahead.go).
	ask(c.repo, askedFor{op: opItem, n: n, kind: c.kind})
	if tr, terr := resolveRef(c.repo, target, targetKind); terr == nil {
		askMergedTarget(tr)
	}

	it, err := fetchItem(c.repo, n, c.kind)
	if err != nil {
		a.log(deskkit.ResultUnwritten, err.Error())
		return err
	}
	a.title = it.Title
	if it.closed() {
		a.log(deskkit.ResultNoop, "already closed — nothing to propose")
		fmt.Fprintf(out, "noop\t%s\talready closed\n", itemRef(c.repo, n, labelTargetOf(it)))
		return nil
	}
	if err := refuseDecisionItem(c.repo, it); err != nil {
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}

	var disp dispositionRead
	if it.isPR() {
		d, derr := requireTerminalDisposition(c.repo, n, target)
		if derr != nil {
			a.log(resultFor(derr), derr.Error())
			return derr
		}
		disp = d
	}

	tr, err := resolveRef(c.repo, target, targetKind)
	if err != nil {
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}
	// From here the target is named only in its canonical form, rendered from the parse:
	// it is what the marker records and what every receipt below echoes.
	canon := tr.String()
	tItem, err := fetchItem(tr.repo, tr.number, tr.kind)
	if err != nil {
		a.log(deskkit.ResultUnwritten, err.Error())
		return err
	}
	if tItem.isPR() {
		if tItem.closed() {
			// Closed AND merged is the strongest evidence there is; closed-unmerged is
			// work that never landed and can supersede nothing.
			if merr := requireMergedPR(tr.repo, tr.number); merr != nil {
				a.log(resultFor(merr), merr.Error())
				return merr
			}
		}
	} else if tItem.closed() {
		err := deskkit.Refused(fmt.Sprintf(
			"refused: the superseding target %s#%d is a closed issue — proposing that a live item is "+
				"superseded by a retired one retires both", tr.repo, tr.number))
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}

	existing, found, err := findProposal(c.repo, n, labelTargetOf(it))
	if err != nil {
		a.log(deskkit.ResultUnwritten, err.Error())
		return err
	}
	if found && existing.Parsed && itemHasLabel(it, labelProposed) && refsAgree(existing.target(), canon) {
		a.log(deskkit.ResultNoop, "a proposal for the same target already stands")
		fmt.Fprintf(out, "noop\t%s\tproposal for %s already stands — awaiting the %s role\n",
			itemRef(c.repo, n, labelTargetOf(it)), canon, roleReviewer)
		return nil
	}

	body := proposalBody(c.repo, canon, who, disp)
	if c.dryRun {
		a.log(deskkit.ResultDryRun, "dry-run: verified, wrote nothing")
		fmt.Fprintf(out, "dry-run\t%s\tpropose\ttarget=%s\n", itemRef(c.repo, n, labelTargetOf(it)), canon)
		fmt.Fprintln(out, body)
		return nil
	}

	// LABEL FIRST, comment second — the label is the index a sweep filters on; a
	// partial failure must leave the item indexed-but-unevidenced (visible, and a
	// re-run repairs it) rather than evidenced-but-invisible.
	if err := allowWrite(c.repo, n); err != nil {
		a.log(deskkit.ResultRateLimited, err.Error())
		return err
	}
	if err := addLabel(c.repo, n, it, deskkit.LabelSpec{
		Name:        labelProposed,
		Color:       "FBCA04",
		Description: "worker proposes this item is superseded; the review desk owes it a confirm or dispute",
	}); err != nil {
		a.log(deskkit.ResultUnverifiable, err.Error())
		return err
	}
	if err := allowWrite(c.repo, n); err != nil {
		a.log(deskkit.ResultRateLimited, "label applied, proposal comment deferred: "+err.Error())
		return err
	}
	if err := postComment(c.repo, n, labelTargetOf(it), body); err != nil {
		a.log(deskkit.ResultUnverifiable, err.Error())
		return err
	}
	a.log(deskkit.ResultOK, fmt.Sprintf("proposed superseded by %s as %s (no close)", canon, who.role))
	fmt.Fprintf(out, "proposed\t%s\tsuperseded-by=%s\tawaiting the %s role's confirm or dispute — this tool did not close it\n",
		itemRef(c.repo, n, labelTargetOf(it)), canon, roleReviewer)
	return nil
}

// confirm is the reviewer's half. It requires a standing proposal by a DIFFERENT actor
// that names the SAME target the caller declares, then runs the ordinary close — ruling
// gate, disposition record, merged target, comment, close — with two additions: the
// verdict block in the close comment, and a back-reference posted on the target BEFORE
// the close so the record is bidirectional even if the close itself fails.
func confirm(c common, n int, target string, targetKind deskkit.TargetKind, who caller, out io.Writer) error {
	a := &auditCtx{verb: modeSuperseded, repo: c.repo, number: n}

	// The item, the ruling and the target do not need each other (ahead.go). applyClose reads the
	// item once more, live, before its first write.
	ask(c.repo, askedFor{op: opItem, n: n, kind: c.kind})
	askRuling(c.rulings)
	if tr, terr := resolveRef(c.repo, target, targetKind); terr == nil {
		askMergedTarget(tr)
	}

	it, err := fetchItem(c.repo, n, c.kind)
	if err != nil {
		a.log(deskkit.ResultUnwritten, err.Error())
		return err
	}
	a.title = it.Title
	if it.closed() {
		a.log(deskkit.ResultNoop, "already closed — idempotent no-op")
		fmt.Fprintf(out, "noop\t%s\talready closed\n", itemRef(c.repo, n, labelTargetOf(it)))
		return nil
	}
	if err := refuseDecisionItem(c.repo, it); err != nil {
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}
	p, err := standingProposal(c.repo, n, labelTargetOf(it), target, who, "confirm")
	if err != nil {
		a.log(resultFor(err), err.Error())
		return err
	}
	g, err := gateFor(&c)
	if err != nil {
		return err
	}
	// Resolve and record against the PROPOSAL's target, not the caller's raw --by
	// string: standingProposal has already proven the two agree once normalized, and
	// the marker's form is always fully qualified (`owner/repo#N`), so it resolves
	// cleanly even when the caller's own spelling was a bare number.
	tr, err := resolveRef(c.repo, p.target(), targetKind)
	if err != nil {
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}
	return applyClose(closeReq{
		repo: c.repo, number: n, mode: modeSuperseded, kind: labelTargetOf(it),
		target: p.target(), targetKind: tr.kind, dryRun: c.dryRun, g: g,
		verdict:  &supersedeVerdict{kind: verdictConfirmed, proposal: p, by: who.login},
		crossRef: &crossRef{repo: tr.repo, number: tr.number, body: crossRefBody(c.repo, n, p, who)},
	}, out)
}

// disputeProposal is the reviewer's other half. It posts the verdict with the reason,
// then applies `needs-decision` — after which refuseDecisionItem refuses every close in
// every mode, including a manifest row. The item is the human's from here; this tool
// has no verb that takes it back.
func disputeProposal(c common, n int, target string, targetKind deskkit.TargetKind, reason string, who caller, out io.Writer) error {
	a := &auditCtx{verb: modeSuperseded, repo: c.repo, number: n}
	_ = targetKind // the dispute half acts on the standing proposal's target, never re-resolves it

	it, err := fetchItem(c.repo, n, c.kind)
	if err != nil {
		a.log(deskkit.ResultUnwritten, err.Error())
		return err
	}
	a.title = it.Title
	if it.closed() {
		err := deskkit.Refused(fmt.Sprintf(
			"refused: %s#%d is already closed — a dispute parks an OPEN proposal on the decision queue; "+
				"reopening a closed item is a human act on the forge, and this tool has no reopen verb",
			c.repo, n))
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}
	if pending := pendingDecisionOn(it); len(pending) > 0 {
		a.log(deskkit.ResultNoop, "already on the decision queue")
		if _, err := fmt.Fprintf(out, "noop\t%s\talready carries %s — it is the human's\n", itemRef(c.repo, n, labelTargetOf(it)), pending[0]); err != nil {
			return fmt.Errorf("write dispute no-op: %w", err)
		}
		return nil
	}
	if err := refuseDecisionItem(c.repo, it); err != nil {
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}
	p, err := standingProposal(c.repo, n, labelTargetOf(it), target, who, "dispute")
	if err != nil {
		a.log(resultFor(err), err.Error())
		return err
	}

	body := disputeBody(p, who, reason)
	if c.dryRun {
		a.log(deskkit.ResultDryRun, "dry-run: verified, wrote nothing")
		fmt.Fprintf(out, "dry-run\t%s\tdispute\ttarget=%s\n", itemRef(c.repo, n, labelTargetOf(it)), p.target())
		fmt.Fprintln(out, body)
		return nil
	}

	// COMMENT FIRST, label second. A bare `needs-decision` is unanswerable — the
	// escalation vocabulary requires the reason on the record — so the reason lands
	// before the label that puts the item in front of a human.
	if err := allowWrite(c.repo, n); err != nil {
		a.log(deskkit.ResultRateLimited, err.Error())
		return err
	}
	if err := postComment(c.repo, n, labelTargetOf(it), body); err != nil {
		a.log(deskkit.ResultUnverifiable, err.Error())
		return err
	}
	if err := allowWrite(c.repo, n); err != nil {
		a.log(deskkit.ResultRateLimited, "dispute posted, needs-decision label deferred: "+err.Error())
		return err
	}
	if err := addLabel(c.repo, n, it, deskkit.LabelSpec{Name: labelNeedsDecision}); err != nil {
		// The label is not this tool's to provision: it is the human decision queue's,
		// shipped by the adoption guide. Say exactly what is missing.
		a.log(deskkit.ResultUnverifiable, err.Error())
		return deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: the dispute was posted on %s#%d but the %q label did not apply — the item "+
				"is NOT yet human-only-close. Provision the label in the repo and re-run; the re-run is a "+
				"no-op on the comment.", c.repo, n, labelNeedsDecision), err)
	}
	a.log(deskkit.ResultOK, fmt.Sprintf("disputed the supersession by %s; %s applied (no close)", p.target(), labelNeedsDecision))
	fmt.Fprintf(out, "disputed\t%s\tsuperseded-by=%s\t%s applied — human-only close from here\n",
		itemRef(c.repo, n, labelTargetOf(it)), p.target(), labelNeedsDecision)
	return nil
}

// standingProposal is the reviewer-side precondition shared by confirm and dispute: a
// proposal exists, it was made by someone other than the caller, and it names the
// target the caller declares.
func standingProposal(repo string, n int, kind deskkit.TargetKind, target string, who caller, half string) (proposal, error) {
	p, found, err := findProposal(repo, n, kind)
	if err != nil {
		return proposal{}, err
	}
	if !found {
		return proposal{}, deskkit.Refused(fmt.Sprintf(
			"refused: %s#%d carries no standing proposal (no visible %s comment from the pinned worker), so there is nothing to %s. "+
				"A %s answers a %s's proposal; it does not originate the supersession — the two-role "+
				"property is the point of the lane. Have the worker run `%s %s -R %s %d --by <ref>` first.",
			repo, n, proposalMarker, half, roleReviewer, roleWorker, toolName, modeSuperseded, repo, n))
	}
	if deskkit.SameActor(p.Author, who.login) {
		return proposal{}, deskkit.Refused(fmt.Sprintf(
			"refused: the standing proposal on %s#%d was posted by %s — the same identity now asking to %s "+
				"it. A proposal and its verdict must come from different actors; one identity doing both "+
				"is the single-actor close this lane exists to prevent.",
			repo, n, deskkit.StripControl(p.Author), half))
	}
	// Compare NORMALIZED forms, not the raw strings: the marker always records
	// `owner/repo#N` (fully qualified), but a caller's `--by` may be a bare `N` — a
	// format difference, not a target disagreement. A bare number on the caller's side
	// defaults to repo (this item's own repo, i.e. `-R`). Only after normalizing both
	// sides does a real mismatch get reported, and then it names BOTH forms explicitly
	// rather than just "disagree" (#984).
	// An unparseable recorded target is refused WITHOUT repeating it: the record keeps no
	// raw copy (proposal.Target), so there is nothing here to echo.
	if !p.Parsed {
		return proposal{}, deskkit.Refused(fmt.Sprintf(
			"refused: the standing proposal on %s#%d names a superseding item that does not parse as a whole "+
				"item reference (want N, #N, owner/repo#N, or the object's web URL, and nothing else). The value "+
				"is not repeated here; re-propose against the right target, or dispute the proposal.",
			repo, n))
	}
	normRecorded, recOk := normalizeItemRef(repo, p.target())
	normCaller, callerOk := normalizeItemRef(repo, target)
	if !recOk {
		return proposal{}, deskkit.Refused(fmt.Sprintf(
			"refused: the standing proposal on %s#%d names a superseding item that does not resolve to a "+
				"repository. The value is not repeated here; re-propose against the right target, or dispute "+
				"the proposal.", repo, n))
	}
	if !callerOk {
		return proposal{}, deskkit.Refused(
			"refused: the declared target does not parse as a whole item reference (want N, #N, " +
				"owner/repo#N, or the object's web URL, and nothing else); the value is not repeated here")
	}
	if !strings.EqualFold(normRecorded, normCaller) {
		return proposal{}, deskkit.Refused(fmt.Sprintf(
			"refused: the standing proposal on %s#%d names %s as the superseding item (recorded form: %s), "+
				"but this %s declares %s (expected form: %s). The record and the caller disagree about what "+
				"settled it; deskclose does not pick a winner — re-propose against the right target, or %s "+
				"the proposal as it stands.",
			repo, n, p.target(), normRecorded, half,
			deskkit.StripControl(target), deskkit.StripControl(normCaller), "dispute"))
	}
	return p, nil
}

// ---------------------------------------------------------------- the writes

// supersedeVerdict is the reviewer's verdict, rendered into the close comment.
type supersedeVerdict struct {
	kind     string
	proposal proposal
	by       string
}

// crossRef is the back-reference posted on the superseding target before the close, so
// a reader of the SURVIVING item sees what it retired.
type crossRef struct {
	repo   string
	number int
	// kind is the kind of the object the back-reference is posted on, filled in by
	// verifyLane from the object it READ — never from what the caller declared.
	kind deskkit.TargetKind
	body string
}

func (v *supersedeVerdict) block() string {
	var b strings.Builder
	b.WriteString(verdictMarker + "\n")
	fmt.Fprintf(&b, "Superseded-Verdict: %s\n", v.kind)
	fmt.Fprintf(&b, "Superseded-By: %s\n", v.proposal.target())
	fmt.Fprintf(&b, "Proposed-By: %s\n", deskkit.StripControl(v.proposal.Author))
	fmt.Fprintf(&b, "Verdict-By: %s\n", deskkit.StripControl(v.by))
	return b.String()
}

func proposalBody(repo, target string, who caller, disp dispositionRead) string {
	var b strings.Builder
	b.WriteString(proposalMarker + "\n")
	fmt.Fprintf(&b, "Superseded-By: %s\n", deskkit.StripControl(target))
	fmt.Fprintf(&b, "Proposed-By: %s\n", deskkit.StripControl(who.login))
	fmt.Fprintf(&b, "Proposed-At: %s\n", nowFunc().UTC().Format("2006-01-02"))
	b.WriteString("\n")
	fmt.Fprintf(&b, "**Proposal — superseded by %s.** The %s role records that this item's scope landed "+
		"through %s. This is a PROPOSAL, not a close: the item stays open, labelled `%s`, until the %s "+
		"role confirms it (`%s` — the reviewer closes) or disputes it (`%s` — `%s` is applied and the "+
		"close is a human's).\n",
		deskkit.StripControl(target), roleWorker, deskkit.StripControl(target), labelProposed, roleReviewer,
		verdictConfirmed, verdictDisputed, labelNeedsDecision)
	if disp.Record.Verdict != "" {
		fmt.Fprintf(&b, "\n- Disposition record: %s — evidence %s (recorded %s by %s)\n",
			renderRecordField(disp.Record.Verdict), echoRef(repo, disp.Record.Evidence),
			renderRecordField(disp.Record.RecordedAt), renderRecordField(disp.Record.RecordedBy))
	}
	return b.String()
}

func disputeBody(p proposal, who caller, reason string) string {
	v := &supersedeVerdict{kind: verdictDisputed, proposal: p, by: who.login}
	var b strings.Builder
	b.WriteString(v.block())
	fmt.Fprintf(&b, "Reason: %s\n\n", deskkit.StripControl(strings.TrimSpace(reason)))
	fmt.Fprintf(&b, "**%s: %s**\n\n", verdictDisputed, deskkit.StripControl(strings.TrimSpace(reason)))
	fmt.Fprintf(&b, "The %s role does not agree that %s carries this item's scope. `%s` is applied: from "+
		"here the close is a human's — deskclose refuses every close on a decision-labelled item, in "+
		"every mode. The proposal by %s stands on the record above it; nothing here is irreversible.\n",
		roleReviewer, p.target(), labelNeedsDecision, deskkit.StripControl(p.Author))
	return b.String()
}

// labelTargetOf maps a fetched item's kind onto the label seam's target.
func labelTargetOf(it item) deskkit.TargetKind {
	if it.isPR() {
		return deskkit.TargetChange
	}
	return deskkit.TargetIssue
}

func crossRefBody(repo string, n int, p proposal, who caller) string {
	return fmt.Sprintf("Supersedes %s#%d — %s by %s (proposed by %s). The superseded item's close comment "+
		"carries the verdict record; this note is the back-reference so the record reads in both directions.\n",
		repo, n, verdictConfirmed, deskkit.StripControl(who.login), deskkit.StripControl(p.Author))
}

// addLabel ensures a label exists on the repo AND is applied to the item, in ONE forge op
// (ApplyLabels reconciles ensure-then-add). The LabelSpec's name is drawn from this package's
// constants, never from the caller, so it cannot be an option; its Color/Description are the
// cosmetic metadata used only if the label has to be created (the ensure step no-ops when it
// already exists). This folds the old three-call `label list` → `label create` → `edit
// --add-label` sequence — including the separate ensureProposalLabel create — into the one
// declarative reconcile.
//
// The item's KIND comes from the fetched item, never from the number: on GitLab an issue and a
// merge request can share a number, and the label write has to say which one it means.
func addLabel(repo string, n int, it item, spec deskkit.LabelSpec) error {
	fg, fr, ferr := forgeForFn(repo)
	if ferr != nil {
		return ferr
	}
	change := deskkit.LabelChange{Target: labelTargetOf(it), Add: []deskkit.LabelSpec{spec}}
	forget()
	if _, err := fg.ApplyLabels(fr, n, change); err != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: applying %q to %s#%d did not confirm", spec.Name, repo, n), err)
	}
	return nil
}
