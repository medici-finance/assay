package control

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// says sets what the forge answers about its required checks from now on, and lets the controller ask at once.
func (r *rig) says(t *testing.T, waits, failed string, err error) {
	t.Helper()
	c := forge.Checks{By: "GitHub"}
	if waits != "" {
		c.Waits = strings.Split(waits, ", ")
	}
	if failed != "" {
		c.Failed = []string{failed}
	}
	r.forge.mu.Lock()
	r.forge.demand = func(context.Context, string, int) (forge.Checks, error) { return c, err }
	r.forge.mu.Unlock()
	r.sql(t, `UPDATE jobs SET forge_at=forge_at-interval '1 day'`)
}

func (r *rig) asked() int {
	r.forge.mu.Lock()
	defer r.forge.mu.Unlock()
	n := r.forge.demands
	r.forge.demands = 0
	return n
}

const stateAndWhy = `SELECT state||': '||reason FROM jobs WHERE key='a'`

// A job whose commit lacks a check that the forge requires stays where it is, says which, and holds up nobody else. Once they have passed it goes on.
func TestWaitsForTheForgesChecks(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	head := r.ready(t, c, "a", main, "a", "x")
	r.sql(t, `UPDATE jobs SET pr=7`)
	r.forge.demand = func(_ context.Context, sha string, n int) (forge.Checks, error) {
		if sha == head {
			if n != 7 {
				t.Errorf("asked about pull request %d", n)
			}
			return forge.Checks{By: "GitHub", Waits: []string{"leak-sweep", "build-test (not started)"}}, nil
		}
		return forge.Checks{By: "GitHub"}, nil
	}
	r.ready(t, c, "b", main, "b", "x")
	r.train(t, c)
	r.expect(t, "while they are open", "ready: Waits for GitHub's checks: leak-sweep, build-test (not started)", stateAndWhy)
	r.expect(t, "the line", "b on main", `SELECT $1::text`, r.line(t))
	r.expect(t, "tries", "0", `SELECT tries::text FROM jobs WHERE key='a'`)
	r.says(t, "", "", nil)
	r.train(t, c)
	r.expect(t, "once they passed", "ready: ", stateAndWhy)
	r.expect(t, "the line", "b on main, a on b", `SELECT $1::text`, r.line(t))
}

// A failed one is a failed check of the work: it is built again, told what failed and where to read it, and that is a try.
func TestSentBackByTheForgesChecks(t *testing.T) {
	for _, before := range []bool{true, false} { // before the line, or right before the push
		r, c := trainRig(t)
		main := r.head(t)
		r.ready(t, c, "a", main, "a", "x")
		if !before {
			r.train(t, c)
			r.verdict(t, "a", "pass")
			r.train(t, c)
			r.expect(t, "before the push", "landing", `SELECT state FROM jobs`)
		}
		r.says(t, "leak-sweep", "changelog: failure, https://ci.invalid/1", nil)
		if r.train(t, c); !before {
			r.act(t, c)
		}
		const why = "GitHub's required checks failed on commit "
		r.expect(t, "sent back", "queued 1 true true", `SELECT state||' '||tries||' '||starts_with(feedback,$1)||' '||(strpos(feedback,'- changelog: failure, https://ci.invalid/1')>0) FROM jobs`, why)
		r.expect(t, "in its history", "ready queued checks true", `SELECT from_state||' '||to_state||' '||actor||' '||starts_with(detail,$1) FROM events WHERE kind='state' ORDER BY id DESC LIMIT 1`, why)
		if n := r.count(t, `SELECT count(*) FROM candidates WHERE verdict<>'stale'`); n != 0 || r.head(t) != main {
			t.Errorf("%d candidates are left, main is %s", n, r.head(t))
		}
		r.sql(t, `DELETE FROM candidates`)
		r.sql(t, `UPDATE jobs SET state='ready', tries=2`)
		r.train(t, c)
		r.expect(t, "at the last try", "failed", `SELECT state FROM jobs`)
	}
}

