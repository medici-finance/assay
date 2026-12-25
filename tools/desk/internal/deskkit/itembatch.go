package deskkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// ItemBatchSize is how many items one query asks for.
const ItemBatchSize = 50

// itemBatchTries is how many requests in a row may go without an answer before the forge counts as
// down and the rest of the items are given up: 50 items halved four times.
const itemBatchTries = 31

// ItemKind is one read of one issue or change that many items can share a query for.
type ItemKind string

const (
	ItemIssue          ItemKind = "issue"
	ItemIssueComments  ItemKind = "issue comments"
	ItemIssueTrust     ItemKind = "issue trust"
	ItemIssueStates    ItemKind = "issue states"
	ItemChange         ItemKind = "change"
	ItemChangeComments ItemKind = "change comments"
	ItemChangeTrust    ItemKind = "change trust"
	ItemReviews        ItemKind = "reviews"
)

// ItemRead is the answer for one item: the field of its kind, or Err.
//
// The Change of a batch leaves out what its query does not select: NodeID, BaseSHA, UpdatedAt,
// Labels, Mergeable and MergeStateStatus.
type ItemRead struct {
	Issue    *Issue
	Comments []Comment
	Trust    *TrustPayload
	States   *IssueStateHistory
	Change   *PullRequest
	Reviews  []Review
	Err      error
}

// ReadItem reads one item by the operation of its kind.
func ReadItem(f Forge, repo ForgeRepo, kind ItemKind, number int) (r ItemRead) {
	switch kind {
	case ItemIssue:
		r.Issue, r.Err = f.GetIssueTyped(repo, number, TargetIssue)
	case ItemIssueComments:
		r.Comments, r.Err = f.ListCommentsTyped(repo, number, TargetIssue)
	case ItemChangeComments:
		r.Comments, r.Err = f.ListCommentsTyped(repo, number, TargetChange)
	case ItemIssueTrust:
		r.Trust, r.Err = f.IssueTrustEvents(repo, number)
	case ItemChangeTrust:
		r.Trust, r.Err = f.PRTrustEvents(repo, number)
	case ItemIssueStates:
		r.States, r.Err = f.IssueStateEvents(repo, number)
	case ItemChange:
		r.Change, r.Err = f.GetPullRequest(repo, number)
	case ItemReviews:
		r.Reviews, r.Err = f.ReviewsAtHead(repo, number)
	default:
		r.Err = Refused("no read of the kind " + string(kind))
	}
	return r
}

type itemBatchReader interface {
	itemBatch(ForgeRepo, ItemKind, []int) map[int]ItemRead
}

// CanBatchItems looks only through our own wrappers: an unknown one keeps its own guard on
// every read.
func CanBatchItems(f Forge) bool {
	switch v := f.(type) {
	case *GitHubForge:
		return true
	case *outboundForge:
		return CanBatchItems(v.Forge)
	case *readOnlyForge:
		return CanBatchItems(v.inner)
	}
	return false
}

func (o *outboundForge) itemBatch(repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	return ReadItems(o.Forge, repo, kind, numbers)
}

func (r *readOnlyForge) itemBatch(repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	return ReadItems(r.inner, repo, kind, numbers)
}

// ReadItems reads one kind for at most ItemBatchSize items of one repository. Every number asked
// for is in the answer. What it holds is what ReadItem gives for that item: an item that one page
// cannot hold, or whose account the query describes too little, is read again by ReadItem.
func ReadItems(f Forge, repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	numbers = slices.Compact(slices.Sorted(slices.Values(numbers)))
	refuse := func(why string) map[int]ItemRead { return itemFailures(numbers, Refused(why)) }
	switch {
	case !ValidRepoSlug(repo.Slug()):
		return refuse(fmt.Sprintf("%q is not one owner/name", repo.Slug()))
	case len(numbers) > ItemBatchSize:
		return refuse(fmt.Sprintf("%d items are more than one query asks for (%d)", len(numbers), ItemBatchSize))
	case len(numbers) > 0 && (numbers[0] <= 0 || int64(numbers[len(numbers)-1]) > 1<<31-1):
		return refuse("an item number is out of range")
	}
	if _, known := itemBatchKinds[kind]; known && len(numbers) > 1 && CanBatchItems(f) {
		return f.(itemBatchReader).itemBatch(repo, kind, numbers)
	}
	out := map[int]ItemRead{}
	for _, n := range numbers {
		out[n] = ReadItem(f, repo, kind, n)
	}
	return out
}

