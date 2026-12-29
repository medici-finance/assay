package control

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// The pool of Codex logins. OpenBao holds the logins, the table logins says who has which, and both say it before a worker gets one:
//
//	dispatch   the attempt and its hold on a free login, in one transaction
//	reserve    OpenBao: reserved_by, by compare-and-swap; then marked; then the pod is made
//	LoginFor   the worker asks for its job and gets the login
//	SaveLogin  each time Codex has renewed it
//	giveBack   the attempt is over and its pod gone: OpenBao, then the table
//
// Each step can be repeated, so a controller that dies between two of them leaves nothing that the next one cannot finish. A login whose
// worker may still run is never given on: a refresh token works once, and two workers with one login would end it.
const (
	loginLook  = time.Second
	loginPause = 5 * time.Second  // after OpenBao has failed
	loginSync  = 30 * time.Second // between two looks at what is in OpenBao
	loginTime  = 25 * time.Second // for one step, with all its repeats
	loginRest  = time.Hour        // of a login at its limit, if Codex does not say until when
	privateFor = time.Hour        // how long the forge's word that the repository is private counts
)

// logins is what a controller remembers of the pool. All of it can be lost.
type logins struct {
	uid     atomic.Pointer[string]
	trouble atomic.Pointer[string] // with OpenBao, in words
	private atomic.Int64           // when the forge last said that the repository is private, in Unix seconds; 0 = it has not, or said no
	public  atomic.Bool            // it said that it is not
	synced  time.Time
	poke    chan struct{}
	one     sync.Map // name -> *sync.Mutex: one step at a time
}

var loginName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// mark is what stands in reserved_by. The number of the save is in it so that a late, older save cannot take the place of a newer one.
func mark(uid string, attempt, save int64) string {
	return fmt.Sprintf("assay-fleet %s attempt %d save %d", uid, attempt, save)
}

var markText = regexp.MustCompile(`^assay-fleet ([0-9a-f]{32}) attempt ([0-9]{1,18}) save ([0-9]{1,19})$`)

func unmark(s string) (uid string, attempt, save int64) {
	if m := markText.FindStringSubmatch(s); m != nil {
		attempt, _ = strconv.ParseInt(m[2], 10, 64)
		save, _ = strconv.ParseInt(m[3], 10, 64)
		return m[1], attempt, save
	}
	return "", 0, 0
}

func (c *Controller) fleetUID(ctx context.Context) (string, error) {
	if p := c.logins.uid.Load(); p != nil {
		return *p, nil
	}
	var uid string
	if err := c.DB.QueryRow(ctx, `SELECT fleet_uid FROM control`).Scan(&uid); err != nil {
		return "", err
	}
	c.logins.uid.Store(&uid)
	return uid, nil
}

// only runs f while no other step of this login runs here.
func (c *Controller) only(name string, f func() error) error {
	v, _ := c.logins.one.LoadOrStore(name, &sync.Mutex{})
	v.(*sync.Mutex).Lock()
	defer v.(*sync.Mutex).Unlock()
	return f()
}

// keepLogins looks after the pool for as long as this controller leads, also during a stop: that is when the logins come back. It is no part
// of the loop, so that a slow OpenBao holds up neither other work nor a stop.
func (c *Controller) keepLogins(ctx context.Context) {
	for ctx.Err() == nil {
		wait := loginLook
		if err := c.loginStep(ctx); err != nil && ctx.Err() == nil {
			c.Log.Warn("the pool of Codex logins", "err", err)
			wait = loginPause
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		case <-c.logins.poke:
		}
	}
}

