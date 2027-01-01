package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
)

// unbased says that no change was judged because there is nothing to compare with. The change may
// then be the one that closed a brief, took a ruling or settled a finding, so where the board has any
// of these the answer is no.
func (c *Call) unbased(t *tree.Tree) []tree.Finding {
	named := slices.IndexFunc(rules.Table, func(r tree.Rule) bool { return r.Change && slices.Contains(c.Args, r.ID) })
	if t.Base != nil || len(c.Args) > 0 && named < 0 {
		return nil
	}
	about := decided(t)
	if named >= 0 {
		about = "the rule " + rules.Table[named].ID
	}
	f := tree.Finding{Rule: "no-base", Sev: tree.Notice, Unknown: true,
		Msg: "there is no " + cmp.Or(c.Base, trunk) + " to compare with, so nothing says what this change does: fetch it, or name another base with --base"}
	if about != "" {
		f.Sev, f.Msg = tree.Problem, f.Msg+"; that matters for "+about
	}
	return []tree.Finding{f}
}

// decided names what somebody other than the author stands behind: closures, guarded briefs, rulings
// and the registers.
func decided(t *tree.Tree) string {
	var out []string
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		for _, b := range s.Briefs {
			if b.State.Status.Rank() >= fact.Verified.Rank() || b.Gate == "human" || b.Risk.Any() || b.Ruling != "" {
				out = append(out, string(b.ID))
			}
		}
	}
	for _, r := range slices.Concat(t.Reg.Findings, t.Reg.Decisions) {
		out = append(out, cmp.Or(r.ID, r.Path))
	}
	switch len(out) {
	case 0:
		return ""
	case 1:
		return out[0]
	}
	return fmt.Sprintf("%s and %d more", out[0], len(out)-1)
}

// numbers are the pull requests that --pr names.
func (c *Call) numbers() (out []int, err error) {
	for _, x := range strings.FieldsFunc(c.PRs, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(strings.TrimPrefix(x, "#"))
		if err != nil {
			return nil, fmt.Errorf("%q is not a pull request number", x)
		}
		out = append(out, n)
	}
	return out, nil
}

// proposals are the pull requests under judgement: those the caller names, whose text the forge has,
// and the one this job runs for, whose text the job was given.
func (c *Call) proposals(t *tree.Tree, named []int, online bool) (out []tree.Proposal) {
	texts, unread := map[int][]fact.ID{}, map[int]string{}
	mine, ok, err := c.jobs()
	switch {
	case err != nil:
		unread[mine.pr] = err.Error()
	case ok && len(c.Roots) > 1 && mine.repo != "" && t.Repo != "" && !strings.EqualFold(mine.repo, t.Repo): // of another root
	case ok:
		texts[mine.pr] = forge.Briefs(mine.body)
	}
	if len(named) > 0 {
		f := &tree.Forge{}
		if online {
			f = forge.Load(c.Ctx, forge.Need{Repo: t.Repo, File: c.Snapshot, Merges: named, Workflow: c.Workflow, Now: t.Now})
		}
		for _, n := range named {
			if p := f.PRs[n]; p != nil {
				texts[n] = append(texts[n], p.Briefs...)
				delete(unread, n)
			} else if _, known := texts[n]; !known {
				unread[n] = "the forge was not read"
				if online {
					unread[n] = cmp.Or(f.Missing["change change "+strconv.Itoa(n)], f.Missing["all"], "the forge did not give it")
				}
			}
		}
	}
	for n, names := range texts {
		p := tree.Proposal{PR: n}
		for _, name := range names {
			for part := range strings.SplitSeq(string(name), ",") {
				if id, own := t.Local(strings.TrimSpace(part)); own {
					p.Briefs = append(p.Briefs, id)
				}
			}
		}
		out = append(out, p)
	}
	for n, why := range unread {
		out = append(out, tree.Proposal{PR: n, Unread: why})
	}
	slices.SortFunc(out, func(a, b tree.Proposal) int { return cmp.Compare(a.PR, b.PR) })
	return out
}

type request struct {
	pr         int
	repo, body string
}

// whole reads the text of merge request n. GitLab gives a job the first 2,700 characters, and the
// job's own token may read the rest.
func (c *Call) whole(n string) (string, error) {
	at, project, token := c.env("CI_API_V4_URL"), c.env("CI_MERGE_REQUEST_PROJECT_ID"), c.env("CI_JOB_TOKEN")
	if at == "" || project == "" || token == "" {
		return "", errors.New("it has no address or token to read the rest")
	}
	ctx, stop := context.WithTimeout(c.Ctx, 30*time.Second)
	defer stop()
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, at+"/projects/"+url.PathEscape(project)+"/merge_requests/"+n, nil)
	if err != nil {
		return "", err
	}
	ask.Header.Set("JOB-TOKEN", token)
	// A redirect would carry the token to another address.
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := client.Do(ask)
	if err != nil {
		return "", err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitLab answered %s for the rest", answer.Status)
	}
	var mr struct {
		IID         int
		Description *string
	}
	const most = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(answer.Body, most+1))
	if err == nil && len(raw) > most {
		err = errors.New("it is too long")
	}
	if err == nil {
		err = json.Unmarshal(raw, &mr)
	}
	if err != nil {
		return "", fmt.Errorf("the rest: %w", err)
	}
	if strconv.Itoa(mr.IID) != n || mr.Description == nil {
		return "", errors.New("GitLab answered with something else than the merge request")
	}
	return *mr.Description, nil
}

// jobs is the pull request that this CI job runs for; ok is false when it runs for none.
func (c *Call) jobs() (r request, ok bool, err error) {
	if n := c.env("CI_MERGE_REQUEST_IID"); n != "" {
		r = request{repo: c.env("CI_MERGE_REQUEST_PROJECT_PATH"), body: c.env("CI_MERGE_REQUEST_DESCRIPTION")}
		if r.pr, err = strconv.Atoi(n); err == nil && c.env("CI_MERGE_REQUEST_DESCRIPTION_IS_TRUNCATED") == "true" {
			if r.body, err = c.whole(n); err != nil {
				err = fmt.Errorf("the job was given only the start of it: %w", err)
			}
		}
		return r, true, err
	}
	if !slices.Contains([]string{"pull_request", "pull_request_target"}, c.env("GITHUB_EVENT_NAME")) {
		return r, false, nil
	}
	raw, err := os.ReadFile(c.env("GITHUB_EVENT_PATH"))
	if err != nil {
		return r, true, fmt.Errorf("the event of this job: %w", err)
	}
	var e struct {
		PullRequest struct {
			Number int
			Body   string
		} `json:"pull_request"`
		Repository struct {
			Name string `json:"full_name"`
		}
	}
	if err = json.Unmarshal(raw, &e); err == nil && e.PullRequest.Number == 0 {
		err = errors.New("it names no pull request")
	}
	if err != nil {
		err = fmt.Errorf("the event of this job: %w", err)
	}
	return request{e.PullRequest.Number, e.Repository.Name, e.PullRequest.Body}, true, err
}
