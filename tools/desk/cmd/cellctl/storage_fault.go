package main

import (
	"os"
	"path/filepath"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"github.com/medici-finance/assay/tools/desk/internal/cellfault"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checkStorage adds the scratch budget and free-disk rows, so an over-budget root is read
// here instead of only in run/scratch-maintenance.log. A cell that never launched a desk
// has no scratch root and gets no rows.
func (c *Cell) checkStorage(k *checker) {
	root := filepath.Join(c.Dir, "run", "scratch")
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return
	}
	budget := cellfault.Scratch(root)
	if budget.State == cellfault.Fault {
		budget.Text += " — `cellctl scratch " + deskkit.ShellQuote(c.Name) + " sweep` lists what is kept and why"
	}
	k.storageRow(budget)
	p, err := c.cachePolicy()
	if err != nil {
		k.cnc("free disk floor: %v", err)
		return
	}
	floor, err := cellcache.MinFree(p, c.Env.Get("DESK_MIN_FREE_BYTES"), c.Env.IsSet("DESK_MIN_FREE_BYTES"))
	if err != nil {
		k.cnc("free disk floor: %v", err)
		return
	}
	k.storageRow(cellfault.Disk(root, floor))
}

func (k *checker) storageRow(r cellfault.Row) {
	switch r.State {
	case cellfault.Fault:
		k.fault("%s", r.Text)
	case cellfault.Unknown:
		k.cnc("%s", r.Text)
	case cellfault.Unset:
		k.na("%s", r.Text)
	default:
		k.chk(true, "%s", r.Text)
	}
}
