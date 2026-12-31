package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The edit time in a record is that of the body in it. A body that is read again after the shared
// answer may have been edited since.
func TestARecordHoldsTheEditTimeOfItsBody(t *testing.T) {
	const edited = "2026-05-02T10:00:00Z"
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	list := map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}}
	for kind, edit := range map[ItemKind]ItemKind{ItemIssueRecord: ItemIssueEdit, ItemChangeRecord: ItemChangeEdit} {
		t.Run(string(kind), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				item := map[string]any{"number": 7, "repository": map[string]any{"nameWithOwner": repo.Slug()}, "state": "OPEN", "body": "as written", "lastEditedAt": nil, "author": nil,
					"isDraft": false, "merged": false, "changedFiles": 1, "headRefOid": strings.Repeat("a", 40)}
				for _, l := range []string{"labels", "closes", "comments", "timelineItems", "closedByPullRequestsReferences", "marks", "reviews", "reviewThreads"} {
					item[l] = list
				}
				if r.URL.Path != "/graphql" {
					_ = json.NewEncoder(w).Encode(map[string]any{"number": 7, "state": "open", "body": "as edited", "user": map[string]any{"login": "ada", "id": 2001, "type": "User"},
						"head": map[string]any{"sha": strings.Repeat("a", 40)}})
					return
				}
				var in struct{ Query string }
				_ = json.NewDecoder(r.Body).Decode(&in)
				at := map[string]any{"nameWithOwner": repo.Slug(), "a0": item}
				if !strings.Contains(in.Query, "fragment item") {
					item["lastEditedAt"] = edited
					at = map[string]any{"issue": item, "pullRequest": item}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": at}})
			}))
			t.Cleanup(srv.Close)
			read := ReadItems(&GitHubForge{Token: "fixture", BaseURL: srv.URL}, repo, kind, []int{7})[7]
			body := ""
			if read.Issue != nil {
				body = read.Issue.Body
			} else if read.Change != nil {
				body = read.Change.Body
			}
			if read.Err != nil || body != "as edited" {
				t.Fatalf("%q, %v, %v", body, read.Err, read.Failed)
			}
			if read.Failed[edit] == nil && read.Trust.BodyEdited.IsZero() {
				t.Error("the edited body counts as never edited")
			}
		})
	}
}

// Only the forge's word for a limit counts, and not a name that reads like it.
func TestForgeLimitSpentReadsNoName(t *testing.T) {
	if !rateLimitText.MatchString("RATE_LIMITED") || !rateLimitText.MatchString("RATE_LIMIT") {
		t.Error("the type of an error is not read")
	}
	for text, want := range map[string]bool{
		"API rate limit exceeded for installation ID 1":                   true,
		"API rate limit already exceeded for user ID 1":                   true,
		"You have exceeded a secondary rate limit":                        true,
		"You have triggered an abuse detection mechanism":                 true,
		ForgeLimitSpentText:                                               true,
		"internal":                                                        false,
		"Could not resolve to a Repository with the name 'o/RATE_LIMIT'.": false,
	} {
		for _, name := range []string{"o/r", "o/rate-limiter", "o/ratelimit", "o/rate_limit", "o/RATE_LIMIT", "o/too-many-requests", "o/abuse-detection"} {
			for _, err := range []error{
				Unverifiable("could-not-check: the issue read of 3 items of "+name+": "+text, nil),
				Unverifiable("could-not-check: issue", &ForgeAPIError{Status: 403, Method: "GET", Path: "/repos/" + name + "/issues/1", Message: text}),
				fmt.Errorf("read: %w", &ForgeAPIError{Status: 502, Method: "GET", Path: "/repos/" + name + "/issues/1", Body: text}),
			} {
				if ForgeLimitSpent(err) != want {
					t.Errorf("ForgeLimitSpent is %v for: %v", !want, err)
				}
			}
		}
	}
}
