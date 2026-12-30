// Package ownprogram is how a tool that holds a token or guards something finds another of our
// programs: in its own install folder, never by name on PATH, where any program could carry that
// name.
package ownprogram

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// The folders of an install. Hotfix holds only the tools that were repaired there, so a tool that
// runs from it also finds what only the pinned install has.
const (
	Pinned = "/opt/desk-tools/bin"
	Hotfix = "/opt/desk-tools/hotfix/bin"
)

// ErrNoFolder means that the running program cannot be located.
var ErrNoFolder = errors.New("the running program cannot be located, so the programs beside it cannot be found")

// Folder is the folder the running program is installed in, with links resolved.
func Folder() (string, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoFolder, err)
	}
	return filepath.Dir(exe), nil
}

// Find is the path of the program name in the folder of the running one.
//
// A test binary has no install folder, so go test alone also searches PATH. The linker sets that
// switch in test binaries only; no flag, variable or file sets it in a build.
func Find(name string) (string, error) {
	dir, err := Folder()
	if err != nil {
		return "", err
	}
	dirs := []string{dir}
	if dir == Hotfix {
		dirs = append(dirs, Pinned)
	}
	return find(name, dirs, testing.Testing())
}

func find(name string, dirs []string, searchPath bool) (string, error) {
	var first error
	for _, dir := range dirs {
		p, err := In(dir, name, runtime.GOOS)
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if first == nil {
			first = err
		}
	}
	if searchPath {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", first
}

// In is the path of one of our programs in a folder. It refuses a name with a folder in it, a file
// that is missing, cannot be run or lies elsewhere behind a link, and a file or folder that accounts
// beyond its owner can write.
//
// On Windows it does not read who may write: the usual folder there is in the user's own profile.
func In(dir, name, targetOS string) (string, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return "", fmt.Errorf("%q is not a program name", name)
	}
	if targetOS == "windows" {
		name += ".exe"
	}
	p := filepath.Join(dir, name)
	fi, err := os.Stat(p)
	switch {
	case err != nil:
		return "", fmt.Errorf("%s is missing or cannot be read; install the desk tools again, all in one folder: %w", p, err)
	case !fi.Mode().IsRegular() || targetOS != "windows" && fi.Mode().Perm()&0o111 == 0:
		return "", fmt.Errorf("%s is not a program that can be run; install the desk tools again", p)
	}
	folder, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("%s cannot be read: %w", dir, err)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("%s cannot be followed: %w", p, err)
	}
	if home, err := os.Stat(filepath.Dir(real)); err != nil || !os.SameFile(home, folder) {
		return "", fmt.Errorf("%s is a link to %s, outside the install folder; install the desk tools again, all in one folder", p, real)
	}
	if targetOS != "windows" {
		for path, at := range map[string]os.FileInfo{dir: folder, p: fi} {
			if othersWrite(at) {
				return "", fmt.Errorf("other accounts can write %s; run chmod go-w on it, or install the tools again, all in a new folder that you make with mkdir -m 0755", path)
			}
		}
	}
	return p, nil
}
