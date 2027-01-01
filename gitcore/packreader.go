package gitcore

import (
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/storage/filesystem/dotgit"
)

// PackReader reads the object store that the worktrees of one repository share, for a pass over many
// of them. go-git opens a pack file again for every object it takes from it, and every Open decodes
// the index of every pack for itself, which also stays in memory as long as the Repo does. Through
// a PackReader each pack is opened once and its index decoded once.
//
// It only ever adds an object that is there: what it does not find, or cannot read, the Repo looks
// up in its own store, as it does without one. Close lets go of the pack files. It is not safe for
// use from several goroutines.
type PackReader struct {
	cache   ObjectCache
	common  string
	objects *filesystem.ObjectStorage
	// whole holds the trees that were read with every folder below them. An object never changes,
	// so one read of a folder answers for every worktree that has it.
	whole map[plumbing.Hash]bool
}

// NewPackReader returns a reader that keeps what it reads in objects.
func NewPackReader(objects ObjectCache) *PackReader {
	return &PackReader{cache: objects, whole: map[plumbing.Hash]bool{}}
}

// read reports whether tree was read before with all that is below it. A nil reader knows of none.
func (p *PackReader) read(tree plumbing.Hash) bool { return p != nil && p.whole[tree] }

func (p *PackReader) add(trees map[plumbing.Hash]struct{}) {
	if p != nil {
		for h := range trees {
			p.whole[h] = true
		}
	}
}

// Close closes the pack files. The reader opens them again if it is used after that.
func (p *PackReader) Close() error {
	if p.objects == nil {
		return nil
	}
	return p.objects.Close()
}

// over is st with its objects read through p first, and p. p belongs to the first repository it is
// given: for another one st is as it was, and there is no reader.
func (p *PackReader) over(st storage.Storer, common string) (storage.Storer, *PackReader) {
	tolerant, ok := st.(extensionTolerantStorer)
	if p == nil || !ok {
		return st, nil
	}
	if p.objects == nil {
		p.common = common
		p.objects = filesystem.NewObjectStorageWithOptions(dotgit.New(osfs.New(common)), p.cache, filesystem.Options{KeepDescriptors: true})
	}
	if p.common != common {
		return st, nil
	}
	tolerant.packs = p
	return tolerant, p
}

// heldReads is a store for several reads in a row that opens each pack once, and the reader behind
// it: the one that r was opened with, or one of its own until done is called.
func (r *Repo) heldReads() (store storage.Storer, packs *PackReader, done func()) {
	if r.packs != nil {
		return r.repo.Storer, r.packs, func() {}
	}
	own := NewPackReader(NewObjectCache())
	store, packs = own.over(r.repo.Storer, r.commonDir)
	return store, packs, func() { _ = own.Close() } // only read from
}

func (s extensionTolerantStorer) EncodedObject(t plumbing.ObjectType, h plumbing.Hash) (plumbing.EncodedObject, error) {
	if s.packs != nil {
		if o, err := s.packs.objects.EncodedObject(t, h); err == nil {
			return o, nil
		}
	}
	return s.Storer.EncodedObject(t, h)
}

// OpenInPass is OpenWithConfig for a pass over many worktrees: objects are read through packs, and
// kept in its cache. With nil it is OpenWithConfig with a cache of its own.
func OpenInPass(dir string, memo *ConfigMemo, packs *PackReader) (*Repo, error) {
	if packs == nil {
		return openWith(dir, nil, memo, nil)
	}
	return openWith(dir, packs.cache, memo, packs)
}
