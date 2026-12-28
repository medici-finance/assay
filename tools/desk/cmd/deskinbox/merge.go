package main

// merge.go: `deskinbox merge`, the one list from which the driver merges.
//
// It shows every open pull request that the review desk released and that nothing holds, he says which
// ones, and they are merged one after another. It runs under his own login, never a desk's: a desk
// session, an App token and any login other than the roster's blessing authority are refused.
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
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/medici-finance/assay/deskcore/riskpath"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewflow"
)

const (
	mergeBatch    = 12   // pull requests in one question to GitHub
	mergeParallel = 6    // questions at a time
	mergeLarge    = 1000 // changed lines from which a pull request is marked
	mergeBriefs   = 10   // changed briefs that are read; more are marked unread
	mergeTries    = 20   // times GitHub is asked again whether one still merges cleanly
)

// merger is one run: who asks, and how it talks to the person.
type merger struct {
	token    string
	in       *bufio.Reader
	out      io.Writer
	terminal bool
	pause    func(time.Duration)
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
	Typename string
	deskkit.CheckRun
	deskkit.StatusContext
}

type mergeFile struct{ Path, ChangeType string }

// mergePull is a pull request as mergeFields asks for it.
type mergePull struct {
	Number, Additions, Deletions, ChangedFiles int
	Title, Body, State, CreatedAt              string
	BaseRefName, HeadRefName, HeadRefOid       string
	Mergeable, MergeStateStatus                string
	IsDraft, IsCrossRepository                 bool
	Author                                     *mergeActor
	Labels                                     mergeList[struct{ Name string }]
	Files                                      mergeList[mergeFile]
	Reviews                                    mergeList[struct {
		State, Body, SubmittedAt string
		Author                   *mergeActor
		Commit                   struct{ Oid string }
	}]
	Commits mergeList[struct {
		Commit struct {
			Oid, CommittedDate string
			StatusCheckRollup  struct{ Contexts mergeList[mergeCheck] }
		}
	}]

	repo   string
	marks  []string // why it is risky
	number int      // its place in the list
}

const mergeFields = `fragment F on PullRequest{number title body state isDraft createdAt isCrossRepository baseRefName headRefName headRefOid mergeable mergeStateStatus additions deletions changedFiles author{login typename:__typename} labels(first:100){pageInfo{hasNextPage} nodes{name}} reviews(first:100){pageInfo{hasNextPage} nodes{state body submittedAt author{login typename:__typename ...on User{databaseId}} commit{oid}}} files(first:100){pageInfo{hasNextPage} nodes{path changeType}} commits(last:1){nodes{commit{oid committedDate statusCheckRollup{contexts(first:100){totalCount nodes{typename:__typename ...on CheckRun{name status conclusion startedAt completedAt} ...on StatusContext{context state createdAt}}}}}}}}`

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
			return errors.New(mergeLine(env.Errors[0].Message, 120))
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
	Orders             struct{ Entries []struct{ Name string } } // the files in docs/orders
}

// read asks for the named pull requests together with what holds for their repository.
func (m *merger) read(repo string, numbers []int) (r mergeRepo, pulls map[int]*mergePull, err error) {
	q := `query($owner:String!,$name:String!){repository(owner:$owner,name:$name){mergeCommitAllowed defaultBranchRef{name} orders:object(expression:"HEAD:docs/orders"){...on Tree{entries{name}}}`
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
	case slices.ContainsFunc(r.Orders.Entries, func(e struct{ Name string }) bool { return e.Name != "README.md" }):
		return "in a repository with standing orders, which this version cannot read"
	}
	owner, name, _ := strings.Cut(p.repo, "/")
	if deskkit.HoldUntilGate(p.Body, deskkit.ForgeRepo{Owner: owner, Name: name}, m) != nil {
		return "waiting for the pull request that its description names"
	}
	if why := mergeReviewed(p); why != "" {
		return why
	}
	if why := mergeChecked(p); why != "" {
		return why
	}
	switch {
	case p.Mergeable == "CONFLICTING":
		return "in conflict with " + p.BaseRefName
	case p.Mergeable != "MERGEABLE" || p.MergeStateStatus == "UNKNOWN":
		return whyUnsettled
	case p.MergeStateStatus != "CLEAN":
		return "stopped by a rule of the repository"
	}
	return ""
}

