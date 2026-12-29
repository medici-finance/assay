---
brief: "assay:assay:desktools-v2:45"
title: "Migrate the board reader verbs to Cobra and Viper"
why: >-
  deskinbox, issueboard and deskread are the board readers; all three parse os.Args by hand.
  Cobra gives them real help; their machine output stays byte-compatible for the desks that
  parse it.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17", "desktools-v2/29"]
effort: "L"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 3
id: "348c1486-fc38-4c85-b7a0-a285f9197ea7"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/45)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/deskinbox: follow-up desktools-v2/45 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/issueboard: follow-up desktools-v2/45 (command tree, declared configuration, contract tests)"
  - "tools/desk/cmd/deskread: follow-up desktools-v2/45 (command tree, declared configuration, contract tests)"
  - "plugins/assay/commands/inbox.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/ask-decision/SKILL.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/scripts/assay-inbox.sh: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/intake-desk/SKILL.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/README.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "plugins/assay/skills/worker-desk/SKILL.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/adopting-assay-gitlab.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "topology.yaml: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/statusgen-lint-reach.md: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "statusgen/bench/lintbench.sh: follow-up desktools-v2/45 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/45 (owned rows flip to migrated)"
files:
    - tools/desk/cmd/deskinbox
    - tools/desk/cmd/issueboard
    - tools/desk/cmd/deskread
    - tools/desk/cmd/deskinbox/cli_test.go
    - tools/desk/cmd/deskread/cli_test.go
    - tools/desk/cmd/issueboard/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-45.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-readers.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskinbox ./cmd/issueboard ./cmd/deskread -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 3'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskinbox ./cmd/issueboard ./cmd/deskread -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 3'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskinbox ./cmd/issueboard ./cmd/deskread -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 3'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-45.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar''s last line itself (`n` is the spec''s mutation count), because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "5"
    class: host
    run: cd tools/desk && go test -count=1 ./cmd/deskinbox/... ./cmd/issueboard/... ./cmd/deskread/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "6"
    class: host
    run: cd tools/desk && GOOS=windows go vet ./cmd/deskinbox ./cmd/issueboard ./cmd/deskread
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "7"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/45 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIOwnerMigrated PASS; every row this brief owns is migrated, the registry validates and the contract tests pass in each migrated package
  - id: "8"
    class: host
    run: bash tools/desk/internal/regression/check-floor.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every inherited floor seed still runs and passes
  - id: "9"
    class: host
    run: 'o=$(mktemp) && trap ''rm -f "$o"'' 0 && statusgen --root . --consumers --brief desktools-v2/45 --delivery 186d262f60d60ffe80cb13f2f660b90cc76eab71 --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419 > "$o" 2>&1 && grep -F -e ''summary: 4 corroborated, 0 disproved, 11 unchecked,'' "$o" && test "$(grep -c -F -e ''  CORROBORATED  tools/desk/cmd/deskinbox:'' -e ''  CORROBORATED  tools/desk/cmd/issueboard:'' -e ''  CORROBORATED  tools/desk/cmd/deskread:'' -e ''  CORROBORATED  docs/streams/desktools-v2/cli-migration.json:'' "$o")" -eq 4'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the four named delivered routes are corroborated and no route is disproved. Each of the eleven unchecked entries remains a separate review obligation.
---

# Brief 45 — Migrate the board reader verbs to Cobra and Viper

## Context

files:
- `tools/desk/cmd/deskinbox` — `deskinbox`; module tools/desk; parser: manual os.Args parsing; 3009 LOC, ~7 verbs, ~0 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/issueboard` — `issueboard`; module tools/desk; parser: manual os.Args parsing; 1314 LOC, ~4 verbs, ~0 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskread` — `deskread`; module tools/desk; parser: manual os.Args parsing; 605 LOC, ~2 verbs, ~0 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskinbox/cli_test.go` (planned), `tools/desk/cmd/deskread/cli_test.go` (planned), `tools/desk/cmd/issueboard/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-45.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-readers.md` (planned).

facts:
- desktools-v2/29 builds the assay-inbox launcher's forms on deskinbox after this brief lands.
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

1. Build a Cobra command tree for `deskinbox`, `issueboard`, `deskread`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Declare TestCLIHelpOffline, TestCLIConfigFlow and TestCLILegacyForms in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text.

## Verify (executable — no prose-only DoD items)

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

### Verifier pass — 2026-10-16, assay-verifier-app[bot] (verify-desk, non-implementer), merged main 1948dc087

Delivering change: 186d262f6 (squash commit carrying the `Brief: desktools-v2/45` trailer, #2978). No later commit on main touches the three owned packages. Host: darwin, go1.27.2, git 2.56.0, statusgen v1.0.45. Each row ran from the repo root of a detached checkout at 1948dc087, with KUBECONFIG=/dev/null, a throwaway HOME and TMPDIR outside the checkout, and the real Go caches. Before running anything I wrote down what each Expect cell predicts. For row 4 that meant counting the plants the brief names, 3 owned commands × 3 plants = 9. The spec at 1948dc087 holds exactly those 9 mutations plus one positive control.


Review-gate reading (the brief's Review section): main.go in all three packages now passes os.Args only into execute, which builds a cli.Run (Cobra) tree. The hand-rolled loops have no remaining `case "--` arms or flag.Parse in non-test source.

Risk-bearing value. The brief carries risk metadata, all four fields "no", and is not irreversible. The tools are read-only board readers. I enumerated anyway, over the main.go diffs of the three owned packages in 186d262f6:
- `UsageExit = deskkit.ExitRefused` (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) @ tools/desk/cmd/deskinbox/main.go:199, tools/desk/cmd/issueboard/main.go:205, tools/desk/cmd/deskread/main.go:316. If this is wrong, callers that branch on the exit code misread a bad-argument refusal. An edit and a release undo it.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:270. Reversible concurrency knob, unchanged from the pre-change `readOpts{maxParallel: 6}`.
- `sla-days Default = strconv.Itoa(escalateSLADays)`, escalateSLADays = 6 @ tools/desk/cmd/issueboard/board.go:91. Reversible alarm threshold, pre-existing constant, not changed by this diff.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:205 (same in deskinbox main.go:199 and deskread main.go:316) — the Ground rules require existing exit codes to be preserved. Before the change, every bad-argument path in all three parsers returned deskkit.ExitRefused, and the deskkit contract defines that as 5, "refused". The issueboard help text documents "5 refused (bad arguments)". The muhar control (5 → 6) is caught, so the tests pin this value.

Verification-Attestation: medici-finance/assay#3131 run=e776bd95590d87e3541cb5b48da80152d3e404adde9dcb3c153b496e2deb5173 source=1948dc0873705930b202f0e747047df844010d1a brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=any

**VERIFY: PASS** — 9/9 rows pass at merged main 1948dc087.

Verification-Attestation: medici-finance/assay#3131 run=e776bd95590d87e3541cb5b48da80152d3e404adde9dcb3c153b496e2deb5173 source=1948dc0873705930b202f0e747047df844010d1a brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=any

### Verifier pass — 2026-10-18, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier), merged main 6dfb616ef