// loginStep does what is due.
func (c *Controller) loginStep(ctx context.Context) error {
	type due struct {
		name    string
		attempt int64
		live    bool
		pod     string
		over    bool
	}
	// A worker gives up when it has heard nothing for the length of its lease, even where the cluster cannot reach its node.
	rows, err := c.DB.Query(ctx, `SELECT l.name, a.id, a.live, a.pod, coalesce(a.ended_at<clock_timestamp()-$1::float8*interval '1 second',false)
		FROM logins l JOIN attempts a ON a.id=l.holder WHERE NOT a.live OR NOT l.marked ORDER BY l.name`, (c.Cfg.Lease + time.Second).Seconds())
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (d due, err error) {
		return d, r.Scan(&d.name, &d.attempt, &d.live, &d.pod, &d.over)
	})
	if err != nil {
		return err
	}
	there := map[string]bool{}
	if slices.ContainsFunc(all, func(d due) bool { return !d.live && d.over }) {
		short, cancel := context.WithTimeout(ctx, 20*time.Second)
		pods, err := c.Pods.List(short)
		cancel()
		if err != nil {
			return fmt.Errorf("which workers are gone: %w", err)
		}
		for _, p := range pods {
			there[p.Name] = true
		}
	}
	errs := make([]error, len(all)+1)
	var wg sync.WaitGroup
	do := func(i int, f func(context.Context) error) {
		wg.Go(func() {
			sc, cancel := context.WithTimeout(ctx, loginTime)
			defer cancel()
			errs[i] = f(sc)
		})
	}
	for i, d := range all {
		switch {
		case d.live:
			do(i, func(ctx context.Context) error {
				return c.only(d.name, func() error { return c.reserve(ctx, d.name, d.attempt) })
			})
		case d.over && !there[d.pod]:
			do(i, func(ctx context.Context) error {
				return c.only(d.name, func() error { return c.giveBack(ctx, d.name, d.attempt) })
			})
		}
	}
	looked := time.Since(c.logins.synced) >= loginSync || c.loginTrouble() != ""
	if looked {
		do(len(all), c.syncLogins)
	}
	wg.Wait()
	err = errors.Join(errs...)
	if ctx.Err() != nil {
		return err
	}
	if looked && errs[len(all)] == nil {
		c.logins.synced = time.Now()
	}
	text := ""
	if i := slices.IndexFunc(errs, func(e error) bool { return e != nil }); i >= 0 {
		text = clean(redact.String(errs[i].Error()))
	}
	if looked || text != "" {
		c.logins.trouble.Store(&text)
	}
	return err
}

// loginTrouble is what is wrong with OpenBao, "" when it works.
func (c *Controller) loginTrouble() string {
	if p := c.logins.trouble.Load(); p != nil {
		return *p
	}
	return ""
}

func (c *Controller) wakeLogins() {
	select {
	case c.logins.poke <- struct{}{}:
	default:
	}
}

// change reads a login and writes it back as f leaves it, until OpenBao has said that it did. f returns false when nothing is to be written.
// After an answer that got lost it reads again, so f sees whether its own write is already there.
func (c *Controller) change(ctx context.Context, name string, f func(e *bao.Entry) (bool, error)) (version int, err error) {
	err = c.Pool.With(ctx, func(s bao.Session) error {
		var last error
		for range 5 {
			e, err := s.Read(ctx, name)
			if err == nil || errors.Is(err, bao.ErrNone) {
				var write bool
				if errors.Is(err, bao.ErrNone) {
					return err
				}
				if l, err := codex.Read(e.Auth); err == nil {
					redact.Hide(l.Secrets...)
				}
				if write, err = f(&e); err != nil || !write {
					version = e.Version
					return err
				}
				if version, err = s.Write(ctx, name, e); err == nil {
					return nil
				}
			}
			if last = err; ctx.Err() != nil {
				break
			}
			sleep(ctx, 200*time.Millisecond)
		}
		return last
	})
	return version, err
}

// unfit: the login cannot be used now, for a reason that is not the job's.
type unfit struct{ state, note string }

func (u *unfit) Error() string { return u.note }

// judge says what a login in OpenBao is worth to this fleet.
func judge(uid string, e bao.Entry) (l codex.Login, err error) {
	if l, err = codex.Read(e.Auth); err != nil {
		return l, &unfit{"refused", err.Error()}
	}
	redact.Hide(l.Secrets...)
	if who, _, _ := unmark(e.Reserved); e.Reserved != "" && who != uid {
		return l, &unfit{"elsewhere", fmt.Sprintf("somebody else has reserved it: %.100s", clean(redact.String(e.Reserved)))}
	}
	return l, nil
}

