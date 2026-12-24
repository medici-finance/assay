package git

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Refs is every ref that holds an object id, by full name.
func (r *Repo) Refs() (map[string]string, error) {
	refs, err := r.refs()
	if err != nil {
		return nil, fmt.Errorf("gitcore: refs: %w", err)
	}
	out := map[string]string{}
	for _, ref := range refs {
		if ref.Type() == plumbing.HashReference {
			out[ref.Name().String()] = ref.Hash().String()
		}
	}
	return out, nil
}

// HasCommit reports whether rev names a commit this repository holds.
func (r *Repo) HasCommit(rev string) bool {
	_, err := r.commit(rev)
	return err == nil
}

func (r *Repo) Parents(rev string) (ids []string, err error) {
	c, err := r.commit(rev)
	if err != nil {
		return nil, err
	}
	for _, p := range c.ParentHashes {
		ids = append(ids, p.String())
	}
	return ids, nil
}

func (r *Repo) IsAncestor(ancestor, descendant string) (bool, error) {
	var ids [2]string
	for i, rev := range []string{ancestor, descendant} {
		id, err := r.Resolve(rev)
		if err != nil {
			return false, err
		}
		ids[i] = id
	}
	a, err := r.commit(ids[0])
	if err != nil {
		return false, err
	}
	d, err := r.commit(ids[1])
	if err != nil {
		return false, err
	}
	ok, err := a.IsAncestor(d)
	if err != nil {
		return false, fmt.Errorf("gitcore: is-ancestor %s %s: %w", ancestor, descendant, err)
	}
	return ok, nil
}

// Change is one path that differs between two revisions: A, M, D, or R with the new name.
type Change struct{ Status, Path string }

func (r *Repo) changes(from, to string) (object.Changes, error) {
	a, err := r.tree(from)
	if err != nil {
		return nil, err
	}
	b, err := r.tree(to)
	if err != nil {
		return nil, err
	}
	changes, err := object.DiffTreeWithOptions(context.Background(), a, b, &object.DiffTreeOptions{DetectRenames: true, RenameScore: 50})
	if err != nil {
		return nil, fmt.Errorf("gitcore: diff %s..%s: %w", from, to, err)
	}
	return changes, nil
}

func (r *Repo) Changes(from, to string) (out []Change, err error) {
	changes, err := r.changes(from, to)
	if err != nil {
		return nil, err
	}
	for _, c := range changes {
		switch old, name := c.From.Name, c.To.Name; {
		case name == "":
			out = append(out, Change{"D", old})
		case old == "":
			out = append(out, Change{"A", name})
		case old != name:
			out = append(out, Change{"R", name})
		default:
			out = append(out, Change{"M", name})
		}
	}
	slices.SortFunc(out, func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// Files lists the files in a revision.
func (r *Repo) Files(rev string) (out []string, err error) {
	tree, err := r.tree(rev)
	if err != nil {
		return nil, err
	}
	walk := object.NewTreeWalker(tree, true, nil)
	defer walk.Close()
	for {
		name, entry, err := walk.Next()
		if err == io.EOF {
			slices.Sort(out)
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("gitcore: walk tree at %s: %w", rev, err)
		}
		if entry.Mode.IsFile() {
			out = append(out, name)
		}
	}
}

// History answers which refs contain a commit, and reads each commit once.
type History struct {
	repo    *Repo
	tips    map[string]plumbing.Hash
	parents map[plumbing.Hash][]plumbing.Hash
}

// HistoryOf covers the refs whose names start with prefix.
func (r *Repo) HistoryOf(prefix string) (*History, error) {
	refs, err := r.Refs()
	if err != nil {
		return nil, err
	}
	h := &History{r, map[string]plumbing.Hash{}, map[plumbing.Hash][]plumbing.Hash{}}
	shallow, _ := r.repo.Storer.Shallow()
	for _, id := range shallow {
		h.parents[id] = nil // the parents of a shallow commit are not here
	}
	for name, id := range refs {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		at := plumbing.NewHash(id)
		for tag, err := r.repo.TagObject(at); err == nil; tag, err = r.repo.TagObject(at) {
			at = tag.Target
		}
		if _, err := r.repo.CommitObject(at); err == nil {
			h.tips[name] = at
		}
	}
	return h, nil
}

// RefsContaining lists the refs under prefix from which rev can be reached.
func (r *Repo) RefsContaining(rev, prefix string) ([]string, error) {
	id, err := r.Resolve(rev)
	if err != nil {
		return nil, err
	}
	h, err := r.HistoryOf(prefix)
	if err != nil {
		return nil, err
	}
	if !r.HasCommit(id) {
		return nil, fmt.Errorf("gitcore: refs-containing %q: %s is not a commit", rev, id)
	}
	return h.Containing(id)
}

// Reaches is Repo.IsAncestor for commit ids, and reads each commit once however often it is asked.
func (h *History) Reaches(ancestor, descendant string) (bool, error) {
	for _, id := range []string{ancestor, descendant} {
		if _, err := h.repo.commit(id); err != nil {
			return false, err
		}
	}
	names, err := (&History{h.repo, map[string]plumbing.Hash{"": plumbing.NewHash(descendant)}, h.parents}).Containing(ancestor)
	return names != nil, err
}

// Containing lists the refs from which id can be reached, sorted.
func (h *History) Containing(id string) (names []string, err error) {
	target := plumbing.NewHash(id)
	holds := map[plumbing.Hash]bool{target: true}
	// Post-order, so that a commit is settled after its parents.
	type visit struct {
		at      plumbing.Hash
		settled bool
	}
	seen := map[plumbing.Hash]bool{target: true}
	for _, name := range slices.Sorted(maps.Keys(h.tips)) {
		for stack := []visit{{at: h.tips[name]}}; len(stack) > 0; {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if v.settled {
				holds[v.at] = slices.ContainsFunc(h.parents[v.at], func(p plumbing.Hash) bool { return holds[p] })
				continue
			}
			if seen[v.at] {
				continue
			}
			seen[v.at] = true
			parents, known := h.parents[v.at]
			if !known {
				c, err := h.repo.repo.CommitObject(v.at)
				if err != nil {
					return nil, fmt.Errorf("gitcore: commit %s: %w", v.at, err)
				}
				parents = c.ParentHashes
				h.parents[v.at] = parents
			}
			stack = append(stack, visit{v.at, true})
			for _, p := range parents {
				stack = append(stack, visit{at: p})
			}
		}
		if holds[h.tips[name]] {
			names = append(names, name)
		}
	}
	return names, nil
}
