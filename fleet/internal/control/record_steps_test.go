package control

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// What was recorded stays as it was: neither evidence nor history can be changed or deleted.
func TestEvidenceAndHistoryAreAppendOnly(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	r.queue(t, c, "s/0")
	id := r.attempt(t, "s/0", "check", "x")
	r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass) VALUES (1,$1,'x','check','1',false)`, id)
	for _, q := range []string{`UPDATE evidence SET pass=true`, `DELETE FROM evidence`, `UPDATE events SET actor='x'`, `DELETE FROM events`, `TRUNCATE evidence`, `TRUNCATE events`} {
		if _, err := r.db.Exec(context.Background(), q); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: %v", q, err)
		}
	}
	if _, err := r.db.Exec(context.Background(), `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass) VALUES (1,$1,'x','check','1',true)`, id); err == nil {
		t.Error("a second result for the same check of the same attempt was taken")
	}
}

// checked gives a brief of the board a finished check run on main, and notes that it is owed.
func (r *rig) checked(t *testing.T, c *Controller, num, outcome string) (job int64) {
	t.Helper()
	r.submitBriefs(t, c, []string{num}, false)
	key, main := "alpha/"+num, r.head(t)
	job = int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, key))
	id := r.attempt(t, key, "check", main)
	r.sql(t, `UPDATE attempts SET live=false, outcome=$2, ended_at=now() WHERE id=$1`, id, map[bool]string{true: "ok", false: "wrong"}[outcome == "verified"])
	r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,command,pass,output_sha) SELECT $1,$2,$3,'check',k->>'id',k->>'command',$4,repeat('ab',32) FROM jobs, jsonb_array_elements(checks) k WHERE id=$1`,
		job, id, main, outcome == "verified")
	r.sql(t, `UPDATE jobs SET state='done', landed_sha=$2, head_sha=$2 WHERE id=$1`, job, main)
	ok(t, r.tx(t, func(ctx context.Context, tx pgx.Tx) error { return owe(ctx, tx, job, main, outcome) }))
	return job
}

const notes = `SELECT coalesce(string_agg(j.key||' '||r.state||' '||r.note,', ' ORDER BY r.id),'') FROM records r JOIN jobs j ON j.id=r.job_id`

// What is owed is the job's own check of that very commit, with that outcome, and only once.
func TestOnlyTheRunOnThatCommitIsOwed(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	c := r.still(t)
	job := r.checked(t, c, "01", "verified")
	main := r.head(t)
	r.sql(t, `DELETE FROM records`)
	owed := func(what, sha, outcome string, want int) {
		t.Helper()
		ok(t, r.tx(t, func(ctx context.Context, tx pgx.Tx) error { return owe(ctx, tx, job, sha, outcome) }))
		if n := r.count(t, `SELECT count(*) FROM records`); n != want {
			t.Errorf("%s: %d records, want %d", what, n, want)
		}
	}
	owed("another commit", "x", "verified", 0)
	owed("another outcome", main, "verify-fail", 0)
	r.sql(t, `UPDATE attempts SET kind='review'`)
	owed("a review", main, "verified", 0)
	r.sql(t, `UPDATE attempts SET kind='check'`)
	owed("the run", main, "verified", 1)
	owed("the run again", main, "verified", 1)
}

// A run is not written into a brief whose checks were changed after it, nor with a command that holds a secret, nor when the brief is gone.
func TestEvidenceThatMustNotBeWritten(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented", "03": "implemented", "04": "implemented", "05": "todo"})
	p := func(num string) string { return "docs/streams/alpha/brief-" + num + "-x.md" }
	r.push(t, "a secret in a command", "", map[string]string{p("03"): strings.Replace(briefText("03", "model"), "`cat f/03.txt`", "`echo ghp_"+strings.Repeat("a1", 18)+"`", 1)})
	c := r.still(t)
	c.Verifier = r.verifier
	for _, n := range []string{"01", "02", "03", "04", "05"} {
		r.checked(t, c, n, "verified")
	}
	r.push(t, "other checks", "", map[string]string{p("02"): strings.Replace(briefText("02", "model"), "`look`", "`true`", 1), p("04"): ""})
	r.sql(t, `UPDATE attempts SET ended_at='2026-03-04T23:59:00Z'`)
	ok(t, c.record(context.Background()))
	r.expect(t, "records", "alpha/01 owed , alpha/02 settled the brief's checks were changed after they ran, alpha/03 settled a check's command looks like it holds a secret, "+
		"alpha/04 settled the brief is gone from main or cannot be read, alpha/05 owed ", notes)
	r.act(t, c)
	batch := r.text(t, `SELECT payload->>'branch' FROM effects WHERE kind='evidence_push'`)
	var changed []string
	for _, f := range strings.Fields(git(t, r.forge.dir, "diff", "--name-only", "main", batch, "--", "docs/streams/alpha")) {
		changed = append(changed, strings.TrimPrefix(f, "docs/streams/alpha/"))
	}
	if got := strings.Join(changed, " "); got != "README.md brief-01-x.md brief-05-x.md" {
		t.Errorf("the batch changes %s", got)
	}
	if diff := git(t, r.forge.dir, "diff", "main", batch, "--", p("01")); strings.Count(diff, "| 2026-03-04 | verifier-app") != 2 {
		t.Errorf("the entry does not say when the run ended: %s", diff)
	}
	var w want // as after a restart, with a commit that is not the one that was announced
	ok(t, json.Unmarshal([]byte(r.text(t, `SELECT payload FROM effects WHERE kind='evidence_push'`)), &w))
	w.SHA = strings.Repeat("a", 40)
	if err := c.needBatch(context.Background(), w); !errors.Is(err, errRebuild) {
		t.Errorf("a batch that came out as another commit: %v", err)
	}
	if diff := git(t, r.forge.dir, "diff", "main", batch, "--", "docs/streams/alpha/README.md"); strings.Contains(diff, "+| 05 |") || !strings.Contains(diff, "+| 01 |") { // only reconcile moves a row out of todo
		t.Errorf("the board's rows: %s", diff)
	}
}

