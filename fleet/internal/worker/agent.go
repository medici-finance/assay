package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/redact"
)

const (
	defaultModel = "claude-opus-5-6"
	maxTurns     = 300
	maxTokens    = 16000 // raised once to maxTokensTop when a reply is cut off
	maxTokensTop = 32000
	toolOutput   = 30 << 10
	maxToolTime  = 30 * time.Minute
)

// agentError is a failure of the agent's work itself, not of the infrastructure around it.
type agentError string

func (e agentError) Error() string { return string(e) }

// agent answers prompts; later prompts continue the same conversation.
type agent interface {
	ask(ctx context.Context, prompt string) (string, error)
}

func (w *worker) newAgent(role string) agent {
	system := systemPrompt(role)
	if w.login != nil {
		return &codexAgent{w: w, system: system}
	}
	if w.spec.Login != "" {
		return &claudeAgent{w: w, system: system, budget: w.spec.BudgetUSD}
	}
	if w.cfg.AgentCmd != "" {
		return &cmdAgent{w: w, system: system}
	}
	return &loopAgent{w: w, system: system}
}

// loopAgent is the built-in agent: the Messages API with one bash tool. The conversation is only ever
// appended to, and replies go back byte for byte, which prompt caching and thinking blocks need.
type loopAgent struct {
	w        *worker
	system   string
	messages []message
	turns    int
}

type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type block struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type reply struct {
	Content    json.RawMessage `json:"content"`
	StopReason string          `json:"stop_reason"`
	blocks     []block
}

type toolResult struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error,omitempty"`
}

var bashTool = json.RawMessage(`[{"name":"bash","description":"Run a bash command in the repository root and return its combined stdout and stderr and its exit status. Each call is a new shell. Everything a call leaves running in the background is killed when the call returns. Long output keeps its start and end.","input_schema":{"type":"object","properties":{"command":{"type":"string","description":"The bash command"},"timeout_secs":{"type":"integer","description":"Time limit in seconds, 600 when left out, at most 1800"}},"required":["command"],"additionalProperties":false}}]`)

func (a *loopAgent) ask(ctx context.Context, prompt string) (string, error) {
	a.messages = append(a.messages, message{"user", prompt})
	for ; a.turns < maxTurns; a.turns++ {
		r, err := a.send(ctx)
		if err != nil {
			return "", err
		}
		for _, b := range r.blocks {
			if b.Type == "text" {
				a.w.show.say("Model: %s", strings.TrimSpace(b.Text))
			}
		}
		if len(r.blocks) > 0 {
			a.messages = append(a.messages, message{"assistant", r.Content})
		}
		switch r.StopReason {
		case "end_turn", "stop_sequence":
			var text strings.Builder
			for _, b := range r.blocks {
				if b.Type == "text" {
					text.WriteString(b.Text)
				}
			}
			return text.String(), nil
		case "tool_use":
			var results []toolResult
			for _, b := range r.blocks {
				if b.Type == "tool_use" {
					out, bad, err := a.w.tool(ctx, b)
					if err != nil {
						return "", err
					}
					results = append(results, toolResult{"tool_result", b.ID, out, bad})
				}
			}
			if len(results) == 0 {
				return "", errors.New("model stopped for a tool but named none")
			}
			a.messages = append(a.messages, message{"user", results}) // all in one message
		case "pause_turn": // send again as it is
		case "refusal":
			return "", agentError("the model declined this work")
		case "max_tokens":
			return "", agentError(fmt.Sprintf("one model reply was longer than %d tokens; work in smaller steps", maxTokensTop))
		case "model_context_window_exceeded":
			return "", agentError("the work did not fit the model's context window")
		default:
			return "", fmt.Errorf("unknown stop reason %q", r.StopReason)
		}
	}
	return "", agentError(fmt.Sprintf("no end after %d turns", maxTurns))
}

