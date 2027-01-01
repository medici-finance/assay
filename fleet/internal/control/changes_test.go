package control

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// rows is the whole database but for the clock: table and number of each row, and its columns.
func (r *rig) rows(t *testing.T) map[string]map[string]string {
	t.Helper()
	out := map[string]map[string]string{}
	var now time.Time
	ok(t, r.db.QueryRow(context.Background(), `SELECT now()`).Scan(&now))
	for table, order := range map[string]string{"control": "id", "jobs": "id", "attempts": "id", "candidates": "id", "evidence": "id", "effects": "key", "bundles": "job_id||kind", "events": "id"} {
		list, err := r.db.Query(context.Background(), `SELECT `+order+`::text, to_jsonb(x) FROM `+table+` x`)
		ok(t, err)
		for list.Next() {
			var id string
			var row map[string]any
			ok(t, list.Scan(&id, &row))
			cols := map[string]string{}
			for k, v := range row {
				s := fmt.Sprint(v)
				if f, ok := v.(float64); ok {
					s = strconv.FormatFloat(f, 'f', -1, 64)
				}
				if m, ok := v.(map[string]any); ok {
					b, _ := json.Marshal(m)
					s = string(b)
				}
				if at, err := time.Parse(time.RFC3339Nano, s); err == nil {
					s = fmt.Sprintf("%+.0f min", math.Round(at.Sub(now).Minutes())+0) // whole minutes: a slow machine changes nothing
				}
				if v == nil {
					s = "none"
				}
				cols[k] = s
			}
			out[table+" "+id] = cols
		}
		ok(t, list.Err())
	}
	return out
}

// changes says what do changed in the database, whatever it was and wherever. The rows of job n are named by what they are, any other
// row by its table and number.
func (r *rig) changes(t *testing.T, n int64, do func() error) string {
	t.Helper()
	before := r.rows(t)
	err := do()
	after := r.rows(t)
	var lines, history []string
	if err != nil {
		lines = append(lines, "error: "+err.Error())
	}
	job := fmt.Sprint(n)
	for id, now := range after {
		was, table := before[id], strings.Fields(id)[0]
		name := id
		switch {
		case table == "jobs" && now["id"] == job:
			name = "job"
		case now["job_id"] == job:
			name = strings.TrimSpace(table + " " + now["kind"] + now["sha"] + now["row_id"])
		}
		if table == "events" {
			if was == nil {
				actor := now["actor"]
				if now["attempt_id"] != "none" {
					actor += " of an attempt"
				}
				history = append(history, fmt.Sprintf("%08s", now["id"])+strings.TrimSpace(fmt.Sprintf("%s: %s, %s>%s, %s: %s", name, now["kind"], now["from_state"], now["to_state"], actor, now["detail"])))
			}
			continue
		}
		var diff []string
		for k, v := range now {
			if v != was[k] && (was != nil || v != "" && v != "none" && k != "id" && k != "job_id" && k != "attempt_id" && k != "key" && k != "lane") {
				if was != nil && k != "id" {
					v = was[k] + " > " + v
				}
				if k == "id" {
					v = "new"
				}
				diff = append(diff, k+": "+v)
			}
		}
		slices.Sort(diff)
		if len(diff) > 0 {
			lines = append(lines, name+map[bool]string{true: " is new"}[was == nil]+" | "+strings.Join(diff, " | "))
		}
	}
	for id := range before {
		if after[id] == nil {
			lines = append(lines, id+" is gone")
		}
	}
	slices.Sort(lines)
	slices.Sort(history)
	for i := range history {
		history[i] = history[i][8:]
	}
	return strings.Join(append(lines, history...), "\n")
}

