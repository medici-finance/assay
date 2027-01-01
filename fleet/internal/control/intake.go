package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// intakeAgain is how often the briefs are read although main has not moved: the old tools' pull requests come and go.
const intakeAgain = 10 * time.Minute

// intake reads the briefs when main has moved. It submits those that can start and the landed ones whose checks are owed, and
// brings jobs that no worker has seen yet up to date with their brief. What it did, or why it could not, is on the board.
func (c *Controller) intake(ctx context.Context) error {
	var on, again bool
	var last string
	if err := c.DB.QueryRow(ctx, `SELECT intake='on' AND NOT stopped AND coalesce(intake_try<now()-$2::float8*interval '1 second',true),
		coalesce(intake_at<now()-$1::float8*interval '1 second',true), intake_sha FROM control`, intakeAgain.Seconds(), c.Cfg.IntakeGap.Seconds()).Scan(&on, &again, &last); err != nil || !on {
		return err
	}
	main, err := c.Main(ctx)
	if err != nil || main == last && !again {
		return err
	}
	if _, err := c.DB.Exec(ctx, `UPDATE control SET intake_try=now()`); err != nil {
		return err
	}
	if main, err = c.mainWithin(ctx, 0); err != nil { // read after last, so never older than it
		return err
	}
	if err := c.takeIn(ctx, main, last); err != nil {
		_, nerr := c.DB.Exec(ctx, `UPDATE control SET intake_note=left($1,500)`, "Could not read the briefs, trying again: "+clean(err.Error()))
		if nerr != nil {
			return nerr
		}
		return err
	}
	return nil
}

type known struct {
	id                           int64
	key, state, reason, by       string
	title, path, text, sum, gate string
	class, seen                  string
	depends                      []string
	built, started, released     bool
}

func (c *Controller) takeIn(ctx context.Context, main, last string) error {
	prs, err := c.Forge.OpenPRs(ctx, c.Cfg.Repo)
	if err != nil {
		return err
	}
	inPR := map[string]int{}
	for _, p := range prs {
		for _, k := range brief.Named(p.Body) {
			inPR[k] = p.Number
		}
	}
	branches, err := c.Forge.Branches(ctx, c.Cfg.Repo)
	if err != nil {
		return err
	}
	rows, err := c.DB.Query(ctx, `SELECT key FROM jobs WHERE repo=$1 AND state='done' AND done_at IS NOT NULL`, c.Cfg.Repo)
	if err != nil {
		return err
	}
	finished, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	// It takes some seconds, and only reads what no one changes, so it does not take the git lock.
	board, err := brief.Read(ctx, string(c.Mirror), main, c.Cfg.Repo, branches)
	if err != nil {
		return err
	}
	// Main itself knows what the fleet has landed, also when the database was restored and does not.
	landed, err := c.Mirror.Both(ctx, main, "Brief", "Fleet-Job")
	if err != nil {
		return err
	}
	for key := range landed {
		finished = append(finished, key)
	}
	all := board.Jobs(finished...) // the fleet's own landings count before the board in git says so
	want := map[string]brief.Job{}
	for _, j := range all {
		if n := inPR[strings.ToLower(j.Key)]; n != 0 && !j.Built && j.Done == "" {
			j.Hold = strings.TrimSuffix(fmt.Sprintf("pull request #%d is open for it; %s", n, j.Hold), "; ")
		}
		want[j.Key] = j
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var ok bool // the setting, the stop and the pass that another controller may have finished
		if err := tx.QueryRow(ctx, `SELECT intake='on' AND NOT stopped AND intake_sha=$1 FROM control FOR UPDATE`, last).Scan(&ok); err != nil || !ok {
			return err
		}
		jobs, err := c.knownJobs(ctx, tx)
		if err != nil {
			return err
		}
		var add []NewJob
		added := map[string]bool{}
		submit := func(j brief.Job) {
			if !added[j.Key] {
				added[j.Key] = true
				add = append(add, c.newJob(j))
			}
		}
		there := map[string]bool{}
		for _, j := range jobs {
			there[j.key] = true
		}
		after := func(j brief.Job) { // a job starts when its dependencies are done here, so those finished elsewhere are recorded
			for _, d := range j.Depends {
				if w, ok := want[d]; ok && w.Done != "" && !there[d] {
					submit(w)
				}
			}
		}
		var changed, cancelled, waiting, held int
		var unread []string
		for _, j := range jobs {
			if j.state == "done" || j.class != c.dataClass() || j.path == "" {
				continue
			}
			w, ok := want[j.key]
			did, err := c.follow(ctx, tx, j, w, ok, main)
			if err != nil {
				return fmt.Errorf("%s: %w", j.key, err)
			}
			switch did {
			case "cancelled":
				cancelled++
			case "changed":
				changed++
			}
			after(w)
		}
		for _, b := range all {
			w := want[b.Key]
			if w.Unread {
				unread = append(unread, w.Key+": "+w.Hold)
			}
			switch {
			case there[w.Key] || w.Done != "":
			case w.Hold != "":
				held++
			case w.Waits:
				waiting++
			default:
				after(w)
				submit(w)
			}
		}
		n, err := c.submit(ctx, tx, "intake", add)
		if err != nil {
			return err
		}
		for _, j := range add {
			if j.Done != "" {
				n-- // only a record, not work
			}
		}
		note := fmt.Sprintf("%d submitted, %d changed, %d cancelled. Not submitted: %d wait for other briefs, %d need the owner or are held by the old tools (\"fleet briefs import\" says which and why).", max(n, 0), changed, cancelled, waiting, held)
		if n := len(unread); n > 0 {
			note += fmt.Sprintf(" %d cannot be read, and only these are held for it: %s.", n, few(unread, "; "))
		}
		if len(board.Unnamed) > 0 {
			note += fmt.Sprintf(" Left out, because by name or place they are no briefs: %s.", few(board.Unnamed, ", "))
		}
		_, err = tx.Exec(ctx, `UPDATE control SET intake_sha=$1, intake_at=now(), intake_note=$2`, main, note)
		return err
	})
}

