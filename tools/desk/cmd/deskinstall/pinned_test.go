//go:build darwin || linux

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
)

const pinnedPlatform = "darwin-arm64"

// program is a tool of a release: a script that names the release it came from.
func program(says string) []byte { return []byte("#!/bin/sh\necho \"tool releaseTag=" + says + "\"\n") }

func tarball(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := tw.WriteHeader(&tar.Header{Name: "./" + name, Mode: 0o755, Size: int64(len(files[name])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pinnedFixture is a machine with v1.0.1 installed and a checkout whose origin's main pins v1.0.2,
// while the checkout itself is on another branch with unfinished work.
type pinnedFixture struct {
	t        *testing.T
	p        *pinnedInstall
	origin   *gittest.Fixture
	checkout string
	served   map[string][]byte
	ss       *attesttest.Sigstore
	fetched  int
	other    map[string][]byte // assets of a release that are not its programs
	out      bytes.Buffer
}

func newPinnedFixture(t *testing.T) *pinnedFixture {
	t.Helper()
	f := &pinnedFixture{t: t, origin: gittest.NewFixture(t), served: map[string][]byte{}, ss: attesttest.New(t)}
	bin := filepath.Join(plainDir(t), "bin")
	for name, body := range map[string][]byte{"deskinstall": program("v1.0.1"), "deskboot": program("v1.0.1"),
		"statusgen": program("v1.0.1"), "localguard": []byte("built from another source")} {
		f.write(filepath.Join(bin, name), body)
	}
	f.pin("v1.0.2", f.release("v1.0.2", "v1.0.2", f.ss))
	f.origin.CommitFile(t, "tools.txt", "x", "work")
	f.checkout = filepath.Join(plainDir(t), "a checkout")
	f.git("clone", "-q", f.origin.Dir, f.checkout)
	f.git("-C", f.checkout, "switch", "-q", "-c", "unfinished", "HEAD~2")
	f.write(filepath.Join(f.checkout, "seed.txt"), []byte("not committed"))
	f.p = &pinnedInstall{
		bin: bin, platform: pinnedPlatform, installed: "v1.0.1", uid: 0, user: "someone",
		owned: func(string) error { return nil }, trust: f.ss.Root(t), isolate: func() {}, swap: swapDirs, self: func() (string, error) { return filepath.Join(bin, "deskinstall"), nil },
		fetch: func(url string) ([]byte, error) {
			f.fetched++
			if b, ok := f.served[url]; ok {
				return b, nil
			}
			return nil, fmt.Errorf("GET %s: 404", url)
		},
		asUser: func(user, script string, stdout, stderr io.Writer) error {
			if user != "someone" {
				t.Errorf("ran as %q", user)
			}
			_, _ = fmt.Fprintln(stdout, map[bool]string{true: "Welcome back"}[strings.Contains(script, "rev-parse")])
			return runApart(bash, script, stdout, stderr)
		},
		stdout: &f.out, stderr: &f.out,
	}
	return f
}

// plainDir is a temporary directory by a path without links, which macOS's own is not, and
// without the test's name, which tests look for in scripts.
func plainDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "deskinstall")
	if err == nil {
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func (f *pinnedFixture) git(args ...string) string {
	f.t.Helper()
	out, err := f.origin.Git(args...)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *pinnedFixture) write(path string, body []byte) {
	f.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, body, 0o755)); err != nil {
		f.t.Fatal(err)
	}
}

// release serves the three assets of tag, whose programs say `says`, attested by signer.
func (f *pinnedFixture) release(tag, says string, signer *attesttest.Sigstore) map[string]string {
	f.t.Helper()
	assets := map[string][]byte{
		"desk-tools-" + pinnedPlatform + ".tar.gz": tarball(f.t, map[string][]byte{"deskinstall": program(says), "deskboot": program(says),
			"newtool": program(says), "hooks/pre-push": []byte("#!/bin/sh\n"), destManifestName: []byte("the tarball's own")}),
		"statusgen-" + pinnedPlatform: program(says),
		"qualgen-" + pinnedPlatform:   program(says),
	}
	maps.Copy(assets, f.other)
	sums := map[string]string{}
	for name, b := range assets {
		sums[name] = sum(b)
	}
	bundle := signer.Bundle(f.t, tag, attesttest.Options{SAN: attesttest.SAN("refs/heads/main"), Subjects: sums})
	for name, b := range assets {
		url := "https://github.com/" + deskkit.HotfixRepoSlug + "/releases/download/" + tag + "/" + name
		f.served[url], f.served[url+releaseattest.BundleAssetExt] = b, bundle
	}
	return sums
}

func pinLines(tag string, sums map[string]string) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(sums)) {
		fmt.Fprintf(&b, "%s %s %s\n", strings.TrimSuffix(name, ".tar.gz"), tag, sums[name])
	}
	return b.String()
}

