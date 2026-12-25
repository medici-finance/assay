package control

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// The repository keeps its own account of what was verified: an Evidence section in each brief, one file per run under
// docs/streams/verify-outcomes, and the board's rows. This file writes the fleet's check runs there, as the verifier.
//
// What is owed is a row in records, made in the transaction that closed the run. Main says what is written already. The text is
// a pure function of a commit of main and the rows, so a batch can be made again after a restart. Several runs share one commit,
// on a branch with a draft pull request; with merge_mode=approve a person merges it, with auto the controller does when the
// merge train is empty or the evidence has waited an hour.

const evidencePatience = time.Hour

// owe notes that the repository must be told about the job's check run on sha. The job row must be locked.
func owe(ctx context.Context, tx pgx.Tx, job int64, sha, outcome string) error {
	_, err := tx.Exec(ctx, `INSERT INTO records (job_id,attempt_id,outcome) SELECT j.id, a.id, $3 FROM jobs j JOIN attempts a ON a.job_id=j.id
		WHERE j.id=$1 AND j.brief_path<>'' AND a.kind='check' AND a.subject=$2 AND a.outcome=$4 ORDER BY a.id DESC LIMIT 1 ON CONFLICT DO NOTHING`,
		job, sha, outcome, map[bool]string{true: "ok", false: "wrong"}[outcome == "verified"])
	return err
}

// run is one check run that the repository must hold.
type run struct {
	id                                  int64
	outcome, uid, key, path, brief, sha string
	head, landed                        string
	pr                                  int
	built, reviewed                     bool
	started, ended                      time.Time
	approved                            *time.Time
	checks                              []api.Check
	rows                                map[string]brief.Witness
	passed                              map[string]bool
}

func (c *Controller) runs(ctx context.Context, where string, arg any) ([]run, error) {
	rows, err := c.DB.Query(ctx, `SELECT r.id, r.outcome, j.uid, j.key, j.brief_path, j.brief, a.subject, j.head_sha, j.landed_sha, j.pr, j.built, j.checks, a.started_at, a.ended_at,
		EXISTS (SELECT 1 FROM evidence e WHERE e.job_id=j.id AND e.kind='review' AND e.commit_sha=j.head_sha AND e.pass),
		(SELECT max(at) FROM events v WHERE v.job_id=j.id AND v.kind='approved' AND v.detail=j.head_sha AND j.approved_sha=j.head_sha),
		(SELECT coalesce(json_agg(json_build_object('id',e.row_id,'exit',e.exit_code,'pass',e.pass,'sha',e.output_sha)),'[]') FROM evidence e WHERE e.attempt_id=a.id)
		FROM records r JOIN jobs j ON j.id=r.job_id JOIN attempts a ON a.id=r.attempt_id WHERE `+where+` ORDER BY (r.state='owed') DESC, r.id LIMIT 200`, arg)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r run, err error) {
		var checks, found []byte
		if err := row.Scan(&r.id, &r.outcome, &r.uid, &r.key, &r.path, &r.brief, &r.sha, &r.head, &r.landed, &r.pr, &r.built, &checks, &r.started, &r.ended, &r.reviewed, &r.approved, &found); err != nil {
			return r, err
		}
		var ev []struct {
			ID, SHA string
			Exit    int
			Pass    bool
		}
		if err := errors.Join(json.Unmarshal(checks, &r.checks), json.Unmarshal(found, &ev)); err != nil {
			return r, err
		}
		r.rows, r.passed = map[string]brief.Witness{}, map[string]bool{}
		for _, e := range ev {
			r.rows[e.ID], r.passed[e.ID] = brief.Witness{ID: e.ID, Exit: e.Exit, OutputSHA: e.SHA}, e.Pass
		}
		return r, nil
	})
	slices.SortFunc(list, func(a, b run) int { return cmp.Compare(a.id, b.id) }) // the order of entries is part of the batch
	return list, err
}

func (r run) stream() string { s, _, _ := strings.Cut(r.key, "/"); return s }
func (r run) num() string    { _, n, _ := strings.Cut(r.key, "/"); return n }

