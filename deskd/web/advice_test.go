package web

import (
	"context"
	"fmt"
	"github.com/medici-finance/assay/deskd/internal/advice"
	"github.com/medici-finance/assay/deskd/internal/answer"
	"github.com/medici-finance/assay/deskd/internal/identity"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type sampleAdviser struct{ inspect func(advice.Input) }

func (sampleAdviser) Name(cell string) string {
	if cell == "assay" {
		return "Codex"
	}
	return ""
}
func (a sampleAdviser) Suggest(ctx context.Context, cell string, in advice.Input) (advice.Result, error) {
	if a.inspect != nil {
		a.inspect(in)
	} else {
		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			return advice.Result{}, ctx.Err()
		}
	}
	r := advice.Result{Context: "The regression test covers duplicate checks. A single check on wake would bring the queue up to date immediately.", Options: []advice.Option{
		{Title: "Refresh on wake", Tradeoff: "One extra request keeps the queue current.", Reply: "Run one check on wake. Skip it if a scheduled check is already running."},
		{Title: "Keep the schedule", Tradeoff: "This avoids extra requests, but the queue may stay stale until the next check.", Reply: "Keep the current schedule and show the last successful check."},
	}}
	for i, choice := range in.Choices {
		r.Options[i].ID = choice.ID
	}
	return r, nil
}
func TestAdviceSessionAndScope(t *testing.T) {
	db, id := seedOne(t)
	calls := 0
	fake := sampleAdviser{inspect: func(in advice.Input) {
		calls++
		if in.Title != "decide" || len(in.Comments) != 2 || in.Comments[0].Author != "morgan" || strings.Contains(fmt.Sprint(in), "private draft") {
			t.Fatal("unexpected advice input")
		}
	}}
	v := fakeViewer{identity.ViewerInfo{Login: "operator", Authenticated: true, CanAnswer: true}}
	s, err := New(Deps{DB: db, Viewer: v, Discussion: sampleThread{}, Advice: fake})
	if err != nil {
		t.Fatal(err)
	}
	sessions := answer.NewSessionStore(nil, func() bool { return true })
	session, err := sessions.BeginAs("operator")
	if err != nil {
		t.Fatal(err)
	}
	login := "operator"
	h := (&answer.Handlers{Sessions: sessions, AuthLogin: func(*http.Request) (string, bool) { return login, true }, Advice: s.ServeAdvice}).Handler()
	for _, tc := range []struct {
		live                     bool
		provider, revision, user string
		want                     int
	}{
		{false, "Codex", "r1", "operator", 401}, {true, "Codex", "r1", "other", 401}, {true, "Other", "r1", "operator", 403}, {true, "Codex", "r2", "operator", 409}, {true, "Codex", "r1", "operator", 200},
	} {
		login = tc.user
		r := httptest.NewRequest("POST", "/answer/"+id+"/advice?before=earlier", strings.NewReader("private draft"))
		r.RemoteAddr = "127.0.0.1:5566"
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("X-Assay-Advice", "1")
		r.Header.Set("X-Assay-Provider", tc.provider)
		r.Header.Set("X-Assay-Revision", tc.revision)
		if tc.live {
			r.AddCookie(&http.Cookie{Name: answer.SessionCookie, Value: session.ID})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%+v status=%d body=%s", tc, w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("unexpected number of CLI sessions", calls)
	}
}
