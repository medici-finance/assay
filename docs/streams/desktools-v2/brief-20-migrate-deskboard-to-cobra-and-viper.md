---
brief: "assay:assay:desktools-v2:20"
title: "Migrate deskboard to Cobra and Viper"
why: >-
  deskboard renders the cross-stream board every desk reads at boot, and parses its arguments
  by hand. A Cobra tree gives it standard help and option forms without changing the board
  text the desks parse.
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
id: "b94c18ca-7a35-4495-8745-c07ff547e02f"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "assay:assay:desktools-v2:60 — consumer routing for the 2026-10-16 performance amendment"
  - "2026-10-16 performance authoring amendment, inspected origin/main eba941721; docs/streams/desktools-v2/README.md performance priority"
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/20)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/deskboard: fixed-here (command tree, declared configuration, contract tests)"
  - "docs/quality/QUALITY.md: out-of-scope (invocation forms preserved and replayed by cli_test.go; no quoted help changed)"
  - "tools/desk/README.md: fixed-here (roster inspection uses deskroster repos --scope write; help and version read no roster)"
  - "docs/adopting-assay.md: fixed-here (applicability and verification use local deskroster write-scope inspection without board roots; retain command exit and inspect effective values)"
  - "plugins/assay/scripts/assay-inbox.sh: out-of-scope (invocation forms preserved and replayed by cli_test.go; no quoted help changed)"
  - "plugins/assay/skills/worker-desk/SKILL.md: out-of-scope (invocation forms preserved and replayed by cli_test.go; no quoted help changed)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: out-of-scope (invocation forms preserved and replayed by cli_test.go; no quoted help changed)"
  - "docs/streams/desktools-v2/cli-migration.json: fixed-here (owned rows flip to migrated)"
files:
    - tools/desk/cmd/deskboard
    - tools/desk/cmd/deskboard/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-20.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-board.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskboard -run ''^TestCLIHelpOffline$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskboard -run ''^TestCLIConfigFlow$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskboard -run ''^TestCLILegacyForms$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-20.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar''s last line itself (`n` is the spec''s mutation count), because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "5"
    class: host
    run: cd tools/desk && go test -count=1 ./cmd/deskboard/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "6"
    class: host
    run: cd tools/desk && GOOS=windows go vet ./cmd/deskboard
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "7"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/20 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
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
    run: statusgen --root . --consumers --brief desktools-v2/20 --delivery cc86c03eb5d44f91b7a4cf9aa1fb777c63ef62f0 --base e3bcdda4f1984958c5bd396a35963c093b13d4bd
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: output, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved'}
    text: no declared consumer routing disproved by the change
  - id: "10"
    class: ci
    tags: [flow, mutation]
    run: '(cd tools/desk && out=$(mktemp) && trap ''rm -f "$out"'' 0 && GOWORK=off go test -count=1 -v -run ''^TestCLIHelpDoesNotDiscoverManifests$'' ./cmd/deskboard/ > "$out" && grep -F -- ''--- PASS: TestCLIHelpDoesNotDiscoverManifests '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; compiled help/version with malformed config and a large manifest fixture performs zero operational config/discovery/custody reads; moving discovery before help fails
---

# Brief 20 — Migrate deskboard to Cobra and Viper

## Context

