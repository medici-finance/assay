// Package cred holds the credentials the desk commands act with: GitHub App
// tokens and GitLab role tokens, their files on disk, and the checks on what git
// would present on a push.
package cred

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const maxResponse = 32 << 20

func readCapped(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxResponse+1))
	if len(raw) > maxResponse {
		return nil, fmt.Errorf("response body exceeds the %d-byte cap — refused, never read as a truncated answer", maxResponse)
	}
	return raw, err
}

func ensureCacheDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err = f.Chmod(0o700); err == nil {
		err = checkPrivateHandle(f, true)
	}
	return errors.Join(err, f.Close())
}

func checkPrivateHandle(f *os.File, dir bool) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if meta, ok := st.Sys().(*syscall.Stat_t); !ok || int(meta.Uid) != os.Geteuid() {
		return fmt.Errorf("%s is not owned by the current user", f.Name())
	}
	perm := st.Mode().Perm()
	if dir && st.IsDir() && perm == 0o700 || !dir && st.Mode().IsRegular() && perm == 0o600 {
		return nil
	}
	return fmt.Errorf("%s must be a private directory (0700) or regular file (0600)", f.Name())
}

func checkPrivatePath(path string, dir bool, want os.FileInfo) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if dir && !st.IsDir() || !dir && !st.Mode().IsRegular() || want != nil && !os.SameFile(st, want) {
		return fmt.Errorf("unexpected file at %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		return errors.Join(fmt.Errorf("%s changed while opening", path), err, f.Close())
	}
	return errors.Join(checkPrivateHandle(f, dir), f.Close())
}

func isPrivateFile(path string, fi os.FileInfo) bool { return checkPrivatePath(path, false, fi) == nil }

func writeNewPrivate(path, content string) (os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if err = checkPrivateHandle(f, false); err == nil {
		_, err = f.WriteString(content)
	}
	if err == nil {
		err = f.Sync()
	}
	st, statErr := f.Stat()
	closeErr := f.Close()
	for _, e := range []error{statErr, closeErr} {
		if err == nil {
			err = e
		}
	}
	if err != nil {
		return nil, errors.Join(err, os.Remove(path))
	}
	return st, nil
}

// replacePrivate swaps in the new content by rename and checks the result.
func replacePrivate(path, content string) (err error) {
	dir := filepath.Dir(path)
	tmp := filepath.Join(dir, "."+filepath.Base(path)+"."+rand.Text()+".tmp")
	st, err := writeNewPrivate(tmp, content)
	if err != nil {
		return fmt.Errorf("prepare temporary file: %w", err)
	}
	renamed := false
	defer func() {
		if !renamed {
			err = errors.Join(err, os.Remove(tmp))
		}
	}()
	if err := checkPrivatePath(tmp, false, st); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename temp over %s: %w", path, err)
	}
	renamed = true
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return checkPrivatePath(path, false, st)
}

func writeCache(path, content string) error {
	if err := ensureCacheDir(filepath.Dir(path)); err != nil {
		return fmt.Errorf("prepare token directory: %w", err)
	}
	return replacePrivate(path, content)
}

func nameOK(s string) bool {
	return s != "" && s != "." && s != ".." && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_')
	}) < 0
}

func allDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// configDirs is empty when the cell's identity home is not usable.
func configDirs() []string {
	if kit.CellIdentityRefusal() != nil {
		return nil
	}
	return kit.ConfigHomeDirs()
}

func cachePath(name string) (string, bool) {
	dirs := configDirs()
	if len(dirs) == 0 || strings.TrimSpace(dirs[0]) == "" {
		return "", false
	}
	return filepath.Join(dirs[0], name), true
}

func findCache(name string) (string, bool) {
	dirs := configDirs()
	for _, d := range dirs {
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, true
		}
	}
	if len(dirs) == 0 {
		return name, false
	}
	return filepath.Join(dirs[0], name), false
}

// The installation id of an App is remembered for a day, per App and account.
func installIDName(app, owner string) string {
	if !nameOK(app) || !nameOK(owner) {
		return ""
	}
	return app + "-install-" + owner
}

func readInstallID(now time.Time, app, owner string) string {
	name := installIDName(app, owner)
	path, found := findCache(name)
	if name == "" || !found {
		return ""
	}
	fi, err := os.Stat(path)
	if err != nil || !isPrivateFile(path, fi) || now.Sub(fi.ModTime()) >= 24*time.Hour {
		return ""
	}
	b, err := os.ReadFile(path)
	if id := strings.TrimSpace(string(b)); err == nil && allDigits(id) {
		return id
	}
	return ""
}

