package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// ErrNo: the owner asked for something the job's state does not allow.
var ErrNo = errors.New("not possible")

// NewJob is a brief as it goes into the queue.
type NewJob struct {
	Key       string      `json:"key"`
	Title     string      `json:"title"`
	BriefPath string      `json:"brief_path"`
	Brief     string      `json:"brief"`
	Checks    []api.Check `json:"checks"`
	Gate      string      `json:"gate"`
	Depends   []string    `json:"depends"`
	Priority  int         `json:"priority"`
	MaxTries  int         `json:"max_tries"`
	DataClass string      `json:"data_class"` // real, replay or fake
	Done      string      `json:"done"`       // commit that already delivered it: recorded so others can depend on it
	Built     bool        `json:"built"`      // on main already: run its checks, build nothing
	Hold      string      `json:"hold"`       // why it must wait for the owner
}

// Submit queues jobs. A job that is already there is left as it is, so an import can be repeated. It returns how many were new.
func (c *Controller) Submit(ctx context.Context, by string, jobs []NewJob) (added int, err error) {
	err = c.DB.Tx(ctx, func(tx pgx.Tx) error {
		added, err = c.submit(ctx, tx, by, jobs)
		return err
	})
	c.Wake()
	return added, err
}

// initial is the state a job starts in, and why when it must wait for the owner.
func (j NewJob) initial() (state, reason string) {
	switch {
	case j.Done != "":
		return "done", ""
	case j.Hold != "":
		return "held", j.Hold
	case len(brief.Runs(j.Checks)) == 0:
		return "held", "the brief has no checks that the fleet can run"
	case j.Built:
		return "ready", ""
	}
	return "queued", ""
}

// frozen is how checks are stored, and the digest that names them.
func frozen(checks []api.Check) (raw []byte, digest string, err error) {
	if checks == nil {
		checks = []api.Check{}
	}
	raw, err = json.Marshal(checks)
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), err
}

func (c *Controller) submit(ctx context.Context, tx pgx.Tx, by string, jobs []NewJob) (added int, err error) {
	for _, j := range jobs {
		if strings.TrimSpace(j.Key) == "" || j.Brief == "" && j.Done == "" {
			return 0, fmt.Errorf("%w: a job needs a key and a brief", ErrNo)
		}
		if j.Gate == "" || brief.Unread(j.Checks) != "" {
			j.Gate = "human" // unknown is not permission
		}
		if j.MaxTries == 0 {
			j.MaxTries = 3
		}
		if j.DataClass == "" {
			j.DataClass = "real"
		}
		if j.Depends == nil {
			j.Depends = []string{}
		}
		seen := map[string]bool{}
		for _, k := range j.Checks {
			if k.ID == "" || seen[k.ID] {
				return 0, fmt.Errorf("%w: %s has a missing or repeated check id %q", ErrNo, j.Key, k.ID)
			}
			seen[k.ID] = true
		}
		raw, digest, err := frozen(j.Checks)
		if err != nil {
			return 0, err
		}
		state, reason := j.initial()
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO jobs (repo,key,title,brief_path,brief,checks,checks_sha,gate,depends,priority,max_tries,data_class,state,reason,landed_sha,built,ready_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,now()) ON CONFLICT (repo,key) DO NOTHING RETURNING id`,
			c.Cfg.Repo, j.Key, oneLine(j.Title), j.BriefPath, clean(j.Brief), raw, digest, j.Gate, j.Depends, j.Priority, j.MaxTries, j.DataClass, state, reason, j.Done, j.Built).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		added++
		if err := store.Log(ctx, tx, store.Event{Job: id, Kind: "state", To: state, Actor: by, Detail: reason}); err != nil {
			return 0, err
		}
	}
	return added, chains(ctx, tx, c.Cfg.Repo)
}

// chains notes for each open job how long a line of jobs waits for it, so that the start of the longest line goes first.
func chains(ctx context.Context, tx pgx.Tx, repo string) error {
	rows, err := tx.Query(ctx, `SELECT key, depends FROM jobs WHERE repo=$1 AND state NOT IN ('done','cancelled','failed')`, repo)
	if err != nil {
		return err
	}
	waiting := map[string][]string{} // key -> jobs that wait for it
	var key string
	var deps []string
	if _, err := pgx.ForEachRow(rows, []any{&key, &deps}, func() error {
		for _, d := range deps {
			waiting[d] = append(waiting[d], key)
		}
		return nil
	}); err != nil {
		return err
	}
	long := map[string]int{}
	var walk func(k string) int
	walk = func(k string) int {
		if n, ok := long[k]; ok {
			return n
		}
		long[k] = 0 // a circle ends here
		n := 0
		for _, w := range waiting[k] {
			n = max(n, 1+walk(w))
		}
		long[k] = n
		return n
	}
	var keys []string
	var ns []int
	for k := range waiting {
		if n := walk(k); n > 0 {
			keys, ns = append(keys, k), append(ns, n)
		}
	}
	_, err = tx.Exec(ctx, `UPDATE jobs j SET chain=w.n FROM (SELECT o.id, coalesce(l.n,0) n FROM jobs o LEFT JOIN unnest($2::text[],$3::int[]) l(key,n) ON l.key=o.key
		WHERE o.repo=$1 AND o.state NOT IN ('done','cancelled','failed')) w WHERE j.id=w.id AND j.chain<>w.n`, repo, keys, ns)
	return err
}

func (c *Controller) withJob(ctx context.Context, job int64, f func(tx pgx.Tx, state, head, approved string) error) error {
	defer c.Wake()
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state, head, approved string
		err := tx.QueryRow(ctx, `SELECT state, head_sha, approved_sha FROM jobs WHERE id=$1 FOR UPDATE`, job).Scan(&state, &head, &approved)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: no job %d", ErrNo, job)
		}
		if err != nil {
			return err
		}
		return f(tx, state, head, approved)
	})
}

// Approve lets one exact head commit land. A rebuilt job needs a new approval.
func (c *Controller) Approve(ctx context.Context, by string, job int64, head string) error {
	return c.withJob(ctx, job, func(tx pgx.Tx, state, cur, _ string) error {
		if state != "ready" || head == "" || head != cur {
			return fmt.Errorf("%w: job %d is %s at %s", ErrNo, job, state, cur)
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET approved_sha=$2, approved_by=$3, updated_at=now() WHERE id=$1`, job, head, by); err != nil {
			return err
		}
		return store.Log(ctx, tx, store.Event{Job: job, Kind: "approved", Actor: by, Detail: head})
	})
}

