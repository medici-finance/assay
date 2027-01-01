package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// run.go — the drain.
//
// One pass: arm the monitor if it is not armed (arming and draining are the same act — the first
// cycle seeds silently and every later one reports the delta), apply the trust gate at the queueing
// boundary, claim, execute the lanes through the seam, and record one tracked exit per item. Stop
// flags are honoured at the pass boundary AND at every item boundary, with the precedence
// DISABLED > STOP > STOP.<loop>, so a human halting this drain never waits for a pass to finish.
//
// WHY A PASS AND NOT A STANDING CONDUCTOR. The engine's own Run() is a standing loop: it never
// exits on an empty queue, it idle-polls, and a stop flag is its only way out. That is right for a
// drain whose cadence it owns — and wrong here, because this drain's cadence is the inbound
// poller's. A Go idle-poll beside it would be a second clock for one surface, and two clocks
// disagree. So the pass drives the SAME six hooks in the engine's documented order and through the
// engine's own claim gate: dedupe-at-start still holds, because it is Claim() that extends the
// guarantee, not the shape of the loop around it.
//
// The in-flight cap is ONE, and it is a constant rather than a knob: the scan-carrier lane writes to
// a single scan branch and a single PR, so two concurrent lanes would race on the same head. The
// judgment lane inherits the cap because interleaving an emitted routing question with a carrier
// push would move the head under whoever is answering it.

