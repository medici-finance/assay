package forge

import (
	"cmp"
	"context"
	"encoding/base64"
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

	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const GitLabAPI = "https://gitlab.com"

// GitLab reaches one GitLab instance with one token.
type GitLab struct {
	Token string
	// Base replaces https://gitlab.com.
	Base string
	// Only limits shared reads to one project.
	Only string
	// Observer counts requests in the performance record.
	Observer Observer
	ctx      context.Context
	cl       *gitlab.Client
	logins   map[string]string
}

type noLimiter struct{}

func (noLimiter) Wait(context.Context) error { return nil }

// failing refuses every request, for a client that could not be built.
type failing struct{ error }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, f }

func (g *GitLab) options(rt http.RoundTripper) []gitlab.ClientOptionFunc {
	hc := &http.Client{Transport: rt, Timeout: RequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return []gitlab.ClientOptionFunc{gitlab.WithBaseURL(cmp.Or(g.Base, GitLabAPI)), gitlab.WithoutRetries(),
		gitlab.WithCustomLimiter(noLimiter{}), gitlab.WithHTTPClient(hc)}
}

const noGitLabToken = "refusing to reach the GitLab forge without an explicitly minted token — " +
	"this backend never falls back to an anonymous or ambient identity"

func (g *GitLab) transport() http.RoundTripper {
	var rt http.RoundTripper = countRequests{}
	if g.ctx != nil {
		rt = contextTransport{g.ctx, rt}
	}
	return capBodies{g.Observer.watch(rt, perfrec.RequestProvider, true)}
}

// ready refuses to act without a token, for calls that check something else before their first request.
func (g *GitLab) ready() error {
	if g.Token == "" {
		return &tokenMissing{kit.Unverifiable(noGitLabToken, nil)}
	}
	return nil
}

// api gives the client. When none can be built, every call through it fails with the reason.
func (g *GitLab) api() *gitlab.Client {
	if g.cl != nil {
		return g.cl
	}
	err := g.ready()
	if err != nil {
	} else if g.cl, err = gitlab.NewClient(g.Token, g.options(g.transport())...); err != nil {
		err = because(err, "cannot build GitLab API client")
	}
	if err != nil {
		g.cl, _ = gitlab.NewClient("", (&GitLab{}).options(failing{err})...)
	}
	return g.cl
}

// glPath is a path as messages show it.
func glPath(repo Repo, rest string, args ...any) string {
	return "/projects/" + url.PathEscape(repo.Slug()) + fmt.Sprintf(rest, args...)
}

func glReason(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "credential rejected (HTTP 401): the token is invalid, expired, or was rotated away"
	case http.StatusForbidden:
		return "permission or tier gate (HTTP 403): the token's role, or the instance's GitLab tier, does not expose this endpoint"
	case http.StatusNotFound:
		return "not visible (HTTP 404): the object does not exist, or the token cannot see it"
	case http.StatusTooManyRequests:
		return "rate limited (HTTP 429) by the instance"
	}
	return fmt.Sprintf("HTTP %d", status)
}

// fail words an error of the client library; nil stays nil.
func (g *GitLab) fail(method, path string, err error) error {
	var fe failing
	if err == nil {
		return nil
	} else if errors.As(err, &fe) {
		return fe.error
	}
	var er *gitlab.ErrorResponse
	api := &APIError{Method: method, Path: path}
	if errors.Is(err, gitlab.ErrNotFound) {
		api.Status = http.StatusNotFound
	} else if errors.As(err, &er) && er.Response != nil {
		api.Status, api.Body = er.Response.StatusCode, kit.StripControl(strings.TrimSpace(er.Message))
	} else {
		return because(err, "could-not-check: %s %s did not complete: %v", method, path, err)
	}
	return because(api, "could-not-check: %s %s — %s", method, path, glReason(api.Status))
}

// whole is fail for a call whose object is needed: a success that carried none is refused.
func whole[T any](g *GitLab, method, path string, v *T, err error) error {
	if err == nil && v == nil {
		return unknown("could-not-check: %s %s answered with no object", method, path)
	}
	return g.fail(method, path, err)
}

func noMore(r *gitlab.Response) bool { return r == nil || r.NextPage == 0 }

// glPagesMax is how many pages most lists are read for.
const glPagesMax = 25

// glPages reads a list page by page. whole is false when pages were left.
func glPages[T any](g *GitLab, max int, path string, read func(gitlab.ListOptions) ([]*T, *gitlab.Response, error)) (all []*T, whole bool, err error) {
	return glPagesAt[T](g, max, path, nil, read)
}

func glPagesAt[T any](g *GitLab, max int, path string, last **gitlab.Response,
	read func(gitlab.ListOptions) ([]*T, *gitlab.Response, error)) (all []*T, whole bool, err error) {
	for page := 1; page <= max; page++ {
		chunk, resp, err := read(gitlab.ListOptions{PerPage: perPage, Page: int64(page)})
		if err != nil {
			return nil, false, g.fail("GET", path, err)
		}
		if last != nil {
			*last = resp
		}
		all = append(all, slices.DeleteFunc(chunk, func(v *T) bool { return v == nil })...)
		if noMore(resp) {
			return all, true, nil
		}
	}
	return all, false, nil
}

func glState(s string) string {
	switch s {
	case "opened", "locked":
		return "open"
	case "merged":
		return "closed"
	}
	return s
}

func glTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func glLabels(ls gitlab.Labels) []string { return append([]string(nil), ls...) }

func glUser(u *gitlab.BasicUser) Account {
	if u == nil {
		return Account{}
	}
	return Account{Login: u.Username, ID: u.ID}
}

func glMergeable(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mergeable":
		return Mergeable
	case "broken_status", "conflict":
		return MergeableConflicting
	}
	return MergeableUnknown
}

// glUndraft takes a draft mark off a title.
func glUndraft(title string) (string, bool) {
	for _, p := range []string{"draft:", "wip:"} {
		if strings.HasPrefix(strings.ToLower(title), p) {
			return strings.TrimSpace(title[len(p):]), true
		}
	}
	return title, false
}

func glChangeID(repo Repo, iid int64) string { return fmt.Sprintf("gitlab:%s!%d", repo.Slug(), iid) }

var glIDForm = regexp.MustCompile(`(?s)^gitlab:([^/!]+)/([^!]+)!([^!#]+)(?:#note(.+))?$`)

func parseGLID(id string, note bool) (repo Repo, iid, noteID int64, ok bool) {
	m := glIDForm.FindStringSubmatch(id)
	if m == nil || note != (m[4] != "") {
		return repo, 0, 0, false
	}
	iid, err := strconv.ParseInt(m[3], 10, 64)
	if err == nil && note {
		noteID, err = strconv.ParseInt(m[4], 10, 64)
	}
	return Repo{m[1], m[2]}, iid, noteID, err == nil && iid > 0 && (!note || noteID > 0)
}

func parseChangeID(id string) (Repo, int64, error) {
	repo, iid, _, ok := parseGLID(id, false)
	if !ok {
		return Repo{}, 0, refuse("not a GitLab change id: %q (expected gitlab:<owner>/<name>!<iid>, as minted by the GitLab forge backend)", kit.StripControl(id))
	}
	return repo, iid, nil
}

func (g *GitLab) mr(repo Repo, number int64) (*gitlab.MergeRequest, error) {
	mr, _, err := g.api().MergeRequests.GetMergeRequest(repo.Slug(), number, nil)
	return mr, whole(g, "GET", glPath(repo, "/merge_requests/%d", number), mr, err)
}

func (g *GitLab) project(repo Repo) (*gitlab.Project, error) {
	p, _, err := g.api().Projects.GetProject(repo.Slug(), nil)
	return p, whole(g, "GET", glPath(repo, ""), p, err)
}

func glChange(repo Repo, mr *gitlab.BasicMergeRequest) *PullRequest {
	return &PullRequest{Number: int(mr.IID), State: glState(mr.State), Draft: mr.Draft, NodeID: glChangeID(repo, mr.IID), Title: mr.Title,
		Body: mr.Description, HeadSHA: mr.SHA, Mergeable: glMergeable(mr.DetailedMergeStatus), Labels: glLabels(mr.Labels), URL: mr.WebURL,
		HeadRef: mr.SourceBranch, BaseRef: mr.TargetBranch, Author: glUser(mr.Author)}
}