// maxWords is how long the owner's words for SendBack may be, in characters. The history keeps them whole, with the commit.
const maxWords = 1900

// ownersWords begins the feedback that a build gets from SendBack.
const ownersWords = "The owner of the repository sent it back and says: "

// SendBack has the work of a ready or held job done again, with the owner's words. It is about one exact commit, as an approval is. The next
// build carries on from that commit, and the next review is told what was asked for. It costs no try: all of them are there again.
func (c *Controller) SendBack(ctx context.Context, by string, job int64, head, text string) error {
	text = strings.TrimSpace(clean(text))
	if n := utf8.RuneCountInString(text); n == 0 || n > maxWords {
		return fmt.Errorf("%w: say what must be put right, in at most %d characters (these are %d)", ErrNo, maxWords, n)
	}
	return c.withJob(ctx, job, func(tx pgx.Tx, state, cur, _ string) error {
		if state != "ready" && state != "held" || head == "" || head != cur {
			return fmt.Errorf("%w: job %d is %s at %s", ErrNo, job, state, cur)
		}
		var built, paused bool
		if err := tx.QueryRow(ctx, `SELECT j.built, control.repairs='off' AND EXISTS (SELECT 1 FROM events WHERE `+repairStarted+`)
			FROM jobs j CROSS JOIN control WHERE j.id=$2`, failsOnMain, job).Scan(&built, &paused); err != nil {
			return err
		}
		if built {
			return fmt.Errorf("%w: the work of job %d is on main already", ErrNo, job)
		}
		if paused {
			return fmt.Errorf("%w: job %d is a repair and repairs are switched off", ErrNo, job)
		}
		if err := dropCandidates(ctx, tx, job); err != nil {
			return err
		}
		// What is still to be written for this commit: nobody wants it any more, and the next one must not wait behind it.
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error='sent back by the owner' WHERE job_id=$1 AND state='wanted' AND kind IN ('push','open_pr','approve_pr')`, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM bundles WHERE job_id=$1 AND kind='checkpoint'`, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET feedback=$2, approved_sha='', approved_by='', tries=0, losses=0, bounces=0, turned=0, forge_sha='', forge_since=NULL WHERE id=$1`, job, ownersWords+text); err != nil {
			return err
		}
		if err := store.Log(ctx, tx, store.Event{Job: job, Kind: "sent-back", Actor: by, Detail: head + "\n" + text}); err != nil { // read in rejected
			return err
		}
		return store.Move(ctx, tx, job, state, "queued", by, "sent back by the owner")
	})
}

// Release lets a held or failed job go on: work that exists goes to review, anything else is built afresh.
func (c *Controller) Release(ctx context.Context, by string, job int64) error {
	return c.withJob(ctx, job, func(tx pgx.Tx, state, head, _ string) error {
		if state != "held" && state != "failed" {
			return fmt.Errorf("%w: job %d is %s", ErrNo, job, state)
		}
		// Intake would hold it again only at its next pass, and the build would have started by then.
		var seen string
		if err := tx.QueryRow(ctx, `SELECT brief_seen FROM jobs WHERE id=$1`, job).Scan(&seen); err != nil {
			return err
		}
		if why, bad := strings.CutPrefix(seen, unreadBrief); bad {
			return fmt.Errorf("%w: the brief of job %d cannot be read on main, so nothing says what to build: %s. Repair the file on main and wait for the next intake; release the job then if it is still held", ErrNo, job, why)
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET tries=0, losses=0, bounces=0, turned=0, forge_sha='', forge_since=NULL WHERE id=$1`, job); err != nil {
			return err
		}
		if err := store.Log(ctx, tx, store.Event{Job: job, Kind: "released", Actor: by}); err != nil {
			return err
		}
		var built bool
		if err := tx.QueryRow(ctx, `SELECT built FROM jobs WHERE id=$1`, job).Scan(&built); err != nil {
			return err
		}
		if built {
			if err := dropCandidates(ctx, tx, job); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE jobs SET head_sha='', approved_sha='' WHERE id=$1`, job); err != nil {
				return err
			}
			return store.Move(ctx, tx, job, state, "ready", by, "checks run again")
		}
		if state == "held" && head != "" {
			// Somebody else may have pushed to its branch since. The branch is the job's own, so its commit goes there again; it is looked at first.
			if _, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) SELECT key||':'||nextval('effects_id_seq'), job_id, kind, payload FROM effects WHERE key=$1 AND state='done'`,
				fmt.Sprintf("push:%d:%s", job, head)); err != nil {
				return err
			}
			return c.publish(ctx, tx, job, state, head)
		}
		return store.Move(ctx, tx, job, state, "queued", by, "")
	})
}

