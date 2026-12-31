package server

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

const plan = "the-owners-login"

// subscribed is a fleet on a subscription, and a stand-in for Anthropic that sends back what it hears.
func subscribed(t *testing.T, n int, kind string) (*fix, func() []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); _ = c.Close() }()
		}
	}()
	dialed := make(chan string, 100)
	f := setup(t, n, kind, Config{Login: plan, OperatorToken: "op", Dial: func(ctx context.Context, _, addr string) (net.Conn, error) {
		dialed <- addr
		return (&net.Dialer{}).DialContext(ctx, "tcp", l.Addr().String())
	}})
	return f, func() (all []string) {
		for len(dialed) > 0 {
			all = append(all, <-dialed)
		}
		return all
	}
}

// connect asks for a tunnel.
func (f *fix) connect(token, to string) (net.Conn, *bufio.Reader, int) {
	f.t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(f.url, "http://"))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = c.Close() })
	_, _ = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\n\r\n", to, to, base64.StdEncoding.EncodeToString([]byte("fleet:"+token)))
	r := bufio.NewReader(c)
	resp, err := http.ReadResponse(r, &http.Request{Method: http.MethodConnect})
	if err != nil {
		f.t.Fatal(err)
	}
	return c, r, resp.StatusCode
}

func TestTunnelLeadsToAnthropicOnly(t *testing.T) {
	f, dialed := subscribed(t, 1, "build")
	mine := f.c.ModelToken(1)
	for _, to := range []string{"api.anthropic.com:80", "api.anthropic.com", "claude.ai:443", "API.anthropic.com.evil.invalid:443", "github.com:443", "127.0.0.1:5432", "169.254.169.254:80"} {
		if _, _, code := f.connect(mine, to); code != 403 {
			t.Errorf("%s: %d", to, code)
		}
	}
	for _, tok := range []string{"", "1", "op", plan, f.c.Token(1), mine + "0", mine[:len(mine)-1]} {
		if _, _, code := f.connect(tok, loginHost); code != 407 {
			t.Errorf("token %.6q: %d", tok, code)
		}
	}
	if _, _, code := f.connect(f.c.ModelToken(99), loginHost); code != 410 {
		t.Errorf("an attempt that does not exist: %d", code)
	}
	if d := dialed(); len(d) != 0 {
		t.Errorf("dialed %q", d)
	}
	c, r, code := f.connect(mine, loginHost)
	_, _ = io.WriteString(c, "hello\n")
	if s, err := r.ReadString('\n'); code != 200 || s != "hello\n" || err != nil {
		t.Errorf("%d %q %v", code, s, err)
	}
	if d := dialed(); len(d) != 1 || d[0] != loginHost {
		t.Errorf("dialed %q", d)
	}
}

// An open tunnel is cut by a stop, and when its attempt is over.
func TestTunnelIsCut(t *testing.T) {
	for name, end := range map[string]string{"stop": `UPDATE control SET stopped=true`, "replaced": `UPDATE attempts SET live=false, ended_at=now(), outcome='lost'`} {
		f, _ := subscribed(t, 1, "review")
		c, r, code := f.connect(f.c.ModelToken(1), loginHost)
		if code != 200 {
			t.Fatal(name, code)
		}
		f.exec(end)
		from := time.Now()
		_ = c.SetReadDeadline(from.Add(10 * time.Second))
		if _, err := r.ReadByte(); err != io.EOF || time.Since(from) > 2*tunnelLook {
			t.Errorf("%s: %v after %s", name, err, time.Since(from))
		}
		if _, _, code := f.connect(f.c.ModelToken(1), loginHost); code != 410 {
			t.Errorf("%s: a new one: %d", name, code)
		}
	}
}

// A stop that comes while Anthropic is still being dialled leaves no tunnel open.
func TestTunnelIsNotOpenedAfterAStop(t *testing.T) {
	for name, end := range map[string]string{"stop": `UPDATE control SET stopped=true`, "replaced": `UPDATE attempts SET live=false, ended_at=now(), outcome='lost'`, "halt": ``} {
		f, _ := subscribed(t, 1, "build")
		dial := f.s.Cfg.Dial
		f.s.Cfg.Dial = func(ctx context.Context, n, addr string) (net.Conn, error) {
			if f.exec(end); name == "halt" { // this controller knows of a stop that it cannot read
				f.c.Halt(true)
			}
			return dial(ctx, n, addr)
		}
		c, r, code := f.connect(f.c.ModelToken(1), loginHost)
		_ = c.SetReadDeadline(time.Now().Add(tunnelLook / 2))
		if rest, _ := io.ReadAll(r); code != 410 || strings.Contains(string(rest), "established") {
			t.Errorf("%s: %d, then %q", name, code, rest)
		}
	}
}

