---
brief: assay:assay:agent-execution:10
title: Evaluate a Pi Durable runner with offline recovery fixtures
why: Pi Durable may remove conversation and tool-recovery machinery we would otherwise maintain. A bounded experiment must show which code can be omitted without weakening invocation ownership, uncertain-effect handling or independent acceptance.
wave: 1
depends: ["graph-execution/20"]
unblocks: ["agent-execution/11"]
effort: M
gate: model
risk: {regulatory: "no", customer: "no", irreversible: "no", sensitive-data: "no"}
issues: []
schema: brief-v2
version: 2
id: f3d1b020-c31b-4e6c-ac2c-d13bd404ff60
authored: 2026-10-22 by runtime pilot authoring session
sources:
- docs/proposals/non-ci-architecture/27-agent-execution-environments.md
- docs/proposals/non-ci-architecture/11-target-architecture.md
- docs/proposals/non-ci-architecture/14-storage-forge-graph.md
- spec/loop-admin-runner-v1.md
- freshness-checked 2026-10-22 @ ecc895ce2dd5989ff2119fb7aeeed5e1e0b8761e (origin/main)
- "Pi source 8c03fef4d3b7ecf7a9e8cc5b1312ff60ec2be149: packages/durable/src/harness/tool.ts, README.md and src/testing/storage-conformance.ts"
- "Vercel durable-harness source fb056a3c08549fdad9b87ed8358a27e2097ded11: packages/pi-world, packages/durable-harness/src/pi-durable.ts and test/pi-durable-sigkill.test.ts"
exec-tier: strong
exec-tier-why: Cross-process recovery, capability honesty, late ownership and effect reconciliation require concurrency and boundary reasoning.
domain: complicated
outcome: none
consumers:
- "loopadmin/experiments/pirunner/: follow-up agent-execution/10 (this brief; experimental adapter and recovery fixtures)"
- "loopadmin/testdata/pirunner/: follow-up agent-execution/10 (this brief; source, result and fault manifests)"
- "docs/reports/agent-execution/pi-runner-pilot.md: follow-up agent-execution/10 (this brief; decision and deletion map)"
- "loopadmin/README.md: follow-up agent-execution/10 (this brief; explicit offline invocation only)"
- "loopadmin/go.mod: follow-up agent-execution/10 (this brief; ignore directive keeps the Node tree out of the Go package walk)"
- "ci/staged-workflows/loopadmin.yml: follow-up agent-execution/10 (this brief; offline experiment test coverage)"
- "loopadmin/runner/: out-of-scope (consume its existing API and conformance kit unchanged)"
- "loopadmin/supervisor and loopadmin/adapters/localharness: out-of-scope (graph-execution/26 and /22 retain implementation; this optional result does not block them)"
- "managed persistence, controller and role executors: out-of-scope (existing R2/R4 and agent-execution/03-04 retain adoption and integrated qualification)"
files:
    - loopadmin/experiments/pirunner/adapter.go
    - loopadmin/experiments/pirunner/pilot_test.go
    - loopadmin/experiments/pirunner/node/package.json
    - loopadmin/experiments/pirunner/node/package-lock.json
    - loopadmin/experiments/pirunner/node/tsconfig.json
    - loopadmin/experiments/pirunner/node/src/
    - loopadmin/testdata/pirunner/
    - loopadmin/go.mod
    - loopadmin/README.md
    - ci/staged-workflows/loopadmin.yml
    - docs/reports/agent-execution/pi-runner-pilot.md
    - changelog/agent-execution-10-pi-runner-pilot.md
checks:
  - id: "1"
    class: ci
    run: npm --prefix loopadmin/experiments/pirunner/node run build
    expect:
      - {kind: stdout, op: contains, value: tsc}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; pinned TypeScript compiler builds the checked Node bridge; output contains `tsc`; no downloads
  - id: "2"
    class: ci
    tags: [flow]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotContract$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotContract " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "3"
    class: ci
    tags: [flow]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotRestart$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotRestart " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "4"
    class: ci
    tags: [flow, mutation]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotEffects$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotEffects " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "5"
    class: ci
    tags: [flow, mutation]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotAuthority$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotAuthority " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "6"
    class: ci
    tags: [flow]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotStopAndObserve$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotStopAndObserve " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "7"
    class: ci
    tags: [flow]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotAccounting$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotAccounting " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "8"
    class: ci
    tags: [flow, dereference]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotDecisionEvidence$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotDecisionEvidence " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "9"
    class: ci
    tags: [flow, mutation]
    run: '(cd loopadmin && pi_out=$(mktemp) && trap ''rm -f "$pi_out"'' 0 && GOWORK=off go test -tags pirunner -count=1 -v -run "^TestPiPilotNegativeControls$" ./experiments/pirunner > "$pi_out" 2>&1 || { cat "$pi_out"; false; } && grep -F -- "--- PASS: TestPiPilotNegativeControls " "$pi_out" && ! grep -F -- "--- SKIP" "$pi_out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exact named PASS; no `--- SKIP` line; the corresponding corpus group ran against the real experimental path with no absent cases; a failing run prints its retained output
  - id: "10"
    class: ci
    run: 'git merge-base --is-ancestor db4031c14ecde8bc1555b7dcb3d71c1a4b550fa5 HEAD && o=$(mktemp) && trap ''rm -f "$o"'' 0 && statusgen --consumers --brief agent-execution/10 --delivery db4031c14ecde8bc1555b7dcb3d71c1a4b550fa5 --base 0e21d4bc55d421f2de0026389a0ba4ce15893d8c > "$o" && cat "$o" && grep -q -F -- ''summary: 6 corroborated, 0 disproved, 3 unchecked,'' "$o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: implementation routing corroborates; out-of-scope judgments remain reviewer-owned; use retained delivery base after merge
  - id: "11"
    class: ci
    tags: [neighbour]
    run: (cd loopadmin && GOWORK=off go test -count=1 ./runner/conformance)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: output names `github.com/medici-finance/assay/loopadmin/runner/conformance`; existing suite remains green
  - id: "12"
    class: ci
    tags: [neighbour]
    run: (cd loopadmin && probe=experiments/pirunner/node/node_modules/go-walk-probe && pkgs=$(mktemp) && mkdir -p "$probe" && trap 'rm -rf "$probe" "$pkgs"' 0 && printf 'package probe\n' > "$probe/probe.go" && GOWORK=off go list ./... > "$pkgs" && ! grep -Fx -- github.com/medici-finance/assay/loopadmin/experiments/pirunner "$pkgs" && ! grep -F -- /experiments/pirunner/node/ "$pkgs")
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the default `loopadmin` package set lists neither the exact experiment package nor any package under its Node tree, although a Go package is planted in the install directory as a positive control (removed on exit); a listed line names which exclusion failed: the build tag (exact package) or the `go.mod` ignore directive (path under `node/`); so normal `go test ./...` needs no Node, compiles no installed npm content and stays green'
  - id: Q1
    class: model
    target: Are the two unproven statements of the pilot report repaired? It says that the ledger alone refuses a stale owner, but the test only pauses the owner, and it leaves compaction and the follow-up inbox to Pi without naming a Pi file or API. A good answer names a run with a replaced owner and the Pi source, or shows both marked as unproven.
---

# Brief 10 — Evaluate a Pi Durable runner with offline recovery fixtures

## Context

files: `loopadmin/experiments/pirunner/adapter.go` (planned), `loopadmin/experiments/pirunner/pilot_test.go` (planned), `loopadmin/experiments/pirunner/node/{package.json,package-lock.json,tsconfig.json,src/}` (planned), `loopadmin/testdata/pirunner/` (planned), `loopadmin/go.mod` (one `ignore` directive), `loopadmin/README.md`, `ci/staged-workflows/loopadmin.yml`, `docs/reports/agent-execution/pi-runner-pilot.md` (planned), `changelog/agent-execution-10-pi-runner-pilot.md` (planned) — new experiment/report/fixture paths are planned deliverables, not present behavior. No live workflow file, Go core API, production profile or default adapter is changed.

single-point-of-failure: trusting a resumed tool's original authorization — backed by an independent synthetic effect executor's current-owner check; bypass the upper adapter check to prove that lower boundary refuses. These fixtures qualify an experimental integration, not production custody.

