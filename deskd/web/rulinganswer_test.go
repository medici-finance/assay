package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/answer"
	"github.com/medici-finance/assay/deskd/internal/domain"
	"github.com/medici-finance/assay/deskd/internal/identity"
)

// gateWriter is the platform holding one decision issue; it counts what is written to it.
type gateWriter struct {
	pilotFake
	body   string
	writes *int
}

func (g gateWriter) CurrentState(context.Context, answer.Ref) (answer.IssueState, error) {
	return answer.IssueState{Body: g.body}, nil
}
func (g gateWriter) Comment(context.Context, answer.Ref, string) error { *g.writes++; return nil }
func (g gateWriter) Close(context.Context, answer.Ref) error           { *g.writes++; return nil }

// The desk tools' composed issues give the page no options, so it can send only text. Such an
// answer posts nothing, and the page shows the reason and a way to rule that works.
//
// regression: #9628
func TestComposedIssueAnswerPage(t *testing.T) {
	bodies, err := filepath.Glob("../../tools/desk/internal/deskkit/testdata/decisionreply/*/body.golden")
	if err != nil || len(bodies) == 0 {
		t.Fatalf("no composed bodies: %v", err)
	}
	for _, file := range bodies {
		t.Run(filepath.Base(filepath.Dir(file)), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			iss := adapter.RawIssue{Number: 11, Title: "decide", Body: string(raw), Labels: []string{"needs-decision"},
				URL: issueURL(11), CreatedAt: time.Now().Add(-time.Hour)}
			parsed := adapter.ParseOptions(iss.Body)
			esc := domain.Escalation{ID: "IT1", Cell: "assay", Automation: attributed(true), Kind: domain.KindNeedsDecision,
				Provenance: domain.AgentRaised, Urgency: domain.UrgencyRoutine, Title: iss.Title, Situation: iss.Body,
				Options: parsed.Options, Rev: parsed.Rev, FiledAt: iss.CreatedAt}
			db := seed(t, []domain.Escalation{esc}, map[domain.EscalationID]adapter.RawIssue{"IT1": iss})
			_, page := renderWithViewer(t, db, "/item/IT1", fakeViewer{identity.ViewerInfo{
				Authenticated: true, Login: "operator", CanAnswer: true, CanComment: true, Capability: "answerer"}})
			if strings.Contains(page, `id="options"`) || !strings.Contains(page, "Write your answer") {
				t.Fatal("the page offers options for this issue: test the answer it sends with one")
			}

			writes := 0
			fake := gateWriter{body: iss.Body, writes: &writes}
			srv := httptest.NewServer((&answer.Handlers{
				Service:  answer.NewService(fake, nil, nil, time.Now),
				Sessions: answer.NewSessionStore(nil, func() bool { return true }), Lookup: fake, Credential: fake,
				AuthLogin: func(*http.Request) (string, bool) { return "operator", true },
			}).Handler())
			defer srv.Close()
			begun, err := http.Post(srv.URL+"/session/begin", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := begun.Body.Close(); err != nil {
				t.Error(err)
			}
			if len(begun.Cookies()) != 1 {
				t.Fatalf("no session: %s", begun.Status)
			}
			cookie := begun.Cookies()[0].Name + "=" + begun.Cookies()[0].Value

			req, _ := http.NewRequest(http.MethodPost, srv.URL+"/answer/IT1", strings.NewReader(url.Values{"text": {"Keep 30 days."}}.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Cookie", cookie)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := res.Body.Close(); err != nil {
					t.Error(err)
				}
			}()
			var refused struct{ Error string }
			_ = json.NewDecoder(res.Body).Decode(&refused)
			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status %d, want 422", res.StatusCode)
			}
			for _, step := range []string{"comment on the GitHub issue itself", `both lines of its "How to reply" block`} {
				if !strings.Contains(refused.Error, step) {
					t.Errorf("the reason gives no step that works (%q): %s", step, refused.Error)
				}
			}
			if !strings.Contains(iss.Body, "How to reply:") {
				t.Error("the issue has no block of that name")
			}

			t.Run("page", func(t *testing.T) { answerPage(t, page, srv.URL, cookie, refused.Error) })
			if writes != 0 {
				t.Errorf("%d writes to the issue, want none", writes)
			}
		})
	}
}

// answerPage runs the page's own script and holds what it shows to the server's reason.
func answerPage(t *testing.T, page, server, cookie, reason string) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("could not check what the page shows: node is not on PATH")
	}
	html := filepath.Join(t.TempDir(), "item.html")
	if err := os.WriteFile(html, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, node, "testdata/answerpage.js", "static/app.js", html, server, cookie).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var shown struct {
		Sent       []string
		Live, Text string
		Again      bool
	}
	if err := json.Unmarshal(out, &shown); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(shown.Sent) != 1 || !strings.HasPrefix(shown.Sent[0], "/answer/IT1?option=&text=Keep+30+days.&") {
		t.Errorf("the page sent %q, want one answer with text and no option", shown.Sent)
	}
	if reason == "" || shown.Live != reason {
		t.Errorf("the page shows %q, want the server's reason %q", shown.Live, reason)
	}
	if shown.Text != "Keep 30 days." || !shown.Again {
		t.Errorf("the answer was not kept for another try: %+v", shown)
	}
}
