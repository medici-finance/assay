package git

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	gitstorer "github.com/go-git/go-git/v5/plumbing/storer"
)

// Push moves one ref of a remote to a commit, never by force. When holds is given the remote must have the ref there
// now. moved is false when it already was at the commit.
func (r *Repo) Push(to Remote, id, ref, holds string) (moved bool, err error) {
	opts := &gogit.PushOptions{RefSpecs: []config.RefSpec{config.RefSpec(id + ":" + ref)}, Auth: to.auth()}
	if holds != "" {
		opts.RequireRemoteRefs = []config.RefSpec{config.RefSpec(holds + ":" + ref)}
	}
	err = to.in(r.repo.Storer).Push(opts)
	if err == gogit.NoErrAlreadyUpToDate {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("gitcore: push: %w", err)
	}
	return true, nil
}

// Track records where a remote's ref now stands, in the local ref that its fetch rules give.
func (r *Repo) Track(remote, ref, id string) error {
	cfg, err := r.repo.Config()
	if err != nil {
		return fmt.Errorf("gitcore: update-remote-tracking: %w", err)
	}
	conf, ok := cfg.Remotes[remote]
	if !ok {
		return fmt.Errorf("gitcore: update-remote-tracking: remote %s not configured", remote)
	}
	for _, spec := range conf.Fetch {
		if !spec.Match(plumbing.ReferenceName(ref)) {
			continue
		}
		local := spec.Dst(plumbing.ReferenceName(ref))
		if err := r.repo.Storer.SetReference(plumbing.NewHashReference(local, plumbing.NewHash(id))); err != nil {
			return fmt.Errorf("gitcore: update-remote-tracking %s: %w", local, err)
		}
		return nil
	}
	return nil
}

// SymbolicTarget is the ref that a symbolic ref stands for.
func (r *Repo) SymbolicTarget(name string) (string, error) {
	ref, err := r.repo.Reference(plumbing.ReferenceName(name), false)
	if err == nil && ref.Type() != plumbing.SymbolicReference {
		return "", fmt.Errorf("gitcore: symbolic-ref %s: not a symbolic reference", name)
	}
	if err != nil {
		return "", fmt.Errorf("gitcore: symbolic-ref %s: %w", name, err)
	}
	return ref.Target().String(), nil
}

// AheadCount counts the commits of head up to the first that base has too.
func (r *Repo) AheadCount(base, head string) (n int, err error) {
	from, err := r.Resolve(base)
	if err != nil {
		return 0, err
	}
	to, err := r.Resolve(head)
	if err != nil {
		return 0, err
	}
	old := map[plumbing.Hash]bool{}
	err = r.walk(from, func(c *object.Commit) error { old[c.Hash] = true; return nil })
	if err == nil {
		err = r.walk(to, func(c *object.Commit) error {
			if old[c.Hash] {
				return gitstorer.ErrStop
			}
			n++
			return nil
		})
	}
	if err != nil {
		return 0, fmt.Errorf("gitcore: ahead-count: %w", err)
	}
	return n, nil
}

// ErrObjectsMissing says that objects HEAD needs are not in this checkout's object stores.
var ErrObjectsMissing = errors.New("object store incomplete")

// Staged reports whether the index differs from HEAD.
func (r *Repo) Staged() (bool, error) {
	status, err := r.status()
	if err != nil {
		return false, fmt.Errorf("gitcore: staged-changes: %w", err)
	}
	for _, f := range status {
		if f.Staging != gogit.Unmodified && f.Staging != gogit.Untracked {
			return true, nil
		}
	}
	return false, nil
}

// Dirty lists what differs from HEAD, as git status --porcelain does. A file git ignores is not listed. HEAD's own objects
// are not checked first, so a damaged store may make files look new.
func (r *Repo) Dirty(untracked bool) (string, error) {
	fail := func(err error) (string, error) { return "", fmt.Errorf("gitcore: status: %w", err) }
	wt, err := r.repo.Worktree()
	if err != nil {
		return fail(err)
	}
	status, err := wt.Status()
	if err != nil {
		return fail(err)
	}
	var rows []string
	for _, path := range slices.Sorted(maps.Keys(status)) {
		f := status[path]
		if !untracked && f.Staging == gogit.Untracked && f.Worktree == gogit.Untracked {
			continue
		}
		if f.Staging == gogit.Renamed && f.Extra != "" {
			path = f.Extra + " -> " + path
		}
		rows = append(rows, fmt.Sprintf("%c%c %s", f.Staging, f.Worktree, path))
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n"), nil
}

// status first reads every directory of HEAD, because go-git takes one it cannot read for an empty one.
func (r *Repo) status() (gogit.Status, error) {
	if err := r.headComplete(); err != nil {
		return nil, err
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return nil, err
	}
	return wt.Status()
}

func (r *Repo) headComplete() error {
	ref, err := r.repo.Head()
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("resolve HEAD: %w", err)
	}
	c, err := r.repo.CommitObject(ref.Hash())
	if err != nil {
		return r.missing("HEAD commit "+ref.Hash().String(), err)
	}
	root, err := c.Tree()
	if err != nil {
		return r.missing("tree of HEAD commit "+ref.Hash().String(), err)
	}
	seen := map[plumbing.Hash]bool{root.Hash: true}
	for todo := []*object.Tree{root}; len(todo) > 0; {
		t := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, e := range t.Entries {
			if e.Mode != filemode.Dir || seen[e.Hash] {
				continue
			}
			seen[e.Hash] = true
			sub, err := object.GetTree(r.repo.Storer, e.Hash)
			if err != nil {
				return r.missing(fmt.Sprintf("tree object %s (%s)", e.Hash, e.Name), err)
			}
			todo = append(todo, sub)
		}
	}
	return nil
}

func (r *Repo) missing(what string, cause error) error {
	why := ""
	common, _ := r.commonDir()
	if stores, problems := alternatesFS(filepath.Join(common, "objects")); problems != "" {
		why = " (unsupported alternate object store: " + problems + ")"
	} else if stores != nil {
		why = " (this checkout borrows objects from an alternate object store, which no longer holds it)"
	}
	return fmt.Errorf("%w: cannot read %s in %s: %v%s", ErrObjectsMissing, what, r.dir, cause, why)
}