// The login goes to builds and reviews. A check never sees it, and cannot use the tunnel.
func TestLoginIsForThoseThatNeedIt(t *testing.T) {
	for _, kind := range []string{"build", "review", "check"} {
		f, dialed := subscribed(t, 1, kind)
		main := seed(t, f, "refs/heads/main", "main")
		f.exec(`UPDATE attempts SET subject=$1`, main)
		f.exec(`UPDATE jobs SET built=true, base_sha=$1`, main)
		code, b := f.do(t.Context(), "GET", "/attempt", f.c.Token(1), nil)
		_, _, open := f.connect(f.c.ModelToken(1), loginHost)
		if may := kind != "check"; code != 200 || strings.Contains(b, plan) != may || strings.Contains(b, `"budget_usd":1000`) != may || (open == 200) != may || (len(dialed()) == 1) != may {
			t.Errorf("%s: %d, tunnel %d: %s", kind, code, open, b)
		}
		if code, b := f.do(t.Context(), "GET", "/api/state", "op", nil); code != 200 || strings.Contains(b, plan) || !strings.Contains(b, `"plan" : {"on" : true`) {
			t.Errorf("board: %d %.300s", code, b)
		}
	}
	g, _ := subscribed(t, 1, "review")
	main := seed(t, g, "refs/heads/main", "main")
	g.exec(`UPDATE attempts SET subject=$1`, main)
	g.exec(`UPDATE jobs SET built=true, base_sha=$1`, main)
	g.exec(`ALTER TABLE usage RENAME TO away`)
	if code, b := g.do(t.Context(), "GET", "/attempt", g.c.Token(1), nil); code == 200 {
		t.Errorf("nobody knows what is left of the day, and the work begins: %s", b)
	}
	f := setup(t, 1, "build", Config{})
	if _, _, code := f.connect(f.c.ModelToken(1), loginHost); code != 403 {
		t.Errorf("a fleet with a key has a tunnel: %d", code)
	}
	if code, _ := f.do(t.Context(), "POST", "/attempt/usage", f.c.Token(1), strings.NewReader(`{"usd":1}`)); code != 403 {
		t.Errorf("a fleet with a key lets its workers say what they cost: %d", code)
	}
}

func TestUseOfThePlanIsCounted(t *testing.T) {
	f, _ := subscribed(t, 1, "build")
	up := false
	f.up = func(http.ResponseWriter, *http.Request) { up = true }
	if code, b := f.call(1, `{"max_tokens":1,"messages":[]}`); code != 403 || up {
		t.Errorf("the login was used outside Claude Code: %d %s", code, b)
	}
	use := func(body string) (int, string) {
		return f.do(t.Context(), "POST", "/attempt/usage", f.c.Token(1), strings.NewReader(body))
	}
	for _, bad := range []string{`{"usd":-1}`, `{"usd":1e9}`, `{"usd":1,"input_tokens":-1}`, `{"usd":1,"output_tokens":-1}`, `{"usd":1,"problem":"other"}`} {
		if code, b := use(bad); code != 400 || strings.Contains(b, "{") {
			t.Error(bad, code, b)
		}
	}
	if code, _ := use(`{"usd":1,"job":3}`); code != 409 {
		t.Errorf("an unknown word: %d", code)
	}
	if spent, _ := f.usd(); spent != 0 {
		t.Errorf("%v from refused reports", spent)
	}
	f.exec(`UPDATE control SET daily_usd_cap=20`)
	if code, b := use(`{"usd":12.5,"input_tokens":10,"output_tokens":2,"problem":"limit"}`); code != 200 || strings.TrimSpace(b) != `{"usd":7.5}` {
		t.Errorf("%d %s", code, b)
	}
	var row string
	if err := f.db.QueryRow(t.Context(), `SELECT concat_ws(' ',job_id,attempt_id,model,input_tokens,output_tokens,usd) FROM usage`).Scan(&row); err != nil || row != "1 1 claude-opus-5-6 10 2 12.5" {
		t.Errorf("%s %v", row, err)
	}
	if _, b := f.do(t.Context(), "GET", "/api/state", "op", nil); !strings.Contains(b, `"note" : "The subscription's usage limit is reached.`) {
		t.Errorf("the board does not tell: %.300s", b)
	}
	if spent, _ := f.usd(); spent != 12.5 || f.s.PlanNote() != "The subscription's usage limit is reached. Work goes on by itself when the plan allows it again." {
		t.Errorf("%v, %q", spent, f.s.PlanNote())
	}
	if _, b := use(`{"usd":9,"problem":"login"}`); strings.TrimSpace(b) != `{"usd":0}` || !strings.Contains(f.s.PlanNote(), "claude setup-token, and store it with: install.sh --renew CLAUDE_CODE_OAUTH_TOKEN") {
		t.Errorf("%s, %q", b, f.s.PlanNote())
	}
	marks := func() (s string) {
		if err := f.db.QueryRow(t.Context(), `SELECT concat(refused_at IS NOT NULL, a.refused) FROM control, attempts a WHERE a.id=1`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if m := marks(); m != "tt" {
		t.Errorf("after a refusal: %s", m)
	}
	if _, _ = use(`{"usd":0}`); f.s.PlanNote() != "" {
		t.Errorf("still %q", f.s.PlanNote())
	}
	if m := marks(); m != "ft" {
		t.Errorf("after a run that went well: %s", m)
	}
	// Yesterday's use is not today's, and a run without a price still counts.
	f.exec(`UPDATE usage SET at=at-interval '1 day'`)
	if _, b := use(`{"input_tokens":3}`); strings.TrimSpace(b) != `{"usd":20}` {
		t.Error(b)
	}
	if err := f.db.QueryRow(t.Context(), `SELECT count(*)||' '||max(input_tokens) FROM usage WHERE usd=0`).Scan(&row); err != nil || row != "1 3" {
		t.Errorf("%s %v", row, err)
	}
	f.s.C.Cfg.Model = ""
	if _, _ = use(`{"usd":1}`); f.db.QueryRow(t.Context(), `SELECT model FROM usage ORDER BY id DESC LIMIT 1`).Scan(&row) != nil || row != defaultModel {
		t.Errorf("model %q", row)
	}
	f.exec(`DELETE FROM usage`)
	f.exec(`DELETE FROM attempts`)
	if code, _ := use(`{"usd":1}`); code == 200 {
		t.Error("the use of an attempt that is gone")
	}
}