facts:
- At public main `ecc895ce2dd5989ff2119fb7aeeed5e1e0b8761e` on 2026-10-22, `loopadmin/runner` implements `Adapter` (Start/Observe/Cancel/Reconcile), `Client`, capabilities and the exported `conformance.RunAll`/`Subject`/fault `Control`. `Client` state is in memory; durable launch journaling belongs to graph-execution/26. No `workflow/`, `loopadmin/supervisor/` or real harness adapter exists at this inspection.
- `graph-execution/20` is independently verified in the source board; this brief consumes that contract unchanged. The existing `runner/conformance` package passed a fresh authoring check on 2026-10-22. No Pi adapter or recovery experiment was executed while authoring this brief.
- Pi source `8c03fef4d3b7ecf7a9e8cc5b1312ff60ec2be149` labels Durable experimental and declares version 1.4.0/Node >=22.19. Its initial tool `call` runs `beforeTool`, persists intent, then runs the tool. Recovered `execute` can rerun a safe tool without repeating that initial hook. Stored and current replay policies must both permit safe recovery.
- Pi input `requestId` deduplicates submissions, not Assay launches. Built-in storage has one process owner and no cross-process locking. SQLite is an offline reference backend here, not a second managed coordination store.
- Vercel source `fb056a3c08549fdad9b87ed8358a27e2097ded11` labels durable-harness experimental; its development Pi tuple is 1.0.4, not inspected Pi main 1.4.0. Its World journal/queue and session fencing are useful comparison evidence; compatibility is unproven. Its public Claude/Codex adapters require Vercel Sandbox.

layering: One experiment package in the existing loopadmin module implements `runner.Adapter` over a private bounded JSON-lines bridge to one pinned Node/Pi process. The process boundary isolates the dependency and its termination/restart lifecycle; it creates no supported protocol, listener, service or launcher. Existing `runner.Client` and conformance drive it. A separate fixture-owned effect ledger enforces synthetic current authority independently. Task 2 and Verify 2/5 prove those boundaries; no workflow store or controller is imported.

design-fit:
  owner: loopadmin/runner owns the reused invocation contract; the experiment owns only adapter translation and measurement
  contract: none — no invocation semantic-owner row is declared in docs/contracts.md at the inspected revision; spec/loop-admin-runner-v1.md is the existing contract, unchanged
  retires: []
  weight: "verbs +0, flags +0, production refusals +0, production rule-text lines +0; one experiment package and dependency lockfile behind the `pirunner` build tag, plus one `ignore ./experiments/pirunner/node` directive in `loopadmin/go.mod`, so default `go test ./...` never builds the package or anything installed under its Node tree"
  why-add: n/a for those dimensions; an experiment is needed before delegating runtime recovery, and the report must show concrete omissions/removals rather than add a second implementation permanently

## Read first