func glCross(repo Repo, mr *gitlab.BasicMergeRequest) (cross, head string) {
	switch {
	case mr.SourceProjectID == 0 || mr.TargetProjectID == 0:
		return "", ""
	case mr.SourceProjectID != mr.TargetProjectID:
		return CrossRepoFork, ""
	}
	return CrossRepoSame, repo.Slug()
}

func (g *GitLab) GetPullRequest(repo Repo, number int) (*PullRequest, error) {
	mr, err := g.mr(repo, int64(number))
	if err != nil {
		return nil, err
	}
	// "1000+" means more than could be counted.
	count, more := strings.CutSuffix(strings.TrimSpace(mr.ChangesCount), "+")
	n, err := strconv.Atoi(count)
	if err != nil {
		return nil, unknown("could-not-check: GET %s — changes_count %q is neither an exact count nor a truncated one, "+
			"so the changed-file reconciliation cannot be performed", glPath(repo, "/merge_requests/%d", number), kit.StripControl(mr.ChangesCount))
	}
	if more {
		n++
	}
	p := glChange(repo, &mr.BasicMergeRequest)
	p.ChangedFiles, p.BaseSHA, p.GitLabMergeStatus, p.UpdatedAt = n, mr.DiffRefs.BaseSha, mr.DetailedMergeStatus, glTime(mr.UpdatedAt)
	p.MergedAt, p.Merged = glTime(mr.MergedAt), strings.EqualFold(mr.State, "merged")
	p.CrossRepo, _ = glCross(repo, &mr.BasicMergeRequest)
	if p.Merged {
		p.MergeCommitSHA = cmp.Or(mr.MergeCommitSHA, mr.SquashCommitSHA)
	}
	return p, nil
}

// accountTypes asks for each user's account type once.
type accountTypes map[int64]string

func (t accountTypes) of(g *GitLab, a Account) Account {
	if a.ID == 0 {
		return a
	}
	if _, ok := t[a.ID]; !ok {
		t[a.ID] = ""
		if u, _, err := g.api().Users.GetUser(a.ID, gitlab.GetUsersOptions{}); err == nil && u != nil {
			if t[a.ID] = "User"; u.Bot {
				t[a.ID] = "Bot"
			}
		}
	}
	a.Type = t[a.ID]
	return a
}

func glIssue(is *gitlab.Issue) *Issue {
	out := &Issue{Number: int(is.IID), Title: is.Title, State: glState(is.State), URL: is.WebURL, Body: is.Description, Labels: glLabels(is.Labels),
		CreatedAt: glTime(is.CreatedAt), UpdatedAt: glTime(is.UpdatedAt), Confidential: is.Confidential}
	if a := is.Author; a != nil {
		out.Author = Account{Login: a.Username, ID: a.ID}
	}
	if c := is.ClosedBy; is.State == "closed" && c != nil {
		out.ClosedBy = Account{Login: c.Username, ID: c.ID}
	}
	return out
}

func glMRIssue(mr *gitlab.MergeRequest) *Issue {
	return &Issue{Number: int(mr.IID), Title: mr.Title, State: glState(mr.State), IsPullRequest: true, URL: mr.WebURL, Body: mr.Description,
		Labels: glLabels(mr.Labels), CreatedAt: glTime(mr.CreatedAt), Author: glUser(mr.Author)}
}

func (g *GitLab) withTypes(is *Issue, err error) (*Issue, error) {
	if err != nil {
		return nil, err
	}
	types := accountTypes{}
	is.Author, is.ClosedBy = types.of(g, is.Author), types.of(g, is.ClosedBy)
	return is, nil
}

func (g *GitLab) issue(repo Repo, number int) (*Issue, error) {
	is, _, err := g.api().Issues.GetIssue(repo.Slug(), int64(number))
	if err := whole(g, "GET", glPath(repo, "/issues/%d", number), is, err); err != nil {
		return nil, err
	}
	return glIssue(is), nil
}

func (g *GitLab) change(repo Repo, number int) (*Issue, error) {
	mr, err := g.mr(repo, int64(number))
	if err != nil {
		return nil, err
	}
	return glMRIssue(mr), nil
}

// either finds the one item a bare number names.
func (g *GitLab) either(repo Repo, number int) (*Issue, error) {
	path := glPath(repo, "/issues/%d", number)
	is, _, isErr := g.api().Issues.GetIssue(repo.Slug(), int64(number))
	if err := g.fail("GET", path, isErr); err != nil && !NotFound(err) {
		return nil, err
	}
	mr, _, err := g.api().MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
	if err := g.fail("GET", glPath(repo, "/merge_requests/%d", number), err); err != nil && !NotFound(err) {
		return nil, err
	}
	switch {
	case is != nil && mr != nil:
		return nil, unknown("could-not-check: %s carries BOTH issue #%d and merge request !%d — GitLab numbers issues and "+
			"merge requests in separate sequences, so a bare number cannot be resolved to one kind; "+
			"use the typed operation for the kind you mean", repo.Slug(), number, number)
	case is != nil:
		return glIssue(is), nil
	case mr != nil:
		return glMRIssue(mr), nil
	}
	return nil, whole(g, "GET", path, is, isErr)
}

func (g *GitLab) GetIssue(repo Repo, number int) (*Issue, error) {
	return g.withTypes(g.either(repo, number))
}

func (g *GitLab) GetIssueTyped(repo Repo, number int, kind Target) (*Issue, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	switch kind {
	case TargetIssue:
		return g.withTypes(g.issue(repo, number))
	case TargetChange:
		return g.withTypes(g.change(repo, number))
	}
	return nil, checkKind(kind, "GetIssueTyped", repo, number)
}

func (g *GitLab) OpenChangeForBranch(repo Repo, branch string) (*PullRequest, error) {
	if branch = strings.TrimSpace(branch); branch == "" {
		return nil, unknown("OpenChangeForBranch needs a non-empty source branch for %s", repo.Slug())
	}
	mrs, _, err := g.api().MergeRequests.ListProjectMergeRequests(repo.Slug(), &gitlab.ListProjectMergeRequestsOptions{State: gitlab.Ptr("opened"),
		SourceBranch: &branch, ListOptions: gitlab.ListOptions{PerPage: perPage, Page: 1}})
	if err != nil {
		return nil, g.fail("GET", glPath(repo, "/merge_requests")+"?source_branch="+url.QueryEscape(branch)+"&state=opened", err)
	}
	mrs = slices.DeleteFunc(mrs, func(m *gitlab.BasicMergeRequest) bool { return m == nil })
	switch len(mrs) {
	case 0:
		return nil, nil
	case 1:
		return glChange(repo, mrs[0]), nil
	}
	return nil, unknown(strings.Replace(oneChangePerBranch, "open changes", "open merge requests", 1), len(mrs), branch, repo.Slug())
}

func (g *GitLab) SearchIssues(repo Repo, in SearchIssuesInput) ([]IssueSearchResult, error) {
	if m, err := in.marker(); err != nil {
		return nil, err
	} else if m != nil {
		return g.searchMarkers(repo, *m)
	}
	path := glPath(repo, "/issues?search=%s", url.QueryEscape(in.Query))
	opts := &gitlab.ListProjectIssuesOptions{Search: &in.Query, ListOptions: gitlab.ListOptions{PerPage: perPage, Page: 1}}
	if in.OpenOnly {
		opts.State = gitlab.Ptr("opened")
		path += "&state=opened"
	}
	issues, _, err := g.api().Issues.ListProjectIssues(repo.Slug(), opts)
	if err != nil {
		return nil, g.fail("GET", path, err)
	}
	out := make([]IssueSearchResult, 0, len(issues))
	for _, is := range issues {
		if is != nil {
			out = append(out, IssueSearchResult{Number: int(is.IID), Title: is.Title, State: glState(is.State), Labels: glLabels(is.Labels), URL: is.WebURL})
		}
	}
	return out, nil
}

