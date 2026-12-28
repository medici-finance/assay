package worker

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/redact"
)

// All that Claude Code is started with, and what its environment says beside that of every other command.
func TestHowClaudeCodeIsStarted(t *testing.T) {
	w := inside(t, newController(t, "build"))
	w.cfg.URL = "http://c:8080"
	w.spec.Login, w.spec.ModelToken, w.spec.Model = login, modelToken, "m"
	a := &claudeAgent{w: w, system: "Be good.", budget: 2.5}
	want := []string{"claude", "-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--permission-mode", "bypassPermissions", "--tools", "Bash,Read,Edit,Write,Glob,Grep",
		"--setting-sources", "user", "--strict-mcp-config", "--disable-slash-commands", "--max-budget-usd", "2.5000", "--system-prompt", "Be good.", "--model", "m"}
	if got := a.argv(); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	w.spec.Model = ""
	if got := a.argv(); !slices.Equal(got, want[:len(want)-2]) {
		t.Errorf("without a model: %q", got)
	}
	env, err := a.env()
	more := []string{"CLAUDE_CODE_OAUTH_TOKEN=" + login, "HTTPS_PROXY=http://fleet:" + modelToken + "@c:8080", "NO_PROXY=127.0.0.1,localhost", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1"}
	if err != nil || !slices.Equal(env, append(w.childEnv(), more...)) {
		t.Errorf("%q %v", env, err)
	}
	if planWait != 5*time.Minute {
		t.Errorf("a plan that is used up is asked every %s", planWait)
	}
}

// Without a token that is good for the model alone nothing starts: the attempt's own could send a verdict.
func TestClaudeCodeNeedsATokenOfItsOwn(t *testing.T) {
	for _, bad := range []string{"", token} {
		c := newController(t, "review")
		w := inside(t, c)
		standIn(t, w, good)
		w.spec.ModelToken = bad
		if _, err := w.newAgent("review").ask(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "model_token") || len(c.usage) != 0 {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// What each way to fail means for the attempt: tried again, or its end, and what the controller hears.
func TestWhatARunOfClaudeCodeMeans(t *testing.T) {
	was := planWait
	planWait = 50 * time.Millisecond
	defer func() { planWait = was }()
	redact.Hide(login)
	for name, c := range map[string]struct{ first, says, told string }{
		"forbidden":              {`{"type":"result","is_error":true,"api_error_status":403,"result":"no ` + login + `"}`, "the subscription's login was refused: no [redacted]", `{"usd":0,"input_tokens":0,"output_tokens":0,"problem":"login"}`},
		"slow":                   {`{"type":"result","is_error":true,"api_error_status":408}`, "", `{"usd":0,"input_tokens":0,"output_tokens":0}`},
		"a bad question":         {`{"type":"result","subtype":"s","is_error":true,"terminal_reason":"api_error","api_error_status":400,"result":"why"}`, "run of Claude Code: s, exit 0: why", `{"usd":0,"input_tokens":0,"output_tokens":0}`},
		"below nothing":          {`{"type":"result","subtype":"s","is_error":true,"total_cost_usd":-3}`, "run of Claude Code: s, exit 0: ", `{"usd":0,"input_tokens":0,"output_tokens":0}`},
		"an answer, then exit 4": {`{"type":"result","subtype":"s","result":"done"}'; exit 4; echo '`, "run of Claude Code: s, exit 4: done", `{"usd":0,"input_tokens":0,"output_tokens":0}`},
		"a status of the past":   {`{"type":"result","api_error_status":401,"result":"fine"}`, "", `{"usd":0,"input_tokens":0,"output_tokens":0}`},
		"a limit of the past":    {`{"type":"result","api_error_status":429,"result":"fine"}`, "", `{"usd":0,"input_tokens":0,"output_tokens":0}`},
		"something else":         {`{"type":"system","is_error":false,"result":"` + login + `"}`, `no result from Claude Code: exit 0: {"type":"system","is_error":false,"result":"[redacted]"}`, ""},
	} {
		ct := newController(t, "review")
		ct.left = 5
		w := inside(t, ct)
		told := standIn(t, w, `[ $n != 0 ] || { echo '`+c.first+`'; exit 0; }
`+good)
		_, err := w.newAgent("review").ask(t.Context(), "x")
		says := ""
		if err != nil {
			says = strings.TrimSuffix(err.Error(), "\n")
		}
		if says != c.says || w.waiting.Load() {
			t.Errorf("%s: %q, waiting %v", name, says, w.waiting.Load())
		}
		if first := strings.Join(strings.Fields(string(slices.Concat(append(ct.usage, nil)[:1]...))), ""); first != c.told {
			t.Errorf("%s: told %s", name, first)
		}
		if name == "slow" && strings.Contains(told("in1"), "cut short") { // a review leaves nothing behind
			t.Errorf("%s: %q", name, told("in1"))
		}
	}
}

// A run that is only slow is not told of an earlier one, and an answer of Claude Code hides the login.
func TestTheFirstRunHasNoEarlierOne(t *testing.T) {
	redact.Hide(login)
	c := newController(t, "build")
	c.left = 5
	w := inside(t, c)
	told := standIn(t, w, `echo '{"type":"result","result":"it is `+login+`"}'`)
	a := w.newAgent("build")
	out, err := a.ask(t.Context(), "one")
	if err != nil || out != "it is [redacted]" || told("in0") != "one\n" {
		t.Errorf("%q %v, told %q", out, err, told("in0"))
	}
	if _, err := a.ask(t.Context(), "two"); err != nil || told("in1") != "one\n\nYour answer was:\nit is [redacted]\n\ntwo\n" {
		t.Errorf("%v, told %q", err, told("in1"))
	}
}

// The login is found as it is written, also when it looks like a pattern, and a search that fails is no all-clear.
func TestTheLoginIsLookedForAsItIs(t *testing.T) {
	w := inside(t, newController(t, "build"))
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.repo, "b.txt"), []byte("it is xone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commit, _, err := w.snapshot(t.Context(), "b")
	if err != nil {
		t.Fatal(err)
	}
	for login, want := range map[string]bool{"": false, "x.ne": false, "xone": true, "absent": false} {
		w.spec.Login = login
		if got, err := w.holdsLogin(t.Context(), commit); got != want || err != nil {
			t.Errorf("%q: %v %v", login, got, err)
		}
	}
	w.spec.Login = "xone"
	if found, err := w.holdsLogin(t.Context(), "nothing"); found || err == nil || !strings.HasPrefix(err.Error(), "looking for the login: exit 2: ") {
		t.Errorf("no such commit: %v %v", found, err)
	}
	_ = os.RemoveAll(w.repo)
	if _, err := w.holdsLogin(t.Context(), commit); err == nil {
		t.Error("nobody looked, and the work goes on")
	}
}

// Whatever the worker prints about its login, it is not the login.
func TestAWorkerHidesTheLogin(t *testing.T) {
	c := newController(t, "build")
	standIn(t, inside(t, c), `echo "I am $CLAUDE_CODE_OAUTH_TOKEN"; exit 3`)
	c.spec.Login, c.spec.ModelToken, c.spec.BudgetUSD = login, modelToken, 5
	cmd := c.start()
	c.wait(cmd, 1)
	if log := cmd.Stderr.(*bytes.Buffer).String(); !strings.Contains(log, "I am [redacted]") || strings.Contains(log, login) {
		t.Errorf("%s", log)
	}
}
