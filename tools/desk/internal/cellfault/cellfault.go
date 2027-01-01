// Package cellfault reads a cell's two storage limits for `cellctl check` and the board:
// scratch the last applied sweep left over budget, and a volume with less free space than
// the floor. It only reads; nothing here reclaims anything.
package cellfault

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

// State says how a row reads. A limit that could not be read is Unknown, never OK.
type State int

const (
	OK State = iota
	Fault
	Unknown
	Unset // no limit is set to compare against
)

// Row is one limit's state and the sentence that explains it.
type Row struct {
	State State
	Text  string
}

// Scratch reports whether the last applied sweep of the scratch root ended over budget,
// however much it reclaimed on the way.
func Scratch(root string) Row {
	out, err := cellscratch.ReadOutcome(root)
	switch {
	case errors.Is(err, fs.ErrNotExist) && out.FailedSince:
		return Row{Unknown, "scratch budget: the periodic sweep has not finished and recorded no measurement (see run/scratch-maintenance.log)"}
	case errors.Is(err, fs.ErrNotExist):
		return Row{Unknown, "scratch budget: no applied sweep has recorded a measurement yet"}
	case err != nil:
		return Row{Unknown, "scratch budget: the sweep record cannot be read: " + err.Error()}
	}
	measured := fmt.Sprintf("the sweep at %s measured %s against a budget of %s and reclaimed %s",
		out.At.Format(time.RFC3339), size(uint64(out.Bytes)), size(uint64(out.Budget)), size(uint64(out.Reclaimed)))
	later := ""
	if out.FailedSince {
		later = "; a later sweep did not finish (see run/scratch-maintenance.log)"
	}
	switch {
	case out.OverBudget:
		return Row{Fault, "scratch over budget: " + measured + ", and it stayed over" + later}
	case out.FailedSince:
		return Row{Unknown, "scratch budget: " + measured + later}
	case out.Partial:
		return Row{Unknown, "scratch budget: " + measured + ", but could not account for everything"}
	}
	return Row{OK, "scratch within budget: " + measured}
}

// Disk compares the free space on the volume holding path with floor.
func Disk(path string, floor uint64) Row {
	if floor == 0 {
		return Row{Unset, "free disk floor: none set (CELL_GO_CACHE=on or DESK_MIN_FREE_BYTES sets one)"}
	}
	free, err := cellcache.DiskFree(path)
	if err != nil {
		return Row{Unknown, "free disk: cannot measure the volume holding " + path + ": " + err.Error()}
	}
	text := fmt.Sprintf("%s free on the volume holding %s, floor %s", size(free), path, size(floor))
	if free < floor {
		return Row{Fault, "low disk: " + text}
	}
	return Row{OK, "free disk: " + text}
}

func size(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d bytes", n)
}
