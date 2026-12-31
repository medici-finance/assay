package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

func trainRig(t *testing.T) (*rig, *Controller) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	set(t, c, "auto", 10, 100000)
	return r, c
}

// train takes one step of the train on main as it is now.
func (r *rig) train(t *testing.T, c *Controller) {
	t.Helper()
	c.mainAt = time.Time{}
	ok(t, c.train(context.Background()))
}

func (r *rig) verdict(t *testing.T, key, v string) {
	t.Helper()
	r.sql(t, `UPDATE candidates SET verdict=$2 WHERE verdict<>'stale' AND job_id=(SELECT id FROM jobs WHERE key=$1)`, key, v)
}

const jobStates = `SELECT string_agg(key||' '||state||' '||tries||' '||bounces,', ' ORDER BY key) FROM jobs`

// Candidates stand on each other in the order in which jobs became ready. Only the first is judged and landed; the others wait for it.
func TestTrainJudgesOnlyTheFirst(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	for _, k := range []string{"a", "b", "c", "d"} {
		r.ready(t, c, k, main, k, "x")
	}
	r.sql(t, `UPDATE jobs SET ready_at=(SELECT ready_at FROM jobs WHERE key='b')+interval '1 microsecond' WHERE key='a'`)
	c.Cfg.TrainDepth = 3
	r.train(t, c)
	r.expect(t, "the line", "b on main, a on b, c on a", `SELECT $1::text`, r.line(t))
	r.train(t, c)
	if n := r.count(t, `SELECT count(*) FROM candidates`); n != 3 {
		t.Errorf("%d candidates: the line was made again for nothing", n)
	}
	r.verdict(t, "a", "pass")
	r.verdict(t, "c", "fail")
	r.train(t, c)
	r.expect(t, "with the first one open", "a ready 0 0, b ready 0 0, c ready 0 0, d ready 0 0", jobStates)
	r.verdict(t, "b", "pass")
	r.train(t, c)
	r.expect(t, "the first passed", "a ready 0 0, b landing 0 0, c ready 0 0, d ready 0 0", jobStates)
	r.act(t, c)
	if got := r.head(t); got != r.text(t, `SELECT sha FROM candidates WHERE id=1`) {
		t.Errorf("main is %s, not the commit that was checked", got)
	}
	r.train(t, c) // a passed on b, which is main now
	r.act(t, c)
	r.train(t, c)
	r.expect(t, "a landed, c failed on main", "a done 0 0, b done 0 0, c queued 1 0, d ready 0 0", jobStates)
	if n := r.count(t, `SELECT count(*) FROM candidates WHERE verdict<>'stale' AND job_id=(SELECT id FROM jobs WHERE key='c')`); n != 0 {
		t.Error("a rejected job kept its candidate")
	}
}

// Who may be in the train: reviewed work of a job for a model with automatic merging, else exactly the approved commit.
func TestWhoIsInTheTrain(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	for _, k := range []string{"approved", "built", "human", "model", "other", "outdated", "person"} {
		r.ready(t, c, k, main, k, "x")
	}
	r.sql(t, `UPDATE jobs SET gate='human' WHERE key IN ('human','person')`)
	r.sql(t, `UPDATE jobs SET approved_sha=head_sha WHERE key IN ('approved','person')`)
	r.sql(t, `UPDATE jobs SET approved_sha='before', gate='human' WHERE key='outdated'`)
	r.sql(t, `UPDATE jobs SET built=true WHERE key='built'`)
	r.sql(t, `UPDATE jobs SET state='reviewing' WHERE key='other'`)
	const in = `SELECT coalesce(string_agg(DISTINCT j.key,','),'') FROM candidates k JOIN jobs j ON j.id=k.job_id`
	set(t, c, "approve", 10, 100000)
	r.train(t, c)
	r.expect(t, "merge_mode=approve", "approved,person", in)
	set(t, c, "auto", 10, 100000)
	r.train(t, c)
	r.expect(t, "merge_mode=auto", "approved,model,person", in)
}

