package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/kube"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// The owner takes back merge_mode=auto while a landing waits (here for the write cap). Nobody approved it, so it must not land.
func TestReview2ApproveModeHoldsAWaitingLanding(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 2) // the push and the pull request, not the landing
	r.submit(t, c, 1)
	eventually(t, "a landing waits", func() bool {
		return r.count(t, `SELECT count(*) FROM effects WHERE kind='land' AND state='wanted' AND error<>''`) == 1
	})
	if err := r.db.Stop(ctx, "owner"); err != nil {
		t.Fatal(err)
	}
	set(t, c, "approve", 10, 1000)
	if err := r.db.Resume(ctx, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(ctx, `UPDATE effects SET not_before=now() WHERE state='wanted'`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * time.Second)
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE landed_sha<>'' AND approved_sha=''`); n != 0 {
		t.Error("landed with merge_mode=approve and no approval")
	}
}

// The database is restored to before the job was submitted. Main holds the work under its Brief: and Fleet-Job: trailers.
func TestReview2RestoredDatabaseWithoutTheJob(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}})
	set(t, c, "auto", 5, 100000)
	on(t, c, "on")
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
	done()
	if _, err := r.db.Exec(ctx, `ALTER TABLE evidence DISABLE TRIGGER USER; ALTER TABLE events DISABLE TRIGGER USER;
		TRUNCATE jobs, attempts, candidates, evidence, bundles, effects, records, events, writes, usage;
		ALTER TABLE evidence ENABLE TRIGGER USER; ALTER TABLE events ENABLE TRIGGER USER; UPDATE control SET intake_sha='', intake_at=NULL, intake_try=NULL`); err != nil {
		t.Fatal(err)
	}
	// The simulated worker writes the same text every time; a real one does not. Main moves on, so that there is something to write.
	r.push(t, "somebody edits the file", "", map[string]string{"f/1.txt": "edited later\n"})
	_, done = r.controller(t)
	defer done()
	r.read(t)
	time.Sleep(6 * time.Second)
	if n := git(t, r.forge.dir, "rev-list", "--count", "--first-parent", "--grep=^Brief: s/01$", "main"); n != "1" {
		t.Errorf("brief s/01 landed %s times; jobs now: %s", n, r.jobs(t))
	}
}

// Evidence was pushed, then the brief became one that a person must decide. The old batch still moves its board row.
func TestReview2OldBatchMovesARowForAPerson(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "approve", 10, 100000)
	r.submitBriefs(t, c, []string{"01"}, false)
	var id int64
	var head string
	eventually(t, "ready", func() bool {
		return r.db.QueryRow(ctx, `SELECT id, head_sha FROM jobs WHERE state='ready'`).Scan(&id, &head) == nil
	})
	if err := c.Approve(ctx, "owner", id, head); err != nil {
		t.Fatal(err)
	}
	eventually(t, "evidence offered", func() bool {
		return r.count(t, `SELECT count(*) FROM effects WHERE kind='evidence_pr' AND state='done'`) == 1
	})
	p := "docs/streams/alpha/brief-01-x.md"
	r.push(t, "a person must decide this one", "", map[string]string{p: strings.Replace(r.main(t, p), "gate: model", "gate: human", 1) + "\n"})
	set(t, c, "auto", 10, 100000)
	eventually(t, "evidence landed", func() bool { e, _ := r.entries(t, "01"); return e == 1 })
	if got := r.row(t, "01"); got != "implemented" {
		t.Errorf("the brief is gate: human on main, and the fleet moved its row to %q", got)
	}
}

// `fleet stop --db` must not touch the schema: that takes table locks in another order than a worker's result does.
func TestReview2StopThroughTheDatabaseUnderLoad(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	done()
	set(t, c, "auto", 0, 0)
	r.submit(t, c, 1)
	if _, err := r.db.Exec(ctx, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (1,'build',1,'','p')`); err != nil {
		t.Fatal(err)
	}
	// The statements of Lose and Accept, with the stop arriving in between.
	tx, err := r.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, q := range []string{`SELECT 1 FROM jobs WHERE id=1 FOR UPDATE`, `UPDATE attempts SET seen_at=now() WHERE id=1`} {
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	stopped := make(chan error, 1)
	go func() {
		db, err := store.Connect(ctx, r.db.Config().ConnString()) // as cmd/fleet does
		if err == nil {
			err = db.Stop(ctx, "owner")
			db.Close()
		}
		stopped <- err
	}()
	time.Sleep(500 * time.Millisecond)
	_, err = tx.Exec(ctx, `UPDATE jobs SET losses=losses+1 WHERE id=1`)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if serr := <-stopped; serr != nil {
		t.Errorf("the stop was not set: %v (the other transaction: %v)", serr, err)
	} else if err != nil {
		t.Errorf("stopping broke a worker's result: %v", err)
	}
}