func itemFailures(numbers []int, err error) map[int]ItemRead {
	out := map[int]ItemRead{}
	for _, n := range numbers {
		out[n] = ItemRead{Err: err}
	}
	return out
}

const (
	itemActor = `login __typename ...on User{databaseId} ...on Bot{databaseId}`
	itemPage  = `pageInfo{hasNextPage}`

	itemCommentsSelection = `comments(first:100){` + itemPage + ` nodes{id databaseId body isMinimized createdAt updatedAt url author{login __typename ...on User{databaseId} ...on Bot{databaseId} ...on Organization{databaseId} ...on Mannequin{databaseId}}}}`

	// Asks for fewer threads than PRTrustQuery: the forge charges for what a query may return.
	itemChangeTrustSelection = `lastEditedAt comments(first:100){` + itemEvents + `} reviews(first:100){` + itemPage + ` nodes{submittedAt lastEditedAt author{` + itemActor + `}}} reviewThreads(first:20){` + itemPage + ` nodes{comments(first:30){` + itemEvents + `}}}`
	itemEvents               = itemPage + ` nodes{createdAt lastEditedAt author{` + itemActor + `}}`
)

// itemBatchKind is one row of the table: what is asked of each item, which lists must be in the
// answer, and how it reads. read says false when only ReadItem can tell.
type itemBatchKind struct {
	field, selection string
	lists            []string
	read             func(repo ForgeRepo, number int, raw json.RawMessage) (ItemRead, bool)
}

var itemBatchKinds = map[ItemKind]itemBatchKind{
	ItemIssue: {"issue", `title state body url createdAt updatedAt author{` + itemActor + `} labels(first:100){` + itemPage + ` nodes{name}} closes:timelineItems(last:1,itemTypes:[CLOSED_EVENT]){` + itemPage + ` nodes{...on ClosedEvent{actor{` + itemActor + `}}}}`,
		[]string{"labels", "closes"}, itemReadIssue},
	ItemIssueComments:  {"issue", itemCommentsSelection, []string{"comments"}, itemReadComments},
	ItemChangeComments: {"pullRequest", itemCommentsSelection, []string{"comments"}, itemReadComments},
	ItemIssueTrust:     {"issue", issueTrustSelection, []string{"comments"}, itemReadTrust},
	ItemChangeTrust:    {"pullRequest", itemChangeTrustSelection, []string{"comments", "reviews", "reviewThreads"}, itemReadTrust},
	ItemIssueStates:    {"issue", issueStatesSelection, []string{"timelineItems", "closedByPullRequestsReferences"}, itemReadStates},
	ItemChange: {"pullRequest", `state isDraft merged mergedAt mergeCommit{oid} title body url changedFiles headRefOid headRefName baseRefName headRepository{nameWithOwner} baseRepository{nameWithOwner} author{` + itemActor + `}`,
		nil, itemReadChange},
	ItemReviews: {"pullRequest", `reviews(first:100){` + itemPage + ` nodes{url state body submittedAt commit{oid} author{` + itemActor + `}}}`,
		[]string{"reviews"}, itemReadReviews},
}

