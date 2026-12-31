package control

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/statusgen/fact"
)

type testBrief struct{ status, depends, command, extra, words, gate, risk, title, exit, unmatched string }

// ck is a check that a worker can run and that asks for exit 0.
func ck(id, run string) api.Check {
	return api.Check{ID: id, Class: "ci", Run: run, Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
}

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// streamFiles is a stream as main has it: checks and files in the frontmatter of each brief, and its state in typed records.
func streamFiles(name, status string, briefs map[string]testBrief) map[string]string {
	at := "docs/streams/" + name + "/"
	out := map[string]string{at + "README.md": "---\nstream: " + name + "\nrepo: o/r\nserves: r\nstatus: " + status + "\npriority: P2\nboard: generated\n---\n# S\n"}
	for n, b := range briefs {
		title := b.title
		if i, err := strconv.Atoi(n); title == "" && err == nil {
			title = strconv.Itoa(i)
		}
		want := "expect:\n      - {kind: exit, op: ==, value: \"" + or(b.exit, "0") + "\"}\n"
		if b.unmatched != "" {
			want += "    unmatched: [\"" + b.unmatched + "\"]\n"
		}
		out[at+"brief-"+n+"-x.md"] = "---\nschema: brief-v2\nbrief: " + name + "/" + n + "\ntitle: \"" + title + "\"\nwhy: because\nwave: 1\ndepends: [" + b.depends + "]\nunblocks: []\neffort: S\ngate: " + or(b.gate, "model") +
			"\nrisk: {regulatory: \"" + or(b.risk, "no") + "\", customer: \"no\", irreversible: \"no\", sensitive-data: \"no\"}\nissues: []\nauthored: 2026-08-01\nsources: []\n" + b.extra +
			"files:\n  - f/" + title + ".txt\nchecks:\n  - id: \"1\"\n    class: ci\n    run: \"" + or(b.command, "look") + "\"\n    " + want + "  - id: \"2\"\n    class: ci\n    run: look again\n    expect:\n      - {kind: exit, op: ==, value: \"0\"}\n---\n# T\n\n" + b.words + "\n"
		if b.status != "todo" {
			out[at+"records/"+n+"/import.jsonl"] = `{"v":1,"kind":"state","brief":"` + name + "/" + n + `","at":"2026-09-01T00:00:00Z","by":{},"basis":"imported","state":{"to":"` + b.status + `"}}` + "\n"
		}
	}
	return out
}

// oldStream is the same stream in a repository that is not converted: Verify tables, and a board that is edited by hand. The state that a
// conversion wrote down never changes again, so a test in which main moves a brief on needs this form.
func oldStream(name, status string, briefs map[string]testBrief) map[string]string {
	at := "docs/streams/" + name + "/"
	table := "---\nstream: " + name + "\nstatus: " + status + "\n---\n| # | Brief | Wave | Status | Verified | Reviewed |\n|---|---|---|---|---|---|\n"
	out := map[string]string{}
	for _, n := range slices.Sorted(maps.Keys(briefs)) {
		b := briefs[n]
		table += "| " + n + " | x | 1 | " + b.status + " | — | — |\n"
		out[at+"brief-"+n+"-x.md"] = "---\nschema: brief-v2\nbrief: " + name + "/" + n + "\ntitle: \"" + strings.TrimLeft(n, "0") + "\"\nwave: 1\ndepends: [" + b.depends + "]\nunblocks: []\neffort: S\ngate: " + or(b.gate, "model") +
			"\nrisk: {regulatory: \"no\", customer: \"no\", irreversible: \"no\", sensitive-data: \"no\"}\nissues: []\nauthored: 2026-08-01\nsources: []\n---\n# T\n\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check:ci | `look` | exit " + or(b.exit, "0") + " |\n"
	}
	out[at+"README.md"] = table
	return out
}

// board writes stream s and its briefs to main, in place of those that are there. Brief NN has the title N, so that simWorker writes
// f/N.txt.
func (r *rig) board(t *testing.T, stream string, briefs map[string]testBrief) {
	t.Helper()
	r.stream(t, streamFiles("s", stream, briefs))
}

// stream makes the files those of stream s on main.
func (r *rig) stream(t *testing.T, files map[string]string) {
	t.Helper()
	dir := filepath.Join(r.dir, "board")
	if _, err := os.Stat(dir); err != nil {
		git(t, r.dir, "clone", "-q", r.forge.dir, dir)
	}
	git(t, dir, "pull", "-q", "--rebase", "origin", "main")
	_ = os.RemoveAll(filepath.Join(dir, "docs/streams/s"))
	for p, text := range files {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "board", "--allow-empty")
	git(t, dir, "push", "-q", "origin", "HEAD:main")
}

// read waits until main as it is now has been taken in.
func (r *rig) read(t *testing.T) {
	t.Helper()
	main := git(t, r.forge.dir, "rev-parse", "main")
	eventually(t, "main taken in", func() bool { return r.count(t, `SELECT count(*) FROM control WHERE intake_sha=$1`, main) == 1 })
}

func (r *rig) jobs(t *testing.T) string {
	t.Helper()
	var s string
	if err := r.db.QueryRow(context.Background(), `SELECT coalesce(string_agg(key||' '||state,', ' ORDER BY key),'') FROM jobs`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func on(t *testing.T, c *Controller, v string) {
	t.Helper()
	if err := c.Set(context.Background(), "test", Settings{Intake: &v}); err != nil {
		t.Fatal(err)
	}
}

func TestIntakeSubmitsWhatCanStart(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 0, 100000)
	r.board(t, "active", map[string]testBrief{
		"00": {status: "done"}, "01": {status: "todo", depends: "s/00"}, "02": {status: "todo", depends: "s/01"},
		"04": {status: "implemented"}, "05": {status: "in-progress"}, "06": {status: "todo", extra: "blocked-by: someone\n"},
		"07": {status: "todo"}, "08": {status: "withdrawn"}, "09": {status: "done"},
	})
	r.forge.open = []forge.PR{{Number: 12, Body: "Old work.\n\nBrief: S/07"}}
	time.Sleep(1200 * time.Millisecond)
	if got := r.jobs(t); got != "" {
		t.Errorf("read without being switched on: %s", got)
	}
	bad := "sometimes"
	if err := c.Set(ctx, "test", Settings{Intake: &bad}); err == nil {
		t.Error("accepted a setting that does not exist")
	}
	on(t, c, "on")
	r.read(t)
	if got := r.jobs(t); got != "s/00 done, s/01 queued, s/04 ready" {
		t.Error(got)
	}
	var note string
	if err := r.db.QueryRow(ctx, `SELECT intake_note FROM control`).Scan(&note); err != nil || note != "2 submitted, 0 changed, 0 cancelled. Not submitted: 1 wait for other briefs, 3 need the owner or are held by the old tools (\"fleet briefs import\" says which and why)." {
		t.Error(note, err)
	}
	set(t, c, "auto", 5, 100000)
	// 01 lands here. The board in git still says todo, yet 02 starts. The next pass finds the pull request of 07 closed.
	r.forge.mu.Lock()
	r.forge.open = nil
	r.forge.mu.Unlock()
	eventually(t, "the next ones done", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE key IN ('s/01','s/02','s/07') AND state='done' AND data_class='fake'`) == 3
	})
	// Landed work is checked first. Only a failed check may start its one repair.
	if n := r.count(t, `SELECT count(*) FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE j.key='s/04' AND a.kind<>'check'
		AND NOT EXISTS (SELECT 1 FROM attempts b WHERE b.job_id=a.job_id AND b.kind='check' AND b.outcome='wrong' AND b.id<a.id)`); n != 0 {
		t.Error("built landed work again without a failed check")
	}
}

func TestIntakeFollowsABriefUntilWorkStarts(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	hold := make(chan struct{})
	work := r.pods.work
	r.pods.work = func(ctx context.Context, c *Controller, token string) error {
		id, _ := c.AttemptOf(token)
		for {
			select {
			case <-hold:
				return work(ctx, c, token)
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
				if err := c.seen(ctx, id, true); err != nil {
					return err
				}
			}
		}
	}
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 0, 100000)
	on(t, c, "on")
	todo := func(cmd string) testBrief { return testBrief{status: "todo", command: cmd} }
	r.board(t, "active", map[string]testBrief{"01": todo("a"), "02": todo("a"), "04": todo("a"), "05": todo("a"), "06": todo("a"), "07": todo("a")})
	r.read(t)
	if err := c.Cancel(ctx, "owner", int64(r.count(t, `SELECT id FROM jobs WHERE key='s/07'`))); err != nil {
		t.Fatal(err)
	}
	// 01 is edited, 02 removed, 04 parked, 05 finished elsewhere, 06 landed elsewhere.
	r.board(t, "active", map[string]testBrief{"01": todo("b"), "04": {status: "todo", extra: "blocked-by: x\n"}, "05": {status: "done"}, "06": {status: "implemented"}, "07": todo("b")})
	r.read(t)
	if got := r.jobs(t); got != "s/01 queued, s/02 cancelled, s/04 cancelled, s/05 done, s/06 ready, s/07 cancelled" {
		t.Error(got)
	}
	raw, _ := json.Marshal([]api.Check{ck("1", "b"), ck("2", "look again")})
	frozen := fmt.Sprintf("%x", sha256.Sum256(raw)) // typed expectations and all
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE key='s/01' AND checks->0->>'run'='b' AND checks->0->'expect'='[{"kind":"exit","op":"==","value":"0"}]' AND checks_sha=$1 AND strpos(brief, 'run: "b"')>0`, frozen); n != 1 {
		t.Error("the edited brief was not taken over")
	}
	// Back again: what intake cancelled returns, what the owner cancelled does not.
	r.board(t, "active", map[string]testBrief{"01": todo("b"), "02": todo("a"), "04": todo("c"), "07": todo("b")})
	r.read(t)
	if got := r.jobs(t); got != "s/01 queued, s/02 queued, s/04 queued, s/05 done, s/06 cancelled, s/07 cancelled" {
		t.Error(got)
	}
	set(t, c, "auto", 1, 100000)
	eventually(t, "one builds", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='building'`) == 1 })
	var key, sum string
	if err := r.db.QueryRow(ctx, `SELECT key, checks_sha FROM jobs WHERE state='building'`).Scan(&key, &sum); err != nil {
		t.Fatal(err)
	}
	for range 2 { // noted once, however often main moves
		r.board(t, "paused", map[string]testBrief{"01": todo("z"), "02": todo("z"), "04": todo("z")})
		r.read(t)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE key=$1 AND state='building' AND checks_sha=$2`, key, sum); n != 1 {
		t.Error("the checks of work in progress changed")
	}
	if n := r.count(t, `SELECT count(*) FROM events WHERE kind='brief-changed'`); n != 1 {
		t.Errorf("%d notes, want 1", n)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE state='cancelled'`); n != 4 {
		t.Errorf("%s: a paused stream keeps only what is being built", r.jobs(t))
	}
	close(hold)
	const waits = `SELECT count(*) FROM jobs WHERE key=$1 AND state='ready' AND gate='human' AND reason LIKE 'The brief changed on main%'`
	eventually(t, "waits for the owner, since the brief is another one now", func() bool { return r.count(t, waits, key) == 1 })
	ok(t, c.Approve(ctx, "owner", int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, key)), r.text(t, `SELECT head_sha FROM jobs WHERE key=$1`, key)))
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE key=$1 AND state='done'`, key) == 1 })
}

