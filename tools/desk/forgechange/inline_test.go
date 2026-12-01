package forgechange

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const inlineAuthor = 41

// inlineFile is one changed file the GitLab fixture serves.
type inlineFile struct {
	oldPath, newPath, diff string
	renamed, deleted       bool
}

// inlineFixture is a stateful forge: posted comments are listed back on the next read,
// and the head moves once moveAfter writes have been attempted, or once the change has
// been read moveAfterReads times.
type inlineFixture struct {
	t               *testing.T
	forge           string
	head, movedHead string
	moveAfter       int // 0 = never
	moveAfterReads  int // 0 = never
	changeReads     int
	refuseLines     map[int]bool // lines the forge refuses to place
	refuseStatus    int          // GitHub's status for a refused review; 0 = 422
	misplaceEcho    bool         // GitLab answers a note on the line after the requested one
	files           []inlineFile
	visibility      string
	userID          int64 // GitLab GET /user
	writes          []map[string]any
	requests        []string
	existing        []string // JSON objects listed as existing inline comments
	nextID          int64
}

func (fx *inlineFixture) current() string {
	if fx.moveAfter > 0 && len(fx.writes) >= fx.moveAfter {
		return fx.movedHead
	}
	if fx.moveAfterReads > 0 && fx.changeReads > fx.moveAfterReads {
		return fx.movedHead
	}
	return fx.head
}

