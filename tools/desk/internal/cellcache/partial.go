package cellcache

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// entryLimit is the entry budget of one cache pass, per tree: the largest one,
// unless ASSAY_MAINTENANCE_ENTRY_LIMIT sets another. A pass that gives up at the
// limit records that it could not measure, and no launch leans on that record,
// so a limit that a cache within its byte budget can reach stops the cell. What
// the budget bounds is memory, and the time the lock is held while a trim lists
// entries or whole roots are removed; the measuring walk does not hold the lock.
func entryLimit() (int, error) {
	return deskkit.MaintenanceEntryLimitOr(deskkit.MaintenanceEntriesMax)
}

// partial is the reason of a pass that did not measure or clean in full: what
// failed, how much space a launch is short of, and the command that helps.
func (m *manager) partial(what string, r Report) string {
	parts := []string{what + ": " + failureText(r)}
	free := r.After.AvailableBytes
	if free == nil {
		free = r.Before.AvailableBytes
	}
	if short := m.p.freeShort(free); short > 0 {
		parts = append(parts, fmt.Sprintf("free space is %s short: a launch needs %s, the floor plus a quarter of the budget, and has %s", sized(short), sized(m.p.freeNeed()), about(*free)))
	}
	return strings.Join(append(parts, m.partialRemedy(r.Failures)), "; ")
}

// partialRemedy names the command that helps after the failures of a pass. Only
// the entry limit needs more than another clean.
func (m *manager) partialRemedy(failures []string) string {
	var empty []string
	wide := false
	for _, f := range failures {
		// A failure is "<step>: <error>", and an error can carry the name of an
		// entry: only one that begins with the limit is about the limit.
		_, what, _ := strings.Cut(f, ": ")
		if !strings.HasPrefix(what, deskkit.ErrScanLimit.Error()) || strings.HasPrefix(what, deskkit.ErrScanDepth.Error()) {
			continue
		}
		wide = true
		for _, tree := range []struct{ name, env, flag string }{{"build", "GOCACHE", "-cache"}, {"mod", "GOMODCACHE", "-modcache"}} {
			if strings.HasPrefix(f, "measure "+tree.name+":") {
				path := filepath.Join(m.p.Root, tree.name)
				// DisplayPath quotes a path with a character that is not graphic, a double
				// quote or a backslash; none of those goes into a command to paste.
				if shown := deskkit.DisplayPath(path); shown != path {
					empty = append(empty, fmt.Sprintf("go clean %s and %s set to the directory %s", tree.flag, tree.env, shown))
					continue
				}
				empty = append(empty, fmt.Sprintf("%s=%s go clean %s", tree.env, deskkit.ShellSingleQuote(path), tree.flag))
			}
		}
	}
	switch {
	case wide && m.inventoryLimit() < deskkit.MaintenanceEntriesMax:
		return fmt.Sprintf("run ASSAY_MAINTENANCE_ENTRY_LIMIT=%d %s before retrying launch", deskkit.MaintenanceEntriesMax, cleanCommand)
	case len(empty) > 0:
		return fmt.Sprintf("the entry limit is already the largest, so with no live consumer empty the cache with %s, then %s", strings.Join(empty, " and "), cleanFirst)
	}
	return cleanFirst
}

// failureText is the failures on one line: the first few, and how many more. A
// failure can carry the name of a cache entry, which a confined role chooses, and
// this text goes to a terminal beside the command to run: a character that is
// not graphic is escaped (deskkit.GraphicText). A record keeps only the first
// few failures and counts the rest in Omitted.
func failureText(r Report) string {
	const shown = 3
	var out []string
	for i, f := range r.Failures {
		if i == shown {
			out = append(out, fmt.Sprintf("and %d more", len(r.Failures)+r.Omitted["failures"]-shown))
			break
		}
		out = append(out, deskkit.GraphicText(clip(strings.ReplaceAll(f, "\n", ", "))))
	}
	return strings.Join(out, ", ")
}

const tenthGB = 100_000_000

// sized is an amount a person has to reach: bytes, and from 0.1 GB on also GB, rounded up.
func sized(n uint64) string { return withGB(n, tenthGB-1) }

// about is sized for an amount that is there, rounded to the nearest.
func about(n uint64) string { return withGB(n, tenthGB/2) }

func withGB(n, round uint64) string {
	if n < tenthGB {
		return fmt.Sprintf("%d bytes", n)
	}
	t := n/tenthGB + (n%tenthGB+round)/tenthGB
	return fmt.Sprintf("%d bytes (%d.%d GB)", n, t/10, t%10)
}
