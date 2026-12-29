---
brief: assay:assay:desk-tools:51
title: "Drive the verifier skill from the current queue and landing contract"
why: "The skill still asks agents to assemble their own answer from scattered mechanics. Once the tool contract exists, a short lane-to-action table should direct each run through the implemented path."
wave: 5
depends: ["desk-tools/45", "desk-tools/46", "desk-tools/47", "desk-tools/48", "desk-tools/49", "desk-tools/50", "desk-tools/52", "statusgen/29"]
unblocks: ["verification-handoff/06"]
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
  - "Planning amendment 2026-10-23; source checked on App-fetched main 9c4307a19a190964db084104ecc1f7bd62cba433; candidate-plus-priority parity and GH-call audit"
  - "docs/streams/desk-tools/README.md"
  - "freshness-checked 2026-10-17 @ 8f1206fe5eb4b4ab19f5f2f7266c515aa71f8eae"
exec-tier: strong
exec-tier-why: "Cross-component queue, input provenance and effect boundaries must agree; a subtle error can suppress needed verification or advance the wrong state."
domain: complicated
outcome: none
version: 7
id: af2553b5-b208-4d3d-aab1-5d8c518b2add
consumers:
  - "tools/desk/internal/deskkit/citrigger_test.go: follow-up desk-tools/51 (register the skill-body cross-module read; existing CI already runs on every push and pull request)"
  - "tools/desk/cmd/verifyloop/flow_51_test.go: follow-up desk-tools/51 (planned test contract)"
  - "plugins/assay/skills/verify-desk/SKILL.md: follow-up desk-tools/51 (this implementation brief)"
  - "tools/desk/cmd/deskdispatch/references/verifier-prompt.md: follow-up desk-tools/51 (this implementation brief)"
  - "tools/desk/cmd/verifyloop/repair.go: follow-up desk-tools/51 (owned Evidence-PR inventory and repair discovery)"
  - "tools/desk/cmd/verifyloop/main.go: follow-up desk-tools/51 (this implementation brief)"
  - "tools/desk/README.md: follow-up desk-tools/51 (this implementation brief)"
  - "changelog/verifier-lane-actions.md: follow-up desk-tools/51 (this implementation brief)"
files:
    - tools/desk/cmd/verifyloop/repair.go
    - plugins/assay/skills/verify-desk/SKILL.md
    - tools/desk/cmd/deskdispatch/references/verifier-prompt.md
    - tools/desk/cmd/verifyloop/main.go
    - tools/desk/README.md
    - tools/desk/internal/deskkit/citrigger_test.go
    - changelog/verifier-lane-actions.md
    - tools/desk/cmd/verifyloop/flow_51_test.go
    - tools/desk/internal/deskclient/
checks:
  - id: "1"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd tools/desk && go test ./cmd/verifyloop -run "^TestFlowSkill$" -count=1 -v > "${TMPDIR:-/tmp}/flow-51-tools-desk-cmd-verifyloop.log" 2>&1 && grep -F -e "--- PASS: TestFlowSkill " "${TMPDIR:-/tmp}/flow-51-tools-desk-cmd-verifyloop.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Cases: each fixture plan resolves to an existing supported action; human/Evidence-only cases never suggest a model flip; stale prerequisite and missing release capability yield a hold'
  - id: "2"
    class: host
    tags: [flow, dereference]
    run: test -f tools/desk/cmd/verifyloop/flow_51_test.go && git cat-file -e "$ASSAY_DELIVERY_SHA:docs/streams/desk-tools/brief-51-drive-the-verifier-skill-from-the-current-queue-and-landing-contract.md" && echo "follow-ups=$(git show "$ASSAY_DELIVERY_SHA:docs/streams/desk-tools/brief-51-drive-the-verifier-skill-from-the-current-queue-and-landing-contract.md" | grep -c -e '[:] follow-up ')" && statusgen --root . --consumers --brief desk-tools/51 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: 8 corroborated, 0 disproved, 0 unchecked\b'}
    text: exact delivering head/base, no deferred route, and all 8 consumer sites corroborated by the implementation diff. Zero unchecked residue; missing implementation, an empty diff or a routing-only authoring tree must not pass
  - id: "3"
    class: ci
    tags: [mutation, dereference]
    run: cd statusgen && GOWORK=off go test ./cli -run '^TestConsumers$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestConsumers \('}
    text: 'named PASS. Negative control: a consumer that is claimed as fixed here and exists, but is absent from the change, is disproved and the command exits 1; a claimed consumer that is in the change exits 0'
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && o=$(mktemp) && trap ''rm -f "$o"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestVerifyDriverPlan$'' ./... > "$o" && grep -F -- ''--- PASS: TestVerifyDriverPlan '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS. prose recipe and current verifyloop CLI consume one equal plan, including repair work and second-root candidates. graph-execution/27 subsequently accepts the discrete binding; this test does not depend on that later driver. Owned Evidence PR inventory, changed head, review/check/mergeability and correction routing execute through the production repair reader with fake transport; missing inventory stays unknown and bypassing repair discovery fails. Four roots sharing blocker keys read each distinct key once per pass; moved held-head and partial coverage still block. A repeated single-root sweep or skipped final check fails.
  - id: F2
    class: model
    target: 'Does check 4 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 4: bypassing repair discovery fails. Four roots sharing blocker keys read each distinct key once per pass; moved held-head and partial coverage still block. A repeated single-root sweep or skipped final check fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 51 — Drive the verifier skill from the current queue and landing contract