func (fx *inlineFixture) client(audit func(AuditRecord)) *Client {
	project, prefix := "https://github.com/org/repo", "/repos/org/repo"
	if fx.forge == "gitlab" {
		project, prefix = "https://gitlab.example/prefix/org/repo", "/prefix/api/v4/projects/org%2Frepo"
	}
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		key := req.Method + " " + req.URL.EscapedPath()
		fx.requests = append(fx.requests, key)
		switch {
		case key == "GET "+prefix:
			return jsonResponse(req, 200, fmt.Sprintf(`{"visibility":%q}`, fx.visibility)), nil
		case fx.forge == "github" && key == "GET "+prefix+"/pulls/7":
			fx.changeReads++
			return jsonResponse(req, 200, fmt.Sprintf(`{"number":7,"state":"open","head":{"sha":%q},"html_url":%q}`,
				fx.current(), project+"/pull/7")), nil
		case fx.forge == "github" && key == "GET "+prefix+"/pulls/7/comments":
			return jsonResponse(req, 200, "["+strings.Join(fx.existing, ",")+"]"), nil
		case fx.forge == "github" && key == "POST "+prefix+"/pulls/7/reviews":
			payload := fx.decode(req)
			for _, raw := range payload["comments"].([]any) {
				if fx.refuseLines[int(raw.(map[string]any)["line"].(float64))] {
					status := fx.refuseStatus
					if status == 0 {
						status = 422
					}
					return jsonResponse(req, status, `{"message":"Validation Failed"}`), nil
				}
			}
			fx.nextID++
			for _, raw := range payload["comments"].([]any) {
				fx.listBack(raw.(map[string]any)["body"].(string), inlineAuthor)
			}
			return jsonResponse(req, 200, fmt.Sprintf(`{"id":%d,"commit_id":%q,"user":{"id":%d}}`,
				900+fx.nextID, payload["commit_id"], inlineAuthor)), nil
		case fx.forge == "gitlab" && key == "GET /prefix/api/v4/user":
			return jsonResponse(req, 200, fmt.Sprintf(`{"id":%d,"username":"fixture"}`, fx.userID)), nil
		case fx.forge == "gitlab" && key == "GET "+prefix+"/merge_requests/7":
			fx.changeReads++
			return jsonResponse(req, 200, fmt.Sprintf(`{"iid":7,"state":"opened","sha":%q,"changes_count":"%d","web_url":%q,`+
				`"diff_refs":{"base_sha":%q,"start_sha":%q,"head_sha":%q}}`, fx.current(), len(fx.files),
				project+"/-/merge_requests/7", strings.Repeat("e", 40), strings.Repeat("f", 40), fx.current())), nil
		case fx.forge == "gitlab" && key == "GET "+prefix+"/merge_requests/7/diffs":
			var rows []string
			for _, f := range fx.files {
				raw, _ := json.Marshal(map[string]any{"old_path": f.oldPath, "new_path": f.newPath, "diff": f.diff,
					"renamed_file": f.renamed, "deleted_file": f.deleted})
				rows = append(rows, string(raw))
			}
			return jsonResponse(req, 200, "["+strings.Join(rows, ",")+"]"), nil
		case fx.forge == "gitlab" && key == "GET "+prefix+"/merge_requests/7/notes":
			return jsonResponse(req, 200, "["+strings.Join(fx.existing, ",")+"]"), nil
		case fx.forge == "gitlab" && key == "POST "+prefix+"/merge_requests/7/discussions":
			payload := fx.decode(req)
			pos := payload["position"].(map[string]any)
			line := int(pos["new_line"].(float64))
			if fx.refuseLines[line] {
				return jsonResponse(req, 400, `{"message":"400 Bad request - Note {:line_code=>[\"can't be blank\"]}"}`), nil
			}
			fx.nextID++
			id := 500 + fx.nextID
			fx.listBack(payload["body"].(string), fx.userID)
			echoLine := line
			if fx.misplaceEcho {
				echoLine++
			}
			note, _ := json.Marshal(map[string]any{"id": id, "type": "DiffNote", "body": payload["body"],
				"author": map[string]any{"id": fx.userID}, "position": map[string]any{"head_sha": pos["head_sha"],
					"new_path": pos["new_path"], "new_line": echoLine, "old_path": pos["old_path"]}})
			return jsonResponse(req, 201, fmt.Sprintf(`{"id":"d%d","notes":[%s]}`, id, note)), nil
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

func (fx *inlineFixture) decode(req *http.Request) map[string]any {
	var payload map[string]any
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		fx.t.Fatalf("undecodable write payload: %v", err)
	}
	fx.writes = append(fx.writes, payload)
	return payload
}

func (fx *inlineFixture) listBack(body string, author int64) {
	raw, _ := json.Marshal(map[string]any{"id": 700 + len(fx.existing), "body": body, "user": map[string]any{"id": author},
		"author": map[string]any{"id": author}})
	fx.existing = append(fx.existing, string(raw))
}

func newInlineFixture(t *testing.T, forge string) *inlineFixture {
	return &inlineFixture{t: t, forge: forge, head: strings.Repeat("a", 40), movedHead: strings.Repeat("b", 40),
		visibility: "private", userID: inlineAuthor, refuseLines: map[int]bool{},
		files: []inlineFile{{oldPath: "app.go", newPath: "app.go", diff: "@@ -1,3 +1,4 @@\n one\n+two\n three\n four\n"}}}
}

func inlineReview(fx *inlineFixture, comments ...InlineComment) InlineReview {
	return InlineReview{Number: 7, Head: fx.head, MaxVisibility: "private", AuthorID: inlineAuthor, Comments: comments}
}

type auditLog []AuditRecord

func (a *auditLog) sink(rec AuditRecord) { *a = append(*a, rec) }

func (a auditLog) results() []string {
	out := make([]string, 0, len(a))
	for _, rec := range a {
		out = append(out, rec.Result)
	}
	return out
}

func outcomeResults(outcomes []InlineOutcome) []string {
	out := make([]string, 0, len(outcomes))
	for _, o := range outcomes {
		out = append(out, o.Result)
	}
	return out
}

func sameResults(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
}

// regression: #7853
func TestInlineMovedHead(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newInlineFixture(t, forge)
			fx.moveAfter, fx.movedHead = -1, strings.Repeat("b", 40)
			fx.head = strings.Repeat("a", 40)
			var audit auditLog
			c := fx.client(audit.sink)
			review := inlineReview(fx, InlineComment{Path: "app.go", Line: 2, Body: "Check this."})
			review.Head = strings.Repeat("c", 40) // the change is at a, not at the reviewed head
			outcomes, err := c.PublishReviewComments(review)
			if err == nil || !strings.Contains(err.Error(), "differs from current head") {
				t.Fatalf("error = %v, want a moved-head refusal", err)
			}
			if len(fx.writes) != 0 || len(outcomes) != 0 {
				t.Fatalf("writes %d, outcomes %v after a moved head", len(fx.writes), outcomes)
			}
			sameResults(t, "audit", audit.results(), ResultRefused)
		})
	}
}

