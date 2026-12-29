package main

// merge.go: `deskinbox merge`, the one list from which the driver merges.
//
// It shows the open pull requests that the review desk released and that nothing holds, he says which
// ones, and they are merged one after another. The others are counted by what they wait for, with their
// numbers. It runs under his own login, never a desk's: a desk session, an App token and any login
// other than the roster's blessing authority are refused.
//
// Whatever could not be read counts as not ready. GitHub lets an administrator's merge through where a
// branch rule would stop it, so mergeReady demands GitHub's own CLEAN right before each merge, and the
// merge itself names the commit that was judged. Nothing here approves, dismisses, marks ready, deletes
// a branch or lifts a rule.

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/medici-finance/assay/deskcore/riskpath"
	standing "github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
	"github.com/medici-finance/assay/tools/desk/internal/reviewflow"
)

const (
	mergeBatch    = 12   // pull requests in one question to GitHub
	mergeParallel = 6    // questions at a time
	mergeLarge    = 1000 // changed lines from which a pull request is marked
	mergeTries    = 20   // times GitHub is asked again whether one still merges cleanly
	mergeOrders   = "docs/orders"
)

// merger is one run: who asks, and how it talks to the person.
type merger struct {
	token    string
	in       *bufio.Reader
	out      io.Writer
	terminal bool
	width    int // columns of the terminal
	pause    func(time.Duration)
	held     *orders.List // the driver's standing orders
	heldAt   string       // the last change of each folder of orders that held was read at
}

type mergeActor struct {
	Login, Typename string
	DatabaseID      int64
}

func (a *mergeActor) login() string {
	if a == nil {
		return ""
	}
	if a.Typename == "Bot" {
		return a.Login + "[bot]"
	}
	return a.Login
}

type mergeList[T any] struct {
	PageInfo struct {
		HasNextPage bool
		EndCursor   string
	}
	TotalCount int
	Nodes      []T
}

type mergeCheck struct {
	Typename   string
	DatabaseID int64
	deskkit.CheckRun
	deskkit.StatusContext
}

type mergeFile struct{ Path, ChangeType string }

// mergePull is a pull request as mergeFields asks for it.
type mergePull struct {
	Number, Additions, Deletions, ChangedFiles int
	Title, Body, State, CreatedAt              string
	LastEditedAt                               string
	BaseRefName, HeadRefName, HeadRefOid       string
	Mergeable, MergeStateStatus                string
	IsDraft, IsCrossRepository                 bool
	Author                                     *mergeActor
	Labels                                     mergeList[struct{ Name string }]
	Files                                      mergeList[mergeFile]
	Closes                                     *mergeList[struct { // the issues that GitHub links
		Number     int
		Repository struct{ NameWithOwner string }
	}]
	Reviews mergeList[struct {
		State, Body, SubmittedAt string
		Author                   *mergeActor
		Commit                   struct{ Oid string }
	}]
	Commits mergeList[struct {
		Commit struct {
			Oid, CommittedDate string
			StatusCheckRollup  struct{ Contexts mergeList[mergeCheck] }
			CheckSuites        mergeList[struct {
				Status, Conclusion string
				App                struct{ Slug string }
				CheckRuns          struct{ TotalCount int }
			}]
		}
	}]

	repo     string
	marks    []string // why it is risky
	single   bool     // it is only taken by its own number
	byPerson bool     // approved, but not by the review desk
	waits    string   // why it is not ready
	number   int      // its place in the list
}

const mergeFields = `fragment F on PullRequest{number title body state isDraft createdAt lastEditedAt isCrossRepository baseRefName headRefName headRefOid mergeable mergeStateStatus additions deletions changedFiles author{login typename:__typename} labels(first:100){pageInfo{hasNextPage} nodes{name}} closes:closingIssuesReferences(first:100){totalCount nodes{number repository{nameWithOwner}}} reviews(first:100){pageInfo{hasNextPage} nodes{state body submittedAt author{login typename:__typename ...on User{databaseId}} commit{oid}}} files(first:100){pageInfo{hasNextPage} nodes{path changeType}} commits(last:1){nodes{commit{oid committedDate checkSuites(first:100){totalCount nodes{status conclusion app{slug} checkRuns(filterBy:{checkType:LATEST}){totalCount}}} statusCheckRollup{contexts(first:100){totalCount nodes{typename:__typename ...on CheckRun{databaseId name status conclusion startedAt completedAt} ...on StatusContext{context state createdAt}}}}}}}}`

const mergeOpenQuery = `query($owner:String!,$name:String!,$after:String){repository(owner:$owner,name:$name){pullRequests(states:OPEN,first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{number isDraft}}}}`

