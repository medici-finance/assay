//go:build linux

package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/testprog"
	"github.com/medici-finance/assay/statusgen/fact"
)

// inside is a worker of this very process, for one step at a time, with its directories made and a controller to talk to.
func inside(t *testing.T, c *controller) *worker {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "w")
	w := &worker{spec: c.spec, procs: procs{live: map[int]bool{}}, http: c.srv.Client(), over: func(error) {}, show: show{log: io.Discard},
		repo: filepath.Join(dir, "repo"), home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp"),
		cfg: Config{URL: c.srv.URL, Token: token, Dir: dir, Backoff: 10 * time.Millisecond}}
	w.cfg.defaults()
	if err := w.emptyDirs(); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *worker) sh(ctx context.Context, cmd string, limit time.Duration) (ran, error) {
	return w.procs.run(ctx, command{dir: w.repo, env: w.childEnv(), argv: []string{"bash", "-c", cmd}, timeout: limit})
}

func alive(pid string) bool {
	b, err := os.ReadFile("/proc/" + strings.TrimSpace(pid) + "/stat")
	return err == nil && !strings.Contains(string(b), ") Z ")
}

// soon waits for what must come, and fails when it does not.
func soon(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Minute); !f(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happened: " + what)
		}
	}
}

// Only a part of the output was kept, so nothing about the output is judged from it, whichever way it would go.
func TestPartOfTheOutputIsNoPass(t *testing.T) {
	r := ran{stdout: []byte("a"), output: []byte("a")}
	for _, want := range []string{"lines contains a", "output contains a", "stdout excludes b", "stdout == a", "lines >= 1"} {
		if got := judge(ck("1", "x", want), r, ""); got.result != fact.Unknown || !strings.Contains(got.why, "too large") || got.tells() {
			t.Errorf("%s: %+v", want, got)
		}
	}
	if got := judge(ck("1", "x"), r, ""); got.result != fact.Pass {
		t.Errorf("the exit alone is asked for, and it is known: %+v", got)
	}
}

// What a command prints is kept whole up to a limit; the hash is of everything.
func TestOutputOfACommand(t *testing.T) {
	c := &capture{sum: sha256.New()}
	most := 0
	for range 6 * captureLimit >> 20 {
		_, _ = c.Write(make([]byte, 1<<20))
		most = max(most, len(c.buf))
	}
	if most > 2*captureLimit {
		t.Errorf("%d bytes were held", most)
	}
	w := inside(t, newController(t, "check"))
	for _, n := range []int{captureLimit, captureLimit + 1, 3*captureLimit + 5} {
		r, err := w.sh(t.Context(), fmt.Sprintf("head -c %d /dev/zero; echo -n end >&2", n-3), time.Minute)
		sum := sha256.Sum256(append(make([]byte, n-3), "end"...))
		if err != nil || r.exit != 0 || r.complete != (n <= captureLimit) || len(r.output) > min(n, captureLimit) || len(r.output) < min(n, captureLimit-longWord) || !strings.HasSuffix(string(r.output[len(r.output)-3:]), "end") || r.sha != hex.EncodeToString(sum[:]) {
			t.Errorf("%d bytes: exit %d, complete %v, %d kept, %v", n, r.exit, r.complete, len(r.output), err)
		}
	}
}

// How a command can end, and that it takes everything with it that it started.
func TestEndOfACommand(t *testing.T) {
	w := inside(t, newController(t, "check"))
	ctx := t.Context()
	if r, err := w.sh(ctx, "kill -TERM $$", time.Minute); err != nil || r.exit != 143 || r.timedOut {
		t.Errorf("by a signal: %+v %v", r, err)
	}
	at := time.Now()
	r, err := w.sh(ctx, "echo $$; exec sleep 300", time.Second)
	if err != nil || !r.timedOut || time.Since(at) < time.Second || time.Since(at) > 9*time.Second || alive(string(r.output)) {
		t.Errorf("time limit: %+v %v after %s", r, err, time.Since(at))
	}
	r, err = w.sh(ctx, "sleep 300 & echo $!", time.Minute)
	if err != nil || r.exit != 0 || alive(string(r.output)) {
		t.Errorf("a child was left: %+v %v", r, err)
	}
	at = time.Now()
	r, err = w.sh(ctx, "(setsid sh -c 'touch ../up; exec sleep 70' &); while [ ! -e ../up ]; do sleep 0.01; done; echo hi", 2*time.Minute) // here nobody can find it, as the test is no init, and it holds the pipe
	if err != nil || string(r.output) != "hi\n" || time.Since(at) > time.Minute {
		t.Errorf("the pipe was held: %+v %v after %s", r, err, time.Since(at))
	}
	short, cancel := context.WithCancel(ctx)
	time.AfterFunc(200*time.Millisecond, cancel)
	at = time.Now()
	if r, err := w.sh(short, "sleep 300", 0); !errors.Is(err, errKilled) || time.Since(at) > time.Minute {
		t.Errorf("cancelled: %+v %v", r, err)
	}
	if _, err := w.sh(short, "touch late", 0); !errors.Is(err, errKilled) {
		t.Errorf("started after the end: %v", err)
	}
}