// GetPullRequest is the one read that HoldUntilGate needs.
func (m *merger) GetPullRequest(repo deskkit.ForgeRepo, number int) (*deskkit.PullRequest, error) {
	var got struct{ PullRequest *struct{ Merged bool } }
	err := m.ask(repo.Slug(), `query($owner:String!,$name:String!,$n:Int!){repository(owner:$owner,name:$name){pullRequest(number:$n){merged}}}`,
		map[string]any{"n": number}, &got)
	if err != nil || got.PullRequest == nil {
		return nil, errors.New("not readable")
	}
	return &deskkit.PullRequest{Number: number, Merged: got.PullRequest.Merged}, nil
}

// mergeReviewed wants an approval of exactly this commit, by the reviewer App or by a listed person who
// did not write it, no request for changes left, and the security review where the rules ask for one.
func mergeReviewed(p *mergePull) string {
	const asked = "with a request for changes"
	head := p.HeadRefOid
	made := deskkit.ParseCommitDate(p.Commits.Nodes[0].Commit.CommittedDate)
	reviewer, _ := deskkit.RoleAppLogin("reviewer")
	if reviewer == "" {
		return whyUnread
	}
	approved, secure, failed := false, false, false
	last := map[string]string{}
	var declared []deskkit.DeskDecidedReview
	for _, v := range p.Reviews.Nodes {
		who, commit := v.Author.login(), v.Commit.Oid
		app := deskkit.SameActor(who, reviewer)
		declared = append(declared, deskkit.DeskDecidedReview{Login: who, State: v.State, CommitID: commit, Body: v.Body})
		fail, pass := deskkit.HasSecurityReviewFail(v.Body), deskkit.HasSecurityReviewPass(v.Body)
		// GitHub can move an old review onto a new commit; one from before the commit says nothing about it.
		here := commit == head && !deskkit.ReviewPredatesHead(v.SubmittedAt, made)
		if app && fail {
			failed, secure = true, false // stands on any commit until a pass at this one
		} else if app && pass && here && deskkit.SecurityPassStateStands(v.State) {
			failed, secure = false, true
		}
		switch v.State {
		case "CHANGES_REQUESTED":
			if app && commit == head {
				return asked // only a new commit answers it, not a second look at the same one
			}
			last[who] = v.State
		case "APPROVED":
			last[who] = v.State
			person := deskkit.IsTrustedHumanLogin(who) && v.Author.DatabaseID != 0 && deskkit.TrustedAuthorID(who, v.Author.DatabaseID)
			if here && !fail && !pass && (app || person) && !deskkit.SameActor(who, p.Author.login()) {
				approved = true
			}
		}
	}
	for _, state := range last {
		if state == "CHANGES_REQUESTED" {
			return asked
		}
	}
	switch {
	case !approved:
		return "not approved at the current commit"
	case failed:
		return "stopped by the security review"
	case !secure && mergeNeedsSecurity(p):
		return "without a passed security review of the current commit"
	case deskkit.DeskDecidedRefusal(p.Number, p.labels(), p.Body, declared, reviewer, head) != "":
		return "with a decision that is not written down properly"
	}
	return ""
}

// mergeNeedsSecurity is the rule by which the review desk releases (deskflip, checkSecurityVerdict).
// RiskPathTriggered says yes to everything in a public repository.
func mergeNeedsSecurity(p *mergePull) bool {
	var files []deskkit.ChangedFile
	for _, f := range p.paths() {
		files = append(files, deskkit.ChangedFile{Filename: f})
	}
	return !p.filesWhole() ||
		slices.ContainsFunc(p.labels(), func(l string) bool { return strings.EqualFold(l, deskkit.SurfaceCoreLabel) }) ||
		deskkit.BriefRiskFromBody(p.repo, p.Body).RiskClassed ||
		deskkit.TrailerAbsentAppAnomaly(p.Author.login(), []byte(p.Body)) ||
		deskkit.AuthorsRiskFromBody(p.Body, files).RiskClassed ||
		deskkit.RiskPathTriggered(p.repo, p.paths())
}

func mergeChecked(p *mergePull) string {
	contexts := p.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts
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
		return ""
	case deskkit.ChecksPending:
		return "with checks still running"
	case deskkit.ChecksTruncated:
		return whyUnread
	}
	return "with a failed or missing check"
}

