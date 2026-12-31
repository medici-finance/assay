package control

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/store"
)

// The claim shared with the old tools: an annotated tag at refs/dispatch/<repo>--<stream>--<NN>, in the format of
// tools/desk/cmd/deskclaim-ref. Whoever creates the ref builds the brief. jobs.claimed and jobs.claim_at are what the database
// knows of it; the forge decides.
//
// The old tool takes over a claim that is 120 minutes old, unless the branch it names is on the forge. So a claim is renewed before
// that, and a build whose claim could not be renewed is ended.
const (
	claimRenew = 60 * time.Minute
	claimStart = 90 * time.Minute // no build starts on an older claim
	claimEnd   = 110 * time.Minute
	claimRetry = 5 * time.Minute // between looks at someone else's claim
)

// errClaimed: someone else holds the brief.
var errClaimed = errors.New("claimed elsewhere")

func (c *Controller) claimID(key string) string {
	return c.Cfg.Claim + "--" + strings.ReplaceAll(key, "/", "--")
}

func claimRef(id string) string { return "refs/dispatch/" + id }

// claimOwner names one job of one database, so that a restarted controller knows its own claim and nobody else's.
func claimOwner(uid string) string { return "fleet-" + uid }

// claimText is the line that deskclaim-ref writes and reads.
func claimText(id, uid, key string, job int64) string {
	return fmt.Sprintf("dispatch-claim %s owner=%s state=dispatched branch=%s note=Assay_fleet_job_%d", id, claimOwner(uid), branchOf(uid, key), job)
}

// claimField reads one field of that line. Anything after note= is the holder's free text.
func claimField(text, key string) string {
	for _, w := range strings.Fields(text) {
		if v, ok := strings.CutPrefix(w, key+"="); ok {
			return v
		}
		if strings.HasPrefix(w, "note=") {
			break
		}
	}
	return "?"
}

const wantClaim = `INSERT INTO effects (key,job_id,kind,payload) SELECT 'claim:'||id, id, 'claim', '{}' FROM jobs WHERE id=ANY($1)
	ON CONFLICT (key) DO UPDATE SET state='wanted', runs=0, error='', not_before=now(), done_at=NULL WHERE effects.state<>'wanted'`

// claims wants a claim for each build that could start now or is running, and gives back those of jobs that ended.
func (c *Controller) claims(ctx context.Context) error {
	if c.Cfg.Claim == "" {
		return nil
	}
	rows, err := c.DB.Query(ctx, `SELECT a.id FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live AND a.kind='build' AND j.claim_at<now()-$1::float8*interval '1 second'`, claimEnd.Seconds())
	if err != nil {
		return err
	}
	late, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, a := range late {
		if err := c.Lose(ctx, a, "its claim could not be renewed in time"); err != nil {
			return err
		}
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE jobs SET claimed=true WHERE id IN (
			SELECT j.id FROM jobs j WHERE (j.state='building' OR j.state='queued' AND NOT EXISTS (
			    SELECT 1 FROM unnest(j.depends) d WHERE NOT EXISTS (SELECT 1 FROM jobs p WHERE p.repo=j.repo AND p.key=d AND p.state='done')))
			  AND (j.claim_at IS NULL OR j.claim_at<now()-$1::float8*interval '1 second') AND (j.claim_after IS NULL OR j.claim_after<=now())
			  AND NOT EXISTS (SELECT 1 FROM effects e WHERE e.job_id=j.id AND e.kind IN ('claim','unclaim') AND e.state='wanted')
			ORDER BY (j.state='building') DESC, j.priority DESC, j.chain DESC, j.id
			-- No more than could start: a claim keeps everyone else away from the brief.
			LIMIT (SELECT greatest(0, max_workers-(SELECT count(*) FROM attempts WHERE live)
			         -(SELECT count(*) FROM jobs q WHERE q.state='queued' AND (q.claim_at>=now()-$1::float8*interval '1 second'
			             OR EXISTS (SELECT 1 FROM effects e WHERE e.job_id=q.id AND e.kind='claim' AND e.state='wanted'))))
			       +(SELECT count(*) FROM jobs WHERE state='building') FROM control)
			FOR UPDATE OF j SKIP LOCKED) RETURNING id`, claimRenew.Seconds())
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err := tx.Exec(ctx, wantClaim, ids); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `WITH ended AS (
			  UPDATE jobs SET claim_at=NULL WHERE id IN (SELECT j.id FROM jobs j WHERE j.claimed AND j.state IN ('done','cancelled','failed')
			    AND NOT EXISTS (SELECT 1 FROM effects e WHERE e.job_id=j.id AND e.kind='unclaim' AND e.state='wanted') ORDER BY j.id FOR UPDATE SKIP LOCKED) RETURNING id),
			 off AS (UPDATE effects SET state='dropped', done_at=now() WHERE kind='claim' AND state='wanted' AND job_id IN (SELECT id FROM ended))
			INSERT INTO effects (key,job_id,kind,payload) SELECT 'unclaim:'||id, id, 'unclaim', '{}' FROM ended
			ON CONFLICT (key) DO UPDATE SET state='wanted', runs=0, error='', not_before=now(), done_at=NULL WHERE effects.state<>'wanted'`)
		return err
	})
}

// claimToPublish wants the claim confirmed before a branch is pushed, if that was long ago: a held job does not renew its claim.
func (c *Controller) claimToPublish(ctx context.Context, tx pgx.Tx, job int64) error {
	if c.Cfg.Claim == "" {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE jobs SET claimed=true WHERE id=$1 AND (claim_at IS NULL OR claim_at<now()-$2::float8*interval '1 second')`, job, claimStart.Seconds())
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, wantClaim, []int64{job})
	return err
}