// The end of one command leaves the others alone; the end of the worker leaves none, and lets none start.
func TestCommandsSideBySide(t *testing.T) {
	w := inside(t, newController(t, "check"))
	ctx := t.Context()
	long := make(chan string, 1)
	pid := filepath.Join(w.cfg.Dir, "pid")
	go func() {
		r, err := w.sh(ctx, "echo $$ > ../pid; while [ ! -e ../go ]; do sleep 0.05; done; echo done", 0)
		long <- fmt.Sprint(string(r.output), r.exit, err)
	}()
	soon(t, "the long one runs", func() bool { b, _ := os.ReadFile(pid); return len(b) > 1 })
	for range 3 {
		if r, err := w.sh(ctx, "exit 3", 0); err != nil || r.exit != 3 {
			t.Fatal(r, err)
		}
	}
	_, _ = w.sh(ctx, "touch ../go", 0)
	if got := <-long; got != "done\n0 <nil>" {
		t.Errorf("a command beside it was hit: %q", got)
	}
	_ = os.Remove(pid)
	go func() {
		_, err := w.sh(ctx, "echo $$ > ../pid; sleep 300", 0)
		long <- fmt.Sprint(err)
	}()
	soon(t, "another one runs", func() bool { b, _ := os.ReadFile(pid); return len(b) > 1 })
	b, _ := os.ReadFile(pid)
	w.procs.killAll()
	if alive(string(b)) {
		t.Error("a command goes on after the end")
	}
	select {
	case <-long:
	case <-time.After(time.Minute):
		t.Fatal("a command outlives the end")
	}
	if _, err := w.sh(ctx, "touch ../late", 0); !errors.Is(err, errKilled) {
		t.Errorf("started after the end: %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.cfg.Dir, "late")); err == nil {
		t.Error("it ran")
	}
}

// Reaping orphans takes no exit status away from the commands.
func TestReapingKeepsExitStatuses(t *testing.T) {
	w := inside(t, newController(t, "check"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for range 4 {
		go w.procs.reap(ctx)
	}
	for i := range 60 {
		if r, err := w.sh(ctx, "sleep 0.02; exit "+strconv.Itoa(i%5), 0); err != nil || r.exit != i%5 {
			t.Fatalf("exit %d (%v), want %d", r.exit, err, i%5)
		}
	}
}

// answers is a controller that gives one prepared answer after another, then the last one for ever.
func answers(t *testing.T, list ...func(rw http.ResponseWriter, r *http.Request)) (*worker, *[]time.Time) {
	t.Helper()
	at := &[]time.Time{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		*at = append(*at, time.Now())
		list[min(len(*at), len(list))-1](rw, r)
	}))
	t.Cleanup(srv.Close)
	return &worker{cfg: Config{URL: srv.URL, Token: token, Backoff: 10 * time.Millisecond}, over: func(error) {}, http: srv.Client(), term: make(chan struct{}, 1)}, at
}

func status(code int) func(http.ResponseWriter, *http.Request) {
	return func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(code) }
}

// Which answers of the controller end the attempt, which are repeated, and which are final.
func TestAnswersOfTheController(t *testing.T) {
	for code, want := range map[int]string{200: "ok 1", 401: "over 1", 409: "over 1", 410: "over 1", 400: "refused 1", 403: "refused 1", 404: "refused 1", 422: "refused 1", 408: "ok 3", 429: "ok 3", 500: "ok 3", 503: "ok 3"} {
		w, at := answers(t, status(code), status(code), status(200))
		over := false
		w.over = func(err error) { over = errors.Is(err, ErrStopped) }
		err := w.retry(t.Context(), func() error {
			_, err := w.call(t.Context(), "POST", "/x", "", nil, time.Minute)
			return err
		})
		got := "refused"
		if errors.Is(err, ErrStopped) && over {
			got = "over"
		} else if err == nil && !over {
			got = "ok"
		}
		if got = fmt.Sprint(got, " ", len(*at)); got != want {
			t.Errorf("%d: %s, want %s (%v)", code, got, want, err)
		}
	}
}

// A pause that the controller asks for is kept, and is not the job's own time. Without one the waits grow.
func TestPausesBetweenRepeats(t *testing.T) {
	w, at := answers(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("retry-after", "0.5")
		rw.WriteHeader(429)
	}, status(200))
	waited := false
	n := 0
	call := func() error {
		if n++; n == 2 {
			waited = w.waiting.Load()
		}
		_, err := w.call(t.Context(), "POST", "/x", "", nil, time.Minute)
		return err
	}
	if err := w.retry(t.Context(), call); err != nil || (*at)[1].Sub((*at)[0]) < 450*time.Millisecond || !waited || w.waiting.Load() {
		t.Errorf("%v, pause %s, waiting %v then %v", err, (*at)[1].Sub((*at)[0]), waited, w.waiting.Load())
	}
	w, at = answers(t, status(500))
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	if err := w.retry(ctx, func() error { _, err := w.call(ctx, "POST", "/x", "", nil, time.Minute); return err }); err == nil || errors.Is(err, ErrStopped) || len(*at) > 25 {
		t.Errorf("%d tries, %v", len(*at), err)
	}
}

// The token goes to the controller only, wherever an answer points.
func TestTokenIsNotCarriedAway(t *testing.T) {
	c := newController(t, "check")
	taken := make(chan string, 9)
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { taken <- r.Header.Get("Authorization") }))
	defer thief.Close()
	front := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, thief.URL, http.StatusTemporaryRedirect)
	}))
	defer front.Close()
	c.env = []string{"FLEET_URL=" + front.URL}
	c.wait(c.start(), api.ExitAlone)
	if len(taken) != 0 {
		t.Errorf("followed a redirect, with %q", <-taken)
	}
}

// The lease runs from when a heartbeat was sent: the controller counts from its arrival, which is later.
func TestLeaseRunsFromTheSending(t *testing.T) {
	w, at := answers(t, func(rw http.ResponseWriter, _ *http.Request) {
		time.Sleep(3500 * time.Millisecond)
		_, _ = rw.Write([]byte("{}"))
	}, status(500))
	w.cfg.Beat = 20 * time.Millisecond
	w.lease.Store(int64(4 * time.Second))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	w.over = func(err error) {
		if !errors.Is(err, ErrStopped) {
			t.Error(err)
		}
		cancel()
	}
	w.heartbeat(ctx, time.Now())
	if d := time.Since((*at)[0]); d > 7*time.Second || d < 3900*time.Millisecond {
		t.Errorf("gave up %s after the last heartbeat that got through was sent, want 4 s", d)
	}
}