// reserve writes into OpenBao who has the login. A mark of this fleet that is there already is of an attempt that has given it back.
func (c *Controller) reserve(ctx context.Context, name string, attempt int64) error {
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return err
	}
	var l codex.Login
	mine := mark(uid, attempt, 0)
	version, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
		var err error
		if l, err = judge(uid, *e); err != nil {
			return false, err
		}
		if l.Kind == codex.ChatGPT && !c.repoPrivate() {
			return false, &unfit{"ok", "a ChatGPT login is not for a repository that others can read"}
		}
		if e.Reserved == mine {
			return false, nil
		}
		e.Reserved = mine
		return true, nil
	})
	var no *unfit
	switch {
	case errors.As(err, &no):
	case errors.Is(err, bao.ErrNone):
		no = &unfit{"refused", "it is not in OpenBao any more"}
	case err != nil:
		return fmt.Errorf("reserving the login %s: %w", name, err)
	default:
		_, err := c.DB.Exec(ctx, `UPDATE logins SET marked=true, version=$3, kind=$4 WHERE name=$1 AND holder=$2`, name, attempt, version, l.Kind)
		c.Wake() // now the pod is made
		return err
	}
	// The job goes on with another login. This one comes back like any other, with what is wrong with it.
	if _, err := c.DB.Exec(ctx, `WITH a AS (UPDATE attempts SET refused=true WHERE id=$2)
		UPDATE logins SET state=$3, note=$4, version=$5, kind=coalesce(nullif($6,''),kind) WHERE name=$1 AND holder=$2`, name, attempt, no.state, no.note, version, l.Kind); err != nil {
		return err
	}
	return c.Lose(ctx, attempt, "the login "+name+" cannot be used: "+no.note)
}

// giveBack frees a login whose worker is gone.
func (c *Controller) giveBack(ctx context.Context, name string, attempt int64) error {
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return err
	}
	first := -1
	version, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
		who, by, _ := unmark(e.Reserved)
		if e.Reserved != "" && (who != uid || by != attempt) {
			return false, nil // not ours to change
		}
		if first < 0 {
			first = e.Version
		}
		if e.Reserved == "" && e.Version > first {
			return false, nil // that was this write, whose answer was lost
		}
		// Written even if there is no mark: a reservation that is still on its way then finds another version, and fails.
		e.Reserved = ""
		return true, nil
	})
	if err != nil && !errors.Is(err, bao.ErrNone) {
		return fmt.Errorf("giving back the login %s: %w", name, err)
	}
	_, err = c.DB.Exec(ctx, `UPDATE logins SET holder=NULL, marked=false, version=$3, since=CASE WHEN state='ok' THEN now() ELSE since END WHERE name=$1 AND holder=$2`, name, attempt, version)
	c.Wake()
	return err
}

// held is the login that an attempt has and may use.
func (c *Controller) held(ctx context.Context, attempt int64) (name string, err error) {
	err = c.DB.QueryRow(ctx, `SELECT name FROM logins WHERE holder=$1 AND marked`, attempt).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrGone
	}
	return name, err
}

// LoginFor gives a live attempt the login that is reserved for it.
func (c *Controller) LoginFor(ctx context.Context, attempt int64) (auth string, err error) {
	name, err := c.held(ctx, attempt)
	if err != nil {
		return "", err
	}
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, loginTime)
	defer cancel()
	err = c.only(name, func() error {
		_, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
			if _, err := judge(uid, *e); err != nil {
				return false, err
			}
			if _, by, _ := unmark(e.Reserved); by != attempt {
				return false, &unfit{"ok", "its reservation is gone from OpenBao"}
			}
			auth = e.Auth
			return false, nil
		})
		return err
	})
	var no *unfit
	lost := errors.As(err, &no) || errors.Is(err, bao.ErrNone)
	// A worker that waits in vain for OpenBao and gives up is no loss of the job's either.
	if _, qerr := c.DB.Exec(ctx, `UPDATE attempts SET refused=$2 WHERE id=$1 AND refused<>$2`, attempt, err != nil); qerr != nil {
		return "", qerr
	}
	if lost {
		return "", errors.Join(c.Lose(ctx, attempt, fmt.Sprintf("the login %s cannot be used: %v", name, err)), ErrGone)
	}
	return auth, err
}