// few keeps a list in the note short enough to be read.
func few(l []string, sep string) string {
	if n := len(l); n > 5 {
		l = append(l[:5:5], fmt.Sprintf("and %d more", n-5))
	}
	return strings.Join(l, sep)
}

const unreadBrief = "unread: "

func (c *Controller) dataClass() string {
	if c.Cfg.DataClass == "" {
		return "real"
	}
	return c.Cfg.DataClass
}

func (c *Controller) newJob(j brief.Job) NewJob {
	return NewJob{Key: j.Key, Title: j.Title, BriefPath: j.BriefPath, Brief: j.Brief, Checks: j.Checks, Gate: j.Gate, Depends: j.Depends, DataClass: c.dataClass(), Done: j.Done, Built: j.Built, Hold: j.Hold}
}

func (c *Controller) knownJobs(ctx context.Context, tx pgx.Tx) ([]known, error) {
	// Finished jobs are listed but not locked, and their text is not needed.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM jobs WHERE repo=$1 AND state<>'done' ORDER BY id FOR UPDATE`, c.Cfg.Repo); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id, key, state, reason, title, brief_path, CASE state WHEN 'done' THEN '' ELSE brief END, checks_sha, gate, depends, data_class, built, brief_seen,
		coalesce((SELECT actor FROM events e WHERE e.job_id=j.id AND e.kind='state' ORDER BY e.id DESC LIMIT 1),''),
		EXISTS (SELECT 1 FROM attempts a WHERE a.job_id=j.id), EXISTS (SELECT 1 FROM events e WHERE e.job_id=j.id AND e.kind='released')
		FROM jobs j WHERE repo=$1 ORDER BY id`, c.Cfg.Repo)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (j known, err error) {
		return j, r.Scan(&j.id, &j.key, &j.state, &j.reason, &j.title, &j.path, &j.text, &j.sum, &j.gate, &j.depends, &j.class, &j.built, &j.seen, &j.by, &j.started, &j.released)
	})
}

// follow brings one job up to its brief on main. Once a worker has had the job, its text and checks stay, and a change is only noted.
// It returns "cancelled", "changed" or "".
func (c *Controller) follow(ctx context.Context, tx pgx.Tx, j known, b brief.Job, there bool, main string) (string, error) {
	w := c.newJob(b)
	raw, sum, err := frozen(w.Checks)
	if err != nil {
		return "", err
	}
	same := there && clean(w.Brief) == j.text && sum == j.sum
	if j.started {
		seen := "gone"
		if there {
			h := sha256.Sum256([]byte(sum + w.Brief))
			seen = hex.EncodeToString(h[:])
		}
		if same && j.seen != "" { // it is as it was again, so the next change is a new one
			_, err := tx.Exec(ctx, `UPDATE jobs SET brief_seen='' WHERE id=$1`, j.id)
			return "", err
		}
		if same || j.seen == seen || j.state == "cancelled" {
			return "", nil
		}
		what := "The brief changed on main (" + main[:12] + ") after work had started. The job keeps the text and the checks it started with."
		if !there {
			what = "The brief was removed or withdrawn on main (" + main[:12] + ") after work had started. The job goes on; cancel it if that is not wanted."
		} else if b.Unread {
			what = "The brief cannot be read on main (" + main[:12] + ") any more. The job keeps the text and the checks it started with. " + w.Hold
		}
		// What the owner wants may be another thing by now, so it does not land unseen, and an approval from before does not count.
		if _, err := tx.Exec(ctx, `UPDATE jobs SET brief_seen=$2, gate=CASE WHEN state='done' THEN gate ELSE 'human' END,
			approved_sha=CASE WHEN state='done' THEN approved_sha ELSE '' END, approved_by=CASE WHEN state='done' THEN approved_by ELSE '' END,
			reason=CASE WHEN state='ready' THEN left(ltrim(reason||' '||$3),2000) ELSE reason END WHERE id=$1`, j.id, seen, what); err != nil {
			return "", err
		}
		return "", store.Log(ctx, tx, store.Event{Job: j.id, Kind: "brief-changed", Actor: "intake", Detail: what})
	}
	if j.state == "cancelled" && j.by != "intake" {
		return "", nil // someone decided that
	}
	// Before a build has started, brief_seen says only why the brief cannot be read, for a release to be refused: see Release.
	bad := ""
	if there && b.Unread {
		bad = unreadBrief + w.Hold
	}
	if j.seen != bad {
		if _, err := tx.Exec(ctx, `UPDATE jobs SET brief_seen=$2 WHERE id=$1`, j.id, bad); err != nil {
			return "", err
		}
	}
	if j.released && !b.Unread { // the owner let it go on in spite of what held it, but not without a text and checks
		w.Hold = ""
	}
	if !there || w.Hold != "" {
		why := "its brief is withdrawn or no longer on main"
		if there {
			why = "its brief may not start now: " + w.Hold
		}
		switch {
		case j.state == "cancelled":
			return "", nil
		case b.Unread && j.state == "held": // the text that was read last stays
			if j.reason == w.Hold || j.by == "controller" {
				return "", nil
			}
			_, err := tx.Exec(ctx, `UPDATE jobs SET reason=left($2,2000) WHERE id=$1`, j.id, w.Hold)
			return "changed", err
		case there && j.state == "held":
			if same && (j.reason == w.Hold || j.by == "controller") {
				return "", nil
			}
			if err := c.rewrite(ctx, tx, j, w, raw, sum); err != nil || j.by == "controller" {
				return "changed", err
			}
			_, err := tx.Exec(ctx, `UPDATE jobs SET reason=left($2,2000) WHERE id=$1`, j.id, w.Hold)
			return "changed", err
		}
		if err := dropCandidates(ctx, tx, j.id); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error='cancelled' WHERE job_id=$1 AND state='wanted'`, j.id); err != nil {
			return "", err
		}
		return "cancelled", store.Move(ctx, tx, j.id, j.state, "cancelled", "intake", why)
	}
	to, reason := w.initial()
	if j.state == "held" && j.by == "controller" && to != "done" || to == "held" {
		to = j.state // what held it is not in the brief
	}
	if same && to == j.state && w.Built == j.built && w.Gate == j.gate && oneLine(w.Title) == j.title && slices.Equal(w.Depends, j.depends) {
		return "", nil
	}
	if err := c.rewrite(ctx, tx, j, w, raw, sum); err != nil {
		return "", err
	}
	if to == "done" {
		reason = "finished outside the fleet"
		if _, err := tx.Exec(ctx, `UPDATE jobs SET landed_sha=$2 WHERE id=$1`, j.id, w.Done); err != nil {
			return "", err
		}
	}
	if to != j.state {
		return "changed", store.Move(ctx, tx, j.id, j.state, to, "intake", reason)
	}
	return "changed", nil
}

func (c *Controller) rewrite(ctx context.Context, tx pgx.Tx, j known, w NewJob, raw json.RawMessage, sum string) error {
	if err := dropCandidates(ctx, tx, j.id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE jobs SET title=$2, brief_path=$3, brief=$4, checks=$5, checks_sha=$6, gate=$7, depends=$8, built=$9, head_sha='', approved_sha='', ready_at=now(), updated_at=now() WHERE id=$1`,
		j.id, oneLine(w.Title), w.BriefPath, clean(w.Brief), raw, sum, w.Gate, w.Depends, w.Built); err != nil {
		return err
	}
	return store.Log(ctx, tx, store.Event{Job: j.id, Kind: "brief-updated", Actor: "intake", Detail: "taken from main before work started"})
}
