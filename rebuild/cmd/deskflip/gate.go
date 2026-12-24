package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The conditions, as the messages name them.
const (
	callerRole   = "caller-role"
	appToken     = "app-token"
	openDraft    = "pr-open-draft"
	mergeable    = "mergeable"
	approved     = "reviewer-approved"
	checksGreen  = "checks-green"
	modelFloor   = "model-floor"
	security     = "security-verdict"
	lifecycle    = "lifecycle-preflight"
	notReverted  = "not-reverted"
	headStable   = "head-stable"
	allCondition = 14

	flipRole    = "review-desk"
	labelBefore = "authorization-needed"
	labelAfter  = "approval-needed"
)

// gate is one run over one pull request. What may be needed twice is read once, when first asked for.
type gate struct {
	number             int
	repo               string
	quiet, dry         bool
	flipped            bool
	forge              forge.Forge
	res                forge.Resolution
	target             forge.Repo
	pr                 *forge.PullRequest
	head               string
	reviewer           string // the login of the reviewer's App
	files              []forge.ChangedFile
	checksAtHead       func() (*forge.ChecksAtHead, error)
	headTime           func() (time.Time, error)
	requiredChecks     func() ([]string, error)
	bodyEditedAt       func() (string, error)
	workerRun          func(int) (change.WorkerRun, error)
	held               bool // the forge has a merge hold, whose release is the approval
	labelEvents        []forge.LabelEvent
	checks             []change.Check
	reviews, grantable []forge.Review // all, and without the approvals moved from an older head
}

func (g *gate) prepare(root string) error {
	if err := checkCaller(); err != nil {
		return err
	}
	g.say("%s OK: caller presents %s", callerRole, flipRole)
	slug, err := repoOf(g.repo, root)
	if err != nil {
		return err
	}
	if !kit.IsAllowedRepo(slug) {
		return refuse(openDraft, "%s is not in the desk repo set — this verb flips only PRs in repos the desk is rostered to act on.", slug)
	}
	if err := kit.RequireRole("reviewer"); err != nil {
		return unknown(approved, nil, "%v", err)
	}
	g.reviewer, _ = kit.RoleAppLogin("reviewer")
	if owner, name, ok := strings.Cut(slug, "/"); !ok || owner == "" || name == "" {
		return unknown(openDraft, nil, "%q does not parse to owner/name", slug)
	}
	g.repo, g.target = slug, forge.RepoOf(slug)
	return g.connect()
}

func checkCaller() error {
	raw := strings.TrimSpace(os.Getenv("DESK_LOOP"))
	if raw == "" {
		return refuse(callerRole, "$DESK_LOOP is unset. The ready-flip belongs to the %s role — the desk that "+
			"WATCHED the review — so a session that does not present that identity does not flip. "+
			"Run `export DESK_LOOP=%[1]s` in the review window, or let that window make the flip.", flipRole)
	}
	names, known := kit.LoopFlagNames(raw)
	if !known {
		return unknown(callerRole, nil, "$DESK_LOOP=%q is not a loop name the kill switch recognises, so which role is "+
			"calling CANNOT be established — that is could-not-check, never 'the right one'.", raw)
	}
	if names[0] != flipRole {
		return refuse(callerRole, "this session presents loop %q, but the ready-flip belongs to %s — the desk that "+
			"watched the review. Hand the flip to that window rather than issuing it from here.", names[0], flipRole)
	}
	return nil
}

func (g *gate) connect() (err error) {
	role, ok := cred.RoleForLoop(flipRole)
	if !ok {
		return unknown(appToken, nil, "loop %s has no App role, so which identity this flip would be written under cannot be established.", flipRole)
	}
	file := ""
	if k, err := forge.KindFor(g.target); err != nil || k.Kind == forge.KindGitHub {
		_, path, err := cred.RoleToken(role, g.repo)
		if err != nil {
			where := "token path " + path
			if strings.TrimSpace(path) == "" {
				where = "the minter named no token path"
			}
			return refuse(appToken, "the %s App installation token for %s could not be minted or read (%s): %v. "+
				"deskflip does NOT fall back to an ambient forge-CLI credential — a ready-flip and its queue "+
				"labels written under an operator's own login read as a human decision and cannot be "+
				"taken back. Restore the credential and re-run.", role, g.target.Owner, where, err)
		}
		file = "; token file " + path
		forge.Minter = func(role string, repo forge.Repo) (string, error) {
			token, _, err := cred.RoleToken(role, repo.Slug())
			return token, err
		}
	}
	if g.forge, g.res, err = forge.Open(g.target, role); err != nil {
		return err
	}
	g.say("%s OK: writes authenticate as the %s App on %s (%s%s)", appToken, role, g.res.Kind, g.res.Source, file)
	return nil
}

