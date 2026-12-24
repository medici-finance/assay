package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/width"
)

func knownLoops() string { return strings.Join(kit.KnownLoopNames(), ", ") }

func setWidth(role string, n int, by string) error {
	if _, known := kit.CanonicalLoopName(role); !known {
		return kit.Refusedf("refused: --role %q is not a loop this roster recognises, so there is no pool to widen. "+
			"Known loop names: %s", role, knownLoops())
	}
	if n < 1 {
		return width.Pool{}.Check(n)
	}
	pool, err := width.For(role)
	if err != nil {
		return err
	}
	if err := pool.Check(n); err != nil {
		return err
	}
	now := time.Now()
	set, err := width.Load(pool.Loop, now)
	if err != nil {
		return err
	}
	e := width.Entry{Loop: pool.Loop, Width: n, SetBy: by, Updated: now.UTC().Format(time.RFC3339)}
	if set != nil && len(set.Reserve) > 0 {
		e.Reserve = set.Reserve
		if err := pool.CheckReserve(e.Reserve, n); err != nil {
			return kit.Refusedf("refused: narrowing %s to %d would leave its already-set reservation (%s) swallowing "+
				"the new width. %s", pool.Loop, n, e.Reserve, err)
		}
	}
	if err := width.Save(e); err != nil {
		return err
	}
	fmt.Printf("deskroster: %s set %s pool width to %d (in force for %s; %[2]s reads it each tick)\n", by, pool.Loop, n, width.TTL)
	return nil
}

func parseReserve(raw string) (width.Reserve, error) {
	out := width.Reserve{}
	for pair := range strings.SplitSeq(raw, ",") {
		if pair = strings.TrimSpace(pair); pair == "" {
			continue
		}
		class, count, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, kit.Refusedf("refused: --reserve %q is not class=N (comma-separated pairs, e.g. resume=2,rework=1)", pair)
		}
		class, count = strings.TrimSpace(class), strings.TrimSpace(count)
		n, err := strconv.Atoi(count)
		if err != nil {
			return nil, kit.Refusedf("refused: --reserve %s=%q is not an integer", class, count)
		}
		out[class] = n
	}
	return out, nil
}

