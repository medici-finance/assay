package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// A token opens its own attempt, whole and as it was given out, and nothing else opens anything: no part of it, no other way to write its
// number, not the token for the other use, and none of another secret or attempt.
func TestTokensOpenOnlyWhatTheyAreFor(t *testing.T) {
	c := New(Deps{Cfg: Config{AttemptSecret: []byte("one secret")}})
	other := New(Deps{Cfg: Config{AttemptSecret: []byte("another secret")}})
	own, model := c.Token(7), c.ModelToken(7)
	if id, is := c.AttemptOf(own); id != 7 || !is {
		t.Errorf("its own token opens %d, %v", id, is)
	}
	if id, is := c.ModelAttemptOf(model); id != 7 || !is {
		t.Errorf("its model token opens %d, %v", id, is)
	}
	// Two controllers of different age must agree on it, and pods outlive the one that started them.
	const late = 4000000007
	if a, m := c.Token(late), c.ModelToken(late); a != "4000000007.3e02efcfe5e393ef892e1feb995e02b6385ec0f6d4676be0d5843087b7b39f92" || m != "m4000000007.97d1a74f905da93e41a31078e3c342d2494bf6da95edef25283d89d8d1425e43" {
		t.Errorf("tokens are made in another way than before: %s %s", a, m)
	}
	if id, is := c.AttemptOf(c.Token(late)); id != late || !is {
		t.Errorf("a high number: %d %v", id, is)
	}
	_, mac, _ := strings.Cut(own, ".")
	_, modelMac, _ := strings.Cut(model, ".")
	bad := []string{own + "0", own + " ", " " + own, model + "0", "8." + mac, "m8." + modelMac, "77." + mac, "07." + mac, "+7." + mac, "-7." + mac, "7.0." + mac, "." + mac, mac, "x." + mac, "m" + own, "mm7." + modelMac, "M7." + modelMac,
		"7." + modelMac, "m7." + mac, strings.ToUpper(own), "7." + strings.Repeat("0", 64), "7." + mac[:63] + "g", "99999999999999999999." + mac, "0.", "m0.",
		other.Token(7), other.ModelToken(7), "attempt:7", "7." + strconv.Itoa(7)}
	for i := range own {
		bad = append(bad, own[:i], own[i+1:])
	}
	for i := range model {
		if model[i+1:] != own {
			bad = append(bad, model[:i], model[i+1:])
		}
	}
	for _, b := range bad {
		if id, is := c.AttemptOf(b); is || id != 0 {
			t.Errorf("%q opens attempt %d", b, id)
		}
		if id, is := c.ModelAttemptOf(b); is || id != 0 {
			t.Errorf("%q opens the model for %d", b, id)
		}
	}
	if _, is := c.AttemptOf(model); is {
		t.Error("the model token opens the attempt")
	}
	if _, is := c.ModelAttemptOf(own); is {
		t.Error("modelAttemptOf takes the attempt's own token, which would hide which of the two was sent")
	}
}

