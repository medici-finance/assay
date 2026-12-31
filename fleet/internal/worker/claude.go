package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// planWait is the pause after Anthropic has said that the plan's limit is reached. A variable for the tests.
var planWait = 5 * time.Minute

// errDayOver ends the attempt without a result: that is not the job's fault, and it goes on when there is a new budget.
var errDayOver = errors.New("today's model budget is used up")

// claudeAgent runs Claude Code as Anthropic ships it, logged in with the owner's subscription. That login works in no other program, and
// Claude Code speaks to Anthropic itself, through a tunnel of the controller. Whatever it runs can read the login, as it runs as the same
// user; only builds and reviews have it.
type claudeAgent struct {
	w      *worker
	system string
	said   string // the conversation so far; every run starts afresh
	budget float64
}

// claudeResult is the last line that `claude -p --output-format stream-json` prints.
type claudeResult struct {
	Type    string  `json:"type"`
	Subtype string  `json:"subtype"`
	IsError bool    `json:"is_error"`
	Status  int     `json:"api_error_status"`
	Reason  string  `json:"terminal_reason"`
	Result  string  `json:"result"`
	USD     float64 `json:"total_cost_usd"`
	Usage   struct {
		In     int64 `json:"input_tokens"`
		Write  int64 `json:"cache_creation_input_tokens"`
		Cached int64 `json:"cache_read_input_tokens"`
		Out    int64 `json:"output_tokens"`
	} `json:"usage"`
}

func (a *claudeAgent) argv() []string {
	argv := []string{"claude", "-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence",
		"--permission-mode", "bypassPermissions", // the pod is the wall
		"--tools", "Bash,Read,Edit,Write,Glob,Grep",
		// Settings, hooks and servers that the repository brings along are part of the work, not of the worker.
		"--setting-sources", "user", "--strict-mcp-config", "--disable-slash-commands",
		"--max-budget-usd", strconv.FormatFloat(a.budget, 'f', 4, 64), "--system-prompt", a.system}
	if a.w.spec.Model != "" {
		argv = append(argv, "--model", a.w.spec.Model)
	}
	return argv
}

