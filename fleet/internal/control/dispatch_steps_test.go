package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/kube"
)

const live = `SELECT coalesce(string_agg(a.kind||' '||j.key,', ' ORDER BY a.id),'') FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live`

// A job with a priority goes first at every step. Then free slots go to the work closest to landing, then by age; never more than the owner's limit.
func TestOrderOfStarts(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	r.queue(t, c, "old", "young", "urgent", "read", "checked", "judged", "outdated", "held")
	r.sql(t, `UPDATE jobs SET priority=9 WHERE key='urgent'`)
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha='h' WHERE key='read'`)
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h' WHERE key IN ('checked','judged','outdated')`)
	r.sql(t, `UPDATE jobs SET state='held' WHERE key='held'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) SELECT id, 'c-'||key, 'p', CASE key WHEN 'outdated' THEN 'before' ELSE 'h' END, CASE key WHEN 'judged' THEN 'pass' ELSE '' END FROM jobs WHERE state='ready'`)
	want := ""
	for i, next := range []string{"build urgent", "check checked", "review read", "build old", "build young"} {
		set(t, c, "auto", i+1, 1000)
		ok(t, c.dispatch(context.Background()))
		want = strings.TrimPrefix(want+", "+next, ", ")
		r.expect(t, "live", want, live)
	}
	set(t, c, "auto", 20, 1000)
	ok(t, c.dispatch(context.Background()))
	r.expect(t, "live with room for more", want, live)
	r.expect(t, "what the check examines", "c-checked", `SELECT subject FROM attempts WHERE kind='check'`)
}

// A build waits until every job it depends on has landed, in the same repository.
func TestBuildWaitsForWhatItNeeds(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	set(t, c, "auto", 20, 1000)
	r.queue(t, c, "landed", "ready", "cancelled", "other", "a<landed", "b<ready", "c<cancelled", "d<landed,ready", "e<nowhere", "f<other")
	r.sql(t, `UPDATE jobs SET state=key WHERE key IN ('ready','cancelled')`)
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='x' WHERE key IN ('landed','other')`)
	r.sql(t, `UPDATE jobs SET repo='another/one' WHERE key='other'`)
	ok(t, c.dispatch(context.Background()))
	r.expect(t, "live", "build a", live)
}

// A job has one live attempt. The database refuses a second one, and dispatch does not ask for it.
func TestOneLiveAttemptPerJob(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	set(t, c, "auto", 20, 1000)
	r.queue(t, c, "s/0", "s/1")
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha='h'`)
	for range 2 {
		ok(t, c.dispatch(context.Background()))
	}
	r.expect(t, "live", "review s/0, review s/1", live)
	_, err := r.db.Exec(context.Background(), `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (1,'review',9,'h','p')`)
	if err == nil || !strings.Contains(err.Error(), "one_live_attempt") {
		t.Errorf("the database took a second live attempt: %v", err)
	}
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,live,outcome) VALUES (1,'review',9,'h','p',false,'lost')`)
}

// A tenth of the day's budget is kept for workers that run. Checks need none. Yesterday's money is not today's.
func TestBudgetKeepsNewWorkersBack(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	set(t, c, "auto", 20, 1000)
	r.sql(t, `UPDATE control SET daily_usd_cap=10`)
	r.queue(t, c, "build", "read", "check")
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha='h' WHERE key='read'`)
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h' WHERE key='check'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) SELECT id,'c','p','h' FROM jobs WHERE key='check'`)
	r.sql(t, `INSERT INTO usage (at,job_id,attempt_id,model,input_tokens,output_tokens,usd) VALUES (now(),1,1,'m',0,0,9)`)
	ok(t, c.dispatch(context.Background()))
	r.expect(t, "with 9 of 10 USD spent", "check check", live)
	r.sql(t, `UPDATE usage SET at=now()-interval '25 hours'`)
	ok(t, c.dispatch(context.Background()))
	r.expect(t, "the day after", "check check, review read, build build", live)
}

