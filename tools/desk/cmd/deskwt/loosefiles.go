package main

// loosefiles.go: the one check every arm runs before it deletes a worktree nobody named a
// loss for (plain prune, the dead-session reap, `remove`, `role-clean`).
//
// THE DEFECT. The merged arm of prune, `remove` and `role-clean` asked only whether TRACKED
// files were clean, and the reap arm did not ask about ignored files. A note never added to
// git, or a git-ignored `.env`, was deleted with the tree, and a dry run did not mention it.
//
// THE RULE.
//
//   - An untracked file, an uncommitted change or an untracked nested repository holds the tree.
//   - A git-ignored file holds it too, unless EVERY ignored entry is on the closed list below:
//     things a build or a package manager writes again from what is committed.
//   - What is staged holds it, also where git status takes it for committed (stagedIn).
//   - What git status cannot show holds it: a file marked assume-unchanged or skip-worktree
//     whose content is not what the index records, and a submodule directory with anything
//     in it but a .git file. deskwt's own tracked-status read writes that file for a
//     submodule another checkout initialised, so alone it is no sign of use.
//   - A Git repository started in a directory that has tracked files holds; git lists none.
//   - Git is not started in a tree whose own configuration could name a program, and never
//     enters a submodule: such a tree holds unread (looseconfig.go).
//   - An inventory that fails, warns, or is cut short holds it (could-not-check).
//
// THE CLOSED LIST. It is short on purpose: a missing entry keeps a tree, a wrong one deletes
// somebody's file. Generic names (`build`, `dist`, `bin`, `target`, `out`, `.cache`, `.venv`)
// are not on it as names, because a person can keep hand-made things in such a directory.
//
//   - node_modules/, at any depth: Node's package managers own the name. A file directly
//     inside it that is not a package manager's own state file holds. A file inside a package
//     is taken as that package's, except a dotenv file.
//   - __pycache__/, at any depth, holding only compiled *.pyc files (m.cpython-313.pyc,
//     m.cpython-313.opt-1.pyc). A .DS_Store beside them holds, as it does everywhere else:
//     nothing in a build writes it back.
//   - rebuildableBinDirs: this repository's build output directories, by exact path, holding
//     only executables of its commands: the file starts with an executable's header and the
//     cmd directory beside dist has a directory of its name. A program anywhere else holds.
//
// A dotenv file (.env, .env.local, .envrc, prod.env) is never rebuildable, wherever it is; a
// package's .env.example is. A listed directory that is a symlink, or that contains a Git repository,
// holds.
//
// Tool-owned files need no entry: deskwt and deskdispatch keep a home's receipts, admission
// records, run key and identity in the worktree's admin directory under .git/worktrees, and
// refuse to place outcome records inside a home. The per-run verifier parent is not a
// worktree and is judged by its own marker (verifyparent.go).
//
// THE REMAINING RACE. The check runs when the tree is judged and again just before the
// delete. A file created after that second read, while the recursive delete runs, is lost.