files:
- `tools/desk/cmd/deskboard` — `deskboard`; module tools/desk; parser: manual os.Args parsing; 8975 LOC, ~19 verbs, ~0 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskboard/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-20.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-board.md` (planned).

facts:
- deskboard parses `os.Args` manually; its stdout is read by desk skills and loops, so non-help output is byte-compatible.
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

1. Build a Cobra command tree for `deskboard`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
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

## Performance reuse amendment — 2026-10-16

Keep this brief's parser ownership and existing compatibility rows. The shared credential
implementation belongs to /58–59, runtime manifest discovery to /60 and timing semantics to
/61–62. Help/version acceptance includes every pre-handler entrypoint step: no config echo,
activation discovery, file/index read, credential lookup or child process may occur first.
Count those effects in the compiled command test, not only inside the handler. If the shared
performance recorder is armed, a local best-effort performance record remains subject to its
existing explicit consent; help must not read operational configuration to classify itself.
Retain the one measurement finalizer when moving to Cobra. Do not reset the timer after
parsing, add a second writer or reintroduce a minter callout in an adapter.


## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->
<!-- Independent verifier records actual command, exit, output, date and runner. -->

Verification-Attestation: medici-finance/assay#3359 run=f26761b905f34c6eaf1288515597d0eb1ea3728ef1bf5ad0a5dd575db83f94a2 source=56615f9ab834a2218709271e55ce3cc4ba80c991 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=gpt-6.1-sol tier=strong


### Independent observations — 2026-10-18

Source: 56615f9ab834a2218709271e55ce3cc4ba80c991. Delivering PR [#3248](https://github.com/medici-finance/assay/pull/3248) is merged as cc86c03eb5d44f91b7a4cf9aa1fb777c63ef62f0; it is an ancestor of the observed source. Runner: assay-verifier-app[bot], independent gpt-6.1-sol / strong. Expectations were written from the brief and CLI contract before implementation/diff inspection.

The execution-witness table above is the original statusgen verifyrun result (exit 0). The following table is a separate exact-command replay retaining complete output, including the files to which rows 1–3 and 7 redirect. Each numbered row discharges the matching Verify row.


Row 9 satisfies only its stated no-disproved-routing criterion. Its eight UNCHECKED claims were unchanged relative to this already-merged checkout; this instrument does not corroborate them. Source review of the delivering diff confirmed the roster-inspection documentation routes through deskroster repos --scope write; parser replay covers the retained board callers. Native Windows behavior remains with the CI lane; row 6 checks cross-compilation only.

Protected-path follow-up: a complete forge label-history read found current wrote-to-the-test and approval-needed on PR #3248. That label was discovered after the original witness had started. deskpathguard rederive exited 0 with "0 row(s), 0 author-added, base=56615f9ab834a2218709271e55ce3cc4ba80c991"; zero rows is a tool limitation here, not proof of coverage. A direct byte comparison of the entire Verify table at delivering parent cc86c03^ and the admitted source returned True, establishing that all nine commands and expectations predate this delivery. The full-output replay ran after that comparison. The status-transition wording in docs/protected-paths.md lines 62–65 and the brief's gate:model metadata are returned to the supervisor for lifecycle handling; this verifier changes no lifecycle field.

Risk enumeration: topology.yaml line 206 classes the changed deskboard path. The retained mechanical inventory covers all 14 files in cc86c03^..cc86c03, with 613 added-line string, number and boolean tokens, each source-located and ranked. Highest are the dispatch filter binding and accepted vocabulary; CLI bounds/arity/output tokens follow; documentation, registry, test and mutation literals rank last. All are reversible by edit/redeploy. Operational defaults remain min-age-hours="48" (main.go:108), merge-now-threshold="20m" (:109), unreviewed-threshold="30m" (:110), false output/throughput flags (:103–106,115), empty out (:107), quota floor 500 (readcost.go:63), floor minimum 0 (main.go:251), positive age/PR minimum 1 (:232,:207), and reviews/diff arity 2 versus files 2..3 (:199–203). No risk yes or risk-bearing/live/mutating/end-to-end Verify class exists, so fail-first is not required.

RISK-VALUE: DERIVED — tier.default = "" @ tools/desk/cmd/deskboard/main.go:114 — omitted tier retains the pre-delivery admission contract: a board without a dispatcher tier applies no tier filter; an explicitly supplied empty or unknown tier is refused before execution.

RISK-VALUE: DERIVED — execTierValues = []string{"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183 — the CLI and direct domain boundary both call CanonicalDispatchTier, whose single vocabulary mirrors the brief-schema exec-tier set; the parser migration introduces no new tier authority.

**VERIFY: PASS** — all nine stated Verify rows passed at the admitted source; lifecycle eligibility remains with the supervisor.

### Independent re-verification after the 2026-10-16 amendment — 2026-10-18

Source: a724e99dcd89a00f22de274f92ef0ca54fa918da (merged main). The earlier verification above ran at 56615f9ab834, before commit 379310083 (#3190) raised this brief to version 2 and added Verify row 10 plus the performance reuse amendment, so it covered nine rows. This pass runs all ten rows at the admitted source. Runner: assay-verifier-app[bot], dispatched non-implementer, claude-opus-5-5 / strong. Rows 1-3, 7 and 10 were run twice: once exactly as written (exit code recorded below) and once with the redirected file printed, for the key output line.


Row 10 is this brief's own deliverable under its 2026-10-16 performance reuse amendment (help/version must perform no operational config, discovery or custody read, counted in the compiled command test). The delivering PR #3248 (cc86c03eb5d4) predates the amendment, and no later commit to tools/desk/cmd/deskboard adds the test. Rows 1-9 still pass at the admitted source. Failure class: amended Verify row with no implementation; this is a re-opened scope gap, not a regression in the merged migration.

Risk enumeration (diff scope: cc86c03^..cc86c03, the 14 files of the delivering change, plus the brief's Deliverables). Literals introduced or carried through the new bindings in tools/desk/cmd/deskboard/main.go: min-age-hours Default "48" @ main.go:108 (pre-migration stalledMinAgeDefault = 48 @ stalled.go:50); merge-now-threshold Default "20m" @ main.go:109 (pre-migration 20 * time.Minute); unreviewed-threshold Default "30m" @ main.go:110 (pre-migration 30 * time.Minute); table/json/delta/quiet/throughput Default false @ main.go:103-106,115; out Default "" @ main.go:107; tier Default "" @ main.go:114; files arity max 3 versus 2 for the other PR verbs @ main.go:199-203; PR number lower bound n <= 0 refused @ main.go:207; min-age lower bound o.minAge <= 0 refused @ main.go:232; rate floor o.floor < 0 refused @ main.go:251; UsageExit deskkit.ExitRefused = 5 @ internal/deskkit/exitcodes.go:51; defaultRateFloor = 500 @ readcost.go:63 (unchanged, now reached through the Viper fallback); execTierValues = []string{"any", "strong"} @ internal/deskkit/modelstamp.go:183 (unchanged vocabulary, consumed by the tier binding). Ranking: none is irreversible. The highest is the tier binding and its vocabulary (a wrong value mis-filters dispatch candidates), then the usage exit code (callers branch on it), then the operational thresholds and output flags; every one is undone by an edit and redeploy, and the brief's risk frontmatter is all "no".

RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:114 — only a flag-sourced value enters CanonicalDispatchTier (main.go:254); an omitted tier keeps the pre-migration behaviour of applying no tier filter, and an explicit unknown value is refused before any read.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:219 with the constant at tools/desk/internal/deskkit/exitcodes.go:51 — the CLI contract maps unknown flags and bad values to the shared refused exit, the same code the hand-rolled parser returned for refusals, so callers that branch on exit 5 keep working.

RISK-VALUE: DERIVED — min-age-hours Default = "48", merge-now-threshold Default = "20m", unreviewed-threshold Default = "30m" @ tools/desk/cmd/deskboard/main.go:108-110 — each equals the pre-migration constant (stalledMinAgeDefault = 48, 20 * time.Minute, 30 * time.Minute), so the migration changes no board threshold; these are reversible operational knobs.

Verification-Attestation: medici-finance/assay#3413 run=101d9fb421a83b8631166f19204c99366533a5c5c52ea0b5f2cf294d1dc718f0 source=a724e99dcd89a00f22de274f92ef0ca54fa918da brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests does not exist in ./cmd/deskboard at a724e99dcd89 (exit=1, no PASS line); rows 1-9 pass. The amendment's help-before-discovery test is undelivered.


### Re-wake verification — 2026-10-19

Runner: local docker container, image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie@sha256:47667934874913a449b96faa7ef4777fa285d9ec29126ee80ed61c45b7cccf0e, git 2.47), `--network none`, sandbox=container-netns, default seccomp, per the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). Source 0e661b6e15de107efcf05ed7d8d0d21983eb3afa; independent verifier claude-opus-5-5 / strong.

Verification-Attestation: medici-finance/assay#3518 run=4964d0f10c282156d5b5d38e3bb86366b3ee4649607af09ac2c3fc48aab92790 source=0e661b6e15de107efcf05ed7d8d0d21983eb3afa brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

The prior Evidence verdict (2026-10-18 at a724e99dcd89) was FAIL on row 10 alone; since then the only change under tools/desk/cmd/deskboard is f4f2a9209 (a withdrawn-brief reconcile disposition in the stalled report), which adds no test.

Row 10 — real deliverable defect. The witness records exit=1, and a by-hand run on darwin agrees: go test exits 0 with "testing: warning: no tests to run" and "ok .../cmd/deskboard [no tests to run]", so the grep finds no PASS line. No function named TestCLIHelpDoesNotDiscoverManifests exists in tools/desk/cmd/deskboard at the source or at origin/main 9f0cd4a5f79f; the only one is in tools/desk/cmd/deskdispatch (brief desktools-v2/21's matching row, which passes there). The row is not stale: the test name was never renamed or removed from this package, because it was never delivered here. The 2026-10-16 performance amendment requires a compiled-command help-before-discovery effect count, and that test has not been written for deskboard. Rows 1-9 pass in the witness and by hand.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:219, constant at tools/desk/internal/deskkit/exitcodes.go:51 — unchanged since the prior derivation; the shared refused exit is what callers branch on.
RISK-VALUE: DERIVED — min-age-hours "48", merge-now-threshold "20m", unreviewed-threshold "30m" @ tools/desk/cmd/deskboard/main.go:108-110 — unchanged, equal to the pre-migration constants; reversible operational knobs.

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests is still absent from ./cmd/deskboard at 0e661b6e15de (exit=1, no PASS line); rows 1-9 pass.

### Re-verification — 2026-10-21

Runner: rows 1-8 and 10 in the local container image assay-verify:go1.27-py (id sha256:9951b77a257f, go1.27.2 linux/arm64, git 2.47.3) with `--network none`, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the source and module cache mounted read-only and the commands run in a tmpfs copy. Row 8 was also run on the darwin host in a scratch clone at the source (GOPROXY=off), because the container result is environmental (see below). Row 9 ran on the darwin host (statusgen v1.0.54). Source c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a; independent verifier claude-opus-5-5 / strong.

Verification-Attestation: medici-finance/assay#3966 run=ce10944622256969b914901b9cdbb210bf6c769756569680e932c250ee128f83 source=c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


Row 10 stays a real deliverable defect, the same as the 2026-10-18 and 2026-10-19 passes: the performance amendment's compiled-command help-before-discovery test was never written for deskboard. Recent deskboard commits (the token-classification fixes and their tests) add no test of that name.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:225, constant at tools/desk/internal/deskkit/exitcodes.go:51 — the CLI contract maps unknown flags and bad values to the shared refused exit, the code the hand-rolled parser returned, so callers that branch on exit 5 keep working.
RISK-VALUE: DERIVED — min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ tools/desk/cmd/deskboard/main.go:110-112 — equal to the pre-migration values (stalledMinAgeDefault = 48 at tools/desk/cmd/deskboard/stalled.go:50, 20 and 30 minutes); reversible operational knobs.

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests is still absent from ./cmd/deskboard at c82a8c5f807b (exit=1, no PASS line); rows 1-9 pass (row 8 on host; its container red is the fixture's environment assumption). (blocker: #2111)

Outcome record: no outcome record was written for this 2026-10-21 pass, and none is written for it now, because its source c82a8c5f807b is superseded. The verify-fail outcome record on this branch, landed through #4181 with `deskevidence --outcome-record`, belongs to the 2026-10-25 re-verification below and attests source 61eb62a4a61b.

### Re-verification — 2026-10-25

Runner: rows 1-9 ran on the darwin arm64 host with statusgen v1.0.59 (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`). Row 10 is `check:ci`; the host cannot provide the `unshare --net` sandbox, so it ran inside the closed admission bracket (host `--open-bracket`, then `statusgen verifyrun --sandbox=container-netns --rows 10` in a `--network none` container with the engine's default seccomp profile, then host `--close-bracket`; `--bracket-digest` reports verdict=match). The container image is linux/amd64 (go1.27.2, git 2.39.5), digest below; GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, with the source tree and module cache mounted read-only; statusgen inside is the v1.0.59 linux-amd64 release binary. Source 61eb62a4a61bce0f2e0c69b98f1906de80400316; independent verifier claude-opus-5-5 / strong.

Verification-Attestation: medici-finance/assay#4374 run=6f15409856f46df1aa0f2527584e5794b71eb03048910faaa36e170c0fc40f80 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9
Container-Image: sha256:840101ee78c4f508da9d7e035a553fa0c1e5e4f73bf3dd4859091d55dd7687f4
Verification-Attestation: medici-finance/assay#4374 run=6f15409856f46df1aa0f2527584e5794b71eb03048910faaa36e170c0fc40f80 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6f15409856f46df1aa0f2527584e5794b71eb03048910faaa36e170c0fc40f80 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 tree=sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9 witness=sha256:b63600bf3a7fa1a7031e31d2b80c561c4992141613375c4fb80df6819352d647 opened=2026-10-25T13:36:24Z closed=2026-10-25T13:43:06Z before=receipt after=check-verifier

Supplemental observation, no acceptance credit: in the same container image, `go test -count=1 -v -run '^TestCLIHelpDoesNotDiscoverManifests$' ./cmd/deskboard/` prints "testing: warning: no tests to run" and "ok .../tools/desk/cmd/deskboard [no tests to run]" (exit 0), so row 10's grep finds no PASS line. Under tools/desk, the only `func TestCLIHelpDoesNotDiscoverManifests` is at ./cmd/deskdispatch/cli_test.go:47. This is the same defect the 2026-10-18, 2026-10-19 and 2026-10-21 passes found: the performance amendment's help-before-discovery test was never written for deskboard.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:233, constant at tools/desk/internal/deskkit/exitcodes.go:51 — unknown flags and bad values map to the shared refused exit, the code the hand-rolled parser returned, so callers that branch on exit 5 keep working.
RISK-VALUE: DERIVED — min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ tools/desk/cmd/deskboard/main.go:111-113 — equal to the pre-migration values (stalledMinAgeDefault = 48 at tools/desk/cmd/deskboard/stalled.go:50, 20 and 30 minutes); reversible operational knobs.

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests is still absent from ./cmd/deskboard at 61eb62a4a61b (exit=1 in the network-off container, no PASS line); rows 1-9 pass on the host. (blocker: #2111)

Outcome record: this pass's verify-fail outcome record (9 of 10 rows passed, blocker #2111, source 61eb62a4a61b) is written with `deskevidence --outcome-record` under docs/streams/verify-outcomes/desktools-v2/ on this Evidence branch.
### Re-verification — 2026-10-27

Runner: dispatched independent verifier, claude-opus-5-5, strong tier. Source 79e67f655798746322990d3f8da19cbef8bd1218 (merged main). Rows 1-9 ran on the darwin arm64 host with statusgen v1.0.63 (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, exit 0). Row 10 is `check:ci`. The host cannot provide the `unshare --net` sandbox, so row 10 ran inside the closed admission bracket: host `--open-bracket`, then `statusgen verifyrun --sandbox=container-netns --rows 10` in a `--network none` container with the engine's default seccomp profile, then host `--close-bracket`. `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The container image is the v1.0.63 release's verify-runner image (digest below; the release's verify-runner-image.txt sha256 matches its checksums.txt entry). It runs linux/amd64 with go1.27.2, git 2.56.0 and statusgen v1.0.63. Settings: GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, with the home and the Go module cache mounted read-only.

Disclosed uncredited attempt: the first container step mounted the home at its host path. On this engine that target path came up empty, so the step refused before any row ran ("container admission refused; no Verify rows executed: the mounted root ... digests to sha256:e3b0c442..., not the sha256:8544e8d8... the host recorded at the open step"). The second step, with the same receipt, mounted the home at /work. Its witness is below. No row executed in the refused attempt.

Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no". The fail-first selector therefore picks no row, and this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#4694 run=af570a84b1b4df2ebfc5b6f14eb6e2be702a5b17658602cf075a968ae4868043 source=79e67f655798746322990d3f8da19cbef8bd1218 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:8544e8d8ef619f700275b833dfd55b130c9a06ce83b308677ec5a252a3274217
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4694 run=af570a84b1b4df2ebfc5b6f14eb6e2be702a5b17658602cf075a968ae4868043 source=79e67f655798746322990d3f8da19cbef8bd1218 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=af570a84b1b4df2ebfc5b6f14eb6e2be702a5b17658602cf075a968ae4868043 source=79e67f655798746322990d3f8da19cbef8bd1218 tree=sha256:8544e8d8ef619f700275b833dfd55b130c9a06ce83b308677ec5a252a3274217 witness=sha256:32bff6b1c4b9e808cd25b0d2dd66dec38d5604bc3dfe36f6badd6625754f01a8 opened=2026-10-27T22:51:15Z closed=2026-10-27T22:54:57Z before=receipt after=check-verifier

Row 10 is a real deliverable defect, as in the 2026-10-18, 2026-10-19, 2026-10-21 and 2026-10-25 passes. Supplemental observation, no acceptance credit: in the same container image, `GOWORK=off go test -count=1 -v -run '^TestCLIHelpDoesNotDiscoverManifests$' ./cmd/deskboard/` prints "testing: warning: no tests to run" and "ok .../tools/desk/cmd/deskboard [no tests to run]" (go exit 0), so row 10's grep finds no PASS line. Under tools/desk, the only `func TestCLIHelpDoesNotDiscoverManifests` is at ./cmd/deskdispatch/cli_test.go:47. Since the 2026-10-25 source (61eb62a4a61b), the changes under tools/desk/cmd/deskboard are hotfix-staleness classification and its tests (main.go, nextup.go, dispatch.go, mutations.json and four test files), and none of them adds this test.

Risk enumeration. The diff scope is the delivering change cc86c03^..cc86c03 (14 files), the brief's Deliverables, and the 61eb62a4a61b..79e67f655798 changes under tools/desk/cmd/deskboard. The flag-binding literals in tools/desk/cmd/deskboard/main.go are: min-age-hours Default "48" @ main.go:111; merge-now-threshold Default "20m" @ main.go:112; unreviewed-threshold Default "30m" @ main.go:113; tier Default "" @ main.go:117; UsageExit = deskkit.ExitRefused @ main.go:233 (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51). The interim hotfix change adds staleStateHotfix = "hotfix", a state label that sets no threshold or authority, and it is outside this brief's scope. Ranking: the refused exit code is the only entry callers branch on. The three durations are reversible operational knobs. The tier default decides whether a tier filter applies.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:233, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at the pre-delivery parent e3bcdda4f198) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working.
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as before the migration; only a flag-supplied value enters the shared tier vocabulary (execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183).
RISK-VALUE: DERIVED — min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ tools/desk/cmd/deskboard/main.go:111-113 — each equals its pre-migration value at e3bcdda4f198 (stalledMinAgeDefault = 48 at stalled.go:50; 20 * time.Minute at main.go:201; 30 * time.Minute at main.go:212); these are reversible operational knobs.

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests is still absent from ./cmd/deskboard at 79e67f655798 (exit=1 in the network-off container, no PASS line); rows 1-9 pass on the host (9 pass, 1 fail of 10 Verify rows).
### Re-verification — 2026-10-29

Runner: dispatched independent verifier, claude-opus-5-5, strong tier. Source 1304d40f5c32cae5136e87f6b1f0cbe5a008c72a (merged main). Rows 1-9 ran on the darwin arm64 host with statusgen v1.0.65 (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, exit 0). Row 10 is `check:ci`. The host cannot provide the `unshare --net` sandbox, so row 10 ran inside the closed admission bracket: host `--open-bracket`, then `statusgen verifyrun --sandbox=container-netns --rows 10` in a `--network none` container with the engine's default seccomp profile, then host `--close-bracket`. `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The container image is the v1.0.65 release's verify-runner image (digest below), linux/amd64 with go1.27.3, git 2.56.0 and statusgen v1.0.65. Settings: GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, with the home, its git directory and the Go module cache mounted read-only.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=1304d40f5c32, every row from-base; all ten are witnessed below. Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no", so this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#4912 run=4cc7ac4be5104a32d8ce5f91f125306d86e174656cd462f4a0eebf0361c0e9bb source=1304d40f5c32cae5136e87f6b1f0cbe5a008c72a brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:ea9e09df341a0d8bd1ed087777cbb72caf2bc818f7b187385030c70ea3bec5c6
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4912 run=4cc7ac4be5104a32d8ce5f91f125306d86e174656cd462f4a0eebf0361c0e9bb source=1304d40f5c32cae5136e87f6b1f0cbe5a008c72a brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4cc7ac4be5104a32d8ce5f91f125306d86e174656cd462f4a0eebf0361c0e9bb source=1304d40f5c32cae5136e87f6b1f0cbe5a008c72a tree=sha256:ea9e09df341a0d8bd1ed087777cbb72caf2bc818f7b187385030c70ea3bec5c6 witness=sha256:2561c9c5c8c9fe766f88a9533b07770696e7f4f98c1335f81694fc0413399524 opened=2026-10-29T23:26:09Z closed=2026-10-29T23:27:53Z before=receipt after=check-verifier

Supplemental key output, no acceptance credit: an exact-command replay at the same source after the witnessed runs, kept for the key lines the witness hashes do not show. Row 1 "--- PASS: TestCLIHelpOffline (1.30s)"; row 2 "--- PASS: TestCLIConfigFlow (0.02s)"; row 3 "--- PASS: TestCLILegacyForms (0.06s)"; row 4 "Harness healthy: baseline GREEN, positive control CAUGHT." then "Totals: 7 caught, 0 NOT CAUGHT, 0 could-not-mutate.", and the spec lists 7 mutations; row 5 "ok .../tools/desk/cmd/deskboard 13.561s"; row 6 empty output (Windows-target vet only; native Windows behaviour stays with the CI lane); row 7 "--- PASS: TestCLIOwnerMigrated (3.11s)"; row 8 "seed passes=26"; row 9 "summary: 0 corroborated, 0 disproved", which meets its zero-disproved criterion and corroborates none of the eight reviewer-judged entries.

Row 10 is a real deliverable defect, as in the 2026-10-18, 2026-10-19, 2026-10-21, 2026-10-25 and 2026-10-27 passes. Supplemental observation, no acceptance credit: in the same container image, `GOWORK=off go test -count=1 -v -run '^TestCLIHelpDoesNotDiscoverManifests$' ./cmd/deskboard/` prints "testing: warning: no tests to run" and "ok .../tools/desk/cmd/deskboard 0.205s [no tests to run]" (go exit 0), so row 10's grep finds no PASS line. Under tools/desk, the only `func TestCLIHelpDoesNotDiscoverManifests` is at ./cmd/deskdispatch/cli_test.go:48. Since the 2026-10-27 source (79e67f655798), the changes under tools/desk/cmd/deskboard are a gitcore import move (board.go, main.go), a pin-lookup comment in main.go, the pin-lookup lines of mutations.json and two test files (historypagination_test.go, staleplatform_test.go); none adds this test. The open failure issue is #4706.

Risk enumeration. The diff scope is the delivering change cc86c03^..cc86c03 (14 files), the brief's Deliverables, and the 79e67f655798..1304d40f5c32 changes under tools/desk/cmd/deskboard. The flag-binding literals in tools/desk/cmd/deskboard/main.go are: min-age-hours Default "48" @ main.go:111; merge-now-threshold Default "20m" @ main.go:112; unreviewed-threshold Default "30m" @ main.go:113; tier Default "" @ main.go:117; output flags table/json/delta/quiet/throughput Default false @ main.go:105-108,118; out Default "" @ main.go:110; UsageExit = deskkit.ExitRefused @ main.go:233 (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51). Carried through unchanged: stalledMinAgeDefault = 48 @ stalled.go:50, defaultRateFloor = 500 @ readcost.go:63, execTierValues = []string{"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183. The changes since 79e67f655798 add no threshold, bound or authority literal in this brief's scope. Ranking: none is irreversible, and the brief's risk frontmatter is all "no". The refused exit code ranks first because callers branch on it; the tier default decides whether a tier filter applies; the three durations are reversible operational knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:233, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at the pre-delivery parent e3bcdda4f198) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working.
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help text at e3bcdda4f198 states ("no --tier: no tier filter"); only a flag-supplied value enters the shared tier vocabulary (execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183).
RISK-VALUE: DERIVED — min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ tools/desk/cmd/deskboard/main.go:111-113 — each equals its pre-migration value at e3bcdda4f198 (stalledMinAgeDefault = 48 at stalled.go:50; 20 * time.Minute at main.go:201; 30 * time.Minute at main.go:212); these are reversible operational knobs.

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests is still absent from ./cmd/deskboard at 1304d40f5c32 (exit=1 in the network-off container, no PASS line); rows 1-9 pass on the host (9 pass, 1 fail of 10 Verify rows). (blocker: #4706)

### Re-verification — 2026-11-08

Runner: dispatched independent verifier, claude-opus-5-5, strong tier. Source 2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f (merged main), desk tools v1.0.78. Rows 1-9 ran on the darwin arm64 host with statusgen v1.0.78 (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, exit 0). Row 10 is `check:ci`. The host cannot provide the `unshare --net` sandbox, so row 10 ran inside the closed admission bracket: host `--open-bracket`, then `statusgen verifyrun --sandbox=container-netns --rows 10` in a `--network none` container with the engine's default seccomp profile, then host `--close-bracket`. `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The container image is the linux/arm64 manifest of the pinned v1.0.75 verify-runner image index (per-platform digest below), with go1.27.3, git 2.56.0 and statusgen v1.0.75. Settings: GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, with the home, its git directory and the Go module cache mounted read-only.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=2e1ddcbd72c2, every row from-base; all ten are witnessed below. Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no", so this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#5797 run=41568e06f943bcc9163d33b3b160501eb668a4f13345c88734e7cd466e86e971 source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:26ebea45ef7184e79bd95c4760a9c3ed5675b74a3624feefc5b25cc0735cc42e
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5797 run=41568e06f943bcc9163d33b3b160501eb668a4f13345c88734e7cd466e86e971 source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=41568e06f943bcc9163d33b3b160501eb668a4f13345c88734e7cd466e86e971 source=2e1ddcbd72c2dbe2674821bd7eac6c16c6189e0f tree=sha256:26ebea45ef7184e79bd95c4760a9c3ed5675b74a3624feefc5b25cc0735cc42e witness=sha256:f04f982399ca7560356cab47a400772bcd90668defa63bfda53693493227bd49 opened=2026-11-08T06:18:14Z closed=2026-11-08T06:18:56Z before=receipt after=check-verifier

Row 10 is a real deliverable defect, as in every pass since 2026-10-18. The witnessed run exits 1 with no PASS line. Under tools/desk at 2e1ddcbd72c2 the only `func TestCLIHelpDoesNotDiscoverManifests` is at ./cmd/deskdispatch/cli_test.go:48; ./cmd/deskboard declares no such test, so `go test -run` over ./cmd/deskboard selects nothing and the row's grep finds no PASS line. Since the 2026-10-29 source (1304d40f5c32), the changes under tools/desk/cmd/deskboard are a reader-capability preflight before any statusgen resolution (roots.go), an offline `--version --json` path (main.go), review-snapshot reuse in the stalled sweep (stalled.go), shared verifyqueue predicates (board.go, throughput.go, roots.go), three mutation specs and new test files; none adds this test. The failure issue recorded by the earlier passes is #4706.

Risk enumeration. The diff scope is the delivering change cc86c03^..cc86c03 (14 files), the brief's Deliverables, and the 1304d40f5c32..2e1ddcbd72c2 changes under tools/desk/cmd/deskboard. The flag-binding literals in tools/desk/cmd/deskboard/main.go are unchanged: min-age-hours Default "48" @ main.go:111; merge-now-threshold Default "20m" @ main.go:112; unreviewed-threshold Default "30m" @ main.go:113; tier Default "" @ main.go:117; output flags table/json/delta/quiet/throughput Default false @ main.go:105-108,118; out Default "" @ main.go:110; UsageExit = deskkit.ExitRefused @ main.go:241 (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51). Carried through unchanged: stalledMinAgeDefault = 48 @ stalled.go:50, defaultRateFloor = 500 @ readcost.go:63, execTierValues = []string{"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183. New since 1304d40f5c32: the `--version --json` encode-error exit deskkit.ExitUnverifiable @ main.go:131 (ExitUnverifiable = 6 @ exitcodes.go:55), and queueContractVersion = verifyqueue.Version @ roots.go:146 (Version = 1 @ statusgen/verifyqueue/queue.go:6, the same 1 the local constant held before). Ranking: none is irreversible, and the brief's risk frontmatter is all "no". The refused exit code ranks first because callers branch on it; the tier default decides whether a tier filter applies; the new exit and queue version are next; the three durations are reversible operational knobs.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:241, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at the pre-delivery parent e3bcdda4f198) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working.
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help text at e3bcdda4f198 states ("no --tier: no tier filter"); only a flag-supplied value enters the shared tier vocabulary (execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183).
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, constant at tools/desk/internal/deskkit/exitcodes.go:55 — a write failure on stdout is a result the tool could not deliver, which is the shared unverifiable class, not a refusal; the bare version and help paths keep exit 0.
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — the value equals the local literal 1 it replaced at 1304d40f5c32, so the board accepts the same queue contract version as before, now from the producer's own constant.
RISK-VALUE: DERIVED — min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ tools/desk/cmd/deskboard/main.go:111-113 — each equals its pre-migration value at e3bcdda4f198 (stalledMinAgeDefault = 48 at stalled.go:50; 20 * time.Minute at main.go:201; 30 * time.Minute at main.go:212); these are reversible operational knobs.

**VERIFY: FAIL** — row 10: TestCLIHelpDoesNotDiscoverManifests is still absent from ./cmd/deskboard at 2e1ddcbd72c2 (exit=1 in the network-off container, no PASS line); rows 1-9 pass on the host (9 pass, 1 fail of 10 Verify rows). (blocker: #4706)

### Re-verification — 2026-11-10

Runner: dispatched independent verifier, claude-opus-5-5, strong tier, not the implementer. Source a3741ab4571829f9ff70f32ce800fabe0351f5b5 (merged main), desk tools v1.0.81. This source carries the row 10 test (commit 1ab6288650e8, merged by PR #5861 as 31e41d687159) and the Verify-row amendment merged by PR #5864 (3b0f97a4f47b), under which row 4 now compares muhar's last line to the spec's mutation count itself. Delivery of the migration: PR #3248, merge cc86c03eb5d4.

Rows 1-9 ran on the darwin arm64 host with the installed statusgen v1.0.81 (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, exit 0, 03:20:44Z-03:29:10Z), with a throwaway HOME, the real Go build and module caches, KUBECONFIG=/dev/null and TMPDIR outside the home. Because HOME held no roster, the host rows' Runner cell derives from git-config; that is what verifyrun derived, recorded unedited. Row 10 is `check:ci`. The host cannot provide the `unshare --net` sandbox, so row 10 ran inside the closed admission bracket: host `--open-bracket` with `--module-cache` (a new empty directory outside the home), then `statusgen verifyrun --sandbox=container-netns --rows 10` in a `--network none --read-only` container with an exec tmpfs at /tmp, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly, then host `--close-bracket`. The image is the house-pinned verify-runner v1.0.81 (linux/arm64, statusgen v1.0.81, go1.27.3, git 2.56.0), digest below. `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=a3741ab45718, every row from-base; all ten are witnessed below. Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no", so this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#5932 run=a96d5a843eff3bb614381baeda2d008b54617bc413b54454492080bb6fb43565 source=a3741ab4571829f9ff70f32ce800fabe0351f5b5 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:7b4617c95850afe62d46f354aefc3221477ac2d79ba253529218f2d020936657
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5932 run=a96d5a843eff3bb614381baeda2d008b54617bc413b54454492080bb6fb43565 source=a3741ab4571829f9ff70f32ce800fabe0351f5b5 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a96d5a843eff3bb614381baeda2d008b54617bc413b54454492080bb6fb43565 source=a3741ab4571829f9ff70f32ce800fabe0351f5b5 tree=sha256:7b4617c95850afe62d46f354aefc3221477ac2d79ba253529218f2d020936657 witness=sha256:1cf6c7accfeb137c1ec9e1879f647c9659b6b95ddb3f9ddd59782aa9d77fed41 opened=2026-11-10T03:29:58Z closed=2026-11-10T03:30:54Z before=receipt after=check-verifier

Row 10 now passes: the test sits in tools/desk/cmd/deskboard/clihelp_discovery_test.go. It builds the command, proves with a positive control that an execution form from the same 600-manifest tree reaches activation discovery and is refused, then runs every root and nested help form and both version forms under each malformed configuration, with and without telemetry consent, recording child-process starts, stderr and every file under HOME. Row 4 covers its mutation half: the spec now carries "entrypoint discovers manifests before help is parsed" and "version verb runs activation discovery", and the row's own assertion held (exit 0 means the last line equalled `Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate.`, with 9 the spec's mutation count). After row 4's in-place mutations, git status in the home showed only this brief modified.

Risk enumeration. The diff scope is the delivering change cc86c03eb5d4, the brief's Deliverables, and 2e1ddcbd72c2..a3741ab45718 under tools/desk/cmd/deskboard, tools/desk/internal/clicontract and the registry. The last span adds only clihelp_discovery_test.go and changes the mutation spec. Literals it introduces or changes: manifest fixture count `i < 600` @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199; per-run timeout 30*time.Second @ clihelp_discovery_test.go:39 and :127; fixture file modes 0o700 @ clihelp_discovery_test.go:91, 0o600 @ :95, 0o755 @ :115,121,190 and 0o644 @ :193; mutation spec test timeout "-timeout 180s" (was 90s) @ tools/desk/internal/clicontract/testdata/mutations/desktools-v2-20.json:2. Carried unchanged from the delivery: UsageExit = deskkit.ExitRefused @ tools/desk/cmd/deskboard/main.go:241 (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51); `--version --json` encode failure deskkit.ExitUnverifiable @ main.go:131 (ExitUnverifiable = 6 @ exitcodes.go:55); tier Default "" @ main.go:117; min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ main.go:111-113; out Default "" @ main.go:110; queueContractVersion = verifyqueue.Version @ tools/desk/cmd/deskboard/roots.go:146 (Version = 1 @ statusgen/verifyqueue/queue.go:6); stalledMinAgeDefault = 48 @ stalled.go:50; defaultRateFloor = 500 @ readcost.go:63; execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183. Ranking: the exit codes rank first, because callers branch on them and a wrong code silently changes a desk loop's decision. The tier default comes next, because it decides whether dispatch filters by tier. The fixture count follows, since it decides whether row 10 can discriminate. Timeouts, thresholds, file modes and the rate floor are reversible operational knobs and need no derivation.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:241, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at the pre-delivery parent e3bcdda4f198) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working; row 2's TestCLIConfigFlow asserts exit 5 with no side effects for each refused rate-floor value (no muhar mutation in the row 4 spec targets this literal).
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help text at e3bcdda4f198 states ("no --tier: no tier filter"); only a flag-supplied value enters the shared vocabulary execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183.
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, constant at tools/desk/internal/deskkit/exitcodes.go:55 — a stdout write failure is a result the tool could not deliver, which is the shared unverifiable class, not a refusal; bare help and version keep exit 0, which row 10 and row 1 assert.
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — row 10 detects discovery through the inactive desk-verbs owner's refusal on stderr, and the positive control proves the same tree triggers it, so any count of at least one discriminates. 600 manifests spread over 15 directories (i/40), plus the inactive desk-verbs owner and two malformed ones (broken/a, broken/b), make the "large manifest fixture" the Expect names, so a discovery pass that stopped early or skipped bad files would still be observed.

**VERIFY: PASS** — 10 of 10 Verify rows pass at a3741ab45718 (rows 1-9 on the host, row 10 sandbox=container-netns in a closed admission bracket, bracket-digest verdict=match); the row 10 defect tracked in #4706 is resolved at this source.

### Re-verification — 2026-11-13

Runner: dispatched independent verifier, claude-opus-5-5, strong tier, not the implementer. Source 5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 (merged main), desk tools v1.0.83. Delivery of the migration: PR #3248, merge cc86c03eb5d4; the row 10 test arrived through PR #5861 and the row amendment through PR #5864. Since the 2026-11-10 source (a3741ab45718), the only change under tools/desk/cmd/deskboard is PR #6312 (merge 0778a9569), which separates policy holds from merge conflicts: a new Mergeable field on the PR row (board.go), and a needs-attention predicate and label in delta_extractors.go that now also read Mergeable == "CONFLICTING" and MergeState == "BLOCKED", with matching test updates. No flag binding, help path or exit code changed.

Rows 1-9 ran on the darwin arm64 host with the installed statusgen v1.0.83 (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`). Row 10 is `check:ci`, and the host cannot provide the `unshare --net` sandbox, so row 10 ran inside a closed admission bracket. On the host: `--open-bracket` with `--module-cache` (a new empty directory outside the home). In a `--network none --read-only` container: `statusgen verifyrun --sandbox=container-netns --rows 10`, with an exec tmpfs at /tmp, the module cache mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. Back on the host: `--close-bracket`. The image is the house-pinned verify-runner v1.0.83, with the digest below. `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1.

Attempts. The first host run (01:37:52Z-01:42:48Z, first table below) failed row 8. In check-floor, deskdispatch's go-binary decision-child environment subtest reported that the fake decision child never ran. The deskdispatch decision gate resolves the deskdecision binary on PATH before the test's fake. The fake's directory is prepended to the inherited PATH, so a deskdecision installed on the verifier host wins and the fake is never called. This is a host-environment fault, already filed as medici-finance/assay#6279, not a deliverable defect. With a minimal PATH holding only the system directories plus statusgen and deskdispatch, check-floor passed (26 seeds). A second attempt at 01:44:52Z was refused at admission before any row ran, because deskdispatch was not on that PATH, and was superseded. The third attempt is the credited run. It ran all nine host rows from 01:45:32Z to 01:50:46Z under that minimal PATH (second table), and row 10 inside the bracket from 01:51:17Z to 01:52:18Z (third table). Each row's last witness is the one that counts. After row 4's in-place mutations, git status in the home showed only this brief modified.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=5d0fa120d3da, every row from-base, and all ten are witnessed below. Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no", so this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#6344 run=2b8183bc36833c6f72784e7278d73e518f9ad75500cccb3527d3e5468a932f2c source=5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verification-Attestation: medici-finance/assay#6344 run=2b8183bc36833c6f72784e7278d73e518f9ad75500cccb3527d3e5468a932f2c source=5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:1a1e016fed8ad945fe7987fbc3bd5643ce2794f0d3dbb18e173dd713ab3ad1f1
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6344 run=2b8183bc36833c6f72784e7278d73e518f9ad75500cccb3527d3e5468a932f2c source=5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2b8183bc36833c6f72784e7278d73e518f9ad75500cccb3527d3e5468a932f2c source=5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 tree=sha256:1a1e016fed8ad945fe7987fbc3bd5643ce2794f0d3dbb18e173dd713ab3ad1f1 witness=sha256:403027bc9aee8f66adcf23c26b43edfbffa82c6af440df5e732ea562b958aded opened=2026-11-13T01:51:17Z closed=2026-11-13T01:52:18Z before=receipt after=check-verifier

Risk enumeration. The diff scope is the delivering change cc86c03eb5d4, the brief's Deliverables, and a3741ab45718..5d0fa120d3da under tools/desk/cmd/deskboard and tools/desk/internal/clicontract. That last span is PR #6312 only. Its literals are classification strings: the Mergeable values "CONFLICTING" and the MergeState "BLOCKED" in the needs-attention predicate @ tools/desk/cmd/deskboard/delta_extractors.go:75; the ActionableLabel text @ delta_extractors.go:64; and the mergeable JSON field tag (omitempty) @ board.go:168 and :1345. They are reversible display and triage choices and do not touch this brief's CLI surface. Carried unchanged from the delivery: UsageExit = deskkit.ExitRefused @ tools/desk/cmd/deskboard/main.go:241 (ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51); `--version --json` encode failure deskkit.ExitUnverifiable @ main.go:131 (ExitUnverifiable = 6 @ exitcodes.go:55); tier Default "" @ main.go:117; min-age-hours Default "48", merge-now-threshold Default "20m", unreviewed-threshold Default "30m" @ main.go:111-113; out Default "" @ main.go:110; queueContractVersion = verifyqueue.Version @ tools/desk/cmd/deskboard/roots.go:146 (Version = 1 @ statusgen/verifyqueue/queue.go:6); stalledMinAgeDefault = 48 @ stalled.go:50; defaultRateFloor = 500 @ readcost.go:63; execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183; manifest fixture count `i < 600` @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199. Ranking: the exit codes rank first, because callers branch on them. The tier default comes next, because it decides whether dispatch filters by tier. The queue contract version and the fixture count follow. Thresholds, the rate floor and the PR #6312 classification strings are reversible operational knobs and need no derivation.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:241, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at the pre-delivery parent e3bcdda4f198) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working; row 2's TestCLIConfigFlow asserts exit 5 for each refused rate-floor value.
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help text at e3bcdda4f198 states ("no --tier: no tier filter"); only a flag-supplied value enters the shared vocabulary execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183.
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, constant at tools/desk/internal/deskkit/exitcodes.go:55 — a stdout write failure is a result the tool could not deliver, which is the shared unverifiable class, not a refusal; bare help and version keep exit 0, which rows 1 and 10 assert.
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — unchanged since the 2026-11-10 source, so the board accepts the same queue contract version the producer emits.
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — unchanged since the 2026-11-10 source; row 10's positive control proves the same tree triggers discovery on an execution form, so any count of at least one discriminates, and 600 spread over 15 directories plus two malformed manifests make the "large manifest fixture" the Expect names.

**VERIFY: PASS** — 10 of 10 Verify rows pass at 5d0fa120d3da (rows 1-9 on the host in the credited third attempt, row 10 sandbox=container-netns in a closed admission bracket, bracket-digest verdict=match); the first attempt's row 8 failure was a host PATH fault (medici-finance/assay#6279), cleared by the minimal-PATH rerun.

### Re-verification — 2026-11-19

Runner: dispatched independent verifier, claude-opus-5-5, strong tier, not the implementer. Source 44a02f3dc7ab850eec2143981f060769ca9b492c (merged main), desk tools v1.0.88. Delivery: PR #3248 (commit cc86c03eb5d4), row 10's test through PR #5861 (merge 31e41d687159), row amendment through PR #5864 (merge 3b0f97a4f47b). Since the 2026-11-13 source (5d0fa120d3da), tools/desk/cmd/deskboard changed only through PRs #6257, #6283 and #5842 (stalled-activity and zero-CI read batching, a throughput LANDING column), and tools/desk/cmd/muhar through PRs #6785 and #6796 (leading-cd builds). Nothing changed in main.go, the cli package, the CLI contract tests or the owned mutation spec.

Rows 1-9 ran on the darwin arm64 host (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, 06:05:24Z-06:14:38Z) under a minimal PATH holding the system directories, Homebrew (go, jq) and the statusgen and deskdispatch shims only, because medici-finance/assay#6279 is still open and an installed deskdecision on PATH defeats check-floor's fake decision child. Row 10 is `check:ci`, and the host cannot provide the `unshare --net` sandbox, so it ran in a closed admission bracket. On the host: `--open-bracket` with `--module-cache` (a new empty directory outside the home). In a `--network none --read-only --cap-drop ALL` container: `statusgen verifyrun --sandbox=container-netns --rows 10`, with the home and the git common dir mounted read-only, an exec tmpfs at /tmp, the module cache read-only, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. Back on the host: `--close-bracket`. The image is the house-pinned verify-runner v1.0.88 (digest below). `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. One attempt of each; no row was re-run. After row 4's in-place mutations, git status in the home showed only this brief modified.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=44a02f3dc7ab, every row from-base, and all ten are witnessed below. Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no", so this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#7170 run=cc79d54e34cb6abf99cdd8d3eff49e651880f58babdcd589e924b38cacf10c83 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:ff1fcdd96093ad6cbc3ffd6091c8585a738911dd50aa4c0cf89cce1bd425a458
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7170 run=cc79d54e34cb6abf99cdd8d3eff49e651880f58babdcd589e924b38cacf10c83 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=cc79d54e34cb6abf99cdd8d3eff49e651880f58babdcd589e924b38cacf10c83 source=44a02f3dc7ab850eec2143981f060769ca9b492c tree=sha256:ff1fcdd96093ad6cbc3ffd6091c8585a738911dd50aa4c0cf89cce1bd425a458 witness=sha256:fecba8b8567152cde58d9066a48f7ef15866f919caa1b09e67ee0ebcc4e417d3 opened=2026-11-19T06:15:05Z closed=2026-11-19T06:16:32Z before=receipt after=check-verifier

Risk enumeration. The diff scope is the delivering change cc86c03eb5d4, the brief's Deliverables, and 5d0fa120d3da..44a02f3dc7ab under tools/desk/cmd/deskboard, tools/desk/internal/clicontract and tools/desk/cmd/muhar. The new literals in that span are operational read knobs, not CLI values: ChangeCommentTimeBatchSize = 5 @ tools/desk/internal/deskkit/changecommenttimes.go:11 and the ReadLoopCapacity inFlight = -1, proposed = 0 arguments @ tools/desk/cmd/deskboard/throughput.go:171. Both are reversible by an edit and a redeploy, so they rank last and need no derivation. The CLI values below rank first, because callers branch on them.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:241, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at cc86c03eb5d4) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working; row 2's TestCLIConfigFlow asserts exit 5
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help stated ("no --tier: no tier filter"); only a flag-supplied value enters the shared vocabulary execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, constant at tools/desk/internal/deskkit/exitcodes.go:55 — a stdout write failure is a result the tool could not deliver, which is the shared unverifiable class, not a refusal; bare help and version keep exit 0, which rows 1 and 10 assert
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — unchanged since 5d0fa120d3da, so the board accepts the same queue contract version the producer emits
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — unchanged since 5d0fa120d3da; row 10's positive control proves the same tree triggers discovery on an execution form, so any count of at least one discriminates, and 600 makes the "large manifest fixture" the Expect names

Row 9 disclosure: the witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range: it printed 0 corroborated, 0 disproved, 8 unchecked, and unchecked entries are not passes. Its Command pins no `--delivery` or first-parent `--base`, so the closing lint promotes Verify row 9 [consumer-delivery-range] to a PROBLEM and refuses the verified closure (check-definition, medici-finance/assay#1927). Row 9 stays deferred until its Command is amended to the delivery-pinned form, a reviewed Verify-row change for the human driver. Status stays implemented.

**VERIFY: BLOCKED** — 9 of 10 Verify rows pass at 44a02f3dc7ab (rows 1-8 on the host, row 10 sandbox=container-netns in a closed admission bracket, bracket-digest verdict=match, credited). `statusgen --root . --consumers` (row 9) → could-not-run: unpinned consumers check judges no delivery range on merged main (medici-finance/assay#1927).

### Re-verification — 2026-11-25

Runner: dispatched independent verifier, claude-opus-5-5, strong tier, not the implementer. Source 77ff0f2222a28df926c38ad30fea4a368173712e (merged main), desk tools v1.0.94. Delivery: PR #3248 (commit cc86c03eb5d4), row 10's test through PR #5861 (merge 31e41d687159), row amendment through PR #5864 (merge 3b0f97a4f47b). Since the 2026-11-19 source (44a02f3dc7ab), the CLI surface in tools/desk/cmd/deskboard/main.go changed through three merges: PR #7283 (merge faa3490b39) adds a `milestones <stream-view.json>...` verb with a minimum-one-argument check; PR #7385 (merge 3eafc9acf0) adds a `change <repo> <pr> [expected-head]` verb that shares the reviews/diff/files 2-3 argument check; PR #7384 (merge ad9101cfe1) adds a review-queue-only `--feedback-out` flag that is refused unless a separate `--out` file is named. The go-lint repair (merge 9e09fbe74b) makes a table write failure return the shared unverifiable exit. cli_test.go's verb list and TestCLILegacyForms now cover change and milestones. The other merges in the span change only board content (declaration holds, issue-PR dispatch holds, stamp reads) or muhar tests. Nothing changed in tools/desk/internal/cli, tools/desk/internal/clicontract, the owned mutation spec or this brief's cli-migration.json rows.

Rows 1-9 ran on the darwin arm64 host (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, 04:30:25Z-04:36:29Z) under the declared verifier Git environment and a minimal PATH. That PATH held a scratch directory with links to Homebrew go, gofmt, jq and git 2.56.1 and the statusgen and deskdispatch shims, plus the system directories. No deskdecision was on PATH, because medici-finance/assay#6279 is still open. Row 10 is `check:ci`, and the host cannot provide the `unshare --net` sandbox, so it ran in a closed admission bracket. On the host: `--open-bracket` with `--module-cache` (a new empty directory outside the home). In a `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` container: `statusgen verifyrun --sandbox=container-netns --rows 10`. The container ran as the host uid, with the home and the git common dir mounted read-only at their own paths, an exec tmpfs at /tmp for HOME and GOCACHE, the module cache mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. Back on the host: `--close-bracket`. The image is the house-pinned verify-runner v1.0.94, run by digest only (native arm64, go1.27.4, git 2.56.1, statusgen v1.0.94). `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. There was one attempt of each, and no row was re-run. After row 4's in-place mutations, git status in the home showed only this brief modified.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=77ff0f2222a2, every row from-base, and all ten are witnessed below. Fail-first: no Verify row carries a risk-bearing, live, mutating or end-to-end tag, and the brief-wide risk block is all "no", so this brief owes no fail-first witness.

Verification-Attestation: medici-finance/assay#7692 run=4ec2363b3631e5baa5cb0c5703e7b83d6043f3cf6760276b6acbf62cdd970be7 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:027d2dfd20d7631d390013af43baf54f0ec03b6e1cc1e78f6e611b8244dcd0ef
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7692 run=4ec2363b3631e5baa5cb0c5703e7b83d6043f3cf6760276b6acbf62cdd970be7 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4ec2363b3631e5baa5cb0c5703e7b83d6043f3cf6760276b6acbf62cdd970be7 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:027d2dfd20d7631d390013af43baf54f0ec03b6e1cc1e78f6e611b8244dcd0ef witness=sha256:d721657b50069a6bbc31bf3bd4122d0d87f076e898d7cd2a6276d44e2154a3b3 opened=2026-11-25T04:38:09Z closed=2026-11-25T04:39:03Z before=receipt after=check-verifier

Risk enumeration. The diff scope is the delivering change cc86c03eb5d4, the brief's Deliverables, and 44a02f3dc7ab..77ff0f2222a2 under tools/desk/cmd/deskboard, tools/desk/internal/clicontract, tools/desk/internal/cli and tools/desk/cmd/muhar. New literals in that span: maxStreamViewBytes = 4 << 20 @ tools/desk/cmd/deskboard/milestones.go:38, the milestones input read cap; the inert() display truncation widths 80 and 120 @ milestones.go:101-386; the `--feedback-out` Default "" @ tools/desk/cmd/deskboard/main.go:228; the milestones minimum argument count 1 @ main.go:232; the change verb's maximum argument count 3 @ main.go:245; and the table write failure exit deskkit.ExitUnverifiable @ main.go:418. The read cap and the display widths are reversible operational knobs and need no derivation. The argument counts are reversible parser bounds that TestCLILegacyForms exercises (row 3). The values below rank first, because callers branch on them.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:263, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at cc86c03eb5d4) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working; row 2's TestCLIConfigFlow asserts exit 5 for each refused rate-floor value
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help stated ("no --tier: no tier filter"); only a flag-supplied value enters the shared vocabulary execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, and the new table write failure returns the same constant @ main.go:418 (ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55) — a stdout write failure is a result the tool could not deliver, which is the shared unverifiable class, not a refusal; bare help and version keep exit 0, which rows 1 and 10 assert
RISK-VALUE: DERIVED — `--feedback-out` Default = "" @ tools/desk/cmd/deskboard/main.go:228 — unset leaves review-queue on its existing collection path (main.go:324 takes the feedback path only when the value is non-empty), so callers that do not pass the flag see unchanged output; a set value that equals `--out` or is given without `--out` is refused before collection, so it never overwrites the primary output
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — unchanged since 44a02f3dc7ab, so the board accepts the same queue contract version the producer emits
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — unchanged since 44a02f3dc7ab; row 10's positive control proves the same tree triggers discovery on an execution form, so any count of at least one discriminates, and 600 makes the "large manifest fixture" the Expect names

Row 9 disclosure: the witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range. A separate host read of the same command (supplemental, no acceptance credit) printed 0 corroborated, 0 disproved, 8 unchecked, and unchecked entries are not passes. Its Command pins no `--delivery` or first-parent `--base`. `statusgen --root . --lint` at this source reports "Verify row 9 [consumer-delivery-range] consumer command has no explicit --base" for this brief, and the verified closure promotes that to a PROBLEM (check-definition, medici-finance/assay#1927). Row 9 stays deferred until its Command is amended to the delivery-pinned form, which is a reviewed Verify-row change for the human driver. Status stays implemented.

**VERIFY: BLOCKED** — 9 of 10 Verify rows pass at 77ff0f2222a2 (rows 1-8 on the host, row 10 sandbox=container-netns in a closed admission bracket, bracket-digest verdict=match). `statusgen --root . --consumers` (row 9) → could-not-run: the unpinned consumers check judges no delivery range on merged main (medici-finance/assay#1927).

### Re-verification — 2026-12-05

Runner: dispatched independent verifier, claude-opus-5-5, strong tier, not the implementer. Source 9354d68a5d0cb8e26811f9d399d1569fce5c2370 (merged main), desk tools v1.0.98. Delivery: PR #3248 (merge cc86c03eb5d4), row 10's test through PR #5861, row amendment through PR #5864. Since the 2026-11-25 source (77ff0f2222a2), tools/desk/cmd/deskboard changed only through PR #8382 (merge f76229fe6e), which offers the authoring-stamp fix line only when the stamp-only verb would take it and otherwise lists that verb's refusal, and PR #8352 (merge d99aaaf5cb), which renames the review loop label from pr-review-desk to review-desk in the throughput stage row and one comment. tools/desk/cmd/muhar changed through PRs #7825, #7860, #8013 and #8100 (direct build mode, selection and schema-position repairs). Nothing changed in main.go, tools/desk/internal/cli, tools/desk/internal/clicontract, the owned mutation spec or this brief's cli-migration.json rows.

Rows 1-9 ran on the darwin arm64 host in one attempt (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9 --fail-first --delivering-commit cc86c03eb5d44f91b7a4cf9aa1fb777c63ef62f0`, 02:54:36Z-03:03:51Z) under the declared verifier Git environment and a minimal PATH: a scratch directory with links to Homebrew go, gofmt, jq and git 2.56.1 and the statusgen and deskdispatch shims, plus the system directories. No deskdecision was on PATH, because medici-finance/assay#6279 is still open. The delivering commit was resolved from the forge as PR #3248's merge commit. No Verify row carries a risk-bearing, live, mutating or end-to-end tag and the brief-wide risk block is all "no", so the fail-first pass ran no row at base: each Base cell reads not-selected, which is no base result, red or green. Row 4 exits 0 only when muhar's last line equals the Totals line with every spec mutation caught, none NOT CAUGHT and none could-not-mutate (muhar itself exits 0 on a survivor, medici-finance/assay#4383), so its exit 0 is that comparison. Row 10 is `check:ci`, and the host cannot provide the `unshare --net` sandbox, so it ran in a closed admission bracket. On the host: `--open-bracket` with `--module-cache` (a new empty directory outside the home). In a `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` container: `statusgen verifyrun --sandbox=container-netns --rows 10`, run as the host uid, with the home and the git common dir mounted read-only at their own paths, an exec tmpfs for HOME and GOCACHE, the module cache mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. Back on the host: `--close-bracket`. The image is the house-pinned verify-runner v1.0.98, run by digest only (statusgen v1.0.98). `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. There was one attempt of each, and no row was re-run. After row 4's in-place mutations, git status in the home showed only this brief modified.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=9354d68a5d0c, every row from-base, and all ten are witnessed below.

Verification-Attestation: medici-finance/assay#8461 run=7e9f08a073cc46f8205d02bbc071c4d557189392b8c87c5bca9c650b3ddf6d03 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:54ad8a1afefa4b6cd916bf5d426d705f328997e89e0685c1267f10cc72cb613e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8461 run=7e9f08a073cc46f8205d02bbc071c4d557189392b8c87c5bca9c650b3ddf6d03 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7e9f08a073cc46f8205d02bbc071c4d557189392b8c87c5bca9c650b3ddf6d03 source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:54ad8a1afefa4b6cd916bf5d426d705f328997e89e0685c1267f10cc72cb613e witness=sha256:8eb039bbccd0d9b647d4c8026751a3c6cdf57c3245a6c0d38213f7da358cae33 opened=2026-12-05T03:04:21Z closed=2026-12-05T03:05:22Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Risk enumeration. The diff scope is the delivering change cc86c03eb5d4, the brief's Deliverables, and 77ff0f2222a2..9354d68a5d0c under tools/desk/cmd/deskboard, tools/desk/internal/clicontract, tools/desk/internal/cli and tools/desk/cmd/muhar. The deskboard span adds no numeric literal: PR #8382 adds the "refused: " and "could-not-check: " listing prefixes and branches on deskkit.ExitRefused @ tools/desk/cmd/deskboard/authoringstamp.go:48, and PR #8352 changes the throughput review stage's Loop string to "review-desk" @ tools/desk/cmd/deskboard/throughput.go:235. Both are reversible display choices outside this brief's CLI surface, so they rank last. The muhar changes are harness internals, and row 4 exercised the harness at this source. The lint's risk-files cross-read notes that this brief declares tools/desk/cmd/deskboard, a security-path trigger, with all-"no" risk answers, so the enumeration below ran under the fail-safe trigger. Carried unchanged and re-located at this source, the CLI values rank first, because callers branch on them.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:263, constant at tools/desk/internal/deskkit/exitcodes.go:51 (also 5 at cc86c03eb5d4) — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working; row 2's TestCLIConfigFlow asserts exit 5 for each refused rate-floor value
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help stated ("no --tier: no tier filter"); only a flag-supplied value enters the shared vocabulary execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, and the table write failure returns the same constant @ main.go:418 (ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55) — a stdout write failure is a result the tool could not deliver, which is the shared unverifiable class, not a refusal; bare help and version keep exit 0, which rows 1 and 10 assert
RISK-VALUE: DERIVED — `--feedback-out` Default = "" @ tools/desk/cmd/deskboard/main.go:228 — unset leaves review-queue on its existing collection path, so callers that do not pass the flag see unchanged output; a set value that equals `--out` or is given without `--out` is refused before collection, so it never overwrites the primary output
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — unchanged since 77ff0f2222a2, so the board accepts the same queue contract version the producer emits
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — unchanged since 77ff0f2222a2; row 10's positive control proves the same tree triggers discovery on an execution form, so any count of at least one discriminates, and 600 makes the "large manifest fixture" the Expect names

Row 9 disclosure: the witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range. A separate host read of the same command (supplemental, no acceptance credit) printed 0 corroborated, 0 disproved, 8 unchecked, and unchecked entries are not passes. Its Command pins no `--delivery` or first-parent `--base`. `statusgen --root . --lint` at this source reports "Verify row 9 [consumer-delivery-range] consumer command has no explicit --base" for this brief, and the verified closure promotes that to a PROBLEM (check-definition, medici-finance/assay#1927). Row 9 stays deferred until its Command is amended to the delivery-pinned form, which is a reviewed Verify-row change for the human driver. Status stays implemented.

**VERIFY: BLOCKED** — 9 of 10 Verify rows pass at 9354d68a5d0c (rows 1-8 on the host, row 10 sandbox=container-netns in a closed admission bracket, bracket-digest verdict=match). `statusgen --root . --consumers` (row 9) → could-not-run: the unpinned consumers check judges no delivery range on merged main (medici-finance/assay#1927).

### Re-verification — 2026-12-06

Runner: dispatched independent verifier, claude-opus-5-5, strong tier, not the implementer. Source acf60c2b823d4bb08ac1299e8556ca5042e43b4c (merged main), desk tools v1.0.98. Implementation delivery: PR #3248 (squash cc86c03eb5d4). Row 10's test arrived through PR #5861 (merge 31e41d6871), and row 4's Command was rewritten through PR #5864 (merge 3b0f97a4f4). Since the 2026-12-05 source (9354d68a5d0c), nothing changed under tools/desk or statusgen, so the owned code, the mutation spec and this brief's cli-migration.json rows are byte-identical to the previous run.

Rows 1-9 ran on the darwin arm64 host in one attempt (`statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9 --fail-first --delivering-commit cc86c03eb5d44f91b7a4cf9aa1fb777c63ef62f0`, 03:54:04Z-04:05:12Z) under the declared verifier Git environment and a minimal PATH (links to Homebrew go, gofmt, jq and git 2.56.1 and the statusgen and deskdispatch shims, plus the system directories; no deskdecision, because medici-finance/assay#6279 is still open). No Verify row carries a risk-bearing, live, mutating or end-to-end tag and the risk block is all "no", so each Base cell reads not-selected, which is no base result. Row 10 is `check:ci` and the host cannot provide the `unshare --net` sandbox, so it ran in a closed admission bracket: host `--open-bracket` with `--module-cache` (a new empty directory outside the home); then `statusgen verifyrun --sandbox=container-netns --rows 10` in a `--network none --read-only --cap-drop ALL --security-opt no-new-privileges` container run as the host uid, with the home and the git common dir mounted read-only at their own paths, the receipt mounted read-only, an exec tmpfs for HOME and GOCACHE, the module cache mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly; then host `--close-bracket`. The image is the house-pinned verify-runner v1.0.98, run by digest only (statusgen v1.0.98). `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. There was one attempt of each and no row was re-run. After row 4's in-place mutations, git status in the home showed only this brief modified.

Row inventory: `deskpathguard rederive` reports 10 row(s), 0 author-added, base=acf60c2b823d, every row from-base, and all ten are witnessed below.

Verification-Attestation: medici-finance/assay#8584 run=0967366ef0e6ebce4f823d7138f78e9a00c7d59fe5e9fec63c6d4218ec74ec01 source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:87a77f6892596c2b84ed6ab6641bedd281239add552cd03a67df123fa9e8cd47
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8584 run=0967366ef0e6ebce4f823d7138f78e9a00c7d59fe5e9fec63c6d4218ec74ec01 source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0967366ef0e6ebce4f823d7138f78e9a00c7d59fe5e9fec63c6d4218ec74ec01 source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c tree=sha256:87a77f6892596c2b84ed6ab6641bedd281239add552cd03a67df123fa9e8cd47 witness=sha256:f7bb30a07a9e88f5ad247f9e06cd0641ee7bd2c3885c800cea68d1fba399cbc2 opened=2026-12-06T04:05:51Z closed=2026-12-06T04:07:08Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verify-table history since delivery (from `git log` and `git blame` on the Verify section, first-parent main). The table as delivered by PR #3248 (cc86c03eb5d4, `version: 1`) held rows 1-9. Two later commits changed it, and neither is an acceptance transition:

- PR #3190 (379310083a, 2026-10-18) added row 10 in a separate table and the 2026-10-16 performance amendment, and bumped `version:` from 1 to 2 in the same commit. Row 10's test was then delivered by PR #5861 (31e41d6871, 2026-11-08).
- PR #5864 (merge 3b0f97a4f4, 2026-11-08; commits e4c6eec9b1 and a0ce63a763) rewrote row 4's Command so the command compares muhar's Totals line itself, and extended its Expect. `version:` stayed at 2. This is the row-4 set the driver ruling names.

Rows 1-3 and 5-9 are byte-identical to the delivered table. Neither `deskpathguard rederive` (10 row(s), 0 author-added, base=acf60c2b823d, every row from-base) nor `verifyrun --check` flags either edit on merged main, because the merge-base is HEAD. The protected-table evaluator does flag them. Two supplemental probes (`statusgen verifyrun --acceptance-record <record> --rows 6 --dry-run`, refused before any row ran, no acceptance credit) gave these results:

- Record delivery=cc86c03eb5d4 base=original=e3bcdda4f198 (the PR #3248 delivery): exit 2, "protected table: current Verify section differs from immutable delivery".
- Record delivery=3b0f97a4f47b base=original=2144fce8d022 (PR #5864 treated as the re-baselining delivery, per the ruling's option b): exit 2, "protected table: original row 4 differs from its delivered definition; a changed original row needs an Acceptance-Transition record and its approval".

No acceptance-transition approval for this brief is on record, so no tool credits the amended row 4.

Row 4 → HELD (deferred, human-action, medici-finance/assay#7869): the amended Command ran and exits 0 above (its own Totals comparison held), but that witness earns no acceptance credit. The 2026-11-08 edit (merge 3b0f97a4f4) changed a delivered row without a version bump. Under the ruling, that edit is the re-baselining delivery (option b), and the protected evaluator still refuses that baseline without an Acceptance-Transition approval. This held record supersedes the row 4 credit in the earlier PASS records (2026-11-10 and 2026-11-13) and the row 4 passes recorded in the 2026-11-19, 2026-11-25 and 2026-12-05 runs, all of which ran the amended row.

Row 10 disclosure: row 10 was added after delivery by a commit that bumped the version in one step (PR #3190), so the driver ruling on medici-finance/assay#7869 puts it under option a: it waits on this brief's v2 approval, and none is on record. The only other credit path, PR #5864 as the re-baselining delivery, is the baseline the acceptance-record probe above refuses. Row 10 is therefore HELD (deferred, human-action, medici-finance/assay#7869); its bracket witness above stays as a supplemental, uncredited witness, the same way the amended row 4 run is kept.

Row 9 disclosure: the witnessed command exits 0 and disproves nothing, but on merged main it judges no delivery range. A separate host read of the same command (supplemental, no acceptance credit) printed "summary: 0 corroborated, 0 disproved, 8 unchecked, 0 brief(s) claiming nothing", and unchecked entries are not passes. `statusgen --root . --lint` at this source reports "Verify row 9 [consumer-delivery-range] consumer command has no explicit --base" for this brief (check-definition, medici-finance/assay#1927). Row 9 stays deferred until its Command is amended to the delivery-pinned form, which is a reviewed Verify-row change for the human driver. Plain lint shows 6 PROBLEMs, all on other briefs, each needing `--acceptance-forge`.

Risk enumeration. The diff scope is the delivering change cc86c03eb5d4, PR #5861's test and mutation-spec change, the brief's Deliverables, and 9354d68a5d0c..acf60c2b823d under tools/desk and statusgen. That last span is empty, so every literal below is carried unchanged and re-located at this source. The lint's risk-files cross-read notes that this brief declares tools/desk/cmd/deskboard, a security-path trigger, with all-"no" risk answers, so the enumeration ran under the fail-safe trigger. None of these values is irreversible. The CLI exit codes rank first because callers branch on them.

RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:263, constant at tools/desk/internal/deskkit/exitcodes.go:51 — unknown flags and bad values map to the shared refused exit, the same code the hand-rolled parser returned, so callers that branch on exit 5 keep working; row 2's TestCLIConfigFlow asserts exit 5 for each refused rate-floor value
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:117 — an omitted tier applies no tier filter, as the pre-migration help stated; only a flag-supplied value enters the shared vocabulary execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183
RISK-VALUE: DERIVED — `--version --json` encode failure returns deskkit.ExitUnverifiable (6) @ tools/desk/cmd/deskboard/main.go:131, and the table write failure returns the same constant @ main.go:418 (ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55) — a stdout write failure is a result the tool could not deliver, the shared unverifiable class, not a refusal; bare help and version keep exit 0, which rows 1 and 10 assert
RISK-VALUE: DERIVED — `--feedback-out` Default = "" @ tools/desk/cmd/deskboard/main.go:228 — unset leaves review-queue on its existing collection path, so callers that do not pass the flag see unchanged output
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — the board accepts the same queue contract version the producer emits
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — row 10's positive control proves the same tree triggers discovery on an execution form, so any count of at least one discriminates, and 600 makes the "large manifest fixture" the Expect names

Status stays implemented.

**VERIFY: BLOCKED** — 7 of 10 Verify rows pass with credit at acf60c2b823d (rows 1-3 and 5-8 on the host). Row 10 → HELD (deferred, human-action, medici-finance/assay#7869): added after delivery by a one-step version bump with no v2 approval on record; its container-netns bracket witness (exit 0, bracket-digest verdict=match) is supplemental and uncredited. Row 4 → HELD (deferred, human-action, medici-finance/assay#7869): it was amended after delivery by the 2026-11-08 edit with no version bump and no acceptance transition, and the protected evaluator refuses it; this supersedes earlier row 4 PASS credit. Row 9 (`statusgen --root . --consumers`) → could-not-run: the unpinned consumers check judges no delivery range on merged main, the check-definition defect disclosed above.

### Re-verification — 2026-12-19

Tree-Digest: sha256:e54a8bb55688bb3138cb706e0236462fda71679e7385be5d9630f24583e0691e
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9302 run=99dfc0aba971c7007423a8ee1be342aa5ea6831b299b405b293656025e098f7f source=4c5a5505f6eccc538b33eb841385f18589faf6c2 brief=docs/streams/desktools-v2/brief-20-migrate-deskboard-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=99dfc0aba971c7007423a8ee1be342aa5ea6831b299b405b293656025e098f7f source=4c5a5505f6eccc538b33eb841385f18589faf6c2 tree=sha256:e54a8bb55688bb3138cb706e0236462fda71679e7385be5d9630f24583e0691e witness=sha256:cd6a22fe52575e82635948f2d3e02789e339453d707e21e5293ed16e8b93f99f opened=2026-12-19T00:20:32Z closed=2026-12-19T00:30:15Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Fresh non-implementer run on merged main 4c5a5505f6ec in a detached home, offline (KUBECONFIG set to the null device, the declared verifier Git environment, no forge credential in the run environment), statusgen v1.0.104. `deskdispatch --check-verifier` admitted the run (exit 0, attestation medici-finance/assay#9302) before the first row and again after this section was written. All 10 rows ran in one closed container-netns admission bracket: host `--open-bracket` with `--module-cache`, `--git-history` and `--roster-copy` (each a new directory or file outside the home), then the pinned verify-runner image sha256:41fdda8a038c (linux/arm64) started with `--pull never --network none --read-only`, every flag the open step printed, an exec tmpfs scratch mount holding HOME and GOCACHE, and `--timeout 30m`, then host `--close-bracket` (opened 00:20:32Z, closed 00:30:15Z). `statusgen verifyrun --bracket-digest` on the closed witness reported `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. The witness above is those bytes, unchanged through the Admission-Bracket line. git status in the home was empty after the run, ignored files included. One attempt; no row was re-run.

Since the 2026-12-06 source (acf60c2b823d), muhar, the shared cli package, the desktools-v2-20 mutation spec (9 mutations), cli_test.go and clihelp_discovery_test.go are unchanged, and the cli-migration.json changes touch no row this brief owns. deskboard's main.go did change through other work (a `scratch` verb and atomic `--out` publication, commits c34b6d30da and 8fed14ed6a); rows 1-3, 5 and 10 ran against that code.

Witness grades: rows 1, 2, 3, 5, 6, 7, 8, 9 and 10 pass exit=0; row 4 fail exit=1.

Key output per row (the witness keeps only an output digest; sha256:e3b0c44298fc is the empty output of rows 1, 2, 3 and 6, whose commands send the test log to a file):
- Rows 1, 2 and 3: exit 0, so each log held exactly one top-level PASS line for its test.
- Row 4: fail, exit 1. Cause, as context only: the mutation harness writes mutants into the source tree, and the bracket mounts the home read-only. A supplemental run of `go run ./cmd/muhar -j 1 -spec internal/clicontract/testdata/mutations/desktools-v2-20.json` in the same image and mounts printed `HARNESS BROKEN — run discarded.` and `positive control could not be validated (mutation "CONTROL: refusal exit changes": restore cmd/deskboard/main.go: open cmd/deskboard/main.go: read-only file system)`. That lane defect is tracked on medici-finance/assay#9274 (fix in review on medici-finance/assay#9282). No mutant was planted, so this run says nothing about the owner tests either way. The grade stays fail.
- Row 5: exit 0; `ok github.com/medici-finance/assay/tools/desk/cmd/deskboard` and no FAIL line.
- Row 6: exit 0; no output.
- Row 7: exit 0; printed `--- PASS: TestCLIOwnerMigrated`.
- Row 8: exit 0; the floor ended `seed passes=26`.
- Row 9: exit 0; `consumers: no brief files in the diff against 4c5a5505f6eccc538b33eb841385f18589faf6c2 — nothing to corroborate`. Context only: run post-merge with no pinned base, this check diffs the tree against itself and cannot fail; that check-definition question for this brief is tracked on medici-finance/assay#5346 (open) as a Verify-row amendment request. The grade stays pass.
- Row 10: exit 0; printed `--- PASS: TestCLIHelpDoesNotDiscoverManifests`.

The row 4 detail and the row 5, 7, 8, 9 and 10 lines come from one supplemental container run straight after the bracket closed, in the same image with the home mounted read-only and logs kept outside the home. It earns no credit for any row; it only shows what the digests stand for.

Rows 4 and 10 also stand under the post-delivery Verify edit class on medici-finance/assay#7869. Row 10 was added after delivery by PR medici-finance/assay#3190 with a one-step version bump, and row 4's Command was rewritten by PR medici-finance/assay#5864 with no version bump. The rulings recorded there (https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206 and https://github.com/medici-finance/assay/issues/7869#issuecomment-7702857318) take the version-2 approval route where the edit bumped the version and the re-baseline-by-the-editing-PR route for the PR medici-finance/assay#5864 row-4 set, and say no verifier may credit an unmarked current-table run in the meantime. No acceptance-transition or re-baseline approval for this brief is on record. So this run carries no Verification-Table or Re-Baseline record, and neither row earns acceptance credit from this current-table run whatever its grade. `deskpathguard rederive` (exit 0) reports 10 rows, 0 author-added, base=4c5a5505f6ec, every row from-base.

Fail-first: every field in the brief's risk block is "no", so no base run is owed and none was made; no row is graded non-discriminating.

Row accounting: 10 required rows. Witness grades: 9 pass (rows 1, 2, 3, 5, 6, 7, 8, 9 and 10), 1 fail (row 4), 0 could-not-run. Row 4's fail has a lane cause (medici-finance/assay#9274): no mutant was planted, so it checked no acceptance obligation and is could-not-check for this brief. Row 9's pass is uncovered: unpinned on merged main it diffs the tree against itself and cannot fail (check-definition, medici-finance/assay#5346). Rows 4 and 10 are HELD pending an acceptance-transition or re-baseline approval (medici-finance/assay#7869). Covered, uncontested passes: 7 (rows 1, 2, 3, 5, 6, 7 and 8).

Risk-bearing values. The enumeration covers the delivering change cc86c03eb5d4 (PR medici-finance/assay#3248), PR medici-finance/assay#5861's test and spec change, the brief's Deliverables, and acf60c2b823d..4c5a5505f6ec under tools/desk/cmd/deskboard. Every line below was re-read at 4c5a5505f6ec. None of these values is irreversible; the exit codes rank first because callers branch on them.
RISK-VALUE: DERIVED — UsageExit = deskkit.ExitRefused (5) @ tools/desk/cmd/deskboard/main.go:284, constant at tools/desk/internal/deskkit/exitcodes.go:51 — unknown flags and bad values map to the shared refused exit, the code the hand-rolled parser returned, so callers branching on exit 5 keep working.
RISK-VALUE: DERIVED — ExitUnverifiable (6) @ tools/desk/internal/deskkit/exitcodes.go:55, returned for a `--version --json` encode failure @ tools/desk/cmd/deskboard/main.go:133 and a table write failure @ main.go:430 — a stdout write the tool could not deliver is the shared unverifiable class, not a refusal; bare help and version keep exit 0, which rows 1 and 10 assert.
RISK-VALUE: DERIVED — tier Default = "" @ tools/desk/cmd/deskboard/main.go:119 — an omitted tier applies no tier filter, as the pre-migration help stated; only a flag-supplied value enters execTierValues = {"any", "strong"} @ tools/desk/internal/deskkit/modelstamp.go:183.
RISK-VALUE: DERIVED — min-age-hours Default = "48", merge-now-threshold Default = "20m", unreviewed-threshold Default = "30m" @ tools/desk/cmd/deskboard/main.go:113-115, and defaultRateFloor = 500 @ tools/desk/cmd/deskboard/readcost.go:63 — the pre-migration parser used the same values (stalledMinAgeDefault = 48, 20 * time.Minute, 30 * time.Minute, help "Default 500" at cc86c03eb5d4's parent), so the migration changed no default; all four are reversible operational knobs.
RISK-VALUE: DERIVED — feedback-out Default = "" @ tools/desk/cmd/deskboard/main.go:249 — unset leaves review-queue on its existing collection path, so callers that do not pass the flag see unchanged output.
RISK-VALUE: DERIVED — queueContractVersion = verifyqueue.Version (1) @ tools/desk/cmd/deskboard/roots.go:146, constant at statusgen/verifyqueue/queue.go:6 — the board accepts the queue contract version the producer emits.
RISK-VALUE: DERIVED — manifest fixture count 600 @ tools/desk/cmd/deskboard/clihelp_discovery_test.go:199 — row 10's positive control proves the same tree triggers discovery on an execution form, so any count of at least one discriminates, and 600 makes the large manifest fixture the Expect names.

Old parser gone, re-checked at 4c5a5505f6ec: the non-test deskboard Go files import no flag package and call no flag.NewFlagSet or flag.Parse. Each invocation builds its own Viper (viper.NewWithOptions @ tools/desk/internal/cli/bind.go:262), and Cobra's completion command is disabled (DisableDefaultCmd @ tools/desk/internal/cli/cli.go:60 and :99).

**VERIFY: BLOCKED** — no acceptance obligation was checked and failed. Witness grades 9 pass, 1 fail; row 4 is could-not-check (lane cause: the mutation harness cannot write mutants in the read-only bracket, medici-finance/assay#9274; no deliverable defect observed); row 9 is uncovered (cannot fail post-merge, check-definition, medici-finance/assay#5346); rows 4 and 10 are HELD until an acceptance-transition or re-baseline approval (medici-finance/assay#7869); gate: model


## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
