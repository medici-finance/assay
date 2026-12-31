package forgereads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var errBusy = errors.New("busy")

// locks stands for the host's advisory locks: one holder per file, whoever asks.
type locks struct {
	mu   sync.Mutex
	held map[string]*os.File
}

func (l *locks) try(f *os.File) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.held[f.Name()]; h != nil && h != f {
		return errBusy
	}
	l.held[f.Name()] = f
	return nil
}

func (l *locks) unlock(f *os.File) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held[f.Name()] == f {
		delete(l.held, f.Name())
	}
	return nil
}

// forge answers like GitHub where it matters here: a validator is good for the token it was given
// to and no other.
type forge struct {
	*httptest.Server
	mu      sync.Mutex
	version map[string]int
	log     []string // "METHOD path status token"
	busy    atomic.Int32
	delay   time.Duration
	answer  func(w http.ResponseWriter, r *http.Request) bool // true = done
}

func newForge(t testing.TB) *forge {
	f := &forge{version: map[string]int{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "token ")
		f.mu.Lock()
		delay, answer, v := f.delay, f.answer, f.version[r.URL.Path]
		f.mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		f.busy.Add(1)
		defer f.busy.Add(-1)
		status := &statusWriter{ResponseWriter: w, code: 200}
		defer func() {
			f.mu.Lock()
			f.log = append(f.log, fmt.Sprintf("%s %s %d %s", r.Method, r.URL.Path, status.code, token))
			f.mu.Unlock()
		}()
		time.Sleep(delay)
		if answer != nil && answer(status, r) {
			return
		}
		status.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/graphql" {
			fmt.Fprintf(status, `{"data":{"v":%d,"asked":%q}}`, v, body)
			return
		}
		tag := fmt.Sprintf(`"%s-%d-%s"`, r.URL.Path, v, token)
		status.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			status.WriteHeader(304)
			return
		}
		fmt.Fprintf(status, `{"path":%q,"v":%d}`, r.URL.Path, v)
	}))
	t.Cleanup(f.Close)
	return f
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

func (f *forge) set(fn func()) { f.mu.Lock(); defer f.mu.Unlock(); fn() }

// sent returns the log and starts it over.
func (f *forge) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	l := f.log
	f.log = nil
	return l
}

type host struct {
	t     testing.TB
	root  string
	locks *locks
	forge *forge
}

func newHost(t testing.TB) *host {
	return &host{t: t, root: filepath.Join(t.TempDir(), "cache"), locks: &locks{held: map[string]*os.File{}}, forge: newForge(t)}
}

// program is one process of the host, with its token.
type program struct {
	h     *host
	p     *Process
	c     *http.Client
	token string
}

func (h *host) program(token string, shared bool) *program {
	p := NewProcess()
	if !p.ok {
		h.t.Skip("no host clock here: answers are never joined")
	}
	p.SetShared(shared)
	settle()
	rt := New(Options{Next: http.DefaultTransport, Root: func() (string, error) { return h.root, nil },
		// "app1-new" is a token of the admission "app1"; a token without a dash is not known.
		Identity: func(token string) string {
			id, _, known := strings.Cut(token, "-")
			return map[bool]string{true: id}[known]
		},
		TryLock: h.locks.try, Unlock: h.locks.unlock, IsBusy: func(err error) bool { return errors.Is(err, errBusy) }, Process: p})
	return &program{h: h, p: p, token: token, c: &http.Client{Transport: rt, Timeout: 20 * time.Second}}
}

// settle lets a coarse host clock move on.
func settle() {
	if runtime.GOOS == "windows" {
		time.Sleep(40 * time.Millisecond)
	}
}

func (p *program) do(method, path, body string) (int, string, error) {
	return p.with(context.Background(), method, path, body)
}

func (p *program) with(ctx context.Context, method, path, body string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, method, p.h.forge.URL+path, strings.NewReader(body))
	if err != nil {
		p.h.t.Error(err)
		return 0, "", err
	}
	req.Header.Set("Authorization", "token "+p.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := p.c.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw), err
}

