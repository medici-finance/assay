package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A verifier's home may have a parent directory of its own, .claude/worktrees/verify-<key>, that also holds read-only
// snapshots of sibling repositories, a module cache, and the marker that names them.
const (
	parentPrefix = "verify-"
	markerFile   = ".verify-parent"
	moduleCache  = ".modcache"
	parentExists = "refused: per-run parent already exists (never clobbered): "
	// notARepo stops git, run in the parent, from finding the shared checkout above it.
	notARepo = "gitdir: .git/verify-snapshot-is-not-a-repository\n"
)

type snapshot struct{ name, repo, commit string }

func checkSiblingNames(names []string, home string) error {
	for i, name := range names {
		sibling, _, ok := briefdoc.SiblingDeclaration("../" + name + "/x")
		why := ""
		switch {
		case !ok || sibling != name:
			why = "is not a sibling repository name (letters, digits, '.', '_', '-'; not '.', '..' or '.git')"
		case slices.Contains(names[:i], name):
			why = "is named twice"
		case name == home || name == markerFile || name == moduleCache:
			why = "collides with an entry of the per-run parent"
		default:
			continue
		}
		return kit.Refused("refused: --sibling " + name + " " + why)
	}
	return nil
}

func (r *repo) findSiblings(names []string) (found []snapshot, err error) {
	for _, name := range names {
		dir := filepath.Join(filepath.Dir(r.shared), name)
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
			return nil, kit.Unverifiable("cannot snapshot sibling "+name+": "+dir+" is not a git checkout", err)
		}
		run := kit.Run(kit.ToolCall{Name: "git", Dir: dir, Env: bareEnv(),
			Args: []string{"rev-parse", "--verify", "--quiet", "--end-of-options", mainRef + "^{commit}"}})
		if run.Failed() || !fullCommit.MatchString(run.Stdout) {
			return nil, kit.Unverifiable("cannot snapshot sibling "+name+": "+mainRef+" does not resolve in "+dir+
				" (fetch it first; a snapshot is never cut from a working tree)", nil)
		}
		found = append(found, snapshot{name, dir, run.Stdout})
	}
	return found, nil
}

// withoutParent deletes a parent whose making failed.
func withoutParent(parent string, cause error) error {
	if err := deleteParent(parent); err != nil {
		return fmt.Errorf("%w; rollback of the per-run parent failed: %v", cause, err)
	}
	return cause
}

func (r *repo) makeRunParent(parent, home string, snapshots []snapshot) (detail string, err error) {
	if err := makeParent(parent); err != nil {
		return "", err
	}
	if err := os.Mkdir(parent, 0o755); os.IsExist(err) {
		return "", kit.Refused(parentExists + parent)
	} else if err != nil {
		return "", kit.Unverifiable("cannot create the per-run parent "+parent, err)
	}
	defer func() {
		if err != nil {
			err = withoutParent(parent, err)
		}
	}()
	boundary := filepath.Join(parent, ".git")
	if err := writeNew(boundary, notARepo); err != nil {
		return "", kit.Unverifiable("cannot write the git boundary "+boundary, err)
	}
	marker := "home " + home + "\n"
	parts := []string{"per-run parent " + parent}
	for _, s := range snapshots {
		marker += "sibling " + s.name + " " + s.commit + "\n"
		parts = append(parts, "sibling ../"+s.name+" = read-only snapshot of "+mainRef+" @ "+s.commit)
	}
	if err := os.WriteFile(filepath.Join(parent, markerFile), []byte(marker), 0o444); err != nil {
		return "", kit.Unverifiable("cannot write the per-run parent marker in "+parent, err)
	}
	for _, s := range snapshots {
		if err := s.cut(filepath.Join(parent, s.name)); err != nil {
			return "", err
		}
	}
	cache := filepath.Join(parent, moduleCache)
	if err := os.Mkdir(cache, 0o755); err != nil {
		return "", kit.Unverifiable("cannot create the per-run module cache in "+parent, err)
	}
	return strings.Join(append(parts, "module cache "+cache), "; "), nil
}

func writeNew(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if closed := f.Close(); err == nil {
		err = closed
	}
	return err
}

// cut checks the sibling's commit out into dest, and proves that nothing in it leads elsewhere.
func (s snapshot) cut(dest string) error {
	if err := os.Mkdir(dest, 0o755); err != nil {
		return kit.Unverifiable("cannot create the snapshot directory "+dest, err)
	}
	if err := git.CheckOutCommit(s.repo, dest, s.commit, mainRef); err != nil {
		return kit.Unverifiable("cannot check out the snapshot of sibling "+s.name+" at "+s.commit, err)
	}
	what := "snapshot of sibling " + s.name + " at " + dest
	bad := func(why string, err error) error {
		return kit.Unverifiable(what+" is not a git checkout of "+s.commit+": "+why, err)
	}
	own := filepath.Join(dest, ".git")
	if info, err := os.Lstat(own); err != nil || !info.IsDir() {
		return bad("it has no repository directory of its own", err)
	}
	checkout, err := git.Open(dest)
	if err != nil {
		return bad("cannot open it", err)
	}
	for _, rev := range []string{"HEAD", mainRef} {
		id, err := checkout.Resolve(rev)
		if err != nil {
			return bad(rev+" does not resolve", err)
		}
		if id != s.commit {
			return bad(rev+" is "+id, nil)
		}
	}
	escapes := func(rel, why string, err error) error { return kit.Unverifiable(what+" entry "+rel+" "+why, err) }
	root, err := filepath.EvalSymlinks(dest)
	if err != nil {
		return escapes(".", "cannot be resolved", err)
	}
	if err := filepath.WalkDir(dest, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == own {
			return filepath.SkipDir
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		rel, _ := filepath.Rel(dest, path)
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return escapes(rel, "cannot be confirmed inside the snapshot", err)
		}
		if target != root && !inside(target, root) {
			return escapes(rel, "resolves outside the snapshot", nil)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := makeReadOnly(dest); err != nil {
		return kit.Unverifiable("cannot make the snapshot read-only under "+dest, err)
	}
	return nil
}

func makeReadOnly(root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.Chmod(path, info.Mode().Perm()&^0o222)
	})
	for _, dir := range slices.Backward(dirs) {
		if err != nil {
			break
		}
		err = os.Chmod(dir, 0o555)
	}
	return err
}

