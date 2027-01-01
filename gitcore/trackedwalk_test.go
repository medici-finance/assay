package gitcore

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/medici-finance/assay/gitcore/gittest"
)

// walkSaid is the walk's own answer, and whether it gave one or left the checkout to go-git.
func walkSaid(t *testing.T, r *Repo) (changed string, look TrackedLook, ok bool) {
	t.Helper()
	st, look, err := r.walkTracked(false)
	short, _, shortErr := r.walkTracked(true)
	if err != nil {
		return "", look, false
	}
	// The short answer is empty just when the whole one is, and it is so for every checkout here.
	if shortErr != nil || (len(short) == 0) != (len(st) == 0) {
		t.Errorf("the short look says %q (%v), the whole one %q", trackedPorcelain(short), shortErr, trackedPorcelain(st))
	}
	return trackedPorcelain(st), look, true
}

// gitListing is what git itself lists, with nothing refreshed or left out. It reads the times as
// strictly as git can.
func gitListing(t *testing.T, f *gittest.Fixture, args ...string) []string {
	t.Helper()
	out, err := f.Git(append([]string{"--no-optional-locks", "-c", "core.trustctime=true", "-c", "core.checkStat=default", "-c", "core.fsmonitor=false",
		"status", "--porcelain", "-z", "--no-renames", "--ignore-submodules=none"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}

var backdated time.Duration

// backdate makes the checkout look as if everything in it was written an hour or more before the
// index, so that no file is read only because it is as new as the index is. Each call takes another
// second: git compares whole seconds, and would leave the fractions in the index as they were.
func backdate(t *testing.T, f *gittest.Fixture) {
	t.Helper()
	backdated++
	then := time.Now().Add(-time.Hour - 2*backdated*time.Second)
	out, err := f.Git("ls-files", "-z")
	if err != nil {
		t.Fatal(err)
	}
	for p := range strings.SplitSeq(out, "\x00") {
		if fi, err := os.Lstat(filepath.Join(f.Dir, p)); p != "" && err == nil && fi.Mode().IsRegular() {
			_ = os.Chtimes(filepath.Join(f.Dir, p), then, then)
		}
	}
	_, _ = f.Git("update-index", "-q", "--refresh")
}

var trackedNames = []string{"top", "a/one", "a/two", "a/b/one", "a/b/c/one", "a.b", "a0", "B/one", "b/ONE", "c/sp ace", "c/é", "c/[x]", "c/d/e/f/g"}

// stir changes the checkout in one of the ways that leave it to the walk, mostly.
func (m treeMaker) stir() {
	p := m.pick(trackedNames)
	full := filepath.Join(m.Dir, filepath.FromSlash(p))
	tracked := func() bool { out, err := m.Git("ls-files", "--", p); return err == nil && out != "" }()
	text := func() {
		if fi, err := os.Lstat(full); err == nil && !fi.Mode().IsRegular() {
			_ = os.Remove(full)
		}
		putFile(m.t, m.Dir, p, m.pick([]string{"one\n", "two\n", "two\n", ""}))
	}
	switch m.IntN(16) {
	case 0, 1:
		text()
	case 2, 3:
		text()
		_, _ = m.Git("add", "--", p)
	case 4:
		_ = os.Remove(full)
	case 5:
		if strings.Contains(p, "/") {
			_ = os.RemoveAll(filepath.Dir(full))
		}
	case 6:
		_, _ = m.Git("rm", "-q", "-f", "--", p)
	case 7:
		_, _ = m.Git("rm", "-q", "--cached", "--", p)
	case 8:
		_ = os.Chmod(full, 0o755)
	case 9: // the same size and times, and another content
		if fi, err := os.Lstat(full); err == nil && fi.Size() == 4 && tracked {
			keepTimes(m.t, full, func() { putFile(m.t, m.Dir, p, "two\n") })
		}
	case 10:
		if os.Remove(full) == nil {
			_ = os.Symlink(m.pick([]string{"one", "two"}), full)
		}
	case 11:
		_ = os.Rename(full, filepath.Join(filepath.Dir(full), "Other"))
	case 12:
		_, _ = m.Git("update-index", m.pick([]string{"--skip-worktree", "--assume-unchanged", "--no-assume-unchanged", "--no-skip-worktree"}), "--", p)
	case 13, 14:
		putFile(m.t, m.Dir, m.pick([]string{"note", "a/note", "new/note", "B/.hidden", "c/d/build/x"}), "one\n")
	case 15:
		putFile(m.t, m.Dir, ".gitignore", m.pick([]string{"note\n", "new/\n", "*\n", "build\n"}))
	}
}

// Random checkouts: the walk says what go-git said, says "exact" only where git agrees, and never
// calls clean what git calls changed unless go-git did too.
func TestTrackedWalkAgreesWithGoGitAndGit(t *testing.T) {
	trees, walked, clean, dirty, exact, beside := 120, 0, 0, 0, 0, 0
	for seed := range trees {
		f := gittest.NewFixture(t)
		m := treeMaker{rand.New(rand.NewPCG(uint64(seed), 77)), t, f}
		for range 12 {
			putFile(t, f.Dir, trackedNames[m.IntN(len(trackedNames))], "one\n")
		}
		mustGitOutput(t, f, "add", "-A")
		mustGitOutput(t, f, "commit", "-q", "-m", "x")
		for range 5 {
			switch m.IntN(4) {
			case 0:
				_, _ = m.Git("commit", "-q", "-a", "-m", "x")
			case 1:
				_, _ = m.Git("update-index", "--index-version", m.pick([]string{"2", "3", "4"}))
			case 2:
				_, _ = m.Git("reset", "-q", "--hard")
			}
			backdate(t, f)
			for range m.IntN(4) {
				m.stir()
			}
			if m.IntN(3) == 0 {
				gittest.PlantStaleTreeNotes(t, f.Dir)
			}
			r := openRepo(t, f.Dir)
			want, wantErr := walkedPorcelain(r, true)
			got, look, ok := walkSaid(t, r)
			if !ok {
				continue
			}
			walked++
			if said(got, nil) != said(want, wantErr) {
				t.Fatalf("seed %d: the walk says\n%s\ngo-git\n%s", seed, got, said(want, wantErr))
			}
			if got == "" {
				clean++
			} else {
				dirty++
			}
			if !look.Exact {
				continue
			}
			exact++
			beside += len(look.Untracked)
			seen := map[string]bool{}
			for _, line := range gitListing(t, f, "-uall", "--ignored=matching") {
				p := strings.TrimSuffix(line[3:], "/")
				for p != "" && !slices.Contains(look.Untracked, p) {
					p = parentFolder(p)
				}
				if p == "" || line[:2] != "??" && line[:2] != "!!" {
					t.Fatalf("seed %d: git lists %q, the exact look only %q", seed, line, look.Untracked)
				}
				seen[p] = true
			}
			for _, p := range look.Untracked {
				if _, err := os.Lstat(filepath.Join(f.Dir, p)); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			}
		}
	}
	t.Logf("%d checkouts walked: %d clean, %d dirty, %d exact with %d names beside", walked, clean, dirty, exact, beside)
	if walked < 3*trees || clean < trees || dirty < trees || exact < trees/2 || beside < trees/2 {
		t.Error("the checkouts do not reach what this test is for")
	}
}

// walkFixture is a clean checkout with files in several folders, all of them settled by their times.
func walkFixture(t *testing.T) *gittest.Fixture {
	t.Helper()
	f := gittest.NewFixture(t)
	for _, p := range []string{"top", "a/one", "a/two", "a/b/three", "c/four", "c.d/five"} {
		putFile(t, f.Dir, p, p+"\n")
	}
	mustGitOutput(t, f, "add", "-A")
	mustGitOutput(t, f, "commit", "-q", "-m", "x")
	backdate(t, f)
	return f
}

// keepTimes runs change and gives the file back the times it had.
func keepTimes(t *testing.T, p string, change func()) {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	change()
	if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
}

// Each of these is a case where a look at sizes and times, or at names, could take a changed
// checkout for a clean one.
func TestTrackedWalkSpecialCases(t *testing.T) {
	run := func(args ...string) func(*testing.T, *gittest.Fixture) {
		return func(t *testing.T, f *gittest.Fixture) { mustGitOutput(t, f, args...) }
	}
	at := func(f *gittest.Fixture, p string) string { return filepath.Join(f.Dir, filepath.FromSlash(p)) }
	then := func(steps ...func(*testing.T, *gittest.Fixture)) func(*testing.T, *gittest.Fixture) {
		return func(t *testing.T, f *gittest.Fixture) {
			for _, s := range steps {
				s(t, f)
			}
		}
	}
	edit := func(p string) func(*testing.T, *gittest.Fixture) {
		return func(t *testing.T, f *gittest.Fixture) { putFile(t, f.Dir, p, "edited\n") }
	}
	for name, c := range map[string]struct {
		do      func(*testing.T, *gittest.Fixture)
		changed string // what the walk says; "?" when it leaves the answer to go-git
		exact   bool
		beside  string
		unix    bool
	}{
		"clean":                       {do: func(*testing.T, *gittest.Fixture) {}, exact: true},
		"edited":                      {do: edit("a/one"), changed: " M a/one"},
		"deleted":                     {do: func(t *testing.T, f *gittest.Fixture) { _ = os.Remove(at(f, "a/one")) }, changed: " D a/one"},
		"folder deleted":              {do: func(t *testing.T, f *gittest.Fixture) { _ = os.RemoveAll(at(f, "a")) }, changed: " D a/b/three\n D a/one\n D a/two"},
		"staged":                      {do: then(edit("a/one"), run("add", "a/one")), changed: "M  a/one"},
		"staged, edited":              {do: then(edit("a/one"), run("add", "a/one"), edit("a/one"), func(t *testing.T, f *gittest.Fixture) { putFile(t, f.Dir, "a/one", "again\n") }), changed: "MM a/one"},
		"staged, deleted":             {do: then(edit("a/b/new"), run("add", "a/b/new"), func(t *testing.T, f *gittest.Fixture) { _ = os.Remove(at(f, "a/b/new")) }), changed: "AD a/b/new"},
		"removed":                     {do: run("rm", "-q", "a/b/three"), changed: "D  a/b/three"},
		"removed from the index only": {do: run("rm", "-q", "--cached", "a/b/three"), changed: "?"},
		"staged back to what HEAD has": {do: then(edit("a/one"), run("add", "a/one"), func(t *testing.T, f *gittest.Fixture) {
			putFile(t, f.Dir, "a/one", "a/one\n")
			mustGitOutput(t, f, "add", "a/one")
			backdate(t, f)
		}), exact: true},
		"beside": {do: then(edit("note"), edit("a/b/.hidden"), edit("new/deep/file")), exact: true, beside: "a/b/.hidden new note"},
		// The size and the times are those of before: only what is written at the same time as the
		// index, or the time of the last change of any kind, gives it away.
		"edited, same size and time": {do: func(t *testing.T, f *gittest.Fixture) {
			keepTimes(t, at(f, "a/one"), func() { putFile(t, f.Dir, "a/one", "A/ONE\n") })
		}},
		"as new as the index": {do: func(t *testing.T, f *gittest.Fixture) {
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(at(f, "a/one"), later, later); err != nil {
				t.Fatal(err)
			}
			mustGitOutput(t, f, "update-index", "-q", "--refresh")
			keepTimes(t, at(f, "a/one"), func() { putFile(t, f.Dir, "a/one", "A/ONE\n") })
		}, changed: " M a/one"},
		"touched": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := os.Chtimes(at(f, "a/one"), time.Now(), time.Now()); err != nil {
				t.Fatal(err)
			}
		}},
		"made executable": {do: func(t *testing.T, f *gittest.Fixture) { _ = os.Chmod(at(f, "a/one"), 0o755) }, changed: " M a/one", unix: true},
		"executable, and the mode is not trusted": {do: then(run("config", "core.filemode", "false"),
			func(t *testing.T, f *gittest.Fixture) { _ = os.Chmod(at(f, "a/one"), 0o755) }), changed: " M a/one", unix: true},
		"file became a link to the same text": {do: func(t *testing.T, f *gittest.Fixture) {
			putFile(t, f.Dir, "elsewhere", "a/one\n")
			_ = os.Remove(at(f, "a/one"))
			_ = os.Symlink("../elsewhere", at(f, "a/one"))
		}, changed: " M a/one", unix: true},
		"link leads elsewhere": {do: func(t *testing.T, f *gittest.Fixture) {
			_ = os.Symlink("one", at(f, "a/link"))
			mustGitOutput(t, f, "add", "-A")
			mustGitOutput(t, f, "commit", "-q", "-m", "link")
			_ = os.Remove(at(f, "a/link"))
			_ = os.Symlink("two", at(f, "a/link"))
		}, changed: " M a/link", unix: true},
		// Each file is found through the link, with the content it had.
		"folder became a link": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := errors.Join(os.Rename(at(f, "a"), at(f, "moved")), os.Symlink("moved", at(f, "a"))); err != nil {
				t.Fatal(err)
			}
		}, changed: "?", unix: true},
		"folder above became a link": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := errors.Join(os.Rename(at(f, "a/b"), at(f, "b")), os.Symlink("../b", at(f, "a/b"))); err != nil {
				t.Fatal(err)
			}
		}, changed: "?", unix: true},
		"file became a folder": {do: func(t *testing.T, f *gittest.Fixture) {
			_ = os.Remove(at(f, "a/one"))
			_ = os.Mkdir(at(f, "a/one"), 0o755)
		}, changed: "?"},
		// On a disk that ignores case the old name still opens the file.
		"another spelling": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := os.Rename(at(f, "a/one"), at(f, "a/ONE")); err != nil {
				t.Fatal(err)
			}
		}, changed: " D a/one"},
		"folder with another spelling": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := os.Rename(at(f, "c"), at(f, "C")); err != nil {
				t.Fatal(err)
			}
		}, changed: " D c/four"},
		"assume-unchanged":         {do: run("update-index", "--assume-unchanged", "a/one")},
		"assume-unchanged, edited": {do: then(run("update-index", "--assume-unchanged", "a/one"), edit("a/one")), changed: " M a/one"},
		"skip-worktree":            {do: run("update-index", "--skip-worktree", "a/one")},
		"skip-worktree, edited":    {do: then(run("update-index", "--skip-worktree", "a/one"), edit("a/one"))},
		"skip-worktree, absent": {do: then(run("update-index", "--skip-worktree", "a/one"),
			func(t *testing.T, f *gittest.Fixture) { _ = os.Remove(at(f, "a/one")) })},
		"skip-worktree, edited beside it": {do: then(run("update-index", "--skip-worktree", "a/one"), edit("a/two")), changed: " M a/two"},
		"skip-worktree, its folder absent": {do: then(run("update-index", "--skip-worktree", "a/one"),
			func(t *testing.T, f *gittest.Fixture) { _ = os.RemoveAll(at(f, "a")) }), changed: "?"},
		"skip-worktree, staged":   {do: then(run("update-index", "--skip-worktree", "a/one"), edit("a/two"), run("add", "a/two")), changed: "?"},
		"sparse checkout":         {do: run("sparse-checkout", "set", "--cone", "c")},
		"sparse checkout, edited": {do: then(run("sparse-checkout", "set", "--cone", "c"), edit("c/four")), changed: " M c/four"},
		"sparse index":            {do: run("sparse-checkout", "set", "--cone", "--sparse-index", "c"), changed: "?"},
		"to be added":             {do: then(edit("a/new"), run("add", "-N", "a/new")), changed: "?"},
		"conflict": {do: func(t *testing.T, f *gittest.Fixture) {
			mustGitOutput(t, f, "checkout", "-q", "-b", "other")
			putFile(t, f.Dir, "a/one", "theirs\n")
			mustGitOutput(t, f, "commit", "-q", "-a", "-m", "theirs")
			mustGitOutput(t, f, "checkout", "-q", "-")
			putFile(t, f.Dir, "a/one", "ours\n")
			mustGitOutput(t, f, "commit", "-q", "-a", "-m", "ours")
			if _, err := f.Git("merge", "-q", "other"); err == nil {
				t.Fatal("no conflict")
			}
		}, changed: "?"},
		// A renamed file can leave a path in conflict that the index has once, and here with the
		// content that HEAD and the disk have.
		"conflict with one side": {do: func(t *testing.T, f *gittest.Fixture) {
			entry := strings.Fields(mustGitOutput(t, f, "ls-files", "-s", "a/one"))
			cmd := exec.Command("git", "update-index", "--index-info")
			cmd.Dir, cmd.Stdin = f.Dir, strings.NewReader("0 "+strings.Repeat("0", 40)+"\ta/one\n"+entry[0]+" "+entry[1]+" 2\ta/one\n")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if got := gitListing(t, f); len(got) != 1 || got[0] != "AU a/one" {
				t.Fatalf("git lists %q", got)
			}
		}, changed: "?"},
		"submodule":       {do: run("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",sub"), changed: "?"},
		".gitmodules":     {do: func(t *testing.T, f *gittest.Fixture) { putFile(t, f.Dir, ".gitmodules", "[submodule \"s\"\n") }, changed: "?"},
		"split index":     {do: then(run("update-index", "--split-index"), edit("a/one")), changed: "?"},
		"untracked cache": {do: then(run("update-index", "--force-untracked-cache"), edit("note")), exact: true, beside: "note"},
		"no checksum":     {do: then(run("config", "index.skipHash", "true"), edit("a/one"), run("add", "a/one")), changed: "?"},
		"index missing":   {do: func(t *testing.T, f *gittest.Fixture) { _ = os.Remove(at(f, ".git/index")) }, changed: "?"},
		"index cut short": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := os.Truncate(at(f, ".git/index"), 300); err != nil {
				t.Fatal(err)
			}
		}, changed: "?"},
		"index is a link": {do: func(t *testing.T, f *gittest.Fixture) {
			if err := errors.Join(os.Rename(at(f, ".git/index"), at(f, ".git/other")), os.Symlink("other", at(f, ".git/index"))); err != nil {
				t.Fatal(err)
			}
		}, changed: "?", unix: true},
		// A device name of Windows, or a spelling of .git: go-git refuses the folder or the entry.
		"refused folder": {do: then(edit("aux/x"), run("add", "-A"), run("commit", "-q", "-m", "x")), changed: "?", unix: true},
		"refused name": {do: then(edit("x"), run("-c", "core.protectNTFS=false", "-c", "core.protectHFS=false", "update-index", "--add", "--cacheinfo", "100644,"+emptyBlob.String()+",a/git~1")),
			changed: "?"},
		"nothing tracked": {do: run("rm", "-q", "-r", "--cached", "."), changed: "?"},
		"text a filter changes": {do: func(t *testing.T, f *gittest.Fixture) {
			mustGitOutput(t, f, "config", "core.autocrlf", "true")
			putFile(t, f.Dir, "a/one", "a/one\r\n") // git status finds no change, and go-git does
		}, changed: " M a/one"},
	} {
		t.Run(name, func(t *testing.T) {
			if c.unix && runtime.GOOS == "windows" {
				t.Skip("needs links, modes or names that Windows has not")
			}
			f := walkFixture(t)
			c.do(t, f)
			r := openRepo(t, f.Dir)
			want, wantErr := walkedPorcelain(r, true)
			got, look, ok := walkSaid(t, r)
			if !ok {
				got = "?"
			} else if said(got, nil) != said(want, wantErr) {
				t.Errorf("the walk says\n%s\ngo-git\n%s", got, said(want, wantErr))
			}
			if got != c.changed {
				t.Errorf("the walk says\n%s\nwant\n%s", got, c.changed)
			}
			if exact := c.exact && (runtime.GOOS == "linux" || runtime.GOOS == "darwin"); look.Exact != exact || exact && strings.Join(look.Untracked, " ") != c.beside {
				t.Errorf("exact %v with %q beside, want %v with %q", look.Exact, look.Untracked, exact, c.beside)
			}
			answer, err := r.LookTracked()
			if said(answer.Changed, err) != strings.Replace(said(want, wantErr), "| gitcore: status: ", "| ", 1) {
				t.Errorf("LookTracked: %s, want %s", said(answer.Changed, err), said(want, wantErr))
			}
			staged, err := walkedStaged(r)
			if got, gotErr := r.HasStagedChanges(); said(got, gotErr) != said(staged, err) {
				t.Errorf("staged: %s, want %s", said(got, gotErr), said(staged, err))
			}
		})
	}
}

