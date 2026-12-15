---
id: DR-statusgen-49
date: "2026-12-15"
title: "The verified flip reads only the latest credited run, as data: Result cells for hold state, one closed Runner qualifier table, and one paired landing for the flip and its verified outcome record (statusgen/49 D1 A, D2 A, D3 A — proposed, not ruled)"
consequence: major # The author's classification, from the brief's gate-why; the ruling may change it.
decided-by: "human:<name>"
alternatives:
  - "D1 B — no grammar extension. Not the default this record proposes: harness-portability/17 (#5530) stays refused until it is re-run with one Runner form throughout. Open until the ruling on #8983."
  - "D1 C — treat any parenthesised qualifier as descriptive. Rejected in the brief: it lets a contradicting identity through. It is mutant 3 of the brief's Task 5."
  - "D2 B — keep today's whole-entry hold scan alongside the Result-cell layer. Rejected by the class decision on #8244, because it keeps every group 1 and group 2 instance refused."
  - "D3 B — only the newest outcome record at the credited source counts, so a later pass record at the same source supersedes an earlier blocked record there. Not the default this record proposes: it is looser than the brief's rule. The brief notes the gate may choose it if same-source re-runs after an environment block are common. Open until the ruling on #8983."
accepted:
  - "D1 A: the descriptive Runner qualifiers are one closed table in statusgen/flipreader.go, used by the writers and the reader: `model verifier`, `model verifier <model>`, `<model> verifier` and `<model>, <tier> tier`, with `<tier>` an exec-tier value (`any` or `strong`). Any other parenthesised text is an identity qualifier and must agree exactly across the run's rows. A sha-less cell inside the credited run refuses (#4451); one outside it is never read (#7591). No code writer emits the `<model>, <tier> tier` form today; verifiers stamp it by hand, and `runnerVerifierQual` renders it from the table."
  - "D2 A: the credited run is the one latestPassSpan and latestPassRunFrom select today. The reader reads only that run's tables, and Date/Runner rows come only from tables keyed by a row column (`#`, `item` or `row`). An execution-witness row the reader does not read as a Date/Runner row refuses (#5429)."
  - "D2 A: hold state comes only from Result cells, read as a leading token. `pass`, `fail`, `could-not-run`, `deferred`, `skip` and the protected writer's `author-added` are not holds; `held`, `could-not-check` and `blocked` refuse; any other token refuses as could-not-check. Notes, Observed, Output and prose decide nothing. A `fail` row is left to the witness check. Only rows keyed to a Verify row are read for hold state; a supplemental row earns no credit and decides nothing."
  - "D3 A: the flip and its verified outcome record land together as one paired landing (deskevidence with --outcome-record and --flip-verified, through verifyflip --plan-outcome). verifyflip judges the candidate record from the landing. A landed record whose source is an ancestor of the credited source is superseded, never a revision mismatch; without a candidate it reads as no record at the credited source, and that refusal names the paired landing. Any landed or candidate record at the credited source whose outcome is not a pass refuses (#7048, #6734). deskevidence accepts a verified record for an implemented brief only inside the paired landing."
---

**Status:** draft — proposed, not ruled. `draft` is the lifecycle-v1 §8.1 token for a proposal
that is not yet ruled; a bare `proposed` would leave the record unclassified.

**This record is NOT approved.** No design-approval ruling has been recorded. Decision issue
#8983 carries no ruling, and each of D1 to D3 there reads "Default if no answer: none — blocks
until answered". The pull request that adds this record does not mark it approved, and a model
or a worker cannot. Approving it is the driver's act (`human:<name>`): a comment on #8983 from
the driver's own account that names `DR-statusgen-49` and the chosen options
(registers-v1 §7.5, condition 5). The desk then adds the `ruling:` link. Until then,
`statusgen --corroborate` refuses this record as `placeholder-unratified`, and the decision-gate
hold on statusgen/49 (lifecycle-v1 §4.5) stands.

## Basis

Every line above comes from two places, and nothing else:

- [statusgen/49](../statusgen/brief-49-run-scoped-flip-reader.md): its `## Human decision`
  (D1 to D3), its `gate-why`, and its `sources:` line naming the class decision on #8244.
- The body of decision issue #8983, which restates the same D1 to D3 text.

The accepted lines are the "A (default)" option of each decision, as the brief writes it.
The alternatives are the other options the brief lists, with the reason the brief gives.
`consequence: major` is taken from the brief's `gate-why`: a reader that admits one form too
many lets a brief reach verified on a run that does not support it, and a reader that admits
too few holds credited work.

## What this record does not decide

- It does not choose between the options. Each of D1, D2 and D3 is open until the driver
  rules on #8983, and the ruling may pick a different option than the one written here as
  accepted. A ruling that does so needs a record that says so.
- It does not move statusgen/49 on the board, and it does not stand in for the `gate: human`
  sign-off on the grammar, the run boundary and the ordering rule.
- It does not cover close-verify or the autoflip contradiction check. The brief's
  `consumers:` puts those out of scope; they keep the whole-entry scan.
- It does not cover desk-tools/65 (typed row disposition), which has its own open decision.
