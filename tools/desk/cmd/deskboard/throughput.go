package main

// throughput.go — the SIGNAL half of "can the desk tell a bottlenecked desk to widen?".
//
// The knob (deskroster set --role LOOP --width N) is useless without an instrument that
// says WHICH desk to move, and says it the same way twice so a coordinator can compare two
// consecutive ticks. This verb is that instrument: for each stage of the pipeline it reports
// how much work is waiting (DEPTH) against how many agents that stage is allowed to run
// (SLOTS), and names the stage with the worst ratio as the bottleneck.
//
// IT DERIVES, IT DOES NOT RE-PARSE. Every depth here comes from a report deskboard already
// builds — the dispatch queue from `dispatch`, the review queue from `actions`, the
// verification queue from `awaiting`. Nothing reads STATUS.md, and nothing reimplements a
// classification. A second copy of "which PRs need review" would eventually disagree with
// the one the review desk actually dispatches from, and the ratio would then be describing
// a queue nobody works.
//
// SLOTS ARE CAPACITY, NOT OCCUPANCY. The denominator is the loop's resolved pool WIDTH — the
// number of agents that window is permitted to run — not a live count of agents currently
// working. Nothing in the tree counts the latter (the roster records open PRs per session,
// not in-flight agents), and inventing an occupancy figure would make the ratio look precise
// while being a guess. Capacity is also the honest denominator for the decision this signal
// exists to inform, which is "should this stage be ALLOWED more agents?".
//
// BLIND IS NEVER GREEN. A stage whose depth could not be read is reported as could-not-check
// and is EXCLUDED from bottleneck selection — never counted as zero, which would present an
// unreadable queue as a drained one and steer the desk to widen some other stage. The
// bottleneck line always states how many of the four stages it actually read.

