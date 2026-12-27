---
brief: assay:assay:desk-tools:47
title: "Resume interrupted Evidence landing through the existing sanctioned paths"
why: "A successful run can land Evidence and still leave its lifecycle transition unfinished. Repeating verification does not complete that write; an idempotent continuation must resume the remaining authorized effect."
wave: 4
depends: ["desk-tools/46"]
unblocks: ["desk-tools/51", "verification-handoff/02", "statusgen/35"]
effort: M
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: "Changes verification scheduling/landing behavior relied on by adopters; human review must confirm the preserved provenance and authority boundaries."
decision-trigger: start
issues: []
schema: brief-v2
authored: "2026-10-17 maintainer-directed verify-flow refresh"
sources:
  - "docs/proposals/fixed-delivery-verification/README.md — fixed-delivery completion amendment, 2026-10-27; planning only"
  - "freshness-checked 2026-10-27 @ 9a58a792c; existing PR 4579 and source/caller work map"
  - "docs/streams/desk-tools/README.md"
  - "freshness-checked 2026-10-17 @ 8f1206fe5eb4b4ab19f5f2f7266c515aa71f8eae"
exec-tier: strong
exec-tier-why: "Cross-component queue, input provenance and effect boundaries must agree; a subtle error can suppress needed verification or advance the wrong state."
domain: complicated
outcome: none
version: 3
id: c2ff642d-db3c-47d3-a49d-03b05fbb0dde
consumers:
  - "tools/desk/cmd/verifyloop/flow_47_test.go: follow-up desk-tools/47 (planned test contract)"
  - "tools/desk/cmd/deskevidence/flow_47_test.go: follow-up desk-tools/47 (planned test contract)"
  - "statusgen/flow_47_test.go: follow-up desk-tools/47 (planned test contract)"
  - "tools/desk/cmd/deskevidence/deskevidence.go: follow-up desk-tools/47 (this implementation brief)"
  - "tools/desk/cmd/deskevidence/flip.go: follow-up desk-tools/47 (this implementation brief)"
  - "tools/desk/cmd/verifyloop/land.go: follow-up desk-tools/47 (this implementation brief)"
  - "tools/desk/cmd/verifyloop/durable.go: follow-up desk-tools/47 (this implementation brief)"
  - "statusgen/verifyflip.go: follow-up desk-tools/47 (this implementation brief)"
  - "changelog/verify-continuation.md: follow-up desk-tools/47 (this implementation brief)"
files:
    - tools/desk/cmd/deskevidence/deskevidence.go
    - tools/desk/cmd/deskevidence/flip.go
    - tools/desk/cmd/verifyloop/land.go
    - tools/desk/cmd/verifyloop/durable.go
    - statusgen/verifyflip.go
    - changelog/verify-continuation.md
    - statusgen/flow_47_test.go
    - tools/desk/cmd/deskevidence/flow_47_test.go
    - tools/desk/cmd/verifyloop/flow_47_test.go
