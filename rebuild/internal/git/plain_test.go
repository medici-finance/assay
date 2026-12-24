package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPlainRepository(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(t *testing.T, dir string)
		want bool
	}{
		{"new", func(*testing.T, string) {}, true},
		{"extension", setting("extensions.partialClone", "x"), false},
		{"include", setting("include.path", "x"), false},
		{"worktree", setting("core.worktree", "/x"), false},
		{"shallow", holding(".git/shallow", "x"), false},
		{"alternate", holding(".git/objects/info/alternates", "../x\n"), false},
	} {
		dir := t.TempDir()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		c.edit(t, dir)
		if _, ok := PlainRepository(dir); ok != c.want {
			t.Errorf("%s: %v", c.name, ok)
		}
	}
	if _, ok := PlainRepository(t.TempDir()); ok {
		t.Error("a directory without a repository")
	}
}

func setting(key, value string) func(*testing.T, string) {
	return func(t *testing.T, dir string) {
		if out, err := exec.Command("git", "-C", dir, "config", key, value).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
}

func holding(name, text string) func(*testing.T, string) {
	return func(t *testing.T, dir string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
