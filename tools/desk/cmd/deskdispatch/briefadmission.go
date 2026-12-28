package main

// briefadmission.go — the two brief-side holds taken BEFORE the claim (medici-finance/assay#2744).
//
// A brief can be startable on the board and still not be startable by THIS dispatch:
//
//   - its `exec-tier:` is stricter than --tier. A worker launched below the tier the brief
//     demands stops at pickup, after the claim and the worktree exist. checkBriefAdmission is
//     pure and offline, so it runs in validateCallerPreconditions — a dry run refuses too.
//
//   - it is `gate: human` and its decision issue is open, labelled and unruled. The worker
//     finds the open decision after starting and releases the claim, so a slot and a claim
//     cycle are spent for nothing. briefDecisionHold reads the forge, so it runs after the
//     dry-run return, beside the phantom check, still before the claim.
//
// Both conditions are read through deskkit (briefadmission.go there), which `deskboard
// dispatch` reads too: the board drops exactly the rows this verb would refuse.
//
// The decision hold binds a FRESH worker dispatch only. The human gate binds approval, not
// implementation, so a brief whose decision issue does not exist yet still dispatches and
// files it (stepDecision); a --pr resume is fixing an already-open change; a reviewer or a
// verifier produces what the human decides on. A decision read that fails never holds.

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// decisionHeldMarker opens the refusal a decision hold returns.
const decisionHeldMarker = "dispatch HELD on an unruled decision"

// decisionWaitForgeFn resolves the forge the decision hold reads. It is nil unless main()
// wires liveDecisionWaitForge: a run that did not wire it reads nothing and holds nothing.
var decisionWaitForgeFn func(repo string) (deskkit.DecisionForge, deskkit.ForgeRepo, error)

// liveDecisionWaitForge is the production resolution, under the dispatching role, like the
// phantom check's read.
func liveDecisionWaitForge(repo string) (deskkit.DecisionForge, deskkit.ForgeRepo, error) {
	fr, err := forgeRepoOf(repo)
	if err != nil {
		return nil, fr, err
	}
	fg, _, err := deskkit.ResolveForge(fr, deskkit.DispatcherRole)
	if err != nil {
		return nil, fr, err
	}
	return fg, fr, nil
}

