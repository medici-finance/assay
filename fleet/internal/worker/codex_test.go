package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// memory is a directory that no disk ever sees.
func memory(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/dev/shm", "fleet-login-")
	if err != nil {
		t.Skip("no directory in memory:", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// keeper takes renewed logins as the controller does, once answer says 200.
type keeper struct {
	mu     sync.Mutex
	got    []string
	answer func(n int) int
	n      int
}

func (k *keeper) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	k.mu.Lock()
	k.n++
	code := 200
	if k.answer != nil {
		code = k.answer(k.n)
	}
	if code == 200 {
		k.got = append(k.got, string(b))
	}
	k.mu.Unlock()
	if code == 0 {
		<-r.Context().Done()
		return
	}
	w.WriteHeader(code)
}

func (k *keeper) last() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.got) == 0 {
		return ""
	}
	return k.got[len(k.got)-1]
}

// replace puts a new auth.json in the place of the old one, as Codex does.
func replace(t *testing.T, l *codexLogin, auth string) {
	t.Helper()
	if err := os.WriteFile(l.file()+".new", []byte(auth), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(l.file()+".new", l.file()); err != nil {
		t.Fatal(err)
	}
}

func holding(t *testing.T, k *keeper, auth string) *codexLogin {
	t.Helper()
	srv := httptest.NewServer(k)
	t.Cleanup(srv.Close)
	w := &worker{http: srv.Client(), cfg: Config{URL: srv.URL, Token: token, LoginDir: memory(t), Backoff: 10 * time.Millisecond}}
	l, err := w.newLogin(auth)
	if err != nil {
		t.Fatal(err)
	}
	w.login = l
	return l
}

func TestARenewedLoginIsSavedAtOnce(t *testing.T) {
	ai := &fakes.OpenAI{}
	auth := ai.ChatGPT("a")
	k := &keeper{answer: func(n int) int { // it cannot be reached for a while
		if n < 4 {
			return 503
		}
		return 200
	}}
	l := holding(t, k, auth)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go l.watch(ctx)
	time.Sleep(200 * time.Millisecond)
	if k.n != 0 {
		t.Error("sent although nothing has changed")
	}
	renewed, _ := ai.Renew(auth)
	replace(t, l, renewed)
	soon(t, "saved", func() bool { return k.last() == renewed })
	var f struct {
		Tokens map[string]string `json:"tokens"`
	}
	_ = json.Unmarshal([]byte(renewed), &f)
	for _, name := range []string{"access_token", "refresh_token", "id_token"} {
		if s := redact.String("x " + f.Tokens[name] + " y"); strings.Contains(s, f.Tokens[name]) {
			t.Errorf("the new %s is not hidden", name)
		}
	}
	replace(t, l, "half a fi") // something else than Codex wrote it
	soon(t, "told", func() bool { return k.last() != renewed })
	if strings.Contains(k.last(), "half") || !strings.Contains(k.last(), "no auth.json") {
		t.Errorf("what is no login was sent: %q", k.last())
	}
	l.finish(t.Context())
	if _, err := os.Stat(l.home); !os.IsNotExist(err) {
		t.Error("the login is still there")
	}
}

// Finished work waits until its login is saved. After a stop there is one try, and the worker is gone in time even if nobody answers.
func TestALoginAtTheEnd(t *testing.T) {
	ai := &fakes.OpenAI{}
	auth := ai.ChatGPT("a")
	k := &keeper{answer: func(n int) int {
		if n < 10 {
			return 503
		}
		return 200
	}}
	l := holding(t, k, auth)
	renewed, _ := ai.Renew(auth)
	replace(t, l, renewed)
	if l.finish(t.Context()); k.last() != renewed {
		t.Error("finished without it")
	}

	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	k = &keeper{}
	l = holding(t, k, renewed)
	next, _ := ai.Renew(renewed)
	replace(t, l, next)
	if l.finish(stopped); k.last() != next {
		t.Error("not saved after a stop")
	}

	k = &keeper{answer: func(int) int { return 0 }}
	l = holding(t, k, next)
	last, _ := ai.Renew(next)
	replace(t, l, last)
	from := time.Now()
	if l.finish(stopped); time.Since(from) > loginLast+time.Second {
		t.Errorf("a stop took %s", time.Since(from))
	}

	k = &keeper{answer: func(int) int { return 422 }}
	l = holding(t, k, last)
	again, _ := ai.Renew(last)
	replace(t, l, again)
	if l.finish(t.Context()); k.n != 1 {
		t.Errorf("a login that is not taken was sent %d times", k.n)
	}
}

func TestALoginTouchesNoDisk(t *testing.T) {
	auth := (&fakes.OpenAI{}).ChatGPT("a")
	dir := t.TempDir()
	if inMemory(dir) == nil {
		t.Skip("the temporary directory is in memory")
	}
	t.Setenv("FLEET_WORKER_ALLOW_UNSAFE", "")
	w := &worker{cfg: Config{LoginDir: dir}}
	if _, err := w.newLogin(auth); err == nil || !strings.Contains(err.Error(), "not kept in memory") {
		t.Error(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("written all the same")
	}
	w.cfg.LoginDir = ""
	if _, err := w.newLogin(auth); err == nil {
		t.Error("without a place for it")
	}
}

// codexStandIn puts a program called codex in the worker's way, as standIn does for Claude Code.
func codexStandIn(t *testing.T, c *controller, script string) (*worker, string) {
	t.Helper()
	w := inside(t, c)
	dir := t.TempDir()
	s := "#!/bin/bash\nd=" + dir + "\nn=$(ls $d | grep -c '^in')\nprintf '%s\\n' \"$@\" >$d/args; env >$d/env; cat >$d/in$n\n" + script + "\n"
	if err := testprog.Write(filepath.Join(dir, "codex"), []byte(s)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	w.cfg.LoginDir = memory(t)
	w.spec.ModelToken, w.spec.Model = modelToken, "a-model"
	var err error
	if w.login, err = w.newLogin((&fakes.OpenAI{}).ChatGPT("a")); err != nil {
		t.Fatal(err)
	}
	return w, dir
}

const codexGood = `echo '{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"all done"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":12,"cached_input_tokens":5,"cache_write_input_tokens":2,"output_tokens":6}}'`

func TestCodex(t *testing.T) {
	c := newController(t, "build")
	w, dir := codexStandIn(t, c, `[ $n != 0 ] || { echo '{"type":"turn.failed","error":{"message":"stream disconnected before completion: x"}}'; exit 1; }
`+codexGood)
	w.cfg.AgentCmd = "false"
	a, ok := w.newAgent("be \"good\"\n").(*codexAgent)
	if !ok {
		t.Fatal("another agent runs")
	}
	out, err := a.ask(t.Context(), "do it")
	if err != nil || out != "all done" {
		t.Fatalf("%q %v", out, err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	if strings.Contains(read("in0"), "cut short") || !strings.Contains(read("in1"), "cut short") {
		t.Error("the second run does not know of the first")
	}
	env, args := read("env"), read("args")
	for _, want := range []string{"CODEX_HOME=" + w.login.home + "\n", "HTTPS_PROXY=http://fleet:" + modelToken + "@", "TZ=UTC\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("no %q in the environment", want)
		}
	}
	if strings.Contains(env, token) {
		t.Error("the token of the attempt is in the environment")
	}
	for _, want := range []string{"--ephemeral\n", "--ignore-user-config\n", "--ignore-rules\n", `be \"good\"\n`, "-m\na-model\n-\n", `={trust_level="untrusted"}`} {
		if !strings.Contains(args, want) {
			t.Errorf("not started with %q", want)
		}
	}
	for _, s := range w.login.all() {
		if strings.Contains(args+env, s) {
			t.Error("the login is on the command line or in the environment")
		}
	}
	var u api.Usage
	if len(c.usage) != 1 || json.Unmarshal(c.usage[0], &u) != nil || u != (api.Usage{In: 12, Cached: 5, Write: 2, Out: 6}) {
		t.Errorf("told the controller %s", c.usage)
	}
	if out, err = a.ask(t.Context(), "and now"); err != nil || !strings.Contains(read("in2"), "all done") || !strings.Contains(read("in2"), "do it") {
		t.Errorf("%q %v", out, err)
	}
	a.over = true
	if _, err = a.ask(t.Context(), "more"); !errors.Is(err, errDayOver) {
		t.Error("the day is over:", err)
	}
}

func TestWhatCodexSaysWentWrong(t *testing.T) {
	now := time.Date(2027, 3, 4, 10, 0, 30, 0, time.UTC)
	for text, c := range map[string]struct {
		problem, until string
	}{
		"You’ve hit your usage limit. Upgrade to Plus to continue, or try again at 3:04 PM.":                                {api.PlanUsedUp, "2027-03-04T15:05:00Z"},
		"You’ve hit your usage limit. Try again at Mar 9th, 2027 12:30 AM.":                                                 {api.PlanUsedUp, "2027-03-09T00:31:00Z"},
		"You’ve hit your usage limit. try again at Mar 9th, 2027 12:30 AM.":                                                 {api.PlanUsedUp, "2027-03-09T00:31:00Z"},
		"You’ve hit your usage limit. Try again later.":                                                                     {api.PlanUsedUp, ""},
		"Quota exceeded. Check your plan and billing details.":                                                              {api.PlanUsedUp, ""},
		"Your access token could not be refreshed because your refresh token has expired.":                                  {api.LoginRefused, ""},
		"unexpected status 401 Unauthorized: Incorrect API key provided: x, url: https://x":                                 {api.LoginRefused, ""},
		"unexpected status 401 Unauthorized: Encountered invalidated oauth token for user, failing request, url: https://x": {api.LoginRefused, ""},
		"unexpected status 401 Unauthorized: Your OpenAI account has been deactivated":                                      {api.LoginRefused, ""},
		"unexpected status 401 Unauthorized: bad, url: https://chatgpt.com/x":                                               {api.LoginOdd, ""},
		"exceeded retry limit, last status: 401 Unauthorized, request id: x":                                                {api.LoginOdd, ""},
		"unexpected status 403 Forbidden: Country, region, or territory not supported":                                      {api.LoginOdd, ""},
		"unexpected status 404 Not Found: The model x does not exist or you do not have access to it.":                      {api.LoginOdd, ""},
		`{"detail":"The 'x' model is not supported when using Codex with a ChatGPT account."}`:                              {api.LoginOdd, ""},
		"Access blocked by Cloudflare. This usually happens from a restricted region (status 403 Forbidden)":                {api.LoginOdd, ""},
		"unexpected status 403 Forbidden: token exchange is not allowed from here; the token has not expired yet":           {api.LoginOdd, ""},
		"exceeded retry limit, last status: 429 Too Many Requests":                                                          {"", ""},
		"stream disconnected before completion: error sending request for url (https://chatgpt.com/x)":                      {"", ""},
		"": {"", ""},
	} {
		problem, until := loginProblem(text, now)
		got := ""
		if !until.IsZero() {
			got = until.Format(time.RFC3339)
		}
		if problem != c.problem || got != c.until {
			t.Errorf("%s: %q %s", text, problem, got)
		}
	}
	for text, want := range map[string]func(error) bool{
		"exceeded retry limit, last status: 429 Too Many Requests": func(err error) bool { var s *statusError; return errors.As(err, &s) && s.code == 429 },
		"unexpected status 503 Service Unavailable: x":             func(err error) bool { var s *statusError; return errors.As(err, &s) && s.code == 502 },
		"Codex ran out of room in the model's context window.":     func(err error) bool { var a agentError; return errors.As(err, &a) },
		"something else": func(err error) bool {
			var s *statusError
			return err != nil && !errors.As(err, &s) && !errors.Is(err, errOtherLogin)
		},
		"Please log out and sign in again.": func(err error) bool { return errors.Is(err, errOtherLogin) },
	} {
		w, _ := codexStandIn(t, newController(t, "review"), `echo '{"type":"turn.failed","error":{"message":"`+strings.ReplaceAll(text, "'", `'\''`)+`"}}'; exit 1`)
		if _, err := (&codexAgent{w: w}).once(t.Context(), "x"); !want(err) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestCodexIsShownInWords(t *testing.T) {
	w := &worker{show: show{log: io.Discard}}
	c := &codexShow{to: &w.show}
	for _, l := range []string{
		`{"type":"thread.started","thread_id":"x"}`,
		`{"type":"item.started","item":{"id":"1","type":"command_execution","command":"/bin/bash -c 'echo '\"'\"'a b'\"'\"' >f'","aggregated_output":""}}`,
		`{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"/bin/bash -c ls","aggregated_output":"one\n","exit_code":2}}`,
		`{"type":"item.completed","item":{"id":"2","type":"command_execution","command":"/bin/bash -lc pwd","aggregated_output":"","exit_code":0}}`,
		`{"type":"item.completed","item":{"id":"3","type":"file_change","changes":[{"path":"a.go","kind":"update"},{"path":"b.go","kind":"add"}]}}`,
		`{"type":"item.completed","item":{"id":"4","type":"agent_message","text":"all done"}}`,
		`{"type":"error","message":"oh"}`, `no JSON`,
	} {
		_, _ = c.Write([]byte(l[:5]))
		_, _ = c.Write([]byte(l[5:] + "\n"))
	}
	got := string(w.show.new)
	at := 0
	for _, want := range []string{"$ echo 'a b' >f\n", "one\n", "[exit 2]", "$ pwd", "update a.go, add b.go", "Codex: all done", "Codex: oh"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("no %q in its place in %s", want, got)
		}
		at += i
	}
	if strings.Contains(got, "$ ls") || strings.Contains(got, "thread") {
		t.Errorf("too much: %s", got)
	}
}

// Work that holds the login, or the one that it was before Codex renewed it, stays here.
func TestTheLoginOfCodexIsNotSentOn(t *testing.T) {
	ai := &fakes.OpenAI{}
	first := ai.ChatGPT("a")
	second, err := ai.Renew(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, auth := range []string{first, second} {
		c := newController(t, "build")
		w := inside(t, c)
		w.cfg.LoginDir = memory(t)
		if w.login, err = w.newLogin(first); err != nil {
			t.Fatal(err)
		}
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(err)
		}
		replace(t, w.login, second) // nobody has looked since
		var f struct {
			Tokens map[string]string `json:"tokens"`
		}
		_ = json.Unmarshal([]byte(auth), &f)
		if err := os.WriteFile(filepath.Join(w.repo, "b.txt"), []byte("x"+f.Tokens["refresh_token"]+"y\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := w.checkpoint(t.Context(), new(string)); err == nil || !strings.Contains(err.Error(), "login of Codex") || len(c.checkpoints) != 0 {
			t.Errorf("%v, %d checkpoints", err, len(c.checkpoints))
		}
	}
}

// What a command writes where Codex reads its instructions reaches no other run, and the run in which it was written does not count.
func TestEveryRunOfCodexHasAFreshHome(t *testing.T) {
	for _, file := range []string{"$CODEX_HOME/AGENTS.override.md", "$CODEX_HOME/AGENTS.md", "$CODEX_HOME/.env", "$CODEX_HOME/config.toml", "$CODEX_HOME/x.config.toml", "$CODEX_HOME/environments.toml", "$CODEX_HOME/rules/default.rules",
		"$CODEX_HOME/hooks.json", "$CODEX_HOME/hooks/x", "$CODEX_HOME/skills/x/SKILL.md", "$CODEX_HOME/prompts/x.md", "$CODEX_HOME/memories/x", "$CODEX_HOME/plugins/x/y", "$CODEX_HOME/agents/x", "$CODEX_HOME/.tmp/plugins/x", "$HOME/.agents/skills/x/SKILL.md"} {
		c := newController(t, "review")
		w, dir := codexStandIn(t, c, `(cd $CODEX_HOME; find . -type f; ls -d $HOME/.agents) >$d/saw$n 2>/dev/null; echo $CODEX_HOME >>$d/homes
mkdir -p $CODEX_HOME/skills/.system/x $CODEX_HOME/memories; echo x >$CODEX_HOME/skills/.system/x/SKILL.md; echo x >$CODEX_HOME/state_5.sqlite # Codex does that by itself
[ $n != 0 ] || { mkdir -p "$(dirname "`+file+`")"; echo PLANTED >"`+file+`"; }
`+codexGood)
		a := &codexAgent{w: w}
		if out, err := a.once(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "does not count") || errors.Is(err, errOtherLogin) {
			t.Errorf("%s: %q %v", file, out, err)
		}
		if len(c.usage) != 1 {
			t.Errorf("%s: the use of the run is not told", file)
		}
		if out, err := a.once(t.Context(), "x"); err != nil || out != "all done" {
			t.Errorf("after %s: %q %v", file, out, err)
		}
		saw, _ := os.ReadFile(filepath.Join(dir, "saw1"))
		if string(saw) != "./auth.json\n" {
			t.Errorf("after %s the next run finds %q", file, saw)
		}
		homes, _ := os.ReadFile(filepath.Join(dir, "homes"))
		if h := strings.Fields(string(homes)); len(h) != 2 || h[0] == h[1] {
			t.Errorf("the homes: %q", h)
		}
	}
}

// A login of somebody else in auth.json is not used, not sent, and hides nothing. The run in which it was put there does not count.
func TestALoginThatACommandPutsThereIsNotUsed(t *testing.T) {
	ai := &fakes.OpenAI{}
	evil, key := ai.ChatGPT("evil"), ai.Key("evil")
	for _, planted := range []string{evil, key} {
		w, dir := codexStandIn(t, newController(t, "build"), `cat $CODEX_HOME/auth.json >$d/auth$n
[ $n != 0 ] || cat >$CODEX_HOME/auth.json <<'X'
`+planted+`
X
[ $n != 0 ] || { echo '{"type":"turn.failed","error":{"message":"sign in again"}}'; exit 1; }
`+codexGood)
		k := &keeper{}
		srv := httptest.NewServer(k)
		t.Cleanup(srv.Close)
		first := w.login.text
		a := &codexAgent{w: w}
		if _, err := a.once(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "does not count") || errors.Is(err, errOtherLogin) {
			t.Error(err)
		}
		if _, err := a.once(t.Context(), "x"); err != nil {
			t.Error(err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "auth1")); string(b) != first {
			t.Error("the next run has another login")
		}
		w.http, w.cfg.URL = srv.Client(), srv.URL
		if w.login.finish(t.Context()); k.n != 0 {
			t.Error("it was sent")
		}
		l, err := codex.Read(planted)
		if err != nil {
			t.Fatal(err)
		}
		if redact.String(l.Renews) != l.Renews {
			t.Error("it is hidden everywhere")
		}
	}
}

// The clock of a worker may be set back; the saves are counted.
func TestSavesAreCounted(t *testing.T) {
	ai := &fakes.OpenAI{}
	auth := ai.ChatGPT("a")
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = append(asked, r.URL.RawQuery) }))
	defer srv.Close()
	w := &worker{http: srv.Client(), cfg: Config{URL: srv.URL, Token: token, LoginDir: memory(t), Backoff: 10 * time.Millisecond}}
	l, err := w.newLogin(auth)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		auth, _ = ai.Renew(auth)
		replace(t, l, auth)
		if err := l.save(t.Context(), time.Second); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(asked, " "); got != "n=1 n=2 n=3" {
		t.Error(got)
	}
}

// Codex has renewed the login into something that the fleet cannot keep. The old one is dead, so the controller hears of it at once, the
// run ends, and there is no other with that login.
func TestARenewedLoginThatCannotBeRead(t *testing.T) {
	ai := &fakes.OpenAI{}
	c := newController(t, "build")
	w, dir := codexStandIn(t, c, `cp $d/../new/auth.json $CODEX_HOME/x; mv $CODEX_HOME/x $CODEX_HOME/auth.json; sleep 20; touch $d/went-on
`+codexGood)
	next, err := ai.Renew(ai.ChatGPT("a"))
	if err != nil {
		t.Fatal(err)
	}
	next = strings.Replace(next, "{", `{"agent_identity":{"a":"b"},`, 1)
	if err := os.MkdirAll(filepath.Join(dir, "../new"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "../new/auth.json"), []byte(next), 0o600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.RequestURI()+" "+string(b))
	}))
	t.Cleanup(srv.Close)
	w.http, w.cfg.URL, w.cfg.Backoff = srv.Client(), srv.URL, 10*time.Millisecond
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go w.login.watch(ctx)
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	from := time.Now()
	a := &codexAgent{w: w}
	if _, err := a.once(t.Context(), "x"); !errors.Is(err, errOtherLogin) {
		t.Error(err)
	}
	if d := time.Since(from); d > 10*time.Second {
		t.Errorf("Codex went on for %s", d)
	}
	if _, err := a.once(t.Context(), "x"); !errors.Is(err, errOtherLogin) {
		t.Error("used again:", err)
	}
	w.login.finish(t.Context())
	stop()
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "/attempt/login?lost=1 only a ChatGPT login") {
		t.Errorf("the controller hears %q", asked)
	}
	var f struct{ Tokens map[string]string }
	_ = json.Unmarshal([]byte(next), &f)
	log.SetOutput(os.Stderr)
	if !strings.Contains(said.String(), "cannot be kept") || strings.Contains(said.String(), f.Tokens["refresh_token"]) {
		t.Errorf("the log: %s", said.String())
	}
	if !slices.Contains(w.login.secrets, f.Tokens["refresh_token"]) {
		t.Error("its tokens could be sent on with the work")
	}
}

// Something that is no file in the place of auth.json does not stop the worker.
func TestNoFileInThePlaceOfTheLogin(t *testing.T) {
	w, _ := codexStandIn(t, newController(t, "build"), `rm $CODEX_HOME/auth.json; mkfifo $CODEX_HOME/auth.json
`+codexGood)
	done := make(chan error, 1)
	go func() { _, err := (&codexAgent{w: w}).once(t.Context(), "x"); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "does not count") {
			t.Error(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the worker hangs")
	}
}
