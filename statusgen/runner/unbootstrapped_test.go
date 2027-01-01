package runner

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A missing tool prevents a check from running even when the shell hides the error.
// TestAdversarial covers the contained lane separately.
func TestMissingToolIsNoFailure(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"a": "a\n"})
	ok := fact.Expect{Kind: "stdout", Op: "contains", Value: "PASS"}
	for _, c := range []struct {
		name string
		fact.Check
		want  fact.Result
		block string
	}{
		{"alone", one("a", "host", "no-such-tool"), fact.Unknown, BlockEnvironment},
		{"hidden by or", one("a", "host", "no-such-tool || true"), fact.Unknown, BlockEnvironment},
		{"in a subshell", one("a", "host", "sh -c 'no-such-tool || true'"), fact.Unknown, BlockEnvironment},
		{"hidden by not", one("a", "host", "! no-such-tool"), fact.Unknown, BlockEnvironment},
		{"in a pipe", one("a", "host", "no-such-tool | cat; echo PASS", ok), fact.Unknown, BlockEnvironment},
		{"expects the not-found exit", one("a", "host", "no-such-tool", fact.Expect{Kind: "exit", Value: "127"}), fact.Unknown, BlockEnvironment},
		{"exit 126 without a diagnostic", one("a", "host", "exit 126"), fact.Unknown, BlockEnvironment},
		{"exit 127 without a diagnostic", one("a", "host", "exit 127"), fact.Unknown, BlockEnvironment},
		{"a real failure", one("a", "host", "false"), fact.Fail, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, seen, _ := ask(t, testRunner(t, rp), commit, c.Check)
			kind := ""
			if seen.Blocker != nil {
				kind = seen.Blocker.Kind
			}
			if got.Result != c.want || kind != c.block {
				t.Errorf("got %v %q, want %v %q; why %q, tail %q", got.Result, kind, c.want, c.block, seen.Why, seen.Tail)
			}
		})
	}
}

func TestShellDiagnosticForms(t *testing.T) {
	for _, c := range []struct {
		stderr string
		want   bool
	}{
		{"/bin/bash: nope: command not found\n", true},
		{"before\nbash: nope: command not found\nafter", true},
		{"/bin/bash: line 1: nope: command not found", true},
		{"sh: nope: command not found\n", true},
		{"/bin/sh: nope: command not found", true},
		{"sh: 1: nope: not found", true},
		{"finish: nope: command not found", false},
		{"script.sh: 3: nope: not found", true},
		{"tool: nope: command not found", false},
		{"notbash: nope: command not found", false},
		{"bash: nope: not found", false},
		{"log: /bin/bash: nope: command not found", false},
		{"file not found", false},
	} {
		if got := ShellMissed(Outcome{Stderr: []byte(c.stderr)}) != ""; got != c.want {
			t.Errorf("ShellMissed for %q reported a missing command = %t, want %t", c.stderr, got, c.want)
		}
	}
}
