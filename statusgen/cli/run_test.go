package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A record names a neighbour only where it is known that its readers may know of it.
func TestNeighbours(t *testing.T) {
	up := t.TempDir()
	for dir, origin := range map[string]string{"lib": "https://github.com/acme/lib.git", "docs": "", "extra": "git@github.com:Else/extra.git", "wrong": "https://github.com/acme/other.git"} {
		at := filepath.Join(up, dir)
		if out, err := exec.Command("git", "init", "-q", at).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		if origin != "" {
			if out, err := exec.Command("git", "-C", at, "remote", "add", "origin", origin).CombinedOutput(); err != nil {
				t.Fatal(string(out))
			}
		}
	}
	for _, c := range []struct {
		own, other string
		seal       bool
	}{
		{"private", "private", false}, {"private", "unknown", false}, {"internal", "private", false},
		{"public", "public", false}, {"unknown", "public", false},
		{"public", "private", true}, {"public", "internal", true}, {"public", "unknown", true}, {"unknown", "unknown", true},
	} {
		tr := &tree.Tree{Root: filepath.Join(up, "app"), Repo: "Acme/app", Config: &tree.Config{Repos: map[string]string{
			"acme/app": c.own, "acme/lib": c.other, "acme/*": "unknown"}}}
		tr.Reg.Aliases = map[string]tree.Alias{"d": {Repo: "acme/docs"}, "p": {Unpublished: true}}
		tr.ByID = map[fact.ID]*tree.Brief{"a/01": {Checks: []fact.Check{{Repos: []string{"else/extra", "acme/wrong", "lib", "nowhere"}}}}}
		name, near := neighbours(context.Background(), tr)
		if want := (runner.Neighbour{Repo: "acme/lib", Dir: filepath.Join(up, "lib"), Seal: c.seal}); name != "app" || near["lib"] != want {
			t.Errorf("%s beside %s: %s, %+v", c.other, c.own, name, near)
		}
		if inside := c.own == "private" || c.own == "internal"; near["docs"].Dir != filepath.Join(up, "docs") || near["docs"].Seal == inside || near["extra"] != (runner.Neighbour{Repo: "else/extra", Dir: filepath.Join(up, "extra"), Seal: !inside}) || near["wrong"].Dir != "" {
			t.Errorf("on no roster, beside a %s one: %+v", c.own, near)
		}
		if len(near) != 5 {
			t.Errorf("%d neighbours: %v", len(near), near)
		}
	}
}

func TestWhatTheRosterLacksIsSaid(t *testing.T) {
	reads := func(names ...string) []fact.Check {
		return []fact.Check{{ID: "1", Repos: names}, {ID: "2", Repos: names}}
	}
	for _, c := range []struct {
		own   string
		names []string
		want  []string // how each line starts
	}{
		{"private", []string{"lib", "app"}, nil},
		{"private", []string{"docs"}, []string{"acme/docs: "}},
		{"private", []string{"tools@v1"}, []string{"acme/tools: "}},
		{"private", []string{"nowhere"}, []string{"nowhere: "}},
		{"private", []string{"else/nowhere"}, []string{"else/nowhere: "}},
		{"unknown", []string{"open"}, nil},
		{"unknown", []string{"lib"}, []string{"acme/app: "}},
		{"unknown", []string{"docs"}, []string{"acme/docs: ", "acme/app: "}},
	} {
		tr := &tree.Tree{Root: "/w/app", Repo: "acme/app", Config: &tree.Config{Repos: map[string]string{
			"acme/app": c.own, "acme/lib": "private", "acme/open": "public", "acme/tools": "unknown"}}}
		tr.Reg.Aliases = map[string]tree.Alias{"d": {Repo: "acme/docs"}, "l": {Repo: "acme/lib"}}
		got := unstated(tr, reads(c.names...))
		if len(got) != len(c.want) {
			t.Errorf("%s reads %v: %q", c.own, c.names, got)
			continue
		}
		for i := range got {
			if !strings.HasPrefix(got[i], c.want[i]) || !strings.Contains(got[i], tree.ReposKey) || !strings.Contains(got[i], ":public") {
				t.Errorf("%s reads %v: %q", c.own, c.names, got[i])
			}
		}
	}
}

