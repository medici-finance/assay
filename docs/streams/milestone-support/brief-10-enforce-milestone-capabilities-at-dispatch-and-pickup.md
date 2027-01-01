---
brief: assay:assay:milestone-support:10
title: "Enforce milestone capabilities at dispatch and pickup"
why: "A correct graph is not enough if the dispatcher or resumed worker executes a stale or unsupported work packet."
wave: 6
depends: ["milestone-support/07", "milestone-support/08", "milestone-support/09"]
unblocks: ["milestone-support/14"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: db2d526f-c30d-4771-b889-54213ce9482b
authored: 2026-10-22 by assay-worker-app[bot]
exec-tier: strong
exec-tier-why: Cross-module identity, version, evidence and compatibility behavior must agree at independent boundaries.
domain: complicated
outcome: none
gate-why: "Changes worker start/resume admission; stale readiness or unknown capabilities must not launch unsupported work with possible irreversible effects."
decision-trigger: spec
design: DR-milestone-support-10
decision-issue: 8432
ruling: "https://github.com/medici-finance/assay/issues/8432#issuecomment-7440635840"
sources:
  - docs/streams/milestone-support/README.md
  - spec/milestone-v1.md
  - spec/stream-v1.md
  - spec/brief-v1.md
  - docs/library-first.md
  - "freshness-checked 2026-10-22 @ a631d47ea71b3270ab33ba08af47d3dde8c9e7d5"
consumers:
  - "tools/desk/cmd/deskdispatch/: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "tools/desk/cmd/deskboard/admission.go: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "tools/desk/internal/deskkit/admission.go: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "tools/desk/internal/loopengine/: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "tools/desk/internal/dispatchkit/: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "plugins/assay/skills/worker-desk/SKILL.md: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "plugins/assay/skills/the-desk/SKILL.md: follow-up milestone-support/10 (this delivery; replace with fixed-here in implementation)"
  - "docs/streams/milestone-support/brief-14-qualify-the-two-binary-rollout-and-prepare-release-adoption.md: follow-up milestone-support/14 (consumes this delivery; exact runtime readers enumerated at pickup)"
files:
    - tools/desk/cmd/deskdispatch/
    - tools/desk/cmd/deskboard/admission.go
    - tools/desk/internal/deskkit/admission.go
    - tools/desk/internal/loopengine/
    - tools/desk/internal/dispatchkit/
    - plugins/assay/skills/worker-desk/SKILL.md
    - plugins/assay/skills/the-desk/SKILL.md
    - changelog/milestone-support-10.md
    - statusgen/testdata/milestone-support/10-mutations.json
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && milestone_verify_out=$(mktemp "${TMPDIR:-/tmp}/milestone-verify.XXXXXX") && trap ''rm -f "$milestone_verify_out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMilestoneDispatch$'' ./cmd/deskdispatch/... > "$milestone_verify_out" && grep -q -- ''--- PASS: TestMilestoneDispatch '' "$milestone_verify_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and named PASS; actual packet/claim/start path launches only eligible compatible work; missing capability, changed revision or parked source records zero claims/starts.
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && milestone_verify_out=$(mktemp "${TMPDIR:-/tmp}/milestone-verify.XXXXXX") && trap ''rm -f "$milestone_verify_out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestMilestonePickupRecheck$'' ./internal/deskkit/... > "$milestone_verify_out" && grep -q -- ''--- PASS: TestMilestonePickupRecheck '' "$milestone_verify_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and named PASS; resume/pickup catches changed acceptance/version after queue read; bypassing the outer selector still leaves the admission check effective.
---

# Brief 10 — Enforce milestone capabilities at dispatch and pickup

## Context

files: `tools/desk/cmd/deskdispatch/`, `tools/desk/cmd/deskboard/admission.go`, `tools/desk/internal/deskkit/admission.go`, `tools/desk/internal/loopengine/`, `tools/desk/internal/dispatchkit/` (planned), `plugins/assay/skills/worker-desk/SKILL.md`, `plugins/assay/skills/the-desk/SKILL.md`, `changelog/milestone-support-10.md` (planned), `statusgen/testdata/milestone-support/10-mutations.json` (planned) — New paths and tests are planned implementation deliverables, not current artifacts.

facts:
- Source baseline: merged main `a631d47ea71b3270ab33ba08af47d3dde8c9e7d5`, inspected 22 October 2026.
- Existing reference owners: `statusgen/contexthandoff/ids.go`, `statusgen/briefv2.go` and `tools/desk/internal/deskkit/trailer.go` currently implement different legacy grammars; do not erase those boundary contracts.
- Module boundary: `statusgen` and `tools/desk` are separate Go modules. Public `statusgen/workref` and `statusgen/readercaps` are planned; neither exists at this baseline. `tools/desk/internal` is not importable by statusgen.
- Support baseline: brief schemas v1-v3 are advertised; milestone, prefixed-reference and negotiated reader-capability support is not advertised. The installed plugin or a permissive YAML parser is not evidence of support.
- Availability: `statusgen/evaluation`, `statusgen/domain`, `statusgen/contexthandoff`, `statusgen/streamview` and `loopadmin` exist; the root `workflow` store/controller module does not. Preserve its future integration obligations without inventing a working store.

layering: deskdispatch and worker admission owns this slice. Use in-process public Go library calls for shared parsing, reference resolution and capability assessment. No new binary, daemon or subprocess-RPC seam; host adapters own filesystem, transport, authentication and effects. Existing online forge reads remain behind their current authorized deskread boundary. Task and Verify exercise the actual consumer seam.

design-fit:
  owner: "deskdispatch and worker admission"
  contract: S-eligibility
  retires: ["duplicated interpretation or implicit state inference at the named existing consumer boundary"]
  weight: "New binaries 0; new services 0; required pure API/schema/fixture changes only. Measure actual rule/flag/refusal deltas at implementation review; no current weight reduction is claimed."
  why-add: "Reuse the existing semantic owner and public module. This records a missing shared meaning; moving it into a helper process or copying another parser would add authority or drift without benefit."

single-point-of-failure: incorrect shared identity or capability interpretation; retain independent current-subject, authority and consumer checks and plant faults with the outer check bypassed where Verify names that boundary.

## Read first

- [Implementation scope and consumer census](README.md#implementation-scope).
- [Milestone contract](../../../spec/milestone-v1.md).
- [Brief contract and compatibility](../../../spec/brief-v1.md).
- [Stream contract](../../../spec/stream-v1.md).
- [Library-first direction](../../library-first.md).
- [Existing semantic owners](../../contracts.md).
- [Dependency waves and adoption holds](README.md).

## Ground rules

- Own isolated branch and draft implementation PR. Do not merge, flip status/spec/stream/PR readiness, dispatch work, cut a tag, change installed pins or contact a cluster.
- Scope approval and stream activation take effect on the maintainer's merge of PR #4182; this brief has no completion evidence. A non-implementer owns post-merge verification; never fill Evidence from authorship or a fixture expectation.
- Refresh main, active claims/PRs, module imports, source contracts and consumer inventory at pickup. Record brief/source revisions, actual public API availability, coverage/unknowns and continue/adapt/hold in the implementation handoff. No obsolete active claim is overwritten.
- Preserve existing credentials, independent human/risk gates, UUIDs, archived evidence and exact-subject meanings. No ambient-auth fallback or automatic bulk migration.
- Shared resolution and capability assessment MUST be direct library calls, not subprocess calls to statusgen, desk-tools or a new helper executable. External I/O remains in existing adapters.

## Human decision

Before changing the governed boundary, present the concrete implementation/design through the existing decision mechanism. Confirm the preserved actor, subject, revocation and effect-admission rules. Options: accept the bounded implementation; request corrections; hold. No answer supplies no approval. Do not infer this ruling from the planning request.

Default if no answer: none — blocks until answered

## Task

1. Consume the canonical eligibility output and readercaps assessment at selection and immediately before claim/start/resume. Bind packet source revisions and required capability/brief versions; re-read current holds at the existing admission boundary so a stale eligible snapshot cannot authorize launch.
2. Keep requirement failure before claim or execution; absent/unknown peer support, changed revision, missing acceptance and parked streams hold explicitly. An unrelated final-only prerequisite does not block independent contributors. A milestone remains an outcome, never a worker task.
3. Update dispatcher packets and existing worker/coordinator procedures to consume reader results rather than independently parse the milestone graph. Preserve role identity, capacity, claim generation, human gates and no-ambient-auth behavior. All tests use fake transports; no live dispatch or role-loop activation occurs.

## Interface and completion contract

Consume only delivered prerequisite APIs at reviewed revisions. Shared core functions accept explicit values and return typed results; they do not fetch, claim, approve, launch or mutate the environment. Unknown coverage and unsupported required semantics remain explicit. Update affected canonical docs and the per-delivery changelog. Enumerate newly discovered readers with fixed-here/follow-up/out-of-scope dispositions before changing shared values. No new stateful store, task queue or acceptance authority is introduced.

## Verify

The following named tests, fixtures and executable mutation maps are FUTURE DELIVERABLES. They are not authoring-time results. Each test must exercise the production entrypoint/API named in Task and fail under its stated wrong-but-plausible mutation. A named PASS guard prevents an absent `-run` target from appearing green. Record concrete mutation commands in this brief's declared mutation manifest; no test may prove completion by file existence alone.


## Pre-mortem and dispatch check

The wrong-but-plausible delivery is the mutation named in each Verify row. Each must turn that production-path test red and the correct implementation green; do not merely inspect imports or fixture shapes. The facts, public-module visibility, derived waves, risk answers, sizing and consumers were inspected while authoring. API adequacy, completeness of the reader census and human acceptance remain review obligations. Implementation pickup rechecks them.

## Evidence

<!-- Empty by design. Independent verifier records actual commit, environment, command/exit, named test and mutation result, coverage/unknowns and evidence location. -->

## Review

Gate: human, derived from the declared risks. Independent review checks compatibility and consumer-flow evidence. No reviewer/worker stamp, release permission or acceptance receipt is created by this authoring change.

## Proposed milestone dispatch and pickup admission — ruled as DR-milestone-support-10

**Ruled. This appendix claims no implementation, no Task or Verify change, no Evidence and
no lifecycle credit.** The driver accepted this proposal as reviewed in PR #8434 at
`95289b7ee96eaa0da7933dacc020d1d7c61c7554`: option 1 with eligibility source A
(https://github.com/medici-finance/assay/issues/8432#issuecomment-7440635840), and option
(b) for Q1 (https://github.com/medici-finance/assay/issues/8432#issuecomment-7539089337).
Q2 does not apply under source A, and Q3 needed no answer. The ruling is transcribed in
[DR-milestone-support-10](../decisions/DR-milestone-support-10.md), which this brief cites
through `design:`. The text below is the proposal as ruled, kept unchanged, so its open
questions and its "Exact ruling needed" paragraph describe the state before the ruling.
Nothing here changes dispatch, claim, pickup or resume behavior, a reader capability, or a
worker or coordinator procedure until the implementation PR lands.

### Architecture pickup and source coverage

Manual bootstrap at source commit `76a42880d7402753e595157fde2d17fc79b3b292`, brief
`assay:assay:milestone-support:10`, authored revision 1. All three dependencies are on
main with status `implemented`: /07 (readiness), /08 (trailers and claims) and /09
(subjects and rulings). The authoring baseline said that public `statusgen/workref` and
`statusgen/readercaps` did not exist. Both exist now, and this design consumes them. The
table lists the source contracts that were inspected. None of them is a new approval.

| Source | What the design relies on |
|---|---|
| `statusgen/evaluation` (`EvaluateReadiness`, `ReadinessResult`, `Eligibility`, `EdgeVerdict`) | The canonical S-eligibility result. Each brief carries a verdict (`eligible`, `held`, `eligible-with-notice`) with typed holds. A start gate is satisfied only when the milestone is `supported` and accepted for the exact subject. `blocked` or a cycle makes it `unsatisfied`. Anything else is `could-not-check`. Start gates come only from the brief's own `requires-milestones`. A milestone's own prerequisites are never copied onto its contributors. Nil `Milestones` keeps the legacy projection. |
| `statusgen/readercaps` (`Assess`, `Requirements`, `Observation`, `Result`) and `readercaps/tree` (`Check`) | The pure peer assessment, with results `supported`, `unsupported` or `could-not-check`. `tree.Check` reads the requirements that stream indexes and briefs declare. |
| `statusgen/workref` (`Subject`, `SameSubject`, `BriefSubject`) | The exact-subject comparison from /09. Revision zero never equals a positive revision, and a milestone subject never equals a brief subject. |
| `tools/desk/internal/deskkit/workselection.go` (`BriefSubject`, `WorkSelection.Validate`, `CheckWorkOperation`, `EncodeClaimSubject`) | The /08 selection and claim subject. `Validate` already repeats its check at the effect boundary. `CheckWorkOperation` refuses negotiated work when a peer lacks `brief-v4` or `qualified-brief-subject-v1`, and reports it as unverifiable when the peer cannot be read. |
| `tools/desk/internal/deskkit/briefschemagate.go` (`ReaderCapabilities`, `RefuseIfTreeV2BelowV1`) | The desk advertisement lists only `syntax` and `preflight`. `milestone-v1` is not advertised. deskboard, deskclaim, deskevidence and deskpr call the tree gate. deskdispatch does not. |
| `tools/desk/cmd/deskdispatch` (`dispatch`, `validateCallerPreconditions`, `pickupAdmit`, `resolveResume`, `briefDecisionHold`, `admitAndClaim`) | The order today is: caller preconditions and the exec-tier refusal, which run on a dry run too; then the context pickup recheck, which holds or refuses before any claim; then resume resolution; then the dry-run return; then the decision hold; then the repair-admission lease and the item claim; then worktree creation and launch. deskdispatch also dispatches non-brief work: issue-only items, and review and verifier kits. Its existing brief gates skip that work (`briefDecisionHold` returns early unless the kit is `worker`, and `readBriefAdmission` reports no brief when `--brief` is empty). |
| `tools/desk/internal/loopengine/claim.go` (`Claim`), `engine.go` (`Item`) | The loop claim already refuses negotiated work without a selected durable subject. Missing or unreachable work evidence fails closed. Loop items include non-brief work, for example `issue-841`; `Item.BriefPath` is set only when the item is brief-shaped. |
| `tools/desk/cmd/deskboard/admission.go` (`applyBriefAdmission`) | The board-side exec-tier and decision filters. Held rows stay visible with a typed reason. |
| `statusgen` package `main` (stream loading, milestone record loading, acceptance reads, `--eligibility --json`) | The only host adapter that builds `EligibilityInput` from a tree. It is not importable. Its JSON output carries no source revision and no brief version. |

Two facts decide the shape of the design. First, `milestone-v1` is unadvertised, so on
main every opted-in stream's records stay unread and every milestone start requirement
is `could-not-check`. The design therefore holds opted-in work. Work that is not
brief-shaped never reaches the check (design item 1, scope), so issue-only, review and
verifier dispatches and non-brief loop items are unchanged. Legacy brief work, as defined
in design item 2, leaves the check before any rule that needs the eligibility source, so
its dispatch and pickup are unchanged; the one narrowing is that an unreadable stream
index or brief is not evidence of legacy work and holds. The design cannot be exercised
end to end on a live tree until /14. Second, the
canonical eligibility host adapter is in an unimportable package, so deskdispatch can
reach the canonical result only through a supplied output or a moved adapter.
Re-deriving the milestone graph inside desk-tools is the duplication the brief forbids.

### Bounded design to rule on

The design adds one pure decision function and binds it at the boundaries that exist
today. It adds no binary, daemon, subprocess seam, store, queue or acceptance authority.

1. **One pure admission decision.** `tools/desk/internal/deskkit` gains
   `MilestoneAdmission(bound MilestoneBinding, current MilestoneObservation)
   MilestoneVerdict`. `MilestoneBinding` is what the selection saw: the deskkit
   `BriefSubject` (UUID, version, repository, commit, path), the work class (below), the
   declared `readercaps.Requirements` for the start operation, and the start-gate refs.
   `MilestoneObservation` is a fresh read of the same things, plus the current
   `evaluation.Eligibility` and start-gate verdicts for that brief, the
   `readercaps.Result` for each participating peer, and the stream or brief lifecycle
   state. The verdict is `admit`, `hold` or `refuse`, with a reason from a closed list.
   The function reads nothing, claims nothing and launches nothing.

   **Scope: brief-shaped work only.** The check applies only to work that names a work
   file: a worker-kit dispatch, fresh or resumed, that passes `--brief`; a loop item with
   a non-empty `BriefPath`; and a deskboard brief row. The host adapter builds a binding
   only for that work. Every other item never calls the function and proceeds exactly as
   it does today. That covers an issue-only worker dispatch with no `--brief`, review and
   verifier kit dispatches, a loop item whose `BriefPath` is empty (for example
   `issue-841`), and a board row that is not a brief. This is the same scope the existing
   brief gates in deskdispatch already use. The named work file can be a milestone record
   instead of a brief. A milestone record is identified by its own `milestone-v1` record
   schema, its subject kind is then `milestone`, and rule 1 refuses it. Any other named
   file is treated as a brief, as the existing brief gates treat it.

   **Work class.** The host adapter classifies the selected brief from two local reads
   it can make without the eligibility source: the stream README's top-level
   `reader-requirements` envelope, and the brief's own frontmatter. The brief is
   *legacy* when the envelope lists no operation requiring `milestone-v1` (the opt-in
   rule in `spec/milestone-v1.md`) and the brief declares no `requires-milestones`. It
   is *opted-in* when either is present. When either file cannot be read, the class is
   *unknown*. Legacy classification never needs the eligibility source, a receipt or a
   peer assessment.

   **Subject comparison.** The deskkit `BriefSubject` is converted to a
   `workref.Subject` with `workref.BriefSubject(<brief id>, <frontmatter version>, ...)`,
   which gives logical key, kind `brief` and revision. `workref.SameSubject` compares
   those three fields only. The repository is compared separately, by equality. The
   commit and path are recorded in the binding and the packet for audit, and neither
   side compares them. So a commit to main that leaves the brief's identity and version
   unchanged never holds work. A change to start-gate acceptance or to reader support is
   caught by the fresh verdicts in the observation, not by a commit comparison. This is
   how the design reads Task 1's "bind packet source revisions": the source commit is
   bound into the binding and the packet, and the revision that can hold work is the
   brief's subject revision. If the ruling wants the tree commit compared as well, it can
   say so as a correction under option 2. Opted-in work would then hold on every commit
   to main between selection and claim or pickup.
2. **The decision rules, applied in order.** The first rule that matches decides. They
   apply only to brief-shaped work (item 1, scope); non-brief work never reaches them.
   1. The subject is a milestone: `refuse milestone-not-a-task`. A milestone is an
      outcome, never a worker task. This rule refuses only milestone subjects. It never
      refuses an issue, a review or verifier kit, or a non-brief loop item, because none
      of those reaches the function.
   2. The bound or current class is *unknown*: `hold capability-unknown`. An unreadable
      stream index or brief is not evidence of legacy work. This is the only case in
      which this check holds a brief that would otherwise be legacy.
   3. The bound and current class are both *legacy*: `admit` from this check. Every
      legacy check still runs exactly as it does today, including the decision hold and
      `CheckWorkOperation`. No later rule is reached, so legacy work never needs the
      eligibility source, never holds on a missing source or receipt, never holds on a
      revision change of its own or of the tree, and never gains a parked or paused
      hold that deskdispatch does not apply today.
   4. Any peer assessment is `unsupported`: `refuse capability-unsupported`. This is a
      requirement failure, so the work stops before the claim.
   5. Any peer assessment is `could-not-check`, or the observation is missing:
      `hold capability-unknown`. Unknown support fails closed.
   6. `workref.SameSubject` is false between bound and current, or the repository
      differs: `hold revision-changed`. Commit and path are not compared (item 1).
   7. The stream or brief is paused, parked or otherwise not in a dispatchable status:
      `hold stream-parked`. This applies to opted-in work only. Extending a parked or
      paused hold to legacy dispatch is not proposed here.
   8. A start gate is `unsatisfied` or `could-not-check`, which covers outstanding,
      revoked, superseded and unknown acceptance: `hold acceptance-missing`, naming the
      milestone ref.
   9. Otherwise the result is `admit`. The function never reads a milestone's own
      `requires-milestones`, so a final-only prerequisite on an unrelated milestone never
      blocks an independent contributor.

   A class that moves from legacy to opted-in between selection and claim fails rule 3
   and continues to rule 4, so a stream that opts in after the queue read is checked as
   opted-in work.
3. **Eligibility source: the open fork, with a recommendation.**
   - **(A) Recommended: move the host adapter into an importable package.** Move the
     tree-to-`EligibilityInput` assembly (stream loading, milestone records, acceptance,
     start gates) out of statusgen `main` into a public statusgen package. statusgen
     `main` and deskdispatch then call the same function in process, so there is one
     adapter. This is the in-process library call the layering line asks for. It is the
     larger change. statusgen output stays byte-identical, and a guarded test proves it.
   - **(B) Supplied receipt.** `statusgen --eligibility --json` gains the source commit
     and per-brief subject version. deskdispatch takes that output through an explicit
     flag, as `--context-receipt` works today. The change is smaller, but it adds a file
     contract and a flag. deskdispatch never runs statusgen itself, because the ground
     rules forbid a subprocess seam, so every fresh observation needs a receipt that the
     caller produced. Before using a receipt, deskdispatch and the pickup path check it
     against the tree they read: the receipt's source commit must equal the commit of
     that tree, and its subject version for the brief must equal the version in the
     brief's frontmatter. Any mismatch is `hold revision-changed`. This rejects a stale
     receipt. It cannot detect a receipt whose verdicts were edited while its commit and
     version were left intact, because checking the verdicts would mean re-deriving
     them. Under B the eligibility verdicts are therefore trusted from the caller. Under
     B, opted-in work also holds when main moves between the receipt and the claim,
     until the caller supplies a fresh receipt. Neither cost applies to option A, and
     neither applies to legacy work under either option, because rule 3 admits legacy
     work before any receipt is read.
   - Under either option, an absent or unreadable source for opted-in work is
     `hold capability-unknown`, never `admit`.
4. **Where the decision runs.**
   - *Selection.* `deskboard` `applyBriefAdmission` gains a `HeldByMilestone` filter
     that calls the same function on brief rows only. Held rows stay visible with their
     reason. Rows that are not briefs pass the filter unchanged. It filters only and
     claims nothing.
   - *Immediately before claim, start and resume.* deskdispatch gains `milestoneAdmit`.
     It runs only for a worker-kit dispatch that passes `--brief`, the same guard the
     existing brief gates use; an issue-only dispatch and every review or verifier kit
     dispatch skip it and behave as they do today. It runs once after `pickupAdmit`, so a dry run reports the verdict, and again with a
     fresh observation right before `admitAndClaim`. A `hold` prints `dispatch HELD on
     milestone admission`, records zero claims and zero starts, and exits with the
     existing hold code. A `refuse` uses the existing refusal path. The resume path
     (`--pr`) does the same re-read. The decision hold and the exec-tier refusal are
     untouched.
   - *Pickup without the selector.* `loopengine.Config` gains an admission hook. When
     it is set, `Claim` calls it before `Acquire` for an item with a non-empty
     `BriefPath`. An item with an empty `BriefPath` is never passed to the hook and is
     claimed as it is today. A hook error is unverifiable and
     claims nothing. What `Claim` does when the hook is not set is open question Q1
     below. The worker's pickup path calls the same deskkit function on the packet's
     binding, so a caller that skips deskboard and deskdispatch still meets the check.
5. **Packets and procedures.** The worker packet for a brief-shaped dispatch gains a
   "Milestone admission" section with the bound subject, work class, required capabilities and verdict. It tells
   the worker that pickup re-runs the deskkit check. Packets for non-brief work do not
   change. The worker never parses the
   milestone graph. The worker-desk and the-desk SKILL procedures gain three rules: never
   hand-dispatch a milestone-held row; take the held reason from deskdispatch or
   deskboard output; never assign a milestone as a worker task. Role identity, capacity,
   claim generation, human gates and the no-ambient-auth rule are unchanged.
6. **`tools/desk/internal/dispatchkit/`.** The brief plans this package, but the design
   does not create it. The decision function lives in deskkit beside `WorkSelection`,
   where the Verify row 2 test runs, and the deskdispatch binding is a thin file in
   `tools/desk/cmd/deskdispatch/`. A ruling can ask for the package instead.

### Preserved actor, subject, revocation and effect-admission rules

- **Actor.** No identity, App or role gains authority. Dispatch still runs as the same
  role, under the same claim generation, capacity and human-gate checks. The decision
  hold keeps its current fail-open read. That read is existing behavior: this proposal
  neither decides nor changes it, and accepting option 1 does not ratify it. The
  milestone check is separate and fails closed. No bot or App comment can satisfy a
  milestone acceptance.
- **Subject.** For opted-in brief work (rules 4 to 9), admission binds the exact brief
  subject that the selection read, converts
  it to a `workref.Subject` and compares it with `workref.SameSubject`, plus repository
  equality (design item 1). A missing revision never matches a requested one, and a
  milestone subject never matches a brief subject. A normalized legacy id never stands in
  for a typed, revisioned subject.
- **Revocation.** For opted-in brief work, outstanding, revoked, superseded or unknown
  acceptance never satisfies a start gate. The observation is re-read immediately before
  the claim and at pickup, so a revocation or version change after the queue read holds
  the work. A stale snapshot never authorizes a launch. Legacy brief work and non-brief
  work have no milestone start gate, so this rule does not reach them; their existing
  checks are unchanged.
- **Effect admission.** The check can only subtract: it turns `admit` into `hold` or
  `refuse`, and never admits work that another gate holds. It does not advertise
  `milestone-v1`, accept an outcome or create an acceptance receipt. It does not consult
  the agentic admission evaluator in `tools/desk/internal/deskkit/admission.go`, which stays inactive behind
  its own human gate.

### Acceptance cases for implementation

All cases use fake transports, fake forge reads and in-memory trees. None performs a
live dispatch or activates a role loop.

| Verify test | Case | Mutation that must turn it red |
|---|---|---|
| `TestMilestoneDispatch` | Legacy brief, no start gates, through the real dispatch entrypoint, with no eligibility source or receipt supplied: one claim, one start. | The legacy rule (rule 3) is moved after the source-dependent rules, so a missing source holds legacy work. |
| `TestMilestoneDispatch` | Legacy brief in a stream that deskboard shows as parked: the milestone check admits it, and dispatch behaves as it does on main. | The parked hold (rule 7) is applied to legacy work. |
| `TestMilestoneDispatch` | Stream README cannot be read: hold `capability-unknown`, zero claims. | An unreadable envelope is classified as legacy. |
| `TestMilestoneDispatch` | Stream opts in between selection and claim: the brief is checked as opted-in work and holds, zero claims. | The bound class is used instead of the current class. |
| `TestMilestoneDispatch` | Start gate accepted for the exact subject: one claim, one start. | Positive control. |
| `TestMilestoneDispatch` | Peer assessment `could-not-check`: hold, zero claims, zero starts. | `could-not-check` is treated as `supported`. |
| `TestMilestoneDispatch` | Peer assessment `unsupported`: refusal before the claim. | The refusal runs after the claim acquire. |
| `TestMilestoneDispatch` | Opted-in brief version changes between selection and claim: hold, zero claims. | The pre-claim re-read reuses the selection snapshot. |
| `TestMilestoneDispatch` | Opted-in brief, with an unrelated commit to main between selection and claim and the brief version unchanged (option A): admitted. | The whole-tree commit is compared. |
| `TestMilestoneDispatch` | Paused or parked opted-in stream: hold, zero claims. | The lifecycle hold is dropped from the observation. |
| `TestMilestoneDispatch` | An unrelated milestone's final-only prerequisite is unaccepted, and the contributor has no start gate on it: admitted. | The milestone's own `requires-milestones` is copied onto contributors. |
| `TestMilestoneDispatch` | The selected reference is a milestone: refused, zero claims. | Milestone refs pass the subject-kind check. |
| `TestMilestoneDispatch` | Issue-only worker dispatch with no `--brief`: the milestone check is not called, and the dispatch claims and starts as it does on main. | `milestoneAdmit` runs for every dispatch, so rule 1 refuses non-brief work. |
| `TestMilestoneDispatch` | Review-kit and verifier-kit dispatches: the milestone check is not called, and each dispatch behaves as it does on main. | The kit guard is dropped from `milestoneAdmit`. |
| `TestMilestonePickupRecheck` | Pickup and loop claim called directly, with no deskboard or deskdispatch. Acceptance revoked after the queue read: hold, zero claims. | The pickup check returns the bound verdict instead of re-reading. |
| `TestMilestonePickupRecheck` | Same bypass; brief version bumped after the queue read: hold. | Revision zero is treated as matching a positive revision. |
| `TestMilestonePickupRecheck` | Same bypass; the admission hook errors: unverifiable, zero claims. | A hook error is treated as admit. |
| `TestMilestonePickupRecheck` | Same bypass; legacy brief with no start gates and no eligibility source: admitted, one claim. | The legacy rule is moved after the source-dependent rules at pickup. |
| `TestMilestonePickupRecheck` | Same bypass; unrelated commit to main after the queue read, brief version unchanged (option A): not held. | The pickup check compares the packet's commit with the worktree commit. |
| `TestMilestonePickupRecheck` | Same bypass, hook set; a loop item with an empty `BriefPath` (an `issue-841`-style item): the hook is not called, one claim. | `Claim` passes every item to the hook, so a non-brief item is refused or held. |
| `TestMilestonePickupRecheck` | Same bypass; no admission hook configured, opted-in item. Expected result depends on Q1: (a) no milestone check, and the case records that gap; (b) the loop refuses to start; (c) hold, zero claims. | Under Q1 (b) or (c): an unset hook admits opted-in work. Under (a) there is no mutation, because the gap is the ruled behavior. |

The mutations go into `statusgen/testdata/milestone-support/10-mutations.json` with
concrete commands, as the earlier briefs' manifests do.

### Consumer census and transition

| Consumer | Proposed disposition |
|---|---|
| `tools/desk/cmd/deskdispatch/` | fixed-here: `milestoneAdmit` after pickup and right before the claim, the resume re-read, and the packet section, all for worker-kit dispatches with `--brief` only. |
| `tools/desk/cmd/deskboard/admission.go` | fixed-here: the `HeldByMilestone` selection filter, on brief rows only. |
| `tools/desk/internal/deskkit/` (new `milestoneadmission.go`) | fixed-here: the pure decision function and the pickup re-check. |
| `tools/desk/internal/deskkit/admission.go` | out-of-scope: the agentic admission evaluator. Its own text says dispatch does not consult it and that it activates behind a separate human gate. Milestone admission does not feed it. |
| `tools/desk/internal/loopengine/` | fixed-here: the admission hook in `Claim`, called for items with a `BriefPath` only; its behavior when unset follows Q1. |
| `tools/desk/internal/dispatchkit/` | not created (design item 6), unless the ruling asks for it. |
| `plugins/assay/skills/worker-desk/SKILL.md`, `plugins/assay/skills/the-desk/SKILL.md` | fixed-here: consume the reader verdict, never hand-dispatch a held row, never task a milestone. |
| statusgen eligibility host adapter | fixed-here under either option: moved to a public package with output unchanged (A), or the JSON output gains source commit and subject version (B). |
| `docs/streams/milestone-support/brief-14-qualify-the-two-binary-rollout-and-prepare-release-adoption.md` | follow-up milestone-support/14: advertising `milestone-v1` and the two-binary rollout. |

### Decision block

**Owner:** the maintainer authorized by the existing /10 decision issue. This gate
approves how /10 will be implemented. It does not accept any milestone outcome and does
not advertise any capability.

1. **Accept the bounded implementation with eligibility source A (recommended).** This
   authorizes the pure deskkit decision function and its closed reasons; the pre-claim,
   resume and pickup re-reads; the board filter; the packet section and procedure
   edits; moving the statusgen host adapter into an importable package; the work-class
   rule that admits legacy work before any source-dependent rule; the scope that limits
   the check to brief-shaped work; and the actor, subject, revocation and
   effect-admission rules above. This appendix does not edit Task or Verify, so option 1
   also accepts two narrowings of their wording. Task 2 and the Verify row 1 Expect say
   that a parked source holds with no qualification; under rule 7 the parked hold
   applies to opted-in brief work only. Task 1 says "selection and immediately before
   claim/start/resume" with no qualification; under the scope rule that applies to
   brief-shaped work only. To choose source B instead,
   reply "1 with source B". Option 1 also needs an answer to Q1, and to Q2 if source B
   is chosen.
2. **Request corrections.** Name the rule, call site, consumer or preserved rule to
   change. Implementation stays held until a revised proposal.
3. **Hold.** Leave /10 at `todo`, and say what evidence or ownership is needed before
   another proposal.

**Open questions only the ruling can settle.** This proposal does not answer them.

- **Q1. Loop claim with no admission hook.** Verify row 2 says that bypassing the outer
  selector must leave the check effective, but `loopengine.Claim` cannot tell opted-in
  work from legacy work without reading the tree. The choices are:
  (a) an unset hook adds no milestone check, so a loop that can claim opted-in work must
  configure the hook, and nothing enforces that;
  (b) a loop whose roots contain any opted-in stream, or any stream whose class is
  unknown, refuses to start without the hook, while loops over legacy-only roots are
  unchanged; because the whole loop does not start, its non-brief items (issue items,
  for example) are not claimed by that loop either;
  (c) `Claim` holds every brief-shaped item when no hook is set, which also changes
  legacy brief loops and so contradicts the legacy-unchanged rule; non-brief items are
  still claimed.
  The proposal leans toward (b), because it closes the gap and leaves legacy loops
  unchanged. Its cost is that a loop over opted-in roots stops for non-brief items too
  until the hook is configured. The ruling decides.
- **Q2. Receipt integrity under source B.** Under B, the eligibility verdicts in a
  receipt are trusted from the caller (design item 3). A stale receipt holds, but an
  edited one is not detected. If the ruling selects B, it should say whether that trust
  is acceptable or whether B needs an integrity mechanism, which this proposal does not
  design. Option A has no such receipt.
- **Q3. The decision hold's fail-open read.** This is existing behavior, listed under the
  preserved Actor rule only so that the list is complete. Accepting option 1 neither
  ratifies nor changes it. A ruling that wants to change it should say so as a
  correction under option 2.

Exact ruling needed: an unedited human comment on the existing decision issue that names
`milestone-support/10`, the proposal PR and its head, and `DR-milestone-support-10`,
selects one option, and states any corrections. The reserved record id is
`DR-milestone-support-10`. If the proposal is accepted, the ruling is transcribed into a
decision-v1 record with alternatives, consequences and a ruling link that can be
corroborated, and the brief cites it through its `design:` field before governed
implementation starts. Nothing in this proposal creates an approved DR, fills
`decided-by`, records Evidence or advances the lifecycle status.
