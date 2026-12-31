package tree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The files of each commit come from other gits than the log. They have to be those that one git would
// name, at the same commit and in the same order.
func TestTheHistoryIsReadInPartsAsInOne(t *testing.T) {
	r := newRepo(t)
	var in strings.Builder
	put := func(branch, mark, from, subject string, files ...string) {
		fmt.Fprintf(&in, "commit refs/heads/%s\nmark :%s\ncommitter w <7+w@users.noreply."+"github.com> %d +0000\ndata %d\n%s\n%s", branch, mark, 1900000000+in.Len(), len(subject), subject, from)
		for _, f := range files {
			in.WriteString(f + "\n")
		}
	}
	text := func(name, body string) string {
		return fmt.Sprintf("M 100644 inline %s\ndata %d\n%s", name, len(body), body)
	}
	put("main", "1", "", "the first (#1)", text("docs/streams/a/records/01/x.json", "x"), text("docs/a b.md", "1"), text(`"docs/tab\there.md"`, "1"), text("code.go", "1"))
	last := 1
	for i := range diffBatch + 200 {
		m := fmt.Sprint(i + 2)
		files := []string{text(fmt.Sprintf("docs/%d.md", i%30), m)}
		switch i % 10 {
		case 3:
			files = append(files, text("code.go", m), text(fmt.Sprintf("docs/streams/a/records/01/%d.json", i), m))
		case 4:
			files = append(files, fmt.Sprintf("R docs/streams/a/records/01/%d.json docs/streams/a/records/02/%d.json", i-1, i-1))
		case 5:
			files = nil
		case 6:
			files = append(files, "D code.go")
		}
		put("main", m, fmt.Sprintf("from :%d\n", last), fmt.Sprintf("change %d (#%d)\n\nBrief: a/%02d", i, i+2, i%7), files...)
		if last = i + 2; i%100 == 50 {
			put("side", "9"+m, fmt.Sprintf("from :%d\n", last-30), "on the side", text("side.txt", m))
			put("main", "8"+m, fmt.Sprintf("from :%d\nmerge :9%s\n", last, m), "Merge pull request #7 from x/y", text("side.txt", m), text("docs/merged.md", m))
			fmt.Fprintf(&in, "reset refs/heads/main\nfrom :8%s\n", m)
			last, _ = strconv.Atoi("8" + m)
		}
	}
	cmd := GitCmd(t.Context(), r.dir, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	same := func(dir, rev string) *Git {
		t.Helper()
		got, want := readHistory(t.Context(), dir, rev), scanLog(t.Context(), dir, nil, append(slices.Clone(rawFiles), "--diff-merges=first-parent", rev)...)
		if got.Err != nil || want.Err != nil || len(got.Commits) != len(want.Commits) {
			t.Fatalf("%d and %d commits: %v, %v", len(got.Commits), len(want.Commits), got.Err, want.Err)
		}
		for i := range want.Commits {
			if c := want.Commits[i]; len(c.Parents) > 1 && c.Net == nil {
				c.Net = []string{} // it changed nothing in this folder
			}
			if !reflect.DeepEqual(got.Commits[i], want.Commits[i]) {
				t.Fatalf("commit %d is\n%+v\nand in one go\n%+v", i, got.Commits[i], want.Commits[i])
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Error("the histories differ")
		}
		return got
	}
	g := same(r.dir, "main")
	if first := g.Commits[len(g.Commits)-1]; len(g.Commits) < diffBatch+200 || len(first.Files) != 4 || len(first.Wrote) != 1 || !first.Code || g.Touched["docs/merged.md"] != nil ||
		!slices.ContainsFunc(g.Commits, func(c *Commit) bool { return c.PR == 7 && slices.Equal(c.Net, []string{"docs/merged.md", "side.txt"}) }) {
		t.Errorf("%d commits, the first is %+v", len(g.Commits), first)
	}
	if at := slices.IndexFunc(g.Commits, func(c *Commit) bool { return slices.Contains(c.Files, "docs/0.md") }); g.Touched["docs/0.md"] != g.Commits[at] {
		t.Error("the newest commit of a page is another one")
	}
	r.git("reset", "-q", "--hard", "main")
	if below := same(filepath.Join(r.dir, "docs/streams"), "main"); below.Touched["a/records/01/x.json"] == nil {
		t.Error("the paths do not start where the repository is read")
	}
	r.git("clone", "-q", "--depth", "3", "file://"+r.dir, r.dir+"/cut")
	if g := same(r.dir+"/cut", "HEAD"); !g.Shallow {
		t.Error("the copy has the whole history")
	}
	if g := readHistory(t.Context(), r.dir, "nowhere"); g.Err == nil {
		t.Error("a history that is not there was read")
	}
	torn := newRepo(t)
	torn.stream("a")
	torn.commit("on main")
	torn.git("branch", "theirs")
	torn.write("docs/a.md", "1")
	torn.commit("one")
	torn.write("docs/a.md", "2")
	torn.commit("two")
	tree := torn.git("rev-parse", "HEAD~1^{tree}")
	if err := os.Remove(filepath.Join(torn.dir, ".git/objects", tree[:2], tree[2:])); err != nil {
		t.Fatal(err)
	}
	if g := readHistory(t.Context(), torn.dir, "HEAD"); g.Err == nil || len(g.Commits) != 0 {
		t.Errorf("files that git cannot compare: %d commits and %v", len(g.Commits), g.Err)
	}
	if x, err := Load(t.Context(), Options{Root: torn.dir, Base: "theirs"}); x != nil || err == nil || !strings.Contains(err.Error(), "the history: git diff-tree: ") {
		t.Errorf("a change whose files git cannot tell is judged: %v", err)
	}
	if err := readFiles(t.Context(), r.dir, []*Commit{{Hash: strings.Repeat("1", 40)}}); err == nil {
		t.Error("nobody said that a commit could not be read")
	}
	merge := &Commit{Hash: strings.Repeat("1", 40), Parents: []string{r.git("rev-parse", "HEAD"), strings.Repeat("2", 40)}}
	if readNets(t.Context(), r.dir, []*Commit{merge}); merge.Net != nil {
		t.Errorf("a merge that git cannot read is taken for one that changed nothing: %q", merge.Net)
	}
}

// Whoever asks gets what was asked for, in order, however many ask at once.
func TestManyAskGitAtOnce(t *testing.T) {
	r := newRepo(t)
	var names []string
	for i := range 3*catPart + 7 {
		p := fmt.Sprintf("docs/%d.md", i)
		r.write(p, fmt.Sprintf("text %d\n", i))
		names = append(names, "HEAD:"+p)
	}
	r.commit("x")
	cat, err := openCat(t.Context(), r.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.close()
	each(40, func(i int) {
		from := i * 7
		got, err := cat.get(names[from:])
		for j, o := range got {
			if string(o.data) != fmt.Sprintf("text %d\n", from+j) {
				t.Errorf("%s has the text %q", names[from+j], o.data)
				return
			}
		}
		if hashes, err2 := cat.info(names[from:]); err != nil || err2 != nil || len(got) != len(names)-from || hashes[3].hash != got[3].hash {
			t.Errorf("from %d: %d objects, %v, %v", from, len(got), err, err2)
		}
		if got, err := cat.get([]string{names[from], "HEAD:nothing", names[1]}); !errors.Is(err, errNoObject) || !strings.Contains(err.Error(), "HEAD:nothing") || len(got) != 3 || got[2].hash == "" {
			t.Errorf("one that is not there: %v, %v", got, err)
		}
	})
	if n := len(cat.all); n > cap(cat.free) {
		t.Errorf("%d gits run", n)
	}
	_ = cat.all[len(cat.all)-1].cmd.Process.Kill() // the others go on, and may answer until one notices
	each(40, func(i int) {
		got, err := cat.get(names[i:])
		if err == nil && (len(got) != len(names)-i || string(got[0].data) != fmt.Sprintf("text %d\n", i)) || err != nil && got != nil {
			t.Errorf("one git is gone: %d objects and %v", len(got), err)
		}
	})
	for range 2 * cap(cat.free) {
		if got, err := cat.get(names); err == nil || got != nil || errors.Is(err, errNoObject) {
			t.Fatalf("a git that broke off gave %d objects and %v", len(got), err)
		}
	}
}

// A program that runs for days loads a tree on each round. The git process of one that nobody has any
// more ends, and that of one in use does not.
func TestTheProcessOfATreeEndsWithIt(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(max(2, runtime.NumCPU())))
	r := newRepo(t)
	r.write("docs/streams/a/README.md", "# a\n")
	head := r.commit("x")
	load := func() (*Tree, []*exec.Cmd) {
		got, err := Load(context.Background(), Options{Root: r.dir, Rev: "HEAD"})
		if err != nil {
			t.Fatal(err)
		}
		cat, err := got.cat()
		if err != nil {
			t.Fatal(err)
		}
		one, err1 := cat.take() // which makes the next one start another
		two, err2 := cat.take()
		if err := errors.Join(err1, err2); err != nil {
			t.Fatal(err)
		}
		cat.free <- one
		cat.free <- two
		return got, []*exec.Cmd{one.cmd, two.cmd}
	}
	kept, still := load()
	var cmds []*exec.Cmd
	for range 8 {
		_, both := load()
		cmds = append(cmds, both...)
	}
	for end := time.Now().Add(20 * time.Second); len(cmds) > 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		runtime.GC()
		cmds = slices.DeleteFunc(cmds, func(c *exec.Cmd) bool { return errors.Is(c.Process.Signal(syscall.Signal(0)), os.ErrProcessDone) })
	}
	if len(cmds) > 0 {
		t.Errorf("%d processes of trees that are gone still run", len(cmds))
	}
	if cat, err := kept.cat(); err != nil || cat.all[0].cmd != still[0] || len(cat.all) != 2 {
		t.Fatalf("the tree in use has another process: %v", err)
	} else if _, err := cat.madeAt(head); err != nil {
		t.Error(err)
	}
}

// A bare repository has no working tree, where git breaks off at a path that starts with ./ and gives no answer after that.
func TestObjectsOfABareRepository(t *testing.T) {
	r := newRepo(t)
	r.write("a.md", "one\n")
	r.commit("one")
	dir := filepath.Join(t.TempDir(), "bare")
	if out, err := exec.Command("git", "clone", "-q", "--bare", r.dir, dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	cat, err := openCat(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"HEAD:./a.md", "HEAD:a.md"} {
		if got, err := cat.get([]string{name}); err != nil || string(got[0].data) != "one\n" {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if _, err := cat.get([]string{"HEAD:./b.md"}); !errors.Is(err, errNoObject) {
		t.Errorf("a file that is not there: %v", err)
	}
}
