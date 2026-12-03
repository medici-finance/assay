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
### Independent verification — 2026-12-03 (source 5da9177fd7dc)

Verifier: claude-opus-5-5, tier strong, non-implementer, as assay-verifier-app[bot]. Subject: merged main 5da9177fd7dca25b034c1eaf95839a68a5650830. Delivery: PR #8013 (merge f9a17f7648, implementation ca21676535 and def1f22acd); the earlier symlinked-TMPDIR schemata fix 0b72e5ee85 (issue #7819) is also on this source. Admission: deskdispatch --check-verifier exit 0 before any row (attestation medici-finance/assay#8141, run 4d78db7edf88), and again before this Evidence was written. Host tools: statusgen v1.0.97, deskdispatch v1.0.97, darwin arm64, declared verifier Git environment.

Container witness (rows 1 to 5, all class check:ci, one closed admission bracket opened 02:33:27Z and closed 02:38:32Z). Image: ghcr.io/medici-finance/verify-runner:v1.0.97 pinned by digest sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e, the value in the v1.0.97 release asset verify-runner-image.txt (its sha256 matches the release checksums), run as its native linux/arm64 variant; in-image statusgen v1.0.97, go1.27.4, git 2.56.1. Flags: --network none, --read-only, --cap-drop ALL, no-new-privileges, uid 501:20, 16 GiB memory, 4096-process limit. Home, git common dir, receipt and a fresh module cache (digest below) were mounted read-only; GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null; HOME, TMPDIR and GOCACHE were container tmpfs; only the witness directory was writable. No identity was injected. statusgen verifyrun --bracket-digest reports verdict=match.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && X=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && mkdir "$X/real" && ln -s "$X/real" "$X/link" && L=$(mktemp "${TMPDIR:-/tmp}/dt58-schema.XXXXXX") && TMPDIR="$X/link/" go test ./cmd/muhar -run '^TestSchema' -count=1 -v > "$L" 2>&1 && grep -F -- '--- PASS: TestSchemataOneBuildPerWorker ' "$L" && grep -F -- '--- PASS: TestSchemaPositionsMatchClassic ' "$L"` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestDirect' -count=1 -v > "$d/direct.log" 2>&1 && grep -F -- '--- PASS: TestDirectParity ' "$d/direct.log" && grep -F -- '--- PASS: TestDirectUnsupported ' "$d/direct.log" && rm -rf "$d"` | pass exit=0 sandbox=container-netns | sha256:75d4f7388515 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && L=$(mktemp "${TMPDIR:-/tmp}/dt58-bench.XXXXXX") && go test ./cmd/muhar -run '^$' -bench '^BenchmarkMutationBuildModes$' -benchtime 1x -timeout 30m > "$L" 2>&1 && grep -F 'BenchmarkMutationBuildModes/classic' "$L" && grep -F 'BenchmarkMutationBuildModes/direct' "$L" && grep -F 'BenchmarkMutationBuildModes/schemata' "$L" && test "$(grep -c -F 'mode-eligibility: ' "$L")" -eq 3` | pass exit=0 sandbox=container-netns | sha256:0f0d932e0bc1 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && d=$(mktemp -d "${TMPDIR:-/tmp}/dt58.XXXXXX") && go test ./cmd/muhar -run '^TestSpecAnchorsLand$' -count=1 -v > "$d/anchors.log" 2>&1 && grep -F -- '--- PASS: TestSpecAnchorsLand ' "$d/anchors.log" && rm -rf "$d"` | pass exit=0 sandbox=container-netns | sha256:b4ec3e66cc38 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && test "$(grep -c -e 'build-mode default: classic, decided on' -e 'build-mode default: direct, decided on' cmd/muhar/README.md)" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:4ce25f32dc83f1be22d3fbfdd42246d83e4d10cb29afb61dc0d90b9617f63b77
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8141 run=4d78db7edf88468dc28d2e3585aac0382f54856ae72a750284d5b75241a89dc0 source=5da9177fd7dca25b034c1eaf95839a68a5650830 brief=docs/streams/desk-tools/brief-58-benchmark-compile-once-mutation-execution.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4d78db7edf88468dc28d2e3585aac0382f54856ae72a750284d5b75241a89dc0 source=5da9177fd7dca25b034c1eaf95839a68a5650830 tree=sha256:4ce25f32dc83f1be22d3fbfdd42246d83e4d10cb29afb61dc0d90b9617f63b77 witness=sha256:e23f1c9f0c7b799d7e07ef34b261fba85cb66a597513b0af450490fb4e0e9bfc opened=2026-12-03T02:33:27Z closed=2026-12-03T02:38:32Z before=receipt after=check-verifier

Per-row accounting (observations only; the witness table above is the execution record):

