package board

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const goodStream = `---
stream: alpha
status: active
priority: P1
track: platform
owner: desk
serves: assay
---

# Alpha

| # | Brief | Wave | Status | Depends | Verified | Reviewed |
|---|---|---|---|---|---|---|
| 01 | [First](brief-01-first.md) | 1 | todo | — | — | — |
`

// repo lays files down as a committed repository.
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		at := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "x"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return root
}

func problemsOf(t *testing.T, root string, check func(*View) report) []string {
	t.Helper()
	v := NewView(root, &Config{}, Options{Mode: "lint"})
	v.now = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	t.Cleanup(v.git.close)
	if err := v.load(); err != nil {
		t.Fatal(err)
	}
	v.checked = v.streams
	return check(v).P
}

func TestRulesFire(t *testing.T) {
	brief := "docs/streams/alpha/brief-01-first.md"
	for _, c := range []struct {
		name  string
		files map[string]string
		check func(*View) report
		want  string
	}{
		{"a row without a brief", map[string]string{"docs/streams/alpha/brief-02-other.md": "x"}, phantomRows, `row "01" has no brief-01`},
		{"open work hidden under done/", map[string]string{"docs/streams/alpha/done/brief-01-first.md": "x"}, archivedPlaceholders, "brief under done/"},
		{"a second repository in one tree", map[string]string{brief: "x", "docs/streams/beta/README.md": strings.NewReplacer("alpha", "beta", "owner: desk", "owner: desk\nrepo: a/b").Replace(goodStream),
			"docs/streams/gamma/README.md": strings.NewReplacer("alpha", "gamma", "owner: desk", "owner: desk\nrepo: a/c").Replace(goodStream)},
			func(v *View) report { _, r := v.rootRepo(); return r }, "conflicting repo: declarations"},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.files["docs/streams/alpha/README.md"] = goodStream
			got := problemsOf(t, repo(t, c.files), c.check)
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("got %q, want one problem with %q", got, c.want)
			}
			delete(c.files, "docs/streams/alpha/done/brief-01-first.md")
		})
	}
}

func TestAGapIsNeverAPass(t *testing.T) {
	root := repo(t, map[string]string{"docs/streams/alpha/README.md": goodStream, "docs/streams/alpha/brief-01-first.md": "---\nbrief: alpha/01\nschema: brief-v4\n---\n"})
	v := NewView(root, &Config{}, Options{Mode: "lint"})
	v.Run()
	if !slices.ContainsFunc(v.Unbuilt(), func(s string) bool { return strings.Contains(s, "brief-v4") }) {
		t.Errorf("a version 4 brief left no gap: %q", v.Unbuilt())
	}
}

func TestStampsOf(t *testing.T) {
	for cell, want := range map[string][]string{
		"2026-01-02 human:Ann": {"ann"}, "human: ann": {""}, "nohuman:ann": nil, "human:a human:b": {"a", "b"},
	} {
		var got []string
		stampsOf([]Brief{{Num: "01", Verified: cell}}, func(_ *Brief, _, name string) { got = append(got, name) })
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", cell, got, want)
		}
	}
}

func TestAcceptedTables(t *testing.T) {
	a, b, c := tableState{"a", 1}, tableState{"b", 2}, tableState{"c", 3}
	for _, x := range []struct{ history, want []tableState }{
		{nil, nil}, {[]tableState{a, a}, []tableState{a}}, {[]tableState{a, b, c}, []tableState{b, c}},
		{[]tableState{a, c}, []tableState{a}}, {[]tableState{a, b, a}, []tableState{a}},
	} {
		if got := accepted(x.history); !slices.Equal(got, x.want) {
			t.Errorf("%v: got %v, want %v", x.history, got, x.want)
		}
	}
}

func TestOverOnlyForFinishedBranches(t *testing.T) {
	ours, theirs := false, true
	branch := func(prs ...branchPR) (b remoteBranch) {
		b.Name = "feat/x"
		b.Target = &struct {
			Oid string `json:"oid"`
		}{"abc"}
		b.AssociatedPullRequests.Nodes = prs
		return b
	}
	pr := func(state, head string, cross *bool) branchPR {
		return branchPR{State: state, HeadRefName: "feat/x", HeadRefOid: head, IsCrossRepository: cross}
	}
	for name, c := range map[string]struct {
		b    remoteBranch
		want bool
	}{
		"merged at its tip":      {branch(pr("MERGED", "abc", &ours)), true},
		"moved since the merge":  {branch(pr("MERGED", "old", &ours)), false},
		"one still open":         {branch(pr("MERGED", "abc", &ours), pr("OPEN", "abc", &ours)), false},
		"only a fork's":          {branch(pr("MERGED", "abc", &theirs)), false},
		"no pull request at all": {branch(), false},
	} {
		if got, _, _ := c.b.over("o/r"); got != c.want {
			t.Errorf("%s: over = %v", name, got)
		}
	}
}
