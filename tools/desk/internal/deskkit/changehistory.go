package deskkit

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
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
// A list is deleted once KeptAnswerMaxAge has passed since a run last used it. A run that the
// forge refused did not use it, so the text goes too after access to the repository is lost.

const (
	changeHistorySchema = 1
	changeHistoryPage   = 2 * forgeListChangesPage
	// changeHistoryOverlap is how far before the last read's newest change the next one goes back,
	// for an update the forge had stamped and did not serve yet.
	changeHistoryOverlap = 2 * time.Minute
	// changeHistorySave is how many pages of the first walk may be lost to an interruption.
	changeHistorySave = 10
	// changeHistoryMax bounds each walk, in requests.
	changeHistoryMax = 2000
	// changeHistoryRest is how long a repository whose changes do not add up, even read afresh,
	// is left to the bounded read.
	changeHistoryRest = 24 * time.Hour

	// KeptAnswerMaxAge is how long an answer kept on this machine may stay unused. Private
	// repositories' text is among them.
	KeptAnswerMaxAge = 7 * 24 * time.Hour

	ghChangeHistoryQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$by:IssueOrder!){repository(owner:$owner,name:$name){pullRequests(first:$first,after:$after,orderBy:$by){pageInfo{hasNextPage endCursor} nodes{number state body updatedAt}} open:pullRequests(states:OPEN){totalCount} merged:pullRequests(states:MERGED){totalCount} closed:pullRequests(states:CLOSED){totalCount}}}`
)

var errChangeHistoryMoved = errors.New("the kept changes do not agree with the forge's count")

type keptChange struct {
	Number    int       `json:"number"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// changeHistory is the kept list. Until Whole, it is a first walk that stopped at Cursor.
type changeHistory struct {
	Schema  int          `json:"schema"`
	API     string       `json:"api"`
	Repo    string       `json:"repo"`
	Whole   bool         `json:"whole"`
	Cursor  string       `json:"cursor,omitempty"`
	Since   time.Time    `json:"since"` // everything updated before this is in Changes as it was then
	Rest    time.Time    `json:"rest"`  // not to be read before this
	Changes []keptChange `json:"changes"`

	path  string
	at    map[int]int
	dirty bool
}

// RepresentedPRHistory is RepresentedPRRefs over every open and merged change of the repository,
// where the backend and this machine can keep the list; incomplete is then false. In the order of
// the bounded read, the window's changes by update, and then the older ones, newest first and
// marked PastWindow, because a reader may look at them only when the window does not answer.
// Otherwise, and when the list cannot be proven whole, it is RepresentedPRRefs.
func RepresentedPRHistory(f Forge, repo ForgeRepo) (refs []PRRef, incomplete bool, err error) {
	PruneChangeHistory(time.Now())
	g := githubPlanningBatchForge(f)
	if g == nil || !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(repo.Slug(), g.onlyRepo) {
		return RepresentedPRRefs(f, repo)
	}
	h := loadChangeHistory(g.baseURL(), repo)
	if h == nil || g.clock().Before(h.Rest) {
		return RepresentedPRRefs(f, repo)
	}
	err = g.readChangeHistory(repo, h)
	if errors.Is(err, errChangeHistoryMoved) {
		// Kept changes that do not add up are not repaired but read again, once.
		h.reset()
		if err = g.readChangeHistory(repo, h); errors.Is(err, errChangeHistoryMoved) {
			h.reset()
			h.Rest = g.clock().Add(changeHistoryRest)
		}
	}
	saveErr := h.save()
	switch {
	case IsForgeRateLimited(err):
		return nil, false, err
	case err != nil || saveErr != nil && !h.Whole:
		return RepresentedPRRefs(f, repo)
	}
	now := time.Now()
	_ = os.Chtimes(h.path, now, now) // used, also when nothing in it changed; if this fails it expires early
	return h.refs(), false, nil
}

func changeHistoryDir() (string, error) {
	dir, err := StateDir()
	return filepath.Join(dir, "change-history"), err
}

