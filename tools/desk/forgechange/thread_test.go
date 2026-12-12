package forgechange

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const (
	threadReviewer = 41 // the publishing account
	threadHuman    = 77
)

type threadNoteFx struct {
	id, author                int64
	body                      string
	system, internal, pending bool
}

type threadFx struct {
	id        string
	resolved  bool
	path      string
	line      int
	notes     []threadNoteFx
	moreNotes bool // GitHub: the thread's comments advertise another page
	change    int  // the change the thread belongs to; 0 = 7
}

// threadFixture is a stateful forge for review threads: replies are listed back on the
// next read and a resolve marks the thread resolved.
type threadFixture struct {
	t                   *testing.T
	forge               string
	head                string
	threads             []*threadFx
	morePages           bool   // the thread listing always advertises another page
	threadReadStatus    int    // non-zero: a single-thread read answers with this status
	resolveStatus       int    // non-zero: the resolve answers with this status
	resolveGraphQLError string // GitHub: the resolve answers with a GraphQL error of this type
	writes              []string
	nextID              int64
}

func newThreadFixture(t *testing.T, forge string) *threadFixture {
	fx := &threadFixture{t: t, forge: forge, head: strings.Repeat("a", 40), nextID: 1000}
	fx.threads = []*threadFx{
		{id: fx.threadID(1), path: "src/a.go", line: 12, notes: []threadNoteFx{
			{id: 101, author: threadReviewer, body: "Check the bound."},
			{id: 102, author: threadHuman, body: "Fixed in the next commit."},
			{id: 103, author: threadHuman, body: "internal only", internal: true},
			{id: 104, author: threadHuman, body: "changed this line in version 2", system: true},
		}},
		{id: fx.threadID(2), path: "src/b.go", line: 30, notes: []threadNoteFx{
			{id: 201, author: threadHuman, body: "A human opened this one."},
		}},
	}
	if forge == "github" {
		// GitHub has no system or internal notes; a pending comment stands in for what
		// a reader cannot see.
		fx.threads[0].notes[2] = threadNoteFx{id: 103, author: threadHuman, body: "draft", pending: true}
		fx.threads[0].notes = fx.threads[0].notes[:3]
	}
	return fx
}

func (fx *threadFixture) threadID(n int) string {
	if fx.forge == "github" {
		return fmt.Sprintf("PRRT_fixture%d", n)
	}
	return strings.Repeat(fmt.Sprint(n), 40)
}

func (fx *threadFixture) thread(id string) *threadFx {
	for _, th := range fx.threads {
		if th.id == id {
			return th
		}
	}
	return nil
}

func (fx *threadFixture) addNote(th *threadFx, author int64, body string) int64 {
	fx.nextID++
	th.notes = append(th.notes, threadNoteFx{id: fx.nextID, author: author, body: body})
	return fx.nextID
}

func (fx *threadFixture) ghThread(th *threadFx) map[string]any {
	var nodes []any
	for _, n := range th.notes {
		state := "SUBMITTED"
		if n.pending {
			state = "PENDING"
		}
		nodes = append(nodes, map[string]any{"databaseId": n.id, "body": n.body, "createdAt": "2026-11-30T10:00:00Z",
			"state": state, "author": map[string]any{"__typename": "Bot", "databaseId": n.author}})
	}
	change := th.change
	if change == 0 {
		change = 7
	}
	return map[string]any{"__typename": "PullRequestReviewThread", "id": th.id, "isResolved": th.resolved,
		"isOutdated": false, "path": th.path, "line": th.line, "originalLine": th.line,
		"pullRequest": map[string]any{"number": change, "repository": map[string]any{"nameWithOwner": "org/repo"}},
		"comments":    map[string]any{"pageInfo": map[string]any{"hasNextPage": th.moreNotes}, "nodes": nodes}}
}

func (fx *threadFixture) glDiscussion(th *threadFx) map[string]any {
	var notes []any
	for _, n := range th.notes {
		note := map[string]any{"id": n.id, "body": n.body, "author": map[string]any{"id": n.author},
			"system": n.system, "internal": n.internal, "resolvable": !n.system, "resolved": th.resolved,
			"created_at": "2026-11-30T10:00:00Z"}
		if len(notes) == 0 {
			note["type"] = "DiffNote"
			note["position"] = map[string]any{"head_sha": fx.head, "new_path": th.path, "new_line": th.line}
		}
		notes = append(notes, note)
	}
	return map[string]any{"id": th.id, "individual_note": false, "notes": notes}
}

