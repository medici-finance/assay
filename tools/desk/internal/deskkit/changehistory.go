package deskkit

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// changehistory.go — every change of a repository, kept on this machine and brought up to date by
// each read.
//
// Which change names a brief or an issue is a question about all changes ever made. The planners
// asked it of the 500 most recently updated ones, twenty pages a run, and then sent one search
// for each brief those did not name. The search endpoint allows a few dozen requests a minute, so
// a long board held its last rows as could-not-check on every run (#8377).
//
// The forge moves a change's update time whenever its state or its body changes. So the whole
// list is walked once, and a later run reads the changes updated since the last one, newest
// first, back to where the last one ended: one request when little happened. Nothing kept is
// given out before the forge has answered this run, with this run's credential, and unless the
// kept changes agree in number with what the forge counts, open, merged and closed.
//
// The file is one of the kept lists (keptlists.go) and follows their rules: it is of one caller and
// of one repository by its id, it is read again whole keptWalkAgain after the last whole read began,
// each read looks back by keptOverlap, and it is deleted when the forge refuses the repository or
// once KeptAnswerMaxAge has passed since a run last used it. So an update that the forge serves
// later than keptOverlap, and that leaves the counts as they are, is missing for keptWalkAgain at most.
//
// What differs, and why:
//   - It is held to its end and not to a window, so a first read that was interrupted is kept and
//     goes on where it stopped: 4,700 changes are 96 requests.
//   - It may come from the repository under another name. Nothing in it says that name, where the
//     other lists say which change comes from a fork.
//   - It rests longer when it does not add up (changeHistoryRest).

const (
	changeHistoryPage = 2 * forgeListChangesPage
	// changeHistorySave is how many pages of the first walk may be lost to an interruption.
	changeHistorySave = 10
	// changeHistoryMax bounds each walk, in requests.
	changeHistoryMax = 2000
	// changeHistoryRest is how long a repository whose changes do not add up, even read afresh,
	// is left to the bounded read. The other kept lists rest for keptRest: to try one of them again
	// takes a few requests, and here it takes two reads of every change.
	changeHistoryRest = 24 * time.Hour

	ghChangeHistoryQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$by:IssueOrder!){repository(owner:$owner,name:$name){id pullRequests(first:$first,after:$after,orderBy:$by){pageInfo{hasNextPage endCursor} nodes{number state body updatedAt}} open:pullRequests(states:OPEN){totalCount} merged:pullRequests(states:MERGED){totalCount} closed:pullRequests(states:CLOSED){totalCount}}}`
)

// changeHistoryNotices is where a run says that it leaves a list to rest.
var changeHistoryNotices io.Writer = os.Stderr

type keptChange struct {
	Number    int       `json:"number"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// changeHistory is the kept list. Until Whole, it is a first walk that stopped at Cursor.
type changeHistory struct {
	keptFile
	RepoID  string       `json:"repoId"` // as the forge gives it; empty: nothing is read yet
	Walked  time.Time    `json:"walked"` // when the whole read began
	Whole   bool         `json:"whole"`
	Cursor  string       `json:"cursor,omitempty"`
	Since   time.Time    `json:"since"` // everything updated before this is in Changes as it was then
	Rest    time.Time    `json:"rest"`  // not to be read before this
	Changes []keptChange `json:"changes"`

	at    map[int]int
	dirty bool
}

// RepresentedPRHistory is RepresentedPRRefs over every open and merged change of the repository,
// where the backend and this machine can keep the list; incomplete is then false. In the order of
// the bounded read, the window's changes by update, and then the older ones, newest first and
// marked PastWindow, because a reader may look at them only when the window does not answer.
// Otherwise, and when the list cannot be proven whole, it is RepresentedPRRefs.
func RepresentedPRHistory(f Forge, repo ForgeRepo) (refs []PRRef, incomplete bool, err error) {
	g := githubPlanningBatchForge(f)
	if g == nil || !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(repo.Slug(), g.onlyRepo) {
		return RepresentedPRRefs(f, repo)
	}
	now := g.clock()
	h := loadChangeHistory(g, repo)
	if h == nil || now.Before(h.Rest) && h.Rest.Sub(now) <= changeHistoryRest {
		return RepresentedPRRefs(f, repo)
	}
	if age := now.Sub(h.Walked); age < 0 || age >= keptWalkAgain {
		h.reset(now)
	}
	err = g.readChangeHistory(repo, h)
	if errors.Is(err, errKeptMoved) {
		// Kept changes that do not add up are not repaired but read again, once.
		h.reset(now)
		if err = g.readChangeHistory(repo, h); errors.Is(err, errKeptMoved) {
			h.reset(now)
			h.Rest = now.Add(changeHistoryRest)
			_, _ = fmt.Fprintf(changeHistoryNotices, "desk-tools: WARNING: the kept list of %s's pull requests did not agree with GitHub twice, so it is not used until %s; until then only the last %d are read, and older ones are searched for one by one\n",
				repo.Slug(), h.Rest.UTC().Format(time.RFC3339), forgeListChangesWindow)
		}
	}
	if keptRefusal(err) {
		dropKept(g, repo)
		return RepresentedPRRefs(f, repo) // which says why, or can still be read
	}
	saveErr := h.save()
	switch {
	case IsForgeRateLimited(err):
		return nil, false, err
	case err != nil || saveErr != nil && !h.Whole:
		return RepresentedPRRefs(f, repo)
	}
	used := time.Now()
	_ = os.Chtimes(h.path, used, used) // used, also when nothing in it changed; if this fails it expires early
	return h.refs(), false, nil
}

