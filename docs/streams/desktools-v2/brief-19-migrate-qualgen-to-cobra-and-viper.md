---
brief: "assay:assay:desktools-v2:19"
title: "Migrate qualgen to Cobra and Viper"
why: >-
  qualgen's verbs (mine, report, pr, check, sweep, init) each hand-roll a FlagSet and a usage
  string. Moving them onto Cobra gives consistent help and option handling for the quality
  reports without changing their output files or exit codes.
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
id: "d0adfaf6-22bb-4e59-a177-3d27d14ecd30"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/19)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "qualgen: follow-up desktools-v2/19 (command tree, declared configuration, contract tests)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/19 (legacy invocation forms kept; quoted help reconciled)"
  - ".github/workflows/assay-qualgen.yml: follow-up desktools-v2/19 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/ci-load/activation/assay-qualgen.yml: follow-up desktools-v2/19 (legacy invocation forms kept; quoted help reconciled)"
  - ".github/workflows/release.yml: follow-up desktools-v2/19 (legacy invocation forms kept; quoted help reconciled)"
  - "ci/staged-workflows/release.yml: follow-up desktools-v2/19 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/report-packs.md: follow-up desktools-v2/19 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/19 (owned rows flip to migrated)"
---

# Brief 19 — Migrate qualgen to Cobra and Viper

## Context

files:
- `qualgen` — `qualgen`; module qualgen; parser: Go flag: one FlagSet per verb with manual verb dispatch; 8654 LOC, ~7 verbs, ~22 flags at 3ad1ad83c871; release: release.yml standalone binary assets (qualgen-<os>-<arch>).
- `qualgen/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-19.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-qualgen.md` (planned).

facts:
- `qualgen/main.go` switches on the first argument and accepts `-h`, `--help` and `help` itself; those spellings stay valid.
- qualgen is a separate module and released binary; it uses Cobra and Viper directly, not the desk adapter.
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

1. Build a Cobra command tree for `qualgen`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check +dereference | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | exit 0; TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads |
| 2 | check +flow | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | exit 0; TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value |
| 3 | check +flow | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | exit 0; TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented |
| 4 | check +mutation | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-19.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | exit 0 and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec's mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar's last line itself (`n` is the spec's mutation count), because muhar exits 0 when a mutation survives or cannot be applied |
| 5 | check | `cd qualgen && go test -count=1 ./...` | exit 0; every pre-existing test in the owned packages still passes |
| 6 | check | `cd qualgen && GOOS=windows go vet .` | exit 0; the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here) |
| 7 | check +dereference | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | exit 0; TestCLIOwnerMigrated PASS; every row this brief owns is migrated, the registry validates and the contract tests pass in each migrated package |
| 8 | check | `bash tools/desk/internal/regression/check-floor.sh` | exit 0; every inherited floor seed still runs and passes |
| 9 | check | `jq -e 'any(.entrypoints[]; .path == "qualgen" and .owner == "desktools-v2/19" and .state == "migrated")' docs/streams/desktools-v2/cli-migration.json && o=$(statusgen --root . --consumers --brief desktools-v2/19 --delivery 8122f1904aab39784fcd40ab2ed8aab9e30945f9 --base 5a657ba5824d435edfc533bc4da4d850fd23335c); s=$?; printf '%s\n' "$o"; test "$s" -eq 0 && case "$o" in *'summary: 1 corroborated, 0 disproved, 7 unchecked, 0 brief(s) claiming nothing'*) ;; *) exit 1;; esac` | exit 0; no declared consumer routing disproved by the change |

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->
### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at 16831ecad72b (9/9 rows exit 0; mutation 8/8 caught; consumers row vacuous at merged main)

Verification-Attestation: medici-finance/assay#3172 run=38985d98bdff92c03fdc7df6d26fd38a5a7ccf2b52b9830e5a62b3efe8e6286c source=16831ecad72b9f697954a2ac8c80584d0d385aa8 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=any

