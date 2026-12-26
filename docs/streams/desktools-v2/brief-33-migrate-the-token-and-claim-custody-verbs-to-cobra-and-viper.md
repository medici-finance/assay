---
brief: "assay:assay:desktools-v2:33"
title: "Migrate the token and claim custody verbs to Cobra and Viper"
why: >-
  desktoken, deskclaim-ref, deskclaim and deskboot mint tokens, hold claims and boot desks.
  Their parsers decide which identity and which claim ref an invocation touches, so the
  migration must prove identical custody while gaining real help.
wave: 3
depends: ["desktools-v2/16", "desktools-v2/58"]
unblocks: []
withdrawn-date: "2026-10-18"
superseded-by: ["graph-execution/19", "graph-execution/16", "forge-neutral/40"]
withdrawn-reason: "The ratified target (docs/proposals/non-ci-architecture/11-target-architecture.md §\"What happens to today's tools\": thin adapters, do not port the entire command matrix; 13-migration-and-decisions.md: no parser migration is a prerequisite) retires or re-homes this domain: claims move to PostgreSQL coordination (R2: graph-execution/19, /16) and token custody to role executors (forge-neutral/40). The owned entrypoints keep their current parser, routed exempt in cli-migration.json, until retired."
decision-issue: 3420
ruling: "https://github.com/medici-finance/assay/issues/3420#issuecomment-6257901942"
effort: "L"
gate: "human"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "yes"}
issues: [2111]
schema: "brief-v3"
outcome: none
version: 3
id: "147d5b80-d8b8-459e-8698-ff5b0c7bd9eb"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "docs/performance-attribution-spec.md — requested perf-v3 amendment, 2026-10-19 @ 2e02111ed"
  - "assay:assay:desktools-v2:60 — consumer routing for the 2026-10-16 performance amendment"
  - "2026-10-16 performance authoring amendment, inspected origin/main eba941721; docs/streams/desktools-v2/README.md performance priority"
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/33)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/desktoken: follow-up desktools-v2/33 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskclaim-ref: follow-up desktools-v2/33 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskclaim: follow-up desktools-v2/33 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskboot: follow-up desktools-v2/33 (command tree, declared configuration, contract tests)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/README.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay-gitlab.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/references/desk-shell.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/contracts.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/worker-desk/SKILL.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pr-shepherd/SKILL.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/scripts/inbound-monitor.sh: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/worker-desk/references/dispatch-runbook.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/internal/loopengine/README.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/codex-smoke-runs/2026-09-12-codex-0.154.0.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/codex-smoke-runs/2026-09-13-codex-0.154.0-step5-rerun.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/the-desk/SKILL.md: follow-up desktools-v2/33 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/33 (owned rows flip to migrated)"
gate-why: >-
  These commands mint credentials and hold claims. Human sign-off confirms custody, token
  scope and claim semantics are unchanged, with no credential in argv, help or errors.
decision-trigger: "spec"
files:
    - tools/desk/cmd/desktoken
    - tools/desk/cmd/deskclaim-ref
    - tools/desk/cmd/deskclaim
    - tools/desk/cmd/deskboot
    - tools/desk/cmd/deskboot/cli_test.go
    - tools/desk/cmd/deskclaim-ref/cli_test.go
    - tools/desk/cmd/deskclaim/cli_test.go
    - tools/desk/cmd/desktoken/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-33.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-custody.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/desktoken ./cmd/deskclaim-ref ./cmd/deskclaim ./cmd/deskboot -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/desktoken ./cmd/deskclaim-ref ./cmd/deskclaim ./cmd/deskboot -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/desktoken ./cmd/deskclaim-ref ./cmd/deskclaim ./cmd/deskboot -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/desktoken ./cmd/deskclaim-ref ./cmd/deskclaim ./cmd/deskboot -run ''^TestCLIAdmissionBoundary$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIAdmissionBoundary " "$f")" -eq 4'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIAdmissionBoundary PASS in every package; refused inputs stay refused through Cobra and with the adapter bypassed
  - id: "5"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-33.json
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped, and a refusal moved out of the domain check into the adapter; each reddens the owner tests'
  - id: "6"
    class: host
    run: cd tools/desk && go test -count=1 ./cmd/desktoken/... ./cmd/deskclaim-ref/... ./cmd/deskclaim/... ./cmd/deskboot/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "7"
    class: host
    run: cd tools/desk && GOOS=windows go vet ./cmd/desktoken ./cmd/deskclaim-ref ./cmd/deskclaim ./cmd/deskboot
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "8"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/33 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIOwnerMigrated PASS; every row this brief owns is migrated, the registry validates and the contract tests pass in each migrated package
  - id: "9"
    class: host
    run: bash tools/desk/internal/regression/check-floor.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every inherited floor seed still runs and passes
  - id: "10"
    class: host
    run: statusgen --root . --consumers
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no declared consumer routing disproved by the change
  - id: "11"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestCLIHelpDoesNotDiscoverManifests$'' ./cmd/desktoken/ > "$out" && grep -F -- ''--- PASS: TestCLIHelpDoesNotDiscoverManifests '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; compiled help/version with malformed config and a large manifest fixture performs zero operational config/discovery/custody reads; moving discovery before help fails
---

# Brief 33 — Migrate the token and claim custody verbs to Cobra and Viper

