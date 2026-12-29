package deskkit

import (
	"fmt"
	"net/http"
	"strings"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const linkedIssuesQuery = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){pullRequest(number:$number){number closingIssuesReferences(first:100){totalCount nodes{number repository{nameWithOwner}}}}}}`

// LinkedIssues reads the issues that the forge closes with this pull request, as owner/repo#N. An answer
// that is not whole is an error, and so is a wrapper that this package does not know.
func LinkedIssues(f Forge, repo ForgeRepo, number int) ([]string, error) {
	unread := func(err error) error {
		return Unverifiable(fmt.Sprintf("the linked issues of %s#%d could not be read whole", repo.Slug(), number), err)
	}
	outside := func(only string) bool { return only != "" && !strings.EqualFold(only, repo.Slug()) }
	switch g := f.(type) {
	case *readOnlyForge:
		return LinkedIssues(g.inner, repo, number)
	case *outboundForge:
		return LinkedIssues(g.Forge, repo, number)
	case *GitHubForge:
		if outside(g.onlyRepo) {
			return nil, unread(nil)
		}
		var wire struct {
			Data struct {
				Repository struct {
					PullRequest struct {
						Number int
						Linked *struct {
							TotalCount int
							Nodes      []struct {
								Number     int
								Repository struct{ NameWithOwner string }
							}
						} `json:"closingIssuesReferences"`
					}
				}
			}
			Errors []any
		}
		vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}
		if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": linkedIssuesQuery, "variables": vars}, &wire); err != nil {
			return nil, unread(err)
		}
		pr := wire.Data.Repository.PullRequest
		if len(wire.Errors) > 0 || pr.Number != number || pr.Linked == nil || pr.Linked.TotalCount != len(pr.Linked.Nodes) {
			return nil, unread(nil)
		}
		var out []string
		for _, i := range pr.Linked.Nodes {
			if i.Number < 1 || !ValidRepoSlug(i.Repository.NameWithOwner) {
				return nil, unread(nil)
			}
			out = append(out, fmt.Sprintf("%s#%d", i.Repository.NameWithOwner, i.Number))
		}
		return out, nil
	case *GitLabForge:
		if outside(g.onlyRepo) {
			return nil, unread(nil)
		}
		cl, err := g.client()
		if err != nil {
			return nil, unread(err)
		}
		issues, resp, err := cl.MergeRequests.GetIssuesClosedOnMerge(repo.Slug(), int64(number),
			&gitlab.GetIssuesClosedOnMergeOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage}})
		if err == nil {
			err = onlyPage(resp, len(issues), gitlabPerPage)
		}
		if err != nil {
			return nil, unread(err)
		}
		var out []string
		for _, i := range issues {
			if i == nil || i.References == nil || !strings.Contains(i.References.Full, "#") {
				return nil, unread(nil)
			}
			out = append(out, i.References.Full)
		}
		return out, nil
	}
	return nil, unread(nil)
}