// title is the heading of the run's entry, by which it is found again on main.
func (r run) title() string {
	return "### " + r.ended.UTC().Format(time.DateOnly) + " — fleet job " + r.uid[:12]
}

// says states what was run and by whom. It holds nothing that a worker wrote.
func (r run) says() string {
	s := "Each check ran in a fresh checkout of `" + r.sha + "`, a commit of main, in a worker that did not make the change."
	if !r.built && r.reviewed {
		s += " Another worker reviewed `" + r.head + "`, which that commit merged."
	}
	if r.approved != nil {
		s += " The holder of the fleet's operator token approved that change on " + r.approved.UTC().Format(time.DateOnly) + "; this names no person and is not the sign-off."
	}
	return s
}

// outcomeFile is a file under verify-outcomes, in the shape the desk tools read.
type outcomeFile struct {
	TS        string       `json:"ts"`
	Brief     string       `json:"brief"`
	Outcome   string       `json:"outcome"`
	SHA       string       `json:"sha"`
	SourceSHA string       `json:"source_sha"`
	Schema    string       `json:"wake_schema,omitempty"`
	ID        string       `json:"receipt_id,omitempty"`
	Repo      string       `json:"repo"`
	Verifier  string       `json:"verifier"`
	Held      []any        `json:"rows,omitempty"`
	Kind      string       `json:"blocker_kind,omitempty"`
	Ref       string       `json:"blocker_ref,omitempty"`
	Wake      string       `json:"wake_predicate,omitempty"`
	PRs       []outcomePR  `json:"prs,omitempty"`
	Started   string       `json:"started"`
	Finished  string       `json:"finished"`
	Passed    int          `json:"rows_passed,omitempty"`
	Total     int          `json:"rows_total"`
	Results   []outcomeRow `json:"row_results"`
}
type outcomePR struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Merge  string `json:"merge_sha"`
}
type outcomeRow struct {
	Row    string `json:"row"`
	Result string `json:"result"`
}

// outcome gives the path and text of the run's outcome file.
func (c *Controller) outcome(r run) (string, string, error) {
	at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	o := outcomeFile{TS: at(r.ended), Brief: r.key, Outcome: r.outcome, SHA: r.sha, SourceSHA: r.sha, Repo: c.Cfg.Repo, Verifier: c.Verifier.Login,
		Started: at(r.started), Finished: at(r.ended), Total: len(r.checks)}
	if r.pr != 0 && r.landed == r.sha && !r.built {
		o.PRs = []outcomePR{{c.Cfg.Repo, r.pr, r.landed}}
	}
	for _, k := range r.checks {
		w, ran := r.rows[k.ID]
		result := "pass"
		switch {
		case !ran || !r.passed[k.ID] && couldNotRun(w.Exit):
			result = "could-not-run"
		case !r.passed[k.ID]:
			result = "fail"
		default:
			o.Passed++
		}
		if result != "pass" {
			o.Held = append(o.Held, k.ID)
		}
		o.Results = append(o.Results, outcomeRow{k.ID, result})
	}
	if r.outcome != "verified" {
		// The old queue must leave the brief alone until the fleet has run it again: the action it waits for is this job.
		sum := sha256.Sum256(fmt.Appendf(nil, "%s %s %s", r.uid, r.sha, o.TS))
		o.Schema, o.ID, o.Wake, o.Ref = "verify-wake-v1", "vw1-"+hex.EncodeToString(sum[:8]), "referenced-action-completed", "fleet-job:"+r.uid[:12]
		o.Kind = map[string]string{"verify-fail": "implementation", "blocked": "environment"}[r.outcome]
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return "", "", err
	}
	text := string(raw) + "\n"
	sum := sha256.Sum256([]byte(text))
	return fmt.Sprintf("docs/streams/verify-outcomes/%s/%s-%s-%x.json", r.stream(), r.num(), r.ended.UTC().Format("20060102T150405Z"), sum[:6]), text, nil
}

