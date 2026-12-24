package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/store"
)

type effect struct {
	id, job               int64
	kind, uid, key, title string
	lane                  string
	runs, pr              int
	old                   string // what look found in the claim's place
	want                  want
}

// want is an effect's payload.
type want struct {
	SHA     string   `json:"sha,omitempty"`
	Parent  string   `json:"parent,omitempty"`
	Branch  string   `json:"branch,omitempty"`  // evidence only, as are the two below
	Head    string   `json:"head,omitempty"`    // the batch that SHA merges into Parent
	At      int64    `json:"at,omitempty"`      // commit time
	Records []int64  `json:"records,omitempty"` // what the batch holds
	Moves   []string `json:"moves,omitempty"`   // the briefs whose board row it moves
}

// startEffects runs due forge writes, oldest first per job, a few at a time.
func (c *Controller) startEffects(ctx context.Context, wg *sync.WaitGroup) error {
	c.effectMu.Lock()
	free := c.Cfg.ForgeParallel - len(c.inflight)
	paused := time.Now().Before(c.pauseTo) || c.halted
	allowed := c.go_
	c.effectMu.Unlock()
	if free <= 0 || paused {
		return nil
	}
	rows, err := c.DB.Query(ctx, `SELECT e.id, coalesce(e.job_id,0), e.lane, e.kind, e.runs, e.payload, coalesce(j.uid,''), coalesce(j.key,''), coalesce(j.title,''), coalesce(j.pr,0)
		FROM effects e LEFT JOIN jobs j ON j.id=e.job_id
		WHERE e.state='wanted' AND e.not_before<=now() AND NOT EXISTS (SELECT 1 FROM effects o WHERE o.lane=e.lane AND o.state='wanted' AND o.id<e.id)
		AND ($1 OR e.kind<>'approve_pr') AND ($2 OR e.lane<>'evidence')
		ORDER BY (e.kind='land') DESC, e.id LIMIT 64`, c.Reviewer != nil, c.Verifier != nil)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (e effect, err error) {
		var raw []byte
		if err := r.Scan(&e.id, &e.job, &e.lane, &e.kind, &e.runs, &raw, &e.uid, &e.key, &e.title, &e.pr); err != nil {
			return e, err
		}
		return e, json.Unmarshal(raw, &e.want)
	})
	if err != nil {
		return err
	}
	for _, e := range list {
		c.effectMu.Lock()
		ok := !c.inflight[e.lane] && len(c.inflight) < c.Cfg.ForgeParallel
		if ok {
			c.inflight[e.lane] = true
		}
		c.effectMu.Unlock()
		if !ok {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ec, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			defer context.AfterFunc(allowed, cancel)() // the stop cancels a write on its way
			if err := c.runEffect(ec, e); err != nil && ctx.Err() == nil {
				c.Log.Warn("forge write", "kind", e.kind, "job", e.job, "err", err)
			}
			c.effectMu.Lock()
			delete(c.inflight, e.lane)
			c.effectMu.Unlock()
			c.Wake()
		}()
	}
	return nil
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func branchOf(uid, key string) string {
	return fmt.Sprintf("fleet/%s-%s", uid[:12], strings.Trim(slugRE.ReplaceAllString(strings.ToLower(key), "-"), "-"))
}

func (e effect) branch() string {
	if e.ofJob() {
		return branchOf(e.uid, e.key)
	}
	return e.want.Branch
}

var errHeldBack = errors.New("not now")

// errNoLeave: the landing was allowed when it was wanted and is not any more. The job goes back to wait for approval.
var errNoLeave = fmt.Errorf("%w: the owner's approval is needed now", forge.ErrMoved)

// runEffect looks first, writes at most once per run, and leaves an unknown outcome for the next look.
func (c *Controller) runEffect(ctx context.Context, e effect) error {
	done, result, err := c.look(ctx, &e)
	if err == nil && !done {
		if err = c.admit(ctx, e); err == nil {
			result, err = c.write(ctx, e)
		}
	}
	var rl forge.RateLimited
	switch {
	case err == nil:
		return c.finish(ctx, e, result)
	case errors.Is(err, errHeldBack), ctx.Err() != nil: // a controller that is going away is no reason to wait longer
		return nil
	case errors.As(err, &rl):
		c.effectMu.Lock()
		c.pauseTo = time.Now().Add(rl.After)
		c.effectMu.Unlock()
		return c.later(ctx, e, rl.After, err)
	case errors.Is(err, forge.ErrMoved) && (e.kind == "land" || e.kind == "evidence_land"): // for a branch it means a second writer got in the way: look again
		return c.moved(ctx, e, err)
	case errors.Is(err, errRebuild) && e.lane == "evidence":
		return c.refused(ctx, e, err)
	case errors.Is(err, errRebuild) && e.kind == "push":
		return c.redo(ctx, e, err)
	case errors.Is(err, errClaimed), errors.Is(err, forge.ErrRefused) && (e.kind == "claim" || e.kind == "unclaim"):
		return c.noClaim(ctx, e, err)
	case errors.Is(err, forge.ErrRefused):
		return c.refused(ctx, e, err)
	}
	wait := min(time.Minute, time.Second<<min(e.runs, 6))
	return errors.Join(err, c.later(ctx, e, wait+rand.N(time.Second), err))
}

