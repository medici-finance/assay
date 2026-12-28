//go:build unix

package worker

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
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
