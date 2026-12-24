package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/admission"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// A fresh dispatch must not start work that a pull request already carries.

// recentChanges lists the open and merged pull requests of a repository.
func recentChanges(slug string) (*forge.ChangeList, error) {
	f, repo, err := openForge(slug, dispatcherRole)
	if err != nil {
		return nil, err
	}
	list, err := f.ListChanges(repo, forge.ChangeStates{Open: true, Merged: true})
	if err == nil && list.Incomplete {
		note("NOTICE — %s has more open+merged changes than the "+
			"phantom check's recent-window ceiling; a brief the window does not represent is looked "+
			"up by its `Brief:` trailer", slug)
	}
	return list, err
}

func changesNaming(slug, id string) ([]forge.IssueSearchResult, error) {
	f, repo, err := openForge(slug, dispatcherRole)
	if err != nil {
		return nil, err
	}
	search := forge.ChangesByBrief(f)
	if search == nil {
		return nil, errors.New("this forge backend has no `Brief:` trailer search")
	}
	return search(repo, id)
}

// sourceIssue is the issue that an item stands for, by its key or by the placeholder brief it names. Number 0 is none.
func (o *options) sourceIssue(repo string) (admission.Issue, error) {
	item := strings.TrimSpace(o.item)
	_, stem, keyed := strings.Cut(item, "--")
	if !keyed {
		stem = item
	}
	if n := admission.PlaceholderNumber(stem); n > 0 && stem == fmt.Sprintf("issue-%d", n) && !strings.Contains(item, "/") {
		if o.brief == "" {
			return admission.Issue{Repo: repo, Number: n}, nil
		}
		name := strings.TrimSuffix(filepath.Base(o.brief), ".md")
		if admission.PlaceholderNumber(name) != n {
			return admission.Issue{}, fmt.Errorf("issue %d and placeholder filename %s disagree", n, name)
		}
		item = filepath.Base(filepath.Dir(o.brief)) + "/" + name
	} else {
		item = briefID(item)
	}
	i, err := admission.Placeholder(o.briefTree(), repo, item)
	if err == nil && i.Number > 0 && !strings.EqualFold(i.Repo, repo) {
		return admission.Issue{}, fmt.Errorf("placeholder names %s#%d; target repo %s differs", i.Repo, i.Number, repo)
	}
	return i, err
}

// briefTree is the checkout that a brief lies in.
func (o *options) briefTree() string {
	p := filepath.ToSlash(o.brief)
	if i := strings.LastIndex(p, "/docs/streams/"); i > 0 {
		return filepath.FromSlash(p[:i])
	}
	return o.root
}

// carriers are the pull requests that name a brief in a trailer.
type carriers struct {
	repo, id, cross string // cross is the brief's name in another repository's trailer
	authored        map[int]bool
	open, merged    []int
}

// take adds a pull request if it names the brief and did more than write the brief down.
func (c *carriers) take(n int, state, body string) error {
	state = strings.ToUpper(strings.TrimSpace(state))
	trailers, err := workref.ParseTrailers(body)
	if err != nil || state != "OPEN" && state != "MERGED" {
		return nil
	}
	local, cross := false, false
	for _, t := range trailers {
		local = local || t.Kind == workref.TrailerBrief && workref.CanonicalBriefID(t.Value) == strings.ToLower(c.id)
		if t.Kind == workref.TrailerCrossRepoBrief && c.cross != "" && t.Value == c.cross {
			_, _, _, ok := workref.SplitCrossRepoBrief(c.cross)
			cross = cross || ok
		}
	}
	if local {
		if only, err := c.onlyAuthored(n); err != nil || only {
			return err
		}
	}
	if (local || cross) && state == "MERGED" {
		c.merged = append(c.merged, n)
	} else if local || cross {
		c.open = append(c.open, n)
	}
	return nil
}

func (c *carriers) onlyAuthored(n int) (bool, error) {
	f, repo, err := openForge(c.repo, dispatcherRole)
	var files []forge.ChangedFile
	if err == nil {
		_, files, err = forge.CompleteFiles(f, repo, n)
	}
	if err != nil {
		return false, unsure(stepClaim, err, "%s#%d carries a `Brief: %s` trailer, but its changed files could not be read to tell "+
			"whether it DELIVERED %s or only AUTHORED it (%v). Could-not-check is neither answer, so the "+
			"dispatch is HELD — nothing was claimed; retry.", c.repo, n, c.id, c.id, err)
	}
	only := change.AuthoringOnly(strings.ToLower(c.id), files)
	if only {
		note("NOTICE — %s#%d names %s in its `Brief:` trailer but only "+
			"AUTHORED it (it adds the brief's file and touches only stream board READMEs, brief files and "+
			"changelog fragments), so it is not counted as the brief's delivery", c.repo, n, c.id)
	}
	return only, nil
}

// lookUp searches for the brief by name when the recent changes do not hold it and are not all there are.
func (c *carriers) lookUp() error {
	ids := []string{c.id}
	if c.cross != "" {
		ids = append(ids, c.cross)
	}
	seen := map[int]bool{}
	var hits []forge.IssueSearchResult
	for _, id := range ids {
		got, err := changesNaming(c.repo, id)
		if err != nil {
			return unsure(stepClaim, err, "%s holds more open+merged changes than the phantom check's window, %s is not in "+
				"that window, and the lookup by its trailer (%s) could not run (%v). Absence from an "+
				"incomplete list is could-not-check, not no-PR-exists, so the dispatch is HELD — nothing "+
				"was claimed; retry.", c.repo, c.id, id, err)
		}
		for _, pr := range got {
			if !seen[pr.Number] {
				seen[pr.Number] = true
				hits = append(hits, pr)
			}
		}
	}
	for _, pr := range hits {
		if err := c.take(pr.Number, pr.State, pr.Body); err != nil {
			return err
		}
	}
	return nil
}