func (g *GitLab) ListLabels(repo Repo) (out []string, err error) {
	ls, _, err := glPages(g, 40, glPath(repo, "/labels"), func(o gitlab.ListOptions) ([]*gitlab.Label, *gitlab.Response, error) {
		return g.api().Labels.ListLabels(repo.Slug(), &gitlab.ListLabelsOptions{ListOptions: o})
	})
	for _, l := range ls {
		out = append(out, l.Name)
	}
	return out, err
}

func (g *GitLab) ListOpenChanges(repo Repo) (*OpenChanges, error) {
	var rows []*gitlab.BasicMergeRequest
	out := &OpenChanges{Cap: openCap}
	mrs, whole, err := glPages(g, glPagesMax, glPath(repo, "/merge_requests"), func(o gitlab.ListOptions) ([]*gitlab.BasicMergeRequest, *gitlab.Response, error) {
		got, resp, err := g.api().MergeRequests.ListProjectMergeRequests(repo.Slug(),
			&gitlab.ListProjectMergeRequestsOptions{State: gitlab.Ptr("opened"), ListOptions: o})
		for _, m := range got {
			if m != nil {
				rows = append(rows, m)
			}
		}
		if len(rows) >= openCap && resp != nil {
			out.TruncatedAtCap, resp.NextPage = true, 0
		}
		return got, resp, err
	})
	if err != nil {
		return nil, err
	}
	out.TruncatedAtCap = out.TruncatedAtCap || !whole
	mrs = mrs[:min(len(mrs), openCap)]
	out.Changes = make([]OpenChange, 0, len(mrs))
	for _, mr := range mrs {
		title, marked := glUndraft(mr.Title)
		c := OpenChange{Number: int(mr.IID), Title: title, Body: mr.Description, State: glState(mr.State), Draft: mr.Draft || marked, HeadSHA: mr.SHA,
			HeadRef: mr.SourceBranch, BaseRef: mr.TargetBranch, Labels: glLabels(mr.Labels), CreatedAt: glTime(mr.CreatedAt), Author: glUser(mr.Author),
			Rollup: []RollupNode{{Typename: RollupUnmapped}}}
		if s, ok := glPipelineStatus(g.pipelineAt(repo, mr.SHA), mr.SHA); ok {
			c.Rollup = []RollupNode{{Typename: "StatusContext", Context: s.Context, State: s.State, CreatedAt: s.CreatedAt}}
		}
		out.Changes = append(out.Changes, c)
	}
	return out, nil
}

func (g *GitLab) ReviewQueueSnapshot(repo Repo) (*ReviewQueue, error) {
	oc, err := g.ListOpenChanges(repo)
	if err != nil {
		return nil, err
	}
	out := &ReviewQueue{Changes: make([]QueuedChange, 0, len(oc.Changes)), TruncatedAtCap: oc.TruncatedAtCap, Cap: oc.Cap}
	for _, c := range oc.Changes {
		out.Changes = append(out.Changes, QueuedChange{OpenChange: c, MonitorChecksComplete: c.Rollup[0].Typename == "StatusContext"})
	}
	return out, nil
}

func (g *GitLab) ListChanges(repo Repo, states ChangeStates) (*ChangeList, error) {
	if !states.any() {
		return nil, unknown(noStates)
	}
	opts := &gitlab.ListProjectMergeRequestsOptions{State: gitlab.Ptr("all"), OrderBy: gitlab.Ptr("updated_at"), Sort: gitlab.Ptr("desc")}
	if states.HeadRef != "" {
		opts.SourceBranch = &states.HeadRef
	}
	mrs, whole, err := glPages(g, glPagesMax, glPath(repo, "/merge_requests"), func(o gitlab.ListOptions) ([]*gitlab.BasicMergeRequest, *gitlab.Response, error) {
		opts.ListOptions = o
		return g.api().MergeRequests.ListProjectMergeRequests(repo.Slug(), opts)
	})
	if err != nil {
		return nil, err
	}
	if !whole && states.HeadRef != "" {
		return nil, unknown("list-changes read of one branch could not be completed: more than %d pages of merge requests", glPagesMax)
	}
	out := &ChangeList{PageCap: glPagesMax, Incomplete: !whole}
	types := accountTypes{}
	for _, mr := range mrs {
		st := strings.ToUpper(mr.State)
		if st == "OPENED" || st == "LOCKED" {
			st = "OPEN"
		}
		if !states.Want(st) {
			continue
		}
		c := ChangeRef{Number: int(mr.IID), State: st, HeadSHA: mr.SHA, HeadRef: mr.SourceBranch, Body: mr.Description, MergedAt: glTime(mr.MergedAt),
			BaseRef: mr.TargetBranch, UpdatedAt: glTime(mr.UpdatedAt), Author: types.of(g, glUser(mr.Author))}
		c.Title, _ = glUndraft(mr.Title)
		c.CrossRepo, c.HeadRepo = glCross(repo, mr)
		out.Changes = append(out.Changes, c)
	}
	return out, nil
}

type wireIssue struct {
	IID       int
	Title     string
	Labels    []string
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
	WebURL    string     `json:"web_url"`
	Author    struct {
		ID       int64
		Username string
	}
}

func (g *GitLab) ListOpenIssues(repo Repo) ([]IssueSummary, error) {
	if err := checkScope(repo, g.Only); err != nil {
		return nil, err
	}
	out := []IssueSummary{}
	for page := 1; page <= glPagesMax; page++ {
		raw, resp, err := g.raw(repo, "/issues", fmt.Sprintf("page=%d&per_page=100&state=opened", page))
		if err != nil {
			return nil, err
		}
		var chunk []*wireIssue
		if err := typeNamed(json.Unmarshal(raw, &chunk), "[]*gitlab.wireIssue"); err != nil {
			return nil, fmt.Errorf("could-not-check: cannot parse the open-issue page %d of %s: %w", page, repo.Slug(), err)
		}
		for _, is := range chunk {
			if is == nil {
				continue
			}
			s := IssueSummary{Number: is.IID, Title: is.Title, Labels: is.Labels, CreatedAt: glTime(is.CreatedAt), UpdatedAt: glTime(is.UpdatedAt),
				URL: is.WebURL, Author: Account{Login: is.Author.Username, ID: is.Author.ID}}
			if len(s.Labels) == 0 {
				s.Labels = nil
			}
			if !attestation(s.Title, s.Author.Login) {
				out = append(out, s)
			}
		}
		if noMore(resp) {
			return out, nil
		}
	}
	return nil, truncated(tooManyIssues, repo.Slug(), glPagesMax, perPage)
}

func glSummary(is *gitlab.Issue) IssueSummary {
	return IssueSummary{Number: int(is.IID), Title: is.Title, Labels: append([]string{}, is.Labels...), CreatedAt: glTime(is.CreatedAt), URL: is.WebURL,
		State: glState(is.State), ClosedAt: glTime(is.ClosedAt), Author: glIssue(is).Author}
}

// raw reads one document below the project.
func (g *GitLab) raw(repo Repo, rest, query string) (json.RawMessage, *gitlab.Response, error) {
	path := glPath(repo, "%s", rest)
	req, err := g.api().NewRequest(http.MethodGet, path[1:], nil, nil)
	if err != nil {
		return nil, nil, because(err, "could-not-check: GET %s could not be built", path[1:])
	}
	req.URL.RawQuery = query
	var raw json.RawMessage
	resp, err := g.api().Do(req, &raw)
	if err != nil {
		return nil, nil, g.fail("GET", path, err)
	}
	if len(raw) == 0 {
		return nil, nil, unknown("could-not-check: GET %s answered with an empty body", path)
	}
	return raw, resp, nil
}

func (g *GitLab) ListIssues(repo Repo, in IssueListQuery) (*IssueList, error) {
	if err := in.check(); err != nil {
		return nil, err
	}
	state := map[string]string{"open": "opened", "closed": "closed", "all": "all"}[in.State]
	opts := &gitlab.ListProjectIssuesOptions{State: &state, OrderBy: gitlab.Ptr("created_at"), Sort: gitlab.Ptr("desc")}
	if in.Label != "" {
		opts.Labels = &gitlab.LabelOptions{in.Label}
	}
	issues, whole, err := glPages(g, glPagesMax, glPath(repo, "/issues"), func(o gitlab.ListOptions) ([]*gitlab.Issue, *gitlab.Response, error) {
		opts.ListOptions = o
		return g.api().Issues.ListProjectIssues(repo.Slug(), opts)
	})
	if err != nil {
		return nil, err
	}
	out := &IssueList{Issues: []IssueSummary{}, PageCap: glPagesMax, Incomplete: !whole}
	for _, is := range issues {
		out.Issues = append(out.Issues, glSummary(is))
	}
	return out, nil
}

