package deskkit

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const (
	// GitLab says it at /projects/:id/repository/commits/:sha/signature. Nothing here reads that.
	gitlabNoSignature    = "whether it is signed was not read from GitLab"
	gitlabMaxCommitMRs   = 25 // pages of gitlabPerPage
	gitlabDeletedAccount = "ghost"
)

var gitlabPrivateAddressRe = regexp.MustCompile(`^([0-9]+)-[^@]+@users\.noreply\.(.+)$`)

func (g *GitLabForge) readCommits(repo ForgeRepo, shas []string, parallel int) []CommitRead {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return commitFailures(shas, Refused("this read serves only "+g.onlyRepo+"; "+repo.Slug()+" is another repository"))
	}
	cl, err := g.client()
	if err != nil {
		return commitFailures(shas, err)
	}
	// GitLab answers an account that may not see merge requests with an empty list, not with a refusal.
	mayList := sync.OnceValue(func() error {
		_, _, err := cl.MergeRequests.ListProjectMergeRequests(repo.Slug(), &gitlab.ListProjectMergeRequestsOptions{ListOptions: gitlab.ListOptions{PerPage: 1}})
		return g.mapErr(http.MethodGet, "/projects/"+g.projectPath(repo)+"/merge_requests", err)
	})
	made := make([]*gitlab.Commit, len(shas))
	out := readEachCommit(repo, shas, parallel, nil, func(i int) (r CommitRead) {
		made[i], r = g.readCommit(cl, repo, shas[i], mayList)
		return r
	})
	types := newGitlabTypeCache(g, cl)
	for i, c := range made { // one after the other: the accounts found are kept in g
		if out[i].Err == nil {
			out[i].CommitAccounts = g.commitAccounts(cl, c)
			for k := range out[i].Changes {
				out[i].Changes[k].Author = types.resolve(out[i].Changes[k].Author)
			}
		}
	}
	return out
}

func (g *GitLabForge) readCommit(cl *gitlab.Client, repo ForgeRepo, sha string, mayList func() error) (*gitlab.Commit, CommitRead) {
	lost := func(why string, cause error) (*gitlab.Commit, CommitRead) {
		return nil, CommitRead{Err: Unverifiable(fmt.Sprintf("could-not-check: commit %s of %s: %s", sha, repo.Slug(), why), cause)}
	}
	at := fmt.Sprintf("/projects/%s/repository/commits/%s", g.projectPath(repo), sha)
	c, _, err := cl.Commits.GetCommit(repo.Slug(), sha, nil)
	switch {
	case err != nil:
		return lost("the read failed", g.mapErr(http.MethodGet, at, err))
	case c == nil || !strings.EqualFold(c.ID, sha):
		return lost("the forge answered for another commit", nil)
	case c.ProjectID <= 0:
		return lost("the forge does not say which project it is of", nil)
	}
	out := CommitRead{Changes: []CommitChange{}}
	list, err := g.commitMergeRequests(cl, repo, sha)
	if err != nil {
		return lost("the merge requests that carry it were not read", err)
	}
	for _, mr := range list {
		change, why := gitlabCommitChange(mr, c)
		if why != "" {
			return lost(why, nil)
		}
		out.Changes = append(out.Changes, change)
	}
	if len(out.Changes) == 0 {
		if err := mayList(); err != nil {
			return lost("the forge names no merge request that carries it, and this account may not list them", err)
		}
	}
	return c, out
}

// commitMergeRequests is every merge request that carries sha. The library's own call takes no page.
func (g *GitLabForge) commitMergeRequests(cl *gitlab.Client, repo ForgeRepo, sha string) (all []*gitlab.BasicMergeRequest, err error) {
	at := fmt.Sprintf("/projects/%s/repository/commits/%s/merge_requests", g.projectPath(repo), url.PathEscape(sha))
	var read listRead
	for page := int64(1); page <= gitlabMaxCommitMRs; page++ {
		req, err := cl.NewRequest(http.MethodGet, strings.TrimPrefix(at, "/"), &gitlab.ListOptions{PerPage: gitlabPerPage, Page: page}, nil)
		if err != nil {
			return nil, Unverifiable("cannot build GET "+at, err)
		}
		var list []*gitlab.BasicMergeRequest
		resp, err := cl.Do(req, &list)
		if err != nil {
			return nil, g.mapErr(http.MethodGet, at, err)
		}
		if list == nil {
			return nil, Unverifiable("could-not-check: GET "+at+" answered without a list", nil)
		}
		all = append(all, list...)
		if last, err := read.ends(resp, len(list), gitlabPerPage); last || err != nil {
			return all, err
		}
	}
	return nil, cut(false)
}

