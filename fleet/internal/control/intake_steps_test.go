package control

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// takes reads the briefs once, as a tick does with intake on, and returns the queue.
func (r *rig) takes(t *testing.T, c *Controller) string {
	t.Helper()
	c.mainAt = time.Time{}
	r.sql(t, `UPDATE control SET intake_try=NULL`)
	ok(t, c.intake(context.Background()))
	return r.jobs(t)
}

func intakeRig(t *testing.T) (*rig, *Controller) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	c.Cfg.IntakeGap = time.Minute
	set(t, c, "auto", 5, 1000)
	on(t, c, "on")
	return r, c
}

const seenMain = `SELECT intake_sha FROM control`

// When the briefs are read: switched on, not stopped, not again at once, when main has moved or ten minutes are over.
func TestWhenIntakeReads(t *testing.T) {
	r, c := intakeRig(t)
	ctx := context.Background()
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}})
	for _, s := range []string{`intake='off'`, `intake='on', stopped=true`, `stopped=false, intake_try=now()-interval '50 seconds'`} {
		r.sql(t, `UPDATE control SET `+s)
		c.mainAt = time.Time{}
		ok(t, c.intake(ctx))
		r.expect(t, s, "", seenMain)
	}
	r.sql(t, `UPDATE control SET intake_try=now()-interval '70 seconds'`)
	ok(t, c.intake(ctx))
	r.expect(t, "a minute later", r.head(t), seenMain)
	looks := func(age string) bool {
		f := &faulty{Forge: r.forge}
		c.Forge = f
		r.sql(t, `UPDATE control SET intake_try=NULL, intake_at=now()-$1::interval`, age)
		ok(t, c.intake(ctx))
		return f.count["OpenPRs"] == 1
	}
	if looks("9 minutes") || !looks("11 minutes") {
		t.Error("main as it was is read again after ten minutes, and not before")
	}
}

// What a pass does is decided by the control row as it is when the pass is written, not when it was begun.
func TestIntakeIsAskedForAgain(t *testing.T) {
	r, c := intakeRig(t)
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}})
	main, err := c.Main(context.Background())
	ok(t, err)
	for _, s := range [][2]string{{`stopped=true`, `stopped=false`}, {`intake='off'`, `intake='on'`}, {`intake_sha='other'`, `intake_sha=''`}} {
		r.sql(t, `UPDATE control SET `+s[0])
		ok(t, c.takeIn(context.Background(), main, ""))
		if got := r.jobs(t); got != "" {
			t.Fatalf("%s: %s", s[0], got)
		}
		r.sql(t, `UPDATE control SET `+s[1])
	}
	ok(t, c.takeIn(context.Background(), main, ""))
	if got := r.jobs(t); got != "s/01 queued" {
		t.Error(got)
	}
}

// Main may move while a pass begins. The commit that is read is the newest one, and that one is noted.
type movingForge struct {
	forge.Forge
	move func()
}

func (f *movingForge) Fetch(ctx context.Context, dir, repo string) (string, error) {
	sha, err := f.Forge.Fetch(ctx, dir, repo)
	if f.move != nil {
		f.move()
		f.move = nil
	}
	return sha, err
}

func TestIntakeReadsTheNewestMain(t *testing.T) {
	r, c := intakeRig(t)
	c.Forge = &movingForge{r.forge, func() { r.board(t, "active", map[string]testBrief{"01": {status: "todo"}}) }}
	if got := r.takes(t, c); got != "s/01 queued" || r.text(t, seenMain) != r.head(t) {
		t.Errorf("%s at %s", got, r.text(t, seenMain))
	}
}

