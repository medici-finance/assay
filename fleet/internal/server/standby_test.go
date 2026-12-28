package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/kube"
)

type noPods struct {
	kube.Pods
	deleted int
}

func (p *noPods) DeleteAll(context.Context) error { p.deleted++; return nil }

// A controller that does not lead passes requests on to the one that does, but takes a stop itself.
func TestStandby(t *testing.T) {
	var got []string
	leader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.String()+" "+r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusTeapot)
	}))
	defer leader.Close()
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	pods := &noPods{}
	f.c.Pods = pods
	f.c.Cfg.Self = "10.0.0.1:8080"
	h := httptest.NewServer(f.s.Handler())
	defer h.Close()
	f.url = h.URL
	ask := func(method, path string) int {
		code, _ := f.do(context.Background(), method, path, "op", nil)
		return code
	}
	if got := f.whole("GET", "/api/state", nil, ""); got != "503\nContent-Type: text/plain; charset=utf-8\nRetry-After: 1\nX-Content-Type-Options: nosniff\nclosed\n\nno controller leads at the moment; try again" {
		t.Errorf("without a leader:\n%s", got)
	}
	f.exec(`UPDATE control SET leader=$1`, strings.TrimPrefix(leader.URL, "http://"))
	for _, p := range []string{"/attempt", "/git/repo/info/refs?service=git-upload-pack", "/api/jobs/1?x=y"} {
		if code := ask("GET", p); code != http.StatusTeapot {
			t.Errorf("%s: %d", p, code)
		}
	}
	if want := "GET /attempt Bearer op|GET /git/repo/info/refs?service=git-upload-pack Bearer op|GET /api/jobs/1?x=y Bearer op"; strings.Join(got, "|") != want {
		t.Errorf("the leader got %q", got)
	}
	if a, b := ask("GET", "/healthz"), ask("GET", "/"); a != 200 || b != 200 {
		t.Errorf("health %d, page %d", a, b)
	}
	leader.Close() // it died
	if code := ask("GET", "/api/state"); code != 503 {
		t.Errorf("with a dead leader: %d", code)
	}
	code := ask("POST", "/api/stop")
	var stopped bool
	if err := f.db.QueryRow(context.Background(), `SELECT stopped FROM control`).Scan(&stopped); err != nil || code != 200 || !stopped || pods.deleted == 0 {
		t.Errorf("stop with a dead leader: %d, stopped %v, %d deletions (%v)", code, stopped, pods.deleted, err)
	}
	if c, _ := f.do(context.Background(), "POST", "/api/stop", "wrong", nil); c != 401 {
		t.Errorf("a stop with a wrong token: %d", c)
	}
}

// A worker that asks whether it may go on hears of a stop as it happens.
func TestStopReachesAWaitingWorker(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	go func() { time.Sleep(300 * time.Millisecond); f.c.Halt(true) }()
	start := time.Now()
	for try := 1; ; try++ { // on a busy machine a try can be slow for reasons of its own
		code, b := f.do(context.Background(), "POST", "/attempt/heartbeat?wait", f.c.Token(1), nil)
		took := time.Since(start)
		if code != 200 || !strings.Contains(b, `"stop":true`) || took < 250*time.Millisecond || took > 800*time.Millisecond && try == 6 {
			t.Fatalf("%d %s after %s", code, b, took)
		}
		if took <= 800*time.Millisecond {
			break
		}
		f.c.Halt(false)
		go func() { time.Sleep(300 * time.Millisecond); f.c.Halt(true) }()
		start = time.Now()
	}
	if code, b := f.do(context.Background(), "POST", "/attempt/heartbeat", f.c.Token(1), nil); code != 200 || !strings.Contains(b, `"stop":true`) {
		t.Errorf("not asked to wait: %d %s", code, b)
	}
	f.c.Halt(false)
	quick := false
	for range 5 {
		start = time.Now()
		_, _ = f.do(context.Background(), "POST", "/attempt/heartbeat", f.c.Token(1), nil)
		quick = quick || time.Since(start) < 2*time.Second
	}
	if !quick {
		t.Error("an answer was held back though nobody asked for that")
	}
	start = time.Now()
	if code, b := f.do(context.Background(), "POST", "/attempt/heartbeat?wait", f.c.Token(1), nil); code != 200 || !strings.Contains(b, `"stop":false`) || time.Since(start) < 2*time.Second || time.Since(start) > 20*time.Second {
		t.Errorf("without a stop: %d %s after %s", code, b, time.Since(start))
	}
}

