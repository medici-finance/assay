//go:build unix

package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// A change takes packages out of the tests with a new ignore line or a new module around old source, and not by what was there before.
func TestWhatAChangeLeavesOut(t *testing.T) {
	c := newController(t, "check")
	src := filepath.Join(t.TempDir(), "src")
	run(t, "", "git", "clone", "-q", c.repo, src)
	run(t, c.repo, "git", "config", "receive.denyCurrentBranch", "ignore")
	commit := func(files map[string]string) string {
		for n, text := range files {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(src, n)), 0o755)
			if text == "" {
				_ = os.Remove(filepath.Join(src, n))
			} else if err := os.WriteFile(filepath.Join(src, n), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run(t, src, "git", "add", "-A")
		run(t, src, "git", "commit", "-qm", "x", "--allow-empty")
		return run(t, src, "git", "rev-parse", "HEAD")
	}
	from := commit(map[string]string{"go.mod": "module m\n\ngo 1.25\nignore ./old\n", "p/a.go": "package p\n", "docs/a.md": "x", "docs/a.go.txt": "x", "pq/b.go": "package pq\n", "gone": "x"})
	done := ""
	none := commit(map[string]string{"go.mod": ""})
	for _, k := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"p/new.txt": "x"}, ""},
		{map[string]string{"go.mod": "module m\n\ngo 1.25\n"}, ""}, // none is there yet, see below
		{map[string]string{"go.mod": "module m\n\ngo 1.25\nignore (\n\t./old\n\t./p\n)\n"}, `with "./...": p.`},
		{map[string]string{"go.mod": "module m\n\ngo 1.26\nignore ./old\n"}, ""},
		{map[string]string{"go.mod": "module m\n\ngo 1.25\n"}, ""},
		{map[string]string{"p/go.mod": "module q\n\ngo 1.25\n"}, `with "./...": p.`},
		{map[string]string{"docs/go.mod": "module q\n\ngo 1.25\n", "docs/a.go": "package q\n"}, ""}, // it had no source to take out
		{map[string]string{"n/go.mod": "module q\n\ngo 1.25\nignore ./x\n", "n/a.go": "package q\n"}, ""},
		{map[string]string{"gone": "", "é t.txt": "x", "p/a.go": "package p // x\n"}, ""},
	} {
		from := from
		if k.files["go.mod"] == "module m\n\ngo 1.25\n" && k.want == "" && !strings.Contains(done, "root") {
			from, done = none, done+"root"
		}
		run(t, src, "git", "checkout", "-q", "--detach", from)
		c.spec.Base, c.spec.Subject = from, commit(k.files)
		run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, from+":refs/heads/main")
		w := inside(t, c)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(err)
		}
		e, err := w.edits(t.Context(), from, c.spec.Subject)
		if err != nil || k.want == "" && e.leavesOut != "" || !strings.Contains(e.leavesOut, k.want) {
			t.Errorf("%v: %q %v", k.files, e.leavesOut, err)
		}
		if k.files["é t.txt"] != "" && (!slices.Equal(e.added, []string{"é t.txt"}) || !slices.Equal(e.changed, []string{"gone", "p/a.go", "é t.txt"})) {
			t.Errorf("%+v", e)
		}
		if e, err := w.edits(t.Context(), from, from); err != nil || len(e.changed) != 0 {
			t.Errorf("no change: %+v %v", e, err)
		}
	}
}

// The reviewer is told what checks and tests can hide, and which checks said nothing about an earlier commit. A builder is not: it would
// be a list of what to try.
func TestReviewerIsToldWhatToLookFor(t *testing.T) {
	review, build := systemPrompt("review"), systemPrompt("build")
	for _, s := range []string{"a test that cannot fail", "expected value", "|| true", "judges itself", "to ignore", "wrote by hand", "the tested case", "a random value", "wrong place", "a limit"} {
		if !strings.Contains(review, s) || strings.Contains(build, s) {
			t.Errorf("%q: review %v, build %v", s, strings.Contains(review, s), strings.Contains(build, s))
		}
	}
	const idle = "these passed without the change too: 2."
	for kind, want := range map[string]bool{"review": true, "build": false} {
		if got := strings.Contains(jobPrompt(api.Spec{Kind: kind, Idle: idle}), idle); got != want {
			t.Errorf("%s: %v", kind, got)
		}
	}
	if strings.Contains(jobPrompt(api.Spec{Kind: "review"}), "earlier commit") {
		t.Error("nothing is known, and it says something")
	}
}
