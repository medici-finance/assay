//go:build darwin || linux

package main

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// staged is a user's folder with the release that main pins, fetched and checked by mode 4.
func (f *pinnedFixture) staged() string {
	f.t.Helper()
	dir := filepath.Join(plainDir(f.t), "v1.0.2")
	if err := f.stage(dir); err != nil {
		f.t.Fatal(err)
	}
	return dir
}

func (f *pinnedFixture) stage(dir string) error {
	pins := filepath.Join(plainDir(f.t), "pins")
	f.write(pins, []byte(f.git("-C", f.origin.Dir, "show", "main:"+deskkit.AssayVersionsFile)+"\n"))
	return stageRelease(dir, pins, pinnedPlatform, kept{get: f.p.fetch}, Options{Out: io.Discard, TrustedRoot: f.p.trust})
}

// upgrade is root's step of `cellctl upgrade`, which has fetched main as the user.
func (f *pinnedFixture) upgrade(assets string) error {
	f.git("-C", f.checkout, "fetch", "-q", "origin")
	return f.upgradeAt(assets, f.git("-C", f.checkout, "rev-parse", "origin/main"))
}

func (f *pinnedFixture) upgradeAt(assets, commit string) error {
	f.p.assets, f.p.commit = filepath.Join(assets, "assets"), commit
	return f.p.run(f.checkout, false)
}

// Root's step asks no origin. It reads the pins at the commit it was given, wherever main is by then.
func TestPinnedUpgradeNeedsNoLogin(t *testing.T) { eachOwnPrompt(t, upgradeNeedsNoLogin) }

func upgradeNeedsNoLogin(t *testing.T) {
	f := newPinnedFixture(t)
	f.syncScript("echo \"synced $*\"\n")
	dir := f.staged()
	fetched := func() string {
		f.git("-C", f.checkout, "fetch", "-q", "origin")
		return f.git("-C", f.checkout, "rev-parse", "origin/main")
	}
	at := fetched()
	f.pin("v1.0.0", f.release("v1.0.0", "v1.0.0", f.ss))
	older := fetched()
	f.pin("v1.0.3", f.release("v1.0.3", "v1.0.3", f.ss))
	fetched()
	asked := f.originNeedsLogin()
	before := f.installed()
	refused := func(commit, want string) {
		t.Helper()
		f.out.Reset()
		if err := f.upgradeAt(dir, commit); err == nil || !strings.Contains(err.Error(), want) || !maps.Equal(before, f.installed()) {
			t.Errorf("%q: got %v, want a refusal with %q and nothing installed", commit, err, want)
		}
	}
	for _, commit := range []string{"", "origin/main", at[:12], at + "; echo"} {
		refused(commit, "whole hash")
	}
	refused(strings.Repeat("a", 40), "reading .assay-versions at aaaaaaaaaaaa")
	refused(older, "older than the installed")
	f.out.Reset()
	if err := f.upgradeAt(dir, at); err != nil || f.installed()["statusgen"] != string(program("v1.0.2")) {
		t.Fatalf("%v\n%s", err, &f.out)
	}
	if !strings.Contains(f.out.String(), "--at "+at+"\n") {
		t.Errorf("the sync is not that commit's:\n%s", &f.out)
	}
	if err := f.p.goBack(); err != nil || f.installed()["statusgen"] != before["statusgen"] {
		t.Errorf("back: %v\n%s", err, &f.out)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the origin was asked %d times", n)
	}
	// Without --assets the same checkout is asked, as ever, and the refusal says why it may have failed.
	f.p.assets, f.p.commit = "", ""
	if err := f.p.run(f.checkout, false); err == nil || !strings.Contains(err.Error(), fetchHint) || asked.Load() == 0 {
		t.Errorf("the plain install: %v, asked %d times", err, asked.Load())
	}
}

