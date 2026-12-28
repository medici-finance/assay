package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// The clients of a model read refusals in the provider's own form: the kind decides whether they try again.
func TestModelRefusalsHaveTheProvidersForm(t *testing.T) {
	f := setup(t, 2, "build", Config{})
	asked := 0
	f.up = func(w http.ResponseWriter, _ *http.Request) { asked++; _, _ = io.WriteString(w, answer) }
	f.exec(`UPDATE attempts SET kind='check' WHERE id=2`)
	const good = `{"max_tokens":10,"messages":[]}`
	for _, c := range []struct {
		attempt          int64
		budget           string
		body, kind, wait string
		code             int
	}{
		{2, "1000", good, "permission_error", "", 403},
		{1, "1000", `{"messages":[]}`, "invalid_request_error", "", 400},
		{1, "1000", `{"max_tokens":1,"mcp_servers":[]}`, "invalid_request_error", "", 400},
		{1, "0", good, "rate_limit_error", "60", 429},   // spent: nothing changes soon
		{1, "0.5", good, "rate_limit_error", "10", 429}, // held by a running call: that ends
	} {
		f.exec(`DELETE FROM usage`)
		f.exec(`INSERT INTO usage (job_id,attempt_id,model,input_tokens,output_tokens,usd,settled) VALUES (1,1,'m',0,0,0.499,false)`)
		f.exec(`UPDATE control SET daily_usd_cap=$1::text::numeric`, c.budget)
		q, _ := http.NewRequest("POST", f.url+"/model/v1/messages", strings.NewReader(c.body))
		q.Header.Set("Authorization", "Bearer "+f.c.Token(c.attempt))
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Type  string
			Error struct{ Type, Message string }
		}
		err = json.NewDecoder(r.Body).Decode(&got)
		_ = r.Body.Close()
		if err != nil || r.StatusCode != c.code || got.Type != "error" || got.Error.Type != c.kind || got.Error.Message == "" || r.Header.Get("Retry-After") != c.wait || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%+v: %d %v %+v %v", c, r.StatusCode, r.Header, got, err)
		}
	}
	if asked != 0 {
		t.Errorf("%d refused calls went on to the provider", asked)
	}
}

// A body that is too large is told so in that form too.
func TestTooLargeHasTheProvidersForm(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	code, b := f.do(t.Context(), "POST", "/model/v1/messages", f.c.Token(1), &filler{n: maxModelBody + 1})
	if code != 413 || !strings.Contains(b, `"type":"request_too_large"`) {
		t.Errorf("%d %s", code, b)
	}
}

// A long reply comes in pieces, and the worker gets each of them. The provider is told what it gets, and which model is wanted if the
// controller names none.
func TestLongReplyArrivesWhole(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.c.Cfg.Model = ""
	var sent string
	var length int64
	var kind string
	f.up = func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent, length, kind = string(b), r.ContentLength, r.Header.Get("Content-Type")
		for i := range 5 {
			_, _ = io.WriteString(w, strings.Repeat(strconv.Itoa(i), 40_000))
			_ = http.NewResponseController(w).Flush()
		}
	}
	code, got := f.call(1, `{"model":"x","max_tokens":1,"messages":[]}`)
	want := ""
	for i := range 5 {
		want += strings.Repeat(strconv.Itoa(i), 40_000)
	}
	if code != 200 || got != want {
		t.Errorf("%d, %d of %d bytes", code, len(got), len(want))
	}
	if length != int64(len(sent)) || kind != "application/json" || !strings.Contains(sent, `"model":"`+defaultModel+`"`) {
		t.Errorf("the provider got %d bytes (told %d) of %q: %s", len(sent), length, kind, sent)
	}
}

// A call that was refused costs nothing, in whatever form the refusal comes.
func TestRefusedCallHoldsNoMoney(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "slow down", http.StatusTooManyRequests) }
	if code, _ := f.call(1, `{"max_tokens":10,"messages":[]}`); code != 429 {
		t.Error(code)
	}
	eventually(t, "nothing is held", func() bool { usd, open := f.usd(); return usd+open == 0 })
}

// Of the provider's headers a worker gets those it needs, and none that tells of the fleet's account.
func TestProvidersHeadersAreChosen(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range map[string]string{"Content-Type": "application/json", "Retry-After": "7", "Request-Id": "r1", "Anthropic-Organization-Id": "o", "Set-Cookie": "a=b"} {
			w.Header().Set(k, v)
		}
		w.WriteHeader(529)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"overloaded_error"}}`)
	}
	q, _ := http.NewRequest("POST", f.url+"/model/v1/messages", strings.NewReader(`{"max_tokens":1,"messages":[]}`))
	q.Header.Set("Authorization", "Bearer "+f.c.Token(1))
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	h := r.Header
	if r.StatusCode != 529 || !strings.Contains(string(b), "overloaded") || h.Get("Content-Type") != "application/json" || h.Get("Retry-After") != "7" || h.Get("Request-Id") != "r1" ||
		h.Get("Anthropic-Organization-Id") != "" || h.Get("Set-Cookie") != "" {
		t.Errorf("%d %v %s", r.StatusCode, h, b)
	}
}

// Beta features are taken from a list, each once.
func TestBetasComeFromAList(t *testing.T) {
	for _, c := range []struct {
		allow, asked []string
		want         string
	}{
		{nil, []string{betas[0] + ", files-api-2025-04-14", betas[0]}, betas[0]},
		{[]string{"a", "b"}, []string{"b,c", " a ,b", betas[0]}, "b,a"},
		{[]string{"a"}, nil, ""},
	} {
		if got := (&Server{Cfg: Config{Betas: c.allow}}).allowedBetas(c.asked); got != c.want {
			t.Errorf("%v of %v: %q, want %q", c.asked, c.allow, got, c.want)
		}
	}
}

// Without a leader the answer says to ask again at once.
func TestNoLeaderSaysTryAgain(t *testing.T) {
	w := httptest.NewRecorder()
	(&Server{}).noLeader(w)
	if w.Code != 503 || w.Header().Get("Retry-After") != "1" {
		t.Error(w.Code, w.Header())
	}
}
