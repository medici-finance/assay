package forgechange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// issueFixture is one forge's answers for the issue reads and the comment write. reads
// lists the successive title/body pairs the issue read returns, so an edit between the
// caller's read and the guard's re-read can be staged.
type issueFixture struct {
	forge, project, repoPath, issuePath, notesPath, postPath string

	visibility   string
	state        string
	confidential bool
	isChange     bool // the number names a pull or merge request
	reads        []string
	comments     string // GitHub GraphQL nodes or GitLab notes JSON array

	requests []string
	posts    int
	audit    []AuditRecord
}

func issueFixtures() []*issueFixture {
	return []*issueFixture{
		{forge: "github", project: "https://github.com/org/repo", repoPath: "/repos/org/repo",
			issuePath: "/repos/org/repo/issues/7", notesPath: "/graphql", postPath: "/repos/org/repo/issues/7/comments"},
		{forge: "gitlab", project: "https://gitlab.example/prefix/org/repo", repoPath: "/prefix/api/v4/projects/org%2Frepo",
			issuePath: "/prefix/api/v4/projects/org%2Frepo/issues/7", notesPath: "/prefix/api/v4/projects/org%2Frepo/issues/7/notes",
			postPath: "/prefix/api/v4/projects/org%2Frepo/issues/7/notes"},
	}
}

func (fx *issueFixture) issueJSON(read int) string {
	pair := "Title\x00Body"
	if len(fx.reads) > 0 {
		pair = fx.reads[min(read, len(fx.reads)-1)]
	}
	title, body, _ := strings.Cut(pair, "\x00")
	if fx.forge == "gitlab" {
		state := fx.state
		if state == "open" {
			state = "opened"
		}
		return fmt.Sprintf(`{"id":907,"iid":7,"state":%q,"title":%q,"description":%q,"confidential":%t,"web_url":%q,`+
			`"created_at":"2026-10-01T10:00:00Z","updated_at":"2026-10-02T10:00:00Z","author":{"id":52,"username":"reporter"}}`,
			state, title, body, fx.confidential, fx.project+"/-/issues/7")
	}
	extra, url := "", fx.project+"/issues/7"
	if fx.isChange {
		extra, url = `"pull_request":{"url":"x"},`, fx.project+"/pull/7"
	}
	return fmt.Sprintf(`{"number":7,"state":%q,"title":%q,"body":%q,%s"html_url":%q,`+
		`"created_at":"2026-10-01T10:00:00Z","updated_at":"2026-10-02T10:00:00Z","user":{"login":"reporter","id":41,"type":"User"}}`,
		fx.state, title, body, extra, url)
}

func (fx *issueFixture) client(t *testing.T) *Client {
	t.Helper()
	if fx.state == "" {
		fx.state = "open"
	}
	if fx.visibility == "" {
		fx.visibility = "private"
	}
	reads := 0
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		key := req.Method + " " + req.URL.EscapedPath()
		fx.requests = append(fx.requests, key)
		if fx.forge == "github" && req.Header.Get("Authorization") != "token fixture" ||
			fx.forge == "gitlab" && req.Header.Get("PRIVATE-TOKEN") != "fixture" {
			t.Errorf("wrong credential header for %s", fx.forge)
		}
		switch {
		case key == "GET "+fx.repoPath:
			return jsonResponse(req, 200, fmt.Sprintf(`{"visibility":%q}`, fx.visibility)), nil
		case key == "GET "+fx.issuePath:
			if fx.forge == "gitlab" && fx.isChange {
				return jsonResponse(req, 404, `{"message":"404 Not found"}`), nil
			}
			reads++
			return jsonResponse(req, 200, fx.issueJSON(reads-1)), nil
		case strings.HasPrefix(key, "GET /prefix/api/v4/users/"):
			return jsonResponse(req, 200, `{"id":52,"username":"reporter","bot":false}`), nil
		case fx.forge == "github" && key == "POST /graphql":
			return jsonResponse(req, 200, `{"data":{"repository":{"issue":{"comments":{"pageInfo":{"hasNextPage":false},"nodes":`+
				fx.comments+`}}}}}`), nil
		case fx.forge == "gitlab" && key == "GET "+fx.notesPath:
			return jsonResponse(req, 200, fx.comments), nil
		case key == "POST "+fx.postPath:
			fx.posts++
			var payload map[string]any
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || payload["body"] == nil {
				t.Fatalf("wrong comment payload: %v (%v)", payload, err)
			}
			return jsonResponse(req, 201, `{"id":19}`), nil
		default:
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
			return nil, errors.New("unexpected request")
		}
	})
	c, err := New(Config{Forge: fx.forge, ProjectURL: fx.project, Repository: "org/repo", Token: "fixture",
		HTTPClient: &http.Client{Transport: transport}, PublicationNotice: func(string) {},
		Audit: func(rec AuditRecord) { fx.audit = append(fx.audit, rec) }})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (fx *issueFixture) publish(c *Client, digest string, alreadyPosted bool) error {
	return c.PublishIssueComment(IssuePublication{Number: 7, Digest: digest, Body: "Triage note.",
		MaxVisibility: "private", AlreadyPosted: alreadyPosted})
}

