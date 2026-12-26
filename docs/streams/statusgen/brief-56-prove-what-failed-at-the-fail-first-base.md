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
  and range checks, who approves that, and how to treat an absent subject. The first
  option widens R-original-table-closure, which today admits fault comparisons for one
  brief only, with four human approvals and two models. It also adds a route for
  ordinary tables, which have none today. Keep raw logs private.
decision-trigger: creation
decision-issue: 9527
ruling: "https://github.com/medici-finance/assay/issues/9527#issuecomment-8001121024"
design: DR-fail-first-proof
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
  - "docs/contracts.md — R-original-table-closure, the rule option 1 would widen"
  - "docs/streams/decisions/DR-fn51-controls.md — the only approved fault-comparison route and its approval bar"
  - "docs/streams/build-less-brittle/design-delivery-binding.md — immutable coordinates"
  - freshness-checked 2026-12-21 @ 57c7209843 (origin/main)
exec-tier: strong
exec-tier-why: "(a, b, c, d) A recurring verification defect crosses runner, evidence and closure. An incorrect approval rule can silently accept missing isolation checks."
consumers:
  - "statusgen/evaluation/baseproof.go: follow-up statusgen/56 (shared base observation and legacy refusal policy)"
  - "statusgen/evaluation/identity.go: follow-up statusgen/56 (identify the changed evaluation policy)"
  - "statusgen/consumers.go: follow-up statusgen/56 (render typed results at the CLI boundary)"
  - "statusgen/containerbaseline.go: follow-up statusgen/56 (import protected comparisons through the same Base reader)"
  - "docs/library-first.md: follow-up statusgen/56 (document the evaluator generation)"
  - "statusgen/evaluation/selectedclosure.go: follow-up statusgen/56 (one pure proof decision)"
  - "statusgen/failfirst.go: follow-up statusgen/56 (classify base observations)"
  - "statusgen/verifyrun.go: follow-up statusgen/56 (bind head and base)"
  - "statusgen/containerbracket.go: follow-up statusgen/56 (same decision on import)"
  - "statusgen/witnessgate.go: follow-up statusgen/56 (check proof at closure)"
  - "statusgen/consumerdelivery.go: follow-up statusgen/56 (distinguish refusal and evaluated mismatch)"
  - "statusgen/hostbaseline.go: follow-up statusgen/56 (host base run uses the same observations)"
  - "statusgen/protectedbaseline.go: follow-up statusgen/56 (protected parent comparison reads the base state)"
  - "statusgen/heldscope.go: follow-up statusgen/56 (parses the Base cell)"
  - "statusgen/acceptanceadoption.go: follow-up statusgen/56 (reads the base state; adoption rules unchanged)"
  - "statusgen/acceptancecontrols.go: follow-up statusgen/56 (reads the base state; coordinator authority unchanged)"
  - "statusgen/controlpairs.go: follow-up statusgen/56 (extract the shared comparison steps; coordinator inventory unchanged)"
  - "statusgen/protectedclosure.go: follow-up statusgen/56 (only if ruling 1 widens R-original-table-closure)"
  - "statusgen/evaluation/coverage.go: follow-up statusgen/56 (credits the result; shared with the I-2 slice of statusgen/37)"
  - "docs/witness-readers.md: follow-up statusgen/56 (reader inventory held by TestWitnessReaderCensus)"
  - "docs/protected-paths.md: follow-up statusgen/56 (only if ruling 1 widens R-original-table-closure)"
  - "docs/contracts.md: follow-up statusgen/56 (extend S-evidence-coverage; amend R-original-table-closure only under ruling 1)"
  - "existing Verify tables, marked or not: out-of-scope (each amendment needs separate review and landed approval)"
---

# Brief 56 — Prove what failed at the fail-first base

