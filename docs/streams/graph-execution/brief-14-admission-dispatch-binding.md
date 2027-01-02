---
brief: assay:assay:graph-execution:14
title: Bind admission and graph eligibility at the dispatch boundary
why: A correct policy is ineffective if one dispatcher can bypass it or use a stale assessment. Every admitted attempt needs the same readiness decision and an enforceable runtime binding.
wave: 6
depends:
- graph-execution/01
- graph-execution/09
- graph-execution/13
- graph-execution/16
- graph-execution/30
- graph-execution/31
- graph-execution/33
unblocks:
- graph-execution/18
- graph-execution/21
- graph-execution/25
- performance-collection/09
effort: M
gate: human
risk:
  regulatory: no
  customer: no
  irreversible: yes
  sensitive-data: no
gate-why: Dispatch affects external writes; the owner confirms that the selected cohort cannot bypass admission or widen existing authority.
decision-trigger: spec
decision-issue: 10642
issues: []
schema: brief-v2
authored: 2026-09-19 by Codex (author-brief)
sources:
- docs/streams/graph-execution/work-input-amendment.md
- freshness-checked 2026-09-30 @ 8485778515c041fc87966902a14eb9d195492be3 (pending scope, not implementation)
- docs/streams/graph-execution/admission-assurance-spec.md
- freshness-checked 2026-09-18 @ 951ca784d100a7d201a28a34033da6709ec2ec8f
- docs/streams/graph-execution/task-workflow-program.md — execution routing amendment 2026-10-02
- freshness-checked 2026-10-02 @ 307fe16992caef53fa46c52622753dd400c7b42a
- docs/proposals/non-ci-architecture/23-runtime-contract-alignment.md — 2026-10-14 consumer amendment
exec-tier: strong
exec-tier-why: Cross-component contracts and independent failure controls must agree; the implementation requires design judgment.
domain: complicated
consumers:
- 'tools/desk/cmd/deskdispatch: fixed-here'
- 'tools/desk/internal/loopengine: fixed-here'
- 'operator clients: out-of-scope (consume records through their own authorized APIs)'
- 'workflow/controller: follow-up graph-execution/21'
version: 5
id: 00bb0ac0-ea54-437e-9274-629839c91ada
files:
    - tools/desk/internal/deskkit/graphadmission.go
    - tools/desk/internal/deskkit/graphadmission_test.go
    - tools/desk/internal/loopengine/
    - tools/desk/cmd/deskdispatch/
    - docs/enforcement-model.md
    - changelog/graph-execution-14-admission-dispatch-binding.md
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && GOWORK=off go test -count=1 -v -run "^TestGraphAdmission" ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: output includes PASS for TestGraphAdmission, with no [no tests to run] for its owning package
  - id: "2"
    class: ci
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test -count=1 -v -run "^TestGraphAdmissionDirectBypassDenied" ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: output includes PASS for TestGraphAdmissionDirectBypassDenied, with no [no tests to run] for its owning package
  - id: "3"
    class: ci
    tags: [flow]
    run: cd tools/desk && GOWORK=off go test -count=1 -v -run "^TestGraphAdmissionDispatchReceipt" ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: output includes PASS for TestGraphAdmissionDispatchReceipt, with no [no tests to run] for its owning package
  - id: "4"
    class: ci
    tags: [flow]
    run: '(cd tools/desk && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestGraphAdmissionDuplicateAndRetry.XXXXXX") && trap ''rm -f "$wi_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestGraphAdmissionDuplicateAndRetry$" ./... > "$wi_out" && grep -q -- "--- PASS: TestGraphAdmissionDuplicateAndRetry " "$wi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; duplicate same-state events launch once; a failed launch retries under a new attempt
  - id: "5"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && wi_out=$(mktemp "${TMPDIR:-/tmp}/assay-TestGraphAdmissionMovedHeadAtAcceptance.XXXXXX") && trap ''rm -f "$wi_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestGraphAdmissionMovedHeadAtAcceptance$" ./... > "$wi_out" && grep -q -- "--- PASS: TestGraphAdmissionMovedHeadAtAcceptance " "$wi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; head movement after launch prevents stale result acceptance at the lower boundary; mutation: bypass the acceptance-boundary head comparison — the named test must fail'
  - id: "6"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && routing_out=$(mktemp) && trap ''rm -f "$routing_out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestGraphAdmissionDeskProgramRace$" ./... > "$routing_out" && grep -q -- "--- PASS: TestGraphAdmissionDeskProgramRace " "$routing_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; concurrent desk/program claims permit one owner and one launch; direct stale invocation is denied; mutation: skip the claim-generation compare on the program path — the named test must fail'
  - id: "7"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestAdmissionContext$" ./internal/deskkit/ > "$out" && grep -F -- "--- PASS: TestAdmissionContext " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; expired or incomplete evaluation context holds, while a current authorized context permits the existing admission path; mutation: accept a cached eligibility flag'
  - id: "8"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestAdmissionDuty$" ./internal/deskkit/ > "$out" && grep -F -- "--- PASS: TestAdmissionDuty " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; same principal under different keys and uncorroborated caller provenance cannot satisfy independent evidence; mutation: compare only role labels'
  - id: "9"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run "^TestGraphAdmissionHumanFloorMerge$" ./internal/deskkit/ > "$out" && grep -F -- "--- PASS: TestGraphAdmissionHumanFloorMerge " "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'named PASS; an agent node `{kind: dispatch, target: merge-commit}` in a category that permits `dispatch`, fed to admission with the pattern lint and instance validator bypassed, is not admitted to the agent at any disposition (reason `human-floor:merge`), and a recorded decision does not authorize it; mutation: remove the floor-artifact derivation so the node''s operation is its effect kind `dispatch` — the named test must fail'
  - id: F2
    class: model
    target: 'Do checks 5, 6, 7, 8 and 9 catch the faults that their words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 5: mutation: bypass the acceptance-boundary head comparison — the named test must fail. Check 6: mutation: skip the claim-generation compare on the program path — the named test must fail. Check 7: mutation: accept a cached eligibility flag. Check 8: mutation: compare only role labels. Check 9: mutation: remove the floor-artifact derivation so the node''s operation is its effect kind `dispatch` — the named test must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 14 — Bind admission and graph eligibility at the dispatch boundary

