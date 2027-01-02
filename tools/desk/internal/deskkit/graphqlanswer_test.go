package deskkit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const secondaryLimit = `{"message":"You have exceeded a secondary rate limit. Please wait a few minutes before you try again.","documentation_url":"x"}`

// answerNothing is a forge that gives every request the same HTTP 200.
func answerNothing(t *testing.T, body string) (*httptest.Server, *int) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

// graphQLReads are the requests of this package that are one GraphQL request.
var graphQLReads = map[string]func(*GitHubForge, ForgeRepo) error{
	"ListOpenChanges":     func(g *GitHubForge, r ForgeRepo) error { _, err := g.ListOpenChanges(r); return err },
	"ReviewQueueSnapshot": func(g *GitHubForge, r ForgeRepo) error { _, err := g.ReviewQueueSnapshot(r); return err },
	"OpenChangeRows":      func(g *GitHubForge, r ForgeRepo) error { _, err := OpenChangeRows(g, r); return err },
	"ListChanges": func(g *GitHubForge, r ForgeRepo) error {
		_, err := g.ListChanges(r, ChangeStates{Open: true})
		return err
	},
	"ListIssues": func(g *GitHubForge, r ForgeRepo) error {
		_, err := g.ListIssues(r, IssueListQuery{State: "open"})
		return err
	},
	"QueuedChanges": func(g *GitHubForge, r ForgeRepo) error {
		_, err := QueuedChanges(g, r, []OpenChange{{Number: 7}})
		return err
	},
	"ListComments":       func(g *GitHubForge, r ForgeRepo) error { _, err := g.ListComments(r, 7); return err },
	"IssueContentEvents": func(g *GitHubForge, r ForgeRepo) error { _, err := g.IssueContentEvents(r, 7); return err },
	"ReadIssueCommentEvents": func(g *GitHubForge, r ForgeRepo) error {
		_, err := ReadIssueCommentEvents(g, r, []int{7, 8})
		return err
	},
	"ReadPositiveIssueStates": func(g *GitHubForge, r ForgeRepo) error {
		_, err := ReadPositiveIssueStates(g, r, []int{7, 8})
		return err
	},
	"PRTrustEvents":     func(g *GitHubForge, r ForgeRepo) error { _, err := g.PRTrustEvents(r, 7); return err },
	"IssueStateEvents":  func(g *GitHubForge, r ForgeRepo) error { _, err := g.IssueStateEvents(r, 7); return err },
	"MergeRequirements": func(g *GitHubForge, r ForgeRepo) error { _, err := g.MergeRequirements(r, 7); return err },
	"LinkedIssues":      func(g *GitHubForge, r ForgeRepo) error { _, err := LinkedIssues(g, r, 7); return err },
	"listReviewThreads": func(g *GitHubForge, r ForgeRepo) error { _, err := g.listReviewThreads(r, 7); return err },
	"reviewThread":      func(g *GitHubForge, r ForgeRepo) error { _, err := g.reviewThread(r, 7, "T"); return err },
	"githubReadBatch": func(g *GitHubForge, r ForgeRepo) error {
		_, _, err := g.githubReadBatch(r, []int{7}, pendingChangeBatchQuery)
		return err
	},
	"treeListing": func(g *GitHubForge, r ForgeRepo) error {
		_, err := g.treeListing(r, strings.Repeat("a", 40), "docs")
		return err
	},
	"viewerIdentity": func(g *GitHubForge, r ForgeRepo) error { _, err := g.viewerIdentity(); return err },
	"evidenceSnapshot": func(g *GitHubForge, r ForgeRepo) error {
		_, err := g.evidenceSnapshot(r, 7, "docs/x.md", "main")
		return err
	},
	"compareHeadsGroup": func(g *GitHubForge, r ForgeRepo) error {
		return g.compareHeadsGroup(r, "main", []BranchHead{{Branch: "b", SHA: strings.Repeat("a", 40)}}, nil)
	},
	"keptLabelsPage": func(g *GitHubForge, r ForgeRepo) error {
		_, err := g.keptLabelsPage(r, []int{7}, nil, "")
		return err
	},
	"EditComment":        func(g *GitHubForge, r ForgeRepo) error { return g.EditComment(r, "C", "text") },
	"MarkReadyForReview": func(g *GitHubForge, r ForgeRepo) error { return g.MarkReadyForReview("PR") },
	"ConvertToDraft":     func(g *GitHubForge, r ForgeRepo) error { return g.ConvertToDraft("PR") },
	"resolveReviewThread": func(g *GitHubForge, r ForgeRepo) error {
		_, err := g.resolveReviewThread(r, "T")
		return err
	},
}

