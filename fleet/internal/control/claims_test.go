package control

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// hold puts someone else's claim on a brief, as deskclaim-ref would.
func (r *rig) hold(t *testing.T, c *Controller, id, owner string, at time.Time) string {
	t.Helper()
	ctx := context.Background()
	tag, err := c.Mirror.MakeTag(ctx, "dispatch/"+id, "assay dispatch-claim <dispatch-claim@assay.invalid>", "dispatch-claim "+id+" owner="+owner+" state=dispatched branch=feat/x note=owner=fleet-x", at)
	if err != nil {
		t.Fatal(err)
	}
	git(t, string(c.Mirror), "push", "-q", "--force", r.forge.dir, tag+":refs/dispatch/"+id)
	return tag
}

func (r *rig) refs(t *testing.T) string {
	return git(t, r.forge.dir, "for-each-ref", "--format=%(refname) %(contents)", "refs/dispatch")
}

// A brief is claimed before its build and given back when it has landed; while someone else holds it nothing is built.
func TestClaimKeepsBothPathsApart(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 0, 100000)
	foreign := r.hold(t, c, "r--s--0", "desk-7", time.Now().Add(-30*time.Hour))
	r.submit(t, c, 2)
	time.Sleep(1200 * time.Millisecond)
	if n := r.count(t, `SELECT count(*) FROM effects`); n != 0 {
		t.Error("claimed briefs that no worker is free for")
	}
	set(t, c, "auto", 10, 100000)
	eventually(t, "the free one landed, the other waits with a reason", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE key='s/1' AND state='done' AND NOT claimed OR key='s/0' AND state='queued' AND reason LIKE 'desk-7 holds refs/dispatch/r--s--0 since %release r--s--0 --repo o/r --owner desk-7'`) == 2
	})
	if n := r.count(t, `SELECT count(*) FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE j.key='s/0'`); n != 0 {
		t.Error("built a brief that someone else holds")
	}
	if n := r.count(t, `SELECT count(*) FROM events e JOIN jobs j ON j.id=e.job_id WHERE j.key='s/1' AND e.kind IN ('claimed','claim-released')`); n != 2 {
		t.Errorf("%d claim events", n)
	}
	if err := c.Cancel(ctx, "test", 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if got := git(t, r.forge.dir, "for-each-ref", "--format=%(objectname)", "refs/dispatch"); got != foreign {
		t.Errorf("someone else's claim was touched: %q", got)
	}
}

func TestJobStartsOnceTheForeignClaimIsGone(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	r.hold(t, c, "r--s--0", "desk-7", time.Now())
	r.submit(t, c, 1)
	eventually(t, "waits", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE reason LIKE 'desk-7%'`) == 1 })
	git(t, r.forge.dir, "update-ref", "-d", "refs/dispatch/r--s--0")
	_, _ = r.db.Exec(context.Background(), `UPDATE jobs SET claim_after=now()`) // five minutes later
	eventually(t, "landed", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='done' AND reason NOT LIKE 'desk-7%'`) == 1
	})
}

// The controller dies after the forge took the claim and before the database knew. The next one finds its own claim and goes on.
func TestCrashBetweenClaimAndRecord(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	ctx := context.Background()
	c, done := r.controller(t)
	set(t, c, "auto", 0, 100000)
	r.submit(t, c, 1)
	done()
	if _, err := r.db.Exec(ctx, `UPDATE control SET max_workers=5`); err != nil {
		t.Fatal(err)
	}
	if err := c.claims(ctx); err != nil {
		t.Fatal(err)
	}
	e := effect{job: 1, kind: "claim", key: "s/0"}
	if err := r.db.QueryRow(ctx, `SELECT e.id, j.uid FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.state='wanted'`).Scan(&e.id, &e.uid); err != nil {
		t.Fatal(err)
	}
	if found, _, err := c.look(ctx, &e); err != nil || found {
		t.Fatal(found, err)
	}
	if err := c.admit(ctx, e); err != nil {
		t.Fatal(err)
	}
	if _, err := c.write(ctx, e); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second) // two claims of one second are the same object
	ok(t, c.makeClaim(ctx, &e))
	if _, err := c.write(ctx, e); err == nil {
		t.Error("a second claim replaced the first")
	}
	before := r.refs(t)
	_, done = r.controller(t)
	defer done()
	eventually(t, "building", func() bool { return r.count(t, `SELECT count(*) FROM attempts`) > 0 })
	if r.count(t, `SELECT count(*) FROM writes w JOIN effects e ON e.id=w.effect_id WHERE e.kind='claim'`) != 1 || !strings.Contains(before, "owner=fleet-"+e.uid+" state=dispatched branch=fleet/") {
		t.Errorf("claimed again after the crash; the claim was %q", before)
	}
	eventually(t, "landed and given back", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done' AND NOT claimed`) == 1 })
	if got := r.refs(t); got != "" {
		t.Errorf("left behind: %s", got)
	}
}

