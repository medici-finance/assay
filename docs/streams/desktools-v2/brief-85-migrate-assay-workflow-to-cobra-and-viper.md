---
brief: "assay:assay:desktools-v2:85"
title: "Migrate assay-workflow to Cobra and Viper"
why: >-
  The checks of workflow patterns, workflow instances and runtime resource records moved out
  of statusgen into a command of their own, assay-workflow. It came with the hand-written verb
  dispatch and the FlagSet per verb that the checks had in statusgen. The CLI contract puts
  every new command on Cobra and Viper, and no existing migration brief covers this one.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: "S"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 1
id: "690e824f-0362-4c7f-88de-a61007a895bc"
authored: "2026-12-24 by the statusgen rebuild change (routing the entrypoint it added)"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md §7"
  - "docs/streams/desktools-v2/cli-migration.json (row owned by desktools-v2/85)"
  - "freshness-checked 2026-12-24 @ c6ce0e345eb3; the command, its three FlagSets in workflow/contract, workflow/README.md and every document that quotes a call read"
exec-tier: "strong"
exec-tier-why: >-
  The exit codes separate a broken rule from a check that could not run, and documents tell
  adopters to act on them. A happy-path parser test cannot show that this difference survives.
domain: "complicated"
consumers:
  - "workflow/cmd/assay-workflow: follow-up desktools-v2/85 (command tree, contract tests)"
  - "workflow/README.md: follow-up desktools-v2/85 (legacy invocation forms kept; quoted usage reconciled)"
  - "docs/runtime-adapters.md: follow-up desktools-v2/85 (legacy invocation forms kept)"
  - "docs/lifecycle.md: follow-up desktools-v2/85 (legacy invocation forms kept)"
  - "docs/evidence-bundle.md: follow-up desktools-v2/85 (legacy invocation forms kept)"
  - "spec/workflow-pattern-v1.md: follow-up desktools-v2/85 (legacy invocation forms kept)"
  - "spec/workflow-instance-v1.md: follow-up desktools-v2/85 (legacy invocation forms kept)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/85 (owned row flips to migrated)"
files:
    - workflow/cmd/assay-workflow
    - workflow/cmd/assay-workflow/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-85.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-assay-workflow.md
    - workflow/contract/
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd workflow && go test -count=1 -v ./cmd/assay-workflow -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS; root and nested help read no file
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd workflow && go test -count=1 -v ./cmd/assay-workflow -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS; each flag reaches its check with the value given, a repeated `--root` keeps every value, and no environment variable changes a result
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd workflow && go test -count=1 -v ./cmd/assay-workflow -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS; every documented form still works, a broken rule gives code `1`, and an unknown verb, an unknown flag and a missing required flag give code `2`
  - id: "4"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-85.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then plants: help running after a file read, a repeated `--root` keeping only its last value, one legacy flag form dropped, and a missing `--adapters` reported as a broken rule; each reddens the owner tests; the command compares muhar''s last line itself (`n` is the spec''s mutation count), because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "5"
    class: host
    run: cd workflow && go test -count=1 ./cmd/... ./contract/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test of the command and the rules still passes
  - id: "6"
    class: host
    run: cd workflow && GOOS=windows go vet ./cmd/assay-workflow
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the command compiles for Windows
  - id: "7"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/85 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIOwnerMigrated PASS; the owned row is migrated and the registry validates
  - id: "8"
    class: host
    run: statusgen --root . --consumers
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no declared consumer routing disproved by the change
---

# Brief 85 — Migrate assay-workflow to Cobra and Viper

## Context

files:
- `workflow/cmd/assay-workflow` — `assay-workflow`; module workflow; parser: a map from verb to function, and one Go FlagSet per verb in `workflow/contract`; 44 lines, 4 verbs, 10 flags at c6ce0e345eb3; release: none, built from source.
- `workflow/contract` — the rules and the three FlagSets (`patterns`, `instance validate`, `runtime-resource`).
- `workflow/cmd/assay-workflow/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-85.json` (planned) — muhar mutation spec for the command.
- `docs/streams/desktools-v2/cli-migration.json` — owned row flips to migrated.
- `changelog/cli-assay-workflow.md` (planned).

facts:
- The verbs are `patterns --lint [--root DIR]...`, `instance validate --file PATH [--root DIR] [--prior PATH] [--cell CELL] [--json]`, `runtime-resource --lint --adapters FILE [--as-of RFC3339] PATH...` and `rules`.
- Exit codes: 0 clean, 1 a rule is broken, 2 could not check. A usage error is 2 as well.
- The command reads the files it is given and writes nothing. It reads no configuration file and no environment variable.
- The row cannot go to desktools-v2/18, although the verbs came out of statusgen: one complex entrypoint fills that brief's budget (cli-contract.md §5).
- For the same reason this brief also holds the row of `statusgen/cmd/sg`, a temporary binary that runs the new statusgen packages beside the released statusgen. It goes, and its row with it, when statusgen's own main package calls those packages. It is migrated here only if it still exists when this brief starts.
- The workflow module is standalone, so it uses Cobra directly and copies the fixture cases that cli-contract.md lists. It must not import tools/desk internals.

layering: Cobra builds the command tree and passes typed options into the existing checks in `workflow/contract`; the rules do not move.
single-point-of-failure: the difference between exit 1 and exit 2 — it stays with the checks, and the mutation row plants a parser that returns 1 for a missing `--adapters`.
design-fit:
  owner: the command's own package; the rules stay in workflow/contract
  contract: none — consumes cli-contract.md delivered by /15
  retires: [the verb map in main.go, the three FlagSets in workflow/contract]
  weight: verbs +0 except Cobra's standard help; flags +0 except conventional help spellings; refusals +0
  why-add: upstream Cobra replaces a hand-written parser that the contract does not allow in a new command

## Ground rules

Feature branch and draft PR only. No workflow dispatch, live infrastructure contact, ready flip
or merge. Preserve every exit code and the rule list. The command stays read-only. Independent
verification owns Evidence and lifecycle advancement. Proposed tests and files are
deliverables, not claims that they already exist.

## Task

1. Build a Cobra command tree with the four verbs. Cobra parses the arguments and prints the help. Remove the FlagSets once the new tests cover them; never run two parsers.
2. Root and nested `-h`, `--help` and `help <verb>` exit 0 before any file is read.
3. The command declares no configuration keys. Add a fresh Viper instance per call only when a key is really needed.
4. Keep every form that the documents above use: `--f=v`, `--f v`, single-dash forms, a repeated `--root`, and paths after the flags. An unknown verb, an unknown flag and a missing required flag exit 2 before any file is read.
5. Add TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms, then flip the registry row to migrated.

## Verify (executable — no prose-only DoD items)

## Pre-mortem

Help reads a file before it prints: row 1 counts the reads.
Cobra's own exit code for a usage error replaces 2, so a check that could not run reads as a broken rule: row 3 replays each refusal, and row 4 plants it.
A repeated `--root` keeps only the last value, so part of the tree is not checked: row 2 passes two roots.
The parser changes but the old FlagSets stay in use: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: model. Check that every exit code and every documented call is unchanged, that no FlagSet is left in workflow/contract, and that the command still writes nothing.
