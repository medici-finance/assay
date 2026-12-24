package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// silent finds one issue that carries the marker, and then cannot show it.
type silent struct {
	forge.Forge
	found bool
}

func (silent) GetIssue(forge.Repo, int) (*forge.Issue, error)                        { return nil, nil }
func (silent) ListIssues(forge.Repo, forge.IssueListQuery) (*forge.IssueList, error) { return nil, nil }
func (silent) ListLabels(forge.Repo) ([]string, error)                               { return nil, nil }
func (silent) FileIssue(forge.Repo, forge.IssueInput) (*forge.IssueRef, error)       { return nil, nil }
func (s silent) SearchIssues(forge.Repo, forge.SearchIssuesInput) ([]forge.IssueSearchResult, error) {
	if !s.found {
		return nil, nil
	}
	return []forge.IssueSearchResult{{Number: 9, Body: "<!-- decision-gate: a/01 -->"}}, nil
}

type resolver = func(forge.Repo, string, ...forge.Observer) (forge.Forge, forge.Resolution, error)

func answering(f forge.Forge) resolver {
	return func(forge.Repo, string, ...forge.Observer) (forge.Forge, forge.Resolution, error) {
		return f, forge.Resolution{}, nil
	}
}

func TestEnsureStopsWithoutAnAnswer(t *testing.T) {
	defer func(old resolver) { resolve = old }(resolve)
	t.Setenv("HOME", t.TempDir())
	const could = "refusing to create"
	for _, c := range []struct {
		name, named string
		resolve     resolver
		want        []string
	}{
		{"no resolver", "", nil, []string{could, "cause: no forge resolver"}},
		{"no forge", "", answering(nil), []string{could, "cause: the forge resolver returned no forge"}},
		{"named issue", "decision-issue: 4\n", answering(silent{}), []string{"names decision-issue #4, which could not be read", could}},
		{"found issue", "", answering(silent{found: true}), []string{"candidate decision issue #9 for a/01 could not be read", could}},
		{"filed issue", "", answering(silent{}), []string{"issue create"}},
	} {
		brief := filepath.Join(t.TempDir(), "01.md")
		text := "---\nbrief: a/01\ntitle: T\ngate: human\n" + c.named + "---\n\n## Human decision\n\nPick.\n\nDefault if no answer: none — blocks until answered\n"
		if err := os.WriteFile(brief, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		r, w, _ := os.Pipe()
		old := os.Stderr
		os.Stderr, resolve = w, c.resolve
		out := (&ensure{file: brief, repo: "o/r", at: "start", role: "dispatcher"}).run()
		os.Stderr = old
		w.Close()
		said, _ := io.ReadAll(r)
		if out.code != kit.ExitUnverifiable || out.number != 0 {
			t.Errorf("%s: exit %d, issue %d; want could-not-check\n%s", c.name, out.code, out.number, said)
		}
		for _, want := range c.want {
			if !strings.Contains(string(said), want) {
				t.Errorf("%s said %q; want %q", c.name, said, want)
			}
		}
	}
}