func cmdRun(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o planOptions
	o.bind(fs, true)
	if err := fs.Parse(args); err != nil {
		return deskkit.Refused("scanloop run: bad flags: " + err.Error())
	}
	now, err := o.now()
	if err != nil {
		return err
	}
	if err := o.validateScanPRState(); err != nil {
		return err
	}
	if err := deskkit.ScanScopeError(); err != nil {
		return err
	}
	scope := deskkit.ScanRepos()

	fmt.Fprintf(stdout, "scanloop run — intake-desk drain\n")
	fmt.Fprintf(stdout, "scan scope: %d repo(s) — %s\n", len(scope), strings.Join(scope, ", "))

	stateDir := o.resolvedStateDir()
	state, serr := ReadMonitorState(stateDir, scope)
	if serr != nil {
		return serr
	}
	fmt.Fprintf(stdout, "monitor: %s (%s)\n", armingLine(state), state.Dir)

	// The queue source. Offline mode takes the pass's events from a captured poll and does not
	// touch the poller at all — that is the CI-testable surface, and it is also what a session
	// already holding the harness monitor's output wants.
	var source func() (*MonitorReport, error)
	// armDir is the state dir the pass's poll arms (the throwaway copy under --dry-run), re-read
	// after the pass; probeRefused names every owner the poller-identity probe was refused a
	// credential for (issue 5890). Both reach the exit code below.
	armDir := stateDir
	var probeRefused []string
	if o.offline {
		source = func() (*MonitorReport, error) {
			if strings.TrimSpace(o.inbound) == "" {
				return nil, deskkit.Refused("scanloop run --offline: --inbound is required. " +
					"An offline run with no captured poll is BLIND, and blind is not idle.")
			}
			raw, rerr := readInput(o.inbound)
			if rerr != nil {
				return nil, deskkit.Unverifiable("scanloop run: cannot read the captured monitor output", rerr)
			}
			return ParseMonitorOutput(string(raw)), nil
		}
	} else {
		script, ferr := ResolvePoller(o.root, o.monitor)
		if ferr != nil {
			return ferr
		}
		fmt.Fprintf(stdout, "poller: %s (wrapped, never copied)\n", script)

		// A poll ADVANCES the per-repo baselines, so a --dry-run that polled the real state dir
		// would consume the inbound delta it previews and the next real run would find nothing.
		// Under --dry-run the poller runs against a THROWAWAY COPY, made here — before anything is
		// polled — and removed when the pass ends. A copy that cannot be made refuses the pass; it
		// never falls back to the real dir.
		pollDir := stateDir
		if o.dryRun {
			copyDir, cleanup, cerr := dryRunStateCopy(stateDir)
			if cerr != nil {
				return cerr
			}
			defer func() {
				if rmErr := cleanup(); rmErr != nil {
					fmt.Fprintf(stdout, "dry-run: WARNING — the throwaway state copy %s could not be removed: %v\n", copyDir, rmErr)
				}
			}()
			pollDir = copyDir
			armDir = copyDir
			fmt.Fprintf(stdout, "dry-run: the poller runs against a THROWAWAY COPY of the state dir (%s), "+
				"removed after the pass — the real baselines in %s are not advanced\n", copyDir, stateDir)
		}

		source = func() (*MonitorReport, error) {
			// Running the poller IS the arming step: with no baseline it seeds silently, and the
			// pass that seeds deliberately reports no inbound rather than replaying the whole
			// backlog as new work.
			//
			// The poller is handed this session's App token FILE per owner (issue 1503): its
			// keyring fallback resolves to no usable account under a replaced HOME and 401s every
			// repo. Resolved per pass so a long-lived session never hands over an expired file.
			id := ResolveMonitorIdentity(scope)
			renderMonitorIdentity(stdout, id)
			probeRefused = probeRefused[:0]
			for o, why := range id.Refused {
				probeRefused = append(probeRefused, o+" ("+why+")")
			}
			sort.Strings(probeRefused)
			return RunMonitor(script, pollDir, scope, id.TokenFiles, nil)
		}
		source = retainingMonitor(pollDir, scope, source)
	}

	var probeFor func([]Inbound) TrustProbe
	if !o.offline {
		probeFor = func(items []Inbound) TrustProbe { return forgeTrustProbeFor(nil, items) }
	}

	// The default is the sanctioned worktree prefix `deskwt add` targets, so a scan worktree the lane
	// retains after a failure can be removed through the sanctioned tooling. It was the parent of
	// --root, which deskwt's prefix check refuses. --worktree-base remains an explicit override.
	worktreeBase := o.worktrees
	if worktreeBase == "" {
		def, derr := defaultScanWorktreeBase(o.root)
		if derr != nil {
			return derr
		}
		worktreeBase = def
	}
	if !filepath.IsAbs(worktreeBase) {
		return deskkit.Refused("scanloop run: --worktree-base must be an ABSOLUTE path (" + worktreeBase + ")")
	}

	// The write DESTINATION, resolved before the queue is classified: a classifier that does not
	// know where the delta lands cannot tell a mechanical item from one that must be routed.
	target, terr := o.resolveScanTarget(nil)
	if terr != nil {
		return terr
	}
	fmt.Fprintf(stdout, "scan target: %s (the repo the placeholder delta lands in)\n", target)

	// The open scan PR is read ONCE per pass and handed to the single scan dispatch. It used to be
	// a static closure consulted per item, which was harmless only because there is one scan
	// dispatch — and was a live hazard the moment there was more than one.
	//
	// It is DISCOVERED on the forge (discover.go) unless the operator named it with --scan-pr, the
	// pass is --offline (no network read at all), or coalescing is disabled. Before discovery the
	// flags were the only source, and the drain is invoked without them, so every tick cut a
	// duplicate of the scan PR it should have joined.
	openPR := func() (*OpenScanPR, error) { return o.openScanPR(), nil }
	// The open scan CARRIERS are read the same way, for a different question: which placeholders
	// they already carry, so this pass's carrier is never a superset of a sealed one (carriers.go).
	// Every arm wires them; an arm that cannot read them refuses the scan dispatch rather than
	// writing the full delta.
	window := CoalescePolicy{Window: o.window}.window()
	forgeOpenPR, carriers := forgeScanReads(target, now, window)
	carrierFiles := carrierFilesOn(target)
	switch {
	case o.openScanPR() != nil:
		named := *o.openScanPR()
		carriers = func() ([]OpenScanPR, error) { return []OpenScanPR{named}, nil }
		fmt.Fprintf(stdout, "open scan PR: #%d, as named by --scan-pr (the forge is not read for it)\n", o.scanPR)
		fmt.Fprintf(stdout, "open scan carriers: ONLY #%d, as named by --scan-pr — other open carriers are NOT read, and a fresh scan may repeat their placeholders\n", o.scanPR)
	case o.offline:
		carriers = func() ([]OpenScanPR, error) {
			return nil, deskkit.Unverifiable("scanloop: --offline — the open scan carriers are not read", nil)
		}
		fmt.Fprintf(stdout, "open scan PR: NOT READ (--offline) — only a --scan-pr can be coalesced into\n")
		fmt.Fprintf(stdout, "open scan carriers: NOT READ (--offline) — a scan dispatch is refused\n")
	case o.window < 0:
		fmt.Fprintf(stdout, "open scan PR: not read — coalescing is disabled by configuration\n")
		fmt.Fprintf(stdout, "open scan carriers: read from %s at the scan dispatch — their placeholders are left out\n", target)
	default:
		openPR = forgeOpenPR
		fmt.Fprintf(stdout, "open scan PR: read from %s at the scan dispatch — any open scan PR by this App, from any session\n", target)
		fmt.Fprintf(stdout, "open scan carriers: read from %s at the scan dispatch — their placeholders are left out\n", target)
	}
	loop := &ScanLoop{
		Root:         o.root,
		ScanTarget:   target,
		WorktreeBase: worktreeBase,
		Policy:       CoalescePolicy{Window: o.window},
		Scope:        scope,
		Monitor:      source,
		ProbeFor:     probeFor,
		OpenPR:       openPR,
		Carriers:     carriers,
		CarrierFiles: carrierFiles,
		Emit:         stdout,
		DryRun:       o.dryRun,
		Now:          func() time.Time { return now },
	}

	claimsDir, cerr := deskkit.StateDir()
	if cerr != nil {
		return deskkit.Unverifiable("scanloop run: cannot resolve the desk state dir (HOME missing?)", cerr)
	}

	cfg := loopengine.Config{
		PoolSize:   1,
		IdlePoll:   time.Minute, // unused by the pass; a sane value keeps the config coherent
		ClaimsDir:  filepath.Join(claimsDir, "claims"),
		StaleClaim: deskkit.DefaultStaleClaim,
		Progress:   stdout,
	}

	rerr := drainPass(cfg, loop, stdout)

	renderAuditReadFailure(stdout, rerr)

	// The pass report is printed whether or not the drain errored: a drain that failed halfway
	// still has to say what left and what did not.
	renderPassReport(stdout, loop)

	if rerr != nil {
		return rerr
	}
	if leaked := loop.Ledger().Unexited(loop.exited()); len(leaked) > 0 {
		return deskkit.Unverifiable("scanloop run: "+fmt.Sprint(len(leaked))+
			" dispatched item(s) landed with no tracked exit — the front door leaked: "+strings.Join(leaked, ", "), nil)
	}
	// TRUST BLINDNESS REACHES THE EXIT CODE. An item whose trust could not be READ is neither
	// admitted nor quarantined — the gate did not run for it. Returning 0 on such a pass would tell
	// anything scripting this drain that the inbound surface was clean, when in fact it was not
	// evaluated. Same direction as the monitor-blindness check below: blind is not idle.
	if blind := couldNotCheck(loop.Admissions()); len(blind) > 0 {
		return deskkit.Unverifiable("scanloop run: the trust gate could not be evaluated for "+
			fmt.Sprint(len(blind))+" inbound item(s) — they were neither admitted nor quarantined, so this "+
			"pass did not see the whole surface: "+strings.Join(blind, ", "), nil)
	}
	if rep := loop.Report(); rep != nil && rep.Blind() {
		return deskkit.Unverifiable("scanloop run: the inbound surface was not fully readable this pass "+
			"(degraded repos or a suppressed burst) — blind is not idle", nil)
	}
	// UNWATCHED IS NOT IDLE (issue 5890). A pass whose poller never armed a single repo watched
	// nothing, and a probe that was refused a credential cannot say which identity it read as:
	// either way exit 0 would report an unwatched surface as a clean, empty drain. Same
	// could-not-check exit `plan` gives.
	post, perr := ReadMonitorState(armDir, scope)
	if perr != nil {
		return perr
	}
	if !post.Armed {
		return deskkit.Unverifiable("scanloop run: the inbound monitor is still NOT ARMED after this pass — no "+
			"rostered repo has a baseline, so nothing is being watched: COULD-NOT-CHECK, never a clean empty drain", nil)
	}
	if len(probeRefused) > 0 {
		return deskkit.Unverifiable("scanloop run: the poller-identity probe was REFUSED a credential for "+
			fmt.Sprint(len(probeRefused))+" owner(s): "+strings.Join(probeRefused, "; ")+
			" — this pass cannot say which identity those repos were read as: COULD-NOT-CHECK", nil)
	}
	return nil
}

