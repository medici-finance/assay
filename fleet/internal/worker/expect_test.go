package worker

import (
	"strings"
	"testing"
)

func TestExpect(t *testing.T) {
	for _, c := range []struct {
		expect string
		exit   int
		out    string
		want   string // part of the reason; "" = pass
	}{
		{"", 0, "", ""},
		{"", 1, "", "exit 1, expected 0"},
		{"exit 2", 2, "", ""},
		{"exit code 2, clean", 0, "", "exit 0, expected 2"},
		{"prints `exit=1`", 0, "exit=1", ""},
		{"output is `rc=0`", 0, "build log\n rc=0 \n", ""},
		{"output is `rc=2`", 0, "rc=0", "no output line equals"},
		{"output is `3`", 0, "33", "no output line equals"},
		{">= `4`", 0, "a.go:4\n\n", ""},
		{"at least 4", 0, "3", "count 3 is below"},
		{"≥ 1", 0, "none", "no number"},
		{"output contains `ok` and `done`", 0, "ok\ndone", ""},
		{"output contains `ok` and `done`", 0, "ok", `does not contain "done"`},
		{"exit 0, output contains `--- PASS: TestX`", 0, "--- PASS: TestX (0.00s)", ""},
		{"output contains `--- PASS: TestX`", 0, "--- PASS: TestXY (0.00s)", "does not contain"},
		{"output does not contain `FAIL`", 0, "ok", ""},
		{"output does not contain `FAIL`", 0, "FAIL", "forbidden"},
		{"output contains the named PASS line", 0, "PASS", unreadable},
		{"output contains `a` or `b`", 0, "a", unreadable},
		{"no output contains `x`", 0, "", unreadable},
		{"output is ``", 0, "", unreadable},
		{">= 99999999999999999999", 0, "1", "below"},
	} {
		got := parseExpect(c.expect).judge(c.exit, []byte(c.out), true)
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q exit %d %q: got %q, want %q", c.expect, c.exit, c.out, got, c.want)
		}
	}
	if parseExpect("output does not contain `x`").judge(0, nil, false) == "" {
		t.Error("absence was accepted from a cut-off output")
	}
}

func TestCommandRefused(t *testing.T) {
	for cmd, refused := range map[string]bool{
		"": true, "  \n": true, "# go test": true, ":": true, ": all good": true, ":: x": true, "REM x": true, "@rem x": true,
		": ; test -d .": false, "true": false, "go test ./... # all": false,
	} {
		if got := commandRefused(cmd) != ""; got != refused {
			t.Errorf("%q: refused %v", cmd, got)
		}
	}
}

func TestVerdict(t *testing.T) {
	good := `{"approve":true,"security":"pass","findings":""}`
	for text, want := range map[string]bool{
		good:                             true,
		"I ran {things}.\n" + good:       true,
		"```json\n" + good + "\n```\n":   true,
		good + " and more":               false,
		`{"approve":true,"findings":""}`: false,
		`{"approve":true,"security":"unknown","findings":""}`:    false,
		`{"approve":"true","security":"pass","findings":""}`:     false,
		`{"approve":true,"security":"pass"}`:                     false,
		`{"approve":true,"security":"pass","findings":"","x":1}`: false,
		`{"approve":false,"findings":` + good + `}`:              false,
		"": false,
	} {
		if _, ok := parseVerdict(text); ok != want {
			t.Errorf("%q: %v", text, ok)
		}
	}
}

func TestRedact(t *testing.T) {
	key := "-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----"
	for _, in := range []string{
		"ghp_" + strings.Repeat("a1", 18), "github_pat_" + strings.Repeat("a", 30), "sk-ant-api03-abcdefghij",
		key, key[:40], "abc" + key[31:],
	} {
		got := string(redact([]byte(in + "\x00")))
		if strings.Contains(got, "abc") || strings.Contains(got, "a1a1") || strings.Contains(got, "aaaa") || !strings.Contains(got, "[redacted") {
			t.Errorf("%q -> %q", in, got)
		}
	}
	if got := string(redact([]byte("plain\x00 text"))); got != "plain text" {
		t.Errorf("got %q", got)
	}
}
