// Package record is the one writer of events and of the files rendered from them.
//
// An event is a file of its own, created whole or not at all and never changed afterwards, so
// two writers cannot lose each other's work and a merge of two branches cannot conflict.
// Everything else it writes is computed from the tree, so a run that was cut short is
// finished by the next one.
package record

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/hiderefs"
	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Writer writes to the working tree that Tree was read from.
type Writer struct {
	Tree *tree.Tree
	// Judge is the gate. It gets the tree as it would be, whose Base is the tree as it is, and
	// an error refuses the whole batch.
	Judge func(next *tree.Tree, events []fact.Event) error
	Main  bool // see OnMain
}

// File is one file as it should be.
type File struct {
	Path string // relative to the root
	Text string
	was  string // what an edit was computed from
	kind kind
}

type kind uint8

const (
	event  kind = iota // must not exist yet
	view               // computed from the tree: replaces what is there
	edited             // computed from the file itself: replaces only that
)

// ErrBranch refuses a rendered file outside the one run that owns them.
var ErrBranch = errors.New("rendered files are written by the board job on the main branch only; commit the records and let it render them")

// Append records events: all of them are judged, as they are stored (see Readable), before the first
// is written. It returns the files it wrote, none for a fact that is already on record.
func (w *Writer) Append(events []fact.Event) ([]File, error) {
	for try := 0; ; try++ {
		files, err := w.Plan(events)
		if err != nil {
			return nil, err
		}
		if err = w.write(files); !errors.Is(err, errMoved) || try == 100 {
			return files, err
		}
	}
}

// Plan is what Append would write.
func (w *Writer) Plan(events []fact.Event) ([]File, error) {
	if len(events) == 0 {
		return nil, nil
	}
	if w.Judge == nil {
		return nil, errors.New("no gate was given, so nothing may be recorded")
	}
	r, err := w.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	if events, err = Readable(w.Tree, events); err != nil {
		return nil, err
	}
	batch := map[fact.ID][]fact.Event{}
	var ids []fact.ID
	for _, e := range events {
		b := w.Tree.ByID[e.Brief]
		switch err := e.Validate(); {
		case err != nil:
			return nil, fmt.Errorf("%s: %w", e.Brief, err)
		case e.Basis != fact.Recorded:
			return nil, fmt.Errorf("%s: only a recorded event is written here, not an %s one", e.Brief, e.Basis)
		case b == nil || b.Placeholder || b.Path == "" || b.Stream == nil:
			return nil, fmt.Errorf("%s has no brief file, so its records would have no home", e.Brief)
		}
		if batch[b.ID] == nil {
			ids = append(ids, b.ID)
		}
		batch[b.ID] = append(batch[b.ID], e)
	}
	var files []File
	for _, id := range ids {
		b := w.Tree.ByID[id]
		if !b.Stream.Native {
			files, err = w.markdown(r, b, batch[id], files)
		} else {
			files, err = w.native(r, b, batch[id], files)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
	}
	events = events[:0]
	for _, id := range ids {
		events = append(events, batch[id]...)
	}
	if len(files) == 0 {
		return nil, nil
	}
	return files, w.Judge(after(w.Tree, events), events)
}

// Readable is events as they are stored: whoever reads this repository learns from them of no other
// one that is not public. The visibility of each repository is what the roster states. Markdown
// tables stay as they are.
func Readable(t *tree.Tree, events []fact.Event) ([]fact.Event, error) {
	stated := map[string]string{}
	for slug, v := range t.Config.Repos {
		stated[strings.ToLower(slug)] = v
	}
	repos := slices.Collect(maps.Keys(t.Config.Repos))
	for _, key := range []string{"ASSAY_HOME_REPO", "ASSAY_RELEASE_REPO", "ASSAY_SCAN_REPOS", "ASSAY_REPO_FORGES"} {
		repos = append(repos, trust.SplitList(t.Config.Opts[key])...) // deskkit's hideRoster reads the same
	}
	roster := hiderefs.NewRoster(repos, os.Getenv("GITLAB_API_BASE"))
	see := func(slug string) (string, error) { return stated[strings.ToLower(slug)], nil }
	out := slices.Clone(events)
	for i, e := range out {
		if b := t.ByID[e.Brief]; b == nil || b.Stream == nil || !b.Stream.Native {
			continue
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Brief, err)
		}
		kept, err := hiderefs.Hide(raw, t.Repo, roster, see)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Brief, err)
		}
		if !bytes.Equal(kept, raw) {
			if out[i], err = fact.DecodeEvent(kept); err != nil {
				return nil, fmt.Errorf("%s: %w", e.Brief, err)
			}
		}
	}
	return out, nil
}

// native plans one file for each event that is not on record yet, and dates it after those that are.
func (w *Writer) native(r *os.Root, b *tree.Brief, events []fact.Event, files []File) ([]File, error) {
	dir := path.Join(b.Stream.Path, "records", b.ID.Num())
	have, err := stored(r, dir)
	if err != nil {
		return nil, err
	}
	for i, e := range events {
		now := fact.Reduce(nil, have).Status
		if slices.ContainsFunc(have, func(h fact.Event) bool { return same(h, e) }) || e.State != nil && e.State.To == now {
			continue
		}
		if s := e.State; s != nil && s.From != "" && s.From != now {
			return nil, fmt.Errorf("it is %s by now, not %s; read the records again", now, s.From)
		}
		if e, err = fact.After(have, e); err != nil {
			return nil, err
		}
		events[i] = e
		raw, err := json.MarshalIndent(e, "", "  ")
		if err != nil {
			return nil, err
		}
		have = append(have, e)
		files = append(files, File{Path: path.Join(dir, e.FileName()), Text: string(raw) + "\n"})
	}
	return files, nil
}