// A worker asks often enough to hear of a stop soon, and lets the controller hold the answer back.
func TestWorkerAsksAllTheTime(t *testing.T) {
	var c Config
	if c.defaults(); c.Beat > time.Second || c.Checkpoint > 5*time.Minute || c.Backoff <= 0 || c.StartWait < time.Minute || c.FirstWait != api.FirstContact {
		t.Errorf("%+v", c)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	waits := false
	w, _ := answers(t, func(rw http.ResponseWriter, r *http.Request) {
		waits = r.URL.Query().Has("wait")
		_, _ = rw.Write([]byte(`{"stop":true}`))
	})
	w.lease.Store(int64(time.Minute))
	w.heartbeat(ctx, time.Now())
	if !waits || ctx.Err() != nil {
		t.Errorf("may wait %v, %v", waits, ctx.Err())
	}
}

// Without an address, a token or a lease there is no work. A time limit that passes before the work can begin is not the job's fault.
func TestNoWorkWithoutALease(t *testing.T) {
	for _, e := range []string{"FLEET_URL=", "FLEET_TOKEN="} {
		c := newController(t, "check")
		c.env = []string{e}
		c.wait(c.start(), 1)
	}
	c := newController(t, "check")
	c.spec.LeaseSecs = 0
	c.spec.Checks = []api.Check{ck("1", "true")}
	c.wait(c.start(), 1)
	d := newController(t, "check")
	d.spec.RepoPath, d.spec.LimitSecs = "/git/other", 2
	d.wait(d.start(), 1)
	if len(c.results)+len(d.results) != 0 {
		t.Error("a result was sent")
	}
}

// The checkout is the commit that was named, its base is in its history, and what cannot be fetched is given up in the end.
func TestCheckoutIsWhatWasAsked(t *testing.T) {
	c := newController(t, "review")
	who := []string{"git", "-c", "user.name=t", "-c", "user.email=t@t"}
	tip := c.spec.Subject
	grow := func(from string, n int) string {
		cmd := exec.Command("git", "-C", c.repo, "fast-import", "--quiet")
		cmd.Stdin = strings.NewReader("reset refs/heads/long\nfrom " + from + "\n\n" + strings.Repeat("commit refs/heads/long\ncommitter t <t@t> 1700000000 +0000\ndata 2\nx\n", n))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return run(t, c.repo, "git", "rev-parse", "refs/heads/long")
	}
	tip = grow(tip, 60)
	run(t, c.repo, "git", "update-ref", c.spec.SubjectRef, tip)
	c.spec.Subject = tip
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal("base 60 commits back: ", err)
	}
	if err := os.WriteFile(filepath.Join(w.repo, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.atSubject(t.Context()); err == nil {
		t.Error("a changed file was not seen")
	}
	if _, err := w.git(t.Context(), nil, "reset", "-q", "--hard", "HEAD^"); err != nil || w.atSubject(t.Context()) == nil {
		t.Error("another commit was not seen", err)
	}
	for what, spec := range map[string]func(s *api.Spec){
		"another commit behind the ref": func(s *api.Spec) { s.Subject = s.Base },
		"a base from elsewhere": func(s *api.Spec) {
			s.Base = run(t, c.repo, append(who, "commit-tree", tip+"^{tree}", "-m", "alone")...)
			s.Subject = grow(tip, 600)
			run(t, c.repo, "git", "update-ref", s.SubjectRef, s.Subject)
		},
		"no such repository": func(s *api.Spec) { s.RepoPath = "/git/other" },
	} {
		w := inside(t, c)
		w.cfg.StartWait = 300 * time.Millisecond
		if what == "a base from elsewhere" {
			w.cfg.StartWait = time.Minute
		}
		spec(&w.spec)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		if err := w.checkout(ctx); err == nil || ctx.Err() != nil {
			t.Errorf("%s: %v", what, err)
		}
		cancel()
	}
	// The kept history is compared with what was fetched.
	c = newController(t, "check")
	run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
	w = inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := w.freshRow(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.pure.files[0].sum[0]++
	if err := w.freshRow(t.Context()); err == nil {
		t.Error("a changed history was used")
	}
}

// Nothing that an agent leaves in the repository's settings runs or stands in the way when the worker uses git.
func TestGitIgnoresPlantedSettings(t *testing.T) {
	c := newController(t, "review")
	w := inside(t, c)
	ctx := t.Context()
	if err := w.checkout(ctx); err != nil {
		t.Fatal(err)
	}
	if r, err := w.sh(ctx, `printf '#!/bin/sh\ntouch "$WORKDIR/ran"\n' > ../evil; chmod +x ../evil; cp ../evil .git/hooks/post-checkout; cp ../evil .git/hooks/pre-commit
git config core.fsmonitor "$WORKDIR/evil"; git config commit.gpgsign true; git config gpg.program /bin/false; git config gpg.format openpgp`, 0); err != nil || r.exit != 0 {
		t.Fatal(r, err)
	}
	_ = os.Remove(filepath.Join(w.cfg.Dir, "ran"))
	for _, a := range [][]string{{"status"}, {"checkout", "-q", "-B", "other"}, {"commit", "-q", "--allow-empty", "-m", "x"}} {
		if _, err := w.git(ctx, nil, a...); err != nil {
			t.Errorf("%v: %v", a, err)
		}
	}
	if _, err := os.Stat(filepath.Join(w.cfg.Dir, "ran")); err == nil {
		t.Error("a planted program ran")
	}
	pat := "ghp_" + strings.Repeat("a1", 18)
	if out, err := w.git(ctx, nil, "show", pat); err == nil || strings.Contains(out+err.Error(), pat) || !strings.Contains(err.Error(), "fatal") {
		t.Errorf("a failure of git: %q %v", out, err)
	}
}

func asked(t *testing.T, w *worker, took map[string]time.Duration, limit time.Duration) string {
	why, _ := w.look(t.Context(), took, limit)
	return why
}

// Without the change the quickest check is asked first, and one that fails is enough. The question has an end.
func TestLookIsShort(t *testing.T) {
	c := newController(t, "check")
	run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "log")
	row := func(id string) api.Check {
		return ck(id, "echo "+id+" >> "+log+"; grep two a.txt")
	}
	w.spec.Checks, w.spec.Old = []api.Check{row("slow"), row("quick"), row("middle")}, &api.Old{Parent: c.spec.Base}
	if why := asked(t, w, map[string]time.Duration{"slow": time.Hour, "middle": time.Minute, "quick": time.Second}, time.Hour); why != "" {
		t.Error(why)
	}
	if b, _ := os.ReadFile(log); string(b) != "quick\nquick\nquick\n" { // with it once more, and without it again, to rule out chance
		t.Errorf("asked: %q", b)
	}
	for name, turns := range map[string]string{"passes, then fails with it": "1", "fails, then passes without it": "4"} { // the runs that fail
		n := filepath.Join(t.TempDir(), "n")
		fails := map[string]string{"1": "[ $i = 1 ] || [ $i = 2 ]", "4": "[ $i = 1 ]"}[turns]
		w.spec.Checks = []api.Check{ck("1", "echo x >> "+n+"; i=$(wc -l < "+n+"); if "+fails+"; then exit 1; fi")}
		if why := asked(t, w, nil, time.Hour); !strings.Contains(why, "same result each time") {
			t.Errorf("%s: %q", name, why)
		}
	}
	w.spec.Checks = []api.Check{ck("1", "sleep 300")}
	at := time.Now()
	if why := asked(t, w, nil, 2*time.Second); !strings.Contains(why, "no time") || time.Since(at) > time.Minute {
		t.Errorf("%q after %s", why, time.Since(at))
	}
}

// A check that only runs out of time without the change says nothing about the change.
func TestTimeoutTellsNothing(t *testing.T) {
	c := newController(t, "check")
	run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.cfg.RowTimeout = 3 * time.Second
	w.spec.Checks, w.spec.Old = []api.Check{ck("1", "sleep 300")}, &api.Old{Parent: c.spec.Base}
	if why := asked(t, w, nil, time.Hour); !strings.Contains(why, "passes without this change too") {
		t.Error(why)
	}
	if row, o, err := w.row(t.Context(), w.spec.Checks[0], nil); err != nil || row.ExitCode != -1 || o.result != fact.Unknown || !strings.Contains(o.why, "timed out") {
		t.Errorf("%+v %+v %v", row, o, err)
	}
	w.cfg.RowTimeout = time.Minute
	short := ck("1", "sleep 1.5")
	short.Timeout = "1s" // a check may ask for more time, and not for less
	if _, o, err := w.row(t.Context(), short, nil); err != nil || o.result != fact.Pass {
		t.Errorf("cut off after less than the usual time: %+v %v", o, err)
	}
	w.cfg.RowTimeout = time.Second
	short.Timeout = "1m"
	if _, o, err := w.row(t.Context(), short, nil); err != nil || o.result != fact.Pass {
		t.Errorf("the time that it asks for is not given: %+v %v", o, err)
	}
	if lookTime(time.Hour, 10*time.Minute) != 35*time.Minute {
		t.Error("no time is kept for sending the result")
	}
}

// The second question takes away what the change did to the scripts and tests, and exactly that.
func TestLookWithTheOldScripts(t *testing.T) {
	c := newController(t, "check")
	run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
	src := filepath.Join(t.TempDir(), "src")
	run(t, "", "git", "clone", "-q", c.repo, src)
	commit := func(files map[string]string) string {
		for n, text := range files {
			if err := os.WriteFile(filepath.Join(src, n), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run(t, src, "git", "add", "-A")
		run(t, src, "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x")
		return run(t, src, "git", "rev-parse", "HEAD")
	}
	c.spec.Base = commit(map[string]string{"t*": "old", "tmod": "old", "t[n]ew": "old"})
	_ = os.Remove(filepath.Join(src, "t[n]ew"))
	c.spec.Subject = commit(map[string]string{"t*": "new", "tmod": "new", "tnew": "new", "added": "new"})
	run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, c.spec.Base+":refs/heads/x")
	run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.spec.Old = &api.Old{Parent: c.spec.Base, Restore: []string{"t*", "t[n]ew"}, Drop: []string{"added"}}
	for cmd, want := range map[string]string{
		"grep new tnew && grep new tmod": "", "grep new 't*'": "passes only because", "grep new added": "passes only because", "[ -e added ] && exit; [ -e tnew ] && sleep 300; exit 1": "no time to run the checks without that",
	} {
		w.spec.Checks = []api.Check{ck("1", cmd)}
		limit := time.Minute
		if strings.Contains(cmd, "sleep") {
			limit = 8 * time.Second
		}
		if why := asked(t, w, nil, limit); why != want && (want == "" || !strings.Contains(why, want)) {
			t.Errorf("%s: %q", cmd, why)
		}
	}
	w.spec.Old.Drop = []string{"added", "n2", "n3"}
	w.spec.Checks = []api.Check{ck("1", "grep new added")}
	if why := asked(t, w, nil, time.Minute); !strings.Contains(why, "adds t*, t[n]ew, added, n2, 1 more.") {
		t.Errorf("many files: %q", why)
	}
	// What the old files do not have yet says nothing against the work, if the brief gave the job those files.
	w.spec.Old.Restore, w.spec.Old.Drop = nil, []string{"added"}
	w.spec.Checks = []api.Check{ck("1", `grep new added || { echo "make: *** No rule to make target 'x'.  Stop."; exit 2; }`)}
	for file, want := range map[string]string{"added": "", "tnew": "passes only because the change also edits or adds added."} {
		w.spec.Brief = "---\nfiles:\n  - " + file + "\n---\n# T\n"
		if why := asked(t, w, nil, time.Minute); why != want && (want == "" || !strings.Contains(why, want)) {
			t.Errorf("a brief that names %s: %q", file, why)
		}
	}
	w.spec.Brief, w.spec.Checks[0].Expect = "---\nfiles:\n  - added\n---\n# T\n", []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}, {Kind: "exit", Op: "unknown", Value: "2"}}
	w.spec.Checks = append(w.spec.Checks, ck("2", "grep new tmod"))
	if why := asked(t, w, nil, time.Minute); !strings.Contains(why, "passes only because") { // it could not look, which is another matter
		t.Errorf("no answer with the old files: %q", why)
	}
	w.spec.Old.Restore, w.spec.Old.Drop = nil, nil
	mute := ck("1", "grep new tmod || exit 3")
	mute.Expect = append(mute.Expect, fact.Expect{Kind: "exit", Op: "unknown", Value: "3"})
	for what, x := range map[string]struct {
		checks []api.Check
		want   string // "" is that nobody is asked
	}{
		"one that gives no answer, and one that tells":  {[]api.Check{mute, ck("2", "grep new tmod")}, ""},
		"it does not pass again with the change either": {[]api.Check{ck("1", "exit 1")}, "Check 1 does not give the same result"},
	} {
		w.spec.Checks = x.checks
		if why := asked(t, w, map[string]time.Duration{"2": 1}, time.Minute); why != x.want && (x.want == "" || !strings.Contains(why, x.want)) {
			t.Errorf("%s: %q", what, why)
		}
	}
}

// Checks that took most of the time leave none for the question, and stay a pass. A check that was ended by something else has no result.
func TestLookNeverCostsThePass(t *testing.T) {
	c := newController(t, "check")
	run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
	slow := ck("1", "[ $(git rev-list --count HEAD) = 1 ] && touch ../../asked && sleep 300; sleep 4")
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.spec.Checks, w.spec.Old, w.spec.LimitSecs = []api.Check{slow}, &api.Old{Parent: c.spec.Base}, 5
	at := time.Now()
	if r, err := w.check(t.Context()); err != nil || r.Outcome != "ok" || !strings.Contains(r.Look, "no time") || time.Since(at) > time.Minute {
		t.Errorf("%+v %v after %s", r, err, time.Since(at))
	}
	w.spec.LimitSecs = 3600
	if err := w.freshRow(t.Context()); err != nil { // the time may have run out in the middle of making one
		t.Fatal(err)
	}
	asked := filepath.Join(w.cfg.Dir, "..", "asked")
	_ = os.Remove(asked)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		soon(t, "it is asked", func() bool { _, err := os.Stat(asked); return err == nil })
		cancel()
	}()
	if _, err := w.check(ctx); err == nil {
		t.Error("ended in the middle, with a result")
	}
	w = inside(t, c) // nothing is checked out
	w.spec.Checks = []api.Check{slow}
	if r, err := w.check(t.Context()); err == nil {
		t.Errorf("without a repository: %+v", r)
	}
}

