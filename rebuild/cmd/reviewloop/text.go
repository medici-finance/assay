package main

const usage = `reviewloop — review-desk's board-reactor driver (archetype B; NOT a drain).

USAGE:
  reviewloop plan --actions <actions.json|-> [--prs <prs.json>] [--now <RFC3339>] [--dry-run]
  reviewloop plan --snapshot <observation.json> --selection <JSON> --now <RFC3339>
  reviewloop --version

'plan' classifies every row of a deskboard sweep against the reactor's action table,
coalesces the outward verbs on (repo, pr, head, verb), and states the THREE-STATE idle
verdict. It spawns nothing, writes nothing outward, and makes no GitHub call.

  --snapshot  complete frozen review observation; excludes legacy inputs.
  --selection JSON invocation: Policy, ObservationPolicy, Scope, Oldest, Capacity.
              See docs/deskboard.md. Explicit --now is required with --snapshot.
  --actions   ` + "`deskboard actions`" + ` JSON. REQUIRED: no sweep means BLIND, not idle.
  --prs       ` + "`deskboard prs`" + ` JSON. Supplies the head SHAs the actions verb omits;
              without it every outward verb is SUPPRESSED as could-not-check.
  --dry-run   accepted, no-op: plan already never acts or writes outward on any run.

Exit: 0 idle-or-busy and positively measured · 3 disabled · 5 refused · 6 unverifiable
(includes: the board could not be read, an ACTION the table does not know, or an idle
question the board could not answer — rc=0 never means "all clear" on an unread board).

The standing-window cutover is gate: human — BLOCKED-ON-HUMAN. The desk never merges.`

// unreadSurfaces is what the plan cannot see, printed on every run.
var unreadSurfaces = []struct{ name, consequence string }{
	{
		name: "deskboard `actions` tombstones[] — PRs that left the open set between sweeps",
		consequence: "a PR merged or closed since the last sweep is not reconciled by this reactor; " +
			"the human/desk still sees it on the board's own table output",
	},
	{
		name: "deskboard `actions` external[] — the trust gate's EXTERNAL / UNBLESSED quarantine",
		consequence: "quarantined items are never dispatched, flipped or counted here, which is the " +
			"intended trust-gate behaviour; they remain quarantined-VISIBLE on the board, never on this reactor's",
	},
	{
		name: "the header alarms: unreviewedCount / unreviewedAgeUnknownCount (neglect), " +
			"mergeNowDecay / mergeNowAgeUnknownCount (decay), mainHealth (red default branch), policyDrift",
		consequence: "these are standing ALARMS about the trigger path's own health, not per-row work; " +
			"the reactor neither reads nor clears them, so a dead trigger path is still detected only by the board and the desk",
	},
	{
		name: "deskboard `scope` — the unwatched-repo reconciliation (open PRs under a watched owner in a repo the board does not watch)",
		consequence: "a repo outside deskkit.AllowedRepos() is invisible to this reactor exactly as it is to the board; " +
			"and per deskboard's own observabilityBound, gap=false means NO GAP WAS OBSERVED, never NO GAP EXISTS",
	},
	{
		name: "issue-loop's board surfaces — issueboard's blocked-placeholder unblock scanner and the needs-decision watch",
		consequence: "named as the follow-up SEAM, not wired: those are a separate consumer of this driver " +
			"(a follow-up brief), and until then this reactor speaks only for PRs",
	},
	{
		name: "GitHub itself — this reactor makes NO API calls",
		consequence: "every fact it reports comes from a deskboard payload handed to it; it can be no fresher, " +
			"no wider and no more complete than that sweep, and the freshness bound is enforced by the idle gate rather than assumed",
	},
	{
		name: "the loopengine claims dir and its WorkEvidence probe",
		consequence: "deliberately NOT a consumer: Claim() dedupes brief-shaped drain items; " +
			"this planner only coalesces board observations. Live reviewer claims are checked by deskdispatch before launch; " +
			"deskpost checks current forge state and exact write identity before posting. A proposed verb is not permission to act",
	},
}