> **Link cut 2026-12-25.** This brief no longer waits for statusgen/38, which is withdrawn. There
> are no old passes to convert; read the text below without that step, and correct it before work
> starts.

## Context

files: tools/desk/cmd/verifyloop/repair.go, plugins/assay/skills/verify-desk/SKILL.md, tools/desk/cmd/deskdispatch/references/verifier-prompt.md, tools/desk/cmd/verifyloop/main.go, tools/desk/README.md, tools/desk/internal/deskkit/citrigger_test.go, changelog/verifier-lane-actions.md, tools/desk/cmd/verifyloop/flow_51_test.go, tools/desk/internal/deskclient/ (verify-role binding only when graph-execution/27 has delivered it)
facts:
- The current skill already documents one-file Evidence landing, a PR-required lane and the separately gated verdict-transcription future. Preserve those permissions.
- The plan already has explicit wait and Evidence-only states. No unconditional rule that all human/risk items are model-flippable is valid.
- The existing desk-tools/30 migration remains separate. Publication of this skill changes neither activation state nor repository write scopes.

layering: Extend the existing classifier, receipt, Evidence, budget or admission owner named in Task. Keep policy evaluation pure and fixture-test external effects through the existing typed adapter; do not add a daemon or duplicate authority.

design-fit:
  owner: "existing statusgen/desk verification owners"
  contract: none — this extends the existing queue/receipt and tool contracts; no new semantic owner.
  retires: ["the stale assumption or duplicated state inference described in why"]
  weight: "No new binary or limiter. CLI/field additions are limited to the specified existing owners; implementation records actual flag/refusal/text deltas."
  why-add: "One table derived from implemented actions and permissions, never a second dispatch policy or activation instruction."

single-point-of-failure: A stale or forged run could be reused. Run/input identity, existing independent acceptance/landing guards and end-to-end negative controls must each reject it independently.

## Human decision

Confirm that the reviewed implementation preserves the current human-only acceptance and source-provenance boundaries while providing the behavior described below. Approval of planning grants no workflow activation or additional write scope.

Options:
1. Approve the concrete implementation after independent verification.
2. Request corrections and keep the change pending.
3. Hold the change.

Default if no answer: none — blocks until answered.

Hold the change.

## Candidate and priority amendment — 2026-10-23

Make the verifier prose recipe consume the same plan as the discrete client, including the
full configured root set, explicit current policy/time/capacity and the separately owned
Evidence-PR repair population. Use one multi-root plan per pass so shared blockers/receipts
reuse the existing pass caches; changing a local slot does not itself force another fleet scan.
Own the missing repair discovery in verifyloop/main.go and verifyloop/repair.go: inventory
owned Evidence PRs across the admitted repositories, read current head/review/check and
mergeability facts through existing typed forge adapters, and route correction work through
the existing sanctioned worker path. Reconcile accepted-run continuation with /47 without
treating every authored PR as accepted Evidence. Keep incomplete/stale inventory unknown;
no exact GH saving is claimed until this reader’s coverage and request counts are measured.
Preserve final pending-hold head checks and all landing gates. Compare the prose recipe and current CLI in the
already-declared flow_51_test surface; graph-execution/27 subsequently proves its discrete binding and document qualified pins before changing live recipes.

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