// lookClaim reads who holds the brief. The owner's name is the proof, so an answer that was lost is found again here.
func (c *Controller) lookClaim(ctx context.Context, e *effect) (bool, map[string]any, error) {
	ref := claimRef(c.claimID(e.key))
	id, err := c.Forge.FetchRef(ctx, string(c.Mirror), c.Cfg.Repo, ref)
	if err != nil {
		return false, nil, err
	}
	if id == "" && e.kind == "unclaim" {
		return true, nil, nil
	}
	if id == "" {
		return false, nil, c.makeClaim(ctx, e)
	}
	text, at, err := c.Mirror.Tag(ctx, id)
	if ctx.Err() != nil {
		return false, nil, ctx.Err()
	}
	ours := err == nil && claimField(text, "owner") == claimOwner(e.uid)
	if e.kind == "unclaim" {
		e.old = id
		return !ours, nil, nil
	}
	if !ours {
		owner := claimField(clean(text), "owner")
		return false, nil, fmt.Errorf("%w: %.100s holds %s since %s (state %.40s, branch %.200s). This job waits until that claim is gone. If that work has ended, run: deskclaim-ref release %s --repo %s --owner %.100s",
			errClaimed, owner, ref, time.Unix(at, 0).UTC().Format("2006-01-02 15:04 UTC"), claimField(clean(text), "state"), claimField(clean(text), "branch"), strings.TrimPrefix(ref, claimRef("")), c.Cfg.Repo, owner)
	}
	if time.Since(time.Unix(at, 0)) < claimRenew-5*time.Minute { // renewed already; the margin is for clocks that differ
		return true, map[string]any{"at": at}, nil
	}
	e.old = id
	return false, nil, c.makeClaim(ctx, e)
}

// makeClaim makes the tag that is to take the place of e.old.
func (c *Controller) makeClaim(ctx context.Context, e *effect) (err error) {
	id := c.claimID(e.key)
	e.at = time.Now()
	c.git.Lock()
	defer c.git.Unlock()
	e.tag, err = c.Mirror.MakeTag(ctx, "dispatch/"+id, "assay dispatch-claim <dispatch-claim@assay.invalid>", claimText(id, e.uid, e.key, e.job), e.at)
	return err
}

// writeClaim changes the ref only if it still is what look found. An unclaim has no tag: the ref goes.
func (c *Controller) writeClaim(ctx context.Context, e effect) (map[string]any, error) {
	return map[string]any{"at": e.at.Unix()}, c.Forge.SwapRef(ctx, string(c.Mirror), c.Cfg.Repo, claimRef(c.claimID(e.key)), e.tag, e.old)
}