func (g *GitLab) IssueStateEvents(repo Repo, number int) (*IssueStateHistory, error) {
	n := int64(number)
	events, whole, err := glPages(g, glPagesMax, glPath(repo, "/issues/%d/resource_state_events", number),
		func(o gitlab.ListOptions) ([]*gitlab.StateEvent, *gitlab.Response, error) {
			return g.api().ResourceStateEvents.ListIssueStateEvents(repo.Slug(), n, &gitlab.ListStateEventsOptions{ListOptions: o})
		})
	if err != nil {
		return nil, err
	}
	out := &IssueStateHistory{Events: []IssueStateEvent{}, ClosingChanges: []ClosingChange{}, Complete: whole}
	types := accountTypes{}
	for _, e := range events {
		if kind := string(e.State); kind == "closed" || kind == "reopened" {
			out.Events = append(out.Events, IssueStateEvent{Kind: kind, CreatedAt: glTime(e.CreatedAt), Actor: types.of(g, glUser(e.User))})
		}
	}
	mrs, whole, err := glPages(g, glPagesMax, glPath(repo, "/issues/%d/closed_by", number),
		func(o gitlab.ListOptions) ([]*gitlab.BasicMergeRequest, *gitlab.Response, error) {
			return g.api().Issues.ListMergeRequestsClosingIssue(repo.Slug(), n, &gitlab.ListMergeRequestsClosingIssueOptions{ListOptions: o})
		})
	if err != nil {
		return nil, err
	}
	out.Complete = out.Complete && whole
	projects := map[int64]string{}
	for _, mr := range mrs {
		c := ClosingChange{Number: int(mr.IID), Merged: mr.State == "merged"}
		if id := mr.ProjectID; id != 0 {
			if _, ok := projects[id]; !ok {
				projects[id] = ""
				if p, _, err := g.api().Projects.GetProject(id, nil); err == nil && p != nil {
					projects[id] = p.PathWithNamespace
				}
			}
			c.Repo = projects[id]
		}
		if c.Repo == "" || !slices.Contains([]string{"merged", "opened", "closed", "locked"}, mr.State) {
			out.Complete = false
		}
		c.Author = types.of(g, glUser(mr.Author))
		out.ClosingChanges = append(out.ClosingChanges, c)
	}
	return out, nil
}

func (g *GitLab) ListChangeCommits(repo Repo, number int) (*ChangeCommits, error) {
	cs, whole, err := glPages(g, glPagesMax, glPath(repo, "/merge_requests/%d/commits", number), func(o gitlab.ListOptions) ([]*gitlab.Commit, *gitlab.Response, error) {
		return g.api().MergeRequests.GetMergeRequestCommits(repo.Slug(), int64(number), &gitlab.GetMergeRequestCommitsOptions{ListOptions: o})
	})
	if err != nil {
		return nil, err
	}
	out := &ChangeCommits{SHAs: []string{}, Complete: whole}
	for _, c := range cs {
		out.SHAs = append(out.SHAs, c.ID)
	}
	return out, nil
}

func (g *GitLab) RepoDefaultBranch(repo Repo) (string, error) {
	p, err := g.project(repo)
	if err == nil && p.DefaultBranch == "" {
		err = unknown("could-not-check: project %s reported no default branch — refusing to assume one", repo.Slug())
	}
	if err != nil {
		return "", err
	}
	return p.DefaultBranch, nil
}

func (g *GitLab) RepoVisibility(repo Repo) (string, error) {
	p, err := g.project(repo)
	if err == nil && p.Visibility == "" {
		err = unknown("project %s has no .visibility field in the API response", repo.Slug())
	}
	if err != nil {
		return "", err
	}
	return string(p.Visibility), nil
}

const glTrustQuery = `query($path:ID!,$iid:String!){project(fullPath:$path){%s(iid:$iid){comments:notes(filter:ONLY_COMMENTS,first:100)` +
	`{pageInfo{hasNextPage} nodes{createdAt lastEditedAt author{id username bot}}} activity:notes(filter:ONLY_ACTIVITY,last:100)` +
	`{pageInfo{hasPreviousPage} nodes{body createdAt}}}}}`

var glUserID = regexp.MustCompile(`^(?:gid://gitlab/[A-Za-z]+/)?([0-9]+)$`)

func (g *GitLab) trust(repo Repo, number int, item, call string) (*TrustPayload, error) {
	type notes struct {
		Comments conn[struct {
			writing
			Author *struct {
				ID, Username string
				Bot          bool
			}
		}]
		Activity struct {
			PageInfo struct{ HasPreviousPage *bool }
			Nodes    []struct{ Body, CreatedAt string }
		}
	}
	type glGQLTrustEnvelope struct {
		Data struct {
			Project struct{ MergeRequest, Issue *notes }
		}
		Errors gqlErrors
	}
	var out glGQLTrustEnvelope
	query := fmt.Sprintf(glTrustQuery, item)
	var opts []gitlab.RequestOptionFunc
	if g.Observer.Sink != nil && cmp.Or(g.Base, GitLabAPI) == GitLabAPI {
		query = withPrice(query, "queryComplexity{score}")
		opts = append(opts, gitlab.WithContext(context.WithValue(context.Background(), priced{}, true)))
	}
	_, err := g.api().GraphQL.Do(gitlab.GraphQLQuery{Query: query,
		Variables: map[string]any{"path": repo.Slug(), "iid": strconv.Itoa(number)}}, &out, opts...)
	if err != nil {
		var gre *gitlab.GraphQLResponseError
		if errors.As(err, &gre) && gre.Err != nil {
			err = gre.Err
		}
		var bad *json.UnmarshalTypeError
		if errors.As(typeNamed(err, ""), &bad) {
			err = fmt.Errorf("failed to execute GraphQL query: %w", bad)
		}
		return nil, g.fail("POST", gitlab.GraphQLAPIEndpoint, err)
	}
	where := fmt.Sprintf("could-not-check: %s for %s#%d — the GitLab GraphQL trust query returned ", call, repo.Slug(), number)
	if len(out.Errors) > 0 {
		return nil, unknown("%serrors: %s", where, out.Errors.text())
	}
	n := cmp.Or(out.Data.Project.Issue, out.Data.Project.MergeRequest)
	if n == nil {
		return nil, because(&APIError{Status: http.StatusNotFound, Method: "POST", Path: gitlab.GraphQLAPIEndpoint},
			"%sno %s (wrong number, or the token cannot see the project)", where, item)
	}
	p, err := func() (*TrustPayload, error) {
		it := trustItem{Comments: conn[writing]{PageInfo: n.Comments.PageInfo}}
		for _, c := range n.Comments.Nodes {
			if a := c.Author; a != nil {
				m := glUserID.FindStringSubmatch(strings.TrimSpace(a.ID))
				if m == nil {
					m = []string{"", strings.TrimSpace(a.ID)}
				}
				id, _ := strconv.ParseInt(m[1], 10, 64)
				if id <= 0 {
					return nil, fmt.Errorf("GitLab actor id %q is not a global user id", m[1])
				}
				c.writing.Author = &actor{Login: a.Username, DatabaseID: id, Typename: "GitLabUser"}
				if a.Bot {
					c.writing.Author.Typename = "GitLabBot"
				}
			}
			it.Comments.Nodes = append(it.Comments.Nodes, c.writing)
		}
		// The body's last edit is the newest "changed the description" note.
		var latest time.Time
		older := n.Activity.PageInfo.HasPreviousPage
		known := n.Activity.Nodes != nil && older != nil
		for _, a := range n.Activity.Nodes {
			known = known && a.Body != "" && a.CreatedAt != ""
			if strings.TrimSpace(strings.ToLower(a.Body)) != "changed the description" {
				continue
			}
			t, err := parseTime(a.CreatedAt)
			if err != nil {
				return nil, fmt.Errorf("bad description-change createdAt: %w", err)
			}
			if t.After(latest) {
				latest = t
			}
		}
		p, err := it.payload()
		if err != nil {
			return nil, err
		}
		p.BodyEdited, p.BodyHistoryKnown = latest, known
		p.Complete = p.Complete && (!latest.IsZero() || older == nil || !*older)
		return p, nil
	}()
	if err != nil {
		return nil, because(err, "cannot read trust events for %s#%d", repo.Slug(), number)
	}
	return p, nil
}

