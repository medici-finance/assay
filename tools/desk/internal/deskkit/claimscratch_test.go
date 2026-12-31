package deskkit

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// scratchFile writes text to name in dir and returns the path.
func scratchFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// regression: #9799
func TestClaimScratchDirPerClaim(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	// Two claims made at once get two folders; a fixed name in one never touches the other.
	keys := []string{"example--07", "example--08"}
	dirs := make([]string, len(keys))
	errs := make([]error, len(keys))
	var wg sync.WaitGroup
	for i := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if dirs[i], errs[i] = MakeClaimScratchDir(keys[i]); errs[i] != nil {
				return
			}
			errs[i] = os.WriteFile(filepath.Join(dirs[i], "body.md"), []byte(keys[i]), 0o600)
		}()
	}
	wg.Wait()
	for i := range keys {
		if errs[i] != nil {
			t.Fatalf("%s: %v", keys[i], errs[i])
		}
		if got, err := os.ReadFile(filepath.Join(dirs[i], "body.md")); err != nil || string(got) != keys[i] {
			t.Errorf("%s reads %q (%v), want its own text", keys[i], got, err)
		}
		if !strings.HasPrefix(dirs[i], tmp+string(filepath.Separator)) {
			t.Errorf("folder %s is outside TMPDIR %s: the scratch owner's clean-up would miss it", dirs[i], tmp)
		}
		if found, err := ClaimScratchDir(keys[i]); err != nil || found != dirs[i] {
			t.Errorf("ClaimScratchDir(%s) = %s (%v), want the folder made for it %s", keys[i], found, err, dirs[i])
		}
		if fi, err := os.Stat(dirs[i]); err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("folder %s is not owner-only: %v %v", dirs[i], fi, err)
		}
	}
	if dirs[0] == dirs[1] {
		t.Fatalf("both claims share %s", dirs[0])
	}
	// The same claim again is the same folder, with its files.
	again, err := MakeClaimScratchDir(keys[0])
	if err != nil || again != dirs[0] {
		t.Fatalf("second make = %s (%v), want %s", again, err, dirs[0])
	}
	if _, err := os.Stat(filepath.Join(again, "body.md")); err != nil {
		t.Errorf("the earlier run's file is gone: %v", err)
	}
}

// Keys that differ name folders that differ, and no key climbs out of the base.
//
// regression: #9799
func TestClaimScratchName(t *testing.T) {
	long := strings.Repeat("a", 300)
	seen := map[string]string{}
	for _, key := range []string{
		"example--07", "a/b", "a-b", "a:b", "a=3Ab", "..", ".", "../x", "@x", long, long + "b",
	} {
		name, err := claimScratchName(key)
		if err != nil {
			t.Fatalf("%q: %v", key, err)
		}
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || len(name) > claimScratchNameMax {
			t.Errorf("%q names %q, not one safe path component", key, name)
		}
		if other, ok := seen[name]; ok {
			t.Errorf("%q and %q share the name %q", key, other, name)
		}
		seen[name] = key
	}
	if _, err := claimScratchName(" "); err == nil {
		t.Error("an empty key named a folder")
	}
}

// regression: #9799
func TestClaimScratchRefusesLink(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir, err := ClaimScratchDir("example--07")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if _, err := MakeClaimScratchDir("example--07"); ExitCodeOf(err) != ExitRefused {
		t.Errorf("a link where the folder belongs was accepted: %v", err)
	}
}

// regression: #9799
func TestCheckClaimScratchFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	own, err := MakeClaimScratchDir("example--07")
	if err != nil {
		t.Fatal(err)
	}
	other, err := MakeClaimScratchDir("example--08")
	if err != nil {
		t.Fatal(err)
	}
	mine := scratchFile(t, own, "body.md", "mine")
	theirs := scratchFile(t, other, "body.md", "theirs")
	shared := scratchFile(t, tmp, "body.md", "whose")
	link := filepath.Join(own, "linked.md")
	if err := os.Symlink(theirs, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}

	// Outside a dispatched worktree no folder is known, so nothing is held to one.
	if err := CheckClaimScratchFile("--body-file", shared); err != nil {
		t.Errorf("with no run key: %v", err)
	}

	defer SetRunKeyForTest("example--07")()
	if got := ClaimScratchParent(); got != own {
		t.Errorf("a tool's own temp file goes to %q, want %q", got, own)
	}
	if err := CheckClaimScratchFile("--body-file", mine); err != nil {
		t.Errorf("the run's own file: %v", err)
	}
	for what, path := range map[string]string{"another claim's file": theirs, "a file in shared TMPDIR": shared, "a link to another claim's file": link} {
		err := CheckClaimScratchFile("--body-file", path)
		if ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), own) {
			t.Errorf("%s: got %v, want a refusal naming %s", what, err, own)
		}
	}

	// "sub/../body.md" opens the other claim's file when sub links into its folder.
	deep := filepath.Join(other, "deep")
	if err := os.Mkdir(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(deep, filepath.Join(own, "sub")); err != nil {
		t.Fatal(err)
	}
	climb := strings.Join([]string{"sub", "..", "body.md"}, string(filepath.Separator))
	t.Chdir(own)
	for _, path := range []string{own + string(filepath.Separator) + climb, climb} {
		if got, err := os.ReadFile(path); err != nil || string(got) != "theirs" {
			t.Fatalf("%s reads %q (%v): the fixture does not reach the other claim's file", path, got, err)
		}
		if err := CheckClaimScratchFile("--body-file", path); ExitCodeOf(err) != ExitRefused {
			t.Errorf("%s: got %v, want a refusal", path, err)
		}
	}
	if err := CheckClaimScratchFile("--body-file", "body.md"); err != nil {
		t.Errorf("the run's own file by relative path: %v", err)
	}

	// A command whose TMPDIR differs from the dispatcher's still takes the named path; it
	// holds no file to a folder that does not stand there.
	t.Setenv("TMPDIR", t.TempDir())
	if err := CheckClaimScratchFile("--body-file", mine); err != nil {
		t.Errorf("own file from another TMPDIR: %v", err)
	}
	if err := CheckClaimScratchFile("--body-file", shared); err != nil {
		t.Errorf("no folder in this TMPDIR: %v", err)
	}
}