## Context
files: statusgen/failfirst.go, statusgen/failfirst_absent.go, statusgen/verifyrun.go, statusgen/consumerdelivery.go, statusgen/hostbaseline.go, statusgen/containerbracket.go, statusgen/evaluation/selectedclosure.go, statusgen/witnessgate.go, statusgen/protectedbaseline.go, statusgen/heldscope.go, statusgen/acceptanceadoption.go, statusgen/acceptancecontrols.go, statusgen/controlpairs.go, statusgen/protectedclosure.go, statusgen/evaluation/coverage.go, statusgen/evaluation/failfirstproof_test.go (planned), statusgen/failfirstproof_test.go (planned), docs/contracts.md, docs/protected-paths.md, docs/witness-readers.md
facts:
- At `57c7209843`, `runDeliveryConsumers` returns 2 when the delivery is not an ancestor of the checkout. That is inevitable at its first parent. `runFailFirstBase` turns every `stateFail` into `baseRed`. `evaluation.FailFirstProblem` cannot tell which assertion ran. A check can therefore earn credit without inspecting its subject.
- The verifier must prove a property, whether the subject is a working isolation boundary or the completeness of a set of declared consumers. A failed launch proves neither. Under the same ancestry refusal, a bare exit-zero expectation currently produces red rc=2 while an explicit exit-2 unavailable clause produces unproven. The typed result must not depend on that wording. A check that protects an existing property can legitimately pass both before and after delivery.
- [R-original-table-closure](../../contracts.md) governs closure of marked tables, defined in the next fact. It lets only coordinator adoption v2 use independent fault comparisons for historically unproven rows. That route requires four human approvals and two distinct admitted models, at least one strong. The rule ends its list of requirements with "No other override". [DR-fn51-controls](../decisions/DR-fn51-controls.md) limits the route to the coordinator delivered in #5408. Option 1 below would widen this rule. Option 2 leaves it unchanged.
- The closure code treats a table as protected when its Evidence carries a live `Verification-Table:` line, or when it belongs to the coordinator (`statusgen/protectedclosure.go`, `protectedAcceptance`). This brief calls those tables marked and all others unmarked. An unmarked table is owed in full under the ordinary fail-first rule, which accepts no fault comparison today. Of the four incident briefs below, only desktools-v2/63 is marked. desk-containers/26, forge-neutral/48 and iso-9001/08 are unmarked, although all three are `gate: human`. Across `docs/streams`, 28 of 690 brief files carry a marker at `2bee4814ce`.
- The false credit already exists. At `2bee4814ce`, 30 witness rows in the brief files record `red rc=2` at the base. Of these, 21 run `statusgen --consumers`, whose exit 2 means could not check. Twelve of the 21, in ten briefs, also passed at head, so the refusal can count as proof. Nine of those briefs are `implemented`. The tenth, forge-neutral/54, is `done`, and its credited run counts row 9 this way. This is a text count of recorded cells. The private base logs were not read, and refusals recorded under other exit codes or by other commands were not classified, so the true number may be higher.
- A controlled fault comparison already exists. statusgen/53 delivered it in `statusgen/controlpairs.go` (fresh copies, tree digests, sealed clean and faulted runs) and `statusgen/acceptancecontrols.go` (authority and credit). Its inputs, faults and row numbers are fixed to the coordinator.
- The I-2 slice of statusgen/37, still `todo`, changes several of the same files. It decides which delivery revision is judged and owns the common acceptance evaluator. This brief decides what an observation at the base proves.
- The trusted intake record on #9527 supplies the following cases. Each remains active as of 2026-12-22. All four are confirmed defects from admitted App sources. The introducing revisions are unknown. Preserve the original issues and Evidence.

| Incident group and origin | Observation and scope | Disposition |
|---|---|---|
| desk-containers-26-base-rows, #7898, 2026-11-27 | First parent `045546c4d0cf`, delivery `bfcfe9a6f0f5`. Five command repairs in #5910 still yielded unproven results. | First fixture below. Rows 9 and 11 may already pass at base. Keep the sign-off and row 10 unchanged. |
| desktools-v2-63-fail-first, #7516, 2026-11-23 | `52f341a6e0dc`, base `b787e831d0be`. Rows 1–3 add tests. Row 4 pins a delivery absent from the base history. | Retain #9015 for named tests. Reproduce the exit 2 false credit and cover case 2 below. |
| forge-neutral-48-fail-first, #8409, 2026-12-04 | `76a42880d740`, delivery `6bceac0fa40e`, base `9ec2680d0d24`. Rows 1–3 lacked logs. Row 4 stayed green. | Retain #8998's module cache fix. Verify-desk still owes a fresh run. Exercise row 4 as preservation. |
| iso-9001-08-missing-base-tests, #9481, 2026-12-21 | Delivery `b7217d55`, base `86c1f6328806`. No matching tests returned zero on rows 1–3. Row 4 protects a neighbour. | Exercise the exact named PASS contract that draft #9483 uses on rows 1–3, the empty selection and a fault in the neighbour. Do not copy its row 4. That row counts an ancestry refusal as red, which this brief forbids. It needs the preservation route or a hold. |

