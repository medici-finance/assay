package main

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/claim"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// plan shows the queue that a captured poll makes. It asks no forge, so it cannot say of any issue that it is admitted.
func plan(args []string) error {
	o, scope, err := parse("plan", args)
	if err != nil {
		return err
	}
	base, err := o.heading(scope, "scanloop plan — intake-desk drain consumer")
	if err != nil {
		return err
	}
	fmt.Printf("\nMONITOR: state dir %s — %s\n", base.dir, base)
	if len(base.unseeded) > 0 {
		fmt.Printf("  UNSEEDED (blind until the next arm): %s\n", strings.Join(base.unseeded, ", "))
	}
	if len(base.foreign) > 0 {
		fmt.Printf("  baselines outside the current scan scope: %s\n", strings.Join(base.foreign, ", "))
	}
	if p, err := findPoller(o.root, o.monitor); err != nil {
		fmt.Printf("  poller: NOT FOUND — %s\n", err)
	} else {
		fmt.Printf("  poller: %s (wrapped, never copied)\n", p)
	}
	r, from := &report{}, "no captured poll — pass --inbound"
	if name := strings.TrimSpace(o.inbound); name != "" {
		if r, err = o.captured("plan"); err != nil {
			return err
		}
		if from = o.inbound; name == "-" {
			from = "stdin"
		}
	}
	fmt.Printf("\nINBOUND (from %s): %d event(s)\n", from, len(r.events))
	each("  DEGRADED: %s\n", r.degraded)
	each("  BURST (items suppressed, not enumerable this pass): %s\n", r.bursts)
	each("  UNPARSED monitor line (surfaced, never discarded): %s\n", r.unparsed)
	if err := o.findTarget(); err != nil {
		return err
	}
	all, err := r.admit(o, scope, false)
	if err != nil {
		return err
	}
	fmt.Printf("\nTRUST GATE (applied BEFORE queueing): %s\n", count(all))
	fmt.Printf("  blessing authority: %s · trusted logins configured: %d\n", blesser(), len(kit.TrustedLogins()))
	unclaimed := o.printQueue(all)
	_, decision, why := o.decide(o.named())
	fmt.Printf("\nCOALESCE (window %s): %s — %s\n", o.window, decision, why)
	fmt.Println("  the scan PR's title and body are REGENERATED on every push, never carried over.")
	fmt.Printf("\nEXITS — every queued item leaves by exactly one of: %s\n", exitList)
	fmt.Println("  the routing decision itself is the model tier's; this loop supplies the queue, the trust verdict and the ledger.")
	fmt.Println(unread)
	switch {
	case unclaimed != nil:
		return kit.Unverifiable("scanloop plan: claims snapshot incomplete — unknown is never free", unclaimed)
	case r.blind():
		return kit.Unverifiable("scanloop plan: the inbound surface was not fully readable this pass "+
			"(degraded repos or a suppressed burst) — blind is not idle", nil)
	case len(base.seeded) == 0:
		return kit.Unverifiable("scanloop plan: the inbound monitor has no baseline for any rostered repo — "+
			"nothing is being watched, which is COULD-NOT-CHECK rather than a quiet queue. Run `scanloop run` to arm it.", nil)
	}
	return nil
}

var exitList = strings.Join(exits, " · ")

func each(format string, items []string) {
	for _, s := range items {
		fmt.Printf(format, s)
	}
}

// printQueue also returns why the claims could not be read.
func (o *options) printQueue(all []admission) (unclaimed error) {
	held := map[string]string{}
	dir, unclaimed := claims()
	if unclaimed == nil {
		var list []claim.Claim
		list, unclaimed = dir.List()
		for _, c := range list {
			held[c.Item] = "HELD by " + cmp.Or(c.Owner, "unknown")
		}
	}
	const row = "  %-28s %-8s %-16s %-10s %s\n"
	fmt.Printf("\nQUEUE — "+row[2:], "ITEM", "AGE", "LANE", "TIER", "CLAIM")
	if len(all) == 0 {
		fmt.Println("  (no events in hand — that is NOT the same as an empty inbound surface)")
	}
	batched := 0
	for _, a := range all {
		key, tier := a.id(), "session"
		if a.lane == scanning {
			key, tier = "scan:"+o.target, "local"
			batched++
		}
		state := cmp.Or(held[key], "free")
		if unclaimed != nil {
			state = "unknown (claims snapshot incomplete — never read as free)"
		}
		fmt.Printf(row, a.id(), age(a.at, o.now), a.lane, tier, state)
		fmt.Printf("      surface=issue kind=%s trust=%s — %s\n", a.kind, a.state, a.why)
	}
	if batched > 0 {
		fmt.Printf("\n  BATCHED: %d mechanical item(s) share ONE whole-scope scan dispatch (claim scan:%s).\n"+
			"  The scan derives the delta for every issue in the scan scope at once, so dispatching it per item\n"+
			"  would run it N times against one branch and one PR. Each inbound item still gets its OWN exit.\n", batched, o.target)
	}
	return unclaimed
}

func age(at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case at.IsZero() || d <= 0:
		return "-"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