// regression: #7915
func TestIssueReadFields(t *testing.T) {
	for _, fx := range issueFixtures() {
		t.Run(fx.forge, func(t *testing.T) {
			fx.confidential = fx.forge == "gitlab"
			got, err := fx.client(t).Issue(7)
			if err != nil {
				t.Fatal(err)
			}
			if got.Number != 7 || got.State != "open" || got.Title != "Title" || got.Body != "Body" ||
				got.Author.Login != "reporter" || got.Author.ID == 0 ||
				got.CreatedAt != "2026-10-01T10:00:00Z" || got.UpdatedAt != "2026-10-02T10:00:00Z" ||
				got.Confidential != fx.confidential || got.Digest != IssueDigest("Title", "Body") {
				t.Fatalf("issue = %+v", got)
			}
		})
	}
}

// regression: #7915
func TestIssueRefusesChangeNumber(t *testing.T) {
	for _, fx := range issueFixtures() {
		t.Run(fx.forge, func(t *testing.T) {
			fx.isChange = true
			c := fx.client(t)
			if _, err := c.Issue(7); err == nil {
				t.Fatal("a change number was read as an issue")
			}
			if _, err := c.IssueComments(7); err == nil {
				t.Fatal("a change conversation was read as an issue's")
			}
			if err := fx.publish(c, IssueDigest("Title", "Body"), false); err == nil || fx.posts != 0 {
				t.Fatalf("comment on a change number: %v after %d posts", err, fx.posts)
			}
			for _, r := range fx.requests {
				if strings.Contains(r, "/graphql") || strings.HasSuffix(r, "/notes") {
					t.Fatalf("conversation requested for a change number: %v", fx.requests)
				}
			}
		})
	}
}

// regression: #7915
func TestIssueCommentsDropInternal(t *testing.T) {
	for _, fx := range issueFixtures() {
		t.Run(fx.forge, func(t *testing.T) {
			fx.comments = `[{"id":"n1","databaseId":5,"body":"first","createdAt":"c","updatedAt":"u","url":"x","author":{"login":"a","__typename":"User","databaseId":3}}]`
			if fx.forge == "gitlab" {
				fx.comments = `[{"id":5,"body":"first","author":{"id":3,"username":"a"}},` +
					`{"id":6,"body":"members only","internal":true,"author":{"id":3,"username":"a"}},` +
					`{"id":8,"body":"changed the description","system":true,"author":{"id":3,"username":"a"}}]`
			}
			got, err := fx.client(t).IssueComments(7)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].DatabaseID != 5 || got[0].Body != "first" {
				t.Fatalf("comments = %+v", got)
			}
		})
	}
}