func deleteParent(parent string) error {
	info, err := os.Lstat(parent)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return kit.Unverifiable("cannot read the per-run parent "+parent, err)
	}
	if !info.IsDir() {
		return kit.Refused("refused: the per-run parent " + parent + " is not a real directory")
	}
	_ = filepath.WalkDir(parent, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			_ = os.Chmod(path, 0o755)
		} else if info, err := d.Info(); err == nil {
			_ = os.Chmod(path, info.Mode().Perm()|0o200)
		}
		return nil
	})
	if err := os.RemoveAll(parent); err != nil {
		return kit.Unverifiable("failed to remove the per-run parent "+parent, err)
	}
	return nil
}

// marked says when a per-run parent was made. A directory without a marker is not one.
func marked(parent string) (made time.Time, ok bool) {
	info, err := os.Lstat(filepath.Join(parent, markerFile))
	if err != nil || !info.Mode().IsRegular() {
		return made, false
	}
	return info.ModTime(), true
}

// parentOf is the per-run parent of a home, or "".
func (r *repo) parentOf(rt string) string {
	parent := filepath.Dir(rt)
	if filepath.Dir(parent) != r.trees || !strings.HasPrefix(filepath.Base(parent), parentPrefix) {
		return ""
	}
	if _, ok := marked(parent); !ok {
		return ""
	}
	return parent
}

const stillRegistered = "per-run parent still holds the registered worktree "

// parentHold says why a parent must stay. leaving is set while its home is still there but about to go.
func parentHold(parent string, registered map[string]bool, leaving bool) string {
	for rt := range registered {
		if rt == parent || inside(rt, parent) {
			return stillRegistered + rt
		}
	}
	names, home, err := readMarker(parent)
	if err != nil {
		return "per-run parent marker unreadable: " + err.Error()
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return "per-run parent unreadable: " + err.Error()
	}
	names = append(names, markerFile, moduleCache, ".git")
	if leaving {
		names = append(names, home)
	}
	var strays []string
	for _, e := range entries {
		if !slices.Contains(names, e.Name()) {
			strays = append(strays, e.Name())
		}
	}
	if strays != nil {
		return "per-run parent holds entries its marker does not name: " + strings.Join(strays, ", ")
	}
	return ""
}

func readMarker(parent string) (siblings []string, home string, err error) {
	f, err := os.Open(filepath.Join(parent, markerFile))
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		switch words := strings.Fields(lines.Text()); {
		case len(words) == 2 && words[0] == "home":
			home = words[1]
		case len(words) == 3 && words[0] == "sibling":
			siblings = append(siblings, words[1])
		}
	}
	if err = lines.Err(); err == nil && home == "" {
		err = errors.New("marker names no home")
	}
	return siblings, home, err
}

// dropParent deletes the per-run parent of a home just removed, and says what it did.
func (r *repo) dropParent(rt string) (string, error) {
	parent := r.parentOf(rt)
	if parent == "" {
		return "", nil
	}
	set, err := r.registered()
	if err != nil {
		return "", err
	}
	if why := parentHold(parent, set, false); why != "" {
		say("kept the per-run parent %s: %s", parent, why)
		return "; per-run parent kept (" + why + ")", nil
	}
	if err := deleteParent(parent); err != nil {
		return "", err
	}
	return "; per-run parent " + parent + " removed", nil
}

// parents deletes the per-run parents that no longer have a home, once they are not new.
func (s *sweep) parents() {
	const what = unread + "per-run verifier parents: "
	entries, err := os.ReadDir(s.trees)
	if os.IsNotExist(err) {
		return
	}
	var set map[string]bool
	if err == nil {
		set, err = s.registered()
	}
	if err != nil {
		s.warn("%s", what+err.Error())
		return
	}
	left := map[string]bool{}
	for _, rt := range s.gone {
		left[s.parentOf(rt)] = true
		if s.dryRun {
			delete(set, rt)
		}
	}
	for _, e := range entries {
		parent := filepath.Join(s.trees, e.Name())
		made, ok := marked(parent)
		if !e.IsDir() || !strings.HasPrefix(e.Name(), parentPrefix) || !ok || !left[parent] && time.Since(made) < freshWindow {
			continue
		}
		if why := parentHold(parent, set, s.dryRun && left[parent]); why != "" {
			if !strings.HasPrefix(why, stillRegistered) {
				s.skip(parent, why)
			}
			continue
		}
		if !s.dryRun {
			if err := deleteParent(parent); err != nil {
				s.warn("per-run verifier parent %s could not be removed: %v", parent, err)
				continue
			}
		}
		s.parentsGone++
	}
}
