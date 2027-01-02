package deskkit

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// commitBatchSize is how many commits one query asks for.
const commitBatchSize = 100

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
		forgeAlone.Add(1)
		known, have := changes[left[k]]
		return g.readCommit(repo, left[k], known, have)
	}) {
		out[at[k]] = read
	}
	return out
}

// commitBatches asks for commits in shared queries. What it does not give whole is left out, so its
// own read asks again; the error is a used-up limit only. A query that the forge does not finish is
// halved, and after one group without any answer the rest is not tried.
func (g *GitHubForge) commitBatches(repo ForgeRepo, shas []string) (changes map[string][]CommitChange, by map[string]CommitAccounts, spent error) {
	changes = map[string][]CommitChange{}
	var found []gqlCommit
	for group := range slices.Chunk(shas, commitBatchSize) {
		answered := false
		for queue := [][]string{group}; len(queue) > 0; {
			next := queue[0]
			queue = queue[1:]
			got, err := g.commitBatch(repo, next, changes)
			var again errAsk
			switch {
			case ForgeLimitSpent(err):
				return changes, nil, err
			case err == nil:
				answered = true
				found = append(found, got...)
			case errors.As(err, &again) && len(next) > commitBatchSize/4:
				queue = append(queue, next[:len(next)/2], next[len(next)/2:])
			}
		}
		if !answered {
			break
		}
	}
	by, spent = g.commitAccounts(repo, found, nil)
	return changes, by, spent
}

// commitAccounts gives the accounts of commits, by SHA. The shared query names the account of a
// person only, so where it names none, one commit is read by itself for all that have the same two
// typed addresses: the forge links an account by the address alone. A commit whose accounts are not
// certain is left out; the error is a used-up limit only. Where one was met before, spent, nothing is read.
func (g *GitHubForge) commitAccounts(repo ForgeRepo, commits []gqlCommit, spent error) (map[string]CommitAccounts, error) {
	out := map[string]CommitAccounts{}
	same := map[string][]CommitAccounts{}
	for _, c := range commits {
		a, addresses, ok := c.accounts()
		switch {
		case !ok:
		case a.Author.ID != 0 && a.Committer.ID != 0:
			out[strings.ToLower(a.SHA)] = a
		default:
			key := fmt.Sprintf("%q %q %t", addresses[0], addresses[1], *a.Verified)
			same[key] = append(same[key], a)
		}
	}
	if spent != nil {
		return out, spent
	}
	for _, key := range slices.Sorted(maps.Keys(same)) {
		group := same[key]
		one := g.commitOfAddresses(repo, key, group[0].SHA)
		if ForgeLimitSpent(one.Err) {
			return out, one.Err
		}
		for _, a := range group {
			if one.Err != nil || *one.Verified != *a.Verified || a.Author.ID != 0 && a.Author != one.Author || a.Committer.ID != 0 && a.Committer != one.Committer {
				continue
			}
			a.Author, a.Committer = one.Author, one.Committer
			out[strings.ToLower(a.SHA)] = a
		}
	}
	return out, nil
}

// commitNames holds, for a minute, the one commit that was read for all with the same two addresses,
// so that the many groups of one run do not each read it again.
var commitNames = struct {
	sync.Mutex
	of map[string]*commitNamed
}{of: map[string]*commitNamed{}}

// commitNamed is locked while it is read: the groups that wait for it need the same answer. Those
// that need another one do not wait.
type commitNamed struct {
	sync.Mutex
	CommitRead
	at time.Time // zero: it is not known
}

const commitNamesFor = time.Minute

func (g *GitHubForge) commitOfAddresses(repo ForgeRepo, key, sha string) CommitRead {
	key = fmt.Sprintf("%s %s %x %s", g.baseURL(), strings.ToLower(repo.Slug()), sha256.Sum256([]byte(g.Token)), key)
	commitNames.Lock()
	maps.DeleteFunc(commitNames.of, func(_ string, n *commitNamed) bool {
		if !n.TryLock() {
			return false
		}
		defer n.Unlock()
		return time.Since(n.at) >= commitNamesFor
	})
	known := commitNames.of[key]
	if known == nil {
		known = &commitNamed{}
		commitNames.of[key] = known
	}
	commitNames.Unlock()
	known.Lock()
	defer known.Unlock()
	if time.Since(known.at) < commitNamesFor {
		return known.CommitRead
	}
	forgeAlone.Add(1)
	at := time.Now()
	one := g.readCommit(repo, sha, nil, true)
	if one.Err == nil {
		known.CommitRead, known.at = one, at
	}
	return one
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

// commitBatch asks one query for many commits. It puts the changes of those whose answer is whole
// into into and gives what it says of their makers.
func (g *GitHubForge) commitBatch(repo ForgeRepo, shas []string, into map[string][]CommitChange) (found []gqlCommit, err error) {
	var vars, fields strings.Builder
	in := map[string]any{"owner": repo.Owner, "name": repo.Name}
	for i := range commitBatchSize {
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
		if !ForgeLimitSpent(err) && (ghReadClass(err) == pager.Transient || IsForgeBodyOverCap(err)) {
			err = errAsk{err}
		}
		return nil, err
	}
	for _, e := range wire.Errors {
		if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			return nil, Unverifiable(ForgeLimitSpentText+": "+StripControl(e.Message), nil)
		}
	}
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
	for i, sha := range shas {
		slot := fmt.Sprintf("a%d", i)
		raw := wire.Data.Repository[slot]
		var c gqlCommit
		if broken[slot] || len(raw) == 0 || json.Unmarshal(raw, &c) != nil || !strings.EqualFold(c.Oid, sha) {
			continue
		}
		found = append(found, c)
		if list, whole := commitChangesOf(raw, sha, home); whole {
			into[sha] = list
		}
	}
	return found, nil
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
