package tree

import (
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Where two commits parted is what git says of them, and nothing where it says several or none.
func TestParting(t *testing.T) {
	r := newRepo(t)
	empty := r.git("write-tree")
	var all []string
	seed := uint32(7)
	next := func(n int) int { seed = seed*1664525 + 1013904223; return int(seed>>8) % n }
	for i := range 26 {
		args := []string{"commit-tree", empty, "-m", fmt.Sprint(i)}
		if i > 0 && i != 9 { // the tenth has no parent either
			for range 1 + next(2) {
				if p := all[max(0, i-1-next(6))]; !slices.Contains(args, p) {
					args = append(args, "-p", p)
				}
			}
		}
		all = append(all, r.git(args...))
	}
	args := []string{"commit-tree", empty, "-m", "all"}
	for _, h := range all {
		args = append(args, "-p", h)
	}
	g := readHistory(t.Context(), r.dir, r.git(args...))
	parted, seen := g.parting(), map[string]int{}
	for i, one := range all {
		for _, other := range all[:i] {
			out, err := exec.Command("git", "-C", r.dir, "merge-base", "--all", one, other).Output()
			want := strings.Fields(string(out))
			got := parted(one, other)
			switch {
			case len(want) == 1 && got != want[0], len(want) != 1 && got != "":
				t.Errorf("%s and %s: %q, want %v (%v)", one, other, got, want, err)
			}
			seen[fmt.Sprint(min(len(want), 2))]++
		}
	}
	if seen["0"] == 0 || seen["1"] == 0 || seen["2"] == 0 {
		t.Errorf("not every kind was there: %v", seen)
	}
	if at := parted(all[0], strings.Repeat("0a", 20)); at != "" {
		t.Errorf("from a commit that is not there it parted at %s", at)
	}
	for name, change := range map[string]func(g *Git){
		"cut off":         func(g *Git) { g.Shallow = true },
		"not all read":    func(g *Git) { g.Err = fmt.Errorf("no") },
		"one is not here": func(g *Git) { g.Commits = g.Commits[:len(g.Commits)-1] },
	} {
		less := readHistory(t.Context(), r.dir, g.Head)
		change(less)
		if at := less.parting()(all[3], all[2]); at != "" {
			t.Errorf("%s: %q", name, at)
		}
	}
}

// What is seen without git is only what every git does the same way: what one side alone changed.
func TestJoining(t *testing.T) {
	type tree map[string]string // path → "mode text"
	base := tree{"a": "100644 a", "b": "100644 b", "in/c": "100644 c", "in/deep/d": "100644 d", "gone": "100644 g"}
	with := func(from tree, change ...string) tree {
		out := tree{}
		for k, v := range from {
			out[k] = v
		}
		for i := 0; i < len(change); i += 2 {
			if out[change[i]] = change[i+1]; change[i+1] == "" {
				delete(out, change[i])
			}
		}
		return out
	}
	const no, seen, git = "no", "seen", "git"
	one, other := with(base, "a", "100644 one", "in/new", "100644 n"), with(base, "in/deep/d", "100755 d", "gone", "")
	both := with(one, "in/deep/d", "100755 d", "gone", "")
	// The answer in the end is that of git, which knows of more than one way only what does not count here.
	plain := map[string]bool{"each side its own": true, "both change a file": false, "both make the same change": true, "both take it away": true, "a file becomes a folder": true, "a folder goes where one adds": true}
	for name, c := range map[string]struct {
		base, one, other, merge tree
		want                    string
	}{
		"each side its own":            {base, one, other, both, seen},
		"the merge adds a file":        {base, one, other, with(both, "own", "100644 x"), no},
		"the merge changes a file":     {base, one, other, with(both, "b", "100644 x"), no},
		"it lacks what one did":        {base, one, other, with(both, "a", "100644 a"), no},
		"it lacks what the other did":  {base, one, other, with(both, "gone", "100644 g"), no},
		"it changes a mode":            {base, one, other, with(both, "b", "100755 b"), no},
		"deep down":                    {base, one, other, with(both, "in/deep/x", "100644 x"), no},
		"it lacks a folder":            {base, one, other, with(both, "in/deep/d", ""), no},
		"both change a file":           {base, with(base, "a", "100644 one"), with(base, "a", "100644 two"), with(base, "a", "100644 one"), git},
		"both make the same change":    {base, with(base, "a", "100644 x"), with(base, "a", "100644 x"), with(base, "a", "100644 x"), git},
		"and the merge another":        {base, with(base, "a", "100644 x"), with(base, "a", "100644 x"), with(base, "a", "100644 y"), git},
		"both take it away":            {base, with(base, "a", ""), with(base, "a", ""), with(base, "a", ""), git},
		"both add another file":        {base, with(base, "n", "100644 x"), with(base, "n", "100644 y"), with(base, "n", "100644 x"), no},
		"one changes, one removes":     {base, with(base, "a", "100644 x"), with(base, "a", ""), with(base, "a", "100644 x"), no},
		"both change a link":           {with(base, "l", "120000 x"), with(base, "l", "120000 y"), with(base, "l", "120000 z"), with(base, "l", "120000 y"), no},
		"a file becomes a folder":      {base, with(base, "a", "", "a/x", "100644 x"), with(base, "b", "100644 x"), with(base, "a", "", "a/x", "100644 x", "b", "100644 x"), seen},
		"and is changed there":         {base, with(base, "a", "", "a/x", "100644 x"), with(base, "a", "100644 x"), with(base, "a", "", "a/x", "100644 x"), no},
		"a folder goes where one adds": {base, with(base, "in/c", "", "in/deep/d", ""), with(base, "in/new", "100644 n"), with(base, "in/c", "", "in/deep/d", "", "in/new", "100644 n"), no},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			n := 0
			commit := func(files tree, parents ...string) string {
				n++
				r.git("read-tree", "--empty")
				for p, v := range files {
					mode, text, _ := strings.Cut(v, " ")
					r.write("../blob", text)
					r.git("update-index", "--add", "--cacheinfo", mode+","+r.git("hash-object", "-w", filepath.Join(r.dir, "../blob"))+","+p)
				}
				args := []string{"commit-tree", r.git("write-tree"), "-m", fmt.Sprint(n)}
				for _, p := range parents {
					args = append(args, "-p", p)
				}
				return r.git(args...)
			}
			start := commit(c.base)
			sides := []string{commit(c.one, start), commit(c.other, start)}
			merge := commit(c.merge, sides...)
			tr := &Tree{Root: r.dir, Git: readHistory(t.Context(), r.dir, merge)}
			tr.objects = objectsOf(r.dir)
			j := tr.joining()(merge)
			got := no
			if j.sides != nil && j.tree == "" {
				got = seen
			} else if j.sides != nil {
				got = git
			}
			if got != c.want || got != seen && j.base != start || got != no && !slices.Equal(j.sides, sides) || got == git && j.tree != r.git("rev-parse", merge+"^{tree}") {
				t.Errorf("%s: %+v, want %s", got, j, c.want)
			}
			if _, _, err := tr.remake(t.Context())(merge); (err == nil) != plain[name] {
				t.Error(err)
			}
		})
	}
}

