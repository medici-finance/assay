package control

import (
	"context"
	"testing"
)

// Work that is on main already is done when its checks passed there and it may land: by the owner's word for this commit, or by the mode. Only
// the newest check counts.
func TestWhenWorkOnMainIsDone(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "model", "human", "approved", "approved before", "failed before", "being checked", "held")
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'held' THEN 'held' ELSE 'ready' END, built=true, head_sha='m', base_sha='m', gate=CASE key WHEN 'model' THEN 'model' ELSE 'human' END,
		approved_sha=CASE key WHEN 'approved' THEN 'm' WHEN 'held' THEN 'm' WHEN 'approved before' THEN 'l' WHEN 'failed before' THEN 'm' WHEN 'being checked' THEN 'm' ELSE '' END`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) SELECT id,'l','l','l',CASE key WHEN 'failed before' THEN 'fail' ELSE 'pass' END FROM jobs`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) SELECT id,'m','m','m',CASE key WHEN 'being checked' THEN '' ELSE 'pass' END FROM jobs`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) SELECT id,'n','n','n','stale' FROM jobs`)
	const done = `SELECT coalesce(string_agg(key||' '||landed_sha,', ' ORDER BY key),'') FROM jobs WHERE state='done'`
	set(t, c, "approve", 10, 1000)
	ok(t, c.built(context.Background()))
	r.expect(t, "when the owner approves each", "approved m, failed before m", done)
	set(t, c, "auto", 10, 1000)
	ok(t, c.built(context.Background()))
	r.expect(t, "when the model may", "approved m, failed before m, model m", done)
	r.expect(t, "the others", "approved before ready, being checked ready, held held, human ready", `SELECT string_agg(key||' '||state,', ' ORDER BY key) FROM jobs WHERE state<>'done'`)
}

// Work on main that was not checked yet is checked on today's main. Nobody else's commit changes by that.
func TestWorkOnMainIsCheckedOnTodaysMain(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "new", "other")
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h', base_sha='b', built=(key='new')`)
	ok(t, c.built(context.Background()))
	r.expect(t, "to check", "new m m m , other h b", `SELECT string_agg(concat_ws(' ',key,replace(j.head_sha,$1,'m'),replace(base_sha,$1,'m'),replace(k.sha,$1,'m'),k.verdict),', ' ORDER BY j.id) FROM jobs j LEFT JOIN candidates k ON k.job_id=j.id`, r.head(t))
}

// Work on main is built again only when one of its checks ran there and failed. When none could tell, the owner is asked. What another job,
// another commit or a review said does not count, and the builder is told what failed.
func TestWhenWorkOnMainIsRepaired(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "unknown", "broken", "no tool")
	r.sql(t, `UPDATE jobs SET state='ready', built=true, head_sha='h', approved_sha='h', approved_by='kim'`)
	for id, rows := range map[string]string{
		"unknown": `($1,$2,'m','check','1','cmd',1,false,true,'no answer'), ($1,$2,'m','check','2','cmd',127,false,false,'no such'), ($1,$2,'m','check','3','cmd',126,false,false,'may not'), ($1,$2,'m','check','4','cmd',-1,false,false,'cut off'),
			($1,$2,'l','check','8','cmd',1,false,false,'before'), ($1,$2,'m','review','review','',1,false,false,'said'), ($1,$2,'m','check','5','cmd',0,true,false,'fine')`,
		"no tool": `($1,$2,'m','check','1','cmd',127,false,false,'no such'), ($1,$2,'m','check','2','cmd',1,false,false,'bad')`,
		"broken": `($1,$2,'m','check','7','seven',1,false,false,'bad seven'), ($1,$2,'m','check','6','six',2,false,false,'bad six'), ($1,$2,'m','check','5','cmd',0,true,false,'fine'),
			($1,$2,'l','check','8','cmd',127,false,false,'before'), ($1,$2,'m','review','review','',127,false,false,'said')`,
	} {
		r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,command,exit_code,pass,unknown,output) VALUES `+rows, r.count(t, `SELECT id FROM jobs WHERE key=$1`, id), r.attempt(t, id, "check", "m"))
	}
	r.sql(t, `UPDATE control SET repairs='on'`)
	ok(t, c.repair(context.Background(), 1, "m"))
	ok(t, c.repair(context.Background(), 2, "m"))
	ok(t, c.repair(context.Background(), 3, "m"))
	const job = `SELECT concat_ws(' ',state,built::text,head_sha,approved_sha,approved_by,feedback) FROM jobs WHERE key=$1`
	r.expect(t, "nothing failed", "held true h h kim ", job, "unknown")
	r.expect(t, "one failed, another found no such program", "held true h h kim ", job, "no tool")
	r.expect(t, "two failed", "queued false    This work is on main already, but these checks fail there. Repair what is wrong; do not do the work again.\n"+
		"\ncheck 7: seven\nexit 1\nbad seven\n\ncheck 6: six\nexit 2\nbad six\n", job, "broken")
}

// Repairs that wait when they are switched off are held, with what failed. Those without a pull request owe only their checks again. Nothing
// else that waits or runs is touched, and with the switch on nothing is held.
func TestWaitingRepairsAreHeld(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "waits", "has pr", "new", "runs", "released")
	r.sql(t, `UPDATE jobs SET feedback='f', head_sha='h', pr=CASE key WHEN 'has pr' THEN 7 ELSE 0 END, state=CASE key WHEN 'runs' THEN 'building' ELSE 'queued' END`)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) SELECT id,'checkpoint','s','' FROM jobs WHERE key IN ('waits','new')`)
	r.sql(t, `INSERT INTO events (job_id,kind,from_state,to_state,actor,detail) SELECT id,'state','ready','queued','checks',d FROM jobs CROSS JOIN unnest('{its checks fail on main: repairing
old,its checks fail on main: repairing
check 1}'::text[]) d WHERE key IN ('waits','has pr','runs')`)
	r.sql(t, `INSERT INTO events (job_id,kind,from_state,to_state,actor,detail) SELECT id,'state','held','queued','kim','' FROM jobs WHERE key='released'`)
	const jobs = `SELECT string_agg(concat_ws(' ',key,state,built,pr,head_sha,feedback,(SELECT count(*) FROM bundles WHERE job_id=j.id),replace(reason,E'\n','/')),', ' ORDER BY id) FROM jobs j`
	before := "waits queued f 0 h f 1 , has pr queued f 7 h f 0 , new queued f 0 h f 1 , runs building f 0 h f 0 , released queued f 0 h f 0 "
	r.sql(t, `UPDATE control SET repairs='on'`)
	ok(t, c.built(ctx))
	r.expect(t, "switched on", before, jobs)
	r.sql(t, `UPDATE control SET repairs='off'`)
	ok(t, c.built(ctx))
	r.expect(t, "switched off", "waits held t 0   0 its checks fail on main, and repairs are switched off/check 1, "+
		"has pr held f 7 h f 0 its checks fail on main, and repairs are switched off/check 1, new queued f 0 h f 1 , runs building f 0 h f 0 , released queued f 0 h f 0 ", jobs)
}