func (a *claudeAgent) env() ([]string, error) {
	u, err := url.Parse(a.w.cfg.URL)
	if err != nil {
		return nil, err
	}
	u.User = url.UserPassword("fleet", a.w.spec.ModelToken)
	return append(a.w.childEnv(), "CLAUDE_CODE_OAUTH_TOKEN="+a.w.spec.Login, "HTTPS_PROXY="+u.String(), "NO_PROXY=127.0.0.1,localhost",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1"), nil
}

func (a *claudeAgent) ask(ctx context.Context, prompt string) (string, error) {
	if a.w.spec.ModelToken == "" || a.w.spec.ModelToken == a.w.cfg.Token {
		return "", errors.New("a subscription needs a model-only token from the controller (model_token)")
	}
	a.said += prompt + "\n"
	answer, err := a.w.persist(ctx, a.said, a.once)
	if err != nil {
		return "", err
	}
	a.said += "\nYour answer was:\n" + answer + "\n\n"
	return answer, nil
}

// persist lets an outside agent answer what was said so far, and starts it again after a failure that may pass (a statusError).
func (w *worker) persist(ctx context.Context, said string, once func(ctx context.Context, say string) (string, error)) (answer string, err error) {
	var final error // retry would repeat it
	first := true
	err = w.retry(ctx, func() error {
		say := said
		if !first && w.spec.Kind == "build" {
			say += "\nAn earlier run was cut short. What it had changed is still in the working tree: look at that first and go on from there.\n"
		}
		first = false
		var err error
		var again *statusError
		if answer, err = once(ctx, say); err != nil && !errors.As(err, &again) {
			final = err
			return nil
		}
		return err
	})
	if final != nil {
		// retry took it for an answer, and forgot what it had been waiting for.
		w.waiting.Store(errors.Is(final, errDayOver))
		return "", final
	}
	if err != nil {
		return "", err
	}
	return answer, nil
}

func (a *claudeAgent) once(ctx context.Context, say string) (string, error) {
	if a.budget <= 0 {
		return "", errDayOver
	}
	env, err := a.env()
	if err != nil {
		return "", err
	}
	res, err := a.w.procs.run(ctx, command{dir: a.w.repo, env: env, stdin: strings.NewReader(say), argv: a.argv(), apart: true, live: &claudeShow{to: &a.w.show}})
	if err != nil {
		return "", err
	}
	var r claudeResult
	out := bytes.TrimSpace(res.stdout)
	if err := json.Unmarshal(out[bytes.LastIndexByte(out, '\n')+1:], &r); err != nil || r.Type != "result" {
		return "", fmt.Errorf("no result from Claude Code: exit %d: %s", res.exit, tail(redact.String(string(res.output)), 500))
	}
	u := api.Usage{USD: max(r.USD, 0), In: r.Usage.In + r.Usage.Write + r.Usage.Cached, Out: r.Usage.Out}
	refused := r.IsError && (r.Status == http.StatusUnauthorized || r.Status == http.StatusForbidden)
	limited := r.IsError && r.Status == http.StatusTooManyRequests
	switch {
	case refused:
		u.Problem = api.LoginRefused
	case limited:
		u.Problem = api.PlanUsedUp
	}
	if err := a.report(ctx, u); err != nil {
		return "", err
	}
	text := redact.String(r.Result)
	switch {
	case r.Subtype == "error_max_budget_usd":
		return "", errDayOver
	case refused:
		return "", fmt.Errorf("the subscription's login was refused: %s", tail(text, 300))
	case limited:
		return "", &statusError{http.StatusTooManyRequests, text, planWait}
	case r.IsError && r.Reason == "api_error" && r.Status == 0: // Anthropic was not reached
		return "", &statusError{code: http.StatusBadGateway, body: text}
	case r.IsError && (r.Status >= 500 || r.Status == http.StatusRequestTimeout):
		return "", &statusError{code: r.Status, body: text}
	case r.IsError || res.exit != 0:
		return "", fmt.Errorf("run of Claude Code: %s, exit %d: %s", r.Subtype, res.exit, tail(text, 500))
	}
	return text, nil
}

// report tells the controller what a run used and learns what is left of the day.
func (a *claudeAgent) report(ctx context.Context, u api.Usage) error {
	left, err := a.w.reportUse(ctx, u)
	if err == nil {
		a.budget = left.USD
	}
	return err
}

func (w *worker) reportUse(ctx context.Context, u api.Usage) (left api.Left, err error) {
	body, err := json.Marshal(u)
	if err != nil {
		return left, err
	}
	err = w.retry(ctx, func() error {
		b, err := w.call(ctx, http.MethodPost, "/attempt/usage", "application/json", body, time.Minute)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, &left)
	})
	return left, err
}

// holdsLogin says whether what the work adds contains the login, or one that it had before it was renewed, which would then be sent on for
// others to read: in a file, in its name or in the target of a link. A diff shows all three.
func (w *worker) holdsLogin(ctx context.Context, commit string) (bool, error) {
	secrets := w.login.all()
	if w.spec.Login != "" {
		secrets = append(secrets, w.spec.Login)
	}
	if len(secrets) == 0 {
		return false, nil
	}
	const look = `git diff -a --no-color --no-ext-diff --no-textconv --no-renames "$1" "$2" | grep -c -a -F -f <(printf '%s\n' "$LOGIN") >/dev/null; s=("${PIPESTATUS[@]}"); [ "${s[0]}" = 0 ] || exit 2; exit "${s[1]}"`
	env := append(w.childEnv(), "GIT_CONFIG_NOSYSTEM=1", "LOGIN="+strings.Join(secrets, "\n"))
	res, err := w.procs.run(ctx, command{dir: w.repo, env: env, argv: []string{"bash", "-c", look, "bash", w.spec.Base, commit}})
	if err != nil {
		return false, err
	}
	if res.exit > 1 {
		return false, fmt.Errorf("looking for the login: exit %d: %s", res.exit, tail(redact.String(string(res.output)), 300))
	}
	return res.exit == 0, nil
}
