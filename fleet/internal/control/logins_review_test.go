package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// given is a pool whose login a is reserved for a live build.
func given(t *testing.T, names ...string) (*pool, *Controller, int64, string) {
	t.Helper()
	p := newPool(t, names...)
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1")
	ok(t, c.dispatch(ctx))
	ok(t, c.loginStep(ctx))
	id := int64(p.count(t, `SELECT id FROM attempts WHERE live`))
	auth, err := c.LoginFor(ctx, id)
	ok(t, err)
	return p, c, id, auth
}

func fields(t *testing.T, auth string) (all, tokens map[string]any) {
	t.Helper()
	ok(t, json.Unmarshal([]byte(auth), &all))
	return all, all["tokens"].(map[string]any)
}

func text(v any) string { b, _ := json.Marshal(v); return string(b) }

// A save takes the login that was given out, renewed, and no tokens of somebody else in whatever dress. What is not taken is not hidden either.
func TestASaveTakesNoTokensOfAnotherAccount(t *testing.T) {
	p, c, id, auth := given(t, "a")
	own, _ := fields(t, auth)
	foreign := p.ai.ChatGPT("evil")
	_, evil := fields(t, foreign)
	mixed, mine := fields(t, auth)
	mine["access_token"], mine["refresh_token"] = evil["access_token"], evil["refresh_token"]
	beside := func(first, second string) string { // the same key twice, in the order given
		return `{"auth_mode":"chatgpt",` + first + `,` + second + `}`
	}
	good, bad := text(own["tokens"]), text(evil)
	_, half := fields(t, auth)
	half["id_token"] = evil["id_token"]
	_, twice := fields(t, auth)
	inner := strings.Replace(text(twice), "{", `{"refresh_token":`+text(evil["refresh_token"])+`,`, 1)
	n := int64(10)
	for what, sent := range map[string]string{
		"foreign tokens beside our id_token": text(mixed),
		"a foreign id_token":                 `{"auth_mode":"chatgpt","tokens":` + text(half) + `}`,
		"tokens and Tokens":                  beside(`"tokens":`+bad, `"Tokens":`+good),
		"Tokens and tokens":                  beside(`"Tokens":`+good, `"tokens":`+bad),
		"tokens twice":                       beside(`"tokens":`+bad, `"tokens":`+good),
		"TOKENS alone":                       `{"auth_mode":"chatgpt","TOKENS":` + good + `}`,
		"a refresh token twice":              `{"auth_mode":"chatgpt","tokens":` + inner + `}`,
	} {
		n++
		if err := c.SaveLogin(t.Context(), id, n, sent); !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", what, err)
		}
		if p.bao.Get("a").Auth != auth {
			t.Fatalf("%s: stored", what)
		}
	}
	if s := evil["refresh_token"].(string); !strings.Contains(redact.String("x "+s), s) {
		t.Error("what a worker made up is redacted everywhere now")
	}
}

