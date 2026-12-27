package deskkit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// How an entry of a cell's shim directory is read. deskboot's binary-pin step classifies every
// entry by the paths these functions return, and cellctl asks the same functions before it puts
// an entry there, so cellctl never installs one that the step then refuses.

// The paths a shim script execs: the ordinary shim's `"<bin>" "$@"` lines, and a hotfix shim's
// two assignments.
var (
	shimExecLine   = regexp.MustCompile(`(?m)"(/[^"\n]+)" "\$@"`)
	shimHotfixBin  = regexp.MustCompile(`(?m)^hotfix_bin="([^"\n]+)"`)
	shimPinnedBin  = regexp.MustCompile(`(?m)^pinned_bin="([^"\n]+)"`)
	shimSizeCapMax = int64(1 << 20)
)

// CellShimTargets returns every binary path the shim at p execs (a hotfix shim's overlay and
// pinned paths both). A symlink shim is resolved and read as CellShimLinkTargets reads it.
func CellShimTargets(p, pinDir, overlay string) (paths []string, err error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return CellShimLinkTargets(p, CellShimBinDir(p), pinDir, overlay)
	}
	return shimFileTargets(p)
}

// CellShimBinDir is the cell's own bin directory, beside the shim directory that holds p.
func CellShimBinDir(p string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(p)), "bin")
}

// CellShimLinksCellBin reports whether p is a link into the cell's own bin directory, whether or
// not its target still exists.
func CellShimLinksCellBin(p string) bool {
	t, err := os.Readlink(p)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(p), t)
	}
	return WithinDir(filepath.Dir(t), CellShimBinDir(p))
}

// CellShimLinkTargets returns every binary path a shim symlink to p execs. p landing in the
// pinned or hotfix dir is that binary; one landing on a wrapper script in cellBin, the cell's own
// bin directory (a scrubbed cell links <cell>/shim/<tool> to <cell>/bin/<tool>), is read as a
// shim and classified by the paths IT execs, never by its own location. A link landing anywhere
// else returns the resolved path, which the caller refuses as outside the pinned and hotfix
// dirs. Only one hop is followed: the wrapper's own exec targets are classified as they are.
func CellShimLinkTargets(p, cellBin, pinDir, overlay string) (paths []string, err error) {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return nil, err
	}
	if WithinDir(r, pinDir) || WithinDir(r, overlay) || !WithinDir(r, cellBin) {
		return []string{r}, nil
	}
	return shimFileTargets(r)
}

// shimFileTargets reads the regular shim script at p and returns the binary paths it execs.
// Anything that is not a bounded `#!` script naming at least one exec target is refused.
func shimFileTargets(p string) (paths []string, err error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > shimSizeCapMax {
		return nil, fmt.Errorf("%s is not a regular shim file", p)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(b, []byte("#!")) {
		return nil, fmt.Errorf("%s is not a shim script (no #! line)", p)
	}
	if m := shimHotfixBin.FindSubmatch(b); m != nil {
		paths = append(paths, string(m[1]))
		if pm := shimPinnedBin.FindSubmatch(b); pm != nil {
			paths = append(paths, string(pm[1]))
		}
		return paths, nil
	}
	for _, m := range shimExecLine.FindAllSubmatch(b, -1) {
		paths = append(paths, string(m[1]))
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%s names no binary it execs", p)
	}
	return paths, nil
}

// CellShimNotRunnable reports a shim-directory entry that PATH lookup can never run as a command:
// a directory reached through a symlink (a scrubbed cell's `hooks` link) or a file with no
// execute bit at all (a stale install receipt). It follows the symlink, because PATH lookup
// does. An entry that cannot be stat'ed (a dangling link) is NOT skipped: it is classified and
// refused like any other shim the check cannot prove.
func CellShimNotRunnable(p string) bool {
	st, err := os.Stat(p)
	if err != nil {
		return false
	}
	return st.IsDir() || (st.Mode().IsRegular() && st.Mode().Perm()&0o111 == 0)
}