// The user fetches once. What is in the folder is used only where it is the pinned file.
func TestStage(t *testing.T) {
	f := newPinnedFixture(t)
	dir := f.staged()
	if b, _ := os.ReadFile(filepath.Join(dir, "bin", "statusgen")); string(b) != string(program("v1.0.2")) {
		t.Fatalf("staged statusgen = %q", b)
	}
	if strings.Contains(f.installed()["deskboot"], "v1.0.2") {
		t.Error("mode 4 installed something")
	}
	// Only the attestations are asked for again. Nothing of the programs stays from the time before.
	f.fetched = 0
	program1 := filepath.Join(dir, "bin", "deskinstall")
	f.write(program1, program("planted"))
	if err := f.stage(dir); err != nil || f.fetched != 3 {
		t.Errorf("a second time: %v, %d downloads", err, f.fetched)
	}
	if b, _ := os.ReadFile(program1); string(b) != string(program("v1.0.2")) {
		t.Errorf("a program that was changed since then stayed: %q", b)
	}
	asset := filepath.Join(dir, "assets", "statusgen-"+pinnedPlatform)
	other := filepath.Join(plainDir(t), "other")
	f.write(other, []byte("of somebody else"))
	link := func(at string) func() {
		return func() { _ = os.Remove(at); _ = os.Symlink(other, at) }
	}
	for name, plant := range map[string]func(){
		"changed":             func() { f.write(asset, program("planted")) },
		"without permission":  func() { f.write(asset, program("planted")); _ = os.Chmod(asset, 0o400) },
		"a link":              link(asset),
		"a link in its place": link(asset + ".part"),
	} {
		plant()
		if err := f.stage(dir); err != nil {
			t.Fatal(name, err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "bin", "statusgen")); string(b) != string(program("v1.0.2")) {
			t.Errorf("%s: staged %q", name, b)
		}
		if b, _ := os.ReadFile(other); string(b) != "of somebody else" {
			t.Fatalf("%s: it wrote through the link: %q", name, b)
		}
		_ = os.Remove(asset)
	}
}

// Root reads the staged files, so what a name there leads to is not read, whatever is in it.
func TestStageReadsPlainFilesOnly(t *testing.T) {
	dir := t.TempDir()
	file, link := filepath.Join(dir, "file"), filepath.Join(dir, "link")
	if err := errors.Join(os.WriteFile(file, []byte("right"), 0o600), os.Symlink(file, link)); err != nil {
		t.Fatal(err)
	}
	if b, err := readKept(file, 10); err != nil || string(b) != "right" {
		t.Errorf("a plain file: %q, %v", b, err)
	}
	if b, err := readKept(link, 10); err == nil {
		t.Errorf("a link was read: %q", b)
	}
}

