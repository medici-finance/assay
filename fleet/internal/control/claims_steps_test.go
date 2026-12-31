package control

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

func claimRig(t *testing.T) (*rig, *Controller) {
	r := newRig(t)
	r.claim = "r"
	c := r.still(t)
	set(t, c, "auto", 10, 100000)
	return r, c
}

// A job that ended gives back its own claim, and leaves one that somebody else holds by now, whatever its text says.
func TestOnlyTheOwnClaimIsGivenBack(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0", "s/1", "s/2")
	uid := func(key string) string { return r.text(t, `SELECT uid FROM jobs WHERE key=$1`, key) }
	r.hold(t, c, "r--s--0", claimOwner(uid("s/0")), time.Now())
	r.hold(t, c, "r--s--1", "desk-7 note=owner=x owner="+claimOwner(uid("s/1")), time.Now())
	git(t, r.forge.dir, "update-ref", "refs/dispatch/r--s--2", r.head(t)) // no claim that this side can read
	r.sql(t, `UPDATE jobs SET state='cancelled', claimed=true, claim_at=now()`)
	ok(t, c.claims(ctx))
	r.act(t, c)
	if got := git(t, r.forge.dir, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/dispatch"); got != "r--s--1\nr--s--2" {
		t.Errorf("claims left: %q", got)
	}
	if n := r.count(t, `SELECT count(*) FROM writes`); n != 1 {
		t.Errorf("%d writes, want 1", n)
	}
	r.expect(t, "still claimed", "", `SELECT coalesce(string_agg(key,','),'') FROM jobs WHERE claimed OR claim_at IS NOT NULL`)
	ok(t, c.claims(ctx))
	if n := r.count(t, `SELECT count(*) FROM effects WHERE state='wanted'`); n != 0 {
		t.Error("asked again for claims that are settled")
	}
}

// Between the look and the write somebody else takes the brief: neither a renewal nor a release may touch the new claim.
func TestClaimThatChangedHandsIsNotTouched(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	uid := r.text(t, `SELECT uid FROM jobs`)
	r.hold(t, c, "r--s--0", claimOwner(uid), time.Now().Add(-70*time.Minute))
	for _, kind := range []string{"claim", "unclaim"} {
		e := effect{job: 1, kind: kind, uid: uid, key: "s/0"}
		if found, _, err := c.look(ctx, &e); found || err != nil {
			t.Fatal(kind, found, err)
		}
		theirs := r.hold(t, c, "r--s--0", "desk-7", time.Now())
		if _, err := c.write(ctx, e); !errors.Is(err, forge.ErrMoved) {
			t.Errorf("%s: %v", kind, err)
		}
		if got := git(t, r.forge.dir, "rev-parse", "refs/dispatch/r--s--0"); got != theirs {
			t.Errorf("%s replaced someone else's claim", kind)
		}
		r.hold(t, c, "r--s--0", claimOwner(uid), time.Now().Add(-70*time.Minute))
	}
}

func TestClaimFieldStopsAtTheNote(t *testing.T) {
	const text = "dispatch-claim r--s--0 owner=desk-7 state=dispatched note=for branch=main"
	for key, want := range map[string]string{"owner": "desk-7", "state": "dispatched", "branch": "?", "note": "for"} {
		if got := claimField(text, key); got != want {
			t.Errorf("%s is %q, want %q", key, got, want)
		}
	}
}

// A claim that was just written holds from now on: when it is to be renewed, and when the work must end, is counted from there.
func TestAClaimCountsFromItsWriting(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "s/0")
	ok(t, c.claims(context.Background()))
	r.act(t, c)
	r.expect(t, "since", "true", `SELECT coalesce(claim_at BETWEEN now()-interval '2 minutes' AND now(),false)::text FROM jobs`)
}

// What the owner reads when somebody else holds the brief: who, since when, where the work is, and the command that ends the claim.
func TestWordsAboutAForeignClaim(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "s/0")
	r.hold(t, c, "r--s--0", "desk-7", time.Date(2026, 3, 4, 23, 6, 7, 0, time.UTC))
	ok(t, c.claims(context.Background()))
	r.act(t, c)
	r.expect(t, "the job says", "desk-7 holds refs/dispatch/r--s--0 since 2026-03-04 23:06 UTC (state dispatched, branch feat/x). This job waits until that claim is gone. "+
		"If that work has ended, run: deskclaim-ref release r--s--0 --repo o/r --owner desk-7", `SELECT reason FROM jobs`)
}

