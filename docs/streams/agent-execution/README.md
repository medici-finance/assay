---
stream: agent-execution
repo: medici-finance/assay
serves: assay
status: active
priority: P2
track: platform
issues: [2500]
board: generated
spec: docs/proposals/non-ci-architecture/27-agent-execution-environments.md
---

# Agent execution environments

Deliver portable, qualified execution through the existing runner, workspace, coordination
and effect owners. The [future-state amendment](../../proposals/non-ci-architecture/27-agent-execution-environments.md)
is the controlling specification. Approval of amendment 27 for implementation and activation
of this stream are proposed by [PR #4349](https://github.com/medici-finance/assay/pull/4349)
and take effect on the maintainer's merge of it, the ruling record under lifecycle §8.4.
The nine briefs authored before admission (01–09) retain their statuses,
dependencies, individual human decisions and independent verification requirements.
Stream admission does not activate a runtime or approve a concrete custody or deployment
profile. Later adoption, profile qualification and activation gates remain separate.

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Qualified harness, model and backend capability contract](brief-01-qualified-execution-profile.md) | 1 | M | verified | 2026-11-28 assay-verifier-app[bot] @ 7c898ad4973f (claude-opus-5-5) | — |
| 02 | [Prepared-environment receipts and reusable workspace port](brief-02-prepared-environment-receipts.md) | 2 | M | verified | 2026-12-30 assay-verifier-app[bot] @ 3c4dc3597983 (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | — |
| 03 | [Enforce qualified profiles and workspace readiness in local execution](brief-03-local-readiness-enforcement.md) | 10 | M | todo | — | — |
| 04 | [Qualify restored execution against ownership and external effects](brief-04-recovery-effect-qualification.md) | 14 | M | todo | — | — |
| 05 | [Expose preparation, execution, recovery and acceptance separately](brief-05-lifecycle-projection.md) | 15 | M | todo | — | — |
| 06 | [Investigate AX compatibility through offline contract fixtures](brief-06-ax-offline-compatibility.md) | 3 | M | verified | 2026-12-30 assay-verifier-app[bot] @ 3c4dc3597983 (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | — |
| 07 | [Evaluate governed harness refinement with isolated offline fixtures](brief-07-harness-refinement-evaluation.md) | 3 | M | verified | 2026-12-30 assay-verifier-app[bot] @ 3c4dc3597983 (dispatched as claude-opus-5-6 by assay-desk-app[bot]) | — |
| 08 | [Qualify a Kubernetes verification runner through the existing supervisor](brief-08-qualify-a-kubernetes-verification-runner-through-the-existing-supervisor.md) | 14 | M | todo | — | — |
| 09 | [Qualify interactive Kubernetes standing desks through the shared runner](brief-09-qualify-interactive-kubernetes-standing-desks-through-the-shared-runner.md) | 11 | M | todo | — | — |
| 10 | [Evaluate a Pi Durable runner with offline recovery fixtures](brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md) | 1 | M | implemented | — | — |
| 11 | [Evaluate Vercel durable-harness hosting against the Pi runner baseline](brief-11-evaluate-vercel-durable-harness-hosting-against-the-pi-runner-baseline.md) | 2 | M | todo | — | — |
| 12 | [Evaluate Agent Host Protocol for Cockpit and Cell API session access](brief-12-evaluate-ahp-session-access.md) | 1 | M | implemented | — | — |
<!-- statusgen:briefs:end -->

The generator owns the table. All briefs are M-sized, strong-tier work. New tests and
paths named by their Verify tables are future deliverables, not authoring-time evidence.

## Critical path and checked head

Source baseline: main `ec8d77e56627a7c2269f3d143ef6a31f3e41bd02`, 16 October 2026.
`loopadmin/runner` and its conformance kit are implemented; the existing suite passed at
authoring. The new extension and readiness receipt do not exist. `workflow/`, the shared
supervisor and first real adapter remain planned. The open-PR inventory was checked on
16 October: no listed PR targets this new stream or its new extension/receipt paths;
graph-execution/20 has an independent Evidence PR, which is left untouched. This is a
bounded inventory, not a claim that every related worker is idle.

Smallest unblocking move: /01 extends the existing v1 negotiation and conformance kit;
it needs no graph store, daemon, new model or cluster. Existing /20's independent
verification/release obligations remain prerequisites to adopting its output.

```text
graph-execution/20 -> 01 -> 02 ---------> 06 AX offline feasibility (independent branch)
                         +------------> 07 Harness² refinement protocol (independent branch)
                         |
graph-execution/26 -> 22 + 02 -> 03 local readiness/capability enforcement
graph-execution/21 + 25 + 03 -> 04 integrated recovery -> 05 truthful lifecycle
graph-execution/27 -------------------------------> 05
graph-execution/21 + 25 + 03 -> 08 Kubernetes profile (separately gated)
```

The inherited integration head still includes graph-execution/02 independent verification
before /28–29 and R2/R3 consumers. Follow graph-execution's current routing rather than
assuming its historic SQLite or file-claim paths apply. /04 deliberately waits for the
real controller/publication implementations: a hand-built fake workflow is not its proof.
Its fake provider is injected behind those production owners. /06 cannot shorten this path.

## Dependency waves

Global waves include the existing graph-execution prerequisites:

| Wave | New work | Existing prerequisite |
|---|---|---|
| 1 | 01 qualified execution profile contract; 10 offline Pi Durable runner investigation (optional input, not a prerequisite) | graph-execution/20, wave 0 |
| 1 | 12 AHP session access and replacement study | Independent offline research |
| 2 | 02 prepared-environment receipt and workspace port; 11 Vercel durable-harness evaluation (optional input, not a prerequisite) | 01; 10 for 11 |
| 3 | 06 AX compatibility and 07 Harness² refinement investigations | 01–02; independent of core integration |
| 10 | 03 local supervisor/adapter readiness enforcement | 02 and graph-execution/22 (9), /26 (8) |
| 14 | 04 recovery and external-effect qualification; 08 Kubernetes executor profile | 03 and graph-execution/21 (9), /25 (13) |
| 15 | 05 lifecycle projection and operator status | 03–04 and graph-execution/27 (10) |

## Existing owners and completion boundary

| Existing work | Disposition |
|---|---|
| graph-execution/20 runner v1 and existing Evidence | Consume unchanged; /01 is a new extension obligation |
| graph-execution/22, /26–27 local adapter, supervisor, standing callers | Original deliverables first; /03 and /05 extend them without a second launcher |
| graph-execution/04, /16, /19, /21, /25 | Retain PostgreSQL, ownership, recovery, controller and publication authority; /04 qualifies their assembled behavior |
| graph-execution/23, /28 | Retain immutable candidate and acceptance records; environment receipt grants neither |
| R7 Cell API and celld S1–S6 | Reuse ingress/lifecycle and preserve separately scoped experiments; /05 supplies their shared snapshot |
| Existing Git maintenance and retirement | Reuse through the workspace port; no new pruner or TTL deletion rule |

Core completion is independently verified /01–05 with compatibility and negative cases.
/06 completes with an evidence-backed go/no-go/unknown report, not a running AX cluster.
Implementation is not release, installation, adoption or activation. Live profile approval
and whole-system R1–R8 qualification retain their existing owners and decision records.

## Authoring validation boundary

On the pinned main source, `cd loopadmin && GOWORK=off go test -count=1 ./runner/conformance`
returned exit 0 and `ok github.com/medici-finance/assay/loopadmin/runner/conformance`
on 16 October 2026. This is the existing production-client/fake-adapter suite, not the new
briefs' tests. Open-PR file enumeration returned 21 open PRs with no pagination gaps and no
new extension/receipt-path owner. The architecture-review proposal also edits the target
chapter; this change adds a separate linked section without adopting its proposal. The
pattern-schema authoring and runner Evidence PRs retain their existing scope.

## Harness² follow-through

The independently runnable /07 investigation evaluates propose–probe–compose as a source of
reviewed profile proposals. It is not an AX adapter or a production optimization loop.
It qualifies immutable bundle identity, independent holdouts, grading-data isolation and
whole-experiment accounting through deterministic fixtures. Existing improvement-proposal,
review and profile-adoption owners retain promotion; no installed guardrail or live attempt
can be modified by a generated composition. Core /01–05 remain independent of /06–07.

## Kubernetes verifier follow-on — 19 October 2026

[Brief 08](brief-08-qualify-a-kubernetes-verification-runner-through-the-existing-supervisor.md)
adds one executor profile through the existing supervisor after /03 and graph-execution/21,
/25 (wave 12). It does not block the interim local evidence pilot. Offline adapter proof
and later disposable-cluster qualification are distinct. That authoring did not activate the stream or a cluster profile.
Stream admission under amendment 27 takes effect on the maintainer's merge of
[PR #4349](https://github.com/medici-finance/assay/pull/4349); it activates no cluster
profile, and separate profile and deployment gates remain.

Waves recalculated 2026-12-03 (#7811): /08 is wave 14, after graph-execution/21 (wave 9) and
/25 (wave 13).

## Interactive Kubernetes standing profile — 20 October 2026

[Amendment 28](../../proposals/non-ci-architecture/28-interactive-kubernetes-desks.md)
routes new /09 after /03 and graph-execution/27 (wave 9), without graph-execution/21 or /25.
Existing /08 additionally follows /09 for shared transport, retaining its distinct bounded
verifier Job restrictions and controller/publication prerequisites. /09 -> desk-containers/28
-> /29 supplies the in-cluster operator and complete five-role qualification. No native
Windows dependency or second runtime owner. Current optimization, custody and unknown-stop
contracts remain. Authoring /09 did not activate a profile, and neither does stream
activation under amendment 27, which takes effect on the maintainer's merge of
[PR #4349](https://github.com/medici-finance/assay/pull/4349); /09's individual human
decision and qualification requirements remain.

Waves recalculated 2026-12-03 (#7811): /09 is wave 11, after /03 and graph-execution/27 (both
wave 10).


## Desk-instance amendment — 25 October 2026

The [requested instance contract](../../proposals/non-ci-architecture/30-desk-instances-and-rolling-replacement.md) amends unfinished owner briefs (completed ones are left unchanged; unfinished or new owner briefs carry their deltas) without changing lifecycle status or completed Evidence. R2/R3 exact instance ownership and approximate role pacing → standing clients (graph-execution/27) → desired-population adapter (desk-containers/33) → lifecycle/Kubernetes consumers. API contract work can proceed against the declared versioned shape; runtime activation still requires its actual dependencies and independent qualification. Paused instances and draining predecessors remain part of pickup/retirement inventory.

## Pi Durable runner investigation — 22 October 2026

[Brief 10](brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md)
adds a wave-1 offline experiment after the implemented graph-execution/20 runner contract.
The fresh source check at `ecc895ce2dd5989ff2119fb7aeeed5e1e0b8761e` found the runner kit
and no supervisor or workflow implementation; those absent components are not its first
blocker. Stream admission under amendment 27 activates no runtime or profile, and this brief adds none.

The experiment uses real Pi durable tasks with scripted models and synthetic effects to
produce a go/no-go/unknown decision, recovery evidence and a concrete omission/deletion
map. It has no managed store/profile, provider call, deployment or default adapter change.
Graph-execution/22 and /26 retain adapter/supervisor ownership and can proceed independently.
A favorable report is optional input to those owners and agent-execution/01, /03-04; it
does not satisfy their qualification or activation obligations. Vercel World hosting was
a separately labeled optional arm within the same cap, not another scheduler. The pilot did
not run it; brief 11 below carries the separately capped comparison.

```text
graph-execution/20 (existing runner contract) -> 10 offline Pi investigation (wave 1)
                                              -> optional source/evidence input to /22, /26, /01, /03-04
```

The second arrow is an advisory handoff, not a new hard dependency on core runtime work.
No live trial or performance/savings claim is created by this authoring change.

## Vercel durable-harness evaluation — 22 October 2026

[Brief 11](brief-11-evaluate-vercel-durable-harness-hosting-against-the-pi-runner-baseline.md)
adds a wave-2 offline evaluation after /10's plain-Pi baseline and conformance workload.
It compares the public World-backed Pi adapter with the same dependency tuple and inputs,
covering queued recovery, real competing writers, stale effects, read-only observation,
unknown cancellation, replay cost and honest backend portability. /10 ran no Vercel arm, so
there is no earlier Vercel-arm evidence to reuse; no second Pi pilot is commissioned.

```text
graph-execution/20 -> 10 Pi baseline -> 11 World-host evaluation (wave 2)
                                            -> optional evidence for /22, /26, /01, /03-04
```

The final arrow is advisory, not a new hard dependency of core runtime work. Local World
feasibility, incremental simplification and managed portability have separate verdicts.
Postgres/hosted behavior is source-classified only; a local result grants no runtime-store,
Kubernetes, Sandbox or profile adoption. Stream admission under amendment 27 activates no
runtime or profile, and existing approval, verification and activation owners are unchanged.

## Independent session research

[Brief 12](brief-12-evaluate-ahp-session-access.md) compares Agent Host Protocol with
existing terminal access, planned Cell API work and a hypothetical Cockpit conversation
view, which the briefs read for this study did not plan as of 2026-12-18. It can run in wave 1
without either durable runner evaluation. The outcome informs a separate adoption decision.
