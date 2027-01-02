package cachetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/gitquiet/goquiet"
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

// pinGo sets each variable that is not set to what the go command makes of it now. Where there is no
// go command, nothing that these tests start builds anything.
func pinGo(set func(name, value string), names ...string) {
	names = slices.DeleteFunc(names, func(name string) bool { return os.Getenv(name) != "" })
	if len(names) == 0 {
		return
	}
	out, err := goquiet.Cmd(exec.Command("go", append([]string{"env"}, names...)...)).Output()
	values := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if err != nil || len(values) != len(names) {
		return
	}
	for i, name := range names {
		if value := strings.TrimSpace(values[i]); value != "" {
			set(name, value)
		}
	}
}
