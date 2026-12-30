---
brief: "assay:assay:desktools-v2:84"
title: "Migrate verifyctl to Cobra and Viper"
why: >-
  verifyctl, the in-cluster verification controller, is a new maintained entrypoint that parses
  its verbs and flags by hand. Every maintained command needs an owner under the CLI contract,
  and no existing child covers this one without widening its scope.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: "M"
gate: "human"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "yes"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 1
id: "ad7d75bd-8e30-48ff-871e-80ed4e93a700"
authored: "2026-12-25 by the change that adds verifyctl (routing its entrypoint)"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/brief-42-migrate-the-comms-verbs-to-cobra-and-viper.md"
  - "docs/streams/desktools-v2/cli-migration.json (row owned by desktools-v2/84)"
  - "verifyctl/cmd/verifyctl and verifyctl/deploy, read at authoring"
exec-tier: "strong"
exec-tier-why: >-
  The controller's flags name its signing key, its GitHub App key and the repositories it may
  read. A dropped or reordered value changes what it signs or reads, and a happy-path parser
  test cannot show that.
domain: "complicated"
consumers:
  - "verifyctl/cmd/verifyctl: follow-up desktools-v2/84 (command tree, declared configuration, contract tests)"
  - "verifyctl/deploy/tenant/controller.yaml: follow-up desktools-v2/84 (single-dash arguments keep working; no manifest edit)"
  - "verifyctl/deploy/app/controller-patch.yaml: follow-up desktools-v2/84 (single-dash arguments keep working; no manifest edit)"
  - "verifyctl/e2e/run.sh: follow-up desktools-v2/84 (every invocation kept)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/84 (owned row flips to migrated)"
gate-why: >-
  The controller reads its signing key and its GitHub App key from files that its flags name.
  Human sign-off confirms the key sources, the repository allowlist and the refusals are
  unchanged, and that no key appears in argv, help or errors.
decision-trigger: "spec"
files:
    - verifyctl/cmd/verifyctl
    - verifyctl/cmd/verifyctl/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-84.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-verifyctl.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/clicontract -run ''^TestCLIInventory$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIInventory " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIInventory PASS; the row is routed to this brief with no duplicate route
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd verifyctl && go test -count=1 -v ./cmd/verifyctl -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: root and nested help and version run under absent and malformed config with zero cluster, network or key-file reads
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd verifyctl && go test -count=1 -v ./cmd/verifyctl -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "4"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd verifyctl && go test -count=1 -v ./cmd/verifyctl -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the arguments in `verifyctl/deploy/tenant` and `verifyctl/deploy/app` parse unchanged, and an unknown flag or verb exits 2 before any effect
  - id: "5"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd verifyctl && go test -count=1 -v ./cmd/verifyctl -run ''^TestCLIAdmissionBoundary$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIAdmissionBoundary " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: refused inputs stay refused through Cobra and with the parser bypassed
  - id: "6"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-84.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N the spec''s mutation count; plants: help after a key-file read, the single-dash form dropped, the repository allowlist refusal removed; the command compares muhar''s last line itself, because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "7"
    class: host
    run: cd verifyctl && go test -count=1 ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every existing test in the module still passes
  - id: "8"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/84 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned row is migrated and its contract tests pass
---

# Brief 84 — Migrate verifyctl to Cobra and Viper

## Context

files:
- `verifyctl/cmd/verifyctl` — `verifyctl`; module verifyctl; parser: Go flag: one FlagSet per verb with manual verb dispatch; 688 LOC, 6 verbs, 50+ flags; release: container image only (`verifyctl/deploy/Dockerfile`).
- `verifyctl/cmd/verifyctl/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms, TestCLIAdmissionBoundary.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-84.json` (planned) — muhar mutation spec for the owned command.
- `docs/streams/desktools-v2/cli-migration.json` — the owned row flips to migrated.
- `changelog/cli-verifyctl.md` (planned).