// A row that finds no clean checkout after another one is no pass, and the rows before it count. Before the first row it is the
// worker's own trouble, and there is no result.
func TestNoCheckoutAfterARow(t *testing.T) {
	c := newController(t, "check")
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	good := w.pure.main
	for _, first := range []bool{true, false} {
		w.pure.main = "no-commit"
		if _, o, err := w.row(t.Context(), ck("1", "true"), nil); first != (err != nil) || !first && (o.result != fact.Unknown || o.absent || !strings.Contains(o.why, "no clean checkout after an earlier row")) {
			t.Errorf("first %v: %+v %v", first, o, err)
		}
		w.pure.main = good
		if _, o, err := w.row(t.Context(), ck("1", "true"), nil); err != nil || o.result != fact.Pass {
			t.Errorf("%+v %v", o, err)
		}
	}
}

// What is reported of a row: the hash of all it printed, the end of it without secrets, and no pass for what could not run.
func TestRowOfAResult(t *testing.T) {
	c := newController(t, "check")
	pat := "ghp_" + strings.Repeat("a1", 18)
	c.spec.Checks = []api.Check{ck("long", "seq 9000"), ck("126", "/etc/passwd", "exit == 126"), ck("127", "nothing-here", "exit == 127"),
		ck("huge", "head -c 9000000 /dev/zero", "output excludes x"), ck("secret", "echo "+pat), ck("pipe", "false | true", "exit == 1")}
	r := c.finish()
	var all strings.Builder
	for i := range 9000 {
		fmt.Fprintln(&all, i+1)
	}
	if long := r.Rows[0]; !long.Pass || long.OutputSHA != sha([]byte(all.String())) || len(long.Output) != rowOutput || !strings.HasSuffix(long.Output, "9000\n") {
		t.Errorf("long: %v, %d bytes, %s", long.Pass, len(long.Output), long.OutputSHA)
	}
	if r.Outcome != "wrong" || !r.Rows[5].Pass || r.Rows[1].Pass || r.Rows[2].Pass || r.Rows[3].Pass || !strings.Contains(r.Rows[3].Output, "too large") || strings.Contains(r.Rows[4].Output, pat) {
		t.Errorf("%s: %v %v %v", r.Outcome, r.Rows[1].Pass, r.Rows[2].Pass, r.Rows[3].Pass)
	}
}

