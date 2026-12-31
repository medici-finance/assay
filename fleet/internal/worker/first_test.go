//go:build unix

package worker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// hang is a frozen controller.
func hang(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

// A worker that no controller answers cannot know of a stop. It ends soon, with an exit code of its own, whether controllers are gone,
// frozen or in trouble.
func TestAWorkerWithoutAControllerEndsSoon(t *testing.T) {
	for what, answer := range map[string]http.HandlerFunc{
		"frozen":     hang,
		"in trouble": status(503),
		"gone":       nil,
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			c := newController(t, "check")
			if answer == nil {
				_ = c.srv.Listener.Close()
			} else {
				c.srv.Config.Handler = answer
			}
			at := time.Now()
			c.wait(c.start(), api.ExitAlone)
			if d := time.Since(at); d < api.FirstContact/2 || d > api.FirstContact+8*time.Second { // slow machines start processes slowly
				t.Errorf("it ended after %s", d)
			}
		})
	}
}

// One controller is frozen: the first question hangs, and the next one reaches the other. A worker that has been told to stop asks no more.
func TestFirstContactAsksAgain(t *testing.T) {
	w, at := answers(t, hang, func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("{}")) })
	w.cfg.Beat, w.cfg.FirstWait = 20*time.Millisecond, time.Minute
	asked, err := w.firstContact(t.Context())
	if err != nil || len(*at) != 2 || time.Since(asked) > time.Second+time.Since((*at)[1]) || asked.After((*at)[1]) {
		t.Errorf("%v after %d requests; the lease runs from %s ago", err, len(*at), time.Since(asked))
	}
	for what, answer := range map[string]http.HandlerFunc{"stop": func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte(`{"stop":true}`)) }, "gone": status(410)} {
		w, at := answers(t, answer)
		w.cfg.Beat, w.cfg.FirstWait = 20*time.Millisecond, time.Minute
		var why error
		w.over = func(err error) { why = err }
		if _, err := w.firstContact(t.Context()); !errors.Is(err, ErrStopped) || !errors.Is(why, ErrStopped) || len(*at) != 1 {
			t.Errorf("%s: %v, %v after %d requests", what, err, why, len(*at))
		}
	}
}

// The limit holds also while a question is on its way, so that a frozen controller makes nobody look longer.
func TestFirstContactIsNotLonger(t *testing.T) {
	w, _ := answers(t, hang)
	w.cfg.Beat, w.cfg.FirstWait = 20*time.Millisecond, 100*time.Millisecond
	at := time.Now()
	if _, err := w.firstContact(t.Context()); !errors.Is(err, ErrAlone) || time.Since(at) >= api.FirstTry {
		t.Errorf("after %s: %v", time.Since(at), err)
	}
}

// A worker whose pod is deleted before a controller answered does not go on asking.
func TestFirstContactEndsWithThePod(t *testing.T) {
	w, asked := answers(t, status(503))
	w.cfg.Beat, w.cfg.FirstWait = 20*time.Millisecond, 20*time.Second
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	at := time.Now()
	if _, err := w.firstContact(ctx); err == nil || errors.Is(err, ErrAlone) || time.Since(at) > 10*time.Second {
		t.Errorf("after %s: %v", time.Since(at), err)
	}
	if len(*asked) > 12 { // every 10 to 20 ms
		t.Errorf("it asked %d times in a tenth of a second", len(*asked))
	}
}

// After a heartbeat that failed the next one goes over a new connection: a kept one may lead to the same controller.
func TestFailedHeartbeatLeavesItsConnection(t *testing.T) {
	var from []string
	say := func(code int) func(http.ResponseWriter, *http.Request) {
		return func(rw http.ResponseWriter, r *http.Request) {
			from = append(from, r.RemoteAddr)
			rw.WriteHeader(code)
			_, _ = rw.Write([]byte("{}"))
		}
	}
	w, _ := answers(t, say(200), say(503), say(200))
	for range 3 {
		_, _ = w.beat(t.Context(), "/attempt/heartbeat", time.Minute)
	}
	if len(from) != 3 || from[0] != from[1] || from[1] == from[2] {
		t.Errorf("connections: %v", from)
	}
}

// Whatever went wrong last, a worker whose attempt is over says that it was stopped, and that is no result.
func TestEndOfTheAttemptIsNoFailure(t *testing.T) {
	lost := errors.New("connection lost")
	life, over := context.WithCancelCause(t.Context())
	if err := stopCause(life, lost); err != lost {
		t.Errorf("while it lives: %v", err)
	}
	over(errors.New("the pod is being deleted"))
	if err := stopCause(life, lost); !errors.Is(err, ErrStopped) || exitCode(err) != ExitStopped {
		t.Errorf("after its end: %v", err)
	}
}

