package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/kube"
)

type countedPods struct {
	kube.Pods
	n   atomic.Int32
	err error
}

func (p *countedPods) List(context.Context) ([]kube.Pod, error) { return nil, nil }
func (p *countedPods) DeleteAll(ctx context.Context) error {
	p.n.Add(1)
	return errors.Join(p.err, ctx.Err())
}

// slowRef is a forge whose answer about a branch never comes; it notes that the request was cancelled.
type slowRef struct {
	noForge
	asked, cut chan struct{}
}

func (f slowRef) Ref(ctx context.Context, _, _ string) (string, error) {
	close(f.asked)
	<-ctx.Done()
	close(f.cut)
	return "", ctx.Err()
}

func (f *fix) text(q string, args ...any) (s string) {
	f.t.Helper()
	if err := f.db.QueryRow(context.Background(), q, args...).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func within(t *testing.T, what string, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(time.Minute):
		t.Fatal("never happened: " + what)
	}
}

// The stop button itself writes the stop, cancels a forge write that is under way and deletes the pods, without waiting for the loop
// (none runs here). Trouble with the cluster does not undo it; trouble with the database is told.
func TestStopActsAtOnce(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	pods := &countedPods{err: errors.New("cluster is away")}
	slow := slowRef{asked: make(chan struct{}), cut: make(chan struct{})}
	f.c.Pods, f.c.Forge = pods, slow
	f.c.Cfg.ForgeParallel = 1
	f.exec(`UPDATE attempts SET live=false, outcome='ok'`)
	f.exec(`UPDATE jobs SET state='publishing', uid=repeat('a',32)`)
	f.exec(`UPDATE control SET max_workers=0`)
	f.exec(`INSERT INTO effects (key,job_id,kind,payload) VALUES ('push:1',1,'push','{"sha":"x"}')`)
	var wg sync.WaitGroup
	f.c.Tick(context.Background(), &wg)
	defer wg.Wait()
	within(t, "a forge write under way", slow.asked)
	if code, b := f.do(context.Background(), "POST", "/api/stop", "op", nil); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	within(t, "the write cancelled", slow.cut)
	if pods.n.Load() != 1 {
		t.Errorf("the pods were deleted %d times", pods.n.Load())
	}
	if got := f.text(`SELECT stopped::text FROM control`); got != "true" {
		t.Error("the stop is not in the database")
	}
	f.exec(`UPDATE control SET stopped=false`)
	f.exec(`ALTER TABLE control RENAME COLUMN stopped TO elsewhere`)
	if code, b := f.do(context.Background(), "POST", "/api/stop", "op", nil); code != 503 || strings.Contains(b, "column") {
		t.Errorf("a stop that was not written: %d %s", code, b)
	}
}

// A caller that hangs up has still stopped the fleet.
func TestStopOutlivesItsCaller(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	pods := &countedPods{}
	f.c.Pods = pods
	tx, err := f.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM control FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); f.do(ctx, "POST", "/api/stop", "op", nil) }()
	eventually(t, "the stop waits for the row", func() bool {
		return f.text(`SELECT count(*)::text FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`) != "0"
	})
	cancel()
	<-ended
	time.Sleep(200 * time.Millisecond) // the server hears of it
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "stopped", func() bool { return f.text(`SELECT stopped::text FROM control`) == "true" && pods.n.Load() == 1 })
}

