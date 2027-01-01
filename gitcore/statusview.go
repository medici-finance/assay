package gitcore

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

// go-git's Worktree.Status visits every file below the checkout and drops the ignored ones
// afterwards. Two questions do not need that: status runs the same Status over a view of the
// checkout that leaves files out, so the lines and comparisons stay go-git's. DirtyPorcelain does
// not use it: what is below an ignored folder can be the only copy of something, and a caller that
// deletes has to hear of all that go-git finds there.

// QuickDirtyPorcelain is DirtyPorcelain for a caller that only reads the checkout. It does not look
// into an untracked folder that git ignores as a whole, so it misses what is in there, such as
// another worktree, a file that a .gitignore inside the folder takes back in, or a folder that
// cannot be read.
//
// NO DELETION MAY REST ON THIS ANSWER: use DirtyPorcelain before removing anything.
func (r *Repo) QuickDirtyPorcelain() (string, error) {
	st, err := r.status(true)
	if err != nil {
		return "", fmt.Errorf("gitcore: quick status: %w", err)
	}
	var lines []string
	for _, p := range slices.Sorted(maps.Keys(st)) {
		lines = append(lines, fmt.Sprintf("%c%c %s", st[p].Staging, st[p].Worktree, p))
	}
	return strings.Join(lines, "\n"), nil
}

// status reads the checkout through one of the two views.
//
//   - untracked false: only what the index or HEAD names is looked at (trackedView), with the
//     .gitignore files beside it. An untracked file is in the result only as the "??" of a path
//     that HEAD still has, and one that cannot be read no longer makes the answer an error.
//   - untracked true: a folder that git surely ignores, and that holds no tracked file, reads as
//     empty (ignoredView). The folder itself is still opened, and a folder that is looked at and
//     cannot be read is still an error.
func (r *Repo) status(untracked bool) (git.Status, error) {
	if err := r.headTreeComplete(); err != nil { // Status would compare with a part of HEAD
		return nil, err
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return nil, err
	}
	idx, err := r.repo.Storer.Index()
	if err != nil {
		return nil, err
	}
	named := pathSet{"": true}
	for _, e := range idx.Entries {
		named.add(e.Name)
	}
	if untracked {
		wt.Filesystem = newIgnoredView(wt.Filesystem, named)
		return wt.Status()
	}
	if _, err := r.repo.Head(); err == nil {
		entries, err := r.TreeEntries("HEAD", true, false)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			named.add(e.Path)
		}
	} else if !errors.Is(err, plumbing.ErrReferenceNotFound) {
		return nil, err
	}
	wt.Filesystem = trackedView{wt.Filesystem, named}
	return wt.Status()
}

// pathSet holds slash-separated paths and every folder above them. The checkout itself is "".
type pathSet map[string]bool

func (s pathSet) add(p string) {
	for ; !s[p]; p = parentFolder(p) {
		s[p] = true
	}
}

func parentFolder(p string) string { return p[:max(strings.LastIndexByte(p, '/'), 0)] }

// viewPath is the pathSet form of a path go-git passes to a filesystem.
func viewPath(p string) string {
	if p = filepath.ToSlash(filepath.Clean(p)); p == "." {
		return ""
	}
	return p
}

// trackedView lists only the entries that named holds. It goes by the names the disk lists, not by
// a lookup of each name, which a disk that ignores case would answer for another spelling.
type trackedView struct {
	billy.Filesystem
	named pathSet
}

var entryInfo = fs.DirEntry.Info // a test counts the files that are looked at

func (v trackedView) ReadDir(p string) ([]os.FileInfo, error) {
	if _, err := v.Lstat(p); err != nil { // go-git refuses some names: then give its error
		return v.Filesystem.ReadDir(p)
	}
	entries, err := os.ReadDir(filepath.Join(v.Root(), p))
	if err != nil {
		return nil, err
	}
	var infos []os.FileInfo
	for _, e := range entries {
		if !v.named[strings.TrimPrefix(viewPath(p)+"/"+e.Name(), "/")] {
			continue
		}
		fi, err := entryInfo(e)
		if err != nil {
			return nil, err
		}
		infos = append(infos, fi)
	}
	return infos, nil
}

// ignoredView reads as empty each folder that go-git and git both ignore as a whole. The two read
// some lines of a .gitignore differently. Where they may disagree the folder is entered, and the
// answer for what is in it is go-git's.
type ignoredView struct {
	billy.Filesystem
	tracked pathSet
	folders map[string]*ignoreFolder
}

func newIgnoredView(disk billy.Filesystem, tracked pathSet) *ignoredView {
	return &ignoredView{disk, tracked, map[string]*ignoreFolder{}}
}

type ignoreFolder struct {
	rules  []ignoreRule // those that apply here, the strongest last
	own    []ignoreRule // the part of rules that its own .gitignore states
	closed bool         // ignored as a whole, with no tracked file: not entered
	unread bool         // go-git reads no .gitignore from here down, though git may
	nested bool         // in a repository of its own, which git lists by its name alone
}

func (v *ignoredView) ReadDir(p string) ([]os.FileInfo, error) {
	if !v.folder(viewPath(p)).closed {
		return v.Filesystem.ReadDir(p)
	}
	d, err := v.Open(p)
	if err != nil { // a folder that cannot be read stays an error, and the same one
		return v.Filesystem.ReadDir(p)
	}
	return nil, d.Close()
}

