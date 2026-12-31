package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// phantom.go — the pre-claim PHANTOM CHECK.
//
// THE DEFECT IT CLOSES. A fresh worker dispatch derives its branch as `feat/<stream>-<NN>`
// (sanitizeSegment of the item key), but a live PR for the same item is branched under the
// claim-key form, `feat/<repo>--<stream>--<NN>`. A branch-name existence check keys on the derived
// spelling, finds nothing, and lets the dispatch proceed — so a worker is spawned for an item that
// already has an OPEN or MERGED PR, re-derives that the PR exists at a large token cost, and returns
// no new work. This check reconciles the candidate against the repo's open+merged PRs by the item's
// IDENTITY — the PR body's `Brief:` link trailer — BEFORE the durable claim is taken, so a branch
// spelled differently from the derived pattern can no longer hide a phantom.
//
// SCOPE. Only a FRESH implementation dispatch is a phantom candidate: `--kit worker` with no `--pr`.
// A review or verifier dispatch, and a `--pr` resume, act ON an existing PR by design — a PR
// existing for them is not a phantom, so the check does not apply.
//
// TRANSPORT. listRepresentedPRs is a package var, nil by default. Nil = the check is NOT wired: the
// OFFLINE reference build performs no forge read, exactly as fanoutloop's orphan sweep is wired only
// at the live cutover. This keeps the CLOSED forge surface closed — deskdispatch ships no forge-CLI
// call — while the live wiring supplies a transport built on a typed forge op (never a raw CLI), and
// tests drive the check against a recorded PR list. A refusal here wedges nothing (no claim yet), and
// a PR list the transport could not read is UNVERIFIABLE, never rounded to "no PR exists":
// could-not-check is not the same answer as clear, and treating it as clear is how a phantom slips
// through.
//
// The transport also reports whether the window it read was INCOMPLETE (the repo holds more
// open+merged changes than the seam's page ceiling). Absence from an incomplete window is
// could-not-check, not "no PR": see lookupBriefChanges.
var listRepresentedPRs func(repo string) (prs []deskkit.PRRef, incomplete bool, err error)

// lookupBriefChanges is the per-brief fallback the phantom check runs ONLY when the window above
// was incomplete and did not represent the brief: every change of the repo whose body names the
// given id, read to completion by the typed `Brief:` trailer search. Nil (offline build, or a
// backend with no such search) and an error are both could-not-check, and HOLD the dispatch.
var lookupBriefChanges func(repo, id string) ([]deskkit.PRRef, error)

// briefIDFromItem reduces a dispatch item key to the brief id `<stream>/<NN>` a PR's `Brief:`
// trailer carries, so the two can be compared. It accepts every item-key form deskdispatch is
// handed:
//
//   - a repo-qualified plan key `<owner>/<name>:<stream>/<NN>` — the `<repo>:` prefix is dropped;
//   - a slash plan key `<stream>/<NN>` — returned as-is;
//   - a claim key `<short>--<stream>--<NN>` (or `<repo>--<stream>--<NN>`) — the `--` segments are
//     split and the LAST TWO (stream, NN) are joined by `/`, so a stream carrying single dashes
//     survives, matching claimKeyFor's own `/`→`--` mapping in reverse.
//
// It returns "" when the key does not reduce to a `<stream>/<NN>` (e.g. an `issue-<NN>` placeholder
// carries an `Issue:` link, not a `Brief:` one, and a bare `item-1` names no brief) — the caller
// treats an empty id as "nothing to reconcile" and does not apply the check.
func briefIDFromItem(item string) string {
	s := strings.TrimSpace(item)
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return ""
	}
	if strings.Contains(s, "/") {
		return s
	}
	if strings.Contains(s, "--") {
		parts := strings.Split(s, "--")
		if len(parts) >= 2 {
			stream := parts[len(parts)-2]
			num := parts[len(parts)-1]
			if stream != "" && num != "" {
				return stream + "/" + num
			}
		}
	}
	return ""
}

