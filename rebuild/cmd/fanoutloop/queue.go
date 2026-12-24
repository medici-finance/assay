package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/admission"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/repair"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// queue is what the plan offers, and every row it does not offer with the reason.
type queue struct {
	root, sha string
	repo      string // the one whose pull requests show what is already under way
	issues    admission.Carriers
	carried   []carriedHold

	held       error // why no row could be checked against the pull requests
	issueHolds []string
	landed     []string
	unchecked  []string
	rework     []string
	withheld   []string
	holds      []string
	inboxHeld  string
	inboxHolds []string
}

func connect(slug string) (forge.Forge, forge.Repo, error) {
	repo := forge.RepoOf(slug)
	role, _, err := cred.SessionRole("fanoutloop")
	if err != nil {
		return nil, repo, err
	}
	f, _, err := forge.Open(repo, role)
	return f, repo, err
}

// repoOf names the repository of the checkout: a configured root, or else its origin.
func repoOf(root string) (string, error) {
	if abs, err := filepath.Abs(root); err == nil {
		roots, _ := kit.Roots()
		for _, r := range roots {
			if at, err := filepath.Abs(r.Path); err == nil && at == abs {
				return r.Repo, nil
			}
		}
	}
	if slug, err := forge.OriginSlug(cmp.Or(root, ".")); err == nil {
		return slug, nil
	}
	return "", fmt.Errorf("could not resolve the repo for --root %q (not a configured DESK_ROOTS root, and no origin remote resolved) — "+
		"pass --repo <owner>/<name>", root)
}

// read collects the queue in the order it is offered: inbox issues, pull requests to resume, rework, repairs, fresh briefs.
func (q *queue) read(repo string) ([]item, error) {
	q.issues = admission.Carriers{Window: q.recentChanges, Search: searchChanges}
	var under map[string]carrier
	if q.repo = strings.TrimSpace(repo); q.repo == "" {
		q.repo, q.held = repoOf(q.root)
	}
	if q.held == nil {
		under, q.held = q.underWay()
	}

	rework, err := q.rows(awaitingRework)
	if err != nil {
		return nil, err
	}
	var resumes, reworks, fresh []item
	for _, r := range rework {
		if pr := q.offer(r, under, true); pr == nil {
			reworks = append(reworks, q.briefItem(r, kindRework))
		}
	}
	repairs, err := q.repairs()
	if err != nil {
		return nil, err
	}
	rows, err := q.rows(nextUp)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if isReviewRequest(r) {
			continue
		}
		switch pr := q.offer(r, under, false); {
		case pr == nil:
			fresh = append(fresh, q.briefItem(r, kindBrief))
		case pr.merged:
			q.landed = append(q.landed, fmt.Sprintf("%s — merged PR #%d (%s)", r.id(), pr.number, q.landedStep(r)))
		case pr.number != 0:
			resumes = append(resumes, item{id: fmt.Sprintf("resume:pr-%d", pr.number), kind: kindResume, number: pr.number,
				findings: fmt.Sprintf("brief %s already has an OPEN PR (#%d) — resume it rather than fresh-dispatch "+
					"(the board row lagged the forge, #1339)", r.id(), pr.number)})
		}
	}
	return q.applyHolds(slices.Concat(q.inbox(), resumes, reworks, repairs, fresh)), nil
}

// offer is nil when a row is free to be worked on. Otherwise it gives the pull request that carries the row, or an empty one
// when the row was put on one of the lists of what is held.
func (q *queue) offer(r row, under map[string]carrier, isRework bool) *carrier {
	none := &carrier{}
	if q.held != nil {
		return none
	}
	if withheld(r) {
		if isRework && in(r.status, delivered) {
			next := r.next
			if next == "" || next == "—" {
				next = "could-not-check (the board row names no next act)"
			}
			q.rework = append(q.rework, fmt.Sprintf("%s — status %s; next act: %s", r.id(), r.status, next))
		} else {
			why := "held at this status"
			if in(r.status, delivered) {
				why = "delivered: verify-desk queue"
			} else if in(r.status, []string{"done"}) {
				why = "done: nothing owed"
			}
			q.withheld = append(q.withheld, fmt.Sprintf("%s — status %s (%s)", r.id(), r.status, why))
		}
		return none
	}
	if why, unknown := q.issues.Hold(q.root, q.repo, r.id()); unknown {
		q.unchecked = append(q.unchecked, r.id()+" — "+why)
		return none
	} else if why != "" {
		q.issueHolds = append(q.issueHolds, r.id()+": "+why)
		return none
	}
	pr, ok := under[strings.ToLower(r.id())]
	if !ok {
		return nil
	}
	if pr.unknown != "" {
		q.unchecked = append(q.unchecked, r.id()+" — "+pr.unknown)
		return none
	}
	return &pr
}

func withheld(r row) bool { return strings.TrimSpace(r.status) != "" && !in(r.status, open) }

// isReviewRequest finds the rows that are for the review desk.
func isReviewRequest(r row) bool {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(r.title)), "review-request")
	return ok && (rest == "" || rest[0] == ':' || rest[0] == ' ')
}

func (q *queue) briefItem(r row, kind string) item {
	return item{id: r.id(), kind: kind, sha: q.sha, brief: r.brief, scopes: r.brief.scopes}
}

