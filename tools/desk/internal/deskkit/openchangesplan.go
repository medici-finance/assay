package deskkit

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// openchangesplan.go — how the open-change documents are paged.
//
// The walk used to ask for page n+1 only after page n had answered, because only page n names the
// cursor that continues it. The first request now also asks for an index of the queue: a hundred
// cursors and numbers, and nothing the forge has to work out per change. Every page that starts
// inside the index is then asked for at the same time. The pager still consumes the pages in
// order, so its caps, retries and refusals are what they were; a page that was asked for early is
// only an answer that is already there when its turn comes.
//
// What the index adds is a check. A change the index lists and no page carries (a queue that
// moved between two requests) is read by its number, and is left out only when the forge says
// that it is no longer open. A forge that answers without an index is walked page by page.

// openChangeDoc is one open-change document in the shapes the walk sends.
type openChangeDoc struct {
	what  string
	page  string // one page
	first string // the first page together with the index
	light string // a page asked again after the forge did not finish it
	size  int
}

const (
	forgeOpenIndexPage = 100
	// forgeOpenChangesParallel is how many requests of one walk may be under way at once.
	forgeOpenChangesParallel = 4
	// forgeOpenIndexMore is how many changes past the index make a further index page worth its
	// request: with fewer, the pages after it are as quick one after the other.
	forgeOpenIndexMore = 2 * forgeOpenChangesPage

	// ReviewQueueBranchCommits is how many commits of the default branch the snapshot names.
	ReviewQueueBranchCommits = 5

	ghOpenIndexSel = `(states:OPEN,first:100,after:%s,orderBy:{field:CREATED_AT,direction:DESC}){totalCount pageInfo{hasNextPage} edges{cursor node{number}}}`
)

var (
	ghOpenIndexQuery = `query($owner:String!,$name:String!,$after:String){repository(owner:$owner,name:$name){index:pullRequests` +
		fmt.Sprintf(ghOpenIndexSel, "$after") + `}}`

	ghOpenChangesFirstQuery = withOpenIndex(ghOpenChangesQuery)
	ghReviewQueueFirstQuery = strings.TrimSuffix(withOpenIndex(ghReviewQueueQuery), "}}") +
		fmt.Sprintf(` branch:defaultBranchRef{target{...on Commit{history(first:%d){nodes{oid statusCheckRollup{state}}}}}}`, ReviewQueueBranchCommits) + `}}`
	// ghReviewQueueLightQuery is the snapshot without the file lists, which are the one part of
	// it the caller can read another way.
	ghReviewQueueLightQuery = strings.Replace(ghReviewQueueQuery, ghReviewQueueFilesSel+" ", "", 1)

	openChangesDoc = openChangeDoc{what: "open-changes", page: ghOpenChangesQuery, first: ghOpenChangesFirstQuery,
		light: ghOpenChangesQuery, size: forgeOpenChangesPage}
	reviewQueueDoc = openChangeDoc{what: "review-queue", page: ghReviewQueueQuery, first: ghReviewQueueFirstQuery,
		light: ghReviewQueueLightQuery, size: forgeOpenChangesPage}
	// openRowsDoc has no index: a page of it is as long as one.
	openRowsDoc = openChangeDoc{what: "open-change-rows", page: ghOpenChangeRowsQuery, first: ghOpenChangeRowsQuery,
		light: ghOpenChangeRowsQuery, size: forgeOpenRowsPage}
)

// withOpenIndex adds the index to a document, beside its pullRequests page.
func withOpenIndex(query string) string {
	return strings.TrimSuffix(query, "}}") + ` index:pullRequests` + fmt.Sprintf(ghOpenIndexSel, "null") + `}}`
}

// ghOpenIndex is the index connection. Nil (not asked, or not answered) means no index.
type ghOpenIndex struct {
	TotalCount int         `json:"totalCount"`
	PageInfo   gqlPageInfo `json:"pageInfo"`
	Edges      []struct {
		Cursor string `json:"cursor"`
		Node   *struct {
			Number int `json:"number"`
		} `json:"node"`
	} `json:"edges"`
}

// ghQueueBranch is the head of the default branch, newest commit first.
type ghQueueBranch struct {
	Target *struct {
		History *struct {
			Nodes []*struct {
				Oid    string `json:"oid"`
				Rollup *struct {
					State string `json:"state"`
				} `json:"statusCheckRollup"`
			} `json:"nodes"`
		} `json:"history"`
	} `json:"target"`
}

// commits maps the branch, or nothing when the answer does not name its commits.
func (b *ghQueueBranch) commits() []BranchCommit {
	if b == nil || b.Target == nil || b.Target.History == nil {
		return nil
	}
	var out []BranchCommit
	for _, n := range b.Target.History.Nodes {
		if n == nil || !immutableCommitRef(n.Oid) || len(out) == ReviewQueueBranchCommits {
			return nil
		}
		out = append(out, BranchCommit{SHA: n.Oid, NoChecks: n.Rollup == nil})
	}
	return out
}

type openIndexEntry struct {
	cursor string
	number int
}

type openPage = pager.Page[ghOpenChangeNode]

