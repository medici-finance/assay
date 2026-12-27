---
brief: "assay:assay:desktools-v2:17"
title: "Enforce Cobra and Viper on every new command and every surviving CLI"
why: >-
  A cellctl-only migration would leave inconsistent behavior in the rest of the suite, and a
  new tool built for the target architecture on a hand-rolled parser would restart the debt.
  Close the rollout only when every surviving maintained entrypoint is migrated or retired,
  every new command builds on the shared foundation, and executable checks prevent custom
  parsers from returning. Verbs whose parser port was withdrawn because their domain retires
  are exempt until they are retired.
wave: 5
depends: ["desktools-v2/16", "desktools-v2/18", "desktools-v2/19", "desktools-v2/20", "desktools-v2/21", "desktools-v2/22", "desktools-v2/23", "desktools-v2/25", "desktools-v2/29", "desktools-v2/30", "desktools-v2/35", "desktools-v2/42", "desktools-v2/44", "desktools-v2/45", "desktools-v2/46", "desktools-v2/47", "desktools-v2/48", "desktools-v2/49", "desktools-v2/50", "desktools-v2/51", "desktools-v2/52", "desktools-v2/53", "desktools-v2/54", "desktools-v2/55", "desktools-v2/56", "desktools-v2/57", "desktools-v2/64", "desktools-v2/78", "desktools-v2/79", "desktools-v2/80", "desktools-v2/82", "desktools-v2/84", "desktools-v2/85", "desktools-v2/86", "desktools-v2/87", "desk-containers/31", "performance-collection/01"]
unblocks: []
effort: "L"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 2
id: "4dcb4036-a55c-4a56-af87-2efe09225307"
authored: "2026-10-03 by coordinator"
sources:
  - "docs/performance-attribution-spec.md — requested perf-v3 amendment, 2026-10-19 @ 2e02111ed"
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "freshness-checked 2026-10-03 @ b165003865f6; cellctl main.go/desk.go/cell.go and release.yml read after authenticated origin/main fetch"
  - "https://github.com/spf13/cobra"
  - "https://github.com/spf13/viper"
exec-tier: "strong"
exec-tier-why: >-
  Design and cross-component configuration/CLI compatibility require a strong executor; a
  happy-path parser test cannot establish unchanged authority or downstream behavior.
domain: "complicated"
consumers:
  - "tools/desk/internal/clicontract: follow-up desktools-v2/17 (completion and behavior conformance)"
  - "docs/streams/desktools-v2/cli-migration.json and cli-contract.md: follow-up desktools-v2/17 (complete coverage and generated documentation)"
  - ".github/workflows/ci.yml and owning module test jobs: follow-up desktools-v2/17 (wire the actual completion gate through the existing workflow-change process)"
  - "all maintained command entrypoints: follow-up desktools-v2/15 (authors their bounded implementation owners; /17 does not port the suite itself)"
files:
    - tools/desk/internal/clicontract/
    - docs/streams/desktools-v2/cli-migration.json
    - docs/streams/desktools-v2/cli-contract.md
    - docs/streams/desktools-v2/README.md
    - .github/workflows/ci.yml
    - changelog/cli-suite-conformance.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLIComplete$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIComplete " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with TestCLIComplete PASS; exact discovered coverage, zero pending/unowned rows, every dependency satisfied by implementation/evidence rather than an authoring-only PR
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLIBinaries$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIBinaries " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with TestCLIBinaries PASS; every registered command/case built and executed, nonempty per-tool Windows/POSIX case counts for option forms, paths, precedence and empty/unset values, zero credential/config reads or effects on help/version; no case deferred to /12
  - id: "3"
    class: host
    tags: [mutation]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLIConformanceMutations$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIConformanceMutations " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with TestCLIConformanceMutations PASS; each planted omission, imports-only adoption, effectful help, custom parser and source-precedence regression is detected
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLICIGates$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLICIGates " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with TestCLICIGates PASS; the actual workflow and cross-module trigger registry include the checks; a staged-only patch fails this row
  - id: "5"
    class: host
    run: bash tools/desk/internal/regression/check-floor.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: inherited behavior floor preserved
  - id: "6"
    class: host
    run: statusgen --root . --consumers
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no declared consumer routing disproved by the change
  - id: "7"
    class: host
    tags: [mutation]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLINewCommandsUseFoundation$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLINewCommandsUseFoundation " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestCLINewCommandsUseFoundation \('}
    text: (added 2026-10-18) exit 0 with TestCLINewCommandsUseFoundation PASS; a planted new `tools/desk/cmd/<x>` main package routed `pending` without importing the shared adapter fails, a planted new standalone-module `main` on a raw `flag.FlagSet` fails, a planted new row marked `exempt` fails, and an exempt row with no retirement reason fails
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a planted new `tools/desk/cmd/<x>` main routed `pending` without the shared adapter, a planted standalone-module `main` on a raw `flag.FlagSet`, a planted new `exempt` row and an exempt row with no retirement reason each fail'
  - id: F1
    class: model
    target: 'Does check 7 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 7: a planted new `tools/desk/cmd/<x>` main package routed `pending` without importing the shared adapter fails, a planted new standalone-module `main` on a raw `flag.FlagSet` fails, a planted new row marked `exempt` fails, and an exempt row with no retirement reason fails. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 17 — Enforce complete Cobra and Viper adoption across the tool suite

