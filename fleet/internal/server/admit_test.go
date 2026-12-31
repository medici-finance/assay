package server

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
)

// Only a live build or review says what it used, and no more than a run can use.
func TestWhoSaysWhatWasUsed(t *testing.T) {
	const run, much = `{"usd":2,"input_tokens":5,"output_tokens":1,"problem":"login"}`, `{"usd":1000.5}`
	for _, c := range []struct {
		what, kind, set, body string
		code                  int
		usd                   float64
	}{
		{"a build", "build", ``, run, 200, 2},
		{"a review", "review", ``, run, 200, 2},
		{"a check", "check", ``, run, 403, 0},
		{"one that is over", "build", `UPDATE attempts SET live=false, outcome='lost', ended_at=now()`, run, 410, 0},
		{"the dearest run", "build", ``, `{"usd":1000}`, 200, 1000},
		{"too much money", "build", ``, much, 400, 0},
		{"too many tokens", "build", ``, `{"input_tokens":1000000001}`, 400, 0},
		{"too many answered", "build", ``, `{"output_tokens":1000000001}`, 400, 0},
	} {
		f, _ := subscribed(t, 1, c.kind)
		if c.set != "" {
			f.exec(c.set)
		}
		code, b := f.do(t.Context(), "POST", "/attempt/usage", f.c.Token(1), strings.NewReader(c.body))
		if usd, _ := f.usd(); code != c.code || usd != c.usd {
			t.Errorf("%s: %d %s, %v USD", c.what, code, b, usd)
		}
		if refused := f.text(`SELECT (refused_at IS NOT NULL)::text FROM control`); refused != fmt.Sprint(c.code == 200 && c.body == run) {
			t.Errorf("%s: the login is refused: %s", c.what, refused)
		}
	}
}

// With a price the tokens of one run of Codex cost no more than the same limit.
func TestOneRunOfCodexHasALimit(t *testing.T) {
	f, _, _, _ := pooled(t, 1, "build", false, &fakes.OpenAI{}) // a million tokens for 2 USD
	for _, u := range []string{`{"input_tokens":900000000}`, `{"input_tokens":1000000}`} {
		if code, b := f.do(t.Context(), "POST", "/attempt/usage", f.c.Token(1), strings.NewReader(u)); code != 200 {
			t.Fatal(code, b)
		}
	}
	if usd, _ := f.usd(); usd != 1002 {
		t.Errorf("%v USD, want 1000 and 2", usd)
	}
}

// Between the first look and the call the attempt may have ended: while the body came, or after the money was booked.
func TestNoModelCallForAnAttemptThatHasEndedMeanwhile(t *testing.T) {
	const over = `UPDATE attempts SET live=false, outcome='lost', ended_at=now() WHERE id=1`
	for _, c := range []struct{ path, end string }{{"/model/v1/messages/count_tokens", over}, {"/model/v1/messages/count_tokens", `UPDATE control SET stopped=true`}, {"/model/v1/messages", ""}} {
		f := setup(t, 1, "build", Config{})
		f.up = func(w http.ResponseWriter, _ *http.Request) {
			t.Errorf("%s: a call went out after %q", c.path, c.end)
			_, _ = io.WriteString(w, `{}`)
		}
		if c.end == "" { // it ends in the very transaction that books the money, so nobody can see it before
			f.exec(`CREATE FUNCTION over() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN ` + over + `; RETURN NEW; END $$`)
			f.exec(`CREATE TRIGGER over AFTER INSERT ON usage FOR EACH ROW EXECUTE FUNCTION over()`)
		}
		r, w := io.Pipe()
		go func() {
			_, _ = io.WriteString(w, `{"max_tokens":1,`)
			if c.end != "" {
				time.Sleep(300 * time.Millisecond) // the first look is over
				f.exec(c.end)
			}
			_, _ = io.WriteString(w, `"messages":[]}`)
			_ = w.Close()
		}()
		if code, b := f.do(t.Context(), "POST", c.path, f.c.Token(1), r); code != 410 {
			t.Errorf("%s after %q: %d %s", c.path, c.end, code, b)
		}
		if usd, open := f.usd(); usd != 0 || open != 0 {
			t.Errorf("%s: %v USD booked, %v held", c.path, usd, open)
		}
	}
}