func (m *merger) call(method, path string, in, out any) (int, error) {
	var body []byte
	if in != nil {
		body, _ = json.Marshal(in)
	}
	req, err := http.NewRequest(method, deskkit.GitHubBaseURLOrDefault(forgeAPIBase)+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+m.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := commentsClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := deskkit.ReadCappedForgeBody(resp.Body, "GitHub")
	if err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, json.Unmarshal(raw, out)
}

// ask sends one question. An answer that names any error is no answer: a part of it would be missing.
func (m *merger) ask(repo, query string, vars map[string]any, repository any) error {
	owner, name, _ := strings.Cut(repo, "/")
	all := map[string]any{"owner": owner, "name": name}
	for k, v := range vars {
		all[k] = v
	}
	for try := 0; ; try++ {
		var env struct {
			Data   struct{ Repository json.RawMessage }
			Errors []struct{ Message string }
		}
		status, err := m.call(http.MethodPost, "/graphql", map[string]any{"query": query, "variables": all}, &env)
		switch {
		case (err != nil || status >= 500) && try == 0:
			m.pause(2 * time.Second)
			continue
		case status != http.StatusOK && status != 0:
			return fmt.Errorf("GitHub answered %d", status)
		case err != nil:
			return errors.New("GitHub gave no usable answer")
		case len(env.Errors) > 0:
			return errors.New(foreign(env.Errors[0].Message, 120))
		case len(env.Data.Repository) == 0 || string(env.Data.Repository) == "null":
			return errors.New("this login cannot see it")
		}
		return json.Unmarshal(env.Data.Repository, repository)
	}
}

// mergeRepo is what holds for the whole repository.
type mergeRepo struct {
	MergeCommitAllowed bool
	DefaultBranchRef   struct{ Name string }
	Surfaces           mergeObject // .assay-surfaces, the places that the repository protects
}

// mergeObject is a file or a folder at a commit, as GitHub has it.
type mergeObject struct {
	Text        string
	IsTruncated bool
	Entries     []struct{ Name string }
}

const mergeObjectFields = `{...on Blob{text isTruncated} ...on Tree{entries{name}}}`

func (m *merger) object(repo, at string) (mergeObject, error) {
	var got struct{ Object mergeObject }
	err := m.ask(repo, `query($owner:String!,$name:String!,$at:String!){repository(owner:$owner,name:$name){object(expression:$at)`+mergeObjectFields+`}}`, map[string]any{"at": at}, &got)
	if err == nil && (got.Object.IsTruncated || got.Object.Text == "" && len(got.Object.Entries) == 0) {
		err = errors.New("it could not be read in full")
	}
	return got.Object, err
}

// briefRisk judges the brief that the description names by its text on the default branch, never by a
// folder on this machine.
func (m *merger) briefRisk(p *mergePull) deskkit.BriefRisk {
	return deskkit.BriefRiskFrom(p.repo, p.Body, func(stream, nn string) (string, error) {
		at := "HEAD:docs/streams/" + stream
		dir, err := m.object(p.repo, at)
		for _, e := range dir.Entries {
			if err == nil && strings.HasPrefix(e.Name, "brief-"+nn+"-") && strings.HasSuffix(e.Name, ".md") {
				brief, err := m.object(p.repo, at+"/"+e.Name)
				return brief.Text, err
			}
		}
		return "", cmp.Or(err, errors.New("there is no such brief"))
	})
}

// read asks for the named pull requests together with what holds for their repository.
func (m *merger) read(repo string, numbers []int) (r mergeRepo, pulls map[int]*mergePull, err error) {
	q := `query($owner:String!,$name:String!){repository(owner:$owner,name:$name){mergeCommitAllowed defaultBranchRef{name} surfaces:object(expression:"HEAD:.assay-surfaces")` + mergeObjectFields
	for _, n := range numbers {
		q += fmt.Sprintf(" p%d:pullRequest(number:%d){...F}", n, n)
	}
	var raw json.RawMessage
	if err = m.ask(repo, q+"}} "+mergeFields, nil, &raw); err != nil {
		return r, nil, err
	}
	var parts map[string]json.RawMessage
	if json.Unmarshal(raw, &r) != nil || json.Unmarshal(raw, &parts) != nil || r.DefaultBranchRef.Name == "" {
		return r, nil, errors.New("its settings could not be read")
	}
	pulls = map[int]*mergePull{}
	for _, n := range numbers {
		p := &mergePull{repo: repo}
		if json.Unmarshal(parts[fmt.Sprintf("p%d", n)], p) != nil || p.Number != n {
			return r, nil, fmt.Errorf("#%d could not be read", n)
		}
		pulls[n] = p
	}
	return r, pulls, nil
}

const (
	whyDraft     = "not yet released by the review desk"
	whyUnread    = "not readable in full"
	whyUnsettled = "GitHub has not yet worked out whether it merges cleanly"
)

func (p *mergePull) labels() (out []string) {
	for _, l := range p.Labels.Nodes {
		out = append(out, l.Name)
	}
	return out
}

func (p *mergePull) paths() (out []string) {
	for _, f := range p.Files.Nodes {
		out = append(out, f.Path)
	}
	return out
}

// filesWhole: every changed path is known. A move is not whole, because the old name isn't told.
func (p *mergePull) filesWhole() bool {
	return !p.Files.PageInfo.HasNextPage && len(p.Files.Nodes) > 0 && len(p.Files.Nodes) == p.ChangedFiles &&
		!slices.ContainsFunc(p.Files.Nodes, func(f mergeFile) bool {
			return f.Path == "" || f.ChangeType == "RENAMED" || f.ChangeType == "COPIED"
		})
}

// mergeHeld says whether an order holds p. Beyond its number and the issues that GitHub links to it, only
// its texts say what it is about, so a mention in one of the forms of couldMean is enough. One held for
// nothing costs a look, and one that slipped through is merged.
func (m *merger) mergeHeld(p *mergePull) string {
	switch err := m.held.Hold("", orders.Items(p.repo, "", strconv.Itoa(p.Number))...); {
	case deskkit.IsRefused(err):
		return "held by a standing order"
	case err != nil:
		return "held, because not all standing orders could be read"
	}
	text := p.Title + "\n" + p.Body + "\nbranch: " + p.HeadRefName
	text = strings.ToLower(text + "\n" + html.UnescapeString(text))
	issue, brief := false, false
	for _, o := range m.held.Orders {
		for _, item := range o.Items {
			x, _ := standing.ItemOf(item)
			if o.Kind != standing.Hold || o.Ended || x.Release {
				continue
			}
			issue, brief = issue || x.Number > 0, brief || x.Brief != ""
			if x.Number > 0 && p.Closes != nil {
				for _, i := range p.Closes.Nodes {
					if i.Number == x.Number && strings.EqualFold(i.Repository.NameWithOwner, x.Repo) {
						return "held by a standing order"
					}
				}
			}
			if couldMean(text, p.repo, x) {
				return "perhaps about " + item + ", which a standing order holds"
			}
		}
	}
	if issue && (p.Closes == nil || p.Closes.TotalCount != len(p.Closes.Nodes)) {
		return "with linked issues that could not be read, while an order holds one"
	}
	for _, line := range mergeIssueLine.FindAllStringSubmatch(text, -1) {
		if issue && !mergeIssues.MatchString(line[1]) {
			return "naming an issue in a way that can't be read, while an order holds one"
		}
	}
	for _, line := range mergeBriefLine.FindAllStringSubmatch(text, -1) {
		_, _, read := deskkit.SplitBriefTrailer(line[2])
		if line[1] != "" {
			_, _, _, read = deskkit.SplitCrossRepoBriefTrailer(line[2])
		}
		if brief && !read {
			return "naming a brief in a way that can't be read, while an order holds one"
		}
	}
	return ""
}

// These find the lines that are to name an issue or a brief, however they are written. mergeIssues is what
// can be read of the first kind: numbers and addresses, and nothing else.
var (
	mergeIssueLine = regexp.MustCompile(`(?m)^[^a-z0-9\n]*(?:issues?|fix(?:e[sd])?|closed?s?|resolve[sd]?)[^a-z0-9\n]*:[^a-z0-9#\n]*([^\n]*[0-9][^\n]*?)[^a-z0-9\n]*$`)
	mergeIssues    = regexp.MustCompile(`^(?:(?:[\w./-]*#|gh-)?[0-9]+|https?://\S+|and|[^a-z0-9#]+)+$`)
	mergeBriefLine = regexp.MustCompile(`(?m)^[^a-z0-9\n]*(cross[^a-z0-9\n]?repo[^a-z0-9\n]?)?briefs?[^a-z0-9\n]*:[^a-z0-9\n]*(.*?)[^a-z0-9\n]*$`)
	mergeCrossRepo = regexp.MustCompile(`cross[^a-z0-9]?repo`)
)

// couldMean says whether text, in small letters and from a pull request of repo, could mean x:
//   - an issue by its number, wherever it stands without another digit beside it;
//   - a brief by its number and the name of its stream, in one line or in the list that follows it;
//   - a whole stream by its name with a number right after it, after "brief" and a number, or at the start of
//     the branch's name.
//
// If x lies in another repository, text also has to point there: by that repository's name, by a short name
// before the reference, or by the word cross-repo. A line that starts with "Brief:" can't be placed, so there
// the name of the stream, with the number of the brief, is enough.
func couldMean(text, repo string, x standing.Item) bool {
	pattern := fmt.Sprintf(`(?:([\w.-]+)[#:]|^|[^0-9])0*%d(?:[^0-9]|$)`, x.Number)
	if x.Brief != "" {
		stream, n, _ := strings.Cut(x.Brief, "/")
		stream = strings.ReplaceAll(regexp.QuoteMeta(stream), "-", `[^a-z0-9]{0,3}`)
		const before, end = `(?:([\w.-]+):|^|[^a-z0-9])`, `(?:[^a-z0-9]|$)`
		inLine := before + stream + end
		if n == "*" {
			pattern = before + stream + `[^a-z0-9\n]{0,3}(?:brief[^a-z0-9\n]{0,3})?[0-9]` +
				`|brief[^a-z0-9\n]{0,3}[0-9][^\n]*[^a-z0-9\n]` + stream + end +
				`|\nbranch: (?:[^\n/]*/)*` + stream + end
		} else {
			n = "0*" + cmp.Or(strings.TrimLeft(n, "0"), "0")
			const item = `\r?\n(?:\r?\n)?[^a-z0-9\n]*[-*+|]`                                     // the next line of a list or table
			pattern = before + stream + `(?:|[^a-z0-9][^0-9]{0,23}|[^a-z0-9\n][^\n]*[^0-9\n]|` + // near it, in its line,
				`[^a-z0-9\n][^\n]*(?:` + item + `[^\n]*)*` + item + `[^a-z0-9\n]*(?:brief[^a-z0-9\n]*)?)` + n + `(?:[^0-9]|$)` + // or in the list
				`|(?:^|[^0-9])` + n + `[^a-z0-9\n](?:[^\n]*[^a-z0-9\n])?` + stream + end
			inLine = pattern
		}
		for _, said := range mergeBriefLine.FindAllStringSubmatch(text, -1) {
			if regexp.MustCompile(inLine).MatchString(said[2]) {
				return true
			}
		}
	}
	_, home, _ := strings.Cut(strings.ToLower(repo), "/")
	_, there, _ := strings.Cut(strings.ToLower(x.Repo), "/")
	points := strings.EqualFold(repo, x.Repo) || strings.Contains(text, there) || mergeCrossRepo.MatchString(text)
	return slices.ContainsFunc(regexp.MustCompile(pattern).FindAllStringSubmatch(text, -1), func(ref []string) bool {
		return points || ref[1] != "" && ref[1] != home
	})
}

// mergeReady says why p can't be merged now, or "".
func (m *merger) mergeReady(r mergeRepo, p *mergePull) string {
	switch {
	case p.State != "OPEN":
		return "closed or already merged"
	case p.IsDraft:
		return whyDraft
	case p.HeadRefOid == "" || p.Labels.PageInfo.HasNextPage || p.Reviews.PageInfo.HasNextPage ||
		len(p.Commits.Nodes) != 1 || p.Commits.Nodes[0].Commit.Oid != p.HeadRefOid:
		return whyUnread
	case p.BaseRefName != r.DefaultBranchRef.Name:
		return "built on the branch of another pull request"
	case !r.MergeCommitAllowed:
		return "in a repository that takes no merge commits"
	}
	if why := m.mergeHeld(p); why != "" {
		return why
	}
	owner, name, _ := strings.Cut(p.repo, "/")
	if deskkit.HoldUntilGate(p.Body, deskkit.ForgeRepo{Owner: owner, Name: name}, m) != nil {
		return "waiting for the pull request that its description names"
	}
	if why := m.mergeReviewed(p); why != "" {
		return why
	}
	if why := mergeChecked(p); why != "" {
		return why
	}
	switch {
	case p.Mergeable == "CONFLICTING":
		return "in conflict with the main branch"
	case p.Mergeable != "MERGEABLE" || p.MergeStateStatus == "UNKNOWN":
		return whyUnsettled
	case p.MergeStateStatus != "CLEAN":
		return "stopped by a rule of the repository"
	}
	return ""
}

// get reads one thing over GitHub's REST service.
func (m *merger) get(out any, path string, args ...any) error {
	status, err := m.call(http.MethodGet, fmt.Sprintf(path, args...), nil, out)
	if status != http.StatusOK && status != 0 {
		return fmt.Errorf("GitHub answered %d", status)
	}
	return err
}

// These five are orders.Forge, with the driver's own login.

func (m *merger) GetPullRequest(repo deskkit.ForgeRepo, number int) (*deskkit.PullRequest, error) {
	var got struct {
		Number         int
		Merged         bool
		MergeCommitSHA string `json:"merge_commit_sha"`
		MergedBy       *struct {
			Login string
			ID    int64
		} `json:"merged_by"`
		Base struct{ Ref string }
	}
	if err := m.get(&got, "/repos/%s/pulls/%d", repo.Slug(), number); err != nil || got.Number != number {
		return nil, cmp.Or(err, errors.New("GitHub gave no usable answer"))
	}
	p := &deskkit.PullRequest{Number: number, Merged: got.Merged, MergeCommitSHA: got.MergeCommitSHA, BaseRef: got.Base.Ref}
	if got.MergedBy != nil {
		p.MergedBy = &deskkit.Account{Login: got.MergedBy.Login, ID: got.MergedBy.ID}
	}
	return p, nil
}

func (m *merger) GetIssueTyped(repo deskkit.ForgeRepo, number int, _ deskkit.TargetKind) (*deskkit.Issue, error) {
	var got struct {
		Number      int
		State       string
		PullRequest any `json:"pull_request"`
	}
	if err := m.get(&got, "/repos/%s/issues/%d", repo.Slug(), number); err != nil || got.Number != number || got.PullRequest != nil {
		return nil, cmp.Or(err, errors.New("GitHub names no such issue"))
	}
	return &deskkit.Issue{Number: number, State: got.State}, nil
}

func (m *merger) RepoDefaultBranch(repo deskkit.ForgeRepo) (string, error) {
	var got struct {
		Branch string `json:"default_branch"`
	}
	err := m.get(&got, "/repos/%s", repo.Slug())
	return got.Branch, err
}

func (m *merger) ListCommitChanges(repo deskkit.ForgeRepo, sha string) (numbers []int, err error) {
	var got []struct{ Number int }
	if err = m.get(&got, "/repos/%s/commits/%s/pulls?per_page=100", repo.Slug(), url.PathEscape(sha)); err == nil && len(got) == 100 {
		err = errors.New("GitHub names too many pull requests for one commit")
	}
	for _, p := range got {
		numbers = append(numbers, p.Number)
	}
	return numbers, err
}

func (m *merger) ListFileCommits(repo deskkit.ForgeRepo, ref, file string, limit int) (commits []deskkit.RepoCommit, err error) {
	var got []struct{ SHA string }
	err = m.get(&got, "/repos/%s/commits?sha=%s&path=%s&per_page=%d", repo.Slug(), url.QueryEscape(ref), url.QueryEscape(file), limit)
	for _, c := range got {
		commits = append(commits, deskkit.RepoCommit{SHA: c.SHA})
	}
	return commits, err
}

// readOrders reads the standing orders of every repository of the roster, because one can hold a pull
// request in another. A repository without a clone here counts as one that never had any if GitHub names
// no change of the folder. While no folder changed, no new order can have come, and the last reading stays.
func (m *merger) readOrders() {
	o := orders.Options{Driver: deskkit.IsBlessAuthorityIDStrict, Version: deskkit.ReleaseTagOrDev(), Now: time.Now(), Strict: true,
		Forge: func(deskkit.ForgeRepo) (orders.Forge, error) { return m, nil }}
	var stops []string
	var never []deskkit.RootConfig
	at := "read"
	for _, repo := range deskkit.AllowedRepos() {
		owner, name, _ := strings.Cut(repo, "/")
		last, err := m.ListFileCommits(deskkit.ForgeRepo{Owner: owner, Name: name}, "main", mergeOrders, 1)
		root := deskkit.RootForRepo(repo)
		switch {
		case err != nil:
			stops = append(stops, fmt.Sprintf("the orders of %s could not be read: %v", repo, err))
		case root == "" && len(last) == 0:
			never = append(never, deskkit.RootConfig{Repo: repo})
		case root == "":
			stops = append(stops, fmt.Sprintf("the orders of %s could not be read: %s names no clone of it", repo, deskkit.RootsEnv))
		default:
			at += fmt.Sprint(" ", repo, last)
			o.Roots = append(o.Roots, deskkit.RootConfig{Repo: repo, Path: root})
		}
	}
	if len(stops) > 0 || at != m.heldAt || len(m.held.Stops) > 0 {
		m.held, m.heldAt = orders.Load(o), at
		m.held.Stops = append(m.held.Stops, stops...)
		m.held.Roots = append(m.held.Roots, never...)
	}
}

// mergeReviewed wants what the review desk releases by (deskflip): the reviewer App's approval of exactly
// this commit, no request for changes left, and its security review where the rules ask for one. An
// approval by a listed person who did not write it is enough to be listed, but gives p a mark.
func (m *merger) mergeReviewed(p *mergePull) string {
	const asked = "with a request for changes"
	head := p.HeadRefOid
	made := deskkit.ParseCommitDate(p.Commits.Nodes[0].Commit.CommittedDate)
	login, _ := deskkit.RoleAppLogin("reviewer")
	if login == "" || made.IsZero() {
		return whyUnread
	}
	reviewer := deskkit.Account{Login: login}
	person := false
	last := map[string]string{}
	var reviews []deskkit.Review
	var declared []deskkit.DeskDecidedReview
	for _, v := range p.Reviews.Nodes {
		who, commit := v.Author.login(), v.Commit.Oid
		reviews = append(reviews, deskkit.Review{Author: deskkit.Account{Login: who}, State: v.State, CommitID: commit, Body: v.Body, SubmittedAt: v.SubmittedAt})
		declared = append(declared, deskkit.DeskDecidedReview{Login: who, State: v.State, CommitID: commit, Body: v.Body})
		if v.State == "CHANGES_REQUESTED" || v.State == "APPROVED" {
			last[who] = v.State
		}
		if v.State == "APPROVED" && commit == head && !deskkit.ReviewPredatesHead(v.SubmittedAt, made) && !deskkit.SameActor(who, p.Author.login()) &&
			v.Author.DatabaseID != 0 && deskkit.TrustedAuthorID(who, v.Author.DatabaseID) {
			person = true
		}
	}
	for _, state := range last {
		if state == "CHANGES_REQUESTED" { // GitHub counts it until the same account approves
			return asked
		}
	}
	// GitHub can move an old review onto a new commit; one from before the commit says nothing about it.
	reviews, err := deskkit.WithoutStaleGrants(reviews, reviewer, head, func() (time.Time, error) { return made, nil }, nil)
	if err != nil {
		return whyUnread
	}
	live := deskkit.LiveBody{Body: p.Body, EditedAt: func() (string, error) { return p.LastEditedAt, nil }}
	runs := func() (all []deskkit.CheckRun, err error) {
		for _, c := range p.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts.Nodes {
			c.ID = strconv.FormatInt(c.DatabaseID, 10)
			all = append(all, c.CheckRun)
		}
		return all, nil // one that is missing here clears nothing, and mergeChecked sees that it is missing
	}
	verdict, err := deskkit.ReduceCodeVerdict(reviews, reviewer, head, deskkit.ClearedAtHead(reviews, reviewer, head, live, runs))
	secure := deskkit.ReduceSecurityVerdict(reviews, reviewer, head).Verdict
	p.byPerson = verdict != deskkit.AppVerdictApproved
	switch {
	case err != nil:
		return asked // at this very commit, and nothing has answered it
	case p.byPerson && !person:
		return "not approved at the current commit"
	case secure == deskkit.SecurityFail:
		return "stopped by the security review"
	case secure != deskkit.SecurityPass && m.mergeNeedsSecurity(p):
		return "without a passed security review of the current commit"
	case deskkit.DeskDecidedRefusal(p.Number, p.labels(), p.Body, declared, login, head) != "":
		return "with a decision that is not written down properly"
	}
	return ""
}

// mergeNeedsSecurity is the rule by which the review desk releases (deskflip, checkSecurityVerdict).
// RiskPathTriggered says yes to everything in a public repository.
func (m *merger) mergeNeedsSecurity(p *mergePull) bool {
	var files []deskkit.ChangedFile
	for _, f := range p.paths() {
		files = append(files, deskkit.ChangedFile{Filename: f})
	}
	return !p.filesWhole() ||
		slices.ContainsFunc(p.labels(), func(l string) bool { return strings.EqualFold(l, deskkit.SurfaceCoreLabel) }) ||
		deskkit.TrailerAbsentAppAnomaly(p.Author.login(), []byte(p.Body)) ||
		deskkit.AuthorsRiskFromBody(p.Body, files).RiskClassed ||
		deskkit.RiskPathTriggered(p.repo, p.paths()) ||
		m.briefRisk(p).RiskClassed
}

func mergeChecked(p *mergePull) string {
	suites, contexts := p.Commits.Nodes[0].Commit.CheckSuites, p.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts
	if suites.TotalCount != len(suites.Nodes) {
		return whyUnread
	}
	var all []deskkit.CheckSuite
	for _, s := range suites.Nodes {
		all = append(all, deskkit.CheckSuite{App: s.App.Slug, Status: s.Status, Conclusion: s.Conclusion, RunCount: s.CheckRuns.TotalCount})
	}
	at := &deskkit.ChecksAtHead{CheckRunsTotalCount: contexts.TotalCount}
	for _, c := range contexts.Nodes {
		if c.Typename == "StatusContext" {
			at.Statuses = append(at.Statuses, c.StatusContext)
			at.CheckRunsTotalCount--
		} else {
			at.CheckRuns = append(at.CheckRuns, c.CheckRun)
		}
	}
	switch state, _ := deskkit.EvalChecksAtHead(at); state {
	case deskkit.ChecksGreen:
		if len(deskkit.PendingCheckSuites(all)) > 0 {
			return "with checks that never finished or never started"
		}
		return ""
	case deskkit.ChecksPending:
		return "with checks still running"
	case deskkit.ChecksTruncated:
		return whyUnread
	}
	return "with a failed or missing check"
}

var (
	mergeWorkflow = regexp.MustCompile(`^\.github/|^actions/|(^|/)(workflows-staged|staged-workflows)/|(^|/)action\.ya?ml$`)
	mergeRules    = regexp.MustCompile(`^plugins/|^\.(claude|cursor|codex|agents)/|^docs/(orders|decisions)/`)
	mergeProse    = regexp.MustCompile(`^(docs|changelog)/`)
	mergeRecord   = regexp.MustCompile(`^docs/streams/([a-z0-9][a-z0-9-]*)/records/([0-9]+[a-z]?)/`)
	mergeVersion  = regexp.MustCompile(`(?i)^((chore|build)\((release|deps|pins?)\)|(pin|bump) )`)
)

var mergeKinds = []string{"Evidence", "Versions", "Briefs", "Code", "Workflows", "Rules"}

func isMergeRule(f string) bool {
	return mergeRules.MatchString(f) || deskkit.IsAutoLaneNeverAdmitPath(f)
}

func (p *mergePull) kind() string {
	paths := p.paths()
	verifier, _ := deskkit.RoleAppLogin("verifier")
	switch {
	case slices.ContainsFunc(paths, mergeWorkflow.MatchString):
		return "Workflows"
	case slices.ContainsFunc(paths, isMergeRule):
		return "Rules"
	case p.filesWhole() && verifier != "" && deskkit.SameActor(p.Author.login(), verifier) &&
		!slices.ContainsFunc(paths, func(f string) bool { return !mergeRecord.MatchString(f) }):
		return "Evidence"
	case strings.HasPrefix(p.HeadRefName, "release-train/") || mergeVersion.MatchString(p.Title):
		return "Versions"
	case slices.ContainsFunc(paths, deskkit.IsStreamBriefPath) && !slices.ContainsFunc(paths, func(f string) bool { return !mergeProse.MatchString(f) }):
		return "Briefs"
	}
	return "Code"
}

// surfaces are the places that the repository protects, as its main branch names them. What the clone here
// names comes on top, so that a list which is not merged yet counts already.
func (p *mergePull) surfaces(r mergeRepo) (globs []string, known bool) {
	globs = deskkit.ParseSurfaceGlobs([]byte(r.Surfaces.Text))
	if root := deskkit.RootForRepo(p.repo); root != "" {
		raw, _ := os.ReadFile(filepath.Join(root, ".assay-surfaces"))
		globs = append(globs, deskkit.ParseSurfaceGlobs(raw)...)
	}
	return globs, r.Surfaces.Text != "" && !r.Surfaces.IsTruncated
}

// mark notes why p is risky. An unread part is a reason, too.
func (m *merger) mark(r mergeRepo, p *mergePull) {
	add := func(why string) {
		if !slices.Contains(p.marks, why) {
			p.marks = append(p.marks, why)
		}
	}
	alone := func(why string) {
		add(why)
		p.single = true
	}
	if p.byPerson {
		alone("is approved by a person, not by the review desk")
	}
	globs, known := p.surfaces(r)
	if !known && p.kind() != "Evidence" {
		add("comes from a repository that does not say what it protects")
		p.single = p.single || r.Surfaces.IsTruncated
	}
	for _, f := range p.Files.Nodes {
		switch {
		case mergeWorkflow.MatchString(f.Path):
			add("changes workflows")
		case isMergeRule(f.Path):
			add("changes the rules or skills of the agents")
		case mergeRecord.MatchString(f.Path) && f.ChangeType != "ADDED":
			add("changes the record of a run")
		case slices.ContainsFunc(globs, func(g string) bool { return deskkit.MatchSurfaceGlob(g, f.Path) }),
			slices.ContainsFunc(deskkit.RiskPathTriggersFor(p.repo), func(t string) bool { return riskpath.Match(t, f.Path) }):
			add("changes a place that the repository protects")
		}
	}
	if !p.filesWhole() {
		alone("moves files, or changes more than could be read")
	}
	for _, l := range p.labels() {
		switch l = strings.ToLower(strings.TrimSpace(l)); l {
		case "risk:high", "risk:security", "risk:funds", "authorization-needed":
			add("has the label " + l)
		}
	}
	if human, _ := reviewflow.HumanGateDeclared(p.Title, p.Body, p.labels()); human {
		add("is marked as a person's decision")
	}
	if p.IsCrossRepository || !deskkit.TrustedAuthor(p.Author.login()) {
		add("comes from outside")
	}
	if n := p.Additions + p.Deletions; n >= mergeLarge {
		add(fmt.Sprintf("is very large (%d lines)", n))
	}
	// A record of a run changes nothing about its brief, so the mark of the brief isn't carried over.
	if p.kind() == "Evidence" {
		return
	}
	if risk := m.briefRisk(p); risk.Unverifiable {
		alone("belongs to a brief that could not be read")
	} else if risk.RiskClassed {
		add("belongs to a brief with a risk mark")
	}
	for _, f := range p.Files.Nodes {
		switch {
		case !deskkit.IsStreamBriefPath(f.Path):
			continue
		case f.ChangeType != "ADDED":
			add("changes or deletes a brief")
			continue
		}
		brief, err := m.object(p.repo, p.HeadRefOid+":"+f.Path)
		if risk, _, known := deskkit.RiskFromBriefContent(brief.Text); err != nil || !known {
			alone("adds a brief that could not be read")
		} else if risk {
			add("adds a brief with a risk mark")
		}
	}
}

// each does the work on all items at once, mergeParallel at a time.
func each[T any](items []T, do func(T)) {
	slots, all := make(chan struct{}, mergeParallel), sync.WaitGroup{}
	for _, item := range items {
		all.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; all.Done() }()
			do(item)
		}()
	}
	all.Wait()
}