// A claim keeps everyone else from the brief, so there are never more than workers for them, for the jobs that would start first.
func TestClaimsOnlyWhatCouldStartNow(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0", "s/1", "s/2", "s/3<s/2", "s/4", "s/5", "s/6")
	r.sql(t, `UPDATE jobs SET priority=5 WHERE key='s/1'; UPDATE jobs SET priority=9 WHERE key IN ('s/3','s/4'); UPDATE jobs SET claim_after=now()+interval '4 minutes' WHERE key='s/4';
		UPDATE jobs SET state='reviewing' WHERE key='s/6'`)
	set(t, c, "auto", 1, 100000)
	claimed := func(what, want string) {
		t.Helper()
		ok(t, c.claims(ctx))
		r.expect(t, what, want, `SELECT coalesce(string_agg(key,',' ORDER BY key),'') FROM jobs WHERE claimed`)
	}
	claimed("first by priority", "s/1")
	set(t, c, "auto", 2, 100000)
	claimed("then by the line that waits, beside a claim on its way", "s/1,s/2")
	claimed("claims on the way count", "s/1,s/2")
	r.sql(t, `UPDATE effects SET state='done'; UPDATE jobs SET claim_at=now() WHERE claimed`)
	claimed("claims that are held count", "s/1,s/2")
	r.attempt(t, "s/6", "review", "x")
	set(t, c, "auto", 3, 100000)
	claimed("workers that run count", "s/1,s/2")
	set(t, c, "auto", 4, 100000)
	claimed("one more worker", "s/0,s/1,s/2")
	r.sql(t, `UPDATE jobs SET claim_after=now() WHERE key='s/4'`)
	set(t, c, "auto", 5, 100000)
	claimed("the pause is over", "s/0,s/1,s/2,s/4")
}

// A build that runs loses its work with its claim, so its renewal comes before any claim for new work, and needs no free place.
func TestRunningBuildsRenewFirst(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "s/new", "s/a", "s/b", "s/longer<s/new")
	r.sql(t, `UPDATE jobs SET priority=9 WHERE key='s/new'; UPDATE jobs SET state='building', claimed=true, claim_at=now()-interval '61 minutes' WHERE key IN ('s/a','s/b')`)
	r.attempt(t, "s/a", "build", "x")
	r.attempt(t, "s/b", "build", "x")
	set(t, c, "auto", 1, 100000) // the owner has lowered it since
	ok(t, c.claims(context.Background()))
	r.expect(t, "asked for", "s/a,s/b", `SELECT coalesce(string_agg(j.key,',' ORDER BY j.key),'') FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.kind='claim' AND e.state='wanted'`)
}

// A claim that is found on the forge is as old as its own date says, not as the moment it was found: the old tool counts from that date.
func TestFoundClaimKeepsItsAge(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "s/0")
	r.hold(t, c, "r--s--0", claimOwner(r.text(t, `SELECT uid FROM jobs`)), time.Now().Add(-30*time.Minute))
	ok(t, c.claims(context.Background()))
	r.act(t, c)
	r.expect(t, "claimed, and since when", "true true", `SELECT claimed||' '||coalesce(claim_at BETWEEN now()-interval '40 minutes' AND now()-interval '30 minutes',false) FROM jobs`)
}

// Without the shared claim nothing is written for it, also when a job is published.
func TestNoSharedClaimNoWrites(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	set(t, c, "auto", 10, 100000)
	r.queue(t, c, "s/0")
	ok(t, c.claims(context.Background()))
	ok(t, r.tx(t, func(ctx context.Context, tx pgx.Tx) error { return c.claimToPublish(ctx, tx, 1) }))
	if n := r.count(t, `SELECT count(*) FROM effects`); n != 0 {
		t.Errorf("%d effects", n)
	}
}