func couldNotRun(exit int) bool { return exit == -1 || exit == 126 || exit == 127 }

// recorded is what one commit of main says about a set of runs.
type recorded struct {
	key   string           // main and the runs that were asked about
	needs []int64          // runs that main does not hold in full
	state map[int64]string // written or settled
	note  map[int64]string
	files map[string]string // what is missing, by path
	at    time.Time         // end of the latest run in needs
	batch string            // the batch that was tried on this main
	moves []string          // board rows that go to verified
	merge want              // the commit that would land it; empty when it does not fit
}

// compose works out what must change on main for these runs. It writes nothing. The git lock must be held.
func (c *Controller) compose(ctx context.Context, main string, runs []run) (recorded, error) {
	out := recorded{key: main, state: map[int64]string{}, note: map[int64]string{}, files: map[string]string{}}
	read := func(p string) (string, error) {
		if s, ok := out.files[p]; ok {
			return s, nil
		}
		s, _, err := c.Mirror.File(ctx, main, p)
		return s, err
	}
	for _, r := range runs {
		out.key += fmt.Sprint(" ", r.id)
		file, text, err := c.outcome(r)
		if err != nil {
			return out, err
		}
		held, err := read(file)
		if err != nil {
			return out, err
		}
		need := func(p, s string) {
			out.files[p] = s
			if !slices.Contains(out.needs, r.id) {
				out.needs = append(out.needs, r.id)
			}
			if r.ended.After(out.at) {
				out.at = r.ended
			}
		}
		if r.outcome != "verified" {
			if held == "" {
				need(file, text)
			} else {
				out.state[r.id] = "settled"
			}
			continue
		}
		body, err := read(r.path)
		if err != nil {
			return out, err
		}
		now, err1 := brief.Read(r.key, body)
		then, err2 := brief.Read(r.key, r.brief)
		if body == "" || errors.Join(err1, err2) != nil {
			out.state[r.id], out.note[r.id] = "settled", "the brief is gone from main or cannot be read"
			continue
		}
		has, last := brief.HasEvidence(body, r.title())
		if !has {
			if !brief.SameChecks(now, then) || len(then.Rows) != len(r.checks) {
				out.state[r.id], out.note[r.id] = "settled", "the brief's checks were changed after they ran"
				continue
			}
			var rows []brief.Witness
			for _, row := range then.Rows {
				w := r.rows[row.ID]
				w.Raw = row.Raw
				rows = append(rows, w)
			}
			entry := brief.Evidence(r.title(), r.says(), c.Verifier.Login, c.Cfg.Principal, r.sha, r.ended.UTC().Format(time.DateOnly), rows)
			if string(redact.Bytes([]byte(entry))) != entry {
				out.state[r.id], out.note[r.id] = "settled", "a check's command looks like it holds a secret"
				continue
			}
			need(r.path, brief.AddEvidence(body, entry))
			need(file, text)
			last = true
		}
		// The board's row follows only for a brief that no person must decide, and only from implemented: `statusgen reconcile`
		// brings it there. The same rule as `statusgen verifyflip`.
		board := path.Join(path.Dir(r.path), "README.md")
		readme, err := read(board)
		if err != nil {
			return out, err
		}
		status, verified, err := brief.BoardRow(readme, r.num())
		switch {
		case err != nil, now.Gate != "model", brief.Unread(now.Checks) != "", !last, verified != "", status != "todo" && status != "in-progress" && status != "implemented":
			out.state[r.id] = "settled"
		case status == "implemented":
			flipped, err := brief.SetVerified(readme, r.num(), fmt.Sprintf("%s %s @ %.12s", r.ended.UTC().Format(time.DateOnly), c.Verifier.Login, r.sha))
			if err != nil {
				return out, err
			}
			need(board, flipped)
			out.moves = append(out.moves, r.key)
		default:
			out.state[r.id] = "written"
		}
	}
	return out, nil
}

// onBehalf ends every text written as the verifier or the reviewer (docs/on-behalf-of.md).
func (c *Controller) onBehalf() string {
	return "\n\nOn-behalf-of: human:" + c.Cfg.Principal + " mode:unattended\n"
}

