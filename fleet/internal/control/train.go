package control

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// approvalOwed: the reviewer's approval of the job's commit is still to be posted. A job lands after it, since a merged request takes none
// (GitLab), and whoever looks at it must find the approval that it landed with.
const approvalOwed = `EXISTS (SELECT 1 FROM effects a WHERE a.job_id=j.id AND a.kind='approve_pr' AND a.state='wanted' AND a.payload->>'sha'=j.head_sha)`

type trainJob struct {
	id               int64
	uid              string
	state, head      string
	key, title       string
	tries, maxTries  int
	cand, candParent string
	candHead, verd   string
}

// train keeps a line of candidate commits, each on top of the one before, starting at real main. Candidates are checked at the
// same time; only the first can land, and only as the exact commit that was checked.
func (c *Controller) train(ctx context.Context) error {
	if c.Reviewer == nil { // it may have been taken away after the review; then nobody posts the approval that the job waits for
		if _, err := c.DB.Exec(ctx, `UPDATE jobs SET gate='human', reason=ltrim(left(reason,1800)||' '||$1), updated_at=now() WHERE id IN (
			SELECT j.id FROM jobs j WHERE j.state='ready' AND NOT j.built AND j.gate='model'
			AND EXISTS (SELECT 1 FROM effects a WHERE a.job_id=j.id AND a.kind='approve_pr' AND a.state<>'done' AND a.payload->>'sha'=j.head_sha) ORDER BY j.id FOR UPDATE OF j)`, noReviewer); err != nil {
			return err
		}
	}
	if err := c.required(ctx); err != nil {
		return err
	}
	rows, err := c.DB.Query(ctx, `SELECT j.id, j.uid, j.state, j.head_sha, j.key, j.title, j.tries, j.max_tries,
		coalesce(k.sha,''), coalesce(k.parent_sha,''), coalesce(k.head_sha,''), coalesce(k.verdict,'')
		FROM jobs j CROSS JOIN control LEFT JOIN LATERAL (SELECT * FROM candidates WHERE job_id=j.id AND verdict<>'stale' ORDER BY id DESC LIMIT 1) k ON true
		WHERE j.state='landing' OR (j.state='ready' AND NOT j.built AND j.forge_ok AND j.forge_sha=j.head_sha AND `+mayLand+`
			AND NOT ($2 AND `+approvalOwed+`))
		ORDER BY (j.state='landing') DESC, j.ready_at, j.id LIMIT $1`, c.Cfg.TrainDepth, c.Reviewer != nil)
	if err != nil {
		return err
	}
	line, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (t trainJob, err error) {
		return t, r.Scan(&t.id, &t.uid, &t.state, &t.head, &t.key, &t.title, &t.tries, &t.maxTries, &t.cand, &t.candParent, &t.candHead, &t.verd)
	})
	if err != nil || len(line) == 0 {
		return err
	}
	main, err := c.Main(ctx)
	if err != nil {
		return err
	}
	c.git.Lock()
	defer c.git.Unlock()
	if err := c.readLanded(ctx, main); err != nil {
		return err
	}
	parent := main
	var errs []error
	for _, t := range line {
		// Whatever this controller believes, main is the truth: a landing whose answer was lost shows up here.
		if landed, err := c.landedAs(ctx, t, main); err != nil {
			return err
		} else if landed != "" {
			if err := c.finishLanding(ctx, t.id, landed); err != nil {
				return err
			}
			continue
		}
		if t.state == "landing" {
			parent = t.cand
			continue
		}
		if t.cand != "" && t.candParent == parent && t.candHead == t.head && !c.Mirror.Has(ctx, t.cand) {
			if err := c.needCandidate(ctx, t.cand); errors.Is(err, errRebuild) {
				t.cand = "" // make a new one and check that
			} else if err != nil {
				return err
			}
		}
		if t.cand != "" && t.candParent == parent && t.candHead == t.head {
			switch {
			case t.verd == "fail" && parent == main:
				if err := c.reject(ctx, t); err != nil {
					return err
				}
			case t.verd == "fail":
				// Perhaps the fault of a job below it. It is judged again once those have landed or left.
			case t.verd == "pass" && parent == main:
				if err := c.wantLand(ctx, t); err != nil {
					return err
				}
				parent = t.cand
			default:
				parent = t.cand
			}
			continue
		}
		next, err := c.newCandidate(ctx, t, parent)
		if errors.Is(err, gitx.ErrConflict) || errors.Is(err, errRebuild) {
			if parent == main {
				if err := c.conflict(ctx, t, main); err != nil {
					return err
				}
			}
			continue // on top of other candidates: wait until they are settled
		}
		if err != nil {
			errs = append(errs, err) // one job's trouble must not stop the others
			continue
		}
		parent = next
	}
	return errors.Join(errs...)
}