Fresh non-implementer run on merged main 16831ecad72b (delivery: PR #3152, commit 8122f1904), detached home, offline (KUBECONFIG=/dev/null), throwaway HOME and short private TMPDIR, GIT_CONFIG_NOSYSTEM=1, go1.27.2 darwin/arm64, statusgen v1.0.45. The admission check passed before the first row and again before this section was written. Every row ran verbatim; the home held no change other than this section afterwards. This brief is gate: model with every risk field "no".

| # | Command | Expected | Observed | Run |
|---|---|---|---|---|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | exit 0; one PASS line for the help-offline test | exit 0; the log held exactly one top-level PASS line for TestCLIHelpOffline and `ok github.com/medici-finance/assay/qualgen`; no FAIL or SKIP lines | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | exit 0; one PASS line for the config-flow test | exit 0; the log held exactly one top-level PASS line for TestCLIConfigFlow and `ok github.com/medici-finance/assay/qualgen`; no FAIL or SKIP lines | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | exit 0; one PASS line for the legacy-forms test | exit 0; the log held exactly one top-level PASS line for TestCLILegacyForms and `ok github.com/medici-finance/assay/qualgen`; no FAIL or SKIP lines | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` | exit 0; last line `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N = the spec's mutation count | exit 0; `Harness healthy: baseline GREEN, positive control CAUGHT.`; last line `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`; the spec lists 8 mutations, so N = 8. The caught set covers help after a config read (2), an undeclared config key binding (2), a dropped legacy form (3) and a reopened completion entrypoint (1) | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 5 | `cd qualgen && go test -count=1 ./...` | exit 0; every pre-existing test passes | exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 16.040s` | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 6 | `cd qualgen && GOOS=windows go vet .` | exit 0; compiles for Windows | exit 0; no output | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | exit 0; owner-migrated test PASS | exit 0; printed one PASS line for TestCLIOwnerMigrated (4.13s); `ok github.com/medici-finance/assay/tools/desk/internal/clicontract 4.221s` | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | exit 0; every floor seed passes | exit 0; last line `seed passes=26` | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 9 | `statusgen --root . --consumers` | exit 0; no consumer routing disproved | exit 0; `consumers: no brief files in the diff against 16831ecad72b9f697954a2ac8c80584d0d385aa8 — nothing to corroborate`. At merged main the diff is empty (known shape, #1915), so this is vacuous. An extra read-only run with `--base 8122f1904^ --brief desktools-v2/19` exited 2 with 0 corroborated and 0 disproved, because the delivery commit did not touch the brief file, so that diff carries no claims to judge | 2026-10-16 assay-verifier-app[bot] (claude-opus-5-5 verifier) |

Additional checks (the brief's Review note: legacy-form coverage against consumers, old parser gone):
- The qualgen main package at 16831ecad72b has no Go flag package import, flag.NewFlagSet or flag.Parse left; the delivery removed every per-verb FlagSet. No AutomaticEnv, config search or global Viper; each invocation builds a fresh Viper (qualgen/cli.go line 501), and Cobra's completion command is disabled (line 121).
- The consumer invocations re-enumerated at this commit are `qualgen report --out .`, `QUALGEN_QUALITY_WRITER=ci qualgen report --out . --write` (assay-qualgen workflow in .github/workflows, ci/staged-workflows and tools/ci-load/activation), `qualgen --version` (release.yml) and `qualgen init` (report-packs doc). The legacy-forms test exercises each of them (cli_test.go lines 355-356, 376, 394; init dry-run at line 300).
- Every flag default in the delivery diff matches its old FlagSet default (repo ".", root ".", block-min DefaultBlockMin, churn-window-days DefaultChurnWindowDays, the rest "" or false).
- A binary built from 16831ecad72b, run with an empty HOME: `--help`, `-help`, `help mine`, `help pr`, `mine --help` and `pr --help` exited 0; `--version`, `-version` and `version` printed `dev` and exited 0; `completion bash`, an unknown mode and `report --nope` exited 2 with the unknown-mode or unknown-flag message.

RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound through the env-only setting quality-writer (env QUALGEN_QUALITY_WRITER, no flag, no default) @ qualgen/cli.go:226 — this is the same authority the old code used (getenv(ciWriterEnv) == ciWriterToken, before 8122f1904). The new binding has no flag source, so `--quality-writer=ci` is refused (cli_test.go line 437). Unset and empty both resolve to "", which does not authorize. The CI workflows set exactly QUALGEN_QUALITY_WRITER=ci.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35 — the old dispatcher and Go's flag package both exited 2 on a usage error (the delivery replaced `return 2` lines), and cli-contract.md line 23 says an unknown input exits 2. The binary smoke run above observed 2.
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22 — both are unchanged by the delivery and are still wired as the mine defaults (cli.go lines 190-191), the same as in the old FlagSet. They are reversible metric knobs.

**VERIFY: PASS** — 9/9 rows exit 0 (row 9 vacuous at merged main, #1915); gate: model

### Non-implementer verifier re-run — 2026-10-18 claude-opus-5-5 verifier at 6dfb616ef546 (9/9 rows exit 0; mutation 8/8 caught; consumers row vacuous at merged main)

Verification-Attestation: medici-finance/assay#3393 run=996d6172f1e379c3ba0f0fdec4bc34e6ac479767c5af9b32479e8f5a70222b4c source=6dfb616ef5463fa886e89ab7b07803d30006c58a brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Fresh non-implementer run on merged main 6dfb616ef546, in a detached home, offline (KUBECONFIG=/dev/null), with go1.27.2 darwin/arm64 and statusgen v1.0.49. The admission check passed before the first row and again after this section was written. qualgen changed after the 2026-10-16 run: commit 771e3144e (PR #3226) added the mine settings fix-source and defect-labels in cli.go and updated three legacy-form expectations in cli_test.go, and commit 35c5ff081 (PR #3294) added a refix test. So this run re-checks the owned command tree as it stands now. Every row ran verbatim. Row 4 (muhar -j 1) mutates files in place, so it ran alone. After every row, git status in the home was empty, ignored files included. This brief is gate: model with every risk field "no".

| # | Command | Expected | Observed | Run |
|---|---|---|---|---|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | exit 0; one PASS line for the help-offline test | exit 0; the log held exactly one `--- PASS: TestCLIHelpOffline (0.00s)` line and `ok github.com/medici-finance/assay/qualgen 0.148s`; zero FAIL or SKIP lines | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | exit 0; one PASS line for the config-flow test | exit 0; the log held exactly one `--- PASS: TestCLIConfigFlow (0.01s)` line and `ok github.com/medici-finance/assay/qualgen 0.165s`; zero FAIL or SKIP lines | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | exit 0; one PASS line for the legacy-forms test | exit 0; the log held exactly one `--- PASS: TestCLILegacyForms (0.01s)` line and `ok github.com/medici-finance/assay/qualgen 0.184s`; zero FAIL or SKIP lines | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` | exit 0; last line `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N = the spec's mutation count | exit 0; `Harness healthy: baseline GREEN, positive control CAUGHT.`; last line `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`; the spec lists 8 mutations, so N = 8. Caught: help after a config read (2: the writer variable read before parsing, a root pre-run hook reading the environment), an undeclared config key binding (2: mine repo from an environment variable, a resolver reading every environment name), a dropped legacy form (3: single-dash Go-flag spellings, the pr positional number, a bare release tag on --version) and a reopened completion entrypoint (1) | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 5 | `cd qualgen && go test -count=1 ./...` | exit 0; every pre-existing test passes | exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 15.408s` | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 6 | `cd qualgen && GOOS=windows go vet .` | exit 0; compiles for Windows | exit 0; no output | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | exit 0; owner-migrated test PASS | exit 0; printed `--- PASS: TestCLIOwnerMigrated (2.71s)`; `ok github.com/medici-finance/assay/tools/desk/internal/clicontract 2.826s` | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | exit 0; every floor seed passes | exit 0; last line `seed passes=26` | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |
| 9 | `statusgen --root . --consumers` | exit 0; no consumer routing disproved | exit 0; `consumers: no brief files in the diff against 6dfb616ef5463fa886e89ab7b07803d30006c58a — nothing to corroborate`. At merged main the diff is empty (the known shape, #1915), so this row is vacuous: it disproves nothing and corroborates nothing | 2026-10-18 assay-verifier-app[bot] (claude-opus-5-5 verifier) |

Additional checks at 6dfb616ef546 (the brief's Review note: legacy-form coverage against the consumers, and the old parser gone):
- The non-test Go files in qualgen have no Go flag package import and no flag.NewFlagSet or flag.Parse. They also have no AutomaticEnv, no config search and no global Viper call. Each invocation builds its own Viper (viper.NewWithOptions at qualgen/cli.go line 505). Cobra's completion command is disabled (DisableDefaultCmd at line 121).
- The consumer run lines found again at this commit: `report --out .` and `QUALGEN_QUALITY_WRITER=ci … report --out . --write` (the assay-qualgen workflow in .github/workflows, its ci/staged-workflows twin and tools/ci-load/activation), `qualgen --version` (release.yml) and `qualgen init` (report-packs doc). The legacy-forms and config-flow tests exercise each of these forms. The new defect-labels default from PR #3226 is folded into the three mine expectations.
- A binary built from 6dfb616ef546 into scratch outside the home, run with an empty HOME and an XDG_CONFIG_HOME that does not exist: `--help`, `-help`, `help mine`, `mine --help` and `pr --help` exited 0. `--version`, `-version` and `version` exited 0, printing `dev`. `completion bash` and an unknown mode exited 2 with `unknown mode "…" (want one of: mine, report, pr, check, sweep, init)`. `report --nope` exited 2 with `unknown flag: --nope`.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904) plus the later qualgen changes in the owned command tree, up to 6dfb616ef546.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (env QUALGEN_QUALITY_WRITER, no flag, no default) @ qualgen/cli.go:230. This is the same authority the pre-migration code used (getenv(ciWriterEnv) == ciWriterToken). The binding has no flag source, so `--quality-writer=ci` is refused as an unknown flag (cli_test.go line 437). Unset and empty both resolve to "", which does not authorize. The CI workflows set exactly QUALGEN_QUALITY_WRITER=ci.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher and Go's flag package both exited 2 on a usage error, and cli-contract.md line 23 says an unknown input exits 2. The binary smoke run above observed 2.
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration left both unchanged; they are still the mine defaults (cli.go lines 190-191), as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It ranks last: it is a reversible label filter for the offline defect trace, active only with fix-source. Deriving it belongs to that change's own brief, not this migration.

**VERIFY: PASS** — 9/9 rows exit 0 at 6dfb616ef546 (row 9 vacuous at merged main, #1915); gate: model

### Non-implementer verifier re-run — 2026-10-21 claude-opus-5-5 verifier at 48532629922d (8/9 rows exit 0; row 4 could-not-check: mutation harness broken at merged main)

Verification-Attestation: medici-finance/assay#3954 run=35cbb26f44f70a5c1d7ac9e627143f5ee9907d5994d88c3470a3876d0a94642d source=48532629922d99cb26077c8baa2ea901af811110 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Fresh non-implementer run on merged main 48532629922d in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly), go1.27.2 darwin/arm64, statusgen v1.0.54. The admission check passed before the first row and again after this section was written. qualgen has no commit since the 2026-10-18 run at 6dfb616ef546; the tools that rows 4, 7 and 8 drive did change (muhar in #3272, clicontract and the regression floor in later commits), so this run re-checks them. Every row ran verbatim; row 4 ran alone because muhar mutates files in place. After every row, git status in the home was empty, ignored files included. This brief is gate: model with every risk field "no".

| # | Command | Expect | Observed | Date | Runner |
|---|---|---|---|---|---|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | exit 0; one PASS line for the help-offline test | exit 0; the log held exactly one `--- PASS: TestCLIHelpOffline (0.01s)` line and `ok github.com/medici-finance/assay/qualgen 0.269s`; zero FAIL lines | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | exit 0; one PASS line for the config-flow test | exit 0; the log held exactly one `--- PASS: TestCLIConfigFlow (0.01s)` line and `ok github.com/medici-finance/assay/qualgen 0.223s`; zero FAIL lines | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | exit 0; one PASS line for the legacy-forms test | exit 0; the log held exactly one `--- PASS: TestCLILegacyForms (0.04s)` line and `ok github.com/medici-finance/assay/qualgen 0.271s`; zero FAIL lines | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` | exit 0 and last line `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N = the spec's mutation count | could-not-check: the harness broke before any mutation was judged. exit 1 (muhar itself exit status 2), twice. The baseline printed `ok github.com/medici-finance/assay/qualgen`, then `HARNESS BROKEN — run discarded.` and `positive control could not be validated (mutated package does not compile)`. The compile check is the build muhar derives since #3272: the spec's test command starts with a cd into the qualgen module, which the derivation does not parse, so muhar falls back to building the package path relative to tools/desk and go reports `directory ../../qualgen outside main module or its selected dependencies`. No Totals line was printed. Instrument defect, not a qualgen finding | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `cd qualgen && go test -count=1 ./...` | exit 0; every pre-existing test passes | exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 17.539s` | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | `cd qualgen && GOOS=windows go vet .` | exit 0; compiles for Windows | exit 0; no output | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | exit 0; owner-migrated test PASS | exit 0; printed `--- PASS: TestCLIOwnerMigrated (4.31s)`; `ok github.com/medici-finance/assay/tools/desk/internal/clicontract 4.487s` | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | exit 0; every floor seed passes | exit 0; last line `seed passes=26` | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | `statusgen --root . --consumers` | exit 0; no consumer routing disproved | exit 0; `consumers: no brief files in the diff against 48532629922d99cb26077c8baa2ea901af811110 — nothing to corroborate`. At merged main the diff is empty (the known shape, #1915), so this row is vacuous: it disproves nothing and corroborates nothing | 2026-10-21 | assay-verifier-app[bot] @ 48532629922d99cb26077c8baa2ea901af811110 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row accounting: 9 required rows; 8 checked-clean (rows 1-3 and 5-9, row 9 vacuous); 0 checked-failed; 1 could-not-check (row 4).

Supplemental diagnosis for row 4 (earns no credit): the derived build command alone, run from tools/desk (go test -vet=off -c -o /dev/null ./../../qualgen), fails with the same `outside main module` message. The same spec and the same qualgen tree, driven by the muhar source from 6dfb616ef546 (before #3272) in a scratch copy outside the home, exited 0 with `Harness healthy: baseline GREEN, positive control CAUGHT.` and `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.` (the spec holds 1 control and 8 mutations). This spec is the only mutation spec in the tree whose test command starts with a cd. A muhar fix (derive the build in the test command's directory) or a spec build field restores the row; either needs a fresh dispatch after it lands.

Risk-bearing values. Enumeration over the delivery diff (8122f1904) and later qualgen changes up to 48532629922d; qualgen is unchanged since 6dfb616ef546, so the set is the 2026-10-18 one, with every line re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (env QUALGEN_QUALITY_WRITER, no flag, no default) @ qualgen/cli.go:230. This is the same authority the pre-migration code used (getenv(ciWriterEnv) == ciWriterToken). With no flag source, a quality-writer flag is refused as unknown; unset and empty both resolve to "", which does not authorize. The CI workflows set exactly QUALGEN_QUALITY_WRITER=ci.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher and Go's flag package both exited 2 on a usage error, and cli-contract.md line 23 says an unknown input exits 2.
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration left both unchanged and they are still the mine defaults (cli.go lines 190-191), as in the old FlagSet. Reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. Added by PR #3226 after this brief's delivery, outside this brief's contract; a reversible label filter active only with fix-source. Its derivation belongs to that change's own brief.

**VERIFY: BLOCKED** — 8/9 rows exit 0, 0 failed, row 4 could-not-check (muhar derived-build regression from #3272 breaks the harness for this cross-module spec); gate: model

### Citation addendum — 2026-10-22 (no row run again; cites the blocker for the 2026-10-21 section)

This addendum is append-only. It changes nothing in the sections above, and no Verify row was run for it. It records the blocker issue that the section "Non-implementer verifier re-run — 2026-10-21 claude-opus-5-5 verifier at 48532629922d (8/9 rows exit 0; row 4 could-not-check: mutation harness broken at merged main)" names but does not cite.

Blocker: row 4 could-not-check is tracked on #4117 (muhar: a spec test command starting with cd breaks the derived build since #3272); re-dispatch once it lands. #4117 is open. Its text names the same cause recorded in row 4 and the supplemental diagnosis of the 2026-10-21 section: the derived build does not follow a leading cd, falls back to the bare-package build relative to tools/desk, and go reports `directory ../../qualgen outside main module or its selected dependencies`. Its done-when list has this brief re-dispatched for verification once the fix lands, with row 4 run again as written.

The 2026-10-21 section's rows, row accounting and risk-bearing values stand as recorded.

**VERIFY: BLOCKED** — 8/9 rows exit 0, 0 failed, row 4 could-not-check (muhar derived-build regression from #3272, tracked on #4117); gate: model
### Non-implementer verifier re-run — 2026-10-27 claude-opus-5-5 verifier at 79e67f655798 (8/9 rows exit 0; row 4 harness still broken at merged main, #4117 open)

Fresh non-implementer run on merged main 79e67f655798 in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local), go1.27.2 darwin/arm64, statusgen v1.0.63. The admission check passed before the first row. The witness below is the bytes `statusgen verifyrun --fail-first --base 5a657ba5824d` wrote, copied unchanged. The base is the parent of the delivering merge 8122f1904 (#3152), read from the forge. The tool reported no risk-bearing row in this table, so every row reads not-selected at base. This brief is gate: model with every risk field "no". qualgen has no commit since 6dfb616ef546. The muhar source has no code change since the 2026-10-21 run (only its README and an anchors test changed), and #4117 is still open.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` | fail exit=1 | sha256:21cde9ae4fbe | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:5349484605a4 | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:5ba21151501c | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:469d3a36d825 | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:4492200b4ea7 | 2026-10-27 | assay-verifier-app[bot] @ 79e67f655798 (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=79e67f655798 |
Verification-Attestation: medici-finance/assay#4693 run=f8f14b7f67d06c45d04e0ed18cce33be5200372b15bcfee3a1a14379dd829e3e source=79e67f655798746322990d3f8da19cbef8bd1218 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: exit 1. muhar's own exit status was 2. The baseline printed `ok github.com/medici-finance/assay/qualgen`, then the derived compile check failed with `directory ../../qualgen outside main module or its selected dependencies` and `FAIL ./../../qualgen [setup failed]`, then `HARNESS BROKEN — run discarded.` and `positive control could not be validated (mutated package does not compile) — discard the run`. No Totals line was printed and no mutation was judged. This is the same instrument defect the 2026-10-21 section recorded and #4117 tracks: the build muhar derives does not follow the spec's leading cd into the qualgen module. It is not a qualgen finding.
- Row 5: exit 0; 11 `ok` package lines and no FAIL line.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed one PASS line for TestCLIOwnerMigrated.
- Row 8: exit 0; last line `seed passes=26`.
- Row 9: exit 0. The home's brief was unchanged when the row ran, so the diff against merged main was empty and the row is vacuous (the known shape, #1915).

The row 4 detail and the row 5, 7 and 8 lines come from a supplemental re-run of those exact commands in the same home straight after the witness. That re-run earns no credit; it only shows what the digests stand for. After every run, git status in the home showed only this brief changed, ignored files included.

Row accounting: 9 required rows. 8 checked-clean (rows 1-3 and 5-9; row 9 vacuous). 0 failed acceptance obligations. 1 could-not-check: row 4. Its witness reads fail exit=1, but the harness discarded itself before any mutation was planted, so the row gives no acceptance result. Row 4 needs a muhar fix, or a build field in the spec, then a fresh dispatch once that lands.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904) and later qualgen changes up to 79e67f655798. qualgen is unchanged since 6dfb616ef546, so the set matches the earlier sections. Every line was re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (env QUALGEN_QUALITY_WRITER, no flag, no default) @ qualgen/cli.go:230. The pre-migration code at 5a657ba5824d used the same authority (getenv(ciWriterEnv) == ciWriterToken, report.go line 47). The binding has no flag source, so a quality-writer flag is refused as an unknown flag (cli_test.go line 437). Unset and empty both resolve to "", which does not authorize. The CI workflow sets exactly QUALGEN_QUALITY_WRITER=ci.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error (main.go lines 37 and 59 at 5a657ba5824d), as Go's flag package does. cli-contract.md line 23 says an unknown input exits 2.
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults (cli.go lines 190-191), as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

**VERIFY: BLOCKED** — 8/9 rows exit 0, 0 acceptance obligations failed, row 4 could-not-check (the muhar derived-build regression from #3272 still breaks the harness for this cross-module spec, tracked on #4117); gate: model
### Non-implementer verifier re-run — 2026-10-29 claude-opus-5-5 verifier at 1304d40f5c32 (8/9 rows exit 0; row 4 harness still broken at merged main, #4117 open)

Fresh non-implementer run on merged main 1304d40f5c32 in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, no forge token in the run environment), go1.27.2 darwin/arm64, statusgen v1.0.65. The admission check passed before the first row and again after this section was written. The witness below is the bytes `statusgen verifyrun` wrote, unchanged. qualgen has no commit since 6dfb616ef546. Since the 2026-10-27 run, muhar moved to the shared CLI adapter (b11eb73f4) and gained version flags (794c18f85); neither commit touches the derived build that #4117 describes, and the mutation spec is unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` | fail exit=1 | sha256:545010f744b0 | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:630dcc780185 | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:927fa0395e1f | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:0d2e849a35d8 | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:ec256dd0157f | 2026-10-29 | assay-verifier-app[bot] @ 1304d40f5c32 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4911 run=59245165dea152d266e9bf5ace08c01c80393895c4e00278953e2919d776d1c1 source=1304d40f5c32cae5136e87f6b1f0cbe5a008c72a brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: exit 1. muhar's own exit status was 2. The baseline printed `ok github.com/medici-finance/assay/qualgen`, then the derived compile check failed with `directory ../../qualgen outside main module or its selected dependencies` and `FAIL ./../../qualgen [setup failed]`, then `HARNESS BROKEN — run discarded.` and `positive control could not be validated (mutated package does not compile) — discard the run`. No mutation was planted or judged.
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 12.286s`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated (2.70s)`.
- Row 8: exit 0; last line `seed passes=26`.
- Row 9: exit 0. The home's brief was unchanged when the row ran, so the diff against merged main was empty and the row is vacuous (the known shape, #1915).

The row 4 detail and the row 5, 7 and 8 lines come from a supplemental re-run of those exact commands in the same home straight after the witness. That re-run earns no credit; it only shows what the digests stand for. After every run, git status in the home showed only this brief changed, ignored files included.

Row accounting: 9 required rows. 8 checked-clean (rows 1-3 and 5-9; row 9 vacuous). 0 failed acceptance obligations. 1 could-not-check: row 4. Its witness reads fail exit=1, but the harness discarded itself before any mutation was planted, so the row gives no acceptance result. Row 4 needs the muhar fix tracked on #4117 (open, checked 2026-10-29), or a build field in the spec, then a fresh dispatch once that lands.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904) and later qualgen changes up to 1304d40f5c32. qualgen is unchanged since 6dfb616ef546, so the set matches the earlier sections. Every line was re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (env QUALGEN_QUALITY_WRITER, no flag, no default) @ qualgen/cli.go:230. The pre-migration code at 5a657ba5824d used the same authority (getenv(ciWriterEnv) == ciWriterToken, report.go line 47). The binding has no flag source, so a quality-writer flag is refused as an unknown flag (cli_test.go line 437); unset and empty both resolve to "", which does not authorize the committed-view write.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error (main.go lines 37 and 59 at 5a657ba5824d), as Go's flag package does. cli-contract.md line 23 says an unknown input exits 2.
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults (cli.go lines 190-191), as in the old FlagSet (mine.go lines 31-32 at 5a657ba5824d). They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

**VERIFY: BLOCKED** — 8/9 rows exit 0, 0 acceptance obligations failed, row 4 could-not-check (the muhar derived-build regression from #3272 still breaks the harness for this cross-module spec, tracked on #4117); gate: model

### Non-implementer verifier re-run — 2026-11-06 claude-opus-5-5 verifier at bc078e9179c8 (8/9 rows exit 0; row 4 mutation harness still broken at merged main, #4117)

Fresh non-implementer run on merged main bc078e9179c8 in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the run environment, normal HOME), go1.27.2 darwin/arm64, statusgen v1.0.75, git 2.56.0. `deskdispatch --check-verifier` admitted the run (exit 0) before the first row and again after this section was written. The witness below is the bytes `statusgen verifyrun` wrote, unchanged. No row is classed check:ci, so no container bracket applies. qualgen has no commit since 6dfb616ef546 (its last change, 35c5ff081, predates the 2026-10-29 run). The muhar command and the desktools-v2-19 mutation spec have no commit since the 2026-10-29 run; the commits since then that touch the clicontract mutations directory change other briefs' specs only. No commit on main names #4117 as fixed.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` | fail exit=1 | sha256:f4bb7cd9a1cb | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:a0f69ac41d02 | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:e95b3f26ae1f | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:87e9f739ff31 | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:aa21a4eea11a | 2026-11-06 | assay-verifier-app[bot] @ bc078e9179c8 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5618 run=2546c2f3381bc67c1a05c9e17c0526036e860fcc6911e97f714d5d0be43da010 source=bc078e9179c862dde02b367d35177f8ffdf1b421 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log carried exactly one top-level PASS line for its test.
- Row 4: exit 1. muhar's own exit status was 2. The baseline printed `ok github.com/medici-finance/assay/qualgen`, then the derived compile check failed with `directory ../../qualgen outside main module or its selected dependencies` and `FAIL ./../../qualgen [setup failed]`, then `HARNESS BROKEN — run discarded.` and `positive control could not be validated (mutated package does not compile) — discard the run`. No Totals line was printed and no mutation was planted or judged. This is the instrument defect the 2026-10-21 and later sections recorded (#4117): the build muhar derives does not follow the spec's leading cd into the qualgen module. It is not a qualgen finding.
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 6.901s`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated (1.66s)`.
- Row 8: exit 0; last line `seed passes=26`.
- Row 9: exit 0. verifyrun appended the witness only after every row ran, so the home's brief matched merged main when the row ran; the diff was empty and the row is vacuous (the known shape, #1915).

The row 4 detail and the row 5, 7 and 8 lines come from a supplemental re-run of those exact commands in the same home straight after the witness, with logs written outside the home. That re-run earns no credit; it only shows what the digests stand for. After every run, git status in the home (ignored files included) showed only this brief changed.

`statusgen verifyrun --check` on this brief: exit 1, `8 pass, 1 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit`; the fail is row 4's witness.

Fail-first: the selection set is empty. The brief-wide risk block is all "no", and none of the 9 Verify rows' Command or Expect text matches the risk-bearing row tag (risk-bearing, live, mutating or end-to-end) that statusgen's fail-first selection uses (riskBearingRowRe @ statusgen/unrun.go:106, applied in failFirstRiskyIDs @ statusgen/failfirst.go:131). No row is risk-bearing, so no base run is owed.

Row accounting: 9 required rows. 8 checked-clean (rows 1-3 and 5-9; row 9 vacuous). 0 failed acceptance obligations. 1 could-not-run: row 4. Its witness reads fail exit=1, but the harness discarded itself before any mutation was planted, so the row gives no acceptance result. Row 4 needs the muhar fix tracked on #4117, or a build field in the spec, then a fresh dispatch once that lands.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904, #3152) and later qualgen changes up to bc078e9179c8. qualgen is unchanged since 6dfb616ef546, so the set matches the earlier sections. Every line below was re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (env QUALGEN_QUALITY_WRITER, no flag, no default) @ qualgen/cli.go:230. The pre-migration code at 5a657ba5824d used the same authority (getenv(ciWriterEnv) == ciWriterToken, report.go line 47). The binding has no flag source, so a quality-writer flag is refused as an unknown flag; unset and empty both resolve to "", which does not authorize the committed-view write.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error, as Go's flag package does. cli-contract.md line 23 says an unknown input exits 2 (ExitUsage).
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults, as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

**VERIFY: BLOCKED** — 8/9 rows exit 0, 0 acceptance obligations failed, row 4 could-not-run (the muhar derived-build defect tracked on #4117 still discards the harness for this cross-module spec); gate: model
### Non-implementer verifier re-run — 2026-11-17 claude-opus-5-5 verifier at 6f3592da5f19 (row 4 mutation 8/8 caught; row 8 floor seed red on this host from installed deskdecision on PATH)

Fresh non-implementer run on merged main 6f3592da5f19 in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the run environment, the declared verifier Git environment), go1.27.4 darwin/arm64, statusgen v1.0.86, git 2.56.1. `deskdispatch --check-verifier` admitted the run (exit 0) before the first row and again after the rows. The witness below is the bytes `statusgen verifyrun --dry-run --timeout 30m` printed, copied unchanged; the home's brief was not touched while the rows ran. No row is classed check:ci, so no container bracket applies. Why this re-run: the muhar leading-cd defect that blocked row 4 in the four earlier runs is fixed on main by #6785 (muhar commit 7ecd526bc; merge 3247fcb9c is an ancestor of this source). qualgen's only commit since the 2026-11-06 run is the go.mod toolchain line (5e9b6865e, toolchain go1.27.4); the desktools-v2-19 mutation spec is unchanged.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-19.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:1ddd967694c4 | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:871f4e092df1 | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:a84fc5be7773 | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | fail exit=1 | sha256:7228b30014fa | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:5a8fa1b3cbcf | 2026-11-17 | assay-verifier-app[bot] @ 6f3592da5f19 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6787 run=1ddea9c34b7056fad6eab73c523fa88511564e28666c08b7c947d5e2cadf9e7a source=6f3592da5f192397524dff2b306bc3e298d84ff2 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: exit 0. The command reads n = 8 from the spec (jq), requires muhar's own exit 0, and then requires muhar's last line to equal the Totals string for n, so exit 0 means the last line was `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.` The spec holds 8 mutations: help after a config read (2), an undeclared config key binding (2), a dropped legacy form (3) and a reopened completion entrypoint (1).
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 13.595s`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated (10.68s)`.
- Row 8: exit 1. 18 floor seeds passed, then the deskdispatch seed TestDecisionChildReceivesTheMintedRoleTokenInItsEnvironment failed in its go-binary subtest: `decisionauth_test.go:138: the fake decision child left no record — it never ran`. The legacy-script subtest passed. The floor stopped there, so no `seed passes=` line was printed.
- Row 9: exit 0; `consumers: no brief files in the diff against 6f3592da5f192397524dff2b306bc3e298d84ff2 — nothing to corroborate`. The diff at merged main is empty, so this row is vacuous (the known shape, #1915).

The row 5, 7, 8 and 9 lines come from a supplemental re-run of those exact commands in the same home straight after the witness, with logs written outside the home. That re-run earns no credit; it only shows what the digests stand for. A supplemental re-run of row 4 to print muhar's output was refused by the host's command safety check (the row's own trap removes its temp file) and no other route to it was tried. After every run, git status in the home was empty, ignored files included.

Row 8 diagnosis (supplemental, no acceptance credit). The failing seed is not in qualgen. In its go-binary case the test helper plantGoClaimChild prepends a temp directory to the host PATH and restores exec.LookPath. deskdispatch resolves the decision helper on PATH first (goDecisionBinary = "deskdecision", tools/desk/cmd/deskdispatch/dispatch.go line 113, issue 6131). On this host the installed desk-tools v1.0.86 puts deskdecision on PATH (the house shim and /opt/desk-tools/bin), so the dispatcher picks the real port and never runs the test's fake tools/decision-issue.sh. The decision gate printed `decision-gate OK: (no output), authenticated by the desk role credential (resolved by deskdecision)` and the fake left no record. The same single test run through floor-go.sh failed with the host PATH and passed (both subtests) with only those two directories left out of PATH. The whole floor, run with that PATH, exited 0 with `seed passes=26`. So the seed depends on what the host has installed: it fails on any host with a desk-tools release that ships deskdecision on PATH. That is a test isolation defect in the deskdispatch tests, not in this brief's work. The 2026-11-06 run passed row 8 on statusgen v1.0.75.

Fail-first: the selection set is empty. Every field in the brief's risk block is "no", and no Verify row's Command or Expect text matches the risk-bearing row tag (risk-bearing, live, mutating or end-to-end) that statusgen's fail-first selection uses (riskBearingRowRe @ statusgen/unrun.go:106, applied in failFirstRiskyIDs @ statusgen/failfirst.go:182). No row is risk-bearing, so no base run is owed.

Row accounting: 9 required rows. 8 checked-clean (rows 1-7 and 9; row 4 is the first credited mutation run since 2026-10-18; row 9 vacuous). 1 could-not-check: row 8. Its witness reads fail exit=1, but the red seed tests the deskdispatch decision gate, not qualgen, and it is red only because the host's installed deskdecision is on PATH. With that binary off PATH every seed passes. No acceptance obligation of this brief failed on its own merits. Row 8 needs one of two things. Either deskdispatch's decision-child test gets isolated from the host PATH, or row 8 is re-run on a host whose PATH carries no desk-tools deskdecision, such as the verify-runner container lane. Either needs a fresh dispatch.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904, #3152) and later qualgen changes up to 6f3592da5f19. The only qualgen change since 6dfb616ef546 is the go.mod toolchain line, which carries no setting. Every line below was re-read at this commit with git show.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (ciWriterEnv = "QUALGEN_QUALITY_WRITER" @ qualgen/report.go:37; no flag, no default) @ qualgen/cli.go:230. The pre-migration code used the same authority (getenv(ciWriterEnv) == ciWriterToken). The binding has no flag source, so a quality-writer flag is refused as an unknown flag. Unset and empty both resolve to "", which does not authorize the committed-view write.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error, as Go's flag package does, and cli-contract.md says an unknown input exits 2 (ExitUsage).
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults (qualgen/cli.go lines 190-191), as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

Old parser gone, re-checked at 6f3592da5f19: the non-test qualgen Go files have no flag package import and no flag.NewFlagSet, flag.Parse or flag-definition calls. Each invocation builds its own Viper (viper.NewWithOptions @ qualgen/cli.go:505). Cobra's completion command is disabled (DisableDefaultCmd @ qualgen/cli.go:121).

**VERIFY: BLOCKED** — 8/9 rows checked-clean, row 4 mutation `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, 0 acceptance obligations of this brief failed, row 8 could-not-check (the deskdispatch decision-child floor seed resolves the host-installed deskdecision on PATH; passes with it off PATH); gate: model
### Non-implementer verifier re-run — 2026-12-01 claude-opus-5-5 verifier at afc01d2f9a24 (rows 1-8 checked-clean; row 9 could-not-check: consumers row cannot fail post-merge)

Fresh non-implementer run on merged main afc01d2f9a24 in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the run environment, the declared verifier Git environment), go1.27.4 darwin/arm64, statusgen v1.0.96, git 2.56.1. `deskdispatch --check-verifier` admitted the run (exit 0, attestation #7942) before the first row and again after this section was written. The witness below is the bytes `statusgen verifyrun --dry-run --timeout 30m` printed, copied unchanged; the home's brief was not touched while the rows ran. No row is classed check:ci, so no container bracket applies. Why this re-run: the 2026-11-17 run held row 8 on the host-PATH floor seed defect (#6791, now closed), and the later run at 567f05b8d75f on Evidence PR #6810 left no admitted home for its outcome record. qualgen changed since 6f3592da5f19: check gained versioned JSON output and two declared bool settings (json, literal-paths), with tests.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-19.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:217e5bc0902d | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:3094540f73a5 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:2a08c7a38ba9 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:7dc483ef9e30 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:1ef753535281 | 2026-12-01 | assay-verifier-app[bot] @ afc01d2f9a24 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7942 run=5c6deef74f8b7bdfccb061028db15509d47fc20d97e01fee06cf836767cf1224 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: exit 0. The command reads n = 8 from the spec (jq), requires muhar's own exit 0, and then requires muhar's last line to equal the Totals string for n, so exit 0 means the last line was `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 18.318s`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated (10.40s)`.
- Row 8: exit 0; the floor ended `seed passes=26`, with the host PATH unchanged (the installed desk-tools deskdecision still on it).
- Row 9: exit 0; `consumers: no brief files in the diff against afc01d2f9a2450a9ae6bbafa67fe36e7640178ff — nothing to corroborate`.

The row 4 detail and the row 5, 7, 8 and 9 lines come from a supplemental re-run in the same home straight after the witness, with logs written outside the home: rows 5, 7, 8 and 9 as written, and row 4's muhar invocation run directly with its output kept in a file. That re-run earns no credit; it only shows what the digests stand for. After every run, git status in the home was empty, ignored files included.

Credit: `statusgen verifyrun --bracket-digest --witness <witness file> --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` exited 2 with `carries no Admission-Bracket: line, so there is nothing to check`; no credit line printed. This host run has no admission bracket, so its credit is unchecked.

Row 9 disposition. The witness records pass exit=0, but the row produced no verdict on its Expect. Run at merged main without a pinned base, the consumers check diffs the tree against itself, finds no brief files and corroborates nothing, so it cannot fail post-merge. Under rule 37 a row that produced no verdict is could-not-check: it is not a pass, and nothing it showed is a failure. The row definition is unchanged at this source. The repair (a pinned base for the post-merge run, or an equivalent check definition) is tracked on #6811, which is open.

Fail-first: the selection set is empty. Every field in the brief's risk block is "no", and no Verify row's Command or Expect text matches the risk-bearing row tag (risk-bearing, live, mutating or end-to-end) that statusgen's fail-first selection uses (riskBearingRowRe @ statusgen/unrun.go:108, applied in failFirstRiskyIDs @ statusgen/failfirst.go:180). No row is risk-bearing, so no base run is owed.

Row accounting: 9 required rows. 8 checked-clean (rows 1-8). 1 could-not-check: row 9 (cannot fail post-merge, #6811). 0 acceptance obligations failed.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904, #3152) and later qualgen changes up to afc01d2f9a24. Since 6f3592da5f19 the qualgen CLI gained two check settings, json and literal-paths (both bool, default false, flag only, qualgen/cli.go lines 282-283); they are reversible output switches outside this brief's contract. Every line below was re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (ciWriterEnv = "QUALGEN_QUALITY_WRITER" @ qualgen/report.go:37; no flag, no default) @ qualgen/cli.go:230. The pre-migration code used the same authority (getenv(ciWriterEnv) == ciWriterToken). The binding has no flag source, so a quality-writer flag is refused as an unknown flag. Unset and empty both resolve to "", which does not authorize the committed-view write.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error, as Go's flag package does, and cli-contract.md says an unknown input exits 2 (ExitUsage).
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults (qualgen/cli.go lines 190-191), as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

Old parser gone, re-checked at afc01d2f9a24: the non-test qualgen Go files have no flag package import and no flag.NewFlagSet or flag.Parse calls. Each invocation builds its own Viper (viper.NewWithOptions @ qualgen/cli.go:509). Cobra's completion command is disabled (DisableDefaultCmd @ qualgen/cli.go:121) and completion requests are refused (refuseCompletionRequests @ qualgen/cli.go:149).

**VERIFY: BLOCKED** — 8/9 rows checked-clean, row 4 mutation `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, 0 acceptance obligations failed, row 9 could-not-check (the post-merge consumers row has no pinned base and cannot fail, #6811); gate: model

### Non-implementer verifier re-run — 2026-12-05 claude-opus-5-5 verifier at 9354d68a5d0c (rows 1-8 checked-clean; row 9 deferred: consumers row cannot fail post-merge, #6811)

Fresh non-implementer run on merged main 9354d68a5d0c in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the run environment, the declared verifier Git environment), go1.27.4 darwin/arm64, statusgen v1.0.98, git 2.56.1. `deskdispatch --check-verifier` admitted the run (exit 0, attestation #8460) before the first row and again after this section was written. The witness below is the bytes `statusgen verifyrun --fail-first --delivering-commit 8122f1904aab --dry-run --timeout 30m` printed, copied unchanged; the home's brief was not touched while the rows ran. No row is classed check:ci, so no container bracket applies. qualgen has no commit since afc01d2f9a24. Since that run, muhar gained an internal direct build mode and starts every test command through one helper (ca21676535, a13bc4c7cc), and the regression floor gained one guard line for the desk-tools/53 rename (68e9cf01df). The desktools-v2-19 mutation spec is unchanged.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-19.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:b1da5c28f270 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:1e66b0ec4958 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:1ae7efb6f8d9 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:233aa2e85828 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:7b98bd5abe4b | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Verification-Attestation: medici-finance/assay#8460 run=137dce1449656720050202d0d6c32a27a5657b7d2d8e7e72e78a611dd5524383 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: exit 0. The spec holds 8 mutations. muhar printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 8 CAUGHT lines (help after a config read, two; an undeclared config key binding, two; a dropped legacy form, three; a reopened completion entrypoint, one), and its last line was `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 10.820s`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated (2.66s)`.
- Row 8: exit 0; the floor ended `seed passes=26`.
- Row 9: exit 0; `consumers: no brief files in the diff against 9354d68a5d0cb8e26811f9d399d1569fce5c2370 — nothing to corroborate`.

The row 4 detail and the row 5, 7, 8 and 9 lines come from a supplemental re-run in the same home straight after the witness, with logs written outside the home: rows 5, 7, 8 and 9 as written, and row 4's muhar invocation run directly with its output kept in a file. That re-run earns no credit; it only shows what the digests stand for. After every run, git status in the home was empty, ignored files included.

Credit: `statusgen verifyrun --bracket-digest --witness <witness file> --credit --source 9354d68a5d0cb8e26811f9d399d1569fce5c2370` exited 2 with `carries no Admission-Bracket: line, so there is nothing to check`; no credit line printed. This host run has no admission bracket, so its credit is unchecked.

Row 9 disposition. The witness records pass exit=0, but the row produced no verdict on its Expect. Run at merged main without a pinned base, the consumers check diffs the tree against itself, finds no brief files and corroborates nothing, so it cannot fail post-merge. A row that produced no verdict is not a pass, and nothing it showed is a failure. The row definition is unchanged at this source, and its repair (a pinned base for the post-merge run, or an equivalent check definition, through the acceptance-transition route) is tracked on #6811, which is still open. The row is held on that check definition.

Fail-first: `--fail-first --delivering-commit 8122f1904aab` printed `no risk-bearing row in this table; every row is recorded not-selected at base`, and every Base cell reads `base=- not-selected`. Every field in the brief's risk block is "no", and no Verify row's Command or Expect text matches the risk-bearing row tag (risk-bearing, live, mutating or end-to-end) that statusgen's fail-first selection uses (riskBearingRowRe @ statusgen/unrun.go:108, applied in failFirstRiskyIDs @ statusgen/failfirst.go:180). No base run is owed; no base result is claimed.

Row accounting: 9 required rows. 8 checked-clean (rows 1-8). 1 held on check definition: row 9 (cannot fail post-merge, #6811). 0 acceptance obligations failed.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904, #3152) and later qualgen changes up to 9354d68a5d0c. qualgen is unchanged since afc01d2f9a24, so the set matches the 2026-12-01 section. Every line below was re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (ciWriterEnv = "QUALGEN_QUALITY_WRITER" @ qualgen/report.go:37; no flag, no default) @ qualgen/cli.go:230. The pre-migration code used the same authority (getenv(ciWriterEnv) == ciWriterToken). The binding has no flag source, so a quality-writer flag is refused as an unknown flag. Unset and empty both resolve to "", which does not authorize the committed-view write.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error, as Go's flag package does, and cli-contract.md says an unknown input exits 2 (ExitUsage).
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults, as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

Old parser gone, re-checked at 9354d68a5d0c: the non-test qualgen Go files have no flag package import (cli.go imports cobra, pflag and viper) and no flag.NewFlagSet or flag.Parse calls. Each invocation builds its own Viper (viper.NewWithOptions @ qualgen/cli.go:509). Cobra's completion command is disabled (DisableDefaultCmd @ qualgen/cli.go:121) and completion requests are refused (refuseCompletionRequests @ qualgen/cli.go:149).

**VERIFY: BLOCKED** — 8/9 rows checked-clean, row 4 mutation `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, 0 acceptance obligations failed, row 9 held on check definition (the post-merge consumers row has no pinned base and cannot fail, #6811); gate: model

### Non-implementer verifier re-run — 2026-12-06 claude-opus-5-5 verifier at acf60c2b823d (rows 1-3 and 5-8 checked-clean; row 4 held: amended after delivery without an acceptance transition; row 9 held: consumers row cannot fail post-merge, #6811)

Fresh non-implementer run on merged main acf60c2b823d in a detached home, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, no forge credential in the run environment, the declared verifier Git environment), go1.27.4 darwin/arm64, statusgen v1.0.98, git 2.56.1. `deskdispatch --check-verifier` admitted the run (exit 0, attestation #8583) before the first row and again after this section was written. The witness below is the bytes `statusgen verifyrun --fail-first --delivering-commit 8122f1904aab --dry-run --timeout 30m` printed, copied unchanged; the home's brief was not touched while the rows ran. No row is classed check:ci, so no container bracket applies. qualgen, muhar, the clicontract package and the regression floor are unchanged since 9354d68a5d0c, and the desktools-v2-19 mutation spec still holds 8 mutations. Why this re-run: to record row 4 against the post-delivery amendment of this brief's Verify table, under the driver's ruling below.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-19.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | pass exit=0 | sha256:27da397eb69a | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 | sha256:5eb60598c375 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 | sha256:cd5fab50b591 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 | sha256:d93b71a6af0c | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
| 9 | `statusgen --root . --consumers` | pass exit=0 | sha256:210280493d51 | 2026-12-06 | assay-verifier-app[bot] @ acf60c2b823d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=acf60c2b823d |
Verification-Attestation: medici-finance/assay#8583 run=46ce228f85bb0b9988fb90e83d798cb02bbd90540d2bdf67be92c7dcc887cb0c source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: exit 0 on the amended command. muhar printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 8 CAUGHT lines (help after a config read, two; an undeclared config key binding, two; a dropped legacy form, three; a reopened completion entrypoint, one), and its last line was `Totals: 8 caught, 0 NOT CAUGHT, 0 could-not-mutate.` Held all the same; see the amendment below.
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen 9.152s`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated (4.43s)`.
- Row 8: exit 0; the floor ended `seed passes=26`.
- Row 9: exit 0; `consumers: no brief files in the diff against acf60c2b823d4bb08ac1299e8556ca5042e43b4c — nothing to corroborate`.

The row 4 detail and the row 5, 7, 8 and 9 lines come from a supplemental re-run in the same home straight after the witness, with logs written outside the home: rows 5, 7, 8 and 9 as written, and the delivered row 4 command (`cd tools/desk && go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json`) with its output kept in a file. It exited 0 and printed the muhar lines quoted above. That re-run earns no credit, for any row; it only shows what the digests stand for. After every run, git status in the home was empty, ignored files included.

Credit: `statusgen verifyrun --bracket-digest --witness <witness file> --credit --source acf60c2b823d4bb08ac1299e8556ca5042e43b4c` exited 2 with `carries no Admission-Bracket: line, so there is nothing to check`; no credit line printed. This host run has no admission bracket, so its credit is unchecked.

Row 4 amendment. This brief was delivered by #3152 (squash commit 8122f1904aab, parent 5a657ba5824d) on 2026-10-16; the Verify table at that parent equals the table this brief was authored with (b8ef5c794eff). #5864 (merge 3b0f97a4f47b, 2026-11-08; commits e4c6eec9b18c and a0ce63a7635e) then rewrote row 4's Command, which had run muhar and relied on its exit status, into a command that compares muhar's last line with the Totals string for the spec's mutation count, and appended a matching clause to row 4's Expect. Version stayed at 1 and no acceptance transition was recorded. A diff of the Verify section between 8122f1904aab and acf60c2b823d shows row 4 as the only changed row; rows 1-3 and 5-9 are as delivered. `deskpathguard rederive` (exit 0) reports all 9 rows as from-base with base acf60c2b823d and does not flag the edit. The mechanical closure path refuses both baselines, and no row ran in either probe:
- Delivery 8122f1904aab, base 5a657ba5824d, original b8ef5c794eff, via `statusgen verifyrun --acceptance-record <record> --rows 4 --dry-run`: exit 2, `protected table: current Verify section differs from immutable delivery`.
- #5864 as the re-baselining delivery (delivery 3b0f97a4f47b, base and original 2144fce8d022, the unique merge-base of its parents, whose table equals the delivered one): exit 2, `protected table: original row 4 differs from its delivered definition; a changed original row needs an Acceptance-Transition record and its approval`.
Row 4 disposition: HELD (deferred, human-action) under the driver's ruling, https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206 (medici-finance/assay#7869).
The ruling places this brief in the desktools-v2 row-4 set from #5864, which bumped no version, so option b applies with #5864 treated as the re-baselining delivery. The tools credit that only through an Acceptance-Transition record and its approval, and no such record or approval exists at this source. The observed exit 0 above is not credited. This held record supersedes every earlier PASS credit for row 4 in this Evidence section: the 2026-11-17, 2026-12-01 and 2026-12-05 runs witnessed the amended command, and the 2026-10-16 and 2026-10-18 runs witnessed the delivered command, which the re-baselined row no longer is.

Row 9 disposition. The witness records pass exit=0, but the row produced no verdict on its Expect. Run at merged main without a pinned base, the consumers check diffs the tree against itself, finds no brief files and corroborates nothing, so it cannot fail post-merge. A row that produced no verdict is not a pass, and nothing it showed is a failure. The row definition is unchanged at this source, and its repair is tracked on #6811, which is still open. The row is held on that check definition.

Fail-first: `--fail-first --delivering-commit 8122f1904aab` printed `no risk-bearing row in this table; every row is recorded not-selected at base`, and every Base cell reads `base=- not-selected`. Every field in the brief's risk block is "no", and no Verify row's Command or Expect text matches the risk-bearing row tag that statusgen's fail-first selection uses. No base run is owed; no base result is claimed.

Row accounting: 9 required rows. 7 checked-clean (rows 1, 2, 3, 5, 6, 7 and 8). 2 held: row 4 (human-action, amended after delivery without an acceptance transition, medici-finance/assay#7869) and row 9 (check definition, #6811). 0 acceptance obligations failed.

Risk-bearing values. The enumeration covers the delivery diff (8122f1904, #3152) and later qualgen changes up to acf60c2b823d. qualgen is unchanged since 9354d68a5d0c, so the set matches the 2026-12-05 section. Every line below was re-read at this commit.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (ciWriterEnv = "QUALGEN_QUALITY_WRITER" @ qualgen/report.go:37; no flag, no default) @ qualgen/cli.go:230. The pre-migration code used the same authority (getenv(ciWriterEnv) == ciWriterToken). The binding has no flag source, so a quality-writer flag is refused as an unknown flag. Unset and empty both resolve to "", which does not authorize the committed-view write.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error, as Go's flag package does, and cli-contract.md says an unknown input exits 2 (ExitUsage).
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value, and both are still the mine defaults (qualgen/cli.go lines 190-191), as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. PR #3226 added it after this brief's delivery, so it is outside this brief's contract. It is a reversible label filter and is active only with fix-source. Deriving it belongs to that change's own brief.

Old parser gone, re-checked at acf60c2b823d: the non-test qualgen Go files have no flag package import (cli.go imports cobra, pflag and viper) and no flag.NewFlagSet or flag.Parse calls. Each invocation builds its own Viper (viper.NewWithOptions @ qualgen/cli.go:509). Cobra's completion command is disabled (DisableDefaultCmd @ qualgen/cli.go:121) and completion requests are refused (refuseCompletionRequests @ qualgen/cli.go:149).

**VERIFY: BLOCKED** — 7/9 rows checked-clean, 0 acceptance obligations failed, row 4 held (human-action: Verify row amended by #5864 after delivery with no version bump and no acceptance transition, medici-finance/assay#7869), row 9 held on check definition (the post-merge consumers row has no pinned base and cannot fail, #6811); gate: model

### Non-implementer verifier re-run — 2026-12-19 claude-opus-5-5 verifier at 4c5a5505f6ec (container-netns bracket; 8/9 rows exit 0; row 4 fail in the read-only bracket, medici-finance/assay#9274)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIHelpOffline$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLIConfigFlow$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `f=$(mktemp) && cd qualgen && go test -count=1 -v . -run '^TestCLILegacyForms$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-19.json && n=$(jq -e '.mutations \| length' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap 'rm -f "$o"' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")` | fail exit=1 sandbox=container-netns | sha256:8a11e28f2ce8 | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd qualgen && go test -count=1 ./...` | pass exit=0 sandbox=container-netns | sha256:ebcd8cf15617 | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd qualgen && GOOS=windows go vet .` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/19 go test -count=1 -v ./internal/clicontract -run '^TestCLIOwnerMigrated$' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"` | pass exit=0 sandbox=container-netns | sha256:abbfb62fc514 | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `bash tools/desk/internal/regression/check-floor.sh` | pass exit=0 sandbox=container-netns | sha256:c99400ee59e7 | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --root . --consumers` | pass exit=0 sandbox=container-netns | sha256:c46fcc82bced | 2026-12-19 | assay-verifier-app[bot] @ 4c5a5505f6ec (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e54a8bb55688bb3138cb706e0236462fda71679e7385be5d9630f24583e0691e
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9299 run=6a2970699371ca87b270d45afb2dc176becf70936e131558ef71ae3b604934dc source=4c5a5505f6eccc538b33eb841385f18589faf6c2 brief=docs/streams/desktools-v2/brief-19-migrate-qualgen-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6a2970699371ca87b270d45afb2dc176becf70936e131558ef71ae3b604934dc source=4c5a5505f6eccc538b33eb841385f18589faf6c2 tree=sha256:e54a8bb55688bb3138cb706e0236462fda71679e7385be5d9630f24583e0691e witness=sha256:b83340bf16cf6a2171aa9242cb3f16cade2b81d79ed8e758fc474f138cf59954 opened=2026-12-19T00:01:05Z closed=2026-12-19T00:12:14Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Fresh non-implementer run on merged main 4c5a5505f6ec in a detached home, offline (KUBECONFIG set to the null device, the declared verifier Git environment, no forge credential in the run environment), statusgen v1.0.104. `deskdispatch --check-verifier` admitted the run (exit 0, attestation medici-finance/assay#9299) before the first row and again after this section was written. All 9 rows ran in one closed container-netns admission bracket: host `--open-bracket` with `--module-cache`, `--git-history` and `--roster-copy` (each a new directory or file outside the home), then the pinned verify-runner image sha256:41fdda8a038c (linux/arm64, go1.27.4) started with `--pull never --network none --read-only`, every flag the open step printed, an exec tmpfs scratch mount holding HOME and GOCACHE, and `--timeout 30m`, then host `--close-bracket`. `statusgen verifyrun --bracket-digest` on the closed witness reported `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. The witness above is those bytes, unchanged through the Admission-Bracket line. git status in the home was empty after the run, ignored files included. qualgen, muhar, the clicontract package and the desktools-v2-19 mutation spec (8 mutations) are unchanged since acf60c2b823d.

Witness grades: rows 1, 2, 3, 5, 6, 7, 8 and 9 pass exit=0; row 4 fail exit=1.

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: fail, exit 1. Cause, as context only: the mutation harness writes mutants into the source tree, and the bracket mounts the home read-only. A supplemental run of `go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-19.json` in the same image and mounts printed `HARNESS BROKEN — run discarded.` and `positive control could not be validated (mutation "CONTROL — qualgen: a parse failure exits with the wrong code (usage exit 2 becomes 1)": restore ../../qualgen/cli.go: open ../../qualgen/cli.go: read-only file system)`. That lane defect is tracked on medici-finance/assay#9274 (fix in review on medici-finance/assay#9282). No mutant was planted, so this run says nothing about the owner tests either way. The witness reads fail; the row is counted could-not-run.
- Row 5: exit 0; 11 `ok` package lines and no FAIL line, including `ok github.com/medici-finance/assay/qualgen`.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated`.
- Row 8: exit 0; the floor ended `seed passes=26`.
- Row 9: exit 0; `consumers: no brief files in the diff against 4c5a5505f6eccc538b33eb841385f18589faf6c2 — nothing to corroborate`. Context only: run post-merge with no pinned base, this check diffs the tree against itself and cannot fail; that check-definition question is tracked on medici-finance/assay#6811 (open) as a Verify-row amendment request. The witness grade is pass, but the row is held on check definition and counted uncovered.

The row 4 detail and the row 5, 7, 8 and 9 lines come from supplemental container runs straight after the bracket closed, in the same image with the home mounted read-only and logs kept outside the home. They earn no credit for any row; they only show what the digests stand for.

Row 4 also stands under the re-baseline class on medici-finance/assay#7869. medici-finance/assay#5864 rewrote row 4's Command and Expect after delivery with no version bump, and the driver's ruling (https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104) makes the editing commit's table the owed table only through a `Re-Baseline:` record with its own approval. No acceptance-rebaseline approval issue for this brief exists on the forge, so this run carries no Verification-Table or Re-Baseline record, and an unmarked current-table run earns no row 4 credit whatever its grade. `deskpathguard rederive` (exit 0) reports all 9 rows from-base at 4c5a5505f6ec with 0 author-added.

Fail-first: every field in the brief's risk block is "no", so no base run is owed and none was made; no row is graded non-discriminating.

Row accounting: 9 required rows. 7 checked-clean (rows 1, 2, 3, 5, 6, 7 and 8). 0 acceptance obligations failed. 2 uncovered: row 4 could-not-run (witness reads fail exit=1, but the harness discarded itself in the read-only bracket before any mutant was planted, medici-finance/assay#9274; credit also needs a re-baseline approval, medici-finance/assay#7869) and row 9 held on check definition (cannot fail post-merge with no pinned base, medici-finance/assay#6811).

Risk-bearing values. qualgen is unchanged since acf60c2b823d, so the enumeration over the delivery diff (medici-finance/assay#3152) and later qualgen changes matches the 2026-12-06 section. Every line below was re-read at 4c5a5505f6ec.
RISK-VALUE: DERIVED — ciWriterToken = "ci" @ qualgen/report.go:38, bound only through the env setting quality-writer (ciWriterEnv = "QUALGEN_QUALITY_WRITER" @ qualgen/report.go:37; no flag, no default) @ qualgen/cli.go:230. The pre-migration code used the same authority, so the migration adds no new way to authorize the committed-view write; unset and empty both resolve to "", which does not authorize it.
RISK-VALUE: DERIVED — exitUsage = 2 @ qualgen/cli.go:35. The old dispatcher returned 2 on a usage error, as Go's flag package does, and cli-contract.md says an unknown input exits 2.
RISK-VALUE: DERIVED — DefaultBlockMin = 4 @ qualgen/taxonomy.go:40 and DefaultChurnWindowDays = 14 @ qualgen/churn.go:22. The migration did not change either value; both are still the mine defaults (qualgen/cli.go lines 190-191), as in the old FlagSet. They are reversible metric knobs.
RISK-VALUE: NAMED, NOT DERIVED — defect-labels default = "bug,defect,incident" @ qualgen/cli.go:195. medici-finance/assay#3226 added it after this brief's delivery, so it is outside this brief's contract; its derivation belongs to that change's own brief.

Old parser gone, re-checked at 4c5a5505f6ec: the non-test qualgen Go files import no flag package (cli.go imports cobra, pflag and viper) and call no flag.NewFlagSet or flag.Parse. Each invocation builds its own Viper (viper.NewWithOptions @ qualgen/cli.go:509). Cobra's completion command is disabled (DisableDefaultCmd @ qualgen/cli.go:121) and completion requests are refused (refuseCompletionRequests @ qualgen/cli.go:149).

**VERIFY: BLOCKED** — 7/9 rows checked clean, 0 acceptance obligations failed; row 4 could-not-run (the mutation harness cannot write mutants in the read-only bracket, medici-finance/assay#9274; it also needs a re-baseline approval before any credit, medici-finance/assay#7869); row 9 held on check definition (medici-finance/assay#6811); no deliverable defect observed; gate: model

## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