## Context

files: `tools/desk/internal/deskkit/graphadmission.go` (planned), `tools/desk/internal/deskkit/graphadmission_test.go` (planned), `tools/desk/internal/loopengine/`, `tools/desk/cmd/deskdispatch/`, `docs/enforcement-model.md`, `changelog/graph-execution-14-admission-dispatch-binding.md` (planned)

facts: Use the existing executor and statusgen's own answers (`statusgen/board`: may it start; `statusgen/gate`: is it proven); do not create a second scheduler or evaluator. 16 supplies enforceable ownership/budget reservations; 09 supplies subject-bound instances.

single-point-of-failure: the new contract or policy alone cannot establish safe execution — independent boundary enforcement and independently read fixture/evidence results must still reject a bypass.

## Human decision

Decision-trigger: spec. What is being decided is the policy a cohort starts with when the binding is first turned on. The code and its tests ship either way, and they are inert: no command constructs the binding. Nothing is activated by this decision, and naming a first cohort is a later one.

Four values are open. Each has a value in the code that holds until somebody rules:

- **The lane that may launch.** Only `bounded-agent-work`. A composition can widen it to `supervised-agent`; every other disposition is refused as a launch lane.
- **A launch whose outcome is unknown.** It holds the work until the authority reconciles it. It is never retried by itself.
- **A result whose head moved.** It is not accepted. Its artifacts are kept and the work is queued to be judged again, which costs a new attempt.
- **Independence of principals.** A cohort must name a duty policy for each node's own duty. A node without one holds.

Why it matters: these values decide what an agent may start and land with nobody watching, and how much work stops when a source is down. Stricter values stop more work; looser ones let more through on older facts.

What was tried against them, each a named test that goes red when its check is taken out (`tools/desk/internal/deskkit/graphadmission-mutations.json`):

| Attempt | Answer |
|---|---|
| Act at the provider with an invented, altered or unlaunched receipt | refused |
| Launch from a claim that another owner has since taken | refused, on the desk path and the program path |
| Land a result after the head moved | not landed; kept for revalidation |
| Reuse an eligible answer after its time or access ran out, with the same sources | held, with the age of the source |
| Count two keys of one principal as two people | held |
| Merge under an effect called `dispatch` | refused at every lane as `human-floor:merge`, with a recorded decision too |

Options:

1. Adopt the four values above as the starting policy. A cohort may ask for the supervised lane when it is named. (Recommended.)
2. A stricter start: as option 1, and `supervised-agent` cannot be configured at all until a bounded cohort has run and been reviewed.
3. Rework: name the values to change, and they come back revised before any activation.

Default if no answer: none — blocks until answered.

Until it is answered no cohort may be configured. Schema and test work may proceed within the declared scope.

## Read first

- [Admission and assurance amendment](admission-assurance-spec.md).
- [Stream specification](spec.md) and the typed prerequisites above.

## Ground rules

- Work in an isolated branch and draft PR under repository rules; no merge, deployment or live infrastructure query.
- Stop at implemented; independent verification owns verified/done.
- Existing authority and human gates remain binding. Missing prerequisite evidence is could-not-check.
- Public fixtures use example-org and synthetic data; do not copy adopter evidence.

## Work-input amendment — 2026-09-30

Implement WI-1/WI-2/WI-3 in the existing opt-in cohort only. Resolve known facts once, project
09's contract into the role packet, and record a dispatch reason and input fingerprint.
Coalesce duplicate events/ticks under the existing claim authority; no actionable change
means no model call. A failed launch can retry as a new attempt without losing the work.
The deterministic parent owns waiting; productive task-agent continuity is allowed.

Recheck instance/acceptance/head before dispatch and before accepting a result. The latter
must be atomic or fenced at the authoritative transition, not a read followed by an
unconditional write. If it moved, preserve artifacts and queue revalidation; never carry a
stale PASS or replay an unknown effect. Preserve independent review/verification and the
per-role capability boundary. Prompt/context/model profiles are explicit inputs, not a
second scheduler or an automatic provider switch. Extend the declared graphadmission tests;
retain this brief's human activation gate.

