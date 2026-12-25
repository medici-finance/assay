---
brief: assay:assay:statusgen:44
title: 'Hydration budget: profile a real tree and remove the dominant cost'
why: "Every statusgen query that needs brief frontmatter pays about eleven seconds on this repository's own tree, while the same load without that step takes a fifth of a second. Desk tools run those queries once per configured root and several times per act, so a board read that should be instant takes a minute or more. Nobody has profiled which part of the step costs the time, and the existing benchmark corpus does not reproduce it. This brief finds the cost, removes it, and adds a budget that fails when it comes back."
wave: 1
depends: []
unblocks: ["statusgen/39"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 3
authored: 2026-11-15 by statusgen newbrief
sources:
  - "Measured on this repository's tree with the released v1.0.84 binary, 14 November 2026 (see Context facts): the gap between the bare load and the hydrated load"
  - "statusgen/bench/README.md and statusgen/bench/workload-results.md: the existing synthetic workload and its recorded timings"
  - "statusgen/26 (phase measurements through the shared performance recorder): the coarse discover/parse/evaluate phases this brief refines for one step"
  - "tools/desk/cmd/deskboard/roots.go lines 3 to 13: the recorded cost of running one statusgen subprocess per root"
  - freshness-checked 2026-11-14 @ 876ca4bca (origin/main)
exec-tier: strong
exec-tier-why: "The fix is not specified: it depends on what the profile shows, and the implementer must choose it without changing any verdict."
domain: complicated
outcome: none
---

# Brief 44 — Hydration budget: profile a real tree and remove the dominant cost

## Context

files: `statusgen/brieffile.go`, `statusgen/load.go`, `statusgen/hydrate_budget_test.go` (planned), `statusgen/testdata/hydrate-plant/` (planned), `statusgen/bench/README.md`, `statusgen/bench/workload-results.md`, `statusgen/bench/hydration-profile.md` (planned), `statusgen/bench/perfworkload.sh`, `changelog/statusgen-hydration-budget.md` (planned).

facts (876ca4bca, 14 November 2026):
- Timings below are wall time of the released v1.0.84 binary on this repository's tree: 38
  streams plus 2 archived, 614 brief files of about 23 MB, 711 verify-outcome records.
- Bare load: `--graph` 0.17 s, `brief <key> --json` 0.02 s. Both call `loadStreams` (`load.go:195`).
- Hydrated load: `--gate-scores` 10.8 s and 10.9 s (two separate runs), `--eligibility --json`
  10.6 s, `--launch` 11.6 s, `--next-up` 18.4 s (it also reads git and remote branches). All call
  `loadHydratedStreams` (`load.go:366`), whose extra work is `attachPlaceholders` and
  `checkBriefFiles(streams, streams) // for its hydration side effect only` (`load.go:371-372`).
- Which part of `checkBriefFiles` (`brieffile.go:1613`) costs the time is NOT known. No profile
  exists. The hydrated modes do not run the full lint, and file reads and brief parses are
  already memoized (`readFileMemo`, `briefParseMemo`), so repeated reads are an unlikely cause.
- The synthetic benchmark does not show the cost: its large corpus (240 briefs) records
  `--gate-scores` at 27 to 37 ms (`statusgen/bench/workload-results.md`). The real tree has 2.6
  times the briefs and about 300 times the wall time.
- Callers multiply it. `deskboard` runs `--gate-scores` and `--next-up` once per configured root;
  `tools/desk/cmd/deskboard/roots.go:10-13` records 82.82 s for one `throughput` run over four roots.
- Candidates seen while reading, none proven: a regular expression compiled per call at
  `brieffile.go:455`; `loadGraphRepos` and `loadOutcomeRegister` called per root inside
  `checkBriefFiles`; the 711 verify-outcome files read into `awaitOutcomeCache`.

layering: no new component. The work stays inside the existing hydration step; the profile
harness and the budget are tests and benchmark files.

design-fit:
  owner: statusgen
  contract: none — no meaning changes; every existing output stays byte-identical
  retires: []
  weight: "verbs 0, flags 0, refusals 0, rule-text lines 0 (one test-only environment variable names the tree to measure)"
  why-add: n/a

## Read first

- `statusgen/load.go` lines 195 to 375 and `statusgen/brieffile.go` lines 1613 to 2152.
- `statusgen/bench/README.md`: how the workload is generated and what it deliberately leaves out.
- `statusgen/readmemo.go` and `brieffile.go` lines 510 to 610: the two existing memos.
- `docs/three-state-instrument-rule.md`: a faster answer that drops a could-not-check is wrong.

## Ground rules

- Isolated branch and draft PR. No push to main, no merge, no release, no workflow trigger.
- No verdict changes. Every hold, notice and could-not-check the hydrated modes report today is
  reported after the change, in the same order. A faster result that skips required work fails.
- No persistent cache and no new flag. `statusgen/README.md` states there is no persistent
  verdict cache; adding one is a separate decision this brief does not take.
- If the profile shows the dominant cost is work the verdicts need, and it cannot be done once
  instead of repeatedly, STOP and report NEEDS_CONTEXT with the profile attached. Do not weaken
  the budget to fit.
- Stop at `implemented`. A different, non-implementing identity verifies and moves the brief on.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Profile before changing anything.** Add a test harness that runs the bare load and the
   hydrated load on the tree named by `ASSAY_HYDRATE_TREE` and writes a CPU profile under
   `${TMPDIR:-/tmp}`. Run it on this repository's tree. Record in
   `statusgen/bench/hydration-profile.md` (planned): the commit, the host class, both wall times, and the
   ten functions with the largest cumulative time, with a line starting `dominant:` naming the
   function or functions that account for most of the gap.
2. **Remove the dominant cost.** Fix every term that alone accounts for 20% or more of the
   hydrated wall time, in descending order, until step 4's budget holds. Prefer doing work once
   per load over caching across loads.
3. **Make the benchmark reproduce it.** Extend the bench corpus generator (`statusgen/bench/perfworkload.sh`) with a real-shape
   profile that exhibits the cost the profile found (for example long Evidence sections, many
   verify-outcome records, or many cross-references, whichever it was), so the synthetic workload
   would have caught it. Record before and after in `statusgen/bench/workload-results.md`.
4. **Gate a budget.** The budget proposed here is: on one tree, in one process, the hydrated
   load takes at most 10 times the bare load (today about 64 times: 10.8 s against 0.17 s). Its
   basis is the synthetic corpus, where hydration is already cheap. Where the profile identifies
   countable work (for example parses per brief file), guard the count as well, because a count
   does not vary with the host. The timing check takes the best of three runs.
5. **Prove the guard can fail.** Commit a fixture that reintroduces the removed cost behind a
   test hook and assert that the budget check reports it.
6. Add the changelog fragment. State the measured before and after for `--gate-scores` on this
   repository's tree in the PR body.

## Verify

Commands run from this repository root. The named tests are planned deliverables. Each row greps
the exact PASS line, so a selector that matches nothing fails the row.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudget$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudget " "$check_output")` | exit 0; PASS line printed. On the real-shape corpus the hydrated load is at most 10 times the bare load (best of three), and each countable unit the profile named is done at most once per brief |
| 2 | check:ci +mutation | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudgetPlant$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudgetPlant " "$check_output")` | exit 0; PASS line printed. With the planted fixture in `testdata/hydrate-plant/` re-enabling the removed cost, the budget check reports a failure naming the ratio or the count |
| 3 | check +flow | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && ASSAY_HYDRATE_TREE="$(cd .. && pwd)" GOWORK=off go test -count=1 -v -run "^TestHydrateRealTree$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateRealTree " "$check_output")` | exit 0; PASS line printed (a skipped test prints no PASS line and fails the row). The same budget holds on this repository's own tree, and the test logs both wall times |
| 4 | check:ci +neighbour | `(cd statusgen && GOWORK=off go test -count=1 ./...)` | exit 0; every existing statusgen test still passes, including `TestFlowQueue` (the `--gate-scores` golden), `TestEvaluationLibraryCLIParity`, `TestRunGateScoresHydratesFrontmatter` and the `TestDispatchView*` tests, so the hydrated modes' output is unchanged |
| 5 | gate:model +dereference | `grep -n -F -e "dominant:" -e "commit:" statusgen/bench/hydration-profile.md` | exit 0; both lines printed. The reviewer then checks that each function named on the `dominant:` line exists in the tree at the recorded commit and that the diff changes it or its caller |
| 6 | check | `(cd statusgen && GOWORK=off go run . --root .. --lint)` | exit 0; output contains "LINT: PASS" |

| Failure mode of the work | Caught by |
|---|---|
| The fix is a guess and the real cost stays | rows 1 and 3: the budget fails on the corpus and on the real tree |
| Speed is bought by skipping a check, so a hold or a could-not-check disappears | row 4: the goldens and parity tests |
| The budget passes because the corpus never had the cost | row 2: the planted fixture must fail it |
| The profile file names a function that was never the cost | row 5: review against the tree |
| The timing check flakes on a slow host | review-only: the count guard is the primary assertion where one exists; the timing check takes the best of three |

## Acceptance amendment — 2026-12-25 (version 3)

Version 3 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong, except the
whole-board scan, which CI runs.

- **Row 6 (Command).** The check is the same whole-board lint as before, run from the statusgen source in this tree so that the code being changed is what runs. Only its form changed: it starts from the top folder, and it passes only if the lint finds no problem.

## Verify command amendment — 2026-12-15

Version 2 corrects only row 6's Command, under issue #8825. Version 1 built a binary and then linted with it: `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-44" .) && "${TMPDIR:-/tmp}/sg-44" --root . --lint`. A clean repo-wide lint row is credited only through brief rule 51, and rule 51's class is exact: `statusgen` with `--lint` and at most one `--root .`, or `cd statusgen && go run .` with `--lint` and `--root ..`. The build-then-lint form is outside that class, so `statusgen verifyrun --rule51` cannot stamp it and no lane can credit it as authored. The amended command is the class's own `go run` form, so the lint still runs the statusgen this tree builds. The Expect, class, row order and every other row are unchanged, and so is all historical Evidence. This definition repair is not acceptance or independent verification. After it lands, the explicit human-approved acceptance-transition route in [Protected verifier paths](../../protected-paths.md#explicit-human-approved-acceptance-transitions) must bind this landed amendment and row 6 before a fresh independent run can earn credit.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

### Non-implementer verify, 2026-11-18: claude-opus-5-5, strong