// send makes one model call. A reply cut off at the token limit is thrown away, with any half-written
// tool call in it, and asked for once more with a higher limit.
func (a *loopAgent) send(ctx context.Context) (r reply, err error) {
	model := a.w.spec.Model
	if model == "" {
		model = defaultModel
	}
	for _, limit := range []int{maxTokens, maxTokensTop} {
		var body bytes.Buffer
		enc := json.NewEncoder(&body)
		enc.SetEscapeHTML(false)
		if err = enc.Encode(map[string]any{
			"model": model, "max_tokens": limit, "system": a.system, "tools": bashTool,
			"messages": a.messages, "cache_control": map[string]string{"type": "ephemeral"},
		}); err != nil {
			return r, err
		}
		var b []byte
		err = a.w.retry(ctx, func() (err error) {
			b, err = a.w.call(ctx, http.MethodPost, "/model/v1/messages", "application/json", body.Bytes(), 20*time.Minute)
			return err
		})
		var se *statusError
		if errors.As(err, &se) && (se.code == http.StatusBadRequest || se.code == http.StatusRequestEntityTooLarge) {
			return r, agentError("the model refused the request: " + se.Error())
		}
		if err != nil {
			return r, err
		}
		r = reply{}
		if err = json.Unmarshal(b, &r); err == nil {
			err = json.Unmarshal(r.Content, &r.blocks)
		}
		if err != nil {
			return r, fmt.Errorf("model reply: %w", err)
		}
		if r.StopReason != "max_tokens" {
			break
		}
	}
	return r, nil
}

// toolTime is the time that the model asked for, as far as it gets it.
func toolTime(secs float64) time.Duration {
	return min(maxToolTime, time.Duration(min(secs, 1e6)*float64(time.Second)))
}

// tool runs one bash call. bad marks a call that gave no answer; an error ends the attempt.
func (w *worker) tool(ctx context.Context, b block) (out string, bad bool, err error) {
	var in struct {
		Command     string  `json:"command"`
		TimeoutSecs float64 `json:"timeout_secs"`
	}
	if b.Name != "bash" {
		return "unknown tool " + b.Name, true, nil
	}
	if err := json.Unmarshal(b.Input, &in); err != nil || strings.TrimSpace(in.Command) == "" {
		return "invalid input: `command` must be a non-empty string and `timeout_secs` a number", true, nil
	}
	timeout := w.cfg.RowTimeout
	if in.TimeoutSecs > 0 {
		timeout = toolTime(in.TimeoutSecs)
	}
	w.show.say("$ %s", in.Command)
	res, err := w.procs.run(ctx, command{dir: w.repo, env: w.childEnv(), argv: []string{"bash", "-c", in.Command}, timeout: timeout, live: &w.show})
	if ctx.Err() != nil {
		return "", false, err
	}
	if err != nil { // e.g. the agent deleted the directory it works in
		return "could not run: " + err.Error(), true, nil
	}
	text := middleOut(res.output, toolOutput)
	if res.timedOut {
		return fmt.Sprintf("%s\n[killed after %s]", text, timeout), true, nil
	}
	return fmt.Sprintf("%s\n[exit %d]", text, res.exit), false, nil
}

// cmdAgent runs an outside agent, such as `claude -p`, with the prompt on stdin. That agent talks to the
// model through the controller with a token that is good for model calls only. It never gets the attempt token,
// with which it could send the result itself.
type cmdAgent struct {
	w      *worker
	system string
	said   string // the conversation so far; every run starts afresh
}

func (a *cmdAgent) ask(ctx context.Context, prompt string) (string, error) {
	if a.w.spec.ModelToken == "" || a.w.spec.ModelToken == a.w.cfg.Token {
		return "", errors.New("FLEET_AGENT_CMD needs a model-only token from the controller (model_token)")
	}
	a.said += prompt + "\n"
	env := append(a.w.childEnv(), "ANTHROPIC_BASE_URL="+a.w.cfg.URL+"/model", "ANTHROPIC_AUTH_TOKEN="+a.w.spec.ModelToken)
	if a.w.spec.Model != "" {
		env = append(env, "ANTHROPIC_MODEL="+a.w.spec.Model)
	}
	res, err := a.w.procs.run(ctx, command{dir: a.w.repo, env: env, stdin: strings.NewReader(a.system + "\n\n" + a.said),
		argv: []string{"bash", "-c", a.w.cfg.AgentCmd}, live: &a.w.show})
	if err != nil {
		return "", err
	}
	if res.exit != 0 {
		return "", fmt.Errorf("agent command: exit %d: %s", res.exit, tail(res.output, 500))
	}
	answer := redact.String(string(res.output))
	a.said += "\nYour answer was:\n" + answer + "\n\n"
	return answer, nil
}
