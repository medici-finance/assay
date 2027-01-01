package gitcore

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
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

// trackedByView is DirtyTrackedPorcelain for a checkout that the tracked-files walk leaves to go-git,
// and stagedByView is HasStagedChanges for one.
func trackedByView(r *Repo) (string, error) {
	st, err := r.status(false)
	if err != nil {
		return "", fmt.Errorf("gitcore: status: %w", err)
	}
	return trackedPorcelain(st), nil
}

func stagedByView(r *Repo) (bool, error) {
	st, err := r.status(false)
	if err != nil {
		return false, fmt.Errorf("gitcore: staged-changes: %w", err)
	}
	return anyStaged(st), nil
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
	treeNames   = []string{"a", "b", "build", "Build", "keep", "keep ", "x.log", "sp ace", "é"}
	ignoreLines = []string{"build/", "/build", "build", "*.log", "a/", "a/b/", "/a/build/", "build/*", "a/**", "**/build", "a/**/b", "**",
		"*", "[ab]", "[", "keep/ ", "# note", "", `\!a`, "b/ \\ ", "a//b", "/", "/keep/", "*/build/", "a**b",
		"build/**", "/a/**", "a/b/**", "**/b/**", "a/**/", "/**", "a/***", "a/*/**", "[!x]", "[!a]/", "/a/[!b]/", "[^b]", "keep\\ ", "keep   ", "b\\", "\\build/",
		"a/\\b/", "buil?/", "?", "é/", "a//", "//a", "build//", "\ufeffbuild/", "\ufeffa/", "keep\t", "b/\x00", "*/", "/*/", "/a", "a/*/", "BUILD/",
		"!keep", "!keep/", "!/build/keep", "!build/keep/", "!a/**/b", "!**/keep", "!/a", "!*/", "!a/*/keep", "!x.log", "!", "!/a/x.log", "!build", "!a**b", "![",
		"![!x]", "!/a/[!x]/", "!/[!b]/b/", "!\\keep", "!a/\\b/", "!/buil\\d/", "!keep\\ ", "!build/**", "!/a/**", "!a/***/keep", "!/BUILD/", "!/A/keep", "!/?/", "!/é/", "!/a//", "!//a",
		"\ufeff!/a/", "\ufeff!/build/", "!/b/\t", "!/b/ ", "!/a/b/"}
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
	switch m.IntN(25) {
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
	case 24: // go-git reads an ignore file through a link, git does not
		write(filepath.Join(full, "rules"), m.rules())
		_ = os.Symlink("rules", filepath.Join(full, ".gitignore"))
	}
}

// takenBackBelow reports whether a file inside a folder that is not entered states a "!" line above p.
func takenBackBelow(v *ignoredView, dir, p string) bool {
	for d := parentFolder(p); v.folder(d).closed; d = parentFolder(d) {
		text, _ := os.ReadFile(filepath.Join(dir, d, ".gitignore"))
		if regexp.MustCompile(`(?m)^!`).Match(text) {
			return true
		}
	}
	return false
}

// listedByGit reports whether git status -z lists p as untracked, or a repository of its own that p
// is in as untracked or changed.
func listedByGit(listing, p string) bool {
	for _, line := range strings.Split(listing, "\x00") {
		if len(line) < 4 || line[1] != '?' && line[1] != 'M' {
			continue
		}
		if name := strings.TrimSuffix(line[3:], "/"); strings.HasPrefix(p+"/", name+"/") {
			return true
		}
	}
	return false
}