// full makes job n with something in every column and every table, so that a change to any of it shows, and nothing in it is another
// job's: heads, candidates and pull requests carry the number.
func (r *rig) full(t *testing.T, n int64, state, kind string) (attempt int64) {
	t.Helper()
	checks, _ := json.Marshal([]api.Check{ck("1", "look")})
	r.sql(t, `INSERT INTO jobs (id,uid,repo,key,title,brief,checks,checks_sha,state,reason,tries,max_tries,losses,bounces,feedback,base_sha,head_sha,pr,approved_sha,approved_by,ready_at,updated_at,claimed,claim_at,looked_sha,idle,forge_sha,forge_ok,landed_sha)
		VALUES ($1::bigint, lpad($1::text,32,'0'),'o/r','s/'||$1,'title','brief',$2,'x',$3,'old reason',0,3,1,1,'old feedback','base','head'||$1,$1,'head'||$1,'kim',now()-interval '1 hour',now()-interval '1 hour',true,now()-interval '30 minutes','looked','idle','head'||$1,true,
		CASE $3 WHEN 'done' THEN 'x' ELSE '' END)`, n, checks, state)
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,live,outcome,detail) VALUES ($1,'build',1,'base','pod-'||$1::bigint||'-1',false,'lost','before')`, n)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES ($1::bigint,'old'||$1,'main','head'||$1,'stale'), ($1,'cand'||$1,'main','head'||$1,'')`, n)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES ($1::bigint,'head','head'||$1,'x'), ($1,'checkpoint','cp','x')`, n)
	if kind == "" {
		return 0
	}
	return int64(r.count(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,running_at) VALUES ($1::bigint,$2::text,2,CASE $2 WHEN 'check' THEN 'cand'||$1 ELSE 'head'||$1 END,'pod-'||$1||'-2',now()) RETURNING id`, n, kind))
}

// trailing blanks are lost in many an editor.
var trailing = regexp.MustCompile(`(?m)[ \t]+$`)

