package forgechange

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// noteFixture is one forge's answers for a comment reaction. The guard reads
// mirror reactionClient; the comment read, the write and the award readback
// are the comment-level endpoints.
type noteFixture struct {
	visibility   string
	current      string
	commentCode  int    // GitHub comment read status; 0 is 200
	issueURL     string // GitHub comment's issue_url; empty is this change
	postStatus   int
	postBody     string
	userID       int64
	awardsStatus int // GitLab note awards read status; 0 is 200
	awards       string
}

type noteForge struct {
	forge, project, repoPath, changePath, commentPath, reactionPath string
}

func noteForges() map[string]noteForge {
	return map[string]noteForge{
		"github": {forge: "github", project: "https://github.com/org/repo", repoPath: "/repos/org/repo",
			changePath: "/repos/org/repo/pulls/7", commentPath: "/repos/org/repo/issues/comments/41",
			reactionPath: "/repos/org/repo/issues/comments/41/reactions"},
		"gitlab": {forge: "gitlab", project: "https://gitlab.example/prefix/org/repo", repoPath: "/prefix/api/v4/projects/org%2Frepo",
			changePath:   "/prefix/api/v4/projects/org%2Frepo/merge_requests/7",
			reactionPath: "/prefix/api/v4/projects/org%2Frepo/merge_requests/7/notes/41/award_emoji"},
	}
}

func noteClient(t *testing.T, f noteForge, fx noteFixture, requests *[]string, writes *[]map[string]any,
	audit func(AuditRecord)) *Client {
	t.Helper()
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		key := req.Method + " " + req.URL.EscapedPath()
		*requests = append(*requests, key)
		switch {
		case key == "GET "+f.repoPath:
			return jsonResponse(req, 200, fmt.Sprintf(`{"visibility":%q}`, fx.visibility)), nil
		case key == "GET "+f.changePath && f.forge == "gitlab":
			return jsonResponse(req, 200, fmt.Sprintf(`{"iid":7,"state":"opened","sha":%q,"changes_count":"0","web_url":%q}`,
				fx.current, f.project+"/-/merge_requests/7")), nil
		case key == "GET "+f.changePath:
			return jsonResponse(req, 200, fmt.Sprintf(`{"number":7,"state":"open","head":{"sha":%q},"html_url":%q}`,
				fx.current, f.project+"/pull/7")), nil
		case f.commentPath != "" && key == "GET "+f.commentPath:
			if fx.commentCode != 0 {
				return jsonResponse(req, fx.commentCode, `{"message":"Not Found"}`), nil
			}
			url := fx.issueURL
			if url == "" {
				url = "https://api.github.com/repos/org/repo/issues/7"
			}
			return jsonResponse(req, 200, fmt.Sprintf(`{"id":41,"issue_url":%q}`, url)), nil
		case key == "POST "+f.reactionPath:
			var payload map[string]any
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatalf("undecodable write payload: %v", err)
			}
			*writes = append(*writes, payload)
			status, body := fx.postStatus, fx.postBody
			if status == 0 {
				status = 201
			}
			if body == "" {
				field := "content"
				if f.forge == "gitlab" {
					field = "name"
				}
				body = fmt.Sprintf(`{"id":31,%q:%q}`, field, payload[field])
			}
			return jsonResponse(req, status, body), nil
		case key == "GET /prefix/api/v4/user":
			return jsonResponse(req, 200, fmt.Sprintf(`{"id":%d,"username":"fixture"}`, fx.userID)), nil
		case key == "GET "+f.reactionPath:
			if fx.awardsStatus != 0 {
				return jsonResponse(req, fx.awardsStatus, `{"message":"404 Not found"}`), nil
			}
			return jsonResponse(req, 200, fx.awards), nil
		default:
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
			return nil, errors.New("unexpected request")
		}
	})
	c, err := New(Config{Forge: f.forge, ProjectURL: f.project, Repository: "org/repo", Token: "fixture",
		HTTPClient: &http.Client{Transport: transport}, PublicationNotice: func(string) {}, Audit: audit})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// regression: #8258
