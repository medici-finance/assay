package control

import (
	"cmp"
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

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/kube"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// The pool of Codex logins. OpenBao holds the logins, the table logins says who has which, and both say it before a worker gets one:
//
//	dispatch   the attempt and its hold on a free login, in one transaction
//	reserve    OpenBao: reserved_by, by compare-and-swap; then marked; then the pod is made
//	LoginFor   the worker asks for its job and gets the login
//	SaveLogin  each time Codex has renewed it; while OpenBao is away the controller keeps the text and goes on (goOn), also when the worker is gone
//	giveBack   the attempt is over, its pod gone and no save on its way: OpenBao, then the table
//
// Each step can be repeated, so a controller that dies between two of them leaves nothing that the next one cannot finish. A login whose
// worker may still run is never given on: a refresh token works once, and two workers with one login would end it.
const (
	loginLook  = time.Second
	loginPause = 5 * time.Second            // after OpenBao has failed
	loginSync  = 30 * time.Second           // between two looks at what is in OpenBao
	loginTime  = 25 * time.Second           // for one step, with all its repeats
	saveStuck  = loginTime + 10*time.Second // a save that began before that has died with its controller
	saveBeat   = 5 * time.Second            // how often a controller says that it still has a renewal which OpenBao does not have
	saveLost   = 2 * time.Minute            // it has not said so for that long: it has died, and the renewal with it
	maxTurned  = 3                          // attempts of a job that end with trouble of their login which no other job has
	loginRest  = time.Hour                  // of a login at its limit, if Codex does not say until when
	loginOdd   = 15 * time.Minute           // of a login that was turned away for a reason that need not be its own; also of the whole pool
	privateFor = time.Hour                  // how long the forge's word that the repository is private counts
)

// logins is what a controller remembers of the pool. All of it can be lost.
type logins struct {
	uid     atomic.Pointer[string]
	trouble atomic.Pointer[string] // with OpenBao, in words
	turned  atomic.Pointer[string] // what OpenAI has against every login, in words
	saves   atomic.Int64           // renewed logins that are being stored
	kept    map[int64]renewal      // by attempt: what OpenBao does not have yet
	keptMu  sync.Mutex
	dead    atomic.Bool  // this controller has ended: no renewal is stored any more
	private atomic.Int64 // when the forge last said that the repository is private, in Unix seconds; 0 = it has not, or said no
	public  atomic.Bool  // it said that it is not
	synced  time.Time
	poke    chan struct{}
	one     sync.Map      // name -> *sync.Mutex: one step at a time
	owner   chan struct{} // one command of the owner at a time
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

// unlessBusy is only for a step of the pool: it never waits for one login while others need something. The next step comes in a second.
func (c *Controller) unlessBusy(name string, f func() error) error {
	v, _ := c.logins.one.LoadOrStore(name, &sync.Mutex{})
	if !v.(*sync.Mutex).TryLock() {
		return nil
	}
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
				return c.unlessBusy(d.name, func() error { return c.reserve(ctx, d.name, d.attempt) })
			})
		case d.over && !there[d.pod]:
			do(i, func(ctx context.Context) error {
				return c.unlessBusy(d.name, func() error { return c.giveBack(ctx, d.name, d.attempt) })
			})
		}
	}
	looked := time.Since(c.logins.synced) >= loginSync || c.loginTrouble() != ""
	if looked {
		do(len(all), c.syncLogins)
	}
	wg.Wait()
	err = errors.Join(append(errs, c.lookAtTurned(ctx))...)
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
			if err == nil || errors.Is(err, bao.ErrNone) || errors.Is(err, bao.ErrShape) {
				var write bool
				if version = e.Version; err != nil {
					return err
				}
				if l, err := codex.Read(e.Auth); err == nil {
					redact.Hide(l.Secrets...)
				}
				if write, err = f(&e); err != nil || !write {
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
type unfit struct {
	state, note string
	twin        bool
}

func (u *unfit) Error() string { return u.note }

// seen is the version to remember. What is the same login as another is good again when that one is gone, without being changed itself:
// -1 is a version that OpenBao never has, so syncLogins looks at it each time.
func (u *unfit) seen(version int) int {
	if u.twin {
		return -1
	}
	return version
}

// judge says what a login in OpenBao is worth to this fleet.
func judge(uid string, e bao.Entry) (l codex.Login, err error) {
	if l, err = codex.Read(e.Auth); err != nil {
		return l, &unfit{state: "refused", note: err.Error()}
	}
	redact.Hide(l.Secrets...)
	if who, _, _ := unmark(e.Reserved); e.Reserved != "" && who != uid {
		return l, &unfit{state: "elsewhere", note: fmt.Sprintf("somebody else has reserved it: %.100s", clean(redact.String(e.Reserved)))}
	}
	return l, nil
}

// whose says in words who has reserved a login, if that is somebody who may still use it, and "" if not. A mark of this fleet counts for as
// long as its attempt may have a worker, whatever else the table says.
func (c *Controller) whose(ctx context.Context, uid, reserved string) (string, error) {
	who, by, _ := unmark(reserved)
	switch {
	case reserved == "" || who == uid && by == 0:
		return "", nil
	case who != uid:
		return fmt.Sprintf("somebody else has reserved it: %.100s", clean(redact.String(reserved))), nil
	}
	var live, held, known bool
	err := c.DB.QueryRow(ctx, `SELECT coalesce(bool_or(live),false), EXISTS (SELECT 1 FROM logins WHERE holder=$1), count(*)>0 FROM attempts WHERE id=$1`, by).Scan(&live, &held, &known)
	switch {
	case err != nil:
		return "", err
	case !known:
		return fmt.Sprintf("attempt %d of this fleet has reserved it, and the database does not know that one", by), nil
	case live || held:
		return fmt.Sprintf("attempt %d of this fleet has it", by), nil
	}
	return "", nil
}

const twinLock = 7461003

// twin finds the name under which the same login is in the pool already. It holds a lock until tx ends, so that of two names that come at the
// same time, through whichever controller, one sees the other.
func twin(ctx context.Context, tx pgx.Tx, name string, prints []string) (other string, err error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, twinLock); err != nil {
		return "", err
	}
	err = tx.QueryRow(ctx, `SELECT name FROM logins WHERE name<>$1 AND prints && $2::text[] ORDER BY name LIMIT 1`, name, prints).Scan(&other)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return other, err
}

// addPrints keeps what a login was known by before: a copy of it may be older. The number is bounded, as a worker can save often.
const addPrints = `prints=(SELECT coalesce(array_agg(p ORDER BY n),'{}') FROM (SELECT p, max(n) n FROM unnest(logins.prints||$2::text[]) WITH ORDINALITY u(p,n) GROUP BY p ORDER BY max(n) DESC LIMIT 500) x)`

func sameAs(other string) *unfit {
	return &unfit{state: "refused", note: "it is the same login as " + other + ": remove one of the two", twin: true}
}

var errLater = errors.New("a later attempt has reserved the login")

// reserve writes into OpenBao who has the login. A mark of an earlier attempt of this fleet is of one that has given it back.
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
		_, by, _ := unmark(e.Reserved)
		if by > attempt { // whoever wrote that knows more than this controller
			return false, errLater
		}
		if l.Kind == codex.ChatGPT && !c.chatGPTOK() {
			return false, &unfit{state: "ok", note: "a ChatGPT login is not for a repository that others can read"}
		}
		if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			other, err := twin(ctx, tx, name, l.Prints)
			if err == nil && other != "" {
				err = sameAs(other)
			}
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE logins SET `+addPrints+` WHERE name=$1`, name, l.Prints)
			return err
		}); err != nil {
			return false, err
		}
		if by == attempt { // it may have saved since
			return false, nil
		}
		e.Reserved = mine
		return true, nil
	})
	var no *unfit
	switch {
	case errors.As(err, &no):
	case errors.Is(err, bao.ErrNone):
		no = &unfit{state: "refused", note: "it is not in OpenBao any more"}
	case errors.Is(err, bao.ErrShape):
		no = &unfit{state: "refused", note: err.Error()}
	case errors.Is(err, errLater):
		no = &unfit{state: "elsewhere", note: err.Error()}
	case err != nil:
		return fmt.Errorf("reserving the login %s: %w", name, err)
	default:
		_, err := c.DB.Exec(ctx, `UPDATE logins SET marked=true, version=$3, kind=$4 WHERE name=$1 AND holder=$2`, name, attempt, version, l.Kind)
		c.Wake() // now the pod is made
		return err
	}
	// The job goes on with another login. This one comes back like any other, with what is wrong with it, and is looked at anew then.
	tag, err := c.DB.Exec(ctx, `WITH a AS (UPDATE attempts SET refused=true WHERE id=$2 AND EXISTS (SELECT 1 FROM logins WHERE name=$1 AND holder=$2))
		UPDATE logins SET state=$3, note=$4, version=$5, kind=coalesce(nullif($6,''),kind) WHERE name=$1 AND holder=$2`, name, attempt, no.state, no.note, no.seen(version), l.Kind)
	if err != nil || tag.RowsAffected() == 0 {
		return err // it is not this attempt's any more
	}
	return c.Lose(ctx, attempt, "the login "+name+" cannot be used: "+no.note)
}

// giveBack frees a login whose worker is gone. A save that is on its way, here or in another controller, comes first. One that never ended
// belonged to a controller that has died; more than its time is waited for.
func (c *Controller) giveBack(ctx context.Context, name string, attempt int64) error {
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return err
	}
	if waits, err := c.renewalWaits(ctx, uid, name, attempt); err != nil || waits {
		return err
	}
	// From here on no save begins.
	tag, err := c.DB.Exec(ctx, `UPDATE logins SET marked=false, saving=0 WHERE name=$1 AND holder=$2 AND unsaved=0 AND (saving=0 OR saving_at<clock_timestamp()-$3::float8*interval '1 second')`,
		name, attempt, saveStuck.Seconds())
	if err != nil || tag.RowsAffected() == 0 {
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
	bad := ""
	if errors.Is(err, bao.ErrNone) || errors.Is(err, bao.ErrShape) {
		bad = err.Error()
	} else if err != nil {
		return fmt.Errorf("giving back the login %s: %w", name, err)
	}
	_, err = c.DB.Exec(ctx, `UPDATE logins SET holder=NULL, marked=false, version=CASE WHEN version<0 THEN version ELSE $3 END, since=CASE WHEN state='ok' THEN now() ELSE since END,
		state=CASE WHEN $4='' THEN state ELSE 'refused' END, note=CASE WHEN $4='' THEN note ELSE $4 END WHERE name=$1 AND holder=$2`, name, attempt, version, bad)
	c.Wake()
	return err
}

// renewalWaits says whether a renewed login is not in OpenBao yet and a controller still has it: then nothing else happens to the login. If that
// controller has died, the one in OpenBao is dead too, and that is noted.
func (c *Controller) renewalWaits(ctx context.Context, uid, name string, attempt int64) (bool, error) {
	var n int64
	var silent bool
	err := c.DB.QueryRow(ctx, `SELECT unsaved, coalesce(unsaved_at<clock_timestamp()-$3::float8*interval '1 second',true) FROM logins WHERE name=$1 AND holder=$2`,
		name, attempt, saveLost.Seconds()).Scan(&n, &silent)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil // somebody has given it back
	}
	if err != nil || n == 0 {
		return false, err
	}
	if _, here := c.logins.renewal(attempt); here || !silent {
		return true, nil
	}
	var there bool
	if _, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
		who, by, save := unmark(e.Reserved)
		there = who != uid || by != attempt || save >= n // another's mark: then it is not ours to judge
		return false, nil
	}); errors.Is(err, bao.ErrNone) || errors.Is(err, bao.ErrShape) {
		there = true // giveBack says what is wrong
	} else if err != nil {
		return true, fmt.Errorf("whether OpenBao has the renewed login %s: %w", name, err)
	}
	const note = "its last worker renewed it, and OpenBao never got it: the controller that had it has died"
	tag, err := c.DB.Exec(ctx, `UPDATE logins SET unsaved=0, marked=marked AND $5, state=CASE WHEN $5 OR state='refused' THEN state ELSE 'refused' END, note=CASE WHEN $5 OR state='refused' THEN note ELSE $6 END,
		since=CASE WHEN $5 THEN since ELSE now() END, until=CASE WHEN $5 THEN until END, cause=CASE WHEN $5 THEN cause ELSE '' END
		WHERE name=$1 AND holder=$2 AND unsaved=$3 AND coalesce(unsaved_at<clock_timestamp()-$4::float8*interval '1 second',true)`, name, attempt, n, saveLost.Seconds(), there, note)
	return tag.RowsAffected() == 0, err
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
				return false, &unfit{state: "ok", note: "its reservation is gone from OpenBao"}
			}
			auth = e.Auth
			return false, nil
		})
		return err
	})
	var no *unfit
	lost := errors.As(err, &no) || errors.Is(err, bao.ErrNone) || errors.Is(err, bao.ErrShape)
	// A worker that waits in vain for OpenBao and gives up is no loss of the job's either.
	if _, qerr := c.DB.Exec(ctx, `UPDATE attempts SET refused=$2 WHERE id=$1 AND refused<>$2`, attempt, err != nil); qerr != nil {
		return "", qerr
	}
	if lost {
		return "", errors.Join(c.Lose(ctx, attempt, fmt.Sprintf("the login %s cannot be used: %v", name, err)), ErrGone)
	}
	return auth, err
}

// ErrStale: a newer save of the same attempt is there already.
var ErrStale = errors.New("a later save of this login is there already")

// ErrBusy: one save of the attempt is under way and one waits. The worker comes again with what is the newest then.
var ErrBusy = errors.New("the login is being saved already")

// renewal is a renewed login that OpenBao does not have yet. It is in memory only.
type renewal struct {
	n    int64
	auth string
}

func (l *logins) renewal(attempt int64) (renewal, bool) {
	l.keptMu.Lock()
	defer l.keptMu.Unlock()
	r, ok := l.kept[attempt]
	return r, ok
}

// stored forgets a renewal unless a later one has come.
func (l *logins) stored(attempt, n int64) {
	l.keptMu.Lock()
	defer l.keptMu.Unlock()
	if l.kept[attempt].n <= n {
		delete(l.kept, attempt)
	}
}

// keep remembers a renewal and sees to it that somebody goes on storing it.
func (c *Controller) keep(attempt int64, r renewal) {
	c.logins.keptMu.Lock()
	defer c.logins.keptMu.Unlock()
	old, going := c.logins.kept[attempt]
	if going && old.n >= r.n {
		return
	}
	c.logins.kept[attempt] = r
	if !going {
		c.logins.saves.Add(1)
		go func() {
			defer c.logins.saves.Add(-1)
			c.goOn(attempt)
		}()
	}
}

// SaveLogin keeps a login that Codex has renewed. The old one is dead by now, so nil means that OpenBao has the new one. After most errors this
// controller has the only copy, and goes on by itself. An attempt that has just ended may still save: its login has not been given back yet. n
// rises from save to save. The worker may have been stopped and hang up long before OpenBao has answered, so what ctx says does not matter.
func (c *Controller) SaveLogin(ctx context.Context, attempt, n int64, auth string) error {
	now, err := codex.Read(auth)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBad, err)
	}
	c.logins.saves.Add(1)
	defer c.logins.saves.Add(-1)
	ctx = context.WithoutCancel(ctx)
	var name string
	var busy bool
	if err := briefly(ctx, func(ctx context.Context) error {
		err := c.DB.QueryRow(ctx, `WITH o AS (SELECT name, saving_at<clock_timestamp()-$2::float8*interval '1 second' AS stuck, saving FROM logins WHERE holder=$1 AND marked FOR UPDATE),
			b AS (SELECT name, CASE WHEN stuck THEN 0 ELSE saving END AS others FROM o)
			UPDATE logins l SET unsaved=greatest(unsaved,$3), unsaved_at=clock_timestamp(), saving=least(others+1,2), saving_at=CASE WHEN others<2 THEN clock_timestamp() ELSE saving_at END
			FROM b WHERE l.name=b.name RETURNING l.name, b.others>=2`, attempt, saveStuck.Seconds(), n).Scan(&name, &busy)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGone
		}
		return err
	}); err != nil {
		if !errors.Is(err, ErrGone) {
			c.keep(attempt, renewal{n, auth})
		}
		return err
	}
	if busy {
		c.keep(attempt, renewal{n, auth})
		return ErrBusy
	}
	defer func() {
		if err := briefly(ctx, func(ctx context.Context) error {
			_, err := c.DB.Exec(ctx, `UPDATE logins SET saving=greatest(saving-1,0) WHERE name=$1 AND holder=$2`, name, attempt)
			return err
		}); err != nil {
			c.Log.Warn("the login is given back later", "login", name, "err", err)
		}
	}()
	err = c.storeRenewal(ctx, name, attempt, n, auth, now)
	if err != nil {
		c.Log.Warn("a renewed Codex login is not saved", "login", name, "attempt", attempt, "err", err)
	}
	if !settled(err) {
		c.keep(attempt, renewal{n, auth})
	}
	return err
}

// settled: storing it again would change nothing.
func settled(err error) bool {
	return err == nil || errors.Is(err, ErrBad) || errors.Is(err, ErrGone) || errors.Is(err, ErrStale) || errors.Is(err, bao.ErrNone) || errors.Is(err, bao.ErrShape)
}

func briefly(ctx context.Context, f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return f(ctx)
}

// goOn stores the renewal of an attempt, however long OpenBao is away and whatever becomes of the attempt, the worker or the lead. Until then
// the table says that there is one, so nobody gets the login.
func (c *Controller) goOn(attempt int64) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ; ctx.Err() == nil && !c.logins.dead.Load(); sleep(ctx, saveBeat) {
			if r, ok := c.logins.renewal(attempt); ok {
				_ = briefly(ctx, func(ctx context.Context) error { // after an error the next one does it
					if _, err := c.DB.Exec(ctx, `UPDATE logins SET unsaved=greatest(unsaved,$2), unsaved_at=clock_timestamp() WHERE holder=$1 AND marked`, attempt, r.n); err != nil {
						return err
					}
					if _, ok := c.logins.renewal(attempt); ok {
						return nil
					}
					_, err := c.DB.Exec(ctx, `UPDATE logins SET unsaved=0 WHERE holder=$1 AND unsaved<=$2`, attempt, r.n) // it was stored meanwhile
					return err
				})
			}
		}
	}()
	for wait := 500 * time.Millisecond; ; wait = min(2*wait, saveBeat) {
		sleep(ctx, wait)
		r, ok := c.logins.renewal(attempt)
		if !ok || c.logins.dead.Load() {
			return
		}
		var name string
		err := briefly(ctx, func(ctx context.Context) (err error) { name, err = c.held(ctx, attempt); return err })
		if err == nil {
			var now codex.Login
			if now, err = codex.Read(r.auth); err == nil {
				err = c.storeRenewal(ctx, name, attempt, r.n, r.auth, now)
			}
		}
		if settled(err) {
			if err != nil && !errors.Is(err, ErrStale) {
				c.Log.Warn("a renewed Codex login is given up", "login", name, "attempt", attempt, "err", err)
			}
			c.logins.stored(attempt, r.n)
		} else if strings.Contains(err.Error(), "closed pool") {
			c.logins.dead.Store(true)
		}
	}
}

// storeRenewal writes a renewed login into OpenBao, and notes that it is there, or that it never will be.
func (c *Controller) storeRenewal(ctx context.Context, name string, attempt, n int64, auth string, now codex.Login) error {
	return c.only(name, func() error {
		ctx, cancel := context.WithTimeout(ctx, loginTime)
		defer cancel()
		uid, err := c.fleetUID(ctx)
		if err != nil {
			return err
		}
		if _, err := c.DB.Exec(ctx, `UPDATE logins SET unsaved_at=clock_timestamp(), saving_at=CASE WHEN saving>0 THEN clock_timestamp() ELSE saving_at END WHERE name=$1 AND holder=$2`, name, attempt); err != nil { // it may have waited here
			return err
		}
		upTo := n
		_, err = c.change(ctx, name, func(e *bao.Entry) (bool, error) {
			who, by, save := unmark(e.Reserved)
			if who != uid || by != attempt {
				return false, ErrGone
			}
			if e.Auth == auth {
				return false, nil
			}
			was, err := codex.Read(e.Auth)
			if err != nil {
				return false, fmt.Errorf("%w: the login that is kept cannot be read", ErrBad)
			}
			if was.Kind != now.Kind || was.Account != now.Account || now.Kind == codex.Key {
				return false, fmt.Errorf("%w: that is another login than the one that was given out", ErrBad)
			}
			if save >= n {
				upTo = save
				return false, ErrStale
			}
			if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
				other, err := twin(ctx, tx, name, now.Prints)
				if err == nil && other != "" {
					err = fmt.Errorf("%w: that is the login %s", ErrBad, other)
				}
				if err != nil {
					return err
				}
				_, err = tx.Exec(ctx, `UPDATE logins SET `+addPrints+` WHERE name=$1`, name, now.Prints)
				return err
			}); err != nil {
				return false, err
			}
			redact.Hide(now.Secrets...) // not before: anybody can send words
			e.Auth, e.Reserved = auth, mark(uid, attempt, n)
			return true, nil
		})
		if err == nil {
			c.Log.Info("a renewed Codex login is saved", "login", name, "attempt", attempt)
		}
		if settled(err) {
			c.logins.stored(attempt, n)
			if derr := briefly(context.WithoutCancel(ctx), func(ctx context.Context) error {
				_, err := c.DB.Exec(ctx, `UPDATE logins SET unsaved=0 WHERE name=$1 AND holder=$2 AND unsaved<=$3`, name, attempt, upTo)
				return err
			}); derr != nil {
				c.Log.Warn("the login is given back later", "login", name, "err", derr) // renewalWaits finds out
			}
		}
		return err
	})
}

// AwaitSaves waits until no renewed login is on its way to OpenBao, or ctx ends. Without that an orderly end of this controller could lose one.
func (c *Controller) AwaitSaves(ctx context.Context) {
	for c.logins.saves.Load() > 0 && ctx.Err() == nil {
		sleep(ctx, 50*time.Millisecond)
	}
}

// inUse refuses to go on without the pool while workers have logins: what they renew could not be saved, and nothing would come back.
func (c *Controller) inUse(ctx context.Context) error {
	if c.Pool != nil {
		return nil
	}
	var n int
	if err := c.DB.QueryRow(ctx, `SELECT count(*) FROM logins WHERE holder IS NOT NULL`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: %d of the pool are not given back. Set MODEL_LOGIN=codex again with its CODEX_POOL_ settings, stop the fleet, wait until \"fleet codex list\" shows none in use or being given back, and change it then. If OpenBao is gone for good: fleet codex release --force NAME", errInUse, n)
	}
	return nil
}

var errInUse = errors.New("workers still have Codex logins")

// atLimit is the cause of a login at its limit. That is counted like the others, but stops nobody: each login has its own.
const atLimit = "at its limit"

// LoginProblem notes what a worker says about its login: refused, at its limit, renewed into something that cannot be kept, or turned away for a
// reason that need not be its own. That is no try and no loss of the job. But nobody can check what a worker says. So the job's endings of this
// kind are counted, unless another job meets the same.
func (c *Controller) LoginProblem(ctx context.Context, attempt int64, problem string, until time.Time, why string) error {
	now := time.Now()
	state, note, cause := "resting", "its usage limit is reached", atLimit
	switch problem {
	case api.LoginLost:
		state, note, cause = "refused", "Codex has renewed it into something that the fleet cannot keep", ""
	case api.LoginRefused:
		state, note, cause = "refused", "OpenAI refuses it", "OpenAI refuses it"
	case api.LoginOdd:
		note, until, cause = "OpenAI turned it away", now.Add(loginOdd), "OpenAI turned it away"
	default:
		if until.Before(now.Add(time.Minute)) || until.After(now.AddDate(0, 0, 40)) {
			until = now.Add(loginRest)
		}
	}
	if why = clean(redact.String(why)); why != "" {
		note += fmt.Sprintf(": %.200s", why)
		if problem == api.LoginRefused || problem == api.LoginOdd {
			cause = fmt.Sprintf("%.200s", number.ReplaceAllString(whichRequest.ReplaceAllString(why, ""), "#"))
		}
	}
	if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var name string
		var job int64
		err := tx.QueryRow(ctx, `UPDATE logins SET state=$2, note=$3, since=now(), until=CASE WHEN $2='resting' THEN $4::timestamptz END, cause=$5, cause_at=clock_timestamp(),
			cause_jobs=CASE WHEN $5='' THEN '{}' WHEN cause=$5 THEN array_remove(cause_jobs,(SELECT job_id FROM attempts WHERE id=$1)) ELSE '{}' END||(SELECT job_id FROM attempts WHERE id=$1) WHERE holder=$1
			RETURNING name, (SELECT job_id FROM attempts WHERE id=$1)`, attempt, state, note, until, cause).Scan(&name, &job)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGone
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE attempts SET refused=true WHERE id=$1 AND NOT refused`, attempt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 { // not twice for one attempt
			if _, err := tx.Exec(ctx, `UPDATE jobs SET turned=turned+1 WHERE id=$1`, job); err != nil {
				return err
			}
		}
		// Two jobs with two logins: it is not the job.
		if _, err := tx.Exec(ctx, `WITH l AS (SELECT name, unnest(cause_jobs) j FROM logins WHERE cause<>'' AND cause=$1 AND `+sinceWorked+`)
			UPDATE jobs SET turned=0 WHERE turned>0 AND id IN (SELECT j FROM l) AND (SELECT count(DISTINCT name)>=2 AND count(DISTINCT j)>=2 FROM l)`, cause); err != nil {
			return err
		}
		return store.Log(ctx, tx, store.Event{Job: job, Attempt: attempt, Kind: "login-" + state, Actor: "controller", Detail: name + ": " + note})
	}); err != nil {
		return err
	}
	return c.lookAtTurned(ctx)
}