Re-verification at merged main 6dfb616ef. The delivering change is still 186d262f6 (#2978). Since the 2026-10-16 pass, three later commits touched the owned packages: #2541 (issue label history in issueboard and deskread), #3331 (test oracle) and #3332 (perf attribution in main.go). None of them changes the Cobra tree, the declared keys or the mutation spec. Host: darwin, go1.27.2, git 2.56.0, statusgen v1.0.49. Each row ran from the repo root of the detached home at 6dfb616ef, with KUBECONFIG=/dev/null, a throwaway HOME and TMPDIR in the session scratch outside the home, and the real Go caches. Before running anything I wrote down what each Expect cell predicts. Row 4's spec holds 9 mutations (3 owned commands × 3 plants) plus one positive control.


Review-gate reading (the brief's Review section): in all three packages the non-test source now reads os.Args only to pass it into deskkit.PerfRun and then execute, which builds the cli.Run (Cobra) tree. No flag.Parse, flag.NewFlagSet or `case "--` arm is left in non-test source.

Risk-bearing value. The brief has risk metadata, with all four fields "no" and irreversible "no". The tools are read-only board readers. I enumerated anyway, over the main.go diffs of the three owned packages in 186d262f6, and re-resolved line numbers at 6dfb616ef:
- `UsageExit = deskkit.ExitRefused` (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) @ tools/desk/cmd/deskinbox/main.go:199, tools/desk/cmd/issueboard/main.go:209, tools/desk/cmd/deskread/main.go:323. If this is wrong, callers that branch on the exit code misread a bad-argument refusal. An edit and a release undo it.
- execute-failure return `deskkit.ExitUnverifiable` (= 6 @ tools/desk/internal/deskkit/exitcodes.go:55), in each main.go. This is the same value the pre-change parsers returned (for example, issueboard main.go:109 at 186d262f6^). Reversible.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:277, with lower bound `n < 1` refused @ tools/desk/cmd/deskread/main.go:563. Both are unchanged from the pre-change `readOpts{maxParallel: 6}` and its `n < 1` check. Reversible concurrency knob.
- `sla-days Default = strconv.Itoa(escalateSLADays)`, with escalateSLADays = 6 @ tools/desk/cmd/issueboard/board.go:91. This alarm threshold already existed and this diff did not change it. Reversible.
- `root Default = "."` (issueboard persistent flag). This is the same default as before. Reversible.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:209 (same in deskinbox main.go:199 and deskread main.go:323) — the Ground rules require existing exit codes to be preserved. Before the change, every bad-argument path in the three parsers returned deskkit.ExitRefused, and the deskkit contract defines that as 5, "refused". The issueboard help text at main.go:85 documents "5 refused (bad arguments)". The muhar positive control (5 → 6) was CAUGHT in row 4, so the owner tests pin this value.

Verification-Attestation: medici-finance/assay#3394 run=2c511c0bd0c1674ba2cbae721ec7a3e650d621670d4bfb3565c40549ea196fa6 source=6dfb616ef5463fa886e89ab7b07803d30006c58a brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — 9/9 rows pass at merged main 6dfb616ef.

### Verifier re-pass — 2026-10-19, assay-verifier-app[bot] (verify-desk, non-implementer), merged main 50bef70d5

Supersedes the "Verifier pass — 2026-10-18 … merged main 6dfb616ef" block above (attestation medici-finance/assay#3394, source 6dfb616ef). Correction (review finding F-witness-at-source on medici-finance/assay#3403): that block has no `statusgen verifyrun` witness rows of its own. The claim, in the PR description and the outcome-record note, that all 9 Verify rows carry passing execution witnesses for the 2026-10-18 pass is wrong. The only witness table on the branch is the 2026-10-16 one, at 1948dc087370+dirty under the tier=any attestation medici-finance/assay#3131. This block carries its own witness: a non-dry `statusgen verifyrun` run at the clean attested source 50bef70d5. Its 9 rows, dated 2026-10-19 at runner stamp 50bef70d518d with no +dirty, follow the verdict line below, together with its strong-tier attestation. The hand rows below re-run every Verify row at 50bef70d5 and copy nothing from either earlier block.

Delivering change: 186d262f6 (the `Brief: desktools-v2/45` trailer). Since the earlier pass at 1948dc087, three commits on main touched the owned packages: eded7ba6e (perf verb attribution in issueboard main.go), e28201023 (test fixtures) and 5e8a17073 (a new deskread `label-events` kind plus issueboard label-history code). None of them reintroduces a hand-rolled parser. Host: darwin, go1.27.2, git 2.56.0, statusgen v1.0.50. Each row ran from the repo root of the detached admitted home at 50bef70d5, with KUBECONFIG=/dev/null, a throwaway HOME and TMPDIR outside the home, and the real Go caches. git status --porcelain --ignored in the home was empty after every row, the in-place mutation harness of row 4 included.


Review-gate reading (the brief's Review section), at 50bef70d5: the non-test source of all three packages has no flag.Parse, flag.NewFlagSet or `case "--` / `case "-` arms. Each main.go builds a cli.Run tree with `UsageExit: deskkit.ExitRefused`. The later deskread `label-events` kind is a new value of the existing `--kind` flag. It adds no parser.

Risk-bearing value. The risk metadata is present and all four fields read "no", and the brief is not irreversible. The owned tools are read-only board readers. I enumerated anyway, over the three owned main.go files at 50bef70d5 and the 1948dc087..50bef70d5 diff of the owned packages:
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:199, tools/desk/cmd/issueboard/main.go:209, tools/desk/cmd/deskread/main.go:323, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If this is wrong, callers that branch on the exit code misread a bad-argument refusal. An edit and a release undo it.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:277. A reversible concurrency knob, unchanged in value from the earlier pass.
- `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:91. A reversible alarm threshold, a pre-existing constant this brief did not introduce.
- The later diff adds `perfVerbs` (a verb-name list for perf attribution) and a `label-events` kind entry. Neither is a numeric bound or an authority binding.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:209 (same at deskinbox main.go:199 and deskread main.go:323; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. Before the change, every bad-argument path in all three hand-rolled parsers returned deskkit.ExitRefused, which the deskkit exit-code contract defines as 5, "refused". The value is unchanged at 50bef70d5, and the row-4 harness's positive control (5 → 6) is caught, so the owner tests pin it.

Verification-Attestation: medici-finance/assay#3448 run=e2d4aef58595a9d903ff553ddff4de64afd9165eb22cf5070418b7db87b685ac source=50bef70d518db5d73a6a2defd956f7bfcf346024 brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

**VERIFY: PASS** — 9/9 rows pass at merged main 50bef70d5. Row 9 runs `statusgen --consumers` unpinned (no --brief, --delivery or --base), so that row alone shows only that nothing is disproved. The pinned supplementary run above (delivery 186d262f6, first parent e29b1335d) reports 15 corroborated, but every entry is a self-routed follow-up that passes whatever the delivery range is, so it establishes nothing about the delivery. The rows pass, but closure is blocked on row 9's definition (class check-definition). With the stream row at verified, `statusgen --lint` raises PROBLEM [consumer-delivery-range] on row 9 (the rule from medici-finance/assay#3428). Pinning row 9 to that delivery range would satisfy the lint by shape only and is not a remedy. Whether row 9 needs a different instrument, or the consumers check must first stop corroborating self-routed follow-ups independent of the delivery, is a maintainer decision (tool defect reported on medici-finance/assay#1927).

Verification-Attestation: medici-finance/assay#3448 run=e2d4aef58595a9d903ff553ddff4de64afd9165eb22cf5070418b7db87b685ac source=50bef70d518db5d73a6a2defd956f7bfcf346024 brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verification-Attestation: medici-finance/assay#3519 run=6e5deaf8b4b671adfd96a005324ba3b597230e98449a8df96ff435b55f38502c source=0e661b6e15de107efcf05ed7d8d0d21983eb3afa brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Re-wake verify, 2026-10-19, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier), merged main 0e661b6e1. The witness table directly above (runner stamp 0e661b6e15de, sandbox=container-netns) is this pass's own execution witness: a non-dry `statusgen verifyrun --sandbox container-netns` run in a local docker container, image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie@sha256:47667934874913a449b96faa7ef4777fa285d9ec29126ee80ed61c45b7cccf0e, git 2.47), started with `--network none`, default seccomp profile, over a clone of the admitted home at the clean source 0e661b6e15de107efcf05ed7d8d0d21983eb3afa. verifyrun exited 0, reporting 9 pass, 0 fail, 0 could-not-run of 9 Verify rows, and the attestation is the medici-finance/assay#3519 binding above. The runner follows the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). No Verify row here asserts anything about its environment. A host re-run of every row in the detached home (darwin, go1.27.2, git 2.56.0, statusgen v1.0.51, KUBECONFIG=/dev/null) agreed on every row: rows 1 to 3 each counted 3 PASS lines, row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.` and then `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.` (the spec holds 9 mutations), row 7 printed `--- PASS: TestCLIOwnerMigrated`, row 8 ended `seed passes=26`, and `git status --porcelain --ignored` was empty afterwards.

The prior Evidence verdict was **PASS** on 2026-10-19 at merged main 50bef70d5 (attestation medici-finance/assay#3448). Between 50bef70d5 and 0e661b6e1 there are 94 commits. Within the owned packages only b35562f64 (deskinbox format.go, a recommended option is now labelled only on a unique explicit marker) touched code. Elsewhere the muhar harness was reworked (runner, selection, interrupt handling), the clicontract registry gained an `exempt` state, and cli-contract.md and cli-migration.json were edited. All three registry rows that desktools-v2/45 owns (deskinbox, deskread, issueboard) still read `migrated`. The non-test source of all three packages still has no flag.Parse, flag.NewFlagSet or `case "--` / `case "-` arms, and each main.go still builds a cli.Run tree.

Failing rows: none, in the witness or the host re-run. Row 9 is still the unpinned `statusgen --consumers` form described in the 50bef70d5 block: at merged main it prints `nothing to corroborate`, so it shows only that nothing is disproved. With the stream row at implemented, `statusgen --lint` at 0e661b6e1 reports that row as NOTICE [consumer-delivery-range]. The tool-defect report on medici-finance/assay#1927 still applies. The same lint also reports NOTICE [gotest-run-vacuous] on rows 1 to 3, but each of those rows asserts its PASS lines with `test "$(grep -c -F -e "--- PASS: …" "$f")" -eq 3`, so the notice misreads the row.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:209 (same at deskinbox main.go:199 and deskread main.go:323; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the value is unchanged since 50bef70d5 and is still pinned by the row-4 positive control (5 → 6, caught). The 50bef70d5..0e661b6e1 diff of the owned packages adds no numeric bound, threshold or authority binding. The risk metadata is present, all four fields read "no", and the brief is not irreversible.

**VERIFY: PASS** — 9/9 Verify rows pass at merged main 0e661b6e1 in the container-netns witness and in the host re-run. Row 9's unpinned consumers form carries forward as the check-definition caveat already recorded above.

### Verifier re-pass — 2026-10-21, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier), merged main 471fa0feb

Re-verification at merged main 471fa0febe6d4370b973cf2380a0513f6a1d7efd. The delivering change is still 186d262f6 (the `Brief: desktools-v2/45` trailer). Since the 0e661b6e1 pass, 828 commits landed on main, and several touched the owned packages: perf-v3 measured attribution (deskkit.PerfRunMeasured replaces PerfRun in all three main.go files), a new deskinbox `discovery` sub-verb (issue-discovery-v1 JSON, exit 2 on a partial repo failure, matching the shell inbox it adapts), and an issueboard `--projection` persistent flag (default "full"). None of them brings back a hand-rolled parser. The mutation spec did not change and still holds 9 mutations (3 owned commands × 3 plants) plus one positive control, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`

Executor: every row ran in a local docker container, image assay-verify:go1.27-py (id sha256:9951b77a257f; go1.27.2 linux/arm64, git 2.47.3), started with `--network none`, `--rm` and uid/gid 65534 (passwd entry nobody). It ran over a full-history local clone of the admitted home, checked out detached at 471fa0feb, with refs/remotes/origin/main set to that sha. Its tree is 2483e45ba174, the same as the home's, and a recursive diff against the home was empty. The container got a read-only roster at the container user's HOME, a read-only module cache, and GOPROXY=off and GOFLAGS=-mod=readonly. statusgen was built inside the container from the statusgen module at 471fa0feb. `git status --porcelain --ignored` in the clone was empty after the run, including after row 4's in-place mutation harness. The first pass ran with a roster that the container user did not own, so row 9 logged a roster REFUSED line. Rows 8 and 9 were re-run with a user-owned roster, and the rows below record that re-run. Row 8 gave the same result both times.


Review-gate reading at 471fa0feb: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "--` or `case "-` arms. Each main.go still builds a cli.Run tree with `UsageExit: deskkit.ExitRefused`, and the new `discovery` sub-verb and `--projection` flag are declared through that tree.

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. I enumerated over the three owned main.go files at 471fa0feb and the 0e661b6e1..471fa0feb diff of the owned packages:
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:337, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- discovery partial-failure `return 2` @ tools/desk/cmd/deskinbox/discovery.go:45 and :48. This keeps the shell inbox's documented 0/1/2 contract (see the deskinbox summary.go header). Reversible.
- `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171. A reversible output selector, not a bound.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:286 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:92. These are reversible knobs whose values are unchanged; only their line numbers moved.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:337; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. Every bad-argument path in the pre-change parsers returned deskkit.ExitRefused, which the deskkit exit-code contract defines as 5, "refused". The value is unchanged at 471fa0feb, and row 4's harness (positive control and 9 plants) is caught, so the owner tests still pin it.

Verification-Attestation: medici-finance/assay#3986 run=4975641cc629b1e995f48445bc8dfa86bde5b2dca9bee6d4342e272138d278f3 source=471fa0febe6d4370b973cf2380a0513f6a1d7efd brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — 8 of 9 rows pass at merged main 471fa0feb in the network-off assay-verify:go1.27-py container. Row 8 is could-not-check: the regression floor exits 1 in that image on cellctl seed TestReg1145ShimCredential, whose no-gh fixture case needs an image without gh at /usr/bin. That is an executor or fixture-hermeticity mismatch, not an observed failure of this brief's obligations, and the supplemental run in the gh-free go1.27 image passed all 26 seeds. Row 9 keeps its existing unpinned-consumers caveat.

### Citation addendum — 2026-10-22, verify-desk (non-implementer), to the 2026-10-21 re-pass at merged main 471fa0feb

Append-only addendum to the "Verifier re-pass — 2026-10-21 … merged main 471fa0feb" section above. It edits nothing above it and re-runs no Verify row. It answers this PR's blocking review finding F-blocked-no-issue and the advisory finding on row 8's seed count.

Blocker: the row 8 could-not-check is tracked on #4008 (open). That issue records that the no-gh fixture case in the cellctl suite gen-shims-gh-token.test.sh (lines 220-222) sets PATH=/usr/bin:/bin and asserts GH_CALL_RC=127, so it assumes gh is absent from /usr/bin. The admitted assay-verify:go1.27-py image ships gh at /usr/bin/gh, so the case fails in that image for a reason this brief's change does not own. Row 8 clears when #4008 is fixed or when row 8 re-runs, with its own witness, on an executor that has no gh in /usr/bin.

Seed count for row 8 in the admitted image. check-floor.sh runs under `set -euo pipefail` and exits 1 at the first failing seed. The floor manifest at 471fa0feb lists 26 seeds, and TestReg1145ShimCredential is the 18th. So in the admitted image 18 of the 26 seeds ran: 17 printed PASS, 1 failed, and the 8 after it (seeds 19 to 26) did not run. The 26/26 figure (`seed passes=26`) comes only from the supplemental probe in the gh-free assay-verify:go1.27 image, which earns no acceptance credit.

**VERIFY: BLOCKED** — 8 of 9 rows pass at merged main 471fa0feb in the network-off assay-verify:go1.27-py container. Row 8 is could-not-check, tracked on #4008. Row 9 keeps its existing unpinned-consumers caveat.
Review-gate reading at e5941274e, from the committed blobs: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "--` or `case "-` arms. Each main.go passes os.Args only into deskkit.PerfRunMeasured, which hands the arguments to a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:338). The deskread bodyHistoryKnown field and the issueboard batching changes since 471fa0feb are handler-side and add no parser.

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. I enumerated over the three owned main.go files at e5941274e and over the 471fa0feb..e5941274e diff of the owned non-test sources (deskread main.go and issueboard board.go, forge.go and handoff.go):
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:338, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171 and `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167. Reversible output and path defaults with unchanged values.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:287 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs with unchanged values; only their line numbers moved.
- The new issueboard batching reads `IssueCommentBatchSize = 5` @ tools/desk/internal/deskkit/issuecomments.go:17 and `PositiveIssueStateBatchSize` @ tools/desk/internal/deskkit/issuestates.go:15. Both constants live in deskkit and are not owned by this brief. Each is a reversible read-batching bound.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:338; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. Every bad-argument path in the pre-change hand-rolled parsers returned deskkit.ExitRefused, which the deskkit exit-code contract defines as 5, "refused". The value is unchanged at e5941274e, and row 4's harness (positive control and 9 plants) is caught, so the owner tests still pin it.

**VERIFY: PASS** — 9/9 Verify rows pass at merged main e5941274e in the statusgen verifyrun witness above, with fail-first base e29b1335d (no risk-bearing row selected). Row 8, which the 471fa0feb pass could not check in the gh-shipping container image (#4008), passes on this host with all 26 floor seeds. Row 9 keeps the unpinned-consumers check-definition caveat recorded in the 50bef70d5 block.
### Verifier re-pass — 2026-10-27, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier), merged main e5941274e

Re-verification at merged main e5941274ef85b7814d5e3f172c7eaa662f02ce2d, to clear the 471fa0feb BLOCKED verdict above. The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of #2978 as the forge reports it; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. Since 471fa0feb, the owned packages changed in issueboard (batched trusted-escalation comment reads, positive issue-state batching, an intake hand-off assessment), in deskread (an additive bodyHistoryKnown field in the trust payload) and in test files. None of them adds a parser, a flag spelling or a configuration key. The mutation spec at e5941274e still holds 9 mutations (3 owned commands × 3 plants) plus one positive control, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The registry still lists three entrypoints owned by desktools-v2/45 (deskinbox, deskread, issueboard), each in state `migrated`.

Executor: the witness table directly below is this pass's own `statusgen verifyrun --fail-first --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419` run, from the root of the detached admitted home at e5941274e. Host: darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.63, with KUBECONFIG=/dev/null, GH_TOKEN unset, the real Go module and build caches, and TMPDIR outside the home. verifyrun's built-in admission step mints the verifier credential, so the run used the operator's HOME, not a throwaway one. The brief's risk fields all read "no" and no Verify row carries a risk-bearing tag, so the fail-first audit selected no row at base; its Base cells record that. All 9 rows ran on the host and exited 0. Row 8 is the row the 471fa0feb pass could not check in a container image that ships gh at /usr/bin (#4008). This host has no gh at /usr/bin, so that no-gh fixture's precondition holds, and the whole floor ran.

Supplemental host probes (no acceptance credit). These were re-runs of rows 4, 7, 8 and 9 in the same home, with a throwaway HOME that contained only the roster, to capture the key lines that the witness keeps as digests. Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, for each of issueboard, deskinbox and deskread), and its last line was `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 7 printed `--- PASS: TestCLIOwnerMigrated (10.32s)`. Row 8 ended with `seed passes=26` and printed no FAIL line. Row 9 printed `summary: 0 corroborated, 0 disproved, 15 unchecked`; it is still the unpinned consumers form described in the 50bef70d5 block, so it shows only that nothing is disproved. After every row, `git status --porcelain --ignored` in the home listed only this brief, row 4's in-place mutation harness included.

Verification-Attestation: medici-finance/assay#4699 run=5f94a6d1aa3f96404cc55789874e22c1c4d713a71808658089203c83dcfeff90 source=e5941274ef85b7814d5e3f172c7eaa662f02ce2d brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ordering note: this pass's first Evidence landing appended only its review-gate reading, its risk enumeration and its verdict line, without this heading or the witness table above. Those lines sit directly before this heading, joined to the end of the 2026-10-22 addendum. The "witness above" that the earlier verdict line names is the witness table in this section. Nothing earlier is edited.

**VERIFY: PASS** — 9/9 Verify rows pass at merged main e5941274e in the statusgen verifyrun witness directly above, with fail-first base e29b1335d (no risk-bearing row selected). Row 8, which the 471fa0feb pass could not check in the gh-shipping container image (#4008), passes on this host with all 26 floor seeds. Row 9 keeps the unpinned-consumers check-definition caveat recorded in the 50bef70d5 block.
### Verifier re-pass — 2026-10-29, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier), merged main 1304d40f5

Re-verification at merged main 1304d40f5c32cae5136e87f6b1f0cbe5a008c72a. The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of #2978, and it is an ancestor of this main. Since e5941274e, 517 commits landed. Two touched the owned non-test sources: deskinbox flow.go now imports the gitcore package from its new module path, and deskread main.go adds an `authorBot` field (omitted when false) to the trust payload's event envelope. Neither adds a parser, a flag spelling or a configuration key. The mutation harness itself changed (muhar moved to the shared CLI adapter and now answers --version), and its single-dash `-j 1 -spec` call in row 4 still parses. The mutation spec for this brief did not change and still holds 9 mutations (3 owned commands × 3 plants) plus one positive control, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The registry still lists three entrypoints owned by desktools-v2/45 (deskinbox, deskread, issueboard), each in state `migrated`.

Executor: the witness table directly below is this pass's own `statusgen verifyrun --fail-first --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419` run in write mode, from the root of the detached admitted home at 1304d40f5. Host: darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.65, with KUBECONFIG=/dev/null, GH_TOKEN and GITHUB_TOKEN unset, the real Go module and build caches, and TMPDIR outside the home. The brief's risk fields all read "no" and no Verify row carries a risk-bearing tag, so the fail-first audit selected no row at base; its Base cells record that. All 9 rows ran on the host and exited 0. This host has no gh at /usr/bin, so row 8's no-gh fixture precondition (#4008) holds and the whole floor ran. `statusgen verifyrun --check` on the brief afterwards reported 9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows).

Supplemental host probes (no acceptance credit), to capture the key lines the witness keeps as digests. Rows 1 to 8 were re-run in a separate full clone checked out detached at 1304d40f5, and row 9 in the home. Rows 1, 2 and 3 each printed three `--- PASS:` lines for their test (TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms), one per package, each package `ok`. Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, for each of issueboard, deskinbox and deskread), and its last line was `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 5 printed `ok` for all three packages. Row 7 printed `--- PASS: TestCLIOwnerMigrated (13.40s)`. Row 8 ended with `seed passes=26` and printed no FAIL line. Row 9 printed `summary: 0 corroborated, 0 disproved, 15 unchecked, 0 brief(s) claiming nothing`; it is still the unpinned consumers form described in the 50bef70d5 block, so it shows only that nothing is disproved. After the witness run, `git status --porcelain --ignored` in the home listed only this brief, row 4's in-place mutation harness included.

Verification-Attestation: medici-finance/assay#4916 run=f5cd02d76291412b3b0ebff860c2b356ce4813b64e45369f1eb4bb8736886336 source=1304d40f5c32cae5136e87f6b1f0cbe5a008c72a brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Review-gate reading at 1304d40f5: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "--` or `case "-` arms. Each main.go still builds a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:338).

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. I enumerated over the three owned main.go files at 1304d40f5 and over the e5941274e..1304d40f5 diff of the owned non-test sources (deskinbox flow.go, an import path change with no literal, and deskread main.go, a new struct field and its assignment with no literal):
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:338, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171 and `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167. Reversible output and path defaults with unchanged values.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:287 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs with unchanged values and unchanged lines.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:338; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. Every bad-argument path in the pre-change hand-rolled parsers returned deskkit.ExitRefused, which the deskkit exit-code contract defines as 5, "refused". The value is unchanged at 1304d40f5, and row 4's harness (positive control and 9 plants) is caught, so the owner tests still pin it.

**VERIFY: PASS** — 9/9 Verify rows pass at merged main 1304d40f5 in the statusgen verifyrun witness directly above, with fail-first base e29b1335d (no risk-bearing row selected). Row 8 passes on this host with all 26 floor seeds. Row 9 keeps the unpinned-consumers check-definition caveat recorded in the 50bef70d5 block.
### Verifier re-pass — 2026-10-30, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier), merged main 40925e823

Re-verification at merged main 40925e8233c8a63d70682e77ca333e665f1f955e. The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of #2978; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. Since e5941274e, the owned non-test sources changed in two places: deskinbox flow.go now imports gitcore from the module root instead of tools/desk/internal (an import-path move only), and deskread main.go adds an `authorBot` field to the trust-payload events, written only when the forge marks the author as a bot. Neither change adds a parser, a flag spelling or a configuration key. The mutation spec for this brief is unchanged and still holds 9 mutations (3 owned commands × 3 plants) plus one positive control, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun --fail-first --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419` run, from the root of the detached admitted home at 40925e823. Host: darwin/arm64, go1.27.2, git 2.56.0, installed statusgen v1.0.66, with KUBECONFIG=/dev/null, GH_TOKEN and GITHUB_TOKEN unset, and TMPDIR outside the home. The brief's risk fields all read "no" and no Verify row carries a risk-bearing tag, so the fail-first audit selected no row at base, as the Base cells record. All 9 rows ran on the host and exited 0. This host has no gh at /usr/bin, so the no-gh fixture precondition behind row 8's earlier container result (#4008) holds here and the whole floor ran.

Supplemental host probes (no acceptance credit). These re-ran rows 1 to 8 in a separate clone checked out at 40925e823, and row 9 in the home, to capture the key lines that the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines, one each for deskinbox, issueboard and deskread. Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, for each of issueboard, deskinbox and deskread), and its last line was `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 5 printed `ok` for all three packages. Row 7 printed `--- PASS: TestCLIOwnerMigrated (10.08s)`. Row 8 printed 26 PASS seed lines, ended with `seed passes=26` and printed no FAIL line. Row 9 printed `summary: 0 corroborated, 0 disproved, 15 unchecked, 0 brief(s) claiming nothing`; it is still the unpinned consumers form described in the 50bef70d5 block, so it shows only that nothing is disproved. After the run, `git status --porcelain --ignored` in the home listed only this brief, and the probe clone was clean after row 4's in-place mutation harness.

Verification-Attestation: medici-finance/assay#4959 run=7b24ab202f914c89abbe4ef9e8a3eab6cdc5f4aad176264514b4e2c45731fb34 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Review-gate reading at 40925e823: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "--` or `case "-` arms. Each main.go still builds a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:338).

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. I enumerated over the three owned main.go files at 40925e823 and over the e5941274e..40925e823 diff of the owned non-test sources (deskinbox flow.go and deskread main.go). That diff introduces no literal: it moves one import path and adds a boolean output field.
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:338, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171 and `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167. Reversible output and path defaults with unchanged values.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:287 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs with unchanged values and unchanged lines.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:338; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. Every bad-argument path in the pre-change hand-rolled parsers returned deskkit.ExitRefused, which the deskkit exit-code contract defines as 5, "refused". The value is unchanged at 40925e823, and row 4's harness (positive control and 9 plants) is caught, so the owner tests still pin it.

**VERIFY: PASS** — 9/9 Verify rows pass at merged main 40925e823 in the statusgen verifyrun witness above, with fail-first base e29b1335d (no risk-bearing row selected). Row 8 passes on this host with all 26 floor seeds. Row 9 keeps the unpinned-consumers check-definition caveat recorded in the 50bef70d5 block.

### Verifier re-pass — 2026-11-01, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier, model claude-opus-5-5), merged main 703a1d9ca

Re-verification at merged main 703a1d9ca092d176bdbae87cab4954a39300da56. The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of #2978, and it is an ancestor of this main; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. In the 402 commits since 40925e823, nothing changed under the deskinbox, issueboard, deskread or muhar command directories, the shared CLI package, this brief's mutation spec or the regression floor directory. The registry changed only for rows owned by desktools-v2/46. The mutation spec holds 9 mutations (3 owned commands × 3 plants) plus one positive control, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. The registry lists three entrypoints owned by desktools-v2/45 (deskinbox, deskread, issueboard), each in state `migrated`. `deskpathguard rederive` on this home reported 9 rows from base, 0 author-added.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun --fail-first --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419` run, from the root of the detached admitted home at 703a1d9ca. Host: darwin/arm64, go1.27.2, git 2.56.0, installed statusgen v1.0.67, with KUBECONFIG=/dev/null, GH_TOKEN and GITHUB_TOKEN unset, the real Go module and build caches, and TMPDIR outside the home. The brief's risk fields all read "no" and no Verify row carries a risk-bearing tag, so the fail-first audit selected no row at base, as the Base cells record. All 9 rows ran on the host and exited 0. This host has no gh at /usr/bin, so the no-gh fixture precondition behind row 8's earlier container result (#4008) holds here and the whole floor ran. Afterwards `statusgen verifyrun --check` on the brief reported 9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit.

Supplemental host probes (no acceptance credit). These re-ran rows 1 to 8 in a separate clone checked out at 703a1d9ca, and row 9 in the home, to capture the key lines that the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines and three `ok` lines, one each for deskinbox, issueboard and deskread. Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, for each of issueboard, deskinbox and deskread), and its last line was `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 5 printed `ok` for all three packages. Row 6 exited 0 with no output. Row 7 printed `--- PASS: TestCLIOwnerMigrated (26.15s)`. Row 8 exited 0, ended with `seed passes=26` and printed no FAIL line. Row 9 printed `summary: 0 corroborated, 0 disproved, 15 unchecked, 0 brief(s) claiming nothing`; it is still the unpinned consumers form described in the 50bef70d5 block, so it shows only that nothing is disproved. After the witness run, `git status --porcelain --ignored` in the home listed only this brief, and the probe clone was clean after row 4's in-place mutation harness.

Verification-Attestation: medici-finance/assay#5121 run=ff240cd0d6f13093790754f86558b0f0a5303b466b1828051bb51484a55df2c0 source=703a1d9ca092d176bdbae87cab4954a39300da56 brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Review-gate reading at 703a1d9ca: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "-` arms (the search exited 1 with no match). Each main.go still builds a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:338).

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. The 40925e823..703a1d9ca diff of the owned sources is empty, so it introduces no literal. I enumerated over the three owned main.go files and the values below:
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:338, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171 and `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167. Reversible output and path defaults.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:287 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:338; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. I read the pre-change main.go of each command at e29b1335d: the hand-rolled parsers' unknown-option and bad-value paths return deskkit.ExitRefused (deskinbox lines 141 to 143, issueboard lines 139 to 158, deskread lines 241 to 271), and the deskkit exit-code contract defines that as 5, "refused". The value is unchanged at 703a1d9ca.

**VERIFY: PASS** — 9/9 Verify rows pass at merged main 703a1d9ca in the statusgen verifyrun witness above, with fail-first base e29b1335d (no risk-bearing row selected). Row 8 passes on this host with all 26 floor seeds. Row 9 keeps the unpinned-consumers check-definition caveat recorded in the 50bef70d5 block.
### Verifier re-pass — 2026-11-01, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier, model claude-opus-5-5), merged main 282647d8e

Re-verification at merged main 282647d8e9a8094fd75372561a492537c6c2ac65, admitted by `deskdispatch --check-verifier` (binding below). The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of #2978, and it is an ancestor of this main; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. In the 129 commits since 703a1d9ca, nothing changed under the deskinbox, issueboard, deskread or muhar command directories, the shared CLI package, the deskkit exit codes or this brief's mutation spec. The registry changed only for rows owned by desktools-v2/47, desktools-v2/57, desktools-v2/80 and desk-containers/31; the clicontract change is in TestCLIRoutingMutations, and the regression change adds the TestDeskRunLauncherSuite seed. The registry still lists three entrypoints owned by desktools-v2/45 (deskinbox, deskread, issueboard), each in state `migrated`. The mutation spec holds 9 mutations (3 owned commands × 3 plants) plus one positive control, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. `deskpathguard rederive` on this home reported 9 rows from base, 0 author-added.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun --fail-first --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419` run, from the root of the detached admitted home at 282647d8e (2026-11-01 19:44:06Z to 19:48:44Z). Host: darwin/arm64, go1.27.2, git 2.56.0, installed statusgen v1.0.67, with KUBECONFIG=/dev/null, GH_TOKEN and GITHUB_TOKEN unset, the real Go module and build caches, and TMPDIR outside the home. No row is classed check:ci, so no container bracket applies. The brief's risk fields all read "no" and no Verify row carries a risk-bearing tag, so the fail-first audit selected no row at base, as the Base cells record. All 9 rows ran on the host and exited 0. Afterwards `statusgen verifyrun --check` on the brief reported 9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows); 0 author-added with no acceptance credit.

Supplemental host probes (no acceptance credit). These re-ran rows 1 to 8 in a separate scratch clone checked out at 282647d8e, and row 9 in the home, to capture the key lines that the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines and three `ok` lines, one each for deskinbox, issueboard and deskread. Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, for each of issueboard, deskinbox and deskread), and its last line was `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 5 printed `ok` for all three packages. Row 6 exited 0 with no output. Row 7 printed `--- PASS: TestCLIOwnerMigrated (24.49s)`. Row 8 exited 0, ended with `seed passes=26` and printed no FAIL line. Row 9 printed `summary: 0 corroborated, 0 disproved, 15 unchecked, 0 brief(s) claiming nothing`, followed by the tool's own `UNCHECKED entries are NOT passes` line. The probe clone was clean after row 4's in-place mutation harness, and after the witness run `git status --porcelain --ignored` in the home listed only this brief.

Verification-Attestation: medici-finance/assay#5177 run=6b49c520621fe2472861ea4c0beaf97088198462438253a48f498f968b38974f source=282647d8e9a8094fd75372561a492537c6c2ac65 brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong



Review-gate reading at 282647d8e: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "-` arms (the search found no match). Each main.go still builds a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:338).

