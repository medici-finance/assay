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
### Independent verification — 2026-12-04 (source 76a42880d740)

Verifier: claude-opus-5-5, tier strong, non-implementer. Subject: merged main 76a42880d7402753e595157fde2d17fc79b3b292. Delivery: PR #8013, merge f9a17f764880 (first parent e30a709cb654), an ancestor of the source. The symlinked-TMPDIR schemata fix this brief's Task 1 names reached main through #7819 (0b72e5ee85) and #8092 (a13bc4c7cc); a13bc4c7cc lands after the #8013 merge and before the source. Admitted by deskdispatch --check-verifier (rc 0, tool v1.0.98, darwin-arm64) before any row, at the bracket open and close, and again after this Evidence edit; the home stayed clean until this edit.

Container witness (rows 1 to 5, all class check:ci, closed admission bracket, in verify-runner v1.0.98 sha256:0355cf391177 as its native linux/arm64 image; module cache from a fresh empty directory, mounted read-only; home, git common dir and receipt mounted read-only; --network none, --read-only, --cap-drop ALL, --tmpfs /tmp:exec, --user 501:20, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, GOCACHE=/tmp/gocache, per-row timeout 45m; bracket-digest verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1; container 22:19:27Z to 22:22:18Z; bytes as emitted):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && X=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && mkdir "$X/real" && ln -s "$X/real" "$X/link" && L=$(mktemp "${TMPDIR:-/tmp}/dt58-schema.XXXXXX") && TMPDIR="$X/link/" go test ./cmd/muhar -run '^TestSchema' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSchemataOneBuildPerWorker ' "$L" && grep -F -- '--- PASS: TestSchemaPositionsMatchClassic ' "$L"` | pass exit=0 sandbox=container-netns | sha256:cfe44e7f8d9b | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestDirect' -count=1 -v > "$d/direct.log" 2>&1 && grep -F -- '--- PASS: TestDirectParity ' "$d/direct.log" && grep -F -- '--- PASS: TestDirectUnsupported ' "$d/direct.log" && rm -rf "$d"` | pass exit=0 sandbox=container-netns | sha256:cf2d1f9d69b8 | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt58-bench.XXXXXX") && go test ./cmd/muhar -run '^$' -bench '^BenchmarkMutationBuildModes$' -benchtime 1x -timeout 30m > "$L" 2>&1 && grep -F 'BenchmarkMutationBuildModes/classic' "$L" && grep -F 'BenchmarkMutationBuildModes/direct' "$L" && grep -F 'BenchmarkMutationBuildModes/schemata' "$L" && test "$(grep -c -F 'mode-eligibility: ' "$L")" -eq 3` | pass exit=0 sandbox=container-netns | sha256:29b04939b78a | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestSpecAnchorsLand$' -count=1 -v > "$d/anchors.log" 2>&1 && grep -F -- '--- PASS: TestSpecAnchorsLand ' "$d/anchors.log" && rm -rf "$d"` | pass exit=0 sandbox=container-netns | sha256:239a8326c4cd | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && test "$(grep -c -e 'build-mode default: classic, decided on' -e 'build-mode default: direct, decided on' cmd/muhar/README.md)" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-04 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8401 run=5077042e7c3bab948681d0e7af8dc5351eb1037a8e0b4e74e7cf98ef46958993 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/desk-tools/brief-58-benchmark-compile-once-mutation-execution.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=5077042e7c3bab948681d0e7af8dc5351eb1037a8e0b4e74e7cf98ef46958993 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:3d8e2e53c67371137e6c5c88f9ecec010f47064d813fee64b311725ddcd4208c opened=2026-12-04T22:19:08Z closed=2026-12-04T22:22:34Z before=receipt after=check-verifier

Per-row accounting (observations only; the witness table above is the execution record):

- Row 1, pass: go test -run ^TestSchema with TMPDIR forced through a symlink exits 0 and the log carries "--- PASS: TestSchemataOneBuildPerWorker" and "--- PASS: TestSchemaPositionsMatchClassic".
- Row 2, pass: go test -run ^TestDirect exits 0 and the log carries "--- PASS: TestDirectParity" and "--- PASS: TestDirectUnsupported".
- Row 3, pass: the benchmark exits 0 with the classic, direct and schemata sub-benchmarks and exactly three mode-eligibility lines.
- Row 4, pass: go test -run ^TestSpecAnchorsLand$ exits 0 with "--- PASS: TestSpecAnchorsLand".
- Row 5, pass: the muhar README carries exactly one build-mode default line ("build-mode default: classic, decided on 2026-12-01 against the recorded measurements").

