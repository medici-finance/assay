---
brief: assay:assay:statusgen:56
title: Prove what failed at the fail-first base
why: >-
  A consumer check refused a range it could not read. The verifier counted the refusal
  as proof that the change fixed a defect. Other checks cannot start because the old
  checkout lacks their test harness. Require evidence of the assertion that failed,
  and keep a missing harness distinct from a missing feature.
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This gate decides whether checks protecting credentials and isolation earn credit.
  The maintainer must choose whether controlled faults can qualify preservation
  and range checks, and how to treat an absent subject. Keep raw logs private.
decision-trigger: creation
issues: [9527]
regression-of: "medici-finance/assay#5910"
schema: brief-v2
version: 1
id: 412050b9-1cae-466a-9967-941932e99cf8
outcome: none
authored: 2026-12-22 by worker-desk
sources:
  - "https://github.com/medici-finance/assay/issues/9527 — four admitted incidents"
  - "https://github.com/medici-finance/assay/issues/7898#issuecomment-7933425895 — strike two"
  - "https://github.com/medici-finance/assay/issues/7516 — pinned ranges, case 2"
  - "docs/streams/build-less-brittle/design-delivery-binding.md — immutable coordinates"
  - freshness-checked 2026-12-21 @ 57c7209843 (origin/main)
exec-tier: strong
exec-tier-why: "(a, b, c, d) A recurring verification defect crosses runner, evidence and closure. An incorrect approval rule can silently accept missing isolation checks."
consumers:
  - "statusgen/evaluation/selectedclosure.go: follow-up statusgen/56 (one pure proof decision)"
  - "statusgen/failfirst.go: follow-up statusgen/56 (classify base observations)"
  - "statusgen/verifyrun.go: follow-up statusgen/56 (bind head and base)"
  - "statusgen/containerbracket.go: follow-up statusgen/56 (same decision on import)"
  - "statusgen/witnessgate.go: follow-up statusgen/56 (check proof at closure)"
  - "statusgen/consumerdelivery.go: follow-up statusgen/56 (distinguish refusal and evaluated mismatch)"
  - "docs/contracts.md: follow-up statusgen/56 (extend S-evidence-coverage)"
  - "protected Verify tables: out-of-scope (each amendment needs separate review and landed approval)"
---

# Brief 56 — Prove what failed at the fail-first base

## Context
files: statusgen/failfirst.go, statusgen/failfirst_absent.go, statusgen/verifyrun.go, statusgen/consumerdelivery.go, statusgen/hostbaseline.go, statusgen/containerbracket.go, statusgen/evaluation/selectedclosure.go, statusgen/witnessgate.go, statusgen/evaluation/failfirstproof_test.go (planned), statusgen/failfirstproof_test.go (planned), docs/contracts.md
facts:
- At `57c7209843`, `runDeliveryConsumers` returns 2 when the delivery is not an ancestor of the checkout. That is inevitable at its first parent. `runFailFirstBase` turns every `stateFail` into `baseRed`. `evaluation.FailFirstProblem` cannot tell which assertion ran. A check can therefore earn credit without inspecting its subject.
- The verifier must prove a property, whether the subject is a working isolation boundary or the completeness of a set of declared consumers. A failed launch proves neither. Under the same ancestry refusal, a bare exit-zero expectation currently produces red rc=2 while an explicit exit-2 unavailable clause produces unproven. The typed result must not depend on that wording. A check that protects an existing property can legitimately pass both before and after delivery.
- The trusted intake record on #9527 supplies the following cases. Each remains active as of 2026-12-22. All four are confirmed defects from admitted App sources. The introducing revisions are unknown. Preserve the original issues and Evidence.

| Incident group and origin | Observation and scope | Disposition |
|---|---|---|
| desk-containers-26-base-rows, #7898, 2026-11-27 | First parent `045546c4d0cf`, delivery `bfcfe9a6f0f5`. Five command repairs in #5910 still yielded unproven results. | First fixture below. Rows 9 and 11 may already pass at base. Keep the sign-off and row 10 unchanged. |
| desktools-v2-63-fail-first, #7516, 2026-11-23 | `52f341a6e0dc`, base `b787e831d0be`. Rows 1–3 add tests. Row 4 pins a delivery absent from the base history. | Retain #9015 for named tests. Reproduce the exit 2 false credit and cover case 2 below. |
| forge-neutral-48-fail-first, #8409, 2026-12-04 | `76a42880d740`, delivery `6bceac0fa40e`, base `9ec2680d0d24`. Rows 1–3 lacked logs. Row 4 stayed green. | Retain #8998's module cache fix. Verify-desk still owes a fresh run. Exercise row 4 as preservation. |
| iso-9001-08-missing-base-tests, #9481, 2026-12-21 | Delivery `b7217d55`, base `86c1f6328806`. No matching tests returned zero on rows 1–3. Row 4 protects a neighbour. | Exercise the exact named PASS contract used in #9483, the empty selection and a fault in the neighbour. |

