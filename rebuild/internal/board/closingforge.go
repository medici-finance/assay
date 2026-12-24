package board

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Where the auto-flip reads pull requests: GitHub through gh, GitLab through deskread.

type closingPull struct {
	Number   int    `json:"number"`
	MergedAt string `json:"merged_at"`
	Merge    string `json:"merge_commit_sha"`
	Head     struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

// broughtBy finds the merged pull request a commit came with: as its merge or head commit, else as one on its branch.
func broughtBy(sha string, pulls []closingPull, branch func(n int) ([]string, error)) (int, error) {
	pulls = slices.DeleteFunc(pulls, func(p closingPull) bool { return p.MergedAt == "" })
	for _, p := range pulls {
		if strings.EqualFold(p.Merge, sha) || strings.EqualFold(p.Head.SHA, sha) {
			return p.Number, nil
		}
	}
	for _, p := range pulls {
		commits, err := branch(p.Number)
		if err != nil {
			return 0, err
		}
		if slices.ContainsFunc(commits, func(c string) bool { return strings.EqualFold(c, sha) }) {
			return p.Number, nil
		}
	}
	return 0, nil
}

func (p *deliveredPull) list(n, changed int, body string) error {
	if len(p.files) != changed {
		return fmt.Errorf("PR #%d reports %d changed files but %d were listed — refusing to judge a truncated file list", n, changed, len(p.files))
	}
	p.readBody(body)
	return nil
}

// githubClosing uses the token given, or without one whatever gh finds.
type githubClosing struct{ token string }

func (g githubClosing) gh(args ...string) *exec.Cmd {
	if g.token == "" || insideRow() {
		return gh(args...)
	}
	return ghWith(g.token, args...)
}

// at is the repository as gh takes it: a token given is only for github.com.
func (g githubClosing) at(repo string) string {
	if g.token == "" {
		return repo
	}
	return "github.com/" + repo
}

// ask runs gh and decodes its answer; what names the read in both failures.
func (g githubClosing) ask(run, decode string, into any, args ...string) error {
	out, err := g.gh(args...).Output()
	if err != nil {
		return fmt.Errorf("gh %s: %w", run, err)
	}
	if err := json.Unmarshal(out, into); err != nil {
		return fmt.Errorf("unmarshal %s: %w", decode, oldNames(err))
	}
	return nil
}

func (g githubClosing) mergedWith(repo, sha string) (int, error) {
	var pulls []closingPull
	at := "commits/" + sha + "/pulls"
	if err := g.ask("api "+at, at, &pulls, "api", "repos/"+repo+"/"+at); err != nil {
		return 0, err
	}
	return broughtBy(sha, pulls, func(n int) (shas []string, err error) {
		var commits []struct {
			SHA string `json:"sha"`
		}
		at := fmt.Sprintf("pulls/%d/commits", n)
		err = g.ask("api "+at, at, &commits, "api", "--paginate", "repos/"+repo+"/"+at)
		for _, c := range commits {
			shas = append(shas, c.SHA)
		}
		return shas, err
	})
}

func (g githubClosing) naming(repo, brief string) (all []int, err error) {
	var rows []struct {
		Number int `json:"number"`
	}
	err = g.ask("pr list --search Brief: "+brief, "PR search for "+brief, &rows, "pr", "list", "--repo", g.at(repo), "--state", "merged",
		"--search", fmt.Sprintf("%q in:body", "Brief: "+brief), "--limit", "100", "--json", "number")
	for _, r := range rows {
		all = append(all, r.Number)
	}
	return all, err
}

func (g githubClosing) readShape(repo string, n int, p *deliveredPull) error {
	at := fmt.Sprintf("pulls/%d", n)
	type ghPRSummaryJSON struct {
		Body    string `json:"body"`
		Changed int    `json:"changed_files"`
		Merge   string `json:"merge_commit_sha"`
		Commits int    `json:"commits"`
		Head    struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref  string `json:"ref"`
			Repo struct {
				Trunk string `json:"default_branch"`
			} `json:"repo"`
		} `json:"base"`
	}
	var sum ghPRSummaryJSON
	if err := g.ask("api "+at, fmt.Sprintf("PR %d", n), &sum, "api", "repos/"+repo+"/"+at); err != nil {
		return err
	}
	out, err := g.gh("api", "--paginate", "repos/"+repo+"/"+at+"/files?per_page=100", "--jq",
		`.[] | [.filename, (.previous_filename // ""), .patch] | @json`).Output()
	if err != nil {
		return fmt.Errorf("gh api %s/files: %w", at, err)
	}
	p.patches = map[string]string{}
	for line := range strings.SplitSeq(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		var e []*string
		if json.Unmarshal([]byte(line), &e) != nil || len(e) < 2 || len(e) > 3 || e[0] == nil || *e[0] == "" || e[1] == nil {
			return fmt.Errorf("PR #%d file listing line %q is not a [filename, previous_filename, patch] entry", n, line)
		}
		p.files = append(p.files, *e[0])
		if *e[1] != "" {
			p.was = append(p.was, *e[1])
		}
		if len(e) == 3 && e[2] != nil {
			p.patches[*e[0]] = *e[2]
		}
	}
	if err := p.list(n, sum.Changed, sum.Body); err != nil {
		return err
	}
	if p.base, p.trunk = sum.Base.Ref, sum.Base.Repo.Trunk; p.base == "" || p.trunk == "" {
		return fmt.Errorf("PR #%d reports no base branch (%q) or default branch (%q)", n, p.base, p.trunk)
	}
	p.merge, p.tip, p.commits = sum.Merge, sum.Head.SHA, sum.Commits
	g.readHeads(repo, p.tip, p)
	return nil
}

