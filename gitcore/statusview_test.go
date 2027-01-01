package gitcore

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// The three answers as they were read before statusview.go: go-git's walk of every file.

func walkedStatus(r *Repo) (git.Status, error) {
	if err := r.headTreeComplete(); err != nil {
		return nil, err
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return nil, err
	}
	return wt.Status()
}

func walkedPorcelain(r *Repo, trackedOnly bool) (string, error) {
	st, err := walkedStatus(r)
	if err != nil {
		return "", fmt.Errorf("gitcore: status: %w", err)
	}
	type row struct{ path, line string }
	var rows []row
	for path, fs := range st {
		if trackedOnly && fs.Staging == git.Untracked && fs.Worktree == git.Untracked {
			continue
		}
		disp := path
		if fs.Staging == git.Renamed && fs.Extra != "" {
			disp = fs.Extra + " -> " + path
		}
		rows = append(rows, row{path, fmt.Sprintf("%c%c %s", fs.Staging, fs.Worktree, disp)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].path < rows[j].path })
	var b strings.Builder
	for _, rr := range rows {
		b.WriteString(rr.line + "\n")
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func walkedStaged(r *Repo) (bool, error) {
	st, err := walkedStatus(r)
	if err != nil {
		return false, fmt.Errorf("gitcore: staged-changes: %w", err)
	}
	for _, fs := range st {
		if fs.Staging != git.Unmodified && fs.Staging != git.Untracked {
			return true, nil
		}
	}
	return false, nil
}

func openRepo(t *testing.T, dir string) *Repo {
	t.Helper()
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func putFile(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func said(v any, err error) string { return fmt.Sprintf("%v | %v", v, err) }

var (
	treeNames   = []string{"a", "b", "build", "Build", "keep", "x.log", "sp ace", "é"}
	ignoreLines = []string{"build/", "/build", "build", "*.log", "a/", "a/b/", "/a/build/", "build/*", "a/**", "**/build", "a/**/b", "**",
		"*", "[ab]", "[", "keep/ ", "# note", "", `\!a`, "b/ \\ ", "a//b", "/", "/keep/", "*/build/", "a**b",
		"!keep", "!keep/", "!/build/keep", "!build/keep/", "!a/**/b", "!**/keep", "!/a", "!*/", "!a/*/keep", "!x.log", "!", "!/a/x.log", "!build", "!a**b", "!["}
)

// treeMaker makes and changes one random checkout.
type treeMaker struct {
	*rand.Rand
	t *testing.T
	*gittest.Fixture
}

func (m treeMaker) pick(from []string) string { return from[m.IntN(len(from))] }

func (m treeMaker) path() string {
	p := m.pick(treeNames)
	for m.IntN(3) > 0 && strings.Count(p, "/") < 4 {
		p += "/" + m.pick(treeNames)
	}
	return p
}

func (m treeMaker) rules() string {
	var b strings.Builder
	for range 1 + m.IntN(4) {
		b.WriteString(m.pick(ignoreLines) + m.pick([]string{"\n", "\n", "\r\n"}))
	}
	return b.String()
}

// change does one random thing to the checkout. What cannot be done where it is tried is skipped.
func (m treeMaker) change() {
	p := m.path()
	full := filepath.Join(m.Dir, filepath.FromSlash(p))
	write := func(name, text string) {
		_ = os.MkdirAll(filepath.Dir(name), 0o755)
		_ = os.WriteFile(name, []byte(text), 0o644)
	}
	switch m.IntN(24) {
	case 0, 1, 2, 3, 4, 5:
		write(full, m.pick([]string{"one\n", "two\n", "one\r\n", ""}))
	case 6, 7:
		write(filepath.Join(full, ".gitignore"), m.rules())
	case 8:
		write(filepath.Join(m.Dir, ".gitignore"), m.rules())
	case 9:
		write(filepath.Join(m.Dir, ".git/info/exclude"), m.rules())
	case 10:
		_ = os.RemoveAll(full)
	case 11:
		_ = os.Chmod(full, 0o755)
	case 12:
		if os.Remove(full) == nil {
			_ = os.Symlink(m.pick(treeNames), full)
		}
	case 13, 14, 15, 16:
		_, _ = m.Git("add", "-f", "--", p)
	case 17:
		_, _ = m.Git("rm", "-r", "-q", "--cached", "--", p)
	case 18:
		_, _ = m.Git("update-index", "--skip-worktree", "--", p)
	case 19:
		if os.MkdirAll(full, 0o755) == nil {
			_, _ = m.Git("init", "-q", full)
		}
	case 20:
		_, _ = m.Git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+","+p)
		if m.IntN(2) == 0 {
			write(filepath.Join(m.Dir, ".gitmodules"), "[submodule \"s\"]\n\tpath = "+p+"\n\turl = ../s\n")
		}
	case 21:
		_, _ = m.Git("config", m.pick([]string{"core.autocrlf", "core.filemode", "core.ignorecase"}), "true")
	case 22, 23: // often inside a folder that a file further up ignores
		name := m.pick(treeNames)
		write(filepath.Join(full, ".gitignore"), "!"+name+"\n")
		write(filepath.Join(full, name), "one\n")
	}
}

// takenBackBelow reports whether a file inside a folder that is not entered states a "!" line above p.
func takenBackBelow(v *ignoredView, dir, p string) bool {
	for d := parentFolder(p); v.folder(d).closed; d = parentFolder(d) {
		text, _ := os.ReadFile(filepath.Join(dir, d, ".gitignore"))
		if strings.HasPrefix(string(text), "!") || strings.Contains(string(text), "\n!") {
			return true
		}
	}
	return false
}

// The answer is go-git's own, but for what a .gitignore inside an ignored folder takes back in:
// git does not list that, and nothing outside the folder tells that it is there.
func TestStatusAgreesWithGoGitWalk(t *testing.T) {
	trees, lines, closed, takenBack := 60, 0, 0, 0
	for seed := range trees {
		f := gittest.NewFixture(t)
		m := treeMaker{rand.New(rand.NewPCG(uint64(seed), 10501)), t, f}
		for range 4 {
			for range 9 {
				m.change()
			}
			if m.IntN(2) == 0 {
				_, _ = m.Git("commit", "-q", "-m", "x")
			}
			r := openRepo(t, f.Dir)
			for _, trackedOnly := range []bool{false, true} {
				want, wantErr := walkedPorcelain(r, trackedOnly)
				got, gotErr := r.DirtyPorcelain()
				if trackedOnly {
					got, gotErr = r.DirtyTrackedPorcelain()
				}
				lines += strings.Count(want, "\n")
				if !trackedOnly && wantErr == nil && gotErr == nil && got != want {
					v := viewOf(t, r)
					byGit := mustGitOutput(t, f, "-c", "core.quotepath=false", "status", "--porcelain", "-uall")
					var kept []string
					for _, line := range strings.Split(want, "\n") {
						p := strings.TrimPrefix(line, "?? ")
						if p != line && !strings.Contains(byGit, p+"\n") && takenBackBelow(v, f.Dir, p) {
							takenBack++
							continue
						}
						kept = append(kept, line)
					}
					want = strings.Join(kept, "\n")
				}
				if said(got, gotErr) != said(want, wantErr) {
					t.Fatalf("seed %d, tracked only %v:\n%s\nwant\n%s", seed, trackedOnly, said(got, gotErr), said(want, wantErr))
				}
			}
			want, wantErr := walkedStaged(r)
			if got, gotErr := r.HasStagedChanges(); said(got, gotErr) != said(want, wantErr) {
				t.Fatalf("seed %d, staged: %s, want %s", seed, said(got, gotErr), said(want, wantErr))
			}
			v := viewOf(t, r)
			_ = filepath.WalkDir(f.Dir, func(p string, d fs.DirEntry, _ error) error {
				rel, _ := filepath.Rel(f.Dir, p)
				if d.IsDir() && d.Name() == ".git" {
					return filepath.SkipDir
				}
				if d.IsDir() && v.folder(viewPath(rel)).closed {
					closed++
				}
				return nil
			})
		}
	}
	t.Logf("%d trees, %d lines, %d folders not entered, %d lines taken back in from inside one", trees, lines, closed, takenBack)
	if lines < trees || closed < trees || takenBack == 0 {
		t.Error("the trees do not reach what this test is for")
	}
}

func viewOf(t *testing.T, r *Repo) *ignoredView {
	t.Helper()
	wt, err := r.repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	idx, err := r.repo.Storer.Index()
	if err != nil {
		t.Fatal(err)
	}
	tracked := pathSet{"": true}
	for _, e := range idx.Entries {
		tracked.add(e.Name)
	}
	return &ignoredView{Filesystem: wt.Filesystem, tracked: tracked, folders: map[string]*ignoreFolder{}}
}

// lookedAt records each path that is listed, opened or looked up on the disk.
type lookedAt struct {
	billy.Filesystem
	paths map[string]bool
}

func (l lookedAt) ReadDir(p string) ([]os.FileInfo, error) {
	infos, err := l.Filesystem.ReadDir(p)
	for _, fi := range infos {
		l.paths[viewPath(p+"/"+fi.Name())] = true
	}
	return infos, err
}

func (l lookedAt) Open(p string) (billy.File, error) {
	l.paths[viewPath(p)] = true
	return l.Filesystem.Open(p)
}

func (l lookedAt) Lstat(p string) (os.FileInfo, error) {
	l.paths[viewPath(p)] = true
	return l.Filesystem.Lstat(p)
}

// regression: #10501
func TestStatusStaysOutOfIgnoredFolders(t *testing.T) {
	const loose = 1500
	f := gittest.NewFixture(t)
	putFile(t, f.Dir, ".gitignore", "/cache/\nmixed/\nnode_modules/\n!/cache2/x\n!/.codex/rules/\n")
	putFile(t, f.Dir, "mixed/tracked", "one\n")
	putFile(t, f.Dir, "web/page", "one\n")
	mustGitOutput(t, f, "add", "-f", ".gitignore", "mixed/tracked", "web/page")
	mustGitOutput(t, f, "commit", "-q", "-m", "x")
	for i := range loose {
		for _, d := range []string{"cache", "mixed/sub", "web/node_modules/m", "plain"} {
			putFile(t, f.Dir, fmt.Sprintf("%s/%d/f%d", d, i%7, i), "")
		}
	}
	putFile(t, f.Dir, "mixed/tracked", "two\n")
	r := openRepo(t, f.Dir)
	wt, err := r.repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	seen := lookedAt{wt.Filesystem, map[string]bool{}}
	if r.repo, err = git.Open(r.repo.Storer, seen); err != nil {
		t.Fatal(err)
	}
	below := func() (n int) {
		for p := range seen.paths {
			for _, d := range []string{"cache/", "mixed/sub/", "web/node_modules/"} {
				// go-git opens the ignore files of a folder it has not matched yet
				if strings.HasPrefix(p, d) && p != d+".gitignore" {
					n++
				}
			}
		}
		return n
	}
	want, err := walkedPorcelain(r, false)
	if err != nil || below() < 3*loose {
		t.Fatalf("the full walk looked at %d ignored files: %v", below(), err)
	}
	clear(seen.paths)
	got, err := r.DirtyPorcelain()
	if err != nil || got != want || strings.Count(got, "\n") != loose {
		t.Fatalf("%d lines: %v", strings.Count(got, "\n")+1, err)
	}
	if n := below(); n != 0 || len(seen.paths) > loose+100 {
		t.Errorf("looked at %d files in ignored folders, %d in all", n, len(seen.paths))
	}

	// The tracked answers look at no untracked file, ignored or not.
	infos := 0
	entryInfo = func(e fs.DirEntry) (fs.FileInfo, error) { infos++; return e.Info() }
	defer func() { entryInfo = fs.DirEntry.Info }()
	clear(seen.paths)
	if got, err := r.DirtyTrackedPorcelain(); err != nil || got != " M mixed/tracked" {
		t.Fatal(got, err)
	}
	if staged, err := r.HasStagedChanges(); err != nil || staged {
		t.Fatal(staged, err)
	}
	if infos > 30 || len(seen.paths) > 30 {
		t.Errorf("looked at %d entries and %d paths for a few tracked files", infos, len(seen.paths))
	}
}

// Where git and go-git differ, the answer stays go-git's, save in a folder that is not entered.
func TestStatusAgainstGit(t *testing.T) {
	type answers struct{ all, tracked, git string }
	same := func(s string) answers { return answers{s, "", s} }
	for name, c := range map[string]struct {
		files  map[string]string // written after the commit
		change func(f *gittest.Fixture)
		want   answers
	}{
		"clean": {want: same("")},
		"a tracked file changed in an ignored folder": {
			files: map[string]string{"build/tracked": "two\n", "build/other": ""},
			want:  answers{" M build/tracked", " M build/tracked", " M build/tracked"}},
		"an untracked file beside an ignored one": {
			files: map[string]string{"src/x.log": "", "src/new": ""}, want: same("?? src/new")},
		"a nested .gitignore takes a file back in": {
			files: map[string]string{"src/sub/keep.log": "", "src/sub/x.log": ""}, want: same("?? src/sub/keep.log")},
		"a deleted tracked file": {
			change: func(f *gittest.Fixture) { _ = os.Remove(filepath.Join(f.Dir, "src/file")) },
			want:   answers{" D src/file", " D src/file", " D src/file"}},
		// go-git's answer is wrong in the cases from here on.
		"a ! line outside the ignored folder": { // kept
			files: map[string]string{"build/keep.txt": "", "build/deep/x": ""}, want: answers{"?? build/keep.txt", "", ""}},
		"an ignore file go-git does not read, in an ignored folder": { // kept
			files: map[string]string{"build/.gitignore": "back/\n", "build/back/x": ""}, want: answers{"?? build/back/x", "", ""}},
		"a ! line inside the ignored folder": { // git's: go-git says "?? src/tmp/m/kept"
			files: map[string]string{"src/tmp/m/.gitignore": "!kept\n", "src/tmp/m/kept": ""}, want: same("")},
		".git/info/exclude": { // kept
			files: map[string]string{".git/info/exclude": "hidden\n", "src/hidden": ""}, want: answers{"?? src/hidden", "", ""}},
		"core.excludesFile": { // kept
			files: map[string]string{"src/x.global": ""}, want: answers{"?? src/x.global", "", ""}},
		"removed from the index only": { // kept
			change: func(f *gittest.Fixture) { mustGitOutput(t, f, "rm", "-q", "--cached", "src/file") },
			want:   answers{"?? src/file", "", "D  src/file\n?? src/file"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := gittest.NewFixture(t)
			putFile(t, f.Dir, ".gitignore", "build/\n!/build/keep.txt\n!/build/back/\n*.log\ntmp/\n")
			putFile(t, f.Dir, "src/sub/.gitignore", "!keep.log\n")
			putFile(t, f.Dir, "src/file", "one\n")
			putFile(t, f.Dir, "build/tracked", "one\n")
			global := filepath.Join(t.TempDir(), "global")
			if err := os.WriteFile(global, []byte("*.global\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			mustGitOutput(t, f, "config", "core.excludesFile", global)
			mustGitOutput(t, f, "add", "-f", ".gitignore", "src", "build/tracked")
			mustGitOutput(t, f, "commit", "-q", "-m", "x")
			for p, text := range c.files {
				putFile(t, f.Dir, p, text)
			}
			if c.change != nil {
				c.change(f)
			}
			r := openRepo(t, f.Dir)
			got := answers{}
			var err error
			if got.all, err = r.DirtyPorcelain(); err != nil {
				t.Fatal(err)
			}
			if got.tracked, err = r.DirtyTrackedPorcelain(); err != nil {
				t.Fatal(err)
			}
			out, err := f.Git("status", "--porcelain")
			if err != nil {
				t.Fatal(err)
			}
			got.git = strings.TrimRight(out, "\n")
			if strings.TrimSpace(got.git) == strings.TrimSpace(c.want.git) { // the fixture may trim its output
				got.git = c.want.git
			}
			if got != c.want {
				t.Errorf("%+v\nwant %+v", got, c.want)
			}
		})
	}
}

// A folder that is looked at and cannot be read is an error, never a clean checkout.
func TestStatusUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that its owner cannot read")
	}
	for _, c := range []struct {
		folder     string
		mode       fs.FileMode
		all, small bool // whether DirtyPorcelain, and the two tracked answers, fail
	}{
		{"src", 0, true, true}, {"src", 0o400, true, true}, {"new", 0, true, false},
		{"build", 0, true, false}, {"build/deep", 0, false, false},
	} {
		t.Run(fmt.Sprintf("%s %o", c.folder, c.mode), func(t *testing.T) {
			f := gittest.NewFixture(t)
			putFile(t, f.Dir, ".gitignore", "build/\n")
			putFile(t, f.Dir, "src/file", "one\n")
			mustGitOutput(t, f, "add", ".gitignore", "src")
			mustGitOutput(t, f, "commit", "-q", "-m", "x")
			putFile(t, f.Dir, c.folder+"/file", "one\n")
			p := filepath.Join(f.Dir, c.folder)
			if err := os.Chmod(p, c.mode); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Chmod(p, 0o755) }()
			r := openRepo(t, f.Dir)
			want, wantErr := walkedPorcelain(r, false)
			if wantErr == nil {
				t.Fatal("the full walk reads it", want)
			}
			got, err := r.DirtyPorcelain()
			if (err != nil) != c.all || c.all && said(got, err) != said(want, wantErr) {
				t.Errorf("%s, want %s", said(got, err), said(want, wantErr))
			}
			if got, err := r.DirtyTrackedPorcelain(); (err != nil) != c.small || c.small && said(got, err) != said(want, wantErr) {
				t.Error("tracked:", got, err)
			}
			if got, err := r.HasStagedChanges(); (err != nil) != c.small || got {
				t.Error("staged:", got, err)
			}
		})
	}
}

// go-git refuses to read a folder with a control character in its name. So do the two views.
func TestStatusRefusedFolderName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such name")
	}
	for name, c := range map[string]struct {
		folder string
		add    bool
		small  bool // whether the tracked answers fail too
	}{
		"tracked": {"a\tb", true, true}, "untracked": {"a\tb", false, false}, "ignored": {"no\tentry", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := gittest.NewFixture(t)
			putFile(t, f.Dir, ".gitignore", "no*/\n")
			putFile(t, f.Dir, c.folder+"/x", "")
			mustGitOutput(t, f, "add", ".gitignore")
			if c.add {
				mustGitOutput(t, f, "add", c.folder)
			}
			r := openRepo(t, f.Dir)
			want, wantErr := walkedPorcelain(r, false)
			if got, err := r.DirtyPorcelain(); wantErr == nil || said(got, err) != said(want, wantErr) {
				t.Errorf("%s, want %s", said(got, err), said(want, wantErr))
			}
			if got, err := r.DirtyTrackedPorcelain(); (err != nil) != c.small || c.small && said(got, err) != said(want, wantErr) {
				t.Error("tracked:", got, err)
			}
		})
	}
}

// A socket is no file to go-git, and a checkout without a commit has no HEAD to read.
func TestStatusSocketAndNoCommit(t *testing.T) {
	dir := t.TempDir()
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}
	putFile(t, dir, "new", "one\n")
	if l, err := net.Listen("unix", filepath.Join(dir, "s")); err == nil {
		defer func() { _ = l.Close() }()
	}
	r := openRepo(t, dir)
	all, err1 := r.DirtyPorcelain()
	tracked, err2 := r.DirtyTrackedPorcelain()
	staged, err3 := r.HasStagedChanges()
	if all != "?? new" || tracked != "" || staged || !slices.Equal([]error{err1, err2, err3}, make([]error, 3)) {
		t.Error(all, tracked, staged, err1, err2, err3)
	}
}