func (g *gate) hasLabel(name string) bool {
	return slices.ContainsFunc(g.pr.Labels, func(l string) bool { return strings.EqualFold(l, name) })
}

func (g *gate) run(root string) error {
	named := g.repo
	defer func() { g.repo = named }() // the audit row has --repo as it was given
	if err := g.prepare(root); err != nil {
		return err
	}
	pr, err := g.forge.GetPullRequest(g.target, g.number)
	if err != nil {
		return unknown(openDraft, err, "cannot read PR #%d in %s (%s) — a PR whose state could not be read is not a PR "+
			"that may be flipped.", g.number, g.repo, firstLine(err.Error()))
	}
	if !strings.EqualFold(pr.State, "OPEN") {
		return refuse(openDraft, "PR #%d in %s is %s, not open — there is nothing to flip.", g.number, g.repo, strings.ToLower(pr.State))
	}
	g.pr, g.head = pr, strings.TrimSpace(pr.HeadSHA)
	pr.Number = g.number
	labelled := g.hasLabel(labelAfter) && !g.hasLabel(labelBefore)
	if !pr.Draft && labelled {
		g.say("%s: PR #%d is already ready-for-human and its queue label is correct; re-gating every "+
			"lane before reporting nothing to do — a correct label is not proof the verdicts are still "+
			"current at this head", openDraft, g.number)
	} else if !pr.Draft {
		g.say("%s: PR #%d is already ready-for-human but its queue label is stale; re-gating before the label write", openDraft, g.number)
	}
	if g.head == "" {
		return unknown(openDraft, nil, "PR #%d reports no head commit, so every at-head comparison below would go "+
			"vacuous at once — exactly when there is least reason to believe any of them.", g.number)
	}
	state := "open + draft"
	if !pr.Draft {
		state = "open, already flipped,"
	}
	g.say("%s OK: %s at %s", openDraft, state, short(g.head))
	g.readers()
	for _, check := range []func() error{g.checkHolds, g.checkMergeable, g.checkApproval, g.checkCI, g.checkDecided,
		g.checkStamps, g.checkFiles, g.checkRevert, g.checkAgain} {
		if err := check(); err != nil {
			return err
		}
	}
	return g.finish(labelled)
}

func (g *gate) readers() {
	g.checksAtHead = sync.OnceValues(func() (*forge.ChecksAtHead, error) { return g.forge.ChecksAtHead(g.target, g.head) })
	g.requiredChecks = sync.OnceValues(func() ([]string, error) { return g.readRequired(lifecycle) })
	g.headTime = sync.OnceValues(func() (time.Time, error) {
		c, err := g.forge.GetCommit(g.target, g.head)
		if err != nil {
			return time.Time{}, err
		}
		if c == nil {
			return time.Time{}, errors.New("the forge returned no commit")
		}
		at := change.CommitTime(c.CommittedDate)
		if at.IsZero() {
			err = fmt.Errorf("the head commit reports no readable committer date (%q)", c.CommittedDate)
		}
		return at, err
	})
	g.bodyEditedAt = func() (string, error) {
		trust, err := g.forge.PRTrustEvents(g.target, g.number)
		if err != nil || trust == nil || trust.BodyEdited.IsZero() {
			return "", err
		}
		return trust.BodyEdited.UTC().Format(time.RFC3339), nil
	}
	type answer struct {
		run change.WorkerRun
		err error
	}
	seen := map[int]answer{}
	g.workerRun = func(issue int) (change.WorkerRun, error) {
		a, ok := seen[issue]
		if !ok {
			a.run, a.err = change.ReadWorkerRun(g.forge, g.target, issue)
			seen[issue] = a
		}
		return a.run, a.err
	}
}

func (g *gate) checkHolds() error {
	if err := change.CheckHolds(g.pr.Body, g.target, g.forge); err != nil {
		return err
	}
	g.say("hold-until OK: no unlifted hold in the description")
	return nil
}

