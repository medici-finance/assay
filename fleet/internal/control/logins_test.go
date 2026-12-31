package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/kube"
)

// secluded is a forge that also says who can read the repository.
type secluded struct {
	*localForge
	private bool
	err     error
}

func (s *secluded) Private(context.Context) (bool, error) { return s.private, s.err }

// pool is a rig with OpenBao and a stand-in for OpenAI, which knows whether a login was ever used by two.
type pool struct {
	*rig
	bao   *fakes.Bao
	ai    *fakes.OpenAI
	repo  *secluded
	lease time.Duration
}

func newPool(t *testing.T, names ...string) *pool {
	t.Helper()
	b, err := fakes.NewBao(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	p := &pool{rig: newRig(t), bao: b, ai: &fakes.OpenAI{}, lease: time.Millisecond}
	p.repo = &secluded{localForge: p.forge, private: true}
	for _, n := range names {
		auth := p.ai.ChatGPT(n)
		if strings.HasPrefix(n, "key") {
			auth = p.ai.Key(n)
		}
		ok(t, b.Put(n, auth, ""))
	}
	return p
}

func (p *pool) still(t *testing.T) *Controller {
	t.Helper()
	c := p.rig.still(t)
	cfg := p.bao.Config()
	cfg.Timeout = time.Second
	b, err := bao.New(cfg)
	ok(t, err)
	c.Pool, c.Forge, c.Cfg.Lease = b, p.repo, p.lease
	c.lookAtRepo(t.Context())
	return c
}

func (p *pool) controller(t *testing.T) (*Controller, func()) {
	c := p.still(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = c.Run(ctx) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	return c, stop
}

// ended makes as if an attempt had ended long enough ago for its worker to have given up.
func (p *pool) ended(t *testing.T) {
	p.sql(t, `UPDATE attempts SET ended_at=now()-interval '1 minute' WHERE NOT live`)
}

const logins_ = `SELECT coalesce(string_agg(name||' '||state||CASE WHEN holder IS NULL THEN '' WHEN marked THEN ' marked' ELSE ' held' END, ', ' ORDER BY name),'') FROM logins`

// The life of a login: found in OpenBao, held in the same transaction as the attempt, reserved there before there is a pod, given out, renewed,
// and free again only when the pod is gone.
func TestLoginGoesToOneAttemptAndComesBack(t *testing.T) {
	p := newPool(t, "a")
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	p.queue(t, c, "s/1", "s/2")
	ok(t, c.dispatch(ctx))
	p.expect(t, "attempts without a login", "0", `SELECT count(*)::text FROM attempts`)
	ok(t, c.loginStep(ctx))
	p.expect(t, "found", "a ok", logins_)
	ok(t, c.dispatch(ctx))
	p.expect(t, "held", "a ok held", logins_)
	p.expect(t, "attempts", "1", `SELECT count(*)::text FROM attempts`)
	id := int64(p.count(t, `SELECT id FROM attempts`))
	ok(t, c.pods(ctx))
	if len(p.pods.pods) != 0 {
		t.Error("a pod before OpenBao knows who has the login")
	}
	if _, err := c.LoginFor(ctx, id); !errors.Is(err, ErrGone) {
		t.Error("given out before it is reserved:", err)
	}
	ok(t, c.loginStep(ctx))
	p.expect(t, "reserved", "a ok marked", logins_)
	uid := p.text(t, `SELECT fleet_uid FROM control`)
	if got := p.bao.Get("a").Reserved; got != mark(uid, id, 0) {
		t.Errorf("reserved_by: %q", got)
	}
	ok(t, c.pods(ctx))
	if len(p.pods.pods) != 1 {
		t.Fatal("no pod")
	}
	auth, err := c.LoginFor(ctx, id)
	ok(t, err)
	if again, err := c.LoginFor(ctx, id); err != nil || again != auth {
		t.Error("asked twice:", err)
	}
	renewed, err := p.ai.Renew(auth)
	ok(t, err)
	ok(t, c.SaveLogin(ctx, id, 5, renewed))
	if p.bao.Get("a").Auth != renewed {
		t.Error("not saved")
	}
	if err := c.SaveLogin(ctx, id, 4, auth); !errors.Is(err, ErrStale) { // it was on its way for long
		t.Error("an older save:", err)
	}
	if p.bao.Get("a").Auth != renewed {
		t.Error("an older save took the place of a newer one")
	}
	other := p.ai.ChatGPT("b")
	for what, bad := range map[string]string{"another account": other, "another kind": p.ai.Key("k"), "no login": "{}"} {
		if err := c.SaveLogin(ctx, id, 9, bad); !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", what, err)
		}
	}
	ok(t, c.dispatch(ctx))
	p.expect(t, "attempts while it is in use", "1", `SELECT count(*)::text FROM attempts`)
	ok(t, c.explain(ctx))
	p.expect(t, "the other job says why", "Waits for a Codex login: all 1 are in use", `SELECT reason FROM jobs WHERE key='s/2'`)

	ok(t, c.Lose(ctx, id, "test"))
	ok(t, c.loginStep(ctx))
	p.expect(t, "just over", "a ok marked", logins_)
	again, err := p.ai.Renew(renewed)
	ok(t, err)
	ok(t, c.SaveLogin(ctx, id, 10, again)) // the last words of a worker that was stopped
	p.ended(t)
	ok(t, c.loginStep(ctx))
	p.expect(t, "over, but the pod is there", "a ok marked", logins_)
	ok(t, c.pods(ctx))
	ok(t, c.loginStep(ctx))
	p.expect(t, "gone", "a ok", logins_)
	if e := p.bao.Get("a"); e.Reserved != "" || e.Auth != again {
		t.Errorf("given back as %q, saved %v", e.Reserved, e.Auth == again)
	}
	if err := c.SaveLogin(ctx, id, 11, auth); !errors.Is(err, ErrGone) {
		t.Error("saved after it was given back:", err)
	}
	if _, err := p.db.Exec(ctx, `INSERT INTO logins (name,kind,holder) VALUES ('x','key',$1), ('y','key',$1)`, id); err == nil {
		t.Error("the database lets one attempt hold two logins")
	}
}

// Whatever request to OpenBao the controller dies at, before it arrives or before the answer is there, the next controller brings the login back,
// and the worker never has it without a reservation.
func TestControllerKilledAtEveryStepOfALogin(t *testing.T) {
	p := newPool(t, "a")
	p.idle()
	c := p.still(t)
	ok(t, c.loginStep(t.Context()))
	for _, how := range []string{"cut", "lost"} {
		reached := true
		for at := 1; reached; at++ {
			if at > 60 {
				t.Fatal("no end")
			}
			reached = false
			var mu sync.Mutex
			n := 0
			p.bao.SetFault(func(string, string) string {
				mu.Lock()
				defer mu.Unlock()
				if n++; n == at {
					reached = true
					return how
				} else if n > at {
					return "cut" // it is dead
				}
				return ""
			})
			key := fmt.Sprintf("%s/%d", how, at)
			first := p.still(t)
			p.queue(t, first, key)
			life := func(c *Controller) {
				ctx, cancel := context.WithTimeout(t.Context(), 2500*time.Millisecond)
				defer cancel()
				c.logins.synced = time.Now()
				_ = c.dispatch(ctx)
				_ = c.loginStep(ctx)
				_ = c.pods(ctx)
				var id int64
				if p.db.QueryRow(ctx, `SELECT a.id FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE j.key=$1 AND a.live`, key).Scan(&id) != nil {
					return
				}
				uid, _ := c.fleetUID(ctx)
				if auth, err := c.LoginFor(ctx, id); err == nil {
					if who, by, _ := unmark(p.bao.Get("a").Reserved); who != uid || by != id {
						t.Errorf("%s: given out without a reservation", key)
					}
					if renewed, err := p.ai.Renew(auth); err != nil {
						t.Errorf("%s: %v", key, err)
					} else if c.SaveLogin(ctx, id, time.Now().UnixNano(), renewed) != nil { // the worker asks the next controller
						p.bao.SetFault(nil)
						ok(t, p.still(t).SaveLogin(t.Context(), id, time.Now().UnixNano(), renewed))
					}
				}
				_ = c.Lose(ctx, id, "test")
				p.ended(t)
				_ = p.pods.DeleteAll(ctx)
				_ = c.loginStep(ctx)
			}
			life(first)
			p.bao.SetFault(nil)
			next := p.still(t)
			for range 3 {
				p.ended(t)
				ok(t, next.loginStep(t.Context()))
				ok(t, next.pods(t.Context()))
			}
			// An attempt that lives on is carried on by the next controller; end it, and see that all is as before.
			p.sql(t, `UPDATE attempts SET live=false, outcome='lost' WHERE live`)
			p.sql(t, `UPDATE jobs SET state='cancelled' WHERE key=$1`, key)
			p.ended(t)
			_ = p.pods.DeleteAll(t.Context())
			ok(t, next.loginStep(t.Context()))
			if got := p.text(t, logins_); got != "a ok" {
				t.Fatalf("%s: %s", key, got)
			}
			if e := p.bao.Get("a"); e.Reserved != "" {
				t.Fatalf("%s: still reserved by %q", key, e.Reserved)
			}
			t.Log(key, "killed there:", reached)
		}
	}
	if p.ai.Reused != 0 {
		t.Errorf("%d times an old refresh token was used", p.ai.Reused)
	}
}

// An answer that got lost is found again by reading: each step is taken once and only once.
func TestLostAnswersOfOpenBao(t *testing.T) {
	p := newPool(t, "a")
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1")
	ok(t, c.dispatch(ctx))
	id := int64(p.count(t, `SELECT id FROM attempts`))
	lose := func() {
		first := true
		p.bao.SetFault(func(method, path string) string {
			if method == "POST" && strings.Contains(path, "/data/") && first {
				first = false
				return "lost"
			}
			return ""
		})
	}
	version := func(want int, what string) {
		t.Helper()
		if got := p.bao.Get("a").Version; got != want {
			t.Errorf("%s: version %d, want %d", what, got, want)
		}
	}
	lose()
	ok(t, c.loginStep(ctx))
	version(2, "reserved")
	auth, err := c.LoginFor(ctx, id)
	ok(t, err)
	renewed, err := p.ai.Renew(auth)
	ok(t, err)
	lose()
	ok(t, c.SaveLogin(ctx, id, 1, renewed))
	version(3, "saved")
	ok(t, c.Lose(ctx, id, "test"))
	p.ended(t)
	lose()
	ok(t, c.loginStep(ctx))
	version(4, "given back")
	p.expect(t, "after it all", "a ok", logins_)
	lose()
	ok(t, c.AddLogin(ctx, "owner", "b", AddNew, p.ai.ChatGPT("b")))
	if e := p.bao.Get("b"); e.Version != 1 {
		t.Errorf("added %d times", e.Version)
	}
	// A reservation that is still on its way when the login was given back finds another version, and fails.
	if err := c.Pool.With(ctx, func(s bao.Session) error {
		_, err := s.Write(ctx, "a", bao.Entry{Auth: auth, Reserved: "late", Version: 1})
		return err
	}); !errors.Is(err, bao.ErrMoved) {
		t.Error("a late reservation:", err)
	}
}

// What is wrong with a login costs the job nothing: it goes on with another one.
func TestALoginThatIsNoGoodCostsTheJobNothing(t *testing.T) {
	p := newPool(t, "a", "b", "c")
	ok(t, p.bao.Put("a", p.ai.ChatGPT("a"), "somebody at a desk"))
	p.idle()
	c := p.still(t)
	c.Cfg.MaxLosses = 1
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.expect(t, "at first", "a elsewhere, b ok, c ok", logins_)
	p.expect(t, "who has it", "somebody else has reserved it: somebody at a desk", `SELECT note FROM logins WHERE name='a'`)
	p.sql(t, `UPDATE logins SET state='ok' WHERE name='a'`) // as if it had been reserved just now
	p.queue(t, c, "s/1")
	next := func(problem string, until time.Time) {
		t.Helper()
		ok(t, c.dispatch(ctx))
		ok(t, c.loginStep(ctx))
		id := int64(p.count(t, `SELECT coalesce((SELECT id FROM attempts WHERE live),0)`))
		if problem != "" {
			if _, err := c.LoginFor(ctx, id); err != nil {
				t.Fatal(err)
			}
			ok(t, c.LoginProblem(ctx, id, problem, until, "it said so"))
			ok(t, c.Lose(ctx, id, "pod ended without a result"))
		}
		p.ended(t)
		_ = p.pods.DeleteAll(ctx)
		ok(t, c.loginStep(ctx))
	}
	next("", time.Time{})
	p.expect(t, "reserved elsewhere", "a elsewhere, b ok, c ok", logins_)
	if got := p.bao.Get("a").Reserved; got != "somebody at a desk" {
		t.Errorf("their mark is now %q", got)
	}
	next("login", time.Time{})
	p.expect(t, "refused", "a elsewhere, b refused, c ok", logins_)
	until := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	next("limit", until)
	p.expect(t, "at its limit", "a elsewhere, b refused, c resting", logins_)
	p.expect(t, "the job", "queued 0 0", `SELECT state||' '||tries||' '||losses FROM jobs`)
	if !p.when(t, "c").Equal(until) {
		t.Error("it rests until", p.when(t, "c"))
	}
	ok(t, c.dispatch(ctx))
	p.expect(t, "live attempts", "0", `SELECT count(*)::text FROM attempts WHERE live`)
	ok(t, c.explain(ctx))
	p.expect(t, "the job says why", "Waits for a Codex login: 1 rests until "+until.UTC().Format("Jan 2 15:04 UTC")+"; 1 needs a new login; 1 is reserved by somebody else", `SELECT reason FROM jobs`)
	p.sql(t, `UPDATE logins SET until=now()-interval '1 second' WHERE name='c'`)
	ok(t, c.explain(ctx))
	p.expect(t, "the limit is over", "", `SELECT reason FROM jobs`)
	ok(t, c.dispatch(ctx))
	p.expect(t, "it works again", "a elsewhere, b refused, c ok held", logins_)

	// Mended: by hand in OpenBao, by the owner's word, and by a new login.
	c.logins.synced = time.Time{}
	ok(t, p.bao.Put("b", p.ai.ChatGPT("b"), ""))
	ok(t, c.ReleaseLogin(ctx, "owner", "a"))
	ok(t, c.loginStep(ctx))
	p.expect(t, "mended", "a ok, b ok, c ok marked", logins_)
	for _, bad := range []time.Time{time.Now().Add(-time.Hour), time.Now().AddDate(1, 0, 0), {}} {
		id := int64(p.count(t, `SELECT id FROM attempts WHERE live`))
		ok(t, c.LoginProblem(ctx, id, api.PlanUsedUp, bad, ""))
		if d := time.Until(p.when(t, "c")); d < 50*time.Minute || d > 70*time.Minute {
			t.Errorf("a time that cannot be right, %s: it rests for %s", bad, d)
		}
	}
}

func (p *pool) when(t *testing.T, name string) (at time.Time) {
	t.Helper()
	ok(t, p.db.QueryRow(t.Context(), `SELECT until FROM logins WHERE name=$1`, name).Scan(&at))
	return at
}

// Without a free login checks go on, and none of them ever gets one.
func TestChecksNeverGetALogin(t *testing.T) {
	p := newPool(t)
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1")
	main := p.head(t)
	head := p.ready(t, c, "s/2", main, "f", "x")
	p.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) SELECT id,$1,$2,$1 FROM jobs WHERE key='s/2'`, head, main)
	ok(t, c.dispatch(ctx))
	ok(t, c.explain(ctx))
	p.expect(t, "attempts", "check", `SELECT string_agg(kind,',') FROM attempts`)
	p.expect(t, "the build", "Waits for a Codex login: the pool is empty", `SELECT reason FROM jobs WHERE key='s/1'`)
	ok(t, c.AddLogin(ctx, "owner", "a", AddNew, p.ai.ChatGPT("a")))
	p.sql(t, `UPDATE attempts SET live=false, outcome='lost', ended_at=now()`)
	ok(t, c.dispatch(ctx))
	p.expect(t, "who holds it", "build", `SELECT a.kind FROM logins l JOIN attempts a ON a.id=l.holder`)
	p.expect(t, "attempts", "build,check", `SELECT string_agg(kind,',' ORDER BY kind) FROM attempts WHERE live`)
	id := int64(p.count(t, `SELECT id FROM attempts WHERE live AND kind='check'`))
	if _, err := c.LoginFor(ctx, id); !errors.Is(err, ErrGone) {
		t.Error("a check asks for a login:", err)
	}
	build, check := p.text(t, `SELECT pod FROM attempts WHERE live AND kind='build'`), p.text(t, `SELECT pod FROM attempts WHERE live AND kind='check'`)
	p.pods.mu.Lock()
	defer p.pods.mu.Unlock()
	if p.pods.pods[check] == nil || p.pods.pods[build] != nil {
		t.Error("the check has no pod, or the build has one too early")
	}
}

// A ChatGPT login is used only while the forge says that the repository is private. An API key may always be used.
func TestAPublicRepositoryUsesNoChatGPTLogin(t *testing.T) {
	p := newPool(t, "a")
	p.idle()
	p.repo.private = false
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1")
	ok(t, c.dispatch(ctx))
	ok(t, c.explain(ctx))
	p.expect(t, "public", "Waits for a Codex login: 1 is a ChatGPT login, which is not used for a public repository", `SELECT reason FROM jobs`)
	if !strings.Contains(c.PoolNote(), "advises against a ChatGPT login") {
		t.Error(c.PoolNote())
	}
	if err := c.AddLogin(ctx, "owner", "b", AddNew, p.ai.ChatGPT("b")); !errors.Is(err, ErrNo) {
		t.Error("another one is taken:", err)
	}
	p.repo.err = errors.New("down")
	unsure := p.still(t)
	ok(t, unsure.dispatch(ctx))
	ok(t, unsure.explain(ctx))
	p.expect(t, "not known", "Waits for a Codex login: 1 is a ChatGPT login, and the forge has not said that the repository is private", `SELECT reason FROM jobs`)
	p.expect(t, "attempts", "0", `SELECT count(*)::text FROM attempts`)
	// It was made public between the choice and the reservation.
	p.repo.private, p.repo.err = true, nil
	c.lookAtRepo(ctx)
	ok(t, c.dispatch(ctx))
	p.repo.private = false
	c.lookAtRepo(ctx)
	ok(t, c.loginStep(ctx))
	p.expect(t, "ended", "0 0", `SELECT (SELECT count(*) FROM attempts WHERE live)||' '||losses FROM jobs`)
	ok(t, c.AddLogin(ctx, "owner", "key-1", AddNew, p.ai.Key("key-1")))
	ok(t, c.dispatch(ctx))
	p.expect(t, "a key", "key-1", `SELECT l.name FROM logins l JOIN attempts a ON a.id=l.holder WHERE a.live`)
}

// The owner can decide that a ChatGPT login is used for a repository that others can read, or of which that is not known.
func TestTheOwnerAllowsChatGPTForAPublicRepository(t *testing.T) {
	for what, down := range map[string]error{"public": nil, "not known": errors.New("down")} {
		t.Run(what, func(t *testing.T) {
			p := newPool(t, "a")
			p.idle()
			p.repo.private, p.repo.err = false, down
			c := p.still(t)
			c.Cfg.CodexPublic = true
			ctx := t.Context()
			c.lookAtRepo(ctx)
			ok(t, c.loginStep(ctx))
			p.queue(t, c, "s/1")
			ok(t, c.dispatch(ctx))
			ok(t, c.loginStep(ctx))
			p.expect(t, what, "a true", `SELECT l.name||' '||l.marked FROM logins l JOIN attempts a ON a.id=l.holder WHERE a.live`)
			if told := strings.Contains(c.PoolNote(), "CODEX_PUBLIC_REPO=on"); told != (down == nil) {
				t.Errorf("the board says %q", c.PoolNote())
			}
			ok(t, c.MayAdd(ctx, "b", AddNew, "chatgpt"))
			ok(t, c.AddLogin(ctx, "owner", "b", AddNew, p.ai.ChatGPT("b")))
		})
	}
}

// A stop is over in time while OpenBao gives no answer at all, and the logins come back later, although the fleet is still stopped.
func TestAStopDoesNotWaitForOpenBao(t *testing.T) {
	p := newPool(t, "a", "b")
	p.lease = 2 * time.Second
	p.idle()
	c, _ := p.controller(t)
	p.queue(t, c, "s/1", "s/2")
	eventually(t, "two workers", func() bool { l, _ := p.pods.List(t.Context()); return len(l) == 2 })
	p.bao.SetFault(func(string, string) string { return "hang" })
	time.Sleep(1200 * time.Millisecond)
	from := time.Now()
	ok(t, p.db.Stop(t.Context(), "owner"))
	eventually(t, "no workers", func() bool { l, _ := p.pods.List(t.Context()); return len(l) == 0 })
	if d := time.Since(from); d > 5*time.Second {
		t.Errorf("the stop took %s", d)
	}
	time.Sleep(4 * time.Second)
	p.expect(t, "while OpenBao is away", "a ok held, b ok held", logins_)
	p.bao.SetFault(nil)
	eventually(t, "both logins back", func() bool { return p.text(t, logins_) == "a ok, b ok" })
	p.expect(t, "the stop", "true", `SELECT stopped::text FROM control`)
}

// OpenBao away, sealed or slow: nothing new starts, the board says why, and it goes on by itself.
func TestOpenBaoAway(t *testing.T) {
	p := newPool(t, "a")
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1")
	for how, want := range map[string]string{"sealed": "sealed", "cut": "cannot be reached", "hang": "cannot be reached"} {
		p.bao.SetFault(func(string, string) string { return how })
		c.logins.synced = time.Time{}
		if err := c.loginStep(ctx); err == nil {
			t.Error(how, "was not noticed")
		}
		ok(t, c.dispatch(ctx))
		ok(t, c.explain(ctx))
		if got := p.text(t, `SELECT reason FROM jobs`); !strings.HasPrefix(got, waitsForLogin) || !strings.Contains(got, want) || !strings.Contains(c.PoolNote(), want) {
			t.Errorf("%s: %q, %q", how, got, c.PoolNote())
		}
	}
	p.expect(t, "attempts", "0", `SELECT count(*)::text FROM attempts`)
	p.bao.SetFault(nil)
	ok(t, c.loginStep(ctx))
	ok(t, c.dispatch(ctx))
	// It goes away between the choice and the reservation, and stays away: the job loses nothing.
	p.bao.SetFault(func(string, string) string { return "sealed" })
	_ = c.loginStep(ctx)
	p.sql(t, `UPDATE attempts SET started_at=now()-interval '1 hour'`)
	ok(t, c.pods(ctx))
	p.expect(t, "the job", "queued 0 0", `SELECT state||' '||tries||' '||losses FROM jobs`)
	p.expect(t, "the login waits to be given back", "a ok held", logins_)
}

func TestTheOwnersCommands(t *testing.T) {
	p := newPool(t)
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	one, two := p.ai.ChatGPT("one"), p.ai.ChatGPT("two")
	add := func(name, how, auth, want string) {
		t.Helper()
		err := c.AddLogin(ctx, "owner", name, how, auth)
		if (err == nil) != (want == "") || err != nil && (!errors.Is(err, ErrNo) || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s %s: %v, want %q", how, name, err, want)
		}
	}
	add("a", AddRenew, one, "there is no login a")
	add("a", AddNew, one, "")
	add("b", AddNew, one, "in the pool already, as a")
	add("a", AddNew, two, "works")
	add("a", AddRenew, two, "works")
	add("A b", AddNew, two, "a name has")
	add("c", AddNew, `{"auth_mode":"chatgpt"}`, "neither a ChatGPT login nor an API key")
	if p.bao.Get("a").Auth != one {
		t.Error("a healthy login was replaced")
	}
	add("a", AddReplace, two, "")
	p.queue(t, c, "s/1")
	ok(t, c.dispatch(ctx))
	ok(t, c.loginStep(ctx))
	add("a", AddReplace, one, "a worker has the login")
	if err := c.RemoveLogin(ctx, "owner", "a"); !errors.Is(err, ErrNo) {
		t.Error("removed while it is in use:", err)
	}
	id := int64(p.count(t, `SELECT id FROM attempts`))
	ok(t, c.LoginProblem(ctx, id, api.LoginRefused, time.Time{}, ""))
	ok(t, c.Lose(ctx, id, "x"))
	p.ended(t)
	_ = p.pods.DeleteAll(ctx)
	ok(t, c.loginStep(ctx))
	c.logins.synced = time.Time{}
	ok(t, c.loginStep(ctx))
	p.expect(t, "dead, and it stays so", "a refused", logins_)
	add("a", AddRenew, one, "")
	p.expect(t, "renewed", "a ok", logins_)
	// Storing fails after the old one was set aside.
	p.bao.SetFault(func(method, path string) string {
		if method == "POST" && strings.Contains(path, "/data/") {
			return "cut"
		}
		return ""
	})
	add("a", AddReplace, two, "storing the login")
	p.bao.SetFault(nil)
	c.logins.synced = time.Time{}
	ok(t, c.loginStep(ctx))
	p.expect(t, "the old one is used again", "a ok", logins_)
	ok(t, c.RemoveLogin(ctx, "owner", "a"))
	if p.bao.Get("a").Version != 0 || p.text(t, logins_) != "" {
		t.Error("it is still there")
	}
	if err := c.RemoveLogin(ctx, "owner", "a"); !errors.Is(err, ErrNo) {
		t.Error("removed twice:", err)
	}
	if err := c.ReleaseLogin(ctx, "owner", "a"); !errors.Is(err, ErrNo) {
		t.Error("released:", err)
	}
	c.Pool = nil
	if err := c.AddLogin(ctx, "owner", "a", AddNew, one); !errors.Is(err, ErrNo) {
		t.Error("without a pool:", err)
	}
}

// Without a price the number of builds and reviews is the limit of the day.
func TestRunsOfADay(t *testing.T) {
	p := newPool(t, "a", "b", "c")
	p.idle()
	p.sql(t, `UPDATE control SET daily_usd_cap=0`)
	c := p.still(t)
	c.Cfg.CodexRuns = 2
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1", "s/2", "s/3", "s/4")
	ok(t, c.dispatch(ctx))
	ok(t, c.explain(ctx))
	p.expect(t, "attempts", "2", `SELECT count(*)::text FROM attempts`)
	p.expect(t, "the third", "Waits for tomorrow: the 2 builds and reviews that may start in a day have started", `SELECT reason FROM jobs WHERE key='s/3'`)
	p.sql(t, `UPDATE attempts SET running_at=now()-interval '1 day'`)
	ok(t, c.dispatch(ctx))
	p.expect(t, "a day later", "3", `SELECT count(*)::text FROM attempts`)
	c.Cfg.CodexRuns = 0
	p.sql(t, `UPDATE jobs SET reason=''`)
	ok(t, c.explain(ctx))
	p.expect(t, "with a price money is the limit", budgetReason, `SELECT reason FROM jobs WHERE key='s/4'`)
}

// Workers and controllers are killed at random, a second controller acts without the lock, and OpenBao loses requests and answers. No login is
// ever with two workers, and none is lost, except where a worker died with a renewal that nobody had saved.
func TestChaosNeverSharesALogin(t *testing.T) {
	names := []string{"a", "b", "key-1"}
	p := newPool(t, names...)
	p.lease = 700 * time.Millisecond
	p.bao.SetFault(func(string, string) string {
		if n := rand.IntN(100); n < 9 {
			return []string{"cut", "lost", "sealed"}[n/3]
		}
		return ""
	})
	var mu sync.Mutex
	with, lost, given, saved := map[string]int64{}, map[string]bool{}, 0, 0
	plain := simWorker(t, p.dir, false)
	p.pods.work = func(ctx context.Context, c *Controller, token string) error {
		id, _ := c.AttemptOf(token)
		var kind string
		if err := p.db.QueryRow(ctx, `SELECT kind FROM attempts WHERE id=$1`, id).Scan(&kind); err != nil {
			return err
		}
		if kind == "check" {
			return plain(ctx, c, token)
		}
		var auth string
		for {
			var err error
			if auth, err = c.LoginFor(ctx, id); err == nil {
				break
			}
			if ctx.Err() != nil || errors.Is(err, ErrGone) {
				return err
			}
			sleep(ctx, 50*time.Millisecond)
		}
		l, err := codex.Read(auth)
		if err != nil {
			return err
		}
		who := l.Account + l.Kind
		mu.Lock()
		if other := with[who]; other != 0 {
			t.Errorf("attempts %d and %d have one login", other, id)
		}
		with[who] = id
		given++
		mu.Unlock()
		defer func() { mu.Lock(); delete(with, who); mu.Unlock() }()
		if l.Kind == codex.ChatGPT && ctx.Err() == nil {
			renewed, err := p.ai.Renew(auth)
			mu.Lock()
			dead := lost[who]
			mu.Unlock()
			if err != nil {
				if !dead {
					t.Errorf("attempt %d got a login that was used up: %v", id, err)
				}
				_ = c.LoginProblem(ctx, id, api.LoginRefused, time.Time{}, err.Error())
				return errors.New("no login")
			}
			for {
				err := c.SaveLogin(ctx, id, time.Now().UnixNano(), renewed)
				if err == nil {
					mu.Lock()
					saved++
					mu.Unlock()
					break
				}
				if ctx.Err() != nil || errors.Is(err, ErrGone) {
					mu.Lock()
					lost[who] = true // killed with a renewal in its hands; it may have been saved all the same
					mu.Unlock()
					return err
				}
				sleep(ctx, 20*time.Millisecond)
				c = p.pods.c()
			}
		}
		return plain(ctx, c, token)
	}
	mode, w, wr := "auto", 6, 100000
	c, stop := p.controller(t)
	ok(t, c.Set(t.Context(), "test", Settings{MergeMode: &mode, MaxWorkers: &w, WritesPerHour: &wr}))
	p.submit(t, c, 14)
	begin, last, restarts, killed := time.Now(), time.Now(), 0, 0
	for p.count(t, `SELECT count(*) FROM jobs WHERE state<>'done'`) > 0 {
		if time.Since(begin) > 160*time.Second {
			p.dump(t)
			t.Fatal("not finished: ", p.text(t, logins_))
		}
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		dead := len(lost)
		mu.Unlock()
		if dead > 0 { // as an owner would
			for _, n := range names[:2] {
				if p.text(t, `SELECT coalesce((SELECT state FROM logins WHERE name=$1 AND holder IS NULL),'')`, n) == "refused" {
					fresh := p.ai.ChatGPT(n)
					l, _ := codex.Read(fresh)
					mu.Lock()
					delete(lost, l.Account+l.Kind)
					mu.Unlock()
					_ = c.AddLogin(t.Context(), "owner", n, AddRenew, fresh)
				}
			}
		}
		if time.Since(begin) > 25*time.Second {
			continue
		}
		if rand.IntN(12) == 0 {
			p.pods.killOne()
			killed++
		}
		if time.Since(last) > 4*time.Second {
			restarts++
			prev, old := c, stop
			c, stop = p.controller(t)
			zctx, cancel := context.WithTimeout(t.Context(), time.Second)
			for zctx.Err() == nil { // it does not know that it was replaced
				_ = prev.loginStep(zctx)
				_ = prev.dispatch(zctx)
			}
			cancel()
			old()
			last = time.Now()
		}
	}
	p.bao.SetFault(nil)
	eventually(t, "every login free", func() bool { return p.count(t, `SELECT count(*) FROM logins WHERE holder IS NOT NULL`) == 0 })
	stop()
	for _, n := range names {
		e := p.bao.Get(n)
		l, err := codex.Read(e.Auth)
		if err != nil || e.Reserved != "" {
			t.Errorf("%s: %v, reserved by %q", n, err, e.Reserved)
		}
		if l.Kind == codex.ChatGPT && !lost[l.Account+l.Kind] && !p.ai.Good(l.Renews) {
			t.Errorf("%s: OpenBao has a login that is used up", n)
		}
	}
	t.Logf("real OpenBao %v; %d restarts, %d workers killed; given out %d times, renewed %d times", p.bao.Real, restarts, killed, given, saved)
	if restarts == 0 || killed == 0 || saved == 0 {
		t.Error("nothing was killed or renewed: the test proved nothing")
	}
}

// Nothing of a login is in the database, whatever happened to it.
func TestTheDatabaseHoldsNoLogin(t *testing.T) {
	p := newPool(t, "a", "key-1")
	p.idle()
	c := p.still(t)
	ctx := t.Context()
	ok(t, c.loginStep(ctx))
	p.queue(t, c, "s/1", "s/2")
	ok(t, c.dispatch(ctx))
	ok(t, c.loginStep(ctx))
	var secrets []string
	for _, n := range []string{"a", "key-1"} {
		l, err := codex.Read(p.bao.Get(n).Auth)
		ok(t, err)
		secrets = append(append(secrets, l.Secrets...), n+"@example.invalid", "acct-"+n)
	}
	id := int64(p.count(t, `SELECT holder FROM logins WHERE name='a'`))
	auth, err := c.LoginFor(ctx, id)
	ok(t, err)
	renewed, err := p.ai.Renew(auth)
	ok(t, err)
	l, _ := codex.Read(renewed)
	secrets = append(secrets, l.Secrets...)
	ok(t, c.SaveLogin(ctx, id, 1, renewed))
	ok(t, c.LoginProblem(ctx, id, api.LoginRefused, time.Time{}, "refused: "+l.Secrets[0]+" and "+l.Secrets[1]))
	ok(t, c.Lose(ctx, id, "it printed "+l.Secrets[0]))
	rows, err := p.db.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE'`)
	ok(t, err)
	var tables []string
	for rows.Next() {
		var n string
		ok(t, rows.Scan(&n))
		tables = append(tables, n)
	}
	seen := 0
	for _, n := range tables {
		dump := p.text(t, `SELECT coalesce(json_agg(x)::text,'') FROM `+n+` x`)
		seen += len(dump)
		for _, s := range secrets {
			q, _ := json.Marshal(s)
			if strings.Contains(dump, strings.Trim(string(q), `"`)) {
				t.Errorf("table %s holds %.12s…", n, s)
			}
		}
	}
	if seen < 1000 {
		t.Error("nothing was looked at")
	}
}

// Pods of builds and reviews keep the login in memory. A check has no place for one.
func TestOnlyBuildsAndReviewsHaveAPlaceForALogin(t *testing.T) {
	p := newPool(t)
	c := p.still(t)
	r := &recorder{}
	c.Pods = r
	for _, kind := range []string{"build", "review", "check"} {
		ok(t, c.create(t.Context(), 1, 1, kind, "p"))
		if has := r.last.MemoryDir != "" && r.last.Env["FLEET_LOGIN_DIR"] == r.last.MemoryDir; has != (kind != "check") {
			t.Errorf("%s: %+v", kind, r.last)
		}
	}
	c.Pool = nil
	ok(t, c.create(t.Context(), 1, 1, "build", "p"))
	if r.last.MemoryDir != "" || r.last.Env["FLEET_LOGIN_DIR"] != "" {
		t.Error("without Codex the pod is another one than before")
	}
}

type recorder struct {
	kube.Pods
	last kube.PodSpec
}

func (r *recorder) Create(_ context.Context, s kube.PodSpec) error { r.last = s; return nil }