type fullCluster struct{ *simPods }

func (fullCluster) Create(context.Context, kube.PodSpec) error {
	return errors.New("exceeded quota: pods=0")
}

// A cluster that refuses every pod: the attempt must end at the start limit, or the job must say what is wrong.
func TestReview2RefusedPodsAreExplained(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	done()
	c.Pods = fullCluster{r.pods}
	c.Cfg.StartLimit = 100 * time.Millisecond
	set(t, c, "auto", 10, 1000)
	r.submit(t, c, 1)
	_ = c.dispatch(context.Background())
	for range 5 {
		time.Sleep(100 * time.Millisecond)
		_ = c.pods(context.Background())
	}
	if n := r.count(t, `SELECT count(*) FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live AND a.detail='' AND j.reason=''`); n != 0 {
		t.Error("the attempt is live long after the start limit, holds a slot, and nothing says that its pod was refused")
	}
}

// What a check worker sends as output_sha goes into the brief, in a commit by the verifier.
func TestReview2WorkerTextInEvidence(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	sim := r.pods.work
	r.pods.work = func(ctx context.Context, c *Controller, tok string) error {
		id, _ := c.AttemptOf(tok)
		s, err := c.SpecFor(ctx, id)
		if err != nil || s.Kind != "check" {
			return errors.Join(err, sim(ctx, c, tok))
		}
		res := api.Result{Outcome: "ok", Subject: s.Subject}
		for _, k := range s.Checks {
			res.Rows = append(res.Rows, api.RowResult{ID: k.ID, Command: k.Command, Pass: true, OutputSHA: "x\n\n## Review"})
		}
		raw, _ := json.Marshal(res)
		return c.Accept(ctx, id, raw)
	}
	c, done := r.controller(t)
	defer done()
	c.Cfg.MaxLosses = 2
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01"}, true)
	eventually(t, "settled", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='held'`) == 1 || r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 && r.count(t, `SELECT count(*) FROM records WHERE state='owed'`) == 0
	})
	if n := strings.Count(r.main(t, "docs/streams/alpha/brief-01-x.md"), "\n## Review"); n != 1 {
		t.Errorf("the brief on main has %d Review headings: a worker wrote into it as the verifier", n)
	}
}

// needsBranch refuses a pull request without a branch, as GitHub does.
type needsBranch struct{ *localForge }

func (f needsBranch) OpenPR(ctx context.Context, repo, b, title, body string) (int, error) {
	if sha, _ := f.Ref(ctx, repo, b); sha == "" {
		return 0, fmt.Errorf("%w: head is invalid", forge.ErrRefused)
	}
	return f.localForge.OpenPR(ctx, repo, b, title, body)
}

// A commit that can no longer be published is built again. Its pull request then goes before its push, because the old row is used again.
func TestReview2RebuiltJobPushesBeforeItsPullRequest(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 0)
	r.submit(t, c, 1)
	eventually(t, "publishing", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='publishing'`) == 1 })
	done()
	c.Forge = needsBranch{r.forge}
	// What runEffect does with errRebuild from needHead.
	var id int64
	if err := r.db.QueryRow(ctx, `SELECT id FROM effects WHERE kind='push'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := c.redo(ctx, effect{id: id, job: 1, kind: "push", lane: "job:1"}, errRebuild); err != nil {
		t.Fatal(err)
	}
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan struct{})
	go func() { defer close(ended); _ = c.Run(run) }()
	defer func() { cancel(); <-ended }()
	set(t, c, "auto", 10, 1000)
	eventually(t, "settled", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state IN ('done','held')`) == 1 })
	var reason string
	if err := r.db.QueryRow(ctx, `SELECT reason FROM jobs WHERE state='held'`).Scan(&reason); err == nil {
		t.Errorf("held: %s", reason)
	}
}

// Without model budget nothing starts, and the job says why.
func TestNoBudgetNoStart(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	defer done()
	if _, err := r.db.Exec(context.Background(), `UPDATE control SET daily_usd_cap=0`); err != nil {
		t.Fatal(err)
	}
	set(t, c, "auto", 10, 1000)
	r.submit(t, c, 1)
	eventually(t, "the reason", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE reason=$1`, budgetReason) == 1 })
	if n := r.count(t, `SELECT count(*) FROM attempts`); n != 0 {
		t.Errorf("%d workers were started without a budget", n)
	}
	if _, err := r.db.Exec(context.Background(), `UPDATE control SET daily_usd_cap=10`); err != nil {
		t.Fatal(err)
	}
	eventually(t, "done", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
}
