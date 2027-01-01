package gitcore

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
)

type gitDir struct {
	t   *testing.T
	dir string
}

func newGitDir(t *testing.T) gitDir {
	g := gitDir{t, t.TempDir()}
	g.git("init", "-q", "-b", "main")
	return g
}

func (g gitDir) git(args ...string) string {
	g.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "merge.renames=false"}, args...)...)
	cmd.Dir = g.dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		g.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (g gitDir) write(path, text string) {
	g.t.Helper()
	full := filepath.Join(g.dir, path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o755), os.WriteFile(full, []byte(text), 0o644)); err != nil {
		g.t.Fatal(err)
	}
}

func (g gitDir) commit(msg string) string {
	g.t.Helper()
	g.git("add", "-A")
	g.git("commit", "-q", "--allow-empty", "-m", msg)
	return g.git("rev-parse", "HEAD")
}

// interval is a branch with every shape of change, and a merge of main in the middle.
func interval(t *testing.T) (g gitDir, base, head string) {
	g = newGitDir(t)
	g.write("keep.txt", "k\n")
	g.write("dir/a.txt", strings.Repeat("a line\n", 20))
	g.write("swap", "a file\n")
	g.write("mode.sh", "m\n")
	g.write("main.txt", "1\n")
	root := g.commit("root")
	g.git("checkout", "-q", "-b", "work")
	g.write("own.txt", "1\n")
	base = g.commit("base")
	g.git("mv", "dir/a.txt", "dir/deep.txt")
	g.commit("rename")
	g.write("undone.txt", "x\n")
	g.commit("add")
	g.git("rm", "-q", "undone.txt", "swap")
	g.write("swap/in/side.txt", "a folder now\n")
	g.git("add", "-A")
	g.git("update-index", "--chmod=+x", "mode.sh")
	g.git("update-index", "--add", "--cacheinfo", "160000,"+root+",sub")
	g.git("commit", "-q", "-m", "shapes")
	g.git("reset", "-q", "--hard")
	g.git("checkout", "-q", "main")
	g.write("main.txt", "2\n")
	g.commit("main moves")
	g.write("main-only.txt", "2\n")
	g.commit("main moves again")
	g.git("checkout", "-q", "work")
	g.git("merge", "-q", "--no-ff", "-m", "catch up", "main")
	g.write("own.txt", "2\n")
	return g, base, g.commit("last")
}

var wide = IntervalLimits{Commits: 100, Paths: 100}