// finishClaim records what is on the forge now.
func (c *Controller) finishClaim(ctx context.Context, e effect, result map[string]any) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		var had bool
		if err := tx.QueryRow(ctx, `SELECT state, claim_at IS NOT NULL FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state, &had); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE effects SET state='done', done_at=now(), error='' WHERE id=$1 AND state='wanted'`, e.id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 { // the job ended meanwhile, or another controller was faster
			if e.kind == "claim" {
				_, err = tx.Exec(ctx, `UPDATE jobs SET claimed=true WHERE id=$1`, e.job) // so that it is given back
			}
			return err
		}
		if e.kind == "unclaim" {
			if _, err := tx.Exec(ctx, `UPDATE jobs SET claimed=false, claim_at=NULL WHERE id=$1`, e.job); err != nil {
				return err
			}
			return store.Log(ctx, tx, store.Event{Job: e.job, Kind: "claim-released", Actor: "controller", Detail: claimRef(c.claimID(e.key))})
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET claimed=true, claim_at=to_timestamp($2::bigint), claim_after=NULL, reason=CASE state WHEN 'queued' THEN '' ELSE reason END WHERE id=$1`, e.job, result["at"]); err != nil {
			return err
		}
		if !had {
			if err := store.Log(ctx, tx, store.Event{Job: e.job, Kind: "claimed", Actor: "controller", Detail: claimRef(c.claimID(e.key))}); err != nil {
				return err
			}
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM effects WHERE job_id=$1 AND state='wanted'`, e.job).Scan(&open); err != nil || state != "publishing" || open > 0 {
			return err
		}
		return store.Move(ctx, tx, e.job, "publishing", "reviewing", "controller", "")
	})
}

// noClaim: the brief is someone else's, or the forge refused the claim. Nothing is built or published without one.
func (c *Controller) noClaim(ctx context.Context, e effect, why error) error {
	foreign := errors.Is(why, errClaimed)
	text := clean(strings.TrimPrefix(why.Error(), errClaimed.Error()+": "))
	if !foreign {
		text = "the forge refused to change the claim " + claimRef(c.claimID(e.key)) + ": " + text
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state, reason string
		if err := tx.QueryRow(ctx, `SELECT state, reason FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state, &reason); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=left($2,1000) WHERE id=$1 AND state='wanted'`, e.id, text)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if e.kind == "unclaim" { // asking again would only be refused again
			if _, err := tx.Exec(ctx, `UPDATE jobs SET claimed=false WHERE id=$1`, e.job); err != nil {
				return err
			}
			return store.Log(ctx, tx, store.Event{Job: e.job, Kind: "claim-left", Actor: "controller", Detail: text})
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET claim_after=now()+$2::float8*interval '1 second', claimed=claimed AND NOT $3, claim_at=CASE WHEN $3 THEN NULL ELSE claim_at END WHERE id=$1`,
			e.job, claimRetry.Seconds(), foreign); err != nil {
			return err
		}
		switch {
		case state == "queued" && reason != text:
			if _, err := tx.Exec(ctx, `UPDATE jobs SET reason=left($2,2000), updated_at=now() WHERE id=$1`, e.job, text); err != nil {
				return err
			}
			return store.Log(ctx, tx, store.Event{Job: e.job, Kind: "claim-waits", Actor: "controller", Detail: text})
		case state == "building" && foreign:
			if _, err := tx.Exec(ctx, `UPDATE attempts SET live=false, outcome='stopped', detail='the brief was claimed by someone else', ended_at=now() WHERE job_id=$1 AND live`, e.job); err != nil {
				return err
			}
			return store.Move(ctx, tx, e.job, "building", "queued", "controller", text)
		case state == "publishing":
			if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=left($2,1000) WHERE job_id=$1 AND state='wanted'`, e.job, text); err != nil {
				return err
			}
			return store.Move(ctx, tx, e.job, "publishing", "held", "controller", text)
		}
		return nil
	})
}