// A candidate counts for one main and one head. When either changes, the old one is dropped with its check, and a new one is made.
func TestCandidateIsForOneMainAndOneHead(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.ready(t, c, "a", main, "a", "x")
	sha := func() string { return r.text(t, `SELECT sha FROM candidates WHERE verdict<>'stale'`) }
	r.train(t, c)
	first := sha()
	id := r.attempt(t, "a", "check", first)
	r.verdict(t, "a", "pass")
	r.push(t, "main moves", "", map[string]string{"other": "x"})
	r.train(t, c)
	if sha() == first {
		t.Error("the candidate for the old main was kept")
	}
	r.expect(t, "the check of the old one", "stopped", `SELECT outcome FROM attempts WHERE id=$1`, id)
	r.expect(t, "not landed on a check of another commit", "a ready 0 0", jobStates)
	second := sha()
	r.verdict(t, "a", "pass")
	r.sql(t, `UPDATE jobs SET head_sha=$1`, r.change(t, c, main, map[string]string{"a": "y"}))
	r.train(t, c)
	if sha() == second {
		t.Error("the candidate for the old head was kept")
	}
	r.expect(t, "nor on one of another head", "a ready 0 0", jobStates)
}

// A change that no longer merges is redone without using up a try, but only when main itself is in the way; after ten times the
// owner is asked.
func TestConflictIsNoWrongResult(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.ready(t, c, "a", main, "shared", "a\n")
	r.ready(t, c, "b", main, "shared", "b\n")
	r.train(t, c)
	r.expect(t, "in each other's way", "a ready 0 0, b ready 0 0", jobStates)
	r.push(t, "main moves", "", map[string]string{"shared": "c\n", "other": "c\n", "1": "", "2": "", "3": "", "4": ""})
	r.sql(t, `UPDATE jobs SET bounces=9 WHERE key='b'`)
	r.train(t, c)
	r.expect(t, "main is in the way", "a queued 0 1, b held 0 10", jobStates)
	r.expect(t, "what the worker is told", "the change no longer merges with main; redo it on the current main. Paths involved:\n1\n2\n3\n4\nother\nshared", `SELECT feedback FROM jobs WHERE key='a'`)
	// A long list is cut.
	many, want := map[string]string{"shared": "d\n"}, "1\n2\n3\n4\nother"
	for i := range 45 {
		p := fmt.Sprintf("p/%02d", i)
		many[p] = "x"
		if i < 35 {
			want += "\n" + p
		}
	}
	r.push(t, "main moves far", "", many)
	r.sql(t, `UPDATE jobs SET state='ready' WHERE key='a'`)
	r.train(t, c)
	r.expect(t, "of a long list", want, `SELECT split_part(feedback,E'involved:\n',2) FROM jobs WHERE key='a'`)
}

// A merge follows a rename on main and would change a file that no reviewer saw in this job. The change is redone instead.
func TestMergeMayNotTouchUnseenPaths(t *testing.T) {
	r, c := trainRig(t)
	long := strings.Repeat("line\n", 30)
	r.push(t, "a long file", "", map[string]string{"old.txt": "top\n" + long})
	r.ready(t, c, "a", r.head(t), "old.txt", "changed\n"+long)
	r.push(t, "moved", "", map[string]string{"new.txt": "top\n" + long})
	d := r.dir + "/seed"
	git(t, d, "rm", "-q", "old.txt")
	git(t, d, "commit", "-qm", "renamed")
	git(t, d, "reset", "-q", "--soft", "HEAD~2")
	git(t, d, "commit", "-qm", "rename")
	git(t, d, "push", "-qf", r.forge.dir, "main")
	r.train(t, c)
	r.expect(t, "the job", "a queued 0 1", jobStates)
}