// regression: #7915
func TestIssuePublishGuards(t *testing.T) {
	read := IssueDigest("Title", "Body")
	for _, base := range issueFixtures() {
		for _, tc := range []struct {
			name, state, visibility, wantErr, wantResult string
			confidential, alreadyPosted, gitlabOnly      bool
			reads                                        []string
			posts                                        int
		}{
			{name: "fresh", posts: 1, wantResult: "posted"},
			{name: "edited title", reads: []string{"Title (edited)\x00Body"}, wantErr: "changed since it was read"},
			{name: "edited body", reads: []string{"Title\x00Body, edited"}, wantErr: "changed since it was read"},
			{name: "closed", state: "closed", wantErr: "no longer open"},
			{name: "confidential", confidential: true, gitlabOnly: true, wantErr: "confidential"},
			{name: "visibility", visibility: "public", wantErr: "visibility exceeds"},
			{name: "receipt replay", alreadyPosted: true, wantResult: "already-present"},
			{name: "stale receipt", alreadyPosted: true, reads: []string{"Title\x00Other"}, wantErr: "changed since it was read"},
		} {
			if tc.gitlabOnly && base.forge != "gitlab" {
				continue
			}
			t.Run(base.forge+"/"+tc.name, func(t *testing.T) {
				fx := *base
				fx.state, fx.visibility, fx.confidential, fx.reads = tc.state, tc.visibility, tc.confidential, tc.reads
				err := fx.publish(fx.client(t), read, tc.alreadyPosted)
				if (tc.wantErr == "" && err != nil) || (tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr))) {
					t.Fatalf("PublishIssueComment error = %v, want %q", err, tc.wantErr)
				}
				if fx.posts != tc.posts {
					t.Fatalf("posted %d comments, want %d", fx.posts, tc.posts)
				}
				want := tc.wantResult
				if want == "" {
					want = "refused"
				}
				if len(fx.audit) != 1 || fx.audit[0].Operation != "issue-comment" || fx.audit[0].Result != want ||
					fx.audit[0].Number != 7 || fx.audit[0].Digest != read {
					t.Fatalf("audit = %+v, want one %s record", fx.audit, want)
				}
			})
		}
	}
}

// regression: #7915
func TestIssuePublishRefusesBadInput(t *testing.T) {
	for _, fx := range issueFixtures() {
		t.Run(fx.forge, func(t *testing.T) {
			c := fx.client(t)
			for _, in := range []IssuePublication{
				{Number: 7, Body: "x", MaxVisibility: "private"},
				{Number: 7, Digest: "ABC", Body: "x", MaxVisibility: "private"},
				{Number: 7, Digest: IssueDigest("Title", "Body"), Body: strings.Repeat("x", 16*1024+1), MaxVisibility: "private"},
				{Number: 0, Digest: IssueDigest("Title", "Body"), Body: "x", MaxVisibility: "private"},
			} {
				if err := c.PublishIssueComment(in); err == nil {
					t.Errorf("accepted %+v", in.Number)
				}
			}
			if len(fx.requests) != 0 {
				t.Fatalf("malformed input reached the forge: %v", fx.requests)
			}
		})
	}
}

// regression: #7915
func TestIssueDigestAndKey(t *testing.T) {
	d := IssueDigest("t", "b")
	if IssueDigest("ab", "c") == IssueDigest("a", "bc") || len(d) != 64 ||
		d != "401016d91031b141d4e50b8d44283fbec0dd0686d55be950e0d6eb11c8e1ba88" {
		t.Fatalf("digest %s does not separate title from body or changed shape", d)
	}
	key := IssueCommentKey(7, d, "x")
	for _, other := range []string{IssueCommentKey(8, d, "x"), IssueCommentKey(7, IssueDigest("t", "c"), "x"), IssueCommentKey(7, d, "y")} {
		if other == key {
			t.Fatal("receipt key does not bind number, digest and body")
		}
	}
}

// regression: #7915
func TestIssuesUpdatedSince(t *testing.T) {
	bound := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		forge, project, path, body string
	}{
		{"github", "https://github.com/org/repo", "/repos/org/repo/issues",
			`[{"number":12,"state":"open","title":"pr","updated_at":"2026-10-01T12:00:09Z","pull_request":{"url":"x"},"user":{"login":"c","id":41,"type":"User"}},` +
				`{"number":9,"state":"open","title":"t","body":"b","updated_at":"2026-10-01T12:00:05Z","created_at":"2026-09-01T00:00:00Z","user":{"login":"c","id":41,"type":"User"}},` +
				`{"number":8,"state":"closed","title":"t","body":"b","updated_at":"2026-10-01T12:00:01Z","created_at":"2026-09-01T00:00:00Z","user":{"login":"c","id":41,"type":"User"}}]`},
		{"gitlab", "https://gitlab.example/org/repo", "/api/v4/projects/org%2Frepo/issues",
			`[{"id":909,"iid":9,"state":"opened","title":"t","description":"b","updated_at":"2026-10-01T12:00:05Z","created_at":"2026-09-01T00:00:00Z","author":{"username":"c","id":52}},` +
				`{"id":908,"iid":8,"state":"closed","title":"t","description":"b","updated_at":"2026-10-01T12:00:01Z","created_at":"2026-09-01T00:00:00Z","author":{"username":"c","id":52}}]`},
	} {
		t.Run(tc.forge, func(t *testing.T) {
			calls := 0
			c, err := New(Config{Forge: tc.forge, ProjectURL: tc.project, Repository: "org/repo", Token: "fixture",
				HTTPClient: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
					calls++
					if req.Method != http.MethodGet || req.URL.EscapedPath() != tc.path || req.URL.Query().Get("state") == "opened" {
						t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
					}
					return jsonResponse(req, 200, tc.body), nil
				})}})
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.IssuesUpdatedSince(context.Background(), UpdateQuery{Since: bound})
			if err != nil || calls != 1 {
				t.Fatalf("IssuesUpdatedSince: %v after %d calls", err, calls)
			}
			if got.Incomplete || !got.ObservedUpTo.Equal(bound.Add(5*time.Second)) || got.Provider != tc.forge || got.Repository != "org/repo" {
				t.Fatalf("coverage = %+v", got.UpdateCoverage)
			}
			if len(got.Records) != 2 || got.Records[0].Number != 9 || got.Records[1].Number != 8 || got.Records[1].State != "closed" {
				t.Fatalf("records = %+v", got.Records)
			}
		})
	}
}