// Files that a person brought by hand are enough on a machine without a way to the release, and are
// checked no less.
func TestStageByHand(t *testing.T) {
	f := newPinnedFixture(t)
	dir := f.staged()
	f.p.fetch = func(string) ([]byte, error) { return nil, errors.New("no network") }
	if err := f.stage(dir); err != nil {
		t.Fatal(err)
	}
	bundles, _ := filepath.Glob(filepath.Join(dir, "assets", "statusgen-*.sigstore*"))
	if len(bundles) != 1 {
		t.Fatalf("the kept attestations of statusgen: %v", bundles)
	}
	f.write(bundles[0], []byte("{}"))
	if err := f.stage(dir); err == nil {
		t.Error("an attestation that proves nothing was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "deskinstall")); err == nil {
		t.Error("the programs of a refused release are there")
	}
}

// Root's part takes the staged files, keeps what it replaces, and can put it back.
func TestPinnedUpgradeAndBack(t *testing.T) {
	f := newPinnedFixture(t)
	dir := f.staged()
	f.fetched = 0
	if err := f.upgrade(dir); err != nil {
		t.Fatalf("%v\n%s", err, &f.out)
	}
	if got := f.installed(); got["deskboot"] != string(program("v1.0.2")) || got["localguard"] == "" {
		t.Errorf("installed %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(f.p.bin+beforeExt, "deskboot")); string(b) != string(program("v1.0.1")) {
		t.Errorf("kept %q", b)
	}
	for range 2 { // there and back again
		if err := f.p.goBack(); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.p.goBack(); err != nil || f.installed()["deskboot"] != string(program("v1.0.1")) {
		t.Errorf("%v; back at %q", err, f.installed()["deskboot"])
	}
}

func TestPinnedUpgradeFirstInstall(t *testing.T) {
	t.Run("no directory", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		f.p.bin = filepath.Join(plainDir(t), "desk-tools", "bin")
		f.p.self = func() (string, error) { return "/somewhere/deskinstall", nil }
		if err := f.upgrade(dir); err != nil || f.installed()["statusgen"] != string(program("v1.0.2")) {
			t.Fatalf("%v\n%s", err, &f.out)
		}
	})
	t.Run("others can write there", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		old, _ := os.Stat(f.p.bin)
		f.p.owned = func(p string) error {
			if now, err := os.Stat(p); err == nil && os.SameFile(old, now) {
				return errors.New("group-writable")
			}
			return nil
		}
		if err := f.upgrade(dir); err != nil {
			t.Fatalf("%v\n%s", err, &f.out)
		}
		if got := f.installed(); got["localguard"] != "" || got["statusgen"] != string(program("v1.0.2")) {
			t.Errorf("installed %v", got)
		}
		if b, _ := os.ReadFile(filepath.Join(f.p.bin+".old", "localguard")); len(b) == 0 {
			t.Error("the old programs are gone")
		}
	})
	t.Run("the installed program can be changed by others", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		f.write(filepath.Join(f.p.bin, "deskinstall"), []byte("#!/bin/sh\ntouch "+dir+"/started\necho releaseTag=v1.0.1\n"))
		f.p.self = func() (string, error) { return "/somewhere/deskinstall", nil }
		installed := filepath.Join(f.p.bin, "deskinstall")
		old, _ := os.Stat(installed)
		f.p.owned = func(p string) error {
			if now, err := os.Stat(p); err == nil && os.SameFile(old, now) {
				return errors.New("uid 7")
			}
			return nil
		}
		if err := f.upgrade(dir); err != nil || f.installed()["statusgen"] != string(program("v1.0.2")) {
			t.Fatalf("%v\n%s", err, &f.out)
		}
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			t.Error("root started it")
		}
	})
	for name, says := range map[string]string{"is newer": "echo releaseTag=v1.0.9", "names no release": "echo Welcome", "does not start": "exit 1"} {
		t.Run("the installed one "+name, func(t *testing.T) {
			f := newPinnedFixture(t)
			dir := f.staged()
			f.write(filepath.Join(f.p.bin, "deskinstall"), []byte("#!/bin/sh\n"+says+"\n"))
			f.p.self = func() (string, error) { return "/somewhere/deskinstall", nil }
			before := f.installed()["deskboot"]
			if err := f.upgrade(dir); err == nil || !strings.Contains(err.Error(), "older") || f.installed()["deskboot"] != before {
				t.Errorf("got %v", err)
			}
		})
	}
	t.Run("this program can be changed by others", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		f.p.self = func() (string, error) { return "/srv/elsewhere/deskinstall", nil }
		f.p.owned = func(p string) error {
			if strings.HasPrefix(p, "/srv/elsewhere/") {
				return errors.New("uid 7")
			}
			return nil
		}
		if err := f.upgrade(dir); err == nil || !strings.Contains(err.Error(), "others can change this program") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("root of a container", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		f.p.user, f.p.env = "", append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if err := f.p.run(f.checkout, false); err == nil || !strings.Contains(err.Error(), "with sudo") {
			t.Errorf("without the staged files root needs an account: %v", err)
		}
		if err := f.upgrade(dir); err != nil || f.installed()["statusgen"] != string(program("v1.0.2")) {
			t.Fatalf("%v\n%s", err, &f.out)
		}
	})
}