type openPageRead struct {
	done  chan struct{}
	page  openPage
	err   error
	taken bool
}

// openWalk is the state of one walk. The pager calls fetch from one goroutine; mu guards what the
// early requests share with it.
type openWalk struct {
	g    *GitHubForge
	repo ForgeRepo
	doc  openChangeDoc

	visibility string
	branch     *ghQueueBranch
	// The segment being read: the pages between two boundaries of the index.
	end  int // the position in the queue at which it ends; 0 when there is no index
	have int // the changes read of it so far

	mu       sync.Mutex
	grew     *sync.Cond
	index    []openIndexEntry
	growing  bool
	pages    map[int]*openPageRead // by the position they start at
	stopped  error                 // the first refusal: nothing further is sent
	inFlight sync.WaitGroup
	slots    chan struct{}
}

func (g *GitHubForge) newOpenWalk(repo ForgeRepo, doc openChangeDoc) *openWalk {
	w := &openWalk{g: g, repo: repo, doc: doc, pages: map[int]*openPageRead{}, slots: make(chan struct{}, forgeOpenChangesParallel)}
	w.grew = sync.NewCond(&w.mu)
	return w
}

// send asks for one page.
func (w *openWalk) send(query, cursor string, size int) (*ghOpenChangesEnvelope, error) {
	vars := map[string]any{"owner": w.repo.Owner, "name": w.repo.Name, "after": nil}
	if size > 0 {
		vars["first"] = size
	}
	if cursor != "" {
		vars["after"] = cursor
	}
	var out ghOpenChangesEnvelope
	if err := w.g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": query, "variables": vars}, &out); err != nil {
		return nil, err
	}
	var msgs []string
	for _, e := range out.Errors {
		switch {
		case e.about("branch"):
			// All of it: a commit whose rollup was not read looks like one without a check.
			out.Data.Repository.Branch = nil
		case e.about("index"):
			out.Data.Repository.Index = nil
		case !e.about("files"):
			msgs = append(msgs, e.Message)
		}
	}
	if len(msgs) > 0 {
		return nil, Unverifiable(w.doc.what+" GraphQL error: "+strings.Join(msgs, "; "), nil)
	}
	return &out, nil
}

func pageOf(out *ghOpenChangesEnvelope) openPage {
	conn := out.Data.Repository.PullRequests
	return openPage{Items: conn.Nodes, More: conn.PageInfo.HasNextPage, Next: conn.PageInfo.EndCursor}
}

// fetch is the pager's page read.
func (w *openWalk) fetch(_ context.Context, req pager.Request) (openPage, error) {
	if req.Cursor == "" {
		query := w.doc.first
		if req.Size < w.doc.size {
			query = w.doc.light
		}
		out, err := w.send(query, "", req.Size)
		if err != nil {
			return openPage{}, err
		}
		w.visibility = strings.ToLower(out.Data.Repository.Visibility)
		w.branch = out.Data.Repository.Branch
		if req.Size == w.doc.size {
			w.plan(out.Data.Repository.Index)
		}
		return w.settle(pageOf(out)), nil
	}
	if w.end > 0 && w.have == 0 {
		if p := w.early(w.end - w.doc.size); p != nil {
			<-p.done
			if p.err != nil {
				return openPage{}, p.err
			}
			return w.settle(p.page), nil
		}
	}
	query, size := w.doc.page, req.Size
	if size < w.doc.size {
		query = w.doc.light
	}
	if w.end > 0 {
		size = min(size, w.doc.size-w.have) // back to the next boundary, where a page is waiting
	}
	out, err := w.send(query, req.Cursor, size)
	if err != nil {
		return openPage{}, err
	}
	return w.settle(pageOf(out)), nil
}

// settle continues the walk after a page: at the index's own boundary once the segment is full,
// so that the next page is the one asked for early, and else where the page says it ends. A page
// that ends at the boundary has filled the segment, also when changes of it closed and there are
// fewer than planned. Past the end of the index there is no boundary left and the walk follows
// the pages alone.
func (w *openWalk) settle(p openPage) openPage {
	if w.end == 0 || !p.More {
		return p
	}
	w.have += len(p.Items)
	cursor, ok := w.boundary(w.end)
	if w.have < w.doc.size && (!ok || p.Next != cursor) {
		return p
	}
	if !ok {
		w.end = 0
		return p
	}
	w.end, w.have, p.Next = w.end+w.doc.size, 0, cursor
	return p
}

// boundary is the cursor of the change at position pos (1-based), waiting for an index that is
// still being read.
func (w *openWalk) boundary(pos int) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for w.growing && len(w.index) < pos {
		w.grew.Wait()
	}
	if len(w.index) < pos {
		return "", false
	}
	return w.index[pos-1].cursor, true
}

// early takes the page that was asked for ahead of its turn; once, so that a retry asks again.
func (w *openWalk) early(start int) *openPageRead {
	w.mu.Lock()
	defer w.mu.Unlock()
	p := w.pages[start]
	if p == nil || p.taken {
		return nil
	}
	p.taken = true
	return p
}