// A release gives a job all its tries again. Checks of work on main then run anew and need a new approval.
func TestReleaseBeginsAgain(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "failed", "on main", "other")
	r.sql(t, `UPDATE jobs SET state='failed', tries=3, losses=4, bounces=5, head_sha='h', approved_sha='h', built=(key='on main')`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) SELECT id,'h','p','h','fail' FROM jobs`)
	ok(t, c.Release(context.Background(), "kim", 1))
	ok(t, c.Release(context.Background(), "kim", 2))
	r.expect(t, "jobs", "failed queued 0 0 0 h h fail, on main ready 0 0 0   stale, other failed 3 4 5 h h fail",
		`SELECT string_agg(concat_ws(' ',j.key,j.state,tries,losses,bounces,j.head_sha,approved_sha,verdict),', ' ORDER BY j.id) FROM jobs j JOIN candidates k ON k.job_id=j.id`)
}

// Saved work is the newest of the attempt that sent it, for its own job, and nothing of an attempt that is over.
func TestSavedWorkIsOfItsAttempt(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	base := r.head(t)
	sha, data := r.saved(t, c, base)
	r.queue(t, c, "over", "a", "b", "check")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1`, base)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data,at) SELECT id,'checkpoint','before','','2020-01-01' FROM jobs`)
	over := r.attempt(t, "over", "build", "")
	r.sql(t, `UPDATE attempts SET live=false, outcome='lost', ended_at=now()`)
	a, _, check := r.attempt(t, "a", "build", ""), r.attempt(t, "b", "build", ""), r.attempt(t, "check", "check", "")
	for _, id := range []int64{over, check, 9999} {
		if err := c.SaveCheckpoint(ctx, id, data); err == nil {
			t.Errorf("attempt %d saved something", id)
		}
	}
	ok(t, c.SaveCheckpoint(ctx, a, data))
	r.expect(t, "saved", "before 0, "+sha+" "+r.text(t, `SELECT length($1::bytea)::text`, data)+", before 0, before 0", `SELECT string_agg(sha||' '||length(data),', ' ORDER BY job_id) FROM bundles`)
	r.expect(t, "saved now", "1", `SELECT count(*)::text FROM bundles WHERE at>now()-interval '1 hour'`)
	if refs := git(t, string(c.Mirror), "for-each-ref", "--format=%(refname)", "refs/fleet/attempt"); refs != "" {
		t.Errorf("a ref is left: %s", refs)
	}
}