type mergePart struct {
	repo    string
	numbers []int
}

// open names the open pull requests of repo and counts the drafts among them.
func (m *merger) open(repo string) (numbers []int, drafts int, err error) {
	for after := any(nil); ; {
		var got struct {
			PullRequests mergeList[struct {
				Number  int
				IsDraft bool
			}]
		}
		if err := m.ask(repo, mergeOpenQuery, map[string]any{"after": after}, &got); err != nil {
			return nil, 0, err
		}
		for _, n := range got.PullRequests.Nodes {
			if n.IsDraft {
				drafts++
			} else {
				numbers = append(numbers, n.Number)
			}
		}
		page := got.PullRequests.PageInfo
		if !page.HasNextPage {
			return numbers, drafts, nil
		}
		if page.EndCursor == "" || after == any(page.EndCursor) {
			return nil, 0, errors.New("its list could not be read to the end")
		}
		after = page.EndCursor
	}
}

// collect reads the repositories: what is ready, what waits for which reason, and what is unread. A draft
// is one of many that the review desk still has, so those are only counted.
func (m *merger) collect(repos []string) (ready, waiting []*mergePull, drafts int, unread []string) {
	var mu sync.Mutex
	var parts []mergePart
	each(repos, func(repo string) {
		numbers, n, err := m.open(repo)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			unread = append(unread, fmt.Sprintf("Could not be read: %s (%v).", repo, err))
			return
		}
		drafts += n
		for part := range slices.Chunk(numbers, mergeBatch) {
			parts = append(parts, mergePart{repo, part})
		}
	})
	for round := 0; len(parts) > 0; round++ {
		if round > 0 {
			m.pause(3 * time.Second)
		}
		var again []mergePart
		each(parts, func(part mergePart) {
			r, pulls, err := m.read(part.repo, part.numbers)
			for _, n := range part.numbers {
				why := whyUnread
				if err == nil {
					if why = m.mergeReady(r, pulls[n]); why == "" {
						m.mark(r, pulls[n])
					}
				}
				mu.Lock()
				switch {
				case why == "":
					ready = append(ready, pulls[n])
				case (err != nil || why == whyUnsettled) && round < 3:
					// GitHub works out conflicts only when asked. And one unreadable pull request must not
					// take its neighbours along, so from here on each is asked for alone.
					again = append(again, mergePart{part.repo, []int{n}})
				default:
					waiting = append(waiting, &mergePull{repo: part.repo, Number: n, waits: why})
				}
				mu.Unlock()
			}
		})
		parts = again
	}
	slices.SortFunc(ready, func(x, y *mergePull) int {
		return cmp.Or(slices.Index(repos, x.repo)-slices.Index(repos, y.repo),
			slices.Index(mergeKinds, x.kind())-slices.Index(mergeKinds, y.kind()),
			strings.Compare(x.CreatedAt, y.CreatedAt), x.Number-y.Number)
	})
	return ready, waiting, drafts, unread
}