import (
	"crypto/sha1" //nolint:gosec // git's object id, not a security control
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// rebuildableBinDirs are directories the Makefile's build targets fill with one binary per
// command (desk-build, deskd-build).
var rebuildableBinDirs = map[string]bool{
	"tools/desk/dist": true,
	"deskd/dist":      true,
}

// nodeStateFiles are the files npm, yarn and pnpm themselves keep directly in node_modules.
var nodeStateFiles = map[string]bool{
	".package-lock.json":            true,
	".yarn-integrity":               true,
	".yarn-state.yml":               true,
	".modules.yaml":                 true,
	".pnpm-workspace-state-v1.json": true,
}

// pycName matches a compiled module, and the temporary name an interrupted write leaves.
var pycName = regexp.MustCompile(`\.pyc(\.[0-9]+)?$`)

// dotenvName matches a file of settings and secrets; dotenvSample the kind packages publish.
var (
	dotenvName   = regexp.MustCompile(`(?i)^(\.env(rc|[._-].+)?|.+\.env)$`)
	dotenvSample = regexp.MustCompile(`(?i)([._-](example|sample|template)|^(example|sample|template)\.env)$`)
)

// executableHeaders are the first four bytes of the programs Go builds: ELF, and Mach-O in
// both byte orders, both widths and the universal form. Windows' PE is known by two.
var executableHeaders = map[string]bool{
	"\x7fELF":          true,
	"\xfe\xed\xfa\xce": true, "\xce\xfa\xed\xfe": true,
	"\xfe\xed\xfa\xcf": true, "\xcf\xfa\xed\xfe": true,
	"\xca\xfe\xba\xbe": true,
}

// looseNamesShown bounds the paths one reason names.
const looseNamesShown = 5

// looseFiles is what removing a worktree would lose, as slash-separated paths relative to it.
type looseFiles struct{ changed, ignored, nested, hidden, submodules []string }

// reason renders the hold, or "" when there is nothing to lose. It names paths, never content.
func (l looseFiles) reason() string {
	var parts []string
	add := func(what string, paths []string) {
		if len(paths) > 0 {
			parts = append(parts, what+": "+nameSome(paths))
		}
	}
	add("holds uncommitted or untracked files", l.changed)
	add("holds git-ignored payload that is not known build output", l.ignored)
	add("holds Git repositories of their own", l.nested)
	add("holds files whose edits are hidden from git status (assume-unchanged or skip-worktree)", l.hidden)
	if len(l.submodules) > 0 {
		add("holds submodule directories in use", l.submodules)
		parts[len(parts)-1] += " (in each, push its commits and copy out any other file; then run `git submodule deinit` on it here)"
	}
	return strings.Join(parts, "; ")
}

// wayOut is what the person who ran a refused removal does next. A submodule has its own way
// (reason), and deleting its directory would only read as an edit.
func (l looseFiles) wayOut() string {
	files := len(l.changed) + len(l.ignored) + len(l.nested) + len(l.hidden)
	switch {
	case files == 0:
		return "Run this again once that is done"
	case len(l.submodules) > 0:
		return "For the other named paths: commit what should be kept or copy it outside the worktree, and delete them. Then run this again"
	}
	return "Commit what should be kept or copy it outside the worktree, delete the named paths, then run this again"
}

func nameSome(paths []string) string {
	shown := paths[:min(len(paths), looseNamesShown)]
	out := make([]string, len(shown))
	for i, p := range shown {
		if strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) {
			p = strconv.Quote(p) // a newline or escape in a name must not reach the terminal
		}
		out[i] = p
	}
	s := strings.Join(out, ", ")
	if more := len(paths) - len(shown); more > 0 {
		s += fmt.Sprintf(" and %d more", more)
	}
	return s
}

// judgedTree is what the tracked-clean gate found in a worktree just before, and its handle on it.
type judgedTree struct {
	look gitcore.TrackedLook
	repo *gitcore.Repo
}

// looseFilesIn takes the inventory of rt, a linked worktree of the repository whose common Git
// directory is common. seen is what the tracked-clean gate found there just before, or nil to take
// the whole inventory anew, as the last check before a delete does. It is a package-level var so a
// test can count the reads, fail one, or change the tree between the judgement and the delete.
var looseFilesIn = readLooseFiles

// looseHold is looseFilesIn as a hold reason: "" lets the removal go on, and an inventory
// that could not be taken is a hold.
func looseHold(common, rt string, seen *judgedTree) string {
	loose, err := looseFilesIn(common, rt, seen)
	if hold := (configHoldError{}); errors.As(err, &hold) {
		return hold.why
	}
	if err != nil {
		return "could-not-check: untracked and ignored files: " + errText(err)
	}
	return loose.reason()
}

// refuseLooseFiles is looseHold for a verb a person ran: a refusal that says what to do.
func refuseLooseFiles(common, rt string) error {
	loose, err := looseFilesIn(common, rt, nil)
	if hold := (configHoldError{}); errors.As(err, &hold) {
		return deskkit.Refused("refused: " + rt + " was not removed: " + hold.why)
	}
	if err != nil {
		return deskkit.Unverifiable("cannot check "+rt+" for untracked and ignored files before removing it", err)
	}
	if why := loose.reason(); why != "" {
		return deskkit.Refused("refused: " + rt + " " + why + ". Removing it would delete them. " + loose.wayOut())
	}
	return nil
}

