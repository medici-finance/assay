package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// serverRecord maps each recorded object to how often it is recorded, and checks the form.
func serverRecord(t *testing.T, work string) map[string]int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(work, ".git", cellscratch.FetchedFile))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	address := mustGit(t, work, "config", "remote.origin.url")
	had := map[string]int{}
	for line := range strings.Lines(string(b)) {
		sha, rest, _ := strings.Cut(line, "\t\t")
		if len(sha) != 40 || !strings.HasPrefix(rest, "'refs/") || !strings.HasSuffix(rest, "' of "+address+"\n") {
			t.Fatalf("record line %q", line)
		}
		had[sha]++
	}
	return had
}

// What a fetch brought and what a push was accepted for are recorded, each once and also
// from a linked worktree; a command that failed records nothing.
//
// regression: #5353
func TestServerRecord(t *testing.T) {
	work := newRepo(t, allowedSlug)
	withEnv(t, work)
	asWorker(t)
	base := mustGit(t, work, "rev-parse", "HEAD")
	commit := func(name string) string {
		return mustGit(t, work, "commit-tree", "HEAD^{tree}", "-p", base, "-m", name)
	}
	pull, moved := commit("pull"), commit("moved")
	mustGit(t, work, "push", "origin", pull+":refs/pull/7/head", moved+":refs/heads/topic")
	want := map[string]int{}
	check := func(what string, code int, ok bool) {
		t.Helper()
		if got := serverRecord(t, work); (code == deskkit.ExitOK) != ok || !maps.Equal(got, want) {
			t.Fatalf("%s: exit %d, recorded %v, want %v", what, code, got, want)
		}
	}
	want[base], want[moved] = 1, 1
	for range 2 {
		check("plain fetch", run([]string{"fetch"}), true)
	}
	want[pull] = 1
	check("fetch --pr", run([]string{"fetch", "--pr", "7"}), true)
	mustGit(t, work, "branch", "-f", "pr7", commit("made here"))
	check("fetch into a branch that has moved on", run([]string{"fetch", "--pr", "7"}), false)

	mustGit(t, work, "worktree", "add", "-b", "feature", filepath.Join(t.TempDir(), "wt"))
	wt := mustGit(t, work, "worktree", "list", "--porcelain")
	wt = strings.TrimPrefix(strings.Split(wt[strings.LastIndex(wt, "worktree "):], "\n")[0], "worktree ")
	mustGit(t, wt, "commit", "--allow-empty", "-m", "feature")
	getwd = func() (string, error) { return wt, nil }
	want[mustGit(t, wt, "rev-parse", "HEAD")] = 1
	for range 2 {
		check("push from a worktree", run([]string{"push", "--as", "worker"}), true)
	}
	mustGit(t, wt, "commit", "--amend", "--allow-empty", "-m", "rewritten")
	check("push the server refused", run([]string{"push", "--as", "worker"}), false)
}

// Writers at the same time lose nothing, and the file stays bounded: it drops its older
// half, whole lines only.
//
// regression: #5353
func TestServerRecordWriters(t *testing.T) {
	work := newRepo(t, allowedSlug)
	address := mustGit(t, work, "config", "remote.origin.url")
	object := func(n int) string { return fmt.Sprintf("%040x", n+1) }
	var wg sync.WaitGroup
	for n := range 20 {
		wg.Go(func() {
			if err := recordOnServer(work, []gitcore.ReceivedRef{{Name: "refs/heads/x", Object: object(n)}}, address); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := serverRecord(t, work); len(got) != 20 {
		t.Fatalf("%d of 20 writers recorded", len(got))
	}
	limit := serverRecordLimit
	defer func() { serverRecordLimit = limit }()
	serverRecordLimit = 2000
	for n := range 50 {
		if err := recordOnServer(work, []gitcore.ReceivedRef{{Name: "refs/heads/x", Object: object(100 + n)}}, address); err != nil {
			t.Fatal(err)
		}
	}
	got := serverRecord(t, work)
	if st, err := os.Stat(filepath.Join(work, ".git", cellscratch.FetchedFile)); err != nil || st.Size() > 2000 || got[object(149)] != 1 || got[object(0)] != 0 {
		t.Fatalf("size %v, %d lines, %v", st.Size(), len(got), err)
	}
	if left, _ := filepath.Glob(filepath.Join(work, ".git", "*.tmp")); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestPushAccepted(t *testing.T) {
	for out, want := range map[string]bool{
		"To x\n*\trefs/heads/a:refs/heads/a\t[new branch]\nDone\n": true,
		"=\trefs/heads/a:refs/heads/a\t[up to date]\n":             true,
		"!\trefs/heads/a:refs/heads/a\t[rejected] (fetch first)\n": false,
		" \trefs/heads/ba:refs/heads/ba\t1..2\n":                   false,
		"":                                                         false,
	} {
		if got := pushAccepted(out, "a"); got != want {
			t.Errorf("pushAccepted(%q) = %v", out, got)
		}
	}
}

func TestWithoutUserinfo(t *testing.T) {
	scpForm := "forge.example" + ":" + "o/r.git"
	for address, want := range map[string]string{
		"https://x-access-token:secret@forge.example/o/r.git": "https://forge.example/o/r.git",
		"https://forge.example/o/r.git":                       "https://forge.example/o/r.git",
		"git@" + scpForm:                                      scpForm,
		// Not a server's, and nothing may be left that looks like one.
		"/srv/git@" + scpForm:        "/srv/git@" + scpForm,
		"../git@" + scpForm:          "../git@" + scpForm,
		"file:///srv/git@" + scpForm: "file:///srv/git@" + scpForm,
		"ext::ssh git@" + scpForm:    "ext::ssh git@" + scpForm,
	} {
		if got := withoutUserinfo(address); got != want || strings.Contains(got, "secret") {
			t.Errorf("withoutUserinfo(%q) = %q", address, got)
		}
	}
}
