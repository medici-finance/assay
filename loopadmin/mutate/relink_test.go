package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// replaceTargets reads the go.mod at path and maps each replaced module path
// to its right-hand side.
func replaceTargets(t *testing.T, path string) map[string]string {
	t.Helper()
	reps, err := readReplaces(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range reps {
		out[r.Old.Path] = r.New.Path
	}
	return out
}

// TestRelinkKeepsInTreeReplace: a replace whose target was copied with the
// module keeps resolving inside the copy, so a mutation there stays isolated;
// only the target outside the module is re-pointed at the source tree.
func TestRelinkKeepsInTreeReplace(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "mod")
	writeFiles(t, src, map[string]string{
		"go.mod": "module example.com/mod\n\ngo 1.21\n\n" +
			"replace example.com/in => ./in\n\nreplace example.com/out => ../out\n",
	})
	dst := t.TempDir()
	if err := copyModuleTree(src, dst); err != nil {
		t.Fatal(err)
	}
	got := replaceTargets(t, filepath.Join(dst, "go.mod"))
	if got["example.com/in"] != "./in" {
		t.Errorf("in-tree replace was re-pointed out of the copy: %q", got["example.com/in"])
	}
	want, err := filepath.Abs(filepath.Join(root, "out"))
	if err != nil {
		t.Fatal(err)
	}
	if got["example.com/out"] != want {
		t.Errorf("escaping replace = %q, want %q", got["example.com/out"], want)
	}
}

// regression: #8143
// TestRelinkSkipsUnbuiltTrees: a go.mod the go command never loads (under
// testdata, or under a path the module's go.mod `ignore`s) is copied
// byte-for-byte and never parsed, so a malformed one there cannot break
// every scratch copy.
func TestRelinkSkipsUnbuiltTrees(t *testing.T) {
	escaping := "module example.com/fix\n\ngo 1.21\n\nreplace example.com/x => ../../../x\n"
	malformed := "this is not a go.mod; replace nothing\n"
	src := t.TempDir()
	writeFiles(t, src, map[string]string{
		// ./node is rooted at the module; a bare node_modules matches at any depth.
		"go.mod":                    "module example.com/mod\n\ngo 1.25\n\nignore ./node\n\nignore node_modules\n",
		"testdata/fix/go.mod":       escaping,
		"node/pkg/go.mod":           malformed,
		"sub/node_modules/x/go.mod": malformed,
	})
	dst := t.TempDir()
	if err := copyModuleTree(src, dst); err != nil {
		t.Fatalf("an unbuilt tree's go.mod broke the scratch copy: %v", err)
	}
	for rel, body := range map[string]string{
		"testdata/fix/go.mod":       escaping,
		"node/pkg/go.mod":           malformed,
		"sub/node_modules/x/go.mod": malformed,
	} {
		b, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(b) != body {
			t.Errorf("%s was not copied byte-for-byte: %q %v", rel, b, err)
		}
	}
}

// fakeGo puts a `go` on PATH that passes every call to the real go command
// except a `mod edit -replace=...`, which it handles per mode: "noop" exits 0
// and changes nothing; "drop" removes the replace instead of re-pointing it.
func fakeGo(t *testing.T, mode string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake go command is a POSIX shell script")
	}
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
for last; do :; done
for a in "$@"; do
  case "$a" in
  -replace=*)
    if [ "` + mode + `" = noop ]; then exit 0; fi
    old=${a#-replace=}; old=${old%%=*}
    exec "` + real + `" mod edit -dropreplace="$old" "$last"
    ;;
  esac
done
exec "` + real + `" "$@"
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestRelinkProvesRewrite: the relink re-reads the go.mod after editing it, so
// an edit that silently did nothing, or dropped the replace, fails the copy
// instead of leaving a scratch go.mod that cannot resolve.
func TestRelinkProvesRewrite(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"noop", "still points at"},
		{"drop", "not re-pointed"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "mod")
			writeFiles(t, src, fixtureModule("../dep"))
			fakeGo(t, tc.mode)
			err := copyModuleTree(src, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("an unlanded rewrite (%s) must fail the copy with %q, got: %v", tc.mode, tc.want, err)
			}
		})
	}
}
