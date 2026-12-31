package deskkit

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// keptlists.go — the open issues of a repository, and its most recently updated changes, kept on
// this machine and brought up to date by each read.
//
// Pollers and scans read these two lists over and over, a hundred issues or 25 changes to a request,
// and next to nothing in them is new. The forge moves the update time of an issue or a change with
// everything that these lists show of it, so a read asks for what was updated since the last one, and
// for the whole list only once in keptWalkAgain.
//
// A kept list is given out only when one answer of the forge, to this read and with this read's
// credential, proves it: it holds nothing that is not merged in, it counts as many items as are
// kept, and every name that can change while the update time stands (of a label, an account, a
// fork) is still what it was. Without that proof the list is walked afresh, and when that does not
// help either, or anything at all fails, the caller makes the plain read and gets its answer or its
// error. So a kept list is never why something is missing.

const (
	keptSchema = 1
	// keptOverlap is how far before the newest update of the last read the next one goes back, for an
	// update that the forge had stamped and did not serve yet.
	keptOverlap = 2 * time.Minute
	// keptWalkAgain is how old the last whole walk may be.
	keptWalkAgain = 12 * time.Hour
	// keptRest is how long a list that does not add up, even walked afresh, is left to the plain read.
	keptRest = time.Hour
	// keptNews bounds the requests of one pass over what is new; a longer way back is walked whole.
	keptNews = 8
	// keptPasses is how often what is new is read again because it took several requests.
	keptPasses = 4
	// keptNames is how many names one request checks, and keptNamesMost how many there may be.
	keptNames     = 100
	keptNamesMost = 1000
	// keptAlone is how many authors, that only their issue's own read names, a list may have.
	keptAlone = 20
	// keptSpare is how many changes past the window are kept, for when some leave it.
	keptSpare = 250
)

var (
	// errKeptMoved says that the kept list and the forge do not agree; a walk may help.
	errKeptMoved = errors.New("the kept list does not agree with the forge")
	// errKeptUnfit says that this list cannot be kept.
	errKeptUnfit = errors.New("this list cannot be kept")
)

const (
	// Both ask, under "names", once more for what can change while the update time stands, by its own id.
	ghKeptIssuesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[IssueState!],$labels:[String!],$since:DateTime,$by:IssueOrder!,$ids:[ID!]!,$keep:[IssueState!],$tag:[String!]){repository(owner:$owner,name:$name){nameWithOwner items:issues(states:$states,labels:$labels,filterBy:{since:$since},first:$first,after:$after,orderBy:$by){pageInfo{hasNextPage endCursor} nodes{number title state url createdAt updatedAt closedAt labels(first:100){pageInfo{hasNextPage} nodes{id name}} author{login __typename ...on User{id databaseId} ...on Bot{id databaseId} ...on Organization{id databaseId} ...on Mannequin{id databaseId}}}} newest:issues(first:1,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{updatedAt}} kept:issues(states:$keep,labels:$tag){totalCount}} names:nodes(ids:$ids){__typename ...on Label{id name} ...on User{id login} ...on Bot{id login} ...on Organization{id login} ...on Mannequin{id login} ...on PullRequest{id isCrossRepository headRepository{nameWithOwner}}}}`

	ghKeptChangesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[PullRequestState!],$by:IssueOrder!,$ids:[ID!]!){repository(owner:$owner,name:$name){nameWithOwner items:pullRequests(states:$states,first:$first,after:$after,orderBy:$by){pageInfo{hasNextPage endCursor} nodes{id number state headRefOid headRefName baseRefName title body mergedAt mergeCommit{oid} updatedAt isCrossRepository headRepository{nameWithOwner} author{login __typename ...on User{id databaseId} ...on Bot{id databaseId} ...on Organization{id databaseId} ...on Mannequin{id databaseId}}}} newest:pullRequests(first:1,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{updatedAt}} open:pullRequests(states:OPEN){totalCount} merged:pullRequests(states:MERGED){totalCount} closed:pullRequests(states:CLOSED){totalCount}} names:nodes(ids:$ids){__typename ...on Label{id name} ...on User{id login} ...on Bot{id login} ...on Organization{id login} ...on Mannequin{id login} ...on PullRequest{id isCrossRepository headRepository{nameWithOwner}}}}`
)

type keptAuthor struct {
	gqlActor
	ID string `json:"id"`
}