// Everything that allows a landing is read again when it is wanted: the controller may have been asleep since it looked.
func TestLandingIsAskedForAgain(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	head := r.ready(t, c, "a", r.head(t), "a", "x")
	r.train(t, c)
	r.verdict(t, "a", "pass")
	tj := trainJob{id: 1, head: head}
	ok(t, r.db.QueryRow(ctx, `SELECT sha, parent_sha FROM candidates`).Scan(&tj.cand, &tj.candParent))
	for _, tc := range [][3]string{
		{"stopped", `UPDATE control SET stopped=true`, `UPDATE control SET stopped=false`},
		{"merge_mode=approve", `UPDATE control SET merge_mode='approve'`, `UPDATE control SET merge_mode='auto'`},
		{"for a person", `UPDATE jobs SET gate='human'`, `UPDATE jobs SET gate='model'`},
		{"approved another commit", `UPDATE jobs SET gate='human', approved_sha='before'`, `UPDATE jobs SET gate='model', approved_sha=''`},
		{"held", `UPDATE jobs SET state='held'`, `UPDATE jobs SET state='ready'`},
		{"new head", `UPDATE jobs SET head_sha='next'`, `UPDATE jobs SET head_sha='` + head + `'`},
		{"not checked", `UPDATE candidates SET verdict=''`, `UPDATE candidates SET verdict='pass'`},
		{"failed", `UPDATE candidates SET verdict='fail'`, `UPDATE candidates SET verdict='pass'`},
		{"replaced", `UPDATE candidates SET verdict='stale'`, `UPDATE candidates SET verdict='pass'`},
	} {
		r.sql(t, tc[1])
		if err := c.wantLand(ctx, tj); err == nil || r.count(t, `SELECT count(*) FROM effects`) != 0 {
			t.Errorf("%s: the landing was wanted", tc[0])
			r.sql(t, `DELETE FROM effects`)
			r.sql(t, `UPDATE jobs SET state='ready'`)
		}
		r.sql(t, tc[2])
	}
	ok(t, c.wantLand(ctx, tj))

	// And once more right before the write.
	e := r.wanted(t, 1, "land")
	for _, tc := range [][3]string{
		{"merge_mode=approve", `UPDATE control SET merge_mode='approve'`, `UPDATE control SET merge_mode='auto'`},
		{"for a person", `UPDATE jobs SET gate='human'`, `UPDATE jobs SET gate='model'`},
		{"approved another commit", `UPDATE jobs SET gate='human', approved_sha='before'`, `UPDATE jobs SET approved_sha=head_sha`},
	} {
		r.sql(t, tc[1])
		if err := c.admit(ctx, e); !errors.Is(err, errNoLeave) {
			t.Errorf("%s: %v", tc[0], err)
		}
		r.sql(t, tc[2])
	}
	r.sql(t, `UPDATE control SET merge_mode='approve'`)
	ok(t, c.admit(ctx, e)) // the approved commit lands in any mode
}

// Main moved between the check and the landing. The commit does not land, not even when the look came before the move.
func TestLandingOnMovedMain(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.ready(t, c, "a", r.head(t), "a", "x")
	r.train(t, c)
	r.verdict(t, "a", "pass")
	r.train(t, c)
	e := r.wanted(t, 1, "land")
	if found, _, err := c.look(ctx, &e); found || err != nil {
		t.Fatal(found, err)
	}
	r.push(t, "main moves", "", map[string]string{"other": "x"})
	main := r.head(t)
	if _, err := c.write(ctx, e); !errors.Is(err, forge.ErrMoved) || r.head(t) != main {
		t.Errorf("written over a main that moved: %v", err)
	}
	if found, _, err := c.look(ctx, &e); found || !errors.Is(err, forge.ErrMoved) {
		t.Errorf("the look did not see that main moved: %v", err)
	}
	r.act(t, c)
	r.expect(t, "back in the train", "a ready 0 0", jobStates)
	r.expect(t, "its candidate and landing", "stale dropped", `SELECT k.verdict||' '||e.state FROM candidates k, effects e`)
}

