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
	"regexp"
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
// credential, proves it: it comes from the same repository, by its id and not only by its name, it
// holds nothing that is not merged in, it counts as many items as are kept, and every name that can
// change while the update time stands (of a label, an account, a fork) is still what it was. Without
// that proof the list is walked afresh, and when that does not help either, or anything at all fails,
// the caller makes the plain read and gets its answer or its error. So a kept list is never why
// something is missing, but for this:
//
// How stale it can be: as the plain read, but for an update that the forge first serves more than
// keptOverlap after the time it stamped on it, and that leaves the count as it is (a label, a title)
// or is of a list that is longer than its window, where a higher count says nothing. That one is seen
// when the item is updated again, or by the next whole walk, so at most keptWalkAgain later. A reader
// that decides by a label what is dispatched or trusted must not use these lists for it: statusgen
// asks deskread for --live, and scanloop's trust gate reads every author and thread from the forge.

const (
	keptSchema = 1
	// keptOverlap is how far before the newest update of the last read the next one goes back, for an
	// update that the forge had stamped and did not serve yet.
	keptOverlap = 20 * time.Minute
	// keptWalkAgain is how old the last whole walk may be.
	keptWalkAgain = 12 * time.Hour
	// keptRest is how long a list that does not add up, even walked afresh, is left to the plain read.
	// One that has too many names is left to it for keptWalkAgain.
	keptRest = time.Hour
	// keptNews bounds the requests of one pass over what is new; a longer way back is walked whole.
	keptNews = 8
	// keptPasses is how often what is new is read again because it took several requests.
	keptPasses = 4
	// keptNames is how many names one field checks, and keptNameSlots how many such fields a request
	// has, so that all the names of a list are in the one request that proves it.
	keptNames     = 100
	keptNameSlots = 50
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
	// errKeptNames says so of one with more names than a request can check.
	errKeptNames = fmt.Errorf("%w: too many names", errKeptUnfit)
)

// errKeptRefused marks the forge's word that this caller may not see the repository, or that there is none.
type errKeptRefused struct{ error }

func (e errKeptRefused) Unwrap() error { return e.error }

// keptNamesQuery puts the fields that check names into a query.
func keptNamesQuery(query string) string {
	var vars, names strings.Builder
	for i := range keptNameSlots {
		_, _ = fmt.Fprintf(&vars, ",$ids%d:[ID!]!,$has%d:Boolean!", i, i)
		_, _ = fmt.Fprintf(&names, " names%d:nodes(ids:$ids%d)@include(if:$has%d){__typename ...on Label{id name} ...on User{id login} ...on Bot{id login} ...on Organization{id login} ...on Mannequin{id login} ...on PullRequest{id isCrossRepository headRepository{nameWithOwner}}}", i, i, i)
	}
	return strings.NewReplacer("NAMEVARS", vars.String(), "NAMES", names.String()).Replace(query)
}

const (
	// Both ask, under "names", once more for what can change while the update time stands, by its own id.
	ghKeptIssuesText = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[IssueState!],$labels:[String!],$since:DateTime,$by:IssueOrder!,$keep:[IssueState!],$tag:[String!]NAMEVARS){repository(owner:$owner,name:$name){id nameWithOwner items:issues(states:$states,labels:$labels,filterBy:{since:$since},first:$first,after:$after,orderBy:$by){pageInfo{hasNextPage endCursor} nodes{number title state url createdAt updatedAt closedAt labels(first:100){pageInfo{hasNextPage} nodes{id name}} author{login __typename ...on User{id databaseId} ...on Bot{id databaseId} ...on Organization{id databaseId} ...on Mannequin{id databaseId}}}} newest:issues(first:1,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{updatedAt}} kept:issues(states:$keep,labels:$tag){totalCount}} NAMES}`

	ghKeptChangesText = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[PullRequestState!],$by:IssueOrder!NAMEVARS){repository(owner:$owner,name:$name){id nameWithOwner items:pullRequests(states:$states,first:$first,after:$after,orderBy:$by){pageInfo{hasNextPage endCursor} nodes{id number state headRefOid headRefName baseRefName title body mergedAt mergeCommit{oid} updatedAt isCrossRepository headRepository{nameWithOwner} author{login __typename ...on User{id databaseId} ...on Bot{id databaseId} ...on Organization{id databaseId} ...on Mannequin{id databaseId}}}} newest:pullRequests(first:1,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{updatedAt}} open:pullRequests(states:OPEN){totalCount} merged:pullRequests(states:MERGED){totalCount} closed:pullRequests(states:CLOSED){totalCount}} NAMES}`
)

