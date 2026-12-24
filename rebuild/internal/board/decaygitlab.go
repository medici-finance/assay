package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const mrPages, mrsPerPage = 10, 100

// gitlabMR is a merge request; one without project ids cannot be told from a fork's.
type gitlabMR struct {
	SourceBranch    string `json:"source_branch"`
	State           string `json:"state"`
	SourceProjectID int    `json:"source_project_id"`
	TargetProjectID int    `json:"target_project_id"`
}

// gitlabTokens are the credentials the reader takes, and the header each goes in.
var gitlabTokens = [][2]string{{"STATUSGEN_GITLAB_TOKEN", "PRIVATE-TOKEN"}, {"GITLAB_TOKEN", "PRIVATE-TOKEN"}, {"CI_JOB_TOKEN", "JOB-TOKEN"}}

// deadOnGitLab are the branches whose merge request is merged or closed.
func (v *View) deadOnGitLab() (map[string]bool, error) {
	env := func(name string) string { return strings.TrimSpace(os.Getenv(name)) }
	base, project := strings.TrimRight(env("CI_API_V4_URL"), "/"), env("CI_PROJECT_ID")
	origin := v.git.line("remote", "get-url", "origin")
	host, path := splitRemote(origin)
	if base == "" {
		if host == "" {
			return nil, errors.New("CI_API_V4_URL is unset and no host could be read from the `origin` remote: " + shownRemote(origin))
		}
		base = "https://" + host + "/api/v4"
	}
	if project == "" {
		if path == "" {
			return nil, errors.New("CI_PROJECT_ID is unset and no project path could be read from the `origin` remote: " + shownRemote(origin))
		}
		project = url.PathEscape(path)
	}
	var token, header, source string
	for _, t := range gitlabTokens {
		if token = env(t[0]); token != "" {
			source, header = t[0], t[1]
			break
		}
	}
	if token == "" {
		return nil, errors.New("no GitLab API token in the environment — set STATUSGEN_GITLAB_TOKEN (or GITLAB_TOKEN) to a token with the read_api scope, or run inside a pipeline where CI_JOB_TOKEN is defined")
	}
	own, _ := strconv.Atoi(project)
	dead, unattributed := map[string]bool{}, 0
	for page := 1; page <= mrPages; page++ {
		batch, err := readMergeRequests(fmt.Sprintf("%s/projects/%s/merge_requests?state=all&per_page=%d&page=%d&order_by=updated_at",
			base, project, mrsPerPage, page), header, token, source)
		if err != nil {
			return nil, err
		}
		for _, mr := range batch {
			from, into, name := mr.SourceProjectID, mr.TargetProjectID, strings.TrimSpace(mr.SourceBranch)
			switch {
			case name == "":
			case from == 0 || into == 0:
				unattributed++
			case from == into && (own <= 0 || into == own) && in(lower(mr.State), "merged", "closed"):
				dead[name] = true
			}
		}
		if len(batch) < mrsPerPage {
			break
		}
		if page == mrPages {
			fmt.Fprintf(os.Stderr, "could-not-check: dead-claim decay listed only the first %d merge requests (page cap %d x %d reached, ordered by most-recently-updated); older merged/closed merge requests were not examined and their branches may still be consuming their stream's dispatch cap\n", mrsPerPage*mrPages, mrPages, mrsPerPage)
		}
	}
	if unattributed > 0 {
		fmt.Fprintf(os.Stderr, "could-not-check: dead-claim decay skipped %d merge request(s) whose source/target project could not be read, so their branches were NOT decayed and may still be consuming their stream's dispatch cap; an unattributable merge request cannot be told from a fork's, and a fork's branch name does not name a branch of this project\n", unattributed)
	}
	return dead, nil
}

func readMergeRequests(address, header, token, source string) (batch []gitlabMR, err error) {
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("GitLab API request build failed: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set(header, token)
	status, body, err := ask(req)
	switch {
	case status == 0:
		return nil, fmt.Errorf("GitLab API transport error: %v", err)
	case err != nil:
		return nil, fmt.Errorf("GitLab API HTTP %d: reading the response body failed: %v", status, err)
	case status != http.StatusOK:
		said := strings.TrimSpace(string(body))
		return nil, fmt.Errorf("GitLab API HTTP %d listing merge requests (credential from %s): %s", status, source, said[:min(len(said), 200)])
	}
	if err := json.Unmarshal(body, &batch); err != nil {
		return nil, fmt.Errorf("GitLab API HTTP 200 but the response did not parse as a merge-request list: %v", oldNames(err))
	}
	return batch, nil
}
