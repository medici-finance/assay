---
brief: "assay:assay:desktools-v2:44"
title: "Migrate the metrics and calibration verbs to Cobra and Viper"
why: >-
  The metrics commands (opmetrics, deskcalibrate, deskreconcile, muhar) mix global and
  per-verb FlagSets. Cobra gives them consistent help; their report formats stay.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: "L"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 2
id: "6c5b81a6-f61b-4c9e-93c7-97e7ca2b7c46"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/44)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/opmetrics: follow-up desktools-v2/44 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskcalibrate: follow-up desktools-v2/44 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskreconcile: follow-up desktools-v2/44 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/muhar: follow-up desktools-v2/44 (command tree, declared configuration, contract tests)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/README.md: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/contracts.md: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - ".github/workflows/release.yml: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - "ci/staged-workflows/release.yml: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - ".github/workflows/truth-suite.yml: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/iso9001-mapping.md: follow-up desktools-v2/44 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/44 (owned rows flip to migrated)"
---

# Brief 44 — Migrate the metrics and calibration verbs to Cobra and Viper

## Context

files:
- `tools/desk/cmd/opmetrics` — `opmetrics`; module tools/desk; parser: Go flag: FlagSet; 1840 LOC, ~2 verbs, ~10 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskcalibrate` — `deskcalibrate`; module tools/desk; parser: Go flag: one FlagSet per verb with manual verb dispatch; 461 LOC, ~2 verbs, ~9 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskreconcile` — `deskreconcile`; module tools/desk; parser: Go flag: FlagSet; 663 LOC, ~3 verbs, ~7 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/muhar` — `muhar`; module tools/desk; parser: Go flag: global FlagSet; 695 LOC, ~0 verbs, ~3 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS; also run by release.yml gate steps.
- `tools/desk/cmd/deskcalibrate/cli_test.go` (planned), `tools/desk/cmd/deskreconcile/cli_test.go` (planned), `tools/desk/cmd/muhar/cli_test.go` (planned), `tools/desk/cmd/opmetrics/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-44.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-metrics.md` (planned).

facts:
- muhar parses the global flag set; moving it to a command-local tree removes shared global state between invocations.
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

1. Build a Cobra command tree for `opmetrics`, `deskcalibrate`, `deskreconcile`, `muhar`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check +dereference | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | exit 0; TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads |
| 2 | check +flow | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | exit 0; TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value |
| 3 | check +flow | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | exit 0; TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented |
| 4 | check +mutation | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-44.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | exit 0 and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec's mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar's last line itself (`n` is the spec's mutation count), because muhar exits 0 when a mutation survives or cannot be applied |
| 5 | check | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | exit 0; every pre-existing test in the owned packages still passes |
| 6 | check | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | exit 0; the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here) |
| 7 | check +dereference | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | exit 0; TestCLIOwnerMigrated PASS; every row this brief owns is migrated, the registry validates and the contract tests pass in each migrated package |
| 8 | check | `bash tools/desk/internal/regression/check-floor.sh` | exit 0; every inherited floor seed still runs and passes |
| 9 | check | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/44 --delivery 6e3d42887efb787c20a4aea3065cc6d36ae85e09 --base cad1291a10d2f9cb053714db3966c0ba1065a285 > "$o" && cat "$o" && grep -Fx -- 'summary: 5 corroborated, 0 disproved, 8 unchecked, 0 brief(s) claiming nothing' "$o")` | Exit 0 and exactly 5 corroborated, 0 disproved, 8 unchecked. Each of the eight unchecked entries remains a separate review obligation; this row does not credit them. |

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-44.json` | pass exit=0 | sha256:5c307730b3dd | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 | sha256:94264098a232 | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:1c9f9947c07e | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:d9a4c08b96a7 | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:918b3210c47c | 2026-10-29 | assay-verifier-app[bot] @ 5729430698d4 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=5729430698d4 |
Verification-Attestation: medici-finance/assay#4816 run=983c187641d95ca047290f981b1537f36218fd20c64fae3359711c8bebb2121a source=5729430698d44ffd874bb25275d056f5a5404dc6 brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Non-implementer verification on merged main 5729430698d44ffd874bb25275d056f5a5404dc6. The work was delivered by #4762 (merge 6e3d42887efb, first parent cad1291a10d2 passed as the fail-first base). Gate: model. All four risk answers are no. The witness above is `statusgen verifyrun --fail-first` (statusgen v1.0.65), run on the host (darwin/arm64, go1.27.2) from the admitted detached home. Every row is class `check` (none is `check:ci`), so no network sandbox or container bracket applies. The table carries no risk-bearing row tag, so every row is not-selected at base. Rows passed: 9 of 9.

Supplemental host observation (no acceptance credit; it reads the output the witness records only as a hash, same commands at the same source, 2026-10-29, assay-verifier-app[bot]):
- Row 4 exited 0. It printed "Harness healthy: baseline GREEN, positive control CAUGHT.", 12 CAUGHT lines, and the last line "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.". The spec declares 12 mutations (three per owned command: help after a config read, an undeclared key binding, one legacy form dropped), so N equals the spec's count.
- Row 7 printed "--- PASS: TestCLIOwnerMigrated (12.45s)". The registry rows owned by desktools-v2/44 (deskcalibrate, deskreconcile, muhar, the muhar action script, opmetrics) all read state migrated.
- Row 9 exited 0 with "summary: 0 corroborated, 0 disproved, 13 unchecked". The 13 unchecked entries are the brief's 13 consumers; the tool marks them reviewer's-call, not passes.
- Review check (old parser gone): no non-test file in the four packages imports the standard flag package or calls flag.NewFlagSet or flag.Parse.

Risk-bearing values. Risk metadata is present and every answer is no, including irreversible: no. The enumeration covers the delivering diff (the four main.go files, cli_test.go, the mutation spec and the registry), with literals located at 5729430698d4:
- opmetrics usage exit UsageExit = deskkit.ExitRefused @ tools/desk/cmd/opmetrics/main.go:160; deskcalibrate @ tools/desk/cmd/deskcalibrate/main.go:183; deskreconcile @ tools/desk/cmd/deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51
- muhar usage exit: the adapter default ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar sets no UsageExit)
- muhar j Default: 1 @ tools/desk/cmd/muhar/main.go:266
- deskcalibrate n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126 (DefaultSampleSize = 10, not changed by this diff)
- deskcalibrate seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244
- deskreconcile root Default: "." @ tools/desk/cmd/deskreconcile/main.go:119; issue Default: 0 @ :122; branch Default: defaultBranch @ :121
- opmetrics trend Default: 0 @ tools/desk/cmd/opmetrics/main.go:120
- muhar interrupt os.Exit(130) @ tools/desk/cmd/muhar/main.go:372 (carried over unchanged)

Every entry is a reversible caller contract: an edit and a release fix it. A wrong value would make a caller branch on the wrong integer or sample the wrong size. The usage-exit codes rank first, because scripts branch on them. The defaults rank last.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the brief's ground rule says "preserve existing exit codes", and at base cad1291a10d2 each of the three tools returned deskkit.ExitRefused when fs.Parse failed (for example, opmetrics main.go:111-112 at base). So 5 is the value that rule fixes.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar) — at base, muhar parsed with the global flag set, whose ExitOnError mode exits 2 on a parse error. The brief's exit-code preservation rule therefore fixes muhar's parse-refusal code at 2, and the code comment at main.go:275-277 says so.
RISK-VALUE: DERIVED — j Default: 1 @ tools/desk/cmd/muhar/main.go:266; n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", issue 0, branch defaultBranch @ tools/desk/cmd/deskreconcile/main.go:119-122; trend 0 @ tools/desk/cmd/opmetrics/main.go:120 — each equals the default the base parser declared (muhar flag.Int("j", 1, …), fs.Int("n", DefaultSampleSize, …), fs.String("root", ".", …), fs.Int("issue", 0, …), fs.String("branch", defaultBranch, …), fs.Int("trend", 0, …) at cad1291a10d2), so the migration changes none of them, which is what the brief's "weight: flags +0" and preservation rule require.

**VERIFY: PASS** — 9/9 rows pass at 5729430698d4; the row 4 harness catches all 12 mutations (supplemental read of its last line); gate model; no risk flag.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-44.json` | pass exit=0 | sha256:fdc086b565b8 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 | sha256:fc9623d51ea9 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:f8a833377d0e | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:8a0c24061763 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:130c97d9d495 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=011f14965ef2 |
Verification-Attestation: medici-finance/assay#5063 run=7c705adb255d66114fe6e374a8db3e2279e2effcff65d1897c037cf13d82b29d source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Non-implementer verification on merged main 011f14965ef2cf173ee6be4ec3d4f319bb55ccae. The work was delivered by #4762 (merge 6e3d42887efb, first parent cad1291a10d2 passed as the fail-first base). Gate: model. All four risk answers are no. The witness above is statusgen verifyrun --fail-first (statusgen v1.0.67), run on the host (darwin/arm64, go1.27.2) from the admitted detached home. No row is class check:ci, so no network sandbox or container bracket applies. The table carries no risk-bearing row tag, so every row is not-selected at base. deskpathguard rederive at the source reported 9 rows, 0 author-added, all from base. Rows passed: 9 of 9. This pass replaces the 5729430698d4 result above as the current observation: between the two sources the four owned packages received no commits, while the shared CLI packages (tools/desk/internal/cli, tools/desk/internal/clicontract) did.

Supplemental host observation (no acceptance credit; it reads what the witness records only as a hash, same commands at the same source, with HOME pointed at a scratch directory outside the home for the go rows, 2026-10-30, assay-verifier-app[bot]):
- Rows 1 to 3 each counted 4 PASS lines for their named test, one per owned package.
- Row 4 exited 0. It printed "Harness healthy: baseline GREEN, positive control CAUGHT." and the last line "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.". The spec declares 12 mutations (three per owned command: help after a config read, an undeclared key binding, one legacy form dropped), so N equals the spec's count.
- Row 7 printed "--- PASS: TestCLIOwnerMigrated (19.54s)". The registry rows owned by desktools-v2/44 (deskcalibrate, deskreconcile, muhar, the muhar action script, opmetrics) all read state migrated.
- Row 9 exited 0 with "summary: 0 corroborated, 0 disproved, 13 unchecked, 0 brief(s) claiming nothing". The 13 unchecked entries are reviewer's-call, not passes.
- Review check (old parser gone): no non-test file in the four packages imports the standard flag package or calls flag.NewFlagSet or flag.Parse.