Row 9 closure check. With the stream row at implemented, `statusgen --lint` at 282647d8e reports row 9 as NOTICE [consumer-delivery-range]: the command has no --brief, --delivery or --base, so on merged main it corroborates nothing (0 corroborated, 15 unchecked). In a separate scratch clone at 282647d8e carrying this brief with the witness above and the board row set to verified, `statusgen --lint` exited 1 with `PROBLEM: … Verify row 9 [consumer-delivery-range] consumer command has no explicit --base (the default becomes HEAD on merged main); post-merge consumer checks must name --brief and pin both --delivery and its first-parent --base.` (the only other PROBLEM there names desktools-v2/65, not this brief). So the implemented→verified flip cannot land a lint-clean tree. This is the check-definition blocker recorded in the 50bef70d5 block and tracked on medici-finance/assay#1927, which is still open. Pinning row 9 to the delivery range would only satisfy the lint's shape, as that block explains.

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. The 703a1d9ca..282647d8e diff of the owned sources is empty, so it introduces no literal. I enumerated over the three owned main.go files and the values below:
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:338, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171 and `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167. Reversible output and path defaults.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:287 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:338; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. I read the pre-change main.go of each command at e29b1335d: the hand-rolled parsers' unknown-option and bad-value paths return deskkit.ExitRefused (deskinbox lines 141 to 143, issueboard lines 139 to 158, deskread lines 241 to 271), and the deskkit exit-code contract defines that as 5, "refused". The value is unchanged at 282647d8e.

**VERIFY: BLOCKED** — all 9 Verify rows exit 0 at merged main 282647d8e in the statusgen verifyrun witness above, and rows 1 to 8 meet their obligations. Row 9 exits 0 with 0 disproved, but its unpinned post-merge form checks no delivery range (0 corroborated, 15 unchecked), and the lint promotes it to PROBLEM [consumer-delivery-range] once the row is verified, so closure is held on row 9's check definition (medici-finance/assay#1927, still open). No obligation failed; the item stays at implemented.

### Verifier re-pass — 2026-11-13, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier, model claude-opus-5-5), merged main 570cc3149

Re-verification at merged main 570cc3149c2982273060e8934901562951dfa866, admitted by `deskdispatch --check-verifier` (binding below). The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of medici-finance/assay#2978, and it is an ancestor of this main; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. Since 282647d8e the owned commands changed in three ways: deskread gained a `reviews` per-change kind and an `updatedAt` field on listed changes, and deskinbox and issueboard now read issues through the typed issue read (GetIssueTyped with the issue kind). None of these touches a command tree, a declared configuration key or the usage exit. The registry still lists three entrypoints owned by desktools-v2/45 (deskinbox, deskread, issueboard), each in state `migrated`. The mutation spec holds 9 mutations, so row 4 predicts `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. `deskpathguard rederive` on this home reported 9 rows from base, 0 author-added.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun --fail-first --base e29b1335dfa9cf24735fe48e485fcb74ef3eb419` run, from the root of the detached admitted home at 570cc3149 (2026-11-13 02:22:20Z to 02:24:10Z). Host: darwin/arm64, go1.27.4, git 2.56.1, installed statusgen v1.0.83, with KUBECONFIG=/dev/null, no forge credential in the environment, the real Go module and build caches, and TMPDIR outside the home. No row is classed check:ci, so no container bracket applies. The brief's risk fields all read "no" and no Verify row carries a risk-bearing tag, so the fail-first audit selected no row at base. Rows 1 to 7 and 9 exited 0; row 8 exited 1.

Row 8 diagnosis. In a separate scratch worktree at 570cc3149 the regression floor reproduced exit 1 with one failing seed: the go-binary subtest of deskdispatch's decision-child credential test failed at decisionauth_test.go:138 with "the fake decision child left no record — it never ran"; its legacy-script subtest passed. Since medici-finance/assay#6131, deskdispatch resolves the decision helper as `deskdecision` on PATH first (dispatch.go lines 103 to 112), and the test's go-binary arm prepends only a fake `deskclaim-ref` to the inherited PATH. This host has desk-tools v1.0.83 installed, so the real `deskdecision` on PATH wins over the planted fake decision script, and the fake never runs. With only the two PATH directories that hold the installed desk-tools binaries removed, the same floor exited 0, ended with `seed passes=26` and printed no FAIL line. The cause is a test-hermeticity defect in a seed this brief does not own, already tracked on medici-finance/assay#6279 (class medici-finance/assay#6300). It is not an observed failure of this brief's obligation, so row 8 is could-not-check on this host, the same disposition the 471fa0feb pass gave the gh-in-/usr/bin fixture (medici-finance/assay#4008).

Supplemental probes (no acceptance credit), run in the same scratch worktree to capture the key lines the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines and three `ok` lines, one each for deskinbox, issueboard and deskread. Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, then 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, for each of issueboard, deskinbox and deskread), and its last line was `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 7 printed `--- PASS: TestCLIOwnerMigrated (9.73s)`. Row 9 printed `consumers: no brief files in the diff against 570cc3149c2982273060e8934901562951dfa866 — nothing to corroborate`. The scratch worktree was clean after row 4's in-place mutation harness, and after the witness run `git status --porcelain --ignored` in the home listed only this brief.