// plain is what may be printed of a text that somebody else wrote: ASCII, and the letters, digits and signs
// that always show something and always take one or two columns. What is not named here is left out, so
// nothing in it can move the cursor, look blank, or turn the direction of what is around it.
func plain(r rune) bool {
	switch {
	case r <= unicode.MaxLatin1, r >= 0x2010 && r <= 0x2027, r >= 0x2030 && r <= 0x205e, r >= 0x20a0 && r <= 0x20bf, r >= 0x2190 && r <= 0x22ff:
		return unicode.IsPrint(r)
	case r >= 0xac00 && r <= 0xd7a3: // Hangul syllables; the script also has letters that look blank
		return true
	}
	return unicode.IsLetter(r) && unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

// columns is the most that r can take on a terminal.
func columns(r rune) int {
	if r < unicode.MaxASCII {
		return 1
	}
	return 2
}

// foreign makes one line of at most so many columns of a text that somebody else wrote.
func foreign(s string, most int) string {
	r := []rune(strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		} else if plain(r) {
			return r
		}
		return -1
	}, s)), " "))
	for used, cut, i := 0, 0, 0; i < len(r); i++ {
		if used += columns(r[i]); used <= most-3 {
			cut = i + 1
		}
		if used > most {
			return string(r[:cut]) + "..."
		}
	}
	return string(r)
}

