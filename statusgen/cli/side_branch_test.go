package cli

import (
	"strings"
	"testing"
)

// Work that was merged into another branch has not landed: the job moves its brief only once that
// branch is on main.
func TestAMergeIntoAnotherBranchMovesNothing(t *testing.T) {
	const readme = "docs/streams/alpha/README.md"
	r := newRepo(t)
	r.run("regen", "--readmes")
	r.commit(worker, "write the table")
	r.git("checkout", "-q", "-b", "stack/one")
	r.write("src/01.txt", "work\n")
	r.commit(worker, "do it (#7)\n\nBrief: alpha/01")
	r.git("checkout", "-q", "main")
	r.write("src/02.txt", "something else\n")
	r.commit(worker, "something else (#8)")
	was := r.read(readme)
	if code, out, errs := r.run("reconcile", "--apply", "--json"); code != Yes || strings.Contains(out, `"applied"`) || r.read(readme) != was {
		t.Errorf("merged beside main: exit %d\n%s%s", code, out, errs)
	}
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #9 from acme/stack/one", "stack/one")
	if code, out, errs := r.run("reconcile", "--apply", "--json"); code != Yes || !strings.Contains(r.read(readme), "| implemented |") {
		t.Errorf("merged into main: exit %d\n%s%s", code, out, errs)
	}
}