// What differs between two answers of OpenAI to the same trouble.
var (
	whichRequest = regexp.MustCompile(`(?i)[,;]? *\(?(?:url|cf-ray|request[ -]id):.*`)
	number       = regexp.MustCompile(`[0-9a-fA-F-]*[0-9][0-9a-fA-F-]{4,}`)
)

const sinceWorked = `cause_at>coalesce((SELECT max(worked) FROM logins),'-infinity')`

// turned is a reason for which OpenAI has turned away several logins, one after another, with none that worked in between. That is no fault of
// theirs. More than one job must have met it, for one could make it up. A login that is dead is told apart from others only by its
// answer, so it takes three to doubt that.
const turned = `SELECT cause, max(cause_at) FROM logins CROSS JOIN unnest(cause_jobs) j WHERE cause NOT IN ('','` + atLimit + `') AND ` + sinceWorked + `
	GROUP BY cause HAVING count(DISTINCT j)>=2 AND count(DISTINCT name)>=CASE WHEN bool_and(state='refused') THEN 3 ELSE 2 END ORDER BY 2 DESC LIMIT 1`

func turnedBy(row pgx.Row) (cause string, last time.Time, err error) {
	if err = row.Scan(&cause, &last); errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return cause, last, err
}

// lookAtTurned remembers for the board what OpenAI has against all of them.
func (c *Controller) lookAtTurned(ctx context.Context) error {
	cause, last, err := turnedBy(c.DB.QueryRow(ctx, turned))
	if err != nil {
		return err
	}
	text := ""
	if cause != "" {
		text = fmt.Sprintf("OpenAI turns away one login after another: %s. That is not the logins' fault; look at the model, the network and OpenAI's status. ", strings.TrimRight(cause, "."))
		if next := last.Add(loginOdd); time.Now().Before(next) {
			text += "One is tried again at " + next.UTC().Format("Jan 2 15:04 UTC")
		} else {
			text += "One is tried now"
		}
	}
	c.logins.turned.Store(&text)
	return nil
}

