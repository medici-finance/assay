package runner

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A tool that is not installed is no failed check, however the command hides it. TestAdversarial says the same of the contained lane; here no
// sandbox is needed, so that the regression floor can ask it on every machine.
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
		{"hidden by not", one("a", "host", "! no-such-tool"), fact.Unknown, BlockEnvironment},
		{"in a pipe", one("a", "host", "no-such-tool | cat; echo PASS", ok), fact.Unknown, BlockEnvironment},
		{"expects the not-found exit", one("a", "host", "no-such-tool", fact.Expect{Kind: "exit", Value: "127"}), fact.Unknown, BlockEnvironment},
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