## Task workflow amendment — 2026-10-02

Expose one callable admission/dispatch seam to existing desk callers and the new host. Assignment names a backend, work/node, fingerprint, lease and generation at the existing authority. Only the assigned backend launches; queue exclusion is not the security boundary. Recheck current assignment and capabilities at effect/result admission; no all-role broker.

Implement the named failure/flow case below in the declared test surface. This amendment does not record implementation evidence or authorize live activation.

## Public runtime context/provenance amendment — 2026-10-14

Use a complete evaluation context (`spec/evaluation-context-v1.md`, the format of /30) and /31's
corroborated accountable-principal/proof records before dispatch and at acceptance/effect
admission. The code of /30 left with the statusgen rebuild on 25 December 2026: whichever of this
brief and /19 comes first writes the reader and the validity check for that format in
`statusgen/domain`, and the other uses them. Keep statusgen's evaluators, and the
lease/incarnation and role controls. Obtain current time/access/ownership from trusted
composition; a cached eligible result or model-supplied actor cannot authorize work.
Expired bounds, changed membership/policy, incomplete context and missing independence
corroboration hold the affected action. Offline results are snapshot-bound advice.

Add `TestAdmissionContext` and `TestAdmissionDuty` to the planned graphadmission test
surface (the file is itself new in this brief): the former changes time/access without changing source hashes; the latter supplies
different keys for one responsible principal and bypasses the model-facing check to exercise
trusted provenance selection. Both must refuse the affected admission. Keep a permitted
positive case. No stronger custody claim or one-human waiver is added. Existing human
activation gate and historical Evidence remain unchanged.

## Human-floor amendment — 2026-10-26

graph-execution/33 makes the implementation pattern's `merge` node a `human` decision and leaves the
merge act itself with no verified control until this brief binds admission at dispatch. That layer is
owned here. Admission refuses by operation name, and an assessment's operations are supplied by the
caller (`AgenticAssessment.Operations`, `tools/desk/internal/deskkit/admission.go`). Today a node's
operation is its effect kind, so an agent node shaped `{kind: dispatch, target: merge-commit}` would
reach admission as `dispatch` and the human-floor refusal would never engage. This brief therefore
derives the admission operations of a node from its floor artifact, not from its effect kind or label:
any node output or effect target in graph-execution/33's closed floor-artifact list adds the matching
floor operation (`merge-commit` -> `merge`, `release` -> `release`, `deployment` -> `deploy`, the same
one-to-one list that brief fixes against `humanFloorOperations`), whatever the effect is declared as.
Add `TestGraphAdmissionHumanFloorMerge` (planned) to
`tools/desk/internal/deskkit/graphadmission_test.go` (planned). It feeds admission an agent node shaped
`{kind: dispatch, target: merge-commit}` in a category whose permitted operations include `dispatch`,
with the pattern lint and instance validator bypassed. It asserts the node is not admitted to the agent at any
disposition (reason `human-floor:merge`), and that a well-formed `decisions[]` record naming that merge
does not authorize the agent. Because the category permits `dispatch`, removing the derivation lets
the node through as a permitted `dispatch`; the unknown-operation path cannot mask that. Verify
row 9 holds it.
Scope: admission sees only the operations requested through dispatch or routed through this brief's
effect-admission recheck. A merge an agent performs out of band with a forge credential it holds is
bounded only by that credential's scope, which graph-execution/33 records as unverified.

## Task

1. Add an opt-in cohort binding that consumes the existing eligibility verdict plus 13 admission and 16 ownership/budget reservation before dispatch. CLI and loop callers use the same implementation; defaults remain current behavior outside the cohort.
2. Recheck stale subject, policy, stop/lease and revoked capability at consequential boundaries. Persist both prediction and policy references, not just the selected lane. A unavailable mandatory check holds and reports its source age.
3. Use a fake provider/effect boundary to prove direct invocation without admission is denied independently of the UI. Keep cross-Cell receive authorization independent. No new permission, production adapter or real environment operation is introduced.

## Interface contract

Instance → eligibility/admission → reservation → dispatch receipt uses one policy path and denies stale or bypassed calls.

Every shared consumer above must be reconciled against the implementing diff. Planned commands/tests below are deliverables, not claims that they already exist. Update the declared documentation and changelog with the implementation.

## Verify



The flow row must call production contract code across the seam; isolated serializers or a hand-built expected JSON are insufficient. Negative rows must prove a distinct lower boundary where applicable, not merely repeat the upper validator.

## Evidence

<!-- Independent verifier records command, exit, key output/digest, subject revision, environment and date. No implementation or execution evidence is asserted by this authoring change. -->

## Review

Review the assembled-packet fixture at the dispatch boundary: credential material must
remain excluded, and copied reporter text must not override the source trust-gate result.
Exercise missing and spoofed dispositions; neither may grant authority.

Gate: human. Confirm scope, consumer routing, negative-path independence and exact-subject evidence; a confidence score cannot enlarge permission.
