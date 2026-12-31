package control

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/brief"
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
	r.expect(t, "tried", "true", `SELECT (intake_try IS NULL)::text FROM control`)
	for _, s := range []string{`intake='off'`, `intake='on', stopped=true`, `stopped=false, intake_try=now()-interval '50 seconds'`} {
		r.sql(t, `UPDATE control SET `+s)
		c.mainAt = time.Time{}
		ok(t, c.intake(ctx))
		r.expect(t, s, "", seenMain)
	}
	r.sql(t, `UPDATE control SET intake_try=now()-interval '70 seconds'`)
	ok(t, c.intake(ctx))
	r.expect(t, "a minute later", r.head(t), seenMain)
	r.expect(t, "when", "true", `SELECT (intake_at>now()-interval '1 minute')::text FROM control`)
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

func TestShortListInTheNote(t *testing.T) {
	five := []string{"a", "b", "c", "d", "e"}
	if a, b := few(five, "; "), few(append(five, "f", "g"), "; "); a != "a; b; c; d; e" || b != "a; b; c; d; e; and 2 more" {
		t.Error(a, b)
	}
	if a, b := (&Controller{}).dataClass(), (&Controller{Cfg: Config{DataClass: "fake"}}).dataClass(); a != "real" || b != "fake" {
		t.Error(a, b)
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
	r.expect(t, "the note", "2 submitted, 0 changed, 0 cancelled. Not submitted: 2 wait for other briefs, 2 need the owner or are held by the old tools (\"fleet briefs import\" says which and why).", `SELECT intake_note FROM control`)
	r.expect(t, "recorded, not built", "true", `SELECT (landed_sha<>'')::text FROM jobs WHERE key='s/03'`)
}

// What was finished elsewhere is recorded once, for the jobs that wait for it, and is not counted as work. What only waits, or is held, is
// not submitted by the way.
func TestWhatIsRecordedForOthers(t *testing.T) {
	r, c := intakeRig(t)
	at := map[string]testBrief{"01": {status: "verified"}, "02": {status: "verified"}, "03": {status: "todo", depends: "s/01"}, "04": {status: "todo", depends: "s/01"}, "05": {status: "todo"}, "06": {status: "todo"}, "08": {status: "verified"}}
	r.stream(t, oldStream("s", "active", at))
	note := func(want string) {
		t.Helper()
		if got := r.text(t, `SELECT intake_note FROM control`); !strings.HasPrefix(got, want) {
			t.Errorf("%s, want %s", got, want)
		}
	}
	if got := r.takes(t, c); got != "s/01 done, s/03 queued, s/04 queued, s/05 queued, s/06 queued" { // 02 and 08 are nobody's business
		t.Error(got)
	}
	note("4 submitted, 0 changed, 0 cancelled. Not submitted: 0 wait for other briefs, 0 need")
	id := r.count(t, `SELECT id FROM jobs WHERE key='s/06'`)
	r.sql(t, `UPDATE jobs SET state='held', reason='lost' WHERE id=$1`, id)
	r.sql(t, `INSERT INTO events (job_id,kind,actor,from_state,to_state) VALUES ($1,'state','controller','queued','held')`, id)
	at["05"] = testBrief{status: "todo", depends: "s/02"} // a job that is there comes to need it
	at["06"] = testBrief{status: "todo", depends: "s/07"} // and this one something that waits itself
	at["07"] = testBrief{status: "todo", depends: "s/03"}
	at["04"] = testBrief{status: "verified"} // finished elsewhere, though a pull request still names it
	r.forge.open = []forge.PR{{Number: 5, Body: "Brief: s/04"}}
	r.stream(t, oldStream("s", "active", at))
	if got := r.takes(t, c); got != "s/01 done, s/02 done, s/03 queued, s/04 done, s/05 queued, s/06 held" {
		t.Error(got)
	}
	note("0 submitted, 3 changed, 0 cancelled. Not submitted: 1 wait for other briefs, 0 need")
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
	r.expect(t, "the note", "0 submitted, 0 changed, 0 cancelled. Not submitted: 0 wait for other briefs, 1 need the owner or are held by the old tools (\"fleet briefs import\" says which and why).", `SELECT intake_note FROM control`)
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
	r.expect(t, "what is noted", "The brief changed on main", `SELECT left(detail,25) FROM events WHERE kind='brief-changed' ORDER BY id DESC LIMIT 1`)
	r.sql(t, `UPDATE jobs SET state='cancelled'`) // then nobody needs to know
	r.board(t, "active", map[string]testBrief{"01": {status: "todo", words: "other"}})
	r.takes(t, c)
	r.expect(t, "a cancelled job", "2", `SELECT count(*)::text FROM events WHERE kind='brief-changed'`)
	r.sql(t, `UPDATE jobs SET state='queued'`)
	defer func() {
		r.expect(t, "what is noted", "The brief was removed or withdrawn on main", `SELECT left(detail,42) FROM events WHERE kind='brief-changed' ORDER BY id DESC LIMIT 1`)
	}()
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
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		bad["docs/streams/s/brief-"+n+".md"] = "x"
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
	for key, want := range map[string]string{"s/04": "docs/streams/s/brief-04-x.md cannot be read", "s/06": "docs/streams/s/brief-06-x.md cannot be read"} {
		if err := c.Release(context.Background(), "owner", id(key)); !errors.Is(err, ErrNo) || !strings.Contains(err.Error(), want) {
			t.Errorf("the owner released %s, which has no text to build from: %v", key, err)
		}
	}
	r.sql(t, `UPDATE jobs SET state='held' WHERE key='s/07'`)
	ok(t, c.Release(context.Background(), "owner", id("s/07"))) // work that has started has its text
	r.sql(t, `UPDATE jobs SET state='queued', reason='' WHERE key='s/07'`)
	r.expect(t, "why it is held", "docs/streams/s/brief-06-x.md cannot be read: yaml: line 4: did not find expected ',' or ']'", `SELECT reason FROM jobs WHERE key='s/06'`)
	r.expect(t, "what the controller holds", "lost", `SELECT reason FROM jobs WHERE key='s/04'`)
	r.expect(t, "started work", "1", `SELECT count(*)::text FROM events WHERE kind='brief-changed' AND detail LIKE 'The brief cannot be read on main%brief-07-x.md%'`)
	if note := r.text(t, `SELECT intake_note FROM control`); !strings.Contains(note, " 5 cannot be read, and only these are held for it: s/01: docs/streams/s/brief-01-x.md cannot be read: yaml") {
		t.Error(note)
	}
	if note := r.text(t, `SELECT intake_note FROM control`); !strings.Contains(note, " Left out, because by name or place they are no briefs: docs/streams/s/brief-a.md, ") || !strings.HasSuffix(note, "brief-e.md, and 1 more.") {
		t.Error(note)
	}
	r.stream(t, streamFiles("s", "active", at))
	if got := r.takes(t, c); got != "s/01 queued, s/04 held, s/05 queued, s/06 queued, s/07 queued, s/08 cancelled" {
		t.Error(got)
	}
	ok(t, c.Release(context.Background(), "owner", id("s/04"))) // the file is repaired
	r.expect(t, "released", "queued", `SELECT state FROM jobs WHERE key='s/04'`)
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

// What becomes of a job that no worker has had, by its state, who gave it that state, and what its brief says now. Each row is undone.
func TestFollow(t *testing.T) {
	r, c := intakeRig(t)
	ctx := context.Background()
	r.board(t, "active", map[string]testBrief{"01": {status: "todo"}, "02": {status: "todo"}})
	if got := r.takes(t, c); got != "s/01 queued, s/02 queued" {
		t.Fatal(got)
	}
	main := r.text(t, seenMain)
	board, err := brief.Read(ctx, string(c.Mirror), main, c.Cfg.Repo, nil)
	ok(t, err)
	now := board.Jobs()[0]
	hold := func(why string) func(b *brief.Job) { return func(b *brief.Job) { b.Hold = why } }
	unread := func(b *brief.Job) { b.Hold, b.Unread, b.Brief = "torn", true, "s/01" }
	other := func(b *brief.Job) { b.Brief = "new text" }
	held := func(why string) func(b *brief.Job) { return func(b *brief.Job) { b.Hold, b.Brief = why, "new text" } }
	const text = "its text"
	for what, x := range map[string]struct {
		state, by, reason string
		now               func(b *brief.Job) // nil: the brief is gone
		// what is said to be done, and the job afterwards
		did, is, why, text string
	}{
		"nothing new":                           {"queued", "intake", "", hold(""), "", "queued", "", text},
		"another text":                          {"queued", "intake", "", other, "changed", "queued", "", "new text"},
		"it may not start now":                  {"queued", "intake", "", hold("wait"), "cancelled", "cancelled", "its brief may not start now: wait", text},
		"it is gone":                            {"queued", "intake", "", nil, "cancelled", "cancelled", "its brief is withdrawn or no longer on main", text},
		"it was held and is gone":               {"held", "intake", "wait", nil, "cancelled", "cancelled", "its brief is withdrawn or no longer on main", text},
		"finished elsewhere":                    {"queued", "intake", "", func(b *brief.Job) { b.Done = main }, "changed", "done", "finished outside the fleet", text},
		"landed, and its checks are owed":       {"queued", "controller", "", func(b *brief.Job) { b.Built = true }, "changed", "ready", "", text},
		"nothing to run":                        {"queued", "intake", "", func(b *brief.Job) { b.Checks = nil }, "changed", "queued", "", text},
		"held for the same":                     {"held", "intake", "wait", hold("wait"), "", "held", "wait", text},
		"held for something else":               {"held", "intake", "wait", hold("ask"), "changed", "held", "ask", text},
		"held for the same, another text":       {"held", "intake", "wait", held("wait"), "changed", "held", "wait", "new text"},
		"the hold is over":                      {"held", "intake", "wait", hold(""), "changed", "queued", "", text},
		"the fleet holds it, and now the brief": {"held", "controller", "broken", hold("ask"), "", "held", "broken", text},
		"with another text":                     {"held", "controller", "broken", held("ask"), "changed", "held", "broken", "new text"},
		"the fleet holds it, the brief not":     {"held", "controller", "broken", hold(""), "", "held", "broken", text},
		"the same with another text":            {"held", "controller", "broken", other, "changed", "held", "broken", "new text"},
		"held by the fleet, finished elsewhere": {"held", "controller", "broken", func(b *brief.Job) { b.Done = main }, "changed", "done", "finished outside the fleet", text},
		"it cannot be read":                     {"queued", "intake", "", unread, "cancelled", "cancelled", "its brief may not start now: torn", text},
		"held, and it cannot be read":           {"held", "intake", "wait", unread, "changed", "held", "torn", text},
		"held for that already":                 {"held", "intake", "torn", unread, "", "held", "torn", text},
		"the fleet holds it, and it cannot":     {"held", "controller", "broken", unread, "", "held", "broken", text},
		"cancelled for a hold that stays":       {"cancelled", "intake", "x", hold("wait"), "", "cancelled", "x", text},
		"cancelled for a hold that is over":     {"cancelled", "intake", "x", hold(""), "changed", "queued", "", text},
		"the owner cancelled it":                {"cancelled", "owner", "x", other, "", "cancelled", "x", text},
	} {
		undo := errors.New("undo")
		err := c.DB.Tx(ctx, func(tx pgx.Tx) error {
			for _, q := range []string{
				`UPDATE jobs SET ready_at='2026-01-01', updated_at='2026-01-01', brief=CASE key WHEN 's/01' THEN 'its text' ELSE brief END`,
				`INSERT INTO effects (key,job_id,kind,payload,state,done_at) SELECT k||id, id, 'claim', '{}', CASE k WHEN 'a' THEN 'wanted' ELSE 'done' END, NULL FROM jobs, (VALUES ('a'),('b')) v(k)`,
			} {
				if _, err := tx.Exec(ctx, q); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE jobs SET state=$1, reason=$2 WHERE key='s/01'`, x.state, x.reason); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO events (job_id,kind,actor,from_state,to_state) SELECT id,'state',$1,'queued',$2 FROM jobs WHERE key='s/01'`, x.by, x.state); err != nil {
				return err
			}
			l, err := c.knownJobs(ctx, tx)
			if err != nil {
				return err
			}
			b := now
			b.Brief = text
			if x.now == nil {
				b = brief.Job{}
			} else {
				x.now(&b)
			}
			did, err := c.follow(ctx, tx, l[0], b, x.now != nil, main)
			if err != nil {
				return err
			}
			var is, why, has, rest, writes string
			var fresh bool
			if err := tx.QueryRow(ctx, `SELECT a.state, a.reason, a.brief, a.ready_at=now() AND a.updated_at=now(), b.state||b.reason||b.brief_seen,
				(SELECT string_agg(left(key,1)||' '||e.state||CASE WHEN done_at IS NULL THEN '' ELSE ' at' END, ', ' ORDER BY e.key) FROM effects e WHERE e.job_id=a.id)
				FROM jobs a, jobs b WHERE a.key='s/01' AND b.key='s/02'`).Scan(&is, &why, &has, &fresh, &rest, &writes); err != nil {
				return err
			}
			if did != x.did || is != x.is || why != x.why || has != x.text || rest != "queued" {
				t.Errorf("%s: %q, %s, %q, %q; the other job: %s", what, did, is, why, has, rest)
			}
			if has != text && !fresh {
				t.Errorf("%s: it keeps the time of its old text", what)
			}
			if want := map[bool]string{true: "a dropped at, b done", false: "a wanted, b done"}[did == "cancelled"]; writes != want {
				t.Errorf("%s: writes %s", what, writes)
			}
			return undo
		})
		if !errors.Is(err, undo) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// With automatic merging, work whose brief has changed since it started waits for a person, who sees why.
func TestAChangedBriefDoesNotLandByItself(t *testing.T) {
	r, c := intakeRig(t)
	r.sql(t, `UPDATE control SET merge_mode='auto'`)
	at := map[string]testBrief{"01": {status: "todo"}, "02": {status: "todo"}, "03": {status: "todo"}}
	r.board(t, "active", at)
	r.takes(t, c)
	for _, k := range []string{"s/01", "s/02", "s/03"} {
		r.attempt(t, k, "build", "x")
	}
	r.sql(t, `UPDATE jobs SET gate='model', state='ready', reason='Its note.', head_sha='h'`)
	r.sql(t, `UPDATE jobs SET state='done', landed_sha='x' WHERE key='s/03'`)
	at["02"], at["03"] = testBrief{status: "todo", words: "more"}, testBrief{status: "todo", words: "more"}
	r.board(t, "active", at)
	r.takes(t, c)
	r.expect(t, "the jobs", "s/01 model Its note., s/02 human Its note. The brief changed on main, s/03 model Its note.",
		`SELECT string_agg(key||' '||gate||' '||left(reason,35),', ' ORDER BY key) FROM jobs`)
}

// An approval is for the brief as it was then. A change on main ends it, each one anew, also after the brief was as before for a while.
func TestAnApprovalEndsWithAChangeOfTheBrief(t *testing.T) {
	r, c := intakeRig(t)
	same, other := testBrief{status: "todo"}, testBrief{status: "todo", words: "more"}
	r.board(t, "active", map[string]testBrief{"01": same, "02": same, "03": same})
	r.takes(t, c)
	for _, k := range []string{"s/01", "s/02", "s/03"} {
		r.attempt(t, k, "build", "x")
	}
	r.sql(t, `UPDATE jobs SET state=CASE key WHEN 's/03' THEN 'done' ELSE 'ready' END, landed_sha=CASE key WHEN 's/03' THEN 'x' ELSE '' END, head_sha='h'`)
	for i, now := range []testBrief{same, other, other, same, other} {
		r.sql(t, `UPDATE jobs SET approved_sha='h', approved_by='kim'`)
		r.board(t, "active", map[string]testBrief{"01": same, "02": now, "03": now})
		r.takes(t, c)
		want := []string{"h kim", " ", "h kim", "h kim", " "}[i]
		r.expect(t, fmt.Sprint("the approvals after step ", i), "h kim,"+want+",h kim", `SELECT string_agg(approved_sha||' '||approved_by,',' ORDER BY key) FROM jobs`)
	}
}
