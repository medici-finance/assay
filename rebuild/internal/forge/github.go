package forge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	ghapi "github.com/cli/go-gh/v2/pkg/api"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const GitHubAPI = "https://api.github.com"

// GitHub reaches github.com with one minted token.
type GitHub struct {
	Token string
	// Base replaces https://api.github.com.
	Base string
	// Only limits shared and batched reads to one repository.
	Only string
	// Observer counts requests in the performance record.
	Observer Observer
	// Exchange, when set, makes every request instead of this client, and words what went wrong itself.
	Exchange func(method, path string, body []byte) (*http.Response, error)
	ctx      context.Context
	rest     *ghapi.RESTClient
}

func (g *GitHub) base() string { return cmp.Or(g.Base, GitHubAPI) }

func (g *GitHub) transport() http.RoundTripper {
	var rt http.RoundTripper = countRequests{}
	if GitHubTransport != nil {
		rt = GitHubTransport(rt)
	}
	if g.ctx != nil {
		rt = contextTransport{g.ctx, rt}
	}
	return rt
}

func (g *GitHub) client() (*ghapi.RESTClient, error) {
	if g.Token == "" {
		return nil, &tokenMissing{kit.Unverifiable("refusing to reach the GitHub forge without an explicitly minted token — "+
			"the go-gh backend never falls back to an ambient gh-CLI keyring/config identity", nil)}
	}
	if g.rest != nil {
		return g.rest, nil
	}
	host := "github.com"
	if u, err := url.Parse(g.base()); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	rc, err := ghapi.NewRESTClient(ghapi.ClientOptions{Host: host, AuthToken: g.Token, Transport: capBodies{g.Observer.watch(g.transport(), perfrec.RequestProvider, false)}, Timeout: RequestTimeout})
	if err != nil {
		return nil, because(err, "cannot build go-gh REST client")
	}
	g.rest = rc
	return rc, nil
}

func (g *GitHub) open(ctx context.Context, method, path string, in any) (*http.Response, error) {
	rc, err := g.client()
	if err != nil {
		return nil, err
	}
	var raw []byte
	var body io.Reader
	if in != nil {
		if raw, err = json.Marshal(in); err != nil {
			return nil, because(err, "cannot marshal request body")
		}
		body = bytes.NewReader(raw)
	}
	if g.Exchange != nil {
		return g.Exchange(method, path, raw)
	}
	resp, err := rc.RequestWithContext(ctx, method, g.base()+path, body)
	var he *ghapi.HTTPError
	if errors.As(err, &he) {
		return nil, &APIError{Status: he.StatusCode, Method: method, Path: path, Message: he.Message,
			limited: RateLimitText.MatchString(fmt.Sprintf("HTTP %d: %s", he.StatusCode, he.Message))}
	}
	if err != nil && strings.HasSuffix(path, "/logs") {
		err = hideQuery(err)
	}
	if err != nil {
		return nil, because(err, "%s %s failed", method, path)
	}
	return resp, nil
}

// send makes one request; out may be nil when the answer does not matter.
func (g *GitHub) send(method, path string, in, out any) (http.Header, error) {
	resp, err := g.open(context.Background(), method, path, in)
	if err != nil {
		return nil, err
	}
	return read(resp, method+" "+path, out)
}

func read(resp *http.Response, what string, out any) (http.Header, error) {
	defer resp.Body.Close()
	raw, err := ReadBody(resp.Body, what)
	fail := func(err error, format string, args ...any) (http.Header, error) {
		return nil, &passing{kit.Unverifiable(fmt.Sprintf(format, args...), err)}
	}
	switch {
	case OverCap(err):
		return nil, err
	case err != nil:
		return fail(err, "%s response body cut off mid-transfer (%d bytes arrived) — refusing to treat a partial answer as a complete one", what, len(raw))
	case out == nil:
	case len(raw) == 0:
		return fail(nil, "%s returned HTTP %d with an empty body where a JSON answer was expected — an absent answer is not an empty one",
			what, resp.StatusCode)
	default:
		if err := typeNamed(json.Unmarshal(raw, out), ""); err != nil {
			return fail(err, "cannot parse %s response", what)
		}
	}
	return resp.Header, nil
}

// get reads one path below the repository.
func (g *GitHub) get(repo Repo, out any, path string, args ...any) (http.Header, error) {
	return g.send("GET", at(repo, path, args...), nil, out)
}

func at(repo Repo, path string, args ...any) string {
	return "/repos/" + repo.Slug() + fmt.Sprintf(path, args...)
}

func hasNext(h http.Header) bool {
	link := strings.Join(h.Values("Link"), ",")
	return strings.Contains(link, `rel="next"`) || strings.Contains(link, "rel=next")
}

const perPage = 100

// ghPages reads pages of 100 until a short one, at most max of them (0: no
// limit). whole is false when the last allowed page was full.
func ghPages[T any](g *GitHub, repo Repo, max int, path string, args ...any) (all []T, whole bool, err error) {
	for page := 1; max == 0 || page <= max; page++ {
		var chunk []T
		if _, err := g.get(repo, &chunk, "%s?per_page=100&page=%d", fmt.Sprintf(path, args...), page); err != nil {
			return nil, false, err
		}
		if all = append(all, chunk...); len(chunk) < perPage {
			return all, true, nil
		}
	}
	return all, false, nil
}

type actor struct {
	Login      string
	Typename   string `json:"__typename"`
	DatabaseID int64
}

func (a *actor) account() Account {
	if a == nil {
		return Account{}
	}
	acct := Account{Login: a.Login, ID: a.DatabaseID, Type: a.Typename}
	if a.Typename == "Bot" {
		acct.Login += "[bot]"
	}
	return acct
}

type ghLabelWire struct{ Name string }

func names(ls []ghLabelWire) []string {
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Name)
	}
	return out
}

type conn[T any] struct {
	PageInfo struct {
		HasNextPage bool
		EndCursor   string
	}
	Nodes []T
}

type gqlErrors []struct{ Message string }

func (e gqlErrors) text() string {
	msgs := make([]string, 0, len(e))
	for _, m := range e {
		msgs = append(msgs, m.Message)
	}
	return strings.Join(msgs, "; ")
}

type vars = map[string]any

func repoVars(repo Repo, more ...any) vars {
	v := vars{"owner": repo.Owner, "name": repo.Name}
	for i := 0; i+1 < len(more); i += 2 {
		v[more[i].(string)] = more[i+1]
	}
	return v
}

func (g *GitHub) graphql(query string, v vars, out any) error {
	resp, err := g.ask(query, v)
	if err == nil {
		_, err = read(resp, "POST /graphql", out)
	}
	return err
}

