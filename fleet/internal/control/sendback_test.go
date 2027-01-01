package control

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// The owner sends back only the commit that was read, of a job that is ready or held, and says why. A refusal changes nothing.
func TestOnlyWhatWasReadIsSentBack(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "a")
	const all = `SELECT row_to_json(j)::text||(SELECT count(*) FROM events) FROM jobs j`
	for _, k := range []struct{ what, state, cur, head, text, says string }{
		{"queued", "queued", "h", "h", "no", "job 1 is queued at h"},
		{"being built", "building", "h", "h", "no", "job 1 is building at h"},
		{"being published", "publishing", "h", "h", "no", "job 1 is publishing at h"},
		{"in review", "reviewing", "h", "h", "no", "job 1 is reviewing at h"},
		{"already landing", "landing", "h", "h", "no", "job 1 is landing at h"},
		{"done", "done", "h", "h", "no", "job 1 is done at h"},
		{"failed", "failed", "h", "h", "no", "job 1 is failed at h"},
		{"cancelled", "cancelled", "h", "h", "no", "job 1 is cancelled at h"},
		{"another commit", "ready", "h", "g", "no", "job 1 is ready at h"},
		{"no commit named", "ready", "h", "", "no", "job 1 is ready at h"},
		{"held without work", "held", "", "", "no", "job 1 is held at "},
		{"no words", "ready", "h", "h", " \n\t", "say what must be put right"},
		{"too many words", "ready", "h", "h", strings.Repeat("é", maxWords+1), "at most 1900 characters (these are 1901)"},
	} {
		r.sql(t, `UPDATE jobs SET state=$1, head_sha=$2, landed_sha='x', approved_sha='h'`, k.state, k.cur)
		before := r.text(t, all)
		if err := c.SendBack(ctx, "kim", 1, k.head, k.text); !errors.Is(err, ErrNo) || !strings.Contains(err.Error(), k.says) {
			t.Errorf("%s: %v", k.what, err)
		}
		r.expect(t, k.what, before, all)
	}
	r.sql(t, `UPDATE jobs SET state='ready', head_sha='h', built=true`)
	if err := c.SendBack(ctx, "kim", 1, "h", "no"); !errors.Is(err, ErrNo) || !strings.Contains(err.Error(), "on main already") {
		t.Errorf("work that is on main: %v", err)
	}
	if err := c.SendBack(ctx, "kim", 99, "h", "no"); !errors.Is(err, ErrNo) {
		t.Errorf("no such job: %v", err)
	}
	for _, state := range []string{"ready", "held"} {
		r.sql(t, `UPDATE jobs SET state=$1, head_sha='h', built=false`, state)
		ok(t, c.SendBack(ctx, "kim", 1, "h", strings.Repeat("é", maxWords)))
		r.expect(t, state, "queued 1900 1900", `SELECT state||' '||length(feedback)-length($1)||' '||(SELECT length(detail)-2 FROM events WHERE kind='sent-back' ORDER BY id DESC LIMIT 1) FROM jobs`, api.OwnerIntro)
	}
}

