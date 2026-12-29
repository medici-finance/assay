package deskkit

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const linkedIssuesQuery = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){pullRequest(number:$number){number closingIssuesReferences(first:100){totalCount nodes{number repository{nameWithOwner}}}}}}`

// gitlabIssuePath is where the page of a project's issue is: /-/issues/N, /-/work_items/N on newer
// servers, /issues/N on older ones. An item of a group is under /groups/ and is of no project.
var gitlabIssuePath = regexp.MustCompile(`^(\.?\w[\w.-]*(?:/\.?\w[\w.-]*)+)/(?:-/issues|-/work_items|issues)/([1-9][0-9]*)$`)

// gitlabIssueName is i as owner/repo#N, "" when i does not say it. closes_issues sends no references
// (neither its documentation nor its source has them), so the web_url has to tell the project.
func gitlabIssueName(api *url.URL, i *gitlab.Issue) string {
	if i == nil {
		return ""
	}
	page, err := url.Parse(i.WebURL)
	if err != nil || !strings.EqualFold(page.Host, api.Host) {
		return ""
	}
	path := strings.TrimPrefix(page.Path, strings.TrimSuffix(api.Path, "api/v4/"))
	m := gitlabIssuePath.FindStringSubmatch(path)
	if m == nil || strings.HasPrefix(path, "groups/") || m[2] != strconv.FormatInt(i.IID, 10) {
		return ""
	}
	name := m[1] + "#" + m[2]
	if i.References != nil && !strings.EqualFold(i.References.Full, name) {
		return ""
	}
	return name
}

// LinkedIssues reads the issues that the forge closes with this pull request, as owner/repo#N. An answer
// that says of itself that it is not whole is an error, and so are an issue without a readable name and a
// wrapper that this package does not know. GitLab leaves out issues that the account may not see and
// says nothing about them, so nobody can tell that from here.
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
			name := gitlabIssueName(cl.BaseURL(), i)
			if name == "" {
				return nil, unread(nil)
			}
			out = append(out, name)
		}
		return out, nil
	}
	return nil, unread(nil)
}
