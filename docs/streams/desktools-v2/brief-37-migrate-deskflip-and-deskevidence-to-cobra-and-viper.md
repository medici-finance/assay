---
brief: "assay:assay:desktools-v2:37"
title: "Migrate deskflip and deskevidence to Cobra and Viper"
why: >-
  deskflip and deskevidence advance lifecycle state and land Evidence rows. Moving their
  FlagSets onto Cobra gives real help; state transitions and refusals must stay identical.
wave: 3
depends: ["desktools-v2/16"]
unblocks: []
withdrawn-date: "2026-10-18"
superseded-by: ["graph-execution/25", "composability/03"]
withdrawn-reason: "The ratified target (docs/proposals/non-ci-architecture/11-target-architecture.md §\"What happens to today's tools\": thin adapters, do not port the entire command matrix; 13-migration-and-decisions.md: no parser migration is a prerequisite) retires or re-homes this domain: deskflip and deskevidence are the legacy publication path, kept as supported until it retires at R8 after verifier cutover (docs/proposals/non-ci-architecture/20-amendment-manifest.md R4/R8; graph-execution/25, composability/03). The owned entrypoints keep their current parser, routed exempt in cli-migration.json, until retired."
decision-issue: 3420
ruling: "https://github.com/medici-finance/assay/issues/3420#issuecomment-6257901942"
effort: "L"
gate: "human"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "yes"}
issues: [2111]
schema: "brief-v3"
outcome: none
version: 1
id: "a57b5233-0398-4c33-a70e-2f5ea016e22a"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/37)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/deskflip: follow-up desktools-v2/37 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskevidence: follow-up desktools-v2/37 (command tree, declared configuration, contract tests)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/contracts.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/README.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/on-behalf-of.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/verify-desk/SKILL.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "migrations/0004-v1.0.27-to-v1.0.28-per-file-verify-outcomes.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay-gitlab.md: follow-up desktools-v2/37 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/37 (owned rows flip to migrated)"
gate-why: >-
  These commands change lifecycle state and land Evidence. Human sign-off confirms no
  transition or landing becomes reachable through a parser change.
decision-trigger: "spec"
files:
    - tools/desk/cmd/deskflip
    - tools/desk/cmd/deskevidence
    - tools/desk/cmd/deskevidence/cli_test.go
    - tools/desk/cmd/deskflip/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-37.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-authority.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskflip ./cmd/deskevidence -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskflip ./cmd/deskevidence -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskflip ./cmd/deskevidence -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskflip ./cmd/deskevidence -run ''^TestCLIAdmissionBoundary$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIAdmissionBoundary " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIAdmissionBoundary PASS in every package; refused inputs stay refused through Cobra and with the adapter bypassed
  - id: "5"
    class: host
    tags: [mutation]
    run: cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-37.json
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped, and a refusal moved out of the domain check into the adapter; each reddens the owner tests'
  - id: "6"
    class: host
    run: cd tools/desk && go test -count=1 ./cmd/deskflip/... ./cmd/deskevidence/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "7"
    class: host
    run: cd tools/desk && GOOS=windows go vet ./cmd/deskflip ./cmd/deskevidence
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "8"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/37 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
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

# Brief 37 — Migrate deskflip and deskevidence to Cobra and Viper

> **Withdrawn 2026-10-18 — superseded by `graph-execution/25`, `composability/03`.** The ratified target (docs/proposals/non-ci-architecture/11-target-architecture.md §"What happens to today's tools": thin adapters, do not port the entire command matrix; 13-migration-and-decisions.md: no parser migration is a prerequisite) retires or re-homes this domain: deskflip and deskevidence are the legacy publication path, kept as supported until it retires at R8 after verifier cutover (docs/proposals/non-ci-architecture/20-amendment-manifest.md R4/R8; graph-execution/25, composability/03). The owned entrypoints keep their current parser, routed exempt in cli-migration.json, until retired. The Cobra/Viper requirement now binds new tools instead (`docs/streams/desktools-v2/cli-contract.md` §7). Not executable.

## Context

files:
- `tools/desk/cmd/deskflip` — `deskflip`; module tools/desk; parser: Go flag: FlagSet; 2412 LOC, ~0 verbs, ~4 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskevidence` — `deskevidence`; module tools/desk; parser: Go flag: FlagSet; 3041 LOC, ~6 verbs, ~8 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskevidence/cli_test.go` (planned), `tools/desk/cmd/deskflip/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms, TestCLIAdmissionBoundary.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-37.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-authority.md` (planned).

facts:
- Both write to the default branch only through their existing authorization checks; those checks stay in the handlers.
- Contract: `docs/streams/desktools-v2/cli-contract.md` (from /15). Desk-module commands build on `tools/desk/internal/cli`; standalone modules use Cobra and Viper directly. Legacy consumers named in the registry are the files that mention each entrypoint most at 3ad1ad83c871 (up to six per row); re-enumerate every caller at pickup.

layering: Cobra constructs the command tree and passes validated typed options into the existing handlers; a fresh command-local Viper resolves only declared keys. Domain checks, custody and external effects keep their current owners.
single-point-of-failure: the transition and landing checks — they stay in the handlers; TestCLIAdmissionBoundary attempts a refused flip and landing through Cobra and directly.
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

1. Build a Cobra command tree for `deskflip`, `deskevidence`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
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

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: human. No refusal, credential source or exit code may weaken; reject a report that lists one.