facts:
- The verbs are `controller`, `preflight`, `plan`, `submit`, `state` and `import`. An unknown verb or a missing one exits 2; a handler error exits 1.
- The deployed Pods and the end-to-end test use the single-dash Go spelling (`-namespace=verify-checks`), so `GoFlagCompat` behavior is required, not optional.
- The controller's own admission policies let its Pod run only `verifyctl controller` with literal arguments, and its only environment variable is GODEBUG. The command declares no environment binding.
- Key files are named by flags (`-signing-key`, `-app-key`, `-source-token-file`, `-old-record-keys`). The flags carry paths; no key value is ever an argument.
- verifyctl is a separate module, so it uses Cobra and Viper directly, not the desk adapter. Contract: `docs/streams/desktools-v2/cli-contract.md` (from /15). Re-enumerate every caller at pickup.

layering: Cobra constructs the command tree and passes validated typed options into the existing handlers; a fresh command-local Viper resolves only declared keys. The controller, poller, publisher and token packages keep their own checks.
single-point-of-failure: the refusals that decide which repositories are read and which key signs — they stay in the poll, token and record packages, below the parser; TestCLIAdmissionBoundary drives a refused input through Cobra and straight into the package.
design-fit:
  owner: the verifyctl command package; domain owners unchanged
  contract: none — consumes cli-contract.md delivered by /15
  retires: [the hand-written verb dispatch and per-verb FlagSets in verifyctl/cmd/verifyctl]
  weight: verbs +0 except Cobra's standard help; flags +0 except conventional help spellings; refusals +0
  why-add: upstream Cobra and Viper replace bespoke parsing; keep only the compatibility normalisation existing callers need

## Human decision

At pickup, the implementer records the measured compatibility report: every legacy flag form
kept, every deliberate help change, and any configuration key that is bound for the first time.
The decision is whether that report preserves the existing refusals, key sources and exit
codes exactly. Approval covers only the listed changes; silence never authorises a weaker check.

Options:
1. **Approve the report** — the migration lands with exactly the listed compatibility changes.
2. **Reject or narrow** — the listed change is removed and the report is re-submitted.

Default if no answer: none — blocks until answered.

## Ground rules

Feature branch and draft PR only. No workflow dispatch, live infrastructure contact, ready
flip or merge. Preserve existing checks, key sources and exit codes; a CLI library is not a
new authority source. Do not loosen the admission policies in `verifyctl/deploy/admin` to fit
the parser. Independent verification owns Evidence and lifecycle advancement. Planned tests
and files are deliverables, not claims that they already exist.

## Task

1. Build a Cobra command tree for `verifyctl`: root and the six current verbs. Cobra/pflag does the parsing, argument validation and help. Remove the old parser in the same change; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any cluster, network or key-file read, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command.
3. Write the golden precedence matrix BEFORE porting: every flag and its default, with explicit-empty versus unset. Bind only declared flags and defaults; no environment binding, config search, remote config or global Viper.
4. Keep every form the consumers use: `-f=v`, `-f v`, `--f=v`, `--f v`, `--` termination, repeated flags and dash-leading values. Unknown flags and bad values exit 2 before any effect.
5. Prove the lower layer still holds: TestCLIAdmissionBoundary drives a repository outside the allowlist and a missing signing key through the Cobra tree AND straight into the package with the parser bypassed; both refuse.
6. Declare the four tests in the package, using the fixture cases in cli-contract.md. Flip the registry row to migrated only after they pass.

## Verify (implementation completion; not run by this authoring change)

## Pre-mortem

Help reads a key file or contacts the cluster before printing: row 2. A deployed Pod's
single-dash argument stops parsing and the controller does not start: rows 4 and 6. An empty
`-source-repos` is read as "all repositories" instead of none: rows 3 and 5. Only imports
change while the old parser stays: row 8 and /17's source checks.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: human. No refusal, key source or exit code may weaken; reject a report that lists one.