func (g *GitHub) ask(query string, v vars) (*http.Response, error) {
	ctx := context.Background()
	query, asked := g.pricedQuery(query)
	if asked {
		ctx = context.WithValue(ctx, priced{}, true)
	}
	return g.open(ctx, "POST", "/graphql", map[string]any{"query": query, "variables": v})
}

// ask reads one repository's data; an answer with errors is refused.
func ask[T any](g *GitHub, what, query string, v vars) (T, error) {
	var out struct {
		Data   struct{ Repository T }
		Errors gqlErrors
	}
	resp, err := g.ask(query, v)
	if err == nil {
		_, err = read(resp, "POST /graphql", &out)
		err = typeNamed(err, answers[what])
	}
	if err == nil && len(out.Errors) > 0 {
		err = unknown("%s GraphQL error: %s", what, out.Errors.text())
	}
	return out.Data.Repository, err
}

func (g *GitHub) mutate(what, query string, v vars) error {
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.graphql(query, v, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return unknown("%s GraphQL error: %s", what, out.Errors[0].Message)
	}
	return nil
}

type restUser struct {
	Login string
	ID    int64
	Type  string
}

type ghPullWire struct {
	PullRequest
	Author         any    // not read: GitHub names the author in user
	NodeID         string `json:"node_id"`
	ChangedFiles   int    `json:"changed_files"`
	User           restUser
	Head, Base     restRef
	HTMLURL        string `json:"html_url"`
	UpdatedAt      string `json:"updated_at"`
	MergedAt       string `json:"merged_at"`
	MergeCommitSHA string `json:"merge_commit_sha"`
	Labels         []ghLabelWire
	Mergeable      *bool
	MergeableState string `json:"mergeable_state"`
}

type ghPullRepoWire struct {
	FullName string `json:"full_name"`
}

type restRef struct {
	SHA, Ref string
	Repo     *ghPullRepoWire
}

func (w ghPullWire) change() *PullRequest {
	p := w.PullRequest
	p.NodeID, p.ChangedFiles, p.URL, p.UpdatedAt, p.MergedAt = w.NodeID, w.ChangedFiles, w.HTMLURL, w.UpdatedAt, w.MergedAt
	p.Author = Account{Login: w.User.Login, ID: w.User.ID}
	p.HeadSHA, p.HeadRef, p.BaseSHA, p.BaseRef = w.Head.SHA, w.Head.Ref, w.Base.SHA, w.Base.Ref
	p.Labels, p.MergeStateStatus = names(w.Labels), strings.ToUpper(strings.TrimSpace(w.MergeableState))
	if p.Merged {
		p.MergeCommitSHA = w.MergeCommitSHA
	}
	switch {
	case w.Mergeable == nil:
		p.Mergeable = MergeableUnknown
	case *w.Mergeable:
		p.Mergeable = Mergeable
	default:
		p.Mergeable = MergeableConflicting
	}
	if h, b := w.Head.Repo, w.Base.Repo; h != nil && b != nil && h.FullName != "" && b.FullName != "" {
		p.CrossRepo = CrossRepoFork
		if strings.EqualFold(h.FullName, b.FullName) {
			p.CrossRepo = CrossRepoSame
		}
	}
	return &p
}

func (g *GitHub) GetPullRequest(repo Repo, number int) (*PullRequest, error) {
	var w ghPullWire
	if _, err := g.get(repo, &w, "/pulls/%d", number); err != nil {
		return nil, err
	}
	return w.change(), nil
}

type ghIssueWire struct {
	Issue
	Author, Confidential any
	User                 restUser
	ClosedBy             *restUser `json:"closed_by"`
	PullRequest          *struct{} `json:"pull_request"`
	HTMLURL              string    `json:"html_url"`
	CreatedAt            string    `json:"created_at"`
	UpdatedAt            string    `json:"updated_at"`
	Labels               []ghLabelWire
}

func (g *GitHub) GetIssue(repo Repo, number int) (*Issue, error) {
	var w ghIssueWire
	if _, err := g.get(repo, &w, "/issues/%d", number); err != nil {
		return nil, err
	}
	is := w.Issue
	is.Author = Account{Login: w.User.Login, ID: w.User.ID, Type: w.User.Type}
	is.IsPullRequest, is.URL, is.Labels = w.PullRequest != nil, w.HTMLURL, names(w.Labels)
	is.CreatedAt, is.UpdatedAt = w.CreatedAt, w.UpdatedAt
	if c := w.ClosedBy; is.State == "closed" && c != nil {
		is.ClosedBy = Account{Login: c.Login, ID: c.ID, Type: c.Type}
	}
	return &is, nil
}

func (g *GitHub) GetIssueTyped(repo Repo, number int, kind Target) (*Issue, error) {
	if err := checkKind(kind, "GetIssueTyped", repo, number); err != nil {
		return nil, err
	}
	is, err := g.GetIssue(repo, number)
	if err != nil {
		return nil, err
	}
	if is.IsPullRequest && kind == TargetIssue {
		return nil, unknown("could-not-check: %s#%d is a pull request, not an issue — state the kind you mean (--kind pr)", repo.Slug(), number)
	}
	if !is.IsPullRequest && kind == TargetChange {
		return nil, unknown("could-not-check: %s#%d is an issue, not a pull request — state the kind you mean (--kind issue)", repo.Slug(), number)
	}
	return is, nil
}

const oneChangePerBranch = "could-not-check: %d open changes share source branch %q in %s — refusing to guess which one is " +
	"meant; a single open change per source branch is the assumption this read is allowed to make, and it does not hold here"

func (g *GitHub) OpenChangeForBranch(repo Repo, branch string) (*PullRequest, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, unknown("OpenChangeForBranch needs a non-empty source branch for %s", repo.Slug())
	}
	var w []ghPullWire
	if _, err := g.get(repo, &w, "/pulls?head=%s&state=open&per_page=100", url.QueryEscape(repo.Owner+":"+branch)); err != nil || len(w) == 0 {
		return nil, err
	}
	if len(w) > 1 {
		return nil, unknown(oneChangePerBranch, len(w), branch, repo.Slug())
	}
	return w[0].change(), nil
}

