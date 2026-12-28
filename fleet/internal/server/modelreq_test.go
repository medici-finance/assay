package server

import (
	"io"
	"strings"
	"testing"
)

// All that an agent may send, one of each kind. A name that stands twice counts only in a tool's input, which is data to the provider.
const wholeRequest = `{"model":"asked","max_tokens":7,"stream":true,"temperature":0,"thinking":{"type":"adaptive"},"top_k":5,"top_p":0.5,"stop_sequences":["a","b"],` +
	`"metadata":{"user_id":"u"},"tool_choice":{"type":"auto"},"cache_control":{"type":"ephemeral","ttl":"5m"},` +
	`"diagnostics":{"a":[1]},"fallbacks":[{"model":"x"}],"inference_geo":"x","service_tier":"x","speed":"fast",` +
	`"output_config":{"effort":"high","format":{"type":"json_schema","schema":{"url":1,"url":2}}},` +
	`"context_management":{"note":[["x"]],"edits":[{"keep":"all","type":"clear_thinking_20251015"}]},` +
	`"tools":[{"name":"a","input_schema":{"url":{}},"input_examples":[{"url":"x"}]},{"type":"memory_20250818","name":"m"}],` +
	`"system":[{"type":"text","text":"x"}],"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"thinking","thinking":"x","signature":"s"},` +
	`{"type":"redacted_thinking","data":"x"},{"type":"tool_use","id":"i","name":"n","input":{"a":[1,{"url":"x"}],"a":2}}]},` +
	`{"role":"user","content":[{"type":"tool_result","tool_use_id":"i","content":[{"type":"text","text":"x"},{"type":"tool_reference","tool_name":"x"}]},` +
	`{"type":"search_result","source":"a label","title":"t","content":[{"type":"text","text":"x"}]},` +
	`{"type":"document","source":{"type":"text","media_type":"text/plain","data":"x"}},{"type":"document","source":{"type":"content","content":[{"type":"text","text":"x"}]}},` +
	`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}},{"type":"tool_removal","tool":{"type":"tool_reference","name":"x"}},` +
	`{"type":"tool_addition","tool":{"type":"tool_definition","definition":{"type":"custom","name":"x","input_schema":{}}}}]}]}`

// An agent's request goes on as it was written, without what would change the model or the price. If another model than the one it asked
// for answers, the settings for the asked one stay behind too.
func TestAllowedRequestGoesOnAsWritten(t *testing.T) {
	q, err := inspect(strings.NewReader(wholeRequest), int64(len(wholeRequest)))
	if err != nil {
		t.Fatal(err)
	}
	cut := func(s string, parts ...string) string {
		for _, p := range parts {
			if !strings.Contains(s, p) {
				t.Fatalf("no %s in the request", p)
			}
			s = strings.Replace(s, p, "", 1)
		}
		return s
	}
	same := cut(wholeRequest, `"diagnostics":{"a":[1]},"fallbacks":[{"model":"x"}],"inference_geo":"x","service_tier":"x","speed":"fast",`)
	for model, want := range map[string]string{"asked": same, "other": strings.Replace(cut(same, `"temperature":0,"thinking":{"type":"adaptive"},"top_k":5,"top_p":0.5,`), `"asked"`, `"other"`, 1)} {
		open, n := q.body(strings.NewReader(wholeRequest), model)
		got, err := io.ReadAll(open())
		if string(got) != want || err != nil || int64(len(got)) != n {
			t.Errorf("%s: %d bytes, said %d, %v:\n%s\nwant:\n%s", model, len(got), n, err, got, want)
		}
	}
	if q.cache1h || q.pdf || q.maxTokens != 7 || q.images != 1 || q.encoded != 4 {
		t.Errorf("%+v", q)
	}
	if q, err := inspect(strings.NewReader(`{"max_tokens":0}`), 1); err != nil || q.maxTokens != 0 {
		t.Errorf("none wanted: %+v %v", q, err)
	}
	if q, err := inspect(strings.NewReader(`{}`), 1); err != nil || q.maxTokens != -1 {
		t.Errorf("not said: %+v %v", q, err)
	}
}

// What breaks off, or has something of another kind in one place, is refused: the provider might read it in another way than this side.
func TestBrokenRequestIsRefused(t *testing.T) {
	for i := range len(wholeRequest) {
		if _, err := inspect(strings.NewReader(wholeRequest[:i]), int64(i)); err == nil {
			t.Fatalf("taken: %s", wholeRequest[max(0, i-60):i])
		}
	}
	for _, body := range []string{
		`{"model":7}`, `{"max_tokens":99999999999999999999}`, `{"messages":{}}`, `{"messages":[7]}`, `{"tools":["x"]}`, `{"tools":[{"type":null}]}`, `{"context_management":[]}`,
		`{"context_management":{"edits":[{}]}}`, `{"context_management":{"edits":{"type":"clear_x"}}}`, `{"output_config":"x"}`, `{"output_config":{"url":"x"}}`,
		`{"system":[{"type":"text","cache_control":{"ttl":null}}]}`, `{"system":["x"]}`, `{"system":[{"type":"document","source":null}]}`, `{"system":[{"type":"document","source":["x"]}]}`,
		`{"system":[{"type":"document","source":{}}]}`, `{"system":[{"type":"document","source":{"type":"base64","data":7}}]}`, `{"system":[{"type":"x","source":{"type":"text"}}]}`,
	} {
		if _, err := inspect(strings.NewReader(body), int64(len(body))); err == nil {
			t.Errorf("taken: %s", body)
		}
	}
	many := `{"messages":[` + strings.Repeat(`{"role":"user","content":[{"type":"text","text":"x"}]},`, 2*maxDepth) + `{"role":"user","content":[]}]}`
	if _, err := inspect(strings.NewReader(many), int64(len(many))); err != nil {
		t.Errorf("a long talk is not a deep one: %v", err)
	}
}