// fromImage makes the folders that are there now ones that came with the image of a container: they
// cannot be renamed, whatever their name is by then.
func (f *pinnedFixture) fromImage(dirs ...string) {
	var image []os.FileInfo
	for _, d := range dirs {
		open, err := os.Open(d) // to the end, so that no new folder gets its number
		if err != nil {
			f.t.Fatal(err)
		}
		f.t.Cleanup(func() { _ = open.Close() })
		fi, err := open.Stat()
		if err != nil {
			f.t.Fatal(err)
		}
		image = append(image, fi)
	}
	fixed := func(p string) bool {
		now, err := os.Stat(p)
		return err == nil && slices.ContainsFunc(image, func(fi os.FileInfo) bool { return os.SameFile(fi, now) })
	}
	swap, rename := f.p.swap, renameDir
	f.t.Cleanup(func() { renameDir = rename })
	f.p.swap = func(a, b string) error {
		if fixed(a) || fixed(b) {
			return syscall.EXDEV
		}
		return swap(a, b)
	}
	renameDir = func(a, b string) error {
		if fixed(a) {
			return &os.LinkError{Op: "rename", Old: a, New: b, Err: syscall.EXDEV}
		}
		return rename(a, b)
	}
}

func TestPinnedUpgradeOfAnImage(t *testing.T) {
	check := func(t *testing.T, f *pinnedFixture, before string) {
		t.Helper()
		if got := f.installed(); got["deskboot"] != string(program("v1.0.2")) || got["localguard"] == "" {
			t.Errorf("installed %v", got)
		}
		if err := f.p.goBack(); err != nil || f.installed()["deskboot"] != before {
			t.Errorf("%v; back at %q", err, f.installed()["deskboot"])
		}
		left, _ := filepath.Glob(f.p.bin + ".*")
		if len(left) != 2 { // the lock and the programs of the other version
			t.Errorf("left: %v", left)
		}
	}
	t.Run("whole", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		f.fromImage(f.p.bin)
		if err := f.upgrade(dir); err != nil {
			t.Fatalf("%v\n%s", err, &f.out)
		}
		check(t, f, string(program("v1.0.1")))
	})
	t.Run("cut off while it removes the old folder", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		if err := os.CopyFS(f.p.bin+rebuiltExt, os.DirFS(f.p.bin)); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(f.p.bin, "deskboot")); err != nil {
			t.Fatal(err)
		}
		f.fromImage(f.p.bin)
		if err := f.upgrade(dir); err != nil {
			t.Fatalf("%v\n%s", err, &f.out)
		}
		check(t, f, string(program("v1.0.1")))
	})
	t.Run("others can write there", func(t *testing.T) {
		f := newPinnedFixture(t)
		dir := f.staged()
		old, _ := os.Stat(f.p.bin)
		f.p.owned = func(p string) error {
			if now, err := os.Stat(p); err == nil && os.SameFile(old, now) {
				return errors.New("group-writable")
			}
			return nil
		}
		f.fromImage(f.p.bin)
		if err := f.upgrade(dir); err != nil || f.installed()["statusgen"] != string(program("v1.0.2")) {
			t.Fatalf("%v\n%s", err, &f.out)
		}
	})
}

func TestStageFlags(t *testing.T) {
	for _, args := range [][]string{{"--stage", "/a"}, {"--pins", "/a"}, {"--stage", "/a", "--pins", "/b", "--allow-older"}, {"--assets", "/a"}, {"--back"}, {"--pinned", ".", "--back"},
		{"--commit", "a"}, {"--pinned", ".", "--commit", "a"}, {"--pinned", ".", "--assets", "/a"}, {"--pinned", ".", "--assets", "/a", "--commit", "a", "--back"}} {
		var out, errOut bytes.Buffer
		want := map[bool]string{true: "--stage", false: "--pinned"}[args[0] == "--stage" || args[0] == "--pins"]
		if code := run(args, &out, &errOut); code != deskkit.ExitRefused || !strings.Contains(errOut.String(), want) {
			t.Errorf("%v: exit %d, %q", args, code, &errOut)
		}
	}
}

