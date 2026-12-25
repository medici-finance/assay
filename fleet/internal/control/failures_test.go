package control

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// What could not be read is never taken for good news: "nobody holds it", "there is none", "it has landed".

// faulty is a forge whose named calls fail with err, without doing anything. "" means every look.
type faulty struct {
	forge.Forge
	calls string
	err   error
	mu    sync.Mutex
	count map[string]int
}

func (f *faulty) fails(call string, looks bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.count == nil {
		f.count = map[string]int{}
	}
	f.count[call]++
	if f.calls == "" && looks || slices.Contains(strings.Fields(f.calls), call) {
		return f.err
	}
	return nil
}

func (f *faulty) Ref(ctx context.Context, repo, b string) (string, error) {
	if err := f.fails("Ref", true); err != nil {
		return "", err
	}
	return f.Forge.Ref(ctx, repo, b)
}
func (f *faulty) FindPR(ctx context.Context, repo, b string) (int, error) {
	if err := f.fails("FindPR", true); err != nil {
		return 0, err
	}
	return f.Forge.FindPR(ctx, repo, b)
}
func (f *faulty) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	if err := f.fails("IsOpen", true); err != nil {
		return false, err
	}
	return f.Forge.IsOpen(ctx, repo, n)
}
func (f *faulty) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	if err := f.fails("Approved", true); err != nil {
		return false, err
	}
	return f.Forge.Approved(ctx, repo, n, sha, login)
}
func (f *faulty) FetchRef(ctx context.Context, dir, repo, ref string) (string, error) {
	if err := f.fails("FetchRef", true); err != nil {
		return "", err
	}
	return f.Forge.FetchRef(ctx, dir, repo, ref)
}
func (f *faulty) Fetch(ctx context.Context, dir, repo string) (string, error) {
	if err := f.fails("Fetch", true); err != nil {
		return "", err
	}
	return f.Forge.Fetch(ctx, dir, repo)
}
func (f *faulty) OpenPRs(ctx context.Context, repo string) ([]forge.PR, error) {
	if err := f.fails("OpenPRs", true); err != nil {
		return nil, err
	}
	return f.Forge.OpenPRs(ctx, repo)
}
func (f *faulty) Push(ctx context.Context, dir, repo, b, sha string, old *string) error {
	if err := f.fails("Push", false); err != nil {
		return err
	}
	return f.Forge.Push(ctx, dir, repo, b, sha, old)
}
func (f *faulty) OpenPR(ctx context.Context, repo, b, title, body string) (int, error) {
	if err := f.fails("OpenPR", false); err != nil {
		return 0, err
	}
	return f.Forge.OpenPR(ctx, repo, b, title, body)
}
func (f *faulty) SwapRef(ctx context.Context, dir, repo, ref, id, old string) error {
	if err := f.fails("SwapRef", false); err != nil {
		return err
	}
	return f.Forge.SwapRef(ctx, dir, repo, ref, id, old)
}
func (f *faulty) ClosePR(ctx context.Context, repo string, n int) error {
	if err := f.fails("ClosePR", false); err != nil {
		return err
	}
	return f.Forge.ClosePR(ctx, repo, n)
}
func (f *faulty) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	if err := f.fails("Approve", false); err != nil {
		return err
	}
	return f.Forge.Approve(ctx, repo, n, sha, body)
}

