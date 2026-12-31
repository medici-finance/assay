package worker

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// What is shown is redacted, in whole lines, harmless to a terminal, and never more than the board keeps.
func TestWhatIsShown(t *testing.T) {
	const secret = "a-secret-that-is-hidden"
	redact.Hide(secret)
	var log bytes.Buffer
	s := show{log: &log}
	_, _ = fmt.Fprint(&s, "one\x1b[31m\ntwo "+secret[:9])
	if got := string(s.next(false)); got != "one[31m\n" {
		t.Errorf("%q", got)
	}
	_, _ = fmt.Fprint(&s, secret[9:]+"\n")
	got := string(s.next(false))
	if strings.Contains(got, "secret-that") || !strings.HasPrefix(got, "one[31m\ntwo ") || log.String() != got {
		t.Errorf("%q, log %q", got, log.String())
	}
	if s.next(true) != nil {
		t.Error("nothing new was sent")
	}
	for i := range 20000 {
		_, _ = fmt.Fprintf(&s, "line %d\n", i)
	}
	if got := string(s.next(false)); len(got) > api.ShowLimit || !strings.HasSuffix(got, "line 19999\n") {
		t.Errorf("%d bytes, end %q", len(got), got[len(got)-20:])
	}
	if !strings.Contains(log.String(), "more was printed than is shown") {
		t.Error("the gap is not named")
	}
	_, _ = s.Write(bytes.Repeat([]byte("x"), 3*showBurst)) // one line without an end
	if len(s.new) > showBurst {
		t.Errorf("%d bytes are kept", len(s.new))
	}
}

func TestClaudeIsShownInWords(t *testing.T) {
	var log bytes.Buffer
	s := show{log: &log}
	c := claudeShow{to: &s}
	in := `{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"text","text":"I look first."},{"type":"tool_use","name":"Bash","input":{"command":"ls -l"}},{"type":"tool_use","name":"Read","input":{"file_path":"/w/a.py"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"a.py"}]}}
{"type":"user","message":{"content":"text"}}
not json
{"type":"result","result":"done"}
`
	for i := range len(in) {
		_, _ = c.Write([]byte{in[i]})
	}
	got := string(s.next(true))
	at := 0
	for _, want := range []string{"Claude: I look first.\n", "$ ls -l\n", "Read /w/a.py\n", "a.py\n"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("no %q in %q", want, got)
		}
		at += i + len(want)
	}
	if strings.Contains(got, "json") || strings.Contains(got, "result") {
		t.Errorf("%q", got)
	}
}
