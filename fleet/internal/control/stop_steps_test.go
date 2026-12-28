package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/kube"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// When the stop cannot be read nothing is done, and a halt stays.
func TestUnreadableStopIsNotGo(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (1,'review',1,'h','p')`) // a tick would start its pod
	r.sql(t, `ALTER TABLE control RENAME COLUMN stopped TO unreadable`)
	c.Halt(true)
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	c.watchStop(short)
	if !c.halted || c.go_.Err() == nil {
		t.Error("forge writes were allowed again")
	}
	var wg sync.WaitGroup
	c.Tick(ctx, &wg)
	wg.Wait()
	if n := len(r.pods.names()); n != 0 {
		t.Error("a worker was started")
	}
	if err := c.admit(ctx, effect{id: 1}); err == nil {
		t.Error("a write was allowed")
	}
	r.sql(t, `ALTER TABLE control RENAME COLUMN unreadable TO stopped`)
	c.Tick(ctx, &wg)
	wg.Wait()
	if n := len(r.pods.names()); n != 1 {
		t.Error("nothing was started without a stop: the test proves nothing")
	}
}

// failing counts the queries that fail.
type failing struct{ n atomic.Int32 }

func (f *failing) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}
func (f *failing) TraceQueryEnd(_ context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err != nil {
		f.n.Add(1)
	}
}

// stuckPods cannot be deleted at first.
type stuckPods struct {
	kube.Pods
	asked, fail atomic.Int32
}

func (p *stuckPods) DeleteAll(ctx context.Context) error {
	if p.asked.Add(1) <= p.fail.Load() {
		return errors.New("the cluster is busy")
	}
	return p.Pods.DeleteAll(ctx)
}

// Trouble with the database or the cluster does not end the watch for a stop: it still sees the next one, and asks for the end of the
// pods until they are gone.
func TestWatchForAStopGoesOn(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	bad, pods := &failing{}, &stuckPods{Pods: r.pods}
	pods.fail.Store(2)
	cfg := r.db.Config()
	cfg.ConnConfig.Tracer = bad
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	ok(t, err)
	defer pool.Close()
	c.DB, c.Pods = &store.DB{Pool: pool}, pods
	r.queue(t, c, "s/0")
	r.attempt(t, "s/0", "review", "h")
	r.sql(t, `ALTER TABLE control RENAME COLUMN stopped TO unreadable`)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { defer close(ended); c.watchStop(ctx) }()
	defer func() { cancel(); <-ended }()
	until := func(what string, f func() bool) {
		t.Helper()
		eventually(t, what, func() bool {
			select {
			case <-ended:
				t.Fatal("the watch gave up before: " + what)
			default:
			}
			return f()
		})
	}
	until("a read that failed", func() bool { return bad.n.Load() > 0 })
	r.sql(t, `ALTER TABLE control RENAME COLUMN unreadable TO stopped`)
	r.sql(t, `UPDATE control SET stopped=true`)
	until("the stop is seen", c.Halted)
	until("the third request for the end of the pods", func() bool { return pods.asked.Load() > 2 })
	until("no pod", func() bool { return len(r.pods.names()) == 0 })
}

// A stop that another controller or `fleet stop --db` wrote is heard at once: a forge write under way ends without waiting for the next
// look, which never comes here.
func TestStopIsHeard(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	c.watch = time.Hour
	set(t, c, "auto", 5, 1000)
	f := &hangingForge{Forge: r.forge, began: make(chan struct{})}
	c.Forge = f
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('pr:1',1,'open_pr','{}')`)
	ctx, cancel := context.WithCancel(context.Background())
	watched := make(chan struct{})
	go func() { defer close(watched); c.watchStop(ctx) }()
	defer func() { cancel(); <-watched }()
	eventually(t, "it listens", func() bool {
		return r.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND query LIKE 'LISTEN %' AND state='idle'`) == 1
	})
	var wg sync.WaitGroup
	ok(t, c.startEffects(ctx, &wg))
	select {
	case <-f.began:
	case <-time.After(patience):
		t.Fatal("the write did not begin")
	}
	ok(t, r.db.Stop(ctx, "test"))
	ended := make(chan struct{})
	go func() { defer close(ended); wg.Wait() }()
	select {
	case <-ended:
	case <-time.After(patience):
		t.Error("the write goes on after the stop")
	}
}

// Each step asks for the stop itself: it may have come after the tick began.
func TestStopHoldsInEveryStep(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	ctx := context.Background()
	set(t, c, "auto", 5, 1000)
	r.queue(t, c, "s/0", "s/1")
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha='h' WHERE key='s/0'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:2',2,'push','{"sha":"x"}')`)
	e := r.wanted(t, 2, "push")
	ok(t, r.db.Stop(ctx, "test"))
	ok(t, c.dispatch(ctx))
	if n := r.count(t, `SELECT count(*) FROM attempts`); n != 0 {
		t.Errorf("%d attempts were made", n)
	}
	if err := c.admit(ctx, e); !errors.Is(err, errHeldBack) {
		t.Errorf("a write was allowed: %v", err)
	}
	if n := r.count(t, `SELECT count(*) FROM writes`); n != 0 {
		t.Error("a write was counted")
	}
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (1,'review',1,'h','p')`)
	var wg sync.WaitGroup
	c.Tick(ctx, &wg)
	wg.Wait()
	if len(r.pods.names()) != 0 {
		t.Error("a tick started a worker")
	}
	r.sql(t, `UPDATE control SET stopped=false`)
	c.Halt(true) // the stop was seen here first
	f := &countedForge{localForge: r.forge}
	c.Forge = f
	ok(t, c.startEffects(ctx, &wg))
	wg.Wait()
	if f.looks != 0 {
		t.Error("a forge write was begun after the halt")
	}
}

// The stop ends every attempt in its own transaction, whatever its kind, and builds go back to the queue.
func TestStopEndsAttemptsWhereTheyStand(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	r.queue(t, c, "build", "read", "check")
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'build' THEN 'building' WHEN 'read' THEN 'reviewing' ELSE 'ready' END`)
	for k, kind := range map[string]string{"build": "build", "read": "review", "check": "check"} {
		r.attempt(t, k, kind, "h")
	}
	ok(t, r.db.Stop(ctx, "test"))
	ok(t, r.db.Stop(ctx, "test"))
	r.expect(t, "jobs", "build queued, check ready, read reviewing", `SELECT string_agg(key||' '||state,', ' ORDER BY key) FROM jobs`)
	r.expect(t, "attempts", "stopped", `SELECT string_agg(DISTINCT outcome,',') FROM attempts`)
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE tries+losses>0`); n != 0 {
		t.Error("the stop was counted against a job")
	}
	if n := r.count(t, `SELECT stop_seq FROM control`); n != 1 {
		t.Errorf("one stop was counted %d times", n)
	}
}

// The cap is for an hour, not for a shorter time, and one that is reached makes a write wait.
func TestWriteCapCountsAnHour(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	set(t, c, "auto", 5, 2)
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1',1,'push','{}')`)
	e := r.wanted(t, 1, "push")
	r.sql(t, `INSERT INTO writes SELECT now()-interval '59 minutes', 0 FROM generate_series(1,2)`)
	if err := c.admit(ctx, e); !errors.Is(err, errHeldBack) {
		t.Errorf("a third write within the hour: %v", err)
	}
	if n := r.count(t, `SELECT count(*) FROM effects WHERE state='wanted' AND not_before>now() AND error<>''`); n != 1 {
		t.Error("the write does not wait, or does not say why")
	}
	r.sql(t, `UPDATE writes SET at=now()-interval '61 minutes'`)
	ok(t, c.admit(ctx, e))
	ok(t, c.admit(ctx, e))
	if err := c.admit(ctx, e); !errors.Is(err, errHeldBack) {
		t.Errorf("the third of this hour: %v", err)
	}
	set(t, c, "auto", 5, 100)
	r.sql(t, `UPDATE effects SET state='done'`)
	if err := c.admit(ctx, e); !errors.Is(err, errHeldBack) {
		t.Errorf("a write that is settled was allowed again: %v", err)
	}
}

