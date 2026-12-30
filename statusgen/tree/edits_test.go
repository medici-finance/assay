package tree

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestCheckEdits(t *testing.T) {
	r := newRepo(t)
	page := "docs/streams/a/brief-01-x.md"
	put := func(path, msg string, checks ...string) {
		extra := ""
		if len(checks) > 0 {
			extra = "checks:\n  - " + strings.Join(checks, "\n  - ") + "\n"
		}
		r.write(path, briefText("a/01", extra))
		r.commit(msg)
	}
	check := func(id, run string) string {
		return "{id: c" + id + ", class: ci, run: \"" + run + "\", expect: [{kind: exit, value: \"0\"}]}"
	}
	r.write("docs/streams/a/README.md", "---\nformat: records-v1\n---\n# a\n")
	put(page, "a table once")
	put(page, "kept as a record", check("1", "test it"), check("2", "look"))
	r.write("other", "x")
	r.commit("something else")
	r.git("checkout", "-q", "-b", "side")
	put(page, "weaker", check("1", "true"), check("2", "look"))
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "-m", "merge it", "side")
	moved := "docs/streams/a/brief-01-y.md"
	r.git("mv", page, moved)
	put(moved, "another name, and one gone", check("1", "true"))
	put(moved, "all gone")
	put(moved, "and back", check("1", "true"))

	tr := r.load(Options{})
	got, err := tr.CheckEdits(context.Background(), tr.ByID["a/01"])
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, e := range got {
		was, now := "-", "-"
		if e.Was != nil {
			was = e.Was.Run
		}
		if e.Now != nil {
			now = e.Now.Run
		}
		seen = append(seen, was+" > "+now)
	}
	if want := []string{"test it > true", "look > -", "true > -", "- > true"}; !slices.Equal(seen, want) {
		t.Errorf("%q, want %q", seen, want)
	}

	put(moved, "unreadable", "{id: c1, class: [")
	put(moved, "weaker still", check("1", "echo"))
	tr = r.load(Options{})
	if got, err := tr.CheckEdits(context.Background(), tr.ByID["a/01"]); err == nil {
		t.Errorf("a page that does not read hides an edit: %v", got)
	}
}
