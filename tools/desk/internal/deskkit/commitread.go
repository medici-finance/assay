package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
)

// commitBatchSize is how many commits one query asks for the changes of.
const commitBatchSize = 50

// CommitAccounts is who the forge says made a commit. Author and Committer are the accounts that
// the forge links to the typed addresses; anybody can type an address, so they prove something
// only on a commit whose signature the forge verified. Reason is the forge's word when it did not.
// Verified is nil where it was not read (GitLab), and Reason says so.
type CommitAccounts struct {
	SHA               string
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
var fullSHARe = regexp.MustCompile(`^[0-9a-f]{40}$`)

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
	changes := map[string][]CommitChange{}
	var spent error
	for rest := shas; len(rest) > 1 && spent == nil; rest = rest[min(len(rest), commitBatchSize):] {
		spent = g.commitChangesBatch(repo, rest[:min(len(rest), commitBatchSize)], changes)
	}
	return readEachCommit(repo, shas, parallel, spent, func(i int) CommitRead {
		known, have := changes[shas[i]]
		return g.readCommit(repo, shas[i], known, have)
	})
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
		Verification struct {
			Verified *bool  `json:"verified"`
			Reason   string `json:"reason"`
		} `json:"verification"`
	} `json:"commit"`
}

func (w ghCommitAccountsWire) accounts() CommitAccounts {
	a := CommitAccounts{SHA: w.SHA, Verified: w.Commit.Verification.Verified, Author: w.Author.account(), Committer: w.Committer.account()}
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

// commitChangesBatch asks one query for the changes of many commits. A commit whose answer is not
// whole is left out of into, so its own read asks again; the error is a used-up limit only.
func (g *GitHubForge) commitChangesBatch(repo ForgeRepo, shas []string, into map[string][]CommitChange) error {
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
	query := `fragment item on Commit{oid associatedPullRequests(first:100){` + itemPage + ` nodes{number merged mergeCommit{oid} baseRepository{nameWithOwner} author{` + itemActor + `}}}} query($owner:String!,$name:String!` +
		vars.String() + `){repository(owner:$owner,name:$name){nameWithOwner ` + fields.String() + `}}`
	var wire struct {
		Data struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": query, "variables": in}, &wire); err != nil {
		if ForgeLimitSpent(err) {
			return err
		}
		return nil
	}
	for _, e := range wire.Errors {
		if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			return Unverifiable(ForgeLimitSpentText+": "+StripControl(e.Message), nil)
		}
	}
	var home string
	if len(wire.Errors) > 0 || json.Unmarshal(wire.Data.Repository["nameWithOwner"], &home) != nil || home == "" {
		return nil
	}
	for i, sha := range shas {
		if list, whole := commitChangesOf(wire.Data.Repository[fmt.Sprintf("a%d", i)], sha, home); whole {
			into[sha] = list
		}
	}
	return nil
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
