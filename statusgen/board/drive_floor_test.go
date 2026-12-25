package board

import (
	"fmt"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

func ofFour(kind string, n int) (ss []*tree.Stream, items []any) {
	for i := range n {
		name := fmt.Sprintf("%s%d", kind, i)
		ss = append(ss, stream(name, "P1", many(name, 4)...))
		items = append(items, map[string]any{"stream": name})
	}
	return ss, items
}

// Of the 20 places, a drive gets 15 while other work waits, and all of them when none does. A stream
// never gets more than 4, or fewer if it or its drive says so.
func TestADriveFillsWhatNobodyElseNeeds(t *testing.T) {
	surge := map[string]any{"intensity": "surge"}
	count := func(b *Board) (driven, held int) {
		for _, d := range b.Queue {
			if d.Boost > 0 {
				driven++
			}
		}
		for _, d := range b.Decisions {
			if d.has(DriveCap) != nil {
				held++
			}
		}
		return driven, held
	}
	driven, items := ofFour("a", 5)
	free, _ := ofFour("z", 2)
	w := world(append(driven, free...)...)
	w.Reg.Drives = []tree.Record{drive("go", surge, items...)}
	b := Build(w, Options{})
	if n, held := count(b); len(b.Queue) != 20 || n != 15 || held != 5 {
		t.Errorf("beside other work: %d of %d places, %d held", n, len(b.Queue), held)
	}
	driven, items = ofFour("a", 6)
	w = world(driven...)
	w.Reg.Drives = []tree.Record{drive("go", surge, items...)}
	b = Build(w, Options{})
	if n, held := count(b); len(b.Queue) != 20 || n != 20 || held != 4 {
		t.Errorf("alone: %d of %d places, %d held", n, len(b.Queue), held)
	}
	for _, c := range []struct{ own, drives, want int }{{0, 0, 4}, {2, 1, 1}, {1, 3, 1}, {0, 6, 4}} {
		s := stream("a", "P1", many("a", 8)...)
		s.MaxConcurrent = c.own
		w := world(s, stream("b", "P1", many("b", 4)...))
		w.Forge.Branches = tree.Read("main")
		w.Reg.Drives = []tree.Record{drive("go", surge, map[string]any{"stream": "a", "drive-stream-cap": c.drives})}
		if got := strings.Count(queued(Build(w, Options{})), "a/"); got != c.want {
			t.Errorf("max-concurrent %d, drive-stream-cap %d: %d places, want %d", c.own, c.drives, got, c.want)
		}
	}
}

// A drive over more than two fifths of what could start says so on the board, and the more it covers
// the less each brief gets.
func TestAWideDriveCountsLess(t *testing.T) {
	last := 0
	for _, c := range []struct {
		covers int // of 100
		full   bool
	}{{30, true}, {40, true}, {41, false}, {50, false}, {60, false}, {80, false}, {100, false}} {
		w := world(stream("a", "P1", many("a", c.covers)...), stream("b", "P1", many("b", 100-c.covers)...))
		w.Reg.Drives = []tree.Record{drive("go", map[string]any{"intensity": "focus"}, map[string]any{"stream": "a"})}
		b := Build(w, Options{})
		got := b.Decision("a/01").Boost
		if c.full != (got == intensityPoints["focus"]) || got <= 0 || last > 0 && got > last {
			t.Errorf("a drive over %d%%: %d points after %d", c.covers, got, last)
		}
		last = got
		note := fmt.Sprintf("**DRIVE COVERAGE — `go`** covers %d%% of what could start, so each of its briefs gets less.", c.covers)
		if strings.Contains(b.Status(), note) == c.full {
			t.Errorf("a drive over %d%%: the page has the note: %t", c.covers, c.full)
		}
	}
}
