---
brief: assay:assay:desk-tools:46
title: "Reuse accepted verification inputs to stop repeated PASS dispatch"
why: "Failed and blocked receipts already avoid needless reruns. Successful work still needs a trustworthy input identity so an unchanged PASS can be continued instead of re-verified, while a changed deliverable is checked again."
wave: 3
depends: ["desk-tools/45"]
unblocks: ["desk-tools/47", "desk-tools/51", "verification-handoff/05"]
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
id: a178d182-a26e-4f77-b1eb-bb405edc5f6d
consumers:
  - "tools/desk/cmd/verifyloop/flow_46_test.go: follow-up desk-tools/46 (planned test contract)"
  - "tools/desk/cmd/deskevidence/flow_46_test.go: follow-up desk-tools/46 (planned test contract)"
  - "tools/desk/cmd/verifyloop/briefscan.go: follow-up desk-tools/46 (this implementation brief)"
  - "tools/desk/cmd/verifyloop/queueclass.go: follow-up desk-tools/46 (this implementation brief)"
  - "tools/desk/cmd/verifyloop/blockerread.go: follow-up desk-tools/46 (this implementation brief)"
  - "tools/desk/internal/deskkit/verifywake.go: follow-up desk-tools/46 (this implementation brief)"
  - "tools/desk/internal/deskkit/verifyoutcomes.go: follow-up desk-tools/46 (this implementation brief)"
  - "tools/desk/cmd/deskevidence/outcomerecord.go: follow-up desk-tools/46 (this implementation brief)"
  - "changelog/verify-pass-inputs.md: follow-up desk-tools/46 (this implementation brief)"
files:
    - tools/desk/cmd/verifyloop/briefscan.go
    - tools/desk/cmd/verifyloop/queueclass.go
    - tools/desk/cmd/verifyloop/blockerread.go
    - tools/desk/internal/deskkit/verifywake.go
    - tools/desk/internal/deskkit/verifyoutcomes.go
    - tools/desk/cmd/deskevidence/outcomerecord.go
    - changelog/verify-pass-inputs.md
    - tools/desk/cmd/deskevidence/flow_46_test.go
    - tools/desk/cmd/verifyloop/flow_46_test.go
checks:
  - id: "1"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd tools/desk && go test ./cmd/verifyloop -run "^TestFlowPassInputs$" -count=1 -v > "${TMPDIR:-/tmp}/flow-46-tools-desk-cmd-verifyloop.log" 2>&1 && grep -F -e "--- PASS: TestFlowPassInputs " "${TMPDIR:-/tmp}/flow-46-tools-desk-cmd-verifyloop.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Cases: matching accepted PASS yields continuation; table/file/tool changes dispatch again; unreadable input is unknown; forged or legacy PASS cannot claim acceptance; failed/partial wake behavior is preserved'
  - id: "2"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd tools/desk && go test ./cmd/deskevidence -run "^TestFlowPassInputs$" -count=1 -v > "${TMPDIR:-/tmp}/flow-46-tools-desk-cmd-deskevidence.log" 2>&1 && grep -F -e "--- PASS: TestFlowPassInputs " "${TMPDIR:-/tmp}/flow-46-tools-desk-cmd-deskevidence.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Cases: matching accepted PASS yields continuation; table/file/tool changes dispatch again; unreadable input is unknown; forged or legacy PASS cannot claim acceptance; failed/partial wake behavior is preserved'
  - id: "3"
    class: host
    tags: [flow, dereference]
    run: test -f tools/desk/cmd/verifyloop/flow_46_test.go && test -f tools/desk/cmd/deskevidence/flow_46_test.go && git cat-file -e "$ASSAY_DELIVERY_SHA:docs/streams/desk-tools/brief-46-reuse-accepted-verification-inputs-to-stop-repeated-pass-dispatch.md" && echo "follow-ups=$(git show "$ASSAY_DELIVERY_SHA:docs/streams/desk-tools/brief-46-reuse-accepted-verification-inputs-to-stop-repeated-pass-dispatch.md" | grep -c -e '[:] follow-up ')" && statusgen --root . --consumers --brief desk-tools/46 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: 9 corroborated, 0 disproved, 0 unchecked\b'}
    text: exact delivering head/base, no deferred route, and all 9 consumer sites corroborated by the implementation diff. Zero unchecked residue; missing implementation, an empty diff or a routing-only authoring tree must not pass
  - id: "4"
    class: ci
    tags: [mutation, dereference]
    run: cd statusgen && GOWORK=off go test ./cli -run '^TestConsumers$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestConsumers \('}
    text: 'named PASS. Negative control: a consumer that is claimed as fixed here and exists, but is absent from the change, is disproved and the command exits 1; a claimed consumer that is in the change exits 0'
---

# Brief 46 — Reuse accepted verification inputs to stop repeated PASS dispatch