// A job that is over is not changed by an answer that comes late.
func TestLateAnswersChangeNothing(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0", "s/1", "s/2")
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='first' WHERE key='s/0'`)
	r.sql(t, `UPDATE jobs SET state='cancelled' WHERE key='s/1'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'push:'||id, id, 'push', '{"sha":"x"}' FROM jobs`)
	ok(t, c.finishLanding(ctx, 1, "second"))
	refused := fmt.Errorf("%w: protected", forge.ErrRefused)
	for job := range int64(3) {
		e := r.wanted(t, job+1, "push")
		ok(t, c.moved(ctx, e, forge.ErrMoved))
		r.sql(t, `UPDATE effects SET state='wanted' WHERE id=$1`, e.id)
		ok(t, c.redo(ctx, e, errRebuild))
		r.sql(t, `UPDATE effects SET state='wanted' WHERE id=$1`, e.id)
		ok(t, c.refused(ctx, e, refused))
	}
	r.expect(t, "jobs", "s/0 done first, s/1 cancelled , s/2 held ", `SELECT string_agg(key||' '||state||' '||landed_sha,', ' ORDER BY key) FROM jobs`)
	r.expect(t, "the reason", "the forge refused the push: refused by forge: protected", `SELECT reason FROM jobs WHERE key='s/2'`)
}

// The owner approves only what is ready, may cancel all but a landing, releases only what is held or failed, and sends back only what is ready or held.
func TestWhatTheOwnerMayDoWhen(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "s/0")
	for state, want := range map[string]string{"queued": "cancel", "building": "cancel", "publishing": "cancel", "reviewing": "cancel", "ready": "approve cancel sendback", "landing": "", "done": "", "cancelled": "", "held": "cancel release sendback", "failed": "cancel release"} {
		var can []string
		for _, act := range []string{"approve", "cancel", "release", "sendback"} {
			r.sql(t, `UPDATE jobs SET state=$1, head_sha='h', landed_sha='x', approved_sha=''`, state)
			err := map[string]func() error{"approve": func() error { return c.Approve(ctx, "o", 1, "h") }, "cancel": func() error { return c.Cancel(ctx, "o", 1) }, "release": func() error { return c.Release(ctx, "o", 1) }, "sendback": func() error { return c.SendBack(ctx, "o", 1, "h", "no") }}[act]()
			if err == nil {
				can = append(can, act)
			} else if !errors.Is(err, ErrNo) {
				t.Errorf("%s %s: %v", act, state, err)
			}
		}
		if got := strings.Join(can, " "); got != want {
			t.Errorf("%s: may %q, want %q", state, got, want)
		}
	}
	r.sql(t, `UPDATE jobs SET state='ready', head_sha=''`)
	if err := c.Approve(ctx, "o", 1, ""); !errors.Is(err, ErrNo) {
		t.Errorf("approved nothing at all: %v", err)
	}
	r.sql(t, `UPDATE jobs SET state='reviewing'`)
	id := r.attempt(t, "s/0", "review", "h")
	ok(t, c.Cancel(ctx, "o", 1))
	r.expect(t, "the worker of a cancelled job", "stopped", `SELECT outcome FROM attempts WHERE id=$1`, id)
	r.expect(t, "its writes", "0", `SELECT count(*)::text FROM effects WHERE state='wanted'`)
}

// A check's verdict goes to the candidate it was made on, once, and only to one that still stands.
func TestVerdictIsForTheCandidateThatWasChecked(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h'`)
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES (1,'c1','p','h','stale'), (1,'c2','p','h',''), (2,'c2','p','h','')`)
	send := func(subject, about string) error {
		raw, _ := json.Marshal(api.Result{Outcome: "ok", Subject: about, Rows: []api.RowResult{{ID: "1", Command: "look", Pass: true}}})
		return c.Accept(ctx, r.attempt(t, "a", "check", subject), raw)
	}
	if err := send("c2", "c1"); !errors.Is(err, ErrBad) {
		t.Errorf("a check of another commit was taken: %v", err)
	}
	r.sql(t, `UPDATE attempts SET live=false, outcome='lost'`)
	ok(t, send("c1", "c1"))
	r.expect(t, "after the check of a replaced one", "1 c1 stale, 1 c2 , 2 c2 ", `SELECT string_agg(job_id||' '||sha||' '||verdict,', ' ORDER BY id) FROM candidates`)
	ok(t, send("c2", "c2"))
	r.expect(t, "after its own", "1 c1 stale, 1 c2 pass, 2 c2 ", `SELECT string_agg(job_id||' '||sha||' '||verdict,', ' ORDER BY id) FROM candidates`)
}

// A build's commit must be one commit on the base it was given, be the one it names, and change something.
func TestBuildResultMustFitItsBase(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	old := r.head(t)
	_, err := c.Main(ctx)
	ok(t, err)
	r.push(t, "main moves", "", map[string]string{"other": "x"})
	base := r.head(t)
	c.mainAt = time.Time{}
	_, err = c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1`, base)
	id := r.attempt(t, "a", "build", base)
	send := func(from, head, named string) error {
		git(t, r.dir+"/seed", "branch", "-f", "result", head)
		git(t, r.dir+"/seed", "bundle", "create", "-q", "../saved", "^"+from, "result")
		b, err := os.ReadFile(filepath.Join(r.dir, "saved"))
		ok(t, err)
		raw, _ := json.Marshal(api.Result{Outcome: "ok", Head: named, Bundle: b})
		return c.Accept(ctx, id, raw)
	}
	one := r.change(t, c, base, map[string]string{"a": "x"})
	two := r.change(t, c, one, map[string]string{"b": "x"})
	stale := r.change(t, c, old, map[string]string{"a": "x"})
	d := r.dir + "/seed"
	empty := git(t, d, "commit-tree", base+"^{tree}", "-p", base, "-m", "nothing")
	for what, err := range map[string]error{"two commits": send(base, two, two), "another base": send(old, stale, stale), "another name": send(base, one, two), "nothing": send(base, empty, empty)} {
		if !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", what, err)
		}
	}
	r.expect(t, "the job", "a building 0 0", jobStates)
	ok(t, send(base, one, one))
	r.expect(t, "a good one", "a publishing 0 0", jobStates)
}

