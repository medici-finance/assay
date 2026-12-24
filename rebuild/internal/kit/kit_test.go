package kit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCheckPins(t *testing.T) {
	sum := strings.Repeat("a", 64)
	for text, clean := range map[string]bool{
		"desk-tools v1.0.2 " + sum + "\n":                                true,
		"desk-tools v1.0.2 " + sum + " # note\n":                         true,
		"desk-tools v1.0.2 " + sum + "\ndesk-tools v1.0.2 " + sum + "\n": false,
		"desk-tools v1.0.2 " + strings.ToUpper(sum) + "\n":               false,
		"desk-tools v1.0.2\n":                                            false,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".assay-versions"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if r := CheckPins(dir); (r.State == PinCheckedClean) != clean {
			t.Errorf("%q: %+v", text, r)
		}
	}
}

func TestBoundedWalk(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, fstest.MapFS{"a/x": {}, "a/y": {}, "skip/z": {}, "b": {}}); err != nil {
		t.Fatal(err)
	}
	walk := func(limit int) (seen []string, err error) {
		err = BoundedWalkDir(os.DirFS(dir), ".", limit, func(name string, d fs.DirEntry, err error) error {
			seen = append(seen, name)
			if name == "skip" {
				return fs.SkipDir
			}
			return err
		})
		slices.Sort(seen)
		return seen, err
	}
	if seen, err := walk(6); err != nil || !slices.Equal(seen, []string{".", "a", "a/x", "a/y", "b", "skip"}) {
		t.Errorf("%q %v", seen, err)
	}
	if _, err := walk(5); !errors.Is(err, ErrScanLimit) {
		t.Errorf("a walk over its limit ended with %v", err)
	}
}

func TestRefuseSessionWritable(t *testing.T) {
	root := t.TempDir()
	cell, out := filepath.Join(root, "cell"), filepath.Join(root, "out")
	inside := filepath.Join(cell, "worktrees", "w")
	for _, dir := range []string{inside, out} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(out, "link")
	if err := os.Symlink(filepath.Join(inside, "f"), link); err != nil {
		t.Fatal(err)
	}
	if err := RefuseSessionWritable(cell, link); err == nil {
		t.Error("a link into a role worktree was accepted")
	}
	if err := RefuseSessionWritable(cell, filepath.Join(out, "f")); err != nil {
		t.Error(err)
	}
	if err := RefuseSessionWritable(cell, filepath.Join(out, "f"), Place{"the scratch", out}); err == nil {
		t.Error("a file in an extra place was accepted")
	}
}

func TestChildSecrets(t *testing.T) {
	got := withoutSecrets([]string{"A=1", "GH_HOST=x", "my_token=x", "DB_SECRET=x", "K_PEM=x"})
	if !slices.Equal(got, []string{"A=1"}) {
		t.Errorf("%q", got)
	}
}

func TestTrustedExecutable(t *testing.T) {
	dir := t.TempDir()
	own := filepath.Join(dir, "tool")
	if err := os.WriteFile(own, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"usr/bin/git": "expected a canonical absolute installation path",
		"/usr/../usr": "expected a canonical absolute installation path",
		"/usr/bin":    "invalid installed file /usr/bin",
		own:           "untrusted installation directory",
		"/usr/none":   "no such file",
	} {
		if err := TrustedExecutable(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v; want %q", path, err, want)
		}
	}
	links, _ := filepath.Glob("/usr/bin/*")
	for _, l := range links {
		if fi, err := os.Lstat(l); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			if err := TrustedExecutable(l); err == nil || !strings.Contains(err.Error(), "invalid installed file") {
				t.Errorf("link %s: %v; want it refused", l, err)
			}
			return
		}
	}
	t.Skip("no link in /usr/bin to try")
}
