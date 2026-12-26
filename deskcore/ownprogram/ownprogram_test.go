package ownprogram

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func ownFile(t *testing.T, dir, name, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestIn(t *testing.T) {
	dir := t.TempDir()
	good := ownFile(t, dir, "good", "x", 0o755)
	win := ownFile(t, dir, "win.exe", "x", 0o644)
	ownFile(t, dir, "data", "x", 0o644)
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, targetOS, want string }{
		{"good", "linux", good}, {"win", "windows", win},
		{"missing", "linux", ""}, {"data", "linux", ""}, {"folder", "linux", ""}, {"good", "windows", ""},
		{"../good", "linux", ""}, {"", "linux", ""}, {"..", "linux", ""},
	} {
		got, err := In(dir, tc.name, tc.targetOS)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%q on %s: %q, %v", tc.name, tc.targetOS, got, err)
		}
		if tc.name == "missing" && !strings.Contains(err.Error(), filepath.Join(dir, "missing")) {
			t.Errorf("the refusal does not name the file: %v", err)
		}
	}
}

func TestPathIsSearchedOnlyInATest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs an executable bit")
	}
	own, pinned, planted := t.TempDir(), t.TempDir(), t.TempDir()
	want := ownFile(t, planted, "desktoken", "x", 0o755)
	t.Setenv("PATH", planted)
	if p, err := find("desktoken", []string{own, pinned}, false); err == nil || !strings.Contains(err.Error(), own) {
		t.Errorf("a planted program was taken: %q, %v", p, err)
	}
	if p, err := find("desktoken", []string{own, pinned}, true); err != nil || p != want {
		t.Errorf("a test run does not find it: %q, %v", p, err)
	}
	second := ownFile(t, pinned, "desktoken", "x", 0o755)
	for _, search := range []bool{false, true} {
		if p, err := find("desktoken", []string{own, pinned}, search); err != nil || p != second {
			t.Errorf("the second folder was not used: %q, %v", p, err)
		}
	}
}

// A built program takes the one beside it, also when it is started through a link, and refuses when
// there is none, although a program of that name comes first on PATH.
func TestFindInABuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the helper is a shell script")
	}
	install, links, planted := t.TempDir(), t.TempDir(), t.TempDir()
	bin := filepath.Join(install, "tool")
	build := exec.Command("go", "build", "-o", bin, "./testdata/ownprogram")
	if me, err := user.LookupId(strconv.Itoa(os.Getuid())); err == nil && os.Getenv("GOMODCACHE") == "" {
		build.Env = append(os.Environ(), "HOME="+me.HomeDir) // the tests' own home has no modules in it
	}
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	ownFile(t, planted, "desktoken", "#!/bin/sh\necho planted\n", 0o755)
	link := filepath.Join(links, "tool")
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	ownFile(t, links, "desktoken", "#!/bin/sh\necho beside the link\n", 0o755)
	run := func(p string) string {
		cmd := exec.Command(p)
		cmd.Dir = planted
		cmd.Env = append(os.Environ(), "PATH="+planted+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	for _, p := range []string{bin, link} {
		if out := run(p); !strings.Contains(out, filepath.Join(canonicalDir(t, install), "desktoken")+" is missing") {
			t.Errorf("%s without a helper: %s", p, out)
		}
	}
	ownFile(t, install, "desktoken", "#!/bin/sh\necho installed\n", 0o755)
	for _, p := range []string{bin, link} {
		if out := run(p); !strings.HasPrefix(out, "installed\n") {
			t.Errorf("%s: %s", p, out)
		}
	}
}

func canonicalDir(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