func (v *ignoredView) folder(p string) *ignoreFolder {
	if f := v.folders[p]; f != nil {
		return f
	}
	f := &ignoreFolder{}
	v.folders[p] = f
	var domain []string
	if p != "" {
		domain = strings.Split(p, "/")
		up := v.folder(parentFolder(p))
		f.rules = up.rules[:len(up.rules):len(up.rules)]
		f.closed = up.closed || !v.tracked[p] && !up.nested && allIgnored(up.rules, domain)
		// gitignore.ReadPatterns decides where to stop by the parent's own .gitignore alone.
		f.unread = up.unread || lastMatch(up.own, domain) == gitignore.Exclude
		if !f.closed {
			_, err := v.Lstat(v.Join(p, git.GitDirName))
			f.nested = up.nested || !os.IsNotExist(err)
		}
	}
	if !f.closed {
		f.own = v.readRules(p, domain, f.unread)
		f.rules = append(f.rules, f.own...)
	}
	return f
}

// readRules reads the .gitignore of a folder line by line as go-git does. go-git has no other
// ignore file here, as its worktree filesystem refuses .git/info/exclude; git has others, but a
// .gitignore is stronger than they are.
func (v *ignoredView) readRules(folder string, domain []string, unread bool) (rules []ignoreRule) {
	name := v.Join(folder, ".gitignore")
	unknown := ignoreRule{Pattern: noMatch{}, names: []string{"**"}} // may take anything back in
	f, err := v.Open(name)
	if err != nil {
		if !os.IsNotExist(err) || v.tracked[viewPath(name)] { // git may read it from the index
			return []ignoreRule{unknown}
		}
		return nil
	}
	defer func() { _ = f.Close() }()
	fi, err := v.Lstat(name)
	linked := err != nil || !fi.Mode().IsRegular() // git does not follow a link here
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if s := lines.Text(); !strings.HasPrefix(s, "#") && strings.TrimSpace(s) != "" {
			rule := newIgnoreRule(s, domain)
			rule.sure = rule.sure && !linked
			if unread {
				rule.Pattern, rule.sure = noMatch{}, false
			}
			rules = append(rules, rule)
		}
	}
	if lines.Err() != nil { // go-git leaves out the rest of the file
		rules = append(rules, unknown)
	}
	return rules
}

// noMatch stands for a line that go-git does not read.
type noMatch struct{}

func (noMatch) Match([]string, bool) gitignore.MatchResult { return gitignore.NoMatch }

// ignoreRule is one line of a .gitignore. go-git's Pattern matches it as go-git does.
type ignoreRule struct {
	gitignore.Pattern
	above int // how many folders deep its .gitignore is
	// For a line that ignores: whether git ignores each folder that go-git ignores by it, and
	// whether it ends in "/**", which to git is only what is below the folder, not the folder.
	sure, below bool
	// For a line that takes files back in ("!"): its text, cut at the slashes.
	names []string
}

func newIgnoreRule(line string, domain []string) ignoreRule {
	rule := ignoreRule{Pattern: gitignore.ParsePattern(line, domain), above: len(domain)}
	text := strings.TrimRight(strings.TrimPrefix(line, "\ufeff"), " ") // git skips a byte order mark
	text, back := strings.CutPrefix(text, "!")
	names := strings.Split(strings.TrimSuffix(text, "/"), "/")
	if back {
		rule.names = names
		return rule
	}
	rule.sure = plainText(line) && !slices.Contains(names[1:], "") // go-git reads a//b as a/b
	rule.below = len(names) > 1 && names[len(names)-1] == "**"
	return rule
}

// plainText reports whether git and go-git surely read s alike. They differ in how they take [!x],
// a backslash, a "?" for a letter outside ASCII, a byte order mark and a zero byte, and git may spell
// a letter outside ASCII in another way than the disk does. Any other control character counts as
// doubt too.
func plainText(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' || strings.ContainsRune(`\[?`, r) })
}

func lastMatch(rules []ignoreRule, p []string) gitignore.MatchResult {
	for i := len(rules) - 1; i >= 0; i-- {
		if m := rules[i].Match(p, true); m != gitignore.NoMatch {
			return m
		}
	}
	return gitignore.NoMatch
}

// allIgnored reports whether git and go-git surely ignore every untracked file below folder. A line
// that ignores a folder ignores all that is below it, unless a stronger "!" line could match the
// folder or, for go-git, something further down.
func allIgnored(rules []ignoreRule, folder []string) bool {
	for i := len(rules) - 1; i >= 0; i-- {
		if rules[i].takesBack(folder) {
			return false
		}
		if rules[i].ignores(folder) {
			return true
		}
	}
	return false
}

func (r ignoreRule) ignores(folder []string) bool {
	if r.below {
		folder = folder[:len(folder)-1]
	}
	return r.sure && r.Match(folder, true) == gitignore.Exclude
}

// takesBack reports whether a "!" line could match folder, a folder above it or a path below it,
// for git or for go-git; in doubt it says yes.
func (r ignoreRule) takesBack(folder []string) bool {
	if len(r.names) < 2 { // without a slash it is a name at any depth
		return r.names != nil
	}
	rest := folder[r.above:]
	for _, name := range r.names {
		switch {
		case name == "":
			continue
		case len(rest) == 0 || strings.Contains(name, "**") || !plainText(name):
			return true
		}
		// git may be told to ignore case
		if ok, err := path.Match(strings.ToLower(name), strings.ToLower(rest[0])); err == nil && !ok {
			return false
		}
		rest = rest[1:]
	}
	return true
}