checks:
  - id: "1"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd tools/desk && go test ./cmd/verifyloop -run "^TestFlowResume$" -count=1 -v > "${TMPDIR:-/tmp}/flow-47-tools-desk-cmd-verifyloop.log" 2>&1 && grep -F -e "--- PASS: TestFlowResume " "${TMPDIR:-/tmp}/flow-47-tools-desk-cmd-verifyloop.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Cases: crash at each boundary, same-run retry is idempotent, uncertain write is reconciled, denied channel stops, branch profile does not touch main, risk/human cases remain Evidence-only'
  - id: "2"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd tools/desk && go test ./cmd/deskevidence -run "^TestFlowResume$" -count=1 -v > "${TMPDIR:-/tmp}/flow-47-tools-desk-cmd-deskevidence.log" 2>&1 && grep -F -e "--- PASS: TestFlowResume " "${TMPDIR:-/tmp}/flow-47-tools-desk-cmd-deskevidence.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Cases: crash at each boundary, same-run retry is idempotent, uncertain write is reconciled, denied channel stops, branch profile does not touch main, risk/human cases remain Evidence-only'
  - id: "3"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd statusgen && go test ./... -run "^TestFlowFlipBoundary$" -count=1 -v > "${TMPDIR:-/tmp}/flow-47-statusgen-allallall.log" 2>&1 && grep -F -e "--- PASS: TestFlowFlipBoundary " "${TMPDIR:-/tmp}/flow-47-statusgen-allallall.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Cases: strict PASS/provenance/sha/runner validation and all human/risk exclusions survive the continuation path'
  - id: "4"
    class: host
    tags: [flow, dereference]
    run: test -f tools/desk/cmd/verifyloop/flow_47_test.go && test -f tools/desk/cmd/deskevidence/flow_47_test.go && test -f statusgen/flow_47_test.go && git cat-file -e "$ASSAY_DELIVERY_SHA:docs/streams/desk-tools/brief-47-resume-interrupted-evidence-landing-through-the-existing-sanctioned-paths.md" && echo "follow-ups=$(git show "$ASSAY_DELIVERY_SHA:docs/streams/desk-tools/brief-47-resume-interrupted-evidence-landing-through-the-existing-sanctioned-paths.md" | grep -c -e '[:] follow-up ')" && statusgen --root . --consumers --brief desk-tools/47 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: 9 corroborated, 0 disproved, 0 unchecked\b'}
    text: exact delivering head/base, no deferred route, and all 9 consumer sites corroborated by the implementation diff. Zero unchecked residue; missing implementation, an empty diff or a routing-only authoring tree must not pass
  - id: "5"
    class: ci
    tags: [mutation, dereference]
    run: cd statusgen && GOWORK=off go test ./cli -run '^TestConsumers$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestConsumers \('}
    text: 'named PASS. Negative control: a consumer that is claimed as fixed here and exists, but is absent from the change, is disproved and the command exits 1; a claimed consumer that is in the change exits 0'
---

# Brief 47 — Resume interrupted Evidence landing through the existing sanctioned paths

## Context

files: tools/desk/cmd/deskevidence/deskevidence.go, tools/desk/cmd/deskevidence/flip.go, tools/desk/cmd/verifyloop/land.go, tools/desk/cmd/verifyloop/durable.go, statusgen/verifyflip.go, changelog/verify-continuation.md, statusgen/flow_47_test.go, tools/desk/cmd/deskevidence/flow_47_test.go, tools/desk/cmd/verifyloop/flow_47_test.go
facts:
- deskevidence flip and statusgen verifyflip already derive a model-only branch commit from strict accepted PASS provenance and reject human/risk-bearing transitions.
- The ordinary Evidence writer accepts one file per invocation. verifyloop defaults to a dry-run sink; the real main-writing sink remains activation-gated.
- desk-tools/30 already owns the separate verdict-transcription migration. This brief neither activates that lane nor retires the existing carve-out.

layering: Extend the existing classifier, receipt, Evidence, budget or admission owner named in Task. Keep policy evaluation pure and fixture-test external effects through the existing typed adapter; do not add a daemon or duplicate authority.

design-fit:
  owner: "existing statusgen/desk verification owners"
  contract: none — this extends the existing queue/receipt and tool contracts; no new semantic owner.
  retires: ["the stale assumption or duplicated state inference described in why"]
  weight: "No new binary or limiter. CLI/field additions are limited to the specified existing owners; implementation records actual flag/refusal/text deltas."
  why-add: "One resumable operation in the existing Evidence owner, with explicit receipts per effect and no additional authority."

single-point-of-failure: A stale or forged run could be reused. Run/input identity, existing independent acceptance/landing guards and end-to-end negative controls must each reject it independently.

## Human decision

Confirm that the reviewed implementation preserves the current human-only acceptance and source-provenance boundaries while providing the behavior described below. Approval of planning grants no workflow activation or additional write scope.

Options:
1. Approve the concrete implementation after independent verification.
2. Request corrections and keep the change pending.
3. Hold the change.

Default if no answer: none — blocks until answered.

Hold the change.

## Task

### Fixed-delivery completion amendment — 2026-10-27

This is a planning amendment under [fixed-delivery
verification](../../proposals/fixed-delivery-verification/README.md), not runtime implementation or
activation. Preserve the original Verify table and Evidence. The changed fixed-subject,
historical-subject and row-reuse policy waits for the precise existing authority decisions; an old
decision token grants none of these changes. Existing approved work retains its original contract.
At pickup, pin this brief/version, the controlling contracts, actual producer/consumer versions and
open PRs; adapt or hold only the affected slice. No new evaluator, record store, desk, tracer or
qualification stage is authorized.