func TestFirstParentPathsMatchesGit(t *testing.T) {
	g, base, head := interval(t)
	want := map[string]bool{}
	for _, c := range strings.Fields(g.git("rev-list", "--first-parent", base+".."+head)) {
		for _, p := range strings.Split(g.git("diff-tree", "-r", "--no-renames", "--name-only", c+"^1", c), "\n") {
			if p != "" {
				want[p] = true
			}
		}
	}
	check := func(when string) {
		t.Helper()
		r, err := Open(g.dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.FirstParentPaths(base, head, wide)
		if err != nil || !maps.Equal(got, want) {
			t.Fatalf("%s: got %v (%v)\nwant %v", when, slices.Sorted(maps.Keys(got)), err, slices.Sorted(maps.Keys(want)))
		}
	}
	check("loose")
	g.git("gc", "-q", "--prune=now")
	check("packed")
	for _, p := range []string{"dir/a.txt", "dir/deep.txt", "undone.txt", "swap", "swap/in/side.txt", "mode.sh", "sub", "main.txt", "own.txt"} {
		if !want[p] {
			t.Errorf("the fixture lost %s", p)
		}
	}
}

func TestFirstParentPathsRefusesWhatItCannotProve(t *testing.T) {
	g, base, head := interval(t)
	r, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.FirstParentPaths(base, base, IntervalLimits{}); err != nil || len(got) != 0 {
		t.Errorf("an empty interval: %v, %v", got, err)
	}
	for name, ask := range map[string][2]string{
		"main is not on the chain": {g.git("rev-parse", "main"), head},
		"backwards":                {head, base},
		"an unknown base":          {strings.Repeat("1", 40), head},
		"an unknown tip":           {base, strings.Repeat("1", 40)},
		"a name":                   {base, "work"},
	} {
		if got, err := r.FirstParentPaths(ask[0], ask[1], wide); err == nil || got != nil {
			t.Errorf("%s: got %v, want an error", name, got)
		}
	}
	// Five commits on the chain and two of main's behind the merge; one of them changes five paths.
	for _, tc := range []struct {
		limit IntervalLimits
		ok    bool
	}{{IntervalLimits{Commits: 7, Paths: 5}, true}, {IntervalLimits{Commits: 6, Paths: 5}, false}, {IntervalLimits{Commits: 4, Paths: 5}, false}, {IntervalLimits{Commits: 7, Paths: 4}, false}} {
		if got, err := r.FirstParentPaths(base, head, tc.limit); (err == nil) != tc.ok || (got != nil) != tc.ok {
			t.Errorf("limits %+v: got %v, %v", tc.limit, got, err)
		}
	}
}

// An interval that is no answer costs commit reads only: after a force-push the forge is asked on
// every run, and comparing the trees first would take longer than that request.
func TestFirstParentPathsReadsNoTreeWithoutAnAnswer(t *testing.T) {
	g, base, head := interval(t)
	r, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, ask := range map[string]struct {
		base    string
		commits int
	}{
		"a base that is not here":        {strings.Repeat("1", 40), 100},
		"a base that is not an ancestor": {g.git("commit-tree", "-m", "other", head+"^{tree}"), 100},
		"a base behind a merge":          {g.git("rev-parse", "main"), 100},
		"too many commits":               {base, 6},
	} {
		if got, err := r.FirstParentPaths(ask.base, head, IntervalLimits{Commits: ask.commits, Paths: 100}); err == nil {
			t.Errorf("%s: got %v, want an error", name, got)
		}
		if n := len(r.verifiedTrees); n != 0 {
			t.Errorf("%s: %d trees were read", name, n)
			r.verifiedTrees = nil
		}
	}
	if _, err := r.FirstParentPaths(base, head, wide); err != nil || len(r.verifiedTrees) == 0 {
		t.Errorf("an interval that is an answer: %v, %d trees", err, len(r.verifiedTrees))
	}
}

// The count of an interval is git's, whatever the shape of the history. Commit times that lie make
// it too high at worst, so an interval past the limit is never taken for one inside it.
func TestAtMostAheadCountsAsGit(t *testing.T) {
	for _, lying := range []bool{false, true} {
		rnd := rand.New(rand.NewPCG(7, 7))
		g := newGitDir(t)
		tree := g.git("mktree")
		var ids []string
		for i := range 60 {
			args := []string{"commit-tree", tree, "-m", strconv.Itoa(i)}
			parents := map[string]bool{}
			for range min(i, 1+rnd.IntN(2)) {
				parents[ids[max(0, i-1-rnd.IntN(6))]] = true
			}
			for _, p := range slices.Sorted(maps.Keys(parents)) {
				args = append(args, "-p", p)
			}
			when := 1700000000 + i
			if lying {
				when = 1700000000 + rnd.IntN(60)
			}
			t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("%d +0000", when))
			ids = append(ids, g.git(args...))
		}
		r, err := Open(g.dir)
		if err != nil {
			t.Fatal(err)
		}
		for tip := 5; tip < len(ids); tip += 3 {
			for base := tip % 4; base < tip; base += 7 {
				if g.git("merge-base", ids[base], ids[tip]) != ids[base] {
					continue
				}
				n, _ := strconv.Atoi(g.git("rev-list", "--count", ids[base]+".."+ids[tip]))
				if err := r.atMostAhead(ids[base], ids[tip], n-1); err == nil {
					t.Errorf("lying=%v: %d..%d has %d commits and passed the limit %d", lying, base, tip, n, n-1)
				}
				if err := r.atMostAhead(ids[base], ids[tip], n); err != nil && !lying {
					t.Errorf("%d..%d has %d commits: %v", base, tip, n, err)
				}
			}
		}
	}
}