// One attempt has only so many requests at a time, and those of one sort never keep the heartbeat waiting. Others do not notice.
func TestRequestsOfOneAttemptAreLimited(t *testing.T) {
	f := setup(t, 2, "build", Config{})
	l := f.s.lim
	if n := l.beats.n + l.models.n + l.own.n + l.asks.n; n >= int64(f.db.Config().MaxConns) {
		t.Errorf("one attempt may have %d requests, and the database has %d connections", n, f.db.Config().MaxConns)
	}
	fill := func(g *gate) {
		for range g.n {
			done, err := g.take(t.Context(), 1, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(done)
		}
	}
	try := func(path, token string) int {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		code, _ := f.do(ctx, "POST", path, token, strings.NewReader(`{}`))
		return code
	}
	for _, c := range []struct {
		g    *gate
		path string
	}{{l.own, "/attempt/show"}, {l.models, "/model/v1/messages"}, {l.beats, "/attempt/heartbeat"}} {
		if code := try(c.path, f.c.Token(1)); code == 0 {
			t.Errorf("%s with room: no answer", c.path)
		}
		if fill(c.g); try(c.path, f.c.Token(1)) != 0 {
			t.Errorf("%s: one more than the limit was let in", c.path)
		}
		if code := try(c.path, f.c.Token(2)); code == 0 {
			t.Errorf("%s of another attempt: no answer", c.path)
		}
		if c.g != l.beats {
			if code := try("/attempt/heartbeat", f.c.Token(1)); code != 200 {
				t.Errorf("a heartbeat beside %s: %d", c.path, code)
			}
		}
	}
	g, _ := subscribed(t, 1, "build")
	fillAsks := g.s.lim.asks
	for range fillAsks.n {
		if _, err := fillAsks.take(t.Context(), 1, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if got := g.ask(ctx, 1, loginHost); got != "Too Many Requests: too many connections of this attempt" {
		t.Errorf("a tunnel more than can be opened at a time: %s", got)
	}
}

// greeting is what a TLS client says first.
func greeting(t *testing.T, name string) []byte {
	t.Helper()
	a, b := net.Pipe()
	go func() { _ = tls.Client(a, &tls.Config{ServerName: name, InsecureSkipVerify: true}).Handshake() }()
	defer func() { _ = a.Close(); _ = b.Close() }()
	head := make([]byte, 5)
	if _, err := io.ReadFull(b, head); err != nil {
		t.Fatal(err)
	}
	rest := make([]byte, binary.BigEndian.Uint16(head[3:]))
	if _, err := io.ReadFull(b, rest); err != nil {
		t.Fatal(err)
	}
	return append(head, rest...)
}

// records cuts the greeting into TLS records of n bytes.
func records(b []byte, n int) (out []byte) {
	for part := range slices.Chunk(b[5:], n) {
		out = append(append(out, 22, 3, 1, byte(len(part)>>8), byte(len(part))), part...)
	}
	return out
}

func TestNamesOfAGreeting(t *testing.T) {
	good := greeting(t, "a.example.com")
	long := slices.Clone(good[:9])
	long[6] = 0xff // more than any client sends
	for what, c := range map[string]struct {
		in    []byte
		names string
		fails bool
	}{
		"whole": {good, "a.example.com", false}, "in small records": {records(good, 3), "a.example.com", false}, "without a name": {greeting(t, "10.0.0.1"), "", false},
		"no TLS": {[]byte("GET / HTTP/1.1\r\n\r\n"), "", false}, "another record": {[]byte{21, 3, 1, 0, 2, 1, 0}, "", false}, "another message": {[]byte{22, 3, 1, 0, 4, 2, 0, 0, 0}, "", false},
		"an empty record": {[]byte{22, 3, 1, 0, 0}, "", false}, "nonsense inside": {append([]byte{22, 3, 1, 0, 44, 1, 0, 0, 40}, slices.Repeat([]byte{255}, 40)...), "", false},
		"cut off": {good[:len(good)-1], "", true}, "nothing": {nil, "", true}, "too long": {long, "", true},
	} {
		read, names, err := hello(strings.NewReader(string(c.in)))
		if strings.Join(names, ",") != c.names || (err != nil) != c.fails || !strings.HasPrefix(string(c.in), string(read)) {
			t.Errorf("%s: %q %v, read %d of %d", what, names, err, len(read), len(c.in))
		}
	}
	for n := range len(good) { // whatever stands there, it does not break off
		_ = serverNames(good[9:max(9, n)])
	}
}

// A tunnel carries a connection to the server that it was opened for, however the client cuts its greeting, and to no other name.
func TestTunnelIsForTheServerItWasOpenedFor(t *testing.T) {
	f, _ := subscribed(t, 1, "build")
	for what, c := range map[string]struct {
		say   []byte
		piece int
		pass  bool
	}{
		"its own name": {greeting(t, "api.anthropic.com"), 5000, true}, "in pieces": {greeting(t, "api.anthropic.com"), 100, true}, "in other letters": {greeting(t, "API.Anthropic.com"), 5000, true},
		"in many records": {records(greeting(t, "api.anthropic.com"), 20), 5000, true}, "no name": {greeting(t, "10.0.0.1"), 5000, true},
		"another name": {greeting(t, "other.example.com"), 5000, false}, "another name in pieces": {records(greeting(t, "other.example.com"), 20), 100, false},
		"a name below it": {greeting(t, "x.api.anthropic.com"), 5000, false},
	} {
		conn, r, code := f.connect(f.c.ModelToken(1), loginHost)
		if code != 200 {
			t.Fatal(what, code)
		}
		for part := range slices.Chunk(c.say, c.piece) {
			_, _ = conn.Write(part)
			time.Sleep(time.Millisecond)
		}
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		back := make([]byte, len(c.say)) // the stand-in sends back what it hears
		n, err := io.ReadFull(r, back)
		if c.pass && (err != nil || !slices.Equal(back, c.say)) || !c.pass && n > 0 {
			t.Errorf("%s: %d of %d bytes came back, %v", what, n, len(c.say), err)
		}
		if c.pass {
			_, _ = io.WriteString(conn, "more\n")
			if s, err := r.ReadString('\n'); s != "more\n" {
				t.Errorf("%s: then %q %v", what, s, err)
			}
		}
	}
}