// The age of a claim decides: renewed after an hour, no start and no push on one that the old tool could soon take over.
func TestAgeOfAClaim(t *testing.T) {
	r, c := claimRig(t)
	r.idle()
	ctx := context.Background()
	for _, min := range []int{30, 61, 89, 91} {
		for _, state := range []string{"building", "held", "queued"} {
			key := fmt.Sprintf("%.1s%d", state, min)
			r.queue(t, c, key)
			r.sql(t, `UPDATE jobs SET state=$2, claimed=true, claim_at=now()-$3::int*interval '1 minute' WHERE key=$1`, key, state, min)
		}
	}
	r.queue(t, c, "never")
	r.sql(t, `UPDATE jobs SET claim_after=now()+interval '1 minute' WHERE key='never'`)
	const claims = `SELECT coalesce(string_agg(j.key,',' ORDER BY j.key),'') FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.kind='claim' AND e.state='wanted'`
	ok(t, c.claims(ctx))
	r.expect(t, "renewed", "b61,b89,b91,q61,q89,q91", claims)
	r.sql(t, `DELETE FROM effects`)
	for _, min := range []int{30, 61, 89, 91} {
		job := int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, fmt.Sprint("h", min)))
		ok(t, r.tx(t, func(ctx context.Context, tx pgx.Tx) error { return c.claimToPublish(ctx, tx, job) }))
	}
	r.expect(t, "asked for again before a push", "h91", claims)
	ok(t, c.dispatch(ctx))
	r.expect(t, "started", "q30,q61,q89", `SELECT string_agg(j.key,',' ORDER BY j.key) FROM attempts a JOIN jobs j ON j.id=a.job_id`)
}

// Jobs that ended give their claim back and want no new one; work that may go on keeps it.
func TestWhichJobsGiveBackTheirClaim(t *testing.T) {
	r, c := claimRig(t)
	for _, s := range []string{"done", "cancelled", "failed", "held", "ready", "publishing", "reviewing", "landing"} {
		r.queue(t, c, s)
		r.sql(t, `UPDATE jobs SET state=$1, landed_sha='x', claimed=true, claim_at=now() WHERE key=$1`, s)
	}
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'claim:'||id, id, 'claim', '{}' FROM jobs`)
	ok(t, c.claims(context.Background()))
	r.expect(t, "given back", "cancelled,done,failed", `SELECT string_agg(j.key,',' ORDER BY j.key) FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.kind='unclaim' AND e.state='wanted'`)
	r.expect(t, "claims no longer wanted", "cancelled,done,failed", `SELECT string_agg(j.key,',' ORDER BY j.key) FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.kind='claim' AND e.state='dropped'`)
}

// The answer to a claim comes when nobody waits for it any more: the job notes that the forge may hold it, and nothing else.
func TestLateAnswerToAClaim(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,state) VALUES ('claim:1',1,'claim','{}','dropped'); UPDATE jobs SET state='cancelled'`)
	e := effect{id: int64(r.count(t, `SELECT id FROM effects`)), job: 1, kind: "claim", key: "s/0"}
	ok(t, c.finishClaim(ctx, e, map[string]any{"at": time.Now().Unix()}))
	r.expect(t, "after a late claim", "true true", `SELECT claimed||' '||(claim_at IS NULL) FROM jobs`)
	ok(t, c.noClaim(ctx, e, errClaimed)) // nor does a late refusal
	r.expect(t, "after a late refusal", "cancelled true ", `SELECT state||' '||claimed||' '||reason FROM jobs`)
}

// A claim that was wanted before a push does not end the publishing of a job; the last write does.
func TestClaimBeforeAPushIsNotTheWholePublishing(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "s/0")
	r.sql(t, `UPDATE jobs SET state='publishing'; INSERT INTO effects (key,job_id,kind,payload) VALUES ('claim:1',1,'claim','{}'), ('push:1',1,'push','{}')`)
	at := map[string]any{"at": time.Now().Unix()}
	ok(t, c.finishClaim(context.Background(), r.wanted(t, 1, "claim"), at))
	r.expect(t, "with a push to come", "publishing", `SELECT state FROM jobs`)
	r.sql(t, `UPDATE effects SET state=CASE kind WHEN 'claim' THEN 'wanted' ELSE 'done' END`)
	ok(t, c.finishClaim(context.Background(), r.wanted(t, 1, "claim"), at))
	r.expect(t, "with nothing to come", "reviewing", `SELECT state FROM jobs`)
}