> **Link cut 2026-12-25.** This brief no longer waits for statusgen/37, which is withdrawn. In the
> rebuilt statusgen (medici-finance/assay#9769) a pass stays valid until its check or the delivery
> of its brief changes; read the text below with that rule in place of content-bound passes, and
> correct it before work starts.

## Context

files: tools/desk/cmd/verifyloop/briefscan.go, tools/desk/cmd/verifyloop/queueclass.go, tools/desk/cmd/verifyloop/blockerread.go, tools/desk/internal/deskkit/verifywake.go, tools/desk/internal/deskkit/verifyoutcomes.go, tools/desk/cmd/deskevidence/outcomerecord.go, changelog/verify-pass-inputs.md, tools/desk/cmd/deskevidence/flow_46_test.go, tools/desk/cmd/verifyloop/flow_46_test.go
facts:
- scanAwaitingIn already evaluates complete failed/blocked WakeReceipt records and carries hold/fire/unknown into queue classification.
- A verified sidecar plus nonempty Evidence currently produces stuck-flip without comparing the successful run with current declared inputs.
- The approved input identity is the executable Verify definition plus immutable tree identities for declared files. Existing receipt/witness provenance and independent-runner checks remain authoritative.

layering: Extend the existing classifier, receipt, Evidence, budget or admission owner named in Task. Keep policy evaluation pure and fixture-test external effects through the existing typed adapter; do not add a daemon or duplicate authority.

design-fit:
  owner: "existing statusgen/desk verification owners"
  contract: none — this extends the existing queue/receipt and tool contracts; no new semantic owner.
  retires: ["the stale assumption or duplicated state inference described in why"]
  weight: "No new binary or limiter. CLI/field additions are limited to the specified existing owners; implementation records actual flag/refusal/text deltas."
  why-add: "Reuse is scheduling evidence bound to immutable inputs and an accepted independent run; it grants no verified/done transition by itself."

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

**Owner: accepted-run scheduling identity.** Depend on statusgen/37's fixed-delivery writer/reader
integration and /45's canonical queue. Use the existing accepted receipt/outcome and statusgen seam;
do not independently reparse binding tags, compare test scope or select a delivery.

- Bind reuse to admitted D/A, the real W, independently accepted row observations and applicable
  conditions/tools. E or H movement and bookkeeping-only repairs alone do not invalidate D proof. A
  relevant criteria/source/condition change affects the relevant obligations; unknown identity stays
  unknown. Source repair creates an admitted successor delivery, not a relabelled old pass. -
  Separate eligible test observations from permission to close. Preserve core passes when
  context/recording is held, but never turn missing consumer coverage, missing approval or a
  same-context later failure into PASS. Table-only fallback remains incomplete scheduling
  information, never full acceptance credit. - Extend `flow_46` fixtures with unchanged D through
  unrelated H/E movement, affected-row invalidation, a later applicable failure, a forged
  same-runner pass and the historical empty-consumer case. A matching accepted run becomes /47
  continuation; blocked historical proof retains its existing /02 repair owner. No repeated model
  verification merely to finish an owed write.

### Existing task obligations

1. Extend the existing accepted outcome/receipt representation for successful runs; do not add a competing verified-at log or scheduling receipt. Record the exact Verify definition, declared input revisions, applicable tool version, source run/witness, runner and source revision.
2. A current independently accepted PASS with matching inputs becomes continuation work, not fresh model dispatch. Changed table, declared file tree, relevant sibling input or applicable tool must invalidate reuse. Unknown/unreadable inputs or untrusted/ambiguous provenance cannot prove unchangedness.
3. Preserve the existing failed/blocked wake behavior, partial-row holds, explicit recheck, future-clock guard and legacy receipt handling. Legacy records may be reclassified; never invent missing provenance or hash old Evidence as if it were a new execution.
4. Honor the approved table-only fallback for a brief with no files declaration, marking the incomplete scope in the plan. Do not call that fallback equivalent to full deliverable coverage. Cleanup/backfill belongs to the existing notice-debt operation.
5. Test a second independently planted changed input and a forged same-runner PASS. A copied success marker or a changed source with a stable display SHA must not suppress verification.

6. At implementation delivery, convert all 9 consumer entries that name this brief from `follow-up desk-tools/46` to `fixed-here`, preserving the exact sites and notes. These are deferred only in the authoring PR. Every owed path must occur in the delivering diff; a self-follow-up proves only that this brief exists. The consumer Verify row requires 9 corroborated, zero disproved and zero unchecked entries. Any proposed exclusion or reroute needs a reviewed brief amendment with its residual obligation, rather than silently lowering the count.

## Interface contract

Reuse is scheduling evidence bound to immutable inputs and an accepted independent run; it grants no verified/done transition by itself.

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
