package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type github struct {
	rest
	gitSide
}

// NewGitHub talks to GitHub: baseURL is the REST root (https://api.github.com), gitURL the clone root (https://github.com).
func NewGitHub(baseURL, gitURL string, token TokenSource) Forge {
	return &github{newREST(baseURL), newGit(Site{Kind: GitHub, Git: strings.TrimRight(gitURL, "/")}, token)}
}

func (g *github) call(ctx context.Context, method, path string, in, out any) error {
	tok, err := g.auth(ctx)
	if err != nil {
		return err
	}
	return g.do(ctx, tok, method, path, in, out)
}

func (g *github) Ref(ctx context.Context, repo, branch string) (string, error) {
	if err := g.checkNames(repo, branch); err != nil {
		return "", err
	}
	var got struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	err := g.call(ctx, http.MethodGet, "/repos/"+repo+"/git/ref/heads/"+branch, nil, &got)
	var api *apiError
	if errors.As(err, &api) && api.status == http.StatusNotFound {
		// GitHub also says 404 for a repository this credential cannot see. Only a visible one proves the branch absent.
		return "", g.call(ctx, http.MethodGet, "/repos/"+repo, nil, nil)
	}
	if err != nil {
		return "", err
	}
	if got.Ref != "refs/heads/"+branch || !commitID.MatchString(got.Object.SHA) {
		return "", fmt.Errorf("unexpected answer for ref %s: %q at %q", branch, got.Ref, got.Object.SHA)
	}
	return got.Object.SHA, nil
}

func (g *github) FindPR(ctx context.Context, repo, branch string) (int, error) {
	if err := g.checkNames(repo, branch); err != nil {
		return 0, err
	}
	owner, _, _ := strings.Cut(repo, "/")
	q := url.Values{"head": {owner + ":" + branch}, "state": {"all"}, "per_page": {"100"}}
	var prs []struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Head   struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	if err := g.call(ctx, http.MethodGet, "/repos/"+repo+"/pulls?"+q.Encode(), nil, &prs); err != nil {
		return 0, err
	}
	best := 0 // the open one (there is at most one), else the newest
	for _, pr := range prs {
		if pr.Head.Ref != branch { // GitHub ignores a head filter it does not understand
			continue
		}
		if pr.State == "open" {
			return pr.Number, nil
		}
		best = max(best, pr.Number)
	}
	return best, nil
}

func (g *github) OpenPR(ctx context.Context, repo, branch, title, body string) (int, error) {
	if err := g.checkNames(repo, branch); err != nil {
		return 0, err
	}
	in := map[string]any{"title": title, "body": body, "head": branch, "base": "main", "draft": true}
	var got struct {
		Number int `json:"number"`
	}
	err := g.call(ctx, http.MethodPost, "/repos/"+repo+"/pulls", in, &got)
	var api *apiError
	if errors.As(err, &api) && api.status == http.StatusUnprocessableEntity && strings.Contains(api.text, "already exists") {
		if got.Number, err = g.FindPR(ctx, repo, branch); err != nil {
			return 0, fmt.Errorf("pull request for %s exists but was not found: %v", branch, err)
		}
	}
	if err != nil {
		return 0, err
	}
	if got.Number == 0 {
		return 0, fmt.Errorf("no pull request number for %s", branch)
	}
	return got.Number, nil
}

func (g *github) ClosePR(ctx context.Context, repo string, n int) error {
	if err := g.checkNames(repo, "main"); err != nil {
		return err
	}
	return g.call(ctx, http.MethodPatch, "/repos/"+repo+"/pulls/"+strconv.Itoa(n), map[string]string{"state": "closed"}, nil)
}

func (g *github) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	if err := g.checkNames(repo, "main"); err != nil {
		return false, err
	}
	var got struct {
		State string `json:"state"`
	}
	err := g.call(ctx, http.MethodGet, "/repos/"+repo+"/pulls/"+strconv.Itoa(n), nil, &got)
	return got.State == "open", err
}

func (g *github) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	if err := g.checkNames(repo, "main"); err != nil {
		return false, err
	}
	for page := 1; page <= 50; page++ {
		var got []struct {
			State  string `json:"state"`
			Commit string `json:"commit_id"`
			User   struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := g.call(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d/reviews?per_page=100&page=%d", repo, n, page), nil, &got); err != nil {
			return false, err
		}
		for _, r := range got {
			if r.State == "APPROVED" && r.Commit == sha && strings.EqualFold(r.User.Login, login) {
				return true, nil
			}
		}
		if len(got) < 100 {
			return false, nil
		}
	}
	return false, fmt.Errorf("pull request %d has too many reviews to read", n)
}

func (g *github) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	if err := g.checkNames(repo, "main"); err != nil {
		return err
	}
	in := map[string]string{"event": "APPROVE", "commit_id": sha, "body": body}
	return g.call(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls/%d/reviews", repo, n), in, nil)
}

func (g *github) OpenPRs(ctx context.Context, repo string) (all []PR, err error) {
	if err := g.checkNames(repo, "main"); err != nil {
		return nil, err
	}
	for page := 1; page <= 50; page++ {
		var prs []struct {
			PR
			Head struct {
				Repo struct {
					Name string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
		}
		if err := g.call(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls?state=open&per_page=100&page=%d", repo, page), nil, &prs); err != nil {
			return nil, err
		}
		for _, p := range prs {
			if strings.EqualFold(p.Head.Repo.Name, repo) { // a stranger's fork must not speak for a brief
				all = append(all, p.PR)
			}
		}
		if len(prs) < 100 {
			return all, nil
		}
	}
	return nil, errors.New("more than 5000 open pull requests")
}
