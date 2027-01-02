package cachetest

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"
)

// Isolate is for TestMain, or the fixture that it installs: it points os.UserCacheDir into home for
// the whole test binary and for every process that the tests start. A desk tool keeps answers there,
// and removes old ones, so a test that never thinks of it would otherwise do both in the real cache.
// Call it before the fixture sets HOME. An empty home is a new folder, which restore removes.
//
// The go command's build cache stays where it was, so that a test that builds a program does not
// build everything anew. Isolate panics when the cache directory is not in home afterwards: to run
// on would put the tests back on the real one.
func Isolate(home string) (restore func()) {
	var undo []func()
	set := func(name, value string) {
		old, had := os.LookupEnv(name)
		if err := os.Setenv(name, value); err != nil {
			panic("cachetest: " + err.Error())
		}
		undo = append(undo, func() {
			if had {
				_ = os.Setenv(name, old)
			} else {
				_ = os.Unsetenv(name)
			}
		})
	}
	if home == "" {
		dir, err := os.MkdirTemp("", "assay-cache-home-")
		if err != nil {
			panic("cachetest: " + err.Error())
		}
		home = dir
		undo = append(undo, func() { _ = os.RemoveAll(dir) })
	}
	pinGo(set, "GOCACHE") // the go command derives it from the cache directory
	set("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	set("LocalAppData", filepath.Join(home, ".cache"))
	cache, err := os.UserCacheDir()
	if err == nil && !Within(home, cache) { // macOS: it follows HOME alone
		pinGo(set, "GOMODCACHE", "GOPATH") // and these from HOME
		set("HOME", home)
		cache, err = os.UserCacheDir()
	}
	if err != nil || !Within(home, cache) {
		panic("cachetest: the cache directory is " + cache + ", which is not in the test's home " + home)
	}
	return func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
}

// pinGo sets each variable that is not set to what the go command makes of it now.
func pinGo(set func(name, value string), names ...string) {
	for _, name := range names {
		if value := goDefault(name); os.Getenv(name) == "" && value != "" {
			set(name, value)
		}
	}
}

// goDefault is what `go env` gives for a variable that the environment does not set: the value in the
// user's go env file, or the folder that the go command falls back to. The go command itself is not
// asked. A tool that a test builds and starts with a home of its own comes here too, and there the
// first go command leaves a telemetry child behind, which writes into that home while the test removes
// it.
func goDefault(name string) string {
	file := os.Getenv("GOENV")
	switch file {
	case "off": // no file, also where there is one of that name
		file = ""
	case "":
		if dir, err := os.UserConfigDir(); err == nil {
			file = filepath.Join(dir, "go", "env")
		}
	}
	if text, err := os.ReadFile(file); err == nil {
		value := ""
		for _, line := range strings.Split(string(text), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), name+"="); ok {
				value = v
			}
		}
		if value != "" {
			return value
		}
	}
	under := func(dir string, err error, elem ...string) string {
		if err != nil || dir == "" {
			return ""
		}
		return filepath.Join(append([]string{dir}, elem...)...)
	}
	switch name {
	case "GOCACHE":
		dir, err := os.UserCacheDir()
		return under(dir, err, "go-build")
	case "GOPATH":
		dir, err := os.UserHomeDir()
		return under(dir, err, "go")
	case "GOMODCACHE":
		first := filepath.SplitList(cmp.Or(os.Getenv("GOPATH"), goDefault("GOPATH")))
		if len(first) == 0 {
			return ""
		}
		return under(first[0], nil, "pkg", "mod")
	}
	return ""
}