func (p *program) get(path string) string {
	p.h.t.Helper()
	code, body, err := p.do("GET", path, "")
	if err != nil || code != 200 {
		p.h.t.Errorf("GET %s: %d %q %v", path, code, body, err)
	}
	return body
}

func (h *host) wantSent(what string, n int) {
	h.t.Helper()
	if got := h.forge.sent(); len(got) != n {
		h.t.Fatalf("%s: %d requests, want %d: %v", what, len(got), n, got)
	}
}

const pull = "/repos/o/r/pulls/1"

func snapshot(owner string) string {
	return `{"query":"query($owner:String!){x}","variables":{"owner":"` + owner + `","name":"r"}}`
}

// Ten programs asking the same at once cost what one costs, whatever validators are worth.
func TestTenProgramsCostOne(t *testing.T) {
	for _, tokens := range [][]string{{"app1-a"}, {"app1-a", "app1-b"}} {
		h := newHost(t)
		h.forge.set(func() { h.forge.delay = 30 * time.Millisecond })
		run := func(n int) {
			var ps []*program
			for i := range n {
				ps = append(ps, h.program(tokens[i%len(tokens)], true))
			}
			settle()
			var wg sync.WaitGroup
			for _, p := range ps {
				wg.Go(func() {
					if code, body, err := p.do("POST", "/graphql", snapshot("o")); code != 200 || err != nil {
						t.Error(code, body, err)
					}
					for i := range 5 {
						p.get(fmt.Sprintf("/repos/o/r/pulls/%d/files", i))
						p.get(fmt.Sprintf("/repos/o/r/pulls/%d/reviews", i))
					}
				})
			}
			wg.Wait()
			var sum Counters
			for _, p := range ps {
				c := p.p.Counters()
				if c.Lookup != c.Hit+c.Miss {
					t.Errorf("counters do not add up: %+v", c)
				}
				sum.Hit, sum.Miss, sum.WaitShared = sum.Hit+c.Hit, sum.Miss+c.Miss, sum.WaitShared+c.WaitShared
			}
			if sum.Miss != 11 || sum.Hit != int64(11*(n-1)) || n > 1 && sum.WaitShared == 0 {
				t.Errorf("n=%d: %+v", n, sum)
			}
		}
		run(1)
		h.wantSent("one, cold", 11)
		run(10)
		h.wantSent("ten, again", 11)
	}
}

func TestOnlyAnswersFetchedAfterStart(t *testing.T) {
	h := newHost(t)
	early := h.program("app1-a", true)
	h.program("app1-a", true).get(pull)
	h.wantSent("first", 1)
	late := h.program("app1-a", true)
	if early.get(pull); early.p.Counters().Hit != 1 {
		t.Error("a program that was up before the fetch did not join it")
	}
	h.wantSent("joined", 0)
	h.forge.set(func() { h.forge.version[pull] = 1 })
	if got := late.get(pull); !strings.Contains(got, `"v":1`) {
		t.Errorf("a program started after the fetch took it: %s", got)
	}
	h.wantSent("asked", 1)
}

func TestSecondReadGoesToTheForge(t *testing.T) {
	h := newHost(t)
	a, b := h.program("app1-a", true), h.program("app1-a", true)
	a.get(pull)
	b.get(pull)
	h.wantSent("joined", 1)
	for range 2 {
		b.get(pull)
		if got := h.forge.sent(); len(got) != 1 || !strings.Contains(got[0], " 304 ") {
			t.Fatalf("a repeat was not asked of the forge: %v", got)
		}
	}
	// Not even when another program has fetched it since.
	for _, p := range []*program{a, b} {
		p.get(pull)
		h.wantSent("a repeat after another's read", 1)
	}
}

func TestLiveProgramsAlwaysAsk(t *testing.T) {
	h := newHost(t)
	live := h.program("app1-a", false)
	h.program("app1-a", true).get(pull)
	h.forge.sent()
	live.get(pull)
	if got := h.forge.sent(); len(got) != 1 || !strings.Contains(got[0], " 304 ") {
		t.Fatalf("a live program did not ask: %v", got)
	}
	// One that wrote is live from then on.
	other, writer := h.program("app1-a", true), h.program("app1-a", true)
	if _, _, err := writer.do("PATCH", "/repos/o/other/pulls/9", "{}"); err != nil {
		t.Fatal(err)
	}
	other.get(pull)
	h.forge.sent()
	writer.get(pull)
	h.wantSent("after its own write", 1)
}