func (g *gate) checkMergeable() error {
	switch raw := strings.ToLower(strings.TrimSpace(g.pr.GitLabMergeStatus)); strings.ToUpper(strings.TrimSpace(g.pr.Mergeable)) {
	case "MERGEABLE":
	case "CONFLICTING":
		return refuse(mergeable, "PR #%d is CONFLICTING — a conflicting PR is not flippable, and its resolution "+
			"touches the PR's own files, which is authored work that invalidates the approval and "+
			"requires a re-review.", g.number)
	default:
		if raw != "draft_status" && raw != "discussions_not_resolved" {
			return unknown(mergeable, nil, "PR #%d reports mergeable=%q — the forge has not computed it yet. Unknown is not "+
				"mergeable; re-run once it settles.", g.number, g.pr.Mergeable)
		}
		g.say("%s: forge reports mergeable=%q (%s) — non-blocking here; condition %s evaluates the real gate", mergeable, g.pr.Mergeable, raw, approved)
	}
	g.say("%s OK", mergeable)
	return nil
}

func (g *gate) readRequired(condition string) ([]string, error) {
	base := g.pr.BaseRef
	if strings.TrimSpace(base) == "" {
		return nil, unknown(condition, nil, "at %s PR #%d reports no base branch, so which branch's required "+
			"checks apply cannot be established — could-not-check is never a pass.", short(g.head), g.number)
	}
	required, err := g.forge.RequiredStatusChecks(g.target, base)
	if err != nil {
		return nil, unknown(condition, err, "cannot read the required status checks on %q (%s) — the flip "+
			"depends on knowing what is required, and a required-set that could not be read is "+
			"could-not-check, never 'nothing required'.", base, firstLine(err.Error()))
	}
	return required, nil
}

// inColour lists the checks of one colour with the reason for it.
func (g *gate) inColour(want change.CheckColour) (out []string) {
	for _, c := range g.checks {
		if colour, why := c.Judge(); colour == want {
			out = append(out, c.Label()+" ("+why+")")
		}
	}
	return out
}

func (g *gate) checkCI() error {
	at, err := g.checksAtHead()
	if err != nil {
		return unknown(checksGreen, err, "cannot read the check rollups at %s (%s) — a rollup that could not be read is "+
			"could-not-check, and could-not-check is never green.", short(g.head), firstLine(err.Error()))
	}
	if at.StatusTotalCount > len(at.Statuses) || at.CheckRunsTotalCount > len(at.CheckRuns) {
		return unknown(checksGreen, nil, "read %d/%d status contexts and %d/%d check runs at %s — the forge asserts more "+
			"than it served, so the rollup was not read in full and cannot be judged green.",
			len(at.Statuses), at.StatusTotalCount, len(at.CheckRuns), at.CheckRunsTotalCount, short(g.head))
	}
	g.checks = change.LatestChecks(at)
	if red := g.inColour(change.CheckRed); len(red) > 0 {
		return refuse(checksGreen, "the latest run of a check at %s is not green — %s. Each check is judged by its "+
			"latest run at this head, so an earlier run a later one superseded is not counted here. A red "+
			"rollup outranks any local verification: CI runs the real toolchain and a local trace does not.",
			short(g.head), strings.Join(red, ", "))
	}
	if pending := g.inColour(change.CheckPending); len(pending) > 0 {
		return unknown(checksGreen, nil, "checks at %s are not positively green — %s. Not-yet-green is could-not-verify, "+
			"never green.", short(g.head), strings.Join(pending, ", "))
	}
	required, err := g.readRequired(checksGreen)
	if err != nil {
		return err
	}
	missing := slices.DeleteFunc(slices.Clone(required), func(name string) bool {
		same := func(c change.Check) bool {
			return strings.EqualFold(strings.TrimSpace(c.Label()), strings.TrimSpace(name))
		}
		return strings.TrimSpace(name) == "" || slices.ContainsFunc(g.checks, same)
	})
	switch {
	case len(g.checks) == 0 && len(required) > 0:
		return unknown(checksGreen, nil, "no check rollup at %s, but %s requires %d status check(s) on %q (%s) — an absent "+
			"rollup when checks ARE required means they have not reported yet, which cannot be read as "+
			"green.", short(g.head), g.repo, len(required), g.pr.BaseRef, strings.Join(required, ", "))
	case len(g.checks) == 0:
		g.say("%s: no rollup at %s and %s requires no status checks on %q — nothing gates the merge on a check",
			checksGreen, short(g.head), g.repo, g.pr.BaseRef)
	case len(missing) > 0:
		return unknown(checksGreen, nil, "the rollup at %s is green but %s requires %d status check(s) that did not "+
			"report on this head at all (%s) — an absent required verdict is could-not-check, never a "+
			"pass. The leak-sweep disclosure gate posts its verdict out of band, so a head missing it "+
			"reads as green-with-the-gate-absent; absence is never 'no objection'.",
			short(g.head), g.repo, len(missing), strings.Join(missing, ", "))
	}
	if err := g.checkSuites(); err != nil {
		return err
	}
	g.say("%s OK: %d check(s) green at %s", checksGreen, len(g.checks), short(g.head))
	return nil
}

