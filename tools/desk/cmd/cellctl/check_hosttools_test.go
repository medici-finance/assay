package main

import (
	"errors"
	"strings"
	"testing"
)

func TestHostToolRows(t *testing.T) {
	have := func(string) (string, error) { return "/opt/desk-tools/bin/deskclaim-ref", nil }
	gone := func(string) (string, error) { return "", errors.New("no such file") }
	git := func(line string, err error) func() (string, error) {
		return func() (string, error) { return line, err }
	}
	for _, tc := range []struct {
		name, goos string
		installed  func(string) (string, error)
		git        func() (string, error)
		ok         bool
		unchecked  int
		say        string
	}{
		{"both there", "linux", have, git("git version 2.46.0", nil), true, 0, "ok    git 2.46"},
		{"Apple git", "darwin", have, git("git version 2.50.1 (Apple Git-155)", nil), true, 0, "ok    git 2.46"},
		{"git 3", "linux", have, git("git version 3.0.0", nil), true, 0, "ok    git 2.46"},
		{"old git", "linux", have, git("git version 2.43.0", nil), false, 0, "MISS  git 2.46 or later at /usr/bin/git"},
		{"no git", "linux", have, git("", errors.New("not found")), false, 0, "not found"},
		{"no claim tool", "linux", gone, git("git version 2.50.0", nil), false, 0, "MISS  dispatch claim tool installed: no such file"},
		{"a git that says something else", "linux", have, git("hello", nil), true, 1, "could-not-check"},
		{"windows", "windows", gone, git("", errors.New("not found")), true, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := &checker{ok: true}
			out := captureStdout(t, func() { hostToolRows(k, tc.goos, tc.installed, tc.git) })
			if k.ok != tc.ok || k.unchecked != tc.unchecked || !strings.Contains(out, tc.say) {
				t.Errorf("ok %v unchecked %d\n%s", k.ok, k.unchecked, out)
			}
		})
	}
}