// siblingPhantomsFn is the SEAM for the board-side measurement of a sibling-repo merge — the
// stream's `phantoms` verb, owned by a separate brief and NOT implemented here. When wired, a
// CROSS-REPO fresh dispatch (the deliverable lands outside the tracking repo) asks it whether the
// tracking repo's home row already has a merged sibling change; a non-empty answer is refused like
// any other phantom. It is nil in this build (no such verb ships yet), so a cross-repo dispatch is
// reconciled against the DELIVERABLE repo's own PRs by `Brief:` trailer only — which is exactly
// where a cross-repo worker's PR lands, and so the case this check can already see.
var siblingPhantomsFn func(trackingRoot, briefID string) (prRef string, err error)

// phantomFollowUp is what the check hands back when the dispatch must move off a MERGED PR's branch:
// the merged PR it follows up. pr==0 means the dispatch proceeds as an ordinary fresh one. partial
// marks a FRESH dispatch whose only merged PRs are declared `covers: partial` deliveries (#8364):
// it continues the brief rather than reworking a failed verdict, but it still takes a new branch.
type phantomFollowUp struct {
	pr      int
	partial bool
}

// representingPRs splits the PRs that represent briefID (by `Brief:` trailer, via deskkit's own
// reduction) into OPEN and MERGED numbers, in list order.
//
// Under --cross-repo (xrLink set) the `Brief:` match is KEPT, deliberately: a brief whose files:
// list tags --repo can already have been delivered there through the tag path, whose PR is opened
// with `deskpr create --root <tracking>` and so carries `Brief: <stream>/<NN>` naming this same
// home brief. --cross-repo does not refuse a tagged brief, so dropping that match would let it
// spawn a duplicate. The cost is a refusal when an unrelated LOCAL brief shares the stream/NN —
// the fail-closed direction, and the refusal names the PR it matched.
func representingPRs(briefID, xrLink string, prs []deskkit.PRRef) (open, merged []int) {
	for _, pr := range prs {
		rp, ok := deskkit.RepresentedBriefPRs([]deskkit.PRRef{pr})[strings.ToLower(strings.TrimSpace(briefID))]
		if !ok && xrLink != "" {
			rp, ok = crossRepoRepresents(pr, xrLink)
		}
		if !ok {
			continue
		}
		if rp.Merged {
			merged = append(merged, rp.Number)
		} else {
			open = append(open, rp.Number)
		}
	}
	return open, merged
}

// crossRepoRepresents reports whether an OPEN or MERGED pr links the --cross-repo brief xrLink
// (`<alias>:<stream>/<NN>`) with a `Cross-repo-brief:` trailer (medici-finance/assay#2748). Such a
// PR carries no `Brief:` line, so without this read a second --cross-repo dispatch would spawn a
// duplicate. The match is on the WHOLE value, alias included: the same stream/NN homed elsewhere
// is a different brief. A body whose trailer set does not parse names nothing.
func crossRepoRepresents(pr deskkit.PRRef, xrLink string) (deskkit.RepresentedPR, bool) {
	state := strings.ToUpper(strings.TrimSpace(pr.State))
	if state != "OPEN" && state != "MERGED" {
		return deskkit.RepresentedPR{}, false
	}
	trs, err := deskkit.ParseTrailers([]byte(pr.Body))
	if err != nil {
		return deskkit.RepresentedPR{}, false
	}
	for _, t := range trs {
		if t.Kind == deskkit.TrailerCrossRepoBrief && validCrossLink(t.Value) && validCrossLink(xrLink) && t.Value == xrLink {
			return deskkit.RepresentedPR{Number: pr.Number, Merged: state == "MERGED"}, true
		}
	}
	return deskkit.RepresentedPR{}, false
}

// phantomCheck refuses a fresh worker dispatch whose brief already has an OPEN or MERGED PR. It is a
// no-op for anything that is not a fresh implementation dispatch, for an item that does not reduce to
// a brief id, and when no PR-list transport is wired (the offline reference build).
//
// THE REWORK SHAPE. A row awaiting implementer rework (implemented, last verdict FAIL) whose PR is
// already MERGED is not a phantom and not a resume: the merged branch is DONE and must never be
// re-cut or pushed again. With --rework such a dispatch comes back as a FOLLOW-UP (the merged PR's
// number), and the caller moves the worktree onto a NEW branch. Without --rework a MERGED PR is
// still refused — but the message says "delivered", never "resume", because a merged PR cannot be
// resumed.
func phantomCheck(o dispatchOpts, repo string) (phantomFollowUp, error) {
	return phantomCheckFor(o, repo, deliverable{})
}

