package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/kube"
)

type slowPods struct{ kube.Pods }

func (slowPods) DeleteAll(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

// Whoever presses the stop is told as soon as it is in the database, also when the cluster is slow to delete pods, and also after an
// earlier request was given up. Every answer to the board ends its connection: the next request may reach another controller.
func TestStopIsAnsweredWhenItHolds(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.c.Pods = slowPods{}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	req, _ := http.NewRequestWithContext(gone, "POST", "/api/stop", nil)
	req.Header.Set("Authorization", "Bearer op")
	f.s.Handler().ServeHTTP(discard{}, req)
	if !f.c.Halted() {
		t.Error("a stop ended with its caller")
	}
	req, _ = http.NewRequestWithContext(t.Context(), "POST", f.url+"/api/stop", nil)
	req.Header.Set("Authorization", "Bearer op")
	at := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if d := time.Since(at); resp.StatusCode != 200 || d > 20*time.Second { // the deletion ends after a minute
		t.Errorf("%d after %s", resp.StatusCode, d)
	}
	if !resp.Close {
		t.Error("the connection stays")
	}
}

type discard struct{}

func (discard) Header() http.Header         { return http.Header{} }
func (discard) Write(b []byte) (int, error) { return io.Discard.Write(b) }
func (discard) WriteHeader(int)             {}

// A controller whose database is away is alive. It is not ready to start, though.
func TestAliveWithoutADatabase(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.db.Close()
	for path, want := range map[string]int{"/livez": 200, "/healthz": 503} {
		if code, _ := f.do(t.Context(), "GET", path, "", nil); code != want {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// A stop that is written but not yet committed: a model call waits for it and is refused.
func TestNoModelCallWhileAStopIsWritten(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	tx, err := f.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `UPDATE control SET stopped=true`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := f.s.reserve(t.Context(), 1, "m", 1); done <- err }()
	eventually(t, "the call waits", func() bool {
		var n int
		_ = f.db.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`).Scan(&n)
		return n == 1 || len(done) > 0
	})
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Error("a model call was booked while the stop was being written")
	}
}

// The owner's word reaches the job that was meant, and does what it says.
func TestOwnersWordReachesTheJob(t *testing.T) {
	f := setup(t, 2, "build", Config{OperatorToken: "op"})
	f.exec(`UPDATE attempts SET live=false, outcome='lost'`)
	f.exec(`UPDATE jobs SET state='held'`)
	for _, c := range []struct {
		path string
		code int
		want string
	}{
		{"1/look", 409, "held held"}, {"one/release", 409, "held held"}, {"99/release", 409, "held held"},
		{"1/release", 200, "queued held"}, {"2/cancel", 200, "queued cancelled"},
	} {
		code, _ := f.do(t.Context(), "POST", "/api/jobs/"+c.path, "op", nil)
		if got := f.text(`SELECT string_agg(state,' ' ORDER BY id) FROM jobs`); code != c.code || got != c.want {
			t.Errorf("%s: %d, %s", c.path, code, got)
		}
	}
}

// The pods go on being deleted while whoever pressed the stop has the answer already, but not without end.
func TestTheStopGoesOnDeletingPods(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	pods := &slowlyGone{end: make(chan string, 1)}
	f.c.Pods = pods
	if code, b := f.do(t.Context(), "POST", "/api/stop", "op", nil); code != 200 {
		t.Errorf("%d %s", code, b)
	}
	if got := <-pods.end; got != "<nil> within a minute true" {
		t.Error(got)
	}
}

type slowlyGone struct {
	kube.Pods
	end chan string
}

func (p *slowlyGone) DeleteAll(ctx context.Context) error {
	time.Sleep(700 * time.Millisecond)
	at, limited := ctx.Deadline()
	p.end <- fmt.Sprint(ctx.Err(), " within a minute ", limited && time.Until(at) <= time.Minute)
	return nil
}
