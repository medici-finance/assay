package tree

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/internal/gittest"
)

// Only "it is not there" sends the search on to the next place.
func TestAFailureOfGitIsNotAnAbsentRef(t *testing.T) {
	r := newRepo(t)
	r.write("a", "a\n")
	r.commit("start")
	ctx := context.Background()
	if mainOf(ctx, r.dir) == "" {
		t.Fatal("the local main branch is not found")
	}
	answer := gittest.Answer(t)
	if answer("*refs/remotes/origin/HEAD*", "exit 128"); mainOf(ctx, r.dir) != "" {
		t.Error("git could not look for the branch of the origin, and a local one took its place")
	}
	tr := &Tree{Root: r.dir + "/../here", Config: &Config{}}
	tr.Reg.Aliases = map[string]Alias{"x": {Repo: "o/x"}}
	t.Setenv("DESK_ROOTS", "o/x="+r.dir)
	if tr.Clone(ctx, "o/x") != r.dir {
		t.Error("a registered clone without an origin is not known")
	}
	if answer("*remote.origin.url*", "exit 128"); tr.Clone(ctx, "o/x") != "" {
		t.Error("git could not read the origin, and the folder counts as the clone")
	}
}

// A history that git cannot read is an error. One that is not there, or was cut off on purpose, is none.
func TestAHistoryThatIsNotRead(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.write("docs/streams/a/records/01/import.jsonl", "{}\n")
	base := ""
	load := func(root string) error {
		got, err := Load(t.Context(), Options{Root: root, Base: base})
		if (got == nil) != (err != nil) {
			t.Errorf("%s: a tree and an error, or neither: %v", root, err)
		}
		return err
	}
	if err := load(r.dir); err != nil {
		t.Errorf("before the first commit: %v", err)
	}
	r.commit("one")
	r.write("docs/a.md", "2")
	r.commit("two")
	short := t.TempDir()
	r.git("clone", "-q", "--depth", "1", "file://"+r.dir, short)
	if err := load(short); err != nil || !isShallow(short) {
		t.Errorf("a shallow clone: %v", err)
	}
	bare := t.TempDir()
	if err := os.CopyFS(bare+"/docs", os.DirFS(r.dir+"/docs")); err != nil {
		t.Fatal(err)
	}
	if err := load(bare); err != nil {
		t.Errorf("no repository: %v", err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	was := gitLimit
	defer func() { gitLimit = was }()
	answer := gittest.Answer(t)
	base = "HEAD~1"
	const log = `*\ log\ *`
	for _, c := range []struct{ asked, does, says string }{
		{log, "echo 'fatal: bad object HEAD' >&2; exit 128", "the history: git log: fatal: bad object HEAD"},
		{log, "exit 1", "the history: git log: "},
		{log, ":", "the history: git log: it ended before the first commit"},
		{log, "'" + git + `' -C "$2" log -1 "${10}"`, "the history: git log: it ended before the first commit"},
		{`*\ diff-tree\ *`, "exit 128", "the history: git diff-tree: "},
		{`*\ ls-tree\ *`, "exit 128", "the conversion of the board in "},
		{`*\ --format=%B\ *`, "exit 128", "what the change says of itself: git log: "},
		{"*remote.origin.url*", "exit 128", "the origin of this repository: git config: "},
	} {
		answer(c.asked, c.does)
		if err := load(r.dir); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s gets %q: %v", c.asked, c.does, err)
		}
	}
	gitLimit = time.Second
	answer(log, "exec sleep 60")
	if err := load(r.dir); err == nil || !strings.Contains(err.Error(), "git log: no answer in 1s") {
		t.Errorf("a git that hangs: %v", err)
	}
	// So does one that asks for objects, also while a program that git started holds on to the answer.
	answer(`*\ cat-file\ *`, "sleep 20 & exec sleep 20")
	began := time.Now()
	if got, err := Load(t.Context(), Options{Root: r.dir, Rev: "HEAD"}); err == nil || time.Since(began) > 15*time.Second {
		t.Errorf("a git that hangs over the objects: %v %v after %s", got, err, time.Since(began))
	}
}