// itemBatchQuery is one fixed text per kind, with a slot for every item; an unused slot is skipped.
func itemBatchQuery(kind ItemKind) string {
	k := itemBatchKinds[kind]
	var vars, fields strings.Builder
	for i := range ItemBatchSize {
		fmt.Fprintf(&vars, ",$n%d:Int!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&fields, "a%d:%s(number:$n%d)@include(if:$use%d){...item} ", i, k.field, i, i)
	}
	on := map[string]string{"issue": "Issue", "pullRequest": "PullRequest"}[k.field]
	return `fragment item on ` + on + `{number repository{nameWithOwner} ` + k.selection + `} query($owner:String!,$name:String!` + vars.String() +
		`){repository(owner:$owner,name:$name){nameWithOwner ` + fields.String() + `}}`
}

// ForgeLimitSpentText opens the reason of every item that was not read because of the limit.
const ForgeLimitSpentText = "the forge's rate limit is used up"

// rateLimitText is the forge's word for a used-up limit, in whichever answer it stands.
var rateLimitText = regexp.MustCompile(`(?i)rate.?limit|too many requests|abuse detection`)

// ForgeLimitSpent reports whether err says that the forge's rate limit is used up. It is wider than
// IsForgeRateLimited, which decides whether a poller goes on: it reads the forge's message too.
func ForgeLimitSpent(err error) bool {
	var ae *ForgeAPIError
	return IsForgeRateLimited(err) || errors.As(err, &ae) && rateLimitText.MatchString(ae.Message) || err != nil && rateLimitText.MatchString(err.Error())
}

// errAsk says that a smaller request may succeed where this one did not.
type errAsk struct{ error }

func (e errAsk) Unwrap() error { return e.error }

// itemBatch halves a request that the forge could not finish, down to single reads, so an item that
// is too much for the forge costs only itself. n items take at most 2n-1 requests, plus the own read
// of each item that a shared answer does not hold. The wide requests go first: one answer shows that the forge is up.
func (g *GitHubForge) itemBatch(repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return itemFailures(numbers, Refused("this read serves only "+g.onlyRepo+"; "+repo.Slug()+" is another repository"))
	}
	out := map[int]ItemRead{}
	answered := false
	for queue, sent := [][]int{numbers}, 1; len(queue) > 0; sent++ {
		group := queue[0]
		queue = queue[1:]
		var got map[int]ItemRead
		var err error
		if len(group) == 1 {
			one := ReadItem(g, repo, kind, group[0])
			got = map[int]ItemRead{group[0]: one}
			answered = answered || one.Err == nil
			if ForgeLimitSpent(one.Err) {
				err = Unverifiable("could-not-check: "+string(kind)+" of "+repo.Slug()+": "+ForgeLimitSpentText, one.Err)
			}
		} else if got, err = g.itemGroup(repo, kind, group); err == nil {
			answered = true
		}
		maps.Copy(out, got)
		var again errAsk
		switch {
		case errors.As(err, &again) && (answered || sent < itemBatchTries):
			queue = append(queue, group[:len(group)/2], group[len(group)/2:])
		case err != nil:
			for _, rest := range append(queue, group) {
				maps.Copy(out, itemFailures(rest, err))
			}
			return out
		}
	}
	return out
}