// While main cannot be read nothing new is built, but reviews go on.
func TestNoBuildWithoutMain(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	r.forge.lossy = 1
	set(t, c, "auto", 20, 1000)
	r.queue(t, c, "build", "read")
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha='h' WHERE key='read'`)
	if err := c.dispatch(context.Background()); !errors.Is(err, errLost) {
		t.Errorf("the trouble with main is not reported: %v", err)
	}
	r.expect(t, "live", "review read", live)
}

// The line that waits for a job counts jobs that are still to come, and is counted anew.
func TestLineOfAJobCountsOpenOnes(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	r.queue(t, c, "a", "b<a", "c<b")
	r.expect(t, "at first", "a 2,b 1,c 0", `SELECT string_agg(key||' '||chain,',' ORDER BY key) FROM jobs`)
	r.sql(t, `UPDATE jobs SET state='cancelled' WHERE key='c'`)
	r.queue(t, c, "x")
	r.expect(t, "without the last", "a 1,b 0,x 0", `SELECT string_agg(key||' '||chain,',' ORDER BY key) FROM jobs WHERE state='queued'`)
}

// Losing a worker never uses up a try. Too many losses in a row ask the owner; a result starts the count again.
func TestLostWorkersAreCounted(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	c.Cfg.MaxLosses = 2
	r.queue(t, c, "build", "read")
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'read' THEN 'reviewing' ELSE 'building' END, head_sha='h'`)
	const now = `SELECT string_agg(key||' '||state||' '||tries||' '||losses,', ' ORDER BY key) FROM jobs`
	first := r.attempt(t, "read", "review", "h")
	ok(t, c.Lose(ctx, r.attempt(t, "build", "build", ""), "gone"))
	ok(t, c.Lose(ctx, first, "gone"))
	ok(t, c.Lose(ctx, first, "gone")) // seen twice
	r.expect(t, "after one loss", "build queued 0 1, read reviewing 0 1", now)
	raw, _ := json.Marshal(api.Result{Outcome: "ok", Subject: "h", Rows: []api.RowResult{{ID: "review", Pass: true}, {ID: "security", Pass: true}}})
	ok(t, c.Accept(ctx, r.attempt(t, "read", "review", "h"), raw))
	r.sql(t, `UPDATE jobs SET state='building' WHERE key='build'`)
	ok(t, c.Lose(ctx, r.attempt(t, "build", "build", ""), "gone"))
	r.expect(t, "after a result, and a second loss", "build held 0 2, read ready 0 0", now)
	r.expect(t, "the reason", "2 workers were lost on this job; last: gone", `SELECT reason FROM jobs WHERE key='build'`)
}

// When the subscription's login is refused, no job is blamed, and for a while nothing starts that would need it. Checks go on.
func TestARefusedLoginBlamesNoJob(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	ctx := context.Background()
	c.Cfg.MaxLosses = 1
	set(t, c, "auto", 20, 1000)
	r.queue(t, c, "build", "read", "next")
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'read' THEN 'reviewing' WHEN 'build' THEN 'building' ELSE 'queued' END, head_sha='h'`)
	a, b := r.attempt(t, "build", "build", ""), r.attempt(t, "read", "review", "h")
	r.sql(t, `UPDATE attempts SET refused=true`)
	r.sql(t, `UPDATE control SET refused_at=now()`)
	ok(t, c.Lose(ctx, a, "ended"))
	ok(t, c.Lose(ctx, b, "ended"))
	r.expect(t, "jobs", "build queued 0, next queued 0, read reviewing 0", `SELECT string_agg(key||' '||state||' '||losses,', ' ORDER BY key) FROM jobs`)
	ok(t, c.dispatch(ctx))
	if n := r.count(t, `SELECT count(*) FROM attempts WHERE live`); n != 0 {
		t.Errorf("%d workers started with a refused login", n)
	}
	r.sql(t, `UPDATE control SET refused_at=now()-interval '6 minutes'`)
	ok(t, c.dispatch(ctx))
	if n := r.count(t, `SELECT count(*) FROM attempts WHERE live`); n != 3 {
		t.Errorf("%d workers after the wait, want 3", n)
	}
}

// A wrong result uses up a try, starts from nothing saved, and the last one ends the job.
func TestTriesRunOut(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	r.queue(t, c, "s/0")
	r.sql(t, `UPDATE jobs SET max_tries=2`)
	raw, _ := json.Marshal(api.Result{Outcome: "wrong", Detail: "no good"})
	for _, want := range []string{"queued 1 build: no good", "failed 2 build: no good"} {
		r.sql(t, `UPDATE jobs SET state='building'`)
		r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'checkpoint','x','')`)
		ok(t, c.Accept(context.Background(), r.attempt(t, "s/0", "build", ""), raw))
		r.expect(t, "job", want, `SELECT state||' '||tries||' '||feedback FROM jobs`)
		if r.count(t, `SELECT count(*) FROM bundles`) != 0 {
			t.Error("the saved work of a wrong result was kept")
		}
	}
}

