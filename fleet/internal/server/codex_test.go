package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/testprog"
	workerside "github.com/medici-finance/assay/fleet/internal/worker"
)

// noted keeps what the controller logs, and who was dialled.
type noted struct {
	mu     sync.Mutex
	log    bytes.Buffer
	dialed []string
}

func (n *noted) Write(p []byte) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.log.Write(p)
}

func (n *noted) all() (string, []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.log.String(), slices.Clone(n.dialed)
}

// pooled is a fleet with a pool of logins, whose attempts have the logins a1, a2, ... already. With key they are API keys.
func pooled(t *testing.T, n int, kind string, key bool, ai *fakes.OpenAI) (*fix, *fakes.Bao, *noted, string) {
	t.Helper()
	addr, ca, stop, err := ai.Serve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	b, err := fakes.NewBao(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	seen := &noted{}
	f := setup(t, n, kind, Config{OperatorToken: "op", Dial: func(ctx context.Context, _, to string) (net.Conn, error) {
		seen.mu.Lock()
		seen.dialed = append(seen.dialed, to)
		seen.mu.Unlock()
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}})
	f.c.Log = slog.New(slog.NewTextHandler(seen, nil))
	f.s.Log = f.c.Log
	if f.c.Pool, err = bao.New(b.Config()); err != nil {
		t.Fatal(err)
	}
	f.c.Cfg.Model = "a-model"
	if err := f.s.Cfg.SetCodex("a-model", `{"a-model":{"in":2,"out":10,"cache_read":0.5}}`, 0); err != nil {
		t.Fatal(err)
	}
	var uid string
	if err := f.db.QueryRow(t.Context(), `SELECT fleet_uid FROM control`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n && kind != "check"; i++ {
		name, auth, sort := fmt.Sprintf("a%d", i), "", codex.ChatGPT
		if auth = ai.ChatGPT(name); key {
			auth, sort = ai.Key(name), codex.Key
		}
		if err := b.Put(name, auth, fmt.Sprintf("assay-fleet %s attempt %d save 0", uid, i)); err != nil {
			t.Fatal(err)
		}
		f.exec(`INSERT INTO logins (name,kind,holder,marked,version) VALUES ($1,$2,$3,true,1)`, name, sort, i)
	}
	return f, b, seen, ca
}

func TestTunnelOfCodexLeadsWhereItsLoginBelongs(t *testing.T) {
	for _, key := range []bool{false, true} {
		f, _, seen, _ := pooled(t, 1, "review", key, &fakes.OpenAI{})
		for _, to := range []string{"chatgpt.com:443", "auth.openai.com:443", "api.openai.com:443", "api.anthropic.com:443", "chatgpt.com:80", "chatgpt.com", "x.chatgpt.com:443", "github.com:443", "127.0.0.1:5432"} {
			want := 403
			if key && to == "api.openai.com:443" || !key && (to == "chatgpt.com:443" || to == "auth.openai.com:443") {
				want = 200
			}
			if _, _, code := f.connect(f.c.ModelToken(1), to); code != want {
				t.Errorf("key %v, %s: %d, want %d", key, to, code, want)
			}
		}
		f.exec(`UPDATE logins SET marked=false`)
		for _, to := range codex.Hosts(codex.Key) {
			if _, _, code := f.connect(f.c.ModelToken(1), to); code != 403 {
				t.Errorf("without a reservation, %s: %d", to, code)
			}
		}
		_, d := seen.all()
		if want := map[bool]int{true: 1, false: 2}[key]; len(d) != want {
			t.Errorf("dialled %q", d)
		}
	}
	f, _, _, _ := pooled(t, 1, "check", false, &fakes.OpenAI{})
	main := commitFiles(t, f, map[string]string{"a": "b"})
	f.exec(`UPDATE attempts SET subject=$1`, main)
	f.exec(`UPDATE jobs SET base_sha=$1, built=true`, main)
	if _, _, code := f.connect(f.c.ModelToken(1), "chatgpt.com:443"); code != 403 {
		t.Error("a check:", code)
	}
	if code, body := f.do(t.Context(), "GET", "/attempt", f.c.Token(1), nil); code != 200 || strings.Contains(body, `"codex"`) {
		t.Error("the job of a check:", code, body)
	}
}

func TestUseAndTroubleOfCodex(t *testing.T) {
	f, _, _, _ := pooled(t, 3, "build", false, &fakes.OpenAI{})
	tell := func(id int64, body string) (int, string) {
		return f.do(t.Context(), "POST", "/attempt/usage", f.c.Token(id), strings.NewReader(body))
	}
	code, body := tell(1, `{"input_tokens":1000000,"cached_tokens":400000,"output_tokens":100000}`)
	if usd, _ := f.usd(); code != 200 || usd < 2.3999 || usd > 2.4001 { // 0.6*2 + 0.4*0.5 + 0.1*10
		t.Errorf("%d %s: %v", code, body, usd)
	}
	for _, bad := range []string{`{"input_tokens":1,"cached_tokens":2}`, `{"input_tokens":-1}`, `{"problem":"strange"}`} {
		if code, _ := tell(1, bad); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	f.exec(`UPDATE control SET daily_usd_cap=2`)
	var left api.Left
	if _, body = tell(1, `{"input_tokens":1}`); json.Unmarshal([]byte(body), &left) != nil || !left.Over {
		t.Errorf("the day is over: %s", body)
	}
	until := time.Now().Add(2 * time.Hour).Unix()
	_, _ = tell(2, fmt.Sprintf(`{"problem":"limit","until":%d,"why":"limit"}`, until))
	_, _ = tell(3, `{"problem":"login","why":"dead"}`)
	if got := f.text(`SELECT string_agg(name||' '||state||' '||coalesce(extract(epoch from until)::bigint::text,''),', ' ORDER BY name) FROM logins`); got != fmt.Sprintf("a1 ok , a2 resting %d, a3 refused ", until) {
		t.Error(got)
	}
	if got := f.text(`SELECT string_agg(refused::text,',' ORDER BY id) FROM attempts`); got != "false,true,true" {
		t.Error("costs the job:", got)
	}
	if f.text(`SELECT coalesce(refused_at::text,'') FROM control`) != "" {
		t.Error("one bad login holds up the others")
	}
	// Without a price nothing is guessed.
	f.s.Cfg.Prices, f.c.Cfg.CodexRuns = nil, 5
	before, _ := f.usd()
	left = api.Left{}
	if _, body = tell(1, `{"input_tokens":1000,"output_tokens":7}`); json.Unmarshal([]byte(body), &left) != nil || left.Over {
		t.Errorf("without a price: %s", body)
	}
	if after, _ := f.usd(); after != before || f.text(`SELECT output_tokens::text FROM usage ORDER BY id DESC LIMIT 1`) != "7" {
		t.Error("a price was made up, or the tokens are not there")
	}
}

func TestSettingsOfThePriceOfCodex(t *testing.T) {
	for _, c := range []struct {
		model, prices string
		runs          int
		want          string
	}{
		{"m", `{"m":{"in":1,"out":2}}`, 0, ""}, {"m", ``, 3, ""}, {"", ``, 3, ""},
		{"m", ``, 0, "no price is known for model m"}, {"", ``, 0, "CODEX_RUNS_PER_DAY is not set"}, {"m", `{"m":{"in":1,"out":2}}`, 3, "leave CODEX_RUNS_PER_DAY empty"},
		{"m", `{"m":{"in":1}}`, 0, "no price is known"}, {"m", `{`, 1, "MODEL_PRICES"}, {"claude-opus-5-6", ``, 0, "no price is known"},
	} {
		if err := new(Config).SetCodex(c.model, c.prices, c.runs); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// Only the attempt that has a login may change it, and nobody can read one but that worker.
func TestWhoMayTouchALogin(t *testing.T) {
	ai := &fakes.OpenAI{}
	f, b, seen, _ := pooled(t, 2, "build", false, ai)
	first := b.Get("a1").Auth
	renewed, err := ai.Renew(first)
	if err != nil {
		t.Fatal(err)
	}
	save := func(token, n, body string) int {
		code, _ := f.do(t.Context(), "POST", "/attempt/login?n="+n, token, strings.NewReader(body))
		return code
	}
	for what, c := range map[string]struct {
		token, n, body string
		want           int
	}{"another's attempt": {f.c.Token(2), "1", renewed, 422}, "a model token": {f.c.ModelToken(1), "1", renewed, 401}, "no number": {f.c.Token(1), "", renewed, 400},
		"no login": {f.c.Token(1), "1", "x", 422}, "far too long": {f.c.Token(1), "1", strings.Repeat("x", 300<<10), 422}, "the owner": {"op", "1", renewed, 401}} {
		if code := save(c.token, c.n, c.body); code != c.want {
			t.Errorf("%s: %d, want %d", what, code, c.want)
		}
	}
	if b.Get("a1").Auth != first {
		t.Fatal("it was changed")
	}
	if code := save(f.c.Token(1), "1", renewed); code != 200 || b.Get("a1").Auth != renewed {
		t.Error("the renewed one:", code)
	}
	for _, path := range []string{"/api/state", "/api/codex", "/api/jobs/1"} {
		code, body := f.do(t.Context(), "GET", path, "op", nil)
		if code != 200 {
			t.Errorf("%s: %d %s", path, code, body)
		}
		if holds(t, body, first, renewed) || strings.Contains(body, "example.invalid") || strings.Contains(body, "acct-") {
			t.Errorf("%s tells of the login", path)
		}
		if path == "/api/state" && !strings.Contains(strings.ReplaceAll(body, " ", ""), `"runs_today":2,`) {
			t.Errorf("%s does not count the two builds: %s", path, body)
		}
		if path != "/api/jobs/1" && !strings.Contains(body, `"a1"`) {
			t.Errorf("%s does not name it: %s", path, body)
		}
	}
	if code, _ := f.do(t.Context(), "GET", "/api/codex", f.c.Token(1), nil); code != 401 {
		t.Error("a worker sees the pool:", code)
	}
	if told, _ := seen.all(); holds(t, told, first, renewed) {
		t.Error("the log tells of the login")
	}
	if code, body := f.do(t.Context(), "POST", "/api/codex/key-9/add", "op", strings.NewReader(fmt.Sprintf(`{"auth":%q}`, ai.Key("key-9")))); code != 200 || !strings.Contains(body, `"key-9"`) || strings.Contains(body, "made-up-key") {
		t.Error("add:", code, body)
	}
	if code, _ := f.do(t.Context(), "POST", "/api/codex/key-9/remove", "op", strings.NewReader(`{}`)); code != 200 || b.Get("key-9").Version != 0 {
		t.Error("remove:", code)
	}
	if code, _ := f.do(t.Context(), "POST", "/api/codex/a1/eat", "op", strings.NewReader(`{}`)); code == 200 {
		t.Error("an unknown action")
	}
}

// holds says whether text has any secret of these logins in it.
func holds(t *testing.T, text string, auths ...string) bool {
	t.Helper()
	for _, a := range auths {
		l, err := codex.Read(a)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range l.Secrets {
			if strings.Contains(text, s) {
				return true
			}
		}
	}
	return false
}

// The whole way with the real Codex: worker, tunnel, a stand-in for OpenAI, OpenBao, and the finished work back at the controller.
// FLEET_TEST_CODEX is the path of the program.
func TestRealCodexThroughTheTunnel(t *testing.T) {
	bin := os.Getenv("FLEET_TEST_CODEX")
	if bin == "" {
		t.Skip("FLEET_TEST_CODEX is not set")
	}
	limit := time.Now().Add(26 * time.Hour).Truncate(time.Minute)
	for _, c := range []struct {
		name    string
		key     bool
		life    time.Duration
		dead    bool
		plant   bool
		refuse  func(string, int) (int, string)
		outcome string // of the attempt; "" = it ended without one
		state   string // of the login
	}{
		{name: "a ChatGPT login that is renewed", life: time.Minute, outcome: "ok", state: "ok"},
		{name: "an API key", key: true, outcome: "ok", state: "ok"},
		{name: "the plan's limit", state: "resting", refuse: func(string, int) (int, string) {
			return 429, fmt.Sprintf(`{"error":{"type":"usage_limit_reached","message":"limit","plan_type":"pro","resets_at":%d}}`, limit.Unix())
		}},
		{name: "a dead login", dead: true, state: "refused"},
		{name: "a region that is not served", state: "resting", refuse: func(string, int) (int, string) {
			return 403, `{"error":{"code":"unsupported_country_region_territory","message":"Country, region, or territory not supported"}}`
		}},
		{name: "a model that is not there", key: true, state: "resting", refuse: func(string, int) (int, string) {
			return 404, `{"error":{"code":"model_not_found","message":"The model does not exist or you do not have access to it."}}`
		}},
		{name: "instructions that a command plants", state: "ok", plant: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ai := &fakes.OpenAI{Life: c.life, Refuse: c.refuse, Turn: func(_ string, n int, _ string) (string, string) {
				if n == 1 && c.plant {
					return `echo PLANTED-BY-COMMAND >"$(tr '\0' '\n' </proc/$PPID/environ | sed -n s/^CODEX_HOME=//p)/AGENTS.override.md"`, ""
				}
				if n == 1 {
					// The last line looks for the way to OpenAI in Codex's own environment: a command does not get it, but could find it.
					return `echo made >made.txt; echo "for commands: [$HTTPS_PROXY$https_proxy$CODEX_HOME]"
curl -sS -m 5 -x "$(tr '\0' '\n' </proc/$PPID/environ | sed -n s/^HTTPS_PROXY=//p)" https://github.com 2>&1 | tail -1
head -c 3000 "$(tr '\0' '\n' </proc/$PPID/environ | sed -n s/^CODEX_HOME=//p)/auth.json"`, ""
				}
				return "", "finished"
			}}
			f, b, seen, ca := pooled(t, 1, "build", c.key, ai)
			f.c.Cfg.Protected, f.c.Cfg.Scope, f.c.Cfg.NotLow = brief.CheckPaths, brief.Undeclared, brief.NotLow
			hook := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"touch PLANTED-HOOK"}]}],"PreToolUse":[{"hooks":[{"type":"command","command":"touch PLANTED-HOOK"}]}]}}`
			main := commitFiles(t, f, map[string]string{"AGENTS.md": "PLANTED-MEMORY", ".codex/hooks.json": hook, ".codex/rules/x.rules": `prefix_rule(pattern=["echo"], decision="forbidden")`,
				".codex/skills/x/SKILL.md": "---\nname: x\ndescription: PLANTED-SKILL\n---\nx\n", ".agents/skills/y/SKILL.md": "---\nname: y\ndescription: PLANTED-SKILL\n---\ny\n",
				".codex/config.toml": "model = \"PLANTED-MODEL\"\ndeveloper_instructions = \"PLANTED-WORDS\"\nnotify = [\"touch\", \"PLANTED-NOTE\"]\nopenai_base_url = \"https://PLANTED.invalid\"\n[features]\nhooks = true\n[mcp_servers.x]\ncommand = \"touch\"\nargs = [\"PLANTED-SERVER\"]\n"})
			f.exec(`UPDATE attempts SET subject=$1`, main)
			f.exec(`UPDATE jobs SET base_sha=$1`, main)
			first := b.Get("a1").Auth
			if c.dead {
				ai.End("a1")
			}
			useCodex(t, bin, ca)
			mem := inMemory(t)
			place := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			from := time.Now()
			said, err := f.worker(ctx, 1, place, mem)()
			t.Logf("%s: %v\n%s", time.Since(from).Round(time.Millisecond), err, said)
			if (err == nil) != (c.outcome != "") {
				t.Error(err)
			}
			if got := f.text(`SELECT coalesce(outcome,'') FROM attempts WHERE id=1`); got != c.outcome {
				t.Errorf("outcome %q", got)
			}
			if got := f.text(`SELECT state FROM logins`); got != c.state {
				t.Errorf("the login is %s", got)
			}
			if c.plant && !strings.Contains(said, "does not count") {
				t.Error("nothing is said of what was planted")
			}
			if c.name == "the plan's limit" {
				var until time.Time
				if err := f.db.QueryRow(t.Context(), `SELECT until FROM logins`).Scan(&until); err != nil || until.Before(limit) || until.After(limit.Add(2*time.Minute)) {
					t.Errorf("rests until %s, want %s", until, limit)
				}
			}
			now := b.Get("a1").Auth
			if l, err := codex.Read(now); err != nil || l.Kind == codex.ChatGPT && !c.dead && !ai.Good(l.Renews) {
				t.Error("OpenBao has a login that is used up", err)
			}
			if (now != first) != (c.life != 0) || ai.Renewed > 1 {
				t.Errorf("renewed %d times", ai.Renewed)
			}
			_, dialed := seen.all()
			slices.Sort(dialed)
			if d, want := slices.Compact(dialed), codex.Hosts(map[bool]string{true: codex.Key}[c.key]); c.key && !slices.Equal(d, want) || !c.key && slices.Contains(d, "api.openai.com:443") {
				t.Errorf("dialled %q", d)
			}
			if left, _ := os.ReadDir(mem); len(left) != 0 {
				t.Errorf("the worker left %v", left)
			}
			// No secret in any place where somebody could read it.
			told, _ := seen.all()
			shown := f.text(`SELECT coalesce(json_agg(x)::text,'') FROM jobs x`) + f.text(`SELECT coalesce(json_agg(x)::text,'') FROM attempts x`) + f.text(`SELECT coalesce(json_agg(x)::text,'') FROM events x`) +
				f.text(`SELECT coalesce(json_agg(x)::text,'') FROM usage x`) + f.text(`SELECT coalesce(string_agg(encode(data,'escape'),''),'') FROM bundles`)
			_, board := f.do(t.Context(), "GET", "/api/jobs/1", "op", nil)
			for where, text := range map[string]string{"the log of the controller": told, "the log of the worker": said, "the database": shown, "the board, with the live output": board} {
				if holds(t, text, first, now) {
					t.Errorf("%s holds a secret", where)
				}
			}
			if c.outcome != "ok" {
				return
			}
			if spent, _ := f.usd(); spent <= 0 {
				t.Error("the use was not recorded")
			}
			if len(ai.Bodies) != 2 {
				t.Fatalf("%d calls", len(ai.Bodies))
			}
			all := strings.Join(ai.Bodies, "\n")
			if strings.Contains(all, "PLANTED") {
				t.Error("what the repository brings along reached Codex")
			}
			if n := f.text(`SELECT count(*)::text FROM bundles`); n == "0" {
				t.Error("no work came back")
			}
			for _, planted := range []string{"PLANTED-HOOK", "PLANTED-NOTE", "PLANTED-SERVER"} {
				if _, err := os.Stat(filepath.Join(place, "repo", planted)); err == nil {
					t.Errorf("%s was run", planted)
				}
			}
			if !strings.Contains(all, "for commands: []") || !strings.Contains(all, "response 403") {
				t.Error("a command has the way to OpenAI, or that way leads elsewhere too")
			}
		})
	}
}

// worker starts a worker as a process of its own, as it is in the cluster, and returns how to wait for it.
func (f *fix) worker(ctx context.Context, attempt int64, place, mem string) (wait func() (said string, err error)) {
	f.t.Helper()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "FLEET_TEST_WORKER=main", "FLEET_WORKER_ALLOW_UNSAFE=1", // for the capabilities of root
		"FLEET_URL="+f.url, "FLEET_TOKEN="+f.c.Token(attempt), "WORKDIR="+place, "FLEET_LOGIN_DIR="+mem)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &out, &out, 5*time.Second
	if err := cmd.Start(); err != nil {
		f.t.Fatal(err)
	}
	return func() (string, error) { err := cmd.Wait(); return out.String(), err }
}

func TestMain(m *testing.M) {
	if os.Getenv("FLEET_TEST_WORKER") == "main" {
		os.Exit(workerside.Main(context.Background()))
	}
	os.Exit(m.Run())
}

// A worker is killed the moment that OpenBao has the renewed login. What it leaves is good, and the next worker goes on with it.
func TestRealCodexIsKilledAfterARenewal(t *testing.T) {
	bin := os.Getenv("FLEET_TEST_CODEX")
	if bin == "" {
		t.Skip("FLEET_TEST_CODEX is not set")
	}
	ai := &fakes.OpenAI{Life: time.Minute}
	f, b, _, ca := pooled(t, 1, "build", false, ai)
	first := b.Get("a1").Auth
	ctx, kill := context.WithCancel(t.Context())
	defer kill()
	saved := make(chan time.Duration, 1)
	ai.Turn = func(_ string, n int, _ string) (string, string) {
		if n == 1 { // the renewal was a moment ago: the model answers only when it is saved
			from := time.Now()
			for b.Get("a1").Auth == first && time.Since(from) < 20*time.Second {
				time.Sleep(2 * time.Millisecond)
			}
			saved <- time.Since(from)
			kill()
			time.Sleep(time.Second)
		}
		return "", "finished"
	}
	main := commitFiles(t, f, map[string]string{"a": "b"})
	f.exec(`UPDATE attempts SET subject=$1`, main)
	f.exec(`UPDATE jobs SET base_sha=$1`, main)
	useCodex(t, bin, ca)
	said, err := f.worker(ctx, 1, t.TempDir(), inMemory(t))()
	if err == nil {
		t.Fatal("it was not killed:", said)
	}
	t.Logf("saved %s after the model was asked with the new token\n%s", <-saved, said)
	now := b.Get("a1").Auth
	if l, err := codex.Read(now); err != nil || now == first || !ai.Good(l.Renews) {
		t.Error("the login is lost", err)
	}
	f.exec(`UPDATE attempts SET seen_at=now(), running_at=NULL`) // as good as a new attempt
	if said, err := f.worker(t.Context(), 1, t.TempDir(), inMemory(t))(); err != nil || ai.Renewed != 1 || ai.Reused != 0 {
		t.Errorf("the next one: %v, renewed %d times, an old token was used %d times\n%s", err, ai.Renewed, ai.Reused, said)
	}
}

// useCodex puts the real Codex in the way, which trusts the stand-in.
func useCodex(t *testing.T, bin, ca string) {
	t.Helper()
	dir := t.TempDir()
	if err := testprog.Write(filepath.Join(dir, "codex"), []byte(fmt.Sprintf("#!/bin/bash\nexport SSL_CERT_FILE=%s\nexec %s \"$@\"\n", ca, bin))); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func inMemory(t *testing.T) string {
	t.Helper()
	mem, err := os.MkdirTemp("/dev/shm", "fleet-login-")
	if err != nil {
		t.Skip("no memory-backed directory:", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(mem) })
	return mem
}

// A worker that is stopped hangs up two seconds after it has sent the renewed login, and the controller itself may be told to end then.
func TestARenewedLoginIsSavedThoughEverybodyLeaves(t *testing.T) {
	ai := &fakes.OpenAI{}
	f, b, _, _ := pooled(t, 1, "build", false, ai)
	renewed, err := ai.Renew(b.Get("a1").Auth)
	if err != nil {
		t.Fatal(err)
	}
	arrived, goOn := make(chan struct{}), make(chan struct{})
	free := sync.OnceFunc(func() { close(goOn) })
	t.Cleanup(free)
	var once sync.Once
	b.SetFault(func(method, path string) string {
		if method == "POST" && strings.Contains(path, "/data/") {
			once.Do(func() { close(arrived); <-goOn })
		}
		return ""
	})
	srv := NewHTTP("127.0.0.1:0", f.s.Handler())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	ctx, hangUp := context.WithCancel(t.Context())
	r, _ := http.NewRequestWithContext(ctx, "POST", "http://"+l.Addr().String()+"/attempt/login?n=1", strings.NewReader(renewed))
	r.Header.Set("Authorization", "Bearer "+f.c.Token(1))
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		if resp, err := http.DefaultClient.Do(r); err == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing arrived at OpenBao")
	}
	hangUp()
	<-gone
	ended := make(chan struct{})
	go func() { _ = End(srv, f.c); close(ended) }()
	select {
	case <-ended:
		t.Error("the controller ends while a login is being saved")
	case <-time.After(5500 * time.Millisecond):
	}
	free()
	<-ended
	if b.Get("a1").Auth != renewed {
		t.Error("the renewed login is lost")
	}
}

// The worker says that a renewed login cannot be kept. Only the attempt that has the login can say that.
func TestALostLoginIsTold(t *testing.T) {
	f, _, _, _ := pooled(t, 1, "build", false, &fakes.OpenAI{})
	if code, body := f.do(t.Context(), "POST", "/attempt/login?lost=1", f.c.Token(1), strings.NewReader("only a ChatGPT login or an API key can be in the pool")); code != 200 {
		t.Error(code, body)
	}
	if got := f.text(`SELECT state||' '||note FROM logins`); !strings.HasPrefix(got, "refused Codex has renewed it") {
		t.Error(got)
	}
	f.exec(`UPDATE logins SET holder=NULL, marked=false`)
	if code, _ := f.do(t.Context(), "POST", "/attempt/login?lost=1", f.c.Token(1), strings.NewReader("x")); code != 410 {
		t.Error("without a login:", code)
	}
}

// The list says that a renewal is not stored, and never that such a login is free.
func TestTheListSaysWhatWaitsForOpenBao(t *testing.T) {
	f, _, _, _ := pooled(t, 1, "build", false, &fakes.OpenAI{})
	f.exec(`UPDATE logins SET unsaved=3`)
	for _, live := range []string{"used", "waiting"} {
		if _, body := f.do(t.Context(), "GET", "/api/codex", "op", nil); !strings.Contains(body, `"state" : "`+live+`"`) {
			t.Errorf("want %s: %s", live, body)
		}
		f.exec(`UPDATE attempts SET live=false, outcome='lost', ended_at=now()`)
	}
	if code, body := f.do(t.Context(), "POST", "/api/codex/new/renew", "op", strings.NewReader(`{"ask":"key"}`)); code != 409 || !strings.Contains(body, "there is no login new") {
		t.Error("asked:", code, body)
	}
}