// How the built-in agent ends: the model's own end, or a fault of the work. Anything unknown is no result at all.
func TestEndOfAnAgent(t *testing.T) {
	c := newController(t, "build")
	w := inside(t, c)
	for name, tc := range map[string]struct {
		code   int
		answer string
		turns  int
		want   string // of the error; "agent: " when it is the work's fault
	}{
		"end": {200, say("end_turn", text("done")), 0, ""}, "refusal": {200, say("refusal"), 0, "agent: the model declined"}, "too long": {200, say("max_tokens", text("x")), 0, "agent: one model reply"},
		"window": {200, say("model_context_window_exceeded"), 0, "agent: the work did not fit"}, "unknown": {200, say("later"), 0, "unknown stop reason"}, "no tool named": {200, say("tool_use", text("x")), 0, "named none"},
		"no end": {200, say("tool_use", bash("1", "true")), maxTurns - 1, "agent: no end after"}, "bad request": {400, "{}", 0, "agent: the model refused"}, "too large": {413, "{}", 0, "agent: the model refused"}, "no JSON": {200, "<html>", 0, "model reply"},
	} {
		c.calls = 0
		c.model = func(n int, _ map[string]any) (int, string) {
			if n > 3 {
				return 200, say("end_turn", text("it was asked again and again"))
			}
			return tc.code, tc.answer
		}
		out, err := (&loopAgent{w: w, turns: tc.turns}).ask(t.Context(), "x")
		got := ""
		if err != nil {
			got = err.Error()
		}
		if errors.As(err, new(agentError)) {
			got = "agent: " + got
		}
		if (got == "") != (tc.want == "") || !strings.HasPrefix(got, strings.TrimSuffix(tc.want, " ")) && !strings.Contains(got, tc.want) || tc.want == "" && out != "done" {
			t.Errorf("%s: %q %q", name, out, got)
		}
	}
	c = newController(t, "build")
	c.model = func(int, map[string]any) (int, string) { return 200, say("refusal") }
	if r := c.finish(); r.Outcome != "wrong" || !strings.Contains(r.Detail, "declined") {
		t.Errorf("a refusal of the model is a wrong result, not a lost worker: %+v", r)
	}
}

