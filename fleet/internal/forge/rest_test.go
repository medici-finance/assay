package forge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// An answer that breaks off is no answer, even to a request that needs nothing from it. Nor does a request wait for ever.
func TestAnswerThatBreaksOff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	r := newREST(srv.URL)
	if err := r.do(t.Context(), "t", "PATCH", "/x", nil, nil); err == nil || errors.Is(err, ErrRefused) {
		t.Errorf("%v", err)
	}
	if r.hc.Timeout <= 0 || r.hc.Timeout > time.Minute {
		t.Errorf("a request may take %s", r.hc.Timeout)
	}
}
