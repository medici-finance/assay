---
brief: assay:assay:statusgen:29
title: "Run the existing structural row checks before writing a new brief"
why: "The authoring generator can still write rows that the linter later calls broken. Refusing these rows before any file is written prevents repair work at its cheapest point."
wave: 3
depends: ["statusgen/27"]
unblocks: ["statusgen/35", "desk-tools/51"]
effort: L
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: "2026-10-17 by the maintainer-directed lint-debt refresh"
sources:
  - "docs/proposals/fixed-delivery-verification/README.md — fixed-delivery completion amendment, 2026-10-27; planning only"
  - "freshness-checked 2026-10-27 @ 9a58a792c; existing PR 4579 and source/caller work map"
  - "docs/streams/statusgen/README.md"
  - "freshness-checked 2026-10-17 @ 8f1206fe5eb4b4ab19f5f2f7266c515aa71f8eae"
  - "delivery-binding D1, ruled option a 2026-12-09: https://github.com/medici-finance/assay/issues/4380#issuecomment-7559924424"
  - "delivery-binding D2, ruled option a 2026-10-30: https://github.com/medici-finance/assay/issues/4381#issuecomment-6528600579"
  - "delivery-binding D3, ruled option a 2026-12-09: https://github.com/medici-finance/assay/issues/4380#issuecomment-7560992903"
  - "freshness-checked 2026-12-09 @ 2aadfc28673f; version 3 cites the three rulings for the I-4 slice and records that I-1 extends `statusgen delivery-bind --dry-run`"
  - "fixed-delivery FDV-SUBJECT, FDV-HISTORY and FDV-REUSE, each ruled approve: https://github.com/medici-finance/assay/issues/4380#issuecomment-7563265350"
  - "freshness-checked 2026-12-09 @ d46d8b07d6c0; version 4 cites the three fixed-delivery rulings and lifts the wait they settle for the I-4 slice"
exec-tier: strong
exec-tier-why: "Cross-artifact classification, rewrite semantics and consumer verification must agree."
domain: complicated
outcome: none
version: 4
id: 11564430-4dfa-4343-8c70-057c17b3eb1d
gate-why: "Changes tooling behavior relied on by adopters. Human sign-off confirms the new authoring or repair behavior preserves historical evidence and the existing closure gates."
decision-trigger: start
consumers:
  - "changelog/lifecycle-preflight.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/declared-changes.json: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/README.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "ci/staged-workflows/lifecycle-preflight.yml: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "docs/brief-template.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "docs/consumer-delivery-checks.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "docs/lifecycle-preflight.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/internal/deskkit/citrigger_test.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskdispatch/reviewlane_test.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskdispatch/references/review-prompt.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskflip/lifecycle-mutations.json: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskflip/deskflip_test.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskflip/main.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskflip/flip.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskflip/lifecycle_test.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "tools/desk/cmd/deskflip/lifecycle.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/README.md: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/main.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/lifecycle-preflight-mutations.json: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/lifecycleworkflow_test.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/lifecyclepreflight_test.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/lifecyclepreflight.go: follow-up statusgen/29 (fixed-delivery planning amendment; implementation owed)"
  - "statusgen/newbrief.go: follow-up statusgen/29 (this brief; change is owed at implementation)"
  - "statusgen/newbrief_test.go: follow-up statusgen/29 (this brief; change is owed at implementation)"
  - "statusgen/verifyrows.go: follow-up statusgen/29 (this brief; change is owed at implementation)"
  - "plugins/assay/skills/author-brief/SKILL.md: follow-up statusgen/29 (this brief; change is owed at implementation)"
  - "plugins/assay/skills/worker-desk/SKILL.md: follow-up statusgen/29 (this brief; change is owed at implementation)"
  - "changelog/newbrief-row-refusal.md: follow-up statusgen/29 (this brief; change is owed at implementation)"
