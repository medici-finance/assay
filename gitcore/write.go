package gitcore

// write.go — the local-repository write primitives added for the brief 07
// migration (deskmerge's non-merge write verbs): an explicit-parent Commit, a
// parent-hash reader for the defense-in-depth check that consumes it, and local ref
// deletion.
//
// DELIBERATELY NOT ADDED HERE: an `Add` wrapper over go-git's `Worktree.Add`. Verified
// empirically (brief 07): `Worktree.Add` does not clear a path's
// merge-conflict index entries — after `git merge --no-ff --no-commit` leaves a path at
// stages 1/2/3 and the working-tree file is rewritten (deskmerge's regenerable-conflict
// resolution), `Worktree.Add` leaves all three stages in the on-disk index untouched
// (`git ls-files -u` still lists them afterward) and a subsequent Commit — which builds
// its tree from that same index — writes a TREE WITH DUPLICATE ENTRIES for the path
// (`git fsck` reports `duplicateEntries`). go-git's index/tree-building path has no
// concept of conflict stages; it is a genuine gap in the same family as the trial
// merge's own (no three-way merge, no conflict-stage awareness), not a caller error.
// The fix that IS safe — proven by the same experiment — is staging the resolved path
// with the git BINARY first (which clears the stages correctly on disk) and only then
// building the commit here from the now-clean index; Commit does not care how the index
// reached stage 0. So deskmerge's regenerable-conflict `add` stays fenced through
// internal/gitexec alongside the trial merge and its conflict enumeration — see that
// package's allowlist doc — and this package exposes no `Add` for it to almost-fit.
//
// A generic Add IS still safe for a caller with no conflict-stage index — no such
// caller exists in this stream yet (deskmerge is the first tool to migrate a write
// verb), so none is added ahead of that need; see this file's own doc for the one shape
// that is NOT safe.

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
)

// CommitOpts configures an in-process Commit. Parents is EXPLICIT — the written
// commit's parent list is exactly what the caller passes (each resolved fresh via
// Resolve), never inferred from HEAD or a MERGE_HEAD file the way `git commit` infers a
// merge commit's parents. That makes a caller's parent list a CONSTRUCTION property of
// the commit rather than something a separate read-back has to verify after the fact.
//
// Author, left nil, falls back to the repository's own configured identity (go-git's
// own git-commit-compatible resolution: local config, then global, then system) —
// matching `git commit`'s behaviour when invoked with no explicit identity flags, which
// is how every migrated caller invoked it before this package existed. Set it
// explicitly only when a caller has its own identity to assert.
type CommitOpts struct {
	Message string
	Parents []string
	Author  *object.Signature
}

// Commit writes a commit object from the CURRENT INDEX — as left by a prior git-binary
// `add` (see this file's doc for why Add itself is not offered here), or by any process
// that wrote the same on-disk index — with the given explicit parents, matching
// `git commit --no-verify -m <msg>` immediately followed by `rev-parse HEAD`: no hooks
// ever run (go-git spawns none, so --no-verify's effect is inherent) and the new
// commit's hash is returned directly, with no separate read-back required.
//
// The branch HEAD names (or a detached HEAD) moves to the new commit under git's own locks, and
// only from the first parent, or with no Parents from the value it had when the call began. When
// another process holds a lock on it or has moved it, Commit fails, the branch stays where it is
// and no hash is returned; the commit object is left unreferenced.
func (r *Repo) Commit(opts CommitOpts) (string, error) {
	parents := make([]plumbing.Hash, 0, len(opts.Parents))
	for _, p := range opts.Parents {
		h, err := r.Resolve(p)
		if err != nil {
			return "", fmt.Errorf("gitcore: commit: parent %q: %w", p, err)
		}
		parents = append(parents, h)
	}
	move, err := r.headMove()
	if err != nil {
		return "", fmt.Errorf("gitcore: commit: %w", err)
	}
	if len(parents) > 0 {
		move.old = parents[0]
	}
	// go-git's Commit ends with an unlocked write of the branch: hand it a storer that moves the
	// branch with writeRef instead.
	repo, err := git.Open(lockedMove{r.repo.Storer, move}, osfs.New(r.dir))
	if err != nil {
		return "", fmt.Errorf("gitcore: commit: %w", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return "", fmt.Errorf("gitcore: commit: %w", err)
	}
	h, err := wt.Commit(opts.Message, &git.CommitOptions{
		Author:  opts.Author,
		Parents: parents,
	})
	if err != nil {
		return "", fmt.Errorf("gitcore: commit: %w", err)
	}
	return h.String(), nil
}

// headMove is the move of what HEAD names, from the value old.
type headMove struct {
	r    *Repo
	name plumbing.ReferenceName // the branch, or HEAD itself when it is detached
	old  plumbing.Hash          // zero for a branch that does not exist yet
}

func (r *Repo) headMove() (headMove, error) {
	head, err := r.repo.Storer.Reference(plumbing.HEAD)
	if err != nil {
		return headMove{}, err
	}
	if head.Type() == plumbing.HashReference {
		return headMove{r, plumbing.HEAD, head.Hash()}, nil
	}
	branch, err := r.repo.Storer.Reference(head.Target())
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return headMove{r: r, name: head.Target()}, nil
	}
	if err != nil {
		return headMove{}, err
	}
	if branch.Type() != plumbing.HashReference {
		return headMove{}, fmt.Errorf("%s is a symbolic ref; not written through", head.Target())
	}
	return headMove{r, head.Target(), branch.Hash()}, nil
}

