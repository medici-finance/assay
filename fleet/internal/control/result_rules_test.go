package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/testprog"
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
	for _, j := range []NewJob{{Key: " ", Brief: "x"}, {Key: "a"}, {Key: "a", Brief: "x", Checks: []api.Check{ck("", "x")}}} {
		if _, err := c.Submit(context.Background(), "kim", []NewJob{j}); err == nil {
			t.Errorf("%+v was taken", j)
		}
	}
	_, err := c.Submit(context.Background(), "kim", []NewJob{{Key: "a", Brief: "x"}, {Key: "b", Brief: "x", Gate: "model", Checks: []api.Check{ck("1", "look")}}})
	ok(t, err)
	r.expect(t, "jobs", "a human 3 real held, b model 3 real queued", `SELECT string_agg(concat_ws(' ',key,gate,max_tries,data_class,state),', ' ORDER BY key) FROM jobs`)
	set(t, c, "auto", 7, 100)
	r.expect(t, "on record", "1", `SELECT count(*)::text FROM events WHERE kind='settings' AND detail LIKE '%auto%'`)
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

// What an accepted result leaves of its job, and that sending it again is no error. Something that a person should look at takes the job to
// its owner, once for each commit, whatever they had approved; work that is on main already is not taken back.
func TestWhatAResultLeaves(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a")
	hash := strings.Repeat("a", 64)
	send := func(kind, subject string, res api.Result) {
		t.Helper()
		id := r.attempt(t, "a", kind, subject)
		if kind != "build" {
			res.Subject = subject
		}
		raw, err := json.Marshal(res)
		ok(t, err)
		ok(t, c.Accept(ctx, id, raw))
		ok(t, c.Accept(ctx, id, raw))
		if err := c.Accept(ctx, id, append(raw, ' ')); !errors.Is(err, ErrGone) {
			t.Errorf("another result of an attempt that is over: %v", err)
		}
	}
	const job = `SELECT concat_ws(' ',state,gate,losses,'<'||feedback||'>',approved_sha||approved_by) FROM jobs`
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data,at) VALUES (1,'head','before','','2020-01-01'), (1,'checkpoint','before','','2020-01-01')`)
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1, losses=3, feedback='do better'`, main)
	head, bundle := r.work(t, main, func(d string) { ok(t, os.WriteFile(filepath.Join(d, "new"), []byte("x"), 0o644)) })
	send("build", "", api.Result{Outcome: "ok", Head: head, Bundle: bundle})
	r.expect(t, "after the build", "publishing model 0 <> ", job)
	r.expect(t, "its commit", head, `SELECT head_sha FROM jobs`)
	if got := git(t, string(c.Mirror), "rev-parse", headRef(1)); got != head {
		t.Errorf("%s is %s, want %s", headRef(1), got, head)
	}
	r.expect(t, "saved", "head t t t", `SELECT string_agg(concat_ws(' ',kind,sha=$1,length(data)=$2,at>now()-interval '1 hour'),',') FROM bundles`, head, len(bundle))

	r.sql(t, `UPDATE jobs SET state='reviewing', losses=3, ready_at='2020-01-01'`)
	send("review", head, api.Result{Outcome: "ok", Rows: []api.RowResult{{ID: "review", Pass: true, OutputSHA: hash}, {ID: "security", Pass: true, OutputSHA: hash}}})
	r.expect(t, "after the review", "ready model 0 <> ", job)
	r.expect(t, "ready since", "true", `SELECT (ready_at>now()-interval '1 hour')::text FROM jobs`)

	odd := "odd"
	look := func(sha string) {
		t.Helper()
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,$1,'p',$2)`, sha, head)
		send("check", sha, api.Result{Outcome: "ok", Look: odd, Rows: []api.RowResult{{ID: "1", Command: "look", Pass: true, OutputSHA: hash}}})
	}
	approve := func() { t.Helper(); r.sql(t, `UPDATE jobs SET approved_sha='s', approved_by='kim'`) }
	approve()
	look("c1")
	r.expect(t, "something to look at", "ready human 0 <>  odd", `SELECT concat_ws(' ',state,gate,losses,'<'||feedback||'>',approved_sha||approved_by,reason) FROM jobs`)
	approve()
	look("c2")
	r.expect(t, "the same again", "ready human 0 <> skim", job)
	odd = "after 12 s"
	look("d1")
	r.expect(t, "another answer", "ready human 0 <> ", job)
	approve()
	odd = "after 7 s"
	look("d2")
	odd = "odd"
	look("d3")
	r.expect(t, "both known", "ready human 0 <> skim", job)
	r.sql(t, `UPDATE jobs SET looked_sha='', gate='model', built=true`)
	look("c3")
	r.expect(t, "on main already", "ready model 0 <> skim", job)
	r.sql(t, `UPDATE jobs SET built=false, state='held'`)
	look("c4")
	r.expect(t, "held meanwhile", "held model 0 <> skim", job)
	r.sql(t, `UPDATE jobs SET state='ready'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,'c5','p',$1)`, head)
	send("check", "c5", api.Result{Outcome: "wrong", Look: "odd", Rows: []api.RowResult{{ID: "1", Command: "look", ExitCode: 1, OutputSHA: hash}}})
	r.expect(t, "a check that failed asks the owner nothing", "ready model 0 <> skim", job)
}

// A bundle that the machine could not import is no bad result: the worker sends it again. One that is broken itself is.
func TestOnlyTheBundlesOwnFaultCounts(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1`, main)
	head, bundle := r.work(t, main, func(d string) { ok(t, os.WriteFile(filepath.Join(d, "new"), []byte("x"), 0o644)) })
	id := r.attempt(t, "a", "build", main)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'checkpoint',$1,$2)`, head, bundle)
	send := func(ctx context.Context, b []byte) map[string]error {
		raw, err := json.Marshal(api.Result{Outcome: "ok", Head: head, Bundle: b})
		ok(t, err)
		return map[string]error{"result": c.Accept(ctx, id, raw), "saved work": c.SaveCheckpoint(ctx, id, b)}
	}
	for what, err := range send(ctx, bundle[:len(bundle)-30]) {
		if !errors.Is(err, ErrBad) {
			t.Errorf("%s that is cut short: %v", what, err)
		}
	}
	mirror, bin := c.Mirror, t.TempDir()
	real, err := exec.LookPath("git")
	ok(t, err)
	path := os.Getenv("PATH")
	for what, does := range map[string]string{
		"full disk":   `echo "fatal: write error: No space left on device" >&2; exit 128`,
		"killed":      `kill -9 $$`,
		"locked":      `echo "error: cannot lock ref 'refs/x'" >&2; exit 1`,
		"no such git": "",
	} {
		// Git does as always until it is to take a bundle in.
		script := "#!/bin/sh\ncase \" $* \" in *\" fetch \"*) " + does + ";; esac\nexec " + real + " \"$@\"\n"
		ok(t, testprog.Write(filepath.Join(bin, "git"), []byte(script)))
		t.Setenv("PATH", bin+":"+path)
		if does == "" {
			t.Setenv("PATH", t.TempDir())
		}
		for kind, err := range send(ctx, bundle) {
			if err == nil || errors.Is(err, ErrBad) || errors.Is(err, ErrGone) {
				t.Errorf("%s, %s: %v", what, kind, err)
			}
		}
		if _, err := c.SpecFor(ctx, id); err == nil {
			t.Errorf("%s: saved work is given up", what)
		}
		t.Setenv("PATH", path)
	}
	empty, err := gitx.Init(ctx, filepath.Join(t.TempDir(), "m"))
	ok(t, err)
	c.Mirror = empty
	for kind, err := range send(ctx, bundle) {
		if err == nil || errors.Is(err, ErrBad) {
			t.Errorf("a mirror without the base, %s: %v", kind, err)
		}
	}
	for kind, err := range send(ctx, []byte("no bundle")) {
		if !errors.Is(err, ErrBad) {
			t.Errorf("no bundle at all, %s: %v", kind, err)
		}
	}
	c.Mirror = mirror
	r.expect(t, "the job", "building 0 0", `SELECT concat_ws(' ',state,tries,losses) FROM jobs`)
	if s, err := c.SpecFor(ctx, id); err != nil || !s.Checkpoint {
		t.Errorf("saved work afterwards: %v %v", s.Checkpoint, err)
	}
	for what, err := range send(ctx, bundle) {
		if err != nil && what == "result" {
			t.Error(err)
		}
	}
}