Admitted source is merged main 283b024f33318f1d811b8e0f42df6f7f63608fa8, dispatcher attestation [#6893](https://github.com/medici-finance/assay/issues/6893). Delivery is [PR #6575](https://github.com/medici-finance/assay/pull/6575), merged by the two-parent merge 05995daf1da1c307c39b23af41bbe77ffa1611b2 (first parent 0c41250f0aae, second parent 6e9735953a25). The delivered content is commit a45142e6fcbd5eb546b0515361fec6dac6eb09a6; the branch after it carries only two merges of main, and the delivered files are unchanged from a45142e6fcbd to the admitted source. The runner is not the implementer (the delivery was authored by the worker App). `deskpathguard rederive` reports 6 rows, all from base 283b024f3331, 0 author-added: the delivery did not change this Verify table. Every frontmatter risk answer is `no`, so no row carries a fail-first obligation.

#### Container execution witness (closed bracket)

These are the closed witness file's bytes as the bracket steps wrote them. Host open at 14:32:22Z, container rows 1, 2 and 4 from 14:32:52Z to 14:36:08Z, host close at 14:36:53Z. `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudget$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudget " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:cb2f7f70554c | 2026-11-18 | assay-verifier-app[bot] @ 283b024f3331 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudgetPlant$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudgetPlant " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:df81414c6b6f | 2026-11-18 | assay-verifier-app[bot] @ 283b024f3331 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd statusgen && GOWORK=off go test -count=1 ./...)` | fail exit=1 sandbox=container-netns | sha256:051bcca18646 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f3331 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:1efe6c181cc7f3cd68aeef2ed8ec2ef27c832d9b0ca1ecad663a759e8ba6f410
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6893 run=b4fbf0c76467162fd387d480392da0f005f5f0af2a7338668aef47a05ab85af4 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b4fbf0c76467162fd387d480392da0f005f5f0af2a7338668aef47a05ab85af4 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 tree=sha256:1efe6c181cc7f3cd68aeef2ed8ec2ef27c832d9b0ca1ecad663a759e8ba6f410 witness=sha256:71cd8315bc4f7f879729cd2b917a632299223fd1387843834c0df8484b538bfe opened=2026-11-18T14:32:22Z closed=2026-11-18T14:36:53Z before=receipt after=check-verifier

#### Host rows 3, 5 and 6 (verifyrun, after the bracket closed)

Rows 3, 5 and 6 are not `check:ci`, so they ran on the darwin host from 14:45:54Z to 14:46:38Z. The two selections are disjoint and together cover all six rows.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 3 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && ASSAY_HYDRATE_TREE="$(cd .. && pwd)" GOWORK=off go test -count=1 -v -run "^TestHydrateRealTree$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateRealTree " "$check_output")` | pass exit=0 | sha256:75fd3ce7275a | 2026-11-18 | assay-verifier-app[bot] @ 283b024f3331 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `grep -n -F -e "dominant:" -e "commit:" statusgen/bench/hydration-profile.md` | pass exit=0 | sha256:f83e1f0906e1 | 2026-11-18 | assay-verifier-app[bot] @ 283b024f3331 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-44" .) && "${TMPDIR:-/tmp}/sg-44" --root . --lint` | fail exit=5 | sha256:0dd1335ca96d | 2026-11-18 | assay-verifier-app[bot] @ 283b024f3331 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6893 run=b4fbf0c76467162fd387d480392da0f005f5f0af2a7338668aef47a05ab85af4 source=283b024f33318f1d811b8e0f42df6f7f63608fa8 brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong

#### Execution envelope

Darwin has no host network-namespace lane, so rows 1, 2 and 4 ran in the installed v1.0.87 runner image ghcr.io/medici-finance/verify-runner:v1.0.87@sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1 (linux/arm64, Go 1.27.4, already present, not pulled). The container ran with `--network none --read-only --cap-drop ALL`, a writable tmpfs at /tmp, the admitted home mounted at /work, the receipt mounted read-only, and the flags the open step printed: the module cache built by `--open-bracket --module-cache` mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`. The host rows used the declared verifier Git environment (every `GIT_*` variable unset, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_COUNT=0`, `GIT_TERMINAL_PROMPT=0`), `KUBECONFIG=/dev/null`, no forge token, and statusgen v1.0.87 as installed. No locally built statusgen ran an admitted row. Rows 1 to 3 send verbose output to a temporary file and print only the grep'd PASS line, so their recorded output hashes cover only that line.

The first host `--close-bracket`, run from outside the home, refused with the misleading message "the receipt admits brief docs/streams/statusgen/brief-44-….md, but this run's brief is docs/streams/statusgen/brief-44-….md" (the same path on both sides). Run again from the home, it closed with no edit to the home in between. This is the cwd-relative brief-path refusal seen in earlier bracket passes, not a property of this delivery.

#### Observed per row

- Row 1, FAIL on its Expect. The witness passed (exit 0, PASS line printed), and the count clause holds: history queries 0, parses 32 for 32 briefs. The Expect also requires "the hydrated load is at most 10 times the bare load (best of three)". The test does not assert that. It asserts `hydrateRatioBudget = 20.0` (statusgen/hydrate_budget_test.go:30) over `hydrateSynthRuns = 9` runs (statusgen/hydrate_budget_test.go:33). The observed ratio on the real-shape corpus is 13.6x (supplemental probe below). The implementer's own PR record gives 10.3x to 12.6x across four runs. The 10x clause is not met, and the test as delivered cannot fail on it.
- Row 2, PASS. Exit 0 with the PASS line. `TestHydrateBudgetPlant` turns on the test hook `briefHistoryNoticesInHydration` (statusgen/brieffile.go:1621; set only at statusgen/hydrate_budget_test.go:191 and reset at :192) on the committed fixture under statusgen/testdata/hydrate-plant/. It requires the reported failure to contain the `count: `, `git history queries` and `ratio: ` parts, so the budget names both the count and the ratio.
- Row 3, FAIL on its Expect. The witness passed (exit 0, PASS line printed; the test ran, not skipped), and the test logs both wall times. The Expect requires "the same budget holds on this repository's own tree", that is, the 10x bound. The test asserts `hydrateRealTreeBudget = 100.0` (statusgen/hydrate_budget_test.go:31). The observed ratio on this tree is 32.1x (642 briefs, history queries 0, parses 642; supplemental probe below). The implementer's own profile records 30x after the fix (statusgen/bench/hydration-profile.md). The 10x bound does not hold on this tree.
- Row 4, could-not-run (environment). The container run exited 1. A diagnostic re-run of the same command in the same image, mounts and flags (14:37:24Z to 14:45:06Z, no acceptance credit) shows the leaf failures:
  - TestPushcredHeaderInstrument/global, TestPushcredHeaderCleared/bash/global, TestPushcredHeaderCleared/sh/global and TestReconcileJobIgnoresRunnerResidue fail with `fatal: gitfile does not point to a valid repository: /work/.git`. The admitted home is a linked worktree, and its git directory is not mounted in the container.
  - statusgen/internal/gitlaunch TestGitCeilingOnlyDown fails with `could-not-check prior ratchet revision: exit status 128`, the same missing git directory.
  - TestWitnessSkewOldReader and TestWitnessV1Unchanged fail with `SG_OLD_BIN is unset: point SG_OLD_BIN at the previous release binary (statusgen/fetch-baseline.sh fetches it; this test never skips)`. The previous release binary is a network fetch, and the lane is network-off.

  None of these tests lives in a file the delivery touched. TestFlowQueue, TestEvaluationLibraryCLIParity, TestRunGateScoresHydratesFrontmatter and the TestDispatchView* tests are not among the failures, and every other statusgen package reported `ok`. Row 4's obligation is therefore unobserved, not failed. The missing capability is an admitted lane that mounts the home's git directory and supplies `SG_OLD_BIN` offline.
- Row 5, PASS. Both lines printed: `commit: 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68` and the `dominant:` line naming newestFailFix, waitingBriefNotice, checkBriefFiles and loadHydratedStreams. The dereference below holds.
- Row 6, could-not-run (instrument configuration). The witness exited 5. The same command with no operator roster configured exits 5 and prints `LINT: REFUSED configuration; trust-dependent checks could-not-check`. With a roster configured (diagnostic, no acceptance credit), it exits 1 with `LINT: FAIL 3 problem(s)`, all `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, for desk-tools/37, desktools-v2/65 and forge-neutral/54. No PROBLEM names this brief or a delivered file. The row command supplies neither the configuration nor the forge authority that a whole-tree lint at this source needs, so its obligation is unobserved here, not failed by this delivery.

#### Supplemental probe (no acceptance credit)

Date 2026-11-18; Runner assay-verifier-app[bot] @ 283b024f3331. This ran on the host after the admitted runs, from 14:50:50Z to 14:51:00Z, with host load average about 42. The command was the two row selectors together with `-v` and the full log kept: `ASSAY_HYDRATE_TREE=<this repository's root> GOWORK=off go test -count=1 -v -run '^(TestHydrateBudget|TestHydrateRealTree)$' .`, exit 0. The logged lines:

- `hydrate_budget_test.go:177: 32 briefs: bare 965.833µs, hydrated 13.145875ms (13.6x), history queries 0, parses 32`
- `hydrate_budget_test.go:219: … 642 briefs, bare 15.808958ms, hydrated 508.208375ms (32.1x), history queries 0, parses 642`

Both ratios exceed the Verify rows' 10x bound. They agree with the implementer's measurements recorded in PR #6575: 10.3x to 12.6x synthetic, and 27x to 30x on the real tree.

#### Row 5 dereference (review)

At the recorded commit 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68, which is an ancestor of the delivery merge:

- `func newestFailFix` is at statusgen/stalefail.go:79.
- `func waitingBriefNotice` is at statusgen/stalefail.go:221, called from statusgen/brieffile.go:2024.
- `func checkBriefFiles` is at statusgen/brieffile.go:1613.
- `func loadHydratedStreams` is at statusgen/load.go:366 and calls `checkBriefFiles(streams, streams)` at statusgen/load.go:372.

The delivered diff changes each of them or its caller:

- loadHydratedStreams now calls `checkBriefFilesMode(streams, streams, briefHistoryNoticesInHydration)` (statusgen/load.go:377).
- checkBriefFiles becomes `return checkBriefFilesMode(streams, allStreams, true)` (statusgen/brieffile.go:1614).
- The waitingBriefNotice call is gated by `if historyNotices` (statusgen/brieffile.go:2046).
- newestFailFix gains `staleFailHistoryQueries.Add(1)` (statusgen/stalefail.go:80).

The only production caller passing false is hydration. The lint path keeps the notice.

#### Risk-bearing values: enumerate, rank, derive

Every frontmatter risk answer is `no`. The enumeration is over the delivered diff a45142e6fcbd against its parent 1db3085ddbdc (production and test literals):

- `hydrateRatioBudget = 20.0` @ statusgen/hydrate_budget_test.go:30
- `hydrateRealTreeBudget = 100.0` @ statusgen/hydrate_budget_test.go:31
- `hydrateRuns = 3` @ statusgen/hydrate_budget_test.go:32
- `hydrateSynthRuns = 9` @ statusgen/hydrate_budget_test.go:33
- history-query bound `m.historyQueries != 0` @ statusgen/hydrate_budget_test.go:159
- parse bound `m.parses > int64(m.briefs)` @ statusgen/hydrate_budget_test.go:162
- `hydrateCorpus = hydrateShape{streams: 4, briefsPerStream: 8, merges: 24}` @ statusgen/hydrate_budget_test.go:171
- `"real-shape":{"streams":4,"briefsPerStream":8,"merges":24}` @ statusgen/testdata/perfworkload/sizes.json:1
- `checkBriefFilesMode(streams, allStreams, true)` @ statusgen/brieffile.go:1614
- `var briefHistoryNoticesInHydration bool` (zero value false) @ statusgen/brieffile.go:1621