func readLooseFiles(common, rt string, seen *judgedTree) (looseFiles, error) {
	admin, err := linkedAdminDir(common, rt)
	if err != nil {
		return looseFiles{}, err
	}
	// An exact look leaves git nothing to add about the tracked files: no submodule, no index mark,
	// nothing staged and no change, and each folder that has one was listed. Git is asked only what
	// it makes of the names beside them. With none it is asked about .git, which it never lists: it
	// still says whether it could read all it goes by, such as the ignore file of the user, and a
	// dry run has to hold what the check before the delete will hold.
	exact := seen != nil && seen.look.Exact
	var l looseFiles
	var index map[string]string
	beside, only := []string{""}, []string(nil)
	if exact {
		if beside = seen.look.Untracked; len(beside) == 0 {
			only = []string{"--", ".git"}
		} else if len(beside) <= looseNamesAsked {
			only = append([]string{"--"}, beside...)
		}
	} else if l, index, err = readLooseIndex(common, admin, rt); err != nil {
		return l, err
	}
	// Command-line settings outrank every config file, so status.showUntrackedFiles, an
	// untracked cache or an fsmonitor program cannot hide a file. With core.ignorecase off,
	// git cannot take an untracked readme.md for the tracked README.md either; on a disk that
	// does not tell them apart, caseAlias drops the second name of the one file.
	status, err := looseGit(common, admin, rt, append([]string{"--literal-pathspecs", "-c", "core.ignorecase=false", "status", "--porcelain=v1", "-z", "--no-renames",
		"--untracked-files=all", "--ignored=matching", "--ignore-submodules=dirty"}, only...)...)
	if err != nil {
		return l, err
	}
	aliases := caseAliases{rt: rt, index: index}
	judged := map[string]bool{} // directories the walk for nested repositories need not enter
	for _, entry := range status {
		if len(entry) < 4 || entry[2] != ' ' {
			return l, errors.New("git status printed an entry this check cannot read")
		}
		rel := entry[3:]
		dir, isDir := strings.CutSuffix(rel, "/")
		if !strings.HasPrefix(entry, "!!") {
			if strings.HasPrefix(entry, "??") {
				if aliases.index == nil { // after an exact look, this is the first need for it
					if _, aliases.index, err = readLooseIndex(common, admin, rt); err != nil {
						return l, err
					}
				}
				if aliases.isTracked(rel) {
					continue
				}
			}
			judged[dir] = isDir
			l.changed = append(l.changed, rel)
			continue
		}
		root := rebuildableRoot(dir)
		if root == "" {
			if empty, err := holdsNoFile(filepath.Join(rt, filepath.FromSlash(rel))); err != nil {
				return l, err
			} else if !empty {
				judged[dir] = isDir
				l.ignored = append(l.ignored, rel)
			}
			continue
		}
		if judged[root] {
			continue
		}
		judged[root] = true
		kept, err := notRebuildable(rt, root)
		if err != nil {
			return l, err
		}
		l.ignored = append(l.ignored, kept...)
	}
	for rel, meta := range index {
		if isGitlink(meta) {
			judged[rel] = true
		}
	}
	if l.nested, err = nestedRepositories(rt, beside, judged); err != nil || exact || l.reason() != "" {
		return l, err
	}
	// Git found nothing, but it takes the word of the index for what is staged (stagedIn).
	l.changed, err = stagedIn(common, admin, rt, seen)
	return l, err
}

// stagedIn lists what is staged in rt by comparing the entries of its index with HEAD.
//
// git status does not: the index notes the tree of each folder, and where the note is HEAD's git
// looks no further. GitPython stages a file and leaves the old notes in place, so git status calls
// the tree clean, and so does the check of its own that `git worktree remove` makes. The entry is
// then the only thing that leads to the content, if the file on disk was changed or deleted since.
func stagedIn(common, admin, rt string, seen *judgedTree) ([]string, error) {
	if seen != nil {
		return stagedPaths(common, admin, rt, seen.repo)
	}
	repo, err := gitcore.Open(rt)
	if err != nil {
		return nil, err
	}
	return stagedPaths(common, admin, rt, repo)
}

// stagedPaths is repo.StagedPaths. Git lists the entries of an index that gitcore does not read.
func stagedPaths(common, admin, rt string, repo *gitcore.Repo) ([]string, error) {
	return repo.StagedPaths(func() (string, error) {
		rows, err := looseGit(common, admin, rt, "ls-files", "--stage", "-z")
		if len(rows) > 0 {
			rows = append(rows, "") // the NUL after the last
		}
		return strings.Join(rows, "\x00"), err
	})
}

// looseNamesAsked bounds the names git is asked about one by one. A command line has a limit, and
// with more of them git may as well go through the whole tree.
const looseNamesAsked = 100