// Every step that ends an attempt, settles a write or moves a job: all that it changes in the whole database, and with that also what it
// leaves alone. The jobs of the other cases stand beside it, in the same states.
// testdata/steps.txt says what it should be.
func TestWhatEachStepChanges(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	r.idle()
	c := r.still(t)
	c.Cfg.MaxLosses = 4
	ctx := context.Background()
	raw, err := os.ReadFile("testdata/steps.txt")
	ok(t, err)
	should := map[string]string{} // by the name of the case
	for part := range strings.SplitSeq("\n"+string(raw), "\n## ") {
		name, text, _ := strings.Cut(part, "\n")
		should[name] = strings.TrimSpace(text)
	}
	n := int64(1000)
	r.full(t, 5000, "held", "check")              // a later job: a step that reaches beyond its own would show here. The earlier cases are the jobs before.
	words := func(job int64, kind, text string) { // about the last build of the job
		r.sql(t, `INSERT INTO events (job_id,attempt_id,kind,actor,detail) SELECT $1::bigint, max(id), $2, 'x', $3 FROM attempts WHERE job_id=$1 AND kind='build'`, job, kind, text)
	}
	words(5000, "not-low-risk", "Theirs is risky.")
	words(5000, "brief-changed", "Their brief changed.")
	want := func(kinds string) (e effect) {
		for k := range strings.FieldsSeq(kinds) {
			key := map[string]string{"push": fmt.Sprintf("push:%d:head%d", n, n), "open_pr": fmt.Sprintf("pr:%d", n), "land": fmt.Sprintf("land:cand%d", n), "close_pr": fmt.Sprintf("close:%d", n), "approve_pr": fmt.Sprintf("approve:%d:old", n)}[k]
			if key == "" {
				key = k + ":" + fmt.Sprint(n)
			}
			r.sql(t, `INSERT INTO effects (key,job_id,kind,payload,runs,error,not_before) VALUES ($1,$2,$3,'{}',2,'old error',now()+interval '9 minutes')`, key, n, k)
		}
		return r.wanted(t, n, strings.Fields(kinds)[0])
	}
	step := func(f func(tx pgx.Tx) error) func() error {
		return func() error { return r.db.Tx(ctx, f) }
	}
	theirs := fmt.Errorf("%w: desk-7 holds it", errClaimed)
	refused := fmt.Errorf("%w: protected", forge.ErrRefused)
	sum := "?" // of the result that was sent
	result := func(res api.Result) []byte {
		b, _ := json.Marshal(res)
		sum = fmt.Sprintf("%x", sha256.Sum256(b))
		return b
	}
	reviewed := func(a int64) func() error {
		return func() error {
			return c.Accept(ctx, a, result(api.Result{Outcome: "ok", Subject: fmt.Sprint("head", n), Rows: []api.RowResult{{ID: "review", Pass: true}, {ID: "security", Pass: true}}}))
		}
	}
	pr := map[string]any{"pr": 70}
	for _, tc := range []struct {
		name, state, kind string
		do                func(a int64) func() error
	}{
		{"a push is done, the pull request is still wanted", "publishing", "", func(int64) func() error {
			e := want("push open_pr approve_pr")
			return func() error { return c.finish(ctx, e, nil) }
		}},
		{"the pull request is open, nothing else is wanted", "publishing", "", func(int64) func() error {
			e := want("open_pr approve_pr")
			return func() error { return c.finish(ctx, e, pr) }
		}},
		{"the pull request was opened while the owner cancelled", "cancelled", "", func(int64) func() error {
			e := want("open_pr")
			return func() error { return c.finish(ctx, e, pr) }
		}},
		{"an approval is done", "ready", "", func(int64) func() error {
			e := want("approve_pr push")
			return func() error { return c.finish(ctx, e, nil) }
		}},
		{"main moved before a landing", "landing", "", func(int64) func() error {
			e := want("land approve_pr")
			e.want.SHA = fmt.Sprint("cand", n)
			return func() error { return c.moved(ctx, e, forge.ErrMoved) }
		}},
		{"the leave to land is gone", "landing", "", func(int64) func() error {
			e := want("land")
			e.want.SHA = fmt.Sprint("cand", n)
			return func() error { return c.moved(ctx, e, errNoLeave) }
		}},
		{"the owner was faster than the move of main", "held", "", func(int64) func() error {
			e := want("land")
			e.want.SHA = "other"
			return func() error { return c.moved(ctx, e, forge.ErrMoved) }
		}},
		{"the commit cannot be published any more", "publishing", "", func(int64) func() error {
			e := want("push open_pr approve_pr")
			return func() error { return c.redo(ctx, e, errors.New("gone")) }
		}},
		{"the same for a job that is elsewhere", "held", "", func(int64) func() error {
			e := want("push open_pr")
			return func() error { return c.redo(ctx, e, errors.New("gone")) }
		}},
		{"the forge refuses the pull request", "publishing", "", func(int64) func() error {
			e := want("open_pr push")
			return func() error { return c.refused(ctx, e, refused) }
		}},
		{"the forge refuses to close", "cancelled", "", func(int64) func() error {
			e := want("close_pr")
			return func() error { return c.refused(ctx, e, refused) }
		}},
		{"the forge refuses the approval", "ready", "", func(int64) func() error {
			e := want("approve_pr push")
			return func() error { return c.refused(ctx, e, refused) }
		}},
		{"a write is put off", "publishing", "", func(int64) func() error {
			e := want("push open_pr")
			return func() error { return c.later(ctx, e, 5*time.Minute, errors.New("busy")) }
		}},
		{"the claim of a waiting job is someone else's", "queued", "", func(int64) func() error {
			e := want("claim push")
			return func() error { return c.noClaim(ctx, e, theirs) }
		}},
		{"the claim of a waiting job is refused", "queued", "", func(int64) func() error {
			e := want("claim push")
			return func() error { return c.noClaim(ctx, e, refused) }
		}},
		{"the claim of a running build is someone else's", "building", "build", func(int64) func() error {
			e := want("claim")
			return func() error { return c.noClaim(ctx, e, theirs) }
		}},
		{"the claim of a running build is refused", "building", "build", func(int64) func() error {
			e := want("claim")
			return func() error { return c.noClaim(ctx, e, refused) }
		}},
		{"the claim is missing when the work is to be published", "publishing", "", func(int64) func() error {
			e := want("claim push open_pr approve_pr")
			return func() error { return c.noClaim(ctx, e, theirs) }
		}},
		{"a claim cannot be given back", "done", "", func(int64) func() error {
			e := want("unclaim")
			return func() error { return c.noClaim(ctx, e, refused) }
		}},
		{"a claim is made", "queued", "", func(int64) func() error {
			e := want("claim")
			r.sql(t, `UPDATE jobs SET claimed=false, claim_at=NULL, claim_after=now() WHERE id=$1`, n)
			return func() error { return c.finishClaim(ctx, e, map[string]any{"at": time.Now().Unix() - 600}) }
		}},
		{"the claim of a running build is renewed", "building", "build", func(int64) func() error {
			e := want("claim")
			return func() error { return c.finishClaim(ctx, e, map[string]any{"at": time.Now().Unix() - 600}) }
		}},
		{"a claim is confirmed after everything else was published", "publishing", "", func(int64) func() error {
			e := want("claim")
			return func() error { return c.finishClaim(ctx, e, map[string]any{"at": time.Now().Unix() - 600}) }
		}},
		{"a claim is given back", "done", "", func(int64) func() error {
			e := want("unclaim")
			return func() error { return c.finishClaim(ctx, e, nil) }
		}},
		{"a build runs on a claim that is too old", "building", "build", func(int64) func() error {
			r.sql(t, `UPDATE jobs SET claim_at=now()-interval '111 minutes' WHERE id=$1`, n)
			return func() error { return c.claims(ctx) }
		}},
		{"a claim is to be renewed", "building", "build", func(int64) func() error {
			want("claim")
			r.sql(t, `UPDATE effects SET state='done', done_at=now()-interval '9 minutes' WHERE job_id=$1`, n)
			r.sql(t, `UPDATE jobs SET claim_at=now()-interval '61 minutes' WHERE id=$1`, n)
			return func() error { return c.claims(ctx) }
		}},
		{"the same commit was published before", "building", "", func(int64) func() error {
			want("push open_pr")
			r.sql(t, `UPDATE effects SET state='done', done_at=now()-interval '9 minutes' WHERE job_id=$1`, n)
			return step(func(tx pgx.Tx) error { return c.publish(ctx, tx, n, "building", fmt.Sprint("head", n)) })
		}},
		{"the job has ended", "cancelled", "", func(int64) func() error {
			want("claim unclaim")
			r.sql(t, `UPDATE effects SET state='done', done_at=now()-interval '9 minutes' WHERE job_id=$1 AND kind='unclaim'`, n)
			return func() error { return c.claims(ctx) }
		}},
		{"the job has landed", "landing", "check", func(int64) func() error {
			want("land push claim approve_pr")
			return func() error { return c.finishLanding(ctx, n, fmt.Sprint("cand", n)) }
		}},
		{"its candidates are replaced", "ready", "check", func(int64) func() error {
			return step(func(tx pgx.Tx) error { return dropCandidates(ctx, tx, n) })
		}},
		{"its checks failed on main", "ready", "", func(int64) func() error {
			return func() error { return c.back(ctx, trainJob{id: n, maxTries: 3}, "why", true) }
		}},
		{"its checks failed for the last time", "ready", "", func(int64) func() error {
			return func() error { return c.back(ctx, trainJob{id: n, tries: 2, maxTries: 3}, "why", true) }
		}},
		{"it no longer merges", "ready", "", func(int64) func() error {
			return func() error { return c.conflict(ctx, trainJob{id: n, head: "x"}, "y") }
		}},
		{"it no longer merges, for the tenth time", "ready", "", func(int64) func() error {
			r.sql(t, `UPDATE jobs SET bounces=9 WHERE id=$1`, n)
			return func() error { return c.conflict(ctx, trainJob{id: n, head: "x"}, "y") }
		}},
		{"it may land", "ready", "", func(int64) func() error {
			r.sql(t, `UPDATE candidates SET verdict='pass' WHERE job_id=$1 AND verdict=''`, n)
			return func() error {
				return c.wantLand(ctx, trainJob{id: n, head: fmt.Sprint("head", n), cand: fmt.Sprint("cand", n), candParent: "main"})
			}
		}},
		{"work on main fails its checks there", "ready", "", func(a int64) func() error {
			r.sql(t, `UPDATE jobs SET built=true WHERE id=$1`, n)
			r.sql(t, `UPDATE control SET repairs='on'`)
			r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,command,exit_code,pass,output) SELECT $1::bigint, id, 'cand'||$1, 'check', '1', 'look', 3, false, 'nothing there' FROM attempts WHERE job_id=$1`, n)
			return func() error { return c.repair(ctx, n, fmt.Sprint("cand", n)) }
		}},
		{"work on main fails its checks there, and repairs are off", "ready", "", func(a int64) func() error {
			r.sql(t, `UPDATE jobs SET built=true WHERE id=$1`, n)
			r.sql(t, `UPDATE control SET repairs='off'`)
			r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,command,exit_code,pass,output) SELECT $1::bigint, id, 'cand'||$1, 'check', '1', 'look', 3, false, 'nothing there' FROM attempts WHERE job_id=$1`, n)
			return func() error { return c.repair(ctx, n, fmt.Sprint("cand", n)) }
		}},
		{"the checks of work on main cannot run", "ready", "", func(a int64) func() error {
			r.sql(t, `UPDATE jobs SET built=true WHERE id=$1`, n)
			r.sql(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,command,exit_code,pass,output,unknown) SELECT $1::bigint, id, 'cand'||$1, 'check', '1', 'look', 127, false, 'no look', true FROM attempts WHERE job_id=$1`, n)
			return func() error { return c.repair(ctx, n, fmt.Sprint("cand", n)) }
		}},
		{"a build is lost", "building", "build", func(a int64) func() error {
			return func() error { return c.Lose(ctx, a, "pod disappeared") }
		}},
		{"a review is lost", "reviewing", "review", func(a int64) func() error {
			return func() error { return c.Lose(ctx, a, "pod disappeared") }
		}},
		{"one worker too many is lost", "reviewing", "review", func(a int64) func() error {
			r.sql(t, `UPDATE jobs SET losses=3 WHERE id=$1`, n)
			return func() error { return c.Lose(ctx, a, "pod disappeared") }
		}},
		{"a review finds nothing", "reviewing", "review", func(a int64) func() error {
			want("approve_pr")
			return func() error {
				return c.Accept(ctx, a, result(api.Result{Outcome: "ok", Subject: fmt.Sprint("head", n), Rows: []api.RowResult{{ID: "review", Pass: true}, {ID: "security", Pass: true}}}))
			}
		}},
		{"a review finds nothing, and there is something to tell", "reviewing", "review", func(a int64) func() error {
			words(n, "brief-changed", "An older text.")
			words(n, "brief-changed", "The brief changed.")
			words(n, "not-low-risk", "It is risky.")
			r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,live,outcome) VALUES (5000,'build',3,'base','pod-5000-3',false,'ok')`) // theirs, later
			r.sql(t, `UPDATE jobs SET checks=jsonb_build_array(jsonb_build_object('id','7','class','owner','run','','title','ask kim')) WHERE id=$1`, n)
			return reviewed(a)
		}},
		{"a review finds nothing in a later commit", "reviewing", "review", func(a int64) func() error {
			words(n, "not-low-risk", "It was risky.")
			r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,live,outcome) VALUES ($1::bigint,'build',3,'base','pod-'||$1||'-3',false,'ok')`, n)
			return reviewed(a)
		}},
		{"a review finds something", "reviewing", "review", func(a int64) func() error {
			return func() error {
				return c.Accept(ctx, a, result(api.Result{Outcome: "wrong", Detail: "no test", Subject: fmt.Sprint("head", n), Rows: []api.RowResult{{ID: "review"}, {ID: "security", Pass: true}}}))
			}
		}},
		{"the checks pass", "ready", "check", func(a int64) func() error {
			return func() error {
				return c.Accept(ctx, a, result(api.Result{Outcome: "ok", Subject: fmt.Sprint("cand", n), Rows: []api.RowResult{{ID: "1", Command: "look", Pass: true, Output: "seen", OutputSHA: "ab"}}}))
			}
		}},
		{"the checks pass, and the owner is to look", "ready", "check", func(a int64) func() error {
			return func() error {
				return c.Accept(ctx, a, result(api.Result{Outcome: "ok", Look: "They prove little.", Subject: fmt.Sprint("cand", n), Rows: []api.RowResult{{ID: "1", Command: "look", Pass: true}}}))
			}
		}},
		{"a check fails", "ready", "check", func(a int64) func() error {
			return func() error {
				return c.Accept(ctx, a, result(api.Result{Outcome: "wrong", Detail: "1: exit 3", Subject: fmt.Sprint("cand", n), Rows: []api.RowResult{{ID: "1", Command: "look", ExitCode: 3, Output: "nothing"}}}))
			}
		}},
		{"the owner approves", "ready", "", func(int64) func() error {
			r.sql(t, `UPDATE jobs SET approved_sha='', approved_by='' WHERE id=$1`, n)
			return func() error { return c.Approve(ctx, "ann", n, fmt.Sprint("head", n)) }
		}},
		{"the owner sends it back", "ready", "check", func(int64) func() error {
			want("approve_pr push claim")
			return func() error { return c.SendBack(ctx, "ann", n, fmt.Sprint("head", n), "Do it.") }
		}},
		{"the owner releases", "held", "", func(int64) func() error {
			return func() error { return c.Release(ctx, "ann", n) }
		}},
		{"the owner cancels", "reviewing", "review", func(int64) func() error {
			want("approve_pr push")
			return func() error { return c.Cancel(ctx, "ann", n) }
		}},
	} {
		n++
		// What the cases before have left would be work for a step that looks at all jobs.
		r.sql(t, `UPDATE jobs SET claimed=false, claim_at=now(), claim_after=now()+interval '1 day'`)
		do := tc.do(r.full(t, n, tc.state, tc.kind))
		got := trailing.ReplaceAllString(strings.ReplaceAll(strings.ReplaceAll(r.changes(t, n, do), sum, "of what was sent"), fmt.Sprint(n), "N"), "")
		if want := should[tc.name]; got != want {
			t.Errorf("## %s\n%s\nwant\n%s", tc.name, got, want)
		}
	}
}