- [Controlling execution-environment amendment](../../proposals/non-ci-architecture/27-agent-execution-environments.md), [whole-system target](../../proposals/non-ci-architecture/11-target-architecture.md) and [PostgreSQL/recovery owner](../../proposals/non-ci-architecture/14-storage-forge-graph.md).
- [Existing runner specification](../../../spec/loop-admin-runner-v1.md), `loopadmin/runner/{adapter,client,request,result,usage}.go`, `loopadmin/runner/conformance/{kit,claims,hostile}.go` and [module usage](../../../loopadmin/README.md).
- [Local adapter /22](../graph-execution/brief-22-local-harness-adapter.md), [supervisor /26](../graph-execution/brief-26-shared-loop-admin.md), [profile contract /01](brief-01-qualified-execution-profile.md), [readiness /03](brief-03-local-readiness-enforcement.md) and [integrated recovery /04](brief-04-recovery-effect-qualification.md).
- [Library-first ownership](../../library-first.md), [Go engineering](../../go-engineering.md) and [regression floor](../../proposals/non-ci-architecture/15-regression-from-day-one.md).
- Pinned public upstream [Pi tool recovery](https://github.com/earendil-works/pi/blob/8c03fef4d3b7ecf7a9e8cc5b1312ff60ec2be149/packages/durable/src/harness/tool.ts), [Pi storage conformance](https://github.com/earendil-works/pi/blob/8c03fef4d3b7ecf7a9e8cc5b1312ff60ec2be149/packages/durable/src/testing/storage-conformance.ts), [Vercel SIGKILL test](https://github.com/vercel-labs/durable-harness/blob/fb056a3c08549fdad9b87ed8358a27e2097ded11/packages/durable-harness/test/pi-durable-sigkill.test.ts) and [World integration](https://github.com/vercel-labs/durable-harness/blob/fb056a3c08549fdad9b87ed8358a27e2097ded11/packages/pi-world/README.md).

## Ground rules and bounded scope

- Isolated branch and draft PR; no merge, deployment, workflow dispatch, profile enrollment, credentials or provider/model/cluster calls. All models are faux/scripted and effects use a synthetic executor. No package lifecycle script runs, from any dependency, reviewed or not (`--ignore-scripts`, below).
- Pre-stage a vetted exact Node/Pi/compiler tuple, Go dependencies and source fixtures with integrity hashes. Then build/run the evidence corpus in the approved Linux offline verification environment with network denied, no secrets, host configuration or Docker socket exposed. Missing dependencies/isolation are could-not-check; do not weaken isolation to download them. Acquisition is separate from the network-off evidence run.
- One role/profile and one active admitted invocation; a second frozen process is permitted only for the takeover negative test. Exercise standing/workflow request shapes without creating a graph store. Use a child-process fixture, not the unfinished production supervisor.
- Stream admission under amendment 27 activates no runtime or profile. This brief is a planning record and cannot activate anything. Stop implementation at implemented; independent verification owns verified/done.
- **Opt-in, never default CI.** Every Go file in `loopadmin/experiments/pirunner` (tests included) carries `//go:build pirunner`. Default `GOWORK=off go test ./...` in `loopadmin` therefore builds and selects nothing from the package and stays green on a runner with no Node, Pi or npm packages. The tag covers only the experiment's own Go files: the Go package walk skips `.`/`_`-prefixed directories, `testdata` and nested modules, but not `node_modules`, so Go source shipped by an installed npm package would otherwise be compiled and run by a default `./...`. `loopadmin/go.mod` therefore carries `ignore ./experiments/pirunner/node`, which removes the whole Node tree and its install directory from every `./...` pattern in the module (`go list`, `go vet`, `go test`, and the mutation gate's copies). `gofmt -l .` is not bounded by that directive, so no existing format/vet/test step runs in a tree where the pinned set is installed in place. Verify row 12 proves both exclusions, with a planted Go package under the install directory as its positive control. Verify rows 2-9 pass `-tags pirunner`, and fail-not-skip (Task 1) applies once the tag is set: a missing Node/Pi artifact then fails the test. Do not weaken fail-not-skip to make default CI green, and do not commit a vendored `node_modules` tree or prebuilt bundle to make the tagged tests self-contained; dependencies come only from the pre-staged, integrity-pinned set. Acquisition and every later run use `--ignore-scripts` unconditionally (`ignore-scripts=true` in the experiment's npm config), with no registry egress in the evidence run.
- **CI coverage is staged and maintainer-gated.** The staged coverage line is a separate job (or a step that installs the pinned set only after the existing format/vet/test step and mutation gate have finished), not an edit to the existing `go test -timeout 120s ./...` line, running `go test -tags pirunner -timeout 20m ./experiments/pirunner` over the pre-staged pinned set only. Adding Node or third-party packages to the self-hosted runner, or ending the staged loopadmin workflow's no-third-party-fetch invariant, is a maintainer ruling at promotion, not an implementer default; the implementer stages the workflow text and does not promote it. If CI is to fetch packages, re-author this brief's risk block and gate first.
- Cap this investigation at five engineering days from implementation pickup. Record effort; at the cap deliver go/no-go/unknown with partial evidence and remaining work instead of expanding into a controller, PostgreSQL backend or managed launcher. The cap is an investigation bound, not a delivery forecast.
- No production deletion in this brief. No generic retry engine, workflow host, transport service, credential broker, production permission hook or forked Pi core. If the work cannot remain M-sized within these exclusions, return the uncovered slice for separate authoring.

## Task

1. **Pin and reproduce.** Record exact package/compiler/Node versions, source revisions, lockfile integrity, license notices and supported OS. Record in `source-manifest.json` who vetted the tuple, the Node runtime checksum and the lockfile integrity before the network-off run, and have row 8 dereference that record. Select one compatible Pi tuple; never assume Pi main works with Vercel's development pin. Retain only minimal attributed source fixtures/hashes needed to dereference the report, not complete upstream trees. No npm/provider downloads occur in tests. Missing runtime/build artifacts fail the test rather than skip it. Add `ignore ./experiments/pirunner/node` to `loopadmin/go.mod` in the same change that adds the Node tree (ground rules, opt-in rule). Record the implementation pickup assessment against the current target/contracts, absent production components and active work: continue/adapt/hold with reasons.
2. **Use the real runner contract.** Implement an experimental Go `runner.Adapter` and `conformance.Control` over the Node harness. Run the exported `conformance.RunAll` against it through the real `runner.Client`. The Control must implement `conformance.ModelSwitcher`: the model-fallback case skips without it, and rows 2-9 fail on any `--- SKIP`. If the adapter declares no qualified profile (`runner.ProfileDeclarer`), say so in the report, because the profile-admission case then passes without exercising the adapter. Fault control must drive the Node/Pi adapter, not substitute a second Go fake for the subject. Keep injection controls test-owned, unavailable to managed profiles. Support a tested launch-token budget scope; refuse unsupported scopes/required capabilities. Pin actual model/profile/tools and preserve missing cost as unknown. Do not claim full process preservation or cancel acknowledgment from an abort request alone.
3. **Separate identities and authorities.** Persist the immutable invocation descriptor and stable `(caller, invocation, generation)` to Pi session/submission mapping in the disposable experiment directory before acknowledging start; recovery reconciles that mapping and changed payloads cannot reuse an identity. This is a fixture store with an explicit loss classification, not graph-execution/26's journal. Caller/effect authority stays in the independently controlled synthetic owner ledger. Pi task IDs and retries never mint fresh work IDs, spend allowances or effect IDs. A stale process cannot reopen the same built-in SQLite storage concurrently: the fixture launch owner enforces exclusive storage use, tests that admission directly, and confirms old process-tree stop before reopening it. A frozen old owner can be tested on an isolated copy for the independent effect-fence test; label that distinction, not a Pi multi-writer claim.
4. **Exercise real recovery.** Use `Harness.open`, durable submissions, tool tasks, source-pinned safe/unsafe replay and actual process kill/reopen. Implement execution-time current-owner/pause/budget rechecks on every actual tool execution, including replay that skips `beforeTool`. Route consequential synthetic tools through the separate effect ledger with stable logical effect identity and reconciliation after lost reply. Do not mark a network write safe merely because the tool wrapper is durable. Show tool and session outcomes separately from work acceptance. Preserve pending/unknown effects on cancellation, store loss and restart; do not turn an unknown into failed or zero usage.
5. **Compare and measure.** First use the existing conformance fake as the expected-contract oracle and Pi/SQLite as the real experimental subject; the fake is not a shipped native-supervisor performance comparator. Hold scripted model/tool inputs constant. Record attempts, effect counts, launches, file/conversation/process preservation, usage completeness, child cleanup and commit/reopen measurements. Exercise fixed fixtures of 100 and 1,000 tool-result entries, recording input bytes, log bytes, commit count, replay time and peak-memory coverage. These characterize the experiment, not permanent-desk capacity or provider savings.
6. **Borrow selectively.** Use upstream SIGKILL/frozen-owner tests and read-only observation patterns as test-design inputs. Vercel public `durable-harness/pi-durable` is an optional second arm only if Pi passes the mandatory corpus and time remains: same workload and locked compatible tuple, local World only, separately labeled results. Its private `pi-world` package is not a public import. Do not add a World queue and another driver as competing continuation owners. If not run, retain a source-backed Vercel compatibility disposition; its omission cannot invalidate an otherwise complete Pi result.
7. **Make wrong implementations fail.** Supply a test-owned negative-control runner/map under `loopadmin/testdata/pirunner/` (planned) that uses the existing mutation kit where its copying/build boundary works. Preserve relative Go module dependencies and pinned Node build inputs when materializing test copies; do not silently edit the shared mutation runner to evade a missing dependency. The shared runner (`loopadmin/mutate`) runs untagged `go test ./...`, so against the tagged package it selects zero tests and every mutation reads as not killed. Expect either the test-owned runner here or a `-tags` pass-through to the shared runner landed as its own reviewed change. Controls must mutate the actual adapter/bridge execution path and rebuild it. Baseline passes; removing start dedupe, execution-time reauthorization, stable effect identity, unknown-stop hold or unknown-usage propagation must fail its named behavioral assertion. Missing tools, build/import failures, timeouts, skipped or zero-selected tests do not count as killed mutations. The negative-control test must verify these distinctions.
8. **Deliver the decision.** Publish the report and machine-readable `results.json` plus `source-manifest.json`, `cases.json` and the negative-control map in the named fixture directory. Bind every verdict to the locked tuple, source/subject hashes, actual command/exit, case and effect counters. Include the deletion map below with exact inspected paths/symbols and a kept/omit/remove disposition. Wire offline test instructions (naming the `pirunner` tag) and the staged CI coverage line defined in the ground rules, with its explicit timeout; do not promote workflows or install dependencies in normal Go tests. Report which proof remains owed by /01, /03-04, /22 and /26 before managed use. No second live trial is created.

## Expected deletion and retained responsibilities

These are hypotheses to substantiate, not authorization to delete unimplemented plans or existing controls. Distinguish code already present from code we could avoid writing. List the thin adapter's added maintenance surface beside every claimed saving.

| Candidate machinery | Expected outcome if Pi qualifies | Proof and owner that remain |
|---|---|---|
| Custom conversation transcript persistence, follow-up/steer inbox, compaction and stream normalization inside a Pi runner | Omit bespoke implementations; delegate to Pi Harness and snapshots | Report exact source/API and preserved behavior; /22 retains adapter qualification, /05 retains client projection |
| Inner tool intent/result checkpointing, safe replay and nested-task ownership | Omit a parallel inner-session journal/retry tree; use Pi tasks | Real kill/reopen cases, replay-time reauthorization and stable effect dedupe; /26 still owns launch intent/receipt |
| Host-specific observer that reacquires or wakes a session just to display it | Omit that proposed path for Pi; use read-only snapshots | Attach/observe test with zero new launch/model calls; existing Cell API authorization stays |
| Session wake/continuation and writer fencing | Only a potential later omission if a World-backed arm is qualified | Local World is not managed PostgreSQL qualification; no second scheduler or silent store adoption |
| Controller admission, cell/repository ownership and incarnation; outer launch journal; custody/effect ledger; candidate acceptance | Keep all | No-go if the proposal requires weakening, duplicating or relocating these owners to obtain a favorable result |
| Existing `tools/desk/internal/cellprocess` and standing launch consumers | Keep until the existing /26-27 migration proves all consumers moved | This experiment retires neither process containment nor a production launcher |

## Mandatory recovery corpus

Every case has a valid positive control and asserts actual Node/Pi calls, process identities and synthetic effect counts. A Go fake alone cannot satisfy a Pi case.

| Group / planned test | Cases and acceptance observable | Plausible wrong delivery to reject |
|---|---|---|
| `TestPiPilotContract` (planned) | Entire exported conformance kit; both modes; unsupported requirements refuse; exact profile/model/tools; malformed/late results denied | Only run a custom happy-path schema test or make the kit exercise a fake instead of the Pi adapter |
| `TestPiPilotRestart` (planned) | Lost start ack and duplicate start/submit find one invocation; kill after submit/during stream; reopen same attempt; safe tool may repeat, unsafe tool reports interrupted/partial and never blindly reexecutes | Treat requestId as launch dedupe, or restart as a fresh attempt/allowance |
| `TestPiPilotEffects` (planned) | Fake provider applies a write then loses reply; reconcile to one logical effect; model requests same action under a new tool-call ID; unresolved result stays held; failed intent persistence admits no new effect | Duplicate external effect after a model retry or a false definite-failure classification |
| `TestPiPilotAuthority` (planned) | Change owner/pause/budget after tool intent and kill; safe replay rechecks actual execution; bypass upper hook to call the synthetic executor directly; stale owner is independently refused; lost fixture store/incarnation stays held | Depend solely on beforeTool or revive authority from a restored session |
| `TestPiPilotStopAndObserve` (planned) | Ignored abort and background child remain unconfirmed until stopped; deny concurrent built-in storage open; long silent tool; attach/reconnect/read-only observe issue zero starts/model calls | Timeout means stopped, SQLite provides multi-owner fencing, or observer creates a driver |
| `TestPiPilotAccounting` (planned) | Retry/child usage counted once; partial cost remains unknown; restart preserves pause/limits; files-only restore refuses required conversation continuity; changed profile/unknown mandatory capability refuses | Reset spend to zero or claim file restoration preserves a process |
| `TestPiPilotDecisionEvidence` (planned) | Report/machine verdict derives from exact cases and source hashes; fixed-size reopen measurements identify actual workload/coverage | A wrong source tuple or omitted case still receives go |
| `TestPiPilotNegativeControls` (planned) | Each declared mutation rebuilds and fails its named assertion; unmodified case passes; runner rejects compile/skip/timeout as false kills | Mutations fail setup instead of demonstrating the control |

## Go / no-go / unknown

- **GO — optional adapter candidate only:** all mandatory groups pass on the locked real-Pi path, the negative controls discriminate, and the report identifies at least one precise bespoke implementation that can be omitted/removed without a second authority/store/driver. Added bridge, packaging, containment and upgrade responsibilities are explicit. A future managed-persistence adoption plan must retain R2; GO is not production qualification or approval to activate.
- **NO-GO for this integration:** repeatable duplicate effects, stale authorization, lost/unknown state presented as safe, unsupported mandatory semantics silently downgraded, or a required change of custody/coordination/acceptance owner. A demonstration may record expected refusal; it cannot claim this unsafe integration is an adapter candidate. Also no-go on the simplification hypothesis if every claimed deletion is offset by equivalent replacement machinery and the only benefit is another wrapper.
- **UNKNOWN / inconclusive:** dependency tuple, runtime prerequisites, minimum corpus or attribution cannot be established within the cap. Missing evidence never passes. A properly evidenced no-go or unknown can complete this investigation, but must retain its failed/unrun cases and stop downstream adoption. A red/absent mandatory group cannot be called GO.

The decision-evidence test must reject fabricated GO classifications for every adverse/unknown fixture, while permitting truthful no-go/unknown reports. Behavioral tests may prove correct refusal of an unsupported scenario; an unimplemented mandatory test is still unrun. Do not force a green implementation narrative to finish the investigation. No model-quality, provider-cost or accepted-work throughput claim follows from faux-model timings. Runtime-change adoption and any live cohort require a separately reviewed scoped follow-on under the existing owners.

## Verify

All new commands/tests below are implementation deliverables, **not authoring-time evidence**. Run from repository root in the pre-staged network-off Linux environment. Rows 2-9 run with `-tags pirunner`; with the tag set, missing Node/dependencies or any selected test is a hard verification failure, not a skip, and any `--- SKIP` line fails the row. Retain actual output and subject/image/toolchain hashes. The investigator can publish a truthful no-go/unknown before the behavioral suite is green; such a result requires independent source/case review, not fabricated passing witnesses. GO requires rows 1-9 plus the corpus to pass. Rows 10-12 validate routing, the existing neighbor and the default-CI exclusion, not runtime qualification.


Version 2 corrects row 10's Command, under issue #7553. Delivery is the merge of #6825 (`db4031c14e`); its first parent is `0e21d4bc55`. The command requires that merge on the checked HEAD, pins both ends of the diff so it no longer depends on where `origin/main` points, and asserts the delivered summary: six routes corroborated, none disproved, and the three out-of-scope entries left to the reviewer. Row 10's class and Expect, the other rows, Task, consumer routes and all historical Evidence are unchanged. This definition repair is not acceptance or independent verification. After the amendment lands, the explicit human-approved acceptance-transition route in [Protected verifier paths](../../protected-paths.md#explicit-human-approved-acceptance-transitions) must bind this landed amendment and row 10 before a fresh independent run can earn credit.

## Pre-mortem and handoff

The failure modes in the corpus map to Verify 2-9; row 8 dereferences pinned evidence and falsifies a false GO, row 9 proves the controls detect plausible wrong code, row 11 protects the unchanged neighbor and row 12 keeps the tagged experiment and anything installed under its Node tree out of default CI. Review-only judgments: whether an omission materially reduces maintenance, whether the cap remains M-sized and whether the future managed-persistence proposal fits R2. Record their reasons in the report; no fabricated percentage target.

The checked critical-path head is graph-execution/20's existing runner API/kit, not the absent supervisor or graph store. Dependency availability activates nothing. /22 and /26 remain independent; /01 and /03-04 are later qualification consumers rather than prerequisites to this reference experiment. Do not add a hard dependency to those core briefs based on an optional library investigation. At pickup refresh source, open overlaps and exact dependency tuple; record architecture pickup and continue/adapt/hold under the existing implementation-pickup procedure. Keep completed Evidence untouched.

## Evidence

<!-- Appended by an independent verifier: exact command, exit, output/hash, subject, environment and date. No pilot result has been produced by this authoring change. -->

### Verifier pass 2026-11-18 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 283b024f33318f1d811b8e0f42df6f7f63608fa8 (merged main; delivery is the two-parent merge db4031c14ecde8bc1555b7dcb3d71c1a4b550fa5 of PR #6825, parents' merge-base 3292f9624ea7cfbc22d0748690c947d0b667abcf). Pre-work admission: `deskdispatch --check-verifier` exit 0. Re-derivation: `deskpathguard rederive` reports 12 rows, 0 author-added, all from-base; the delivery did not change this brief's Verify table, so every original row is carried below with its original Command and Expect.

Lane: host is darwin-arm64, where the `unshare --net` sandbox is unavailable, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` (with a fresh module cache), the release-pinned verify-runner image with `--network none --read-only`, host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` for the bracket below. Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image cannot execute them (no Node toolchain or pre-staged pinned npm set); running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:1efe6c181cc7f3cd68aeef2ed8ec2ef27c832d9b0ca1ecad663a759e8ba6f410
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6891 run=cf9b38f17ae6abf5c4f72e955df3b248ab19355bdbdeda4bc0f61558b5cc3821 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=cf9b38f17ae6abf5c4f72e955df3b248ab19355bdbdeda4bc0f61558b5cc3821 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 tree=sha256:1efe6c181cc7f3cd68aeef2ed8ec2ef27c832d9b0ca1ecad663a759e8ba6f410 witness=sha256:904bf70fb00e691c20cba78f6f799cc3f39c9ab73e3033c774096e060022e8ba opened=2026-11-18T14:27:41Z closed=2026-11-18T14:38:25Z before=receipt after=check-verifier

Rows 1-9 (preflight blocker, no execution witness):


Row 10 disposition: the witness reads `fail exit=2`, but the row could not look. A labelled supplemental probe in the same image (no acceptance credit) shows `git merge-base origin/main HEAD` exits 128 with `fatal: gitfile does not point to a valid repository`, because the linked-worktree gitdir is not mounted in the container; the empty `--base` is then a statusgen usage error (exit 2). Supplemental host probes (no acceptance credit, 2026-11-18, same runner): the literal command resolves base to HEAD 283b024f3331 and exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 283b024f…`; with the delivery merge-base 3292f9624ea7 it also exits 2 COULD-NOT-CHECK, because the delivery diff does not touch this brief (its consumer claims were authored earlier). No consumer claim was corroborated or disproved: could-not-check, not an observed routing failure. The row needs a reviewed check-definition repair naming a base whose diff carries the brief's claims.

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); a labelled supplemental rerun in the same image and module cache, home mounted read-only (no acceptance credit), printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.059s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go) and loopadmin/go.mod found: bridge scanner max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9. Every one is a reversible knob in a build-tagged experiment; the go.mod directive is the only one with a default-CI effect, and row 12 checks it.
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line; reversible by edit, experiment-only behind the pirunner tag, and the rows that would exercise it (2-9) could not run here.

Attempts: one, 2026-11-18T14:37:14Z to 2026-11-18T14:37:51Z, rows 10-12 run, credited (bracket closed, verdict=match).

Verification-Attestation: medici-finance/assay#6891 run=cf9b38f17ae6abf5c4f72e955df3b248ab19355bdbdeda4bc0f61558b5cc3821 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — rows 11 and 12 pass; rows 1-9 could-not-run (the admitted network-off Linux lane has no Node runtime or pre-staged pinned Pi/npm set; tuple vetting pending on medici-finance/assay#6208); row 10 could-not-check (container has no readable gitdir, and post-merge the command has no base whose diff carries this brief's claims). No acceptance obligation was observed to fail. The pilot report's own verdict is UNKNOWN, and that is not changed here.

### Verifier pass 2026-11-19 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 62a6169dc364b3d2968b0ab3144c70eac9743778 (merged main). Pre-work admission: `deskdispatch --check-verifier` exit 0 (run cfc3ca05a18c, issue medici-finance/assay#7098). Re-derivation: `deskpathguard rederive` reports 12 rows, 0 author-added, all from-base; every original row is carried below with its original Command and Expect. Since the previous pass's source 283b024f3331, the only change under loopadmin, images or this stream is the previous pass's own Evidence block; `git diff 283b024f3331 HEAD -- loopadmin` is empty.

Lane: host is darwin-arm64 with no `unshare --net` sandbox, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` with a new empty module cache, the release-pinned verify-runner v1.0.87 image with `--network none --read-only`, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` with span-lines tree-digest:1, container-image:1, attestation:1. Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image cannot execute them, and running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7098 run=cfc3ca05a18ca2b2d8b305eb6bd1c90fec90e07e8ea69c7fe1f3683203a9ce75 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=cfc3ca05a18ca2b2d8b305eb6bd1c90fec90e07e8ea69c7fe1f3683203a9ce75 source=62a6169dc364b3d2968b0ab3144c70eac9743778 tree=sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098 witness=sha256:702a3f49fe489666360c1c434785d385e0daf45b03d389cd4be6e408403d6ac7 opened=2026-11-19T00:55:55Z closed=2026-11-19T00:56:33Z before=receipt after=check-verifier

Rows 1-9 (preflight blocker, no execution witness):


Row 10 disposition: the witness reads `fail exit=2`, but the row could not look. A labelled supplemental probe in the same image (no acceptance credit, 2026-11-19, same runner) shows `git merge-base origin/main HEAD` exits 128 with `fatal: gitfile does not point to a valid repository`, because the linked-worktree gitdir is not mounted in the container; the empty `--base` is then a statusgen usage error (exit 2). A supplemental host probe (no acceptance credit, 2026-11-19, same runner) resolves the literal base to HEAD 62a6169dc364 and exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 62a6169dc364…`. No consumer claim was corroborated or disproved: could-not-check, not an observed routing failure. This repeats the previous pass's finding; the row still needs a reviewed check-definition repair naming a base whose diff carries the brief's claims.

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); a labelled supplemental rerun in the same image and module cache, home mounted read-only (no acceptance credit), printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.030s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go) and loopadmin/go.mod at this source found: bridge scanner initial buffer `64*1024` and max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; synthetic budget exhaustion bound `b <= 0` at loopadmin/experiments/pirunner/ledger.go:84; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9. All are reversible by edit in a build-tagged experiment. The go.mod directive is the only one with a default-CI effect, and row 12 checks it.
- RISK-VALUE: DERIVED — budget exhaustion = `b <= 0` @ loopadmin/experiments/pirunner/ledger.go:84 — a remaining allowance of zero admits no further spend, so the refusal must fire at zero, not below it; `< 0` would admit one execution past an exhausted budget. This is the brief's execution-time budget recheck (Task 4).
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line; reversible by edit, experiment-only behind the pirunner tag, and rows 2-9, which would exercise it, could not run here.