// phantom refuses work that is already under way or done. It finds the merged change that this work follows up, if any.
func (p *plan) phantom(o *options) error {
	if o.kit != "worker" || o.pr != 0 {
		return nil
	}
	issue, err := o.sourceIssue(p.repo)
	if err != nil {
		return unsure(stepClaim, err, "could not resolve the source issue (%v); nothing claimed", err)
	}
	if issue.Number > 0 {
		index := admission.Carriers{Window: recentChanges, Search: changesNaming}
		n, merged, why, err := index.Check(issue)
		if err != nil {
			return unsure(stepClaim, err, "could not check existing PRs for %s#%d; nothing claimed: %v", issue.Repo, issue.Number, err)
		}
		if n > 0 && merged && o.rework {
			return p.follow(o, n)
		} else if n > 0 {
			return refuse(stepClaim, "%s; nothing claimed", why)
		}
		return nil
	}
	c := carriers{repo: p.repo, id: briefID(o.item)}
	if c.id == "" {
		return nil
	}
	list, err := recentChanges(p.repo)
	if err != nil {
		return unsure(stepClaim, err, "could not read %s's open+merged PRs to check whether %s already has one (%v). "+
			"Could-not-check is not no-PR-exists, so the dispatch is HELD rather than risk spending a "+
			"worker on a phantom row — nothing was claimed; retry.", p.repo, c.id, err)
	}
	matched := "`Brief: " + c.id + "`"
	if p.dl.crossBrief {
		c.cross = p.dl.trailer(o.item)
		matched += " or `Cross-repo-brief: " + c.cross + "`"
	}
	for _, pr := range list.Changes {
		if err := c.take(pr.Number, pr.State, pr.Body); err != nil {
			return err
		}
	}
	if len(c.open)+len(c.merged) == 0 && list.Incomplete {
		if err := c.lookUp(); err != nil {
			return err
		}
	}
	if len(c.open) > 0 {
		n := c.open[0]
		return refuse(stepClaim, "%s is already represented by OPEN %s#%d — matched on that PR's %s trailer, not "+
			"on a branch name, so a branch spelled differently from this verb's derived `feat/%s` cannot "+
			"hide it. Dispatching would spawn a worker that re-derives the PR already exists and returns no "+
			"new work. Resume the PR (--pr %d) or close it; do not fresh-dispatch over it.",
			c.id, p.repo, n, matched, segment(o.item), n)
	}
	if len(c.merged) == 0 {
		return nil
	}
	if o.rework {
		return p.follow(o, slices.Max(c.merged))
	}
	whole := o.dropPartial(c)
	if len(whole) == 0 {
		p.partial = true
		return p.follow(o, slices.Max(c.merged))
	}
	n := slices.Max(whole)
	return refuse(stepClaim, "%s is already DELIVERED by %s#%d (MERGED) — matched on that PR's %s trailer, not "+
		"on a branch name. A merged PR cannot be resumed and its branch must never be re-cut. If the row "+
		"awaits implementer REWORK (last verdict FAIL), re-dispatch with --rework: it becomes a FOLLOW-UP "+
		"on a new branch. Otherwise any further fix is NOT this brief's rework: file it as a fresh issue "+
		"and dispatch that issue's key (`%s--issue-<N>`, PR trailer `Issue: #<N>`) — never fresh-dispatch "+
		"the brief key %s.", c.id, p.repo, n, matched, kit.RepoShortLabel(p.repo), c.id)
}

// dropPartial leaves out the merged changes that the brief itself declares to be a part of its work.
func (o *options) dropPartial(c carriers) []int {
	if strings.TrimSpace(o.brief) == "" || !readable(o.brief) {
		return c.merged
	}
	partial, err := admission.Partial(o.briefTree(), o.readBrief(), c.id, c.repo)
	if err != nil {
		note("NOTICE — %s's delivery: list could not be read with certainty (%s); "+
			"no merged PR is set aside as a partial delivery (could-not-check, not a pass)", c.id, err)
		return c.merged
	}
	return slices.DeleteFunc(slices.Clone(c.merged), func(n int) bool {
		if partial[n] {
			note("NOTICE — %s#%d names %s in its `Brief:` trailer, but the brief's "+
				"delivery: list declares it a partial delivery, so it is work in progress, not the brief's delivery", c.repo, n, c.id)
		}
		return partial[n]
	})
}

// follow puts work that follows a merged change on a branch of its own.
func (p *plan) follow(o *options, n int) error {
	usual := "feat/" + segment(o.item)
	if strings.TrimSpace(o.branch) == "" {
		p.branch = fmt.Sprintf("%s-followup-%d", usual, n)
	} else if p.branch == usual {
		return refuse(stepWorktree, "--branch %s is the conventional branch of a brief with merged #%d — a "+
			"follow-up goes on a NEW branch. Omit --branch (the follow-up branch is derived) or name a new one.", p.branch, n)
	}
	if !branchName.MatchString(p.branch) {
		return refuse(stepWorktree, "follow-up branch %q is not a plain branch name.", p.branch)
	}
	p.followUp = n
	return nil
}
