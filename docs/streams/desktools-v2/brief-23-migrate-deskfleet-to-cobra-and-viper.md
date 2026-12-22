---
brief: "assay:assay:desktools-v2:23"
title: "Migrate deskfleet to Cobra and Viper"
why: >-
  deskfleet's verbs hand-dispatch FlagSets. Cobra gives each verb standard help and option
  forms while fleet output and exit codes stay the same.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: "M"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 2
id: "314a1bbe-f498-4396-9ada-bb0cbd377cce"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/23)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/deskfleet: follow-up desktools-v2/23 (command tree, declared configuration, contract tests)"
  - "plugins/assay/skills/install/SKILL.md: follow-up desktools-v2/23 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay.md: follow-up desktools-v2/23 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay-gitlab.md: follow-up desktools-v2/23 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/README.md: follow-up desktools-v2/23 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/internal/regression/MANIFEST.md: follow-up desktools-v2/23 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/23 (owned rows flip to migrated)"
---

# Brief 23 — Migrate deskfleet to Cobra and Viper

## Context

files:
- `tools/desk/cmd/deskfleet` — `deskfleet`; module tools/desk; parser: Go flag: one FlagSet per verb with manual verb dispatch; 1980 LOC, ~8 verbs, ~15 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskfleet/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-23.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-fleet.md` (planned).

facts:
- deskfleet reads fleet configuration; only declared keys bind through Viper.
- Contract: `docs/streams/desktools-v2/cli-contract.md` (from /15). Desk-module commands build on `tools/desk/internal/cli`; standalone modules use Cobra and Viper directly. Legacy consumers named in the registry are the files that mention each entrypoint most at 3ad1ad83c871 (up to six per row); re-enumerate every caller at pickup.

layering: Cobra constructs the command tree and passes validated typed options into the existing handlers; a fresh command-local Viper resolves only declared keys. Domain checks, custody and external effects keep their current owners.
design-fit:
  owner: each command's own package; domain owners unchanged
  contract: none — consumes cli-contract.md delivered by /15
  retires: [hand-rolled flag loops and usage strings]
  weight: verbs +0 except Cobra's standard help; flags +0 except conventional help spellings; refusals +0
  why-add: upstream Cobra and Viper replace bespoke parsing; keep only the compatibility normalisation existing callers need

## Ground rules

Feature branch and draft PR only. No workflow dispatch, live infrastructure contact,
ready flip or merge. Preserve existing domain checks, custody decisions and exit codes; a
CLI library is not a new authority source. Independent verification owns Evidence and
lifecycle advancement. Proposed tests and files below are deliverables, not claims that
they already exist.

## Task

1. Build a Cobra command tree for `deskfleet`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check +dereference | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | exit 0; TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads |
| 2 | check +flow | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | exit 0; TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value |
| 3 | check +flow | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | exit 0; TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented |
| 4 | check +mutation | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | exit 0 and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec's mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar's last line itself (`n` is the spec's mutation count), because muhar exits 0 when a mutation survives or cannot be applied |
| 5 | check | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | exit 0; every pre-existing test in the owned packages still passes |
| 6 | check | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | exit 0; the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here) |
| 7 | check +dereference | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | exit 0; TestCLIOwnerMigrated PASS; every row this brief owns is migrated, the registry validates and the contract tests pass in each migrated package |
| 8 | check | `bash tools/desk/internal/regression/check-floor.sh` | exit 0; every inherited floor seed still runs and passes |
| 9 | check | `o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392 > "$o" 2>&1 && grep -F -e 'summary: 3 corroborated, 0 disproved, 4 unchecked,' "$o" && test "$(grep -c -F -e '  CORROBORATED  tools/desk/cmd/deskfleet:' -e '  CORROBORATED  tools/desk/README.md:' -e '  CORROBORATED  docs/streams/desktools-v2/cli-migration.json:' "$o")" -eq 3` | exit 0; no declared consumer routing disproved by the change |

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->
### Independent verification — 2026-10-26 (run 1, source f2e232039, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main f2e232039c99455b0b9a7dacfe639f9f68b164d2, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#4555).

Delivery: the work landed in the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source.

Runner class: host, darwin-arm64, go1.27.2, statusgen v1.0.63. Every row is class check (none is check:ci), so no network-off sandbox applies and the rows ran on the host through `statusgen verifyrun`. The brief's risk answers are all "no" and no row carries a risk-bearing, live, mutating or end-to-end tag, so no row owes a fail-first witness. Row 4's harness mutates the owned source in place and restores it; the home was confirmed clean after the run.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-23.json` | pass exit=0 | sha256:5336c78b84d1 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:f4805e5aea45 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:da17a9e0b20a | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:f18a505d9ed3 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:2ec831d2fa39 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4555 run=bf50e3bd21fdcbdfa6cc07a228b4005e503cc8070139639bb1a7e5fe8fd8a687 source=f2e232039c99455b0b9a7dacfe639f9f68b164d2 brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Supplemental observations — diagnostics only, no acceptance credit for any row. The same commands re-run on the same source with their output kept, to name the key line behind each digest above.

| Probe | Command or check | Observed | Date | Runner |
|---|---|---|---|---|
| S1 | rows 1–3 test commands, output kept | --- PASS: TestCLIHelpOffline (2.86s); --- PASS: TestCLIConfigFlow (0.05s); --- PASS: TestCLILegacyForms (0.02s) | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S2 | row 4 command, output kept | exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S3 | row 5 command, output kept | exit 0; ok for the deskfleet package | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S4 | row 7 command, output kept | exit 0; --- PASS: TestCLIOwnerMigrated (3.75s) | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S5 | row 8 command, output kept | exit 0; last line "seed passes=26" | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S6 | row 9 command, output kept | exit 0; "no brief files in the diff against f2e232039c99… — nothing to corroborate": on merged main the default three-dot diff is empty, so this row is green without judging anything | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S7 | statusgen --root . --consumers --brief desktools-v2/23 pinned to the delivery merge (base its first parent) | exit 0; "summary: 7 corroborated, 0 disproved, 0 unchecked"; all seven declared consumers corroborated against the delivered snapshot | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| S8 | source read of the deskfleet package at the observed source | no import of the standard flag package and no FlagSet left in non-test source; parsing goes through the Cobra command tree in cli.go only | 2026-10-26 | assay-verifier-app[bot] (on-behalf-of human:ian) |

Row 9 as written is non-discriminating after merge (S6). It is not a risk-bearing row and its Expect (exit 0, nothing disproved) is met; S7 shows the consumer routing holds when judged against the delivery itself.

Risk-bearing values. The brief's risk answers are all "no", gate model, not irreversible, and no risk-classed path is touched. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command) found these literals:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:136 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), the 1–365 bound at provision.go:72 is unchanged, and the legacy-forms test pins the default to 7.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:90, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:252 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the replaced parser returned exitUsage on every parse error, and row 4's positive control (UsageExit changed to 3) is caught.

Verdict accounting: 9 required rows; 9 pass; 0 fail; 0 could-not-run. No risk-bearing row, so no fail-first witness is owed.

**VERIFY: PASS** — 9/9 rows; mutation harness 11/11 caught (supplemental).

### 2026-10-27 closure: BLOCKED (check-definition)

The verified closure was refused by the closure lint: Verify row 9 [consumer-delivery-range] names no immutable delivery snapshot (no pinned `--delivery` and first-parent `--base`), so it cannot be the basis of a closure. The row-status flip was reverted to `implemented`. Every other row's witness above stands. The amendment of row 9 is tracked in #4560; it follows the protected-amendment path. The supplemental probe earns no row credit.

