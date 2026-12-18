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
