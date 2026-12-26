package runner

import (
	"context"
	"os/exec"
	"testing"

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
	if at, name := defaultBranch(context.Background(), dir); at == "" || name != "main" {
		t.Fatalf("a clone without an origin: %q %q", at, name)
	}
	answer := gittest.Answer(t)
	for _, asked := range []string{"*symbolic-ref*", "*refs/remotes/origin/main*"} {
		answer(asked, "exit 128")
		if at, name := defaultBranch(context.Background(), dir); at != "" || name != "" {
			t.Errorf("git could not answer %s, and the default branch is %q %q", asked, at, name)
		}
	}
}