// Two secrets with one login are one login. The second is of no use, whether it is there from the start or was slipped in later, and
// also when the first has been renewed since.
func TestOneLoginUnderTwoNamesIsUsedOnce(t *testing.T) {
	p := newPool(t, "a")
	first := p.bao.Get("a").Auth
	ok(t, p.bao.Put("b", first, ""))
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.expect(t, "found twice", "a ok, b refused", logins_)
	p.expect(t, "why", "it is the same login as a: remove one of the two", `SELECT note FROM logins WHERE name='b'`)

	p.queue(t, c, "s/1", "s/2")
	ok(t, c.dispatch(ctx))
	ok(t, c.loginStep(ctx))
	id := int64(p.count(t, `SELECT id FROM attempts WHERE live`))
	auth, err := c.LoginFor(ctx, id)
	ok(t, err)
	renewed, err := p.ai.Renew(auth)
	ok(t, err)
	ok(t, c.SaveLogin(ctx, id, 1, renewed))
	// It was thought to be good, and is chosen: the reservation finds out.
	for _, copied := range []string{first, renewed} {
		ok(t, p.bao.Put("b", copied, ""))
		p.sql(t, `UPDATE logins SET state='ok', note='' WHERE name='b'`)
		ok(t, c.dispatch(ctx))
		p.expect(t, "chosen", "b", `SELECT l.name FROM logins l JOIN attempts a ON a.id=l.holder JOIN jobs j ON j.id=a.job_id WHERE j.key='s/2'`)
		ok(t, c.loginStep(ctx))
		p.expect(t, "live attempts", "1", `SELECT count(*)::text FROM attempts WHERE live`)
		if r := p.bao.Get("b").Reserved; r != "" {
			t.Errorf("reserved by %q", r)
		}
		p.ended(t)
		ok(t, c.loginStep(ctx))
		p.expect(t, "found out", "a ok marked, b refused", logins_)
	}
	p.expect(t, "the job", "0 0", `SELECT tries||' '||losses FROM jobs WHERE key='s/2'`)

	// Through two controllers at once.
	d := p.still(t)
	both := p.ai.ChatGPT("both")
	for round := range 6 {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, x := range []*Controller{c, d} {
			wg.Go(func() { errs[i] = x.AddLogin(ctx, "owner", fmt.Sprintf("x%d", i), AddNew, both) })
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("round %d: %v, %v", round, errs[0], errs[1])
		}
		for i := range errs {
			if errs[i] == nil {
				ok(t, c.RemoveLogin(ctx, "owner", fmt.Sprintf("x%d", i)))
			}
		}
	}
	// Without the first the second is the login.
	ok(t, c.Lose(ctx, id, "test"))
	p.ended(t)
	_ = p.pods.DeleteAll(ctx)
	ok(t, c.loginStep(ctx))
	ok(t, c.RemoveLogin(ctx, "owner", "a"))
	c.logins.synced = time.Time{}
	ok(t, c.loginStep(ctx))
	if got := p.text(t, `SELECT state FROM logins WHERE name='b'`); got != "ok" {
		t.Error("b is", got)
	}
}

// A worker that is stopped hangs up after two seconds. What it has sent is saved all the same, and the login does not come back before that,
// whichever controller does the one and the other.
func TestASaveOutlivesTheWorker(t *testing.T) {
	p, c, id, auth := given(t, "a")
	renewed, err := p.ai.Renew(auth)
	ok(t, err)
	var once sync.Once
	arrived, goOn := make(chan struct{}), make(chan struct{})
	free := sync.OnceFunc(func() { close(goOn) })
	t.Cleanup(free)
	p.bao.SetFault(func(method, path string) string {
		if method == "POST" && strings.Contains(path, "/data/") {
			once.Do(func() { close(arrived); <-goOn })
		}
		return ""
	})
	short, hangUp := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.SaveLogin(short, id, 1, renewed) }()
	<-arrived
	hangUp()
	ok(t, c.Lose(t.Context(), id, "stopped"))
	p.ended(t)
	_ = p.pods.DeleteAll(t.Context())
	other := p.still(t)
	ok(t, other.loginStep(t.Context()))
	if p.text(t, `SELECT coalesce(holder::text,'') FROM logins`) == "" {
		t.Error("given back while a save was under way")
	}
	time.Sleep(100 * time.Millisecond)
	free()
	if err := <-done; err != nil {
		t.Error("the save:", err)
	}
	if p.bao.Get("a").Auth != renewed {
		t.Error("the renewed login is lost")
	}
	ok(t, other.loginStep(t.Context()))
	p.expect(t, "then it comes back", "a ok", logins_)
	if e := p.bao.Get("a"); e.Auth != renewed || e.Reserved != "" {
		t.Errorf("reserved by %q", e.Reserved)
	}
}

