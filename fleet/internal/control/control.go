// Package control moves jobs through their stages. The database is the only state; everything here can be killed at any
// moment and started again.
package control

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/kube"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// Config is fixed for the life of the process. Limits that the owner changes live in the control table.
type Config struct {
	Self          string        // host:port at which the other controllers reach this one; "" when there is no other
	Settle        time.Duration // a new controller waits this long before it starts or writes anything
	Repo          string        // owner/name
	Site          forge.Site    // the forge it is on
	URL           string        // how workers reach the controller
	Image         string
	CPU, Memory   string
	MemoryLimit   string
	Disk          string
	CPULimit      string            // "": none
	RuntimeClass  string            // "": the cluster's default
	NodeSelector  map[string]string // nil: any node
	Model         string
	AttemptSecret []byte
	Lease         time.Duration // a worker silent for longer is lost
	BuildLimit    time.Duration
	CheckLimit    time.Duration
	StartLimit    time.Duration // longest wait for a pod to start
	MaxStarting   int           // workers created but not yet heard from; more at once only slow a stop and each other. 0: no limit
	MaxLosses     int           // then the job is held instead of retried forever
	TrainDepth    int           // candidates checked ahead of the one that can land
	ForgeParallel int           // forge writes at the same time; GitHub trips at about 16
	Claim         string        // this repository's short name in the claims shared with the old tools; "": take none
	DataClass     string        // class of the jobs that intake makes; "" is real
	IntakeGap     time.Duration // least time between two intake passes
	Pool          *bao.Config   // where the logins of Codex are; nil: builds and reviews do not run with Codex
	CodexRuns     int           // builds and reviews that may start in a day when the model of Codex has no known price; 0: money is counted
	CodexPublic   bool          // ChatGPT logins also for a repository that others can read
	Principal     string        // roster name of the person for whom the reviewer acts
	WorkerEnv     map[string]string
	// Protected returns why a set of changed paths needs the owner, or "".
	Protected func(changed []string, ownBrief string) string
	// Scope returns which changed paths the brief does not allow, or "". existing are those that were there before.
	Scope func(brief string, changed, existing []string) string
	// NotLow returns why a change is no low-risk one, or "". Such a job lands only when a person has approved it. own are the risk paths that
	// the repository adds itself.
	NotLow func(brief string, changed, own []string) string
}

// Deps are what a controller works with.
type Deps struct {
	Cfg    Config
	DB     *store.DB
	Pods   kube.Pods
	Forge  forge.Forge
	Mirror gitx.Repo
	Log    *slog.Logger
	// Where the logins of Codex are kept. Nil: builds and reviews do not run with Codex.
	Pool *bao.Client
	// Who approves pull requests. It may not be the identity behind Forge, which lands code.
	// Nil: nothing is approved on the forge, and what is owed stays in the database.
	Reviewer *Identity
}

// Identity is one account on the forge.
type Identity struct {
	Login  string // as the forge shows it, "<app>[bot]" for an App
	Number int64  // of the account; 0 is not known
	Forge  forge.Forge
}

// Controller runs the loop. Several may be alive; only the one holding the database lock acts.
type Controller struct {
	Deps

	wake     chan struct{}
	git      sync.Mutex // ref updates and object imports, one at a time
	mainMu   sync.Mutex
	main     string
	mainAt   time.Time
	effectMu sync.Mutex
	inflight map[string]bool // lanes with a forge write running
	pauseTo  time.Time
	halted   bool
	leads    atomic.Bool

	accountNote atomic.Pointer[string]
	badReviewer atomic.Bool // the reviewer is the wrong account

	logins logins

	watch    time.Duration   // how often the stop is read when nobody says that it changed
	go_      context.Context // forge writes run under this; a stop cancels it
	cancelGo context.CancelFunc

	landed  map[string]string // job uid -> commit, from main itself
	scanned string            // main as far as landed was read
}

// New makes a controller that is not yet running.
func New(d Deps) *Controller {
	c := &Controller{Deps: d, logins: logins{kept: map[int64]renewal{}, poke: make(chan struct{}, 1), owner: make(chan struct{}, 1)}, watch: api.StopLook, wake: make(chan struct{}, 1), inflight: map[string]bool{}, landed: map[string]string{}}
	c.go_, c.cancelGo = context.WithCancel(context.Background())
	if d.Pool != nil {
		d.Pool.Warn = func(msg string, err error) { d.Log.Warn(msg, "err", err) }
	}
	return c
}

// Leads says whether this controller runs the loop.
func (c *Controller) Leads() bool { return c.leads.Load() }

// Wake makes the loop run now rather than at its next tick.
func (c *Controller) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

const lockID = 7461002