**Owner: the released role/action contract.** Consume statusgen/29's reviewed prospective-context
behavior, /38's historical compatibility and /46–47's real continuation. Retain /45, /48, /49, /50
and /52 dependencies. Do not implement their policies in skill prose.

- State the two parts using existing surfaces: context/source/consumers/scope/conditions versus
  original tests and their observations. Review owns context readiness at its existing ready flip;
  the independent Verify owner accepts D/A and records at E; CI owns H health. A context hold
  preserves valid observations while still holding closure. - Document historical context assessment
  at the existing review-to-Verify handoff (no retroactive ready flip), recoverable versus missing
  proof, meaningful consumer checks, exact amendment authority and continuation of
  verified-but-not-done work. Route genuine failures through the existing handoff/repair owners; do
  not reinterpret all blockers as metadata. - Extend `flow_51` against real plan/help/version
  outputs: identical admitted inputs produce identical next actions, absent producers/unsupported
  versions stay unknown, later H health cannot replace D evidence, and an owed write selects
  continuation rather than model redispatch. Include the released compatibility matrix and actual
  installed identities; publication is not installation or activation. - Hand off complete path
  qualification to verification-handoff/06 after the tools and this contract exist. Update only
  existing shipped role/reference consumers; no new desk, command-policy engine or standing
  verification gate.

### Verify-role parity follow-on — 2026-11-16

graph-execution/27 (from version 12) no longer waits for this brief: its `depends:` entry here became
a `feathers:` ordering notice, and its planner-parity row reports the verify role `unavailable`
while this brief's prose adapter is absent. This brief's own Verify table is unchanged, and row 4
still does not depend on that driver.

graph-execution/27 owns the registration and keys it on presence, not on anything this brief
records: its planner-parity test looks for the `TestVerifyDriverPlan` (planned) declaration this
brief delivers, anywhere in the tools/desk/cmd/verifyloop package, and a tree that holds that
declaration without the verify role registered and compared fails that test. A package it
cannot read fails that test too; it is never read as the adapter being absent.

- If graph-execution/27 has delivered at pickup, `TestDeskPlannerParity` (planned) is already on main
  and fails this brief's change as soon as that declaration lands. Register the verify role's
  prose adapter in that brief's binding in the same change, so the test compares the verify
  role and passes. The binding under tools/desk/internal/deskclient/ is in this brief's scope
  for that one registration and nothing else.
- If graph-execution/27 has not delivered at pickup, nothing is owed here. That brief's
  implementer registers the present adapter, and its row 10 fails otherwise.

Either way a check enforces it; a hand-off note does not discharge it.

### Existing task obligations

The repair-reader extension above is part of this brief’s implementation Task and its
flow_51 acceptance, not an implicit obligation of /45 or /47. The added repair.go consumer
raises this amended delivery contract from seven to eight corroborated sites.

1. Replace contradictory mechanics in the landing/autonomy sections with one lane-to-owner/action table bound to the implemented plan fields. Show dispatch, Evidence-only, accepted continuation, human gate, online, repair, wait and unknown states.
2. Name the actual existing flip command and profile-specific sanctioned Evidence path. Respect model-only flip exclusions, human-only acceptance and CI-owned model completion. A denied channel stops; it is not a request for another identity or a wider carve-out.
3. Wire the verifier prompt to the run-bound prerequisite record and canonical case identity. Tell the caller to attach to the returned existing obligation and to use the plan’s next act rather than reconstruct a gate from narrative.
4. Test rendered actions against the same fixture plans and CLI help, including stale source, unreadable roots and a human/risk item. Preserve generated guardrail blocks and run the existing skill parity/lint procedure. Register any cross-module or skill-body fixture reads and their CI triggering paths in the existing cross-module registry.
5. Document the minimum released paired tool versions and rollout/reversal requirements. Source merge alone must not instruct a consumer of an older pin to invoke a missing mode.

6. At implementation delivery, convert all 8 consumer entries that name this brief from `follow-up desk-tools/51` to `fixed-here`, preserving the exact sites and notes. These are deferred only in the authoring PR. Every owed path must occur in the delivering diff; a self-follow-up proves only that this brief exists. The consumer Verify row requires 8 corroborated, zero disproved and zero unchecked entries. Any proposed exclusion or reroute needs a reviewed brief amendment with its residual obligation, rather than silently lowering the count.

## Interface contract

One table derived from implemented actions and permissions, never a second dispatch policy or activation instruction.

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
