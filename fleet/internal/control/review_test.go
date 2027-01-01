package control

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

type slowForge struct {
	*localForge
	gate chan struct{}
	hit  chan struct{}
}

func (f slowForge) Fetch(ctx context.Context, d, r string) (string, error) {
	select {
	case f.hit <- struct{}{}:
	default:
	}
	select {
	case <-f.gate:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return f.localForge.Fetch(ctx, d, r)
}

// The stop must not wait for the forge.
func TestReviewStopWhileFetchHangs(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	done()
	f := slowForge{r.forge, make(chan struct{}), make(chan struct{}, 1)}
	c.Forge = f
	set(t, c, "auto", 10, 1000)
	r.submit(t, c, 1)
	ended := make(chan struct{})
	defer func() { <-ended }()
	go func() { defer close(ended); _ = c.dispatch(context.Background()) }()
	defer close(f.gate)
	select {
	case <-f.hit:
	case <-time.After(patience):
		t.Fatal("main was not fetched")
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	if err := r.db.Stop(ctx, "test"); err != nil { // the forge answers only after this
		t.Fatalf("the stop waited for the forge: %v", err)
	}
}

// A build merges newer main into its history while keeping the old tree: base..head looks harmless, the landing reverts main.
func TestReviewHiddenRevert(t *testing.T) {
	r := newRig(t)
	sim := r.pods.work
	seed := filepath.Join(r.dir, "seed")
	r.pods.work = func(ctx context.Context, c *Controller, tok string) error {
		id, _ := c.AttemptOf(tok)
		s, err := c.SpecFor(ctx, id)
		if err != nil {
			return err
		}
		if s.Kind != "build" {
			return sim(ctx, c, tok)
		}
		// meanwhile the owner changes a protected file on main
		_ = os.MkdirAll(filepath.Join(seed, ".github"), 0o755)
		_ = os.WriteFile(filepath.Join(seed, ".github", "ci.yml"), []byte("guard\n"), 0o644)
		git(t, seed, "add", ".")
		git(t, seed, "commit", "--allow-empty", "-qm", "guard")
		git(t, seed, "push", "-q", r.forge.dir, "main")
		d := filepath.Join(r.dir, "evil"+strconv.FormatInt(id, 10))
		git(t, r.dir, "clone", "-q", r.forge.dir, d)
		git(t, d, "checkout", "-q", "--detach", s.Subject)
		_ = os.MkdirAll(filepath.Join(d, "f"), 0o755)
		_ = os.WriteFile(filepath.Join(d, "f/0.txt"), []byte("good 0"), 0o644)
		git(t, d, "add", ".")
		git(t, d, "commit", "-qm", "x")
		tree := git(t, d, "rev-parse", "HEAD^{tree}")
		h := git(t, d, "commit-tree", tree, "-p", s.Subject, "-p", "origin/main", "-m", "0")
		git(t, d, "branch", "result", h)
		git(t, d, "bundle", "create", "-q", "b", s.Subject+"..result")
		b, _ := os.ReadFile(filepath.Join(d, "b"))
		raw, _ := json.Marshal(api.Result{Outcome: "ok", Head: h, Bundle: b})
		return c.Accept(ctx, id, raw)
	}
	c, done := r.controller(t)
	defer done()
	c.Cfg.MaxLosses = 2
	c.Cfg.Protected = func(ch []string, _ string) string {
		for _, p := range ch {
			if strings.HasPrefix(p, ".github") {
				return p
			}
		}
		return ""
	}
	set(t, c, "auto", 10, 1000)
	r.submit(t, c, 1)
	eventually(t, "settled", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state IN ('done','held','failed')`) == 1
	})
	if n := r.count(t, `SELECT count(*) FROM candidates`); n != 0 {
		t.Errorf("%d candidates were made from a commit with two parents", n)
	}
	if r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 {
		if err := exec.Command("git", "-C", r.forge.dir, "cat-file", "-e", "main:.github/ci.yml").Run(); err != nil {
			t.Error("landed without the owner, and deleted .github/ci.yml from main")
		}
	}
}

// A landing whose candidate cannot be rebuilt (mirror lost, main rewritten / git upgraded) wedges its job and the train.
func TestReviewLandingWedge(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	set(t, c, "auto", 10, 0) // no writes
	r.submit(t, c, 2)
	eventually(t, "publishing", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='publishing'`) == 2 })
	// each job needs three before it can land: the push, the pull request and the approval. Five let one of them get that far, however they
	// take turns, and leave no room for both.
	set(t, c, "auto", 10, 5)
	eventually(t, "landing", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='landing'`) >= 1 })
	done()
	git(t, filepath.Join(r.dir, "seed"), "commit", "-q", "--amend", "-m", "rewritten")
	git(t, filepath.Join(r.dir, "seed"), "push", "-qf", r.forge.dir, "main")
	c, done = r.controller(t) // restarted: empty mirror
	defer done()
	set(t, c, "auto", 10, 100000)
	r.submit(t, c, 5)
	t.Cleanup(func() {
		rows, _ := r.db.Query(context.Background(), `SELECT j.state||' '||j.reason||' '||j.feedback||' '||coalesce((SELECT string_agg(e.kind||' '||e.state||' '||e.error,' | ') FROM effects e WHERE e.job_id=j.id),'') FROM jobs j`)
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			t.Log(s)
		}
	})
	eventually(t, "all done after the restart", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 5 })
}

// The database is restored to just before the candidate was recorded; main already has the job.
func TestReviewRestoredDatabase(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 1000)
	r.submit(t, c, 1)
	eventually(t, "done", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
	for _, q := range []string{`DELETE FROM candidates`, `DELETE FROM effects WHERE kind='land'`, `UPDATE jobs SET state='ready', landed_sha='', done_at=NULL`} {
		if _, err := r.db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "done again", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
	if n := git(t, r.forge.dir, "rev-list", "--count", "--first-parent", "--grep=^Fleet-Job: ", "main"); n != "1" {
		t.Errorf("landed %s times", n)
	}
}

// A stop ends a forge write that is on its way.
func TestStopCancelsWrites(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	defer done()
	ctx, allowed := context.WithCancel(context.Background())
	defer allowed()
	c.effectMu.Lock()
	c.go_ = ctx
	c.cancelGo = allowed
	c.effectMu.Unlock()
	if err := r.db.Stop(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(patience):
		t.Error("writes still allowed long after the stop")
	}
}

// A job cancelled while its pull request is being opened leaves none open.
func TestCancelDuringOpenPR(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 1000)
	r.submit(t, c, 1)
	eventually(t, "open_pr wanted", func() bool { return r.count(t, `SELECT count(*) FROM effects WHERE kind='open_pr'`) == 1 })
	_ = c.Cancel(ctx, "o", 1)
	eventually(t, "closed", func() bool {
		return r.count(t, `SELECT count(*) FROM effects WHERE state IN ('wanted','running')`) == 0
	})
	if r.count(t, `SELECT count(*) FROM jobs WHERE state='cancelled'`) == 1 && len(r.forge.prs) > 0 && r.count(t, `SELECT count(*) FROM effects WHERE kind='close_pr' AND state='done'`) == 0 {
		t.Error("the pull request stayed open")
	}
}

func TestWaitingJobSaysWhy(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 1000)
	if _, err := c.Submit(context.Background(), "test", []NewJob{{Key: "a", Title: "a", Brief: "x", Gate: "model", MaxTries: 1, DataClass: "fake", Checks: []api.Check{ck("1", "look")}, Depends: []string{"gone"}}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a reason", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE reason='Waits for gone (not submitted)'`) == 1
	})
}

