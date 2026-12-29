package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// codexAgent runs the Codex CLI as OpenAI ships it, with a login out of the owner's pool. Codex speaks to OpenAI itself, through a tunnel of
// the controller, and renews its login itself. Whatever it runs can read the login, as it runs as the same user; only builds and reviews have
// one, and one attempt at a time.
type codexAgent struct {
	w      *worker
	system string
	said   string // the conversation so far; every run starts afresh
	over   bool   // nothing is left of today's budget
}

// errOtherLogin ends the attempt without a result: another login goes on with the job, and that costs the job nothing.
var errOtherLogin = errors.New("another login has to go on")

// codexOff are the features of Codex that are on by default and reach outside, bring in what others wrote, or wait for a person.
var codexOff = []string{"apps", "plugins", "remote_plugin", "hooks", "multi_agent", "image_generation", "goals", "browser_use", "browser_use_external", "in_app_browser",
	"computer_use", "tool_suggest", "skill_mcp_dependency_install", "workspace_dependencies", "statsig_gates"}

func (a *codexAgent) argv() []string {
	argv := []string{"codex", "exec", "--json", "--ephemeral", "--skip-git-repo-check",
		"--dangerously-bypass-approvals-and-sandbox", // the pod is the wall
		"--ignore-user-config", "--ignore-rules", "--web-search", "disabled", "--no-subagents"}
	for _, f := range codexOff {
		argv = append(argv, "--disable", f)
	}
	set := func(k string, v any) {
		b, _ := json.Marshal(v) // for a string, a list of strings or a boolean that is TOML too
		argv = append(argv, "-c", k+"="+string(b))
	}
	set("cli_auth_credentials_store", "file")
	set("developer_instructions", a.system)
	// Settings, instructions, skills, hooks and servers that the repository brings along are part of the work, not of the worker.
	places := []string{a.w.repo}
	if real, err := filepath.EvalSymlinks(a.w.repo); err == nil && real != a.w.repo {
		places = append(places, real)
	}
	for i, p := range places {
		b, _ := json.Marshal(p)
		places[i] = string(b) + `={trust_level="untrusted"}`
	}
	argv = append(argv, "-c", "projects={"+strings.Join(places, ",")+"}")
	set("project_doc_max_bytes", 0)
	set("skills.include_instructions", false)
	set("skills.bundled.enabled", false)
	set("allow_login_shell", false)
	set("analytics.enabled", false)
	set("shell_environment_policy.exclude", []string{"*PROXY*", "CODEX_HOME"}) // no command needs the way to OpenAI
	if a.w.spec.Model != "" {
		argv = append(argv, "-m", a.w.spec.Model)
	}
	return append(argv, "-")
}

func (a *codexAgent) env() ([]string, error) {
	u, err := url.Parse(a.w.cfg.URL)
	if err != nil {
		return nil, err
	}
	u.User = url.UserPassword("fleet", a.w.spec.ModelToken)
	return append(a.w.childEnv(), "CODEX_HOME="+a.w.login.home, "HTTPS_PROXY="+u.String(), "NO_PROXY=127.0.0.1,localhost",
		"TZ=UTC"), nil // Codex tells in local time until when a limit lasts
}

func (a *codexAgent) ask(ctx context.Context, prompt string) (string, error) {
	if a.w.spec.ModelToken == "" || a.w.spec.ModelToken == a.w.cfg.Token {
		return "", errors.New("a run of Codex needs a model-only token from the controller (model_token)")
	}
	a.said += prompt + "\n"
	answer, err := a.w.persist(ctx, a.said, a.once)
	if err != nil {
		return "", err
	}
	a.said += "\nYour answer was:\n" + answer + "\n\n"
	return answer, nil
}