var (
	mergeWorkflow = regexp.MustCompile(`^\.github/|^actions/|(^|/)workflows-staged/|(^|/)action\.ya?ml$`)
	mergeRules    = regexp.MustCompile(`(^|/)(CLAUDE|AGENTS|SKILL)\.md$|^plugins/|^\.(claude|cursor|codex|agents)/|^docs/(orders|decisions)/|(rules|rulings)\.md$`)
	mergeProse    = regexp.MustCompile(`^(docs|changelog)/`)
	mergeGate     = regexp.MustCompile(`(?i)^(statusgen|qualgen|drainloop)/|(gate|guard|verif|lint|mutations|sweep)[^/]*$`)
	mergeSecret   = regexp.MustCompile(`(?i)secret|credential|custody|token|signing|signature|cosign|attest|sops|rbac|roster|keychain`)
	mergeBrief    = regexp.MustCompile(`^docs/streams/[^/]+/brief-[^/]+\.md$`)
	mergeRun      = regexp.MustCompile(`^Evidence: docs/streams/([^/]+)/(?:records/|brief-)([0-9]+[a-z]?)[/-]`)
	mergeVersion  = regexp.MustCompile(`(?i)^((chore|build)\((release|deps|pins?)\)|(pin|bump) )`)
)

var mergeKinds = []string{"Evidence", "Versions", "Briefs", "Code", "Workflows", "Rules"}

func (p *mergePull) kind() string {
	paths := p.paths()
	in := func(re *regexp.Regexp) bool { return slices.ContainsFunc(paths, re.MatchString) }
	streams := !slices.ContainsFunc(paths, func(f string) bool {
		return !strings.HasPrefix(f, "docs/streams/") || strings.HasSuffix(f, "/FINDINGS.md") || strings.HasSuffix(f, "/INTAKE.md")
	})
	verifier, _ := deskkit.RoleAppLogin("verifier")
	switch {
	case in(mergeWorkflow):
		return "Workflows"
	case in(mergeRules):
		return "Rules"
	case streams && p.filesWhole() && verifier != "" && deskkit.SameActor(p.Author.login(), verifier):
		return "Evidence"
	case strings.HasPrefix(p.HeadRefName, "release-train/") || mergeVersion.MatchString(p.Title):
		return "Versions"
	case in(mergeBrief) && !slices.ContainsFunc(paths, func(f string) bool { return !mergeProse.MatchString(f) }):
		return "Briefs"
	}
	return "Code"
}

