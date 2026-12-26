---
brief: assay:assay:test-fixture-isolation:04
id: 7eec7169-7e1b-492e-a10c-6584ece39c71
version: 3
title: Hostile environment CI coverage
why: "Caller Git configuration, installed desk binaries and credential state can redirect test fixtures, delaying unrelated qualification and risking writes outside temporary HOME. Explicit fixture ownership makes failures describe the code under test."
wave: 3
depends: ["test-fixture-isolation/02", "test-fixture-isolation/03", "test-fixture-isolation/05", "test-fixture-isolation/06", "test-fixture-isolation/07", "test-fixture-isolation/08", "test-fixture-isolation/09", "test-fixture-isolation/10", "test-fixture-isolation/11"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
outcome: none
authored: "2026-11-17 by worker-desk, design deliverable for issue #6300"
exec-tier: strong
exec-tier-why: "Cross-module fixture semantics and negative controls must agree without weakening production authority."
domain: complicated
sources:
  - "docs/streams/test-fixture-isolation/README.md — adopted class outcomes and shared interface contract"
  - "https://github.com/medici-finance/assay/issues/6300 — test environment class and design-owed deliverable"
  - "https://github.com/medici-finance/assay/issues/2715 — admitted Git fixture failures"
  - "freshness-checked 2026-11-17 @ dabede22b0be3abd3320a0a7016132a917192e86 (origin/main)"
consumers:
  - ".github/workflows/ci.yml: follow-up test-fixture-isolation/04"
  - "tools/desk/internal/deskkit/citrigger_test.go: follow-up test-fixture-isolation/04"
  - "docs/test-policy.md: follow-up test-fixture-isolation/04"
files:
    - .github/workflows/ci.yml
    - tools/test-fixture-environment.sh
    - tools/test-fixture-environment_test.sh
    - tools/desk/internal/deskkit/citrigger_test.go
    - docs/streams/desktools-v2/cli-migration.json
    - tools/desk/internal/deskkit/fixture_environment_ci_test.go
    - docs/test-policy.md
    - changelog/fixture-hostile-ci.md
checks:
  - id: "1"
    class: ci
    tags: [mutation]
    run: bash tools/test-fixture-environment_test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: deliberately nonisolated Git/PATH/credential/global-config controls are detected, cleanup preserves victims
  - id: "2"
    class: ci
    run: bash tools/test-fixture-environment.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: full statusgen and desk suites executed in hostile parent, no selected-package substitute
  - id: "3"
    class: ci
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test -count=1 -run '^TestFixtureEnvironmentCIAggregate$' ./internal/deskkit
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: healthy lane required; missing/failed/skipped/cancelled lane cannot yield aggregate success
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'o=$(mktemp) && (cd tools/desk && GOWORK=off go test -v -count=1 -run ''^(TestCrossModuleTestsAreTriggeredByWhatTheyRead|TestCrossModuleReaderRegistryIsNotSilentlyStale|TestGitcoreConsumerCI|TestCI.*)$'' ./internal/deskkit) > "$o" 2>&1 && grep -F -- ''--- PASS: TestGitcoreConsumerCI'' "$o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestGitcoreConsumerCI passes with every cross-module reader this lane adds in its enforced set, so deleting one of those registry rows or a ci.yml trigger path it needs turns the row red; the two general registry tests may skip only on their registered known-absent legacy workflow fixture
---

# Brief 04 — Hostile environment CI coverage

## Context

files: .github/workflows/ci.yml, tools/test-fixture-environment.sh (new), tools/test-fixture-environment_test.sh (new), tools/desk/internal/deskkit/citrigger_test.go, docs/streams/desktools-v2/cli-migration.json, tools/desk/internal/deskkit/fixture_environment_ci_test.go (new), docs/test-policy.md, changelog/fixture-hostile-ci.md

facts:
- ci.yml runs Go build/test without Docker on medici-builder-public; the fixture lane requires no service or container daemon.
- Existing required build-test aggregates its shard dependencies; a new optional green job alone would not satisfy #6300's required-lane criterion.
- Tests reading workflow, runner or another module need an explicit cross-module registry row and matching workflow trigger coverage.

Read first: README.md acceptance and limits, briefs 01–03, .github/workflows/ci.yml, tools/desk/internal/deskkit/citrigger_test.go, docs/test-policy.md.

single-point-of-failure: a correct lane that is not required can be ignored; structural aggregation tests plant an omitted dependency and a failure/skipped-lane case to prove the existing required aggregate fails closed.

design-fit:
  owner: existing CI test aggregate and cross-module trigger registry
  contract: none — CI execution plumbing; existing docs/test-policy.md and workflow aggregate remain the acceptance owners
  retires: reliance on a friendly runner environment to catch fixture isolation failures
  weight: verbs +0, flags +0, production refusals +0, resident rule-text lines +0; one CI runner and aggregate dependency
  why-add: helper tests cannot detect a future caller that never adopts the helper

## Ground rules

Use an owned isolated worktree and synthetic fixtures. Branch publication follows normal worker guards; no main push, merge, workflow dispatch, review, Evidence or lifecycle advance is authorized. Stop at an implementation handoff. Production security controls and protected acceptance tables are out of scope.

layering: a flat local test runner supplies hostile inputs to real module suites; the existing CI aggregate owns required-success semantics. Task 3 and Verify row 3 check aggregate failure independently of runner behavior.

## Task

1. Add an offline-capable runner that creates disposable Git/config victims and caller decoy binaries, sets admitted-style Git variables and explicitly withholds forge credentials, then runs full statusgen and tools/desk module suites. Preserve prepared Go cache paths; no downloaded fixture tools or live endpoints. Print target module/test invocation, never credential values. Exit nonzero on any failed/absent required execution, and restore/remove only owned scratch.
2. Exercise both absence and synthetic-presence credential scenarios where the test contract requires them. Demonstrate a deliberately leaking fixture, installed-binary selection and global-config escape are detected by controls; the runner must not erase hostile variables before starting suites.
3. Wire the lane through the already-required build-test aggregate, including failure, cancellation and skipped dependency cases. Do not change required-check administration or weaken any existing shard/control to make the lane pass. If those settings cannot be established with source wiring, retain the operator act as an explicit unresolved closure condition.
4. Register all cross-module readers and widen affected workflow paths. In this repository the two general registry tests (TestCrossModuleTestsAreTriggeredByWhatTheyRead, TestCrossModuleReaderRegistryIsNotSilentlyStale) skip on their registered known-absent legacy workflow fixture, so a registry row alone is enforced by nothing here; also add each new reader to TestGitcoreConsumerCI's enforced set, the guard that runs against ci.yml. Document the repeatable local command and the distinction between worker CI results and independent post-merge qualification. Route additional module-suite failures as findings; do not omit failing packages or relabel a partial lane as full coverage.

Implementation pickup: the fresh integrated census confirms that the new shell runner needs a test-only routing disposition in the existing CLI migration inventory. The runner must preserve CI tool-requirement strictness and declare the pre-resolved compatible Bash/Python/tool closure before restricting PATH. These are launcher dependencies, not permission to change regression assertions or silently skip unavailable tools. The intentionally hostile Go build flag remains an input for fixture-owned compiler-environment controls; production build/version assertions stay unchanged.

## Verify


## Evidence

Independent desk to record after implementation; intentionally empty.

## Review

Gate: model. Four risks are no: source CI/test plumbing only. No branch-protection mutation or workflow dispatch authorized. Review must inspect fail-closed aggregate wiring, platform applicability and full-suite execution. Production admitted-row consumers and independent verifier lifecycle remain outside this fixture repair.