// A controller that was the leader wakes up in the middle of a step.
func TestAControllerThatLeadsNoMoreChangesNoMark(t *testing.T) {
	p, c, old, auth := given(t, "a")
	ctx := t.Context()
	uid := p.text(t, `SELECT fleet_uid FROM control`)
	ok(t, c.Lose(ctx, old, "x"))
	p.ended(t)
	_ = p.pods.DeleteAll(ctx)
	ok(t, c.loginStep(ctx))
	ok(t, c.dispatch(ctx))
	ok(t, c.loginStep(ctx))
	id := int64(p.count(t, `SELECT id FROM attempts WHERE live`))
	late := p.still(t)
	steps := map[string]func() error{
		"reserve":   func() error { return late.reserve(ctx, "a", old) },
		"give back": func() error { return late.giveBack(ctx, "a", old) },
		"save":      func() error { return late.SaveLogin(ctx, old, 99, auth) },
	}
	for what, f := range steps {
		_ = f()
		if got := p.bao.Get("a").Reserved; got != mark(uid, id, 0) {
			t.Fatalf("%s: the mark is %q", what, got)
		}
		p.expect(t, what, fmt.Sprintf("a ok marked %d", id), `SELECT name||' '||state||' marked '||holder FROM logins WHERE marked`)
	}
	// Its own attempt has saved since: the count of the saves does not start again.
	renewed, err := p.ai.Renew(auth)
	ok(t, err)
	ok(t, c.SaveLogin(ctx, id, 3, renewed))
	ok(t, late.reserve(ctx, "a", id))
	if got := p.bao.Get("a").Reserved; got != mark(uid, id, 3) {
		t.Errorf("after a late reservation: %q", got)
	}
}

// The owner's commands leave a login alone that is somebody's, whatever the table says. Only release goes past that.
func TestTheOwnersCommandsRespectAReservation(t *testing.T) {
	p, c, id, _ := given(t, "a", "b")
	ctx := t.Context()
	uid := p.text(t, `SELECT fleet_uid FROM control`)
	holds := p.text(t, `SELECT name FROM logins WHERE holder IS NOT NULL`)
	other := map[string]string{"a": "b", "b": "a"}[holds]
	live := mark(uid, id, 0)
	p.sql(t, `UPDATE logins SET holder=NULL, marked=false`) // as a controller sees it that has an old picture
	ok(t, p.bao.Put(other, p.bao.Get(other).Auth, "another fleet"))
	for name, mark := range map[string]string{holds: live, other: "another fleet"} {
		for _, state := range []string{"ok", "refused"} {
			p.sql(t, `UPDATE logins SET state=$1`, state)
			before := p.bao.Get(name)
			for what, err := range map[string]error{
				"add":     c.AddLogin(ctx, "owner", name, AddNew, p.ai.ChatGPT("n1")),
				"renew":   c.AddLogin(ctx, "owner", name, AddRenew, p.ai.ChatGPT("n2")),
				"replace": c.AddLogin(ctx, "owner", name, AddReplace, p.ai.ChatGPT("n3")),
				"remove":  c.RemoveLogin(ctx, "owner", name),
			} {
				if !errors.Is(err, ErrNo) {
					t.Errorf("%s %s with the mark %q: %v", what, name, mark, err)
				}
			}
			if now := p.bao.Get(name); now != before {
				t.Fatalf("%s: it was changed", name)
			}
		}
	}
	if err := c.ReleaseLogin(ctx, "owner", holds); !errors.Is(err, ErrNo) {
		t.Error("released although a worker has it:", err)
	}
	ok(t, c.ReleaseLogin(ctx, "owner", other))
	ok(t, c.RemoveLogin(ctx, "owner", other))
}

// "Saved" is only said of what is saved.
func TestASaveWithAnOldNumberIsNoSave(t *testing.T) {
	p, c, id, auth := given(t, "a")
	ctx := t.Context()
	one, err := p.ai.Renew(auth)
	ok(t, err)
	two, err := p.ai.Renew(one)
	ok(t, err)
	ok(t, c.SaveLogin(ctx, id, 5, one))
	ok(t, c.SaveLogin(ctx, id, 4, one)) // it is there
	for _, n := range []int64{4, 5} {
		if err := c.SaveLogin(ctx, id, n, two); err == nil {
			t.Errorf("save %d says that it is saved", n)
		}
	}
	ok(t, c.SaveLogin(ctx, id, 6, two))
	if p.bao.Get("a").Auth != two {
		t.Error("not saved")
	}
}