// Each route of a worker takes the attempt's own token and no other, and says 410 for an attempt nobody knows.
func TestAttemptRoutesTakeOneToken(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	main := seed(t, f, "refs/heads/main", "main")
	f.exec(`UPDATE attempts SET subject=$1`, main)
	for _, path := range []string{"GET /attempt", "POST /attempt/heartbeat", "POST /attempt/checkpoint", "POST /attempt/result", "GET /git/repo/info/refs?service=git-upload-pack", "POST /git/repo/git-upload-pack"} {
		m, p, _ := strings.Cut(path, " ")
		for tok, want := range map[string]int{f.c.ModelToken(1): 401, "op": 401, "": 401, f.c.Token(1) + "0": 401, "2" + f.c.Token(1)[1:]: 401, f.c.Token(99): 410} {
			if code, b := f.do(context.Background(), m, p, tok, strings.NewReader(`{"outcome":"wrong"}`)); code != want {
				t.Errorf("%s with %.10q: %d %s, want %d", path, tok, code, b, want)
			}
		}
	}
	if code, _ := f.do(context.Background(), "POST", "/model/v1/messages", f.c.ModelToken(99), strings.NewReader(`{"max_tokens":1}`)); code != 410 {
		t.Errorf("a model call for an unknown attempt: %d", code)
	}
	if got := f.text(`SELECT live||' '||state||' '||(SELECT count(*) FROM bundles) FROM attempts a JOIN jobs j ON j.id=a.job_id`); got != "true building 0" {
		t.Error("the attempt is now", got)
	}
}

// The git route answers the two requests of a fetch and nothing else.
func TestGitRouteServesOnlyFetches(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	seed(t, f, "refs/heads/main", "main")
	for path, want := range map[string]int{
		"GET /git/repo/info/refs?service=git-upload-pack": 200, "GET /git/repo/info/refs?service=git-receive-pack": 403, "GET /git/repo/info/refs": 403,
		"POST /git/repo/info/refs?service=git-upload-pack": 403, "POST /git/repo/git-receive-pack": 403, "GET /git/repo/git-upload-pack": 403,
		"GET /git/repo/HEAD": 403, "GET /git/repo/objects/info/packs": 403, "PUT /git/repo/git-upload-pack": 403, "GET /git/repo/config": 403,
	} {
		m, p, _ := strings.Cut(path, " ")
		if code, b := f.do(context.Background(), m, p, f.c.Token(1), nil); code != want {
			t.Errorf("%s: %d %.100s, want %d", path, code, b, want)
		}
	}
	if code, _ := f.do(context.Background(), "POST", "/git/repo/git-upload-pack", f.c.Token(1), strings.NewReader(strings.Repeat("x", maxGitBody+1))); code != 503 {
		t.Errorf("a request that is too long: %d", code)
	}
}

// What the owner sends is taken only if it can mean one thing.
func TestOwnersRequestsMeanOneThing(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.exec(`UPDATE attempts SET live=false, outcome='ok'`)
	f.exec(`UPDATE jobs SET state='ready', head_sha=repeat('a',40)`)
	for body, path := range map[string]string{
		`{"max_workers":1,"max_workers":60}`: "/api/settings", `{"max_workers":1,"Max_Workers":60}`: "/api/settings", `{"max_workers":5} {}`: "/api/settings", `{"max_workers":5}]`: "/api/settings",
		`[{"key":"s/1","brief":"x","gate":"human","gate":"model"}]`: "/api/jobs", `{"head":"b"}`: "/api/jobs/1/approve", `{}`: "/api/jobs/1/approve", ``: "/api/jobs/1/approve",
		` `: "/api/jobs/1/land", `  `: "/api/jobs/x/cancel", `   `: "/api/jobs/1e0/release",
	} {
		if code, b := f.do(context.Background(), "POST", path, "op", strings.NewReader(body)); code != 409 {
			t.Errorf("%s %s: %d %s", path, body, code, b)
		}
	}
	if got := f.text(`SELECT max_workers||' '||(SELECT count(*) FROM jobs)||' '||(SELECT state||approved_sha FROM jobs) FROM control`); got != "60 1 ready" {
		t.Error("something was changed:", got)
	}
	if code, b := f.do(context.Background(), "POST", "/api/settings", "op", strings.NewReader(" {\"max_workers\": 7, \"merge_mode\": \"auto\"}\n")); code != 200 {
		t.Errorf("one plain value: %d %s", code, b)
	}
}

