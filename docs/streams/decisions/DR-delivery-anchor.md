---
id: DR-delivery-anchor
date: "2026-12-14"
title: "Bind a cross-repository (version 2) verifier receipt to its delivery anchor, the delivering change's merge commit as the forge records it, and derive the fail-first base as that anchor's first parent on both the runner and the closure gate, failing closed when the anchor is absent or unresolvable (desktools-v2/84, #5544)"
consequence: major
decided-by: "human:<name>"
alternatives:
  - "Keep the exact deliverable merge-base rule for every version 2 run (ruling A on #5544, delivered by #5550). Not chosen. After the delivering change merges, the merge-base of the attested source and origin/main is the source itself, so a post-merge version 2 run is always refused. A cross-repository brief with risk-bearing rows can then never get a fail-first witness."
  - "Let the run name the delivering commit (`--delivering-commit`) and check only that it is an ancestor of the attested source. Not chosen. The value comes from the run. Any commit on the deliverable history passes an ancestry check, including one that predates the change or carries part of it, and nothing ties it to the change the tracking brief describes."
  - "Derive the base from the attested source's first parent. Not chosen. It is right only when the source is the delivering merge itself. Any later merge on the deliverable's main moves the source and so moves the base to a tree that already holds the change."
  - "Record the anchor as a desk-supplied commit id without reading the forge. Not chosen. The forge's merge record is the only source that says which commit the delivering change produced. A commit id the dispatcher types is the same run-supplied value as the second alternative."
  - "Accept any anchor shape the forge reports, including a rebase merge of several commits. Not chosen as the default. A rebase merge's recorded merge commit is the last rebased commit, and its first parent carries the earlier commits of the same change. Such an anchor is refused in this record (accepted, below); a later record may admit it with a check that proves the first parent holds none of the change."
accepted:
  - "Proposed, not ruled. The version 2 binding gains a delivery anchor: the delivering change's number in the deliverable repository and the commit its merge produced. The attestation line carries both as `delivery-change=<N>` and `delivery-anchor=<40-hex>`. The binding's other fields, and every check made on them today, are unchanged."
  - "Proposed, not ruled. The anchor's source of truth is the forge's merge record of the delivering change in `binding.SourceRepo`, read by the issuer (the dispatch host's verifier preparation) under the dispatcher role, the role it already uses to read change heads for verifier admission. The dispatcher names the change by number. The anchor is the record's `MergeCommitSHA`. No value the run, the dispatcher or the verifier supplies stands in for it."
  - "Proposed, not ruled. The issuer refuses to mint a version 2 receipt with an anchor when any of these holds: (a) no delivering change is named, so there is no anchor to bind; (b) the forge record cannot be read, or reports the change as not merged, or reports no merge commit; (c) the change's base branch is not the deliverable's default branch; (d) the anchor is not on the first-parent chain of the deliverable's origin/main, or is not an ancestor of, or equal to, the attested source; (e) the anchor is not a two-parent commit whose second parent is the change's head as the forge records it; (f) the change does not match the attested deliverable: it is not a change of `binding.SourceRepo`, or its `Cross-repo-brief:` trailer does not name the tracking brief the binding attests. An unreadable forge record refuses at the issuer and mints nothing; it is never a pass."
  - "Proposed, not ruled. The forge facts are checked once, at the issuer: (b), (c), the second-parent-equals-head half of (e), and (f). The receipt carries only `delivery-change=` and `delivery-anchor=`, not the change's head, base branch or trailer, and the runner and the closure gate do not read the forge. Each of them re-checks, on its own checkout, the facts git can establish there, and refuses a version 2 risk-bearing fail-first run (the runner) or blocks or reports could-not-check, never passes, for a risk-bearing row (the gate) when any of these holds: the anchor is absent from the receipt or attestation line; the anchor is not a commit in that checkout; the anchor is not on the first-parent chain of that checkout's origin/main, or is not an ancestor of, or equal to, the attested source (the runner's HEAD); the anchor is not a two-parent commit. So a wrong anchor that the git facts expose refuses at three points, and a wrong anchor that only the forge can expose refuses at one."
  - "Proposed, not ruled. The base of a version 2 fail-first run is the anchor's first parent. The runner derives it in the deliverable home, and the closure gate derives it again in its configured deliverable checkout, each from the anchor in the binding and never from a `--base` value or from the current origin/main tip. A `--base` that names any other commit is refused. A later, unrelated merge on the deliverable's main moves origin/main and the attested source of a newer run, but leaves the anchor and its first parent where they are."
  - "Proposed, not ruled. A `--delivering-commit` given on a version 2 run must equal the anchor exactly, or the run refuses. With no anchor in the receipt, `--delivering-commit` on a version 2 run keeps today's refusal."
  - "Proposed, not ruled. Receipt version handling: a version 2 receipt or attestation line that predates the anchor (no `delivery-anchor=`) is refused for risk-bearing fail-first runs and for the closure gate's risk-bearing rows, and is never silently accepted by falling back to another base. Rows that are not risk-bearing keep today's handling once their reader understands the anchor. A binary that predates this record does not ignore the new fields on the run-record path: `ParseBody` (`deskcore/attestation/attestation.go`) decodes the binding strictly and refuses an unknown field, so an older reader refuses an anchored binding outright, for every row, risk-bearing or not. A reader that does skip an unknown key keeps the exact merge-base rule, which refuses every post-merge version 2 run. Either way an older reader is never more permissive. Rollout order: every reader of the binding and the attestation line ships before the issuer mints an anchored receipt."
  - "Unchanged: a pre-merge version 2 run keeps the exact deliverable merge-base rule of ruling A on #5544 (the base is the merge-base of HEAD and origin/main, any other `--base` refuses, and a merge-base equal to HEAD refuses). Same-repository runs keep `--delivering-commit` and their brief-held check. Every existing admission refusal stays: the source must be fetched origin/main at preparation, the check requires the attested detached source, the pre-merge path refuses a cross-repository brief, and the tracking-tree, brief-digest and two-repository checks on the binding are as they are."
  - "Accepted residual: the `Cross-repo-brief:` trailer is read from the change's body as the forge serves it, and a body can be edited after the merge by anyone with write access to the deliverable repository. The trailer proves a link the deliverable's writers declared; the merge record and the first-parent ancestry, which a body edit cannot change, carry the base."
  - "Accepted residual: a squash or rebase merge produces a one-parent anchor and is refused by (e). A deliverable repository that merges that way gets no post-merge fail-first witness under this record."
  - "Implementation is desktools-v2/84. This record changes no code, no rule text and no skill text."