// repairs are the repairs that no worker holds.
func (q *queue) repairs() (items []item, err error) {
	roots, err := kit.Roots()
	if err != nil || len(roots) == 0 {
		roots = []kit.Root{{Path: q.root}}
	}
	owed, err := repair.Load(roots)
	if err != nil {
		return nil, err
	}
	for _, o := range owed {
		if !o.Assignable(time.Now()) {
			continue
		}
		it := item{id: o.ID, kind: kindRework, owed: &o, brief: owedBrief(o.Brief, roots)}
		it.scopes = it.brief.scopes
		items = append(items, it)
	}
	return items, nil
}

// owedBrief reads the brief of a repair from the first root that has it.
func owedBrief(id string, roots []kit.Root) (b brief) {
	slash := strings.LastIndex(strings.TrimSpace(id), "/")
	if slash <= 0 || slash == len(id)-1 {
		return b
	}
	for _, r := range roots {
		if b = readBrief(r.Path, id[:slash], id[slash+1:]); b.path != "" {
			break
		}
	}
	return b
}

// carriedHold keeps an item back while the decision it waits for is open.
type carriedHold struct {
	item string
	slug string
	at   int
}

func (q *queue) carryHold(v string) error {
	it, ref, ok := strings.Cut(v, "=")
	it = strings.TrimSpace(it)
	if !ok || it == "" {
		return fmt.Errorf("--decision-hold %q is not <item>=<owner/name>#<N>", v)
	}
	slug, num, _ := strings.Cut(strings.TrimSpace(ref), "#")
	n, err := strconv.Atoi(num)
	if err != nil || n <= 0 || strings.HasPrefix(num, "+") || !kit.ValidRepoSlug(slug) {
		return fmt.Errorf("--decision-hold %q: issue reference %q is not owner/name#N", v, ref)
	}
	q.carried = append(q.carried, carriedHold{it, slug, n})
	return nil
}

// decision reads the state of a hold: lifted, live or unknown.
func (h carriedHold) decision() (state, why string) {
	at := fmt.Sprintf("decision issue %s#%d", h.slug, h.at)
	f, repo, err := connect(h.slug)
	if err != nil {
		return "unknown", fmt.Sprintf("%s could not be read: %v", at, err)
	}
	issue, err := f.GetIssue(repo, h.at)
	if err != nil {
		return "unknown", fmt.Sprintf("%s could not be read: %v", at, err)
	}
	if issue.IsPullRequest {
		return "unknown", fmt.Sprintf("%s#%d is a change, not a decision issue", h.slug, h.at)
	}
	decided := slices.ContainsFunc(issue.Labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), "human-decided") })
	switch state := strings.ToLower(strings.TrimSpace(issue.State)); {
	case state == "open":
		return "live", at + " is open"
	case state == "closed" && decided:
		return "lifted", at + " is closed with human-decided"
	case state == "closed":
		return "live", at + " is closed without human-decided; a closed issue is not a lift by itself"
	}
	return "unknown", fmt.Sprintf("%s has unrecognised state %q", at, issue.State)
}

// holdKeys are the names a hold may give an item: its id, its claim key, and that key with the repository in front.
func (q *queue) holdKeys(it item) []string {
	key := strings.NewReplacer(":", "--", "/", "--")
	names := []string{it.id, key.Replace(it.id)}
	repo := q.repo
	if it.owed != nil && strings.TrimSpace(it.owed.Repo) != "" {
		repo = strings.TrimSpace(it.owed.Repo)
	}
	id := strings.TrimSpace(it.id)
	if repo != "" && !workref.Negotiated(id) && !strings.Contains(id, ":") && !strings.Contains(id, "--") {
		names = append(names, kit.RepoShortLabel(repo)+"--"+key.Replace(strings.Trim(id, "/")))
	}
	return names
}

// applyHolds takes out the items that a standing hold names.
func (q *queue) applyHolds(items []item) (kept []item) {
	out := make([]bool, len(items))
	for _, h := range q.carried {
		state, why := h.decision()
		matched := false
		for i, it := range items {
			names := func(key string) bool { return strings.ToLower(key) == strings.ToLower(h.item) }
			if state != "lifted" && slices.ContainsFunc(q.holdKeys(it), names) {
				out[i], matched = true, true
			}
		}
		line := "HOLD LIVE: %s — NOT dispatched (%s)"
		switch {
		case state == "lifted":
			line = "DROPPED HOLD: %s (lift met: %s)"
		case !matched:
			line = "HOLD UNMATCHED: %s — still standing (%s) but names NO item in this run's queue, so it " +
				"withheld nothing; check the <item> spelling (the DISPATCH item ID, its claim key, or its " +
				"repo-qualified claim key); an item not in this run's queue (in flight, withheld or landed) " +
				"also reads unmatched"
		case state == "unknown":
			line = "HOLD COULD-NOT-CHECK: %s — kept, NOT dispatched (%s)"
		}
		q.holds = append(q.holds, fmt.Sprintf(line, h.item, why))
	}
	for i, it := range items {
		if !out[i] {
			kept = append(kept, it)
		}
	}
	return kept
}