// allWrites wants one forge write of every kind, each of a job of its own, with something real to write.
func allWrites(t *testing.T) (*rig, *Controller, *faulty) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	r.claim = "r"
	c := r.still(t)
	f := &faulty{Forge: r.forge, err: errLost}
	c.Verifier, c.Reviewer = &Identity{Login: "v", Forge: &faulty{Forge: r.verifier.Forge, err: errLost}}, &Identity{Login: "a", Forge: &faulty{Forge: r.reviewer.Forge, err: errLost}}
	set(t, c, "auto", 10, 100000)
	main, err := c.Main(context.Background())
	ok(t, err)
	kinds := []string{"claim", "unclaim", "push", "open_pr", "close_pr", "approve_pr", "land"}
	r.queue(t, c, kinds...)
	r.sql(t, `UPDATE jobs SET state='held', gate='model'`)
	next := r.change(t, c, main, map[string]string{"new": "x"})
	for _, k := range kinds {
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT $1||':x', id, $1, jsonb_build_object('sha',$2::text,'parent',$3::text) FROM jobs WHERE key=$1`, k, next, main)
	}
	r.sql(t, `INSERT INTO effects (key,kind,payload) SELECT k||':x', k, jsonb_build_object('sha',$1::text,'parent',$2::text,'branch','fleet/evidence-x') FROM unnest(ARRAY['evidence_push','evidence_pr','evidence_land']) k`, next, main)
	c.Forge, c.mainAt = f, time.Time{}
	return r, c, f
}

// each runs each wanted write once, whatever stands before it in its lane.
func (r *rig) each(t *testing.T, c *Controller) {
	t.Helper()
	rows, err := r.db.Query(context.Background(), `SELECT kind FROM effects WHERE state='wanted' ORDER BY id`)
	ok(t, err)
	kinds, err := pgx.CollectRows(rows, pgx.RowTo[string])
	ok(t, err)
	for _, k := range kinds {
		var e effect
		var raw struct{ SHA, Parent, Branch string }
		ok(t, r.db.QueryRow(context.Background(), `SELECT e.id, e.lane, coalesce(e.job_id,0), e.kind, e.payload, coalesce(j.uid,''), coalesce(j.key,'') FROM effects e LEFT JOIN jobs j ON j.id=e.job_id WHERE e.kind=$1`, k).
			Scan(&e.id, &e.lane, &e.job, &e.kind, &raw, &e.uid, &e.key))
		e.want, e.pr = want{SHA: raw.SHA, Parent: raw.Parent, Branch: raw.Branch}, 1
		_ = c.runEffect(context.Background(), e)
	}
}

const effectStates = `SELECT coalesce(string_agg(kind||' '||state,', ' ORDER BY kind),'') FROM effects WHERE kind<>'close_pr'`

// The forge cannot be read: nothing is written, nothing is recorded, and every write is still wanted, with the reason, for later.
func TestFailedLookIsNoAnswer(t *testing.T) {
	r, c, _ := allWrites(t)
	r.sql(t, `DELETE FROM effects WHERE kind='close_pr'`) // the one write without a look
	before := r.forge.writes
	states := r.text(t, effectStates)
	r.each(t, c)
	if n := r.forge.writes - before; n != 0 {
		t.Errorf("%d writes after a failed look", n)
	}
	r.expect(t, "writes that were counted", "0", `SELECT count(*)::text FROM writes`)
	r.expect(t, "what is wanted", states, effectStates)
	r.expect(t, "not explained or not put off", "", `SELECT coalesce(string_agg(kind,','),'') FROM effects WHERE error='' OR not_before<=now()`)
}

// The forge refuses for good: the write is dropped, its job waits for the owner with the reason, and nobody asks again.
func TestRefusalIsNotRepeated(t *testing.T) {
	r, c, f := allWrites(t)
	r.sql(t, `UPDATE jobs SET state='publishing' WHERE key IN ('push','open_pr'); UPDATE jobs SET state='landing' WHERE key='land'; UPDATE jobs SET state='queued', claimed=true WHERE key='claim'`)
	no := fmt.Errorf("%w: a rule forbids it", forge.ErrRefused)
	all := []*faulty{f, c.Verifier.Forge.(*faulty), c.Reviewer.Forge.(*faulty)}
	for _, f := range all {
		f.calls, f.err = "Push OpenPR SwapRef ClosePR Approve", no
	}
	git(t, r.forge.dir, "update-ref", "refs/dispatch/r--unclaim", r.hold(t, c, "r--unclaim", claimOwner(r.text(t, `SELECT uid FROM jobs WHERE key='unclaim'`)), time.Now()))
	for range 3 {
		r.each(t, c)
	}
	for i, f := range all {
		for call, n := range f.count {
			if most := map[string]int{"Push": 3, "OpenPR": 1, "SwapRef": 2, "ClosePR": 1, "Approve": 1}[call]; most != 0 && n > most {
				t.Errorf("identity %d: %s was asked %d times", i, call, n)
			}
		}
	}
	r.expect(t, "still wanted", "", `SELECT coalesce(string_agg(kind,', '),'') FROM effects WHERE state='wanted'`)
	r.expect(t, "waiting for the owner", "close_pr, land, open_pr, push", `SELECT string_agg(key,', ' ORDER BY key) FROM jobs WHERE state='held' AND reason LIKE 'the forge refused the '||key||':%a rule forbids it'`)
}

// Only main itself says that something has landed. No answer of the forge to the push does, whatever its words are.
func TestLandingIsReadFromMain(t *testing.T) {
	for _, answer := range []error{errors.New("already merged"), fmt.Errorf("%w: already merged", forge.ErrRefused), fmt.Errorf("%w: already up to date", forge.ErrMoved), errLost} {
		r, c := trainRig(t)
		r.ready(t, c, "a", r.head(t), "a", "x")
		r.train(t, c)
		r.verdict(t, "a", "pass")
		r.train(t, c)
		f := &faulty{Forge: r.forge, calls: "Push", err: answer}
		c.Forge = f
		r.act(t, c)
		r.act(t, c)
		if f.count["Push"] == 0 {
			t.Fatal("nothing was tried")
		}
		if n := r.count(t, `SELECT count(*) FROM jobs WHERE state='done' OR landed_sha<>''`) + r.count(t, `SELECT count(*) FROM effects WHERE state='done'`); n != 0 {
			t.Errorf("%v: recorded as landed", answer)
		}
	}
}

// A landed job has no live attempt left, whatever kind it was, and nothing more to write.
func TestLandingEndsTheAttempts(t *testing.T) {
	r, c := trainRig(t)
	for _, kind := range []string{"build", "review", "check"} {
		r.queue(t, c, kind)
		id := r.attempt(t, kind, kind, "h")
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'push:'||$1, id, 'push', '{}' FROM jobs WHERE key=$1`, kind)
		ok(t, c.finishLanding(context.Background(), int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, kind)), "sha"))
		if err := c.Seen(context.Background(), id); !errors.Is(err, ErrGone) {
			t.Errorf("the %s goes on: %v", kind, err)
		}
	}
	r.expect(t, "still wanted", "0", `SELECT count(*)::text FROM effects WHERE state='wanted'`)
	ok(t, c.pods(context.Background()))
	if n := r.pods.names(); len(n) != 0 {
		t.Errorf("pods left: %v", n)
	}
}