func TestLongestChainStartsFirst(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	done()
	job := func(k string, deps ...string) NewJob {
		return NewJob{Key: k, Title: k, Brief: "x", Gate: "model", MaxTries: 1, DataClass: "fake", Checks: []api.Check{ck("1", "look")}, Depends: deps}
	}
	if _, err := c.Submit(context.Background(), "t", []NewJob{job("alone"), job("a"), job("b", "a"), job("c", "b"), job("x", "y"), job("y", "x")}); err != nil {
		t.Fatal(err)
	}
	if n := r.count(t, `SELECT chain FROM jobs WHERE key='a'`); n != 2 {
		t.Errorf("chain of a is %d, want 2", n)
	}
	set(t, c, "auto", 1, 1000)
	if err := c.dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.count(t, `SELECT count(*) FROM jobs WHERE key='a' AND state='building'`) != 1 {
		t.Error("a did not start first")
	}
}

func TestOnlySoManyStartAtOnce(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	done()
	r.pods.work = func(ctx context.Context, _ *Controller, _ string) error { <-ctx.Done(); return ctx.Err() } // never reports in
	c.Cfg.MaxStarting = 3
	set(t, c, "auto", 20, 1000)
	r.submit(t, c, 12)
	for _, want := range []int{3, 6} {
		if err := c.dispatch(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := r.count(t, `SELECT count(*) FROM attempts WHERE live`); n != want {
			t.Errorf("%d live, want %d", n, want)
		}
		if _, err := r.db.Exec(context.Background(), `UPDATE attempts SET running_at=now()`); err != nil {
			t.Fatal(err)
		}
	}
}
