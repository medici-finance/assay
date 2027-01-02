package deskkit

import (
	"maps"
	"slices"
	"sync"
)

// manyItemsWidth is how many shared queries of ReadManyItems are under way at once.
const manyItemsWidth = 2

// ReadManyItems is ReadItems for any count of items: it sends a query for each size of them (at
// most BatchSize), a few at a time. Once one of them meets a limit that the others would meet too, no
// more are sent.
func ReadManyItems(f Forge, repo ForgeRepo, kind ItemKind, numbers []int, size int) map[int]ItemRead {
	width := 1
	if g, ok := backendOf(f).(*GitHubForge); ok {
		// The backend builds its client on first use, which must not be in several goroutines.
		if _, err := g.restClient(); err == nil {
			width = manyItemsWidth
		}
	}
	out := map[int]ItemRead{}
	var mu sync.Mutex
	limits := &readLimits{}
	var wg sync.WaitGroup
	slots := make(chan struct{}, width)
	for part := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(numbers))), size) {
		slots <- struct{}{}
		mu.Lock()
		limit := limits.stopsQueries()
		if limit != nil {
			maps.Copy(out, itemFailures(part, Unverifiable("could-not-check: "+string(kind)+" of "+repo.Slug()+": "+ForgeLimitSpentText, limit)))
		}
		mu.Unlock()
		if limit != nil {
			<-slots
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			got := ReadItems(f, repo, kind, part)
			mu.Lock()
			defer mu.Unlock()
			maps.Copy(out, got)
			for _, read := range got {
				limits.note(read.Limit())
			}
		})
	}
	wg.Wait()
	return out
}