// readHeads fetches the board files as the pull request left them, when it touched nothing but board files.
func (g githubClosing) readHeads(repo, sha string, p *deliveredPull) {
	if sha == "" || len(p.was) > 0 {
		return
	}
	var want []string
	for _, f := range p.files {
		switch {
		case f == "STATUS.md", isOutcomeRecord(f):
		case isBoardFile(f, "README.md"), isBoardFile(f, "brief-*.md"):
			want = append(want, f)
		default:
			return
		}
	}
	p.heads = map[string]string{}
	for _, f := range want {
		parts := strings.Split(f, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		out, err := g.gh("api", "-H", "Accept: application/vnd.github.raw+json",
			"repos/"+repo+"/contents/"+strings.Join(parts, "/")+"?ref="+sha).Output()
		if err == nil {
			p.heads[f] = string(out)
		}
	}
}

func (g githubClosing) readReviews(repo string, n int, p *deliveredPull) error {
	type ghPRHead struct {
		OID      string `json:"headRefOid"`
		State    string `json:"state"`
		MergedAt string `json:"mergedAt"`
	}
	var head ghPRHead
	id := fmt.Sprint(n)
	if err := g.ask("pr view "+id, "PR "+id+" head", &head, "pr", "view", id, "--repo", g.at(repo), "--json", "headRefOid,state,mergedAt"); err != nil {
		return err
	}
	type ghRESTReview struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		State string `json:"state"`
		SHA   string `json:"commit_id"`
	}
	var reviews []ghRESTReview
	at := "pulls/" + id + "/reviews"
	if err := g.ask("api "+at, "PR "+id+" reviews", &reviews, "api", "--paginate", "repos/"+repo+"/"+at); err != nil {
		return err
	}
	p.merged, p.head = head.State == "MERGED" && head.MergedAt != "", head.OID
	p.mergedAt, _ = time.Parse(time.RFC3339, head.MergedAt)
	for _, r := range reviews {
		p.reviews = append(p.reviews, pullReview{login: r.User.Login, sha: r.SHA, approved: r.State == "APPROVED"})
	}
	return nil
}