func (g *GitLab) PRTrustEvents(repo Repo, number int) (*TrustPayload, error) {
	return g.trust(repo, number, "mergeRequest", "PRTrustEvents")
}

func (g *GitLab) IssueTrustEvents(repo Repo, number int) (*TrustPayload, error) {
	return g.trust(repo, number, "issue", "IssueTrustEvents")
}

func (g *GitLab) IssueContentEvents(repo Repo, number int) (*TrustPayload, error) {
	notes, _, err := g.notes(repo, number, TargetIssue)
	if err != nil {
		return nil, err
	}
	out := &TrustPayload{Events: make([]ContentEvent, 0, len(notes)), Complete: true}
	for _, n := range notes {
		at, _ := parseTime(n.CreatedAt)
		out.Events = append(out.Events, ContentEvent{Author: n.Author.Login, AuthorID: n.Author.ID, CreatedAt: at})
	}
	return out, nil
}

func (g *GitLab) ReviewsAtHead(repo Repo, number int) ([]Review, error) {
	api, n, slug := g.api(), int64(number), repo.Slug()
	mr, err := g.mr(repo, n)
	if err != nil {
		return nil, err
	}
	versions, _, err := api.MergeRequests.GetMergeRequestDiffVersions(slug, n, &gitlab.GetMergeRequestDiffVersionsOptions{ListOptions: gitlab.ListOptions{PerPage: 1}})
	if err != nil {
		return nil, g.fail("GET", glPath(repo, "/merge_requests/%d/versions", number), err)
	}
	var arrived *time.Time
	if len(versions) > 0 && versions[0].HeadCommitSHA == mr.SHA {
		arrived = versions[0].CreatedAt
	}
	pinned := false
	if cfg, _, err := api.Projects.GetApprovalConfiguration(slug); err == nil {
		pinned = cfg != nil && cfg.ResetApprovalsOnPush
	} else if err := g.fail("GET", glPath(repo, "/approvals"), err); !NotFound(err) && !Forbidden(err) {
		return nil, err
	}
	approvals, _, err := api.MergeRequests.GetMergeRequestApprovals(slug, n)
	if err := whole(g, "GET", glPath(repo, "/merge_requests/%d/approvals", number), approvals, err); err != nil {
		return nil, err
	}
	notes, _, err := glPages(g, glPagesMax, glPath(repo, "/merge_requests/%d/notes", number), func(o gitlab.ListOptions) ([]*gitlab.Note, *gitlab.Response, error) {
		return api.Notes.ListMergeRequestNotes(slug, n, &gitlab.ListMergeRequestNotesOptions{ListOptions: o, OrderBy: gitlab.Ptr("created_at"), Sort: gitlab.Ptr("desc")})
	})
	if err != nil {
		return nil, err
	}
	approvedAt := map[int64]*time.Time{}
	for _, nt := range notes {
		if nt.System && strings.TrimSpace(strings.ToLower(nt.Body)) == "approved this merge request" {
			if prev, ok := approvedAt[nt.Author.ID]; !ok || nt.CreatedAt != nil && (prev == nil || nt.CreatedAt.After(*prev)) {
				approvedAt[nt.Author.ID] = nt.CreatedAt
			}
		}
	}
	var out []Review
	for _, a := range approvals.ApprovedBy {
		if a == nil || a.User == nil {
			continue
		}
		r := Review{ID: a.User.ID, accountIDOnly: true, Author: glUser(a.User), State: "APPROVED", SubmittedAt: glTime(approvedAt[a.User.ID])}
		if pinned {
			r.CommitID = mr.SHA
		}
		out = append(out, r)
	}
	for _, nt := range notes {
		if nt.System {
			continue
		}
		r := Review{ID: nt.ID, Author: Account{Login: nt.Author.Username, ID: nt.Author.ID}, State: cmp.Or(NoteState(nt.Body), "COMMENTED"), Body: nt.Body,
			SubmittedAt: glTime(nt.CreatedAt)}
		if mr.WebURL != "" && nt.ID > 0 {
			r.URL = fmt.Sprintf("%s#note_%d", mr.WebURL, nt.ID)
		}
		if arrived != nil && nt.CreatedAt != nil && !nt.CreatedAt.Before(*arrived) {
			r.CommitID = mr.SHA
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Review) int { return strings.Compare(a.SubmittedAt, b.SubmittedAt) })
	return out, nil
}

// SubmissionID is the review's own number; an approval on GitLab has none.
func (r Review) SubmissionID() int64 {
	if r.accountIDOnly {
		return 0
	}
	return r.ID
}

func (g *GitLab) ListChangedFiles(repo Repo, number int) (out []ChangedFile, err error) {
	ds, _, err := glPages(g, 40, glPath(repo, "/merge_requests/%d/diffs", number), func(o gitlab.ListOptions) ([]*gitlab.MergeRequestDiff, *gitlab.Response, error) {
		return g.api().MergeRequests.ListMergeRequestDiffs(repo.Slug(), int64(number), &gitlab.ListMergeRequestDiffsOptions{ListOptions: o})
	})
	for _, d := range ds {
		f := ChangedFile{Filename: d.NewPath, Status: "modified", Patch: d.Diff}
		switch {
		case d.RenamedFile:
			f.Status, f.PreviousFilename = "renamed", d.OldPath
		case d.NewFile:
			f.Status = "added"
		case d.DeletedFile:
			f.Status = "removed"
		}
		if d.DeletedFile {
			f.Filename = d.OldPath
		}
		if f.PatchAbsent = d.TooLarge || d.Collapsed; f.PatchAbsent {
			f.Patch = ""
		}
		out = append(out, f)
	}
	return out, err
}

const (
	// PipelineContext is the check name a whole GitLab pipeline reports as.
	PipelineContext = "pipeline"
	// RollupUnmapped marks a change whose head has no known pipeline.
	RollupUnmapped = "GitLabRollupUnmapped"
)

func (g *GitLab) pipelineAt(repo Repo, sha string) *gitlab.PipelineInfo {
	if strings.TrimSpace(sha) == "" {
		return nil
	}
	ps, _, err := g.api().Pipelines.ListProjectPipelines(repo.Slug(), &gitlab.ListProjectPipelinesOptions{SHA: &sha, ListOptions: gitlab.ListOptions{PerPage: 1}})
	if err != nil || len(ps) == 0 {
		return nil
	}
	return ps[0]
}

func glPipelineStatus(p *gitlab.PipelineInfo, sha string) (StatusContext, bool) {
	if p == nil || p.SHA != "" && sha != "" && !strings.EqualFold(strings.TrimSpace(p.SHA), strings.TrimSpace(sha)) {
		return StatusContext{}, false
	}
	return StatusContext{State: glBuildState(p.Status), Context: PipelineContext, CreatedAt: glTime(p.CreatedAt), URL: p.WebURL, RunID: idText(p.ID)}, true
}

func glBuildState(s string) string {
	switch s {
	case "":
		return ""
	case "success", "skipped":
		return "success"
	case "failed", "canceled", "canceling":
		return "failure"
	case "created", "waiting_for_resource", "preparing", "pending", "running", "scheduled", "manual":
		return "pending"
	}
	return "error"
}

func glJobStatus(s string, mayFail bool) (status, conclusion string) {
	switch s {
	case "created", "pending", "waiting_for_resource", "preparing", "scheduled", "manual":
		return "queued", ""
	case "running":
		return "in_progress", ""
	case "success", "skipped":
		return "completed", s
	case "failed", "canceled", "canceling":
		if mayFail {
			break
		}
		if s == "failed" {
			return "completed", "failure"
		}
		return "completed", "cancelled"
	}
	return "completed", "neutral"
}

