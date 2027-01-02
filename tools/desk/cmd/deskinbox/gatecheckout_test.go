package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// cardForge shows the one sign-off card of a showForge as several issues.
type cardForge struct {
	*showForge
	numbers []int
}

func (f *cardForge) ListOpenIssues(deskkit.ForgeRepo) (out []deskkit.IssueSummary, _ error) {
	for _, n := range f.numbers {
		out = append(out, deskkit.IssueSummary{Number: n, Labels: []string{"verify-gate"}})
	}
	return out, nil
}

func (f *cardForge) GetIssueTyped(_ deskkit.ForgeRepo, n int, _ deskkit.TargetKind) (*deskkit.Issue, error) {
	iss := *f.issue
	iss.Number, iss.URL = n, fmt.Sprintf("https://github.com/example-org/tracker/issues/%d", n)
	return &iss, nil
}

// regression: #10501
func TestGateLooksAtACheckout(t *testing.T) {
	const repo = "example-org/tracker"
	fixture := gittest.NewFixture(t)
	if err := os.MkdirAll(filepath.Join(fixture.Dir, ".github/workflows"), 0o700); err != nil {
		t.Fatal(err)
	}
	sha := fixture.CommitFile(t, ".github/workflows/verify-gate-close.yml", "name: verify-gate-close\n", "install close workflow")
	if _, err := fixture.Git("remote", "add", "origin", "https://github.com/"+repo+".git"); err != nil {
		t.Fatal(err)
	}
	f := &cardForge{readyDecisionFixture(t), []int{7, 8, 9}}
	oldForge, oldRunner, oldLook, oldRead, oldDirty := forgeFor, runReaderFn, lookPathFn, readChangeAction, readDirty
	t.Cleanup(func() {
		forgeFor, runReaderFn, lookPathFn, readChangeAction, readDirty = oldForge, oldRunner, oldLook, oldRead, oldDirty
	})
	forgeFor = func(string, ...deskkit.RequestObserver) (deskkit.Forge, deskkit.ForgeRepo, error) {
		return f, deskkit.ForgeRepo{Owner: "example-org", Name: "tracker"}, nil
	}
	readChangeAction = readInboxAction
	t.Setenv(deskkit.RootsEnv, repo+"="+fixture.Dir)
	f.issue.Author = deskkit.Account{Login: "github-actions[bot]", ID: 88, Type: "Bot"}
	f.issue.Labels = []string{"verify-gate"}
	var card map[string]any
	at := func(head string) { // the default branch, and the card, are at head
		p := acceptancePacket{Repository: repo, Purpose: "verification-acceptance", Local: "example/01", Source: head, Run: "deadbeef", SourceURL: "https://github.com/" + repo + "/blob/" + head + "/docs/streams/example/01.md"}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		f.issue.Body = "<!-- verify-gate: example/01 -->\n\n<!-- assay-card: " + string(raw) + " -->\n\nPacket."
		f.commits = []deskkit.RepoCommit{{SHA: head}}
		card = map[string]any{"body": f.issue.Body, "card": p}
	}
	at(sha)
	lookPathFn = func(string) (string, error) { return "/fixture/statusgen", nil }
	preflight := func() {}
	runReaderFn = func(_ string, args []string) ([]byte, []byte, error) {
		if slices.Contains(args, "--verify-issues") {
			b, err := json.Marshal([]any{card})
			return b, nil, err
		}
		preflight()
		return nil, nil, nil
	}
	looks, failures := 0, 0
	readDirty = func(r *gitcore.Repo) (string, error) {
		if looks++; looks <= failures {
			return "", errors.New("unreadable folder")
		}
		return oldDirty(r)
	}
	loose := filepath.Join(fixture.Dir, "loose")
	write := func() {
		if err := os.WriteFile(loose, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// changes tells which cards are ready for a new consumer, and how often the checkout was looked at.
	changes := func(name string, wantReady string, wantLooks int) {
		t.Helper()
		looks = 0
		var out, diag bytes.Buffer
		if code := run([]string{"changes", repo, "--consumer", strings.NewReplacer(" ", "-", ",", "").Replace(name)}, &out, &diag, time.Now()); code != deskkit.ExitOK {
			t.Fatalf("%s: exit %d: %s", name, code, diag.String())
		}
		var batch changeBatch
		if err := json.Unmarshal(out.Bytes(), &batch); err != nil {
			t.Fatal(err)
		}
		var ready []string
		for _, e := range batch.Events {
			ready = append(ready, strings.TrimPrefix(e.ID, repo+"#"))
		}
		slices.Sort(ready)
		if len(ready)+len(batch.CouldNotCheck) != len(f.numbers) {
			t.Errorf("%s: a card is in neither list: %s", name, out.String())
		}
		if got := strings.Join(ready, " "); got != wantReady || looks != wantLooks {
			t.Errorf("%s: ready %q after %d looks, want %q after %d; %+v", name, got, looks, wantReady, wantLooks, diag.String())
		}
		if firstLooks.found != nil {
			t.Errorf("%s: a look is kept after the run", name)
		}
	}
	changes("clean", "7 8 9", 1+3)
	changes("clean, the next run", "7 8 9", 1+3)
	failures = 1
	changes("the first look fails", "8 9", 1+1+2)
	failures = 0
	preflight = write
	changes("changed while the first card was judged", "", 1+1+1) // the next card's look finds it and is kept
	preflight = func() {}
	changes("changed before the run", "", 1)
	if err := os.Remove(loose); err != nil {
		t.Fatal(err)
	}
	moved := false
	preflight = func() {
		if !moved {
			moved = true
			at(fixture.CommitFile(t, "more", "x\n", "more"))
		}
	}
	changes("HEAD moved while the first card was judged", "8 9", 1+1+2)
	preflight = func() {}

	// show keeps nothing: it judges one card.
	looks = 0
	for range 2 {
		if a, err := readInboxAction(repo, 7); err != nil || a.State != "ready" {
			t.Fatal(a, err)
		}
	}
	if looks != 4 {
		t.Errorf("two shows looked %d times, want 4", looks)
	}
}

// The gate goes by what git status says of an ignored folder: a file that git lists there makes the
// checkout modified, and another worktree that git does not list does not.
// regression: #10501
func TestGateReadsIgnoredFoldersAsGit(t *testing.T) {
	const nested = ".claude/worktrees/agent-1"
	for name, c := range map[string]struct {
		rules  string
		nested bool
		loose  map[string]string
		clean  bool
	}{
		"a rule that ends in /**": {
			rules: "data/logs/**\n",
			loose: map[string]string{"data/logs/.gitignore": "!notes.md\n", "data/logs/notes.md": "only copy\n"},
		},
		"a worktree below an ignored folder, and a ! line": {
			rules: "/.claude/worktrees/\n/.codex/*\n!/.codex/config.toml\n", nested: true, clean: true,
			loose: map[string]string{nested + "/untracked.txt": "only copy\n"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := gittest.NewFixture(t)
			put := func(p, text string) {
				t.Helper()
				p = filepath.Join(f.Dir, filepath.FromSlash(p))
				if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			git := func(args ...string) string {
				t.Helper()
				out, err := f.Git(args...)
				if err != nil {
					t.Fatal(args, err)
				}
				return out
			}
			put(".gitignore", c.rules)
			put(".codex/config.toml", "x\n")
			git("add", "-f", ".")
			git("commit", "-q", "-m", "rules")
			if c.nested {
				git("worktree", "add", "-q", "-b", "inner", filepath.FromSlash(nested))
			}
			for p, text := range c.loose {
				put(p, text)
			}
			if byGit := git("status", "--porcelain"); (byGit == "") != c.clean {
				t.Fatalf("git status: %q", byGit)
			}
			repo, err := gitcore.Open(f.Dir)
			if err != nil {
				t.Fatal(err)
			}
			head := git("rev-parse", "HEAD")
			for what, look := range map[string]func(*gitcore.Repo) (string, error){"first": firstLook(f.Dir, head), "last": readDirty} {
				if why := gateCheckout(repo, "example-org/tracker", head, head, look); (why == "") != c.clean {
					t.Errorf("the %s look: %q, want clean %v", what, why, c.clean)
				}
			}
		})
	}
}