func (c *Controller) later(ctx context.Context, e effect, wait time.Duration, why error) error {
	// The process may be stopping: still leave the reason behind if the database answers.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := c.DB.Exec(ctx, `UPDATE effects SET not_before=now()+$2::float8*interval '1 second', error=left($3,1000) WHERE id=$1 AND state='wanted'`, e.id, wait.Seconds(), why.Error())
	return err
}

// look asks the forge whether the write has already happened.
func (c *Controller) look(ctx context.Context, e *effect) (bool, map[string]any, error) {
	b := e.branch()
	switch e.kind {
	case "claim", "unclaim":
		return c.lookClaim(ctx, e)
	case "push":
		sha, err := c.Forge.Ref(ctx, c.Cfg.Repo, b)
		return sha == e.want.SHA, nil, err
	case "open_pr":
		n, err := c.Forge.FindPR(ctx, c.Cfg.Repo, b)
		return n != 0, map[string]any{"pr": n}, err
	case "approve_pr":
		ok, err := c.Reviewer.Forge.Approved(ctx, c.Cfg.Repo, e.pr, e.want.SHA, c.Reviewer.Login)
		return ok, nil, err
	case "evidence_push":
		sha, err := c.Verifier.Forge.Ref(ctx, c.Cfg.Repo, b)
		return sha == e.want.SHA, nil, err
	case "evidence_pr":
		n, err := c.Verifier.Forge.FindPR(ctx, c.Cfg.Repo, b)
		return n != 0, map[string]any{"pr": n}, err
	case "land", "evidence_land":
		main, err := c.mainWithin(ctx, 0)
		if err != nil {
			return false, nil, err
		}
		c.git.Lock()
		defer c.git.Unlock()
		if !c.Mirror.Has(ctx, e.want.SHA) {
			// Main's whole history is here, so what is missing has not landed. If main moved or it cannot be made again, it never will.
			if main != e.want.Parent {
				return false, nil, forge.ErrMoved
			}
			need := c.needCandidate
			if e.kind == "evidence_land" {
				need = func(ctx context.Context, _ string) error { return c.needMerge(ctx, e.want) }
			}
			if err := need(ctx, e.want.SHA); errors.Is(err, errRebuild) {
				return false, nil, forge.ErrMoved
			} else if err != nil {
				return false, nil, err
			}
		}
		if ok, err := c.Mirror.Contains(ctx, main, e.want.SHA); err != nil || ok {
			return ok, nil, err
		}
		if main != e.want.Parent {
			return false, nil, forge.ErrMoved
		}
	}
	return false, nil, nil
}

// admit asks the database for permission right before a write: the stop is off and the hourly cap has room.
func (c *Controller) admit(ctx context.Context, e effect) error {
	var full bool
	err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var stopped bool
		var limit, used int
		var mode string
		if err := tx.QueryRow(ctx, `SELECT stopped, writes_per_hour, merge_mode FROM control FOR UPDATE`).Scan(&stopped, &limit, &mode); err != nil {
			return err
		}
		if stopped {
			return errHeldBack
		}
		if e.kind == "evidence_land" && mode != "auto" {
			return errRebuild // the owner took back the permission; a person merges it now
		}
		if e.kind == "land" { // asked when it was wanted, and again now: it may have waited a long time
			var may bool
			if err := tx.QueryRow(ctx, `SELECT approved_sha=head_sha OR ($2='auto' AND gate='model') FROM jobs WHERE id=$1`, e.job, mode).Scan(&may); err != nil {
				return err
			}
			if !may {
				return errNoLeave
			}
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM writes WHERE at > now()-interval '1 hour'`).Scan(&used); err != nil {
			return err
		}
		if full = used >= limit; full {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM writes WHERE at < now()-interval '2 days'`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO writes (at,effect_id) VALUES (clock_timestamp(),$1)`, e.id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE effects SET runs=runs+1 WHERE id=$1 AND state='wanted'`, e.id)
		if err == nil && tag.RowsAffected() == 0 {
			return errHeldBack // settled meanwhile
		}
		return err
	})
	if err == nil && full {
		return errors.Join(errHeldBack, c.later(ctx, e, 15*time.Second, errors.New("hourly write cap reached")))
	}
	return err
}