// DirtyPorcelain and the two tracked answers are go-git's own. The quick answer leaves out only what
// a .gitignore inside an ignored folder takes back in, which git does not list either, and each
// folder it stays out of is one that git ignores.
func TestStatusAgreesWithGoGitWalk(t *testing.T) {
	trees, lines, closed, takenBack := 100, 0, 0, 0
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
			same := func(what, got, want string) {
				t.Helper()
				if got != want {
					t.Fatalf("seed %d, %s:\n%s\nwant\n%s", seed, what, got, want)
				}
			}
			same("tracked", said(r.DirtyTrackedPorcelain()), said(walkedPorcelain(r, true)))
			same("staged", said(r.HasStagedChanges()), said(walkedStaged(r)))
			same("tracked by view", said(trackedByView(r)), said(walkedPorcelain(r, true)))
			same("staged by view", said(stagedByView(r)), said(walkedStaged(r)))
			want, err := walkedPorcelain(r, false)
			same("all", said(r.DirtyPorcelain()), said(want, err))
			if err != nil {
				_, quickErr := r.QuickDirtyPorcelain()
				same("quick", fmt.Sprint(quickErr), strings.Replace(err.Error(), "status", "quick status", 1))
				continue
			}
			lines += strings.Count(want, "\n")
			got, gotErr := r.QuickDirtyPorcelain() // before git status, which refreshes the index

			v := viewOf(t, r)
			wt, err := r.repo.Worktree()
			if err != nil {
				t.Fatal(err)
			}
			wt.Filesystem = v
			if _, err := wt.Status(); err != nil {
				t.Fatal(err)
			}
			var shut []string
			for p, folder := range v.folders {
				if folder.closed {
					shut = append(shut, p)
				}
			}
			closed += len(shut)
			sort.Strings(shut)
			if len(shut) > 0 {
				ignored := mustGitOutput(t, f, append([]string{"-c", "core.quotepath=false", "check-ignore", "--no-index", "--"}, shut...)...)
				if want := strings.TrimSpace(strings.Join(shut, "\n")); ignored != want {
					t.Fatalf("seed %d: not entered\n%s\nignored by git\n%s", seed, want, ignored)
				}
			}
			byGit := mustGitOutput(t, f, "status", "--porcelain", "-uall", "-z")
			var kept []string
			for _, line := range strings.Split(want, "\n") {
				p := strings.TrimPrefix(line, "?? ")
				if p != line && !strings.Contains("\n"+got+"\n", "\n"+line+"\n") && !listedByGit(byGit, p) && takenBackBelow(v, f.Dir, p) {
					takenBack++
					if line = "D  " + p; !strings.Contains("\n"+got+"\n", "\n"+line+"\n") { // removed from the index only
						continue
					}
				}
				kept = append(kept, line)
			}
			same("quick", said(got, gotErr), said(strings.Join(kept, "\n"), nil))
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
	return newIgnoredView(wt.Filesystem, tracked)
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
func TestQuickStatusStaysOutOfIgnoredFolders(t *testing.T) {
	const loose = 1500
	f := gittest.NewFixture(t)
	putFile(t, f.Dir, ".gitignore", "/cache/\nmixed/\nnode_modules/\n/logs/**\n!/cache2/x\n!/.codex/rules/\n")
	putFile(t, f.Dir, "mixed/tracked", "one\n")
	putFile(t, f.Dir, "web/page", "one\n")
	mustGitOutput(t, f, "add", "-f", ".gitignore", "mixed/tracked", "web/page")
	mustGitOutput(t, f, "commit", "-q", "-m", "x")
	for i := range loose {
		for _, d := range []string{"cache", "mixed/sub", "web/node_modules/m", "logs/day", "plain"} {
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
			for _, d := range []string{"cache/", "mixed/sub/", "web/node_modules/", "logs/day/"} {
				// go-git opens the ignore files of a folder it has not matched yet
				if strings.HasPrefix(p, d) && p != d+".gitignore" {
					n++
				}
			}
		}
		return n
	}
	want, err := walkedPorcelain(r, false)
	if err != nil || below() < 4*loose {
		t.Fatalf("the full walk looked at %d ignored files: %v", below(), err)
	}
	clear(seen.paths)
	got, err := r.QuickDirtyPorcelain()
	if err != nil || got != want || strings.Count(got, "\n") != loose {
		t.Fatalf("%d lines: %v", strings.Count(got, "\n")+1, err)
	}
	if n := below(); n != 0 || len(seen.paths) > loose+100 {
		t.Errorf("looked at %d files in ignored folders, %d in all", n, len(seen.paths))
	}

	// The answer that a deletion may rest on looks at every file.
	clear(seen.paths)
	if got, err := r.DirtyPorcelain(); err != nil || got != want || below() < 4*loose {
		t.Errorf("DirtyPorcelain looked at %d files in ignored folders: %v", below(), err)
	}

	// The tracked answers look at no untracked file, ignored or not, nor does the view behind them.
	var infos atomic.Int64 // the walk looks from several goroutines
	lstat := lstatTracked
	entryInfo = func(e fs.DirEntry) (fs.FileInfo, error) { infos.Add(1); return e.Info() }
	lstatTracked = func(p string) (fs.FileInfo, error) { infos.Add(1); return lstat(p) }
	defer func() { entryInfo, lstatTracked = fs.DirEntry.Info, lstat }()
	clear(seen.paths)
	if got, err := r.DirtyTrackedPorcelain(); err != nil || got != " M mixed/tracked" {
		t.Fatal(got, err)
	}
	if staged, err := r.HasStagedChanges(); err != nil || staged {
		t.Fatal(staged, err)
	}
	if got, err := trackedByView(r); err != nil || got != " M mixed/tracked" {
		t.Fatal(got, err)
	}
	if n := infos.Load(); n > 30 || len(seen.paths) > 30 {
		t.Errorf("looked at %d entries and %d paths for a few tracked files", n, len(seen.paths))
	}
}

// Where git and go-git differ, the answers stay go-git's. The quick one is git's in a folder that is
// not entered.
func TestStatusAgainstGit(t *testing.T) {
	type answers struct{ all, quick, tracked, git string }
	same := func(s string) answers { return answers{s, s, "", s} }
	for name, c := range map[string]struct {
		files  map[string]string // written after the commit
		change func(f *gittest.Fixture)
		want   answers
	}{
		"clean": {want: same("")},
		"a tracked file changed in an ignored folder": {
			files: map[string]string{"build/tracked": "two\n", "build/other": ""},
			want:  answers{" M build/tracked", " M build/tracked", " M build/tracked", " M build/tracked"}},
		"an untracked file beside an ignored one": {
			files: map[string]string{"src/x.log": "", "src/new": ""}, want: same("?? src/new")},
		"a nested .gitignore takes a file back in": {
			files: map[string]string{"src/sub/keep.log": "", "src/sub/x.log": ""}, want: same("?? src/sub/keep.log")},
		"a deleted tracked file": {
			change: func(f *gittest.Fixture) { _ = os.Remove(filepath.Join(f.Dir, "src/file")) },
			want:   answers{" D src/file", " D src/file", " D src/file", " D src/file"}},
		// go-git's answer is wrong in the cases from here on.
		"a ! line outside the ignored folder": {
			files: map[string]string{"build/keep.txt": "", "build/deep/x": ""}, want: answers{"?? build/keep.txt", "?? build/keep.txt", "", ""}},
		"an ignore file go-git does not read, in an ignored folder": {
			files: map[string]string{"build/.gitignore": "back/\n", "build/back/x": ""}, want: answers{"?? build/back/x", "?? build/back/x", "", ""}},
		"a ! line inside the ignored folder": {
			files: map[string]string{"src/tmp/m/.gitignore": "!kept\n", "src/tmp/m/kept": ""}, want: answers{"?? src/tmp/m/kept", "", "", ""}},
		".git/info/exclude": {
			files: map[string]string{".git/info/exclude": "hidden\n", "src/hidden": ""}, want: answers{"?? src/hidden", "?? src/hidden", "", ""}},
		"core.excludesFile": {
			files: map[string]string{"src/x.global": ""}, want: answers{"?? src/x.global", "?? src/x.global", "", ""}},
		"removed from the index only": {
			change: func(f *gittest.Fixture) { mustGitOutput(t, f, "rm", "-q", "--cached", "src/file") },
			want:   answers{"?? src/file", "?? src/file", "", "D  src/file\n?? src/file"}},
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
			if got.quick, err = r.QuickDirtyPorcelain(); err != nil {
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

// git lists data/logs/notes.md in each case, and go-git finds it, as the ignore file beside it takes
// it back in. A reading of the other ignore files that is a little off has data/logs ignored as a whole.
func TestQuickStatusReadsIgnoreLinesAsGit(t *testing.T) {
	const notes = "data/logs/notes.md"
	for name, c := range map[string]struct {
		root, data string // the text of .gitignore and of data/.gitignore
		change     func(f *gittest.Fixture) error
	}{
		"/** at the end":                  {root: "data/logs/**\n"},
		"/** at the end, CRLF":            {root: "data/logs/**\r\n"},
		"/** twice":                       {root: "data/logs/**/**\n"},
		"[!x] in a ! line":                {root: "logs/\n!/data/[!x]ogs/\n"},
		"a backslash in a ! line":         {root: "logs/\n!/data/\\logs/\n"},
		"a bracket over a slash":          {root: "logs/\n!/data/log[/s]\n"},
		"spaces after a ! line":           {root: "logs/\n!/data/logs/   \n"},
		"CRLF after a ! line":             {root: "logs/\r\n!/data/logs/\r\n"},
		"a backslash in front of a space": {root: "data/logs\\ \n"},
		"two slashes at the end":          {root: "data/logs//\n"},
		"two slashes inside":              {root: "data//logs\n"},
		"two slashes in front":            {root: "//data/logs\n"},
		"*** in a ! line":                 {root: "logs/\n!/***/data/logs/\n"},
		"a zero byte in a ! line":         {root: "logs/\n!/data/logs/\x00x\n"},
		"a byte order mark and a ! line":  {root: "logs/\n", data: "\ufeff!logs/\n"},
		"a line too long for go-git":      {root: "logs/\n", data: "#" + strings.Repeat("x", 70_000) + "\n!logs/\n"},
		"other case, which git may ignore": {root: "logs/\n!/Data/Logs/\n", change: func(f *gittest.Fixture) error {
			_, err := f.Git("config", "core.ignorecase", "true")
			return err
		}},
		"an ignore file that is a link": {change: func(f *gittest.Fixture) error { // git does not follow it
			if err := os.WriteFile(filepath.Join(f.Dir, "rules"), []byte("logs/\n"), 0o644); err != nil {
				return err
			}
			_ = os.Remove(filepath.Join(f.Dir, ".gitignore"))
			return os.Symlink("rules", filepath.Join(f.Dir, ".gitignore"))
		}},
		"an ignore file that is only in the index": {root: "logs/\n", data: "!logs/\n", change: func(f *gittest.Fixture) error {
			if _, err := f.Git("add", "data/.gitignore"); err != nil {
				return err
			}
			if _, err := f.Git("update-index", "--skip-worktree", "data/.gitignore"); err != nil {
				return err
			}
			return os.Remove(filepath.Join(f.Dir, "data/.gitignore"))
		}},
		"in a repository of its own": {root: "logs/\n", change: func(f *gittest.Fixture) error { // git lists that one
			_, err := f.Git("init", "-q", "data")
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := gittest.NewFixture(t)
			putFile(t, f.Dir, ".gitignore", c.root)
			putFile(t, f.Dir, "data/.gitignore", c.data)
			putFile(t, f.Dir, "data/logs/.gitignore", "!notes.md\n")
			putFile(t, f.Dir, notes, "only copy\n")
			if c.change != nil {
				if err := c.change(f); err != nil {
					if runtime.GOOS == "windows" {
						t.Skip(err)
					}
					t.Fatal(err)
				}
			}
			if byGit := mustGitOutput(t, f, "status", "--porcelain", "-uall", "-z"); !listedByGit(byGit, notes) {
				t.Errorf("git does not list it: %q", byGit)
			}
			r := openRepo(t, f.Dir)
			for what, read := range map[string]func() (string, error){"all": r.DirtyPorcelain, "quick": r.QuickDirtyPorcelain} {
				if got, err := read(); err != nil || !strings.Contains(got+"\n", "?? "+notes+"\n") {
					t.Errorf("%s: %s", what, said(got, err))
				}
			}
		})
	}
}

// DirtyTrackedPorcelain and HasStagedChanges ask about tracked files only, and every one of those is
// looked at. So a checkout with a change in them is always still dirty, whatever the ignore files say
// and whatever lies beside it. A file that is only removed from the index is the one case that hangs
// on an ignore file, as it did: go-git calls it "D" where it is ignored and "??" where it is not.
func TestStatusTrackedChangeIsAlwaysStillDirty(t *testing.T) {
	change := map[string]struct {
		do     func(t *testing.T, f *gittest.Fixture)
		staged bool
	}{
		"changed": {func(t *testing.T, f *gittest.Fixture) { putFile(t, f.Dir, "data/logs/kept", "two\n") }, false},
		"deleted": {func(t *testing.T, f *gittest.Fixture) { _ = os.Remove(filepath.Join(f.Dir, "data/logs/kept")) }, false},
		"replaced": {func(t *testing.T, f *gittest.Fixture) {
			_ = os.Remove(filepath.Join(f.Dir, "data/logs/kept"))
			putFile(t, f.Dir, "data/logs/kept/new", "one\n")
		}, false},
		"staged": {func(t *testing.T, f *gittest.Fixture) {
			putFile(t, f.Dir, "data/logs/kept", "two\n")
			mustGitOutput(t, f, "add", "-f", "data/logs/kept")
		}, true},
		"added": {func(t *testing.T, f *gittest.Fixture) {
			putFile(t, f.Dir, "data/logs/new", "one\n")
			mustGitOutput(t, f, "add", "-f", "data/logs/new")
		}, true},
		// The file is still there: only the untracked ignore file keeps it from being a "??".
		"removed from the index only": {func(t *testing.T, f *gittest.Fixture) { mustGitOutput(t, f, "rm", "-q", "--cached", "data/logs/kept") }, true},
	}
	for what, c := range change {
		for _, rules := range []string{"data/logs/**\n", "data/\n", "/data/logs/\n!/other/x\n", "*\n", "kept\n"} {
			for _, at := range []string{".gitignore", "data/.gitignore", "data/logs/.gitignore"} {
				f := gittest.NewFixture(t)
				putFile(t, f.Dir, "data/logs/kept", "one\n")
				mustGitOutput(t, f, "add", "data")
				mustGitOutput(t, f, "commit", "-q", "-m", "x")
				putFile(t, f.Dir, at, rules)
				putFile(t, f.Dir, "data/logs/beside", "")
				c.do(t, f)
				r := openRepo(t, f.Dir)
				name := fmt.Sprintf("%s, %q in %s", what, rules, at)
				want, err := walkedPorcelain(r, true)
				if got, gotErr := r.DirtyTrackedPorcelain(); said(got, gotErr) != said(want, err) || got == "" && !strings.HasPrefix(what, "removed") {
					t.Errorf("%s: %s, want %s", name, said(got, gotErr), said(want, err))
				}
				if got, gotErr := trackedByView(r); said(got, gotErr) != said(want, err) {
					t.Errorf("%s: by view %s, want %s", name, said(got, gotErr), said(want, err))
				}
				stagedWant, err := walkedStaged(r)
				if got, gotErr := stagedByView(r); said(got, gotErr) != said(stagedWant, err) {
					t.Errorf("%s: staged by view %s, want %s", name, said(got, gotErr), said(stagedWant, err))
				}
				if got, gotErr := r.HasStagedChanges(); said(got, gotErr) != said(stagedWant, err) || got != c.staged && !strings.HasPrefix(what, "removed") {
					t.Errorf("%s: staged %s, want %s", name, said(got, gotErr), said(stagedWant, err))
				}
			}
		}
	}
}

// A folder that is looked at and cannot be read is an error, never a clean checkout.
func TestStatusUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that its owner cannot read")
	}
	for _, c := range []struct {
		folder       string
		mode         fs.FileMode
		quick, small bool // whether QuickDirtyPorcelain, and the two tracked answers, fail; DirtyPorcelain always does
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
			if got, err := r.DirtyPorcelain(); said(got, err) != said(want, wantErr) {
				t.Errorf("%s, want %s", said(got, err), said(want, wantErr))
			}
			if got, err := r.QuickDirtyPorcelain(); (err != nil) != c.quick || got != "" {
				t.Error("quick:", got, err)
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
			if got, err := r.QuickDirtyPorcelain(); err == nil || got != "" {
				t.Error("quick:", got, err)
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
	quick, err4 := r.QuickDirtyPorcelain()
	tracked, err2 := r.DirtyTrackedPorcelain()
	staged, err3 := r.HasStagedChanges()
	if all != "?? new" || quick != all || tracked != "" || staged || !slices.Equal([]error{err1, err2, err3, err4}, make([]error, 4)) {
		t.Error(all, quick, tracked, staged, err1, err2, err3, err4)
	}
}