// regression: #7853
func TestInlineHeadMovesMidRun(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newInlineFixture(t, forge)
			fx.moveAfter = 1
			if forge == "github" {
				fx.refuseLines[4] = true // the whole review is refused, so each comment is written alone
			}
			var audit auditLog
			c := fx.client(audit.sink)
			outcomes, err := c.PublishReviewComments(inlineReview(fx,
				InlineComment{Path: "app.go", Line: 2, Body: "First."},
				InlineComment{Path: "app.go", Line: 3, Body: "Second."},
				InlineComment{Path: "app.go", Line: 4, Body: "Third."}))
			if err == nil || !strings.Contains(err.Error(), "differs from current head") {
				t.Fatalf("error = %v, want the head check before the next write", err)
			}
			if len(fx.writes) != 1 {
				t.Fatalf("writes = %d, want only the write before the head moved", len(fx.writes))
			}
			if forge == "gitlab" {
				sameResults(t, "outcomes", outcomeResults(outcomes), ResultPosted)
				sameResults(t, "audit", audit.results(), ResultPosted, ResultFailed, ResultFailed)
				return
			}
			sameResults(t, "outcomes", outcomeResults(outcomes))
			sameResults(t, "audit", audit.results(), ResultFailed, ResultFailed, ResultFailed)
		})
	}
}

// regression: F1 on #7883
func TestInlineHeadMovesBeforeBatch(t *testing.T) {
	fx := newInlineFixture(t, "github")
	fx.moveAfterReads = 1 // the guard reads the reviewed head; the head moves before the review
	var audit auditLog
	c := fx.client(audit.sink)
	outcomes, err := c.PublishReviewComments(inlineReview(fx,
		InlineComment{Path: "app.go", Line: 2, Body: "First."},
		InlineComment{Path: "app.go", Line: 3, Body: "Second."}))
	if err == nil || !strings.Contains(err.Error(), "differs from current head") {
		t.Fatalf("error = %v, want the head check before the review", err)
	}
	if len(fx.writes) != 0 {
		t.Fatalf("writes = %d, want none after the head moved", len(fx.writes))
	}
	sameResults(t, "outcomes", outcomeResults(outcomes))
	sameResults(t, "audit", audit.results(), ResultFailed, ResultFailed)
}

// regression: F2 on #7883
func TestInlineGitHubBadRequest(t *testing.T) {
	fx := newInlineFixture(t, "github")
	fx.refuseLines[3], fx.refuseStatus = true, 400
	var audit auditLog
	c := fx.client(audit.sink)
	outcomes, err := c.PublishReviewComments(inlineReview(fx,
		InlineComment{Path: "app.go", Line: 2, Body: "First."},
		InlineComment{Path: "app.go", Line: 3, Body: "Second."},
		InlineComment{Path: "app.go", Line: 4, Body: "Third."}))
	if err == nil {
		t.Fatal("a GitHub 400 must stop the run, not settle comments unplaceable")
	}
	if len(fx.writes) != 1 {
		t.Fatalf("writes = %d, want only the refused review", len(fx.writes))
	}
	sameResults(t, "outcomes", outcomeResults(outcomes))
	sameResults(t, "audit", audit.results(), ResultFailed, ResultFailed, ResultFailed)
}

// regression: F3 on #7883
func TestInlineUnconfirmedWrite(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newInlineFixture(t, forge)
			var audit auditLog
			c := fx.client(audit.sink)
			review := inlineReview(fx, InlineComment{Path: "app.go", Line: 2, Body: "First."},
				InlineComment{Path: "app.go", Line: 3, Body: "Second."})
			// GitHub: the review lands as the fixture's account, not the one the caller named.
			// GitLab: the note lands on another line than the one requested.
			landed := 2 // one batch review carries both comments
			if forge == "github" {
				review.AuthorID = inlineAuthor + 1
			} else {
				fx.misplaceEcho, landed = true, 1 // the run stops after the first discussion
			}
			if _, err := c.PublishReviewComments(review); err == nil || !strings.Contains(err.Error(), "could not be verified") {
				t.Fatalf("error = %v, want an unconfirmed write", err)
			}
			sameResults(t, "audit", audit.results(), ResultFailed, ResultFailed)
			for i, rec := range audit {
				if (rec.ForgeID >= 1) != (i < landed) {
					t.Fatalf("failed record %d %+v: want a forge id only on the comments the landed write carried", i+1, rec)
				}
			}
		})
	}
}

