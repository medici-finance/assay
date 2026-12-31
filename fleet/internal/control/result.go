package control

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/pgroup"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// Accept takes an attempt's result. It ends the attempt and moves the job in one transaction, so a repeat, a late worker and a
// stopped worker can change nothing. An exact repeat of an accepted result succeeds.
func (c *Controller) Accept(ctx context.Context, attempt int64, raw []byte) error {
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	var job int64
	var live bool
	var kind, subject, base, own, text, prev string
	var checks []api.Check
	err := c.DB.QueryRow(ctx, `SELECT a.job_id, a.live, a.kind, a.subject, a.result_sha, j.base_sha, j.brief_path, j.brief, j.checks FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.id=$1`, attempt).
		Scan(&job, &live, &kind, &subject, &prev, &base, &own, &text, &checks)
	if err != nil {
		return err
	}
	if !live {
		if prev == digest {
			return nil
		}
		return ErrGone
	}
	var r api.Result
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("%w: %v", ErrBad, err)
	}
	r.Detail, r.Look, r.Notes = clean(r.Detail), clean(r.Look), clean(r.Notes)
	if r.Outcome != "ok" && r.Outcome != "wrong" {
		return fmt.Errorf("%w: outcome %q", ErrBad, r.Outcome)
	}
	var hold, idle, risk string
	var files []heldFile
	if kind == "check" && r.Outcome == "ok" {
		idle = strings.TrimSpace(brief.Idle(checks, r.Idle) + " " + r.Notes)
		r.Detail = strings.TrimSpace(r.Detail + " " + idle)
	}
	switch kind {
	case "build":
		if r.Outcome == "ok" {
			if hold, files, err = c.takeBundle(ctx, job, attempt, base, own, text, &r); err != nil {
				return err
			}
			if risk, err = c.risk(ctx, base, r.Head, text); err != nil {
				return err
			}
		}
	default:
		// Evidence counts only for the commit that was handed out.
		if r.Subject != subject {
			return fmt.Errorf("%w: examined %s, not %s", ErrBad, r.Subject, subject)
		}
		if err := c.judge(ctx, job, kind, &r); err != nil {
			return err
		}
	}
	defer c.Wake()
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var state string
		var tries, maxTries int
		if err := tx.QueryRow(ctx, `SELECT state, tries, max_tries FROM jobs WHERE id=$1 FOR UPDATE`, job).Scan(&state, &tries, &maxTries); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE attempts SET live=false, outcome=$2, detail=left($3,4000), result_sha=$4, ended_at=now() WHERE id=$1 AND live`, attempt, r.Outcome, r.Detail, digest)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrGone
		}
		if err := store.Log(ctx, tx, store.Event{Job: job, Attempt: attempt, Kind: "attempt-" + r.Outcome, Actor: "worker", Detail: kind + ": " + r.Detail}); err != nil {
			return err
		}
		if kind != "build" {
			for _, row := range r.Rows {
				if _, err := tx.Exec(ctx, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,command,exit_code,pass,output,output_sha,unknown)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8,right($9,16384),$10,$11)`, job, attempt, subject, kind, row.ID, row.Command, row.ExitCode, row.Pass, clean(row.Output), row.OutputSHA, row.Unknown); err != nil {
					return err
				}
			}
		}
		if kind == "review" && r.Notes != "" { // no verdict: it stands beside the rows that are one, and nobody has to act on it
			if _, err := tx.Exec(ctx, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass,output) VALUES ($1,$2,$3,$4,'notes',true,left($5,16384))`, job, attempt, subject, kind, r.Notes); err != nil {
				return err
			}
		}
		if kind == "check" {
			// The merge train decides what a failure means: only one on top of real main counts against the job.
			verdict := map[string]string{"ok": "pass", "wrong": "fail"}[r.Outcome]
			if tag, err := tx.Exec(ctx, `UPDATE candidates SET verdict=$2 WHERE sha=$1 AND job_id=$3 AND verdict=''`, subject, verdict, job); err != nil || tag.RowsAffected() == 0 || r.Outcome != "ok" {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE jobs SET idle=left($2,2000) WHERE id=$1`, job, idle); err != nil || r.Look == "" {
				return err
			}
			// Also when the owner has approved this commit: they had not been told this. Each answer is asked about once for a commit; one that
			// differs only in its numbers, as times do, is the same.
			_, err := tx.Exec(ctx, `UPDATE jobs SET gate='human', reason=left($2,2000), looked_sha=head_sha, approved_sha='', approved_by='', updated_at=now(),
				looked=(CASE WHEN looked_sha=head_sha THEN looked ELSE '{}' END)||$3::text
				WHERE id=$1 AND state='ready' AND NOT built AND (looked_sha<>head_sha OR $3<>ALL(looked))`, job, strings.TrimSpace(r.Look+" "+idle), digits.ReplaceAllString(r.Look, "0"))
			return err
		}
		if r.Outcome == "wrong" {
			return c.sendBack(ctx, tx, job, state, tries, maxTries, "worker", kind+": "+r.Detail)
		}
		if kind == "review" {
			if _, err := tx.Exec(ctx, `UPDATE jobs SET ready_at=clock_timestamp(), losses=0, turned=0 WHERE id=$1`, job); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE effects SET state='dropped', done_at=now(), error='a newer commit was reviewed' WHERE lane='approve:'||$1::bigint AND state='wanted'`, job); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('approve:'||$1::bigint||':'||$2::text,$1,'approve_pr',jsonb_build_object('sha',$2::text)) `+again, job, subject); err != nil {
				return err
			}
			var idle string // from an earlier commit of this job, whose checks have run
			if err := tx.QueryRow(ctx, `SELECT idle FROM jobs WHERE id=$1`, job).Scan(&idle); err != nil {
				return err
			}
			var risk string // of the commit that was reviewed
			if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT detail FROM events WHERE job_id=$1 AND kind='not-low-risk'
				AND attempt_id=(SELECT max(id) FROM attempts WHERE job_id=$1 AND kind='build') ORDER BY id DESC LIMIT 1),'')`, job).Scan(&risk); err != nil {
				return err
			}
			var changed string // the brief, since work started
			if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT detail FROM events WHERE job_id=$1 AND kind='brief-changed' ORDER BY id DESC LIMIT 1),'')`, job).Scan(&changed); err != nil {
				return err
			}
			alone := ""
			if c.Reviewer == nil {
				alone = noReviewer
				if _, err := tx.Exec(ctx, `UPDATE jobs SET gate='human' WHERE id=$1`, job); err != nil {
					return err
				}
			}
			notes := r.Notes
			if notes != "" {
				notes = "The review notes: " + notes
			}
			return store.Move(ctx, tx, job, state, "ready", "reviewer", strings.Join(strings.Fields(brief.Unread(checks)+" "+changed+" "+risk+" "+alone+" "+idle+" "+notes), " "))
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET head_sha=$2, feedback='', losses=0, turned=0 WHERE id=$1`, job, r.Head); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bundles (job_id,kind,sha,data) VALUES ($1,'head',$2,$3) ON CONFLICT (job_id,kind) DO UPDATE SET sha=$2, data=$3, at=now()`, job, r.Head, r.Bundle); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM bundles WHERE job_id=$1 AND kind='checkpoint'`, job); err != nil {
			return err
		}
		var ask []heldFile
		if hold != "" {
			if ask, err = notYetLetGo(ctx, tx, job, files); err != nil {
				return err
			}
			risk = strings.TrimSuffix(hold+"; "+risk, "; ") // also when nobody is asked now: the owner is told before it lands
		}
		if risk != "" {
			if _, err := tx.Exec(ctx, `UPDATE jobs SET gate='human' WHERE id=$1`, job); err != nil {
				return err
			}
			if err := store.Log(ctx, tx, store.Event{Job: job, Attempt: attempt, Kind: "not-low-risk", Actor: "controller", Detail: clean(risk)}); err != nil {
				return err
			}
		}
		if len(ask) > 0 {
			if len(ask) < len(files) {
				var names []string
				for _, f := range ask {
					names = append(names, f.name)
				}
				risk = "still to look at, the rest is as you let it go on: " + strings.Join(names, ", ") + "; " + risk
			}
			shown := clean(risk)
			if err := store.Move(ctx, tx, job, state, "held", "controller", shown); err != nil {
				return err
			}
			// A release only covers what the owner saw. Count the whole reason, including the list of new files.
			if shown != risk || utf8.RuneCountInString(shown) > store.DetailLimit {
				return nil
			}
			for _, f := range ask { // after the move: a release that comes next is about these
				if f.once && clean(f.said) == f.said && utf8.RuneCountInString(f.said) <= store.DetailLimit {
					if err := store.Log(ctx, tx, store.Event{Job: job, Attempt: attempt, Kind: "held-file", Actor: "controller", Detail: f.said}); err != nil {
						return err
					}
				}
			}
			return nil
		}
		return c.publish(ctx, tx, job, state, r.Head)
	})
}

var digits = regexp.MustCompile(`[0-9]+`)

// heldFile is one file for which a job is held.
type heldFile struct {
	name string // as it is shown
	said string // mode and content, then why it is asked about: all that a person who lets the job go on has agreed to
	once bool   // who let exactly this go on is not asked again
}

// notYetLetGo leaves out the files that this job was held for before, with the same content and for the same reason, when a person let it go
// on from there. Without this, every try after a review would wait anew.
func notYetLetGo(ctx context.Context, tx pgx.Tx, job int64, files []heldFile) (ask []heldFile, err error) {
	rows, err := tx.Query(ctx, `SELECT h.detail FROM events h WHERE h.job_id=$1 AND h.kind='held-file'
		AND (SELECT n.kind FROM events n WHERE n.job_id=$1 AND n.id>h.id AND n.kind IN ('state','released') ORDER BY n.id LIMIT 1)='released'`, job)
	if err != nil {
		return nil, err
	}
	known, err := pgx.CollectRows(rows, pgx.RowTo[string])
	for _, f := range files {
		if !f.once || !slices.Contains(known, f.said) {
			ask = append(ask, f)
		}
	}
	return ask, err
}

const noReviewer = "No reviewer account is set up that could approve this, so it waits for you."

var shaRE = regexp.MustCompile(`^[0-9a-f]{0,64}$`)

// clean makes a text storable that came from a worker, the forge or a command: without secrets, and without NUL, which PostgreSQL text
// cannot hold. SQL cuts texts to length, so this comes first.
func clean(s string) string { return redact.String(strings.ToValidUTF8(s, "?")) }

// publish wants the branch push and the pull request, in the caller's transaction.
func (c *Controller) publish(ctx context.Context, tx pgx.Tx, job int64, from, head string) error {
	if err := c.claimToPublish(ctx, tx, job); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) VALUES ($1,$2,'push',jsonb_build_object('sha',$3::text)) `+again,
		fmt.Sprintf("push:%d:%s", job, head), job, head); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO effects (key,job_id,kind,payload) VALUES ($1,$2,'open_pr','{}') `+again,
		fmt.Sprintf("pr:%d", job), job); err != nil {
		return err
	}
	if err := store.Move(ctx, tx, job, from, "publishing", "controller", ""); err != nil {
		return err
	}
	var open int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM effects WHERE lane='job:'||$1::bigint AND state='wanted'`, job).Scan(&open); err != nil || open > 0 {
		return err
	}
	return store.Move(ctx, tx, job, "publishing", "reviewing", "controller", "already published") // the same commit as before
}

