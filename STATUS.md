<!-- GENERATED FILE — do not edit. Source of truth: docs/streams/*/README.md.
     Regenerate: run statusgen against this repo root — installed release binary `statusgen --root .`, or `go run . --root ..` from statusgen/ inside the assay repo. Channels + pin spec: docs/distribution.md, section: The .assay-versions pin file -->

# Project Status

_Repo: `medici-finance/assay` — this board covers the streams in this repo only; sibling repos have their own._

## Roll-up

### Platform

| Stream | Priority | Status | Briefs done | Last touched | Notes |
|---|---|---|---|---|---|
| [agent-execution](docs/streams/agent-execution/README.md) | P2 | active | 0/12 | 2026-12-22 |  |
| [apps-installer](docs/streams/apps-installer/README.md) | P1 | active | 2/10 | 2026-12-18 |  |
| [build-less-brittle](docs/streams/build-less-brittle/README.md) | P0 | active | 8/15 | 2026-12-22 |  |
| [cell-api](docs/streams/cell-api/README.md) | P2 | active | 0/11 | 2026-12-18 |  |
| [cellctl-windows](docs/streams/cellctl-windows/README.md) | P1 | active | 0/8 | 2026-11-06 |  |
| [comms-core](docs/streams/comms-core/README.md) | P1 | active | 1/4 | 2026-12-16 |  |
| [composability](docs/streams/composability/README.md) | P2 | active | 3/6 | 2026-12-05 |  |
| [contributor-trust](docs/streams/contributor-trust/README.md) | P1 | active | 1/9 | 2026-12-18 |  |
| [derived-board](docs/streams/derived-board/README.md) | P1 | active | 4/12 | 2026-12-22 |  |
| [desk-containers](docs/streams/desk-containers/README.md) | P2 | active | 3/46 | 2026-12-22 |  |
| [desk-supervision](docs/streams/desk-supervision/README.md) | P2 | active | 10/37 | 2026-12-22 |  |
| [desk-tools](docs/streams/desk-tools/README.md) | P2 | active | 16/71 | 2026-12-23 | 1 withdrawn |
| [desktools-go-git](docs/streams/desktools-go-git/README.md) | P2 | active | 5/8 | 2026-12-05 |  |
| [desktools-v2](docs/streams/desktools-v2/README.md) | P2 | active | 5/67 | 2026-12-22 | 15 withdrawn |
| [forge-gitlab](docs/streams/forge-gitlab/README.md) | P2 | active | 12/18 | 2026-12-19 |  |
| [forge-neutral](docs/streams/forge-neutral/README.md) | P1 | active | 6/56 | 2026-12-22 |  |
| [graph-execution](docs/streams/graph-execution/README.md) | P1 | active | 4/41 | 2026-12-22 |  |
| [harness-portability](docs/streams/harness-portability/README.md) | P2 | active | 5/17 | 2026-12-22 |  |
| [intake-class-routing](docs/streams/intake-class-routing/README.md) | P1 | active | 0/5 | 2026-12-22 |  |
| [iso-9001](docs/streams/iso-9001/README.md) | P2 | active | 4/11 | 2026-12-05 |  |
| [measured-status](docs/streams/measured-status/README.md) | P1 | active | 0/6 | 2026-12-05 |  |
| [milestone-support](docs/streams/milestone-support/README.md) | P2 | active | 1/14 | 2026-12-22 |  |
| [performance-collection](docs/streams/performance-collection/README.md) | P2 | active | 0/9 | 2026-12-03 |  |
| [quality](docs/streams/quality/README.md) | P2 | active | 16/19 | 2026-11-02 |  |
| [review-profiles](docs/streams/review-profiles/README.md) | P2 | active | 0/6 | 2026-12-16 |  |
| [statusgen](docs/streams/statusgen/README.md) | P2 | active | 12/56 | 2026-12-22 |  |
| [test-fixture-isolation](docs/streams/test-fixture-isolation/README.md) | P1 | active | 0/11 | 2026-12-13 |  |
| [tool-refactoring](docs/streams/tool-refactoring/README.md) | P1 | active | 0/11 | 2026-11-25 |  |
| [verification-handoff](docs/streams/verification-handoff/README.md) | P2 | active | 0/6 | 2026-12-03 |  |
| [verifyrun-services](docs/streams/verifyrun-services/README.md) | P2 | active | 0/5 | 2026-12-22 |  |
| [windows-port](docs/streams/windows-port/README.md) | P2 | active | 9/18 | 2026-12-21 |  |

### Stuck auto-flips (59)

_gate:model briefs at `verified` that the model auto-flip has not moved to `done`. See docs/board-stuck-autoflips.md._

| Brief | Title | Waiting | Flip result |
|---|---|---|---|
| [agent-execution/01](docs/streams/agent-execution/README.md) | Qualified harness, model and backend capability contract | 24d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [agent-execution/02](docs/streams/agent-execution/README.md) | Prepared-environment receipts and reusable workspace port | 3d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [build-less-brittle/05](docs/streams/build-less-brittle/README.md) | Worker two-strikes: the second fix in a class becomes a design note; PR bodies report measured weight | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [build-less-brittle/06](docs/streams/build-less-brittle/README.md) | Design-fit review stage: right layer, should it exist, what does it replace — before correctness; advisory at landing, blocking by a later recorded decision | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [build-less-brittle/09](docs/streams/build-less-brittle/README.md) | Brittle investigation: a strong-tier task template that reads the original intent and the issues found, and recommends reconcile, redesign or accept | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [build-less-brittle/11](docs/streams/build-less-brittle/README.md) | Regression tests are a ratchet: every fix ships a tagged bug-reproducing test, a tagged test leaves only with a Retires-test: trailer, and a report lists what left untagged for review to judge | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [build-less-brittle/14](docs/streams/build-less-brittle/README.md) | Bind consumer acceptance obligations to immutable delivery provenance before post-merge dispatch | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [cell-api/08](docs/streams/cell-api/README.md) | Build the deskd binary and image from public source through the Makefile | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [derived-board/11](docs/streams/derived-board/README.md) | Preserve incomplete delivery in the audited board cohort | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-containers/05](docs/streams/desk-containers/README.md) | docker-compose definition for the five desks | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-containers/06](docs/streams/desk-containers/README.md) | Kubernetes manifests for the five desks | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-supervision/18](docs/streams/desk-supervision/README.md) | Enforce repair reservations at worker dispatch | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-supervision/19](docs/streams/desk-supervision/README.md) | Persist review findings and apply the existing round cap across sessions | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-supervision/27](docs/streams/desk-supervision/README.md) | Verify-outcome records carry join keys — delivering PRs, verifier tier and timing, per-row results — and every failure a blocker kind | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-tools/15](docs/streams/desk-tools/README.md) | `deskdispatch --dry-run --worktree <path>` — render the prompt against an operator-supplied home | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-tools/23](docs/streams/desk-tools/README.md) | Opt-in local usage + timing telemetry — a per-invocation perf record with a 7-day history, and `deskperf` to read it | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-tools/28](docs/streams/desk-tools/README.md) | Role-keyed verdict signing (deskverdict --key) + the R-7 clause-4 cross-repo scan-delta verify path | 3d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-tools/37](docs/streams/desk-tools/README.md) | Review workflow semantic oracle and matched cost baseline | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desk-tools/68](docs/streams/desk-tools/README.md) | One tracking/deliverable resolver for desk verbs | 3d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-go-git/06](docs/streams/desktools-go-git/README.md) | migrate push + retire ambient-credential machinery + preflight transport probe | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-go-git/08](docs/streams/desktools-go-git/README.md) | flip the drop-the-binary CI gate to failing + assert CVE floor + file the follow-on | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/05](docs/streams/desktools-v2/README.md) | the push guards judge the remote actually being pushed to — deskpushguard base ref (#1201) and insteadOf in the push-transport gate (#884) | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/09](docs/streams/desktools-v2/README.md) | purpose-built access-pattern query operations (one tuned snapshot, not N per-item calls) | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/12](docs/streams/desktools-v2/README.md) | platform compatibility suite — Windows and GitLab semantics as pure-logic tests runnable on Linux/macOS | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/14](docs/streams/desktools-v2/README.md) | regression floor — the behavior the desk tools pass today, pinned as tests seeded from resolved issues, which desktools-v2 must keep green | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/15](docs/streams/desktools-v2/README.md) | Cobra and Viper foundation and complete CLI migration routing | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/46](docs/streams/desktools-v2/README.md) | Migrate the release and provenance verbs to Cobra and Viper | 33d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [desktools-v2/61](docs/streams/desktools-v2/README.md) | Version shared performance boundaries and keep legacy reports comparable | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [forge-gitlab/13](docs/streams/forge-gitlab/README.md) | Board reads degrade per row, never per sweep — the GitLab empty-field class | 24h | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/02](docs/streams/graph-execution/README.md) | Workflow-pattern schema, node contract, and the implementation and research patterns | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/04](docs/streams/graph-execution/README.md) | Recovery contract for effect-bearing nodes in drainloop | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/09](docs/streams/graph-execution/README.md) | Versioned workflow instances and shared identity | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/20](docs/streams/graph-execution/README.md) | Shared loop-admin runner protocol and offline conformance kit | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/28](docs/streams/graph-execution/README.md) | Verifier domain contracts with qualified identities and candidate-bound acceptance | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/29](docs/streams/graph-execution/README.md) | Old and new regression floor for the verifier domain contracts | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/30](docs/streams/graph-execution/README.md) | Derived evaluation context and bounded validity | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/32](docs/streams/graph-execution/README.md) | Investigate criterion-level evidence freshness | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/34](docs/streams/graph-execution/README.md) | Signal input, signal classes and decision options in the workflow-pattern schema | 7d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [graph-execution/45](docs/streams/graph-execution/README.md) | A named consumer starts from a receipt for the producer's landed delivery | 7d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [harness-portability/06](docs/streams/harness-portability/README.md) | Codex packaging — generated manifest, coverage rule, install path | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [iso-9001/03](docs/streams/iso-9001/README.md) | A finding closes on a fired control — the corrective-action effectiveness record | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [measured-status/03](docs/streams/measured-status/README.md) | Derive the commsloop router's risk field from the envelope instead of hardcoding false, or record why false is sound — restore the risk:yes->tier:human backstop | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [measured-status/04](docs/streams/measured-status/README.md) | statusgen --lint: derive stale-FAIL vs missing-card from commit dates, and route each state to the verify desk instead of nudging a worker to hand-file a sign-off | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [milestone-support/03](docs/streams/milestone-support/README.md) | Load and validate versioned milestone records | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [milestone-support/04](docs/streams/milestone-support/README.md) | Add negotiated brief schema and prefixed authoring | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [milestone-support/05](docs/streams/milestone-support/README.md) | Build the combined milestone and brief dependency graph | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [milestone-support/11](docs/streams/milestone-support/README.md) | Project milestone state into stream views and deskboard | 31d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [quality/19](docs/streams/quality/README.md) | qualgen re-fix metric — SZZ-traced fixes that repeat a defect an earlier fix already addressed | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/15](docs/streams/statusgen/README.md) | Extract canonical eligibility and coverage evaluation API | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/17](docs/streams/statusgen/README.md) | `--scan-issues`: a `risk:high` label derives `gate: human` on the issue's placeholder (`risk:med` does not) | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/18](docs/streams/statusgen/README.md) | `--scan-issues`: print a notice when an open issue derives `gate: human` and its placeholder reads `gate: model` (detect only, no write) | 3h | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/19](docs/streams/statusgen/README.md) | Context handoff contracts and synthetic fixtures | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/20](docs/streams/statusgen/README.md) | Offline future-state resolver with receipt and amendment validation | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/21](docs/streams/statusgen/README.md) | Author skills consume the shared context handoff | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/22](docs/streams/statusgen/README.md) | Product target records and compatible requirement parsing | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/23](docs/streams/statusgen/README.md) | Product target binding and context drift assessment | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/24](docs/streams/statusgen/README.md) | Portfolio allocation and capacity accounting | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [statusgen/26](docs/streams/statusgen/README.md) | Extend statusgen phase measurements through the shared performance recorder | 25h | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |
| [windows-port/00](docs/streams/windows-port/README.md) | Build-tag split for the unix-only syscall sites in statusgen and desk-tools | 37d | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |

## Parked

_Shelved streams: excluded from Next-up and every dispatch view, briefs kept. Re-activate by flipping the README `status:` back to `active` (subject to the active-stream cap)._

| Stream | Priority | Briefs | Last touched |
|---|---|---|---|
| [audit-pack-example](docs/streams/audit-pack-example/README.md) | P2 | 0/1 | 2026-09-20 |
| [auto-triage](docs/streams/auto-triage/README.md) | P2 | 0/4 | 2026-11-01 |
| [brief-quality](docs/streams/brief-quality/README.md) | P1 | 1/9 | 2026-11-02 |
| [ci-tooling](docs/streams/ci-tooling/README.md) | P2 | 0/7 | 2026-10-20 |
| [continuing-operations](docs/streams/continuing-operations/README.md) | P2 | 0/2 | 2026-11-01 |
| [delivery-profiles](docs/streams/delivery-profiles/README.md) | P2 | 0/7 | 2026-12-03 |
| [desk-improvement](docs/streams/desk-improvement/README.md) | P2 | 0/10 | 2026-10-20 |
| [fresh-views](docs/streams/fresh-views/README.md) | P2 | 0/6 | 2026-09-17 |
| [server-controls](docs/streams/server-controls/README.md) | P2 | 0/5 | 2026-10-20 |

## Next up

> **DRIVE NOT APPLIED.** drive manifest(s) rejected: build-less-brittle, desktools-v2. The board generated normally with **zero** drive boost — a malformed, expired, or over-concurrent drive manifest is fail-neutral by design and can never freeze the board (see `--lint` WARN lines).

> **Already delivered or re-homed — held out of dispatch (1):** desk-tools/70 → already-merged-unflipped (merged PR #9615, Brief: trailer). Each is a board-honesty finding on strong evidence (a merged PR whose `Brief:` trailer names it, or a pointer row whose brief file is gone); reconcile or retire the row to clear it.

> **Delivered, record owed — held out of dispatch (12 in active streams):** desk-tools/43, desk-tools/49, desk-tools/52, desktools-v2/30, desktools-v2/35, desktools-v2/70, desktools-v2/76, forge-neutral/52, forge-neutral/53, statusgen/27, statusgen/28, statusgen/32. A merged PR delivered each one; the reconcile holds the row on a missing design record, decision issue or ruling. The missing item, the next act and its owner are in `## Delivered, record owed` below, which also lists rows in streams that are not active.

_Next-up: 19 of 31 eligible — 12 held back (per-stream caps; span-of-control cap 20 not reached). Overflow is itself an alarm (EEMUA-191): clear WIP before pulling more._

_Held by per-stream caps: 12 brief(s) across 3 stream(s) — top: desktools-v2. By stream: desktools-v2 (8), statusgen (3), desk-tools (1). A stream at its dispatch cap (perStreamCap 4, a declared max-concurrent, or in-flight claims) offers nothing more until a claiming branch or PR clears — this backlog is capped here, not drained._

| Stream | Brief | Wave | Score |
|---|---|---|---|
| test-fixture-isolation | 01 — Shared explicit fixture environment [exec:strong] | 0 | 7080 |
| forge-neutral | 18 — statusgen off gh — one desk-tools read verb on the seam, offline lint by default, one git walk [exec:strong] | 5 | 3800 |
| build-less-brittle | 15 — Witness inputs are recorded, not parsed [exec:strong] | 0 | 3300 |
| build-less-brittle | 13 — Incident-time refactor by an agent, with one human residue: the strong-tier session runs the investigation, assembles the oracle, drafts the refactor PR, and asks the driver exactly one typed decision, only for what the record does not settle [exec:strong] | 6 | 3090 |
| derived-board | 07 — this repo's rollout — brief-v2 migration, scheduled reconcile, historical backfill as a drift-report PR; --backfill kept for the reconcile verb | 4 | 2300 |
| desk-containers | 36 — Verifier admits only declared dev-env names, attests names and digest, redacts values [exec:strong] [receipt cr1-bcffe0fd8bf920ff1587a0cc] | 2 | 2300 |
| desktools-v2 | 25 — Migrate deskapps to Cobra and Viper [exec:strong] | 3 | 1800 |
| desktools-v2 | 49 — Migrate the harness and version guard CLIs to Cobra and Viper [exec:strong] | 3 | 1800 |
| milestone-support | 10 — Enforce milestone capabilities at dispatch and pickup [exec:strong] | 6 | 1800 |
| desk-containers | 45 — An unattended maintenance class in the cell-operation contract, with cellctl gc as its only member [exec:strong] | 8 | 1500 |
| desk-tools | 60 — Operate is human, and the gate ladder — what an agent fleet owns, what a human owns, and the written condition under which a human gate may ever widen (every threshold recorded as not set) | 1 | 1300 |
| desk-tools | 67 — Pin the verdict transcriber's trust anchors in a committed file [exec:strong] | 1 | 1300 |
| forge-gitlab | 16 — The review-tick conformance walk — one live GitLab review tick, every verb, zero hand-built calls [exec:strong] | 5 | 1300 |
| statusgen | 34 — One owned scratch path for Verify rows [exec:strong] | 1 | 1300 |
| statusgen | 45 — Prepare an offline fail-first cache for the selected delivery [exec:strong] | 1 | 1300 |
| desk-containers | 40 — Host-surface role secrets — per-role OS identity launch and its verified checks [exec:strong] | 10 | 1260 |
| desk-tools | 66 — Let the coordinator desk waive the changelog check on briefs-only PRs, and make the gate read who applied the label [exec:strong] | 1 | 1240 |
| statusgen | 47 — Hold the start: refuse to begin a gated brief whose design record or ruling is missing [exec:strong] | 1 | 1180 |
| desk-tools | 54 — Ship one normalised claim-sweep helper and make a claim-gone verdict paste its command [exec:strong] | 1 | 1090 |

## Waiting on a delivery

_A consumer whose producer declares a `handoffs:` entry for it starts from a consumer receipt for the producer's landed delivery, before the producer is verified. Each row is one handoff edge: the receipt digest and landing commit, or the one hold code and its owner. Offline the edge is could-not-check and the consumer waits as before._

| Consumer | Producer | Receipt or hold | Owner | Next act |
|---|---|---|---|---|
| desk-containers/36 | desk-containers/35 | receipt `cr1-bcffe0fd8bf920ff1587a0cc` @ `36e5ce9` (row 1 pass exit=0) | consumer's worker | pick up; the first consumer test runs against the landing commit |
| forge-neutral/44 | forge-neutral/42 | could-not-check (`delivery-unreadable`) | — | fix the named reason, then re-derive |

## Delivered, record owed (12)

_A merged PR delivered each row, but the reconcile holds it: writing it to `implemented` would add a lint PROBLEM (spec/lifecycle-v1.md §4.4 design record, §4.5 decision issue and ruling). The row is not written and is held out of Next-up. This section reports and routes; it changes no gate. A row no live brief waits on is named but not routed (records are back-filled on demand, per #5145)._

| Brief | Row | Delivery PR | Missing | Next act | Owner |
|---|---|---|---|---|---|
| desk-tools/43 | todo | PR #4311 | design record; ruling on decision issue #6709 | rule on #6709 in one comment naming desk-tools/43 and DR-desk-tools-43; the desk then lands the record, design: and ruling: in one push | driver |
| desk-tools/49 | todo | PR #4229 | design record; ruling on decision issue #5835 | rule on #5835 in one comment naming desk-tools/49 and DR-desk-tools-49; the desk then lands the record, design: and ruling: in one push | driver |
| desk-tools/52 | todo | PR #4898 | design record; ruling on decision issue #4890 | rule on #4890 in one comment naming desk-tools/52 and DR-desk-tools-52; the desk then lands the record, design: and ruling: in one push | driver |
| desktools-v2/30 | todo | PR #3155 | design record | post a comment on #4398 naming DR-desktools-v2-30 (registers-v1 §7.5 condition 5: a ruling that names only the brief does not corroborate the record); the desk then lands design: and ruling: in one push | driver |
| desktools-v2/35 | todo | PR #4553 | design record; ruling on decision issue #4552 | rule on #4552 in one comment naming desktools-v2/35 and DR-desktools-v2-35; the desk then lands the record, design: and ruling: in one push | driver |
| desktools-v2/70 | todo | PR #4074 | design record | held: not blocking (per #5145) | — |
| desktools-v2/76 | todo | PR #4846 | ruling on decision issue #4655 | held: not blocking (per #5145) | — |
| forge-neutral/52 | todo | PR #5423 | design record | held: not blocking (per #5145) | — |
| forge-neutral/53 | todo | PR #5421 | ruling on decision issue #5410 | held: not blocking (per #5145) | — |
| statusgen/27 | todo | PR #4134 | design record; ruling on decision issue #5854 | rule on #5854 in one comment naming statusgen/27 and DR-statusgen-27; the desk then lands the record, design: and ruling: in one push | driver |
| statusgen/28 | todo | PR #4140 | design record; ruling on decision issue #5855 | rule on #5855 in one comment naming statusgen/28 and DR-statusgen-28; the desk then lands the record, design: and ruling: in one push | driver |
| statusgen/32 | todo | PR #4137 | design record; ruling on decision issue #5836 | rule on #5836 in one comment naming statusgen/32 and DR-statusgen-32; the desk then lands the record, design: and ruling: in one push | driver |

## Intake queue

_0 untriaged entries — the front door is clear._

## Awaiting verification / review (30 for the desk · 57 for the driver · 65 for workers · 43 for an operator · 57 runner-pending — of 255 total; 3 could-not-check)

_Gate-queue ordered by score: priorityWeight + staleness×stalenessPerDay + valueWeight + unblocksWeight×blockedCount. The weights are an evolving heuristic (F-09 discipline) — not a claim of truth. Board bucketed by owner (docs/board.md): four owned queues — the driver's human gate, workers' implementer rework, an operator's environment-blocked rows, and runner-pending rows CI or the verify runner moves — then the desk's judgement queue. Each row names its owner and its next act; a row whose inputs cannot be read is could-not-check, never a bucket. Paused and parked streams are not bucketed and count only in the total._

_`done‡` / `verified‡` = closed over an **UNRUN risk-bearing Verify row**: a live/mutating check with no completed Evidence row behind it. UNRUN is DERIVED from Verify-vs-Evidence coverage — a row counts as run only when an Evidence row names it with a date and a runner, so silence reads as unrun. `--lint` names each one and whether it was routed to a follow-up._

### Awaiting human gate (57)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| graph-execution | 03 [exec:strong] | implemented | 19300 | 34 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| forge-neutral | 36 [exec:strong] | implemented | 18800 | 33 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite medici-finance/assay#7036 | — | — |
| desk-containers | 02 | implemented | 15800 | 29 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#900 | — | — |
| desk-containers | 15 [exec:strong] | implemented | 15800 | 29 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#7429 | — | — |
| desk-tools | 45 [exec:strong] | implemented | 14800 | 27 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite #4905 | — | — |
| forge-neutral | 01 [exec:strong] | implemented | 9800 | 15 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite medici-finance/assay#1800 | — | — |
| desk-containers | 18 [exec:strong] | implemented | 7800 | 13 | 37d | driver | human action, cite medici-finance/assay#5472 | — | — |
| desktools-v2 | 63 [exec:strong] | implemented | 7800 | 13 | 37d | driver | sign off the PASS verdict (no sign-off card is raised for this brief) | — | — |
| forge-neutral | 20 [exec:strong] | implemented | 7300 | 10 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| milestone-support | 02 [exec:strong] | implemented | 7300 | 12 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#5489 | — | — |
| forge-neutral | 21 [exec:strong] | implemented | 6800 | 9 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite medici-finance/assay#1800 | — | — |
| forge-neutral | 02 [exec:strong] | implemented | 6300 | 8 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite medici-finance/assay#1800 | — | — |
| forge-neutral | 07 [exec:strong] | implemented | 5300 | 6 | 37d | driver | resolve the recorded blocker before sign-off: hold (check-definition), cite medici-finance/assay#1281 | — | — |
| windows-port | 00 | verified | 5300 | 8 | 37d | driver | human action, cite medici-finance/assay#9040 | 2026-10-19 assay-verifier-app[bot] @ 8bc28e8edf84 (claude-opus-5-5) | — |
| apps-installer | 02 [exec:strong] | implemented | 4800 | 5 | 37d | driver | human action, cite medici-finance/assay#2811 | — | — |
| desk-containers | 26 | implemented | 4800 | 7 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#2940 | — | — |
| verification-handoff | 01 [exec:strong] | implemented | 4800 | 7 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#8272 | — | — |
| forge-neutral | 34 [exec:strong] | implemented | 4300 | 4 | 37d | driver | resolve the recorded blocker before sign-off: hold (check-definition), cite medici-finance/assay#2475 | — | — |
| milestone-support | 06 [exec:strong] | implemented | 4300 | 6 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite medici-finance/assay#6656 | — | — |
| milestone-support | 08 [exec:strong] | implemented | 4300 | 6 | 35d | driver | sign off the PASS verdict (no sign-off card is raised for this brief) | — | — |
| verification-handoff | 03 [exec:strong] | implemented | 3800 | 5 | 37d | driver | sign off the PASS verdict (no sign-off card is raised for this brief) | — | — |
| apps-installer | 10 | implemented | 3300 | 2 | 37d | driver | human action, cite medici-finance/assay#8086 | — | — |
| derived-board | 04 | implemented | 3300 | 2 | 37d | driver | human action, cite #1175 | — | — |
| windows-port | 03 [exec:strong] | implemented | 3300 | 4 | 37d | driver | sign off the PASS verdict (no sign-off card is raised for this brief) | — | — |
| milestone-support | 09 [exec:strong] | implemented | 3280 | 4 | 28d | driver | close the sign-off card | — | — |
| desk-containers | 35 [exec:strong] | implemented | 3110 | 4 | 11d | driver | human action, cite medici-finance/assay#6615 | — | — |
| desktools-v2 | 60 [exec:strong] | implemented | 2800 | 3 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| forge-neutral | 09 [exec:strong] | implemented | 2800 | 1 | 37d | driver | resolve the recorded blocker before sign-off: hold (check-definition), cite medici-finance/assay#1281 | — | — |
| forge-neutral | 13 [exec:strong] | implemented | 2800 | 1 | 37d | driver | resolve the recorded blocker before sign-off: hold (environment), cite medici-finance/assay#1800 | — | — |
| apps-installer | 08 [exec:strong] | implemented | 2300 | 0 | 37d | driver | close the sign-off card | — | — |
| desktools-v2 | 45 [exec:strong] | implemented | 2300 | 2 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| forge-neutral | 15 [exec:strong] | implemented | 2300 | 0 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| forge-neutral | 19 [exec:strong] | implemented | 2300 | 0 | 37d | driver | human action, cite medici-finance/assay#997 | — | — |
| measured-status | 01 | implemented | 2300 | 0 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| measured-status | 02 [exec:strong] | implemented | 2300 | 0 | 37d | driver | human action, cite #4730 | — | — |
| milestone-support | 12 [exec:strong] | implemented | 2070 | 2 | 7d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#9173 | — | — |
| desktools-v2 | 19 [exec:strong] | implemented | 1800 | 1 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| desktools-v2 | 44 [exec:strong] | implemented | 1800 | 1 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| desktools-v2 | 47 [exec:strong] | implemented | 1800 | 1 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| forge-gitlab | 11 [exec:strong] | implemented | 1800 | 1 | 37d | driver | human action, cite medici-finance/assay#1794 | — | — |
| statusgen | 49 [exec:strong] | implemented | 1570 | 1 | 7d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#8983 | — | — |
| desk-containers | 34 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#6301 | — | — |
| desk-supervision | 09 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#1185 | — | — |
| desk-supervision | 20 [exec:strong] | implemented | 1300 | 0 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#3765 | — | — |
| desk-supervision | 21 [exec:strong] | implemented | 1300 | 0 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#3764 | — | — |
| desk-tools | 29 [exec:strong] | implemented | 1300 | 0 | 37d | driver | sign off the PASS verdict (no sign-off card is raised for this brief) | — | — |
| desk-tools | 57 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#7712 | — | — |
| desktools-v2 | 72 | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| forge-gitlab | 05 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#1794 | — | — |
| forge-gitlab | 12 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#1794 | — | — |
| harness-portability | 09 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#1834 | — | — |
| harness-portability | 10 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#1834 | — | — |
| iso-9001 | 06 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#7869 | — | — |
| statusgen | 05 [exec:strong] | implemented | 1300 | 0 | 37d | driver | human action, cite medici-finance/assay#1785 | — | — |
| statusgen | 09 | implemented | 1300 | 0 | 37d | driver | resolve the recorded blocker before sign-off: hold (no recognised kind), no blocker ref recorded | — | — |
| statusgen | 16 [exec:strong] | implemented | 1300 | 0 | 37d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#3398 | — | — |
| statusgen | 51 [exec:strong] | implemented | 1050 | 0 | 5d | driver | resolve the recorded blocker before sign-off: hold (human-action), cite medici-finance/assay#9050 | — | — |

### Awaiting implementer rework (65)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| graph-execution | 40 [exec:strong] | implemented | 24300 | 44 | 35d | worker | fix, cite medici-finance/assay#6583 | — | — |
| graph-execution | 36 [exec:strong] | implemented | 22300 | 40 | 34d | worker | fix, cite medici-finance/assay#7602 | — | — |
| forge-neutral | 47 [exec:strong] | implemented | 14800 | 25 | 35d | worker | fix, cite medici-finance/assay#5377 | — | — |
| forge-neutral | 48 [exec:strong] | implemented | 14200 | 24 | 20d | worker | fix, cite medici-finance/assay#8409 | — | — |
| desk-tools | 40 [exec:strong] | implemented | 11300 | 20 | 35d | worker | fix, cite medici-finance/assay#4560 | — | — |
| desk-tools | 41 [exec:strong] | implemented | 11300 | 20 | 35d | worker | fix, cite medici-finance/assay#4560 | — | — |
| desktools-v2 | 58 [exec:strong] | implemented | 11300 | 20 | 35d | worker | fix, cite medici-finance/assay#6099 | — | — |
| forge-neutral | 55 [exec:strong] | implemented | 10800 | 17 | 37d | worker | fix, cite medici-finance/assay#5752 | — | — |
| forge-neutral | 57 [exec:strong] | implemented | 10800 | 17 | 37d | worker | fix, cite medici-finance/assay#5817 | — | — |
| desk-containers | 08 [exec:strong] | implemented | 10300 | 18 | 37d | worker | fix, cite medici-finance/assay#1920 | — | — |
| desk-containers | 16 [exec:strong] | implemented | 8300 | 14 | 37d | worker | fix, cite medici-finance/assay#8137 | — | — |
| desk-containers | 17 [exec:strong] | implemented | 8300 | 14 | 37d | worker | fix, cite medici-finance/assay#9418 | — | — |
| statusgen | 36 [exec:strong] | implemented | 8300 | 14 | 37d | worker | fix, cite medici-finance/assay#5684 | — | — |
| desktools-v2 | 64 [exec:strong] | implemented | 6800 | 11 | 37d | worker | fix, cite medici-finance/assay#3778 | — | — |
| contributor-trust | 02 [exec:strong] | implemented | 4800 | 5 | 37d | worker | fix, cite medici-finance/assay#5210 | — | — |
| derived-board | 03 [exec:strong] | implemented | 4800 | 5 | 37d | worker | fix, cite medici-finance/assay#4173 | — | — |
| tool-refactoring | 01 [exec:strong] | implemented | 4800 | 5 | 31d | worker | fix, cite medici-finance/assay#1702 | — | — |
| forge-neutral | 49 [exec:strong] | implemented | 4300 | 4 | 37d | worker | fix, cite medici-finance/assay#5564 | — | — |
| harness-portability | 04 [exec:strong] | implemented | 4300 | 6 | 37d | worker | fix, cite medici-finance/assay#1834 | — | — |
| comms-core | 02 [exec:strong] | implemented | 4060 | 4 | 6d | worker | fix, cite medici-finance/assay#9109 | — | — |
| forge-neutral | 04 [exec:strong] | implemented | 3800 | 3 | 37d | worker | fix, cite medici-finance/assay#1281 | — | — |
| statusgen | 44 [exec:strong] | implemented | 3800 | 5 | 35d | worker | fix, cite medici-finance/assay#7498 | — | — |
| tool-refactoring | 03 [exec:strong] | implemented | 3800 | 3 | 31d | worker | fix, cite medici-finance/assay#7389 | — | — |
| tool-refactoring | 05 [exec:strong] | implemented | 3300 | 2 | 31d | worker | fix, cite medici-finance/assay#7389 | — | — |
| tool-refactoring | 06 [exec:strong] | implemented | 3300 | 2 | 32d | worker | fix, cite medici-finance/assay#7389 | — | — |
| cell-api | 09 [exec:strong] | implemented | 2800 | 3 | 37d | worker | fix, cite medici-finance/assay#9246 | — | — |
| desk-containers | 09 [exec:strong] | implemented | 2800 | 3 | 37d | worker | fix, cite medici-finance/assay#7516 | — | — |
| desk-containers | 41 [exec:strong] | implemented | 2680 | 3 | 18d | worker | fix, cite medici-finance/assay#8389 | — | — |
| measured-status | 05 [exec:strong] | implemented | 2500 | 0 | 37d | worker | fix, cite #3038 | — | — |
| measured-status | 06 [exec:strong] | implemented | 2500 | 0 | 35d | worker | fix, cite medici-finance/assay#4170 | — | — |
| contributor-trust | 09 [exec:strong] | implemented | 2300 | 0 | 37d | worker | fix, cite medici-finance/assay#8832 | — | — |
| derived-board | 10 [exec:strong] | implemented | 2300 | 0 | 37d | worker | fix, cite medici-finance/assay#8973 | — | — |
| desk-containers | 10 [exec:strong] | implemented | 2300 | 2 | 37d | worker | fix, cite medici-finance/assay#2142 | — | — |
| desk-supervision | 13 [exec:strong] | implemented | 2300 | 2 | 37d | worker | fix, cite medici-finance/assay#9256 | — | — |
| desk-tools | 48 [exec:strong] | implemented | 2300 | 2 | 35d | worker | fix, cite medici-finance/assay#6977 | — | — |
| intake-class-routing | 04 [exec:strong] | implemented | 2300 | 0 | 35d | worker | fix, cite medici-finance/assay#6099 | — | — |
| intake-class-routing | 05 | implemented | 2300 | 0 | 35d | worker | fix, cite medici-finance/assay#7068 | — | — |
| verifyrun-services | 01 [exec:strong] | implemented | 2090 | 2 | 9d | worker | fix, cite medici-finance/assay#6099 | — | — |
| graph-execution | 08 [exec:strong] | implemented | 2070 | 0 | 7d | worker | fix, cite medici-finance/assay#9094 | — | — |
| agent-execution | 10 [exec:strong] | implemented | 1800 | 1 | 34d | worker | fix, cite medici-finance/assay#7553 | — | — |
| desk-tools | 34 [exec:strong] | implemented | 1800 | 1 | 31d | worker | fix, cite medici-finance/assay#7658 | — | — |
| desktools-go-git | 05 | implemented | 1800 | 1 | 37d | worker | fix, cite medici-finance/assay#8272 | — | — |
| desktools-go-git | 06 | verified | 1800 | 1 | 37d | worker | fix, cite medici-finance/assay#2337 | 2026-10-30 assay-verifier-app[bot] @ 40925e8233c8 (forge-identity) | — |
| harness-portability | 17 [exec:strong] | implemented | 1800 | 1 | 37d | worker | fix, cite medici-finance/assay#9420 | — | — |
| windows-port | 12 | implemented | 1800 | 1 | 37d | worker | fix, cite medici-finance/assay#8580 | — | — |
| desk-tools | 61 [exec:strong] | implemented | 1750 | 1 | 25d | worker | fix, cite medici-finance/assay#6978 | — | — |
| desktools-v2 | 48 [exec:strong] | implemented | 1590 | 1 | 9d | worker | fix, cite medici-finance/assay#6811 | — | — |
| desk-supervision | 08 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#9419 | — | — |
| desk-supervision | 36 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#4823 | — | — |
| desk-tools | 01 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#1546 | — | — |
| desk-tools | 02 | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#1792 — row 5 is a prose PR-body check the witness cannot execute (check-definition); row 1 environment flake #612/#1232; row 4 vacuous post-merge self-diff (#1657 class) | — | — |
| desk-tools | 03 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#1784 | — | — |
| desk-tools | 26 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#1446 | — | — |
| desk-tools | 31 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#1927 | — | — |
| desk-tools | 36 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#2688 | — | — |
| desk-tools | 56 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#6659 | — | — |
| desk-tools | 59 | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#8974 | — | — |
| desktools-v2 | 13 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#4700 | — | — |
| forge-gitlab | 18 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#5782 | — | — |
| statusgen | 40 [exec:strong] | implemented | 1300 | 0 | 37d | worker | fix, cite medici-finance/assay#2715 | — | — |
| desk-tools | 33 [exec:strong] | implemented | 1270 | 0 | 27d | worker | fix, cite medici-finance/assay#8580 | — | — |
| desk-tools | 55 [exec:strong] | implemented | 1210 | 0 | 22d | worker | fix, cite medici-finance/assay#9232 | — | — |
| desk-tools | 53 [exec:strong] | implemented | 1120 | 0 | 12d | worker | fix, cite medici-finance/assay#9202 | — | — |
| agent-execution | 07 [exec:strong] | implemented | 1030 | 0 | 3d | worker | fix, cite medici-finance/assay#9414 | — | — |
| statusgen | 50 [exec:strong] | implemented | 1020 | 0 | 2d | worker | fix, cite medici-finance/assay#9063 | — | — |

### Environment-blocked (43)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| desktools-v2 | 15 [exec:strong] | verified | 30300 | 58 | 37d | operator | environment blocker, cite medici-finance/assay#4823 | 2026-10-04 assay-verifier-app[bot] @ 5f5072d89b11 (claude-opus-5-5) | — |
| graph-execution | 41 [exec:strong] | implemented | 23780 | 43 | 28d | operator | environment blocker, cite medici-finance/assay#8271 | — | — |
| graph-execution | 13 [exec:strong] | implemented | 16300 | 28 | 37d | operator | environment blocker, cite medici-finance/assay#5048 | — | — |
| forge-neutral | 51 [exec:strong] | implemented | 15800 | 27 | 35d | operator | environment blocker, cite medici-finance/assay#6998 | — | — |
| forge-neutral | 50 [exec:strong] | implemented | 13800 | 23 | 35d | operator | environment blocker, cite medici-finance/assay#6851 | — | — |
| forge-neutral | 39 [exec:strong] | implemented | 13300 | 22 | 37d | operator | environment blocker, cite medici-finance/assay#1800 | — | — |
| desk-tools | 38 [exec:strong] | implemented | 12800 | 23 | 37d | operator | environment blocker, cite medici-finance/assay#4823 | — | — |
| forge-neutral | 33 [exec:strong] | implemented | 12800 | 21 | 37d | operator | environment blocker, cite medici-finance/assay#4823 | — | — |
| desktools-v2 | 66 [exec:strong] | implemented | 11800 | 21 | 37d | operator | environment blocker, cite medici-finance/assay#5112 | — | — |
| desk-supervision | 28 [exec:strong] | implemented | 11300 | 20 | 37d | operator | environment blocker, cite medici-finance/assay#4322 | — | — |
| desk-tools | 42 [exec:strong] | implemented | 10800 | 19 | 37d | operator | environment blocker, cite medici-finance/assay#1800 | — | — |
| graph-execution | 07 [exec:strong] | implemented | 7300 | 10 | 37d | operator | environment blocker, cite medici-finance/assay#9335 | — | — |
| cellctl-windows | 00 [exec:strong] | implemented | 5800 | 7 | 37d | operator | `$log = New-TemporaryFile; go test ./internal/celllaunch -run '^TestLaunchSpecRoundTrip$' -count=1 -v *> $log; if ($LASTEXITCODE -ne 0) { Get-Content $log; exit 1 }; if (-not (Select-String -Path $log -SimpleMatch '--- PASS: TestLaunchSpecRoundTrip ')) { exit 1 }; if (Select-String -Path $log -SimpleMatch '--- SKIP:') { exit 1 }` | — | — |
| graph-execution | 35 [exec:strong] | implemented | 3570 | 3 | 7d | operator | environment blocker, cite medici-finance/assay#4823 | — | — |
| review-profiles | 01 [exec:strong] | implemented | 3570 | 5 | 7d | operator | environment blocker, cite medici-finance/assay#4322 | — | — |
| build-less-brittle | 14 [exec:strong] | verified | 3300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#7292 | 2026-10-26 assay-verifier-app[bot] @ e07782de22a5 (forge-identity) | — |
| iso-9001 | 03 [exec:strong] | verified | 3300 | 4 | 37d | operator | environment blocker, cite medici-finance/assay#7662 | 2026-10-19 assay-verifier-app[bot] @ 810a5edf064b (claude-opus-5-5) | — |
| desk-supervision | 24 [exec:strong] | implemented | 2300 | 2 | 37d | operator | environment blocker, cite medici-finance/assay#7582 | — | — |
| desk-tools | 50 [exec:strong] | implemented | 2300 | 2 | 35d | operator | environment blocker, cite medici-finance/assay#7036 | — | — |
| desk-tools | 62 [exec:strong] | implemented | 2300 | 2 | 35d | operator | environment blocker, cite medici-finance/assay#6444 | — | — |
| forge-neutral | 14 [exec:strong] | implemented | 2300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#1800 | — | — |
| forge-neutral | 16 [exec:strong] | implemented | 2300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#8186 | — | — |
| intake-class-routing | 01 [exec:strong] | implemented | 2300 | 0 | 35d | operator | environment blocker, cite medici-finance/assay#6898 | — | — |
| intake-class-routing | 03 | implemented | 2300 | 0 | 35d | operator | environment blocker, cite medici-finance/assay#1800 | — | — |
| desk-supervision | 31 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#6547 | — | — |
| desk-supervision | 32 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#6547 | — | — |
| desk-supervision | 33 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#7662 | — | — |
| desk-tools | 21 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#4322 | — | — |
| desktools-v2 | 20 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#9274 | — | — |
| desktools-v2 | 21 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#6444 | — | — |
| desktools-v2 | 22 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#9215 | — | — |
| desktools-v2 | 23 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#9274 | — | — |
| desktools-v2 | 81 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#2715 | — | — |
| windows-port | 15 [exec:strong] | implemented | 1800 | 1 | 37d | operator | environment blocker, cite medici-finance/assay#6547 | — | — |
| desk-supervision | 37 [exec:strong] | implemented | 1300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#6547 | — | — |
| desk-tools | 07 [exec:strong] | implemented | 1300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#7192 | — | — |
| desk-tools | 19 [exec:strong] | implemented | 1300 | 0 | 37d | operator | `cd tools/desk && go build ./... && go vet ./...` | — | — |
| desk-tools | 27 [exec:strong] | implemented | 1300 | 0 | 37d | operator | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | — | — |
| desktools-v2 | 74 [exec:strong] | implemented | 1300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#5014 | — | — |
| harness-portability | 15 [exec:strong] | implemented | 1300 | 0 | 37d | operator | environment blocker, cite medici-finance/assay#9383 | — | — |
| statusgen | 46 [exec:strong] | implemented | 1100 | 0 | 10d | operator | environment blocker, cite medici-finance/assay#4823 | — | — |
| desktools-v2 | 83 [exec:strong] | implemented | 1080 | 0 | 8d | operator | environment blocker, cite medici-finance/assay#4823 | — | — |
| agent-execution | 12 [exec:strong] | implemented | 1020 | 0 | 2d | operator | environment blocker, cite medici-finance/assay#4683 | — | — |

### Runner-pending (57)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| graph-execution | 02 [exec:strong] | verified | 33800 | 63 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-25 assay-verifier-app[bot] @ 4aeecf71626f (forge-identity) | — |
| graph-execution | 09 [exec:strong] | verified | 32300 | 60 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 4b15482af5c6 (claude-opus-5-5) | — |
| graph-execution | 28 [exec:strong] | verified | 31800 | 59 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-28 assay-verifier-app[bot] @ 8db7d356334e (forge-identity) | — |
| graph-execution | 29 [exec:strong] | verified | 30300 | 56 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-28 assay-verifier-app[bot] @ 9363e5df55fa (forge-identity) | — |
| graph-execution | 04 [exec:strong] | verified | 29800 | 55 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-30 assay-verifier-app[bot] @ 40925e8233c8 (forge-identity) | — |
| graph-execution | 20 [exec:strong] | verified | 28300 | 52 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 3d29dd923ab7 (claude-opus-5-5) | — |
| desk-tools | 37 [exec:strong] | verified | 22800 | 43 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-19 assay-verifier-app[bot] @ 62a6169dc364 (claude-opus-5-5) | — |
| graph-execution | 30 [exec:strong] | verified | 20300 | 36 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-29 assay-verifier-app[bot] @ 5729430698d4 (forge-identity) | — |
| statusgen | 15 [exec:strong] | verified | 18300 | 34 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 4b15482af5c6 (claude-opus-5-5) | — |
| desk-containers | 06 [exec:strong] | verified | 14300 | 26 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-27 assay-verifier-app[bot] @ 47ef38f961aa (forge-identity) | — |
| desktools-v2 | 09 [exec:strong] | verified | 9800 | 17 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-09-30 assay-verifier-app[bot] @ ca81ea0a9603 (claude-opus-5-5) | — |
| desktools-v2 | 61 [exec:strong] | verified | 8300 | 14 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 0e661b6e15de (claude-opus-5-5) | — |
| agent-execution | 01 [exec:strong] | verified | 8240 | 14 | 24d | CI auto-flip | none; stuck after one main run → file | 2026-11-28 assay-verifier-app[bot] @ 7c898ad4973ffff3afc873a76c07bb0a0e2db54a (forge-identity) | — |
| agent-execution | 02 [exec:strong] | verified | 7530 | 13 | 3d | CI auto-flip | none; stuck after one main run → file | 2026-12-18 assay-verifier-app[bot] @ 6c9b2bdfe7d7 (forge-identity) | — |
| milestone-support | 04 [exec:strong] | verified | 6300 | 10 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-02 assay-verifier-app[bot] @ cd08e97833cb (forge-identity) | — |
| milestone-support | 03 [exec:strong] | verified | 5800 | 9 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-02 assay-verifier-app[bot] @ fede422ee8a5 (forge-identity) | — |
| milestone-support | 05 [exec:strong] | verified | 5300 | 8 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-04 assay-verifier-app[bot] @ 7f61cff94b18 (forge-identity) | — |
| graph-execution | 34 [exec:strong] | verified | 4570 | 5 | 7d | CI auto-flip | none; stuck after one main run → file | 2026-12-15 assay-verifier-app[bot] @ 4272e5091d00 (forge-identity) | — |
| build-less-brittle | 05 [exec:strong] | verified | 4300 | 2 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-07 assay-verifier-app[bot] @ fe2217521989 (claude-opus-5-5) | — |
| build-less-brittle | 06 [exec:strong] | verified | 4300 | 2 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-04 assay-verifier-app[bot] @ d6662bbc6b4f (claude-opus-5-5) | — |
| statusgen | 22 [exec:strong] | verified | 4300 | 6 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 4b15482af5c6 (claude-opus-5-5) | — |
| graph-execution | 45 [exec:strong] | verified | 4070 | 4 | 7d | CI auto-flip | none; stuck after one main run → file | 2026-12-15 assay-verifier-app[bot] @ 4272e5091d00 (forge-identity) | — |
| build-less-brittle | 09 [exec:strong] | verified | 3800 | 1 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-07 assay-verifier-app[bot] @ fe2217521989 (claude-opus-5-5) | — |
| build-less-brittle | 11 [exec:strong] | verified | 3800 | 1 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ ecb8c74a4ae8 (claude-opus-5-5) | — |
| harness-portability | 06 [exec:strong] | verified | 3800 | 5 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-04 assay-verifier-app[bot] @ bed1a31ba875 (claude-opus-5-5) | — |
| cell-api | 08 [exec:strong] | verified | 3300 | 4 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-06 assay-verifier-app[bot] @ 7ded00183785 (forge-identity) | — |
| desktools-v2 | 46 [exec:strong] | verified | 3300 | 4 | 33d | CI auto-flip | none; stuck after one main run → file | 2026-11-19 assay-verifier-app[bot] @ 44a02f3dc7ab (claude-opus-5-5) | — |
| statusgen | 19 [exec:strong] | verified | 3300 | 4 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 4b15482af5c6 (claude-opus-5-5) | — |
| statusgen | 20 [exec:strong] | verified | 2800 | 3 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-25 assay-verifier-app[bot] @ 0c3b558efec3 (forge-identity) | — |
| measured-status | 03 [exec:strong] | verified | 2500 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-22 assay-verifier-app[bot] @ 05dc9fbc88f2 (claude-opus-5-5) | — |
| derived-board | 11 [exec:strong] | verified | 2300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-27 assay-verifier-app[bot] @ 47ef38f961aa (forge-identity) | — |
| graph-execution | 32 [exec:strong] | verified | 2300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-27 assay-verifier-app[bot] @ 47ef38f961aa (forge-identity) | — |
| measured-status | 04 [exec:strong] | verified | 2300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-22 assay-verifier-app[bot] @ 05dc9fbc88f2 (claude-opus-5-5) | — |
| milestone-support | 11 [exec:strong] | verified | 2300 | 2 | 31d | CI auto-flip | none; stuck after one main run → file | 2026-11-21 assay-verifier-app[bot] @ 2aafcfe485c7 (claude-opus-5-5) | — |
| statusgen | 23 [exec:strong] | verified | 2300 | 2 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-27 assay-verifier-app[bot] @ 47ef38f961aa (forge-identity) | — |
| desk-tools | 69 [exec:strong] | implemented | 2000 | 2 | 3h | verify runner | none | — | — |
| desk-supervision | 19 [exec:strong] | verified | 1800 | 1 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-04 assay-verifier-app[bot] @ 70deba75a577 (claude-opus-5-5) | — |
| statusgen | 17 | verified | 1800 | 1 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 54c024fca36e (claude-opus-5-5) | — |
| statusgen | 24 [exec:strong] | verified | 1800 | 1 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-29 assay-verifier-app[bot] @ 4264d1027198 (forge-identity) | — |
| forge-gitlab | 13 [exec:strong] | verified | 1510 | 1 | 24h | CI auto-flip | none; stuck after one main run → file | 2026-12-19 assay-verifier-app[bot] @ 17891d2825b4 (forge-identity) | — |
| milestone-support | 13 [exec:strong] | implemented | 1500 | 1 | 9h | verify runner | none | — | — |
| desk-containers | 05 | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-02 assay-verifier-app[bot] @ dbfa166d5d96 (forge-identity) | — |
| desk-supervision | 18 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-20 assay-verifier-app[bot] @ b73d90d774fc (claude-opus-5-5) | — |
| desk-supervision | 27 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 8eb028b49bc5 (claude-opus-5-5) | — |
| desk-tools | 15 | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 810a5edf064b (claude-opus-5-5) | — |
| desk-tools | 23 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 4b15482af5c6 (claude-opus-5-5) | — |
| desktools-go-git | 08 | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-06 assay-verifier-app[bot] @ 8592383261fb (forge-identity) | — |
| desktools-v2 | 05 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-02 assay-verifier-app[bot] @ 454982f91a72 (claude-opus-5-5) | — |
| desktools-v2 | 12 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ e4d474af8bca (claude-opus-5-5) | — |
| desktools-v2 | 14 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-07 assay-verifier-app[bot] @ 91f04b81ba06 (claude-opus-5-5) | — |
| quality | 19 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-10-19 assay-verifier-app[bot] @ 3add8a9ae315 (claude-opus-5-5) | — |
| statusgen | 21 [exec:strong] | verified | 1300 | 0 | 37d | CI auto-flip | none; stuck after one main run → file | 2026-11-11 assay-verifier-app[bot] @ b856f281f758 (claude-opus-5-5) | — |
| agent-execution | 06 [exec:strong] | implemented | 1030 | 0 | 3d | verify runner | none | — | — |
| desk-tools | 28 [exec:strong] | verified | 1030 | 0 | 3d | CI auto-flip | none; stuck after one main run → file | 2026-12-18 assay-verifier-app[bot] @ 5e66e739c452 (forge-identity) | — |
| desk-tools | 68 [exec:strong] | verified | 1030 | 0 | 3d | CI auto-flip | none; stuck after one main run → file | 2026-12-18 assay-verifier-app[bot] @ 5e66e739c452 (forge-identity) | — |
| statusgen | 26 [exec:strong] | verified | 1010 | 0 | 25h | CI auto-flip | none; stuck after one main run → file | 2026-12-19 assay-verifier-app[bot] @ 1fa6514602d1 (forge-identity) | — |
| statusgen | 18 | verified | 1000 | 0 | 3h | CI auto-flip | none; stuck after one main run → file | 2026-12-21 assay-verifier-app[bot] @ 80269c92d8ab (forge-identity) | — |

### Desk-actionable (30)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| desktools-v2 | 16 [exec:strong] | implemented | 29800 | 57 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/desktools-v2/brief-16-migrate-cellctl-to-cobra-commands-and-viper-configuration.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| forge-neutral | 46 [exec:strong] | implemented | 17300 | 30 | 35d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/forge-neutral/brief-46-pure-read-only-mirror-kernel-and-conformance.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| graph-execution | 31 [exec:strong] | implemented | 16300 | 28 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/graph-execution/brief-31-accountable-principal-and-assurance-provenance.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| harness-portability | 03 | implemented | 4800 | 7 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/harness-portability/brief-03-target-channel-ruling.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #2a, #3, #4, #5 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desk-containers | 27 | implemented | 4060 | 6 | 6d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8, #9, #10, #10a carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| milestone-support | 07 [exec:strong] | implemented | 3800 | 5 | 35d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/milestone-support/brief-07-evaluate-milestone-readiness-through-the-canonical-eligibility-api.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| composability | 02 | implemented | 2800 | 3 | 37d | verify-desk | triage, then re-bucket | — | — |
| contributor-trust | 01 [exec:strong] | implemented | 2800 | 1 | 37d | verify-desk | triage, then re-bucket | — | — |
| contributor-trust | 06 | implemented | 2800 | 1 | 37d | verify-desk | dispatch one judge | — | — |
| derived-board | 06 [exec:strong] | implemented | 2800 | 1 | 37d | verify-desk | dispatch one judge | — | — |
| iso-9001 | 08 [exec:strong] | implemented | 2800 | 3 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/iso-9001/brief-08-source-applicability.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desk-supervision | 04 [exec:strong] | implemented | 2300 | 2 | 37d | verify-desk | dispatch one judge | — | — |
| forge-neutral | 11 [exec:strong] | implemented | 2300 | 0 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/forge-neutral/brief-11-install-without-gh.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8, #9, #10, #11, #12, #13 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| forge-neutral | 17 [exec:strong] | implemented | 2300 | 0 | 37d | verify-desk | triage, then re-bucket | — | — |
| harness-portability | 14 [exec:strong] | implemented | 2300 | 2 | 37d | verify-desk | triage, then re-bucket | — | — |
| windows-port | 08 [exec:strong] | implemented | 2300 | 2 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/windows-port/brief-08-go-native-gitlab-fleet-provisioning.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8, #9, #10, #11, #12, #13, #14, #15, #16, #17, #18, #19 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| intake-class-routing | 02 [exec:strong] | implemented | 2280 | 0 | 28d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/intake-class-routing/brief-02-the-scan-publishes-recorded-handoffs-and-land-stops-a-judged-exit-without-one.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| verifyrun-services | 02 [exec:strong] | implemented | 2160 | 2 | 16d | verify-desk | triage, then re-bucket | — | — |
| desktools-v2 | 03 [exec:strong] | implemented | 1800 | 1 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/desktools-v2/brief-03-native-read-client.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desktools-v2 | 10 [exec:strong] | implemented | 1800 | 1 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/desktools-v2/brief-10-one-outbound-write-check.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8, #9, #10, #11, #12, #13 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desktools-v2 | 73 [exec:strong] | implemented | 1700 | 1 | 20d | verify-desk | triage, then re-bucket | — | — |
| verifyrun-services | 03 [exec:strong] | implemented | 1580 | 1 | 8d | verify-desk | triage, then re-bucket | — | — |
| verifyrun-services | 04 [exec:strong] | implemented | 1570 | 1 | 7d | verify-desk | triage, then re-bucket | — | — |
| desk-containers | 30 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | dispatch one judge | — | — |
| desk-tools | 18 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/desk-tools/brief-18-allowed-public-repos-write-gate.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #5, #8, #11 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desktools-v2 | 11 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/desktools-v2/brief-11-outbound-house-callout.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8, #9, #10, #11 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desktools-v2 | 71 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | dispatch one judge | — | — |
| harness-portability | 13 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | triage, then re-bucket | — | — |
| windows-port | 10 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | gather the close-gate witnesses before sign-off: run `statusgen verifyrun --fail-first --brief docs/streams/windows-port/brief-10-verify-in-container.md` and commit the witness table: the close gate refuses this PASS until Verify row(s) #1, #2, #3, #4, #5, #6, #7, #8, #9, #10, #11 carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row) | — | — |
| desk-tools | 30 [exec:strong] | implemented | 1280 | 0 | 28d | verify-desk | dispatch one judge | — | — |

### Could-not-check (3)

| Stream | Brief | Status | Score | _Blocked_ | Age | Owner | Next act | Verified | Reviewed |
|---|---|---|---|---|---|---|---|---|---|
| desk-tools | 17 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | could-not-check: Evidence's last verdict is FAIL but no verify-outcome record names this brief — the blocker class is unrecorded | — | — |
| harness-portability | 07 | implemented | 1300 | 0 | 37d | verify-desk | could-not-check: Evidence's last verdict is FAIL but no verify-outcome record names this brief — the blocker class is unrecorded | — | — |
| statusgen | 06 [exec:strong] | implemented | 1300 | 0 | 37d | verify-desk | could-not-check: Evidence's last verdict is FAIL but no verify-outcome record names this brief — the blocker class is unrecorded | — | — |

## Age at the human gate

_Per stream: how long the longest-waiting `gate: human` brief has sat in its CURRENT awaiting status (implemented/verified), from the historian (`.history.jsonl`). Oldest stream first. Render-only — never a Next-up or gate-score input. `—` means the historian has no recorded transition into that status (a brief older than the log, or a fresh checkout): the age is UNKNOWN, not zero._

_Deliberately WIDER than `--signoff-digest`: this counts every `gate: human` brief sitting at implemented/verified, whereas the digest lists only those the per-brief sign-off surface has judged actionable (a recorded model verify pass behind them). A stream appearing here with no digest row is a brief waiting on its VERIFIER, not on the human — a different queue, and worth seeing separately._

| Stream | Oldest at gate | Brief |
|---|---|---|
| apps-installer | 37d | 08 |
| composability | 37d | 02 |
| contributor-trust | 37d | 01 |
| derived-board | 37d | 06 |
| desk-containers | 37d | 02 |
| desk-supervision | 37d | 04 |
| desk-tools | 37d | 01 |
| desktools-go-git | 37d | 05 |
| desktools-v2 | 37d | 03 |
| forge-gitlab | 37d | 05 |
| forge-neutral | 37d | 01 |
| graph-execution | 37d | 13 |
| harness-portability | 37d | 03 |
| iso-9001 | 37d | 08 |
| measured-status | 37d | 05 |
| milestone-support | 37d | 02 |
| statusgen | 37d | 05 |
| verification-handoff | 37d | 01 |
| windows-port | 37d | 03 |
| tool-refactoring | 32d | 06 |
| intake-class-routing | 28d | 02 |
| verifyrun-services | 16d | 02 |
| comms-core | 6d | 02 |

## Unresolved findings

| ID | Date | Title | Affects |
|---|---|---|---|
| F-fleet-audit-gap | 2026-09-23 | The portability audit never triaged the GitLab fleet-provisioning script as an adopter-facing needs-port surface | windows-port/02 |

## Incomplete briefs

### agent-execution (12 open)

- 01 Qualified harness, model and backend capability contract — verified (wave 1)
- 02 Prepared-environment receipts and reusable workspace port — verified (wave 2)
- 03 Enforce qualified profiles and workspace readiness in local execution — todo (wave 10)
- 04 Qualify restored execution against ownership and external effects — todo (wave 14)
- 05 Expose preparation, execution, recovery and acceptance separately — todo (wave 15)
- 06 Investigate AX compatibility through offline contract fixtures — implemented (wave 3)
- 07 Evaluate governed harness refinement with isolated offline fixtures — implemented (wave 3)
- 08 Qualify a Kubernetes verification runner through the existing supervisor — todo (wave 14)
- 09 Qualify interactive Kubernetes standing desks through the shared runner — todo (wave 11)
- 10 Evaluate a Pi Durable runner with offline recovery fixtures — implemented (wave 1)
- 11 Evaluate Vercel durable-harness hosting against the Pi runner baseline — todo (wave 2)
- 12 Evaluate Agent Host Protocol for Cockpit and Cell API session access — implemented (wave 1)

### apps-installer (8 open)

- 02 `deskapps init` — loopback page, tier manifests, the manifest→code→conversion flow, key and record writes — implemented (wave 1)
- 03 `deskapps` install + prove — installation poll, fresh mint, scopes-vs-duties, roster write — todo (wave 3)
- 04 `deskapps resume` / `status` — per-App state machine, throttle pause, expired-code re-arm, page verbs — todo (wave 3)
- 06 Avatar step in the run board — generated PNG beside the settings page, confirmed not uploaded — todo (wave 3)
- 07 Install skill + adoption runbook cutover — `deskapps` replaces the hand runbook, tiers documented — todo (wave 4)
- 08 Solo identity mode — spec and decision for running the desk verbs on the operator's own token — implemented (wave 0)
- 09 Team tier gains `<prefix>-review` — a third App holds the reviewer role, so the act bot's PRs get a formal approval — todo (wave 2)
- 10 `deskavatar --tier team` emits a third tile for `<org>-review`, proofed at 20 px against read and act — implemented (wave 0)

### audit-pack-example (1 open)

- 01 Fixture brief for the sdlc/08 audit-pack worked example — todo (wave 0)

### auto-triage (4 open)

- 01 Culprit identifier — parse a failing whole-tree gate into check + file:line + mechanical/judgement class — todo (wave 1)
- 02 Mechanical responder — file the bug and open a fixing draft PR, autonomously, for the mechanical class — todo (wave 3)
- 03 Judgement responder — file the bug and route it with a recommended default, for the judgement and opaque classes — todo (wave 3)
- 04 Never-invisible watchdog — escalate any red whole-tree gate that no responder acted on within N minutes — todo (wave 4)

### brief-quality (8 open)

- 02 Ratify acceptance-review and pilot policy — todo (wave 1)
- 03 Extend brief parsing, lint and templates with six dimensions — todo (wave 2)
- 04 Rewrite authoring and review procedures around assessed contracts — todo (wave 3)
- 05 Add portable brief-quality events and immutable snapshots — todo (wave 3)
- 06 Bind independent acceptance approval to the dispatch contract — todo (wave 4)
- 07 Collect execution outcomes and adjudicated authoring discoveries — todo (wave 4)
- 08 Report brief-authoring quality and cost with coverage — todo (wave 5)
- 09 Evaluate authoring quality and decide whether to expand — todo (wave 6)

### build-less-brittle (7 open)

- 05 Worker two-strikes: the second fix in a class becomes a design note; PR bodies report measured weight — verified (wave 3)
- 06 Design-fit review stage: right layer, should it exist, what does it replace — before correctness; advisory at landing, blocking by a later recorded decision — verified (wave 2)
- 09 Brittle investigation: a strong-tier task template that reads the original intent and the issues found, and recommends reconcile, redesign or accept — verified (wave 3)
- 11 Regression tests are a ratchet: every fix ships a tagged bug-reproducing test, a tagged test leaves only with a Retires-test: trailer, and a report lists what left untagged for review to judge — verified (wave 4)
- 13 Incident-time refactor by an agent, with one human residue: the strong-tier session runs the investigation, assembles the oracle, drafts the refactor PR, and asks the driver exactly one typed decision, only for what the record does not settle — in-progress (wave 6)
- 14 Bind consumer acceptance obligations to immutable delivery provenance before post-merge dispatch — verified (wave 0)
- 15 Witness inputs are recorded, not parsed — todo (wave 0)

### cell-api (11 open)

- 01 Publish the deskd contract and source handoff inventory — todo (wave 8)
- 02 Compose the public deskd service and read model — todo (wave 10)
- 03 Qualify mounted cell API authorization and privacy — todo (wave 15)
- 04 Move thin CLI MCP and cockpit clients onto the public API — todo (wave 16)
- 05 Package the deskd image and generic Kubernetes service profile — todo (wave 16)
- 06 Bind the in-cluster cellctl operator to the public service — todo (wave 17)
- 07 Qualify handover rollback and last-consumer retirement — todo (wave 18)
- 08 Build the deskd binary and image from public source through the Makefile — verified (wave 0)
- 09 Publish the deskd image through the assay release — implemented (wave 1)
- 10 Serve deskd roadmap and portfolio reads from the board library — todo (wave 4)
- 11 Qualify the Kubernetes worker-desk mirror caller — todo (wave 4)

### cellctl-windows (8 open)

- 00 Go launch and session contracts for native Windows — implemented (wave 0)
- 01 Go wrappers and native Windows cell environment — todo (wave 1)
- 02 Native process ownership and lifetime on Windows — todo (wave 1)
- 03 Windows Orca and Herdr console adapters — todo (wave 1)
- 04 Windows-local Docker endpoint and runtime selection — todo (wave 1)
- 05 Windows Docker bind paths and credential custody — todo (wave 2)
- 06 Integrate shell-free Windows host and Docker lifecycle — todo (wave 3)
- 07 Native Windows acceptance, packaged runtime proof and support documentation — todo (wave 4)

### ci-tooling (7 open)

- 01 Layout inventory and workflow staging coexistence — todo (wave 1)
- 02 Assay-wide result and repository input libraries — todo (wave 2)
- 03 CI-wide check and reporting libraries — todo (wave 3)
- 04 Pinned installation and check actions — todo (wave 4)
- 05 Pilot command migration and release packaging — todo (wave 5)
- 06 Relocate an existing public CI cohort — todo (wave 6)
- 07 Workflow adoption and source retirement qualification — todo (wave 7)

### comms-core (3 open)

- 02 Extract the comms server over the existing file backend — implemented (wave 1)
- 03 Extract the client SDK and make deskcomms an adapter — todo (wave 2)
- 04 Unify comms configuration and extend cellctl management — todo (wave 3)

### composability (3 open)

- 02 Install ledger, paired inverses, and the `disable` verb — implemented (wave 1)
- 03 Desired-state record and the reconcile engine behind deskmigrate / upgrade-assay — todo (wave 2)
- 05 Promote the draft to spec/component-v1.md + adopter doc delta — todo (wave 3)

### continuing-operations (2 open)

- 01 Operational subjects linked to product intent — todo (wave 2)
- 02 Observation obligations through delivery closure — todo (wave 3)

### contributor-trust (8 open)

- 01 Contributor provenance probe — mechanical signals about an unknown author, rendered as a neutral card — implemented (wave 0)
- 02 Trust tiers + the contributor ledger — one vocabulary for how much automation an external identity gets — implemented (wave 0)
- 03 `deskbless` — a structured blessing act with a machine marker, a scope, a reason and an audit row — todo (wave 1)
- 05 Fork-safe continuous-integration posture — audited workflows, tier-keyed approve-and-run, and never-build-unblessed enforced by a check — todo (wave 2)
- 06 Contributor-facing documents — state the bar honestly, and ask for verification rather than assertion — implemented (wave 0)
- 07 Agent contributors — disclosure of automated authorship, and tiering the operating human rather than the tool — todo (wave 1)
- 08 External-contribution metrics — inbound pull requests by tier and outcome, on the board — todo (wave 1)
- 09 External-contributor credit in release notes — the aggregator names the author a fork change came from — implemented (wave 1)

### delivery-profiles (7 open)

- 01 Define the shared delivery-profile contract and pure reader — todo (wave 0)
- 02 Qualify deterministic runner scenarios against the shared contract — todo (wave 1)
- 03 Build the isolated local profile lifecycle in the existing service host — todo (wave 16)
- 04 Connect the real orchestration supervisor to the selected runner — todo (wave 11)
- 05 Expose the real profile journey and simulation scope in the cockpit — todo (wave 17)
- 06 Qualify the complete fake-runner journey and export scoped evidence — todo (wave 18)
- 07 Qualify a real-runner replacement without inheriting simulated acceptance — todo (wave 19)

### derived-board (8 open)

- 03 `statusgen reconcile` — derive lifecycle state from PRs, witnesses, approvals and rulings; brief-v2 parser — implemented (wave 1)
- 04 generated Briefs table in every stream README + single-writer lint + scheduled reconcile PR — implemented (wave 2)
- 06 v1.0.0 — deskmigrate statusgen-regen op, the v0.28.0→v1.0.0 migration, paired-versions bump, same-tag pin lint, brief-reading tools refuse v2 below v1 — implemented (wave 3)
- 07 this repo's rollout — brief-v2 migration, scheduled reconcile, historical backfill as a drift-report PR; --backfill kept for the reconcile verb — in-progress (wave 4)
- 08 witness ledger — the board writer records every merged-PR fact the fold reads, so a merged PR is read from the forge once, ever — todo (wave 2)
- 09 incremental reconcile — forge reads scale with open PRs plus PRs changed since the last regen, never with total PR history — todo (wave 3)
- 10 Complete candidate coverage for partial-delivery reconciliation — implemented (wave 0)
- 11 Preserve incomplete delivery in the audited board cohort — verified (wave 0)

### desk-containers (43 open)

- 02 runtime credential contract (PEM + model env) + image layer-secret scan — implemented (wave 1)
- 05 docker-compose definition for the five desks — verified (wave 3)
- 06 Kubernetes manifests for the five desks — verified (wave 3)
- 07 Optional Linux operator terminal layout over the shared desk attach path — todo (wave 13)
- 08 A tick contract: one bounded pass when the harness says `--tick`, so a loop pod can finish — implemented (wave 3)
- 09 cellctl: host-local harness cell — scrubbed per-cell environment, `smoke`, `status`, session lock, stricter `check` — implemented (wave 0)
- 10 cellctl in Go: `tools/desk/cmd/cellctl`, bash kept as the oracle until parity — implemented (wave 1)
- 11 retire the out-of-tree bridge: migrate `CELL_KIND=local` registrations, remove the shell shim, one `cellctl` on PATH — todo (wave 2)
- 12 Unattended mode for the cluster manifests — a Kustomize component that runs each desk as a tick-mode CronJob — todo (wave 4)
- 13 Argo CD install example — an adopter overlay plus an Application and AppProject that install the desks from a pinned release — todo (wave 5)
- 14 Flux install example — a GitRepository and Kustomization that install the desks from a pinned release, with an adopter overlay — todo (wave 6)
- 15 The cell-operation contract — one versioned result and plan schema shared by the future Cell API and the CLI; apply only as an interactive-terminal confirmation, with approval-based apply deferred — implemented (wave 7)
- 16 Interim mechanism for the runner-lifecycle `pause` transition — cell-scoped stop flags `STOP.cell.<cell>[.<loop>]`, honoured by the Guard for any session carrying the cell marker — implemented (wave 7)
- 17 `cellctl up <cell>` converges the cell — already-up roles are skipped, stale ones reconciled, launches serialized, one summary table — implemented (wave 8)
- 18 `cellctl drain\|pause\|resume <cell> [role...]` — CLI adapter onto the runner-lifecycle drain/pause/resume transitions and the handoff record, implemented on today's stop flags and cadence as the interim mechanism — implemented (wave 9)
- 19 `cellctl restart <cell> [role...]` — CLI adapter onto the runner-lifecycle restart sequence (drain → stop → start per role, rolling), so the pipeline never fully stops — todo (wave 12)
- 20 `cellctl status <cell>` as a cell overview — per-role liveness, model, heartbeat, claims, stop state, plus comms, cache, locks and tool version — todo (wave 12)
- 21 `cellctl doctor <cell>` — diagnose every known way a cell gets stuck, name the cause, and offer the fix as one confirmed plan — todo (wave 14)
- 22 `cellctl logs <cell> [role] [--lines N]` — read a desk window's recent output from whichever cockpit holds it — todo (wave 12)
- 23 `cellctl upgrade <cell>` — install the pinned desk-tools release and plugin, verify them, then rolling-restart the cell onto them — todo (wave 13)
- 24 `cellctl gc <cell>` — one housekeeping verb, plan-first: cache, scratch, worktrees, stale claims, orphaned processes, expired plans — todo (wave 15)
- 25 `cellctl desk --force` — diagnose a failed desk boot, repair what it can, ask before each destructive step, `-y` answers yes — todo (wave 2)
- 26 Local PostgreSQL in Docker for a multi-cell host — pinned image, one database and restricted role per cell, runtime credentials, backup and restore drill, and the `cell.env` keys a cell reads its DSN from — implemented (wave 3)
- 27 PostgreSQL on Kubernetes with CloudNativePG — a Kustomize component with one Cluster, a database and role per cell, out-of-band Secrets, object-store backups, and the explicit local-to-CNPG migration procedure — implemented (wave 4)
- 28 Package in-cluster cellctl and bind the interactive desk profile — todo (wave 12)
- 29 Qualify the Kubernetes desk cell and operator recovery end to end — todo (wave 14)
- 30 Role instructions for Codex windows and dispatched agents — implemented (wave 0)
- 31 Operate trusted compatibility Kubernetes desks through cellctl — blocked (wave 8)
- 32 Qualify the compatibility Kubernetes desk cell — todo (wave 9)
- 33 Automatic desk instances and desired population through the shared runtime — todo (wave 11)
- 34 Project secrets reach dispatched worker and verifier windows, never an untrusted head — implemented (wave 9)
- 35 Cell dev-env file contract — one coordinator-owned file per cell, names declared by Verify rows — implemented (wave 1)
- 36 Verifier admits only declared dev-env names, attests names and digest, redacts values — todo (wave 2)
- 37 cellctl projects the cell dev-env file path to each role and gives the coordinator its write verb — todo (wave 2)
- 38 Desk skills and docker guidance adopt the cell dev-env file — todo (wave 3)
- 39 Adopter migration — retire per-desk .env files for the cell dev-env file — todo (wave 4)
- 40 Host-surface role secrets — per-role OS identity launch and its verified checks — todo (wave 10)
- 41 A peer cell kind — house mechanics under the cell's own roster and App identities — implemented (wave 1)
- 42 One container that runs herdr and all five desks as a peer cell — todo (wave 3)
- 43 Cluster access for the cell container: kubectl behind clusterguard, a namespaced RBAC component, and declared tenant namespaces — todo (wave 5)
- 44 Verify Jobs from inside the cell: a public cluster launcher for the witness Job — todo (wave 6)
- 45 An unattended maintenance class in the cell-operation contract, with cellctl gc as its only member — todo (wave 8)
- 46 Every desk supervisor runs the maintenance pass on a schedule, and cellctl check reports a stale one — todo (wave 9)

### desk-improvement (10 open)

- 01 Define the reusable scorecard and experiment contracts — todo (wave 0)
- 02 Implement configurable scorecards and pure reduction — todo (wave 1)
- 03 Validate analysis experiments and follow-up offline — todo (wave 2)
- 04 Add evidence-led improvement procedures to desk roles — todo (wave 3)
- 05 Bind desk assessments to canonical evidence records — todo (wave 1)
- 06 Capture native loop-admin lifecycle and usage evidence — todo (wave 2)
- 07 Capture workflow attempt and decision evidence — todo (wave 3)
- 08 Capture standing desk subjects and semantic outcomes — todo (wave 4)
- 09 Integrate qualified improvement evidence into Improve — todo (wave 3)
- 10 Qualify native evidence across execution modes — todo (wave 5)

### desk-supervision (27 open)

- 04 Lifecycle hooks — after-create / before-run / after-run / before-remove from config home — implemented (wave 1)
- 08 Objectives over transitions — measure an objective-style worker kit with skillbench — implemented (wave 1)
- 09 Per-push CI fan-out — trigger selection so a docs-only push stops paying for a Go build — implemented (wave 0)
- 10 Confirm or repair the workflow App wiring — one identity holding workflows:write, installed and scope-proven — blocked (wave 0)
- 11 The single-workflow-only-PR contract, and the verb by which the workflow App writes and lands it — blocked (wave 1)
- 12 Retire the staged-copy hand-landing once the workflow App PR path is proven — blocked (wave 2)
- 13 Worker-operations vitals — the self-report resource block — implemented (wave 2)
- 14 Budget-driven recycle — retire a healthy worker before it degrades — todo (wave 3)
- 15 Local supervisor host + multi-cell vitals aggregation — todo (wave 4)
- 18 Enforce repair reservations at worker dispatch — verified (wave 2)
- 19 Persist review findings and apply the existing round cap across sessions — verified (wave 0)
- 20 Review scope and first-pass completeness — implemented (wave 0)
- 21 Reverify changed external prerequisites without a synthetic push — implemented (wave 1)
- 23 Evidence lands on main behind a file-scoped gatekeeper — validator workflow + lander App — todo (wave 2)
- 24 One file per verify outcome — retire the shared appended outcomes log — implemented (wave 0)
- 25 Carry a correctness approval across a merge of main that leaves the PR's diff byte-identical — todo (wave 1)
- 26 Land one verify tick's Evidence-only outcomes in one Evidence PR — todo (wave 1)
- 27 Verify-outcome records carry join keys — delivering PRs, verifier tier and timing, per-row results — and every failure a blocker kind — verified (wave 0)
- 28 Dispatch record — one line per dispatch joining brief, PR, session and model tier — implemented (wave 0)
- 29 Decide journal as structured records, with observed outcomes joined later — todo (wave 1)
- 30 Review round record — per-round timing, reviewer tier and finding transitions — todo (wave 1)
- 31 Persist CI check results the desk tools already read — implemented (wave 0)
- 32 Human decision record — options, recommended default, the pick and the latency — implemented (wave 0)
- 33 Intake exit record — every triaged item lands one structured disposition — implemented (wave 0)
- 35 Records and retention page lists every analysis record and what is never recorded — todo (wave 2)
- 36 Directory scope keys in outcome records carry a trailing slash; readers accept both forms — implemented (wave 0)
- 37 Verification re-runs as waste — every attempt on the outcome record, joined to measured cost — implemented (wave 0)

### desk-tools (55 open)

- 01 Binary channel sealed — publish the `.assay-versions` contract, validate it, stamp desk-tools with its release tag — implemented (wave 1)
- 02 Generalize — batch-fanout as the second drain-engine consumer (contract validation) — implemented (wave 1)
- 03 Published-tree residual-identity scrub — drive the cold-read to an independent CLEAN — implemented (wave 1)
- 07 `clusterguard` — exec-boundary shim for cluster CLIs, operator opt-in — implemented (wave 1)
- 11 `deskwt add` — a worktree whose directory is gone does not hold its branch — blocked (wave 1)
- 15 `deskdispatch --dry-run --worktree <path>` — render the prompt against an operator-supplied home — verified (wave 1)
- 17 One trust bar for public-repo authors — `deskboard` classifies on the same predicate `deskpost` gates on — implemented (wave 1)
- 18 Public-repo write gate — an allowed-repos entry tagged `:public` authorizes outward writes, replacing the per-item `+1` reaction check — implemented (wave 1)
- 19 `verifyloop plan` fails safe on risk — any risk answer `yes` routes to ROUTE-HUMAN, and the Evidence-only lane says so — implemented (wave 1)
- 21 `DESK_TRACE` and cause-carrying errors — one subprocess runner, and a swallowed child's message reaches the operator on the first read — implemented (wave 1)
- 23 Opt-in local usage + timing telemetry — a per-invocation perf record with a 7-day history, and `deskperf` to read it — verified (wave 2)
- 26 `deskwt prune` — one origin/main walk per sweep, the merge gate before `Status()`, batched removal, a read-only `--dry-run`, and a prune singleton — implemented (wave 2)
- 27 `deskboard`'s last serial repo loops onto the pool, `throughput` from one root resolution, `deskflip`'s cheapest gate first, and refusals that name the offline check — implemented (wave 2)
- 28 Role-keyed verdict signing (deskverdict --key) + the R-7 clause-4 cross-repo scan-delta verify path — verified (wave 1)
- 29 `verifyloop verdict --unsigned-out <file>` — compose the verdict-v1 payload with no key, so a fenced runner composes and the host signs — implemented (wave 1)
- 30 verify-desk lands verdicts through the verdict-transcription lane; `deskevidence` demoted to break-glass — implemented (wave 1)
- 31 The correctness lane carries a coverage contract — a named bug-class register every class of which is accounted in the verdict body (finding, checked-clean, n/a with a reason, or could-not-check) — implemented (wave 1)
- 33 An author's explicit disposition on a finding is final for the reviewer — accept it or escalate it once, never spend a round re-stating it — implemented (wave 1)
- 34 Pinned golangci-lint across every Go module — implemented (wave 1)
- 35 Go security analysis with gosec and govulncheck — todo (wave 2)
- 36 The scheduled board reconcile's PR class becomes generated output — auto-approve lane (default) or direct-CI single-writer, per the driver's ruling on #2688 — implemented (wave 1)
- 37 Review workflow semantic oracle and matched cost baseline — verified (wave 1)
- 38 Correct desk performance attribution and counter coverage — implemented (wave 2)
- 40 Deliver one review queue observation and offline planning bridge — implemented (wave 3)
- 41 Share exact-source review preparation context — implemented (wave 3)
- 42 Narrow issue discovery projections before enrichment — implemented (wave 3)
- 43 Migrate review callers with qualified versions and rollback — delivered, record owed (row: todo) (wave 4)
- 44 Qualify complete workflow cost and last-consumer retirement — todo (wave 5)
- 45 Expose the canonical verification queue to its consumers — implemented (wave 1)
- 46 Reuse accepted verification inputs to stop repeated PASS dispatch — todo (wave 3)
- 47 Resume interrupted Evidence landing through the existing sanctioned paths — todo (wave 4)
- 48 Report remaining landing capacity from the enforced budget owners — implemented (wave 2)
- 49 Deduplicate verifier filings by their canonical work identity — delivered, record owed (row: todo) (wave 1)
- 50 Bind verifier environment evidence to the run admission — implemented (wave 1)
- 51 Drive the verifier skill from the current queue and landing contract — todo (wave 5)
- 52 Link decision and verification cards without conflating their authority — delivered, record owed (row: todo) (wave 1)
- 53 Rename pr-review-desk to review-desk without breaking live windows or adopters — implemented (wave 1)
- 54 Ship one normalised claim-sweep helper and make a claim-gone verdict paste its command — todo (wave 1)
- 55 Adopt parity-checked prune mutation selection — implemented (wave 1)
- 56 Make mutation reports resumable and measurable — implemented (wave 1)
- 57 Budget concurrent mutation work across the host — implemented (wave 1)
- 59 Remove incidental prune mutation fixture work — implemented (wave 1)
- 60 Operate is human, and the gate ladder — what an agent fleet owns, what a human owns, and the written condition under which a human gate may ever widen (every threshold recorded as not set) — todo (wave 1)
- 61 Declare the secret scan's benign shapes in one registry, each entry bounded by a refusal it must keep — implemented (wave 1)
- 62 Name the file, line and side of a branch-diff secret-scan refusal, not its line in the stripped diff — implemented (wave 1)
- 63 Admit the open false-positive shapes as registry entries, each with the refusals that bound it, and cap word-shaped admission — todo (wave 2)
- 64 Decide which lines of a branch diff the secret scan reads, and pin the answer — todo (wave 2)
- 66 Let the coordinator desk waive the changelog check on briefs-only PRs, and make the gate read who applied the label — todo (wave 1)
- 67 Pin the verdict transcriber's trust anchors in a committed file — todo (wave 1)
- 68 One tracking/deliverable resolver for desk verbs — verified (wave 1)
- 69 Shared release-attestation verifier for upgrade-assay's fetched checksums — implemented (wave 1)
- 70 deskboot binary-pin warning tells an install ahead of the pin from one behind — todo (wave 1)
- 71 upgrade-assay --to-installed: catch-up re-pin to the installed release — todo (wave 2)
- 72 upgrade-assay --check-catchup: mechanical check of a pin-only catch-up PR — todo (wave 3)
- 73 cellctl status reports desk sessions holding an older plugin bundle — todo (wave 1)

### desktools-go-git (3 open)

- 05 migrate fetch + retire bespoke hardening (deskgit / deskadvisory / deskmerge) — implemented (wave 4)
- 06 migrate push + retire ambient-credential machinery + preflight transport probe — verified (wave 4)
- 08 flip the drop-the-binary CI gate to failing + assert CVE floor + file the follow-on — verified (wave 5)

### desktools-v2 (62 open)

- 03 native read-path installation-token client — retire gh shell-out in the read path (#1223 pilot) — implemented (wave 3)
- 05 the push guards judge the remote actually being pushed to — deskpushguard base ref (#1201) and insteadOf in the push-transport gate (#884) — verified (wave 2)
- 06 installation-token scoping — explicit repo-scoped custody across Go, cellctl and dispatch — todo (wave 4)
- 08 hold statusgen at zero — the gh ban fails on statusgen and the scan is proven with no gh present — todo (wave 7)
- 09 purpose-built access-pattern query operations (one tuned snapshot, not N per-item calls) — verified (wave 3)
- 10 one outbound-write check at the forge write seam, keyed on the target's visibility — implemented (wave 2)
- 11 a house callout for the outbound-write check — deployment vocabulary stays out of the shipped tools — implemented (wave 3)
- 12 platform compatibility suite — Windows and GitLab semantics as pure-logic tests runnable on Linux/macOS — verified (wave 2)
- 13 platform gates — cross-compile CI leg, forge-ban GitLab symmetry, Verify-row portability lint, brief-06 re-derivation and platform-issue triage — implemented (wave 2)
- 14 regression floor — the behavior the desk tools pass today, pinned as tests seeded from resolved issues, which desktools-v2 must keep green — verified (wave 2)
- 15 Cobra and Viper foundation and complete CLI migration routing — verified (wave 1)
- 16 Migrate cellctl to Cobra commands and Viper configuration — implemented (wave 2)
- 17 Enforce Cobra and Viper on every new command and every surviving CLI — todo (wave 5)
- 18 Migrate statusgen to Cobra and Viper — todo (wave 3)
- 19 Migrate qualgen to Cobra and Viper — implemented (wave 3)
- 20 Migrate deskboard to Cobra and Viper — implemented (wave 3)
- 21 Migrate deskdispatch to Cobra and Viper — implemented (wave 3)
- 22 Migrate deskwt to Cobra and Viper — implemented (wave 3)
- 23 Migrate deskfleet to Cobra and Viper — implemented (wave 3)
- 25 Migrate deskapps to Cobra and Viper — todo (wave 3)
- 29 Port the assay-inbox launcher onto deskinbox — todo (wave 4)
- 30 Port the GitLab fleet provisioner to a Go command — delivered, record owed (row: todo) (wave 3)
- 35 Migrate the install path to Cobra and Viper — delivered, record owed (row: todo) (wave 3)
- 42 Migrate the comms verbs to Cobra and Viper — todo (wave 3)
- 44 Migrate the metrics and calibration verbs to Cobra and Viper — implemented (wave 3)
- 45 Migrate the board reader verbs to Cobra and Viper — implemented (wave 3)
- 46 Migrate the release and provenance verbs to Cobra and Viper — verified (wave 3)
- 47 Migrate the small admin verbs to Cobra and Viper — implemented (wave 3)
- 48 Migrate the small standalone module CLIs to Cobra and Viper — implemented (wave 3)
- 49 Migrate the harness and version guard CLIs to Cobra and Viper — todo (wave 3)
- 50 Migrate the skill lint CLIs to Cobra and Viper — todo (wave 3)
- 51 Migrate metrics-harvest and the plugin hook scripts — todo (wave 3)
- 52 Port the changelog and release check scripts — todo (wave 3)
- 53 Port the CI and regression floor scripts — todo (wave 3)
- 54 Port the security control scripts — todo (wave 4)
- 55 Port the go-analysis adapter entrypoints — todo (wave 3)
- 56 Migrate deskperf and qualify deskusage on the shared CLI — todo (wave 3)
- 57 Migrate intake-eval to Cobra and Viper — todo (wave 3)
- 58 Extract the role credential provider and retire internal desktoken callouts — implemented (wave 1)
- 59 Share concurrent credential lookups and bound reuse by credential expiry — todo (wave 2)
- 60 Bound component activation discovery and reuse validated manifest snapshots — implemented (wave 1)
- 61 Version shared performance boundaries and keep legacy reports comparable — verified (wave 1)
- 62 Instrument desk hot paths and qualify credential and startup savings — todo (wave 4)
- 63 Define perf-v3 attribution, profiles and compatible local readers — implemented (wave 2)
- 64 Propagate performance context through desks, agents and tool CLIs — implemented (wave 3)
- 66 Extract shared write policy and make writeguard a hook adapter — implemented (wave 1)
- 67 Define an extensible perf-v4 envelope and compatible readers — todo (wave 3)
- 68 Select perf-v4 in shared producers and qualify the direct migration — todo (wave 4)
- 70 Exempt workflow-bound issue filings from the filing budget — delivered, record owed (row: todo) (wave 1)
- 71 Credit container witness rows bracketed by host verifier admission — implemented (wave 1)
- 72 Land verifier outcome records from a dispatcher-named path outside the home — implemented (wave 1)
- 73 Make deskevidence own the on-behalf-of principal on Runner cells — implemented (wave 1)
- 74 Add a verifyrun row selector that records only the named Verify rows — implemented (wave 1)
- 75 Build the shared forge library and make the desk verbs thin wrappers — todo (wave 2)
- 76 Move statusgen's git launches to go-git and ratchet git launches down — delivered, record owed (row: todo) (wave 1)
- 77 Retire the deskread bridge for statusgen's forge calls — todo (wave 8)
- 78 Migrate the release object transport adapter to the shared CLI contract — blocked (wave 4)
- 79 Migrate the release object client bootstrap to the shared CLI contract — blocked (wave 4)
- 80 Port the release spec-header stamp script — todo (wave 4)
- 81 Run acceptance-transition rows inside a closed container-netns bracket — implemented (wave 1)
- 82 Port the desk-tools tarball manifest script — todo (wave 4)
- 83 Admit acceptance transitions for cross-repository briefs — implemented (wave 2)

### forge-gitlab (6 open)

- 05 Live pilot — one brief round-tripped on a real GitLab group, security-parity table walked — implemented (wave 4)
- 11 Guard-read custody — the last gh shell-outs onto the Forge seam — implemented (wave 4)
- 12 GitLab hardening reads — repohardenguard kinds on the GitLab backend — implemented (wave 5)
- 13 Board reads degrade per row, never per sweep — the GitLab empty-field class — verified (wave 3)
- 16 The review-tick conformance walk — one live GitLab review tick, every verb, zero hand-built calls — todo (wave 5)
- 18 Rotate the board-push credential in one process — the new value never reaches a shell, a transcript, a log or argv — implemented (wave 5)

### forge-neutral (50 open)

- 01 Forge resolution contract — the forge comes from repo config, and refusal is the only fallback — implemented (wave 1)
- 02 Forge-qualified identity — roster entries, bot renderings, review corroboration — implemented (wave 2)
- 04 Write verbs B — deskpr, deskfile, deskclose and deskevidence onto the resolver — implemented (wave 2)
- 07 statusgen acting identity — Evidence-actor and verifyrun name the forge identity that acted — implemented (wave 3)
- 09 Substrate — the leak gate's verdict on merge requests, and cellctl's forge-aware new/up — implemented (wave 3)
- 10 Conformance — one round trip driven entirely by desk verbs, and the writes they refuse — todo (wave 5)
- 11 Install without `gh` — binary acquisition, forge-neutral prerequisites, per-forge primitives — implemented (wave 5)
- 13 Write verbs C — deskpr, deskfile and deskclose onto the resolver — implemented (wave 3)
- 14 Run and gate-approval verbs — RunWorkflow, ApproveGate and deskrun on the resolver — implemented (wave 2)
- 15 desklabel — a role-keyed label verb — implemented (wave 2)
- 16 deskclose widened lanes — author-App self-withdraw, verifier reopen+close on verify-gate, and manifest as the documented human-ruled batch lane — implemented (wave 4)
- 17 deskrun log and retry — read-only run-log access broadly, retry roster-bound like dispatch — implemented (wave 2)
- 18 statusgen off gh — one desk-tools read verb on the seam, offline lint by default, one git walk — in-progress (wave 5)
- 19 Human-only surfaces made server-side — merge, workflow-file pushes, rulesets, variables, App installs — implemented (wave 1)
- 20 Measurements — what the reviewer writes, who reads claims, and what the file store can know about where it runs — implemented (wave 1)
- 21 Claim store seam — one interface in deskkit, resolved from cell configuration, refusing rather than falling back — implemented (wave 2)
- 22 Claim readers onto the seam — the supervisor, the verdict stamp, the fan-out release and the roster read the resolved store — todo (wave 3)
- 23 File claim store — claims in a directory on the cell's host, with the single-host declaration and the container, filesystem and mixed-store guards — todo (wave 3)
- 24 Served claim store — the same directory store behind a small HTTP serve mode, member-initiated, holding no forge credential — todo (wave 4)
- 25 Store-aware duties — the reviewer needs repository read once the cell's store is set, and the boot check names the store — todo (wave 3)
- 28 Scaffold defaults — a fresh host cell gets the file store and the declaration, a container cell gets the served store; existing cells are left alone — todo (wave 5)
- 29 Adopter docs and store-neutral skills — supported topologies, the reviewer at repository read, and the removal window — todo (wave 6)
- 30 Release-N cutover — ship, prove the narrowed reviewer on a live cell, then the operator narrows the grant — todo (wave 7)
- 31 Remaining roles' write audit — what the desk, worker, verifier and loop roles actually write, measured after the reviewer change is live — todo (wave 8)
- 32 Release-N+1 deletion — the forge claim store is removed and an unset store key is refused — todo (wave 8)
- 33 Forge reads for statusgen's remaining sites — four operations and their result fields, each consumed by a deskread kind — implemented (wave 1)
- 34 deskread CI workflow-token transport — an explicit, CI-only, read-only opt-in beside the App custody default — implemented (wave 1)
- 35 Human-ruling resolvers onto the read verb — the decision-record ruling check, the transcribe lanes' sign-off check and their verdict-issue read go through deskread; the two ruling checks accept only a User author, the verdict-issue read keeps its Bot pin, and none holds a credential of its own — todo (wave 6)
- 36 Importable fact reader SDK and first shared read — implemented (wave 1)
- 37 Scoped forge mirror with persisted freshness, coverage and polling repair — todo (wave 7)
- 38 Forge event adapter, feedback observations and durable reevaluation demand — todo (wave 8)
- 39 Typed forge service contract and scoped client SDK — implemented (wave 3)
- 40 Authenticated forge serving and role executor custody — todo (wave 9)
- 41 Write-through forge receipts and read-after-write projection — todo (wave 10)
- 42 SHA-bound source queries and immutable result caching — todo (wave 10)
- 43 Incremental forge indexes and dependency-aware invalidation — todo (wave 11)
- 44 Shared Git object and fetch reuse qualification trial — todo (wave 11)
- 45 Forge service fault simulation and scoped cutover qualification — todo (wave 12)
- 46 Pure read-only mirror kernel and conformance — implemented (wave 2)
- 47 Admitted incremental forge readers for mirror ingestion — implemented (wave 2)
- 48 Bound native mirror response allocation before decoding — implemented (wave 3)
- 49 Retire claim-decay stored GitHub login fallback — implemented (wave 0)
- 50 Join admitted incremental reads to mirror observations — implemented (wave 4)
- 51 Store-injected mirror read-through coordinator and shared refresh gate port — implemented (wave 3)
- 52 Canonical PostgreSQL mirror store without execution dependencies — delivered, record owed (row: todo) (wave 3)
- 53 Qualified native mirror attempt accounting and retry metadata — delivered, record owed (row: todo) (wave 5)
- 55 Operator provisioning of known read-only refresh profiles — implemented (wave 7)
- 56 Read-only forge serving behind qualified caller authority — todo (wave 8)
- 57 Qualified local read-only caller authority and current-state producer — implemented (wave 4)
- 58 Refresh the forge cache from GitHub and GitLab CI hints — todo (wave 9)

### fresh-views (6 open)

- 01 input-sha stamp + refuse-when-stale helper for derived reads — todo (wave 0)
- 02 read-side loop views re-derive against live main: verifyloop plan + scanloop coalesce — todo (wave 1)
- 03 ready-flip gate re-verifies mergeability on main-advance — todo (wave 1)
- 04 shared append-only log discipline: verify-outcomes.jsonl merge=union + deskevidence post-write sha — todo (wave 0)
- 05 mirror-freshness gate: fail the release/CI when a mirrored stamped value drifts from its source — todo (wave 0)
- 06 reconcile ref-resolution across the brief-v2 id flag-day — todo (wave 0)

### graph-execution (37 open)

- 02 Workflow-pattern schema, node contract, and the implementation and research patterns — verified (wave 0)
- 03 Evidence coverage rule and the observe evidence kind — implemented (wave 1)
- 04 Recovery contract for effect-bearing nodes in drainloop — verified (wave 4)
- 05 Offline two-pattern experiment on frozen fixtures — todo (wave 10)
- 06 Run records and the replay/learning loop — todo (wave 11)
- 07 Flow instruments — service/wait split, CI-slot saturation, gate catch/override — implemented (wave 1)
- 08 Signal-triggered pattern — incident and regression — implemented (wave 2)
- 09 Versioned workflow instances and shared identity — verified (wave 1)
- 11 Optional pinned Laya provider with explicit CPU and GPU profiles — blocked (wave 1)
- 12 Reproducible decision evaluation and calibration manifests — todo (wave 2)
- 13 Deterministic admission over facts and bounded probabilistic advice — implemented (wave 1)
- 14 Bind admission and graph eligibility at the dispatch boundary — todo (wave 6)
- 15 Control profiles and complete scoped evidence exports — todo (wave 12)
- 17 Graph-linked release and outcome records without new authority — todo (wave 12)
- 18 Offline graph, advice and assurance integration proof — todo (wave 14)
- 19 Durable instance store and production coverage binding — todo (wave 6)
- 20 Shared loop-admin runner protocol and offline conformance kit — verified (wave 0)
- 21 Deterministic task controller with durable dispatch and waits — todo (wave 9)
- 22 Shared local harness adapter with Codex and Claude qualification — todo (wave 9)
- 23 Immutable candidate workspaces and independent check inputs — todo (wave 7)
- 24 Versioned author implement review pattern with bounded repair — todo (wave 12)
- 25 Exact-candidate publication and independent review evidence bridge — todo (wave 13)
- 26 Shared loop-admin launch supervision for desks and workflows — todo (wave 8)
- 27 Standing desk clients for the shared loop-admin — todo (wave 10)
- 28 Verifier domain contracts with qualified identities and candidate-bound acceptance — verified (wave 2)
- 29 Old and new regression floor for the verifier domain contracts — verified (wave 3)
- 30 Derived evaluation context and bounded validity — verified (wave 3)
- 31 Accountable principal and assurance provenance — implemented (wave 3)
- 32 Investigate criterion-level evidence freshness — verified (wave 0)
- 34 Signal input, signal classes and decision options in the workflow-pattern schema — verified (wave 1)
- 35 Runtime gate for signal patterns - admission refusal, class routes and the liveness hold — implemented (wave 2)
- 36 Canonical PostgreSQL foundation for read-only consumers — implemented (wave 0)
- 40 Extract the shared process runner with launch custody intact — implemented (wave 1)
- 41 Persist loop-admin journal and recovery in PostgreSQL — implemented (wave 2)
- 42 Supervise bounded invocations through the durable journal — todo (wave 6)
- 43 Expose caller-scoped launch control and qualify the shared journey — todo (wave 7)
- 45 A named consumer starts from a receipt for the producer's landed delivery — verified (wave 1)

### harness-portability (12 open)

- 03 Ruling: target harnesses, delivery channel, degradation matrix — implemented (wave 1)
- 04 Neutral-core skill bodies + per-harness binding files + neutrality lint — implemented (wave 2)
- 06 Codex packaging — generated manifest, coverage rule, install path — verified (wave 3)
- 07 Adoption docs, freshness registration, live Codex smoke protocol + first run — implemented (wave 4)
- 09 jcode desk-harness spike — measured parity + fleet-density for driving desks — implemented (wave 0)
- 10 SpecMem portable-memory spike — one stream's registers across Claude Code and a second harness — implemented (wave 0)
- 13 Cursor live-desk-smoke protocol + first run — implemented (wave 6)
- 14 Code de-house — land the stream's tool and packaging deliverables in the public tree — implemented (wave 6)
- 15 Public CI wiring + harnesslint clean-up for the de-housed tools — implemented (wave 7)
- 16 Codex long-context cap — compaction limit on every Codex desk launch, shipped in packaging, linted — todo (wave 7)
- 17 Skill frontmatter conformance lint — Codex / agentskills hard limits fail CI — implemented (wave 0)
- 18 Skill description routing check — TF-IDF collision NOTICE plus a rank-1 routing fixture with a ratchet — todo (wave 1)

### intake-class-routing (5 open)

- 01 Record and publish a handoff for every judged issue — implemented (wave 0)
- 02 The scan publishes recorded handoffs and land stops a judged exit without one — implemented (wave 0)
- 03 Give intake replay its own bound — implemented (wave 0)
- 04 Work the owed batch by class — implemented (wave 0)
- 05 New cells pin the intake role to a strong tier — implemented (wave 0)

### iso-9001 (7 open)

- 03 A finding closes on a fired control — the corrective-action effectiveness record — verified (wave 1)
- 06 The auditor one-pager — what Assay is and is not — implemented (wave 2)
- 07 Release by merge — the human merge is the cut and the authorizer — blocked (wave 2)
- 08 Versioned source obligations and project applicability — implemented (wave 0)
- 09 Prepare project assurance reviews from canonical evidence — todo (wave 13)
- 10 Reassess affected project reviews after source changes — todo (wave 14)
- 11 Qualify project assurance preparation on an offline corpus — todo (wave 15)

### measured-status (6 open)

- 01 Derive the deskkit exit-code table — record the convention ExitOK/Disabled/RateLimited/Refused/Unverifiable follow, and pin it with a test — implemented (wave 0)
- 02 Derive MinCorpus for the learned riskscore model against its 15-feature events-per-variable floor, or record the rationale — and pin it with a test — implemented (wave 0)
- 03 Derive the commsloop router's risk field from the envelope instead of hardcoding false, or record why false is sound — restore the risk:yes->tier:human backstop — verified (wave 0)
- 04 statusgen --lint: derive stale-FAIL vs missing-card from commit dates, and route each state to the verify desk instead of nudging a worker to hand-file a sign-off — verified (wave 0)
- 05 attribution.go: a same-identity author/verifier pair in a multi-identity repo becomes a hard PROBLEM, not a NOTICE — the independence gate the check exists to establish — implemented (wave 1)
- 06 model-floor: derive dispatch authority from the dispatch stamp, and give a first-class re-stamp path — stop refusing verdicts by guessing at a label actor's login — implemented (wave 1)

### milestone-support (13 open)

- 02 Negotiate reader capabilities through one shared contract — implemented (wave 1)
- 03 Load and validate versioned milestone records — verified (wave 2)
- 04 Add negotiated brief schema and prefixed authoring — verified (wave 2)
- 05 Build the combined milestone and brief dependency graph — verified (wave 3)
- 06 Bind milestone acceptance to existing evidence and decisions — implemented (wave 4)
- 07 Evaluate milestone readiness through the canonical eligibility API — implemented (wave 5)
- 08 Normalize PR trailers and claims through the shared resolver — implemented (wave 3)
- 09 Preserve workflow subjects and human rulings across aliases — implemented (wave 4)
- 10 Enforce milestone capabilities at dispatch and pickup — todo (wave 6)
- 11 Project milestone state into stream views and deskboard — verified (wave 6)
- 12 Preserve milestone scope and identity in history and exports — implemented (wave 6)
- 13 Trace and report a selected milestone through canonical readers — implemented (wave 7)
- 14 Qualify the two-binary rollout and prepare release adoption — todo (wave 8)

### performance-collection (9 open)

- 01 Local performance event contract, spool and offline report — blocked (wave 0)
- 02 Producer adapters for workflow, usage and local performance — todo (wave 4)
- 03 Separate TimescaleDB performance database and storage adapter — todo (wave 1)
- 04 Authenticated performance ingestion API — todo (wave 2)
- 05 Explicit resumable upload from the local spool — todo (wave 1)
- 06 Collection replay, retention, recovery and release qualification — todo (wave 5)
- 07 On-demand three-report bundle and thin skill — todo (wave 5)
- 08 Daily report generation and report-pack qualification — todo (wave 6)
- 09 Bounded performance issue and repair-PR loop — todo (wave 9)

### quality (3 open)

- 17 regression suite — TestRegression_ naming convention + count-can't-drop / vacuous-selector CI gate — todo (wave 0)
- 18 stub-coverage seam report — report-first list of test seams stubbed everywhere and exercised nowhere in production form — todo (wave 1)
- 19 qualgen re-fix metric — SZZ-traced fixes that repeat a defect an earlier fix already addressed — verified (wave 3)

### review-profiles (6 open)

- 01 Freeze assessment contracts and the offline replay kit — implemented (wave 0)
- 02 Implement the evidence-led performance profile — todo (wave 1)
- 03 Extend design-fit with the architecture profile — todo (wave 1)
- 04 Calibrate incremental findings and full review cost — todo (wave 2)
- 05 Integrate approved advisory routing and finding continuity — todo (wave 3)
- 06 Qualify operational assessment and the bounded repair handoff — todo (wave 3)

### server-controls (5 open)

- 01 Uniform-ruleset audit — define the target menu, read each repo's current ruleset state against it — todo (wave 0)
- 02 Standardize on rulesets and retire classic protection so controls are readable (#1020) — todo (wave 1)
- 03 The required-check enforcement pattern — a fine invariant as a required status check reported by a non-author-controllable runner — todo (wave 1)
- 04 Decision-dependency note — the credential/identity rulings that gate the credential-contract work — todo (wave 0)
- 05 Reference cross-operator / independent-approver check — the residual after require_last_push_approval, as a required status check — todo (wave 2)

### statusgen (44 open)

- 05 Drives phase 3 — anti-starvation floors + the hard critical tier (≤15/20 slots via a 2-pass fill, ≤6/8 workers, effectiveCap; a lexicographic never-buried tier fed by a stamped security label + a dependency-edge reciprocity lint so blockedCount is not gameable) — implemented (wave 1)
- 06 Findings register becomes a corroborated state machine — bounded shelving (parked) + transition guard on resolved/affects/parked — implemented (wave 1)
- 09 Opt-in statusgen telemetry — anonymized fleet-drift corpus (off by default) — implemented (wave 1)
- 15 Extract canonical eligibility and coverage evaluation API — verified (wave 1)
- 16 Hold an issue out of dispatch when a non-human removed its excluded label: both scanners hold the placeholder, the issue board holds the un-briefed row — implemented (wave 1)
- 17 `--scan-issues`: a `risk:high` label derives `gate: human` on the issue's placeholder (`risk:med` does not) — verified (wave 1)
- 18 `--scan-issues`: print a notice when an open issue derives `gate: human` and its placeholder reads `gate: model` (detect only, no write) — verified (wave 2)
- 19 Context handoff contracts and synthetic fixtures — verified (wave 1)
- 20 Offline future-state resolver with receipt and amendment validation — verified (wave 2)
- 21 Author skills consume the shared context handoff — verified (wave 4)
- 22 Product target records and compatible requirement parsing — verified (wave 1)
- 23 Product target binding and context drift assessment — verified (wave 3)
- 24 Portfolio allocation and capacity accounting — verified (wave 2)
- 25 Read-only portfolio and drift projections — todo (wave 4)
- 26 Extend statusgen phase measurements through the shared performance recorder — verified (wave 4)
- 27 Reject newly introduced actionable lint notices on changed briefs — delivered, record owed (row: todo) (wave 1)
- 28 Separate frozen historical notices from actionable lint findings — delivered, record owed (row: todo) (wave 1)
- 29 Run the existing structural row checks before writing a new brief — todo (wave 3)
- 30 Repair deterministic defects in active Verify rows with a reviewed dry run — todo (wave 2)
- 31 Backfill derivable active brief metadata without fabricating evidence — todo (wave 3)
- 32 Connect board drift notices to the existing reconciliation owners — delivered, record owed (row: todo) (wave 1)
- 33 Drive active notice severity from the existing registry after cleanup — todo (wave 9)
- 34 One owned scratch path for Verify rows — todo (wave 1)
- 35 Drain actionable notice debt in this repository without rewriting closed records — todo (wave 8)
- 36 Content-bound witness schema v2: the reader and the one digest owner — implemented (wave 1)
- 37 Content-bound witness schema v2: the writers and the desk readers — todo (wave 2)
- 38 One-time v1-to-v2 witness backfill where the witnessed content is still fetchable — todo (wave 3)
- 39 Board reader library: importable multi-root loader and the whole-board view — todo (wave 2)
- 40 Chain approved acceptance transitions, and let one approval correct a row's Command and Expect — implemented (wave 1)
- 41 Objective projection over the board view: critical path and ranked moves — todo (wave 3)
- 42 Queue projections from one board load: next-up, awaiting and brief info — todo (wave 3)
- 43 Desk read-side consumers call the board library in-process — todo (wave 4)
- 44 Hydration budget: profile a real tree and remove the dominant cost — implemented (wave 1)
- 45 Prepare an offline fail-first cache for the selected delivery — todo (wave 1)
- 46 Show reconcile-held rows as delivered, record owed — implemented (wave 1)
- 47 Hold the start: refuse to begin a gated brief whose design record or ruling is missing — todo (wave 1)
- 48 Enforce the incident object and its postmortem gate in the register lint — todo (wave 1)
- 49 Read the latest Verify run as data at the verified flip, with a two-direction regression corpus — implemented (wave 1)
- 50 Declared, path-checked row inputs for admitted verify rows — implemented (wave 1)
- 51 Qualify future evidence for the delivered read-through coordinator — implemented (wave 1)
- 52 Read every Evidence hold through the run-scoped Result-cell reader: close-verify, autoflip, verify-gate card, human-gate witness and acceptance route — todo (wave 2)
- 54 Define check-spec-v1 and the checks lint verb — todo (wave 1)
- 55 Convert legacy Verify rows to check-spec-v1 specs — todo (wave 2)
- 56 Prove what failed at the fail-first base — todo (wave 1)

### test-fixture-isolation (11 open)

- 01 Shared explicit fixture environment — todo (wave 0)
- 02 Statusgen Git fixture migration — todo (wave 1)
- 03 Desk fixture migration — todo (wave 1)
- 04 Hostile environment CI coverage — todo (wave 3)
- 05 Desk command fixture siblings — todo (wave 1)
- 06 Worktree fixture siblings — todo (wave 2)
- 07 Dispatch and fleet fixture siblings — todo (wave 1)
- 08 Statusgen remaining fixture siblings — todo (wave 2)
- 09 Nonmutating child fixture environment — todo (wave 1)
- 10 Compiled cellctl and shim fixture environment — todo (wave 2)
- 11 Deskkit origin fixture environment — todo (wave 2)

### tool-refactoring (11 open)

- 01 Bind operation subjects to explicit tracking, delivery and evidence repositories — implemented (wave 0)
- 02 Make dispatch planning and execution consume one validated operation subject — todo (wave 1)
- 03 Compile Verify rows and declared inputs through the existing document owner — implemented (wave 0)
- 04 Produce bounded row observations with base and head provenance — todo (wave 1)
- 05 Share outcome decoding and reduction between verification producers and readers — implemented (wave 0)
- 06 Model local cell lifecycle transitions using the existing cell-operation contract — implemented (wave 0)
- 07 Qualify the real cellctl binary with isolated lifecycle and environment fixtures — todo (wave 1)
- 08 Separate immutable publication preparation from fresh effect admission — todo (wave 1)
- 09 Migrate PR create, update and edit to the shared publication plan — todo (wave 2)
- 10 Migrate Evidence publication to bounded deltas and typed outcome admission — todo (wave 2)
- 11 Qualify the joined tool flow and prepare consumer-by-consumer retirement — todo (wave 3)

### verification-handoff (6 open)

- 01 Share the blocker disposition and routing contract — implemented (wave 0)
- 02 Persist verifier blockers without losing the handoff — todo (wave 5)
- 03 Require an accountable intake disposition before repair scheduling — implemented (wave 1)
- 04 Discover and claim the successor repair work — todo (wave 6)
- 05 Return repaired blockers to independent verification — todo (wave 7)
- 06 Qualify the handoff rollout and update desk guidance — todo (wave 8)

### verifyrun-services (5 open)

- 01 PostgreSQL server binaries in the verify-runner image — implemented (wave 1)
- 02 Per-row redaction, origin record and declared-name add-back for admitted rows — implemented (wave 1)
- 03 Disposable PostgreSQL lane for tagged rows in the witness Job — implemented (wave 2)
- 04 Admit an Env-only acceptance transition for delivered briefs — implemented (wave 1)
- 05 Move the held PostgreSQL rows onto the disposable lane (D7) — todo (wave 3)

### windows-port (9 open)

- 00 Build-tag split for the unix-only syscall sites in statusgen and desk-tools — verified (wave 0)
- 03 Windows install path — PowerShell-vs-Go-installer fork, then build — implemented (wave 2)
- 08 Go-native GitLab fleet provisioning — retire the bash+curl+jq script's Windows dependency — implemented (wave 1)
- 10 Verify in the harness container: the supported execution-witness runner on Windows — implemented (wave 3)
- 12 De-POSIX the desk-role skill prose, and close the two needs-port constants the install brief left behind — implemented (wave 4)
- 14 The Windows CI leg proves the desk-role runtime paths — pollers, tick, inbox, hooks — and retires the bash oracles it can — todo (wave 6)
- 15 deskinbox html + flow — the self-contained page renderer and the pipeline-flow model (split from windows-port/13) — implemented (wave 5)
- 16 deskfleet renew + the Go-owned fleet tables — port the GitLab PAT renewal, single-source the role table in Go — todo (wave 2)
- 17 Go-only GitLab fleet — prove deskfleet live, then retire the bash fleet scripts and every doc that names them — todo (wave 5)

## Done briefs

_`done*` = unbacked (I-08 point quality): the row's Evidence section is empty and/or its Verified/Reviewed cells aren't dated+attributed per brief-16 — see `--lint` for the full list. Plain `done` is evidence-backed._

_`done‡` / `verified‡` = closed over an **UNRUN risk-bearing Verify row**: a live/mutating check with no completed Evidence row behind it. UNRUN is DERIVED from Verify-vs-Evidence coverage — a row counts as run only when an Evidence row names it with a date and a runner, so silence reads as unrun. `--lint` names each one and whether it was routed to a follow-up._

### apps-installer (2 done)

- 01 Role→App indirection — six desk roles on N GitHub Apps without symlinks — done (wave 0)
- 05 `deskavatar` — deterministic per-adopter App avatars with a 20 px legibility proof — done (wave 0)

### brief-quality (1 done)

- 01 Define the brief assessment and outcome contract — done (wave 0)

### build-less-brittle (8 done)

- 01 Semantic-owner index in docs/contracts.md — one meaning, one home — done (wave 0)
- 02 design-fit: in every new brief — owner, contract, retires, weight, why-add — done (wave 1)
- 03 Weight counter and CI ratchet (a Go test, not a verb) — done (wave 0)
- 04 Intake files by error class; a recurring class triggers a design brief, not another point fix — done (wave 2)
- 07 Rule register (owner, invariant, justifying issue, catch source) and the monthly rule diet — done (wave 1)
- 08 Hotspot metric (churn × complexity, temporal coupling) from git history, and the brittle mark — done (wave 1)
- 10 Architectural fitness functions in CI: dependency direction, the hub's import allow-list, and one implementation per registered meaning — done (wave 2)
- 12 The refactor oracle: what a redesign is coded against — intent, failure modes, triaged characterization tests, invariants, and an acceptance rule — done (wave 5)

### comms-core (1 done)

- 01 Extract the comms contract and isolate Assay policy — done (wave 0)

### composability (3 done)

- 00 Component manifests, key catalogue, and the resolve/cycle lint — done (wave 0)
- 01 Reactive activation — a missing extension key downs one component, not the fleet — done (wave 1)
- 04 Harness as an exclusively-bound key — adapters as components — done (wave 1)

### contributor-trust (1 done)

- 04 Review depth by tier — an unknown author's pull request gets a claims-versus-diff fact check and a fail-first reproduction — done (wave 1)

### derived-board (4 done)

- 01 brief-v2 spec — derived lifecycle cells, generated table, reserved graph keys; public re-stage of brief-rules + template — done (wave 0)
- 02 `Brief:` trailer — the PR→brief link, required by deskpr create, linted on main — done (wave 0)
- 05 desk skills — reference the brief, never flip the cell (author-brief, worker-desk, pr-review-desk, verify-desk; public copies) — done (wave 1)
- 12 A docs-only pull request is not delivery of a code brief — done (wave 0)

### desk-containers (3 done)

- 01 base image — toolchains, desk-tools, assay skills, persistent-volume layout — done (wave 1)
- 03 per-desk images (named by desk) + build matrix + publish wiring — done (wave 2)
- 04 interactive desktop launch script (desk-run.sh) — done (wave 3)

### desk-supervision (10 done)

- 01 Observable probes + the `desksupervise` observer — liveness that bites — done (wave 0)
- 02 Per-run stop signal — `STOP.run.<key>` flag + desk-window stop on observer signal — done (wave 1)
- 03 Eligibility reconciliation — stop a run whose item became ineligible — done (wave 2)
- 05 Per-class concurrency reservation — fresh / resume / rework caps in the planner — done (wave 0)
- 06 Workpad — one upserted progress comment per PR — done (wave 0)
- 07 Runtime snapshot — `desksupervise status` for operators and the console — done (wave 1)
- 16 Verification wake conditions — stop repeating unchanged blocked checks — done (wave 0)
- 17 Verification failures create durable worker repair obligations — done (wave 1)
- 22 Configure provider, model and effort per cell role — done (wave 0)
- 34 Worker usage counts at claim release — counts only, never transcripts — done (wave 1)

### desk-tools (16 done)

- 04 Deterministic runner: execute rows, batch ~5 min, sign, file verdict issues — done (wave 1)
- 05 Escape-valve `Decide()` primitive in deskkit — enum-bounded agent consults for deterministic loops — done (wave 1)
- 06 Roster from deployment — resolve trust / role-binding config from the cell registry + mounted secrets, not a machine-local `roster.env` (design direction) — done (wave 1)
- 08 `deskgit push` / `deskgit fetch --as <role>` — authenticated transport from the role's token file — done (wave 1)
- 09 `desktoken coverage <role>` — list the repositories a role's App installations can see — done (wave 1)
- 10 `deskclaim stale` + branch-liveness on `acquire` — reclaim a dead session's claim through the tool, not by hand — done (wave 1)
- 12 `statusgen brief <stream/NN>` — resolve an item key to its file, frontmatter and board row, as JSON — done (wave 1)
- 13 `pr-monitor.sh` — a paced, per-repo head-sha / draft-state PR monitor shipped in the plugin tree — done (wave 1)
- 14 bodycheck — three measured false-positive classes into the negative corpus, plus `--explain` — done (wave 1)
- 16 `deskevidence` — an Evidence block equivalent to one already standing is a no-op, not a second block — done (wave 1)
- 20 Cross-repo triage/verify evidence binds to the remote — a sibling checkout must be cross-checked, not trusted as-is — done (wave 1)
- 22 Trust-gate account-liveness NOTICE — `deskroster liveness` reads what GitHub currently says about a trusted login, without touching `TrustedAuthor`'s verdict — done (wave 1)
- 24 Audit ledger — bounded tail read in `Guard`, no `desktoken` cache-reuse rows, daily rotation, and a `deskaudit tail` read verb — done (wave 2)
- 25 One token lookup per owner per process — a memo in front of the minter, and `desktoken` consulting its cache BEFORE it resolves the install id — done (wave 2)
- 39 Extract shared review observation and pure planning contracts — done (wave 2)
- 58 Benchmark compile-once mutation execution — done (wave 1)

### desktools-go-git (5 done)

- 01 inventory freeze + gitexec single-seam contract + golden harness + counting CI gate — done (wave 1)
- 02 gitcore package + in-process transport/auth (BasicAuth) + go-git pin — done (wave 2)
- 03 migrate read/plumbing verbs (read-heavy tools) to gitcore — done (wave 3)
- 04 migrate deskpushguard detection reads to gitcore (parity + mutation test) — done (wave 3)
- 07 deskmerge exception — fence the trial merge as the sole git-binary caller, migrate the rest — done (wave 3)

### desktools-v2 (5 done)

- 01 audit & inventory — enumerate every gh shell-out + hardcoded-forge-assumption site (file:line) — done (wave 1)
- 02 the v2 seam contract + the ban-lint (advisory/counting first) — done (wave 2)
- 04 deskclose reads an authorizing comment by its stated kind — retire the kind-less default (#1019) — done (wave 2)
- 65 Measure own forge request timing and GraphQL cost — done (wave 3)
- 69 Specify extensible JSON contracts and migration targets — done (wave 1)

### forge-gitlab (12 done)

- 01 Forge interface extraction in deskkit — github impl pinned by goldens — done (wave 1)
- 02 gitlab forge implementation — MRs, notes, approvals, statuses over REST v4 — done (wave 2)
- 03 GitLab token custody — rotate-on-mint + expiry backstop in desktoken — done (wave 2)
- 04 Fleet provisioning script + adopter doc + ci-config-project runbook — done (wave 3)
- 06 Ultimate refinements — custom reviewer role + external-status-check verdict lane — done (wave 5)
- 07 GitHub forge backend on go-gh — retire the exec-`gh` shell path — done (wave 2)
- 08 Close the forge surface — enumerated operations, no passthrough, shell-exec ban — done (wave 3)
- 09 GitLab reviewer write path — deskpost verdict/comment/ready + deskfile/desktoken PAT auth — done (wave 4)
- 10 GitLab trust-events + commit author-login for the deskpost trust read — done (wave 5)
- 14 The public-repo gate reads the forge that serves the repo — every verb, not one — done (wave 3)
- 15 The GitLab runbook's missing keys — forge binding, board-push credential, source-pin lane — done (wave 4)
- 17 An enforceable merge gate on GitLab Free — the unresolved review thread — done (wave 5)

### forge-neutral (6 done)

- 03 Write verbs A — deskpost, deskreply and deskflip onto the resolver — done (wave 2)
- 05 Claim layer — the GitLab shape of refs/dispatch/* and its release — done (wave 2)
- 06 Read verbs — deskboard, issueboard, scanloop and the loop planners on the seam — done (wave 3)
- 08 statusgen forge-aware — init's CI scaffold, auto-flip corroboration, honest claim decay — done (wave 4)
- 12 deskboard non-board reads onto the seam — done (wave 4)
- 54 Canonical PostgreSQL refresh gate and admitted read-through integration — done (wave 6)

### graph-execution (4 done)

- 01 Eligibility evaluator — gates and feathers become gating, with a reason — done (wave 0)
- 10 Typed advice and separate deterministic policy records — done (wave 0)
- 16 Cell ownership, cumulative budgets and restoration fencing — done (wave 5)
- 33 Merge as a human decision node, and a derived risk-input mapping — done (wave 0)

### harness-portability (5 done)

- 01 Codex capability ground-truth — measured matrix, not inherited prior art — done (wave 0)
- 02 Kill the drift debt — re-sync the bundle, flip the canonical home — done (wave 0)
- 05 Resident rules — one source, per-harness delivery generated — done (wave 2)
- 11 Durable-monitor capability + residual harness-token prose-audit — done (wave 3)
- 12 Cursor — the third harness column — done (wave 5)

### iso-9001 (4 done)

- 01 Emit the tool-validation evidence pack as a release asset — done (wave 0)
- 02 Align three shipped disclosures with the code they describe — done (wave 0)
- 04 Record the authorizing human in the release itself — done (wave 1)
- 05 Records control and retention, stated once — done (wave 1)

### milestone-support (1 done)

- 01 Extract one shared typed work-reference resolver — done (wave 0)

### quality (16 done)

- 01 qualgen miner skeleton — go-git extraction, incremental mine, three-state plumbing — done (wave 0)
- 02 M1 line-operation taxonomy + churn / rework rate (GitClear-aligned) — done (wave 1)
- 03 M1 hotspots + knowledge distribution (SPOF) + change coupling — done (wave 1)
- 04 M1 instruction-layer brittleness — reference-validity + doc↔code co-change staleness — done (wave 1)
- 05 single-writer QUALITY.md trend view + metrics/defects/attribution artifact schemas — done (wave 2)
- 06 M2 fix identification — pluggable fix-linkage adapter + GitHub-labels reference adapter + evidence tiers — done (wave 1)
- 07 M2 B-SZZ inducing-commit trace + derived defect metrics — done (wave 2)
- 08 `pr <n>` mode — per-file risk features (generic riskscore feed) — done (wave 3)
- 09 `check <paths>` mode — brittleness screen for a named file set — done (wave 2)
- 10 M3 stage attribution — deterministic dossier + judgment stage-call + per-stage defect ledger — done (wave 3)
- 11 DORA join — quality denominator + traced-CFR refinement + pluggable delivery-metrics source — done (wave 3)
- 12 M4 gate-yield accounting + ritual-effectiveness natural-experiment joins — done (wave 4)
- 13 M4 session forensics — pluggable telemetry-source interface + file reference adapter — done (wave 3)
- 14 closing the loop — auto-filed refactor work + quality error-budgets + RETRO output feed — done (wave 5)
- 15 learned riskscore graduation — JIT defect-prediction model with heuristic fallback — done (wave 3)
- 16 code-slop forensic sweep lane — deterministic suspects → agent verification → evidenced report — done (wave 1)

### statusgen (12 done)

- 01 30-day statusgen check-firing audit — retire cold --lint rules — done (wave 1)
- 02 Issue metrics — statusgen --issues: standard counts + age/sitting-time + internal-vs-external + by-raising-desk — done (wave 1)
- 03 Self-improvement metric — loops that self-diagnose AND self-resolve (agent-raised + agent-fixed, no human touch) vs human-touched — done (wave 2)
- 04 Ladder-position indicator — one computed adoption-step number (behavioral axes, never tooling) on the board + roadmap deck — done (wave 1)
- 07 New brief-flow metrics in statusgen — done (wave 1)
- 08 Composite AssayScore computation — done (wave 2)
- 10 statusgen graph export — derived-only DOT + JSONL from the existing parse tree, evaluated on real multi-hop questions — done (wave 1)
- 11 DORA/insights hybrid — Apache DevLake for commodity metrics, our methodology metrics retained — done (wave 1)
- 12 `homed-in: <owner/repo>` brief field — exclude a brief whose deliverable lives in another repo from THIS board's Next-up, keep its tracking row, carry the target repo — done (wave 1)
- 13 Cadenced roadmap artifacts — `--cadence weekly\|monthly` window computation reusing the roadmap renderer, a `theme:` render rule, config-driven priority order and brand — done (wave 1)
- 14 `--lint`: flag a Verify row whose `go test -run` selector can pass on "no tests to run" (vacuous-selector rule) — done (wave 1)
- 53 Require independent controls for the read-through coordinator — done (wave 2)

### windows-port (9 done)

- 01 Release build matrix — windows/amd64 + windows/arm64 + sha256s — done (wave 1)
- 02 Portability audit — enumerate + triage the shell-assuming surfaces — done (wave 0)
- 04 Windows CI leg — statusgen --lint + a desk-verb smoke on Windows — done‡ (wave 2)
- 05 Adoption-doc delta — the Windows adopter walkthrough — done (wave 3)
- 06 Manifest-driven bootstrap — resolve tag + sha256 from the committed manifest, and write PATH — done (wave 3)
- 07 deskinstall --harness cursor — place the skills/references tree and write the AGENTS.md bindings — done (wave 3)
- 09 Three-command Windows install — widen the install skill's scope, collapse the walkthrough, correct the CI skew — done (wave 4)
- 11 Portable desk-role pollers — inbound + PR monitors and the tick emitter as Go verbs; scanloop arms a binary, not /bin/bash — done (wave 4)
- 13 assay-inbox.sh → a Go `deskinbox` verb — table + walk (the inbox engine's shared core; html + flow split to windows-port/15) — done (wave 4)

## Withdrawn briefs

_Terminal: retired by a later decision or merged into a successor. Not counted in any done ratio, never dispatched._

### desk-tools (1 withdrawn)

- 65 Read each Verify row's disposition from a field the verifier tooling writes, not from Evidence prose — withdrawn 2026-12-22 — superseded by statusgen/49, statusgen/52

### desktools-v2 (15 withdrawn)

- 24 Migrate desksupervise to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/26
- 26 Migrate deskclose to Cobra and Viper — withdrawn 2026-10-18 — superseded by forge-neutral/39, forge-neutral/40, forge-neutral/41
- 27 Migrate deskpost to Cobra and Viper — withdrawn 2026-10-18 — superseded by forge-neutral/39, forge-neutral/40, forge-neutral/41
- 28 Migrate deskroster to Cobra and Viper — withdrawn 2026-10-18 — no successor
- 31 Migrate the push and write guards to Cobra and Viper — withdrawn 2026-10-18 — superseded by forge-neutral/40, graph-execution/04
- 32 Migrate the scan and cluster guards to Cobra and Viper — withdrawn 2026-10-18 — superseded by forge-neutral/40, graph-execution/04
- 33 Migrate the token and claim custody verbs to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/19, graph-execution/16, forge-neutral/40
- 34 Migrate the preflight and git transport verbs to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/22
- 36 Migrate the merge authority verbs to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/04, graph-execution/25
- 37 Migrate deskflip and deskevidence to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/25, composability/03
- 38 Migrate the PR writer verbs to Cobra and Viper — withdrawn 2026-10-18 — superseded by forge-neutral/39, forge-neutral/40, forge-neutral/41
- 39 Migrate the issue writer verbs to Cobra and Viper — withdrawn 2026-10-18 — superseded by forge-neutral/39, forge-neutral/40, forge-neutral/41
- 40 Migrate verifyloop and reviewloop to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/21
- 41 Migrate the scan and monitor loops to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/26, forge-neutral/37
- 43 Migrate fanoutloop, desktick and deskdigest to Cobra and Viper — withdrawn 2026-10-18 — superseded by graph-execution/26

## Totals

**40** streams (**31** active, **0** paused, **9** parked) · **128/676** briefs done · **16** withdrawn · completed initiatives: see `docs/archive/`
