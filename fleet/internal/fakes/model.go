package fakes

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
)

// Script says what the fake model does for one job. The last entry of each list repeats.
type Script struct {
	Build  [][]string `json:"build"` // the shell commands of each try
	Review []Verdict  `json:"review"`
}

// Verdict is the final text of a review.
type Verdict struct {
	Approve  bool   `json:"approve"`
	Security string `json:"security"` // pass or fail; a script may leave it out for pass
	Findings string `json:"findings"`
	Notes    string `json:"notes,omitempty"`
}

// ModelState is what /_fake/state shows.
type ModelState struct {
	Calls          int            `json:"calls"`
	Roles          map[string]int `json:"roles"`
	Jobs           map[string]int `json:"jobs"`
	Injected       map[string]int `json:"injected"`
	MaxConcurrency int            `json:"max_concurrency"`
}

// Model speaks the Anthropic Messages API and plays back scripts. It keeps no state between calls: the conversation says how far
// a job is.
type Model struct {
	Scripts    string // directory of <job key, / as __>.json; may be empty
	Key        string
	Latency    time.Duration
	Overloaded float64 // probability of 529
	Broken     float64 // probability of 500

	mu   sync.Mutex
	busy int
	st   ModelState
}

func (m *Model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/_fake/state" {
		m.mu.Lock()
		defer m.mu.Unlock()
		reply(w, 200, m.st)
		return
	}
	if r.URL.Path != "/v1/messages" || r.Method != http.MethodPost {
		modelError(w, 404, "not_found_error", "Not found")
		return
	}
	m.count(func() {
		m.busy++
		m.st.Calls++
		m.st.MaxConcurrency = max(m.st.MaxConcurrency, m.busy)
	})
	defer m.count(func() { m.busy-- })
	if m.Key == "" || r.Header.Get("X-Api-Key") != m.Key {
		modelError(w, 401, "authentication_error", "invalid x-api-key")
		return
	}
	if r.Header.Get("Anthropic-Version") == "" {
		modelError(w, 400, "invalid_request_error", "anthropic-version: header is required")
		return
	}
	body, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 32<<20)
	if err != nil {
		modelError(w, 413, "request_too_large", err.Error())
		return
	}
	select {
	case <-time.After(m.Latency):
	case <-r.Context().Done():
		return
	}
	switch p := rand.Float64(); {
	case p < m.Overloaded:
		m.count(func() { m.st.Injected["529"]++ })
		modelError(w, 529, "overloaded_error", "Overloaded")
		return
	case p < m.Overloaded+m.Broken:
		m.count(func() { m.st.Injected["500"]++ })
		modelError(w, 500, "api_error", "Internal server error")
		return
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		modelError(w, 400, "invalid_request_error", err.Error())
		return
	}
	block, stop, err := m.next(&req)
	if err != nil {
		modelError(w, 400, "invalid_request_error", err.Error())
		return
	}
	id := fmt.Sprintf("msg_fake%016x", rand.Uint64())
	in, out := len(body)/4+1, len(block.Text)/4+len(block.Input)/4+12
	w.Header().Set("Request-Id", "req_"+id[4:])
	message := map[string]any{"id": id, "type": "message", "role": "assistant", "model": req.Model, "content": []any{block},
		"stop_reason": stop, "stop_sequence": nil, "usage": usage(in, out)}
	if !req.Stream {
		reply(w, 200, message)
		return
	}
	stream(w, message, block, stop, in, out)
}

func (m *Model) count(change func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st.Roles == nil {
		m.st.Roles, m.st.Jobs, m.st.Injected = map[string]int{}, map[string]int{}, map[string]int{}
	}
	change()
}

type request struct {
	Model     string  `json:"model"`
	MaxTokens int     `json:"max_tokens"`
	Stream    bool    `json:"stream"`
	System    content `json:"system"`
	Messages  []struct {
		Role    string  `json:"role"`
		Content content `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
}

// content is a string or a list of blocks.
type content []block

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
}

func (c *content) UnmarshalJSON(data []byte) error {
	var text string
	if json.Unmarshal(data, &text) == nil {
		*c = content{{Type: "text", Text: text}}
		return nil
	}
	return json.Unmarshal(data, (*[]block)(c))
}

var (
	jobLine  = regexp.MustCompile(`(?m)^Job: *(\S+)\s*$`)
	tryLine  = regexp.MustCompile(`(?m)^Try: *(\d+)\s*$`)
	roleLine = regexp.MustCompile(`(?m)^Role: *(build|review)\s*$`)
	jobKey   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*(/[A-Za-z0-9][A-Za-z0-9_.-]*)*$`)
)

