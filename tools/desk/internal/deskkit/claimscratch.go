package deskkit

// claimscratch.go — one scratch folder per dispatch claim (#9799).
//
// Every worker of one desk session inherits that session's TMPDIR, so a file written there
// under a fixed name, or picked up as the newest one, can be another worker's, and its text
// can then be posted on a change request. Each dispatch claim therefore gets a folder of its
// own inside the session's scratch folder:
//
//	<TMPDIR>/assay-claim[-<uid>]/<claim key>/
//
// The path is a function of the claim key and TMPDIR alone: a command running in the same
// session finds it from the key (ClaimScratchDir), and a re-dispatch of the same claim
// lands in the same folder. It stays inside TMPDIR, so whatever owns the session's scratch
// still reclaims it; nothing here deletes anything.
//
// The posting verbs hold a caller's file to it (CheckClaimScratchFile). They know which
// claim is calling from the run key the dispatcher recorded in the worktree, never from an
// argument or an environment variable.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// claimScratchNameMax keeps a folder name under the usual 255-byte filesystem limit.
const claimScratchNameMax = 200

// claimScratchBase is the folder under TMPDIR that holds one folder per claim. It carries
// the user id where the host has one, because a TMPDIR of /tmp is shared between users and
// the first one to create the folder owns it.
func claimScratchBase() string {
	if uid := os.Getuid(); uid >= 0 {
		return fmt.Sprintf("assay-claim-%d", uid)
	}
	return "assay-claim"
}

// claimScratchName turns a claim key into one path component. Every byte outside
// [A-Za-z0-9._-], and a leading dot, is written as =XX, so two keys get two names and no key
// can name a parent directory. A very long key is cut and given a digest. Letter case is
// kept, so on a case-insensitive filesystem keys differing only in case share a folder.
func claimScratchName(claimKey string) (string, error) {
	if strings.TrimSpace(claimKey) == "" {
		return "", Refused("refused: an empty claim key names no scratch folder")
	}
	var b strings.Builder
	for i := 0; i < len(claimKey); i++ {
		switch c := claimKey[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.' && i > 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "=%02X", c)
		}
	}
	name := b.String()
	if len(name) > claimScratchNameMax {
		sum := sha256.Sum256([]byte(claimKey))
		name = fmt.Sprintf("%s=%x", name[:claimScratchNameMax-33], sum[:16])
	}
	return name, nil
}

// ClaimScratchDir is the scratch folder of the dispatch claim claimKey in this session. It
// creates nothing, and says nothing about whether the folder exists.
func ClaimScratchDir(claimKey string) (string, error) {
	name, err := claimScratchName(claimKey)
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(os.TempDir())
	if err != nil {
		return "", Unverifiable("could not resolve the session's scratch folder", err)
	}
	return filepath.Join(root, claimScratchBase(), name), nil
}

// MakeClaimScratchDir creates the claim's scratch folder, owner-only, or returns the one an
// earlier dispatch of the same claim left. A symlink or a file where a folder belongs is
// refused, never followed.
func MakeClaimScratchDir(claimKey string) (string, error) {
	dir, err := ClaimScratchDir(claimKey)
	if err != nil {
		return "", err
	}
	for _, p := range []string{filepath.Dir(dir), dir} {
		if err := os.Mkdir(p, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", Unverifiable("could not create the scratch folder "+p, err)
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return "", Unverifiable("could not read the scratch folder "+p, err)
		}
		if !fi.IsDir() {
			return "", Refused("refused: the scratch folder " + p + " is not a real directory (a symlink or a file)")
		}
		if err := os.Chmod(p, 0o700); err != nil {
			return "", Unverifiable("could not make the scratch folder "+p+" owner-only", err)
		}
	}
	return dir, nil
}

// ClaimScratchParent is the directory a tool puts its own temporary body file in before it
// hands that file to a posting verb: this run's scratch folder when one stands, else "",
// which os.CreateTemp reads as the default temporary directory.
func ClaimScratchParent() string {
	key := runKeyResolver()
	if key == "" {
		return ""
	}
	dir, err := ClaimScratchDir(key)
	if err != nil {
		return ""
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	return dir
}

// CheckClaimScratchFile refuses a file a posting verb was handed — flag names it in the
// message — when the calling worker's scratch folder is known and the file is not under it.
// Call it before the file is read.
//
// Outside a dispatched worktree no run key is recorded, so no folder is known and nothing
// is checked. Inside one, a file is accepted under a folder named for this claim in any
// TMPDIR, so a command whose TMPDIR differs from the dispatcher's still takes the path the
// prompt named. Anything else is refused when the claim's folder stands in this TMPDIR.
// When it does not, there is no folder to hold the file to; that is said on stderr.
// Symlinks are resolved first, so a link in the folder to another run's file is refused.
func CheckClaimScratchFile(flag, path string) error {
	key := runKeyResolver()
	if key == "" {
		return nil
	}
	name, err := claimScratchName(key)
	if err != nil {
		return err
	}
	// Links are resolved on the path as typed. filepath.Abs drops "link/.." before the link is
	// followed, so the path it gives can name another file than the one the verb opens.
	typed := path
	if !filepath.IsAbs(typed) {
		wd, err := os.Getwd()
		if err != nil {
			return Unverifiable("cannot resolve "+flag, err)
		}
		typed = wd + string(filepath.Separator) + typed
	}
	file := filepath.Clean(typed)
	if real, err := filepath.EvalSymlinks(typed); err == nil {
		file = real
	}
	for dir := filepath.Dir(file); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if filepath.Base(dir) == name && filepath.Base(filepath.Dir(dir)) == claimScratchBase() {
			return nil
		}
	}
	own, err := ClaimScratchDir(key)
	if err != nil {
		return err
	}
	if fi, err := os.Lstat(own); err != nil || !fi.IsDir() {
		fmt.Fprintf(os.Stderr, "warning: claim %s has no scratch folder in this TMPDIR, so the location of %s %s was not checked\n", key, flag, path)
		return nil
	}
	return Refused(fmt.Sprintf("refused: %s %s is outside this run's scratch folder %s — other workers share the rest "+
		"of TMPDIR, so that file may not be yours. Write your own file in the folder (mktemp %s) and pass its full path.",
		flag, path, own, ShellQuote(filepath.Join(own, "body.XXXXXX"))))
}

// SetRunKeyForTest makes the process's run key read as key and returns a function that
// restores the previous reader. It is a TEST seam in the SetForgeBodyCapForTest mould:
// tests of the callers in other packages use it; production code never calls it.
func SetRunKeyForTest(key string) (restore func()) {
	prev := runKeyResolver
	runKeyResolver = func() string { return key }
	return func() { runKeyResolver = prev }
}
