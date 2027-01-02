package deskkit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// ItemBatchSize is the most items that one query asks for.
const ItemBatchSize = 100

// BatchSize is how many items one query of a kind asks for. A change record holds the whole text of
// a change and of all that was said on it, and the forge cuts large answers off. Of issues
// with their label histories it asks for so few that the forge rarely cuts the answer (labelscut.go).
func BatchSize(kind ItemKind) int {
	switch kind {
	case ItemChangeRecord, ItemIssueRecord:
		return 50
	case ItemLabelMarks:
		return 25
	}
	return ItemBatchSize
}

// itemBatchTries is how many requests in a row may go without an answer before the forge counts as
// down and the rest of the items are given up: 100 items halved four times.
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
	ItemIssueEdit      ItemKind = "issue edit"
	ItemChangeEdit     ItemKind = "change edit"
	ItemLabelMarks     ItemKind = "label marks"
	ItemChangeCommits  ItemKind = "change commits"
	ItemIssueRecord    ItemKind = "issue record"
	ItemChangeRecord   ItemKind = "change record"
	// ItemIssueThread is what a reader of the text needs, without the history of states or labels. Where
	// no shared query is answered, its own reads are left to the caller, who may not need them all.
	ItemIssueThread ItemKind = "issue thread"
)

// Parts are the kinds that a record holds, so that one query asks for all of them. Any other kind
// is its own only part.
func (k ItemKind) Parts() []ItemKind {
	switch k {
	case ItemIssueRecord:
		return []ItemKind{ItemIssue, ItemIssueComments, ItemIssueStates, ItemIssueEdit, ItemLabelMarks}
	case ItemIssueThread:
		return []ItemKind{ItemIssue, ItemIssueComments, ItemIssueEdit}
	case ItemChangeRecord:
		return []ItemKind{ItemChange, ItemChangeComments, ItemReviews, ItemChangeEdit}
	}
	return []ItemKind{k}
}

func (k ItemKind) record() bool { return len(k.Parts()) > 1 }

// ItemRead is the answer for one item: the field of its kind, or Err. A record has the fields of its
// parts, and Failed says why a part is not there.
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
	Labels   *LabelHistory // of a record, without Via; nil where only IssueLabelHistory can tell
	Commits  *ChangeCommits
	Failed   map[ItemKind]error
	Err      error

	unnamed []gqlCommit   // of Commits, whose accounts are still to be found
	marks   *LabelHistory // of ItemLabelMarks, and not in Labels before it is proved (labelscut.go)
	// timeline is how many entries of all kinds an ItemLabelMarks says that there are; nil when not said.
	timeline *int
	untold   string // why there are no marks
}

// take puts the answer of one part into a record.
func (r *ItemRead) take(part ItemKind, p ItemRead) {
	if p.Err != nil {
		if r.Failed == nil {
			r.Failed = map[ItemKind]error{}
		}
		r.Failed[part] = p.Err
		return
	}
	r.Issue, r.Comments, r.Trust = cmp.Or(r.Issue, p.Issue), append(r.Comments, p.Comments...), cmp.Or(r.Trust, p.Trust)
	r.States, r.Change, r.Reviews = cmp.Or(r.States, p.States), cmp.Or(r.Change, p.Change), append(r.Reviews, p.Reviews...)
	r.marks, r.untold = cmp.Or(r.marks, p.marks), cmp.Or(r.untold, p.untold)
}

// Limit is the limit of the forge that one of the reads of this item met, or nil.
func (r ItemRead) Limit() error {
	return limitOf(append(slices.Collect(maps.Values(r.Failed)), r.Err)...)
}

// noteNoLabels counts a record of which something was read, but by no shared answer.
func (r ItemRead) noteNoLabels(kind ItemKind) {
	if slices.Contains(kind.Parts(), ItemLabelMarks) && len(r.Failed) < len(kind.Parts())-1 {
		NoteLabelsAlone(LabelsNotAnswered, 1)
	}
}

