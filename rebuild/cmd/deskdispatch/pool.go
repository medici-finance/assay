package main

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/repair"
	"github.com/medici-finance/assay/rebuild/internal/width"
)

// While the repair policy is on, fresh work may not take the last slots of the pool that waiting repairs have reserved.

const (
	repairPolicy = "repair-admission-v1"
	pool         = "worker-desk"
)

// claimAdmitted takes the claim. Under the repair policy one dispatcher at a time counts the pool and claims.
func (c *claimer) claimAdmitted() error {
	if strings.TrimSpace(os.Getenv("ASSAY_REPAIR_ADMISSION")) != "on" {
		return c.acquire()
	}
	step := fmt.Sprintf("%s (admission, policy %s)", stepAdmission, repairPolicy)
	lease := c.repo[strings.LastIndex(c.repo, "/")+1:] + "--" + pool + "--admission"
	if r := c.run("acquire", lease); r.Failed() {
		if kit.ExitStatusOf(r.Err) == kit.ExitRefused {
			return unsure(step, nil, "another dispatcher holds the serialization lease for this "+
				"scope — retry next tick; admitting past an unresolved lease is exactly the multi-host race "+
				"the lease exists to stop")
		}
		return unsure(step, fmt.Errorf("acquire admission lease %s in %s: %s", lease, c.repo, r.Said()),
			"the serialization lease could not be established — fail closed, never assume a free slot")
	}
	defer func() {
		if r := c.run("release", lease); r.Failed() {
			c.o.say("%s WARNING: admission lease not released (release admission lease %s in %s: %s) — it expires by the claim "+
				"backend's TTL", stepAdmission, lease, c.repo, r.Said())
		}
	}()
	if err := c.fits(step, lease); err != nil {
		return err
	}
	return c.acquire()
}

func (c *claimer) fits(step, lease string) error {
	now := time.Now()
	owed, waiting, mine, err := owedRepairs(c.o, now)
	if err != nil {
		return unsure(step, err, "the item's class could not be resolved from the work source")
	}
	p, err := width.For(pool)
	var slots int
	var reserve width.Reserve
	if err == nil {
		slots, _, err = p.Current(now)
	}
	if err == nil {
		reserve, _, err = p.CurrentReserve(now)
	}
	if err != nil {
		return unsure(step, err, "the loop's width/reservation could not be read")
	}
	list := call(c.o.root, c.auth.env, c.tool, append([]string{"list", "--repo", c.repo}, c.auth.args...)...)
	if list.Failed() {
		return unsure(step, fmt.Errorf("list dispatch claims in %s: %s", c.repo, list.Said()),
			"live occupancy could not be read — fail closed, never assume a free slot")
	}
	held := 0
	for row := range strings.SplitSeq(list.Stdout, "\n") {
		stale, _, _ := staleHolder(row)
		if id := heldClaim(row); id != "" && id != lease && !stale {
			held++
		}
	}
	class, floor, free := "fresh", 0, slots-held
	if mine {
		class = "rework"
	}
	if owed > 0 {
		floor = reserve["rework"]
	}
	var why string
	switch {
	case free <= 0:
		why = fmt.Sprintf("pool full: %d/%d slots occupied, no free slot for %s work — a slot must free first", held, slots, class)
	case mine:
		c.o.say("%s OK (policy %s): rework admitted — rework admitted: reserved work fills its own reservation (%d/%d slots occupied)",
			stepAdmission, repairPolicy, held, slots)
		return nil
	case free <= floor:
		why = fmt.Sprintf("fresh dispatch held: %d free slot(s) at or below the reserved floor (rework=%d) while %s is runnable — "+
			"admitting fresh work now would steal a slot reserved for it", free, floor, cmp.Or(waiting, "a reserved-class item"))
	default:
		c.o.say("%s OK (policy %s): fresh admitted — fresh admitted: %d free slot(s) above the reserved floor (%d)",
			stepAdmission, repairPolicy, free, floor)
		return nil
	}
	return refuse(step, "%s. This is the reservation example-stream/05 declared and "+
		"example-stream/17 filled, now enforced at the dispatch boundary instead of merely printed — "+
		"dispatch the waiting repair, or free a slot, then re-run.", why)
}

// heldClaim is the claim a row of the claim tool's list says is held, "" for any other line.
func heldClaim(row string) string {
	m := heldRow.FindStringSubmatch(row)
	if m == nil {
		return ""
	}
	id, _, _ := strings.Cut(strings.TrimSpace(m[1]), " ")
	id, _, _ = strings.Cut(id, "\t")
	return id
}

var heldRow = regexp.MustCompile(`(?s)(?:^|[^-\w])HELD (.*)$`)

// owedRepairs counts the repairs a worker could take now, names the first, and says whether this item is one of them.
func owedRepairs(o *options, now time.Time) (n int, first string, mine bool, err error) {
	roots := []kit.Root{{Path: o.root}}
	if strings.TrimSpace(os.Getenv(kit.EnvRoots)) != "" {
		set, err := kit.Roots()
		if err != nil {
			return 0, "", false, err
		}
		if len(set) > 0 {
			roots = set
		}
	}
	all, err := repair.Load(roots)
	for _, r := range all {
		if !r.Assignable(now) {
			continue
		}
		id, brief := strings.TrimSpace(r.ID), strings.TrimSpace(r.Brief)
		if n++; n == 1 {
			first = "repair " + cmp.Or(brief, "obligation "+id)
		}
		item := strings.TrimSpace(o.item)
		mine = mine || item != "" && (item == id || item == brief)
	}
	return n, first, mine, err
}