Related cases #7389 and #9402 add no incident count. A feature already delivered before the selected change remains green. It cannot qualify as preservation by relabelling it after a run.

layering: The runner must show it reached the declared assertion. Independently, closure must recheck identity, inputs and the comparison from bound observations. A broken runner could otherwise supply its own reason for accepting a failure.
design-fit:
  owner: statusgen/evaluation/selectedclosure.go under S-evidence-coverage, with execution and filesystem access confined to statusgen adapters
  contract: docs/contracts.md (S-evidence-coverage and R-consumer-delivery-range)
  retires: ["blanket stateFail to baseRed conversion", "reliance on the tested tree to provide its own comparison harness", "manual rewriting of delivery ranges for each comparison"]
  weight: "verbs +0, flags +0, refusal categories +1 (unsubstantiated comparison), rule-text lines +1 contract entry amendment"
  why-add: Extend the existing decision and reuse unproven. A shell rewrite at each site leaves imported witnesses unchecked.

## Human decision

A failed check at the previous revision can mean either a missing feature or a
broken test setup. A check for unchanged behaviour should normally pass there.
A delivery comparison cannot find a later commit in that earlier checkout.
Decide what proof can qualify these checks before implementation begins.

Options:
1. **Require a proven mismatch and allow two controlled comparisons (recommended).**
   Use the same reviewed runner on both versions. Allow missing product material
   only when its presence is the actual assertion and the runner proves it can
   read the tree. For an explicitly approved preservation or delivery-range
   check, require a clean pass, a targeted failure after an isolated fault and
   another clean pass. Keep the real historical result visible. An unavailable
   runner or an invalid range never earns credit.
2. **Require a proven mismatch only.** Apply the same runner and refusal rules.
   Keep preservation and delivery-range checks blocked until they have a
   separately approved proof. This prevents false credit but leaves those
   checks unable to finish through this path.

Neither choice approves a specific row amendment, releases a held item or
changes a previous verdict. Independent verification remains required.

Default if no answer: none — blocks until answered

## Ground rules
- Record the maintainer's choice in the decision record and bind the ruling to this brief before implementation. An authoring merge grants no new authority.
- Use synthetic fixtures and offline worktrees. No live services, credentials, workflow triggers or writes to reviewed trees. Keep verification and sign-off independent.
- Retain the scope of each protected command, expectation, obligation and existing acceptance transition. No retrofit of old Evidence.

## Task

1. **Make refusal distinct from mismatch.** Replace the unconditional conversion in `runFailFirstBase` with observations consumed by one pure library decision in `statusgen/evaluation`. Derive the proof kind from the reviewed row and its approved policy before execution. Unknown kinds, unsupported shell compositions and ambiguous outcomes stay unproven. A command may legitimately expect a nonzero exit. The code alone never identifies a property failure. In particular, a consumer refusal (exit 2), including one hidden behind a compound command, grants no credit. Use the typed result at the checker boundary. Do not infer a cause from untrusted output text.

2. **Separate the checker from its input.** Use the existing verifier admission and protected acceptance boundary to bind one reviewed runner and its dependencies by content digest outside both checkouts. Reject substitutions, links escaping the approved root, executable shadowing and changes between runs. Execute the same declared check, toolchain, fixtures and sandbox with only the subject varied. Check a known-good fixture and a single known-bad fixture for the expected assertion before comparing. Unavailable controls, missing runner or dependency, timeout, lost output and unreadable tree all yield unproven. No fallback to a script found in the checkout. Never substitute a new runner for a protected command without the separate amendment authority.

3. **Judge the subject.** Require the actual delivery to pass. For change claims, require an executed mismatch on the exact first parent of the selected delivery. Check an absent path only through a successful lookup in the bound tree and only when that precise presence is the claim. An absent drill cannot prove isolation failed. Keep #9015's narrow `absentAtBase` grammar for a structurally required named Go PASS line, including its tree checks and existing restrictions. A zero-test run, a missing dependency or a generic grep failure cannot extend that exception. Keep green, absent, unproven and skipped distinct. Keep the ordinary head and all current provenance requirements.

