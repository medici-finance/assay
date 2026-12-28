package worker

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The token of the attempt reaches git's fetches through their environment, and nothing else: no file of the worker holds it, since
// the agent and the checks can read those, no command line, which every process can read, and no other git command.
func TestTokenIsOnlyLentToTheFetches(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, seen := t.TempDir(), filepath.Join(t.TempDir(), "seen")
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = http-backend ] && exec '%[3]s' \"$@\" # the controller of the test\nlent=no; env | grep -q '%[1]s' && lent=yes\nprintf '%%s ' \"$lent\" \"$@\" >> '%[2]s'; echo >> '%[2]s'\nexec '%[3]s' \"$@\"\n", token, seen, real)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, kind := range []string{"build", "review", "check"} {
		c := newController(t, kind)
		c.spec.Origin = "https://forge.invalid/o/r.git"
		run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
		w := inside(t, c)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(kind, err)
		}
		if kind == "check" {
			if err := w.freshRow(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		files := 0
		if err := filepath.WalkDir(w.cfg.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			files++
			b, err := os.ReadFile(p)
			if strings.Contains(string(b), token) {
				t.Errorf("%s: the token is in %s", kind, p)
			}
			return err
		}); err != nil || files < 5 {
			t.Errorf("%s: %d files were looked at: %v", kind, files, err)
		}
	}
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	fetches, others := 0, 0
	for l := range strings.Lines(string(b)) {
		lent, isFetch := strings.HasPrefix(l, "yes "), strings.Contains(l, " fetch ")
		if strings.Contains(l, token) || lent != isFetch {
			t.Errorf("fetch %v, given the token %v: %s", isFetch, lent, l)
		}
		if isFetch {
			fetches++
		} else {
			others++
		}
	}
	if fetches < 3 || others < 3 {
		t.Errorf("%d fetches and %d other commands: the test proves nothing", fetches, others)
	}
}

// A secret that a command prints or the model repeats reaches neither the model nor the controller.
func TestSecretsLeaveNoWorker(t *testing.T) {
	leak := "ghp_" + strings.Repeat("a1", 18)
	for _, kind := range []string{"review", "build"} {
		c := newController(t, kind)
		c.model = func(n int, _ map[string]any) (int, string) {
			if n == 1 {
				return 200, say("tool_use", bash("t1", "echo x > new.txt; echo it is ghp_$(printf 'a1%.0s' $(seq 18))"))
			}
			return 200, say("end_turn", text(`I saw `+leak+` {"approve":false,"security":"pass","findings":"I saw `+leak+`"}`))
		}
		r := c.finish()
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), leak) || kind == "review" && !strings.Contains(r.Detail, "[redacted]") {
			t.Errorf("%s: sent %s", kind, raw)
		}
		if strings.Contains(c.requests[1], leak) || !strings.Contains(c.requests[1], "it is [redacted]") {
			t.Errorf("%s: the model was told %s", kind, c.requests[1])
		}
	}
}