// A file that changes while the walk runs, or an index that does, is not answered for. The walk is
// stopped at its first look at a file.
func TestTrackedWalkIndexWrittenMeanwhile(t *testing.T) {
	f := walkFixture(t)
	r := openRepo(t, f.Dir)
	orig, done := lstatTracked, false
	was := walkers
	lstatTracked, walkers = func(p string) (os.FileInfo, error) {
		if !done {
			done = true
			putFile(t, f.Dir, "c/new", "x\n")
			mustGitOutput(t, f, "add", "c/new")
		}
		return orig(p)
	}, 1
	defer func() { lstatTracked, walkers = orig, was }()
	if st, _, err := r.walkTracked(false); err == nil {
		t.Fatalf("the walk answers %q from an index that is no longer there", trackedPorcelain(st))
	}
	if got, err := r.DirtyTrackedPorcelain(); err != nil || got != "A  c/new" {
		t.Fatal(got, err)
	}
}

// An index this walk cannot read to the last byte is never half an answer.
func TestTrackedWalkDamagedIndex(t *testing.T) {
	f := walkFixture(t)
	for _, version := range []string{"2", "4"} {
		mustGitOutput(t, f, "update-index", "--index-version", version)
		raw, err := os.ReadFile(filepath.Join(f.Dir, ".git", "index"))
		if err != nil {
			t.Fatal(err)
		}
		whole := &indexFile{}
		if !whole.decode(raw) || len(whole.entries) != 7 {
			t.Fatalf("version %s: %+v", version, whole)
		}
		body := raw[:len(raw)-20]
		if !(&indexFile{}).decode(sealed(append(bytes.Clone(body), "NOTE\x00\x00\x00\x01x"...))) {
			t.Error("an extension that may be skipped is not")
		}
		if (&indexFile{}).decode(sealed(append(bytes.Clone(body), "link\x00\x00\x00\x01x"...))) {
			t.Error("an extension that may not be skipped is")
		}
		for i := range raw {
			for _, bad := range [][]byte{raw[:i], slices.Concat(raw[:i], []byte{raw[i] ^ 1}, raw[i+1:])} {
				if (&indexFile{}).decode(bad) {
					t.Fatalf("version %s: read with byte %d changed or gone", version, i)
				}
			}
			// With a checksum that fits, a changed byte may be a name or a time, but must not run over.
			for _, bit := range []byte{1, 0x40, 0xff} {
				body := bytes.Clone(raw[:len(raw)-20])
				if i < len(body) {
					body[i] ^= bit
				}
				x := &indexFile{}
				if x.decode(sealed(body)) && len(x.entries) > int(binary.BigEndian.Uint32(body[8:])) {
					t.Fatal("more entries than it says")
				}
			}
		}
	}
}

