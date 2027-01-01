package tree

import (
	"strings"
	"testing"
)

// What a delivery brought can go again in many ways, and stay in many.
// regression: #10040 — a revert that was reverted, or that left a part, counted for good.
// regression: #10635 — the words alone cleared a revert, with one line or one file of the work back.
func TestSinceLanding(t *testing.T) {
	const page = "docs/streams/a/brief-01.md"
	old, work := "one\ntwo\nthree\n", "one\nTWO\nthree\nfour\n"
	back := func(r repo, says string) string { // other lines change too, so only the message tells
		r.write("x", old+"other\n")
		r.git("rm", "-q", "new")
		return r.commit(says)
	}
	again := func(r repo, says string) string {
		r.write("x", work)
		r.write("new", "new\n")
		return r.commit(says)
	}
	pull := func(r repo, n int, commit string, more ...string) string { // a pull request that reverts
		r.git("checkout", "-q", "-b", "side")
		r.git(append(append([]string{"revert", "--no-edit"}, more...), commit)...)
		return r.press(n, func() {})
	}
	for name, c := range map[string]struct {
		after func(r repo, landing string)
		gone  bool
		rev   int
	}{
		"nothing after it":  {func(repo, string) {}, false, 1},
		"other work":        {func(r repo, _ string) { r.write("z", "z"); r.commit("more") }, false, 1},
		"work on top of it": {func(r repo, _ string) { r.write("x", work+"five\n"); r.commit("more") }, false, 1},
		"reverted":          {func(r repo, h string) { r.git("revert", "--no-edit", h) }, true, 1},
		"reverted, and other lines changed": {func(r repo, h string) {
			back(r, "back again\n\nThis reverts commit "+h+".")
			again(r, "anew")
		}, true, 1},
		"said to be reverted, and a file is left": {func(r repo, h string) {
			r.write("x", old)
			r.commit("back again\n\nThis reverts commit " + h + ".")
		}, false, 1},
		"reverted in two parts": {func(r repo, h string) {
			r.write("x", old+"other\n")
			r.commit("one\n\nThis reverts commit " + h + ".")
			r.git("rm", "-q", "new")
			r.commit("two\n\nThis reverts commit " + h + ".")
			again(r, "anew")
		}, true, 1},
		"the revert reverted": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.git("revert", "--no-edit", "HEAD")
		}, false, 1},
		"that reverted again": {func(r repo, h string) {
			for range 3 {
				r.git("revert", "--no-edit", h)
				h = "HEAD"
			}
		}, true, 1},
		"the merge of a revert reverted": {func(r repo, h string) {
			pull(r, 9, pull(r, 8, h), "-m", "1")
		}, false, 1},
		"the commit of a merged revert reverted": {func(r repo, h string) {
			pull(r, 8, h)
			r.git("revert", "--no-edit", "HEAD^2")
		}, false, 1},
		"the revert reverted, in the forge's words": {func(r repo, _ string) {
			back(r, "Revert \"work\" (#8)\n\nReverts o/n#5")
			again(r, "Revert \"Revert \"work\"\" (#9)\n\nReverts o/n#8")
		}, false, 1},
		"each says that it reverts the other": {func(r repo, _ string) {
			back(r, "Revert \"work\" (#8)\n\nReverts o/n#5\nReverts o/n#9")
			again(r, "Revert \"Revert \"work\"\" (#9)\n\nReverts o/n#8")
		}, false, 1},
		"another revert reverted": {func(r repo, _ string) {
			back(r, "Revert \"work\" (#8)\n\nReverts o/n#5")
			again(r, "Revert \"Revert \"more\"\" (#9)\n\nReverts o/n#7")
		}, true, 1},
		"said to be back, and it is not": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.write("z", "z")
			r.commit("Revert the revert\n\nThis reverts commit " + r.git("rev-parse", "HEAD") + ".")
		}, true, 1},
		"a revert reverted, and one line is back": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.write("x", "one\nTWO\nthree\n")
			r.commit("Revert the revert\n\nThis reverts commit " + r.git("rev-parse", "HEAD") + ".")
		}, true, 1},
		"a revert reverted, and one file is back": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.write("x", work)
			r.commit("Revert the revert\n\nThis reverts commit " + r.git("rev-parse", "HEAD") + ".")
		}, true, 1},
		"said to be back by an unrelated commit, and other work has a line of it": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			by := r.git("rev-parse", "HEAD")
			r.write("x", old+"four\n")
			r.commit("other work")
			r.write("z", "z")
			r.commit("Revert the revert\n\nThis reverts commit " + by + ".")
		}, true, 1},
		"a merged revert reverted, and one file is back": {func(r repo, h string) {
			pull(r, 8, h)
			r.write("x", work)
			r.commit("Revert the revert\n\nThis reverts commit " + r.git("rev-parse", "HEAD^2") + ".")
		}, true, 1},
		"the merge of a revert reverted, and one file is back": {func(r repo, h string) {
			m := pull(r, 8, h)
			r.write("x", work)
			r.commit("Revert the revert\n\nThis reverts commit " + m + ".")
		}, true, 1},
		"the revert reverted, and the merge keeps one line of it": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.git("checkout", "-q", "-b", "side")
			r.git("revert", "--no-edit", "HEAD")
			r.press(9, func() {
				r.write("x", "one\nTWO\nthree\n")
				r.git("rm", "-qf", "new")
			})
		}, true, 1},
		"the revert reverted below other changes": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			by := r.git("rev-parse", "HEAD")
			r.write("x", "zero\n"+old)
			r.commit("other work")
			r.write("x", "zero\n"+work)
			r.write("new", "new\n")
			r.commit("Revert the revert\n\nThis reverts commit " + by + ".")
		}, false, 1},
		"back, gone again in words alone, and anew": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.git("revert", "--no-edit", "HEAD")
			back(r, "gone again\n\nThis reverts commit "+r.git("rev-parse", "HEAD")+".")
			again(r, "anew")
		}, true, 1},
		"back, gone again in words alone, and that reverted": {func(r repo, h string) {
			r.git("revert", "--no-edit", h)
			r.git("revert", "--no-edit", "HEAD")
			by := back(r, "gone again\n\nThis reverts commit "+r.git("rev-parse", "HEAD")+".")
			again(r, "back\n\nThis reverts commit "+by+".")
		}, false, 1},
		"another change reverted": {func(r repo, h string) {
			r.write("z", "z")
			r.commit("back\n\nThis reverts commit " + strings.Repeat("a", 40) + ".")
		}, false, 1},
		"the forge's own words":             {func(r repo, _ string) { back(r, "Revert \"work\" (#9)\n\nReverts o/n#5"); again(r, "anew") }, true, 1},
		"its words alone":                   {func(r repo, _ string) { r.write("z", "z"); r.commit("Revert \"work\" (#9)\n\nReverts o/n#5") }, false, 1},
		"another repository's pull request": {func(r repo, _ string) { back(r, "Revert \"work\" (#9)\n\nReverts o/other#5"); again(r, "anew") }, false, 1},
		"taken back without a word":         {func(r repo, _ string) { r.write("x", old); r.git("rm", "-q", "new"); r.commit("tidy") }, true, 1},
		"taken back, and done anew": {func(r repo, _ string) {
			r.write("x", old)
			r.git("rm", "-q", "new")
			r.commit("tidy")
			r.write("x", work)
			r.write("new", "new\n")
			r.commit("again")
		}, true, 1},
		"in two steps": {func(r repo, _ string) {
			r.write("x", old)
			r.commit("tidy")
			r.git("rm", "-q", "new")
			r.commit("tidy more")
		}, true, 1},
		"below other changes":                {func(r repo, _ string) { r.write("x", "zero\n"+old); r.git("rm", "-q", "new"); r.commit("tidy") }, true, 1},
		"a part of it only":                  {func(r repo, _ string) { r.write("x", old); r.commit("tidy") }, false, 1},
		"every file of it moved away":        {func(r repo, _ string) { r.git("mv", "x", "y"); r.git("mv", "new", "newer"); r.commit("move") }, true, 1},
		"its fragment went with the release": {func(r repo, _ string) { r.git("rm", "-q", "changelog/x.md"); r.commit("release") }, false, 1},
		"on a branch that landed": {func(r repo, h string) {
			r.git("checkout", "-q", "-b", "side")
			r.git("revert", "--no-edit", h)
			r.git("checkout", "-q", "main")
			r.write("z", "z")
			r.commit("meanwhile")
			r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #8 from o/side", "side")
		}, true, 1},
		"by a merge itself": {func(r repo, _ string) {
			r.git("checkout", "-q", "-b", "side")
			r.write("z", "z")
			r.commit("other work")
			r.press(8, func() {
				r.write("x", old)
				r.git("rm", "-q", "new")
			})
			r.write("x", work+"five\n") // it is there again, and was gone all the same
			r.write("new", "new\n")
			r.commit("again")
		}, true, 1},
		"the brief asks for more": {func(r repo, _ string) { r.write(page, briefText("a/01", "version: 2\n")); r.commit("more") }, false, 1},
	} {
		r := newRepo(t)
		r.git("remote", "add", "origin", "https://github.com/o/n.git")
		r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
		r.write(page, briefText("a/01", ""))
		r.write("x", old)
		r.commit("start")
		r.write("x", work)
		r.write("new", "new\n")
		r.write("changelog/x.md", "x\n")
		r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | in-progress | | |")
		h := r.commit("work (#5)\n\nBrief: a/01")
		c.after(r, h)
		tr := r.load(Options{})
		got, err := tr.SinceLanding(tr.ByID["a/01"], tr.Git.ByHash[h])
		if err != nil || (got.Undone != "") != c.gone || got.Revision != c.rev {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if by := tr.Git.ByHash[got.Undone]; by != nil && (len(by.Parents) > 1) != (name == "by a merge itself") {
			t.Errorf("%s: it was %s", name, by.Subject)
		}
	}
	for _, back := range []bool{true, false} { // the merge wrote the work itself
		r := newRepo(t)
		r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
		r.write(page, briefText("a/01", ""))
		r.commit("start")
		r.git("checkout", "-q", "-b", "side")
		r.commit("nothing yet")
		h := r.press(5, func() { r.write("x", work) })
		if back {
			r.git("rm", "-q", "x")
			r.commit("tidy")
		}
		tr := r.load(Options{})
		if got, err := tr.SinceLanding(tr.ByID["a/01"], tr.Git.ByHash[h]); err != nil || (got.Undone != "") != back {
			t.Errorf("a merge wrote it, taken back %t: %+v %v", back, got, err)
		}
	}
	for left, gone := range map[string]bool{"guide.md": true, "y": false} { // a file that a revert leaves: a page is not the work
		r := newRepo(t)
		r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
		r.write(page, briefText("a/01", ""))
		r.commit("start")
		r.write("x", work)
		r.write(left, "text\n")
		h := r.commit("work")
		r.git("rm", "-q", "x")
		r.commit("back\n\nThis reverts commit " + h + ".")
		tr := r.load(Options{})
		if got, err := tr.SinceLanding(tr.ByID["a/01"], tr.Git.ByHash[h]); err != nil || (got.Undone != "") != gone {
			t.Errorf("%s is left: %+v %v", left, got, err)
		}
	}
	r := newRepo(t) // the page came after the work, and nothing but pages of the board landed
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
	r.commit("start")
	r.write("docs/streams/a/notes.md", "note\n")
	h := r.commit("work")
	r.write(page, briefText("a/01", "version: 3\n"))
	r.commit("the page")
	tr := r.load(Options{})
	if got, err := tr.SinceLanding(tr.ByID["a/01"], tr.Git.ByHash[h]); err != nil || got != (Since{}) {
		t.Errorf("a page that came later: %+v %v", got, err)
	}
	r.git("rm", "-q", "docs/streams/a/notes.md")
	r.commit("away")
	tr = r.load(Options{})
	if got, err := tr.SinceLanding(tr.ByID["a/01"], tr.Git.ByHash[h]); err != nil || got.Undone == "" {
		t.Errorf("the only file of it went: %+v %v", got, err)
	}
	if _, err := tr.SinceLanding(tr.ByID["a/01"], tr.Git.Commits[len(tr.Git.Commits)-1]); err == nil {
		t.Error("nothing is known from before the first commit")
	}
	if _, err := (&Tree{}).SinceLanding(nil, nil); err == nil {
		t.Error("a tree that was not read tells nothing")
	}
}