// regression: #7915
func TestIssuesUpdatedIncomplete(t *testing.T) {
	for _, tc := range []struct{ forge, project string }{
		{"github", "https://github.com/org/repo"},
		{"gitlab", "https://gitlab.example/org/repo"},
	} {
		t.Run(tc.forge, func(t *testing.T) {
			page := 0
			c, err := New(Config{Forge: tc.forge, ProjectURL: tc.project, Repository: "org/repo", Token: "fixture",
				HTTPClient: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
					page++
					row := fmt.Sprintf(`[{"number":%d,"state":"open","title":"t","updated_at":"2026-10-01T12:00:00Z","user":{"login":"c","id":41,"type":"User"}}]`, page)
					if tc.forge == "gitlab" {
						row = fmt.Sprintf(`[{"id":%[1]d,"iid":%[1]d,"state":"opened","title":"t","updated_at":"2026-10-01T12:00:00Z","author":{"username":"c","id":52}}]`, page)
					}
					r := jsonResponse(req, 200, row)
					r.Header.Set("X-Next-Page", fmt.Sprint(page+1))
					next := *req.URL
					q := next.Query()
					q.Set("page", fmt.Sprint(page+1))
					next.RawQuery = q.Encode()
					r.Header.Set("Link", fmt.Sprintf(`<%s>; rel="next"`, next.String()))
					return r, nil
				})}})
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.IssuesUpdatedSince(context.Background(), UpdateQuery{})
			if err != nil || !got.Incomplete || !got.ObservedUpTo.IsZero() || got.LimitReason != "page-limit" {
				t.Fatalf("page ceiling: %+v, %v", got.UpdateCoverage, err)
			}
		})
	}
}

// regression: #7915
func TestIssueJSONShape(t *testing.T) {
	raw, err := json.Marshal(Issue{Number: 7, State: "open", Title: "t", Body: "b", Author: Account{Login: "l", ID: 4, Type: "User"},
		CreatedAt: "c", UpdatedAt: "u", URL: "x", Digest: "d"})
	want := `{"number":7,"state":"open","title":"t","body":"b","author":{"id":4,"login":"l","type":"User"},` +
		`"createdAt":"c","updatedAt":"u","url":"x","confidential":false,"digest":"d"}`
	if err != nil || string(raw) != want {
		t.Fatalf("JSON = %s (%v), want %s", raw, err, want)
	}
}

// regression: #7915
func TestChangeCommentsDropInternal(t *testing.T) {
	notes := `[{"id":5,"body":"first","author":{"id":3,"username":"a"}},` +
		`{"id":6,"body":"members only","internal":true,"author":{"id":3,"username":"a"}}]`
	c, err := New(Config{Forge: "gitlab", ProjectURL: "https://gitlab.example/org/repo", Repository: "org/repo", Token: "fixture",
		HTTPClient: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/api/v4/users/3" { // what kind of account it is
				return jsonResponse(req, 200, `{"id":3,"username":"a","bot":false}`), nil
			}
			if req.Method != http.MethodGet || req.URL.EscapedPath() != "/api/v4/projects/org%2Frepo/merge_requests/7/notes" {
				t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
			}
			return jsonResponse(req, 200, notes), nil
		})}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Comments(7)
	if err != nil || len(got) != 1 || got[0].DatabaseID != 5 {
		t.Fatalf("comments = %+v, %v", got, err)
	}
}