// next checks the conversation the way the real API does and picks the next step.
func (m *Model) next(req *request) (block, string, error) {
	none := block{}
	if req.Model == "" || req.MaxTokens <= 0 || len(req.Messages) == 0 {
		return none, "", fmt.Errorf("model, max_tokens and messages are required")
	}
	var text strings.Builder // the first match of each line wins, so the caller's header beats anything quoted below it
	add := func(c content) {
		for _, b := range c {
			if b.Type == "text" {
				text.WriteString(b.Text + "\n")
			}
		}
	}
	add(req.System)
	done := 0
	waiting := map[string]bool{}
	for i, msg := range req.Messages {
		if msg.Role != "user" && msg.Role != "assistant" || i == 0 && msg.Role != "user" {
			return none, "", fmt.Errorf("messages.%d: unexpected role %q", i, msg.Role)
		}
		for _, b := range msg.Content {
			if b.Type == "tool_result" {
				if !waiting[b.ToolUseID] {
					return none, "", fmt.Errorf("messages.%d: unexpected tool_use_id %q in tool_result", i, b.ToolUseID)
				}
				delete(waiting, b.ToolUseID)
			}
		}
		if len(waiting) > 0 {
			return none, "", fmt.Errorf("messages.%d: tool_use ids without tool_result blocks immediately after", i)
		}
		if msg.Role == "user" {
			add(msg.Content)
			continue
		}
		for _, b := range msg.Content {
			if b.Type == "tool_use" {
				waiting[b.ID] = true
				done++
			}
		}
	}
	if len(waiting) > 0 {
		return none, "", fmt.Errorf("the last tool_use has no tool_result")
	}
	find := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(text.String()); m != nil {
			return m[1]
		}
		return ""
	}
	key, role := find(jobLine), find(roleLine)
	if !jobKey.MatchString(key) || role == "" {
		return none, "", fmt.Errorf(`fake model: needs the lines "Job: <key>" and "Role: build|review"`)
	}
	try := 1
	if n, err := strconv.Atoi(find(tryLine)); err == nil && n > 0 {
		try = n
	}
	script, err := m.script(key)
	if err != nil {
		return none, "", err
	}
	m.count(func() { m.st.Roles[role]++; m.st.Jobs[key]++ })
	if role == "review" {
		v := Verdict{Approve: true, Findings: "No problems found."}
		if n := len(script.Review); n > 0 {
			v = script.Review[min(try, n)-1]
		}
		if v.Security == "" {
			v.Security = "pass"
		}
		answer, _ := json.Marshal(v)
		return block{Type: "text", Text: string(answer)}, "end_turn", nil
	}
	file := "fleet-demo/" + key + ".txt"
	commands := []string{fmt.Sprintf("mkdir -p '%s' && echo '%s try %d' > '%s'", filepath.Dir(file), key, try, file)}
	if n := len(script.Build); n > 0 {
		commands = script.Build[min(try, n)-1]
	}
	if done >= len(commands) {
		return block{Type: "text", Text: "Done with " + key + "."}, "end_turn", nil
	}
	offered := false
	for _, t := range req.Tools {
		offered = offered || t.Name == "bash"
	}
	if !offered {
		return none, "", fmt.Errorf("fake model: a build needs the bash tool")
	}
	input, _ := json.Marshal(map[string]string{"command": commands[done]})
	return block{Type: "tool_use", ID: fmt.Sprintf("toolu_fake%016x", rand.Uint64()), Name: "bash", Input: input}, "tool_use", nil
}

func (m *Model) script(key string) (s Script, err error) {
	if m.Scripts == "" {
		return s, nil
	}
	name := strings.ReplaceAll(key, "/", "__") + ".json"
	data, err := os.ReadFile(filepath.Join(m.Scripts, name))
	if os.IsNotExist(err) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	if err != nil {
		err = fmt.Errorf("fake model: script %s: %w", name, err)
	}
	return s, err
}

func usage(in, out int) map[string]int {
	return map[string]int{"input_tokens": in, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0, "output_tokens": out}
}

func stream(w http.ResponseWriter, message map[string]any, b block, stop string, in, out int) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	send := func(kind string, v map[string]any) {
		v["type"] = kind
		data, _ := json.Marshal(v)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data)
		_ = http.NewResponseController(w).Flush()
	}
	message["content"], message["stop_reason"], message["usage"] = []any{}, nil, usage(in, 1)
	send("message_start", map[string]any{"message": message})
	start := map[string]any{"type": "text", "text": ""}
	whole, deltaType, field := b.Text, "text_delta", "text"
	if b.Type == "tool_use" {
		start = map[string]any{"type": "tool_use", "id": b.ID, "name": b.Name, "input": struct{}{}}
		whole, deltaType, field = string(b.Input), "input_json_delta", "partial_json"
	}
	send("content_block_start", map[string]any{"index": 0, "content_block": start})
	send("ping", map[string]any{})
	runes := []rune(whole)
	for len(runes) > 0 {
		n := min(40, len(runes))
		send("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": deltaType, field: string(runes[:n])}})
		runes = runes[n:]
	}
	send("content_block_stop", map[string]any{"index": 0})
	send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": out}})
	send("message_stop", map[string]any{})
}

func modelError(w http.ResponseWriter, code int, kind, message string) {
	reply(w, code, map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": message}})
}