func TestAdmissionsNeverShare(t *testing.T) {
	for _, tc := range []struct{ one, two string }{{"app1-a", "app2-a"}, {"unknown1", "unknown2"}, {"app1-a", "unknown1"}} {
		h := newHost(t)
		a, b := h.program(tc.one, true), h.program(tc.two, true)
		a.get(pull)
		h.forge.sent()
		b.get(pull)
		if got := h.forge.sent(); len(got) != 1 || !strings.Contains(got[0], " 200 ") {
			t.Errorf("%s was served or revalidated what %s read: %v", tc.two, tc.one, got)
		}
	}
}

// A validator is never sent with another token, and each token keeps its own while the body stands.
func TestValidatorStaysWithItsToken(t *testing.T) {
	h := newHost(t)
	var seen []string
	h.forge.set(func() {
		h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "token ")
			if inm := r.Header.Get("If-None-Match"); inm != "" && !strings.HasSuffix(inm, `-`+token+`"`) {
				seen = append(seen, token+" sent "+inm)
			}
			return false
		}
	})
	read := func(token, want string) {
		t.Helper()
		h.program(token, true).get(pull)
		if got := h.forge.sent(); len(got) != 1 || !strings.Contains(got[0], " "+want+" ") {
			t.Fatalf("%s: %v, want one %s", token, got, want)
		}
	}
	read("app1-a", "200")
	read("app1-b", "200")
	read("app1-a", "304")
	read("app1-b", "304")
	h.forge.set(func() { h.forge.version[pull] = 1 })
	read("app1-a", "200")
	read("app1-b", "200")
	read("app1-a", "304")
	// A body that comes back as it was is not the one stored meanwhile, though a token remembers it.
	h.forge.set(func() { h.forge.version[pull] = 2 })
	read("app1-a", "200")
	h.forge.set(func() { h.forge.version[pull] = 1 })
	if got := h.program("app1-b", true).get(pull); !strings.Contains(got, `"v":1`) {
		t.Errorf("a validator confirmed another body: %s", got)
	}
	if len(seen) > 0 {
		t.Errorf("validators crossed tokens: %v", seen)
	}
	_ = filepath.WalkDir(h.root, func(path string, d os.DirEntry, err error) error {
		if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "token app1") || strings.Contains(path, "app1") {
			t.Errorf("%s names a credential", path)
		}
		return nil
	})
}

func TestWritesInvalidate(t *testing.T) {
	for name, write := range map[string][3]string{
		"rest":                 {"POST", "/repos/O/R/issues/1/labels", `{}`},
		"graphql mutation":     {"POST", "/graphql", `{"query":"mutation($id:ID!){x}","variables":{"id":"n"}}`},
		"unreadable graphql":   {"POST", "/graphql", `nonsense`},
		"write that failed":    {"POST", "/repos/o/r/fails", `{}`},
		"mutation after query": {"POST", "/graphql", `{"query":"query A{x} mutation B{y}"}`},
		"fragment, mutation":   {"POST", "/graphql", `{"query":"fragment F on T{a} mutation B{y{...F}}"}`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			h.forge.set(func() {
				h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
					if strings.HasSuffix(r.URL.Path, "/fails") {
						w.WriteHeader(502)
						return true
					}
					return false
				}
			})
			b := h.program("app2-a", true)
			h.program("app2-a", true).get(pull)
			h.program("app2-a", true).get("/repos/o/elsewhere/pulls/1")
			if _, _, err := h.program("app1-a", false).do(write[0], write[1], write[2]); err != nil {
				t.Fatal(err)
			}
			h.forge.sent()
			b.get(pull)
			h.wantSent("an answer from before the write", 1)
			if strings.HasPrefix(write[1], "/repos/") {
				b.get("/repos/o/elsewhere/pulls/1")
				h.wantSent("another repository's", 0)
			}
		})
	}
}

