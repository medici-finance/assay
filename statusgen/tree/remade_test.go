package tree

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const twentyLines = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16\n17\n18\n19\n20\n"

// A merge wrote nothing only where git makes the same files of its two sides, whatever the repository, the
// user or the machine has set, and where all of it can be seen.
func TestRemade(t *testing.T) {
	one, both := strings.Replace(twentyLines, "1\n", "one\n", 1), strings.Replace(strings.Replace(twentyLines, "1\n", "one\n", 1), "20\n", "twenty\n", 1)
	// sides leaves main one commit ahead of where the branch work, which is checked out, parted from it.
	sides := func(r repo, main, work func()) {
		r.commit("the start")
		r.git("checkout", "-q", "-b", "work")
		work()
		r.commit("the work")
		r.git("checkout", "-q", "main")
		main()
		r.commit("on main")
		r.git("checkout", "-q", "work")
	}
	put := func(r repo, files ...string) func() {
		return func() {
			for i := 0; i < len(files); i += 2 {
				r.write(files[i], files[i+1])
			}
		}
	}
	amend := func(r repo) { r.git("add", "-A"); r.git("commit", "-q", "--amend", "--no-edit") }
	merge := func(r repo, args ...string) {
		r.git(append([]string{"merge", "-q", "--no-ff", "-m", "Merge main"}, args...)...)
	}
	usual := func(r repo) {
		r.write("a.txt", twentyLines)
		r.write("b.txt", twentyLines)
		sides(r, put(r, "a.txt", one, "new.txt", "n\n"), put(r, "a.txt", strings.Replace(twentyLines, "20\n", "twenty\n", 1), "b.txt", "b\n"))
	}
	conflict := func(r repo) {
		r.write("a.txt", twentyLines)
		sides(r, put(r, "a.txt", one), put(r, "a.txt", strings.Replace(twentyLines, "1\n", "uno\n", 1)))
	}
	for name, c := range map[string]struct {
		make func(r repo)
		want bool
	}{
		"as git makes it": {func(r repo) { usual(r); merge(r, "main") }, true},
		"the branch had nothing new": {func(r repo) {
			r.commit("the start")
			r.git("branch", "work")
			r.commit("on main")
			r.git("checkout", "-q", "work")
			merge(r, "main")
		}, true},
		"a line more in a merged file": {func(r repo) { usual(r); merge(r, "main"); r.write("a.txt", both+"more\n"); amend(r) }, false},
		"a line more in another file":  {func(r repo) { usual(r); merge(r, "main"); r.write("b.txt", "c\n"); amend(r) }, false},
		"a file more":                  {func(r repo) { usual(r); merge(r, "main"); r.write("c.txt", "c\n"); amend(r) }, false},
		"a file less":                  {func(r repo) { usual(r); merge(r, "main"); r.git("rm", "-q", "new.txt"); amend(r) }, false},
		"it may be run now": {func(r repo) {
			usual(r)
			merge(r, "main")
			r.git("update-index", "--chmod=+x", "b.txt")
			r.git("commit", "-q", "--amend", "--no-edit")
		}, false},
		"one side was dropped": {func(r repo) { usual(r); merge(r, "-s", "ours", "main") }, false},
		"a conflict that somebody settled": {func(r repo) {
			conflict(r)
			merge(r, "-s", "ours", "--no-commit", "main")
			r.write("a.txt", one)
			r.commit("Merge main")
		}, false},
		"a conflict that nobody settled": {func(r repo) {
			conflict(r)
			c := exec.Command("git", "-C", r.dir, "merge-tree", "--write-tree", "--no-messages", r.git("rev-parse", "work"), r.git("rev-parse", "main"))
			out, err := c.Output()
			tree, _, _ := strings.Cut(string(out), "\n")
			if err == nil || tree == "" {
				r.Fatalf("%v %q", err, out)
			}
			r.git("reset", "-q", "--hard", r.git("commit-tree", tree, "-p", "work", "-p", "main", "-m", "Merge main"))
		}, false},
		"a conflict that an option settled": {func(r repo) { conflict(r); merge(r, "-X", "ours", "main") }, false},
		"a conflict that an attribute settled": {func(r repo) {
			r.write(".gitattributes", "a.txt merge=union\n")
			conflict(r)
			merge(r, "main")
		}, false},
		"a conflict that a driver settled": {func(r repo) {
			r.write(".gitattributes", "a.txt merge=mine\n")
			r.git("config", "merge.mine.driver", "true")
			conflict(r)
			merge(r, "main")
		}, false},
		"what the user set for all repositories": {func(r repo) {
			home := r.TempDir()
			r.Setenv("HOME", home)
			r.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "x"))
			for f, text := range map[string]string{".gitconfig": "[merge \"mine\"]\n\tdriver = true\n[merge]\n\tdefault = mine\n[core]\n\tattributesFile = " + home + "/attributes\n", "attributes": "* merge=mine\n", "x/git/attributes": "* merge=mine\n"} {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(home, f)), 0o755); err != nil {
					r.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, f), []byte(text), 0o644); err != nil {
					r.Fatal(err)
				}
			}
			r.Setenv("GIT_CONFIG_COUNT", "2")
			r.Setenv("GIT_CONFIG_KEY_1", "merge.mine.driver")
			r.Setenv("GIT_CONFIG_VALUE_1", "true")
			r.Setenv("GIT_CONFIG_KEY_0", "merge.default")
			r.Setenv("GIT_CONFIG_VALUE_0", "mine")
			conflict(r)
			merge(r, "-s", "ours", "main") // what the driver would give
		}, false},
		"settings that change nothing of a plain merge": {func(r repo) {
			usual(r)
			merge(r, "main")
			r.git("config", "merge.default", "mine")
			r.git("config", "merge.mine.driver", "false")
			if err := os.WriteFile(filepath.Join(r.dir, ".git", "info", "attributes"), []byte("* merge=mine\n"), 0o644); err != nil {
				r.Fatal(err)
			}
		}, true},
		"a change that followed a file to its new name": {func(r repo) {
			r.write("a.txt", twentyLines)
			sides(r, put(r, "a.txt", one), func() { r.git("mv", "a.txt", "moved.txt") })
			merge(r, "main")
		}, false},
		"a new file that followed a folder": {func(r repo) {
			r.write("d/a.txt", twentyLines)
			r.write("d/b.txt", "b"+twentyLines)
			sides(r, put(r, "d/new.txt", "n\n"), func() { r.git("mv", "d", "e") })
			r.git("-c", "merge.directoryRenames=true", "merge", "-q", "--no-ff", "-m", "Merge main", "main")
		}, false},
		"a file that only moved": {func(r repo) {
			r.write("a.txt", twentyLines)
			sides(r, put(r, "b.txt", "b\n"), func() { r.git("mv", "a.txt", "moved.txt") })
			merge(r, "main")
		}, true},
		"names that git has to quote": {func(r repo) {
			sides(r, put(r, "a\tb\nc\"ü.txt", "1\n"), put(r, "ü d.txt", "1\n"))
			merge(r, "main")
		}, true},
		"both made the same change": {func(r repo) {
			r.write("a.txt", twentyLines)
			sides(r, put(r, "a.txt", one, "n.txt", "n\n"), put(r, "a.txt", one, "n.txt", "n\n"))
			merge(r, "main")
		}, true},
		"both took the same file away": {func(r repo) {
			r.write("a.txt", twentyLines)
			gone := func() { r.git("rm", "-q", "a.txt") }
			sides(r, gone, gone)
			merge(r, "main")
		}, true},
		"three sides": {func(r repo) {
			usual(r)
			r.git("branch", "third", "main~1")
			r.git("checkout", "-q", "third")
			r.write("third.txt", "3\n")
			r.commit("a third")
			r.git("checkout", "-q", "work")
			merge(r, "main", "third")
		}, false},
		"three sides, and the third brought nothing": {func(r repo) {
			usual(r)
			third := r.git("commit-tree", "main~1^{tree}", "-p", "main~1", "-m", "nothing")
			merge(r, "main")
			r.git("reset", "-q", "--hard", r.git("commit-tree", "HEAD^{tree}", "-p", "HEAD^1", "-p", "HEAD^2", "-p", third, "-m", "Merge three"))
		}, false},
		"one side": {func(r repo) { usual(r) }, false},
		"the sides met before": {func(r repo) {
			usual(r)
			r.git("tag", "w1")
			r.git("checkout", "-q", "main")
			r.git("tag", "m1")
			merge(r, "w1")
			r.git("checkout", "-q", "work")
			merge(r, "m1")
			merge(r, "main")
		}, false},
		"they have nothing in common": {func(r repo) {
			r.write("a.txt", "a\n")
			r.commit("the start")
			r.git("checkout", "-q", "--orphan", "work")
			r.git("rm", "-q", "-f", "a.txt")
			r.write("b.txt", "b\n")
			r.commit("another start")
			merge(r, "--allow-unrelated-histories", "main")
		}, false},
		"one side moved a module on": {func(r repo) {
			at := func(c string) func() {
				return func() { r.git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat(c, 40)+",module") }
			}
			commit := func(m string) { r.git("commit", "-q", "--allow-empty", "-m", m) }
			at("1")()
			commit("the start")
			r.git("branch", "work")
			at("2")()
			commit("on main")
			r.git("checkout", "-q", "work")
			commit("the work")
			merge(r, "main")
		}, true},
		"both moved a module on": {func(r repo) {
			at := func(c, m string) {
				r.git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat(c, 40)+",module")
				r.git("commit", "-q", "-m", m)
			}
			at("1", "the start")
			r.git("branch", "work")
			at("2", "on main")
			r.git("checkout", "-q", "work")
			at("3", "the work")
			merge(r, "-s", "ours", "main")
		}, false},
		"a text is missing": {func(r repo) {
			usual(r)
			merge(r, "main")
			blob := r.git("rev-parse", "main:a.txt")
			if err := os.Remove(filepath.Join(r.dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
				r.Fatal(err)
			}
		}, false},
		"another commit is shown in its place": {func(r repo) {
			usual(r)
			merge(r, "main")
			good := r.git("rev-parse", "HEAD")
			r.write("c.txt", "c\n")
			amend(r)
			r.git("replace", "HEAD", good)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			c.make(r)
			head := r.git("rev-parse", "HEAD")
			t.Setenv("TMPDIR", t.TempDir())
			tr := &Tree{Root: r.dir, Git: newGit()}
			before := r.git("count-objects", "-v")
			tr.remade = tr.remake(t.Context())
			parents, _, err := tr.remade(head)
			if got := err == nil; got != c.want {
				t.Fatalf("wrote nothing: %t, want %t (%v)", got, c.want, err)
			}
			known := &Tree{Root: r.dir, Git: readHistory(t.Context(), r.dir, head)} // where the history was read, most of it is seen without git
			if sides, _, err := known.remake(t.Context())(head); (err == nil) != c.want || !slices.Equal(sides, parents) {
				t.Errorf("with its history: %v %v, want %v %t", sides, err, parents, c.want)
			}
			if c.want && !slices.Equal(parents, strings.Fields(r.git("log", "-1", "--format=%P", "HEAD"))) || !c.want && parents != nil {
				t.Errorf("its sides are %v", parents)
			}
			if after := r.git("count-objects", "-v"); after != before {
				t.Errorf("the repository was written to:\n%s\n%s", before, after)
			}
			if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "statusgen-merge-*")); len(left) > 0 {
				t.Errorf("it left %v", left)
			}
		})
	}
}