## Context

files:
- `tools/desk/internal/clicontract/` — coverage, behavior conformance and negative controls.
- `docs/streams/desktools-v2/cli-migration.json`, `docs/streams/desktools-v2/cli-contract.md`, `docs/streams/desktools-v2/README.md`.
- `.github/workflows/ci.yml` — Owning module test registries and `.github/workflows/ci.yml` (or the project's staged workflow-promotion artifact when direct workflow scope is unavailable).
- `changelog/cli-suite-conformance.md` (planned).

facts:
- /15 landed exhaustive source discovery (`tools/desk/internal/clicontract`, TestCLIInventory) and a concrete migration brief for every remaining entrypoint. `cli-migration.json` routes every discovered entrypoint to one of them; /29 waits on /45 and /54 on /30, which puts this brief in wave 5.
- **Rescoped 2026-10-18** under the ratified target architecture (`docs/proposals/non-ci-architecture/11-target-architecture.md`, "What happens to today's tools": do not port the entire command matrix; `docs/proposals/non-ci-architecture/13-migration-and-decisions.md`: no parser migration is a prerequisite). The per-verb ports /24, /26–/28, /31–/34, /36–/41 and /43 are `withdrawn` (/21, deskdispatch, merged before this amendment and stays a child); their rows are state `exempt` in the registry: they keep their current parser until retired, and they are not dependencies of this brief. This brief's depends are the reference /16 plus every surviving child: statusgen, qualgen, deskboard, deskdispatch, deskwt, deskfleet, deskapps, the inbox launcher, the GitLab provisioner, the install path, comms client, metrics, board readers, release/provenance, admin, standalone module CLIs, harness/CI guards, skill lint, plugin scripts, changelog/CI/security/go-analysis script ports, the release spec-header stamp (/80), deskperf and intake-eval.
- The new-tool rule is normative in `docs/streams/desktools-v2/cli-contract.md` §7: every new command-line tool or verb adapter for the target architecture is built on the /15 foundation. The enforcement check reads the tree, not the registry's promises: a new `main` package that bypasses the foundation fails.
- `TestCLIOwnerMigrated` (from /15) is each child's own completion check; this brief's TestCLIComplete is the suite-wide one.
- `tools/desk/cmd/*` alone misses statusgen, qualgen and module-local operator/maintenance CLIs. The registry must be checked against independent discovery and release/build declarations.
- Existing tools use different output/exit contracts; uniform libraries do not authorize replacing those contracts with Cobra defaults.

risk rationale: workflow scope is additive offline test wiring only; no permission, credential, environment or existing gate change is authorized. If implementation requires one, re-derive risk and route that change before proceeding.

layering: independent black-box conformance executes built commands with fixtures; source coverage detects missing owners and remaining manual entry parsing. Production authorization remains outside this test harness.
design-fit:
  owner: CLI conformance in the desk module; runtime semantics remain in each command's module
  contract: none — cli-contract.md and the migration registry supplied by /15
  retires: [temporary pending migration entries, copied help fixtures replaced by generated references]
  weight: verbs +0; flags +0; refusals +0 in production; test assertions positive
  why-add: strengthen the existing regression/test lane with complete CLI coverage rather than add another runtime gate

## Ground rules

Feature branch and draft PR only. No workflow dispatch, live infrastructure contact,
ready flip or merge. Preserve the existing domain checks, custody decisions and exit
codes; a CLI library is not a new authority source. Independent verification owns Evidence
and lifecycle advancement. Proposed tests and support files below are deliverables, not
claims that they already exist.

## Task

1. Refuse completion until every maintained CLI discovered from tracked source/build/release declarations is either migrated by its named child brief, retired by a merged change that also removes its consumers, or `exempt` (its parser port withdrawn because its domain retires). No pending row, arbitrary exclusion or source-only import counts as adopted. Every surviving child must be an actual dependency edge here; withdrawn children are not. Recompute waves and the README critical path when edges change. Do not migrate dozens of commands in this final brief.
   - **Exempt rows are bounded, not a loophole.** An exempt row needs a reason naming its retirement path and an owner brief that exists (TestCLIInventory already refuses either missing). Before completion, re-check each exempt row against the target's tools table: a row whose domain survives (for example an installer or upgrade command with its own consumers) is re-routed to a bounded surviving owner, which then becomes a dependency edge here. An exempt row is never flipped to migrated without the owner tests.
   - **New commands.** Discovery treats every `main` package and script launcher added after this rescope as a new tool: it must be a `pending`/`migrated` row whose package imports the shared foundation (`tools/desk/internal/cli`, or Cobra plus the contract's Viper rules in a standalone module). A new row may never be `exempt`, and a new desk-module `main` package that does not import the adapter fails TestCLINewCommandsUseFoundation.
2. Own the final coverage check for CLI platform cases delivered by /15, /16 and every migration child; none are deferred to /12. Run a shared black-box matrix against every migrated command tree: root and nested help/version without config/auth/effects, conventional flag/value/-- forms, required args and invalid inputs, approved env/config/default precedence, explicit-empty behavior, machine output and stable execution exits. Each configuration-capable tool must demonstrate Viper's resolved value reaching its handler. A tool without config demonstrates declared flags/defaults through its Viper instance, without invented config surfaces. Test hidden entrypoints' parsing separately while preserving their documented machine protocol.
3. Add independent source-level checks, with narrow documented compatibility adapters, detecting reintroduced manual os.Args dispatch, flag.FlagSet production parsing, duplicated handwritten help or global Viper use. Do not confuse legitimate raw argv forwarding AFTER `--`, test fixtures, shell data-format decoders or unrelated libraries' flag use with a second parser. Compile the supported Go targets and run native Windows behavior cases through the existing CI lane; a cross-build is not a native behavior pass.
4. Exercise negative controls: a planted maintained command omitted from the registry, a false migrated row whose handler ignores Viper, a help handler that reads config or triggers an effect, a new manual parser and a removed config-source restriction must each fail the corresponding check. Existing lower-level authorization/custody regression tests must stay independent of this harness.
5. Wire the coverage and conformance checks into PR CI with path triggers covering every module/registry they read. Use the existing workflow-change process. If a workflow patch is staged rather than live, record the exact promotion owner and evidence gap; this brief and the CLI completion claim remain unfinished until the actual trigger/gate is independently evidenced. Never weaken current gates to green this one.
6. Update generated CLI references and the README with measured completion, not a promise. Keep package/module boundaries: statusgen still reaches forge reads through deskread; it does not import deskkit merely to share CLI plumbing.

## Verify (executable — no prose-only DoD items)

## Pre-mortem

A suite can look complete by excluding forgotten tools: row 1 discovers the set independently.
Imports can hide a retained custom parser or unused Viper: rows 2–3 exercise values and plant defects.
A workflow exists but never fires on another module: row 4 checks the trigger paths as well as the command.
Live native Windows evidence is a review requirement; missing runner access is could-not-check,
never substituted by cross-compilation or a Linux path fixture.

## Perf-v3 delivery amendment — 19 October 2026

The [perf-v3 contract](../../performance-attribution-spec.md) defines future shared performance flags/envs and selected profiles.
/63 owns schema/resolution; /64 owns common adapter/launcher integration and inventory;
/65 owns forge observations. Preserve this brief's existing migration/qualification scope,
help/version, exit and parser rules. Do not implement a competing v2-only collector or copy
work identity into old schemas. Adopt /64's common binding when present; otherwise record
the explicit integration gap for /64, retaining prior behavior until that owner lands.
Final suite conformance /17 must exercise the common precedence/profile fixtures and show
that attribution cannot change operational identity or fail a valid operation.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: model. Reject completion based only on cellctl, imports or a staged CI patch, and reject an
exempt row whose domain the target keeps.