Attempts: one, 2026-11-19T00:56:16Z to 2026-11-19T00:56:24Z, rows 10-12 run, credited (bracket closed, verdict=match).

Verification-Attestation: medici-finance/assay#7098 run=cfc3ca05a18ca2b2d8b305eb6bd1c90fec90e07e8ea69c7fe1f3683203a9ce75 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — rows 11 and 12 pass; rows 1-9 could-not-run (the admitted network-off Linux lane has no Node runtime or pre-staged pinned Pi/npm set; tuple vetting still pending on medici-finance/assay#6208); row 10 could-not-check (the container has no readable gitdir, and after merge the command has no base whose diff carries this brief's claims). No acceptance obligation was observed to fail. Nothing in the experiment changed since the previous pass, so its blockers stand. The pilot report's own verdict is UNKNOWN, and that is not changed here.

### Verifier pass 2026-11-24 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 769e2a8b3860f66445772dc066a9cac7a1d9ef08 (merged main). Pre-work admission: `deskdispatch --check-verifier` exit 0 (run 418a26b2af89, issue medici-finance/assay#7542, tool v1.0.92). Re-derivation: `deskpathguard rederive` reports 12 rows, 0 author-added, all from-base, base 769e2a8b3860; every original row is carried below with its original Command and Expect. Since the previous pass's source 62a6169dc364, `git diff 62a6169dc364 HEAD -- loopadmin/experiments/pirunner loopadmin/testdata/pirunner docs/reports/agent-execution` is empty. The loopadmin module gained the journal package and its pgx and goose requirements in go.mod, beside the unchanged `ignore ./experiments/pirunner/node` directive; rows 11 and 12 ran against that changed module.

