package control

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// A job lands after the approval that its reviewer owes, and does not keep the others waiting. A merged request takes no approval on GitLab.
func TestLandsAfterItsApproval(t *testing.T) {
	r, c := trainRig(t)
	c.Reviewer = &Identity{Login: "a", Forge: r.forge}
	main := r.head(t)
	for _, k := range []string{"a", "b"} {
		r.ready(t, c, k, main, k, "x")
	}
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'approve:'||id||':'||head_sha, id, 'approve_pr', jsonb_build_object('sha',head_sha) FROM jobs WHERE key='a'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'approve:'||id||':old', id, 'approve_pr', '{"sha":"old"}' FROM jobs WHERE key='b'`)
	const in = `SELECT coalesce(string_agg(j.key,',' ORDER BY j.key),'') FROM jobs j WHERE EXISTS (SELECT 1 FROM candidates WHERE job_id=j.id)`
	r.train(t, c)
	r.expect(t, "in the train while a's approval is owed", "b", in)

	// Owed again after its candidate was checked: it does not land.
	r.sql(t, `UPDATE effects SET state='done' WHERE kind='approve_pr'`)
	r.sql(t, `UPDATE jobs SET state='held' WHERE key='b'`)
	r.train(t, c)
	r.verdict(t, "a", "pass")
	var a trainJob
	ok(t, r.db.QueryRow(t.Context(), `SELECT j.id, j.head_sha, k.sha, k.parent_sha FROM jobs j JOIN candidates k ON k.job_id=j.id WHERE j.key='a' AND k.verdict='pass'`).
		Scan(&a.id, &a.head, &a.cand, &a.candParent))
	r.sql(t, `UPDATE effects SET state='wanted' WHERE job_id=$1`, a.id)
	if err := c.wantLand(t.Context(), a); err == nil {
		t.Error("landed before its approval")
	}
	c.Reviewer = nil // nobody is there to give it
	if err := c.wantLand(t.Context(), a); err == nil {
		t.Error("landed although nobody is there to approve it")
	}
	r.sql(t, `UPDATE effects SET state='dropped' WHERE job_id=$1`, a.id)
	if err := c.wantLand(t.Context(), a); err == nil {
		t.Error("landed although its approval was refused")
	}
	r.sql(t, `UPDATE jobs SET approved_sha=head_sha, approved_by='kim' WHERE id=$1`, a.id)
	ok(t, c.wantLand(t.Context(), a))
	r.expect(t, "approved by its owner", "landing", `SELECT state FROM jobs WHERE key='a'`)
}

// Where no reviewer is set up, a person agrees to each landing, whatever may merge without one, and is told why.
func TestWithoutAReviewerAPersonAgrees(t *testing.T) {
	r, c := trainRig(t)
	c.Reviewer = nil
	r.queue(t, c, "a")
	head := r.change(t, c, r.head(t), map[string]string{"a": "x"})
	r.sql(t, `UPDATE jobs SET state='reviewing', base_sha=$1, head_sha=$2`, r.head(t), head)
	hash := strings.Repeat("a", 64)
	raw, err := json.Marshal(api.Result{Outcome: "ok", Subject: head, Rows: []api.RowResult{{ID: "review", Pass: true, OutputSHA: hash}, {ID: "security", Pass: true, OutputSHA: hash}}})
	ok(t, err)
	ok(t, c.Accept(t.Context(), r.attempt(t, "a", "review", head), raw))
	r.expect(t, "after the review", "ready human No reviewer account is set up that could approve this, so it waits for you.", `SELECT state||' '||gate||' '||reason FROM jobs`)
	r.train(t, c)
	r.expect(t, "in the train", "0", `SELECT count(*)::text FROM candidates`)
	r.sql(t, `UPDATE jobs SET approved_sha=head_sha, approved_by='kim'`)
	r.train(t, c)
	r.expect(t, "in the train once a person agreed", "1", `SELECT count(*)::text FROM candidates`)
}

// The same when the account was taken away after the review. An approval that it had posted before still counts.
func TestAReviewerWhoIsTakenAwayLeavesItToAPerson(t *testing.T) {
	r, c := trainRig(t)
	set(t, c, "approve", 1, 1000) // so that nothing goes on to land here
	r.queue(t, c, "waits", "said", "noted")
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h', ready_at=now()`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,state) SELECT 'approve:'||id, id, 'approve_pr', '{"sha":"h"}', CASE key WHEN 'said' THEN 'done' ELSE 'wanted' END FROM jobs`)
	r.train(t, c)
	r.expect(t, "with a reviewer", "model model model", `SELECT string_agg(gate,' ') FROM jobs`)
	c.Reviewer = nil
	r.sql(t, `UPDATE jobs SET reason='The review notes: '||repeat('n',1980) WHERE key='noted'`)
	r.train(t, c)
	r.train(t, c)
	notes := "The review notes: " + strings.Repeat("n", 1782)
	r.expect(t, "without", "noted human "+notes+" "+noReviewer+", said model , waits human "+noReviewer, `SELECT string_agg(key||' '||gate||' '||reason,', ' ORDER BY key) FROM jobs`)
}

// An approval that cannot be given is the owner's to look at, if the commit still waits to land.
func TestRefusedApprovalAsksTheOwner(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "a")
	c.Reviewer = &Identity{Login: "a", Forge: &faulty{Forge: r.forge, err: forge.ErrMoved}}
	for _, s := range []struct {
		state, head, want string
		built             bool
	}{
		{"ready", "h", "held", false}, {"ready", "newer", "ready", false}, {"done", "h", "done", false}, {"queued", "h", "queued", false},
		{"ready", "h", "ready", true}, // its work is on main already
	} {
		r.sql(t, `UPDATE jobs SET state=$1, head_sha=$2, pr=1, landed_sha=CASE $1::text WHEN 'done' THEN 'x' ELSE '' END`, s.state, s.head)
		r.sql(t, `UPDATE jobs SET built=$1`, s.built)
		r.sql(t, `DELETE FROM effects`)
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'approve:x', id, 'approve_pr', '{"sha":"h"}' FROM jobs`)
		ok(t, c.refused(t.Context(), r.wanted(t, 1, "approve_pr"), forge.ErrRefused))
		r.expect(t, s.state+" "+s.head, s.want+" dropped", `SELECT j.state||' '||e.state FROM jobs j, effects e`)
	}
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h', built=false`)
	r.sql(t, `UPDATE effects SET state='wanted'`)
	ok(t, c.runEffect(t.Context(), r.wanted(t, 1, "approve_pr")))
	r.expect(t, "somebody else pushed", "held true", `SELECT j.state||' '||(SELECT bool_or(detail LIKE '%somebody else pushed to its branch, and releasing the job puts the fleet''s own commit back there%') FROM events) FROM jobs j`)
}

