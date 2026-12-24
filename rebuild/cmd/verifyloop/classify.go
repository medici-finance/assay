package main

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// What the plan says of an item.
const (
	toDispatch  = "dispatch"
	forEvidence = "dispatch-for-evidence"
	unchecked   = "could-not-check"
	deferred    = "deferred"
	waiting     = "wait"
	merging     = "awaiting-merge"
	forHuman    = "awaiting-human"
	stuckFlip   = "stuck-flip"
	onlineLane  = "awaiting-online-lane"
	repairing   = "in-repair"
	queueHeld   = "queue-held"
)

// buckets are the items that are not dispatched, in the order they are listed, and why they wait.
var buckets = []struct{ name, why string }{
	{unchecked, "the brief file could not be resolved/read, or its Evidence carries a FAIL/BLOCKED whose blocker class no verify-outcome record names — " +
		"the answer is UNKNOWN, so it is never dispatchable; fix the row or file, or record the outcome"},
	{deferred, "blocked until a stated condition/window is met — re-verifying now only reproduces the same non-verdict"},
	{waiting, "a failed/blocked verification (a wake receipt or the Evidence verdict) whose wake condition is unchanged — re-verifying now " +
		"reproduces the same non-verdict; the line names the blocker, the next actor, and what will wake it"},
	{merging, "current-source verifier Evidence is in an open PR — merge or a source/input wake owns the next action; no lifecycle verdict is granted"},
	{forHuman, "gated on human sign-off (gate:human or any risk answer yes) — a model MAY gather Evidence for it, and never flips it"},
	{stuckFlip, "a verified outcome is in the sidecar and Evidence is filled, but the status flip has not landed — file/point at the stuck flip, never re-run"},
	{onlineLane, "needs a cluster / online / live-session hand-off — an offline verifier run cannot produce the verdict"},
	{repairing, "an in-flight table-repair pipeline already owns this Verify table — leave it to the repair"},
	{queueHeld, "the canonical verification queue classes it as something other than judge-dispatch work (runner, continuation, human action, paused " +
		"or parked) — the line names the class, owner and next act"},
}

func oneOf(s string, words ...string) bool { return slices.Contains(words, strings.ToLower(s)) }

func (it *item) online() bool {
	return oneOf(it.lane, "online", "live", "live-session", "cluster", "session")
}

func (it *item) inPipeline() bool { return !oneOf(it.inRepair, "no", "false", "none", "") }

// place decides what may be done with an item, and why.
func (it *item) place() (name, why string) {
	outcomeWord := strings.TrimSpace(it.outcome.Outcome)
	at := strings.TrimSpace(it.outcome.TS)
	switch {
	case it.unread != "":
		return unchecked, strings.TrimSpace(it.unread)
	case it.blockedUntil != "":
		return deferred, it.blockedUntil
	case it.awaiting != "":
		return merging, "awaiting-merge " + it.awaiting
	case it.human:
		gather, reason := !it.inPipeline() && !it.online(), cmp.Or(it.risk, "gate: human")
		if gather && it.noEvidence {
			return forEvidence, reason
		}
		if gather && it.recheck != "" {
			return forEvidence, reason + "; recheck: " + it.recheck
		}
		return forHuman, it.risk
	case outcome.ClassOf(outcomeWord) == outcome.Pass && !it.noEvidence:
		return stuckFlip, "sidecar outcome verified " + at + " (sha " + strings.TrimSpace(it.outcome.SHA) +
			"), Evidence filled, status still " + it.status
	case it.wake.state == holds:
		return waiting, strings.TrimSpace(it.wake.reason)
	case it.wake.state == unknown:
		return unchecked, strings.TrimSpace(it.wake.reason)
	case it.inPipeline():
		return repairing, it.inRepair
	}
	if it.wake == (wake{}) || it.wake.reason == classify {
		word := map[briefdoc.Verdict]string{briefdoc.VerdictFail: "FAIL", briefdoc.VerdictBlocked: "BLOCKED"}[it.verdict]
		switch {
		case it.residual != "":
			return onlineLane, "online-only residual: " + it.residual
		case word != "" && outcomeWord == "":
			return unchecked, "Evidence's last verdict is " + word +
				" but no verify-outcome record names this brief — the blocker class is unrecorded; record it, never re-run to rediscover it"
		case word != "":
			return waiting, "Evidence's last verdict is " + word + " (recorded " + outcomeWord + " " + at +
				") with no wake receipt — held; an explicit recheck receipt wakes it"
		}
	}
	if it.online() {
		return onlineLane, strings.ToLower(it.lane)
	}
	return toDispatch, ""
}

var comment = regexp.MustCompile(`\s#`)

// implementedBy compares the implementer a brief names, also when a comment follows the name.
func implementedBy(implementer, actor string, same func(a, b string) bool) bool {
	if same(implementer, actor) {
		return true
	}
	at := comment.FindStringIndex(implementer)
	if at == nil {
		return false
	}
	name := strings.TrimSpace(strings.Trim(strings.TrimSpace(implementer[:at[0]]), `"'`))
	return name != "" && same(name, actor)
}