Lane: host is darwin-arm64 with no `unshare --net` sandbox, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` with a new empty module cache, the release-pinned verify-runner v1.0.92 image by digest with `--network none --read-only`, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` with span-lines tree-digest:1, container-image:1, attestation:1; with `--credit --source` it reports `credit=could-not-check` because the witness file sits outside any git work tree (it must stay outside the home). Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image cannot execute them, and running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:d09946237cf6b46d57be52f8b478d9d13a66ead67281643ebf57f10d95462cc8
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7542 run=418a26b2af89709bca285ff413ced5cf7248860ec8eafb7919b98b118b40f187 source=769e2a8b3860f66445772dc066a9cac7a1d9ef08 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=418a26b2af89709bca285ff413ced5cf7248860ec8eafb7919b98b118b40f187 source=769e2a8b3860f66445772dc066a9cac7a1d9ef08 tree=sha256:d09946237cf6b46d57be52f8b478d9d13a66ead67281643ebf57f10d95462cc8 witness=sha256:e88f7c61b09e11c48c58fa6ae84e1b833ab24397b7f0224051ab89cccdf7f837 opened=2026-11-24T15:21:01Z closed=2026-11-24T15:21:40Z before=receipt after=check-verifier

Rows 1-9 (preflight blocker, no execution witness):