// What happens to a job without its claim depends on where it is, and on who said no.
func TestJobWithoutItsClaim(t *testing.T) {
	r, c := claimRig(t)
	refused := fmt.Errorf("%w: protected", forge.ErrRefused)
	theirs := fmt.Errorf("%w: desk-7 holds it", errClaimed)
	for i, tc := range []struct {
		state string
		why   error
		want  string // state, claim kept, attempt live, push still wanted
	}{
		{"queued", theirs, "queued false false true"},
		{"queued", refused, "queued true false true"},
		{"building", theirs, "queued false false true"},
		{"building", refused, "building true true true"}, // the claim is good until it is too old
		{"publishing", theirs, "held false false false"},
		{"publishing", refused, "held true false false"},
		{"held", theirs, "held false false true"},
	} {
		key, job := fmt.Sprint("s/", i), int64(i+1)
		r.queue(t, c, key)
		r.sql(t, `UPDATE jobs SET state=$2, claimed=true, claim_at=now() WHERE id=$1`, job, tc.state)
		if tc.state == "building" {
			r.attempt(t, key, "build", "x")
		}
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('claim:'||$1::bigint,$1,'claim','{}'), ('push:'||$1::bigint,$1,'push','{}')`, job)
		ok(t, c.noClaim(context.Background(), r.wanted(t, job, "claim"), tc.why))
		r.expect(t, fmt.Sprint(tc.state, " ", tc.why), tc.want, `SELECT state||' '||CASE WHEN claimed=(claim_at IS NOT NULL) THEN claimed::text ELSE 'torn' END||' '||EXISTS (SELECT 1 FROM attempts WHERE job_id=j.id AND live)||' '||
			EXISTS (SELECT 1 FROM effects WHERE job_id=j.id AND kind='push' AND state='wanted') FROM jobs j WHERE id=$1`, job)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE claim_after BETWEEN now()+interval '4 minutes' AND now()+interval '6 minutes'`); n != 7 {
		t.Errorf("%d of 7 jobs look again in five minutes", n)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE tries+losses>0`); n != 0 {
		t.Error("a missing claim counted against the job")
	}
	r.queue(t, c, "s/9")
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='x', claimed=true WHERE key='s/9'; INSERT INTO effects (key,job_id,kind,payload) SELECT 'unclaim:9', id, 'unclaim', '{}' FROM jobs WHERE key='s/9'`)
	job := int64(r.count(t, `SELECT id FROM jobs WHERE key='s/9'`))
	ok(t, c.noClaim(context.Background(), r.wanted(t, job, "unclaim"), refused))
	r.expect(t, "a refused release", "done false", `SELECT state||' '||claimed FROM jobs WHERE id=$1`, job)
	if s := r.text(t, `SELECT detail FROM events WHERE kind='claim-left'`); !strings.Contains(s, "refs/dispatch/r--s--9") {
		t.Errorf("the claim that was left is not named: %q", s)
	}
}

// Claims are asked for where a build could start: what the job needs has landed in its own repository. A write of another kind that is still
// wanted does not keep a claim from being renewed.
func TestWhoAsksForAClaim(t *testing.T) {
	r, c := claimRig(t)
	set(t, c, "auto", 20, 100000)
	r.queue(t, c, "landed", "open", "other", "a<landed", "b<open", "d<landed,open", "e<nowhere", "f<other", "old")
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='x' WHERE key IN ('landed','other')`)
	r.sql(t, `UPDATE jobs SET repo='another/one' WHERE key='other'`)
	r.sql(t, `UPDATE jobs SET state='building', claimed=true, claim_at=now()-interval '80 minutes' WHERE key='old'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'approve:x', id, 'approve_pr', '{}' FROM jobs WHERE key='old'`)
	ok(t, c.claims(context.Background()))
	r.expect(t, "asked for", "a old open", `SELECT string_agg(j.key,' ' ORDER BY j.key) FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.kind='claim' AND e.state='wanted'`)
}

// A job that ended asks once to give its claim back, also when an earlier job of its had done so before. Its other writes go on: the pull
// request of a cancelled job is still to be closed.
func TestAnEndedJobGivesBackOnce(t *testing.T) {
	r, c := claimRig(t)
	r.queue(t, c, "again", "asked")
	r.sql(t, `UPDATE jobs SET state='cancelled', claimed=true, claim_at=now()`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,state,runs,error,not_before,done_at) VALUES
		('unclaim:1',1,'unclaim','{}','done',9,'x','2030-01-01',now()), ('claim:1',1,'claim','{}','wanted',0,'',now(),NULL), ('close:1',1,'close_pr','{}','wanted',0,'',now(),NULL), ('approve:1',1,'approve_pr','{}','done',1,'','2020-01-01','2020-01-01'),
		('unclaim:2',2,'unclaim','{}','wanted',3,'busy','2030-01-01',NULL)`)
	ok(t, c.claims(context.Background()))
	r.expect(t, "writes", "approve:1 done 1 true, claim:1 dropped 0 true, close:1 wanted 0 false, unclaim:1 wanted 0 false, unclaim:2 wanted 3busy false",
		`SELECT string_agg(concat_ws(' ',key,state,runs||error,(done_at IS NOT NULL)::text),', ' ORDER BY key) FROM effects`)
	r.expect(t, "at once", "true false", `SELECT string_agg((not_before<=now())::text,' ' ORDER BY key) FROM effects WHERE kind='unclaim'`)
}