func (f *pinnedFixture) pin(tag string, sums map[string]string) {
	f.t.Helper()
	f.origin.CommitFile(f.t, deskkit.AssayVersionsFile, pinLines(tag, sums), "pin "+tag)
}

// syncScript commits body as main's plugin sync.
func (f *pinnedFixture) syncScript(body string) string {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Join(f.origin.Dir, "tools"), 0o755); err != nil {
		f.t.Fatal(err)
	}
	return f.origin.CommitFile(f.t, "tools/plugin-sync.sh", body, "sync")
}

func (f *pinnedFixture) installed() map[string]string {
	f.t.Helper()
	got := map[string]string{}
	entries, err := os.ReadDir(f.p.bin)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(f.p.bin, e.Name()))
		got[e.Name()] = string(b)
	}
	return got
}

func TestPinnedInstallsMainsPin(t *testing.T) {
	f := newPinnedFixture(t)
	if err := os.Mkdir(filepath.Join(f.origin.Dir, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "synced")
	at := f.origin.CommitFile(t, "tools/plugin-sync.sh", "cat >/dev/null # as a program that reads its input would\necho \"$@\" > '"+marker+"'\n", "sync")
	f.write(filepath.Join(f.p.bin+".next", "leftover"), []byte("of a run that was cut off"))
	before := f.git("-C", f.checkout, "rev-parse", "HEAD")
	other := t.TempDir()
	f.write(filepath.Join(other, "qualgen"), program("v0.9.0"))
	t.Setenv("PATH", other+":"+f.p.bin+":"+os.Getenv("PATH"))

	if err := f.p.run(f.checkout, false); err != nil {
		t.Fatalf("%v\n%s", err, &f.out)
	}
	got := f.installed()
	for _, name := range []string{"deskinstall", "deskboot", "statusgen", "qualgen", "newtool"} {
		if got[name] != string(program("v1.0.2")) {
			t.Errorf("%s = %q, want the pinned release's", name, got[name])
		}
	}
	if got["localguard"] != "built from another source" || !strings.Contains(f.out.String(), "kept localguard") {
		t.Errorf("a program no release ships must be kept and named: %q\n%s", got["localguard"], &f.out)
	}
	if want := 7; len(got) != want { // the six above and the manifest
		t.Errorf("%d files installed, want %d: %v", len(got), want, slices.Sorted(maps.Keys(got)))
	}
	for line := range strings.Lines(got[destManifestName]) {
		if w := strings.Fields(line); sum([]byte(got[w[1]])) != w[0] {
			t.Errorf("manifest line %q does not match the installed file", line)
		}
	}
	if out := f.out.String(); !strings.Contains(out, "your shell runs "+other+"/qualgen,") || strings.Count(out, "WARNING") != 1 {
		t.Errorf("want one warning, for the hidden qualgen:\n%s", out)
	}
	if _, err := os.Stat(f.p.bin + ".next"); !os.IsNotExist(err) {
		t.Errorf("a second directory was left behind: %v", err)
	}
	if b, _ := os.ReadFile(marker); strings.TrimSpace(string(b)) != "--repo "+f.checkout+" --at "+at {
		t.Errorf("plugin sync got %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(f.checkout, "seed.txt")); string(b) != "not committed" ||
		f.git("-C", f.checkout, "rev-parse", "HEAD") != before || f.git("-C", f.checkout, "branch", "--show-current") != "unfinished" {
		t.Error("the checkout was changed")
	}
}

// TestPinnedRefuses: every check stops the install with the installed directory unchanged, and
// each case fails for its own reason only.
func TestPinnedRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		plant func(f *pinnedFixture)
		want  string
	}{
		"not root":              {func(f *pinnedFixture) { f.p.uid = 501 }, "with sudo"},
		"no sudo user":          {func(f *pinnedFixture) { f.p.user = "" }, "with sudo"},
		"root itself":           {func(f *pinnedFixture) { f.p.user = "root" }, "with sudo"},
		"user is not a name":    {func(f *pinnedFixture) { f.p.user = "-c" }, "with sudo"},
		"directory not trusted": {func(f *pinnedFixture) { f.p.owned = func(string) error { return errors.New("is writable") } }, "not safe to install into"},
		"origin unreachable":    {func(f *pinnedFixture) { f.git("-C", f.checkout, "remote", "set-url", "origin", "/nowhere") }, "fetching main"},
		"statusgen is of another release": {func(f *pinnedFixture) {
			f.other = map[string][]byte{"statusgen-" + pinnedPlatform: program("v1.0.3")}
			f.pin("v1.0.2", f.release("v1.0.2", "v1.0.2", f.ss))
		}, "statusgen does not start as v1.0.2"},
		"qualgen is of another release": {func(f *pinnedFixture) {
			f.other = map[string][]byte{"qualgen-" + pinnedPlatform: program("v1.0.3")}
			f.pin("v1.0.2", f.release("v1.0.2", "v1.0.2", f.ss))
		}, "qualgen does not start as v1.0.2"},
		"other bytes": {func(f *pinnedFixture) {
			for url := range f.served {
				if strings.Contains(url, "qualgen") && !strings.HasSuffix(url, ".json") {
					f.served[url] = append(f.served[url], '#')
				}
			}
		}, "sha256 mismatch"},
		"pinned but not built by the release workflow": {func(f *pinnedFixture) { f.release("v1.0.2", "v1.0.2", attesttest.New(f.t)) }, "attestation"},
		"no attestation": {func(f *pinnedFixture) {
			maps.DeleteFunc(f.served, func(url string, _ []byte) bool { return strings.HasSuffix(url, ".json") })
		}, "attestation"},
		"two releases": {func(f *pinnedFixture) {
			lines := pinLines("v1.0.2", f.release("v1.0.2", "v1.0.2", f.ss))
			f.origin.CommitFile(f.t, deskkit.AssayVersionsFile, strings.Replace(lines, "statusgen-"+pinnedPlatform+" v1.0.2", "statusgen-"+pinnedPlatform+" v1.0.3", 1), "mixed")
		}, "installed as a whole"},
		"one asset not pinned": {func(f *pinnedFixture) {
			sums := f.release("v1.0.2", "v1.0.2", f.ss)
			delete(sums, "qualgen-"+pinnedPlatform)
			f.pin("v1.0.2", sums)
		}, "no usable qualgen"},
		"a copy from elsewhere": {func(f *pinnedFixture) {
			copied := filepath.Join(plainDir(f.t), "deskinstall")
			f.write(copied, program("v1.0.1"))
			f.p.self = func() (string, error) { return copied, nil }
		}, "only the installed deskinstall"},
		"another build": {func(f *pinnedFixture) { f.p.installed = "dev" }, "no place in the release order"},
		"directory behind a link": {func(f *pinnedFixture) {
			link := filepath.Join(plainDir(f.t), "link")
			if err := os.Symlink(filepath.Dir(f.p.bin), link); err != nil {
				f.t.Fatal(err)
			}
			f.p.bin = filepath.Join(link, "bin")
		}, "without a link"},
		"directory is a link": {func(f *pinnedFixture) {
			link := filepath.Join(plainDir(f.t), "link")
			if err := os.Symlink(f.p.bin, link); err != nil {
				f.t.Fatal(err)
			}
			f.p.bin = link
		}, "without a link"},
		"no commit": {func(f *pinnedFixture) {
			real := f.p.asUser
			f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
				if strings.Contains(script, "rev-parse") {
					_, err := fmt.Fprintln(stdout, "main")
					return err
				}
				return real(user, script, stdout, stderr)
			}
		}, "named no commit"},
		"kept program not root's": {func(f *pinnedFixture) {
			f.p.owned = func(path string) error {
				if filepath.Base(path) == "localguard" {
					return errors.New("is owned by another")
				}
				return nil
			}
		}, "others can change"},
		"older release":           {func(f *pinnedFixture) { f.p.installed = "v1.0.10" }, "--allow-older"},
		"programs of another tag": {func(f *pinnedFixture) { f.pin("v1.0.20", f.release("v1.0.20", "v1.0.2", f.ss)) }, "does not start as v1.0.20"},
		"not a file in the way": {func(f *pinnedFixture) {
			if err := os.Symlink("/bin/sh", filepath.Join(f.p.bin, "link")); err != nil {
				f.t.Fatal(err)
			}
		}, "has the mode L"},
		"kept program others can write": {func(f *pinnedFixture) { _ = os.Chmod(filepath.Join(f.p.bin, "localguard"), 0o777) }, "has the mode -rwxrwxrwx"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPinnedFixture(t)
			c.plant(f)
			before := f.installed()
			err := f.p.run(f.checkout, false)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want a refusal naming %q\n%s", err, c.want, &f.out)
			}
			if strings.Contains(f.out.String(), " is installed") || strings.Contains(f.out.String(), "installed desk-tools") {
				t.Errorf("a refused install claims success:\n%s", &f.out)
			}
			if after := f.installed(); !maps.Equal(before, after) {
				t.Errorf("the installed directory changed: %v", slices.Sorted(maps.Keys(after)))
			}
			if _, err := os.Stat(f.p.bin + ".next"); !os.IsNotExist(err) {
				t.Errorf("a half-built directory was left behind: %v", err)
			}
		})
	}
}