Risk-bearing values. Risk metadata is present and every answer is no, including irreversible: no. The enumeration covers the delivering diff (the four main.go files, cli_test.go, the mutation spec, the registry, the performance entrypoint states and the muhar action fixture), with literals located at 011f14965ef2:
- UsageExit = deskkit.ExitRefused @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51
- muhar usage exit: the adapter default ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar sets no UsageExit)
- j Default: 1 @ tools/desk/cmd/muhar/main.go:266
- n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; DefaultSampleSize = 10 @ tools/desk/cmd/deskcalibrate/calibrate.go:36 (not changed by this diff)
- seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244
- root Default: "." @ tools/desk/cmd/deskreconcile/main.go:119; branch Default: defaultBranch @ :121; issue Default: 0 @ :122
- trend Default: 0 @ tools/desk/cmd/opmetrics/main.go:120
- muhar interrupt os.Exit(130) @ tools/desk/cmd/muhar/main.go:372 (at base main.go:296, carried over unchanged)

Every entry is a reversible caller contract: an edit and a release fix it. A wrong value would make a caller branch on the wrong integer or sample the wrong size. The usage-exit codes rank first, because scripts branch on them. The defaults rank next. The seed parse base and the interrupt code rank last and carry no derivation here.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the brief's ground rule says to preserve existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5: opmetrics main.go:111-112 and deskreconcile main.go:106-111 returned deskkit.ExitRefused, and deskcalibrate main.go:115-116 returned deskkit.Refused, whose code is ExitRefused. So 5 is the value that rule fixes.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar) — at base, muhar parsed with the global flag set (main.go:213-217), whose ExitOnError mode exits 2 on a parse error. The brief's exit-code preservation rule therefore fixes muhar's parse-refusal code at 2.
RISK-VALUE: DERIVED — j Default: 1 @ tools/desk/cmd/muhar/main.go:266; n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0 @ tools/desk/cmd/deskreconcile/main.go:119-122; trend 0 @ tools/desk/cmd/opmetrics/main.go:120 — each equals the default the base parser declared at cad1291a10d2 (muhar flag.Int("j", 1, …) main.go:214, deskcalibrate fs.Int("n", DefaultSampleSize, …) main.go:114, deskreconcile fs.String("root", ".", …), fs.String("branch", defaultBranch, …), fs.Int("issue", 0, …) main.go:99-102, opmetrics fs.Int("trend", 0, …) main.go:106), so the migration changes none of them, which is what the brief's "weight: flags +0" and preservation rule require.

**VERIFY: PASS** — 9/9 rows pass at 011f14965ef2; the row 4 harness catches all 12 mutations (supplemental read of its last line); gate model; no risk flag.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-44.json` | pass exit=0 | sha256:87aba2e22659 | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 | sha256:84585af4a411 | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:c9269c133575 | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:5096bed17453 | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:7dcbe594ced3 | 2026-11-01 | assay-verifier-app[bot] @ 40a7aace82c8 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=40a7aace82c8 |
Verification-Attestation: medici-finance/assay#5175 run=ab9665d82572c46de50a083ea39a2eec5061176d6902a1e247550f0e6f331b17 source=40a7aace82c8601e6f4042476cb32556a3a12dfc brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Non-implementer verification on merged main 40a7aace82c8601e6f4042476cb32556a3a12dfc, admitted by deskdispatch --check-verifier (attestation medici-finance/assay#5175). The work was delivered by #4762 (merge 6e3d42887efb, first parent cad1291a10d2 passed as the fail-first base). Gate: model. All four risk answers are no. The witness above is statusgen verifyrun --fail-first (statusgen v1.0.67), run on the host (darwin/arm64, go1.27.2) from the admitted detached home. No row is class check:ci, so no network sandbox or container bracket applies. The table carries no risk-bearing row tag, so every row is not-selected at base. deskpathguard rederive at the source reported 9 rows, 0 author-added; the Verify section is byte-identical at cad1291a10d2, at the delivery merge and at the source, and #4762 carries no wrote-to-the-test label. Rows passed: 9 of 9. Between 6e3d42887efb and the source the four owned packages received no commits. This pass is the current observation and replaces the 011f14965ef2 result above.

Supplemental host observation (no acceptance credit; a second run of the same commands at the same source, 2026-11-01, assay-verifier-app[bot], read for the output the witness records only as a hash):
- Rows 1 to 3 each exited 0 and counted 4 PASS lines for their named test, one per owned package.
- Row 4 exited 0. It printed "Harness healthy: baseline GREEN, positive control CAUGHT." and the last line "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.". The spec at the source declares 12 mutations (three per owned command: help after a config read, an undeclared key binding, one legacy form dropped), so N equals the spec's count.
- Row 5 exited 0 with ok for opmetrics, deskcalibrate, deskreconcile and muhar.
- Row 7 printed "--- PASS: TestCLIOwnerMigrated (19.25s)". The registry rows owned by desktools-v2/44 (deskcalibrate, deskreconcile, muhar, the muhar action script, opmetrics) all read state migrated at the source.
- Row 8 exited 0 and printed "seed passes=26".
- Row 9 exited 0 and printed "consumers: no brief files in the diff against 40a7aace82c8601e6f4042476cb32556a3a12dfc — nothing to corroborate". On merged main the diff against the merge-base is empty, so this row disproves nothing and corroborates nothing; the 13 declared consumers stay reviewer's call.
- Review check (old parser gone): no non-test file in the four packages imports the standard flag package or calls flag.NewFlagSet or flag.Parse.

Risk-bearing values. Risk metadata is present and every answer is no, including irreversible: no. The enumeration covers the delivering diff (the four main.go files, the cli_test.go and gitquiet_test.go files, the mutation spec, the registry, the performance entrypoint states, the changelog and the muhar action fixture), with literals located at 40a7aace82c8:
- UsageExit = deskkit.ExitRefused @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51
- muhar usage exit: the adapter default ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar sets no UsageExit)
- muhar resolve-failure exit exitErr(1) @ tools/desk/cmd/muhar/main.go:291
- j Default: 1 @ tools/desk/cmd/muhar/main.go:266
- n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; DefaultSampleSize = 10 @ tools/desk/cmd/deskcalibrate/calibrate.go:36 (not changed by this diff)
- seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244
- root Default: "." @ tools/desk/cmd/deskreconcile/main.go:119; branch Default: defaultBranch @ :121; issue Default: 0 @ :122; dry-run Default: false @ :125
- trend Default: 0 @ tools/desk/cmd/opmetrics/main.go:120; stdout Default: false @ :123
- select Default: false @ tools/desk/cmd/muhar/main.go:270
- muhar interrupt os.Exit(130) @ tools/desk/cmd/muhar/main.go:372 (carried over unchanged from base)

Every entry is a reversible caller contract: an edit and a release fix it. A wrong value would make a caller branch on the wrong integer or sample the wrong size. The usage and refusal exit codes rank first, because scripts branch on them. The flag defaults rank next. The seed parse base and the interrupt code rank last.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the brief's ground rule says to preserve existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5: opmetrics main.go:111-112 and deskreconcile main.go:106-111 returned deskkit.ExitRefused, and deskcalibrate main.go:115-116 returned deskkit.Refused, whose code is ExitRefused (exitcodes.go:172). So 5 is the value that rule fixes.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:291 — at base, muhar parsed with the global flag set (main.go:213-217), whose ExitOnError mode exits 2 on a parse error, and it exited 1 when -spec was missing (main.go:219-221). The preservation rule fixes 2 for a parse refusal and 1 for a missing required setting, and the head keeps both.
RISK-VALUE: DERIVED — j Default: 1 @ tools/desk/cmd/muhar/main.go:266; select false @ :270; n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each equals the default the base parser declared at cad1291a10d2 (muhar flag.Int("j", 1, …) and flag.Bool("select", false, …) main.go:214-216; deskcalibrate fs.Int("n", DefaultSampleSize, …) main.go:114; deskreconcile fs.String("root", ".", …), fs.String("branch", defaultBranch, …), fs.Int("issue", 0, …), fs.Bool("dry-run", false, …) main.go:99-105; opmetrics fs.Int("trend", 0, …) and fs.Bool("stdout", false, …) main.go:106-109), so the migration changes none of them, which is what the brief's "weight: flags +0" and preservation rule require.
RISK-VALUE: DERIVED — seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — at base the seed was fs.Int64("seed", 0, …) (main.go:107), and the standard flag package's Int64 value parses with strconv.ParseInt(s, 0, 64); base 0 and 64 bits keep the accepted spellings (decimal, 0x, 0o, 0b) identical.

**VERIFY: PASS** — 9/9 rows pass at 40a7aace82c8; the row 4 harness catches all 12 mutations (supplemental read of its last line); gate model; no risk flag.

Desk note (2026-11-01): the implemented→verified flip is held. A simulated flip in a scratch clone adds one statusgen lint PROBLEM, `[consumer-delivery-range]` on Verify row 9: the unpinned `--consumers` form has no explicit `--base`. That is a check-definition blocker tracked at medici-finance/assay#1927. The outcome is recorded as blocked (check-definition), and the row stays implemented until the row is re-authored.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-44.json` | pass exit=0 | sha256:292dac1a0935 | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 | sha256:4f8231acbb19 | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:ff2bb65fbfea | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:a308c0d0865b | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:96b908bf4244 | 2026-11-08 | assay-verifier-app[bot] @ 2e1ddcbd72c2 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=2e1ddcbd72c2 |
Verification-Attestation: medici-finance/assay#5798 run=fc01c7f217359a2515f14d8514f953b30cf4c85ed65bffee35cff7da35b6b229 source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Re-verification, 2026-11-08, by a non-implementer verifier (claude-opus-5-5, tier strong) on merged main 2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f, admitted by deskdispatch --check-verifier (attestation medici-finance/assay#5798). The work was delivered by #4762 (merge 6e3d42887efb, first parent cad1291a10d2 passed as the fail-first base). Gate: model. All four risk answers are no. The witness above is statusgen verifyrun --fail-first (statusgen v1.0.78), run on the host (darwin/arm64, go1.27.3) from the admitted detached home under the normal HOME with GH_TOKEN unset. No row is class check:ci, so no network sandbox or container bracket applies. The table carries no risk-bearing row tag, so every row is not-selected at base. statusgen verifyrun --check at the source: 9 pass, 0 fail, 0 could-not-run/missing of 9 Verify rows, 0 author-added. Since the 40a7aace82c8 pass above, opmetrics received two commits (ae1c515e0bb2, 10b7ee83973a) and the shared CLI packages one (5a6d7622b, deskrelease help); the other three owned packages and the mutation spec received none.