func (c *Controller) turnedAway() string {
	if p := c.logins.turned.Load(); p != nil {
		return *p
	}
	return ""
}

// LoginWorked: a run with the login of this attempt has succeeded. So whatever OpenAI had against all of them is over.
func (c *Controller) LoginWorked(ctx context.Context, attempt int64) error {
	if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
		cause, _, err := turnedBy(tx.QueryRow(ctx, turned))
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE logins SET worked=clock_timestamp(), cause='' WHERE holder=$1 AND marked`, attempt)
		if err != nil || cause == "" || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE logins SET state='ok', note='', until=NULL, since=now(), cause='' WHERE holder IS NULL AND cause=$1 AND state IN ('resting','refused')`, cause)
		return err
	}); err != nil {
		return err
	}
	return c.lookAtTurned(ctx)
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
		printed bool
	}
	// Read before the list: a login that is added in between is then not taken for one that is gone.
	known := map[string]row{}
	rows, err := c.DB.Query(ctx, `SELECT name, state, version, holder IS NOT NULL, prints<>'{}' FROM logins`)
	if err != nil {
		return err
	}
	var name string
	var r row
	if _, err := pgx.ForEachRow(rows, []any{&name, &r.state, &r.version, &r.held, &r.printed}, func() error { known[name] = r; return nil }); err != nil {
		return err
	}
	return c.Pool.With(ctx, func(s bao.Session) error {
		names, err := s.List(ctx)
		if err != nil {
			return err
		}
		slices.Sort(names)
		var errs []error
		var wg sync.WaitGroup
		var mu sync.Mutex
		four := make(chan struct{}, 4)
		for _, name := range names {
			was, ok := known[name]
			delete(known, name)
			if was.held {
				continue
			}
			look := func(skip int) {
				err := c.unlessBusy(name, func() error { return c.takeOver(ctx, s, uid, name, skip) })
				mu.Lock()
				defer mu.Unlock()
				errs = append(errs, err)
			}
			if !ok || was.state == "elsewhere" || !was.printed && was.state != "refused" {
				look(-1) // one after another: of two names for one login the first is the good one
				continue
			}
			// Also one that is free: somebody may have marked it. Mostly nothing has changed, so four at a time.
			four <- struct{}{}
			wg.Go(func() { defer func() { <-four }(); look(was.version) })
		}
		wg.Wait()
		for name, r := range known {
			if !r.held {
				_, err := c.DB.Exec(ctx, `DELETE FROM logins WHERE name=$1 AND holder IS NULL`, name)
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	})
}

// takeOver takes one login into the table as it is in OpenBao, unless that is version skip, which was judged before. One that rests goes on
// resting if nothing else is wrong with it.
func (c *Controller) takeOver(ctx context.Context, s bao.Session, uid, name string, skip int) error {
	var e bao.Entry
	var l codex.Login
	var no *unfit
	if !loginName.MatchString(name) {
		no = &unfit{state: "refused", note: "the fleet cannot use a login of this name: it needs up to 40 small letters, digits and dashes"}
	} else {
		var err error
		e, err = s.Read(ctx, name)
		if err != nil && !errors.Is(err, bao.ErrNone) && !errors.Is(err, bao.ErrShape) {
			return err
		}
		if e.Version == 0 {
			return nil
		}
		if e.Version == skip { // only a deletion leaves the version as it is
			if !errors.Is(err, bao.ErrNone) {
				return nil
			}
			var known bool
			if err := c.DB.QueryRow(ctx, `SELECT count(*)>0 FROM logins WHERE name=$1 AND state='refused'`, name).Scan(&known); err != nil || known {
				return err
			}
		}
		if errors.Is(err, bao.ErrNone) {
			no = &unfit{state: "refused", note: "its newest version is deleted in OpenBao"}
		} else if err != nil {
			no = &unfit{state: "refused", note: err.Error()}
		} else if l, err = judge(uid, e); err != nil && !errors.As(err, &no) {
			return err
		}
		if no == nil {
			by, err := c.whose(ctx, uid, e.Reserved)
			if err != nil {
				return err
			}
			if by != "" {
				no = &unfit{state: "elsewhere", note: by}
			}
		}
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		if len(l.Prints) > 0 {
			other, err := twin(ctx, tx, name, l.Prints)
			if err != nil {
				return err
			}
			if other != "" {
				no, l.Prints = sameAs(other), nil
			}
		}
		if no == nil {
			no = &unfit{state: "ok"}
		}
		if l.Prints == nil {
			l.Prints = []string{}
		}
		_, err := tx.Exec(ctx, `INSERT INTO logins (name,prints,kind,state,note,version) VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (name) DO UPDATE SET kind=excluded.kind, version=excluded.version, `+addPrints+`,
			state=CASE WHEN `+goesOnResting+` THEN logins.state ELSE excluded.state END, note=CASE WHEN `+goesOnResting+` THEN logins.note ELSE excluded.note END,
			until=CASE WHEN `+goesOnResting+` THEN logins.until END, cause=CASE WHEN `+goesOnResting+` THEN logins.cause ELSE '' END,
			since=CASE WHEN logins.state=excluded.state OR `+goesOnResting+` THEN logins.since ELSE now() END WHERE logins.holder IS NULL`,
			name, l.Prints, cmp.Or(l.Kind, codex.Key), no.state, no.note, no.seen(e.Version)) // the kind of what cannot be read does not matter
		return err
	})
}