// Batches are made one at a time, and not more often than the setting says, because each one moves main.
func TestEvidenceComesInBatches(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented"})
	c := r.still(t)
	c.Cfg.EvidenceEvery = time.Hour
	set(t, c, "approve", 5, 1000)
	batches := func(what string, want int) {
		t.Helper()
		c.mainAt = time.Time{}
		ok(t, c.record(context.Background()))
		if n := r.count(t, `SELECT count(*) FROM effects WHERE kind='evidence_push'`); n != want {
			t.Errorf("%s: %d batches, want %d", what, n, want)
		}
	}
	r.checked(t, c, "01", "verified")
	batches("the first run", 1)
	r.checked(t, c, "02", "verified")
	r.sql(t, `UPDATE effects SET created_at=now()-interval '2 hours'`)
	batches("while the first is on its way", 1)
	r.act(t, c)
	r.sql(t, `UPDATE effects SET created_at=now()-interval '59 minutes'`)
	batches("before the hour is over", 1)
	r.sql(t, `UPDATE effects SET created_at=now()-interval '61 minutes'`)
	batches("after it", 2)
}

// Evidence lands by itself only with automatic merging, after its pull request was opened, without the stop, and not ahead of a job
// that is about to land, unless it has waited an hour.
func TestWhenEvidenceLands(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	c := r.still(t)
	set(t, c, "auto", 5, 1000)
	r.checked(t, c, "01", "verified")
	step := func() { c.mainAt = time.Time{}; ok(t, c.record(context.Background())) }
	step()
	r.act(t, c)
	step() // wants the pull request
	step()
	lands := func() bool { return r.count(t, `SELECT count(*) FROM effects WHERE kind='evidence_land'`) == 1 }
	r.expect(t, "the pull request", "wanted", `SELECT state FROM effects WHERE kind='evidence_pr'`)
	ok(t, c.offer(context.Background(), r.text(t, `SELECT payload->>'branch' FROM effects WHERE kind='evidence_pr'`), want{SHA: "x"}, false))
	if lands() {
		t.Error("wanted before the pull request was opened")
	}
	r.act(t, c)
	r.queue(t, c, "s/9")
	for _, tc := range [][3]string{
		{"stopped", `UPDATE control SET stopped=true`, `UPDATE control SET stopped=false`},
		{"merge_mode=approve", `UPDATE control SET merge_mode='approve'`, `UPDATE control SET merge_mode='auto'`},
		{"a job is landing", `UPDATE jobs SET state='landing' WHERE key='s/9'`, `UPDATE jobs SET state='queued' WHERE key='s/9'`},
		{"a job is ready", `UPDATE jobs SET state='ready' WHERE key='s/9'`, ``},
	} {
		r.sql(t, tc[1])
		if step(); lands() {
			t.Fatalf("%s: evidence was to land", tc[0])
		}
		if tc[2] != "" {
			r.sql(t, tc[2])
		}
	}
	r.sql(t, `UPDATE records SET at=now()-interval '2 hours'`)
	if step(); !lands() {
		t.Fatal("evidence that waited two hours does not land")
	}
	e := effect{id: int64(r.count(t, `SELECT id FROM effects WHERE kind='evidence_land'`)), kind: "evidence_land", lane: "evidence"}
	r.sql(t, `UPDATE control SET merge_mode='approve'`)
	if err := c.admit(context.Background(), e); !errors.Is(err, errRebuild) {
		t.Errorf("landed after the owner took back the permission: %v", err)
	}
	r.sql(t, `UPDATE control SET merge_mode='auto'`)
	r.act(t, c)
	if e, f := r.entries(t, "01"); e != 1 || f != 1 {
		t.Errorf("%d entries, %d files on main", e, f)
	}
	step()
	step()
	r.expect(t, "records", "alpha/01 settled ", notes)
}

// A failed run gets a file of its own and moves nothing on the board.
func TestFailedRunMovesNothing(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	c := r.still(t)
	r.checked(t, c, "01", "verify-fail")
	_, err := c.Main(context.Background())
	ok(t, err)
	runs, err := c.runs(context.Background(), `r.state<>$1`, "settled")
	ok(t, err)
	plan, err := c.compose(context.Background(), r.head(t), runs)
	ok(t, err)
	if len(plan.files) != 1 || len(plan.moves) != 0 {
		t.Errorf("files %v, moves %v", plan.files, plan.moves)
	}
	for p, s := range plan.files {
		if !strings.HasPrefix(p, "docs/streams/verify-outcomes/alpha/01-") || !strings.Contains(s, `"outcome":"verify-fail"`) || !strings.Contains(s, `{"row":"1","result":"fail"}`) || strings.Contains(s, "rows_passed") {
			t.Errorf("%s: %s", p, s)
		}
	}
}