// landedAs returns the candidate of the job that main already contains, or "".
//
// Main itself is asked first: a database restored from a backup may have forgotten the candidate.
func (c *Controller) landedAs(ctx context.Context, t trainJob, main string) (string, error) {
	if sha := c.landed[t.uid]; sha != "" {
		return sha, nil
	}
	// A row with sha=head_sha is no candidate: it is main itself, on which the checks of work already there ran.
	rows, err := c.DB.Query(ctx, `SELECT sha FROM candidates WHERE job_id=$1 AND sha<>head_sha ORDER BY id DESC`, t.id)
	if err != nil {
		return "", err
	}
	shas, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	for _, sha := range shas {
		if !c.Mirror.Has(ctx, sha) {
			continue // main's whole history is in the mirror, so an absent commit has not landed
		}
		if ok, err := c.Mirror.Contains(ctx, main, sha); err != nil || ok {
			return sha, err
		}
	}
	return "", nil
}

// readLanded brings the list of landed jobs up to main. The git lock must be held.
func (c *Controller) readLanded(ctx context.Context, main string) error {
	if c.scanned == main {
		return nil
	}
	from := c.scanned
	if from != "" {
		if ok, err := c.Mirror.Contains(ctx, main, from); err != nil || !ok {
			from, c.landed = "", map[string]string{} // main was rewritten
		}
	}
	found, err := c.Mirror.Trailers(ctx, from, main, "Fleet-Job")
	if err != nil {
		return err
	}
	for uid, sha := range found {
		c.landed[uid] = sha
	}
	c.scanned = main
	return nil
}

func (c *Controller) newCandidate(ctx context.Context, t trainJob, parent string) (string, error) {
	if err := c.needHead(ctx, t.id, t.head); err != nil {
		return "", err
	}
	if !c.Mirror.Has(ctx, parent) {
		if err := c.needCandidate(ctx, parent); err != nil {
			return "", err
		}
	}
	at := time.Now().UTC().Truncate(time.Second)
	sha, err := c.Mirror.Merge(ctx, parent, t.head, landMessage(t.uid, t.key, t.title), at)
	if err != nil {
		return "", err
	}
	// A merge may follow a rename and touch a path that nobody reviewed. Then the change is redone instead.
	seen, err := c.Mirror.Changed(ctx, t.head+"^", t.head)
	if err != nil {
		return "", err
	}
	lands, err := c.Mirror.Changed(ctx, parent, sha)
	if err != nil {
		return "", err
	}
	for _, p := range lands {
		if !slices.Contains(seen, p) {
			return "", gitx.ErrConflict
		}
	}
	return sha, c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT state='ready' AND head_sha=$2 FROM jobs WHERE id=$1 FOR UPDATE`, t.id, t.head).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("job %d changed while its candidate was made", t.id)
		}
		if err := dropCandidates(ctx, tx, t.id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,created_at) VALUES ($1,$2,$3,$4,$5)`, t.id, sha, parent, t.head, at)
		if err != nil {
			return err
		}
		return store.Log(ctx, tx, store.Event{Job: t.id, Kind: "candidate", Actor: "controller", Detail: sha + " on " + parent})
	})
}

// dropCandidates retires a job's candidates and the check running on them. The job row must be locked.
func dropCandidates(ctx context.Context, tx pgx.Tx, job int64) error {
	if _, err := tx.Exec(ctx, `UPDATE candidates SET verdict='stale' WHERE job_id=$1 AND verdict<>'stale'`, job); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE attempts SET live=false, outcome='stopped', detail='candidate replaced', ended_at=now() WHERE job_id=$1 AND live AND kind='check'`, job)
	return err
}

func (c *Controller) wantLand(ctx context.Context, t trainJob) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		// Everything that allows the landing is read again here: this controller may have been asleep.
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT NOT control.stopped AND j.state='ready' AND j.head_sha=$2 AND j.forge_ok AND j.forge_sha=j.head_sha AND `+mayLand+`
			AND NOT ($3 AND `+approvalOwed+`)
			FROM jobs j, control WHERE j.id=$1 FOR UPDATE OF j FOR SHARE OF control`, t.id, t.head, c.Reviewer != nil).Scan(&ok); err != nil {
			return err
		}
		if ok {
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM candidates WHERE job_id=$1 AND sha=$2 AND head_sha=$3 AND verdict='pass')`, t.id, t.cand, t.head).Scan(&ok); err != nil {
				return err
			}
		}
		if !ok {
			return fmt.Errorf("job %d may no longer land %s", t.id, t.cand)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) VALUES ($1,$2,'land',jsonb_build_object('sha',$3::text,'parent',$4::text))
			ON CONFLICT (key) DO UPDATE SET state='wanted', not_before=now() WHERE effects.state='dropped'`, "land:"+t.cand, t.id, t.cand, t.candParent); err != nil {
			return err
		}
		return store.Move(ctx, tx, t.id, "ready", "landing", "controller", t.cand)
	})
}