// terminalWidth is that of the terminal, else what COLUMNS says, else 80.
func terminalWidth() int {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		return w
	}
	if w, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && w > 0 {
		return w
	}
	return 80
}

// say prints lines and breaks the long ones itself, so that the terminal does not: what goes on starts
// with a bar, and none of it can pass for a line of its own.
func (m *merger) say(format string, args ...any) {
	for line := range strings.Lines(fmt.Sprintf(format, args...)) {
		text := strings.TrimRight(line, "\n")
		bar := text[:len(text)-len(strings.TrimLeft(text, " "))] + "  | "
		room := max(m.width, 40) - 1 // the last column stays free: some terminals wrap already there
		used, space := 0, -1
		var out, rest []rune
		for rest = []rune(text); len(rest) > 0; {
			if used += columns(rest[0]); used > room {
				if space > len([]rune(bar)) {
					rest = append(slices.Clone(out[space+1:]), rest...)
					out = out[:space]
				}
				_, _ = fmt.Fprintln(m.out, string(out))
				out, space, used = []rune(bar), -1, len(bar)
				continue
			}
			if rest[0] == ' ' && len(out) > len(bar) {
				space = len(out)
			}
			out, rest = append(out, rest[0]), rest[1:]
		}
		_, _ = fmt.Fprint(m.out, string(out), line[len(text):])
	}
}