// Run holds the controller lock and ticks until ctx ends. Losing the database connection loses the lock and stops the loop. It ends by itself
// only when this controller must not run with its settings.
func (c *Controller) Run(ctx context.Context) error {
	if err := c.inUse(ctx); errors.Is(err, errInUse) {
		return err
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	wg.Add(1)
	go func() { defer wg.Done(); c.watchStop(ctx) }()
	wg.Add(1)
	go func() { defer wg.Done(); c.accounts(ctx) }()
	if c.Pool != nil {
		wg.Go(func() { c.watchRepo(ctx) })
	}
	if c.Cfg.Self != "" {
		wg.Add(1)
		go func() { defer wg.Done(); c.warm(ctx) }()
	}
	for ctx.Err() == nil {
		if err := c.lead(ctx); errors.Is(err, errInUse) {
			return err
		} else if err != nil && ctx.Err() == nil {
			c.Log.Warn("not leading", "err", err)
		}
		sleep(ctx, time.Second)
	}
	return ctx.Err()
}

// warm keeps the mirror of a controller that stands by near main, so that it can take over at once. A slow forge does not hold up that.
func (c *Controller) warm(ctx context.Context) {
	for ; ctx.Err() == nil; sleep(ctx, 30*time.Second) {
		if c.Leads() {
			continue
		}
		if _, err := c.mainWithin(ctx, 30*time.Second); err != nil && ctx.Err() == nil {
			c.Log.Warn("standing by without main", "err", err)
		}
	}
}

// watchStop makes a stop take effect at once, whatever the loop is busy with and whichever controller leads.
func (c *Controller) watchStop(ctx context.Context) {
	said := make(chan struct{}, 1)
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Add(1)
	go func() { defer wg.Done(); c.hearStop(ctx, said) }()
	wait := func() {
		select {
		case <-ctx.Done():
		case <-said:
		case <-time.After(c.watch):
		}
	}
	for ; ctx.Err() == nil; wait() {
		var stopped bool
		qc, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.DB.QueryRow(qc, `SELECT stopped FROM control`).Scan(&stopped)
		cancel()
		if err != nil {
			continue
		}
		c.Halt(stopped)
		if stopped {
			pc, cancel := context.WithTimeout(ctx, 20*time.Second)
			if err := c.Pods.DeleteAll(pc); err != nil && ctx.Err() == nil {
				c.Log.Warn("deleting pods during the stop; trying again", "err", err)
			}
			cancel()
		}
	}
}

// hearStop says when the database announces a stop, so that forge writes on their way are cancelled within milliseconds. It is only
// the quicker way: without it watchStop still looks by itself.
func (c *Controller) hearStop(ctx context.Context, said chan<- struct{}) {
	listen := func() error {
		conn, err := c.DB.Acquire(ctx)
		if err != nil {
			return err
		}
		defer conn.Release()
		defer func() { _ = conn.Conn().Close(context.WithoutCancel(ctx)) }() // nobody else is to get one that listens
		if _, err := conn.Exec(ctx, "LISTEN "+store.StopChannel); err != nil {
			return err
		}
		for {
			select { // also at the start: a stop may have come just before
			case said <- struct{}{}:
			default:
			}
			if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
				return err
			}
		}
	}
	for ; ctx.Err() == nil; sleep(ctx, time.Second) {
		if err := listen(); err != nil && ctx.Err() == nil {
			c.Log.Warn("not told of a stop at once; still looking for one", "err", err)
		}
	}
}

// Halt cancels forge writes on their way, or allows them again.
func (c *Controller) Halt(stopped bool) {
	c.effectMu.Lock()
	defer c.effectMu.Unlock()
	if stopped && !c.halted {
		c.cancelGo()
	}
	if !stopped && c.halted {
		c.go_, c.cancelGo = context.WithCancel(context.Background())
	}
	c.halted = stopped
}

// Halted says whether this controller has seen a stop.
func (c *Controller) Halted() bool {
	c.effectMu.Lock()
	defer c.effectMu.Unlock()
	return c.halted
}

func (c *Controller) lead(ctx context.Context) error {
	conn, err := c.DB.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockID).Scan(&got); err != nil || !got {
		return err
	}
	defer func() { // a pooled connection must not keep the lock
		u, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := conn.Exec(u, `SELECT pg_advisory_unlock($1)`, lockID); err != nil {
			_ = conn.Conn().Close(u)
		}
	}()
	// A leader whose node vanished sends no goodbye. Without these its lock would stay for two hours.
	if _, err := conn.Exec(ctx, `SET tcp_keepalives_idle=5; SET tcp_keepalives_interval=3; SET tcp_keepalives_count=3`); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `UPDATE control SET leader=$1`, c.Cfg.Self); err != nil {
		return err
	}
	if err := c.inUse(ctx); err != nil { // the leader before may have given some out since the start
		return err
	}
	c.leads.Store(true)
	defer c.leads.Store(false)
	// Workers of a database that was since restored may still run. Attempt numbers start above the clock's seconds, so that none is
	// given out twice and no old token opens a new attempt.
	if _, err := conn.Exec(ctx, `SELECT setval('attempts_id_seq', greatest((SELECT last_value FROM attempts_id_seq), extract(epoch FROM now())::bigint))`); err != nil {
		return err
	}
	// A stop pressed while no controller answered is asked again every second or two. Let it arrive before anything is written.
	sleep(ctx, c.Cfg.Settle)
	c.Log.Info("leading")
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	if c.Pool != nil {
		wg.Go(func() { c.keepLogins(ctx) })
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		// The lock lives as long as this connection.
		pc, done := context.WithTimeout(ctx, 5*time.Second)
		err := conn.Conn().Ping(pc)
		done()
		if err != nil {
			return fmt.Errorf("lost the controller lock: %w", err)
		}
		c.Tick(ctx, &wg)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		case <-c.wake:
		}
	}
}