func marshal(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func (fx *threadFixture) client(audit func(AuditRecord)) *Client {
	project, prefix := "https://github.com/org/repo", "/repos/org/repo"
	if fx.forge == "gitlab" {
		project, prefix = "https://gitlab.example/prefix/org/repo", "/prefix/api/v4/projects/org%2Frepo"
	}
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		key := req.Method + " " + req.URL.EscapedPath()
		switch {
		case key == "GET "+prefix:
			return jsonResponse(req, 200, `{"visibility":"public"}`), nil
		case fx.forge == "github" && key == "GET "+prefix+"/pulls/7":
			return jsonResponse(req, 200, fmt.Sprintf(`{"number":7,"state":"open","head":{"sha":%q},"html_url":%q}`,
				fx.head, project+"/pull/7")), nil
		case fx.forge == "github" && key == "POST /graphql":
			return fx.githubGraphQL(req), nil
		case fx.forge == "github" && strings.HasPrefix(key, "POST "+prefix+"/pulls/7/comments/") && strings.HasSuffix(key, "/replies"):
			first, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(key, "POST "+prefix+"/pulls/7/comments/"), "/replies"), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("stub: reply path %q has no comment id: %w", key, err)
			}
			for _, th := range fx.threads {
				if th.notes[0].id == first {
					var payload map[string]string
					_ = json.NewDecoder(req.Body).Decode(&payload)
					fx.writes = append(fx.writes, "reply "+th.id)
					id := fx.addNote(th, threadReviewer, payload["body"])
					return jsonResponse(req, 201, fmt.Sprintf(`{"id":%d,"in_reply_to_id":%d,"user":{"id":%d}}`, id, first, threadReviewer)), nil
				}
			}
			return jsonResponse(req, 404, `{"message":"Not Found"}`), nil
		case fx.forge == "gitlab" && key == "GET /prefix/api/v4/user":
			return jsonResponse(req, 200, fmt.Sprintf(`{"id":%d,"username":"fixture"}`, threadReviewer)), nil
		case fx.forge == "gitlab" && key == "GET "+prefix+"/merge_requests/7":
			return jsonResponse(req, 200, fmt.Sprintf(`{"iid":7,"state":"opened","sha":%q,"changes_count":"1","web_url":%q}`,
				fx.head, project+"/-/merge_requests/7")), nil
		case fx.forge == "gitlab" && key == "GET "+prefix+"/merge_requests/7/discussions":
			var rows []any
			for _, th := range fx.threads {
				rows = append(rows, fx.glDiscussion(th))
			}
			resp := jsonResponse(req, 200, marshal(rows))
			if fx.morePages {
				resp.Header.Set("X-Next-Page", "2")
			}
			return resp, nil
		case fx.forge == "gitlab" && strings.HasPrefix(key, "GET "+prefix+"/merge_requests/7/discussions/"):
			th := fx.thread(strings.TrimPrefix(key, "GET "+prefix+"/merge_requests/7/discussions/"))
			if fx.threadReadStatus != 0 {
				return jsonResponse(req, fx.threadReadStatus, `{"message":"unavailable"}`), nil
			}
			if th == nil {
				return jsonResponse(req, 404, `{"message":"404 Not found"}`), nil
			}
			return jsonResponse(req, 200, marshal(fx.glDiscussion(th))), nil
		case fx.forge == "gitlab" && strings.HasPrefix(key, "POST "+prefix+"/merge_requests/7/discussions/") && strings.HasSuffix(key, "/notes"):
			th := fx.thread(strings.TrimSuffix(strings.TrimPrefix(key, "POST "+prefix+"/merge_requests/7/discussions/"), "/notes"))
			var payload map[string]string
			_ = json.NewDecoder(req.Body).Decode(&payload)
			fx.writes = append(fx.writes, "reply "+th.id)
			id := fx.addNote(th, threadReviewer, payload["body"])
			return jsonResponse(req, 201, fmt.Sprintf(`{"id":%d,"body":%q,"author":{"id":%d}}`, id, payload["body"], threadReviewer)), nil
		case fx.forge == "gitlab" && strings.HasPrefix(key, "PUT "+prefix+"/merge_requests/7/discussions/"):
			th := fx.thread(strings.TrimPrefix(key, "PUT "+prefix+"/merge_requests/7/discussions/"))
			fx.writes = append(fx.writes, "resolve "+th.id)
			if fx.resolveStatus != 0 {
				return jsonResponse(req, fx.resolveStatus, `{"message":"403 Forbidden"}`), nil
			}
			th.resolved = true
			return jsonResponse(req, 200, marshal(fx.glDiscussion(th))), nil
		}
		fx.t.Fatalf("unexpected request %s", key)
		return nil, nil
	})
	c, err := New(Config{Forge: fx.forge, ProjectURL: project, Repository: "org/repo", Token: "fixture",
		HTTPClient: &http.Client{Transport: transport}, PublicationNotice: func(string) {}, Audit: audit})
	if err != nil {
		fx.t.Fatal(err)
	}
	return c
}

