package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// Whichever call of git fails, no board is written, and no list of work ends like one that is whole.
// Only the branches may be missing: the board and the queue say so themselves.
func TestNoAnswerIsBuiltOnAFailureOfGit(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/beta/README.md", "---\nstream: beta\ntitle: Beta\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Beta\n"+
		"\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | S | todo | — | — |\n")
	r.write("docs/streams/beta/brief-01-one.md", strings.Replace(brief("01", "depends: []\n"), "app:alpha", "app:beta", 1))
	r.commit(worker, "an old board")
	r.write("src/01.txt", "done\n")
	r.write("docs/streams/beta/README.md", strings.Replace(strings.Replace(r.read("docs/streams/beta/README.md"), "todo | — ", "verified | 2030-01-01 fail ", 1), "\n# Beta", "\n# Beta\n", 1))
	r.write("docs/streams/verify-outcomes/beta/01-20300101T142000Z-aaaaaaaaaaaa.json", `{"ts":"2030-01-01T14:20:00Z","brief":"beta/01","outcome":"verify-fail","sha":"0123456789abcdef0123456789abcdef01234567"}`+"\n")
	r.commit(checker, "it is delivered and fails (#7)\n\nBrief: beta/01")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	asked, bad := filepath.Join(dir, "asked"), filepath.Join(dir, "bad")
	gittest.Answer(t)("*", `echo "$*" >>'`+asked+`'; [ "$*" != "$(cat '`+bad+`' 2>/dev/null)" ] || exit 128; exec '`+git+`' "$@"`)
	for _, command := range []string{"", "--write-and-record", "queue", "decisions", "waiting", "--gate-scores", "--eligibility"} {
		if code, _, errs := r.run(strings.Fields(command)...); code != Yes {
			t.Fatalf("%q with a healthy git: exit %d %s", command, code, errs)
		}
		raw, err := os.ReadFile(asked)
		if err != nil {
			t.Fatal(err)
		}
		fresh := func() {
			r.git("reset", "-q", "--hard")
			r.git("clean", "-fdq")
		}
		fresh()
		calls := strings.Split(strings.TrimSpace(string(raw)), "\n")
		slices.Sort(calls)
		failed := 0
		for _, call := range slices.Compact(calls) {
			if strings.Contains(call, " ls-remote ") || strings.HasSuffix(call, " refs/remotes/origin/HEAD") {
				continue
			}
			failed++
			if err := os.WriteFile(bad, []byte(call), 0o600); err != nil {
				t.Fatal(err)
			}
			code, _, errs := r.run(strings.Fields(command)...)
			if code != Unchecked || errs == "" {
				t.Errorf("%q while git fails at %q: exit %d %s", command, call, code, errs)
			}
			_ = os.Remove(bad)
			if got := r.git("status", "--porcelain"); got != "" {
				t.Errorf("%q while git fails at %q wrote %s", command, call, got)
				fresh()
			}
		}
		if failed < 4 {
			t.Errorf("%q asked git only %d things", command, failed)
		}
		_ = os.Remove(asked)
	}
}