// What cannot be read has not passed, and the owner reads why.
func TestForgesChecksThatCannotBeRead(t *testing.T) {
	r, c := trainRig(t)
	r.ready(t, c, "a", r.head(t), "a", "x")
	r.says(t, "", "", errors.New("GET /x: forge answered 502"))
	r.train(t, c)
	const cannot = "ready: Does not land: what the forge requires could not be read. "
	r.expect(t, "an answer that is lost", cannot+"GET /x: forge answered 502", stateAndWhy)
	r.says(t, "", "", fmt.Errorf("%w: forge answered 403: Resource not accessible by integration", forge.ErrRefused))
	r.train(t, c)
	r.expect(t, "no permission", cannot+"refused by forge: forge answered 403: Resource not accessible by integration. The account that lands may lack a permission: SETUP.md names those it needs", stateAndWhy)
	r.expect(t, "candidates", "", `SELECT $1::text`, r.line(t))

	// A pause that the forge asks for is kept by everything.
	r.says(t, "", "", forge.RateLimited{After: time.Hour})
	r.train(t, c)
	r.asked()
	r.says(t, "", "", nil)
	r.train(t, c)
	if n := r.asked(); n != 0 {
		t.Errorf("asked %d times during the pause", n)
	}
	r.expect(t, "during the pause", cannot+"rate limited for 1h0m0s", stateAndWhy)
	c.pauseTo = time.Time{}
	r.train(t, c)
	r.expect(t, "after it", "a on main", `SELECT $1::text`, r.line(t))
}

// They are read once more right before the push: a check may have been run again since. The candidate stays good, so nothing is checked twice.
func TestForgesChecksRightBeforeThePush(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.ready(t, c, "a", main, "a", "x")
	r.train(t, c)
	r.verdict(t, "a", "pass")
	for _, x := range []struct {
		waits string
		err   error
		says  string
	}{
		{"leak-sweep", nil, "ready: Waits for GitHub's checks: leak-sweep"},
		{"", errors.New("connection reset"), "ready: Does not land: what the forge requires could not be read. connection reset"},
		{"", fmt.Errorf("%w: 403", forge.ErrRefused), "ready: Does not land: what the forge requires could not be read. refused by forge: 403. The account that lands may lack a permission: SETUP.md names those it needs"},
		{"", fmt.Errorf("%w: a word that means something else here", forge.ErrMoved), "ready: Does not land: what the forge requires could not be read. ref moved: a word that means something else here"},
	} {
		r.says(t, "", "", nil)
		r.train(t, c)
		r.expect(t, "allowed", "landing", `SELECT state FROM jobs`)
		r.says(t, x.waits, "", x.err)
		r.act(t, c)
		r.expect(t, "not any more", x.says, stateAndWhy)
		r.train(t, c)
		r.expect(t, "and still not", x.says, stateAndWhy)
		if r.head(t) != main {
			t.Fatal("it landed")
		}
		r.expect(t, "the candidate", "a on main pass", `SELECT $1::text`, r.line(t))
	}
	r.says(t, "", "", nil)
	r.train(t, c)
	r.act(t, c)
	r.expect(t, "in the end", "done", `SELECT state FROM jobs`)
	r.expect(t, "candidates made", "1", `SELECT count(*)::text FROM candidates`)

	// Main is the truth: what has landed is done, whatever its checks say now.
	r.ready(t, c, "b", main, "b", "x")
	r.train(t, c)
	r.verdict(t, "b", "pass")
	r.train(t, c)
	_, err := c.write(context.Background(), r.wanted(t, 2, "land")) // and the answer is lost
	ok(t, err)
	r.says(t, "leak-sweep", "", nil)
	r.act(t, c)
	r.expect(t, "landed already", "done", `SELECT state FROM jobs WHERE key='b'`)
}

// A pause before the push leaves the landing where it is.
func TestPauseRightBeforeThePush(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.ready(t, c, "a", main, "a", "x")
	r.train(t, c)
	r.verdict(t, "a", "pass")
	r.train(t, c)
	r.says(t, "", "", forge.RateLimited{After: time.Hour})
	r.act(t, c)
	r.expect(t, "meanwhile", "landing wanted", `SELECT j.state||' '||e.state FROM jobs j JOIN effects e ON e.job_id=j.id AND e.kind='land'`)
	if r.head(t) != main || !time.Now().Before(c.pauseTo) {
		t.Error("no pause")
	}
}