func (g *gate) checkSuites() error {
	at, err := g.forge.CheckSuitesAtHead(g.target, g.head)
	if err != nil {
		return unknown(checksGreen, err, "cannot read the check suites at %s (%s) — a suite the rollup cannot see may be "+
			"what the forge's merge gate waits on, and an unread suite list is could-not-check, never green.", short(g.head), firstLine(err.Error()))
	}
	if at == nil || at.TotalCount > len(at.Suites) {
		if at == nil {
			at = &forge.CheckSuitesAtHead{}
		}
		return unknown(checksGreen, nil, "read %d/%d check suites at %s — the forge asserts more than it served, so a "+
			"pending suite may be in the part that was not read.", len(at.Suites), at.TotalCount, short(g.head))
	}
	if held := change.PendingSuites(at.Suites); len(held) > 0 {
		return unknown(checksGreen, nil, "the rollup at %s reads green, but %d check suite(s) at that head have not "+
			"concluded (%s). A suite with no conclusion holds the forge's merge gate even when it carries "+
			"no runs, and a run-less suite never appears in the rollup — not-yet-concluded is "+
			"could-not-verify, never green.", short(g.head), len(held), strings.Join(held, ", "))
	}
	return nil
}

func (g *gate) decidedRefusal() error {
	if why := change.DecidedRefusal(g.number, g.pr.Labels, g.pr.Body, g.reviews, g.reviewer, g.head); why != "" {
		return kit.Refused(why)
	}
	return nil
}

func (g *gate) checkDecided() error {
	if err := g.decidedRefusal(); err != nil {
		return err
	}
	g.say("%s OK: label/block agree and no reviewer finding stands at %s", change.DecidedCondition, short(g.head))
	return nil
}

func (g *gate) authored() error {
	msg, err := change.CheckAuthored(g.target, g.pr, change.Timeline{Present: g.pr.Labels, Events: g.labelEvents}, g.workerRun)
	if err != nil {
		return err
	}
	g.say("authoring-stamp OK: %s", msg)
	return nil
}

func (g *gate) checkStamps() (err error) {
	if g.labelEvents, err = g.forge.ListLabelEvents(g.target, g.number); err != nil {
		return unknown(modelFloor, err, "cannot read PR #%d's label timeline (%s) — the dispatch tier could not be "+
			"established, and could-not-check is never a cleared floor.", g.number, firstLine(err.Error()))
	}
	tl := change.Timeline{Present: g.pr.Labels, Events: g.labelEvents}
	switch d := change.Floor(tl, change.FloorOverridden(), change.ClaimUnknown, change.NotRiskClassed); d.Outcome {
	case change.FloorOverrideAllow:
		note("%s", d.Message)
	case change.FloorNoticeAllow:
		g.say("%s: %s", modelFloor, d.Message)
	case change.FloorAllow:
		g.say("%s OK: %s", modelFloor, d.Message)
	default:
		return refuse(modelFloor, "%s", d.Message)
	}
	return g.authored()
}

func (g *gate) checkFiles() (err error) {
	if g.files, err = g.forge.ListChangedFiles(g.target, g.number); err != nil {
		return unknown(security, err, "cannot read PR #%d's changed files (%s) — a diff that could not be read is "+
			"could-not-check, and could-not-check is never a clean risk classification.", g.number, firstLine(err.Error()))
	}
	if err := g.checkSecurity(); err != nil {
		return err
	}
	g.say("%s OK: %d changed file(s) read", security, len(g.files))
	binds, err := g.checkLifecycle()
	if err != nil {
		return err
	}
	if binds {
		g.say("%s OK: delivery check succeeded at %s (check run by %s)", lifecycle, short(g.head), lifecycleApp)
	} else {
		g.say("%s OK: no Brief:/Cross-repo-brief: delivery declared, or %q does not require %[1]s (not adopted)", lifecycle, g.pr.BaseRef)
	}
	return nil
}

func (g *gate) backstop() change.Backstop {
	return change.Backstop{Forge: g.forge, Repo: g.target, Number: g.number, NodeID: g.pr.NodeID, Head: g.head}
}

func (g *gate) checkRevert() error {
	if !g.pr.Draft {
		return nil
	}
	comments, err := g.forge.ListCommentsTyped(g.target, g.number, kit.TargetChange)
	if err != nil {
		return unknown(notReverted, err, "PR #%d's comments could not be read, so whether the post-flip check already "+
			"reverted this head is unknown: %s", g.number, firstLine(err.Error()))
	}
	why, held := g.backstop().RevertStands(comments, short(g.head))
	if held {
		return unknown(notReverted, nil, "%s", why)
	}
	if why == "" {
		why = "no post-flip revert recorded at " + short(g.head)
	}
	g.say("%s OK: %s", notReverted, why)
	return nil
}

