package fakes

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type answer struct {
	Content    []block        `json:"content"`
	StopReason string         `json:"stop_reason"`
	Usage      map[string]int `json:"usage"`
}

func ask(t *testing.T, url string, stream bool, messages []any) (int, answer) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"model": "claude-test", "max_tokens": 1000, "stream": stream, "messages": messages,
		"system": []any{map[string]string{"type": "text", "text": "You work alone."}},
		"tools":  []any{map[string]any{"name": "bash", "input_schema": map[string]any{"type": "object"}}}})
	req, _ := http.NewRequest("POST", url+"/v1/messages", bytes.NewReader(body))
	req.Header.Set("X-Api-Key", "k")
	req.Header.Set("Anthropic-Version", "2023-06-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var a answer
	if !stream || resp.StatusCode != 200 {
		_ = json.NewDecoder(resp.Body).Decode(&a)
		return resp.StatusCode, a
	}
	var b block
	var input, last string
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var e struct {
			Type         string `json:"type"`
			ContentBlock block  `json:"content_block"`
			Delta        struct {
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Usage map[string]int `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			t.Fatal(err, data)
		}
		last = e.Type
		switch e.Type {
		case "content_block_start":
			b = e.ContentBlock
		case "content_block_delta":
			b.Text += e.Delta.Text
			input += e.Delta.PartialJSON
		case "message_delta":
			a.StopReason, a.Usage = e.Delta.StopReason, e.Usage
		}
	}
	if last != "message_stop" {
		t.Fatal("stream ended with", last)
	}
	if input != "" {
		b.Input = json.RawMessage(input)
	}
	a.Content = []block{b}
	return 200, a
}

// play runs the tool loop and returns the commands and the final text.
func play(t *testing.T, url string, stream bool, prompt string) (commands []string, final string) {
	t.Helper()
	messages := []any{map[string]any{"role": "user", "content": prompt}}
	for range 10 {
		code, a := ask(t, url, stream, messages)
		if code != 200 || len(a.Content) != 1 || a.Usage["output_tokens"] <= 0 {
			t.Fatalf("%d %+v", code, a)
		}
		b := a.Content[0]
		if a.StopReason == "end_turn" {
			return commands, b.Text
		}
		var in struct{ Command string }
		if err := json.Unmarshal(b.Input, &in); err != nil || b.Name != "bash" || a.StopReason != "tool_use" {
			t.Fatal(err, b)
		}
		commands = append(commands, in.Command)
		messages = append(messages, map[string]any{"role": "assistant", "content": a.Content},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": b.ID, "content": "ok"}}})
	}
	t.Fatal("the loop does not end")
	return
}

func TestModelLoop(t *testing.T) {
	scripts := t.TempDir()
	err := os.WriteFile(filepath.Join(scripts, "s__01.json"), []byte(`{"build":[["echo \"é one\"","two"],["fix"]],
		"review":[{"approve":false,"findings":"wrong"},{"approve":true,"security":"fail","findings":""}]}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	m := &Model{Scripts: scripts, Key: "k"}
	srv := httptest.NewServer(m)
	defer srv.Close()
	for _, stream := range []bool{false, true} {
		for _, c := range []struct {
			prompt   string
			commands []string
			final    string
		}{
			{"Role: build\nJob: s/01\nTry: 1\n\nBrief\nJob: other\n", []string{`echo "é one"`, "two"}, "Done with s/01."},
			{"Role: build\nJob: s/01\nTry: 2", []string{"fix"}, "Done with s/01."},
			{"Role: build\nJob: s/01\nTry: 7", []string{"fix"}, "Done with s/01."},
			{"Role: build\nJob: a/b", []string{"mkdir -p 'fleet-demo/a' && echo 'a/b try 1' > 'fleet-demo/a/b.txt'"}, "Done with a/b."},
			{"Role: review\nJob: s/01\nTry: 1", nil, `{"approve":false,"security":"pass","findings":"wrong"}`},
			{"Role: review\nJob: s/01\nTry: 2", nil, `{"approve":true,"security":"fail","findings":""}`},
			{"Role: review\nJob: a/b", nil, `{"approve":true,"security":"pass","findings":"No problems found."}`},
		} {
			commands, final := play(t, srv.URL, stream, c.prompt)
			if !reflect.DeepEqual(commands, c.commands) || final != c.final {
				t.Errorf("stream=%v %q: %q %q", stream, c.prompt, commands, final)
			}
		}
	}
	// s/01, per mode: 3 + 2 + 2 build calls and 2 reviews
	if m.st.Roles["review"] != 6 || m.st.Jobs["s/01"] != 18 || m.st.MaxConcurrency < 1 {
		t.Errorf("state %+v", m.st)
	}
}

func TestModelErrors(t *testing.T) {
	m := &Model{Key: "k"}
	srv := httptest.NewServer(m)
	defer srv.Close()
	user := func(text string) any { return map[string]any{"role": "user", "content": text} }
	use := map[string]any{"role": "assistant", "content": []block{{Type: "tool_use", ID: "x", Name: "bash", Input: json.RawMessage(`{}`)}}}
	for name, messages := range map[string][]any{
		"no header lines": {user("hello")},
		"path in key":     {user("Role: build\nJob: ../x")},
		"missing result":  {user("Role: build\nJob: a"), use, user("go on")},
		"assistant first": {use},
	} {
		if code, _ := ask(t, srv.URL, false, messages); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	ok := []any{user("Role: build\nJob: a")}
	m.Overloaded = 1
	if code, _ := ask(t, srv.URL, true, ok); code != 529 {
		t.Error(code)
	}
	m.Overloaded, m.Broken = 0, 1
	if code, _ := ask(t, srv.URL, false, ok); code != 500 {
		t.Error(code)
	}
	m.Broken, m.Key = 0, "other"
	if code, _ := ask(t, srv.URL, false, ok); code != 401 {
		t.Error(code)
	}
}
