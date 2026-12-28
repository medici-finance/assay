package control

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/kube"
)

type slowPods struct{ kube.Pods }

func (slowPods) DeleteAll(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

// A cluster that does not answer must not hold up the end of the forge writes.
func TestWritesEndBeforeThePodsAreGone(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	c.Pods = slowPods{r.pods}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { defer close(ended); c.watchStop(ctx) }()
	defer func() { cancel(); <-ended }()
	ok(t, r.db.Stop(ctx, "test"))
	at := time.Now()
	for !c.Halted() {
		if time.Since(at) > 10*time.Second { // the deletion is given up after 20
			t.Fatal("writes may still go on")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A stop that is written but not yet committed: whoever wants to start a worker waits for it.
func TestNoWorkerStartsWhileAStopIsWritten(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	tx, err := r.db.Begin(ctx)
	ok(t, err)
	_, err = tx.Exec(ctx, `UPDATE control SET stopped=true`)
	ok(t, err)
	done := make(chan error, 1)
	go func() { done <- c.dispatch(ctx) }()
	const waiting = `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`
	eventually(t, "the start waits", func() bool { return len(done) > 0 || r.count(t, waiting) == 1 })
	ok(t, tx.Commit(ctx))
	ok(t, <-done)
	if n := r.count(t, `SELECT count(*) FROM attempts`); n != 0 {
		t.Errorf("%d workers began", n)
	}
}

// Nor does a job land on what was so before the stop, or before the owner held it.
func TestNoLandingWhileAStopIsWritten(t *testing.T) {
	for what, change := range map[string]string{"a stop": `UPDATE control SET stopped=true`, "a hold": `UPDATE jobs SET state='held'`} {
		r, c := trainRig(t)
		ctx := context.Background()
		r.queue(t, c, "s/0")
		r.sql(t, `UPDATE jobs SET state='ready', head_sha='head', approved_sha='head'`)
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES (1,'good','p','head','pass')`)
		tx, err := r.db.Begin(ctx)
		ok(t, err)
		_, err = tx.Exec(ctx, change)
		ok(t, err)
		done := make(chan error, 1)
		go func() { done <- c.wantLand(ctx, trainJob{id: 1, head: "head", cand: "good", candParent: "p"}) }()
		eventually(t, "the landing waits", func() bool {
			return len(done) > 0 || r.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`) == 1
		})
		ok(t, tx.Commit(ctx))
		if err := <-done; err == nil || r.count(t, `SELECT count(*) FROM effects`) != 0 {
			t.Errorf("%s: it lands: %v", what, err)
		}
	}
}

// A worker that found no controller did nothing: its attempt gets another pod, and nothing is lost. Each pod waits twice as long as the
// one before. An attempt that never comes to anything ends all the same, and so does one whose worker had its job.
func TestAWorkerThatFoundNoControllerIsStartedAgain(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	c.Cfg.StartLimit = 10 * time.Minute
	for _, k := range []struct {
		key                string
		attempt, pod, exit int // ages in seconds
		began              bool
		want               string // attempt, its pod, losses
	}{
		{"away-for-a-minute", 70, 69, api.ExitAlone, false, "live gone 0"},
		{"second-pod", 100, 51, api.ExitAlone, false, "live gone 0"},
		{"second-pod-too-soon", 100, 40, api.ExitAlone, false, "live there 0"},
		{"for-ever", 601, 301, api.ExitAlone, false, "ended gone 1"},
		{"another-reason", 10, 10, 1, false, "ended gone 1"},
		{"had-its-job", 10, 10, api.ExitAlone, true, "ended gone 1"},
	} {
		r.queue(t, c, k.key)
		id := r.attempt(t, k.key, "review", "h")
		r.sql(t, `UPDATE attempts SET started_at=now()-$2*interval '1 second', running_at=CASE WHEN $3 THEN now() END WHERE id=$1`, id, k.attempt, k.began)
		pod := r.text(t, `SELECT pod FROM attempts WHERE id=$1`, id)
		p := r.pods.pods[pod]
		p.Phase, p.Exit, p.Created = "Failed", k.exit, time.Now().Add(-time.Duration(k.pod)*time.Second)
		ok(t, c.pods(context.Background()))
		there := "gone"
		if r.pods.pods[pod] != nil {
			there = "there"
		}
		r.expect(t, k.key, k.want, `SELECT CASE WHEN a.live THEN 'live' ELSE 'ended' END||' '||$2::text||' '||j.losses FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.id=$1`, id, there)
		r.sql(t, `UPDATE attempts SET live=false, outcome='lost' WHERE live`)
	}
	// The next tick makes the pod again, for the same attempt.
	r.queue(t, c, "again")
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) SELECT id,'review',1,'h','again' FROM jobs WHERE key='again'`)
	ok(t, c.pods(context.Background()))
	r.expect(t, "pods", "again", `SELECT string_agg(p,',') FROM unnest($1::text[]) p WHERE p='again'`, r.pods.names())
}

// A heartbeat does not say that the job has begun; asking for the job does.
func TestAJobBeginsWhenItIsAskedFor(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "s/0")
	id := int64(r.count(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,seen_at) VALUES (1,'build',1,$1,'p',now()-interval '1 hour') RETURNING id`, r.head(t)))
	const state = `SELECT (running_at IS NOT NULL)||' '||(seen_at>now()-interval '1 minute') FROM attempts`
	ok(t, c.Seen(context.Background(), id))
	r.expect(t, "after a heartbeat", "false true", state)
	_, err := c.SpecFor(context.Background(), id)
	ok(t, err)
	r.expect(t, "after the job was asked for", "true true", state)
	began := r.text(t, `SELECT running_at::text FROM attempts`)
	ok(t, c.Seen(context.Background(), id))
	_, err = c.SpecFor(context.Background(), id)
	ok(t, err)
	r.expect(t, "the beginning", began, `SELECT running_at::text FROM attempts`)
}

