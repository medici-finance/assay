package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// admin is git's own directory for one linked worktree. pointer is the .git file it names, as written.
type admin struct {
	dir, pointer string
	err          error // of reading the pointer
}

func (r *repo) admins() ([]admin, error) {
	root := filepath.Join(r.common, "worktrees")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []admin
	for _, e := range entries {
		if e.IsDir() {
			a := admin{dir: filepath.Join(root, e.Name())}
			a.pointer, a.err = readPointer(a.dir)
			out = append(out, a)
		}
	}
	return out, nil
}

func readPointer(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "gitdir"))
	return strings.TrimSpace(string(raw)), err
}

func joined(base, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

const badRegistry = "cannot read the worktree admin registry"

// adminDirs maps worktrees to their admin directories, leaving out any it cannot tell.
func (r *repo) adminDirs() (map[string]string, error) {
	admins, err := r.admins()
	if err != nil && !os.IsNotExist(err) {
		return nil, kit.Unverifiable(badRegistry, err)
	}
	dirs := map[string]string{}
	for _, a := range admins {
		if a.err == nil && a.pointer != "" {
			dirs[resolved(filepath.Dir(joined(a.dir, a.pointer)))] = a.dir
		}
	}
	return dirs, nil
}

// lockTimes maps worktrees to when they were locked. One whose pointer is relative is not found, so its lock never ages.
func (r *repo) lockTimes() map[string]time.Time {
	admins, _ := r.admins()
	times := map[string]time.Time{}
	for _, a := range admins {
		info, err := os.Stat(filepath.Join(a.dir, "locked"))
		if err == nil && a.err == nil && a.pointer != "" {
			times[resolved(filepath.Dir(a.pointer))] = info.ModTime()
		}
	}
	return times
}

// admission is when a verifier's run was admitted to a worktree, or why that is not known.
type admission struct {
	at  time.Time
	err error
}

func (r *repo) admissions() (map[string]admission, error) {
	admins, err := r.admins()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, kit.Unverifiable(badRegistry, err)
	}
	out := map[string]admission{}
	for _, a := range admins {
		info, err := os.Stat(filepath.Join(a.dir, "assay-verifier-attestation.json"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if a.err != nil || a.pointer == "" {
			return nil, kit.Unverifiable("admin entry "+filepath.Base(a.dir)+" holds a verifier admission record but names no worktree", a.err)
		}
		found := admission{err: err}
		if err == nil {
			found.at = info.ModTime()
		}
		out[resolved(filepath.Dir(a.pointer))] = found
	}
	return out, nil
}

func admissionHold(admitted map[string]admission, rt string) string {
	const held = 24 * time.Hour
	a, ok := admitted[rt]
	if !ok {
		return ""
	}
	if a.err != nil {
		return unread + "verifier admission record unreadable: " + a.err.Error()
	}
	age := time.Since(a.at)
	if age >= held {
		return ""
	}
	when := "admitted " + roundAge(age) + " ago"
	if age < 0 {
		when = "admission record dated in the future"
	}
	return "active verifier admission (" + when + "; held for " + held.String() + " after admission, or until `deskwt remove` releases it)"
}

const minIdle = 60 * time.Minute

// idleHold says that git touched a worktree more recently than idle allows, or that this cannot be told.
func idleHold(admin, rt string, idle time.Duration) string {
	newest := time.Time{}
	for i, path := range []string{rt, filepath.Join(admin, "HEAD"), filepath.Join(admin, "index"), filepath.Join(admin, "logs", "HEAD"),
		filepath.Join(admin, "ORIG_HEAD"), filepath.Join(admin, "FETCH_HEAD")} {
		info, err := os.Stat(path)
		if i >= 2 && os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "unverifiable worktree activity: " + err.Error()
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	if age := max(0, time.Since(newest)); age < idle {
		return "active " + roundAge(age) + " ago (inside the " + idle.String() + " --min-idle window)"
	}
	return ""
}

func roundAge(d time.Duration) string {
	if d < time.Minute {
		return "under 1m"
	}
	return d.Round(time.Minute).String()
}

// index is the registry for a decision that needs all of it: one entry it cannot read spoils every answer.
type index struct {
	dirs      map[string]string
	ambiguous map[string]bool
	err       error
}

func strictPointer(p string, err error) (string, error) {
	if err == nil && (!filepath.IsAbs(p) || filepath.Base(p) != ".git") {
		err = errors.New("gitdir must name an absolute .git path")
	}
	if err != nil {
		return "", err
	}
	return resolved(filepath.Dir(p)), nil
}

func (r *repo) index() *index {
	ix := &index{dirs: map[string]string{}, ambiguous: map[string]bool{}}
	admins, err := r.admins()
	ix.err = err
	for _, a := range admins {
		rt, err := strictPointer(a.pointer, a.err)
		if err != nil {
			ix.err = fmt.Errorf("cannot inventory worktree admin pointer %s: %w", a.dir, err)
			continue
		}
		if ix.dirs[rt] != "" {
			ix.ambiguous[rt] = true
		}
		ix.dirs[rt] = a.dir
	}
	return ix
}

// find gives the admin directory of a worktree as it was when the index was read.
func (ix *index) find(rt string) (string, error) {
	switch {
	case ix.err != nil:
		return "", kit.Unverifiable("cannot read the complete worktree admin registry", ix.err)
	case ix.ambiguous[rt]:
		return "", kit.Unverifiable("multiple admin entries point at "+rt, nil)
	case ix.dirs[rt] == "":
		return "", kit.Unverifiable("no admin entry points at "+rt, nil)
	}
	return ix.dirs[rt], nil
}

// confirm is find, reading the entry again.
func (ix *index) confirm(rt string) (string, error) {
	dir, err := ix.find(rt)
	if err != nil {
		return "", err
	}
	raw, err := readPointer(dir)
	if now, bad := strictPointer(raw, err); bad != nil || now != rt {
		return "", kit.Unverifiable("worktree admin identity changed after inventory", err)
	}
	return dir, nil
}

// ownAdmin follows a worktree's .git file, and refuses unless the entry points back.
func (r *repo) ownAdmin(rt string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(rt, ".git"))
	if err != nil {
		return "", kit.Unverifiable("cannot read the worktree's .git file", err)
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir:")
	if target = strings.TrimSpace(target); !ok || target == "" {
		return "", kit.Unverifiable("the worktree's .git file names no admin directory", nil)
	}
	dir := resolved(joined(rt, target))
	if filepath.Dir(dir) != filepath.Join(r.common, "worktrees") {
		return "", kit.Unverifiable("the worktree's admin directory is not under this repository's registry", nil)
	}
	back, err := readPointer(dir)
	if err != nil || back == "" {
		return "", kit.Unverifiable("cannot read the worktree's admin back-pointer", err)
	}
	if resolved(filepath.Dir(joined(dir, back))) != rt {
		return "", kit.Unverifiable("the worktree's admin entry points at another path", nil)
	}
	return dir, nil
}

// headHold says why an entry without a worktree must be kept: dropping it could lose the commit its HEAD names.
// detached judges a HEAD that is a commit.
func (r *repo) headHold(dir, admin string, detached func(head string) string) string {
	raw, err := os.ReadFile(filepath.Join(admin, "HEAD"))
	if err != nil {
		return unread + "cannot read the admin entry's HEAD: " + err.Error()
	}
	head := strings.TrimSpace(string(raw))
	if ref, ok := strings.CutPrefix(head, "ref: "); ok && strings.HasPrefix(ref, "refs/heads/") {
		if _, err := gitIn(dir, "check-ref-format", ref); err != nil {
			return unread + "invalid admin HEAD branch: " + err.Error()
		}
		if _, err := gitIn(dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}"); err != nil {
			return unread + "admin HEAD branch does not resolve to a commit: " + err.Error()
		}
		return ""
	}
	if !kit.IsFullSHA(strings.ToLower(head)) {
		return unread + "the admin entry's HEAD is neither a branch ref nor a commit id"
	}
	return detached(head)
}