**VERIFY: BLOCKED**: row 9, check-definition, #4560.
### Independent verification — 2026-10-29 (run 2, source 1304d40f5, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main 1304d40f5c32cae5136e87f6b1f0cbe5a008c72a, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#4915). The re-derived Verify table at this source has 9 rows, 0 author-added, every command and expect identical to the table run on 2026-10-26.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. The deskfleet command package and the owned mutation spec are byte-identical between the run-1 source f2e232039c99 and this source (empty diff).

Runner class: host, darwin-arm64, go1.27.2, statusgen v1.0.65. Every row is class check (none is check:ci), so no network-off sandbox applies and the rows ran on the host through `statusgen verifyrun`, with no forge token in its environment. The brief's risk answers are all "no" and no row carries a risk-bearing, live, mutating or end-to-end tag, so no row owes a fail-first witness. Row 4's harness mutates the owned source in place and restores it; the home was confirmed clean apart from this Evidence section after the run.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-23.json` | pass exit=0 | sha256:38e2e185ce0a | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:d155bf29cd3b | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:3fd60c1d77e5 | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:a8c8da40718e | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:ec256dd0157f | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4915 run=dd8d4a99806bf4bd1180db431a58fa457c892ebb7d08370f8f87701f23709c7f source=1304d40f5c32cae5136e87f6b1f0cbe5a008c72a brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source with their output kept, to name the key line behind each digest above. Observed on 2026-10-29 by the same verifier run as the witness above, at source 1304d40f5c32.

- S1 — rows 1–3 test commands combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (4.75s); --- PASS: TestCLIConfigFlow (0.29s); --- PASS: TestCLILegacyForms (0.03s).
- S2 — row 4 command, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (11 entries in its mutations list).
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (7.05s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command, output kept, re-run after the witness above was appended to this Evidence section: exit 0; "summary: 0 corroborated, 0 disproved, 7 unchecked": every declared consumer is unchanged since the merge-base, so the diff against main is no evidence about any of them and the row is green without judging anything.
- S7 — statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392: exit 0; "summary: 7 corroborated, 0 disproved, 0 unchecked"; all seven declared consumers corroborated against the delivered snapshot.

Row 9 as written is still non-discriminating after merge (S6), and its command is unchanged at this source: it names no immutable delivery snapshot (no pinned delivery commit and first-parent base), which the consumer-delivery-range closure lint refuses as the basis of a verified closure ("new closures are blocking. No override."). The reviewed amendment tracked in #4560 has not landed and that issue is open. S7 shows the consumer routing holds when judged against the delivery itself, but a supplemental probe earns no row credit, so row 9 is held for the amendment and given no acceptance credit at closure.

Risk-bearing values. The brief's risk answers are all "no", gate model, not irreversible, and no risk-classed path is touched. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command) found these literals, at the same values and lines as run 1:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:136 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here, provision.go:88 at the first parent) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:90, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:252 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2 (main.go:128), and row 4's positive control (UsageExit changed to 3) is caught (S2).

Verdict accounting: 9 required rows; 8 pass with acceptance credit (rows 1–8); 0 fail; row 9 exits 0 but is held, with no acceptance credit, for the check-definition amendment in #4560. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, check-definition, #4560; rows 1–8 pass, mutation harness 11/11 caught (supplemental).

### Independent verification — 2026-11-06 (run 3, source bc078e917, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main bc078e9179c862dde02b367d35177f8ffdf1b421, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#5624). The re-derived Verify table at this source (`deskpathguard rederive`) has 9 rows, 0 author-added, every command and expect identical to the table run on 2026-10-26 and 2026-10-29.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. Since run 2 (source 1304d40f5c32) the deskfleet command package gained a push-token verb from later forge-gitlab work; its parsing is in the same Cobra tree and the owned contract and mutation rows below were re-run against it.

Runner class: host, darwin-arm64, go1.27.2, statusgen v1.0.75, git 2.56.0, normal HOME, KUBECONFIG=/dev/null, no forge token in the environment. Every row is class check (none is check:ci), so no network-off sandbox applies and the rows ran on the host through `statusgen verifyrun`. Row 4's harness mutates the owned source in place and restores it; after the run the only change in the home was this Evidence section.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-23.json` | pass exit=0 | sha256:473102fbf608 | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:830602216cb9 | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:a6de751c22f4 | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:511946f753b5 | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:aa21a4eea11a | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5624 run=8d4ab32d44b9982bf621fa761d659695b6258a4b01b26113c97202989400a6ce source=bc078e9179c862dde02b367d35177f8ffdf1b421 brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source with their output kept, to name the key line behind each digest above. Observed on 2026-11-06 by the same verifier run as the witness above, at source bc078e9179c8.