const goesOnResting = `(logins.state='resting' AND excluded.state='ok')`

// freeLogin finds a free login for a new attempt, the one that has rested longest. "" if there is none.
func (c *Controller) freeLogin(ctx context.Context, tx pgx.Tx) (name string, err error) {
	if c.loginTrouble() != "" {
		return "", nil
	}
	cause, last, err := turnedBy(tx.QueryRow(ctx, turned))
	if err != nil {
		return "", err
	}
	if cause != "" { // now and then one is tried, and it may be one that was taken for dead
		var out bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM logins WHERE holder IS NOT NULL AND since>$1)`, last).Scan(&out); err != nil || out || time.Since(last) < loginOdd {
			return "", err
		}
	}
	err = tx.QueryRow(ctx, `SELECT name FROM logins WHERE `+usable+` ORDER BY since, name LIMIT 1 FOR UPDATE SKIP LOCKED`, c.chatGPTOK(), cause).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return name, err
}

// usable: $1 says whether a ChatGPT login may be used for this repository, $2 what OpenAI has against every login.
const usable = `holder IS NULL AND (state='ok' OR state='resting' AND until<=now() OR state='refused' AND cause<>'' AND cause=$2) AND (kind<>'chatgpt' OR $1)`

// chatGPTOK: OpenAI's guide wants a ChatGPT login only on trusted private machines, so by default not where outsiders can read along. Not known is not private. The owner can decide otherwise.
func (c *Controller) chatGPTOK() bool {
	return c.Cfg.CodexPublic || time.Since(time.Unix(c.logins.private.Load(), 0)) < privateFor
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
		count(*) FILTER (WHERE holder IS NULL AND state='ok' AND kind='chatgpt' AND NOT $1) FROM logins`, c.chatGPTOK(), "").Scan(&all, &free, &held, &rests, &until, &refused, &away, &barred)
	if err != nil {
		return "", err
	}
	if t := c.loginTrouble(); t != "" {
		return waitsForLogin + t, nil
	}
	if err := c.lookAtTurned(ctx); err != nil {
		return "", err
	}
	if t := c.turnedAway(); t != "" {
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
		add(rests, "rests until "+at, "rest, the first until "+at)
	}
	add(refused, "needs a new login", "need a new login")
	add(away, "is reserved by somebody else", "are reserved by somebody else")
	if c.logins.public.Load() {
		add(barred, "is a ChatGPT login, which is not used for a public repository", "are ChatGPT logins, which are not used for a public repository")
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
	if t := c.turnedAway(); t != "" {
		notes = append(notes, t+".")
	}
	if c.logins.public.Load() {
		note := "OpenAI's guide advises against a ChatGPT login for that, so only API keys are used. To decide otherwise: CODEX_PUBLIC_REPO=on."
		if c.Cfg.CodexPublic {
			note = "ChatGPT logins are used all the same, against the advice in OpenAI's guide: the owner has set CODEX_PUBLIC_REPO=on."
		}
		notes = append(notes, "Others can read this repository. "+note)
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

// asOwner runs one command of the owner at a time, whichever controller got it: each looks at the whole pool before it changes one login.
func (c *Controller) asOwner(ctx context.Context, name string, f func(context.Context) error) error {
	if c.Pool == nil {
		return errNoPool
	}
	ctx, cancel := context.WithTimeout(ctx, 2*loginTime)
	defer cancel()
	select { // here first, so that those who wait do not use up the connections
	case c.logins.owner <- struct{}{}:
		defer func() { <-c.logins.owner }()
	case <-ctx.Done():
		return ctx.Err()
	}
	conn, err := c.DB.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, ownerLock); err != nil {
		return err
	}
	defer func() {
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if _, err := conn.Exec(end, `SELECT pg_advisory_unlock($1)`, ownerLock); err != nil {
			_ = conn.Conn().Close(end)
		}
	}()
	return c.only(name, func() error { return f(ctx) })
}

const ownerLock = 7461004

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
	if l.Kind == codex.ChatGPT && !c.Cfg.CodexPublic && c.logins.public.Load() {
		return errPublic
	}
	return c.asOwner(ctx, name, func(ctx context.Context) error {
		again := func(other string) error {
			return fmt.Errorf("%w: that login is in the pool already, as %s. Make another one", ErrNo, other)
		}
		// Two names for one login would be two workers with one login. The table knows most of them, OpenBao also those that it does not know yet.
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
				if errors.Is(err, bao.ErrNone) || errors.Is(err, bao.ErrShape) {
					continue
				}
				if err != nil {
					return err
				}
				if o, err := codex.Read(e.Auth); err == nil && slices.ContainsFunc(o.Prints, func(p string) bool { return slices.Contains(l.Prints, p) }) {
					return again(other)
				}
			}
			_, err = c.unreserved(ctx, s, name)
			return err
		}); err != nil {
			return failed("looking at the pool", err)
		}
		var state string
		if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			other, err := twin(ctx, tx, name, l.Prints)
			if err != nil {
				return err
			}
			if other != "" {
				return again(other)
			}
			if state, err = setAside(ctx, tx, name, "a new login is being stored", how == AddReplace); err != nil {
				return err
			}
			if state == "" && how == AddRenew {
				return fmt.Errorf("%w: there is no login %s", ErrNo, name)
			}
			_, err = tx.Exec(ctx, `INSERT INTO logins (name,kind,prints,state,note,version) VALUES ($1,$2,$3,'refused','a new login is being stored',-1)
				ON CONFLICT (name) DO UPDATE SET prints=excluded.prints`, name, l.Kind, l.Prints)
			return err
		}); err != nil {
			return err
		}
		var version int
		err = c.Pool.With(ctx, func(s bao.Session) error {
			var last error
			for range 5 {
				e, err := c.unreserved(ctx, s, name)
				if err != nil {
					return err
				}
				if last != nil && e.Auth == auth && e.Reserved == "" {
					version = e.Version
					return nil // it was written, and only the answer was lost
				}
				if e.Auth != "" && state == "" && how != AddReplace {
					return notKnown(name)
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
			if _, err := tx.Exec(ctx, `INSERT INTO logins (name,kind,version,prints) VALUES ($1,$2,$3,$4) ON CONFLICT (name) DO UPDATE
				SET kind=excluded.kind, version=excluded.version, state='ok', note='', until=NULL, cause='', since=now() WHERE logins.holder IS NULL`, name, l.Kind, version, l.Prints); err != nil {
				return err
			}
			c.Wake()
			return store.Log(ctx, tx, store.Event{Kind: "login-added", Actor: by, Detail: name})
		})
	})
}