func glTotal(resp *gitlab.Response, read int) int {
	if resp != nil && resp.TotalItems > 0 {
		return int(resp.TotalItems)
	}
	return read
}

func (g *GitLab) ChecksAtHead(repo Repo, sha string) (*ChecksAtHead, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	commit, _, err := g.api().Commits.GetCommit(repo.Slug(), sha, nil)
	if err := whole(g, "GET", glPath(repo, "/repository/commits/%s", sha), commit, err); err != nil {
		return nil, err
	}
	out := &ChecksAtHead{}
	if commit.Status != nil {
		out.CombinedState = glBuildState(string(*commit.Status))
	}
	var last *gitlab.Response
	statuses, _, err := glPagesAt(g, glPagesMax, glPath(repo, "/repository/commits/%s/statuses", sha), &last,
		func(o gitlab.ListOptions) ([]*gitlab.CommitStatus, *gitlab.Response, error) {
			return g.api().Commits.GetCommitStatuses(repo.Slug(), sha, &gitlab.GetCommitStatusesOptions{ListOptions: o})
		})
	if err != nil {
		return nil, err
	}
	for _, s := range statuses {
		out.Statuses = append(out.Statuses, StatusContext{State: glBuildState(s.Status), Context: s.Name, CreatedAt: glTime(s.CreatedAt), URL: s.TargetURL,
			RunID: idText(s.PipelineID)})
	}
	out.StatusTotalCount = glTotal(last, len(out.Statuses))
	pipe := commit.LastPipeline
	sum, ok := glPipelineStatus(pipe, sha)
	if !ok {
		pipe = g.pipelineAt(repo, sha)
		if sum, ok = glPipelineStatus(pipe, sha); !ok {
			return out, nil
		}
	}
	out.Statuses = append(out.Statuses, sum)
	out.StatusTotalCount++
	jobs, _, err := glPagesAt(g, glPagesMax, glPath(repo, "/pipelines/%d/jobs", pipe.ID), &last, func(o gitlab.ListOptions) ([]*gitlab.Job, *gitlab.Response, error) {
		return g.api().Jobs.ListPipelineJobs(repo.Slug(), pipe.ID, &gitlab.ListJobsOptions{ListOptions: o})
	})
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		r := CheckRun{ID: idText(j.ID), JobID: idText(j.ID), RunID: idText(pipe.ID), URL: j.WebURL, Name: j.Name, StartedAt: glTime(j.StartedAt),
			CompletedAt: glTime(j.FinishedAt)}
		r.Status, r.Conclusion = glJobStatus(j.Status, j.AllowFailure)
		out.CheckRuns = append(out.CheckRuns, r)
	}
	out.CheckRunsTotalCount = glTotal(last, len(out.CheckRuns))
	return out, nil
}

func (g *GitLab) RequiredStatusChecks(repo Repo, branch string) ([]string, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(branch) == "" {
		return nil, unknown("cannot read the required status checks without a branch name — undetermined is could-not-check")
	}
	p, err := g.project(repo)
	if err != nil || !p.OnlyAllowMergeIfPipelineSucceeds {
		return nil, err
	}
	return []string{PipelineContext}, nil
}

func (g *GitLab) CheckSuitesAtHead(Repo, string) (*CheckSuitesAtHead, error) {
	return &CheckSuitesAtHead{}, nil
}

func (g *GitLab) commits(repo Repo, limit int, ref, file *string) ([]RepoCommit, error) {
	cs, _, err := g.api().Commits.ListCommits(repo.Slug(),
		&gitlab.ListCommitsOptions{ListOptions: gitlab.ListOptions{PerPage: int64(limit), Page: 1}, RefName: ref, Path: file})
	if err != nil {
		return nil, g.fail("GET", glPath(repo, "/repository/commits"), err)
	}
	out := make([]RepoCommit, 0, len(cs))
	for _, c := range cs {
		if c != nil {
			out = append(out, RepoCommit{SHA: c.ID, CommittedDate: glTime(c.CommittedDate)})
		}
	}
	return out, nil
}

func (g *GitLab) ListRecentCommits(repo Repo, limit int) ([]RepoCommit, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, unknown("ListRecentCommits needs a positive limit")
	}
	out, err := g.commits(repo, limit, nil, nil)
	if NotFound(err) {
		return nil, fmt.Errorf("GitLab project %s has no commits (empty repository, HTTP 404): %w", repo.Slug(), ErrEmptyRepo)
	}
	return out, err
}

func (g *GitLab) ListFileCommits(repo Repo, ref, file string, limit int) ([]RepoCommit, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	if err := checkFileCommits(repo, ref, file, limit); err != nil {
		return nil, err
	}
	return g.commits(repo, limit, &ref, &file)
}

func (g *GitLab) GetCommit(repo Repo, sha string) (*RepoCommit, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(sha) == "" {
		return nil, unknown("GetCommit needs a non-empty sha for %s", repo.Slug())
	}
	c, _, err := g.api().Commits.GetCommit(repo.Slug(), sha, nil)
	if err := whole(g, "GET", glPath(repo, "/repository/commits/%s", sha), c, err); err != nil {
		return nil, err
	}
	return &RepoCommit{SHA: c.ID, CommittedDate: glTime(c.CommittedDate), AuthorLogin: g.loginFor(c.AuthorEmail), CommitterLogin: g.loginFor(c.CommitterEmail)}, nil
}

func (g *GitLab) ListCommitChanges(repo Repo, sha string) ([]int, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(sha) == "" {
		return nil, unknown("ListCommitChanges needs a non-empty sha for %s", repo.Slug())
	}
	mrs, _, err := g.api().Commits.ListMergeRequestsByCommit(repo.Slug(), sha)
	if err != nil {
		return nil, g.fail("GET", glPath(repo, "/repository/commits/%s/merge_requests", sha), err)
	}
	out := make([]int, 0, len(mrs))
	for _, mr := range mrs {
		if mr != nil && mr.IID > 0 {
			out = append(out, int(mr.IID))
		}
	}
	return out, nil
}

// loginFor finds the one account that owns an email; no single answer is none.
func (g *GitLab) loginFor(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if login, ok := g.logins[email]; ok || email == "" {
		return login
	}
	if g.logins == nil {
		g.logins = map[string]string{}
	}
	g.logins[email] = g.findLogin(email)
	return g.logins[email]
}

func (g *GitLab) findLogin(email string) (match string) {
	users, _, err := g.api().Users.ListUsers(&gitlab.ListUsersOptions{ListOptions: gitlab.ListOptions{PerPage: 20, Page: 1}, Search: &email})
	if err != nil {
		return ""
	}
	for _, u := range users {
		if u == nil {
			continue
		}
		name := u.Username
		if u.PublicEmail == "" && u.Email == "" {
			if u, _, err = g.api().Users.GetUser(u.ID, gitlab.GetUsersOptions{}); err != nil || u == nil {
				return ""
			}
		}
		if !strings.EqualFold(u.PublicEmail, email) && !strings.EqualFold(u.Email, email) {
			continue
		}
		if match != "" && !strings.EqualFold(match, name) {
			return ""
		}
		match = name
	}
	return match
}

// descendantDiff lists what changed between a commit and one built on it.
func (g *GitLab) descendantDiff(repo Repo, from, to string) ([]ChangedFile, error) {
	if !commitID.MatchString(from) || !commitID.MatchString(to) {
		return nil, unknown("could-not-check: the descendant read on %s needs two full commit ids (%q, %q)", repo.Slug(), from, to)
	}
	if from == to {
		return nil, nil
	}
	base, _, err := g.api().Repositories.MergeBase(repo.Slug(), &gitlab.MergeBaseOptions{Ref: &[]string{from, to}})
	if err != nil {
		return nil, g.fail("GET", glPath(repo, "/repository/merge_base"), err)
	}
	if base == nil {
		base = &gitlab.Commit{}
	}
	if strings.ToLower(strings.TrimSpace(base.ID)) != from {
		return nil, unknown("could-not-check: %s is not an ancestor of %s on %s (merge base %q)", from, to, repo.Slug(), base.ID)
	}
	diff, _, err := g.api().Repositories.Compare(repo.Slug(), &gitlab.CompareOptions{From: &from, To: &to, Straight: gitlab.Ptr(true)})
	if err != nil {
		return nil, g.fail("GET", glPath(repo, "/repository/compare"), err)
	}
	what := fmt.Sprintf("could-not-check: GitLab's compare of %s...%s on %s ", from, to, repo.Slug())
	if diff == nil || diff.CompareTimeout {
		return nil, unknown("%sexceeded its limits (compare_timeout), so its file list may be incomplete", what)
	}
	out := make([]ChangedFile, 0, len(diff.Diffs))
	for _, d := range diff.Diffs {
		if d == nil || strings.TrimSpace(d.NewPath) == "" || strings.TrimSpace(d.OldPath) == "" {
			return nil, unknown("%sserved a file entry with no path", what)
		}
		f := ChangedFile{Filename: d.NewPath, Status: "modified"}
		switch {
		case d.DeletedFile:
			f.Status = "removed"
		case d.RenamedFile || !d.NewFile && d.OldPath != d.NewPath:
			f.Status, f.PreviousFilename = "renamed", d.OldPath
		case d.NewFile:
			f.Status = "added"
		}
		out = append(out, f)
	}
	return out, nil
}