// Attempts and pods are compared in both directions; only what is really gone, silent or late is ended.
func TestPodsAndAttemptsAreCompared(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	c.Cfg.Lease, c.Cfg.StartLimit = time.Minute, time.Hour
	pod := func(id int64, f func(*kube.Pod)) {
		if p := r.pods.pods[r.text(t, `SELECT pod FROM attempts WHERE id=$1`, id)]; p != nil {
			f(&p.Pod)
		}
	}
	for _, k := range []string{"fine", "slow", "gone", "failed", "ended", "leaving", "silent", "late", "new"} {
		r.queue(t, c, k)
		id := r.attempt(t, k, "review", "h")
		switch k {
		case "slow", "late", "new":
			r.sql(t, `UPDATE attempts SET running_at=NULL, seen_at=now()-interval '2 hours', started_at=now()-CASE $2::text WHEN 'late' THEN interval '2 hours' ELSE interval '10 minutes' END WHERE id=$1`, id, k)
		case "silent":
			r.sql(t, `UPDATE attempts SET seen_at=now()-interval '2 minutes' WHERE id=$1`, id)
		case "failed":
			pod(id, func(p *kube.Pod) { p.Phase = "Failed" })
		case "ended":
			pod(id, func(p *kube.Pod) { p.Phase = "Succeeded" })
		case "leaving":
			pod(id, func(p *kube.Pod) { p.Leaving = true })
		}
		if k == "gone" || k == "new" {
			delete(r.pods.pods, r.text(t, `SELECT pod FROM attempts WHERE id=$1`, id))
		}
	}
	r.sql(t, `UPDATE jobs SET state='reviewing'`)
	r.pods.pods["stray"] = &simPod{Pod: kube.Pod{Name: "stray", Phase: "Running"}, kill: func() {}}
	c.Pods = racing{r.pods, func() { // chosen by another controller after the attempts were read here
		r.queue(t, c, "raced")
		r.attempt(t, "raced", "review", "h")
	}}
	ok(t, c.pods(context.Background()))
	r.expect(t, "live", "fine,new,raced,slow", `SELECT string_agg(j.key,',' ORDER BY j.key) FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live`)
	r.expect(t, "pods to be left", "", `SELECT coalesce(string_agg(j.key,','),'') FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live AND NOT a.pod=ANY($1)`, r.pods.names())
	if got := len(r.pods.names()); got != 5 { // and the one that is leaving by itself
		t.Errorf("pods: %v", r.pods.names())
	}
}

type racing struct {
	*simPods
	during func()
}

func (p racing) List(ctx context.Context) ([]kube.Pod, error) {
	p.during()
	return p.simPods.List(ctx)
}

func (s *simPods) names() (out []string) {
	l, _ := s.List(context.Background())
	for _, p := range l {
		out = append(out, p.Name)
	}
	return
}

