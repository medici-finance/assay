// fanoutloop plans the queue of the worker desk: which briefs, repairs and issues to hand to workers, and with what words.
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/loop"
	"github.com/medici-finance/assay/rebuild/internal/width"
)

func main() {
	kit.Main(kit.Command{Name: "fanoutloop", Usage: usage, Report: kit.PrintError, Run: func(args []string) error {
		if args[0] != "plan" {
			fmt.Fprintf(os.Stderr, "fanoutloop: unknown subcommand %q\n\n%s\n", args[0], usage)
			return kit.Exit(kit.ExitRefused)
		}
		return plan(args[1:])
	}})
}

func plan(args []string) error {
	if slices.ContainsFunc(args, func(a string) bool { return a == "-h" || a == "--help" || a == "help" }) {
		fmt.Println(usage)
		return nil
	}
	q := &queue{}
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.StringVar(&q.root, "root", ".", "repo root to scan for the Next-up queue")
	fs.StringVar(&q.sha, "sha", "", "merged-main target SHA workers branch from")
	repo := fs.String("repo", "", "owner/name to reconcile fresh rows against open+merged PRs (#1339); "+
		"defaults to the repo the configured roots map --root to, else the checkout's origin remote")
	fs.Func("decision-hold", "a decision hold carried from an earlier tick, as <item>=<owner/name>#<N> "+
		"(repeatable); <item> is the DISPATCH ID, its claim key, or the repo-qualified claim key; its decision issue is "+
		"re-read this run: closed with human-decided lifts it, anything else keeps it", q.carryHold)
	if err := fs.Parse(args); err != nil {
		return kit.Refused("bad flags: " + err.Error())
	}
	items, err := q.read(*repo)
	if err != nil {
		return kit.Unverifiable("cannot read the Next-up queue", err)
	}
	return q.print(items)
}

func (q *queue) print(items []item) error {
	fmt.Printf("worker-desk plan: %d item(s) to dispatch (addressed to:worker items first, board rows then inbox issues, "+
		"then orphan resumes, then Next-up in board order)\n%s\n", len(items), classes(items))
	if q.held != nil {
		fmt.Printf("FRESH LANE HELD: could not read the deliverable repo's open+merged PRs (%v) — "+
			"the fresh and rework lanes are HELD this run; could-not-check is not no-PR-exists, so a "+
			"phantom row is never offered on an unread forge\n", q.held)
	}
	if len(q.unchecked) > 0 {
		fmt.Printf("COULD-NOT-CHECK: %d row(s) NOT dispatched — representing PR unknown (listed below)\n", len(q.unchecked))
	}
	for _, line := range q.issueHolds {
		fmt.Println("ISSUE-PR HOLD " + line)
	}
	for _, h := range q.holds {
		fmt.Println(h)
	}
	if q.inboxHeld != "" {
		fmt.Println("INBOX LANE HELD: " + q.inboxHeld)
	}
	scoped := make([]loop.Scoped, len(items))
	for i, it := range items {
		scoped[i] = it.scopes
		scoped[i].ID = it.id
		raw := it.prompt(func(s string) string { return s })
		for _, shared := range []string{"/tracker/.claude/worktrees", "worktrees/thedesk", "worktrees/tracker-fanout"} {
			if strings.Contains(raw, shared) {
				return kit.Refusedf("dispatch prompt names a shared-checkout path %q (isolation violation) — refusing", shared)
			}
		}
		if it.owed != nil {
			raw = it.prompt(loop.PlanField)
		}
		fmt.Printf("\n=== DISPATCH %s (tier=%s) ===\n%s\n", loop.PlanField(it.id), it.tier(), raw)
	}
	for _, l := range []struct {
		title string
		rows  []string
	}{
		{"LANDED-UNRECONCILED: %d row(s) — merged, board cell not yet reconciled; NOT dispatched (#1339)", q.landed},
		{"COULD-NOT-CHECK: %d row(s) — representing PR unknown; NOT dispatched (#5853)", q.unchecked},
		{"INBOX NOT OFFERED: %d issue(s) addressed to this desk — held or quarantined; NOT dispatched", q.inboxHolds},
		{"AWAITING REWORK, owner worker: %d row(s) — verification failed with a cited blocker; NOT dispatched as IMPLEMENT (#5853)", q.rework},
		{"WITHHELD BY STATUS: %d row(s) — status is not todo/in-progress; NOT dispatched as IMPLEMENT (#5853)", q.withheld},
	} {
		if len(l.rows) > 0 {
			fmt.Printf("\n=== "+l.title+" ===\n", len(l.rows))
			fmt.Println("  " + strings.Join(l.rows, "\n  "))
		}
	}
	for _, line := range loop.OverlapWarnings(scoped, loop.InFlight(q.root)) {
		fmt.Println(line)
	}
	return nil
}

// classes counts the items by class, and says how many slots the reservation leaves for fresh ones.
func classes(items []item) string {
	n := map[string]int{}
	for _, it := range items {
		n[it.class()]++
	}
	line := fmt.Sprintf("classes: resume=%d rework=%d fresh=%d ", n["resume"], n["rework"], n["fresh"])
	pool, err := width.For("worker-desk")
	var size, floor int
	var reserve width.Reserve
	if err == nil {
		size, _, err = pool.Current(time.Now())
	}
	if err == nil {
		reserve, _, err = pool.CurrentReserve(time.Now())
	}
	if err != nil {
		return line + fmt.Sprintf("(could-not-check reservation: %v)", err)
	}
	for _, class := range []string{"resume", "rework"} {
		if n[class] > 0 {
			floor += reserve[class]
		}
	}
	if floor > 0 {
		return line + fmt.Sprintf("(fresh capped at %d by reservation)", size-floor)
	}
	return line + "(no reservation applied: no reserved-class item waiting)"
}

// landedStep says how the board cell of a landed brief gets its new status.
func (q *queue) landedStep(r row) string {
	var keys []string
	if fields, ok := q.soleBrief(r); ok {
		v := fields.Values
		human := strings.EqualFold(strings.TrimSpace(v["gate"]), "human")
		missing := func(key string) bool { return strings.TrimSpace(v[key]) == "" }
		day := leadingDate.FindStringSubmatch(v["authored"])
		if (human || fields.Risk != briefdoc.Risk{}) && day != nil && day[1] > briefdoc.DesignGateCutover && missing("design") {
			keys = append(keys, "`design:`")
		}
		for _, key := range []string{"decision-issue", "ruling"} {
			if human && missing(key) {
				keys = append(keys, "`"+key+":`")
			}
		}
	}
	if keys == nil {
		return "run `statusgen reconcile --backfill --apply` to flip the board cell"
	}
	return "reconcile is held by statusgen's lint until the brief records " + strings.Join(keys, " and ") +
		" — human work; `statusgen reconcile` will not flip it before then"
}
