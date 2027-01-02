package deskkit

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

const (
	// commitBatchSize is how many commits the first query of a read asks for, commitBatchMost how
	// many one may ask for when those before it were answered within commitBatchQuick (the forge gives
	// a query up after about ten seconds), and commitBatchLeast is not halved any more.
	commitBatchSize  = 100
	commitBatchMost  = 200
	commitBatchLeast = 25
	commitBatchQuick = 4 * time.Second
	// changesSafe is how many changes one answer may not reach. GitHub cuts other lists of a shared
	// answer at 310 entries in all, without a word (labelscut.go). Whether it does so here is not
	// known, and a commit whose changes were cut looks like one that was made on main itself.
	changesSafe = 250
)

// CommitAccounts is who the forge says made a commit. Author and Committer are the accounts that
// the forge links to the typed addresses; anybody can type an address, so they prove something
// only on a commit whose signature the forge verified. Reason is the forge's word when it did not.
// Verified is nil where it was not read (GitLab), and Reason says so. AuthoredAt (RFC3339) is typed
// by whoever made the commit, and empty where the forge does not say it.
type CommitAccounts struct {
	SHA               string
	AuthoredAt        string `json:",omitempty"`
	Verified          *bool
	Reason            string
	Author, Committer Account
}

// CommitChange is a change that brought a commit in or carries it. MergeCommitSHA is set for a
// merged change only: for an open one the forge puts its trial merge there.
type CommitChange struct {
	Number         int
	MergeCommitSHA string
	Author         Account
}

// CommitRead is the answer for one commit: all of it, or Err.
type CommitRead struct {
	CommitAccounts
	Changes []CommitChange
	Err     error
}

// fullSHARe is a commit's whole name. An answer with anything else in its place names no commit.
var fullSHARe = lazyRegexp(`^[0-9a-f]{40}$`)

// ReadCommits reads commits of one repository, at most parallel at a time, in the order asked for.
func ReadCommits(f Forge, repo ForgeRepo, shas []string, parallel int) []CommitRead {
	switch v := f.(type) {
	case *GitHubForge:
		return v.readCommits(repo, shas, parallel)
	case *outboundForge:
		return ReadCommits(v.Forge, repo, shas, parallel)
	case *readOnlyForge:
		return ReadCommits(v.inner, repo, shas, parallel)
	case *GitLabForge:
		return v.readCommits(repo, shas, parallel)
	}
	return commitFailures(shas, Refused("this backend has no read of a commit's accounts"))
}

func commitFailures(shas []string, err error) []CommitRead {
	out := make([]CommitRead, len(shas))
	for i := range out {
		out[i].Err = err
	}
	return out
}

func (g *GitHubForge) readCommits(repo ForgeRepo, shas []string, parallel int) []CommitRead {
	if !ValidRepoSlug(repo.Slug()) {
		return commitFailures(shas, Refused(fmt.Sprintf("%q is not one owner/name", repo.Slug())))
	}
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return commitFailures(shas, Refused("this read serves only "+g.onlyRepo+"; "+repo.Slug()+" is another repository"))
	}
	g = g.stopping(&LimitStop{Any: true})
	if len(shas) < 2 {
		return readEachCommit(repo, shas, parallel, nil, func(i int) CommitRead { return g.readCommit(repo, shas[i], nil, false) })
	}
	changes, by, spent := g.commitBatches(repo, shas)
	out := make([]CommitRead, len(shas))
	var left []string
	var at []int
	for i, sha := range shas {
		who, named := by[strings.ToLower(sha)]
		list, whole := changes[sha]
		if named && whole {
			out[i] = CommitRead{CommitAccounts: who, Changes: list}
			continue
		}
		left, at = append(left, sha), append(at, i)
	}
	for k, read := range readEachCommit(repo, left, parallel, spent, func(k int) CommitRead {
		known, have := changes[left[k]]
		one := g.readCommit(repo, left[k], known, have)
		if !notSent(one.Err) {
			forgeAlone.Add(1)
		}
		return one
	}) {
		out[at[k]] = read
	}
	return out
}