// The token of a worker that was replaced opens nothing, although its job has a live attempt again.
func TestReplacedWorkerCannotAct(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha=$1`, r.head(t))
	old := r.attempt(t, "s/0", "review", r.head(t))
	ok(t, c.Lose(ctx, old, "silent"))
	cur := r.attempt(t, "s/0", "review", r.head(t))
	r.sql(t, `UPDATE attempts SET running_at=NULL, seen_at='2026-01-01' WHERE id=$1`, cur)
	raw, _ := json.Marshal(api.Result{Outcome: "ok", Subject: r.head(t), Rows: []api.RowResult{{ID: "review", Pass: true}, {ID: "security", Pass: true}}})
	_, specErr := c.SpecFor(ctx, old)
	for what, err := range map[string]error{"heartbeat": c.Seen(ctx, old), "spec": specErr, "checkpoint": c.SaveCheckpoint(ctx, old, nil), "result": c.Accept(ctx, old, raw)} {
		if !errors.Is(err, ErrGone) {
			t.Errorf("%s: %v", what, err)
		}
	}
	r.expect(t, "the replacement", "true true true reviewing", `SELECT a.live||' '||(running_at IS NULL)||' '||(seen_at='2026-01-01')||' '||j.state FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live`)
	_, mac, _ := strings.Cut(c.Token(old), ".")
	id, _, _ := strings.Cut(c.Token(cur), ".")
	if _, ok := c.AttemptOf(id + "." + mac); ok {
		t.Error("one attempt's token was taken for another's")
	}
}

// saved makes a build's checkpoint: one commit on base.
func (r *rig) saved(t *testing.T, c *Controller, base string) (sha string, bundle []byte) {
	t.Helper()
	sha = r.change(t, c, base, map[string]string{"f/half": "half"})
	d := filepath.Join(r.dir, "seed")
	git(t, d, "branch", "-f", "result", sha)
	git(t, d, "bundle", "create", "-q", "../saved", base+"..result")
	b, err := os.ReadFile(filepath.Join(r.dir, "saved"))
	ok(t, err)
	return sha, b
}

// A build that lost its worker goes on from the saved work, on the base it began with, although main has moved. Saved work that does
// not fit is left aside.
func TestBuildGoesOnFromSavedWork(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	ctx := context.Background()
	set(t, c, "auto", 5, 1000)
	base := r.head(t)
	_, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "s/0")
	id := func() int64 { return int64(r.count(t, `SELECT id FROM attempts WHERE live`)) }
	ok(t, c.dispatch(ctx))
	sha, bundle := r.saved(t, c, base)
	ok(t, c.SaveCheckpoint(ctx, id(), bundle))
	if err := c.SaveCheckpoint(ctx, id(), []byte("junk")); !errors.Is(err, ErrBad) {
		t.Errorf("junk was saved: %v", err)
	}
	ok(t, c.Lose(ctx, id(), "gone"))
	r.push(t, "main moves", "", map[string]string{"other": "x"})
	c.mainAt = time.Time{}
	ok(t, c.dispatch(ctx))
	s, err := c.SpecFor(ctx, id())
	if err != nil || !s.Checkpoint || s.Subject != sha || s.Base != base {
		t.Errorf("not resumed: checkpoint %v subject %s base %s, want %s on %s (%v)", s.Checkpoint, s.Subject, s.Base, sha, base, err)
	}
	fresh := func(what, base string) {
		t.Helper()
		s, err := c.SpecFor(ctx, id())
		if err != nil || s.Checkpoint || s.Subject != base {
			t.Errorf("%s: checkpoint %v subject %s (%v)", what, s.Checkpoint, s.Subject, err)
		}
	}
	r.sql(t, `UPDATE bundles SET sha=$1`, base)
	fresh("another commit than was noted", base)
	r.sql(t, `UPDATE bundles SET sha=$1`, sha)
	r.sql(t, `UPDATE jobs SET base_sha=$1`, r.head(t))
	r.sql(t, `UPDATE attempts SET subject=$1`, r.head(t))
	fresh("work on another base", r.head(t))
	r.sql(t, `UPDATE attempts SET live=false, outcome='lost'`)
	r.sql(t, `DELETE FROM bundles`)
	r.sql(t, `UPDATE jobs SET state='queued', head_sha='h', approved_sha='h'`)
	ok(t, c.dispatch(ctx))
	r.expect(t, "without saved work it starts on today's main, approved by nobody", r.head(t)+" ", `SELECT base_sha||' '||head_sha||approved_sha FROM jobs`)
	r.sql(t, `UPDATE attempts SET kind='review' WHERE live`)
	if err := c.SaveCheckpoint(ctx, id(), bundle); !errors.Is(err, ErrGone) {
		t.Errorf("a review saved work: %v", err)
	}
}

// A build that was sent back starts on today's main and is given the commit that was judged, until its own saved work holds that.
func TestABuildThatWasSentBackIsGivenItsWork(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	ctx := context.Background()
	set(t, c, "auto", 5, 1000)
	base := r.head(t)
	_, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "s/0")
	id := func() int64 { return int64(r.count(t, `SELECT id FROM attempts WHERE live`)) }
	send := func(res api.Result) {
		t.Helper()
		raw, err := json.Marshal(res)
		ok(t, err)
		ok(t, c.Accept(ctx, id(), raw))
	}
	ok(t, c.dispatch(ctx))
	if s, err := c.SpecFor(ctx, id()); err != nil || s.Earlier+s.EarlierRef != "" {
		t.Errorf("a first try was given %q %q (%v)", s.Earlier, s.EarlierRef, err)
	}
	sha, bundle := r.saved(t, c, base)
	send(api.Result{Outcome: "ok", Head: sha, Bundle: bundle})
	r.sql(t, `UPDATE jobs SET state='reviewing'`)
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) SELECT id,'review',2,head_sha,'p' FROM jobs`)
	send(api.Result{Outcome: "wrong", Subject: sha, Detail: "half of it is missing", Rows: []api.RowResult{{ID: "review", OutputSHA: strings.Repeat("a", 64)}, {ID: "security", Pass: true, OutputSHA: strings.Repeat("a", 64)}}})
	r.expect(t, "after the review", "queued review: half of it is missing", `SELECT state||' '||feedback FROM jobs`)
	r.push(t, "main moves", "", map[string]string{"other": "x"})
	c.mainAt = time.Time{}
	given := func(what string) {
		t.Helper()
		ok(t, c.dispatch(ctx))
		s, err := c.SpecFor(ctx, id())
		if err != nil || s.Checkpoint || s.Base != r.head(t) || s.Subject != s.Base || s.Earlier != sha || s.EarlierRef != earlierRef(id()) {
			t.Fatalf("%s: %+v (%v)", what, s, err)
		}
		if got := git(t, string(c.Mirror), "rev-parse", s.EarlierRef); got != sha {
			t.Errorf("%s: the ref serves %s", what, got)
		}
	}
	given("after the review")
	send(api.Result{Outcome: "wrong", Detail: "no change"})
	r.expect(t, "a build that came to nothing", "queued build: no change\n\nStill open from before:\nreview: half of it is missing", `SELECT state||' '||feedback FROM jobs`)
	given("after a build that came to nothing")
	r.sql(t, `UPDATE bundles SET sha=$1`, base)
	if s, err := c.SpecFor(ctx, id()); err != nil || s.Earlier != "" {
		t.Errorf("another commit than was noted: %q (%v)", s.Earlier, err)
	}
	send(api.Result{Outcome: "wrong", Detail: "no change"})
	r.expect(t, "the last try", "failed build: no change\n\nStill open from before:\nreview: half of it is missing", `SELECT state||' '||feedback FROM jobs`)
	ok(t, c.Release(ctx, "owner", 1))
	r.sql(t, `UPDATE bundles SET sha=$1`, sha)
	given("after the owner let it go on")
}

