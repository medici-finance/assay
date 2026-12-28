package tree

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// TestWhoWroteEachFileMatchesGit: the history is read once, and what that says about each brief's
// first and last author is what git says when it is asked about that one file.
func TestWhoWroteEachFileMatchesGit(t *testing.T) {
	r := newRepo(t)
	page := func(num string) string { return "docs/streams/a/brief-" + num + ".md" }
	as := func(uid int, name, p, text string) {
		t.Helper()
		r.write(p, text)
		r.git("add", "-A")
		mail := fmt.Sprintf("%d+%s@users.noreply."+"github.com", uid, name)
		r.git("-c", "user.name="+name, "-c", "user.email="+mail, "commit", "-q", "-m", "touch "+p)
	}
	r.stream("a", "| 01 | [x](brief-01.md) | 1 | M | todo | — | — |", "| 02 | [x](brief-02.md) | 1 | M | todo | — | — |", "| 03 | [x](brief-03.md) | 1 | M | todo | — | — |")
	as(11, "one", page("01"), briefText("a/01", ""))
	as(11, "one", page("02"), briefText("a/02", ""))
	as(14, "four", page("03"), briefText("a/03", ""))
	as(12, "two", page("01"), briefText("a/01", "")+"edited\n")
	as(13, "three", page("02"), briefText("a/02", "")+"edited\n") // the newest commit is not the first file's
	as(15, "five", "notes.md", "of no brief\n")

	tr := r.load(Options{})
	several := 0
	for _, num := range []string{"01", "02", "03"} {
		b := tr.ByID[fact.ID("a/"+num)]
		if b == nil {
			t.Fatalf("a/%s is not read: %v", num, tr.Gaps)
		}
		want := strings.Split(r.git("log", "--format=%ae", "--", b.Path), "\n")
		var got []string
		for _, c := range tr.Git.Commits {
			if slices.Contains(c.Files, b.Path) {
				got = append(got, fmt.Sprintf("%d+%s@users.noreply."+"github.com", c.Author.UID, c.Author.Login))
			}
		}
		if len(got) == 0 || got[0] != want[0] || got[len(got)-1] != want[len(want)-1] {
			t.Errorf("a/%s was written by %q, newest first; git says %q", num, got, want)
		}
		if last := tr.Git.Touched[b.Path]; last == nil || len(got) == 0 || !strings.HasPrefix(got[0], fmt.Sprintf("%d+", last.Author.UID)) {
			t.Errorf("a/%s was last written in %+v, want by %q", num, last, want[0])
		}
		if want[0] != want[len(want)-1] {
			several++
		}
	}
	if several != 2 {
		t.Fatalf("%d briefs have a first and another last author, want 2", several)
	}

	if err := os.WriteFile(filepath.Join(r.dir, ".git/HEAD"), []byte("ref: refs/heads/none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tr = r.load(Options{})
	if tr.Git.Err == nil || len(tr.ByID) != 3 {
		t.Fatalf("%d briefs, and the unread history is %v", len(tr.ByID), tr.Git.Err)
	}
	for id, b := range tr.ByID {
		if c, err := tr.LineOwner(b.Path, "# x"); err == nil || c != nil || tr.Git.Touched[b.Path] != nil {
			t.Errorf("%s: %+v wrote it (%v), though no history was read", id, c, err)
		}
	}
}
