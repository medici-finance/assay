//go:build unix

package deskkit

import (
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
