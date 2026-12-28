package web

import (
	"context"
	"fmt"
	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/answer"
	"github.com/medici-finance/assay/deskd/internal/domain"
	"github.com/medici-finance/assay/deskd/internal/httpsecurity"
	"github.com/medici-finance/assay/deskd/internal/identity"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type pilotFake struct{}

func (pilotFake) Actor() string          { return "operator" }
func (pilotFake) Token() (string, error) { return "offline", nil }
func (pilotFake) TokenActor() string     { return "operator" }
func (pilotFake) Present() bool          { return true }
func (pilotFake) Ref(id domain.EscalationID) (answer.Ref, bool, error) {
	return answer.Ref{Repo: "example-org/console", Number: 2462}, id != "", nil
}
func (pilotFake) CurrentState(context.Context, answer.Ref) (answer.IssueState, error) {
	return answer.IssueState{}, nil
}
func (pilotFake) React(context.Context, answer.Ref, string) error {
	fmt.Println("SIMULATED ACK")
	return nil
}
func (pilotFake) Comment(_ context.Context, _ answer.Ref, body string) error {
	fmt.Println("SIMULATED COMMENT", len(body))
	return nil
}
func (pilotFake) Close(context.Context, answer.Ref) error { fmt.Println("SIMULATED CLOSE"); return nil }
func TestLocalPilot(t *testing.T) {
	var escs []domain.Escalation
	raw := map[domain.EscalationID]adapter.RawIssue{}
	for i, title := range []string{"Decide how to keep the local queue up to date when the laptop wakes up", "Choose when to refresh the inbox after the laptop wakes", "Who should review the next roadmap update?", "Confirm the migration plan for archived work", "Review how the inbox labels older approvals", "Choose a publication date for the release notes", "Decide what belongs in the weekly report", "Choose who owns release checks", "Confirm the existing setting"} {
		id := domain.EscalationID(fmt.Sprintf("sample%d", i))
		e := domain.Escalation{ID: id, Cell: "assay", Automation: attributed(true), Kind: domain.KindNeedsDecision, Provenance: domain.AgentRaised, Urgency: domain.UrgencyRoutine, Title: title, Situation: "## What happened\n\nThe local queue stopped updating after the laptop went to sleep. The last check was at 08:13.\n\n## What needs a decision\n\nShould we run a new check on wake or wait for the next scheduled check?\n\n**Recommendation**\nRun a single check on wake and keep the existing schedule.", FiledAt: time.Now().Add(-time.Duration((i+1)*42) * time.Hour)}
		if i == 0 {
			e.Kind = domain.EscalationKind("help-wanted")
		}
		if i == 1 {
			e.Options = []domain.Option{{ID: "now", Label: "On wake", Consequence: "Run one extra check."}, {ID: "later", Label: "Wait for the schedule", Consequence: "Keep the current interval."}}
			e.Rev = "abcdef123456"
		}
		if i == 2 {
			e.Kind = domain.KindQuestion
		}
		samplePriority(i, &e)
		escs = append(escs, e)
		raw[id] = adapter.RawIssue{Number: 2462 + i, URL: issueURL(2462 + i)}
	}
	db := seed(t, escs, raw)
	viewer := fakeViewer{identity.ViewerInfo{Authenticated: true, Login: "operator", CanAnswer: true, CanComment: true, Capability: "answerer"}}
	srv, err := New(Deps{DB: db, Decisions: localPriority(t, db, escs, raw), Viewer: viewer, Discussion: sampleThread{}, Advice: sampleAdviser{}})
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.Inbox("", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		_, body := renderWithViewer(t, db, "/item/"+string(r.ID), viewer)
		if !strings.Contains(body, `id="session-chip"`) || !strings.Contains(body, `id="answer-text"`) || !strings.Contains(body, "Answer &amp; close") {
			t.Fatal("missing session or answer controls")
		}
		if len(r.Options) == 0 && !strings.Contains(body, "Write your answer") {
			t.Fatal("written answer missing")
		}
	}
	_, body := renderWithViewer(t, db, "/inbox?state=open", viewer)
	if !strings.Contains(body, `class="open-item" href="/item/`) || !strings.Contains(body, "console #2462") || !strings.Contains(body, `class="preview"`) {
		t.Fatal("missing mouse navigation")
	}
	if os.Getenv("LOCAL_UI_FIXTURE") != "1" {
		return
	}
	fake := pilotFake{}
	h := (&answer.Handlers{Advice: srv.ServeAdvice, Service: answer.NewService(fake, answer.NewMemoryDraftStore(), nil, time.Now), Sessions: answer.NewSessionStore(nil, func() bool { return true }), Lookup: fake, Credential: fake, AuthLogin: func(*http.Request) (string, bool) { return "operator", true }, Cookies: httpsecurity.CookiesForURL("http://127.0.0.1:8787/auth/callback")}).Handler()
	mux := http.NewServeMux()
	mux.Handle("/", srv.Handler())
	mux.Handle("/answer/", h)
	mux.Handle("/session", h)
	mux.Handle("/session/", h)
	ts := httptest.NewServer(mux)
	defer ts.Close()
	fmt.Println("LOCAL PREVIEW", strings.Replace(ts.URL, "127.0.0.1", "localhost", 1)+"/inbox?state=open")
	for i := 0; i < 600; i++ {
		if _, err := os.Stat("../stop-ui-preview"); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
}