Verification-Attestation: medici-finance/assay#6352 run=076f2ae804fcc301eab33a90d641666ab0ecc0259dc35a6cc2e582208eef7b1b source=570cc3149c2982273060e8934901562951dfa866 brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Review-gate reading at 570cc3149: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "-` arms (the search found no match). Each main.go still builds a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:346).

Row 9 closure check. With the stream row at implemented, `statusgen --lint` at 570cc3149 reports row 9 as NOTICE [consumer-delivery-range]. On merged main the command's default base is HEAD, so it corroborates nothing (the probe line above). In the scratch worktree carrying this brief with the witness above and the board row set to verified, `statusgen --lint` exited 1 with `PROBLEM: … Verify row 9 [consumer-delivery-range] consumer command has no explicit --base (the default becomes HEAD on merged main); post-merge consumer checks must name --brief and pin both --delivery and its first-parent --base.` and a second PROBLEM refusing the verified status because row 8's witness records a failure (brief-rule 30). The other PROBLEMs there name desk-tools/37, desktools-v2/65 and forge-neutral/54 (medici-finance/assay#4823) or the simulated row's missing Verified cell. Closure stays held on row 9's check definition, tracked on medici-finance/assay#1927, which is still open.

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. These are read-only board readers. I enumerated over the 282647d8e..570cc3149 diff of the owned non-test sources: it adds no numeric literal, bound, timeout or authority binding, only string keys (the `reviews` kind name and JSON field names). The values re-read at 570cc3149:
- `UsageExit = deskkit.ExitRefused` @ tools/desk/cmd/deskinbox/main.go:229, tools/desk/cmd/issueboard/main.go:226, tools/desk/cmd/deskread/main.go:346, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If it is wrong, callers misread a bad-argument refusal. An edit and a release undo it.
- `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167 and `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171. Reversible path and output defaults.
- `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:295 and `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:346; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept. I re-read the pre-change main.go of each command at e29b1335d: the hand-rolled parsers' refusal paths return deskkit.ExitRefused (deskinbox lines 109 to 191, issueboard lines 139 to 180, deskread lines 241 to 271), and the deskkit exit-code contract defines that as 5, "refused". The value is unchanged at 570cc3149.

**VERIFY: BLOCKED** — rows 1 to 7 meet their obligations at merged main 570cc3149 in the statusgen verifyrun witness above. Row 8 exits 1 on this host only because the installed deskdecision on PATH shadows a test fixture (medici-finance/assay#6279); with the installed desk-tools binaries off PATH all 26 floor seeds pass, so row 8 is could-not-check here. Row 9 exits 0 but corroborates nothing on merged main, and the lint promotes it to PROBLEM [consumer-delivery-range] on close, so closure stays held on row 9's check definition (medici-finance/assay#1927). No obligation of this brief failed; the item stays at implemented.

### Verifier re-pass — 2026-11-19, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier, model claude-opus-5-5), merged main 44a02f3dc

Re-verification at merged main 44a02f3dc7ab850eec2143981f060769ca9b492c, admitted by `deskdispatch --check-verifier` (binding below). The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of medici-finance/assay#2978, an ancestor of this main; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. Since 570cc3149 the owned commands changed only in deskinbox's comment reader (a per-request deadline, a page bound and a capped body read) plus new deskinbox tests and a new mutation spec, `tools/desk/cmd/deskinbox/mutations.json`; no command tree, declared configuration key or usage exit changed. The registry still lists deskinbox, deskread and issueboard as owned by desktools-v2/45, each `migrated`, and the mutation spec holds 9 mutations.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun` run from the root of the detached admitted home (2026-11-19 06:56:53Z to 07:01:28Z). Host: darwin/arm64, git 2.56.1, installed statusgen v1.0.88, in the declared verifier Git environment, with KUBECONFIG=/dev/null, no forge credential in the environment, and TMPDIR and GOCACHE outside the home. No row is classed check:ci, so no container bracket applies. The risk fields all read "no" and no row carries a risk-bearing tag. Three earlier tries ran no row and wrote nothing. Two were fail-first tries: with `--base e29b1335d` alone verifyrun refused (`--base ... is refused: it is not the merge-base of HEAD and origin/main, and the witness records no delivering commit`), and with `--delivering-commit 186d262f6` added it refused (`it cannot be read through the library read path ... GIT_CONFIG_COUNT is set in the environment`, medici-finance/assay#7007). A third, plain run was refused at admission over a malformed script line (the brief path ran into the next word). All 9 rows exited 0. Afterwards `statusgen verifyrun --check` reported 9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows).

Supplemental probes (no acceptance credit), run in a separate scratch clone at 44a02f3dc to capture the key lines the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines and three `ok` lines (deskinbox, issueboard, deskread). Row 4 printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, 9 CAUGHT (help after a config read, an undeclared env binding and one dropped legacy form, per command), and last line `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 7 printed `--- PASS: TestCLIOwnerMigrated (13.69s)`. Row 8 exited 0, ended `seed passes=26` with no FAIL line; the deskdecision shadowing seen on 2026-11-13 (medici-finance/assay#6279, still open) did not reproduce, with the installed desk-tools still on PATH. Row 9 exited 0. On a clean detached checkout of merged main 44a02f3dc (origin/main at that commit, no tracked or untracked changes), it prints one line: `consumers: no brief files in the diff against 44a02f3dc7ab850eec2143981f060769ca9b492c — nothing to corroborate`. An earlier scratch-clone read printed a `summary: ... 218 unchecked` line. That clone's origin/main did not point at merged main, so the read judged a different diff and is withdrawn.

Verification-Attestation: medici-finance/assay#7181 run=9068e12346a77a15d4b98d141fba78e768871a3ad622b4571fa1361b43785bea source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Review-gate reading at 44a02f3dc: the non-test source of deskinbox, issueboard and deskread has no flag.Parse, no flag.NewFlagSet and no `case "-` arms. Each main.go still builds a cli.Run (Cobra) tree with `UsageExit: deskkit.ExitRefused` (deskinbox main.go:229, issueboard main.go:226, deskread main.go:346).

Row 9 closure check. In the scratch clone carrying this brief with the witness above and the board row set to verified, `statusgen --lint` exited 1 with `PROBLEM: … Verify row 9 [consumer-delivery-range] consumer command has no explicit --base (the default becomes HEAD on merged main); post-merge consumer checks must name --brief and pin both --delivery and its first-parent --base.` The other three PROBLEMs there name desk-tools/37, desktools-v2/65 and forge-neutral/54 (origin authority unavailable in the scratch clone). Closure stays held on row 9's check definition (medici-finance/assay#1927, still open).

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. I enumerated over the 570cc3149..44a02f3dc diff of the owned non-test sources, which adds two literals, and re-read the standing values:
- `commentsRequestTimeout = 30 * time.Second` @ tools/desk/cmd/deskinbox/detail.go:74 and `maxCommentPages = 100` @ tools/desk/cmd/deskinbox/detail.go:89. Reversible read bounds; a wrong value makes one inbox render refuse or wait longer, undone by an edit and a release.
- `UsageExit = deskkit.ExitRefused` @ deskinbox main.go:229, issueboard main.go:226, deskread main.go:346, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51. If wrong, callers misread a bad-argument refusal; an edit and a release undo it.
- `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167, `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171, `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:295, `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:229 and deskread main.go:346; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept; the pre-change hand-rolled parsers at e29b1335d returned deskkit.ExitRefused on their refusal paths, and the deskkit contract defines it as 5, "refused". Unchanged at 44a02f3dc.

**VERIFY: BLOCKED** — all 9 rows exit 0 at merged main 44a02f3dc in the statusgen verifyrun witness above, and rows 1 to 8 meet their obligations. Row 9 exits 0 but corroborates nothing on merged main (it prints "no brief files in the diff ... nothing to corroborate"), and the lint promotes it to PROBLEM [consumer-delivery-range] on close, so closure stays held on row 9's check definition (medici-finance/assay#1927). No obligation failed; the item stays at implemented.

### Verifier re-pass — 2026-11-25, verify-desk (non-implementer, strong tier, model claude-opus-5-5), merged main 77ff0f222

Re-verification at merged main 77ff0f2222a28df926c38ad30fea4a368173712e, admitted by `deskdispatch --check-verifier` (binding below, medici-finance/assay#7700). The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of medici-finance/assay#2978, an ancestor of this main; its first parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. The Verify table is unchanged since the 2026-11-22 pin of row 9 (medici-finance/assay#7477). Since 44a02f3dc the owned commands gained new deskinbox verbs (show and changes, each a Cobra subcommand on the same tree) and new deskread kinds (commit-changes and change-trust, with one new declared key, sha); no usage exit changed and no hand-rolled parser came back (no flag.Parse or flag.NewFlagSet in the non-test sources of the three packages). The registry still lists deskinbox, deskread and issueboard as owned by desktools-v2/45, each in state migrated, and the mutation spec is unchanged since 44a02f3dc with 9 mutations.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun` run from the root of the detached admitted home (2026-11-25 04:44:31Z to 04:47:32Z). Host: darwin/arm64, git 2.56.1, go 1.27.4, installed statusgen v1.0.94, in the declared verifier Git environment, with KUBECONFIG=/dev/null, no forge credential in the environment, and TMPDIR and GOCACHE outside the home. No row is classed check:ci, so no container bracket applies. The risk fields all read "no" and no row carries a risk-bearing tag, so the plain run applies, not fail-first. All 9 rows exited 0, and `statusgen verifyrun --check` reported 9 pass, 0 fail, 0 could-not-run/missing (of 9 Verify rows), 0 author-added.

Supplemental probes (no acceptance credit), run in the same home after the witness, to capture key lines the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines and three `ok` lines (deskinbox, issueboard, deskread). Row 7 printed `--- PASS: TestCLIOwnerMigrated (16.25s)`. Row 9 exited 0 and printed `summary: 4 corroborated, 0 disproved, 11 unchecked, 0 brief(s) claiming nothing`: CORROBORATED for the deskinbox, issueboard and deskread directories and the CLI migration registry, and UNCHECKED for the 11 doc and script consumers whose entries read "legacy invocation forms kept; quoted help reconciled", each because the delivery's diff touches none of those files. The tool then prints `UNCHECKED entries are NOT passes — each one's truth is the reviewer's call, stated in the brief's Verify Expect column (brief-rule 9).` Row 4's spec count is 9, so its own last-line comparison required `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. A read-only `statusgen --lint` on the home printed no PROBLEM naming this brief. It printed three NOTICEs [gotest-run-vacuous] on rows 1 to 3 that say the rows carry no `--- PASS:` assertion. That reading is wrong for these rows: each counts `--- PASS:` lines and requires exactly 3, so a missing, renamed or failing test reddens the row.

Verification-Attestation: medici-finance/assay#7700 run=5170da70acfab719f7e49b713abef2cae853beb3470f328fcc31bc65d9b526f5 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Row 9 grading. The pinned command matched its exact counts and exited 0, and nothing was disproved. Its Expect ("exit 0; no declared consumer routing disproved by the change") does not say how the 11 UNCHECKED self-routes are graded, and brief-rule 9 places that residue in the Expect and says UNCHECKED is never a pass. So the row's output reads as a pass under one grading and as unestablished under the other, and this verifier does not pick one. Row 9 is held as could-not-run (check-definition) until its Expect states how those 11 entries are graded. Tracked on medici-finance/assay#1927 (open) and medici-finance/assay#3481 (open).

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. I enumerated over the 44a02f3dc..77ff0f222 diff of the owned non-test sources (deskinbox, issueboard, deskread) and re-read the standing values:
- `0700` (state directory mode) @ tools/desk/cmd/deskinbox/changes_state.go:53 and `0600` (lock file mode) @ tools/desk/cmd/deskinbox/changes_state.go:56; `Version: 1` (change-state schema) @ tools/desk/cmd/deskinbox/changes_state.go:68; `remind-after` default `0` (disabled) @ tools/desk/cmd/deskinbox/changes.go:55. Local state for the new changes verb; a wrong value is undone by an edit and a release.
- `runeTrunc(..., 350)` @ tools/desk/cmd/deskinbox/show_gate.go:113 and `ListRecentCommits(fr, 1)` @ tools/desk/cmd/deskinbox/show_gate.go:44 and :60. Display and read bounds; reversible.
- `len(s) != 40` (full commit SHA) @ tools/desk/cmd/deskread/main.go:508. If wrong, deskread commit-changes accepts an abbreviated SHA or refuses a full one; reversible.
- `ciTransportKinds` adds `"issue": true, "label-events": true` @ tools/desk/cmd/deskread/main.go:249. An authority binding: read-only kinds served under the CI workflow token, same-repository only. If wrong, CI can read two more read-only kinds; reversible by an edit and a release. Outside this brief's own deliverables (added by a later change).
- Standing values, unchanged: `UsageExit = deskkit.ExitRefused` @ deskinbox main.go:234, issueboard main.go:226, deskread main.go:356, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51; `max-parallel Default = "6"` @ tools/desk/cmd/deskread/main.go:305; `root Default = "."` @ tools/desk/cmd/issueboard/main.go:167; `projection Default = "full"` @ tools/desk/cmd/issueboard/main.go:171; `commentsRequestTimeout = 30 * time.Second` @ tools/desk/cmd/deskinbox/detail.go:74; `maxCommentPages = 100` @ tools/desk/cmd/deskinbox/detail.go:89; `escalateSLADays = 6` @ tools/desk/cmd/issueboard/board.go:93. Reversible knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:234 and deskread main.go:356; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept; the pre-change hand-rolled parser at e29b1335d returned deskkit.ExitRefused on its refusal paths, and the deskkit contract defines 5 as "refused". Unchanged at 77ff0f222 (only the line numbers in deskinbox and deskread moved).

**VERIFY: BLOCKED** — all 9 rows exit 0 at merged main 77ff0f222 in the statusgen verifyrun witness above, and rows 1 to 8 meet their obligations. Row 9 matched its pinned counts (4 corroborated, 0 disproved, 11 unchecked), but its Expect does not grade the 11 UNCHECKED self-routes that brief-rule 9 says it must, so its acceptance is unestablished (check-definition; medici-finance/assay#1927, medici-finance/assay#3481). No obligation failed; the item stays at implemented.

### Verifier re-pass — 2026-12-05, assay-verifier-app[bot] (verify-desk, non-implementer, strong tier, model claude-opus-5-5), merged main 9354d68a5

Re-verification at merged main 9354d68a5d0cb8e26811f9d399d1569fce5c2370, admitted by `deskdispatch --check-verifier` (binding below, medici-finance/assay#8466). The delivering change is still 186d262f60d60ffe80cb13f2f660b90cc76eab71, the squash merge of medici-finance/assay#2978, on this main's first-parent chain; its parent is e29b1335dfa9cf24735fe48e485fcb74ef3eb419. Since 77ff0f222 the owned commands changed in deskinbox (the changes verb's state files gained owner-only permission checks with unix and windows variants, and the show verb gained a risk reader over trusted bot comments) and in issueboard (the inbox `to:` filter now folds loop names onto roles); no usage exit changed and no hand-rolled parser came back (no flag.Parse, flag.NewFlagSet or `case "-` arm in the non-test sources of the three packages). The registry still lists three rows owned by desktools-v2/45, each in state migrated, and the mutation spec holds 9 mutations.

Executor: the witness table directly below comes from this pass's own `statusgen verifyrun --fail-first --base e29b1335d --delivering-commit 186d262f6`, run from the root of the detached admitted home (2026-12-05 03:15:36Z to 03:19:26Z). Host: darwin/arm64, installed statusgen v1.0.98, in the declared verifier Git environment, with KUBECONFIG=/dev/null, no forge credential in the environment, and TMPDIR and GOCACHE outside the home. No row is classed check:ci, so no container bracket applies. The fail-first run reported "no risk-bearing row in this table; every row is recorded not-selected at base", so every Base cell reads not-selected: the base half establishes nothing either way. All 9 rows exited 0.

Verification-Attestation: medici-finance/assay#8466 run=17cf63f3e683bdd7408c860f6a73976ed186462b82dfe37f7ca40b0c4d0698fa source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-45-migrate-the-board-reader-verbs-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Supplemental probes (no acceptance credit), rerun in the same home after the witness to capture the key lines the witness keeps only as digests. Rows 1, 2 and 3 each printed three `--- PASS:` lines and three `ok` lines (deskinbox, issueboard, deskread). Row 4's spec count is 9; muhar printed `Harness healthy: baseline GREEN, positive control CAUGHT.`, 9 CAUGHT (help after a config read, an undeclared config key binding and one dropped legacy form, for each of the three commands) and last line `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`. Row 7 printed `--- PASS: TestCLIOwnerMigrated (19.00s)`. Row 8 ended `seed passes=26` with no FAIL line. Row 9 printed CORROBORATED for the deskinbox, issueboard and deskread directories and the CLI migration registry, and `summary: 4 corroborated, 0 disproved, 11 unchecked, 0 brief(s) claiming nothing`.

Held rows (acceptance-transition, human-action). The Verify table at this main differs from the table the delivery 186d262f6 landed (which equals the table at its parent e29b1335d) in two rows, and no approved acceptance-transition payload is on record for this brief:
- Row 4: its Command and its Expect were both rewritten after delivery by the medici-finance/assay#5864 sweep (merge 3b0f97a4f4, 2026-11-08); the delivered command was the plain muhar invocation, with no version bump. The amended row exits 0 and its output meets both the delivered and the amended Expect (9 caught, 0 NOT CAUGHT), but an amended row takes no acceptance credit without an approved transition. Held: deferred, human-action, medici-finance/assay#7869.
- Row 9: its Command was changed after delivery by medici-finance/assay#7477 (merge 43521552dac0, from the unpinned `statusgen --root . --consumers` to the pinned delivery and base form), and its Expect was then changed by medici-finance/assay#7786 (merge 2e231c5fab, version 2 to 3). It exits 0 and matches its pinned counts, but it cannot be credited without an approved transition. Held: deferred, human-action, medici-finance/assay#7869.
The 11 UNCHECKED consumer entries of row 9 (the doc and script consumers marked "legacy invocation forms kept; quoted help reconciled") remain separate review obligations under the amended Expect; this pass does not grade them.

Risk-bearing value. Risk metadata is present: all four fields read "no", and the brief is not irreversible. I enumerated over the 77ff0f222..9354d68a5 diff of the owned non-test sources (deskinbox, issueboard, deskread) and re-read the standing values:
- `0o600` (changes state file mode) @ tools/desk/cmd/deskinbox/changes_files_unix.go:24 and `perm&0o077 != 0` (refuse a group- or world-accessible cursor scope) @ tools/desk/cmd/deskinbox/changes_files_unix.go:51. Local state permissions; a wrong value is undone by an edit and a release.
- `runeTrunc(..., 200)` @ tools/desk/cmd/deskinbox/changes.go:161 and :168, and `len(rev) > 12` (short revision) @ tools/desk/cmd/deskinbox/show_gate.go:151. Display bounds; reversible.
- `c.Author.Type != "Bot"` with `deskkit.TrustedAuthorID` @ tools/desk/cmd/deskinbox/show_risk.go:66. An authority binding: the show verb's risk reader trusts only non-minimized comments by roster-trusted bot accounts. If wrong, the inbox renders a risk class from an untrusted comment; a display-only read, reversible by an edit and a release. Outside this brief's own deliverables (added by a later change).
- Standing values, unchanged: `UsageExit = deskkit.ExitRefused` @ deskinbox main.go:234, issueboard main.go:226, deskread main.go:356, with `ExitRefused = 5` @ tools/desk/internal/deskkit/exitcodes.go:51.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/issueboard/main.go:226 (same at deskinbox main.go:234 and deskread main.go:356; ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51) — the Ground rules require existing exit codes to be kept; the pre-change hand-rolled parsers at e29b1335d returned deskkit.ExitRefused on their refusal paths, and the deskkit contract defines 5 as "refused". Unchanged at 9354d68a5.

**VERIFY: BLOCKED** — all 9 rows exit 0 at merged main 9354d68a5 in the statusgen verifyrun witness above, and rows 1, 2, 3, 5, 6, 7 and 8 meet their obligations. Rows 4 and 9 were amended after delivery (medici-finance/assay#5864; medici-finance/assay#7477 and medici-finance/assay#7786) with no approved acceptance transition, so they are held for the human act (human-action; medici-finance/assay#7869). No obligation failed; the item stays at implemented.

## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