// machine puts the installed programs into a parent folder, as /opt/desk-tools/bin is in one, with an
// owner check that looks at the modes as the real one does.
func (f *pinnedFixture) machine(shared ...string) string {
	f.t.Helper()
	parent := filepath.Join(plainDir(f.t), "desk-tools")
	bin := filepath.Join(parent, "bin")
	if err := errors.Join(os.Mkdir(parent, 0o755), os.Rename(f.p.bin, bin)); err != nil {
		f.t.Fatal(err)
	}
	self := filepath.Join(plainDir(f.t), "deskinstall") // the one of the release, as on a first upgrade
	f.write(self, nil)
	f.p.bin, f.p.self = bin, func() (string, error) { return self, nil }
	f.p.owned = func(p string) error {
		for _, p := range []string{p, filepath.Dir(p)} {
			if fi, err := os.Stat(p); err != nil {
				return err
			} else if fi.Mode()&0o022 != 0 {
				return errors.New(p + " is writable for others")
			}
		}
		return nil
	}
	for _, dir := range shared {
		if err := os.Chmod(filepath.Join(parent, dir), 0o775); err != nil {
			f.t.Fatal(err)
		}
	}
	return parent
}

// next pins tag, which is the release after the one of the fixture, and stages it.
func (f *pinnedFixture) next(tag string) string {
	f.t.Helper()
	f.pin(tag, f.release(tag, tag, f.ss))
	return f.staged()
}

