---
brief: assay:assay:desk-tools:58
title: Benchmark compile-once mutation execution
why: "Selection removes test work, but some mutation suites remain compile-bound. A controlled comparison of direct test-binary execution and the existing schemata implementation will show which builds are safe to reuse before any workflow pays for or adopts a new execution path."
wave: 1
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
delivery:
  - {in: "assay#4494", covers: partial, note: "authoring only: Verify-row rewrite and changelog, none of the deliverable"}
schema: brief-v2
version: 1
authored: 2026-10-24 by maintainer-directed mutation review
sources:
  - medici-finance/assay#4359
  - tools/desk/cmd/muhar/schemata.go
  - https://stryker-mutator.io/blog/announcing-stryker-4-mutation-switching/
  - freshness-checked 2026-10-24 @ 61eb62a4a (origin/main)
exec-tier: strong
exec-tier-why: "Build overlays, test-binary reuse and schemata can change observable mutation semantics; adoption needs parity and resource measurements across modes."
domain: complex
---

# Brief 58 — Benchmark compile-once mutation execution

## Context
sequencing: desk-tools/56 (brief merged in medici-finance/assay#4364) lists the same `main.go`, `harness.go`, `runner.go` and `README.md`; if its implementation is still in flight, it lands first and this one merges main before editing the shared files — a soft ordering, not a dependency.
files: tools/desk/cmd/muhar/main.go, tools/desk/cmd/muhar/harness.go, tools/desk/cmd/muhar/runner.go, tools/desk/cmd/muhar/schemata.go, tools/desk/cmd/muhar/buildmode_test.go, tools/desk/cmd/muhar/classification_test.go, tools/desk/cmd/muhar/schemata_e2e_test.go, tools/desk/cmd/muhar/schemata_test.go, tools/desk/cmd/muhar/README.md, changelog/muhar-build-modes.md
facts:
- Schemata already compiles eligible mutants once behind runtime selection and reruns green schemata results classically; this brief must not build a second schemata implementation.
- Selection-narrowed mutants deliberately run classically, so schemata is not a substitute for test selection.
- On 2026-10-24 the untouched base's schemata tests failed wherever the temp root resolves through a symlink — the default macOS per-user temp dir under `/var` does — with overlay module admission and source-position mismatches: paths track the symlink target, not the caller's spelling. The same tests pass with a fully resolved TMPDIR, so the trigger is path resolution, not the OS. Verify row 1 builds and forces the symlinked condition itself, so it fails on unfixed code on every runner class.
- Go test-result caching remains disabled for verdict runs. Reusing a byte-identical test binary must never reuse a previous mutant's test result.

layering: Keep execution modes behind the existing Harness command boundary. Direct-binary support reuses the current plain-Go command parser and fallback; no compiler fork, persistent test process, or second mutation engine.
design-fit:
  owner: muhar build and test execution
  contract: none — this optimises existing execution internals and documents measured behaviour
  retires: [duplicate go-command setup where direct execution is proven equivalent, host-specific schemata failures]
  weight: "No new user-facing flag: unsupported commands retain the classic path; schemata keeps its existing opt-in."
  why-add: "Internal direct execution is justified only where parity and a measured gain hold; an always-on new mode without fallback was rejected."

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Do not enable schemata or direct execution for the prune gate in this brief. A later adoption decision needs the selected workload's own parity evidence.

## Task
1. Diagnose and fix the existing host-side schemata failures, including overlay path identity and classic-versus-schema source positions. Preserve the existing fallback and line-mapping contract; do not weaken assertions to make the benchmark runnable.
2. Add an internal direct execution path for supported plain `go test` commands: compile the package test binary once per mutant with `go test -c`, then execute selected test groups directly with fresh processes and `-test.count=1`. Unsupported commands, TestMain semantics, subprocess overlays, and source-reading tests retain the classic path.
3. Add `TestDirectParity` and `TestDirectUnsupported`. Cover caught, survived, timeout, compile-broken, selected-test, TestMain, and source-reading cases. Never turn a build or infrastructure error into CAUGHT.
4. Add `BenchmarkMutationBuildModes` over one committed, representative compile-heavy fixture. Measure classic, direct, and schemata wall time, CPU time and peak memory where the host exposes it, emitting the three modes as sub-benchmarks named `BenchmarkMutationBuildModes/classic`, `/direct` and `/schemata`, plus one `mode-eligibility: <mode>=<eligible-or-reason>` line per mode in the benchmark output, so Verify row 3's exit status asserts every mode was measured with its eligibility. Record the toolchain, host class, workload and mode eligibility in `tools/desk/cmd/muhar/README.md`.
5. Keep direct execution off unless classic-versus-direct per-mutant parity is exact and the benchmark shows at least 20% lower whole-sweep wall time without more timeout or infrastructure outcomes. If the criterion is not met, retain the classic default and record the negative result rather than claiming a speedup. Either way, pin the outcome in exactly one `tools/desk/cmd/muhar/README.md` line — `build-mode default: classic, decided on <date> against the recorded measurements` (or `direct`, with its parity and gain evidence) — which Verify row 5 asserts.
6. Document remaining limitations and the separate adoption evidence required for real manifests. Do not change `prune-mutations.json`, `-select`, timeout policy, or the classic CI lane.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd tools/desk && X=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && mkdir "$X/real" && ln -s "$X/real" "$X/link" && L=$(mktemp "${TMPDIR:-/tmp}/dt58-schema.XXXXXX") && TMPDIR="$X/link/" go test ./cmd/muhar -run '^TestSchema' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSchemataOneBuildPerWorker ' "$L" && grep -F -- '--- PASS: TestSchemaPositionsMatchClassic ' "$L"` | exit 0 with the temp root forced through a symlink (the failure trigger, on any runner class); named PASS lines; one-build and source-position contracts hold under an unresolved path | check:ci +mutation |
| 2 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestDirect' -count=1 -v > "$d/direct.log" 2>&1 && grep -F -- '--- PASS: TestDirectParity ' "$d/direct.log" && grep -F -- '--- PASS: TestDirectUnsupported ' "$d/direct.log" && rm -rf "$d"` | exit 0; both named PASS lines; supported parity and loud classic fallback are exercised | check:ci +mutation +flow |
| 3 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt58-bench.XXXXXX") && go test ./cmd/muhar -run '^$' -bench '^BenchmarkMutationBuildModes$' -benchtime 1x -timeout 30m > "$L" 2>&1 && grep -F 'BenchmarkMutationBuildModes/classic' "$L" && grep -F 'BenchmarkMutationBuildModes/direct' "$L" && grep -F 'BenchmarkMutationBuildModes/schemata' "$L" && test "$(grep -c -F 'mode-eligibility: ' "$L")" -eq 3` | exit 0; all three mode sub-benchmarks and three mode-eligibility lines present, so only a benchmark that measures every mode and states its eligibility passes | check:ci +dereference |
| 4 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestSpecAnchorsLand$' -count=1 -v > "$d/anchors.log" 2>&1 && grep -F -- '--- PASS: TestSpecAnchorsLand ' "$d/anchors.log" && rm -rf "$d"` | exit 0; existing manifests and their execution defaults remain valid | check:ci +neighbour |
| 5 | `cd tools/desk && test "$(grep -c -e 'build-mode default: classic, decided on' -e 'build-mode default: direct, decided on' cmd/muhar/README.md)" -eq 1` | exit 0; exactly the shipped default is recorded against the measured decision, not left implicit | check:ci |

## Evidence
<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no future implementation test executed. -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && X=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && mkdir "$X/real" && ln -s "$X/real" "$X/link" && L=$(mktemp "${TMPDIR:-/tmp}/dt58-schema.XXXXXX") && TMPDIR="$X/link/" go test ./cmd/muhar -run '^TestSchema' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSchemataOneBuildPerWorker ' "$L" && grep -F -- '--- PASS: TestSchemaPositionsMatchClassic ' "$L"` | pass exit=0 sandbox=container-netns | sha256:d1193bea880d | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestDirect' -count=1 -v > "$d/direct.log" 2>&1 && grep -F -- '--- PASS: TestDirectParity ' "$d/direct.log" && grep -F -- '--- PASS: TestDirectUnsupported ' "$d/direct.log" && rm -rf "$d"` | pass exit=0 sandbox=container-netns | sha256:cf3d45e55e37 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt58-bench.XXXXXX") && go test ./cmd/muhar -run '^$' -bench '^BenchmarkMutationBuildModes$' -benchtime 1x -timeout 30m > "$L" 2>&1 && grep -F 'BenchmarkMutationBuildModes/classic' "$L" && grep -F 'BenchmarkMutationBuildModes/direct' "$L" && grep -F 'BenchmarkMutationBuildModes/schemata' "$L" && test "$(grep -c -F 'mode-eligibility: ' "$L")" -eq 3` | pass exit=0 sandbox=container-netns | sha256:49298d2eae1f | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestSpecAnchorsLand$' -count=1 -v > "$d/anchors.log" 2>&1 && grep -F -- '--- PASS: TestSpecAnchorsLand ' "$d/anchors.log" && rm -rf "$d"` | pass exit=0 sandbox=container-netns | sha256:94e3efa55dc0 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && test "$(grep -c -e 'build-mode default: classic, decided on' -e 'build-mode default: direct, decided on' cmd/muhar/README.md)" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:314960a6e7c2a78f836a91bef9fe64ffef16b80593a3d12c0962af06b19a812c
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8217 run=e0f3d740c81a0bc2eea514231ec2ddd32241829d6c1f8b6ea5f509b96a93cb24 source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/desk-tools/brief-58-benchmark-compile-once-mutation-execution.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e0f3d740c81a0bc2eea514231ec2ddd32241829d6c1f8b6ea5f509b96a93cb24 source=3cc6967ba3daa2abefce10f94aa99440555a42cb tree=sha256:314960a6e7c2a78f836a91bef9fe64ffef16b80593a3d12c0962af06b19a812c witness=sha256:366e5aa63983fdc8b6265475540a4f33c1f81ee7a0bd2d5b83f82787ca94bb89 opened=2026-12-03T07:55:15Z closed=2026-12-03T07:58:19Z before=receipt after=check-verifier

Verification at merged main 3cc6967ba3da under desk tools v1.0.97 (claude-opus-5-5, strong tier). The home was detached at 3cc6967ba3da and admitted by deskdispatch --check-verifier (attestation medici-finance/assay#8217). The witness table above comes from one closed admission bracket: opened on the host at 2026-12-03 07:55:15Z with a fresh module cache and a roster copy, all 5 Verify rows executed in a network-none container on the pinned verify-runner image (native arm64, 2026-12-03T07:55:27Z to 07:58:04Z), and closed on the host at 07:58:19Z; the bracket digest reports verdict=match. The deliverable came in through medici-finance/assay#8013 (merge f9a17f764880).

Row 1 forces the temp root through a symlink itself and both named schemata PASS lines were found. Row 3 found all three mode sub-benchmarks and exactly three mode-eligibility lines. Row 5 found exactly one build-mode default line; it records classic, which matches the Task 5 rule: the recorded measurements show a 12.4% mean wall-time gain for direct across three runs, below the 20% bar.

Risk-bearing values: the trigger does not fire. The risk block is present and all "no" (not irreversible), and the delivered paths are muhar test-execution internals, not a risk-classed path. For completeness, the non-test diff of the delivering merge was enumerated: the literals it introduces are the direct-mode test-run count, -test.count=1 @ tools/desk/cmd/muhar/direct.go:141, and its refusal of any other count, count != "1" @ tools/desk/cmd/muhar/direct.go:138. Both follow the brief's fact that test-result caching stays disabled for verdict runs and that a reused binary never reuses a previous mutant's result; they are reversible operational knobs and rank last. The adoption threshold (20% wall-time gain) lives in the brief and the README decision text, not in code.

Attempts: one run of the Verify table (2026-12-03T07:55:27Z to 2026-12-03T07:58:04Z, 5 rows), credited.

**VERIFY: PASS** — 5 of 5 Verify rows pass at 3cc6967ba3da in one closed container bracket (verdict=match).

## Failure map
- Schemata is benchmarked while fundamentally broken on the host: row 1 fails before adoption.
- Direct execution changes a verdict or drops TestMain/source-reading semantics: row 2 fails.
- A benchmark reports only the favourable mode or omits eligibility: row 3 fails on the missing sub-benchmark or eligibility line.
- A marginal result becomes an always-on default: the 20% and parity criteria in Task block it.
- The prune gate changes without workload-specific parity: this brief's file boundary and review reject it.

## Review
Gate: model. Review the parity matrix and benchmark conditions, including negative results; compile-time savings alone do not justify adoption.