func setReserve(pool width.Pool, raw, sessionFlag string) error {
	reserve, err := parseReserve(raw)
	if err != nil {
		return err
	}
	by, err := session(sessionFlag)
	if err != nil {
		return err
	}
	now := time.Now()
	n, _, err := pool.Current(now)
	if err != nil {
		return err
	}
	if err := pool.CheckReserve(reserve, n); err != nil {
		return err
	}
	err = width.Save(width.Entry{Loop: pool.Loop, Width: n, Reserve: reserve, SetBy: by, Updated: now.UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	fmt.Printf("deskroster: %s set %s reservation to %s (width %d; in force for %s)\n", by, pool.Loop, reserve, n, width.TTL)
	return nil
}

func showWidth(args []string) error {
	fs := flagSet("width", os.Stderr)
	role := fs.String("role", "", "Loop whose pool width to read (e.g. worker-desk, review-desk)")
	verbose := fs.Bool("verbose", false, "Also print where the width came from and the ceiling that bounds it")
	reserve := fs.String("reserve", "", "SET this loop's per-class concurrency reservation, e.g. resume=2,rework=1 "+
		"— a floor of slots held for resume/rework items so fresh dispatch cannot crowd them out even under a "+
		"full pool; never idles a slot when no reserved-class item is waiting; refused when the sum would "+
		"consume the whole width")
	sess := fs.String("session", "", "Session name for --reserve's attribution; wins over $DESK_SESSION and $CLAUDE_SESSION_ID")
	if asksHelp(args) {
		fs.SetOutput(os.Stdout)
		fs.Usage()
		return nil
	}
	if err := fs.Parse(args); err != nil {
		return kit.Refused("width: " + err.Error())
	}
	if strings.TrimSpace(*role) == "" {
		return kit.Refused("width requires --role: a pool width is a property of ONE loop, and " +
			"guessing which one is how a loop reads someone else's number. Loops with a declared width: " + strings.Join(width.Loops(), ", "))
	}
	if _, known := kit.CanonicalLoopName(*role); !known {
		return kit.Refusedf("refused: %q is not a loop this roster recognises. Known loop names: %s", *role, knownLoops())
	}
	pool, noPool := width.For(*role)
	if strings.TrimSpace(*reserve) != "" {
		if noPool != nil {
			// The reservation and the session are judged before the loop is.
			if _, err := parseReserve(*reserve); err != nil {
				return err
			}
			if _, err := session(*sess); err != nil {
				return err
			}
			return noPool
		}
		return setReserve(pool, *reserve, *sess)
	}
	if noPool != nil {
		return noPool
	}
	now := time.Now()
	n, source, err := pool.Current(now)
	if err != nil {
		return err
	}
	e, err := width.Load(pool.Loop, now)
	if err != nil {
		return err
	}
	inForce, _, err := pool.CurrentReserve(now)
	if err != nil {
		return err
	}
	from, until := "default", "n/a"
	if e != nil {
		from = "set"
		if e.SetBy != "" {
			from = "set-by:" + e.SetBy
		}
		set, _ := time.Parse(time.RFC3339, e.Updated)
		until = set.Add(width.TTL).UTC().Format(time.RFC3339)
	}
	fmt.Printf("width=%d reserve=%s (source=%s, expires=%s)\n", n, inForce, from, until)
	if *verbose {
		limit, why, err := pool.Max()
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "loop=%s width=%d source=%q default=%d max=%d bound-by=%q ttl=%s\n",
			pool.Loop, n, source, pool.Default(), limit, why, width.TTL)
	}
	return nil
}

// capacity prints how much more work a loop could land. It changes nothing.
func capacity(args []string) error {
	fs := flagSet("capacity", io.Discard)
	role := fs.String("role", "", "Loop whose landing capacity to read (e.g. worker-desk, verify-desk)")
	repoList := fs.String("repo", "", "Comma-separated OWNER/NAME repos to read; each repo's meters are read separately")
	inFlight := fs.Int("in-flight", -1, "Items already dispatched whose landing writes are not yet charged "+
		"(default: assume every slot of the resolved width holds one)")
	depth := fs.Int("depth", -1, "Actionable model-dispatch items waiting (bounds the advice; omit for no advice)")
	held := fs.Int("held", 0, "Items held on a human decision or human-only action; reported, never counted as lanes")
	continuation := fs.Int("continuation", 0, "Continuation items (resume/rework) waiting; they use the reserved slots, not new dispatch lanes")
	if asksHelp(args) {
		fs.SetOutput(os.Stdout)
		fs.Usage()
		return nil
	}
	if err := fs.Parse(args); err != nil {
		return kit.Refused("capacity: " + err.Error())
	}
	loop, known := kit.CanonicalLoopName(*role)
	targets := strings.FieldsFunc(*repoList, func(r rune) bool { return r == ',' })
	kept := targets[:0]
	for _, r := range targets {
		if r = strings.TrimSpace(r); r != "" {
			kept = append(kept, r)
		}
	}
	switch {
	case strings.TrimSpace(*role) == "" || !known:
		return kit.Refusedf("refused: capacity requires --role naming a known loop (%s)", strings.Join(width.Loops(), ", "))
	case len(kept) == 0:
		return kit.Refused("refused: capacity requires --repo; the meters are per repo")
	case *held < 0 || *continuation < 0:
		return kit.Refused("refused: --held and --continuation are counts and cannot be negative")
	case *inFlight < -1:
		return kit.Refused("refused: --in-flight is a count; omit it (or pass -1) to assume the resolved width")
	}
	now := time.Now().UTC()
	pool, err := width.For(loop)
	if err != nil {
		return err
	}
	n, _, err := pool.Current(now)
	if err != nil {
		return err
	}
	limit, why, err := pool.Max()
	if err != nil {
		return err
	}
	reserve, _, err := pool.CurrentReserve(now)
	if err != nil {
		return err
	}
	reserved := reserve.Total()
	fmt.Printf("capacity %s as of %s\n", loop, now.Format(time.RFC3339))
	fmt.Printf("scope: %s\n", kit.LedgerScope)
	fmt.Printf("lanes: width %d (max %d, bound by %s); %d model-dispatch + %d reserved for continuation (%s)\n",
		n, limit, why, n-reserved, reserved, reserve)
	var binding *width.Capacity
	var blind []string
	for _, repo := range kept {
		c, err := pool.Capacity(repo, *inFlight, now)
		if err != nil {
			blind = append(blind, repo)
			fmt.Printf("repo %s: COULD-NOT-CHECK — %s\n", repo, err)
			continue
		}
		printCapacity(c, max(*depth, 0))
		if binding == nil || !binding.Blocked && (c.Blocked || c.Items < binding.Items) {
			binding = c
		}
	}
	fmt.Printf("provider/cross-host capacity: %s\n", width.ProviderUnknown)
	if *held > 0 || *continuation > 0 {
		fmt.Printf("not dispatch lanes: %d held on a human decision/action, %d continuation (uses the %d reserved slot(s)); "+
			"reported only — their landing writes are reserved only through --in-flight\n", *held, *continuation, reserved)
	}
	if len(blind) > 0 {
		names := strings.Join(blind, ", ")
		fmt.Printf("advice: COULD-NOT-CHECK landing capacity on %s — NOT advising a width change. "+
			"An unread meter is not spare capacity.\n", names)
		return kit.Unverifiable("capacity: landing meters unreadable for "+names, nil)
	}
	if *depth < 0 {
		return nil
	}
	target, bound := width.WidenBound(n, limit, *depth, binding)
	if target > n {
		fmt.Printf("advice: may widen to %d (bound by %s): deskroster set --role %s --width %[1]d\n", target, bound, loop)
	} else {
		fmt.Printf("advice: no widening — bound by %s. Limits are unchanged; widening never buys budget.\n", bound)
	}
	return nil
}

func printCapacity(c *width.Capacity, proposed int) {
	m := c.Meters
	fmt.Printf("repo %s: gate %s (tool %s), read by %s\n", c.Repo, c.Gate, m.Tool, m.Read)
	for _, r := range m.Meters {
		use := fmt.Sprintf("%d/%d used, %d remaining", r.Used, r.Limit, r.Remaining)
		if r.Breaker {
			use = fmt.Sprintf("run %d/%d", r.Used, r.Limit)
		}
		until := ""
		if !r.FreeAt.IsZero() {
			until = " until " + r.FreeAt.UTC().Format(time.RFC3339)
		}
		fmt.Printf("  meter %-9s %s: %s %s%s\n", r.Tier, r.Target, use, r.State, until)
	}
	for _, u := range m.Unread {
		fmt.Printf("  meter %s: not read (per target; this read names no target)\n", u)
	}
	remaining, items := fmt.Sprintf("%d (gate admits one more: yes)", m.Remaining), strconv.Itoa(c.Items)
	if c.Blocked {
		remaining = fmt.Sprintf("BLOCKED until %s — no landing capacity on this repo", m.FreeAt.UTC().Format(time.RFC3339))
		items = "none (blocked)"
	}
	fmt.Printf("  remaining writes: %s\n", remaining)
	fmt.Printf("  in-flight reservations: %d item(s) x %d = %d write(s) (%s)\n", c.InFlight, c.PerItem, c.InFlight*c.PerItem, c.InFlightSource)
	fmt.Printf("  further items that fit: %s\n", items)
	if proposed > 0 {
		fits := "fits"
		if c.Blocked || proposed > c.Items {
			fits = "does NOT fit"
		}
		fmt.Printf("  proposed: %d item(s) x %d = %d write(s) — %s\n", proposed, c.PerItem, proposed*c.PerItem, fits)
	}
}