// An HTTP 200 that answers nothing is an error for every reader and writer, and a limit where it says so.
func TestGraphQLAnswerWithoutData(t *testing.T) {
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	for name, read := range graphQLReads {
		t.Run(name, func(t *testing.T) {
			for _, c := range []struct {
				body         string
				limit, spent bool // as IsForgeRateLimited and ForgeLimitSpent have it
			}{
				{secondaryLimit, true, true},
				{`{"message":"API rate limit exceeded for installation."}`, false, true}, // as with HTTP 403
				{`{"message":"Something went wrong","data":null}`, false, false},
				{`{}`, false, false},
				{`null`, false, false},
				{`{"data":null}`, false, false},
				{`{"data":{}}`, false, false},
				{`{"data":{"_assayPerf":{"cost":1}}}`, false, false},
				{`{"data":null,"errors":[]}`, false, false},
			} {
				srv, sent := answerNothing(t, c.body)
				err := read(&GitHubForge{Token: "stub", BaseURL: srv.URL}, repo)
				if err == nil || ExitCodeOf(err) != ExitUnverifiable || IsForgeNotFound(err) {
					t.Errorf("%s: %v; want could-not-check", c.body, err)
					continue
				}
				if name == "resolveReviewThread" {
					continue // it gives the status alone, for a limit with another status too
				}
				if IsForgeRateLimited(err) != c.limit || ForgeLimitSpent(err) != c.spent {
					t.Errorf("%s: a limit %v, spent %v; want %v, %v: %v", c.body, IsForgeRateLimited(err), ForgeLimitSpent(err), c.limit, c.spent, err)
				}
				if *sent != 1 {
					t.Errorf("%s: asked %d times", c.body, *sent)
				}
			}
		})
	}
}

// A repository that is null, with no error beside it, is not an empty one.
func TestGraphQLAnswerWithoutRepository(t *testing.T) {
	srv, sent := answerNothing(t, `{"data":{"repository":null}}`)
	g := &GitHubForge{Token: "stub", BaseURL: srv.URL}
	for _, name := range []string{"ListOpenChanges", "ReviewQueueSnapshot", "OpenChangeRows", "ListChanges", "ListIssues", "QueuedChanges"} {
		*sent = 0
		if err := graphQLReads[name](g, ForgeRepo{Owner: "example", Name: "repo"}); ExitCodeOf(err) != ExitUnverifiable || *sent != 1 {
			t.Errorf("%s: %v after %d requests; want could-not-check after one", name, err, *sent)
		}
	}
}

// What an answer says with a null item, or with an error beside a part of the data, stays.
func TestGraphQLAnswerThatHoldsSomething(t *testing.T) {
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	srv, _ := answerNothing(t, `{"data":{"node":null,"_assayPerf":{"cost":1}}}`)
	if got, err := (&GitHubForge{Token: "stub", BaseURL: srv.URL}).reviewThread(repo, 7, "T"); got != nil || err != nil {
		t.Errorf("a thread that is not there: %v, %v", got, err)
	}
	srv, _ = answerNothing(t, `{"data":{"repository":{"a0":null,"a1":null}},"errors":[{"message":"gone","path":["repository","a1"]}]}`)
	got, err := QueuedChanges(&GitHubForge{Token: "stub", BaseURL: srv.URL}, repo, []OpenChange{{Number: 7}, {Number: 8}})
	if err != nil || len(got.Read) != 0 || len(got.Unread) != 1 || got.Unread[0] != 8 {
		t.Errorf("one change is gone and one is unread: %+v, %v", got, err)
	}
}

// On GitLab such an answer is no word that the project or the item does not exist.
func TestGitLabGraphQLAnswerWithoutData(t *testing.T) {
	for _, body := range []string{secondaryLimit, `{}`, `{"data":null}`} {
		srv, _ := answerNothing(t, body)
		_, err := (&GitLabForge{Token: "stub", BaseURL: srv.URL}).IssueTrustEvents(glRepo, 7)
		if ExitCodeOf(err) != ExitUnverifiable || IsForgeNotFound(err) || IsForgeRateLimited(err) != (body == secondaryLimit) {
			t.Errorf("%s: not found %v, a limit %v: %v", body, IsForgeNotFound(err), IsForgeRateLimited(err), err)
		}
	}
}
