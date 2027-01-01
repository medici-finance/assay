package main

// lockedentry.go — what a locked entry still holds once its worktree has lost its .git file.
//
// --reclaim-stale-locks unlocks such an entry, and git's prune then drops it. Its HEAD may be all
// it holds, and safe elsewhere. But an interrupted rebase, merge or bisect, a ref under
// refs/worktree/, a commit that was reset away and a staged file live in the entry alone. So the
// lock and the entry stay unless nothing but a HEAD that is safe elsewhere would go.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// plainEntryFiles are the files of an entry that no work is lost with. HEAD, logs/HEAD, ORIG_HEAD
// and index are looked into below. FETCH_HEAD names what another repository has. Any other file
// holds the entry, whatever git or another tool means by it.
var plainEntryFiles = map[string]bool{
	"HEAD": true, "logs/HEAD": true, "ORIG_HEAD": true, "index": true,
	"commondir": true, "gitdir": true, "locked": true, "FETCH_HEAD": true, "COMMIT_EDITMSG": true,
	"config.worktree": true, "info/sparse-checkout": true,
}

// brokenLockedHolds judges each locked entry whose worktree has no .git file, among the paths a
// sweep may unlock, and returns for the ones that must stay the reason and the way back.
func brokenLockedHolds(guard *pathGuard, dir, cwd string, locked map[string]string) map[string]string {
	byPath := map[string][]string{}
	entries, _ := os.ReadDir(filepath.Join(guard.commonDir, "worktrees")) // unreadable: the caller unlocks nothing
	for _, e := range entries {
		if path, err := entryPath(guard.adminEntry(e.Name())); err == nil {
			byPath[path] = append(byPath[path], guard.adminEntry(e.Name()))
		}
	}
	holds := map[string]string{}
	var asked []string
	var commits [][]string
	for rt := range locked {
		if rt == guard.sharedCheckout || rt == cwd || !guard.allowed(rt) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(rt, ".git")); err == nil {
			continue
		}
		switch admins := byPath[rt]; len(admins) {
		case 0: // the caller holds a path without an entry
		case 1:
			named, why := entryHolds(guard, dir, rt, admins[0])
			if why != "" {
				holds[rt] = why
			} else {
				asked, commits = append(asked, rt), append(commits, named)
			}
		default:
			holds[rt] = "could-not-check: more than one entry names this path"
		}
	}
	loose, errs := looseCommits(dir, commits)
	for i, rt := range asked {
		if errs[i] != nil {
			holds[rt] = "could-not-check: " + errText(errs[i])
		} else if j := slices.IndexFunc(commits[i], func(sha string) bool { return loose[sha] }); j >= 0 {
			holds[rt] = "its entry names commit " + commits[i][j][:12] + ", which is on no branch, tag or remote"
		}
	}
	for rt := range holds {
		holds[rt] += "; the entry and its lock stay. " + wayBack(guard, rt)
	}
	return holds
}

// wayBack tells how to make a worktree of rt again from its entry.
func wayBack(guard *pathGuard, rt string) string {
	repair := "git -C " + deskkit.ShellQuote(guard.sharedCheckout) + " worktree repair"
	if _, err := os.Lstat(rt); err == nil {
		return "To get the worktree back, run `" + repair + "`"
	}
	folder := deskkit.ShellQuote(rt)
	return "To get the worktree back, run `mkdir -p " + folder + " && " + repair + "`, then `git -C " + folder + " restore .` for its files"
}

// entryHolds says what the entry holds beyond commits, "" for nothing, and which commits it names.
func entryHolds(guard *pathGuard, dir, rt, admin string) (commits []string, why string) {
	why = adminHeadHold(dir, admin, func(head string) string {
		commits = append(commits, head)
		return ""
	})
	if why != "" {
		return nil, why
	}
	index := false
	err := filepath.WalkDir(admin, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(admin, p)
		if err != nil {
			return err
		}
		if name = filepath.ToSlash(name); !plainEntryFiles[name] {
			why = "its entry holds " + name
			return filepath.SkipAll
		}
		switch name {
		case "index":
			index = true
		case "ORIG_HEAD", "logs/HEAD":
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for line := range strings.Lines(string(raw)) {
				// A reflog line starts with the commit before and the commit after.
				words := strings.Fields(line)
				for _, sha := range words[:min(2, len(words))] {
					if isFullSHA(sha) && strings.Trim(sha, "0") != "" {
						commits = append(commits, strings.ToLower(sha))
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, "could-not-check: " + errText(err)
	}
	if why != "" || !index {
		return commits, why
	}
	place := rt
	if fi, err := os.Stat(rt); err != nil || !fi.IsDir() {
		place = guard.commonDir // git has to start somewhere, and reads no worktree here
	}
	_, said, err := targetGit(guard.commonDir, admin, place, "diff-index", "--cached", "--quiet", "--no-ext-diff", "--ignore-submodules=dirty", "HEAD", "--")
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return commits, "its entry holds staged changes"
	} else if err != nil {
		return commits, fmt.Sprintf("could-not-check: its staged changes: %v %s", err, strings.TrimSpace(said))
	}
	// Git takes the word of the index for what is staged (stagedIn).
	repo, err := gitcore.OpenEntry(admin)
	if err != nil {
		return commits, "could-not-check: its staged changes: " + errText(err)
	}
	if staged, err := stagedPaths(guard.commonDir, admin, place, repo); err != nil {
		return commits, "could-not-check: its staged changes: " + errText(err)
	} else if len(staged) > 0 {
		return commits, "its entry holds staged changes"
	}
	return commits, ""
}
