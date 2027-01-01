package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// prlookup.go — which pull request belongs to a branch.
//
// The guard used to ask `gh pr view <branch>`. GitHub can refuse a GraphQL request with HTTP 200
// and only {"message": "..."}, and for that `gh pr view` says "no pull requests found", the very
// words it has for a branch without one. So the guard sends the same query itself, through
// `gh api graphql`: that command fails on such a refusal, and "no PR" is only what an answer with
// the repository and its list in it says. It is still one request for each branch.

// prQuery is the query `gh pr view <branch>` sends, cut to the fields the choice needs. The names
// travel as variables, so no character of a branch name means anything to the query.
const prQuery = "query($owner:String!,$repo:String!,$branch:String!){" +
	"repository(owner:$owner,name:$repo){" +
	"pullRequests(headRefName:$branch,first:30,orderBy:{field:CREATED_AT,direction:DESC}){" +
	"nodes{number state headRefName isCrossRepository}}" +
	"defaultBranchRef{name}}}"

// prQueryArgs returns gh's arguments for the lookup. repo is OWNER/REPO, or HOST/OWNER/REPO, which
// `gh --repo` takes as well; without a host gh asks its default one (GH_HOST), as it did before.
func prQueryArgs(repo, branch string) ([]string, error) {
	parts := strings.Split(repo, "/")
	args := []string{"api", "graphql"}
	if len(parts) == 3 && parts[0] != "" {
		args = append(args, "--hostname", parts[0])
		parts = parts[1:]
	}
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("%q is not a repository name of the form [HOST/]OWNER/REPO", repo)
	}
	return append(args, "-f", "owner="+parts[0], "-f", "repo="+parts[1], "-f", "branch="+branch,
		"-f", "query="+prQuery), nil
}

type prNode struct {
	prInfo
	HeadRefName       string `json:"headRefName"`
	IsCrossRepository bool   `json:"isCrossRepository"`
}

// choosePR picks the branch's pull request from the answer to prQuery, by the rule of
// `gh pr view`: an open one before any other, then the newest. One from a fork is not this
// branch's, and a merged or closed one does not count for the default branch. (nil, nil) means
// that GitHub answered and there is none; an answer that does not hold the list is an error.
func choosePR(answer, branch string) (*prInfo, error) {
	var got struct {
		Data struct {
			Repository *struct {
				PullRequests *struct {
					Nodes *[]prNode `json:"nodes"`
				} `json:"pullRequests"`
				DefaultBranchRef struct {
					Name string `json:"name"`
				} `json:"defaultBranchRef"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(answer), &got); err != nil {
		return nil, fmt.Errorf("unparseable answer: %w", err)
	}
	r := got.Data.Repository
	if r == nil || r.PullRequests == nil || r.PullRequests.Nodes == nil {
		return nil, fmt.Errorf("answer holds no list of pull requests")
	}
	var chosen *prInfo
	nameless := false
	for _, n := range *r.PullRequests.Nodes {
		nameless = nameless || n.HeadRefName == ""
		if n.IsCrossRepository || n.HeadRefName != branch {
			continue
		}
		if n.State == "OPEN" {
			return &n.prInfo, nil
		}
		if chosen == nil && branch != r.DefaultBranchRef.Name {
			chosen = &n.prInfo
		}
	}
	if chosen == nil && nameless {
		return nil, fmt.Errorf("answer holds a pull request without its branch")
	}
	return chosen, nil
}
