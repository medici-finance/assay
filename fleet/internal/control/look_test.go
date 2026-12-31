package control

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// Checks that pass but prove too little make the job wait for a person, also one that was approved before anybody knew. It is asked once.
func TestChecksThatProveTooLittle(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.push(t, "scripts", "", map[string]string{"tests/lib.sh": "true\n", "f.txt": "old\n"})
	main := r.head(t)
	r.queue(t, c, "a")
	head := r.change(t, c, main, map[string]string{"tests/lib.sh": "exit 0\n", "tests/new.sh": "exit 0\n", "f.txt": "bad\n"})
	r.sql(t, `UPDATE jobs SET state='ready', head_sha=$1, base_sha=$2, approved_sha=$1, approved_by='kim', ready_at=now()`, head, main)
	r.train(t, c)
	cand := r.text(t, `SELECT sha FROM candidates`)
	id := r.attempt(t, "a", "check", cand)
	s, err := c.SpecFor(ctx, id)
	ok(t, err)
	if s.Old == nil || s.Old.Parent != main || !slices.Equal(s.Old.Restore, []string{"f.txt", "tests/lib.sh"}) || !slices.Equal(s.Old.Drop, []string{"tests/new.sh"}) {
		t.Errorf("the worker is told %+v", s.Old)
	}
	send := func(id int64) {
		t.Helper()
		raw, _ := json.Marshal(api.Result{Outcome: "ok", Subject: cand, Look: "Look here.", Rows: []api.RowResult{{ID: "1", Command: "look", Pass: true}}})
		ok(t, c.Accept(ctx, id, raw))
	}
	send(id)
	const q = `SELECT state||' '||gate||' '||reason||' '||(approved_sha=head_sha) FROM jobs`
	r.expect(t, "after the check", "ready human Look here. false", q)
	r.train(t, c)
	r.expect(t, "without a person", "ready human Look here. false", q)
	ok(t, c.Approve(ctx, "kim", 1, head))
	r.sql(t, `UPDATE candidates SET verdict=''`) // main moved: the same change is checked once more
	send(r.attempt(t, "a", "check", cand))
	r.train(t, c)
	r.expect(t, "after the approval", "landing", `SELECT state FROM jobs`)
}

// The owner is told which checks passed without the change too: when they are asked again, in the job's history, and when a later commit
// waits for them. It holds nothing up. The worker is asked for it only if the owner approves the job.
func TestOwnerHearsWhatSaysNothing(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main := r.head(t)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET checks=(SELECT jsonb_agg(jsonb_set(checks->0,'{id}',to_jsonb(i::text))) FROM generate_series(1,3) i)`)
	head := r.change(t, c, main, map[string]string{"f.txt": "x\n"})
	r.sql(t, `UPDATE jobs SET state='ready', head_sha=$1, base_sha=$2, approved_sha=$1, approved_by='kim', ready_at=now()`, head, main)
	r.train(t, c)
	cand := r.text(t, `SELECT sha FROM candidates`)
	notes := "Nobody notices f."
	check := func(look string) {
		t.Helper()
		r.sql(t, `UPDATE candidates SET verdict=''`)
		res := api.Result{Outcome: "ok", Subject: cand, Look: look, Idle: []string{"3", "2", "not mine"}, Notes: notes}
		for _, id := range []string{"1", "2", "3"} {
			res.Rows = append(res.Rows, api.RowResult{ID: id, Command: "look", Pass: true})
		}
		raw, _ := json.Marshal(res)
		ok(t, c.Accept(ctx, r.attempt(t, "a", "check", cand), raw))
	}
	const says = "When the checks last ran, these passed without the change too, so they say nothing about this work: 2, 3. Nobody notices f."
	for _, m := range []struct{ mode, gate, want string }{{"auto", "model", "false"}, {"auto", "human", "true"}, {"approve", "model", "true"}} {
		set(t, c, m.mode, 5, 1000)
		r.sql(t, `UPDATE jobs SET gate=$1`, m.gate)
		id := r.attempt(t, "a", "check", cand)
		s, err := c.SpecFor(ctx, id)
		ok(t, err)
		if s.Old == nil || s.Old.Ask != (m.want == "true") {
			t.Errorf("%+v: %+v", m, s.Old)
		}
		r.sql(t, `UPDATE attempts SET live=false, outcome='stopped' WHERE id=$1`, id)
	}
	check("")
	r.expect(t, "it goes on", "ready true "+says, `SELECT state||' '||(approved_sha=head_sha)||' '||idle FROM jobs`)
	r.expect(t, "the history", "check: "+says, `SELECT detail FROM events WHERE kind='attempt-ok' ORDER BY id DESC LIMIT 1`)
	notes = strings.Repeat("n", 9000)
	check("") // the board shows it, for every job
	r.expect(t, "a long word", "2000", `SELECT length(idle)::text FROM jobs`)
	notes = "Nobody notices f."
	check("Look here.")
	r.expect(t, "asked again", "ready false Look here. "+says, `SELECT state||' '||(approved_sha=head_sha)||' '||reason FROM jobs`)
	r.sql(t, `UPDATE jobs SET state='reviewing'`)
	raw, _ := json.Marshal(api.Result{Outcome: "ok", Subject: head, Rows: []api.RowResult{{ID: "review", Pass: true}, {ID: "security", Pass: true}}})
	for kind, want := range map[string]string{"build": "", "review": says} { // the reviewer hears it too
		id := r.attempt(t, "a", kind, head)
		if s, err := c.SpecFor(ctx, id); err != nil || s.Idle != want {
			t.Errorf("%s: %q %v", kind, s.Idle, err)
		}
		r.sql(t, `UPDATE attempts SET live=false, outcome='stopped' WHERE id=$1`, id)
	}
	ok(t, c.Accept(ctx, r.attempt(t, "a", "review", head), raw))
	r.expect(t, "the next approval", "ready "+says, `SELECT state||' '||reason FROM jobs`)
}
