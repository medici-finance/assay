package gitcore

import (
	"bytes"
	"cmp"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// writeTree stores a tree with these entries, "<mode> <type> <text or id>" by name, as git itself would not take
// some of them into a checkout.
func writeTree(t *testing.T, f *gittest.Fixture, entries map[string]string) string {
	t.Helper()
	git := func(in string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Stdin = f.Dir, strings.NewReader(in)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(bytes.TrimSpace(out))
	}
	var in strings.Builder
	for name, e := range entries {
		p := strings.SplitN(e, " ", 3)
		if p[1] == "blob" {
			p[2] = git(p[2], "hash-object", "-w", "--stdin")
		}
		fmt.Fprintf(&in, "%s %s %s\t%s\x00", p[0], p[1], p[2], name)
	}
	return git(in.String(), "mktree", "-z", "--missing")
}

func TestChangedFiles(t *testing.T) {
	f := gittest.NewFixture(t)
	const long, commit = "one\ntwo\nthree\nfour\nfive\n", "160000 commit 0123456789012345678901234567890123456789"
	filler := strings.Repeat("filler\n", 1200) // more than the 8000 bytes that tell whether a file is binary
	file := func(text string) string { return "100644 blob " + text }
	dir := func(entries map[string]string) string { return "040000 tree " + writeTree(t, f, entries) }
	from := writeTree(t, f, map[string]string{
		"same": file("x"), "edited\t": file("a\nb\n"), "gone": file("unlike\n"), "moved": file(long), "mode": file("m\n"),
		"was a submodule": commit, "was a folder": dir(map[string]string{"x": file("y\n")}), "was a file": file("z\n"),
		"d\n": dir(map[string]string{"in": file("a\n"), "same": file("s")}), "same folder": dir(map[string]string{"x": file("x")}),
		"gone folder": dir(map[string]string{"x": file("v\n")}),
		"text now":    file("\x00t\n"), "text now, paired": file("\x00\n" + long), "binary now": file("t\n"),
		"binary still": file("\x00a"), "text, NUL far behind": file(filler + "\x00\n"),
	})
	to := writeTree(t, f, map[string]string{
		"same": file("x"), "edited\t": file("a\nc\n"), "git~1": file(long), "mode": "100755 blob m\n",
		"was a submodule": file("new\n"), "was a folder": file("y2\n"), "was a file": dir(map[string]string{"..": file("w\n")}),
		"d\n": dir(map[string]string{"in": file("b\n"), "same": file("s")}), "same folder": dir(map[string]string{"x": file("x")}),
		"empty": file(""), "binary": file("\x00"), "sub": commit, "link": "120000 blob to",
		"text now": "100755 blob t\n", "text, paired": file("new\n" + long), "binary now": file("\x00t\n"),
		"binary still": file("\x00b"), "text, NUL far behind": file(filler + "\x00\nnew\n"),
	})
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	mustGitOutput(t, f, "tag", "from", mustGitOutput(t, f, "commit-tree", from, "-m", "from"))
	mustGitOutput(t, f, "tag", "to", mustGitOutput(t, f, "commit-tree", to, "-m", "to"))
	files, err := r.ChangedFiles("from", "to", 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range files {
		got = append(got, fmt.Sprintf("%s %q %v %q", c.Status, c.Path, c.ModeChanged, c.Hunks))
	}
	want := []string{
		`A "binary" false ""`,
		`M "binary now" false ""`,
		`M "binary still" false ""`,
		`M "d\n/in" false "@@ -1 +0 @@\n-a\n+b\n"`,
		`M "edited\t" false "@@ -2 +1 @@ a\n-b\n+c\n"`,
		`A "empty" false ""`,
		`R "git~1" false ""`,
		`D "gone" false "@@ -1 +0,0 @@\n-unlike\n"`,
		`D "gone folder/x" false "@@ -1 +0,0 @@\n-v\n"`,
		`A "link" false "@@ -0,0 +1 @@\n+to\n\\ No newline at end of file\n"`,
		`M "mode" true ""`,
		`A "sub" false ""`,
		`M "text now" true "@@ -0,0 +1 @@\n+t\n"`,
		`M "text, NUL far behind" false "@@ -1201,0 +1202 @@ \x00\n+new\n"`,
		`R "text, paired" false "@@ -0,0 +1,6 @@\n+new\n+one\n+two\n+three\n+four\n+five\n"`,
		`D "was a file" false "@@ -1 +0,0 @@\n-z\n"`,
		`A "was a file/.." false "@@ -0,0 +1 @@\n+w\n"`,
		`A "was a folder" false "@@ -0,0 +1 @@\n+y2\n"`,
		`D "was a folder/x" false "@@ -1 +0,0 @@\n-y\n"`,
		`M "was a submodule" true "@@ -0,0 +1 @@\n+new\n"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Against no revision every file is an added one: that is what a root commit brings.
	all, err := r.ChangedFiles("", "HEAD", 0)
	if head, herr := r.Files("HEAD"); err != nil || herr != nil || len(all) != len(head) || len(all) == 0 {
		t.Errorf("%v, %v, %v", all, err, herr)
	}
	for _, f := range all {
		if f.Status != "A" || !strings.Contains(f.Hunks, "+seed") {
			t.Errorf("%+v", f)
		}
	}
	// A list of files names an odd one too, but still with an error.
	names, err := r.Files("to")
	if part := PartRead(names, err); err == nil || names != nil || !slices.Contains(part, "edited\t") || !slices.Contains(part, "same folder/x") || !slices.Contains(part, "was a file/..") {
		t.Errorf("%q, %v", part, err)
	}
	// The error has the whole path of such a file or folder, escaped.
	for name, entries := range map[string]map[string]string{
		`"notes/a\x01b"`: {"a": dir(map[string]string{"x": file("x")}), "notes": dir(map[string]string{"a\x01b": file("x")})},
		`"a\x01b/x"`:     {"a": file("x"), "a\x01b": dir(map[string]string{"x": file("x")})},
	} {
		if _, err := r.Files(mustGitOutput(t, f, "commit-tree", writeTree(t, f, entries), "-m", "odd")); err == nil || !strings.Contains(err.Error(), ": "+name+": ") {
			t.Errorf("%s is not in %v", name, err)
		}
	}
}

// Two entries of one name are no tree that git writes, but both count.
func TestChangedFilesTwice(t *testing.T) {
	f := gittest.NewFixture(t)
	blob := func(text string) string {
		return mustGitOutput(t, f, "rev-parse", f.CommitFile(t, text, text, text)+":"+text)
	}
	one, two := blob("one"), blob("two")
	cmd := exec.Command("git", "hash-object", "-w", "-t", "tree", "--stdin", "--literally")
	cmd.Dir = f.Dir
	var raw bytes.Buffer
	for _, id := range []string{one, two} {
		raw.WriteString("100644 x\x00")
		for i := 0; i < len(id); i += 2 {
			var b byte
			if _, err := fmt.Sscanf(id[i:i+2], "%02x", &b); err != nil {
				t.Fatal(err)
			}
			raw.WriteByte(b)
		}
	}
	cmd.Stdin = &raw
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	mustGitOutput(t, f, "tag", "to", mustGitOutput(t, f, "commit-tree", strings.TrimSpace(string(out)), "-m", "to"))
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.ChangedFiles("HEAD", "to", 0)
	if text := fmt.Sprint(files); err != nil || !strings.Contains(text, "+one") && !strings.Contains(text, "R x") || strings.Count(text, " x}") != 2 {
		t.Errorf("%s, %v", text, err)
	}
}

// An added file is in every list of the changes.
func TestAddedFileIsListed(t *testing.T) {
	f := gittest.NewFixture(t)
	r, err := Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	commit := func(name string, entries map[string]string) {
		mustGitOutput(t, f, "tag", name, mustGitOutput(t, f, "commit-tree", writeTree(t, f, entries), "-m", name))
	}
	const blob = "100644 blob one\ntwo\n"
	commit("both", map[string]string{"a": blob, "b": blob})
	commit("mode", map[string]string{"new": "100755 blob one\ntwo\n"})
	commit("folder", map[string]string{"f": "040000 tree " + writeTree(t, f, map[string]string{"new": blob})})
	for to, path := range map[string]string{"mode": "new", "folder": "f/new"} {
		names, err1 := r.DiffNames("both", to)
		status, err2 := r.DiffNameStatus("both", to)
		diff, err3 := r.Diff("both", to, 0)
		files, err4 := r.ChangedFiles("both", to, 0)
		if err := cmp.Or(err1, err2, err3, err4); err != nil {
			t.Fatal(err)
		}
		count := 0
		for i, c := range files {
			if c.ChangeStatus != status[i] {
				t.Errorf("%s: %v and %v", to, files, status)
			}
			if c.Path == path {
				count++
			}
		}
		if count != 1 || len(files) != len(status) || !slices.Contains(names, path) || !strings.Contains(diff, "b/"+path) {
			t.Errorf("%s: names %q, status %v, files %v, diff\n%s", to, names, status, files, diff)
		}
	}
}

func TestShownPath(t *testing.T) {
	for path, want := range map[string]string{"a b/ü.md": "a b/ü.md", "a\tb": `"a\tb"`, "a\xff": `"a\xff"`, "a\u202eb": `"a\u202eb"`, "": ""} {
		if got := ShownPath(path); got != want {
			t.Errorf("%q: %s", path, got)
		}
	}
}
