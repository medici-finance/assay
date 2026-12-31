package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A fetched pull request head is recorded with its object, source and address, once; a
// fetch that left the local branch where it was, and a plain fetch, record nothing.
//
// regression: #5353
func TestFetchRecorded(t *testing.T) {
	work := newRepo(t, "example-org/tracker")
	withEnv(t, work)
	base := mustGit(t, work, "rev-parse", "HEAD")
	mustGit(t, work, "commit", "--allow-empty", "-m", "pull")
	head := mustGit(t, work, "rev-parse", "HEAD")
	mustGit(t, work, "push", "origin", "HEAD:refs/pull/7/head")
	mustGit(t, work, "reset", "--hard", base)
	record := func() string {
		b, err := os.ReadFile(filepath.Join(work, ".git", "assay-fetched"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	if code := run([]string{"fetch"}); code != deskkit.ExitOK || record() != "" {
		t.Fatalf("plain fetch: exit %d, record %q", code, record())
	}
	want := head + "\t\t'refs/pull/7/head' of " + mustGit(t, work, "config", "remote.origin.url") + "\n"
	for range 2 {
		if code := run([]string{"fetch", "--pr", "7"}); code != deskkit.ExitOK || record() != want {
			t.Fatalf("exit %d, record %q, want %q", code, record(), want)
		}
	}
	mustGit(t, work, "branch", "-f", "pr7", mustGit(t, work, "commit-tree", "HEAD^{tree}", "-m", "made here"))
	if code := run([]string{"fetch", "--pr", "7"}); code == deskkit.ExitOK || record() != want {
		t.Fatalf("a branch the server does not have was recorded: exit %d, %q", code, record())
	}
}

func TestWithoutUserinfo(t *testing.T) {
	scpForm := "forge.example" + ":" + "o/r.git"
	for address, want := range map[string]string{
		"https://x-access-token:secret@forge.example/o/r.git": "https://forge.example/o/r.git",
		"https://forge.example/o/r.git":                       "https://forge.example/o/r.git",
		"git@" + scpForm:                                      scpForm,
	} {
		if got := withoutUserinfo(address); got != want || strings.Contains(got, "secret") {
			t.Errorf("withoutUserinfo(%q) = %q", address, got)
		}
	}
}