func (g *GitHub) SearchIssues(repo Repo, in SearchIssuesInput) ([]IssueSearchResult, error) {
	if m, err := in.marker(); m != nil || err != nil {
		if err != nil {
			return nil, err
		}
		return g.searchMarkers(repo, *m)
	}
	scope := "is:issue"
	if in.OpenOnly {
		scope += " is:open"
	}
	q := strings.TrimSpace(fmt.Sprintf("repo:%s %s %s", repo.Slug(), scope, strings.TrimSpace(in.Query)))
	type ghIssueSearchWire struct {
		Incomplete bool `json:"incomplete_results"`
		Items      []struct {
			IssueSearchResult
			Labels  []ghLabelWire
			HTMLURL string `json:"html_url"`
			Body    any
		}
	}
	var w ghIssueSearchWire
	if _, err := g.send("GET", "/search/issues?q="+url.QueryEscape(q)+"&per_page=200", nil, &w); err != nil {
		return nil, err
	}
	if w.Incomplete {
		return nil, unknown("could-not-check: the issue search in %s returned incomplete results", repo.Slug())
	}
	out := make([]IssueSearchResult, 0, len(w.Items))
	for _, it := range w.Items {
		it.IssueSearchResult.Labels, it.URL = names(it.Labels), it.HTMLURL
		out = append(out, it.IssueSearchResult)
	}
	return out, nil
}

func (g *GitHub) ListLabels(repo Repo) ([]string, error) {
	ls, _, err := ghPages[ghLabelWire](g, repo, 40, "/labels")
	if len(ls) == 0 {
		return nil, err
	}
	return names(ls), err
}

const pullFields = `{number title body state isDraft createdAt lastEditedAt updatedAt author{login __typename} mergeStateStatus mergeable ` +
	`headRefOid headRefName baseRefName `

const rollupFields = `labels(first:100){nodes{name}} commits(last:1){nodes{commit{oid committedDate statusCheckRollup{contexts(first:100)` +
	`{nodes{__typename ...on CheckRun{databaseId name status conclusion startedAt completedAt} ...on StatusContext{context state createdAt}}}}}}}}}}}`

const openPulls = `pullRequests(states:OPEN,first:$first,after:$after,orderBy:{field:CREATED_AT,direction:DESC})` +
	`{pageInfo{hasNextPage endCursor} nodes`

const openHead = `query($owner:String!,$name:String!,$first:Int!,$after:String){repository(owner:$owner,name:$name){`

const actorFields = `login __typename ...on User{databaseId} ...on Bot{databaseId}`

const openChangesQuery = openHead + openPulls + pullFields + rollupFields

const reviewQueueQuery = openHead + `visibility ` + openPulls + pullFields + `reviews(first:100){pageInfo{hasNextPage} nodes{databaseId author{` +
	actorFields + `} state commit{oid} body submittedAt}} ` + rollupFields

const listChangesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[PullRequestState!],$head:String)` +
	`{repository(owner:$owner,name:$name){pullRequests(states:$states,headRefName:$head,first:$first,after:$after,orderBy:{field:UPDATED_AT,direction:DESC})` +
	`{pageInfo{hasNextPage endCursor} nodes{number state headRefOid headRefName baseRefName title body mergedAt updatedAt isCrossRepository ` +
	`headRepository{nameWithOwner} author{` + actorFields + `}}}}}`

type openNode struct {
	OpenChange
	IsDraft                              bool
	Author                               *actor
	HeadRefOid, HeadRefName, BaseRefName string
	Labels                               conn[ghLabelWire]
	Reviews                              *conn[struct {
		Review
		DatabaseID int64
		Author     *actor
		Commit     *struct{ Oid string }
	}]
	Commits conn[struct {
		Commit struct {
			Oid, CommittedDate string
			StatusCheckRollup  *struct {
				Contexts conn[struct {
					RollupNode
					Typename   string `json:"__typename"`
					DatabaseID int64
				}]
			}
		}
	}]
}

func (n openNode) change() OpenChange {
	c := n.OpenChange
	c.Draft, c.HeadSHA, c.HeadRef, c.BaseRef = n.IsDraft, n.HeadRefOid, n.HeadRefName, n.BaseRefName
	c.Author = n.Author.account()
	c.Author.Type = ""
	for _, l := range n.Labels.Nodes {
		c.Labels = append(c.Labels, l.Name)
	}
	if len(n.Commits.Nodes) == 0 {
		return c
	}
	head := n.Commits.Nodes[0].Commit
	if head.Oid != "" && head.Oid == n.HeadRefOid {
		c.HeadCommittedAt = head.CommittedDate
	}
	if r := head.StatusCheckRollup; r != nil {
		for _, x := range r.Contexts.Nodes {
			x.RollupNode.Typename, x.RollupNode.ID = x.Typename, idText(x.DatabaseID)
			c.Rollup = append(c.Rollup, x.RollupNode)
		}
	}
	return c
}

func idText(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

const openCap = 100

func (g *GitHub) openChanges(repo Repo, query, what string) (nodes []openNode, visibility string, cut bool, err error) {
	w := walk[openNode]{what: what, maxItems: openCap, key: func(n openNode) int { return n.Number }}
	nodes, cut, err = w.read(func(after any, size int) (conn[openNode], error) {
		out, err := ask[struct {
			Visibility   string
			PullRequests conn[openNode]
		}](g, what, query, repoVars(repo, "first", size, "after", after))
		if after == nil && err == nil {
			visibility = strings.ToLower(out.Visibility)
		}
		return out.PullRequests, err
	})
	if !slices.Contains([]string{"public", "private", "internal"}, visibility) {
		visibility = ""
	}
	return nodes, visibility, cut, err
}

func (g *GitHub) ListOpenChanges(repo Repo) (*OpenChanges, error) {
	nodes, _, cut, err := g.openChanges(repo, openChangesQuery, "open-changes")
	if err != nil {
		return nil, err
	}
	out := &OpenChanges{Changes: make([]OpenChange, 0, len(nodes)), Cap: openCap, TruncatedAtCap: cut}
	for _, n := range nodes {
		out.Changes = append(out.Changes, n.change())
	}
	return out, nil
}

func (g *GitHub) ReviewQueueSnapshot(repo Repo) (*ReviewQueue, error) {
	nodes, visibility, cut, err := g.openChanges(repo, reviewQueueQuery, "review-queue")
	if err != nil {
		return nil, err
	}
	out := &ReviewQueue{Visibility: visibility, Changes: make([]QueuedChange, 0, len(nodes)), Cap: openCap, TruncatedAtCap: cut}
	for _, n := range nodes {
		q := QueuedChange{OpenChange: n.change()}
		if len(n.Commits.Nodes) == 1 {
			c := n.Commits.Nodes[0].Commit
			r := c.StatusCheckRollup
			q.MonitorChecksComplete = c.Oid != "" && c.Oid == n.HeadRefOid && r != nil && r.Contexts.Nodes != nil && len(r.Contexts.Nodes) < 100
		}
		if rv := n.Reviews; rv != nil && !rv.PageInfo.HasNextPage && len(rv.Nodes) <= 100 {
			q.ReviewsComplete = true
			for _, r := range rv.Nodes {
				r.Review.ID, r.Review.Author = r.DatabaseID, r.Author.account()
				r.Review.Author.Type = ""
				if r.Commit != nil {
					r.CommitID = r.Commit.Oid
				}
				q.Reviews = append(q.Reviews, r.Review)
			}
		}
		out.Changes = append(out.Changes, q)
	}
	return out, nil
}

const noStates = "ListChanges was asked for no states — the state set must be stated (open/merged/closed), never defaulted to a whole-repo scan"

func (g *GitHub) ListChanges(repo Repo, states ChangeStates) (*ChangeList, error) {
	if !states.any() {
		return nil, unknown(noStates)
	}
	var want []string
	for _, s := range []string{"OPEN", "MERGED", "CLOSED"} {
		if states.Want(s) {
			want = append(want, s)
		}
	}
	type node struct {
		ChangeRef
		HeadRefOid, HeadRefName, BaseRefName string
		IsCrossRepository                    *bool
		HeadRepository                       *struct{ NameWithOwner string }
		Author                               *actor
	}
	w := walk[node]{what: "list-changes", maxItems: 500, key: func(n node) int { return n.Number }}
	out := &ChangeList{PageCap: 20}
	if states.HeadRef != "" {
		w.maxItems, w.maxRequests, out.PageCap = 0, 100, 100
	}
	nodes, cut, err := w.read(func(after any, size int) (conn[node], error) {
		v := repoVars(repo, "first", size, "states", want, "after", after)
		if states.HeadRef != "" {
			v["head"] = states.HeadRef
		}
		r, err := ask[struct{ PullRequests conn[node] }](g, "list-changes", listChangesQuery, v)
		return r.PullRequests, err
	})
	if err != nil {
		return nil, err
	}
	out.Incomplete = cut
	for _, n := range nodes {
		c := n.ChangeRef
		c.State, c.HeadSHA, c.HeadRef, c.BaseRef, c.Author = strings.ToUpper(c.State), n.HeadRefOid, n.HeadRefName, n.BaseRefName, n.Author.account()
		if n.IsCrossRepository != nil {
			c.CrossRepo = CrossRepoSame
			if *n.IsCrossRepository {
				c.CrossRepo = CrossRepoFork
			}
		}
		if n.HeadRepository != nil {
			c.HeadRepo = n.HeadRepository.NameWithOwner
		}
		out.Changes = append(out.Changes, c)
	}
	return out, nil
}

// attestation reports the desk's own record of a run about to start, which is no open work. Anyone
// else's issue with such a title is.
func attestation(title, author string) bool {
	desk, ok := kit.RoleAppLogin("desk")
	return ok && SameActor(author, desk) && slices.ContainsFunc([]string{"verifier", "worker"}, func(role string) bool {
		agent, bound := kit.RoleAppLogin(role)
		return bound && !SameActor(desk, agent) &&
			strings.HasPrefix(title, map[string]string{"verifier": "[verification-attestation] ", "worker": "[worker-attestation] "}[role])
	})
}

const tooManyIssues = "could-not-check: %s still reports more open issues after %d pages of %d (the open-issue " +
	"page ceiling) — refusing to hand back a PARTIAL open-issue set, because a consumer reads an issue's " +
	"absence from this list as evidence about it and would act on issues that are still open"

func truncated(format string, args ...any) error {
	e := kit.Unverifiable(fmt.Sprintf(format, args...), nil)
	e.ReadClass = "truncated"
	return e
}

// checkScope guards the reads that take a repository from outside.
func checkScope(repo Repo, only string) error {
	if !repo.valid() {
		return refuse("shared read: %q is not one owner/name repository coordinate", repo.Slug())
	}
	if only != "" && !strings.EqualFold(repo.Slug(), only) {
		return refuse("shared read: the credential was admitted for %q only; %q is outside its scope", only, repo.Slug())
	}
	return nil
}

func (g *GitHub) ListOpenIssues(repo Repo) ([]IssueSummary, error) {
	if err := checkScope(repo, g.Only); err != nil {
		return nil, err
	}
	out := []IssueSummary{}
	for page := 1; page <= 100; page++ {
		var raw json.RawMessage
		h, err := g.get(repo, &raw, "/issues?page=%d&per_page=100&state=open", page)
		if err != nil {
			return nil, err
		}
		var chunk []ghIssueWire
		if err := typeNamed(json.Unmarshal(raw, &chunk), "[]github.wireIssue"); err != nil {
			return nil, fmt.Errorf("could-not-check: cannot parse the open-issue page %d of %s: %w", page, repo.Slug(), err)
		}
		for _, w := range chunk {
			if w.PullRequest == nil && !attestation(w.Title, w.User.Login) {
				out = append(out, IssueSummary{Number: w.Number, Title: w.Title, Author: Account{Login: w.User.Login, ID: w.User.ID},
					Labels: names(w.Labels), CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt, URL: w.HTMLURL})
			}
		}
		if len(chunk) < perPage && !hasNext(h) {
			return out, nil
		}
	}
	return nil, truncated(tooManyIssues, repo.Slug(), 100, perPage)
}

const listIssuesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[IssueState!],$labels:[String!])` +
	`{repository(owner:$owner,name:$name){issues(states:$states,labels:$labels,first:$first,after:$after,orderBy:{field:CREATED_AT,direction:DESC})` +
	`{pageInfo{hasNextPage endCursor} nodes{number title state createdAt closedAt url labels(first:100){nodes{name} pageInfo{hasNextPage}} author{` +
	actorFields + `}}}}}`

func (g *GitHub) ListIssues(repo Repo, in IssueListQuery) (*IssueList, error) {
	if err := in.check(); err != nil {
		return nil, err
	}
	states := map[string][]string{"open": {"OPEN"}, "closed": {"CLOSED"}, "all": {"OPEN", "CLOSED"}}[in.State]
	var labels, after any
	if in.Label != "" {
		labels = []string{in.Label}
	}
	out := &IssueList{Issues: []IssueSummary{}, PageCap: 100}
	for page := 1; ; page++ {
		r, err := ask[*struct {
			Issues conn[struct {
				IssueSummary
				Labels conn[ghLabelWire]
				Author *actor
			}]
		}](g, "list-issues", listIssuesQuery, repoVars(repo, "first", perPage, "after", after, "states", states, "labels", labels))
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, unknown("could-not-check: %s resolved no repository for the issue list", repo.Slug())
		}
		for _, n := range r.Issues.Nodes {
			is := n.IssueSummary
			is.Labels, is.Author, is.State = names(n.Labels.Nodes), n.Author.account(), strings.ToLower(is.State)
			out.Incomplete = out.Incomplete || n.Labels.PageInfo.HasNextPage
			out.Issues = append(out.Issues, is)
		}
		next := r.Issues.PageInfo
		if !next.HasNextPage {
			return out, nil
		}
		if page == out.PageCap || next.EndCursor == "" {
			out.Incomplete = true
			return out, nil
		}
		after = next.EndCursor
	}
}