// A repair with no pull request would lose its bundle on the next tick if repairs were off.
func TestSendingBackARepairNeedsRepairsOn(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='held', head_sha='h', feedback='old'`)
	r.sql(t, `INSERT INTO events (job_id,kind,from_state,to_state,actor,detail) VALUES (1,'state','ready','queued','checks',$1)`, failsOnMain+": repairing")
	r.sql(t, `UPDATE control SET repairs='off'`)
	if err := c.SendBack(ctx, "kim", 1, "h", "again"); !errors.Is(err, ErrNo) || !strings.Contains(err.Error(), "repairs are switched off") {
		t.Fatalf("repairs off: %v", err)
	}
	ok(t, c.holdRepairs(ctx))
	const job = `SELECT concat_ws(' ',state,head_sha,feedback,(SELECT count(*) FROM events WHERE kind='sent-back')) FROM jobs`
	r.expect(t, "unchanged", "held h old 0", job)
	r.sql(t, `UPDATE control SET repairs='on'`)
	ok(t, c.SendBack(ctx, "kim", 1, "h", "again"))
	ok(t, c.holdRepairs(ctx))
	r.expect(t, "queued", "queued h "+api.OwnerIntro+"again 1", job)
}

// What the owner says reaches the next build, which carries on from the judged commit, and every review after it, as the owner's words. The
// approval ends, no try is lost, and nothing of the old commit lands.
func TestTheOwnersWordsReachBuildAndReview(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main := r.head(t)
	r.queue(t, c, "a", "b")
	head, bundle := r.work(t, main, func(d string) { ok(t, os.WriteFile(d+"/f", []byte("1"), 0o644)) }, "a")
	r.sql(t, `UPDATE jobs SET base_sha=$1 WHERE key='a'`, main)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head',$1,$2)`, head, bundle)
	git(t, string(c.Mirror), "fetch", "-q", r.dir+"/seed", head+":refs/fleet/test/one")
	r.reviewed(t, c, head, api.Result{Outcome: "wrong", Detail: "not connected"}) // this helper moves both jobs
	r.sql(t, `UPDATE jobs SET state='ready', head_sha=$1, tries=2, losses=1, bounces=9, turned=1, forge_ok=true, forge_sha=$1, gate='human', ready_at=now() WHERE key='a'`, head)
	r.sql(t, `UPDATE jobs SET state='held', head_sha='' WHERE key='b'`)
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'checkpoint',$1,$2)`, head, bundle)
	ok(t, c.Approve(ctx, "kim", 1, head))
	r.train(t, c)
	r.expect(t, "before", "1", `SELECT count(*)::text FROM candidates WHERE verdict<>'stale'`)
	r.verdict(t, "a", "pass")

	ok(t, c.SendBack(ctx, "kim", 1, head, "  The old test\nfails now.  "))
	r.train(t, c)
	r.expect(t, "after", "queued||0|0|0|0|sent back by the owner", `SELECT concat_ws('|',state,approved_sha||approved_by,tries,losses,bounces,turned,reason) FROM jobs WHERE key='a'`)
	r.expect(t, "the history", "kim: "+head+"\nThe old test\nfails now.", `SELECT actor||': '||detail FROM events WHERE kind='sent-back'`)
	r.expect(t, "candidates", "0", `SELECT count(*)::text FROM candidates WHERE verdict<>'stale'`)
	r.expect(t, "landings", "0", `SELECT count(*)::text FROM effects WHERE kind='land'`)

	r.sql(t, `UPDATE jobs SET state='building' WHERE key='a'`)
	id := r.attempt(t, "a", "build", main)
	s, err := c.SpecFor(ctx, id)
	ok(t, err)
	if s.OwnerRequest != "The old test\nfails now." || s.Feedback != api.OwnerIntro+"The old test\nfails now." || s.Earlier != head || s.Checkpoint || s.Try != 1 {
		t.Errorf("the build is told %+v", s)
	}
	// A build that comes to nothing does not lose the words.
	r.sql(t, `UPDATE jobs SET state='building' WHERE key='a'`)
	ok(t, c.Accept(ctx, id, []byte(`{"outcome":"wrong","detail":"nothing done"}`)))
	r.expect(t, "still open", "true", `SELECT (strpos(feedback,$1)>0)::text FROM jobs WHERE key='a'`, api.StillOpen+api.OwnerIntro+"The old test\nfails now.")

	two := r.change(t, c, main, map[string]string{"f": "2"})
	told := func() []api.Rejection {
		t.Helper()
		id := r.attempt(t, "a", "review", two)
		s, err := c.SpecFor(ctx, id)
		ok(t, err)
		r.sql(t, `UPDATE attempts SET live=false, outcome='stopped', ended_at=now() WHERE id=$1`, id)
		if s.OwnerRequest != "" {
			t.Error("review received a build-only field")
		}
		return s.Rejected
	}
	want := []api.Rejection{{Commit: head, Findings: "not connected"}, {Commit: head, Findings: "The old test\nfails now.", Owner: true}}
	if got := told(); !slices.Equal(got, want) {
		t.Errorf("the review is told %+v", got)
	}
	// Attempts and events use separate sequences. Put the new reviews ahead of the owner's event by id.
	r.sql(t, `SELECT setval('attempts_id_seq', (SELECT max(id) FROM events) + 100)`)
	for range 4 {
		r.reviewed(t, c, two, api.Result{Outcome: "wrong", Detail: strings.Repeat("x", 13000)})
	}
	feedback := r.text(t, `SELECT feedback FROM jobs WHERE key='a'`)
	if !strings.HasPrefix(feedback, "review: ") || !strings.HasSuffix(feedback, api.StillOpen+api.OwnerIntro+"The old test\nfails now.") {
		t.Error("the next builder needs both the review and the owner's request")
	}
	if got := told(); len(got) != 3 || got[0] != want[1] {
		t.Errorf("after four long reviews it is told %d messages without the owner first", len(got))
	}
	// Prepending the next failed build must not push the request off the end.
	r.sql(t, `UPDATE jobs SET state='building' WHERE key='a'`)
	id = r.attempt(t, "a", "build", main)
	retry, err := c.SpecFor(ctx, id)
	ok(t, err)
	if retry.OwnerRequest != "The old test\nfails now." || retry.Feedback != feedback {
		t.Error("retry needs the latest request and the review")
	}
	ok(t, c.Accept(ctx, id, []byte(`{"outcome":"wrong","detail":"nothing done"}`)))
	request := api.StillOpen + api.OwnerIntro + "The old test\nfails now."
	feedback = r.text(t, `SELECT feedback FROM jobs WHERE key='a'`)
	if !strings.HasPrefix(feedback, "build: nothing done"+api.StillOpen+"review: ") || len(feedback) != 12000 || !strings.HasSuffix(feedback, request) || strings.Count(feedback, api.OwnerIntro) != 1 {
		t.Error("after a failed build the next builder needs the review and the complete request once")
	}
	// A conflict on a later attempt starts a rebuild even after feedback was cleared.
	r.sql(t, `UPDATE jobs SET state='ready', feedback='' WHERE key='a'`)
	ok(t, c.back(ctx, trainJob{id: 1}, strings.Repeat("界", 13000), false))
	feedback = r.text(t, `SELECT feedback FROM jobs WHERE key='a'`)
	if feedback != strings.Repeat("界", 12000-len(request))+request {
		t.Error("the rebuild after a conflict lost the request or counted bytes instead of characters")
	}
}

// Writes for a commit that was sent back are not wanted any more; those of its claim are, and those of other jobs.
func TestNothingMoreIsWrittenForWhatWasSentBack(t *testing.T) {
	r, c := trainRig(t)
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET state='held', head_sha='h'`)
	r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) SELECT k||id, id, k, '{}' FROM jobs, unnest(ARRAY['push','open_pr','approve_pr','claim']) k`)
	ok(t, c.SendBack(context.Background(), "kim", 1, "h", "no"))
	r.expect(t, "still wanted", "1 claim, 2 push, 2 open_pr, 2 approve_pr, 2 claim", `SELECT string_agg(job_id||' '||kind,', ' ORDER BY job_id,id) FROM effects WHERE state='wanted'`)
}

// While everything is stopped the owner may send work back. Nothing starts before the stop is off.
func TestSendBackDoesNotEndAStop(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	r.ready(t, c, "a", r.head(t), "f", "x")
	ok(t, c.DB.Stop(ctx, "kim"))
	ok(t, c.SendBack(ctx, "kim", 1, r.text(t, `SELECT head_sha FROM jobs`), "no"))
	const now = `SELECT state||' '||(SELECT count(*) FROM attempts)||' '||(SELECT stopped FROM control) FROM jobs`
	ok(t, c.dispatch(ctx))
	r.expect(t, "stopped", "queued 0 true", now)
	ok(t, c.DB.Resume(ctx, "kim"))
	ok(t, c.dispatch(ctx))
	r.expect(t, "resumed", "building 1 false", now)
}
