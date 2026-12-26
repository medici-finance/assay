package tree

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// importOf is the brief, as stream/NN, whose converted past the file holds; "" when it is no such file.
func importOf(p string) fact.ID {
	d := strings.Split(p, "/")
	if n := len(d); n > 4 && d[0] == "docs" && d[n-3] == "records" && d[n-1] == importFile {
		return fact.ID(d[n-4] + "/" + d[n-2])
	}
	return ""
}

// asConverted gives every brief the past that the conversion wrote down, as it stood when that landed.
// Whatever a later change did to such a file counts for nothing and is reported. A brief may have got
// another number since, and then it keeps the past of its old one. Before the conversion has landed,
// and in a history that was cut off, there is nothing to hold it against.
func (l *loader) asConverted(ctx context.Context, g *Git) {
	if g == nil || g.first == nil || g.Shallow {
		return
	}
	cat, err := l.t.cat()
	var old *commit
	if err == nil {
		old, err = openCommit(ctx, l.t.Root, g.first.Hash, cat)
	}
	if err != nil {
		l.gap(streamsDir, fmt.Errorf("the conversion of the board in %s: %w", g.first.Hash[:9], err), true)
		return
	}
	was, now := map[fact.ID]string{}, map[fact.ID]string{}
	for p := range old.blobs {
		if id := importOf(p); id != "" {
			was[id] = p
		}
	}
	for p := range l.imported {
		now[importOf(p)] = p
	}
	says := func(s source, p string) string { // whatever the number of the brief
		raw, err := s.read(p)
		if err != nil {
			return err.Error()
		}
		var out strings.Builder
		lines(raw, func(_ int, b []byte) {
			var e map[string]any
			if json.Unmarshal(b, &e) == nil {
				delete(e, "brief")
				b, _ = json.Marshal(e)
			}
			out.Write(append(b, '\n'))
		})
		return out.String()
	}
	moved := map[string]int{} // what is known of briefs that are not there any more under their number
	for _, id := range slices.Sorted(maps.Keys(was)) {
		if now[id] == "" {
			moved[says(old, was[id])]++
		}
	}
	claimed := map[string]int{}
	for _, id := range slices.Sorted(maps.Keys(now)) {
		if was[id] == "" {
			if s := says(l.src, now[id]); claimed[s] < moved[s] {
				claimed[s]++
				delete(now, id)
			}
		}
	}
	for _, s := range slices.Concat(l.t.Streams, l.t.Archived) {
		for _, b := range s.Briefs {
			then, here := was[b.ID], now[b.ID]
			if !s.Native || then == "" && here == "" || then != "" && here != "" && l.imported[here] == old.blobs[then] {
				continue
			}
			if then != "" && here == "" && claimed[says(old, then)] > 0 {
				continue // the number is another brief's now
			}
			events := slices.DeleteFunc(slices.Clone(b.Events), func(e fact.Event) bool { return e.Basis != fact.Recorded })
			if then != "" {
				raw, err := old.read(then)
				if err != nil {
					l.gap(then, err, true)
				}
				lines(raw, func(n int, raw []byte) {
					if e, err := fact.DecodeEvent(raw); err == nil && e.Brief == b.ID {
						e.Src = fmt.Sprintf("%s:%d", then, n)
						events = append(events, e)
					}
				})
			}
			fact.Sort(events)
			b.Events, b.State = events, fact.Reduce(b.Checks, events)
			l.gap(path.Join(s.Path, "records", b.ID.Num()), fmt.Errorf("%s does not hold what the conversion wrote in %s, so only that counts: put the file back as it was there, and record what is new with the tool", importFile, g.first.Hash[:9]), true)
		}
	}
}