// phantomCheckFor is phantomCheck for a resolved deliverable: under --cross-repo
// (medici-finance/assay#2748) the representing PR links the brief with `Cross-repo-brief:` rather
// than `Brief:`, so that exact link is read as well.
func phantomCheckFor(o dispatchOpts, repo string, dl deliverable) (phantomFollowUp, error) {
	var none phantomFollowUp
	if o.kit != "worker" || o.pr != 0 {
		return none, nil
	}
	if listRepresentedPRs == nil {
		return none, nil
	}
	if issue, err := dispatchIssue(o, repo); err != nil {
		return none, deskkit.Unverifiable(fmt.Sprintf("step %s: could not resolve the source issue (%v); nothing claimed", stepClaimAcquire, err), err)
	} else if issue.Number > 0 {
		index := deskkit.IssuePRIndex{List: listRepresentedPRs, Lookup: lookupBriefChanges, Files: listPRFiles}
		pr, err := index.Match(issue)
		if err != nil {
			return none, deskkit.Unverifiable(fmt.Sprintf("step %s: could not check existing PRs for %s#%d; nothing claimed: %v", stepClaimAcquire, issue.Repo, issue.Number, err), err)
		}
		if pr.Number > 0 {
			if pr.Merged && o.rework {
				return phantomFollowUp{pr: pr.Number}, nil
			}
			return none, deskkit.Refused("step " + stepClaimAcquire + ": " + issue.Representation(pr) + "; nothing claimed")
		}
		return none, nil
	}
	briefID := briefIDFromItem(o.item)
	if briefID == "" {
		return none, nil
	}
	prs, incomplete, err := listRepresentedPRs(repo)
	if err != nil {
		return none, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: could not read %s's open+merged PRs to check whether %s already has one (%v). "+
				"Could-not-check is not no-PR-exists, so the dispatch is HELD rather than risk spending a "+
				"worker on a phantom row — nothing was claimed; retry.",
			stepClaimAcquire, repo, briefID, err), err)
	}
	// A PR that only AUTHORED the brief is not its delivery (authoring.go). The drop runs BEFORE
	// representingPRs so a --rework dispatch can never follow up an authoring PR.
	if prs, err = dropBriefAuthoringPRs(repo, briefID, prs); err != nil {
		return none, err
	}
	// A --cross-repo dispatch's PR links the brief with Cross-repo-brief:, so that link is read too.
	xrLink, matchedOn := "", "`Brief: "+briefID+"`"
	if dl.crossRepoBrief {
		xrLink = strings.TrimPrefix(dl.crossRepoTrailer(o.item), "Cross-repo-brief: ")
		matchedOn += " or `Cross-repo-brief: " + xrLink + "`"
	}
	open, merged := representingPRs(briefID, xrLink, prs)
	if len(open) == 0 && len(merged) == 0 && incomplete {
		if open, merged, err = lookUpPastWindow(repo, briefID, xrLink); err != nil {
			return none, err
		}
	}
	if len(open) > 0 {
		n := open[0]
		return none, deskkit.Refused(fmt.Sprintf(
			"step %s: %s is already represented by OPEN %s#%d — matched on that PR's %s trailer, not "+
				"on a branch name, so a branch spelled differently from this verb's derived `feat/%s` cannot "+
				"hide it. Dispatching would spawn a worker that re-derives the PR already exists and returns no "+
				"new work. Resume the PR (--pr %d) or close it; do not fresh-dispatch over it.",
			stepClaimAcquire, briefID, repo, n, matchedOn, sanitizeSegment(o.item), n))
	}
	// A MERGED PR the brief's own `delivery:` list declares `covers: partial` is work in progress,
	// not the brief's delivery (#6751) — statusgen's reading, which keeps the row on Next-up. A fresh
	// dispatch sets such PRs aside; --rework keeps them, so its follow-up branch still moves off the
	// newest merged branch's name.
	//
	// A fresh dispatch admitted ONLY because every merged PR was set aside is still a follow-up of
	// the newest one (#8364): that PR's head is typically the derived `feat/<item>` branch, which is
	// merged history and must never be re-cut, so the worktree moves onto a follow-up branch the way
	// --rework's does. A merged PR that is NOT set aside still refuses below.
	if !o.rework {
		kept := dropDeclaredPartialMerges(o, repo, briefID, merged)
		if len(kept) == 0 && len(merged) > 0 {
			return phantomFollowUp{pr: newestPR(merged), partial: true}, nil
		}
		merged = kept
	}
	if len(merged) > 0 {
		n := newestPR(merged) // the newest merged PR is the one a follow-up follows
		if o.rework {
			return phantomFollowUp{pr: n}, nil
		}
		short := deskkit.RepoShortLabel(repo)
		return none, deskkit.Refused(fmt.Sprintf(
			"step %s: %s is already DELIVERED by %s#%d (MERGED) — matched on that PR's %s trailer, not "+
				"on a branch name. A merged PR cannot be resumed and its branch must never be re-cut. If the row "+
				"awaits implementer REWORK (last verdict FAIL), re-dispatch with --rework: it becomes a FOLLOW-UP "+
				"on a new branch. Otherwise any further fix is NOT this brief's rework: file it as a fresh issue "+
				"and dispatch that issue's key (`%s--issue-<N>`, PR trailer `Issue: #<N>`) — never fresh-dispatch "+
				"the brief key %s.",
			stepClaimAcquire, briefID, repo, n, matchedOn, short, briefID))
	}
	return none, nil
}

