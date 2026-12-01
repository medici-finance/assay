package main

// verifyparent.go — the verifier-kit home's per-run parent (#7972).
//
// A verifier home placed directly under a sanctioned prefix has no siblings: a Verify row
// that reads `../<repo>/...` resolves to whatever happens to sit beside the prefix. With
// `deskwt add --verify-parent`, the home is instead placed one level down, at
//
//	<repo-root>/.claude/worktrees/verify-<key>/tracker-<name>
//
// and each `--sibling <repo>` is extracted read-only into `verify-<key>/<repo>` from that
// sibling repository's merged main (`git archive` of its refs/remotes/origin/main, never
// its working tree), so `../<repo>` resolves to a snapshot owned by this run alone. An
// empty per-run module-cache directory (`verify-<key>/.modcache`) goes with it.
//
// Placement is unchanged: the path is still handed to pathGuard.check, and the existing
// `<repo-root>/.claude/worktrees/` prefix already admits it. No prefix rule is widened.
//
// The parent is created with an exclusive mkdir, so two runs can never share one, and it
// carries a marker naming its home leaf and its snapshots. Removal (`deskwt remove` of the
// home, or a prune sweep) deletes the parent only when no registered worktree remains
// under it and it holds nothing but the marker, the module cache and the snapshots the
// marker names.

import (
	"archive/tar"
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	verifyParentPrefix = "verify-"
	verifyParentMarker = ".verify-parent"
	verifyModCacheDir  = ".modcache"
	// snapshotMainRef is the merged-main ref a sibling snapshot is cut from, spelled in
	// full so a stray local refs/heads/origin/main can never shadow it.
	snapshotMainRef = "refs/remotes/origin/main"
)

// verifyParentName is the per-run parent directory for a home named name. The key is the
// worktree name less any leading "verify-", so the dispatcher's session-scoped
// `verify-<item>-<session>` name yields `verify-<item>-<session>`, not a doubled prefix.
func verifyParentName(name string) string {
	return verifyParentPrefix + strings.TrimPrefix(name, verifyParentPrefix)
}

// validSiblingName applies the brief grammar's own sibling-name rule (briefdoc), so a
// name deskwt accepts is exactly one a `../<sibling>/<path>` declaration can carry.
func validSiblingName(s string) bool {
	got, _, ok := deskkit.SiblingDeclaration("../" + s + "/x")
	return ok && got == s
}

// siblingSource is one sibling to snapshot: its name, its repository on disk, and the
// merged-main commit resolved before anything was created.
type siblingSource struct{ name, repo, sha string }

// checkSiblingNames refuses a sibling list deskwt cannot place: a name outside the brief
// grammar, a duplicate, or one that would collide with the parent's own entries.
func checkSiblingNames(siblings []string, leaf string) error {
	seen := map[string]bool{}
	for _, s := range siblings {
		switch {
		case !validSiblingName(s):
			return deskkit.Refused("refused: --sibling " + s + " is not a sibling repository name (letters, digits, '.', '_', '-'; not '.', '..' or '.git')")
		case seen[s]:
			return deskkit.Refused("refused: --sibling " + s + " is named twice")
		case s == leaf || s == verifyParentMarker || s == verifyModCacheDir:
			return deskkit.Refused("refused: --sibling " + s + " collides with an entry of the per-run parent")
		}
		seen[s] = true
	}
	return nil
}

// resolveSiblingSources locates each sibling beside the shared checkout (the DESK_ROOTS
// layout) and resolves its merged main to one commit, BEFORE any directory is created. A
// sibling that is not a checkout of its own, or whose merged main does not resolve, is
// could-not-check: a snapshot of anything else would be the local-tree read this exists
// to prevent.
func resolveSiblingSources(guard *pathGuard, siblings []string) ([]siblingSource, error) {
	out := make([]siblingSource, 0, len(siblings))
	for _, s := range siblings {
		repo := filepath.Join(filepath.Dir(guard.sharedCheckout), s)
		if _, err := os.Lstat(filepath.Join(repo, ".git")); err != nil {
			return nil, deskkit.Unverifiable("cannot snapshot sibling "+s+": "+repo+" is not a git checkout", err)
		}
		r := deskkit.Run(deskkit.ToolCall{
			Name: "git", Args: []string{"rev-parse", "--verify", "--quiet", "--end-of-options", snapshotMainRef + "^{commit}"},
			Dir: repo, Env: scrubbedGitEnv(), Start: execCommand,
		})
		sha := strings.TrimSpace(r.Stdout)
		if r.Failed() || !pinnedHeadRe.MatchString(sha) {
			return nil, deskkit.Unverifiable("cannot snapshot sibling "+s+": "+snapshotMainRef+" does not resolve in "+repo+
				" (fetch it first; a snapshot is never cut from a working tree)", nil)
		}
		out = append(out, siblingSource{name: s, repo: repo, sha: sha})
	}
	return out, nil
}

