package control

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// landingRig has s/b about to land and s/a ready behind it, though s/a became ready first.
func landingRig(t *testing.T) (*rig, *Controller) {
	r, c := trainRig(t)
	main := r.head(t)
	r.ready(t, c, "s/b", main, "b", "b\n")
	r.train(t, c)
	r.verdict(t, "s/b", "pass")
	r.train(t, c)
	r.expect(t, "s/b", "landing", `SELECT state FROM jobs WHERE key='s/b'`)
	r.ready(t, c, "s/a", main, "a", "a\n")
	r.sql(t, `UPDATE jobs SET ready_at='2020-01-01' WHERE key='s/a'`)
	return r, c
}

// What is about to land is the ground for all others, whoever was ready first. Otherwise they would be checked on a main that will not be.
func TestCandidatesStandOnTheOneThatLands(t *testing.T) {
	r, c := landingRig(t)
	r.train(t, c)
	if l := r.line(t); l != "s/b on main pass, s/a on s/b" {
		t.Error(l)
	}
}

// Leave to land is asked for before each try, not only before the first.
func TestLeaveToLandIsAskedEachTime(t *testing.T) {
	r, c := landingRig(t)
	ctx := context.Background()
	e := r.wanted(t, 1, "land")
	for _, e.runs = range []int{0, 1, 7} {
		set(t, c, "auto", 10, 100000)
		ok(t, c.admit(ctx, e))
		set(t, c, "approve", 10, 100000)
		if err := c.admit(ctx, e); !errors.Is(err, errNoLeave) {
			t.Errorf("try %d: %v", e.runs+1, err)
		}
	}
}

// A commit has landed when main contains it, also when others have landed since.
func TestLandedBelowTheTipOfMain(t *testing.T) {
	r, c := landingRig(t)
	ctx := context.Background()
	e := r.wanted(t, 1, "land")
	_, err := c.write(ctx, e)
	ok(t, err)
	r.push(t, "more", "", map[string]string{"z": "z\n"})
	if done, _, err := c.look(ctx, &e); err != nil || !done {
		t.Errorf("landed: %v, %v", done, err)
	}
}

// A review or a check counts for the commit it names, and one that names none counts for nothing.
func TestResultNamesItsCommit(t *testing.T) {
	r, c := trainRig(t)
	head := r.ready(t, c, "s/b", r.head(t), "b", "b\n")
	for _, subject := range []string{"", "0123", head[:12], strings.Repeat("a", 40), head} {
		r.sql(t, `UPDATE jobs SET state='reviewing'`)
		id := r.attempt(t, "s/b", "review", head)
		sum := strings.Repeat("a", 64)
		b, _ := json.Marshal(api.Result{Outcome: "ok", Subject: subject, Rows: []api.RowResult{{ID: "review", Pass: true, OutputSHA: sum}, {ID: "security", Pass: true, OutputSHA: sum}}})
		_ = c.Accept(context.Background(), id, b)
		if s := r.text(t, `SELECT state FROM jobs`); (s == "ready") != (subject == head) {
			t.Errorf("a review of %q for one of %s: %s", subject, head, s)
		}
		r.sql(t, `UPDATE attempts SET live=false, outcome='lost' WHERE live`)
	}
}

// The owner approves one commit, named in full.
func TestApprovalNamesTheWholeCommit(t *testing.T) {
	r, c := trainRig(t)
	head := r.ready(t, c, "s/b", r.head(t), "b", "b\n")
	for _, h := range []string{"", head[:1], head[:7], head[:39], head + "0", strings.ToUpper(head)} {
		if err := c.Approve(context.Background(), "kim", 1, h); !errors.Is(err, ErrNo) {
			t.Errorf("%q: %v", h, err)
		}
	}
	r.expect(t, "approved", "", `SELECT approved_sha FROM jobs`)
	ok(t, c.Approve(context.Background(), "kim", 1, head))
}

// Our own claim is taken as it is while it is young, and renewed when it is not. Whoever else holds it, another fleet too, keeps it.
func TestWhoseClaimAndHowOld(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	ok(t, c.claims(ctx))
	e := r.wanted(t, 1, "claim")
	own := claimOwner(e.uid)
	for _, k := range []struct {
		owner string
		age   time.Duration
		done  bool
		err   error
	}{
		{own, time.Minute, true, nil}, {own, 54 * time.Minute, true, nil}, {own, 56 * time.Minute, false, nil}, {own, 62 * time.Minute, false, nil},
		{"fleet-other", time.Minute, false, errClaimed}, {own + "0", time.Minute, false, errClaimed}, {own[:20], time.Minute, false, errClaimed}, {"fleet-other", 9 * time.Hour, false, errClaimed},
	} {
		r.hold(t, c, "r--s--0", k.owner, time.Now().Add(-k.age))
		if done, _, err := c.look(ctx, &e); done != k.done || !errors.Is(err, k.err) || k.err == nil && err != nil {
			t.Errorf("%s, %s old: %v %v", k.owner, k.age, done, err)
		}
	}
}

