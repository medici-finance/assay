package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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
	if code := ask("GET", "/api/state"); code != 503 {
		t.Errorf("without a leader: %d", code)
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
	code, b := f.do(context.Background(), "POST", "/attempt/heartbeat?wait", f.c.Token(1), nil)
	if took := time.Since(start); code != 200 || !strings.Contains(b, `"stop":true`) || took < 250*time.Millisecond || took > 2*time.Second {
		t.Errorf("%d %s after %s", code, b, took)
	}
	f.c.Halt(false)
	start = time.Now()
	if code, b := f.do(context.Background(), "POST", "/attempt/heartbeat?wait", f.c.Token(1), nil); code != 200 || !strings.Contains(b, `"stop":false`) || time.Since(start) < 2*time.Second {
		t.Errorf("without a stop: %d %s after %s", code, b, time.Since(start))
	}
}
