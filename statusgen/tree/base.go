package tree

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
)

// overlay is the merge base seen as a difference: what did not change is read from the head.
type overlay struct {
	*commit
	head    source
	changed map[string]bool
}

func (o *overlay) same(p string) bool { return o.kinds[p] != Absent && !o.changed[p] }

func (o *overlay) read(p string) ([]byte, error) {
	if o.same(p) {
		return o.head.read(p)
	}
	return o.commit.read(p)
}

func (o *overlay) fetch(paths []string) {
	var old, now []string
	for _, p := range paths {
		if o.same(p) {
			now = append(now, p)
		} else {
			old = append(old, p)
		}
	}
	o.head.fetch(now)
	o.commit.fetch(old)
}

// loadBase fills Changed and Base. Only files that differ are read and parsed again.
func (l *loader) loadBase(ctx context.Context, ref string) error {
	t := l.t
	var cat *catFile
	here, atRev := l.src.(*commit)
	if atRev {
		cat = here.cat
	} else {
		var err error
		if cat, err = t.cat(); err != nil {
			return err
		}
	}
	mb, err := t.Git.mergeBase(cat, ref)
	if err != nil {
		return err
	}
	old, err := openCommit(ctx, t.Root, mb.Hash, cat)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	if atRev {
		for p, h := range here.blobs {
			if old.blobs[p] != h || old.kinds[p] != here.kinds[p] {
				changed[p] = true
			}
		}
		for p := range old.blobs {
			if here.blobs[p] == "" {
				changed[p] = true
			}
		}
	} else {
		out, err := git(ctx, t.Root, "diff", "--no-renames", "--relative", "--name-only", "-z", mb.Hash, "--")
		if err != nil {
			return err
		}
		for p := range strings.SplitSeq(string(out), "\x00") {
			if p != "" {
				changed[p] = true
			}
		}
		if q, ok := l.src.(*proposed); ok {
			for p := range q.files {
				changed[p] = true
			}
		}
		for p, k := range t.Paths { // new files nobody has added yet
			if k != Dir && kept([]byte(p)) && old.kinds[p] == Absent {
				changed[p] = true
			}
		}
	}
	for p := range changed {
		t.Changed = append(t.Changed, p)
	}
	slices.Sort(t.Changed)

	b := newTree(t.Root, t.Now)
	b.objects, b.listed, b.touching, b.failed = t.objects, t.listed, t.touching, t.failed
	b.Rev, b.Repo, b.Config, b.Paths = mb.Hash, t.Repo, t.Config, old.kinds
	bl := newLoader(&overlay{commit: old, head: l.src, changed: changed}, b)
	bl.prev = l
	b.read = b.reader(old)
	if err := bl.board(); err != nil {
		return err
	}
	for a, e := range b.Reg.Aliases {
		if h := t.Reg.Aliases[a]; h.Repo == e.Repo {
			b.Reg.Aliases[a] = h
		}
	}
	t.Git.nets(ctx, t.Root, mb.Hash)
	b.Git = t.Git.at(mb.Hash)
	b.touch()
	bl.asAsked(ctx, t.Root)
	bl.fullIDs()
	bl.asConverted(b.Git)
	bl.scripts()
	b.expect, b.around, b.names, b.pageAt, b.wasHere, b.earlier, b.since, b.fieldsAt, b.remade = t.expect, t.around, t.names, t.pageAt, t.wasHere, t.earlier, t.since, t.fieldsAt, t.remade
	b.owners = sync.OnceValues(func() (*lineHistory, error) {
		return b.lineOwners(context.WithoutCancel(ctx), b.Rev)
	})
	if t.Docs != nil {
		bl.readDocs()
	}
	bl.sizes(slices.Collect(maps.Keys(t.Sizes)))
	t.Base = b
	return nil
}