// again wants an effect once, and once more if it was dropped; then it goes behind what was wanted before it.
const again = `ON CONFLICT (key) DO UPDATE SET id=nextval('effects_id_seq'), state='wanted', not_before=now(), done_at=NULL WHERE effects.state='dropped'`

const stillOpen = "\n\nStill open from before:\n"

// nextFeedback keeps the owner's latest request even if a review fills the limit, a build fails or main moves.
// Read the request from the history, since a successful build clears the previous feedback.
func nextFeedback(ctx context.Context, tx pgx.Tx, job int64, why string, failedBuild bool) (string, error) {
	var previous, request string
	if err := tx.QueryRow(ctx, `SELECT feedback, coalesce((SELECT substr(detail,strpos(detail,E'\n')+1)
		FROM events WHERE job_id=$1 AND kind='sent-back' ORDER BY id DESC LIMIT 1),'') FROM jobs WHERE id=$1`,
		job).Scan(&previous, &request); err != nil {
		return "", err
	}
	if request != "" {
		request = ownersWords + request
		if previous == request {
			previous = ""
		}
		request = stillOpen + request
		previous = strings.TrimSuffix(previous, request)
	}
	// A failed build has answered none of the findings. Keep those, but only the latest build failure.
	if failedBuild {
		if strings.HasPrefix(previous, "build: ") {
			_, previous, _ = strings.Cut(previous, stillOpen)
		}
		if previous != "" {
			why += stillOpen + previous
		}
	}
	limit := 12000 - utf8.RuneCountInString(request)
	if utf8.RuneCountInString(why) > limit {
		why = string([]rune(why)[:limit])
	}
	return why + request, nil
}