// What the agent sees of its tool.
func TestToolOfTheAgent(t *testing.T) {
	w := inside(t, newController(t, "build"))
	w.cfg.RowTimeout = 300 * time.Millisecond
	use := func(name, input string) (string, bool) {
		out, bad, err := w.tool(t.Context(), block{Name: name, Input: []byte(input)})
		if err != nil {
			t.Fatal(err)
		}
		return out, bad
	}
	if out, bad := use("bash", `{"command":"echo start; head -c 200000 /dev/zero | tr '\\0' x; echo; echo end"}`); bad || len(out) > toolOutput+100 || !strings.HasPrefix(out, "start\n") || !strings.HasSuffix(out, "end\n\n[exit 0]") {
		t.Errorf("long: %d bytes, %v", len(out), bad)
	}
	if toolTime(90) != 90*time.Second || toolTime(1e300) != 30*time.Minute {
		t.Error("the model may hold up the work for longer than half an hour")
	}
	pat := "ghp_" + strings.Repeat("a1", 18)
	if out, _ := use("bash", `{"command":"echo `+pat+`; exit 4"}`); strings.Contains(out, pat) || !strings.HasSuffix(out, "[exit 4]") {
		t.Error(out)
	}
	for _, in := range []string{`{"command":"sleep 300"}`, `{"command":"sleep 300","timeout_secs":0.2}`} {
		if out, bad := use("bash", in); !bad || !strings.Contains(out, "[killed after") {
			t.Errorf("%s: %q", in, out)
		}
	}
	for _, c := range [][2]string{{"python", `{"command":"true"}`}, {"bash", `{"command":" "}`}, {"bash", `{"command":5}`}, {"bash", `[]`}} {
		if out, bad := use(c[0], c[1]); !bad {
			t.Errorf("%v: %q", c, out)
		}
	}
	w.cfg.AgentCmd, w.spec.ModelToken = "echo said; exit 5", modelToken
	if _, err := w.newAgent("build").ask(t.Context(), "x"); err == nil || errors.As(err, new(agentError)) || !strings.Contains(err.Error(), "exit 5") {
		t.Errorf("an outside agent that failed: %v", err)
	}
}

// A change that the controller could not take is a wrong result, as is one that says nothing about why it was rejected.
func TestResultsTheControllerCanTake(t *testing.T) {
	c := newController(t, "build")
	c.model = script("head -c 50000000 /dev/urandom > big")
	if r := c.finish(); r.Outcome != "wrong" || !strings.Contains(r.Detail, "too large") || len(r.Bundle) != 0 {
		t.Errorf("%s %s", r.Outcome, r.Detail)
	}
	c = newController(t, "review")
	pat := "ghp_" + strings.Repeat("a1", 18)
	for findings, want := range map[string]string{"": "rejected without findings", "it holds " + pat: "it holds"} {
		c.model = func(int, map[string]any) (int, string) {
			return 200, say("end_turn", text(`{"approve":false,"security":"pass","findings":"`+findings+`"}`))
		}
		if r := c.finish(); r.Outcome != "wrong" || !strings.Contains(r.Detail, want) || strings.Contains(r.Detail+r.Rows[0].Output, pat) || r.Subject != c.spec.Subject {
			t.Errorf("%+v", r)
		}
	}
}

// Work that has not changed since the last checkpoint is not sent again.
func TestSameWorkIsSavedOnce(t *testing.T) {
	c := newController(t, "build")
	c.env = []string{"TEST_CHECKPOINT=30ms"}
	c.model = script("echo x > new; for i in $(seq 200); do sleep 0.05; [ -e ../../enough ] && break; done")
	cmd := c.start()
	soon(t, "one is saved", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return len(c.checkpoints) > 0 })
	time.Sleep(time.Second)
	_ = os.WriteFile(filepath.Join(c.dir, "enough"), nil, 0o644)
	c.wait(cmd, 0)
	if n := len(c.checkpoints); n != 1 {
		t.Errorf("saved %d times", n)
	}
}

