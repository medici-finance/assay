package runner

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A failure at the head of a pipe is a failure, whatever reads from it.
func TestAFailureAtTheHeadOfAPipe(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"a.txt": "a\n"})
	r := testRunner(t, rp)
	for run, want := range map[string]fact.Result{
		"false 2>/dev/null | head -c1":   fact.Fail,
		"cat gone 2>/dev/null | head -1": fact.Fail,
		"cat a.txt | head -c1":           fact.Pass,
		"true | cat":                     fact.Pass,
	} {
		if got, seen, _ := ask(t, r, commit, one("a", "host", run)); got.Result != want {
			t.Errorf("%s: %s, want %s: %+v", run, got.Result, want, seen)
		}
	}
}
