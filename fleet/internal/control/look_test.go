package control

import (
	"context"
	"encoding/json"
	"slices"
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
