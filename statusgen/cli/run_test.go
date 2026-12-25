package cli

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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

// Of a brief that still has tables, a check that nothing reads must not leave a pass of the others.
func TestAnUnreadCheckIsNoPass(t *testing.T) {
	if err := (runner.Netns{}).Ready(context.Background()); err != nil {
		t.Skip("no sandbox here:", err)
	}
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