// countedForge counts the looks at branches, and can keep them waiting.
type countedForge struct {
	*localForge
	mu    sync.Mutex
	looks int
	wait  chan struct{}
	err   error
}

func (f *countedForge) Ref(ctx context.Context, repo, b string) (string, error) {
	f.mu.Lock()
	f.looks++
	f.mu.Unlock()
	if f.wait != nil {
		<-f.wait
	}
	if f.err != nil {
		return "", f.err
	}
	return f.localForge.Ref(ctx, repo, b)
}

func (f *countedForge) seen() int { f.mu.Lock(); defer f.mu.Unlock(); return f.looks }

// Only so many forge writes run at once, and those of one job one after another, oldest first.
func TestForgeWritesSideBySide(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	set(t, c, "auto", 5, 1000)
	f := &countedForge{localForge: r.forge, wait: make(chan struct{}), err: errLost}
	c.Forge = f
	c.Cfg.ForgeParallel = 3
	r.queue(t, c, "s/0", "s/1")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'push:'||j||':'||i, j, 'push', '{"sha":"x"}' FROM generate_series(1,2) j, generate_series(1,3) i`)
	r.queue(t, c, "s/waits")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,not_before) VALUES ('push:3:1',3,'push','{"sha":"x"}',now()+interval '1 hour'), ('push:3:2',3,'push','{"sha":"x"}',now())`) // the first is not due, so the second is not either
	var wg sync.WaitGroup
	start := func(what string, want int) {
		t.Helper()
		ok(t, c.startEffects(ctx, &wg))
		eventually(t, what, func() bool { return f.seen() >= want })
		time.Sleep(50 * time.Millisecond)
		if n := f.seen(); n != want {
			t.Errorf("%s: %d writes under way, want %d", what, n, want)
		}
	}
	start("one for each job", 2)
	r.sql(t, `UPDATE effects SET state='dropped' WHERE id IN (SELECT min(id) FROM effects WHERE job_id<3 GROUP BY job_id)`) // settled by another controller
	start("the first of each still runs", 2)
	r.queue(t, c, "s/2", "s/3", "s/4")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'push:'||id, id, 'push', '{"sha":"x"}' FROM jobs WHERE id>3`)
	start("no more than three", 3)
	close(f.wait)
	wg.Wait()
	r.expect(t, "asked for", "0", `SELECT count(*)::text FROM writes`) // the look failed: unknown is no leave to write
}

// The forge asks for a pause: nothing is written until it is over.
func TestForgePauseIsForAll(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	set(t, c, "auto", 5, 1000)
	f := &countedForge{localForge: r.forge, err: fmt.Errorf("push: %w", forge.RateLimited{After: time.Hour})}
	c.Forge = f
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1',1,'push','{"sha":"x"}')`)
	r.act(t, c)
	r.expect(t, "the job", "queued wanted t rate limited for 1h0m0s", `SELECT concat_ws(' ',j.state,e.state,e.not_before>now()+interval '59 minutes',substr(e.error,strpos(e.error,'rate'))) FROM jobs j JOIN effects e ON e.job_id=j.id`)
	r.act(t, c)
	if f.looks != 1 {
		t.Errorf("%d requests, want 1", f.looks)
	}
	if d := time.Until(c.pauseTo); d < 59*time.Minute || d > time.Hour {
		t.Errorf("a pause of %s", d)
	}
}