- S1 — rows 1–3 test commands combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (3.44s); --- PASS: TestCLIConfigFlow (0.09s); --- PASS: TestCLILegacyForms (0.02s).
- S2 — row 4 command, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (11 entries in its mutations list).
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (7.14s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command, output kept, re-run after the witness above was appended: exit 0; "summary: 0 corroborated, 0 disproved, 7 unchecked": the default base is HEAD on merged main, so the diff is empty and the row is green without judging any consumer.
- S7 — statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392: exit 0; "summary: 7 corroborated, 0 disproved, 0 unchecked"; all seven declared consumers corroborated against the delivered snapshot.
- S8 — statusgen --root . --lint, lines naming this brief: a NOTICE for row 9 [consumer-delivery-range], "consumer command has no explicit --base (the default becomes HEAD on merged main)"; this rule refuses a verified closure. NOTICEs for rows 1–3 [gotest-run-vacuous] do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1.
- S9 — statusgen verifyrun --fail-first --base 90da708cb3a1 --dry-run --rows 6: exit 0; "no risk-bearing row among the selected rows"; dry run, nothing written.

Row 9 as written is still non-discriminating after merge (S6), and its command is unchanged at this source: it names no immutable delivery snapshot (no pinned delivery commit and first-parent base), so the consumer-delivery-range closure lint refuses it as the basis of a verified closure. The reviewed amendment tracked in medici-finance/assay#4560 has not landed and that issue is open. S7 shows the consumer routing holds when judged against the delivery itself, but a supplemental probe earns no row credit, so row 9 gets no acceptance credit until the amendment lands and a fresh dispatch runs it.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only), so no row owes a fail-first witness; S9 shows the tool selects none.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command, 90da708cb3a1..3f15da841717) found these literals: the pat-expiry-days default, the 1–365 bound (moved, literals unchanged) and the exit codes. Line numbers below are at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:145 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:261 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2, and row 4's positive control is caught (S2).

Verdict accounting: 9 required rows; 8 pass with acceptance credit (rows 1–8); 0 fail; row 9 exits 0 but gets no acceptance credit until the check-definition amendment in medici-finance/assay#4560 lands. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, check-definition, medici-finance/assay#4560; rows 1–8 pass, mutation harness 11/11 caught (supplemental).
### Independent verification — 2026-11-10 (run 4, source 612750a12, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main 612750a12406f19a96a83e6ea7687d794f772f9f, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#6015), checked again after the witness was saved and the brief restored. The re-derived Verify table at this source (`deskpathguard rederive`) has 9 rows, 0 author-added; row 4's command is the reviewed form that compares muhar's last line against the spec's mutation count, and every other command and expect is the table run on 2026-11-06.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. Since run 3 (source bc078e9179c8) the deskfleet command package and the owned mutation spec are unchanged; only the muhar harness changed, and row 4 ran against it.

Runner class: host, darwin-arm64, go1.27.3, statusgen v1.0.81, git 2.56.0, normal HOME, KUBECONFIG=/dev/null, TMPDIR under the resolved private tmp, no forge credential variable set. Every row is class check (none is check:ci), so no network-off sandbox or container bracket applies and the rows ran on the host through `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`. The tool's Runner cells note that its read recorder is Linux-only and could not check reads on darwin. Row 4's harness mutates the owned source in place and restores it; after the run the only change in the home was the appended witness, which was saved and then reverted.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:78966c0df7d0 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:c3ed513a4da4 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:71a0734d92f7 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:f6b33e22d043 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:938a538575ae | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6015 run=92294a7fcdc8eeb3d8e805d5f27718c5786bb5ef6da841d99957ff5b22dc6f48 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source after the witness run with their output kept, to name the key line behind each digest above. Observed on 2026-11-10 by the same verifier run, at source 612750a12406.

- S1 — rows 1–3 test commands combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (3.02s); --- PASS: TestCLIConfigFlow (0.06s); --- PASS: TestCLILegacyForms (0.02s).
- S2 — row 4's muhar run, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (jq reads 11 entries in its mutations list).
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (6.69s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command, output kept: exit 0; "consumers: no brief files in the diff against 612750a12406… — nothing to corroborate": the default base is HEAD on merged main, so the diff is empty and the row is green without judging any consumer.
- S7 — statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392: exit 0; "summary: 7 corroborated, 0 disproved, 0 unchecked"; all seven declared consumers corroborated against the delivered snapshot.
- S8 — statusgen --root . --lint, lines naming this brief: a NOTICE for row 9 [consumer-delivery-range], "consumer command has no explicit --base (the default becomes HEAD on merged main)"; this rule refuses a verified closure. NOTICEs for rows 1–3 [gotest-run-vacuous] do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1.
- S9 — source read of the deskfleet package's non-test Go files: no import of the standard flag package and no FlagSet; command parsing goes through the Cobra tree in cli.go and pushcli.go.

Row 9 as written is still non-discriminating after merge (S6), and its command is unchanged at this source: it names no immutable delivery snapshot (no pinned delivery commit and first-parent base), so the consumer-delivery-range closure lint refuses it as the basis of a verified closure (S8). The reviewed amendment tracked in medici-finance/assay#4560 has not landed and that issue is open. S7 shows the consumer routing holds when judged against the delivery itself, but a supplemental probe earns no row credit, so row 9 gets no acceptance credit until the amendment lands and a fresh dispatch runs it.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only), so no row owes a fail-first witness.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command, 90da708cb3a1..3f15da841717) found these literals: the pat-expiry-days default, the 1–365 bound (moved, literals unchanged) and the exit codes. Line numbers below are at the observed source and match run 3, since the package is unchanged:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:145 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:261 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2, and row 4's positive control is caught (S2).

Verdict accounting: 9 required rows; 8 pass with acceptance credit (rows 1–8); 0 fail; 0 could-not-run; row 9 exits 0 but gets no acceptance credit until the check-definition amendment in medici-finance/assay#4560 lands. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, check-definition, medici-finance/assay#4560; rows 1–8 pass, mutation harness 11/11 caught.

### Independent verification — 2026-11-13 (run 5, source 570cc3149, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main 570cc3149c2982273060e8934901562951dfa866, the commit the dispatch packet named, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#6350, run a8202ee562d4) before any row and again before the credited attempt. The re-derived Verify table at this source (`deskpathguard rederive`) has 9 rows, 0 author-added, every command and expect identical to the table run on 2026-11-10.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. Since run 4 (source 612750a12406) the deskfleet command package changed through later fleet-label work: the labels verb gained `--roles` and `--check`, both declared in the same Cobra command spec, and its label table is now built from the roster roles. The owned mutation spec is unchanged; the muhar harness changed. Every row below ran against the current package.

Runner class: host, darwin-arm64, go1.27.4, statusgen v1.0.83, git 2.56.1, KUBECONFIG=/dev/null, no forge credential variable set. Every row is class check (none is check:ci), so no network-off sandbox or container bracket applies and the rows ran on the host through `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`. The tool's Runner cells note that its read recorder is Linux-only and could not check reads on darwin. Row 4's harness mutates the owned source in place and restores it.

Attempts. Attempt 1 (2026-11-13T02:11:25Z to 02:13:14Z, 9 rows) is discarded as an environment fault: rows 1–7 and 9 passed, and row 8 exited 1 because one inherited floor seed in the deskdispatch package (the decision-gate credential test, go-binary case) resolves an installed desk-tools decision helper found on the host PATH ahead of the fake it plants, so the fake never runs. That test is not part of this brief's delivery; the fault is tracked as medici-finance/assay#6279. A diagnostic re-run of that test alone with no decision helper on the PATH passed both cases. Attempt 2 (02:15:37Z to 02:17:24Z, 9 rows) is the credited one: the same host and the same commands, with the PATH changed only to drop the directories that hold an installed decision helper; statusgen and every other installed desk tool stayed reachable. The table below is the tool's own in-home write from attempt 2, copied byte for byte, after which the brief was restored and the home left clean.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:2ace3c3aeccd | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:45eeb4169ca1 | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:d92700ba3bd2 | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:027d922ebdc9 | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:60b15c35a005 | 2026-11-13 | assay-verifier-app[bot] @ 570cc3149c29 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6350 run=a8202ee562d439de6a55a378b551bae89ab76eb76cda83d1844fb4a60012bd54 source=570cc3149c2982273060e8934901562951dfa866 brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source after the credited attempt, in the attempt-2 environment, with their output kept to name the key line behind each digest above. Observed on 2026-11-13 by the same verifier run, at source 570cc3149c29.

- S1 — rows 1–3 test commands combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (2.22s); --- PASS: TestCLIConfigFlow (0.04s); --- PASS: TestCLILegacyForms (0.01s).
- S2 — row 4's muhar run, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (jq reads 11 entries in its mutations list).
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (3.96s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command, output kept: exit 0; "consumers: no brief files in the diff against 570cc3149c29… — nothing to corroborate": the default base is HEAD on merged main, so the diff is empty and the row is green without judging any consumer.
- S7 — statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392: exit 0; "summary: 7 corroborated, 0 disproved, 0 unchecked"; all seven declared consumers corroborated against the delivered snapshot.
- S8 — statusgen --root . --lint, lines naming this brief: a NOTICE for row 9 [consumer-delivery-range], "consumer command has no explicit --base (the default becomes HEAD on merged main)"; this rule refuses a verified closure. NOTICEs for rows 1–3 [gotest-run-vacuous] do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1.
- S9 — source read of the deskfleet package's non-test Go files: no import of the standard flag package and no FlagSet; the new labels flags are declared keys in the Cobra command spec in cli.go.

Row 9 as written is still non-discriminating after merge (S6), and its command is unchanged at this source: it names no immutable delivery snapshot (no pinned delivery commit and first-parent base), so the consumer-delivery-range closure lint refuses it as the basis of a verified closure (S8). The reviewed amendment tracked in medici-finance/assay#4560 has not landed and that issue is open (read 2026-11-13). S7 shows the consumer routing holds when judged against the delivery itself, but a supplemental probe earns no row credit, so row 9 gets no acceptance credit until the amendment lands and a fresh dispatch runs it.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only), so no row owes a fail-first witness.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command, 90da708cb3a1..3f15da841717) found these literals: the pat-expiry-days default, the 1–365 bound (moved, literals unchanged) and the exit codes. The later labels change adds two flags with no numeric default and documents exit 6 for `--check`, outside this brief's delivery. Line numbers below are at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:156 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:274 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2, and row 4's positive control is caught (S2).

Verdict accounting: 9 required rows; 8 pass with acceptance credit (rows 1–8, attempt 2); 0 fail; 0 could-not-run; row 9 exits 0 but gets no acceptance credit until the check-definition amendment in medici-finance/assay#4560 lands. Attempt 1's row 8 exit is an environment fault (medici-finance/assay#6279), not a deliverable defect. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, check-definition, medici-finance/assay#4560; rows 1–8 pass, mutation harness 11/11 caught.

### Independent verification — 2026-11-18 (run 6, source c5df2f7f0, container-netns bracket)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main c5df2f7f09bb355c9fcd4aad94994a781112c191, the commit the dispatch packet named, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#7051, run 6b3cfb2cf662) before any row. The re-derived Verify table at this source (`deskpathguard rederive`) has 9 rows, 0 author-added, base c5df2f7f09bb, every command and expect identical to the table run on 2026-11-13.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. Since run 5 (source 570cc3149c29) the deskfleet command package changed only in its forge client (an over-cap response body is now refused rather than read truncated, with one added mutation in the package's own mutation list and a test); the CLI parsing, the owned mutation spec and the registry rows are unchanged. The muhar harness and two regression floor tests changed, and rows 4 and 8 ran against them.

Runner class: every row ran inside one closed container-netns admission bracket, per this dispatch's lane: host `statusgen verifyrun --open-bracket` (v1.0.87, with `--module-cache` on a new empty directory outside the home), then `statusgen verifyrun --sandbox=container-netns` in a `--network none --read-only` container of the release-pinned verify-runner image v1.0.87 (sha256:c67baa7a3c8b, linux/arm64), with the module cache read-only, GOPROXY=off, GOTOOLCHAIN=local, the verifier Git environment, KUBECONFIG=/dev/null and no forge credential, then host `statusgen verifyrun --close-bracket`. The home was mounted at its host path, writable because row 4's harness mutates the owned source in place and restores it, and the git common dir was mounted read-only at its host path. The container step refuses if the rows change the tree; the close step re-admitted the run with the same tree digest, and the home was clean after it. `statusgen verifyrun --bracket-digest` on the witness file: verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1. The block below is the closed witness file's bytes.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 sandbox=container-netns | sha256:e14ac8b571c3 | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 sandbox=container-netns | sha256:fe93723e711e | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:99679ab70faa | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:403ef7d1be48 | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 sandbox=container-netns | sha256:297d1da14cbe | 2026-11-18 | assay-verifier-app[bot] @ c5df2f7f09bb (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:7c7e183bae944b0f117d30fa67dcb4c314e684db1bf5f58d432e001ea5a208ec
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7051 run=6b3cfb2cf66269d35ded784ec9ee3765a579c99683fd5ffcf9add095759212aa source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6b3cfb2cf66269d35ded784ec9ee3765a579c99683fd5ffcf9add095759212aa source=c5df2f7f09bb355c9fcd4aad94994a781112c191 tree=sha256:7c7e183bae944b0f117d30fa67dcb4c314e684db1bf5f58d432e001ea5a208ec witness=sha256:ab9bbe27c644c4d6e739649e391774d5c63fe39c3779531909c2a565a3f71dbb opened=2026-11-18T20:22:12Z closed=2026-11-18T20:28:58Z before=receipt after=check-verifier

Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run after the bracket closed, in the same image with the same network-off flags and mounts, with their output kept to name the key line behind each digest above. Observed on 2026-11-18 (20:29:28Z to 20:33:44Z) by the same verifier run, at source c5df2f7f09bb; the home was clean afterwards.

- S1 — rows 1–3 test names combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (7.57s); --- PASS: TestCLIConfigFlow (0.05s); --- PASS: TestCLILegacyForms (0.02s).
- S2 — row 4's muhar run, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (jq reads 11 entries in its mutations list).
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (8.17s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command, output kept: exit 0; "consumers: no brief files in the diff against c5df2f7f09bb… — nothing to corroborate": the default base is HEAD on merged main, so the diff is empty and the row is green without judging any consumer.
- S7 — statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392: exit 0; "summary: 7 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing"; all seven declared consumers corroborated against the delivered snapshot.
- S8 — host statusgen --root . --lint, lines naming this brief: a NOTICE for row 9 [consumer-delivery-range], "consumer command has no explicit --base (the default becomes HEAD on merged main)"; this rule refuses a verified closure. NOTICEs for rows 1–3 [gotest-run-vacuous] do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1.
- S9 — source read of the deskfleet package's non-test Go files: no import of the standard flag package and no FlagSet; command parsing goes through the Cobra command specs in cli.go and pushcli.go.

Row 9 as written is still non-discriminating after merge (S6), and its command is unchanged at this source: it names no immutable delivery snapshot (no pinned delivery commit and first-parent base), so the consumer-delivery-range closure lint refuses it as the basis of a verified closure (S8). The reviewed amendment tracked in medici-finance/assay#4560 has not landed and that issue is open (read 2026-11-18). S7 shows the consumer routing holds when judged against the delivery itself, but a supplemental probe earns no row credit, so row 9 gets no acceptance credit until the amendment lands and a fresh dispatch runs it.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only), so no row owes a fail-first witness.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command, 90da708cb3a1..3f15da841717) found these literals: the pat-expiry-days default, the 1–365 bound (moved, literals unchanged) and the exit codes. The later client change keeps maxResponseBytes = 4 << 20 unchanged and is outside this brief's delivery. Line numbers below are at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:156 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here, provision.go:88 at the first parent) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:274 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2 (main.go:128), and row 4's positive control is caught (S2).

Verdict accounting: one attempt (rows 1–9, 2026-11-18T20:22:12Z to 20:28:58Z); 9 required rows; 8 pass with acceptance credit (rows 1–8); 0 fail; 0 could-not-run; row 9 exits 0 but gets no acceptance credit until the check-definition amendment in medici-finance/assay#4560 lands. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, check-definition, medici-finance/assay#4560; rows 1–8 pass in the container-netns bracket, mutation harness 11/11 caught.

### Independent verification — 2026-11-22 (run 7, source e4acd02ff, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main e4acd02ff3eb2724940ece59d38b1f646f9dee9f, the commit the dispatch packet named, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#7459, run 10fe69fbd7ba; exit 0, capability verifier-attestation=checked-clean, tool v1.0.91) before any row. The re-derived Verify table at this source (`deskpathguard rederive`, exit 0) has 9 rows, 0 author-added, base e4acd02ff3eb, every command and expect identical to the table run on 2026-11-18.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. Since run 6 (source c5df2f7f09bb) the deskfleet command package and the owned mutation spec are unchanged (git diff c5df2f7f09bb..e4acd02ff3eb over both is empty), the registry gained rows owned by other briefs only, and the muhar harness changed in its tests only. The statusgen consumers change ordered by the driver ruling on medici-finance/assay#4560 shipped as medici-finance/assay#7208 (merge 8c43883d2fe93e66384a469c218dd10b5a581f5c, 2026-11-19), and `git merge-base --is-ancestor 8c43883d2f e4acd02ff3eb` exits 0: it is in this source.

Runner class: host, darwin-arm64, go1.27.4, statusgen v1.0.91, git 2.56.1, KUBECONFIG=/dev/null, the verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), TMPDIR and GOCACHE on a new directory outside the home, no forge credential variable set. Every row is class check (none is check:ci), so the container bracket selection is empty and the host selection is the whole table: the rows ran through `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`. The tool's Runner cells note that its read recorder is Linux-only and could not check reads on darwin. Row 4's harness mutates the owned source in place and restores it.

Attempts. One attempt (2026-11-22T19:50:15Z to 19:52:30Z, 9 rows); its credit is unchecked, because no --credit audit was run for this host witness. The PATH was the dispatch environment's, unchanged (run 5's PATH adjustment for medici-finance/assay#6279 was not used, and row 8 passed). The table below is the tool's own in-home write, unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:1501efa98c90 | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:d61cb4fce451 | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:491dbcbb381d | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:decc20af8b76 | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:9a743af18bc1 | 2026-11-22 | assay-verifier-app[bot] @ e4acd02ff3eb (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7459 run=10fe69fbd7bac6c4d54e87bbbc95ff92b2b10bfdd9f76ce5e5905d2104bbdb02 source=e4acd02ff3eb2724940ece59d38b1f646f9dee9f brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

`statusgen verifyrun --check` on the brief after the write: exit 0; "9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit". After this entry's prose was written, `deskdispatch --check-verifier` re-ran at 2026-11-22T19:57:38Z: exit 0, Binding Run 10fe69fbd7ba, Source e4acd02ff3eb, the same binding as the attestation line above.

Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source after the credited attempt, in the same environment, with their output kept to name the key line behind each digest above. Observed on 2026-11-22 (19:52:55Z to 19:55:42Z) by the same verifier run, at source e4acd02ff3eb, with this entry's witness table already in the brief.

- S1 — rows 1–3 test names combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (2.38s) with its nine subtests, among them the malformed-config and effect-counters cases; --- PASS: TestCLIConfigFlow (0.04s), precedence and env-is-not-a-source included; --- PASS: TestCLILegacyForms (0.01s), consumer-forms, paths and refusals-before-effects included.
- S2 — row 4's muhar run, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (jq reads 11 entries in its mutations list).
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (4.12s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command, output kept: exit 0; "consumers corroboration — base e4acd02ff3eb… (committed diff + uncommitted working tree), 1 brief(s)"; "summary: 0 corroborated, 0 disproved, 7 unchecked", each entry "unchanged since the merge-base". This re-run saw the uncommitted Evidence edit, so the brief itself was in the diff; it shows that at the default base the row judges nothing about this brief's delivery, and it is not a replay of the credited row's tree state.
- S7 — statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392: exit 0; "summary: 3 corroborated, 0 disproved, 4 unchecked, 0 brief(s) claiming nothing". Corroborated: the deskfleet command directory, tools/desk/README.md and the cli-migration registry. Unchecked under the #7208 rule ("self-route to this brief, but the diff touches none of" the site): plugins/assay/skills/install/SKILL.md, docs/adopting-assay.md, docs/adopting-assay-gitlab.md and tools/desk/internal/regression/MANIFEST.md. The tool also prints "PRODUCER-DELIVERY: COULD-NOT-CHECK". This probe is not evidence that consumer routing holds, and it earns no row credit.
- S8 — host statusgen --root . --lint (exit 1, "LINT: FAIL 3 problem(s)"; none of the three PROBLEMs names this brief): lines naming this brief are a NOTICE for row 9 [consumer-delivery-range], "consumer command has no explicit --base (the default becomes HEAD on merged main)", and NOTICEs for rows 1–3 [gotest-run-vacuous] that do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1.
- S9 — source read of the deskfleet package's non-test Go files: no import of the standard flag package and no FlagSet.

Row 9. Its command is unchanged at this source and still names no immutable delivery snapshot, so it does not judge this brief's delivery (S6) and the consumer-delivery-range closure lint refuses it as the basis of a verified closure (S8). The driver ruling https://github.com/medici-finance/assay/issues/4560#issuecomment-7012397400 (option a) ordered the statusgen consumers change first; that change has landed as medici-finance/assay#7208 and is in this source. The next act is the row 9 Command-only amendment on medici-finance/assay#4560: pin --brief, --delivery and its first-parent --base, shown to fail at an unrelated delivery and at the pre-delivery base, as that ruling sets out. medici-finance/assay#4560 is open (read 2026-11-22). Under #7208 the pinned form reports 4 of the 7 declared consumers unchecked against this delivery (S7); how the amended row's Expect reads those counts belongs to that amendment. Row 9 gets no acceptance credit until the amendment lands and a fresh dispatch runs it.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only), so no row owes a fail-first witness.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (cli.go, main.go, provision.go, labels.go, avatars.go of the deskfleet command, 90da708cb3a1..3f15da841717) found these literals: the pat-expiry-days default, the 1–365 bound (moved, literals unchanged) and the exit codes. maxResponseBytes = 4 << 20 at client.go:29 is outside this brief's delivery. The package is unchanged since run 6, and each line below was re-read at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:156 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:274 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2 (main.go:128), and row 4's positive control is caught (S2).

Verdict accounting: one attempt (rows 1–9, 2026-11-22T19:50:15Z to 19:52:30Z); 9 required rows; 8 pass with acceptance credit (rows 1–8); 0 fail; 0 could-not-run; row 9 exits 0 but gets no acceptance credit until the check-definition amendment on medici-finance/assay#4560 lands. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, check-definition, medici-finance/assay#4560; rows 1–8 pass on the host, mutation harness 11/11 caught.

### Independent verification — 2026-12-05 (run 8, source 9354d68a5, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main 9354d68a5d0cb8e26811f9d399d1569fce5c2370, the commit the dispatch packet named, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#8464, run 13bce851d131; exit 0, capability verifier-attestation=checked-clean, tool v1.0.98) before any row. The re-derived Verify table at this source has 9 rows, 0 author-added; it is the table as amended by medici-finance/assay#7477 (merge 43521552dac0f41a0bf973f96e58a59d971e38d9, 2026-11-22, an ancestor of the observed source), which replaced row 9's Command with the pinned consumers form and left its Expect unchanged.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source. Since run 7 (source e4acd02ff3eb) the deskfleet command changed in two places: provision write-check fixes (the stderr writes now discard their results explicitly) and a refusal path that defaults the output directory through the checked cell-identity head and exits refused on a cell-identity home (#5877); the cli-migration registry gained rows; the owned mutation spec is unchanged.

Runner class: host, darwin-arm64, go1.27.4, statusgen v1.0.98, git 2.56.1, the dispatch environment's Go cache and module cache, TMPDIR on a new directory outside the home, no forge credential variable set. Every row is class check (none is check:ci), so the container bracket selection is empty and the host selection is the whole table: the rows ran through `statusgen verifyrun` with --fail-first and the delivering commit. The tool's Runner cells note that its read recorder is Linux-only and could not check reads on darwin. Row 4's harness mutates the owned source in place and restores it.

Attempts. One attempt (2026-12-05T03:01:03Z to 03:03:53Z, 9 rows); its credit is unchecked, because no --credit audit was run for this host witness. The table below is the tool's own in-home write, unchanged.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:f1af5ab0fac4 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:4378155c99f5 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:55d619c38ed8 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:729bc248a28f | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 9 | `o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392 > "$o" 2>&1 && grep -F -e 'summary: 3 corroborated, 0 disproved, 4 unchecked,' "$o" && test "$(grep -c -F -e '  CORROBORATED  tools/desk/cmd/deskfleet:' -e '  CORROBORATED  tools/desk/README.md:' -e '  CORROBORATED  docs/streams/desktools-v2/cli-migration.json:' "$o")" -eq 3` | pass exit=0 | sha256:17b6cb9e87bc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Verification-Attestation: medici-finance/assay#8464 run=13bce851d1311c6e2cc23c5fbe46e7769e11c2bb33cd3a1fe8fb8096deaca9bc source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

`statusgen verifyrun --check` on the brief after the write: exit 0; "9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit". After this entry's prose was written, `deskdispatch --check-verifier` re-ran at 2026-12-05T03:13:46Z: exit 0, Binding Run 13bce851d131, Source 9354d68a5d0c, the same binding as the attestation line above.

Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source after the credited attempt, in the same environment, with their output kept to name the key line behind each digest above. Observed on 2026-12-05 (03:09:29Z to 03:11:53Z) by the same verifier run, at source 9354d68a5d0c, with this entry's witness table already in the brief.

- S1 — rows 1–3 test names combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (2.96s); --- PASS: TestCLIConfigFlow (0.06s); --- PASS: TestCLILegacyForms (0.01s); ok for the deskfleet package.
- S2 — row 4's muhar run, output kept: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." — 11 equals the spec's mutation count (jq reads 11 entries in its mutations list), so no mutant survived.
- S3 — row 5 command, output kept: exit 0; ok for the deskfleet package.
- S4 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (5.38s).
- S5 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S6 — row 9 command (the amended pinned form), output kept: exit 0; "summary: 3 corroborated, 0 disproved, 4 unchecked, 0 brief(s) claiming nothing". Corroborated: the deskfleet command directory, the desk-tools README and the cli-migration registry. Unchecked: the install skill, the two adopting guides and the regression MANIFEST, each a self-route to this brief that the delivery diff does not touch. The tool prints "PRODUCER-DELIVERY: COULD-NOT-CHECK" and "UNCHECKED entries are NOT passes — each one's truth is the reviewer's call, stated in the brief's Verify Expect column (brief-rule 9)."
- S7 — host statusgen --root . --lint: exit 1, "LINT: FAIL 6 problem(s)", the known count on other briefs (medici-finance/assay#4823); none of the PROBLEMs names this brief. The lines naming this brief are NOTICEs for rows 1–3 [gotest-run-vacuous] that do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1. The row 9 [consumer-delivery-range] NOTICE of run 7 is gone with the pinned form.

Row 9. It exits 0 with its pinned assertion, but it gets no acceptance credit here, for two reasons. First, its Command was changed after delivery (medici-finance/assay#7477, version bump on a delivered brief) and no exact acceptance-transition v1 approval for this brief was found; the driver ruling https://github.com/medici-finance/assay/issues/4560#issuecomment-7012397400 (option a) set the amendment's shape, and the protected-paths acceptance-transition rule still needs its own approved payload before an amended row can be credited. The class is tracked on medici-finance/assay#7869. Second, the Expect ("exit 0; no declared consumer routing disproved by the change") does not state how the 4 UNCHECKED self-routes in S6 are read, which brief-rule 9 puts in the Expect column; that wording belongs to the same approved transition. The tools treat the record as ordinary (verifyrun --check counts 9 pass; lint names no PROBLEM here), so this hold is the verifier's reading, not a tool refusal. No prior run of this brief holds a credited PASS on row 9, so nothing regresses.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only). The tool recorded "no risk-bearing row in this table; every row is recorded not-selected at base", so no row owes a fail-first witness.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (90da708cb3a1..3f15da841717) found the pat-expiry-days default, the 1–365 bound and the exit codes; the changes since run 7 add no new literal of that kind. Each line below was re-read at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:157 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:278 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2 (main.go:128), and row 4's positive control is caught (S2).

Verdict accounting: one attempt (rows 1–9, 2026-12-05T03:01:03Z to 03:03:53Z); 9 required rows; 8 pass with acceptance credit (rows 1–8); 0 fail; 0 could-not-run; row 9 exits 0 but is held until an approved acceptance transition for the medici-finance/assay#7477 amendment is recorded. No deliverable defect was observed.

**VERIFY: BLOCKED** — row 9, human-action, medici-finance/assay#7869; rows 1–8 pass on the host, mutation harness 11/11 caught.

### Independent verification — 2026-12-06 (run 9, source acf60c2b8, host)

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main acf60c2b823d4bb08ac1299e8556ca5042e43b4c, the commit the dispatch packet named, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#8585, run 8d14f29d19e9; exit 0, capability verifier-attestation=checked-clean, tool v1.0.98) before any row. `deskpathguard rederive` exit 0: 9 rows, 0 author-added, base acf60c2b823d. The Verify table at this source is identical to the one run 8 graded; since run 8 (source 9354d68a5d0c) the deskfleet command, the clicontract package, the muhar harness, the regression floor and the cli-migration registry are unchanged (git diff over those paths is empty).

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3, 2026-10-26; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source, at brief version 1. The delivery did not edit this brief.

Amendments after delivery. A first-parent read of this brief's history, comparing the Verify section at the delivery merge with the section at the observed source, finds two changed rows and no other difference:

- Row 4 (mutation sweep): medici-finance/assay#5864 (commits e4c6eec9b18c and a0ce63a7635e, merge 3b0f97a4f47b, 2026-11-08) rewrote the Command (from the bare muhar invocation to the form that compares muhar's last line with the spec count) and appended a clause to the Expect. The brief's version stayed at 1.
- Row 9 (consumers check): medici-finance/assay#7477 (commit baa484c46c1b, merge 43521552dac0, 2026-11-22) replaced the Command with the pinned consumers form; the Expect is unchanged. The same commit bumped version 1 to 2 in one step.

Rows 1–3 and 5–8 equal their delivered definitions. The brief carries no acceptance-transition marker, and a forge search found no acceptance-transition approval naming this brief. The driver's ruling applies to both amended rows:

Ruling: https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206

Under it, row 9 (version bumped in one step) takes option a, one v2 approval for this brief, which has not been recorded. Row 4 (no version bump) takes option b, with medici-finance/assay#5864 treated as the re-baselining delivery. The tools do not credit either row mechanically. Two supplemental `statusgen verifyrun --acceptance-record … --rows 6 --dry-run` probes, run before the table, both refused before any row ran (exit 2) with "protected table: current Verify section differs from immutable delivery": one recorded the original delivery (base 3cbdef1c148e, the delivery parents' merge-base), and one recorded the merge of #5864 as the delivery (base 2144fce8d022, its parents' merge-base). The second refusal is because row 9 changed after #5864. So the re-baselining that option b sets out has no supported tool path while the row 9 change stands without its v2 approval. `statusgen verifyrun --check` and `deskpathguard rederive` do not flag either amendment, because the record carries no protected-table marker.

Runner class: host, darwin-arm64, go1.27.4, statusgen v1.0.98, git 2.56.1, KUBECONFIG=/dev/null, the verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), the dispatch environment's Go build and module caches, TMPDIR on a new directory outside the home, no forge credential variable set. Every row is class check (none is check:ci), so the container bracket selection is empty and the host selection is the whole table: the rows ran through `statusgen verifyrun --fail-first --delivering-commit 3f15da841717fa597b7473eb8c0efbbd46e594c3`. The tool's Runner cells note that its read recorder is Linux-only and could not check reads on darwin. Row 4's harness mutates the owned source in place and restores it; the home showed only the brief modified afterwards.

Attempts. One attempt (2026-12-06T03:53:58Z to 03:57:21Z, 9 rows); its credit is unchecked, because no --credit audit was run for this host witness. The table below is the tool's own in-home write, unchanged.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:8fbdde60c555 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 | sha256:6ea2a72e8503 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:b38962b69054 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:79075487229c | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 9 | `o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392 > "$o" 2>&1 && grep -F -e 'summary: 3 corroborated, 0 disproved, 4 unchecked,' "$o" && test "$(grep -c -F -e '  CORROBORATED  tools/desk/cmd/deskfleet:' -e '  CORROBORATED  tools/desk/README.md:' -e '  CORROBORATED  docs/streams/desktools-v2/cli-migration.json:' "$o")" -eq 3` | pass exit=0 | sha256:17b6cb9e87bc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
Verification-Attestation: medici-finance/assay#8585 run=8d14f29d19e9d3be354909a4146e8944037d07d151a03b7157178562461c9e2b source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

`statusgen verifyrun --check` on the brief after the write: exit 0; "9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit". The check reads the current table only, so it does not see the two amendments above.

Supplemental observations — diagnostics only, no acceptance credit for any row, and not Evidence rows. The same commands re-run on the same source after the credited attempt, in the same environment, with their output kept to name the key line behind each digest above. Observed on 2026-12-06 (03:57:37Z to 04:00:17Z) by the same verifier run, at source acf60c2b823d, with this entry's witness table already in the brief.

- S1 — rows 1–3 test names combined in one run, output kept: exit 0; --- PASS: TestCLIHelpOffline (3.49s); --- PASS: TestCLIConfigFlow (0.06s); --- PASS: TestCLILegacyForms (0.02s); ok for the deskfleet package.
- S2 — the muhar run with output kept, which is also the delivered row 4 command form (before #5864): exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." The spec's mutation count is 11 (jq reads 11 entries in its mutations list), so no mutant survived.
- S3 — row 7 command, output kept: exit 0; --- PASS: TestCLIOwnerMigrated (8.57s).
- S4 — row 8 command, output kept: exit 0; last line "seed passes=26".
- S5 — row 9 command (the pinned form from #7477), output kept: exit 0; "summary: 3 corroborated, 0 disproved, 4 unchecked, 0 brief(s) claiming nothing". Corroborated: the deskfleet command directory, the desk-tools README and the cli-migration registry. Unchecked: the install skill, the two adopting guides and the regression MANIFEST. Each is a self-route to this brief that the delivery diff does not touch. The tool prints "PRODUCER-DELIVERY: COULD-NOT-CHECK".
- S6 — source read of the deskfleet package's non-test Go files: no import of the standard flag package.
- S7 — host statusgen --root . --lint, run without --acceptance-forge: exit 1, "LINT: FAIL 6 problem(s)". All six are on other briefs, each "could-not-check human authority: --acceptance-forge is required", and none names this brief. The lines naming this brief are NOTICEs for rows 1–3 [gotest-run-vacuous]. They do not fit the commands as written, which assert the PASS line with grep -c and test -eq 1.

Held rows. Rows 4 and 9 exit 0 as written, but neither gets acceptance credit. Both are held as deferred, human-action, on medici-finance/assay#7869.
- Row 4 needs the option b re-baselining to #5864 recorded in a form the protected-table evaluator accepts. The evaluator refuses that baseline today (see the probes above).
- Row 9 needs the option a v2 approval for the #7477 amendment, which binds the row 9 Command change. The amended Expect also does not say how the 4 unchecked self-routes in S5 are read, and brief-rule 9 puts that in the Expect column.

Superseded credit. Under the ruling, this held record supersedes the row 4 pass credit of runs 4 to 8 (2026-11-10, 2026-11-13, 2026-11-18, 2026-11-22 and 2026-12-05). Each of those runs graded the #5864 table. Runs 1 to 3 graded the delivered row 4 before #5864 and are not affected. No earlier run credited row 9: runs 1 to 7 held it on its check definition, and run 8 held it on medici-finance/assay#7869. The deskfleet code is unchanged since run 8 and S2 is green, so this hold reflects no deliverable regression. It is an acceptance-record hold only.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible, and no row carries a risk-bearing, live, mutating or end-to-end tag (the tags are +dereference, +flow and +mutation only). The tool recorded "no risk-bearing row in this table; every row is recorded not-selected at base", so no row owes a fail-first witness.

Risk-bearing values. Enumeration over the delivery diff's non-test Go source (90da708cb3a1..3f15da841717) found the pat-expiry-days default, the 1–365 bound and the exit codes. The package is unchanged since run 8. Each line below was re-read at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:157 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept; the replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:278 — the brief requires exit codes preserved ("refusals +0"); the command's documented contract is "2 usage", the first parent declared the same exitUsage = 2 (main.go:128), and the positive control in row 4's harness is caught (S2).

Verdict accounting: one attempt (rows 1–9, 2026-12-06T03:53:58Z to 03:57:21Z); 9 required rows; 7 pass with acceptance credit (rows 1–3 and 5–8); 0 fail; 0 could-not-run. Rows 4 and 9 exit 0 but are held (deferred, human-action) until the transitions the ruling sets out are recorded in a form the tools credit. No deliverable defect was observed.

**VERIFY: BLOCKED** — rows 4 and 9, human-action, medici-finance/assay#7869; rows 1–3 and 5–8 pass on the host, mutation harness 11/11 caught.

### Independent verification — 2026-12-19 (run 10, source e7f2e0e08, container-netns bracket)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskfleet -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-23.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | fail exit=1 sandbox=container-netns | sha256:c08b988eebaa | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/deskfleet/...` | pass exit=0 sandbox=container-netns | sha256:a24361ee6d75 | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/deskfleet` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/23 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:c6f94fcb9d24 | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:dda8252d5699 | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/23 --delivery 3f15da841717fa597b7473eb8c0efbbd46e594c3 --base 90da708cb3a192d0fd32b7b85185c0c3fead5392 > "$o" 2>&1 && grep -F -e 'summary: 3 corroborated, 0 disproved, 4 unchecked,' "$o" && test "$(grep -c -F -e '  CORROBORATED  tools/desk/cmd/deskfleet:' -e '  CORROBORATED  tools/desk/README.md:' -e '  CORROBORATED  docs/streams/desktools-v2/cli-migration.json:' "$o")" -eq 3` | pass exit=0 sandbox=container-netns | sha256:17b6cb9e87bc | 2026-12-19 | assay-verifier-app[bot] @ e7f2e0e08fec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:0269545390fc0d7beaaa94c657433fa5c91e3ed86257f6fc325c5021a4e85f69
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9305 run=345be535a90417d4aa555fea67779ff2e5428a7f279246daeaf188962012fa8b source=e7f2e0e08fecf47bac2adaa047e18c2f67c6b48b brief=docs/streams/desktools-v2/brief-23-migrate-deskfleet-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=345be535a90417d4aa555fea67779ff2e5428a7f279246daeaf188962012fa8b source=e7f2e0e08fecf47bac2adaa047e18c2f67c6b48b tree=sha256:0269545390fc0d7beaaa94c657433fa5c91e3ed86257f6fc325c5021a4e85f69 witness=sha256:570b6c7ef0219207944b8ed34578fa25892e086966f12d28349fe8706cc72f83 opened=2026-12-19T00:50:26Z closed=2026-12-19T00:58:18Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; independent non-implementer, fresh context. Observed source: merged main e7f2e0e08fecf47bac2adaa047e18c2f67c6b48b, the commit the dispatch packet named, detached home admitted by `deskdispatch --check-verifier` (medici-finance/assay#9305, run 345be535a904; exit 0, capability verifier-attestation=checked-clean, tool v1.0.104) before any row. `deskpathguard rederive` exit 0: 9 rows, 0 author-added, base e7f2e0e08fec. The Verify table at this source is identical to the one run 9 graded; since run 9 (source acf60c2b823d) this brief changed only in its Evidence. Since run 9 the deskfleet command, the muhar harness and this brief's mutation spec are unchanged. What did change: the desk module's go.mod and go.sum, three regression-floor test files, a new mutation spec for desktools-v2/48 in the clicontract testdata, and the cli-migration registry. The registry changes add or edit rows owned by desktools-v2/35, /56 and /57; no row owned by this brief changed. Rows 5, 7 and 8 ran against those changes.

Delivery: the merge of medici-finance/assay#4500 (3f15da841717fa597b7473eb8c0efbbd46e594c3, 2026-10-26; first parent 90da708cb3a192d0fd32b7b85185c0c3fead5392), an ancestor of the observed source, at brief version 1. Two rows changed after delivery, as run 9 recorded: row 4 by medici-finance/assay#5864 (no version bump) and row 9 by medici-finance/assay#7477 (version 1 to 2 in one step). Rows 1–3 and 5–8 equal their delivered definitions.

Runner class: every row ran inside one closed container-netns admission bracket. The bracket had three steps:
- Host open: `statusgen verifyrun --open-bracket` (v1.0.104), with `--module-cache`, `--git-history` and `--roster-copy`, each on a new path outside the home.
- Container: `statusgen verifyrun --sandbox=container-netns` in the pinned verify-runner image (sha256:41fdda8a038c, linux/arm64), started with `--pull never --network none --read-only`, every flag the open step printed (module cache, git history and roster copy mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the host user), a tmpfs scratch mount with exec holding HOME and GOCACHE, the verifier Git environment, KUBECONFIG=/dev/null and no forge credential.
- Host close: `statusgen verifyrun --close-bracket`.

The home, like the module cache, git history and roster copy, was mounted read-only at its host path. The close step re-admitted the run with the same tree digest, and the home was clean after it. `statusgen verifyrun --bracket-digest` on the witness file: verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1. The block above is the closed witness file's bytes, unchanged.

Attempts. Two attempts, both under the same admission (run 345be535a904) at the same tree digest:
- Attempt 1, discarded as superseded: rows 1–9, container step 2026-12-19T00:39:33Z to 00:43:23Z, in a bracket opened 00:33:06Z and closed 00:46:12Z (bracket-digest verdict=match). That container run mounted the home writable, which departs from the read-only bracket this lane uses, so it is not landed and earns nothing. For context only: its witness graded all 9 rows pass, and row 4's harness reported 11 of 11 mutants caught there.
- Attempt 2, the block above: a new bracket opened 00:50:26Z, container step 00:55:57Z to 00:58:08Z, closed 00:58:18Z, home read-only. `--bracket-digest --credit` on the witness file before landing refused with credit=could-not-check, because the file sits outside a git work tree. On the brief before landing it printed credit=not-credited ("provenance: L552 differs from HEAD; an uncommitted line has no author"). The landing desk's own credit audit on the landed brief decides its credit.

Rows 7 and 8 print test timings, so their output digests differ between the two attempts; both attempts pass them.

`statusgen verifyrun --check` on the brief after this write: exit 1; rows 1–3 and 5–9 "pass — witness matches the row and passed", row 4 "fail — the witness records a failure"; "8 pass, 1 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit". The check reads the current table only, so it does not see the two post-delivery amendments.

Row 4 fails in the witness: exit 1, expected 0. The fail stands. Cause, as context: the mutation harness writes each mutant into the source file and restores it, which a read-only home refuses. Supplemental S4 below shows the line. That lane defect is tracked by medici-finance/assay#9274, and medici-finance/assay#9282 (open, unmerged at this source) proposes mutating an isolated copy. Attempt 1 and S2 ran the same harness on a writable mount and caught all 11 mutants. That says the code under test is sound, but it is not a regrade.

Supplemental observations: diagnostics only. They earn no acceptance credit for any row and are not Evidence rows. They ran in the same image with the same network-off flags, by the same verifier run at source e7f2e0e08fec, to name the key line behind each digest. The home was clean afterwards.

- S1 to S3 ran on 2026-12-19 from 00:46:30Z to 00:47:53Z, after attempt 1's bracket closed, with the home mounted writable as in attempt 1.
- S1 — rows 1–3 test names in one run: exit 0; --- PASS: TestCLIHelpOffline (3.22s); --- PASS: TestCLIConfigFlow (0.01s); --- PASS: TestCLILegacyForms (0.00s); ok for the deskfleet package.
- S2 — the muhar run with output kept, writable home: exit 0; "Harness healthy: baseline GREEN, positive control CAUGHT."; last line "Totals: 11 caught, 0 NOT CAUGHT, 0 could-not-mutate." jq reads 11 entries in the spec's mutations list, so no mutant survived.
- S3 — the row 9 statusgen call with output kept: exit 0; "summary: 3 corroborated, 0 disproved, 4 unchecked, 0 brief(s) claiming nothing". Corroborated: the deskfleet command directory, the desk-tools README and the cli-migration registry. Unchecked: the install skill, the two adopting guides and the regression MANIFEST. The tool prints "PRODUCER-DELIVERY: COULD-NOT-CHECK".
- S4 — the muhar run with the home read-only, as in attempt 2, 00:58:33Z to 00:59:00Z after attempt 2's bracket closed: exit 1; "HARNESS BROKEN — run discarded."; "positive control could not be validated (mutation "CONTROL: usage exit is wrong": restore cmd/deskfleet/cli.go: open cmd/deskfleet/cli.go: read-only file system) — discard the run".

Held rows. Row 9 passes in the witness as written but gets no acceptance credit. Row 4 fails, and would be held even once its lane is fixed. Both rows are held, human-action, on medici-finance/assay#7869. The driver's rulings there, read on 2026-12-19:

Ruling (split by version): https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206
Ruling (scope): https://github.com/medici-finance/assay/issues/7869#issuecomment-7702857318
Ruling (re-baseline as a tool change): https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104

The third ruling says no verifier may credit an unmarked current-table run until the re-baseline descriptor exists. That descriptor merged as medici-finance/assay#8887 on 2026-12-17, and the tracker for it, medici-finance/assay#8881, is still open. This brief carries no `Re-Baseline:` line and no acceptance-transition marker. A forge search on 2026-12-19 found no acceptance-rebaseline approval issue and no v2 acceptance approval naming this brief. So both rows still need their recorded human approvals:
- Row 4 (option b): an `Approve acceptance-rebaseline v1` approval that names medici-finance/assay#5864 as the re-baselining delivery, plus a `Re-Baseline:` line that the protected-table evaluator accepts.
- Row 9 (option a): one v2 approval for the medici-finance/assay#7477 amendment, which binds the row 9 Command change. The scope ruling orders mixed history as b then a, one approval per bump. The amended row 9 Expect also does not say how the 4 unchecked self-routes in S3 are read, and brief-rule 9 puts that in the Expect column.

Fail-first. The brief's risk answers are all "no", gate model, not irreversible. No row carries a risk-bearing, live, mutating or end-to-end tag; the tags are +dereference, +flow and +mutation only. So no row owes a fail-first witness, and none was run at base.

Risk-bearing values. The trigger does not fire: risk metadata is present, all "no", and the item is reversible. The enumeration over the delivery diff's non-test Go source (90da708cb3a1..3f15da841717) is carried forward anyway. The deskfleet package is unchanged since run 9, and each line below was re-read at the observed source:

- RISK-VALUE: DERIVED — pat-expiry-days Default = 7 @ tools/desk/cmd/deskfleet/cli.go:157 — the brief's design-fit allows "flags +0" and Task 4 requires existing behaviour kept. The replaced Go-flag parser declared the same default 7 (provision.go:55 at the delivery's first parent), and the 1–365 bound (provision.go:72 here) keeps the same literals.
- RISK-VALUE: DERIVED — exitUsage = 2 @ tools/desk/cmd/deskfleet/main.go:96, wired as UsageExit @ tools/desk/cmd/deskfleet/cli.go:278 — the brief requires exit codes preserved ("refusals +0"). The command's documented contract is "2 usage", the first parent declared the same exitUsage = 2 (main.go:128), and the positive control in row 4's harness is caught on a writable mount (S2).

Verdict accounting:
- Graded attempt: attempt 2 (rows 1–9, 2026-12-19T00:55:57Z to 00:58:08Z); 9 required rows. Attempt 1 is discarded as superseded.
- The witness grades 8 rows pass and 1 fail (row 4); 0 could-not-run.
- Row 4 fails on the read-only lane defect, medici-finance/assay#9274.
- Row 9 passes in the witness but is held, human-action, on medici-finance/assay#7869. Row 4 is also held there.
- Rows 1–3 and 5–8 pass and carry no hold.
- No deliverable defect was observed.

**VERIFY: FAIL** — row 4 fails in the read-only container-netns bracket (environment, medici-finance/assay#9274); rows 4 and 9 are also held, human-action, on medici-finance/assay#7869; rows 1–3 and 5–8 pass.

## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