// A worker that still waits for its job hears of a stop too.
func TestAStopReachesAWorkerWithoutAJob(t *testing.T) {
	c := newController(t, "check")
	asked := make(chan struct{})
	c.srv.Config.Handler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/attempt" {
			close(asked)
			hang(rw, r)
		}
		select {
		case <-asked:
			_, _ = rw.Write([]byte(`{"stop":true}`))
		default:
			_, _ = rw.Write([]byte(`{}`))
		}
	})
	at := time.Now()
	c.wait(c.start(), ExitStopped)
	if d := time.Since(at); d > api.MaxLease {
		t.Errorf("it ended after %s", d)
	}
}

// A command that will not end when it is asked to is ended.
func TestNoCommandCanRefuseToEnd(t *testing.T) {
	w := inside(t, newController(t, "build"))
	at := time.Now()
	if _, err := w.sh(t.Context(), `trap "" TERM INT HUP; sleep 30`, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(at); d > 20*time.Second {
		t.Errorf("it went on for %s", d)
	}
}

// A heartbeat that hangs is one lost try, not the end of the lease: the next one, on a new connection, can still bring the news. And a pause
// between two of them never goes beyond the lease.
func TestNoHeartbeatIsWaitedForTooLong(t *testing.T) {
	stops := func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte(`{"stop":true}`)) }
	for what, c := range map[string]struct {
		list        []func(http.ResponseWriter, *http.Request)
		beat, lease time.Duration
		asked       int
		end         time.Duration
	}{
		"hangs": {[]func(http.ResponseWriter, *http.Request){hang, stops}, 20 * time.Millisecond, 30 * time.Second, 2, api.BeatLimit + 5*time.Second},
		"short": {[]func(http.ResponseWriter, *http.Request){hang}, 20 * time.Millisecond, time.Second, 1, 4 * time.Second},
		"pause": {[]func(http.ResponseWriter, *http.Request){status(503)}, 20 * time.Second, time.Second, 1, 10 * time.Second},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			w, at := answers(t, c.list...)
			w.cfg.Beat = c.beat
			w.lease.Store(int64(c.lease))
			var why error
			w.over = func(err error) { why = err }
			begin := time.Now()
			w.heartbeat(t.Context(), begin)
			if d := time.Since(begin); len(*at) != c.asked || d > c.end || !errors.Is(why, ErrStopped) {
				t.Errorf("after %s and %d requests: %v", d, len(*at), why)
			}
		})
	}
}

// A pod that is deleted while its work runs has been stopped, not failed.
func TestADeletedPodHasBeenStopped(t *testing.T) {
	early := newController(t, "check")
	asked := make(chan struct{}, 100)
	early.srv.Config.Handler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { asked <- struct{}{}; hang(rw, r) })
	e := early.start()
	<-asked
	_ = e.Process.Signal(syscall.SIGTERM)
	early.wait(e, ExitStopped)

	// The same for a stop that comes before the job is known.
	jobless := newController(t, "check")
	jobless.srv.Config.Handler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/attempt" {
			jobless.mu.Lock()
			jobless.heartbeat = func() (int, string) { return 200, `{"stop":true}` }
			jobless.mu.Unlock()
			rw.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		jobless.ServeHTTP(rw, r)
	})
	jobless.wait(jobless.start(), ExitStopped)

	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", sleepers)}
	cmd := c.start()
	c.awaitStarted()
	_ = cmd.Process.Signal(syscall.SIGTERM)
	c.wait(cmd, ExitStopped)
	if c.sleeping() != 0 || len(c.results) != 0 {
		t.Errorf("%d children, %d results", c.sleeping(), len(c.results))
	}
}

// The token goes to the address that it is for, whatever proxy the image names and wherever an answer points.
func TestTheTokenGoesNowhereElse(t *testing.T) {
	h := newClient()
	if tr, is := h.Transport.(*http.Transport); !is || tr.Proxy != nil || h.CheckRedirect == nil || !errors.Is(h.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Errorf("%+v", h)
	}
}

// Each answer that gets through begins the lease anew.
func TestAnAnswerRenewsTheLease(t *testing.T) {
	begin := time.Now()
	w, _ := answers(t, func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(rw, `{"stop":%v}`, time.Since(begin) > 3*time.Second)
	})
	w.cfg.Beat = 20 * time.Millisecond
	w.lease.Store(int64(2 * time.Second))
	var why error
	w.over = func(err error) { why = err }
	w.heartbeat(t.Context(), begin)
	if why == nil || why.Error() != "attempt is over: stop" {
		t.Errorf("after %s: %v", time.Since(begin), why)
	}
}

// How often and how long a worker tries, when nobody says anything else.
func TestTimesOfAWorker(t *testing.T) {
	c := Config{URL: "http://a//"}
	c.defaults()
	if want := (Config{URL: "http://a", Dir: "/work", Beat: api.Beat, Checkpoint: 2 * time.Minute, Backoff: 500 * time.Millisecond, FirstWait: api.FirstContact, StartWait: 2 * time.Minute, RowTimeout: 10 * time.Minute}); c != want {
		t.Errorf("%+v, want %+v", c, want)
	}
}