func (p *mergePull) name() string { return fmt.Sprintf("%s#%d", p.repo, p.Number) }

func (p *mergePull) sentence(most int) string {
	if p.kind() == "Evidence" && strings.HasPrefix(p.Title, "Evidence: docs/streams/") {
		// The files say which runs they are, not the title.
		var runs []string
		for _, f := range p.paths() {
			run := mergeRecord.FindStringSubmatch(f)
			runs = append(runs, run[1]+"/"+run[2])
		}
		return foreign("Record of a verification run of "+strings.Join(slices.Compact(runs), ", "), most)
	}
	return foreign(p.Title, most)
}

// rows prints pulls with their numbers and marks, by repository and kind.
func (m *merger) rows(pulls []*mergePull) {
	repo, kind := "", ""
	for _, p := range pulls {
		if p.repo != repo {
			repo, kind = p.repo, ""
			m.say("\n%s\n", repo)
		}
		if p.kind() != kind {
			kind = p.kind()
			m.say("  %s\n", kind)
		}
		sign := " "
		if len(p.marks) > 0 {
			sign = "!"
		}
		start := fmt.Sprintf("  %s%4d  #%-6d ", sign, p.number, p.Number)
		m.say("%s%s\n", start, p.sentence(max(m.width-1-len(start), 20)))
		if len(p.marks) > 0 {
			m.say("                 ! %s\n", strings.Join(p.marks, "; "))
		}
	}
}

