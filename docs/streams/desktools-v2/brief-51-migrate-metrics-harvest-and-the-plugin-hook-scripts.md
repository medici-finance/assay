---
brief: "assay:assay:desktools-v2:51"
title: "Migrate metrics-harvest and the plugin hook scripts"
why: >-
  metrics-harvest and four plugin scripts (two session-start hooks, pdfingest,
  stamp-plugin-version) each parse their own input. Moving the scripts behind one Go command
  removes four shell parsers from the shipped bundle.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: "M"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 1
id: "c8a8a62a-7b39-4806-843f-2f928021f858"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/51)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/metrics-harvest: follow-up desktools-v2/51 (command tree, declared configuration, contract tests)"
  - "plugins/assay/hooks/inject-board-state.sh: follow-up desktools-v2/51 (command tree, declared configuration, contract tests)"
  - "plugins/assay/hooks/inject-resident-rules.sh: follow-up desktools-v2/51 (command tree, declared configuration, contract tests)"
  - "plugins/assay/scripts/pdfingest.sh: follow-up desktools-v2/51 (command tree, declared configuration, contract tests)"
  - "plugins/assay/scripts/stamp-plugin-version.sh: follow-up desktools-v2/51 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskplugin: follow-up desktools-v2/51 (new Go entrypoint and its registry row)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/iso9001-mapping.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/PARITY.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/SOURCES.yaml: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/resident-rules.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pdfingest/SKILL.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pdfingest/SETUP.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - ".github/workflows/release.yml: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "ci/staged-workflows/release.yml: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "ci/staged-workflows/release-on-merge.yml: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/distribution.md: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/release/check-spec-header-version.sh: follow-up desktools-v2/51 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/51 (owned rows flip to migrated)"
files:
    - plugins/assay/hooks/inject-board-state.sh
    - plugins/assay/hooks/inject-resident-rules.sh
    - plugins/assay/scripts/pdfingest.sh
    - plugins/assay/scripts/stamp-plugin-version.sh
    - tools/desk/cmd/deskplugin/cli_test.go
    - tools/metrics-harvest/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-51.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-plugin.md
    - tools/metrics-harvest/
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && { (cd tools/metrics-harvest && go test -count=1 -v . -run ''^TestCLIHelpOffline$''); (cd tools/desk && go test -count=1 -v ./cmd/deskplugin -run ''^TestCLIHelpOffline$''); } > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && { (cd tools/metrics-harvest && go test -count=1 -v . -run ''^TestCLIConfigFlow$''); (cd tools/desk && go test -count=1 -v ./cmd/deskplugin -run ''^TestCLIConfigFlow$''); } > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && { (cd tools/metrics-harvest && go test -count=1 -v . -run ''^TestCLILegacyForms$''); (cd tools/desk && go test -count=1 -v ./cmd/deskplugin -run ''^TestCLILegacyForms$''); } > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 2'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-51.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar''s last line itself (`n` is the spec''s mutation count), because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "5"
    class: host
    run: (cd tools/metrics-harvest && go test -count=1 ./...) && (cd tools/desk && go test -count=1 ./cmd/deskplugin/...)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "6"
    class: host
    tags: [flow]
    run: bash plugins/assay/scripts/stamp-plugin-version.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the scripts' existing offline suites pass against the adapters
  - id: "7"
    class: host
    run: (cd tools/metrics-harvest && GOOS=windows go vet .) && (cd tools/desk && GOOS=windows go vet ./cmd/deskplugin)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "8"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/51 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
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

# Brief 51 — Migrate metrics-harvest and the plugin hook scripts

## Context

files:
- `tools/metrics-harvest` — `metrics-harvest`; module tools/metrics-harvest; parser: Go flag: one FlagSet per verb with manual verb dispatch; 2027 LOC, ~0 verbs, ~6 flags at 3ad1ad83c871; release: module-local; no release or workflow build declaration.
- `plugins/assay/hooks/inject-board-state.sh` — `inject-board-state.sh`; module bash; parser: no arguments (wrapper); 35 lines at 3ad1ad83c871; release: plugin bundle (plugins/assay). Target: `tools/desk/cmd/deskplugin`.
- `plugins/assay/hooks/inject-resident-rules.sh` — `inject-resident-rules.sh`; module bash; parser: no arguments (wrapper); 23 lines at 3ad1ad83c871; release: plugin bundle (plugins/assay). Target: `tools/desk/cmd/deskplugin`.
- `plugins/assay/scripts/pdfingest.sh` — `pdfingest.sh`; module bash; parser: bash manual flag loop; 71 lines at 3ad1ad83c871; release: plugin bundle (plugins/assay). Target: `tools/desk/cmd/deskplugin`.
- `plugins/assay/scripts/stamp-plugin-version.sh` — `stamp-plugin-version.sh`; module bash; parser: bash manual flag loop; 299 lines at 3ad1ad83c871; release: plugin bundle (plugins/assay). Target: `tools/desk/cmd/deskplugin`.
- `tools/desk/cmd/deskplugin/cli_test.go` (planned), `tools/metrics-harvest/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-51.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-plugin.md` (planned).

facts:
- The two hooks must stay local-only, fast and silent on failure; when the Go command is absent the adapter exits 0 with no output, as the hooks do today on a missing tool.
- The new command lives at `tools/desk/cmd/deskplugin`.
- Contract: `docs/streams/desktools-v2/cli-contract.md` (from /15). Desk-module commands build on `tools/desk/internal/cli`; standalone modules use Cobra and Viper directly. Legacy consumers named in the registry are the files that mention each entrypoint most at 3ad1ad83c871 (up to six per row); re-enumerate every caller at pickup.
- A migrated script row names its Go entrypoint in `migrated_to`, and the script itself must name that entrypoint (it delegates); a new Go entrypoint gets its own registry row, owned by this brief, state migrated.

layering: Cobra constructs the command tree and passes validated typed options into the existing handlers; a fresh command-local Viper resolves only declared keys. Domain checks, custody and external effects keep their current owners.
design-fit:
  owner: each command's own package; domain owners unchanged
  contract: none — consumes cli-contract.md delivered by /15
  retires: [hand-rolled flag loops and usage strings, shell argument parsers in the ported scripts]
  weight: verbs +0 except Cobra's standard help; flags +0 except conventional help spellings; refusals +0
  why-add: upstream Cobra and Viper replace bespoke parsing; keep only the compatibility normalisation existing callers need

## Ground rules

Feature branch and draft PR only. No workflow dispatch, live infrastructure contact,
ready flip or merge. Preserve existing domain checks, custody decisions and exit codes; a
CLI library is not a new authority source. Independent verification owns Evidence and
lifecycle advancement. Proposed tests and files below are deliverables, not claims that
they already exist.

## Task

1. Build a Cobra command tree for `metrics-harvest`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Port each script's behaviour into its Go target (`plugins/assay/hooks/inject-board-state.sh` → `tools/desk/cmd/deskplugin`; `plugins/assay/hooks/inject-resident-rules.sh` → `tools/desk/cmd/deskplugin`; `plugins/assay/scripts/pdfingest.sh` → `tools/desk/cmd/deskplugin`; `plugins/assay/scripts/stamp-plugin-version.sh` → `tools/desk/cmd/deskplugin`). Reduce the script to a transparent adapter that execs the target with equivalent arguments, or retire it in the same change that removes every consumer. Add a registry row for any new Go entrypoint.
3. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
4. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
5. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
6. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