// SaveLogin keeps a login that Codex has renewed. The old one is dead by now, so nil means that OpenBao has the new one. An attempt that has
// just ended may still save: its login has not been given back yet. n rises from save to save.
func (c *Controller) SaveLogin(ctx context.Context, attempt, n int64, auth string) error {
	now, err := codex.Read(auth)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBad, err)
	}
	redact.Hide(now.Secrets...)
	name, err := c.held(ctx, attempt)
	if err != nil {
		return err
	}
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, loginTime)
	defer cancel()
	return c.only(name, func() error {
		_, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
			who, by, save := unmark(e.Reserved)
			if who != uid || by != attempt {
				return false, ErrGone
			}
			if save >= n || e.Auth == auth {
				return false, nil
			}
			was, err := codex.Read(e.Auth)
			if err != nil {
				return false, fmt.Errorf("%w: the login that is kept cannot be read", ErrBad)
			}
			if was.Kind != now.Kind || was.Account != now.Account || now.Kind == codex.Key {
				return false, fmt.Errorf("%w: that is another login than the one that was given out", ErrBad)
			}
			e.Auth, e.Reserved = auth, mark(uid, attempt, n)
			return true, nil
		})
		if err != nil {
			c.Log.Warn("a renewed Codex login is not saved", "login", name, "attempt", attempt, "err", err)
		} else {
			c.Log.Info("a renewed Codex login is saved", "login", name, "attempt", attempt)
		}
		return err
	})
}