// eachOwnPrompt runs check with a GIT_TERMINAL_PROMPT of the user's own, which must not win, and
// with none, as after su -l. Only the second shows that the script exports its own: a shell
// exports a variable that it inherited, whether or not it is told to.
func eachOwnPrompt(t *testing.T, check func(*testing.T)) {
	for _, own := range []string{"set", "unset"} {
		t.Run(own, func(t *testing.T) {
			t.Setenv("GIT_TERMINAL_PROMPT", "1") // also puts back what was there
			if own == "unset" {
				if err := os.Unsetenv("GIT_TERMINAL_PROMPT"); err != nil {
					t.Fatal(err)
				}
			}
			check(t)
		})
	}
}

// regression: #10344
// TestPinnedFetchNeedsLogin: a fetch without a credential stops with git's own word for it, not
// with a failed open of a terminal, and says what git ran without and what works there.
func TestPinnedFetchNeedsLogin(t *testing.T) { eachOwnPrompt(t, fetchNeedsLogin) }

// originNeedsLogin gives the checkout an origin that wants a login which nobody has, and counts who asks.
func (f *pinnedFixture) originNeedsLogin() *atomic.Int32 {
	t, asked := f.t, new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	f.git("-C", f.checkout, "remote", "set-url", "origin", server.URL+"/x.git")
	f.git("-C", f.checkout, "config", "http.proxy", "")
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CONFIG_COUNT": "0", "GIT_CONFIG_PARAMETERS": "", "GIT_ASKPASS": "", "SSH_ASKPASS": "", "LC_ALL": "C"} {
		t.Setenv(k, v)
	}
	return asked
}

