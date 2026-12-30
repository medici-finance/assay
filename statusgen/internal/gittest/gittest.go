// Package gittest gives a test a git that answers one question badly.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Answer puts a git first on PATH that runs the shell command does when its arguments match the shell
// pattern asked, and is the real one otherwise. A later call takes the place of an earlier one.
func Answer(t *testing.T) func(asked, does string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func(asked, does string) {
		t.Helper()
		text := "#!/bin/sh\ncase \"$*\" in " + asked + ") " + does + "; exit ;; esac\nexec '" + git + "' \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}