// Whoever wrote a text that is stored, a worker, the forge, a command or the cluster: no secret in it reaches the database, also where
// SQL cuts it to length.
func TestNoSecretIsStored(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	ctx := context.Background()
	list := fakes.Secrets()
	long := fakes.Secret{Name: "one that lies over a cut", Text: "ghs_" + strings.Repeat("Lk9", 200)}
	long.Core = long.Text
	list = append(list, long)
	said := ""
	for _, s := range list {
		said += s.Text + "\n\n"
	}
	for _, cut := range []int{500, 1000, 2000, 4000, 12000} { // the lengths in SQL
		for len(said) < cut-300 {
			said += "- "
		}
		said += long.Text + " "
	}
	why := errors.New(said)
	output := said + strings.Repeat("- ", (16384-300)/2) // here the end is kept

	reset := func(state string) {
		r.sql(t, `UPDATE jobs SET state=$1, tries=0, losses=0, bounces=0, gate='model', looked_sha='', head_sha='h'`, state)
	}
	queue := func(kind, lane string) effect {
		r.sql(t, `DELETE FROM effects`)
		r.sql(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('k',1,$1,'{}')`, kind)
		e := r.wanted(t, 1, kind)
		e.lane = lane
		return e
	}
	send := func(kind, subject string, res api.Result) error {
		reset(map[string]string{"build": "building", "review": "reviewing", "check": "ready"}[kind])
		r.sql(t, `DELETE FROM candidates`)
		r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,'c','p','h')`)
		res.Subject = subject
		raw, err := json.Marshal(res)
		ok(t, err)
		return c.Accept(ctx, r.attempt(t, "s/0", kind, subject), raw)
	}
	r.queue(t, c, "s/0")
	review := func(pass bool) []api.RowResult {
		return []api.RowResult{{ID: "review", Pass: pass, Output: output}, {ID: "security", Pass: true, Output: output}}
	}
	for _, way := range []struct {
		what string
		do   func() error
	}{
		{"a write that is tried later", func() error { return c.later(ctx, queue("push", "job:1"), 0, why) }},
		{"a refused write", func() error { reset("publishing"); return c.refused(ctx, queue("push", "job:1"), why) }},
		{"a refused approval", func() error { return c.refused(ctx, queue("approve_pr", "approve:1"), why) }},
		{"a write that must be redone", func() error { reset("publishing"); return c.redo(ctx, queue("push", "job:1"), why) }},
		{"a refused claim", func() error { reset("queued"); return c.noClaim(ctx, queue("claim", "claim:1"), why) }},
		{"a claim of somebody else", func() error {
			reset("building")
			return c.noClaim(ctx, queue("claim", "claim:1"), fmt.Errorf("%w: %w", errClaimed, why))
		}},
		{"a claim refused before publishing", func() error { reset("publishing"); return c.noClaim(ctx, queue("claim", "claim:1"), why) }},
		{"a claim that stays behind", func() error {
			return c.noClaim(ctx, queue("unclaim", "claim:1"), fmt.Errorf("%w: %w", forge.ErrRefused, why))
		}},
		{"a lost worker", func() error { reset("building"); return c.Lose(ctx, r.attempt(t, "s/0", "build", "h"), said) }},
		{"a wrong build", func() error { return send("build", "h", api.Result{Outcome: "wrong", Detail: said}) }},
		{"a rejecting review", func() error {
			return send("review", "h", api.Result{Outcome: "wrong", Detail: said, Rows: review(false)})
		}},
		{"a review", func() error { return send("review", "h", api.Result{Outcome: "ok", Detail: said, Rows: review(true)}) }},
		{"a failed check", func() error {
			return send("check", "c", api.Result{Outcome: "wrong", Detail: said, Rows: []api.RowResult{{ID: "1", Command: "look", Output: output}}})
		}},
		{"a check that needs a look", func() error {
			return send("check", "c", api.Result{Outcome: "ok", Look: said, Rows: []api.RowResult{{ID: "1", Command: "look", Pass: true, Output: output}}})
		}},
		{"an event", func() error {
			return r.tx(t, func(ctx context.Context, tx pgx.Tx) error {
				return store.Log(ctx, tx, store.Event{Job: 1, Kind: "x", Detail: said})
			})
		}},
		{"a move", func() error {
			reset("ready")
			return r.tx(t, func(ctx context.Context, tx pgx.Tx) error { return store.Move(ctx, tx, 1, "ready", "held", "x", said) })
		}},
	} {
		before, rows := r.count(t, `SELECT coalesce(max(id),0) FROM events`), r.count(t, `SELECT coalesce(max(id),0) FROM evidence`)
		if err := way.do(); err != nil {
			t.Errorf("%s: %v", way.what, err)
			continue
		}
		stored := r.text(t, `SELECT concat_ws(' ', (SELECT string_agg(to_jsonb(x)::text,' ') FROM jobs x), (SELECT string_agg(to_jsonb(x)::text,' ') FROM attempts x), (SELECT string_agg(to_jsonb(x)::text,' ') FROM effects x),
			(SELECT string_agg(to_jsonb(x)::text,' ') FROM events x WHERE id>$1), (SELECT string_agg(to_jsonb(x)::text,' ') FROM evidence x WHERE id>$2), (SELECT to_jsonb(x)::text FROM control x))`, before, rows)
		if !strings.Contains(stored, "[redacted]") {
			t.Errorf("%s: nothing of it is stored, so this proves nothing", way.what)
		}
		for _, s := range list {
			if left := s.Left(stored); left != "" {
				t.Errorf("%s: %s is stored", way.what, left)
			}
		}
		r.sql(t, `UPDATE attempts SET live=false, detail='', outcome=CASE outcome WHEN '' THEN 'lost' ELSE outcome END`)
		r.sql(t, `UPDATE jobs SET feedback='', reason=''`)
	}
}