// regression: #7853
func TestInlineUnplaceableLine(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newInlineFixture(t, forge)
			fx.refuseLines[3] = true
			var audit auditLog
			c := fx.client(audit.sink)
			outcomes, err := c.PublishReviewComments(inlineReview(fx,
				InlineComment{Path: "app.go", Line: 2, Body: "First."},
				InlineComment{Path: "app.go", Line: 3, Body: "Second."},
				InlineComment{Path: "app.go", Line: 4, Body: "Third."}))
			if err != nil {
				t.Fatal(err)
			}
			sameResults(t, "outcomes", outcomeResults(outcomes), ResultPosted, ResultUnplaceable, ResultPosted)
			sameResults(t, "audit", audit.results(), ResultPosted, ResultUnplaceable, ResultPosted)
			want := 3 // one write per comment
			if forge == "github" {
				want = 4 // the refused review, then one review per comment
			}
			if len(fx.writes) != want {
				t.Fatalf("writes = %d, want %d", len(fx.writes), want)
			}
		})
	}
}

// regression: #7853
func TestInlineRepeatRun(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newInlineFixture(t, forge)
			comments := []InlineComment{{Path: "app.go", Line: 2, Body: "First."}, {Path: "app.go", Line: 3, Body: "Second."}}
			var audit auditLog
			c := fx.client(audit.sink)
			if _, err := c.PublishReviewComments(inlineReview(fx, comments...)); err != nil {
				t.Fatal(err)
			}
			first := len(fx.writes)
			outcomes, err := c.PublishReviewComments(inlineReview(fx, comments...))
			if err != nil {
				t.Fatal(err)
			}
			if len(fx.writes) != first {
				t.Fatalf("repeat run wrote %d more times", len(fx.writes)-first)
			}
			sameResults(t, "outcomes", outcomeResults(outcomes), ResultPresent, ResultPresent)
			for _, o := range outcomes {
				if o.ForgeID < 1 {
					t.Fatalf("already-present outcome %+v names no forge comment", o)
				}
			}

			// A receipt the caller holds also suppresses the write without a marker.
			fx.existing = nil
			receipt := comments
			receipt[0].AlreadyPosted, receipt[1].AlreadyPosted = true, true
			if _, err := c.PublishReviewComments(inlineReview(fx, receipt...)); err != nil {
				t.Fatal(err)
			}
			if len(fx.writes) != first {
				t.Fatal("a held receipt did not suppress the write")
			}
		})
	}
}

// regression: #7853
func TestInlineRepeatAfterPartial(t *testing.T) {
	fx := newInlineFixture(t, "gitlab")
	fx.moveAfter = 1
	comments := []InlineComment{{Path: "app.go", Line: 2, Body: "First."}, {Path: "app.go", Line: 3, Body: "Second."}}
	var audit auditLog
	c := fx.client(audit.sink)
	if _, err := c.PublishReviewComments(inlineReview(fx, comments...)); err == nil {
		t.Fatal("first run should stop when the head moves")
	}
	fx.moveAfter = 0 // the head is back where it was reviewed
	outcomes, err := c.PublishReviewComments(inlineReview(fx, comments...))
	if err != nil {
		t.Fatal(err)
	}
	sameResults(t, "outcomes", outcomeResults(outcomes), ResultPresent, ResultPosted)
	if len(fx.writes) != 2 {
		t.Fatalf("writes = %d, want the first comment once and the second once", len(fx.writes))
	}
}

// regression: #7853
func TestInlineGitLabRenamedFile(t *testing.T) {
	fx := newInlineFixture(t, "gitlab")
	fx.files = []inlineFile{{oldPath: "old/name.go", newPath: "new/name.go", renamed: true,
		diff: "@@ -1,3 +1,4 @@\n one\n+two\n three\n four\n@@ -10,2 +11,2 @@\n ten\n-eleven\n+eleven!\n"}}
	var audit auditLog
	c := fx.client(audit.sink)
	_, err := c.PublishReviewComments(inlineReview(fx,
		InlineComment{Path: "new/name.go", Line: 2, Body: "Added line."},
		InlineComment{Path: "new/name.go", Line: 3, Body: "Unchanged line."},
		InlineComment{Path: "new/name.go", Line: 8, Body: "Line between hunks."}))
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		newLine, oldLine float64
	}
	for i, w := range []want{{2, 0}, {3, 2}, {8, 7}} {
		pos := fx.writes[i]["position"].(map[string]any)
		if pos["old_path"] != "old/name.go" || pos["new_path"] != "new/name.go" || pos["position_type"] != "text" {
			t.Fatalf("comment %d position %v does not name the path before the rename", i+1, pos)
		}
		if pos["head_sha"] != fx.head || pos["base_sha"] != strings.Repeat("e", 40) || pos["start_sha"] != strings.Repeat("f", 40) {
			t.Fatalf("comment %d position %v does not carry the diff refs", i+1, pos)
		}
		old, hasOld := pos["old_line"]
		if pos["new_line"] != w.newLine || (w.oldLine == 0) == hasOld || (hasOld && old != w.oldLine) {
			t.Fatalf("comment %d lines = new %v old %v, want new %v old %v", i+1, pos["new_line"], old, w.newLine, w.oldLine)
		}
	}
}

