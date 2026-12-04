package gitcore

import (
	"fmt"
	"io"
	"sort"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/index"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/revlist"
)

// WriteHistoryPack exports only objects reachable from the exact current source.
// It copies no repository config, refs, hooks, alternates or credentials and
// starts no native process. The caller owns the writer and publication policy.
func WriteHistoryPack(home, source string, out io.Writer) error {
	if !isFullHex(source) {
		return fmt.Errorf("gitcore: history export requires a full source commit")
	}
	r, err := Open(home)
	if err != nil {
		return err
	}
	if closer, ok := r.repo.Storer.(io.Closer); ok {
		defer closer.Close()
	}
	shallow, err := r.repo.Storer.Shallow()
	if err != nil || len(shallow) != 0 {
		return fmt.Errorf("gitcore: history export requires complete, non-shallow history")
	}
	head, err := r.repo.Head()
	if err != nil || head.Hash().String() != source {
		return fmt.Errorf("gitcore: history export HEAD is not the admitted source")
	}
	objects, err := revlist.Objects(r.repo.Storer, []plumbing.Hash{head.Hash()}, nil)
	if err != nil {
		return fmt.Errorf("gitcore: incomplete source history: %w", err)
	}
	_, err = packfile.NewEncoder(out, r.repo.Storer, false).Encode(objects, 10)
	return err
}

// ReadHistoryPack imports object data into a new disposable repository. Its tip
// is supplied only by the already admitted source, never a ref in the pack.
// A full reachability walk must succeed before HEAD or the baseline anchor is
// installed. Native Git, network, config and credential resolution are unused.
func ReadHistoryPack(dest, source string, in io.Reader) error {
	if !isFullHex(source) {
		return fmt.Errorf("gitcore: history import requires a full source commit")
	}
	r, err := git.PlainInit(dest, false)
	if err != nil {
		return err
	}
	if closer, ok := r.Storer.(io.Closer); ok {
		defer closer.Close()
	}
	if err := packfile.UpdateObjectStorage(r.Storer, in); err != nil {
		return fmt.Errorf("gitcore: invalid history pack: %w", err)
	}
	hash := plumbing.NewHash(source)
	if _, err := r.CommitObject(hash); err != nil {
		return fmt.Errorf("gitcore: history pack does not contain the admitted source: %w", err)
	}
	objects, err := revlist.Objects(r.Storer, []plumbing.Hash{hash}, nil)
	if err != nil {
		return fmt.Errorf("gitcore: incomplete source history pack: %w", err)
	}
	// revlist reads commits and trees, but only enumerates blob hashes. Require
	// every enumerated object, including blobs, before installing any source ref.
	for _, object := range objects {
		if err := r.Storer.HasEncodedObject(object); err != nil {
			return fmt.Errorf("gitcore: incomplete source history pack: missing reachable object %s: %w", object, err)
		}
	}
	for _, ref := range []*plumbing.Reference{
		plumbing.NewHashReference("refs/heads/verification-source", hash),
		plumbing.NewHashReference("refs/remotes/origin/main", hash),
		plumbing.NewSymbolicReference(plumbing.HEAD, "refs/heads/verification-source"),
	} {
		if err := r.Storer.SetReference(ref); err != nil {
			return err
		}
	}
	return nil
}

// WriteHistoryIndex gives a repository ReadHistoryPack imported an index that
// lists exactly the admitted source's tree, so native Git reading it through a
// linked worktree's .git file sees that tree as the staged state (#6998). The
// entries carry no stat data: Git re-reads each file's content before it calls
// one modified, as it does after read-tree, so a work tree at the source reads
// clean and any other reads as changed. It touches no work tree and starts no
// native process.
func WriteHistoryIndex(dest, source string) error {
	if !isFullHex(source) {
		return fmt.Errorf("gitcore: history index requires a full source commit")
	}
	r, err := git.PlainOpen(dest)
	if err != nil {
		return err
	}
	if closer, ok := r.Storer.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}
	head, err := r.Head()
	if err != nil || head.Hash().String() != source {
		return fmt.Errorf("gitcore: history index HEAD is not the admitted source")
	}
	commit, err := r.CommitObject(head.Hash())
	if err != nil {
		return err
	}
	tree, err := commit.Tree()
	if err != nil {
		return err
	}
	idx := &index.Index{Version: 2}
	walker := object.NewTreeWalker(tree, true, nil)
	defer walker.Close()
	for {
		name, entry, err := walker.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("gitcore: history index: %w", err)
		}
		if entry.Mode == filemode.Dir {
			continue
		}
		idx.Entries = append(idx.Entries, &index.Entry{Name: name, Hash: entry.Hash, Mode: entry.Mode})
	}
	sort.Slice(idx.Entries, func(i, j int) bool { return idx.Entries[i].Name < idx.Entries[j].Name })
	return r.Storer.SetIndex(idx)
}
