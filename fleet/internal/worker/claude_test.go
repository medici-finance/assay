package worker

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

const login = "the-owners-login-0123456789"

// standIn puts a program called claude in the worker's way. It notes how it was started, and then does what script says.
func standIn(t *testing.T, w *worker, script string) (told func(name string) string) {
	t.Helper()
	dir := t.TempDir()
	s := "#!/bin/bash\nd=" + dir + "\nn=$(ls $d | grep -c '^in')\nprintf '%s\\n' \"$@\" >$d/args; env >$d/env; cat >$d/in$n\n" + script + "\n"
	if err := testprog.Write(filepath.Join(dir, "claude"), []byte(s)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	w.spec.Login, w.spec.ModelToken, w.spec.BudgetUSD, w.spec.Model = login, modelToken, 20, "claude-opus-5-6"
	return func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

const good = `echo '{"type":"result","subtype":"success","is_error":false,"result":"all done","total_cost_usd":1.25,"usage":{"input_tokens":3,"cache_creation_input_tokens":4,"cache_read_input_tokens":5,"output_tokens":6}}'`

func TestClaudeCodeOnASubscription(t *testing.T) {
	c := newController(t, "build")
	c.left = 7
	w := inside(t, c)
	told := standIn(t, w, good)
	w.cfg.AgentCmd = "false" // the login goes to nothing but Claude Code
	a := w.newAgent("build").(*claudeAgent)
	if out, err := a.ask(t.Context(), "do it"); err != nil || out != "all done" {
		t.Fatalf("%q %v", out, err)
	}
	env, args := told("env"), told("args")
	for _, want := range []string{"CLAUDE_CODE_OAUTH_TOKEN=" + login + "\n", "HTTPS_PROXY=http://fleet:" + modelToken + "@"} {
		if !strings.Contains(env, want) {
			t.Errorf("no %q in the environment", want)
		}
	}
	for _, never := range []string{token, "ANTHROPIC_"} {
		if strings.Contains(env, never) {
			t.Errorf("%.12q is in the environment", never)
		}
	}
	if strings.Contains(args, login) || strings.Contains(args, "--bare") || !strings.Contains(args, "--setting-sources\nuser\n") || !strings.Contains(args, "--max-budget-usd\n20.0000\n") || !strings.Contains(args, "--model\nclaude-opus-5-6") {
		t.Errorf("started with %q", args)
	}
	var u api.Usage
	if err := json.Unmarshal(c.usage[0], &u); err != nil || u != (api.Usage{USD: 1.25, In: 12, Out: 6}) {
		t.Errorf("told the controller %+v, %v", u, err)
	}
	if _, err := a.ask(t.Context(), "and now"); err != nil || !strings.Contains(told("args"), "--max-budget-usd\n7.0000\n") {
		t.Errorf("the second run may use %q, %v", told("args"), err)
	}
	if in := told("in1"); !strings.Contains(in, "do it") || !strings.Contains(in, "all done") || !strings.Contains(in, "and now") {
		t.Errorf("it was told %q", in)
	}
}

// When the plan's limit is reached the worker waits, and its time does not count against the job.
func TestThePlansLimitIsWaitedFor(t *testing.T) {
	was := planWait
	planWait = 300 * time.Millisecond
	defer func() { planWait = was }()
	c := newController(t, "build")
	c.left = 5
	w := inside(t, c)
	told := standIn(t, w, `[ $n != 0 ] || { echo '{"type":"result","subtype":"success","is_error":true,"api_error_status":429,"result":"You have hit your limit","total_cost_usd":2}'; exit 1; }
`+good)
	seen := make(chan bool, 1)
	go func() {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
			if w.waiting.Load() {
				seen <- true
				return
			}
		}
		seen <- false
	}()
	from := time.Now()
	if out, err := w.newAgent("build").ask(t.Context(), "do it"); err != nil || out != "all done" || time.Since(from) < planWait {
		t.Fatalf("%q %v after %s", out, err, time.Since(from))
	}
	if !<-seen || w.waiting.Load() {
		t.Error("the wait was not marked, or still is")
	}
	if !strings.Contains(string(c.usage[0]), `"problem":"limit"`) || !strings.Contains(string(c.usage[0]), `"usd":2`) || strings.Contains(string(c.usage[1]), "problem") {
		t.Errorf("%s", c.usage)
	}
	if strings.Contains(told("in0"), "cut short") || !strings.Contains(told("in1"), "cut short") {
		t.Error("the second run does not know of the first")
	}
}

// An outage at Anthropic, or on the way there, is waited out.
func TestAnOutageIsWaitedOut(t *testing.T) {
	for _, bad := range []string{`"terminal_reason":"api_error","api_error_status":null`, `"api_error_status":529`} {
		c := newController(t, "build")
		c.left = 5
		w := inside(t, c)
		standIn(t, w, `[ $n != 0 ] || { echo '{"type":"result","is_error":true,'`+"'"+bad+"'"+`'}'; exit 1; }
`+good)
		if out, err := w.newAgent("build").ask(t.Context(), "do it"); err != nil || out != "all done" || len(c.usage) != 2 {
			t.Errorf("%s: %q %v", bad, out, err)
		}
	}
}

// Each of these ends the attempt without a word against the job, and none is tried again at once.
func TestClaudeCodeFails(t *testing.T) {
	for name, c := range map[string]struct{ script, says, problem string }{
		"login": {`echo '{"type":"result","is_error":true,"api_error_status":401,"result":"no"}'; exit 1`, "login was refused", `"problem":"login"`},
		"day":   {`echo '{"type":"result","subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":20}'; exit 1`, "budget is used up", `"usd":20`},
		"other": {`echo '{"type":"result","subtype":"error_during_execution","is_error":true}'; exit 1`, "error_during_execution", `"usd":0`},
		"none":  {`echo oops ` + login + `; exit 3`, "no result from Claude Code: exit 3: oops", ""},
	} {
		t.Run(name, func(t *testing.T) {
			ct := newController(t, "build")
			w := inside(t, ct)
			standIn(t, w, c.script)
			_, err := w.newAgent("build").ask(t.Context(), "x")
			if err == nil || errors.As(err, new(agentError)) || !strings.Contains(err.Error(), c.says) || w.waiting.Load() != (name == "day") {
				t.Errorf("%v, waiting %v", err, w.waiting.Load())
			}
			if c.problem == "" && len(ct.usage) != 0 || c.problem != "" && (len(ct.usage) != 1 || !strings.Contains(string(ct.usage[0]), c.problem)) {
				t.Errorf("%s", ct.usage)
			}
		})
	}
	w := inside(t, newController(t, "build"))
	standIn(t, w, good)
	w.spec.BudgetUSD = 0
	if _, err := w.newAgent("build").ask(t.Context(), "x"); !errors.Is(err, errDayOver) {
		t.Errorf("it ran without a budget: %v", err)
	}
}

// Work with the login in it is not sent on: it would be pushed for others to read.
func TestTheLoginIsNotCommitted(t *testing.T) {
	for do, wrong := range map[string]bool{
		`printf 'x\0%s' "$CLAUDE_CODE_OAUTH_TOKEN" >notes.txt`:                                                 true,
		`printf 'x\0%s' "$CLAUDE_CODE_OAUTH_TOKEN" >a.tmp`:                                                     false, // ignored by git
		`echo x >"a$CLAUDE_CODE_OAUTH_TOKEN.txt"`:                                                              true,
		`mkdir "$CLAUDE_CODE_OAUTH_TOKEN"; echo x >"$CLAUDE_CODE_OAUTH_TOKEN/b"`:                               true,
		`ln -s "/tmp/$CLAUDE_CODE_OAUTH_TOKEN" l`:                                                              true,
		`git config color.ui always; echo "$CLAUDE_CODE_OAUTH_TOKEN" >c`:                                       true,
		`git config diff.x.textconv true; echo '* diff=x' >.gitattributes; echo "$CLAUDE_CODE_OAUTH_TOKEN" >c`: true,
		`git config diff.external true; echo "$CLAUDE_CODE_OAUTH_TOKEN" >c`:                                    true,
		`echo '* -diff' >.gitattributes; echo "$CLAUDE_CODE_OAUTH_TOKEN" >c`:                                   true,
	} {
		c := newController(t, "build")
		w := inside(t, c)
		w.cfg.Checkpoint = 50 * time.Millisecond
		c.left = 5
		standIn(t, w, do+"; echo hi >new.txt; sleep 0.5\n"+good)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(err)
		}
		r, err := w.build(t.Context())
		if err != nil || (r.Outcome == "wrong") != wrong || wrong && (len(r.Bundle) != 0 || strings.Contains(r.Detail, login)) {
			t.Errorf("%s: %+v %v", do, r, err)
		}
		c.mu.Lock()
		if (len(c.checkpoints) == 0) != wrong {
			t.Errorf("%s: %d checkpoints were sent", do, len(c.checkpoints))
		}
		c.mu.Unlock()
	}
}