// itemGroup sends one query. An error is about all of the items.
func (g *GitHubForge) itemGroup(repo ForgeRepo, kind ItemKind, numbers []int) (map[int]ItemRead, error) {
	fail := func(why string, cause error) error {
		return Unverifiable(fmt.Sprintf("could-not-check: the %s read of %d items of %s: %s", kind, len(numbers), repo.Slug(), why), cause)
	}
	const spent = ForgeLimitSpentText

	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	at := map[string]int{}
	for i := range ItemBatchSize {
		n := 0
		if i < len(numbers) {
			n = numbers[i]
			at[fmt.Sprintf("a%d", i)] = n
		}
		vars[fmt.Sprintf("n%d", i)], vars[fmt.Sprintf("use%d", i)] = n, n > 0
	}
	var wire struct {
		Data struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Path    []any  `json:"path"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": itemBatchQuery(kind), "variables": vars}, &wire); err != nil {
		switch {
		case ForgeLimitSpent(err):
			return nil, fail(spent, err)
		case ghReadClass(err) == pager.Transient || IsForgeBodyOverCap(err):
			return nil, errAsk{fail("the forge did not finish the answer", err)}
		}
		return nil, fail("the read failed", err)
	}
	broken := map[int]string{}
	for _, e := range wire.Errors {
		if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			return nil, fail(spent+": "+e.Message, nil)
		}
	}
	for _, e := range wire.Errors {
		if len(e.Path) == 1 && e.Path[0] == "repository" {
			return nil, fail("the forge does not give the repository: "+e.Message, nil)
		}
		n := 0
		if len(e.Path) > 1 && e.Path[0] == "repository" {
			slot, _ := e.Path[1].(string)
			n = at[slot]
		}
		if n == 0 {
			// It does not say which item it is about, so it is about all of them.
			return nil, errAsk{fail("the forge answered with an error: "+e.Message, nil)}
		}
		broken[n] = e.Message
	}

	home := string(wire.Data.Repository["nameWithOwner"]) // not repo itself: a renamed one says its new name
	out := map[int]ItemRead{}
	for slot, n := range at {
		lost := func(why string) {
			out[n] = ItemRead{Err: Unverifiable(fmt.Sprintf("could-not-check: %s of %s#%d: %s", kind, repo.Slug(), n, why), nil)}
		}
		raw := wire.Data.Repository[slot]
		var is struct {
			Number     int `json:"number"`
			Repository struct {
				NameWithOwner json.RawMessage `json:"nameWithOwner"`
			} `json:"repository"`
		}
		if why, bad := broken[n]; bad {
			lost(why)
			continue
		} else if len(raw) == 0 || string(raw) == "null" {
			lost("the forge answered nothing for this number")
			continue
		} else if json.Unmarshal(raw, &is) != nil || is.Number != n || len(home) < 3 || string(is.Repository.NameWithOwner) != home {
			lost("the forge answered for another number or repository")
			continue
		}
		more, err := cutShort(raw, itemBatchKinds[kind].lists)
		if err != nil {
			lost(err.Error())
			continue
		}
		read, whole := ItemRead{}, false
		if !more {
			read, whole = itemBatchKinds[kind].read(repo, n, raw)
		}
		if !whole {
			read = ReadItem(g, repo, kind, n)
		}
		out[n] = read
	}
	return out, nil
}

// cutShort says whether any list in an item goes on after its page. A list that is absent, or that
// does not say where it ends, is an error.
func cutShort(raw json.RawMessage, lists []string) (more bool, err error) {
	var item map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&item); err != nil {
		return false, fmt.Errorf("the answer does not parse: %w", err)
	}
	for _, l := range lists {
		if _, ok := item[l].(map[string]any); !ok {
			return false, fmt.Errorf("the answer has no %s", l)
		}
	}
	var walk func(name string, v any) error
	walk = func(name string, v any) error {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				if x == nil {
					return fmt.Errorf("an entry of %s is missing", name)
				}
				if err := walk(name, x); err != nil {
					return err
				}
			}
		case map[string]any:
			_, paged := v["pageInfo"]
			nodes, listed := v["nodes"]
			if paged || listed || slices.Contains(lists, name) {
				page, _ := v["pageInfo"].(map[string]any)
				next, said := page["hasNextPage"].(bool)
				if _, ok := nodes.([]any); !ok || !said {
					return fmt.Errorf("%s is not whole", name)
				}
				more = more || next
			}
			for key, x := range v {
				if x != nil {
					if err := walk(key, x); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	for key, v := range item {
		if err := walk(key, v); err != nil {
			return false, err
		}
	}
	return more, nil
}

// account reads an actor as the single reads name it, and says false for one that they may name
// in another way: a deleted account, and every kind but a person and an app.
func (a *gqlActor) account() (Account, bool) {
	if a == nil || a.Login == "" || a.DatabaseID == 0 || a.Typename != "User" && a.Typename != "Bot" {
		return Account{}, false
	}
	return gqlActorAccount(a), true
}

func itemReadIssue(_ ForgeRepo, n int, raw json.RawMessage) (ItemRead, bool) {
	var w struct {
		Title, State, Body, URL, CreatedAt, UpdatedAt string
		Author                                        *gqlActor
		Labels                                        struct{ Nodes []struct{ Name string } }
		Closes                                        struct{ Nodes []struct{ Actor *gqlActor } }
	}
	if json.Unmarshal(raw, &w) != nil || w.State != "OPEN" && w.State != "CLOSED" {
		return ItemRead{}, false
	}
	by, ok := w.Author.account()
	iss := &Issue{Number: n, Title: w.Title, State: strings.ToLower(w.State), Author: by, URL: w.URL,
		Labels: []string{}, Body: w.Body, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
	for _, l := range w.Labels.Nodes {
		iss.Labels = append(iss.Labels, l.Name)
	}
	if ok && iss.State == "closed" {
		if len(w.Closes.Nodes) != 1 {
			return ItemRead{}, false
		}
		iss.ClosedBy, ok = w.Closes.Nodes[0].Actor.account()
	}
	return ItemRead{Issue: iss}, ok
}

func itemReadComments(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w ghCommentsConnWire
	if json.Unmarshal(raw, &w) != nil {
		return ItemRead{}, false
	}
	return ItemRead{Comments: ghCommentsFromNodes(w.Comments.Nodes)}, true
}

func itemReadTrust(repo ForgeRepo, n int, raw json.RawMessage) (ItemRead, bool) {
	var env gqlEnvelope
	if json.Unmarshal(raw, &env.Data.Repository.Issue) != nil {
		return ItemRead{}, false
	}
	env.Data.Repository.PullRequest = env.Data.Repository.Issue
	tp, err := trustFromEnvelope(env, bytes.Contains(raw, []byte(`"reviewThreads"`)))
	return ItemRead{Trust: &tp}, err == nil
}

func itemReadStates(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w ghIssueStatesWire
	if json.Unmarshal(raw, &w) != nil {
		return ItemRead{}, false
	}
	return ItemRead{States: w.history()}, true
}

func itemReadChange(_ ForgeRepo, n int, raw json.RawMessage) (ItemRead, bool) {
	type named struct{ NameWithOwner string }
	var w struct {
		State, MergedAt, Title, Body, URL    string
		IsDraft, Merged                      *bool
		MergeCommit                          *struct{ Oid string }
		ChangedFiles                         *int
		HeadRefOid, HeadRefName, BaseRefName string
		HeadRepository, BaseRepository       *named
		Author                               *gqlActor
	}
	if json.Unmarshal(raw, &w) != nil || w.IsDraft == nil || w.Merged == nil || w.ChangedFiles == nil || w.HeadRefOid == "" {
		return ItemRead{}, false
	}
	state := map[string]string{"OPEN": "open", "CLOSED": "closed", "MERGED": "closed"}[w.State]
	by, ok := w.Author.account()
	if !ok || state == "" || *w.Merged != (w.State == "MERGED") || *w.Merged && (w.MergeCommit == nil || w.MergeCommit.Oid == "") {
		return ItemRead{}, false
	}
	repoOf := func(r *named) *ghPullRepoWire {
		if r == nil {
			return nil
		}
		return &ghPullRepoWire{FullName: r.NameWithOwner}
	}
	pr := &PullRequest{Number: n, State: state, Draft: *w.IsDraft, Merged: *w.Merged, MergedAt: w.MergedAt,
		Title: w.Title, Body: w.Body, URL: w.URL, ChangedFiles: *w.ChangedFiles,
		HeadSHA: w.HeadRefOid, HeadRef: w.HeadRefName, BaseRef: w.BaseRefName,
		CrossRepo: ghCrossRepo(repoOf(w.HeadRepository), repoOf(w.BaseRepository)),
		Author:    Account{Login: by.Login, ID: by.ID}}
	if pr.Merged {
		pr.MergeCommitSHA = w.MergeCommit.Oid
	}
	return ItemRead{Change: pr}, true
}

func itemReadReviews(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w struct {
		Reviews struct {
			Nodes []struct {
				URL, State, Body, SubmittedAt string
				Commit                        *struct{ Oid string }
				Author                        *gqlActor
			}
		}
	}
	if json.Unmarshal(raw, &w) != nil {
		return ItemRead{}, false
	}
	var out []Review
	for _, r := range w.Reviews.Nodes {
		by, ok := r.Author.account()
		// The query's own number of a review does not hold the larger ones; its link does.
		_, id, found := strings.Cut(r.URL, "#pullrequestreview-")
		num, err := strconv.ParseInt(id, 10, 64)
		if !ok || !found || err != nil || r.Commit == nil || r.Commit.Oid == "" || r.State == "" {
			return ItemRead{}, false
		}
		out = append(out, Review{URL: r.URL, ID: num, Author: Account{Login: by.Login, ID: by.ID},
			State: r.State, CommitID: r.Commit.Oid, Body: r.Body, SubmittedAt: r.SubmittedAt})
	}
	return ItemRead{Reviews: out}, true
}
