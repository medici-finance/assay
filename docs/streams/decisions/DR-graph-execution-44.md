---
id: DR-graph-execution-44
date: "2026-12-03"
title: "Cell-scoped review dispatch (graph-execution/44): an optional service in the pr-review-desk image, staged at zero replicas; activation, the sole-launcher cutover and image promotion stay with the operator"
consequence: major  # the transcriber's classification, not part of the ruling
decided-by: "human:<name>"
alternatives:
  - "Hold the design (the other path the decision offered). Not taken: the driver ruled A. No rationale beyond the ruling is recorded here, and none is supplied."
  - "Wait for graph-execution/27's wider transfer of standing desk custody to loop-admin and pilot nothing first. Not taken by the brief, which exercises one review role in one cell before that transfer; the ruling approves the design as briefed."
accepted:
  - "The service ships only as an optional command in the pr-review-desk image. The default command of the image is unchanged."
  - "The adopter workload is staged at zero replicas. Nothing runs until the operator activates it."
  - "Activation, the cutover that makes the service the sole review launcher, and promotion of its image stay with the operator. This record grants none of them."
---

This records the design that brief graph-execution/44
(`docs/streams/graph-execution/brief-44-cell-scoped-review-dispatch.md`) is built to, and the
human ruling on it. The brief cites this record in `design:`.

## The ruling

The driver (`human:<name>`) ruled from their own account on 2026-12-03, in an unedited comment
on the pull request that delivers the brief:

https://github.com/medici-finance/assay/pull/7876#issuecomment-7388754902

Relayed as given, it reads:

> graph-execution/44 design ruling: A. Approve the cell-scoped review dispatch design as briefed: an optional service in the pr-review-desk image, staged at zero replicas. Activation, the sole-launcher cutover and image promotion stay with the operator.

The comment sits on the pull request, not on a decision issue, and it names the brief rather
than this record. This record therefore carries no `ruling:` key: the registers-v1 §7.5 link
must name a comment on the record's decision issue whose text names the record. The brief's
decision issue is not filed yet; its number and any ruling link are added when it exists.

## The decision

The design as the brief states it: a service in the pr-review-desk image polls the enrolled
repositories, runs the existing queue planner, and starts one bounded Assay desk pass for a
selected PR head. It persists launch intent before spawning, so a restart holds an unresolved
attempt at the same repository, PR and head instead of starting it twice. The adopter stages
the workload at zero replicas with an immutable image, a cell-local model pin, retained
single-writer storage and isolated role credentials.

## Not decided here

- Activation of the service, the cutover that makes it the cell's sole review launcher, and
  promotion of its image. The ruling leaves all three with the operator.
- Whether the delivered change meets the brief. That is the review gate and the brief's
  Verify table, run by an independent verifier.
- Enrollment of any repository, or any second repository in a cell.
- The brief's decision-gate hold (lifecycle-v1 §4.5). That binds to the brief's decision
  issue, which this record does not replace.
