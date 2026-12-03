---
brief: assay:assay:graph-execution:44
title: Run one cell's review dispatch in a container
why: A cell should be able to notice a new PR head and dispatch an independent Assay review while its interactive review window is closed.
schema: brief-v2
version: 2
id: 64e66f47-f61c-4057-a66e-99506d844614
wave: 1
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: M
gate: human
gate-why: The reviewer App can post a consequential verdict. The operator owns the choice of sole review launcher and promotion of its qualified image.
design: DR-graph-execution-44
risk: {regulatory: 'no', customer: 'no', irreversible: 'no', sensitive-data: 'yes'}
issues: []
authored: 2026-11-28 by worker-desk
sources:
  - "freshness-checked 2026-11-28 @ 6bb9303da8 on main"
  - "docs/streams/graph-execution/brief-27-standing-desk-loop-admin.md"
  - "tools/desk/cmd/reviewloop/snapshot.go and plugins/assay/skills/pr-review-desk/SKILL.md"
exec-tier: strong
exec-tier-why: Process interruption, repository scope and reviewer identity affect whether a review can run twice or under the wrong authority.
domain: complicated
outcome: none
consumers:
  - "containers/pr-review-desk/Dockerfile: fixed-here (ships the optional service command)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: fixed-here (bounded handoff for the selected subject)"
  - "cell workload and enrollment: out-of-scope for this repository (the adopter owns its pilot manifest)"
---

# Run one cell's review dispatch in a container

## Context

The unit of deployment is one review role in one cell. The first adopter enrolls one repository. The collector and planner already accept the whole cell population. The missing handoff is from a selected review proposal to a bounded desk session with the trusted checkout, observation, head and cell-owned credentials. A missed webhook is recoverable by polling. The worker desk retains ownership of code changes after findings.

files: `containers/pr-review-desk/Dockerfile`, `containers/pr-review-desk/cell-review.py`, `containers/pr-review-desk/test_cell_review.py`, `containers/entrypoint.sh`, `plugins/assay/skills/pr-review-desk/SKILL.md`, `changelog/cell-scoped-review-service.md`

single-point-of-failure: the retained launch ledger fences duplicate model dispatch after an interruption. The reviewer claim and head checks independently govern verdicts.

The adopter owns the workload, image pin, repository map and persistent volume. Graph-execution/27 owns the wider transfer of standing desk custody to loop-admin. This pilot exercises one role before that transfer.

## Ground rules

- One active owner for the cell's review role. A cutover drains the previous launcher first. A single retained volume carries the service lock, outstanding attempts and desk state. An empty replacement volume requires operator reconciliation.
- Existing role identities, claims, model attestation, lane requirements and exact-head readbacks govern every consequential action. The pilot owns only review dispatch. The human owns activation and merge.
- Exercise the implementation offline. Record a live independent verdict only when a qualified adopter supplies it.

## Task

1. Bind a reviewed cell profile and each permitted GitHub repository to a trusted checkout. Require exact agreement with the desk roster before collecting the queue.
2. Reconcile the complete observation with the existing selection planner. On selected review work, start one bounded Assay desk pass, hand it the observation and subject, and let the desk allocate independent reviewers. A waiting or ready-only queue consumes zero model calls.
3. Persist launch intent before spawning. On restart, hold an unresolved attempt at the same repository, PR and head. Admit a selected fix head after fresh collection. Provide an explicit recovery for a reconciled ambiguous launch.
4. Stage an adopter workload at zero replicas with an immutable image, a cell-local model pin, retained single-writer storage and isolated role credentials. Confirm the prior owner is drained before activation.
5. Hand the single-repository trial below to the pilot cell operator. The operator uses the first live run to choose the next brief.

## Verify

| # | Class | Env | Command | Expect |
|---|---|---|---|---|
| 1 | check +flow | host:desk-tools | `python3 containers/pr-review-desk/test_cell_review.py -v` | Real roster and planner route one first head and one corrected head. Restart after each starts no duplicate. Approval, waiting and an empty queue start no model. |
| 2 | check +flow | host:desk-tools | `python3 containers/pr-review-desk/test_cell_review.py ReviewServiceTest.test_two_repositories_with_same_pr_and_head -v` | Two enrolled repositories with identical PR number and SHA each receive one dispatch. |
| 3 | check +flow | host:desk-tools | `python3 containers/pr-review-desk/test_cell_review.py ReviewServiceTest.test_misbound_roster_busy_owner_or_failed_read ReviewServiceTest.test_uncertain_exit_and_reconciled_retry -v` | Roster mismatch stops before collection. A second owner, failed read or outstanding attempt starts no reviewer. Only the reconciled target retries. |
| 4 | check +dereference | tree | `statusgen --root . --consumers --brief graph-execution/44 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"` | After landing, corroborate each fixed-here consumer on the delivery and its first parent. Require zero disproved and zero unchecked. |
| 5 | check:ci +dereference | tree | `(cd tools/desk && o=$(mktemp) && trap 'rm -f "$o"' 0 && GOWORK=off go test -count=1 -v -run '^TestCLIInventory$' ./internal/clicontract > "$o" && grep -F -- '--- PASS: TestCLIInventory ' "$o")` | exit 0; named PASS. `cell-review.py` has an explicit owned `pending` route with reference and final-gate links and no scanner exception; removing the row or reclassifying it as an exclusion fails the inventory. |

## Evidence

Independent verification pending.

## Review

**First live run.** Can the worker pick up an independent review finding, push a fix, and receive an independent review of the corrected head without someone prompting either desk? After authorized activation, follow one real PR in the enrolled repository. Arrange one controlled service restart after dispatch and before verdict readback, using the same retained volume.

The pilot cell operator records the PR, both full head SHAs, the finding and each head’s independent verdict, who pushed the fix, and the dispatch attempts for each review lane across the restart. Record any manual prompt or retry, who initiated it, and what the desk was waiting for. Distinguish the planned restart and normal approval acts from an intervention needed to advance the handoff.

| What the operator observes | What to brief next |
|---|---|
| The worker acts on the finding, the desk reviews the fix without prompting, and the restart causes no duplicate dispatch for the same head and lane. | Scope a second authorized repository in the same cell to test scheduling across repositories. Enrollment requires separate operator approval. |
| A handoff stalls, a person has to advance it, or the restart duplicates a dispatch. | Keep the one-repository scope. Brief the first observed failure with its evidence and a replay that would demonstrate recovery. |
| The PR has no actionable finding, or the run misses the restart or a required readback. | Record the missing observation and repeat that part of the trial before choosing dependent work. |

The operator links the observations and chosen next step in the cell’s trial record. Pilot custody and rollback remain subject to the image, cell-role, retained-state and independent-verdict checks above.