Row 9 ran and exited 0 but is not credited. Its command is the unpinned `statusgen --root . --consumers` form with no --base, --delivery or --brief, and the consumer-delivery-range rule (statusgen/verifyrows.go:2031, condition in consumerRangeWhy, statusgen/consumerdelivery.go:113) is still a promoted row rule at the source (statusgen/strength.go:52). The check-definition blocker recorded in the desk note above therefore still applies, tracked at medici-finance/assay#1927; the row needs re-authoring before the flip.

Row 4 note. The witness records row 4's output only as a hash. At the source, muhar's sweep prints the summary and exits 2 only when the run is broken (baseline red or not runnable, or the positive control not caught), and 0 otherwise, whatever the NOT CAUGHT count (tools/desk/cmd/muhar/main.go:474-478). So exit 0 shows baseline GREEN and positive control CAUGHT; it does not by itself show the Expect's "0 NOT CAUGHT, 0 could-not-mutate" totals, and this pass made no second hand run to read that line. Static read, no acceptance credit: the spec declares 12 mutations plus the control, and each one's old text occurs exactly once in its target file at the source, so no mutation lacks its target. A row 4 command that asserts its own last line would close this gap.

Risk-bearing values. Risk metadata is present and every answer is no, including irreversible: no. The enumeration covers the delivering diff (the four main.go files, the test files, the mutation spec, the registry, the changelog and the muhar action fixture); every literal sits at the same line as at 40a7aace82c8:
- UsageExit = deskkit.ExitRefused @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51
- muhar usage exit: ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar sets no UsageExit); resolve failure exitErr(1) @ tools/desk/cmd/muhar/main.go:291
- j Default: 1 @ tools/desk/cmd/muhar/main.go:266; select Default: false @ :270
- n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; DefaultSampleSize = 10 @ tools/desk/cmd/deskcalibrate/calibrate.go:36
- seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244
- root Default: "." @ tools/desk/cmd/deskreconcile/main.go:119; branch Default: defaultBranch @ :121; issue Default: 0 @ :122; dry-run Default: false @ :125
- trend Default: 0 @ tools/desk/cmd/opmetrics/main.go:120; stdout Default: false @ :123
- muhar interrupt os.Exit(130) @ tools/desk/cmd/muhar/main.go:372

All are reversible caller contracts: an edit and a release fix them. Exit codes rank first, because scripts branch on them; flag defaults next; the seed parse base and the interrupt code last.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each of these tools refused a parse failure with ExitRefused (5), as the derivation above cites line by line.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:291 — at base muhar parsed with the global flag set in ExitOnError mode (exit 2 on a parse error) and exited 1 on a missing -spec; the head keeps both.
RISK-VALUE: DERIVED — j 1, select false @ tools/desk/cmd/muhar/main.go:266-270; n DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each equals the default the base parser declared at cad1291a10d2, so the migration changes none, as "weight: flags +0" requires.
RISK-VALUE: DERIVED — strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — the base fs.Int64 seed parsed with strconv.ParseInt(s, 0, 64), so the accepted spellings are unchanged.

**VERIFY: BLOCKED** — rows 1-8 witnessed pass at 2e1ddcbd72c2 and --check reports 9 of 9; row 9 exited 0 but is not credited under check-definition blocker medici-finance/assay#1927 (consumer-delivery-range); row 4's totals line is not observed beyond exit 0; gate model; no risk flag.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-44.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:c349b6c56a5f | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 | sha256:bc47ae987d76 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:2dd3a53e0d2e | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:de5fca417cd4 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:938a538575ae | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6016 run=e80923d1faf76a2664a8fc7a65537370de83e4728c7d7dcfe904683d757b3d1f source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


Re-verification, 2026-11-10, by a non-implementer verifier (claude-opus-5-5, tier strong) on merged main 612750a12406f19a96a83e6ea7687d794f772f9f, admitted by deskdispatch --check-verifier (attestation medici-finance/assay#6016; the check was repeated after the run and again passed). The work was delivered by #4762 (merge 6e3d42887efb, first parent cad1291a10d2). Gate: model. All four risk answers are no and the table carries no risk-bearing row tag, so no fail-first base run applies. The witness above is statusgen verifyrun --rows 1-9 (statusgen v1.0.81), run on the host (darwin/arm64, go1.27.3) from the admitted detached home under the normal HOME with GH_TOKEN unset and a resolved scratch TMPDIR outside the home. No row is class check:ci, so no network sandbox or container bracket applies. deskpathguard rederive at the source reported 9 rows, 0 author-added. statusgen verifyrun --check over the appended witness: 9 pass, 0 fail, 0 could-not-run/missing of 9 Verify rows, 0 author-added.

What changed since the 2e1ddcbd72c2 pass above. Row 4's command was re-authored by #5864 (human-merged 2026-11-08, tracking #5805): it now reads the spec's mutation count with jq and asserts muhar's last line equals the Totals line itself, because muhar exits 0 when a mutation survives. Its class and position are unchanged, and its Expect keeps the same required totals line, adding one clause that explains the in-command comparison. This pass closes the row 4 gap the 2e1ddcbd72c2 pass recorded: row 4 exited 0, so its own comparison held, and the spec at the source declares 12 mutations (static jq read). The last line was therefore "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.". In the owned packages, muhar received the host worker admission series (789a16363, 6c9ee4934, b2cd94770 and others). That series adds a separate host budget read from two explicit environment inputs (MUHAR_LEASE_DIR, MUHAR_TOTAL_SLOTS) outside the Cobra/Viper bindings, which are unchanged. It also turns the interrupt path from os.Exit(130) into a returned 130. Neither input was set in this run. The other three owned packages and the mutation spec received no commits.

Row 9 ran and exited 0 but is not credited. Its command is still the unpinned statusgen --root . --consumers form with no --base, --delivery or --brief. The consumer-delivery-range rule is still a promoted row rule at the source (ruleConsumerRange in promotedRowRules, statusgen/strength.go). statusgen --lint at the source reports it on this brief's row 9 as "consumer command has no explicit --base (the default becomes HEAD on merged main)". The check-definition blocker recorded above still applies, tracked at medici-finance/assay#1927 (open; the class is also medici-finance/assay#5346, open). The row needs re-authoring before the implemented-to-verified flip.

Lint note, no acceptance effect: the same lint run prints a gotest-run-vacuous NOTICE on rows 1 to 3, although each of those commands asserts its PASS line count with grep -c and test -eq 4. That rule is not promoted, so it does not hold the flip. It reads as a recogniser gap for the grep -c count form.

Risk-bearing values. Risk metadata is present and every answer is no, including irreversible: no. The enumeration covers the delivering diff of #4762 (the four main.go files, the test files, the mutation spec, the registry, the changelog and the muhar action fixture) and the #5864 row 4 amendment, which adds no constant beyond the Totals line it compares. Literals located at 612750a12406:
- UsageExit = deskkit.ExitRefused @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51
- muhar usage exit: ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar sets no UsageExit); resolve failure exitErr(1) @ tools/desk/cmd/muhar/main.go:292
- j Default: 1 @ tools/desk/cmd/muhar/main.go:267; select Default: false @ :271
- n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; DefaultSampleSize = 10 @ tools/desk/cmd/deskcalibrate/calibrate.go:36
- seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244
- root Default: "." @ tools/desk/cmd/deskreconcile/main.go:119; branch Default: defaultBranch @ :121; issue Default: 0 @ :122; dry-run Default: false @ :125
- trend Default: 0 @ tools/desk/cmd/opmetrics/main.go:120; stdout Default: false @ :123
- muhar interrupt code = 130 @ tools/desk/cmd/muhar/main.go:334 and return 130 @ :489 (moved by the admission series, value unchanged)

All are reversible caller contracts: an edit and a release fix them. Exit codes rank first, because scripts branch on them; flag defaults next; the seed parse base and the interrupt code last.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5: opmetrics main.go:111-112 and deskreconcile main.go:106-111 return deskkit.ExitRefused, and deskcalibrate main.go:115-116 returns deskkit.Refused (re-read at base in this pass).
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:292 — at base muhar parsed with the global flag set (main.go:213-217), whose ExitOnError mode exits 2 on a parse error, and exited 1 on a missing -spec (main.go:219-221); the source keeps both.
RISK-VALUE: DERIVED — j 1, select false @ tools/desk/cmd/muhar/main.go:267-271; n DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each equals the default the base parser declared at cad1291a10d2 (muhar main.go:214-216; deskcalibrate main.go:114; deskreconcile main.go:99-105; opmetrics main.go:106-109), so the migration changes none, as "weight: flags +0" requires.
RISK-VALUE: DERIVED — strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — the base seed was fs.Int64 (main.go:107), and the standard flag package parses an Int64 with strconv.ParseInt(s, 0, 64), so the accepted spellings are unchanged.

