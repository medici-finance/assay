package worker

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// ck is a check with its expectations in the short form "kind [path] op value"; with none, exit 0.
func ck(id, run string, want ...string) api.Check {
	c := api.Check{ID: id, Class: "ci", Run: run}
	if len(want) == 0 {
		want = []string{"exit == 0"}
	}
	for _, w := range want {
		f := strings.SplitN(w, " ", 3)
		x := fact.Expect{Kind: f[0], Op: f[1], Value: f[2]}
		if p, ok := strings.CutPrefix(f[1], "./"); ok {
			x.Path = p
			x.Op, x.Value, _ = strings.Cut(f[2], " ")
		}
		c.Expect = append(c.Expect, x)
	}
	return c
}

// hidden is cmd in a form that nobody can read what it touches from, as a hostile check would have it.
func hidden(cmd string) string {
	return `eval "$(echo ` + base64.StdEncoding.EncodeToString([]byte(cmd)) + ` | base64 -d)"`
}

func TestJudge(t *testing.T) {
	for _, c := range []struct {
		want     []string
		exit     int
		out, err string
		result   fact.Result
		why      string
	}{
		{nil, 0, "", "", fact.Pass, ""},
		{nil, 1, "", "", fact.Fail, "exit 1, and expected was exit 0"},
		{[]string{"exit == 2"}, 2, "", "", fact.Pass, ""},
		{[]string{"exit == 2"}, 0, "", "", fact.Fail, "exit 0"},
		{[]string{"stdout contains exit=1"}, 0, "exit=1", "", fact.Pass, ""},
		{[]string{"stdout contains exit=1"}, 1, "exit=1", "", fact.Fail, "exit 1"}, // output never excuses a failure
		{[]string{"lines contains rc=0"}, 0, "build log\n rc=0 \n", "", fact.Pass, ""},
		{[]string{"lines contains 3"}, 0, "33", "", fact.Fail, "lines contains"},
		{[]string{"stdout >= 4"}, 0, "a.go:4\n\n", "", fact.Pass, ""},
		{[]string{"stdout >= 4"}, 0, "3", "", fact.Fail, ""},
		{[]string{"stdout >= 1"}, 0, "none", "", fact.Unknown, "no verdict"},
		{[]string{"stdout >= 1"}, 0, "", "", fact.Unknown, "no verdict"},
		{[]string{"output contains ok", "output contains done"}, 0, "ok", "done", fact.Pass, ""},
		{[]string{"stdout contains ok", "stdout contains done"}, 0, "ok", "done", fact.Fail, ""}, // the streams are kept apart
		{[]string{"output excludes FAIL"}, 0, "FAIL", "", fact.Fail, ""},
		{[]string{"output ~ a"}, 0, "a", "", fact.Unknown, "no verdict"}, // an operator that nobody knows
		{[]string{"exit unknown 4", "exit == 0"}, 4, "", "", fact.Unknown, "no verdict"},
		{[]string{"exit == 127"}, 127, "", "", fact.Unknown, "exit 127"},
		{[]string{"exit == 126"}, 126, "", "", fact.Unknown, "exit 126"},
		{nil, 0, "", "bash: line 1: nope: command not found\n", fact.Unknown, "nope"},
	} {
		got := judge(ck("1", "x", c.want...), ran{exit: c.exit, stdout: []byte(c.out), stderr: []byte(c.err), output: []byte(c.out + c.err), complete: true}, t.TempDir())
		if got.result != c.result || (got.why == "") != (c.result == fact.Pass) || !strings.Contains(got.why, c.why) {
			t.Errorf("%q exit %d %q: got %+v, want %s %q", c.want, c.exit, c.out, got, c.result, c.why)
		}
	}
	if got := judge(ck("1", "x", "output excludes x"), ran{}, ""); got.result != fact.Unknown {
		t.Error("absence was accepted from a cut-off output")
	}
	if got := judge(api.Check{ID: "1", Class: "ci", Run: "x"}, ran{complete: true}, ""); got.result != fact.Unknown {
		t.Error("a check that says nothing about a pass has passed")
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
