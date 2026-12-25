package control

import (
	"context"
	"testing"
	"time"
)

// What a finished write means for its job.
func TestFinishedWriteMovesItsJob(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	r.queue(t, c, "s/0", "s/1")
	r.sql(t, `UPDATE jobs SET state=CASE id WHEN 1 THEN 'publishing' ELSE 'cancelled' END`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('open:1',1,'open_pr','{}'),('push:1',1,'push','{}'),('open:2',2,'open_pr','{}')`)
	id := func(key string) int64 { return int64(r.count(t, `SELECT id FROM effects WHERE key='`+key+`'`)) }
	ok(t, c.finish(ctx, effect{id: id("open:1"), job: 1, lane: "job:1", kind: "open_pr"}, map[string]any{"pr": 7}))
	r.expect(t, "with a write left", "publishing 7", `SELECT state||' '||pr FROM jobs WHERE id=1`)
	ok(t, c.finish(ctx, effect{id: id("push:1"), job: 1, lane: "job:1", kind: "push"}, nil))
	r.expect(t, "with none left", "reviewing 7", `SELECT state||' '||pr FROM jobs WHERE id=1`)
	ok(t, c.finish(ctx, effect{id: id("open:2"), job: 2, lane: "job:2", kind: "open_pr"}, map[string]any{"pr": 8}))
	r.expect(t, "a pull request of a cancelled job", "cancelled 8 close_pr", `SELECT j.state||' '||j.pr||' '||e.kind FROM jobs j JOIN effects e ON e.job_id=j.id AND e.state='wanted' WHERE j.id=2`)
}

// The longer a write fails, the longer the wait, up to a minute.
func TestFailingWriteIsTriedLessAndLessOften(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	c.Forge = &faulty{Forge: r.forge, calls: "Ref Push", err: errLost}
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1',1,'push','{"sha":"x"}')`)
	for runs, least := range map[int]int{0: 1, 5: 32, 60: 60} {
		at := time.Now()
		_ = c.runEffect(context.Background(), effect{id: 1, job: 1, lane: "job:1", kind: "push", uid: "0123456789abcdef", runs: runs})
		if got := r.count(t, `SELECT extract(epoch FROM not_before-now())::int FROM effects`); got < least-1-int(time.Since(at).Seconds()) || got > least+1 {
			t.Errorf("after %d tries: %d s, want %d", runs, got, least)
		}
	}
}

// Main is asked again after a landing, whatever is remembered of it.
func TestLandingForgetsTheOldMain(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	c := r.still(t)
	c.mainAt = time.Now()
	ok(t, c.finish(context.Background(), effect{id: 1, lane: "evidence", kind: "evidence_land"}, nil))
	if !c.mainAt.IsZero() {
		t.Error("main is taken from memory after a landing")
	}
}

// A candidate that is on neither main nor this disk has not landed.
func TestMissingCandidateHasNotLanded(t *testing.T) {
	r, c := trainRig(t)
	gone := "0123456789012345678901234567890123456789"
	for _, kind := range []string{"land", "evidence_land"} {
		if done, _, err := c.look(context.Background(), &effect{kind: kind, lane: "x", want: want{SHA: gone, Parent: gone}}); done || err == nil {
			t.Errorf("%s: landed %v, %v", kind, done, err)
		}
	}
	_ = r
}

// Without an identity for it, evidence waits.
func TestEvidenceNeedsItsIdentity(t *testing.T) {
	r, c, _ := allWrites(t)
	c.Verifier, c.Reviewer, c.Cfg.ForgeParallel = nil, nil, 20
	for range 3 {
		r.act(t, c)
	}
	r.expect(t, "waiting", "approve_pr evidence_land evidence_pr evidence_push", `SELECT string_agg(kind,' ' ORDER BY kind) FROM effects WHERE state='wanted' AND runs=0 AND (lane='evidence' OR kind='approve_pr')`)
}

// With one place for a write, a landing goes before what was asked for earlier.
func TestLandingGoesFirst(t *testing.T) {
	r, c, f := allWrites(t)
	c.Cfg.ForgeParallel = 1
	f.calls, f.err = "Ref Fetch FindPR FetchRef", errLost
	r.act(t, c)
	r.expect(t, "tried", "land", `SELECT coalesce(string_agg(kind,' '),'') FROM effects WHERE error<>'' OR runs>0 OR state<>'wanted'`)
}

// The lock of a controller whose machine vanished is given up by the database within half a minute.
func TestLockOfAVanishedControllerEnds(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { defer close(ended); _ = c.lead(ctx) }()
	eventually(t, "it leads", c.Leads)
	cancel()
	<-ended
	for range c.DB.Stat().IdleConns() {
		conn, err := c.DB.Acquire(context.Background())
		ok(t, err)
		defer conn.Release()
		var idle, gap, tries int
		ok(t, conn.QueryRow(context.Background(), `SELECT split_part(current_setting('tcp_keepalives_idle'),' ',1)::int, current_setting('tcp_keepalives_interval')::int, current_setting('tcp_keepalives_count')::int`).Scan(&idle, &gap, &tries))
		if idle > 0 && gap > 0 && tries > 0 && idle+gap*tries <= 30 {
			return
		}
	}
	t.Error("no connection of the leader notices that the other end is gone")
}