**VERIFY: BLOCKED** — rows 1-8 witnessed pass at 612750a12406, with row 4's re-authored command now asserting the 12-caught totals line itself; row 9 exited 0 but is not credited under check-definition blocker medici-finance/assay#1927 (consumer-delivery-range); 8 of 9 credited; gate model; no risk flag.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-44.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:37a8ac6c05ef | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6435 run=d2ced9017f6b5dea3c4bc0f2b61805cbaa3f7d39a9643538efa3201038c6ce6f source=0cd6ebd07609a4604c126e2f2adbaf2a4739b76f brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 sandbox=container-netns | sha256:11c4f21dfb52 | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:a221e9deef1b | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:789dcad8edae | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 sandbox=container-netns | sha256:bfcfc34edbe3 | 2026-11-13 | assay-verifier-app[bot] @ 0cd6ebd07609 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:2a86192af07e6c9a907abbf3626e7e57026c3feb808c9801df0d3c3927c72aa0
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6435 run=d2ced9017f6b5dea3c4bc0f2b61805cbaa3f7d39a9643538efa3201038c6ce6f source=0cd6ebd07609a4604c126e2f2adbaf2a4739b76f brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d2ced9017f6b5dea3c4bc0f2b61805cbaa3f7d39a9643538efa3201038c6ce6f source=0cd6ebd07609a4604c126e2f2adbaf2a4739b76f tree=sha256:2a86192af07e6c9a907abbf3626e7e57026c3feb808c9801df0d3c3927c72aa0 witness=sha256:0c74d001615e3523dec9bc34efd47a77639f52773f0c05d8f0d32d1f7e8f82ba opened=2026-11-13T16:31:35Z closed=2026-11-13T16:35:21Z before=receipt after=check-verifier