func (fx *threadFixture) githubGraphQL(req *http.Request) *http.Response {
	var in struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		fx.t.Fatalf("undecodable GraphQL request: %v", err)
	}
	switch {
	case strings.Contains(in.Query, "resolveReviewThread"):
		id, _ := in.Variables["id"].(string)
		fx.writes = append(fx.writes, "resolve "+id)
		if fx.resolveStatus != 0 {
			return jsonResponse(req, fx.resolveStatus, `{"message":"Server Error"}`)
		}
		if fx.resolveGraphQLError != "" {
			return jsonResponse(req, 200, fmt.Sprintf(`{"data":{"resolveReviewThread":null},"errors":[{"type":%q,"message":"Resource not accessible by integration"}]}`,
				fx.resolveGraphQLError))
		}
		fx.thread(id).resolved = true
		return jsonResponse(req, 200, fmt.Sprintf(`{"data":{"resolveReviewThread":{"thread":{"id":%q,"isResolved":true}}}}`, id))
	case strings.Contains(in.Query, "node(id:"):
		if fx.threadReadStatus != 0 {
			return jsonResponse(req, fx.threadReadStatus, `{"message":"Server Error"}`)
		}
		th := fx.thread(in.Variables["id"].(string))
		if th == nil {
			return jsonResponse(req, 200, `{"data":{"node":null}}`)
		}
		return jsonResponse(req, 200, marshal(map[string]any{"data": map[string]any{"node": fx.ghThread(th)}}))
	case strings.Contains(in.Query, "reviewThreads("):
		var nodes []any
		for _, th := range fx.threads {
			nodes = append(nodes, fx.ghThread(th))
		}
		return jsonResponse(req, 200, marshal(map[string]any{"data": map[string]any{"repository": map[string]any{
			"pullRequest": map[string]any{"number": 7, "reviewThreads": map[string]any{
				"pageInfo": map[string]any{"hasNextPage": fx.morePages, "endCursor": "cursor"}, "nodes": nodes}}}}}))
	}
	fx.t.Fatalf("unexpected GraphQL query %s", in.Query)
	return nil
}

func (fx *threadFixture) reply(c *Client, thread, body string, receipt bool) error {
	return c.ReplyToThread(ThreadReply{Number: 7, Head: fx.head, ThreadID: thread, AuthorID: threadReviewer,
		Body: body, MaxVisibility: "public", AlreadyPosted: receipt, WithheldIdentifiers: []string{"withheld-fixture"}})
}

func (fx *threadFixture) resolve(c *Client, thread string, seen []int64) (string, error) {
	return c.ResolveThread(ThreadResolve{Number: 7, Head: fx.head, ThreadID: thread, AuthorID: threadReviewer,
		MaxVisibility: "public", SeenReplies: seen})
}

func replyIDs(th ReviewThread) []int64 {
	var ids []int64
	for _, r := range th.Replies {
		ids = append(ids, r.ID)
	}
	return ids
}

