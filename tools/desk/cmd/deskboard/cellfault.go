package main

import (
	"os"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"github.com/medici-finance/assay/tools/desk/internal/cellfault"
)

// cellFaults reads the storage limits of the cell this desk session runs in, found by the
// ASSAY_SCRATCH_ROOT its launch set. Only crossed or unreadable limits make a line.
func cellFaults() (lines []string) {
	root := os.Getenv("ASSAY_SCRATCH_ROOT")
	if root == "" {
		return nil
	}
	rows := []cellfault.Row{cellfault.Scratch(root)}
	p, err := cellcache.FromEnv(os.Environ())
	var floor uint64
	if err == nil {
		value, set := os.LookupEnv("DESK_MIN_FREE_BYTES")
		floor, err = cellcache.MinFree(p, value, set)
	}
	if err != nil {
		rows = append(rows, cellfault.Row{State: cellfault.Unknown, Text: "free disk floor: " + err.Error()})
	} else {
		rows = append(rows, cellfault.Disk(root, floor))
	}
	for _, r := range rows {
		switch r.State {
		case cellfault.Fault:
			lines = append(lines, "CELL-FAULT: "+r.Text)
		case cellfault.Unknown:
			lines = append(lines, "CELL-UNKNOWN: "+r.Text)
		}
	}
	return lines
}