// rawTree writes a tree as it is given: mode, name and id of each entry.
func (g gitDir) rawTree(entries ...[3]string) string {
	g.t.Helper()
	var b bytes.Buffer
	for _, e := range entries {
		id, err := hex.DecodeString(e[2])
		if err != nil {
			g.t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s %s\x00%s", e[0], e[1], id)
	}
	id := plumbing.ComputeHash(plumbing.TreeObject, b.Bytes()).String()
	if err := os.MkdirAll(filepath.Join(g.dir, ".git", "objects", id[:2]), 0o755); err != nil {
		g.t.Fatal(err)
	}
	g.plant(id, "tree", b.String())
	return id
}

// Git reads trees that it would not write. None of them is read here as something else.
func TestVerifiedReadsRefuseATreeGitWouldNotWrite(t *testing.T) {
	g := newGitDir(t)
	g.write("one", "reviewed\n")
	g.write("two", "changed after the review\n")
	one, two := g.git("hash-object", "-w", "one"), g.git("hash-object", "-w", "two")
	for name, root := range map[string]func(blob string) string{
		"a folder with a padded mode": func(blob string) string {
			return g.rawTree([3]string{"040000", "src", g.rawTree([3]string{"100644", "ci.yml", blob})})
		},
		"a file with an old mode": func(blob string) string { return g.rawTree([3]string{"100664", "src", blob}) },
		"a name twice": func(blob string) string {
			return g.rawTree([3]string{"100644", "src", blob}, [3]string{"100644", "src", one})
		},
		"a name with a slash": func(blob string) string { return g.rawTree([3]string{"100644", "src/ci.yml", blob}) },
	} {
		base := g.git("commit-tree", root(one), "-m", "reviewed")
		head := g.git("commit-tree", root(two), "-m", "after", "-p", base)
		r, err := Open(g.dir)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.FirstParentPaths(base, head, wide); err == nil {
			t.Errorf("%s: the interval is %v", name, slices.Sorted(maps.Keys(got)))
		}
		if kind, err := r.VerifiedKind(head, "src"); err == nil {
			t.Errorf("%s: src is a %q", name, kind)
		}
	}
}

// plant writes content as the loose object id, whatever id it really has.
func (g gitDir) plant(id, kind, content string) {
	g.t.Helper()
	var buf bytes.Buffer
	z := zlib.NewWriter(&buf)
	_, _ = fmt.Fprintf(z, "%s %d\x00%s", kind, len(content), content)
	_ = z.Close()
	file := filepath.Join(g.dir, ".git", "objects", id[:2], id[2:])
	_ = os.Remove(file)
	if err := os.WriteFile(file, buf.Bytes(), 0o444); err != nil {
		g.t.Fatal(err)
	}
}

func TestVerifiedReadsRefuseAnAlteredObject(t *testing.T) {
	g, base, head := interval(t)
	good, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := good.VerifiedFile(head, "own.txt", 100); err != nil || string(data) != "2\n" {
		t.Fatalf("own.txt: %q, %v", data, err)
	}
	for _, path := range []string{"absent", "dir", "own.txt/x", "sub"} {
		if _, err := good.VerifiedFile(head, path, 100); !errors.Is(err, ErrNotRegularFile) {
			t.Errorf("%q: %v, want ErrNotRegularFile", path, err)
		}
	}
	if _, err := good.VerifiedFile(head, "own.txt", 1); err == nil || errors.Is(err, ErrNotRegularFile) {
		t.Errorf("a file past the limit: %v", err)
	}

	// The last commit claims the tree of the one before it: nothing of its own changed.
	parent := g.git("rev-parse", head+"^1")
	raw := g.git("cat-file", "commit", head) + "\n"
	blob := g.git("rev-parse", head+":own.txt")
	g.plant(head, "commit", strings.Replace(raw, g.git("rev-parse", head+"^{tree}"), g.git("rev-parse", parent+"^{tree}"), 1))
	bad, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := bad.FirstParentPaths(base, head, wide); err == nil {
		t.Errorf("an altered commit was read: %v", got)
	}
	g.plant(head, "commit", raw)
	g.plant(blob, "blob", "3\n")
	if bad, err = Open(g.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := bad.FirstParentPaths(base, head, wide); err != nil {
		t.Fatalf("the restored commit does not read: %v", err)
	}
	if data, err := bad.VerifiedFile(head, "own.txt", 100); err == nil {
		t.Errorf("an altered blob was read: %q", data)
	}
}

func TestVerifiedTreeReadsMatchGit(t *testing.T) {
	g, base, head := interval(t)
	r, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range []string{base, head} {
		for _, path := range []string{"swap", "swap/in", "swap/in/side.txt", "dir", "dir/a.txt", "sub", "mode.sh", "absent", "own.txt/x", "dir/absent/x"} {
			want := ""
			if f := strings.Fields(g.git("ls-tree", commit, "--", path)); len(f) > 1 {
				want = f[1]
			}
			if got, err := r.VerifiedKind(commit, path); err != nil || got != want {
				t.Errorf("%s at %.8s: kind %q (%v), want %q", path, commit, got, err, want)
			}
			var files []string
			if out := g.git("ls-tree", "-r", "--name-only", commit, "--", path+"/"); out != "" {
				files = strings.Split(out, "\n")
			}
			if got, err := r.VerifiedFiles(commit, path); err != nil || !slices.Equal(got, files) {
				t.Errorf("%s at %.8s: files %v (%v), want %v", path, commit, got, err, files)
			}
		}
	}
	if got, err := r.VerifiedFiles(head, "sub"); err != nil || len(got) != 1 {
		t.Errorf("the submodule is not listed: %v, %v", got, err)
	}
	for _, path := range []string{"", ".", "dir/", "/dir", "dir//a.txt", "../x", "dir\x00"} {
		if _, err := r.VerifiedKind(head, path); err == nil {
			t.Errorf("%q was taken for a path", path)
		}
	}
	if got, err := r.VerifiedMessage(head); err != nil || got != "last\n" {
		t.Errorf("message %q, %v", got, err)
	}
	g.git("-c", "i18n.commitEncoding=latin1", "commit", "-q", "--allow-empty", "-m", "other")
	if got, err := r.VerifiedMessage(g.git("rev-parse", "HEAD")); err == nil {
		t.Errorf("a message in another encoding was read: %q", got)
	}
}

// A few stored trees can name any number of paths, or nest any number of folders without one. The
// comparison stops when it passes a limit: it does not count first and refuse then.
func TestTreeWalkStopsAtItsLimits(t *testing.T) {
	g := newGitDir(t)
	blob := strings.Repeat("1", len(plumbing.ZeroHash)*2)
	nest := func(tree string, levels, wide int) string {
		for range levels {
			var entries [][3]string
			for i := range wide {
				entries = append(entries, [3]string{modeTree, fmt.Sprint(i), tree})
			}
			tree = g.rawTree(entries...)
		}
		return tree
	}
	r, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	file := g.rawTree([3]string{modeRegular, "f", blob})
	for _, tc := range []struct {
		name    string
		tree    string
		limit   int // of paths
		entries int // that may be looked at
		looked  int // at most
		ok      bool
	}{
		{"at the limit of paths", nest(file, 2, 10), 100, 1000, 1000, true},
		{"past the limit of paths", nest(file, 5, 10), 100, 1_000_000, 1000, false},
		{"no path at all", nest(g.rawTree(), 5, 10), 100, 1000, 1020, false},
		{"as deep as allowed", nest(file, treeWalkDepth-1, 1), 1, 10_000, 10_000, true},
		{"too deep", nest(file, treeWalkDepth, 1), 1, 10_000, 10_000, false},
	} {
		w := treeWalk{repo: r, paths: map[string]bool{}, limit: tc.limit, entries: tc.entries, text: treeWalkText}
		if err := w.changed("", 1, "", tc.tree); (err == nil) != tc.ok {
			t.Errorf("%s: %d paths, error %v", tc.name, len(w.paths), err)
		}
		if looked := tc.entries - w.entries; looked > tc.looked || len(w.paths) > tc.limit+1 {
			t.Errorf("%s: looked at %d entries for %d paths, want at most %d", tc.name, looked, len(w.paths), tc.looked)
		}
	}
}

// Long names count by their bytes, for all commits of an interval together: few paths, each within
// every other limit, must not fill the memory.
func TestFirstParentPathsBoundsTheText(t *testing.T) {
	g := newGitDir(t)
	blob := strings.Repeat("1", len(plumbing.ZeroHash)*2)
	long := strings.Repeat("n", 1<<20)
	commit := func(tree, parent string) string {
		args := []string{"commit-tree", tree, "-m", "x"}
		if parent != "" {
			args = append(args, "-p", parent)
		}
		return g.git(args...)
	}
	base := commit(g.rawTree(), "")
	head, fits := base, base
	for i := range 70 { // each commit renames one file of a megabyte of name: two paths
		head = commit(g.rawTree([3]string{modeRegular, fmt.Sprint(i) + long, blob}), head)
		if i == 9 {
			fits = head
		}
	}
	r, err := Open(g.dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.FirstParentPaths(base, fits, wide); err != nil || len(got) != 10 {
		t.Errorf("10 commits with a long name each: %d paths, error %v", len(got), err)
	}
	if got, err := r.FirstParentPaths(base, head, wide); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Errorf("70 commits with a long name each: %d paths, error %v, want a refusal for their length", len(got), err)
	}
}