// codexEvent is one line of `codex exec --json`.
type codexEvent struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Error   struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Text    string `json:"text"`
		Message string `json:"message"`
		Command string `json:"command"`
		Output  string `json:"aggregated_output"`
		Exit    *int   `json:"exit_code"`
		Changes []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"changes"`
	} `json:"item"`
	Usage struct {
		In     int64 `json:"input_tokens"`
		Cached int64 `json:"cached_input_tokens"`
		Write  int64 `json:"cache_write_input_tokens"`
		Out    int64 `json:"output_tokens"` // those of its thinking are in it
	} `json:"usage"`
}

func (a *codexAgent) once(ctx context.Context, say string) (string, error) {
	if a.over {
		return "", errDayOver
	}
	if why := a.w.login.isLost(); why != "" {
		return "", fmt.Errorf("%w: %s", errOtherLogin, why)
	}
	if err := a.w.login.fresh(); err != nil {
		return "", fmt.Errorf("a fresh home for Codex: %w", err)
	}
	env, err := a.env()
	if err != nil {
		return "", err
	}
	run, end := context.WithCancel(ctx)
	defer end()
	defer context.AfterFunc(a.w.login.gone, end)()
	res, err := a.w.procs.run(run, command{dir: a.w.repo, env: env, stdin: strings.NewReader(say), argv: a.argv(), apart: true, live: &codexShow{to: &a.w.show}})
	if err != nil && a.w.login.isLost() == "" {
		return "", err
	}
	_ = a.w.login.save(ctx, 40*time.Second) // the watcher does it too, and goes on if this fails
	var text, failed string
	var u api.Usage
	done := false
	for line := range bytes.Lines(res.stdout) {
		var e codexEvent
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		switch {
		case e.Type == "item.completed" && e.Item.Type == "agent_message":
			text = e.Item.Text
		case e.Type == "turn.completed":
			done = true
			u.In, u.Cached, u.Write, u.Out = u.In+e.Usage.In, u.Cached+e.Usage.Cached, u.Write+e.Usage.Write, u.Out+e.Usage.Out
		case e.Type == "turn.failed":
			failed = e.Error.Message
		case e.Type == "error":
			failed = e.Message
		}
	}
	if done {
		failed = "" // what went wrong on the way was got over
	} else if failed == "" {
		failed = fmt.Sprintf("no result: exit %d: %s", res.exit, tail(res.stderr, 500))
	}
	problem, until := loginProblem(failed, time.Now())
	strange, lost := a.w.login.odd(), a.w.login.isLost()
	if strange != "" || lost != "" {
		problem = "" // whatever Codex said then, it says nothing about the login, or nothing new
	}
	if u.Problem = problem; problem != "" {
		u.Why = tail(failed, 300)
		if !until.IsZero() {
			u.Until = until.Unix()
		}
	}
	if err := a.report(ctx, u); err != nil {
		return "", err
	}
	switch {
	case lost != "":
		return "", fmt.Errorf("%w: %s", errOtherLogin, lost)
	case strange != "":
		return "", fmt.Errorf("this run of Codex does not count: a command wrote %s in its home, from where Codex takes orders", strange)
	case problem != "":
		return "", fmt.Errorf("%w: %s", errOtherLogin, tail(failed, 300))
	case done && res.exit == 0:
		return redact.String(text), nil
	case done:
		return "", fmt.Errorf("run of Codex: exit %d: %s", res.exit, tail(res.stderr, 500))
	case tooLong.MatchString(failed):
		return "", agentError("Codex ran out of room: " + tail(failed, 300))
	case busy.MatchString(failed):
		return "", &statusError{http.StatusTooManyRequests, failed, time.Minute}
	case away.MatchString(failed):
		return "", &statusError{code: http.StatusBadGateway, body: failed}
	}
	return "", fmt.Errorf("run of Codex: %s", tail(failed, 500))
}

// Codex says in words only what went wrong. These are the words of version 0.180.0: a new version has to be compared with them. The tests with
// the real Codex do that for the most important.
var (
	loginDead = regexp.MustCompile(`(?i)access token could not be refreshed|sign in again|upgrade to Plus|unexpected status 40[13][^\n]*(?:incorrect api key|invalid_api_key|` +
		`api key[^\n]{0,40}(?:expired|revoked|disabled|deactivated)|account[^\n]{0,40}deactivated|token_(?:expired|revoked|invalidated)|invalidated oauth token|token (?:is|has been|was) (?:expired|revoked|invalidated))`)
	// "Invalidated oauth token" is told only when Codex has read the login anew and renewed it, and OpenAI still does not take it.
	//
	// Turned away for what may be the fault of the network, the model or OpenAI: nothing is known against the login, and nothing against the job.
	loginOdd  = regexp.MustCompile(`(?i)unexpected status 40[134]|last status: 40[134]|\(status 40[134]|region, or territory|blocked by cloudflare|no such model|model[^\n]{0,120}(?:not (?:available|supported|found|exist)|have access)`)
	limitUp   = regexp.MustCompile(`(?i)usage limit|spend(?:ing)? (?:cap|limit)|out of credits|quota exceeded`)
	limitTill = regexp.MustCompile(`(?i:try) again at ((?:[A-Z][a-z]{2} \d{1,2}(?:st|nd|rd|th), \d{4} )?\d{1,2}:\d{2} [AP]M)`)
	tooLong   = regexp.MustCompile(`(?i)context window`)
	busy      = regexp.MustCompile(`(?i)last status: 429|unexpected status 429|at capacity|high demand`)
	away      = regexp.MustCompile(`(?i)last status: 5\d\d|unexpected status 5\d\d|stream disconnected|connection failed|error sending request|timed? ?out|routing discovery|internal server error|overloaded`)
	nth       = regexp.MustCompile(`(\d)(?:st|nd|rd|th),`)
)

// loginProblem reads whether a failure is the login's: it is dead, or its limit is reached, and if Codex says so until when.
func loginProblem(text string, now time.Time) (problem string, until time.Time) {
	if limitUp.MatchString(text) {
		m := limitTill.FindStringSubmatch(text)
		if m == nil {
			return api.PlanUsedUp, until
		}
		now = now.UTC()
		if at, err := time.Parse("Jan 2, 2006 3:04 PM", nth.ReplaceAllString(m[1], "$1,")); err == nil {
			until = at
		} else if at, err := time.Parse("3:04 PM", m[1]); err == nil { // today
			until = time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, time.UTC)
		} else {
			return api.PlanUsedUp, until
		}
		return api.PlanUsedUp, until.Add(time.Minute) // the seconds were left out
	}
	if loginDead.MatchString(text) {
		return api.LoginRefused, until
	}
	if loginOdd.MatchString(text) {
		return api.LoginOdd, until
	}
	return "", until
}

// report tells the controller what a run used and what is wrong with the login.
func (a *codexAgent) report(ctx context.Context, u api.Usage) error {
	if u == (api.Usage{}) {
		return nil
	}
	left, err := a.w.reportUse(ctx, u)
	a.over = left.Over
	return err
}

// codexShow reads what `codex exec --json` prints and shows it in words.
type codexShow struct {
	to   *show
	line []byte
	said map[string]bool // commands that were shown when they began
}

func (c *codexShow) Write(p []byte) (int, error) {
	c.line = lines(c.line, p, c.event)
	return len(p), nil
}

func (c *codexShow) event(line []byte) {
	var e codexEvent
	if json.Unmarshal(line, &e) != nil {
		return
	}
	switch it := e.Item; {
	case e.Type == "error":
		c.to.say("Codex: %s", strings.TrimSpace(e.Message))
	case it.Type == "command_execution":
		if c.said == nil {
			c.said = map[string]bool{}
		}
		if !c.said[it.ID] {
			c.said[it.ID] = true
			c.to.say("$ %s", shellCommand(it.Command))
		}
		if e.Type != "item.completed" {
			return
		}
		if it.Output != "" {
			_, _ = fmt.Fprintf(c.to, "%s\n", middleOut([]byte(it.Output), 1500))
		}
		if it.Exit != nil && *it.Exit != 0 {
			_, _ = fmt.Fprintf(c.to, "[exit %d]\n", *it.Exit)
		}
	case e.Type != "item.completed":
	case it.Type == "agent_message":
		c.to.say("Codex: %s", strings.TrimSpace(it.Text))
	case it.Type == "file_change":
		var files []string
		for _, f := range it.Changes {
			files = append(files, f.Kind+" "+f.Path)
		}
		c.to.say("%s", strings.Join(files, ", "))
	case it.Type == "error":
		c.to.say("Codex: %s", strings.TrimSpace(it.Message))
	}
}

var shellCall = regexp.MustCompile(`^(?:/usr)?/bin/(?:ba)?sh -l?c `)

// shellCommand is what stands in `/bin/bash -c '...'`, where Codex has quoted it as one word for a shell.
func shellCommand(s string) string {
	word := s[len(shellCall.FindString(s)):]
	if word == s {
		return s
	}
	var out strings.Builder
	quote := byte(0)
	for i := 0; i < len(word); i++ {
		switch c := word[i]; {
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(word) && (quote == 0 || strings.IndexByte("\"\\$`", word[i+1]) >= 0):
			i++
			out.WriteByte(word[i])
		case quote == 0 && (c == ' ' || c == '\n'):
			return s // more than one word: not what is expected here
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}