// commitBatches asks for commits in shared queries. What it does not give whole is left out, so its
// own read asks again; the error is a used-up limit only, and what was answered before it is given. A
// query that the forge does not finish, or whose answer may be cut, is asked again for half as many, and
// so is all that comes after it. After commitBatchSize commits in a row without an answer the rest is not
// tried. The size doubles where the forge was quick and twice as many commits would have fitted, and never
// to one that it gave up.
func (g *GitHubForge) commitBatches(repo ForgeRepo, shas []string) (changes map[string][]CommitChange, by map[string]CommitAccounts, spent error) {
	changes = map[string][]CommitChange{}
	var found []gqlCommit
	openers := map[int64]Account{}
	size, most, lost := commitBatchSize, commitBatchMost, 0
	rest := shas
	var failed [][]string // what the forge failed on within a query is asked for again by itself
	for len(failed)+len(rest) > 0 && lost < commitBatchSize {
		first := len(failed) == 0
		var next []string
		if first {
			next = rest[:min(size, len(rest))]
			rest = rest[len(next):]
		} else {
			next, failed = failed[0], failed[1:]
		}
		half := len(next) / 2
		began := g.clock()
		got, err := g.commitBatch(repo, next)
		if ForgeLimitSpent(err) {
			spent = err
			break
		}
		var again errAsk
		isCut := err == nil && got.nodes >= changesSafe && half > 0
		gaveUp := errors.As(err, &again) || err == nil && len(got.broken) == len(next)
		switch {
		case isCut || gaveUp && len(next) > commitBatchLeast:
			if !first {
				failed = append(failed, next[:half], next[half:])
				continue
			}
			rest = shas[len(shas)-len(rest)-len(next):]
			size = half
			if gaveUp {
				most = min(most, max(half, commitBatchLeast))
				if len(next) > commitBatchSize {
					most = commitBatchSize // which it has answered
				}
				size = most
			}
		case err != nil || gaveUp:
			lost += len(next)
		default:
			lost = 0
			found = append(found, got.commits...)
			maps.Copy(changes, got.changes)
			maps.Copy(openers, got.openers)
			if len(got.broken) > 0 {
				failed = append(failed, got.broken)
			}
			if first && len(next) == size && 2*got.nodes < changesSafe && g.clock().Sub(began) < commitBatchQuick {
				size = min(2*size, most)
			}
		}
	}
	by, limit := g.commitAccounts(repo, found, openers)
	return changes, by, cmp.Or(spent, limit)
}

// readEachCommit runs read for each of shas and asks no more once the forge's limit is spent.
func readEachCommit(repo ForgeRepo, shas []string, parallel int, spent error, read func(i int) CommitRead) []CommitRead {
	out := make([]CommitRead, len(shas))
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, max(parallel, 1))
	for i, sha := range shas {
		slots <- struct{}{}
		mu.Lock()
		stop := spent
		mu.Unlock()
		if stop != nil {
			out[i].Err = Unverifiable("could-not-check: commit "+sha+" of "+repo.Slug()+": "+ForgeLimitSpentText, stop)
			<-slots
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			out[i] = read(i)
			if ForgeLimitSpent(out[i].Err) {
				mu.Lock()
				defer mu.Unlock()
				spent = out[i].Err
			}
		})
	}
	wg.Wait()
	return out
}

type ghAccountWire struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Type  string `json:"type"`
}

func (w ghAccountWire) account() Account { return Account{Login: w.Login, ID: w.ID, Type: w.Type} }

type ghCommitAccountsWire struct {
	SHA       string        `json:"sha"`
	URL       string        `json:"url"`
	Author    ghAccountWire `json:"author"` // zero when the forge says null
	Committer ghAccountWire `json:"committer"`
	Commit    struct {
		Author struct {
			Date string `json:"date"`
		} `json:"author"`
		Verification struct {
			Verified *bool  `json:"verified"`
			Reason   string `json:"reason"`
		} `json:"verification"`
	} `json:"commit"`
}

func (w ghCommitAccountsWire) accounts() CommitAccounts {
	a := CommitAccounts{SHA: w.SHA, AuthoredAt: w.Commit.Author.Date, Verified: w.Commit.Verification.Verified, Author: w.Author.account(), Committer: w.Committer.account()}
	if a.Verified != nil && !*a.Verified {
		a.Reason = w.Commit.Verification.Reason
	}
	return a
}

