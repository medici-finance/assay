package control

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// patience is how long a test waits for what must come. It is only used up by a fault, so it is long enough for a busy machine.
const patience = 2 * time.Minute

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatal("never happened: " + what)
}

func set(t *testing.T, c *Controller, mode string, workers, writes int) {
	t.Helper()
	if err := c.Set(context.Background(), "test", Settings{MergeMode: &mode, MaxWorkers: &workers, WritesPerHour: &writes}); err != nil {
		t.Fatal(err)
	}
}

func TestStopHaltsEverythingAndLosesNothing(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	r.submit(t, c, 14)
	eventually(t, "some work under way", func() bool { return r.count(t, `SELECT count(*) FROM attempts WHERE live`) >= 8 })
	var id int64
	if err := r.db.QueryRow(ctx, `SELECT id FROM attempts WHERE live LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := r.db.Stop(ctx, "test"); err != nil { // the database alone is enough
		t.Fatal(err)
	}
	if err := c.Seen(ctx, id); !errors.Is(err, ErrGone) {
		t.Errorf("a stopped worker's token still works: %v", err)
	}
	eventually(t, "no pods", func() bool { p, _ := r.pods.List(ctx); return len(p) == 0 })
	eventually(t, "no write on the wire", func() bool { c.effectMu.Lock(); defer c.effectMu.Unlock(); return c.halted && len(c.inflight) == 0 })
	r.forge.mu.Lock()
	writes := r.forge.writes
	r.forge.mu.Unlock()
	time.Sleep(2500 * time.Millisecond)
	r.forge.mu.Lock()
	if r.forge.writes != writes {
		t.Errorf("%d forge writes during the stop", r.forge.writes-writes)
	}
	r.forge.mu.Unlock()
	if n := r.count(t, `SELECT count(*) FROM attempts WHERE live OR started_at>(SELECT stopped_at FROM control)`); n != 0 {
		t.Errorf("%d attempts live or started during the stop", n)
	}
	if err := r.db.Resume(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "all landed after resume", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done'`) == 0 })
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE tries>0 AND key NOT LIKE '%3'`); n != 0 {
		t.Errorf("the stop used up a try on %d jobs", n)
	}
}

func TestWriteCapHoldsAcrossControllers(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	defer done()
	_, done2 := r.controller(t)
	defer done2()
	set(t, c, "auto", 10, 5)
	r.submit(t, c, 10)
	eventually(t, "cap reached", func() bool { return r.count(t, `SELECT count(*) FROM writes`) == 5 })
	time.Sleep(2 * time.Second)
	r.forge.mu.Lock()
	defer r.forge.mu.Unlock()
	if r.forge.writes > 5 {
		t.Errorf("%d writes with a cap of 5", r.forge.writes)
	}
}

func TestOwnerApprovesOneExactCommit(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	if _, err := c.Submit(ctx, "test", []NewJob{{Key: "s/1", Title: "1", Brief: "x", Gate: "human", Checks: []api.Check{ck("1", "look")}}}); err != nil {
		t.Fatal(err)
	}
	var job int64
	var head string
	eventually(t, "ready", func() bool {
		return r.db.QueryRow(ctx, `SELECT id, head_sha FROM jobs WHERE state='ready'`).Scan(&job, &head) == nil
	})
	time.Sleep(1500 * time.Millisecond)
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE state='ready'`); n != 1 {
		t.Fatal("a job for the owner moved on without the owner, even with automatic merging")
	}
	if err := c.Approve(ctx, "test", job, "0000000000000000000000000000000000000000"); !errors.Is(err, ErrNo) {
		t.Errorf("approved a different commit: %v", err)
	}
	if err := c.Approve(ctx, "test", job, head); err != nil {
		t.Fatal(err)
	}
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
}

func TestProtectedPathWaitsForOwner(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	c.Cfg.Protected = func(changed []string, _ string) string { return "touches " + changed[0] }
	set(t, c, "auto", 10, 100000)
	r.submit(t, c, 1)
	eventually(t, "held", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='held' AND reason='touches f/0.txt'`) == 1
	})
	if n := r.count(t, `SELECT count(*) FROM effects`); n != 0 {
		t.Error("a held change was published")
	}
	if err := c.Release(ctx, "test", 1); err != nil {
		t.Fatal(err)
	}
	// It has gone on, and waits for a person once more before it lands.
	eventually(t, "reviewed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='ready' AND gate='human'`) == 1 })
	ok(t, c.Approve(ctx, "test", 1, r.text(t, `SELECT head_sha FROM jobs`)))
	eventually(t, "landed after release", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
}