// list prints all repositories and returns what can be merged, in the printed order. blind: something
// could not be read.
func (m *merger) list(repos []string) (ready []*mergePull, blind bool) {
	m.readOrders()
	ready, waiting, drafts, unread := m.collect(repos)
	for _, why := range m.held.Stops {
		unread = append(unread, "Nothing is offered while a standing order could be missing: "+foreign(why, 400)+".")
	}
	for i, p := range ready {
		p.number = i + 1
	}
	m.rows(ready)
	if len(ready) == 0 {
		m.say("Nothing is ready to merge.\n")
	}
	if len(waiting)+drafts > 0 {
		m.say("\nWaiting:\n")
	}
	slices.SortFunc(waiting, func(x, y *mergePull) int {
		return cmp.Or(slices.Index(repos, x.repo)-slices.Index(repos, y.repo), x.Number-y.Number)
	})
	names := map[string][]string{}
	for _, p := range waiting {
		names[p.waits] = append(names[p.waits], p.name())
	}
	for _, why := range slices.SortedFunc(maps.Keys(names), func(a, b string) int { return cmp.Or(len(names[b])-len(names[a]), strings.Compare(a, b)) }) {
		m.say("  %d %s: %s\n", len(names[why]), why, strings.Join(names[why], ", "))
	}
	if drafts > 0 {
		m.say("  %d %s\n", drafts, whyDraft)
	}
	for _, line := range unread {
		m.say("%s\n", line)
	}
	return ready, len(unread)+len(names[whyUnread]) > 0
}

// choose reads an answer such as "all except 3 7" or "1 4 6-9 12". A marked one is only taken by its own
// number or by "everything", which leaves out those with single.
func choose(ready []*mergePull, answer string) ([]*mergePull, error) {
	taken, out := map[int]bool{}, false
	for _, word := range strings.Fields(strings.ReplaceAll(strings.ToLower(answer), ",", " ")) {
		switch word {
		case "and":
			continue
		case "except":
			out = true
			continue
		case "all", "everything":
			if out {
				return nil, fmt.Errorf("`%s` comes before `except`", word)
			}
			for _, p := range ready {
				if len(p.marks) == 0 || word == "everything" && !p.single {
					taken[p.number] = true
				}
			}
			continue
		}
		from, to, span := strings.Cut(word, "-")
		if !span {
			to = from
		}
		a, err := strconv.Atoi(from)
		b, err2 := strconv.Atoi(to)
		if err != nil || err2 != nil || a < 1 || b > len(ready) || a > b {
			return nil, fmt.Errorf("%q is no number of this list", word)
		}
		for n := a; n <= b; n++ {
			if !out && span && len(ready[n-1].marks) > 0 {
				return nil, fmt.Errorf("%d is marked with !, so type its number on its own", n)
			}
			taken[n] = !out
		}
	}
	var chosen []*mergePull
	for _, p := range ready {
		if taken[p.number] {
			chosen = append(chosen, p)
		}
	}
	return chosen, nil
}

var errUnclear = errors.New("GitHub gave no clear answer")

// mergeOne reads p again and merges it. It returns why it did not, and errUnclear when nobody can say
// whether it did.
func (m *merger) mergeOne(p *mergePull) (string, error) {
	for try := 1; ; try++ {
		m.readOrders()
		r, pulls, err := m.read(p.repo, []int{p.Number})
		if err != nil {
			return "it could not be read again: " + err.Error(), nil
		}
		now := pulls[p.Number]
		if now.HeadRefOid != p.HeadRefOid {
			return "it changed after the list was made", nil
		}
		why := m.mergeReady(r, now)
		if why == whyUnsettled && try < mergeTries {
			m.pause(3 * time.Second)
			continue
		}
		if why != "" {
			return "it is not ready any more: " + why, nil
		}
		m.mark(r, now)
		if now.single && !p.single {
			return "less of it could be read than for the list", nil
		}
		for _, mark := range now.marks {
			if !slices.Contains(p.marks, mark) {
				return "it has a new mark: " + mark, nil
			}
		}
		var said struct {
			Merged  bool
			Message string
		}
		status, err := m.call(http.MethodPut, fmt.Sprintf("/repos/%s/pulls/%d/merge", p.repo, p.Number),
			map[string]string{"sha": now.HeadRefOid, "merge_method": "merge"}, &said)
		message := foreign(said.Message, 160)
		switch {
		case status == http.StatusOK && err == nil && said.Merged:
			return "", nil
		case status < 400 || status == http.StatusRequestTimeout || status >= 500:
			return "", errUnclear
		case status == http.StatusTooManyRequests || strings.Contains(strings.ToLower(message), "rate limit"):
			return "", errors.New("GitHub asks for a break (rate limit); this one was not merged")
		case status == http.StatusUnauthorized:
			return "", errors.New("GitHub no longer accepts the login; this one was not merged")
		case strings.Contains(message, "Base branch was modified") && try < mergeTries:
			m.pause(3 * time.Second) // something else was merged in between: read everything again
		default:
			return "GitHub refused: " + message, nil
		}
	}
}

func (m *merger) question(text string) string {
	_, _ = fmt.Fprint(m.out, text)
	line, err := m.in.ReadString('\n')
	if err != nil {
		return "" // cut off in the middle of a line is no answer
	}
	return strings.TrimSpace(line)
}

func (m *merger) run(repos []string) int {
	ready, blind := m.list(repos)
	code := deskkit.ExitOK
	if blind {
		code = deskkit.ExitUnverifiable
	}
	if len(ready) == 0 || !m.terminal {
		return code
	}
	m.say("%s", "\nWhich ones? `all`, `all except 3 7`, or numbers such as `1 4 6-9`.\n"+
		"`all` leaves out what is marked with !. Type its own number as well, for example\n"+
		"`all 12 except 3`, or say `everything` or `everything except 3 7`. What only a\n"+
		"person approved, or could not be read in full, always needs its own number.\n")
	var chosen []*mergePull
	var answer string
	for {
		answer = m.question("Enter alone merges nothing: ")
		if answer == "" {
			m.say("Nothing merged.\n")
			return code
		}
		var err error
		if chosen, err = choose(ready, answer); err == nil && len(chosen) > 0 {
			break
		} else if err == nil {
			err = errors.New("that names none")
		}
		m.say("Not understood: %v.\n", err)
	}
	var names, single []string
	var marked []*mergePull
	for _, p := range ready {
		switch chosen := slices.Contains(chosen, p); {
		case chosen:
			names = append(names, p.name())
			if len(p.marks) > 0 {
				marked = append(marked, p)
			}
		case p.single:
			single = append(single, strconv.Itoa(p.number))
		}
	}
	m.say("%s\n", strings.Join(names, ", "))
	text := fmt.Sprintf("Merge %d of %d, %d of them marked with !? [y/N] ", len(chosen), len(ready), len(marked))
	yes := []string{"y", "yes"}
	if strings.Contains(strings.ToLower(answer), "everything") {
		if len(single) > 0 {
			m.say("Not among them, because each needs its own number: %s\n", strings.Join(single, " "))
		}
		if len(marked) > 0 {
			m.say("\nMarked with !, and among them:\n")
			m.rows(marked)
		}
		text = fmt.Sprintf("Type %d to merge these %d of %d, %d of them marked with !: ", len(chosen), len(chosen), len(ready), len(marked))
		yes = []string{strconv.Itoa(len(chosen))}
	}
	if !slices.Contains(yes, strings.ToLower(m.question(text))) {
		m.say("Nothing merged.\n")
		return code
	}
	merged, skipped, left := 0, 0, ""
	for i, p := range chosen {
		name := p.name()
		why, err := m.mergeOne(p)
		if err != nil {
			m.say("\nStopped at %s: %v. Merged before it: %d. Left out: %d. Not tried: %d.\n%s", name, err, merged, skipped, len(chosen)-i-1, left)
			if errors.Is(err, errUnclear) {
				m.say("It may or may not be merged. Look at https://github.com/%s/pull/%d before you start again.\n", p.repo, p.Number)
			}
			return deskkit.ExitUnverifiable
		}
		if why != "" {
			left += "  " + name + ": " + why + "\n"
			skipped++
			m.say("%d/%d  left out  %s\n", i+1, len(chosen), name)
			continue
		}
		merged++
		m.say("%d/%d  merged    %s\n", i+1, len(chosen), name)
	}
	m.say("\nMerged: %d. Left out: %d.\n%s", merged, skipped, left)
	if skipped > 0 && code == deskkit.ExitOK {
		return deskkit.ExitRefused
	}
	return code
}

