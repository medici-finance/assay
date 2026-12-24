package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/claim"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// pass is one drain of the queue.
type pass struct {
	o      *options
	report *report
	all    []admission // in the order of the report
	pulls  pulls
	parked []admission // handed to a model
	exits  []IntakeExitRecord
	leaked []string // dispatched, but neither parked nor recorded
	warned []string
}

func claims() (claim.Dir, error) {
	state, err := kit.StateDir()
	return claim.Dir{Path: filepath.Join(state, "claims"), Stale: claim.StaleAfter}, err
}

func drain(args []string) error {
	o, scope, err := parse("run", args)
	if err != nil {
		return err
	}
	base, err := o.heading(scope, "scanloop run — intake-desk drain")
	if err != nil {
		return err
	}
	fmt.Printf("monitor: %s (%s)\n", base, base.dir)
	var id identity
	poll := func() (*report, error) {
		if strings.TrimSpace(o.inbound) == "" {
			return nil, kit.Refused("scanloop run --offline: --inbound is required. " +
				"An offline run with no captured poll is BLIND, and blind is not idle.")
		}
		return o.captured("run")
	}
	if !o.offline {
		p, err := findPoller(o.root, o.monitor)
		if err != nil {
			return err
		}
		fmt.Printf("poller: %s (wrapped, never copied)\n", p)
		if real := o.stateDir; o.dry {
			if o.stateDir, err = copyState(real); err != nil {
				return err
			}
			defer func() {
				if err := os.RemoveAll(o.stateDir); err != nil {
					fmt.Printf("dry-run: WARNING — the throwaway state copy %s could not be removed: %v\n", o.stateDir, err)
				}
			}()
			fmt.Printf("dry-run: the poller runs against a THROWAWAY COPY of the state dir (%s), "+
				"removed after the pass — the real baselines in %s are not advanced\n", o.stateDir, real)
		}
		poll = func() (*report, error) {
			return pollOwed(o.stateDir, scope, func() (*report, error) {
				id = findIdentity(scope, os.Stdout)
				return p.poll(o.stateDir, scope, id.files)
			})
		}
	}
	if o.worktrees == "" {
		if o.worktrees, err = worktreeBase(o.root); err != nil {
			return err
		}
	}
	if !filepath.IsAbs(o.worktrees) {
		return kit.Refused("scanloop run: --worktree-base must be an ABSOLUTE path (" + o.worktrees + ")")
	}
	if err := o.findTarget(); err != nil {
		return err
	}
	fmt.Printf("scan target: %s (the repo the placeholder delta lands in)\n", o.target)
	p := &pass{o: o, pulls: o.pulls()}
	dir, err := claims()
	if err != nil {
		return kit.Unverifiable("scanloop run: cannot resolve the desk state dir (HOME missing?)", err)
	}
	err = p.drain(dir, scope, poll)
	if audit := (*auditError)(nil); errors.As(err, &audit) {
		fmt.Printf("\nAUDIT READ: FAILED — the accountable intake dispositions could not be read, so which events "+
			"are still owed is unknown this pass. The inbound poll did not run: this is an audit-read failure, not a blind poll. %v\n", audit.cause)
	}
	p.print()
	if err != nil {
		return err
	}
	var blind []string
	for _, a := range p.all {
		if a.state == unchecked {
			blind = append(blind, a.id())
		}
	}
	slices.Sort(blind)
	switch {
	case len(p.leaked) > 0:
		return kit.Unverifiable(fmt.Sprintf("scanloop run: %d dispatched item(s) landed with no tracked exit — the front door leaked: %s",
			len(p.leaked), strings.Join(p.leaked, ", ")), nil)
	case len(blind) > 0:
		return kit.Unverifiable(fmt.Sprintf("scanloop run: the trust gate could not be evaluated for %d inbound item(s) — they were neither "+
			"admitted nor quarantined, so this pass did not see the whole surface: %s", len(blind), strings.Join(blind, ", ")), nil)
	case p.report != nil && p.report.blind():
		return kit.Unverifiable("scanloop run: the inbound surface was not fully readable this pass "+
			"(degraded repos or a suppressed burst) — blind is not idle", nil)
	}
	if base, err = readBaselines(o.stateDir, scope); err != nil {
		return err
	}
	if len(base.seeded) == 0 {
		return kit.Unverifiable("scanloop run: the inbound monitor is still NOT ARMED after this pass — no "+
			"rostered repo has a baseline, so nothing is being watched: COULD-NOT-CHECK, never a clean empty drain", nil)
	}
	if len(id.refused) > 0 {
		return kit.Unverifiable(fmt.Sprintf("scanloop run: the poller-identity probe was REFUSED a credential for %d owner(s): %s"+
			" — this pass cannot say which identity those repos were read as: COULD-NOT-CHECK", len(id.refused), strings.Join(id.refused, "; ")), nil)
	}
	return nil
}