// A request goes from one controller to the leader and no further, and never to the one that sends it. A worker's heartbeat needs no leader.
func TestRequestIsPassedOnOnce(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.c.Cfg.Self = "10.0.0.1:8080"
	passed := make(chan string, 9)
	leader := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { passed <- r.URL.Path + " " + r.Header.Get(forwarded) }))
	defer leader.Close()
	h := httptest.NewServer(f.s.Handler())
	defer h.Close()
	f.url = h.URL
	at := strings.TrimPrefix(leader.URL, "http://")
	f.exec(`UPDATE control SET leader=$1`, at)
	if code, _ := f.do(t.Context(), "POST", "/model/v1/messages", f.c.Token(1), nil); code != 200 || len(passed) != 1 || <-passed != "/model/v1/messages 1" {
		t.Error("a model call was not passed on, or not marked")
	}
	if code, b := f.do(t.Context(), "POST", "/attempt/heartbeat", f.c.Token(1), nil); code != 200 || !strings.Contains(b, "stop") {
		t.Errorf("a heartbeat: %d %s", code, b)
	}
	req, _ := http.NewRequestWithContext(t.Context(), "GET", h.URL+"/api/state", nil)
	req.Header.Set(forwarded, "1")
	if resp, err := h.Client().Do(req); err != nil || resp.StatusCode != 503 || resp.Header.Get("Retry-After") == "" {
		t.Errorf("passed on twice: %v %v", resp, err)
	} else {
		_ = resp.Body.Close()
	}
	f.c.Cfg.Self = at
	if code, _ := f.do(t.Context(), "GET", "/api/state", "op", nil); code != 503 {
		t.Errorf("to itself: %d", code)
	}
	if len(passed) != 0 {
		t.Errorf("the leader got %s", <-passed)
	}
}

// What is passed on stays in the cluster, whatever proxy the environment names: it carries tokens. Go reads that setting once in a process
// and leaves out this machine, so the test runs in a process of its own and asks for a leader somewhere else.
func TestPassedOnWithoutAProxy(t *testing.T) {
	const leader = "leader.invalid:8080"
	if os.Getenv("FLEET_TEST_PROXY") == "" {
		var got atomic.Int32
		proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { got.Add(1) }))
		defer proxy.Close()
		cmd := exec.Command(os.Args[0], "-test.run=^TestPassedOnWithoutAProxy$", "-test.v")
		cmd.Env = append(os.Environ(), "FLEET_TEST_PROXY=1", "HTTP_PROXY="+proxy.URL, "http_proxy="+proxy.URL, "NO_PROXY=", "no_proxy=")
		out, err := cmd.CombinedOutput()
		if strings.Contains(string(out), "--- SKIP") {
			t.Skip("FLEET_TEST_DSN is not set: these tests need a disposable PostgreSQL")
		}
		if err != nil || got.Load() != 0 {
			t.Errorf("the proxy got %d requests; %v: %s", got.Load(), err, out)
		}
		return
	}
	req, _ := http.NewRequest("GET", "http://"+leader, nil)
	if u, err := http.ProxyFromEnvironment(req); u == nil || err != nil {
		t.Fatalf("no proxy is set (%v): the test proves nothing", err)
	}
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.c.Cfg.Self = "10.0.0.1:8080"
	h := httptest.NewServer(f.s.Handler())
	defer h.Close()
	f.url = h.URL
	f.exec(`UPDATE control SET leader=$1`, leader)
	if code, b := f.do(t.Context(), "GET", "/api/state", "op", nil); code != 503 {
		t.Errorf("%d %s", code, b)
	}
}

// The controller that leads answers itself.
func TestLeaderAnswersItself(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.exec(`UPDATE control SET stopped=true`) // so that it only leads
	f.c.Pods, f.c.Cfg.Self, f.c.Cfg.Settle = &noPods{}, "10.0.0.1:8080", time.Minute
	f.c.Forge = noForge{}
	h := httptest.NewServer(f.s.Handler())
	defer h.Close()
	f.url = h.URL
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); _ = f.c.Run(ctx) }()
	defer func() { cancel(); <-ended }()
	eventually(t, "it leads", f.c.Leads)
	if code, b := f.do(t.Context(), "GET", "/api/state", "op", nil); code != 200 {
		t.Errorf("%d %s", code, b)
	}
}

// A database that keeps a controller waiting does not keep its callers waiting: they ask again, perhaps another one.
func TestStandingByWithASlowDatabase(t *testing.T) {
	t.Parallel()
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.c.Cfg.Self = "10.0.0.1:8080"
	h := httptest.NewServer(f.s.Handler())
	defer h.Close()
	f.url = h.URL
	tx, err := f.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), `SET LOCAL idle_in_transaction_session_timeout=0; LOCK TABLE control`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if code, _ := f.do(ctx, "GET", "/api/state", "op", nil); code != 503 {
		t.Errorf("answered %d", code)
	}
}