// drainPass is ONE pass of the drain, driving the six hooks in the engine's documented order and
// through the engine's own claim gate.
//
// Failure handling is per-item, not per-pass: one item's lane failing must not strand the rest of
// the queue behind it. The first error is remembered and returned after the report, so the pass's
// exit code still carries the failure while the operator still gets the ledger.
func drainPass(cfg loopengine.Config, loop *ScanLoop, w io.Writer) error {
	// Guard is the FIRST action, before any surface is read.
	if err := deskkit.Guard(); err != nil {
		return err
	}
	items, err := loop.SelectQueue()
	if err != nil {
		return err
	}

	var firstErr error
	keep := func(e error) {
		if firstErr == nil {
			firstErr = e
		}
	}

	for _, it := range items {
		// Every item is an iteration boundary: an operator arming a stop flag mid-pass is obeyed
		// at the next item, never mid-action.
		if gerr := deskkit.Guard(); gerr != nil {
			fmt.Fprintf(w, "stop: %s — %d item(s) not dispatched this pass\n", gerr.Error(), len(items))
			if deskkit.IsDisabled(gerr) {
				break
			}
			return gerr // an unverifiable guard state fails closed
		}

		tier, terr := loop.TierPolicy(it)
		if terr != nil {
			fmt.Fprintf(w, "tier-error: %s: %v\n", it.ID, terr)
			keep(terr)
			continue
		}

		// Claim is the SINGLE entry point for dispatch: it is what extends the
		// dispatched-at-most-once guarantee across every consumer sharing the claims dir. A
		// could-not-check claim fails closed and is never read as "assume free".
		acquired, cerr := loopengine.Claim(cfg, it)
		if cerr != nil {
			keep(cerr)
			continue
		}
		if !acquired {
			fmt.Fprintf(w, "dedup: %s — a live claim is held elsewhere; not dispatched\n", it.ID)
			continue
		}

		h, derr := loop.Dispatch(it, tier)
		if derr != nil {
			_ = loopengine.ReleaseClaim(cfg, it)
			var awaiting *awaitingRoutingError
			if errors.As(derr, &awaiting) {
				// EMITTED for a model tier and parked. Not a failure and not an exit: the item is
				// named in the report so it cannot be mistaken for one that drained.
				loop.park(it.ID)
				continue
			}
			fmt.Fprintf(w, "dispatch-error: %s: %v\n", it.ID, derr)
			keep(derr)
			continue
		}

		result := <-h.Done()
		if lerr := loop.Land(result); lerr != nil {
			fmt.Fprintf(w, "land-error: %s: %v\n", it.ID, lerr)
			keep(lerr)
		}
		_ = loopengine.ReleaseClaim(cfg, it)
	}

	if oerr := loop.OnIdle(); oerr != nil {
		keep(oerr)
	}
	return firstErr
}