// checkAgain reads the pull request and its reviews once more just before the flip, and repeats what may have changed.
func (g *gate) checkAgain() error {
	now, err := g.forge.GetPullRequest(g.target, g.number)
	if err != nil {
		return unknown(headStable, err, "cannot re-read PR #%d's head immediately before the flip (%s) — without the "+
			"re-read there is no way to know the verified state is still current, so the flip does not "+
			"happen.", g.number, firstLine(err.Error()))
	}
	if head := strings.TrimSpace(now.HeadSHA); head != g.head {
		return refuse(headStable, "the head moved during the checks (%s -> %s) — every condition above was verified "+
			"against code that is no longer current. No flip; re-run against the new head.", short(g.head), short(head))
	}
	first := *g.pr
	defer func() { g.pr = &first }()
	g.pr = &first
	reread := first
	reread.Body, reread.Labels = now.Body, now.Labels
	if err := g.readReviews(); err != nil {
		return err
	}
	if err := g.dropMoved(); err != nil {
		return err
	}
	if err := g.approval(now.Body, "re-read"); err != nil {
		return err
	}
	if err := g.checkSecurity(); err != nil {
		return err
	}
	if now.Body != first.Body && (delivers(first.Body) || delivers(now.Body)) {
		binds, err := g.lifecycleBinds()
		if err != nil {
			return err
		}
		if binds {
			return unknown(lifecycle, nil, "the PR body changed during gating; rerun lifecycle-preflight for the current declaration")
		}
	}
	g.pr = &reread
	if err := g.decidedRefusal(); err != nil {
		return err
	}
	if err := change.CheckHolds(now.Body, g.target, g.forge); err != nil {
		return err
	}
	if err := g.authored(); err != nil {
		return err
	}
	g.say("%s OK: still %s, and the verdicts at that head are unchanged", headStable, short(g.head))
	return nil
}

func (g *gate) finish(labelled bool) error {
	at := fmt.Sprintf("%s#%d", g.repo, g.number)
	if !g.dry && !g.pr.Draft {
		if labelled {
			fmt.Printf("deskflip: %s is already ready-for-human at %s, its queue label is correct, and every "+
				"lane's verdict is confirmed current at this head — nothing to do.\n", at, short(g.head))
			return nil
		}
		g.swapLabels()
		fmt.Printf("deskflip: RELABELLED %s — already ready-for-human at %s, queue label reconciled "+
			"after a full re-gate.\n", at, short(g.head))
		return nil
	}
	trailer, err := change.OnBehalfOfLine("", g.repo)
	if err != nil {
		return err
	}
	if g.dry {
		fmt.Printf("deskflip: DRY RUN — every condition holds for %s at %s (%d/%[3]d); stopped before the "+
			"mutation. trailer: %[4]s\n", at, short(g.head), allCondition, trailer)
		return nil
	}
	if err := forge.ReadyFlip(g.res, g.forge, g.pr); err != nil {
		msg := fmt.Sprintf("the ready mutation on %s failed (%s) — the PR is still a draft.", at, firstLine(err.Error()))
		if kit.IsRefused(err) {
			return kit.Refused(msg)
		}
		return kit.Unverifiable(msg, err)
	}
	g.flipped = true
	notice, err := g.backstop().Run()
	if notice != "" {
		note("%s", notice)
	}
	if err != nil {
		return err
	}
	g.swapLabels()
	fmt.Printf("deskflip: FLIPPED %s ready-for-human at %s — the merge is the human's. (%s)\n", at, short(g.head), trailer)
	return nil
}

func (g *gate) swapLabels() {
	if g.hasLabel(labelAfter) && !g.hasLabel(labelBefore) {
		return
	}
	swap := forge.LabelChange{Target: kit.TargetChange, Add: []forge.LabelSpec{{Name: labelAfter, Color: "0e8a16",
		Description: "Queue: the review lane is finished; this change is waiting on a human merge"}}}
	if g.hasLabel(labelBefore) {
		swap.Remove = []string{labelBefore}
	}
	if _, err := g.forge.ApplyLabels(g.target, g.number, swap); err != nil {
		note("WARNING: could not swap the queue labels on %s#%d (%s) — the flip "+
			"stands; the queue label is a provisioning gap to file.", g.repo, g.number, firstLine(err.Error()))
	}
}