// plan starts the early reads from the first index. An index that is not usable as one (a missing
// cursor or number, a repeat) is no index.
func (w *openWalk) plan(ix *ghOpenIndex) {
	if ix == nil || !w.extend(ix) || len(w.index) == 0 {
		w.index = nil
		return
	}
	w.end = w.doc.size
	w.startPages(ix.PageInfo.HasNextPage)
	if ix.PageInfo.HasNextPage && min(ix.TotalCount, OpenChangesCeiling) > len(w.index)+forgeOpenIndexMore {
		w.growing = true
		w.inFlight.Add(1)
		go w.grow()
	}
}

// extend appends one index page. Callers hold mu, or are alone.
func (w *openWalk) extend(ix *ghOpenIndex) bool {
	seen := make(map[int]bool, len(w.index))
	for _, e := range w.index {
		seen[e.number] = true
	}
	next := slices.Clone(w.index)
	for _, e := range ix.Edges {
		if e.Cursor == "" || e.Node == nil || e.Node.Number <= 0 {
			return false
		}
		if !seen[e.Node.Number] {
			seen[e.Node.Number] = true
			next = append(next, openIndexEntry{cursor: e.Cursor, number: e.Node.Number})
		}
	}
	w.index = next
	return true
}

// grow reads the rest of the index. It is only a plan: when it cannot be read, the walk goes on
// page by page from where the index ends, and meets the same refusal itself if there is one.
func (w *openWalk) grow() {
	defer w.inFlight.Done()
	w.mu.Lock()
	defer w.mu.Unlock()
	for more := true; more && len(w.index) < OpenChangesCeiling && w.stopped == nil; {
		before := len(w.index)
		after := w.index[before-1].cursor
		w.mu.Unlock()
		w.slots <- struct{}{}
		out, err := w.send(ghOpenIndexQuery, after, 0)
		<-w.slots
		w.mu.Lock()
		if err != nil || out.Data.Repository.Index == nil || !w.extend(out.Data.Repository.Index) || len(w.index) == before {
			break
		}
		more = out.Data.Repository.Index.PageInfo.HasNextPage
		w.startPages(more)
		w.grew.Broadcast()
	}
	w.growing = false
	w.grew.Broadcast()
}

// startPages asks for every page that begins inside the index and was not asked for yet. Callers
// hold mu, or are alone.
func (w *openWalk) startPages(more bool) {
	for at := w.doc.size; at < OpenChangesCeiling && (at < len(w.index) || more && at == len(w.index)); at += w.doc.size {
		if w.pages[at] != nil {
			continue
		}
		p := &openPageRead{done: make(chan struct{})}
		w.pages[at] = p
		w.inFlight.Add(1)
		go w.read(p, w.index[at-1].cursor)
	}
}

func (w *openWalk) read(p *openPageRead, cursor string) {
	defer w.inFlight.Done()
	defer close(p.done)
	w.slots <- struct{}{}
	defer func() { <-w.slots }()
	if p.err = w.refusal(); p.err != nil {
		return
	}
	out, err := w.send(w.doc.page, cursor, w.doc.size)
	if err != nil {
		p.err = err
		if ghReadClass(err) == pager.Stop {
			w.stop(err)
		}
		return
	}
	p.page = pageOf(out)
}

func (w *openWalk) refusal() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stopped
}

func (w *openWalk) stop(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped == nil {
		w.stopped = err
	}
}

// complete puts in the changes the index lists and the pages did not carry, and the queue in its
// order. The ones that closed in the meantime stay out, on the forge's word; one that cannot be
// read fails the walk.
func (w *openWalk) complete(items []ghOpenChangeNode, truncated bool) ([]ghOpenChangeNode, bool, error) {
	read := make(map[int]bool, len(items))
	for _, n := range items {
		read[n.Number] = true
	}
	var missing []OpenChange
	for _, e := range w.index[:min(len(w.index), OpenChangesCeiling)] {
		if !read[e.number] {
			missing = append(missing, OpenChange{Number: e.number})
		}
	}
	if len(missing) > 0 {
		unread, err := w.g.chosenNodes(w.repo, missing, func(n ghOpenChangeNode) { items = append(items, n) })
		if err != nil {
			return nil, false, err
		}
		if len(unread) > 0 {
			return nil, false, Unverifiable(fmt.Sprintf("could-not-check: %s lists the open changes %v, and they could not be read", w.repo.Slug(), unread), nil)
		}
	}
	// A page asked for early can begin before the end of the ones that stood in for its
	// predecessor, so a change that opened again there comes late.
	byCreation := func(a, b ghOpenChangeNode) int { return strings.Compare(b.CreatedAt, a.CreatedAt) }
	if len(missing) > 0 || len(w.index) > 0 && !slices.IsSortedFunc(items, byCreation) {
		slices.SortStableFunc(items, func(a, b ghOpenChangeNode) int { return cmp.Or(byCreation(a, b), cmp.Compare(b.Number, a.Number)) })
	}
	if len(items) > OpenChangesCeiling {
		items, truncated = items[:OpenChangesCeiling], true
	}
	return items, truncated, nil
}