// A tree or a commit that git does not write is left to git, and so is one with a file and a folder of one name.
func TestJoiningOfWhatGitDoesNotWrite(t *testing.T) {
	r := newRepo(t)
	r.write("a", "a\n")
	start := r.commit("start")
	r.write("x", "x\n")
	one := r.commit("a file")
	file, folder := r.git("rev-parse", "HEAD:x"), ""
	r.git("checkout", "-q", "-b", "side", start)
	r.write("x/y", "y\n")
	other := r.commit("a folder of that name")
	folder = r.git("rev-parse", "HEAD:x")
	a := r.git("rev-parse", "HEAD:a")
	raw := func(entries ...string) string { // mode name id
		text := ""
		for i := 0; i < len(entries); i += 3 {
			id, err := hex.DecodeString(entries[i+2])
			if err != nil {
				t.Fatal(err)
			}
			text += entries[i] + " " + entries[i+1] + "\x00" + string(id)
		}
		r.write("../tree", text)
		return r.git("hash-object", "-t", "tree", "-w", "--literally", filepath.Join(r.dir, "../tree"))
	}
	who := "author a <a@b> 1 +0000\ncommitter a <a@b> 1 +0000\n\nm\n"
	sides := "parent " + one + "\nparent " + other + "\n"
	same := "parent " + one + "\nparent " + r.git("commit-tree", start+"^{tree}", "-p", start, "-m", "nothing") + "\n"
	good := r.git("rev-parse", one+"^{tree}")
	for name, c := range map[string]struct {
		header string
		want   bool
	}{
		"as git writes it":              {"tree " + good + "\n" + same + who, true},
		"the id in capitals":            {"tree " + strings.ToUpper(good) + "\n" + same + who, false},
		"a file and a folder":           {"tree " + raw("100644", "a", a, "100644", "x", file, "40000", "x", folder) + "\n" + sides + who, false},
		"in another order":              {"tree " + raw("100644", "x", file, "100644", "a", a) + "\n" + same + who, false},
		"one name twice":                {"tree " + raw("100644", "a", a, "100644", "x", file, "100644", "x", file) + "\n" + same + who, false},
		"an id that is cut off":         {"tree " + r.cut(good) + "\n" + same + who, false},
		"a tree that is not there":      {"tree " + strings.Repeat("0a", 20) + "\n" + same + who, false},
		"a file in place of the tree":   {"tree " + a + "\n" + same + who, false},
		"where they parted is unknown":  {"tree " + good + "\nparent " + one + "\nparent " + strings.Repeat("0a", 20) + "\n" + who, false},
		"it is no merge":                {"tree " + good + "\nparent " + one + "\n" + who, false},
		"one of three sides is ignored": {"tree " + good + "\n" + same + "parent " + start + "\n" + who, false},
	} {
		h := r.commitOf(c.header)
		tr := &Tree{Root: r.dir, Git: readHistory(t.Context(), r.dir, h)}
		tr.objects = objectsOf(r.dir)
		if j := tr.joining()(h); (j.sides != nil) != c.want {
			t.Errorf("%s: %+v", name, j)
		}
	}

	at := strings.Repeat("i", 20)
	nothing, _ := hex.DecodeString(emptyTrees[0])
	empty := string(nothing)
	for text, ok := range map[string]bool{
		"100755 a\x00" + at + "160000 b\x00" + at + "120000 c\x00" + at + "40000 d\x00" + at: true,
		"40000 .github\x00" + at + "100644 .gitignore\x00" + at:                              true,
		"100644 a\x00" + at + "100644 a.b\x00" + at + "40000 a\x00" + at:                     false,
		"100644 a.b\x00" + at + "40000 a\x00" + at:                                           true,
		"100664 a\x00" + at:                         false,
		"0100644 a\x00" + at:                        false,
		"040000 a\x00" + at:                         false,
		"100600 a\x00" + at:                         false,
		"100644 .\x00" + at:                         false,
		"40000 ..\x00" + at:                         false,
		"40000 .git\x00" + at:                       false,
		"40000 .GIT\x00" + at:                       false,
		"40000 .g\u200cit\x00" + at:                 false,
		"40000 .git \x00" + at:                      false,
		"40000 .git.\x00" + at:                      false,
		"40000 .git:x\x00" + at:                     false,
		"40000 GIT~1\x00" + at:                      false,
		"100644 a/b\x00" + at:                       false,
		"100644 \x00" + at:                          false,
		"100644 a\x00" + strings.Repeat("\x00", 20): false,
		"40000 a\x00" + empty:                       false,
		"100644 a\x00" + strings.Repeat("i", 20) + "100644 b\x00" + strings.Repeat("i", 20): true,
		"100644 b\x00" + strings.Repeat("i", 20) + "100644 a\x00" + strings.Repeat("i", 20): false,
		"100644 a\x00" + strings.Repeat("i", 20) + "100644 a\x00" + strings.Repeat("i", 20): false,
	} {
		if _, err := treeEntries(object{good, "tree", []byte(text)}); (err == nil) != ok {
			t.Errorf("%q: %v", text, err)
		}
	}

	// What a side brought in such a form git may take as it is or write anew, and what the merge holds in one
	// that nobody brought is the merge's own, also where it differs in no file.
	r.git("read-tree", "--empty")
	tree := raw
	x, y := raw("100644", "x", a), raw("100644", "y", a)
	both, none := raw("100644", "x", a, "100644", "y", a), tree()
	commit := func(tree string, parents ...string) string {
		args := []string{"commit-tree", tree, "-m", "m"}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		return r.git(args...)
	}
	odd := raw("100664", "x", a)
	for name, c := range map[string]struct {
		base, one, other, merge string
		wrote                   string // "": git says it, as it may do either
	}{
		"a folder with nothing in it":      {tree("40000", "d", both), tree("40000", "d", x), tree("40000", "d", y), tree("40000", "d", none), "yes"},
		"it is gone":                       {tree("40000", "d", both), tree("40000", "d", x), tree("40000", "d", y), none, "no"},
		"another way to write a mode":      {tree("100644", "a", a), tree("100644", "a", a, "100664", "x", a), tree("100644", "a", a, "100644", "y", a), tree("100644", "a", a, "100664", "x", a, "100644", "y", a), "yes"},
		"as git writes that":               {tree("100644", "a", a), tree("100644", "a", a, "100664", "x", a), tree("100644", "a", a, "100644", "y", a), tree("100644", "a", a, "100644", "x", a, "100644", "y", a), "no"},
		"such a one in a folder":           {tree("40000", "d", x), tree("40000", "d", odd), tree("100644", "a", a, "40000", "d", x), tree("100644", "a", a, "40000", "d", odd), ""},
		"in a folder that is new":          {tree("100644", "a", a), tree("100644", "a", a, "40000", "d", odd), tree("100644", "b", a), tree("40000", "d", odd, "100644", "b", a), ""},
		"in one that was a file":           {tree("100644", "d", a), tree("40000", "d", odd), tree("100644", "a", a, "100644", "d", a), tree("100644", "a", a, "40000", "d", odd), ""},
		"in a folder in a new folder":      {tree("100644", "a", a), tree("100644", "a", a, "40000", "d", tree("40000", "e", none)), tree("100644", "a", a, "100644", "y", a), tree("100644", "a", a, "40000", "d", tree("40000", "e", none), "100644", "y", a), ""},
		"one side made nothing of its own": {tree("100644", "a", a), tree("100644", "a", a), tree("100644", "a", a, "40000", "d", none), tree("100644", "a", a, "40000", "d", none), ""},
	} {
		start := commit(c.base)
		sides := []string{commit(c.one, start), commit(c.other, start)}
		merge := commit(c.merge, sides...)
		tr := &Tree{Root: r.dir, Git: readHistory(t.Context(), r.dir, merge)}
		tr.objects = objectsOf(r.dir)
		if j := tr.joining()(merge); j.sides != nil {
			t.Errorf("%s: %+v", name, j)
		}
		tr.remade = tr.remake(t.Context())
		_, own, err := tr.remade(merge)
		if c.wrote != "" && (err != nil) != (c.wrote == "yes") {
			t.Errorf("%s: %v %v", name, own, err)
		}
		if works := tr.Works([]*Commit{tr.Git.ByHash[merge]}); len(works) == 1 != (err != nil) || err != nil && own == nil {
			t.Errorf("%s: %v %v, and it is work: %+v", name, own, err, works)
		}
	}

	// Two sides that had merged each other before did not part at one commit.
	first := r.git("commit-tree", good, "-p", one, "-p", other, "-m", "1")
	second := r.git("commit-tree", good, "-p", other, "-p", one, "-m", "2")
	last := r.git("commit-tree", good, "-p", first, "-p", second, "-m", "3")
	tr := &Tree{Root: r.dir, Git: readHistory(t.Context(), r.dir, last)}
	tr.objects = objectsOf(r.dir)
	if j := tr.joining()(last); j.sides != nil || j.base != "" {
		t.Errorf("%+v", j)
	}
	if _, own, err := tr.remake(t.Context())(last); err == nil || !strings.Contains(err.Error(), "did not part at one commit") || own == nil {
		t.Errorf("%v %v", own, err)
	}
}

// cut writes a tree again without its last byte.
func (r repo) cut(tree string) string {
	r.Helper()
	c := exec.Command("git", "-C", r.dir, "cat-file", "tree", tree)
	out, err := c.Output()
	if err != nil {
		r.Fatal(err)
	}
	r.write("../tree", string(out[:len(out)-1]))
	return r.git("hash-object", "-t", "tree", "-w", "--literally", filepath.Join(r.dir, "../tree"))
}