files:
    - statusgen/newbrief.go
    - statusgen/newbrief_test.go
    - statusgen/verifyrows.go
    - plugins/assay/skills/author-brief/SKILL.md
    - plugins/assay/skills/worker-desk/SKILL.md
    - changelog/newbrief-row-refusal.md
    - statusgen/lifecyclepreflight.go
    - statusgen/lifecyclepreflight_test.go
    - statusgen/lifecycleworkflow_test.go
    - statusgen/lifecycle-preflight-mutations.json
    - statusgen/main.go
    - statusgen/README.md
    - tools/desk/cmd/deskflip/lifecycle.go
    - tools/desk/cmd/deskflip/lifecycle_test.go
    - tools/desk/cmd/deskflip/flip.go
    - tools/desk/cmd/deskflip/main.go
    - tools/desk/cmd/deskflip/deskflip_test.go
    - tools/desk/cmd/deskflip/lifecycle-mutations.json
    - tools/desk/cmd/deskdispatch/references/review-prompt.md
    - tools/desk/cmd/deskdispatch/reviewlane_test.go
    - tools/desk/internal/deskkit/citrigger_test.go
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - docs/lifecycle-preflight.md
    - docs/consumer-delivery-checks.md
    - docs/brief-template.md
    - ci/staged-workflows/lifecycle-preflight.yml
    - ci/staged-workflows/README.md
    - ci/staged-workflows/declared-changes.json
    - changelog/lifecycle-preflight.md
checks:
  - id: "1"
    class: ci
    tags: [mutation, flow, dereference]
    run: 'cd statusgen && go test ./... -run "^TestNewBriefRowRefusal$" -count=1 -v > "${TMPDIR:-/tmp}/notice-29.log" 2>&1 && grep -F -e "--- PASS: TestNewBriefRowRefusal " "${TMPDIR:-/tmp}/notice-29.log"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output contains the named PASS line. Matrix: one rejected fixture per structural rule; planned and unplanned names; no partial writes to dependencies or README; valid portable commands pass; a hand-authored second bad brief bypasses the generator and is still caught by the PR ratchet'
  - id: "2"
    class: ci
    tags: [neighbour]
    run: cd statusgen && go test ./... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: existing closure, witness and differential tests still pass
  - id: "3"
    class: host
    tags: [flow]
    run: statusgen --root . --consumers
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the implementation diff corroborates the routing commitments
---

# Brief 29 — Run the existing structural row checks before writing a new brief