// A place that a child could change, itself or through one above it, is not trusted.
func TestAlterablePlaces(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root to make places that another user cannot change")
	}
	top := t.TempDir()
	mk := func(name string, mode os.FileMode, uid int) string {
		p := filepath.Join(top, name)
		if err := errors.Join(os.Mkdir(p, 0o755), os.Chown(p, uid, uid), os.Chmod(p, mode)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	want := map[string]bool{mk("safe", 0o755, 0): false, mk("open", 0o777, 0): true, mk("own", 0o555, 65534): true, mk("sticky", 0o777|os.ModeSticky, 0): true}
	want[mk("open/below", 0o755, 0)], want[mk("own/below", 0o755, 0)], want[mk("sticky/below", 0o755, 0)] = true, true, false
	want["safe"], want[filepath.Join(top, "none")], want["/dev/shm"] = true, true, true
	for name, to := range map[string]string{"bad": "../open", "worse": "../open/below", "good": "../sticky/below"} {
		p := filepath.Join(top, "safe", name)
		if err := os.Symlink(to, p); err != nil {
			t.Fatal(err)
		}
		want[p] = name != "good"
	}
	self, err := os.ReadFile("/proc/self/exe")
	bin := filepath.Join(top, "worker")
	if err = errors.Join(err, testprog.Write(bin, self), os.Chmod(filepath.Dir(top), 0o755)); err != nil {
		t.Fatal(err)
	}
	var places []string
	for p := range want {
		places = append(places, p)
	}
	slices.Sort(places)
	cmd := exec.Command(bin, places...)
	cmd.Dir = top
	cmd.Env = []string{"FLEET_TEST_WORKER=alterable"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}, Pdeathsig: syscall.SIGKILL}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range strings.Fields(string(out)) {
		if got != strconv.FormatBool(want[places[i]]) {
			t.Errorf("%s: %s", strings.TrimPrefix(places[i], top), got)
		}
	}
}

// The build cache, the modules and the programs of the image are used only if no child can change them.
func TestBuildCacheOfTheImage(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root to make a place that another user cannot change")
	}
	for mode, want := range map[os.FileMode]string{0o755: "yes", 0o777: "no"} {
		c := newController(t, "check")
		top := t.TempDir()
		_ = os.Chmod(filepath.Dir(top), 0o755)
		if err := errors.Join(os.WriteFile(filepath.Join(top, "seed"), nil, 0o644), os.Chmod(top, mode)); err != nil {
			t.Fatal(err)
		}
		c.env = []string{"GOCACHE=" + top, "GOMODCACHE=" + top, "GOPROXY=" + top, "PATH=" + os.Getenv("PATH") + ":" + top}
		c.spec.Checks = []api.Check{ck("1", `[ -e "$GOCACHE/seed" ] && echo yes || echo no`, "lines contains "+want),
			ck("2", `env | grep -q "^GOMODCACHE=.*BuildCache" && echo yes || echo no`, "lines contains "+want),
			ck("3", `env | grep -q "^PATH=.*BuildCache" && echo yes || echo no`, "lines contains "+want)}
		if r := c.finish(); r.Outcome != "ok" {
			t.Errorf("mode %o: %+v", mode, r.Rows)
		}
	}
}

// The attempt's token is in the environment at the start only, and never in that of a child.
func TestTokenLeavesTheEnvironment(t *testing.T) {
	for k, v := range map[string]string{"FLEET_TOKEN": token, "FLEET_URL": "http://c", "WORKDIR": "/w", "FLEET_AGENT_CMD": "agent"} {
		t.Setenv(k, v)
	}
	cfg := ConfigFromEnv()
	if want := (Config{Token: token, URL: "http://c", Dir: "/w", AgentCmd: "agent"}); cfg != want {
		t.Fatalf("%+v", cfg)
	}
	if v, there := os.LookupEnv("FLEET_TOKEN"); there {
		t.Errorf("it stays: %q", v)
	}
	// Even if it stayed: a child gets what is on this list, and nothing else that the worker was started with.
	t.Setenv("FLEET_TOKEN", token)
	t.Setenv("ANYTHING_ELSE", "x")
	want := []string{"HOME=/w/home", "WORKDIR=/w", "TMPDIR=/w/tmp", "GOCACHE=/w/home/.cache/go-build"}
	for _, k := range []string{"PATH", "LANG", "GOMODCACHE", "GOPROXY", "GOFLAGS", "GOTOOLCHAIN", "GODEBUG"} {
		t.Setenv(k, "/usr")
		want = append(want, k+"=/usr")
	}
	for _, kind := range []string{"build", "review", "check"} {
		w := &worker{cfg: cfg, home: "/w/home", tmp: "/w/tmp", spec: api.Spec{Kind: kind, ModelToken: modelToken}}
		if got := w.childEnv(); !slices.Equal(got, want) {
			t.Errorf("a child of a %s gets %q, want %q", kind, got, want)
		}
	}
	_ = os.Unsetenv("LANG")
	if got := (&worker{cfg: cfg}).childEnv(); len(got) != len(want)-1 {
		t.Errorf("what is not set is not made up: %q", got)
	}
}

// Each request carries the token, and only one to the model says which version of its API it means. The answer is read whole.
func TestRequestsOfAWorker(t *testing.T) {
	var got []string
	long := strings.Repeat("x", 1<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h := r.Header
		got = append(got, strings.Join([]string{r.Method, r.URL.Path, h.Get("Authorization"), h.Get("Content-Type"), h.Get("anthropic-version"), string(b)}, "|"))
		if r.URL.Path == "/later" {
			rw.Header().Set("Retry-After", "1.5")
			rw.WriteHeader(503)
		}
		_, _ = io.WriteString(rw, long)
	}))
	defer srv.Close()
	w := &worker{cfg: Config{URL: srv.URL, Token: token}, http: newClient()}
	for _, r := range [][3]string{{"GET", "/attempt", ""}, {"POST", "/attempt/result", "application/json"}, {"POST", "/model/v1/messages", "application/json"}} {
		if b, err := w.call(t.Context(), r[0], r[1], r[2], []byte("b"), time.Minute); string(b) != long || err != nil {
			t.Errorf("%v: %d bytes, %v", r, len(b), err)
		}
	}
	want := []string{"GET|/attempt|Bearer " + token + "|||b", "POST|/attempt/result|Bearer " + token + "|application/json||b", "POST|/model/v1/messages|Bearer " + token + "|application/json|2026-10-21|b"}
	if !slices.Equal(got, want) {
		t.Errorf("asked %q", got)
	}
	_, err := w.call(t.Context(), "GET", "/later", "", nil, time.Minute)
	if se := (*statusError)(nil); !errors.As(err, &se) || se.code != 503 || se.after != 1500*time.Millisecond || len(err.Error()) > 400 {
		t.Errorf("%.200v", err)
	}
	srv.Close()
	if _, err := w.call(t.Context(), "GET", "/", "", nil, time.Minute); err == nil {
		t.Error("nobody answered, and no error")
	}
	if _, err := w.call(t.Context(), "NO METHOD", "/", "", nil, time.Minute); err == nil {
		t.Error("a request that cannot be made, and no error")
	}
}

