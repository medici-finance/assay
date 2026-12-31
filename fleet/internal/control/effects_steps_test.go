package control

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/forge"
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
	r.submitBriefs(t, c, []string{"01"}, false)
	ok(t, c.finish(context.Background(), effect{id: 1, job: 1, lane: "job:1", kind: "land", want: want{SHA: "x"}}, nil))
	if !c.mainAt.IsZero() {
		t.Error("main is taken from memory after a landing")
	}
}

// A candidate that is on neither main nor this disk has not landed.
func TestMissingCandidateHasNotLanded(t *testing.T) {
	r, c := trainRig(t)
	gone := "0123456789012345678901234567890123456789"
	if done, _, err := c.look(context.Background(), &effect{kind: "land", lane: "job:1", uid: "0123456789abcdef", want: want{SHA: gone, Parent: gone}}); done || err == nil {
		t.Errorf("landed %v, %v", done, err)
	}
	_ = r
}

// Without an identity for it, an approval waits.
func TestApprovalNeedsItsIdentity(t *testing.T) {
	r, c, _ := allWrites(t)
	c.Reviewer, c.Cfg.ForgeParallel = nil, 20
	for range 3 {
		r.act(t, c)
	}
	r.expect(t, "waiting", "approve_pr", `SELECT string_agg(kind,' ' ORDER BY kind) FROM effects WHERE state='wanted' AND runs=0 AND kind='approve_pr'`)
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

// What the forge's answer to a push means for the job. On a branch a second writer is no reason to begin again; that main was
// rewritten below the work is. A write above the hourly cap waits a while, and everything that waits says why.
func TestWhatAPushMeetsOnItsWay(t *testing.T) {
	r, c := trainRig(t)
	f := &faulty{Forge: r.forge, calls: "Push", err: forge.ErrMoved}
	c.Forge = f
	r.queue(t, c, "a")
	head := r.change(t, c, r.head(t), map[string]string{"a": "1"})
	r.sql(t, `UPDATE jobs SET state='publishing', base_sha=$1, head_sha=$2`, r.head(t), head)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1',1,'push',jsonb_build_object('sha',$1::text))`, head)
	const state = `SELECT j.state||' '||e.state||' '||e.runs||' '||(e.error<>'')||' '||(e.not_before>now()+interval '9 seconds') FROM jobs j JOIN effects e ON e.job_id=j.id`
	r.act(t, c)
	r.expect(t, "a second writer", "publishing wanted 1 true false", state)
	c.pauseTo = time.Time{}
	r.sql(t, `UPDATE control SET writes_per_hour=(SELECT count(*) FROM writes)`)
	r.act(t, c)
	r.expect(t, "no room in this hour", "publishing wanted 1 true true", state)
	r.sql(t, `UPDATE control SET writes_per_hour=100`)
	gone := "0123456789012345678901234567890123456789"
	r.sql(t, `UPDATE jobs SET head_sha=$1, base_sha=$1`, gone)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head',$1,'')`, gone)
	r.sql(t, `UPDATE effects SET payload=jsonb_build_object('sha',$1::text)`, gone)
	r.act(t, c)
	r.expect(t, "main was rewritten", "queued dropped", `SELECT j.state||' '||e.state FROM jobs j JOIN effects e ON e.job_id=j.id`)
}

// The record of writes is kept for longer than the hour it is needed for, and not for ever.
func TestRecordOfWritesIsKeptTwoDays(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "a")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('pr:1',1,'open_pr','{}')`)
	r.sql(t, `INSERT INTO writes (at,effect_id) SELECT now()-h*interval '1 hour', 1 FROM unnest(ARRAY[2,47,49]) h`)
	ok(t, c.admit(context.Background(), r.wanted(t, 1, "open_pr")))
	r.expect(t, "hours", "0 2 47", `SELECT string_agg(round(extract(epoch FROM now()-at)/3600)::text,' ' ORDER BY at DESC) FROM writes`)
}

// A write that is wanted again begins afresh: due at once, behind what was wanted before it. One that waits keeps its pause, so that nothing
// gets round it, and a push that was done is not done again.
func TestWantedAgain(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	c.Cfg.Claim = ""
	r.queue(t, c, "a")
	want := func(kind string) {
		t.Helper()
		ok(t, r.db.Tx(ctx, func(tx pgx.Tx) error {
			if kind == "claim" {
				_, err := tx.Exec(ctx, wantClaim, []int64{1})
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE jobs SET state='building'`); err != nil {
				return err
			}
			return c.publish(ctx, tx, 1, "building", "h")
		}))
	}
	fresh := map[string]bool{"claim dropped": true, "claim done": true, "push dropped": true}
	for _, kind := range []string{"claim", "push"} {
		for _, state := range []string{"wanted", "done", "dropped"} {
			r.sql(t, `DELETE FROM effects`)
			want(kind)
			r.sql(t, `UPDATE effects SET state=$1, runs=7, not_before=now()+interval '1 hour', error='x', done_at=CASE WHEN $1<>'wanted' THEN now() END WHERE kind=$2`, state, kind)
			r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('close:1',1,'close_pr','{}')`)
			want(kind)
			now := map[bool]string{true: "wanted t t", false: state + " f " + map[bool]string{true: "t", false: "f"}[state == "wanted"]}[fresh[kind+" "+state]]
			r.expect(t, kind+" "+state, now, `SELECT concat_ws(' ',state,not_before<=now(),done_at IS NULL) FROM effects WHERE kind=$1`, kind)
			if kind == "claim" {
				r.expect(t, "its runs", map[bool]string{true: "0 ", false: "7 x"}[fresh["claim "+state]], `SELECT runs||' '||error FROM effects WHERE kind='claim'`)
			} else {
				r.expect(t, "push behind the other", map[bool]string{true: "true", false: "false"}[state == "dropped"], `SELECT ((SELECT id FROM effects WHERE kind='push')>(SELECT id FROM effects WHERE kind='close_pr'))::text`)
			}
		}
	}
	r.sql(t, `UPDATE effects SET state='done' WHERE kind<>'open_pr'`)
	r.sql(t, `UPDATE effects SET state='wanted' WHERE kind='open_pr'`)
	want("push")
	r.expect(t, "one write left", "publishing", `SELECT state FROM jobs`)
}