// Restored to before its landing, the job is recognised on main by its own name; a job that shares nothing but the commit is not.
func TestOnlyALandingIsALanding(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main := r.head(t)
	head := r.ready(t, c, "a", main, "a", "x")
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES (1,$1,$1,$1,'stale')`, main) // its checks ran on main itself, before the repair
	r.train(t, c)
	r.expect(t, "a job checked on main once", "a ready 0 0", jobStates)
	r.sql(t, `DELETE FROM candidates`)
	r.sql(t, `UPDATE jobs SET state='held'`)
	if _, err := c.newCandidate(ctx, trainJob{id: 1, uid: r.text(t, `SELECT uid FROM jobs`), key: "a", title: "a", head: head}, main); err == nil {
		t.Error("a candidate was made for a job that is held")
	}
}

// When main was rewritten, what landed on the old one has not landed.
func TestRewrittenMainForgetsLandings(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.train(t, c)
	c.scanned, c.landed = r.change(t, c, main, map[string]string{"gone": "x"}), map[string]string{"uid": "x"}
	ok(t, c.readLanded(context.Background(), main))
	if len(c.landed) != 0 || c.scanned != main {
		t.Errorf("still landed: %v, read up to %s", c.landed, c.scanned)
	}
}

// A link can point at the answer that a check compares with, and a submodule at anything, so a person looks at them.
func TestLinksWaitForAPerson(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a")
	head, bundle := r.work(t, main, func(d string) {
		ok(t, os.WriteFile(filepath.Join(d, "plain"), []byte("x"), 0o644))
		ok(t, os.Symlink("plain", filepath.Join(d, "link")))
		git(t, d, "init", "-q", "module")
		git(t, filepath.Join(d, "module"), "commit", "-q", "--allow-empty", "-m", "elsewhere")
	})
	hold, _, err := c.takeBundle(ctx, 1, r.attempt(t, "a", "build", main), main, "", "x", &api.Result{Head: head, Bundle: bundle})
	if err != nil || hold != "the change makes links, not files: link, module" {
		t.Errorf("%q %v", hold, err)
	}
}

// A file that a change removes counts like one that it edits, also when it comes back under a harmless name: it is held if it is
// protected or not named, and the old one is there again when the checks run without the change.
func TestRemovedFilesAreSeen(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	c.Cfg.Protected, c.Cfg.Scope = brief.CheckPaths, brief.Undeclared
	long := strings.Repeat("line\n", 30)
	r.push(t, "before", "", map[string]string{"a_test.go": long, ".github/ci.yml": long})
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET brief=$1`, "---\nfiles: [a.go]\n---\n")
	id := r.attempt(t, "a", "build", main)
	const unnamed, protected = "the change touches files that its brief does not name: ", "the change touches .github/ci.yml (continuous integration)"
	for _, tc := range []struct {
		git  []string
		want string
	}{
		{[]string{"rm", "-q", ".github/ci.yml"}, protected + "; " + unnamed + ".github/ci.yml"},
		{[]string{"mv", ".github/ci.yml", "b.md"}, protected + "; " + unnamed + ".github/ci.yml"},
		{[]string{"mv", "a_test.go", "b.md"}, unnamed + "a_test.go"},
		{[]string{"rm", "-q", "a_test.go"}, unnamed + "a_test.go"},
	} {
		head, bundle := r.work(t, main, func(d string) { git(t, d, tc.git...) })
		hold, _, err := c.takeBundle(ctx, 1, id, main, "", r.text(t, `SELECT brief FROM jobs`), &api.Result{Head: head, Bundle: bundle})
		if err != nil || hold != tc.want {
			t.Errorf("%v: %q %v", tc.git, hold, err)
		}
		r.sql(t, `UPDATE jobs SET state='ready', base_sha=$1, head_sha=$2`, main, head)
	}
	r.train(t, c)
	r.sql(t, `UPDATE attempts SET live=false, outcome='ok'`)
	s, err := c.SpecFor(ctx, r.attempt(t, "a", "check", r.text(t, `SELECT sha FROM candidates`)))
	if err != nil || s.Old == nil || !slices.Equal(s.Old.Restore, []string{"a_test.go"}) || len(s.Old.Drop) != 0 {
		t.Errorf("the run without the change: %+v %v", s.Old, err)
	}
}

