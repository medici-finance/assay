package control

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// reviewed ends a review of the job "a" at a commit, and says what the worker sent.
func (r *rig) reviewed(t *testing.T, c *Controller, head string, res api.Result) {
	t.Helper()
	r.sql(t, `UPDATE jobs SET state='reviewing', head_sha=$1`, head)
	res.Subject = head
	res.Rows = []api.RowResult{{ID: "review", Pass: res.Outcome == "ok", Output: res.Detail}, {ID: "security", Pass: true, Output: res.Detail}}
	raw, _ := json.Marshal(res)
	ok(t, c.Accept(context.Background(), r.attempt(t, "a", "review", head), raw))
}

// A review is told what those before it sent back, the oldest first, with the commit of the last one and what the builder says. Nobody else is.
func TestAReviewIsToldOfTheOnesBefore(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main := r.head(t)
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET max_tries=99, base_sha=$1`, main)
	one := r.change(t, c, main, map[string]string{"f": "1"})
	two := r.change(t, c, main, map[string]string{"f": "2"})
	three := r.change(t, c, main, map[string]string{"f": "3"})
	spec := func(key, kind, head string) api.Spec {
		t.Helper()
		id := r.attempt(t, key, kind, head)
		s, err := c.SpecFor(ctx, id)
		ok(t, err)
		if s.SeenRef != "" {
			if got := git(t, string(c.Mirror), "rev-parse", s.SeenRef); s.SeenRef != earlierRef(id) || got != s.Rejected[len(s.Rejected)-1].Commit {
				t.Errorf("%s serves %s", s.SeenRef, got)
			}
		}
		r.sql(t, `UPDATE attempts SET live=false, outcome='stopped', detail='not this' WHERE id=$1`, id)
		return s
	}
	built := func(says string) {
		r.sql(t, `UPDATE attempts SET live=false, outcome='ok', detail=$2 WHERE id=$1`, r.attempt(t, "a", "build", main), says)
	}
	built("first words")
	if s := spec("a", "review", one); len(s.Rejected) > 0 || s.Claim+s.SeenRef != "" {
		t.Errorf("the first review is told %+v", s)
	}
	r.reviewed(t, c, one, api.Result{Outcome: "wrong", Detail: "not connected", Notes: "an old quirk"})
	r.expect(t, "the builder reads", "review: not connected", `SELECT feedback FROM jobs WHERE key='a'`)
	r.expect(t, "as does the history", "false", `SELECT bool_or(strpos(detail,'quirk')>0)::text FROM events`)
	built("second words")
	r.reviewed(t, c, two, api.Result{Outcome: "wrong", Detail: "loses data"})
	built("That finding was mistaken.")
	s := spec("a", "review", three)
	if want := []api.Rejection{{Commit: one, Findings: "not connected"}, {Commit: two, Findings: "loses data"}}; !slices.Equal(s.Rejected, want) || s.Claim != "That finding was mistaken." || s.SeenRef == "" {
		t.Errorf("the review is told %+v, %q, %q", s.Rejected, s.Claim, s.SeenRef)
	}
	for _, s := range []api.Spec{spec("a", "build", main), spec("b", "review", three)} {
		if len(s.Rejected) > 0 || s.Claim+s.SeenRef != "" {
			t.Errorf("%s of %s is told %+v", s.Kind, s.Key, s)
		}
	}
	// Another controller has never seen that commit.
	r.sql(t, `UPDATE attempts SET subject=repeat('a',40) WHERE outcome='wrong' AND subject=$1`, two)
	if s := spec("a", "review", three); len(s.Rejected) != 2 || s.SeenRef != "" {
		t.Errorf("a commit that is not here: %+v", s)
	}
	for i := range 9 {
		r.reviewed(t, c, two, api.Result{Outcome: "wrong", Detail: fmt.Sprint(i) + strings.Repeat("x", 5000)})
	}
	s = spec("a", "review", three)
	var told string
	for _, x := range s.Rejected {
		told += x.Findings[:1]
	}
	if told != "678" {
		t.Errorf("of nine long ones it is told %q", told)
	}
}

// The notes of a review reach the owner with the approval and stand in the evidence. They are no verdict, whatever it is. A worker that sends
// none is as good as before.
func TestNotesOfAReview(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET base_sha=$1`, main)
	head := r.change(t, c, main, map[string]string{"f": "1"})
	const rows = `SELECT string_agg(row_id||' '||pass||' '||output,', ' ORDER BY id) FROM evidence WHERE attempt_id=(SELECT max(id) FROM attempts)`
	r.reviewed(t, c, head, api.Result{Outcome: "ok", Notes: "main has\nan old quirk"})
	r.expect(t, "the owner reads", "ready The review notes: main has an old quirk", `SELECT state||' '||reason FROM jobs`)
	r.expect(t, "the evidence", "review true , security true , notes true main has\nan old quirk", rows)
	r.reviewed(t, c, head, api.Result{Outcome: "wrong", Detail: "bad", Notes: "a quirk"})
	r.expect(t, "sent back", "queued 1 review: bad", `SELECT state||' '||tries||' '||reason FROM jobs`)
	r.expect(t, "the evidence", "review false bad, security true bad, notes true a quirk", rows)
	r.reviewed(t, c, head, api.Result{Outcome: "ok"})
	r.expect(t, "without notes", "ready ", `SELECT state||' '||reason FROM jobs`)
	r.expect(t, "the evidence", "review true , security true ", rows)
}