// One that never starts is shown to the owner after an hour, and is still looked at. A new commit starts anew.
func TestForgesChecksThatNeverCome(t *testing.T) {
	r, c := trainRig(t)
	r.ready(t, c, "a", r.head(t), "a", "x")
	const q = `SELECT (` + Overdue + `)::text FROM jobs`
	r.expect(t, "at first", "false", q)
	r.says(t, "leak-sweep (not started)", "", nil)
	r.train(t, c)
	r.expect(t, "a moment later", "false", q)
	r.sql(t, `UPDATE jobs SET forge_since=now()-interval '61 minutes'`)
	r.says(t, "", "", errors.New("connection reset")) // no better
	r.train(t, c)
	r.expect(t, "after an hour", "true", q)
	r.says(t, "", "", nil)
	r.train(t, c)
	r.expect(t, "when it passed", "false", q)

	r.says(t, "leak-sweep", "", nil)
	r.sql(t, `UPDATE jobs SET forge_ok=false, forge_since=now()-interval '1 day'`)
	r.expect(t, "overdue", "true", q)
	r.sql(t, `UPDATE jobs SET head_sha=base_sha`)
	r.train(t, c)
	r.expect(t, "another commit", "false", q)
	r.sql(t, `UPDATE jobs SET state='held', forge_since=now()-interval '1 day'`)
	r.expect(t, "held anyway", "false", q)
	ok(t, c.Release(context.Background(), "kim", 1))
	r.sql(t, `UPDATE jobs SET state='ready'`)
	r.train(t, c)
	r.expect(t, "let go on", "false", q)
}

// The forge is asked about a job that could land, then every half minute, and ever less often the longer it takes. Nobody else causes a read.
func TestForgeIsNotAskedForNothing(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.train(t, c)
	head := r.ready(t, c, "a", r.head(t), "a", "x")
	set(t, c, "approve", 10, 100000)
	reads := func(what string, want int) {
		t.Helper()
		if r.train(t, c); r.asked() != want {
			t.Errorf("%s: not %d reads", what, want)
		}
	}
	r.forge.demand = func(context.Context, string, int) (forge.Checks, error) {
		return forge.Checks{By: "GitHub", Waits: []string{"x"}}, nil
	}
	reads("nobody approved it", 0)
	ok(t, c.Approve(ctx, "kim", 1, head))
	r.sql(t, `UPDATE control SET stopped=true`)
	reads("during a stop", 0)
	r.sql(t, `UPDATE control SET stopped=false`)
	for _, s := range []string{"held", "queued", "reviewing", "failed", "cancelled"} {
		r.sql(t, `UPDATE jobs SET state=$1`, s)
		reads(s, 0)
	}
	r.sql(t, `UPDATE jobs SET state='ready', built=true`)
	reads("its work is on main already", 0)
	r.sql(t, `UPDATE jobs SET built=false`)
	reads("approved", 1)
	reads("a moment later", 0)
	r.sql(t, `UPDATE jobs SET forge_at=now()-interval '31 seconds'`)
	reads("after half a minute", 1)
	r.sql(t, `UPDATE jobs SET forge_at=now()-interval '5 minutes', forge_since=now()-interval '1 hour'`)
	reads("after an hour, five minutes later", 0)
	r.sql(t, `UPDATE jobs SET forge_at=now()-interval '7 minutes'`)
	reads("two more", 1)
	r.sql(t, `UPDATE jobs SET forge_at=now()-interval '11 minutes', forge_since=now()-interval '9 days'`)
	reads("after days", 1)
	r.says(t, "", "", nil)
	reads("when they pass", 1)
	r.sql(t, `UPDATE jobs SET forge_at=now()-interval '1 day'`)
	reads("after that", 0)
}

// The database, the mirror and the stop never wait for the forge.
func TestNothingWaitsForTheForgesAnswer(t *testing.T) {
	r, c := trainRig(t)
	r.ready(t, c, "a", r.head(t), "a", "x")
	free := func(ctx context.Context, _ string, _ int) (forge.Checks, error) {
		if !c.git.TryLock() {
			t.Error("the mirror is locked")
		} else {
			c.git.Unlock()
		}
		if _, err := r.db.Exec(ctx, `SELECT 1 FROM jobs, control FOR UPDATE NOWAIT`); err != nil {
			t.Error(err)
		}
		return forge.Checks{}, nil
	}
	r.forge.demand = free
	r.train(t, c)
	r.verdict(t, "a", "pass")
	r.train(t, c)

	began := make(chan struct{}, 1)
	hang := func(ctx context.Context, _ string, _ int) (forge.Checks, error) {
		began <- struct{}{}
		<-ctx.Done()
		return forge.Checks{}, ctx.Err()
	}
	stopped := func(what string, step func()) {
		t.Helper()
		done := make(chan struct{})
		go func() { defer close(done); step() }()
		select {
		case <-began:
		case <-done:
			t.Fatal(what + ": the forge was not asked")
		}
		c.Halt(true)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal(what + ": the stop waits for the forge")
		}
		c.Halt(false)
	}
	r.forge.demand = func(ctx context.Context, sha string, n int) (forge.Checks, error) {
		_, _ = free(ctx, sha, n)
		return hang(ctx, sha, n)
	}
	stopped("before the push", func() { r.act(t, c) })
	r.expect(t, "it goes on after the stop", "landing wanted", `SELECT j.state||' '||e.state FROM jobs j JOIN effects e ON e.job_id=j.id AND e.kind='land'`)
	r.ready(t, c, "b", r.head(t), "b", "x")
	stopped("in the line", func() { r.train(t, c) })
	r.expect(t, "a stop is no trouble of the forge", "ready: ", `SELECT state||': '||reason FROM jobs WHERE key='b'`)
}

