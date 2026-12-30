//go:build unix

package deskkit

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// regression: #8680
func TestOperatorFileCustody(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "hooks.yaml")
	if err := os.WriteFile(path, []byte("after_run: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	owner := func(string) error { return nil }
	if b, err := readInstalled(path, owner); err != nil || len(b) == 0 {
		t.Fatalf("approved fixture: %v", err)
	}
	if _, err := readInstalled(path, HotfixRootOwned()); err == nil {
		t.Fatal("temporary configuration accepted")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readInstalled(link, owner); err == nil {
		t.Fatal("link accepted")
	}
	if _, err := readInstalled(path, func(p string) error {
		if p == root {
			return os.ErrPermission
		}
		return nil
	}); err == nil {
		t.Fatal("unchecked parent")
	}
	t.Setenv("HOME", root)
	if p, err := HooksPath(); err != nil || p != "/opt/desk-tools/etc/hooks.yaml" {
		t.Fatal("hook path moved")
	}
}

// regression: #8680
func TestInstalledHelperLookup(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := InstalledTool("../tool"); err == nil {
		t.Fatal("non-basename accepted")
	}
	git, err := SystemGit()
	if gate := userNSIdentity(readProcFile, runtime.GOOS); gate != nil {
		if err == nil || git != "" {
			t.Fatalf("system Git %q accepted where no owner can be told: %v", git, gate)
		}
	} else if err != nil || git != "/usr/bin/git" {
		t.Fatalf("system Git: %q %v", git, err)
	}
	env := DeskChildEnv([]string{"PATH=.", "ENV=test", "DESK_LOOP=worker-desk"})
	if strings.Join(env, "\n") != "PATH="+DeskPath+"\nDESK_LOOP=worker-desk" {
		t.Fatalf("unexpected environment %v", env)
	}
}

// A refusal names the folder and what is wrong there, not PATH.
func TestInstalledRefusalSaysWhy(t *testing.T) {
	_, err := InstalledTool("no-such-tool")
	if err == nil || !strings.Contains(err.Error(), "starts only from /opt/desk-tools/bin") {
		t.Errorf("%v", err)
	}
	fine := func(string) error { return nil }
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tool", "open"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.Chmod(filepath.Join(bin, "open"), 0o775), os.Symlink(bin, filepath.Join(root, "linked")),
		os.Symlink(filepath.Join(bin, "tool"), filepath.Join(bin, "link"))); err != nil {
		t.Fatal(err)
	}
	other := func(p string) error {
		if p == bin {
			return hotfixOwnedByNS(uint32(os.Getuid())+1, func(string) ([]byte, error) { return []byte("0 0 4294967295\n"), nil }, "linux")(p)
		}
		return nil
	}
	for _, tc := range []struct {
		path  string
		owner HotfixOwnerCheck
		want  string // "" for a tool that is fine
	}{
		{"bin/tool", fine, ""},
		{"bin/none", fine, "no such file"},
		{"bin/link", fine, "bin/link is a link"},
		{"bin/open", fine, "bin/open is group- or world-writable (0775)"},
		{"linked/tool", fine, "linked is a link"},
		{"bin/tool", other, "bin is owned by uid"},
	} {
		_, err := checkedFile(filepath.Join(root, tc.path), true, tc.owner)
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.path, err, tc.want)
		}
	}
}
