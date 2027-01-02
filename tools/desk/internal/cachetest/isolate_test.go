package cachetest

import (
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