const issueStateEventsQuery = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){issue(number:$number)` +
	`{timelineItems(first:100,itemTypes:[CLOSED_EVENT,REOPENED_EVENT]){pageInfo{hasNextPage} nodes{__typename ` +
	`...on ClosedEvent{createdAt actor{` + actorFields + `}} ...on ReopenedEvent{createdAt actor{` + actorFields + `}}}} ` +
	`closedByPullRequestsReferences(first:100,includeClosedPrs:true){pageInfo{hasNextPage} nodes{number state merged repository{nameWithOwner} author{` +
	actorFields + `}}}}}}`

func (g *GitHub) IssueStateEvents(repo Repo, number int) (*IssueStateHistory, error) {
	r, err := ask[struct {
		Issue *struct {
			TimelineItems conn[struct {
				Typename  string `json:"__typename"`
				CreatedAt string
				Actor     *actor
			}]
			Closing conn[struct {
				Number     int
				State      string
				Merged     *bool
				Repository struct{ NameWithOwner string }
				Author     *actor
			}] `json:"closedByPullRequestsReferences"`
		}
	}](g, "issue-state-events", issueStateEventsQuery, repoVars(repo, "number", number))
	if err != nil {
		return nil, err
	}
	is := r.Issue
	if is == nil {
		return nil, unknown("could-not-check: %s carries no issue at number %d, so its state history could not be read", repo.Slug(), number)
	}
	out := &IssueStateHistory{Events: []IssueStateEvent{}, ClosingChanges: []ClosingChange{},
		Complete: !is.TimelineItems.PageInfo.HasNextPage && !is.Closing.PageInfo.HasNextPage}
	for _, n := range is.TimelineItems.Nodes {
		kind, ok := map[string]string{"ClosedEvent": "closed", "ReopenedEvent": "reopened"}[n.Typename]
		if !ok {
			out.Complete = false
			continue
		}
		out.Events = append(out.Events, IssueStateEvent{Kind: kind, Actor: n.Actor.account(), CreatedAt: n.CreatedAt})
	}
	for _, n := range is.Closing.Nodes {
		merged := n.Merged != nil && *n.Merged && n.State == "MERGED"
		if n.Repository.NameWithOwner == "" || !merged && (n.Merged == nil || *n.Merged || n.State != "OPEN" && n.State != "CLOSED") {
			out.Complete = false
		}
		out.ClosingChanges = append(out.ClosingChanges,
			ClosingChange{Repo: n.Repository.NameWithOwner, Number: n.Number, Merged: merged, Author: n.Author.account()})
	}
	return out, nil
}

func (g *GitHub) ListChangeCommits(repo Repo, number int) (*ChangeCommits, error) {
	var pr struct {
		Commits *int `json:"commits"`
	}
	if _, err := g.get(repo, &pr, "/pulls/%d", number); err != nil {
		return nil, err
	}
	out, more := &ChangeCommits{SHAs: []string{}}, true
	for page := 1; more && page <= 3; page++ {
		var chunk []struct {
			SHA string `json:"sha"`
		}
		h, err := g.get(repo, &chunk, "/pulls/%d/commits?per_page=100&page=%d", number, page)
		if err != nil {
			return nil, err
		}
		for _, c := range chunk {
			out.SHAs = append(out.SHAs, c.SHA)
		}
		more = len(chunk) == perPage || hasNext(h)
	}
	out.Complete = !more && pr.Commits != nil && *pr.Commits == len(out.SHAs)
	return out, nil
}

func (g *GitHub) RepoDefaultBranch(repo Repo) (string, error) {
	var w struct {
		DefaultBranch string `json:"default_branch"`
	}
	if _, err := g.get(repo, &w, ""); err != nil {
		return "", err
	}
	if w.DefaultBranch == "" {
		return "", unknown("could-not-check: %s reported no default branch — refusing to assume one", repo.Slug())
	}
	return w.DefaultBranch, nil
}

func (g *GitHub) RepoVisibility(repo Repo) (string, error) {
	var w struct {
		Visibility string `json:"visibility"`
	}
	if _, err := g.get(repo, &w, ""); err != nil {
		return "", err
	}
	if w.Visibility == "" {
		return "", unknown("repo %s has no .visibility field in API response", repo.Slug())
	}
	return w.Visibility, nil
}

type ghReviewWire struct {
	Review
	Author      any
	HTMLURL     string `json:"html_url"`
	User        restUser
	CommitID    string `json:"commit_id"`
	SubmittedAt string `json:"submitted_at"`
}

func reviews(ws []ghReviewWire) []Review {
	out := make([]Review, 0, len(ws))
	for _, w := range ws {
		r := w.Review
		r.URL, r.CommitID, r.SubmittedAt, r.Author = w.HTMLURL, w.CommitID, w.SubmittedAt, Account{Login: w.User.Login, ID: w.User.ID}
		out = append(out, r)
	}
	return out
}

func (g *GitHub) ReviewsAtHead(repo Repo, number int) ([]Review, error) {
	ws, _, err := ghPages[ghReviewWire](g, repo, 0, "/pulls/%d/reviews", number)
	if len(ws) == 0 {
		return nil, err
	}
	return reviews(ws), err
}

var lastPage = regexp.MustCompile(`<([^>]*)>;\s*rel="last"\s*$`)

// recentReviews reads the first and the last page only, and says what it left out.
func (g *GitHub) recentReviews(repo Repo, number int) ([]Review, string, error) {
	read := func(page int) ([]Review, http.Header, error) {
		var ws []ghReviewWire
		h, err := g.get(repo, &ws, "/pulls/%d/reviews?per_page=100&page=%d", number, page)
		return reviews(ws), h, err
	}
	first, h, err := read(1)
	if err != nil {
		return nil, "", err
	}
	if len(first) < perPage && !hasNext(h) {
		return first, "", nil
	}
	last := 0
	for _, link := range strings.Split(strings.Join(h.Values("Link"), ","), ",") {
		if m := lastPage.FindStringSubmatch(link); m != nil && last < 2 {
			if u, err := url.Parse(m[1]); err == nil {
				last, _ = strconv.Atoi(u.Query().Get("page"))
			}
		}
	}
	if last < 2 {
		return first, "oldest review page retained; newest coverage cannot be established from pagination", nil
	}
	rows, h, err := read(last)
	switch {
	case err != nil:
		return first, "oldest review page retained; newest page unavailable: " + err.Error(), nil
	case len(rows) == 0 || hasNext(h):
		return rows, "requested last review page; history changed during collection and newest coverage is unknown", nil
	case last == 2:
		return append(first, rows...), "", nil
	}
	return rows, "newest review page retained; earlier submissions omitted", nil
}

type ghFileWire struct {
	Filename string
	Previous string `json:"previous_filename"`
	Status   string
	Patch    *string

	Additions, Deletions int
}

func (f ghFileWire) change() ChangedFile {
	return ChangedFile{Filename: f.Filename, PreviousFilename: f.Previous, Status: f.Status, Lines: f.Additions + f.Deletions}
}

func (g *GitHub) ListChangedFiles(repo Repo, number int) ([]ChangedFile, error) {
	fs, _, err := ghPages[ghFileWire](g, repo, 40, "/pulls/%d/files", number)
	var out []ChangedFile
	for _, f := range fs {
		c := f.change()
		if c.PatchAbsent = f.Patch == nil; f.Patch != nil {
			c.Patch = *f.Patch
		}
		out = append(out, c)
	}
	return out, err
}

const maxCIPages = 25

// ghCIPages reads one paged list about a commit and the total its first page gives.
func ghCIPages[W any](g *GitHub, repo Repo, sha, what string, rows func(W) int, first func(W), each func(W)) error {
	for page := 1; page <= maxCIPages; page++ {
		var w W
		if _, err := g.get(repo, &w, "/commits/%s/%s?per_page=100&page=%d", sha, what, page); err != nil {
			return err
		}
		if page == 1 {
			first(w)
		}
		if each(w); rows(w) < perPage {
			break
		}
	}
	return nil
}

func (g *GitHub) ChecksAtHead(repo Repo, sha string) (*ChecksAtHead, error) {
	out := &ChecksAtHead{}
	type ghCombinedStatusWire struct {
		State    string
		Total    int `json:"total_count"`
		Statuses []struct {
			StatusContext
			TargetURL string `json:"target_url"`
			CreatedAt string `json:"created_at"`
		}
	}
	err := ghCIPages(g, repo, sha, "status", func(w ghCombinedStatusWire) int { return len(w.Statuses) },
		func(w ghCombinedStatusWire) { out.CombinedState, out.StatusTotalCount = w.State, w.Total },
		func(w ghCombinedStatusWire) {
			for _, s := range w.Statuses {
				out.Statuses = append(out.Statuses, StatusContext{State: s.State, Context: s.Context, CreatedAt: s.CreatedAt, URL: s.TargetURL})
			}
		})
	if err != nil {
		return nil, err
	}
	type ghCheckRunsWire struct {
		Total int `json:"total_count"`
		Runs  []struct {
			ID                       int64
			Name, Status, Conclusion string
			HTMLURL                  string `json:"html_url"`
			DetailsURL               string `json:"details_url"`
			StartedAt                string `json:"started_at"`
			CompletedAt              string `json:"completed_at"`
			App                      struct{ Slug string }
		} `json:"check_runs"`
	}
	err = ghCIPages(g, repo, sha, "check-runs", func(w ghCheckRunsWire) int { return len(w.Runs) },
		func(w ghCheckRunsWire) { out.CheckRunsTotalCount = w.Total },
		func(w ghCheckRunsWire) {
			for _, c := range w.Runs {
				r := CheckRun{ID: idText(c.ID), URL: cmp.Or(c.DetailsURL, c.HTMLURL), Name: c.Name, Status: c.Status, Conclusion: c.Conclusion,
					StartedAt: c.StartedAt, CompletedAt: c.CompletedAt, AppSlug: c.App.Slug}
				if r.AppSlug == "github-actions" {
					r.RunID, r.JobID = g.actionsIDs(repo, r.URL)
					if r.JobID == "" {
						run, job := g.actionsIDs(repo, c.HTMLURL)
						if r.RunID == "" || r.RunID == run && job != "" {
							r.RunID, r.JobID = run, job
						}
					}
				}
				out.CheckRuns = append(out.CheckRuns, r)
			}
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}

var actionsPath = regexp.MustCompile(`^([1-9][0-9]*)(?:/job/([1-9][0-9]*))?$`)

// actionsIDs reads the run and job from a link to this repository's Actions tab.
func (g *GitHub) actionsIDs(repo Repo, raw string) (run, job string) {
	u, err := url.Parse(raw)
	api, apiErr := url.Parse(g.base())
	if err != nil || apiErr != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawPath != "" {
		return "", ""
	}
	host := api.Host
	if strings.EqualFold(host, "api.github.com") {
		host = "github.com"
	}
	rest, ok := strings.CutPrefix(strings.ToLower(u.Path), "/"+strings.ToLower(repo.Slug())+"/actions/runs/")
	m := actionsPath.FindStringSubmatch(rest)
	if !ok || m == nil || !strings.EqualFold(u.Host, host) {
		return "", ""
	}
	for _, id := range m[1:] {
		if _, err := strconv.ParseInt(id, 10, 64); id != "" && err != nil {
			return "", ""
		}
	}
	return m[1], m[2]
}

func (g *GitHub) CheckSuitesAtHead(repo Repo, sha string) (*CheckSuitesAtHead, error) {
	out := &CheckSuitesAtHead{}
	type ghCheckSuitesWire struct {
		Total  int `json:"total_count"`
		Suites []struct {
			ID                 int64
			Status, Conclusion string
			App                struct{ Slug string }
			Runs               int    `json:"latest_check_runs_count"`
			CreatedAt          string `json:"created_at"`
		} `json:"check_suites"`
	}
	err := ghCIPages(g, repo, sha, "check-suites", func(w ghCheckSuitesWire) int { return len(w.Suites) },
		func(w ghCheckSuitesWire) { out.TotalCount = w.Total },
		func(w ghCheckSuitesWire) {
			for _, s := range w.Suites {
				out.Suites = append(out.Suites, CheckSuite{ID: idText(s.ID), App: s.App.Slug, Status: s.Status, Conclusion: s.Conclusion,
					RunCount: s.Runs, CreatedAt: s.CreatedAt})
			}
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// labelEvents reads the label part of an issue's timeline.
func (g *GitHub) labelEvents(repo Repo, number int) (out []LabelEvent, whole bool, err error) {
	type ghTimelineWire struct {
		Event     string
		CreatedAt string `json:"created_at"`
		Label     ghLabelWire
		Actor     restUser
	}
	es, whole, err := ghPages[ghTimelineWire](g, repo, 40, "/issues/%d/timeline", number)
	for _, e := range es {
		if e.Event == "labeled" || e.Event == "unlabeled" {
			out = append(out, LabelEvent{Name: e.Label.Name, AppliedBy: e.Actor.Login, AppliedByID: e.Actor.ID, CreatedAt: e.CreatedAt,
				Removed: e.Event == "unlabeled"})
		}
	}
	return out, whole, err
}

func (g *GitHub) ListLabelEvents(repo Repo, number int) ([]LabelEvent, error) {
	out, whole, err := g.labelEvents(repo, number)
	if err == nil && !whole {
		return nil, errors.New("label timeline exceeded page bound")
	}
	return out, err
}

func (g *GitHub) ListIssueLabelEvents(repo Repo, number int) ([]LabelEvent, error) {
	return g.ListLabelEvents(repo, number)
}

func (g *GitHub) IssueLabelHistory(repo Repo, number int) (*LabelHistory, error) {
	out, whole, err := g.labelEvents(repo, number)
	if err != nil {
		return nil, err
	}
	return &LabelHistory{Events: out, Complete: whole}, nil
}

type ghCommitWire struct {
	SHA               string
	Parents           []struct{ SHA string }
	Files             []ghFileWire
	Author, Committer restUser
	Commit            struct{ Committer struct{ Date string } }
}

func (w ghCommitWire) commit() RepoCommit {
	c := RepoCommit{SHA: w.SHA, CommittedDate: w.Commit.Committer.Date, AuthorLogin: w.Author.Login, CommitterLogin: w.Committer.Login,
		FilesComplete: w.Files != nil && len(w.Files) < 300}
	if w.Parents != nil {
		c.Parents = []string{}
	}
	for _, p := range w.Parents {
		c.Parents = append(c.Parents, p.SHA)
	}
	for _, f := range w.Files {
		c.Files = append(c.Files, f.change())
	}
	return c
}

func (g *GitHub) commits(repo Repo, path string, args ...any) ([]RepoCommit, error) {
	var ws []ghCommitWire
	if _, err := g.get(repo, &ws, path, args...); err != nil {
		return nil, err
	}
	out := make([]RepoCommit, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.commit())
	}
	return out, nil
}

func (g *GitHub) ListRecentCommits(repo Repo, limit int) ([]RepoCommit, error) {
	if limit <= 0 {
		return nil, unknown("ListRecentCommits needs a positive limit")
	}
	out, err := g.commits(repo, "/commits?per_page=%d", limit)
	if statusOf(err) == http.StatusConflict {
		return nil, fmt.Errorf("%s: %w", err, ErrEmptyRepo)
	}
	return out, err
}

func checkFileCommits(repo Repo, ref, file string, limit int) error {
	if limit <= 0 || limit > 100 {
		return unknown("ListFileCommits needs a limit in [1, 100]")
	}
	if strings.TrimSpace(ref) == "" || strings.TrimSpace(file) == "" {
		return unknown("ListFileCommits needs a ref and a file for %s", repo.Slug())
	}
	return nil
}

func (g *GitHub) ListFileCommits(repo Repo, ref, file string, limit int) ([]RepoCommit, error) {
	if err := checkFileCommits(repo, ref, file, limit); err != nil {
		return nil, err
	}
	return g.commits(repo, "/commits?sha=%s&path=%s&per_page=%d", url.QueryEscape(ref), url.QueryEscape(file), limit)
}

func (g *GitHub) ListCommitChanges(repo Repo, sha string) ([]int, error) {
	if strings.TrimSpace(sha) == "" {
		return nil, unknown("ListCommitChanges needs a non-empty sha for %s", repo.Slug())
	}
	var ws []struct {
		Number int `json:"number"`
	}
	if _, err := g.get(repo, &ws, "/commits/%s/pulls?per_page=100", url.PathEscape(sha)); err != nil {
		return nil, err
	}
	out := make([]int, 0, len(ws))
	for _, w := range ws {
		if w.Number > 0 {
			out = append(out, w.Number)
		}
	}
	return out, nil
}

var fullID = regexp.MustCompile(`^(?i:[0-9a-f]{40}|[0-9a-f]{64})$`)

// GetCommit reads a commit with its files, page by page. When a later page
// fails or repeats itself, what was read comes back with FilesComplete false.
func (g *GitHub) GetCommit(repo Repo, sha string) (*RepoCommit, error) {
	if strings.TrimSpace(sha) == "" {
		return nil, unknown("GetCommit needs a non-empty sha for %s", repo.Slug())
	}
	var out *RepoCommit
	seen, ref := map[string]bool{}, sha
	for page := 1; page <= 30; page++ {
		var w ghCommitWire
		h, err := g.get(repo, &w, "/commits/%s?per_page=100&page=%d", ref, page)
		if err != nil && page > 1 {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		c := w.commit()
		if page == 1 {
			if fullID.MatchString(sha) && !strings.EqualFold(w.SHA, sha) {
				return nil, unknown("commit response does not match pinned reference")
			}
			out = &c
			out.Files, out.FilesComplete = nil, false
		} else if c.SHA != out.SHA || (c.Parents == nil) != (out.Parents == nil) || !slices.Equal(c.Parents, out.Parents) {
			return nil, unknown("commit identity changed during file pagination")
		}
		if w.Files == nil || len(w.Files) > perPage {
			return out, nil
		}
		for _, f := range w.Files {
			if f.Filename == "" || seen[f.Filename] {
				return out, nil
			}
			seen[f.Filename] = true
			out.Files = append(out.Files, f.change())
		}
		if more := hasNext(h); len(w.Files) == 0 && more {
			return out, nil
		} else if len(w.Files) < perPage && !more {
			out.FilesComplete = true
			return out, nil
		}
		if ref = out.SHA; !fullID.MatchString(ref) {
			return out, nil
		}
	}
	return out, nil
}

func (g *GitHub) CompareRefs(repo Repo, base, head string) (*RefComparison, error) {
	if strings.TrimSpace(base) == "" || strings.TrimSpace(head) == "" {
		return nil, unknown("CompareRefs needs both base and head for %s", repo.Slug())
	}
	type facts struct {
		Status string
		Ahead  int `json:"ahead_by"`
		Behind int `json:"behind_by"`
	}
	type ghCompareWire struct {
		facts
		Total   *int `json:"total_commits"`
		Commits []ghCommitWire
		Files   []ghFileWire
	}
	var out *RefComparison
	var first facts
	total, seen := 0, map[string]bool{}
	for page := 1; page <= 10; page++ {
		var w ghCompareWire
		h, err := g.get(repo, &w, "/compare/%s...%s?per_page=100&page=%d", base, head, page)
		if err != nil && page > 1 {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		if page == 1 {
			first = w.facts
			out = &RefComparison{Status: w.Status, AheadBy: w.Ahead, BehindBy: w.Behind}
			for _, f := range w.Files {
				out.Files = append(out.Files, f.change())
			}
		} else if w.Total == nil || *w.Total != total || w.facts != first {
			return nil, unknown("compare metadata changed during history pagination")
		}
		if w.Total == nil || *w.Total < 0 || w.Commits == nil || len(w.Commits) > perPage {
			return out, nil
		}
		total = *w.Total
		for _, c := range w.Commits {
			if strings.TrimSpace(c.SHA) == "" || seen[c.SHA] {
				return out, nil
			}
			seen[c.SHA] = true
			out.Commits = append(out.Commits, c.commit())
		}
		more := hasNext(h)
		if total <= 1000 && !more && len(out.Commits) == total {
			out.CommitsComplete = true
			return out, nil
		}
		if total > 1000 || len(out.Commits) > total || len(w.Commits) == 0 || !more && len(w.Commits) < perPage ||
			!fullID.MatchString(base) || !fullID.MatchString(head) {
			return out, nil
		}
	}
	return out, nil
}

func (g *GitHub) SearchOpenChanges(owner string) (*ChangeSearchResults, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, unknown("SearchOpenChanges needs a non-empty owner")
	}
	type ghSearchWire struct {
		TotalCount int  `json:"total_count"`
		Incomplete bool `json:"incomplete_results"`
		Items      []struct {
			Number    int
			Title     string
			CreatedAt string `json:"created_at"`
			Repo      string `json:"repository_url"`
		}
	}
	var w ghSearchWire
	if _, err := g.send("GET", "/search/issues?q="+url.QueryEscape("is:pr is:open user:"+owner)+"&per_page=200", nil, &w); err != nil {
		return nil, err
	}
	out := &ChangeSearchResults{Cap: 200, TruncatedAtCap: len(w.Items) >= 200}
	for _, it := range w.Items {
		_, slug, _ := strings.Cut(it.Repo, "/repos/")
		out.Results = append(out.Results, ChangeSearchResult{Repo: slug, Number: it.Number, Title: it.Title, CreatedAt: it.CreatedAt})
	}
	return out, nil
}

func (g *GitHub) ListWorkflowFiles(repo Repo, ref string) ([]string, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, unknown("ListWorkflowFiles needs a ref for %s", repo.Slug())
	}
	var ws []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if _, err := g.get(repo, &ws, "/contents/.github/workflows?ref=%s", url.QueryEscape(ref)); err != nil {
		return nil, err
	}
	var out []string
	for _, w := range ws {
		if w.Type == "file" && (strings.HasSuffix(w.Name, ".yml") || strings.HasSuffix(w.Name, ".yaml")) {
			out = append(out, w.Name)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (g *GitHub) ChangeDiff(repo Repo, number int) (string, error) {
	if _, err := g.client(); err != nil {
		return "", err
	}
	path := at(repo, "/pulls/%d", number)
	req, err := http.NewRequest("GET", g.base()+path, nil)
	if err != nil {
		return "", because(err, "cannot build diff request for %s", repo.Slug())
	}
	req.Header.Set("Authorization", "token "+g.Token)
	req.Header.Set("Accept", "application/vnd.github.v3.diff")
	resp, err := (&http.Client{Transport: g.transport(), Timeout: RequestTimeout}).Do(req)
	if err != nil {
		return "", because(err, "GET %s (diff) failed", path)
	}
	defer resp.Body.Close()
	raw, err := ReadBody(resp.Body, "GET "+path+" (diff)")
	switch {
	case OverCap(err):
		return "", err
	case resp.StatusCode/100 != 2:
		return "", &APIError{Status: resp.StatusCode, Method: "GET", Path: path}
	case err != nil:
		return "", because(err, "GET %s (diff): the response body was not read whole", path)
	}
	return string(raw), nil
}

func (g *GitHub) refExists(repo Repo, ref string) (bool, error) {
	clean, err := RefPath(ref)
	if err != nil {
		return false, err
	}
	_, err = g.get(repo, nil, "/git/ref/%s", clean)
	if NotFound(err) {
		return false, nil
	}
	return err == nil, err
}

func (g *GitHub) MatchingRefs(repo Repo, prefix string) ([]string, error) {
	clean, err := RefPath(prefix)
	if err != nil {
		return nil, err
	}
	var ws []struct {
		Ref string `json:"ref"`
	}
	if _, err := g.get(repo, &ws, "/git/matching-refs/%s", clean); NotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		if w.Ref != "" {
			out = append(out, w.Ref)
		}
	}
	return out, nil
}

func (g *GitHub) ReadMergeHold(Repo, int) (*MergeHold, error) {
	return &MergeHold{State: HoldNotApplicable}, nil
}
func (g *GitHub) OpenMergeHold(Repo, int) (string, error)       { return "", ErrHoldNotApplicable }
func (g *GitHub) SetMergeHold(Repo, int, MergeHoldUpdate) error { return ErrHoldNotApplicable }
func (g *GitHub) PushTransportHint(Repo) PushTransport {
	return pushHint("github.com", "x-access-token")
}

func pushHint(host, user string) PushTransport {
	return PushTransport{RemoteHost: host, TokenUsername: user,
		CredentialHelperHint: "supply the token via an inline credential.helper that reads the 0600 token file; never embed it in the remote URL"}
}

// Viewer names the account a token acts as.
func (g *GitHub) viewer() (Account, error) {
	var out struct {
		Data struct {
			Viewer struct {
				Login      string `json:"login"`
				DatabaseID int64  `json:"databaseId"`
			} `json:"viewer"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if _, err := g.send("POST", "/graphql", map[string]any{"query": `query{viewer{login databaseId}}`}, &out); err != nil {
		return Account{}, err
	}
	if len(out.Errors) > 0 {
		return Account{}, unknown("viewer GraphQL error: %s", kit.StripControl(out.Errors[0].Message))
	}
	login := strings.TrimSpace(out.Data.Viewer.Login)
	if login == "" {
		return Account{}, unknown("the viewer GraphQL answer named no login — an absent identity is not an identity")
	}
	return Account{Login: login, ID: out.Data.Viewer.DatabaseID}, nil
}

// WithContext gives a reader whose requests also end when ctx does.
func (g *GitHub) withContext(ctx context.Context) *GitHub {
	return &GitHub{Token: g.Token, Base: g.Base, Only: g.Only, Observer: g.Observer, ctx: ctx}
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, s)
}
