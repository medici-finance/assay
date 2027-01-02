package main

// cacheahead.go — a cell cache whose last measurement is only old is measured
// beside the rest of a live sweep, not after it.
//
// A measurement older than cellcache.AdmitMaxAge has to be taken again, however
// small the cache was: nothing that is cheap to read says how much a cache in use
// has grown, and this sweep is what notices that one has passed its budget. It
// reads every file of the cache, so a sweep that took it last waited for it at
// almost every desk start. Started first, it costs the sweep only the time by
// which it outlasts the rest.
//
// Only a cache that the old numbers and the free space now put well inside its
// limits is started early. One that may be near them waits for its turn in
// sweepCellCaches, as before: a worktree removed until then can be what gives the
// space back. So does one that lies in a registered worktree or belongs to one,
// because this sweep may remove it. A dry run starts nothing: it does not measure
// a cache that is only old.

import (
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
)

// cacheAnswer is what AdmitRecorded said of one cache root.
type cacheAnswer struct {
	rep cellcache.Report
	err error
}

// measureAhead starts the measurements and returns the function that waits for
// them: the answer of every root measured, by its path.
func measureAhead(cellsRoot string, worktrees []string) func() map[string]cacheAnswer {
	got := map[string]cacheAnswer{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// What discovery cannot read is said once, by sweepCellCaches.
		var warns []string
		for _, cell := range discoverCells(canonicalCellsRoot(cellsRoot), &warns) {
			canonical, err := filepath.EvalSymlinks(cell)
			if err != nil {
				continue
			}
			root := filepath.Join(canonical, "go-cache")
			p, err := cellcache.LoadMarkedPolicy(root)
			if err != nil || p == nil || ownedByWorktree(p, worktrees) || !cellcache.OnlyOld(root) {
				continue
			}
			rep, err := cellcache.AdmitRecorded(p.Root, false)
			got[p.Root] = cacheAnswer{rep, err}
		}
	}()
	return func() map[string]cacheAnswer {
		<-done
		return got
	}
}

// ownedByWorktree reports whether the cache lies in one of the worktrees, or its
// owner is one.
func ownedByWorktree(p *cellcache.Policy, worktrees []string) bool {
	for _, rt := range worktrees {
		if p.Domain == cellcache.DomainFor(rt) || strings.HasPrefix(p.Root, rt+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
