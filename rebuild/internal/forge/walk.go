package forge

import (
	"fmt"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// walk reads a cursor list in pages of 25. A page that fails in a passing way
// is asked for again at half the size, down to 6, at most 4 times.
type walk[T any] struct {
	what        string
	maxItems    int // 0: only maxRequests limits the walk
	maxRequests int // 0: as many as maxItems can need
	key         func(T) int
}

func (w walk[T]) read(fetch func(after any, size int) (conn[T], error)) (items []T, cut bool, err error) {
	const floor, retryMax = 6, 4
	limit := w.maxRequests
	if limit == 0 {
		limit = (w.maxItems+floor-1)/floor + retryMax
	}
	seen := map[int]bool{}
	size, requests, retries, cursor := 25, 0, 0, ""
	for {
		want := size
		if w.maxItems > 0 {
			want = min(want, w.maxItems-len(items))
		}
		if requests >= limit {
			return nil, false, because(fmt.Errorf("page walk reached its request ceiling (%d request(s)) with more items still reported — "+
				"refusing to hand back a partial set", requests), "%s read could not be completed", w.what)
		}
		requests++
		var after any
		if cursor != "" {
			after = cursor
		}
		page, err := fetch(after, want)
		if err != nil {
			reason := ""
			switch {
			case !isPassing(err):
				return nil, false, err
			case want <= floor:
				reason = fmt.Sprintf("page size at its floor of %d", floor)
			case retries >= retryMax:
				reason = fmt.Sprintf("retry budget of %d spent", retryMax)
			case requests >= limit:
				reason = fmt.Sprintf("request ceiling of %d reached", limit)
			}
			if reason != "" {
				return nil, false, kit.Unverifiable(fmt.Sprintf("%s read could not be completed: %d request(s), %d retried at a smaller page, last page size %d (%s)",
					w.what, requests, retries, want, reason), err)
			}
			size = max(want/2, floor)
			retries++
			continue
		}
		for _, it := range page.Nodes {
			if seen[w.key(it)] {
				continue
			}
			seen[w.key(it)] = true
			if w.maxItems > 0 && len(items) >= w.maxItems {
				return items, true, nil
			}
			items = append(items, it)
		}
		next := page.PageInfo
		switch {
		case !next.HasNextPage:
			return items, false, nil
		case w.maxItems > 0 && len(items) >= w.maxItems:
			return items, true, nil
		case next.EndCursor == "" || next.EndCursor == cursor:
			return nil, false, because(fmt.Errorf("provider reports more items but its cursor does not advance (after %q, %d request(s)) — "+
				"refusing to repeat the same page or hand back a partial set", cursor, requests), "%s read could not be completed", w.what)
		}
		cursor = next.EndCursor
	}
}
