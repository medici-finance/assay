package tree

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
)

func TestProposed(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | [T](./brief-01-x.md) | 1 | M | todo | — | — |", "| 02 | [T](./brief-02-x.md) | 1 | M | todo | — | — |")
	r.write("docs/streams/a/brief-01-x.md", briefText("a/01", ""))
	r.write("docs/streams/a/brief-02-x.md", briefText("a/02", ""))
	r.commit("start")
	files := Files{
		"docs/streams/a/brief-01-x.md": nil,
		"docs/streams/a/brief-03-x.md": []byte(briefText("a/03", "checks:\n  - {id: \"1\", class: ci, run: \"true\", expect: [{kind: exit, op: \"==\", value: \"0\"}]}\n")),
	}
	tr := r.load(Options{Files: files})
	if b := tr.ByID["a/01"]; b != nil && b.Path != "" {
		t.Errorf("a removed file is still there: %s", b.Path)
	}
	if b := tr.ByID["a/02"]; b == nil || b.Path == "" {
		t.Error("a file nobody touched is gone")
	}
	if b := tr.ByID["a/03"]; b == nil || len(b.Checks) != 1 || b.Checks[0].Run != "true" {
		t.Errorf("the proposed brief: %+v", b)
	}
	if _, err := tr.Read("docs/streams/a/brief-01-x.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("reading a removed file: %v", err)
	}
	if raw, err := tr.Read("docs/streams/a/brief-03-x.md"); err != nil || len(raw) == 0 {
		t.Errorf("reading a proposed file: %v", err)
	}
	if again := r.load(Options{}); again.ByID["a/03"] != nil {
		t.Error("loading a proposal wrote it")
	}
	if _, err := Load(context.Background(), Options{Root: r.dir, Env: []string{}, Rev: "HEAD", Files: files}); err == nil {
		t.Error("a proposal over a commit must be refused")
	}
}

func TestChecksThatDoNotDecode(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | [T](./brief-01-x.md) | 1 | M | todo | — | — |")
	r.write("docs/streams/a/brief-01-x.md", briefText("a/01", "checks: nonsense\n"))
	tr := r.load(Options{})
	if !slices.ContainsFunc(tr.Gaps, func(g Gap) bool { return g.Blocks && g.Path == "docs/streams/a/brief-01-x.md" }) {
		t.Errorf("unreadable checks must block: %+v", tr.Gaps)
	}
}

func TestMerge(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.write("f", "1\n")
	base := r.commit("one")
	r.git("checkout", "-q", "-b", "topic")
	r.write("g", "topic\n")
	head := r.commit("topic")
	r.git("checkout", "-q", "main")
	r.write("h", "main\n")
	r.commit("two")
	ctx := context.Background()
	m, err := Merge(ctx, r.dir, "main", "topic")
	if err != nil || len(m.Conflicts) != 0 || m.Behind != 1 || m.Head != head || m.Base == base {
		t.Fatalf("%+v %v", m, err)
	}
	both := r.load(Options{Rev: m.Commit})
	for _, f := range []string{"f", "g", "h"} {
		if _, err := both.Read(f); err != nil {
			t.Errorf("%s is missing from the merge: %v", f, err)
		}
	}
	if m, err := Merge(ctx, r.dir, "topic", "topic"); err != nil || m.Base != head || m.Head != head || m.Behind != 0 {
		t.Errorf("a branch with itself: %+v %v", m, err)
	}
	r.write("g", "main\n")
	r.commit("three")
	if m, err := Merge(ctx, r.dir, "main", "topic"); err != nil || !slices.Equal(m.Conflicts, []string{"g"}) {
		t.Errorf("a conflict: %+v %v", m, err)
	}
	for _, bad := range []string{"origin/main", "", "--all"} {
		if _, err := Merge(ctx, r.dir, bad, "topic"); err == nil {
			t.Errorf("base %q must not resolve", bad)
		}
	}
	if r.git("status", "--porcelain") != "" || r.git("rev-parse", "main") == m.Commit {
		t.Error("the trial merge moved something")
	}
}
