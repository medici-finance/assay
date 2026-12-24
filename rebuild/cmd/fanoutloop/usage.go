package main

const usage = `fanoutloop — worker-desk (batch-fanout) reference consumer of the drain engine.

USAGE:
  fanoutloop plan --root <repo> [--sha <targetSHA>] [--repo <owner/name>]
                  [--decision-hold <item>=<owner/name>#<N> ...]
  fanoutloop --version

'plan' prints the deterministic scheduler output: the dispatch queue (a to:worker desk-inbox item —
a directed message to this desk — leads, then orphan resumes, then the rework class (durable repair
obligations, and an Awaiting-implementer-rework row only when its status could not be read), then
the Next-up board in board order — issue-<NN> placeholders INCLUDED, only a different loop's
review-request dispatch tokens skipped), each item's tier, and the exact dispatch instruction. It
spawns nothing and writes nothing. No brief row whose own status is known and is not todo/in-progress
is offered as IMPLEMENT (#5853): an Awaiting-implementer-rework row is listed under 'AWAITING REWORK,
owner worker' with its cited blocker (the section's 'fix, cite <ref>' next act), and any other such
row under 'WITHHELD BY STATUS' with what it waits on. The already-represented reconciliation (#1339) routes a fresh row
whose brief already has a MERGED PR to the LANDED-UNRECONCILED listing (its board cell just never
reconciled) and never dispatches it, routes one with an OPEN PR to the resume lane, and dispatches
only unrepresented rows. A PR that only AUTHORED the queued brief (a docs-only PR adding its brief
file) is not its delivery and represents nothing; an Authors: trailer never represents a brief; a could-not-check read HOLDS the fresh lane (a 'FRESH LANE HELD:' line states
why) rather than offering rows on an unverified forge. --repo names the repo to reconcile against; it
defaults to the repo the configured roots map --root to, else the checkout's origin remote. That
reconciliation's PR-list transport is DEFERRED (the closed forge surface ships no forge-CLI call; the
typed open+merged-changes op is the cutover work), so the shipped offline build performs no forge read
and offers rows as before until it is wired. The autonomous drive / live-window cutover is gate:human
— BLOCKED-ON-IAN.

The addressed lane also carries open issues labelled to:worker in the repo --root maps to (the
addressed inbox; another repo's issues are its own root's plan's). Each is offered only when its
author is trusted (or the issue holds a current blessing), it carries no needs-decision, question,
help wanted or system-state label, its label history holds no event for one of those labels (a
removed park stays held), no issue-loop placeholder in --root or any configured root carries it, no
open or merged PR names it in an Issue: trailer, and no dispatch claim <short>--issue-<N> is live.
Every other inbox issue, a malformed to: address naming this desk included, is listed under 'INBOX
NOT OFFERED' with why (an untrusted one as QUARANTINED). A failed read holds the issue, or the whole
lane ('INBOX LANE HELD:'), and never offers it. The lane reads the forge only when the PR index is
wired, through the same forge seam; a GitLab root follows that index's support.

--decision-hold <item>=<owner/name>#<N> carries a decision hold from an earlier tick. <item> is the
item's DISPATCH ID as plan prints it (alpha/01, <short>--issue-<N>), its claim key (alpha--01), or the
repo-qualified claim key deskdispatch acquires (<short>--alpha--01); case does not matter. Every run
re-reads the decision issue. Closed with human-decided prints 'DROPPED HOLD: <item> (lift met: ...)'
and the item is offered again. Open, closed without human-decided, or unreadable prints 'HOLD LIVE:' or
'HOLD COULD-NOT-CHECK:' and the item is withheld from the queue. A standing hold that names no item in
the queue prints 'HOLD UNMATCHED:' and withholds nothing: check the <item> spelling, though an item not
in this run's queue (in flight, withheld or landed) also reads unmatched.

Right after the item count, 'plan' prints a 'classes: resume=<n> rework=<n> fresh=<n> (...)' line: the
per-class concurrency RESERVATION (example-stream/05) worker-desk's width carries alongside its pool
size (deskroster width --role worker-desk --reserve resume=N,rework=M) — a floor of slots held for
resume/rework items so a full pool of fresh briefs cannot crowd them out. The line states whether the
floor applied this tick ('fresh capped at <k> by reservation') or did not ('no reservation applied: no
reserved-class item waiting') — a reservation never idles a slot when nothing reserved is waiting.

After the queue rows, 'plan' prints ADVISORY write-scope overlap warnings:
a 'WRITE-OVERLAP: <candidate> ~ <in-flight> on <prefix>' line whenever a candidate brief's write
scopes (derived from its Context 'files:' list) share a path prefix with an item already holding an
in-flight dispatch claim for the same root. These are COORDINATION HINTS, NOT LOCKS — nothing is
blocked, delayed, or skipped on account of an overlap. A brief whose scopes cannot be derived is
named 'could-not-derive' (never silently treated as clear); disjoint scopes print nothing.

Exit: 0 ok · 3 disabled · 5 refused · 6 unverifiable · 7 author==runner.`