// A claim that cannot be read, or whose text nobody understands, is somebody's. The brief is not built.
func TestUnreadableClaimIsNotFree(t *testing.T) {
	for what, set := range map[string]func(r *rig, c *Controller){
		"no answer":     func(_ *rig, c *Controller) { c.Forge = &faulty{Forge: c.Forge, calls: "FetchRef", err: errLost} },
		"no tag":        func(r *rig, _ *Controller) { git(t, r.forge.dir, "update-ref", "refs/dispatch/r--a--1", r.head(t)) },
		"without owner": func(r *rig, c *Controller) { r.hold(t, c, "r--a--1", "", time.Now()) },
	} {
		r, c := claimRig(t)
		r.idle()
		r.queue(t, c, "a/1")
		set(r, c)
		before := r.refs(t)
		ok(t, c.claims(context.Background()))
		r.act(t, c)
		ok(t, c.dispatch(context.Background()))
		if n := r.count(t, `SELECT count(*) FROM attempts`) + r.count(t, `SELECT count(*) FROM jobs WHERE claim_at IS NOT NULL`); n != 0 || r.refs(t) != before {
			t.Errorf("%s: the brief was taken as free; claims %q", what, r.refs(t))
		}
	}
}

// Each step says that it could not read the database. None takes that for "there is nothing to do".
func TestStepsReportWhatTheyCannotRead(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	r.claim = "r"
	c := r.still(t)
	ctx := context.Background()
	set(t, c, "auto", 10, 1000)
	on(t, c, "on")
	r.checked(t, c, "01", "verified")
	head := r.ready(t, c, "a", r.head(t), "a", "x")
	r.queue(t, c, "b", "c", "d")
	r.sql(t, `UPDATE jobs SET built=true, state='ready' WHERE key='b'; UPDATE jobs SET state='building', claim_at=now()-interval '1 day' WHERE key='c'`)
	r.attempt(t, "c", "build", "x")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'push:x', id, 'push', '{}' FROM jobs WHERE key='d'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) SELECT id, 'x', 'x', $1 FROM jobs WHERE key='a'`, head)
	steps := map[string]func(context.Context) error{"pods": c.pods, "train": c.train, "built": c.built, "intake": c.intake, "explain": c.explain, "claims": c.claims, "record": c.record, "dispatch": c.dispatch,
		"effects": func(ctx context.Context) error { return c.startEffects(ctx, new(sync.WaitGroup)) }}
	for name, step := range steps {
		table := map[string]string{"pods": "attempts", "record": "records", "effects": "effects"}[name]
		if table == "" {
			table = "jobs"
		}
		r.sql(t, `ALTER TABLE `+table+` RENAME TO gone`)
		if err := step(ctx); err == nil {
			t.Errorf("%s: a table is missing, and it saw nothing wrong", name)
		}
		r.sql(t, `CREATE VIEW `+table+` AS SELECT * FROM gone WHERE 1/(length($$x$$)-id+id-1)=0`) // now the reading breaks off after it has begun
		if err := step(ctx); err == nil {
			t.Errorf("%s: the reading broke off, and it saw nothing wrong", name)
		}
		r.sql(t, `DROP VIEW `+table)
		r.sql(t, `ALTER TABLE gone RENAME TO `+table)
	}
	// A row that cannot be read is no reason to go on with the others.
	for name, column := range map[string]string{"pods": "attempts.pod", "train": "jobs.title", "record": "jobs.brief", "intake": "jobs.brief_path"} {
		table, col, _ := strings.Cut(column, ".")
		r.sql(t, `ALTER TABLE `+table+` ALTER COLUMN `+col+` DROP NOT NULL, ADD COLUMN kept text`)
		r.sql(t, `UPDATE `+table+` SET kept=`+col+`, `+col+`=NULL`)
		c.known = recorded{}
		r.sql(t, `UPDATE control SET intake_try=NULL, intake_sha=''`)
		if err := steps[name](ctx); err == nil {
			t.Errorf("%s: %s is unreadable, and it saw nothing wrong", name, column)
		}
		r.sql(t, `UPDATE `+table+` SET `+col+`=kept`)
		r.sql(t, `ALTER TABLE `+table+` ALTER COLUMN `+col+` SET NOT NULL, DROP COLUMN kept`)
	}
	r.sql(t, `UPDATE effects SET payload='[]'`)
	if err := steps["effects"](ctx); err == nil {
		t.Error("effects: a payload is unreadable, and it saw nothing wrong")
	}
}

// Whether the evidence's pull request is still open is not guessed: nothing new is pushed until the forge says it.
func TestEvidenceWaitsForAnAnswer(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented"})
	c := r.still(t)
	set(t, c, "approve", 10, 1000)
	r.checked(t, c, "01", "verified")
	ok(t, c.record(context.Background()))
	r.act(t, c)
	ok(t, c.record(context.Background()))
	r.act(t, c)
	r.checked(t, c, "02", "verified")
	for _, call := range []string{"FindPR", "IsOpen"} {
		c.Verifier = &Identity{Login: r.verifier.Login, ID: r.verifier.ID, Forge: &faulty{Forge: r.verifier.Forge, calls: call, err: errLost}}
		c.known = recorded{}
		if err := c.record(context.Background()); !errors.Is(err, errLost) || r.count(t, `SELECT count(*) FROM effects WHERE kind='evidence_push'`) != 1 {
			t.Errorf("%s failed, and it went on: %v", call, err)
		}
	}
	c.Verifier = r.verifier
	ok(t, c.record(context.Background()))
	r.expect(t, "the second batch", "1", `SELECT count(DISTINCT payload->>'branch')::text FROM effects WHERE kind='evidence_push' HAVING count(*)=2`)
}

// A stop ends a write that is waiting for the forge, and the write is wanted again afterwards.
func TestStopEndsAWriteUnderWay(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	set(t, c, "auto", 5, 1000)
	f := &hangingForge{Forge: r.forge, began: make(chan struct{})}
	c.Forge = f
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('pr:1',1,'open_pr','{}')`)
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ok(t, c.startEffects(ctx, &wg))
	select {
	case <-f.began:
	case <-ctx.Done():
		t.Fatal("the write did not begin")
	}
	c.Halt(true)
	wg.Wait()
	if ctx.Err() != nil {
		t.Error("the write went on during the stop")
	}
	r.expect(t, "afterwards", "wanted", `SELECT state FROM effects`)
}