Ranking: nothing here is irreversible. Every value is a test bound, a corpus shape or a mode argument, fixable by edit and release. The two ratio budgets rank first, because they are the delivered substitute for the brief's pinned 10x bound. The production mode arguments rank next, because a wrong value would either restore the cost (true in hydration) or drop the lint notice (false in checkBriefFiles). The run counts and corpus shape are reversible knobs.

- RISK-VALUE: NAMED, NOT DERIVED — hydrateRatioBudget = 20.0 @ statusgen/hydrate_budget_test.go:30 — the brief's Verify row 1 pins 10x and its ground rules say "Do not weaken the budget to fit". 20.0 is derived only from the fixed code's own measured floor (10.3x to 12.6x), which is fitting the bound to the fix. No recorded human acceptance of a changed bound exists to derive it from.
- RISK-VALUE: NAMED, NOT DERIVED — hydrateRealTreeBudget = 100.0 @ statusgen/hydrate_budget_test.go:31 — Verify row 3 requires "the same budget", 10x. 100.0 sits above the observed 30x to 32x. It is chosen to stay under the roughly 730x the removed cost produced, not derived from the brief's bound.
- RISK-VALUE: DERIVED — briefHistoryNoticesInHydration = false (zero value) @ statusgen/brieffile.go:1621, with `checkBriefFilesMode(streams, allStreams, true)` @ statusgen/brieffile.go:1614 — hydration discards every problem and notice that checkBriefFiles returns. It is called only for the frontmatter side effect, so the history-backed notice has no reader there and false is correct. Lint and STATUS keep true, so no notice disappears from a reported surface (the ground rule "No verdict changes"). The only write of true is the plant test, at statusgen/hydrate_budget_test.go:191.
- RISK-VALUE: DERIVED — history-query bound 0 @ statusgen/hydrate_budget_test.go:159 and parse bound one per brief @ statusgen/hydrate_budget_test.go:162 — once hydration requests no notices, any history query during hydration is the removed cost returning. The brief asks that countable work be guarded at most once per brief.

#### Attempts

There was one attempt in this dispatch, 14:31:42Z to 14:46:38Z, 6 rows run: the container bracket for rows 1, 2 and 4, then the host run for rows 3, 5 and 6. The row 4 and row 6 diagnostics and the supplemental probe re-ran no admitted row for credit.

**VERIFY: FAIL** — rows 1 and 3 fail their Expect. The delivered budget is 20x (synthetic) and 100x (real tree), where the rows pin 10x, and the observed ratios are 13.6x and 32.1x. Rows 2 and 5 pass. Rows 4 and 6 could not run (environment: no git directory or `SG_OLD_BIN` in the container lane; lint without operator configuration or forge authority). The deviation was declared in the PR's Desk-decided block. A merge is not a recorded acceptance transition for this Verify table, so closing needs either a reviewed Verify-row amendment with recorded human acceptance of the 20x/100x bounds, or further work that brings hydration under 10x.

### Non-implementer re-verify, 2026-11-19: claude-opus-5-5, strong

