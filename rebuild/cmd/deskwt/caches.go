package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/medici-finance/assay/rebuild/internal/cellcache"
)

// caches is what a sweep did with the managed Go caches of cells.
type caches struct {
	checked, reclaimed, deferred, reaped int

	bytes int64
	lines []string
}

func (c caches) notable() bool { return c.reclaimed+c.deferred+c.reaped > 0 }

func (c caches) String() string {
	return fmt.Sprintf("cache-checked %d, cache-reclaimed %d (%d logical bytes), cache-deferred %d, cache-orphans-reaped %d",
		c.checked, c.reclaimed, c.bytes, c.deferred, c.reaped)
}

// cellsRoot is the directory that cells live under: the flag, $CELLS_ROOT, or the user's data directory.
func cellsRoot(flag string) string {
	if flag == "" {
		flag = os.Getenv("CELLS_ROOT")
	}
	if flag != "" {
		return flag
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "assay", "cells")
}

// sweepCaches takes each cell's cache back under its budget, and removes those of the directories this sweep removed.
func (s *sweep) sweepCaches() (c caches) {
	if s.cells == "" {
		return c
	}
	top := s.cells
	if abs, err := filepath.Abs(top); err == nil {
		top = abs
	}
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	info, err := os.Stat(top)
	if err != nil && !os.IsNotExist(err) {
		s.warn("%s", unread+"cells root "+top+" is unreadable — no cache root was pressure-checked: "+err.Error())
	}
	if err != nil || !info.IsDir() {
		return c
	}
	owners := map[string]string{}
	for _, rt := range s.gone {
		owners[cellcache.DomainFor(rt)] = rt
	}
	var reaped []string
	for _, cell := range s.findCells(top) {
		real, err := filepath.EvalSymlinks(cell)
		if err != nil {
			continue
		}
		name := cell
		if rel, err := filepath.Rel(top, cell); err == nil {
			name = rel
		}
		p, err := cellcache.Load(filepath.Join(real, "go-cache"))
		if err != nil {
			s.warn("could-not-check: cache root of cell %s: %v", name, err)
		}
		if p == nil {
			continue
		}
		if owner, orphan := owners[p.Domain]; orphan {
			if s.dryRun {
				c.lines = append(c.lines, "  REAP cache root "+p.Root+" — owning directory "+owner+
					" is a would-remove of this sweep (the lease set is re-checked at act time)")
				continue
			}
			done, err := cellcache.Reap(*p)
			if err != nil {
				s.warn("could-not-check: orphaned cache root %s (owner %s reaped this sweep): %v", p.Root, owner, err)
			} else if done {
				reaped = append(reaped, p.Root)
			}
			continue
		}
		c.checked++
		r := cellcache.Admit(*p, s.dryRun)
		switch r.Outcome {
		case cellcache.Clean:
		case cellcache.Deferred:
			c.deferred++
			if !s.dryRun {
				break
			}
			line := "  RECLAIM cache root " + p.Root + " — " + r.Reason
			if n := len(r.SkippedActive); n > 0 {
				line = fmt.Sprintf("  HOLD cache root %s — under pressure but %d active consumer record(s): active records protect mod/ and gopath/; "+
					"at act time only build/ entries older than %s are trimmed", p.Root, n, r.Policy.BuildAge())
			}
			c.lines = append(c.lines, line)
		default:
			s.warn("could-not-check: cache root of cell %s: %s", name, r.Reason)
		}
		if r.Reclaimed > 0 {
			c.reclaimed++
			c.bytes += r.Reclaimed
		}
	}
	slices.Sort(reaped)
	c.reaped = len(reaped)
	for _, root := range reaped {
		c.lines = append(c.lines, "  reaped orphaned cache root "+root+" — its owning directory was removed by this sweep and no consumer lease held")
	}
	return c
}

// findCells finds the directories with a cell.env. One inside another is not a cell, and only a link to a cell is followed.
func (s *sweep) findCells(top string) (cells []string) {
	_ = filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			s.warn("could-not-check: cannot read %s under the cells root: %v", path, err)
			return filepath.SkipDir
		}
		if path == top || !d.IsDir() && d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		if info, err := os.Stat(filepath.Join(path, "cell.env")); err != nil || info.IsDir() {
			return nil
		}
		cells = append(cells, path)
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	slices.Sort(cells)
	return cells
}