// regression: #7974
func TestThreadListVisibleNotes(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newThreadFixture(t, forge)
			got, err := fx.client(nil).ReviewThreads(7, fx.head)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Complete || len(got.Threads) != 2 {
				t.Fatalf("listing = %+v, want two threads, complete", got)
			}
			first := got.Threads[0]
			if first.ID != fx.threadID(1) || first.Resolved || first.Path != "src/a.go" || first.Line != 12 ||
				first.First.AuthorID != threadReviewer || first.First.Body != "Check the bound." || !first.Complete {
				t.Fatalf("thread = %+v", first)
			}
			if len(first.Replies) != 1 || first.Replies[0].ID != 102 || first.Replies[0].AuthorID != threadHuman ||
				first.Replies[0].CreatedAt != "2026-11-30T10:00:00Z" {
				t.Fatalf("replies = %+v, want only the visible human reply", first.Replies)
			}
			if got.Threads[1].First.AuthorID != threadHuman {
				t.Fatalf("second thread = %+v", got.Threads[1])
			}
		})
	}
}

// regression: #7974
func TestThreadListIncomplete(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newThreadFixture(t, forge)
			fx.morePages = true
			got, err := fx.client(nil).ReviewThreads(7, fx.head)
			if err != nil {
				t.Fatal(err)
			}
			if got.Complete || len(got.Threads) == 0 {
				t.Fatalf("listing past the page bound = complete %v with %d threads, want incomplete", got.Complete, len(got.Threads))
			}
		})
	}
	t.Run("github-thread", func(t *testing.T) {
		fx := newThreadFixture(t, "github")
		fx.threads[0].moreNotes = true
		got, err := fx.client(nil).ReviewThreads(7, fx.head)
		if err != nil {
			t.Fatal(err)
		}
		if got.Complete || got.Threads[0].Complete || !got.Threads[1].Complete {
			t.Fatalf("thread with more comments: listing complete %v, threads %v/%v", got.Complete,
				got.Threads[0].Complete, got.Threads[1].Complete)
		}
		// A thread read in part cannot show that no one replied late, so it is never resolved.
		outcome, err := fx.resolve(fx.client(nil), fx.threadID(1), replyIDs(got.Threads[0]))
		if outcome != ResolveRefused || err == nil || len(fx.writes) != 0 {
			t.Fatalf("resolve on an incomplete thread = %q, %v, writes %v", outcome, err, fx.writes)
		}
	})
}

// regression: #7974
func TestThreadRefusesOtherOpener(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newThreadFixture(t, forge)
			var audit []AuditRecord
			c := fx.client(func(r AuditRecord) { audit = append(audit, r) })
			err := fx.reply(c, fx.threadID(2), "Agreed.", false)
			if err == nil || !strings.Contains(err.Error(), "opened by another account") {
				t.Fatalf("reply to another account's thread = %v", err)
			}
			outcome, err := fx.resolve(c, fx.threadID(2), []int64{})
			if outcome != ResolveRefused || err == nil || !strings.Contains(err.Error(), "opened by another account") {
				t.Fatalf("resolve of another account's thread = %q, %v", outcome, err)
			}
			if len(fx.writes) != 0 {
				t.Fatalf("writes = %v, want none", fx.writes)
			}
			if len(audit) != 2 || audit[0].Result != ResultRefused || audit[1].Result != ResultRefused ||
				audit[0].Thread != fx.threadID(2) || audit[0].Operation != "thread-reply" || audit[1].Operation != "thread-resolve" {
				t.Fatalf("audit = %+v", audit)
			}
			// A thread id that names no thread on this change is refused the same way.
			if err := fx.reply(c, fx.threadID(9), "Agreed.", false); err == nil || !strings.Contains(err.Error(), "not a review thread on this change") {
				t.Fatalf("reply to an unknown thread = %v", err)
			}
		})
	}
	t.Run("github-other-change", func(t *testing.T) {
		fx := newThreadFixture(t, "github")
		fx.threads[0].change = 8
		err := fx.reply(fx.client(nil), fx.threadID(1), "Agreed.", false)
		if err == nil || !strings.Contains(err.Error(), "not a review thread on this change") || len(fx.writes) != 0 {
			t.Fatalf("reply to a thread on another change = %v, writes %v", err, fx.writes)
		}
	})
}

