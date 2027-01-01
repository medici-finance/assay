//go:build unix

package worker

import (
	"maps"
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
		{map[string]string{"gone": "", "é t.txt": "x", "p/\"q\"\t\\\n.go": "package p\n", "p/a.go": "package p // x\n"}, ""},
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
		if k.files["é t.txt"] != "" && (!slices.Equal(e.added, []string{"p/\"q\"\t\\\n.go", "é t.txt"}) || !slices.Equal(e.changed, []string{"gone", "p/\"q\"\t\\\n.go", "p/a.go", "é t.txt"})) {
			t.Errorf("%+v", e)
		}
		if e, err := w.edits(t.Context(), from, from); err != nil || len(e.changed) != 0 {
			t.Errorf("no change: %+v %v", e, err)
		}
	}
}

// The same in a repository of several modules, none of them at the top. An ordinary change of a go.mod asks for nothing, whatever other
// modules are like, and what go cannot list is said.
func TestWhatAChangeLeavesOutOfOneOfSeveralModules(t *testing.T) {
	mod := func(name, more string) string { return "module example.com/" + name + "\n\ngo 1.25\n" + more }
	all := map[string]string{
		"svc/go.mod": mod("svc", ""), "svc/a.go": "package svc\n", "svc/api/a.go": "package api\n", "svc/api/a_test.go": "package api\n",
		"lib/go.mod": mod("lib", ""), "lib/a.go": "package lib\n", "lib/in/a.go": "package in\n",
		"old/go.mod": "not one\n", "old/a.go": "package old\n",
	}
	with := func(more map[string]string) map[string]string {
		m := maps.Clone(all)
		maps.Copy(m, more)
		return m
	}
	const takes, silent = `The change takes packages out of what the checks test with "./...": `, "go does not say which packages"
	work := "go 1.25\n\nuse (\n\t./svc\n\t./lib\n)\n"
	fine := map[string]string{"old/go.mod": mod("old", "")}
	for name, k := range map[string]struct {
		was, is map[string]string
		want    string
	}{
		"a requirement":                {nil, map[string]string{"svc/go.mod": mod("svc", "require example.com/none v1.2.3\n"), "svc/a.go": "package svc\n\nimport _ \"example.com/none\"\n"}, ""},
		"a new module":                 {nil, map[string]string{"new/go.mod": mod("new", ""), "new/a.go": "package new\n"}, ""},
		"a package is deleted":         {nil, map[string]string{"svc/go.mod": mod("svc", "// x\n"), "svc/api/a.go": "", "svc/api/a_test.go": ""}, ""},
		"a module is deleted":          {nil, map[string]string{"svc/go.mod": "", "svc/a.go": "", "svc/api/a.go": "", "svc/api/a_test.go": ""}, ""},
		"one that failed is put right": {nil, map[string]string{"lib/go.mod": mod("lib", "// x\n"), "old/a.go": "package old // x\n"}, ""},
		"an ignore line":               {nil, map[string]string{"svc/go.mod": mod("svc", "ignore ./api\n")}, takes + "svc/api."},
		"everything ignored":           {nil, map[string]string{"lib/go.mod": mod("lib", "ignore ./in\n"), "svc/go.mod": mod("svc", "ignore ./api\n")}, takes + "lib/in, svc/api."},
		"names that git would quote":   {map[string]string{"o\"\t/go.mod": mod("o", ""), "o\"\t/p/a.go": "package p\n"}, map[string]string{"o\"\t/go.mod": mod("o", "ignore ./p\n")}, takes + "o\"\t/p."},
		"a name with a space first":    {map[string]string{" o/go.mod": mod("o", ""), " o/p/a.go": "package p\n"}, map[string]string{" o/go.mod": mod("o", "ignore ./p\n")}, takes + " o/p."},
		"a module in a module":         {nil, map[string]string{"svc/api/go.mod": mod("api", "")}, takes + "svc/api."},
		"no module any more":           {nil, map[string]string{"svc/go.mod": ""}, takes + "svc, svc/api."},
		"it cannot be read now":        {nil, map[string]string{"svc/go.mod": "neither\n"}, silent + ` "./..." means in svc,`},
		"it could not be read before":  {nil, map[string]string{"old/go.mod": mod("old", "")}, silent + ` "./..." means in old,`},
		"a workspace of all":           {fine, map[string]string{"go.work": "go 1.25\n\nuse (\n\t./svc\n\t./lib\n\t./old\n)\n"}, ""},
		"a workspace without one":      {fine, map[string]string{"go.work": work}, takes + "old."},
		"less in the workspace":        {map[string]string{"go.work": work}, map[string]string{"go.work": "go 1.25\n\nuse ./svc\n"}, takes + "lib, lib/in."},
		"an ignore line in one":        {map[string]string{"go.work": work}, map[string]string{"svc/go.mod": mod("svc", "ignore ./api\n")}, takes + "svc/api."},
		"a requirement in one":         {map[string]string{"go.work": work}, map[string]string{"svc/go.mod": mod("svc", "require example.com/none v1.2.3\n")}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c := newController(t, "check")
			src := filepath.Join(t.TempDir(), "src")
			run(t, "", "git", "clone", "-q", c.repo, src)
			run(t, c.repo, "git", "config", "receive.denyCurrentBranch", "ignore")
			commit := func(files map[string]string) string {
				for n, text := range files {
					if text == "" {
						_ = os.Remove(filepath.Join(src, n))
						continue
					}
					_ = os.MkdirAll(filepath.Dir(filepath.Join(src, n)), 0o755)
					if err := os.WriteFile(filepath.Join(src, n), []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				run(t, src, "git", "add", "-A")
				run(t, src, "git", "commit", "-qm", "x")
				return run(t, src, "git", "rev-parse", "HEAD")
			}
			from := commit(with(k.was))
			c.spec.Base, c.spec.Subject = from, commit(k.is)
			run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, from+":refs/heads/main")
			w := inside(t, c)
			if err := w.checkout(t.Context()); err != nil {
				t.Fatal(err)
			}
			e, err := w.edits(t.Context(), from, c.spec.Subject)
			if err != nil || (e.leavesOut == "") != (k.want == "") || !strings.Contains(e.leavesOut, k.want) {
				t.Errorf("%q %v", e.leavesOut, err)
			}
			if err := w.atSubject(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
}

// A changed program that nobody could look into is named. Data of any size, and a file that is gone or new, are nothing to ask about.
func TestWhatWasNotLookedInto(t *testing.T) {
	c := newController(t, "check")
	src := filepath.Join(t.TempDir(), "src")
	run(t, "", "git", "clone", "-q", c.repo, src)
	run(t, c.repo, "git", "config", "receive.denyCurrentBranch", "ignore")
	put := func(n, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, n), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() string {
		run(t, src, "git", "add", "-A")
		run(t, src, "git", "commit", "-qm", "x")
		return run(t, src, "git", "rev-parse", "HEAD")
	}
	long := strings.Repeat("x = 1\n", plantBytes/6+1)
	put("gone.py", "x = 1\n")
	put("small.py", "x = 1\n")
	put("shrunk.py", long)
	from := commit()
	_ = os.Remove(filepath.Join(src, "gone.py"))
	put("small.py", "x = 2\n")
	put("new.py", "x = 2\n")
	put("data.json", long)
	put("notes", long)
	plain := commit()
	put("shrunk.py", "x = 1\n")
	put("long.py", long)
	put(":big.py", long) // not what git calls a pathspec
	put("tool", "#!/usr/bin/env python3\n"+long)
	c.spec.Base, c.spec.Subject = from, commit()
	run(t, src, "git", "push", "-q", "--force", c.repo, "HEAD:"+c.spec.SubjectRef, from+":refs/heads/main")
	w := inside(t, c)
	if err := w.checkout(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		from, to string
		want     []string
	}{
		{from, plain, nil},
		{from, c.spec.Subject, []string{"too large to be looked into: :big.py, long.py, shrunk.py, tool."}},
		{strings.Repeat("0", 40), plain, []string{"git gave an error or there was no time: ", "small.py"}},
	} {
		w.spec.Subject, w.spec.Old = k.to, &api.Old{Parent: k.from}
		var err error
		if w.mine, err = w.edits(t.Context(), from, k.to); err != nil {
			t.Fatal(err)
		}
		why := strings.Join(w.hidden(t.Context(), nil, nil), " ")
		if (why == "") != (k.want == nil) || slices.ContainsFunc(k.want, func(s string) bool { return !strings.Contains(why, s) }) {
			t.Errorf("%s..%s: %q", k.from, k.to, why)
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
