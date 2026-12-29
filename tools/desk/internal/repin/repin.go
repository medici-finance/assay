package repin

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// ErrNotYet: something that Rules.Wait names is not there yet.
var ErrNotYet = errors.New("not yet")

// ErrDone: the repository already pins this release, or a newer one.
var ErrDone = errors.New("already pinned")

// ErrDiffers: the pull request is not what the release and the rules give.
var ErrDiffers = errors.New("the pull request is not the recomputed one")

// ErrUnread: something could not be read, so nothing is known about the pull request.
var ErrUnread = errors.New("could not be read")

func unread(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrUnread, err)
}

// file returns the text of the file at p in rev. That there is none is an answer, and any other
// error is ErrUnread.
func file(r *gitcore.Repo, rev, p string) (string, error) {
	id, err := r.EntryID(rev, p)
	switch {
	case err != nil:
		return "", unread(err)
	case id == "":
		return "", fmt.Errorf("there is no %s in %s", p, rev)
	case !strings.HasPrefix(id, "100"):
		return "", fmt.Errorf("%s in %s is not a file", p, rev)
	}
	text, err := r.FileAt(rev, p)
	return text, unread(err)
}

// entry returns the object id of what lies at p in rev, in the same way.
func entry(r *gitcore.Repo, rev, p string) (string, error) {
	id, err := r.EntryID(rev, p)
	if err != nil {
		return "", unread(err)
	}
	if id == "" {
		return "", fmt.Errorf("there is no %s in %s", p, rev)
	}
	_, id, _ = strings.Cut(id, " ")
	return id, nil
}

// Input is what a change is made from. Repo holds Base and, if there is one, Record.
type Input struct {
	Repo    *gitcore.Repo
	Base    string // full commit id; its rules file counts
	Release Release
	// Source reads a file of assay at the release's commit, for mirrors.
	Source func(path string) ([]byte, error)
	// Record returns the commit with the smoke test's record, which lies on branch, once it has
	// checked that r names the account that vouches for it.
	Record func(r *RecordRules, branch string) (string, error)
}

// Change is a finished change.
type Change struct {
	Head        string
	Old         string
	Commits     []string
	Title, Body string
	Author      string   // "name <address>" of every commit
	Paths       []string // every path that it reads or changes, the rules file included
	globs       []string // the patterns of files that it deletes
}

type build struct {
	Input
	rel    Release
	rules  *Rules
	old    string
	record string
	report string
	taken  map[string]string
	made   []string
	paths  map[string]bool
	globs  []string
}

// Build makes the commits on top of in.Base and returns the last one. It writes objects into
// in.Repo and moves no branch. With ErrDone it still says whose the commits would be.
func Build(in Input) (Change, error) {
	b := &build{Input: in, rel: in.Release, paths: map[string]bool{RulesPath: true}, taken: map[string]string{}}
	c, err := b.run()
	if err != nil {
		return Change{Author: c.Author}, fmt.Errorf("%s: %w", in.Release.Tag, err)
	}
	return c, nil
}

func (b *build) run() (Change, error) {
	none := Change{}
	if b.rel.Commit == "" {
		return none, errors.New("the release was not checked")
	}
	raw, err := file(b.Repo, b.Base, RulesPath)
	if err != nil {
		return none, err
	}
	if b.rules, err = ParseRules([]byte(raw)); err != nil {
		return none, err
	}
	if b.old, err = b.find(b.Base, b.rules.Pinned); err != nil {
		return none, err
	}
	newer, err := isNewer(b.rel.Tag, b.old)
	if err != nil {
		return none, err
	}
	if !newer {
		return Change{Author: b.author()}, fmt.Errorf("%s is pinned: %w", b.old, ErrDone)
	}
	for _, w := range b.rules.Wait {
		if _, err := b.find(b.Base, w); err != nil {
			if errors.Is(err, ErrUnread) {
				return none, err
			}
			return none, fmt.Errorf("%w: %w", ErrNotYet, err)
		}
	}
	if b.rules.Record != nil {
		if err := b.readRecord(); err != nil {
			return none, fmt.Errorf("the smoke test's record: %w", err)
		}
	}
	at := b.Base
	for i, c := range b.rules.Commits {
		if at, err = b.commit(at, c); err != nil {
			return none, fmt.Errorf("commit %d: %w", i+1, err)
		}
		b.made = append(b.made, at)
	}
	ch := Change{Head: at, Old: b.old, Commits: b.made, Author: b.author(), globs: b.globs}
	if ch.Title, err = b.expand(b.rules.Pull.Title, plain); err != nil {
		return none, err
	}
	if ch.Body, err = b.expand(b.rules.Pull.Body, plain); err != nil {
		return none, err
	}
	for p := range b.paths {
		ch.Paths = append(ch.Paths, p)
	}
	sort.Strings(ch.Paths)
	return ch, nil
}