// A stop that nobody answered is asked again. It must arrive before a new controller writes or starts anything.
func TestANewControllerWaitsForAStop(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	c.Cfg.Settle = 5 * time.Second
	leads := make(chan struct{})
	c.Log = slog.New(slog.NewTextHandler(onText{"leading", sync.OnceFunc(func() { close(leads) })}, nil))
	r.queue(t, c, "s/0")
	set(t, c, "auto", 5, 1000)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	began := time.Now()
	go func() { defer close(ended); _ = c.Run(ctx) }()
	defer func() { cancel(); <-ended }()
	eventually(t, "the lock is taken", func() bool {
		return r.count(t, `SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND objid=$1 AND database=(SELECT oid FROM pg_database WHERE datname=current_database())`, lockID) == 1
	})
	r.sql(t, `UPDATE control SET stopped=true`)
	select {
	case <-leads:
	case <-time.After(patience):
		t.Fatal("it never began")
	}
	if d := time.Since(began); d < c.Cfg.Settle {
		t.Errorf("it began after %s: a stop on its way has no time to arrive", d)
	}
	time.Sleep(time.Second)
	if n := r.count(t, `SELECT count(*) FROM attempts`); n != 0 {
		t.Errorf("%d workers were started before the stop arrived", n)
	}
}

// onText runs f when a log line with the text is written.
type onText struct {
	text string
	f    func()
}

func (w onText) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.text) {
		w.f()
	}
	return len(p), nil
}

// Two controllers: one leads and is the one the other sends requests to. When it ends, the other takes over within seconds.
func TestTheOtherControllerTakesOver(t *testing.T) {
	r := newRig(t)
	run := func(self string) (*Controller, func()) {
		c := r.still(t)
		c.Cfg.Self = self
		ctx, cancel := context.WithCancel(context.Background())
		ended := make(chan struct{})
		go func() { defer close(ended); _ = c.Run(ctx) }()
		return c, func() { cancel(); <-ended }
	}
	a, endA := run("a:1")
	defer endA()
	eventually(t, "a leads", a.Leads)
	b, endB := run("b:1")
	defer endB()
	eventually(t, "b has the repository", func() bool { b.mainMu.Lock(); defer b.mainMu.Unlock(); return b.main != "" })
	if b.Leads() || r.text(t, `SELECT leader FROM control`) != "a:1" {
		t.Error("two controllers lead, or the wrong one is named")
	}
	endA()
	if a.Leads() {
		t.Error("a controller that ended still leads")
	}
	eventually(t, "b takes over", func() bool { return b.Leads() && r.text(t, `SELECT leader FROM control`) == "b:1" })
}
