package gitx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/testprog"
)

var at = time.Unix(1700000000, 0)

const absent = "1111111111111111111111111111111111111111"

func newRepo(t *testing.T) Repo {
	t.Helper()
	r, err := Init(t.Context(), filepath.Join(t.TempDir(), "sub", "r.git"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// tree makes a commit of these files ("mode path") with the path as content.
func (r Repo) tree(t *testing.T, parents []string, files ...string) string {
	t.Helper()
	var list strings.Builder
	for _, f := range files {
		mode, path, _ := strings.Cut(f, " ")
		kind, id := "commit", absent
		if mode != "160000" {
			var err error
			if id, err = r.feed(t.Context(), nil, path, "hash-object", "-w", "--stdin"); err != nil {
				t.Fatal(err)
			}
			kind = "blob"
		}
		list.WriteString(mode + " " + kind + " " + id + "\t" + path + "\x00")
	}
	tree, err := r.feed(t.Context(), nil, list.String(), "mktree", "-z")
	if err != nil {
		t.Fatal(err)
	}
	sha, err := r.commitTree(t.Context(), tree, parents, "t", "t@localhost", "m", at)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

// A name may begin or end with a space, also the first and the last of a list.
func TestNamesWithSpacesAtTheirEnds(t *testing.T) {
	r, ctx := newRepo(t), t.Context()
	base := r.tree(t, nil, "100644 a")
	head := r.tree(t, []string{base}, "120000  first", "100644 a", "120000 last ")
	got, err := r.Changed(ctx, base, head)
	if want := []string{" first", "last "}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("changed: %q %v", got, err)
	}
	if l, err := r.Existing(ctx, head, got); err != nil || !slices.Equal(l, got) {
		t.Errorf("there: %q %v", l, err)
	}
	if at, err := r.Entries(ctx, head, got); err != nil || len(at) != 2 || !strings.HasPrefix(at[" first"], "120000 blob ") || !strings.HasPrefix(at["last "], "120000 blob ") {
		t.Errorf("entries: %q %v", at, err)
	}
}

// A job brings its own change to main and nothing else: not what was taken off main after the job began. The commit has the same id
// each time, so a landing that was cut off can be told from another one.
func TestMergeBringsOnlyTheChange(t *testing.T) {
	r, ctx := newRepo(t), t.Context()
	old := r.tree(t, nil, "100644 a")
	base := r.tree(t, []string{old}, "100644 a", "100644 removed")
	head := r.tree(t, []string{base}, "100644 a", "100644 job", "100644 removed")
	sha, err := r.Merge(ctx, old, head, "land\n\nFleet-Job: 7", at)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.Existing(ctx, sha, []string{"a", "removed", "job"}); err != nil || !slices.Equal(got, []string{"a", "job"}) {
		t.Errorf("the merge has %q %v", got, err)
	}
	if p, err := r.Parents(ctx, sha); err != nil || !slices.Equal(p, []string{old, head}) {
		t.Errorf("its parents: %q %v", p, err)
	}
	raw, err := r.git(ctx, nil, "cat-file", "commit", sha)
	const who = " Assay fleet <fleet@localhost> 1700000000 +0000\n"
	if _, rest, _ := strings.Cut(raw, "\nauthor"); err != nil || rest != who+"committer"+who+"\nland\n\nFleet-Job: 7" {
		t.Errorf("%q %v", raw, err)
	}

	other := r.tree(t, []string{base}, "100644 a", "100755 removed")
	gone := r.tree(t, []string{base}, "100644 a")
	if _, err := r.Merge(ctx, other, gone, "m", at); !errors.Is(err, ErrConflict) {
		t.Errorf("a file removed here and changed there: %v", err)
	}
	for _, p := range [][2]string{{old, absent}, {absent, head}} {
		if _, err := r.Merge(ctx, p[0], p[1], "m", at); err == nil || errors.Is(err, ErrConflict) {
			t.Errorf("an absent commit is no conflict, which would build the job again: %v", err)
		}
	}
}

// "Not there" and "could not look" are different answers: the first one lets a job go on.
func TestQuestionsAboutCommits(t *testing.T) {
	r, ctx := newRepo(t), t.Context()
	one := r.tree(t, nil, "100644 a", "100644 same", "120000 link", "160000 module")
	two := r.tree(t, []string{one}, "100644 a", "120000 link", "160000 module")
	if ok, err := r.Contains(ctx, two, one); !ok || err != nil {
		t.Error("its parent:", ok, err)
	}
	if ok, err := r.Contains(ctx, one, two); ok || err != nil {
		t.Error("its child:", ok, err)
	}
	hollow, err := r.feed(ctx, nil, "tree "+absent+"\nauthor t <t> 1 +0000\ncommitter t <t> 1 +0000\n\nm", "hash-object", "-w", "-t", "commit", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Has(ctx, one) || r.Has(ctx, absent) || r.Has(ctx, hollow) {
		t.Error("Has is wrong for a whole, an absent or a hollow commit")
	}
	if p, err := r.Parents(ctx, one); len(p) != 0 || err != nil {
		t.Error(p, err)
	}
	if got, err := r.Changed(ctx, one, one); got != nil || err != nil {
		t.Errorf("%q %v", got, err)
	}
	at, err := r.Entries(ctx, one, []string{"a", "link", "module", "none"})
	if err != nil || len(at) != 3 || !strings.HasPrefix(at["a"], "100644 blob ") || !strings.HasPrefix(at["link"], "120000 blob ") || !strings.HasPrefix(at["module"], "160000 commit ") {
		t.Errorf("entries: %q %v", at, err)
	}
	for name, ask := range map[string]func() error{
		"Contains": func() error { _, err := r.Contains(ctx, one, absent); return err },
		"Parents":  func() error { _, err := r.Parents(ctx, absent); return err },
		"Changed":  func() error { _, err := r.Changed(ctx, one, absent); return err },
		"Existing": func() error { _, err := r.Existing(ctx, absent, nil); return err },
		"Links":    func() error { _, err := r.Entries(ctx, absent, nil); return err },
		"Trailers": func() error { _, err := r.Trailers(ctx, "", absent, "Brief"); return err },
		"Both":     func() error { _, err := r.Both(ctx, absent, "Brief", "Fleet-Job"); return err },
		"Tag":      func() error { _, _, err := r.Tag(ctx, one); return err },
	} {
		if err := ask(); err == nil || !strings.Contains(err.Error(), "fatal: ") && !strings.Contains(err.Error(), "error: ") {
			t.Errorf("%s of what is not there: %v", name, err)
		}
	}
	for s, want := range map[string]bool{one: true, one[:39]: false, one + "a": false, strings.ToUpper(absent[:39] + "a"): false, "-" + one[1:]: false, one + "\n": false} {
		if IsSHA(s) != want {
			t.Errorf("IsSHA(%q) = %v", s, !want)
		}
	}
}

// What a worker sends is taken only whole and sound, and only the one commit it may name.
func TestUnbundle(t *testing.T) {
	from, r, ctx := newRepo(t), newRepo(t), t.Context()
	t.Setenv("TMPDIR", t.TempDir())
	bundle := func(ref, sha string, not ...string) []byte {
		file := filepath.Join(t.TempDir(), "b")
		if err := from.SetRef(ctx, ref, sha); err != nil {
			t.Fatal(err)
		}
		if _, err := from.git(ctx, nil, append([]string{"bundle", "create", "-q", file, ref}, not...)...); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	good := from.tree(t, nil, "100644 a")
	b := bundle("refs/heads/result", good)
	if got, err := r.Unbundle(ctx, b, "refs/fleet/7"); got != good || err != nil {
		t.Fatal(got, err)
	}
	if got, _ := r.git(ctx, nil, "for-each-ref", "--format=%(refname) %(objectname)"); got != "refs/fleet/7 "+good {
		t.Errorf("refs: %q", got)
	}
	// Two entries of one name: which of the two is meant depends on who reads it.
	blob, _ := from.feed(ctx, nil, "a", "hash-object", "-w", "--stdin")
	double, err := from.feed(ctx, nil, "100644 blob "+blob+"\ta\n100644 blob "+blob+"\ta\n", "mktree")
	if err != nil {
		t.Fatal(err)
	}
	unsound, _ := from.commitTree(ctx, double, nil, "t", "t@localhost", "m", at)
	later := from.tree(t, []string{good}, "100644 b")
	for name, b := range map[string][]byte{"nothing": nil, "half": b[:len(b)-30], "another name": bundle("refs/heads/other", good), "without its base": bundle("refs/heads/result", later, "^"+good), "unsound": bundle("refs/heads/result", unsound)} {
		r := newRepo(t)
		if err := r.SetRef(ctx, "refs/fleet/8", r.tree(t, nil, "100644 before")); err != nil {
			t.Fatal(err)
		}
		if got, err := r.Unbundle(ctx, b, "refs/fleet/8"); err == nil {
			t.Errorf("%s: took %s", name, got)
		}
		if r.Has(ctx, later) || r.Has(ctx, unsound) {
			t.Errorf("%s: a commit of a refused bundle stayed", name)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "*")); len(left) != 0 {
		t.Errorf("left behind: %q", left)
	}

	if err := r.SetRef(ctx, "refs/fleet/7", r.tree(t, nil, "100644 a")); err != nil {
		t.Fatal(err)
	}
	r.DelRef(ctx, "refs/fleet/none")
	r.DelRef(ctx, "refs/fleet/7")
	if _, err := r.git(ctx, nil, "rev-parse", "--verify", "refs/fleet/7"); err == nil {
		t.Error("the ref is still there")
	}
	if err := r.SetRef(ctx, "refs/fleet/9", absent); err == nil {
		t.Error("a ref to nothing was made")
	}
}

// The mirror behaves the same on every machine, runs no hook, and packs nothing while someone reads. It can be opened again.
func TestMirrorHasItsOwnSettings(t *testing.T) {
	system := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(system, []byte("[core]\n\tbare = broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	if _, err := Init(t.Context(), string(r)); err != nil {
		t.Error("again:", err)
	}
	t.Setenv("GIT_CONFIG_SYSTEM", system)
	for k, want := range map[string]string{"transfer.fsckObjects": "true", "gc.auto": "0", "core.hooksPath": "/dev/null", "http.receivepack": "false", "http.uploadpack": "true"} {
		if got, err := r.git(t.Context(), nil, "config", k); got != want || err != nil {
			t.Errorf("%s = %q %v", k, got, err)
		}
	}
	if head, _ := os.ReadFile(filepath.Join(string(r), "HEAD")); string(head) != "ref: refs/heads/main\n" {
		t.Errorf("HEAD: %q", head)
	}
	if _, err := Init(t.Context(), system+"/a/b"); err == nil {
		t.Error("made below a file")
	}
	if _, err := Init(t.Context(), system); err == nil {
		t.Error("made in the place of a file")
	}
}

// Only the head of a tag names its date, whatever the message says.
func TestDateOfATag(t *testing.T) {
	r, ctx := newRepo(t), t.Context()
	blob, _ := r.feed(ctx, nil, "", "hash-object", "-w", "--stdin")
	id, err := r.feed(ctx, nil, "object "+blob+"\ntype blob\ntag x\ntagger t <t> 5 +0000\n\none\n\ntagger b <b> 7 +0000\n", "hash-object", "-w", "-t", "tag", "--stdin", "--literally")
	if err != nil {
		t.Fatal(err)
	}
	if text, at, err := r.Tag(ctx, id); text != "one\n\ntagger b <b> 7 +0000" || at != 5 || err != nil {
		t.Errorf("%q %d %v", text, at, err)
	}
}

// Git that is cut short, because the one who asked has gone, leaves no lock: it would stop everyone who writes that ref after it. A
// lock that is there at the start is from a controller that was killed.
func TestNoLockStays(t *testing.T) {
	r := newRepo(t)
	bin, sha := t.TempDir(), r.tree(t, nil, "100644 a")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(string(r), "refs/heads/a.lock")
	script := "#!/bin/sh\ntrap 'rm " + lock + "; exit 1' TERM\n: > " + lock + "\nsleep 300 &\necho $! > " + bin + "/child\nwait\n"
	if err := testprog.Write(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", bin+":"+path)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if b, _ := os.ReadFile(filepath.Join(bin, "child")); len(b) > 0 {
				break
			}
		}
		cancel()
	}()
	if err := r.SetRef(ctx, "refs/heads/a", sha); err == nil {
		t.Error("cut short, and no error")
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("the lock is still there")
	}
	t.Setenv("PATH", filepath.Dir(real)+":"+path)
	for _, name := range []string{"refs/heads/a.lock", "config.lock", "packed-refs.lock"} {
		if err := os.WriteFile(filepath.Join(string(r), name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Init(t.Context(), string(r)); err != nil {
		t.Fatal(err)
	}
	if err := r.SetRef(t.Context(), "refs/heads/a", sha); err != nil {
		t.Error(err)
	}
}