// plain is the actor as the plain lists ask for it: with the number of a person or an app only.
func (a *keptAuthor) plain() *gqlActor {
	if a == nil {
		return nil
	}
	who := a.gqlActor
	if who.Typename != "User" && who.Typename != "Bot" {
		who.DatabaseID = 0
	}
	return &who
}

func (a *keptAuthor) said(into map[string]string) {
	if a != nil && a.ID != "" {
		into[a.ID] = a.Typename + " " + a.Login
	}
}

type keptIssue struct {
	Number    int         `json:"number"`
	Title     string      `json:"title"`
	State     string      `json:"state"`
	URL       string      `json:"url"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
	ClosedAt  string      `json:"closedAt"`
	Author    *keptAuthor `json:"author"`
	Labels    *struct {
		PageInfo gqlPageInfo                  `json:"pageInfo"`
		Nodes    []*struct{ ID, Name string } `json:"nodes"`
	} `json:"labels"`
	// By is the author as the issue's own read names it, where Author does not.
	By *Account `json:"by,omitempty"`
}

type keptChangeRow struct {
	ID string `json:"id"`
	ghListChangeNode
	Author *keptAuthor `json:"author"`
}

// keptKind is what the two lists do not have in common.
type keptKind[N any] struct {
	name, query string
	states      []string       // that the list holds
	vars        map[string]any // of every request
	walk        map[string]any // of the whole walk only
	// walkBy is the order of the whole walk. In the order of creation nothing moves while it is read.
	walkBy        string
	page, minPage int
	window        int  // 0: the list is held to its end
	since         bool // the forge can leave out what was updated before a time
	number        func(*N) int
	state         func(*N) string
	fits          func(*N) bool // whether the list holds an item of its states; nil: it does
	updated       func(*N) string
	sound         func(*N) bool
	said          func(n *N, home string, into map[string]string)
	// settle completes what only another read tells of an item. was is the item as it is kept, or nil.
	settle func(n, was *N) (reads int, err error)
}

type keptList[N any] struct {
	Schema int       `json:"schema"`
	API    string    `json:"api"`
	Repo   string    `json:"repo"`
	Home   string    `json:"home"`   // the repository as the forge named it
	Walked time.Time `json:"walked"` // the last whole walk; zero: there is no list
	Since  time.Time `json:"since"`  // everything updated before this is in Items as it was then
	Rest   time.Time `json:"rest"`   // not to be used before this
	More   bool      `json:"more"`   // Items is only the start of the list
	Items  []N       `json:"items"`

	path string
}

type keptAnswer[N any] struct {
	page   pager.Page[N]
	home   string
	newest time.Time
	count  int // of the states that the list holds
}

type keptLister interface {
	keptOpenIssues(ForgeRepo) ([]IssueSummary, error)
	keptChanges(ForgeRepo, ChangeStates) (*ChangeList, error)
	keptIssueList(ForgeRepo, IssueListQuery) (*IssueList, error)
	keptLabels(ForgeRepo, []int) *KeptLabels
}

// keepsLists looks only through the outbound check: a job has no state to keep, and an unknown
// wrapper keeps its own guard on every read.
func keepsLists(f Forge) (keptLister, bool) {
	switch v := f.(type) {
	case *GitHubForge:
		return v, true
	case *outboundForge:
		if _, ok := keepsLists(v.Forge); ok {
			return v, true
		}
	}
	return nil, false
}

func (o *outboundForge) keptOpenIssues(repo ForgeRepo) ([]IssueSummary, error) {
	return KeptOpenIssues(o.Forge, repo)
}

func (o *outboundForge) keptChanges(repo ForgeRepo, states ChangeStates) (*ChangeList, error) {
	return KeptChanges(o.Forge, repo, states)
}

func (o *outboundForge) keptIssueList(repo ForgeRepo, in IssueListQuery) (*IssueList, error) {
	return KeptIssueList(o.Forge, repo, in)
}

// KeptIssueList is ListIssues, answered from the kept list where that is proven whole.
func KeptIssueList(f Forge, repo ForgeRepo, in IssueListQuery) (*IssueList, error) {
	if k, ok := keepsLists(f); ok && in.Validate() == nil && in.Label != "" {
		return k.keptIssueList(repo, in)
	}
	return f.ListIssues(repo, in)
}

// KeptOpenIssues is ListOpenIssues, answered from the kept list where that is proven whole.
func KeptOpenIssues(f Forge, repo ForgeRepo) ([]IssueSummary, error) {
	if k, ok := keepsLists(f); ok {
		return k.keptOpenIssues(repo)
	}
	return f.ListOpenIssues(repo)
}

// KeptChanges is ListChanges, answered from the kept list where that is proven whole.
func KeptChanges(f Forge, repo ForgeRepo, states ChangeStates) (*ChangeList, error) {
	if k, ok := keepsLists(f); ok && states.Any() && states.HeadRef == "" && !states.LargePages {
		return k.keptChanges(repo, states)
	}
	return f.ListChanges(repo, states)
}

// keptIssues are the open issues, or those of some states that carry a label.
func keptIssues(states []string, label string) keptKind[keptIssue] {
	kind := keptKind[keptIssue]{
		name: "open-issues", query: ghKeptIssuesQuery, states: states, walkBy: "CREATED_AT",
		vars: map[string]any{"keep": states, "tag": nil},
		page: forgeIssuePerPage, minPage: forgeIssuePerPage / 4, since: true,
		number:  func(n *keptIssue) int { return n.Number },
		state:   func(n *keptIssue) string { return n.State },
		updated: func(n *keptIssue) string { return n.UpdatedAt },
		sound: func(n *keptIssue) bool {
			return (n.State == "OPEN" || n.State == "CLOSED") && n.Labels != nil && !n.Labels.PageInfo.HasNextPage && n.Labels.Nodes != nil &&
				!slices.ContainsFunc(n.Labels.Nodes, func(l *struct{ ID, Name string }) bool { return l == nil || l.ID == "" || l.Name == "" })
		},
		said: func(n *keptIssue, _ string, into map[string]string) {
			n.Author.said(into)
			for _, l := range n.Labels.Nodes {
				into[l.ID] = "Label " + l.Name
			}
		},
	}
	if label != "" {
		kind.name = "issues-" + strings.ToLower(strings.Join(states, "-")) + "-" + Sha256Hex([]byte(strings.ToLower(label)))[:16]
		kind.vars["tag"], kind.walk = []string{label}, map[string]any{"labels": []string{label}}
		kind.fits = func(n *keptIssue) bool {
			return slices.ContainsFunc(n.Labels.Nodes, func(l *struct{ ID, Name string }) bool { return strings.EqualFold(l.Name, label) })
		}
	}
	return kind
}

func (n *keptIssue) labels() []string {
	out := []string{}
	for _, l := range n.Labels.Nodes {
		out = append(out, l.Name)
	}
	return out
}

func (g *GitHubForge) keptIssueList(repo ForgeRepo, in IssueListQuery) (*IssueList, error) {
	kind := keptIssues(ghIssueStates(in.State), in.Label)
	sound := kind.sound
	kind.sound = func(n *keptIssue) bool { return sound(n) && (n.Author == nil || n.Author.ID != "") }
	items, _, ok := readKept(g, repo, kind)
	if !ok {
		return g.ListIssues(repo, in)
	}
	out := &IssueList{Issues: []IssueSummary{}, PageCap: forgeMaxIssuePages}
	for _, n := range items {
		is := IssueSummary{Number: n.Number, Title: n.Title, Labels: n.labels(), CreatedAt: n.CreatedAt, URL: n.URL, State: strings.ToLower(n.State), ClosedAt: n.ClosedAt}
		is.Author = gqlActorAccount(n.Author.plain())
		out.Issues = append(out.Issues, is)
	}
	newestFirst(out.Issues)
	return out, nil
}

// newestFirst is the order of the plain listings: of the same second, the later number is first.
func newestFirst(list []IssueSummary) {
	slices.SortStableFunc(list, func(x, y IssueSummary) int {
		return cmp.Or(cmp.Compare(y.CreatedAt, x.CreatedAt), cmp.Compare(y.Number, x.Number))
	})
}

func (g *GitHubForge) keptOpenIssues(repo ForgeRepo) ([]IssueSummary, error) {
	kind := keptIssues([]string{"OPEN"}, "")
	kind.settle = func(n, was *keptIssue) (int, error) {
		if n.Author != nil {
			if _, ok := n.Author.account(); ok && n.Author.ID != "" {
				return 0, nil
			}
		}
		if was != nil && was.By != nil && was.UpdatedAt == n.UpdatedAt {
			n.Author, n.By = nil, was.By
			return 0, nil
		}
		is, err := g.GetIssueTyped(repo, n.Number, TargetIssue)
		if err != nil {
			return 1, err
		}
		n.Author, n.By = nil, &Account{Login: is.Author.Login, ID: is.Author.ID}
		return 1, nil
	}
	items, _, ok := readKept(g, repo, kind)
	if !ok {
		return g.ListOpenIssues(repo)
	}
	out := []IssueSummary{}
	for _, n := range items {
		is := IssueSummary{Number: n.Number, Title: n.Title, Labels: n.labels(), CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt, URL: n.URL}
		if n.By != nil {
			is.Author = *n.By
		} else {
			is.Author = Account{Login: n.Author.renderedLogin(), ID: n.Author.DatabaseID}
		}
		if !sharedIssueSkip(is.Title, is.Author.Login) {
			out = append(out, is)
		}
	}
	newestFirst(out)
	return out, nil
}

func (g *GitHubForge) keptChanges(repo ForgeRepo, states ChangeStates) (*ChangeList, error) {
	want := ghChangeStates(states)
	kind := keptKind[keptChangeRow]{
		name: "changes-" + strings.ToLower(strings.Join(want, "-")), query: ghKeptChangesQuery, states: want, walkBy: "UPDATED_AT",
		page: forgeListChangesPage, minPage: forgeListChangesMinPage, window: forgeListChangesWindow,
		number:  func(n *keptChangeRow) int { return n.Number },
		state:   func(n *keptChangeRow) string { return n.State },
		updated: func(n *keptChangeRow) string { return n.UpdatedAt },
		sound: func(n *keptChangeRow) bool {
			return n.ID != "" && slices.Contains([]string{"OPEN", "MERGED", "CLOSED"}, n.State) && (n.Author == nil || n.Author.ID != "")
		},
		said: func(n *keptChangeRow, home string, into map[string]string) {
			n.Author.said(into)
			if n.HeadRepository == nil || n.HeadRepository.NameWithOwner != home {
				into[n.ID] = keptFork(n.IsCrossRepository, n.HeadRepository)
			}
		},
	}
	items, count, ok := readKept(g, repo, kind)
	if !ok {
		return g.ListChanges(repo, states)
	}
	out := &ChangeList{PageCap: forgeListChangesWindow / forgeListChangesPage, Incomplete: count > forgeListChangesWindow}
	for _, n := range items[:min(len(items), forgeListChangesWindow)] {
		row := n.ghListChangeNode
		row.Author = n.Author.plain()
		out.Changes = append(out.Changes, ghChangeRef(row))
	}
	return out, nil
}

func keptFork(cross *bool, head *struct {
	NameWithOwner string `json:"nameWithOwner"`
}) string {
	name, is := "", "unsaid"
	if head != nil {
		name = head.NameWithOwner
	}
	if cross != nil {
		is = fmt.Sprint(*cross)
	}
	return "PullRequest " + is + " " + name
}

// readKept brings the kept list up to date and gives its items, and how many the forge counts. ok is
// false when the plain read must answer.
func readKept[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N]) (items []N, count int, ok bool) {
	if !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return nil, 0, false
	}
	now := g.clock() // of this machine: it says how old a walk is, and nothing about an item
	h := loadKept[N](g.baseURL(), repo, k.name)
	if h == nil || now.Before(h.Rest) && h.Rest.Sub(now) <= keptRest {
		return nil, 0, false
	}
	had := len(h.Items)
	err := errKeptMoved
	if age := now.Sub(h.Walked); age >= 0 && age < keptWalkAgain {
		count, err = keptUpdate(g, repo, k, h)
	}
	if errors.Is(err, errKeptMoved) {
		h.Home, h.Walked, h.Since, h.Rest, h.More, h.Items = "", time.Time{}, time.Time{}, time.Time{}, false, nil
		if count, err = keptWalk(g, repo, k, h); err == nil {
			h.Walked = now
		}
	}
	if err == nil && (len(h.Items) == 0 || 2*len(h.Items) < had) {
		err = errKeptUnfit // that nothing is there, or that much of it is gone, is for the plain read to say
	}
	if errors.Is(err, errKeptMoved) || errors.Is(err, errKeptUnfit) {
		h.Walked, h.Items, h.Rest = time.Time{}, nil, now.Add(keptRest)
		_ = h.save()
		return nil, 0, false
	}
	if err != nil {
		return nil, 0, false // what is on disk is as good as it was
	}
	_ = h.save() // without it the next read has more to ask
	return h.Items, count, true
}

// keptWalk reads the whole list, or its window.
func keptWalk[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N], h *keptList[N]) (count int, err error) {
	pages := 0
	fetch := func(_ context.Context, req pager.Request) (pager.Page[N], error) {
		dir := "ASC"
		if k.walkBy == "UPDATED_AT" {
			dir = "DESC"
		}
		vars := map[string]any{"states": k.states, "by": map[string]any{"field": k.walkBy, "direction": dir}}
		maps.Copy(vars, k.walk)
		a, err := keptPage(g, repo, k, req, vars, nil)
		if err != nil {
			return pager.Page[N]{}, err
		}
		if pages++; pages == 1 {
			// What is updated from here on is read again afterwards, whichever page had it.
			h.Home, h.Since = a.home, a.newest
		}
		count = a.count
		return a.page, nil
	}
	policy := pager.Policy{PageSize: k.page, MinPageSize: k.minPage, MaxItems: k.window, MaxRetries: forgeListChangesRetries, Classify: ghReadClass}
	if k.window == 0 {
		policy.MaxRequests = forgeMaxIssuePages + forgeListChangesRetries
	}
	res, err := pager.Walk(context.Background(), policy, func(n N) string { return fmt.Sprint(k.number(&n)) }, fetch)
	var long *pager.BudgetError
	if errors.As(err, &long) {
		return 0, errKeptUnfit
	} else if err != nil {
		return 0, err
	}
	h.Items, h.More = res.Items, res.Truncated
	reads := 0
	for i := range h.Items {
		if k.settle != nil {
			n, err := k.settle(&h.Items[i], nil)
			if err != nil {
				return 0, err
			}
			if reads += n; reads > keptAlone {
				return 0, errKeptUnfit
			}
		}
	}
	if pages == 1 {
		return count, h.agrees(k, count)
	}
	return keptUpdate(g, repo, k, h)
}

// agrees says whether the list holds as many items as the forge counts.
func (h *keptList[N]) agrees(k keptKind[N], count int) error {
	if len(h.Items) == count || h.More && len(h.Items) >= k.window && len(h.Items) < count {
		return nil
	}
	return errKeptMoved
}

// keptUpdate reads what was updated since the last read, newest first. Something updated while
// that takes several requests moves to the front, behind the walk, so the front is then read again
// until one answer holds all that is new. That answer has the count too.
func keptUpdate[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N], h *keptList[N]) (int, error) {
	names := h.names(k)
	ids := slices.Sorted(maps.Keys(names))
	if len(ids) > keptNamesMost {
		return 0, errKeptUnfit
	}
	first := ids[:min(len(ids), keptNames)]
	for at := len(first); at < len(ids); at += keptNames {
		// The rest of the names, before the answer that proves the list.
		if _, err := keptPage(g, repo, k, pager.Request{Size: 1}, k.news(time.Time{}), pick(names, ids[at:min(at+keptNames, len(ids))])); err != nil {
			return 0, err
		}
	}
	reads := 0
	for range keptPasses {
		var from time.Time // zero: there was nothing yet
		if !h.Since.IsZero() {
			from = h.Since.Add(-keptOverlap)
		}
		pages := 0
		var newest time.Time
		var order []int
		count := 0
		fetch := func(_ context.Context, req pager.Request) (pager.Page[struct{}], error) {
			var check map[string]string
			if req.Cursor == "" {
				check = pick(names, first)
			}
			a, err := keptPage(g, repo, k, req, k.news(from), check)
			if err != nil {
				return pager.Page[struct{}]{}, err
			}
			if pages++; pages == 1 {
				newest, count = a.newest, a.count
				if h.Home != a.home {
					return pager.Page[struct{}]{}, errKeptMoved
				}
			}
			past := false
			for i := range a.page.Items {
				n := &a.page.Items[i]
				order = append(order, k.number(n))
				at, _ := time.Parse(time.RFC3339, k.updated(n)) // keptPage has checked it
				if past = at.Before(from); past {
					break
				}
				if k.settle != nil && k.holds(n) {
					var was *N
					if j := h.find(k, k.number(n)); j >= 0 {
						was = &h.Items[j]
					}
					more, err := k.settle(n, was)
					if reads += more; err != nil {
						return pager.Page[struct{}]{}, err
					} else if reads > keptAlone {
						return pager.Page[struct{}]{}, errKeptMoved
					}
				}
				h.merge(k, *n)
			}
			return pager.Page[struct{}]{More: a.page.More && !past, Next: a.page.Next}, nil
		}
		_, err := pager.Walk(context.Background(), pager.Policy{PageSize: k.page, MinPageSize: k.minPage, MaxRequests: keptNews,
			MaxRetries: forgeListChangesRetries, Classify: ghReadClass}, nil, fetch)
		var long *pager.BudgetError
		if errors.As(err, &long) {
			return 0, errKeptMoved
		} else if err != nil {
			return 0, err
		}
		if newest.After(h.Since) {
			h.Since = newest
		}
		if pages > 1 {
			continue
		}
		// Items of the same second stand as the forge has them.
		place := map[int]int{}
		for i, n := range order {
			place[n] = i - len(order)
		}
		slices.SortStableFunc(h.Items, func(a, b N) int {
			return cmp.Or(cmp.Compare(k.updated(&b), k.updated(&a)), cmp.Compare(place[k.number(&a)], place[k.number(&b)]))
		})
		if err := h.agrees(k, count); err != nil {
			return 0, err
		}
		if k.window > 0 && len(h.Items) > k.window+keptSpare {
			h.Items, h.More = h.Items[:k.window+keptSpare], true
		}
		return count, nil
	}
	return 0, errKeptMoved
}

// holds says whether the list has a place for n, as it is now.
func (k keptKind[N]) holds(n *N) bool {
	return slices.Contains(k.states, k.state(n)) && (k.fits == nil || k.fits(n))
}

// news are the variables that ask for what was updated since from.
func (k keptKind[N]) news(from time.Time) map[string]any {
	vars := map[string]any{"by": map[string]any{"field": "UPDATED_AT", "direction": "DESC"}}
	if k.since && !from.IsZero() {
		vars["since"] = from.UTC().Format(time.RFC3339)
	}
	return vars
}

func pick(names map[string]string, ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		out[id] = names[id]
	}
	return out
}

func (h *keptList[N]) names(k keptKind[N]) map[string]string {
	out := map[string]string{}
	for i := range h.Items {
		k.said(&h.Items[i], h.Home, out)
	}
	return out
}

func (h *keptList[N]) find(k keptKind[N], number int) int {
	return slices.IndexFunc(h.Items, func(n N) bool { return k.number(&n) == number })
}

// merge takes in one answer about an item: it is put in the place of an older one, or it has left.
func (h *keptList[N]) merge(k keptKind[N], n N) {
	i := h.find(k, k.number(&n))
	switch {
	case i >= 0 && k.updated(&n) < k.updated(&h.Items[i]):
	case !k.holds(&n):
		if i >= 0 {
			h.Items = slices.Delete(h.Items, i, i+1)
		}
	case i >= 0:
		h.Items[i] = n
	default:
		h.Items = append(h.Items, n)
	}
}

// keptPage sends one request. names are what the ids that it asks for were called.
func keptPage[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N], req pager.Request, vars map[string]any, names map[string]string) (*keptAnswer[N], error) {
	ids := slices.Sorted(maps.Keys(names))
	if ids == nil {
		ids = []string{}
	}
	vars["owner"], vars["name"], vars["first"], vars["after"], vars["ids"] = repo.Owner, repo.Name, req.Size, nil, ids
	if req.Cursor != "" {
		vars["after"] = req.Cursor
	}
	maps.Copy(vars, k.vars)
	type count struct {
		TotalCount *int `json:"totalCount"`
	}
	var w struct {
		Data struct {
			Repository *struct {
				NameWithOwner string `json:"nameWithOwner"`
				Items         *struct {
					PageInfo gqlCursorInfo `json:"pageInfo"`
					Nodes    []*N          `json:"nodes"`
				} `json:"items"`
				Newest *struct {
					Nodes []struct {
						UpdatedAt string `json:"updatedAt"`
					} `json:"nodes"`
				} `json:"newest"`
				Open, Merged, Closed, Kept count
			} `json:"repository"`
			Names []*struct {
				Typename          string `json:"__typename"`
				ID, Name, Login   string
				IsCrossRepository *bool
				HeadRepository    *struct {
					NameWithOwner string `json:"nameWithOwner"`
				}
			} `json:"names"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
			Path    []any  `json:"path"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": k.query, "variables": vars}, &w); err != nil {
		return nil, err
	}
	for _, e := range w.Errors {
		if len(e.Path) == 0 || e.Path[0] != "names" {
			return nil, Unverifiable("kept-list GraphQL error: "+e.Message, nil)
		}
	}
	r := w.Data.Repository
	if r == nil || r.NameWithOwner == "" || r.Items == nil || r.Items.PageInfo.HasNextPage == nil || r.Items.Nodes == nil || r.Newest == nil {
		return nil, Unverifiable("the kept-list answer for "+repo.Slug()+" is incomplete", nil)
	}
	if len(w.Errors) > 0 || len(w.Data.Names) != len(ids) {
		return nil, errKeptMoved
	}
	for _, n := range w.Data.Names {
		said := ""
		switch {
		case n == nil:
			return nil, errKeptMoved
		case n.Typename == "Label":
			said = "Label " + n.Name
		case n.Typename == "PullRequest":
			said = keptFork(n.IsCrossRepository, n.HeadRepository)
		default:
			said = n.Typename + " " + n.Login
		}
		if was, asked := names[n.ID]; !asked || was != said {
			return nil, errKeptMoved
		}
	}
	out := &keptAnswer[N]{home: r.NameWithOwner}
	counts := map[string]count{"OPEN": r.Open, "MERGED": r.Merged, "CLOSED": r.Closed}
	if k.vars != nil {
		counts = map[string]count{k.states[0]: r.Kept} // one count for all that the list holds
	}
	for state, c := range counts {
		if !slices.Contains(k.states, state) {
			continue
		}
		if c.TotalCount == nil {
			return nil, Unverifiable("the kept-list answer for "+repo.Slug()+" has no count", nil)
		}
		out.count += *c.TotalCount
	}
	for _, n := range r.Newest.Nodes {
		at, err := time.Parse(time.RFC3339, n.UpdatedAt)
		if err != nil {
			return nil, Unverifiable("the kept-list answer for "+repo.Slug()+" has an unreadable time", err)
		}
		out.newest = at.UTC()
	}
	for _, n := range r.Items.Nodes {
		if n == nil || k.number(n) <= 0 || !k.sound(n) {
			return nil, Unverifiable("the kept-list answer for "+repo.Slug()+" has an incomplete item", nil)
		}
		if _, err := time.Parse(time.RFC3339, k.updated(n)); err != nil {
			return nil, Unverifiable("the kept-list answer for "+repo.Slug()+" has an unreadable time", err)
		}
		out.page.Items = append(out.page.Items, *n)
	}
	out.page.More, out.page.Next = *r.Items.PageInfo.HasNextPage, r.Items.PageInfo.EndCursor
	return out, nil
}

type gqlCursorInfo struct {
	HasNextPage *bool  `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

func loadKept[N any](api string, repo ForgeRepo, name string) *keptList[N] {
	dir, err := StateDir()
	if err != nil {
		return nil
	}
	dir = filepath.Join(dir, "kept-lists")
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	file := strings.ToLower(repo.Owner+"__"+repo.Name) + "." + name
	if api != GitHubAPIBase {
		file += "." + Sha256Hex([]byte(api))[:12]
	}
	return loadKeptFile(&keptList[N]{Schema: keptSchema, API: api, Repo: strings.ToLower(repo.Slug()), path: filepath.Join(dir, file+".json.gz")})
}

// loadKeptFile gives what is on disk for of, and an empty list where that is nothing usable.
func loadKeptFile[N any](of *keptList[N]) *keptList[N] {
	fresh := &keptList[N]{Schema: of.Schema, API: of.API, Repo: of.Repo, path: of.path}
	raw, err := os.ReadFile(fresh.path)
	if err != nil {
		return fresh
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return fresh
	}
	if raw, err = io.ReadAll(z); err != nil { // to the checksum behind the last byte
		return fresh
	}
	h := &keptList[N]{}
	if json.Unmarshal(raw, h) != nil || h.Schema != fresh.Schema || h.API != fresh.API || h.Repo != fresh.Repo {
		return fresh
	}
	h.path = fresh.path
	return h
}

// keptDays is how long a list that nobody reads any more stays on the disk.
const keptDays = 7 * 24 * time.Hour

func (h *keptList[N]) save() error {
	if all, err := os.ReadDir(filepath.Dir(h.path)); err == nil {
		for _, e := range all {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > keptDays {
				_ = os.Remove(filepath.Join(filepath.Dir(h.path), e.Name()))
			}
		}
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
	return nil
}
