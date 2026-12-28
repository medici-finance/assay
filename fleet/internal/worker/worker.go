// Package worker is the process inside a worker pod. It carries out exactly one attempt (build, review
// or check), reports one result, and kills everything it started as soon as it may no longer run.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/statusgen/fact"
)

// Config is the worker's environment. Zero durations take the defaults of ConfigFromEnv.
type Config struct {
	URL      string // FLEET_URL
	Token    string // FLEET_TOKEN
	Dir      string // WORKDIR, holds the checkout; emptied at start and before every check row
	AgentCmd string // FLEET_AGENT_CMD: run this instead of the built-in agent

	Beat       time.Duration // between heartbeats
	Checkpoint time.Duration // between checkpoints of a build
	Backoff    time.Duration // first wait of a retry
	StartWait  time.Duration // how long to look for the controller before a lease is known
	RowTimeout time.Duration // limit of one check row, and the default of one bash call
}

// ConfigFromEnv reads the environment and removes the token from it.
func ConfigFromEnv() Config {
	c := Config{URL: os.Getenv("FLEET_URL"), Token: os.Getenv("FLEET_TOKEN"), Dir: os.Getenv("WORKDIR"),
		AgentCmd: os.Getenv("FLEET_AGENT_CMD")}
	_ = os.Unsetenv("FLEET_TOKEN")
	return c
}

func (c *Config) defaults() {
	set := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	set(&c.Beat, 500*time.Millisecond)
	set(&c.Checkpoint, 2*time.Minute)
	set(&c.Backoff, 500*time.Millisecond)
	set(&c.StartWait, 2*time.Minute)
	set(&c.RowTimeout, 10*time.Minute)
	if c.Dir == "" {
		c.Dir = "/work"
	}
	c.URL = strings.TrimRight(c.URL, "/")
}

// ErrStopped means this attempt may no longer run: stop, lost lease, or replaced.
var ErrStopped = errors.New("attempt is over")

var errTimeLimit = errors.New("time limit")

// ExitStopped is the exit code for ErrStopped.
const ExitStopped = 10

// Main is `fleet worker`; it returns the exit code. Cancel ctx on SIGTERM.
func Main(ctx context.Context) int {
	err := Run(ctx, ConfigFromEnv())
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrStopped):
		log.Print("worker: ", err)
		return ExitStopped
	}
	log.Print("worker: no result: ", err)
	return 1
}

type worker struct {
	cfg     Config
	spec    api.Spec
	repo    string
	home    string
	tmp     string
	pure    pristine               // check: what every row's checkout is made from
	ran     bool                   // check: a row has run
	before  map[string]fact.Result // check: what the rows said without the change
	term    chan struct{}          // a SIGTERM that may not be believed
	http    *http.Client
	procs   procs
	over    context.CancelCauseFunc // ends the attempt
	waiting atomic.Bool             // the last model call was put off (429): time that passes is not the job's fault
	ready   atomic.Bool             // the checkout is there: from now on time is spent on the job itself
}

// Run carries out one attempt. Nil means the controller has the result.
func Run(ctx context.Context, cfg Config) error {
	cfg.defaults()
	if cfg.URL == "" || cfg.Token == "" {
		return errors.New("FLEET_URL and FLEET_TOKEN are required")
	}
	if err := harden(); err != nil {
		if os.Getenv("FLEET_WORKER_ALLOW_UNSAFE") != "1" {
			return fmt.Errorf("refusing to run untrusted code beside the attempt token: %w", err)
		}
		log.Print("worker: UNSAFE: ", err)
	}
	life, over := context.WithCancelCause(ctx)
	defer over(nil)
	w := &worker{cfg: cfg, over: over, repo: filepath.Join(cfg.Dir, "repo"), home: filepath.Join(cfg.Dir, "home"),
		tmp: filepath.Join(cfg.Dir, "tmp"), term: make(chan struct{}, 1), procs: procs{live: map[int]bool{}},
		http: newClient()}
	if os.Getpid() == 1 {
		w.ownSignals()
	}
	if err := w.emptyDirs(); err != nil {
		return err
	}

	asked := time.Now()
	start, cancel := context.WithTimeout(life, cfg.StartWait)
	err := w.retry(start, func() error {
		asked = time.Now()
		b, err := w.call(start, http.MethodGet, "/attempt", "", nil, 30*time.Second)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, &w.spec)
	})
	cancel()
	if err != nil {
		return stopCause(life, err)
	}
	if w.spec.LeaseSecs <= 0 {
		return errors.New("spec has no lease")
	}
	go w.heartbeat(life, asked)
	go w.procs.reap(life)

	work, cancelWork := context.WithCancelCause(life)
	defer cancelWork(nil)
	if w.spec.LimitSecs > 0 {
		t := time.AfterFunc(time.Duration(w.spec.LimitSecs)*time.Second, func() { cancelWork(errTimeLimit) })
		defer t.Stop()
	}
	type answer struct {
		res *api.Result
		err error
	}
	done := make(chan answer, 1)
	go func() {
		res, err := w.do(work)
		done <- answer{res, err}
	}()
	var a answer
	select {
	case a = <-done:
		if a.err != nil && work.Err() != nil {
			a = answer{err: context.Cause(work)}
		}
	case <-work.Done():
		a.err = context.Cause(work)
	}
	w.procs.killAll()
	if life.Err() != nil {
		return stopCause(life, a.err)
	}
	if errors.Is(a.err, errTimeLimit) && w.ready.Load() && !w.waiting.Load() {
		a = answer{res: wrong("time limit")}
	}
	if a.err != nil {
		return a.err
	}
	if w.spec.Kind != "build" {
		a.res.Subject = w.spec.Subject // checkout has verified it
	}
	a.res.Detail = string(redact([]byte(a.res.Detail)))
	body, err := json.Marshal(a.res)
	if err != nil {
		return err
	}
	err = w.retry(life, func() error {
		_, err := w.call(life, http.MethodPost, "/attempt/result", "application/json", body, time.Minute)
		return err
	})
	if err != nil {
		return stopCause(life, err)
	}
	return nil
}