// Cancel ends a job for good, unless its landing is already on the way.
func (c *Controller) Cancel(ctx context.Context, by string, job int64) error {
	return c.withJob(ctx, job, func(tx pgx.Tx, state, _, _ string) error {
		if state == "done" || state == "landing" || state == "cancelled" {
			return fmt.Errorf("%w: job %d is %s", ErrNo, job, state)
		}
		if err := dropCandidates(ctx, tx, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE attempts SET live=false, outcome='stopped', detail='cancelled', ended_at=now() WHERE job_id=$1 AND live`, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error='cancelled' WHERE job_id=$1 AND state='wanted'`, job); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'close:'||id, id, 'close_pr', '{}' FROM jobs WHERE id=$1 AND pr<>0 `+again, job); err != nil {
			return err
		}
		return store.Move(ctx, tx, job, state, "cancelled", by, "")
	})
}

// Settings are the limits the owner may change while running. Nil leaves one as it is.
type Settings struct {
	MaxWorkers    *int     `json:"max_workers"`
	WritesPerHour *int     `json:"writes_per_hour"`
	MergeMode     *string  `json:"merge_mode"`
	DailyUSD      *float64 `json:"daily_usd_cap"`
	Intake        *string  `json:"intake"`  // on or off
	Repairs       *string  `json:"repairs"` // on or off
}

// Set changes limits and records who did.
func (c *Controller) Set(ctx context.Context, by string, s Settings) error {
	defer c.Wake()
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE control SET max_workers=coalesce($1,max_workers), writes_per_hour=coalesce($2,writes_per_hour),
			merge_mode=coalesce($3,merge_mode), merge_by=CASE WHEN $3::text IS NULL THEN merge_by ELSE $6 END,
			merge_at=CASE WHEN $3::text IS NULL THEN merge_at ELSE now() END, daily_usd_cap=coalesce($4,daily_usd_cap), intake=coalesce($5,intake), repairs=coalesce($7,repairs)`,
			s.MaxWorkers, s.WritesPerHour, s.MergeMode, s.DailyUSD, s.Intake, by, s.Repairs); err != nil {
			return fmt.Errorf("%w: %v", ErrNo, err)
		}
		raw, err := json.Marshal(s)
		if err != nil {
			return err
		}
		return store.Log(ctx, tx, store.Event{Kind: "settings", Actor: by, Detail: string(raw)})
	})
}