// A folder that HEAD's tree names and the store has lost is could-not-check, as it was, also when
// git's note in the index would settle the question.
func TestTrackedWalkLostFolder(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprint(shared), func(t *testing.T) {
			f := walkFixture(t)
			spoilTree(t, f, "a/b", "missing")
			r := openRepo(t, f.Dir)
			if shared {
				packs := NewPackReader(NewObjectCache())
				defer func() { _ = packs.Close() }()
				var err error
				if r, err = OpenInPass(f.Dir, &ConfigMemo{}, packs); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 { // what a failed read saw is not remembered as whole
				if got, err := r.LookTracked(); !errors.Is(err, ErrObjectStoreIncomplete) || got.Changed != "" || got.Exact {
					t.Fatal(got, err)
				}
			}
		})
	}
}

// The walk looks at each tracked file once, lists each folder once, and lists none for a caller that
// only asks whether there is a change, once there is one.
func TestTrackedWalkLooksOnce(t *testing.T) {
	f := walkFixture(t)
	putFile(t, f.Dir, "node_modules/p/x", "x\n")
	r := openRepo(t, f.Dir)
	lstat, open, was := lstatTracked, openFolder, walkers
	defer func() { lstatTracked, openFolder, walkers = lstat, open, was }()
	looks, lists := map[string]int{}, map[string]int{}
	walkers = 1
	lstatTracked = func(p string) (os.FileInfo, error) { looks[p]++; return lstat(p) }
	openFolder = func(p string) (*os.File, error) { lists[p]++; return open(p) }
	count := func(what string, counts map[string]int, want int) {
		t.Helper()
		if len(counts) != want {
			t.Errorf("%s %v, want %d", what, counts, want)
		}
		for name, n := range counts {
			if n != 1 {
				t.Errorf("%s %s %d times", what, name, n)
			}
		}
		clear(counts)
	}
	if got, err := r.DirtyTrackedPorcelain(); got != "" || err != nil {
		t.Fatal(got, err)
	}
	count("looked at", looks, 7)
	count("listed", lists, 5)
	putFile(t, f.Dir, "a/one", "edited\n")
	if got, err := r.LookUntilChanged(); got.Changed != " M a/one" || err != nil {
		t.Fatal(got, err)
	}
	count("looked at", looks, 7)
	count("listed", lists, 0)
	mustGitOutput(t, f, "add", "a/one")
	if got, err := r.LookUntilChanged(); got.Changed != "M  a/one" || err != nil {
		t.Fatal(got, err)
	}
	count("looked at", looks, 0)
	count("listed", lists, 0)
}