// regression: #7974
func TestThreadRefusesMovedHead(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newThreadFixture(t, forge)
			c := fx.client(nil)
			reviewed := fx.head
			listed, err := c.ReviewThreads(7, reviewed)
			if err != nil {
				t.Fatal(err)
			}
			fx.head = strings.Repeat("b", 40)
			err = c.ReplyToThread(ThreadReply{Number: 7, Head: reviewed, ThreadID: fx.threadID(1), AuthorID: threadReviewer,
				Body: "Thanks.", MaxVisibility: "public", WithheldIdentifiers: []string{"withheld-fixture"}})
			if err == nil || !strings.Contains(err.Error(), "differs from current head") {
				t.Fatalf("reply at a moved head = %v", err)
			}
			outcome, err := c.ResolveThread(ThreadResolve{Number: 7, Head: reviewed, ThreadID: fx.threadID(1),
				AuthorID: threadReviewer, MaxVisibility: "public", SeenReplies: replyIDs(listed.Threads[0])})
			if outcome != ResolveRefused || err == nil || !strings.Contains(err.Error(), "differs from current head") {
				t.Fatalf("resolve at a moved head = %q, %v", outcome, err)
			}
			if _, err := c.ReviewThreads(7, reviewed); err == nil || !strings.Contains(err.Error(), "differs from current head") {
				t.Fatalf("listing at a moved head = %v", err)
			}
			if len(fx.writes) != 0 {
				t.Fatalf("writes = %v, want none", fx.writes)
			}
		})
	}
}

// regression: #7974
func TestResolveRefusesLateReply(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newThreadFixture(t, forge)
			c := fx.client(nil)
			listed, err := c.ReviewThreads(7, fx.head)
			if err != nil {
				t.Fatal(err)
			}
			seen := replyIDs(listed.Threads[0])
			// The reviewer's own reply after the read does not block the resolve; a human's does.
			fx.addNote(fx.threads[0], threadHuman, "Wait, one more thing.")
			outcome, err := fx.resolve(c, fx.threadID(1), seen)
			if outcome != ResolveRefused || err == nil || !strings.Contains(err.Error(), "replied to the thread since it was read") {
				t.Fatalf("resolve after a late human reply = %q, %v", outcome, err)
			}
			if len(fx.writes) != 0 {
				t.Fatalf("writes = %v, want none", fx.writes)
			}
			fx.threads[0].notes = fx.threads[0].notes[:len(fx.threads[0].notes)-1]
			if err := fx.reply(c, fx.threadID(1), "Done, resolving.", false); err != nil {
				t.Fatal(err)
			}
			outcome, err = fx.resolve(c, fx.threadID(1), seen)
			if outcome != ResolveDone || err != nil || !fx.threads[0].resolved {
				t.Fatalf("resolve after the reviewer's own reply = %q, %v", outcome, err)
			}
			outcome, err = fx.resolve(c, fx.threadID(1), seen)
			if outcome != ResolveAlready || err != nil || len(fx.writes) != 2 {
				t.Fatalf("second resolve = %q, %v, writes %v", outcome, err, fx.writes)
			}
		})
	}
}