// A whole run against the fake GitHub: one job lacks a check for a while, one fails its first time, and main never holds a commit without them.
func TestWholeRunWithRequiredChecks(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(r.dir, "hub")
	if _, err := fakes.SeedRepo(dir, "o/r", r.forge.dir, "main"); err != nil {
		t.Fatal(err)
	}
	hub, err := fakes.NewForge(dir, "tok")
	ok(t, err)
	srv := httptest.NewServer(hub)
	defer srv.Close()
	needs := fakes.Checks{Needs: []fakes.Need{{Context: "sweep", App: 5}, {Context: "test", App: 6}, {Context: "old", Classic: true}}}
	hub.SetChecks("o/r", needs)
	c := r.still(t)
	c.Forge, err = forge.New(forge.Site{Kind: forge.GitHub, API: srv.URL, Git: srv.URL, Repo: "o/r"}, forge.StaticToken("tok"))
	ok(t, err)
	set(t, c, "auto", 10, 100000)
	r.submit(t, c, 2)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	defer func() { cancel(); <-done }()
	soon := func(what, want, q string, args ...any) {
		t.Helper()
		var got string
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			// The controller would look again only after half a minute.
			r.sql(t, `UPDATE jobs SET forge_at=forge_at-interval '1 hour' WHERE state='ready'`)
			if got = r.text(t, q, args...); got == want {
				return
			}
		}
		r.dump(t)
		t.Fatalf("%s: %q, not %q", what, got, want)
	}
	soon("nothing has started", "ready: Waits for GitHub's checks: sweep (not started), test (not started), old (not started)|ready: Waits for GitHub's checks: sweep (not started), test (not started), old (not started)",
		`SELECT string_agg(state||': '||reason,'|' ORDER BY key) FROM jobs`)
	first, second := r.text(t, `SELECT head_sha FROM jobs WHERE key='s/0'`), r.text(t, `SELECT head_sha FROM jobs WHERE key='s/1'`)
	id := 0
	run := func(sha, name string, app int, end string) {
		id++
		needs.Runs = append(needs.Runs, fakes.CheckRun{ID: id, Name: name, App: app, HeadSHA: sha, Status: map[bool]string{true: "completed", false: "in_progress"}[end != ""], Conclusion: end, URL: "https://ci.invalid/run"})
	}
	pass := func(sha string) {
		run(sha, "test", 6, "success")
		run(sha, "old", 6, "neutral")
		id++
		needs.Statuses = append(needs.Statuses, fakes.Status{ID: id, SHA: sha, Context: "sweep", State: "success", App: 5})
	}
	pass(first)
	run(second, "test", 6, "failure")
	hub.SetChecks("o/r", needs)
	soon("one lands, one is built again", "done 0, true 1", `SELECT (SELECT state||' '||tries FROM jobs WHERE key='s/0')||', '||(SELECT (head_sha<>$1)||' '||tries FROM jobs WHERE key='s/1')`, second)
	soon("and waits with its new commit", "ready: Waits for GitHub's checks: sweep (not started), test (not started), old (not started)", `SELECT state||': '||reason FROM jobs WHERE key='s/1' AND head_sha<>$1 UNION ALL SELECT '' LIMIT 1`, second)
	pass(r.text(t, `SELECT head_sha FROM jobs WHERE key='s/1'`))
	hub.SetChecks("o/r", needs)
	soon("both have landed", "done, done", `SELECT string_agg(state,', ') FROM jobs`)
}