// Files from before a push must not be paired with a head from after it.
func TestReadsOfOneProgramStayInOrder(t *testing.T) {
	list := "/repos/o/r/pulls"
	for _, first := range []string{list, pull} {
		h := newHost(t)
		a, b := h.program("app1-a", true), h.program("app1-a", true)
		a.get(files)
		h.forge.set(func() { h.forge.version[first], h.forge.version[files] = 1, 1 })
		if got := b.get(first); !strings.Contains(got, `"v":1`) {
			t.Fatal(got)
		}
		if got := b.get(files); !strings.Contains(got, `"v":1`) {
			t.Errorf("after %s: %s is from before it", first, got)
		}
	}
}

func TestWaitLeavesTimeToRead(t *testing.T) {
	h := newHost(t)
	b := h.program("app1-a", true)
	release := make(chan struct{})
	var n atomic.Int32
	h.forge.set(func() {
		h.forge.answer = func(http.ResponseWriter, *http.Request) bool {
			if n.Add(1) == 1 {
				<-release
			}
			return false
		}
	})
	done := make(chan struct{})
	go func() { h.program("app1-a", true).get(pull); close(done) }()
	for n.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	began := time.Now()
	code, _, err := b.with(ctx, "GET", pull, "")
	if took := time.Since(began); code != 200 || err != nil || took > 900*time.Millisecond {
		t.Errorf("behind a stuck read: %d %v after %v", code, err, took)
	}
	if c := b.p.Counters(); c.WaitAbandon != 1 || c.Miss != 1 {
		t.Errorf("counters %+v", c)
	}
	// A caller that gives up is let go at once.
	d := h.program("app1-a", true)
	h.locks.try(must(os.OpenFile(filepath.Join(h.root, "http", "o__r", "x"), os.O_CREATE, 0o600)))
	ctx2, cancel2 := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel2)
	began = time.Now()
	if _, _, err := d.with(ctx2, "GET", pull, ""); !errors.Is(err, context.Canceled) || time.Since(began) > 500*time.Millisecond {
		t.Errorf("cancelled wait: %v after %v", err, time.Since(began))
	}
	close(release)
	<-done
}

func must(f *os.File, err error) *os.File {
	if err != nil {
		panic(err)
	}
	return f
}

func TestFailureIsSharedOnceAndNeverEmpty(t *testing.T) {
	gql := snapshot("o")
	for name, tc := range map[string]struct {
		code   int
		header map[string]string
		body   string
		query  bool
	}{
		"primary limit":   {code: 403, header: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "99999999999"}, body: `{"message":"API rate limit exceeded"}`},
		"secondary limit": {code: 403, body: `{"message":"You have exceeded a secondary rate limit"}`},
		"429":             {code: 429, header: map[string]string{"Retry-After": "60"}, body: `{}`},
		"graphql limit":   {code: 200, body: `{"data":null,"errors":[{"type":"RATE_LIMITED","message":"m"}]}`, query: true},
		"outage":          {code: 502, body: `{"message":"bad gateway"}`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			h.forge.set(func() {
				h.forge.delay = 50 * time.Millisecond
				h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
					for k, v := range tc.header {
						w.Header().Set(k, v)
					}
					w.WriteHeader(tc.code)
					io.WriteString(w, tc.body)
					return true
				}
			})
			ask := func(p *program) {
				t.Helper()
				method, path, body := "GET", pull, ""
				if tc.query {
					method, path, body = "POST", "/graphql", gql
				}
				if code, got, err := p.do(method, path, body); code != tc.code || got != tc.body || err != nil {
					t.Errorf("got %d %q %v", code, got, err)
				}
			}
			var ps []*program
			for range 10 {
				ps = append(ps, h.program("app1-a", true))
			}
			late := h.program("app1-a", true)
			settle()
			round := func() {
				var wg sync.WaitGroup
				for _, p := range ps {
					wg.Go(func() { ask(p) })
				}
				wg.Wait()
			}
			round()
			h.wantSent("ten that wait", 1)
			round() // each tries again: one asks for all of them
			h.wantSent("ten that try again", 1)
			// The failure is over: whoever asks now, this question or another, finds out itself.
			ask(late)
			h.wantSent("one that did not wait", 1)
			if code, _, err := ps[3].do("GET", "/repos/o/r/pulls/2", ""); code != tc.code || err != nil {
				t.Error(code, err)
			}
			h.wantSent("another question", 1)
			live := h.program("app1-a", false)
			ask(live)
			h.wantSent("a live program", 1)
		})
	}
}