// regression: #7974
func TestThreadReplyDedupe(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newThreadFixture(t, forge)
			var audit []AuditRecord
			c := fx.client(func(r AuditRecord) { audit = append(audit, r) })
			const body = "Fixed by the follow-up commit."
			if err := fx.reply(c, fx.threadID(1), body, true); err != nil {
				t.Fatal(err)
			}
			if len(fx.writes) != 0 || len(audit) != 1 || audit[0].Result != ResultPresent {
				t.Fatalf("reply with a held receipt: writes %v, audit %+v", fx.writes, audit)
			}
			if err := fx.reply(c, fx.threadID(1), body, false); err != nil {
				t.Fatal(err)
			}
			posted := fx.threads[0].notes[len(fx.threads[0].notes)-1]
			key := ThreadReplyKey(7, fx.threadID(1), fx.head, body)
			if len(fx.writes) != 1 || !strings.HasPrefix(posted.body, body+"\n\n") || !strings.Contains(posted.body, "key="+key) ||
				audit[1].Result != ResultPosted || audit[1].Key != key || audit[1].ForgeID != posted.id {
				t.Fatalf("first reply: writes %v, body %q, audit %+v", fx.writes, posted.body, audit[1])
			}
			// The receipt was lost: the marker on the posted reply still stops a second copy.
			if err := fx.reply(c, fx.threadID(1), body, false); err != nil {
				t.Fatal(err)
			}
			if len(fx.writes) != 1 || audit[2].Result != ResultPresent || audit[2].ForgeID != posted.id {
				t.Fatalf("repeated reply: writes %v, audit %+v", fx.writes, audit[2])
			}
			// The receipt is honoured only after the checks pass.
			if err := fx.reply(c, fx.threadID(2), body, true); err == nil {
				t.Fatal("a held receipt bypassed the ownership check")
			}
			if err := fx.reply(c, fx.threadID(1), "see withheld-fixture", false); err == nil || len(fx.writes) != 1 {
				t.Fatalf("a body failing the scans was not refused: %v", err)
			}
			if err := fx.reply(c, fx.threadID(1), strings.Repeat("x", 16*1024), false); err == nil || len(fx.writes) != 1 {
				t.Fatalf("an oversized body was not refused: %v", err)
			}
		})
	}
}

// regression: #7974
func TestResolveOutcomesAreDistinct(t *testing.T) {
	cases := []struct {
		name    string
		forge   string
		set     func(*threadFixture)
		want    string
		resolve int // resolve requests sent
	}{
		{"gitlab-reporter", "gitlab", func(fx *threadFixture) { fx.resolveStatus = http.StatusForbidden }, ResolveRefused, 1},
		{"github-forbidden", "github", func(fx *threadFixture) { fx.resolveGraphQLError = "FORBIDDEN" }, ResolveRefused, 1},
		{"github-insufficient-permission", "github", func(fx *threadFixture) { fx.resolveStatus = http.StatusUnauthorized }, ResolveRefused, 1},
		{"gitlab-read-failed", "gitlab", func(fx *threadFixture) { fx.threadReadStatus = http.StatusInternalServerError }, ResolveNotSent, 0},
		{"github-read-failed", "github", func(fx *threadFixture) { fx.threadReadStatus = http.StatusInternalServerError }, ResolveNotSent, 0},
		{"gitlab-ambiguous", "gitlab", func(fx *threadFixture) { fx.resolveStatus = http.StatusBadGateway }, ResolveAmbiguous, 1},
		{"github-ambiguous", "github", func(fx *threadFixture) { fx.resolveStatus = http.StatusBadGateway }, ResolveAmbiguous, 1},
		{"gitlab-done", "gitlab", func(*threadFixture) {}, ResolveDone, 1},
		{"github-done", "github", func(*threadFixture) {}, ResolveDone, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newThreadFixture(t, tc.forge)
			tc.set(fx)
			var audit []AuditRecord
			c := fx.client(func(r AuditRecord) { audit = append(audit, r) })
			outcome, err := fx.resolve(c, fx.threadID(1), []int64{102})
			if outcome != tc.want || (err == nil) != (tc.want == ResolveDone) || len(fx.writes) != tc.resolve {
				t.Fatalf("outcome %q, err %v, writes %v; want %q with %d resolve requests", outcome, err, fx.writes, tc.want, tc.resolve)
			}
			wantAudit := map[string]string{ResolveDone: ResultPosted, ResolveRefused: ResultRefused,
				ResolveNotSent: ResultFailed, ResolveAmbiguous: ResultFailed}[tc.want]
			if len(audit) != 1 || audit[0].Result != wantAudit || audit[0].Operation != "thread-resolve" {
				t.Fatalf("audit = %+v, want one %s record", audit, wantAudit)
			}
			if tc.want == ResolveNotSent || tc.want == ResolveAmbiguous {
				if !strings.HasPrefix(audit[0].Reason, tc.want+": ") {
					t.Fatalf("audit reason %q does not name the %s outcome", audit[0].Reason, tc.want)
				}
			}
		})
	}
}
