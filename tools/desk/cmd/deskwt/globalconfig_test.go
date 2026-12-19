package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The package's fixtures own git's global config (#7322). A test that writes through
// `git config --global`, or plants a rule in $HOME/.gitconfig, must reach its own fixture
// HOME's file whatever GIT_CONFIG_GLOBAL the caller exported: the declared verifier
// environment pins it to /dev/null, where every global write fails and $HOME/.gitconfig is
// never read. Both shapes are pinned here against the shared withEnv fixture.
//
// regression: #7322
func TestFixtureGlobalConfigPinned(t *testing.T) {
	t.Run("global-write", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		want := filepath.Join(os.Getenv("HOME"), ".gitconfig")
		if got := os.Getenv("GIT_CONFIG_GLOBAL"); got != want {
			t.Fatalf("GIT_CONFIG_GLOBAL = %q, want the fixture HOME's file %q", got, want)
		}
		mustGit(t, work, "config", "--global", "fixture.probe", "global-write")
		b, err := os.ReadFile(want)
		if err != nil || !strings.Contains(string(b), "global-write") {
			t.Fatalf("the --global write did not land in the fixture HOME's file: %v %q", err, b)
		}
	})
	t.Run("home-gitconfig-read", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		writeFile(t, filepath.Join(os.Getenv("HOME"), ".gitconfig"), "[fixture]\n\tprobe = home-file\n")
		if got := mustGit(t, work, "config", "--global", "--get", "fixture.probe"); got != "home-file" {
			t.Fatalf("git did not read the fixture HOME's .gitconfig: got %q", got)
		}
	})
}
