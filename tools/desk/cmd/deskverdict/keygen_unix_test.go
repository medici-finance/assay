//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"golang.org/x/sys/unix"
)

// regression: #8684
func TestKeygenLinks(t *testing.T) {
	for _, name := range []string{"private", "public"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "target")
			if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			out, _, code := capture(func() int {
				return cmdKeygen([]string{"--priv", filepath.Join(dir, "private"), "--pub", filepath.Join(dir, "public")})
			})
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 || files[0].Name() != name || files[0].Type()&os.ModeSymlink == 0 {
				t.Fatal("changed the link or created another file")
			}
			if code != deskkit.ExitRefused || out != "" {
				t.Fatalf("symlink destination returned %d or printed a public key", code)
			}
		})
	}
}

// regression: #8684
func TestKeygenMode(t *testing.T) {
	priv := filepath.Join(t.TempDir(), "private")
	// The kernel still grants write access to the new handle when the
	// umask strips owner-write. Check the actual mode before using it.
	old := unix.Umask(0o200)
	defer unix.Umask(old)
	out, _, code := capture(func() int { return cmdKeygen([]string{"--priv", priv}) })
	if _, err := os.Lstat(priv); !errors.Is(err, os.ErrNotExist) || code == 0 || out != "" {
		t.Fatal("keygen accepted a private file with mode 0400 or left output")
	}
}
