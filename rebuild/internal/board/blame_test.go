package board

import (
	"os"
	"os/exec"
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
