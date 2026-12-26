---
brief: "assay:assay:desktools-v2:39"
title: "Migrate the issue writer verbs to Cobra and Viper"
why: >-
  The issue writers (deskfile, deskdisposition, deskrestamp, deskadvisory, deskavatar) parse
  arguments five different ways. One adapter gives them standard help without changing what
  they file or how they refuse.
wave: 3
depends: ["desktools-v2/16"]
unblocks: []
withdrawn-date: "2026-10-18"
superseded-by: ["forge-neutral/39", "forge-neutral/40", "forge-neutral/41"]
withdrawn-reason: "The ratified target (docs/proposals/non-ci-architecture/11-target-architecture.md §\"What happens to today's tools\": thin adapters, do not port the entire command matrix; 13-migration-and-decisions.md: no parser migration is a prerequisite) retires or re-homes this domain: forge writes move to the write-through forge service and role-bound executors (docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md; forge-neutral/39-41). The owned entrypoints keep their current parser, routed exempt in cli-migration.json, until retired."
decision-issue: 3420
ruling: "https://github.com/medici-finance/assay/issues/3420#issuecomment-6257901942"
effort: "L"
gate: "human"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "yes"}
issues: [2111]
schema: "brief-v3"
outcome: none
version: 1
id: "bee9c4d9-8223-4252-9675-fe03f96e6911"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/39)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/deskfile: follow-up desktools-v2/39 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskdisposition: follow-up desktools-v2/39 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskrestamp: follow-up desktools-v2/39 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskadvisory: follow-up desktools-v2/39 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskavatar: follow-up desktools-v2/39 (command tree, declared configuration, contract tests)"
  - "tools/desk/README.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pr-review-desk/references/out-of-scope-filing.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/intake-desk/SKILL.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/worker-desk/SKILL.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/worker-desk/references/dispatch-runbook.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/brief-rules.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/contracts.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/desk-tools/deskavatar.md: follow-up desktools-v2/39 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/39 (owned rows flip to migrated)"
gate-why: >-
  deskfile publishes under App identity behind outbound content checks and distinct
  dedupe, evidence and filing-rate override gates. Human sign-off confirms parser and
  configuration changes preserve their refusal boundaries and audit requirements.
decision-trigger: "spec"
files:
    - tools/desk/cmd/deskfile
    - tools/desk/cmd/deskdisposition
    - tools/desk/cmd/deskrestamp
    - tools/desk/cmd/deskadvisory
    - tools/desk/cmd/deskavatar
    - tools/desk/cmd/deskadvisory/cli_test.go
    - tools/desk/cmd/deskavatar/cli_test.go
    - tools/desk/cmd/deskdisposition/cli_test.go
    - tools/desk/cmd/deskfile/cli_test.go
    - tools/desk/cmd/deskrestamp/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-39.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-writers.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfile ./cmd/deskdisposition ./cmd/deskrestamp ./cmd/deskadvisory ./cmd/deskavatar -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 5'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfile ./cmd/deskdisposition ./cmd/deskrestamp ./cmd/deskadvisory ./cmd/deskavatar -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 5'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfile ./cmd/deskdisposition ./cmd/deskrestamp ./cmd/deskadvisory ./cmd/deskavatar -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 5'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfile ./cmd/deskdisposition ./cmd/deskrestamp ./cmd/deskadvisory ./cmd/deskavatar -run ''^TestCLIAdmissionBoundary$'' > "$f" 2>&1 && test "$(grep -c -F -e "--- PASS: TestCLIAdmissionBoundary " "$f")" -eq 5'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIAdmissionBoundary PASS in all five packages; deskfile rejects refused bodies and invalid scan/filing overrides through Cobra and direct domain entry with matching refusal codes and zero issue creation; valid overrides retain their documented scope, audit and accounting
  - id: "5"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-39.json
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests. Additionally, for deskfile separately move body-scan or override-reason refusal from the domain path into the adapter, omit the scan before filing, admit each force flag without a reason, and widen either force flag beyond its documented scope; each mutation must redden the corresponding admission case'
  - id: "6"
    class: host
    run: cd tools/desk && go test -count=1 ./cmd/deskfile/... ./cmd/deskdisposition/... ./cmd/deskrestamp/... ./cmd/deskadvisory/... ./cmd/deskavatar/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "7"
    class: host
    run: cd tools/desk && GOOS=windows go vet ./cmd/deskfile ./cmd/deskdisposition ./cmd/deskrestamp ./cmd/deskadvisory ./cmd/deskavatar
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "8"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/39 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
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
---