// LoginProblem notes what a worker says is wrong with its login. That costs the job nothing.
func (c *Controller) LoginProblem(ctx context.Context, attempt int64, refused bool, until time.Time, why string) error {
	state, note := "resting", "its usage limit is reached"
	if refused {
		state, note = "refused", "OpenAI refuses it"
	} else if now := time.Now(); until.Before(now.Add(time.Minute)) || until.After(now.AddDate(0, 0, 40)) {
		until = now.Add(loginRest)
	}
	if why = clean(redact.String(why)); why != "" {
		note += fmt.Sprintf(": %.200s", why)
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var name string
		var job int64
		err := tx.QueryRow(ctx, `UPDATE logins SET state=$2, note=$3, since=now(), until=CASE WHEN $2='resting' THEN $4::timestamptz END WHERE holder=$1
			RETURNING name, (SELECT job_id FROM attempts WHERE id=$1)`, attempt, state, note, until).Scan(&name, &job)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGone
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE attempts SET refused=true WHERE id=$1`, attempt); err != nil {
			return err
		}
		return store.Log(ctx, tx, store.Event{Job: job, Attempt: attempt, Kind: "login-" + state, Actor: "controller", Detail: name + ": " + note})
	})
}

// syncLogins takes over what is in OpenBao: a login put there by hand, one that is gone, and one that was mended.
func (c *Controller) syncLogins(ctx context.Context) error {
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return err
	}
	type row struct {
		state   string
		version int
		held    bool
	}
	// Read before the list: a login that is added in between is then not taken for one that is gone.
	known := map[string]row{}
	rows, err := c.DB.Query(ctx, `SELECT name, state, version, holder IS NOT NULL FROM logins`)
	if err != nil {
		return err
	}
	var name string
	var r row
	if _, err := pgx.ForEachRow(rows, []any{&name, &r.state, &r.version, &r.held}, func() error { known[name] = r; return nil }); err != nil {
		return err
	}
	return c.Pool.With(ctx, func(s bao.Session) error {
		names, err := s.List(ctx)
		if err != nil {
			return err
		}
		var errs []error
		for _, name := range names {
			was, ok := known[name]
			delete(known, name)
			if ok && (was.held || was.state != "refused" && was.state != "elsewhere") || !loginName.MatchString(name) {
				continue
			}
			errs = append(errs, c.only(name, func() error {
				e, err := s.Read(ctx, name)
				if errors.Is(err, bao.ErrNone) || err == nil && ok && was.state == "refused" && e.Version == was.version {
					return nil
				}
				if err != nil {
					return err
				}
				l, err := judge(uid, e)
				state, note := "ok", ""
				var no *unfit
				if errors.As(err, &no) {
					state, note = no.state, no.note
				}
				if l.Kind == "" {
					l.Kind = codex.Key // it cannot be read, so nobody will use it
				}
				_, err = c.DB.Exec(ctx, `INSERT INTO logins (name,kind,state,note,version) VALUES ($1,$2,$3,$4,$5)
					ON CONFLICT (name) DO UPDATE SET kind=excluded.kind, state=excluded.state, note=excluded.note, version=excluded.version, until=NULL,
					since=CASE WHEN logins.state=excluded.state THEN logins.since ELSE now() END WHERE logins.holder IS NULL`, name, l.Kind, state, note, e.Version)
				return err
			}))
		}
		for name, r := range known {
			if !r.held {
				_, err := c.DB.Exec(ctx, `DELETE FROM logins WHERE name=$1 AND holder IS NULL`, name)
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	})
}

// freeLogin finds a login for a new attempt a free login, the one that has rested longest. "" if there is none.
func (c *Controller) freeLogin(ctx context.Context, tx pgx.Tx) (name string, err error) {
	if c.loginTrouble() != "" {
		return "", nil
	}
	err = tx.QueryRow(ctx, `SELECT name FROM logins WHERE `+usable+` ORDER BY since, name LIMIT 1 FOR UPDATE SKIP LOCKED`, c.repoPrivate()).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return name, err
}

// usable: $1 says whether the repository is private.
const usable = `holder IS NULL AND (state='ok' OR state='resting' AND until<=now()) AND (kind<>'chatgpt' OR $1)`

// repoPrivate: OpenAI allows a ChatGPT login only where outsiders cannot read along. Not known is not private.
func (c *Controller) repoPrivate() bool {
	return time.Since(time.Unix(c.logins.private.Load(), 0)) < privateFor
}

// watchRepo asks the forge again and again whether the repository is private.
func (c *Controller) watchRepo(ctx context.Context) {
	for ctx.Err() == nil {
		wait := 5 * time.Minute
		if !c.lookAtRepo(ctx) {
			wait = 30 * time.Second
		}
		sleep(ctx, wait)
	}
}

func (c *Controller) lookAtRepo(ctx context.Context) (sure bool) {
	f, ok := c.Forge.(interface {
		Private(ctx context.Context) (bool, error)
	})
	if !ok {
		return false
	}
	short, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	private, err := f.Private(short)
	if err != nil {
		if ctx.Err() == nil {
			c.Log.Warn("cannot ask the forge whether the repository is private", "err", err)
		}
		return false
	}
	at := int64(0)
	if private {
		at = time.Now().Unix()
	}
	c.logins.private.Store(at)
	c.logins.public.Store(!private)
	return true
}

const waitsForLogin = "Waits for a Codex login: "

// whyNoLogin says in words why no login is free, "" if one is.
func (c *Controller) whyNoLogin(ctx context.Context) (string, error) {
	var all, free, held, rests, refused, away, barred int
	var until *time.Time
	err := c.DB.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+usable+`), count(*) FILTER (WHERE holder IS NOT NULL),
		count(*) FILTER (WHERE holder IS NULL AND state='resting' AND until>now()), min(until) FILTER (WHERE holder IS NULL AND state='resting' AND until>now()),
		count(*) FILTER (WHERE holder IS NULL AND state='refused'), count(*) FILTER (WHERE holder IS NULL AND state='elsewhere'),
		count(*) FILTER (WHERE holder IS NULL AND state='ok' AND kind='chatgpt' AND NOT $1) FROM logins`, c.repoPrivate()).Scan(&all, &free, &held, &rests, &until, &refused, &away, &barred)
	if err != nil {
		return "", err
	}
	if t := c.loginTrouble(); t != "" {
		return waitsForLogin + t, nil
	}
	if free > 0 {
		return "", nil
	}
	if all == 0 {
		return waitsForLogin + "the pool is empty", nil
	}
	if held == all {
		return waitsForLogin + fmt.Sprintf("all %d are in use", all), nil
	}
	var parts []string
	add := func(n int, one, many string) {
		if n == 1 {
			parts = append(parts, "1 "+one)
		} else if n > 1 {
			parts = append(parts, fmt.Sprintf("%d %s", n, many))
		}
	}
	add(held, "is in use", "are in use")
	if rests > 0 {
		at := until.UTC().Format("Jan 2 15:04 UTC")
		add(rests, "is at its limit until "+at, "are at their limit, the first until "+at)
	}
	add(refused, "needs a new login", "need a new login")
	add(away, "is reserved by somebody else", "are reserved by somebody else")
	if c.logins.public.Load() {
		add(barred, "is a ChatGPT login, which may not be used for a public repository", "are ChatGPT logins, which may not be used for a public repository")
	} else {
		add(barred, "is a ChatGPT login, and the forge has not said that the repository is private", "are ChatGPT logins, and the forge has not said that the repository is private")
	}
	return waitsForLogin + strings.Join(parts, "; "), nil
}

// PoolNote is what the owner has to know about the pool as a whole, "" when all is well.
func (c *Controller) PoolNote() string {
	if c.Pool == nil {
		return ""
	}
	var notes []string
	if t := c.loginTrouble(); t != "" {
		notes = append(notes, "OpenBao does not work: "+t+". Workers that run go on; no build or review starts.")
	}
	if c.logins.public.Load() {
		notes = append(notes, "Others can read this repository. OpenAI does not allow a ChatGPT login for that, so only API keys are used.")
	}
	if c.Cfg.CodexRuns > 0 {
		notes = append(notes, fmt.Sprintf("No price is known for the model, so money is not counted. Instead at most %d builds and reviews start in a day.", c.Cfg.CodexRuns))
	}
	return strings.Join(notes, " ")
}

// How a login is added.
const (
	AddNew     = "add"     // a new name, or one whose login is dead
	AddRenew   = "renew"   // only a name that is there and whose login is dead
	AddReplace = "replace" // also in place of one that works
)

var errNoPool = fmt.Errorf("%w: this fleet has no pool of logins; that needs MODEL_LOGIN=codex", ErrNo)

// AddLogin puts a login into OpenBao and the pool.
func (c *Controller) AddLogin(ctx context.Context, by, name, how, auth string) error {
	if c.Pool == nil {
		return errNoPool
	}
	if !loginName.MatchString(name) {
		return fmt.Errorf("%w: a name has up to 40 small letters, digits and dashes", ErrNo)
	}
	l, err := codex.Read(auth)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNo, err)
	}
	redact.Hide(l.Secrets...)
	if l.Kind == codex.ChatGPT && c.logins.public.Load() {
		return fmt.Errorf("%w: others can read this repository, and OpenAI does not allow a ChatGPT login for that. Use an API key", ErrNo)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*loginTime)
	defer cancel()
	return c.only(name, func() error {
		// Two names for one login would be two workers with one login.
		if err := c.Pool.With(ctx, func(s bao.Session) error {
			names, err := s.List(ctx)
			if err != nil {
				return err
			}
			for _, other := range names {
				if other == name {
					continue
				}
				e, err := s.Read(ctx, other)
				if errors.Is(err, bao.ErrNone) {
					continue
				}
				if err != nil {
					return err
				}
				if o, err := codex.Read(e.Auth); err == nil && o.Renews == l.Renews {
					return fmt.Errorf("%w: that login is in the pool already, as %s. Make another one", ErrNo, other)
				}
			}
			return nil
		}); err != nil {
			return failed("looking at the pool", err)
		}
		state, err := c.setAside(ctx, name, "a new login is being stored", how == AddReplace)
		if err != nil {
			return err
		}
		if state == "" && how == AddRenew {
			return fmt.Errorf("%w: there is no login %s", ErrNo, name)
		}
		var version int
		err = c.Pool.With(ctx, func(s bao.Session) error {
			var last error
			for range 5 {
				e, err := s.Read(ctx, name)
				if err != nil && !errors.Is(err, bao.ErrNone) {
					return err
				}
				if last != nil && e.Auth == auth && e.Reserved == "" {
					version = e.Version
					return nil // it was written, and only the answer was lost
				}
				if err == nil && state == "" && how != AddReplace {
					return fmt.Errorf("%w: OpenBao has a login %s that this fleet did not know. Look at it with: fleet codex list", ErrNo, name)
				}
				if version, last = s.Write(ctx, name, bao.Entry{Auth: auth, Version: e.Version}); last == nil {
					return nil
				}
			}
			return last
		})
		if err != nil {
			return failed("storing the login", err)
		}
		return c.DB.Tx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO logins (name,kind,version) VALUES ($1,$2,$3) ON CONFLICT (name) DO UPDATE
				SET kind=excluded.kind, version=excluded.version, state='ok', note='', until=NULL, since=now() WHERE logins.holder IS NULL`, name, l.Kind, version); err != nil {
				return err
			}
			c.Wake()
			return store.Log(ctx, tx, store.Event{Kind: "login-added", Actor: by, Detail: name})
		})
	})
}