// The build is asked of a real merge: both sides build and the merged tree does not.
func TestBuildProbe(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	r := newRepo(t)
	r.write("go.mod", "module example.com/x\n\ngo 1.21\n")
	r.write("lib/a.go", "package lib\n\nfunc Old() int { return 1 }\n")
	r.commit(worker, "base")
	main := r.git("rev-parse", "--abbrev-ref", "HEAD")
	r.git("checkout", "-q", "-b", "work")
	r.write("lib/b.go", "package lib\n\nfunc User() int { return Old() }\n")
	r.commit(worker, "use it")
	if code, out, errs := r.run("mergecheck", "--base", main, "--probe", "go-build"); code != Yes || !strings.Contains(out, "the merged tree builds") {
		t.Errorf("a good merge: %d %s%s", code, out, errs)
	}
	r.git("checkout", "-q", main)
	r.write("lib/a.go", "package lib\n\nfunc New() int { return 1 }\n")
	r.commit(worker, "rename it")
	r.git("checkout", "-q", "work")
	if code, out, errs := r.run("mergecheck", "--base", main, "--probe", "go-build"); code != No || !strings.Contains(out, "does not build and your head does") {
		t.Errorf("a merge that breaks the build: %d %s%s", code, out, errs)
	}
	if left := r.git("status", "--porcelain"); left != "" {
		t.Errorf("the probe left %s", left)
	}
}

// Each module answers for itself: an old fault in one hides no new one in another, and one whose
// packages cannot be loaded, or that has none, has not been looked at.
func TestBuildProbeByModule(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	const old, missing = "package x\n\nvar x = nothing\n", "package x\n\nimport _ \"example.com/gone\"\n"
	for name, c := range map[string]struct {
		files map[string]string // at both sides
		in    string            // the module that only the merge breaks
		want  int
		says  string
	}{
		"old fault first":    {map[string]string{"a/x.go": old, "b/x.go": "package x\n"}, "b", No, "module b of the merged tree does not build"},
		"old fault last":     {map[string]string{"a/x.go": "package x\n", "b/x.go": old}, "a", No, "module a of the merged tree does not build"},
		"old fault alone":    {map[string]string{"a/x.go": old, "b/x.go": "package x\n"}, "", Yes, "module a builds neither"},
		"missing dependency": {map[string]string{"a/x.go": missing, "b/x.go": "package x\n"}, "a", Unchecked, "module a: "},
		"no such Go":         {map[string]string{"a/x.go": "package x\n", "a/go.mod": "module example.com/a\n\ngo 1.999\n", "b/x.go": "package x\n"}, "a", Unchecked, "module a: "},
		"no packages":        {map[string]string{"b/x.go": "package x\n"}, "", Unchecked, "module a: "},
		"a quoted name":      {map[string]string{"a/x.go": "package x\n", "b/x.go": "package x\n", "it's/go.mod": "module example.com/c\n\ngo 1.21\n", "it's/x.go": "package x\n"}, "", Yes, "builds, in 3 Go modules"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			for _, dir := range []string{"a", "b"} {
				r.write(dir+"/go.mod", "module example.com/"+dir+"\n\ngo 1.21\n")
			}
			r.write("a/testdata/go.mod", "not read\n")
			for f, text := range c.files {
				r.write(f, text)
			}
			if c.in != "" {
				r.write(c.in+"/old.go", "package x\n\nfunc Old() {}\n")
			}
			r.commit(worker, "base")
			main := r.git("rev-parse", "--abbrev-ref", "HEAD")
			r.git("checkout", "-q", "-b", "work")
			r.write("docs/more.md", "more\n")
			if c.in != "" {
				r.write(c.in+"/user.go", "package x\n\nfunc User() { Old() }\n")
			}
			r.commit(worker, "use it")
			if c.in != "" {
				r.git("checkout", "-q", main)
				r.write(c.in+"/old.go", "package x\n\nfunc New() {}\n")
				r.commit(worker, "rename it")
				r.git("checkout", "-q", "work")
			}
			if code, out, errs := r.run("mergecheck", "--base", main, "--probe", "go-build"); code != c.want || !strings.Contains(out, c.says) {
				t.Errorf("%d %s%s", code, out, errs)
			}
		})
	}
}