func (c *Controller) write(ctx context.Context, e effect) (map[string]any, error) {
	b := e.branch()
	switch e.kind {
	case "claim", "unclaim":
		return c.writeClaim(ctx, e)
	case "push":
		c.git.Lock()
		err := c.needHead(ctx, e.job, e.want.SHA)
		c.git.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, c.Forge.Push(ctx, string(c.Mirror), c.Cfg.Repo, b, e.want.SHA, nil)
	case "open_pr":
		n, err := c.Forge.OpenPR(ctx, c.Cfg.Repo, b, oneLine(e.title),
			fmt.Sprintf("Made by the Assay fleet, job %d.\n\nBrief: %s\n", e.job, e.key))
		return map[string]any{"pr": n}, err
	case "close_pr":
		return nil, c.Forge.ClosePR(ctx, c.Cfg.Repo, e.pr)
	case "approve_pr":
		return nil, c.Reviewer.Forge.Approve(ctx, c.Cfg.Repo, e.pr, e.want.SHA,
			"The Assay fleet reviewed commit "+e.want.SHA+" and found nothing that must change. The reviewing worker was not the one that made the change."+c.onBehalf())
	case "evidence_push":
		c.git.Lock()
		err := c.needBatch(ctx, e.want)
		c.git.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, c.Verifier.Forge.Push(ctx, string(c.Mirror), c.Cfg.Repo, b, e.want.SHA, nil)
	case "evidence_pr":
		n, err := c.Verifier.Forge.OpenPR(ctx, c.Cfg.Repo, b, "Evidence of the fleet's check runs",
			"What the Assay fleet's checks found on commits of main, for the briefs' Evidence sections and the board. No code is changed."+c.onBehalf())
		return map[string]any{"pr": n}, err
	case "land", "evidence_land":
		return nil, c.Forge.Push(ctx, string(c.Mirror), c.Cfg.Repo, "main", e.want.SHA, &e.want.Parent)
	}
	return nil, fmt.Errorf("unknown effect %q", e.kind)
}

// ofJob: the effect decides how its job goes on. Approvals and evidence do not.
func (e effect) ofJob() bool { return strings.HasPrefix(e.lane, "job:") }

func (c *Controller) finish(ctx context.Context, e effect, result map[string]any) error {
	if e.kind == "land" || e.kind == "evidence_land" {
		c.mainMu.Lock()
		c.mainAt = time.Time{} // main has moved
		c.mainMu.Unlock()
	}
	if e.kind == "land" {
		return c.finishLanding(ctx, e.job, e.want.SHA)
	}
	if e.kind == "claim" || e.kind == "unclaim" {
		return c.finishClaim(ctx, e, result)
	}
	if result == nil {
		result = map[string]any{}
	}
	if !e.ofJob() {
		_, err := c.DB.Exec(ctx, `UPDATE effects SET state='done', done_at=now(), result=$2, error='' WHERE id=$1 AND state='wanted'`, e.id, result)
		return err
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='done', done_at=now(), result=$2, error='' WHERE id=$1 AND state='wanted'`, e.id, result); err != nil {
			return err
		}
		if n, ok := result["pr"].(int); ok {
			if _, err := tx.Exec(ctx, `UPDATE jobs SET pr=$2 WHERE id=$1`, e.job, n); err != nil {
				return err
			}
		}
		if n, _ := result["pr"].(int); n != 0 && state == "cancelled" { // it was opened while the owner cancelled
			_, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('close:'||$1::bigint,$1,'close_pr','{}') `+again, e.job)
			return err
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM effects WHERE lane='job:'||$1::bigint AND state='wanted'`, e.job).Scan(&open); err != nil {
			return err
		}
		if state == "publishing" && open == 0 {
			return store.Move(ctx, tx, e.job, "publishing", "reviewing", "controller", "")
		}
		return nil
	})
}

// moved: main is no longer the candidate's parent and does not contain the candidate, so it can never land. Make a new one.
func (c *Controller) moved(ctx context.Context, e effect, err error) error {
	why := "main moved"
	if errors.Is(err, errNoLeave) {
		why = "the owner's approval is needed now"
	}
	if !e.ofJob() {
		return c.refused(ctx, e, errors.New("main moved")) // the next look makes a new merge
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=$2 WHERE id=$1 AND state='wanted'`, e.id, why); err != nil {
			return err
		}
		if state != "landing" {
			return nil
		}
		// If the candidate itself was at fault, the same one must not come back.
		if _, err := tx.Exec(ctx, `UPDATE candidates SET verdict='stale' WHERE job_id=$1 AND sha=$2`, e.job, e.want.SHA); err != nil {
			return err
		}
		return store.Move(ctx, tx, e.job, "landing", "ready", "controller", why)
	})
}

// redo sends a job back to be built again: its commit cannot be published any more.
func (c *Controller) redo(ctx context.Context, e effect, why error) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=left($2,1000) WHERE lane='job:'||$1::bigint AND state='wanted'`, e.job, why.Error()); err != nil {
			return err
		}
		if state != "publishing" {
			return nil
		}
		return bounce(ctx, tx, e.job, state, why.Error())
	})
}

func (c *Controller) refused(ctx context.Context, e effect, why error) error {
	if !e.ofJob() {
		_, err := c.DB.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=left($2,1000) WHERE id=$1 AND state='wanted'`, e.id, why.Error())
		return err
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=left($2,1000) WHERE id=$1 AND state='wanted'`, e.id, why.Error()); err != nil {
			return err
		}
		if state == "done" || state == "cancelled" {
			return nil
		}
		return store.Move(ctx, tx, e.job, state, "held", "controller", "the forge refused the "+e.kind+": "+why.Error())
	})
}