// What is wrong with one secret is that login's trouble. The others go on, and the owner can take it away.
func TestABadSecretIsItsOwnTrouble(t *testing.T) {
	p := newPool(t, "good")
	auth := p.ai.ChatGPT("x")
	for name, v := range map[string]any{"number": map[string]any{"auth.json": 5, "reserved_by": ""}, "list": map[string]any{"auth.json": auth, "reserved_by": []int{1}}, "empty": map[string]any{},
		"more": map[string]any{"auth.json": auth, "reserved_by": "", "note": "mine"}, "less": map[string]any{"reserved_by": ""}, "case": map[string]any{"Auth.json": auth, "reserved_by": ""},
		"garbage": map[string]any{"auth.json": "x", "reserved_by": ""}, "Bad Name": map[string]any{"auth.json": auth, "reserved_by": ""}, "gone": map[string]any{"auth.json": auth, "reserved_by": ""}} {
		ok(t, p.bao.Raw(name, v))
	}
	ok(t, p.bao.Drop("gone"))
	bad := []string{"number", "list", "empty", "more", "less", "case", "garbage", "Bad Name", "gone"}
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	if c.PoolNote() != "" {
		t.Error("the whole pool is in trouble:", c.PoolNote())
	}
	for _, n := range bad {
		if got := p.text(t, `SELECT coalesce((SELECT state||' '||(note<>'') FROM logins WHERE name=$1),'')`, n); got != "refused true" {
			t.Errorf("%s: %q", n, got)
		}
	}
	p.queue(t, c, "s/1")
	ok(t, c.dispatch(ctx))
	ok(t, c.loginStep(ctx))
	p.expect(t, "the good one", "good true", `SELECT name||' '||marked FROM logins WHERE holder IS NOT NULL`)
	// It turns bad while a worker has it: the attempt ends, and the job loses nothing.
	id := int64(p.count(t, `SELECT id FROM attempts WHERE live`))
	ok(t, p.bao.Raw("good", map[string]any{"auth.json": 7}))
	if _, err := c.LoginFor(ctx, id); !errors.Is(err, ErrGone) {
		t.Error("given out:", err)
	}
	p.ended(t)
	_ = p.pods.DeleteAll(ctx)
	ok(t, c.loginStep(ctx))
	p.expect(t, "it has turned bad", "refused 0 0", `SELECT (SELECT state FROM logins WHERE name='good' AND holder IS NULL)||' '||tries||' '||losses FROM jobs`)
	ok(t, c.AddLogin(ctx, "owner", "number", AddRenew, p.ai.ChatGPT("fresh"))) // over what is there
	ok(t, c.AddLogin(ctx, "owner", "gone", AddRenew, p.ai.ChatGPT("fresh-too")))
	for _, n := range append(bad, "good") {
		ok(t, c.RemoveLogin(ctx, "owner", n))
	}
	c.logins.synced = time.Time{}
	ok(t, c.loginStep(ctx))
	p.expect(t, "all removed", "", logins_)
}

// Only the holder of a login can make the controller hide something, and only tokens of that login.
func TestNoWorkerCanHideWords(t *testing.T) {
	p, c, id, auth := given(t, "a")
	_, foreign := fields(t, p.ai.ChatGPT("evil-2"))
	word := foreign["refresh_token"].(string)
	all, tokens := fields(t, auth)
	for _, at := range []int64{id, id + 1000} {
		for _, short := range []string{"https://", "assay/fleet", "the-name-of-a-branch-in-this-repository"} {
			tokens["refresh_token"] = short
			_ = c.SaveLogin(t.Context(), at, 50, text(all))
			_ = c.SaveLogin(t.Context(), at, 51, text(map[string]string{"auth_mode": "apikey", "OPENAI_API_KEY": short}))
			if s := "x " + short + " y"; redact.String(s) != s {
				t.Errorf("%q is redacted everywhere", short)
			}
		}
	}
	tokens["refresh_token"] = word
	if err := c.SaveLogin(t.Context(), id+1000, 52, text(all)); !errors.Is(err, ErrGone) {
		t.Error("an attempt without a login:", err)
	}
	if redact.String(word) != word {
		t.Error("an attempt without a login hides words")
	}
}

