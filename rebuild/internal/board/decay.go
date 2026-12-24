package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// A branch whose pull request merged or closed no longer claims its brief. Only the forge knows which those are.

const (
	branchPages = 1000
	prWindow    = 10
	branchQuery = `query($owner:String!,$name:String!,$endCursor:String){
  repository(owner:$owner,name:$name){
    refs(refPrefix:"refs/heads/",first:100,after:$endCursor){
      pageInfo{hasNextPage endCursor}
      nodes{name target{oid}
        associatedPullRequests(first:10,orderBy:{field:CREATED_AT,direction:DESC}){
          nodes{number state headRefName headRefOid isCrossRepository
            headRepository{name} headRepositoryOwner{login}}}}}}}`
)

// These are named as they have always been, because an answer of another shape is reported by these names.
type githubBranchPageInfo struct {
	Data struct {
		Repository *struct {
			Refs struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
			} `json:"refs"`
		} `json:"repository"`
	} `json:"data"`
	Errors []json.RawMessage `json:"errors"`
}

type ghBranchPage struct {
	Data struct {
		Repository *struct {
			Refs struct {
				Nodes []ghBranch `json:"nodes"`
			} `json:"refs"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type ghBranch struct {
	Name   string `json:"name"`
	Target *struct {
		Oid string `json:"oid"`
	} `json:"target"`
	AssociatedPullRequests struct {
		Nodes []ghPR `json:"nodes"`
	} `json:"associatedPullRequests"`
}

type ghPR struct {
	Number            int    `json:"number"`
	State             string `json:"state"`
	HeadRefName       string `json:"headRefName"`
	HeadRefOid        string `json:"headRefOid"`
	IsCrossRepository *bool  `json:"isCrossRepository"`
	HeadRepository    *struct {
		Name string `json:"name"`
	} `json:"headRepository"`
	HeadRepositoryOwner *struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
}

// splitRemote reads the host and the project path out of a remote URL, in either spelling.
func splitRemote(raw string) (host, project string) {
	raw = strings.TrimSpace(raw)
	clean := func(p string) string { return strings.TrimSuffix(strings.Trim(p, "/"), ".git") }
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", ""
		}
		return lower(u.Hostname()), clean(u.Path)
	}
	raw = raw[strings.LastIndex(raw, "@")+1:]
	host, project, _ = strings.Cut(raw, ":")
	return lower(host), clean(project)
}

func forgeOf(host string) string {
	for label := range strings.SplitSeq(host, ".") {
		if label == "github" || label == "gitlab" {
			return label
		}
	}
	return ""
}

// live drops the branches whose change is over; unread says why the forge could not tell.
func (v *View) live(branches []string) (live []string, unread string) {
	host, project := splitRemote(v.git.line("remote", "get-url", "origin"))
	read, what := v.deadOnGitLab, "merge-request state over the GitLab REST v4 API"
	if forgeOf(host) != "gitlab" {
		read, what = func() (map[string]bool, error) { return deadOnGitHub(host, project) }, "branch pull-request state through the GitHub GraphQL API"
	}
	dead, err := read()
	if err != nil {
		unread = what + " could not be read: " + err.Error()
		fmt.Fprintf(os.Stderr, "could-not-check: claims not decayed — %s. Open branches of already merged/closed changes are still counted as claims, so they may be consuming their stream's dispatch cap and silently holding its briefs back; regenerate once the forge read is available to release them.\n", unread)
		return branches, unread
	}
	return slices.DeleteFunc(branches, func(b string) bool { return dead[b] }), ""
}

func deadOnGitHub(host, project string) (map[string]bool, error) {
	endpoint, vars := strings.TrimSpace(os.Getenv("GITHUB_GRAPHQL_URL")), dotcomTokens
	enterprise := endpoint == "" && forgeOf(host) == "github" && host != "github.com" && !strings.HasSuffix(host, ".github.com")
	if enterprise {
		endpoint, vars = "https://"+host+"/api/graphql", enterpriseTokens
	} else if endpoint == "" {
		endpoint = "https://api.github.com/graphql"
	}
	token, source := "", ""
	if insideRow() {
		ignored := " (" + strings.Join(vars, " and ") + " are not read there)"
		secret, err := runToken()
		if err != nil {
			return nil, errors.New("could-not-check: " + err.Error() + ignored)
		}
		if enterprise {
			return nil, errors.New("could-not-check: the verifier's run-scoped read-only credential is issued for github.com and is never sent to " + host + ignored)
		}
		token, source = secret, "the verifier's run-scoped read-only credential"
	}
	for _, k := range vars {
		if t := strings.TrimSpace(os.Getenv(k)); t != "" && token == "" {
			token, source = t, k
		}
	}
	switch {
	case token == "" && enterprise:
		return nil, fmt.Errorf("no GitHub API token for %s: set %s (the github.com credential is never sent to another host); the GitHub GraphQL API does not answer unauthenticated reads", host, strings.Join(vars, " or "))
	case token == "":
		return nil, fmt.Errorf("no GitHub API token: set %s (in a workflow, the job's token with pull-requests read); the GitHub GraphQL API does not answer unauthenticated reads", strings.Join(vars, " or "))
	}
	owner, name := "", ""
	for _, slug := range []string{project, strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY"))} {
		if o, n, _ := strings.Cut(slug, "/"); owner == "" && o != "" && n != "" && !strings.Contains(n, "/") {
			owner, name = o, n
		}
	}
	if owner == "" {
		return nil, fmt.Errorf("%s", "no owner/name for the repository: the `origin` remote names none and GITHUB_REPOSITORY is unset")
	}
	listing, err := readBranches(endpoint, token, source, owner, name)
	if err != nil {
		return nil, err
	}
	var pages []ghBranchPage
	if err := json.Unmarshal(listing, &pages); err != nil {
		return nil, fmt.Errorf("parsing the branch pull-request listing: %w", oldNames(err))
	}
	return deadOf(pages, project)
}

// readBranches gives the pages as one JSON list.
func readBranches(endpoint, token, source, owner, name string) ([]byte, error) {
	var pages []json.RawMessage
	var cursor any
	for n := 1; n <= branchPages; n++ {
		ask, err := json.Marshal(map[string]any{"query": branchQuery,
			"variables": map[string]any{"owner": owner, "name": name, "endCursor": cursor}})
		if err != nil {
			return nil, err
		}
		body, err := postQuery(endpoint, token, source, ask)
		if err != nil {
			return nil, fmt.Errorf("page %d: %v", n, err)
		}
		var page githubBranchPageInfo
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("page %d: HTTP 200 but the response did not parse as JSON: %v", n, oldNames(err))
		}
		pages = append(pages, body)
		if len(page.Errors) > 0 || page.Data.Repository == nil || !page.Data.Repository.Refs.PageInfo.HasNextPage {
			return json.Marshal(pages)
		}
		next := page.Data.Repository.Refs.PageInfo.EndCursor
		if next == "" || next == cursor {
			return nil, fmt.Errorf("page %d says more branches follow but gives no new cursor, so the listing cannot be completed", n)
		}
		cursor = next
	}
	return nil, fmt.Errorf("the branch listing was still paging after %d pages (%d branches), so it is not provably complete", branchPages, branchPages*100)
}

func postQuery(endpoint, token, source string, query []byte) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(query))
	if err != nil {
		return nil, fmt.Errorf("HTTP request build failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	status, body, err := ask(req)
	switch {
	case status == 0:
		return nil, fmt.Errorf("HTTP transport error: %v", err)
	case err != nil:
		return nil, fmt.Errorf("HTTP %d but body read failed: %v", status, err)
	case status != http.StatusOK:
		var said struct{ Message string }
		if json.Unmarshal(body, &said) != nil || said.Message == "" {
			said.Message = http.StatusText(status)
		}
		return nil, fmt.Errorf("HTTP %d: %s (credential from %s)", status, said.Message, source)
	}
	return body, nil
}

// ask sends one request. The status is zero when there was no answer at all.
func ask(req *http.Request) (status int, body []byte, err error) {
	countRequest()
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err = io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

func deadOf(pages []ghBranchPage, project string) (map[string]bool, error) {
	dead, unattributed, full := map[string]bool{}, 0, 0
	for i, page := range pages {
		if len(page.Errors) > 0 {
			return nil, fmt.Errorf("the branch pull-request listing returned an error on page %d: %s", i+1, page.Errors[0].Message)
		}
		if page.Data.Repository == nil {
			return nil, fmt.Errorf("the branch pull-request listing returned no repository on page %d", i+1)
		}
		for _, b := range page.Data.Repository.Refs.Nodes {
			over, skipped, clipped := b.over(project)
			unattributed += skipped
			if clipped {
				full++
			}
			if over {
				dead[b.Name] = true
			}
		}
	}
	if unattributed > 0 {
		fmt.Fprintf(os.Stderr, "could-not-check: dead-claim decay skipped %d pull request(s) whose head repository could not be read, so their branches were NOT decayed and may still be consuming their stream's dispatch cap; an unattributable pull request cannot be told from a fork's, and a fork's branch name does not name a branch of this repository\n", unattributed)
	}
	if full > 0 {
		fmt.Fprintf(os.Stderr, "could-not-check: dead-claim decay saw a full window of %d pull requests, none open, on %d branch(es), so those branches were NOT decayed and may still be consuming their stream's dispatch cap; an open pull request older than the window would be invisible to this read\n", prWindow, full)
	}
	return dead, nil
}

// over is whether every change from this branch is finished and the branch has not moved since the newest one.
func (b ghBranch) over(project string) (over bool, unattributed int, clipped bool) {
	name := strings.TrimSpace(b.Name)
	if name == "" || b.Target == nil || strings.TrimSpace(b.Target.Oid) == "" {
		return false, 0, false
	}
	var newest *ghPR
	for i := range b.AssociatedPullRequests.Nodes {
		pr := &b.AssociatedPullRequests.Nodes[i]
		if strings.TrimSpace(pr.HeadRefName) != name {
			continue
		}
		ours, known := pr.from(project)
		switch {
		case !known:
			unattributed++
		case !ours:
		case !in(strings.ToUpper(strings.TrimSpace(pr.State)), "MERGED", "CLOSED"):
			return false, unattributed, false
		case newest == nil:
			newest = pr
		}
	}
	if newest == nil || len(b.AssociatedPullRequests.Nodes) >= prWindow {
		return false, unattributed, newest != nil
	}
	head := strings.TrimSpace(newest.HeadRefOid)
	return head != "" && strings.EqualFold(head, strings.TrimSpace(b.Target.Oid)), unattributed, false
}

// from is whether the pull request's branch is this project's own rather than a fork's.
func (pr *ghPR) from(project string) (ours, known bool) {
	head := ""
	if pr.HeadRepository != nil && pr.HeadRepositoryOwner != nil {
		owner, name := strings.TrimSpace(pr.HeadRepositoryOwner.Login), strings.TrimSpace(pr.HeadRepository.Name)
		if owner != "" && name != "" {
			head = owner + "/" + name
		}
	}
	cross := pr.IsCrossRepository
	switch {
	case cross != nil && *cross, head != "" && project != "" && !strings.EqualFold(head, project):
		return false, true
	case cross != nil, head != "" && project != "":
		return true, true
	}
	return false, false
}