// MayAdd is asked before anybody signs in. It gives the error that AddLogin would give for a new login of that kind, and changes nothing.
func (c *Controller) MayAdd(ctx context.Context, name, how, kind string) error {
	if !loginName.MatchString(name) {
		return fmt.Errorf("%w: a name has up to 40 small letters, digits and dashes", ErrNo)
	}
	if kind == codex.ChatGPT && !c.Cfg.CodexPublic && c.logins.public.Load() {
		return errPublic
	}
	return c.asOwner(ctx, name, func(ctx context.Context) error {
		var e bao.Entry
		if err := c.Pool.With(ctx, func(s bao.Session) (err error) { e, err = c.unreserved(ctx, s, name); return err }); err != nil && !errors.Is(err, bao.ErrNone) && !errors.Is(err, bao.ErrShape) {
			return failed("looking at the login", err)
		}
		undo := errors.New("only asked")
		err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			state, err := setAside(ctx, tx, name, "", how == AddReplace)
			switch {
			case err != nil:
				return err
			case state == "" && how == AddRenew:
				return fmt.Errorf("%w: there is no login %s", ErrNo, name)
			case state == "" && how != AddReplace && e.Auth != "":
				return notKnown(name)
			}
			return undo
		})
		if errors.Is(err, undo) {
			return nil
		}
		return err
	})
}