// Without its pool a controller could save no login that a worker renews, and give none back. It does not start, and the old one goes on.
func TestLoginsInUseNeedTheirPool(t *testing.T) {
	p, _, id, _ := given(t, "a")
	c := p.still(t)
	c.Pool = nil
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := c.Run(ctx)
	if ctx.Err() != nil || err == nil || !strings.Contains(err.Error(), "MODEL_LOGIN=codex") || !strings.Contains(err.Error(), "1 ") {
		t.Errorf("it runs: %v", err)
	}
	p.sql(t, `UPDATE logins SET holder=NULL, marked=false WHERE holder=$1`, id)
	short, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := c.Run(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("with every login back: %v", err)
	}
}

// Several logins that are turned away in the same way have done nothing: the pool rests, the board says why, and then one is tried at a time.
func TestTheSameAnswerToEveryLoginIsNotTheirFault(t *testing.T) {
	p := newPool(t, "a", "b", "c", "d")
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1")
	round := func(problem, why string) {
		t.Helper()
		ok(t, c.dispatch(ctx))
		ok(t, c.loginStep(ctx))
		id := int64(p.count(t, `SELECT coalesce(max(holder),0) FROM logins WHERE marked`))
		if id == 0 {
			t.Fatal("no login was given out: ", c.PoolNote())
		}
		if problem == "" {
			ok(t, c.LoginWorked(ctx, id))
		} else {
			ok(t, c.LoginProblem(ctx, id, problem, time.Time{}, why))
		}
		ok(t, c.Lose(ctx, id, "x"))
		p.ended(t)
		_ = p.pods.DeleteAll(ctx)
		ok(t, c.loginStep(ctx))
	}
	blocked := func(want string) {
		t.Helper()
		ok(t, c.dispatch(ctx))
		p.expect(t, "live", "0", `SELECT count(*)::text FROM attempts WHERE live`)
		ok(t, c.explain(ctx))
		if !strings.Contains(c.PoolNote(), want) {
			t.Errorf("the board says %q", c.PoolNote())
		}
		if why := p.text(t, `SELECT reason FROM jobs WHERE key='s/1'`); !strings.HasPrefix(why, waitsForLogin) || !strings.Contains(why, want) {
			t.Errorf("the job says %q", why)
		}
	}
	later := func() {
		p.sql(t, `UPDATE logins SET until=until-interval '16 minutes', cause_at=cause_at-interval '16 minutes', since=since-interval '16 minutes', worked=worked-interval '16 minutes'`)
	}
	const region = "unexpected status 403 Forbidden: this region is not supported, url: https://chatgpt.com/x, request id: "
	round(api.LoginOdd, region+"3f1c9a7e-1")
	if c.PoolNote() != "" {
		t.Error("after one:", c.PoolNote())
	}
	round(api.LoginOdd, region+"77aa00ff-2")
	p.expect(t, "two rest", "a resting, b resting, c ok, d ok", logins_)
	blocked("this region is not supported")
	later()
	round(api.LoginOdd, region+"12345678-3") // one is tried
	blocked("this region is not supported")
	later()
	ok(t, c.dispatch(ctx))
	p.queue(t, c, "s/2")
	ok(t, c.dispatch(ctx))
	p.expect(t, "one at a time", "1", `SELECT count(*)::text FROM attempts WHERE live`)
	p.sql(t, `UPDATE jobs SET state='cancelled' WHERE key='s/2'`)
	p.expect(t, "the jobs", "0", `SELECT sum(tries+losses)::text FROM jobs`)
	round("", "") // the test ends that one as lost
	if c.PoolNote() != "" {
		t.Error("it works again:", c.PoolNote())
	}
	p.expect(t, "all are back", "a ok, b ok, c ok, d ok", logins_)

	// Two dead logins may be dead. With the third, there is doubt; when one of them works, the others get another chance.
	for range 2 {
		round(api.LoginRefused, "sign in again")
	}
	if c.PoolNote() != "" {
		t.Error("after two dead ones:", c.PoolNote())
	}
	round(api.LoginRefused, "sign in again")
	blocked("sign in again")
	p.sql(t, `DELETE FROM logins WHERE state='ok'`) // so it must be one of the three
	later()
	round("", "")
	p.expect(t, "none is refused", "0", `SELECT count(*)::text FROM logins WHERE state='refused'`)
}
