package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/kube"
)

// What the tests of single rules use: no loop runs, the database is set to the situation in question, and one step is taken.

func (r *rig) sql(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := r.db.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

// text is the one text a query gives.
func (r *rig) text(t *testing.T, q string, args ...any) (s string) {
	t.Helper()
	if err := r.db.QueryRow(context.Background(), q, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (r *rig) expect(t *testing.T, what, want, q string, args ...any) {
	t.Helper()
	if got := r.text(t, q, args...); got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// act runs the forge writes that are due and waits for them.
func (r *rig) act(t *testing.T, c *Controller) {
	t.Helper()
	r.sql(t, `UPDATE effects SET not_before=now() WHERE state='wanted'`)
	var wg sync.WaitGroup
	ok(t, c.startEffects(context.Background(), &wg))
	wg.Wait()
}

// wanted is the effect of a job as startEffects reads it.
func (r *rig) wanted(t *testing.T, job int64, kind string) effect {
	t.Helper()
	e := effect{job: job, kind: kind}
	var raw []byte
	ok(t, r.db.QueryRow(context.Background(), `SELECT e.id, e.lane, e.payload, j.uid, j.key FROM effects e JOIN jobs j ON j.id=e.job_id WHERE e.job_id=$1 AND e.kind=$2 AND e.state='wanted'`, job, kind).
		Scan(&e.id, &e.lane, &raw, &e.uid, &e.key))
	ok(t, json.Unmarshal(raw, &e.want))
	return e
}

func (r *rig) tx(t *testing.T, f func(ctx context.Context, tx pgx.Tx) error) error {
	t.Helper()
	return r.db.Tx(context.Background(), func(tx pgx.Tx) error { return f(context.Background(), tx) })
}

// idle workers start and say nothing.
func (r *rig) idle() {
	r.pods.work = func(ctx context.Context, _ *Controller, _ string) error { <-ctx.Done(); return ctx.Err() }
}

// queue submits one job per argument: "key" or "key<dep,dep".
func (r *rig) queue(t *testing.T, c *Controller, specs ...string) {
	t.Helper()
	var jobs []NewJob
	for _, s := range specs {
		key, deps, _ := strings.Cut(s, "<")
		j := NewJob{Key: key, Title: key, Brief: "x", Gate: "model", DataClass: "fake", Checks: []api.Check{ck("1", "look")}}
		if deps != "" {
			j.Depends = strings.Split(deps, ",")
		}
		jobs = append(jobs, j)
	}
	_, err := c.Submit(context.Background(), "test", jobs)
	ok(t, err)
}

// attempt gives a job a live attempt whose pod is up, and returns its number.
func (r *rig) attempt(t *testing.T, key, kind, subject string) int64 {
	t.Helper()
	id := r.count(t, `INSERT INTO attempts (job_id,kind,n,subject,pod,running_at)
		SELECT id, $2, (SELECT coalesce(max(n),0)+1 FROM attempts WHERE job_id=jobs.id), $3, 'pod-'||key||(SELECT count(*) FROM attempts WHERE job_id=jobs.id), now() FROM jobs WHERE key=$1 RETURNING id`, key, kind, subject)
	pod := r.text(t, `SELECT pod FROM attempts WHERE id=$1`, id)
	r.pods.mu.Lock()
	defer r.pods.mu.Unlock()
	r.pods.pods[pod] = &simPod{Pod: kube.Pod{Name: pod, Phase: "Running", Created: time.Now(), Ready: true}, kill: func() {}}
	return int64(id)
}

// message is the message of a build's commit, for the job with this key or for the first one.
func (r *rig) message(t *testing.T, key []string) string {
	t.Helper()
	return r.text(t, `SELECT coalesce((SELECT title||E'\n\nFleet-Job: '||key FROM jobs WHERE key=$1 OR $1='' ORDER BY id LIMIT 1),'work')`, strings.Join(key, ""))
}

// change commits files on a commit of main, as a build would, and puts the commit into the controller's mirror.
func (r *rig) change(t *testing.T, c *Controller, base string, files map[string]string, job ...string) string {
	t.Helper()
	d := filepath.Join(r.dir, "seed")
	git(t, d, "checkout", "-q", "--detach", base)
	for p, text := range files {
		p = filepath.Join(d, p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		ok(t, os.WriteFile(p, []byte(text), 0o644))
	}
	git(t, d, "add", "-A")
	git(t, d, "-c", "user.name=Assay fleet", "-c", "user.email=fleet@localhost", "commit", "-qm", r.message(t, job))
	head := git(t, d, "rev-parse", "HEAD")
	git(t, d, "push", "-q", "--force", string(c.Mirror), head+":refs/fleet/test/"+head)
	git(t, d, "checkout", "-q", "main")
	return head
}

// work makes one commit on base with whatever do leaves in the checkout, and the bundle in which a build would send it.
func (r *rig) work(t *testing.T, base string, do func(dir string), job ...string) (head string, bundle []byte) {
	t.Helper()
	d, file := filepath.Join(r.dir, "seed"), filepath.Join(r.dir, "work")
	git(t, d, "checkout", "-q", "--detach", base)
	do(d)
	git(t, d, "add", "-A")
	git(t, d, "-c", "user.name=Assay fleet", "-c", "user.email=fleet@localhost", "commit", "-qm", r.message(t, job))
	head = git(t, d, "rev-parse", "HEAD")
	git(t, d, "update-ref", "refs/heads/result", head)
	git(t, d, "bundle", "create", "-q", file, "refs/heads/result", "^"+base)
	bundle, err := os.ReadFile(file)
	ok(t, err)
	git(t, d, "checkout", "-q", "main")
	return head, bundle
}

// ready submits a job and gives it reviewed work: one commit on base that writes text to file. Jobs become ready in the order of the calls.
func (r *rig) ready(t *testing.T, c *Controller, key, base, file, text string) (head string) {
	t.Helper()
	r.queue(t, c, key)
	head = r.change(t, c, base, map[string]string{file: text})
	r.sql(t, `UPDATE jobs SET state='ready', base_sha=$2, head_sha=$3, ready_at=clock_timestamp() WHERE key=$1`, key, base, head)
	return head
}

// line shows the jobs' current candidates, oldest first: key, what it stands on, verdict.
func (r *rig) line(t *testing.T) string {
	t.Helper()
	return r.text(t, `SELECT coalesce(string_agg(j.key||' on '||coalesce((SELECT p.key FROM candidates q JOIN jobs p ON p.id=q.job_id WHERE q.sha=k.parent_sha AND q.sha<>q.head_sha),'main')||rtrim(' '||k.verdict),', ' ORDER BY k.id),'')
		FROM candidates k JOIN jobs j ON j.id=k.job_id WHERE k.verdict<>'stale'`)
}

func (r *rig) head(t *testing.T) string { return git(t, r.forge.dir, "rev-parse", "main") }