func notKnown(name string) error {
	return fmt.Errorf("%w: OpenBao has a login %s that this fleet did not know. Look at it with: fleet codex list", ErrNo, name)
}

var errPublic = fmt.Errorf("%w: others can read this repository, and OpenAI's guide advises against a ChatGPT login for that. Use an API key, or decide otherwise with CODEX_PUBLIC_REPO=on", ErrNo)

// unreserved reads a login that the owner wants to change. What stands in OpenBao counts, not what the table says: another fleet may have the
// login, or a worker whom this controller does not know of. A secret that is no login can be changed, and so can one that is not there.
func (c *Controller) unreserved(ctx context.Context, s bao.Session, name string) (bao.Entry, error) {
	uid, err := c.fleetUID(ctx)
	if err != nil {
		return bao.Entry{}, err
	}
	var held bool
	if err := c.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM logins WHERE name=$1 AND holder IS NOT NULL)`, name).Scan(&held); err != nil {
		return bao.Entry{}, err
	}
	if held {
		return bao.Entry{}, inUseNow(name)
	}
	e, err := s.Read(ctx, name)
	if err != nil && !errors.Is(err, bao.ErrNone) && !errors.Is(err, bao.ErrShape) {
		return e, err
	}
	who, err := c.whose(ctx, uid, e.Reserved)
	if err == nil && who != "" {
		err = fmt.Errorf("%w: %s. When you know that nobody uses it: fleet codex release %s", ErrNo, who, name)
	}
	return e, err
}

// failed keeps apart what the owner did wrong, and what OpenBao says, from what is told as "temporary failure".
func failed(what string, err error) error {
	if errors.Is(err, ErrNo) {
		return err
	}
	return fmt.Errorf("%w: %s: %v", ErrNo, what, err)
}

func inUseNow(name string) error {
	return fmt.Errorf("%w: a worker has the login %s now. Try again when it is free", ErrNo, name)
}

// setAside makes sure that nobody gets a login while the owner changes it, and says what its state was, "" for one that is not there.
func setAside(ctx context.Context, tx pgx.Tx, name, note string, healthy bool) (state string, err error) {
	var held bool
	err = tx.QueryRow(ctx, `SELECT state, holder IS NOT NULL FROM logins WHERE name=$1 FOR UPDATE`, name).Scan(&state, &held)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	switch {
	case err != nil:
		return "", err
	case held:
		return "", inUseNow(name)
	case state != "refused" && !healthy:
		return "", fmt.Errorf("%w: the login %s works. Say --replace if it is to be replaced all the same", ErrNo, name)
	}
	// Version -1 is none that OpenBao has: should this end half-way, syncLogins looks at the login anew.
	_, err = tx.Exec(ctx, `UPDATE logins SET state='refused', note=$2, since=now(), until=NULL, version=-1, cause='' WHERE name=$1`, name, note)
	return state, err
}

// RemoveLogin deletes a login, here and in OpenBao. It does not end it at OpenAI. Whatever is in OpenBao under a name in the list can go.
func (c *Controller) RemoveLogin(ctx context.Context, by, name string) error {
	return c.asOwner(ctx, name, func(ctx context.Context) error {
		uid, err := c.fleetUID(ctx)
		if err != nil {
			return err
		}
		var there bool
		if err := c.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM logins WHERE name=$1)`, name).Scan(&there); err != nil {
			return err
		}
		if !there {
			return fmt.Errorf("%w: there is no login %s", ErrNo, name)
		}
		if err := c.Pool.With(ctx, func(s bao.Session) error { _, err := c.unreserved(ctx, s, name); return err }); err != nil {
			return failed("looking at the login", err)
		}
		if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			_, err := setAside(ctx, tx, name, "it is being removed", true)
			return err
		}); err != nil {
			return err
		}
		if err := c.Pool.With(ctx, func(s bao.Session) error {
			var last error
			for range 5 {
				e, err := c.unreserved(ctx, s, name)
				if err != nil {
					return err
				}
				// A deletion has no compare-and-swap. So this fleet takes the login first: then no other one can.
				if e.Version > 0 {
					if _, last = s.Write(ctx, name, bao.Entry{Reserved: mark(uid, 0, 0), Version: e.Version}); last != nil {
						continue
					}
				}
				return s.Remove(ctx, name)
			}
			return last
		}); err != nil {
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

// ReleaseLogin takes back a login that somebody outside this fleet has reserved, on the owner's word that nobody uses it. A worker of this fleet
// that lives is known to use it, and no word helps.
func (c *Controller) ReleaseLogin(ctx context.Context, by, name string) error {
	return c.asOwner(ctx, name, func(ctx context.Context) error {
		uid, err := c.fleetUID(ctx)
		if err != nil {
			return err
		}
		var held, there bool
		if err := c.DB.QueryRow(ctx, `SELECT count(*)>0, coalesce(bool_or(holder IS NOT NULL),false) FROM logins WHERE name=$1`, name).Scan(&there, &held); err != nil {
			return err
		}
		if held {
			return fmt.Errorf("%w: a worker of this fleet has the login %s. It comes back by itself", ErrNo, name)
		}
		none := fmt.Errorf("%w: no login %s is reserved by somebody else", ErrNo, name)
		if !there {
			return none
		}
		tried := false
		if _, err := c.change(ctx, name, func(e *bao.Entry) (bool, error) {
			if e.Reserved == "" {
				if tried {
					return false, nil // that was this write
				}
				return false, none
			}
			if who, at, _ := unmark(e.Reserved); who == uid {
				var live bool
				if err := c.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attempts WHERE id=$1 AND live)`, at).Scan(&live); err != nil {
					return false, err
				}
				if live {
					return false, fmt.Errorf("%w: attempt %d of this fleet has the login %s and is running", ErrNo, at, name)
				}
			}
			tried, e.Reserved = true, ""
			return true, nil
		}); err != nil {
			return failed("releasing the login", err)
		}
		if err := c.Pool.With(ctx, func(s bao.Session) error { return c.takeOver(ctx, s, uid, name, -1) }); err != nil {
			return failed("looking at the login", err)
		}
		c.Wake()
		return c.DB.Tx(ctx, func(tx pgx.Tx) error {
			return store.Log(ctx, tx, store.Event{Kind: "login-released", Actor: by, Detail: name})
		})
	})
}

// ForceRelease takes a login off an attempt that is over, without OpenBao, for when that is gone for good. Nobody uses the login until OpenBao
// has been asked again. It is refused while a worker may still renew the login.
func (c *Controller) ForceRelease(ctx context.Context, by, name string) error {
	return c.asOwner(ctx, name, func(ctx context.Context) error {
		no := func(format string, args ...any) error {
			return fmt.Errorf("%w: "+format, append([]any{ErrNo}, args...)...)
		}
		var id int64
		var pod string
		var live, over, saving bool
		err := c.DB.QueryRow(ctx, `SELECT a.id, a.pod, a.live, coalesce(a.ended_at<clock_timestamp()-$2::float8*interval '1 second',false), l.saving>0 AND l.saving_at>clock_timestamp()-$3::float8*interval '1 second'
			FROM logins l JOIN attempts a ON a.id=l.holder WHERE l.name=$1`, name, (c.Cfg.Lease+time.Second).Seconds(), saveStuck.Seconds()).Scan(&id, &pod, &live, &over, &saving)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return no("no worker has the login %s, so there is nothing to force", name)
		case err != nil:
			return err
		case live:
			return no("attempt %d has the login %s and is running. Stop it first", id, name)
		case !over:
			return no("attempt %d ended not long enough ago: its worker may still renew the login %s. Try again in a minute", id, name)
		case saving:
			return no("the login %s is being saved. Try again in a minute", name)
		}
		pods, err := c.Pods.List(ctx)
		if err != nil {
			return no("the cluster does not say whether the worker is gone: %v", err)
		}
		if slices.ContainsFunc(pods, func(p kube.Pod) bool { return p.Name == pod }) {
			return no("the pod %s of attempt %d is still there. Try again when it is gone", pod, id)
		}
		const note = "it was released by force, without OpenBao: what its last worker renewed may be lost"
		return c.DB.Tx(ctx, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE logins SET holder=NULL, marked=false, saving=0, unsaved=0, state='refused', note=$3, since=now(), until=NULL, version=-1, cause='' WHERE name=$1 AND holder=$2`, name, id, note)
			if err != nil || tag.RowsAffected() == 0 {
				return err // it has come back just now
			}
			return store.Log(ctx, tx, store.Event{Attempt: id, Kind: "login-forced", Actor: by, Detail: name + ": " + note})
		})
	})
}