// mark notes why p is risky. An unread part is a reason, too.
func (m *merger) mark(p *mergePull) {
	add := func(why string) {
		if !slices.Contains(p.marks, why) {
			p.marks = append(p.marks, why)
		}
	}
	for _, f := range p.paths() {
		trigger, prose := func(t string) bool { return riskpath.Match(t, f) }, mergeProse.MatchString(f)
		switch {
		case mergeWorkflow.MatchString(f):
			add("changes workflows")
		case mergeRules.MatchString(f):
			add("changes the rules or skills of the agents")
		case !prose && mergeSecret.MatchString(f):
			add("touches credentials or signing")
		case !prose && mergeGate.MatchString(f) || slices.ContainsFunc(deskkit.RiskPathTriggersFor(p.repo), trigger):
			add("changes the checks themselves")
		}
	}
	if !p.filesWhole() {
		add("moves files, or changes more than could be read")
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
	if risk := deskkit.BriefRiskFromBody(p.repo, p.Body); risk.Unverifiable {
		add("belongs to a brief that could not be read here")
	} else if risk.RiskClassed {
		add("belongs to a brief with a risk mark")
	}
	m.markBriefs(p, add)
}

// markBriefs reads the briefs that p changes, as p leaves them.
func (m *merger) markBriefs(p *mergePull, add func(string)) {
	left := mergeBriefs
	for _, f := range p.Files.Nodes {
		if !mergeBrief.MatchString(f.Path) || f.ChangeType == "DELETED" {
			continue
		}
		var got struct{ Object *struct{ Text string } }
		left--
		if left < 0 || m.ask(p.repo, `query($owner:String!,$name:String!,$at:String!){repository(owner:$owner,name:$name){object(expression:$at){...on Blob{text}}}}`,
			map[string]any{"at": p.HeadRefOid + ":" + f.Path}, &got) != nil || got.Object == nil {
			add("changes a brief that was not read here")
			return
		}
		if risk, _, known := deskkit.RiskFromBriefContent(got.Object.Text); risk || !known {
			add("changes a brief with a risk mark")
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

// collect reads the repositories: what is ready, how many wait for which reason, and what is unread.
func (m *merger) collect(repos []string) (ready []*mergePull, waits map[string]int, unread []string) {
	var mu sync.Mutex
	var parts []mergePart
	waits = map[string]int{}
	each(repos, func(repo string) {
		numbers, drafts, err := m.open(repo)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			unread = append(unread, fmt.Sprintf("Could not be read: %s (%v).", repo, err))
			return
		}
		if drafts > 0 {
			waits[whyDraft] += drafts
		}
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
						m.mark(pulls[n])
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
					waits[why]++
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
	return ready, waits, unread
}

// mergeLine makes one safe line of a text that somebody else wrote.
func mergeLine(s string, most int) string {
	r := []rune(strings.Join(strings.Fields(deskkit.StripControl(s)), " "))
	if len(r) > most {
		return string(r[:most-3]) + "..."
	}
	return string(r)
}

func (p *mergePull) sentence() string {
	if run := mergeRun.FindStringSubmatch(p.Title); run != nil {
		return "Record of a verification run of " + run[1] + "/" + run[2]
	}
	return mergeLine(p.Title, 110)
}

// list prints all repositories and returns what can be merged, in the printed order.
func (m *merger) list(repos []string) (ready []*mergePull, blind bool) {
	ready, waits, unread := m.collect(repos)
	repo, kind := "", ""
	for i, p := range ready {
		p.number = i + 1
		if p.repo != repo {
			repo, kind = p.repo, ""
			_, _ = fmt.Fprintf(m.out, "\n%s\n", repo)
		}
		if p.kind() != kind {
			kind = p.kind()
			_, _ = fmt.Fprintf(m.out, "  %s\n", kind)
		}
		sign, why := " ", ""
		if len(p.marks) > 0 {
			sign, why = "!", "\n                 ! "+strings.Join(p.marks, "; ")
		}
		_, _ = fmt.Fprintf(m.out, "  %s%4d  #%-6d %s%s\n", sign, p.number, p.Number, p.sentence(), why)
	}
	if len(ready) == 0 {
		_, _ = fmt.Fprintln(m.out, "Nothing is ready to merge.")
	}
	var lines []string
	for _, why := range slices.SortedFunc(maps.Keys(waits), func(a, b string) int { return cmp.Or(waits[b]-waits[a], strings.Compare(a, b)) }) {
		lines = append(lines, fmt.Sprintf("%d %s", waits[why], why))
	}
	if len(lines) > 0 {
		_, _ = fmt.Fprintf(m.out, "\nWaiting: %s.\n", strings.Join(lines, "; "))
	}
	for _, line := range unread {
		_, _ = fmt.Fprintln(m.out, line)
	}
	return ready, len(unread) > 0
}

// choose reads an answer such as "all except 3 7" or "1 4 6-9 12". A marked one is only taken by its own
// number.
func choose(ready []*mergePull, answer string) ([]*mergePull, error) {
	taken, out := map[int]bool{}, false
	for _, word := range strings.Fields(strings.ReplaceAll(strings.ToLower(answer), ",", " ")) {
		switch word {
		case "and":
			continue
		case "except":
			out = true
			continue
		case "all":
			if out {
				return nil, errors.New("`all` comes before `except`")
			}
			for _, p := range ready {
				if len(p.marks) == 0 {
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
			return nil, fmt.Errorf("%q is no number of this list", mergeLine(word, 20))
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
			return "it is now " + why, nil
		}
		m.mark(now)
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
		message := mergeLine(said.Message, 160)
		switch {
		case status == http.StatusOK && err == nil && said.Merged:
			return "", nil
		case status < 400 || status >= 500:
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
	_, _ = fmt.Fprint(m.out, "\nWhich ones? `all`, `all except 3 7`, or numbers such as `1 4 6-9`.\n"+
		"One marked with ! is only merged if you type its own number, for example `all 12 except 3`.\n")
	var chosen []*mergePull
	for {
		answer := m.question("Enter alone merges nothing: ")
		if answer == "" {
			_, _ = fmt.Fprintln(m.out, "Nothing merged.")
			return code
		}
		var err error
		if chosen, err = choose(ready, answer); err == nil && len(chosen) > 0 {
			break
		} else if err == nil {
			err = errors.New("that names none")
		}
		_, _ = fmt.Fprintf(m.out, "Not understood: %v.\n", err)
	}
	marked := 0
	for _, p := range chosen {
		if len(p.marks) > 0 {
			marked++
		}
	}
	if a := strings.ToLower(m.question(fmt.Sprintf("Merge %d of %d, %d of them marked with !? [y/N] ", len(chosen), len(ready), marked))); a != "y" && a != "yes" {
		_, _ = fmt.Fprintln(m.out, "Nothing merged.")
		return code
	}
	merged, skipped, left := 0, 0, ""
	for i, p := range chosen {
		name := fmt.Sprintf("%s#%d", p.repo, p.Number)
		why, err := m.mergeOne(p)
		if err != nil {
			_, _ = fmt.Fprintf(m.out, "\nStopped at %s: %v. Merged before it: %d. Left out: %d. Not tried: %d.\n%s", name, err, merged, skipped, len(chosen)-i-1, left)
			if errors.Is(err, errUnclear) {
				_, _ = fmt.Fprintf(m.out, "It may or may not be merged. Look at https://github.com/%s/pull/%d before you start again.\n", p.repo, p.Number)
			}
			return deskkit.ExitUnverifiable
		}
		if why != "" {
			left += "  " + name + ": " + why + "\n"
			skipped++
			_, _ = fmt.Fprintf(m.out, "%d/%d  left out  %s\n", i+1, len(chosen), name)
			continue
		}
		merged++
		_, _ = fmt.Fprintf(m.out, "%d/%d  merged    %s\n", i+1, len(chosen), name)
	}
	_, _ = fmt.Fprintf(m.out, "\nMerged: %d. Left out: %d.\n%s", merged, skipped, left)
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
var agentSigns = []string{"DESK_LOOP", "DESK_SESSION", "CLAUDE_SESSION_ID", "CLAUDECODE", "CODEX_SANDBOX", "CODEX_THREAD_ID", "CURSOR_AGENT", "GITHUB_ACTIONS"}

// admitDriver returns a token only to the driver at his own terminal.
func admitDriver() (string, error) {
	for _, key := range agentSigns {
		if os.Getenv(key) != "" {
			return "", deskkit.Refused("this is for the driver's own terminal, and " + key + " is set here")
		}
	}
	token, err := mergeToken()
	if err != nil || token == "" {
		return "", deskkit.Unverifiable("no GitHub login was found; run `gh auth login`", nil)
	}
	var me struct {
		Login, Type string
		ID          int64
	}
	if status, err := (&merger{token: token}).call(http.MethodGet, "/user", nil, &me); err != nil || status != http.StatusOK {
		return "", deskkit.Refused("GitHub does not name a person for this login, so nothing is merged with it")
	}
	if me.Type != "User" || !deskkit.IsBlessAuthorityIDStrict(me.Login, me.ID) {
		return "", deskkit.Refused(mergeLine(me.Login, 40) + " is not the person who merges here (" + deskkit.EnvBlessLogin + " in " + deskkit.ConfigHomePath() + ")")
	}
	return token, nil
}

func newMergeCommand(out, stderr io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "merge [owner/repo ...]",
		Short: "list what the review desk released, and merge what the driver picks",
		Long: "For the driver, in his own terminal and with his own `gh` login. Shows every pull request that is\n" +
			"approved at its current commit, green and free of conflicts, asks which ones to merge, asks once\n" +
			"more, and merges them one by one. Each is read again right before; one that changed is left out.\n" +
			"Without repositories it takes those of the roster. If the input or output is no terminal, it only lists.",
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
	err := validateRepos(repos)
	if len(repos) == 0 {
		if repos = deskkit.AllowedRepos(); len(repos) == 0 {
			err = deskkit.Refused("the roster names no repository (" + deskkit.EnvAllowedRepos + " in " + deskkit.ConfigHomePath() + ")")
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
	m := &merger{token: token, in: bufio.NewReader(os.Stdin), out: out, pause: time.Sleep,
		terminal: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))}
	return m.run(repos)
}
