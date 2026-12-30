package control

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/brief"
)

// newBoardRig has a repository with briefs in it: status by number; a number from 50 on needs a person.
func newBoardRig(t *testing.T, status map[string]string) *rig {
	r := newRig(t)
	r.forge.bodies = map[int]string{}
	r.reviewer = &Identity{Login: "reviewer-app[bot]", Forge: identity{r.forge, "reviewer-app[bot]"}}
	briefs := map[string]testBrief{}
	for n, s := range status {
		briefs[n] = testBrief{status: s, title: n, gate: map[bool]string{true: "human", false: "model"}[n >= "50"]}
	}
	r.push(t, "seed the board", "", streamFiles("alpha", "active", briefs))
	return r
}

// push commits files to main as somebody outside the fleet.
func (r *rig) push(t *testing.T, msg, merge string, files map[string]string) {
	t.Helper()
	d := filepath.Join(r.dir, "seed")
	git(t, d, "pull", "-q", "--ff-only", r.forge.dir, "main")
	if merge != "" {
		git(t, d, "fetch", "-q", r.forge.dir, merge)
		git(t, d, "merge", "-q", "--no-ff", "-m", msg, "FETCH_HEAD")
	}
	for p, text := range files {
		p = filepath.Join(d, p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if files != nil {
		git(t, d, "add", "-A")
		git(t, d, "commit", "-qm", msg)
	}
	git(t, d, "push", "-q", r.forge.dir, "main")
}

func (r *rig) submitBriefs(t *testing.T, c *Controller, nums []string, built bool) {
	t.Helper()
	board, err := brief.Read(context.Background(), r.forge.dir, "main", "o/r", nil)
	if err != nil {
		t.Fatal(err)
	}
	var jobs []NewJob
	for _, b := range board.Jobs() {
		if n := strings.TrimPrefix(b.Key, "alpha/"); slices.Contains(nums, n) {
			jobs = append(jobs, NewJob{Key: b.Key, Title: n, BriefPath: b.BriefPath, Brief: b.Brief, Gate: b.Gate, Checks: b.Checks, DataClass: "fake", Built: built})
		}
	}
	if len(jobs) != len(nums) {
		t.Fatalf("%d jobs of %v", len(jobs), nums)
	}
	if _, err := c.Submit(context.Background(), "test", jobs); err != nil {
		t.Fatal(err)
	}
}

// untouched: the fleet has written nothing into the briefs and their records, whatever it found.
func (r *rig) untouched(t *testing.T) {
	t.Helper()
	for _, l := range strings.Split(git(t, r.forge.dir, "log", "--format=%ae %s", "main", "--", "docs/streams"), "\n") {
		if !strings.HasPrefix(l, "t@localhost seed") {
			t.Errorf("docs/streams was changed by %q", l)
		}
	}
}

// What the fleet lands is work that statusgen sees as landed and not as verified: only a run that its own runner recorded counts there.
// The fleet itself takes its landing for done.
func TestLandingLeavesTheRecordToStatusgen(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "todo", "02": "todo"})
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01"}, false)
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 1 })
	r.untouched(t)
	board, err := brief.Read(context.Background(), r.forge.dir, "main", "o/r", nil)
	if err != nil {
		t.Fatal(err)
	}
	if j := board.Jobs()[0]; j.Key != "alpha/01" || j.Done != "" {
		t.Errorf("main holds no record of a run, and the brief counts as verified: %+v", j)
	} else if !j.Built && j.Hold == "" {
		t.Errorf("landed work would be handed out again: %+v", j)
	}
	if j := board.Jobs("alpha/01")[0]; j.Done == "" {
		t.Errorf("the fleet's own landing is not done: %+v", j)
	}
}

// agree approves every reviewed job as its owner, until n have landed.
func (r *rig) agree(t *testing.T, n int) {
	t.Helper()
	eventually(t, "landed", func() bool {
		r.sql(t, `UPDATE jobs SET approved_sha=head_sha, approved_by='kim' WHERE state='ready' AND gate='human'`)
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == n
	})
}

// Without a reviewer nothing is approved in its name; what is owed is written once it is there.
func TestNoIdentityNoApproval(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented"})
	w := r.reviewer
	r.reviewer = nil
	c, done := r.controller(t)
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01", "02"}, false)
	r.agree(t, 2)
	time.Sleep(1500 * time.Millisecond)
	if len(r.forge.reviews) != 0 {
		t.Fatal("something was approved without an identity for it")
	}
	if n := r.count(t, `SELECT count(*) FROM effects WHERE kind='approve_pr' AND state='wanted'`); n != 2 {
		t.Errorf("owed: %d approvals, want 2", n)
	}
	done()
	r.reviewer = w
	_, done = r.controller(t)
	defer done()
	eventually(t, "caught up", func() bool { return r.count(t, `SELECT count(*) FROM effects WHERE state='wanted'`) == 0 })
	if len(r.forge.reviews) != 2 {
		t.Errorf("%d reviews", len(r.forge.reviews))
	}
	r.untouched(t)
}

