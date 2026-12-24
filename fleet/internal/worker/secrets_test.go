package worker

import (
	"encoding/json"
	"strings"
	"testing"
)

// A secret that a command prints or the model repeats reaches neither the model nor the controller.
func TestSecretsLeaveNoWorker(t *testing.T) {
	leak := "ghp_" + strings.Repeat("a1", 18)
	for _, kind := range []string{"review", "build"} {
		c := newController(t, kind)
		c.model = func(n int, _ map[string]any) (int, string) {
			if n == 1 {
				return 200, say("tool_use", bash("t1", "echo x > new.txt; echo it is ghp_$(printf 'a1%.0s' $(seq 18))"))
			}
			return 200, say("end_turn", text(`I saw `+leak+` {"approve":false,"security":"pass","findings":"I saw `+leak+`"}`))
		}
		r := c.finish()
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), leak) || kind == "review" && !strings.Contains(r.Detail, "[redacted]") {
			t.Errorf("%s: sent %s", kind, raw)
		}
		if strings.Contains(c.requests[1], leak) || !strings.Contains(c.requests[1], "it is [redacted]") {
			t.Errorf("%s: the model was told %s", kind, c.requests[1])
		}
	}
}
