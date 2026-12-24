package control

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// A worker's word does not count where there is nothing to check it by, and its text cannot fill the database.
func TestResultIsJudgedByTheFrozenChecks(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0", "s/1")
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h'`)
	r.sql(t, `UPDATE jobs SET checks='[]' WHERE key='s/0'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) SELECT id, 'c'||id, 'p', 'h' FROM jobs`)
	send := func(id int64, res api.Result) {
		t.Helper()
		raw, err := json.Marshal(res)
		ok(t, err)
		ok(t, c.Accept(ctx, id, raw))
	}
	none := r.attempt(t, "s/0", "check", "c1")
	send(none, api.Result{Outcome: "ok", Subject: "c1"})
	r.expect(t, "a pass without a check", "wrong fail", `SELECT a.outcome||' '||k.verdict FROM attempts a JOIN candidates k ON k.job_id=a.job_id WHERE a.id=$1`, none)
	long := r.attempt(t, "s/1", "check", "c2")
	send(long, api.Result{Outcome: "wrong", Subject: "c2", Detail: strings.Repeat("d", 9000), Rows: []api.RowResult{{ID: "1", Command: "look", Output: strings.Repeat("o", 40000) + "end"}}})
	r.expect(t, "what is kept", "4000 16384 end", `SELECT length(a.detail)||' '||length(e.output)||' '||right(e.output,3) FROM attempts a JOIN evidence e ON e.attempt_id=a.id WHERE a.id=$1`, long)
}

// What is left out of a job is the careful choice, and the owner's settings are on record.
func TestWhatAJobGetsWhenNothingIsSaid(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	for _, j := range []NewJob{{Key: " ", Brief: "x"}, {Key: "a"}, {Key: "a", Brief: "x", Checks: []api.Check{{Command: "x"}}}} {
		if _, err := c.Submit(context.Background(), "kim", []NewJob{j}); err == nil {
			t.Errorf("%+v was taken", j)
		}
	}
	_, err := c.Submit(context.Background(), "kim", []NewJob{{Key: "a", Brief: "x"}, {Key: "b", Brief: "x", Gate: "model", Checks: []api.Check{{ID: "1", Command: "look"}}}})
	ok(t, err)
	r.expect(t, "jobs", "a human 3 real held, b model 3 real queued", `SELECT string_agg(concat_ws(' ',key,gate,max_tries,data_class,state),', ' ORDER BY key) FROM jobs`)
	set(t, c, "auto", 7, 100)
	r.expect(t, "on record", "1", `SELECT count(*)::text FROM events WHERE kind='settings' AND detail LIKE '%auto%'`)
}

// The key for model calls opens nothing else, and only what this controller gave out opens anything.
func TestTokensOfAnAttempt(t *testing.T) {
	c := newRig(t).still(t)
	own, model := c.Token(7), c.ModelToken(7)
	if _, isOwn := c.AttemptOf(model); isOwn {
		t.Error("the model token opens the attempt")
	}
	for _, bad := range []string{own, "m" + own, model + "0", "m7.", "m7", "", strings.Replace(model, "7.", "8.", 1)} {
		if _, isModel := c.ModelAttemptOf(bad); isModel {
			t.Errorf("%q opens the model", bad)
		}
	}
	if id, isModel := c.ModelAttemptOf(model); id != 7 || !isModel {
		t.Error("the model token does not open the model")
	}
}

// Work that a worker saves after it was given up does not replace what its successor has.
func TestLateCheckpointIsNotKept(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	base := r.head(t)
	_, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "s/0")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1`, base)
	sha, data := r.saved(t, c, base)
	id := r.attempt(t, "s/0", "build", base)
	ok(t, c.SaveCheckpoint(ctx, id, data))
	r.expect(t, "saved in time", sha, `SELECT sha FROM bundles WHERE kind='checkpoint'`)
	r.sql(t, `DELETE FROM bundles`)
	ok(t, c.Lose(ctx, id, "gone"))
	if err := c.SaveCheckpoint(ctx, id, data); !errors.Is(err, ErrGone) {
		t.Errorf("saved late: %v", err)
	}
	r.expect(t, "saved late", "0", `SELECT count(*)::text FROM bundles`)
}