// A candidate is known by its commit. A restarted controller makes the very same one again, and those below it, however old they are.
func TestCandidateIsMadeAgainAsItWas(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.ready(t, c, "now", main, "now", "x")
	r.train(t, c)
	at := git(t, string(c.Mirror), "show", "-s", "--format=%ct", r.text(t, `SELECT sha FROM candidates`))
	r.expect(t, "its date in the database", "true", `SELECT (created_at=to_timestamp($1::bigint))::text FROM candidates`, at)

	tip := main
	for i, key := range []string{"a", "b"} { // b stands on a
		r.queue(t, c, key)
		head, bundle := r.work(t, main, func(d string) { ok(t, os.WriteFile(filepath.Join(d, key), []byte("x"), 0o644)) })
		git(t, filepath.Join(r.dir, "seed"), "push", "-q", string(c.Mirror), head+":refs/fleet/test/"+head)
		made := time.Now().Add(time.Duration(i-5) * time.Hour).Truncate(time.Second)
		sha, err := c.Mirror.Merge(ctx, tip, head, landMessage(r.text(t, `SELECT uid FROM jobs WHERE key=$1`, key), key, key), made)
		ok(t, err)
		r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) SELECT id, 'head', $2, $3 FROM jobs WHERE key=$1`, key, head, bundle)
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,created_at) SELECT id, $2, $3, $4, $5 FROM jobs WHERE key=$1`, key, sha, tip, head, made)
		tip = sha
	}
	fresh := r.still(t)
	_, err = fresh.Main(ctx)
	ok(t, err)
	if fresh.Mirror.Has(ctx, tip) {
		t.Fatal("it is there already: the test proves nothing")
	}
	if err := fresh.needCandidate(ctx, tip); err != nil || !fresh.Mirror.Has(ctx, tip) {
		t.Error("not made again:", err)
	}
}