// newestPR returns the highest PR number in prs (which is non-empty).
func newestPR(prs []int) int {
	n := prs[0]
	for _, m := range prs {
		if m > n {
			n = m
		}
	}
	return n
}

// lookUpPastWindow answers the phantom question for a brief the INCOMPLETE window did not
// represent: absence from a truncated list is could-not-check (#5853), so the brief is looked up by
// its trailer instead. Under --cross-repo the `Cross-repo-brief:` value is looked up as well. The
// hits go through the same authoring drop and the same reduction as the window, so a body that
// merely mentions the phrase names nothing. No lookup, or one that failed, HOLDS the dispatch.
func lookUpPastWindow(repo, briefID, xrLink string) (open, merged []int, err error) {
	ids := []string{briefID}
	if xrLink != "" {
		ids = append(ids, xrLink)
	}
	var hits []deskkit.PRRef
	seen := map[int]bool{}
	for _, id := range ids {
		var got []deskkit.PRRef
		lerr := fmt.Errorf("no `Brief:` trailer lookup is wired for this forge")
		if lookupBriefChanges != nil {
			got, lerr = lookupBriefChanges(repo, id)
		}
		if lerr != nil {
			return nil, nil, deskkit.Unverifiable(fmt.Sprintf(
				"step %s: %s holds more open+merged changes than the phantom check's window, %s is not in "+
					"that window, and the lookup by its trailer (%s) could not run (%v). Absence from an "+
					"incomplete list is could-not-check, not no-PR-exists, so the dispatch is HELD — nothing "+
					"was claimed; retry.", stepClaimAcquire, repo, briefID, id, lerr), lerr)
		}
		for _, pr := range got {
			if !seen[pr.Number] {
				seen[pr.Number] = true
				hits = append(hits, pr)
			}
		}
	}
	if hits, err = dropBriefAuthoringPRs(repo, briefID, hits); err != nil {
		return nil, nil, err
	}
	open, merged = representingPRs(briefID, xrLink, hits)
	return open, merged, nil
}

// dropDeclaredPartialMerges returns merged without the PR numbers the brief's `delivery:` list
// declares `covers: partial` for repo (deskkit.DeclaredPartialDeliveries, resolved through the
// graph-repos.yaml of the tree that holds the brief). The brief is --brief, or with none the one the
// item key names (the caller passes plan.sourceOpts). The file must be the dispatched item's own brief:
// its frontmatter `brief:` id is compared with briefID inside DeclaredPartialDeliveries, so a --brief
// file naming a different brief, or naming none, relaxes nothing. No brief at all, an unreadable
// brief, an id that does not match, or a partial claim that cannot be resolved sets nothing aside —
// the refusal stands, as before #6751 — and the could-not-check reason is disclosed on stderr.
func dropDeclaredPartialMerges(o dispatchOpts, repo, briefID string, merged []int) []int {
	if len(merged) == 0 || strings.TrimSpace(o.brief) == "" {
		return merged
	}
	raw, err := os.ReadFile(o.brief)
	if err != nil {
		return merged
	}
	nums, why := deskkit.DeclaredPartialDeliveries(string(raw), briefID, repo, deskkit.LoadDeliveryAliases(briefTreeRoot(o)))
	if why != "" {
		fmt.Fprintf(os.Stderr, "deskdispatch: NOTICE — %s's delivery: list could not be read with certainty (%s); "+
			"no merged PR is set aside as a partial delivery (could-not-check, not a pass)\n", briefID, why)
		return merged
	}
	if len(nums) == 0 {
		return merged
	}
	kept := make([]int, 0, len(merged))
	for _, n := range merged {
		if nums[n] {
			fmt.Fprintf(os.Stderr, "deskdispatch: NOTICE — %s#%d names %s in its `Brief:` trailer, but the brief's "+
				"delivery: list declares it a partial delivery, so it is work in progress, not the brief's delivery\n",
				repo, n, briefID)
			continue
		}
		kept = append(kept, n)
	}
	return kept
}

