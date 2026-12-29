package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A misspelt setting must not look as if it had been set, and one bad value changes nothing.
func TestUnknownSettingsAreRefused(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	post := func(path, body string) int {
		code, _ := f.do(context.Background(), "POST", path, "op", strings.NewReader(body))
		return code
	}
	for _, body := range []string{`{"max_workers":3,"max_worker":1}`, `{"writes_per_hours":1}`, `{"max_workers":3,"merge_mode":"yolo"}`, `{"max_workers":-1}`, `{"max_workers":"3"}`, `{"intake":"maybe"}`, `{"repairs":"maybe"}`, `nonsense`} {
		if code := post("/api/settings", body); code != 409 {
			t.Errorf("%s: %d", body, code)
		}
	}
	var got string
	const q = `SELECT max_workers||' '||writes_per_hour||' '||merge_mode||' '||intake FROM control`
	if err := f.db.QueryRow(t.Context(), q).Scan(&got); err != nil || got != "60 120 approve off" {
		t.Errorf("settings are now %q (%v)", got, err)
	}
	if code := post("/api/settings", `{"max_workers":3,"merge_mode":"auto"}`); code != 200 {
		t.Errorf("good settings: %d", code)
	}
	if err := f.db.QueryRow(t.Context(), q).Scan(&got); err != nil || got != "3 120 auto off" {
		t.Errorf("settings are now %q (%v)", got, err)
	}
	if code := post("/api/jobs", `[{"key":"s/1","brief":"x","gait":"model"}]`); code != 409 {
		t.Errorf("a job with an unknown field: %d", code)
	}
}

// Without the operator's token nothing of the owner's is served, also when none is set.
func TestOperatorTokenIsNeeded(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	for _, tok := range []string{"", "o", "opp", "x", f.c.Token(1), f.c.ModelToken(1)} {
		for _, path := range []string{"GET /api/state", "GET /api/jobs/1", "POST /api/jobs", "POST /api/stop", "POST /api/resume", "POST /api/settings", "POST /api/jobs/1/cancel"} {
			m, p, _ := strings.Cut(path, " ")
			if code, _ := f.do(context.Background(), m, p, tok, strings.NewReader("{}")); code != 401 {
				t.Errorf("%s with %q: %d", path, tok, code)
			}
		}
	}
	f.s.Cfg.OperatorToken = ""
	if code, _ := f.do(context.Background(), "GET", "/api/state", "", nil); code != 401 {
		t.Errorf("no token is set, and none was needed: %d", code)
	}
}

// A worker that was replaced may still run. Its token opens nothing, and leaves the job's new attempt alone.
func TestReplacedWorkersTokenIsOver(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(http.ResponseWriter, *http.Request) { t.Error("a model call went out") }
	main := seed(t, f, "refs/heads/main", "main")
	f.exec(`UPDATE attempts SET live=false, outcome='lost', ended_at=now(), subject=$1`, main)
	f.exec(`INSERT INTO attempts (id,job_id,kind,n,subject,pod,seen_at) VALUES (2,1,'build',2,$1,'p2','2026-01-01')`, main)
	for _, tok := range []string{f.c.Token(1), f.c.ModelToken(1)} {
		for path, body := range map[string]string{"GET /attempt": "", "POST /attempt/heartbeat": "", "POST /attempt/checkpoint": "x", "POST /attempt/result": `{"outcome":"wrong"}`,
			"GET /git/repo/info/refs?service=git-upload-pack": "", "POST /model/v1/messages": `{"max_tokens":1,"messages":[]}`} {
			m, p, _ := strings.Cut(path, " ")
			want := 410
			if tok[0] == 'm' && !strings.HasPrefix(p, "/model") {
				want = 401
			}
			if code, b := f.do(context.Background(), m, p, tok, strings.NewReader(body)); code != want {
				t.Errorf("%s with the old token: %d %s, want %d", path, code, b, want)
			}
		}
	}
	var got string
	if err := f.db.QueryRow(t.Context(), `SELECT live||' '||(running_at IS NULL)||' '||(seen_at='2026-01-01')||' '||j.state||' '||j.tries||' '||(SELECT count(*) FROM bundles) FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.id=2`).Scan(&got); err != nil || got != "true true true building 0 0" {
		t.Errorf("the new attempt is now %q (%v)", got, err)
	}
}