// PruneChangeHistory deletes every kept list, and every file an interrupted write left, that was
// not used for KeptAnswerMaxAge. Best effort: what cannot be deleted now is tried again by the
// next run.
func PruneChangeHistory(now time.Time) {
	dir, err := changeHistoryDir()
	if err != nil {
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && now.Sub(info.ModTime()) > KeptAnswerMaxAge {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func loadChangeHistory(api string, repo ForgeRepo) *changeHistory {
	dir, err := changeHistoryDir()
	if err != nil {
		return nil
	}
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	name := strings.ToLower(repo.Owner + "__" + repo.Name)
	if api != GitHubAPIBase {
		name += "__" + Sha256Hex([]byte(api))[:12]
	}
	fresh := &changeHistory{Schema: changeHistorySchema, API: api, Repo: strings.ToLower(repo.Slug()), path: filepath.Join(dir, name+".json.gz")}
	fresh.reset()
	raw, err := os.ReadFile(fresh.path)
	if err != nil {
		return fresh
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return fresh
	}
	h := &changeHistory{}
	if json.NewDecoder(z).Decode(h) != nil || h.Schema != fresh.Schema || h.API != fresh.API || h.Repo != fresh.Repo {
		return fresh
	}
	h.path, h.at = fresh.path, make(map[int]int, len(h.Changes))
	for i, c := range h.Changes {
		h.at[c.Number] = i
	}
	return h
}

func (h *changeHistory) reset() {
	h.Whole, h.Cursor, h.Since, h.Changes, h.at, h.dirty = false, "", time.Time{}, nil, map[int]int{}, true
}

func (h *changeHistory) save() error {
	if !h.dirty {
		return nil
	}
	var buf bytes.Buffer
	z, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err := errors.Join(json.NewEncoder(z).Encode(h), z.Close()); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(h.path), ".tmp-*") // 0600
	if err != nil {
		return err
	}
	_, err = tmp.Write(buf.Bytes())
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), h.path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	h.dirty = false
	return nil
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
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghChangeHistoryQuery, "variables": vars}, &w); err != nil {
		return nil, err
	}
	if len(w.Errors) > 0 {
		return nil, Unverifiable("change-history GraphQL error: "+w.Errors[0].Message, nil)
	}
	r := w.Data.Repository
	if r == nil || r.PullRequests == nil || r.Open.TotalCount == nil || r.Merged.TotalCount == nil || r.Closed.TotalCount == nil {
		return nil, Unverifiable("the change-history answer for "+repo.Slug()+" is incomplete", nil)
	}
	out := &changeHistoryAnswer{counts: changeCounts{*r.Open.TotalCount, *r.Merged.TotalCount, *r.Closed.TotalCount}}
	out.page.More, out.page.Next = r.PullRequests.PageInfo.HasNextPage, r.PullRequests.PageInfo.EndCursor
	for _, n := range r.PullRequests.Nodes {
		if n == nil || n.Number <= 0 || n.Body == nil || n.UpdatedAt.IsZero() || n.State != "OPEN" && n.State != "MERGED" && n.State != "CLOSED" {
			return nil, Unverifiable("the change-history answer for "+repo.Slug()+" has an incomplete change", nil)
		}
		out.page.Items = append(out.page.Items, keptChange{Number: n.Number, State: n.State, Body: *n.Body, UpdatedAt: n.UpdatedAt.UTC()})
	}
	return out, nil
}

// walkChanges reads pages in one order, from a cursor, until visit says stop.
func (g *GitHubForge) walkChanges(repo ForgeRepo, field, direction, from string, visit func(a *changeHistoryAnswer) (stop bool)) error {
	fetch := func(_ context.Context, req pager.Request) (pager.Page[struct{}], error) {
		if req.Cursor == "" {
			req.Cursor = from
		}
		a, err := g.changeHistoryPage(repo, req, field, direction)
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
		from, pages := h.Since.Add(-changeHistoryOverlap), 0
		var newest time.Time
		var counts changeCounts
		err := g.walkChanges(repo, "UPDATED_AT", "DESC", "", func(a *changeHistoryAnswer) bool {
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
			return errChangeHistoryMoved
		}
		return nil
	}
	return errChangeHistoryMoved
}

// walkAllChanges reads every change once, oldest first, an order no update disturbs. It goes on
// where an interrupted walk stopped.
func (g *GitHubForge) walkAllChanges(repo ForgeRepo, h *changeHistory) error {
	if h.Since.IsZero() {
		// What is updated from here on is read again afterwards, whichever page had it.
		top, err := g.changeHistoryPage(repo, pager.Request{Size: 1}, "UPDATED_AT", "DESC")
		if err != nil {
			return err
		}
		h.Since, h.dirty = time.Unix(0, 0).UTC(), true
		if len(top.page.Items) > 0 {
			h.Since = top.page.Items[0].UpdatedAt
		}
	}
	pages := 0
	err := g.walkChanges(repo, "CREATED_AT", "ASC", h.Cursor, func(a *changeHistoryAnswer) bool {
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
