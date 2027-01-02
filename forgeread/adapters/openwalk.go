package adapters

import "fmt"

const (
	// openWalkMisses bounds the pages in a row that did not join on to what was read before them.
	openWalkMisses = 8
	// openWalkStepBack is how many times further back each of those asks than the one before it.
	openWalkStepBack = 8
)

// OpenPage is one page of a listing of open items.
type OpenPage[T any] struct {
	Rows []T
	// More is true when the listing goes on after this page.
	More bool
	// Cursor continues after the last row of this page, for a provider that gives one.
	Cursor string
}

// MovedError is returned when items left the listing so fast that no page joined on to the ones before
// it. No partial list accompanies it, for the reason TruncatedError gives.
type MovedError struct {
	Repo   string
	Misses int
}

func (e *MovedError) Error() string {
	return fmt.Sprintf("could-not-check: open items of %s left the listing while it was read, and %d pages in a row did "+
		"not join on to the ones before them, so an item that is still open may lie between — refusing to hand back a "+
		"set that may be PARTIAL", e.Repo, e.Misses)
}

// WalkOpen reads every page of a listing of open items, newest first, and returns each item that was
// open throughout, once.
//
// Such a listing moves while it is read. When an item on a page already read is closed, every later item
// moves up one place, and the first item of the next page moves onto the page already read: a walk by
// page number never sees it and ends without an error. Reading the list again does not show that this
// happened, because the item may be open again by then, or have been opened and closed between two pages.
//
// A cursor names a place between two items, not a count, so a walk by cursors has no such gap. Without
// one, each page is asked for so that it begins before the last ended, and counts only if it holds an
// item that was read before. One page is one answer: whatever was open throughout and stands between
// that item and the end of the page is on it. So the pages join on to each other whatever closed, opened
// or was reopened in between. A page that does not join on is dropped, and the next one begins further
// back, at the start of the list if need be, where there is nothing to join on to.
//
// read is asked for a page of size items, by its number (from 1), and is given the cursor of the page
// before it, or "". It returns every row that the provider sent, also those that the caller will drop,
// because those move the others too. A listing of more than maxPages*perPage items is a TruncatedError.
func WalkOpen[T any](repo string, maxPages, perPage int, number func(T) int, read func(page, size int, cursor string) (OpenPage[T], error)) ([]T, error) {
	var rows []T
	seen := map[int]bool{}
	page, size, cursor := 1, perPage, ""
	start, end := 0, 0 // the places in the listing of this page and of the end of what was read
	back, misses := 1, 0
	for asked := 1; asked <= 3*maxPages; asked++ {
		pg, err := read(page, size, cursor)
		if err != nil {
			return nil, err
		}
		var fresh []T
		for _, row := range pg.Rows {
			if !seen[number(row)] {
				fresh = append(fresh, row)
			}
		}
		if start == 0 || cursor != "" || len(fresh) < len(pg.Rows) {
			rows = append(rows, fresh...)
			for _, row := range fresh {
				seen[number(row)] = true
			}
			if !pg.More {
				if len(rows) > maxPages*perPage { // the pages overlap, so the last one can end past the ceiling
					break
				}
				return rows, nil
			}
			// A page shorter than asked for may have been cut off, so the next begins where its rows
			// end. If that shows nothing new, those places are not for this reader to see.
			end, back, cursor = start+len(pg.Rows), 1, pg.Cursor
			if len(fresh) == 0 {
				end = start + size
			} else {
				misses = 0
			}
		} else {
			if misses++; misses == openWalkMisses {
				return nil, &MovedError{Repo: repo, Misses: misses}
			}
			back *= openWalkStepBack
		}
		if end >= maxPages*perPage {
			break
		}
		if cursor != "" {
			page, size, start = asked+1, perPage, end
			continue
		}
		page, size = pageFrom(max(end-back, 0), perPage)
		start = (page - 1) * size
	}
	return nil, &TruncatedError{Repo: repo, Pages: maxPages, PageSize: perPage}
}

// pageFrom gives the page of at most perPage items that begins at place at or before it and ends the
// furthest on. A page number counts pages of its own size, so most sizes begin somewhere else.
func pageFrom(at, perPage int) (page, size int) {
	for s := perPage; s > 0; s-- {
		if p := at/s + 1; p*s > page*size {
			page, size = p, s
		}
	}
	return page, size
}