func (f *pinnedFixture) has(tag string) {
	f.t.Helper()
	if got := f.installed()["deskboot"]; got != string(program(tag)) {
		f.t.Errorf("installed %q and not %s\n%s", got, tag, &f.out)
	}
	if !deskkit.OwnToolsFolder(filepath.Dir(f.p.bin), f.p.owned) || !deskkit.OwnToolsFolder(f.p.bin, f.p.owned) {
		f.t.Error("others can change the installed programs")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The way back takes what the last exchange replaced.
func TestPinnedBackTakesTheLast(t *testing.T) {
	f := newPinnedFixture(t)
	f.machine()
	must(t, f.upgrade(f.staged()))
	must(t, f.upgrade(f.next("v1.0.3")))
	f.has("v1.0.3")
	for _, tag := range []string{"v1.0.2", "v1.0.3", "v1.0.2"} {
		must(t, f.p.goBack())
		f.has(tag)
	}
	// Going back starts no program: this one is only the installed one's name for a script.
	started := filepath.Join(plainDir(t), "started")
	f.write(filepath.Join(f.p.bin, "deskinstall"), []byte("#!/bin/sh\ntouch "+started+"\n"))
	must(t, f.p.goBack())
	if _, err := os.Lstat(started); err == nil {
		t.Error("root started the installed program")
	}
}

// A folder that others can change is set aside once. Root starts nothing in it, takes nothing out of it
// and does not bring it back; the upgrade after that has its way back again.
func TestPinnedSetsAsideWhatOthersCanChange(t *testing.T) {
	for _, shared := range []string{".", "bin", "a link", "bin, later", "bin, an older one"} {
		t.Run(shared, func(t *testing.T) {
			f := newPinnedFixture(t)
			parent, now, next := f.machine(), "v1.0.2", "v1.0.3"
			started := filepath.Join(plainDir(t), "started")
			theirs, dir := parent, parent
			switch shared {
			case "a link":
				theirs = filepath.Join(plainDir(t), "tools")
				must(t, errors.Join(os.Rename(parent, theirs), os.Symlink(theirs, parent)))
				f.write(filepath.Join(theirs, "bin"+beforeExt, "mine"), []byte("x"))
			case "bin, later": // there is a way back already, but to another version
				must(t, f.upgrade(f.staged()))
				now, next = "v1.0.3", "v1.0.4"
				fallthrough
			case "bin", "bin, an older one":
				dir = f.p.bin
				fallthrough
			default:
				must(t, os.Chmod(dir, 0o775))
			}
			f.write(filepath.Join(f.p.bin, "deskinstall"), []byte("#!/bin/sh\ntouch "+started+"\necho releaseTag=v1.0.1\n"))
			f.write(filepath.Join(f.p.bin, "localguard"), []byte("theirs"))
			before, err := os.Lstat(dir)
			must(t, err)
			aside := dir + ".old"
			if shared == "bin" { // one from an earlier time stays
				f.write(filepath.Join(aside, "earlier"), []byte("x"))
				aside += "2"
			}
			// An older release than those programs say they are is refused while they are still there.
			as := filepath.Join(plainDir(t), "as")
			f.write(filepath.Join(f.p.bin, "deskboot"), []byte("#!/bin/sh\necho x > "+as+"\necho deskboot releaseTag=v1.9.0\n"))
			asUser := f.p.asUser
			f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
				_ = os.Remove(as)
				err := asUser(user, script, stdout, stderr)
				if _, there := os.Lstat(as); there == nil {
					must(t, os.Rename(as, as+user))
				}
				return err
			}
			release := f.staged()
			if now == "v1.0.3" {
				release = f.next(now)
			}
			if err := f.upgrade(release); err == nil || !strings.Contains(err.Error(), "is older than v1.9.0, which the programs in "+f.p.bin+" say they are") {
				t.Errorf("got %v", err)
			}
			if _, err := os.Lstat(as + f.p.user); err != nil {
				t.Errorf("not the user asked them: %v", err)
			}
			if after, err := os.Lstat(dir); err != nil || !os.SameFile(before, after) {
				t.Fatalf("it was set aside all the same: %v", err)
			}
			if shared == "bin, an older one" { // the person means to go back
				if err := f.p.run(f.checkout, true); err != nil {
					t.Fatal(err)
				}
				f.has(now)
				return
			}
			f.write(filepath.Join(f.p.bin, "deskboot"), []byte("#!/bin/sh\necho releaseTag=nonsense\n"))
			must(t, f.upgrade(release))
			f.has(now)
			if err := f.p.goBack(); err == nil || !strings.Contains(err.Error(), "nothing was exchanged") {
				t.Errorf("got %v", err)
			}
			f.has(now)
			if f.installed()["localguard"] != "" {
				t.Error("a program out of that folder is installed")
			}
			must(t, f.upgrade(f.next(next)))
			f.has(next)
			must(t, f.p.goBack())
			f.has(now)
			if after, err := os.Lstat(aside); err != nil || !os.SameFile(before, after) || after.Mode() != before.Mode() || !strings.Contains(f.out.String(), "you may delete it") {
				t.Errorf("the folder: %v %v\n%s", after, err, &f.out)
			}
			if _, err := os.Lstat(filepath.Join(dir+".old", "earlier")); shared == "bin" && err != nil {
				t.Errorf("the one from an earlier time: %v", err)
			}
			if _, err := os.Lstat(started); err == nil {
				t.Error("root started a program out of that folder")
			}
			if b, _ := os.ReadFile(filepath.Join(theirs, "bin"+beforeExt, "mine")); shared == "a link" && string(b) != "x" {
				t.Error("something was deleted behind the link")
			}
		})
	}
}

// Where the person is root, as in a container, that account doesn't ask the programs of others either.
func TestPinnedStartsNothingOfOthersWhereThePersonIsRoot(t *testing.T) {
	f := newPinnedFixture(t)
	f.machine()
	started := filepath.Join(plainDir(t), "started")
	for _, name := range []string{"deskboot", "deskinstall"} {
		must(t, os.WriteFile(filepath.Join(f.p.bin, name), []byte("#!/bin/sh\ntouch "+started+"\necho releaseTag=v1.9.0\n"), 0o755))
	}
	must(t, os.Chmod(f.p.bin, 0o775))
	f.p.user = ""
	must(t, f.upgrade(f.staged()))
	if f.p.user != "root" {
		t.Errorf("it ran for %q", f.p.user)
	}
	f.has("v1.0.2")
	if _, err := os.Lstat(started); err == nil {
		t.Error("a program out of that folder was started")
	}
}

// Only what root alone can change is put in place.
func TestPinnedBackRefusesWhatOthersCanChange(t *testing.T) {
	f := newPinnedFixture(t)
	f.machine()
	must(t, f.upgrade(f.staged()))
	for _, dir := range []string{f.p.bin + beforeExt, f.p.bin} {
		must(t, os.Chmod(dir, 0o775))
		if err := f.p.goBack(); err == nil || f.installed()["deskboot"] != string(program("v1.0.2")) {
			t.Errorf("%s: got %v", dir, err)
		}
		must(t, os.Chmod(dir, 0o755))
	}
	must(t, f.p.goBack())
	f.has("v1.0.1")
}

// An exchange that is cut off right before or after any renaming is ended by the next run, forwards
// and back.
func TestPinnedExchangeCutOff(t *testing.T) {
	for _, c := range []struct{ name, shared, from, to string }{
		{"first upgrade", "", "v1.0.1", "v1.0.2"}, {"second upgrade", "", "v1.0.2", "v1.0.3"},
		{"a folder of others", ".", "", "v1.0.2"}, {"a programs' folder of others", "bin", "", "v1.0.2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newPinnedFixture(t)
			parent := f.machine(strings.Fields(c.shared)...)
			dir := f.staged()
			if c.to == "v1.0.3" {
				must(t, f.upgrade(dir))
				dir = f.next(c.to)
			}
			top, cuts := filepath.Dir(parent), []string(nil)
			copyTo := func(from, to string) {
				t.Helper()
				if out, err := exec.Command("/bin/cp", "-pR", from+"/.", to).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			}
			cut := func() {
				at := plainDir(t)
				copyTo(top, at)
				cuts = append(cuts, at)
			}
			restore := func(at string) {
				t.Helper()
				entries, err := os.ReadDir(top)
				must(t, err)
				for _, e := range entries {
					must(t, os.RemoveAll(filepath.Join(top, e.Name())))
				}
				copyTo(at, top)
			}
			swap, rename := f.p.swap, renameDir
			seen := func(do func(a, b string) error) func(a, b string) error {
				return func(a, b string) error { cut(); err := do(a, b); cut(); return err }
			}
			watch := func(do func() error) []string {
				t.Helper()
				cuts, f.p.swap, renameDir = nil, seen(swap), seen(rename)
				err := do()
				f.p.swap, renameDir = swap, rename
				must(t, err)
				return cuts
			}
			t.Cleanup(func() { renameDir = rename })
			// As `cellctl upgrade --back` does it: only when the programs of before are not there.
			back := func() {
				t.Helper()
				if b, _ := os.ReadFile(filepath.Join(f.p.bin, "deskboot")); string(b) != string(program(c.from)) {
					must(t, f.p.goBack())
					f.has(c.from)
				}
			}
			forth := watch(func() error { return f.upgrade(dir) })
			f.has(c.to)
			there := plainDir(t)
			copyTo(top, there)
			for _, at := range forth {
				restore(at)
				must(t, f.upgrade(dir))
				f.has(c.to)
				if c.from != "" { // else there is no way back
					back()
					restore(at)
					back()
				}
			}
			if len(forth) < 4 {
				t.Errorf("only %d moments", len(forth))
			}
			if c.from == "" {
				return
			}
			restore(there)
			for _, at := range watch(f.p.goBack) {
				restore(at)
				back()
				must(t, f.upgrade(dir))
				f.has(c.to)
			}
		})
	}
}