type hangingForge struct {
	forge.Forge
	began chan struct{}
}

func (f *hangingForge) OpenPR(ctx context.Context, _, _, _, _ string) (int, error) {
	close(f.began)
	<-ctx.Done()
	return 0, ctx.Err()
}

// Each attempt has a pod of its own name, so that the end of one is never taken for the end of the next.
func TestPodNamesAreNotReused(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	set(t, c, "auto", 5, 1000)
	r.queue(t, c, "s/0")
	for range 2 {
		ok(t, c.dispatch(context.Background()))
		ok(t, c.Lose(context.Background(), int64(r.count(t, `SELECT max(id) FROM attempts`)), "x"))
	}
	r.expect(t, "pods", "job-1-1-build, job-1-2-build", `SELECT string_agg(pod,', ' ORDER BY id) FROM attempts`)
}

// A list of checks in which two have one name, or one has none, is refused whole: a result could not be told apart.
func TestBadChecksAreNotQueued(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	good := []api.Check{{ID: "1", Command: "true"}}
	job := func(key string, checks ...api.Check) NewJob {
		return NewJob{Key: key, Brief: "x", Gate: "model", Checks: checks}
	}
	for what, j := range map[string]NewJob{"one name twice": job("a", good[0], good[0]), "no name": job("a", api.Check{Command: "true"}), "no key": job(" ", good...), "no brief": {Key: "a", Checks: good}} {
		if n, err := c.Submit(context.Background(), "t", []NewJob{job("good", good...), j}); !errors.Is(err, ErrNo) || n != 0 || r.jobs(t) != "" {
			t.Errorf("%s: %d jobs, %v, queue %q", what, n, err, r.jobs(t))
		}
	}
	_, err := c.Submit(context.Background(), "t", []NewJob{{Key: "no gate", Brief: "x", Checks: good}, {Key: "unread", Brief: "x", Gate: "model", Checks: []api.Check{{ID: "1", Command: "true", Expect: "it looks right"}}},
		job("no checks"), job("plain", good...), {Key: "waits", Brief: "x", Gate: "model", Checks: good, Hold: "why"}, {Key: "done", Done: "sha"}})
	ok(t, err)
	r.expect(t, "the queue", "done done human real, no checks held model real, no gate queued human real, plain queued model real, unread queued human real, waits held model real",
		`SELECT string_agg(key||' '||state||' '||gate||' '||data_class,', ' ORDER BY key COLLATE "C") FROM jobs`)
}

// A brief's gate is the gate of its job, from the file on main through a change of it.
func TestIntakeKeepsTheGate(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	c.Cfg.IntakeGap = 0
	set(t, c, "auto", 0, 1000)
	on(t, c, "on")
	gates := func(want string) {
		t.Helper()
		r.sql(t, `UPDATE control SET intake_try=NULL`)
		c.mainAt = time.Time{}
		ok(t, c.intake(context.Background()))
		r.expect(t, "gates", want, `SELECT string_agg(key||' '||gate,', ' ORDER BY key) FROM jobs`)
	}
	b := map[string]testBrief{"01": {status: "todo"}, "02": {status: "todo", gate: "human"}, "03": {status: "todo", risk: "yes"}, "04": {status: "todo", expect: "it looks right"}, "05": {status: "implemented", gate: "human"}}
	r.board(t, "active", b)
	gates("s/01 model, s/02 human, s/03 human, s/04 human, s/05 human")
	b["01"], b["02"] = testBrief{status: "todo", gate: "human"}, testBrief{status: "todo"}
	r.board(t, "active", b)
	gates("s/01 human, s/02 model, s/03 human, s/04 human, s/05 human")
}