// failed keeps apart what the owner did wrong, and what OpenBao says, from what is told as "temporary failure".
func failed(what string, err error) error {
	if errors.Is(err, ErrNo) {
		return err
	}
	return fmt.Errorf("%w: %s: %v", ErrNo, what, err)
}

// setAside makes sure that nobody gets a login while the owner changes it, and says what its state was, "" for one that is not there.
func (c *Controller) setAside(ctx context.Context, name, note string, healthy bool) (state string, err error) {
	err = c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var held bool
		err := tx.QueryRow(ctx, `SELECT state, holder IS NOT NULL FROM logins WHERE name=$1 FOR UPDATE`, name).Scan(&state, &held)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		switch {
		case err != nil:
			return err
		case held:
			return fmt.Errorf("%w: a worker has the login %s now. Try again when it is free", ErrNo, name)
		case state != "refused" && !healthy:
			return fmt.Errorf("%w: the login %s works. Say --replace if it is to be replaced all the same", ErrNo, name)
		}
		// Version -1 is none that OpenBao has: should this end half-way, syncLogins looks at the login anew.
		_, err = tx.Exec(ctx, `UPDATE logins SET state='refused', note=$2, since=now(), until=NULL, version=-1 WHERE name=$1`, name, note)
		return err
	})
	return state, err
}