// A controller that froze after it was given leave to write must not write when it wakes. What was sent in time goes on, however long it takes.
func TestAnOldPermitSendsNothing(t *testing.T) {
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { got.Add(1); time.Sleep(600 * time.Millisecond) }))
	defer srv.Close()
	send := func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, nil)
		ok(t, err)
		resp, err := srv.Client().Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	start := func(ctx context.Context) error { return exec.CommandContext(ctx, "sleep", "0.6").Run() }
	for what, f := range map[string]func(context.Context) error{"request": send, "program": start} {
		if err := f(permit{t.Context(), time.Now().Add(300 * time.Millisecond)}); err != nil {
			t.Errorf("a %s that began in time: %v", what, err)
		}
		before := got.Load()
		if err := f(permit{t.Context(), time.Now().Add(-time.Millisecond)}); !errors.Is(err, errLapsed) || got.Load() != before {
			t.Errorf("a %s on an old permit: %v", what, err)
		}
		stopped, cancel := context.WithCancel(t.Context())
		time.AfterFunc(50*time.Millisecond, cancel)
		if err := f(permit{stopped, time.Now().Add(time.Minute)}); err == nil || errors.Is(err, errLapsed) {
			t.Errorf("a %s went on after a stop: %v", what, err)
		}
	}
	if permitLasts > 5*time.Second {
		t.Errorf("a permit lasts %s", permitLasts)
	}
}

// sleepy is a forge behind a controller that freezes between the leave to write and the write.
type sleepy struct {
	*localForge
	late bool
	sent int
}

func (f *sleepy) OpenPR(ctx context.Context, repo, b, title, body string) (int, error) {
	if p, isPermit := ctx.(permit); !isPermit {
		return 0, errors.New("a write without a permit")
	} else if f.late {
		p.until = time.Now().Add(-time.Second)
		ctx = p
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	f.sent++
	return f.localForge.OpenPR(ctx, repo, b, title, body)
}

// A write that came too late is not a failure: it is wanted as before, and leave is asked for again.
func TestALateWriteIsWantedStill(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	f := &sleepy{localForge: r.forge, late: true}
	c.Forge = f
	set(t, c, "auto", 5, 1000)
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('pr:1',1,'open_pr','{}')`)
	r.act(t, c)
	r.expect(t, "the write", "wanted true ", `SELECT state||' '||(not_before<=now())||' '||error FROM effects`)
	f.late = false
	r.act(t, c)
	r.expect(t, "the write", "done", `SELECT state FROM effects`)
	if f.sent != 1 {
		t.Errorf("%d requests", f.sent)
	}
}

// A result, or saved work, that arrives while a stop is being written is too late: the stop came first, and what it left stays.
func TestNothingIsTakenWhileAStopIsWritten(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	_, saved := r.saved(t, c, main)
	r.queue(t, c, "build", "review", "check")
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'build' THEN 'building' WHEN 'review' THEN 'reviewing' ELSE 'ready' END, base_sha=$1, head_sha='h'`, main)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (3,'c','p','h')`)
	hash := strings.Repeat("a", 64)
	good := func(subject string, rows ...api.RowResult) []byte {
		b, err := json.Marshal(api.Result{Outcome: "ok", Subject: subject, Rows: rows})
		ok(t, err)
		return b
	}
	wrong, _ := json.Marshal(api.Result{Outcome: "wrong"})
	build, review, check := r.attempt(t, "build", "build", main), r.attempt(t, "review", "review", "h"), r.attempt(t, "check", "check", "c")
	late := []func() error{
		func() error { return c.SaveCheckpoint(ctx, build, saved) },
		func() error { return c.Accept(ctx, build, wrong) },
		func() error {
			return c.Accept(ctx, review, good("h", api.RowResult{ID: "review", Pass: true, OutputSHA: hash}, api.RowResult{ID: "security", Pass: true, OutputSHA: hash}))
		},
		func() error {
			return c.Accept(ctx, check, good("c", api.RowResult{ID: "1", Command: "look", Pass: true, OutputSHA: hash}))
		},
	}
	stop, err := r.db.Begin(ctx) // what the stop does, held open before its end
	ok(t, err)
	defer func() { _ = stop.Rollback(ctx) }()
	_, err = stop.Exec(ctx, `SET LOCAL idle_in_transaction_session_timeout=0; SELECT 1 FROM jobs ORDER BY id FOR UPDATE`)
	ok(t, err)
	got := make(chan error, len(late))
	for _, f := range late {
		go func() { got <- f() }()
	}
	eventually(t, "all of them wait", func() bool {
		return r.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`) == len(late)
	})
	_, err = stop.Exec(ctx, `UPDATE attempts SET live=false, outcome='stopped', ended_at=now(); UPDATE jobs SET state='queued' WHERE state='building'`)
	ok(t, err)
	ok(t, stop.Commit(ctx))
	for range late {
		if err := <-got; !errors.Is(err, ErrGone) {
			t.Errorf("taken: %v", err)
		}
	}
	r.expect(t, "after the stop", "queued reviewing ready, stopped stopped stopped, 0 0 1", `SELECT (SELECT string_agg(state,' ' ORDER BY id) FROM jobs)||', '||(SELECT string_agg(outcome,' ') FROM attempts)||', '
		||concat_ws(' ',(SELECT count(*) FROM evidence),(SELECT count(*) FROM bundles),(SELECT count(*) FROM candidates WHERE verdict=''))`)
}