// to moves the ref. As git does, it holds HEAD.lock too, so that HEAD still names the branch.
func (m headMove) to(value plumbing.Hash) error {
	gitDir, _, err := resolveGitDir(m.r.dir)
	if err != nil {
		return err
	}
	head := filepath.Join(gitDir, plumbing.HEAD.String())
	left := lockWait(refLockWait)
	if m.name == plumbing.HEAD {
		return writeRefFile(gitDir, head, m.name.String(), value, &m.old, &left)
	}
	lock, err := acquireLock(head, &left)
	if err != nil {
		return err
	}
	defer lock.release()
	if now, err := m.r.repo.Storer.Reference(plumbing.HEAD); err != nil {
		return err
	} else if now.Target() != m.name {
		return errors.New("HEAD names another branch than when the commit began")
	}
	return m.r.writeRef(m.name, value, &m.old, &left)
}

// lockedMove is a storer whose one ref write is the given move.
type lockedMove struct {
	storage.Storer
	move headMove
}

func (s lockedMove) SetReference(ref *plumbing.Reference) error {
	if ref.Name() != s.move.name || ref.Type() != plumbing.HashReference {
		return errors.New("HEAD names another branch than when the commit began")
	}
	if err := s.move.to(ref.Hash()); err != nil {
		return fmt.Errorf("%s was not moved: %w", ref.Name(), err)
	}
	return nil
}

// CommitParents returns the parent hashes of the commit rev resolves to, in order,
// matching the parent fields of `git rev-list --parents -n 1 <rev>` (that command's own
// first field — the commit itself — is rev's own resolved hash, which the caller
// already has).
func (r *Repo) CommitParents(rev string) ([]string, error) {
	hash, err := r.Resolve(rev)
	if err != nil {
		return nil, err
	}
	commit, err := r.repo.CommitObject(hash)
	if err != nil {
		return nil, fmt.Errorf("gitcore: commit-parents %s: %w", rev, err)
	}
	out := make([]string, len(commit.ParentHashes))
	for i, p := range commit.ParentHashes {
		out[i] = p.String()
	}
	return out, nil
}

// UpdateRemoteTracking records, after a successful in-process Push, that remoteRef on the
// named remote now holds hash. A successful `git push <remote>` does this itself: it moves the
// remote-tracking ref that the remote's own fetch refspec maps remoteRef to
// (refs/remotes/<remote>/<branch> in the default layout). Push writes nothing locally because
// it pushes through a transient remote, so a caller that pushed on the named remote's behalf
// calls this. The first configured fetch refspec that matches remoteRef decides the tracking
// ref, the same resolution UpstreamRef reads back. It returns the ref written, or "" with no
// error when no fetch refspec maps remoteRef (git writes nothing then either).
func (r *Repo) UpdateRemoteTracking(remote, remoteRef, hash string) (string, error) {
	cfg, err := r.repo.Config()
	if err != nil {
		return "", fmt.Errorf("gitcore: update-remote-tracking: %w", err)
	}
	rc, ok := cfg.Remotes[remote]
	if !ok {
		return "", fmt.Errorf("gitcore: update-remote-tracking: remote %s not configured", remote)
	}
	h := plumbing.NewHash(hash)
	if h.IsZero() || h.String() != hash {
		return "", fmt.Errorf("gitcore: update-remote-tracking: %q is not a full object id", hash)
	}
	src := plumbing.ReferenceName(remoteRef)
	for _, rs := range rc.Fetch {
		if !rs.Match(src) {
			continue
		}
		dst := rs.Dst(src)
		left := lockWait(refLockWait)
		if serr := r.writeRef(dst, h, nil, &left); serr != nil {
			return "", fmt.Errorf("gitcore: update-remote-tracking %s: %w", dst, serr)
		}
		return string(dst), nil
	}
	return "", nil
}

// DeleteLocalRef removes a local reference, matching `git update-ref -d <name>`: the ref, its
// reflog, and the directories that leaves empty. Deleting an already-absent reference is a
// no-op success, matching real git's own `update-ref -d` on a ref that does not exist. It takes
// no old value, so it removes the ref whatever it holds by then; a symbolic ref goes itself, not
// its target. On a file system that ignores case, a name that only opens the file of a ref spelled
// differently is an error, and that ref stays. While another process holds the ref's lock or
// packed-refs.lock it waits for a limited time, and then returns an error with the ref still there.
func (r *Repo) DeleteLocalRef(name string) error {
	if err := r.removeRefs([]refRemoval{{name: plumbing.ReferenceName(name)}}, "")[0].err; err != nil {
		return fmt.Errorf("gitcore: delete-ref %s: %w", name, err)
	}
	return nil
}
