package adapters

import "fmt"

// openWalkPasses bounds the repeats of a page-number walk that things kept leaving.
const openWalkPasses = 5

// OpenPage is one page of a listing of open items.
type OpenPage[T any] struct {
	Rows []T
	// More is true when the listing goes on after this page.
	More bool
	// Cursor continues after the last row of this page, for a provider that gives one.
	Cursor string
}

// MovedError is returned when items kept leaving the listing during every pass over it. No partial
// list accompanies it, for the reason TruncatedError gives.
type MovedError struct {
	Repo   string
	Passes int
}

func (e *MovedError) Error() string {
	return fmt.Sprintf("could-not-check: open items of %s left the listing during each of %d passes over it, and each "+
		"one that leaves can hide another that is still open — refusing to hand back a set that may be PARTIAL",
		e.Repo, e.Passes)
}

// WalkOpen reads every page of a listing of open items, newest first, and returns each item that was
// open throughout.
//
// Such a listing shrinks while it is read. When an item on a page already read is closed, every later
// item moves up one place, and the first item of the next page moves onto the page already read: a walk
// by page number never sees it and ends without an error. A cursor names a place between two items, not
// a count, so a walk by cursors has no such gap. A walk that had to go by page number is repeated until
// a pass still holds every item of the pass before it: then nothing left during the earlier pass, so
// nothing was hidden from it. A listing of one page is one answer and needs neither.
//
// read is asked for page (from 1) and is given the cursor of the page before it, or "". It returns every
// row that the provider sent, also those that the caller will drop, because those move the others too.
// An item that a page repeats from an earlier page is returned once.
func WalkOpen[T any](repo string, maxPages, perPage int, number func(T) int, read func(page int, cursor string) (OpenPage[T], error)) ([]T, error) {
	var before map[int]bool
	for range openWalkPasses {
		var rows []T
		seen := map[int]bool{}
		cursor, byNumber, ended := "", false, false
		for page := 1; page <= maxPages && !ended; page++ {
			pg, err := read(page, cursor)
			if err != nil {
				return nil, err
			}
			byNumber = byNumber || page > 1 && cursor == ""
			var fresh []int
			for _, row := range pg.Rows {
				if n := number(row); !seen[n] {
					rows, fresh = append(rows, row), append(fresh, n)
				}
			}
			for _, n := range fresh {
				seen[n] = true
			}
			cursor, ended = pg.Cursor, !pg.More
		}
		if !ended {
			return nil, &TruncatedError{Repo: repo, Pages: maxPages, PageSize: perPage}
		}
		if !byNumber || before != nil && holds(seen, before) {
			return rows, nil
		}
		before = seen
	}
	return nil, &MovedError{Repo: repo, Passes: openWalkPasses}
}

func holds(all, some map[int]bool) bool {
	for n := range some {
		if !all[n] {
			return false
		}
	}
	return true
}