func (g githubClosing) bodyEdited(repo string, n int) (at time.Time, err error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return at, fmt.Errorf("repo %q is not <owner>/<name>", repo)
	}
	var got struct {
		Data struct {
			Repository *struct {
				PullRequest *struct {
					LastEditedAt *string `json:"lastEditedAt"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	what := fmt.Sprintf("lastEditedAt of PR %d", n)
	if err := g.ask("api graphql "+what, what, &got, "api", "graphql",
		"-f", "query=query($o:String!,$r:String!,$n:Int!){repository(owner:$o,name:$r){pullRequest(number:$n){lastEditedAt}}}",
		"-f", "o="+owner, "-f", "r="+name, "-F", fmt.Sprintf("n=%d", n)); err != nil {
		return at, err
	}
	switch r := got.Data.Repository; {
	case r == nil || r.PullRequest == nil:
		return at, fmt.Errorf("GraphQL returned no pull request #%d", n)
	case r.PullRequest.LastEditedAt == nil:
		return at, nil
	default:
		if at, err = time.Parse(time.RFC3339, *r.PullRequest.LastEditedAt); err != nil {
			return time.Time{}, fmt.Errorf("PR %d lastEditedAt: %w", n, err)
		}
		return at, nil
	}
}

type gitlabClosing struct{}

type deskreadChange struct {
	Merged   bool   `json:"merged"`
	MergedAt string `json:"mergedAt"`
	Merge    string `json:"mergeCommitSha"`
	Head     string `json:"headSha"`
	Base     string `json:"baseRef"`
	Body     string `json:"body"`
	Draft    bool   `json:"draft"`
}

type deskreadChangeCommits struct {
	Complete *bool    `json:"complete"`
	SHAs     []string `json:"shas"`
}

type deskreadChangeFiles struct {
	Complete *bool `json:"complete"`
	Changed  int   `json:"changedFiles"`
	Files    []struct {
		Name        string `json:"filename"`
		Status      string `json:"status"`
		Was         string `json:"previousFilename"`
		Patch       string `json:"patch"`
		PatchAbsent bool   `json:"patchAbsent"`
	} `json:"files"`
}

type gitlabItem struct {
	Repo    string                 `json:"repo"`
	Number  int                    `json:"number"`
	Change  *deskreadChange        `json:"change"`
	Commits *deskreadChangeCommits `json:"changeCommits"`
	Files   *deskreadChangeFiles   `json:"changeFiles"`
	Reviews *[]struct {
		Login string `json:"authorLogin"`
		State string `json:"state"`
		Body  string `json:"body"`
	} `json:"reviews"`
	Trust *struct {
		Complete     bool   `json:"complete"`
		EditedAt     string `json:"bodyEditedAt"`
		HistoryKnown bool   `json:"bodyHistoryKnown"`
	} `json:"trust"`
}

// item reads one side of a merge request; lacking says what the answer must carry.
func (gitlabClosing) item(kind, repo string, n int, has func(gitlabItem) bool, lacking string) (gitlabItem, error) {
	target := fmt.Sprintf("%s#%d", repo, n)
	i, err := deskread(repo, n, func(i gitlabItem) bool { return i.Repo == repo && i.Number == n }, kind, "--change", target)
	if err == nil && !has(i) {
		err = fmt.Errorf("deskread %s --change %s: could-not-check: the item carries no %s", kind, target, lacking)
	}
	return i, err
}

func (g gitlabClosing) change(repo string, n int) (gitlabItem, error) {
	return g.item("change", repo, n, func(i gitlabItem) bool { return i.Change != nil }, "change record")
}

type gitlabRepo struct {
	Repo    string `json:"repo"`
	Trunk   string `json:"defaultBranch"`
	Changes *[]int `json:"commitChanges"`
}

func (g gitlabClosing) mergedWith(repo, sha string) (int, error) {
	e, err := deskread(repo, 0, func(e gitlabRepo) bool { return e.Repo == repo }, "commit-changes", "--repo", repo, "--sha", sha)
	if err != nil {
		return 0, err
	}
	if e.Changes == nil {
		return 0, fmt.Errorf("deskread commit-changes --repo %s --sha %s: could-not-check: the entry carries no change list", repo, sha)
	}
	var pulls []closingPull
	for _, n := range *e.Changes {
		i, err := g.change(repo, n)
		if err != nil {
			return 0, err
		}
		p := closingPull{Number: n, Merge: i.Change.Merge}
		p.Head.SHA = i.Change.Head
		if i.Change.Merged {
			if p.MergedAt = i.Change.MergedAt; p.MergedAt == "" {
				return 0, fmt.Errorf("MR !%d is reported merged with no merge time — could-not-check, never an unmerged candidate", n)
			}
		}
		pulls = append(pulls, p)
	}
	return broughtBy(sha, pulls, func(n int) ([]string, error) {
		i, err := g.item("change-commits", repo, n, func(i gitlabItem) bool { return i.Commits != nil && i.Commits.Complete != nil },
			"commit list or no completeness field")
		if err != nil {
			return nil, err
		}
		if !*i.Commits.Complete {
			return nil, fmt.Errorf("MR !%d's commit list stopped at its page bound — could-not-check, never \"the commit was not introduced\"", n)
		}
		return i.Commits.SHAs, nil
	})
}

func (g gitlabClosing) readShape(repo string, n int, p *deliveredPull) error {
	c, err := g.change(repo, n)
	if err != nil {
		return err
	}
	i, err := g.item("change-files", repo, n, func(i gitlabItem) bool { return i.Files != nil && i.Files.Complete != nil },
		"file list or no completeness field")
	if err != nil {
		return err
	}
	if !*i.Files.Complete {
		return fmt.Errorf("MR !%d reports %d changed files but the list is truncated — refusing to judge a truncated file list", n, i.Files.Changed)
	}
	p.patches = map[string]string{}
	for _, f := range i.Files.Files {
		if f.Name == "" {
			return fmt.Errorf("MR !%d lists a changed file with no path", n)
		}
		p.files = append(p.files, f.Name)
		if f.Was != "" {
			p.was = append(p.was, f.Was)
		}
		if !f.PatchAbsent {
			p.patches[f.Name] = f.Patch
		}
	}
	if err := p.list(n, i.Files.Changed, c.Change.Body); err != nil {
		return err
	}
	e, err := deskread(repo, 0, func(e gitlabRepo) bool { return e.Repo == repo }, "default-branch", "--repo", repo)
	if err != nil {
		return err
	}
	if p.base, p.trunk = c.Change.Base, e.Trunk; p.base == "" || p.trunk == "" {
		return fmt.Errorf("MR !%d reports no target branch (%q) or default branch (%q)", n, p.base, p.trunk)
	}
	return nil
}

// readReviews keeps bare approvals and approving notes apart; a later request for changes takes that person's notes back.
func (g gitlabClosing) readReviews(repo string, n int, p *deliveredPull) error {
	c, err := g.change(repo, n)
	if err != nil {
		return err
	}
	i, err := g.item("reviews", repo, n, func(i gitlabItem) bool { return i.Reviews != nil }, "review list")
	if err != nil {
		return err
	}
	p.merged, p.head = c.Change.Merged && c.Change.MergedAt != "", c.Change.Head
	p.mergedAt, _ = time.Parse(time.RFC3339, c.Change.MergedAt)
	for _, r := range *i.Reviews {
		switch {
		case r.Login == "":
		case r.State == "APPROVED":
			p.reviews = append(p.reviews, pullReview{login: r.Login, body: r.Body, approved: r.Body == ""})
		case r.State == "CHANGES_REQUESTED" && r.Body != "":
			p.reviews = slices.DeleteFunc(p.reviews, func(was pullReview) bool { return !was.approved && strings.EqualFold(was.login, r.Login) })
		}
	}
	return nil
}

func (gitlabClosing) naming(repo, brief string) (all []int, err error) {
	what := "deskread changes --repo " + repo + " --state merged"
	bad := func(format string, a ...any) ([]int, error) {
		return nil, fmt.Errorf(what+": could-not-check: "+format, a...)
	}
	out, runErr := runDeskread("changes", "--repo", repo, "--state", "merged")
	var a deskAnswer[struct {
		Repo       string         `json:"repo"`
		Changes    *[]forgeChange `json:"changes"`
		Incomplete *bool          `json:"incomplete"`
		PageCap    int            `json:"pageCap"`
	}]
	if err := json.Unmarshal(out, &a); err != nil {
		if runErr != nil {
			return bad("%v", runErr)
		}
		return nil, fmt.Errorf("parsing the %s envelope: %w", what, a.oldNames(err, "deskreadChangesEnvelope", ""))
	}
	if a.Schema != 1 || a.Kind != "changes" {
		return bad("envelope schema %d kind %q, this build understands schema 1 kind \"changes\"", a.Schema, a.Kind)
	}
	for _, p := range a.Partial {
		if p.Repo == repo {
			return bad("%s", p.Reason)
		}
	}
	for _, r := range a.Repos {
		switch {
		case r.Repo != repo:
			continue
		case r.Changes == nil || r.Incomplete == nil:
			return bad("the entry carries no change list or no completeness field")
		case *r.Incomplete:
			return bad("the list stopped at its %d-page bound, so a merge request naming %s may be unlisted", r.PageCap, brief)
		}
		for _, c := range *r.Changes {
			if strings.Contains(c.Body, "Brief: "+brief) {
				all = append(all, c.Number)
			}
		}
		return all, nil
	}
	if runErr != nil {
		return bad("%v", runErr)
	}
	return bad("the envelope returned no result and no reason for this repo")
}

func (g gitlabClosing) bodyEdited(repo string, n int) (at time.Time, err error) {
	i, err := g.item("change-trust", repo, n, func(i gitlabItem) bool { return i.Trust != nil }, "trust payload")
	switch {
	case err != nil:
		return at, err
	case !i.Trust.Complete:
		return at, fmt.Errorf("MR !%d's activity read stopped at its page bound — its last description edit is unknown", n)
	case i.Trust.EditedAt == "" && !i.Trust.HistoryKnown:
		return at, fmt.Errorf("MR !%d: the forge reported no description-edit history — unknown, never \"never edited\"", n)
	case i.Trust.EditedAt == "":
		return at, nil
	}
	if at, err = time.Parse(time.RFC3339Nano, i.Trust.EditedAt); err != nil {
		return time.Time{}, fmt.Errorf("MR !%d: bad bodyEditedAt %q: %w", n, i.Trust.EditedAt, err)
	}
	return at, nil
}