var (
	ghKeptIssuesQuery  = keptNamesQuery(ghKeptIssuesText)
	ghKeptChangesQuery = keptNamesQuery(ghKeptChangesText)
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
	plain       string         // what the plain read calls itself in an error
	rest        bool           // the plain read is REST, which has a quota and an outage of its own
	shrinks     bool           // the plain read asks again for less where the forge did not finish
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

// keptFile is what each kept file says of itself, and where it is.
type keptFile struct {
	Schema int    `json:"schema"`
	API    string `json:"api"`
	Who    string `json:"who"` // whose answers these are (keptWho)
	Repo   string `json:"repo"`

	path string
}

type keptList[N any] struct {
	keptFile
	Home   string    `json:"home"`   // the repository as the forge named it
	RepoID string    `json:"repoId"` // and its id, which another one that takes the name does not have
	Walked time.Time `json:"walked"` // the last whole walk; zero: there is no list
	Since  time.Time `json:"since"`  // everything updated before this is in Items as it was then
	Rest   time.Time `json:"rest"`   // not to be used before this
	More   bool      `json:"more"`   // Items is only the start of the list
	Items  []N       `json:"items"`
}

type keptAnswer[N any] struct {
	page   pager.Page[N]
	home   string
	repoID string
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
		name: "open-issues", plain: "list-issues", query: ghKeptIssuesQuery, states: states, walkBy: "CREATED_AT",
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
	items, r := readKept(g, repo, kind)
	if r.err != nil {
		return nil, r.err
	} else if !r.ok {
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
	kind.rest = true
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
	items, r := readKept(g, repo, kind)
	if r.err != nil {
		return nil, r.err
	} else if !r.ok {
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
		name: "changes-" + strings.ToLower(strings.Join(want, "-")), plain: "list-changes", shrinks: true, query: ghKeptChangesQuery, states: want, walkBy: "UPDATED_AT",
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
	items, r := readKept(g, repo, kind)
	if r.err != nil {
		return nil, r.err
	} else if !r.ok {
		return g.listChanges(repo, states, r.halved)
	}
	out := &ChangeList{PageCap: forgeListChangesWindow / forgeListChangesPage, Incomplete: r.count > forgeListChangesWindow}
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

// keptResult says what came of a kept read.
type keptResult struct {
	ok     bool // the items are the answer
	count  int  // and so many the forge counts
	err    error
	halved int // how often the plain read is to halve its pages, for what was not finished here
}

// readKept brings the kept list up to date and gives its items. Without ok the plain read must answer,
// but where the forge has refused in a way that it would refuse that too: then err is the answer, and
// nothing more is sent.
func readKept[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N]) (items []N, r keptResult) {
	if !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return nil, r
	}
	now := g.clock() // of this machine: it says how old a walk is, and nothing about an item
	h := loadKept[N](g, repo, k.name)
	if h == nil || now.Before(h.Rest) && h.Rest.Sub(now) <= keptWalkAgain {
		return nil, r
	}
	had := len(h.Items)
	err := errKeptMoved
	halved := 1
	if age := now.Sub(h.Walked); age >= 0 && age < keptWalkAgain {
		r.count, err = keptUpdate(g, repo, k, h, false)
	}
	if errors.Is(err, errKeptMoved) {
		h.Home, h.RepoID, h.Walked, h.Since, h.Rest, h.More, h.Items = "", "", time.Time{}, time.Time{}, time.Time{}, false, nil
		halved = 2 // a walk asks for less by itself
		if r.count, err = keptWalk(g, repo, k, h); err == nil {
			h.Walked = now
		}
	}
	if err == nil && (len(h.Items) == 0 || 2*len(h.Items) < had) {
		err = errKeptUnfit // that nothing is there, or that much of it is gone, is for the plain read to say
	}
	if errors.Is(err, errKeptMoved) || errors.Is(err, errKeptUnfit) {
		h.Walked, h.Items, h.Rest = time.Time{}, nil, now.Add(keptRest)
		if errors.Is(err, errKeptNames) {
			h.Rest = now.Add(keptWalkAgain)
		}
		_ = h.save()
		return nil, r
	}
	if err != nil { // what is on disk is as good as it was
		var stalled *pager.ExhaustedError
		switch {
		case ForgeLimitSpent(err):
			if !k.rest || !GraphQLQuotaSpent(err) {
				r.err = err
			}
		case keptRefusal(err):
			dropKept(g, repo)
			if !k.rest {
				r.err = err
			}
		case errors.As(err, &stalled) || ghReadClass(err) == pager.Transient:
			r.halved = halved
		}
		return nil, r
	}
	_ = h.save() // without it the next read has more to ask
	r.ok = true
	return h.Items, r
}

// tries is how a kept read takes a page that the forge did not finish. It asks for less only in a walk
// of a list whose plain read does so too. Otherwise the plain read is next, and is all that is sent.
func (k keptKind[N]) tries(walked bool) func(error) pager.Class {
	if k.shrinks && walked {
		return ghReadClass
	}
	return func(error) pager.Class { return pager.Stop }
}

// keptRefusal reports whether err says that this caller may not read the repository.
func keptRefusal(err error) bool {
	var refused errKeptRefused
	return errors.As(err, &refused) || (IsForgeNotFound(err) || IsForgeForbidden(err)) && !ForgeLimitSpent(err)
}

// keptRepoPath is a repository, or one of its lists: a refusal of such a path is about the repository,
// where that of one issue may be about the issue.
var keptRepoPath = regexp.MustCompile(`^/repos/([^/?]+)/([^/?]+)(?:/(?:issues|pulls|labels|branches|commits))?(?:\?.*)?$`)

// dropRefused forgets what is kept of a repository that the forge does not show this caller any more.
func (g *GitHubForge) dropRefused(method, path string, err error) {
	if m := keptRepoPath.FindStringSubmatch(path); m != nil && method == http.MethodGet && keptRefusal(err) {
		dropKept(g, ForgeRepo{Owner: m[1], Name: m[2]})
	}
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
			h.Home, h.RepoID, h.Since = a.home, a.repoID, a.newest
		} else if !h.from(a) {
			return pager.Page[N]{}, errKeptMoved
		}
		count = a.count
		return a.page, nil
	}
	policy := pager.Policy{PageSize: k.page, MinPageSize: k.minPage, MaxItems: k.window, MaxRetries: forgeListChangesRetries, Classify: k.tries(true)}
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
	return keptUpdate(g, repo, k, h, true)
}