func TestConnectionFailureIsShared(t *testing.T) {
	h := newHost(t)
	a, b := h.program("app1-a", true), h.program("app1-a", true)
	in := make(chan bool, 10)
	h.forge.set(func() {
		h.forge.answer = func(http.ResponseWriter, *http.Request) bool {
			in <- true
			for b.p.Counters().Lookup == 0 {
				time.Sleep(time.Millisecond)
			}
			time.Sleep(20 * time.Millisecond)
			panic(http.ErrAbortHandler)
		}
	})
	one, two := make(chan error, 1), make(chan error, 1)
	go func() { _, _, err := a.do("GET", pull, ""); one <- err }()
	<-in
	_, _, err := b.do("GET", pull, "")
	two <- err
	if one, two := <-one, <-two; one == nil || two == nil || one.Error() != two.Error() || b.p.Counters().WaitFailed != 1 {
		t.Errorf("%v / %v %+v", one, two, b.p.Counters())
	}
}

// GitHub limits one request for a moment (a secondary limit), and everything else is healthy: a
// command fails nothing it would not have failed alone, in the same run or beside it.
func TestOneLimitedReadFailsNoOther(t *testing.T) {
	h := newHost(t)
	var once atomic.Bool
	h.forge.set(func() {
		h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method != "GET" || once.Swap(true) {
				return false
			}
			w.WriteHeader(403)
			io.WriteString(w, `{"message":"You have exceeded a secondary rate limit"}`)
			return true
		}
	})
	a, b := h.program("app1-a", true), h.program("app1-a", true)
	if code, _, _ := a.do("GET", pull, ""); code != 403 {
		t.Fatal(code)
	}
	for _, p := range []*program{b, a} {
		p.get(pull + "/files")
		p.get(pull)
		if code, body, err := p.do("POST", "/graphql", snapshot("o")); code != 200 || err != nil {
			t.Errorf("GraphQL is not limited: %d %q %v", code, body, err)
		}
	}
}