// The stop and the end of an attempt hold for model calls in both places where they are asked for: before the body is read, and in
// the transaction that books the money.
func TestNoModelCallAfterTheStop(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(http.ResponseWriter, *http.Request) { t.Error("a model call went out") }
	for _, q := range [][2]string{{`UPDATE control SET stopped=true`, `UPDATE control SET stopped=false`}, {`UPDATE attempts SET live=false, outcome='lost'`, `UPDATE attempts SET live=true, outcome=''`}} {
		f.exec(q[0])
		for _, path := range []string{"/model/v1/messages", "/model/v1/messages/count_tokens"} {
			if code, b := f.do(context.Background(), "POST", path, f.c.Token(1), strings.NewReader(`{"max_tokens":1,"messages":[]}`)); code != 410 {
				t.Errorf("%s: %d %s", path, code, b)
			}
		}
		if _, err := f.s.reserve(t.Context(), 1, "m", 1); err == nil {
			t.Error("money was booked")
		}
		f.exec(q[1])
	}
	if _, err := f.s.reserve(t.Context(), 1, "m", 1); err != nil {
		t.Errorf("a live attempt: %v", err)
	}
}

// Yesterday's calls do not use up today's budget, and today's count to the last cent.
func TestModelBudgetIsPerDay(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.exec(`UPDATE control SET daily_usd_cap=10`)
	f.exec(`INSERT INTO usage (at,job_id,attempt_id,model,input_tokens,output_tokens,usd) VALUES (now()-interval '25 hours',1,1,'m',0,0,10), (now(),1,1,'m',0,0,8)`)
	var full *errBudget
	if _, err := f.s.reserve(t.Context(), 1, "m", 2.01); !errors.As(err, &full) || full.after != "60" { // spent for good: no use to ask again soon
		t.Errorf("10.01 of 10 USD: %v %+v", err, full)
	}
	if _, err := f.s.reserve(t.Context(), 1, "m", 2); err != nil {
		t.Errorf("the last 2 USD: %v", err)
	}
	if _, err := f.s.reserve(t.Context(), 1, "m", 0.01); !errors.As(err, &full) || full.after != "10" {
		t.Errorf("money that is held for a running call: %v %+v", err, full)
	}
}

// The provider's key stays here: a worker sees neither a refusal that repeats it nor a redirect that would carry it on.
func TestModelKeyStaysHere(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	var elsewhere []string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		elsewhere = append(elsewhere, r.Header.Get("x-api-key"))
	}))
	defer other.Close()
	for _, status := range []int{401, 403, 307} {
		f.up = func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("x-api-key"); got != "real" {
				t.Errorf("sent the key %q", got)
			}
			if r.Header.Get("Authorization") != "" {
				t.Error("the worker's token was passed on")
			}
			w.Header().Set("Location", other.URL)
			w.Header().Set("X-Key", "real")
			w.WriteHeader(status)
			if status != 307 {
				_, _ = io.WriteString(w, `{"error":"bad key real"}`)
			}
		}
		q, _ := http.NewRequest("POST", f.url+"/model/v1/messages", strings.NewReader(`{"max_tokens":1,"messages":[]}`))
		q.Header.Set("Authorization", "Bearer "+f.c.Token(1))
		resp, err := http.DefaultTransport.RoundTrip(q)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode == 200 || strings.Contains(string(b)+fmt.Sprint(resp.Header), "real") {
			t.Errorf("%d reached the worker as %d %v %s", status, resp.StatusCode, resp.Header, b)
		}
	}
	if len(elsewhere) != 0 {
		t.Errorf("the key went elsewhere: %q", elsewhere)
	}
}

// Checks run without a model, so their workers are given no token for it.
func TestCheckGetsNoModelToken(t *testing.T) {
	f := setup(t, 1, "check", Config{})
	f.exec(`UPDATE attempts SET subject=$1`, seed(t, f, "refs/heads/main", "main"))
	f.exec(`UPDATE jobs SET built=true`) // the work is main itself, so there is no change to compare with
	code, b := f.do(context.Background(), "GET", "/attempt", f.c.Token(1), nil)
	if code != 200 || strings.Contains(b, f.c.ModelToken(1)) {
		t.Errorf("%d %s", code, b)
	}
}

// A client that sends its headers slowly, or without end, does not keep a connection.
func TestHeadersAreLimited(t *testing.T) {
	s := NewHTTP(":1", nil)
	if s.ReadHeaderTimeout <= 0 || s.ReadHeaderTimeout > 30*time.Second || s.IdleTimeout <= 0 {
		t.Errorf("headers may take %s, a silent connection stays %s", s.ReadHeaderTimeout, s.IdleTimeout)
	}
	f := setup(t, 1, "build", Config{})
	q, _ := http.NewRequest("GET", f.url+"/healthz", nil)
	q.Header.Set("X-Long", strings.Repeat("x", 64<<10))
	resp, err := http.DefaultTransport.RoundTrip(q)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Errorf("64 KiB of headers: %d", resp.StatusCode)
	}
}