func loadChangeHistory(g *GitHubForge, repo ForgeRepo) *changeHistory {
	f := g.keptFileOf(repo, "history")
	if f == nil {
		return nil
	}
	h := &changeHistory{}
	if !f.read(h, &h.keptFile) {
		h = &changeHistory{keptFile: *f}
	}
	h.at = make(map[int]int, len(h.Changes))
	for i, c := range h.Changes {
		h.at[c.Number] = i
	}
	return h
}

// reset makes h a list whose whole read begins now.
func (h *changeHistory) reset(now time.Time) {
	*h = changeHistory{keptFile: h.keptFile, Walked: now, at: map[int]int{}, dirty: true}
}

func (h *changeHistory) save() error {
	if !h.dirty {
		return nil
	}
	err := h.write(h)
	h.dirty = err != nil
	return err
}

// put keeps c unless it is older than what is kept, and reports whether it was news.
func (h *changeHistory) put(c keptChange) bool {
	i, ok := h.at[c.Number]
	switch {
	case !ok:
		h.at[c.Number] = len(h.Changes)
		h.Changes = append(h.Changes, c)
	case h.Changes[i] == c || c.UpdatedAt.Before(h.Changes[i].UpdatedAt):
		return false
	default:
		h.Changes[i] = c
	}
	h.dirty = true
	return true
}

func (h *changeHistory) refs() []PRRef {
	named := slices.DeleteFunc(slices.Clone(h.Changes), func(c keptChange) bool { return !prRepresents(c.State) })
	byNumber := func(a, b keptChange) int { return cmp.Compare(b.Number, a.Number) }
	slices.SortFunc(named, func(a, b keptChange) int { return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), byNumber(a, b)) })
	if len(named) > forgeListChangesWindow {
		slices.SortFunc(named[forgeListChangesWindow:], byNumber)
	}
	out := make([]PRRef, 0, len(named))
	for i, c := range named {
		out = append(out, PRRef{Number: c.Number, State: c.State, Body: c.Body, PastWindow: i >= forgeListChangesWindow})
	}
	return out
}

type changeCounts struct{ open, merged, closed int }

func (h *changeHistory) counts() (n changeCounts) {
	for _, c := range h.Changes {
		switch c.State {
		case "OPEN":
			n.open++
		case "MERGED":
			n.merged++
		case "CLOSED":
			n.closed++
		}
	}
	return n
}

type changeHistoryAnswer struct {
	page   pager.Page[keptChange]
	repoID string
	counts changeCounts
}

