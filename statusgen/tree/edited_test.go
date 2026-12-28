package tree

import (
	"strings"
	"testing"
)

func TestPageEdits(t *testing.T) {
	const page, moved = "docs/streams/a/brief-01.md", "docs/streams/a/brief-01-x.md"
	r := newRepo(t)
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
	r.write(page, briefText("a/01", "files: [x]\n"))
	r.commit("start")
	r.write("x", "x")
	work := r.commit("work")
	r.write(page, briefText("a/01", "files: [x]\n")+"\nEvidence\n")
	r.commit("only text")
	r.write(page, briefText("a/01", "files: [x, y]\nversion: 2\nsources: [z]\n"))
	first := r.commit("fields")
	r.git("checkout", "-q", "-b", "side")
	r.write(page, briefText("a/01", "files: [x, y]\nversion: 2\ndecision-issue: 3\n"))
	r.commit("on a branch")
	r.git("checkout", "-q", "main")
	r.write("z", "z")
	r.commit("meanwhile")
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #8 from o/side", "side")
	second := r.git("rev-parse", "HEAD")
	r.git("mv", page, moved)
	r.stream("a", "| 01 | [T](brief-01-x.md) | 1 | M | todo | | |")
	r.commit("moved as it is")

	tr := r.load(Options{})
	b := tr.ByID["a/01"]
	show := func(since string) string {
		es, err := tr.PageEdits(b, tr.Git.ByHash[since])
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range es {
			out = append(out, tr.Git.ByHash[e.Landing.Hash].Hash[:7]+" "+strings.Join(e.Fields, ","))
		}
		return strings.Join(out, "; ")
	}
	if got, want := show(work), first[:7]+" files; "+second[:7]+" decision-issue"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got, want := show(first), second[:7]+" decision-issue"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := show(second); got != "" {
		t.Errorf("a move changes nothing: %s", got)
	}
	if _, err := (&Tree{}).PageEdits(b, nil); err == nil {
		t.Error("a tree that was not read tells nothing")
	}
}