// writeVerifyMarker records the parent's home leaf and snapshots. It is what lets a
// later removal tell this run's entries from anything else in the directory.
func writeVerifyMarker(parent, leaf string, sources []siblingSource) error {
	var b strings.Builder
	fmt.Fprintf(&b, "home %s\n", leaf)
	for _, s := range sources {
		fmt.Fprintf(&b, "sibling %s %s\n", s.name, s.sha)
	}
	return os.WriteFile(filepath.Join(parent, verifyParentMarker), []byte(b.String()), 0o444)
}

// verifyMarker is a parsed marker.
type verifyMarker struct {
	home     string
	siblings map[string]bool
}

func readVerifyMarker(parent string) (verifyMarker, error) {
	m := verifyMarker{siblings: map[string]bool{}}
	f, err := os.Open(filepath.Join(parent, verifyParentMarker))
	if err != nil {
		return m, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		switch {
		case len(fields) == 2 && fields[0] == "home":
			m.home = fields[1]
		case len(fields) == 3 && fields[0] == "sibling":
			m.siblings[fields[1]] = true
		}
	}
	if err := sc.Err(); err != nil {
		return m, err
	}
	if m.home == "" {
		return m, errors.New("marker names no home")
	}
	return m, nil
}

// snapshotSibling extracts src's merged-main commit into dest (which must not exist) and
// makes the result read-only. The archive is read from git's own object store, so
// uncommitted or unpushed local work in the sibling's checkout can never reach it.
func snapshotSibling(src siblingSource, dest string) error {
	if err := os.Mkdir(dest, 0o755); err != nil {
		return deskkit.Unverifiable("cannot create the snapshot directory "+dest, err)
	}
	cmd := execCommand("git", "archive", "--format=tar", "--end-of-options", src.sha)
	cmd.Dir = src.repo
	cmd.Env = scrubbedGitEnv()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return deskkit.Unverifiable("cannot read the archive of sibling "+src.name, err)
	}
	if err := cmd.Start(); err != nil {
		return deskkit.Unverifiable("cannot run git archive for sibling "+src.name, err)
	}
	xerr := extractTar(out, dest)
	_, _ = io.Copy(io.Discard, out)
	werr := cmd.Wait()
	if xerr != nil {
		return deskkit.Unverifiable("cannot extract the snapshot of sibling "+src.name, xerr)
	}
	if werr != nil {
		return deskkit.Unverifiable("git archive failed for sibling "+src.name+": "+strings.TrimSpace(stderr.String()), werr)
	}
	return makeReadOnly(dest)
}

// extractTar writes a git archive stream under dest. Every name must be a clean relative
// path, and no entry may be written through a symlink an earlier entry created.
func extractTar(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := strings.TrimSuffix(h.Name, "/")
		if name == "" || path.IsAbs(name) || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("archive entry %q is not a clean relative path", h.Name)
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if err := noSymlinkAncestor(dest, filepath.Dir(target)); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.FileInfo().Mode()&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				_ = f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("archive entry %q has an unsupported type %q", h.Name, string(h.Typeflag))
		}
	}
}

// noSymlinkAncestor refuses a directory under dest that is reached through a symlink.
func noSymlinkAncestor(dest, dir string) error {
	rel, err := filepath.Rel(dest, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("archive entry escapes %s", dest)
	}
	if rel == "." {
		return nil
	}
	cur := dest
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive entry is written through the symlink %s", cur)
		}
	}
	return nil
}