func TestInlineGitLabPathNotInDiff(t *testing.T) {
	fx := newInlineFixture(t, "gitlab")
	var audit auditLog
	c := fx.client(audit.sink)
	outcomes, err := c.PublishReviewComments(inlineReview(fx,
		InlineComment{Path: "other.go", Line: 1, Body: "Not in the diff."},
		InlineComment{Path: "app.go", Line: 2, Body: "In the diff."}))
	if err != nil {
		t.Fatal(err)
	}
	sameResults(t, "outcomes", outcomeResults(outcomes), ResultUnplaceable, ResultPosted)
	if len(fx.writes) != 1 {
		t.Fatalf("writes = %d, want only the placeable comment", len(fx.writes))
	}
}

func TestInlineGitHubRequestShape(t *testing.T) {
	fx := newInlineFixture(t, "github")
	var audit auditLog
	c := fx.client(audit.sink)
	comment := InlineComment{Path: "app.go", Line: 2, Body: "Check this."}
	if _, err := c.PublishReviewComments(inlineReview(fx, comment)); err != nil {
		t.Fatal(err)
	}
	payload := fx.writes[0]
	if payload["commit_id"] != fx.head || payload["event"] != "COMMENT" {
		t.Fatalf("review payload %v is not a COMMENT review at the reviewed head", payload)
	}
	got := payload["comments"].([]any)[0].(map[string]any)
	key := InlineCommentKey(fx.head, comment)
	if got["path"] != "app.go" || got["line"] != float64(2) || got["side"] != "RIGHT" ||
		!strings.HasPrefix(got["body"].(string), "Check this.") || !strings.Contains(got["body"].(string), "key="+key) {
		t.Fatalf("review comment %v", got)
	}
	if len(audit) != 1 || audit[0].Key != key || audit[0].Operation != "inline-comment" || audit[0].Repository != "org/repo" ||
		audit[0].Head != fx.head || audit[0].ForgeID < 1 {
		t.Fatalf("audit %+v", audit)
	}
}

func TestInlineRefusesBeforeAnyRead(t *testing.T) {
	for _, tc := range []struct {
		name, forge, wantErr string
		noAudit              bool
		edit                 func(*InlineReview)
	}{
		{name: "no audit sink", forge: "gitlab", noAudit: true, wantErr: "audit sink"},
		{name: "no comments", forge: "gitlab", wantErr: "between 1 and", edit: func(r *InlineReview) { r.Comments = nil }},
		{name: "github without account", forge: "github", wantErr: "account id", edit: func(r *InlineReview) { r.AuthorID = 0 }},
		{name: "absolute path", forge: "gitlab", wantErr: "relative file path", edit: func(r *InlineReview) { r.Comments[0].Path = "/etc/x" }},
		{name: "parent path", forge: "gitlab", wantErr: "relative file path", edit: func(r *InlineReview) { r.Comments[0].Path = "a/../b" }},
		{name: "zero line", forge: "gitlab", wantErr: "line must be positive", edit: func(r *InlineReview) { r.Comments[0].Line = 0 }},
		{name: "empty body", forge: "gitlab", wantErr: "body must contain", edit: func(r *InlineReview) { r.Comments[0].Body = " " }},
		{name: "oversize body", forge: "github", wantErr: "body must contain",
			edit: func(r *InlineReview) { r.Comments[0].Body = strings.Repeat("x", 16*1024) }},
		{name: "forged marker", forge: "gitlab", wantErr: "marker", edit: func(r *InlineReview) {
			r.Comments[0].Body = "x <!-- assay:inline-comment key=" + strings.Repeat("0", 24) + " head=" + strings.Repeat("a", 40) + " -->"
		}},
		{name: "repeated comment", forge: "gitlab", wantErr: "repeats", edit: func(r *InlineReview) {
			r.Comments = append(r.Comments, r.Comments[0])
		}},
		{name: "short head", forge: "github", wantErr: "full reviewed head", edit: func(r *InlineReview) { r.Head = "abc" }},
	} {
		t.Run(tc.forge+"/"+tc.name, func(t *testing.T) {
			fx := newInlineFixture(t, tc.forge)
			var audit auditLog
			sink := audit.sink
			if tc.noAudit {
				sink = nil
			}
			c := fx.client(sink)
			review := inlineReview(fx, InlineComment{Path: "app.go", Line: 2, Body: "Check this."})
			if tc.edit != nil {
				tc.edit(&review)
			}
			_, err := c.PublishReviewComments(review)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
			if len(fx.requests) != 0 {
				t.Fatalf("refusal made requests %v", fx.requests)
			}
		})
	}
}

