---
brief: "assay:assay:desktools-v2:22"
title: "Migrate deskwt to Cobra and Viper"
why: >-
  deskwt is the worktree supervisor (add, prune, interval runs) with one FlagSet per verb and
  manual dispatch. Cobra gives each verb real help; its prune and lock decisions must not
  change.
wave: 3
depends: ["desktools-v2/16"]
unblocks: ["desktools-v2/17"]
effort: "L"
gate: "model"
risk: {"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
issues: [2111]
schema: "brief-v2"
outcome: none
version: 3
id: "db9e3c41-3e2f-4a8a-8cd5-0ac34f329393"
authored: "2026-10-04 by desktools-v2/15"
sources:
  - "https://github.com/medici-finance/assay/issues/2111"
  - "docs/streams/desktools-v2/spec.md §9"
  - "docs/streams/desktools-v2/cli-contract.md"
  - "docs/streams/desktools-v2/cli-migration.json (rows owned by desktools-v2/22)"
  - "freshness-checked 2026-10-04 @ 3ad1ad83c871; entrypoint sources, release.yml and Makefile read after origin/main fetch"
  - "docs/proposals/non-ci-architecture/14-storage-forge-graph.md (merged #2601, 40b45182b3c011cef823309c4e1c8d1aecbf6967)"
  - "docs/proposals/non-ci-architecture/15-regression-from-day-one.md"
  - "https://github.com/medici-finance/assay/pull/2525 (open at 0e0d6de20bbfed443e62fd5cc5a090d311d71df9 on 2026-10-11; refresh before pickup)"
exec-tier: "strong"
exec-tier-why: >-
  Cross-component CLI and configuration compatibility: every legacy caller listed below must
  keep working, and a happy-path parser test cannot show that.
domain: "complicated"
consumers:
  - "tools/desk/cmd/deskwt: follow-up desktools-v2/22 (command tree, declared configuration, contract tests)"
  - "docs/deskwt-cli-compat.md: follow-up desktools-v2/22 (baseline and compatibility evidence)"
  - "tools/desk/README.md: follow-up desktools-v2/22 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/quality/QUALITY.md: follow-up desktools-v2/22 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/cellctl/tests/house-cell.test.sh: follow-up desktools-v2/22 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/desk-tools/hooks.md: follow-up desktools-v2/22 (legacy invocation forms kept; quoted help reconciled)"
  - "tools/desk/internal/deskkit/pushtransport-mutations.json: follow-up desktools-v2/22 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/cellctl.md: follow-up desktools-v2/22 (legacy invocation forms kept; quoted help reconciled)"
  - "docs/streams/desktools-v2/cli-migration.json: follow-up desktools-v2/22 (owned rows flip to migrated)"
files:
    - tools/desk/cmd/deskwt
    - tools/desk/cmd/deskwt/cli_test.go
    - tools/desk/internal/clicontract/testdata/mutations/desktools-v2-22.json
    - docs/streams/desktools-v2/cli-migration.json
    - changelog/cli-worktree.md
    - docs/deskwt-cli-compat.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskwt -run ''^TestCLIHelpOffline$'' > "$f" 2>&1 && test "$(grep -c -F -e "--- PASS: TestCLIHelpOffline " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIHelpOffline PASS in every migrated package; root and nested help and version under absent and malformed config with zero effects and zero config reads
  - id: "2"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskwt -run ''^TestCLIConfigFlow$'' > "$f" 2>&1 && test "$(grep -c -F -e "--- PASS: TestCLIConfigFlow " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLIConfigFlow PASS in every package; each precedence-matrix row and explicit-empty versus unset case reaches the typed handler with the expected value
  - id: "3"
    class: host
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskwt -run ''^TestCLILegacyForms$'' > "$f" 2>&1 && test "$(grep -c -F -e "--- PASS: TestCLILegacyForms " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: TestCLILegacyForms PASS in every package; every consumer's legacy form, Windows and POSIX path cases and unknown-flag exits behave as documented
  - id: "4"
    class: host
    tags: [mutation]
    run: '(cd tools/desk && s=internal/clicontract/testdata/mutations/desktools-v2-22.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -gt 0 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and the last line reads `Totals: N caught, 0 NOT CAUGHT, 0 could-not-mutate.` with N equal to the spec''s mutation count; the harness proves the baseline green and its positive control caught, then for each owned command plants: help running after a config read, an undeclared config key binding, one legacy flag form dropped; each reddens the owner tests; the command compares muhar''s last line itself (`n` is the spec''s mutation count), because muhar exits 0 when a mutation survives or cannot be applied'
  - id: "5"
    class: host
    run: cd tools/desk && go test -count=1 ./cmd/deskwt/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every pre-existing test in the owned packages still passes
  - id: "6"
    class: host
    run: cd tools/desk && GOOS=windows go vet ./cmd/deskwt
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the owned packages compile for Windows (native Windows behaviour runs on the CI lane, not here)
  - id: "7"
    class: host
    tags: [dereference]
    run: 'f=$(mktemp) && cd tools/desk && CLI_OWNER=desktools-v2/22 go test -count=1 -v ./internal/clicontract -run ''^TestCLIOwnerMigrated$'' > "$f" 2>&1 && grep -F -e "--- PASS: TestCLIOwnerMigrated " "$f"'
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
    run: 'o=$(mktemp) && trap ''rm -f "$o"'' 0 && statusgen --root . --consumers --brief desktools-v2/22 --delivery 0d9cb252285a910f63aac4d8d48333618328090f --base 378520e583862ffd841c25279ca912598d31c73d > "$o" 2>&1 && grep -F -e ''summary: 4 corroborated, 0 disproved, 5 unchecked,'' "$o" && test "$(grep -c -F -e ''  CORROBORATED  tools/desk/cmd/deskwt:'' -e ''  CORROBORATED  docs/deskwt-cli-compat.md:'' -e ''  CORROBORATED  tools/desk/README.md:'' -e ''  CORROBORATED  docs/streams/desktools-v2/cli-migration.json:'' "$o")" -eq 4'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no declared consumer routing disproved by the change
  - id: "10"
    class: host
    tags: [flow]
    run: '(f=$(mktemp) && trap ''rm -f "$f"'' 0 && cd tools/desk && go test -count=1 -v ./cmd/deskwt -run ''^TestCLILifecycleParity$'' > "$f" 2>&1 && grep -F -e ''--- PASS: TestCLILifecycleParity '' "$f")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: named PASS; the refreshed command inventory reaches unchanged lifecycle handlers; maintenance stays read-only without apply, invalid input/help has zero effects, and the declared mutation cases fail in row 4.
---

# Brief 22 — Migrate deskwt to Cobra and Viper

## Context

files:
- `tools/desk/cmd/deskwt` — `deskwt`; module tools/desk; parser: Go flag: one FlagSet per verb with manual verb dispatch; 4684 LOC, ~7 verbs, ~18 flags at 3ad1ad83c871; release: desk-tools release archive (release.yml cmd/* loop) and Makefile DESK_CMDS.
- `tools/desk/cmd/deskwt/cli_test.go` (planned) — TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms and TestCLILifecycleParity.
- `tools/desk/internal/clicontract/testdata/mutations/desktools-v2-22.json` (planned) — muhar mutation spec for the owned commands.
- `docs/streams/desktools-v2/cli-migration.json` — owned rows flip to migrated.
- `changelog/cli-worktree.md` (planned).
- `docs/deskwt-cli-compat.md` (planned) — source-pinned command/configuration inventory, approved observable changes, and lifecycle follow-up boundaries.

facts:
- deskwt verbs mutate local worktrees; help and parse failures must reach zero worktree operations.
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

## Lifecycle reconciliation — 2026-10-11

At source `40b45182b3c011cef823309c4e1c8d1aecbf6967`, `main.go` dispatches
`add`, `remove`, `prune`, `maintain`, `role-init` and `role-clean`. The older LOC/flag
counts above are historical, not the migration inventory. `maintenance.go` already
owns bounded manual ref/commit-graph work, `prunesingleton.go` owns sweep coordination,
and `lockreclaim.go` still has an opt-in age fallback. The approved architecture in
#2601 changes the target lock-retirement rule; merging the document did not change
that implementation. A parser migration must not claim architecture qualification.

Before changing parsing, record a baseline commit and enumerate its full verb/sub-verb,
flag, default, environment, exit, output and caller inventory in the compatibility
report. Re-read #2525 and its workpad: it owns the proposed object-maintenance and
temporary-ref implementation. If it remains open, record the boundary with its existing
worker and keep its changes out of this port; if it lands, incorporate its command tree,
common-store locking and receipt tests into the baseline. Refresh on each merge of main
before publication so newly landed commands cannot disappear under the old inventory.

Keep policy changes separate and name their follow-up owner in the report: allocation
records, class-aware review retirement, forge-bound branch eligibility, lock retirement,
hook policy and deployment profiles belong to the lifecycle owner. In particular, the
approved target uses age only to trigger a lock check; it does not prove the holder gone.
Do not quietly reinterpret `--lock-ttl` in Viper, or label its legacy behavior as satisfying
the approved target. Preserve the baseline during this parser port except for explicit
CLI-contract changes; a lifecycle semantic change requires its own reviewed implementation.

Reuse the shared CLI contract and `internal/cli` adapter. Keep maintenance/reclamation
opt-ins, duration bounds, dry-run behavior, branch compare-and-delete protections,
unknown-liveness/dirty/unpublished-work holds, recovery retention and borrower protections
in their existing handlers. Do not acquire a lock or run Git for nested help. Keep
sweep scheduling out of parsing/configuration; hooks cannot become a second pruner.

## Task

1. Capture the refreshed source/caller inventory and lifecycle boundary above, then build a Cobra command tree for `deskwt`: root, every current verb and sub-verb, hidden internal entrypoints where they exist. Cobra/pflag does the parsing, argument validation and help. Remove the old parser once equivalent coverage exists; never run two parsers.
2. Root and nested `-h`, `--help`, `help <verb>` and version exit 0 before any config, roster, credential or network read, lock, worktree or child process, even with absent or malformed configuration. Required-argument checks apply to execution, not to help. Disable Cobra's completion command unless deliberately added with tests and docs.
3. Write the golden precedence matrix BEFORE porting: for every setting, flag, environment, config file and default, with explicit-empty versus unset. Bind only declared keys through a fresh Viper instance per invocation; no AutomaticEnv, config search, remote config, global Viper or credential values on argv. A tool without configuration binds only its declared flags and defaults.
4. Inventory every legacy form the consumers use and keep it: `--f=v`, `--f v`, single-dash Go-flag spellings where callers use them, `--` termination, repeated flags, dash-leading values and global-flag placement. Unknown flags and bad values fail before any effect, with the exit code the contract states. Paths behave natively on Windows and POSIX.
5. Declare TestCLIHelpOffline, TestCLIConfigFlow, TestCLILegacyForms and TestCLILifecycleParity in each migrated package, using the fixture cases listed in cli-contract.md. Flip this brief's registry rows to migrated only after they pass, then reconcile any consumer doc that quotes old help text. The lifecycle test exercises
   CLI → typed options → existing handler decisions with isolated fixtures and effect
   counters. Cover read-only maintenance versus apply, nested maintenance help, invalid
   duration/opt-in combinations, held resources and unchanged singleton release between
   sweeps. When #2525 is in the baseline, include its object and temporary-ref entrypoints.
   Plant a removed maintenance command, lost explicit opt-in and parse-time lock acquisition
   in the mutation spec; each must fail. No fixture calls the host installed tool or service.

## Verify (executable — no prose-only DoD items)

## Pre-mortem

Help reads config or credentials before printing: row 1 runs with hostile config and effect counters.
Viper's generic precedence replaces a per-key rule or loses an explicit empty: row 2 checks the matrix.
A consumer's old spelling stops parsing: row 3 replays each consumer's forms.
The owner tests pass on the happy path but miss a broken guard: the mutation row plants each break and requires it to redden.
A stale inventory drops newly landed maintenance commands or Viper changes lifecycle defaults: row 10 and its row-4 mutations fail; review checks the baseline against main and the #2525 disposition.
Only imports change while the old parser stays: TestCLIOwnerMigrated and /17's source checks catch it.

## Evidence
<!-- Independent verifier records actual command, exit, output, date and runner. -->

Verification-Attestation: medici-finance/assay#4488 run=8a95d41df5af2e23dcac885d4b6c8881b800b61c398b9067b4305379d08bd2da source=15e8729fb955468d32de92f6b899b69189c13c38 brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (2026-10-26, dispatched non-implementer verifier, merged main 15e8729fb955, delivered by #4460). All ten rows are class check (none is check:ci), so the whole table ran on the host in one statusgen verifyrun; no container bracket applies.

- Row 4: the harness printed "Harness healthy: baseline GREEN, positive control CAUGHT." and its last line "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec carries 9 mutations, so N matches. Read from a same-commit re-run of the identical command whose output was kept outside the home (supplemental reading of the line, no extra acceptance credit).
- Row 9: "summary: 0 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing"; the 9 unchecked entries are this brief's own consumers, none disproved (same supplemental re-run).
- Review-gate spot check (no acceptance credit): no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (cli.go bindings and handler bounds): lock-ttl default "0", singleton-ttl default defaultSingletonTTL, maintain min-interval 6h and timeout 30s with bounds 1h / 1s / 5m, maintain objects min-interval gitmaintenance.DefaultInterval (24h) and timeout gitmaintenance.DefaultTimeout (2m), usage exit cli.ExitUsage = 2, GoFlagCompat true. Ranked by irreversibility, lock-ttl is first: a non-zero default would let prune treat a live lock as stale and remove a worktree with unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) in prune.go at 0d9cb252^, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults in maintenance.go at 0d9cb252^, and the 1h / 1s / 5m bounds still hold in the unchanged handler (maintenance.go:175).

**VERIFY: PASS** — 10/10 rows pass exit=0 at 15e8729fb955; first verification of this brief.
Re-verification, 2026-10-27, dispatched non-implementer verifier, merged main e25479a69d69 (delivery: #4460, squash commit 0d9cb252285a; base 378520e58386). All ten rows are class check with no risk-bearing, live, mutating or end-to-end tag and every frontmatter risk field is "no", so no fail-first witness applies; none is check:ci, so the table ran on the host in one statusgen verifyrun.

Verification-Attestation: medici-finance/assay#4591 run=d3cceee63c89ca10b9ec0effc255e44596715bf1a532cdac917e23deef5a27a1 source=e25479a69d69ad678c15253309fcac6b7b0c86b0 brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (supplemental same-commit re-runs with output kept outside the home; no extra acceptance credit):

- Row 4: the harness printed "Harness healthy: baseline GREEN, positive control CAUGHT." and its last line "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec carries 9 mutations, so N matches.
- Row 9: "consumers: no brief files in the diff against e25479a69d69ad678c15253309fcac6b7b0c86b0 — nothing to corroborate", exit 0; no declared consumer routing disproved.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (cli.go bindings and the handler bounds they feed): lock-ttl default "0" (cli.go:110), singleton-ttl default defaultSingletonTTL = 10 * time.Minute (prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects min-interval gitmaintenance.DefaultInterval = 24 * time.Hour and timeout gitmaintenance.DefaultTimeout = 2 * time.Minute (cli.go:133-134; values at internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:333). Ranked by irreversibility, lock-ttl is first: a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the 1h / 1s / 5m bounds still hold in the unchanged handler (maintenance.go:175).

**VERIFY: PASS** — 10/10 rows pass exit=0 at e25479a69d69; re-verification at current main.
Re-verification, 2026-10-30, dispatched non-implementer verifier, merged main 40925e8233c8 (delivery: #4460, squash commit 0d9cb252285a). All ten rows are class check with no risk-bearing, live, mutating or end-to-end tag and every frontmatter risk field is "no", so no fail-first witness applies; none is check:ci, so the table ran on the host in one statusgen verifyrun (installed v1.0.66).

Verification-Attestation: medici-finance/assay#4960 run=a71fa5f2dede795ae726ca1a2ca0029bc19bfacdfd26891ddcc4198c013c228a source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (supplemental same-commit re-runs with output kept outside the home; no extra acceptance credit):

- Row 4: the harness printed "Harness healthy: baseline GREEN, positive control CAUGHT." and its last line "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec carries 9 mutations, so N matches.
- Row 9: "summary: 0 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing", exit 0; the 9 unchecked entries are this brief's own consumers (seen because the re-run followed the Evidence append), none disproved. The statusgen lint raises an advisory consumer-delivery-range notice on this row: with no --base it defaults to HEAD on merged main, so it corroborates nothing; the row's Expect (exit 0, nothing disproved) is met as written, and pinning --brief/--delivery/--base is a row-definition repair for a separate item. The lint's gotest-run-vacuous notices on rows 1-3 do not apply: each command asserts its anchored PASS line with grep -c.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt. The owned package changed since e25479a69d69 only in three later Git-read, census and mutation-binding commits (one-line edits, none in cli.go); the bindings below sit at the same lines.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (cli.go bindings and the handler bounds they feed), re-read at 40925e8233c8: lock-ttl default "0" (cli.go:110), singleton-ttl default defaultSingletonTTL = 10 * time.Minute (prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects min-interval gitmaintenance.DefaultInterval = 24 * time.Hour and timeout gitmaintenance.DefaultTimeout = 2 * time.Minute (cli.go:133-134; values at internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:333). Ranked by irreversibility, lock-ttl is first: a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 0d9cb252285a^, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 0d9cb252285a^, and the 1h / 1s / 5m bounds still hold in the unchanged handler (maintenance.go:175).

**VERIFY: PASS** — 10/10 rows pass exit=0 at 40925e8233c8; re-verification at current main.
Re-verification, 2026-11-01, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main 40a7aace82c8 (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). All ten rows are class check with no risk-bearing, live, mutating or end-to-end tag and every frontmatter risk field is "no", so no fail-first witness applies; none is check:ci, so the table ran on the host in one statusgen verifyrun (installed v1.0.67, 19:38Z to 19:53Z).

Verification-Attestation: medici-finance/assay#5174 run=1c5125a3f6d716f32511d18718a135111e1fa718ac9629c1f1c48ea3521a9efa source=40a7aace82c8601e6f4042476cb32556a3a12dfc brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (supplemental same-commit re-runs with output kept outside the home; no extra acceptance credit):

- Row 4: the harness printed "Harness healthy: baseline GREEN, positive control CAUGHT." and its last line "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec carries 9 mutations (help after a configuration read, an undeclared environment key binding, a single-dash legacy form dropped, maintain objects removed, the maintain --apply opt-in implied, a parse-time maintenance lock, two nested-shape guard breaks, version before argument validation), so N matches.
- Row 7: "--- PASS: TestCLIOwnerMigrated". Row 8: the floor script ended "seed passes=26". Row 10: "--- PASS: TestCLILifecycleParity".
- Row 9: the witnessed output hash (7dcbe594ced3) equals the re-run's, which reads "consumers: no brief files in the diff against 40a7aace82c8601e6f4042476cb32556a3a12dfc — nothing to corroborate", exit 0. On merged main the row's default base corroborates nothing, so the row meets its Expect as written but does not by itself inspect the delivery. A supplemental probe pinned to the delivery (statusgen --root . --consumers --brief desktools-v2/22 --delivery 0d9cb252285a910f63aac4d8d48333618328090f --base 378520e583862ffd841c25279ca912598d31c73d) exited 0 with "summary: 9 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing". Pinning the row's own command to the delivery is a row-definition repair for a separate item.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt. Since the 10-30 verification at 40925e8233c8 the owned package changed in the own-lock remove fixes (deskwt.go, deadsession.go, new tests); the only cli.go change is the remove help text, and every flag binding below sits at the same line.
- The home tree stayed clean (git status --porcelain --ignored empty) after the witnessed run and the supplemental re-runs.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (cli.go bindings and the handler bounds they feed), re-read at 40a7aace82c8: lock-ttl default "0" (cli.go:110), singleton-ttl default defaultSingletonTTL = 10 * time.Minute (prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects min-interval gitmaintenance.DefaultInterval = 24 * time.Hour and timeout gitmaintenance.DefaultTimeout = 2 * time.Minute (cli.go:133-134; values at internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:333). Ranked by irreversibility, lock-ttl is first: a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the 1h / 1s / 5m bounds still hold in the unchanged handler (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:113 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: PASS** — 10/10 rows pass exit=0 at 40a7aace82c8; re-verification at current main.

Desk note (2026-11-01): the implemented→verified flip is held. A simulated flip in a scratch clone adds one statusgen lint PROBLEM, `[consumer-delivery-range]` on Verify row 9: the unpinned `--consumers` form has no explicit `--base`. That is a check-definition blocker tracked at medici-finance/assay#1927. The outcome is recorded as blocked (check-definition), and the row stays implemented until the row is re-authored.

Verification-Attestation: medici-finance/assay#5623 run=b3cdf3d15e5cca1727895bd9681848caffa6d2441e231cc726ae216babb71b0f source=bc078e9179c862dde02b367d35177f8ffdf1b421 brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Re-verification, 2026-11-06, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main bc078e9179c8 (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). The witness table above is the statusgen verifyrun output (installed v1.0.75, host run 17:51:55Z to 17:58:44Z, darwin arm64, KUBECONFIG=/dev/null, no forge credential in the run environment). All ten rows are class check (none is check:ci, so no container bracket applies); `statusgen verifyrun --check` reports 10 pass, 0 fail, 0 could-not-run/missing of 10 Verify rows. Fail-first: the selection is empty, because every frontmatter risk field is "no" and no row carries a risk-bearing, live, mutating or end-to-end tag (row tags are +dereference, +flow and +mutation only).

Verifier notes (supplemental same-commit re-runs, output kept outside the home; no extra acceptance credit):

- Row 4: the harness printed "Harness healthy: baseline GREEN, positive control CAUGHT." and its last line "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec lists 9 mutations, so N matches.
- Row 7: "--- PASS: TestCLIOwnerMigrated". Row 8: the floor script ended "seed passes=26". Row 10: "--- PASS: TestCLILifecycleParity" with its four subtests passing (read-only maintain without --apply, maintenance lock reported, nested help and malformed lines take no lock, singleton released between sweeps).
- Row 9: the witnessed run exited 0 with nothing disproved, so its Expect is met as written. On merged main the unpinned form has no explicit --base, so it corroborates nothing about the delivery; the supplemental re-run (which also saw this uncommitted Evidence edit) read "summary: 0 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing". A supplemental probe pinned to the delivery (statusgen --root . --consumers --brief desktools-v2/22 --delivery 0d9cb252285a910f63aac4d8d48333618328090f --base 378520e583862ffd841c25279ca912598d31c73d) exited 0 with "summary: 9 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing". The scoped lint at this commit still reports NOTICE [consumer-delivery-range] on Verify row 9 ("consumer command has no explicit --base (the default becomes HEAD on merged main)"), which strength.go promotes to a PROBLEM for a post-base closure. The row definition is unchanged since the 11-01 desk note, so the check-definition blocker medici-finance/assay#1927 still stands between this table and the implemented-to-verified flip.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt at HEAD. The owned package (tools/desk/cmd/deskwt), tools/desk/internal/cli and the desktools-v2-22 mutation spec have no commit since the 11-01 verification at 40a7aace82c8.
- The home tree was clean apart from this Evidence edit (git status --short --ignored) after the witnessed run and the supplemental re-runs.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (cli.go bindings and the handler bounds they feed), re-read from HEAD at bc078e9179c8: lock-ttl default "0" (cli.go:110), singleton-ttl default defaultSingletonTTL = 10 * time.Minute (cli.go:113; constant at prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects min-interval gitmaintenance.DefaultInterval = 24 * time.Hour and timeout gitmaintenance.DefaultTimeout = 2 * time.Minute (cli.go:133-134; values at internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20; deskwt sets no UsageExit override), GoFlagCompat true (cli.go:333). Ranked by irreversibility, lock-ttl is first: a non-zero default would let prune treat a live lock as stale and remove a worktree with unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the 1h / 1s / 5m bounds are unchanged in the handler (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:113 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 9 of 10 obligations discharged at bc078e9179c8 and no obligation failed; row 9 exits 0 but its unpinned --consumers form cannot establish corroboration on merged main (lint [consumer-delivery-range]), check-definition blocker medici-finance/assay#1927.

Verification-Attestation: medici-finance/assay#6004 run=71219bee156f8c9185a75c783a4e52bf407047afe621b435810d46d19e1cce93 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong


Verifier notes (no acceptance credit):

- Re-verification attempt, 2026-11-10, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main 612750a12406 (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). Admission passed before and after this run. The table above is the statusgen verifyrun host witness, appended by the tool and carried here byte for byte; all 10 rows ran in one pass and each exited 0.
- Row 4 changed since the earlier Evidence. The 2026-11-01 and 2026-11-06 witnesses ran the old row-4 command; this run witnesses the current one, which also asserts the muhar Totals line itself (amended in e4c6eec9b18c and a0ce63a7635e). It passed.
- Row 9 exits 0 but stays deferred. Its unpinned statusgen --root . --consumers form cannot establish corroboration on merged main, and the check-definition blocker recorded on 2026-11-01 and 2026-11-06 (medici-finance/assay#1927) is still open, so row 9 earns no credit.
- The Verify table at 612750a12406 re-derives to 10 rows, 0 author-added (deskpathguard rederive); it is not a protected table.
- The owned package changed since the 2026-11-06 verification at bc078e9179c8 only in 99f9a1e82889 (prune test fixtures and the prune mutation spec); cli.go and the desktools-v2-22 mutation spec are unchanged.
- The Runner cells carry "reads could-not-check: recorder is Linux-only (darwin)": the read recorder did not run on this host, so the rows assert exit and output only.
- The home tree was restored to clean (git status --porcelain --ignored empty) after the witness was captured.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (cli.go bindings and the handler bounds they feed), re-read at 612750a12406:

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the 1h / 1s / 5m bounds are unchanged in the handler (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:113 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 9 of 10 obligations discharged at 612750a12406 and no obligation failed; row 9 exits 0 but its unpinned --consumers form stays deferred on the open check-definition blocker medici-finance/assay#1927.

Verification-Attestation: medici-finance/assay#6348 run=c24716b8d5ca3996d7c75dab070b2638c45156c97d4860bed635809807ae02fe source=570cc3149c2982273060e8934901562951dfa866 brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (no acceptance credit):

- Re-verification, 2026-11-13, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main 570cc3149c29 (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). Admission (medici-finance/assay#6348) passed before the run. The table above is the statusgen verifyrun host witness (installed v1.0.83, darwin arm64, 02:02:33Z to 02:12:03Z), appended by the tool and kept byte for byte. All ten rows are class check, so no container bracket applies. The run used a minimal PATH (go, gofmt, jq, git and the statusgen, deskdispatch and deskpathguard wrappers only) with KUBECONFIG=/dev/null and no forge credential in its environment. statusgen verifyrun --check reports 10 pass, 0 fail, 0 could-not-run/missing of 10 Verify rows.
- The Verify table re-derives to 10 rows, 0 author-added (deskpathguard rederive at 570cc3149c29); it is not a protected table.
- Supplemental same-commit re-runs, output kept outside the home: row 4 printed "Harness healthy: baseline GREEN, positive control CAUGHT." and "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec lists 9 mutations, so N matches. Row 8 ended "seed passes=26". Row 10 printed "--- PASS: TestCLILifecycleParity" with its four subtests passing. Row 6 exited 0 with empty output; the witnessed row-6 output was not empty (hash ead2aadbf727), and its bytes were not kept.
- Row 9 exits 0 but still judges nothing. Its re-run printed "summary: 0 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing" and "UNCHECKED entries are NOT passes". The scoped lint at 570cc3149c29 still reports NOTICE [consumer-delivery-range] on Verify row 9 (no explicit --base, so the default becomes HEAD on merged main). A supplemental probe pinned to the delivery (statusgen --root . --consumers --brief desktools-v2/22 --delivery 0d9cb252285a910f63aac4d8d48333618328090f --base 378520e583862ffd841c25279ca912598d31c73d) exited 0 with "summary: 9 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing". That probe diagnoses the gap but discharges no original row. The row needs re-authoring with --brief, --delivery and its first-parent --base. The blocker stays on the open check-definition re-authoring tracker medici-finance/assay#1927, as in the earlier Evidence; the open issue for this bare-row shape is medici-finance/assay#5346.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt. Since the 2026-11-10 verification at 612750a12406, the owned package changed only in the role-init stale-registration fixes and their tests (942f25710 through afab7c642), a doc comment (dfe3bf6d3) and a deskroster session change (2a440d6c0). The flag bindings in cli.go and the desktools-v2-22 mutation spec are unchanged.
- The home stayed clean apart from this Evidence edit (git status --porcelain --ignored) after the witnessed run and the supplemental re-runs.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (the cli.go bindings and the handler bounds they feed), re-read at 570cc3149c29: lock-ttl default "0" (cli.go:110), singleton-ttl default defaultSingletonTTL = 10 * time.Minute (cli.go:113; constant at prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects min-interval gitmaintenance.DefaultInterval = 24 * time.Hour and timeout gitmaintenance.DefaultTimeout = 2 * time.Minute (cli.go:133-134; values at internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:333). The prune min-idle default (defaultMinIdle = 60 * time.Minute, activity.go:36) predates #4460 and was bound the same way before it. Ranked by irreversibility, lock-ttl comes first, because a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the 1h / 1s / 5m bounds are unchanged in the handler (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:113 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 9 of 10 obligations discharged at 570cc3149c29 and no obligation failed; row 9 exits 0 but its unpinned --consumers form judges no consumer on merged main, a check-definition blocker tracked at medici-finance/assay#1927 (bare-row shape: medici-finance/assay#5346).

Verification-Attestation: medici-finance/assay#6473 run=3d6b63da6172ef52401a6b22f22a99a185b9045ce2a4d05cb19fd11dd251e812 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (no acceptance credit):

- Re-verification, 2026-11-14, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main 876ca4bca37c (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). Admission (medici-finance/assay#6473) passed before the run. The table above is the statusgen verifyrun host witness (installed v1.0.84, darwin arm64, 02:31:03Z to 02:38:34Z), appended by the tool and kept byte for byte. All ten rows are class check, so no container bracket applies. The run used a minimal PATH (go, gofmt, jq, git and the statusgen, deskdispatch and deskpathguard wrappers only) with KUBECONFIG=/dev/null and no forge credential in its environment. statusgen verifyrun --check reports 10 pass, 0 fail, 0 could-not-run/missing of 10 Verify rows.
- The Verify table re-derives to 10 rows, 0 author-added (deskpathguard rederive at 876ca4bca37c); it is not a protected table.
- Supplemental same-commit re-runs, output kept outside the home: row 4 printed "Harness healthy: baseline GREEN, positive control CAUGHT." and "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec lists 9 mutations, so N matches. Row 8 ended "seed passes=26". Row 10 printed "--- PASS: TestCLILifecycleParity" with its four subtests passing (plain maintain is read-only and only --apply writes, held maintenance lock reports held, nested help and malformed lines take no lock and run nothing, prune --interval releases the singleton between sweeps). Row 6 exited 0 with empty output, matching the witnessed hash.
- Row 9 exits 0 but still judges nothing. Its re-run printed "summary: 0 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing" and "UNCHECKED entries are NOT passes". The lint at 876ca4bca37c still reports NOTICE [consumer-delivery-range] on Verify row 9 (no explicit --base, so the default becomes HEAD on merged main). A supplemental probe pinned to the delivery (statusgen --root . --consumers --brief desktools-v2/22 --delivery 0d9cb252285a910f63aac4d8d48333618328090f --base 378520e583862ffd841c25279ca912598d31c73d) exited 0 with "summary: 9 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing". That probe diagnoses the gap but discharges no original row. The row needs re-authoring with --brief, --delivery and its first-parent --base. The blocker stays on the open check-definition re-authoring tracker medici-finance/assay#1927, as in the earlier Evidence; the open issue for this bare-row shape is medici-finance/assay#5346. The lint's gotest-run-vacuous notices on rows 1 to 3 do not apply: each command asserts its anchored PASS line with grep -c. The lint's three PROBLEMs belong to other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54).
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt. Since the 2026-11-13 verification at 570cc3149c29, the owned package changed only in 8fdb95a06 (#6317), which moves deskwt's sanctioned-worktree-prefix test into a shared deskkit helper with the same rule (a direct tracker- child of /private/tmp, or strictly under the worktrees dir). The flag bindings in cli.go and the desktools-v2-22 mutation spec are unchanged.
- The home stayed clean apart from this Evidence edit (git status --porcelain --ignored) after the witnessed run and the supplemental re-runs.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). Enumeration over the delivered diff of #4460 (the cli.go bindings and the handler bounds they feed), re-read at 876ca4bca37c: lock-ttl default "0" (cli.go:110), singleton-ttl default defaultSingletonTTL = 10 * time.Minute (cli.go:113; constant at prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects min-interval gitmaintenance.DefaultInterval = 24 * time.Hour and timeout gitmaintenance.DefaultTimeout = 2 * time.Minute (cli.go:133-134; values at internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:333). The 8fdb95a06 change binds tmpBaseDir to deskkit.SanctionedWorktreeTmpBase = "/private/tmp" (deskkit/worktreeprefix.go:23), the same literal the package compiled in before. Ranked by irreversibility, lock-ttl comes first, because a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port; the pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the migrated default preserves the baseline exactly.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — identical to the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the 1h / 1s / 5m bounds are unchanged in the handler (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:113 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 9 of 10 obligations discharged at 876ca4bca37c and no obligation failed; row 9 exits 0 but its unpinned --consumers form judges no consumer on merged main, a check-definition blocker tracked at medici-finance/assay#1927 (bare-row shape: medici-finance/assay#5346).

#### Correction — 2026-11-14

The row 9 note above misattributes its quoted output. The "summary: 0 corroborated, 0 disproved, 9 unchecked, 0 brief(s) claiming nothing" and "UNCHECKED entries are NOT passes" lines came from a supplemental re-run taken while this verifier's uncommitted Evidence edit to this brief was in the working tree. That edit put this brief into the default diff, so the output is not merged main's. On clean merged main 876ca4bca37c, row 9 exits 0 and prints only "consumers: no brief files in the diff against 876ca4bca37c465d80158bc8c11a5f9346736ef0 — nothing to corroborate", with no summary line and no UNCHECKED line. Reproduction: in a detached clean checkout at 876ca4bca37c465d80158bc8c11a5f9346736ef0, with origin/main at that commit and statusgen v1.0.84, run statusgen --root . --consumers. It prints that single line and exits 0. Copy this brief with the uncommitted Evidence edit into the tree and the same command prints the "9 unchecked" summary. Restore the file and the single line comes back. Either way row 9 judges no consumer on merged main, so the conclusion stands. No row result changes: row 9 stays deferred and the other nine rows stay pass. The BLOCKED verdict (9 of 10 obligations discharged) does not change.

Verification-Attestation: medici-finance/assay#7172 run=08655d23cbb21be48fceb964255fd9ef021658bcff0a61a64ad76f4023b8ba97 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (no acceptance credit):

- Re-verification, 2026-11-19, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main 44a02f3dc7ab (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). Admission (medici-finance/assay#7172) passed before the run. The table above is the statusgen verifyrun host witness (installed v1.0.88, darwin arm64, 06:05:40Z to 06:13:41Z), appended by the tool and kept byte for byte. All ten rows are class check, so no container bracket applies. The run used the dispatch's declared verifier Git environment (GIT_* and SSH_ASKPASS removed; GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), a minimal PATH (go, gofmt, jq, git and the statusgen, deskdispatch and deskpathguard wrappers), KUBECONFIG=/dev/null and no forge credential. statusgen verifyrun --check reports 9 pass, 1 fail, 0 could-not-run/missing of 10 Verify rows.
- Row 5 fails only because of that declared environment. A same-commit re-run, with output kept outside the home, failed in four pre-existing tests of the owned package: TestMaintenanceHookPolicy, TestRoleInitPartialProvision, TestRoleInitBadTransport and TestRoleFetchCredentialIsolation. Each fixture runs git config --global (core.hooksPath, credential.helper, http.sslCAInfo, hook.*), which exits 255 when GIT_CONFIG_GLOBAL=/dev/null. TestRoleInitBadTransport then sees rc=0 where it wants a transport refusal. A supplemental probe of those four tests passes ("ok", exit 0) with only GIT_CONFIG_GLOBAL unset, and fails (exit 1) with it set. None of the four tests changed since October, and none is in the delivering diff. Row 5 passed in every earlier verification. So row 5 is held as could-not-run on an environment fault: the fixtures are not hermetic against GIT_CONFIG_GLOBAL, which is the same class as the GIT_CONFIG_COUNT case in medici-finance/assay#7007. It is not an observed implementation failure.
- Row 9 exits 0 but still judges nothing, because its bare --consumers form is unpinned on merged main. That check-definition blocker is still open: medici-finance/assay#1927, with the bare-row shape at medici-finance/assay#5346.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt. Since 876ca4bca37c, cli.go and the desktools-v2-22 mutation spec are unchanged. The owned package changed only in userinfo-redaction and origin-scope fixes and a capture-pipe test (05e09857d7, 7253745481, 74d1a93f95, 3c7d27026e, 0d48bac438, 9d9afddb57, 659d2f8615, c72e5e03c6).

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). The enumeration covered the cli.go bindings and the handler bounds they feed, re-read at 44a02f3dc7ab, with line numbers unchanged: lock-ttl "0" (cli.go:110), singleton-ttl defaultSingletonTTL = 10 * time.Minute (cli.go:113; prunesingleton.go:57), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:125-126) with bounds 1h / 1s / 5m (maintenance.go:175), and maintain objects gitmaintenance.DefaultInterval / DefaultTimeout (cli.go:133-134).

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:110 — the brief forbids reinterpreting --lock-ttl during the parser port. The pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the default is unchanged from the baseline.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:125-126 — these match the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the handler's 1h / 1s / 5m bounds are unchanged (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:113 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 8 of 10 obligations discharged at 44a02f3dc7ab and no implementation failure was observed. Row 5's witnessed fail comes from the declared verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null breaks four non-hermetic fixtures; same class as medici-finance/assay#7007). Row 9 is the open check-definition blocker medici-finance/assay#1927.

Verification-Attestation: medici-finance/assay#7696 run=dee607b9c7bd6f6a3ee724241fb3d52917b24dff9376522db5bf858d0bb3c003 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Verifier notes (no acceptance credit):

- Re-verification, 2026-11-25, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main 77ff0f2222a2 (delivery: #4460, squash commit 0d9cb252285a; first parent 378520e58386). Admission (medici-finance/assay#7696) passed before the run. The table above is the statusgen verifyrun host witness (installed v1.0.94, darwin arm64, 04:43:25Z to 04:52:33Z), appended by the tool and kept byte for byte. All ten rows are class check, so no container bracket applies. The run used the dispatch's declared verifier Git environment (GIT_* and SSH_ASKPASS removed; GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0), a minimal PATH (go, gofmt, jq, git and the statusgen, deskdispatch and deskpathguard wrappers), KUBECONFIG=/dev/null and no forge credential. The witness reports 9 pass and 1 fail of 10 Verify rows.
- The Verify table re-derives to 10 rows, 0 author-added (deskpathguard rederive at 77ff0f2222a2); it is not a protected table.
- Row 9 was re-authored in baa484c46c (#4560) to pin --brief, --delivery 0d9cb252285a and its first-parent --base 378520e58386, which clears the check-definition hold recorded in earlier Evidence. The lint no longer reports a consumer-delivery-range notice for this brief. The witnessed run passed, and a supplemental re-run printed the four CORROBORATED lines the row asserts (tools/desk/cmd/deskwt, docs/deskwt-cli-compat.md, tools/desk/README.md, docs/streams/desktools-v2/cli-migration.json) and "summary: 4 corroborated, 0 disproved, 5 unchecked, 0 brief(s) claiming nothing", which is the summary the row's Command requires.
- Row 5 fails only because of the declared environment. A same-commit re-run under that environment, with output kept outside the home, exited 1 in six pre-existing tests of the owned package: TestMaintenanceHookPolicy, TestRoleInitPartialProvision, TestRoleInitBadTransport, TestRoleFetchCredentialIsolation, TestRoleFetchTLSPathContext and TestAddRoleRefusesWhenGitResolvesAnotherTransport. Each fixture runs git config --global (core.hooksPath, hook.*, credential.helper, http.sslCAInfo, http.sslCert), which exits 255 ("could not lock config file /dev/null") when GIT_CONFIG_GLOBAL=/dev/null, and the two transport tests then see rc=0 where they want a refusal. The same suite with only GIT_CONFIG_GLOBAL unset passed ("ok", exit 0). None of these tests is in the delivering diff. This is the open environment blocker medici-finance/assay#7322 (deskwt tests fail under the declared verifier GIT_CONFIG_GLOBAL=/dev/null pin), so row 5 is held as could-not-run on an environment fault, not an observed implementation failure.
- Supplemental same-commit re-runs, output kept outside the home: row 4 printed "Harness healthy: baseline GREEN, positive control CAUGHT." and "Totals: 9 caught, 0 NOT CAUGHT, 0 could-not-mutate."; the spec lists 9 mutations, so N matches. Row 8 ended "seed passes=26". Row 10 printed "--- PASS: TestCLILifecycleParity" with its four subtests passing (plain maintain is read-only and only --apply writes, held maintenance lock reports held, nested help and malformed lines take no lock and run nothing, prune --interval releases the singleton between sweeps). The lint's gotest-run-vacuous notices on rows 1 to 3 do not apply: each command asserts its anchored PASS line with grep -c.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt. Since 44a02f3dc7ab, cli.go gained two flags from later lifecycle work (add --handoff-brief in 82c1b2df57 and 5e73f1859c; remove --claim-repo in 06fee59f4e) and the claim-aware reap gate (7517ef75a0, 292d881942). Both are owned by those later changes, not by this parser port. The desktools-v2-22 mutation spec is unchanged.
- The home stayed clean apart from this Evidence edit (git status --porcelain --ignored) after the witnessed run and the supplemental re-runs.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). The enumeration covered the cli.go bindings and the handler bounds they feed, re-read at 77ff0f2222a2. Line numbers moved by five because of the later flags: lock-ttl "0" (cli.go:115), singleton-ttl defaultSingletonTTL = 10 * time.Minute (cli.go:118; prunesingleton.go:57), min-idle default defaultMinIdle = 60 * time.Minute (cli.go:125; activity.go:36), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:130-131) with bounds 1h / 1s / 5m (maintenance.go:175), maintain objects gitmaintenance.DefaultInterval = 24 * time.Hour and DefaultTimeout = 2 * time.Minute (cli.go:138-139; internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:338). The two new flags are a boolean and a string with no literal default beyond false and "". Ranked by irreversibility, lock-ttl comes first, because a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:115 — the brief forbids reinterpreting --lock-ttl during the parser port. The pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the default is unchanged from the baseline.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:130-131 — these match the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the handler's 1h / 1s / 5m bounds are unchanged (maintenance.go:175).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:118 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 9 of 10 obligations discharged at 77ff0f2222a2 and no implementation failure was observed. Row 9 now passes on its re-authored, pinned form. Row 5's witnessed fail comes from the declared verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null breaks six non-hermetic fixtures), tracked as the open blocker medici-finance/assay#7322.

Verification-Attestation: medici-finance/assay#8577 run=f2ff3ff21343b43a52e3a17a331d3facbfa0321d9e199b0e1f7713b3cfff5371 source=acf60c2b823d4bb08ac1299e8556ca5042e43b4c brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Verifier notes (no acceptance credit):

- Re-verification, 2026-12-06, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main acf60c2b823d (delivery: #4460, squash commit 0d9cb252285a; parent 378520e58386). Admission (medici-finance/assay#8577) passed before the run. The table above is the statusgen verifyrun host witness (installed v1.0.98, darwin arm64, 03:30:47Z to 03:46:36Z), run with --fail-first --delivering-commit 0d9cb252285a and appended by the tool byte for byte. The brief's risk fields are all "no" and no row carries a risk-bearing tag, so every row is recorded not-selected at base (no base result, unproven rather than red). All ten rows are class check, so no container bracket applies. The run used the dispatch's declared verifier Git environment (GIT_* and SSH_ASKPASS removed; GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0) and KUBECONFIG=/dev/null. The witness reports 9 pass and 1 fail of 10 Verify rows. No commit since 9354d68a5d0c touches tools/desk, statusgen, this brief or its declared deliverables.
- Row 5 fails only because of the declared environment. A same-commit re-run under that environment, output kept outside the home, exited 1 in the same seven pre-existing tests of the owned package as the previous run: TestMaintenanceHookPolicy, TestRoleInitPartialProvision, TestRoleInitBadTransport, TestRoleFetchCredentialIsolation, TestRoleFetchTLSPathContext, TestAddRoleRefusesWhenGitResolvesAnotherTransport and TestReviewRetirementPinsFSMonitorOutsideTheHold. Each fixture runs git config --global, which exits with "could not lock config file /dev/null" when GIT_CONFIG_GLOBAL=/dev/null. The same suite with only GIT_CONFIG_GLOBAL unset passed ("ok", exit 0). None of these tests is in the delivering diff. This is the open environment blocker medici-finance/assay#7322, so row 5 is held as could-not-run on an environment fault, not an observed implementation failure.
- The delivered table at 0d9cb252285a differs from the current table in exactly two rows. Row 4 (Command and Expect) was rewritten by e4c6eec9b1 in #5864 (merge 3b0f97a4f4), with version left at 2. Row 9 (Command only) was rewritten by baa484c46c in #7477 (merge 43521552dac0), with version bumped 2 to 3. The brief carries no Acceptance-Transition marker.
- Row 9 exits 0 and its own assertions held (the pinned summary and the four CORROBORATED lines). Its amendment bumped the version in one step, so under the driver ruling cited below it takes option a, one v2 approval for this brief. No such approval is on record, so row 9 is held as human-action (deferred) on medici-finance/assay#7869.
- Row 4 exits 0 and asserts its own muhar Totals line against the spec's mutation count (9 mutations; the spec is unchanged since delivery), so muhar's exit-0-on-survivor behaviour does not mask a survivor here. Its amendment did not bump the version, so the ruling cited below applies option b to it, with #5864 treated as the re-baselining delivery. The tools do not yet apply that reading. A protected-table plan with #5864 as the delivery (delivery=3b0f97a4f47b, base=original=2144fce8d022, the merge-base of its parents) refused before any row ran with "protected table: current Verify section differs from immutable delivery", because row 9 changed after it; the plan with the original delivery 0d9cb252285a refused with the same message. Row 4 therefore receives no credit in this record and is held as human-action (deferred) on medici-finance/assay#7869 next to row 9, until the batched transition set the ruling asks for is recorded.
- Driver ruling on post-delivery table edits (split by version; option a where the edit bumped the version in one step, option b with the editing PR as the re-baselining delivery where it did not): medici-finance/assay#7869 (issuecomment-7450466206)
- Per that ruling, earlier PASS records in this Evidence that graded row 4 or row 9 in their amended form are superseded by this held record.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt.
- The home stayed clean apart from this Evidence edit (git status --porcelain --ignored) after the witnessed run, the supplemental re-runs and the two refused plan checks.

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). The enumeration covered the cli.go bindings and the handler bounds they feed, re-read at acf60c2b823d: lock-ttl "0" (cli.go:125), singleton-ttl defaultSingletonTTL = 10 * time.Minute (cli.go:128; prunesingleton.go:57), min-idle defaultMinIdle = 60 * time.Minute (cli.go:135; activity.go:36), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:140-141) with bounds 1h / 1s / 5m (maintenance.go:177), maintain objects gitmaintenance.DefaultInterval = 24 * time.Hour and DefaultTimeout = 2 * time.Minute (cli.go:148-149; internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:362). Ranked by irreversibility, lock-ttl comes first, because a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:125 — the brief forbids reinterpreting --lock-ttl during the parser port. The pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the default is unchanged from the baseline.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:140-141 — these match the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the handler's 1h / 1s / 5m bounds are unchanged (maintenance.go:177).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:128 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 7 of 10 obligations discharged at acf60c2b823d and no implementation failure was observed. Row 5's witnessed fail comes from the declared verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null breaks seven non-hermetic fixtures), the open environment blocker medici-finance/assay#7322. Rows 4 and 9 exit 0 but were amended after delivery with no acceptance transition the tools accept, held as human-action on medici-finance/assay#7869.

Verification-Attestation: medici-finance/assay#8853 run=f8d1f3a2530a0b857bb0de4fee5875acc5fe7e105865ab223a88ab89562cfc03 source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Verifier notes (no acceptance credit):

- Re-verification, 2026-12-14, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main af683a2dfcd0 (delivery: #4460, squash commit 0d9cb252285a; parent 378520e58386). Admission (medici-finance/assay#8853) passed before the run. The table above is the statusgen verifyrun host witness (installed v1.0.101, darwin arm64, 02:34:44Z to 02:43:51Z), run with --fail-first --delivering-commit 0d9cb252285a and --timeout 30m, its bytes unchanged. The brief's risk fields are all "no" and no row carries a risk-bearing tag, so every row is recorded not-selected at base (no base result, unproven rather than red). All ten rows are class check, so no container bracket applies. The run used the dispatch's declared verifier Git environment (GIT_* and SSH_ASKPASS removed; GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0) and KUBECONFIG=/dev/null. The witness reports 9 pass and 1 fail of 10 Verify rows. Since the previous record at acf60c2b823d, the brief file is unchanged apart from Evidence landings, and the deskwt commits in between (prune dry-run wording, lock-row write result, desk command handling) leave the Verify table and its tests in place.
- Row 5 fails only because of the declared environment. Two supplemental re-runs of the row 5 command at the same commit, output kept outside the home, show the cause. Under the declared environment it exited 1. The six pre-existing fixtures TestMaintenanceHookPolicy, TestReviewRetirementPinsFSMonitorOutsideTheHold, TestRoleInitPartialProvision, TestRoleInitBadTransport, TestRoleFetchCredentialIsolation and TestRoleFetchTLSPathContext each failed at a git config --global call with "could not lock config file /dev/null: Operation not permitted". That run then reached the go test default 10m timeout while the host load average was 55 to 69. With only GIT_CONFIG_GLOBAL unset and -timeout 30m, the same suite passed ("ok", 802s, exit 0). The fixtures point HOME at a per-test fixture home, so the global config they write stays isolated. None of these tests is in the delivering diff. This is the open environment blocker medici-finance/assay#7322, so row 5 is held as could-not-run on an environment fault, not an observed implementation failure. Separately, the full deskwt suite now runs longer than the go test default 10m timeout on a loaded host.
- The delivered table at 0d9cb252285a still differs from the current table in exactly two rows, re-checked by diffing the Verify section at both commits. Row 4 (Command and Expect) was rewritten in #5864 with version left at 2. Row 9 (Command only) was rewritten in #7477 with version bumped 2 to 3. The brief still carries no Acceptance-Transition marker, and no approval has been recorded since the ruling cited below.
- Row 9 exits 0 and its own assertions held (the pinned summary and the four CORROBORATED lines). Its amendment bumped the version in one step, so under the ruling cited below it takes option a, one v2 approval for this brief. No such approval is on record, so row 9 is held as human-action (deferred) on medici-finance/assay#7869.
- Row 4 exits 0 and asserts its own muhar Totals line against the spec's mutation count (9 mutations), so muhar's exit-0-on-survivor behaviour does not hide a survivor here. Its amendment did not bump the version, so the ruling below applies option b, with #5864 as the re-baselining delivery. The tools do not apply that reading yet and no transition is recorded, so row 4 receives no credit in this record. It is held as human-action (deferred) on medici-finance/assay#7869 together with row 9.
- Driver ruling on post-delivery table edits (split by version; option a where the edit bumped the version in one step, option b with the editing PR as the re-baselining delivery where it did not): medici-finance/assay#7869 (issuecomment-7450466206)
- deskpathguard rederive at af683a2dfcd0 reports 10 rows, 0 author-added, base=af683a2dfcd0. That base is the current head, so it does not stand in for the delivered table.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt.
- The home stayed clean after the witnessed run and the supplemental re-runs (git status --porcelain --ignored printed nothing).

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). The enumeration covered the cli.go bindings and the handler bounds they feed, re-read at af683a2dfcd0: lock-ttl "0" (cli.go:125), singleton-ttl defaultSingletonTTL = 10 * time.Minute (cli.go:128; prunesingleton.go:57), min-idle defaultMinIdle = 60 * time.Minute (cli.go:135; activity.go:36), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:140-141) with bounds 1h / 1s / 5m (maintenance.go:177), maintain objects gitmaintenance.DefaultInterval = 24 * time.Hour and DefaultTimeout = 2 * time.Minute (cli.go:148-149; internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:362). Ranked by irreversibility, lock-ttl comes first: a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:125 — the brief forbids reinterpreting --lock-ttl during the parser port. The pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the default is unchanged from the baseline.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:140-141 — these match the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the handler's 1h / 1s / 5m bounds are unchanged (maintenance.go:177).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:128 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — 7 of 10 obligations discharged at af683a2dfcd0 and no implementation failure was observed. Row 5's witnessed fail comes from the declared verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null breaks six non-hermetic fixtures), the open environment blocker medici-finance/assay#7322. Rows 4 and 9 exit 0 but were amended after delivery with no acceptance transition the tools accept, held as human-action on medici-finance/assay#7869.

Tree-Digest: sha256:0269545390fc0d7beaaa94c657433fa5c91e3ed86257f6fc325c5021a4e85f69
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9304 run=ff31a44f0e18986a0aa31cd19051932c782cf96f0b153b6b3d78dbbf481588c5 source=e7f2e0e08fecf47bac2adaa047e18c2f67c6b48b brief=docs/streams/desktools-v2/brief-22-migrate-deskwt-to-cobra-and-viper.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ff31a44f0e18986a0aa31cd19051932c782cf96f0b153b6b3d78dbbf481588c5 source=e7f2e0e08fecf47bac2adaa047e18c2f67c6b48b tree=sha256:0269545390fc0d7beaaa94c657433fa5c91e3ed86257f6fc325c5021a4e85f69 witness=sha256:588e2cc6b6a24b9f040fa7ea1b73cb188a9ea94323873409a8532a9a305bbafb opened=2026-12-19T00:32:28Z closed=2026-12-19T00:47:30Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verifier notes:

- Re-verification, 2026-12-19, dispatched non-implementer verifier (claude-opus-5-5, strong), merged main e7f2e0e08fec (delivery: medici-finance/assay#4460, squash commit 0d9cb252285a; parent 378520e58386). Admission (medici-finance/assay#9304) passed before the run. The table above is the statusgen verifyrun witness (v1.0.104) from one container-netns admission bracket, its bytes unchanged: opened 00:32:28Z, closed 00:47:30Z, bracket-digest verdict=match (span-lines tree-digest:1, container-image:1, attestation:1), pinned verify-runner image sha256:41fdda8a038c run with --pull never, --network none and --read-only, plus --module-cache, --git-history and --roster-copy from the open step. The run used the declared verifier Git environment (GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0) and KUBECONFIG=/dev/null. The brief's risk fields are all "no", so there is no base run. Since the previous record at af683a2dfcd0 the brief changed only by Evidence landings. The deskwt changes in between are medici-finance/assay#9278 (fixture global git config pinned to the fixture's own HOME, closing medici-finance/assay#7322) and verifier-parent snapshot work whose only cli.go change is help text.
- Witness: 8 pass, 1 fail, 1 not run, of 10 Verify rows. The witness grades row 5 fail exit=1; this run accounts it could-not-run, because the fail is a lane defect (medici-finance/assay#9215), not an obligation that was checked and failed. Row 4 has no witness verdict in this run (could-not-run). Row 9 passed but stays held (see below). statusgen verifyrun --check on this brief reports "9 pass, 1 fail, 0 could-not-run/missing (of 10 Verify rows)". Row for row it agrees with this witness on rows 1-3 and 5-10. For row 4, which has no line in this witness, it reads the 2026-12-14 host witness pass at af683a2dfcd0 from the record above. That earlier pass is not part of this run and stays held on medici-finance/assay#7869.
- Row 5 (full deskwt suite) witness fail, exit 1. The witness grade is unchanged; the row is accounted could-not-run on medici-finance/assay#9215, as this brief's two earlier records accounted an environment-caused row 5 (medici-finance/assay#7322). TestLegacyDeadlineTree also passed 3 of 3 times on the host (no credit). Supplemental container probes after the bracket closed earn no credit and kept their output outside the home. With a reaping PID 1 (a shell), the row 5 command passed six times under the same image, mounts and module cache, four of them under a copy of the admitted row environment (own HOME and TMPDIR, the scrubbed GIT_* set). With a non-reaping Go supervisor as PID 1, the same command failed exit 1: "--- FAIL: TestLegacyDeadlineTree", "maintenancecustody_unix_test.go:179: confirmed deadline cleanup retained marker". statusgen verifyrun is PID 1 in the bracket container and does not reap orphans, so the fixture's escaped `sleep` descendant stays a zombie and the coordinator cannot confirm cleanup. This is the lane defect tracked at medici-finance/assay#9215, whose fix option (a), an init in the verifier container, also covers this row. That issue names only the statusgen service-lane fixture, so this deskwt fixture is a second instance it should list. TestLegacyDeadlineTree is not in the delivering diff. No deliverable defect was observed.
- Row 4 (muhar mutation run) was left out of the bracket with --rows, so it has no witness verdict and is could-not-run. muhar writes mutants into the source tree and the bracket mounts the home read-only, the lane defect tracked at medici-finance/assay#9274 (fix in review: medici-finance/assay#9282). Running the row in the bracket could only produce that harness break. The delivered-table hold below applies to row 4 as well.
- The delivered table at 0d9cb252285a still differs from the current table in exactly two rows, re-checked by diffing the Verify section at both commits. Row 4 (Command and Expect) was rewritten in medici-finance/assay#5864 with the version left at 2. Row 9 (Command only) was rewritten in medici-finance/assay#7477, which bumped the version from 2 to 3. The brief carries no Acceptance-Transition or Re-Baseline marker. The driver ruling on post-delivery table edits (split by version) and its 12-14 follow-up, which bars crediting an unmarked current-table run until the re-baseline tool change lands, are on medici-finance/assay#7869. Row 9 exits 0 and its assertions held, but it is held as human-action on medici-finance/assay#7869 together with row 4.
- deskpathguard rederive at e7f2e0e08fec reports 10 rows, 0 author-added, base=e7f2e0e08fec. That base is the current head, so it does not stand in for the delivered table.
- Review-gate spot check: no flag.NewFlagSet or fs.Parse remains in the non-test sources of tools/desk/cmd/deskwt.
- The home stayed clean after the bracket and the probes (git status --porcelain --ignored printed nothing).

Risk-bearing values. Frontmatter risk is present and every field is "no" (not irreversible). The enumeration covered the cli.go bindings and the handler bounds they feed, re-read at e7f2e0e08fec and unchanged from the previous record: lock-ttl "0" (cli.go:125), singleton-ttl defaultSingletonTTL = 10 * time.Minute (cli.go:128; prunesingleton.go:57), min-idle defaultMinIdle = 60 * time.Minute (cli.go:135; activity.go:36), maintain min-interval 6*time.Hour and timeout 30*time.Second (cli.go:140-141) with bounds 1h / 1s / 5m (maintenance.go:177), maintain objects gitmaintenance.DefaultInterval = 24 * time.Hour and DefaultTimeout = 2 * time.Minute (cli.go:148-149; internal/gitmaintenance/maintenance.go:23-24), usage exit cli.ExitUsage = 2 (internal/cli/cli.go:20), GoFlagCompat true (cli.go:362). Ranked by irreversibility, lock-ttl comes first: a non-zero default would let prune treat a live lock as stale and remove a worktree holding unpublished work. The duration defaults and bounds are reversible operational knobs.

RISK-VALUE: DERIVED — lock-ttl default = "0" @ tools/desk/cmd/deskwt/cli.go:125 — the brief forbids reinterpreting --lock-ttl during the parser port. The pre-migration parser declared the same "0" (age test disabled) at prune.go:236 in 378520e58386, so the default is unchanged from the baseline.
RISK-VALUE: DERIVED — maintain min-interval = 6*time.Hour, timeout = 30*time.Second @ tools/desk/cmd/deskwt/cli.go:140-141 — these match the pre-migration FlagSet defaults at maintenance.go:179-180 in 378520e58386, and the handler's 1h / 1s / 5m bounds are unchanged (maintenance.go:177).
RISK-VALUE: DERIVED — singleton-ttl default = defaultSingletonTTL (10 * time.Minute) @ tools/desk/cmd/deskwt/cli.go:128 — the pre-migration parser bound the same constant at prune.go:248 in 378520e58386.

**VERIFY: BLOCKED** — no obligation was checked and failed. Row 5 could not run: its witnessed fail exit=1 at e7f2e0e08fec comes from the bracket container's non-reaping PID 1 (medici-finance/assay#9215); no deliverable defect was observed. Row 4 could not run in the read-only bracket (medici-finance/assay#9274). Rows 4 and 9 stay held on medici-finance/assay#7869. 7 of 10 obligations were discharged (rows 1, 2, 3, 6, 7, 8 and 10); rows 4 and 5 are could-not-run and row 9 is held.

## Review
Gate: model. Check legacy-form coverage against the consumers and that the old parser is gone.