// A check that could not run is no failure of the work, and no pass: nothing is built again, and the owner is asked.
func TestRunWithoutAnAnswerIsNotRepaired(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	c, done := r.controller(t)
	defer done()
	r.noTool = true
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01"}, true)
	eventually(t, "held", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='held'`) == 1 })
	r.expect(t, "attempts", "check wrong", `SELECT string_agg(kind||' '||outcome,', ') FROM attempts`)
	r.expect(t, "evidence", "1 false true, 2 true false", `SELECT string_agg(row_id||' '||pass||' '||unknown,', ' ORDER BY row_id) FROM evidence`)
}

// Answers get lost, controllers are replaced and act twice, others push to main: every head is approved once, and
// the briefs stay as they are.
func TestChaosApprovesEveryHeadOnce(t *testing.T) {
	status := map[string]string{}
	var nums []string
	for i := 1; i <= 8; i++ {
		nums = append(nums, fmt.Sprintf("%02d", i))
		status[nums[i-1]] = "implemented"
	}
	r := newBoardRig(t, status)
	r.forge.lossy, r.forge.clash = 0.1, 0.1
	r.forge.outside = func() {
		d := filepath.Join(r.dir, fmt.Sprint("out", time.Now().UnixNano()))
		if exec.Command("git", "clone", "-q", r.forge.dir, d).Run() == nil {
			_ = exec.Command("git", "-C", d, "-c", "user.name=o", "-c", "user.email=o@localhost", "commit", "-q", "--allow-empty", "-m", "outside").Run()
			_ = exec.Command("git", "-C", d, "push", "-q", "origin", "main").Run()
		}
	}
	c, stop := r.controller(t)
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, nums, false)
	last, restarts := time.Now(), 0
	calm := last.Add(30 * time.Second)
	for end := time.Now().Add(2 * patience); r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done'`)+r.count(t, `SELECT count(*) FROM effects WHERE state='wanted'`) > 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			r.dump(t)
			t.Fatal("not finished")
		}
		if time.Since(last) > 2*time.Second && time.Now().Before(calm) {
			last, restarts = time.Now(), restarts+1
			old, prev := stop, c
			c, stop = r.controller(t)
			if restarts%2 == 0 {
				zctx, cancel := context.WithTimeout(context.Background(), time.Second)
				var wg sync.WaitGroup
				for zctx.Err() == nil {
					prev.Tick(zctx, &wg)
					sleep(zctx, 50*time.Millisecond)
				}
				cancel()
				wg.Wait()
			}
			old()
		}
	}
	stop()
	slices.Sort(r.forge.reviews)
	if n := len(slices.Compact(slices.Clone(r.forge.reviews))); n != len(r.forge.reviews) {
		t.Errorf("%d approvals of %d heads", len(r.forge.reviews), n)
	}
	r.untouched(t)
	t.Logf("%d restarts, %d writes", restarts, r.forge.writes)
}

// The stop halts approvals like every other write, and they count against the hourly cap.
func TestStopAndCapHoldForApprovals(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented", "04": "implemented"})
	w := r.reviewer
	r.reviewer = nil
	c, done := r.controller(t)
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01", "02", "04"}, false)
	r.agree(t, 3)
	if err := r.db.Stop(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	done()
	r.reviewer = w
	c, done = r.controller(t)
	defer done()
	quiet := func(why string, extra int) {
		t.Helper()
		before := r.count(t, `SELECT count(*) FROM writes`)
		set(t, c, "auto", 10, before+extra)
		if extra > 0 {
			if err := r.db.Resume(context.Background(), "test"); err != nil {
				t.Fatal(err)
			}
			eventually(t, why, func() bool { return r.count(t, `SELECT count(*) FROM writes`) == before+extra })
		}
		time.Sleep(1500 * time.Millisecond)
		if n := r.count(t, `SELECT count(*) FROM writes`); n != before+extra {
			t.Errorf("%s: %d writes, want %d", why, n-before, extra)
		}
	}
	quiet("stopped", 0)
	if len(r.forge.reviews) != 0 {
		t.Error("something was written after the stop")
	}
	quiet("room for two writes", 2)
	set(t, c, "auto", 10, 100000)
	if _, err := r.db.Exec(context.Background(), `UPDATE effects SET not_before=now() WHERE state='wanted'`); err != nil {
		t.Fatal(err)
	}
	eventually(t, "all written", func() bool {
		return r.count(t, `SELECT count(*) FROM effects WHERE state='wanted'`) == 0
	})
	if len(r.forge.reviews) != 3 {
		t.Errorf("%d reviews, want 3", len(r.forge.reviews))
	}
}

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