// Results that do not match what was asked for, or come from an attempt that is over, change nothing.
func TestResultsThatAreRefused(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	hold := make(chan struct{})
	r.pods.work = func(ctx context.Context, c *Controller, token string) error { // workers that only hold their place
		id, _ := c.AttemptOf(token)
		for ctx.Err() == nil {
			if err := c.seen(ctx, id, true); err != nil {
				return err
			}
			select {
			case <-hold:
			case <-time.After(200 * time.Millisecond):
			}
		}
		return ctx.Err()
	}
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 1, 100000)
	r.submit(t, c, 1)
	eventually(t, "attempt", func() bool { return r.count(t, `SELECT count(*) FROM attempts WHERE running_at IS NOT NULL`) == 1 })
	id := int64(r.count(t, `SELECT max(id) FROM attempts`))
	send := func(id int64, v api.Result) error { b, _ := json.Marshal(v); return c.Accept(ctx, id, b) }
	if err := send(id, api.Result{Outcome: "ok", Head: "x", Bundle: []byte("junk")}); !errors.Is(err, ErrBad) {
		t.Errorf("junk bundle: %v", err)
	}
	if err := send(id, api.Result{Outcome: "perfect"}); !errors.Is(err, ErrBad) {
		t.Errorf("unknown outcome: %v", err)
	}
	if err := c.Lose(ctx, id, "test"); err != nil {
		t.Fatal(err)
	}
	if err := send(id, api.Result{Outcome: "wrong"}); !errors.Is(err, ErrGone) {
		t.Errorf("late result: %v", err)
	}
	if n := r.count(t, `SELECT tries FROM jobs`); n != 0 {
		t.Error("refused results used up a try")
	}
	// judge: rows must be the frozen ones, all of them, and the claim must match them.
	ck := func(outcome string, rows ...api.RowResult) error {
		return c.judge(ctx, 1, "check", &api.Result{Outcome: outcome, Rows: rows})
	}
	good := api.RowResult{ID: "1", Command: "look", Pass: true}
	for name, err := range map[string]error{
		"no rows":         ck("ok"),
		"other command":   ck("ok", api.RowResult{ID: "1", Command: "true", Pass: true}),
		"extra row":       ck("ok", good, api.RowResult{ID: "2", Command: "look", Pass: true}),
		"twice":           ck("ok", good, good),
		"failing yet ok":  ck("ok", api.RowResult{ID: "1", Command: "look"}),
		"passing yet bad": ck("wrong", good),
	} {
		if !errors.Is(err, ErrBad) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	if err := ck("ok", good); err != nil {
		t.Errorf("a good result: %v", err)
	}
	if _, ok := c.AttemptOf("1.00"); ok {
		t.Error("forged token accepted")
	}
}

// Work that is on main already is closed by its checks alone. When they fail, it is repaired once, as any other work is made.
func TestBuiltWorkIsClosedByItsChecks(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	repairs := func(v string) { ok(t, c.Set(ctx, "kim", Settings{Repairs: &v})) }
	repairs("on")
	r.submit(t, c, 1) // puts f/0.txt on main
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
	k := []api.Check{ck("1", "look")}
	if _, err := c.Submit(ctx, "test", []NewJob{{Key: "b/1", Title: "0", Brief: "x", Gate: "model", Checks: k, Built: true}, {Key: "b/2", Title: "77", Brief: "x", Gate: "model", Checks: k, Built: true},
		{Key: "b/3", Title: "0", Brief: "x", Gate: "human", Checks: k, Built: true}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "good one closed, missing one repaired", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE key='b/1' AND state='done' OR key='b/2' AND state='done' AND pr<>0 AND NOT built`) == 2
	})
	time.Sleep(1200 * time.Millisecond)
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE key='b/3' AND state='ready'`); n != 1 {
		t.Error("a human-gated brief was closed without the owner")
	}
	if n := r.count(t, `SELECT count(*) FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE j.built AND a.kind<>'check'`); n != 0 {
		t.Error("built work was built or reviewed again")
	}
	if n := r.count(t, `SELECT count(*) FROM events WHERE detail LIKE 'its checks fail on main: repairing%'`); n != 1 {
		t.Errorf("%d repairs, want 1", n)
	}
	// Switched off, nothing is built until the owner switches it on and lets the job go on.
	repairs("off")
	if _, err := c.Submit(ctx, "test", []NewJob{{Key: "b/4", Title: "78", Brief: "x", Gate: "model", Checks: k, Built: true}}); err != nil {
		t.Fatal(err)
	}
	const held = `SELECT count(*) FROM jobs WHERE key='b/4' AND state='held' AND built AND reason LIKE 'its checks fail on main, and repairs are switched off%check 1: look%'`
	eventually(t, "held", func() bool { return r.count(t, held) == 1 })
	id := r.count(t, `SELECT id FROM jobs WHERE key='b/4'`)
	ok(t, c.Release(ctx, "kim", int64(id)))
	eventually(t, "checked again and held again", func() bool {
		return r.count(t, held) == 1 && r.count(t, `SELECT count(*) FROM attempts WHERE job_id=$1 AND kind='check'`, id) == 2
	})
	if n := r.count(t, `SELECT count(*) FROM attempts WHERE job_id=$1 AND kind<>'check'`, id); n != 0 {
		t.Error("built while repairs were off")
	}
	repairs("on")
	ok(t, c.Release(ctx, "kim", int64(id)))
	eventually(t, "repaired", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE key='b/4' AND state='done' AND pr<>0`) == 1
	})
}

// A change that rewrites the script its own check runs waits for the owner; so does, at the merge, a job with an expectation that no
// machine can settle.
func TestChecksThatNeedAPerson(t *testing.T) {
	r := newRig(t)
	r.push(t, "a script", "", map[string]string{"f/0.txt": "echo old\n"})
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	if _, err := c.Submit(context.Background(), "test", []NewJob{
		{Key: "s/0", Title: "0", Brief: "narrow", Gate: "model", Checks: []api.Check{ck("1", "sh f/0.txt")}},
		{Key: "s/1", Title: "1", Brief: "x", Gate: "model", Checks: []api.Check{{ID: "1", Class: "ci", Run: "look", Expect: ck("", "").Expect, Unmatched: []string{"it says PASS"}}, {ID: "9", Class: "human", Text: "is it nice?"}}}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "both wait", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE id=1 AND state='held' AND reason LIKE '%not named: [f/0.txt] [f/0.txt]%' OR id=2 AND state='ready' AND reason LIKE 'The fleet did not run these checks, so settle them yourself: 9 (%is it nice?%Look at these too%1 (it says PASS)%'`) == 2
	})
	time.Sleep(time.Second)
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`); n != 0 {
		t.Error("landed without a person")
	}
}
