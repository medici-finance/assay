package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/internal/gittest"
)

// Only "it is not there" sends the search for the default branch on to the next name.
func TestAFailureOfGitIsNotAnAbsentBranch(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=a", "-c", "user.email=a@b", "commit", "-q", "--allow-empty", "-m", "start"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	if at, name, err := defaultBranch(context.Background(), dir); err != nil || at == "" || name != "main" {
		t.Fatalf("a clone without an origin: %q %q", at, name)
	}
	answer := gittest.Answer(t)
	for _, asked := range []string{"*symbolic-ref*", "*refs/remotes/origin/main*"} {
		answer(asked, "exit 128")
		if at, name, err := defaultBranch(context.Background(), dir); err == nil || at != "" || name != "" {
			t.Errorf("git could not answer %s, and the default branch is %q %q", asked, at, name)
		}
	}
}

// A check may read origin/main, so where nobody can tell what that is nothing runs and nothing is recorded.
func TestNothingRunsWithoutKnowingTheDefaultBranch(t *testing.T) {
	rp := newRepo(t)
	rp.commit(map[string]string{"f": "x\n"})
	commit := rp.git("rev-parse", "HEAD")
	rp.git("update-ref", "refs/remotes/origin/main", commit)
	rp.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	head := filepath.Join(rp.dir, ".git", "refs", "remotes", "origin", "HEAD")
	whole, err := os.ReadFile(head)
	if err != nil {
		t.Fatal(err)
	}
	r := testRunner(t, rp)
	req := Request{Brief: "s/01", Checks: []fact.Check{one("1", "host", "true")}, Commit: commit, By: verifier}
	if e, err := r.Run(t.Context(), req); err != nil || e.Run.Checks[0].Result != fact.Pass {
		t.Fatalf("while git answers: %+v %v", e.Run, err)
	}
	if _, err := r.Order(t.Context(), req, "img@sha256:"+strings.Repeat("0a", 32)); err != nil {
		t.Fatalf("while git answers: %v", err)
	}
	answer := gittest.Answer(t)
	for name, breaks := range map[string]func(){
		"the ref is damaged": func() { answer("nothing", ""); _ = os.WriteFile(head, []byte("\x00\x00\n"), 0o644) },
		"git was killed":     func() { answer("*symbolic-ref*", "kill -9 $$"); _ = os.WriteFile(head, whole, 0o644) },
		"git failed on main": func() { answer("*rev-parse*refs/remotes/origin/main*", "exit 128") },
	} {
		_ = os.WriteFile(head, whole, 0o644)
		breaks()
		if e, err := r.Run(t.Context(), req); err == nil || e.Run != nil {
			t.Errorf("%s: %+v %v", name, e.Run, err)
		}
		if _, err := r.Order(t.Context(), req, "img@sha256:"+strings.Repeat("0a", 32)); err == nil {
			t.Errorf("%s: it was ordered elsewhere", name)
		}
		if _, err := openBeside(t.Context(), rp.dir, commit); err == nil {
			t.Errorf("%s: read as a neighbour", name)
		}
	}
}