// stopCause prefers the reason the attempt ended over the error that this caused.
func stopCause(life context.Context, err error) error {
	if life.Err() == nil {
		return err
	}
	if c := context.Cause(life); errors.Is(c, ErrStopped) {
		return c
	}
	return fmt.Errorf("%w: %v", ErrStopped, context.Cause(life)) // the pod is being deleted
}

func (w *worker) do(ctx context.Context) (*api.Result, error) {
	if err := w.checkout(ctx); err != nil {
		return nil, err
	}
	w.ready.Store(true)
	switch w.spec.Kind {
	case "build":
		return w.build(ctx)
	case "review":
		return w.review(ctx)
	case "check":
		return w.check(ctx)
	}
	return nil, fmt.Errorf("unknown kind %q", w.spec.Kind)
}

func wrong(format string, a ...any) *api.Result {
	return &api.Result{Outcome: "wrong", Detail: fmt.Sprintf(format, a...)}
}

// heartbeat ends the attempt on a stop, when the controller says it is over, or when no heartbeat got
// through for the length of the lease. The lease is counted from when a request was sent, so
// the worker always gives up before the controller may hand the job to another one.
func (w *worker) heartbeat(ctx context.Context, last time.Time) {
	lease := time.Duration(w.spec.LeaseSecs) * time.Second
	for {
		left := time.Until(last.Add(lease))
		if left <= 0 {
			w.over(fmt.Errorf("%w: no heartbeat for %s", ErrStopped, lease))
			return
		}
		sent := time.Now()
		b, err := w.call(ctx, http.MethodPost, "/attempt/heartbeat?wait", "", nil, min(left, 5*time.Second))
		var hb api.Heartbeat
		if err == nil && json.Unmarshal(b, &hb) == nil {
			if hb.Stop {
				w.over(fmt.Errorf("%w: stop", ErrStopped))
				return
			}
			last = sent
		}
		select {
		case <-ctx.Done():
			return
		case <-w.term:
		case <-time.After(max(0, min(w.cfg.Beat, time.Until(last.Add(lease))))):
		}
	}
}

// statusError is an answer other than 200.
type statusError struct {
	code  int
	body  string
	after time.Duration // retry-after
}

func (e *statusError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.code, tail(e.body, 300)) }

// call makes one request to the controller. 401, 409 and 410 end the attempt.
func (w *worker) call(ctx context.Context, method, path, ctype string, body []byte, limit time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, w.cfg.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+w.cfg.Token)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if strings.HasPrefix(path, "/model/") {
		req.Header.Set("anthropic-version", "2026-10-21")
	}
	resp, err := w.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := bodycap.ReadForgeBodyUpTo(resp.Body, path, 64<<20)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return b, nil
	case http.StatusUnauthorized, http.StatusConflict, http.StatusGone:
		err := fmt.Errorf("%w: %s answered %d", ErrStopped, path, resp.StatusCode)
		w.over(err)
		return nil, err
	}
	secs, _ := strconv.ParseFloat(resp.Header.Get("retry-after"), 64)
	return nil, &statusError{resp.StatusCode, string(b), time.Duration(secs * float64(time.Second))}
}

// retry repeats f with growing waits until it works, the attempt is over, or the answer is a refusal
// that repeating cannot change.
func (w *worker) retry(ctx context.Context, f func() error) error {
	wait := w.cfg.Backoff
	for {
		err := f()
		if err == nil || errors.Is(err, ErrStopped) {
			w.waiting.Store(false)
			return err
		}
		pause := wait/2 + rand.N(wait/2+1)
		var se *statusError
		if errors.As(err, &se) {
			if se.code < 500 && se.code != http.StatusTooManyRequests && se.code != http.StatusRequestTimeout {
				return err
			}
			pause = max(pause, se.after)
			w.waiting.Store(se.code == http.StatusTooManyRequests)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("gave up: %w", err)
		case <-time.After(pause):
		}
		wait = min(2*wait, 60*w.cfg.Backoff)
	}
}

// childEnv is everything a child process is told: an allowlist, never the token.
func (w *worker) childEnv() []string {
	env := []string{"HOME=" + w.home, "WORKDIR=" + w.cfg.Dir, "TMPDIR=" + w.tmp, "GOCACHE=" + w.goCache()}
	for _, k := range []string{"PATH", "LANG", "GOMODCACHE", "GOPROXY", "GOFLAGS", "GOTOOLCHAIN", "GODEBUG"} {
		v, ok := os.LookupEnv(k)
		if ok && w.spec.Kind == "check" {
			// One row must not be able to plant a program or a module for the next.
			switch k {
			case "PATH":
				v = strings.Join(slices.DeleteFunc(filepath.SplitList(v), alterable), ":")
			case "GOMODCACHE":
				ok = !alterable(v)
			}
		}
		if ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// newClient makes the client that carries the token. Only the controller is ever called: no proxy, and no redirect that could carry the
// token away.
func newClient() *http.Client {
	return &http.Client{
		Transport:     &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