// gitlabCommitChange is one merge request that carries c, or why it cannot be used.
func gitlabCommitChange(mr *gitlab.BasicMergeRequest, c *gitlab.Commit) (out CommitChange, why string) {
	if mr == nil || mr.IID <= 0 {
		return out, "the forge gave a merge request that carries it without its number"
	}
	name := "!" + strconv.FormatInt(mr.IID, 10) + ", which carries it, "
	switch {
	case mr.TargetProjectID != c.ProjectID:
		return out, name + "is not known to be of this project"
	case mr.Author == nil || mr.Author.ID <= 0 || mr.Author.Username == "" || mr.Author.Username == gitlabDeletedAccount:
		return out, name + "does not name the account that opened it"
	case mr.Imported:
		return out, name + "was imported, so who opened it is the word of the import"
	}
	merged := mr.State == "merged"
	switch {
	case !merged && mr.State != "opened" && mr.State != "closed": // "locked": a merge that runs or is stuck
		return out, name + "is neither open, closed nor merged"
	case !merged && (strings.EqualFold(mr.SquashCommitSHA, c.ID) || strings.EqualFold(mr.MergeCommitSHA, c.ID)):
		return out, name + "says that this commit merged it, and also that it is not merged"
	}
	out = CommitChange{Number: int(mr.IID), Author: gitlabAccount(mr.Author.ID, mr.Author.Username)}
	if merged {
		out.MergeCommitSHA = gitlabMergeCommitSHA(mr.State, mr.MergeCommitSHA, mr.SquashCommitSHA)
		if strings.EqualFold(mr.SquashCommitSHA, c.ID) {
			out.MergeCommitSHA = c.ID // a merge commit on top does not hide that this one is a squash
		}
		if out.MergeCommitSHA != "" && !fullSHARe.MatchString(out.MergeCommitSHA) {
			return out, name + "gives its merge commit only in part"
		}
	}
	return out, ""
}

func (g *GitLabForge) commitAccounts(cl *gitlab.Client, c *gitlab.Commit) CommitAccounts {
	types := newGitlabTypeCache(g, cl)
	return CommitAccounts{SHA: c.ID, AuthoredAt: gitlabTime(c.AuthoredDate), Reason: gitlabNoSignature, Author: types.resolve(g.typedAccount(cl, c.AuthorEmail)), Committer: types.resolve(g.typedAccount(cl, c.CommitterEmail))}
}

// typedAccount is the account that an address typed in a commit names, zero when that is none or
// not known. The login is always the forge's answer, never read out of the address.
func (g *GitLabForge) typedAccount(cl *gitlab.Client, email string) Account {
	email = strings.ToLower(strings.TrimSpace(email))
	if a, seen := g.typed[email]; seen || email == "" {
		return a
	}
	cfg, id := EffectiveConfig(), int64(0)
	for role, own := range cfg.GitLabRoleEmails {
		if who, ok := cfg.RoleBotIdentity(role); ok && own == email {
			id = who.ID
		}
	}
	if m := gitlabPrivateAddressRe.FindStringSubmatch(email); id == 0 && m != nil {
		if base, err := url.Parse(g.baseURL()); err == nil && strings.EqualFold(base.Hostname(), m[2]) {
			id, _ = strconv.ParseInt(m[1], 10, 64)
		}
	}
	var a Account
	if id == 0 {
		a = g.lookupAccountForEmail(cl, email)
	} else if u, _, err := cl.Users.GetUser(id, gitlab.GetUsersOptions{}); err == nil && u != nil && u.ID == id {
		a = gitlabAccount(u.ID, u.Username)
	}
	if g.typed == nil {
		g.typed = map[string]Account{}
	}
	g.typed[email] = a
	return a
}
