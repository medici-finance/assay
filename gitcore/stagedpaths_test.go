package gitcore

import (
	"errors"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// noListing is for an index that is read here.
func noListing() (string, error) { return "", errors.New("git was asked") }

func listingOf(f *gittest.Fixture) func() (string, error) {
	return func() (string, error) { return f.Git("ls-files", "--stage", "-z") }
}

// stagedByListing is StagedPaths by two listings of git that take no note on trust.
func stagedByListing(t *testing.T, f *gittest.Fixture) []string {
	t.Helper()
	list := func(args ...string) map[string]string {
		out, err := f.Git(args...)
		if err != nil {
			t.Fatal(err)
		}
		lines := map[string]string{}
		for line := range strings.SplitSeq(out, "\x00") {
			if meta, name, ok := strings.Cut(line, "\t"); ok {
				m := strings.Fields(meta)
				if len(m) == 3 && (m[1] == "blob" || m[1] == "commit") { // ls-tree: mode type id
					lines[name] = m[0] + " " + m[2]
				} else if m[2] != "0" { // ls-files: mode id stage
					lines[name] = "conflict"
				} else {
					lines[name] = m[0] + " " + m[1]
				}
			}
		}
		return lines
	}
	head, staged := list("ls-tree", "-r", "-z", "HEAD"), list("ls-files", "-s", "-z")
	out := map[string]bool{}
	for p, v := range head {
		out[p] = out[p] || staged[p] != v
	}
	for p, v := range staged {
		out[p] = out[p] || head[p] != v
	}
	added, err := f.Git("diff", "--name-only", "--diff-filter=A", "-z") // git add -N
	if err != nil {
		t.Fatal(err)
	}
	for p := range strings.SplitSeq(added, "\x00") {
		out[p] = out[p] || p != ""
	}
	maps.DeleteFunc(out, func(_ string, differs bool) bool { return !differs })
	return slices.Sorted(maps.Keys(out))
}

// The id this package works out for each folder is the one git writes.
func TestIndexTreesAreGits(t *testing.T) {
	f := walkFixture(t)
	for _, p := range []string{"a-b", "a.b/x", "a/b.c", "a/b0", "a/b-/y", "é/ü", "sp ace/x y", "z/z/z/z/z"} {
		putFile(t, f.Dir, p, p)
	}
	putFile(t, f.Dir, "run", "#!/bin/sh\n")
	mustGitOutput(t, f, "add", "-A")
	mustGitOutput(t, f, "update-index", "--chmod=+x", "run")
	mustGitOutput(t, f, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",a/sub")
	putFile(t, f.Dir, "empty", "")
	mustGitOutput(t, f, "add", "empty")
	mustGitOutput(t, f, "update-index", "--add", "--cacheinfo", "120000,"+emptyBlob.String()+",a/link")
	mustGitOutput(t, f, "commit", "-q", "-m", "x")
	for _, version := range []string{"2", "4"} {
		mustGitOutput(t, f, "update-index", "--index-version", version)
		idx, err := readIndexFile(filepath.Join(f.Dir, ".git", "index"))
		if err != nil {
			t.Fatal(err)
		}
		got := indexTrees(idx.entries)
		want := map[string]plumbing.Hash{"": plumbing.NewHash(mustGitOutput(t, f, "rev-parse", "HEAD^{tree}"))}
		for line := range strings.SplitSeq(mustGitOutput(t, f, "ls-tree", "-r", "-d", "-z", "HEAD"), "\x00") {
			if meta, name, ok := strings.Cut(line, "\t"); ok && !strings.HasPrefix(meta, "160000") {
				want[name] = plumbing.NewHash(strings.Fields(meta)[2])
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("version %s: %v\nwant %v", version, got, want)
		}
	}
}

// Each kind of change that is staged while the index still notes HEAD's trees. git status takes every
// one for committed: that is the control, without which this would test nothing.
// regression: stale-tree-note
func TestStagedUnderAStaleTreeNote(t *testing.T) {
	git := func(args ...string) func(*testing.T, *gittest.Fixture) {
		return func(t *testing.T, f *gittest.Fixture) { mustGitOutput(t, f, args...) }
	}
	edit := func(p string) func(*testing.T, *gittest.Fixture) {
		return func(t *testing.T, f *gittest.Fixture) { putFile(t, f.Dir, p, "my unsaved work\n") }
	}
	for name, c := range map[string]struct {
		do     []func(*testing.T, *gittest.Fixture)
		dirty  string
		staged string
	}{
		"edited in a folder":          {[]func(*testing.T, *gittest.Fixture){edit("a/b/three"), git("add", "-A")}, "M  a/b/three", "a/b/three"},
		"edited at the top":           {[]func(*testing.T, *gittest.Fixture){edit("top"), git("add", "-A")}, "M  top", "top"},
		"one file out, another in":    {[]func(*testing.T, *gittest.Fixture){git("mv", "a/two", "a/zwei")}, "D  a/two\nA  a/zwei", "a/two a/zwei"},
		"moved from folder to folder": {[]func(*testing.T, *gittest.Fixture){git("mv", "a/two", "c/two"), git("mv", "c/four", "a/four")}, "A  a/four\nD  a/two\nD  c/four\nA  c/two", "a/four a/two c/four c/two"},
		"two contents swapped": {[]func(*testing.T, *gittest.Fixture){git("mv", "a/one", "t"), git("mv", "a/two", "a/one"), git("mv", "t", "a/two")},
			"M  a/one\nM  a/two", "a/one a/two"},
		"made executable": {[]func(*testing.T, *gittest.Fixture){func(t *testing.T, f *gittest.Fixture) {
			if runtime.GOOS == "windows" {
				t.Skip("no such mode")
			}
			_ = os.Chmod(filepath.Join(f.Dir, "a", "one"), 0o755)
		}, git("add", "-A")}, "M  a/one", "a/one"},
		"one more file":  {[]func(*testing.T, *gittest.Fixture){edit("a/b/new"), git("add", "-A")}, "A  a/b/new", "a/b/new"},
		"one file fewer": {[]func(*testing.T, *gittest.Fixture){git("rm", "-q", "a/two")}, "D  a/two", "a/two"},
		// go-git takes no notice of what is staged at a marked path.
		"marked skip-worktree": {[]func(*testing.T, *gittest.Fixture){edit("a/one"), git("add", "-A"), git("update-index", "--skip-worktree", "a/one")}, "", "a/one"},
	} {
		t.Run(name, func(t *testing.T) {
			f := walkFixture(t)
			for _, do := range c.do {
				do(t, f)
			}
			backdate(t, f)
			gittest.PlantStaleTreeNotes(t, f.Dir)
			if got := gitListing(t, f, "-uno"); len(got) != 0 && name != "edited at the top" { // git compares those itself
				t.Fatalf("control: git status sees through the note: %q", got)
			}
			for how, r := range map[string]*Repo{"alone": openRepo(t, f.Dir), "in a pass": openInPass(t, f.Dir)} {
				look, err := r.LookTracked()
				if err != nil || look.Changed != c.dirty || look.Exact {
					t.Errorf("%s: %+v, %v; want %q", how, look, err, c.dirty)
				}
				if look, err := r.LookUntilChanged(); err != nil || (look.Changed == "") != (c.dirty == "") {
					t.Errorf("%s: short look %+v, %v", how, look, err)
				}
				if staged, err := r.HasStagedChanges(); err != nil || staged != (c.dirty != "") {
					t.Errorf("%s: staged %v, %v", how, staged, err)
				}
				if paths, err := r.StagedPaths(noListing); err != nil || strings.Join(paths, " ") != c.staged {
					t.Errorf("%s: paths %q, %v; want %q", how, paths, err, c.staged)
				}
			}
		})
	}
}

func openInPass(t *testing.T, dir string) *Repo {
	t.Helper()
	packs := NewPackReader(NewObjectCache())
	t.Cleanup(func() { _ = packs.Close() })
	r, err := OpenInPass(dir, &ConfigMemo{}, packs)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// StagedPaths against git's two listings, in random checkouts with and without stale notes.
func TestStagedPathsRandom(t *testing.T) {
	asked, staged, fooled := 0, 0, 0
	for seed := range 80 {
		f := walkFixture(t)
		m := treeMaker{rand.New(rand.NewPCG(uint64(seed), 9)), t, f}
		for range 3 {
			for range 1 + m.IntN(4) {
				m.stir()
			}
			switch m.IntN(6) {
			case 0:
				if _, err := os.Lstat(filepath.Join(f.Dir, "a", "b")); err != nil { // a file where a folder was
					putFile(t, f.Dir, "a/b", "x\n")
					_, _ = m.Git("add", "a/b")
				}
			case 1:
				putFile(t, f.Dir, "intent", "x\n")
				_, _ = m.Git("add", "-N", "intent")
			case 2:
				_, _ = m.Git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("2", 40)+",a/sub")
			}
			r := openRepo(t, f.Dir)
			want := stagedByListing(t, f)
			for _, stale := range []bool{false, true} {
				if stale {
					gittest.PlantStaleTreeNotes(t, f.Dir)
					seen := slices.DeleteFunc(gitListing(t, f, "-uno"), func(l string) bool { return l[0] == ' ' })
					if len(seen) < len(want) {
						fooled++
					}
				}
				got, err := r.StagedPaths(noListing)
				if err != nil || !slices.Equal(got, want) {
					t.Fatalf("seed %d, stale %v: %q, %v\nwant %q", seed, stale, got, err, want)
				}
				asked++
			}
			// Two forms of the same index: one without a checksum, and one that is not read here.
			mustGitOutput(t, f, "-c", "index.skipHash=true", "update-index", "--force-write-index")
			if got, err := r.StagedPaths(noListing); err != nil || !slices.Equal(got, want) {
				t.Fatalf("seed %d, no checksum: %q, %v\nwant %q", seed, got, err, want)
			}
			mustGitOutput(t, f, "update-index", "--split-index")
			if got, err := r.StagedPaths(listingOf(f)); err != nil || !slices.Equal(got, want) {
				t.Fatalf("seed %d, split: %q, %v\nwant %q", seed, got, err, want)
			}
			if _, err := r.StagedPaths(noListing); err == nil {
				t.Fatal("control: a split index is read here")
			}
			mustGitOutput(t, f, "update-index", "--no-split-index", "--force-write-index")
			if len(want) > 0 {
				staged++
			}
		}
	}
	t.Logf("%d questions, %d checkouts with something staged, %d in which git status missed some of it", asked, staged, fooled)
	if staged < 60 || fooled < 40 {
		t.Error("the checkouts do not reach what this test is for")
	}
}

// What cannot be read is an error, never an empty list, and git is not asked to make up for it: it
// reads a damaged index without a word.
func TestStagedPathsUnreadable(t *testing.T) {
	index := func(f *gittest.Fixture) string { return filepath.Join(f.Dir, ".git", "index") }
	for name, spoil := range map[string]func(*testing.T, *gittest.Fixture){
		"no index":  func(t *testing.T, f *gittest.Fixture) { _ = os.Remove(index(f)) },
		"cut short": func(t *testing.T, f *gittest.Fixture) { _ = os.Truncate(index(f), 200) },
		"checksum of something else": func(t *testing.T, f *gittest.Fixture) {
			raw, err := os.ReadFile(index(f))
			if err != nil {
				t.Fatal(err)
			}
			raw[len(raw)-1] ^= 1
			if err := os.WriteFile(index(f), raw, 0o644); err != nil {
				t.Fatal(err)
			}
			mustGitOutput(t, f, "status") // control: no error
			if err := os.WriteFile(index(f), raw, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"lost folder that it has to compare": func(t *testing.T, f *gittest.Fixture) {
			putFile(t, f.Dir, "a/b/three", "x\n")
			mustGitOutput(t, f, "add", "-A")
			spoilTree(t, f, "a/b", "missing")
		},
		"no commit": func(t *testing.T, f *gittest.Fixture) { mustGitOutput(t, f, "checkout", "-q", "--orphan", "new") },
	} {
		t.Run(name, func(t *testing.T) {
			f := walkFixture(t)
			r := openRepo(t, f.Dir)
			spoil(t, f)
			if got, err := r.StagedPaths(listingOf(f)); err == nil || got != nil {
				t.Fatal(got, err)
			}
		})
	}
	f := walkFixture(t)
	mustGitOutput(t, f, "update-index", "--split-index")
	id := strings.Repeat("1", 40)
	good := "100644 " + id + " 0\ta\x00100644 " + id + " 0\tb\x00"
	if got, err := openRepo(t, f.Dir).StagedPaths(func() (string, error) { return good, nil }); err != nil || len(got) != 9 {
		t.Fatalf("control: %q, %v", got, err) // 7 gone and 2 new
	}
	for _, bad := range []string{
		good[:len(good)-1], good[:60], good + "x\x00", good + "\x00", "100644 " + id + "\ta\x00", "100644 " + id[:39] + " 0\ta\x00",
		"100644 " + id + " 4\ta\x00", "mode " + id + " 0\ta\x00", "100644 " + id + " 0\t\x00", good + good, // not in order
	} {
		if got, err := openRepo(t, f.Dir).StagedPaths(func() (string, error) { return bad, nil }); err == nil {
			t.Errorf("%q is read as %q", bad, got)
		}
	}
}

// GitPython itself, where python3 has it.
func TestStagedByGitPython(t *testing.T) {
	if err := exec.Command("python3", "-c", "import git").Run(); err != nil {
		t.Skip("python3 has no GitPython")
	}
	const script = `
import git, os, sys
top, how = sys.argv[1:]
index = git.Repo(top).index
def write(p): open(os.path.join(top, p), "w").write("my unsaved work\n")
if how == "edit": write("a/b/three"); index.add(["a/b/three"], write=False)
if how == "mode": os.chmod(os.path.join(top, "a/one"), 0o755); index.add(["a/one"], write=False)
if how == "swap":
    os.remove(os.path.join(top, "a/two")); index.entries.pop(("a/two", 0)); write("a/zwei"); index.add(["a/zwei"], write=False)
index.write()
`
	for how, want := range map[string]string{"edit": "a/b/three", "mode": "a/one", "swap": "a/two a/zwei"} {
		t.Run(how, func(t *testing.T) {
			f := walkFixture(t)
			if out, err := exec.Command("python3", "-c", script, f.Dir, how).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if got := gitListing(t, f, "-uno"); len(got) != 0 {
				t.Logf("git status sees it: %q", got) // another version of GitPython
			}
			r := openRepo(t, f.Dir)
			if got, err := r.StagedPaths(noListing); err != nil || strings.Join(got, " ") != want {
				t.Errorf("%q, %v", got, err)
			}
			if look, err := r.LookTracked(); err != nil || look.Changed == "" || look.Exact {
				t.Errorf("%+v, %v", look, err)
			}
			if staged, err := r.HasStagedChanges(); err != nil || !staged {
				t.Error("not staged", err)
			}
		})
	}
}

// A path in conflict that the index has once, with what HEAD has, is no more committed than any other.
func TestStagedPathsConflictWithOneSide(t *testing.T) {
	f := walkFixture(t)
	entry := strings.Fields(mustGitOutput(t, f, "ls-files", "-s", "a/b/three"))
	cmd := exec.Command("git", "update-index", "--index-info")
	cmd.Dir, cmd.Stdin = f.Dir, strings.NewReader("0 "+strings.Repeat("0", 40)+"\ta/b/three\n"+entry[0]+" "+entry[1]+" 2\ta/b/three\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, err := openRepo(t, f.Dir).StagedPaths(noListing); err != nil || !slices.Equal(got, []string{"a/b/three"}) {
		t.Fatal(got, err)
	}
}