// same reports one fact told twice. Two runs are two facts, however alike.
func same(a, b fact.Event) bool {
	switch {
	case a.Kind != b.Kind:
		return false
	case a.Delivery != nil && b.Delivery != nil:
		return a.Delivery.Merge == b.Delivery.Merge && a.Delivery.Repo == b.Delivery.Repo
	case a.Approval != nil && b.Approval != nil:
		return *a.Approval == *b.Approval
	}
	return a.FileName() == b.FileName()
}

// stored reads what is on disk now, which may be more than the tree knew.
func stored(r *os.Root, dir string) ([]fact.Event, error) {
	names, err := fs.Glob(r.FS(), path.Join(dir, "*.json*"))
	if err != nil {
		return nil, err
	}
	var out []fact.Event
	for _, p := range names {
		raw, err := r.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if !strings.HasSuffix(p, ".jsonl") {
			raw = bytes.ReplaceAll(raw, []byte("\n"), []byte(" "))
		}
		for l := range bytes.Lines(raw) {
			if l = bytes.TrimSpace(l); len(l) == 0 || l[0] == '#' {
				continue
			}
			e, err := fact.DecodeEvent(l)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			out = append(out, e)
		}
	}
	fact.Sort(out)
	return out, nil
}

// after is t with events added, compared against t itself.
func after(t *tree.Tree, events []fact.Event) *tree.Tree {
	next := *t
	next.Base, next.ByID = t, maps.Clone(t.ByID)
	touched := map[*tree.Stream]bool{}
	for _, e := range events {
		touched[t.ByID[e.Brief].Stream] = true
	}
	copied := func(in []*tree.Stream) []*tree.Stream {
		out := slices.Clone(in)
		for i, s := range in {
			if !touched[s] {
				continue
			}
			c := *s
			c.Briefs = slices.Clone(s.Briefs)
			for j, b := range s.Briefs {
				n := *b
				n.Stream, n.Events = &c, slices.Clone(b.Events)
				for _, e := range events {
					if t.ByID[e.Brief] == b {
						n.Events = append(n.Events, e)
					}
				}
				n.State = fact.Reduce(n.Checks, n.Events)
				if c.Briefs[j] = &n; t.ByID[b.ID] == b {
					next.ByID[b.ID] = &n
				}
			}
			out[i] = &c
		}
		return out
	}
	next.Streams, next.Archived = copied(t.Streams), copied(t.Archived)
	return &next
}

func (w *Writer) open() (*os.Root, error) {
	if w.Tree.Rev != "" {
		return nil, fmt.Errorf("the tree was read at commit %s; only a working tree can be written", w.Tree.Rev)
	}
	return os.OpenRoot(w.Tree.Root)
}

// errMoved: somebody wrote the file since the edit was computed.
var errMoved = errors.New("changed while it was being edited")

func (w *Writer) write(files []File) error {
	if len(files) == 0 {
		return nil
	}
	r, err := w.open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	for i, f := range files {
		if err := put(r, f); err != nil {
			return fmt.Errorf("%s: %w (%d of %d files were written; run it again to finish)", f.Path, err, i, len(files))
		}
	}
	return nil
}

const scratch = ".statusgen-"

// put writes one file in one step. The scratch copy of an event stands beside the records and
// not among them, where a reader would take it for a damaged one.
func put(r *os.Root, f File) error {
	dir := path.Dir(f.Path)
	mode := fs.FileMode(0o644)
	at := dir
	if f.kind == event {
		at, _, _ = strings.Cut(dir, "/records/")
	} else if fi, err := r.Lstat(f.Path); err == nil {
		if !fi.Mode().IsRegular() {
			return errors.New("is not a regular file")
		}
		mode = fi.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := r.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	sweep(r, at)
	tmp := path.Join(at, scratch+rand.Text())
	defer func() { _ = r.Remove(tmp) }()
	h, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = h.WriteString(f.Text)
	if err = errors.Join(err, h.Sync(), h.Close()); err != nil {
		return err
	}
	switch f.kind {
	case event:
		if err = r.Link(tmp, f.Path); errors.Is(err, fs.ErrExist) {
			if was, rerr := r.ReadFile(f.Path); rerr == nil && string(was) == f.Text {
				return nil
			}
		}
		return err
	case edited:
		free, err := lock(r, path.Join(dir, scratch+"lock"))
		if err != nil {
			return err
		}
		defer free()
		if was, err := r.ReadFile(f.Path); err != nil || string(was) != f.was {
			return cmp.Or(err, errMoved)
		}
	}
	return r.Rename(tmp, f.Path)
}

// lock keeps two edits of one file apart. A holder that was killed loses it after a while.
func lock(r *os.Root, p string) (free func(), err error) {
	for range 6000 {
		h, err := r.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return func() { _ = r.Remove(p) }, h.Close()
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if fi, err := r.Lstat(p); err == nil && time.Since(fi.ModTime()) > 10*time.Second {
			_ = r.Remove(p)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil, errors.New("another run is still writing here")
}

// sweep removes the scratch files of runs that were killed long ago.
func sweep(r *os.Root, dir string) {
	names, _ := fs.Glob(r.FS(), path.Join(dir, scratch+"*"))
	for _, n := range names {
		if fi, err := r.Lstat(n); err == nil && fi.Mode().IsRegular() && time.Since(fi.ModTime()) > time.Hour {
			_ = r.Remove(n)
		}
	}
}