// sendBack returns a wrong result to the queue with the reason, until the tries are used up.
func (c *Controller) sendBack(ctx context.Context, tx pgx.Tx, job int64, from string, tries, maxTries int, actor, why string) error {
	feedback, err := nextFeedback(ctx, tx, job, clean(why), from == "building")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE jobs SET tries=tries+1, feedback=$2 WHERE id=$1`, job, feedback); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM bundles WHERE job_id=$1 AND kind='checkpoint'`, job); err != nil {
		return err
	}
	to := "queued"
	if tries+1 >= maxTries {
		to = "failed"
	}
	return store.Move(ctx, tx, job, from, to, actor, clean(why))
}

// takeBundle imports a build's commits and checks that they are what the worker says.
func (c *Controller) takeBundle(ctx context.Context, job, attempt int64, base, own, text string, r *api.Result) (hold string, files []heldFile, err error) {
	c.git.Lock()
	defer c.git.Unlock()
	head, err := c.Mirror.Unbundle(ctx, r.Bundle, headRef(job)+"-new")
	if err != nil {
		return "", nil, c.unread(ctx, base, r.Bundle, err)
	}
	if head != r.Head {
		return "", nil, fmt.Errorf("%w: bundle holds %s, not %s", ErrBad, head, r.Head)
	}
	// Exactly one commit on the base. Any other parent could carry changes that a diff against the base does not show.
	p, err := c.Mirror.Parents(ctx, head)
	if err != nil {
		return "", nil, err
	}
	if len(p) != 1 || p[0] != base {
		return "", nil, fmt.Errorf("%w: %s must be one commit on %s, not on %v", ErrBad, head, base, p)
	}
	changed, err := c.Mirror.Changed(ctx, base, head)
	if err != nil {
		return "", nil, err
	}
	if len(changed) == 0 {
		return "", nil, fmt.Errorf("%w: nothing changed", ErrBad)
	}
	if err := c.signed(ctx, job, head); err != nil {
		return "", nil, err
	}
	if err := c.Mirror.SetRef(ctx, headRef(job), head); err != nil {
		return "", nil, err
	}
	existing, err := c.Mirror.Existing(ctx, base, changed)
	if err != nil {
		return "", nil, err
	}
	at, err := c.Mirror.Entries(ctx, head, changed)
	if err != nil {
		return "", nil, err
	}
	var links []string
	for _, p := range changed {
		if strings.HasPrefix(at[p], "120000 ") || strings.HasPrefix(at[p], "160000 ") { // a link can point at the very answer that a check compares with
			links = append(links, p)
		}
	}
	why := []string{c.Cfg.Protected(changed, own), c.Cfg.Scope(text, changed, existing)}
	if len(links) > 0 {
		why = append(why, "the change makes links, not files: "+brief.Names(links))
	}
	if hold = strings.Join(slices.DeleteFunc(why, func(s string) bool { return s == "" }), "; "); hold == "" {
		return "", nil, nil
	}
	protected, unnamed := 0, 0
	for _, p := range changed { // each alone, so that nothing has to be read out of a text about several
		one := []string{p}
		a, b, link := c.Cfg.Protected(one, own), c.Cfg.Scope(text, one, existing), slices.Contains(links, p)
		if a == "" && b == "" && !link {
			continue
		}
		if a != "" {
			protected++
		}
		if b != "" {
			unnamed++
		}
		files = append(files, heldFile{brief.Names(one), cmp.Or(at[p], "gone") + ": " + a + "; " + b, !link && brief.OnceIsEnough(p, a, b)})
	}
	if len(files) == 0 || max(protected, unnamed) > brief.MostNamed { // the text does not name them all
		for i := range files {
			files[i].once = false
		}
		files = append(files, heldFile{name: "more"})
	}
	return hold, files, nil
}

