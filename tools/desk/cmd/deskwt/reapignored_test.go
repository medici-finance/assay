package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A dead session's pushed worktree can hold the only copy of something in a folder that is ignored.
// Before the reap arm deletes the worktree it asks for all that go-git's full status finds, also
// where a quicker look would stay out of the folder. The check for files that are kept nowhere else
// would hold both worktrees here on its own, so what the status itself said is asserted too.
// regression: #10501
func TestReapSeesIntoIgnoredFolders(t *testing.T) {
	for name, c := range map[string]struct {
		tracked map[string]string
		kept    string // the only copy, in a worktree of its own when nested
		nested  string
		seen    string // what the full status says of it
	}{
		"a rule that ends in /**": {
			tracked: map[string]string{".gitignore": "data/logs/**\n"},
			kept:    "data/logs/notes.md",
			seen:    "?? data/logs/notes.md",
		},
		"a worktree below an ignored folder, and a ! line": {
			tracked: map[string]string{
				".gitignore":         "/.claude/worktrees/\n/.codex/*\n!/.codex/config.toml\n",
				".codex/config.toml": "x\n",
			},
			nested: ".claude/worktrees/agent-1",
			kept:   ".claude/worktrees/agent-1/untracked.txt",
			seen:   "?? .claude/worktrees/agent-1/",
		},
	} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target := addWorktree(t, "outer")
			put := func(p, text string) {
				t.Helper()
				p = filepath.Join(target, filepath.FromSlash(p))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				writeFile(t, p, text)
			}
			for p, text := range c.tracked {
				put(p, text)
			}
			mustGit(t, target, "add", "-f", ".")
			mustGit(t, target, "commit", "-m", "work on the branch")
			mustGit(t, target, "push", "--quiet", "-u", "origin", headBranch(t, target))
			advanceOriginMain(t, work)
			if c.nested != "" {
				mustGit(t, target, "worktree", "add", "-b", "inner", filepath.FromSlash(c.nested))
			} else {
				put(filepath.Dir(c.kept)+"/.gitignore", "!"+filepath.Base(c.kept)+"\n")
			}
			put(c.kept, "only copy\n")
			lockAs(t, work, target, "dead-sess")
			plantBeacon(t, "dead-sess", time.Now().Add(-6*time.Hour))

			gate := dirtyAnyIn
			t.Cleanup(func() { dirtyAnyIn = gate })
			said := []string{}
			dirtyAnyIn = func(sc *sweepCtx, rt string) (string, error) {
				out, err := gate(sc, rt)
				if err == nil && filepath.Base(rt) == filepath.Base(target) {
					said = append(said, out)
				}
				return out, err
			}

			_, errout := runCapErr(t, []string{"prune", "--reap-dead-sessions"})
			if len(said) != 1 || !strings.Contains(said[0], c.seen) {
				t.Errorf("the full status said %q of the worktree, want one answer that names %q", said, c.seen)
			}
			if want := "dirty (uncommitted or untracked files present): "; !strings.Contains(errout, want) {
				t.Errorf("the worktree is not held by its status:\n%s", errout)
			}
			if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(c.kept))); err != nil {
				t.Errorf("the only copy is gone: %v\n%s", err, errout)
			}
			if strings.Contains(errout, "REAP ") {
				t.Errorf("a worktree was reaped:\n%s", errout)
			}
		})
	}
}