- Row 1, fail: exit 1 with empty grep output. The row's go test exits 1 under the symlinked temp root, so neither grep runs.
- Row 2, pass: exit 0; the log carries "--- PASS: TestDirectParity" and "--- PASS: TestDirectUnsupported".
- Row 3, pass: exit 0; the classic, direct and schemata sub-benchmarks and three mode-eligibility lines are present.
- Row 4, pass: exit 0; the log carries "--- PASS: TestSpecAnchorsLand".
- Row 5, pass: exit 0; the muhar README has exactly one line, "build-mode default: classic, decided on 2026-12-01 against the recorded measurements".

Supplemental diagnosis, no acceptance credit (same image, flags and mounts, outside the bracket, 02:38:42Z to 02:41:22Z): the row 1 go test, rerun with its log kept, fails only TestSchemaPositionsMatchClassic. TestSchemataOneBuildPerWorker and TestSchemataUnderSymlinkedTempDir pass. The failure line is: schemata_test.go:61: schema mutant reports "<tmp>/real/TestSchemaPositionsMatchClassic.../001/fx.go:8 example.com/fx.Where", classic mutant reports "<tmp>/real/TestSchemaPositionsMatchClassic.../001/fx.go:10 example.com/fx.Where". A control in the same container gives a pass with TMPDIR=/tmp (exit 0) and a fail with TMPDIR forced through a symlink (exit 1, same line 8 against line 10). The symlinked temp root therefore still breaks the classic-versus-schema source-position contract that Task 1 requires and row 1 asserts on any runner class. This matches open issue medici-finance/assay#8092, filed by the previous verify run (attestation #8078). PR #8013 did not change schemata.go or schemata_test.go.

Credit: statusgen verifyrun --bracket-digest --credit --source 5da9177fd7dca25b034c1eaf95839a68a5650830 printed credit=could-not-check on the out-of-home witness file (not inside a git work tree). On this Evidence copy before landing it printed credit=not-credited (provenance: uncommitted lines have no author). Both runs report verdict=match.

Risk-bearing values. Frontmatter risk is all no, including irreversible. Enumeration covered the delivered diff f9a17f7648^1 to f9a17f7648 in tools/desk/cmd/muhar (direct.go, main.go, the build-mode tests and the README) and tools/desk/internal/forgeban/allowlist.go. Literals introduced: buildMode = "classic" (direct.go:56), timeout = "10m0s" (direct.go:114), count other than "1" refused (direct.go:138), "-test.count=1" (direct.go:141), the forgeban allowance key cmd/muhar/direct.go::directMode.runTest::<unresolved> (allowlist.go:362), and the test fixtures' timing values in buildmode_test.go (a time.Minute build limit and a 20 * time.Millisecond compile limit, both test-only and reversible, ranked last).

- RISK-VALUE: DERIVED — buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56 — Task 5 allows direct only with exact parity and at least 20% lower whole-sweep wall time. The README table gives classic 22.7/25.7/20.2 s and direct 20.5/19.7/19.9 s, means 22.87 and 20.03 s, a 12.4% reduction, with only one of three runs above 20%. The bar is not met, so classic is the required default. The value is a link-time variable and can be reversed.
- RISK-VALUE: DERIVED — timeout = "10m0s" @ tools/desk/cmd/muhar/direct.go:114 — this is go test's documented default -timeout of 10m. A suite without -timeout gets the same per-binary limit through -test.timeout in direct as under go test in classic, so the timeout outcomes match.
- RISK-VALUE: DERIVED — count must be "1" @ tools/desk/cmd/muhar/direct.go:138 and "-test.count=1" @ tools/desk/cmd/muhar/direct.go:141 — the brief requires verdict runs to keep test-result caching off and never reuse an earlier mutant's result. A binary executed directly has no go test result cache, and -test.count=1 runs each test exactly once, which matches the classic -count=1. Any other count is refused to the classic path.
- RISK-VALUE: DERIVED — allowance key "cmd/muhar/direct.go::directMode.runTest::<unresolved>" @ tools/desk/internal/forgeban/allowlist.go:362 — runTest executes filepath.Join(out, t.bin), where out is a fresh os.MkdirTemp("", "muhar-direct-*") written by go test -c -o (direct.go:285-290 and 314), and t.bin is path.Base of the package import path plus ".test". argv[0] is always a binary built moments earlier in muhar's own temp dir, never a forge CLI, so the allowance is scoped to exactly that call site.

**VERIFY: FAIL** — row 1: TestSchemaPositionsMatchClassic fails under the symlinked temp root (schema line 8, classic line 10) in the network-off linux container; rows 2 to 5 pass (4 of 5). The failure is tracked on medici-finance/assay#8092. The status stays implemented.

## Failure map
- Schemata is benchmarked while fundamentally broken on the host: row 1 fails before adoption.
- Direct execution changes a verdict or drops TestMain/source-reading semantics: row 2 fails.
- A benchmark reports only the favourable mode or omits eligibility: row 3 fails on the missing sub-benchmark or eligibility line.
- A marginal result becomes an always-on default: the 20% and parity criteria in Task block it.
- The prune gate changes without workload-specific parity: this brief's file boundary and review reject it.

## Review
Gate: model. Review the parity matrix and benchmark conditions, including negative results; compile-time savings alone do not justify adoption.