func (g *GitLab) MergeRequirements(Repo, int) (*MergeRequirements, error) {
	return nil, unknown("the GitLab backend serves no viewer-independent merge-requirement read")
}

func (g *GitLab) CompareRefs(repo Repo, base, head string) (*RefComparison, error) {
	return nil, unknown("could-not-check: the GitLab backend does not serve CompareRefs for %s (%s...%s) — GitLab's compare "+
		"endpoint reports neither the divergence STATUS word (GitHub's identical/ahead/behind/diverged) nor a "+
		"behind_by count, the two facts the benign-merge and close-candidate consumers key on; behind_by needs "+
		"a separate inverted compare and the status vocabulary has no GitLab analog. It is deferred to the "+
		"forge-gitlab compare brief, never approximated.", repo.Slug(), base, head)
}

func (g *GitLab) SearchOpenChanges(owner string) (*ChangeSearchResults, error) {
	return nil, unknown("could-not-check: the GitLab backend does not serve SearchOpenChanges for owner %q — GitHub's "+
		"owner-wide PR search has no 1:1 GitLab analog (GitLab search is group/project-scoped and paginated "+
		"differently). It is deferred to the forge-gitlab search brief, never approximated (an under- or "+
		"over-reported scope reconciliation is worse than a stated could-not-check).", owner)
}

func (g *GitLab) ListWorkflowFiles(repo Repo, ref string) ([]string, error) {
	return nil, unknown("could-not-check: the GitLab backend does not serve ListWorkflowFiles for %s@%s — the workflow-directory "+
		"listing is GitHub-Actions-specific (`.github/workflows/*.yml`); GitLab CI config is a single "+
		"`.gitlab-ci.yml`, not a per-workflow-file directory, so there is no 1:1 listing. It is deferred to "+
		"the forge-gitlab CI brief, never approximated.", repo.Slug(), ref)
}

func (g *GitLab) ChangeDiff(repo Repo, number int) (string, error) {
	return "", unknown("could-not-check: the GitLab backend does not serve ChangeDiff for %s!%d — the raw unified-diff document "+
		"(`gh pr diff`) has no 1:1 GitLab form; GitLab serves a change's diff as a structured per-file list "+
		"(ListChangedFiles), not a single raw-text document. It is deferred to the forge-gitlab diff brief, "+
		"never assembled here.", repo.Slug(), number)
}

func (g *GitLab) MatchingRefs(_ Repo, prefix string) ([]string, error) {
	return nil, unknown("could-not-check: GitLab exposes no general ref-listing endpoint, so MatchingRefs cannot enumerate refs "+
		"under %q — only branches and tags list (the Branches/Tags APIs), not the refs/dispatch/* claim namespace; a "+
		"prefix listing there has no CE equivalent and is NOT reported empty", prefix)
}

func (g *GitLab) RepoHardeningRead(repo Repo, kind string) (json.RawMessage, error) {
	rest, list, err := hardeningRead(KindGitLab, kind)
	if err != nil {
		return nil, err
	}
	if !list {
		raw, _, err := g.raw(repo, rest, "")
		note := map[string]string{
			"push-rules": "push rules are a Premium feature — on Community Edition the route does not exist; record the row as `not available — Premium`",
			"approvals": "the approval-configuration route answers 404 on some self-managed " +
				"Community Edition instances (enforcement of these settings is Premium)",
		}[kind]
		if note != "" && (NotFound(err) || Forbidden(err)) {
			var api *APIError
			errors.As(err, &api)
			return nil, because(api, "could-not-check: GET %s — %s — %s", glPath(repo, "%s", rest), glReason(api.Status), note)
		}
		return raw, err
	}
	all := []json.RawMessage{}
	for page := 1; page <= 10; page++ {
		raw, resp, err := g.raw(repo, rest, fmt.Sprintf("page=%d&per_page=100", page))
		if err != nil {
			return nil, err
		}
		var chunk []json.RawMessage
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return nil, because(err, "could-not-check: GET %s answered with a document that is not a list", glPath(repo, "%s", rest))
		}
		if all = append(all, chunk...); noMore(resp) {
			return json.Marshal(all)
		}
	}
	return nil, unknown("could-not-check: %s still reports more %s entries after %d pages of %d — refusing to hand back a "+
		"PARTIAL list, because a checklist row reads a named entry's absence from it as unprotected", repo.Slug(), kind, 10, perPage)
}

// labelEvents reads who put labels on and took them off. On GitLab a deleted
// label leaves an event without a name.
func (g *GitLab) labelEvents(repo Repo, number int, kind string, unnamed bool) (out []LabelEvent, whole bool, err error) {
	es, whole, err := glPages(g, glPagesMax, glPath(repo, "/%s/%d/resource_label_events", kind, number),
		func(o gitlab.ListOptions) ([]*gitlab.LabelEvent, *gitlab.Response, error) {
			opt := &gitlab.ListLabelEventsOptions{ListOptions: o}
			if kind == "issues" {
				return g.api().ResourceLabelEvents.ListIssueLabelEvents(repo.Slug(), int64(number), opt)
			}
			return g.api().ResourceLabelEvents.ListMergeRequestsLabelEvents(repo.Slug(), int64(number), opt)
		})
	for _, e := range es {
		if (e.Action == "add" || e.Action == "remove") && (unnamed || strings.TrimSpace(e.Label.Name) != "") {
			out = append(out, LabelEvent{Name: e.Label.Name, AppliedBy: e.User.Username, AppliedByID: e.User.ID, CreatedAt: glTime(e.CreatedAt),
				Removed: e.Action == "remove"})
		}
	}
	if err == nil && !whole && !unnamed {
		return nil, false, errors.New("label timeline exceeded page bound")
	}
	return out, whole, err
}

func (g *GitLab) ListLabelEvents(repo Repo, number int) ([]LabelEvent, error) {
	out, _, err := g.labelEvents(repo, number, "merge_requests", false)
	return out, err
}

func (g *GitLab) ListIssueLabelEvents(repo Repo, number int) ([]LabelEvent, error) {
	out, _, err := g.labelEvents(repo, number, "issues", false)
	return out, err
}

func (g *GitLab) IssueLabelHistory(repo Repo, number int) (*LabelHistory, error) {
	out, whole, err := g.labelEvents(repo, number, "issues", true)
	if err != nil {
		return nil, err
	}
	return &LabelHistory{Events: out, Complete: whole}, nil
}

func glKind(kind Target) string {
	if kind == TargetIssue {
		return "issues"
	}
	return "merge_requests"
}