func (g *GitHubForge) changeHistoryPage(repo ForgeRepo, req pager.Request, field, direction string) (*changeHistoryAnswer, error) {
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "first": req.Size, "after": nil,
		"by": map[string]any{"field": field, "direction": direction}}
	if req.Cursor != "" {
		vars["after"] = req.Cursor
	}
	type count struct {
		TotalCount *int `json:"totalCount"`
	}
	var w struct {
		Data struct {
			Repository *struct {
				ID           string `json:"id"`
				PullRequests *struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []*struct {
						Number    int       `json:"number"`
						State     string    `json:"state"`
						Body      *string   `json:"body"`
						UpdatedAt time.Time `json:"updatedAt"`
					} `json:"nodes"`
				} `json:"pullRequests"`
				Open   count `json:"open"`
				Merged count `json:"merged"`
				Closed count `json:"closed"`
			} `json:"repository"`
		} `json:"data"`
		Errors []keptError `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghChangeHistoryQuery, "variables": vars}, &w); err != nil {
		return nil, err
	}
	if len(w.Errors) > 0 {
		return nil, w.Errors[0].as("change-history")
	}
	r := w.Data.Repository
	if r == nil || r.ID == "" || r.PullRequests == nil || r.Open.TotalCount == nil || r.Merged.TotalCount == nil || r.Closed.TotalCount == nil {
		return nil, Unverifiable("the change-history answer for "+repo.Slug()+" is incomplete", nil)
	}
	out := &changeHistoryAnswer{repoID: r.ID, counts: changeCounts{*r.Open.TotalCount, *r.Merged.TotalCount, *r.Closed.TotalCount}}
	out.page.More, out.page.Next = r.PullRequests.PageInfo.HasNextPage, r.PullRequests.PageInfo.EndCursor
	for _, n := range r.PullRequests.Nodes {
		if n == nil || n.Number <= 0 || n.Body == nil || n.UpdatedAt.IsZero() || n.State != "OPEN" && n.State != "MERGED" && n.State != "CLOSED" {
			return nil, Unverifiable("the change-history answer for "+repo.Slug()+" has an incomplete change", nil)
		}
		out.page.Items = append(out.page.Items, keptChange{Number: n.Number, State: n.State, Body: *n.Body, UpdatedAt: n.UpdatedAt.UTC()})
	}
	return out, nil
}

// walkChanges reads pages of h's repository in one order, from a cursor, until visit says stop.
func (g *GitHubForge) walkChanges(repo ForgeRepo, h *changeHistory, field, direction, from string, visit func(a *changeHistoryAnswer) (stop bool)) error {
	fetch := func(_ context.Context, req pager.Request) (pager.Page[struct{}], error) {
		if req.Cursor == "" {
			req.Cursor = from
		}
		a, err := g.changeHistoryPage(repo, req, field, direction)
		if err == nil && a.repoID != h.RepoID {
			err = errKeptMoved // another repository has taken the name
		}
		if err != nil {
			return pager.Page[struct{}]{}, err
		}
		stop := visit(a)
		return pager.Page[struct{}]{More: a.page.More && !stop, Next: a.page.Next}, nil
	}
	_, err := pager.Walk(context.Background(), pager.Policy{
		PageSize: changeHistoryPage, MinPageSize: forgeListChangesMinPage,
		MaxRequests: changeHistoryMax, MaxRetries: forgeListChangesRetries, Classify: ghReadClass,
	}, nil, fetch)
	if err != nil {
		return ghPagedReadErr("change-history", err)
	}
	return nil
}

// readChangeHistory makes h the repository's changes as they are now.
func (g *GitHubForge) readChangeHistory(repo ForgeRepo, h *changeHistory) error {
	if !h.Whole {
		if err := g.walkAllChanges(repo, h); err != nil {
			return err
		}
	}
	// Newest update first, back to where the last read ended. A change updated during a walk of
	// several pages moves to the front, behind the walk, so the front is then read again until it
	// has no news.
	for pass := range forgeListChangesRetries {
		from, pages := h.Since.Add(-keptOverlap), 0
		var newest time.Time
		var counts changeCounts
		err := g.walkChanges(repo, h, "UPDATED_AT", "DESC", "", func(a *changeHistoryAnswer) bool {
			items, news := a.page.Items, false
			if pages++; pages == 1 {
				counts = a.counts
				if len(items) > 0 {
					newest = items[0].UpdatedAt
				}
			}
			for _, c := range items {
				news = h.put(c) || news
			}
			return pass > 0 && !news || len(items) > 0 && items[len(items)-1].UpdatedAt.Before(from)
		})
		if err != nil {
			return err
		}
		if newest.After(h.Since) {
			h.Since, h.dirty = newest, true
		}
		if pages > 1 {
			continue
		}
		if h.counts() != counts {
			return errKeptMoved
		}
		return nil
	}
	return errKeptMoved
}

// walkAllChanges reads every change once, oldest first, an order no update disturbs. It goes on
// where an interrupted walk stopped.
func (g *GitHubForge) walkAllChanges(repo ForgeRepo, h *changeHistory) error {
	if h.RepoID == "" {
		// What is updated from here on is read again afterwards, whichever page had it.
		top, err := g.changeHistoryPage(repo, pager.Request{Size: 1}, "UPDATED_AT", "DESC")
		if err != nil {
			return err
		}
		h.RepoID, h.Since, h.dirty = top.repoID, time.Unix(0, 0).UTC(), true
		if len(top.page.Items) > 0 {
			h.Since = top.page.Items[0].UpdatedAt
		}
	}
	pages := 0
	err := g.walkChanges(repo, h, "CREATED_AT", "ASC", h.Cursor, func(a *changeHistoryAnswer) bool {
		for _, c := range a.page.Items {
			h.put(c)
		}
		if a.page.Next != "" {
			h.Cursor, h.dirty = a.page.Next, true
		}
		if pages++; pages%changeHistorySave == 0 && h.save() != nil {
			h.dirty = true // the end of the run tries again, and says so
		}
		return false
	})
	if err != nil {
		return err
	}
	h.Whole, h.Cursor, h.dirty = true, "", true
	return nil
}
