package control

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// After a restart commits are made again from the database. What can never be made again is told apart from what may work the next time: the
// first starts the job's work anew, which would be wrong for the second.
func TestWhatCannotBeMadeAgain(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a", "b", "c", "d", "e")
	file := func(name string) func(string) {
		return func(d string) { ok(t, os.WriteFile(filepath.Join(d, name), []byte("x"), 0o644)) }
	}
	aside, _ := r.work(t, main, file("aside")) // never on main, and not in the mirror
	onAside, lacks := r.work(t, aside, file("on-aside"))
	good, bundle := r.work(t, main, file("good"))
	other, unknown := strings.Repeat("a", 40), strings.Repeat("b", 40)
	r.sql(t, `UPDATE jobs SET base_sha=CASE WHEN key='b' THEN $1 ELSE $2 END`, aside, main)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (2,'head',$1,$2), (3,'head',$1,$2), (4,'head',$3,$4), (5,'head',$5,$4), (1,'checkpoint',$5,$4)`, onAside, lacks, other, bundle, good)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,$1,$2,$1)`, strings.Repeat("c", 40), main)
	ended, end := context.WithCancel(ctx)
	end()
	_, landed := c.landedAs(ended, trainJob{id: 1}, main)
	none := c.needHead(ctx, 1, good)
	if !errors.Is(none, pgx.ErrNoRows) {
		t.Error(none)
	}
	for _, k := range []struct {
		what  string
		err   error
		never bool
		want  string
	}{
		{"a commit that nobody knows", c.needCandidate(ctx, unknown), true, "cannot be rebuilt: nothing is known of " + unknown},
		{"whether it landed, without the database", landed, false, "context canceled"},
		{"no answer of the database", c.needCandidate(ended, unknown), false, "candidate " + unknown + ": context canceled"},
		{"the work is only saved, not finished", none, false, "head of job 1: no rows in result set"},
		{"its base was removed from main", c.needHead(ctx, 2, onAside), true, "cannot be rebuilt: its base " + aside + " is no longer part of the repository"},
		{"the base is there", c.needHead(ctx, 3, onAside), false, "git bundle: exit status 1"},
		{"another commit is in it", c.needHead(ctx, 4, other), false, "saved bundle holds " + good + ", not " + other},
	} {
		if k.err == nil || errors.Is(k.err, errRebuild) != k.never || !strings.HasPrefix(k.err.Error(), k.want) {
			t.Errorf("%s: %v, want %s", k.what, k.err, k.want)
		}
	}
	ok(t, c.needHead(ctx, 5, good))
	if !c.Mirror.Has(ctx, good) {
		t.Error("it is not there")
	}
}

// A job is recorded with the commit that is its own, however much came on top of it since; a database from a backup knows nothing of either.
func TestRecordOfALandingIsItsOwnCommit(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	for _, k := range []string{"a", "b"} {
		r.ready(t, c, k, main, k, "x")
	}
	r.train(t, c)
	r.verdict(t, "a", "pass")
	r.verdict(t, "b", "pass")
	r.train(t, c)
	r.act(t, c)
	own := r.head(t)
	if own == main {
		t.Fatal("a has not landed")
	}
	r.push(t, "more", "", map[string]string{"z": "z\n"})
	r.sql(t, `DELETE FROM candidates`)
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 'a' THEN 'ready' ELSE 'held' END, landed_sha=''`)
	r.train(t, r.still(t)) // a controller that has just begun
	r.expect(t, "a", "done "+own, `SELECT state||' '||landed_sha FROM jobs WHERE key='a'`)
}

// The line goes on after a restart whose disk is empty: what is about to land is made again as the ground for the next.
func TestTheLineGoesOnAfterARestart(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a", "b")
	for i, k := range []string{"a", "b"} {
		head, bundle := r.work(t, main, func(d string) { ok(t, os.WriteFile(filepath.Join(d, k), []byte("x"), 0o644)) })
		r.sql(t, `UPDATE jobs SET state='ready', base_sha=$2, head_sha=$3, ready_at=clock_timestamp() WHERE key=$1`, k, main, head)
		r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES ($1,'head',$2,$3)`, i+1, head, bundle)
	}
	c.Cfg.TrainDepth = 1
	r.train(t, c)
	r.sql(t, `UPDATE jobs SET state='landing' WHERE key='a'`)
	fresh := r.still(t)
	r.train(t, fresh)
	if l := r.line(t); l != "a on main, b on a" {
		t.Error(l)
	}
}

// Rejected work goes back with what each check said, and the mirror's own trouble is called that.
func TestWhatAWorkerReadsAboutItsFailedChecks(t *testing.T) {
	r, c := trainRig(t)
	r.ready(t, c, "a", r.head(t), "a", "x")
	r.train(t, c)
	id := r.attempt(t, "a", "check", "x")
	r.sql(t, `INSERT INTO evidence (attempt_id,job_id,commit_sha,kind,row_id,command,exit_code,pass,output,output_sha) SELECT $1::bigint, job_id, sha, 'check', v.*, '' FROM candidates, (VALUES ('1','make a',2,false,'one'||chr(10)||'two'), ('2','true',0,true,'fine'), ('3','make b',1,false,'three')) v`, id)
	r.verdict(t, "a", "fail")
	r.train(t, c)
	r.expect(t, "feedback", "checks failed on the merge candidate\n\ncheck 1: make a\nexit 2\none\ntwo\n\ncheck 3: make b\nexit 1\nthree\n", `SELECT feedback FROM jobs`)
	c.Forge, c.mainAt = &faulty{Forge: r.forge, calls: "Fetch", err: errors.New("no route")}, time.Time{}
	if _, err := c.Main(context.Background()); err == nil || err.Error() != "fetching main: no route" {
		t.Error(err)
	}
}

func TestNameOfABranch(t *testing.T) {
	for key, want := range map[string]string{"a/01": "a-01", "-Ä B_c/": "b-c", "X": "x"} {
		if got := branchOf("0123456789abcdef", key); got != "fleet/0123456789ab-"+want {
			t.Errorf("%q: %s", key, got)
		}
	}
}

// Main is asked for at most every two seconds, however many workers begin, and never taken from longer ago.
func TestHowOldMainMayBe(t *testing.T) {
	r, c := trainRig(t)
	f := &faulty{Forge: r.forge, calls: "none"}
	c.Forge = f
	for i, age := range []time.Duration{time.Hour, 0, time.Second / 2, 3 * time.Second, 0} {
		c.mainAt = time.Now().Add(-age)
		if _, err := c.Main(context.Background()); err != nil {
			t.Fatal(err)
		}
		if want := []int{1, 1, 1, 2, 2}[i]; f.count["Fetch"] != want {
			t.Errorf("asked %d times by the time main was %s old, want %d", f.count["Fetch"], age, want)
		}
	}
}

// Main tells by these lines which jobs landed, also a controller of a later version.
func TestMessageOfALanding(t *testing.T) {
	if got := landMessage("aa", "s/1", " Add\n a  thing "); got != "Add a thing\n\nBrief: s/1\nFleet-Job: aa\n" {
		t.Errorf("%q", got)
	}
}

// Nothing but a stop ends what is written to the forge.
func TestWritesHaveNoTimeOfTheirOwn(t *testing.T) {
	if end, some := New(Deps{}).go_.Deadline(); some {
		t.Error("they end at", end)
	}
}