# Brief 39 — Migrate the issue writer verbs to Cobra and Viper

> **Withdrawn 2026-10-18 — superseded by `forge-neutral/39`, `forge-neutral/40`, `forge-neutral/41`.** The ratified target (docs/proposals/non-ci-architecture/11-target-architecture.md §"What happens to today's tools": thin adapters, do not port the entire command matrix; 13-migration-and-decisions.md: no parser migration is a prerequisite) retires or re-homes this domain: forge writes move to the write-through forge service and role-bound executors (docs/proposals/non-ci-architecture/22-forge-service-and-source-queries.md; forge-neutral/39-41). The owned entrypoints keep their current parser, routed exempt in cli-migration.json, until retired. The Cobra/Viper requirement now binds new tools instead (`docs/streams/desktools-v2/cli-contract.md` §7). Not executable.

## Context

files:
- `tools/desk/cmd/deskfile` — `deskfile`; module tools/desk; parser: Go flag: FlagSet; 1885 LOC, ~3 verbs, ~16 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskdisposition` — `deskdisposition`; module tools/desk; parser: Go flag: one FlagSet per verb with manual verb dispatch; 652 LOC, ~3 verbs, ~13 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskrestamp` — `deskrestamp`; module tools/desk; parser: Go flag: FlagSet; 684 LOC, ~0 verbs, ~1 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskadvisory` — `deskadvisory`; module tools/desk; parser: manual os.Args parsing; 781 LOC, ~1 verbs, ~0 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskavatar` — `deskavatar`; module tools/desk; parser: Go flag: FlagSet; 129 LOC, ~0 verbs, ~5 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskadvisory/cli_test.go` (planned), `tools/desk/cmd/deskavatar/cli_test.go` (planned), `tools/desk/cmd/deskdisposition/cli_test.go` (planned), `tools/desk/cmd/deskfile/cli_test.go` (planned), `tools/desk/cmd/deskrestamp/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms, TestCLIAdmissionBoundary.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-39.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-writers.md` (planned).

facts:
- deskfile's `--raised-by` and house flags are used by every desk; their spellings stay.
- deskfile scans outbound titles and bodies before filing. Its scan override requires a valid reason and a successful audit write; impersonation and withheld-identifier refusals remain non-overridable.
- `--force-new` bypasses dedupe and blocker-evidence checks; `--force-file` bypasses only the new-issue filing-rate check. Each requires a non-empty `--reason` and is audit-logged. `--force-file` neither weakens dedupe nor resets the rate count, and neither flag bypasses the separate repository-wide outward-write budget. Preserve these boundaries and existing exit codes in the domain path.
- Contract: `docs/streams/desktools-v2/cli-contract.md` (from /15). Desk-module commands build on `tools/desk/internal/cli`; standalone modules use Cobra and Viper directly. Legacy consumers named in the registry are the files that mention each entrypoint most at 3ad1ad83c871 (up to six per row); re-enumerate every caller at pickup.

layering: Cobra constructs the command tree and passes validated typed options into the existing handlers; a fresh command-local Viper resolves only declared keys. Domain checks, custody and external effects keep their current owners.
single-point-of-failure: outbound content and filing-override admission before issue creation — the checked Forge repeats the outbound scan; NONE behind the per-verb dedupe, evidence and rate-override checks, whose audit/accounting policy the generic Forge does not own. Keep those checks in the domain path and prove them with the parser bypassed.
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

1. Build a Cobra command tree for `deskfile`, `deskdisposition`, `deskrestamp`, `deskadvisory`, `deskavatar`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Prove the lower layer still holds: TestCLIAdmissionBoundary exercises each command's existing refusals through Cobra AND directly through its typed domain entry with the adapter bypassed. For deskfile, include refused bodies, invalid scan-override reasons, non-overridable scan findings, override audit-write failure, and each of `--force-new` and `--force-file` with missing or whitespace-only `--reason`. Assert the specific refusal and existing exit code, zero issue creation, and preserved audit behavior. Valid-override controls prove their distinct scope: force-new leaves the filing-rate gate active; force-file leaves dedupe and evidence gates active, keeps its filing charged, and both retain the repository-wide write budget. Parse failures cause no domain effect.
6. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.
A refusal survives only in Cobra, or an override gains broader authority: row 4 bypasses the parser and the mutation row plants those breaks.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: human. No refusal, credential source or exit code may weaken; reject a report that lists one. Check the admission cases and override scope against the domain path, not just Cobra.