// Nothing is published without a claim that was confirmed lately. A claim that is not there needs no giving back, and none is made for it.
func TestNothingIsPublishedWithoutAClaim(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "never", "old", "young")
	r.sql(t, `UPDATE jobs SET state='held', head_sha='h', claimed=(key<>'never'), claim_at=CASE key WHEN 'old' THEN now()-interval '3 hours' WHEN 'young' THEN now() END`)
	for id := range int64(3) {
		ok(t, c.Release(ctx, "kim", id+1))
	}
	r.expect(t, "confirmed first", "never old", `SELECT string_agg(j.key,' ' ORDER BY j.id) FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.kind='claim' AND e.state='wanted' AND j.claimed AND e.id<(SELECT min(id) FROM effects p WHERE p.job_id=j.id AND p.kind='push')`)
	if done, _, err := c.look(ctx, &effect{kind: "unclaim", key: "never", uid: "0123456789abcdef", job: 1}); !done || err != nil {
		t.Errorf("a claim that is not there: %v %v", done, err)
	}
}

// What an answer about a claim leaves behind. The same answer again is not told again.
func TestWhatAClaimLeaves(t *testing.T) {
	r, c := claimRig(t)
	ctx := context.Background()
	r.queue(t, c, "a", "b")
	want := func(kind string) effect {
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ($1||':1',1,$1,'{}') ON CONFLICT (key) DO UPDATE SET state='wanted', done_at=NULL`, kind)
		return r.wanted(t, 1, kind)
	}
	const row = `SELECT concat_ws(' ',claimed,claim_at IS NOT NULL,claim_after>now(),reason,(SELECT string_agg(kind,',' ORDER BY id) FROM events WHERE job_id=1 AND kind LIKE 'claim%')) FROM jobs WHERE id=1`
	for range 2 {
		ok(t, c.noClaim(ctx, want("claim"), errClaimed))
	}
	r.expect(t, "someone else has it", "f f t claimed elsewhere claim-waits", row)
	for _, what := range []string{"got it", "renewed it"} {
		ok(t, c.finishClaim(ctx, want("claim"), map[string]any{"at": 1700000000}))
		r.expect(t, what, "t t  claim-waits,claimed", row)
	}
	ok(t, c.finishClaim(ctx, want("unclaim"), nil))
	r.expect(t, "gave it back", "f f  claim-waits,claimed,claim-released", row)
	late := want("unclaim")
	r.sql(t, `UPDATE effects SET state='dropped', done_at=now() WHERE id=$1`, late.id)
	ok(t, c.finishClaim(ctx, late, nil))
	r.expect(t, "a late answer", "f f  claim-waits,claimed,claim-released", row)
	late = want("claim")
	r.sql(t, `UPDATE effects SET state='dropped', done_at=now() WHERE id=$1`, late.id)
	ok(t, c.finishClaim(ctx, late, map[string]any{"at": 1700000000}))
	r.expect(t, "a claim that came too late is to be given back, and only that", "true false", `SELECT string_agg(claimed::text,' ' ORDER BY id) FROM jobs`)
}

// Nobody else can work on a brief while it is claimed, so none is claimed that still waits for another: only one that is done ends the wait.
func TestAWaitingBriefIsNotClaimed(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	c := r.still(t)
	set(t, c, "auto", 10, 1000)
	r.queue(t, c, "s/1", "s/2<s/1")
	for _, state := range []string{"queued", "building", "publishing", "reviewing", "ready", "landing", "held", "cancelled", "failed", "done"} {
		r.sql(t, `DELETE FROM effects`)
		r.sql(t, `UPDATE jobs SET claimed=false, claim_at=NULL, state=CASE key WHEN 's/1' THEN $1 ELSE state END, landed_sha=CASE $1 WHEN 'done' THEN 'x' ELSE '' END`, state)
		ok(t, c.claims(context.Background()))
		r.expect(t, "the second when the first is "+state, map[bool]string{true: "1", false: "0"}[state == "done"], `SELECT count(*)::text FROM effects e JOIN jobs j ON j.id=e.job_id WHERE j.key='s/2'`)
	}
}