func (b *build) author() string { return b.rules.Author.Name + " <" + b.rules.Author.Email + ">" }

// find returns the only group (or, without one, the whole) of the only match.
func (b *build) find(rev string, p Place) (string, error) {
	b.paths[p.Path] = true
	text, err := file(b.Repo, rev, p.Path)
	if err != nil {
		return "", err
	}
	return b.one(p.Path, text, p.Find)
}

func (b *build) one(where, text, find string) (string, error) {
	re, err := b.expression(find)
	if err != nil {
		return "", fmt.Errorf("%s: %w", where, err)
	}
	m := re.FindAllStringSubmatch(text, 2)
	if len(m) != 1 {
		return "", fmt.Errorf("%s: %q stands there %s", where, re, times(len(m)))
	}
	return m[0][re.NumSubexp()], nil
}

func times(n int) string {
	if n == 0 {
		return "nowhere instead of once"
	}
	return "more than once"
}

func (b *build) expression(s string) (*regexp.Regexp, error) {
	s, err := b.expand(s, regexp.QuoteMeta)
	if err != nil {
		return nil, err
	}
	return regexp.Compile(s)
}

func (b *build) readRecord() error {
	r := b.rules.Record
	if b.Record == nil {
		return errors.New("there is no way to it")
	}
	branch, err := b.expand(r.Branch, plain)
	if err != nil {
		return err
	}
	at, err := b.Record(r, branch)
	if err != nil {
		return err
	}
	pattern, err := b.expand(r.Report, plain)
	if err != nil {
		return err
	}
	found, err := glob(b.Repo, at, pattern)
	if err != nil {
		return err
	}
	if len(found) != 1 {
		return fmt.Errorf("%d files match %s", len(found), pattern)
	}
	b.record, b.report = at, found[0]
	text, err := file(b.Repo, at, b.report)
	if err != nil {
		return err
	}
	for name, find := range r.Take {
		if b.taken[name], err = b.one(b.report, text, find); err != nil {
			return err
		}
	}
	for _, find := range r.Refuse {
		re, err := b.expression(find)
		if err != nil {
			return err
		}
		if m := re.FindString(text); m != "" {
			return fmt.Errorf("%s says %q, which needs a person", b.report, m)
		}
	}
	for _, p := range r.Same {
		b.paths[p] = true
		there, err := entry(b.Repo, at, p)
		if err != nil {
			return err
		}
		here, err := entry(b.Repo, b.Base, p)
		if err != nil {
			return err
		}
		if there != here {
			return fmt.Errorf("%s has changed since the test ran", p)
		}
	}
	return nil
}

