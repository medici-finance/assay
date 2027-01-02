package cachetest

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// What the tests and their children would otherwise write to stays as it was, and the go command
// goes on building where it did.
func TestIsolate(t *testing.T) {
	goCache := func() string {
		t.Helper()
		out, err := goquiet.Cmd(exec.Command("go", "env", "GOCACHE")).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	for name, preset := range map[string]string{"GOCACHE derived": "", "GOCACHE set": filepath.Join(t.TempDir(), "build")} {
		for _, home := range []string{"", t.TempDir()} {
			inherited := t.TempDir()
			for _, v := range []string{"XDG_CACHE_HOME", "LocalAppData"} {
				t.Setenv(v, inherited)
			}
			t.Setenv("GOCACHE", preset)
			before := goCache()
			restore := Isolate(home)
			cache, err := os.UserCacheDir()
			if err != nil || Within(inherited, cache) || cache == inherited || home != "" && !Within(home, cache) {
				t.Errorf("%s, home %q: the cache directory is %s (%v)", name, home, cache, err)
			}
			if after := goCache(); after != before {
				t.Errorf("%s: the go command builds in %s, and before in %s", name, after, before)
			}
			restore()
			if got := os.Getenv("XDG_CACHE_HOME"); got != inherited || os.Getenv("GOCACHE") != preset {
				t.Errorf("%s: XDG_CACHE_HOME is %q and GOCACHE %q after restore", name, got, os.Getenv("GOCACHE"))
			}
			if _, err := os.Stat(filepath.Dir(cache)); home == "" && !os.IsNotExist(err) {
				t.Errorf("the folder that Isolate made is still there: %v", err)
			}
		}
	}
}

// goDefault says what the go command says, whoever decides.
func TestGoDefaultIsTheGoCommands(t *testing.T) {
	home := goquiet.Home(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	for _, v := range []string{"GOCACHE", "GOPATH", "GOMODCACHE", "GOENV"} {
		t.Setenv(v, "")
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	usual, other := filepath.Join(config, "go", "env"), filepath.Join(t.TempDir(), "env")
	in := func(elem ...string) string { return filepath.Join(append([]string{home}, elem...)...) }
	for name, c := range map[string]struct{ goenv, file, text, gopath string }{
		"no file":             {},
		"the usual file":      {file: usual, text: "GOFLAGS=-v\nGOCACHE=" + in("a") + "\nGOPATH=" + in("b") + "\n"},
		"the last line":       {file: usual, text: "GOCACHE=" + in("a") + "\nGOCACHE=" + in("c") + "\n"},
		"another file":        {goenv: other, file: other, text: "GOMODCACHE=" + in("d") + "\n"},
		"the file is off":     {goenv: "off", file: usual, text: "GOCACHE=" + in("a") + "\n"},
		"two folders in PATH": {gopath: in("e") + string(filepath.ListSeparator) + in("f")},
	} {
		t.Run(name, func(t *testing.T) {
			_ = os.Remove(usual)
			if c.file != "" {
				if err := errors.Join(os.MkdirAll(filepath.Dir(c.file), 0o700), os.WriteFile(c.file, []byte(c.text), 0o600)); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("GOENV", c.goenv)
			t.Setenv("GOPATH", c.gopath)
			for _, v := range []string{"GOCACHE", "GOPATH", "GOMODCACHE"} {
				out, err := goquiet.Cmd(exec.Command("go", "env", v)).Output()
				if err != nil {
					t.Fatal(err)
				}
				if got, want := cmp.Or(os.Getenv(v), goDefault(v)), strings.TrimSpace(string(out)); got != want {
					t.Errorf("%s is %s, and the go command says %s", v, got, want)
				}
			}
		})
	}
}

// Isolate starts no program: in a home that a test removes, a go command would leave a child behind
// that still writes there.
func TestIsolateStartsNothing(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n: > '"+ran+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("GOCACHE", "")
	Isolate("")()
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Errorf("the go command was started: %v", err)
	}
}
