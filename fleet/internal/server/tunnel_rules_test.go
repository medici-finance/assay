package server

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// ask lets the tunnel answer itself, for what a real connection would have to wait for.
func (f *fix) ask(ctx context.Context, attempt int64, to string) string {
	f.t.Helper()
	r := httptest.NewRequest(http.MethodConnect, "/", nil).WithContext(ctx)
	r.Host = to
	if attempt > 0 {
		r.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("fleet:"+f.c.ModelToken(attempt))))
	}
	w := httptest.NewRecorder()
	f.s.tunnel(w, r)
	return http.StatusText(w.Code) + w.Header().Get("Proxy-Authenticate") + ": " + strings.TrimSpace(w.Body.String())
}

// Claude Code sends its token only when it is asked for one, and says to the person what the answer says.
func TestAnswersOfTheTunnel(t *testing.T) {
	f, _ := subscribed(t, 2, "build")
	var to []string
	f.s.Cfg.Dial = func(_ context.Context, network, addr string) (net.Conn, error) {
		to = append(to, network+" "+addr)
		return nil, errors.New("no route")
	}
	is := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	ctx := t.Context()
	is("no token", f.ask(ctx, 0, "api.anthropic.com:443"), `Proxy Authentication RequiredBasic realm="fleet": model token needed`)
	is("another address", f.ask(ctx, 1, "github.com:443"), "Forbidden: this address is not open to workers")
	is("not reached", f.ask(ctx, 1, "api.anthropic.com:443"), "Bad Gateway: Anthropic cannot be reached")
	is("dialed", strings.Join(to, ","), "tcp api.anthropic.com:443")

	// Each attempt has 32 connections. One more waits for a place.
	var free []func()
	for range 32 {
		done, err := f.s.lim.tunnels.take(ctx, 1, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		free = append(free, done)
	}
	soon, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	is("one too many", f.ask(soon, 1, "api.anthropic.com:443"), "Too Many Requests: too many connections of this attempt")
	is("another attempt", f.ask(ctx, 2, "api.anthropic.com:443"), "Bad Gateway: Anthropic cannot be reached")
	free[0]()
	for range 2 { // a place that was used is free again
		is("a free place", f.ask(ctx, 1, "api.anthropic.com:443"), "Bad Gateway: Anthropic cannot be reached")
	}
	f.exec(`UPDATE attempts SET kind='check'`)
	is("a check", f.ask(ctx, 2, "api.anthropic.com:443"), "Forbidden: checks run without a model")
}

// When one side hangs up, the other is told. A tunnel also ends when this controller hears of a stop, and with its attempt.
func TestBothEndsOfTheTunnelHangUp(t *testing.T) {
	for what, end := range map[string]func(f *fix, worker, anthropic net.Conn){
		"the worker":    func(_ *fix, worker, _ net.Conn) { _ = worker.Close() },
		"Anthropic":     func(_ *fix, _, anthropic net.Conn) { _ = anthropic.Close() },
		"a halt":        func(f *fix, _, _ net.Conn) { f.c.Halt(true) },
		"a lost record": func(f *fix, _, _ net.Conn) { f.exec(`DELETE FROM attempts`) },
	} {
		f, _ := subscribed(t, 1, "build")
		there := make(chan net.Conn, 1)
		f.s.Cfg.Dial = func(context.Context, string, string) (net.Conn, error) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return nil, err
			}
			defer func() { _ = l.Close() }()
			c, err := net.Dial("tcp", l.Addr().String())
			if err != nil {
				return nil, err
			}
			far, err := l.Accept()
			there <- far
			return c, err
		}
		worker, _, code := f.connect(f.c.ModelToken(1), loginHost)
		if code != 200 {
			t.Fatal(what, code)
		}
		anthropic := <-there
		end(f, worker, anthropic)
		for who, c := range map[string]net.Conn{"the worker": worker, "Anthropic": anthropic} {
			if who == what {
				continue
			}
			_ = c.SetReadDeadline(time.Now().Add(4 * tunnelLook)) // at the next look, not when the lease is over
			if _, err := c.Read(make([]byte, 1)); err != io.EOF {
				t.Errorf("%s ended it, and %s reads %v", what, who, err)
			}
		}
		_ = anthropic.Close()
	}
}

// While the database gives no answer nobody can say whether there is a stop: the tunnel outlives that for as long as a worker may, counted
// from the last answer.
func TestTunnelWithoutADatabase(t *testing.T) {
	t.Parallel()
	f, _ := subscribed(t, 1, "build")
	c, r, code := f.connect(f.c.ModelToken(1), loginHost)
	if code != 200 {
		t.Fatal(code)
	}
	silent := func() func() {
		tx, err := f.db.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(context.Background(), `SET LOCAL idle_in_transaction_session_timeout=0; LOCK TABLE attempts IN ACCESS EXCLUSIVE MODE`); err != nil {
			t.Fatal(err)
		}
		return func() { _ = tx.Rollback(context.Background()) }
	}
	speak := silent()
	time.Sleep(5500 * time.Millisecond) // one look and its limit
	speak()
	time.Sleep(2 * tunnelLook)
	answered := time.Now()
	defer silent()()
	_ = c.SetReadDeadline(answered.Add(3 * api.MaxLease))
	if _, err := r.ReadByte(); err != io.EOF || time.Since(answered) < api.MaxLease-tunnelLook-time.Second {
		t.Errorf("%v after %s", err, time.Since(answered))
	}
}
