package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/kube"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// testDB makes a database of its own on the server in FLEET_TEST_DSN.
func testDB(t *testing.T) *store.DB {
	t.Helper()
	dsn := os.Getenv("FLEET_TEST_DSN")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("FLEET_TEST_DSN is not set")
		}
		t.Skip("FLEET_TEST_DSN is not set: these tests need a disposable PostgreSQL")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("fleet_%d_%d", os.Getpid(), rand.Uint32())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config()
	db, err := store.Open(ctx, fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port, name), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})
	return db
}

// Whoever runs the tests may have settings of their own for git, such as one that signs each commit. A worker's commit is never signed.
func init() {
	_ = os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// localForge is a forge on a local bare repository that loses answers: a write may happen and still report an error.
type localForge struct {
	dir     string
	mu      sync.Mutex
	prs     map[string]int
	lossy   float64
	clash   float64 // another writer on the same branch
	writes  int
	open    []forge.PR
	reviews []string
	bodies  map[int]string
	outside func()                                                             // runs before a landing now and then: someone else pushes to main
	demand  func(ctx context.Context, sha string, n int) (forge.Checks, error) // what the forge says about its required checks; nil is that it has none
	demands int
}

var errLost = errors.New("connection reset")

func (f *localForge) lose() error {
	if rand.Float64() < f.lossy {
		return errLost
	}
	return nil
}

func (f *localForge) run(args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", f.dir}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (f *localForge) Ref(_ context.Context, _, b string) (string, error) {
	if err := f.lose(); err != nil {
		return "", err
	}
	out, err := f.run("rev-parse", "--quiet", "--verify", "refs/heads/"+b)
	if err != nil {
		return "", nil
	}
	return out, nil
}
func (f *localForge) Branches(context.Context, string) ([]string, error) {
	if err := f.lose(); err != nil {
		return nil, err
	}
	out, err := f.run("for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads")
	return strings.Fields(out), err
}
func (f *localForge) FindPR(_ context.Context, _, b string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prs[b], f.lose()
}
func (f *localForge) OpenPR(_ context.Context, _, b, _, body string) (int, error) {
	if err := f.lose(); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	if f.prs[b] == 0 { // the real one also answers with the pull request that is there
		f.prs[b] = len(f.prs) + 1
	}
	if f.bodies != nil {
		f.bodies[f.prs[b]] = body
	}
	return f.prs[b], f.lose()
}
func (f *localForge) IsOpen(_ context.Context, _ string, n int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for b, m := range f.prs {
		if m == n { // merged, as far as this forge knows, once main holds the branch
			head, _ := f.run("rev-parse", "refs/heads/"+b)
			_, err := f.run("merge-base", "--is-ancestor", head, "refs/heads/main")
			return err != nil, f.lose()
		}
	}
	return false, forge.ErrRefused
}

// identity is the same forge under another account. Approvals remember who gave them.
type identity struct {
	*localForge
	login string
}

func (f identity) Approved(_ context.Context, _ string, n int, sha, login string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.reviews, fmt.Sprint(n, sha, login)), f.lose()
}
func (f identity) Approve(_ context.Context, _ string, n int, sha, _ string) error {
	if err := f.lose(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	f.reviews = append(f.reviews, fmt.Sprint(n, sha, f.login))
	return f.lose()
}
func (f *localForge) Approved(context.Context, string, int, string, string) (bool, error) {
	panic("the identity that lands code must not look after reviews")
}
func (f *localForge) Approve(context.Context, string, int, string, string) error {
	panic("the identity that lands code must not approve")
}
func (f *localForge) Required(ctx context.Context, _, _, sha string, n int) (forge.Checks, error) {
	f.mu.Lock()
	f.demands++
	say := f.demand
	f.mu.Unlock()
	if say != nil {
		return say(ctx, sha, n)
	}
	return forge.Checks{}, f.lose()
}
func (f *localForge) ClosePR(context.Context, string, int) error { return nil }
func (f *localForge) Push(_ context.Context, dir, _, b, sha string, old *string) error {
	if err := f.lose(); err != nil {
		return err
	}
	if b == "main" && f.outside != nil && rand.Float64() < 0.1 {
		f.outside()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	if b != "main" && rand.Float64() < f.clash {
		return forge.ErrMoved
	}
	args := []string{"push", "--quiet", f.dir, sha + ":refs/heads/" + b}
	if old == nil {
		args[3] = "+" + args[3]
	} else {
		args = append([]string{"push", "--quiet", "--force-with-lease=refs/heads/" + b + ":" + *old}, args[2:]...)
	}
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "stale info") || strings.Contains(string(out), "rejected") {
			return forge.ErrMoved
		}
		return fmt.Errorf("%v: %s", err, out)
	}
	return f.lose()
}
func (f *localForge) OpenPRs(context.Context, string) ([]forge.PR, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.open), f.lose()
}
func (f *localForge) FetchRef(_ context.Context, dir, _, ref string) (string, error) {
	if err := f.lose(); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id, err := f.run("rev-parse", "--quiet", "--verify", ref)
	if err != nil {
		return "", nil
	}
	if out, err := exec.Command("git", "-C", dir, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", f.dir, ref).CombinedOutput(); err != nil {
		return "", fmt.Errorf("%v: %s", err, out)
	}
	return id, nil
}
func (f *localForge) SwapRef(_ context.Context, dir, _, ref, id, old string) error {
	if err := f.lose(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	if out, err := exec.Command("git", "-C", dir, "push", "--quiet", "--force-with-lease="+ref+":"+old, f.dir, id+":"+ref).CombinedOutput(); err != nil {
		if strings.Contains(string(out), "stale info") {
			return forge.ErrMoved
		}
		return fmt.Errorf("%v: %s", err, out)
	}
	return f.lose()
}
func (f *localForge) Fetch(_ context.Context, dir, _ string) (string, error) {
	if err := f.lose(); err != nil {
		return "", err
	}
	if out, err := exec.Command("git", "-C", dir, "fetch", "--quiet", f.dir, "+refs/heads/main:refs/heads/main").CombinedOutput(); err != nil {
		return "", fmt.Errorf("%v: %s", err, out)
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "refs/heads/main").Output()
	return strings.TrimSpace(string(out)), err
}

// simPods stands in for the cluster: each pod is a goroutine that does what a worker does, and can be killed at any point.
type simPods struct {
	t    *testing.T
	mu   sync.Mutex
	pods map[string]*simPod
	c    func() *Controller
	peak int
	wg   sync.WaitGroup
	work func(ctx context.Context, c *Controller, token string) error
	over bool // the test has ended: nothing starts any more
}
type simPod struct {
	kube.Pod
	kill context.CancelFunc
}

func (s *simPods) Create(_ context.Context, spec kube.PodSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over {
		return errors.New("the test has ended")
	}
	if s.pods[spec.Name] != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &simPod{Pod: kube.Pod{Name: spec.Name, Phase: "Running", Created: time.Now(), Ready: true}, kill: cancel}
	s.pods[spec.Name] = p
	s.peak = max(s.peak, len(s.pods))
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer cancel()
		err := s.work(ctx, s.c(), spec.Env["FLEET_TOKEN"])
		s.mu.Lock()
		defer s.mu.Unlock()
		p.Phase = "Succeeded"
		if err != nil {
			p.Phase = "Failed"
		}
	}()
	return nil
}
func (s *simPods) List(context.Context) (out []kube.Pod, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.pods {
		out = append(out, p.Pod)
	}
	return
}
func (s *simPods) Delete(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pods[name]; p != nil {
		p.kill()
		delete(s.pods, name)
	}
	return nil
}
func (s *simPods) DeleteAll(ctx context.Context) error {
	l, _ := s.List(ctx)
	for _, p := range l {
		_ = s.Delete(ctx, p.Name)
	}
	return nil
}
func (s *simPods) killOne() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n, p := range s.pods { // map order is random
		p.kill()
		if rand.IntN(2) == 0 {
			delete(s.pods, n) // the node took it
		} else {
			p.Phase = "Failed"
		}
		return
	}
}