> **Withdrawn 2026-10-18 — superseded by `graph-execution/19`, `graph-execution/16`, `forge-neutral/40`.** The ratified target (docs/proposals/non-ci-architecture/11-target-architecture.md §"What happens to today's tools": thin adapters, do not port the entire command matrix; 13-migration-and-decisions.md: no parser migration is a prerequisite) retires or re-homes this domain: claims move to PostgreSQL coordination (R2: graph-execution/19, /16) and token custody to role executors (forge-neutral/40). The owned entrypoints keep their current parser, routed exempt in cli-migration.json, until retired. The Cobra/Viper requirement now binds new tools instead (`docs/streams/desktools-v2/cli-contract.md` §7). Not executable.

## Context

files:
- `tools/desk/cmd/desktoken` — `desktoken`; module tools/desk; parser: Go flag: one FlagSet per verb with manual verb dispatch; 2479 LOC, ~2 verbs, ~8 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskclaim-ref` — `deskclaim-ref`; module tools/desk; parser: manual os.Args parsing; 1265 LOC, ~6 verbs, ~0 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskclaim` — `deskclaim`; module tools/desk; parser: Go flag: one FlagSet per verb with manual verb dispatch; 686 LOC, ~4 verbs, ~8 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskboot` — `deskboot`; module tools/desk; parser: Go flag: FlagSet; 1116 LOC, ~0 verbs, ~4 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskboot/cli_test.go` (planned), `tools/desk/cmd/deskclaim-ref/cli_test.go` (planned), `tools/desk/cmd/deskclaim/cli_test.go` (planned), `tools/desk/cmd/desktoken/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms, TestCLIAdmissionBoundary.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-33.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-custody.md` (planned).

facts:
- desktoken prints a token file path, never the token; that output contract stays.
- deskclaim-ref speaks six verbs (acquire, progress, release, steal, show, list) over a ref protocol; the verbs and their exit codes stay.
- Contract: `docs/streams/desktools-v2/cli-contract.md` (from /15). Desk-module commands build on `tools/desk/internal/cli`; standalone modules use Cobra and Viper directly. Legacy consumers named in the registry are the files that mention each entrypoint most at 3ad1ad83c871 (up to six per row); re-enumerate every caller at pickup.

layering: Cobra constructs the command tree and passes validated typed options into the existing handlers; a fresh command-local Viper resolves only declared keys. Domain checks, custody and external effects keep their current owners.
single-point-of-failure: credential-source and claim validation — it stays below the adapter; TestCLIAdmissionBoundary requests a disallowed role or claim through Cobra and directly.
design-fit:
  owner: each command's own package; domain owners unchanged
  contract: none — consumes cli-contract.md delivered by /15
  retires: [hand-rolled flag loops and usage strings]
  weight: verbs +0 except Cobra's standard help; flags +0 except conventional help spellings; refusals +0
  why-add: upstream Cobra and Viper replace bespoke parsing; keep only the compatibility normalisation existing callers need

## Human decision

At pickup, the implementer records the measured compatibility report: every legacy flag form
kept, every deliberate help change, and any configuration key that is bound for the first time.
The decision is whether that report preserves the existing refusals, credential sources and
exit codes exactly. Approval covers only the listed changes; silence never authorises a weaker check.

Options:
1. **Approve the report** — the migration lands with exactly the listed compatibility changes.
2. **Reject or narrow** — the listed change is removed and the report is re-submitted.

Default if no answer: none — blocks until answered.

## Ground rules

Feature branch and draft PR only. No workflow dispatch, live infrastructure contact,
ready flip or merge. Preserve existing domain checks, custody decisions and exit codes; a
CLI library is not a new authority source. Independent verification owns Evidence and
lifecycle advancement. Proposed tests and files below are deliverables, not claims that
they already exist.

## Task

1. Build a Cobra command tree for `desktoken`, `deskclaim-ref`, `deskclaim`, `deskboot`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Prove the lower layer still holds: TestCLIAdmissionBoundary drives refused inputs through the Cobra tree AND straight into the domain check with the adapter bypassed; both refuse, and no effect occurs on parse failure.
6. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)


## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.
A check moves into the adapter and disappears from the handler: the admission row calls the handler directly.

## Performance reuse amendment — 2026-10-16

Keep this brief's parser ownership and existing compatibility rows. The shared credential
implementation belongs to /58–59, runtime manifest discovery to /60 and timing semantics to
/61–62. Help/version acceptance includes every pre-handler entrypoint step: no config echo,
activation discovery, file/index read, credential lookup or child process may occur first.
Count those effects in the compiled command test, not only inside the handler. If the shared
performance recorder is armed, a local best-effort performance record remains subject to its
existing explicit consent; help must not read operational configuration to classify itself.
Retain the one measurement finalizer when moving to Cobra. Do not reset the timer after
parsing, add a second writer or reintroduce a minter callout in an adapter.


## Perf-v3 delivery amendment — 19 October 2026 (non-executable history)

This amendment was drafted before the withdrawal was reconciled. /33 was withdrawn by
PR #3409; the text below is retained as dated, non-executable history. The live performance
binding and inventory obligation is owned by desktools-v2/64, including the current
claim/token-custody entrypoints and their eventual successors. It does not revive this
parser migration or add an executable dependency on /33.

Historical amendment:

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
Gate: human. No refusal, credential source or exit code may weaken; reject a report that lists one.