// Only a build needs its claim. Reviews and checks of what was built go on, however old it is.
func TestAnOldClaimEndsOnlyBuilds(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "build", "review", "check")
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'build' THEN 'building' WHEN 'review' THEN 'reviewing' ELSE 'ready' END, claimed=true, claim_at=now()-interval '3 hours'`)
	for _, k := range []string{"build", "review", "check"} {
		r.attempt(t, k, k, "h")
	}
	ok(t, c.claims(context.Background()))
	r.expect(t, "live", "check,review", `SELECT string_agg(kind,',' ORDER BY kind) FROM attempts WHERE live`)
}

// A landing is wanted only for the candidate that passed: of this job, this commit, on this head. A controller that slept may ask for another.
func TestOnlyThePassedCandidateMayLand(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='head', forge_sha='head', forge_ok=true`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES (1,'good','p','head','pass'), (1,'open','p','head',''), (1,'bad','p','head','fail'),
		(1,'past','p','head','stale'), (1,'before','p','old','pass'), (2,'other','p','head','pass')`)
	for _, sha := range []string{"open", "bad", "past", "before", "other", "none", ""} {
		if err := c.wantLand(context.Background(), trainJob{id: 1, head: "head", cand: sha, candParent: "p"}); err == nil {
			t.Errorf("%q may land", sha)
		}
	}
	for _, q := range []string{`forge_ok=false`, `forge_ok=true, forge_sha='old'`} {
		r.sql(t, `UPDATE jobs SET `+q)
		if err := c.wantLand(context.Background(), trainJob{id: 1, head: "head", cand: "good", candParent: "p"}); err == nil {
			t.Errorf("may land with %s", q)
		}
	}
	r.sql(t, `UPDATE jobs SET forge_ok=true, forge_sha='head'`)
	r.expect(t, "asked for", "0 ready", `SELECT (SELECT count(*) FROM effects)||' '||state FROM jobs WHERE id=1`)
	// The forge refused it once, and the owner released the job: it is asked for again, and not after some old wait.
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,state,not_before,done_at) VALUES ('land:good',1,'land','{}','dropped',now()+interval '1 day',now())`)
	ok(t, c.wantLand(context.Background(), trainJob{id: 1, head: "head", cand: "good", candParent: "p"}))
	r.expect(t, "asked for again", "wanted true landing", `SELECT e.state||' '||(e.not_before<=now())||' '||j.state FROM effects e JOIN jobs j ON j.id=e.job_id`)
}

// What has landed is recorded as done, whatever else was still wanted for the job is dropped, and its worker ends.
func TestWhatALandingLeaves(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET state='landing'`)
	for _, k := range []string{"a", "b"} {
		r.attempt(t, k, "check", "h")
	}
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('land:x',1,'land','{}'), ('push:1',1,'push','{}'), ('land:y',2,'land','{}')`)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head','s',''), (2,'head','s','')`)
	ok(t, c.finishLanding(context.Background(), 1, "x"))
	r.expect(t, "writes", "land:x done true, land:y wanted false, push:1 dropped true", `SELECT string_agg(key||' '||state||' '||(done_at IS NOT NULL),', ' ORDER BY key) FROM effects`)
	r.expect(t, "jobs", "a done x, b landing ", `SELECT string_agg(key||' '||state||' '||landed_sha,', ' ORDER BY key) FROM jobs`)
	r.expect(t, "ended without a time", "0", `SELECT ((SELECT count(*) FROM attempts WHERE NOT live AND ended_at IS NULL)+(SELECT count(*) FROM jobs WHERE state='done' AND done_at IS NULL))::text`)
	r.expect(t, "left of the other job", "2 2", `SELECT (SELECT string_agg(job_id::text,' ') FROM attempts WHERE live)||' '||(SELECT string_agg(job_id::text,' ') FROM bundles)`)
}

// A candidate that cannot be made again after a restart is not landed, though it passed: a new one is made and checked.
func TestLostCandidateIsReplaced(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	head := r.ready(t, c, "a", main, "a", "a\n")
	lost := strings.Repeat("a", 40)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES (1,$1,$2,$3,'pass')`, lost, main, head)
	r.train(t, c)
	r.expect(t, "after it", "ready 0 true", `SELECT state||' '||(SELECT count(*) FROM effects)||' '||(SELECT verdict='' AND sha<>$1 FROM candidates WHERE verdict<>'stale' ORDER BY id DESC LIMIT 1) FROM jobs`, lost)
}

// A job has landed when main contains one of its candidates, however it came there. Its row for main itself, on which work that was there
// already is checked, says nothing, and a candidate that this disk does not have has not landed.
func TestLandedAnyCandidateOfTheJob(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	old := r.head(t)
	r.queue(t, c, "a", "b")
	r.push(t, "more", "", map[string]string{"z": "z\n"})
	main, err := c.Main(ctx)
	ok(t, err)
	aside := r.change(t, c, main, map[string]string{"y": "y"})
	add := func(job int, sha, head string) {
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES ($1,$2,'p',$3,'stale')`, job, sha, head)
	}
	add(1, main, main)
	add(1, aside, "h")
	add(1, strings.Repeat("a", 40), "h")
	add(2, old, "h")
	add(2, strings.Repeat("b", 40), "h")
	for id, want := range map[int64]string{1: "", 2: old} {
		if got, err := c.landedAs(ctx, trainJob{id: id, uid: "u"}, main); err != nil || got != want {
			t.Errorf("job %d landed as %q, want %q (%v)", id, got, want, err)
		}
	}
}