// glob returns the files at rev that match pattern, whose folder is plain.
func glob(r *gitcore.Repo, rev, pattern string) ([]string, error) {
	dir, name := path.Split(pattern)
	if strings.ContainsAny(dir, `*?[\`) {
		return nil, fmt.Errorf("%s: only the last part may be a pattern", pattern)
	}
	files, err := r.Files(rev)
	if err != nil {
		return nil, unread(err)
	}
	var out []string
	for _, f := range files {
		d, n := path.Split(f)
		if d != dir {
			continue
		}
		ok, err := path.Match(name, n)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func (b *build) commit(parent string, c CommitRule) (string, error) {
	var changes []gitcore.TreeChange
	for _, e := range c.Edits {
		p, err := b.expand(e.Path, plain)
		if err != nil {
			return "", err
		}
		if e.Delete {
			b.globs = append(b.globs, p)
		} else {
			b.paths[p] = true
		}
		more, err := b.edit(parent, p, e)
		if err != nil {
			return "", fmt.Errorf("%s: %w", p, err)
		}
		// Who may be merged without a person is decided in that file, so a person changes it.
		if slices.ContainsFunc(more, func(c gitcore.TreeChange) bool { return c.Path == RulesPath }) {
			return "", fmt.Errorf("%s: this file is changed by a person only", RulesPath)
		}
		changes = append(changes, more...)
	}
	msg, err := b.expand(c.Message, plain)
	if err != nil {
		return "", err
	}
	id, err := b.Repo.CommitTree(gitcore.TreeCommit{Parent: parent, Message: msg, Name: b.rules.Author.Name, Email: b.rules.Author.Email, When: b.rel.Time, Changes: changes})
	if errors.Is(err, gitcore.ErrObjects) {
		err = unread(err)
	}
	return id, err
}

func (b *build) edit(at, p string, e Edit) ([]gitcore.TreeChange, error) {
	content := func(s string) ([]gitcore.TreeChange, error) {
		return []gitcore.TreeChange{{Path: p, Content: []byte(s)}}, nil
	}
	if e.Delete {
		files, err := glob(b.Repo, at, p)
		if err != nil {
			return nil, err
		}
		var out []gitcore.TreeChange
		for _, f := range files {
			out = append(out, gitcore.TreeChange{Path: f, Delete: true})
		}
		return out, nil
	}
	if e.Record != "" {
		from, err := b.expand(e.Record, plain)
		if err != nil {
			return nil, err
		}
		id, err := entry(b.Repo, b.record, from)
		if err != nil {
			return nil, err
		}
		return []gitcore.TreeChange{{Path: p, Object: id}}, nil
	}
	if e.New != "" {
		if there, err := b.Repo.EntryID(at, p); err != nil {
			return nil, unread(err)
		} else if there != "" {
			return nil, errors.New("is there already")
		}
		s, err := b.expand(e.New, plain)
		if err != nil {
			return nil, err
		}
		return content(s)
	}
	old, err := file(b.Repo, at, p)
	if err != nil {
		return nil, err
	}
	switch {
	case e.Mirror != "":
		if b.Source == nil {
			return nil, errors.New("the files of the release's commit were not given")
		}
		raw, err := b.Source(e.Mirror)
		if err != nil {
			return nil, unread(err)
		}
		return content(string(raw))
	case e.Write != "":
		s, err := b.expand(e.Write, plain)
		if err != nil {
			return nil, err
		}
		return content(s)
	}
	for _, r := range e.Replace {
		re, err := b.expression(r.Find)
		if err != nil {
			return nil, err
		}
		found := re.FindAllStringSubmatchIndex(old, -1)
		if len(found) != r.Count {
			return nil, fmt.Errorf("%q stands there %d times instead of %d", re, len(found), r.Count)
		}
		var out strings.Builder
		last := 0
		for _, m := range found {
			with, err := b.fill(r.With, func(s string) string { return string(re.ExpandString(nil, s, old, m)) }, plain)
			if err != nil {
				return nil, err
			}
			out.WriteString(old[last:m[0]] + with)
			last = m[1]
		}
		old = out.String() + old[last:]
	}
	if e.Append != "" {
		if !strings.HasSuffix(old, "\n") {
			return nil, errors.New("does not end with a line break")
		}
		s, err := b.expand(e.Append, plain)
		if err != nil {
			return nil, err
		}
		old += s
	}
	return content(old)
}

// Check proves that head is what Build makes from the same release and the same rules, and
// that this still fits main. in.Base is the merge base of head and main, as the forge gives it.
func Check(in Input, head, main string) (Change, error) {
	c, err := Build(in)
	if err != nil {
		return Change{}, err
	}
	if c.Head != head {
		return Change{}, fmt.Errorf("%w: %s gives %s on %s, and its head is %s", ErrDiffers, in.Release.Tag, c.Head, in.Base, head)
	}
	for _, p := range c.Paths {
		then, err := in.Repo.EntryID(in.Base, p)
		if err != nil {
			return Change{}, unread(err)
		}
		now, err := in.Repo.EntryID(main, p)
		if err != nil {
			return Change{}, unread(err)
		}
		if then != now {
			return Change{}, fmt.Errorf("%w: %s has changed on main since", ErrDiffers, p)
		}
	}
	for _, g := range c.globs {
		then, err := glob(in.Repo, in.Base, g)
		if err != nil {
			return Change{}, err
		}
		now, err := glob(in.Repo, main, g)
		if err != nil {
			return Change{}, err
		}
		if !slices.Equal(then, now) {
			return Change{}, fmt.Errorf("%w: other files match %s on main now", ErrDiffers, g)
		}
	}
	return c, nil
}

func version(tag string) (v [3]int, err error) {
	m := tagShape.FindStringSubmatch(tag)
	if m == nil {
		return v, fmt.Errorf("%q is not a release tag", tag)
	}
	for i := range v {
		if v[i], err = strconv.Atoi(m[i+1]); err != nil {
			return v, err
		}
	}
	return v, nil
}

func isNewer(a, b string) (bool, error) {
	x, err := version(a)
	if err != nil {
		return false, err
	}
	y, err := version(b)
	if err != nil {
		return false, err
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i], nil
		}
	}
	return false, nil
}

func nextVersion(tag string) string {
	v, err := version(tag)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]+1)
}