**Owner: fixed-delivery continuation effects.** Consume /46's admitted accepted-run identity and
/37's truthful writers, including real dry-run behavior. Reconcile actual remote receipts through
the existing sanctioned operation; a stored PASS is not authority to bypass closure or a human gate.

- Preserve D/A/W when recording at E or retrying after H has advanced. Re-read landed Evidence,
  outcome and status effects; resume only the remaining authorized ones. Keep independently
  applicable row witnesses through context-only repair without rerunning the full table. An
  unresolved source/criteria/authority change holds its affected effect and proof. - Exercise
  existing `flow_47` package fixtures for crashes before/after each write, lost acknowledgments,
  duplicate events, exact-context later failure, same D at later E and a partial historical outcome
  landing. Dry-run emits no effect. Retain unresolved artifacts/receipts for handoff/02; a live or
  lost actor/home is recovered through existing custody/admission, never another identity or
  endpoint. - Keep the original human/risk exclusions, PR-only versus authorized main path and
  default dry-run sink. Completing this brief supplies a resumable existing operation, not
  autonomous activation. /35 uses it for historical continuation; /51 documents only supported
  released actions.

### Existing task obligations

1. Extend the existing Evidence tool/landing adapter with a persisted continuation keyed to the accepted run and its input identity. Re-read which effects actually landed before resuming; do not trust a local success printout or redo completed writes.
2. For PR-only repositories, use the existing derived model-only flip and draft-PR path. A main landing is available only under that repository’s existing explicit narrow authorization. Unknown profile or any refusal is a hold, never permission to switch identity, endpoint or write channel.
3. Keep gate:human, any risk yes, irreversible and human-stamp exclusions of verifyflip intact. Evidence-only work may land under its existing permission; it cannot turn into a model-authored Reviewed stamp or a human gate closure.
4. Exercise interruption before Evidence, after accepted Evidence, after local flip and after uncertain remote response. Resume must reconcile exact content/commit receipts, preserve accepted runner attribution, add no PROBLEM, and never enable gitDurable by default.
5. Record actual effect cost for capacity planning, with distinct completed/remaining/unknown effects. Preserve the existing publication, admission, append-only and before/after lint checks.

6. At implementation delivery, convert all 9 consumer entries that name this brief from `follow-up desk-tools/47` to `fixed-here`, preserving the exact sites and notes. These are deferred only in the authoring PR. Every owed path must occur in the delivering diff; a self-follow-up proves only that this brief exists. The consumer Verify row requires 9 corroborated, zero disproved and zero unchecked entries. Any proposed exclusion or reroute needs a reviewed brief amendment with its residual obligation, rather than silently lowering the count.

## Interface contract

One resumable operation in the existing Evidence owner, with explicit receipts per effect and no additional authority.

## Ground rules

- Isolated branch and draft PR; no merge, main push, workflow activation or live infrastructure query in this brief.
- Existing narrow landing permissions apply at runtime; a refusal stops the operation and never licenses another identity or channel.
- Do not rewrite old Evidence, invent a witness, close real gate cards or fabricate a human stamp.
- Stop at implementation; independent verification owns acceptance Evidence.

## Verify

New test names below are planned contracts. The named PASS assertion must fail if a selector runs no test. Run commands from the repository root.

Consumer-diff provenance: obtain the full immutable `DELIVERY_HEAD` and `DELIVERY_BASE` from this brief's actual delivering PR; the base is its reviewed merge-base, not whichever main happens to be current. Record both SHAs and the command output in Evidence. After merge, use the delivery merge's second parent as the head and the merge-base of its two parents as the base, as described in `docs/brief-rules.md`. Run the consumer row in a separate checkout at that exact head, with those variables set; never move an already admitted verifier home to satisfy it. An absent delivery binding or empty/unrelated diff is could-not-check, never acceptance. The literal coverage summary accounts for every entry; no unchecked residue is accepted by this authored contract.



## Evidence

<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no future implementation test executed. -->

## Failure map

- Wrong queue or stale PASS suppresses real work: shared fixture and second changed-input controls must fail.
- A human/risk item becomes model acceptance: the existing lower landing guard must refuse with the planner bypassed.
- A missing root, instrument, ledger or forge response becomes clean: the unknown-state matrix must fail that result.
- Source changes but an old consumer claims rollout complete: the adoption brief requires published paired versions and a local UAT receipt.

## Review

Gate: human. Check semantic classification, provenance and actual permission boundaries; a passing shape/presence check is insufficient.