Re-verification on 2026-11-13 at merged main 0cd6ebd07609a4604c126e2f2adbaf2a4739b76f by a non-implementer verifier: model claude-opus-5-5, tier strong, statusgen and deskdispatch v1.0.83, go1.27.4 darwin-arm64 and git 2.56.1 on the host. The packet named the same commit. `deskdispatch --check-verifier` returned 0 before any row ran (attestation medici-finance/assay#6435, run d2ced9017f6b) and again after this section was drafted. `deskpathguard rederive` reported 9 rows, 0 author-added, all from-base, so every command run here is the acceptance command. The work was delivered by #4762 (merge 6e3d42887efb, first parent cad1291a10d2). Gate: model.

What woke this pass. Since the 612750a12406 pass above, muhar gained caller-owned resumable state (the series merged by #5910: a new `--state` string flag, state.go, a state mutation spec and README changes, plus small edits to harness.go, runner.go, selection.go and the process files), and cli-migration.json gained rows owned by other briefs (one pending row for desktools-v2/56 and two excluded rows). This brief's five registry rows (opmetrics, deskcalibrate, deskreconcile, muhar and the muhar action fixture) still read `migrated`, and its mutation spec still declares 12 mutations. All rows were run fresh; no earlier result is carried forward.

The credited witness has two parts. Row 4 ran on the host through `statusgen verifyrun --rows 4` from inside the home, under a minimal environment with no forge credential, no Kubernetes config and GIT_CONFIG_GLOBAL unset; the 1-row table directly above is the tool's own in-home write, copied byte for byte, after which the brief was restored and the home left clean. Row 4 was planned for the host from the start, because muhar mutates the tree in place and the bracket mounts the home read-only. Rows 1-3 and 5-9 then ran through `statusgen verifyrun --rows 1,2,3,5,6,7,8,9 --sandbox=container-netns` inside one closed admission bracket; that 8-row block is the second table above.

The container was the release-pinned verify-runner v1.0.83, index digest sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4, run natively as linux/arm64. It ran with `--network none`, a read-only root, a tmpfs home and temp directory, GOPROXY=off, GOTOOLCHAIN=local, a fresh module cache downloaded and digested at bracket open and mounted read-only (sha256:7f8fa9800956), and a GOCACHE inside the tmpfs. The home and its git common directory were bind-mounted read-only; the receipt and a copy of the verifier's roster configuration (row 9 reads it) were mounted read-only; the only writable mount was the witness directory outside the home. No App keys or forge credentials were mounted, and no Kubernetes context or cluster was used. The bracket opened at 16:31:35Z and closed at 16:35:21Z; `statusgen verifyrun --bracket-digest` on the closed witness reports `verdict=match`. The git status of the home was empty after the host run and after the bracket.

Each Runner cell carries the tool's own read-set annotation (`recorder is Linux-only (darwin)` on the host, `no read-set recorder in this build` in the container), left unchanged. It does not affect any row's pass result.

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file or print nothing):
- Rows 1, 2 and 3: exit 0, so each log carried exactly four top-level PASS lines for its test, one per owned package. Each command counts the `--- PASS:` lines itself with grep -c and requires 4.
- Row 4: exit 0. The command reads the spec's mutation count (12) and requires muhar to exit 0 and its last line to equal "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.", so exit 0 is that Totals line.
- Rows 5 to 8: exit 0 as witnessed, in the container, where the host decision-gate fault (medici-finance/assay#6279) does not apply.
- Row 9: exit 0, but vacuous at merged main (see the row 9 disclosure below).

Attempts: one. 16:29:34Z to 16:35:21Z: host row 4 (the 1-row table, 16:29:34Z to 16:30:36Z) and then one bracket for rows 1-3 and 5-9 (the 8-row block, 16:31:35Z to 16:35:21Z). It covers all 9 rows, and every row exits 0. No run was discarded. The bracket credit read, `statusgen verifyrun --bracket-digest --credit` run from inside the home on the drafted brief, printed credit=could-not-check ("cannot place docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md inside its repository"), while the same read reports the bracket digest as verdict=match; the outcome record therefore lists this attempt as uncredited, credit unchecked.

Fail-first: no row owes a fail-first witness. All four risk fields are "no", and the rows carry only the +dereference, +flow and +mutation tags; none is tagged risk-bearing, live, mutating or end-to-end.

Row 9 disclosure: the witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range. A labelled re-run of the exact command on the host, no acceptance credit, printed "consumers: no brief files in the diff against 0cd6ebd07609a4604c126e2f2adbaf2a4739b76f — nothing to corroborate". A supplemental read, also with no acceptance credit, pinned the delivering change: `statusgen --root . --consumers --brief desktools-v2/44 --delivery 6e3d42887efb787c20a4aea3065cc6d36ae85e09 --base cad1291a10d2f9cb053714db3966c0ba1065a285` exited 0 with "summary: 13 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing". A supplemental probe discharges no original row. The consumer-delivery-range rule is still promoted at the source (ruleConsumerRange @ statusgen/strength.go:52), `statusgen --lint` at the source still reports it on this brief's row 9, and row 9's Command is unchanged. The check-definition tracker medici-finance/assay#1927 is still open (read 2026-11-13).

Lint note, no acceptance effect: `statusgen --lint` at the source exits 1 on 3 PROBLEMs, none of them on this brief. It prints the same gotest-run-vacuous NOTICE on rows 1 to 3 as the pass above, although each of those commands asserts its PASS line count; that rule is not promoted.

Risk-bearing values. Risk metadata is present and every answer is no, including irreversible: no. The enumeration covers the literals recorded by the pass above, re-read at 0cd6ebd07609, plus the change since that pass (612750a12406..0cd6ebd07609) in this brief's deliverable paths. Literals located at 0cd6ebd07609:
- UsageExit = deskkit.ExitRefused @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51
- muhar usage exit: ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar sets no UsageExit); resolve failure exitErr(1) @ tools/desk/cmd/muhar/main.go:294
- j Default: 1 @ tools/desk/cmd/muhar/main.go:269; select Default: false @ :273; state flag (new), no Default, so "" @ :266
- n Default: DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; DefaultSampleSize = 10 @ tools/desk/cmd/deskcalibrate/calibrate.go:36
- seed parse strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244
- root Default: "." @ tools/desk/cmd/deskreconcile/main.go:119; branch Default: defaultBranch @ :121; issue Default: 0 @ :122; dry-run Default: false @ :125
- trend Default: 0 @ tools/desk/cmd/opmetrics/main.go:120; stdout Default: false @ :123
- muhar interrupt code = 130 @ tools/desk/cmd/muhar/main.go:339 and return 130 @ :526 (moved by the state series, value unchanged)
- new in the state series: state file create mode 0o600 @ tools/desk/cmd/muhar/state.go:94; group/world-writable refusal mask 0o022 @ state.go:81; stateSchema = 1 @ state.go:25

All are reversible caller contracts: an edit and a release fix them. Exit codes rank first, because scripts branch on them; then the state file's permission checks, because a resumed run trusts what it reads back; then flag defaults; the seed parse base and the interrupt code last.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5 (opmetrics main.go:111-112, deskreconcile main.go:106-111 and deskcalibrate main.go:115-116, as the pass above re-read at base); the state series did not touch these three tools.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:294 — at base muhar exited 2 on a parse error and 1 on a missing -spec; the source keeps both, and a state file that cannot be opened also exits 1, the existing failure code.
RISK-VALUE: DERIVED — state file mode 0o600 @ tools/desk/cmd/muhar/state.go:94 and refusal mask 0o022 @ state.go:81 — a state file muhar creates is readable and writable by its owner only, and an existing file that group or others can write is refused ("use a private caller-owned file") before any row is resumed from it, so another local user cannot plant a CAUGHT verdict for a resumed run; a wider mode or a missing check would let one. The check is skipped on Windows, where these permission bits do not exist.
RISK-VALUE: DERIVED — stateSchema = 1 @ tools/desk/cmd/muhar/state.go:25 — the state header must carry this schema and the run's identity digest (which includes the schema, the Go version, the root, the test and build commands, the shard and the select setting @ state.go:323); a mismatch refuses with "use a new state path" (state.go:136-137), so a stale or foreign state file is never merged into a run.
RISK-VALUE: DERIVED — j 1, select false, state "" @ tools/desk/cmd/muhar/main.go:266-273; n DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each pre-existing default equals the one the base parser declared at cad1291a10d2, so the migration changes none, as "weight: flags +0" requires; the new state flag defaults to "", which leaves resume off unless the caller names a path, the pre-change behaviour.
RISK-VALUE: DERIVED — strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — the base seed was fs.Int64, and the standard flag package parses an Int64 with strconv.ParseInt(s, 0, 64), so the accepted spellings are unchanged.

**VERIFY: BLOCKED** — rows 1-8 pass at merged main 0cd6ebd07609 (host witness row 4, whose command asserts the 12-caught Totals line; bracketed network-off container witness rows 1-3 and 5-9, bracket verdict match); row 9 exits 0 as written but its admitted command judges no delivery range on merged main (nothing to corroborate), check-definition blocker medici-finance/assay#1927 (consumer-delivery-range), next actor the brief owner (re-author row 9 with a pinned delivery range, then a fresh dispatch). 8 of 9 credited; 0 fail; gate model; no risk flag.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-44.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:7a3ad92e18e2 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:899acfc64b85 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7180 run=ebd95659d725921355e40f06e6cd95fb9ef90e6d4ec468289cde5d845d87ae7b source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 sandbox=container-netns | sha256:fdefd03fd5bb | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:e570251b11d4 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:f2d9b3f05c3b | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:eaacf725b2f3d1ebdc71c4d0e9450a8495567b4b004086ad057e724d82cb6c52
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7180 run=ebd95659d725921355e40f06e6cd95fb9ef90e6d4ec468289cde5d845d87ae7b source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ebd95659d725921355e40f06e6cd95fb9ef90e6d4ec468289cde5d845d87ae7b source=44a02f3dc7ab850eec2143981f060769ca9b492c tree=sha256:eaacf725b2f3d1ebdc71c4d0e9450a8495567b4b004086ad057e724d82cb6c52 witness=sha256:ea4b86103423142219b859fd4a78138b3ca41df4501d1756684ba8627ec0f67e opened=2026-11-19T07:13:13Z closed=2026-11-19T07:18:29Z before=receipt after=check-verifier

Re-verification on 2026-11-19 at merged main 44a02f3dc7ab850eec2143981f060769ca9b492c by a non-implementer verifier: model claude-opus-5-5, tier strong, statusgen and deskdispatch v1.0.88, go1.27.4 (darwin/arm64 host, linux/arm64 container). Delivering PR medici-finance/assay#4762, merge 6e3d42887efb.

What woke this pass. Since the 0cd6ebd07609 pass above, the owned paths changed in 7 files (+749/-4): muhar follows a leading `cd <dir> &&` when it builds a mutant (7ecd526bcf, e979eb9414, b7996a24ab, with tests cbfccdf319 and a classification test file), and deskreconcile redacts remote userinfo in refusals (a2a1f5fefb, 7253745481). The Verify table is unchanged: deskpathguard rederive reports 9 rows, all from base, none author-added.

The credited witness has two parts. Rows 4 and 9 ran on the host through `statusgen verifyrun --rows 4,9` from the home root, with no forge credential, KUBECONFIG=/dev/null and every GIT_* variable cleared (the first table above). Rows 1-3 and 5-8 ran in one closed admission bracket (the second table above). The container was the release-pinned verify-runner v1.0.88, index digest sha256:dd758003b77f, run natively as linux/arm64, with `--init`, `--network none`, a read-only root, a tmpfs home and temp directory, GOPROXY=off, GOTOOLCHAIN=local, and the home, its git directory and the bracket's own module cache bind-mounted read-only. `--bracket-digest` reports verdict=match. Each Runner cell keeps the tool's own read-set annotation unchanged; it does not affect any result.

Key output per row (sha256:e3b0c44298fc is empty output):
- Rows 1, 2 and 3: exit 0. Each command counts the `--- PASS:` lines for its test with grep -c and requires 4, one per owned package.
- Row 4: exit 0. The command reads the spec's mutation count (12) and requires muhar's last line to be "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.".
- Rows 5 to 8: exit 0 in the container, where the host decision-gate fault (medici-finance/assay#6279) does not apply.
- Row 9: exit 0 but vacuous at merged main (see the row 9 disclosure).

Attempts: three, in this order.
1. 06:56:26Z to 06:58:48Z, host rows 4 and 9. Both passed. It is the first table above; `--credit` was not run on a host table, so it is recorded as uncredited, credit-unchecked.
2. 07:01:47Z to 07:08:04Z, bracket for rows 1-3 and 5-8 (witness sha256:8ab056a61a02, digest match). It was discarded as an environment fault. Rows 1-3 and 6-8 passed. Row 5 exited 1 because TestInterruptKillsSuite (tools/desk/cmd/muhar/interrupt_unix_test.go:80) reported "the suite's child ... is still running after muhar exited on SIGINT". That container ran without `--init`, so its PID 1 (statusgen) does not reap orphaned processes. The SIGKILLed `sleep` grandchild stays a zombie, and the test's `kill(pid, 0)` probe counts a zombie as running. Two labelled supplemental runs of that one test, with no acceptance credit, used the same image and mounts. With `--init` it passed 3 of 3 (1.38s to 1.62s). Without `--init` it failed 3 of 3 with the same line. A full re-run of the row 5 command without `--init` reproduced the failure in that test alone, while opmetrics, deskcalibrate and deskreconcile passed.
3. 07:13:03Z to 07:18:29Z, a fresh bracket with `--init` for rows 1-3 and 5-8. All passed. It is the second table above and the last attempt. Credit was read after landing: `statusgen verifyrun --bracket-digest --witness <brief> --credit --source 44a02f3dc7ab850eec2143981f060769ca9b492c` (v1.0.88) on the landed brief at Evidence PR head 9a958f50d3d0 printed `credit=credited` for this bracket (L405), so it is recorded as credited.

Fail-first: no row owes a fail-first witness. All four risk fields are "no", and no row is tagged risk-bearing, live, mutating or end-to-end.

Row 9 disclosure. The witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range. A labelled host re-run with no credit printed "consumers: no brief files in the diff against 44a02f3dc7ab... — nothing to corroborate". A pinned read with no credit, `statusgen --root . --consumers --brief desktools-v2/44 --delivery 6e3d42887efb --base cad1291a10d2`, exited 0 with "summary: 13 corroborated, 0 disproved, 0 unchecked". Row 9 as written stays uncredited under check-definition blocker medici-finance/assay#1927 (OPEN; lint NOTICE consumer-delivery-range).

Lint note, no acceptance effect. `statusgen --lint` at the source exits 1, with no PROBLEM on this brief. It gives this brief only NOTICEs: gotest-run-vacuous on rows 1-3 (although each command asserts its PASS count), consumer-delivery-range on row 9, and an ordering-gate notice on prior-pass prose.

Risk-bearing values. Risk metadata is present and every answer is no. The literals were re-read at 44a02f3dc7ab:
- UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, deskcalibrate/main.go:183, deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51.
- ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20; exitErr(1) @ tools/desk/cmd/muhar/main.go:294; interrupt 130 @ main.go:339, :526.
- 0o600 @ tools/desk/cmd/muhar/state.go:94; 0o022 @ :81; stateSchema = 1 @ :25.
- Flag defaults (unchanged lines): j 1 @ muhar/main.go:269, select false @ :273, state "" @ :266; n DefaultSampleSize (10) @ deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ deskreconcile/main.go:119-125; trend 0, stdout false @ opmetrics/main.go:120-123.
- strconv.ParseInt(seed, 0, 64) @ deskcalibrate/main.go:244.
- New: cdPrefix `^cd[ \t]+([^ \t]+)[ \t]+&&[ \t]+(.+)$` @ tools/desk/cmd/muhar/runner.go:242; cdDirWord `^[A-Za-z0-9._/-]+$` @ :245; leading "/" or "-" refused @ :315.

Ranking: exit codes first, because scripts branch on them; then the state-file checks; then the new cd-follow alphabet, which decides where a build runs; then flag defaults and the seed parse.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5 (as the passes above re-read at base). Neither the cd-follow series nor the redaction series touched these lines.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:294 — at base muhar exited 2 on a parse error and 1 on a missing -spec, and the source keeps both.
RISK-VALUE: DERIVED — state file mode 0o600 @ tools/desk/cmd/muhar/state.go:94 and refusal mask 0o022 @ state.go:81 — only the owner can read or write a created state file, and muhar refuses any file that group or others can write before it resumes from it, so another local user cannot plant a CAUGHT verdict. These lines are unchanged since the pass above.
RISK-VALUE: DERIVED — stateSchema = 1 @ tools/desk/cmd/muhar/state.go:25 — on a schema or identity-digest mismatch muhar refuses with "use a new state path", so it never merges a stale or foreign state file into a run. Unchanged since the pass above.
RISK-VALUE: DERIVED — cdDirWord `^[A-Za-z0-9._/-]+$` @ tools/desk/cmd/muhar/runner.go:245, with cdPrefix @ :242 and cdOperandIsPlain @ :315 — a followed directory admits no quote, expansion, glob, tilde or operator character. A leading "/" or "-" is refused, and a bare name is followed only when CDPATH is empty. The target must exist and resolve, symlinks included, inside the enclosing git checkout; otherwise muhar refuses and the build runs from its base as before. The directory is never handed to a shell. A wider alphabet or a missing containment check would let a spec move a build outside the checkout.
RISK-VALUE: DERIVED — j 1, select false, state "" @ tools/desk/cmd/muhar/main.go:266-273; n DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each pre-existing default equals the one the base parser declared at cad1291a10d2, so no default changed, as "weight: flags +0" requires.
RISK-VALUE: DERIVED — strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — the base seed was fs.Int64, which the flag package parses with the same call, so the accepted spellings are unchanged.

**VERIFY: BLOCKED** — rows 1-8 pass at merged main 44a02f3dc7ab (host witness rows 4 and 9, with row 4 asserting the 12-caught Totals line; bracketed network-off container witness rows 1-3 and 5-8, bracket verdict match, after one bracket was discarded as env-fault because the container lacked an init to reap zombies). Row 9 exits 0 as written, but its admitted command judges no delivery range on merged main (nothing to corroborate). Blocker: check-definition, medici-finance/assay#1927 (consumer-delivery-range). Next actor: the brief owner (re-author row 9 with a pinned delivery range, then a fresh dispatch). 8 of 9 credited; 0 fail; gate model; no risk flag.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-44.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:31a6d2ac051b | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:b644b538fa12 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7698 run=30607ae091f5d2f67cbe2ed089f458a1e319f45aa587b4aaa61c9fd53eb56ede source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 sandbox=container-netns | sha256:f5e61ab6e6bd | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:6c6dbf317461 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:6713e863fcb0 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:b166d9b72723b914b8e6bfbedb41f3a0912b5b5125c363be7b3a090a54adf2bb
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7698 run=30607ae091f5d2f67cbe2ed089f458a1e319f45aa587b4aaa61c9fd53eb56ede source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=30607ae091f5d2f67cbe2ed089f458a1e319f45aa587b4aaa61c9fd53eb56ede source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:b166d9b72723b914b8e6bfbedb41f3a0912b5b5125c363be7b3a090a54adf2bb witness=sha256:1f1555e597a7af6600498226062e21fb1a6336518b55cd80c8a293d3ae4051b3 opened=2026-11-25T04:44:03Z closed=2026-11-25T04:50:04Z before=receipt after=check-verifier

Re-verification on 2026-11-25 at merged main 77ff0f2222a28df926c38ad30fea4a368173712e by a non-implementer verifier: model claude-opus-5-5, tier strong, statusgen and deskdispatch v1.0.94, go1.27.4 (darwin/arm64 host, linux/arm64 container), git 2.56.1 on both. Delivering PR medici-finance/assay#4762, merge 6e3d42887efb.

What woke this pass. Since the 44a02f3dc7ab pass above, the owned paths changed in 4 files (+48/-4): deskreconcile's --repo and --token-file usage strings now name GitLab (d5dd66a6a9), and muhar's tests remove their shared built-binary temp directory at exit, with a regression test (d862a635bf). Neither touches a parser, a default, an exit code or a handler. The Verify table is unchanged: 9 rows, the same commands as the pass above.

The credited witness has two parts. Rows 4 and 9 ran on the host through `statusgen verifyrun --rows 4,9` from the home root, with no forge credential, KUBECONFIG=/dev/null and every GIT_* variable cleared (the first table above). Rows 1-3 and 5-8 ran in one closed admission bracket (the second table above). The container was the release-pinned verify-runner v1.0.94, addressed by digest only (sha256:79e23ec185b1), run natively with no platform override, with `--init`, `--network none`, a read-only root, a tmpfs home and temp directory, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, and the home, its git directory and the bracket's own module cache bind-mounted read-only. `--bracket-digest` reports verdict=match with span-lines tree-digest:1, container-image:1, attestation:1. Each Runner cell keeps the tool's own read-set annotation unchanged; it does not affect any result.

Key output per row (sha256:e3b0c44298fc is empty output):
- Rows 1, 2 and 3: exit 0. Each command counts the `--- PASS:` lines for its test with grep -c and requires 4, one per owned package.
- Row 4: exit 0. The command reads the spec's mutation count and requires muhar's last line to be "Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate." with N that count, so exit 0 means every planted mutation was caught.
- Rows 5 to 8: exit 0 in the container.
- Row 9: exit 0 but vacuous at merged main (see the row 9 disclosure).

Attempts: two, in this order.
1. 04:42:31Z to 04:43:41Z, host rows 4 and 9. Both passed. It is the first table above; `--credit` does not apply to a host table, so it is recorded as uncredited, credit-unchecked.
2. 04:44:30Z to 04:49:49Z (bracket opened 04:44:03Z, closed 04:50:04Z), rows 1-3 and 5-8. All passed. It is the second table above and the last attempt, recorded as credited.

Fail-first: no row owes a fail-first witness. All four risk fields are "no", and no row is tagged risk-bearing, live, mutating or end-to-end.

Row 9 disclosure. The witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range. Two labelled host re-runs with no credit: as written, after this pass's Evidence edit, it judged only the working tree against 77ff0f2222a2 and printed "summary: 0 corroborated, 0 disproved, 13 unchecked", each entry "unchanged since the merge-base". The pinned read `statusgen --root . --consumers --brief desktools-v2/44 --delivery 6e3d42887efb787c20a4aea3065cc6d36ae85e09 --base cad1291a10d2f9cb053714db3966c0ba1065a285` exited 0 with "summary: 5 corroborated, 0 disproved, 8 unchecked": the four command directories and the CLI registry are corroborated, and the eight doc and workflow sites are unchecked because the delivery diff did not touch them. Row 9 as written stays uncredited under check-definition blocker medici-finance/assay#1927 (OPEN, read 2026-11-25; lint NOTICE consumer-delivery-range).

Risk-bearing values. Risk metadata is present and every answer is no. Enumeration over the diff since the pass above found no new or changed literal: the deskreconcile change is two usage strings, and the muhar change is test-only (a temp-directory glob and its removal at exit). The literals the earlier passes derived were re-read at 77ff0f2222a2 and are byte-unchanged at the same lines:
- UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, deskcalibrate/main.go:183, deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51.
- ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20; exitErr(1) @ tools/desk/cmd/muhar/main.go:294; interrupt 130 @ main.go:339, :526.
- 0o600 @ tools/desk/cmd/muhar/state.go:94; 0o022 @ :81; stateSchema = 1 @ :25.
- cdPrefix @ tools/desk/cmd/muhar/runner.go:242; cdDirWord `^[A-Za-z0-9._/-]+$` @ :245; leading "/" or "-" refused @ :315.
- Flag defaults: j 1 and select false @ muhar/main.go:269-273, state "" @ :266; n DefaultSampleSize @ deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ deskreconcile/main.go:119-125; trend 0, stdout false @ opmetrics/main.go:120-123.
- strconv.ParseInt(seed, 0, 64) @ deskcalibrate/main.go:244.

Ranking: exit codes first, because scripts branch on them; then the state-file checks; then the cd-follow alphabet, which decides where a build runs; then flag defaults and the seed parse.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5 (as the passes above re-read at base); the d5dd66a6a9 change to deskreconcile edits usage text only.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:294 — at base muhar exited 2 on a parse error and 1 on a missing -spec, and the source keeps both.
RISK-VALUE: DERIVED — state file mode 0o600 @ tools/desk/cmd/muhar/state.go:94 and refusal mask 0o022 @ state.go:81 — only the owner can read or write a created state file, and muhar refuses a file that group or others can write before resuming from it, so another local user cannot plant a CAUGHT verdict. Unchanged since the pass above.
RISK-VALUE: DERIVED — stateSchema = 1 @ tools/desk/cmd/muhar/state.go:25 — on a schema or identity-digest mismatch muhar refuses with "use a new state path", so it never merges a stale or foreign state file into a run. Unchanged since the pass above.
RISK-VALUE: DERIVED — cdDirWord `^[A-Za-z0-9._/-]+$` @ tools/desk/cmd/muhar/runner.go:245, with cdPrefix @ :242 and the leading "/" or "-" refusal @ :315 — a followed directory admits no quote, expansion, glob, tilde or operator character and must resolve inside the enclosing checkout, so a spec cannot move a build outside it. Unchanged since the pass above.
RISK-VALUE: DERIVED — j 1, select false, state "" @ tools/desk/cmd/muhar/main.go:266-273; n DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each pre-existing default equals the one the base parser declared at cad1291a10d2, so no default changed, as "weight: flags +0" requires.
RISK-VALUE: DERIVED — strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — the base seed was fs.Int64, which the flag package parses with the same call, so the accepted spellings are unchanged.

**VERIFY: BLOCKED** — rows 1-8 pass at merged main 77ff0f2222a2 (host witness rows 4 and 9, with row 4 asserting its all-caught Totals line; bracketed network-off container witness rows 1-3 and 5-8, bracket verdict match). Row 9 exits 0 as written, but its admitted command judges no delivery range on merged main. Blocker: check-definition, medici-finance/assay#1927 (consumer-delivery-range). Next actor: the brief owner (re-author row 9 with a pinned delivery range, then a fresh dispatch). 8 of 9 credited; 0 fail; gate model; no risk flag.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-44.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:759fa492c41d | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 | sha256:f8dcdd67fe30 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:ffad9bf6394b | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:2fcf702049fb | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 9 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/44 --delivery 6e3d42887efb787c20a4aea3065cc6d36ae85e09 --base cad1291a10d2f9cb053714db3966c0ba1065a285 > "$o" && cat "$o" && grep -Fx -- 'summary: 5 corroborated, 0 disproved, 8 unchecked, 0 brief(s) claiming nothing' "$o")` | pass exit=0 | sha256:abb14e37c8a4 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
Verification-Attestation: medici-finance/assay#8578 run=5f2a7b873cbefad0ecf1f0503e2104846df5a0f851ab952a3adccde19df127a2 source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Re-verification on 2026-12-06 at merged main acf60c2b823d4bb08ac1299e8556ca5042e43b4c by a non-implementer verifier: model claude-opus-5-5, tier strong, statusgen and deskdispatch v1.0.98, go1.27.4 darwin-arm64 and git 2.56.1 on the host. The packet named the same commit. `deskdispatch --check-verifier` admitted the run before any row (run 5f2a7b873cbe, dispatch medici-finance/assay#8578). Delivering PR medici-finance/assay#4762, merge 6e3d42887efb, base cad1291a10d2.

What this pass corrects. A draft for this brief at 9354d68a5d0c on 2026-12-05 held only row 9 and said rows 1 to 8 matched the delivered table. That is wrong for row 4, which was also rewritten after delivery (below). This pass replaces that draft; it was never merged. No owned path changed between 9354d68a5d0c and acf60c2b823d. Since the 77ff0f2222a2 pass above, the four owned command directories changed in 16 files (+1534/-39); counting the mutation spec, changelog/cli-metrics.md and the migration registry as well, 17 files (+1554/-39). muhar gained a direct build mode that is off by default, child processes started in a directory now get a matching PWD, and the selection code gained skip support, with tests and README text. None of these changes touches a parser, a default or an exit code that this brief owns.

The witness is the table directly above. All nine rows ran on the host through `statusgen verifyrun --fail-first --delivering-commit 6e3d42887efb` from the home root, from 03:30:19Z to 03:42:22Z, with no forge credential, KUBECONFIG=/dev/null, GOPROXY=off and every GIT_* variable cleared. No container bracket was used; every row is class check, so the host is its declared lane. Each Runner cell keeps the tool's own read-set annotation unchanged; it does not affect any result. `statusgen verifyrun --check` on the result: 9 pass, 0 fail, 0 could-not-run of 9. That checker does not look at post-delivery table edits, so its count is not credit for rows 4 and 9.

Key output per row (sha256:e3b0c44298fc is empty output):
- Rows 1, 2 and 3: exit 0. Each command counts the PASS lines for its test with grep -c and requires 4, one per owned package.
- Row 4: exit 0. The spec holds 12 mutations, and the command itself requires muhar's last line to be "Totals: 12 caught, 0 NOT CAUGHT, 0 could-not-mutate.", so exit 0 means every planted mutation was caught.
- Rows 5 to 8: exit 0.
- Row 9: exit 0. The command ends in grep -Fx on the exact Expect summary line, "summary: 5 corroborated, 0 disproved, 8 unchecked, 0 brief(s) claiming nothing", so exit 0 means that line was printed.

Attempts: one. From 03:30:19Z to 03:42:22Z, all nine rows ran on the host and all exited 0. It is the table above, recorded as uncredited, credit-unchecked.

Fail-first: no row owes a fail-first witness. All four risk fields are "no", and no row is tagged risk-bearing, live, mutating or end-to-end. The tool recorded every row as not-selected at base.

Post-delivery table edits. A diff of the Verify table at the delivery merge 6e3d42887efb against main shows two changed rows. Rows 1 to 3 and 5 to 8 are unchanged since delivery. The brief carries no Acceptance-Transition marker.
- Row 4 was changed by medici-finance/assay#5864 (commits e4c6eec9b18c and a0ce63a7635e, merge 3b0f97a4f47b, 2026-11-08). The bare muhar Command became a subshell that compares muhar's last line with the spec's mutation count, and the Expect gained a clause about that comparison. Both Command and Expect changed, and version stayed at 1.
- Row 9 was changed by medici-finance/assay#7786 (dd00cdc5b2, merge 2e231c5fab, 2026-11-25). Command and Expect changed together, and version went from 1 to 2.

Under the acceptance-transition rule, neither a merged edit nor a version bump authorises a changed delivered row, and one legacy approval cannot change both the Command and the Expect of the same row. Rows 4 and 9 each changed both.

Driver ruling of 2026-12-06 (split by version), recorded on medici-finance/assay#7869
It applies to this brief as follows:
- Row 4: the editing PR did not bump the version, so option b applies. That PR's merge 3b0f97a4f47b is treated as the re-baselining delivery for this table.
- Row 9: the editing PR bumped the version in one step, so option a applies: one v2 approval that binds the row 9 change.
- The ruling also says held records supersede earlier PASS records against amended tables. Here, the BLOCKED records above at 612750a12406, 0cd6ebd07609, 44a02f3dc7ab and 77ff0f2222a2 counted the amended row 4 as passing, and this held record supersedes that row 4 credit. The PASS records at 5729430698d4, 011f14965ef2 and 40a7aace82c8 and the run at 2e1ddcbd72c2 come before the row 4 edit and graded the delivered table.

Why both rows are still held. The ruling sets the route, but nothing has carried it out yet. The protected-table check still reads 6e3d42887efb as the delivery. No re-baselined delivery coordinate and no approved transition exists that the closure tools accept. The ruling's batch of per-brief approvals has not been presented. A verifier may not repoint the delivery itself. Rows 4 and 9 therefore take no credit, although each passes as written.

Held rows:
- Row 4: deferred, human-action, medici-finance/assay#7869. It needs the option b re-baseline at 3b0f97a4f47b recorded in a form the closure tools accept, then a fresh dispatch.
- Row 9: deferred, human-action, medici-finance/assay#7869. It needs the option a v2 approval that covers the dd00cdc5b2 edit, bound to the re-baselined delivery, then a fresh dispatch.

Risk-bearing values. Risk metadata is present and every answer is no. The enumeration covers the diff of the owned paths since the 77ff0f2222a2 pass; nothing in them changed after 9354d68a5d0c. It found one new literal, buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56. That value selects the build path that every earlier pass ran, and only a link-time flag can change it. The other literals that earlier passes derived were re-read at acf60c2b823d and are byte-unchanged:
- UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, deskcalibrate/main.go:183 and deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51.
- ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20; exitErr(1) @ tools/desk/cmd/muhar/main.go:294; interrupt 130 @ main.go:339 and :537.
- 0o600 @ tools/desk/cmd/muhar/state.go:94; 0o022 @ :81; stateSchema = 1 @ :25.
- cdPrefix @ tools/desk/cmd/muhar/runner.go:268; cdDirWord `^[A-Za-z0-9._/-]+$` @ :271; a leading "/" or "-" is refused @ :341.
- Flag defaults: state "" @ muhar/main.go:266, j 1 @ :269 and select false @ :273; n DefaultSampleSize @ deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0 and dry-run false @ deskreconcile/main.go:119-125; trend 0 and stdout false @ opmetrics/main.go:120-123.
- strconv.ParseInt(seed, 0, 64) @ deskcalibrate/main.go:244.

The ranking puts exit codes first, because scripts branch on them. The state-file checks and the build mode come next; the build mode decides how muhar builds a mutant. The cd-follow alphabet follows, because it decides where a build runs. Flag defaults and the seed parse come last.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5; unchanged since the pass above.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:294 — at base muhar exited 2 on a parse error and 1 on a missing -spec, and the source keeps both.
RISK-VALUE: DERIVED — state file mode 0o600 @ tools/desk/cmd/muhar/state.go:94 and refusal mask 0o022 @ state.go:81 — only the owner can read or write a created state file, and muhar refuses a file that group or others can write before resuming from it, so another local user cannot plant a CAUGHT verdict. Unchanged since the pass above.
RISK-VALUE: DERIVED — stateSchema = 1 @ tools/desk/cmd/muhar/state.go:25 — on a schema or identity-digest mismatch muhar refuses with "use a new state path", so it never merges a stale or foreign state file into a run. Unchanged since the pass above.
RISK-VALUE: DERIVED — buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56 — the default keeps the build path every earlier pass witnessed; only a link-time flag selects direct mode, and that mode checks for a single test count before it runs, so a default build changes no verdict.
RISK-VALUE: DERIVED — cdDirWord `^[A-Za-z0-9._/-]+$` @ tools/desk/cmd/muhar/runner.go:271, with cdPrefix @ :268 and the leading "/" or "-" refusal @ :341 — a followed directory admits no quote, expansion, glob, tilde or operator character and must resolve inside the enclosing checkout, so a spec cannot move a build outside it.
RISK-VALUE: DERIVED — state "" @ tools/desk/cmd/muhar/main.go:266, j 1 @ :269, select false @ :273; n DefaultSampleSize @ tools/desk/cmd/deskcalibrate/main.go:126; root ".", branch defaultBranch, issue 0, dry-run false @ tools/desk/cmd/deskreconcile/main.go:119-125; trend 0, stdout false @ tools/desk/cmd/opmetrics/main.go:120-123 — each pre-existing default equals the one the base parser declared at cad1291a10d2, so no default changed, as "weight: flags +0" requires.
RISK-VALUE: DERIVED — strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — the base seed was fs.Int64, which the flag package parses with the same call, so the accepted spellings are unchanged.

**VERIFY: BLOCKED** — rows 1-3 and 5-8 pass at merged main acf60c2b823d (host witness). Rows 4 and 9 pass as written but were rewritten after delivery with no approved acceptance transition, so both are held (row 4 by merge 3b0f97a4f47b with no version bump, row 9 by dd00cdc5b2 with version 1 to 2). Blocker: human-action, medici-finance/assay#7869. Next actor: the desk, which carries out the recorded split-by-version ruling (row 4 re-baselined at 3b0f97a4f47b, then one v2 approval for row 9), then a fresh dispatch. 9 of 9 exit 0: 7 pass, 2 held, 0 fail; no credit is claimed by this host run; gate model; no risk flag.


| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 4` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test -count=1 ./cmd/opmetrics/... ./cmd/deskcalibrate/... ./cmd/deskreconcile/... ./cmd/muhar/...` | pass exit=0 sandbox=container-netns | sha256:b778b56740fe | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && GOOS=windows go vet ./cmd/opmetrics ./cmd/deskcalibrate ./cmd/deskreconcile ./cmd/muhar` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/44 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:8dac86c36246 | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:1a912ad9a032 | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `(o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desktools-v2/44 --delivery 6e3d42887efb787c20a4aea3065cc6d36ae85e09 --base cad1291a10d2f9cb053714db3966c0ba1065a285 > "$o" && cat "$o" && grep -Fx -- 'summary: 5 corroborated, 0 disproved, 8 unchecked, 0 brief(s) claiming nothing' "$o")` | pass exit=0 sandbox=container-netns | sha256:a39d0344991c | 2026-12-19 | assay-verifier-app[bot] @ 1abbf393f450 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:5d7aa5b5bc7dbec94586e04c0c3ce5656991f35c8a90c55cc3da00969d10ac0f
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9308 run=2d88e5c90adce2b2f6caf838f682280b1dc9877ad10af369ea38ae73280f3a37 source=1abbf393f45087e56617edda6fbf925d6a34a22e brief=docs/streams/desktools-v2/brief-44-migrate-the-metrics-and-calibration-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2d88e5c90adce2b2f6caf838f682280b1dc9877ad10af369ea38ae73280f3a37 source=1abbf393f45087e56617edda6fbf925d6a34a22e tree=sha256:5d7aa5b5bc7dbec94586e04c0c3ce5656991f35c8a90c55cc3da00969d10ac0f witness=sha256:9ba3afb8b7d63664db53ee14c435f67c7573a9c6783b3e55b79597c005b1494b opened=2026-12-19T01:02:31Z closed=2026-12-19T01:14:59Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Re-verification on 2026-12-19 at merged main 1abbf393f45087e56617edda6fbf925d6a34a22e by a non-implementer verifier: model claude-opus-5-5, tier strong, statusgen and deskdispatch v1.0.104 on a darwin/arm64 host with git 2.56.1; the rows ran with the Go toolchain inside the pinned image. The packet named the same commit. `deskdispatch --check-verifier` admitted the run before any row (run 2d88e5c90adc, dispatch medici-finance/assay#9308). Delivering PR medici-finance/assay#4762, merge 6e3d42887efb, base cad1291a10d2.

What changed since the acf60c2b823d pass. The Verify table is byte-unchanged; the brief changed only through Evidence landings. In the owned paths only the opmetrics day-file writer changed, in 2 files (+87/-3), by medici-finance/assay#8692 (commits c34b6d30da and 8fed14ed6a): it now creates the day-file directory through a root handle and replaces the file in one step, with the same directory and file modes as before. No parser, flag default or exit code changed, and no row this brief owns in the CLI registry changed. The re-baseline descriptor that the 2026-12-14 tool ruling asked for has landed (medici-finance/assay#8887, merged 2026-12-17), but no per-brief approval for this brief exists yet (see Held rows).

The witness is the table directly above: rows 1-3 and 5-9 in one closed container-netns admission bracket. The container was the pinned verify-runner image, addressed by digest only (sha256:41fdda8a038c), started with `--pull never --network none --read-only --init`, a tmpfs /tmp holding HOME and GOCACHE, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The bracket's own module cache, its git history copy and the home were bind-mounted read-only, and the rows ran as the host user. `statusgen verifyrun --bracket-digest` on the closed witness reports verdict=match with span-lines tree-digest:1, container-image:1, attestation:1. Each Runner cell keeps the tool's own annotations unchanged, including "reads could-not-check: no read-set recorder in this build", which affects no result.

Row 4 was left out of the container run with `--rows`. The muhar sweep writes each mutant into the source tree, and the bracket mounts the home read-only, so the row cannot pass in this lane (medici-finance/assay#9274; fix PR medici-finance/assay#9282 is open). This dispatch names no host lane, so row 4 has no witness verdict in this run. `statusgen verifyrun --check` after this entry reports row 4 as pass. That reading comes from the host witness in the acf60c2b823d entry above, not from this bracket. Row 4 is held on its acceptance transition (below) either way, so no witness of it earns credit yet.

Key output per row (sha256:e3b0c44298fc is empty output):
- Rows 1, 2 and 3: exit 0. Each command counts the PASS lines for its test with grep -c and requires 4, one per owned package.
- Rows 5 and 6: exit 0.
- Row 7: exit 0. The command ends in a grep for the TestCLIOwnerMigrated PASS line.
- Row 8: exit 0. The floor script exits non-zero on any seed without a top-level PASS line.
- Row 9: exit 0, reading the bracket's git history copy. The command ends in grep -Fx on the exact Expect summary line, "summary: 5 corroborated, 0 disproved, 8 unchecked, 0 brief(s) claiming nothing", so exit 0 means that line was printed.

Attempts: one. From 01:08:23Z to 01:13:36Z (bracket opened 01:02:31Z, closed 01:14:59Z), rows 1-3 and 5-9 ran in the container and all exited 0.

Fail-first: no row owes a fail-first witness. All four risk fields are "no", and no row is tagged risk-bearing, live, mutating or end-to-end.

Held rows. The table still carries the two post-delivery edits the acf60c2b823d pass recorded, and the brief still carries no Acceptance-Transition or Re-Baseline marker:
- Row 4: Command and Expect rewritten by medici-finance/assay#5864 (merge 3b0f97a4f47b, 2026-11-08), version unchanged at 1.
- Row 9: Command and Expect rewritten by medici-finance/assay#7786 (dd00cdc5b2, 2026-11-25), version 1 to 2.

The driver's split-by-version ruling on medici-finance/assay#7869 routes row 4 to a re-baseline at 3b0f97a4f47b and row 9 to one v2 approval:
https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206

The scope ruling applies that split to briefs not yet done, "b then a" for mixed history such as this one:
https://github.com/medici-finance/assay/issues/7869#issuecomment-7702857318

The tool ruling adds that no verifier may credit an unmarked current-table run until the descriptor exists:
https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104

The descriptor now exists, but it needs an acceptance-rebaseline approval comment for this brief on an issue that carries the brief's marker, then one v2 approval link for the row 9 bump. A forge search on 2026-12-19 found no such approval for this brief, and medici-finance/assay#7869 has no comment after 2026-12-14. This run is an unmarked current-table run, so rows 4 and 9 stay held:
- Row 4: not run in this bracket (medici-finance/assay#9274); its latest witness, the acf60c2b823d host run, is pass. Held as human-action on medici-finance/assay#7869. It needs the re-baseline approval at 3b0f97a4f47b and a writable lane for the muhar sweep, then a fresh dispatch.
- Row 9: passes as written in the bracket, and held as human-action on medici-finance/assay#7869. It needs the v2 approval link for the dd00cdc5b2 edit after the re-baseline, then a fresh dispatch.

Risk-bearing values. Risk metadata is present and every answer is no. The enumeration covers the diff of the owned paths since the acf60c2b823d pass, which touches only the opmetrics day-file writer. It found these literals:
- directory mode 0o755 @ tools/desk/cmd/opmetrics/emit.go:306;
- file mode 0o644 @ tools/desk/cmd/opmetrics/emit.go:318;
- date layout time.DateOnly @ tools/desk/cmd/opmetrics/emit.go:297;
- the path parts "docs", "reports", "daily" @ tools/desk/cmd/opmetrics/emit.go:305, and the file name "opmetrics.json" @ :318 (DayFilePath @ :275 is unchanged).

The other literals that earlier passes derived were re-read at 1abbf393f450 and are byte-unchanged at the same lines:
- UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, deskcalibrate/main.go:183 and deskreconcile/main.go:157; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51.
- ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20; exitErr(1) @ tools/desk/cmd/muhar/main.go:294; interrupt 130 @ main.go:339 and :537.
- 0o600 @ tools/desk/cmd/muhar/state.go:94; 0o022 @ :81; stateSchema = 1 @ :25.
- buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56.
- cdPrefix @ tools/desk/cmd/muhar/runner.go:268; cdDirWord `^[A-Za-z0-9._/-]+$` @ :271.
- Flag defaults in muhar/main.go, deskcalibrate/main.go, deskreconcile/main.go and opmetrics/main.go, and strconv.ParseInt(seed, 0, 64) @ deskcalibrate/main.go:244.

The ranking puts exit codes first, because scripts branch on them. The state-file checks and the build mode come next, then the cd-follow alphabet, then the day-file modes and path, then flag defaults and the seed parse.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/opmetrics/main.go:160, tools/desk/cmd/deskcalibrate/main.go:183, tools/desk/cmd/deskreconcile/main.go:157 — the ground rule preserves existing exit codes, and at base cad1291a10d2 each tool refused a parse failure with code 5; unchanged since the pass above.
RISK-VALUE: DERIVED — ExitUsage = 2 @ tools/desk/internal/cli/cli.go:20 (muhar), exitErr(1) @ tools/desk/cmd/muhar/main.go:294 — at base muhar exited 2 on a parse error and 1 on a missing -spec, and the source keeps both.
RISK-VALUE: DERIVED — state file mode 0o600 @ tools/desk/cmd/muhar/state.go:94 and refusal mask 0o022 @ state.go:81 — only the owner can read or write a created state file, and muhar refuses a file that group or others can write before resuming from it, so another local user cannot plant a CAUGHT verdict. Unchanged since the pass above.
RISK-VALUE: DERIVED — stateSchema = 1 @ tools/desk/cmd/muhar/state.go:25 — on a schema or identity-digest mismatch muhar refuses with "use a new state path", so it never merges a stale or foreign state file into a run. Unchanged since the pass above.
RISK-VALUE: DERIVED — buildMode = "classic" @ tools/desk/cmd/muhar/direct.go:56 — the default keeps the build path every earlier pass witnessed; only a link-time flag selects direct mode. Unchanged since the pass above.
RISK-VALUE: DERIVED — cdDirWord `^[A-Za-z0-9._/-]+$` @ tools/desk/cmd/muhar/runner.go:271, with cdPrefix @ :268 — a followed directory admits no quote, expansion, glob, tilde or operator character, so a spec cannot move a build outside the checkout. Unchanged since the pass above.
RISK-VALUE: DERIVED — directory mode 0o755 @ tools/desk/cmd/opmetrics/emit.go:306 and file mode 0o644 @ tools/desk/cmd/opmetrics/emit.go:318 — these are the modes the replaced MkdirAll and WriteFile calls used at acf60c2b823d, so readers of the day-file see the same permissions; the day-file is a published report, not a secret.
RISK-VALUE: DERIVED — time.DateOnly @ tools/desk/cmd/opmetrics/emit.go:297 and the path parts @ :305 with "opmetrics.json" @ :318 — the layout is the same YYYY-MM-DD form the CLI already enforces before any write (refusal with ExitRefused at tools/desk/cmd/opmetrics/main.go:218-220), and the parts equal DayFilePath @ :275, so the CLI accepts the same dates and writes the same path as before.
RISK-VALUE: DERIVED — muhar, deskcalibrate, deskreconcile and opmetrics flag defaults and strconv.ParseInt(seed, 0, 64) @ tools/desk/cmd/deskcalibrate/main.go:244 — byte-unchanged since the pass above, which derived each against the base parser at cad1291a10d2.

**VERIFY: BLOCKED** — rows 1-3 and 5-8 pass at merged main 1abbf393f450 in one closed network-off container bracket (bracket verdict match). Row 9 passes as written in the same bracket but is held: it was rewritten after delivery (dd00cdc5b2, version 1 to 2) and no v2 approval exists. Row 4 did not run in this bracket because the read-only bracket cannot host the muhar sweep (medici-finance/assay#9274). Its latest witness, the acf60c2b823d host run, is pass. It is held on its own unapproved post-delivery rewrite (medici-finance/assay#5864, merge 3b0f97a4f47b), which needs a re-baseline. Blocker: human-action, medici-finance/assay#7869. Next actor: the driver. For this brief they approve the re-baseline for row 4, then one v2 link for row 9, through the descriptor of medici-finance/assay#8887; then a fresh dispatch. `--check`: 9 pass, 0 fail, 0 could-not-run. Graded: 7 pass, 2 held, 0 fail. Gate model; no risk flag.

## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