// readLooseIndex reads what git status cannot show from the index: submodules in use, and
// edits hidden by an index mark. It returns the entries too, as path to "tag mode id stage".
func readLooseIndex(common, admin, rt string) (looseFiles, map[string]string, error) {
	var l looseFiles
	entries, err := looseGit(common, admin, rt, "ls-files", "-v", "--stage", "-z", "--no-recurse-submodules")
	if err != nil {
		return l, nil, err
	}
	index := make(map[string]string, len(entries))
	for _, entry := range entries {
		meta, rel, ok := strings.Cut(entry, "\t")
		if !ok || meta == "" {
			return l, nil, errors.New("git ls-files printed an entry this check cannot read")
		}
		index[rel] = meta
		onDisk := filepath.Join(rt, filepath.FromSlash(rel))
		switch tag := meta[0]; {
		case isGitlink(meta):
			// The parent repository's status shows neither a submodule's ignored files nor
			// anything in one that is not initialised, and must not enter it (targetGit).
			if unused, err := isUnusedSubmodule(onDisk); err != nil {
				return l, nil, err
			} else if !unused {
				l.submodules = append(l.submodules, rel)
			}
		case tag == 'S' || (tag >= 'a' && tag <= 'z'): // skip-worktree; lower case: assume-unchanged
			fields := strings.Fields(meta)
			if len(fields) != 4 {
				return l, nil, errors.New("git ls-files printed an entry this check cannot read")
			}
			if same, err := isBlobOrAbsent(onDisk, fields[2]); err != nil {
				return l, nil, err
			} else if !same {
				l.hidden = append(l.hidden, rel)
			}
		}
	}
	return l, index, nil
}

func isGitlink(meta string) bool { return strings.HasPrefix(meta[1:], " 160000 ") }

// caseAliases tells a second spelling of a tracked file from a file of its own.
type caseAliases struct {
	rt     string
	index  map[string]string
	folded map[string][]string // built on the first question; most trees never ask
}

// isTracked reports whether the untracked path rel is a tracked file under another case: the
// index has a name that differs only by case, and both names open the same file.
func (a *caseAliases) isTracked(rel string) bool {
	if a.folded == nil {
		a.folded = map[string][]string{}
		for name := range a.index {
			key := strings.ToLower(name)
			a.folded[key] = append(a.folded[key], name)
		}
	}
	own, err := os.Lstat(filepath.Join(a.rt, filepath.FromSlash(rel)))
	if err != nil {
		return false
	}
	for _, name := range a.folded[strings.ToLower(rel)] {
		if other, err := os.Lstat(filepath.Join(a.rt, filepath.FromSlash(name))); err == nil && os.SameFile(own, other) {
			return true
		}
	}
	return false
}

// nestedRepositories finds every .git entry at or below the paths in under, but rt's own. Git
// lists none of them, so a repository started beside tracked files shows in no status. judged
// directories are skipped: they hold the tree already, or their contents were read.
func nestedRepositories(rt string, under []string, judged map[string]bool) (found []string, err error) {
	visit := func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == rt {
			return nil
		}
		isGit := strings.EqualFold(d.Name(), ".git")
		if !isGit && !d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(rt, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isGit && rel != ".git" {
			found = append(found, rel)
		}
		if d.IsDir() && (isGit || judged[rel]) {
			return fs.SkipDir
		}
		return nil
	}
	for _, rel := range under {
		if err := filepath.WalkDir(filepath.Join(rt, filepath.FromSlash(rel)), visit); err != nil {
			return found, err
		}
	}
	return found, nil
}

// isBlobOrAbsent reports whether p is gone, or its bytes are the blob the index records under
// id. A filter that rewrites a file on checkout makes them differ, which holds.
func isBlobOrAbsent(p, id string) (bool, error) {
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var content []byte
	switch {
	case fi.Mode().IsRegular():
		content, err = os.ReadFile(p)
	case fi.Mode()&fs.ModeSymlink != 0:
		var target string
		target, err = os.Readlink(p)
		content = []byte(target)
	default:
		return false, nil
	}
	if err != nil {
		return false, err
	}
	h := sha1.New()
	if len(id) == sha256.Size*2 {
		h = sha256.New()
	}
	_, _ = fmt.Fprintf(h, "blob %d\x00", len(content)) // a hash never fails a write
	_, _ = h.Write(content)
	return hex.EncodeToString(h.Sum(nil)) == id, nil
}