// Whatever the worker logs from its first line on, its own token is not in it.
func TestAWorkerHidesItsTokenFirst(t *testing.T) {
	const own = "plain-words-that-no-pattern-knows"
	if err := Run(t.Context(), Config{Token: own}); err == nil {
		t.Fatal("it ran without an address")
	}
	if got := redact.String("say " + own); strings.Contains(got, own) {
		t.Error(got)
	}
}

// A refusal is passed on with its text.
func TestARefusalSaysWhy(t *testing.T) {
	w, _ := answers(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(422)
		_, _ = rw.Write([]byte("no such thing"))
	})
	if _, err := w.call(t.Context(), "POST", "/x", "", nil, time.Minute); err == nil || err.Error() != "HTTP 422: no such thing" {
		t.Error(err)
	}
}

// A program that writes much to one of its outputs is not held up because the other says nothing.
func TestBothOutputsAreReadAtOnce(t *testing.T) {
	w := inside(t, newController(t, "check"))
	r, err := w.procs.run(t.Context(), command{dir: w.repo, env: w.childEnv(), apart: true, timeout: 20 * time.Second,
		argv: []string{"bash", "-c", "head -c 300000 /dev/zero | tr '\\0' e >&2; echo out"}})
	if err != nil || r.timedOut || string(r.stdout) != "out\n" || !strings.HasSuffix(string(r.stderr), "eee") {
		t.Errorf("%+v %v", r.timedOut, err)
	}
}

// The pauses grow, but not without end: when the controller is back, the worker is soon back too.
func TestPausesHaveALongest(t *testing.T) {
	list := slices.Repeat([]func(http.ResponseWriter, *http.Request){status(500)}, 15)
	w, at := answers(t, append(list, status(200))...)
	w.cfg.Backoff = time.Millisecond
	begin := time.Now()
	err := w.retry(t.Context(), func() error {
		_, err := w.call(t.Context(), "POST", "/x", "", nil, time.Minute)
		return err
	})
	if err != nil || len(*at) != 16 || time.Since(begin) > 7*time.Second { // half a second; without a longest, 16 to 32
		t.Errorf("%v after %d tries and %s", err, len(*at), time.Since(begin))
	}
}

// What is kept of a long output is its end, or its start and its end, as text that is whole.
func TestWhatIsKeptOfALongOutput(t *testing.T) {
	for n, want := range map[int]string{9: "abcäef", 3: "ef", 4: "äef", 2: "ef"} {
		if got := lastBytes([]byte("abcäef"), n); got != want {
			t.Errorf("the last %d: %q, want %q", n, got, want)
		}
	}
	if a, b := tail("abcäef", 7), tail("abcäef", 3); a != "abcäef" || b != "…ef" {
		t.Errorf("for a message: %q, %q", a, b)
	}
	for text, want := range map[string]string{"123456789": "123456789", "1234567890": "123\n[… 1 bytes left out …]\n567890", "12ä4567890": "12\n[… 2 bytes left out …]\n567890"} {
		if got := middleOut([]byte(text), 9); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

// Whose a link is, not whose the file is that it points to: it is the link that is deleted.
func TestWhoseALinkIs(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root to give a link away")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := errors.Join(os.Symlink("/", link), os.Lchown(link, 65534, 65534)); err != nil {
		t.Fatal(err)
	}
	if ownedByMe(link) || !ownedByMe("/") {
		t.Error("the link counts as this user's")
	}
}

// A controller that is slow to prepare a job is waited for: it makes commits again, or loads saved work.
func TestASlowControllerIsWaitedFor(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "true")}
	asked := map[string]int{}
	c.srv.Config.Handler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/attempt" || r.URL.Path == "/attempt/result" {
			asked[r.URL.Path]++
			time.Sleep(time.Second)
		}
		c.ServeHTTP(rw, r)
	})
	if r := c.finish(); r.Outcome != "ok" || asked["/attempt"] != 1 || asked["/attempt/result"] != 1 {
		t.Errorf("%+v after requests %v", r, asked)
	}
}

// A pause ends with what it is a part of: a worker whose pod is deleted before a controller answered ends at once.
func TestAPauseEndsWithItsContext(t *testing.T) {
	ctx, end := context.WithCancel(t.Context())
	time.AfterFunc(10*time.Millisecond, end)
	ended := make(chan struct{})
	go func() { sleep(ctx, time.Hour); close(ended) }()
	select {
	case <-ended:
	case <-time.After(time.Minute):
		t.Error("it goes on")
	}
}

// The lease counts from the first question. A controller that answered once and never again holds a worker no longer than that.
func TestTheFirstAnswerIsNoLongerLease(t *testing.T) {
	c := newController(t, "check")
	c.spec.LeaseSecs = 4
	c.spec.Checks = []api.Check{ck("1", sleepers)}
	asked := 0
	c.heartbeat = func() (int, string) {
		if asked++; asked > 1 {
			return 502, ""
		}
		return 200, `{"stop":false}`
	}
	at := time.Now()
	c.wait(c.start(), ExitStopped)
	if d := time.Since(at); d > 30*time.Second || c.sleeping() != 0 {
		t.Errorf("after %s: %d children", d, c.sleeping())
	}
}