> **Link cut 2026-12-25.** This brief no longer waits for statusgen/37, which is withdrawn. In the
> rebuilt statusgen (medici-finance/assay#9769) a pass stays valid until its check or the delivery
> of its brief changes; read the text below with that rule in place of content-bound passes, and
> correct it before work starts.

## Context

files: statusgen/newbrief.go, statusgen/newbrief_test.go, statusgen/verifyrows.go, plugins/assay/skills/author-brief/SKILL.md, plugins/assay/skills/worker-desk/SKILL.md, changelog/newbrief-row-refusal.md, `statusgen/lifecyclepreflight.go` (planned), `statusgen/lifecyclepreflight_test.go` (planned), `statusgen/lifecycleworkflow_test.go` (planned), `statusgen/lifecycle-preflight-mutations.json` (planned), `statusgen/main.go`, `statusgen/README.md`, `tools/desk/cmd/deskflip/lifecycle.go` (planned), `tools/desk/cmd/deskflip/lifecycle_test.go` (planned), `tools/desk/cmd/deskflip/flip.go`, `tools/desk/cmd/deskflip/main.go`, `tools/desk/cmd/deskflip/deskflip_test.go`, `tools/desk/cmd/deskflip/lifecycle-mutations.json` (planned), `tools/desk/cmd/deskdispatch/references/review-prompt.md`, `tools/desk/cmd/deskdispatch/reviewlane_test.go`, `tools/desk/internal/deskkit/citrigger_test.go`, `plugins/assay/skills/pr-review-desk/SKILL.md`, `docs/lifecycle-preflight.md` (planned), `docs/consumer-delivery-checks.md`, `docs/brief-template.md`, `ci/staged-workflows/lifecycle-preflight.yml` (planned), `ci/staged-workflows/README.md`, `ci/staged-workflows/declared-changes.json`, `changelog/lifecycle-preflight.md` (planned)
facts:
- Rule membership, exclusions and derivable/author-owed dispositions are defined by the [public rule-family inventory](README.md#public-rule-family-inventory); use that shared inventory for this brief's Task and Verify acceptance.
- newbrief already derives risk, gate, wave and inverse edges, refuses placeholders/unusable commands, and writes atomically.
- rowFindingsCtx is the canonical structural row evaluator; reuse it instead of copying its regular expressions.
- The differential remains necessary for hand-authored briefs which bypass the generator.

design-fit:
  owner: statusgen
  contract: none — extend existing reporting, reconciliation and pin contracts; no new semantic owner.
  retires: ["the replaced per-site notice behavior or unresolved corpus debt named in Task"]
  weight: "No additional daemon or independent rule table. Exact flags and production code delta are measured by the implementation PR."
  why-add: "Reuse the existing owner; any new CLI entry point is limited to the reviewed repair/reporting operation."

layering: Keep parsing/classification pure and reuse the existing command owner for filesystem, git and forge effects. Fixtures exercise the boundary without live infrastructure.

single-point-of-failure: A mislabeled finding could evade the authoring gate; generator refusal, differential comparison and closure/witness checks are exercised independently.

## Human decision

Confirm the implemented behavior rejects new actionable defects while preserving historical evidence, existing closure checks and explicit unknown states. Review the concrete implementation and its independent verification before approval.

Options:
1. Approve the implementation as verified.
2. Request the identified corrections before approval.
3. Hold the change.

Default if no answer: none — blocks until answered.

Hold the change; no sign-off is inferred.

## Ground rules

- Use an isolated feature branch and a draft PR; merge and workflow activation keep their existing human gates.
- Do not rewrite recorded Evidence or frozen closed commands. Do not query clusters or production endpoints.
- Stop at implementation; an independent verifier records the execution evidence.

## Task

### Fixed-delivery completion amendment — 2026-10-27

This is a planning amendment under [fixed-delivery
verification](../../proposals/fixed-delivery-verification/README.md), not runtime implementation or
activation. Preserve the original Verify table and Evidence. The changed fixed-subject,
historical-subject and row-reuse policy waited for its own authority decisions. Those are now
ruled (Fixed-delivery policy rulings, below); an older decision grants none of these changes.
Existing approved work retains its original contract.
At pickup, pin this brief/version, the controlling contracts, actual producer/consumer versions and
open PRs; adapt or hold only the affected slice. No new evaluator, record store, desk, tracer or
qualification stage is authorized.

**Owner: prospective review context and authoring consumers (I-4).** Consume the binding/criteria
contract of the I-2 slice (owned by /37 on /36's delivered evaluator). Adopt and finish existing PR 4139 in its current owners, including its tests and staged
workflow; do not create a second preflight or classifier. This is also the existing authoring
generator/kit's owner for new post-merge consumer rows that name the symbolic binding from the
start.

- At the review desk's existing ready flip, assess the actual reviewed head, approved criteria,
  source/scope/consumers, post-merge command runnability and required conditions. D does not exist
  yet: check the prospective attribution and binding contract, never fabricate its SHA. Recheck on
  changed head/material context. This context assessment grants no Verify acceptance. - Finish
  trusted producer/head binding for the preflight signal, trusted-base ruling/alias resolution,
  adopter applicability and all outstanding PR 4139 findings. Reuse one lifecycle/row evaluator
  through the existing statusgen, deskflip, review prompt/skill and workflow adapters. Do not turn
  an unsupported adopter into an implicit bypass or impose a new universal gate. - Update the
  existing authoring kit, template and consumer-check guidance to use the supported symbolic form
  only after the compatible reader/writer is released. Historical rows stay with /38's explicitly
  approved compatibility assessment; do not bulk rewrite original commands. - Extend
  `TestNewBriefRowRefusal` and the existing prospective/deskflip suites with a meaningful post-merge
  delivery, absent binding plan, wrong producer/head, changed review context, unchanged legacy
  adopter and a planted second bad row. Row 2 executes the statusgen-module prospective cases; the deskflip suite extensions under
  `tools/desk/cmd/deskflip` are reached by no existing row, and adding one needs the same decision as
  any other frozen-table change. Workflow promotion and custody remain human-owned; /51 consumes the released
  context/action contract.

### Delivery-binding rulings — 2026-12-09

The decisions of the [delivery-binding
design](../build-less-brittle/design-delivery-binding.md#decisions-owed) that the I-2 contract
consumed above depended on are ruled, each option a. This brief was amended before they were
ruled. They settle the following for I-4.

- **D1, approval semantics.** Ruling:
  https://github.com/medici-finance/assay/issues/4380#issuecomment-7559924424
  A new row whose Command reads `--delivery bound` counts as a complete, unchanged original
  obligation once a merge-time binding fixes what it names. A brief authored with such a row
  needs no per-brief acceptance transition. This holds for new rows only.
- **D2, binding writer and store.** Ruling:
  https://github.com/medici-finance/assay/issues/4381#issuecomment-6528600579
  Only the main-branch CI workflow identity writes a binding, as a create-only annotated tag.
  The guidance never tells an author to write one.
- **D3, existing bare-form rows.** Ruling:
  https://github.com/medici-finance/assay/issues/4380#issuecomment-7560992903
  The evaluation of existing rows is unchanged. A binding affects only rows that name it.

So the I-4 guidance authors new post-merge consumer rows with `--delivery bound` and leaves
existing bare-form rows as they are. It waits on no decision. It still waits, as the bullet above
says, for statusgen/37 to release a compatible reader and writer. The binder that guidance names
is `statusgen delivery-bind`: statusgen/37's I-1 extends its existing `--dry-run` and adds no verb.

These rulings do not settle the fixed-subject, historical-subject and row-reuse policy in the
amendment above. Those are separate decisions, ruled in the next section. The D1 and D3 replies
keep only their original questions. The Verify table and Evidence are unchanged.

### Fixed-delivery policy rulings — 2026-12-09

The maintainer approved the three fixed-delivery decisions that the amendment above waited on,
one reply line each, in an unedited comment:
https://github.com/medici-finance/assay/issues/4380#issuecomment-7563265350

statusgen/37 states each policy change and applies it in I-2. For I-4 they mean the following.

- **FDV-SUBJECT-20261125: approve.** Delivery acceptance uses the authenticated delivery D under
  the exact approved criteria A, and CI keeps checking current main. The context assessment at
  the ready flip still checks the prospective attribution and binding contract and the approved
  criteria the post-merge rows will be accepted against. It still grants no Verify acceptance.
- **FDV-HISTORY-20261125: approve.** Open historical work may be bound to its original delivery
  by bounded replay. That path is statusgen/37's I-1, and statusgen/38 owns the compatibility
  assessment, so the bullet above that leaves historical rows to /38 stands. I-4 still never
  bulk rewrites original commands.
- **FDV-REUSE-20261125: approve.** Row reuse after an approved acceptance transition changes the
  closure audit, which statusgen/37 owns. It changes nothing in I-4.

I-4 now waits on no fixed-delivery decision; its one remaining wait is the release named in the
delivery-binding section above. The Verify table and Evidence are unchanged.

### Existing task obligations

1. Apply all applicable structural row checks and identifier checks to the rendered candidate before the first write. Resolve explicitly planned names without treating a planned name as evidence that a test exists.
2. On refusal, name the rule and remedy and leave the brief, inverse dependencies and generated board byte-identical. Preserve supported sh, cmd and pwsh semantics; do not run commands or require undeclared operating systems during authoring.
3. Update the two skill pointers to the actual supported differential invocation. Preserve the generator, PR ratchet and closure gate as separately exercised layers.

## Verify

Commands run from this repository root. Named new test contracts below are planned deliverables; they must be added by the implementer and the PASS assertion must fail if the selector finds nothing.


## Evidence

<!-- Independent verification records command, exit/output, revision, binary digest, date and runner here. This authoring PR executes no future implementation check. -->

## Review

Gate: human. Review the fixture matrix and frozen-history boundary, not just the presence of new tests.

## Failure map

- A selector runs zero tests: the named PASS assertion in the test row fails.
- Historical data is changed to reduce the count: the required pre/post hash comparison and independent review fail.
- Only the first reported example is repaired: the matrix plants a second defect at another site.
- Source ships but consumer stays stale: adoption briefs require the published version and digest receipt.