// ReadItem reads one item by the operation of its kind, and a record by those of its parts.
func ReadItem(f Forge, repo ForgeRepo, kind ItemKind, number int) (r ItemRead) {
	if kind.record() {
		for _, part := range kind.Parts() {
			if err := r.Limit(); err != nil {
				r.take(part, ItemRead{Err: err})
				continue
			}
			r.take(part, ReadItem(f, repo, part, number))
		}
		r.noteNoLabels(kind)
		return r
	}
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
	case ItemIssueEdit, ItemChangeEdit:
		read := f.IssueTrustEvents
		if kind == ItemChangeEdit {
			read = f.PRTrustEvents
		}
		if r.Trust, r.Err = read(repo, number); r.Trust != nil {
			r.Trust = &TrustPayload{BodyEdited: r.Trust.BodyEdited, BodyHistoryKnown: r.Trust.BodyHistoryKnown}
		}
	case ItemLabelMarks:
		// Whoever needs this history asks for it: it takes a request, and few of them matter.
	case ItemChangeCommits:
		r.Commits, r.Err = f.ListChangeCommits(repo, number)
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

// ReadItems reads one kind for at most BatchSize items of one repository. Every number asked
// for is in the answer. What it holds is what ReadItem gives for that item: an item that one page
// cannot hold, or whose account the query describes too little, is read again by ReadItem.
func ReadItems(f Forge, repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	numbers = slices.Compact(slices.Sorted(slices.Values(numbers)))
	refuse := func(why string) map[int]ItemRead { return itemFailures(numbers, Refused(why)) }
	switch {
	case !ValidRepoSlug(repo.Slug()):
		return refuse(fmt.Sprintf("%q is not one owner/name", repo.Slug()))
	case len(numbers) > BatchSize(kind):
		return refuse(fmt.Sprintf("%d items are more than one query asks for (%d)", len(numbers), BatchSize(kind)))
	case len(numbers) > 0 && (numbers[0] <= 0 || int64(numbers[len(numbers)-1]) > 1<<31-1):
		return refuse("an item number is out of range")
	}
	_, known := itemBatchKinds[kind.Parts()[0]]
	if known && (len(numbers) > 1 || kind.record() && len(numbers) > 0) && CanBatchItems(f) {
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

	itemLabelEvent = `{createdAt actor{` + itemActor + `} label{name updatedAt}}`
)

// itemBatchKind is one row of the table: what is asked of each item, all lists that must be in the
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
	ItemChange: {"pullRequest", `state isDraft merged createdAt mergedAt mergeCommit{oid} title body url changedFiles headRefOid headRefName baseRefName headRepository{nameWithOwner} baseRepository{nameWithOwner} author{` + itemActor + `}`,
		nil, itemReadChange},
	ItemReviews: {"pullRequest", `reviews(first:100){` + itemPage + ` nodes{url state body submittedAt commit{oid} author{` + itemActor + `}}}`,
		[]string{"reviews"}, itemReadReviews},
	ItemIssueEdit:  {"issue", `lastEditedAt`, nil, itemReadEdit},
	ItemChangeEdit: {"pullRequest", `lastEditedAt`, nil, itemReadEdit},
	ItemLabelMarks: {"issue", `marks:timelineItems(first:100,itemTypes:[LABELED_EVENT,UNLABELED_EVENT]){` + itemPage + ` nodes{__typename ...on LabeledEvent` + itemLabelEvent + ` ...on UnlabeledEvent` + itemLabelEvent + `}}`,
		[]string{"marks"}, itemReadMarks},
	ItemChangeCommits: {"pullRequest", `commits(first:100){totalCount ` + itemPage + ` nodes{commit{` + commitSelection + `}}}`,
		[]string{"commits"}, itemReadCommits},
}

// itemBatchQuery is one fixed text per kind, with a slot for every item; an unused slot is skipped.
func itemBatchQuery(kind ItemKind) string {
	k := itemBatchKinds[kind.Parts()[0]]
	for _, part := range kind.Parts()[1:] {
		k.selection += " " + itemBatchKinds[part].selection
	}
	if kind == ItemLabelMarks { // not in a record, whose reader does not ask how long the timeline is
		k.selection += ` all:timelineItems(first:1){totalCount}`
	}
	var vars, fields strings.Builder
	for i := range BatchSize(kind) {
		fmt.Fprintf(&vars, ",$n%d:Int!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&fields, "a%d:%s(number:$n%d)@include(if:$use%d){...item} ", i, k.field, i, i)
	}
	on := map[string]string{"issue": "Issue", "pullRequest": "PullRequest"}[k.field]
	return `fragment item on ` + on + `{number repository{nameWithOwner} ` + k.selection + `} query($owner:String!,$name:String!` + vars.String() +
		`){repository(owner:$owner,name:$name){nameWithOwner ` + fields.String() + `}}`
}

// ForgeLimitSpentText opens the reason of every item that was not read because of the limit.
const ForgeLimitSpentText = "the forge's rate limit is used up"

// rateLimitText is the forge's word for a used-up limit, in whichever answer it stands: in a message,
// or as the type of an error. An error text also holds the names of repositories, paths and
// addresses, so a word counts only as it cannot stand in one: with its spaces, or in capitals by itself.
var rateLimitText = lazyRegexp(`(?i:\brate limit|too many requests|abuse detection)|(?:^|\s)RATE_LIMIT(?:ED)?\b`)

// ForgeLimitSpent reports whether err says that the forge's rate limit is used up. It is wider than
// IsForgeRateLimited, which decides whether a poller goes on: it reads the forge's message too.
func ForgeLimitSpent(err error) bool {
	hit, _ := forgeLimit(err)
	return hit
}

// graphQLQuotaText is how GitHub says that a quota for the hour is used up.
var graphQLQuotaText = lazyRegexp(`(?i)API rate limit (?:already )?exceeded`)

// GraphQLQuotaSpent reports whether err says that the points for GraphQL are used up, and only those:
// REST has a quota of its own, so its reads may go on. A secondary limit is about both, and so is any
// limit that is not certainly this one.
func GraphQLQuotaSpent(err error) bool {
	if err == nil || IsForgeRateLimited(err) {
		return false
	}
	var ae *ForgeAPIError
	if errors.As(err, &ae) {
		return ae.Path == "/graphql" && graphQLQuotaText.MatchString(ae.Message)
	}
	return graphQLQuotaText.MatchString(err.Error())
}

// errAsk says that a smaller request may succeed where this one did not.
type errAsk struct{ error }

func (e errAsk) Unwrap() error { return e.error }

// errAlone says that the forge takes no shared query, whatever its size.
type errAlone struct{ error }

func (e errAlone) Unwrap() error { return e.error }

// ownRead is the own read of an item that a shared answer did not give whole. Nothing is sent where one
// of the limits covers it, and the limit that it meets is added to them.
func (g *GitHubForge) ownRead(repo ForgeRepo, kind ItemKind, n int, limits *readLimits) ItemRead {
	if limits.stops(kind) == nil {
		forgeAlone.Add(1)
	}
	return g.ownPart(repo, kind, n, limits)
}

func (g *GitHubForge) ownPart(repo ForgeRepo, part ItemKind, n int, limits *readLimits) ItemRead {
	if limit := limits.stops(part); limit != nil {
		return ItemRead{Err: Unverifiable(fmt.Sprintf("could-not-check: %s of %s#%d: %s", part, repo.Slug(), n, ForgeLimitSpentText), limit)}
	}
	one := ReadItem(g, repo, part, n)
	limits.note(one.Err)
	return one
}

// ownRecord is ownRead of every part of a record.
func (g *GitHubForge) ownRecord(repo ForgeRepo, kind ItemKind, n int, limits *readLimits) (r ItemRead) {
	forgeAlone.Add(1)
	for _, part := range kind.Parts() {
		r.take(part, g.ownPart(repo, part, n, limits))
	}
	r.noteNoLabels(kind)
	return r
}

// itemBatch halves a request that the forge could not finish, down to single reads, so an item that
// is too much for the forge costs only itself. n items take at most 2n-1 requests, plus the own read
// of each item that a shared answer does not hold. The wide requests go first: one answer shows that the forge is up.
// When the forge refuses the shared query itself, every item is read alone, unless the first three get no answer either.
// The caller makes those last own reads of an ItemIssueThread.
func (g *GitHubForge) itemBatch(repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return itemFailures(numbers, Refused("this read serves only "+g.onlyRepo+"; "+repo.Slug()+" is another repository"))
	}
	out := map[int]ItemRead{}
	answered := false
	limits := &readLimits{}
	alone := func(numbers []int) {
		for i, n := range numbers {
			one := ItemRead{}
			if kind.record() {
				one = g.ownRecord(repo, kind, n, limits)
			} else {
				one = g.ownRead(repo, kind, n, limits)
			}
			out[n] = one
			answered = answered || one.Err == nil && slices.ContainsFunc(kind.Parts(), func(p ItemKind) bool {
				return p != ItemLabelMarks && one.Failed[p] == nil // the marks are never asked for alone
			})
			if err := one.Limit(); err != nil {
				maps.Copy(out, itemFailures(numbers[i+1:], Unverifiable("could-not-check: "+string(kind)+" of "+repo.Slug()+": "+ForgeLimitSpentText, err)))
				return
			} else if !answered && i == 2 {
				maps.Copy(out, itemFailures(numbers[i+1:], cmp.Or(one.Err, one.Failed[kind.Parts()[0]])))
				return
			}
		}
	}
	for queue, sent := [][]int{numbers}, 1; len(queue) > 0; sent++ {
		if limit := limits.stopsQueries(); limit != nil {
			for _, rest := range queue {
				maps.Copy(out, itemFailures(rest, Unverifiable("could-not-check: "+string(kind)+" of "+repo.Slug()+": "+ForgeLimitSpentText, limit)))
			}
			break
		}
		group := queue[0]
		queue = queue[1:]
		var got map[int]ItemRead
		var err error
		if len(group) == 1 && !kind.record() {
			one := g.ownRead(repo, kind, group[0], limits)
			got = map[int]ItemRead{group[0]: one}
			answered = answered || one.Err == nil && kind != ItemLabelMarks // which no own read asks for
		} else if got, err = g.itemGroup(repo, kind, group, limits); err == nil {
			answered = true
		}
		maps.Copy(out, got)
		var again errAsk
		var refused errAlone
		var cut errCut
		switch {
		case errors.As(err, &refused) && kind != ItemIssueThread:
			alone(slices.Concat(append([][]int{group}, queue...)...))
			queue = nil
		case errors.As(err, &cut):
			answered = true
			queue = append(queue, group[:len(group)/2], group[len(group)/2:])
		case errors.As(err, &again) && len(group) == 1 && kind == ItemIssueThread:
			maps.Copy(out, itemFailures(group, err))
		case errors.As(err, &again) && len(group) == 1:
			alone(group)
		case errors.As(err, &again) && (answered || sent < itemBatchTries):
			queue = append(queue, group[:len(group)/2], group[len(group)/2:])
		case err != nil:
			for _, rest := range append(queue, group) {
				maps.Copy(out, itemFailures(rest, err))
			}
			limits.note(err)
			g.nameCommits(repo, kind, out, limits)
			return out
		}
	}
	g.nameCommits(repo, kind, out, limits)
	return out
}

// nameCommits finds the accounts of the commits that a shared answer listed. A change with a commit
// whose accounts were not found is read by itself.
func (g *GitHubForge) nameCommits(repo ForgeRepo, kind ItemKind, out map[int]ItemRead, limits *readLimits) {
	var all []gqlCommit
	for _, n := range slices.Sorted(maps.Keys(out)) {
		all = append(all, out[n].unnamed...)
	}
	if len(all) == 0 {
		return
	}
	by, spent := g.commitAccounts(repo, all, limits.stops(kind))
	limits.note(spent)
	for n, read := range out {
		if len(read.unnamed) == 0 {
			continue
		}
		whole := true
		for _, c := range read.unnamed {
			who, ok := by[c.Oid]
			whole = whole && ok
			read.Commits.SHAs, read.Commits.Commits = append(read.Commits.SHAs, who.SHA), append(read.Commits.Commits, who)
		}
		if whole {
			read.unnamed = nil
		} else {
			read = g.ownRead(repo, kind, n, limits)
		}
		out[n] = read
	}
}

// proveText reads the edit time of a record again when its text is not the one in the shared answer
// raw. The edit time proves a text only when it is read with the text or after it, and a text that
// was read alone may have been edited since the answer.
func (g *GitHubForge) proveText(repo ForgeRepo, n int, raw json.RawMessage, read *ItemRead, limits *readLimits) {
	edit, text := ItemIssueEdit, ""
	switch {
	case read.Issue != nil:
		text = read.Issue.Body
	case read.Change != nil:
		edit, text = ItemChangeEdit, read.Change.Body
	default:
		return
	}
	var in struct{ Body *string }
	if json.Unmarshal(raw, &in) == nil && in.Body != nil && *in.Body == text {
		return
	}
	read.Trust = nil
	delete(read.Failed, edit)
	read.take(edit, g.ownRead(repo, edit, n, limits))
}

// itemGroup sends one query. An error is about all of the items.
func (g *GitHubForge) itemGroup(repo ForgeRepo, kind ItemKind, numbers []int, limits *readLimits) (map[int]ItemRead, error) {
	fail := func(why string, cause error) error {
		return Unverifiable(fmt.Sprintf("could-not-check: the %s read of %d items of %s: %s", kind, len(numbers), repo.Slug(), why), cause)
	}
	const spent = ForgeLimitSpentText

	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	at := map[string]int{}
	for i := range BatchSize(kind) {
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
		case forgeAPIStatus(err) == http.StatusOK:
			return nil, fail("the forge answered nothing", err)
		}
		return nil, errAlone{fail("the read failed", err)}
	}
	if len(wire.Errors) > 0 { // a limit stands first (limitFirst)
		if e := (answerError{wire.Errors[0].Type, wire.Errors[0].Message}); e.limit() {
			return nil, fail(spent, e)
		}
	}
	broken := map[int]map[string]string{} // of an item, the field that an error is about: "" for all
	for _, e := range wire.Errors {
		if len(e.Path) == 1 && e.Path[0] == "repository" {
			return nil, fail("the forge does not give the repository: "+e.Message, nil)
		}
		n, field := 0, ""
		if len(e.Path) > 1 && e.Path[0] == "repository" {
			slot, _ := e.Path[1].(string)
			n = at[slot]
			if len(e.Path) > 2 {
				field, _ = e.Path[2].(string)
			}
		}
		if n == 0 {
			// It does not say which item it is about, so it is about all of them.
			return nil, errAsk{fail("the forge answered with an error: "+e.Message, nil)}
		}
		if broken[n] == nil {
			broken[n] = map[string]string{}
		}
		if !slices.ContainsFunc(kind.Parts(), func(k ItemKind) bool { return slices.Contains(itemBatchKinds[k].lists, field) }) {
			field = ""
		}
		broken[n][field] = e.Message
	}

	home := string(wire.Data.Repository["nameWithOwner"]) // not repo itself: a renamed one says its new name
	if len(numbers) > 1 && slices.ContainsFunc(kind.Parts(), func(part ItemKind) bool {
		return eventFields[part] != "" && eventsCut(wire.Data.Repository, eventFields[part])
	}) {
		return nil, errCut{fail("the answer may lack events", nil)}
	}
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
		if why, bad := broken[n][""]; bad {
			lost(why)
			continue
		} else if len(raw) == 0 || string(raw) == "null" {
			lost("the forge answered nothing for this number")
			continue
		} else if json.Unmarshal(raw, &is) != nil || is.Number != n || len(home) < 3 || string(is.Repository.NameWithOwner) != home {
			lost("the forge answered for another number or repository")
			continue
		}
		read := ItemRead{}
		for _, part := range kind.Parts() {
			one := g.partOf(repo, part, n, raw, broken[n], limits)
			if !kind.record() {
				read = one
			} else {
				read.take(part, one)
			}
		}
		if kind.record() {
			g.proveText(repo, n, raw, &read, limits)
			if slices.Contains(kind.Parts(), ItemLabelMarks) {
				why := labelsNoIssue
				if read.Issue != nil {
					read.Labels, why = read.proved(read.Issue.Labels)
				}
				if why != "" {
					NoteLabelsAlone(why, 1)
				}
			}
		}
		out[n] = read
	}
	return out, nil
}