// readBriefAdmission reads the brief's admission fields. ok is false when there is no brief
// or it cannot be read; the brief's own readability is checked elsewhere.
func readBriefAdmission(o dispatchOpts) (deskkit.BriefAdmission, bool) {
	if strings.TrimSpace(o.brief) == "" {
		return deskkit.BriefAdmission{}, false
	}
	path := o.brief
	if !filepath.IsAbs(path) {
		path = filepath.Join(o.root, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return deskkit.BriefAdmission{}, false
	}
	return deskkit.ParseBriefAdmission(string(raw)), true
}

// briefLabel is how a refusal names the brief: the caller's own spelling when there is one.
func briefLabel(o dispatchOpts) string {
	if s := strings.TrimSpace(o.briefShown); s != "" {
		return s
	}
	return o.brief
}

// explicitAdmission returns the key's brief ID, checking an explicit input
// before using it for repository resolution. Only an omitted path is key-only.
// An issue or review key does not name a canonical record.
func explicitAdmission(o dispatchOpts) (deskkit.BriefAdmission, string, error) {
	b, _ := readBriefAdmission(o)
	id := briefIDFromItem(o.item)
	if _, _, err := deskkit.SplitBriefKey(id); err != nil {
		return b, "", nil
	}
	if o.brief == "" {
		return b, id, nil
	}
	if !b.Frontmatter || deskkit.CanonicalBriefID(b.ID) != id {
		return b, "", deskkit.Refused(fmt.Sprintf("step %s: --brief %q must declare a valid brief ID matching %s. Nothing was claimed.",
			stepClaimAcquire, briefLabel(o), id))
	}
	return b, id, nil
}

// checkBriefAdmission runs after the registry identifies the tracking checkout.
func (p *dispatchPlan) checkBriefAdmission(o dispatchOpts, b deskkit.BriefAdmission, id string) error {
	// With only a key, the registry's default root would be the delivery
	// checkout itself. Check the accepted split flag even for an unpublished
	// tracking alias, where crossRepo cannot compare repository names.
	if id != "" && o.brief == "" && p.dl.crossRepoBrief {
		tracking, terr := os.Stat(p.dl.trackingRoot)
		delivery, derr := os.Stat(o.root)
		if terr != nil || derr != nil || os.SameFile(tracking, delivery) {
			return briefKeyRefusal(o.item, "key-only split delivery needs --claim-root to name a tracking checkout distinct from --root")
		}
	}
	split := p.dl.crossRepo(o.root)
	if id != "" && (o.brief != "" || split) {
		// A split delivery can have a different brief at the same path. Never
		// consult it, even when the tracking checkout has no matching file.
		lookup := o
		if split {
			lookup.root, lookup.claimRoot = p.dl.trackingRoot, ""
		}
		path, shown, err := keyBriefFn(lookup)
		if err != nil {
			return err
		}
		if lookup.root != o.root {
			shown = path // the decision helper runs from the delivery checkout
		}
		p.keyBrief, p.keyBriefShown = path, shown
		canonical, readable := readBriefAdmission(p.gateOpts(o))
		if p.keyBrief == "" || !readable || !canonical.Frontmatter || deskkit.CanonicalBriefID(canonical.ID) != id {
			return briefKeyRefusal(o.item, "cannot verify the canonical brief for "+id)
		}
		// ParseBriefAdmission normalizes case. The schema defaults an absent tier to any.
		if o.brief != "" && (b.Gate != canonical.Gate || cmp.Or(b.ExecTier, "any") != cmp.Or(canonical.ExecTier, "any")) {
			return deskkit.Refused(fmt.Sprintf("step %s: --brief %q must match the canonical gate and exec-tier for %s. Nothing was claimed.",
				stepClaimAcquire, briefLabel(o), id))
		}
		b = canonical
		p.gateHuman = canonical.GatesHuman()
		o = p.sourceOpts(o) // name the actual input in any tier diagnostic
	}
	if o.brief == "" {
		return nil
	}
	covers, err := deskkit.TierCovers(o.tier, b.ExecTier)
	if err != nil {
		// An exec-tier outside the vocabulary is the brief lint's finding (statusgen --lint), and
		// the dispatch record already records it as null rather than refusing the line: it is not
		// evidence the brief demands more than --tier, so it is noted and the dispatch proceeds.
		fmt.Fprintf(os.Stderr, "deskdispatch: tier check: %v (brief %s) — not compared; dispatching at --tier %s.\n",
			err, briefLabel(o), o.tier)
		return p.checkVerifierModel(o, b)
	}
	if covers {
		return p.checkVerifierModel(o, b)
	}
	return deskkit.Refused(fmt.Sprintf(
		"step %s: brief %s declares `exec-tier: %s`, which is stricter than this dispatch's --tier %s. "+
			"Nothing was claimed and no worktree was created. Dispatch it with --tier %s from a session that "+
			"can launch that tier, or leave it for one.",
		stepClaimAcquire, briefLabel(o), b.ExecTier, o.tier, b.ExecTier))
}

// checkVerifierModel: only a stream that keeps records can take a verifier's answer, and there only a
// listed model is called strong. The gate asks the same of the record; here it costs no run. A
// cheaper run first is wanted, so it starts with a word on what it leaves open.
func (p *dispatchPlan) checkVerifierModel(o dispatchOpts, b deskkit.BriefAdmission) error {
	if !verifierKit(o.kit) {
		return nil
	}
	if g := p.gateOpts(o); !keepsRecordsFn(g) {
		return deskkit.Unverifiable(briefstore.NotConverted(briefArg(g))+". Nothing was claimed", nil)
	}
	tier, _ := deskkit.CanonicalDispatchTier(o.tier)
	if tier != deskkit.ModelFloorTier {
		if b.Guarded {
			fmt.Fprintf(os.Stderr, "deskdispatch: %s needs a run with --tier %s before a person can sign it off; this one does not count for that, so the strong run is still owed.\n",
				briefLabel(o), deskkit.ModelFloorTier)
		}
		return nil
	}
	if err := deskkit.CheckStrongModel(o.model); err != nil {
		return deskkit.Refused(fmt.Sprintf("%s: %v. Nothing was claimed.", briefLabel(o), err))
	}
	return nil
}

var keepsRecordsFn = keepsRecords

func keepsRecords(o dispatchOpts) bool { return briefstore.Converted(o.root, o.brief) }

// decisionRepo is the tracking repository the decision gate resolved for this plan, or repo when
// the plan carries none (a same-repository item, where tracking and deliverable are one).
func (p dispatchPlan) decisionRepo(repo string) string {
	if strings.TrimSpace(p.decision.repo) != "" {
		return p.decision.repo
	}
	return repo
}

// briefDecisionHold holds a fresh worker dispatch of a human-gated brief whose decision issue
// is still waiting on a ruling.
func briefDecisionHold(o dispatchOpts, plan dispatchPlan, repo string) error {
	if o.kit != "worker" || o.pr != 0 || !plan.gateHuman || decisionWaitForgeFn == nil {
		return nil
	}
	b, ok := readBriefAdmission(o)
	if !ok {
		return nil
	}
	note := func(why string) {
		fmt.Fprintf(os.Stderr, "deskdispatch: decision hold: %s — dispatching; the human gate still binds approval.\n", why)
	}
	// The decision issue is read where it LIVES: the repository that tracks the brief, resolved
	// pre-claim into plan.decision, never the deliverable repo this dispatch claims in. A bare
	// `decision-issue: #N` on a homed-in brief otherwise read an unrelated issue (or none) in
	// the deliverable repo and the hold never fired (#6494, #6274).
	items, err := deskkit.NewItemRepos(plan.decisionRepo(repo), repo)
	if err != nil {
		note("could not resolve the repository the brief's decision issue lives in")
		return nil
	}
	fg, fr, err := decisionWaitForgeFn(items.DecisionRepo())
	if err != nil || fg == nil {
		note("could not reach the forge to read the brief's decision issue")
		return nil
	}
	var isRatifier func(string, int64) bool
	if is, ok := reviewGateRatifierFn(); ok && is != nil {
		isRatifier = is
	}
	w := deskkit.BriefDecisionWait(fg, fr, b, isRatifier)
	if w.Unknown != "" {
		note(w.Unknown)
		return nil
	}
	if !w.Waiting {
		return nil
	}
	return deskkit.Refused(fmt.Sprintf(
		"%s — step %s: brief %s is `gate: human` and its decision issue %s#%d is open, carries `%s`, and has "+
			"no ruling recorded since that label was applied. Nothing was claimed and no worktree was created; "+
			"this is a delay, not a verdict. Dispatch again once the ruling is recorded on %s#%d.",
		decisionHeldMarker, stepClaimAcquire, briefLabel(o), fr.Slug(), w.Issue, deskkit.DecisionLabel, fr.Slug(), w.Issue))
}