// job N writes f/N.txt. Its check, run on a real checkout of the subject, wants the file to say "good N".
func simWorker(t *testing.T, scratch string, noTool bool) func(context.Context, *Controller, string) error {
	return func(ctx context.Context, c *Controller, token string) error {
		id, ok := c.AttemptOf(token)
		if !ok {
			return errors.New("token")
		}
		s, err := c.SpecFor(ctx, id)
		if err != nil {
			return err
		}
		pause := func() error {
			sleep(ctx, time.Duration(rand.IntN(60))*time.Millisecond)
			return ctx.Err()
		}
		if err := pause(); err != nil {
			return err
		}
		r := api.Result{Outcome: "ok", Subject: s.Subject}
		m := string(c.Mirror)
		run := func(dir string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "user.name=Assay fleet", "-c", "user.email=fleet@localhost"}, args...)...).Output()
			return strings.TrimSpace(string(out)), err
		}
		file := "f/" + s.Title + ".txt"
		switch s.Kind {
		case "build":
			dir, err := os.MkdirTemp(scratch, "w")
			if err != nil {
				return err
			}
			defer func() { _ = os.RemoveAll(dir) }()
			if _, err := run(dir, "clone", "--quiet", "--shared", m, "."); err != nil {
				return err
			}
			if _, err := run(dir, "checkout", "--quiet", "--detach", s.Subject); err != nil {
				return err
			}
			_ = os.MkdirAll(filepath.Join(dir, "f"), 0o755)
			text := "good " + s.Title
			if s.Try == 1 && strings.HasSuffix(s.Title, "3") {
				text = "bad"
			}
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
				return err
			}
			if strings.HasSuffix(s.Title, "5") { // these all touch one shared file
				old, _ := os.ReadFile(filepath.Join(dir, "shared"))
				if err := os.WriteFile(filepath.Join(dir, "shared"), append(old, []byte(s.Title+"\n")...), 0o644); err != nil {
					return err
				}
			}
			for _, a := range [][]string{{"add", "."}, {"commit", "-qm", s.Title + "\n\nFleet-Job: " + s.Key}, {"branch", "result"}, {"bundle", "create", "-q", "b", s.Base + "..result"}} {
				if _, err := run(dir, a...); err != nil {
					return err
				}
			}
			if r.Head, err = run(dir, "rev-parse", "result"); err != nil {
				return err
			}
			if r.Bundle, err = os.ReadFile(filepath.Join(dir, "b")); err != nil {
				return err
			}
			r.Subject = ""
		case "review":
			r.Rows = []api.RowResult{{ID: "review", Pass: true}, {ID: "security", Pass: true}}
		case "check":
			got, _ := run(m, "show", s.Subject+":"+file)
			pass := got == "good "+s.Title
			if !pass {
				r.Outcome = "wrong"
			}
			for i, k := range s.Checks { // the first one decides
				row := api.RowResult{ID: k.ID, Command: k.Run, Pass: pass || i > 0, Output: got, OutputSHA: strings.Repeat("ab", 32)}
				if !row.Pass {
					row.ExitCode, row.Unknown = map[bool]int{false: 1, true: 127}[noTool], noTool
				}
				r.Rows = append(r.Rows, row)
			}
		}
		if err := pause(); err != nil {
			return err
		}
		raw, _ := json.Marshal(r)
		for {
			err := c.Accept(ctx, id, raw)
			if err == nil || errors.Is(err, ErrGone) || ctx.Err() != nil {
				if err == nil && rand.IntN(4) == 0 {
					return errors.Join(c.Accept(ctx, id, raw)) // a repeat must be harmless
				}
				return err
			}
			if errors.Is(err, ErrBad) {
				t.Errorf("result refused: %v", err)
				return err
			}
			sleep(ctx, 20*time.Millisecond)
		}
	}
}

