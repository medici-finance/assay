package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadsAtACommit(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@x"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(text, message string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", "-A")
		run("commit", "-qm", message)
		return run("rev-parse", "HEAD")
	}
	run("init", "-q")
	if err := os.Symlink("a", filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	one := commit("one\n", "first")
	run("commit", "-q", "--allow-empty", "-m", "nothing")
	two := commit("one\ntwo\n", "second")
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		commit, path string
		limit        int64
		text         string
		large, good  bool
	}{
		{two, "a", 8, "one\ntwo\n", false, true}, {two, "a", 7, "", true, true}, {one, "a", 8, "one\n", false, true},
		{two, "link", 8, "", false, false}, {two, "gone", 8, "", false, false}, {two[:12], "a", 8, "", false, false},
	} {
		text, large, err := r.BoundedFileAt(c.commit, c.path, c.limit)
		if text != c.text || large != c.large || (err == nil) != c.good {
			t.Errorf("%.12s %s: %q %v %v", c.commit, c.path, text, large, err)
		}
	}
	if text, large, err := r.BoundedDiff(one, two, 3, 100); err != nil || large || !strings.Contains(text, "+two") {
		t.Errorf("diff %q %v %v", text, large, err)
	}
	if _, large, err := r.BoundedDiff(one, two, 3, 5); err != nil || !large {
		t.Errorf("a diff over its limit: %v %v", large, err)
	}
	var seen []string
	if err := r.PathHistory(two, "a", func(c Touched) bool {
		if c.Changed {
			seen = append(seen, c.ID)
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{two, one}; !slices.Equal(seen, want) {
		t.Errorf("history %v, want %v", seen, want)
	}
}