// When the database is away the answer is "try again", never "over", and the reason stays in the log.
func TestNoDatabaseIsNoVerdict(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.exec(`ALTER TABLE attempts RENAME TO elsewhere`)
	for _, path := range []string{"GET /attempt", "POST /attempt/heartbeat", "POST /attempt/checkpoint", "POST /attempt/result", "GET /git/repo/info/refs?service=git-upload-pack", "POST /model/v1/messages"} {
		m, p, _ := strings.Cut(path, " ")
		if code, b := f.do(context.Background(), m, p, f.c.Token(1), nil); code != 503 || strings.TrimSpace(b) != "temporary failure" {
			t.Errorf("%s: %d %s", path, code, b)
		}
	}
	if code, _ := f.do(context.Background(), "GET", "/healthz", "", nil); code != 200 {
		t.Errorf("healthy: %d", code)
	}
	f.db.Close()
	if code, _ := f.do(context.Background(), "GET", "/healthz", "", nil); code != 503 {
		t.Errorf("without a database: %d", code)
	}
}

// The board's page cannot be framed, and loads nothing from elsewhere.
func TestBoardPageIsClosed(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	r, err := http.Get(f.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if p := r.Header.Get("Content-Security-Policy"); r.StatusCode != 200 || !strings.HasPrefix(p, "default-src 'self';") || !strings.Contains(p, "frame-ancestors 'none'") {
		t.Error(r.StatusCode, p)
	}
	if r.Header.Get("Cache-Control") != "no-cache" {
		t.Error("an old board may stay in use after an update")
	}
	h := NewHTTP("", nil)
	if h.ReadHeaderTimeout <= 0 || h.ReadHeaderTimeout > time.Minute || h.MaxHeaderBytes <= 0 || h.MaxHeaderBytes > 64<<10 || h.IdleTimeout <= 0 {
		t.Error("a caller may hold a connection for nothing")
	}
}

// Bodies have limits by what is sent and by who sends it, whether the length was told or not.
func TestBodiesHaveLimits(t *testing.T) {
	f := setup(t, 1, "review", Config{})
	told := func(path string, n int64) string {
		c, err := net.Dial("tcp", strings.TrimPrefix(f.url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		_ = c.SetDeadline(time.Now().Add(time.Minute))
		_, _ = fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n", path, f.c.Token(1), n)
		b := make([]byte, 12)
		_, _ = io.ReadFull(c, b)
		return strings.TrimPrefix(string(b), "HTTP/1.1 ")
	}
	if a, b := told("/attempt/result", maxVerdict+1), told("/model/v1/messages", maxModelBody+1); a != "413" || b != "413" {
		t.Errorf("told to be too long: %q %q", a, b)
	}
	untold := io.MultiReader(&filler{n: maxVerdict + 1}) // no length can be read off this one
	if code, b := f.do(context.Background(), "POST", "/attempt/result", f.c.Token(1), untold); code != 413 && code != 0 {
		t.Errorf("too long without saying so: %d %s", code, b)
	}
	eventually(t, "the room on disk is given back", func() bool {
		ok := f.s.lim.disk.TryAcquire(diskBudget)
		if ok {
			f.s.lim.disk.Release(diskBudget)
		}
		return ok
	})
}

// What many workers share is really taken: with nothing left of it a request waits, and what it took comes back.
func TestSharedRoomIsTakenAndGivenBack(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, answer) }
	f.exec(`UPDATE attempts SET subject=$1`, seed(t, f, "refs/heads/main", "main"))
	f.exec(`INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'checkpoint','x','x')`)
	l := f.s.lim
	var held []func()
	hold := func(g *gate, n int) func() {
		return func() {
			for range n {
				free, err := g.take(t.Context(), 1, time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				held = append(held, free)
			}
		}
	}
	letGo := func() {
		for _, free := range held {
			free()
		}
		held = nil
	}
	for _, c := range []struct {
		what       string
		take, give func()
		path, body string
	}{
		{"disk", func() { _ = l.disk.Acquire(t.Context(), diskBudget) }, func() { l.disk.Release(diskBudget) }, "POST /model/v1/messages/count_tokens", `{"messages":[]}`},
		{"memory for a request", func() { _ = l.mem.Acquire(t.Context(), memBudget) }, func() { l.mem.Release(memBudget) }, "POST /model/v1/messages/count_tokens", `{"messages":[]}`},
		{"memory for a result", func() { _ = l.mem.Acquire(t.Context(), memBudget) }, func() { l.mem.Release(memBudget) }, "POST /attempt/result", `{}`},
		{"memory for a saved bundle", func() { _ = l.mem.Acquire(t.Context(), memBudget) }, func() { l.mem.Release(memBudget) }, "GET /attempt", ``},
		{"processes", func() { _ = l.git.Acquire(t.Context(), gitProcs) }, func() { l.git.Release(gitProcs) }, "GET /git/repo/info/refs?service=git-upload-pack", ``},
		{"a place for a fetch", hold(l.reads, 2), letGo, "GET /git/repo/info/refs?service=git-upload-pack", ``},
		{"a place for a model call", hold(l.calls, 2), letGo, "POST /model/v1/messages/count_tokens", `{"messages":[]}`},
		{"a place for an upload", hold(l.uploads, 1), letGo, "POST /attempt/result", `{}`},
	} {
		m, p, _ := strings.Cut(c.path, " ")
		c.take()
		ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
		if code, b := f.do(ctx, m, p, f.c.Token(1), strings.NewReader(c.body)); code != 0 {
			t.Errorf("%s: answered %d %s without any", c.what, code, b)
		}
		cancel()
		c.give()
		if code, b := f.do(t.Context(), m, p, f.c.Token(1), strings.NewReader(c.body)); code == 0 || code == 503 {
			t.Errorf("%s: %d %s after it was given back", c.what, code, b)
		}
	}
	for what, free := range map[string]bool{"disk": l.disk.TryAcquire(diskBudget), "memory": l.mem.TryAcquire(memBudget), "processes": l.git.TryAcquire(gitProcs)} {
		if !free {
			t.Error(what, "was not given back in full")
		}
	}
}

// What one attempt may do side by side: one upload, two model calls, two fetches. Others are not held up, and nothing is kept.
func TestGatesPerAttempt(t *testing.T) {
	l, ctx := newLimits(), t.Context()
	for what, c := range map[string]struct {
		g *gate
		n int
	}{"uploads": {l.uploads, 1}, "model calls": {l.calls, 2}, "fetches": {l.reads, 2}} {
		var free []func()
		for range c.n {
			f, err := c.g.take(ctx, 7, time.Second)
			if err != nil {
				t.Fatal(what, err)
			}
			free = append(free, f)
		}
		if _, err := c.g.take(ctx, 7, 10*time.Millisecond); !errors.Is(err, errBusy) {
			t.Errorf("%s: one more than %d: %v", what, c.n, err)
		}
		other, err := c.g.take(ctx, 8, 10*time.Millisecond)
		if err != nil {
			t.Errorf("%s: another attempt waits too", what)
		} else {
			other()
		}
		for _, f := range free {
			f()
		}
		if len(c.g.m) != 0 {
			t.Errorf("%s: %d attempts are remembered for ever", what, len(c.g.m))
		}
	}
	give, err := take(ctx, l.git, gitProcs, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	give()
	give() // must not give back what others hold, nor fail
	if gitProcs > 12 {
		t.Error("each fetch may take 100 MiB of the 2 GiB")
	}
}

func TestValuesAreCountedOutsideText(t *testing.T) {
	for text, many := range map[string]bool{`[1,2,3]`: false, `[1,2,3,4]`: true, `["a,b,c,[{","x"]`: false, `["\",,,,,,",1]`: false, `[[[[`: true, `["\\",1,2,3]`: true} {
		if got, err := tooManyValues(strings.NewReader(text), 3); got != many || err != nil {
			t.Errorf("%s: %v %v", text, got, err)
		}
	}
}

// What is held for a call is the most it can cost: all input written to the cache, and all output.
func TestReservationIsTheMostACallCanCost(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	var held float64
	f.up = func(w http.ResponseWriter, _ *http.Request) { _, held = f.usd(); _, _ = io.WriteString(w, answer) }
	image := `{"type":"image","source":{"type":"base64","data":""}}`
	many := `"messages":[{"role":"user","content":[` + strings.Repeat(image+",", 199) + image + `]}]` // a million tokens
	for body, want := range map[string]float64{
		`{"max_tokens":100000,"messages":[]}`:                                           2.01,
		`{"max_tokens":0,` + many + `}`:                                                 5,
		`{"max_tokens":0,"cache_control":{"type":"ephemeral","ttl":"1h"},` + many + `}`: 8,
	} {
		held = 0
		if code, b := f.call(1, body); code != 200 {
			t.Fatalf("%d %s", code, b)
		}
		if math.Abs(held-want) > 0.02 {
			t.Errorf("%.90s: %.4f USD were held, want %.2f", body, held, want)
		}
	}
	if code, b := f.call(1, `{"messages":[]}`); code != 400 {
		t.Errorf("without max_tokens: %d %s", code, b)
	}
	f.exec(`UPDATE control SET daily_usd_cap=0`)
	q, _ := http.NewRequest("POST", f.url+"/model/v1/messages", strings.NewReader(`{"max_tokens":1,"messages":[]}`))
	q.Header.Set("Authorization", "Bearer "+f.c.Token(1))
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != 429 || r.Header.Get("Retry-After") == "" {
		t.Errorf("no money left: %d, wait %q", r.StatusCode, r.Header.Get("Retry-After"))
	}
}

// Two controllers share one budget.
func TestBudgetHoldsAcrossControllers(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.exec(`UPDATE control SET daily_usd_cap=3`)
	f.exec(`CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(0.03); RETURN NEW; END $$; CREATE TRIGGER slow BEFORE INSERT ON usage FOR EACH ROW EXECUTE FUNCTION slow()`)
	var wg sync.WaitGroup
	for range 6 {
		s := &Server{C: f.c, Log: f.s.Log, lim: newLimits()}
		for range 2 {
			wg.Go(func() { _, _ = s.reserve(t.Context(), 1, "m", 1) })
		}
	}
	wg.Wait()
	if _, open := f.usd(); open != 3 {
		t.Errorf("%.0f USD were given out of 3", open)
	}
}

// The bill is written even if the database does not take it at first.
func TestBillIsWrittenAgain(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(w http.ResponseWriter, _ *http.Request) {
		f.exec(`ALTER TABLE usage RENAME COLUMN settled TO away`)
		_, _ = io.WriteString(w, answer)
	}
	time.AfterFunc(700*time.Millisecond, func() {
		_, _ = f.db.Exec(context.Background(), `ALTER TABLE usage RENAME COLUMN away TO settled`)
	})
	if code, b := f.call(1, `{"max_tokens":10,"messages":[]}`); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	eventually(t, "on the bill", func() bool {
		var ok bool
		return f.db.QueryRow(t.Context(), `SELECT settled AND usd>0 FROM usage`).Scan(&ok) == nil && ok
	})
}

func TestCostOfACall(t *testing.T) {
	p := Price{In: 1, Out: 10, CacheWrite: 100, CacheWrite1h: 1000, CacheRead: 10000}
	u := usage{In: 1e6, Out: 1e6, CacheCreate: 2e6, CacheRead: 1e6}
	if got := p.cost(u, false); got != 1+10+200+10000 {
		t.Error("five minutes:", got)
	}
	if got := p.cost(u, true); got != 1+10+2000+10000 {
		t.Error("an hour, by the request alone:", got)
	}
	u.Writes.Hour, u.Writes.Five = 1e6, 1e6
	if got := p.cost(u, true); got != 1+10+100+1000+10000 {
		t.Error("one of each:", got)
	}
}

// A price that is not known in full, or a setting that is not understood, does not start.
func TestPricesMustBeKnown(t *testing.T) {
	for prices, ok := range map[string]bool{
		``: false, `{"x":{"in":1,"out":1,"cache_write":1,"cache_write_1h":1,"cache_read":1}}`: true, `{"x":{"in":1,"out":1,"cache_write":1,"cache_write_1h":1}}`: false,
		`{"x":{"in":1,"out":1,"cache_write":1,"cache_write_1h":1,"cache_read":1,"output":2}}`: false, `{"y":{"in":1}}`: false, `nonsense`: false,
	} {
		if err := new(Config).SetModel("x", prices, ""); (err == nil) != ok {
			t.Errorf("%s: %v", prices, err)
		}
	}
	if err := new(Config).SetModel("", "", ""); err != nil {
		t.Error("the default model:", err)
	}
}

// A streamed reply counts only when it was seen to its end, and with the highest counts it named.
func TestTallyOfAStream(t *testing.T) {
	const start, stop = "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7,\"output_tokens\":1}}}\n", "data: {\"type\":\"message_stop\"}\n"
	for text, want := range map[string]string{
		start + "data: {\"type\":\"message_delta\",\"usage\":{\"input_tokens\":0,\"output_tokens\":5}}\n" + stop: "7 5 true",
		start: "7 1 false",
		stop:  "0 0 false",
		start + "data: " + strings.Repeat("x", maxReply) + "\n" + stop: "7 1 true",
	} {
		a := tally{stream: true}
		for p := []byte(text); len(p) > 0; p = p[min(len(p), 10_000):] {
			a.add(p[:min(len(p), 10_000)])
		}
		if len(a.buf) > maxReply {
			t.Errorf("%d bytes were kept", len(a.buf))
		}
		if u, known := a.sum(); fmt.Sprint(u.In, u.Out, known) != want {
			t.Errorf("%.80s: %d %d %v, want %s", text, u.In, u.Out, known, want)
		}
	}
	a := tally{}
	a.add([]byte(`{"usage":{"input_tokens":1}}` + strings.Repeat(" ", 100)))
	a.add(make([]byte, maxReply))
	if _, known := a.sum(); known || len(a.buf) > maxReply {
		t.Error("a reply too long to keep counts as known")
	}
	a = tally{broken: true}
	a.add([]byte(`{"usage":{"input_tokens":1}}`))
	if _, known := a.sum(); known {
		t.Error("a reply that was cut counts as known")
	}
}

// More of what must not leave, each hidden one level deeper than the rule for it.
func TestModelRequestRulesHoldInside(t *testing.T) {
	msg := func(block string) string { return `{"messages":[{"role":"user","content":[` + block + `]}]}` }
	deep := func(open, shut string) string { return strings.Repeat(open, 120) + strings.Repeat(shut, 120) }
	var names []string
	for i := range maxKeys + 1 {
		names = append(names, fmt.Sprintf(`"k%d":1`, i))
	}
	url := `{"type":"image","source":{"type":"url","ur":"x"}}`
	for _, body := range []string{
		`{"max_tokens":1,"max_tokens":2}`, msg(`{"type":"text","type":"text"}`), `{"tools":[{"name":"a","name":"b"}]}`, `{"metadata":{"a":1,"a":2}}`,
		`{"metadata":{` + strings.Join(names, ",") + `}}`,
		`{"tools":[{"name":"a","input_schema":` + deep(`{"a":`, `}`)[:len(deep(`{"a":`, `}`))-120] + `1` + strings.Repeat("}", 120) + `}]}`,
		`{"tools":[{"name":"a","input_schema":` + deep(`[`, `]`) + `}]}`, msg(`{"type":"tool_use","input":` + deep(`[`, `]`) + `}`),
		`{"tools":[{"type":"custom_search","name":"b"}]}`, `{"tools":[{"type":"bash_20250124x","name":"b"}]}`,
		`{"system":{"type":"text"}}`, `{"messages":[{"role":"user","content":{"type":"text"}}]}`, `{"system":[` + url + `]}`,
		msg(`{"type":"tool_result","content":[` + url + `]}`), msg(`{"type":"document","source":{"type":"content","content":[` + url + `]}}`),
		msg(`{"type":"document","source":{"type":"text","url":"x"}}`), msg(`{"type":"document","source":7}`), msg(`{"type":"image","source":{"type":"file","data":""}}`), msg(`{"type":"image","file_id":"f"}`),
		msg(`{"type":"tool_addition","tool":{"definition":{"type":"web_search_20260318"}}}`),
		msg(`{"type":"text","cache_control":{"ttl":3600}}`), `{"metadata":{"a":[{"url":"x"}]}}`, msg(`{"type":7}`), `{"max_tokens":"5"}`, `{"max_tokens":1.5}`,
	} {
		if _, err := inspect(strings.NewReader(body), int64(len(body))); err == nil {
			t.Errorf("allowed: %.200s", body)
		}
	}
	body := `{"speed":"fast","service_tier":"x","max_tokens":9,"system":[{"type":"text","text":"a","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","data":"` + strings.Repeat("A", 5000) + `"}}]}]}`
	q, err := inspect(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(len(body)) - 5000 + imageTokens + extraTokens; q.maxInput() != want || !q.cache1h || q.maxTokens != 9 || len(q.fields) != 3 {
		t.Errorf("%d input tokens, want %d; hour %v, max %d, %d fields go on", q.maxInput(), want, q.cache1h, q.maxTokens, len(q.fields))
	}
	if imageTokens < 1600 || extraTokens < 500 {
		t.Error("less than what the provider may count")
	}
}

// Settings that belong to the model that was asked for go on only to that model.
func TestSettingsOfTheModelGoOnToIt(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	var got, version string
	f.up = func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, version = string(b), r.Header.Get("Anthropic-Version")
		_, _ = io.WriteString(w, answer)
	}
	for _, v := range []string{"2024-01-01", "x\ty", ""} {
		q, _ := http.NewRequest("POST", f.url+"/model/v1/messages", strings.NewReader(`{"model":"claude-opus-5-6","max_tokens":5,"temperature":0,"thinking":{"type":"adaptive"},"messages":[]}`))
		q.Header.Set("Authorization", "Bearer "+f.c.Token(1))
		q.Header.Set("Anthropic-Version", v)
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		want := "2023-06-01"
		if v == "2024-01-01" {
			want = v
		}
		if version != want || !strings.Contains(got, `"temperature":0`) || !strings.Contains(got, `"thinking"`) {
			t.Errorf("version %q went on as %q, with %s", v, version, got)
		}
	}
}

// timed notes the deadlines that are set for reading a request and for writing its answer.
type timed struct {
	http.ResponseWriter
	until, write []time.Time
}

func (t *timed) SetWriteDeadline(at time.Time) error { t.write = append(t.write, at); return nil }
func (t *timed) Unwrap() http.ResponseWriter         { return t.ResponseWriter }

func (t *timed) SetReadDeadline(at time.Time) error { t.until = append(t.until, at); return nil }

// A body on disk has no name that would stay after a crash. Its sender has a minute and a second for each MiB, and then the connection is free again.
func TestBodyOnDisk(t *testing.T) {
	s := &Server{lim: newLimits()}
	for size, most := range map[int]time.Duration{10: time.Minute, 5 << 20: 65 * time.Second} {
		w := &timed{ResponseWriter: httptest.NewRecorder()}
		at := time.Now()
		sp, err := s.spool(w, httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", size))), 9<<20)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(sp.Name()); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the file is still there: %v", err)
		}
		if len(w.until) != 2 || w.until[0].Before(at.Add(most)) || w.until[0].After(time.Now().Add(most)) || !w.until[1].IsZero() {
			t.Errorf("%d bytes: read until %v", size, w.until)
		}
		sp.Close()
	}
}

// A worker that does not take its reply holds the call for half a minute, not for as long as it likes.
func TestStalledWorkerIsLeft(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, answer) }))
	defer up.Close()
	s := &Server{Cfg: Config{ModelURL: up.URL}}
	const body = `{"max_tokens":10,"messages":[]}`
	q, err := inspect(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	w := &timed{ResponseWriter: httptest.NewRecorder()}
	at := time.Now()
	if _, known, err := s.send(w, httptest.NewRequest("POST", "/", nil), "/v1/messages", strings.NewReader(body), q, "m"); err != nil || !known {
		t.Fatal(known, err)
	}
	if n := len(w.write); n < 2 || w.write[0].Before(at.Add(workerStall)) || w.write[0].After(time.Now().Add(workerStall)) || !w.write[n-1].IsZero() {
		t.Errorf("written until %v", w.write)
	}
}