// makeReadOnly clears every write bit under root (symlinks are left alone; chmod would
// follow them). Directories are changed after their contents.
func makeReadOnly(root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			return nil
		case d.IsDir():
			dirs = append(dirs, p)
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		return os.Chmod(p, fi.Mode().Perm()&^0o222)
	})
	if err != nil {
		return deskkit.Unverifiable("cannot make the snapshot read-only under "+root, err)
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if cerr := os.Chmod(dirs[i], 0o555); cerr != nil {
			return deskkit.Unverifiable("cannot make the snapshot read-only under "+root, cerr)
		}
	}
	return nil
}

// removeVerifyParent restores owner write permission under parent (directories first, so
// their entries can be unlinked; files too, for hosts where a read-only file cannot be
// deleted) and removes it. Symlinks are never followed.
func removeVerifyParent(parent string) error {
	fi, err := os.Lstat(parent)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return deskkit.Unverifiable("cannot read the per-run parent "+parent, err)
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return deskkit.Refused("refused: the per-run parent " + parent + " is not a real directory")
	}
	_ = filepath.WalkDir(parent, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			_ = os.Chmod(p, 0o755)
			return nil
		}
		if fi, ierr := d.Info(); ierr == nil {
			_ = os.Chmod(p, fi.Mode().Perm()|0o200)
		}
		return nil
	})
	if rerr := os.RemoveAll(parent); rerr != nil {
		return deskkit.Unverifiable("failed to remove the per-run parent "+parent, rerr)
	}
	return nil
}

// verifyParentOf returns the per-run parent rt lives in, when it lives in one: rt's
// directory is a `verify-*` child of the resolved worktrees dir carrying a marker.
func verifyParentOf(guard *pathGuard, rt string) (string, bool) {
	parent := filepath.Dir(rt)
	if filepath.Dir(parent) != guard.worktreesDir || !strings.HasPrefix(filepath.Base(parent), verifyParentPrefix) {
		return "", false
	}
	if fi, err := os.Lstat(filepath.Join(parent, verifyParentMarker)); err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	return parent, true
}

// verifyParentHold says why parent must NOT be removed, or "" when it may be: a
// registered worktree still lives under it, its marker is unreadable, or it holds an
// entry the marker does not name (the home leaf included — a home directory that is
// present but unregistered may hold work no gate has judged).
//
// homeGoing admits the marker's own home leaf: a --dry-run sweep's would-removed home is
// still on disk.
func verifyParentHold(parent string, registered map[string]bool, homeGoing bool) string {
	for rt := range registered {
		if rt == parent || strings.HasPrefix(rt, parent+string(filepath.Separator)) {
			return "per-run parent still holds the registered worktree " + rt
		}
	}
	m, err := readVerifyMarker(parent)
	if err != nil {
		return "per-run parent marker unreadable: " + errText(err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return "per-run parent unreadable: " + errText(err)
	}
	var stray []string
	for _, e := range entries {
		n := e.Name()
		if n == verifyParentMarker || n == verifyModCacheDir || m.siblings[n] || (homeGoing && n == m.home) {
			continue
		}
		stray = append(stray, n)
	}
	if len(stray) > 0 {
		sort.Strings(stray)
		return "per-run parent holds entries its marker does not name: " + strings.Join(stray, ", ")
	}
	return ""
}

// cleanVerifyParent removes parent once its home is gone, under verifyParentHold. It
// returns (removed, hold reason, error).
func cleanVerifyParent(guard *pathGuard, dir, parent string) (bool, string, error) {
	registered, err := guard.worktreePaths(dir)
	if err != nil {
		return false, "", err
	}
	if why := verifyParentHold(parent, registered, false); why != "" {
		return false, why, nil
	}
	if err := removeVerifyParent(parent); err != nil {
		return false, "", err
	}
	return true, "", nil
}

// sweepVerifyParents is prune's half: every marked `verify-*` parent under the worktrees
// dir with no registered worktree in it. A parent whose home this sweep removed is cleared
// at once; any other is cleared only once its marker is older than the fresh-worktree
// window, so a `deskwt add` still extracting snapshots is never swept. Content holds are
// reported as skips; under dry-run nothing is deleted.
func sweepVerifyParents(guard *pathGuard, dir string, removedHomes []string, dryRun bool, now time.Time) (int, []skipEntry, []string) {
	entries, err := os.ReadDir(guard.worktreesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil, nil
		}
		return 0, nil, []string{"could-not-check: per-run verifier parents: " + errText(err)}
	}
	registered, err := guard.worktreePaths(dir)
	if err != nil {
		return 0, nil, []string{"could-not-check: per-run verifier parents: " + errText(err)}
	}
	justRemoved := map[string]bool{}
	for _, rt := range removedHomes {
		if p, ok := verifyParentOf(guard, rt); ok {
			justRemoved[p] = true
		}
		if dryRun {
			// A would-removal is still registered under --dry-run; count its parent as
			// the live sweep would, once that home is gone.
			delete(registered, rt)
		}
	}
	removed := 0
	var skips []skipEntry
	var warns []string
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), verifyParentPrefix) {
			continue
		}
		parent := filepath.Join(guard.worktreesDir, e.Name())
		fi, merr := os.Lstat(filepath.Join(parent, verifyParentMarker))
		if merr != nil || !fi.Mode().IsRegular() {
			continue
		}
		if !justRemoved[parent] && now.Sub(fi.ModTime()) < freshWorktreeSafetyWindow {
			continue
		}
		if why := verifyParentHold(parent, registered, dryRun && justRemoved[parent]); why != "" {
			if !strings.HasPrefix(why, "per-run parent still holds the registered worktree") {
				skips = append(skips, skipEntry{parent, why})
			}
			continue
		}
		if dryRun {
			removed++
			continue
		}
		if rerr := removeVerifyParent(parent); rerr != nil {
			warns = append(warns, "per-run verifier parent "+parent+" could not be removed: "+errText(rerr))
			continue
		}
		removed++
	}
	return removed, skips, warns
}