func sealed(body []byte) []byte {
	sum := sha1.Sum(body)
	return append(body, sum[:]...)
}

// On a disk that ignores case the folder "c" opens although the disk lists "C", and the files in it
// look as they should. They count as deleted all the same, as go-git calls them, and the look is not
// exact. This puts together what the walk finds there.
func TestTrackedWalkFolderOpensUnderAnotherSpelling(t *testing.T) {
	entry := indexEntry{name: "c/four", mode: filemode.Regular}
	w := &trackedWalk{
		idx: &indexFile{entries: []indexEntry{entry}}, names: map[string]int{"": ^0, "c": ^1, "c/four": 0},
		folders: []trackedFolder{{kept: true, listed: true, beside: []string{"C"}}, {path: "c", kept: true}},
		changed: []git.StatusCode{git.Unmodified}, inexact: []bool{false}, seen: []bool{true},
	}
	st, look, err := w.result(nil)
	if got := trackedPorcelain(st); err != nil || got != " D c/four" || look.Exact {
		t.Fatalf("%q, %+v, %v", got, look, err)
	}
	w.folders[1].listed = true // control
	if st, look, err = w.result(nil); err != nil || trackedPorcelain(st) != "" || !look.Exact {
		t.Fatalf("%q, %+v, %v", trackedPorcelain(st), look, err)
	}
}