// Of a brief that still has tables, a check that nothing reads must not leave a pass of the others.
func TestAnUnreadCheckIsNoPass(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	r := newRepo(t)
	r.git("rm", "-rq", "docs/streams/alpha/records")
	const one = "---\nschema: brief-v2\nbrief: alpha/01\ngate: model\n---\n# One\n\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check:ci | `test -d docs` | exit 0 |\n"
	for more, want := range map[string]int{
		"": Yes,
		"\nA line between.\n\n| 2 | check:ci | `false` | exit 0 |\n":          Unchecked,
		"\n| # | Check | Expect |\n|---|---|---|\n| 2 | `false` | exit 0 |\n": Unchecked,
		"\n<!-- open\n": Unchecked,
	} {
		r.write("docs/streams/alpha/brief-01-one.md", one+more)
		r.commit(worker, "the brief")
		for _, ref := range []string{"alpha/01", "docs/streams/alpha/brief-01-one.md"} {
			if code, out, errs := r.run("verifyrun", ref, "--dry-run"); code != want {
				t.Errorf("%q: %d, want %d\n%s%s", more, code, want, out, errs)
			}
		}
	}
}

type printer func(string)

func (p printer) Write(b []byte) (int, error) { p(string(b)); return len(b), nil }

// The time that the board was read is not the time that a run ended.
func TestALongRunIsRecorded(t *testing.T) {
	r := newRepo(t)
	r.commit(checker, "start")
	var out, errs bytes.Buffer
	c := &Call{Ask: r.ask, Version: "v9", Ctx: t.Context(), In: strings.NewReader(""), Out: &out, Env: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}, Now: clock}
	took := false
	c.Err = printer(func(s string) {
		if errs.WriteString(s); strings.HasPrefix(s, "c1: ") {
			took, c.Now = true, clock.Add(3*time.Hour)
		}
	})
	c.Do([]string{"verifyrun", "alpha/01", "--sandbox", "none", "--root", r.dir})
	if !took || !strings.Contains(out.String(), "record: ") {
		t.Errorf("%s%s", out.String(), errs.String())
	}
}

// What is written is judged by the time that it is then.
func TestARecordFromTheFuture(t *testing.T) {
	r := newRepo(t)
	r.commit(worker, "start")
	c := &Call{Ctx: t.Context(), Out: io.Discard, Err: io.Discard, Now: clock}
	tr, err := tree.Load(t.Context(), tree.Options{Root: r.dir, Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		now, at time.Duration
		ok      bool
	}{
		{0, 0, true}, {0, fact.Skew, true}, {0, fact.Skew + time.Second, false},
		{3 * time.Hour, 3 * time.Hour, true}, {3 * time.Hour, 3*time.Hour + fact.Skew + time.Second, false},
		{-time.Hour, 0, false}, // the clock was set back
	} {
		c.Now = clock.Add(x.now)
		_, err := c.writer(tr).Plan([]fact.Event{{V: 1, Kind: fact.KState, Brief: "alpha/01", At: clock.Add(x.at), Basis: fact.Recorded,
			State: &fact.StateChange{From: fact.Todo, To: fact.InProgress}}})
		var no stopped
		if future := errors.As(err, &no) && strings.Contains(err.Error(), "[gate-future-event]"); future == x.ok || err != nil && !future {
			t.Errorf("at %v, dated %v: %v", x.now, x.at, err)
		}
	}
}
