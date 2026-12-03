---
id: DR-desk-containers-32
date: "2026-12-03"
title: "Qualify the compatibility Kubernetes desk cell (desk-containers/32): option 1, authorize one identified disposable qualification, is the proposed design; no ruling is linked on the decision issue, so this record is placeholder-unratified"
consequence: major  # the transcriber's classification, not part of the ruling
decided-by: "human:<name>"
alternatives:
  - "Option 2 of the brief: remain offline. Implement and check fixtures only, leaving effective Kubernetes execution and adoption explicitly unqualified. Not chosen by the ruling text this record is drafted from, which selects option 1."
accepted:
  - "Proposed, not ruled on #8286. Verify row 4 runs only against a run-owned disposable target that the human names at pickup: cluster/context, server identity, the five image versions, role custodians and evidence retention."
  - "Proposed, not ruled on #8286. Production, ambient contexts and automatic failover are excluded."
  - "Proposed, not ruled on #8286. Terminal and transcript readers can reach credentials inside these trusted compatibility desks. That existing boundary is kept; no untrusted-agent isolation claim is made."
  - "Scoped adoption remains a separate decision. This record authorizes no adoption."
---

## State and provenance

**Approval state: placeholder-unratified. This is not an approved design record.** No ruling
is linked from the brief's decision issue, #8286, which carries the decision-gate marker for
desk-containers/32.

The `decided-by` stamp above is the public placeholder and names nobody
(`spec/registers-v1.md` §7.5). This record carries no `ruling:` link, because no ruling
comment on #8286 exists to link. A `statusgen --corroborate` run is expected to report it
`placeholder-unratified` until the driver posts an unedited comment on #8286, from the
driver's own account, naming `desk-containers/32` and `DR-desk-containers-32` with the
chosen option. The `ruling:` key is added by a later push, only after that comment exists.

The ruling text below was given on #7346, which is not this brief's decision issue, so it
cannot ratify this record (`docs/streams/decisions/README.md`, "How the approval is
checked": `unrelated-issue`). It is the source this record is drafted from, nothing more.

The brief cites this record in `design:`. The design-gate lint (`spec/lifecycle-v1.md` §4.4)
checks only that a cited record exists, not that it is approved. Until the `ruling:` link
lands, the record's own corroboration failure is what keeps it from counting as approved.

## The decision (proposed)

Option 1 of the brief: authorize ONE identified disposable qualification. Verify row 4 runs
only against a run-owned disposable target that the human names at pickup (cluster/context,
server identity, five image versions, role custodians, evidence retention). Production,
ambient contexts and automatic failover are excluded. Scoped adoption remains a separate
decision.

## Not decided here

- When row 4 runs. The brief's `## Human decision` keeps it waiting for the offline suites,
  the compatibility image re-pin and the human naming the target at pickup. No worker
  contacts a cluster before then.
- The target itself. The human names it at pickup; this record names none.
- Scoped adoption of the compatibility profile. That is a separate decision.
- Whether the delivered change meets the brief. That is the review gate and the brief's
  Verify table, run by an independent verifier; this record does not award acceptance, and
  it does not stand in for the `gate: human` acceptance at done.