// Attempt numbers start above the clock's seconds, so a database that was restored gives out no number twice.
func TestAttemptNumbersAreNotReused(t *testing.T) {
	r := newRig(t)
	now := int(time.Now().Unix())
	_, done := r.controller(t)
	defer done()
	eventually(t, "a number above the clock", func() bool { return r.count(t, `SELECT last_value FROM attempts_id_seq`) >= now })
}

// A build starts on main, not on the base of another job's saved work, and nothing is left of an earlier approval. A candidate is only checked
// while its job is ready. A job that another transaction holds keeps no other waiting.
func TestStartsKeepJobsApart(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "busy", "saved", "new", "held")
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (2,'checkpoint','s','')`)
	r.sql(t, `UPDATE jobs SET base_sha='far', head_sha='h', approved_sha='h', approved_by='kim'`)
	r.sql(t, `UPDATE jobs SET state='held' WHERE key='held'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (4,'c','p','h')`)
	other, err := r.db.Begin(context.Background())
	ok(t, err)
	defer func() { _ = other.Rollback(context.Background()) }()
	_, err = other.Exec(context.Background(), `SET LOCAL idle_in_transaction_session_timeout=0; SELECT 1 FROM jobs WHERE key='busy' FOR UPDATE`)
	ok(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ok(t, c.dispatch(ctx))
	r.expect(t, "started", "saved build 1 far, new build 1 "+r.head(t), `SELECT string_agg(concat_ws(' ',j.key,a.kind,a.n,a.subject),', ' ORDER BY j.id) FROM attempts a JOIN jobs j ON j.id=a.job_id`)
	r.expect(t, "approved", "0", `SELECT count(*)::text FROM jobs WHERE state='building' AND approved_sha||approved_by||head_sha<>''`)
}

// refusing is a cluster that takes no pods.
type refusing struct{ *simPods }

func (refusing) Create(context.Context, kube.PodSpec) error { return errors.New("no room") }

// An attempt whose pod the cluster refuses waits, and that is told, until the time for a start is over. When the cluster takes it after all,
// it goes on, however late.
func TestRefusedPodsWait(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET state='reviewing'`)
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,started_at) VALUES (1,'review',1,'h','young',now()), (2,'review',1,'h','old',now()-$1::float8*interval '1 second')`, c.Cfg.StartLimit.Seconds()+60)
	const live = `SELECT coalesce(string_agg(pod,' ' ORDER BY pod),'') FROM attempts WHERE live`
	ok(t, c.pods(ctx))
	r.expect(t, "taken", "old young", live)
	for _, p := range []string{"old", "young"} {
		ok(t, r.pods.Delete(ctx, p))
	}
	c.Pods = refusing{r.pods}
	if err := c.pods(ctx); err == nil {
		t.Error("nobody hears that the cluster refuses")
	}
	r.expect(t, "refused", "young", live)
}

// A builder is told of every check, also of those that only the owner can run. A checker gets those that it can run. What a restarted
// controller does not have on its disk comes from the database.
func TestWhichChecksAWorkerIsTold(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main := r.head(t)
	sha, data := r.saved(t, c, main)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1, checks=$2`, main, []api.Check{ck("1", "look"), {ID: "2", Class: "human", Run: "look"}})
	s, err := c.SpecFor(ctx, r.attempt(t, "a", "build", main))
	if err != nil || len(s.Checks) != 2 {
		t.Errorf("%v: %+v", err, s.Checks)
	}
	r.sql(t, `UPDATE attempts SET live=false, outcome='lost', ended_at=now()`)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head',$1,$2)`, sha, data)
	fresh := r.still(t)
	id := r.attempt(t, "a", "review", sha)
	if _, err := fresh.SpecFor(ctx, id); err != nil || !fresh.Mirror.Has(ctx, sha) {
		t.Errorf("the commit to review is not there: %v", err)
	}
}