// finishLanding records that main contains the job's commit. Repeating it changes nothing.
func (c *Controller) finishLanding(ctx context.Context, job int64, sha string) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM jobs WHERE id=$1 FOR UPDATE`, job).Scan(&state); err != nil || state == "done" {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='done', done_at=now(), result=jsonb_build_object('seen_on_main',true) WHERE key=$1 AND state='wanted'`, "land:"+sha); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now() WHERE lane='job:'||$1::bigint AND state='wanted'`, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE attempts SET live=false, outcome='stopped', detail='already landed', ended_at=now() WHERE job_id=$1 AND live`, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET landed_sha=$2, done_at=now() WHERE id=$1`, job, sha); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM bundles WHERE job_id=$1`, job); err != nil {
			return err
		}
		return store.Move(ctx, tx, job, state, "done", "controller", sha)
	})
}

// reject sends a job back after its checks failed on top of real main.
func (c *Controller) reject(ctx context.Context, t trainJob) error {
	why, err := c.failedRows(ctx, t.id, t.cand)
	if err != nil {
		return err
	}
	return c.back(ctx, t, "checks failed on the merge candidate\n"+why, true)
}

func (c *Controller) failedRows(ctx context.Context, job int64, sha string) (string, error) {
	rows, err := c.DB.Query(ctx, `SELECT row_id, command, exit_code, right(output,2000) FROM evidence WHERE job_id=$1 AND commit_sha=$2 AND kind='check' AND NOT pass ORDER BY id`, job, sha)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var id, cmd, out string
		var code int
		if err := rows.Scan(&id, &cmd, &code, &out); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\ncheck %s: %s\nexit %d\n%s\n", id, cmd, code, out)
	}
	return b.String(), rows.Err()
}