// RemoveLogin deletes a login, here and in OpenBao. It does not end it at OpenAI.
func (c *Controller) RemoveLogin(ctx context.Context, by, name string) error {
	if c.Pool == nil {
		return errNoPool
	}
	if !loginName.MatchString(name) {
		return fmt.Errorf("%w: no login has that name", ErrNo)
	}
	ctx, cancel := context.WithTimeout(ctx, loginTime)
	defer cancel()
	return c.only(name, func() error {
		state, err := c.setAside(ctx, name, "it is being removed", true)
		if err != nil {
			return err
		}
		if state == "" {
			return fmt.Errorf("%w: there is no login %s", ErrNo, name)
		}
		if err := c.Pool.With(ctx, func(s bao.Session) error { return s.Remove(ctx, name) }); err != nil {
			return failed("removing the login", err)
		}
		return c.DB.Tx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM logins WHERE name=$1 AND holder IS NULL`, name); err != nil {
				return err
			}
			return store.Log(ctx, tx, store.Event{Kind: "login-removed", Actor: by, Detail: name})
		})
	})
}

// ReleaseLogin takes back a login that somebody outside this fleet has reserved, on the owner's word that nobody uses it.
func (c *Controller) ReleaseLogin(ctx context.Context, by, name string) error {
	if c.Pool == nil {
		return errNoPool
	}
	ctx, cancel := context.WithTimeout(ctx, loginTime)
	defer cancel()
	return c.only(name, func() error {
		var away bool
		if err := c.DB.QueryRow(ctx, `SELECT coalesce((SELECT state='elsewhere' AND holder IS NULL FROM logins WHERE name=$1),false)`, name).Scan(&away); err != nil {
			return err
		}
		if !away {
			return fmt.Errorf("%w: no login %s is reserved by somebody else", ErrNo, name)
		}
		version, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
			write := e.Reserved != ""
			e.Reserved = ""
			return write, nil
		})
		if err != nil {
			return failed("releasing the login", err)
		}
		return c.DB.Tx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE logins SET state='ok', note='', since=now(), version=$2 WHERE name=$1 AND holder IS NULL`, name, version); err != nil {
				return err
			}
			c.Wake()
			return store.Log(ctx, tx, store.Event{Kind: "login-released", Actor: by, Detail: name})
		})
	})
}
