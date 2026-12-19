package answer

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserWrittenAnswerAndAckRequireLiveSession(t *testing.T) {
	w := &fakeWriter{}
	h, _ := newTestHandlers(t, w)
	h.AuthLogin = func(*http.Request) (string, bool) { return humanActor(), true }
	h.CredentialFor = func(*http.Request) (Credential, bool) { return fakeCred{true}, true }
	srv := h.Handler()
	var session *http.Cookie
	post := func(path, form string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(form))
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if session != nil {
			r.AddCookie(session)
		}
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, r)
		if rr.Code != want {
			t.Fatalf("%s: status %d, want %d", path, rr.Code, want)
		}
		return rr
	}
	post("/answer/sample/ack", "", 401)
	if w.reacts != 0 {
		t.Fatal("reaction without session")
	}
	begin := post("/session/begin", "", 200)
	session = begin.Result().Cookies()[0]
	post("/answer/sample/ack", "", 200)
	if w.reacts != 1 || w.closes != 0 || w.comments != 0 {
		t.Fatal("ack changed issue")
	}
	post("/session/end", "", 200)
	post("/answer/sample", "text=sample", 401)
	if w.comments != 0 || w.closes != 0 {
		t.Fatal("expired session wrote")
	}
	session = post("/session/begin", "", 200).Result().Cookies()[0]
	post("/answer/sample", "option=&text=sample+reply", 200)
	if w.comments != 1 || w.closes != 1 || !strings.Contains(w.lastComment, "sample reply") {
		t.Fatal("written answer missing")
	}
}

func TestAdviceRequiresMatchingBrowser(t *testing.T) {
	h, sessions := newTestHandlers(t, &fakeWriter{})
	session, err := sessions.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, header, origin, login string
		want                        int
	}{
		{"valid", "1", "http://127.0.0.1:8787", session.Actor, http.StatusNoContent},
		{"missing header", "", "http://127.0.0.1:8787", session.Actor, http.StatusForbidden},
		{"wrong header", "0", "http://127.0.0.1:8787", session.Actor, http.StatusForbidden},
		{"missing origin", "1", "", session.Actor, http.StatusForbidden},
		{"other actor", "1", "http://127.0.0.1:8787", "other-" + session.Actor, http.StatusUnauthorized},
		{"signed out", "1", "http://127.0.0.1:8787", "", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h.AuthLogin = func(*http.Request) (string, bool) { return tc.login, tc.login != "" }
			h.Advice = func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}
			r := httptest.NewRequest(http.MethodPost, "/answer/sample/advice", nil)
			r.RemoteAddr = "127.0.0.1:5000"
			r.AddCookie(&http.Cookie{Name: SessionCookie, Value: session.ID})
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.header != "" {
				r.Header.Set("X-Assay-Advice", tc.header)
			}
			rr := httptest.NewRecorder()
			h.Handler().ServeHTTP(rr, r)
			if rr.Code != tc.want || called != (tc.want == http.StatusNoContent) {
				t.Fatalf("status %d, advice called %t, want status %d", rr.Code, called, tc.want)
			}
		})
	}
}