// partOf reads one part of an item out of a shared answer, or by ownRead where the answer cannot tell.
func (g *GitHubForge) partOf(repo ForgeRepo, part ItemKind, n int, raw json.RawMessage, broken map[string]string, limits *readLimits) ItemRead {
	k := itemBatchKinds[part]
	lost := func(why string) ItemRead {
		return ItemRead{Err: Unverifiable(fmt.Sprintf("could-not-check: %s of %s#%d: %s", part, repo.Slug(), n, why), nil)}
	}
	for _, l := range k.lists {
		why, bad := broken[l]
		switch {
		case bad && part == ItemLabelMarks: // the label of an event may be gone, and only the own read says so
			return ItemRead{untold: labelsUntold}
		case bad:
			return lost(why)
		}
	}
	more, err := cutShort(raw, k.lists)
	if err != nil {
		return lost(err.Error())
	}
	if !more {
		if read, whole := k.read(repo, n, raw); whole {
			return read
		}
	}
	if part == ItemLabelMarks {
		return ItemRead{untold: labelsUntold}
	}
	return g.ownRead(repo, part, n, limits)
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
	for _, l := range lists {
		if err := walk(l, item[l]); err != nil {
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
		State, Title, Body, URL              string
		CreatedAt, MergedAt                  string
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
	pr := &PullRequest{Number: n, State: state, Draft: *w.IsDraft, Merged: *w.Merged, CreatedAt: w.CreatedAt, MergedAt: w.MergedAt,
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

func itemReadEdit(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w struct{ LastEditedAt json.RawMessage }
	if json.Unmarshal(raw, &w) != nil || len(w.LastEditedAt) == 0 {
		return ItemRead{}, false
	}
	var at *string
	if json.Unmarshal(w.LastEditedAt, &at) != nil {
		return ItemRead{}, false
	}
	trust := &TrustPayload{BodyHistoryKnown: true}
	if at != nil {
		var err error
		if trust.BodyEdited, err = time.Parse(time.RFC3339, *at); err != nil || trust.BodyEdited.IsZero() {
			return ItemRead{}, false
		}
	}
	return ItemRead{Trust: trust}, true
}

// itemReadMarks takes the name of a label only where it is the one that the label had then: the
// forge gives the name of today, and when the label was last changed.
func itemReadMarks(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w struct {
		Marks struct {
			Nodes []struct {
				Typename  string `json:"__typename"`
				CreatedAt string
				Actor     *gqlActor
				Label     *struct{ Name, UpdatedAt string }
			}
		}
		All struct{ TotalCount *int }
	}
	if json.Unmarshal(raw, &w) != nil {
		return ItemRead{}, false
	}
	out := &LabelHistory{Complete: true}
	for _, e := range w.Marks.Nodes {
		by, ok := e.Actor.account()
		if !ok || e.Label == nil || e.Label.Name == "" || e.Typename != "LabeledEvent" && e.Typename != "UnlabeledEvent" {
			return ItemRead{}, false
		}
		at, err1 := time.Parse(time.RFC3339, e.CreatedAt)
		changed, err2 := time.Parse(time.RFC3339, e.Label.UpdatedAt)
		if err1 != nil || err2 != nil || !changed.Before(at) {
			return ItemRead{}, false
		}
		out.Events = append(out.Events, LabelEvent{Name: e.Label.Name, AppliedBy: by.Login, AppliedByID: by.ID, CreatedAt: e.CreatedAt, Removed: e.Typename == "UnlabeledEvent"})
	}
	return ItemRead{marks: out, timeline: w.All.TotalCount}, true
}

func itemReadCommits(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w struct {
		Commits struct {
			TotalCount *int
			Nodes      []struct{ Commit *gqlCommit }
		}
	}
	if json.Unmarshal(raw, &w) != nil || w.Commits.TotalCount == nil || *w.Commits.TotalCount != len(w.Commits.Nodes) {
		return ItemRead{}, false
	}
	read := ItemRead{Commits: &ChangeCommits{SHAs: []string{}, Commits: []CommitAccounts{}, Complete: true}}
	seen := map[string]bool{}
	for _, n := range w.Commits.Nodes {
		if n.Commit == nil || !fullSHARe.MatchString(n.Commit.Oid) || seen[n.Commit.Oid] {
			return ItemRead{}, false
		}
		seen[n.Commit.Oid] = true
		read.unnamed = append(read.unnamed, *n.Commit)
	}
	return read, true
}
