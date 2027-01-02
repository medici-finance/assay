package deskkit

import (
	"maps"
	"slices"
	"sync"
)

// manyItemsWidth is how many shared queries of ReadManyItems are under way at once.
const manyItemsWidth = 2

// ReadManyItems is ReadItems for any count of items: it sends a query for each size of them (at
// most BatchSize), a few at a time. What a limit that one of them meets is for, the others do not send.
func ReadManyItems(f Forge, repo ForgeRepo, kind ItemKind, numbers []int, size int) map[int]ItemRead {
	width := 1
	if g, ok := backendOf(f).(*GitHubForge); ok {
		// The backend builds its client on first use, which must not be in several goroutines.
		if _, err := g.restClient(); err == nil {
			width = manyItemsWidth
		}
	}
	f = StopAtLimit(f, &LimitStop{Any: kind == ItemChangeCommits})
	out := map[int]ItemRead{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, width)
	for part := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(numbers))), size) {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			got := ReadItems(f, repo, kind, part)
			mu.Lock()
			defer mu.Unlock()
			maps.Copy(out, got)
		})
	}
	wg.Wait()
	return out
}