Related cases #7389 and #9402 add no incident count. A feature already delivered before the selected change remains green. It cannot qualify as preservation by relabelling it after a run.

layering: The runner must show it reached the declared assertion. Independently, closure must recheck identity, inputs and the comparison from bound observations. A broken runner could otherwise supply its own reason for accepting a failure.
design-fit:
  owner: statusgen/evaluation/selectedclosure.go under S-evidence-coverage, with execution and filesystem access confined to statusgen adapters
  contract: docs/contracts.md (S-evidence-coverage and R-consumer-delivery-range; ruling 1 also amends R-original-table-closure and docs/protected-paths.md)
  retires: ["blanket stateFail to baseRed conversion", "reliance on the tested tree to provide its own comparison harness", "manual rewriting of delivery ranges for each comparison"]
  weight: "verbs +0, flags +0, refusal categories +1 (unsubstantiated comparison), rule-text lines +1 contract entry amendment, or +2 and a protected-paths section under ruling 1"
  why-add: Extend the existing decision and reuse unproven. A shell rewrite at each site leaves imported witnesses unchecked.

## Human decision

**Ruled on 2026-12-22.** [Option 1b](https://github.com/medici-finance/assay/issues/9527#issuecomment-7966305300)
applies to both kinds of table. See [DR-fail-first-proof](../decisions/DR-fail-first-proof.md).
This authorizes implementation only. Keep all approval and evidence gates for each row.

A failed check at the previous revision can mean either a missing feature or a
broken test setup. A check for unchanged behaviour should normally pass there.
A delivery comparison cannot find a later commit in that earlier checkout.
Decide what proof can qualify these checks before implementation begins.

**Option 1 widens an existing trust rule.** Some acceptance tables are marked: a
`Verification-Table:` line in their Evidence ties them to the exact text that was
delivered. The rule for closing marked tables, R-original-table-closure, lets one
named brief, the read-through coordinator, use planted faults in place of missing
historical proof. That exception needed four human approvals and two different
models, at least one of them strong. The rule then says "No other override".
Option 1 would open a similar route to other marked tables.

**Option 1 also reaches unmarked tables.** Most tables are unmarked, including
desk-containers/26, the first case here. They have no planted-fault route today,
so option 1 would create one. The approval bar below therefore covers every check
that uses the route, whether its table is marked or not.

Options:
1. **Require a proven mismatch and allow two controlled comparisons (recommended).**
   Use the same reviewed runner on both versions. Allow missing product material
   only when its presence is the actual assertion and the runner proves it can
   read the tree. For an explicitly approved preservation or delivery-range
   check, require a clean pass, a targeted failure after an isolated fault and
   another clean pass. Keep the real historical result visible. An unavailable
   runner or an invalid range never earns credit. An answer of 1 must also
   choose who approves the use of a planted fault, as 1a, 1b or 1c:
   - **1a. The coordinator's full bar, for every table.** Each brief needs four
     human approvals and four separately reviewed merges, as set out below.
   - **1b. One human approval for each named row, for every table.** This is a
     lower bar than the only exception approved so far. It drops three of the
     four approvals and the four separate merges. It keeps both runs and both
     model requirements.
   - **1c. Split by table.** Marked tables need 1a. Unmarked tables, including
     desk-containers/26, need only 1b.
2. **Require a proven mismatch only.** Apply the same runner and refusal rules.
   Keep preservation and delivery-range checks blocked, on marked and unmarked
   tables alike, until they have a separately approved proof. No approval given
   under this brief can release them. This prevents false credit but leaves
   those checks unable to finish through this path. R-original-table-closure
   stays as it is.

What each bar requires:

| Requirement | 1a | 1b |
|---|---|---|
| Who approves | A mapped human: a person whose account the project's configuration ties to a named human. They approve in their own unedited comment on the brief's decision issue. An App, an agent or a relayed message never counts. | The same |
| How many approvals | Four per brief, in order, as four separate comments that each name the rows covered. One person may give all four. | One per named row. It covers no other row. |
| What is reviewed and merged before the runs | Four separate merges, each with its own independent review: the definition, the check correction, the contract and the fault list. If no check needs correcting, the second records that. | The fault list, in one independently reviewed merge |
| Runs | Two runs of the whole Verify table and every planted fault, each separately admitted after the fourth approval | Two runs of the named row's full comparison (clean pass, planted fault, clean pass), each separately admitted after that row's approval. The rest of the table still needs its ordinary passing run. |
| Models | Two different models, at least one admitted as strong | The same |
| Rechecked each time credit is read | Every approval, every review and both runs | The approval, the review and both runs |

1a keeps every requirement in the coordinator sections of
[the protected-paths page](../../protected-paths.md), with the new brief's own
values in place of the coordinator's. 1c adds no third bar.

Under every bar, the approval must name the proof kind, the exact fault or removed
route, the runner and the delivery. All of these are fixed before the runs that
earn credit. A run admitted earlier never counts, whatever it showed. Rows 9 and 11
of desk-containers/26 have already run, so they would need new runs.

An answer of 1 without a letter leaves every check that needs a planted fault on
hold, on marked and unmarked tables alike. No option here accepts a single run,
two runs by the same model, or two runs with no strong model.

The rule can be read two ways, and the maintainer should say which is right.
Read strictly, "No other override" bars this route for every other marked
table, so option 1 is an exception to it. Read narrowly, the sentence limits only
the coordinator, and option 1 adds a route the rule never addressed. This brief
assumes the strict reading until told otherwise. The choice of bar is needed
under both. Neither reading gives unmarked tables a planted-fault route today.

Both options also settle case 2 of #7516, which is waiting for its own decision.
[Its three choices](https://github.com/medici-finance/assay/issues/7516#issuecomment-7725381862)
concern checks that name a commit the earlier version cannot contain. Both
options here adopt its choice 3: record "could not check" as unproven, never as
a failure. Both reject its choice 1, rewriting the check to use an older range.
Only option 1 here also adopts its choice 2, a named replacement proof. Under
option 2, those checks stop closing.

Neither choice approves a specific row amendment, releases a held item or
changes a previous verdict. Independent verification remains required.

Default if no answer: none — blocks until answered

## Ground rules
- Record the maintainer's choice in the decision record and bind the ruling to this brief before implementation. An authoring merge grants no new authority.
- Use synthetic fixtures and offline worktrees. No live services, credentials, workflow triggers or writes to reviewed trees. Keep verification and sign-off independent.
- Retain the scope of each reviewed command, expectation, obligation and existing acceptance transition. No retrofit of old Evidence.
- Until the maintainer rules, R-original-table-closure stands as written. Under ruling 1, land its amendment and the matching section of `docs/protected-paths.md` before any reader grants credit. Land the S-evidence-coverage amendment that admits unmarked tables at the same time. Under ruling 2, change neither R-original-table-closure nor `docs/protected-paths.md`.
- "Predeclared" means that the approvals, the proof kind, the exact fault or removed route, the runner digest and the delivery were all fixed before the runs that earn credit were admitted. Earlier runs stay in the record and never count.

## Task

1. **Make refusal distinct from mismatch.** Replace the unconditional conversion in `runFailFirstBase` with observations consumed by one pure library decision in `statusgen/evaluation`. Derive the proof kind from the reviewed row and its approved policy before execution. Unknown kinds, unsupported shell compositions and ambiguous outcomes stay unproven. A command may legitimately expect a nonzero exit. The code alone never identifies a property failure. In particular, a consumer refusal (exit 2), including one hidden behind a compound command, grants no credit. Use the typed result at the checker boundary. Do not infer a cause from untrusted output text.

2. **Separate the checker from its input.** Use the existing verifier admission and protected acceptance boundary to bind one reviewed runner and its dependencies by content digest outside both checkouts. Reject substitutions, links escaping the approved root, executable shadowing and changes between runs. Execute the same declared check, toolchain, fixtures and sandbox with only the subject varied. Check a known-good fixture and a single known-bad fixture for the expected assertion before comparing. Unavailable controls, missing runner or dependency, timeout, lost output and unreadable tree all yield unproven. No fallback to a script found in the checkout. Never substitute a new runner for a protected command without the separate amendment authority.

3. **Judge the subject.** Require the actual delivery to pass. For change claims, require an executed mismatch on the exact first parent of the selected delivery. Check an absent path only through a successful lookup in the bound tree and only when that precise presence is the claim. An absent drill cannot prove isolation failed. Keep #9015's narrow `absentAtBase` grammar for a structurally required named Go PASS line, including its tree checks and existing restrictions. A zero-test run, a missing dependency or a generic grep failure cannot extend that exception. Keep green, absent, unproven and skipped distinct. Keep the ordinary head and all current provenance requirements.

4. **Compare only where authorised.** For #7516 case 2, take option 3 under both rulings. Never rewrite the pins to the parent's own range (option 1). Only under ruling 1 above, also take option 2 with these replacements for historical red. Under ruling 2, report the refusal or green observation and hold.
   - For a predeclared preservation or neighbour obligation, require green on both actual trees. On a disposable copy of the delivery, inject exactly the reviewed fault in the protected property. Require the identical check to reach the matching assertion and reject the fault. Repeat on a fresh clean copy and require green. A build failure, an unrelated changed input or an inert mutation fails the comparison.
   - For a declared range obligation, bind the original delivery and its actual first parent through the existing resolver. Require a real successful consumer check in complete history containing the delivery. Only the expected parent-side ancestry refusal can take this route. In a separate fixture, pass the same immutable diff and declarations to the same consumer evaluator, remove one required route and require that specific discrepancy. Restore it and require a pass. Refuse empty ranges, unresolved pins, wrong parents and independently broken history. Never present the fixture as an actual Git revision or treat an ancestry refusal as red.
   - Reuse the comparison delivered by statusgen/53. Extract its shared steps from `statusgen/controlpairs.go` (fresh copy, tree binding, sealed clean and faulted runs). Take the independence of two runs from `independentControls` in `statusgen/acceptancecontrols.go`: different runs, different verifier issues, different models, the same verified source and at least one strong admission. Its fixed row 10 expectation stays with the coordinator. Supply this brief's reviewed inputs to these steps. Add no second comparison engine. The coordinator's fixed inventory, its v1 and v2 records and its authority checks keep their current results.
   - For either replacement, on marked and unmarked tables alike, require the full bar ruling 1 sets for that table: 1a, 1b, or under 1c the one for its kind. Row scope is part of each bar. Every approver is a mapped human, and both runs are always required. Hold when any part of the bar is missing or cannot be checked, or when ruling 1 names no bar. A plant alone cannot establish that a change introduced behaviour. Approval for one row does not cover another.

5. **Check before credit.** Bind each result to the repository, brief and version, row and command/expectation digest, policy and ruling, runner digest, first parent, delivery, verified head, controls, asserted reason and retained output hashes. Include the fault identity and before/after input hashes for controlled comparisons. Preserve the original Base cell and private primary output. Keep the comparison distinct from historical red. Recheck at closure against trusted records independently of row output. Reject missing, replayed, mismatched or forged observations, even with a plausible red cell. Stage readers before writers. Old readers must see a hold for new proof forms. Keep prior closed history intact. Require fresh evidence on affected open work.
   - Exercise host and container execution, retained output import, lint, selected closure, brief-info and verified flip through that same decision. Keep adoption controls and cross-repository restrictions intact. Coordinate with #9506 on protected container admission. Cover every base-result reader listed in `consumers:` and keep `docs/witness-readers.md` current.
   - Split the work with the I-2 slice of statusgen/37 by question. That slice selects the admitted delivery and owns the common acceptance evaluator. This brief supplies the proof result to that evaluator and adds no evaluator or delivery resolver. Neither brief waits for the other. Whichever lands second merges the first and reruns the tests of both on the shared files.
   - Do not depend on the proposed check schema in statusgen/54 or its converter statusgen/55, or introduce another runner executable.
   - Retire #5910's dependence on the tested checkout for the harness and its missing-file exit as evidence. Preserve its positive controls. Replace the recurring manual pins from #1908 and #8576 with the existing delivery-binding path where approved. Keep explicit historical coordinates and require protected amendments for old rows. Update the S-evidence-coverage row in `docs/contracts.md`.

### Additional regression coverage under the ruling

Exercise graph-execution/41 without changing its Verify table. Row 3 must
first qualify as preservation with both actual trees green. A reviewed
forbidden import must reach the embedded-engine assertion. Row 6 must retain
the original delivery and parent. Reject the historical ancestry refusal as
proof and test a missing and restored consumer route in a separate fixture.
Neither row has an approved replacement result. Keep the rest of the table
and its mandatory supplemental grants execution intact.

### First acceptance case

Use synthetic reproductions of desk-containers/26 at `bfcfe9a6f0f56673b7590ee2577775a480be0b2d` with parent `045546c4d0cf02f67e0bb63ea88c2b4f47ea12e8`. The harness arrived after both. Verify-desk owns all live evidence.

| Rows | Required discrimination |
|---|---|
| 3, 5 | Reproduce a missing secrets directory and a synthetic inline password respectively. Require the specific Compose or credential assertion. An absent Compose input cannot demonstrate safe configuration. |
| 7, 12 | Distinguish an actual cross-cell permission or wrong database selection from a missing drill, service or client. The latter cannot prove a product defect. |
| 9, 11 | Exercise the two clean results and plant one parity drift or lint violation respectively. Keep the historical green. This table is unmarked. Under ruling 1, hold until the bar for unmarked tables is met by new runs. The recorded runs never count. Under ruling 2, hold. |
| 10 | Preserve the command. Require independent base evidence. Hold if the package check or its harness cannot run. |
| 11a | Use the exact pair above. Distinguish an unavailable range from the controlled loss of one consumer declaration. Require a separately approved amendment before changing any pin. The controlled comparison earns credit only under ruling 1, once the bar for unmarked tables is met. |

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +dereference | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test ./evaluation -count=1 -v -run '^TestFailFirstProofMatrix$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstProofMatrix ' "$out"` | exit 0 — exercise all four incident groups and all four subject states, including unavailable setup, absent subject, prior green and an executed mismatch |
| 2 | check:ci +mutation | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstRefusalGuard$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstRefusalGuard ' "$out"` | exit 0 — plant a second false red at an independent witness import site and reject it. Cover raw consumer exit 2, explicit unavailable exit 2, a genuine unrelated assertion with exit 2, missing script exit 127, empty selection exit 0 and exact named Go PASS |
| 3 | check:ci +mutation | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstCustody$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstCustody ' "$out"` | exit 0 — reject a swapped runner, an escaped path, a missing control and a forged output digest |
| 4 | check:ci +flow | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstDC26$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstDC26 ' "$out"` | exit 0 — run all eight DC/26 cases through synthetic base, delivery and closure. Keep row 10 unchanged and hold on incomplete evidence |
| 5 | check:ci +mutation | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstRangeAndPreservation$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstRangeAndPreservation ' "$out"` | exit 0 — require the selected policy on each proof, a rejected planted route or parity fault, the clean rerun and rejection of wrong pins, inert faults, unapproved substitutes and approval below the ruled bar. Repeat on a marked and an unmarked table. On both, reject an approval from an App, an agent or an unmapped account, an edited approval, an approval for another row, a single run, two runs by one model, two runs with no strong model and a run admitted before the approval. With no bar ruled, both tables hold. Under ruling 2, neither replacement earns credit |
| 6 | check:ci +flow +neighbour | `cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' EXIT && go test . -count=1 -v -run '^TestFailFirstClosureAgreement$' > "$out" 2>&1 && grep -F -- '--- PASS: TestFailFirstClosureAgreement ' "$out"` | exit 0 — round-trip host and container observations through import, lint, brief-info and selected flip. Reject stale approvals and replays. Every reader listed in `consumers:` returns the same result. Preserve closed history, the coordinator results, protected and cross-repository controls |

## Evidence
<!-- Independent verifier appends evidence after delivery. -->

## Review
Gate: human. Record the decision before implementation and require separate final acceptance.
