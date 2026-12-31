package gitcore

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
		got, err := r.FirstParentPaths(base, head, 100)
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
	if got, err := r.FirstParentPaths(base, base, 1); err != nil || len(got) != 0 {
		t.Errorf("an empty interval: %v, %v", got, err)
	}
	for name, ask := range map[string][2]string{
		"main is not on the chain": {g.git("rev-parse", "main"), head},
		"backwards":                {head, base},
		"an unknown base":          {strings.Repeat("1", 40), head},
		"an unknown tip":           {base, strings.Repeat("1", 40)},
		"a name":                   {base, "work"},
	} {
		if got, err := r.FirstParentPaths(ask[0], ask[1], 100); err == nil || got != nil {
			t.Errorf("%s: got %v, want an error", name, got)
		}
	}
	if got, err := r.FirstParentPaths(base, head, 4); err == nil || got != nil {
		t.Errorf("an interval past the bound: got %v", got)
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
	if got, err := bad.FirstParentPaths(base, head, 100); err == nil {
		t.Errorf("an altered commit was read: %v", got)
	}
	g.plant(head, "commit", raw)
	g.plant(blob, "blob", "3\n")
	if bad, err = Open(g.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := bad.FirstParentPaths(base, head, 100); err != nil {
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
			if out := g.git("ls-tree", "-r", "--name-only", commit, "--", path+"/"); out != "" && want == "tree" {
				files = strings.Split(out, "\n")
			}
			if got, err := r.VerifiedFiles(commit, path); err != nil || !slices.Equal(got, files) {
				t.Errorf("%s at %.8s: files %v (%v), want %v", path, commit, got, err, files)
			}
		}
	}
	for _, path := range []string{"", ".", "dir/", "/dir", "dir//a.txt", "../x"} {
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
