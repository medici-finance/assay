package main

import (
	"encoding/json"
	"fmt"
	"net/url"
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
//
// The guard relies on GitHub to pick by branch: headRefName must let through only pull requests
// whose head branch has exactly that name, in the same case. That is observed, on one branch of one
// repository (one letter in upper case, or the last letter left off, gave none), not documented. gh
// compares the names in the answer once more; the guard does not. A fork's branch of the same name
// does match, so the answer says which pull requests are from a fork.
const prQuery = "query($owner:String!,$repo:String!,$branch:String!){" +
	"repository(owner:$owner,name:$repo){" +
	"pullRequests(headRefName:$branch,first:30,orderBy:{field:CREATED_AT,direction:DESC}){" +
	"nodes{number state isCrossRepository}}" +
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

// handCheck is the command that the LOOKUP-FAILED notice names. It is a REST read, which GitHub
// refuses with an error status, so that an empty list from it means that there is none.
func handCheck(repo, branch string) string {
	parts := strings.Split(repo, "/")
	host := ""
	if len(parts) == 3 {
		host = " --hostname " + parts[0]
		parts = parts[1:]
	}
	return fmt.Sprintf("gh api%s 'repos/%s/pulls?state=all&head=%s' --jq '.[] | [.number, .state, .merged_at]'",
		host, strings.Join(parts, "/"), url.QueryEscape(parts[0]+":"+branch))
}

type prNode struct {
	prInfo
	IsCrossRepository bool `json:"isCrossRepository"`
}

// choosePR picks the branch's pull request from the answer to prQuery for branch, by the rule of
// `gh pr view`: an open one before any other, then the newest. One from a fork is not this
// branch's, and a merged or closed one does not count for the default branch. (nil, nil) means
// that GitHub answered and there is none; an answer that does not hold the list is an error. One
// without a state is chosen on any branch, for the caller to report: it may be an open one.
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
	for _, n := range *r.PullRequests.Nodes {
		if n.IsCrossRepository {
			continue
		}
		if n.State == "OPEN" {
			return &n.prInfo, nil
		}
		if chosen == nil && (n.State == "" || branch != r.DefaultBranchRef.Name) {
			chosen = &n.prInfo
		}
	}
	return chosen, nil
}
