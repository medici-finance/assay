package gitcore

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

// go-git's Worktree.Status visits every file below the checkout and drops the ignored ones
// afterwards. status runs that same Status over a view of the checkout that leaves out what
// cannot change the answer, so every line, comparison and quirk stays go-git's:
//
//   - untracked false: only what the index or HEAD names is looked at (trackedView). An
//     untracked file is in the result only as the "??" of a path that HEAD still has.
//   - untracked true: an ignored folder that holds no tracked file reads as empty (ignoredView).
//
// What is below such a folder is therefore not seen, as git does not see it: a .gitignore that
// takes a file back in, a folder that cannot be read, a folder that go-git refuses by its name.
// The ignored folder itself is still opened, and a folder that is looked at and cannot be read is
// still an error.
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
		wt.Filesystem = &ignoredView{Filesystem: wt.Filesystem, tracked: named, folders: map[string]*ignoreFolder{}}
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

// ignoredView reads as empty each folder in which go-git would drop every file as ignored.
type ignoredView struct {
	billy.Filesystem
	tracked pathSet
	folders map[string]*ignoreFolder
}

type ignoreFolder struct {
	rules  []ignoreRule // those that apply here, the strongest last
	own    []ignoreRule // the part of rules that its own .gitignore states
	closed bool         // ignored as a whole, with no tracked file: not entered
	unread bool         // go-git reads no .gitignore from here down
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
		f.closed = up.closed || !v.tracked[p] && allIgnored(up.rules, domain)
		// gitignore.ReadPatterns decides where to stop by the parent's own .gitignore alone.
		f.unread = up.unread || lastMatch(up.own, domain) == gitignore.Exclude
	}
	if !f.closed && !f.unread {
		f.own = v.readRules(p, domain)
		f.rules = append(f.rules, f.own...)
	}
	return f
}

// readRules reads the .gitignore of a folder as go-git does: one that cannot be read states nothing.
// go-git has no other ignore file here, as its worktree filesystem refuses .git/info/exclude.
func (v *ignoredView) readRules(folder string, domain []string) (rules []ignoreRule) {
	f, err := v.Open(v.Join(folder, ".gitignore"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		if s := lines.Text(); !strings.HasPrefix(s, "#") && strings.TrimSpace(s) != "" {
			rules = append(rules, newIgnoreRule(s, domain))
		}
	}
	return rules
}

// ignoreRule is one line of a .gitignore. go-git's Pattern matches it but does not say what it
// could match further down, so names keeps the text of a line that takes files back in ("!").
type ignoreRule struct {
	gitignore.Pattern
	above int      // how many folders deep its .gitignore is
	names []string // nil for a line that ignores
}

func newIgnoreRule(line string, domain []string) ignoreRule {
	rule := ignoreRule{Pattern: gitignore.ParsePattern(line, domain), above: len(domain)}
	if text, ok := strings.CutPrefix(line, "!"); ok { // cut up as ParsePattern does
		if !strings.HasSuffix(text, `\ `) {
			text = strings.TrimRight(text, " ")
		}
		rule.names = strings.Split(strings.TrimSuffix(text, "/"), "/")
	}
	return rule
}

func lastMatch(rules []ignoreRule, p []string) gitignore.MatchResult {
	for i := len(rules) - 1; i >= 0; i-- {
		if m := rules[i].Match(p, true); m != gitignore.NoMatch {
			return m
		}
	}
	return gitignore.NoMatch
}

// allIgnored reports whether go-git ignores every file below folder. A line that matches a folder
// matches all that is below it, so the strongest such line decides, unless a stronger "!" line
// could match something further down. Then the folder is entered, as go-git takes that file back
// in although git does not.
func allIgnored(rules []ignoreRule, folder []string) bool {
	for i := len(rules) - 1; i >= 0; i-- {
		if m := rules[i].Match(folder, true); m != gitignore.NoMatch {
			return m == gitignore.Exclude
		}
		if rules[i].reachesBelow(folder) {
			return false
		}
	}
	return false
}

// reachesBelow reports whether a "!" line could match a path below folder; in doubt it says yes.
func (r ignoreRule) reachesBelow(folder []string) bool {
	if len(r.names) < 2 { // without a slash it is a name at any depth
		return r.names != nil
	}
	rest := folder[r.above:]
	for _, name := range r.names {
		switch {
		case name == "":
			continue
		case name == "**" || len(rest) == 0:
			return true
		}
		if ok, err := filepath.Match(name, rest[0]); err != nil || !ok {
			return false
		}
		rest = rest[1:]
	}
	return true
}