// readCommit is one commit's own read, and the list of its changes where no batch gave it.
func (g *GitHubForge) readCommit(repo ForgeRepo, sha string, changes []CommitChange, have bool) CommitRead {
	lost := func(why string, cause error) CommitRead {
		return CommitRead{Err: Unverifiable(fmt.Sprintf("could-not-check: commit %s of %s: %s", sha, repo.Slug(), why), cause)}
	}
	at := fmt.Sprintf("/repos/%s/%s/commits/%s", repo.Owner, repo.Name, sha)
	var w ghCommitAccountsWire
	// One file is as few as the answer can list, and none is read here.
	if err := g.doJSON(http.MethodGet, at+"?per_page=1", nil, &w); err != nil {
		return lost("the read failed", err)
	}
	out := CommitRead{CommitAccounts: w.accounts(), Changes: changes}
	switch {
	case !strings.EqualFold(w.SHA, sha):
		return lost("the forge answered for another commit", nil)
	case out.Verified == nil:
		return lost("the forge does not say whether the signature is verified", nil)
	case have:
		return out
	}
	var list []struct {
		Number         int           `json:"number"`
		MergedAt       *string       `json:"merged_at"`
		MergeCommitSHA string        `json:"merge_commit_sha"`
		User           ghAccountWire `json:"user"`
		Base           struct {
			Repo *ghPullRepoWire `json:"repo"`
		} `json:"base"`
	}
	hdr, err := g.doJSONHeader(http.MethodGet, fmt.Sprintf("%s/pulls?per_page=%d", at, forgeFileCommitsMax), nil, &list)
	switch {
	case err != nil:
		return lost("the changes that carry it were not read", err)
	case list == nil:
		return lost("the forge gave no list of the changes that carry it", nil)
	case goesOn(hdr, len(list), forgeFileCommitsMax):
		return lost("more changes carry it than one read returns", nil)
	}
	home := repo.Slug() // the commit's own link says the new name of a renamed repository
	if _, after, ok := strings.Cut(w.URL, "/repos/"); ok {
		home, _, _ = strings.Cut(after, "/commits/")
	}
	out.Changes = []CommitChange{}
	for _, p := range list {
		if p.Number <= 0 || p.Base.Repo == nil || p.Base.Repo.FullName == "" || p.MergedAt != nil && !fullSHARe.MatchString(p.MergeCommitSHA) {
			return lost("the forge gave a change that carries it only in part", nil)
		}
		if !strings.EqualFold(p.Base.Repo.FullName, home) {
			continue // its number belongs to another repository
		}
		c := CommitChange{Number: p.Number, Author: p.User.account()}
		if p.MergedAt != nil {
			c.MergeCommitSHA = p.MergeCommitSHA
		}
		out.Changes = append(out.Changes, c)
	}
	return out
}

const commitSelection = `oid authoredDate signature{isValid state} author{` + commitBy + `} committer{` + commitBy + `}`
const commitBy = `email user{login databaseId __typename}`

type gqlCommit struct {
	Oid, AuthoredDate string
	Signature         json.RawMessage // null is an answer: there is none
	Author, Committer *gqlCommitBy
}

type gqlCommitBy struct {
	Email string
	User  json.RawMessage // null: the forge knows no person of that address
}

// accounts reads what the shared query says of a commit. An account that it does not name stays
// empty; ok is false where the answer does not hold what it should.
func (c gqlCommit) accounts() (a CommitAccounts, addresses [2]string, ok bool) {
	a.SHA, a.AuthoredAt = c.Oid, c.AuthoredDate
	var s *struct {
		IsValid *bool
		State   string
	}
	if !fullSHARe.MatchString(c.Oid) || len(c.Signature) == 0 || json.Unmarshal(c.Signature, &s) != nil {
		return a, addresses, false
	}
	verified := false
	switch {
	case s == nil:
		a.Reason = "unsigned"
	case s.IsValid == nil || s.State == "" || *s.IsValid != (s.State == "VALID"):
		return a, addresses, false
	case *s.IsValid:
		verified = true
	default:
		a.Reason = strings.ToLower(s.State)
	}
	a.Verified = &verified
	for i, by := range []*gqlCommitBy{c.Author, c.Committer} {
		var u *gqlActor
		if by == nil || by.Email == "" || len(by.User) == 0 || json.Unmarshal(by.User, &u) != nil {
			return a, addresses, false
		}
		addresses[i] = by.Email
		if u == nil {
			continue
		}
		who, known := u.account()
		if !known {
			return a, addresses, false
		}
		if i == 0 {
			a.Author = who
		} else {
			a.Committer = who
		}
	}
	return a, addresses, true
}

// commitAnswer is what one shared query gave.
type commitAnswer struct {
	commits []gqlCommit
	changes map[string][]CommitChange // of the commits whose list is whole
	openers map[int64]Account         // who opened those changes, as the forge's own reads name them
	nodes   int                       // all changes in the answer: also of other repositories, failed commits and cut lists
	broken  []string                  // the commits that the forge failed on, and not the query
}

// commitSlots are the numbers of commits that a query has places for, so that there are few queries.
var commitSlots = []int{10, 50, commitBatchSize, commitBatchMost}