func fetchNeedsLogin(t *testing.T) {
	f := newPinnedFixture(t)
	f.originNeedsLogin()
	before := f.installed()
	err := f.p.run(f.checkout, false)
	if err == nil || !strings.Contains(f.out.String(), "terminal prompts disabled") {
		t.Fatalf("got %v, want git's message about the missing login:\n%s", err, &f.out)
	}
	for _, want := range []string{"nothing was installed: fetching main in " + f.checkout, "without a terminal", "keychain", "may not work", "SSH URL with a key file"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q:\n%v", want, err)
		}
	}
	if !maps.Equal(before, f.installed()) {
		t.Error("the installed directory changed")
	}
}

// regression: #10344
// TestPinnedNeverPrompts: every program started as the user, the plugin sync too, has the setting.
func TestPinnedNeverPrompts(t *testing.T) { eachOwnPrompt(t, neverPrompts) }

func neverPrompts(t *testing.T) {
	f := newPinnedFixture(t)
	real, scripts := f.p.asUser, 0
	f.p.asUser = func(user, script string, stdout, stderr io.Writer) error {
		scripts++
		return real(user, `[ "$GIT_TERMINAL_PROMPT" = 0 ] || { echo "git may ask" >&2; exit 9; }; `+script, stdout, stderr)
	}
	f.syncScript("echo \"sync has $GIT_TERMINAL_PROMPT\"\n")
	if err := f.p.run(f.checkout, false); err != nil || scripts == 0 || !strings.Contains(f.out.String(), "sync has 0\n") || strings.Contains(f.out.String(), "git may ask") {
		t.Errorf("%d scripts, %v\n%s", scripts, err, &f.out)
	}
}