// Trouble is told on the board, changes nothing, and is tried again.
func TestTroubleOfIntakeIsTold(t *testing.T) {
	r, c := intakeRig(t)
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}})
	c.Forge = &faulty{Forge: r.forge, calls: "OpenPRs", err: errLost}
	c.mainAt = time.Time{}
	if err := c.intake(context.Background()); err == nil || r.jobs(t) != "" {
		t.Errorf("the open pull requests are unknown, and it went on: %v %s", err, r.jobs(t))
	}
	r.expect(t, "the note", "Could not read the briefs, trying again: connection reset", `SELECT intake_note FROM control`)
	r.expect(t, "main", "", seenMain)
}

// What is done here, or landed by the fleet as main itself says, is done, whatever the board in git says. Withdrawn stays withdrawn.
func TestWhatIntakeTakesForDone(t *testing.T) {
	r, c := intakeRig(t)
	r.queue(t, c, "s/01", "s/02", "s/03")
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='x', done_at=CASE key WHEN 's/01' THEN now() END, brief_path='x'`) // 02 was done elsewhere, and is open again
	r.sql(t, `DELETE FROM jobs WHERE key='s/03'`)                                                                         // the database was restored to before it
	b := map[string]testBrief{}
	for n, dep := range map[string]string{"01": "", "02": "", "03": "", "04": "s/01", "05": "s/02", "06": "s/03", "07": "", "08": "s/07"} {
		b[n] = testBrief{status: "todo", depends: dep}
	}
	b["09"], b["10"], b["11"] = testBrief{status: "withdrawn"}, testBrief{status: "withdrawn"}, testBrief{status: "todo", depends: "s/10"} // 10 landed and was withdrawn after that
	r.board(t, "active", b)
	r.push(t, "before the fleet, by hand\n\nBrief: s/03", "", map[string]string{"before": "x"})
	r.push(t, "three\n\nBrief: s/03\nFleet-Job: "+strings.Repeat("a", 32), "", map[string]string{"three": "x"})
	r.push(t, "after it, by hand\n\nBrief: s/03", "", map[string]string{"after": "x"})
	r.push(t, "ten\n\nBrief: s/10\nFleet-Job: "+strings.Repeat("b", 32), "", map[string]string{"ten": "x"})
	r.push(t, "seven, by hand\n\nBrief: s/07", "", map[string]string{"seven": "x"})
	r.sql(t, `INSERT INTO jobs (repo,key,title,brief_path,brief,checks,checks_sha,gate,depends,data_class,state,landed_sha,done_at,ready_at) VALUES ('o/r','s/09','9','x','x','[]','x','model','{}','fake','done','x',now(),now())`)
	if got := r.takes(t, c); got != "s/01 done, s/02 done, s/03 done, s/04 queued, s/06 queued, s/09 done" { // what somebody else landed is no landing of the fleet: 07 is held, neither done nor built again
		t.Error(got)
	}
	r.expect(t, "the note", "2 submitted, 0 changed, 0 cancelled. Not submitted: 2 wait for other briefs, 2 need the owner or are held by the old tools.", `SELECT intake_note FROM control`)
	r.expect(t, "recorded, not built", "true", `SELECT (landed_sha<>'')::text FROM jobs WHERE key='s/03'`)
}

// An open pull request of somebody else keeps a brief back, unless its work is on main already.
func TestOpenPullRequestHoldsItsBrief(t *testing.T) {
	r, c := intakeRig(t)
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}, "02": {status: "todo"}, "04": {status: "implemented"}, "05": {status: "verified"}, "06": {status: "todo", depends: "s/05"}})
	r.forge.open = []forge.PR{{Number: 5, Body: "Brief: S/01"}, {Number: 6, Body: "Brief: s/04"}, {Number: 7, Body: "Brief: s/05"}}
	if got := r.takes(t, c); got != "s/02 queued, s/04 ready, s/05 done, s/06 queued" {
		t.Error(got)
	}
	r.sql(t, `UPDATE control SET intake_at=NULL`)
	if got := r.takes(t, c); got != "s/02 queued, s/04 ready, s/05 done, s/06 queued" { // known ones are not taken in twice
		t.Error(got)
	}
	r.expect(t, "the note", "0 submitted, 0 changed, 0 cancelled. Not submitted: 0 wait for other briefs, 1 need the owner or are held by the old tools.", `SELECT intake_note FROM control`)
}

// Until a worker has had it, a job follows every part of its brief, and starts anew with it: no approval and no candidate stays.
func TestJobFollowsItsBrief(t *testing.T) {
	r, c := intakeRig(t)
	at := map[string]testBrief{"00": {status: "verified"}, "01": {status: "todo"}}
	r.stream(t, oldStream("s", "active", at))
	r.takes(t, c)
	row := func(what, want string) {
		t.Helper()
		r.expect(t, what, want, `SELECT state||' '||gate||' '||array_to_string(depends,',')||' '||built||' '||'exit '||(checks->0->'expect'->0->>'value')||' '||head_sha||approved_sha||(SELECT count(*) FROM candidates WHERE verdict<>'stale') FROM jobs WHERE key='s/01'`)
	}
	row("first", "queued model  false exit 0 0")
	for _, s := range []struct {
		what string
		b    testBrief
		want string
	}{
		{"gate", testBrief{status: "todo", gate: "human"}, "queued human  false exit 0 0"},
		{"dependencies", testBrief{status: "todo", depends: "s/00"}, "queued model s/00 false exit 0 0"},
		{"checks", testBrief{status: "todo", exit: "1"}, "queued model  false exit 1 0"},
		{"built elsewhere", testBrief{status: "implemented"}, "ready model  true exit 0 0"},
	} {
		at["01"] = s.b
		r.sql(t, `UPDATE jobs SET head_sha='h', approved_sha='h' WHERE key='s/01'`)
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) SELECT id, $1, 'p', 'h', 'pass' FROM jobs WHERE key='s/01'`, s.what)
		r.stream(t, oldStream("s", "active", at))
		r.takes(t, c)
		row(s.what, s.want)
	}
	// The brief is the word, also where the database came to hold something else.
	at["01"] = testBrief{status: "todo", gate: "human"}
	r.stream(t, oldStream("s", "active", at))
	r.takes(t, c)
	for _, wrong := range []string{"gate='model'", "depends='{s/00}'", "built=true", "checks_sha='x', checks='[]'"} {
		r.sql(t, `UPDATE jobs SET `+wrong+` WHERE key='s/01'`)
		r.push(t, wrong, "", map[string]string{"n": wrong})
		r.takes(t, c)
		row(wrong, "queued human  false exit 0 0")
	}
	at["01"] = testBrief{status: "implemented"}
	r.stream(t, oldStream("s", "active", at))
	r.takes(t, c)
	// Only the title changed.
	b := `UPDATE jobs SET title='old', gate='model' WHERE key='s/01'`
	r.sql(t, b)
	r.takes(t, c)
	at["04"] = testBrief{status: "todo"}
	r.stream(t, oldStream("s", "active", at))
	r.takes(t, c)
	r.expect(t, "the title", "1", `SELECT title FROM jobs WHERE key='s/01'`)
	at["01"] = testBrief{status: "verified"}
	r.stream(t, oldStream("s", "active", at))
	r.takes(t, c)
	r.expect(t, "finished elsewhere", "done "+r.head(t), `SELECT state||' '||landed_sha FROM jobs WHERE key='s/01'`)
}