Row 10 disposition: the witness reads `fail exit=2`, but the row could not look. A labelled supplemental probe in the same image (no acceptance credit, 2026-11-24, same runner) shows `git merge-base origin/main HEAD` exits 128 with `fatal: gitfile does not point to a valid repository`, because the linked-worktree gitdir is not mounted in the container; the empty `--base` is then a statusgen usage error (exit 2). A supplemental host probe (no acceptance credit, 2026-11-24, same runner) resolves the literal base to HEAD 769e2a8b3860 and exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 769e2a8b3860…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved`. Could-not-check, not an observed routing failure. This is the third pass with the same finding; the row still needs a reviewed check-definition repair naming the retained delivery base (the Expect cell already says "use retained delivery base after merge", but the Command does not).

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); a labelled supplemental rerun in the same image and module cache, home mounted read-only (no acceptance credit, 2026-11-24, same runner), printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.040s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed, with the journal's new module requirements present.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go), loopadmin/go.mod and the staged pirunner job in ci/staged-workflows/loopadmin.yml at this source found: owner directory mode `0o700` at loopadmin/experiments/pirunner/adapter.go:89; owner lock file mode `0o600` at adapter.go:92; invocation key truncation `h[:12]` (96 bits of SHA-256 over caller NUL id) at adapter.go:248; bridge scanner initial buffer `64*1024` and max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; synthetic budget exhaustion bound `b <= 0` at loopadmin/experiments/pirunner/ledger.go:84; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9; staged pilot test timeout `-timeout 20m` at ci/staged-workflows/loopadmin.yml:117. All are reversible by edit in a build-tagged experiment or an unpromoted staged workflow. The go.mod directive is the only one with a default-CI effect, and row 12 checks it.
- RISK-VALUE: DERIVED — budget exhaustion = `b <= 0` @ loopadmin/experiments/pirunner/ledger.go:84 — a remaining allowance of zero admits no further spend, so the refusal must fire at zero, not below it; `< 0` would admit one execution past an exhausted budget. This is the brief's execution-time budget recheck (Task 4).
- RISK-VALUE: DERIVED — invocation key = `h[:12]` @ loopadmin/experiments/pirunner/adapter.go:248 — the key names the per-invocation mapping that must never be shared by two invocations (Task 3); 96 bits puts an even-odds collision near 2^48 distinct (caller, invocation) pairs, far beyond a fixture corpus of at most a few thousand, and the NUL separator keeps distinct (caller, id) splits from concatenating to the same input.
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line (the 1,000-entry fixture's largest line is not recorded anywhere this pass could read); reversible by edit, experiment-only behind the pirunner tag, and rows 2-9, which would exercise it, could not run here.

Attempts: one, 2026-11-24T15:21:20Z to 2026-11-24T15:21:28Z, rows 10-12 run, uncredited (credit-unchecked: `--credit` printed `credit=could-not-check`; bracket closed, verdict=match).

Verification-Attestation: medici-finance/assay#7542 run=418a26b2af89709bca285ff413ced5cf7248860ec8eafb7919b98b118b40f187 source=769e2a8b3860f66445772dc066a9cac7a1d9ef08 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — rows 11 and 12 pass; rows 1-9 could-not-run (the admitted network-off Linux lane, verify-runner v1.0.92, has no Node runtime or pre-staged pinned Pi/npm set; tuple vetting still open on medici-finance/assay#6208); row 10 could-not-check (the container has no readable gitdir, and after merge the literal command has no base whose diff carries this brief's claims). No acceptance obligation was observed to fail. The experiment is unchanged since the previous two passes, so their blockers stand. The pilot report's own verdict is UNKNOWN, and that is not changed here.

### Verifier pass 2026-11-25 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 77ff0f2222a28df926c38ad30fea4a368173712e (merged main). Pre-work admission: `deskdispatch --check-verifier` exit 0 (run b2db04c27ca8, issue medici-finance/assay#7666, tool v1.0.94). Re-derivation: `deskpathguard rederive` reports 12 rows, 0 author-added, all from-base, base 77ff0f2222a2; every original row is carried below with its original Command and Expect. Since the previous pass's source 769e2a8b3860, `git diff 769e2a8b3860 HEAD -- loopadmin/experiments loopadmin/testdata/pirunner docs/reports/agent-execution ci/staged-workflows/loopadmin.yml loopadmin/go.mod images` is empty. Under loopadmin only the journal package (ledger, restore, a second migration), the shared mutation map and the module README changed; rows 11 and 12 ran against that module.

Lane: host is darwin-arm64 with no `unshare --net` sandbox, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` with a new empty module cache, the release-pinned verify-runner v1.0.94 image by digest (the house image.lock pin, now a native arm64 manifest) with `--network none --read-only`, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` with span-lines tree-digest:1, container-image:1, attestation:1; with `--credit --source` it reports `credit=could-not-check` because the witness file sits outside any git work tree (it must stay outside the home). Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image cannot execute them, and running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7666 run=b2db04c27ca86af01dd3cededc659cd919a993fc3bd9332466b8118b10965809 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b2db04c27ca86af01dd3cededc659cd919a993fc3bd9332466b8118b10965809 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:5854dd3ff0fff21bab1b03d6cfb08ba71752508817dd27203eb8c6153261b801 opened=2026-11-25T03:34:32Z closed=2026-11-25T03:35:17Z before=receipt after=check-verifier

Rows 1-9 (preflight blocker, no execution witness):


Row 10 disposition: the witness reads `fail exit=2`, but the row could not look. A labelled supplemental probe in the same image (no acceptance credit, 2026-11-25, same runner) shows `git merge-base origin/main HEAD` exits 128 with `fatal: gitfile does not point to a valid repository: /work/.git`, because the linked-worktree gitdir is not mounted in the container; the empty `--base` is then a statusgen usage error (exit 2). A supplemental host probe (no acceptance credit, 2026-11-25, same runner) resolves the literal base to HEAD 77ff0f2222a2 and exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 77ff0f2222a2…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved`. Could-not-check, not an observed routing failure. This is the fourth pass with the same finding; the row still needs a reviewed check-definition repair naming the retained delivery base (the Expect cell says "use retained delivery base after merge", but the Command does not). The container's `--history-pack` import is refused outside a fail-first run, so it cannot supply the gitdir here.

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); a labelled supplemental rerun in the same image and module cache, home mounted read-only (no acceptance credit, 2026-11-25, same runner), printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.064s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed, with the journal package's current requirements present in the module.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go), loopadmin/go.mod and the staged pirunner job in ci/staged-workflows/loopadmin.yml at this source (all unchanged since 769e2a8b3860; line numbers re-read at 77ff0f2222a2) found: owner directory mode `0o700` at loopadmin/experiments/pirunner/adapter.go:89; owner lock file mode `0o600` at adapter.go:92; invocation key truncation `h[:12]` (96 bits of SHA-256 over caller NUL id) at adapter.go:248; bridge scanner initial buffer `64*1024` and max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; synthetic budget exhaustion bound `b <= 0` at loopadmin/experiments/pirunner/ledger.go:84; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9; staged pilot test timeout `-timeout 20m` at ci/staged-workflows/loopadmin.yml:117. All are reversible by edit in a build-tagged experiment or an unpromoted staged workflow. The go.mod directive is the only one with a default-CI effect, and row 12 checks it.
- RISK-VALUE: DERIVED — budget exhaustion = `b <= 0` @ loopadmin/experiments/pirunner/ledger.go:84 — a remaining allowance of zero admits no further spend, so the refusal must fire at zero, not below it; `< 0` would admit one execution past an exhausted budget. This is the brief's execution-time budget recheck (Task 4).
- RISK-VALUE: DERIVED — invocation key = `h[:12]` @ loopadmin/experiments/pirunner/adapter.go:248 — the key names the per-invocation mapping that must never be shared by two invocations (Task 3); 96 bits puts an even-odds collision near 2^48 distinct (caller, invocation) pairs, far beyond a fixture corpus of at most a few thousand, and the NUL separator keeps distinct (caller, id) splits from concatenating to the same input.
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line (the 1,000-entry fixture's largest line is not recorded anywhere this pass could read); reversible by edit, experiment-only behind the pirunner tag, and rows 2-9, which would exercise it, could not run here.

Attempts: one, 2026-11-25T03:34:48Z to 2026-11-25T03:35:01Z, rows 10-12 run, credited (bracket closed, verdict=match). The pre-landing `--credit` read printed `credit=could-not-check`, because the scratch witness sat outside any git work tree; on the landed brief, `statusgen verifyrun --bracket-digest --credit --source 77ff0f2222a2` printed `credit=credited` for bracket L317, whose window (opened 2026-11-25T03:34:32Z, closed 2026-11-25T03:35:17Z) contains this attempt.

Verification-Attestation: medici-finance/assay#7666 run=b2db04c27ca86af01dd3cededc659cd919a993fc3bd9332466b8118b10965809 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — rows 11 and 12 pass; rows 1-9 could-not-run (the admitted network-off Linux lane, verify-runner v1.0.94, has no Node runtime or pre-staged pinned Pi/npm set; tuple vetting still open on medici-finance/assay#6208); row 10 could-not-check (the container has no readable gitdir, and after merge the literal command has no base whose diff carries this brief's claims). No acceptance obligation was observed to fail. The experiment is unchanged since the previous three passes, so their blockers stand. The pilot report's own verdict is UNKNOWN, and that is not changed here.

### Verifier pass 2026-12-04 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 76a42880d7402753e595157fde2d17fc79b3b292 (merged main). Pre-work admission: `deskdispatch --check-verifier` exit 0 (run 63a06b4fe136, issue medici-finance/assay#8404, tool v1.0.98). The Verify table at this source is the delivered 12-row table; every original row is carried below with its original Command and Expect (rows 1-9 compared byte for byte against the Verify section). Since the previous pass's source 77ff0f2222a2, `git diff 77ff0f2222a2 HEAD -- loopadmin/experiments loopadmin/testdata/pirunner docs/reports/agent-execution loopadmin/go.mod` is empty; the staged loopadmin workflow gained only two trigger paths (prepared-environment spec and schema), which moves the staged pilot timeout line from 117 to 121, and the verify-runner image scripts changed. Under loopadmin the mutate scratch/relink code, process, runner request/profile and a new workspace package changed; rows 11 and 12 ran against that module. Fail-first: the brief's risk block is all "no" and no row carries a risk-bearing, live, mutating or end-to-end tag, so a fail-first audit selects no row for a base run; none was claimed.

Lane: host is darwin-arm64 with no `unshare --net` sandbox, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` with a new empty module cache and `--git-history` (a fresh git directory built from the admitted source, mounted read-only at the home's gitdir), the release-pinned verify-runner v1.0.98 image by digest (arm64) with `--network none --read-only`, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` with span-lines tree-digest:1, container-image:1, attestation:1; with `--credit --source` it reports `credit=could-not-check` because the witness file sits outside any git work tree (it must stay outside the home). Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image cannot execute them, and running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8404 run=63a06b4fe136f12e9844a8de2f97c22ae3a673373ad871b3412ebc09c4f00654 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=63a06b4fe136f12e9844a8de2f97c22ae3a673373ad871b3412ebc09c4f00654 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:d4b3a1fe24428a66fb87336a3bce4592aca886838285d8473824943827cebffe opened=2026-12-04T22:19:37Z closed=2026-12-04T22:26:50Z before=receipt after=check-verifier

Rows 1-9 (preflight blocker, no execution witness):


Row 10 disposition: the witness reads `fail exit=2`, but the row could not look. With the history directory mounted, a labelled supplemental probe in the same image (no acceptance credit, 2026-12-04, same runner) shows `git merge-base origin/main HEAD` resolves to HEAD 76a42880d740 itself, and statusgen then exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 76a42880d740…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved`. A second supplemental probe on the host in a scratch clone outside the home (no acceptance credit, 2026-12-04, same runner), checked out at the delivery's second parent c7e8678cefb0 with base 3292f9624ea7 (the merge-base of the delivery merge db4031c14ecd's parents), also exits 2 with the same COULD-NOT-CHECK, because the delivery diff did not touch this brief. Could-not-check, not an observed routing failure. This is the fifth pass with this finding; the row still needs a reviewed check-definition repair naming a base whose diff carries this brief's claims (the Expect cell says "use retained delivery base after merge", but the Command does not, and the delivery diff itself does not carry the brief).

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); a labelled supplemental rerun in the same image and module cache, home mounted read-only (no acceptance credit, 2026-12-04, same runner), printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.042s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed, with the new workspace package present in the module.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go), loopadmin/go.mod and the staged pirunner job in ci/staged-workflows/loopadmin.yml at this source (experiment sources unchanged since 77ff0f2222a2; line numbers re-read at 76a42880d740) found: owner directory mode `0o700` at loopadmin/experiments/pirunner/adapter.go:89; owner lock file mode `0o600` at adapter.go:92; invocation key truncation `h[:12]` (96 bits of SHA-256 over caller NUL id) at adapter.go:248; bridge scanner initial buffer `64*1024` and max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; synthetic budget exhaustion bound `b <= 0` at loopadmin/experiments/pirunner/ledger.go:84; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9; staged pilot test timeout `-timeout 20m` at ci/staged-workflows/loopadmin.yml:121. All are reversible by edit in a build-tagged experiment or an unpromoted staged workflow. The go.mod directive is the only one with a default-CI effect, and row 12 checks it.
- RISK-VALUE: DERIVED — budget exhaustion = `b <= 0` @ loopadmin/experiments/pirunner/ledger.go:84 — a remaining allowance of zero admits no further spend, so the refusal must fire at zero, not below it; `< 0` would admit one execution past an exhausted budget. This is the brief's execution-time budget recheck (Task 4).
- RISK-VALUE: DERIVED — invocation key = `h[:12]` @ loopadmin/experiments/pirunner/adapter.go:248 — the key names the per-invocation mapping that must never be shared by two invocations (Task 3); 96 bits puts an even-odds collision near 2^48 distinct (caller, invocation) pairs, far beyond a fixture corpus of at most a few thousand, and the NUL separator keeps distinct (caller, id) splits from concatenating to the same input.
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line (the 1,000-entry fixture's largest line is not recorded anywhere this pass could read); reversible by edit, experiment-only behind the pirunner tag, and rows 2-9, which would exercise it, could not run here.

Attempts: one, 2026-12-04T22:26:19Z to 2026-12-04T22:26:41Z, rows 10-12 run (bracket opened 2026-12-04T22:19:37Z, closed 2026-12-04T22:26:50Z, verdict=match). The pre-landing `--credit` read printed `credit=could-not-check`, because the scratch witness sat outside any git work tree; credit is read on the landed brief.

Verification-Attestation: medici-finance/assay#8404 run=63a06b4fe136f12e9844a8de2f97c22ae3a673373ad871b3412ebc09c4f00654 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — rows 11 and 12 pass; rows 1-9 could-not-run (the admitted network-off Linux lane, verify-runner v1.0.98, has no Node runtime or pre-staged pinned Pi/npm set; tuple vetting still open on medici-finance/assay#6208); row 10 could-not-check (the literal command's base is HEAD after merge, and the delivery diff does not carry this brief either, so no base corroborates its claims). No acceptance obligation was observed to fail. The experiment is unchanged since the previous four passes, so their blockers stand. The pilot report's own verdict is UNKNOWN, and that is not changed here.
### Verifier pass 2026-12-14 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 56d93ff7ef6413fa00fea251a7375e4a7196caad (merged main). Pre-work admission: `deskdispatch --check-verifier` exit 0 (run 18fa9e289266, issue medici-finance/assay#8827, tool v1.0.101), repeated after the bracket closed, exit 0. The Verify table at this source is the delivered 12-row table; every original row is carried below with its original Command and Expect (rows 1-9 extracted from the Verify section byte for byte). Delivery: PR #6825, merge db4031c14ecde8bc1555b7dcb3d71c1a4b550fa5. Since the previous pass's source 76a42880d740, `git diff --stat 76a42880d740 HEAD -- loopadmin/experiments loopadmin/testdata/pirunner docs/reports/agent-execution loopadmin/go.mod ci/staged-workflows/loopadmin.yml images/verify-runner` is empty. Fail-first: the brief's risk block is all "no" and no row carries a risk-bearing, live, mutating or end-to-end tag, so a fail-first audit selects no row for a base run; none was claimed.

Lane: host is darwin-arm64 with no `unshare --net` sandbox, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` with a new empty module cache and `--git-history` (a fresh git directory built from the admitted source, mounted read-only at the home's gitdir), the release-pinned verify-runner v1.0.101 image by digest (arm64, sha256:600a6ae0d9f4) with `--network none --read-only` and `--user` as printed, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` with span-lines tree-digest:1, container-image:1, attestation:1; with `--credit --source` it reports `credit=could-not-check` because the witness file sits outside any git work tree (it must stay outside the home). Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image cannot execute them, and running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:60b06f0673d39369c3593655a8a78f352cd5366249188a71a7629639d5949134
Verification-Attestation: medici-finance/assay#8827 run=18fa9e289266e2b67276d41ff7a263c765f70982652d8d8ff2890afa95614abc source=56d93ff7ef6413fa00fea251a7375e4a7196caad brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=18fa9e289266e2b67276d41ff7a263c765f70982652d8d8ff2890afa95614abc source=56d93ff7ef6413fa00fea251a7375e4a7196caad tree=sha256:68e223cae03d4b0ffa41819864a9ff1d21122875e37ba7037920b180da714ef4 witness=sha256:f1d4d9d027b132f278c3c49e6bd330eaaa09e067e451e82829156ecbb3514dd0 opened=2026-12-14T00:15:05Z closed=2026-12-14T00:20:01Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Rows 1-9 (preflight blocker, no execution witness):


Row 10 disposition: the witness reads `fail exit=2`, but the row could not look. A labelled supplemental probe in the same image with the same history mount and the home read-only (no acceptance credit, 2026-12-14, same runner) shows `git merge-base origin/main HEAD` resolves to HEAD 56d93ff7ef64 itself, and statusgen then exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 56d93ff7ef64…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved`. Earlier passes showed the delivery diff of merge db4031c14ecd (second parent against its parents' merge-base) gives the same COULD-NOT-CHECK, because that diff did not touch this brief, and the delivered paths are unchanged since. Could-not-check, not an observed routing failure. This is the sixth pass with this finding; the row still needs a reviewed check-definition repair naming a base whose diff carries this brief's claims.

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); the same supplemental probe printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.028s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed. Row 12's own trap removes the probe directory but leaves the empty `node_modules` parent it created; that empty directory was removed after the bracket closed, and admission was re-checked clean.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go), loopadmin/go.mod and the staged pirunner job in ci/staged-workflows/loopadmin.yml at this source (unchanged since 76a42880d740; line numbers re-read at 56d93ff7ef64) found: owner directory mode `0o700` at loopadmin/experiments/pirunner/adapter.go:89; owner lock file mode `0o600` at adapter.go:92; invocation key truncation `h[:12]` at adapter.go:248; bridge scanner initial buffer `64*1024` and max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; synthetic budget exhaustion bound `b <= 0` at loopadmin/experiments/pirunner/ledger.go:84; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9; staged pilot test timeout `-timeout 20m` at ci/staged-workflows/loopadmin.yml:121. All are reversible by edit in a build-tagged experiment or an unpromoted staged workflow. The go.mod directive is the only one with a default-CI effect, and row 12 checks it.
- RISK-VALUE: DERIVED — budget exhaustion = `b <= 0` @ loopadmin/experiments/pirunner/ledger.go:84 — a remaining allowance of zero admits no further spend, so the refusal must fire at zero, not below it; `< 0` would admit one execution past an exhausted budget. This is the brief's execution-time budget recheck (Task 4).
- RISK-VALUE: DERIVED — invocation key = `h[:12]` @ loopadmin/experiments/pirunner/adapter.go:248 — the key names the per-invocation mapping that must never be shared by two invocations (Task 3); 96 bits puts an even-odds collision near 2^48 distinct (caller, invocation) pairs, far beyond a fixture corpus of at most a few thousand, and the NUL separator keeps distinct (caller, id) splits from concatenating to the same input.
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line (the 1,000-entry fixture's largest line is not recorded anywhere this pass could read); reversible by edit, experiment-only behind the pirunner tag, and rows 2-9, which would exercise it, could not run here.

Attempts: one, 2026-12-14T00:19:40Z to 2026-12-14T00:19:52Z, rows 10-12 run (bracket opened 2026-12-14T00:15:05Z, closed 2026-12-14T00:20:01Z, verdict=match). The pre-landing `--credit` read printed `credit=could-not-check`, because the scratch witness sat outside any git work tree; credit is read on the landed brief.

**VERIFY: BLOCKED** — rows 11 and 12 pass; rows 1-9 could-not-run (the admitted network-off Linux lane, verify-runner v1.0.101, has no Node runtime or pre-staged pinned Pi/npm set; tuple vetting still open on medici-finance/assay#6208); row 10 could-not-check (the literal command's base is HEAD after merge, and the delivery diff does not carry this brief either, so no base corroborates its claims). No acceptance obligation was observed to fail. The experiment is unchanged since the previous five passes, so their blockers stand. The pilot report's own verdict is UNKNOWN, and that is not changed here.

### Verifier pass 2026-12-18 (independent, non-implementer)

Verifier: claude-opus-5-5, tier strong, acting as assay-verifier-app[bot]. Source 8208c2662264ec12ee8b43f9df567e37b5afa45a (merged main). Pre-work admission: `deskdispatch --check-verifier` exit 0 (run 6bce8c2bf7c5, issue medici-finance/assay#9182, tool v1.0.104), repeated after the bracket closed and again after this Evidence edit, exit 0 each. The Verify table at this source is the delivered 12-row table; every original row is carried below with its original Command and Expect (rows 1-9 extracted from the Verify section byte for byte). Delivery: PR #6825, merge db4031c14ecde8bc1555b7dcb3d71c1a4b550fa5. This pass was woken by changed inputs. Since the previous pass's source 56d93ff7ef64, the experiment sources, its fixture directory, the staged pirunner job and this brief's Verify section are unchanged; the changes in scope are the verify-runner image (it now carries Debian nodejs 18.20.4, ripgrep, poppler-utils and PostgreSQL 15 binaries), new dependency lines in loopadmin/go.mod from another change (the `ignore ./experiments/pirunner/node` directive is unchanged at line 9), and a path-wording edit to the pilot report. Fail-first: the brief's risk block is all "no" and no row carries a risk-bearing, live, mutating or end-to-end tag, so a fail-first audit selects no row for a base run; none was claimed.

Lane: host is darwin-arm64 with no `unshare --net` sandbox, so the check:ci rows ran in the rule-45 closed admission bracket: host `--open-bracket` with a new empty module cache, a roster copy and `--git-history` (a fresh git directory built from the admitted source, mounted read-only at the home's gitdir), the pinned verify-runner image by digest (sha256:41fdda8a038c) with `--pull never --network none --read-only` and `--user` as printed, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` reports `verdict=match` with span-lines tree-digest:1, container-image:1, attestation:1; with `--credit --source` it reports `credit=could-not-check` because the witness file sits outside any git work tree (it must stay outside the home). Rows 10-12 ran in the bracket via `--rows 10,11,12`. Rows 1-9 were not selected because the admitted image still cannot execute them (see below), and running them there would record an environment fault as a test failure.

Container witness (rows 10-12, closed bracket):

Tree-Digest: sha256:ab8102fad497ab23840a6f23b5eeca356bdaff2e4c7ba978116f5f9e4c4066a4
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9182 run=6bce8c2bf7c563013183d71b368dede6678f6c42c7e2482a04e77bf51e2c7797 source=8208c2662264ec12ee8b43f9df567e37b5afa45a brief=docs/streams/agent-execution/brief-10-evaluate-a-pi-durable-runner-with-offline-recovery-fixtures.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6bce8c2bf7c563013183d71b368dede6678f6c42c7e2482a04e77bf51e2c7797 source=8208c2662264ec12ee8b43f9df567e37b5afa45a tree=sha256:ab8102fad497ab23840a6f23b5eeca356bdaff2e4c7ba978116f5f9e4c4066a4 witness=sha256:007c03bb0c2397601ce74c3352bec1fdffc3accbea54bfe02574fb3bf9dd5971 opened=2026-12-18T16:30:29Z closed=2026-12-18T16:40:22Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Rows 1-9 (preflight blocker, no execution witness):


Rows 1-9 disposition: the image now ships node, but the rows still cannot run as admitted. A labelled supplemental probe in the same image by digest, with the home mounted read-only and no network (no acceptance credit, 2026-12-18, same runner), shows `node --version` = v18.20.4 (the Debian nodejs package), while `command -v` exits 1 for each of npm, npx and tsc. The bridge's package.json declares `engines.node >=22.19.0`, so the image's node is also below the declared floor. The node directory still holds only six entries, .gitignore, .npmrc, package.json, package-lock.json, tsconfig.json and src (the tree at 8208c2662264 and the home listing agree): no node_modules, so no installed pinned npm set, and no dist, the tsconfig outDir where the built bridge.js would sit. The vetted Pi/npm tuple is still pending on medici-finance/assay#6208 (state open, last updated 2026-11-11, read 2026-12-18). Row 1 would stop at a missing npm, and rows 2-9 would stop at the test helper's own fatal for a missing built bridge. Both are environment causes, not implementation results. Each row still needs a lane with node 22.19 or later, npm and the vetted, pre-staged pinned dependency set; that lane gap stays tracked on medici-finance/assay#7572 (state open, read 2026-12-18).

Row 10 disposition: fail. The witness records `fail exit=2`, and under docs/brief-rules.md rule 37 that grade binds. The cause, given as context only: the row's check definition resolves its delivery base to a commit whose diff does not carry this brief, so the tool's COULD-NOT-CHECK refusal fires. In the same supplemental probe, `git merge-base origin/main HEAD` resolves to HEAD 8208c2662264 itself, and the literal command exits 2 with `--consumers: COULD-NOT-CHECK: assay:assay:agent-execution:10 is not in the diff against 8208c2662264…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved`. Statusgen's own hint names the merged-brief form, and a second labelled supplemental probe (no acceptance credit, same image, history mount and date) ran `statusgen --consumers --brief assay:assay:agent-execution:10 --delivery db4031c14ecde8bc1555b7dcb3d71c1a4b550fa5 --base 0e21d4bc55d421f2de0026389a0ba4ce15893d8c` (the delivery merge against its first parent). It exits 0 with `summary: 6 corroborated, 0 disproved, 3 unchecked`: the six follow-up routes (the experiment directory, its testdata directory, the pilot report, the loopadmin README, the go.mod ignore directive and the staged workflow) corroborate, and the three out-of-scope entries stay reviewer-owned, as the Expect allows. Earlier passes read the delivery against its second parent's merge-base and saw COULD-NOT-CHECK; the first-parent base does carry this brief's claims. The probe discharges no original row and does not change row 10's grade. The suspected check-definition fault is reported as a Verify-row amendment request: the row needs a reviewed amendment that names this retained delivery base, after which a fresh admitted run can take it. The amendment stays tracked on medici-finance/assay#7553 (state open, read 2026-12-18), and this probe is its new input.

Row 11: witnessed exit 0 in the bracket (the witness records only the output hash); the supplemental probe printed `ok  github.com/medici-finance/assay/loopadmin/runner/conformance 0.052s` with exit 0. Row 12: exit 0 with empty grep output (sha256 of empty input), so neither the experiment package nor the planted probe under the Node tree is listed. Row 12's own trap removes the probe directory but leaves the empty `node_modules` parent it created; that empty directory was removed after the bracket closed, and admission was re-checked clean.

Risk-bearing values (risk block all "no", not irreversible). Enumeration over the delivered experiment sources (adapter.go, bridge.go, ledger.go), loopadmin/go.mod and the staged pirunner job in ci/staged-workflows/loopadmin.yml at this source (experiment and staged job unchanged since 56d93ff7ef64; line numbers re-read at 8208c2662264) found: owner directory mode `0o700` at loopadmin/experiments/pirunner/adapter.go:89; owner lock file mode `0o600` at adapter.go:92; invocation key truncation `h[:12]` at adapter.go:248; bridge scanner initial buffer `64*1024` and max line `16<<20` at loopadmin/experiments/pirunner/bridge.go:92; bridge exit wait `30 * time.Second` at bridge.go:172; bridge close timeout `2*time.Second` at bridge.go:184; synthetic budget exhaustion bound `b <= 0` at loopadmin/experiments/pirunner/ledger.go:84; module exclusion `ignore ./experiments/pirunner/node` at loopadmin/go.mod:9; staged pilot test timeout `-timeout 20m` at ci/staged-workflows/loopadmin.yml:121. All are reversible by edit in a build-tagged experiment or an unpromoted staged workflow. The go.mod directive is the only one with a default-CI effect, and row 12 checks it. The new go.mod require lines belong to another change and introduce no value of this brief.
- RISK-VALUE: DERIVED — budget exhaustion = `b <= 0` @ loopadmin/experiments/pirunner/ledger.go:84 — a remaining allowance of zero admits no further spend, so the refusal must fire at zero, not below it; `< 0` would admit one execution past an exhausted budget. This is the brief's execution-time budget recheck (Task 4).
- RISK-VALUE: DERIVED — invocation key = `h[:12]` @ loopadmin/experiments/pirunner/adapter.go:248 — the key names the per-invocation mapping that must never be shared by two invocations (Task 3); 96 bits puts an even-odds collision near 2^48 distinct (caller, invocation) pairs, far beyond a fixture corpus of at most a few thousand, and the NUL separator keeps distinct (caller, id) splits from concatenating to the same input.
- RISK-VALUE: NAMED, NOT DERIVED — scanner max = 16<<20 @ loopadmin/experiments/pirunner/bridge.go:92 — no spec or brief constraint bounds a bridge JSON line (the 1,000-entry fixture's largest line is not recorded anywhere this pass could read); reversible by edit, experiment-only behind the pirunner tag, and rows 2-9, which would exercise it, could not run here.

Attempts: one, 2026-12-18T16:39:37Z to 2026-12-18T16:40:10Z, rows 10-12 run (bracket opened 2026-12-18T16:30:29Z, closed 2026-12-18T16:40:22Z, verdict=match). The pre-landing `--credit` read printed `credit=could-not-check`, because the scratch witness sat outside any git work tree; credit is read on the landed brief.

**VERIFY: FAIL** — 2 pass, 1 fail, 9 could-not-run (of 12 Verify rows). Row 10 fails: its witness records `fail exit=2`, and that grade stands. As context, the row's check definition resolves its base to HEAD after merge, so statusgen's COULD-NOT-CHECK refusal fires; a supplemental probe shows the delivery merge against its first parent corroborates all six routes, and the repair is the Verify-row amendment tracked on medici-finance/assay#7553. Rows 11 and 12 pass. Rows 1-9 could-not-run (the admitted network-off Linux lane now has node 18.20.4 but no npm or tsc, below the bridge's declared node 22.19 floor, and no pre-staged pinned Pi/npm set; tuple vetting still open on medici-finance/assay#6208). The pilot report's own verdict is UNKNOWN, and that is not changed here.

## Review

Gate: model (all risk answers no: offline synthetic investigation, no production control or credential changes). Judge executable recovery evidence, independent lower-boundary refusals, source-backed deletion claims and honest disposition. If implementation would change a production trust boundary, stop and re-author that scope with its derived human gate; this brief grants no such change.
