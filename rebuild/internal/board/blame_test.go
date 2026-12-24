package board

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestWritersMatchGit compares every line's writer with git blame's, over the repository named by BLAME_REPO.
func TestWritersMatchGit(t *testing.T) {
	root := os.Getenv("BLAME_REPO")
	if root == "" {
		t.Skip("BLAME_REPO names no repository")
	}
	v := NewView(root, &Config{}, Options{})
	files := strings.Fields(v.git.line("ls-files", "--", os.Getenv("BLAME_PATHS")))
	head := v.git.commit(v.git.line("rev-parse", "HEAD"))
	asked, differ := 0, 0
	for _, f := range files {
		ids, ok := v.git.writers(head, f)
		if !ok {
			asked++
			continue
		}
		out, _ := exec.Command("git", "-c", "diff.algorithm=myers", "-C", root, "blame", "--line-porcelain", "HEAD", "--", f).Output()
		for i, l := range blamedLines(string(out)) {
			if ids[i] != l.commit {
				differ++
				t.Errorf("%s:%d %.9s, git says %.9s", f, i+1, ids[i], l.commit)
				break
			}
		}
	}
	t.Logf("%d files, %d left to git, %d differ", len(files), asked, differ)
}

// TestSectionTouchedMatchesGit asks the shortcut and git's line history the same question of each brief's Evidence.
func TestSectionTouchedMatchesGit(t *testing.T) {
	root := os.Getenv("BLAME_REPO")
	if root == "" {
		t.Skip("BLAME_REPO names no repository")
	}
	v := NewView(root, &Config{}, Options{})
	decided, asked := 0, 0
	for _, f := range strings.Fields(v.git.line("ls-files", "--", os.Getenv("BLAME_PATHS"))) {
		raw, _ := v.git.show("HEAD", f)
		lines := strings.Split(string(raw), "\n")
		start, end, ok := evidenceLines(string(raw))
		if !ok {
			continue
		}
		emails := strings.Fields(strings.ToLower(v.git.line("log", "--format=%ae", "--", f)))
		out, _ := v.git.run("log", "-L", fmt.Sprintf("%d,%d:%s", start-1, end, f), "--format=%x01%ae")
		for _, id := range slices.Compact(slices.Sorted(slices.Values(emails))) {
			got, ok := v.git.sectionTouched(f, id, lines[start-1:end], start-1)
			if !ok {
				asked++
				continue
			}
			decided++
			want := false
			for line := range strings.SplitSeq(out, "\n") {
				who, ok := strings.CutPrefix(line, "\x01")
				want = want || ok && strings.ToLower(who) != id
			}
			if got != want {
				t.Errorf("%s by %s: %v, git says %v", f, id, got, want)
			}
		}
	}
	t.Logf("%d decided, %d left to git", decided, asked)
}