// A clone that lacks a part of the history or of the texts cannot tell, and does not go to fetch it.
func TestRemadeInACloneThatLacksSomething(t *testing.T) {
	r := newRepo(t)
	r.commit("before the start")
	r.write("a.txt", twentyLines)
	r.commit("the start")
	r.git("checkout", "-q", "-b", "work")
	r.write("b.txt", "b\n")
	r.commit("the work")
	r.git("checkout", "-q", "main")
	r.write("a.txt", "1\n"+twentyLines)
	r.commit("on main")
	r.git("checkout", "-q", "work")
	r.write("a.txt", twentyLines+"21\n")
	r.commit("more work")
	r.git("merge", "-q", "--no-ff", "-m", "Merge main", "main")
	head := r.git("rev-parse", "HEAD")
	r.git("config", "uploadpack.allowFilter", "true")
	for name, c := range map[string]struct {
		args []string
		want bool
	}{
		"all of it":                        {nil, true},
		"a short one":                      {[]string{"--depth=2"}, false},
		"one that holds where they parted": {[]string{"--depth=4"}, false},
		"without texts":                    {[]string{"--filter=blob:none", "--no-checkout"}, false},
		"without trees":                    {[]string{"--filter=tree:0", "--no-checkout"}, false},
	} {
		to := repo{t, filepath.Join(t.TempDir(), "clone")}
		r.git(append(append([]string{"clone", "-q", "-b", "work"}, c.args...), "file://"+r.dir, to.dir)...)
		tr := &Tree{Root: to.dir, Git: newGit()}
		tr.Git.Shallow = isShallow(to.dir)
		before := to.git("count-objects", "-v")
		tr.remade = tr.remake(t.Context())
		if _, _, err := tr.remade(head); (err == nil) != c.want {
			t.Errorf("%s: %v", name, err)
		}
		if name == "one that holds where they parted" && to.git("merge-base", "HEAD^1", "HEAD^2") == "" {
			t.Error("it does not hold it")
		}
		if after := to.git("count-objects", "-v"); after != before {
			t.Errorf("%s: it fetched something", name)
		}
	}
	lacks, err := (&Tree{Root: r.dir}).Lacks(t.Context(), []string{head, strings.Repeat("a", 40), "no commit"})
	if err != nil || !slices.Equal(lacks, []string{strings.Repeat("a", 40)}) {
		t.Errorf("%v %v", lacks, err)
	}
}