func (g *GitLab) notes(repo Repo, number int, kind Target) (out []Comment, whole bool, err error) {
	ns, whole, err := glPages(g, glPagesMax, glPath(repo, "/%s/%d/notes", glKind(kind), number), func(o gitlab.ListOptions) ([]*gitlab.Note, *gitlab.Response, error) {
		by, asc := gitlab.Ptr("created_at"), gitlab.Ptr("asc")
		if kind == TargetIssue {
			return g.api().Notes.ListIssueNotes(repo.Slug(), int64(number), &gitlab.ListIssueNotesOptions{ListOptions: o, OrderBy: by, Sort: asc})
		}
		return g.api().Notes.ListMergeRequestNotes(repo.Slug(), int64(number), &gitlab.ListMergeRequestNotesOptions{ListOptions: o, OrderBy: by, Sort: asc})
	})
	for _, n := range ns {
		if n.System {
			continue
		}
		c := Comment{DatabaseID: n.ID, Author: Account{Login: n.Author.Username, ID: n.Author.ID}, Body: n.Body, CreatedAt: glTime(n.CreatedAt),
			UpdatedAt: glTime(n.UpdatedAt), Internal: n.Internal}
		if kind == TargetChange {
			c.ID = glNoteID(repo, number, n.ID)
		}
		out = append(out, c)
	}
	return out, whole, err
}

func glNoteID(repo Repo, number int, note int64) string {
	return fmt.Sprintf("%s#note%d", glChangeID(repo, int64(number)), note)
}

func (g *GitLab) ListComments(repo Repo, number int) ([]Comment, error) {
	out, _, err := g.notes(repo, number, TargetChange)
	return out, err
}

func (g *GitLab) ListCommentsTyped(repo Repo, number int, kind Target) ([]Comment, error) {
	if err := checkKind(kind, "ListCommentsTyped", repo, number); err != nil {
		return nil, err
	}
	out, whole, err := g.notes(repo, number, kind)
	if err == nil && !whole {
		return nil, unknown("could-not-check: %s %s %d still reports more notes after %d pages of %d — refusing to report a "+
			"partial thread as the whole thread (its newest notes are the unread ones)", repo.Slug(), glKind(kind), number, glPagesMax, perPage)
	}
	return out, err
}

func (g *GitLab) ReadFile(repo Repo, in ReadFileInput) (*FileContent, error) {
	f, _, err := g.api().RepositoryFiles.GetFile(repo.Slug(), in.File, &gitlab.GetFileOptions{Ref: &in.Ref})
	if err := whole(g, "GET", glPath(repo, "/repository/files/%s", url.PathEscape(in.File)), f, err); err != nil {
		return nil, err
	}
	content, err := base64.StdEncoding.DecodeString(f.Content)
	if err != nil {
		return nil, because(err, "cannot decode base64 content for %s", in.File)
	}
	out := &FileContent{Content: content, SHA: cmp.Or(f.LastCommitID, f.BlobID), Exists: true}
	switch {
	case f.FilePath == "" || f.BlobID == "":
	case strings.Trim(f.FilePath, "/") != strings.Trim(in.File, "/") || f.Encoding != "base64" || !isBlob(f.BlobID, content):
		out.Kind = FileUnproven
	default:
		out.Kind = g.entryKind(repo, in, f)
	}
	return out, nil
}

// entryKind looks the file up in its directory, which alone gives its mode.
func (g *GitLab) entryKind(repo Repo, in ReadFileInput, f *gitlab.File) string {
	file := strings.Trim(in.File, "/")
	opt := &gitlab.ListTreeOptions{}
	if i := strings.LastIndex(file, "/"); i >= 0 {
		opt.Path = gitlab.Ptr(file[:i])
	}
	if in.Ref != "" {
		opt.Ref = &in.Ref
	}
	for page := int64(1); page <= 40; page++ {
		opt.ListOptions = gitlab.ListOptions{PerPage: perPage, Page: page}
		nodes, resp, err := g.api().Repositories.ListTree(repo.Slug(), opt)
		if err != nil {
			break
		}
		for _, n := range nodes {
			if n == nil || strings.Trim(n.Path, "/") != file {
				continue
			}
			kind := map[string]string{"100644": FileRegular, "100755": FileRegular, "120000": FileSymlink, "160000": FileSubmodule}[n.Mode]
			if kind == "" || !strings.EqualFold(n.ID, f.BlobID) || kind == FileRegular && f.ExecuteFilemode != (n.Mode == "100755") {
				return FileUnproven
			}
			return kind
		}
		if noMore(resp) {
			break
		}
	}
	return FileUnproven
}

func (g *GitLab) PushTransportHint(Repo) PushTransport {
	host := "gitlab.com"
	if u, err := url.Parse(g.Base); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	return pushHint(host, "oauth2")
}

func (g *GitLab) RunStatus(repo Repo, run RunRef) (*RunState, error) {
	id, err := RunID(run)
	if err != nil {
		return nil, err
	}
	p, _, err := g.api().Pipelines.GetPipeline(repo.Slug(), id)
	if err := whole(g, "GET", glPath(repo, "/pipelines/%d", id), p, err); err != nil {
		return nil, err
	}
	st, ok := map[string]RunState{"created": {Status: RunQueued}, "waiting_for_resource": {Status: RunQueued}, "preparing": {Status: RunQueued},
		"pending": {Status: RunQueued}, "scheduled": {Status: RunQueued}, "running": {Status: RunInProgress}, "canceling": {Status: RunInProgress},
		"manual": {Status: RunWaiting}, "success": {Status: RunCompleted, Conclusion: "success"}, "failed": {Status: RunCompleted, Conclusion: "failure"},
		"canceled": {Status: RunCompleted, Conclusion: "cancelled"}, "skipped": {Status: RunCompleted, Conclusion: "skipped"}}[p.Status]
	if !ok {
		return nil, unknown("could-not-check: pipeline %d on %s reports status %q, which this "+
			"mapping does not know — not rounded to a known state", id, repo.Slug(), kit.StripControl(p.Status))
	}
	st.URL = p.WebURL
	return &st, nil
}

func (g *GitLab) jobs(repo Repo, id int64) (all []*gitlab.Job, err error) {
	for page := int64(1); page <= maxLogPages; page++ {
		chunk, resp, err := g.api().Jobs.ListPipelineJobs(repo.Slug(), id, &gitlab.ListJobsOptions{ListOptions: gitlab.ListOptions{PerPage: perPage, Page: page}})
		if err != nil {
			return nil, g.fail("GET", glPath(repo, "/pipelines/%d/jobs", id), err)
		}
		all = append(all, slices.DeleteFunc(chunk, func(j *gitlab.Job) bool { return j == nil })...)
		if len(all) > logMaxParts {
			return nil, unknown("could-not-check: pipeline %d on %s has more than %d jobs — refusing to act on a silently shortened job list",
				id, repo.Slug(), logMaxParts)
		}
		if noMore(resp) {
			return all, nil
		}
	}
	return nil, unknown("could-not-check: pipeline %d on %s has more job pages than this read will walk — refusing a silently shortened job list", id, repo.Slug())
}

func (g *GitLab) RunLog(repo Repo, run RunRef) ([]RunLogPart, error) {
	id, err := RunID(run)
	if err != nil {
		return nil, err
	}
	jobs, err := g.jobs(repo, id)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, unknown("could-not-check: pipeline %d on %s has no jobs, so there is no log to read", id, repo.Slug())
	}
	parts, kept := make([]RunLogPart, 0, len(jobs)), 0
	for _, j := range jobs {
		path := glPath(repo, "/jobs/%d/trace", j.ID)
		req, err := g.api().NewRequest(http.MethodGet, path[1:], nil,
			[]gitlab.RequestOptionFunc{gitlab.WithContext(context.WithValue(context.Background(), bodyLimit{}, int64(logMaxBytes+1)))})
		if err != nil {
			return nil, because(err, "could-not-check: GET %s could not be built", path)
		}
		sink := &logTail{keep: logPartKeep}
		if _, err = g.api().Do(req, io.Writer(sink)); errors.Is(err, errLogTooLong) {
			return nil, unknown("could-not-check: the trace of job %q (%d) in pipeline %d on %s exceeds %d bytes — "+
				"refusing to present a slice of it as its tail", kit.StripControl(j.Name), j.ID, id, repo.Slug(), logMaxBytes)
		} else if err != nil {
			return nil, g.fail("GET", path, err)
		}
		text, cut := sink.tail()
		if kept += len(text); kept > logMaxBytes {
			return nil, unknown("could-not-check: pipeline %d on %s keeps more than %d bytes of log across its jobs — "+
				"refusing to return a silently shortened run", id, repo.Slug(), logMaxBytes)
		}
		parts = append(parts, RunLogPart{Name: j.Name, Text: text, Truncated: cut})
	}
	return parts, nil
}