// After somebody else pushed to its branch, a release puts the job's own commit back there before it is reviewed again.
func TestReleasePutsItsCommitBack(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	head := r.ready(t, c, "a", main, "a", "a\n")
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1:'||$1::text,1,'push',jsonb_build_object('sha',$1::text))`, head)
	r.act(t, c)
	b := branchOf(r.text(t, `SELECT uid FROM jobs`), "a")
	at := func() string { return git(t, r.forge.dir, "rev-parse", "refs/heads/"+b) }
	if at() != head {
		t.Fatal("its commit was not pushed")
	}
	git(t, r.forge.dir, "update-ref", "refs/heads/"+b, main)
	r.sql(t, `UPDATE jobs SET state='held', pr=1`)
	ok(t, c.Release(t.Context(), "kim", 1))
	r.expect(t, "released", "publishing wanted", `SELECT j.state||' '||e.state FROM jobs j JOIN effects e ON e.job_id=j.id AND e.kind='push' AND e.state='wanted'`)
	for range 2 {
		r.act(t, c)
	}
	if at() != head {
		t.Error("somebody else's commit is still there")
	}
	r.expect(t, "then", "reviewing", `SELECT state FROM jobs`)
	// One that was given up is only wanted again.
	r.sql(t, `DELETE FROM effects WHERE kind='push'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,state,payload) VALUES ('push:1:'||$1::text,1,'push','dropped',jsonb_build_object('sha',$1::text))`, head)
	r.sql(t, `UPDATE jobs SET state='held'`)
	ok(t, c.Release(t.Context(), "kim", 1))
	r.expect(t, "pushes after a release", "1", `SELECT count(*)::text FROM effects WHERE kind='push' AND state='wanted'`)
}
