package main

import (
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/verifyqueue"

	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// queueclass.go — QUEUE TRUTHFULNESS for `verifyloop plan`.
//
// `plan` used to emit EVERY implemented brief as a DISPATCH candidate. Some implemented briefs
// cannot convert on an offline verifier run, so dispatching them only reproduces the identical
// non-verdict every pass and burns a dispatchable slot. This file classifies each queue item
// into ONE disposition; only dispDispatch reaches the dispatchable list, and the rest are
// surfaced honestly (a deferred section, or a counted bucket with a one-line "why it waits").
//
// The signals are the ones ALREADY present in the brief/board — no parallel taxonomy:
//   - the human gate / risk answers are read from the brief's OWN frontmatter (loopengine.GateIsHuman
//     on the gate value + RiskFlags.Any()), fail-safe and independent of the tier the risk-router
//     computed — so a fail-open in TierPolicy cannot leak a risk-bearing brief into DISPATCH,
//   - the three markers (blocked-until / verify-lane / in-repair) are frontmatter fields parsed by
//     parseFrontmatter and carried on Item.Payload by scanAwaiting.
type disposition int

const (
	// dispDispatch: genuinely actionable this run — offline-convertible, risk-clear, unblocked.
	// This is the ONLY disposition that reaches the dispatchable list. It is also the default:
	// a brief with none of the markers below and no human gate stays a DISPATCH candidate,
	// so the change is backward-compatible.
	dispDispatch disposition = iota
	// dispDeferred: a `blocked-until:` marker — the brief's Verify exit criteria depend on a
	// condition/window that has not been met (a shadow/accrual window). Re-verifying it now only
	// reproduces the same "not met" result, so it is deferred out of the dispatchable list until
	// the condition can be met, printed in the deferred section with its reason.
	dispDeferred
	// dispAwaitingHuman: gated on a human sign-off (gate: human, or ANY risk answer yes). A
	// model may not flip it, so it is not dispatchable — though a model MAY still gather Evidence
	// for it (the Evidence-only lane; Land writes Evidence with no flip). Membership is decided
	// INDEPENDENTLY of the computed tier: the classifier reads the brief's own gate and risk
	// frontmatter directly (tier == TierHuman is admitted too, but is not required), so a
	// fail-open in the tier policy cannot leak a risk-bearing brief into DISPATCH.
	dispAwaitingHuman
	// dispAwaitingOnlineLane: the Verify substrate is a live cluster / online / live session,
	// not this repo's offline tree — an offline verifier run cannot produce the verdict.
	dispAwaitingOnlineLane
	// dispInRepair: an in-flight table-repair pipeline already owns this brief's Verify table
	// (a stale-artifact re-baseline). Dispatching a verifier at it races the repair.
	dispInRepair
	// dispDispatchForEvidence: the SECOND dispatchable class (#1309 item 2). A human-gated /
	// risk-flagged brief whose Evidence section is still EMPTY and which is otherwise
	// offline-runnable (not blocked, not in repair, not on an online lane): a model MAY gather
	// its Evidence — Evidence rows plus the outcome sidecar row, and NEVER a status flip (Land
	// enforces the no-flip structurally). It is emitted AFTER the DISPATCH set so the desk's
	// declared worklist is the tool's output, not a hand-computed union of DISPATCH and the
	// ROUTE-HUMAN bucket. A human-gated brief whose Evidence is already gathered stays in
	// awaiting-human: re-gathering it every pass is the treadmill item 3 closes. The one
	// exception is the receipt-only recheck lane (#5112): when the brief's latest outcome record
	// is a complete explicit-recheck receipt whose verifier names the bound verifier App, the
	// gathered brief is dispatched here again until a newer record supersedes the receipt,
	// still Evidence-only and never flip-eligible.
	dispDispatchForEvidence
	// dispStuckFlip: the sidecar's latest row for this brief is `outcome: verified` and its
	// Evidence is FILLED, yet the board row still awaits (the implemented→verified flip — a
	// `gate: model` row's CI flip — or the verified→done flip has not landed). Re-verifying it
	// reproduces the same verified outcome every pass (#1309 item 3: it re-entered DISPATCH as
	// item 1 on every plan); it is a finding to file / point the flip at, never a re-run.
	dispStuckFlip
	// dispCouldNotCheck: the row's brief file could not be resolved or read (#1309 item 5), so
	// its gate and risk answers are UNKNOWN. An instrument that did not look has cleared
	// nothing: the row is listed under could-not-check with the reason and is never
	// dispatchable — before this it fell through as a zero-value (risk-clear, model-gated)
	// brief and reached DISPATCH with its human gate erased. A wake receipt whose declared
	// inputs could not be read (example-stream/16) is bucketed here too, with a wake reason.
	dispCouldNotCheck
	// dispWaitReceipt: a failed/blocked verification carries a COMPLETE, still-UNCHANGED wake
	// receipt (example-stream/16). Its wake condition has not been met — re-verifying now only
	// reproduces the same non-verdict — so the failure stays VISIBLE as a WAIT row (naming its
	// blocker and next actor) and is excluded from costly dispatch. A receipt is scheduling
	// evidence only: it never authorizes verified/done or a write. Legacy/incomplete receipts
	// are NOT bucketed here — they stay eligible for one classification pass.
	dispWaitReceipt
	// dispBaseHeld: the overlays above would hand this item to a model, but the CANONICAL
	// queue classification (statusgen's queueFor, composed under --base-queue; see applyBase in
	// plan.go for the precedence) says it is not model-judge work this run: runnable offline by
	// the verify runner, a continuation owned by another party (CI auto-flip, implementer
	// rework), a human action, or in a paused/parked stream. It can only ever DEMOTE.
	dispBaseHeld
	// Pending verifier-authored Evidence is scheduling evidence only. The
	// queue stays visible until merge or a source/input wake.
	dispAwaitingMerge
)

// String is the stable bucket slug used in the plan output and tests.
func (d disposition) String() string {
	switch d {
	case dispDispatch:
		return "dispatch"
	case dispDeferred:
		return "deferred"
	case dispAwaitingHuman:
		return "awaiting-human"
	case dispAwaitingOnlineLane:
		return "awaiting-online-lane"
	case dispInRepair:
		return "in-repair"
	case dispDispatchForEvidence:
		return "dispatch-for-evidence"
	case dispStuckFlip:
		return "stuck-flip"
	case dispCouldNotCheck:
		return "could-not-check"
	case dispWaitReceipt:
		return "wait"
	case dispBaseHeld:
		return "queue-held"
	case dispAwaitingMerge:
		return "awaiting-merge"
	default:
		return "unknown"
	}
}

// recheckEvidenceOnly is the receipt-only recheck lane for a human/risk-flagged brief whose
// Evidence is already gathered (#5112). It admits the brief to an Evidence-only dispatch when,
// and only when, scanAwaiting carried a recheck_receipt marker: the latest outcome record is a
// complete explicit-recheck-with-reason receipt for this repository whose verifier names the
// bound verifier App. No receipt, an incomplete one, one superseded by a newer record, or one
// naming any other verifier or repository leaves the marker unset and the brief awaiting-human. The run stays Evidence-only: the flip authority
// is never granted on this lane.
func recheckEvidenceOnly(it loopengine.Item) (string, bool) {
	reason := strings.TrimSpace(payloadValue(it, recheckReceiptKey))
	if reason == "" || payloadValue(it, "evidence_empty") != "no" {
		return "", false
	}
	if verifyqueue.InRepair(payloadValue(it, "in_repair")) {
		return "", false
	}
	if verifyqueue.OnlineLane(payloadValue(it, "verify_lane")) {
		return "", false
	}
	return reason, true
}

// evidenceOnlyDispatchable reports whether an awaiting-human item is the DISPATCH-FOR-EVIDENCE
// shape: its Evidence is KNOWN empty (the scan writes evidence_empty=yes; an item with no such
// payload is not known and stays awaiting-human, fail-safe) and nothing below the human arm in
// classifyItem's precedence — in-repair, online lane — would keep an offline run from producing
// the Evidence.
func evidenceOnlyDispatchable(it loopengine.Item) bool {
	if payloadValue(it, "evidence_empty") != "yes" {
		return false
	}
	if verifyqueue.InRepair(payloadValue(it, "in_repair")) {
		return false
	}
	if verifyqueue.OnlineLane(payloadValue(it, "verify_lane")) {
		return false
	}
	return true
}

// whyItWaits is the one-line explanation printed once per non-dispatch disposition.
func (d disposition) whyItWaits() string {
	switch d {
	case dispDeferred:
		return "blocked until a stated condition/window is met — re-verifying now only reproduces the same non-verdict"
	case dispAwaitingHuman:
		return "gated on human sign-off (gate:human or any risk answer yes) — a model MAY gather Evidence for it, and never flips it"
	case dispAwaitingOnlineLane:
		return "needs a cluster / online / live-session hand-off — an offline verifier run cannot produce the verdict"
	case dispInRepair:
		return "an in-flight table-repair pipeline already owns this Verify table — leave it to the repair"
	case dispCouldNotCheck:
		return "the brief file could not be resolved/read, or its Evidence carries a FAIL/BLOCKED whose blocker class no verify-outcome record names — the answer is UNKNOWN, so it is never dispatchable; fix the row or file, or record the outcome"
	case dispStuckFlip:
		return "a verified outcome is in the sidecar and Evidence is filled, but the status flip has not landed — file/point at the stuck flip, never re-run"
	case dispWaitReceipt:
		return "a failed/blocked verification (a wake receipt or the Evidence verdict) whose wake condition is unchanged — re-verifying now reproduces the same non-verdict; the line names the blocker, the next actor, and what will wake it"
	case dispBaseHeld:
		return "the canonical verification queue classes it as something other than judge-dispatch work (runner, continuation, human action, paused or parked), or an order of the driver holds it — the line names the class, owner and next act, or the order"
	case dispAwaitingMerge:
		return "current-source verifier Evidence is in an open PR — merge or a source/input wake owns the next action; no lifecycle verdict is granted"
	default:
		return ""
	}
}

// The `verify-lane:` and `in-repair:` value sets live in verifyqueue (OnlineLane, InRepair),
// shared with statusgen's board so the two exclusion lists cannot drift.

// classifyItem places one queue item in exactly one disposition. It takes the tier the loop's
// TierPolicy already computed (so the human gate is the engine's own routing, reused, not a
// second copy of the predicate) plus the markers scanAwaiting carried onto Item.Payload.
//
// The returned reason is the human-facing detail for that item's line: the blocked-until
// condition, the lane name, the repair pipeline reference, or — for an awaiting-human item with
// a risk answer yes — which risk answers are yes ("risk: irreversible", "risk: customer,
// irreversible"). It is empty for dispDispatch and for a gate:human-only awaiting-human item
// (whose why is the same for every member — carried by whyItWaits).
//
// Precedence, most-specific first:
//  0. could-not-check — the brief file is unresolvable; nothing below can be read off it.
//  1. blocked-until — the brief cannot even be attempted this run, whatever else is true of it.
//  2. human gate / risk-flagged — FAIL SAFE. These items are never dispatched to a model. The
//     arm is INDEPENDENT of the tier the risk-router computed: it admits an item when the tier is
//     TierHuman OR the brief's OWN `gate:` reads human (normalized) OR ANY risk answer is yes.
//     Reading the frontmatter directly is the load-bearing half — it is the second, independent
//     control that catches a fail-open in TierPolicy (a re-cased gate, a future edit that hands a
//     risk-bearing brief a dispatchable tier). A model may gather Evidence for such a brief but
//     may never flip it, so the gate/risk answers decide here regardless of the computed tier.
//     Inside the arm, DISPATCH-FOR-EVIDENCE takes an item whose Evidence is empty, or (#5112)
//     one whose Evidence is gathered and whose latest record is a complete explicit-recheck
//     receipt naming the bound verifier App. Every other flagged item is awaiting-human. The wake
//     state below never decides a flagged item.
//     A hold a human has not ruled on is awaiting-human too, whatever the gate: no run moves it.
//  3. stuck-flip — the sidecar already records a verified outcome and the Evidence is filled;
//     only the flip is missing, and a re-run cannot land it.
//  4. in-repair — a pipeline owns the table; do not race it.
//  5. Evidence verdict (evidenceHeld) — with no wake receipt deciding, a live FAIL or BLOCKED
//     is held (WAIT, or could-not-check for a BLOCKED with no recorded outcome) and an online-only
//     could-not-check residual awaits its online lane.
//  6. online lane — no offline verdict is possible.
//  7. otherwise DISPATCH.
func classifyItem(it loopengine.Item, tier loopengine.Tier) (disposition, string) {
	if cnc := payloadValue(it, "could_not_check"); cnc != "" {
		return dispCouldNotCheck, cnc
	}
	if bu := payloadValue(it, "blocked_until"); bu != "" {
		return dispDeferred, bu
	}
	if ref := payloadValue(it, "awaiting_merge"); ref != "" {
		return dispAwaitingMerge, "awaiting-merge " + ref
	}
	if why := payloadValue(it, holdKey); why != "" {
		return dispAwaitingHuman, why
	}
	if tier == loopengine.TierHuman || loopengine.GateIsHuman(it.Gate) || it.Risk.Any() {
		if evidenceOnlyDispatchable(it) {
			return dispDispatchForEvidence, humanReason(it)
		}
		if reason, ok := recheckEvidenceOnly(it); ok {
			return dispDispatchForEvidence, humanReason(it) + "; recheck: " + reason
		}
		return dispAwaitingHuman, riskReason(it.Risk)
	}
	if reason, stuck := stuckFlip(it); stuck {
		return dispStuckFlip, reason
	}
	// WAKE (example-stream/16): a failed/blocked verification's evaluated receipt state,
	// computed at scan time (briefscan.deriveWakePayload). `hold` is a WAIT row excluded from
	// dispatch; `could-not-check` is bucketed with its wake reason (an unreadable declared input
	// never rounds up to unchanged); `fire` (the wake condition was met, or a partial with some
	// rows still runnable) falls through to DISPATCH; an absent/`unclassified` state falls
	// through so a legacy/incomplete receipt gets one ordinary classification pass.
	switch payloadValue(it, "wake_state") {
	case "hold":
		return dispWaitReceipt, payloadValue(it, "wake_reason")
	case "could-not-check":
		return dispCouldNotCheck, payloadValue(it, "wake_reason")
	}
	if ir := payloadValue(it, "in_repair"); verifyqueue.InRepair(ir) {
		return dispInRepair, ir
	}
	if d, reason, held := evidenceHeld(it); held {
		return d, reason
	}
	if lane := strings.ToLower(payloadValue(it, "verify_lane")); verifyqueue.OnlineLane(lane) {
		return dispAwaitingOnlineLane, lane
	}
	return dispDispatch, ""
}

// evidenceHeld reads the brief's held state from its Evidence verdict — the single source of
// truth (docs/verifyloop-evidence-verdict.md) — when no complete wake receipt has already decided
// it. A complete receipt owns the WAKE decision: its hold table is the record of what will move
// the blocker, and a fired receipt dispatches. An absent or incomplete receipt carries no wake
// condition, so its one classification pass is spent only when the Evidence holds nothing:
//
//   - online-only residual (no live PASS/FAIL; every could-not-check row an online-lane row) →
//     awaiting-online-lane: an offline re-run cannot settle those rows.
//   - live BLOCKED with no verify-outcome record → could-not-check: the blocker class is
//     unrecorded.
//   - live FAIL with no verify-outcome record → WAIT for the implementer: it failed and names no
//     blocker, so the work or the check is wrong (the board puts the brief to rework).
//   - live FAIL or BLOCKED with a recorded outcome but no wake receipt → WAIT: a re-run
//     reproduces the same non-verdict; an explicit recheck receipt wakes it.
//
// A PASS, an empty Evidence and an Evidence with no live verdict fall through unchanged.
func evidenceHeld(it loopengine.Item) (disposition, string, bool) {
	if ws, wr := payloadValue(it, "wake_state"), payloadValue(it, "wake_reason"); ws != "" || (wr != "" && wr != wakeClassificationPass) {
		return 0, "", false
	}
	verdict := payloadValue(it, "evidence_verdict")
	if rows := payloadValue(it, "online_residual"); rows != "" {
		return dispAwaitingOnlineLane, "online-only residual: " + rows, true
	}
	var word string
	switch verdict {
	case string(briefdoc.VerdictFail):
		word = "FAIL"
	case string(briefdoc.VerdictBlocked):
		word = "BLOCKED"
	default:
		return 0, "", false
	}
	outcome := payloadValue(it, "sidecar_outcome")
	switch {
	case outcome == "" && word == "FAIL":
		return dispWaitReceipt, "Evidence's last verdict is FAIL and no blocker is recorded — next: implementer; an explicit recheck receipt wakes it", true
	case outcome == "":
		return dispCouldNotCheck, "Evidence's last verdict is " + word +
			" but no verify-outcome record names this brief — the blocker class is unrecorded; record it, never re-run to rediscover it", true
	}
	return dispWaitReceipt, "Evidence's last verdict is " + word + " (recorded " + outcome + " " + payloadValue(it, "sidecar_ts") +
		") with no wake receipt — held; an explicit recheck receipt wakes it", true
}

// stuckFlip reports whether the item is the stuck-flip shape — latest sidecar outcome
// `verified` AND Evidence known filled — with the member-line reason naming the landed outcome
// (its timestamp and SHA) and the board status that failed to move. An item whose Evidence
// state is unknown, or whose latest outcome is anything but verified (a verify-fail wants a
// re-run once fixed), is not stuck.
func stuckFlip(it loopengine.Item) (string, bool) {
	if evaluation.ClassifyOutcome(payloadValue(it, "sidecar_outcome")) != evaluation.OutcomePass || payloadValue(it, "evidence_empty") != "no" {
		return "", false
	}
	why := "sidecar outcome verified " + payloadValue(it, "sidecar_ts") + " (sha " + payloadValue(it, "sidecar_sha") +
		"), Evidence filled, status still " + payloadValue(it, "status")
	if doubt := payloadValue(it, doubtKey); doubt != "" {
		why += "; not known yet whether the pass counts: " + doubt
	}
	return why, true
}

// humanReason is the DISPATCH-FOR-EVIDENCE header reason: the risk answers that are yes, else
// the bare human gate — a for-evidence header always names WHY the flip is withheld.
func humanReason(it loopengine.Item) string {
	if r := riskReason(it.Risk); r != "" {
		return r
	}
	return "gate: human"
}

// riskReason names the risk answers that are yes, in canonical key order, as
// "risk: <key>[, <key>...]". It is empty when no risk answer is yes — a gate:human-only item
// carries no risk reason and keeps its bare member line.
func riskReason(r loopengine.RiskFlags) string {
	var keys []string
	if r.Regulatory {
		keys = append(keys, "regulatory")
	}
	if r.Customer {
		keys = append(keys, "customer")
	}
	if r.Irreversible {
		keys = append(keys, "irreversible")
	}
	if r.SensitiveData {
		keys = append(keys, "sensitive-data")
	}
	if len(keys) == 0 {
		return ""
	}
	return "risk: " + strings.Join(keys, ", ")
}

// payloadValue is a nil-safe trimmed read of one Item.Payload key.
func payloadValue(it loopengine.Item, key string) string {
	if it.Payload == nil {
		return ""
	}
	return strings.TrimSpace(it.Payload[key])
}

// dispositionOf adapts the pure canonical join back into the existing overlay
// vocabulary. Unknown values stay could-not-check, never dispatch.
func dispositionOf(value string) disposition {
	for _, d := range []disposition{dispDispatch, dispDispatchForEvidence, dispCouldNotCheck, dispBaseHeld} {
		if d.String() == value {
			return d
		}
	}
	return dispCouldNotCheck
}