// regression: #7853
func TestInlineScansEveryBody(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		for _, tc := range []struct {
			name, visibility, scope, body, wantErr string
			withheld                               []string
		}{
			{name: "personal data", visibility: "private", scope: "private", body: "Contact owner" + "@" + "fixture.company",
				wantErr: "pii.email"},
			{name: "withheld identifier", visibility: "public", scope: "public", body: "About restricted-fixture.",
				withheld: []string{"Restricted-Fixture"}, wantErr: "withheld.identifier"},
			{name: "visibility widened", visibility: "public", scope: "private", body: "Fine.", wantErr: "visibility exceeds"},
		} {
			t.Run(forge+"/"+tc.name, func(t *testing.T) {
				fx := newInlineFixture(t, forge)
				fx.visibility = tc.visibility
				var audit auditLog
				c := fx.client(audit.sink)
				review := inlineReview(fx, InlineComment{Path: "app.go", Line: 2, Body: "Clean first comment."},
					InlineComment{Path: "app.go", Line: 3, Body: tc.body})
				review.MaxVisibility, review.WithheldIdentifiers = tc.scope, tc.withheld
				_, err := c.PublishReviewComments(review)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				if len(fx.writes) != 0 {
					t.Fatalf("a refused body still wrote %d times", len(fx.writes))
				}
				sameResults(t, "audit", audit.results(), ResultRefused, ResultRefused)
			})
		}
	}
}

func TestInlineGitLabAccountMismatch(t *testing.T) {
	fx := newInlineFixture(t, "gitlab")
	fx.userID = 99
	var audit auditLog
	c := fx.client(audit.sink)
	_, err := c.PublishReviewComments(inlineReview(fx, InlineComment{Path: "app.go", Line: 2, Body: "Check this."}))
	if err == nil || !strings.Contains(err.Error(), "does not match") || len(fx.writes) != 0 {
		t.Fatalf("error = %v, writes %d", err, len(fx.writes))
	}
}

func TestInlineOtherAccountMarker(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) {
			fx := newInlineFixture(t, forge)
			comment := InlineComment{Path: "app.go", Line: 2, Body: "Check this."}
			key := InlineCommentKey(fx.head, comment)
			fx.listBack("copied <!-- assay:inline-comment key="+key+" head="+fx.head+" -->", 77)
			var audit auditLog
			c := fx.client(audit.sink)
			outcomes, err := c.PublishReviewComments(inlineReview(fx, comment))
			if err != nil {
				t.Fatal(err)
			}
			sameResults(t, "outcomes", outcomeResults(outcomes), ResultPosted)
		})
	}
}

func TestCommentReactionAudit(t *testing.T) {
	for _, f := range reactionForges() {
		t.Run(f.forge, func(t *testing.T) {
			head := strings.Repeat("a", 40)
			var requests []string
			var writes []map[string]any
			var audit auditLog
			c := reactionClient(t, f, reactionFixture{visibility: "private", state: "open", current: head, audit: audit.sink},
				&requests, &writes)
			_ = c.AddReaction(Reaction{Number: 7, Head: head, Content: "eyes", MaxVisibility: "private"})
			_ = c.PublishComment(Publication{Number: 7, Head: head, Body: "Review finished.", MaxVisibility: "private"})
			_ = c.PublishComment(Publication{Number: 7, Head: strings.Repeat("b", 40), Body: "Review finished.", MaxVisibility: "private"})
			sameResults(t, "audit", audit.results(), ResultPosted, ResultPosted, ResultRefused)
			if audit[0].Operation != "reaction" || audit[1].Operation != "comment" || audit[1].ForgeID != 19 {
				t.Fatalf("audit %+v", audit)
			}
		})
	}
}