// Withdrawn, or held on main: a job nobody has worked on is cancelled with all it wanted. What the owner released or cancelled, and what
// the controller holds, stays.
func TestBriefThatMayNotStartAnyMore(t *testing.T) {
	r, c := intakeRig(t)
	at := map[string]testBrief{}
	for _, n := range []string{"01", "02", "03", "04", "05", "06"} {
		at[n] = testBrief{status: "todo"}
	}
	r.board(t, "active", at)
	r.takes(t, c)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT 'push:'||id, id, 'push', '{}' FROM jobs WHERE key='s/01'`)
	ok(t, c.Cancel(context.Background(), "owner", int64(r.count(t, `SELECT id FROM jobs WHERE key='s/03'`))))
	ok(t, r.db.Stop(context.Background(), "t"))
	ok(t, r.db.Resume(context.Background(), "t"))
	hold := func(key string) {
		id := int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, key))
		r.sql(t, `UPDATE jobs SET state='held', reason='lost' WHERE id=$1`, id)
		r.sql(t, `INSERT INTO events (job_id,kind,actor,from_state,to_state) VALUES ($1,'state','controller','queued','held')`, id)
	}
	hold("s/04")
	hold("s/05")
	ok(t, c.Release(context.Background(), "owner", int64(r.count(t, `SELECT id FROM jobs WHERE key='s/05'`))))
	delete(at, "01")
	parked := testBrief{status: "todo", extra: "blocked-by: x\n"}
	at["02"], at["05"] = parked, parked
	at["04"] = testBrief{status: "todo", command: "b"}
	r.board(t, "active", at)
	if got := r.takes(t, c); got != "s/01 cancelled, s/02 cancelled, s/03 cancelled, s/04 held, s/05 queued, s/06 queued" {
		t.Error(got)
	}
	r.expect(t, "its writes", "dropped cancelled", `SELECT state||' '||error FROM effects WHERE kind='push'`)
	at["02"] = testBrief{status: "todo"}
	r.board(t, "active", at)
	if got := r.takes(t, c); got != "s/01 cancelled, s/02 queued, s/03 cancelled, s/04 held, s/05 queued, s/06 queued" {
		t.Error(got)
	}
}

// A job of another class, or one that came without a brief file, is not the intake's.
func TestIntakeLeavesOtherJobsAlone(t *testing.T) {
	r, c := intakeRig(t)
	r.queue(t, c, "s/01", "s/02", "s/03")
	r.sql(t, `UPDATE jobs SET brief_path='x', data_class='replay' WHERE key='s/02'; UPDATE jobs SET brief_path='x' WHERE key='s/03'`)
	r.board(t, "active", map[string]testBrief{})
	if got := r.takes(t, c); got != "s/01 queued, s/02 queued, s/03 cancelled" {
		t.Error(got)
	}
}

// Work that has started keeps the text and the checks it began with. That the brief changed is noted once for each text.
func TestStartedWorkKeepsItsBrief(t *testing.T) {
	r, c := intakeRig(t)
	at := map[string]testBrief{"01": {status: "todo"}}
	r.board(t, "active", at)
	r.takes(t, c)
	r.attempt(t, "s/01", "build", "x")
	before := r.text(t, `SELECT checks_sha||brief FROM jobs`)
	for i, b := range []testBrief{{status: "todo"}, {status: "todo", command: "b"}, {status: "todo", command: "b"}, {status: "todo", words: "more"}} {
		at["01"] = b
		r.board(t, "active", at)
		r.takes(t, c)
		if got, want := r.count(t, `SELECT count(*) FROM events WHERE kind='brief-changed'`), []int{0, 1, 1, 2}[i]; got != want {
			t.Errorf("after change %d: %d notes, want %d", i, got, want)
		}
	}
	r.board(t, "active", map[string]testBrief{})
	if got := r.takes(t, c); got != "s/01 queued" || r.text(t, `SELECT checks_sha||brief FROM jobs`) != before {
		t.Errorf("%s: %s", got, r.text(t, `SELECT brief FROM jobs`))
	}
}

// A brief that becomes unreadable is held alone: its job is cancelled while it waits and comes back when the brief is repaired. It is never
// taken for withdrawn or finished, a release by the owner does not make it start without a text, and the others go on.
func TestUnreadableBriefStopsOnlyItself(t *testing.T) {
	r, c := intakeRig(t)
	todo := testBrief{status: "todo"}
	at := map[string]testBrief{"01": todo, "02": {status: "todo", depends: "s/01"}, "04": todo, "05": todo, "06": todo, "07": todo}
	r.board(t, "active", at)
	r.takes(t, c)
	id := func(key string) int64 { return int64(r.count(t, `SELECT id FROM jobs WHERE key=$1`, key)) }
	hold := func(key, by string) {
		r.sql(t, `UPDATE jobs SET state='held', reason='lost' WHERE id=$1`, id(key))
		r.sql(t, `INSERT INTO events (job_id,kind,actor,from_state,to_state) VALUES ($1,'state',$2,'queued','held')`, id(key), by)
	}
	hold("s/04", "controller")
	hold("s/05", "controller")
	hold("s/06", "intake")
	ok(t, c.Release(context.Background(), "owner", id("s/05")))
	r.attempt(t, "s/07", "build", "x")
	was := r.text(t, `SELECT string_agg(brief||checks_sha,'' ORDER BY id) FROM jobs`)
	bad := streamFiles("s", "active", at)
	for _, n := range []string{"01", "04", "05", "06", "07"} {
		p := "docs/streams/s/brief-" + n + "-x.md"
		bad[p] = strings.Replace(bad[p], "wave: 1", "wave: [1", 1)
	}
	good := streamFiles("s", "active", map[string]testBrief{"08": todo})
	for p, text := range good {
		bad[p] = text
	}
	r.stream(t, bad)
	for range 2 { // the second time nothing is new
		if got := r.takes(t, c); got != "s/01 cancelled, s/04 held, s/05 cancelled, s/06 held, s/07 queued, s/08 queued" {
			t.Error(got)
		}
		r.sql(t, `UPDATE control SET intake_at=NULL`)
	}
	if got := r.text(t, `SELECT string_agg(brief||checks_sha,'' ORDER BY id) FROM jobs WHERE key<>'s/08'`); got != was {
		t.Error("the text that was read last is gone")
	}
	r.expect(t, "why it is held", "docs/streams/s/brief-06-x.md cannot be read: yaml: line 4: did not find expected ',' or ']'", `SELECT reason FROM jobs WHERE key='s/06'`)
	r.expect(t, "what the controller holds", "lost", `SELECT reason FROM jobs WHERE key='s/04'`)
	r.expect(t, "started work", "1", `SELECT count(*)::text FROM events WHERE kind='brief-changed' AND detail LIKE 'The brief cannot be read on main%brief-07-x.md%'`)
	if note := r.text(t, `SELECT intake_note FROM control`); !strings.Contains(note, " 5 cannot be read, and only these are held for it: s/01: docs/streams/s/brief-01-x.md cannot be read: yaml") {
		t.Error(note)
	}
	r.stream(t, streamFiles("s", "active", at))
	if got := r.takes(t, c); got != "s/01 queued, s/04 held, s/05 queued, s/06 queued, s/07 queued, s/08 cancelled" {
		t.Error(got)
	}
}

// The fleet landed the brief that others wait for, and now its file cannot be read. It may be withdrawn, so they wait until it can.
func TestNothingStartsAfterAnUnreadableBrief(t *testing.T) {
	r, c := intakeRig(t)
	at := map[string]testBrief{"01": {status: "todo"}, "02": {status: "todo", depends: "s/01"}}
	r.board(t, "active", at)
	r.queue(t, c, "s/01")
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='x', done_at=now(), brief_path='x'`)
	files := streamFiles("s", "active", at)
	for _, want := range []string{"s/01 done, s/02 queued", "s/01 done, s/02 cancelled", "s/01 done, s/02 queued"} {
		p := "docs/streams/s/brief-01-x.md"
		if strings.Contains(want, "cancelled") {
			files[p] = "---\nbrief: ["
		} else {
			files[p] = streamFiles("s", "active", at)[p]
		}
		r.stream(t, files)
		if got := r.takes(t, c); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}