// Two reads of one program for the same answer, at the same time: the first one's failure is its own.
func TestFailureStaysOneReadsInAProgram(t *testing.T) {
	h := newHost(t)
	a := h.program("app1-a", true)
	in, release := make(chan bool, 10), make(chan bool)
	var n atomic.Int32
	h.forge.set(func() {
		h.forge.answer = func(w http.ResponseWriter, _ *http.Request) bool {
			if n.Add(1) > 1 {
				return false
			}
			in <- true
			<-release
			w.WriteHeader(502)
			return true
		}
	})
	first := make(chan int)
	go func() { code, _, _ := a.do("GET", pull, ""); first <- code }()
	<-in
	go func() {
		for a.p.Counters().Lookup < 2 {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
		close(release)
	}()
	a.get(pull)
	if code := <-first; code != 502 {
		t.Error(code)
	}
}

// Those who wait take the failure of the read they wait for, not of one beside it.
func TestFailureBesideTheOneWaitedFor(t *testing.T) {
	h := newHost(t)
	a, b, live := h.program("app1-a", true), h.program("app1-a", true), h.program("app1-a", false)
	in, release := make(chan bool), make(chan bool)
	var n atomic.Int32
	h.forge.set(func() {
		h.forge.answer = func(w http.ResponseWriter, _ *http.Request) bool {
			if n.Add(1) == 1 {
				in <- true
				<-release
				return false
			}
			w.WriteHeader(502)
			return true
		}
	})
	done := make(chan string)
	go func() { done <- a.get(pull) }()
	<-in
	go func() { done <- b.get(pull) }()
	for b.p.Counters().Lookup == 0 {
		time.Sleep(time.Millisecond)
	}
	if code, _, _ := live.do("GET", pull, ""); code != 502 {
		t.Error(code)
	}
	time.Sleep(60 * time.Millisecond) // time enough to look at what the live one left
	close(release)
	if one, two := <-done, <-done; one != two {
		t.Errorf("%q / %q", one, two)
	}
	h.wantSent("the one waited for and the live one", 2)
}

// What is not shared does not make those who wait ask one after another.
func TestUnsharedAnswersAreNotQueuedFor(t *testing.T) {
	big := `"` + strings.Repeat("x", BodyMax) + `"`
	for name, answer := range map[string]func(http.ResponseWriter){
		"404":     func(w http.ResponseWriter) { w.WriteHeader(404); io.WriteString(w, `{}`) },
		"big":     func(w http.ResponseWriter) { io.WriteString(w, big) },
		"invalid": func(w http.ResponseWriter) { io.WriteString(w, `{"half":`) },
		"empty":   func(http.ResponseWriter) {},
		"graphql": func(w http.ResponseWriter) {
			io.WriteString(w, `{"data":{"x":null},"errors":[{"type":"NOT_FOUND"}]}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			var most atomic.Int32
			h.forge.set(func() {
				h.forge.delay = 100 * time.Millisecond
				h.forge.answer = func(w http.ResponseWriter, _ *http.Request) bool {
					most.Store(max(most.Load(), h.forge.busy.Load()))
					answer(w)
					return true
				}
			})
			var ps []*program
			for range 8 {
				ps = append(ps, h.program("app1-a", true))
			}
			settle()
			var wg sync.WaitGroup
			for _, p := range ps {
				wg.Go(func() {
					method, path, ask := "GET", pull, ""
					if name == "graphql" {
						method, path, ask = "POST", "/graphql", snapshot("o")
					}
					if _, body, err := p.do(method, path, ask); err != nil || name == "big" && body != big {
						t.Error(len(body), err)
					}
				})
			}
			wg.Wait()
			if most.Load() < 4 {
				t.Errorf("at most %d asked at once", most.Load())
			}
			h.wantSent("each for itself", 8)
		})
	}
}

func TestCutOffBodyFailsAndIsNotStored(t *testing.T) {
	h := newHost(t)
	h.forge.set(func() {
		h.forge.answer = func(w http.ResponseWriter, _ *http.Request) bool {
			w.Header().Set("Content-Length", "100")
			w.Header().Set("ETag", `"x"`)
			io.WriteString(w, `[]`)
			return true
		}
	})
	a, b := h.program("app1-a", true), h.program("app1-a", true)
	for _, p := range []*program{a, b} {
		if _, body, err := p.do("GET", pull, ""); err == nil {
			t.Errorf("a cut-off body was served whole: %q", body)
		}
	}
	h.wantSent("both", 2)
}

func TestDamagedFilesAreMisses(t *testing.T) {
	damage := map[string]func(string, []byte) []byte{
		"half":       func(_ string, b []byte) []byte { return b[:len(b)-3] },
		"first line": func(_ string, b []byte) []byte { return b[:20] },
		"empty":      func(string, []byte) []byte { return nil },
		"body":       func(_ string, b []byte) []byte { b[len(b)-2] ^= 1; return b },
		"other":      func(_ string, b []byte) []byte { return []byte(strings.Replace(string(b), "pulls/1", "pulls/2", 1)) },
		"old shape": func(_ string, b []byte) []byte {
			return []byte(strings.Replace(string(b), `"schema":2`, `"schema":1`, 1))
		},
	}
	for name, hurt := range damage {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			b := h.program("app1-a", true)
			h.program("app1-a", true).get(pull)
			n := 0
			files, _ := filepath.Glob(filepath.Join(h.root, "http", "*", "*"+restSuffix))
			for _, f := range files {
				raw, err := os.ReadFile(f)
				if err != nil || os.WriteFile(f, hurt(f, raw), 0o600) != nil {
					t.Fatal(err)
				}
				n++
			}
			h.forge.sent()
			want := fmt.Sprintf(`{"path":%q,"v":0}`, pull)
			if got := b.get(pull); got != want || n != 1 {
				t.Errorf("%q from %d files", got, n)
			}
			if got := h.forge.sent(); len(got) != 1 || !strings.Contains(got[0], " 200 ") {
				t.Errorf("not a full read: %v", got)
			}
		})
	}
	t.Run("log of writes", func(t *testing.T) {
		h := newHost(t)
		b, w := h.program("app1-a", true), h.program("app1-a", false)
		w.do("POST", pull, "{}")
		h.program("app1-a", true).get(pull)
		logs, _ := filepath.Glob(filepath.Join(h.root, "writes", "[0-9a-f]*"))
		for _, f := range logs {
			_ = os.WriteFile(f, []byte("12"), 0o600)
		}
		h.forge.sent()
		b.get(pull)
		h.wantSent("with an unreadable log", 1)
	})
}

func TestFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	h := newHost(t)
	h.program("app1-a", false).get("/repos/o/live/pulls/1") // one that waits for nobody makes its own directory
	p := h.program("app1-a", true)
	p.get(pull)
	p.do("POST", pull, "{}")
	n := 0
	_ = filepath.WalkDir(h.root, func(path string, d os.DirEntry, err error) error {
		fi, _ := d.Info()
		n++
		if fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v", path, fi.Mode())
		}
		return nil
	})
	if n < 6 {
		t.Errorf("only %d files", n)
	}
}

type closeWatch struct {
	io.ReadCloser
	closed *bool
}

func (c closeWatch) Close() error { *c.closed = true; return c.ReadCloser.Close() }

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Observers under the layer finish a request's record when its body is closed.
func TestCallerClosesTheBody(t *testing.T) {
	h := newHost(t)
	p := h.program("app1-a", true)
	closed := false
	p.c.Transport.(*Transport).o.Next = roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if err == nil {
			resp.Body = closeWatch{resp.Body, &closed}
		}
		return resp, err
	})
	req, _ := http.NewRequest("POST", h.forge.URL+"/graphql", strings.NewReader(snapshot("o")))
	req.Header.Set("Authorization", "token app1-a")
	resp, err := p.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err != nil || closed {
		t.Error("closed before its caller did", err)
	}
	if resp.Body.Close(); !closed {
		t.Error("never closed")
	}
}

func TestWritesOnly(t *testing.T) {
	h := newHost(t)
	b, w := h.program("app1-a", true), h.program("person", false)
	w.c.Transport.(*Transport).o.WritesOnly = true
	h.program("app1-a", true).get(pull)
	h.forge.sent()
	w.get(pull)
	w.get(pull)
	if got := h.forge.sent(); len(got) != 2 || !strings.Contains(got[1], " 200 ") || w.p.Counters() != (Counters{}) {
		t.Errorf("a read was touched: %v", got)
	}
	w.do("PUT", pull+"/merge", "{}")
	h.forge.sent()
	b.get(pull)
	h.wantSent("after a write nobody else saw", 1)
}

// What has no credential, brings its own conditions or asks for a part is none of this layer's.
func TestPassesOn(t *testing.T) {
	h := newHost(t)
	p := h.program("app1-a", true)
	for _, header := range []string{"Range", "If-None-Match", "no credential"} {
		req, _ := http.NewRequest("GET", h.forge.URL+pull, nil)
		req.Header.Set("Authorization", "token app1-a")
		if req.Header.Set(header, "x"); header == "no credential" {
			req.Header = http.Header{}
		}
		resp, err := p.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if c := p.p.Counters(); c != (Counters{}) {
		t.Errorf("%+v", c)
	}
	if _, err := os.Stat(h.root); !errors.Is(err, os.ErrNotExist) {
		t.Error("something was stored")
	}
}

func TestPrune(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "http", "o__r")
	now := time.Now()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, age := range map[string]time.Duration{"new.r": 0, "week.r": 6 * 24 * time.Hour, "old.r": 8 * 24 * time.Hour, "old.json": 8 * 24 * time.Hour,
		"new.q": 0, "old.q": 2 * time.Hour, "day.r.lock": 24 * time.Hour, "old.q.lock": 2 * time.Hour, "old.r.out": 2 * time.Hour} {
		p := filepath.Join(dir, name)
		if os.WriteFile(p, nil, 0o600) != nil || os.Chtimes(p, now.Add(-age), now.Add(-age)) != nil {
			t.Fatal(name)
		}
	}
	mark := filepath.Join(root, ".pruned") // left by a clock that ran ahead
	if os.WriteFile(mark, nil, 0o600) != nil || os.Chtimes(mark, now.Add(time.Hour), now.Add(time.Hour)) != nil {
		t.Fatal(mark)
	}
	Prune(root, now)
	var left []string
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		left = append(left, f.Name())
	}
	if got := strings.Join(left, " "); got != "day.r.lock new.q new.r week.r" {
		t.Error(got)
	}
}

func TestNoDirectoryNoClock(t *testing.T) {
	h := newHost(t)
	p := h.program("app1-a", true)
	p.c.Transport.(*Transport).o.Root = func() (string, error) { return "", errors.New("none") }
	p.get(pull)
	p.get(pull)
	h.wantSent("without a directory", 2)
	// Without a clock answers are kept for their validators and never joined.
	a, b := h.program("app1-a", true), h.program("app1-a", true)
	a.p.ok, b.p.ok = false, false
	a.get(pull)
	b.get(pull)
	if got := h.forge.sent(); len(got) != 2 || !strings.Contains(got[1], " 304 ") {
		t.Error(got)
	}
}

// The same with real programs: the clock, the start and the files are what they share.
func TestRealPrograms(t *testing.T) {
	if url := os.Getenv("FORGEREADS_TEST_URL"); url != "" {
		h := &host{t: t, root: os.Getenv("FORGEREADS_TEST_ROOT"), locks: &locks{held: map[string]*os.File{}}, forge: &forge{Server: &httptest.Server{URL: url}}}
		p := h.program("app1-"+os.Getenv("FORGEREADS_TEST_TOKEN"), true)
		p.p, p.c.Transport.(*Transport).p = Current, Current
		Current.SetShared(true)
		// Locks between programs are the desk kit's; here a file made exclusively stands for one.
		tr := p.c.Transport.(*Transport)
		tr.o.TryLock = func(f *os.File) error {
			g, err := os.OpenFile(f.Name()+".x", os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return errBusy
			}
			return g.Close()
		}
		tr.o.Unlock = func(f *os.File) error { return os.Remove(f.Name() + ".x") }
		gate := os.Getenv("FORGEREADS_TEST_GATE")
		if err := os.WriteFile(filepath.Join(gate, fmt.Sprint("up", os.Getpid())), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(gate, "go")); err == nil {
				break
			}
		}
		p.do("POST", "/graphql", snapshot("o"))
		for i := range 20 {
			p.get(fmt.Sprintf("/repos/o/r/pulls/%d/files", i))
		}
		return
	}
	h := newHost(t)
	h.forge.set(func() { h.forge.delay = 10 * time.Millisecond })
	for _, n := range []int{1, 10} {
		var cmds []*exec.Cmd
		gate := t.TempDir()
		for i := range n {
			c := exec.Command(os.Args[0], "-test.run=^TestRealPrograms$")
			c.Env = append(os.Environ(), "FORGEREADS_TEST_URL="+h.forge.URL, "FORGEREADS_TEST_ROOT="+h.root, "FORGEREADS_TEST_GATE="+gate, fmt.Sprintf("FORGEREADS_TEST_TOKEN=n%d-%d", n, i%2))
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			cmds = append(cmds, c)
		}
		for up := 0; up < n; time.Sleep(5 * time.Millisecond) { // all are up before any reads
			files, _ := filepath.Glob(filepath.Join(gate, "up*"))
			up = len(files)
		}
		if err := os.WriteFile(filepath.Join(gate, "go"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, c := range cmds {
			if err := c.Wait(); err != nil {
				t.Error(err)
			}
		}
		h.wantSent(fmt.Sprintf("%d programs", n), 21)
	}
}