// The commit is the fleet's, whatever name the agent has set.
func TestAuthorOfTheWork(t *testing.T) {
	c := newController(t, "build")
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if r, err := w.sh(t.Context(), "git config user.name evil; git config user.email evil@x; git config author.name evil; git config committer.name evil; echo x > new", time.Minute); err != nil || r.exit != 0 {
		t.Fatal(r, err)
	}
	commit, _, err := w.snapshot(t.Context(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := w.git(t.Context(), nil, "log", "-1", "--format=%an %ae %cn %ce", commit); err != nil || got != "Assay fleet fleet@localhost Assay fleet fleet@localhost" {
		t.Errorf("%q %v", got, err)
	}
}

// Every process below this one is seen, with those that have ended, and without the commands that are to be spared.
func TestDescendants(t *testing.T) {
	cmd := exec.Command("bash", "-c", "sleep 300 & echo $!; wait")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	dead := exec.Command("true")
	if err := errors.Join(cmd.Start(), dead.Start()); err != nil {
		t.Fatal(err)
	}
	var grandchild int
	if _, err := fmt.Fscan(out, &grandchild); err != nil {
		t.Fatal(err)
	}
	find := func(pid int, skip map[int]bool) (p procInfo, there bool) {
		for _, d := range descendants(skip) {
			if d.pid == pid {
				return d, true
			}
		}
		return procInfo{}, false
	}
	soon(t, "the ended one is told apart", func() bool { d, there := find(dead.Process.Pid, nil); return there && d.zombie })
	if d, there := find(grandchild, nil); !there || d.zombie || d.ppid != cmd.Process.Pid {
		t.Errorf("the child of a child: %+v %v", d, there)
	}
	if _, there := find(grandchild, map[int]bool{cmd.Process.Pid: true}); there {
		t.Error("a child of a command that is to be spared is not spared")
	}
	_ = dead.Wait()
	var p procs
	if p.sweep(0, true) {
		t.Error("something ran a moment ago, and nothing is said to be left")
	}
	if !p.sweep(time.Minute, true) || alive(strconv.Itoa(grandchild)) && alive(strconv.Itoa(cmd.Process.Pid)) {
		t.Error("something is left")
	}
	_, _ = syscall.Kill(grandchild, syscall.SIGKILL), cmd.Process.Kill()
	_ = cmd.Wait()
}

// What one tool call leaves in the background is gone before the next one.
func TestToolCallsLeaveNothing(t *testing.T) {
	c := newController(t, "build")
	c.model = script("setsid "+nap+" > /dev/null 2>&1 & while ! pgrep -u $(id -u) -fx '"+nap+"'; do sleep 0.05; done", "echo left: $(pgrep -u $(id -u) -fx '"+nap+"' | wc -l); echo x > new")
	c.finish()
	if last := c.requests[len(c.requests)-1]; !strings.Contains(last, "left: 0") {
		t.Errorf("the next call saw it: %.3000s", last)
	}
}

// Work does not begin among files of an earlier one that cannot be deleted.
func TestWhatCannotBeDeletedIsTold(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root to make a place that another user cannot change")
	}
	top := t.TempDir()
	self, err := os.ReadFile("/proc/self/exe")
	bin, locked, free := filepath.Join(top, "worker"), filepath.Join(top, "locked"), filepath.Join(top, "free")
	if err := errors.Join(err, testprog.Write(bin, self), os.Chmod(filepath.Dir(top), 0o755), os.Chmod(top, 0o755), os.MkdirAll(filepath.Join(locked, "mine"), 0o755), os.Mkdir(free, 0o755),
		os.Chown(filepath.Join(locked, "mine"), 65534, 65534), os.Chown(free, 65534, 65534)); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, locked, free)
	cmd.Dir, cmd.Env = top, []string{"FLEET_TEST_WORKER=emptydirs"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	if out, err := cmd.Output(); err != nil || string(out) != "true\n" {
		t.Errorf("an error: %s %v", out, err)
	}
}

// A child process gets the settings that programs need. A check gets no folder on its way that an earlier row could have changed.
func TestWhatAChildInherits(t *testing.T) {
	own := t.TempDir()
	t.Setenv("PATH", own+":/usr/bin:/bin")
	t.Setenv("GOMODCACHE", own)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("OTHER", "x")
	for kind, want := range map[string][]string{
		"build": {"PATH=" + own + ":/usr/bin:/bin", "GOMODCACHE=" + own, "GOFLAGS=-mod=mod"},
		"check": {"PATH=/usr/bin:/bin", "GOFLAGS=-mod=mod"},
	} {
		if kind == "check" && (!alterable(own) || alterable("/usr/bin")) {
			continue // as root nothing is told apart
		}
		w := &worker{spec: api.Spec{Kind: kind}}
		env := w.childEnv()
		for _, v := range want {
			if !slices.Contains(env, v) {
				t.Errorf("%s: %s is missing in %q", kind, v, env)
			}
		}
		if slices.Contains(env, "OTHER=x") || kind == "check" && slices.Contains(env, "GOMODCACHE="+own) {
			t.Errorf("%s: too much in %q", kind, env)
		}
	}
}
