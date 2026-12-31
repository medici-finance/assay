package tree

import (
	"bytes"
	"cmp"
	"crypto/sha1"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Keep is the file that lets git hold the records of a stream without a brief.
const Keep = ".gitkeep"

// native reads every record of a converted stream, by brief.
func (l *loader) native(s *Stream) map[fact.ID][]fact.Event {
	dir := path.Join(s.Path, "records")
	nums, err := l.src.list(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // nothing has happened to its briefs yet; that records went away is seen beside the base
	}
	if err != nil {
		l.gap(dir, err, true)
		return nil
	}
	var paths []string
	for _, n := range nums {
		if n.name == Keep && !n.dir {
			continue
		}
		d := path.Join(dir, n.name)
		es, err := l.src.list(d)
		if !n.dir {
			err = errors.New("only one directory per brief belongs here")
		}
		if err != nil {
			l.gap(d, err, true)
			continue
		}
		for _, e := range es {
			paths = append(paths, path.Join(d, e.name))
		}
	}
	l.src.fetch(paths)
	got := make([][]fact.Event, len(paths))
	each(len(paths), func(i int) { got[i] = l.records(s, paths[i]) })
	out := map[fact.ID][]fact.Event{}
	for _, es := range got {
		for _, e := range es {
			out[e.Brief] = append(out[e.Brief], e)
		}
	}
	for id, es := range out { // one order for every reader
		if bad := fact.Sort(es); len(bad) > 0 {
			var moves []string
			for _, e := range bad {
				moves = append(moves, fmt.Sprintf("%s to %s", cmp.Or(e.State.From, "any state"), e.State.To))
			}
			l.gap(path.Join(dir, id.Num()), fmt.Errorf("changes of state have the same time, %s, and do not follow from each other in exactly one order (%s), so where the brief stands is not known: take their files out of this change and record them again, one after the other",
				bad[0].At.UTC().Format(time.RFC3339Nano), strings.Join(moves, ", ")), true)
		}
	}
	return out
}

// blobID is the name git gives a file with this content.
func blobID(raw []byte) string {
	return fmt.Sprintf("%x", sha1.Sum(append(fmt.Appendf(nil, "blob %d\x00", len(raw)), raw...)))
}

// records reads one record file. A record that does not decode, sits in another brief's directory
// or was edited after it was written is a gap, never a fact.
func (l *loader) records(s *Stream, p string) (out []fact.Event) {
	raw, err := l.src.read(p)
	if err != nil {
		l.gap(p, err, true)
		return nil
	}
	want, name := fact.ID(s.Name+"/"+path.Base(path.Dir(p))), path.Base(p)
	blob := blobID(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")))
	take := func(at string, raw []byte, imported bool) {
		e, err := fact.DecodeEvent(raw)
		switch {
		case err != nil:
		case e.Brief != want:
			err = fmt.Errorf("the event is about %s", e.Brief)
		case imported != (e.Basis != fact.Recorded):
			err = fmt.Errorf("basis %q does not belong in this file", e.Basis)
		case !imported && e.FileName() != name:
			err = fmt.Errorf("the content does not match the name, which should be %s", e.FileName())
		}
		if err != nil {
			l.gap(at, err, true)
			return
		}
		if e.Src = at; !imported {
			e.Blob = blob
		}
		out = append(out, e)
	}
	switch {
	case name == importFile:
		l.mu.Lock()
		l.imported[p] = blob
		l.mu.Unlock()
		lines(raw, func(n int, b []byte) { take(fmt.Sprintf("%s:%d", p, n), b, true) })
	case strings.HasSuffix(name, ".json"):
		take(p, raw, false)
	default:
		l.gap(p, errors.New("not a record"), true)
	}
	return out
}

// nativeErr drops what is wrong with the table of a converted README: nobody reads it.
func nativeErr(err error) error {
	if errors.Is(err, errTable) {
		return nil
	}
	return err
}

// nativeFacts gives the briefs of a converted stream their checks and events, and returns those of the
// issue files that it has put away.
func (l *loader) nativeFacts(s *Stream) map[fact.ID][]fact.Event {
	shelved := map[fact.ID][]fact.Event{}
	events := l.native(s)
	for _, b := range s.Briefs {
		var err error
		if b.Checks, err = fact.DecodeChecks(b.Meta["checks"]); err != nil {
			l.gap(b.Path, fmt.Errorf("checks: %w", err), true)
		}
		b.Events = events[b.ID]
		b.State = fact.Reduce(b.Checks, b.Events)
		delete(events, b.ID)
	}
	for id, es := range events {
		if slices.ContainsFunc(l.shelf, func(b *Brief) bool { return b.ID == id && b.Stream == s && b.Placeholder }) {
			shelved[id] = es
			continue
		}
		l.gap(path.Join(s.Path, "records", id.Num()), errors.New("records for a brief that has no file"), true)
	}
	return shelved
}
