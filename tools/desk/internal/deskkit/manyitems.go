package deskkit

import (
	"maps"
	"slices"
	"sync"
)

// manyItemsWidth is how many shared queries of ReadManyItems are under way at once.
const manyItemsWidth = 4

// ReadManyItems is ReadItems for any count of items: it sends a query for each BatchSize of them,
// a few at a time.
func ReadManyItems(f Forge, repo ForgeRepo, kind ItemKind, numbers []int) map[int]ItemRead {
	width := 1
	if g, ok := backendOf(f).(*GitHubForge); ok {
		// The backend builds its client on first use, which must not be in several goroutines.
		if _, err := g.restClient(); err == nil {
			width = manyItemsWidth
		}
	}
	out := map[int]ItemRead{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, width)
	for part := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(numbers))), BatchSize(kind)) {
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