func (c *Controller) commitRecords(ctx context.Context, main string, plan recorded) (string, error) {
	return c.Mirror.Commit(ctx, main, plan.files, c.Verifier.Login, fmt.Sprintf("%d+%s@users.noreply.github.com", c.Verifier.ID, c.Verifier.Login),
		fmt.Sprintf("Evidence of the fleet's check runs (%d)%s", len(plan.needs), c.onBehalf()), plan.at)
}

// needBatch makes a batch's commit again after a restart. The git lock must be held.
func (c *Controller) needBatch(ctx context.Context, w want) error {
	if c.Mirror.Has(ctx, w.SHA) {
		return nil
	}
	if !c.Mirror.Has(ctx, w.Parent) {
		return fmt.Errorf("%w: its base %s is no longer part of main", errRebuild, w.Parent)
	}
	runs, err := c.runs(ctx, `r.id=ANY($1)`, w.Records)
	if err != nil {
		return err
	}
	plan, err := c.compose(ctx, w.Parent, runs)
	if err != nil {
		return err
	}
	got, err := c.commitRecords(ctx, w.Parent, plan)
	if err == nil && got != w.SHA {
		err = fmt.Errorf("%w: it came out as %s, not %s", errRebuild, got, w.SHA)
	}
	return err
}

const evidenceMessage = "Merge the evidence of the fleet's check runs"

// needMerge makes the commit that lands a batch again.
func (c *Controller) needMerge(ctx context.Context, w want) error {
	var raw []byte
	var batch want
	if err := c.DB.QueryRow(ctx, `SELECT payload FROM effects WHERE key=$1`, "evidence:"+w.Head).Scan(&raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &batch); err != nil {
		return err
	}
	if err := c.needBatch(ctx, batch); err != nil {
		return err
	}
	got, err := c.Mirror.Merge(ctx, w.Parent, w.Head, evidenceMessage, time.Unix(w.At, 0))
	if errors.Is(err, gitx.ErrConflict) || err == nil && got != w.SHA {
		err = fmt.Errorf("%w: it came out as %s, not %s", errRebuild, got, w.SHA)
	}
	return err
}