// commitBatch asks one query for many commits.
func (g *GitHubForge) commitBatch(repo ForgeRepo, shas []string) (*commitAnswer, error) {
	var vars, fields strings.Builder
	in := map[string]any{"owner": repo.Owner, "name": repo.Name}
	slots := commitSlots[slices.IndexFunc(commitSlots, func(n int) bool { return n >= len(shas) })]
	for i := range slots {
		sha := strings.Repeat("0", 40)
		if i < len(shas) {
			sha = shas[i]
		}
		in[fmt.Sprintf("o%d", i)], in[fmt.Sprintf("use%d", i)] = sha, i < len(shas)
		fmt.Fprintf(&vars, ",$o%d:GitObjectID!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&fields, "a%d:object(oid:$o%d)@include(if:$use%d){...item} ", i, i, i)
	}
	query := `fragment item on Commit{` + commitSelection + ` associatedPullRequests(first:100){` + itemPage + ` nodes{number merged mergeCommit{oid} baseRepository{nameWithOwner} author{` + itemActor + `}}}} query($owner:String!,$name:String!` +
		vars.String() + `){repository(owner:$owner,name:$name){nameWithOwner ` + fields.String() + `}}`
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
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": query, "variables": in}, &wire); err != nil {
		if !ForgeLimitSpent(err) && (ghReadClass(err) == pager.Transient || IsForgeBodyOverCap(err) || droppedAnswer(err)) {
			err = errAsk{err}
		}
		return nil, err
	}
	for _, e := range wire.Errors {
		if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			return nil, Unverifiable(ForgeLimitSpentText+": "+StripControl(e.Message), nil)
		}
	}
	out := &commitAnswer{changes: map[string][]CommitChange{}, openers: map[int64]Account{}}
	broken := map[string]bool{}
	for _, e := range wire.Errors {
		if len(e.Path) < 2 {
			return nil, errAsk{Unverifiable("the forge answered with an error: "+StripControl(e.Message), nil)}
		}
		slot, _ := e.Path[1].(string)
		broken[slot] = true
	}
	var home string
	if json.Unmarshal(wire.Data.Repository["nameWithOwner"], &home) != nil || home == "" {
		return nil, Unverifiable("the forge does not say which repository it answered for", nil)
	}
	for _, raw := range wire.Data.Repository {
		var c struct {
			AssociatedPullRequests struct{ Nodes []json.RawMessage }
		}
		_ = json.Unmarshal(raw, &c) // what is no commit has none
		out.nodes += len(c.AssociatedPullRequests.Nodes)
	}
	for i, sha := range shas {
		slot := fmt.Sprintf("a%d", i)
		raw := wire.Data.Repository[slot]
		if broken[slot] {
			out.broken = append(out.broken, sha)
			continue
		}
		var c gqlCommit
		if len(raw) == 0 || json.Unmarshal(raw, &c) != nil || !strings.EqualFold(c.Oid, sha) {
			continue
		}
		out.commits = append(out.commits, c)
		if list, whole := commitChangesOf(raw, sha, home); whole {
			out.changes[sha] = list
			for _, ch := range list {
				out.openers[ch.Author.ID] = ch.Author
			}
		}
	}
	return out, nil
}

// droppedAnswer says whether a request was sent and its connection ended before an answer came.
func droppedAnswer(err error) bool {
	var sent *url.Error
	var op *net.OpError
	return errors.As(err, &sent) && (!errors.As(err, &op) || op.Op != "dial")
}

func commitChangesOf(raw json.RawMessage, sha, home string) ([]CommitChange, bool) {
	var w struct {
		Oid                    string
		AssociatedPullRequests *struct {
			PageInfo struct{ HasNextPage *bool }
			Nodes    []*struct {
				Number         int
				Merged         *bool
				MergeCommit    *struct{ Oid string }
				BaseRepository *struct{ NameWithOwner string }
				Author         *gqlActor
			}
		}
	}
	if len(raw) == 0 || json.Unmarshal(raw, &w) != nil || !strings.EqualFold(w.Oid, sha) {
		return nil, false
	}
	list := w.AssociatedPullRequests
	if list == nil || list.Nodes == nil || list.PageInfo.HasNextPage == nil || *list.PageInfo.HasNextPage {
		return nil, false
	}
	out := []CommitChange{}
	for _, n := range list.Nodes {
		if n == nil || n.Number <= 0 || n.Merged == nil || n.BaseRepository == nil || n.BaseRepository.NameWithOwner == "" {
			return nil, false
		}
		if !strings.EqualFold(n.BaseRepository.NameWithOwner, home) {
			continue
		}
		by, ok := n.Author.account()
		if !ok || *n.Merged && (n.MergeCommit == nil || !fullSHARe.MatchString(n.MergeCommit.Oid)) {
			return nil, false
		}
		c := CommitChange{Number: n.Number, Author: by}
		if *n.Merged {
			c.MergeCommitSHA = n.MergeCommit.Oid
		}
		out = append(out, c)
	}
	return out, true
}