// drain dispatches the scan first and then the events that a model must route. It goes on after a failure, and returns
// the first one.
func (p *pass) drain(dir claim.Dir, scope []string, poll func() (*report, error)) error {
	err := kit.Guard()
	if err != nil {
		return err
	}
	if p.report, err = poll(); err != nil {
		return err
	}
	all, err := p.report.admit(p.o, scope, !p.o.offline)
	if err != nil {
		p.report = nil
		return err
	}
	p.all = all
	type item struct {
		id string
		do func() error
	}
	var items []item
	var batch []admission
	for _, a := range all {
		if a.state != admitted {
			continue
		}
		if a.lane == scanning {
			batch = append(batch, a)
			continue
		}
		items = append(items, item{a.id(), func() error { return p.route(a) }})
	}
	if len(batch) > 0 {
		scan := item{"scan:" + p.o.target, func() error { return p.scan(batch) }}
		items = slices.Insert(items, 0, scan)
	}
	var first error
	keep := func(err error) {
		if first == nil {
			first = err
		}
	}
	for _, it := range items {
		if err := kit.Guard(); err != nil {
			fmt.Printf("stop: %s — %d item(s) not dispatched this pass\n", err, len(items))
			if kit.IsDisabled(err) {
				break
			}
			return err
		}
		if workref.Negotiated(it.id) {
			keep(kit.Unverifiable("loopengine: negotiated work requires selected durable subject admission", nil))
			continue
		}
		fmt.Printf("claim: BOUND %s — evidence consulted is the claims dir ONLY (no WorkEvidence probe configured); "+
			"open/merged PRs and the board row were NOT checked\n", it.id)
		got, err := dir.Acquire(claim.Claim{Kind: "dispatch", Item: it.id})
		if err != nil {
			keep(err)
			continue
		}
		if !got.Acquired {
			fmt.Printf("dedup: %s — a live claim is held elsewhere; not dispatched\n", it.id)
			continue
		}
		fmt.Printf("claimed: %s\n", it.id)
		if err := it.do(); err != nil {
			keep(err)
		}
		_ = dir.Release(it.id)
	}
	return first
}

func printSteps(id, tier, lane string, steps []string) {
	fmt.Printf("\n=== DISPATCH %s (tier=%s lane=%s) ===\n", id, tier, lane)
	each("  %s\n", steps)
	fmt.Println("=== END DISPATCH ===")
}

func (p *pass) route(a admission) error {
	printSteps(a.id(), "session", routing, []string{
		"# JUDGMENT — not computed here. Route " + a.id() + " to exactly one tracked exit: " + exitList,
		"# The ownership test (was this monitor-fired or human-directed?) and the exit choice are " +
			"the model tier's call; this loop supplies the queue, the trust verdict and the ledger.",
	})
	p.parked = append(p.parked, a)
	return nil
}

// scan writes the placeholders of the batch, and records that exit for each issue that got one.
func (p *pass) scan(batch []admission) (err error) {
	at := "scan:" + p.o.target
	step := "dispatch"
	defer func() {
		if err != nil {
			fmt.Printf("%s-error: %s: %v\n", step, at, err)
		}
	}()
	var members []string
	for _, a := range batch {
		members = append(members, a.id())
	}
	s := p.o.newScan(slices.Sorted(slices.Values(members)))
	if s.pr, err = p.pulls.latest(); err != nil {
		return err
	}
	if s.pr != nil && s.pr.branch != "" {
		if into, _, _ := p.o.decide(s.pr); into {
			s.branch = s.pr.branch
		}
	}
	if s.carried, err = p.o.carried(p.pulls, s.branch); err != nil {
		return err
	}
	err = s.execute()
	printSteps(at, "local", scanning, s.steps)
	for _, w := range s.warnings {
		p.warned = append(p.warned, at+": "+w)
	}
	p.leaked = members
	if err != nil {
		return err
	}
	step = "land"
	return p.land(batch, s)
}