// driverLogin reads his own `gh` login. mergeToken stands for it so that tests need none.
func driverLogin() (string, error) {
	out, err := exec.Command("gh", "auth", "token", "--hostname", "github.com").Output()
	return strings.TrimSpace(string(out)), err
}

var mergeToken = driverLogin

// agentSigns are the variables that show a desk, an agent or a workflow.
var agentSigns = []string{"DESK_LOOP", "DESK_SESSION", "AI_AGENT", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDECODE", "CODEX_SANDBOX", "CODEX_THREAD_ID", "CURSOR_AGENT", "GITHUB_ACTIONS"}

// processes lists this machine's processes with number, parent and command line.
var processes = func() (string, error) {
	out, err := exec.Command("/bin/ps", "-axwwo", "pid=,ppid=,args=").Output()
	return string(out), err
}

// agentAbove names the agent that started this one, directly or through others.
func agentAbove() (string, error) {
	list, err := processes()
	if err != nil {
		return "", err
	}
	parent, command := map[string]string{}, map[string][]string{}
	for line := range strings.Lines(list) {
		if f := strings.Fields(line); len(f) > 2 {
			parent[f[0]], command[f[0]] = f[1], f[2:]
		}
	}
	pid := strconv.Itoa(os.Getpid())
	if parent[pid] == "" {
		return "", errors.New("the list of processes lacks this one")
	}
	for range 100 { // the list isn't of one moment, so it could go in a circle
		pid = parent[pid]
		if name := agentIn(command[pid]); name != "" {
			return name, nil
		}
	}
	return "", nil
}

// agentIn finds an agent's program in a command line, also one that an interpreter runs. A word without a
// slash is only a program if it comes first.
func agentIn(command []string) string {
	for i, word := range command {
		parts := strings.Split(word, "/")
		if last := parts[len(parts)-1]; (i == 0 || len(parts) > 1) && (last == "claude" || last == "codex") {
			return last
		}
		for _, name := range []string{"cursor-agent", "claude-code", "claude-agent-sdk", "@anthropic-ai", "@openai"} {
			if slices.Contains(parts, name) {
				return name
			}
		}
		if strings.Contains(word, "/claude/versions/") {
			return "claude"
		}
	}
	return ""
}

// admitDriver returns a token only to the driver at his own terminal.
func admitDriver() (string, error) {
	for _, key := range agentSigns {
		if os.Getenv(key) != "" {
			return "", deskkit.Refused("this is for the driver's own terminal, and " + key + " is set here")
		}
	}
	agent, err := agentAbove()
	if err != nil {
		return "", deskkit.Refused("this is for the driver's own terminal, and what started it could not be read: " + err.Error())
	}
	if agent != "" {
		return "", deskkit.Refused("this is for the driver's own terminal, and " + agent + " has started it")
	}
	token, err := mergeToken()
	if err != nil || token == "" {
		return "", deskkit.Unverifiable("no GitHub login was found; run `gh auth login`", nil)
	}
	var me struct {
		Login, Type string
		ID          int64
	}
	if err := (&merger{token: token}).get(&me, "/user"); err != nil {
		return "", deskkit.Refused("GitHub does not name a person for this login, so nothing is merged with it")
	}
	if me.Type != "User" || !deskkit.IsBlessAuthorityIDStrict(me.Login, me.ID) {
		return "", deskkit.Refused(foreign(me.Login, 40) + " is not the person who merges here (" + deskkit.EnvBlessLogin + " in " + deskkit.ConfigHomePath() + ")")
	}
	return token, nil
}

func newMergeCommand(out, stderr io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "merge [owner/repo ...]",
		Short: "list what the review desk released, and merge what the driver picks",
		Long: "For the driver, in his own terminal and with his own `gh` login. Shows the pull requests that the\n" +
			"review desk released at their current commit, that are green and free of conflicts, and that no order\n" +
			"holds; names what the others wait for; asks which ones to merge, asks once more, and merges them one\n" +
			"by one. An order on an issue or a brief holds what closes it or names it in the title, the\n" +
			"description or the branch, in the forms that the README lists; a mention in other words is not seen.\n" +
			"The answer `all` leaves out the risky ones, and `everything` names them again and takes them, too.\n" +
			"Each is read again right before; one that changed is left out. Without repositories it takes those of\n" +
			"the roster. If the input or output is no terminal, it only lists.",
		Args: cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, repos []string) error {
			deskkit.PerfCommand(perfVerbs, "merge")
			return codeErr(mergeCommand(out, stderr, repos))
		},
	}
}

func mergeCommand(out, stderr io.Writer, repos []string) int {
	deskkit.SetToolClass(deskkit.ClassForTool(false))
	if code := begin(stderr, nil); code != deskkit.ExitOK {
		return code
	}
	var err error
	roster, where := deskkit.AllowedRepos(), " ("+deskkit.EnvAllowedRepos+" in "+deskkit.ConfigHomePath()+")"
	if len(repos) == 0 {
		if repos = roster; len(repos) == 0 {
			err = deskkit.Refused("the roster names no repository" + where)
		}
	}
	for _, repo := range repos {
		if !slices.Contains(roster, repo) { // its standing orders would not be read
			err = deskkit.Refused(strconv.Quote(repo) + " is not a repository of the roster" + where)
		}
	}
	repos = slices.Compact(slices.Sorted(slices.Values(repos)))
	var token string
	if err == nil {
		token, err = admitDriver()
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "deskinbox merge:", err)
		return deskkit.ExitCodeOf(err)
	}
	m := &merger{token: token, in: bufio.NewReader(os.Stdin), out: out, pause: time.Sleep, width: terminalWidth(),
		terminal: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))}
	return m.run(repos)
}
