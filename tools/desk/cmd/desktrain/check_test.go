package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
	"github.com/medici-finance/assay/tools/desk/internal/repin"
)

func git(t *testing.T, f *gittest.Fixture, args ...string) string {
	t.Helper()
	out, err := f.Git(args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func put(t *testing.T, f *gittest.Fixture, file, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(f.Dir, file)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.Dir, file), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, f, "add", "--", file)
	git(t, f, "commit", "-q", "-m", "x")
	return git(t, f, "rev-parse", "HEAD")
}

// The job that merges goes by the exit code: 0 is the recomputed commit, 5 is another one, with
// the reason on standard output, and 6 is everything that could not be found out.
func TestCheck(t *testing.T) {
	forge, clone := gittest.NewFixture(t), gittest.NewFixture(t)
	git(t, forge, "branch", "-M", "main")
	put(t, forge, repin.RulesPath, `schema: assay-repin-v1
pinned: {path: pin, find: '^(v\S+)\n$'}
wait: [{path: stamp, find: '^{next}\n$'}]
author: {name: "train[bot]", email: "train@example.test"}
commits: [{message: "pin {new}", edits: [{path: pin, write: "{new}\n"}]}]
pull: {title: "Pin {new}", body: "From {old}.\n"}
`)
	put(t, forge, "stamp", "1.0.2\n")
	base := put(t, forge, "pin", "v1.0.0\n")
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = append(sent, r.Method)
		_, _ = w.Write([]byte(`{"default_branch": "main"}`))
	}))
	t.Cleanup(srv.Close)
	web := attesttest.Publish(t, attesttest.Release{Tag: "v1.0.1"})
	t.Cleanup(deskkit.SetCITokenAPIBaseForTest(srv.URL))
	d := deps{get: web.Get, root: web.Root, token: "ghs_test",
		git: func(deskkit.ForgeRepo) string { return forge.Dir }}

	repo, err := gitcore.Open(clone.Dir)
	if err != nil {
		t.Fatal(err)
	}
	site := repin.Site{Repo: repo, Main: "main", Get: web.Get, Root: web.Root, Fetch: func(specs ...string) error {
		return repo.Fetch(gitcore.FetchOpts{URL: forge.Dir, RefSpecs: specs})
	}}
	rel, err := repin.Latest(web.Get, web.Root)
	if err != nil {
		t.Fatal(err)
	}
	c, err := site.Make(rel, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Push(gitcore.PushOpts{URL: forge.Dir, RefSpecs: []string{c.Head + ":refs/pull/5/head"}}); err != nil {
		t.Fatal(err)
	}
	run := func(code int, says string, args ...string) {
		t.Helper()
		var out, errs bytes.Buffer
		got := execute(append([]string{"check", "--root", clone.Dir}, args...), &out, &errs, d)
		where := &out
		if code == deskkit.ExitUnverifiable {
			where = &errs
			if out.Len() > 0 {
				t.Errorf("%v: a reason on standard output, though nothing was refused: %s", args, &out)
			}
		}
		if got != code || !strings.Contains(where.String(), says) {
			t.Errorf("%v: exit %d, want %d and %q\n%s%s", args, got, code, says, &out, &errs)
		}
	}
	good := []string{"--repo", "o/r", "--pr", "5", "--head", c.Head}
	run(0, "o/r#5 at "+c.Head+" is exactly: Pin v1.0.1.", good...)
	run(deskkit.ExitRefused, "not at "+base, "--repo", "o/r", "--pr", "5", "--head", base)
	run(deskkit.ExitUnverifiable, "", "--repo", "o/r", "--pr", "6", "--head", c.Head)
	run(deskkit.ExitUnverifiable, "full commit id", "--repo", "o/r", "--pr", "5", "--head", c.Head[:12])
	run(deskkit.ExitUnverifiable, "full commit id", "--repo", "o/r", "--head", c.Head)
	run(deskkit.ExitUnverifiable, "--repo", "--pr", "5", "--head", c.Head)
	for _, m := range sent {
		if m != http.MethodGet {
			t.Errorf("it sent a %s", m)
		}
	}

	// Another commit at the pull request, and that commit asked for.
	git(t, forge, "update-ref", "refs/pull/5/head", base)
	run(deskkit.ExitRefused, "not at "+c.Head, good...)
	run(deskkit.ExitRefused, "gives "+c.Head, "--repo", "o/r", "--pr", "5", "--head", base)
	git(t, forge, "update-ref", "refs/pull/5/head", c.Head)
	// main pins the release already.
	put(t, forge, "pin", "v1.0.1\n")
	run(deskkit.ExitRefused, "pin has changed on main", good...)
	d.get = func(string) ([]byte, error) { return nil, errors.New("down") }
	run(deskkit.ExitUnverifiable, "down", good...)
}
