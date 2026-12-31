---
brief: "assay:assay:desktools-v2:87"
title: "Port the fleet build, install and uninstall scripts"
why: >-
  An operator builds, installs and removes the fleet with three bash scripts that parse their
  own flags. They are maintained entrypoints, so they need an owner under the CLI contract. No
  existing child covers them without widening its scope, so this brief owns them.
wave: 4
depends: ["desktools-v2/16", "desktools-v2/86"]
unblocks: ["desktools-v2/17"]
effort: "M"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 1
id: "4db25a9f-f4c8-448b-bfcc-63815b563d76"
authored: "2026-12-24 with the change that adds fleet/ (routing its deploy scripts)"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/87)"
  - "fleet/deploy/build.sh, fleet/deploy/install.sh, fleet/deploy/uninstall.sh, fleet/deploy/lib.sh and fleet/README.md, read at authoring"
exec-tier: "strong"
exec-tier-why: >-
  The scripts act on whichever cluster kubectl points at and handle credentials. The refusals
  that keep them off the wrong cluster must survive the port, and a happy-path test cannot
  show that.
domain: "complicated"
consumers:
  - "fleet/deploy/build.sh: follow-up desktools-v2/87 (transparent adapter to the Go verb)"
  - "fleet/deploy/install.sh: follow-up desktools-v2/87 (transparent adapter to the Go verb)"
  - "fleet/deploy/uninstall.sh: follow-up desktools-v2/87 (transparent adapter to the Go verb)"
  - "fleet/deploy/codex-login.sh: follow-up desktools-v2/87 (transparent adapter to the Go verb)"
  - "fleet/cmd/fleet: follow-up desktools-v2/87 (image, install and uninstall verbs)"
  - "fleet/README.md: follow-up desktools-v2/87 (quoted usage reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/87 (owned rows flip to migrated)"
files:
    - fleet/deploy/build.sh
    - fleet/deploy/install.sh
    - fleet/deploy/uninstall.sh
    - fleet/deploy/codex-login.sh
    - fleet/deploy/lib.sh
    - fleet/cmd/fleet/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-87.json
    - docs/streams/desktools-v2/cli-migration.json
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLIInventory$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIInventory " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIInventory PASS; the rows are routed to this brief with no duplicate route'
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd fleet && go test -count=1 -v ./cmd/fleet -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIHelpOffline PASS; the three verbs'' help runs with no docker or kubectl call, prompt or credential read'
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd fleet && go test -count=1 -v ./cmd/fleet -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLIConfigFlow PASS; every option reaches the typed handler with the expected value and source, and no key skips the cluster choice or accepts a credential as a flag'
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd fleet && go test -count=1 -v ./cmd/fleet -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'TestCLILegacyForms PASS; every script form behaves as before; a mistyped cluster name, a missing terminal and a foreign namespace each stop with zero cluster writes, and data is kept unless `--delete-data` is given'
  - id: "5"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-87.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N the spec''s mutation count; plants: help after a kubectl call, the typed cluster name not compared, the namespace ownership check removed, data deleted without `--delete-data`; the command compares muhar''s last line itself, because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "6"
    class: host
    run: 'cd fleet && go vet ./... && go test -count=1 ./cmd/fleet/...'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the existing package stays green'
  - id: "7"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/87 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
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

# Brief 87 — Port the fleet build, install and uninstall scripts

## Context

files:
- `fleet/deploy/build.sh` — builds the container images; parser: bash manual flag loop, 5 flags. Target: the fleet command.
- `fleet/deploy/install.sh` — installs or updates the fleet in a cluster; parser: bash manual flag loop, 5 flags. Target: the fleet command.
- `fleet/deploy/uninstall.sh` — removes it; parser: bash manual flag loop, 2 flags. Target: the fleet command.
- `fleet/deploy/codex-login.sh` — signs in to Codex on the operator's own computer and puts the login into the fleet's pool; parser: bash manual flag loop, 4 flags. Target: the fleet command.
- `fleet/deploy/lib.sh` — the cluster choice and ownership checks that install and uninstall share.
- `fleet/cmd/fleet/cli_test.go` (planned) — created by /86; its three contract tests gain these verbs' cases.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-87.json` (planned) — muhar mutation spec.
- `docs/streams/desktools-v2/cli-migration.json` — the owned rows flip to migrated.

facts:
- Without `--context`, install and uninstall show the current cluster and go on only after the operator types its name. Without a terminal they refuse.
- Both refuse a namespace that exists and was not made by the installer, and change nothing.
- Credentials come from the environment, from files or from a prompt. They are never flags, never printed, and values already in the cluster are kept.
- Uninstall keeps the database volume and the secrets unless `--delete-data` is given.
- The test-cluster scripts under `fleet/deploy/test/` source `lib.sh` too, and stay bash.

layering: Cobra adds the three verbs to the tree /86 creates and passes typed options to handlers that run the same docker and kubectl steps. The cluster choice and ownership checks are domain checks in the handlers, not parser rules.
single-point-of-failure: the cluster choice. TestCLILegacyForms runs the handlers with a stand-in kubectl and counts writes, and the mutation spec plants the loss of each refusal.
design-fit:
  owner: the fleet command /86 migrates
  contract: none — consumes cli-contract.md delivered by /15
  retires: [the bash flag loops in build.sh, install.sh and uninstall.sh]
  weight: verbs +3 (replacing three script entrypoints); flags +0 except conventional help spellings; refusals +0
  why-add: three verbs in the command the operator already has; a separate binary would be one more thing to install

## Ground rules

Feature branch and draft PR only. Tests use a stand-in kubectl and docker; no cluster contact
and no image push. The scripts stay at their paths as transparent adapters. Keep every flag,
environment name, exit code and refusal. No configuration key, flag or environment variable
may skip the cluster choice or the ownership check. A CLI library is not a new authority
source. Independent verification owns Evidence and lifecycle advancement. Planned tests and
files are deliverables, not claims that they already exist.

## Task

1. Write the golden precedence matrix BEFORE porting, credential sources included.
2. Port the three scripts into verbs of `fleet` and reduce each script to a transparent adapter that execs its verb with the same arguments.
3. Root and nested `-h`, `--help` and `help <verb>` exit 0 before any docker or kubectl call, prompt, or credential read.
4. Add the verbs' cases to TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms, using the fixture cases in cli-contract.md. Flip the owned rows to migrated, with `migrated_to` naming the Go entrypoint, only after they pass; then reconcile the usage quoted in `fleet/README.md`.

## Verify (implementation completion; not run by this authoring change)

## Pre-mortem

The port acts on the current cluster without asking: rows 4 and 5. It adopts or deletes a
namespace it did not make: rows 4 and 5. A credential shows up in an argument list or in
output: row 3. Uninstall drops the database: rows 4 and 5. Only the wrapper changes while the
bash flag loop stays: row 7 and /17's source checks.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: model. Check that no path reaches a cluster write before the cluster choice and the
ownership check, that credentials never become arguments, that the scripts still work at their
paths, and that the bash flag loops are gone.
