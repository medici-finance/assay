package tree

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Files is a change not made yet: new content by path, nil for a file that goes away. A planner
// returns it, Options.Files loads the repository as it would then be, and only cli writes it.
type Files map[string][]byte

// Plan is what a planner wants done and said. Lines go to stdout, Errs to stderr.
type Plan struct {
	Files  Files
	Events []fact.Event
	Lines  []string
	Errs   []string
	Exit   int
}

func (p *Plan) Say(format string, a ...any)  { p.Lines = append(p.Lines, fmt.Sprintf(format, a...)) }
func (p *Plan) Warn(format string, a ...any) { p.Errs = append(p.Errs, fmt.Sprintf(format, a...)) }

// Fail refuses: nothing is written, whatever was planned before.
func (p *Plan) Fail(exit int, format string, a ...any) Plan {
	p.Warn(format, a...)
	p.Files, p.Events, p.Exit = nil, nil, exit
	return *p
}

// Read returns a file as this tree sees it. A missing file is fs.ErrNotExist.
func (t *Tree) Read(p string) ([]byte, error) {
	if t.read == nil {
		return nil, fmt.Errorf("%s: this tree was not loaded from files", p)
	}
	return t.read(p)
}

// ReadBy gives a tree that was not loaded from a directory its files.
func (t *Tree) ReadBy(read func(p string) ([]byte, error)) { t.read = read }

// reader outlives Load.
func (t *Tree) reader(src source) func(string) ([]byte, error) {
	c, ok := src.(*commit)
	if !ok {
		return src.read
	}
	return func(p string) ([]byte, error) {
		h, ok := c.blobs[p]
		if !ok {
			return nil, fmt.Errorf("%s at %s: %w", p, c.rev, fs.ErrNotExist)
		}
		cat, err := t.cat()
		if err != nil {
			return nil, err
		}
		got, err := cat.get([]string{h})
		if err != nil {
			return nil, err
		}
		return slices.Clone(got[0].data), nil
	}
}

// proposed lays files that are not written yet over the working tree.
type proposed struct {
	*disk
	files Files
}

func (s *proposed) read(p string) ([]byte, error) {
	b, ok := s.files[p]
	switch {
	case !ok:
		return s.disk.read(p)
	case b == nil:
		return nil, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
	}
	return b, nil
}

func (s *proposed) list(dir string) ([]entry, error) {
	es, err := s.disk.list(dir)
	for p, b := range s.files {
		rest, in := strings.CutPrefix(p, path.Clean(dir)+"/")
		if !in {
			continue
		}
		name, _, deeper := strings.Cut(rest, "/")
		es = slices.DeleteFunc(es, func(e entry) bool { return e.name == name && !deeper })
		if b != nil && !slices.Contains(es, entry{name, deeper}) {
			es, err = append(es, entry{name, deeper}), nil
		}
	}
	slices.SortFunc(es, func(a, b entry) int { return strings.Compare(a.name, b.name) })
	return es, err
}

func (s *proposed) exists(p string) bool {
	if b, ok := s.files[p]; ok {
		return b != nil
	}
	return s.disk.exists(p)
}

func (s *proposed) paths() (map[string]PathKind, error) {
	all, err := s.disk.paths()
	all = maps.Clone(all)
	for p, b := range s.files {
		if b == nil {
			delete(all, p)
			continue
		}
		all[p] = max(all[p], File)
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			all[d] = Dir
		}
	}
	return all, err
}

// Merged is two commits put together without touching a ref or the working tree.
type Merged struct {
	Base, Head, Commit string   // Commit is the trial merge; nothing refers to it
	Conflicts          []string // paths git could not merge by itself
	Behind             int      // commits on Base that Head does not have
}

// Merge tries head on base. An error means that the question could not be asked: a base that does
// not resolve must never read as "up to date".
func Merge(ctx context.Context, root, base, head string) (*Merged, error) {
	m := &Merged{}
	for _, r := range []struct {
		ref string
		to  *string
	}{{base, &m.Base}, {head, &m.Head}} {
		out, err := git(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", r.ref+"^{commit}")
		if err != nil {
			return nil, fmt.Errorf("%s does not name a commit: %w", r.ref, err)
		}
		*r.to = strings.TrimSpace(string(out))
	}
	out, err := git(ctx, root, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", m.Base, m.Head)
	parts := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	if err != nil && len(parts) < 2 { // exit 1 with paths is a conflict, not a failure
		return nil, err
	}
	m.Conflicts = parts[1:]
	out, err = git(ctx, root, "-c", "user.name=trial", "-c", "user.email=trial@localhost", "-c", "commit.gpgSign=false",
		"commit-tree", parts[0], "-p", m.Base, "-p", m.Head, "-m", "trial merge")
	if err != nil {
		return nil, err
	}
	m.Commit = strings.TrimSpace(string(out))
	if out, err = git(ctx, root, "rev-list", m.Head+".."+m.Base); err != nil {
		return nil, err
	}
	m.Behind = len(strings.Fields(string(out)))
	return m, nil
}