type rig struct {
	db    *store.DB
	forge *localForge
	pods  *simPods
	dir   string
	claim string // Config.Claim of its controllers
	mu    sync.Mutex
	cur   *Controller

	reviewer *Identity
	noTool   bool // checks end with "command not found"
}

func newRig(t *testing.T) *rig {
	r := &rig{db: testDB(t), dir: t.TempDir()}
	if _, err := r.db.Exec(context.Background(), `UPDATE control SET daily_usd_cap=1000`); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(r.dir, "forge.git")
	git(t, r.dir, "init", "-q", "--bare", "--initial-branch=main", bare)
	seed := filepath.Join(r.dir, "seed")
	git(t, r.dir, "init", "-q", "--initial-branch=main", seed)
	if err := os.WriteFile(filepath.Join(seed, "README"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, seed, "add", "README")
	git(t, seed, "commit", "-qm", "seed")
	git(t, seed, "push", "-q", bare, "main")
	r.forge = &localForge{dir: bare, prs: map[string]int{}}
	r.reviewer = &Identity{Login: "reviewer", Forge: identity{r.forge, "reviewer"}} // without one nothing lands but by a person
	r.pods = &simPods{t: t, pods: map[string]*simPod{}}
	r.pods.work = func(ctx context.Context, c *Controller, token string) error {
		return simWorker(t, r.dir, r.noTool)(ctx, c, token)
	}
	t.Cleanup(func() {
		r.pods.mu.Lock()
		r.pods.over = true
		r.pods.mu.Unlock()
		_ = r.pods.DeleteAll(context.Background())
		r.pods.wg.Wait()
	})
	r.pods.c = func() *Controller { r.mu.Lock(); defer r.mu.Unlock(); return r.cur }
	return r
}

// still makes a controller whose loop does not run, so that a test can take one step at a time.
func (r *rig) still(t *testing.T) *Controller {
	t.Helper()
	m, err := gitx.Init(context.Background(), filepath.Join(r.dir, fmt.Sprintf("mirror-%d.git", rand.Uint64())))
	if err != nil {
		t.Fatal(err)
	}
	c := New(Deps{DB: r.db, Pods: r.pods, Forge: r.forge, Mirror: m, Reviewer: r.reviewer, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Cfg: Config{Repo: "o/r", Claim: r.claim, DataClass: "fake", AttemptSecret: []byte("s"), Lease: 3 * time.Second, BuildLimit: time.Hour, CheckLimit: time.Hour, StartLimit: time.Minute,
			MaxLosses: 1000, TrainDepth: 8, ForgeParallel: 4, Principal: "kim", Protected: func([]string, string) string { return "" },
			NotLow: func(string, []string, []string) string { return "" },
			Scope: func(text string, changed, existing []string) string {
				if text == "narrow" {
					return fmt.Sprint("not named: ", changed, existing)
				}
				return ""
			}}})
	r.mu.Lock()
	r.cur = c
	r.mu.Unlock()
	return c
}

// controller starts a new controller with an empty mirror, as a restarted pod would.
func (r *rig) controller(t *testing.T) (*Controller, func()) {
	c := r.still(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop) // also when the test fails: it would go on starting workers, and the test would never end
	return c, stop
}

func (r *rig) submit(t *testing.T, c *Controller, n int) {
	var jobs []NewJob
	for i := range n {
		j := NewJob{Key: fmt.Sprintf("s/%d", i), Title: fmt.Sprint(i), Brief: "x", Gate: "model", MaxTries: 3, DataClass: "fake", Checks: []api.Check{ck("1", "look")}}
		if i%7 == 6 {
			j.Depends = []string{fmt.Sprintf("s/%d", i-1)}
		}
		jobs = append(jobs, j)
	}
	if _, err := c.Submit(context.Background(), "test", jobs); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) count(t *testing.T, q string, args ...any) (n int) {
	t.Helper()
	if err := r.db.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// dump logs what is unfinished.
func (r *rig) dump(t *testing.T) {
	for _, q := range []string{`SELECT key,state,reason,tries,losses,claimed,claim_at,claim_after FROM jobs WHERE state<>'done' OR claimed`,
		`SELECT job_id,kind,state,runs,error,extract(epoch from not_before-now())::int FROM effects WHERE state<>'done'`} {
		rows, err := r.db.Query(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			v, _ := rows.Values()
			t.Log(v...)
		}
	}
}

// Every job lands exactly once while workers and controllers are killed at random, answers from the forge are lost, others push to
// main, and for part of the time a second controller acts without the lock.
func TestChaosLandsEveryJobOnce(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	const jobs = 24
	r.forge.lossy, r.forge.clash = 0.08, 0.2
	ctx := context.Background()
	mode, w, wr := "auto", 12, 100000
	c, stop := r.controller(t)
	if err := c.Set(ctx, "test", Settings{MergeMode: &mode, MaxWorkers: &w, WritesPerHour: &wr}); err != nil {
		t.Fatal(err)
	}
	r.forge.outside = func() {
		d := filepath.Join(r.dir, fmt.Sprint("out", rand.Uint64()))
		if exec.Command("git", "clone", "-q", r.forge.dir, d).Run() == nil {
			_ = exec.Command("git", "-C", d, "-c", "user.name=o", "-c", "user.email=o@localhost", "commit", "-q", "--allow-empty", "-m", "outside").Run()
			_ = exec.Command("git", "-C", d, "push", "-q", "origin", "main").Run()
		}
	}
	r.submit(t, c, jobs)
	deadline := time.Now().Add(2 * patience)
	calm := time.Now().Add(45 * time.Second) // a busy machine gets through what is left without being disturbed further
	restarts := 0
	last := time.Now()
	for r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done'`) > 0 {
		if time.Now().After(deadline) {
			r.dump(t)
			t.Fatal("not finished")
		}
		time.Sleep(50 * time.Millisecond)
		if time.Now().After(calm) {
			continue
		}
		if rand.IntN(4) == 0 {
			r.pods.killOne()
		}
		if time.Since(last) > 3*time.Second {
			last = time.Now()
			restarts++
			old := stop
			prev := c
			c, stop = r.controller(t)
			if restarts%2 == 0 { // the old one does not know that it was replaced: it acts without the lock
				zctx, cancel := context.WithTimeout(ctx, 2*time.Second)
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
	eventually(t, "every claim given back", func() bool {
		return git(t, r.forge.dir, "for-each-ref", "refs/dispatch") == "" && r.count(t, `SELECT count(*) FROM jobs WHERE claimed`) == 0
	})
	stop()
	lost := r.count(t, `SELECT count(*) FROM attempts WHERE outcome='lost'`)
	t.Logf("%d controller restarts, %d workers lost, peak %d pods, %d forge writes", restarts, lost, r.pods.peak, r.forge.writes)
	if restarts == 0 || lost == 0 {
		t.Error("nothing was killed: the test proved nothing")
	}
	log := git(t, r.forge.dir, "log", "--first-parent", "--format=%(trailers:key=Fleet-Job,valueonly)", "main")
	seen := map[string]int{}
	for _, l := range strings.Fields(log) {
		seen[l]++
	}
	if len(seen) != jobs {
		t.Errorf("%d different jobs on main, want %d", len(seen), jobs)
	}
	for j, n := range seen {
		if n != 1 {
			t.Errorf("job %s landed %d times", j, n)
		}
	}
	for i := range jobs {
		if got := git(t, r.forge.dir, "show", fmt.Sprintf("main:f/%d.txt", i)); got != fmt.Sprintf("good %d", i) {
			t.Errorf("job %d: main holds %q", i, got)
		}
	}
	if n := r.count(t, `SELECT count(*) FROM jobs j WHERE NOT EXISTS (SELECT 1 FROM candidates k JOIN attempts a ON a.subject=k.sha AND a.kind='check' AND a.outcome='ok'
		JOIN evidence e ON e.attempt_id=a.id AND e.pass WHERE k.job_id=j.id AND k.sha=j.landed_sha)`); n != 0 {
		t.Errorf("%d jobs landed on a commit with no passing check of that commit", n)
	}
	if len(r.forge.prs) != jobs {
		t.Errorf("%d pull requests for %d jobs", len(r.forge.prs), jobs)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE key LIKE '%3' AND tries=0`); n != 0 {
		t.Errorf("%d jobs with a planted mistake never had it caught", n)
	}
}