// The job is cancelled while its claim is on the way: the claim is given back all the same.
func TestClaimOfACancelledJobIsGivenBack(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	ctx := context.Background()
	c, done := r.controller(t)
	set(t, c, "auto", 0, 100000)
	r.submit(t, c, 1)
	done()
	if _, err := r.db.Exec(ctx, `UPDATE control SET max_workers=5`); err != nil {
		t.Fatal(err)
	}
	if err := c.claims(ctx); err != nil {
		t.Fatal(err)
	}
	e := effect{job: 1, kind: "claim", key: "s/0"}
	if err := r.db.QueryRow(ctx, `SELECT e.id, j.uid FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.state='wanted'`).Scan(&e.id, &e.uid); err != nil {
		t.Fatal(err)
	}
	if err := c.Cancel(ctx, "test", 1); err != nil {
		t.Fatal(err)
	}
	ok(t, c.makeClaim(ctx, &e))
	if _, err := c.write(ctx, e); err != nil { // and the controller dies here
		t.Fatal(err)
	}
	_, done = r.controller(t)
	defer done()
	eventually(t, "given back", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE NOT claimed`) == 1 })
	if got := r.refs(t); got != "" {
		t.Errorf("left behind: %s", got)
	}
}

// Two controllers, one of them without the lock, want the same claims: one ref per job, and never a job built without it.
func TestTwoControllersClaimOnce(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	r.forge.lossy = 0.1
	c, done := r.controller(t)
	defer done()
	c2, done2 := r.controller(t)
	defer done2()
	set(t, c, "auto", 6, 100000)
	r.submit(t, c, 8)
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	var wg sync.WaitGroup
	for ctx.Err() == nil && r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done' OR claimed`) > 0 {
		c.Tick(ctx, &wg) // one of these two does not hold the lock
		c2.Tick(ctx, &wg)
		sleep(ctx, 30*time.Millisecond)
	}
	wg.Wait()
	if ctx.Err() != nil {
		r.dump(t)
		t.Fatal("not finished")
	}
	if got := r.refs(t); got != "" {
		t.Errorf("left behind: %s", got)
	}
	// Event numbers, not times: a start waits for the commit that says "claimed", but its transaction may have begun before that one.
	if n := r.count(t, `SELECT count(*) FROM events s JOIN attempts a ON a.id=s.attempt_id WHERE s.kind='attempt-start' AND a.kind='build' AND 'claimed' IS DISTINCT FROM
		(SELECT e.kind FROM events e WHERE e.job_id=s.job_id AND e.id<s.id AND e.kind IN ('claimed','claim-released') ORDER BY e.id DESC LIMIT 1)`); n != 0 {
		t.Errorf("%d builds without a claim", n)
	}
}