// A candidate that failed on top of others is no ground for the next one, and a job whose candidate cannot be made is told of and holds up
// nobody.
func TestOneJobsTroubleStopsNoOther(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	for _, k := range []string{"a", "b", "c"} {
		r.ready(t, c, k, main, k, k)
	}
	r.train(t, c)
	r.expect(t, "the line", "a on main, b on a, c on b", `SELECT $1::text`, r.line(t))
	r.verdict(t, "b", "fail")
	r.train(t, c)
	r.expect(t, "after b failed", "a on main, b on a fail, c on a", `SELECT $1::text`, r.line(t))

	r.sql(t, `UPDATE candidates SET verdict='stale'`)
	r.sql(t, `UPDATE jobs SET head_sha=$1 WHERE key='a'`, strings.Repeat("a", 40))
	if err := c.train(context.Background()); err == nil {
		t.Error("nobody hears of the job whose work is gone")
	}
	r.expect(t, "without a", "b on main, c on b", `SELECT $1::text`, r.line(t))
}

// An answer to a write that was settled meanwhile changes nothing about it.
func TestSettledWritesStaySettled(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='cancelled'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1',1,'push','{"sha":"x"}'), ('land:1',1,'land','{"sha":"x"}'), ('approve:1',1,'approve_pr','{"sha":"x"}')`)
	push, land, approve := r.wanted(t, 1, "push"), r.wanted(t, 1, "land"), r.wanted(t, 1, "approve_pr")
	r.sql(t, `UPDATE effects SET state='dropped', done_at='2026-01-01', error='cancelled', not_before='2026-01-01'`)
	const rows = `SELECT string_agg(to_jsonb(effects)::text,' ' ORDER BY id) FROM effects`
	was, trouble := r.text(t, rows), errors.New("trouble")
	for what, f := range map[string]func() error{
		"done push": func() error { return c.finish(ctx, push, nil) }, "done approval": func() error { return c.finish(ctx, approve, nil) },
		"refused push": func() error { return c.refused(ctx, push, trouble) }, "refused approval": func() error { return c.refused(ctx, approve, trouble) },
		"moved main": func() error { return c.moved(ctx, land, trouble) }, "failed push": func() error { return c.later(ctx, push, time.Hour, trouble) },
	} {
		ok(t, f())
		r.expect(t, what, was, rows)
	}
}

// A branch that is on the forge already is not pushed again.
func TestPushedAlready(t *testing.T) {
	r, c := trainRig(t)
	main, err := c.Main(context.Background())
	ok(t, err)
	e := effect{kind: "push", key: "a", uid: "0123456789abcdef", want: want{SHA: main}}
	for _, done := range []bool{false, true} {
		if got, _, err := c.look(context.Background(), &e); got != done || err != nil {
			t.Errorf("%v, want %v (%v)", got, done, err)
		}
		git(t, r.forge.dir, "update-ref", "refs/heads/"+e.branch(), e.want.SHA)
	}
}

// A candidate that was given up does not come back, also when main is still what it was: a new one is made and checked.
func TestGivenUpCandidateIsReplaced(t *testing.T) {
	r, c := trainRig(t)
	r.ready(t, c, "a", r.head(t), "a", "a")
	r.train(t, c)
	r.sql(t, `UPDATE candidates SET verdict='stale'`)
	time.Sleep(1100 * time.Millisecond) // a candidate is known by its second
	r.train(t, c)
	r.expect(t, "candidates", "stale,", `SELECT string_agg(verdict,',' ORDER BY id) FROM candidates`)
}

// The leave to land is this job's own: that another one is approved, or needs no approval, says nothing.
func TestLeaveToLandIsOfThisJob(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "free", "approved", "human", "human too", "said", "not said")
	r.sql(t, `UPDATE jobs SET state='landing', head_sha='h', gate=CASE WHEN key LIKE 'human%' OR key='approved' THEN 'human' ELSE 'model' END, approved_sha=CASE key WHEN 'approved' THEN 'h' ELSE '' END`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'land:'||id, id, 'land', '{}' FROM jobs`)
	// The reviewer's approval of the commit: posted for one, still on its way for the other.
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,state) SELECT 'approve_pr:'||id, id, 'approve_pr', '{"sha":"h"}', CASE key WHEN 'said' THEN 'done' ELSE 'wanted' END FROM jobs WHERE key LIKE '%said'`)
	for id, may := range map[int64]bool{1: true, 2: true, 3: false, 4: false, 5: true, 6: false} {
		if err := c.admit(context.Background(), r.wanted(t, id, "land")); may != (err == nil) || !may && !errors.Is(err, errNoLeave) {
			t.Errorf("job %d: %v", id, err)
		}
	}
}