// briefTreeRoot is the checkout that holds the --brief file: the directory above its
// docs/streams/, else --root.
func briefTreeRoot(o dispatchOpts) string {
	p := filepath.ToSlash(o.brief)
	if i := strings.LastIndex(p, "/docs/streams/"); i > 0 {
		return filepath.FromSlash(p[:i])
	}
	return o.root
}

// applyFollowUp turns the plan into a FOLLOW-UP of merged PR pr: the default branch moves to a new
// name keyed on that PR, so the worktree is never cut under the merged branch's name. An explicit
// --branch equal to the conventional `feat/<item>` is refused — that is the merged work's own name,
// and re-cutting it at main's tip is exactly the duplicate this path exists to stop.
func (p *dispatchPlan) applyFollowUp(o dispatchOpts, f phantomFollowUp) error {
	conventional := "feat/" + sanitizeSegment(o.item)
	if strings.TrimSpace(o.branch) == "" {
		p.branch = fmt.Sprintf("%s-followup-%d", conventional, f.pr)
	} else if p.branch == conventional {
		return deskkit.Refused(fmt.Sprintf(
			"step %s: --branch %s is the conventional branch of a brief with merged #%d — a "+
				"follow-up goes on a NEW branch. Omit --branch (the follow-up branch is derived) or name "+
				"a new one.", stepWorktreeCreate, p.branch, f.pr))
	}
	if !branchNameRe.MatchString(p.branch) {
		return deskkit.Refused(fmt.Sprintf("step %s: follow-up branch %q is not a plain branch name.",
			stepWorktreeCreate, p.branch))
	}
	p.followUpOf = f.pr
	p.followUpPartial = f.partial
	return nil
}

// Validate each original spelling before comparing; EqualFold could turn a
// strict-refused alias into a duplicate-dispatch authorization observation.
func validCrossLink(value string) bool {
	_, _, _, ok := deskkit.SplitCrossRepoBriefTrailer(value)
	return ok
}

// Issue-only dispatch has an explicit target repo. A board-shaped key can instead
// name a placeholder whose source issue lives outside the board checkout.
func dispatchIssue(o dispatchOpts, repo string) (deskkit.DispatchIssue, error) {
	item := strings.TrimSpace(o.item)
	_, stem, claimed := strings.Cut(item, "--")
	if !claimed {
		stem = item
	}
	n := deskkit.PlaceholderIssueNumber(stem)
	if n > 0 && stem == fmt.Sprintf("issue-%d", n) && !strings.Contains(item, "/") {
		if o.brief == "" {
			return deskkit.DispatchIssue{Repo: repo, Number: n}, nil
		}
		name := strings.TrimSuffix(filepath.Base(o.brief), ".md")
		if deskkit.PlaceholderIssueNumber(name) != n {
			return deskkit.DispatchIssue{}, fmt.Errorf("issue %d and placeholder filename %s disagree", n, name)
		}
		item = filepath.Base(filepath.Dir(o.brief)) + "/" + name
	} else {
		item = briefIDFromItem(item)
	}
	ref, err := deskkit.DispatchPlaceholder(briefTreeRoot(o), repo, item)
	if err == nil && ref.Number > 0 && !strings.EqualFold(ref.Repo, repo) {
		return deskkit.DispatchIssue{}, fmt.Errorf("placeholder names %s#%d; target repo %s differs", ref.Repo, ref.Number, repo)
	}
	return ref, err
}