// record brings the repository's own account up to date with the database.
func (c *Controller) record(ctx context.Context) error {
	if c.Verifier == nil {
		return nil // the board says what is owed
	}
	runs, err := c.runs(ctx, `r.state<>$1`, "settled")
	if err != nil || len(runs) == 0 {
		return err
	}
	main, err := c.Main(ctx)
	if err != nil {
		return err
	}
	key := main
	for _, r := range runs {
		key += fmt.Sprint(" ", r.id)
	}
	if c.known.key != key {
		c.git.Lock()
		plan, err := c.compose(ctx, main, runs)
		c.git.Unlock()
		if err != nil {
			return err
		}
		for id, state := range plan.state {
			if slices.Contains(plan.needs, id) {
				continue
			}
			if _, err := c.DB.Exec(ctx, `UPDATE records SET state=$2, note=$3 WHERE id=$1`, id, state, plan.note[id]); err != nil {
				return err
			}
		}
		c.known = plan
	}
	plan := c.known
	if len(plan.needs) == 0 {
		return nil
	}

	var raw []byte
	var state string
	var age float64
	var open, wait bool
	err = c.DB.QueryRow(ctx, `SELECT payload, state, extract(epoch FROM now()-created_at)::float8, EXISTS (SELECT 1 FROM effects WHERE lane='evidence' AND state='wanted'),
		EXISTS (SELECT 1 FROM jobs WHERE state='landing' OR state='ready' AND NOT built AND (gate='model' OR approved_sha=head_sha))
		  AND NOT EXISTS (SELECT 1 FROM records WHERE id=ANY($2) AND at<now()-$1::float8*interval '1 second')
		FROM effects WHERE kind='evidence_push' ORDER BY created_at DESC, id DESC LIMIT 1`, evidencePatience.Seconds(), plan.needs).Scan(&raw, &state, &age, &open, &wait)
	first := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !first {
		return err
	}
	if open {
		return nil // one step at a time
	}
	var batch want
	if !first {
		if err := json.Unmarshal(raw, &batch); err != nil {
			return err
		}
		if state == "done" && slices.Equal(batch.Records, plan.needs) && slices.Equal(batch.Moves, plan.moves) {
			if c.known.batch != batch.SHA {
				c.git.Lock()
				merge, err := c.mergeBatch(ctx, main, batch)
				c.git.Unlock()
				if errors.Is(err, gitx.ErrConflict) || errors.Is(err, errRebuild) {
					merge = want{}
				} else if err != nil {
					return err
				}
				c.known.batch, c.known.merge = batch.SHA, merge
			}
			if c.known.merge.SHA != "" {
				return c.offer(ctx, batch.Branch, c.known.merge, wait)
			}
		}
	}
	if !first && age < c.Cfg.EvidenceEvery.Seconds() {
		return nil // let a few more runs gather
	}
	c.git.Lock()
	sha, err := c.commitRecords(ctx, main, plan)
	c.git.Unlock()
	if err != nil {
		return err
	}
	next := want{SHA: sha, Parent: main, Records: plan.needs, Moves: plan.moves, Branch: "fleet/evidence-" + sha[:12]}
	if !first { // go on with the same pull request while it is open
		n, err := c.Verifier.Forge.FindPR(ctx, c.Cfg.Repo, batch.Branch)
		if err != nil {
			return err
		}
		if n != 0 {
			still, err := c.Verifier.Forge.IsOpen(ctx, c.Cfg.Repo, n)
			if err != nil {
				return err
			}
			if still {
				next.Branch = batch.Branch
			}
		}
	}
	_, err = c.DB.Exec(ctx, `INSERT INTO effects (key,kind,payload) VALUES ($1,'evidence_push',$2)
		ON CONFLICT (key) DO UPDATE SET state='wanted', payload=$2, not_before=now(), created_at=now(), done_at=NULL`, "evidence:"+sha, next)
	return err
}

// mergeBatch gives the commit that would land a pushed batch on main. A batch that main holds already is a conflict: nothing fits any more.
func (c *Controller) mergeBatch(ctx context.Context, main string, batch want) (want, error) {
	if err := c.needBatch(ctx, batch); err != nil {
		return want{}, err
	}
	if ok, err := c.Mirror.Contains(ctx, main, batch.SHA); err != nil || ok {
		return want{}, errors.Join(err, gitx.ErrConflict)
	}
	at := time.Now().Unix()
	sha, err := c.Mirror.Merge(ctx, main, batch.SHA, evidenceMessage, time.Unix(at, 0))
	return want{SHA: sha, Parent: main, Head: batch.SHA, At: at}, err
}

// offer opens the pull request of a pushed batch and, if the owner lets the fleet merge, lands it.
func (c *Controller) offer(ctx context.Context, branch string, merge want, wait bool) error {
	// One that the forge refused is tried again, but not at once.
	retry := fmt.Sprintf(`ON CONFLICT (key) DO UPDATE SET state='wanted', done_at=NULL, not_before=now()+%f*interval '1 second' WHERE effects.state='dropped'`, c.Cfg.EvidenceEvery.Seconds())
	return c.DB.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO effects (key,kind,payload) VALUES ($1,'evidence_pr',$2) `+retry, "evidence-pr:"+branch, want{Branch: branch})
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		var land bool
		if err := tx.QueryRow(ctx, `SELECT NOT stopped AND merge_mode='auto' AND NOT $2 AND EXISTS (SELECT 1 FROM effects WHERE key=$1 AND state='done') FROM control FOR SHARE`,
			"evidence-pr:"+branch, wait).Scan(&land); err != nil || !land {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO effects (key,kind,payload) VALUES ($1,'evidence_land',$2) `+retry, "evidence-land:"+merge.SHA, merge)
		return err
	})
}