func TestCommentReactionOutcomes(t *testing.T) {
	head := strings.Repeat("a", 40)
	const taken = `{"message":"404 Award Emoji Name has already been taken"}`
	for _, tc := range []struct {
		name, forge string
		fx          noteFixture
		wantErr     string
		wantWrites  int
		wantRead    bool // GitLab award readback after the write
		wantResult  string
	}{
		{name: "new", forge: "github", wantWrites: 1, wantResult: "posted"},
		{name: "duplicate", forge: "github", wantWrites: 1, wantResult: "posted",
			fx: noteFixture{postStatus: 200, postBody: `{"id":30,"content":"eyes"}`}},
		{name: "mismatched confirmation", forge: "github", wantWrites: 1, wantResult: "failed", wantErr: "could not be verified",
			fx: noteFixture{postStatus: 200, postBody: `{"id":30,"content":"heart"}`}},
		{name: "missing comment", forge: "github", wantResult: "failed", wantErr: "HTTP 404",
			fx: noteFixture{commentCode: 404}},
		{name: "comment on another change", forge: "github", wantResult: "refused", wantErr: "not on this change",
			fx: noteFixture{issueURL: "https://api.github.com/repos/org/repo/issues/8"}},
		{name: "new", forge: "gitlab", wantWrites: 1, wantResult: "posted"},
		{name: "duplicate", forge: "gitlab", wantWrites: 1, wantRead: true, wantResult: "posted",
			fx: noteFixture{postStatus: 404, postBody: taken, userID: 5,
				awards: `[{"id":2,"name":"eyes","user":{"id":9}},{"id":3,"name":"eyes","user":{"id":5}}]`}},
		{name: "missing note", forge: "gitlab", wantWrites: 1, wantRead: true, wantResult: "failed", wantErr: "HTTP 404",
			fx: noteFixture{postStatus: 404, postBody: `{"message":"404 Not found"}`, userID: 5, awardsStatus: 404}},
		{name: "404 without own award", forge: "gitlab", wantWrites: 1, wantRead: true, wantResult: "failed", wantErr: "HTTP 404",
			fx: noteFixture{postStatus: 404, postBody: taken, userID: 5,
				awards: `[{"id":2,"name":"eyes","user":{"id":9}},{"id":3,"name":"heart","user":{"id":5}}]`}},
		{name: "forbidden", forge: "gitlab", wantWrites: 1, wantResult: "failed", wantErr: "HTTP 403",
			fx: noteFixture{postStatus: 403, postBody: `{"message":"403 Forbidden"}`, userID: 5,
				awards: `[{"id":3,"name":"eyes","user":{"id":5}}]`}},
	} {
		t.Run(tc.forge+"/"+tc.name, func(t *testing.T) {
			f := noteForges()[tc.forge]
			tc.fx.visibility, tc.fx.current = "private", head
			var requests []string
			var writes []map[string]any
			var audit []AuditRecord
			c := noteClient(t, f, tc.fx, &requests, &writes, func(r AuditRecord) { audit = append(audit, r) })
			err := c.AddCommentReaction(CommentReaction{Number: 7, Head: head, CommentID: 41, Content: "eyes", MaxVisibility: "private"})
			if (tc.wantErr == "" && err != nil) || (tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr))) {
				t.Fatalf("AddCommentReaction error = %v, want %q", err, tc.wantErr)
			}
			if len(writes) != tc.wantWrites {
				t.Fatalf("writes %v, want %d; requests %v", writes, tc.wantWrites, requests)
			}
			if tc.wantWrites == 1 {
				want := map[string]any{"content": "eyes"}
				if tc.forge == "gitlab" {
					want = map[string]any{"name": "eyes"}
				}
				if fmt.Sprint(writes[0]) != fmt.Sprint(want) {
					t.Fatalf("payload %v, want %v", writes[0], want)
				}
			}
			readBack := strings.Contains(strings.Join(requests, "\n"), "GET "+f.reactionPath)
			if readBack != tc.wantRead {
				t.Fatalf("award readback %v, want %v; requests %v", readBack, tc.wantRead, requests)
			}
			if len(audit) != 1 || audit[0].Operation != "comment-reaction" || audit[0].Result != tc.wantResult ||
				audit[0].CommentID != 41 || audit[0].Number != 7 {
				t.Fatalf("audit %+v, want one %s comment-reaction record", audit, tc.wantResult)
			}
		})
	}
}

// regression: #8258
func TestCommentReactionRefusals(t *testing.T) {
	head := strings.Repeat("a", 40)
	for _, forge := range []string{"github", "gitlab"} {
		for _, tc := range []struct {
			name, content, wantErr string
			comment                int64
		}{
			{name: "+1", content: "+1", comment: 41, wantErr: "reaction must be one of"},
			{name: "-1", content: "-1", comment: 41, wantErr: "reaction must be one of"},
			{name: "thumbsup", content: "thumbsup", comment: 41, wantErr: "reaction must be one of"},
			{name: "zero comment", content: "eyes", comment: 0, wantErr: "comment id must be positive"},
			{name: "negative comment", content: "eyes", comment: -4, wantErr: "comment id must be positive"},
		} {
			t.Run(forge+"/"+tc.name, func(t *testing.T) {
				var requests []string
				var writes []map[string]any
				var audit []AuditRecord
				c := noteClient(t, noteForges()[forge], noteFixture{visibility: "private", current: head}, &requests, &writes,
					func(r AuditRecord) { audit = append(audit, r) })
				err := c.AddCommentReaction(CommentReaction{Number: 7, Head: head, CommentID: tc.comment, Content: tc.content,
					MaxVisibility: "private"})
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || len(requests) != 0 {
					t.Fatalf("error %v, want %q before any request; requests %v", err, tc.wantErr, requests)
				}
				if len(audit) != 1 || audit[0].Result != "refused" {
					t.Fatalf("audit %+v, want one refused record", audit)
				}
			})
		}
	}
}

// regression: #8258
func TestCommentReactionGuard(t *testing.T) {
	head := strings.Repeat("a", 40)
	for _, forge := range []string{"github", "gitlab"} {
		for _, tc := range []struct {
			name, visibility, current, wantErr string
		}{
			{name: "head moved", visibility: "private", current: strings.Repeat("b", 40), wantErr: "differs from current head"},
			{name: "visibility widened", visibility: "public", current: head, wantErr: "visibility exceeds"},
		} {
			t.Run(forge+"/"+tc.name, func(t *testing.T) {
				var requests []string
				var writes []map[string]any
				c := noteClient(t, noteForges()[forge], noteFixture{visibility: tc.visibility, current: tc.current}, &requests, &writes, nil)
				err := c.AddCommentReaction(CommentReaction{Number: 7, Head: head, CommentID: 41, Content: "eyes", MaxVisibility: "private"})
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || len(writes) != 0 {
					t.Fatalf("error %v, want %q with no write; writes %v", err, tc.wantErr, writes)
				}
				for _, r := range requests {
					if strings.Contains(r, "/comments/") || strings.Contains(r, "/notes/") {
						t.Fatalf("guard refusal still reached the comment: %v", requests)
					}
				}
			})
		}
	}
}