---

**Status:** draft

**Approval state: placeholder-unratified. This is not an approved design
record.** The driver set the direction on #5544
([comment](https://github.com/medici-finance/assay/issues/5544#issuecomment-7702575603)): record a
delivery anchor in the version 2 receipt, the delivering change's merge commit as the forge records
it; let the runner and the closure gate derive the base as the anchor's first parent; fail closed
when the anchor is absent or unresolvable; brief and spec first. That comment does not name this
record and #5544 carries no decision-gate marker, so it is not a `ruling:` for it. `decided-by`
keeps the public placeholder and the record carries no `ruling:` link. The driver ratifies the
record, or amends it, with a comment that names `DR-delivery-anchor` on an issue whose body
carries `<!-- decision-gate: DR-delivery-anchor -->` or desktools-v2/84's decision-gate marker,
as the [register README](README.md) requires. Until then `statusgen --corroborate` reports
`placeholder-unratified` for it, and desktools-v2/84, which cites it in `design:`, stays at
`todo`.

## Context

A brief tracked in one repository and delivered in another is admitted for verification by a
version 2 binding (`deskcore/attestation`). `prepareVerifierCrossRepo`
(`tools/desk/internal/deskkit/verifiercrossrepo.go`) is its only issuer. It refuses unless the
deliverable home's HEAD equals its fetched `origin/main`, and records that commit as `Source`.

Fail-first evidence for such a brief needs a base where the brief's rows fail. Ruling A on #5544
bound that base to the deliverable merge-base of HEAD and origin/main, exactly, and #5550
delivered it (`failFirstCrossRepoBaseRev`, `statusgen/failfirst.go`; `crossRepoBaseExact` and
`failFirstCrossAnchor`, `statusgen/witnessgate.go`). The rule is sound before the change merges.
After the merge, which is when the issuer can mint a receipt at all, the merge-base is the source
itself. The runner refuses ("origin/main already holds this change") and the closure gate
reports could-not-check. A cross-repository brief with risk-bearing rows therefore never closes.
#2721 names the same gap for the delivering change in general.

The forge already reports which commit a change's merge produced. `PullRequest.MergeCommitSHA`
(`tools/desk/internal/deskkit/forge.go`) is set only for a merged change and is empty otherwise;
on GitHub the mapping drops the test-merge commit an open change reports. The issuer's forge reads
go through `ResolveVerifierHeadForge` (`tools/desk/internal/deskkit/verifierhead.go`) under the
dispatcher role, and the same role reads change heads for pre-merge admission today.

## Decision

Bind the delivering change to the receipt as the anchor and derive the base from it, as stated in
`accepted` above. The anchor is the one value both checkers trust, and neither takes it from the
run. Each re-derives the base from it on its own side of the boundary. Every case it cannot
establish refuses, and every refusal that applies today stays.

## Threat-model delta

- A run that names its own base or delivering commit can no longer pick a tree that already holds
  the change: the base is fixed by the forge's merge record, and any other value refuses.
- An attacker who can edit the delivering change's body after the merge can point its trailer at
  another tracking brief. The anchor's ancestry still has to sit on the deliverable's main and
  under the attested source, so the attacker can only attach a real merged change to a brief that
  change's writers could already have named. This is the first accepted residual.
- A forge outage or a credential that cannot read the change makes the anchor unresolvable at the
  issuer, which refuses and mints nothing. The runner and the gate do not read the forge: an anchor
  their checkout cannot resolve refuses at the runner and is could-not-check at the gate. Neither
  falls back to the merge-base rule for a post-merge run.
- The forge facts (merged, base branch, the change's head, the trailer) are enforced at one point,
  the issuer. A defect there that binds an anchor which passes every git check (a two-parent commit
  on main's first-parent chain under the source) but is not the delivering change's merge is not
  caught by the runner or the gate. A consumer-side forge re-read would close that gap; it is left
  open for the ratifying ruling, below.

## Open choice for the ratifying ruling

This draft checks the forge facts once, at the issuer, and has the runner and the closure gate
re-check only the git facts, which is what desktools-v2/84 builds and verifies (its Tasks 3 and 4
and Verify rows 4 and 5). The direction on #5544 says the runner and the gate derive the base and
fail closed when the anchor is absent or unresolvable; it does not say whether they also re-read
the forge. The alternative is for the runner and the gate each to re-read the forge record
(merged, base branch, head, trailer) as well. That needs the receipt to carry the change's head,
a forge credential and a network read on the runner and the gate, and new refusal cases in brief
84's Tasks 3 and 4 and rows 4 and 5. If the ruling chooses it, the record and the brief are both
amended to it before the ruling is linked; if the ruling ratifies the record as drafted, the
one-point forge check is the ratified design.
