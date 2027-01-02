package cachetest

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// goSettings gives t a go env file of its own, the one that the go command reads by default, and the
// home that it belongs to. Each platform has another variable for it: HOME, XDG_CONFIG_HOME, AppData.
// It ends the test when the file is not in t's own folder, before anything there is touched.
func goSettings(t *testing.T) (home, file string) {
	t.Helper()
	own := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("AppData", filepath.Join(own, "AppData"))
	home = goquiet.Home(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config, err := os.UserConfigDir()
	if err != nil || !Within(home, config) && !Within(own, config) {
		t.Fatalf("the go settings are in %q (%v), which is not in this test's folder", config, err)
	}
	return home, filepath.Join(config, "go", "env")
}

// A test that sets go settings leaves those of the person who runs it alone.
func TestGoSettingsAreTheTestsOwn(t *testing.T) {
	inherited := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(v, inherited)
	}
	config, err := os.UserConfigDir()
	kept := filepath.Join(config, "go", "env")
	if err != nil || !Within(inherited, kept) { // before anything is written
		t.Fatalf("the settings that this test plants would be in %q (%v), which is not in its folder", kept, err)
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(kept), 0o700), os.WriteFile(kept, []byte("GOFLAGS=-v\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	t.Run("a test", func(t *testing.T) {
		_, file := goSettings(t)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, nil, 0o600), os.Remove(file)); err != nil {
			t.Fatal(err)
		}
	})
	if got, err := os.ReadFile(kept); err != nil || string(got) != "GOFLAGS=-v\n" {
		t.Errorf("the settings that were there before: %q, %v", got, err)
	}
}

// goDefault says what the go command says, whoever decides.
func TestGoDefaultIsTheGoCommands(t *testing.T) {
	home, usual := goSettings(t)
	for _, v := range []string{"GOCACHE", "GOPATH", "GOMODCACHE", "GOENV"} {
		t.Setenv(v, "")
	}
	t.Chdir(t.TempDir()) // for a file that is named "off"
	other := filepath.Join(t.TempDir(), "env")
	in := func(elem ...string) string { return filepath.Join(append([]string{home}, elem...)...) }
	for name, c := range map[string]struct{ goenv, file, text, gopath string }{
		"no file":             {},
		"the usual file":      {file: usual, text: "GOFLAGS=-v\nGOCACHE=" + in("a") + "\nGOPATH=" + in("b") + "\n"},
		"the last line":       {file: usual, text: "GOCACHE=" + in("a") + "\nGOCACHE=" + in("c") + "\n"},
		"another file":        {goenv: other, file: other, text: "GOMODCACHE=" + in("d") + "\n"},
		"the file is off":     {goenv: "off", file: usual, text: "GOCACHE=" + in("a") + "\n"},
		"a file named off":    {goenv: "off", file: "off", text: "GOCACHE=" + in("g") + "\n"},
		"two folders in PATH": {gopath: in("e") + string(filepath.ListSeparator) + in("f")},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.Remove(usual); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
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
	ran, bin := filepath.Join(t.TempDir(), "ran"), t.TempDir()
	file, text := "go", "#!/bin/sh\n: > '"+ran+"'\n"
	if runtime.GOOS == "windows" {
		file, text = "go.bat", "@echo ran> \""+ran+"\"\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, file), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("GOCACHE", "")
	if err := errors.Join(exec.Command("go").Run(), os.Remove(ran)); err != nil { // the control
		t.Fatalf("the go command of this test leaves no mark: %v", err)
	}
	Isolate("")()
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Errorf("the go command was started: %v", err)
	}
}
