package tree

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// native reads every record of a converted stream, by brief.
func (l *loader) native(s *Stream) map[fact.ID][]fact.Event {
	dir := path.Join(s.Path, "records")
	nums, err := l.src.list(dir)
	if err != nil {
		l.gap(dir, err, true)
		return nil
	}
	var paths []string
	for _, n := range nums {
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
	for _, es := range out { // one order for every reader: time, then file
		slices.SortStableFunc(es, func(a, b fact.Event) int { return a.At.Compare(b.At) })
	}
	return out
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
		e.Src = at
		out = append(out, e)
	}
	switch {
	case name == "import.jsonl":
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

// nativeFacts gives the briefs of a converted stream their checks and events.
func (l *loader) nativeFacts(s *Stream) {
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
	for id := range events {
		l.gap(path.Join(s.Path, "records", id.Num()), errors.New("records for a brief that has no file"), true)
	}
}
