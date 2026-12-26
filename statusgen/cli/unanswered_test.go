package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/internal/gittest"
)

// A main checkout is shared, and so is one of which git cannot say what it is.
func TestACheckoutIsSharedUntilGitSaysOtherwise(t *testing.T) {
	at := filepath.Join(t.TempDir(), "a folder")
	linked := at + " beside"
	for _, args := range [][]string{{"init", "-q", at}, {"-C", at, "-c", "user.name=a", "-c", "user.email=a@b", "commit", "-q", "--allow-empty", "-m", "start"}, {"-C", at, "worktree", "add", "-q", "-b", "side", linked}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	shared := func(root string, env ...string) bool {
		c := &Call{Ctx: context.Background(), In: strings.NewReader(""), Out: new(bytes.Buffer), Err: new(bytes.Buffer), Env: append(env, "PATH="+os.Getenv("PATH"))}
		return c.shared(root)
	}
	if !shared(at) || shared(linked) || shared(at, "STATUSGEN_SCAN_PRIMARY_OK=1") {
		t.Errorf("the main checkout: %v, a linked one: %v, a clone of one's own: %v", shared(at), shared(linked), shared(at, "STATUSGEN_SCAN_PRIMARY_OK=1"))
	}
	if !shared(t.TempDir()) {
		t.Error("a folder in no repository counts as somebody's own checkout")
	}
	answer := gittest.Answer(t)
	for _, does := range []string{"exit 128", "exit 0", "echo /a", "echo a; echo b", "echo --path-format=absolute; echo /a; echo /b", "echo /a; echo /b; echo /c"} {
		if answer("*--git-common-dir*", does); !shared(linked) {
			t.Errorf("git answers with %q, and the checkout counts as one's own", does)
		}
	}
}

// The time of the file stands in for the commit only outside git: a fresh checkout has fresh files.
func TestTheWatchdogDoesNotTakeAFailureForAFreshBoard(t *testing.T) {
	r := newRepo(t)
	if err := os.Chtimes(filepath.Join(r.dir, "STATUS.md"), *r.now, *r.now); err != nil {
		t.Fatal(err)
	}
	answer := gittest.Answer(t)
	answer("*format=%cI*", "echo 'fatal: bad object HEAD' >&2; exit 128")
	if code, out, errs := r.run("--watchdog"); code != Unchecked || !strings.Contains(errs, "bad object HEAD") {
		t.Errorf("git fails: exit %d %s%s", code, out, errs)
	}
	answer("nothing", "exit 1")
	r.write(".git/HEAD", "broken\n")
	if code, out, errs := r.run("--watchdog"); code != Unchecked || !strings.Contains(errs, "not a git repository") {
		t.Errorf("a broken repository: exit %d %s%s", code, out, errs)
	}
	if err := os.RemoveAll(filepath.Join(r.dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := r.run("--watchdog"); code != Yes {
		t.Errorf("a fresh file outside git: exit %d %s%s", code, out, errs)
	}
}