// What the owner let go on is not held again for the same reason, and what is not a brief on main is left alone.
func TestIntakeRespectsTheOwner(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 0, 100000)
	r.submit(t, c, 1) // no brief_path
	if _, err := c.Submit(ctx, "owner", []NewJob{
		{Key: "s/01", Title: "1", BriefPath: "docs/streams/s/brief-01-x.md", Brief: "x", Gate: "model", DataClass: "fake", Hold: "blocked by x"},
		{Key: "s/02", Title: "2", BriefPath: "docs/streams/s/brief-02-x.md", Brief: "x", Gate: "model", DataClass: "fake", Hold: "blocked by x"},
		{Key: "s/04", Title: "4", BriefPath: "docs/streams/s/brief-04-x.md", Brief: "x", Gate: "model", DataClass: "replay", Hold: "blocked by x"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Release(ctx, "owner", 2); err != nil {
		t.Fatal(err)
	}
	parked := testBrief{status: "todo", extra: "blocked-by: x\n"}
	r.board(t, "active", map[string]testBrief{"01": parked, "02": parked, "04": parked})
	on(t, c, "on")
	r.read(t)
	if got := r.jobs(t); got != "s/0 queued, s/01 queued, s/02 held, s/04 held" {
		t.Error(got)
	}
	r.board(t, "active", map[string]testBrief{"02": {status: "todo"}, "04": {status: "todo"}})
	r.read(t)
	if got := r.jobs(t); got != "s/0 queued, s/01 cancelled, s/02 queued, s/04 held" {
		t.Error(got)
	}
}

// An unreadable main cancels nothing and says so. A stop halts intake.
func TestIntakeFailsSafe(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 0, 100000)
	on(t, c, "on")
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}})
	r.read(t)
	r.board(t, "active\nbad: [", map[string]testBrief{"02": {status: "todo"}})
	eventually(t, "said on the board", func() bool {
		return r.count(t, `SELECT count(*) FROM control WHERE intake_note LIKE 'Could not read the briefs%'`) == 1
	})
	if got := r.jobs(t); got != "s/01 queued" {
		t.Error(got)
	}
	if err := r.db.Stop(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	r.board(t, "active", map[string]testBrief{"02": {status: "todo"}})
	time.Sleep(2500 * time.Millisecond)
	if err := c.takeIn(ctx, git(t, r.forge.dir, "rev-parse", "main"), ""); err == nil {
		t.Log("a pass that was under way changed nothing")
	}
	if got := r.jobs(t); got != "s/01 queued" {
		t.Errorf("during the stop: %s", got)
	}
	if err := r.db.Resume(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	r.read(t)
	if got := r.jobs(t); got != "s/01 cancelled, s/02 queued" {
		t.Error(got)
	}
}

func TestTwoControllersTakeInOnce(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	r.forge.lossy = 0.05
	c, done := r.controller(t)
	defer done()
	c2, done2 := r.controller(t)
	defer done2()
	set(t, c, "auto", 4, 100000)
	on(t, c, "on")
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}, "02": {status: "todo", depends: "s/01"}, "04": {status: "todo"}})
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	var wg sync.WaitGroup
	for ctx.Err() == nil && r.count(t, `SELECT count(*) FROM jobs WHERE state='done' AND NOT claimed`) < 3 {
		c.Tick(ctx, &wg)
		c2.Tick(ctx, &wg)
		sleep(ctx, 50*time.Millisecond)
	}
	wg.Wait()
	if ctx.Err() != nil {
		r.dump(t)
		t.Fatal(r.jobs(t))
	}
	if n := strings.Count(git(t, r.forge.dir, "log", "--first-parent", "--format=%B", "main"), "Fleet-Job:"); n != 3 {
		t.Errorf("%d landings for 3 briefs", n)
	}
	if n := r.count(t, `SELECT count(*) FROM events WHERE kind='brief-updated' OR to_state='cancelled'`); n != 0 {
		t.Errorf("the two undid each other %d times", n)
	}
}