// The files of a merge are looked at one by one too: a git that takes a file for moved would otherwise
// decide, and not every version of it does.
func TestAMergeIsPutTogetherByPath(t *testing.T) {
	const f, x, link, module = "100644", "100755", "120000", "160000"
	was := func(mode, to, blob string) filed { return filed{mode, to, blob} }
	type m = map[string]filed
	for name, c := range map[string]struct {
		one, other, merge m
		want              bool
	}{
		"nothing changed":            {m{}, m{}, m{}, true},
		"each its own":               {m{"a": was(f, f, "1")}, m{"b": was(f, f, "2")}, m{"a": was(f, f, "1"), "b": was(f, f, "2")}, true},
		"one is left out":            {m{"a": was(f, f, "1")}, m{"b": was(f, f, "2")}, m{"a": was(f, f, "1")}, false},
		"the other is left out":      {m{"a": was(f, f, "1")}, m{"b": was(f, f, "2")}, m{"b": was(f, f, "2")}, false},
		"one reads otherwise":        {m{"a": was(f, f, "1")}, m{}, m{"a": was(f, f, "9")}, false},
		"the other reads otherwise":  {m{}, m{"a": was(f, f, "1")}, m{"a": was(f, f, "9")}, false},
		"one may be run":             {m{"a": was(f, f, "1")}, m{}, m{"a": was(f, x, "1")}, false},
		"nobody has it":              {m{}, m{}, m{"a": was(f, f, "1")}, false},
		"the same twice":             {m{"a": was(f, f, "1")}, m{"a": was(f, f, "1")}, m{"a": was(f, f, "1")}, true},
		"the same twice, left out":   {m{"a": was(f, f, "1")}, m{"a": was(f, f, "1")}, m{}, false},
		"the same twice, and more":   {m{"a": was(f, f, "1")}, m{"a": was(f, f, "1")}, m{"a": was(f, f, "3")}, false},
		"put together":               {m{"a": was(f, f, "1")}, m{"a": was(f, f, "2")}, m{"a": was(f, f, "3")}, true},
		"it comes back to the start": {m{"a": was(f, f, "1")}, m{"a": was(f, f, "2")}, m{}, true},
		"it was not there before":    {m{"a": was("000000", f, "1")}, m{"a": was("000000", f, "2")}, m{"a": was("000000", f, "3")}, false},
		"one took it away":           {m{"a": was(f, "000000", "0")}, m{"a": was(f, f, "2")}, m{"a": was(f, "000000", "0")}, false},
		"the other took it away":     {m{"a": was(f, f, "2")}, m{"a": was(f, "000000", "0")}, m{"a": was(f, f, "2")}, false},
		"a link":                     {m{"a": was(link, link, "1")}, m{"a": was(link, link, "2")}, m{"a": was(link, link, "2")}, false},
		"a module":                   {m{"a": was(module, module, "1")}, m{"a": was(module, module, "2")}, m{"a": was(module, module, "2")}, false},
		"one made it a link":         {m{"a": was(f, link, "1")}, m{"a": was(f, f, "2")}, m{"a": was(f, f, "2")}, false},
		"the other made it a link":   {m{"a": was(f, f, "1")}, m{"a": was(f, link, "2")}, m{"a": was(f, f, "1")}, false},
		"it became a link":           {m{"a": was(f, f, "1")}, m{"a": was(f, f, "2")}, m{"a": was(f, link, "2")}, false},
	} {
		if got := byPath(c.one, c.other, c.merge); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
	for _, told := range []string{"", "b\n", "a\n", "a\nb\nb\n", "b\na\n", ":x\ty\na\nb\n", "a\n:100644 100644 1 2\ty\nb\n", "a\n:100644 100644 1 2 M\nb\n"} {
		if got, err := changesOf(told, "a", "b"); err == nil {
			t.Errorf("%q reads as %v", told, got)
		}
	}
}

// What git reads of a commit is what counts: the tree in its first line and the parents right after it.
func TestTheHeaderOfACommit(t *testing.T) {
	a, b, c, d := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
	const who = "author w <w> 1 +0000\n"
	const by = "committer w <w> 1 +0000\n"
	for name, x := range map[string]struct {
		raw     string
		tree    string
		parents []string
		ok      bool
	}{
		"as git writes it":                {"tree " + a + "\nparent " + b + "\nparent " + c + "\n" + who + by + "\nm\n", a, []string{b, c}, true},
		"with more lines":                 {"tree " + a + "\nparent " + b + "\n" + who + by + "encoding x\nmergetag object " + c + "\n tree " + d + "\n parent " + d + "\ngpgsig x\n tree " + d + "\n\nm\n", a, []string{b}, true},
		"the message says it too":         {"tree " + a + "\nparent " + b + "\n" + who + by + "\ntree " + c + "\nparent " + d + "\n", a, []string{b}, true},
		"without a message":               {"tree " + a + "\n" + who + by, a, nil, true},
		"header with a second tree line":  {"tree " + a + "\nparent " + b + "\nparent " + c + "\n" + who + by + "tree " + d + "\n\nm\n", a, []string{b, c}, false},
		"right after the first":           {"tree " + a + "\ntree " + d + "\nparent " + b + "\n" + who + by + "\nm\n", a, nil, false},
		"header with a later parent line": {"tree " + a + "\nparent " + b + "\n" + who + by + "parent " + c + "\n\nm\n", a, []string{b}, false},
		"a parent after the author":       {"tree " + a + "\nparent " + b + "\n" + who + "parent " + c + "\n" + by + "\nm\n", a, []string{b}, false},
		"a second author":                 {"tree " + a + "\n" + who + by + who + "\nm\n", a, nil, false},
		"a second committer":              {"tree " + a + "\n" + who + by + by + "\nm\n", a, nil, false},
		"the committer first":             {"tree " + a + "\n" + by + who + "\nm\n", a, nil, false},
		"no committer":                    {"tree " + a + "\n" + who + "\nm\n", a, nil, false},
		"the tree comes later":            {"parent " + b + "\ntree " + a + "\n" + who + by + "\nm\n", "", nil, false},
		"a byte that ends a text in git":  {"tree " + a + "\n" + who + by + "x \x00\n\nm\n", a, nil, false},
		"nothing":                         {"", "", nil, false},
		"an id in capitals":               {"tree " + strings.ToUpper(a) + "\nparent " + b + "\n" + who + by + "\nm\n", a, []string{b}, false},
		"a parent in capitals":            {"tree " + a + "\nparent " + b + "\nparent " + strings.ToUpper(c) + "\n" + who + by + "\nm\n", a, []string{b, c}, false},
	} {
		tree, parents, err := header(x.raw)
		if tree != x.tree || !slices.Equal(parents, x.parents) || (err == nil) != x.ok {
			t.Errorf("%s: %q %q %v", name, tree, parents, err)
		}
	}
}

// commitOf writes a commit with this header as it is.
func (r repo) commitOf(header string) string {
	r.Helper()
	f := filepath.Join(r.TempDir(), "commit")
	if err := os.WriteFile(f, []byte(header+"\nMerge main\n"), 0o644); err != nil {
		r.Fatal(err)
	}
	return r.git("hash-object", "-t", "commit", "-w", "--literally", f)
}

func TestACommitWithAnotherHeader(t *testing.T) {
	r := newRepo(t)
	r.write("a.txt", "a\n")
	start := r.commit("the start")
	r.git("checkout", "-q", "-b", "work")
	r.write("b.txt", "b\n")
	r.commit("the work")
	r.git("checkout", "-q", "main")
	r.write("c.txt", "c\n")
	r.commit("on main")
	r.git("checkout", "-q", "work")
	r.git("merge", "-q", "--no-ff", "-m", "Merge main", "main")
	good, one, other := r.git("rev-parse", "HEAD^{tree}"), r.git("rev-parse", "HEAD^1"), r.git("rev-parse", "HEAD^2")
	r.write("own.txt", "own\n")
	r.git("add", "-A")
	more := r.git("write-tree")
	const who = "author w <7+w@users.noreply." + "github.com> 1893456000 +0000\ncommitter w <7+w@users.noreply." + "github.com> 1893456000 +0000\n"
	parents := "parent " + one + "\nparent " + other + "\n"
	for name, c := range map[string]struct {
		header string
		own    []string
		want   bool
	}{
		"as git writes it":                {"tree " + good + "\n" + parents + who, nil, true},
		"with a file of its own":          {"tree " + more + "\n" + parents + who, []string{"own.txt"}, false},
		"header with a second tree line":  {"tree " + more + "\n" + parents + who + "tree " + good + "\n", []string{"own.txt"}, false},
		"the other way round":             {"tree " + good + "\n" + parents + who + "tree " + more + "\n", []string{}, false},
		"header with a later parent line": {"tree " + good + "\n" + "parent " + one + "\n" + who + "parent " + other + "\n", []string{"c.txt"}, false},
		"ids in capitals":                 {"tree " + strings.ToUpper(more) + "\nparent " + strings.ToUpper(one) + "\nparent " + other + "\n" + who, []string{"own.txt"}, false},
		"and nothing of its own":          {"tree " + strings.ToUpper(good) + "\n" + parents + who, []string{}, false},
		"a tree that is not there":        {"tree " + strings.Repeat("0a", 20) + "\n" + parents + who, nil, false},
		"a side that is not there":        {"tree " + good + "\n" + parents + "parent " + strings.Repeat("0a", 20) + "\n" + who, nil, false},
	} {
		h := r.commitOf(c.header)
		if told := r.git("log", "--no-walk", "--format=%T", h); told != strings.ToLower(c.header[5:45]) {
			t.Fatalf("%s: git reads the tree %s", name, told)
		}
		one := (&Tree{Root: r.dir, Git: newGit()}).remake(t.Context())
		sides, own, err := one(h)
		if (err == nil) != c.want || (sides != nil) != c.want || !slices.Equal(own, c.own) || (own == nil) != (c.own == nil) {
			t.Errorf("%s: %q %q %v", name, sides, own, err)
		}
	}

	// Only a full id names a commit for good.
	plain := r.git("rev-parse", "HEAD")
	for _, name := range []string{"HEAD", plain[:12], "--batch"} {
		one := (&Tree{Root: r.dir, Git: newGit()}).remake(t.Context())
		if _, own, err := one(name); err == nil || own != nil {
			t.Errorf("%s: %q %v", name, own, err)
		}
	}

	// The walk back to where a change began goes the way that git goes.
	between := r.git("commit-tree", good, "-p", r.git("commit-tree", good, "-p", start, "-m", "one"), "-m", "two")
	odd := r.commitOf("tree " + good + "\nparent " + strings.ToUpper(between) + "\n" + who + "parent " + r.git("rev-parse", "HEAD") + "\n")
	r.git("reset", "-q", "--hard", "HEAD")
	r.write("docs/streams/README.md", "x\n")
	r.commit("the change")
	r.git("update-ref", "refs/remotes/origin/main", odd)
	tr := r.load(Options{Base: "origin/main"})
	if tr.Base == nil || tr.Base.Rev != start {
		t.Errorf("the change began at %+v, want %s", tr.Base, start)
	}
}

// try is git where it may stop at a conflict; then what lies in the folder is taken.
func (r repo) try(args ...string) {
	r.Helper()
	c := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=w", "-c", "user.email=a@b"}, args...)...)
	if out, err := c.CombinedOutput(); err == nil || !strings.Contains(string(out), "CONFLICT") {
		r.Fatalf("no conflict: %v\n%s", err, out)
	}
	r.git("add", "-A")
}

// The files of a merge that wrote something are those in which it differs from what git makes of its sides.
func TestWorksOfAMerge(t *testing.T) {
	put := func(r repo, name, text string) { r.write("part/"+name, text) }
	start := func(r repo) {
		put(r, "a.txt", twentyLines)
		r.write("beside.txt", "1\n")
		r.commit("the start")
		r.git("checkout", "-q", "-b", "work")
		put(r, "a.txt", strings.Replace(twentyLines, "1\n", "uno\n", 1))
		put(r, "mine.txt", "m\n")
		r.commit("the work")
		r.git("checkout", "-q", "main")
		put(r, "a.txt", strings.Replace(twentyLines, "1\n", "one\n", 1))
		put(r, "theirs.txt", "t\n")
		r.commit("on main")
		r.git("checkout", "-q", "work")
	}
	calm := func(r repo) { // the same without a conflict
		start(r)
		r.git("checkout", "-q", "main")
		put(r, "a.txt", twentyLines)
		r.commit("take it back")
		r.git("checkout", "-q", "work")
	}
	for name, c := range map[string]struct {
		make func(r repo)
		own  []string // nil: it wrote nothing
		code bool
	}{
		"as git makes it": {func(r repo) { calm(r); r.git("merge", "-q", "--no-ff", "-m", "Merge main", "main") }, nil, false},
		"a conflict that somebody settled": {func(r repo) {
			start(r)
			r.git("merge", "-q", "--no-ff", "--no-commit", "-X", "ours", "main")
			put(r, "a.txt", strings.Replace(twentyLines, "1\n", "uno, one\n", 1))
			r.commit("Merge main")
		}, []string{"a.txt"}, true},
		"files of its own, one beside the folder": {func(r repo) {
			calm(r)
			r.git("merge", "-q", "--no-ff", "--no-commit", "main")
			put(r, "own \"ü.txt", "o\n")
			put(r, "docs/page.md", "p\n")
			r.write("beside.txt", "2\n")
			r.git("rm", "-q", "-f", "part/theirs.txt")
			r.commit("Merge main")
		}, []string{"docs/page.md", "own \"ü.txt", "theirs.txt"}, true},
		"only a page": {func(r repo) {
			calm(r)
			r.git("merge", "-q", "--no-ff", "--no-commit", "main")
			put(r, "docs/page.md", "p\n")
			r.commit("Merge main")
		}, []string{"docs/page.md"}, false},
		"a page that one side took away was kept": {func(r repo) {
			calm(r)
			r.git("checkout", "-q", "main")
			r.git("rm", "-q", "part/a.txt")
			r.commit("take it away")
			r.git("checkout", "-q", "work")
			r.try("merge", "-q", "--no-ff", "--no-commit", "main")
			r.commit("Merge main")
		}, []string{"a.txt"}, true},
		"of two pictures one was kept": {func(r repo) {
			calm(r)
			put(r, "docs/p \"ü.png", "\x00ours")
			r.commit("a picture")
			r.git("checkout", "-q", "main")
			put(r, "docs/p \"ü.png", "\x00theirs")
			r.write("pic.png", "\x00beside, theirs")
			r.commit("another one")
			r.git("checkout", "-q", "work")
			r.write("pic.png", "\x00beside, ours")
			r.commit("beside the folder")
			r.try("merge", "-q", "--no-ff", "--no-commit", "main")
			r.commit("Merge main")
		}, []string{"docs/p \"ü.png"}, false},
		"git took a file for moved": {func(r repo) {
			calm(r)
			r.git("checkout", "-q", "main")
			r.git("mv", "part/a.txt", "part/moved.txt")
			r.commit("move it")
			r.git("checkout", "-q", "work")
			r.git("merge", "-q", "--no-ff", "-m", "Merge main", "main")
		}, []string{"a.txt", "moved.txt"}, true},
		"what main brought was dropped": {func(r repo) { calm(r); r.git("merge", "-q", "-s", "ours", "-m", "Merge main", "main") }, []string{"theirs.txt"}, true},
		"three sides": {func(r repo) {
			calm(r)
			third := r.git("commit-tree", "main^{tree}", "-p", "main", "-m", "nothing")
			r.git("merge", "-q", "--no-ff", "-m", "Merge main", "main")
			r.git("reset", "-q", "--hard", r.git("commit-tree", "HEAD^{tree}", "-p", "HEAD^1", "-p", "HEAD^2", "-p", third, "-m", "Merge three"))
		}, []string{"a.txt", "mine.txt", "theirs.txt"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			c.make(r)
			g := readHistory(t.Context(), r.dir, "HEAD")
			tr := &Tree{Root: filepath.Join(r.dir, "part"), Git: g}
			tr.remade = tr.remake(t.Context())
			head := g.ByHash[g.Head]
			plain := g.ByHash[head.Parents[0]]
			got := tr.Works([]*Commit{head, plain})
			if c.own == nil {
				if len(got) != 1 || got[0].Commit != plain {
					t.Errorf("%+v", got)
				}
				return
			}
			// An older git looks for renames although it is told not to. Then the merge is one by a guess, and
			// every file in which it differs from a side is its own.
			guessed := name == "git took a file for moved" && slices.Equal(got[0].files, []string{"a.txt", "mine.txt", "moved.txt", "theirs.txt"})
			if len(got) != 2 || got[1].Commit != plain || got[0].Commit != head || got[0].unread || !guessed && !slices.Equal(got[0].files, c.own) || got[0].Code() != c.code {
				t.Fatalf("%+v", got[0])
			}
			if head.Files != nil || head.Code {
				t.Error("the history was changed")
			}
			for _, f := range c.own {
				if !got[0].Touches(func(p string) bool { return p == f }) {
					t.Errorf("it does not touch %s", f)
				}
			}
			// Where the history is cut off nobody can say which files are its own, and it touches every path.
			g.Shallow = true
			dark := &Tree{Root: tr.Root, Git: g}
			dark.remade = dark.remake(t.Context())
			if got := dark.Works([]*Commit{head}); len(got) != 1 || !got[0].unread || !got[0].Code() || !got[0].IsWork() || !got[0].Touches(func(p string) bool { return p == "any" }) {
				t.Errorf("%+v", got)
			}
		})
	}
}