// looseGit runs one NUL-terminated git listing through targetGit. Git reports a directory it
// cannot open as a warning with exit 0, so any warning fails the read, as does output that
// does not end in NUL.
func looseGit(common, admin, rt string, args ...string) ([]string, error) {
	out, stderr, err := targetGit(common, admin, rt, append([]string{"-c", "core.untrackedCache=false"}, args...)...)
	if errors.As(err, &configHoldError{}) {
		return nil, err
	}
	args = args[slices.IndexFunc(args, func(a string) bool { return a == "status" || a == "ls-files" }):]
	said, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, said)
	}
	if said != "" {
		return nil, fmt.Errorf("git %s could not read everything: %s", args[0], said)
	}
	if out == "" {
		return nil, nil
	}
	if !strings.HasSuffix(out, "\x00") {
		return nil, fmt.Errorf("git %s output is cut short", args[0])
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"), nil
}

// rebuildableRoot returns the closed-list entry rel is or lies in, or "" when it is in none.
func rebuildableRoot(rel string) string {
	for i := 0; i <= len(rel); i++ {
		if i < len(rel) && rel[i] != '/' {
			continue
		}
		prefix := rel[:i]
		if name := path.Base(prefix); name == "node_modules" || name == "__pycache__" || rebuildableBinDirs[prefix] {
			return prefix
		}
	}
	return ""
}

// notRebuildable lists what at root, a closed-list path, is not what the list says it holds.
func notRebuildable(rt, root string) ([]string, error) {
	top := filepath.Join(rt, filepath.FromSlash(root))
	fi, err := os.Lstat(top)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return []string{root}, nil // a file or a symlink standing in for the directory
	}
	var kept []string
	err = filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == top {
			return nil
		}
		rel, err := filepath.Rel(rt, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		name, direct := d.Name(), filepath.Dir(p) == top
		ok := true
		switch path.Base(root) {
		case "node_modules":
			ok = !direct || !d.Type().IsRegular() || nodeStateFiles[name]
		case "__pycache__":
			ok = d.Type().IsRegular() && pycName.MatchString(name)
		default:
			if ok = d.Type().IsRegular(); ok {
				if ok, err = isBuiltCommand(p, filepath.Join(filepath.Dir(top), "cmd")); err != nil {
					return err
				}
			}
		}
		if dotenvName.MatchString(name) && !dotenvSample.MatchString(name) {
			ok = false
		}
		if strings.EqualFold(name, ".git") || (d.IsDir() && isBareRepository(p)) {
			ok = false
		}
		if ok {
			return nil
		}
		kept = append(kept, rel)
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	return kept, err
}

// isBuiltCommand reports whether p is an executable of a command whose source is in cmds.
func isBuiltCommand(p, cmds string) (bool, error) {
	name := strings.TrimSuffix(filepath.Base(p), ".exe")
	if fi, err := os.Stat(filepath.Join(cmds, name)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	} else if !fi.IsDir() {
		return false, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return executableHeaders[string(head)] || string(head[:2]) == "MZ", nil
}

// isUnusedSubmodule reports whether a submodule's directory holds no file, or only the .git
// file that points at its repository.
func isUnusedSubmodule(dir string) (bool, error) {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 1 &&
		entries[0].Name() == ".git" && entries[0].Type().IsRegular() {
		return true, nil
	}
	return holdsNoFile(dir)
}

// isBareRepository reports the three entries git itself requires of a repository directory.
func isBareRepository(dir string) bool {
	for _, name := range []string{"HEAD", "objects", "refs"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// holdsNoFile reports whether p is absent or a directory with nothing but directories under
// it. Git lists an empty ignored directory, and deleting one loses nothing.
func holdsNoFile(p string) (bool, error) {
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil || !fi.IsDir() {
		return false, err
	}
	empty := true
	err = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			empty = false
			return fs.SkipAll
		}
		return nil
	})
	return empty && err == nil, err
}

// porcelainNames is nameSome over the paths of a porcelain status listing.
func porcelainNames(rows string) string {
	var paths []string
	for row := range strings.SplitSeq(rows, "\n") {
		if len(row) > 3 {
			paths = append(paths, row[3:])
		}
	}
	return nameSome(paths)
}