func TestStopAndCapHoldClaims(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 2)
	r.submit(t, c, 6)
	eventually(t, "cap reached", func() bool { return r.count(t, `SELECT count(*) FROM writes`) == 2 })
	time.Sleep(1500 * time.Millisecond)
	if n := strings.Count(r.refs(t), "refs/dispatch/"); n > 2 {
		t.Errorf("%d claims with a cap of 2 writes", n)
	}
	if err := r.db.Stop(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "no write on the wire", func() bool { c.effectMu.Lock(); defer c.effectMu.Unlock(); return c.halted && len(c.inflight) == 0 })
	before := r.refs(t)
	if err := c.Set(ctx, "test", Settings{WritesPerHour: new(100000)}); err != nil {
		t.Fatal(err)
	}
	e := effect{id: 1, job: 1, kind: "claim", key: "s/5"}
	if err := c.admit(ctx, e); !errors.Is(err, errHeldBack) {
		t.Errorf("a claim was allowed during the stop: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	if got := r.refs(t); got != before {
		t.Errorf("claims changed during the stop: %q, then %q", before, got)
	}
	if err := r.db.Resume(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "all landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done' OR claimed`) == 0 })
}

// A claim is renewed before the old tool may take it over. One that was taken over ends the build; one that cannot be renewed too.
func TestClaimRenewedLostAndLate(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	ctx := context.Background()
	r.pods.work = func(ctx context.Context, c *Controller, token string) error { // builds that never end
		id, _ := c.AttemptOf(token)
		for ctx.Err() == nil {
			if err := c.seen(ctx, id, true); err != nil {
				return err
			}
			sleep(ctx, 100*time.Millisecond)
		}
		return ctx.Err()
	}
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 1, 100000)
	r.submit(t, c, 1)
	live := func() bool {
		return r.count(t, `SELECT count(*) FROM attempts WHERE live AND running_at IS NOT NULL`) == 1
	}
	eventually(t, "building", live)
	var uid string
	if err := r.db.QueryRow(ctx, `SELECT uid FROM jobs`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	age := func(min int) {
		t.Helper()
		if _, err := r.db.Exec(ctx, `UPDATE jobs SET claim_at=now()-$1::int*interval '1 minute'`, min); err != nil {
			t.Fatal(err)
		}
	}
	old := r.hold(t, c, "r--s--0", claimOwner(uid), time.Now().Add(-70*time.Minute))
	age(70)
	eventually(t, "renewed", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='building' AND claim_at>now()-interval '1 minute'`) == 1
	})
	if now := git(t, r.forge.dir, "rev-parse", "refs/dispatch/r--s--0"); now == old {
		t.Error("the old claim still stands")
	}
	if n := r.count(t, `SELECT count(*) FROM attempts`); n != 1 {
		t.Errorf("%d attempts: the renewal disturbed the build", n)
	}
	r.hold(t, c, "r--s--0", "desk-9", time.Now())
	age(70)
	eventually(t, "the build ends", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='queued' AND tries=0 AND reason LIKE 'desk-9 holds%'`) == 1 && !live()
	})
	git(t, r.forge.dir, "update-ref", "-d", "refs/dispatch/r--s--0")
	_, _ = r.db.Exec(ctx, `UPDATE jobs SET claim_after=now()`)
	eventually(t, "building again", live)
	n := r.count(t, `SELECT max(n) FROM attempts`)
	age(111)
	eventually(t, "replaced by one with a new claim", func() bool { return live() && r.count(t, `SELECT max(n) FROM attempts`) > n })
}

// Work that was held keeps no claim. If someone else took the brief meanwhile, releasing the job does not publish it.
func TestHeldWorkIsNotPublishedOverAForeignClaim(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	c.Cfg.Protected = func([]string, string) string { return "for the owner" }
	set(t, c, "auto", 1, 100000)
	r.submit(t, c, 1)
	eventually(t, "held", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='held'`) == 1 })
	r.hold(t, c, "r--s--0", "desk-9", time.Now())
	if _, err := r.db.Exec(ctx, `UPDATE jobs SET claim_at=now()-interval '3 hours'`); err != nil {
		t.Fatal(err)
	}
	if err := c.Release(ctx, "test", 1); err != nil {
		t.Fatal(err)
	}
	eventually(t, "held again", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='held' AND reason LIKE 'desk-9 holds%'`) == 1
	})
	if got := git(t, r.forge.dir, "for-each-ref", "refs/heads/fleet"); got != "" || len(r.forge.prs) != 0 {
		t.Errorf("published: %s", got)
	}
	git(t, r.forge.dir, "update-ref", "-d", "refs/dispatch/r--s--0")
	if err := c.Release(ctx, "test", 1); err != nil {
		t.Fatal(err)
	}
	eventually(t, "reviewed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='ready'`) == 1 })
	ok(t, c.Approve(ctx, "test", 1, r.text(t, `SELECT head_sha FROM jobs`))) // what was held for its files waits for a person before it lands
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done' AND NOT claimed`) == 1 })
}