func writeInstallID(app, owner, id string) {
	if name := installIDName(app, owner); name != "" && allDigits(id) {
		if path, ok := cachePath(name); ok {
			_ = writeCache(path, id+"\n")
		}
	}
}

func forgetInstallID(app, owner string) {
	if name := installIDName(app, owner); name != "" {
		for _, dir := range configDirs() {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// installIDFromTokens names the installation whose fresh token file belongs to
// this App and account, when there is exactly one.
func installIDFromTokens(now time.Time, role, app, owner string) string {
	if !nameOK(role) || !nameOK(app) || !nameOK(owner) {
		return ""
	}
	var found []string
	for _, dir := range configDirs() {
		matches, _ := filepath.Glob(filepath.Join(dir, role+"-token-*"))
		for _, m := range matches {
			id := strings.TrimPrefix(filepath.Base(m), role+"-token-")
			if !allDigits(id) || slices.Contains(found, id) {
				continue
			}
			fi, err := os.Stat(m)
			if err == nil && isPrivateFile(m, fi) && now.Sub(fi.ModTime()) < reuseWindow && ownerMatches(m, app, owner) {
				found = append(found, id)
			}
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

func writeOwner(tokenPath, app, owner string) {
	if nameOK(app) && nameOK(owner) {
		_ = writeCache(tokenPath+".owner", app+" "+owner+"\n")
	}
}

func ownerMatches(tokenPath, app, owner string) bool {
	b, _ := os.ReadFile(tokenPath + ".owner")
	f := strings.Fields(string(b))
	return len(f) == 2 && nameOK(f[0]) && nameOK(f[1]) && f[0] == app && strings.EqualFold(f[1], owner)
}

// LinkError refuses a credential file that is a symlink this layout does not have.
type LinkError struct {
	path, reason string
	sameDir      bool
}

func (e *LinkError) Error() string {
	remedy := "remove the link; desktoken writes this cache itself (`desktoken <role> --fresh` removes a link here)"
	if e.sameDir {
		remedy = "point the link at the provisioned token file in the same directory, or replace it with that file"
	}
	return fmt.Sprintf("custody path %s is a symlink %s — %s", e.path, e.reason, remedy)
}

// Lstat reads a credential file's metadata. A symlink is refused, except one to
// a file in the same directory where sameDir allows it.
func Lstat(path string, sameDir bool) (target string, fi os.FileInfo, err error) {
	if fi, err = os.Lstat(path); err != nil {
		return "", nil, err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return path, fi, nil
	}
	refuse := func(reason string) (string, os.FileInfo, error) {
		return "", nil, &LinkError{path: path, reason: reason, sameDir: sameDir}
	}
	if !sameDir {
		return refuse("(this custody file has no link layout)")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return refuse(fmt.Sprintf("that does not resolve (%v)", err))
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return refuse(fmt.Sprintf("whose directory does not resolve (%v)", err))
	}
	if filepath.Dir(resolved) != dir {
		return refuse(fmt.Sprintf("to %s, outside its own directory %s (only a link to a file in the same directory is accepted)", resolved, dir))
	}
	fi, err = os.Lstat(resolved)
	return resolved, fi, err
}

// OwnerOnly refuses a credential file others can read.
func OwnerOnly(path string, fi os.FileInfo) error {
	if perm := fi.Mode().Perm(); perm != 0o600 {
		return fmt.Errorf("custody token file at %s has permissions %04o; must be 0600 — run: chmod 600 %s", path, perm, path)
	}
	return nil
}

// lockFile takes an exclusive lock beside a token file. The caller words the
// three ways it can fail.
func lockFile(path string, wait, poll time.Duration, cannotOpen, cannotLock func(error) error, busy func() error) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, cannotOpen(err)
	}
	deadline := time.Now().Add(wait)
	for {
		err := kit.TryLockExclusive(f)
		if err == nil {
			return func() { _ = kit.UnlockFile(f); _ = f.Close() }, nil
		}
		if !errors.Is(err, kit.ErrLockBusy) {
			_ = f.Close()
			return nil, cannotLock(err)
		}
		if time.Now().After(deadline) {
			_ = f.Close()
			return nil, busy()
		}
		time.Sleep(poll)
	}
}