// built closes jobs whose work is on main already: their checks run on today's main, by a worker that built none of it.
func (c *Controller) built(ctx context.Context) error {
	if err := c.holdRepairs(ctx); err != nil {
		return err
	}
	rows, err := c.DB.Query(ctx, `SELECT j.id, coalesce(k.sha,''), coalesce(k.verdict,''), j.approved_sha=j.head_sha OR (control.merge_mode='auto' AND j.gate='model')
		FROM jobs j CROSS JOIN control LEFT JOIN LATERAL (SELECT * FROM candidates WHERE job_id=j.id AND verdict<>'stale' ORDER BY id DESC LIMIT 1) k ON true
		WHERE j.built AND j.state='ready' AND coalesce(k.verdict,'new')<>'' ORDER BY j.id`)
	if err != nil {
		return err
	}
	type job struct {
		id        int64
		sha, verd string
		ok        bool
	}
	jobs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (j job, err error) { return j, r.Scan(&j.id, &j.sha, &j.verd, &j.ok) })
	if err != nil {
		return err
	}
	for _, j := range jobs {
		switch {
		case j.verd == "pass" && j.ok:
			err = c.finishLanding(ctx, j.id, j.sha)
		case j.verd == "pass": // waits for the owner
		case j.verd == "fail":
			err = c.repair(ctx, j.id, j.sha)
		default:
			var main string
			if main, err = c.Main(ctx); err == nil {
				err = c.DB.Tx(ctx, func(tx pgx.Tx) error {
					if _, err := tx.Exec(ctx, `UPDATE jobs SET head_sha=$2, base_sha=$2 WHERE id=$1`, j.id, main); err != nil {
						return err
					}
					_, err := tx.Exec(ctx, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES ($1,$2,$2,$2) ON CONFLICT (job_id,sha) DO UPDATE SET verdict=''`, j.id, main)
					return err
				})
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// failsOnMain begins the reason of a job whose work is on main already and fails its checks there.
const failsOnMain = "its checks fail on main"

const repairsOff = failsOnMain + ", and repairs are switched off\n"

// repairStarted identifies the transition into a repair. $1 is failsOnMain.
const repairStarted = `job_id=j.id AND kind='state' AND actor='checks' AND from_state='ready' AND to_state='queued' AND starts_with(detail,$1)`

// holdRepairs takes back the repairs that wait for a worker, while the owner has them switched off. One that has a pull request keeps what
// is known of it. Any other becomes again what it was, work that owes only its checks, so that they run anew when the owner lets it go on.
func (c *Controller) holdRepairs(ctx context.Context) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT j.id, j.pr=0, e.detail FROM jobs j CROSS JOIN control CROSS JOIN LATERAL (SELECT detail FROM events
				WHERE `+repairStarted+` ORDER BY id DESC LIMIT 1) e
			WHERE control.repairs='off' AND j.state='queued' AND NOT j.built ORDER BY j.id FOR UPDATE OF j`, failsOnMain)
		if err != nil {
			return err
		}
		type job struct {
			id    int64
			fresh bool
			why   string
		}
		jobs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (j job, err error) { return j, r.Scan(&j.id, &j.fresh, &j.why) })
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if j.fresh {
				if _, err := tx.Exec(ctx, `DELETE FROM bundles WHERE job_id=$1`, j.id); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE jobs SET built=true, head_sha='', feedback='' WHERE id=$1`, j.id); err != nil {
					return err
				}
			}
			_, why, _ := strings.Cut(j.why, "\n")
			if err := store.Move(ctx, tx, j.id, "queued", "held", "checks", repairsOff+why); err != nil {
				return err
			}
		}
		return nil
	})
}

// repair handles a failed check of work that is on main already. Unless the owner has switched repairs on, the job is held. Else the job itself becomes the repair: it is built from today's
// main with the failure in hand, and lands only if all its original checks pass. That happens once, since it is then no longer a
// job that was built elsewhere. If nothing failed but some checks could not run,
// there is nothing to repair and the owner is asked; also when a check found no such program, because then the others may have failed for the same lack.
func (c *Controller) repair(ctx context.Context, job int64, sha string) error {
	why, err := c.failedRows(ctx, job, sha)
	if err != nil {
		return err
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM jobs WHERE id=$1 FOR UPDATE`, job); err != nil {
			return err
		}
		var failed bool
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM evidence WHERE job_id=$1 AND commit_sha=$2 AND kind='check' AND NOT pass AND exit_code=127) AND EXISTS (SELECT 1 FROM evidence WHERE job_id=$1 AND commit_sha=$2 AND kind='check' AND NOT pass AND NOT unknown AND exit_code NOT IN (-1,126,127))`, job, sha).Scan(&failed); err != nil {
			return err
		}
		if !failed {
			return store.Move(ctx, tx, job, "ready", "held", "checks", "its checks could not run on main\n"+clean(why))
		}
		var on bool
		if err := tx.QueryRow(ctx, `SELECT repairs='on' FROM control`).Scan(&on); err != nil {
			return err
		}
		if !on {
			return store.Move(ctx, tx, job, "ready", "held", "checks", repairsOff+clean(why))
		}
		if err := dropCandidates(ctx, tx, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET built=false, head_sha='', approved_sha='', approved_by='', feedback=left($2,12000) WHERE id=$1`, job,
			clean("This work is on main already, but these checks fail there. Repair what is wrong; do not do the work again.\n"+why)); err != nil {
			return err
		}
		return store.Move(ctx, tx, job, "ready", "queued", "checks", failsOnMain+": repairing\n"+clean(why))
	})
}

func (c *Controller) conflict(ctx context.Context, t trainJob, main string) error {
	paths, _ := c.Mirror.Changed(ctx, main, t.head)
	if len(paths) > 40 {
		paths = paths[:40]
	}
	// The world moved; the work was not wrong. It is rebuilt without using up a try.
	return c.back(ctx, t, "the change no longer merges with main; redo it on the current main. Paths involved:\n"+strings.Join(paths, "\n"), false)
}

// maxBounces is how often a change is redone because main moved, before the owner is asked.
const maxBounces = 10

// bounce has a change redone without using up a try. The job row must be locked.
func bounce(ctx context.Context, tx pgx.Tx, job int64, from, why string) error {
	feedback, err := nextFeedback(ctx, tx, job, clean(why), false)
	if err != nil {
		return err
	}
	var bounces int
	if err := tx.QueryRow(ctx, `UPDATE jobs SET feedback=$2, bounces=bounces+1 WHERE id=$1 RETURNING bounces`, job, feedback).Scan(&bounces); err != nil {
		return err
	}
	if bounces >= maxBounces {
		return store.Move(ctx, tx, job, from, "held", "controller", fmt.Sprintf("main changed under this job %d times", bounces))
	}
	return store.Move(ctx, tx, job, from, "queued", "controller", clean(why))
}

func (c *Controller) back(ctx context.Context, t trainJob, why string, countTry bool) error {
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM jobs WHERE id=$1 FOR UPDATE`, t.id); err != nil {
			return err
		}
		if err := dropCandidates(ctx, tx, t.id); err != nil {
			return err
		}
		if !countTry {
			return bounce(ctx, tx, t.id, "ready", why)
		}
		return c.sendBack(ctx, tx, t.id, "ready", t.tries, t.maxTries, "checks", why)
	})
}