import (
	"fmt"
	"github.com/medici-finance/assay/statusgen/verifyqueue"
	rf "github.com/medici-finance/assay/tools/desk/internal/reviewflow"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// stageRow is one pipeline stage's throughput reading.
//
// Depth and Ratio are pointers so that ABSENT is representable and distinct from zero. A
// stage that could not be read must not serialise as `"depth": 0` — that is the exact
// conflation this whole file is arranged to avoid.
type stageRow struct {
	Stage string `json:"stage"`
	// Loop is the canonical loop name whose width sizes this stage — the value a
	// coordinator passes to `deskroster set --role <loop> --width N`. Printing it means
	// the signal names the knob it wants moved rather than leaving the reader to map
	// "review" onto a loop name.
	Loop string `json:"loop"`
	// Depth is the queue waiting on this stage; nil when it could not be read.
	Depth *int `json:"depth"`
	// Slots is the loop's resolved pool WIDTH (capacity, not live occupancy), and
	// SlotsSource says where that number came from — shipped default, a width a desk set,
	// or a stored width a ceiling clamped.
	Slots       int    `json:"slots"`
	SlotsSource string `json:"slotsSource"`
	// Ratio is Depth/Slots; nil whenever Depth is nil. It is the comparable number, since
	// a depth of 8 means something different against 1 slot than against 8.
	Ratio *float64 `json:"ratio"`
	// MaxSlots is the widest this stage may be set to right now, so the reader can tell
	// "this stage is the bottleneck AND can be widened" from "this stage is the bottleneck
	// and is already at its ceiling" — two situations with completely different responses.
	MaxSlots int    `json:"maxSlots"`
	BoundBy  string `json:"boundBy"`
	// Reserve is the loop's per-class concurrency RESERVATION (example-stream/05), formatted
	// `resume:2,rework:0` — an EXTRA column, reported beside Slots, never subtracted from it:
	// this verb's depth/slot ratio is unchanged by the reservation, which floors a share of the
	// pool for resume/rework rather than shrinking the pool itself. Empty for a loop this
	// throughput verb does not resolve a reservation for (a blind row).
	Reserve string `json:"reserve,omitempty"`
	Blind   string `json:"blind,omitempty"`
	// Partial, when set, says Depth was read but is a LOWER BOUND: some root was
	// unreadable, unsupported by the running statusgen, or held could-not-check
	// rows. The advice never widens a stage on a partial depth.
	Partial   string `json:"partial,omitempty"`
	DepthNote string `json:"depthNote"`
	// Landing is the stage's remaining LANDING capacity, read from the gate
	// its landing write calls, across every watched repo. Widening a pool past what its
	// landing writes will admit only moves the queue into a refusal, so the advice is bounded
	// by it; an unread landing never widens.
	Landing landingRow `json:"landing"`
	// landCap is the binding reading Landing renders; it bounds the widen advice.
	landCap *deskkit.LoopCapacity
}

// landingRow is the serialised landing-capacity reading for one stage. Items is nil when
// the meters were not read (Blind says why) — absent is not zero here either.
type landingRow struct {
	Repo          string `json:"repo,omitempty"`
	Gate          string `json:"gate,omitempty"`
	Items         *int   `json:"items"`
	Remaining     *int   `json:"remaining"`
	Blocked       bool   `json:"blocked"`
	FreeAt        string `json:"freeAt,omitempty"`
	InFlight      int    `json:"inFlight"`
	WritesPerItem int    `json:"writesPerItem"`
	Scope         string `json:"scope"`
	Provider      string `json:"provider"`
	Blind         string `json:"blind,omitempty"`
}

type throughputReport struct {
	Header
	Stages []stageRow `json:"stages"`
	// Bottleneck names the stage with the highest ratio among the stages that were READ.
	// Empty when nothing was readable or every readable stage has an empty queue.
	Bottleneck string `json:"bottleneck"`
	// BottleneckWithheld says why Bottleneck is empty although a stage was read: a partial
	// (lower-bound) depth cannot name the deepest stage, so the field is withheld rather
	// than published for a consumer that reads it and ignores Advice.
	BottleneckWithheld string `json:"bottleneckWithheld,omitempty"`
	// StagesRead / StagesTotal make the coverage explicit on every emission, so a
	// bottleneck computed from two of four stages can never be read as the whole picture.
	StagesRead  int `json:"stagesRead"`
	StagesTotal int `json:"stagesTotal"`
	// Roots states the ROOT-axis coverage (the dispatch and verify depths are read from
	// statusgen roots), beside the header's repo-axis `scope`. This verb spans both axes,
	// so it states both: omitting either would claim a coverage it does not have.
	Roots []deskkit.RootConfig `json:"roots"`
	// Advice is the one line a coordinator acts on — either the exact deskroster command
	// to widen the bottleneck, or why there is nothing to do.
	Advice string `json:"advice"`
}

// intp / f64p are the "absent is not zero" constructors.
func intp(n int) *int         { return &n }
func f64p(f float64) *float64 { return &f }

// slotsFor resolves one stage's capacity from the SAME single reader the loop itself uses
// (deskkit.ResolvedWidth), so the denominator of this ratio and the pool it describes cannot
// disagree. A width that cannot be resolved leaves the row blind rather than defaulting.
func slotsFor(row *stageRow) {
	w, source, err := deskkit.ResolvedWidth(row.Loop)
	if err != nil {
		row.Blind = appendBlind(row.Blind, "slots: "+err.Error())
		return
	}
	row.Slots, row.SlotsSource = w, source
	if max, why, merr := deskkit.MaxWidth(row.Loop); merr == nil {
		row.MaxSlots, row.BoundBy = max, why
	} else {
		row.Blind = appendBlind(row.Blind, "ceiling: "+merr.Error())
	}
	if reserve, _, rerr := deskkit.ResolvedReserve(row.Loop); rerr == nil {
		row.Reserve = deskkit.FormatReserve(reserve)
	} else {
		row.Blind = appendBlind(row.Blind, "reserve: "+rerr.Error())
	}
}

// landingFor reads the stage's landing capacity on every watched repo and keeps the
// binding one: any blocked repo, else the fewest further items. One unreadable repo blinds
// the reading — a partial minimum would read as spare capacity that nobody measured.
func landingFor(row *stageRow, now time.Time) {
	row.Landing = landingRow{Scope: deskkit.LedgerScope, Provider: deskkit.ProviderCapacityUnknown}
	repos := deskkit.AllowedRepos()
	sort.Strings(repos)
	if len(repos) == 0 {
		row.Landing.Blind = "no watched repo is configured, so no landing meter was read"
		return
	}
	var bind *deskkit.LoopCapacity
	var blind []string
	for _, repo := range repos {
		c, err := deskkit.ReadLoopCapacity(row.Loop, repo, -1, 0, now)
		if err != nil {
			blind = append(blind, repo+": "+err.Error())
			continue
		}
		if bind == nil || (c.Blocked && !bind.Blocked) ||
			(!bind.Blocked && !c.Blocked && c.Items < bind.Items) {
			bind = c
		}
	}
	if len(blind) > 0 {
		row.Landing.Blind = "landing meters unreadable: " + strings.Join(blind, "; ")
		return
	}
	row.landCap = bind
	l := &row.Landing
	l.Repo, l.Gate = bind.Repo, string(bind.Snapshot.Target.Gate)
	l.Items, l.Remaining = intp(bind.Items), intp(bind.Snapshot.Remaining)
	l.Blocked, l.InFlight, l.WritesPerItem = bind.Blocked, bind.InFlight, bind.WritesPerItem
	if bind.Blocked && !bind.Snapshot.FreeAt.IsZero() {
		l.FreeAt = bind.Snapshot.FreeAt.UTC().Format(time.RFC3339)
	}
}

func appendBlind(existing, add string) string {
	if existing == "" {
		return add
	}
	return existing + "; " + add
}

// finish computes the ratio once depth and slots are both known. A row with no depth keeps a
// nil ratio: it is not comparable, and a stage that is not comparable cannot be the
// bottleneck.
func (r *stageRow) finish() {
	if r.Depth == nil || r.Slots < 1 {
		return
	}
	r.Ratio = f64p(float64(*r.Depth) / float64(r.Slots))
}

// cmdThroughput is the per-stage depth-vs-slots signal.
//
// It reuses the existing report builders rather than re-deriving their populations. Each is
// allowed to FAIL independently: this verb's job is to compare stages, and one unreadable
// stage must not deny the coordinator a reading on the other three. Every failure becomes a
// named blind row, never a zero.
func cmdThroughput(hdr Header, mergeNowThreshold, unreviewedThreshold time.Duration, observationPaths ...string) (*Report, error) {
	observationPath := ""
	if len(observationPaths) > 0 {
		observationPath = observationPaths[0]
	}
	// Repo-axis coverage. This verb sweeps deskkit.AllowedRepos for its review depth, so it
	// carries `scope` like every other repo-sweeping verb (#359).
	hdr.Scope = boardScope()

	rep := throughputReport{Header: hdr, StagesTotal: 4, Roots: []deskkit.RootConfig{}}

	dispatchStage := stageRow{
		Stage: "dispatch", Loop: "worker-desk",
		DepthNote: "eligible, unclaimed Next-up briefs across every configured root " +
			"(statusgen's own selection, via `deskboard dispatch`) — the work with nobody on it",
	}
	reviewStage := stageRow{
		Stage: "review", Loop: "review-desk",
		DepthNote: "open PRs the classifier puts at " + actNeedsReview + " or " + actReReview +
			" — no reviewer verdict at the current head (via `deskboard actions`)",
	}
	verifyStage := stageRow{
		Stage: "verify", Loop: "verify-desk",
		DepthNote: "`implemented` briefs the canonical queue classes judgment-dispatch (work a model " +
			"verifier can be handed) across every configured root — runner, continuation and " +
			"human-action rows are excluded (via the statusgen queue contract)",
	}
	intakeStage := stageRow{
		Stage: "intake", Loop: "intake-desk",
		DepthNote: "the raw-intake queue — NOT read here: it is derived by `issueboard intake`, " +
			"a separate binary whose loader is not importable from this one",
	}

	// ---- the ONE root resolution ----
	//
	// The dispatch and verify depths both come from the configured stream roots, and each
	// used to resolve, pin and version-probe them independently — so a single throughput run
	// did that work twice and spawned 2N statusgen subprocesses in a serial chain. It is
	// performed once here and handed to both depth readers (roots.go).
	//
	// BLIND IS NEVER GREEN, AND ONE SHARED FAILURE BLINDS BOTH STAGES IT FED. When the
	// shared resolution fails there is no root set for either reader, so BOTH the dispatch
	// and verify stages are reported could-not-check — each naming the shared resolution as
	// the thing that failed, so a reader is never left thinking one stage's depth is real
	// because the other's was. Neither is counted as a zero, and both are excluded from
	// bottleneck selection by the existing Blind contract.
	var stop time.Time // zero: wait for every read
	if throughputDeadline > 0 {
		stop = time.Now().Add(throughputDeadline)
	}

	// The standing orders are read first, while the deadline has the most time left: they lower
	// the widths the advice may name.
	var limits *orders.List
	if standingOrders != nil {
		var err error
		limits, err = readBy(stop, func() (*orders.List, error) { return standingOrders("deskboard"), nil })
		if err != nil {
			limits = &orders.List{Stops: []string{err.Error()}}
		}
	}

	rs, rootsErr := readBy(stop, func() (rootSet, error) { return resolveRootsOnce() })
	rootsBlind := ""
	if rootsErr != nil {
		rootsBlind = "depth: the shared stream-root resolution failed, so this stage's queue " +
			"was never read: " + rootsErr.Error()
		dispatchStage.Blind = appendBlind(dispatchStage.Blind, rootsBlind)
		verifyStage.Blind = appendBlind(verifyStage.Blind, rootsBlind)
	}

	// The stages are read cheapest first, so the slow review sweep cannot use up the deadline
	// before the other depths are read. The table's row order does not change.

	// ---- verify depth ----
	if rootsErr != nil {
		// already blinded above; no read to attempt
	} else if nv, err := readBy(stop, func() (*nextupReport, error) { return awaitingQueue(hdr, "awaiting", rs, true) }); err != nil {
		verifyStage.Blind = appendBlind(verifyStage.Blind, "depth: "+err.Error())
	} else if nv != nil {
		n, partial := verifyDepth(nv)
		verifyStage.Depth = intp(n)
		verifyStage.Partial = partial
		if len(rep.Roots) == 0 {
			rep.Roots = nv.Roots
		}
	} else {
		verifyStage.Blind = appendBlind(verifyStage.Blind, "depth: unexpected awaiting report shape")
	}

	// ---- dispatch depth ----
	if rootsErr != nil {
		// already blinded above; no read to attempt
	} else if dv, err := readBy(stop, func() (*dispatchReport, error) { return dispatchFromRoots(hdr, "dispatch", rs, "") }); err != nil {
		dispatchStage.Blind = appendBlind(dispatchStage.Blind, "depth: "+err.Error())
	} else if dv != nil {
		// Eligible, not Shown: the caps that hold a brief back are a throughput fact about
		// the BOARD, not about the pool. Sizing a pool against `shown` would make the pool
		// look adequate precisely when the queue is deepest.
		//
		// The rows held on an unruled human decision are subtracted: no worker takes one
		// until the ruling lands (medici-finance/assay#1958, medici-finance/assay#2744).
		dispatchStage.Depth = intp(dv.Eligible - dv.HeldByDecision - dv.HeldByIssuePR - dv.IssuePRUnknown)
		if dv.IssuePRUnknown > 0 {
			dispatchStage.Blind = appendBlind(dispatchStage.Blind, fmt.Sprintf("existing PRs could not be checked for %d issue rows; depth is a lower bound", dv.IssuePRUnknown))
		}
		rep.Roots = dv.Roots
		if len(dv.MergesUnread) > 0 {
			dispatchStage.Blind = appendBlind(dispatchStage.Blind,
				fmt.Sprintf("depth is a lower bound: the merged pull requests were not read for %d root(s)", len(dv.MergesUnread)))
		}
		if len(dv.ClaimsDegraded) > 0 {
			dispatchStage.Blind = appendBlind(dispatchStage.Blind,
				fmt.Sprintf("depth is an UNFILTERED superset: the claim read did not run for %d root(s)",
					len(dv.ClaimsDegraded)))
		}
	} else {
		dispatchStage.Blind = appendBlind(dispatchStage.Blind, "depth: unexpected dispatch report shape")
	}

	// ---- review depth ----
	if observationPath != "" {
		type frozen struct {
			depth  int
			cutoff string
		}
		f, err := readBy(stop, func() (frozen, error) {
			depth, cutoff, err := frozenReviewDepth(observationPath, time.Now().UTC())
			return frozen{depth, cutoff}, err
		})
		if f.cutoff == "" { // not read in time
			f.cutoff = "unknown"
		}
		reviewStage.DepthNote = "complete review observation at " + f.cutoff + "; NEEDS-REVIEW plus RE-REVIEW; no additional review collection"
		if err != nil {
			reviewStage.Blind = appendBlind(reviewStage.Blind, "depth: "+err.Error())
		} else {
			reviewStage.Depth = intp(f.depth)
		}
	} else if n, partial, err := reviewDepth(stop, hdr, mergeNowThreshold, unreviewedThreshold); err != nil {
		reviewStage.Blind = appendBlind(reviewStage.Blind, "depth: "+err.Error())
	} else {
		reviewStage.Depth = intp(n)
		reviewStage.Partial = partial
	}

	// ---- intake depth: could-not-check BY CONSTRUCTION ----
	// The intake queue is derived by `issueboard`, whose loader is `package main` in another
	// binary. Shelling out to it, or lifting it into internal/, is a real change to this
	// board's dependency surface and is deliberately NOT smuggled in behind a throughput
	// verb. It is reported as unread rather than omitted: a stage missing from the list
	// reads as a stage with no queue.
	intakeStage.Blind = appendBlind(intakeStage.Blind,
		"depth: not read — `issueboard intake` owns this population and is a separate binary")

	landAt := time.Now().UTC()
	for _, s := range []*stageRow{&dispatchStage, &reviewStage, &verifyStage, &intakeStage} {
		slotsFor(s)
		if limits != nil {
			n, by, unread := limits.Width(s.Loop, s.MaxSlots)
			if by != "" { // so that no advice goes above the limit
				s.MaxSlots, s.BoundBy = n, by
				if n < s.Slots {
					s.Slots, s.SlotsSource = n, by
				}
			}
			if unread != "" {
				s.Blind = appendBlind(s.Blind, "slots: "+unread)
			}
		}
		landingFor(s, landAt)
		s.finish()
		rep.Stages = append(rep.Stages, *s)
	}

	pickBottleneck(&rep)
	rep.Advice = throughputAdvice(&rep)

	return &Report{
		value:  rep,
		detail: throughputDetail(&rep),
		render: func(w io.Writer) { renderThroughput(w, &rep) },
	}, nil
}

func pickBottleneck(rep *throughputReport) {
	// Bottleneck: the highest ratio among stages that were actually READ. Ties break on
	// stage name so two consecutive ticks over identical state name the same stage — the
	// desk's rule is "the same stage over two ticks", and a signal that alternated between
	// tied stages would never satisfy it.
	best := -1.0
	for _, s := range rep.Stages {
		if s.Ratio == nil {
			continue
		}
		rep.StagesRead++
		if *s.Ratio > best || (*s.Ratio == best && s.Stage < rep.Bottleneck) {
			best, rep.Bottleneck = *s.Ratio, s.Stage
		}
	}
	if best <= 0 {
		// Every readable stage has an empty queue. That is not a bottleneck, and naming one
		// would have the desk widening a pool with nothing to put in it.
		rep.Bottleneck = ""
	}
	// A stage read from a PARTIAL queue is only a lower bound, so the deepest stage
	// could be a different one. Withhold the name (and say why) instead of publishing a
	// bottleneck a consumer could widen on while ignoring Advice.
	for _, s := range rep.Stages {
		if s.Partial != "" && s.Depth != nil {
			rep.Bottleneck = ""
			rep.BottleneckWithheld = fmt.Sprintf("%s depth is a LOWER BOUND (%s)", s.Stage, s.Partial)
			return
		}
	}
}

// throughputAdvice is the ONE line a coordinator acts on. It states the exact command when
// widening is available, and — just as important — states plainly when it is not, so a
// bottleneck at its ceiling is never answered by a width change that would be refused.
func throughputAdvice(rep *throughputReport) string {
	if rep.StagesRead == 0 {
		return "COULD-NOT-CHECK: no stage's depth was readable, so nothing here says which desk is the " +
			"bottleneck. Blind is not idle — fix the reads before acting on this signal."
	}
	// A stage read from a PARTIAL queue is only a lower bound, so the true bottleneck
	// could be it, whatever the readable ratios say, and "no bottleneck" would be a
	// false clean. No width change is advised for ANY stage until the gap closes.
	for _, s := range rep.Stages {
		if s.Partial != "" && s.Depth != nil {
			return fmt.Sprintf("COVERAGE-GAP: %s depth (%d) is a LOWER BOUND (%s). NOT advising a width "+
				"change for any stage: the unread work could move the answer. Blind is not idle — "+
				"fix the coverage first.", s.Stage, *s.Depth, s.Partial)
		}
	}
	if rep.Bottleneck == "" {
		return fmt.Sprintf("no bottleneck: every one of the %d readable stage(s) has an empty queue. "+
			"Widening a pool with nothing to put in it buys nothing.", rep.StagesRead)
	}
	for _, s := range rep.Stages {
		if s.Stage != rep.Bottleneck {
			continue
		}
		if s.Slots >= s.MaxSlots {
			return fmt.Sprintf("%s is the deepest stage (%d waiting / %d slots) but is ALREADY AT its "+
				"ceiling of %d, bound by %s. Widening is not the lever here — the queue has to drain, "+
				"or the bound has to change, and the bound is a separate decision.",
				s.Stage, *s.Depth, s.Slots, s.MaxSlots, s.BoundBy)
		}
		// The roster ceiling is not the only bound: the landing writes the extra lanes would
		// need must fit what the enforced meters still admit.
		if s.landCap == nil {
			return fmt.Sprintf("%s is the bottleneck (%d waiting / %d slots) but its landing capacity "+
				"is COULD-NOT-CHECK (%s). NOT advising a width change: an unread meter is not spare "+
				"capacity.", s.Stage, *s.Depth, s.Slots, s.Landing.Blind)
		}
		target, why := deskkit.WidenBound(s.Slots, s.MaxSlots, *s.Depth, s.landCap)
		if why == "the roster maximum" {
			why = s.BoundBy
		}
		if target <= s.Slots {
			return fmt.Sprintf("%s is the bottleneck (%d waiting / %d slots = %.2f) but no widening — "+
				"bound by %s. Widening never buys landing budget.", s.Stage, *s.Depth, s.Slots, *s.Ratio, why)
		}
		return fmt.Sprintf("%s is the bottleneck (%d waiting / %d slots = %.2f). It may widen to %d "+
			"(bound by %s): deskroster set --role %s --width %d",
			s.Stage, *s.Depth, s.Slots, *s.Ratio, target, why, s.Loop, target)
	}
	return ""
}

func throughputDetail(rep *throughputReport) string {
	parts := make([]string, 0, len(rep.Stages))
	for _, s := range rep.Stages {
		if s.Depth == nil {
			parts = append(parts, s.Stage+"=could-not-check")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%d/%d", s.Stage, *s.Depth, s.Slots))
	}
	sort.Strings(parts)
	b := rep.Bottleneck
	if b == "" {
		b = "none"
	}
	return fmt.Sprintf("throughput %s bottleneck=%s (%d/%d stages read)",
		strings.Join(parts, " "), b, rep.StagesRead, rep.StagesTotal)
}

// landingCell is the LANDING column: further items that fit, "blocked", or "n/a" when unread.
func landingCell(l landingRow) string {
	switch {
	case l.Blind != "" || l.Items == nil:
		return "n/a"
	case l.Blocked:
		return "blocked"
	}
	return fmt.Sprintf("%d", *l.Items)
}

func renderThroughput(w io.Writer, rep *throughputReport) {
	fmt.Fprintf(w, "asOf %s\n", rep.Header.AsOf)
	fmt.Fprintf(w, "%-9s %-15s %-7s %-6s %-16s %-7s %-5s %-8s %s\n",
		"STAGE", "LOOP", "DEPTH", "SLOTS", "RESERVE", "RATIO", "MAX", "LANDING", "NOTE")
	for _, s := range rep.Stages {
		depth, ratio := "n/a", "n/a"
		if s.Depth != nil {
			depth = fmt.Sprintf("%d", *s.Depth)
		}
		if s.Ratio != nil {
			ratio = fmt.Sprintf("%.2f", *s.Ratio)
		}
		reserve := s.Reserve
		if reserve == "" {
			reserve = "n/a"
		}
		note := s.SlotsSource
		if s.Blind != "" {
			note = "COULD-NOT-CHECK — " + s.Blind
		} else if s.Partial != "" {
			note = "PARTIAL (lower bound) — " + s.Partial
		}
		fmt.Fprintf(w, "%-9s %-15s %-7s %-6d %-16s %-7s %-5d %-8s %s\n",
			s.Stage, s.Loop, depth, s.Slots, reserve, ratio, s.MaxSlots, landingCell(s.Landing), note)
	}
	for _, s := range rep.Stages {
		if l := s.Landing; l.Blind != "" {
			fmt.Fprintf(w, "landing %s: COULD-NOT-CHECK — %s\n", s.Stage, l.Blind)
		} else if l.Blocked {
			fmt.Fprintf(w, "landing %s: BLOCKED on %s until %s (gate %s)\n", s.Stage, l.Repo, l.FreeAt, l.Gate)
		} else {
			fmt.Fprintf(w, "landing %s: %d more item(s) on %s (%d writes left, %d in flight x %d each, gate %s)\n",
				s.Stage, *l.Items, l.Repo, *l.Remaining, l.InFlight, l.WritesPerItem, l.Gate)
		}
	}
	fmt.Fprintf(w, "landing scope: %s; provider/cross-host: %s\n", deskkit.LedgerScope, deskkit.ProviderCapacityUnknown)
	fmt.Fprintf(w, "\nread %d of %d stages\n", rep.StagesRead, rep.StagesTotal)
	fmt.Fprintf(w, "%s\n", rep.Advice)
	for _, r := range rep.Roots {
		fmt.Fprintf(w, "root: %s (%s)\n", r.Path, r.Repo)
	}
	renderScopeLine(w, rep.Header.Scope)
}

// verifyDepth is the verify stage's depth from the canonical queue reading: the
// `implemented` rows classed judgment-dispatch (statusgen queueFor, via the
// gate-scores seam), the only class a model verifier can be handed. Runnable-offline
// rows are the runner's, continuation rows (CI auto-flip, implementer rework) are
// another party's, and human-action rows wait on a person; counting any of them
// would size a verifier pool against work it cannot do. `awaiting` carries
// implemented AND verified, and only the first is work a verifier has to do.
//
// COVERAGE GAPS ARE NOT ZERO. An unreadable root, a root whose statusgen predates
// the contract, or rows explicitly could-not-check make the depth a LOWER BOUND:
// partial names why ("" when the reading is complete), and the advice refuses to
// widen on a partial depth.
func verifyDepth(nv *nextupReport) (depth int, partial string) {
	for _, row := range nv.Rows {
		if verifyqueue.JudgmentWork(row.Status, row.Class) {
			depth++
		}
	}
	for _, c := range nv.QueueCoverage {
		if c.gap() {
			partial = appendBlind(partial, fmt.Sprintf("%s %s: %s", shortRepo(c.Repo), c.State, c.Reason))
		}
	}
	return depth, partial
}

// frozenReviewDepth preserves the producer's complete population and the shared
// observation validator. Current scope, local policy and the five-minute cadence
// must match; a held snapshot never falls through to another provider scan.
func frozenReviewDepth(path string, now time.Time) (int, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "unknown", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil || len(b) > 16<<20 {
		return 0, "unknown", fmt.Errorf("review observation unreadable or exceeds 16 MiB")
	}
	o, err := rf.DecodeObservation(b)
	if err != nil {
		return 0, "unknown", err
	}
	scope := []rf.Repository{}
	repos := deskkit.AllowedRepos()
	for _, repo := range repos {
		owner, name, _ := strings.Cut(repo, "/")
		kind, err := deskkit.ForgeKindFor(deskkit.ForgeRepo{Owner: owner, Name: name})
		if err != nil || kind.Kind != deskkit.ForgeGitHub {
			return 0, "unknown", fmt.Errorf("review scope unsupported")
		}
		scope = append(scope, rf.Repository{Provider: "github", Host: "github.com", Repository: strings.ToLower(repo)})
	}
	if !reflect.DeepEqual(scope, o.Inputs.Requested) {
		return 0, "unknown", fmt.Errorf("review access scope changed; refresh observation")
	}
	scores, err := fetchAndMapGateScores()
	if err != nil {
		return 0, "unknown", err
	}
	plan, err := rf.PlanObservation(o, rf.ObservationPolicy{Now: now, Oldest: now.Add(-5 * time.Minute), Policy: reviewCollectionPolicy(scores, repos)})
	if err != nil {
		return 0, "unknown", err
	}
	return plan.Idle.NeedsReview + plan.Idle.ReReview, o.Inputs.Collection.End.Format(time.RFC3339Nano), nil
}