func (p *pass) land(batch []admission, s *scan) error {
	parked := func(a admission) bool { return slices.Contains(s.unwritten, a.id()) }
	for _, a := range batch {
		if parked(a) {
			p.parked = append(p.parked, a)
		}
	}
	var failed []error
	refused := true
	for _, a := range batch {
		if parked(a) {
			continue
		}
		r := IntakeExitRecord{Schema: exitSchema, Source: "issue", Item: a.id(), Repo: a.repo, Exit: placeholder, DecidedBy: "mechanical",
			TriagerRole: loopName, TriagerTier: "none", Triaged: p.o.now.Format(time.RFC3339), Kind: a.kind, Trust: a.state,
			SessionTag: ownSessionTag(), Artifact: s.artifact}
		if own := s.artifacts[a.id()]; own != "" {
			r.Artifact = own
		}
		p.exits = append(p.exits, r)
		if p.o.dry {
			fmt.Printf("[dry-run] exit-ledger: %s -> %s (%s)\n", r.Item, r.Exit, scanning)
			continue
		}
		if err := r.audit(scanning); err != nil {
			return err
		}
		if repo, ok := strings.CutSuffix(r.Artifact, newDraft); ok && repoSlug.MatchString(repo) {
			r.Artifact = "scan-pr:" + repo
		}
		if !a.at.IsZero() && !a.at.After(p.o.now) {
			r.Opened = a.at.Format(time.RFC3339)
		}
		if _, err := r.save(func() error { return nil }); err != nil {
			failed = append(failed, err)
			refused = refused && kit.IsRefused(err)
		}
	}
	if failed == nil {
		return nil
	}
	var why []string
	for _, err := range failed {
		why = append(why, err.Error())
	}
	msg := fmt.Sprintf("every exit in this batch was landed and audited, but %d intake-exit record(s) were not written "+
		"to %s: %s", len(failed), exitFile, strings.Join(why, "; "))
	if refused {
		return kit.RefusedWithCause(msg, errors.Join(failed...))
	}
	return kit.Unverifiable(msg, errors.Join(failed...))
}

func (p *pass) print() {
	fmt.Printf("\nTRUST GATE: %s\n", count(p.all))
	for _, a := range p.all {
		if a.state != admitted {
			fmt.Printf("  %-28s %-16s %s\n", a.id(), a.state, a.why)
		}
	}
	fmt.Print("\nEXIT LEDGER (one tracked exit per item):\n")
	if len(p.exits) == 0 {
		fmt.Println("  (nothing landed this pass)")
	}
	settled := map[string]bool{}
	for _, r := range p.exits {
		fmt.Printf("  %-28s %-18s %-16s %s\n", r.Item, r.Exit, scanning, r.Artifact)
		settled[r.Item] = true
	}
	fmt.Printf("  totals: %d placeholder · 0 bug · 0 finding · 0 needs-decision · 0 rejected-watching\n", len(p.exits))
	slices.SortFunc(p.parked, func(a, b admission) int { return strings.Compare(a.id(), b.id()) })
	if len(p.parked) > 0 {
		fmt.Printf("\nEMITTED — awaiting a routing decision from the model tier (%d):\n", len(p.parked))
	}
	for _, a := range p.parked {
		settled[a.id()] = true
		fmt.Printf("  %-28s route to exactly one of: %s\n", a.id(), exitList)
		if a.event.state != "" {
			fmt.Printf("    intake: %s route=%s successor=%s (observation; admission remains independent)\n", a.event.state, a.route, a.successor)
		}
		hint := "scanloop land --item " + a.id()
		if !a.at.IsZero() {
			hint += " --opened " + a.at.UTC().Format(time.RFC3339)
		}
		fmt.Printf("    record it: %s --kind %s --exit <exit> --artifact <ref> --tier any|strong\n", hint, a.kind)
		fmt.Println("      a bug or placeholder exit also needs --handoff <intake-handoff-v1 JSON> --handoff-reader <version> (else refused, exit 5)")
	}
	if len(p.parked) > 0 {
		fmt.Println("  these are NOT recorded as exited — the item leaves the front door when its exit is recorded, not when it is emitted.")
	}
	p.leaked = slices.DeleteFunc(p.leaked, func(id string) bool { return settled[id] })
	slices.Sort(p.leaked)
	if len(p.leaked) == 0 {
		fmt.Println("  leak check: CLEAN — every dispatched item left by a tracked exit")
	} else {
		fmt.Printf("  leak check: %d item(s) with NO exit — %s\n", len(p.leaked), strings.Join(p.leaked, ", "))
	}
	each("  WARNING: %s\n", p.warned)
	if r := p.report; r != nil {
		each("  DEGRADED: %s\n", r.degraded)
		each("  BURST (items suppressed, not enumerable this pass): %s\n", r.bursts)
		each("  DEFERRED (retained, oldest first; presented once an earlier retained event is discharged or retired): %s\n", r.deferred)
		each("  RETIRED (terminal disposition recorded; a newer event is read again): %s\n", r.retired)
	}
}