// Tick runs each step once. A failing step is logged and does not block the others.
func (c *Controller) Tick(ctx context.Context, wg *sync.WaitGroup) {
	step := func(name string, f func(context.Context) error) {
		sc, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		if err := f(sc); err != nil && ctx.Err() == nil {
			c.Log.Warn("step failed", "step", name, "err", err)
		}
	}
	var stopped bool
	if err := c.DB.QueryRow(ctx, `SELECT stopped FROM control`).Scan(&stopped); err != nil {
		c.Log.Warn("cannot read the stop", "err", err)
		return // unknown is not "go"
	}
	if stopped {
		return // watchStop does the rest
	}
	step("pods", c.pods)
	step("train", c.train)
	step("built", c.built)
	step("intake", c.intake)
	step("explain", c.explain)
	step("claims", c.claims)
	step("dispatch", c.dispatch)
	step("effects", func(context.Context) error { return c.startEffects(ctx, wg) }) // they outlive the step
}

type liveAttempt struct {
	id, job     int64
	kind, pod   string
	age, silent float64
	ran         bool
	waits       bool // for its login: until OpenBao has the reservation there is no pod
}

// pods compares live attempts with the pods that exist, and repairs the difference in either direction.
func (c *Controller) pods(ctx context.Context) error {
	// Attempts are read before pods: an attempt made after the pod list would look as if its pod were missing.
	rows, err := c.DB.Query(ctx, `SELECT id, job_id, kind, pod, extract(epoch FROM now()-started_at)::float8,
		extract(epoch FROM now()-seen_at)::float8, running_at IS NOT NULL, coalesce((SELECT NOT marked FROM logins WHERE holder=attempts.id),false) FROM attempts WHERE live`)
	if err != nil {
		return err
	}
	live, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (a liveAttempt, err error) {
		return a, r.Scan(&a.id, &a.job, &a.kind, &a.pod, &a.age, &a.silent, &a.ran, &a.waits)
	})
	if err != nil {
		return err
	}
	pods, err := c.Pods.List(ctx)
	if err != nil {
		return err
	}
	byName := map[string]kube.Pod{}
	for _, p := range pods {
		byName[p.Name] = p
	}
	var errs []error
	for _, a := range live {
		p, ok := byName[a.pod]
		delete(byName, a.pod)
		switch {
		case a.waits:
			if a.age > c.Cfg.StartLimit.Seconds() {
				_, err := c.DB.Exec(ctx, `UPDATE attempts SET refused=true WHERE id=$1`, a.id)
				errs = append(errs, err, c.Lose(ctx, a.id, "no login could be reserved: "+c.loginTrouble()))
			}
		case !ok && !a.ran:
			// Chosen but never started: the controller died in between, or the cluster refused. Creating is repeatable.
			err := c.create(ctx, a.id, a.job, a.kind, a.pod)
			if err != nil && a.age > c.Cfg.StartLimit.Seconds() {
				err = c.Lose(ctx, a.id, "the cluster refused the pod: "+err.Error())
			}
			errs = append(errs, err)
		case !ok:
			errs = append(errs, c.Lose(ctx, a.id, "pod disappeared"))
		case !a.ran && p.Phase == "Failed" && p.Exit == api.ExitAlone && a.age <= c.Cfg.StartLimit.Seconds():
			// It found no controller, as when this one was just starting, and did nothing. The same attempt gets a new pod at the next tick.
			// Each one waits twice as long as the one before, so that a cluster in trouble is not flooded.
			if time.Since(p.Created).Seconds() >= a.age/2 {
				errs = append(errs, c.Pods.Delete(ctx, a.pod))
			}
		case p.Phase == "Failed" || p.Phase == "Succeeded":
			errs = append(errs, c.Lose(ctx, a.id, "pod ended without a result: "+p.Reason), c.Pods.Delete(ctx, a.pod))
		case p.Leaving:
			errs = append(errs, c.Lose(ctx, a.id, "pod was deleted"))
		case a.ran && a.silent > c.Cfg.Lease.Seconds():
			errs = append(errs, c.Lose(ctx, a.id, "worker went silent"), c.Pods.Delete(ctx, a.pod))
		case !a.ran && a.age > c.Cfg.StartLimit.Seconds():
			errs = append(errs, c.Lose(ctx, a.id, "pod did not start: "+p.Reason), c.Pods.Delete(ctx, a.pod))
		}
	}
	// What is left belongs to no live attempt.
	for name, p := range byName {
		if p.Leaving {
			continue
		}
		var isLive bool
		if err := c.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attempts WHERE pod=$1 AND live)`, name).Scan(&isLive); err != nil {
			return err
		}
		if !isLive {
			errs = append(errs, c.Pods.Delete(ctx, name))
		}
	}
	return errors.Join(errs...)
}

// stageAfterLoss is where a job waits for its next attempt.
func stageAfterLoss(state string) string {
	if state == "building" {
		return "queued"
	}
	return state
}

// Lose ends a live attempt that produced nothing. It is never counted as a wrong result.
func (c *Controller) Lose(ctx context.Context, attempt int64, why string) error {
	why = clean(why)
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var job int64
		if err := tx.QueryRow(ctx, `SELECT job_id FROM attempts WHERE id=$1`, attempt).Scan(&job); err != nil {
			return err
		}
		var refused bool
		if err := tx.QueryRow(ctx, `SELECT refused FROM attempts WHERE id=$1`, attempt).Scan(&refused); err != nil {
			return err
		}
		var state string
		var losses, turned int
		if err := tx.QueryRow(ctx, `SELECT state, losses, turned FROM jobs WHERE id=$1 FOR UPDATE`, job).Scan(&state, &losses, &turned); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE attempts SET live=false, outcome='lost', detail=$2, ended_at=now() WHERE id=$1 AND live`, attempt, why)
		if err != nil || tag.RowsAffected() == 0 {
			return err // someone else ended it first
		}
		if err := store.Log(ctx, tx, store.Event{Job: job, Attempt: attempt, Kind: "attempt-lost", Actor: "controller", Detail: why}); err != nil {
			return err
		}
		to := stageAfterLoss(state)
		if !refused { // that says nothing about the job
			if _, err := tx.Exec(ctx, `UPDATE jobs SET losses=losses+1 WHERE id=$1`, job); err != nil {
				return err
			}
		}
		if !refused && losses+1 >= c.Cfg.MaxLosses {
			to = "held"
			why = fmt.Sprintf("%d workers were lost on this job; last: %s", losses+1, why)
		}
		if refused && turned >= maxTurned {
			var said string
			if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT note FROM logins WHERE holder=$1),'')`, attempt).Scan(&said); err != nil {
				return err
			}
			to = "held"
			why = "A worker of this job has said three times that something is wrong with its Codex login, each time with another attempt, and no other job has met the same. Either its work does that, or OpenAI had trouble while nothing else ran. Let the job go on if you know of such trouble; else look at what its workers did. Last: " + cmp.Or(said, why)
		} else if to != state && refused && c.Pool != nil {
			why = "" // the job waits for a login like any other, and explain says so
		}
		if to == state {
			return nil
		}
		return store.Move(ctx, tx, job, state, to, "controller", why)
	})
}

// RunsToday counts the builds and reviews that have started today or are about to.
const RunsToday = `SELECT count(*) FROM attempts WHERE kind<>'check' AND (running_at>=date_trunc('day',now()) OR live AND running_at IS NULL)`

// noBudget: a tenth of the day's model budget is kept for workers that are running, so that new ones do not start only to wait.
const noBudget = `(SELECT coalesce(sum(usd),0) FROM usage WHERE at>=date_trunc('day',now())) >= 0.9*daily_usd_cap`

// noLogin: a refused login is tried again by a new worker only now and then. Until then nothing starts that would need it.
const noLogin = `coalesce(refused_at>now()-interval '5 minutes',false)`

const budgetReason = "Waits for model budget: today's is used up, or the owner has set none"

// explain says on each waiting job which other jobs it waits for, so that one that can never start is not silent.
func (c *Controller) explain(ctx context.Context) error {
	_, err := c.DB.Exec(ctx, `UPDATE jobs j SET reason=w.why FROM (
		SELECT q.id, coalesce('Waits for '||string_agg(d||' ('||coalesce(p.state,'not submitted')||')', ', ' ORDER BY d) FILTER (WHERE p.state IS DISTINCT FROM 'done'),'') why
		FROM jobs q CROSS JOIN unnest(q.depends) d LEFT JOIN jobs p ON p.repo=q.repo AND p.key=d WHERE q.state='queued' GROUP BY q.id) w
		WHERE j.id=w.id AND j.state='queued' AND j.reason<>w.why AND (w.why<>'' OR j.claim_after IS NULL)`)
	if err != nil {
		return err
	}
	// Said only where no other reason stands, and taken back when there is budget again.
	over, reason := c.dayOver()
	_, err = c.DB.Exec(ctx, `UPDATE jobs j SET reason=CASE WHEN b.out THEN $1 ELSE '' END FROM (SELECT `+over+` AS out FROM control) b
		WHERE j.state IN ('queued','reviewing') AND j.reason=CASE WHEN b.out THEN '' ELSE $1 END`, reason)
	if err != nil || c.Pool == nil {
		return err
	}
	why, err := c.whyNoLogin(ctx)
	if err != nil {
		return err
	}
	_, err = c.DB.Exec(ctx, `UPDATE jobs j SET reason=n.why FROM (SELECT id, CASE WHEN EXISTS (SELECT 1 FROM attempts a WHERE a.job_id=jobs.id AND a.live) THEN '' ELSE $1 END AS why
		FROM jobs WHERE state IN ('queued','reviewing') AND (reason='' OR starts_with(reason,$2))) n WHERE j.id=n.id AND j.reason<>n.why`, why, waitsForLogin)
	return err
}

// dayOver is the question whether today's budget is used up, and what waiting jobs are told then. Without a price there is no money to
// count, and attempts are counted.
func (c *Controller) dayOver() (sql, reason string) {
	if c.Pool != nil && c.Cfg.CodexRuns > 0 {
		return fmt.Sprintf(`(%s)>=%d`, RunsToday, c.Cfg.CodexRuns),
			fmt.Sprintf("Waits for tomorrow: the %d builds and reviews that may start in a day have started", c.Cfg.CodexRuns)
	}
	return noBudget, budgetReason
}

// dispatch fills free slots. Work closest to landing goes first: finishing is the limit, not starting. Only a job that was given a priority
// goes before all others at every step. One whose login was turned away goes last: should that be its own doing, the others are not held up.
func (c *Controller) dispatch(ctx context.Context) error {
	// Asked before the transaction: the stop must never wait for the forge. Without it, reviews and checks still go on.
	main, mainErr := c.Main(ctx)
	over, _ := c.dayOver()
	for {
		var id, job int64
		var kind, pod, login string
		err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			var stopped bool
			var limit, live, starting int
			var broke bool
			// Shares the row with the stop: either this commits first and the stop ends the attempt, or it sees the stop.
			if err := tx.QueryRow(ctx, `SELECT stopped, max_workers, `+over+` OR `+noLogin+` FROM control FOR SHARE`).Scan(&stopped, &limit, &broke); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE running_at IS NULL) FROM attempts WHERE live`).Scan(&live, &starting); err != nil {
				return err
			}
			if stopped || live >= limit || c.Cfg.MaxStarting > 0 && starting >= c.Cfg.MaxStarting {
				return nil
			}
			if c.Pool != nil && !broke {
				var err error
				if login, err = c.freeLogin(ctx, tx); err != nil {
					return err
				}
				broke = login == ""
			}
			var state, subject string
			err := tx.QueryRow(ctx, `
				SELECT j.id, j.state, w.kind, w.subject FROM jobs j CROSS JOIN LATERAL (
				  SELECT 'check' AS kind, 1 AS o, k.sha AS subject FROM candidates k WHERE j.state='ready' AND k.job_id=j.id AND k.verdict='' AND k.head_sha=j.head_sha
				  UNION ALL SELECT 'review', 2, j.head_sha WHERE NOT $4 AND j.state='reviewing'
				  UNION ALL SELECT 'build', 3, '' WHERE $1 AND NOT $4 AND j.state='queued' AND ($2 OR j.claim_at>now()-$3::float8*interval '1 second') AND NOT EXISTS (
				    SELECT 1 FROM unnest(j.depends) d WHERE NOT EXISTS (SELECT 1 FROM jobs p WHERE p.repo=j.repo AND p.key=d AND p.state='done'))
				) w WHERE NOT EXISTS (SELECT 1 FROM attempts a WHERE a.job_id=j.id AND a.live)
				ORDER BY w.kind<>'check' AND j.turned>0, j.priority>0 DESC, w.o, j.priority DESC, j.chain DESC, j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED`, mainErr == nil, c.Cfg.Claim == "", claimStart.Seconds(), broke).Scan(&job, &state, &kind, &subject)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			if kind == "build" {
				// Saved work continues on the base it started from; anything else starts on today's main.
				err := tx.QueryRow(ctx, `SELECT j.base_sha FROM jobs j JOIN bundles b ON b.job_id=j.id AND b.kind='checkpoint' WHERE j.id=$1`, job).Scan(&subject)
				if errors.Is(err, pgx.ErrNoRows) {
					subject, err = main, nil
				}
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE jobs SET base_sha=$2, head_sha='', approved_sha='', approved_by='' WHERE id=$1`, job, subject); err != nil {
					return err
				}
				if err := store.Move(ctx, tx, job, state, "building", "controller", ""); err != nil {
					return err
				}
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT coalesce(max(n),0)+1 FROM attempts WHERE job_id=$1`, job).Scan(&n); err != nil {
				return err
			}
			pod = fmt.Sprintf("job-%d-%d-%s", job, n, kind)
			if err := tx.QueryRow(ctx, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES ($1,$2,$3,$4,$5) RETURNING id`, job, kind, n, subject, pod).Scan(&id); err != nil {
				return err
			}
			if kind == "check" {
				login = ""
			}
			if login != "" {
				if _, err := tx.Exec(ctx, `UPDATE logins SET holder=$2, marked=false, saving=0, state='ok', note='', until=NULL, since=now() WHERE name=$1`, login, id); err != nil {
					return err
				}
			}
			return store.Log(ctx, tx, store.Event{Job: job, Attempt: id, Kind: "attempt-start", Actor: "controller", Detail: kind + " " + pod})
		})
		if err != nil || id == 0 {
			return errors.Join(err, mainErr)
		}
		if login != "" {
			c.wakeLogins() // the pod is made when OpenBao knows who has the login
			continue
		}
		if err := c.create(ctx, id, job, kind, pod); err != nil {
			return err // the next tick tries again
		}
	}
}

func (c *Controller) limit(kind string) time.Duration {
	if kind == "check" {
		return c.Cfg.CheckLimit
	}
	return c.Cfg.BuildLimit
}

func (c *Controller) create(ctx context.Context, attempt, job int64, kind, pod string) error {
	env := map[string]string{"FLEET_URL": c.Cfg.URL, "FLEET_TOKEN": c.Token(attempt)}
	for k, v := range c.Cfg.WorkerEnv {
		env[k] = v
	}
	private := ""
	if c.Pool != nil && kind != "check" {
		private = api.LoginDir
		env["FLEET_LOGIN_DIR"] = private
	}
	return c.Pods.Create(ctx, kube.PodSpec{MemoryDir: private, Name: pod, Image: c.Cfg.Image, CPU: c.Cfg.CPU, Memory: c.Cfg.Memory, MemoryLimit: c.Cfg.MemoryLimit, Disk: c.Cfg.Disk,
		CPULimit: c.Cfg.CPULimit, RuntimeClass: c.Cfg.RuntimeClass, NodeSelector: c.Cfg.NodeSelector,
		Env: env, Labels: map[string]string{"fleet/job": strconv.FormatInt(job, 10), "fleet/kind": kind}, LimitSecs: int(c.limit(kind).Seconds()) + 300})
}

// Main returns the forge's main commit, at most two seconds old, with its objects in the mirror.
func (c *Controller) Main(ctx context.Context) (string, error) {
	return c.mainWithin(ctx, 2*time.Second)
}

func (c *Controller) mainWithin(ctx context.Context, age time.Duration) (string, error) {
	c.mainMu.Lock()
	defer c.mainMu.Unlock()
	if c.main != "" && time.Since(c.mainAt) < age {
		return c.main, nil
	}
	sha, err := c.Forge.Fetch(ctx, string(c.Mirror), c.Cfg.Repo)
	if err != nil {
		return "", fmt.Errorf("fetching main: %w", err)
	}
	c.main, c.mainAt = sha, time.Now()
	return sha, nil
}

// ErrGone: the attempt is no longer the job's current one, or the stop is on.
var ErrGone = errors.New("attempt is over")

// ErrBad: the worker sent something that cannot be right.
var ErrBad = errors.New("bad result")

// Seen renews an attempt's lease.
func (c *Controller) Seen(ctx context.Context, attempt int64) error {
	return c.seen(ctx, attempt, false)
}

// seen also notes that the worker has asked for its job, if it has: until then nothing of the job can have run.
func (c *Controller) seen(ctx context.Context, attempt int64, begins bool) error {
	tag, err := c.DB.Exec(ctx, `UPDATE attempts SET seen_at=now(), running_at=CASE WHEN $2 THEN coalesce(running_at,now()) ELSE running_at END WHERE id=$1 AND live`, attempt, begins)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrGone
	}
	return err
}

func attemptRef(id int64) string { return "refs/fleet/attempt/" + strconv.FormatInt(id, 10) }
func earlierRef(id int64) string { return "refs/fleet/earlier/" + strconv.FormatInt(id, 10) }
func headRef(job int64) string   { return "refs/fleet/head/" + strconv.FormatInt(job, 10) }

// old says how to run a candidate's checks without its change. The git lock must be held.
func (c *Controller) old(ctx context.Context, sha, text string, checks []api.Check) (*api.Old, error) {
	p, err := c.Mirror.Parents(ctx, sha)
	if err != nil {
		return nil, err
	}
	if len(p) == 0 { // the first is what it would land on
		return nil, fmt.Errorf("candidate %s has no parent", sha)
	}
	changed, err := c.Mirror.Changed(ctx, p[0], sha)
	if err != nil {
		return nil, err
	}
	existing, err := c.Mirror.Existing(ctx, p[0], changed)
	if err != nil {
		return nil, err
	}
	o := &api.Old{Parent: p[0]}
	o.Restore, o.Drop = brief.Judges(text, changed, existing, checks)
	return o, nil
}

// SpecFor is what the worker of a live attempt is told, with the commit it needs made fetchable.
func (c *Controller) SpecFor(ctx context.Context, attempt int64) (api.Spec, error) {
	if err := c.seen(ctx, attempt, true); err != nil {
		return api.Spec{}, err
	}
	s := api.Spec{Attempt: attempt, RepoPath: "/git/repo", Origin: c.Cfg.Site.Origin(), SubjectRef: attemptRef(attempt), Model: c.Cfg.Model, LeaseSecs: int(c.Cfg.Lease.Seconds())}
	var checks []byte
	var cpSHA string
	var cp []byte
	var built, ask bool
	err := c.DB.QueryRow(ctx, `SELECT a.job_id, a.kind, a.subject, j.key, j.title, j.brief, j.feedback, j.base_sha, j.checks, j.built, j.gate='human' OR (SELECT merge_mode FROM control)='approve', j.tries+1, CASE a.kind WHEN 'review' THEN j.idle ELSE '' END,
		CASE a.kind WHEN 'build' THEN coalesce((SELECT substr(detail,strpos(detail,E'\n')+1)
            FROM events WHERE job_id=j.id AND kind='sent-back' ORDER BY id DESC LIMIT 1),'') ELSE '' END,
        coalesce(b.sha,''), b.data FROM attempts a JOIN jobs j ON j.id=a.job_id LEFT JOIN bundles b ON b.job_id=j.id AND b.kind='checkpoint' AND a.kind='build'
		WHERE a.id=$1 AND a.live`, attempt).Scan(&s.Job, &s.Kind, &s.Subject, &s.Key, &s.Title, &s.Brief, &s.Feedback, &s.Base, &checks, &built, &ask, &s.Try, &s.Idle, &s.OwnerRequest, &cpSHA, &cp)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrGone
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(checks, &s.Checks); err != nil {
		return s, err
	}
	if s.Kind == "check" {
		s.Checks = brief.Runs(s.Checks) // the others are the owner's
	}
	s.LimitSecs = int(c.limit(s.Kind).Seconds())
	if _, err := c.Main(ctx); err != nil {
		return s, err
	}
	c.git.Lock()
	defer c.git.Unlock()
	switch s.Kind {
	case "review":
		if err = c.needHead(ctx, s.Job, s.Subject); err == nil {
			err = c.rejected(ctx, &s)
		}
	case "check":
		if err = c.needCandidate(ctx, s.Subject); err == nil && !built {
			if s.Old, err = c.old(ctx, s.Subject, s.Brief, s.Checks); err == nil {
				s.Old.Ask = ask
			}
		}
	case "build":
		if cpSHA != "" { // resume from saved work when it still fits the base
			got, uerr := c.Mirror.Unbundle(ctx, cp, attemptRef(attempt))
			if gitx.Machine(uerr) {
				return s, uerr // the worker asks again: saved work is not given up for a full disk
			}
			if uerr == nil && got == cpSHA {
				if ok, _ := c.Mirror.Contains(ctx, got, s.Base); ok {
					s.Subject, s.Checkpoint = got, true
				}
			}
		}
		if !s.Checkpoint && s.Feedback != "" {
			if err = c.earlier(ctx, &s); err != nil {
				return s, err
			}
		}
	}
	if err != nil {
		return s, err
	}
	return s, c.Mirror.SetRef(ctx, s.SubjectRef, s.Subject)
}

// rejectedLimit is how much of what earlier reviews said the next one is told, in characters. One of them has at most 4000.
const rejectedLimit = 12000

// rejected adds what earlier reviews of this job and its owner sent back, so that a review sees first whether that was put right and does not
// begin anew each time. If it is too much, the oldest reviews are left out first.
func (c *Controller) rejected(ctx context.Context, s *api.Spec) error {
	rows, err := c.DB.Query(ctx, `SELECT sha, words, owner FROM (SELECT *, sum(length(words)) OVER (ORDER BY owner DESC, id DESC) AS n FROM (
			SELECT id, coalesce(ended_at,started_at) AS at, subject AS sha, detail AS words, false AS owner FROM attempts WHERE job_id=$1 AND kind='review' AND outcome='wrong' AND id<$2
			UNION ALL SELECT id, at, split_part(detail,E'\n',1), substr(detail,strpos(detail,E'\n')+1), true FROM events WHERE job_id=$1 AND kind='sent-back') x) y
		WHERE n<=$3 ORDER BY at, owner, id`, s.Job, s.Attempt, rejectedLimit)
	if err != nil {
		return err
	}
	if s.Rejected, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x api.Rejection, err error) {
		err = r.Scan(&x.Commit, &x.Findings, &x.Owner)
		x.Findings = clean(x.Findings)
		return x, err
	}); err != nil || len(s.Rejected) == 0 {
		return err
	}
	if err := c.DB.QueryRow(ctx, `SELECT coalesce((SELECT detail FROM attempts WHERE job_id=$1 AND kind='build' AND outcome='ok' ORDER BY id DESC LIMIT 1),'')`, s.Job).Scan(&s.Claim); err != nil {
		return err
	}
	s.Claim = clean(s.Claim)
	// Another controller may have made that commit known, and then it is not here. The findings say enough without it.
	if last := s.Rejected[len(s.Rejected)-1].Commit; last != s.Subject && c.Mirror.Has(ctx, last) {
		s.SeenRef = earlierRef(s.Attempt)
		return c.Mirror.SetRef(ctx, s.SeenRef, last)
	}
	return nil
}

// earlier adds the last commit that a build of this job made, so that what was said about it can be put right there. Without one, or with
// one that main no longer holds the base of, the work is done anew.
func (c *Controller) earlier(ctx context.Context, s *api.Spec) error {
	var sha string
	var data []byte
	err := c.DB.QueryRow(ctx, `SELECT sha, data FROM bundles WHERE job_id=$1 AND kind='head'`, s.Job).Scan(&sha, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	got, err := c.Mirror.Unbundle(ctx, data, earlierRef(s.Attempt))
	if gitx.Machine(err) {
		return err // the worker asks again
	}
	if err == nil && got == sha {
		s.Earlier, s.EarlierRef = got, earlierRef(s.Attempt)
	}
	return nil
}

// needHead puts a job's head commit back in the mirror from the database if a restart lost it.
func (c *Controller) needHead(ctx context.Context, job int64, sha string) error {
	if c.Mirror.Has(ctx, sha) {
		return nil
	}
	var data []byte
	if err := c.DB.QueryRow(ctx, `SELECT data FROM bundles WHERE job_id=$1 AND kind='head' AND sha=$2`, job, sha).Scan(&data); err != nil {
		return fmt.Errorf("head of job %d: %w", job, err)
	}
	got, err := c.Mirror.Unbundle(ctx, data, headRef(job))
	if err != nil {
		var base string
		if qerr := c.DB.QueryRow(ctx, `SELECT base_sha FROM jobs WHERE id=$1`, job).Scan(&base); qerr == nil && !c.Mirror.Has(ctx, base) {
			err = fmt.Errorf("%w: its base %s is no longer part of the repository", errRebuild, base) // main was rewritten
		}
	}
	if err == nil && got != sha {
		err = fmt.Errorf("saved bundle holds %s, not %s", got, sha)
	}
	return err
}

// needCandidate rebuilds a candidate, and the ones below it, after a restart. The same inputs give the same commit.
func (c *Controller) needCandidate(ctx context.Context, sha string) error {
	if c.Mirror.Has(ctx, sha) {
		return nil
	}
	var job int64
	var parent, head, uid, key, title string
	var at time.Time
	if err := c.DB.QueryRow(ctx, `SELECT k.job_id, k.parent_sha, k.head_sha, j.uid, j.key, j.title, k.created_at FROM candidates k JOIN jobs j ON j.id=k.job_id WHERE k.sha=$1 AND NOT j.built`, sha).
		Scan(&job, &parent, &head, &uid, &key, &title, &at); errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: nothing is known of %s", errRebuild, sha) // an old main, before it was rewritten
	} else if err != nil {
		return fmt.Errorf("candidate %s: %w", sha, err)
	}
	if err := c.needHead(ctx, job, head); err != nil {
		return err
	}
	if !c.Mirror.Has(ctx, parent) {
		if err := c.needCandidate(ctx, parent); err != nil {
			return err
		}
	}
	got, err := c.Mirror.Merge(ctx, parent, head, landMessage(uid, key, title), at)
	if errors.Is(err, gitx.ErrConflict) || err == nil && got != sha {
		err = fmt.Errorf("%w: it came out as %s, not %s", errRebuild, got, sha)
	}
	return err
}

// errRebuild: a commit cannot be made again as it was, because main was rewritten or git has changed.
var errRebuild = errors.New("cannot be rebuilt")

func landMessage(uid, key, title string) string {
	return fmt.Sprintf("%s\n\nBrief: %s\nFleet-Job: %s\n", oneLine(title), key, uid)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
