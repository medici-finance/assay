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
	"regexp"
	"strconv"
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
	body    string
	updated time.Time
	writes  *int
	posted  *string
}

func (g gateWriter) CurrentState(context.Context, answer.Ref) (answer.IssueState, error) {
	return answer.IssueState{Body: g.body, UpdatedAt: g.updated}, nil
}
func (g gateWriter) Comment(_ context.Context, _ answer.Ref, body string) error {
	*g.writes++
	if g.posted != nil {
		*g.posted = body
	}
	return nil
}
func (g gateWriter) Close(context.Context, answer.Ref) error { *g.writes++; return nil }

// answerServer serves the real answer routes over fake and returns their address and a live
// session's cookie.
func answerServer(t *testing.T, fake gateWriter) (server, cookie string) {
	t.Helper()
	srv := httptest.NewServer((&answer.Handlers{
		Service:  answer.NewService(fake, nil, nil, time.Now),
		Sessions: answer.NewSessionStore(nil, func() bool { return true }), Lookup: fake, Credential: fake,
		AuthLogin: func(*http.Request) (string, bool) { return "operator", true },
	}).Handler())
	t.Cleanup(srv.Close)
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
	return srv.URL, begun.Cookies()[0].Name + "=" + begun.Cookies()[0].Value
}

// postAnswer sends one answer form and returns the status and the server's reason.
func postAnswer(t *testing.T, server, cookie, id string, form url.Values) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, server+"/answer/"+id, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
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
	return res.StatusCode, refused.Error
}

var answerer = fakeViewer{identity.ViewerInfo{
	Authenticated: true, Login: "operator", CanAnswer: true, CanComment: true, Capability: "answerer"}}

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
			_, page := renderWithViewer(t, db, "/item/IT1", answerer)
			if strings.Contains(page, `id="options"`) || !strings.Contains(page, "Write your answer") {
				t.Fatal("the page offers options for this issue: test the answer it sends with one")
			}

			writes := 0
			fake := gateWriter{body: iss.Body, writes: &writes}
			server, cookie := answerServer(t, fake)
			status, reason := postAnswer(t, server, cookie, "IT1", url.Values{"text": {"Keep 30 days."}})
			if status != http.StatusUnprocessableEntity {
				t.Errorf("status %d, want 422", status)
			}
			for _, step := range []string{"comment on the GitHub issue itself", `both lines of its "How to reply" block`} {
				if !strings.Contains(reason, step) {
					t.Errorf("the reason gives no step that works (%q): %s", step, reason)
				}
			}
			if !strings.Contains(iss.Body, "How to reply:") {
				t.Error("the issue has no block of that name")
			}

			t.Run("page", func(t *testing.T) { answerPage(t, page, server, cookie, reason) })
			if writes != 0 {
				t.Errorf("%d writes to the issue, want none", writes)
			}
		})
	}
}

type oneApp struct{}

func (oneApp) Lookup(domain.CellName, string) (domain.AutomationRef, bool) {
	return attributed(true), true
}
func (oneApp) Known(domain.CellName) []string { return nil }

// An answer to an issue that gates a brief is conditional on that issue's own last change, from
// the polled issue through the index and the page to the answer route. A second issue with the
// same options and a later change shares the row; its time is not the first one's.
//
// regression: #9628
func TestGateAnswerLastSeen(t *testing.T) {
	const pair = "sdlc/18: keep-30-days\nRuling-Subject: example:ex:sdlc:b-18@2 card=none\n"
	body := "<!-- decision-gate: example:ex:sdlc:18 -->\nHow long?\n\n```text\n" + strings.Replace(pair, ": keep-30-days", ": <option>", 1) +
		"```\n\n### Options\n<!-- assay:options v2 -->\n#### `keep-30-days` — Thirty days\nConsequence: kept.\n"
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	var escs []domain.Escalation
	raw := map[domain.EscalationID]adapter.RawIssue{}
	for i, updated := range []time.Time{at, at.Add(time.Hour)} {
		iss := adapter.RawIssue{Number: 11 + i, Title: "decide", Body: body, Labels: []string{"needs-decision"},
			URL: issueURL(11 + i), CreatedAt: at.Add(time.Duration(i-60) * time.Minute), UpdatedAt: updated}
		e := adapter.MapEscalation("assay", testRepo, iss, oneApp{},
			func(_ adapter.Repo, n int) domain.EscalationID { return domain.EscalationID("IT" + strconv.Itoa(n)) }, adapter.AnswerVerifier{})
		escs, raw[e.ID] = append(escs, e), iss
	}
	db := seed(t, escs, raw)
	if rows, err := db.Inbox("", true); err != nil || len(rows) != 1 || rows[0].Repeat != 2 {
		t.Fatalf("want one row for both issues: %+v %v", rows, err)
	}
	_, page := renderWithViewer(t, db, "/item/IT11", answerer)
	data := map[string]string{}
	for _, m := range regexp.MustCompile(`data-([\w-]+)="([^"]*)"`).FindAllStringSubmatch(regexp.MustCompile(`<main [^>]*>`).FindString(page), -1) {
		data[m[1]] = m[2]
	}
	if !strings.Contains(page, `id="options"`) || data["options-rev"] == "" {
		t.Fatal("the page offers no option to choose")
	}

	for _, tc := range []struct {
		name, seen string
		live       time.Time
		want       int
	}{
		{"unchanged", data["updated"], at, http.StatusOK},
		{"changed", data["updated"], at.Add(time.Minute), http.StatusConflict},
		{"no time sent", "", at, http.StatusConflict},
		{"unreadable time sent", "yesterday", at, http.StatusConflict},
		{"time of the last change unknown", data["updated"], time.Time{}, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes, posted := 0, ""
			server, cookie := answerServer(t, gateWriter{body: body, updated: tc.live, writes: &writes, posted: &posted})
			status, reason := postAnswer(t, server, cookie, "IT11", url.Values{
				"option": {"keep-30-days"}, "options_rev": {data["options-rev"]}, "last_seen_updated_at": {tc.seen}})
			if status != tc.want {
				t.Errorf("status %d (%s), want %d", status, reason, tc.want)
			}
			if tc.want == http.StatusOK {
				if writes != 2 || !strings.HasPrefix(posted, pair) {
					t.Errorf("%d writes, comment:\n%s", writes, posted)
				}
			} else if writes != 0 {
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
