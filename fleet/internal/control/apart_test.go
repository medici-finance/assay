package control

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// settled is every row that a step on job may not touch: all that belongs to other jobs, and what is already history of this one.
func (r *rig) settled(t *testing.T, job int64) map[string]string {
	t.Helper()
	rows, err := r.db.Query(context.Background(), `SELECT 'job '||id, to_jsonb(jobs)::text FROM jobs WHERE id<>$1
		UNION ALL SELECT 'attempt '||id, to_jsonb(attempts)::text FROM attempts WHERE job_id<>$1 OR NOT live
		UNION ALL SELECT 'write '||id, to_jsonb(effects)::text FROM effects WHERE job_id<>$1 OR state<>'wanted'
		UNION ALL SELECT 'candidate '||id, to_jsonb(candidates)::text FROM candidates WHERE job_id<>$1
		UNION ALL SELECT 'bundle '||job_id||kind, to_jsonb(bundles)::text FROM bundles WHERE job_id<>$1`, job)
	ok(t, err)
	all := map[string]string{}
	var k, v string
	_, err = pgx.ForEachRow(rows, []any{&k, &v}, func() error { all[k] = v; return nil })
	ok(t, err)
	return all
}

// Whatever happens to one job touches no other and no history, and what ended says when.
func TestAStepOnOneJobTouchesNoOther(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	sum := strings.Repeat("a", 64)
	send := func(kind string, res api.Result) func(int64) error {
		return func(job int64) error {
			res.Subject = "h"
			if kind == "build" { // its commit names the job
				res.Subject = ""
				res.Head, res.Bundle = r.work(t, main, func(d string) { ok(t, os.WriteFile(filepath.Join(d, "new"), []byte("x"), 0o644)) }, r.text(t, `SELECT key FROM jobs WHERE id=$1`, job))
			}
			b, err := json.Marshal(res)
			ok(t, err)
			return c.Accept(ctx, int64(r.count(t, `SELECT id FROM attempts WHERE job_id=$1 AND live`, job)), b)
		}
	}
	on := func(kind string, f func(effect) error) func(int64) error {
		return func(job int64) error { return f(r.wanted(t, job, kind)) }
	}
	refusal := fmt.Errorf("%w: no", forge.ErrRefused)
	review := func(pass bool) []api.RowResult {
		return []api.RowResult{{ID: "review", Pass: true, OutputSHA: sum}, {ID: "security", Pass: pass, OutputSHA: sum}}
	}
	check := func(pass bool) []api.RowResult {
		return []api.RowResult{{ID: "1", Command: "look", Pass: pass, OutputSHA: sum}}
	}
	r.sql(t, `UPDATE control SET repairs='on'`)
	const all = "push open_pr approve_pr land claim unclaim" // what each job wants before
	for i, k := range []struct {
		what, state, kind, want, left string // the job's state after it, and the writes still wanted
		do                            func(job int64) error
	}{
		{"cancel", "reviewing", "review", "cancelled", "close_pr", func(j int64) error { return c.Cancel(ctx, "kim", j) }},
		{"approve", "ready", "check", "ready", all, func(j int64) error { return c.Approve(ctx, "kim", j, "h") }},
		{"send back", "ready", "check", "queued", "land claim unclaim", func(j int64) error { return c.SendBack(ctx, "kim", j, "h", "no") }},
		{"release", "held", "", "publishing", "push open_pr approve_pr land claim unclaim push open_pr", func(j int64) error { return c.Release(ctx, "kim", j) }},
		{"release of a failed job", "failed", "", "queued", all, func(j int64) error { return c.Release(ctx, "kim", j) }},
		{"release of work that is there", "held", "", "ready", all, func(j int64) error {
			r.sql(t, `UPDATE jobs SET built=true WHERE id=$1`, j)
			return c.Release(ctx, "kim", j)
		}},
		{"lost worker", "building", "build", "queued", all, func(j int64) error {
			return c.Lose(ctx, int64(r.count(t, `SELECT id FROM attempts WHERE job_id=$1 AND live`, j)), "gone")
		}},
		{"build", "building", "build", "publishing", "push open_pr approve_pr land claim unclaim push open_pr", send("build", api.Result{Outcome: "ok"})},
		{"wrong build", "building", "build", "queued", all, send("build", api.Result{Outcome: "wrong", Detail: "no"})},
		{"review", "reviewing", "review", "ready", "push open_pr land claim unclaim approve_pr", send("review", api.Result{Outcome: "ok", Rows: review(true)})},
		{"wrong review", "reviewing", "review", "queued", all, send("review", api.Result{Outcome: "wrong", Rows: review(false)})},
		{"check", "ready", "check", "ready", all, send("check", api.Result{Outcome: "ok", Rows: check(true), Look: "odd"})},
		{"wrong check", "ready", "check", "ready", all, send("check", api.Result{Outcome: "wrong", Rows: check(false)})},
		{"done push", "publishing", "", "publishing", "open_pr approve_pr land claim unclaim", on("push", func(e effect) error { return c.finish(ctx, e, nil) })},
		{"done pull request", "publishing", "", "publishing", "push approve_pr land claim unclaim", on("open_pr", func(e effect) error { return c.finish(ctx, e, map[string]any{"pr": 9}) })},
		{"done approval", "ready", "", "ready", "push open_pr land claim unclaim", on("approve_pr", func(e effect) error { return c.finish(ctx, e, nil) })},
		{"moved main", "landing", "", "ready", "push open_pr approve_pr claim unclaim", on("land", func(e effect) error { return c.moved(ctx, e, forge.ErrMoved) })},
		{"rewritten main", "publishing", "", "queued", "approve_pr", on("push", func(e effect) error { return c.redo(ctx, e, errRebuild) })},
		{"refused push", "publishing", "", "held", "open_pr approve_pr land claim unclaim", on("push", func(e effect) error { return c.refused(ctx, e, refusal) })},
		{"refused approval", "ready", "", "held", "push open_pr land claim unclaim", on("approve_pr", func(e effect) error { return c.refused(ctx, e, refusal) })},
		{"claim", "queued", "", "queued", "push open_pr approve_pr land unclaim", on("claim", func(e effect) error { return c.finishClaim(ctx, e, map[string]any{"at": 1700000000}) })},
		{"last push", "publishing", "", "reviewing", "", on("push", func(e effect) error {
			r.sql(t, `UPDATE effects SET state='dropped', done_at=now() WHERE job_id=$1 AND state='wanted' AND kind<>'push'`, e.job)
			return c.finish(ctx, e, nil)
		})},
		{"claim as the last write", "publishing", "", "reviewing", "", on("claim", func(e effect) error {
			r.sql(t, `UPDATE effects SET state='dropped', done_at=now() WHERE job_id=$1 AND state='wanted' AND kind<>'claim'`, e.job)
			return c.finishClaim(ctx, e, map[string]any{"at": 1700000000})
		})},
		{"claim that came too late", "cancelled", "", "cancelled", "", on("claim", func(e effect) error {
			r.sql(t, `UPDATE effects SET state='dropped', done_at=now() WHERE job_id=$1 AND state='wanted'`, e.job)
			return c.finishClaim(ctx, e, map[string]any{"at": 1700000000})
		})},
		{"push of a cancelled job", "cancelled", "", "cancelled", "open_pr approve_pr land claim unclaim", on("push", func(e effect) error { return c.finish(ctx, e, nil) })},
		{"claim given back", "done", "", "done", "push open_pr approve_pr land claim", on("unclaim", func(e effect) error { return c.finishClaim(ctx, e, nil) })},
		{"claim of someone else", "queued", "", "queued", "push open_pr approve_pr land unclaim", on("claim", func(e effect) error { return c.noClaim(ctx, e, errClaimed) })},
		{"claim lost during the build", "building", "build", "queued", "push open_pr approve_pr land unclaim", on("claim", func(e effect) error { return c.noClaim(ctx, e, errClaimed) })},
		{"claim lost before the push", "publishing", "", "held", "", on("claim", func(e effect) error { return c.noClaim(ctx, e, errClaimed) })},
		{"claim that cannot be given back", "done", "", "done", "push open_pr approve_pr land claim", on("unclaim", func(e effect) error { return c.noClaim(ctx, e, refusal) })},
		{"conflict", "ready", "check", "queued", all, func(j int64) error { return c.back(ctx, trainJob{id: j, maxTries: 3}, "why", false) }},
		{"failed candidate", "ready", "check", "queued", all, func(j int64) error { return c.back(ctx, trainJob{id: j, maxTries: 3}, "why", true) }},
		{"repair", "ready", "", "queued", all, func(j int64) error {
			r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass,exit_code) SELECT job_id, id, 'h', 'check', '1', false, 1 FROM attempts WHERE job_id=$1`, j)
			return c.repair(ctx, j, "h")
		}},
	} {
		// Two jobs in the same situation, each with everything a job can have. The step is taken on the second.
		c.Cfg.Claim = "r"
		keys := []string{fmt.Sprintf("%d/other", i), fmt.Sprintf("%d/job", i)}
		r.queue(t, c, keys...)
		landed := ""
		if k.state == "done" {
			landed = "x"
		}
		r.sql(t, `UPDATE jobs SET state=$2, landed_sha=$3, base_sha=$4, head_sha=CASE WHEN $2='building' THEN '' ELSE 'h' END, pr=5, claimed=true, claim_at=now(), idle='x' WHERE key=ANY($1)`, keys, k.state, landed, main)
		r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,live,outcome,detail,ended_at) SELECT id,'check',1,'h',key||'-1',false,'lost','before','2026-01-01' FROM jobs WHERE key=ANY($1)`, keys)
		if k.kind != "" {
			r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,running_at) SELECT id,$2,2,'h',key||'-2',now() FROM jobs WHERE key=ANY($1)`, keys, k.kind)
		}
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,state,done_at) SELECT k||'-old:'||id, id, k, '{"sha":"h"}', 'done', '2026-01-01' FROM jobs, unnest(ARRAY['push','approve_pr','claim']) k WHERE key=ANY($1)`, keys)
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT k||':'||id, id, k, '{"sha":"h"}' FROM jobs, unnest(ARRAY['push','open_pr','approve_pr','land','claim','unclaim']) k WHERE key=ANY($1)`, keys)
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) SELECT id,'h','p','h' FROM jobs WHERE key=ANY($1)`, keys)
		r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) SELECT id,k,'s','' FROM jobs, unnest(ARRAY['head','checkpoint']) k WHERE key=ANY($1)`, keys)
		job := int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, keys[1]))
		before, newest := r.settled(t, job), r.count(t, `SELECT max(id) FROM effects`)
		if err := k.do(job); err != nil {
			t.Errorf("%s: %v", k.what, err)
			continue
		}
		r.expect(t, k.what, k.want, `SELECT state FROM jobs WHERE id=$1`, job)
		r.expect(t, k.what+": still wanted", k.left, `SELECT coalesce(string_agg(kind,' ' ORDER BY id),'') FROM effects WHERE job_id=$1 AND state='wanted'`, job)
		after := r.settled(t, job)
		for row, was := range before {
			if after[row] != was {
				t.Errorf("%s: %s of another job or of the past is\n%s\nand was\n%s", k.what, row, after[row], was)
			}
		}
		r.expect(t, k.what+": new writes for another job", "0", `SELECT count(*)::text FROM effects WHERE id>$1 AND job_id<>$2`, newest, job)
		r.expect(t, k.what+": ended without a time", "0", `SELECT ((SELECT count(*) FROM attempts WHERE NOT live AND ended_at IS NULL)+(SELECT count(*) FROM effects WHERE state<>'wanted' AND done_at IS NULL))::text`)
	}
}

// A worker says about each check that it was asked for, by its own command, with a real hash, and an outcome that fits the rows. Whatever
// else it sends is not evidence.
func TestEvidenceMustFitTheQuestion(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET checks=$1`, []api.Check{ck("1", "one"), ck("2", "two")})
	h := strings.Repeat("a", 64)
	row := func(id, cmd string, pass, unknown bool) api.RowResult {
		return api.RowResult{ID: id, Command: cmd, Pass: pass, Unknown: unknown, OutputSHA: h}
	}
	good, two := row("1", "one", true, false), row("2", "two", true, false)
	for _, k := range []struct {
		what, kind, outcome string
		fits                bool
		rows                []api.RowResult
	}{
		{"all pass", "check", "ok", true, []api.RowResult{good, two}},
		{"one fails", "check", "wrong", true, []api.RowResult{good, row("2", "two", false, false)}},
		{"one is unknown", "check", "wrong", true, []api.RowResult{good, row("2", "two", false, true)}},
		{"the rest did not run", "check", "wrong", true, []api.RowResult{row("1", "one", false, false)}},
		{"one is missing", "check", "ok", false, []api.RowResult{good}},
		{"one is there twice", "check", "ok", false, []api.RowResult{good, good}},
		{"another command", "check", "ok", false, []api.RowResult{good, row("2", "true", true, false)}},
		{"a check nobody asked for", "check", "ok", false, []api.RowResult{good, two, row("3", "", true, false)}},
		{"passed and unknown", "check", "ok", false, []api.RowResult{good, row("2", "two", true, true)}},
		{"ok with a failure", "check", "ok", false, []api.RowResult{good, row("2", "two", false, false)}},
		{"wrong without one", "check", "wrong", false, []api.RowResult{good, two}},
		{"no hash", "check", "ok", false, []api.RowResult{good, {ID: "2", Command: "two", Pass: true, OutputSHA: "none"}}},
		{"a whole review", "review", "ok", true, []api.RowResult{row("review", "", true, false), row("security", "said", true, false)}},
		{"half a review", "review", "ok", false, []api.RowResult{row("review", "", true, false)}},
		{"a check in a review", "review", "ok", false, []api.RowResult{row("review", "", true, false), row("security", "", true, false), row("1", "", true, false)}},
	} {
		res := api.Result{Outcome: k.outcome, Rows: k.rows}
		if err := c.judge(context.Background(), 1, k.kind, &res); (err == nil) != k.fits || res.Outcome != k.outcome {
			t.Errorf("%s: %v, %s", k.what, err, res.Outcome)
		}
	}
}