func renderPassReport(w io.Writer, loop *ScanLoop) {
	adm := loop.Admissions()
	admitted, quarantined, unknown := AdmissionCounts(adm)
	fmt.Fprintf(w, "\nTRUST GATE: %d admitted · %d quarantined · %d could-not-check\n", admitted, quarantined, unknown)
	for _, a := range adm {
		if a.Admitted() {
			continue
		}
		fmt.Fprintf(w, "  %-28s %-16s %s\n", a.Item.ID(), a.State, a.Why)
	}

	fmt.Fprintf(w, "\nEXIT LEDGER (one tracked exit per item):\n")
	records := loop.Ledger().Records()
	if len(records) == 0 {
		fmt.Fprintf(w, "  (nothing landed this pass)\n")
	}
	for _, r := range records {
		fmt.Fprintf(w, "  %-28s %-18s %-16s %s\n", r.ItemID, r.Exit, r.Lane, r.Artifact)
	}
	counts := loop.Ledger().CountByExit()
	var parts []string
	for _, e := range trackedExits {
		parts = append(parts, fmt.Sprintf("%d %s", counts[e], e))
	}
	fmt.Fprintf(w, "  totals: %s\n", strings.Join(parts, " · "))

	// Items EMITTED for a model tier are named separately. They are neither landed nor lost, and
	// folding them into either count would hide a decision that has not been made yet.
	if parked := loop.Parked(); len(parked) > 0 {
		fmt.Fprintf(w, "\nEMITTED — awaiting a routing decision from the model tier (%d):\n", len(parked))
		for _, id := range parked {
			kind, opened := loop.ParkedEvent(id)
			fmt.Fprintf(w, "  %-28s route to exactly one of: %s\n", id, strings.Join(exitNames(), " · "))
			for _, a := range loop.Admissions() {
				if a.Item.ID() == id && a.Item.HandoffState != "" {
					fmt.Fprintf(w, "    intake: %s route=%s successor=%s (observation; admission remains independent)\n", a.Item.HandoffState, a.Item.HandoffRoute, a.Item.HandoffSuccessor)
				}
			}
			// The land command for THIS event. --opened is the event half of the record key: an
			// issue that already left once (say as a new issue) and is now parked as an update is
			// a second event, and it is recorded against this time, not the first one's.
			hint := "scanloop land --item " + id
			if !opened.IsZero() {
				hint += " --opened " + opened.UTC().Format(time.RFC3339)
			}
			if kind != "" {
				hint += " --kind " + kind
			}
			fmt.Fprintf(w, "    record it: %s --exit <exit> --artifact <ref> --tier any|strong\n", hint)
			_, _ = fmt.Fprintf(w, "      a bug or placeholder exit also needs --handoff <intake-handoff-v1 JSON> --handoff-reader <version> (else refused, exit 5)\n")
		}
		fmt.Fprintf(w, "  these are NOT recorded as exited — the item leaves the front door when its exit is recorded, not when it is emitted.\n")
	}

	// The leak check prints on EVERY pass, clean or not: a check that is silent when it passes is
	// indistinguishable from a check that did not run.
	leaked := loop.Ledger().Unexited(loop.exited())
	if len(leaked) == 0 {
		fmt.Fprintf(w, "  leak check: CLEAN — every dispatched item left by a tracked exit\n")
	} else {
		fmt.Fprintf(w, "  leak check: %d item(s) with NO exit — %s\n", len(leaked), strings.Join(leaked, ", "))
	}

	// Post-write failures, each on its own line. The exit above stands — the artifact exists — but
	// local state was left behind and an operator has to see it, so it is never folded into the
	// ledger line or dropped.
	for _, warning := range loop.Warnings() {
		fmt.Fprintf(w, "  WARNING: %s\n", warning)
	}

	if rep := loop.Report(); rep != nil {
		for _, d := range rep.Degraded {
			fmt.Fprintf(w, "  DEGRADED: %s\n", d)
		}
		for _, b := range rep.Bursts {
			fmt.Fprintf(w, "  BURST (items suppressed, not enumerable this pass): %s\n", b)
		}
		for _, d := range rep.Deferred {
			fmt.Fprintf(w, "  DEFERRED (retained, oldest first; presented once an earlier retained event is discharged or retired): %s\n", d)
		}
		for _, r := range rep.Retired {
			fmt.Fprintf(w, "  RETIRED (terminal disposition recorded; a newer event is read again): %s\n", r)
		}
	}
}

// renderAuditReadFailure names an unreadable audit store on its own line, ahead of the pass report:
// the report's empty trust-gate and ledger counts would otherwise read as a pass that saw nothing.
// It reports whether err was that failure.
func renderAuditReadFailure(w io.Writer, err error) bool {
	var ae *AuditReadError
	if !errors.As(err, &ae) {
		return false
	}
	fmt.Fprintf(w, "\nAUDIT READ: FAILED — the accountable intake dispositions could not be read, so which events "+
		"are still owed is unknown this pass. The inbound poll did not run: this is an audit-read failure, not a blind poll. %v\n", ae.Cause)
	return true
}
