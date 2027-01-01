---
brief: "assay:assay:desktools-v2:86"
title: "Migrate the fleet command to Cobra and Viper"
why: >-
  The fleet service ships one binary that is the controller, the worker and the owner's
  command line. It picks its verb by hand from os.Args and reads its settings straight from
  the environment. The CLI contract requires every new command to use the shared Cobra and
  Viper foundation, and no existing child covers this one, so this brief owns it.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17", "desktools-v2/87"]
effort: "M"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 1
id: "0e0d203a-a904-458a-a4af-8ae4ebe8bcca"
authored: "2026-12-24 with the change that adds fleet/ (routing its command)"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (row owned by desktools-v2/86)"
  - "fleet/cmd/fleet/main.go, fleet/internal/brief/main.go, fleet/deploy/base/fleet.env and fleet/README.md, read at authoring"
exec-tier: "strong"
exec-tier-why: >-
  The same binary is process 1 in every controller and worker pod, and stop is the owner's
  only way to halt every worker. A happy-path parser test cannot show that either survives.
domain: "complicated"
consumers:
  - "fleet/cmd/fleet: follow-up desktools-v2/86 (command tree, declared configuration, contract tests)"
  - "fleet/internal/brief/main.go: follow-up desktools-v2/86 (the briefs verb's FlagSet)"
  - "fleet/internal/kube/kube.go: follow-up desktools-v2/86 (worker argument kept)"
  - "fleet/deploy/base/controller.yaml: follow-up desktools-v2/86 (controller argument and environment names kept)"
  - "fleet/README.md: follow-up desktools-v2/86 (quoted usage reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/86 (owned row flips to migrated)"
files:
    - fleet/cmd/fleet/main.go
    - fleet/cmd/fleet/init.go
    - fleet/internal/brief/main.go
    - fleet/deploy/base/fleet.env
    - fleet/cmd/fleet/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-86.json
    - docs/streams/desktools-v2/cli-migration.json
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLIInventory$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIInventory " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIInventory PASS; the row is routed to this brief with no duplicate route'
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd fleet && go test -count=1 -v ./cmd/fleet -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIHelpOffline PASS; root and verb help run under absent and malformed config with no config read, network call or database connection'
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd fleet && go test -count=1 -v ./cmd/fleet -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIConfigFlow PASS; every setting reaches the typed handler with the expected value and source, and no secret is accepted as a flag'
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd fleet && go test -count=1 -v ./cmd/fleet -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLILegacyForms PASS; every verb keeps its arguments and exit codes, `stop` and `stop --db` included, and an unknown verb exits 2 before any effect'
  - id: "5"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-86.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N the spec''s mutation count; plants: help after a config read, an undeclared config key binding, `stop` not sent, `stop --db` sent to the controller instead of the database; the command compares muhar''s last line itself, because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "6"
    class: host
    run: 'cd fleet && go vet ./... && go test -count=1 ./cmd/fleet/... ./internal/brief/...'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the existing process-1 and brief tests stay green'
  - id: "7"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/86 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIOwnerMigrated PASS; every row this brief owns is migrated'
  - id: "8"
    class: host
    run: 'statusgen --root . --consumers'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'output names no declared consumer routing disproved by the change'
---

# Brief 86 — Migrate the fleet command to Cobra and Viper

## Context

files:
- `fleet/cmd/fleet/main.go` — `fleet`; standalone Go module `fleet`; parser: hand-rolled argv dispatch over 13 verbs (controller, worker, briefs, codex, stop, resume, status, submit, approve, sendback, release, cancel, set).
- `fleet/cmd/fleet/init.go` — the controller's process-1 path, taken before any other parsing.
- `fleet/internal/brief/main.go` — the `briefs` verb's own Go FlagSet.
- `fleet/deploy/base/fleet.env` — the controller's settings, each an environment name.
- `fleet/cmd/fleet/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-86.json` (planned) — muhar mutation spec.
- `docs/streams/desktools-v2/cli-migration.json` — the owned row flips to migrated.

facts:
- `fleet` is a standalone module, so it uses Cobra and a command-local Viper directly under cli-contract.md §1–§2, not `tools/desk/internal/cli`.
- `fleet controller` run as process 1 re-runs itself as a child and reaps orphans. `fleet worker` refuses to run unless it is process 1. Both are started by pod specs with that one argument.
- `fleet stop --db` writes the stop straight to the database, for when the controller is down. It reads DATABASE_URL; the other owner verbs read FLEET_URL and OPERATOR_TOKEN.
- Exit codes: 2 for no verb or an unknown verb, 1 for a failed command. `worker` and `briefs` return their own.
- Secrets reach the process by environment only (OPERATOR_TOKEN, ATTEMPT_SECRET, MODEL_KEY, FORGE_TOKEN, DATABASE_URL). None is a flag today.

layering: Cobra parses and calls the existing controller, worker, briefs and owner handlers with typed values. Settings are declared keys bound to today's environment names. Limits, approval and the stop stay in the service, not in the command.
single-point-of-failure: `stop` reaching the service. TestCLILegacyForms covers `stop` and `stop --db`, and the mutation spec plants the loss of each.
design-fit:
  owner: the fleet module's command package
  contract: none — consumes cli-contract.md delivered by /15
  retires: [the os.Args dispatch and usage string in fleet/cmd/fleet/main.go, the FlagSet in fleet/internal/brief/main.go]
  weight: verbs +0; flags +0 except conventional help spellings; refusals +0
  why-add: nothing is added; the hand-rolled parser is replaced

## Ground rules

Feature branch and draft PR only. No cluster contact and no image push. Keep every verb,
argument, environment name and exit code. No secret becomes a flag, a printed default or part
of an error. A malformed optional setting must not stop `fleet stop`. A CLI library is not a
new authority source. Independent verification owns Evidence and lifecycle advancement.
Planned tests and files are deliverables, not claims that they already exist.

## Task

1. Write the golden precedence matrix BEFORE porting: every setting the controller and the owner's verbs read, with default, environment and explicit-empty cases.
2. Replace the dispatch with a Cobra tree of the same 13 verbs and move the `briefs` flags into it. Keep the process-1 paths of `controller` and `worker` working with the arguments the pod specs pass.
3. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any configuration read, network call or database connection.
4. Add TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms, using the fixture cases in cli-contract.md. Flip this brief's row to migrated only after they pass; then reconcile the usage quoted in `fleet/README.md`.

## Verify (implementation completion; not run by this authoring change)

## Pre-mortem

Help reads settings before printing: row 2. A secret turns into a flag or shows up in help or
an error: row 3. The pod arguments stop parsing, or the process-1 path runs after the parser:
rows 4 and 6. Stop stops working when an unrelated setting is malformed: rows 4 and 5. Only
imports change while the os.Args dispatch stays: row 7 and /17's source checks.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: model. Check that the pod specs start both process-1 roles unchanged, that `stop` and
`stop --db` depend on nothing they do not use, that no secret is a flag, and that the os.Args
dispatch is gone.