4. **Compare only where authorised.** For #7516 case 2, take option 3 under both rulings. Never rewrite the pins to the parent's own range (option 1). Only under ruling 1 above, also take option 2 with these replacements for historical red. Under ruling 2, report the refusal or green observation and hold.
   - For a predeclared preservation or neighbour obligation, require green on both actual trees. On a disposable copy of the delivery, inject exactly the reviewed fault in the protected property. Require the identical check to reach the matching assertion and reject the fault. Repeat on a fresh clean copy and require green. A build failure, an unrelated changed input or an inert mutation fails the comparison.
   - For a declared range obligation, bind the original delivery and its actual first parent through the existing resolver. Require a real successful consumer check in complete history containing the delivery. Only the expected parent-side ancestry refusal can take this route. In a separate fixture, pass the same immutable diff and declarations to the same consumer evaluator, remove one required route and require that specific discrepancy. Restore it and require a pass. Refuse empty ranges, unresolved pins, wrong parents and independently broken history. Never present the fixture as an actual Git revision or treat an ancestry refusal as red.
   - Require explicit row-scoped approval for either replacement. A plant alone cannot establish that a change introduced behaviour. The protected approval for one row does not cover another.

5. **Check before credit.** Bind each result to the repository, brief and version, row and command/expectation digest, policy and ruling, runner digest, first parent, delivery, verified head, controls, asserted reason and retained output hashes. Include the fault identity and before/after input hashes for controlled comparisons. Preserve the original Base cell and private primary output. Keep the comparison distinct from historical red. Recheck at closure against trusted records independently of row output. Reject missing, replayed, mismatched or forged observations, even with a plausible red cell. Stage readers before writers. Old readers must see a hold for new proof forms. Keep prior closed history intact. Require fresh evidence on affected open work.
   - Exercise host and container execution, retained output import, lint, selected closure, brief-info and verified flip through that same decision. Keep adoption controls and cross-repository restrictions intact. Coordinate with #9506 on protected container admission. Do not depend on the proposed check schema in statusgen/54 or its converter statusgen/55, or introduce another runner executable.
   - Retire #5910's dependence on the tested checkout for the harness and its missing-file exit as evidence. Preserve its positive controls. Replace the recurring manual pins from #1908 and #8576 with the existing delivery-binding path where approved. Keep explicit historical coordinates and require protected amendments for old rows. Update the owner row in `docs/contracts.md`.

### First acceptance case

Use synthetic reproductions of desk-containers/26 at `bfcfe9a6f0f56673b7590ee2577775a480be0b2d` with parent `045546c4d0cf02f67e0bb63ea88c2b4f47ea12e8`. The harness arrived after both. Verify-desk owns all live evidence.

| Rows | Required discrimination |
|---|---|
| 3, 5 | Reproduce a missing secrets directory and a synthetic inline password respectively. Require the specific Compose or credential assertion. An absent Compose input cannot demonstrate safe configuration. |
| 7, 12 | Distinguish an actual cross-cell permission or wrong database selection from a missing drill, service or client. The latter cannot prove a product defect. |
| 9, 11 | Exercise the two clean results and plant one parity drift or lint violation respectively. Keep the historical green. Hold without approved preservation proof. |
| 10 | Preserve the command. Require independent base evidence. Hold if the package check or its harness cannot run. |
| 11a | Use the exact pair above. Distinguish an unavailable range from the controlled loss of one consumer declaration. Require protected approval before changing any pin. |

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +dereference | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test ./evaluation -count=1 -v -run '^TestFailFirstProofMatrix$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstProofMatrix ' "$out"` | exit 0 — exercise all four incident groups and all four subject states, including unavailable setup, absent subject, prior green and an executed mismatch |
| 2 | check:ci +mutation | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstRefusalGuard$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstRefusalGuard ' "$out"` | exit 0 — plant a second false red at an independent witness import site and reject it. Cover raw consumer exit 2, explicit unavailable exit 2, a genuine unrelated assertion with exit 2, missing script exit 127, empty selection exit 0 and exact named Go PASS |
| 3 | check:ci +mutation | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstCustody$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstCustody ' "$out"` | exit 0 — reject a swapped runner, an escaped path, a missing control and a forged output digest |
| 4 | check:ci +flow | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstDC26$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstDC26 ' "$out"` | exit 0 — run all eight DC/26 cases through synthetic base, delivery and closure. Keep row 10 unchanged and hold on incomplete evidence |
| 5 | check:ci +mutation | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstRangeAndPreservation$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstRangeAndPreservation ' "$out"` | exit 0 — require the selected policy on each proof, a rejected planted route or parity fault, the clean rerun and rejection of wrong pins, inert faults and unapproved substitutes |
| 6 | check:ci +flow +neighbour | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstClosureAgreement$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstClosureAgreement ' "$out"` | exit 0 — round-trip host and container observations through import, lint, brief-info and selected flip. Reject stale approvals and replays. Preserve closed history, protected and cross-repository controls |

## Evidence
<!-- Independent verifier appends evidence after delivery. -->

## Review
Gate: human. Record the decision before implementation and require separate final acceptance.