// provisionVerifyParent creates parent EXCLUSIVELY (an existing one belongs to another
// run), writes its marker, extracts each sibling's read-only snapshot and makes the empty
// module cache. Any failure removes the parent. It returns the line add reports.
func provisionVerifyParent(guard *pathGuard, parent, leaf string, sources []siblingSource) (string, error) {
	if err := os.MkdirAll(guard.worktreesDir, 0o755); err != nil {
		return "", deskkit.Unverifiable("cannot create the sanctioned worktree parent dir "+guard.worktreesDir, err)
	}
	if err := os.Mkdir(parent, 0o755); err != nil {
		if os.IsExist(err) {
			return "", deskkit.Refused("refused: per-run parent already exists (never clobbered): " + parent)
		}
		return "", deskkit.Unverifiable("cannot create the per-run parent "+parent, err)
	}
	fail := func(err error) (string, error) {
		if rerr := removeVerifyParent(parent); rerr != nil {
			return "", fmt.Errorf("%w; rollback of the per-run parent failed: %v", err, rerr)
		}
		return "", err
	}
	if err := writeVerifyMarker(parent, leaf, sources); err != nil {
		return fail(deskkit.Unverifiable("cannot write the per-run parent marker in "+parent, err))
	}
	parts := []string{"per-run parent " + parent}
	for _, s := range sources {
		if err := snapshotSibling(s, filepath.Join(parent, s.name)); err != nil {
			return fail(err)
		}
		parts = append(parts, "sibling ../"+s.name+" = read-only snapshot of "+snapshotMainRef+" @ "+s.sha)
	}
	if err := os.Mkdir(filepath.Join(parent, verifyModCacheDir), 0o755); err != nil {
		return fail(deskkit.Unverifiable("cannot create the per-run module cache in "+parent, err))
	}
	parts = append(parts, "module cache "+filepath.Join(parent, verifyModCacheDir))
	return strings.Join(parts, "; "), nil
}

// clearParentAfterRemove is remove's half: once the home at rt is gone, its per-run
// parent (if it lives in one) goes too. A hold keeps the parent and is reported on stderr
// — the home's removal stands; a parent that cannot be deleted is could-not-check.
func clearParentAfterRemove(guard *pathGuard, dir, rt string) (string, error) {
	parent, ok := verifyParentOf(guard, rt)
	if !ok {
		return "", nil
	}
	removed, why, err := cleanVerifyParent(guard, dir, parent)
	if err != nil {
		return "", err
	}
	if !removed {
		fmt.Fprintln(os.Stderr, "deskwt: kept the per-run parent "+parent+": "+why)
		return "; per-run parent kept (" + why + ")", nil
	}
	return "; per-run parent " + parent + " removed", nil
}

// verifyParentSegment is prune's summary segment, present only when a parent went.
func verifyParentSegment(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(", verify-parents-removed %d", n)
}