// signed compares what a build's commit says of itself with what the worker writes there (snapshot and build in internal/worker): the change
// lands with it. The dates are the worker's own.
func (c *Controller) signed(ctx context.Context, job int64, head string) error {
	var title, key string
	if err := c.DB.QueryRow(ctx, `SELECT title, key FROM jobs WHERE id=$1`, job).Scan(&title, &key); err != nil {
		return err
	}
	author, committer, message, err := words(ctx, c.Mirror, head)
	if err != nil {
		return err
	}
	const fleet = "Assay fleet <fleet@localhost>"
	if author != fleet || committer != fleet || message != title+"\n\nFleet-Job: "+key+"\n" {
		return fmt.Errorf("%w: author, committer or message of %s are not those that a worker writes", ErrBad, head)
	}
	return nil
}

// words are what a commit says besides its content: author and committer as "name <address>", and the message as it stands.
func words(ctx context.Context, r gitx.Repo, sha string) (author, committer, message string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", string(r), "cat-file", "commit", sha)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := pgroup.Run(ctx, cmd); err != nil {
		return "", "", "", fmt.Errorf("git cat-file: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	head, message, _ := strings.Cut(out.String(), "\n\n")
	had := map[string]bool{}
	for l := range strings.SplitSeq(head, "\n") {
		what, who, _ := strings.Cut(l, " ")
		who = who[:strings.LastIndexByte(who, '>')+1] // the date follows
		switch {                                      // all that a worker's commit has, each once and the parent before the author: anything else makes the author one that nobody is
		case what == "parent" && !had["author"]: // how many there are is looked at elsewhere
		case had[what]:
			author += "\n" + l
		case what == "tree":
		case what == "author":
			author = who + author
		case what == "committer":
			committer = who
		default:
			author += "\n" + l
		}
		had[what] = true
	}
	return author, committer, message, nil
}

// risk says why the change is no low-risk one, "" when it is.
func (c *Controller) risk(ctx context.Context, base, head, text string) (string, error) {
	c.git.Lock()
	defer c.git.Unlock()
	changed, err := c.Mirror.Changed(ctx, base, head)
	if err != nil {
		return "", err
	}
	var own []string
	// Main may have more risk paths by now, and must not lose those the work began with. It is taken as last fetched, so that finished work does
	// not wait for the forge.
	at := []string{base}
	if c.Mirror.Has(ctx, "refs/heads/main") {
		at = append(at, "refs/heads/main")
	}
	for _, at := range at {
		l, err := brief.RiskPaths(ctx, string(c.Mirror), at, c.Cfg.Repo)
		if errors.Is(err, brief.ErrRiskPaths) {
			return "Not low risk: " + err.Error() + ".", nil
		} else if err != nil {
			return "", err
		}
		own = append(own, l...)
	}
	return c.Cfg.NotLow(text, changed, own), nil
}

// unread is what a bundle that could not be imported means. Only a fault of its own is a bad result: a full disk, a timeout or a mirror that
// lacks the base is not the worker's doing, and it sends the same again.
func (c *Controller) unread(ctx context.Context, base string, bundle []byte, err error) error {
	head, _, _ := bytes.Cut(bundle, []byte("\n\n"))
	builds := bytes.Contains(head, []byte("\n-"+base)) // it says itself which commit it needs
	if ctx.Err() != nil || gitx.Machine(err) || builds && !c.Mirror.Has(ctx, base) {
		return fmt.Errorf("bundle not imported: %w", err)
	}
	return fmt.Errorf("%w: %v", ErrBad, err)
}

// judge recomputes the outcome from the rows: every frozen check that a worker can run must be there, once, with its frozen command, and
// pass. The others are the owner's, so nothing a worker says about them is accepted.
func (c *Controller) judge(ctx context.Context, job int64, kind string, r *api.Result) error {
	want := map[string]string{"review": "", "security": ""}
	if kind == "check" {
		var raw []byte
		if err := c.DB.QueryRow(ctx, `SELECT checks FROM jobs WHERE id=$1`, job).Scan(&raw); err != nil {
			return err
		}
		var checks []api.Check
		if err := json.Unmarshal(raw, &checks); err != nil {
			return err
		}
		want = map[string]string{}
		for _, k := range brief.Runs(checks) {
			want[k.ID] = k.Run
		}
		if len(want) == 0 {
			r.Outcome, r.Detail, r.Rows = "wrong", "the brief has no checks that the fleet can run", nil
			return nil
		}
	}
	pass := true
	var failed []string
	for _, row := range r.Rows {
		cmd, ok := want[row.ID]
		if !ok || (kind == "check" && cmd != row.Command) {
			return fmt.Errorf("%w: row %q was not asked for", ErrBad, row.ID)
		}
		if !shaRE.MatchString(row.OutputSHA) {
			return fmt.Errorf("%w: row %q has an output hash that is none", ErrBad, row.ID)
		}
		if row.Pass && row.Unknown {
			return fmt.Errorf("%w: row %q cannot pass and be unknown", ErrBad, row.ID)
		}
		delete(want, row.ID)
		if !row.Pass {
			pass = false
			failed = append(failed, row.ID)
		}
	}
	if len(want) > 0 {
		if r.Outcome == "ok" {
			return fmt.Errorf("%w: %d rows are missing", ErrBad, len(want))
		}
		pass = false
	}
	if pass != (r.Outcome == "ok") {
		if r.Outcome == "ok" {
			return fmt.Errorf("%w: claims ok with failing rows %v", ErrBad, failed)
		}
		return fmt.Errorf("%w: claims wrong with every row passing", ErrBad)
	}
	return nil
}

// SaveCheckpoint keeps a build's work so far, so that its replacement need not start again.
func (c *Controller) SaveCheckpoint(ctx context.Context, attempt int64, data []byte) error {
	var job int64
	var base string
	err := c.DB.QueryRow(ctx, `SELECT a.job_id, j.base_sha FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.id=$1 AND a.live AND a.kind='build'`, attempt).Scan(&job, &base)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGone
	}
	if err != nil {
		return err
	}
	c.git.Lock()
	ref := attemptRef(attempt) + "-cp"
	sha, err := c.Mirror.Unbundle(ctx, data, ref)
	c.Mirror.DelRef(ctx, ref)
	c.git.Unlock()
	if err != nil {
		return c.unread(ctx, base, data, err)
	}
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		var live bool
		if _, err := tx.Exec(ctx, `SELECT 1 FROM jobs WHERE id=$1 FOR UPDATE`, job); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT live FROM attempts WHERE id=$1`, attempt).Scan(&live); err != nil {
			return err
		}
		if !live {
			return ErrGone
		}
		_, err := tx.Exec(ctx, `INSERT INTO bundles (job_id,kind,sha,data) VALUES ($1,'checkpoint',$2,$3) ON CONFLICT (job_id,kind) DO UPDATE SET sha=$2, data=$3, at=now()`, job, sha, data)
		return err
	})
}