Admitted source is merged main 37483b76bfad14f33b00940feb4115b6ea1340ec, dispatcher attestation [#7139](https://github.com/medici-finance/assay/issues/7139). This pass re-runs the table after the follow-up delivery for the 2026-11-18 FAIL above: commit 40097b090b99db915353d22054da6c5f43f23f07 ("restore the 10x hydration budget on both rows", issue [#6900](https://github.com/medici-finance/assay/issues/6900)), merged by the two-parent merge ea87dfee86 of [PR #6975](https://github.com/medici-finance/assay/pull/6975). It sets both ratio budgets back to 10.0, reads and parses brief files concurrently ahead of the walk (parseBriefFilesAhead), stamps cold reads by descriptor (readFileMemo) and lists each stream directory once for placeholders. The runner is not the implementer (both deliveries were authored by the worker App). `deskpathguard rederive` reports 6 rows, all from base 37483b76bfad, 0 author-added: the Verify table is unchanged and still pins 10x. Every frontmatter risk answer is `no`, so no row carries a fail-first obligation.

#### Container execution witness (closed bracket)

These are the closed witness file's bytes as the bracket steps wrote them. Host open at 03:44:44Z, container rows 1, 2 and 4 from 03:45:43Z to 03:46:58Z, host close at 03:47:16Z, run from the home with no edit to it in between. `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudget$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudget " "$check_output")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 37483b76bfad (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudgetPlant$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudgetPlant " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:b904faaf6dc6 | 2026-11-19 | assay-verifier-app[bot] @ 37483b76bfad (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd statusgen && GOWORK=off go test -count=1 ./...)` | fail exit=1 sandbox=container-netns | sha256:9417e3c306c4 | 2026-11-19 | assay-verifier-app[bot] @ 37483b76bfad (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9500b451d49414e1d333626b4de422d0a44235018580c80a02f37c4ac5948446
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7139 run=6fb5d796fd0a643cee4cdabf302f71b2dccd116e164ff74aa515ce87a1799e0d source=37483b76bfad14f33b00940feb4115b6ea1340ec brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6fb5d796fd0a643cee4cdabf302f71b2dccd116e164ff74aa515ce87a1799e0d source=37483b76bfad14f33b00940feb4115b6ea1340ec tree=sha256:9500b451d49414e1d333626b4de422d0a44235018580c80a02f37c4ac5948446 witness=sha256:7795c02eea96f4e327483a3fb032c895f5730c59b2b9bd9a8332809661a46ab5 opened=2026-11-19T03:44:44Z closed=2026-11-19T03:47:16Z before=receipt after=check-verifier

#### Host rows 3, 5 and 6 (verifyrun, after the bracket closed)

Rows 3, 5 and 6 are not `check:ci`, so they ran on the darwin host from 03:50:56Z to 03:51:02Z. The two selections are disjoint and together cover all six rows.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 3 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && ASSAY_HYDRATE_TREE="$(cd .. && pwd)" GOWORK=off go test -count=1 -v -run "^TestHydrateRealTree$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateRealTree " "$check_output")` | pass exit=0 | sha256:f4a026ab925d | 2026-11-19 | assay-verifier-app[bot] @ 37483b76bfad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `grep -n -F -e "dominant:" -e "commit:" statusgen/bench/hydration-profile.md` | pass exit=0 | sha256:f83e1f0906e1 | 2026-11-19 | assay-verifier-app[bot] @ 37483b76bfad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-44" .) && "${TMPDIR:-/tmp}/sg-44" --root . --lint` | fail exit=5 | sha256:c228ac1e441c | 2026-11-19 | assay-verifier-app[bot] @ 37483b76bfad (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7139 run=6fb5d796fd0a643cee4cdabf302f71b2dccd116e164ff74aa515ce87a1799e0d source=37483b76bfad14f33b00940feb4115b6ea1340ec brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong

#### Execution envelope

Darwin has no host network-namespace lane, so rows 1, 2 and 4 ran in the installed v1.0.88 runner image ghcr.io/medici-finance/verify-runner:v1.0.88@sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc (linux/arm64, Go 1.27.4, 6 CPUs, already present, not pulled). The container ran with `--network none --read-only --cap-drop ALL`, a writable tmpfs at /tmp (with `HOME` and `GOCACHE` under it), the admitted home mounted at /work, the receipt mounted read-only, and the flags the open step printed: the module cache built by `--open-bracket --module-cache` mounted read-only at /go/pkg/mod, `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`. The host rows used the declared verifier Git environment (every `GIT_*` variable unset, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_COUNT=0`, `GIT_TERMINAL_PROMPT=0`), `KUBECONFIG=/dev/null`, `TMPDIR` outside the home, no forge token, and statusgen v1.0.88 as installed. No locally built statusgen ran an admitted row. Rows 1 to 3 send verbose output to a temporary file and print only the grep'd PASS line, so their recorded output hashes cover only that line; row 1's hash is the empty-output hash.

#### Observed per row

- Row 1, FAIL. The admitted container witness exited 1 with no PASS line. A diagnostic re-run of the same test three times in the same image, mounts and flags (03:47:27Z onward, no acceptance credit) failed all three times on the ratio alone:
  - `hydrate_budget_test.go:181: hydration budget: ratio: hydrated 791.375µs is 10.6x bare 74.916µs, budget 10x`
  - `hydrate_budget_test.go:181: hydration budget: ratio: hydrated 784.418µs is 11.2x bare 69.792µs, budget 10x`
  - `hydrate_budget_test.go:181: hydration budget: ratio: hydrated 882.417µs is 11.9x bare 74.375µs, budget 10x`

  The count clause holds in every run (history queries 0, parses 32 for 32 briefs). The 10x clause does not hold in the admitted lane. The fix's gain comes from reading files concurrently with `GOMAXPROCS` workers; the implementer's profile (statusgen/bench/hydration-profile.md, second pass) measured it on a 16-CPU host and records that fewer workers give much higher ratios. On this 6-CPU linux container, with the synthetic corpus on tmpfs, the ratio sits at 10.6x to 11.9x. The same test passes on the darwin host (supplemental probe below), so the row's outcome depends on the host, and on a smaller runner the delivered budget fails.
- Row 2, PASS. Exit 0 with the PASS line. `TestHydrateBudgetPlant` turns on the hook `briefHistoryNoticesInHydration` (statusgen/brieffile.go:1682; set only at statusgen/hydrate_budget_test.go:190) on the committed fixture under statusgen/testdata/hydrate-plant/ and requires the failure to contain both `count: ` with `git history queries` and `ratio: `.
- Row 3, PASS. Exit 0 with the PASS line; the test ran (it skips only when `ASSAY_HYDRATE_TREE` is empty, and the row sets it). The test logs both wall times; the supplemental probe below shows 6.2x on this tree, under the 10x budget.
- Row 4, could-not-run (environment). The container run exited 1. A diagnostic re-run of the same command in the same image, mounts and flags (to 03:50:41Z, no acceptance credit) shows the same leaf failures as the 2026-11-18 pass and no others:
  - TestPushcredHeaderInstrument/global, TestPushcredHeaderCleared/bash/global, TestPushcredHeaderCleared/sh/global and TestReconcileJobIgnoresRunnerResidue fail with `fatal: gitfile does not point to a valid repository: /work/.git`: the home is a linked worktree whose git directory is not mounted in the lane.
  - statusgen/internal/gitlaunch TestGitCeilingOnlyDown fails with `could-not-check prior ratchet revision: exit status 128`, the same missing git directory.
  - TestWitnessSkewOldReader and TestWitnessV1Unchanged fail with `SG_OLD_BIN is unset`, a previous-release binary the network-off lane cannot fetch.

  None of these lives in a file either delivery touched. TestFlowQueue, TestEvaluationLibraryCLIParity, TestRunGateScoresHydratesFrontmatter, the TestDispatchView* tests and TestHydrateBudget are not among the failures, and 12 other statusgen packages reported `ok`. Row 4's obligation is unobserved, not failed. The missing capability is unchanged: an admitted lane that mounts the home's git directory and supplies `SG_OLD_BIN` offline.
- Row 5, PASS. Both lines printed: `commit: 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68` (line 3) and the `dominant:` line (line 7) naming newestFailFix, waitingBriefNotice, checkBriefFiles and loadHydratedStreams. At that commit, an ancestor of this source: `func newestFailFix` at statusgen/stalefail.go:79, `func waitingBriefNotice` at statusgen/stalefail.go:221 (the line labels it with brieffile.go, its call site), `func checkBriefFiles` at statusgen/brieffile.go:1613, `func loadHydratedStreams` at statusgen/load.go:366. At this source the diff changes each or its caller: newestFailFix counts `staleFailHistoryQueries.Add(1)` (statusgen/stalefail.go:80), the waitingBriefNotice call is gated `if historyNotices` (statusgen/brieffile.go:2119), checkBriefFiles is `return checkBriefFilesMode(streams, allStreams, true)` (statusgen/brieffile.go:1675), and loadHydratedStreams calls `checkBriefFilesMode(streams, streams, briefHistoryNoticesInHydration)` (statusgen/load.go:377). The dereference holds.
- Row 6, could-not-run (instrument configuration). The witness exited 5. The row runs with no operator roster in its environment; the same binary with an empty HOME exits 5 with `LINT: REFUSED configuration; trust-dependent checks could-not-check`. With the cell's roster (diagnostic, no acceptance credit) it exits 1 with `LINT: FAIL 3 problem(s)`, all `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, for desk-tools/37, desktools-v2/65 and forge-neutral/54. No PROBLEM names this brief or a delivered file. The obligation is unobserved here, not failed by this delivery.

#### Supplemental probe (no acceptance credit)

Date 2026-11-19; Runner assay-verifier-app[bot] @ 37483b76bfad. On the darwin host after the admitted runs, 03:51:10Z to 03:52:12Z, load average about 7 to 11: `ASSAY_HYDRATE_TREE=<this home> GOWORK=off go test -count=1 -v -run '^(TestHydrateBudget|TestHydrateRealTree)$' .`, exit 0. Logged lines:

- `hydrate_budget_test.go:176: 32 briefs: bare 358.334µs, hydrated 1.845042ms (5.1x), history queries 0, parses 32`
- `hydrate_budget_test.go:218: … 642 briefs, bare 5.268834ms, hydrated 32.928542ms (6.2x), history queries 0, parses 642`

On this host both ratios are under 10x, and they agree with the implementer's recorded 4.9x to 7.3x and 7.2x to 8.2x. The admitted lane for row 1 is the container, where the same test exceeds 10x.

#### Risk-bearing values: enumerate, rank, derive

Every frontmatter risk answer is `no`. Enumeration is over both deliveries (a45142e6fcbd against 1db3085ddbdc, and 40097b090b against 9c845402c8c0), production and test literals, at this source:

- `hydrateRatioBudget = 10.0` @ statusgen/hydrate_budget_test.go:29
- `hydrateRealTreeBudget = 10.0` @ statusgen/hydrate_budget_test.go:30
- `hydrateRuns = 9` @ statusgen/hydrate_budget_test.go:31
- `hydrateSynthRuns = 9` @ statusgen/hydrate_budget_test.go:32
- history-query bound `m.historyQueries != 0` @ statusgen/hydrate_budget_test.go:158
- parse bound `m.parses > int64(m.briefs)` @ statusgen/hydrate_budget_test.go:161
- `hydrateCorpus = hydrateShape{streams: 4, briefsPerStream: 8, merges: 24}` @ statusgen/hydrate_budget_test.go:170
- worker count `min(runtime.GOMAXPROCS(0), len(unique))` @ statusgen/brieffile.go:589
- `checkBriefFilesMode(streams, allStreams, true)` @ statusgen/brieffile.go:1675
- `var briefHistoryNoticesInHydration bool` (zero value false) @ statusgen/brieffile.go:1682
- read buffer `size := 512` @ statusgen/readmemo.go:197 (os.ReadFile's own starting size)
- placeholder globs `"issue-*.md", "*-issue-*.md"` @ statusgen/placeholder.go:215 (unchanged patterns, now matched against one listing)

Ranking: nothing is irreversible; every value is fixable by edit and release. The two ratio budgets and the worker count rank first, because together they decide whether the brief's 10x holds where the row runs. The production mode arguments rank next (a wrong value restores the cost or drops the lint notice). Run counts, corpus shape, buffer size and glob patterns are reversible knobs.

- RISK-VALUE: DERIVED — hydrateRatioBudget = 10.0 @ statusgen/hydrate_budget_test.go:29 — it is the bound the brief pins (Task 4 and Verify row 1: hydrated at most 10 times bare). The value is right; the implementation does not meet it in the admitted lane (row 1).
- RISK-VALUE: DERIVED — hydrateRealTreeBudget = 10.0 @ statusgen/hydrate_budget_test.go:30 — Verify row 3 requires "the same budget" as row 1.
- RISK-VALUE: NAMED, NOT DERIVED — worker count min(runtime.GOMAXPROCS(0), len(unique)) @ statusgen/brieffile.go:589 — the 10x result depends on it, and nothing derives that the bound holds at the core counts the row runs on. The implementer's own profile records 28x to 32x with one worker and 11x to 16x with four on the real tree, and this lane (6 CPUs) gives 10.6x to 11.9x on the synthetic corpus. A derivation would need the floor ratio as a function of available CPUs, which the delivery does not supply.
- RISK-VALUE: DERIVED — briefHistoryNoticesInHydration = false (zero value) @ statusgen/brieffile.go:1682, with checkBriefFilesMode(streams, allStreams, true) @ statusgen/brieffile.go:1675 — hydration discards checkBriefFiles' problems and notices and is called only for the frontmatter side effect, so the history-backed notice has no reader there; lint and STATUS keep true, so no reported notice disappears. The only write of true is the plant test (statusgen/hydrate_budget_test.go:190).
- RISK-VALUE: DERIVED — history-query bound 0 @ statusgen/hydrate_budget_test.go:158 and parse bound one per brief @ statusgen/hydrate_budget_test.go:161 — with notices off, any history query in hydration is the removed cost returning, and the brief asks that countable work be guarded at most once per brief. parseBriefFilesAhead dedupes paths, so the count is unchanged by the concurrency.

#### Attempts

One attempt in this dispatch, 2026-11-19T03:44:26Z to 2026-11-19T03:51:02Z, 6 rows run: the container bracket for rows 1, 2 and 4, then the host run for rows 3, 5 and 6. The row 1, 4 and 6 diagnostics and the supplemental probe re-ran no admitted row for credit. `statusgen verifyrun --bracket-digest --credit --source 37483b76bfad…` on the closed witness file reported `credit=could-not-check` because that file is outside a git work tree; credit was not established by this runner. `statusgen verifyrun --check` on the brief reads 3 pass, 3 fail, 0 could-not-run of 6 rows, which counts the row 4 and row 6 witness exits as failures; the per-row accounting above records why those two are unobserved rather than failed.

**VERIFY: FAIL** — row 1 fails in its admitted lane: TestHydrateBudget exits 1 on the ratio (10.6x to 11.9x against the 10x budget, count clause holding) in the 6-CPU network-off runner container, though it passes on a 16-CPU darwin host. Rows 2, 3 and 5 pass. Rows 4 and 6 could not run, for the same environment and configuration reasons as the 2026-11-18 pass (no git directory or `SG_OLD_BIN` in the container lane; lint without operator configuration or forge authority). The follow-up delivery restored the 10x constants but the concurrency-based fix does not hold them on a smaller runner.

### Non-implementer re-verify, 2026-11-25: claude-opus-5-5, strong

Admitted source is merged main 77ff0f2222a28df926c38ad30fea4a368173712e, dispatcher attestation [#7730](https://github.com/medici-finance/assay/issues/7730). This pass re-runs the table after the 2026-11-19 FAIL above, at a later main. Since that pass's source 37483b76bf, three commits touch hydration-path files. Commit ece9208443 adds a `HandoffOpened` field read in parsePlaceholderFile (statusgen/placeholder.go:382), and 9cfb77d0d3 adds only a comment to statusgen/brieffile.go. The cost-bearing change is commit 03fd36c89e ("lint brief file declarations during authoring"), which also adds the `bf.bodyLineOffset` line count in parseBriefFileBytes (statusgen/brieffile.go:1194). It renames the mode argument of checkBriefFilesMode to includeCostlyNotices, and it also gates the new declaredFilesNotices call behind that argument, so hydration still skips the history-backed notice and now skips the declaration notice too. The runner is not the implementer. Every frontmatter risk answer is `no`, so no row carries a fail-first obligation. The host rows ran first and the container bracket last.

#### Host rows 3, 5 and 6 (verifyrun, before the bracket opened)

Rows 3, 5 and 6 are not `check:ci`, so they ran on the darwin host from 06:48:38Z to 06:48:45Z, before the bracket opened. The host selection and the container selection below are disjoint, and together they cover all six rows.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 3 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && ASSAY_HYDRATE_TREE="$(cd .. && pwd)" GOWORK=off go test -count=1 -v -run "^TestHydrateRealTree$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateRealTree " "$check_output")` | pass exit=0 | sha256:33db35d67e47 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `grep -n -F -e "dominant:" -e "commit:" statusgen/bench/hydration-profile.md` | pass exit=0 | sha256:f83e1f0906e1 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-44" .) && "${TMPDIR:-/tmp}/sg-44" --root . --lint` | fail exit=5 | sha256:c97a0ebdbe13 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7730 run=1b7b6b29b214823c49952a663d801af0a5dd3b22470a6acccb2979c14a9f7120 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong

#### Container execution witness (closed bracket)

These are the bytes of the closed witness file as the bracket steps wrote them. The host open ran at 06:51:00Z, container rows 1, 2 and 4 ran from 06:55:47Z to 07:06:19Z, and the host close ran at 07:06:53Z. All three steps ran from the home with no edit to it in between. On the closed file, `statusgen verifyrun --bracket-digest` reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudget$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudget " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:163579a2bf59 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudgetPlant$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudgetPlant " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:32bd5485c6b1 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd statusgen && GOWORK=off go test -count=1 ./...)` | could-not-run exit=- sandbox=container-netns — timed out after 10m0s — no verdict was produced | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:b796c606581d958d9242d00b1c26d46f168776a4aa8ce44da633fc85f2c9a14c
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7730 run=1b7b6b29b214823c49952a663d801af0a5dd3b22470a6acccb2979c14a9f7120 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1b7b6b29b214823c49952a663d801af0a5dd3b22470a6acccb2979c14a9f7120 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:b796c606581d958d9242d00b1c26d46f168776a4aa8ce44da633fc85f2c9a14c witness=sha256:06fe7422e9465f5ce564a59dbf4d527ba89af0e134c94caf69d017517ae376bf opened=2026-11-25T06:51:00Z closed=2026-11-25T07:06:53Z before=receipt after=check-verifier

#### Execution envelope

Darwin has no host network-namespace lane, so rows 1, 2 and 4 ran in the pinned v1.0.94 runner image ghcr.io/medici-finance/verify-runner@sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a. It was launched by digest only, with no platform flag, and the container saw 6 CPUs. The container flags were `--network none --read-only --cap-drop ALL` and a writable tmpfs at /tmp, with `HOME` and `GOCACHE` under it. The admitted home was mounted at /work and the receipt read-only. The container also got the flags the open step printed: the module cache built by `--open-bracket --module-cache`, mounted read-only at /go/pkg/mod, the roster copy, mounted read-only, and `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.

The host rows ran with the declared verifier Git environment: every `GIT_*` variable unset, plus `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_COUNT=0` and `GIT_TERMINAL_PROMPT=0`. They also had `KUBECONFIG=/dev/null`, no forge token, and statusgen v1.0.94 as installed. No locally built statusgen ran an admitted row.

Rows 1 to 3 send verbose output to a temporary file and print only the grep'd PASS line, so their recorded output hashes cover only that line.

#### Observed per row

- **Row 1, PASS.** The admitted container witness exited 0 with the PASS line. The pass is not stable in this lane. Three diagnostic runs of the same test, in the same image with the same mounts and flags, followed the bracket from 07:07:12Z (no acceptance credit). One passed and two failed on the ratio alone:
  - `hydrate_budget_test.go:176: 32 briefs: bare 85.626µs, hydrated 674.879µs (7.9x), history queries 0, parses 32`, which passed.
  - `hydrate_budget_test.go:181: hydration budget: ratio: hydrated 1.008464ms is 11.4x bare 88.793µs, budget 10x`
  - `hydrate_budget_test.go:181: hydration budget: ratio: hydrated 1.001922ms is 11.4x bare 88.167µs, budget 10x`

  The count clause held in every run: 0 history queries, and 32 parses for 32 briefs. The row is credited on its admitted witness. The 6-CPU result still sits on both sides of 10x, as the 2026-11-19 pass found (10.6x to 11.9x), so the core-count dependence recorded on [#6900](https://github.com/medici-finance/assay/issues/6900) still applies. A later run in this lane can fail this row.
- **Row 2, PASS.** Exit 0 with the PASS line. `TestHydrateBudgetPlant` sets the hook `briefHistoryNoticesInHydration` to true on the committed fixture under statusgen/testdata/hydrate-plant/. The hook is declared at statusgen/brieffile.go:1690 and set only at statusgen/hydrate_budget_test.go:190. The test requires the budget failure to name both the count and the ratio.
- **Row 3, PASS.** Exit 0 with the PASS line. The test ran rather than skipping: it skips only when `ASSAY_HYDRATE_TREE` is empty, and the row sets it. It logs both wall times. The supplemental probe below shows 7.9x on this tree, under the 10x budget.
- **Row 4, could-not-run (statusgen test deadlock, [#7771](https://github.com/medici-finance/assay/issues/7771)).** The container witness records `timed out after 10m0s — no verdict was produced`. A diagnostic run of the same command followed the bracket, in the same image with the same mounts and flags but the home mounted read-only and `-timeout 60m` (07:07:31Z to 07:29:06Z, no acceptance credit). The statusgen package used 4 seconds of CPU in 21 minutes, so it was blocked, not slow. A SIGQUIT goroutine dump names the blocked test:
  - TestFlipVerdictsOncePerRun, subtest "run evaluates the hold once" (statusgen/boardhonestyflip_test.go:366). It calls `run(root, "lint", …)` inside captureStdout (statusgen/alarms_test.go:217), which redirects stdout to a bare os.Pipe and reads it only after the function returns.
  - The lint writer was parked in a pipe write at renderNoticeText (statusgen/notice_report.go:519). The fixture's lint output overran the pipe buffer, and nothing drains the pipe until the write returns.
  - This is the same bare-pipe deadlock class that [#6584](https://github.com/medici-finance/assay/issues/6584) records for the desk-tools tests; [#7771](https://github.com/medici-finance/assay/issues/7771) tracks this statusgen case. None of these files was touched by either delivery, or changed since the 2026-11-19 source.

  The same diagnostic also shows `TestGitCeilingOnlyDown` failing in statusgen/internal/gitlaunch with `could-not-check prior ratchet revision: exit status 128`. As on 2026-11-19, the home's git directory is not mounted in the lane. Twelve other statusgen packages reported `ok`. Tests after the blocked one never ran. Those include the `SG_OLD_BIN` and pushcred tests that failed for environment reasons on 2026-11-19, which are still open as [#7662](https://github.com/medici-finance/assay/issues/7662) and [#6998](https://github.com/medici-finance/assay/issues/6998).

  Row 4's obligation is unobserved; this pass did not see it fail. The blocker is the statusgen captureStdout deadlock, tracked on [#7771](https://github.com/medici-finance/assay/issues/7771): a code defect in a statusgen test helper, outside both deliveries, for a worker to fix. [#7297](https://github.com/medici-finance/assay/issues/7297), the open timeout issue, attributes such timeouts to load and stays a secondary reference.
- **Row 5, PASS.** Both lines printed: `commit: 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68` and the `dominant:` line, which names newestFailFix, waitingBriefNotice, checkBriefFiles and loadHydratedStreams. At that commit, an ancestor of this source, each function exists:
  - `func newestFailFix` at statusgen/stalefail.go:79
  - `func waitingBriefNotice` at statusgen/stalefail.go:221
  - `func checkBriefFiles` at statusgen/brieffile.go:1613
  - `func loadHydratedStreams` at statusgen/load.go:366

  At this source the diff changes each function or its caller:
  - newestFailFix counts `staleFailHistoryQueries.Add(1)` (statusgen/stalefail.go:80).
  - The waitingBriefNotice call is gated by `if includeCostlyNotices` (statusgen/brieffile.go:2136).
  - checkBriefFiles is `return checkBriefFilesMode(streams, allStreams, true)` (statusgen/brieffile.go:1683).
  - loadHydratedStreams calls `checkBriefFilesMode(streams, streams, briefHistoryNoticesInHydration)` (statusgen/load.go:377).

  The dereference holds.
- **Row 6, could-not-run (instrument configuration).** The witness exited 5. The row runs with no operator roster in its environment. Two diagnostic runs of the same command (no acceptance credit) show why:
  - With an empty HOME it exits 5 with `LINT: REFUSED configuration; trust-dependent checks could-not-check`.
  - With the cell's roster it exits 1 with `LINT: FAIL 3 problem(s)`. All three PROBLEMs read `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, for desk-tools/37, desktools-v2/65 and forge-neutral/54.

  No PROBLEM names this brief or a delivered file; this brief draws only NOTICEs. The obligation went unobserved here; this delivery did not fail it. The open lint blocker is [#4823](https://github.com/medici-finance/assay/issues/4823).

#### Supplemental probe (no acceptance credit)

Date 2026-11-25; Runner assay-verifier-app[bot] @ 77ff0f2222a2. On the darwin host after the host rows, `ASSAY_HYDRATE_TREE=<this home> GOWORK=off go test -count=1 -v -run '^(TestHydrateBudget|TestHydrateRealTree)$' .` exited 0 with these logged lines:

- `hydrate_budget_test.go:176: 32 briefs: bare 295.5µs, hydrated 1.687166ms (5.7x), history queries 0, parses 32`
- `hydrate_budget_test.go:218: … 645 briefs, bare 4.9065ms, hydrated 38.806375ms (7.9x), history queries 0, parses 645`

#### Risk-bearing values: enumerate, rank, derive

Every frontmatter risk answer is `no`. The enumeration covers both deliveries plus the later hydration-path changes 03fd36c89e and ece9208443; neither adds a risk-bearing value beyond those below, and 9cfb77d0d3 adds only a comment. It includes production and test literals, cited at this source:

- `hydrateRatioBudget = 10.0` @ statusgen/hydrate_budget_test.go:29
- `hydrateRealTreeBudget = 10.0` @ statusgen/hydrate_budget_test.go:30
- `hydrateRuns = 9` @ statusgen/hydrate_budget_test.go:31
- `hydrateSynthRuns = 9` @ statusgen/hydrate_budget_test.go:32
- history-query bound `m.historyQueries != 0` @ statusgen/hydrate_budget_test.go:158
- parse bound `m.parses > int64(m.briefs)` @ statusgen/hydrate_budget_test.go:161
- `hydrateCorpus = hydrateShape{streams: 4, briefsPerStream: 8, merges: 24}` @ statusgen/hydrate_budget_test.go:170
- worker count `min(runtime.GOMAXPROCS(0), len(unique))` @ statusgen/brieffile.go:590
- `checkBriefFilesMode(streams, allStreams, true)` @ statusgen/brieffile.go:1683
- `var briefHistoryNoticesInHydration bool` (zero value false) @ statusgen/brieffile.go:1690, which gates `if includeCostlyNotices` @ statusgen/brieffile.go:1780 and @ statusgen/brieffile.go:2136
- read buffer `size := 512` @ statusgen/readmemo.go:197
- placeholder globs `"issue-*.md", "*-issue-*.md"` @ statusgen/placeholder.go:216 and :232

Nothing here is irreversible: an edit and a release fix any of these values. Ranking:
1. The two ratio budgets and the worker count. Together they decide whether the brief's 10x holds where the row runs.
2. The production mode arguments. A wrong value restores the cost or drops a lint notice.
3. Run counts, corpus shape, buffer size and globs. These are reversible knobs.

- RISK-VALUE: DERIVED — hydrateRatioBudget = 10.0 @ statusgen/hydrate_budget_test.go:29 — it is the bound the brief pins: Task 4 and Verify row 1 say hydrated is at most 10 times bare.
- RISK-VALUE: DERIVED — hydrateRealTreeBudget = 10.0 @ statusgen/hydrate_budget_test.go:30 — Verify row 3 requires "the same budget" as row 1.
- RISK-VALUE: NAMED, NOT DERIVED — worker count min(runtime.GOMAXPROCS(0), len(unique)) @ statusgen/brieffile.go:590 — the 10x result depends on it, and nothing shows the bound holds at the core counts the row runs on. At 6 CPUs in this lane the synthetic corpus gave 7.9x once and 11.4x twice. Deriving the bound would need the floor ratio as a function of available CPUs, and the delivery does not supply it.
- RISK-VALUE: DERIVED — briefHistoryNoticesInHydration = false (zero value) @ statusgen/brieffile.go:1690, with checkBriefFilesMode(streams, allStreams, true) @ statusgen/brieffile.go:1683 — hydration discards checkBriefFiles' problems and notices and calls it only for the frontmatter side effect. So the two notices gated by includeCostlyNotices (the history-backed waiting notice and the declaration notice) have no reader there. Lint and STATUS pass true, so no reported notice disappears.
- RISK-VALUE: DERIVED — history-query bound 0 @ statusgen/hydrate_budget_test.go:158 and parse bound one per brief @ statusgen/hydrate_budget_test.go:161 — with notices off, any history query during hydration is the removed cost returning, and the brief asks that countable work happen at most once per brief.

#### Attempts

This dispatch made two attempts, in order:
1. Host run of rows 3, 5 and 6, from 2026-11-25T06:48:38Z to 2026-11-25T06:48:45Z, 3 rows run.
2. Container bracket for rows 1, 2 and 4, from 2026-11-25T06:50:47Z (the open step) to 2026-11-25T07:06:53Z (the close step), 3 rows run.

Attempt 1 (host rows 3, 5 and 6) ran outside any bracket and is recorded as uncredited, credit-unchecked. Attempt 2 (the closed bracket) is recorded as credited. Before landing, this runner established no credit for its witness. On the brief as landed, `statusgen verifyrun --bracket-digest --witness <brief> --credit --source 77ff0f2222a28df926c38ad30fea4a368173712e` prints `bracket=L360 … witness=sha256:06fe7422e946… verdict=match … credit=credited` for this pass's bracket; the two earlier brackets read not-credited because their attestations name other sources. The diagnostics for rows 1, 4 and 6 and the supplemental probe re-ran no admitted row for credit.

`statusgen verifyrun --check` on the brief reads 4 pass, 1 fail and 1 could-not-run of 6 rows. It counts row 6's exit-5 witness as a failure, and the per-row accounting above says why that row was unobserved rather than failed. On the brief, `--bracket-digest` reports `verdict=match` for this pass's witness (sha256:06fe7422e946).

**VERIFY: BLOCKED** — rows 1, 2, 3 and 5 pass on their admitted witnesses. Two rows could not run, and no obligation failed:
- Row 4: the full statusgen suite hit verifyrun's 10-minute limit in the 6-CPU network-off container, because a statusgen test deadlocks on a bare pipe ([#7771](https://github.com/medici-finance/assay/issues/7771); the load-attributed timeout issue is [#7297](https://github.com/medici-finance/assay/issues/7297)).
- Row 6: lint has no operator configuration or forge authority in the row's environment ([#4823](https://github.com/medici-finance/assay/issues/4823)).

Row 1 passed this time, but diagnostic runs straddle the 10x bound in the same lane (7.9x, 11.4x, 11.4x), so the core-count risk on [#6900](https://github.com/medici-finance/assay/issues/6900) stands.
### Non-implementer re-verify, 2026-12-14: claude-opus-5-5, strong

Admitted source is merged main af683a2dfcd041f36b9a0a210cb3e69009bdc867, dispatcher attestation [#8852](https://github.com/medici-finance/assay/issues/8852). This pass re-runs the table after the 2026-11-25 BLOCKED above. The deliveries are unchanged: [PR #6575](https://github.com/medici-finance/assay/pull/6575) (merge 05995daf1da1c307c39b23af41bbe77ffa1611b2) and [PR #6975](https://github.com/medici-finance/assay/pull/6975) (merge ea87dfee864959669a7cb3e09ba7b4f71ea47f97), both written by the worker App. Since the 2026-11-25 source 77ff0f2222, the hydration-path files changed only by additions that carry no budget value: a handoffs parse and duplicate-brief-ID check in statusgen/brieffile.go, a wider findings heading pattern and two text-parser splits in statusgen/load.go, and a git object memo reset in statusgen/readmemo.go. hydrate_budget_test.go, the plant fixture and the bench files are unchanged. Commit e6f1327c137470de51fe0885f1905517c8d689ee drains the test capture pipes while the function runs, which fixes the row 4 deadlock recorded on [#7771](https://github.com/medici-finance/assay/issues/7771). `deskpathguard rederive` reports 6 rows, 0 author-added, base af683a2dfcd0. The runner is not the implementer. Every frontmatter risk answer is `no`, so no row carries a fail-first obligation. The host rows ran first and the container bracket last.

#### Host rows 3, 5 and 6 (verifyrun, before the bracket opened)

Rows 3, 5 and 6 are not `check:ci`, so they ran on the darwin host from 02:01:21Z to 02:01:36Z with `statusgen verifyrun --rows 3,5,6 --dry-run`, before the bracket opened. The host selection and the container selection below are disjoint, and together they cover all six rows.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 3 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && ASSAY_HYDRATE_TREE="$(cd .. && pwd)" GOWORK=off go test -count=1 -v -run "^TestHydrateRealTree$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateRealTree " "$check_output")` | pass exit=0 | sha256:094669abc14f | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 5 | `grep -n -F -e "dominant:" -e "commit:" statusgen/bench/hydration-profile.md` | pass exit=0 | sha256:f83e1f0906e1 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-44" .) && "${TMPDIR:-/tmp}/sg-44" --root . --lint` | fail exit=5 | sha256:23e973a6d2c7 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8852 run=be490ea7de46a79a75f524faa8ba928b059a743d298f0d8ee0f55ff113c00ea2 source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong

#### Container execution witness (closed bracket)

These are the bytes of the closed witness file as the bracket steps wrote them. The host open started at 02:07:10Z (receipt opened=02:08:01Z), the container run of rows 1, 2 and 4 ran from 02:19:53Z to 02:31:55Z, and the host close ran at 02:32:13Z. All three steps ran with no edit to the home in between. On the closed file, `statusgen verifyrun --bracket-digest` reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudget$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudget " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:c84de0965a22 | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudgetPlant$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudgetPlant " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:e7dc215a240a | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd statusgen && GOWORK=off go test -count=1 ./...)` | fail exit=1 sandbox=container-netns | sha256:56983150767b | 2026-12-14 | assay-verifier-app[bot] @ af683a2dfcd0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c
Container-Image: sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#8852 run=be490ea7de46a79a75f524faa8ba928b059a743d298f0d8ee0f55ff113c00ea2 source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=be490ea7de46a79a75f524faa8ba928b059a743d298f0d8ee0f55ff113c00ea2 source=af683a2dfcd041f36b9a0a210cb3e69009bdc867 tree=sha256:96ab83aeaba40a753bec7729c75b8ec5f6bd703cb2ea58a39f4338863c9a709c witness=sha256:79eb277d2b51d2067ab92f390a1bf685a467ae92c056f3a94a219ce91f538664 opened=2026-12-14T02:08:01Z closed=2026-12-14T02:32:13Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

#### Execution envelope

Darwin has no host network-namespace lane, so rows 1, 2 and 4 ran in the pinned v1.0.101 runner image ghcr.io/medici-finance/verify-runner@sha256:600a6ae0d9f4bf613099a962f732a39f3aea481941e12d8c04b0293cc282ba6b, launched by digest with no platform flag (native arm64). The container saw 6 CPUs and its statusgen reported v1.0.101.

- **Container flags.** `--network none --read-only --cap-drop ALL --tmpfs /tmp:exec`, with `HOME`, `GOCACHE` and `TMPDIR` under /tmp.
- **Mounts.** The home was mounted at its own path, and the receipt was mounted read-only.
- **Flags printed by the open step.** The container got every one:
  - the module cache from `--open-bracket --module-cache`, mounted read-only at /go/pkg/mod;
  - the `--roster-copy` file, mounted read-only;
  - the `--git-history` directory, mounted read-only at the gitdir that the home's .git file names;
  - `--user` set to the host user;
  - `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- **Timeout.** The container step passed `--timeout 30m` as the per-row limit, in place of the 10-minute default. The Verify commands are unchanged. The whole container step took 12 minutes.

The host rows ran with the declared verifier Git environment: every `GIT_*` variable unset, plus `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_COUNT=0` and `GIT_TERMINAL_PROMPT=0`. They also ran with `KUBECONFIG=/dev/null`, with no forge credential, and with statusgen v1.0.101 as installed. No locally built statusgen ran an admitted row.

Rows 1 to 3 send verbose output to a temporary file and print only the grep'd PASS line, so their recorded output hashes cover only that line.

#### Observed per row

- **Row 1, PASS.** The admitted container witness exited 0 with the PASS line. After the bracket, I ran the same test three more times as diagnostics: same image, mounts and flags, home read-only, 02:37:47Z to 02:38:14Z, no acceptance credit. All three passed, at 8.5x, 7.1x and 7.1x, each with 0 history queries and 32 parses for 32 briefs. Example line: `hydrate_budget_test.go:176: 32 briefs: bare 82.001µs, hydrated 583.964µs (7.1x), history queries 0, parses 32`. The 2026-11-25 diagnostics in this 6-CPU lane gave 7.9x, 11.4x and 11.4x; this pass saw no run above 10x.
- **Row 2, PASS.** Exit 0 with the PASS line. `TestHydrateBudgetPlant` sets the hook `briefHistoryNoticesInHydration` to true on the committed fixture under statusgen/testdata/hydrate-plant/. The hook is declared at statusgen/brieffile.go:1696 and set only at statusgen/hydrate_budget_test.go:190. The test requires the budget failure to name both the count and the ratio; the supplemental probe below shows the planted message.
- **Row 3, PASS.** Exit 0 with the PASS line. The test skips only when `ASSAY_HYDRATE_TREE` is empty, and the row sets it. It logs both wall times. The supplemental probe below shows 8.8x on this tree, under the 10x budget.
- **Row 4, could-not-run (the row environment lacks SG_OLD_BIN, [#7662](https://github.com/medici-finance/assay/issues/7662)).** The container witness exited 1.
  - **Diagnostic of the full command.** After the bracket I re-ran the same command with the same image, mounts and flags and the home read-only (02:32:24Z to 02:37:37Z, no acceptance credit). The statusgen package took 275 s. Every other statusgen package reported `ok`, including statusgen/internal/gitlaunch now that the git history is mounted.
  - **The only failures.** `--- FAIL: TestWitnessSkewOldReader` at statusgen/witnessv2_skew_test.go:103 and `--- FAIL: TestWitnessV1Unchanged` at statusgen/witnessv2_skew_test.go:209. Both print `SG_OLD_BIN is unset: point SG_OLD_BIN at the previous release binary (statusgen/fetch-baseline.sh fetches it; this test never skips)`. These tests need the prior release binary, which the admitted row environment drops ([#7662](https://github.com/medici-finance/assay/issues/7662)). Neither delivery touched either file.
  - **Named neighbours.** A second diagnostic ran them with `-v` (02:37:47Z). TestFlowQueue, TestEvaluationLibraryCLIParity, TestRunGateScoresHydratesFrontmatter, TestDispatchViewSurfacesTodoAndInProgressUnclaimed and TestDispatchViewHeldBackDecompositionAndDegraded all printed `--- PASS`.
  - **Result.** The deadlock that blocked this row on 2026-11-25 did not recur. The row's obligation is that every statusgen test passes. For the two skew tests it remains unobserved, and this pass did not see the delivery fail it.
- **Row 5, PASS.** Both lines printed: `commit: 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68` and the `dominant:` line, which names newestFailFix, waitingBriefNotice, checkBriefFiles and loadHydratedStreams. That commit is an ancestor of this source. The dereference holds:

  | Function | At 1db3085 | At this source |
  |---|---|---|
  | newestFailFix | `func newestFailFix` at statusgen/stalefail.go:79 | counts `staleFailHistoryQueries.Add(1)` at statusgen/stalefail.go:80 |
  | waitingBriefNotice | `func waitingBriefNotice` at statusgen/stalefail.go:221 | its call is gated by `if includeCostlyNotices` at statusgen/brieffile.go:2170 |
  | checkBriefFiles | `func checkBriefFiles` at statusgen/brieffile.go:1613 | is `return checkBriefFilesMode(streams, allStreams, true)` at statusgen/brieffile.go:1689 |
  | loadHydratedStreams | `func loadHydratedStreams` at statusgen/load.go:366 | calls `checkBriefFilesMode(streams, streams, briefHistoryNoticesInHydration)` at statusgen/load.go:391 |
- **Row 6, could-not-run (instrument configuration, [#4823](https://github.com/medici-finance/assay/issues/4823)).** The witness exited 5. Two diagnostic runs of the same build (no acceptance credit, 02:01:43Z to 02:06:55Z) show why:
  - With an empty HOME it exits 5 with `LINT: REFUSED configuration; trust-dependent checks could-not-check`.
  - With the cell's roster it exits 1 with `LINT: FAIL 6 problem(s)`. All six PROBLEMs read `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, for agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16.

  No PROBLEM names this brief or a delivered file. A whole-tree lint at this source needs operator configuration and forge authority, and the row command supplies neither. The obligation is therefore unobserved here, and this delivery did not fail it.

#### Supplemental probe (no acceptance credit)

Date 2026-12-14; Runner assay-verifier-app[bot] @ af683a2dfcd0. On the darwin host after the bracket closed, `ASSAY_HYDRATE_TREE=<this home> GOWORK=off go test -count=1 -v -run '^(TestHydrateRealTree|TestHydrateBudgetPlant)$' .` exited 0 with these logged lines:

- `hydrate_budget_test.go:194: planted: count: 32 git history queries during hydration (32 briefs), want 0; ratio: hydrated 485.308125ms is 445.4x bare 1.0895ms, budget 10x`
- `hydrate_budget_test.go:218: … 661 briefs, bare 4.279792ms, hydrated 37.451333ms (8.8x), history queries 0, parses 661`

#### Risk-bearing values: enumerate, rank, derive

Every frontmatter risk answer is `no`. The enumeration covers both deliveries plus the hydration-path changes since the 2026-11-25 source; those changes add no budget, bound or count. It lists production and test literals, cited at this source:

- `hydrateRatioBudget = 10.0` @ statusgen/hydrate_budget_test.go:29
- `hydrateRealTreeBudget = 10.0` @ statusgen/hydrate_budget_test.go:30
- `hydrateRuns = 9` @ statusgen/hydrate_budget_test.go:31
- `hydrateSynthRuns = 9` @ statusgen/hydrate_budget_test.go:32
- history-query bound `m.historyQueries != 0` @ statusgen/hydrate_budget_test.go:158
- parse bound `m.parses > int64(m.briefs)` @ statusgen/hydrate_budget_test.go:161
- `hydrateCorpus = hydrateShape{streams: 4, briefsPerStream: 8, merges: 24}` @ statusgen/hydrate_budget_test.go:170
- worker count `min(runtime.GOMAXPROCS(0), len(unique))` @ statusgen/brieffile.go:594
- `checkBriefFilesMode(streams, allStreams, true)` @ statusgen/brieffile.go:1689
- `var briefHistoryNoticesInHydration bool` (zero value false) @ statusgen/brieffile.go:1696, which gates `if includeCostlyNotices` @ statusgen/brieffile.go:1801 and @ statusgen/brieffile.go:2170
- read buffer `size := 512` @ statusgen/readmemo.go:199
- placeholder globs `"issue-*.md", "*-issue-*.md"` @ statusgen/placeholder.go:216 and :232

Nothing here is irreversible: an edit and a release fix any of these values. Ranking:
1. The two ratio budgets and the worker count. Together they decide whether the brief's 10x holds where the row runs.
2. The production mode arguments. A wrong value restores the cost or drops a lint notice.
3. Run counts, corpus shape, buffer size and globs. These are reversible knobs.

- RISK-VALUE: DERIVED — hydrateRatioBudget = 10.0 @ statusgen/hydrate_budget_test.go:29 — the bound the brief pins: Task 4 and Verify row 1 say hydrated is at most 10 times bare.
- RISK-VALUE: DERIVED — hydrateRealTreeBudget = 10.0 @ statusgen/hydrate_budget_test.go:30 — Verify row 3 requires "the same budget" as row 1.
- RISK-VALUE: NAMED, NOT DERIVED — worker count min(runtime.GOMAXPROCS(0), len(unique)) @ statusgen/brieffile.go:594 — the 10x result depends on it. At 6 CPUs this pass saw 7.1x to 8.5x; the 2026-11-25 pass saw up to 11.4x in the same lane. The margin varies with the host. Deriving the bound would need the floor ratio as a function of available CPUs, which the delivery does not supply.
- RISK-VALUE: DERIVED — briefHistoryNoticesInHydration = false (zero value) @ statusgen/brieffile.go:1696, with checkBriefFilesMode(streams, allStreams, true) @ statusgen/brieffile.go:1689 — hydration calls checkBriefFiles only for its frontmatter side effect and discards its problems and notices, so nothing reads the notices gated by includeCostlyNotices there. Lint and STATUS pass true, so no reported notice disappears.
- RISK-VALUE: DERIVED — history-query bound 0 @ statusgen/hydrate_budget_test.go:158 and parse bound one per brief @ statusgen/hydrate_budget_test.go:161 — with notices off, any history query during hydration means the removed cost has returned, and the brief asks for countable work at most once per brief.

#### Attempts

| # | Started | Finished | Rows run | Disposition |
|---|---|---|---|---|
| 1 | 2026-12-14T02:01:21Z | 2026-12-14T02:01:36Z | 3, 5, 6 (host) | uncredited (credit-unchecked) |
| 2 | 2026-12-14T02:07:10Z (open step) | 2026-12-14T02:32:13Z (close step) | 1, 2, 4 (container bracket) | credited, once `--credit` on the landed brief reads `credit=credited` |

Attempt 1 ran outside any bracket. Attempt 2 is the last attempt and the closed bracket. Before landing, this runner established no credit: the witness file sits outside a git work tree. The diagnostics for rows 1, 4 and 6 and the supplemental probe re-ran no admitted row for credit.

**VERIFY: BLOCKED** — rows 1, 2, 3 and 5 pass on their admitted witnesses. Rows 4 and 6 could not run, and no obligation was observed to fail.

- **Row 4.** The full statusgen suite now completes in the container lane. Only the two SG_OLD_BIN skew tests fail, because the admitted row environment has no prior release binary ([#7662](https://github.com/medici-finance/assay/issues/7662)). The deadlock on [#7771](https://github.com/medici-finance/assay/issues/7771) is fixed at this source.
- **Row 6.** Lint has no operator configuration or forge authority in the row's environment ([#4823](https://github.com/medici-finance/assay/issues/4823)).

### Non-implementer re-verify, 2026-12-19: claude-opus-5-5, strong

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudget$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudget " "$check_output")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 6f549ff8c23d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && GOWORK=off go test -count=1 -v -run "^TestHydrateBudgetPlant$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateBudgetPlant " "$check_output")` | pass exit=0 sandbox=container-netns | sha256:ac33082dd656 | 2026-12-19 | assay-verifier-app[bot] @ 6f549ff8c23d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && check_output=$(mktemp) && trap 'rm -f "$check_output"' 0 && ASSAY_HYDRATE_TREE="$(cd .. && pwd)" GOWORK=off go test -count=1 -v -run "^TestHydrateRealTree$" . > "$check_output" && grep -F -- "--- PASS: TestHydrateRealTree " "$check_output")` | fail exit=1 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 6f549ff8c23d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd statusgen && GOWORK=off go test -count=1 ./...)` | fail exit=1 sandbox=container-netns | sha256:168b3c588b62 | 2026-12-19 | assay-verifier-app[bot] @ 6f549ff8c23d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `grep -n -F -e "dominant:" -e "commit:" statusgen/bench/hydration-profile.md` | pass exit=0 sandbox=container-netns | sha256:f83e1f0906e1 | 2026-12-19 | assay-verifier-app[bot] @ 6f549ff8c23d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd statusgen && go run . --root .. --lint` | fail exit=1 sandbox=container-netns | sha256:8e208075b139 | 2026-12-19 | assay-verifier-app[bot] @ 6f549ff8c23d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e5ef2a261a338d785bfac6b0580e222fc05a08e296b9fe8fd641c4760d1c86b2
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9326 run=da541e81b95bd9e5d44ab402cdb86ce563f3a1fbd454e933a4c3b76f0cac667e source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 brief=docs/streams/statusgen/brief-44-hydration-budget-profile-a-real-tree-and-remove-the-dominant-cost.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=da541e81b95bd9e5d44ab402cdb86ce563f3a1fbd454e933a4c3b76f0cac667e source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 tree=sha256:e5ef2a261a338d785bfac6b0580e222fc05a08e296b9fe8fd641c4760d1c86b2 witness=sha256:2b30cc02fd9da4c386a5ad4b583b4c28c74d341ef575f8c8539869311cb1db1c opened=2026-12-19T03:10:14Z closed=2026-12-19T03:30:55Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Admitted source is merged main 6f549ff8c23d443de19e7d56d1335afa0b1767d7, dispatcher attestation medici-finance/assay#9326. Admission (`deskdispatch --check-verifier`, desk tools v1.0.104) exited 0 before any row. `deskpathguard rederive` exited 0: 6 rows, 0 author-added, and row 6 is the amended version 2 command. This pass re-runs the table after the 2026-12-14 BLOCKED above. The deliveries are unchanged: medici-finance/assay#6575 (merge 05995daf1da1c307c39b23af41bbe77ffa1611b2) and medici-finance/assay#6975 (merge ea87dfee864959669a7cb3e09ba7b4f71ea47f97). Since the 2026-12-14 source af683a2dfcd0, the hydration path changed in two places:
- statusgen/brieffile.go: a comment-only edit in hasHumanReviewer.
- statusgen/witnessv2_skew_test.go: the skew tests now build their baseline from git history when SG_OLD_BIN is unset (statusgen/skewbaseline_test.go:68).

hydrate_budget_test.go, the plant fixture and the bench files are unchanged.

#### Execution envelope

All six rows ran in one container-netns admission bracket. The image was ghcr.io/medici-finance/verify-runner@sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5, launched by digest with `--pull never` and no platform flag (native arm64). The container saw 6 CPUs, and its statusgen reported v1.0.104.

- **Container flags.** `--network none --read-only --tmpfs /tmp:exec`, with `HOME` and `GOCACHE` on that tmpfs.
- **Mounts.** The home was mounted read-only at its own path, and the receipt was mounted read-only.
- **Flags printed by the open step.** The container got every one:
  - the new, empty `--module-cache` (17 roots, digest above);
  - the `--roster-copy` file;
  - the `--git-history` directory;
  - `--user` set to the host user;
  - `GOPROXY=off`, `GOTOOLCHAIN=local` and `GOFLAGS=-mod=readonly`.
- **Timeout.** The container step passed `--timeout 30m` as the per-row limit, in place of the 10-minute default, for row 4's suite. The Verify commands are unchanged, and no row timed out.
- **Environment.** The open and close steps ran with the declared verifier Git environment: every `GIT_*` variable unset, plus `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_COUNT=0` and `GIT_TERMINAL_PROMPT=0`, and `KUBECONFIG=/dev/null`.

The close step's `--bracket-digest` reported `verdict=match` (witness sha256:2b30cc02fd9da4c386a5ad4b583b4c28c74d341ef575f8c8539869311cb1db1c).

Rows 1 to 3 send their verbose output to a temporary file and print only the PASS line. An empty output hash (e3b0c44298fc) therefore means the PASS line was missing. No other output from those rows was kept.

#### Observed per row

- **Row 1, FAIL (witness).** Exit 1 with no PASS line.
  - **First diagnostic** (no acceptance credit). Same image, mounts and flags, home read-only, roster copy as HOME, 03:31:13Z to 03:39:12Z. It passed at 7.9x: `hydrate_budget_test.go:176: 32 briefs: bare 95.334µs, hydrated 751.005µs (7.9x), history queries 0, parses 32`.
  - **Second diagnostic.** Five more runs at 03:41:05Z to 03:41:57Z gave 10.3x, 7.0x, 6.8x, 8.5x and 13.5x. Two of the five failed, for example `hydration budget: ratio: hydrated 997.299µs is 10.3x bare 97.042µs, budget 10x`.
  - **Count guards.** Both held in every run: 0 history queries, and parses equal to briefs.
  - **Reading.** The ratio check is not stable in this 6-CPU lane when the host is under load. The host load average was about 13 to 16 during the diagnostics. This is the loaded-runner ratio failure tracked by medici-finance/assay#7498, an instance of class medici-finance/assay#9136. The row stays a fail.
- **Row 2, PASS (witness).** Exit 0 with the PASS line. `TestHydrateBudgetPlant` sets the hook `briefHistoryNoticesInHydration` to true on the committed fixture under statusgen/testdata/hydrate-plant/. The hook is declared at statusgen/brieffile.go:1698 and set only at statusgen/hydrate_budget_test.go:190.
- **Row 3, FAIL (witness).** Exit 1 with no PASS line.
  - **First diagnostic.** It passed narrowly: `678 briefs, bare 9.651701ms, hydrated 93.139895ms (9.7x), history queries 0, parses 678`.
  - **Second diagnostic.** All five repeats failed, at 14.7x, 12.2x, 13.8x, 12.9x and 15.2x, each with 0 history queries and 678 parses for 678 briefs. Example: `hydration budget: ratio: hydrated 110.626241ms is 14.7x bare 7.518517ms, budget 10x`. The 2026-12-14 host probe measured 8.8x on 661 briefs.
  - **Reading.** On this tree the ratio sits at or above the 10x budget in this lane. The count guards hold. The cause is the same as row 1 (medici-finance/assay#7498).
- **Row 4, FAIL (witness).** Exit 1, output hash 168b3c588b62.
  - **Diagnostic.** The full command re-run in the first diagnostic exited 0. The statusgen package was `ok` after 332.9 s, and so were all 16 packages, including the skew tests that now build their baseline from history.
  - **Cause not established.** The witness keeps only the output hash, so the failing test is not known. The likeliest cause is the same ratio check (`TestHydrateBudget` runs inside the package), but that is not confirmed. The row stays a fail, and medici-finance/assay#7498 is cited as the probable blocker.
- **Row 5, PASS (witness).** Both lines printed: `commit: 1db3085ddbdc8314ab46cdcd8a0ac4e256580d68` and the `dominant:` line, which names newestFailFix, waitingBriefNotice, checkBriefFiles and loadHydratedStreams. That commit is an ancestor of this source. The dereference holds:

  | Function | At 1db3085 | At this source |
  |---|---|---|
  | newestFailFix | `func newestFailFix` at statusgen/stalefail.go:79 | counts `staleFailHistoryQueries.Add(1)` at statusgen/stalefail.go:80 |
  | waitingBriefNotice | `func waitingBriefNotice` at statusgen/stalefail.go:221 | its call is gated by `if includeCostlyNotices` at statusgen/brieffile.go:2172 |
  | checkBriefFiles | `func checkBriefFiles` at statusgen/brieffile.go:1613 | is `return checkBriefFilesMode(streams, allStreams, true)` at statusgen/brieffile.go:1691 |
  | loadHydratedStreams | `func loadHydratedStreams` at statusgen/load.go:366 | calls `checkBriefFilesMode(streams, streams, briefHistoryNoticesInHydration)` at statusgen/load.go:391 |
- **Row 6, FAIL (witness).** Exit 1, output hash 8e208075b139.
  - **Diagnostic.** The same command with the roster copy as HOME exited 1 with `LINT: FAIL 6 problem(s)`. Each PROBLEM reads `protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: origin has no single fetch URL`. They are for agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16.
  - **Not about this brief.** No PROBLEM names statusgen/44 or a delivered file. Those briefs are could-not-check in the network-off container (medici-finance/assay#4823), and that is not a finding against this brief. The row stays a fail on the witness.
  - **Rule 51.** Credit under brief rule 51 needs the host forge lane (`statusgen verifyrun --rule51`). This dispatch named no host lane, so it was not attempted.

#### Risk-bearing values: enumerate, rank, derive

Every frontmatter risk answer is `no`, so fail-first is not owed. The enumeration covers both deliveries plus the hydration-path changes since af683a2dfcd0, which add no budget, bound or count. Values are cited at this source:

- `hydrateRatioBudget = 10.0` @ statusgen/hydrate_budget_test.go:29
- `hydrateRealTreeBudget = 10.0` @ statusgen/hydrate_budget_test.go:30
- `hydrateRuns = 9` @ statusgen/hydrate_budget_test.go:31
- `hydrateSynthRuns = 9` @ statusgen/hydrate_budget_test.go:32
- history-query bound `m.historyQueries != 0` @ statusgen/hydrate_budget_test.go:158
- parse bound `m.parses > int64(m.briefs)` @ statusgen/hydrate_budget_test.go:161
- `hydrateCorpus = hydrateShape{streams: 4, briefsPerStream: 8, merges: 24}` @ statusgen/hydrate_budget_test.go:170
- worker count `min(runtime.GOMAXPROCS(0), len(unique))` @ statusgen/brieffile.go:594
- `checkBriefFilesMode(streams, allStreams, true)` @ statusgen/brieffile.go:1691
- `var briefHistoryNoticesInHydration bool` (zero value false) @ statusgen/brieffile.go:1698, which gates `if includeCostlyNotices` @ statusgen/brieffile.go:1803 and @ statusgen/brieffile.go:2172
- read buffer `size := 512` @ statusgen/readmemo.go:199
- placeholder globs @ statusgen/placeholder.go:216 and :232

None of these is irreversible: an edit and a release fix any of them. Ranking:
1. The two ratio budgets and the worker count. Together they decide whether 10x holds where the row runs, and this pass measured that it does not hold reliably in the 6-CPU lane.
2. The production mode arguments. A wrong value restores the cost or drops a lint notice.
3. Run counts, corpus shape, buffer size and globs. These are reversible knobs.

- RISK-VALUE: DERIVED — hydrateRatioBudget = 10.0 @ statusgen/hydrate_budget_test.go:29 — the bound the brief pins: Task 4 and Verify row 1 say hydrated is at most 10 times bare.
- RISK-VALUE: DERIVED — hydrateRealTreeBudget = 10.0 @ statusgen/hydrate_budget_test.go:30 — Verify row 3 requires "the same budget" as row 1.
- RISK-VALUE: NAMED, NOT DERIVED — worker count min(runtime.GOMAXPROCS(0), len(unique)) @ statusgen/brieffile.go:594 — the 10x result depends on it. At 6 CPUs under host load, this pass saw 6.8x to 13.5x on the corpus and 9.7x to 15.2x on the real tree. Deriving the bound would need the floor ratio as a function of available CPUs and load, which the delivery does not supply (medici-finance/assay#7498).
- RISK-VALUE: DERIVED — briefHistoryNoticesInHydration = false (zero value) @ statusgen/brieffile.go:1698, with checkBriefFilesMode(streams, allStreams, true) @ statusgen/brieffile.go:1691 — hydration calls checkBriefFiles only for its frontmatter side effect and discards its problems and notices, so nothing reads the notices gated there. Lint and STATUS pass true, so no reported notice disappears.
- RISK-VALUE: DERIVED — history-query bound 0 @ statusgen/hydrate_budget_test.go:158 and parse bound one per brief @ statusgen/hydrate_budget_test.go:161 — with notices off, any history query during hydration means the removed cost has returned. Both bounds held in every run this pass.

#### Attempts

| # | Started | Finished | Rows run | Disposition |
|---|---|---|---|---|
| 1 | 2026-12-19T03:10:14Z (bracket opened) | 2026-12-19T03:30:55Z (bracket closed) | 1 to 6 (container bracket) | credited |

This was the only attempt. The diagnostics re-ran no admitted row for credit.

**VERIFY: BLOCKED** — rows 2 and 5 pass on the admitted witness. Rows 1, 3, 4 and 6 keep their witness grade `fail`, but no acceptance obligation of this brief was observed to fail. Each held row has a cause outside the delivered code:
- **Rows 1 and 3: check-definition (medici-finance/assay#7498).** The ratio check is not stable in the loaded 6-CPU lane, and the count guards held. Repeats on unchanged code gave 6.8x to 13.5x on the corpus and 9.7x to 15.2x on the real tree. Both count guards, the brief's primary assertion, held in every run. The tracker's class is medici-finance/assay#9136.
- **Row 4: same cause, unconfirmed.** It failed in the admitted run and passed the full diagnostic re-run, with all 16 packages `ok`. The failing test was not retained. The probable cause is the same ratio check (medici-finance/assay#7498).
- **Row 6: environment (medici-finance/assay#4823).** The lint fails only on could-not-check protected-table transitions of six other briefs in the network-off lane. No problem names this brief. The rule-51 host lane (`statusgen verifyrun --rule51`) was not dispatched.

Still uncovered: a ratio measurement for rows 1 and 3 that is stable in the admitted lane, the failing test behind row 4, and a rule-51 host-lane run for row 6. `--credit` reads `credit=credited` for this run's bracket.

## Review
Gate: model (from frontmatter — all four risk answers no). Not a core-system surface: nothing
here writes, authenticates or reaches a network. Reviewer records verdict + date in the stream
README table.