// from says whether an answer comes from the repository that the list is of.
func (h *keptList[N]) from(a *keptAnswer[N]) bool {
	return h.RepoID != "" && h.RepoID == a.repoID && h.Home == a.home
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
// until one answer holds all that is new. That answer has the count too. Only the first look goes back
// by the whole keptOverlap. A further one, and one where walked says that all was read just now, is
// over where the last one began: where much moves, one answer could never hold more.
func keptUpdate[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N], h *keptList[N], walked bool) (int, error) {
	names := h.names(k)
	if len(names) > keptNames*keptNameSlots {
		return 0, errKeptNames
	}
	reads := 0
	seen := h.Since // all that was updated before is in Items. Zero: there was nothing yet
	var order []int // of the items that were looked at, newest first
	for pass := range keptPasses {
		var from time.Time // how far the look goes back at most
		if !seen.IsZero() {
			from = seen.Add(-keptOverlap)
		}
		again := walked || pass > 0
		pages := 0
		var newest time.Time
		var look []int
		count := 0
		fetch := func(_ context.Context, req pager.Request) (pager.Page[struct{}], error) {
			var check map[string]string
			if req.Cursor == "" {
				check = names
			}
			a, err := keptPage(g, repo, k, req, k.news(from), check)
			if err != nil {
				return pager.Page[struct{}]{}, err
			}
			if !h.from(a) {
				return pager.Page[struct{}]{}, errKeptMoved
			}
			if pages++; pages == 1 {
				newest, count = a.newest, a.count
			}
			past, enough := false, false
			for i := range a.page.Items {
				n := &a.page.Items[i]
				look = append(look, k.number(n))
				at, _ := time.Parse(time.RFC3339, k.updated(n)) // keptPage has checked it
				if past = at.Before(from); past {
					break
				}
				enough = enough || again && at.Before(seen)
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
			return pager.Page[struct{}]{More: a.page.More && !past && !enough, Next: a.page.Next}, nil
		}
		_, err := pager.Walk(context.Background(), pager.Policy{PageSize: k.page, MinPageSize: k.minPage, MaxRequests: keptNews,
			MaxRetries: forgeListChangesRetries, Classify: k.tries(walked)}, nil, fetch)
		var long *pager.BudgetError
		if errors.As(err, &long) {
			return 0, errKeptMoved
		} else if err != nil {
			return 0, err
		}
		if !again && newest.After(h.Since) {
			h.Since = newest // the next read goes back from what this first look saw
		}
		if newest.After(seen) {
			seen = newest
		}
		order = append(look, order...)
		if pages > 1 {
			continue
		}
		// Items of the same second stand as the forge has them, by the last look at each.
		place := map[int]int{}
		for i, n := range slices.Backward(order) {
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

// keptError is an error that a GraphQL answer carries.
type keptError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Path    []any  `json:"path"`
}

func (e keptError) field() (name string) {
	if len(e.Path) > 0 {
		name, _ = e.Path[0].(string)
	}
	return name
}

// as is the error of the read called what. That there is no such repository is a refusal of it.
func (e keptError) as(what string) error {
	err := Unverifiable(what+" GraphQL error: "+e.Message, nil)
	if e.Type == "NOT_FOUND" && e.field() == "repository" && len(e.Path) == 1 {
		return errKeptRefused{err}
	}
	return err
}

// keptPage sends one request. names are what the ids that it asks for were called.
func keptPage[N any](g *GitHubForge, repo ForgeRepo, k keptKind[N], req pager.Request, vars map[string]any, names map[string]string) (*keptAnswer[N], error) {
	ids := slices.Sorted(maps.Keys(names))
	vars["owner"], vars["name"], vars["first"], vars["after"] = repo.Owner, repo.Name, req.Size, nil
	if req.Cursor != "" {
		vars["after"] = req.Cursor
	}
	for i := range keptNameSlots {
		some := ids[min(i*keptNames, len(ids)):min((i+1)*keptNames, len(ids))]
		vars[fmt.Sprintf("ids%d", i)], vars[fmt.Sprintf("has%d", i)] = append([]string{}, some...), len(some) > 0
	}
	maps.Copy(vars, k.vars)
	type count struct {
		TotalCount *int `json:"totalCount"`
	}
	type named struct {
		Typename          string `json:"__typename"`
		ID, Name, Login   string
		IsCrossRepository *bool
		HeadRepository    *struct {
			NameWithOwner string `json:"nameWithOwner"`
		}
	}
	var w struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []keptError                `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": k.query, "variables": vars}, &w); err != nil {
		return nil, err
	}
	for _, e := range w.Errors {
		if !strings.HasPrefix(e.field(), "names") {
			return nil, e.as(k.plain)
		}
	}
	var r *struct {
		ID            string `json:"id"`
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
	}
	if json.Unmarshal(w.Data["repository"], &r) != nil || r == nil || r.ID == "" || r.NameWithOwner == "" || r.Items == nil || r.Items.PageInfo.HasNextPage == nil || r.Items.Nodes == nil || r.Newest == nil {
		return nil, Unverifiable("the kept-list answer for "+repo.Slug()+" is incomplete", nil)
	}
	if len(w.Errors) > 0 {
		return nil, errKeptMoved
	}
	heard := 0
	for i := 0; i*keptNames < len(ids); i++ {
		var some []*named
		if json.Unmarshal(w.Data[fmt.Sprintf("names%d", i)], &some) != nil {
			return nil, errKeptMoved
		}
		for _, n := range some {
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
			heard++
		}
	}
	if heard != len(ids) {
		return nil, errKeptMoved
	}
	out := &keptAnswer[N]{home: r.NameWithOwner, repoID: r.ID}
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

// keptWho names whose answers a kept file holds: the App, the installation and the permissions that the
// token was granted, or, where that is not recorded, this one token. Two callers that differ in it never
// see each other's lists. It is a digest, so the file says nothing of either.
func (g *GitHubForge) keptWho() string {
	who := githubAdmissionOf(g.Token)
	if who == "" {
		who = "token\n" + g.Token
	}
	return Sha256Hex([]byte(g.baseURL() + "\n" + who))[:24]
}

func keptDir() (string, error) {
	dir, err := StateDir()
	return filepath.Join(dir, "kept-lists"), err
}

// keptFileOf is where this caller keeps a list of a repository, or nil where nothing can be kept.
// The file is <owner>__<name>.<list>.<who>.json.gz. Neither the list nor who has a dot in it.
func (g *GitHubForge) keptFileOf(repo ForgeRepo, list string) *keptFile {
	dir, err := keptDir()
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	PruneKept()
	file := strings.ToLower(repo.Owner+"__"+repo.Name) + "." + list + "." + g.keptWho() + ".json.gz"
	return &keptFile{Schema: keptSchema, API: g.baseURL(), Who: g.keptWho(), Repo: strings.ToLower(repo.Slug()), path: filepath.Join(dir, file)}
}

func loadKept[N any](g *GitHubForge, repo ForgeRepo, name string) *keptList[N] {
	f := g.keptFileOf(repo, name)
	if f == nil {
		return nil
	}
	return loadKeptFile(&keptList[N]{keptFile: *f})
}

// dropKept removes all that is kept of a repository for this caller.
func dropKept(g *GitHubForge, repo ForgeRepo) {
	dir, err := keptDir()
	if err != nil {
		return
	}
	all, _ := os.ReadDir(dir)
	for _, e := range all {
		of, mine := strings.CutSuffix(e.Name(), "."+g.keptWho()+".json.gz")
		if at := strings.LastIndexByte(of, '.'); mine && at > 0 && of[:at] == strings.ToLower(repo.Owner+"__"+repo.Name) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// loadKeptFile gives what is on disk for of, and an empty list where that is nothing usable.
func loadKeptFile[N any](of *keptList[N]) *keptList[N] {
	h := &keptList[N]{}
	if !of.read(h, &h.keptFile) {
		return &keptList[N]{keptFile: of.keptFile}
	}
	return h
}

// read puts what is on disk into list, whose own keptFile is head, and reports whether all of it is
// there, undamaged and what f is of. If not, list is not to be used.
func (f keptFile) read(list any, head *keptFile) bool {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return false
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	if raw, err = io.ReadAll(z); err != nil { // to the checksum behind the last byte
		return false
	}
	if json.Unmarshal(raw, list) != nil {
		return false
	}
	head.path = f.path
	return *head == f
}

// KeptAnswerMaxAge is how long an answer that nobody reads any more stays on the disk. Private
// repositories' text is among them.
const KeptAnswerMaxAge = 7 * 24 * time.Hour

// PruneKept removes what was not used for KeptAnswerMaxAge, of every repository and every caller. Each command
// that reads GitHub comes by here, whatever it reads, so a list goes also where no other is kept.
func PruneKept() {
	dir, err := keptDir()
	if err != nil {
		return
	}
	all, _ := os.ReadDir(dir) // a few files, and nothing where no list was ever kept
	for _, e := range all {
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > KeptAnswerMaxAge {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func (h *keptList[N]) save() error { return h.write(h) }

// write replaces what is on disk by list, in one step, and readable by nobody else.
func (f keptFile) write(list any) error {
	PruneKept()
	var buf bytes.Buffer
	z, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err := errors.Join(json.NewEncoder(z).Encode(list), z.Close()); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".tmp-*") // 0600
	if err != nil {
		return err
	}
	_, err = tmp.Write(buf.Bytes())
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), f.path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}
