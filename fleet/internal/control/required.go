package control

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// Overdue says of a row of jobs that it could land but for the forge's own required checks, and has waited for them so long that the owner
// has to look. One that never starts looks no different from one that takes its time, so time alone tells.
const Overdue = `jobs.state='ready' AND NOT jobs.built AND jobs.forge_sha=jobs.head_sha AND NOT jobs.forge_ok AND coalesce(jobs.forge_since<now()-interval '1 hour',false)`

// mayLand: nobody has to agree any more. For a query over jobs j and control. Without a person the reviewer's approval of this very commit has
// to be posted; where there is no reviewer, Accept or the train has marked the job for a person.
const mayLand = `(j.approved_sha=j.head_sha OR (control.merge_mode='auto' AND j.gate='model'
	AND NOT EXISTS (SELECT 1 FROM effects a WHERE a.job_id=j.id AND a.kind='approve_pr' AND a.state<>'done' AND a.payload->>'sha'=j.head_sha)))`

// required asks the forge about the checks that it demands itself, for the jobs that could land but for them. The fleet's account may pass
// the rules of main by, so nobody else would ask. A job that has not passed is left out of the line, and does not hold up the others.
//
// The forge is read outside every transaction and lock, and a stop ends it. The longer a job waits, the less often it is asked about.
func (c *Controller) required(ctx context.Context) error {
	c.effectMu.Lock()
	paused, allowed := time.Now().Before(c.pauseTo) || c.halted, c.go_
	c.effectMu.Unlock()
	if paused {
		return nil
	}
	rows, err := c.DB.Query(ctx, `SELECT j.id, j.head_sha, j.pr FROM jobs j CROSS JOIN control
		WHERE NOT control.stopped AND j.state='ready' AND NOT j.built AND `+mayLand+` AND NOT ($1 AND `+approvalOwed+`)
			AND (j.forge_sha<>j.head_sha OR NOT j.forge_ok AND coalesce(j.forge_at<now()-least(interval '10 minutes', interval '30 seconds'+(now()-coalesce(j.forge_since,now()))/10),true))
		ORDER BY j.forge_at NULLS FIRST, j.ready_at, j.id LIMIT 10`, c.Reviewer != nil)
	if err != nil {
		return err
	}
	type job struct {
		id   int64
		head string
		pr   int
	}
	jobs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (j job, err error) { return j, r.Scan(&j.id, &j.head, &j.pr) })
	if err != nil {
		return err
	}
	rc, cancel := context.WithTimeout(ctx, 20*time.Second) // the other steps of the loop wait for this one
	defer cancel()
	defer context.AfterFunc(allowed, cancel)()
	for _, j := range jobs {
		got, err := c.Forge.Required(rc, c.Cfg.Repo, "main", j.head, j.pr)
		if ctx.Err() != nil || allowed.Err() != nil {
			return ctx.Err()
		}
		var limited forge.RateLimited
		if errors.As(err, &limited) {
			c.effectMu.Lock()
			c.pauseTo = time.Now().Add(limited.After)
			c.effectMu.Unlock()
		}
		if err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			var same bool
			if err := tx.QueryRow(ctx, `SELECT state='ready' AND head_sha=$2 FROM jobs WHERE id=$1 FOR UPDATE`, j.id, j.head).Scan(&same); err != nil || !same {
				return err
			}
			return c.noteRequired(ctx, tx, j.id, got, err)
		}); err != nil {
			return err
		}
		if err != nil && rc.Err() != nil || limited.After > 0 {
			return nil
		}
	}
	return nil
}

// noteRequired writes down for a ready job what the forge said about its required checks. The job row must be locked.
func (c *Controller) noteRequired(ctx context.Context, tx pgx.Tx, job int64, got forge.Checks, failed error) error {
	if failed == nil && len(got.Failed) > 0 {
		var tries, most int
		var head string
		if err := tx.QueryRow(ctx, `UPDATE jobs SET forge_sha='', forge_ok=false, forge_since=NULL WHERE id=$1 RETURNING tries, max_tries, head_sha`, job).Scan(&tries, &most, &head); err != nil {
			return err
		}
		if err := dropCandidates(ctx, tx, job); err != nil {
			return err
		}
		return c.sendBack(ctx, tx, job, "ready", tries, most, "checks", fmt.Sprintf("%s's required checks failed on commit %s:\n- %s", got.By, head, strings.Join(got.Failed, "\n- ")))
	}
	if failed == nil && len(got.Waits) == 0 { // one that has waited goes to the end of the line: those in it are being checked on top of each other
		_, err := tx.Exec(ctx, `UPDATE jobs SET forge_sha=head_sha, forge_ok=true, forge_at=now(), forge_since=NULL, ready_at=CASE WHEN forge_since IS NULL THEN ready_at ELSE now() END,
			reason=CASE WHEN forge_since IS NULL THEN reason ELSE '' END WHERE id=$1`, job)
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE jobs SET updated_at=CASE WHEN forge_sha=head_sha AND forge_since IS NOT NULL THEN updated_at ELSE now() END,
		forge_since=CASE WHEN forge_sha=head_sha THEN coalesce(forge_since,now()) ELSE now() END,
		forge_sha=head_sha, forge_ok=false, forge_at=now(), reason=left($2,2000) WHERE id=$1`, job, clean(waitsFor(got, failed)))
	return err
}

func waitsFor(got forge.Checks, failed error) string {
	switch {
	case failed == nil && len(got.Failed) > 0:
		return got.By + "'s required checks failed: " + strings.Join(got.Failed, ", ")
	case failed == nil:
		return "Waits for " + got.By + "'s checks: " + strings.Join(got.Waits, ", ")
	}
	why := "Does not land: what the forge requires could not be read. " + failed.Error()
	if errors.Is(failed, forge.ErrRefused) {
		why += ". The account that lands may lack a permission: SETUP.md names those it needs"
	}
	return why
}

// unproved: right before the push the forge did not say that its required checks have passed. It says nothing about the push, so no other
// error is to be seen in it.
type unproved struct {
	got    forge.Checks
	failed error
}

func (u *unproved) Error() string { return waitsFor(u.got, u.failed) }

// putBack takes a landing back whose required checks have not passed, or not any more. Its candidate stays: that one was good.
func (c *Controller) putBack(ctx context.Context, e effect, u *unproved) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM jobs WHERE id=$1 FOR UPDATE`, e.job).Scan(&state); err != nil {
			return err
		}
		why := clean(u.Error())
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error=left($2,1000) WHERE id=$1 AND state='wanted'`, e.id, why); err != nil {
			return err
		}
		if state != "landing" {
			return nil
		}
		if err := store.Move(ctx, tx, e.job, "landing", "ready", "controller", why); err != nil {
			return err
		}
		return c.noteRequired(ctx, tx, e.job, u.got, u.failed)
	})
}