Supplemental observations, no acceptance credit. (a) The same go test commands for rows 1 to 3, re-issued in the same image and flags outside the bracket (22:22:53Z to 22:25:19Z, go1.27.4 linux/arm64, 6 CPUs), printed: "--- PASS: TestSchemataOneBuildPerWorker (7.66s)", "--- PASS: TestSchemaPositionsMatchClassic (0.58s)", "--- PASS: TestDirectParity (23.53s)", "--- PASS: TestDirectUnsupported (11.52s)", "mode-eligibility: classic=eligible", "mode-eligibility: direct=eligible", "mode-eligibility: schemata=eligible", classic 12.09 s / 40.90 cpu-s / 279.6 MB, direct 11.08 s / 42.49 cpu-s / 266.0 MB, schemata 12.97 s / 44.00 cpu-s / 279.6 MB, and "Totals: 5 caught, 2 NOT CAUGHT, 1 could-not-mutate. timeouts=0" for all three modes. Direct was 8.3% faster than classic in wall time, below the 20% bar, which agrees with the recorded classic default. (b) At the delivery base e30a709cb654, git grep finds no TestDirectParity, TestDirectUnsupported, BenchmarkMutationBuildModes or "build-mode default:" anywhere under the muhar package, so rows 2, 3 and 5 cannot pass at that base. Fail-first: no row is risk-bearing (frontmatter risk all no; row tags are +mutation, +flow, +dereference and +neighbour, none of risk-bearing, live, mutating or end-to-end), so statusgen fail-first selects no row and its lint requires no base witness. Row 1 guards the separately delivered fix (#7819, #8092), so the #8013 base does not show it red.

Attempts: one admitted run, rows 1 to 5, 22:19:27Z to 22:22:18Z; no attempt was discarded. Credit is read after landing with statusgen verifyrun --bracket-digest --credit; before landing it cannot be credited.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff e30a709cb654 to f9a17f764880 (muhar direct.go, main.go, buildmode tests, README; forgeban allowlist entry) plus the Task 5 criterion. Literals introduced: buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56; timeout := "10m0s" @ direct.go:114; the count != "1" refusal @ direct.go:138; "-test.paniconexit0", "-test.timeout="+timeout and "-test.count=1" @ direct.go:141; the four-field go list template @ direct.go:148 and len(parts) != 4 @ direct.go:159; the TestMain, file-reading and subprocess screens @ direct.go:82-89; the 20% wall-time bar in the muhar README. Nothing is irreversible: direct is internal, reachable only through -ldflags, and off by default; a wrong value can mislead a later adoption decision. Ranked first is the shipped default and the bar it rests on.

- RISK-VALUE: DERIVED — buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56 — Task 5 keeps direct off unless classic-versus-direct parity is exact and the whole sweep is at least 20% faster in wall time. The README's three runs give means of 22.9 s classic and 20.0 s direct ((22.7+25.7+20.2)/3 = 22.87 against (20.5+19.7+19.9)/3 = 20.03, 12.4% lower), and this run's capture shows 8.3% lower. Both are below 20%, so classic is the right default.
- RISK-VALUE: DERIVED — timeout := "10m0s" @ tools/desk/cmd/muhar/direct.go:114 — go test's default -timeout is 10m and go test passes it to the test binary as -test.timeout, so a suite without -timeout gets the same per-binary limit under direct as under classic.
- RISK-VALUE: DERIVED — "-test.count=1" and the count != "1" refusal @ tools/desk/cmd/muhar/direct.go:138-141 — the brief requires that no mutant reuse an earlier test result. A directly run test binary never reads the go test result cache, and -count=1 runs each test once, as classic does; any other -count would change the number of runs, so it is refused.
- RISK-VALUE: DERIVED — "-test.paniconexit0" @ tools/desk/cmd/muhar/direct.go:141 — go test (since Go 1.16) passes this flag to every test binary so that a test calling os.Exit(0) fails; direct passes it too, so the two paths agree on that verdict.
- RISK-VALUE: DERIVED — len(parts) != 4 @ tools/desk/cmd/muhar/direct.go:159 — the go list -f template at direct.go:148 prints four tab-separated fields (ImportPath, Dir, TestGoFiles, XTestGoFiles); any other count means an unexpected line, which is refused and leaves classic in place.

**VERIFY: PASS** — 5/5 rows pass at 76a42880d740 in the closed container-netns bracket (verdict=match). gate: model, risk all no, not irreversible.

## Failure map
- Schemata is benchmarked while fundamentally broken on the host: row 1 fails before adoption.
- Direct execution changes a verdict or drops TestMain/source-reading semantics: row 2 fails.
- A benchmark reports only the favourable mode or omits eligibility: row 3 fails on the missing sub-benchmark or eligibility line.
- A marginal result becomes an always-on default: the 20% and parity criteria in Task block it.
- The prune gate changes without workload-specific parity: this brief's file boundary and review reject it.

## Review
Gate: model. Review the parity matrix and benchmark conditions, including negative results; compile-time savings alone do not justify adoption.