// regression: #10344
// TestPinnedFetchInterrupted: a fetch that the operator stopped is not put down to the login.
func TestPinnedFetchInterrupted(t *testing.T) {
	f := newPinnedFixture(t)
	f.p.asUser = func(string, string, io.Writer, io.Writer) error { return errInterrupted }
	if err := f.p.run(f.checkout, false); !errors.Is(err, errInterrupted) || strings.Contains(err.Error(), "keychain") {
		t.Errorf("got %v", err)
	}
}

func TestPinnedAllowOlder(t *testing.T) {
	for _, installed := range []string{"v1.0.10", "dev"} {
		f := newPinnedFixture(t)
		f.p.installed = installed
		if err := f.p.run(f.checkout, true); err != nil || f.installed()["deskboot"] != string(program("v1.0.2")) {
			t.Fatalf("from %s on purpose: %v\n%s", installed, err, &f.out)
		}
	}
}

// TestPinnedRepeats: with the pin installed the command downloads nothing and tries the plugin
// sync again; a sync that fails is an error that does not deny the install.
func TestPinnedRepeats(t *testing.T) {
	f := newPinnedFixture(t)
	if err := f.p.run(f.checkout, false); err != nil {
		t.Fatal(err)
	}
	f.p.installed, f.fetched = "v1.0.2", 0
	f.write(filepath.Join(f.p.bin+".next", "leftover"), nil) // of a run that was cut off after the exchange
	if err := os.Mkdir(filepath.Join(f.origin.Dir, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.origin.CommitFile(t, "tools/plugin-sync.sh", "echo one is missing; exit 1\n", "sync")
	err := f.p.run(f.checkout, false)
	if err == nil || !strings.Contains(err.Error(), "v1.0.2 is installed, but") || !strings.Contains(f.out.String(), "one is missing") {
		t.Fatalf("got %v\n%s", err, &f.out)
	}
	if !strings.Contains(f.out.String(), "already installed") || !strings.Contains(f.out.String(), "not in this run") {
		t.Errorf("does not say that no signature was checked:\n%s", &f.out)
	}
	if _, err := os.Stat(f.p.bin + ".next"); !os.IsNotExist(err) {
		t.Errorf("the second directory of a run that was cut off is still there: %v", err)
	}
	if f.fetched != 0 {
		t.Errorf("%d downloads for a release that is installed", f.fetched)
	}
}

// TestPinnedFinishesPartialInstall: an install that stopped halfway is not "installed".
func TestPinnedFinishesPartialInstall(t *testing.T) {
	f := newPinnedFixture(t)
	f.write(filepath.Join(f.p.bin, "deskinstall"), program("v1.0.2"))
	f.p.installed = "v1.0.2"
	if err := f.p.run(f.checkout, false); err != nil || f.installed()["statusgen"] != string(program("v1.0.2")) {
		t.Fatalf("%v\n%s", err, &f.out)
	}
}

func TestPinnedFlags(t *testing.T) {
	for _, args := range [][]string{
		{"--allow-older"},
		{"--claude-config-dirs", "/a"},
		{"--cells-root", "/a"},
		{"--pinned", ".", "--dest", t.TempDir()},
		{"--pinned", ".", "--harness", "cursor"},
	} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != deskkit.ExitRefused || !strings.Contains(errOut.String(), "--pinned") {
			t.Errorf("%v: exit %d, %q", args, code, &errOut)
		}
	}
	real := dispatchFn
	t.Cleanup(func() { dispatchFn = real })
	var got options
	dispatchFn = func(o options, _, _ io.Writer) int { got = o; return 0 }
	run([]string{"--pinned", "c", "--allow-older", "--claude-config-dirs", "/a /b", "--cells-root", "/d"}, io.Discard, io.Discard)
	if want := (options{pinned: "c", allowOlder: true, configDirs: "/a /b", cellsRoot: "/d"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	dispatchFn = real
	restoreEnv(t)
	t.Setenv("SUDO_USER", "")
	var out, errOut bytes.Buffer
	if code := run([]string{"--pinned", "."}, &out, &errOut); code != deskkit.ExitRefused || !strings.Contains(errOut.String(), "with sudo") {
		t.Errorf("without sudo: exit %d, %q", code, &errOut)
	}
}

// restoreEnv puts the environment back after a test that lets the command clear it.
func restoreEnv(t *testing.T) {
	t.Helper()
	before := os.Environ()
	t.Cleanup(func() {
		for _, kv := range before {
			name, value, _ := strings.Cut(kv, "=")
			_ = os.Setenv(name, value)
		}
	})
}

// TestPinnedStartsOnlyTheSystemsPrograms: neither PATH nor any other variable of the caller
// decides what the command starts or where it writes.
func TestPinnedStartsOnlyTheSystemsPrograms(t *testing.T) {
	restoreEnv(t)
	dir, home := t.TempDir(), t.TempDir()
	mark := filepath.Join(dir, "ran")
	f := &pinnedFixture{t: t}
	for _, name := range []string{"su", "sh", "bash", "git", "env"} {
		f.write(filepath.Join(dir, name), []byte("#!/bin/sh\necho "+name+" >> '"+mark+"'\n"))
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("HOME", home)
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		_ = os.Unsetenv(name)
	}
	t.Setenv("HTTPS_PROXY", "http://proxy.invalid:1")
	t.Setenv("SUDO_USER", "no-such-user")
	cmd := loginCommand(t.Context(), "someone", "true")
	if cmd.Path != map[string]string{"darwin": "/usr/bin/su", "linux": "/bin/su"}[runtime.GOOS] || cmd.Dir != "/" || !slices.Equal(cmd.Env, []string{"PATH=" + deskkit.DeskPath}) {
		t.Errorf("starts %s in %s with %q", cmd.Path, cmd.Dir, cmd.Env)
	}
	p := newPinnedInstall(io.Discard, io.Discard)
	p.bin = filepath.Join(plainDir(t), "bin")
	f.write(filepath.Join(p.bin, "deskinstall"), nil)
	p.self = func() (string, error) { return filepath.Join(p.bin, "deskinstall"), nil }
	p.uid, p.owned = 0, func(string) error { return nil }
	if err := p.run("/nowhere", false); err == nil || !strings.Contains(err.Error(), "fetching main") {
		t.Errorf("want su's refusal of an unknown user, got %v", err)
	}
	if b, err := os.ReadFile(mark); err == nil {
		t.Errorf("the caller's PATH was used for: %q", b)
	}
	env := os.Environ()
	slices.Sort(env)
	if want := []string{"HTTPS_PROXY=http://proxy.invalid:1", "PATH=" + deskkit.DeskPath}; !slices.Equal(env, want) {
		for i := range env { // a value may be a secret
			env[i], _, _ = strings.Cut(env[i], "=")
		}
		t.Errorf("environment has %q, want exactly %q", env, want)
	}
}

// TestPinnedModes: everyone can run what was installed, whatever the caller's umask.
func TestPinnedModes(t *testing.T) {
	f := newPinnedFixture(t)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	if err := f.p.run(f.checkout, false); err != nil {
		t.Fatalf("%v\n%s", err, &f.out)
	}
	for name, want := range map[string]os.FileMode{"": 0o755, "deskboot": 0o755, "statusgen": 0o755, "qualgen": 0o755, destManifestName: 0o644} {
		if fi, err := os.Stat(filepath.Join(f.p.bin, name)); err != nil {
			t.Error(err)
		} else if fi.Mode().Perm() != want {
			t.Errorf("%q: %v, want %v", name, fi.Mode(), want)
		}
	}
}

func TestReleasePinsOlderLinuxSpelling(t *testing.T) {
	x := strings.Repeat("a", 64)
	body := "desk-tools-linux-amd64 v1.0.2 " + x + "\nstatusgen v1.0.2 " + x + "\nqualgen-linux-amd64 v1.0.2 " + x + "\n"
	pins, err := releasePins([]byte(body), "linux-amd64")
	if err != nil || len(pins) != 3 || pins[1].asset != "statusgen-linux-amd64" || pins[1].name != "statusgen" {
		t.Fatalf("%+v %v", pins, err)
	}
}

// TestPinnedLooksAtEveryFile: the repeat that finds the release in place refuses, before any
// download, over a file it does not ship and would not keep, and leaves the directory as it was.
func TestPinnedLooksAtEveryFile(t *testing.T) {
	for name, c := range map[string]struct {
		plant func(f *pinnedFixture, file string) error
		want  string
	}{
		"others can write it": {func(_ *pinnedFixture, file string) error { return os.Chmod(file, 0o777) }, "has the mode -rwxrwxrwx"},
		"it is setuid":        {func(_ *pinnedFixture, file string) error { return os.Chmod(file, 0o755|os.ModeSetuid) }, "has the mode u"},
		"it is a link": {func(_ *pinnedFixture, file string) error {
			return errors.Join(os.Remove(file), os.Symlink("/bin/sh", file))
		}, "has the mode L"},
		"it is a directory": {func(_ *pinnedFixture, file string) error {
			return errors.Join(os.Remove(file), os.Mkdir(file, 0o755))
		}, "has the mode d"},
		"it is another's": {func(f *pinnedFixture, file string) error {
			f.p.owned = func(path string) error {
				if path == file {
					return errors.New("is owned by another")
				}
				return nil
			}
			return nil
		}, "is owned by another"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPinnedFixture(t)
			if err := f.p.run(f.checkout, false); err != nil {
				t.Fatal(err)
			}
			f.p.installed, f.fetched = "v1.0.2", 0
			if err := c.plant(f, filepath.Join(f.p.bin, "localguard")); err != nil {
				t.Fatal(err)
			}
			before := f.installed()
			if err := f.p.run(f.checkout, false); !errors.Is(err, errKept) || !strings.Contains(err.Error(), c.want) || f.fetched != 0 {
				t.Errorf("got %v, %d downloads, want a refusal naming %q", err, f.fetched, c.want)
			}
			if after := f.installed(); !maps.Equal(before, after) {
				t.Error("the installed directory changed")
			}
		})
	}
}
