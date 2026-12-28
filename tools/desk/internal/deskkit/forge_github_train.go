package deskkit

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TrainForge is what the release train (cmd/desktrain) may do on the forge: everything that a
// checked Forge does, and four reads and one write that nothing else needs. The train runs on GitHub
// only, so they are no operations of Forge. ReleaseTrainForge makes the only one.
type TrainForge struct {
	Forge
	hub *GitHubForge
}

// WorkflowRun is one run of a workflow.
type WorkflowRun struct {
	ID         string
	Number     int
	SHA        string
	Status     string // completed, or what it still does
	Conclusion string
	Created    time.Time
	URL        string
}

// WorkflowRuns returns the newest runs of a workflow file that this repository started from main or from
// a pushed tag, newest first. GitHub lists every run of a file of that name, so each of these events is
// asked for by itself. Then other runs cannot crowd them out of the page either.
func (t TrainForge) WorkflowRuns(repo ForgeRepo, workflow string) ([]WorkflowRun, error) {
	wf, err := validateGitHubWorkflow(workflow)
	if err != nil {
		return nil, err
	}
	type run struct {
		ID         int64     `json:"id"`
		RunNumber  int       `json:"run_number"`
		Event      string    `json:"event"`
		HeadBranch string    `json:"head_branch"`
		HeadSHA    string    `json:"head_sha"`
		Status     string    `json:"status"`
		Conclusion string    `json:"conclusion"`
		CreatedAt  time.Time `json:"created_at"`
		HTMLURL    string    `json:"html_url"`
		HeadRepo   struct {
			FullName string `json:"full_name"`
		} `json:"head_repository"`
	}
	var out []WorkflowRun
	for event, branch := range map[string]string{"schedule": "main", "workflow_dispatch": "main", "push": ""} {
		q := url.Values{"event": {event}, "per_page": {"100"}}
		if branch != "" {
			q.Set("branch", branch)
		}
		var page struct {
			WorkflowRuns []run `json:"workflow_runs"`
		}
		if err := t.hub.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/runs?%s", repo.Owner, repo.Name, url.PathEscape(wf), q.Encode()), nil, &page); err != nil {
			return nil, err
		}
		for _, r := range page.WorkflowRuns {
			if r.Event == "" || r.HeadRepo.FullName == "" {
				return nil, Unverifiable("a run of "+wf+" came without what started it or its repository", nil)
			}
			if r.Event != event || branch != "" && r.HeadBranch != branch || !strings.EqualFold(r.HeadRepo.FullName, repo.Slug()) {
				continue
			}
			if r.ID == 0 || r.Status == "" || r.CreatedAt.IsZero() {
				return nil, Unverifiable("a run of "+wf+" came without its id, its state or its time", nil)
			}
			out = append(out, WorkflowRun{ID: strconv.FormatInt(r.ID, 10), Number: r.RunNumber, SHA: r.HeadSHA, Status: r.Status, Conclusion: r.Conclusion, Created: r.CreatedAt, URL: r.HTMLURL})
		}
	}
	slices.SortStableFunc(out, func(a, b WorkflowRun) int { return b.Created.Compare(a.Created) })
	return out, nil
}

// RunNotices returns the messages that the jobs of a run left under title as errors.
func (t TrainForge) RunNotices(repo ForgeRepo, run, title string) ([]string, error) {
	if _, err := strconv.ParseUint(run, 10, 64); err != nil {
		return nil, Unverifiable(fmt.Sprintf("%q is no number of a run", run), nil)
	}
	var jobs struct {
		Jobs []struct {
			ID int64 `json:"id"`
		} `json:"jobs"`
	}
	if err := t.hub.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/runs/%s/jobs?per_page=100", repo.Owner, repo.Name, run), nil, &jobs); err != nil {
		return nil, err
	}
	var out []string
	for _, j := range jobs.Jobs {
		var notes []struct {
			Level   string `json:"annotation_level"`
			Title   string `json:"title"`
			Message string `json:"message"`
		}
		if err := t.hub.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/check-runs/%d/annotations?per_page=100", repo.Owner, repo.Name, j.ID), nil, &notes); err != nil {
			return nil, err
		}
		for _, n := range notes {
			if n.Level == "failure" && n.Title == title {
				out = append(out, n.Message)
			}
		}
	}
	return out, nil
}

// CommitStatusBy returns the newest status that a commit carries under context, and the
// login of the account that posted it. "" means that it carries none.
func (t TrainForge) CommitStatusBy(repo ForgeRepo, sha, context string) (state, by string, err error) {
	for page := 1; page <= forgeMaxCIPages; page++ {
		var all []struct {
			State   string `json:"state"`
			Context string `json:"context"`
			Creator struct {
				Login string `json:"login"`
			} `json:"creator"`
		}
		hdr, err := t.hub.doJSONHeader(http.MethodGet, fmt.Sprintf("/repos/%s/%s/commits/%s/statuses?per_page=100&page=%d", repo.Owner, repo.Name, url.PathEscape(sha), page), nil, &all)
		if err != nil {
			return "", "", err
		}
		for _, s := range all { // the forge lists the newest first
			if s.Context == context {
				return s.State, s.Creator.Login, nil
			}
		}
		if !goesOn(hdr, len(all), 100) {
			return "", "", nil
		}
	}
	return "", "", Unverifiable("the statuses of "+sha+" are too many to read", nil)
}

// MergedWithLabel returns the numbers of the closed pull requests that carry a label, of the
// 100 that changed last.
func (t TrainForge) MergedWithLabel(repo ForgeRepo, label string) ([]int, error) {
	var all []struct {
		Number int `json:"number"`
		Pull   *struct {
			MergedAt string `json:"merged_at"`
		} `json:"pull_request"`
	}
	if err := t.hub.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/issues?state=closed&sort=updated&per_page=100&labels=%s", repo.Owner, repo.Name, url.QueryEscape(label)), nil, &all); err != nil {
		return nil, err
	}
	var out []int
	for _, i := range all {
		if i.Pull != nil && i.Pull.MergedAt != "" {
			out = append(out, i.Number)
		}
	}
	return out, nil
}

// SetIssueBody replaces the text of an issue, after the check that every text passes.
func (t TrainForge) SetIssueBody(repo ForgeRepo, number int, body string) error {
	if err := OutboundCheck(OutboundWrite{Role: trainRole, Repo: repo.Slug(), Kind: OutboundKindIssue, Fields: []OutboundField{{"body", body}}, NumberHint: number}); err != nil {
		return err
	}
	return t.hub.doJSON(http.MethodPatch, fmt.Sprintf("/repos/%s/%s/issues/%d", repo.Owner, repo.Name, number), map[string]any{"body": body}, nil)
}
