package width

import (
	"fmt"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const ProviderUnknown = "unknown: forge write quota and other hosts' writes are not observed by this read"

// Capacity is how many more items a loop could land on one repository.
type Capacity struct {
	Repo           string
	Gate           kit.MeterGate
	Meters         *kit.MeterSnapshot
	PerItem        int // writes to land one item
	InFlight       int
	InFlightSource string
	Items          int
	Blocked        bool
}

// Capacity reads the meters that landing on repo passes. A negative inFlight counts every slot as busy.
func (p Pool) Capacity(repo string, inFlight int, now time.Time) (*Capacity, error) {
	if strings.TrimSpace(repo) == "" {
		return nil, kit.Refusedf("refused: a landing-capacity read for %s needs a repo; "+
			"the meters are per repo and a repo-less read would describe the tool-wide fallback instead", p.Loop)
	}
	if p.perItem < 1 {
		return nil, kit.Unverifiable(p.Loop+" has no per-item write cost; capacity cannot be derived", nil)
	}
	pr := 0
	if p.perTarget {
		pr = 1
	}
	snap, err := kit.ReadMeters(p.gate, p.tool, repo, pr, p.perTarget, now)
	if err != nil {
		return nil, err
	}
	c := &Capacity{Repo: repo, Gate: p.gate, Meters: snap, PerItem: p.perItem, InFlight: inFlight, InFlightSource: "caller-supplied",
		Blocked: !snap.Admits}
	if inFlight < 0 {
		if c.InFlight, _, err = p.Current(now); err != nil {
			return nil, err
		}
		c.InFlightSource = fmt.Sprintf("assumed: every slot of the resolved width (%d) holds an unlanded item", c.InFlight)
	}
	if !c.Blocked {
		c.Items = max(snap.Remaining-c.InFlight*p.perItem, 0) / p.perItem
	}
	return c, nil
}

// WidenBound is the width that waiting items and capacity would justify, never below the present one, and what
// keeps it from being more.
func WidenBound(width, limit, waiting int, c *Capacity) (target int, why string) {
	switch {
	case c == nil:
		return width, "landing capacity was not read"
	case c.Blocked:
		return width, fmt.Sprintf("the landing write budget on %s refuses now", c.Repo)
	}
	target, why = limit, "the roster maximum"
	if n := c.InFlight + max(waiting, 0); n < target {
		target, why = n, "the actionable depth"
	}
	if n := c.InFlight + c.Items; n < target {
		target, why = n, fmt.Sprintf("landing capacity on %s (%d more item(s) after %d reserved)", c.Repo, c.Items, c.InFlight)
	}
	return max(target, width), why
}
