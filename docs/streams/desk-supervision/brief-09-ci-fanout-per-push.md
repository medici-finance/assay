---
brief: assay:assay:desk-supervision:09
title: Per-push CI fan-out — trigger selection so a docs-only push stops paying for a Go build
why: >-
  The desk caps how many workers run at once, but nothing caps what each of their pushes
  costs downstream. Every push to a pull-request branch fans out into about a dozen jobs on
  a runner pool two runners wide, and half of them cannot change their verdict for the
  change that triggered them — a board-regeneration commit that touches one markdown file
  still pays for three Go builds. Measured over one 20-minute window: 100 runs created
  against 67 completed, 36 still queued at the sample, and 46 cancelled as already
  superseded. Selecting triggers more precisely removes about a fifth of the pool's job
  count without removing a single check from a single pull request.
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-05 by desk-supervision authoring session
exec-tier: strong
exec-tier-why: >-
  (b) — correctness is a cross-artifact argument: which of eleven workflows fires for which
  diff shape, read against the branch rulesets' required-check set and against the board
  tooling that reads the resulting check rollup.
sources:
  - "Driver ruling, 2026-09-05 — raise the supply side (pool width) and author the demand side (this brief) as a pair; only the demand half is in this repo."
  - "`.github/workflows/` (all sixteen files) — read at authoring for triggers, `paths:`/`paths-ignore:`, `concurrency`, and `runs-on` labels."
  - "`gh api repos/medici-finance/assay/rulesets` — the two active branch rulesets on the default branch. `leak-sweep` is the ONLY required status check; no workflow in this repo is a required check."
  - "`gh run list --limit 120` sampled 2026-09-05 11:14–11:34Z — 120 runs, the per-workflow/per-event counts in `facts:` below, and 46/120 cancelled."
  - "`tools/desk/cmd/deskboard/zeroci.go` `wouldFire` — the board's own model of GitHub's `paths` / `paths-ignore` semantics, and the consumer that would misread a filtered workflow if it did not model them."
  - "`tools/desk/cmd/deskflip/flip.go` ~line 228 (`ciEmpty` on a CI-required repo) — an absent rollup is `Unverifiable`, never green; the reason this brief must prove the rollup stays non-empty."
  - "freshness-checked 2026-09-05 @ 256dce8"
consumers:
  - "tools/ci-load/activation/*.yml: fixed-here (the five post-change workflow files are the deliverable; a human copies them into .github/workflows/)"
  - "tools/desk/cmd/deskboard/zeroci.go (reads every pull_request workflow's filters to decide `no-checks` vs `CI-NEVER-RAN`): out-of-scope (no change needed — `wouldFire` already models `paths-ignore` as \"skipped only when EVERY changed file is ignored\", which is exactly the semantics this brief relies on; Verify row 6 proves it on the new filter set rather than assuming it)"
  - "tools/desk/cmd/deskflip/flip.go condition `checks-green`: out-of-scope (no change needed — an EMPTY rollup is `Unverifiable` on a CI-required repo, and the smallest post-change fan-out is four check runs, never zero; Verify row 7 proves it)"
  - "the `leak-sweep` required status check: out-of-scope (posted by a gate that is not one of these workflows; unfiltered and unreachable from this diff, before and after)"
version: 1
id: 4b4dc7f7-13f1-42cc-8b97-6ff097f1e7c8
files:
    - tools/ci-load/activation/ci.yml
    - tools/ci-load/activation/plugin-drift.yml
    - tools/ci-load/activation/assay-statusgen.yml
    - tools/ci-load/activation/assay-qualgen.yml
    - tools/ci-load/activation/evidence-automerge.yml
    - tools/ci-load/activation/ci-load.diff
    - tools/ci-load/activation/README.md
    - tools/ci-load/pathsemantics.py
    - docs/streams/desk-supervision/README.md
    - changelog/ci-per-push-fanout.md
checks:
  - id: "1"
    class: host
    run: |-
      PR=$(gh pr list --repo medici-finance/assay --state all --author 'assay-verifier-app[bot]' --limit 1 --json number --jq '.[0].number') && test -n "$PR" || exit 3
      B=$(gh pr view "$PR" --repo medici-finance/assay --json headRefName --jq .headRefName) && test -n "$B" || exit 3
      r=$(gh run list --repo medici-finance/assay --branch "$B" --limit 200 --json workflowName,event) || exit 3
      test "$(printf '%s\n' "$r" | jq length)" -lt 200 || { echo 'could-not-check: more runs than were read'; exit 3; }
      printf '%s\n' "$r" | jq -r '[.[]|"\(.workflowName)/\(.event)"]|sort|unique|.[]' || exit 3
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "3"}
      - {kind: lines, op: contains, value: leaksweep-control/pull_request}
      - {kind: lines, op: contains, value: leaksweep-pattern/pull_request}
      - {kind: lines, op: contains, value: changelog-check/pull_request}
      - {kind: lines, op: contains, value: statusgen-board/pull_request}
      - {kind: lines, op: excludes, value: ci/push}
      - {kind: lines, op: excludes, value: ci/pull_request}
      - {kind: lines, op: excludes, value: plugin-drift/pull_request}
    needs: [forge]
    text: 'the list contains `leaksweep-control/pull_request`, `leaksweep-pattern/pull_request`, `changelog-check/pull_request` and `statusgen-board/pull_request`, and contains NEITHER `ci/push` NOR `ci/pull_request` NOR `plugin-drift/pull_request`. **This is the before/after measurement**: the same command against a pre-landing Evidence branch returns all three of those'
  - id: "2"
    class: host
    tags: [dereference, risk-bearing]
    run: 'l=$(git log --first-parent -m --format=%H -S''"docs/**"'' -- .github/workflows/ci.yml | tail -1) && { test -n "$l" || { echo "could-not-check: the staged workflows are not landed yet"; exit 3; }; } && d=$(TZ=UTC git show -s --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd "$l") && p=$(gh pr list --repo medici-finance/assay --state all --author ''assay-verifier-app[bot]'' --limit 100 --json number,createdAt,files --jq "map(select(.createdAt > \"$d\" and .createdAt < (now - 3600 | todate) and all(.files[]; .path | test(\"^(docs/streams|changelog)/\")))) | max_by(.createdAt) // empty | .number") || exit 3; { test -n "$p" || { echo "could-not-check: no docs-only pull request since the landing"; exit 3; }; } && echo "docs-only pull request #$p" && h=$(gh pr view "$p" --repo medici-finance/assay --json headRefOid --jq .headRefOid) || exit 3; gh api "repos/medici-finance/assay/commits/$h/status" --jq ''([.statuses[].context] | unique | .[] | "status: " + .), "no-such-check=\([.statuses[].context] | map(select(. == "no-such-check")) | length)"'' || exit 3; s=$(gh api repos/medici-finance/assay/rulesets --jq ''.[].id'') || exit 3; for i in $s; do gh api "repos/medici-finance/assay/rulesets/$i" --jq ''select(.enforcement == "active" and any(.rules[]?; .type == "required_status_checks" and any(.parameters.required_status_checks[]; .context == "leak-sweep"))) | "leak-sweep is required by ruleset: " + .name'' || exit 3; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^docs-only pull request #[0-9]+$'}
      - {kind: lines, op: contains, value: 'status: leak-sweep'}
      - {kind: lines, op: contains, value: no-such-check=0}
      - {kind: stdout, op: regex, value: '(?m)^leak-sweep is required by ruleset: \S'}
      - {kind: exit, op: unknown, value: "3"}
    needs: [forge]
    text: 'exit 0; the first output contains `leak-sweep`, and the second names the ruleset that requires it. **DEREFERENCE, and the fail-first row**: the claim "the required check still runs on a docs-only PR" is resolved against the live ruleset and the live status list rather than restated. Also run `--jq ''[.statuses[].context]|map(select(.=="no-such-check"))|length''` and record `0`, which shows the assertion discriminates instead of matching anything present'
  - id: "3"
    class: ci
    run: python3 tools/ci-load/pathsemantics.py
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: PASS}
    text: 'exit 0; last line `PASS`; `mixed: skipped=False`, `go-only: skipped=False`, `plugin-only: skipped=False` — **negative control, inverts**: three of the five cases must NOT skip. The filter list is read out of the staged `ci.yml` / `plugin-drift.yml`, so this fails if the shipped filters and the asserted ones diverge'
  - id: 3b
    class: ci
    tags: [mutation]
    run: (T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && cp -r tools/ci-load "$T/ci-load" && F="$T/ci-load/pathsemantics.py" && sed 's/\ball(\(.*\) for f in files)/any(\1 for f in files)/' tools/ci-load/pathsemantics.py > "$F" && [ "$(diff tools/ci-load/pathsemantics.py "$F" | grep -c '^>')" -eq 1 ] || { echo 'setup failed'; exit 3; }; diff tools/ci-load/pathsemantics.py "$F"; python3 "$F"; echo "mutant rc=$?"; python3 tools/ci-load/pathsemantics.py > "$T/out"; echo "unmutated rc=$? $(tail -n 1 "$T/out")")
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?s)ci\.yml: paths-ignore.*?FAIL mixed: skipped=True \(want False\).*?plugin-drift\.yml: paths-ignore.*?FAIL mixed: skipped=True \(want False\)'}
      - {kind: lines, op: contains, value: mutant rc=1}
      - {kind: lines, op: contains, value: unmutated rc=0 PASS}
    text: |-
      Change `skipped()` in `tools/ci-load/pathsemantics.py` from `all(...)` to `any(...)` — GitHub's rule read backwards — then re-run row 3 and restore the file
      exit **1** on the mutant, with `FAIL mixed: skipped=True (want False)` for both workflows; exit 0 again after restoring — **fail-first**: row 3 is sensitive to the one semantic the whole filter argument rests on
  - id: "4"
    class: host
    run: 'l=$(git log --first-parent -m --format=%H -S''"docs/**"'' -- .github/workflows/ci.yml | tail -1); test -n "$l" || { echo "COULD-NOT-CHECK: the staged workflows are not landed yet"; exit 3; }; git diff --stat "$l^1" "$l" -- .github/workflows/leaksweep-control.yml .github/workflows/leaksweep-pattern.yml'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "3"}
      - {kind: stdout, op: ==, value: ""}
    text: exit 0, **no output** — across the landing commit (derived as the last commit to touch `ci.yml`) the two leak workflows are byte-identical. This is the whole security claim, asserted as a diff rather than as a grep a coincidentally equal count could satisfy
  - id: "5"
    class: host
    run: grep -n 'cancel-in-progress' .github/workflows/*.yml
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/assay-statusgen\.yml:[0-9]+: *cancel-in-progress: \$\{\{ github\.event_name == ''pull_request'' \}\}$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/assay-qualgen\.yml:[0-9]+: *cancel-in-progress: \$\{\{ github\.event_name == ''pull_request'' \}\}$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/docker-publish\.yml:[0-9]+: *cancel-in-progress: false$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/evidence-automerge\.yml:[0-9]+: *cancel-in-progress: false$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/verify-gate-close\.yml:[0-9]+: *cancel-in-progress: false$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/verify-gate-open\.yml:[0-9]+: *cancel-in-progress: false$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/release\.yml:[0-9]+: *cancel-in-progress: false$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/changelog-check\.yml:[0-9]+: *cancel-in-progress: true$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/forge-surface-control\.yml:[0-9]+: *cancel-in-progress: true$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/inbound-triage\.yml:[0-9]+: *cancel-in-progress: true$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/leaksweep-control\.yml:[0-9]+: *cancel-in-progress: true$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/leaksweep-pattern\.yml:[0-9]+: *cancel-in-progress: true$'}
      - {kind: stdout, op: regex, value: '(?m)^\.github/workflows/plugin-drift\.yml:[0-9]+: *cancel-in-progress: true$'}
    text: 'exactly two settings read `${{ github.event_name == ''pull_request'' }}` — `assay-statusgen.yml` and `assay-qualgen.yml`, the two that were `false` before. Every other setting is unchanged: `false` on `docker-publish`, `evidence-automerge`, `verify-gate-close`, `verify-gate-open`, `release`; bare `true` on `changelog-check`, `forge-surface-control`, `inbound-triage`, `leaksweep-control`, `leaksweep-pattern`, `plugin-drift`. **No workflow whose `push` leg runs a job that COMMITS acquires a bare `true`**'
    unmatched:
      - 'That exactly two files read the pull-request expression: the ci.yml that this brief stages has it as well, so the number depends on what is installed (reviewer).'
      - That no workflow whose push run makes a commit gets a bare `true` (reviewer).
  - id: "6"
    class: ci
    run: 'o=$(mktemp) && cd tools/desk && { go test ./cmd/deskboard/ -run TestWouldFire -count=1 -v && go test ./cmd/deskboard/ -run TestZeroCI -count=1 -v; } > "$o" 2>&1; s=$?; tail -n 15 "$o"; test $s -eq 0 && test "$(grep -E -e ''^--- PASS: (TestWouldFire|TestZeroCI_ChecksNeverRan_1652|TestZeroCI_NoChecks_PathFiltered|TestZeroCI_Unverified_RunsExist|TestZeroCI_Unverified_AllSkipped|TestZeroCI_Unverified_CheckRunsReadError|TestZeroCI_Unverified_CombinedStatusExists|TestZeroCI_Unverified_ChangedFilesTruncated|TestZeroCI_NoChecks_NoWorkflowsDir|TestZeroCI_Unverified_UnparseableWorkflow|TestZeroCI_Unverified_AliasWorkflow|TestZeroCI_Unverified_AliasAtOnLevel|TestZeroCI_Unverified_MergeKeyWorkflow|TestZeroCI_Unverified_TabIndentedWorkflow|TestZeroCI_TableRendersTheState|TestZeroCI_NeverRan_OnCILessRepo|TestZeroCI_Unverified_OnCILessRepo) '' "$o" | sort -u -k3,3 | wc -l)" -eq 17'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'twice — the board''s model of `paths` / `paths-ignore` still matches GitHub''s, so a filtered workflow reads as "a checked zero", never as `CI-NEVER-RAN`. Two single-pattern runs, not one alternation: `go test -run` compiles RE2 and a table cell cannot carry an unambiguous `\|`'
  - id: "7"
    class: host
    tags: [flow]
    run: 'l=$(git log --first-parent -m --format=%H -S''"docs/**"'' -- .github/workflows/ci.yml | tail -1) && { test -n "$l" || { echo "could-not-check: the staged workflows are not landed yet"; exit 3; }; } && d=$(TZ=UTC git show -s --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd "$l") && p=$(gh pr list --repo medici-finance/assay --state all --author ''assay-verifier-app[bot]'' --limit 100 --json number,createdAt,files --jq "map(select(.createdAt > \"$d\" and .createdAt < (now - 3600 | todate) and all(.files[]; .path | test(\"^(docs/streams|changelog)/\")))) | max_by(.createdAt) // empty | .number") || exit 3; { test -n "$p" || { echo "could-not-check: no docs-only pull request since the landing"; exit 3; }; } && echo "docs-only pull request #$p" && gh pr view "$p" --repo medici-finance/assay --json statusCheckRollup --jq ''"checks=\(.statusCheckRollup | length)"'' || exit 3'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^docs-only pull request #[0-9]+$'}
      - {kind: stdout, op: regex, value: '(?m)^checks=([4-9]|[1-9][0-9]+)$'}
      - {kind: exit, op: unknown, value: "3"}
    needs: [forge]
    text: 'a number **≥ 4** — **FLOW**: the cross-component path this change could break runs *filter selects fewer workflows → GitHub produces a smaller check rollup → `deskboard` classifies it → `deskflip` reads `checks-green`*. `deskflip` treats an EMPTY rollup on a CI-required repo as `Unverifiable`, so a class-A pull request that reached zero checks could never be flipped ready. Four is the smallest post-change fan-out, so the empty case is unreachable — proven on a real pull request, not at the changed site alone'
  - id: "8"
    class: host
    run: for f in ci plugin-drift assay-statusgen assay-qualgen evidence-automerge; do diff -q "tools/ci-load/activation/$f.yml" ".github/workflows/$f.yml" || exit 1; done
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: ""}
    text: exit 0, no output — the staged copies and the landed files are byte-identical, so the reviewed diff is the running diff
  - id: "9"
    class: ci
    run: for f in tools/ci-load/activation/*.yml; do python3 -c "import yaml,sys; d=yaml.safe_load(open(sys.argv[1])); print(sys.argv[1], d.get(True) or d.get('on'), d.get('concurrency')); sys.exit(0 if (d.get(True) or d.get('on')) and d.get('jobs') else 1)" "$f" || exit 1; done
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: ==, value: "5"}
      - {kind: stdout, op: regex, value: '(?m)^tools/ci-load/activation/ci\.yml .*''push'': \{(?:''branches'': \[''main''\], ''paths-ignore'': \[''[^'',]+''(?:, ''[^'',]+''){3}\]|''paths-ignore'': \[''[^'',]+''(?:, ''[^'',]+''){3}\], ''branches'': \[''main''\])\}.*''cancel-in-progress'': \"\$\{\{ github\.event_name == ''pull_request'' \}\}"\}$'}
      - {kind: stdout, op: regex, value: '(?m)^tools/ci-load/activation/plugin-drift\.yml .*''pull_request'': \{''paths-ignore'': \[[^\]]+\]\}, ''push'': \{''branches'': \[''main''\]\}\} '}
    text: 'five lines. `ci.yml` shows `push` with `branches: [''main'']` and a four-entry `paths-ignore`, and `cancel-in-progress` conditioned on `github.event_name == ''pull_request''`; `plugin-drift.yml` shows `paths-ignore` on `pull_request` and a bare `branches: [''main'']` on `push`'
  - id: "10"
    class: ci
    run: cd statusgen && go run . --root .. --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and no `PROBLEM:` line naming `desk-supervision/09` or any file under `tools/ci-load/`
  - id: "11"
    class: ci
    tags: [dereference]
    run: statusgen --root . --consumers --brief desk-supervision/09 --delivery dfbd883d58f18a00c36e665f860e69507044219f --base afd0346d21de37fe9a5647e3e1826ea2928ff68a
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: output, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved'}
    text: the block lists all four `consumers:` entries and marks `tools/ci-load/activation/*.yml` **CORROBORATED**. The three `out-of-scope` entries render UNCHECKED by design — that routing is a judgement no diff settles, and each one's stated reason is discharged by a row above (row 6 for `zeroci.go`, row 7 for `flip.go`, rows 2 and 4 for `leak-sweep`)
  - id: Q1
    class: model
    target: Are the unused staged copies of ci.yml and assay-statusgen.yml gone, with the commands that would copy them? The staged ci.yml skips changes that touch only documents, although its tests read documents, so installing it would lose coverage. The live files are right.
  - id: Q3
    class: model
    target: 'Are the four risk answers right today? Two reasons no longer hold: build-test and changelog are required checks now, and the staged ci.yml would skip build-test on changes that touch only documents. A good answer shows the staged file retired and the brief narrowed, or `gate: human`.'
  - id: Q4
    class: model
    target: Is the staged ci.yml gone that would leave a pull request with only documents without its required check? If somebody installed it, the workflow would not start, build-test would never report, and the change could not merge. A good answer shows tools/ci-load/activation/ci.yml and its copy command removed. The live file is right.
---

# Brief 09 — Per-push CI fan-out

## Context

prescribes (applied by a human copy, NOT written by this brief's diff):
`.github/workflows/ci.yml`, `plugin-drift.yml`, `assay-statusgen.yml`, `assay-qualgen.yml`,
`evidence-automerge.yml`. The implementing identity holds no `workflows` permission and
cannot write that directory at all, which is why the deliverable is a staged copy set —
the same shape `tools/pairedversions/activation/` already uses. The risk×files cross-read
is not being dodged by that split: the four risk answers are stated for the PRESCRIBED
change, not just for the staged files, and the reasoning a reviewer should check is in
`single-point-of-failure` below.

files:
- `tools/ci-load/activation/ci.yml`, `tools/ci-load/activation/plugin-drift.yml`, `tools/ci-load/activation/assay-statusgen.yml`, `tools/ci-load/activation/assay-qualgen.yml`, `tools/ci-load/activation/evidence-automerge.yml` — the five post-change workflow files.
- `tools/ci-load/activation/ci-load.diff` — the unified diff of those five against the versions in `.github/workflows/`, as a reading aid.
- `tools/ci-load/activation/README.md` — copy command, verification, rollback, and the rule the edits were held to.
- `tools/ci-load/pathsemantics.py` — the offline negative control for Verify rows 3 / 3b: it reads the `paths-ignore` list out of the staged workflows and asserts GitHub's rule on five diff shapes, three of which must NOT skip.
- `docs/streams/desk-supervision/README.md` — the Briefs row and the wave block.
- `changelog/ci-per-push-fanout.md` (planned) — the fragment. Marked `(planned)` because a release roll AGGREGATES every fragment into the dated `CHANGELOG.md` section and CLEARS `changelog/` in the same commit, so a fragment path is transient by design: it exists only between the brief's own PR and the next release cut. This one was consumed by the v0.26.0 roll.

single-point-of-failure: none of these edits stands between a fault and any damage — they
select WHICH workflows are asked a question, and change nothing about how any workflow
answers one. The control that stands between withheld content and a public merge is the
`leak-sweep` required status check, and it is not one of these workflows: it is posted by a
separate gate, it is the only required status check either branch ruleset names, and it
runs on every pull request unconditionally before and after this change. Behind it sit two
in-repo leak legs (`leaksweep-control.yml`, `leaksweep-pattern.yml`) which keep
`paths: "**"` on both legs, gain no filter of any kind, keep their runner, keep their
existing `concurrency` groups byte-for-byte, and are not in the staged set at all — a
docs-only diff is precisely the change a narrower trigger would let through in silence. The
three layers fail for different reasons in different components: a private control-based
token sweep, an in-tree pattern matcher, and an in-tree Go test of the disclosure controls.

facts (all measured 2026-09-05, sample window 11:14–11:34Z, `gh run list --limit 120` = 120
runs; re-establish any of them with the command named):

- **Required checks.** `gh api repos/medici-finance/assay/rulesets` returns two active
  branch rulesets on the default branch. `leak-sweep` is the only `required_status_checks`
  context in either. No workflow in `.github/workflows/` is a required check; the other
  ruleset rules are `deletion`, `non_fast_forward` and `pull_request` (one approving review,
  last-push approval, extra approval for unattributed changes).
- **`ci.yml` fires twice per pull-request push.** `on: push:` carries no `branches:`, so it
  fires on every branch and every tag as well as `main`. In the window: 5 `ci`/`push` runs on
  non-`main` branches and 5 `ci`/`pull_request` runs — a 1:1 duplicate. `ci.yml` has three
  jobs (`build-test`, `plugin-shell-suites`, `skillslint`), so that duplicate is 3
  self-hosted jobs per push.
- **`ci.yml` has no `concurrency` block**, so its superseded runs are never cancelled. Only
  two workflows in the repo lack one (`for f in .github/workflows/*.yml; do grep -q
  '^concurrency:' "$f" || echo "$f"; done`): `ci.yml` and `assay-drainloop.yml`. Drainloop's
  trigger is `paths:`-scoped to `drainloop/**` and it produced **0** runs in the window, so
  only `ci.yml` is staged; the drainloop gap is recorded here and left alone rather than
  changed on no measured load. Meanwhile 46 of the 120 runs in the window were `cancelled`
  — the groups that DO exist are doing real work.
- **Every job but one runs on `medici-builder-public`.** The single exception is
  `inbound-triage.yml`'s job, which requests `ubuntu-latest` — and it was `skipped` at its
  own `if:` gate in 60 of its last 60 runs, so its runner was never allocated. **There is no
  observed evidence that a GitHub-hosted job has ever executed in this repository.** Hosted
  availability here is could-not-check, not "available".
- **The documentary share of `main` pushes.** Of the last 50 commits on `main`, 19 changed
  nothing outside `docs/`, `changelog/`, `CHANGELOG.md` and `STATUS.md`. In the sample
  window itself it was 2 of 10 — the window was code-heavy, which is why the aggregate below
  is quoted against the window's own mix and not against the 50-commit share.
- **`plugin-drift.yml` argues its own case for no filter, and that argument is about the
  `push: main` leg only.** Its header: the pins "can rot with no file in this repo changing
  at all", which is why that leg must look again with no diff. The `pull_request` leg's own
  stated purpose is narrower — "catches the bump BEFORE it lands" — and a pull request that
  changes nothing outside the four documentary paths cannot be a bump.
- **`evidence-automerge.yml` starts a job on every pull request and every review.** 11 runs
  in the window (5 `pull_request`, 6 `pull_request_review`), none on an Evidence pull
  request. Its `enable` job carries no `if:`, so the whole outcome for every non-verifier
  pull request is the guard step printing "not an Evidence PR" and exiting 0.
- **Two writers must stay uncancellable.** `assay-statusgen.yml`'s `regen` job is STATUS.md's
  single writer and `assay-qualgen.yml`'s `regen` job is QUALITY.md's; both currently carry
  `cancel-in-progress: false`, and both files say why (a cancelled regen throws the push's
  board or view away rather than delaying it). Both also carry a `pull_request`-only job
  (`lint` / `render`) that writes nothing.
- **GitHub filter semantics, as the board tool models them** (`zeroci.go` `wouldFire`):
  `paths` runs the workflow iff at least one changed file is included; `paths-ignore` skips
  it only when EVERY changed file is ignored. A mixed diff therefore always runs in full —
  a filter cannot half-skip.

### The three pull-request classes, measured

Self-hosted (`medici-builder-public`) **jobs** started by one push to the pull-request
branch. `inbound-triage` is excluded throughout: it is the one `ubuntu-latest` job and costs
the pool nothing.

| Class | Changed paths | Today | After | Δ |
|---|---|---|---|---|
| **A** docs-only Evidence / board | `docs/streams/**` (+ `changelog/<slug>.md`) | 12 | 5 | −7 (−58%) |
| **B** Go code | `tools/desk/**` or `statusgen/**` | 12 | 8 | −4 (−33%) |
| **C** plugin / skill | `plugins/**` | 11 | 7 | −4 (−36%) |
| — documentary push to `main` | `STATUS.md` only | 7 | 4 | −3 (−43%) |

Class A, itemised, because it is the class the Evidence lane lives in:

| Workflow / event | Today | After | Why |
|---|---|---|---|
| `ci` / `pull_request` | 3 | 0 | `paths-ignore` — no job in it reads `docs/`, `changelog/`, `CHANGELOG.md` or `STATUS.md` |
| `ci` / `push` | 3 | 0 | `push` scoped to `branches: [main]`; it was a 1:1 duplicate of the line above |
| `changelog-check` / `pull_request` | 1 | 1 | unchanged — the fragment rule is exactly what a docs-only PR must satisfy |
| `leaksweep-control` / `pull_request` | 1 | 1 | unchanged, deliberately — see `single-point-of-failure` |
| `leaksweep-pattern` / `pull_request` | 1 | 1 | unchanged, deliberately — including its existing `concurrency` group, which is not retuned |
| `statusgen-board` / `pull_request` (`lint`) | 1 | 1 | unchanged — this is the load-bearing check for class A |
| `plugin-drift` / `pull_request` | 1 | 0 | `paths-ignore` on the PR leg only; the `push: main` rot-detection leg keeps no filter |
| `evidence-automerge` / `pull_request` | 1 | 1 | unchanged for a verifier-authored Evidence PR (0 for any other author, via the new `if:`) |
| `forge-surface-control` | 0 | 0 | already filtered to `tools/desk/**` + `docs/streams/**/inventory.md` |
| **total** | **12** | **5** | |

**Expected effect, with its derivation.** Applying the five edits to the sample window's own
120 runs removes:

```
  5 ci/push runs on non-main branches   × 3 jobs = 15   (push scoped to branches: [main])
  2 ci/push runs on documentary main    × 3 jobs =  6   (paths-ignore)
  0 ci/pull_request runs                × 3 jobs =  0   (all 5 in-window PRs were class B/C)
  0 plugin-drift/pull_request runs      × 1 job  =  0   (same reason)
 11 evidence-automerge runs             × 1 job  = 11   (job-level if:, none was an Evidence PR)
                                                 ─────
                                                    32
```

against a window total of ≈145 self-hosted jobs (`ci` 15 runs × 3, plus 10 `changelog-check`,
15 `plugin-drift`, 15 `leaksweep-pattern`, 15 `leaksweep-control`, 10 `verify-gate-open`, 12
`forge-surface-control`, 11 `evidence-automerge`, ≤9 `statusgen-board`, 1 branch-local
workflow — the `statusgen-board` term is the only estimate, since its `main` jobs are
skip-guarded).

**≈32 of ≈145 = ≈22%**, in a window that contained **zero** class-A pull requests. The two
zero rows are not a rounding-down: they are what that particular window happened to hold. On
a window with the 50-commit documentary share (19/50 rather than 2/10) the `ci` paths-ignore
term alone rises from 6 to ≈11.

Not counted, deliberately: the new `ci` concurrency group. Its saving is real — `ci` is the
only PR-triggered workflow whose superseded runs currently run to completion, and 46/120 runs
in the window were cancelled by the groups that do exist — but no `ci` supersession occurred
inside the 20-minute sample, so the magnitude is **could-not-check** and is left out of the
number rather than estimated into it.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **No security or leak workflow gains a `paths:` or `paths-ignore:` filter, and no required
  check acquires a condition.** If a reduction can only be had by weakening a control or its
  CI assertion, it is not in scope for this brief: stop and escalate.

## Task

1. Create `tools/ci-load/activation/` holding a post-change copy of each of the five
   workflows below, each carrying its rationale in a header comment, plus `ci-load.diff`
   (the unified diff against `.github/workflows/`) and a `README.md` with the copy command,
   the verification steps, the rollback, and the statement that required checks were not
   filtered. Same shape as `tools/pairedversions/activation/`.

2. `ci.yml` — `on: push:` gains `branches: [main]`; both the `push` and `pull_request` legs
   gain `paths-ignore: ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"]`; add
   `concurrency: {group: ci-${{ github.ref }}, cancel-in-progress: ${{ github.event_name ==
   'pull_request' }}}`. The cancel is conditioned so a `main` run — the record that a merged
   commit builds — is never cancelled by the next merge.

3. `plugin-drift.yml` — the same `paths-ignore` on the **`pull_request` leg only**. Leave
   `push: branches: [main]` unfiltered and extend the file's own `WHY NO paths: FILTER` note
   to say which leg that argument governs, so the next reader does not undo one and read the
   other as licence.

4. `assay-statusgen.yml` and `assay-qualgen.yml` — change `cancel-in-progress: false` to
   `${{ github.event_name == 'pull_request' }}` in each, and rewrite the comment above it to
   state the asymmetry: the `main` half is a single writer and must never be cancelled; the
   pull-request half (`lint` / `render`) writes nothing and its superseded runs are answering
   about a head nobody will read.

5. `evidence-automerge.yml` — add a job-level
   `if: github.event.pull_request.user.login == 'assay-verifier-app[bot]'` to `enable`, with
   a comment stating that it is a pre-filter and not a guard: the in-job guard step is
   unchanged, still writes `eligible=false` first, and still re-reads the author, the draft
   flag and the full paginated file list. Drift in the `if:` is fail-safe in both directions
   — narrowed, the lane goes quiet and Evidence PRs wait for a human merge (the pre-lane
   state); widened, the extra PR is declined by the unchanged in-job check.

6. Touch nothing else in `.github/workflows/`. In particular `leaksweep-control.yml` and
   `leaksweep-pattern.yml` are not copied, not filtered, and not given a concurrency group.

7. Add `changelog/ci-per-push-fanout.md` (planned), and add the row + wave entry for this brief to
   `docs/streams/desk-supervision/README.md`.

### Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| A `paths-ignore` swallows a diff that DOES need the job (a mixed docs+Go pull request silently skips `ci`) | rows 3 + 3b — the semantics reproduction asserts the mixed, Go-only and plugin-only cases all still run, and the mutation proves that assertion can go red |
| A leak/security workflow acquires a filter or a cancel, quietly | row 4 — a byte-diff of both leak workflows across the landing commit, which no coincidence satisfies |
| A writer job on `main` becomes cancellable, so a merge burst throws a board away | row 5 — every `cancel-in-progress` in the tree is `false` or event-conditioned; no `push: main` writer acquires a bare `true` |
| The staged copies drift from what actually lands in `.github/workflows/` | row 8 — byte-diff of the five staged files against the landed ones |
| Filtering leaves a pull request with an EMPTY check rollup, which `deskflip` reads as unverifiable and refuses to flip | row 7 (the flow row) — the rollup on a landed class-A pull request is ≥ 4; and row 6, which proves the board's own `wouldFire` still models the new filters |
| The claimed reduction is asserted rather than measured | row 1 — the workflow/event set actually produced by one class-A push, run against a pre-landing and a post-landing branch |
| A required check stops running on a docs-only pull request | row 2 — `leak-sweep` present in the live status list at a class-A head, dereferenced against the live ruleset |
| A `consumers:` routing claim is asserted and never corroborated | row 11 — `statusgen --consumers` on this brief |
| The `evidence-automerge` `if:` and the in-job `EVIDENCE_AUTHOR` drift apart | **no row.** Review-only, and bounded by design: the two can only disagree into the fail-safe direction (§Task 5), so the cost of drift is a quiet lane, not a widened one. A lint that binds two constants across a job gate and a step env is not worth building for one call site. |

## Verify (executable — no prose-only DoD items)

Rows 3, 3b, 6, 9, 10 and 11 run against the staged files and need no landing. Rows 1, 2, 4,
7 and 8 run AFTER a human has copied the staged files into `.github/workflows/` and that
commit is on `main` — every one of them derives its own inputs, so there is nothing for a
verifier to substitute by hand.

The class-A pull request the post-landing rows measure is derived, not named: the newest
pull request authored by the verify desk's App is an Evidence pull request, which is
docs-only by construction (its own lane refuses anything outside `docs/streams/`). Rows 1,
2 and 7 open with the same lookup, written out in row 1 and abbreviated to `$PR` after.


## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

### Non-implementer verifier run — VERIFY: BLOCKED (6 offline rows PASS; 6 landing-dependent rows UNRUN pending human workflows-copy) — HELD at implemented — 2026-09-05 opus-4.8[1m]-verifier (verify-desk dispatch), medici-finance/assay merged main 55bb04c

Runner != implementer. Offline envelope (KUBECONFIG=/dev/null). gate: model; risk {regulatory:no, customer:no, irreversible:no, sensitive-data:no}. Two-phase deliverable: the five workflow files are STAGED under tools/ci-load/activation/ and differ from the landed .github/workflows/ — the implementing identity holds no workflows permission, so activation is a human copy. Rows that read the landed tree / a live class-A PR are unreachable until that copy lands.


**VERIFY: BLOCKED — HELD at implemented.** All 6 no-landing rows PASS (3, 3b, 6, 9, 10, 11); the 6 landing-dependent rows (1, 2, 4, 5, 7, 8) are UNRUN because the human workflows-permission copy of the five staged files into .github/workflows/ has not been performed and no class-A Evidence PR exists to measure. No row FAILs — blocked-on-human-activation, not FAIL. Advancing to verified requires the copy to land, then rows 1,2,4,5,7,8 re-run.

RISK-VALUE: DERIVED — evidence-automerge enable-if login = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:93 — must equal the verify-desk App that authors Evidence PRs (the same identity kept in sync with the EVIDENCE_AUTHOR literal); fail-safe — a pre-filter in front of an unchanged default-deny in-job guard, so drift narrows a lane or is declined, never widens automerge authority.
RISK-VALUE: DERIVED — ci/plugin-drift paths-ignore = the documentary paths (docs, changelog, CHANGELOG.md, STATUS.md) @ tools/ci-load/activation/ci.yml:57-66 — exactly the paths no build/test/plugin job reads; rows 3/3b prove mixed/go-only/plugin-only diffs still run and the leak/security workflows are unfiltered, so the required leak-sweep check is unaffected. Reversible knob.
### Non-implementer verifier re-run — VERIFY: BLOCKED (6 offline rows re-confirmed; 1 could-not-check on a tool guard; 6 landing-dependent rows still UNRUN — human workflows-copy still not landed) — HELD at implemented — 2026-09-15 sonnet-5-verifier (verify-desk dispatch), medici-finance/assay merged main 0bf1166a

Runner != implementer. Offline envelope (KUBECONFIG=/dev/null). gate: model; risk {regulatory:no, customer:no, irreversible:no, sensitive-data:no}. Re-verification of the 2026-09-05 BLOCKED verdict, ten days later: the state is UNCHANGED — the five staged files under `tools/ci-load/activation/` still have not been copied into `.github/workflows/` by a human (the implementing/verifying identities hold no `workflows` permission). `help wanted` issue filed: medici-finance/assay#1185.


**VERIFY: BLOCKED — HELD at implemented (unchanged).** Re-verification ten days after the first BLOCKED pass finds the same state: the six offline rows (3, 6, 9, 10, 11) re-confirm PASS; row 3b is COULD-NOT-CHECK this session only, due to a tool-use guard blocking the required mutation edit (quoted verbatim above) — not re-attempted via another tool per no-evasion policy, and the underlying file is unchanged since its last confirmed PASS on 2026-09-05. The six landing-dependent rows (1, 2, 4, 5, 7, 8) remain UNRUN/not-yet-measurable: no human has copied the five staged workflow files into `.github/workflows/` on `main`. `help wanted` issue filed: medici-finance/assay#1185 (no prior open issue found for this blocker). No row FAILs. Advancing to verified still requires the human copy to land, then rows 1, 2, 4, 5, 7, 8 (and, given the guard above, a fresh attempt at row 3b under different tooling) to re-run.

RISK-VALUE: DERIVED (re-affirmed, literal unchanged since 2026-09-05) — `evidence-automerge` `enable`-job `if:` login = `assay-verifier-app[bot]` @ `tools/ci-load/activation/evidence-automerge.yml` (confirmed present in this session's row-9 YAML read) — must equal the verify-desk App that authors Evidence PRs; fail-safe by construction (pre-filter in front of an unchanged default-deny in-job guard), so drift narrows the lane or is declined, never widens automerge authority.
RISK-VALUE: DERIVED (re-affirmed, literal unchanged since 2026-09-05) — `ci`/`plugin-drift` `paths-ignore` = `["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"]` @ `tools/ci-load/activation/ci.yml` (confirmed present in this session's row-9 YAML read) — exactly the documentary paths no build/test/plugin job reads; row 3 (re-run this session) proves mixed/go-only/plugin-only diffs still run, and the two leak/security workflows remain unfiltered (confirmed unchanged in the live tree this session, row 5's grep). Reversible knob (single `git revert` of the eventual landing commit).
### Non-implementer verifier re-run — VERIFY: BLOCKED, HELD at implemented (unchanged), infra loss mid-session — sonnet-5-verifier (verify-desk dispatch), @ merged main `951ca784d100a7d201a28a34033da6709ec2ec8f`, 2026-09-18

Runner ≠ implementer. Own detached temp worktree off origin/main, confirmed present/writable at task start (`git rev-parse --show-toplevel` matched). Offline envelope observed (`KUBECONFIG=/dev/null`). No PR opened, no push, no status flip attempted.

**Session note**: after row 6 and before row 7, the home worktree vanished from disk entirely — no `git worktree list` registration anywhere, no destructive call made from this session (the one Edit attempt, row 3b, was blocked by the auto-mode classifier before touching disk). Rows 9-11 could not be run as a direct result and are recorded could-not-check, not rounded up to pass. Flagged separately as an infra finding (worktree-prune/active-dispatch race suspected), not restated here.


Scope traceability: all 11 rows map 1:1 to the brief's own Verify table; no invented scope.

RISK-VALUE: DERIVED (re-affirmed via row 3's live output this session) — `ci`/`plugin-drift` `paths-ignore` = `["docs/**","changelog/**","CHANGELOG.md","STATUS.md"]` @ tools/ci-load/activation/ci.yml — row 3 (real output this session) proves mixed/go-only/plugin-only diffs still run; the two leak/security workflows remain unfiltered in the live tree (row 5, re-run this session). Reversible knob.
RISK-VALUE: DERIVED (carried forward from the 2026-09-05/09-15 confirmed reads — not independently re-read this session since the worktree vanished before that file's content could be re-cat'd) — `evidence-automerge` enable-job `if:` login = `assay-verifier-app[bot]` @ tools/ci-load/activation/evidence-automerge.yml:93 — flagging the provenance gap explicitly rather than claiming a fresh read.

**VERIFY: BLOCKED — HELD at implemented (unchanged).** Third consecutive pass (2026-09-05, 2026-09-15, 2026-09-18) finding the identical state: the human copy of the five staged workflow files into `.github/workflows/` has still not landed, 13 days after `implemented`. No row that ran contradicts the brief's claims. `help wanted` issue medici-finance/assay#1185 remains the tracked blocker — not re-filed. Rows 9-11 went could-not-check this session due to an infra loss (worktree vanished mid-session, not a code or brief defect) — flagged separately, not counted as a regression against the brief.
### Non-implementer verifier pass — VERIFY: BLOCKED (6 rows PASS, 5 landing-dependent rows UNRUN as designed, 0 rows FAIL; blocker unchanged since 2026-09-05: the human workflows-copy of the five staged files into .github/workflows/ has still not landed; tracked #1185, not re-filed) — verify-desk-dispatch-20260920T0246Z (verify-desk dispatch), @ merged main `e4109205`, 2026-09-20

Isolated worktree at origin/main, offline envelope, read-only, non-implementer.


RISK-VALUE: DERIVED — evidence-automerge enable-job if: login = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:96 — the automerge lane exists solely for Evidence PRs, authored exclusively by the verify-desk App (live-confirmed: gh pr list --author assay-verifier-app[bot] returns #1334); the same literal kept in sync at EVIDENCE_AUTHOR @ :153 in front of the default-deny guard @ :180 — drift narrows the lane or is declined, never widens automerge authority.
RISK-VALUE: DERIVED — ci/plugin-drift paths-ignore = [docs/**, changelog/**, CHANGELOG.md, STATUS.md] @ tools/ci-load/activation/ci.yml:56 (push) and :62 (pull_request) — exactly the documentary paths no build/test/plugin job reads (rationale in the ci.yml header @ :30-37); row 3 proves mixed/go-only/plugin-only diffs still run and docs-only/status-regen skip; the leak/security workflows carry no filter and the landing commit touches no .github/workflows/ file (row 2 dereferenced live).
RISK-VALUE: DERIVED — writer cancel conditioning = event_name == 'pull_request' @ tools/ci-load/activation/assay-statusgen.yml:61, assay-qualgen.yml:62 (and ci.yml:75) — STATUS.md and QUALITY.md each have exactly one writer (the main regen job); conditioning to pull_request means only the write-nothing PR jobs can be superseded and a main run is never cancelled by the next merge.

VERIFY: BLOCKED — 6 rows PASS (3, 3b, 6, 9, 10, 11-as-dereferenced), 5 landing-dependent rows (1, 4, 5, 7, 8) UNRUN as designed, 0 rows FAIL. Advancing requires the human workflows-permission copy of the five staged files to land on main, then rows 1, 4, 5, 7, 8 re-run as after-measurements. Blocker tracked at #1185 (help wanted, OPEN). Item stays implemented; no flip.

### Non-implementer verifier run — VERIFY: BLOCKED — 0/12 pass, 12 could-not-check, 0 fail — 2026-09-23 claude-opus-4-8-verifier

Runner != implementer. Fresh classification pass on current merged main
(7e8e79ed43f30fcf43dc2fdbf735606cce2a8323). Offline envelope (KUBECONFIG=/dev/null); no PR,
no push, no status flip. gate: model; risk {regulatory:no, customer:no, irreversible:no,
sensitive-data:no}. Two-phase deliverable: the five workflow files are STAGED under
tools/ci-load/activation/ and the human workflows-permission copy into .github/workflows/ has
STILL not landed — so the six landing-dependent rows (1, 2, 4, 5, 7, 8) remain unrunnable as
after-measurements, unchanged since 2026-09-05. Blocker tracked at #1185 (help wanted, open).
Execution witness written by statusgen verifyrun into this brief's Evidence section in the
verifier worktree; note that verifyrun re-runs check:ci rows in a network-off unshare --net
sandbox that is a Linux facility unavailable on this darwin host, so the check:ci rows
3/3b/6/9/10 are COULD-NOT-CHECK on this darwin desk — the direct non-hermetic run is recorded
supporting-only, never as a pass (#1491 is the `--in-container` witness path). With the six
landing-dependent human-gated rows (1,4,5,7,8), the offline forge-API row 2, and the merged-tree
consumers row 11, every one of the 12 rows is could-not-check this pass.


RISK-VALUE enumeration (fail-safe trigger fires: the diff touches a risk-classed path,
.github/workflows/, and the brief answers all four risk questions no). Every literal the diff
introduces/changes: (a) paths-ignore = [docs/**, changelog/**, CHANGELOG.md, STATUS.md] @
tools/ci-load/activation/ci.yml:56-66 and plugin-drift.yml:46; (b) evidence-automerge enable-if
login = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:96; (c) writer
cancel conditioning = github.event_name == pull_request @ tools/ci-load/activation/
assay-statusgen.yml:61, assay-qualgen.yml:62, ci.yml:75; (d) concurrency group = ci-<github.ref>
@ ci.yml:72; (e) branches: [main] on the ci.yml push leg @ ci.yml:55. RANK: none is
irreversible — every one reverts with a single git revert of the eventual landing commit; (d)
and (e) are pure reversible scoping/grouping knobs and need no derivation. Top three by
consequence-if-wrong derived below.

RISK-VALUE: DERIVED — evidence-automerge enable-if login = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:96 — must equal the verify-desk App that authors Evidence PRs; kept in sync with EVIDENCE_AUTHOR @ :153 and sits in FRONT of an unchanged default-deny in-job guard (writes eligible=false first @ :159, re-reads PR author against EVIDENCE_AUTHOR @ :180 plus draft and paginated file-list checks). Drift is fail-safe both directions: narrowed the automerge lane goes silent and Evidence PRs wait for a human merge (the pre-lane state); widened the extra PR is declined by the unchanged in-job check — never widens automerge authority.
RISK-VALUE: DERIVED — ci/plugin-drift paths-ignore = [docs/**, changelog/**, CHANGELOG.md, STATUS.md] @ tools/ci-load/activation/ci.yml:56-66 (push and pull_request legs) and plugin-drift.yml:46 (pull_request leg only) — exactly the documentary paths no build/test/plugin job reads; GitHub skips a workflow only when EVERY changed file is ignored, so a mixed diff always runs in full. Rows 3 and 3b prove mixed/go-only/plugin-only diffs all still run and the assertion can go red. The two leak/security workflows carry no filter (row 11 dereference: the landing commit touches no .github/workflows/ file), so the required leak-sweep check is unaffected. Reversible.
RISK-VALUE: DERIVED — writer cancel conditioning = github.event_name == 'pull_request' @ tools/ci-load/activation/assay-statusgen.yml:61 and assay-qualgen.yml:62 (and ci.yml:75) — STATUS.md and QUALITY.md each have exactly one writer, the main regen job; conditioning cancel-in-progress to pull_request means only the write-nothing PR jobs (lint/render) can be superseded, and a main run — the record a merged commit builds — is never cancelled by the next merge. Reversible.

The five staged workflow files still await the human workflows-scope copy into .github/workflows/
(#1185, help wanted); the check:ci rows (3,3b,6,9,10) await the Linux hermetic witness (#1491).
No row is a pass on this darwin desk.

### Non-implementer verifier re-run — VERIFY: BLOCKED (activation still not landed; NEW: the staged assay-statusgen.yml copy has drifted behind live and would regress it if copied verbatim) — HELD at implemented — 2026-09-27 claude-opus-5-5-verifier (verify-desk dispatch), @ merged main 9585b4b6


Runner != implementer. Own detached worktree at merged main 9585b4b6, offline envelope (KUBECONFIG=/dev/null), read-only; no PR, no push, no status flip. The witness table above is the statusgen verifyrun record; its check:ci rows are could-not-run because the network-off sandbox is Linux-only and this host is darwin (#1491). The notes below are the direct, non-hermetic runs of every row — supporting evidence, not a substitute for the hermetic witness.

Per-row key output (direct runs, 2026-09-27):

- Row 1 — lookup resolves to PR #1746 (docs-only Evidence PR: one brief + the outcomes ledger). Literal command exit 0; output lists changelog-check, leaksweep-control, leaksweep-pattern, statusgen-board (all pull_request) — AND ci/push, ci/pull_request, plugin-drift/pull_request. Same with --limit 200. That is the documented BEFORE state, not an after-measurement: activation has not landed. The witness "pass" is exit-code only; the row's content expectation is not met, and cannot be until the copy lands.
- Row 2 — with PR set from row 1: head 818ad11c statuses = [leak-sweep]; rulesets = [leak-sweep, protect-main, protect-release-tags]; the leak-sweep ruleset is active and its required_status_checks context is leak-sweep; discriminator (no-such-check) = 0. Checked-clean, activation-independent. Note: in the witness's fresh subshell PR is unset (the brief abbreviates it "after row 1"), so the witness exit 0 rests on the trailing rulesets call alone — the witness row is weaker than it reads.
- Row 3 — exit 0, last line PASS; both staged workflows read paths-ignore [docs/**, changelog/**, CHANGELOG.md, STATUS.md]; mixed/go-only/plugin-only skipped=False, docs-only/status-regen skipped=True.
- Row 3b — mutant (skipped() outer all( changed to any( on line 83): exit 1, FAIL mixed: skipped=True (want False) for BOTH ci.yml and plugin-drift.yml, last line FAIL. Restored via checkout: exit 0 PASS; working tree clean.
- Row 4 — derived L = ef99c190 (a 2026-09-07 Go-test-tools merge, NOT an activation landing); diff --stat empty, exit 0. Vacuous as an after-measurement (no activation commit exists); it does show both leak workflows byte-unchanged since then.
- Row 5 — exit 0; assay-statusgen.yml:52 and assay-qualgen.yml:55 both still bare false (zero event-conditioned settings = BEFORE state). Also present now: pin-consistency.yml:50 bare true — a workflow added after this brief was authored, so it is not in the row's expected list (check-definition staleness to fold in when the row is re-run after landing; it is not a push-leg committer).
- Row 6 — TestWouldFire exit 0 (0.289s); TestZeroCI exit 0 (2.055s).
- Row 7 — with PR set: statusCheckRollup length 16 (≥ 4) on PR #1746 — informative only, pre-landing. Witness exit 1 is the same unset-PR subshell artifact as row 2 (gh pr view with an empty argument on a detached HEAD), not a defect in the change.
- Row 8 — exit 1, first line "tools/ci-load/activation/ci.yml and .github/workflows/ci.yml differ"; all five differ. This is the blocker stated mechanically.
- Row 9 — exit 0; five lines exactly as specified (ci: push branches [main] + four-entry paths-ignore, pull_request same, concurrency ci-<ref> with event-conditioned cancel; plugin-drift: paths-ignore on pull_request only, bare branches [main] on push; statusgen/qualgen: event-conditioned cancel; evidence-automerge triggers unchanged).
- Row 10 — exit 0, LINT: PASS, zero PROBLEM lines; the expected risk-files-crossread NOTICE for desk-supervision:09 fires (anticipated in the Review section).
- Row 11 — literal grep exit 1, no output (merged-tree scoping artifact: HEAD is the default base). Completed by dereference: landing commit 162c07b7 adds all of tools/ci-load/activation/ plus pathsemantics.py, the brief and the changelog fragment (CORROBORATED holds) and touches no zeroci.go, no flip.go and no .github/workflows/ file (the three out-of-scope routings hold at landing).

**What changed since the 2026-09-20 pass (last ledger receipt: held, 6/11).** (1) The blocker is unchanged — the five staged files are still not copied into .github/workflows/; #1185 is still OPEN, last updated 2026-09-16. (2) NEW, a real defect in the staged deliverable: tools/ci-load/activation/assay-statusgen.yml has drifted behind the live workflow. Its diff against .github/workflows/assay-statusgen.yml now carries, besides the intended cancel-in-progress edit, (a) the live changelog/** path trigger on both legs, added by #1257 — merged before the #1292 refresh but missed by it — and (b) the live auto-flip exit-policy header comment and error message rewritten by #1691 (2026-09-25). Copying the staged file verbatim, as the activation README instructs, would silently revert both. The other four staged files differ from live by exactly their intended edits (re-checked by diff). This is the same class #1292 fixed; it recurs because nothing binds the staged copies to live between refreshes. (3) The workflow set gained pin-consistency.yml (row 5 note above).

RISK-VALUE enumeration (fail-safe trigger fires: the prescribed change is under the risk-classed path .github/workflows/ while all four risk answers are no). Literals the diff introduces or changes: (a) paths-ignore = [docs/**, changelog/**, CHANGELOG.md, STATUS.md] @ tools/ci-load/activation/ci.yml:56 (push) and :62 (pull_request), plugin-drift.yml:46 (pull_request only); (b) enable-job if login = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:96; (c) cancel-in-progress = github.event_name == 'pull_request' @ tools/ci-load/activation/assay-statusgen.yml:61, assay-qualgen.yml:62, ci.yml:75; (d) concurrency group = ci-github.ref @ ci.yml:72; (e) push branches = [main] @ ci.yml:55. Rank: none is irreversible — each reverts with one git revert of the eventual landing commit; (d) and (e) are pure scoping knobs and need no derivation.

RISK-VALUE: DERIVED — evidence-automerge enable if login = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:96 — the automerge lane exists only for Evidence PRs, authored only by the verify-desk App (live lookup this pass returns PR #1746 by that author); the same literal is EVIDENCE_AUTHOR @ :153 in front of the unchanged default-deny guard (eligible=false written first @ :159, author re-read @ :180). Drift narrows the lane (Evidence PRs wait for a human merge) or is declined in-job — it never widens automerge authority.
RISK-VALUE: DERIVED — ci/plugin-drift paths-ignore = [docs/**, changelog/**, CHANGELOG.md, STATUS.md] @ tools/ci-load/activation/ci.yml:56,62 and plugin-drift.yml:46 — exactly the documentary paths no build/test/plugin job reads; GitHub skips only when EVERY changed file is ignored, and rows 3/3b (re-run this pass, mutation included) prove mixed/go-only/plugin-only diffs still run and the assertion can go red. The leak workflows carry no filter and the required leak-sweep check is unaffected (row 2 live).
RISK-VALUE: DERIVED — writer cancel conditioning = github.event_name == 'pull_request' @ tools/ci-load/activation/assay-statusgen.yml:61, assay-qualgen.yml:62, ci.yml:75 — STATUS.md and QUALITY.md each have one writer (the main regen job); conditioning on pull_request lets only the write-nothing lint/render runs be superseded, so a main run is never cancelled by the next merge. Caveat: the value is right, but the file carrying it (assay-statusgen.yml) is stale — see "What changed" (2).

VERIFY: BLOCKED — HELD at implemented. Direct runs: rows 2, 3, 3b, 6, 9, 10 checked-clean; row 11 by dereference; rows 1, 4, 5, 7, 8 remain unrunnable as after-measurements (human workflows-copy not landed, #1185). Hermetic witness: check:ci rows could-not-run on darwin (#1491). No row shows a defect in the landed change; the new staged-copy drift must be refreshed BEFORE the human copy, or the copy regresses #1257 and #1691.

### Non-implementer verifier re-run: 2026-10-02T21:46:26Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main cf31c32418ba49f93c679913813768542db1c072

Runner != implementer. Own detached worktree at the merged head, KUBECONFIG=/dev/null, read-only (no commit, no push, no forge write). Every row below was executed by hand on a darwin host; rows 1, 2 and 7 are read-only forge queries. Go rows ran under a throwaway HOME. Row 3b's mutation was applied to a scratch copy of the tools/ci-load tree rather than to the worktree file, so nothing in the worktree was modified or restored.


**Execution witness** (statusgen v1.0.31, verifyrun --brief ... --dry-run, nothing written): tool exit 2; 4 of 12 rows pass (1, 2, 4, 5), 2 fail (7, 8), 6 could-not-run (3, 6, 9, 10, 11: the check:ci network-off sandbox needs a Linux facility absent on darwin; 3b: prose-led command, first code span is an identifier). The witness is exit-code only, so it over- and under-reads against the hand runs: its pass on rows 1 and 5 is exit 0 on output that does not meet the Expect column; its pass on row 2 and fail on row 7 both come from PR being unset in a fresh per-row subshell (the brief abbreviates the lookup after row 1), not from the change.

**By hand: 7 of 12 rows meet their expectation with substance (2, 3, 3b, 6, 7, 9, 10); row 4 meets it literally but vacuously; rows 1, 5, 8 show the pre-activation state; row 11 cannot produce its block on merged main.**

**Has the verdict changed since the 2026-09-27 pass? No.** The five staged workflow files have still not been copied into the workflows directory; #1185 is still OPEN (last activity 2026-09-28). The inputs that changed on main since then are unrelated to activation:

- Rows 1, 5, 8 (previously failing/held): still not passing. Row 8 states it mechanically, all five files differ. No commit on main between 9585b4b6 and cf31c324 applies any of the five intended edits.
- Row 4 (previously vacuous): still vacuous. Its derived commit moved from ef99c190 to f92fbcd9 because #1813 edited the landed ci workflow for an unrelated reason.
- Row 7 (previously informative): 16 then, 21 now, on a different newest Evidence PR; still pre-activation.
- Row 11 (previously completed by dereference): unchanged; the landing commit 162c07b7 adds only the changelog fragment, the stream README row, this brief, the six files under tools/ci-load/activation and pathsemantics.py — it touches no zeroci.go, no flip.go and no landed workflow, so the CORROBORATED and out-of-scope routings hold at landing. Re-running the tool with the base set to that commit's parent is not a substitute: it diffs to today's HEAD and reports the two Go files as changed by later, unrelated work.

**Findings.**

1. NEW: the staged ci.yml has drifted behind live. #1813 (f92fbcd9, 2026-09-30) added to the landed ci workflow three go-test arms (tools/harnessgen, tools/harnesslint, tools/plugindrift), their explanatory comment, and a whole new harnesslint job. The staged copy was last refreshed 2026-09-17 (#1292) and has none of it. Copying it verbatim, as the activation README instructs, would silently delete a gating job.
2. STILL OPEN from 2026-09-27: the staged assay-statusgen.yml lacks the live changelog/** path trigger on both legs (#1257) and the two-tier auto-flip exit-policy comment and error text (#1691). Verbatim copy would revert both.
3. So two of the five staged files (ci, assay-statusgen) are now unsafe to copy as-is; plugin-drift, assay-qualgen and evidence-automerge differ from live by exactly their intended edits. The staged set must be refreshed against live BEFORE the human copy, and the copy should follow the refresh promptly — this is the third recurrence of the same staleness class.
4. Check-definition staleness to fold into the same refresh: row 5's expected list predates pin-consistency.yml (bare true, not a push-leg committer); row 1's list now also carries winparity and evidence-automerge legs the Expect column neither requires nor forbids; row 11 is unsatisfiable on merged main; rows 2 and 7 depend on a shell variable set in row 1, which the witness cannot carry.

**Risk-bearing values.** Trigger fires fail-safe: the prescribed change is under the workflows directory, a risk-classed path, with all four risk answers "no". Literals the diff introduces or changes:

- paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56 (push), :62 (pull_request); plugin-drift.yml:46 (pull_request only)
- enable-job if login = 'assay-verifier-app[bot]' @ tools/ci-load/activation/evidence-automerge.yml:96
- cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, assay-statusgen.yml:61, assay-qualgen.yml:62
- concurrency group = ci-${{ github.ref }} @ tools/ci-load/activation/ci.yml:72
- push branches = [main] @ tools/ci-load/activation/ci.yml:55

Rank: none is irreversible; each is undone by reverting the eventual landing commit. The last two are pure scoping knobs and rank last. The first three decide whether a check is asked at all, whether an automerge job starts, and whether a single-writer run can be cancelled, so they are derived:

RISK-VALUE: DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 and plugin-drift.yml:46 — these are the documentary paths no build, test or plugin job reads; the forge skips a workflow only when EVERY changed file is ignored, so a mixed diff always runs (rows 3 and 3b, mutation included, re-run this pass). The two leak workflows carry no filter and the required leak-sweep status is posted on a docs-only PR head (row 2, live). Caveat: the file carrying the value at ci.yml is stale (finding 1).
RISK-VALUE: DERIVED — enable-job if login = 'assay-verifier-app[bot]' @ tools/ci-load/activation/evidence-automerge.yml:96 — the lane exists only for Evidence PRs, which only the verifier App authors (row 1's lookup returns one); the same literal is EVIDENCE_AUTHOR @ :153 in front of the unchanged default-deny in-job guard, so drift either narrows the lane or is declined in-job, never widens merge authority.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/assay-statusgen.yml:61, assay-qualgen.yml:62, ci.yml:75 — the board and quality files each have one writer, the main-branch regen job; conditioning on pull_request lets only write-nothing lint/render runs be superseded, so a main run is never cancelled by the next merge. Caveat: the value is right but two of the three files carrying it are stale (findings 1, 2).

gate: model; status stays implemented. No row shows a defect in the reviewed change itself.

VERIFY: BLOCKED — the human copy of the five staged workflow files has still not landed (#1185, open), so rows 1, 5 and 8 show the pre-activation state and rows 4 and 7 are vacuous; additionally the staged ci.yml and assay-statusgen.yml have drifted behind live and must be refreshed before that copy.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Merged main ade741f44372ccdc0986c2b0973f621745fbced7. Runner != implementer. Own detached worktree at the merged head, KUBECONFIG=/dev/null, read-only: no commit, no push, no forge write. Expectations were derived from the brief's Verify table and the live tree BEFORE the earlier Evidence blocks were read. Rows 1, 2 and 7 are read-only forge queries, run in one shell so the row-1 lookup carries into rows 2 and 7. Row 3b mutated pathsemantics.py in place inside this worktree and restored it with git checkout; the worktree's only remaining change is the witness table that verifyrun appended to the brief. Go rows used targeted -run with -timeout 300s.

**Why this re-run.** The last receipt (blocked at cf31c3241, blocker medici-finance/assay#1185) went stale because three declared inputs changed on main:

- the landed ci workflow, #2064 (4fb10b705, 2026-10-03): adds a fifth job, desk-platform-compile. Its triggers and concurrency are unchanged (bare push and pull_request, no concurrency block), so the per-push fan-out this brief would cut is still in place, now at five self-hosted jobs per ci run, up from three when the brief was authored. Verdict unaffected. It widens the staged-copy drift: the staged ci.yml now lacks both the #1813 harnesslint job and arms and this new job.
- the landed statusgen-board workflow, #2148 (1654ba889, statusgen/06 deliverable 7): this change DOES touch per-push fan-out. (a) pull_request now lists types opened, synchronize, reopened and edited, so a title or body edit fires the workflow again. (b) A second PR-only job, corroborate, is a fail-closed guard and not a write-nothing lint. (c) The concurrency group is now one group per run for pull_request, so PR runs are never superseded or cancelled at all; main keeps the per-ref group with cancel false. Point (c) contradicts §Task 4's premise for this file, which is that the PR half "writes nothing and its superseded runs are answering about a head nobody will read". The live comment says a newer event (a title edit) must NOT cancel a pending synchronize or retarget run of the corroborate guard. The staged edit (per-ref group, cancel on pull_request) is now a design conflict, not only a stale copy. See finding 2.
- the staged evidence-automerge.yml, #2087 (347b2e755): the bash -e fix to the enable step was applied to the staged copy and the live file in the same commit. The staged copy still differs from live by exactly the intended job-level if: hunk. It does not touch fan-out and needs no action.


**By hand: 6 of 12 rows meet their expectation with substance (2, 3, 3b, 6, 9, 10). Rows 4 and 7 meet it literally but vacuously (row 7 measures the pre-activation rollup), so both are held. Rows 1, 5 and 8 show the pre-activation state. Row 11 cannot produce its block on merged main and is completed by dereference. No row shows a defect in the reviewed change itself.**

**Execution witness** (statusgen v1.0.31, statusgen verifyrun --brief on this brief, appended to the brief in this worktree). The witness checks exit codes only:


**verifyrun --check summary:** "brief-09-ci-fanout-per-push.md: 4 pass, 2 fail, 6 could-not-run/missing (of 12 Verify rows)" (exit 2). The exit-code-only witness reads differently from the hand runs in several places:

- Rows 3, 6, 9, 10 and 11 are could-not-run. The check:ci network-off sandbox needs `unshare --net`, which is Linux-only, and this host is darwin (medici-finance/assay#1800). The brief's blocker stays medici-finance/assay#1185.
- Row 3b is could-not-run because its command is written as prose: the first code span is the identifier skipped().
- Rows 1 and 5 show pass because they exited 0, but their output does not meet the Expect column.
- Row 2's pass and row 7's fail both happen because PR is unset in each row's fresh subshell (the brief sets it in row 1 and only abbreviates it afterwards). They do not reflect the change.

**Findings.**

1. STILL OPEN, and wider: the staged ci.yml has fallen further behind the live workflow. The live file now has five jobs: desk-platform-compile (#2064, new since the last pass), build-test, plugin-shell-suites, skillslint and harnesslint (#1813). The staged copy has only build-test, plugin-shell-suites and skillslint, and it also lacks #1813's go-test arms. Copying it verbatim, as the activation README says to do, would silently delete two gating jobs.
2. NEW, a design conflict as well as drift. The staged assay-statusgen.yml is now missing the live `edited` trigger type, the whole corroborate job, the GO_LINUX_AMD64_SHA256 pin and the per-run PR concurrency group, all added by #2148. It was already missing the changelog/** trigger (#1257) and the auto-flip exit-policy text (#1691). Beyond the drift, §Task 4's intended edit for this file (per-ref group, cancel-in-progress on pull_request) now cuts against #2148's stated design: PR runs of this workflow carry a fail-closed guard that a later event must not cancel. A refresh therefore cannot just rebase the one-line edit. Someone has to decide whether §Task 4 still applies to assay-statusgen.yml at all, or whether this file should leave the staged set. assay-qualgen.yml is unaffected; it still differs from live by exactly the intended edit.
3. plugin-drift, assay-qualgen and evidence-automerge still differ from live by exactly their intended edits (re-checked by diff). These three are safe to copy.
4. The fan-out arithmetic in the brief's Context is now an undercount, which helps the brief's case. ci runs five self-hosted jobs where the brief counted three, so the class-A ci/push plus ci/pull_request duplicate is 10 jobs per push, up from 6. statusgen-board now runs two PR jobs and also fires on PR edits. Row 7's minimum of 4 still holds: statusgen-board alone posts two check runs on a docs PR.
5. Some check definitions are stale and should be fixed in the same refresh. Row 5's expected list predates pin-consistency.yml. Row 11 cannot be satisfied on merged main. Rows 2 and 7 depend on a shell variable set in row 1, which the witness cannot carry over. Row 3b is written as prose, so the witness cannot execute it.

**Risk-bearing values.** The fail-safe trigger fires: the prescribed change sits under the workflows directory, which is a risk-classed path, and all four risk answers are "no". Literals the diff introduces or changes:

- paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56 (push), :62 (pull_request); plugin-drift.yml:46 (pull_request only)
- enable-job if login = 'assay-verifier-app[bot]' @ tools/ci-load/activation/evidence-automerge.yml:96
- cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, assay-statusgen.yml:61, assay-qualgen.yml:62
- concurrency group = ci-${{ github.ref }} @ tools/ci-load/activation/ci.yml:72; statusgen-board-${{ github.ref }} @ assay-statusgen.yml:60
- push branches = [main] @ tools/ci-load/activation/ci.yml:55

Rank: none of these is irreversible. Each one is undone by reverting the eventual landing commit. The group and branch literals are scoping knobs and rank last. The first three decide whether a check runs at all, whether an automerge job starts, and whether a run can be cancelled.

RISK-VALUE: DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 and plugin-drift.yml:46 — no build, test or plugin job reads these documentary paths. GitHub skips a workflow only when EVERY changed file is ignored, so a mixed diff always runs; rows 3 and 3b prove this this pass, mutation included. The leak workflows carry no filter, and the required leak-sweep status posts on a docs-only PR head (row 2, live, dereferenced to the active ruleset). Caveat: the file carrying the value at ci.yml is stale (finding 1).
RISK-VALUE: DERIVED — enable-job if login = 'assay-verifier-app[bot]' @ tools/ci-load/activation/evidence-automerge.yml:96 — the lane exists only for Evidence PRs, and only the verifier App authors them (row 1's lookup returns one). The same literal is EVIDENCE_AUTHOR @ :153, which sits in front of the unchanged default-deny in-job guard (eligible=false written first @ :159). Drift either narrows the lane or gets declined in-job. It never widens merge authority. #2087 changed the guard step's error handling, not its decision inputs.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/assay-qualgen.yml:62 and ci.yml:75 — each file has one writer or one build record on main, and conditioning on pull_request lets only PR runs be superseded, so a main run is never cancelled by the next merge. Caveat: the ci.yml file carrying it is stale (finding 1).
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the derivation the 2026-09-27 and 2026-10-02 passes gave ("the PR half writes nothing; superseded PR runs are stale") no longer matches the live workflow. Since #2148 the PR half runs the corroborate guard, and the live design keeps every PR run in its own group so no event cancels a pending guard run. Whether cancelling superseded PR runs is still right for this file is now a design question for the brief's owner or a refresh. A verifier cannot derive it.

gate: model; status stays implemented.

VERIFY: BLOCKED — the human copy of the five staged workflow files has still not landed. Blocker: medici-finance/assay#1185 (OPEN, last updated 2026-10-02T22:01:42Z). Until it lands, rows 1, 5 and 8 show the pre-activation state and rows 4 and 7 are vacuous. Before that copy happens, the staged ci.yml needs a refresh against live (finding 1). The staged assay-statusgen.yml needs a refresh AND a decision on whether §Task 4 still applies to it (finding 2). Copying either file as it stands would regress live gating.

### Non-implementer verifier re-run: 2026-10-11, assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian), merged main 251e9473928e6e8c8c5ffbd331833900331043f1

Admission binding (the same Verification-Attestation line sits under the witness table below): medici-finance/assay#2564 run=3402574cc19a6c3dde742ee05e944bed614563a7930a34701497a1f3a531211c source=251e9473928e6e8c8c5ffbd331833900331043f1 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=any

Admission: deskdispatch --check-verifier exited 0 for this home and brief before any row ran. Runner != implementer. Own detached home at the merged head, KUBECONFIG=/dev/null, read-only: no commit, no push, no forge write. Darwin host. Rows 1, 2 and 7 are read-only forge queries run in one shell, so the row-1 PR lookup carries into rows 2 and 7. Row 3b mutated pathsemantics.py line 83 in place and restored it with git checkout. Go rows used targeted -run with -timeout 300s; build output went to the Go cache outside the home. The home's only change is this Evidence block and the witness table verifyrun appended.

**Why this re-run.** Three commits since the last pass (ade741f44) touched declared inputs:

- 6015f60e4 (#2478) pins release.yml's artifact actions. No fan-out impact.
- 84cd9917e (#2503, board-writer Environment migration) rewrote the live AND staged evidence-automerge.yml identically. The workflow is now a default-branch poll (schedule plus workflow_dispatch) with no pull_request or pull_request_review trigger. The staged copy no longer carries §Task 5's job-level if: on the PR author, and the activation README's evidence-automerge row now reads "superseded by the main-only board-writer poll". The staged statusgen and qualgen copies gained environment: board-writer on their writer jobs.
- 251e94739 (#2540) grew the live assay-statusgen.yml by 431 lines: a forgeread/** path, an hourly schedule trigger, a reconcile job, and a three-way concurrency group (per-run for pull_request, a reconcile group for schedule, per-ref with cancel false for main).


**By hand: 6 of 12 rows meet their expectation with substance (2, 3, 3b, 6, 9, 10). Rows 4 and 7 meet it literally but vacuously, so both are held. Rows 1, 5 and 8 show the pre-activation state. Row 11 cannot produce its block on merged main and is completed by dereference. The filter semantics show no defect. The staged deliverable has drifted far enough from live that it cannot be applied as written (findings 2 to 4). That drift is a precondition on the human copy, not a failed row: rows 1, 5 and 8 would read the same with a current staged set, because only the copy produces the state they measure.**

**Execution witness** (statusgen v1.0.37, statusgen verifyrun --brief on this brief, appended in this home). The witness checks exit codes only:

Verification-Attestation: medici-finance/assay#2564 run=3402574cc19a6c3dde742ee05e944bed614563a7930a34701497a1f3a531211c source=251e9473928e6e8c8c5ffbd331833900331043f1 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=any

**verifyrun --check summary:** "brief-09-ci-fanout-per-push.md: 4 pass, 2 fail, 6 could-not-run/missing (of 12 Verify rows)" (exit 2). The exit-code-only witness reads differently from the hand runs in these places:

- Rows 3, 6, 9, 10 and 11 are check:ci and came back could-not-run. The network-off sandbox needs `unshare --net`, which is Linux-only, and this host is darwin (medici-finance/assay#1800). All five were run by hand above, and their results are the hand rows.
- Row 3b is could-not-run because its command is written as prose: the first code span is the identifier skipped(). It was run by hand above.
- Rows 1 and 5 show pass because they exited 0, but their output does not meet the Expect column.
- Row 2's pass and row 7's fail both happen because PR is unset in each row's fresh subshell (the brief sets it in row 1 and only abbreviates it afterwards). Neither reflects the change.

**Findings.**

1. STILL OPEN: the human copy of the staged workflow set has not landed. medici-finance/assay#1185 is OPEN and has not been updated since 2026-10-02T22:01:42Z.
2. WIDER (#1187, #1922): the staged assay-statusgen.yml is now 615 diff lines behind live. Live has five jobs (lint, corroborate, regen, model-autoflip, reconcile), an hourly schedule trigger, an edited PR type, a forgeread/** path and a three-way concurrency group. The staged copy has three jobs (lint, regen, model-autoflip) and none of the rest. A verbatim copy would delete the fail-closed corroborate guard (#2148) and the hourly reconcile job and its schedule trigger (#2540). The design conflict recorded on 2026-10-04 still stands and is now sharper: live deliberately gives every PR run its own group, so no event cancels a pending corroborate run, and gives schedule runs a group of their own. §Task 4's per-ref, cancel-on-pull_request edit for this file needs an owner decision before any refresh.
3. STILL OPEN: the staged ci.yml (141 diff lines from live) still lacks the desk-platform-compile (#2064) and harnesslint (#1813) jobs. A verbatim copy would delete two gating jobs.
4. NEW: §Task 5 is superseded. #2503 turned evidence-automerge into a default-branch poll (schedule plus workflow_dispatch) with no PR trigger. The staged copy now equals live byte for byte, and the job-level author if: literal no longer exists anywhere. The brief's Class A row for evidence-automerge and the 11-job term in its derivation were delivered by a different change. A refresh should drop evidence-automerge from the staged set and from row 8, where it now passes trivially.
5. NEW: winparity.yml was added after authoring. It has a bare push plus pull_request trigger, no concurrency block, and runs on medici-builder-public. That is the same per-push duplicate shape §Task 2 removes from ci.yml, and row 1 shows it firing twice on a docs-only Evidence PR (winparity/push and winparity/pull_request). The staged set does not cover it, so any refresh of the fan-out arithmetic should account for it.
6. plugin-drift and assay-qualgen still differ from live by exactly their intended edits (re-checked by diff). These two are safe to copy as they stand.
7. Check-definition defects are unchanged (#1922, #1915). Rows 2 and 7 depend on a shell variable set in row 1. Row 3b is written as prose. Row 11 cannot pass on merged main without --base. Row 5's expected list predates pin-consistency.yml.

**Risk-bearing values.** The fail-safe trigger fires: the prescribed change sits under the workflows directory, which is a risk-classed path, and all four risk answers are "no". Literals the staged diff introduces or changes at this commit:

- paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56 (push) and :62 (pull_request); plugin-drift.yml:46 (pull_request only)
- push branches = [main] @ tools/ci-load/activation/ci.yml:55
- concurrency group = ci-${{ github.ref }} @ tools/ci-load/activation/ci.yml:72; statusgen-board-${{ github.ref }} @ assay-statusgen.yml:60
- cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, assay-statusgen.yml:61, assay-qualgen.yml:62
- WITHDRAWN since the last pass: the evidence-automerge job-level if: login literal is no longer in the staged set (finding 4). EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89 and :187 is identical to live and is not introduced by this brief's diff.

Rank: none of these is irreversible. Each one is undone by reverting the eventual landing commit. The group and branch literals are scoping knobs and rank last. paths-ignore decides whether a check runs at all, and cancel-in-progress decides whether a run can be cancelled.

RISK-VALUE: DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 and plugin-drift.yml:46 — no build, test or plugin job reads these documentary paths. GitHub skips a workflow only when EVERY changed file is ignored, so a mixed diff always runs; rows 3 and 3b prove this on this pass, mutation included. The leak workflows carry no filter, and the required leak-sweep status posts on a docs-only PR head (row 2, live, dereferenced to the active ruleset). Caveat: the ci.yml copy that carries the value is stale (finding 3).
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/assay-qualgen.yml:62 and ci.yml:75 — each file has one writer or one build record on main. Conditioning on pull_request means only PR runs can be superseded, so a main run is never cancelled by the next merge. Caveat: the ci.yml copy that carries it is stale (finding 3).
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the live workflow now runs a fail-closed corroborate guard on PRs and an hourly reconcile on schedule, and keeps each in its own group so that neither is displaced. The derivation earlier passes gave ("the PR half writes nothing") no longer matches the live file. Whether cancelling superseded PR runs is still right here is a design decision for the brief's owner (finding 2), and a verifier cannot derive it.

gate: model; status stays implemented.

VERIFY: BLOCKED — on the human workflows-copy, medici-finance/assay#1185 (open). Rows 1, 5 and 8 do not meet their Expect because that copy has not landed, so they show the pre-activation state; rows 4 and 7 stay vacuous (held) until it lands, and row 11 is completed by dereference only (#1915). Before the copy, the staged ci.yml and assay-statusgen.yml need a refresh, because as written they would delete live gating jobs (findings 2 and 3; #1187, #1922), and §Task 5 is superseded by #2503 (finding 4). The filter semantics themselves pass (rows 3, 3b, 6, 9), as does the required-check dereference (row 2). Status stays implemented.

### Non-implementer verifier re-run: 2026-10-15, assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk), merged main 44054ca3756857c34eb818601a4ddcb19a7b4da5

Verification-Attestation: medici-finance/assay#2995 run=6abc3ddbf6755082071c7a3a527019134acc47c5f76e088051baa6cf2a1993ea source=44054ca3756857c34eb818601a4ddcb19a7b4da5 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=any

Admission: deskdispatch --check-verifier exited 0 for this home and brief before any row ran. Runner != implementer. Own detached home at the merged head, KUBECONFIG=/dev/null, Darwin host, started 2026-10-15T02:50:05Z. No commit, no push, no forge write. Rows 1, 2 and 7 are read-only forge queries made with the verifier App's installation token; rows 2 and 7 re-run row 1's PR lookup first, because each row runs in its own shell. Row 3b mutated line 83 of the semantics script with a portable perl in-place edit and restored it with git checkout. Go rows used the Go build cache outside the home. Row 9 needs PyYAML, which the default python3 on this host lacks, so a scratch PATH entry outside the home pointed python3 at a Python 3.14.8 interpreter that has PyYAML 6.0.3; the command text is unchanged. The home's only change is this Evidence block.

**Grounding (written from the brief before reading any diff).** Once activation lands, main should show: ci.yml with push scoped to main, the four-entry documentary paths-ignore on both legs and a ci-ref concurrency group whose cancel is conditioned on pull_request; plugin-drift.yml with that paths-ignore on the pull_request leg only; statusgen and qualgen with an event-conditioned cancel; both leak workflows byte-identical across the landing; and a docs-only Evidence PR whose runs include the four unfiltered checks and no ci or plugin-drift run. On this head the live ci.yml still has a bare push trigger and no concurrency block, so activation has not landed. That is the same human-copy blocker as before (medici-finance/assay#1185, open, last updated 2026-10-14T15:04:47Z).

**Delivering change.** The implementation is commit 162c07b75, merged by medici-finance/assay#458 (merge dfbd883d58f18a00c36e665f860e69507044219f, 2026-09-05). It touches 11 files: the changelog fragment, the stream README, this brief, the activation set (README, five workflows, ci-load.diff) and pathsemantics.py. A later refresh of three staged copies was merged by medici-finance/assay#1292 (merge e4a4b52bd89ccae7c9b8ac8701f0c6a8eb96eedb).


**Tally: 6 of 12 rows meet their expectation with substance (2, 3, 3b, 6, 9, 10). Row 7 meets its bound only vacuously and is held. Rows 1, 5 and 8 show the pre-activation state. Row 4 now prints a line, because its derived landing commit is an unrelated Go bump. Row 11 cannot produce its block on merged main and is completed by dereference. No row shows a defect in the staged filter semantics.**

**Findings (changes since the 2026-10-11 pass).**

1. STILL OPEN: the human copy has not landed (medici-finance/assay#1185, open).
2. NEW, and it bears on the risk value: the live ci.yml harnesslint job (#1813, added after authoring, absent from the staged copy) reads docs/streams/harness-portability/README.md as its vocabulary input. The brief's derivation for the ci paths-ignore says no ci job reads docs/, and that no longer holds against live. A refreshed ci.yml that keeps docs/** in paths-ignore would let a docs-only PR change harnesslint's vocabulary with no ci run on the PR or on the main push. Any refresh must keep harnesslint firing when that file changes.
3. WIDER: the staged ci.yml lacks the desk-platform-compile and harnesslint jobs and pins GO_VERSION 1.25.0 against live 1.27.2. A verbatim copy would delete two gating jobs and downgrade Go. The staged assay-statusgen.yml is 647 changed lines behind live: it lacks corroborate, reconcile and the schedule trigger. Live also deliberately gives each pull_request run its own group with cancel false, which conflicts with §Task 4's per-ref, cancel-on-pull_request edit.
4. NEW: the staged evidence-automerge.yml has drifted again. #2695 added a clean-merge completion step and contents/pull-requests write to the live enable job only, so a verbatim copy would revert #2695. §Task 5's author if: was already superseded by #2503.
5. NEW, check-definition: row 4 derives "the landing commit" as the last commit to touch ci.yml. Any unrelated ci.yml edit moves that anchor, and on this head it picks #2707, whose Go bump also touched leaksweep-control.yml. The row needs a fixed landing anchor (for example, the commit that makes ci.yml byte-equal to the staged copy).
6. UNCHANGED: winparity.yml still fires on both push and pull_request for a docs-only Evidence PR (row 1), which is the duplicate shape §Task 2 removes from ci. The staged set does not cover it. Row 5's expected list predates pin-consistency.yml and truth-suite.yml. Rows 2 and 7 depend on row 1's shell variable. Row 3b is prose-led. Row 11 needs --base on merged main.

**Risk-bearing values.** The fail-safe trigger fires: the prescribed destination is the workflows directory, a risk-classed path for this repo (the lint's risk-files cross-read notice), and all four risk answers are "no". Literals the staged diff introduces or changes at this head:

- paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56 (push) and :62 (pull_request); tools/ci-load/activation/plugin-drift.yml:46 (pull_request only)
- push branches = [main] @ tools/ci-load/activation/ci.yml:55
- concurrency group = ci-${{ github.ref }} @ tools/ci-load/activation/ci.yml:72
- concurrency group = statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60
- cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, assay-statusgen.yml:61, assay-qualgen.yml:62

Rank: none is irreversible. Each is undone by reverting the eventual landing commit. The group and branch literals are scoping knobs and rank last. paths-ignore decides whether a check runs at all, and cancel-in-progress decides whether a run can be cancelled, so those two rank first.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the skip semantics are proven this pass (rows 3 and 3b, mutation included), and the leak legs and the required leak-sweep status stay unfiltered (rows 2 and 4). But the brief's justification, that no ci job reads documentary paths, is refuted against live ci.yml: harnesslint reads docs/streams/harness-portability/README.md (finding 2). The value cannot be derived as right for the file it will be copied onto until the refresh carves that input out.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — the live plugin-drift.yml reads no docs/, changelog/, CHANGELOG.md or STATUS.md path; the filter is on the pull_request leg only; the push-main rot-detection leg stays unfiltered (row 9). A PR touching only those paths cannot bump a plugin pin.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and assay-qualgen.yml:62 — each file has one build record or one writer on main. Conditioning the cancel on pull_request means only superseded PR runs are cancelled, so a main run is never cancelled by the next merge. Caveat: the ci.yml copy that carries this value is stale (finding 3).
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — live runs a fail-closed corroborate job on PRs and an hourly reconcile, and gives each a group of its own with cancel false. The "PR half writes nothing" derivation no longer describes the live file. Whether cancelling superseded PR runs is still right here is the brief owner's design call (finding 3).

gate: model; status stays implemented. Finished 2026-10-15T03:43:13Z.

**VERIFY: BLOCKED** — human-action: the workflows copy has not landed (medici-finance/assay#1185, open). Rows 1, 5 and 8 show the pre-activation state, row 7 is vacuous, and row 4's derived anchor names an unrelated commit. Before that copy, the staged ci.yml, assay-statusgen.yml and evidence-automerge.yml need a refresh, because a verbatim copy would delete live jobs and steps. The ci paths-ignore also needs a carve-out for harnesslint's vocabulary input (findings 2 to 4). The filter semantics (rows 3, 3b, 6, 9), the required-check dereference (row 2) and the lint (row 10) pass.

### Non-implementer verifier re-run: 2026-10-21, assay-verifier-app[bot] (claude-opus-5-5 verifier), merged main 5d7f06fb957f7691fdac55c7ecb667165fb9556f

Verification-Attestation: medici-finance/assay#3942 run=52f53614f12054009bf909d7bab8bfdb8068b860f58dccc6253179177f4b527b source=5d7f06fb957f7691fdac55c7ecb667165fb9556f brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong

Admission: deskdispatch --check-verifier exited 0 for this home and brief before any row ran. Runner is not the implementer. Own detached home at the merged head, KUBECONFIG=/dev/null, started 2026-10-21T19:43Z. No commit, no push, no forge write. Every check:ci row (3, 3b, 6, 9, 10, 11) ran network-off in a local container (docker run --network none, image assay-verify:go1.27-py, go1.27.2 linux/arm64, PyYAML 6.0.2, GOPROXY=off, GOTOOLCHAIN=local), with the home mounted at its own path, the shared git directory and the Go module cache mounted read-only, the build cache in a scratch directory outside the home, and the desk roster file mounted read-only because the lint refuses without it (exit 5, "no roster configured", on the first attempt). A probe from inside the container to the Go module proxy failed with curl exit 6, so the network was off. Rows 1, 2 and 7 are read-only forge queries made with the verifier App's installation token; rows 2 and 7 re-run row 1's PR lookup first. Rows 4, 5 and 8 are local git, grep and diff on the host. Row 3b mutated line 83 with a perl in-place edit and restored it with git checkout. The home's only change is this Evidence block.

**Grounding (written from the brief before reading any diff).** Once activation lands, main should show ci.yml with push scoped to main, the four-entry documentary paths-ignore on both legs and a ci-ref concurrency group with the cancel conditioned on pull_request; plugin-drift.yml with that paths-ignore on the pull_request leg only; statusgen and qualgen with an event-conditioned cancel; both leak workflows byte-identical across the landing; and a docs-only Evidence PR whose runs include the four unfiltered checks and no ci or plugin-drift run. On this head the live ci.yml still has a bare push trigger and no concurrency block, and all five staged copies differ from the live files, so activation has not landed. The blocker is unchanged: medici-finance/assay#1185, open, last updated 2026-10-14T15:04:47Z.

**Delivering change.** Commit 162c07b75, merged by medici-finance/assay#458. git show --stat on it lists no zeroci.go, no flip.go and no file under the workflows directory.


**Tally: 6 PASS (2, 3, 3b, 6, 9, 10), 0 FAIL, 6 could-not-check (1, 4, 5, 7, 8, 11).** No row shows a defect in the staged filter semantics.

**Findings (changes since the 2026-10-15 pass).**

1. NEW, and it changes the safety argument: the leak-sweep ruleset now requires build-test and changelog as well as leak-sweep (row 2 dereference; ruleset updated 2026-10-19). build-test is a ci.yml job. The brief's fact "leak-sweep is the ONLY required status check" and its claim that no workflow is a required check no longer hold. If the staged ci.yml lands as written, a docs-only pull request (the Evidence lane) never starts build-test, so a required check never reports, and every such pull request is blocked from merging. That breaks the ground rule "no required check acquires a condition". The ci paths-ignore must not be activated until this is resolved, either by dropping build-test from the required set or by giving docs-only pull requests a build-test result some other way.
2. STILL OPEN: the human copy has not landed (medici-finance/assay#1185, open).
3. CARRIED (2026-10-15 findings 2 to 4, re-confirmed by row 8 on this head): all five staged copies differ from live. The live ci.yml has desk-platform-compile and harnesslint jobs that the staged copy lacks, and harnesslint reads a docs/streams file, so a verbatim copy would delete gating jobs. A refresh is needed before any copy.
4. CARRIED, check-definition: row 4's anchor (last commit to touch ci.yml) moves with every unrelated ci.yml edit; on this head it is 97b29e615. Row 11 needs an explicit --base on merged main. Row 5's expected list predates pin-consistency.yml and truth-suite.yml, and docker-publish no longer carries a setting. winparity.yml still fires on both push and pull_request for a docs-only Evidence PR (row 1).

**Risk-bearing values.** The fail-safe trigger fires: the prescribed destination is the workflows directory, a risk-classed path for this repo (risk-files cross-read notice), and all four risk answers are "no". Literals the staged diff introduces or changes at this head:

- paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56 (push) and :62 (pull_request); tools/ci-load/activation/plugin-drift.yml:46 (pull_request only)
- push branches = [main] @ tools/ci-load/activation/ci.yml:55
- concurrency group = ci-${{ github.ref }} @ tools/ci-load/activation/ci.yml:72
- concurrency group = statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60
- concurrency group = quality-report-${{ github.ref }} @ tools/ci-load/activation/assay-qualgen.yml:61
- cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, assay-statusgen.yml:61, assay-qualgen.yml:62

Rank: none is irreversible; each is undone by reverting the eventual landing commit. The group and branch literals are scoping knobs and rank last. paths-ignore decides whether a check runs at all, and cancel-in-progress decides whether a run can be cancelled, so those two rank first.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the skip semantics are proven this pass (rows 3 and 3b, mutation included). But the value is refuted for the repo it would be copied into: build-test from ci.yml is now a required check (finding 1), so this filter would leave docs-only pull requests unmergeable, and harnesslint reads a docs/streams input (finding 3). It cannot be derived as right until both are resolved.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — no plugin-drift job reads those paths, the filter is on the pull_request leg only, the push-main rot-detection leg stays unfiltered (row 9), and no plugin-drift check is in the required set (row 2). A PR touching only those paths cannot bump a plugin pin.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and assay-qualgen.yml:62 — each file has one build record or one writer on main. Conditioning the cancel on pull_request means only superseded PR runs are cancelled, so a main run is never cancelled by the next merge. Caveat: the ci.yml copy that carries this value is stale (finding 3).
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the live file runs a fail-closed corroborate job on PRs and an hourly reconcile, each with its own group and cancel false, so the "PR half writes nothing" derivation no longer describes it. That is the brief owner's design call (finding 3).

gate: model; status stays implemented.

**VERIFY: BLOCKED** — 6 PASS (rows 2, 3, 3b, 6, 9, 10), 0 FAIL, 6 could-not-check (rows 1, 4, 5, 7, 8, 11): the workflows copy has not landed (medici-finance/assay#1185, open). NEW: build-test is now a required check, so the staged ci.yml paths-ignore must not be copied as written (finding 1).

### Non-implementer verifier re-run: 2026-10-22, verifier App (claude-opus-5-5 verifier, strong tier), merged main 05dc9fbc88f2b1b23cd78bebc8634c564327eca4

Admission: deskdispatch --check-verifier exited 0 for this home and brief before any row ran (binding below, carried from the witness). The runner is not the implementer. Own detached home at the merged head, which equals the forge's main at the time of the run; KUBECONFIG=/dev/null; started 2026-10-22T02:58Z. No commit, no push, no forge write. The execution witness below was written first, by statusgen verifyrun in write mode, from this home on a clean tree; its rows, stamps and attestation line are exactly as the tool wrote them. Every word of prose in this section was added after it.
Verification-Attestation: medici-finance/assay#4039 run=e613a5db647e4896a5b2178afd858a147d8b1e810a54c57886c27422064d4923 source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong

**Reading the witness above.** Rows 3, 3b, 6, 9, 10 and 11 are could-not-run in the witness: the check:ci rows need the Linux network sandbox and this host is darwin, and row 3b's Command cell is prose-led. Rows 2 and 7 shorten the PR lookup to $PR. verifyrun runs each row in its own fresh subshell, so PR was empty in both. Row 7's exit 1 is gh pr view refusing an empty argument. Row 2's exit 0 comes from its last command, the ruleset list, so the status-list assertion was never exercised. Neither row is an observed acceptance result. Row 1's exit 0 does not settle its Expect, which is a test of what the list contains. Row 4's exit 0 with empty output uses a derived anchor of 43ebc10a2, an unrelated ci.yml edit and not a landing. Row 5's exit 0 reads the state before activation. Row 8's exit 1 shows the staged copies still differ from the live files. **No row is credited on the witness alone.** Every MET row below rests on a hand run.

**Hand runs (prose only; no witness credit).** The forge rows (1, 2, 7) were read on the host with the verifier App's installation token. Each read was run in one shell, so the PR lookup carried through. The check:ci rows (3, 3b, 6, 9, 10, 11) ran in a local container: docker run --network none, image assay-verify:go1.27-py (go1.27.2 linux/arm64, PyYAML 6.0.2, git 2.47.3), GOPROXY=off and GOTOOLCHAIN=local. The home and the shared git directory were mounted read-only at their own paths and the Go module cache read-only. HOME and the build cache were in a scratch directory outside the home. The desk roster file was mounted read-only for the lint. From inside the container, curl to the Go module proxy exited 6, so the network was off.

- Row 1: the lookup resolved PR #4036 (open draft, created 2026-10-22T02:50:53Z, one file under docs/streams). List = changelog-check/pull_request, ci/pull_request, inbound-triage/pull_request_target, leaksweep-control/pull_request, leaksweep-pattern/pull_request, plugin-drift/pull_request, statusgen-board/pull_request. All four required entries are present. ci/push is now absent, because live ci.yml scopes push to main (see finding 1). ci/pull_request and plugin-drift/pull_request are still present. could-not-check: the staged activation has not landed, so the after-measurement does not exist yet.
- Row 2: head bb3b52a25 statuses = ["leak-sweep"]. Rulesets = ["leak-sweep","protect-main","protect-release-tags"]. Dereferenced per id: leak-sweep is active, targets branch ~DEFAULT_BRANCH, and requires leak-sweep, build-test and changelog (updated 2026-10-19). protect-main and protect-release-tags require no checks. Discriminator = 0. MET.
- Row 7: exit 0; 26 on PR #4036. The bound of at least 4 is met, but only on the pre-activation fan-out. could-not-check: the post-filter minimum is not tested.
- Row 3: exit 0, last line PASS. For both ci.yml and plugin-drift.yml the list read from the staged copy is docs/**, changelog/**, CHANGELOG.md, STATUS.md. mixed, go-only and plugin-only print "ok" with skip result False (want False). docs-only and status-regen print "ok" with skip result True (want True). MET.
- Row 3b: the mutation (line 83, all( to any() was applied to a scratch copy of the tools/ci-load directory, so the home was never modified. The script resolves its inputs relative to its own directory, so the copy reads the same staged files. Mutant: exit 1; both workflow blocks print "FAIL mixed" with skip result True (want False); last line FAIL. The home's unmodified script then exits 0 with last line PASS. MET.
- Row 6: exit 0 twice ("ok ... deskboard 0.029s", then "ok ... 0.380s"). With -v, TestWouldFire shows 16 RUN lines and TestZeroCI shows 16 PASS lines, so neither pass is vacuous. MET.
- Row 9: exit 0, five lines. ci.yml: push has branches ['main'] plus the four-entry paths-ignore; pull_request has the same paths-ignore; group ci-ref; cancel conditioned on github.event_name == 'pull_request'. plugin-drift.yml: paths-ignore on pull_request, bare branches ['main'] on push, cancel True. assay-statusgen.yml and assay-qualgen.yml: cancel event-conditioned. evidence-automerge.yml: schedule plus workflow_dispatch, group evidence-automerge-main, cancel False. MET.
- Row 10: echo prints 0; last line "LINT: PASS"; zero lines beginning PROBLEM. The lint ran over the home with the witness block present. Four NOTICE lines name this brief: row 11 consumer-delivery-range, row 3b prose-led-command, and row 6 gotest-run-vacuous twice. The risk-files cross-read notice also names it. No line names a file under tools/ci-load. MET.
- Row 11: grep exit 1, no output. The tool now prints this brief's block, because the uncommitted witness edit counts as a diff. It prints the block under the full id assay:assay:desk-supervision:09, which the pattern desk-supervision/09 does not match. At the default base (HEAD) all four entries are UNCHECKED as "unchanged since the merge-base". could-not-check: check-definition. Supplemental, no credit: with --base 162c07b75^ and --brief assay:assay:desk-supervision:09 the tool exits 1. activation/*.yml is CORROBORATED. zeroci.go and flip.go are DISPROVED by later, unrelated changes inside the window. leak-sweep is UNCHECKED.

**Tally: 12 rows. 6 MET (2, 3, 3b, 6, 9, 10), all on hand runs. 0 FAIL. 6 could-not-check (1, 4, 5, 7, 8, 11).** No row shows a defect in the staged filter semantics.

**Findings (changes since the 2026-10-21 pass).**

1. NEW: medici-finance/assay#3971 merged 2026-10-22 (Issue: medici-finance/assay#3939, open) and changed live ci.yml without this brief's staged copy. Commit 97ce76bfa scopes push to main. The live file now has a concurrency group keyed on the pull-request number, or on the sha for push, with cancel conditioned on pull_request. Commit f73487b96 deliberately keeps build-test, a required check, and the jobs that read docs running on verifier docs-only pull requests. That is the opposite of the staged ci.yml paths-ignore. The ci.yml half of this brief is now partly delivered by other work and partly contradicted by the live required-check design. Whether that half is retired or re-scoped is the brief owner's call: medici-finance/assay#1185, medici-finance/assay#1187.
2. STILL OPEN: the human copy has not landed (medici-finance/assay#1185, open). All five staged copies differ from live (row 8). The staged evidence-automerge.yml is a schedule-only copy behind live, and it no longer carries the Task 5 job-level if: at all (medici-finance/assay#1187, open).
3. CARRIED, check-definition (medici-finance/assay#1922, medici-finance/assay#1915, both open). Row 4's anchor moves with every ci.yml edit; on this head it is 43ebc10a2. Row 11 needs an explicit --base on merged main, and its grep pattern does not match the id the tool prints. Rows 2 and 7 depend on $PR from row 1, which a per-row witness subshell never has. Row 3b is prose-led.

**Risk-bearing values.** The fail-safe trigger fires: the prescribed destination is the workflows directory, a risk-classed path here (risk-files cross-read notice), while all four risk answers are "no". Literals the staged diff introduces or changes, or that the Deliverables name, at this head:

- paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56 (push) and :62 (pull_request); tools/ci-load/activation/plugin-drift.yml:46 (pull_request only)
- push branches = [main] @ tools/ci-load/activation/ci.yml:55
- concurrency group = ci-${{ github.ref }} @ tools/ci-load/activation/ci.yml:72
- concurrency group = statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60
- concurrency group = quality-report-${{ github.ref }} @ tools/ci-load/activation/assay-qualgen.yml:61
- cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, assay-statusgen.yml:61, assay-qualgen.yml:62
- EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89 and :187 (the authority binding Task 5 names; the job-level if: literal is absent from the staged copy at this head)

Rank: none is irreversible; reverting the eventual landing commit undoes each. The group and branch literals are scoping knobs and rank last. paths-ignore decides whether a check runs at all, and cancel-in-progress decides whether a run can be cancelled, so those two rank first, followed by the authority binding.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — rows 3 and 3b prove the skip semantics, mutation included. The value itself is refuted for the repo it would be copied into: build-test from ci.yml is a required check (row 2), and live ci.yml now deliberately runs build-test and the jobs that read docs on docs-only pull requests (finding 1).
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — the filter is on the pull_request leg only. The push-main rot-detection leg stays unfiltered (row 9). No plugin-drift check is in the required set (row 2). A pull request that touches only those four paths cannot bump a plugin pin.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and assay-qualgen.yml:62 — each file has one main-branch record or writer. Conditioning the cancel on pull_request cancels only superseded pull-request runs, never a main run. Live ci.yml now carries the same condition from other work (finding 1).
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — live assay-statusgen.yml still reads false (row 5). Its pull-request side has changed since staging, so the "pull-request half writes nothing" derivation no longer clearly describes it. That is the brief owner's design call (medici-finance/assay#1187).
RISK-VALUE: DERIVED — EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89,187 — this is the verifier role's App in the roster, and the Evidence lane opens its pull requests under it (PR #4036, row 1). Per Task 5, any drift fails safe: narrowed, the lane goes quiet; widened, the in-job guard declines. The staged file as a whole is stale against live (finding 2).

gate: model; status stays implemented.

**VERIFY: BLOCKED** — 6 MET (rows 2, 3, 3b, 6, 9, 10; all on hand runs, none on the witness alone), 0 FAIL, 6 could-not-check (rows 1, 4, 5, 7, 8, 11). The workflows copy has not landed (medici-finance/assay#1185, open), and the staged copies are stale (medici-finance/assay#1187, open). The row definitions for 2, 4, 7, 11 and 3b are covered by medici-finance/assay#1922 and medici-finance/assay#1915, both open. NEW: medici-finance/assay#3971 changed live ci.yml separately (finding 1).

### Rework addendum: 2026-10-22, verifier App (claude-opus-5-5 verifier, strong tier), merged main 05dc9fbc88f2b1b23cd78bebc8634c564327eca4

This addendum supersedes the tally, the per-row credit and the blocker citations of the section above (its Tally line, finding 3 and its VERIFY line). The witness table and attestation line above are unchanged and remain the only execution witness for this pass. Admission: deskdispatch --check-verifier exited 0 for this home and brief before and after this addendum was written, with the same binding as the attestation line above (issue #4039, run e613a5db, source 05dc9fbc).

**Credit rule for this addendum.** A row is credited only on the tool-written witness above. No row is credited from a hand run. The hand runs below are supplemental records with no credit.

**Container witness attempt.** `statusgen verifyrun --brief docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md --sandbox container-netns --dry-run`, run from this home inside `docker run --network none`, exited 2 with "pre-work verifier admission failed; no Verify rows executed". Admission reads the forge record, and a network-off container cannot reach the forge. This is tracked on medici-finance/assay#2665 and medici-finance/assay#1800, both open; medici-finance/assay#3216 (open) records the same gap for a sibling brief. The refusal was taken as a stop for that path. No witness was produced outside admission. So the check:ci rows (3, 3b, 6, 9, 10, 11) stay could-not-run, exactly as the witness above records them.

**Supplemental hand runs (not witness output, no credit).** Environment for rows C1 to C18: image `assay-verify:go1.27-py`, a local build with no registry digest, image ID sha256:9951b77a257fc55634647f7f32973acf9dbf36cde67e37532ba53c6d5e828615 (Debian 13 golang 1.27.2 arm64 base plus apt layers; inside, go1.27.2 linux/arm64, PyYAML 6.0.2, git 2.47.3). Invocation: `docker run --rm --network none -v <home>:<home>:ro -v <git-common-dir>:<git-common-dir>:ro -v <go-mod-cache>:/gomod:ro -v <scratch>/gocache:/gocache -v <scratch>/home:/vhome -v <scratch>/bin:/vbin:ro -v <roster-file>:/vhome/.config/assay/roster.env:ro -e HOME=/vhome -e GOMODCACHE=/gomod -e GOCACHE=/gocache -e GOPROXY=off -e GOTOOLCHAIN=local -e KUBECONFIG=/dev/null -e GIT_CONFIG_COUNT=1 -e GIT_CONFIG_KEY_0=safe.directory -e GIT_CONFIG_VALUE_0='*' -w <home> assay-verify:go1.27-py <command>`. Inside the container, curl to the Go module proxy exited 6, and only the loopback and a downed tunnel interface were present. The statusgen binary on PATH was built from tag v1.0.54 (commit 0f6d392a), sha256 e551bc2f7147ecc2f4384e8b2609df864f926f390212127fbd7e8f828c8091df. Commands ran from the home root, which was mounted read-only, between 03:43:41Z and 03:44:30Z. The forge reads F1 to F4 ran in one host shell between 03:42:23Z and 03:42:28Z, using the verifier App's installation token.

- F1 (row 1): command `PR=$(gh pr list --repo medici-finance/assay --state all --author 'assay-verifier-app[bot]' --limit 1 --json number --jq '.[0].number'); B=$(gh pr view "$PR" --repo medici-finance/assay --json headRefName --jq .headRefName); gh run list --repo medici-finance/assay --branch "$B" --json workflowName,event --jq '[.[]|"\(.workflowName)/\(.event)"]|sort|unique'`; exit 0; observed: PR 4055 (draft, one docs file); changelog-check, ci, leaksweep-control, leaksweep-pattern, plugin-drift and statusgen-board on pull_request; inbound-triage on pull_request_target; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- F2 (row 2): command `H=$(gh pr view "$PR" --repo medici-finance/assay --json headRefOid --jq .headRefOid); gh api "repos/medici-finance/assay/commits/$H/status" --jq '[.statuses[].context]'; gh api repos/medici-finance/assay/rulesets --jq '[.[].name]'`; exit 0; observed: head e9e69b9a8; statuses ["leak-sweep"]; rulesets ["leak-sweep","protect-main","protect-release-tags"]; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- F3 (row 2): command `gh api "repos/medici-finance/assay/commits/$H/status" --jq '[.statuses[].context]|map(select(.=="no-such-check"))|length'`, then `for id in $(gh api repos/medici-finance/assay/rulesets --jq '.[].id'); do gh api repos/medici-finance/assay/rulesets/$id --jq '"\(.id) \(.name) \(.enforcement) \(.target) \(.conditions.ref_name.include) req=\([.rules[]?|select(.type=="required_status_checks")|.parameters.required_status_checks[].context])"'; done`; exit 0; observed: discriminator 0; leak-sweep: active, branch ~DEFAULT_BRANCH, requires leak-sweep, build-test and changelog; protect-main requires none; protect-release-tags (tag) requires none; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- F4 (row 7): command `gh pr view "$PR" --repo medici-finance/assay --json statusCheckRollup --jq '.statusCheckRollup|length'`; exit 0; observed: 22; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C1 (row 3): command `python3 tools/ci-load/pathsemantics.py`; exit 0; observed: both workflows read docs/**, changelog/**, CHANGELOG.md, STATUS.md; mixed, go-only and plugin-only give skip result False; docs-only and status-regen give True; last line PASS; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C2 (row 3b): command `T=$(mktemp -d) && cp -R tools/ci-load "$T/" && sed -i '83s/return all(/return any(/' "$T/ci-load/pathsemantics.py" && sed -n 83p "$T/ci-load/pathsemantics.py" && python3 "$T/ci-load/pathsemantics.py"; echo "exit=$?"`; exit 1; observed: line 83 reads return any(...); both workflows print FAIL mixed with skip result True (want False); last line FAIL; exit=1; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C3 (row 3b): command `python3 tools/ci-load/pathsemantics.py | tail -1; git status --porcelain -- tools/ci-load`; exit 0; observed: PASS; empty porcelain; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C4 (row 6): command `cd tools/desk && go test ./cmd/deskboard/ -run TestWouldFire -count=1 && go test ./cmd/deskboard/ -run TestZeroCI -count=1`; exit 0; observed: ok twice; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C5 to C8 (row 6): command `cd tools/desk && go test ./cmd/deskboard/ -run TestWouldFire -count=1 -v | grep -c -e '^=== RUN'`, and the same with `-e '--- PASS'`, and both again with `-run TestZeroCI`; exit 0; observed: 16, 16, 16, 16; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C9 (row 9): command the row 9 loop, verbatim from the witness row above; exit 0; observed: five lines, shapes as in the section above; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C10 to C12 (row 10): command `cd statusgen && go run . --root .. --lint; echo $?`, then the same piped to `grep -c '^PROBLEM'` and to `grep -e 'desk-supervision/brief-09' -e 'tools/ci-load'`; exit 0; observed: LINT: PASS, then 0; PROBLEM count 0; five NOTICE lines name this brief and none names tools/ci-load; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C13, C14 (row 11): command the row 11 command verbatim, then `cd statusgen && go run . --root .. --consumers 2>&1 | grep -A9 'desk-supervision:09' | grep -e UNCHECKED -e CORROBORATED -e DISPROVED`; exit 1; observed: no output for the row's pattern; under the full id, all four entries UNCHECKED; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C15, C16 (row 4): command the row 4 command verbatim, then `L=$(git log -1 --format=%H -- .github/workflows/ci.yml); git log -1 --format='%h %s' "$L"`; exit 0; observed: empty diff; anchor 43ebc10a2, a ci.yml edit that is not a landing; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C17 (row 5): command `grep -n 'cancel-in-progress' .github/workflows/*.yml`; exit 0; observed: assay-statusgen.yml and assay-qualgen.yml read false; only ci.yml and truth-suite.yml carry a conditioned value; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).
- C18 (row 8): command the row 8 loop, verbatim from the witness row above; exit 1; observed: tools/ci-load/activation/ci.yml and .github/workflows/ci.yml differ; date 2026-10-22; runner assay-verifier-app[bot] @ 05dc9fbc88f2b1b23cd78bebc8634c564327eca4 (claude-opus-5-5 verifier).

**Corrected per-row credit and citations.**

- Rows 1, 7 (forge, after-measurement): could-not-check. The brief runs these only after the workflows copy lands (Verify preamble), and it has not: medici-finance/assay#1185, open; the staged copies are stale, medici-finance/assay#1187, open. In the witness, both rows also read an empty `$PR`, because each row runs in its own shell. No issue recorded that defect, so the text for a comment on medici-finance/assay#1922 is supplied with this rework.
- Row 2 (forge, required check still runs on a docs-only pull request): could-not-check, pre-landing, on the same grounds and issues as rows 1 and 7, including the `$PR` defect. Earlier credit for it is withdrawn. Supplemental read F3 shows that build-test is now required, and the staged ci.yml paths-ignore would stop it running on a docs-only pull request (medici-finance/assay#1185).
- Row 4: could-not-check, pre-landing (medici-finance/assay#1185). Its derived anchor moves with every ci.yml edit; at this head it is 43ebc10a2. That drift is recorded on medici-finance/assay#1185.
- Row 5: could-not-check, pre-landing (medici-finance/assay#1185). Its expected list has drifted from live; that is recorded on medici-finance/assay#1922.
- Row 8: could-not-check, pre-landing; the staged copies differ from live (medici-finance/assay#1185, medici-finance/assay#1187).
- Rows 3, 3b, 6, 9, 10: could-not-check. The witness records could-not-run because this host has no network-off sandbox (medici-finance/assay#2665, medici-finance/assay#1800). Row 3b's Command cell is also prose-led (medici-finance/assay#1922).
- Row 11: could-not-check. The witness records could-not-run (medici-finance/assay#2665, medici-finance/assay#1800). The check definition needs an explicit base on merged main (medici-finance/assay#1915). Its grep pattern does not match the id the tool prints; that is in the comment text for medici-finance/assay#1922.
- medici-finance/assay#3971 (finding 1 above) is not yet recorded on any open issue. The text for a comment on medici-finance/assay#1185 is supplied with this rework.

The risk-value lines above that cite "row 2" rest on supplemental read F3, not on a credited row.

**Tally: 12 rows. 0 MET, 0 FAIL, 12 could-not-check.** No hand run shows a defect in the staged filter semantics.

gate: model; status stays implemented.

**VERIFY: BLOCKED** — 0 MET, 0 FAIL, 12 could-not-check. Rows 1, 2, 4, 5, 7 and 8 wait on the workflows copy (medici-finance/assay#1185, open) and on fresh staged copies (medici-finance/assay#1187, open). Rows 3, 3b, 6, 9, 10 and 11 need a network-off witness that can pass admission (medici-finance/assay#2665, medici-finance/assay#1800, both open). The row-definition defects are on medici-finance/assay#1922 (rows 2, 3b, 5, 7, 11) and medici-finance/assay#1915 (row 11), both open.

### Correction note: 2026-10-22, verifier App (claude-opus-5-5 verifier, strong tier), merged main 05dc9fbc88f2b1b23cd78bebc8634c564327eca4

This note corrects the citations in the rework addendum above. The addendum's per-row credit and tally stand.

- The two comment texts the addendum describes as "supplied with this rework" are now recorded. Rows 2 and 7 (the empty `$PR` in per-row witness shells) and row 11 (the grep pattern versus the printed full id): https://github.com/medici-finance/assay/issues/1922#issuecomment-6332342308. The #3971 development and the row 4 anchor at 43ebc10a2: https://github.com/medici-finance/assay/issues/1185#issuecomment-6332342582.
- Corrected coverage. For this brief, medici-finance/assay#1922 already recorded row 3b (prose-led), row 5 (the expected list predates live) and the stale staged assay-statusgen.yml copy. The new comment adds rows 2 and 7 and row 11's grep id. The row 9 and row 10 entries on that issue belong to a different brief in this stream, so they do not cover rows 9 and 10 here. Those two rows rest only on the witness gap (medici-finance/assay#2665, medici-finance/assay#1800). Row 11's missing base is on medici-finance/assay#1915. The pre-landing rows (1, 2, 4, 5, 7, 8) rest on medici-finance/assay#1185 and medici-finance/assay#1187. Row 4's anchor drift and the #3971 development are recorded on medici-finance/assay#1185. All cited issues are open.

**VERIFY: BLOCKED** — 0 MET, 0 FAIL, 12 could-not-check (unchanged from the rework addendum above).
### Non-implementer verifier re-run: 2026-10-27, verifier App (claude-opus-5-5 verifier, strong tier), merged main dda6c8c67d3bbdb185c16428609e6e11678ca63a

The table below is the host statusgen verifyrun witness (v1.0.63), written by the tool and copied here unchanged. On this darwin runner the check:ci rows (3, 6, 9, 10, 11) need a network-off sandbox, so they record could-not-run.

Verification-Attestation: medici-finance/assay#4651 run=ed8fd32a73124a2fc5960d511b19e3a4a04f507a9b7f3556341cebcb69507438 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong


Container bracket attempt (no credit). A bracket receipt was opened at 2026-10-27T21:19:56Z over tree sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935. The rows then ran in the pinned verify-runner image (sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8) with sandbox=container-netns. Rows 3, 6, 9 and 10 passed there. Row 3b was could-not-run (prose-led) and row 11 failed with exit 1. The close step refused, so that container table is not reproduced here and earns no credit. The refusal, verbatim:

> statusgen verifyrun --close-bracket: refused, nothing appended: the container table carries a row that is not a witness row: "| 3b | `skipped()` | could-not-run exit=- — prose-led-command: not executed; the first span skipped() is a code identifier, not a command. Mark the command with a cmd: code span | sha256: | 2026-10-27 | assay-verifier-app[bot] @ dda6c8c67d3b (on-behalf-of human:ian) (forge-identity) |"

A row 3b that the tool itself marks could-not-run therefore blocks the whole bracket from closing. That is a tool defect, and it compounds the open row-definition defect on 3b (medici-finance/assay#1922).

Fail-first attempt (no credit). The delivering merge is dfbd883d58f18a00c36e665f860e69507044219f (PR 458). The fail-first base given was its first parent, afd0346d21de37fe9a5647e3e1826ea2928ff68a. The tool refused it, verbatim:

> statusgen verifyrun: --fail-first: --base "afd0346d21de37fe9a5647e3e1826ea2928ff68a" is refused: the base predates the brief: it does not hold docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md, which the merge-base does, so the Verify rows did not exist on that tree and a red there is not about this change (pass a later ancestor of the merge-base)

The brief and its staged files landed in one merge, so no ancestor holds the brief without also holding the change. No risk-bearing row carries a fail-first witness with a Base cell.

Supplemental reads (hand runs, no credit):

- F1, forge, row 1. The verifier App's latest PR is 4657, a draft opened 2026-10-27 that touches one brief file. Its check-run list is changelog-check, ci, inbound-triage, leaksweep-control, leaksweep-pattern, plugin-drift and statusgen-board. All four required entries are present and ci/push is absent. ci/pull_request and plugin-drift/pull_request are still there, which is the pre-activation state.
- F2, forge, row 2. On PR 4657's head, the commit statuses are [leak-sweep]. The rulesets are leak-sweep, protect-main and protect-release-tags. The leak-sweep ruleset is active on the default branch and requires leak-sweep, build-test and changelog. The other two rulesets require no checks. Discriminator count: 0.
- F3, forge, row 7. PR 4657's statusCheckRollup length is 21. The witness row failed because each row runs in its own shell, so $PR from row 1 is empty there (row-definition defect, medici-finance/assay#1922).
- F4, local, row 4. The last commit to touch the live ci workflow is a Go-pin bump (GO_VERSION 1.27.2 to 1.27.3), not the activation landing. The row diffs that commit, so its result says nothing about the activation (vacuous).
- F5, local, row 5. In the live assay-statusgen and assay-qualgen workflows, cancel-in-progress still reads false. In the live ci and truth-suite workflows it is conditioned. This is the pre-activation state.
- F6, local, row 8. All five staged activation copies still differ from their live workflows. The human copy has not landed (medici-finance/assay#1185, open).
- F7, container, network none, row 3. The path-semantics probe printed: mixed, go-only and plugin-only give skipped=False; docs-only and status-regen give skipped=True; exit 0.
- F8, container, row 3b, mutation probe. On a scratch copy, changing the all() at line 83 of the path-semantics script to any() gives FAIL mixed skipped=True (want False) for both workflows, and the mutant exits 1. The unmodified script passes. The skip predicate is therefore load-bearing.
- F9, container, row 6. TestWouldFire: 1 top-level PASS. TestZeroCI: 16 PASS.
- F10, container, row 9. The five staged files parse with the expected trigger and concurrency shapes. The evidence-automerge copy is on schedule plus workflow_dispatch, with group evidence-automerge-main and cancel false.
- F11, container, row 10. Lint exits 0 with LINT: PASS and 0 PROBLEM lines. The NOTICEs name row 11 (consumer-delivery-range), row 3b (prose-led-command), row 6 (gotest-run-vacuous, twice) and the risk-files cross-read. No NOTICE names the activation staging directory.
- F12, container, row 11. The grep pattern desk-supervision/09 matches 0 lines, because the consumers block prints the full id assay:assay:desk-supervision:09. All four entries in that block read UNCHECKED, "unchanged since the merge-base". This brief's row-11 id mismatch is tracked at medici-finance/assay#4682. The class tracker medici-finance/assay#1915 is closed, and its per-brief amendments did not include this brief.

Per-row disposition: 1 could-not-check (pre-landing, F1); 2 could-not-check (empty $PR, F2); 3 could-not-check (could-not-run on host, bracket refused; F7 hand run clean); 3b could-not-check (prose-led; F8 hand run clean); 4 could-not-check (vacuous anchor, F4); 5 could-not-check (pre-landing, F5); 6 could-not-check (could-not-run on host; F9 hand run clean); 7 could-not-check (the witness fail is the empty $PR plus pre-landing, not a delivered defect; F3); 8 could-not-check (the witness fail is the expected pre-landing state, F6); 9 could-not-check (could-not-run on host; F10 hand run clean); 10 could-not-check (could-not-run on host; F11 hand run clean); 11 could-not-check (check-definition defect, F12).

RISK-VALUE enumeration. The fail-safe trigger fires because the prescribed change sits under the risk-classed workflows path while all four risk answers are no. Literals in the staged copies at this head: ci.yml:55 push branches [main]; ci.yml:56,62 paths-ignore; ci.yml:72 group ci-${{ github.ref }}; ci.yml:75 conditioned cancel; plugin-drift.yml:46 paths-ignore (pull_request only), :52 push branches [main], :59 cancel true; assay-statusgen.yml:60-61 group statusgen-board-${{ github.ref }} with conditioned cancel; assay-qualgen.yml:61-62 group quality-report-${{ github.ref }} with conditioned cancel; evidence-automerge.yml:89,187 EVIDENCE_AUTHOR. Ranked by blast radius: paths-ignore on the required-check workflow first, then cancel on the board writers, then EVIDENCE_AUTHOR, then plugin-drift.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the live leak-sweep ruleset requires build-test (F2), so a docs-only PR whose ci run is skipped by paths-ignore would leave a required check unreported. The staged design does not show how build-test reports on a skipped run, and that question stays open until the copy lands.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — the filter is on the pull_request leg only. The push-main leg (:52) still runs on every push, and plugin-drift is not a required check (F2).
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and assay-qualgen.yml:62 — each group is keyed on github.ref. Only a superseded PR run is cancelled, never a main push.
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the staged copy has drifted from live (F6, medici-finance/assay#1187), so the value that would land is not the one reviewed.
RISK-VALUE: DERIVED — EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89,187 — this is the App the Evidence lane opens its PRs under (F1, PR 4657). The staged copy has no job-level if: from Task 5.

**Tally: 12 rows. 0 MET, 0 FAIL, 12 could-not-check.** No delivered-code defect was observed. The hand runs F7 to F12 are clean.

gate: model; status stays implemented.

**VERIFY: BLOCKED** — 0 MET, 0 FAIL, 12 could-not-check. Rows 1, 2, 4, 5, 7 and 8 wait on the human workflows copy (medici-finance/assay#1185, open). The check:ci rows are could-not-run on the host, and the container bracket close refused on the could-not-run row 3b. The fail-first base was refused because it predates the brief. Rows 2 and 7 carry the open row-definition defect medici-finance/assay#1922, and row 8's staged copies are stale (medici-finance/assay#1187, open). Row 11's id mismatch is tracked at medici-finance/assay#4682, which also tracks why no outcome record is landed: outcome-record derivation refuses this brief's Context block.

### Non-implementer verifier re-run: 2026-11-12, verifier App (claude-opus-5-5 verifier, strong tier), merged main c77685c72dd8664fdb275de1050248d412626898

Desk tools v1.0.83, attestation medici-finance/assay#6329. The delivering merge dfbd883d58f18a00c36e665f860e69507044219f (PR 458) is an ancestor of this source. Since the 2026-10-27 source dda6c8c67d3b, the only change under `tools/ci-load/` is five added lines in the activation README; the five staged workflow copies and the path-semantics script are byte-identical.

Rows 3, 6, 9, 10 and 11 (the check:ci rows other than the prose-led 3b) ran in one closed admission bracket. The host opened the bracket. The pinned verify-runner v1.0.83 image, pinned by the Container-Image digest below and run natively as its linux/arm64 manifest, then ran the image's statusgen verifyrun with the container-netns sandbox against the home mounted read-only, and the host closed the bracket. The container ran with network none, a read-only root, every capability dropped, a non-root user, the Module-Cache below mounted read-only, GOPROXY=off and -mod=readonly. The bracket digest check reports verdict=match. Row 3b was left out of the bracket because verifyrun records it could-not-run (prose-led), and the 2026-10-27 close refused a bracket that carried it.

Tree-Digest: sha256:219c0205b57d7fa363ec802f7693abd783d99eebb7c4c6e52b820b25c961f9ab
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6329 run=710dddc4457b23494e3e42a9282cc3b5d0f82396dce5fe822f13d238d4e7512a source=c77685c72dd8664fdb275de1050248d412626898 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=710dddc4457b23494e3e42a9282cc3b5d0f82396dce5fe822f13d238d4e7512a source=c77685c72dd8664fdb275de1050248d412626898 tree=sha256:219c0205b57d7fa363ec802f7693abd783d99eebb7c4c6e52b820b25c961f9ab witness=sha256:34da71482a910de4c51a3fc317645db747f250b10cae16e7b9ec49a398618051 opened=2026-11-12T23:48:23Z closed=2026-11-12T23:51:31Z before=receipt after=check-verifier

Rows 2, 4, 5, 7 and 8 ran on the darwin desk host through statusgen verifyrun --rows 2,4,5,7,8 --dry-run, with the verifier App's installation credential as the only forge credential. The table is the tool's output, copied unchanged. Row 1 was not run through verifyrun this time: its witness row cannot land while its Command cell names an App login (medici-finance/assay#5796, open), and its obligation is post-landing anyway. Its read is recorded below as F1, with no credit.

Verification-Attestation: medici-finance/assay#6329 run=710dddc4457b23494e3e42a9282cc3b5d0f82396dce5fe822f13d238d4e7512a source=c77685c72dd8664fdb275de1050248d412626898 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong

Supplemental reads (no credit). F1, F2 and F3 are forge reads made under the verifier App identity outside verifyrun at 2026-11-12T23:51:01Z. F4 to F6 are local reads of the home. F7 to F11 ran in the same pinned image with the same container settings, after the bracket closed, with output kept.

- F1, forge, row 1. The verifier App's newest PR is 6328, a draft opened 2026-11-12T23:44:23Z that adds one outcome-record file under `docs/streams/verify-outcomes/`. Its run list is changelog-check/pull_request, ci/pull_request, inbound-triage/pull_request_target, leaksweep-control/pull_request, leaksweep-pattern/pull_request, plugin-drift/pull_request and statusgen-board/pull_request. All four required entries are present and ci/push is absent, but ci/pull_request and plugin-drift/pull_request are still there. That is the pre-activation state.
- F2, forge, row 2. On PR 6328's head the commit statuses are [leak-sweep]. The rulesets are leak-sweep, protect-main and protect-release-tags. Dereferenced, the leak-sweep ruleset is active on the default branch and requires leak-sweep, build-test and changelog; the other two require no checks. The no-such-check discriminator returns 0. The row's Expect holds by hand. The witness row fails only because `$PR` is set in row 1 and each row runs in its own shell (row-definition defect, medici-finance/assay#1922).
- F3, forge, row 7. PR 6328's statusCheckRollup length is 24, which is at least 4. The witness row fails for the same empty `$PR` reason as row 2.
- F4, local, row 4. The last commit to touch the live ci workflow is 0c3a8399b (2026-11-09, "ci: compile desk-tools when statusgen or workflow change"), which changes one line of ci.yml and adds a changelog fragment. It is not the activation landing, so the row's empty diff says nothing about the activation (vacuous until the copy lands).
- F5, local, row 5. In the live assay-statusgen and assay-qualgen workflows cancel-in-progress still reads false (lines 91 and 55). The Expect needs both conditioned on the pull_request event. This is the pre-activation state.
- F6, local, row 8. All five staged copies still differ from their live workflows, by 458 (ci), 17 (plugin-drift), 664 (assay-statusgen), 32 (assay-qualgen) and 30 (evidence-automerge) diff lines, the same counts as on 2026-11-06. The human copy has not landed (medici-finance/assay#1185, open), and three copies are stale against live (medici-finance/assay#1187, open).
- F7, container, row 3. The path-semantics probe prints, for both ci.yml and plugin-drift.yml: docs-only skipped=True, mixed skipped=False, go-only skipped=False, status-regen skipped=True, plugin-only skipped=False; last line PASS; exit 0.
- F8, container, row 3b mutation. On a scratch copy of `tools/ci-load/`, line 83 of the path-semantics script was changed from `return all(any(` to `return any(any(`. The mutant prints `FAIL mixed: skipped=True (want False)` for both workflows and exits 1. With the script restored the copy exits 0. The skip predicate is load-bearing.
- F9, container, row 6. TestWouldFire prints 1 top-level PASS line and TestZeroCI 16, so the lint's gotest-run-vacuous notice does not apply at this source.
- F10, container, row 10. The command ends in `echo $?`, so its exit status is always 0 and the witness pass carries no information. The printed status is 1. Lint reports `LINT: FAIL 3 problem(s)`, all acceptance-transition problems on desk-tools/37, desktools-v2/65 and forge-neutral/54: "--acceptance-forge is required" with no injected git configuration, and "injected Git configuration is unsupported" with the two grep keys verifyrun's admitted environment injects. That is the main-wide red tracked at medici-finance/assay#4823. No PROBLEM line names this brief or any file under `tools/ci-load/`. The lint NOTICEs on this brief are row 11 (consumer-delivery-range), row 3b (prose-led-command), row 6 (gotest-run-vacuous, twice) and the risk-files cross-read.
- F11, container, row 11. As written, the consumers report against merged main prints "no brief files in the diff", so the grep matches nothing and the row exits 1. With `--brief desk-supervision/09` the tool derives delivery dfbd883d58f1 pinned to its first parent afd0346d21de, exits 0, and prints the block the Expect describes: `tools/ci-load/activation/*.yml` CORROBORATED, and zeroci.go, the flip.go checks-green condition and the leak-sweep required check UNCHECKED as out-of-scope (summary: 1 corroborated, 0 disproved, 3 unchecked). The row's command is the defect (medici-finance/assay#4682, open).

Per-row disposition, each against the witness tables above (2026-11-12, the verifier App at c77685c72dd8):

- **Row 1**: could-not-check. Not run through verifyrun (medici-finance/assay#5796); F1 shows the pre-activation state.
- **Row 2**: could-not-check. Witness fail exit=1 from the empty `$PR` (medici-finance/assay#1922); F2 meets the Expect by hand.
- **Row 3**: MET. Witness pass exit=0 in the container bracket; F7 shows the three cases that must not skip do not skip.
- **Row 3b**: could-not-check. Prose-led, so not in the bracket; F8 kills the mutant.
- **Row 4**: could-not-check. Witness pass exit=0 with empty output, but the anchor is not the landing (F4).
- **Row 5**: could-not-check. Witness pass exit=0, but the live settings are pre-activation (F5).
- **Row 6**: MET. Witness pass exit=0 in the container bracket; F9 shows both runs execute their tests.
- **Row 7**: could-not-check. Witness fail exit=1 from the empty `$PR`; F3 reads 24.
- **Row 8**: could-not-check. Witness fail exit=1, the expected pre-landing state (F6).
- **Row 9**: MET. Witness pass exit=0 in the container bracket. The five lines show `ci.yml` with push branches ['main'], the four-entry paths-ignore on both legs and the pull_request-conditioned cancel, and `plugin-drift.yml` with paths-ignore on pull_request and a bare branches ['main'] on push.
- **Row 10**: could-not-check. The witness pass is vacuous and the printed status is 1, from three problems in other briefs (medici-finance/assay#4823). The brief-specific half holds (F10).
- **Row 11**: could-not-check. Witness fail exit=1 from the stale grep id; F11 meets the Expect with the brief named (medici-finance/assay#4682).

Fail-first: the brief's risk answers are all no and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so verifyrun's fail-first selection holds no row. Row 3b's mutation is the brief's own fail-first, recorded as F8.

RISK-VALUE enumeration. The fail-safe trigger fires because the prescribed change sits under the risk-classed workflows path while all four risk answers are no. Literals in the staged copies, re-read at this source, with line numbers unchanged since 2026-10-27: ci.yml:55 push branches [main]; ci.yml:56,62 paths-ignore; ci.yml:72 group ci-${{ github.ref }}; ci.yml:75 conditioned cancel; plugin-drift.yml:46 paths-ignore (pull_request only), :52 push branches [main], :58-59 group plugin-drift-${{ github.ref }} with cancel true; assay-statusgen.yml:60-61 group statusgen-board-${{ github.ref }} with conditioned cancel; assay-qualgen.yml:61-62 group quality-report-${{ github.ref }} with conditioned cancel; evidence-automerge.yml:89,187 EVIDENCE_AUTHOR. Ranked by blast radius: paths-ignore on the required-check workflow first, then cancel on the board writers, then EVIDENCE_AUTHOR, then plugin-drift.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the live leak-sweep ruleset requires build-test (F2), so a docs-only PR whose ci run is skipped by paths-ignore would leave a required check unreported. The staged design does not show how build-test reports on a skipped run, and that stays open until the copy lands.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — the filter is on the pull_request leg only. The push-main leg (:52) still runs on every push, and plugin-drift is not a required check (F2).
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and assay-qualgen.yml:62 — each group is keyed on github.ref, so only a superseded PR run is cancelled, never a main push.
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the staged copy has drifted from live by 664 diff lines (F6, medici-finance/assay#1187), so the value that would land is not the one reviewed.
RISK-VALUE: DERIVED — EVIDENCE_AUTHOR = the verifier App's login @ tools/ci-load/activation/evidence-automerge.yml:89,187 — this is the identity the Evidence lane opens its PRs under (F1, PR 6328). The staged copy has no job-level if: from Task 5.

**Tally: 12 rows. 3 MET (3, 6, 9), 0 FAIL, 9 could-not-check.** No delivered-code defect was observed, and the supplemental reads F1 to F11 are clean apart from the pre-activation state.

gate: model; status stays implemented.

**VERIFY: BLOCKED** — 3 MET, 0 FAIL, 9 could-not-check. Rows 1, 2, 4, 5, 7 and 8 wait on the human workflows copy (medici-finance/assay#1185, open), and three of the staged copies need a refresh first (medici-finance/assay#1187, open). Rows 2 and 7 carry the open row-definition defect medici-finance/assay#1922, and row 1's witness cannot land (medici-finance/assay#5796). Row 3b is prose-led and was left out of the bracket. Row 10's status is red from three other briefs (medici-finance/assay#4823), and row 11's grep id is stale (medici-finance/assay#4682). The next actor is a human landing the refreshed copy; after that, rows 1, 2, 4, 5, 7 and 8 are re-run.

Tree-Digest: sha256:8af1148d8ff5d2e48ca78180e3087720d09cf24e03e6f2af6cdabb464dca75b1
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6649 run=e20e8bc0abb78041e148953790e204e7b2b403b0898469329806dd4a4bbd1952 source=0240956217eb1a624609e37d675d2beaf443dfe9 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e20e8bc0abb78041e148953790e204e7b2b403b0898469329806dd4a4bbd1952 source=0240956217eb1a624609e37d675d2beaf443dfe9 tree=sha256:8af1148d8ff5d2e48ca78180e3087720d09cf24e03e6f2af6cdabb464dca75b1 witness=sha256:1101a6dcfd5198c21ed5696f2d562b8d3ebe32e38ea55df4a414578acea6db15 opened=2026-11-16T17:59:10Z closed=2026-11-16T18:03:49Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#6649 run=e20e8bc0abb78041e148953790e204e7b2b403b0898469329806dd4a4bbd1952 source=0240956217eb1a624609e37d675d2beaf443dfe9 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong

Per-row disposition. Attempt 1 is the container bracket (2026-11-16T17:58:25Z to 18:03:49Z). Attempt 2 is the host dry-run (2026-11-16T18:04:03Z to 18:04:12Z). Supplemental forge reads were made at 2026-11-16T18:03:10Z and carry no credit.

| # | Disposition | Basis | Date | Runner |
|---|-------------|-------|------|--------|
| 1 | could-not-check | Not run through verifyrun. The run stopped on a writeguard refusal of a host re-read first, and deskevidence refuses a witness whose Command names an App login (medici-finance/assay#5796). A supplemental read of PR 6620 shows the pre-activation run set: ci/pull_request and plugin-drift/pull_request are present and ci/push is absent. | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 2 | could-not-check | The witness exit=0 does not discriminate, because `$PR` is set only in row 1 (medici-finance/assay#1922). A supplemental read meets the Expect: statuses [leak-sweep], and the leak-sweep ruleset requires leak-sweep, build-test and changelog. | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 3 | MET | Witness pass exit=0, container bracket | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 3b | could-not-run | Prose-led command with no cmd: span. The mutation probe was not run. | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 4 | could-not-check | The derived anchor is 1f8b93cdb (the Go 1.27.4 merge), not an activation landing. | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 5 | could-not-check | The grep exit is the only check. Live assay-statusgen.yml:96 and assay-qualgen.yml:55 still read cancel-in-progress: false. | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 6 | MET | Witness pass exit=0, container bracket | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 7 | could-not-check | Empty `$PR` (medici-finance/assay#1922). Supplemental statusCheckRollup length is 23. | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 8 | could-not-check | No staged copy has been landed (medici-finance/assay#1185). The staged copies are stale (medici-finance/assay#1187). | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 9 | MET | Witness pass exit=0, container bracket | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 10 | could-not-check | Vacuous, because the command ends in `echo $?`. The lint is red on main (medici-finance/assay#4823). | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |
| 11 | could-not-check | Empty output. The consumer grep id is stale (medici-finance/assay#4682). | 2026-11-16 | assay-verifier-app[bot] @ 0240956217eb (on-behalf-of human:ian) |

Fail-first: all four risk answers are no and no Verify row carries a risk-bearing tag, so the selection is empty. Row 3b's mutation is the brief's own fail-first, and it did not run.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the live leak-sweep ruleset requires build-test and changelog, so a docs-only PR skipped by this filter would leave required checks unreported; the activation README now says not to copy this ci.yml.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — pull_request leg only; the push-main leg (:52) still runs, and plugin-drift is not a required check.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75, tools/ci-load/activation/assay-qualgen.yml:62 — groups are keyed on github.ref, so main runs are never cancelled.
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress conditioned with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the staged copy is 813 diff lines from live (medici-finance/assay#1187), so the value that would land is not the reviewed one.
RISK-VALUE: DERIVED — EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89,187 — matches the Evidence lane's PR author (PR 6620).

Tally: 12 rows. 3 MET (3, 6, 9), 0 FAIL, 8 could-not-check (1, 2, 4, 5, 7, 8, 10, 11), 1 could-not-run (3b). gate: model; status stays implemented.

**VERIFY: BLOCKED** — 3 MET, 0 FAIL, 9 not credited. The rows that depend on activation wait on a human workflows copy that has not landed (medici-finance/assay#1185). Row-definition defects are tracked in medici-finance/assay#1922, medici-finance/assay#4682, medici-finance/assay#4823 and medici-finance/assay#5796.

### Non-implementer verifier re-run: 2026-11-19, verifier App (claude-opus-5-5 verifier, strong tier), merged main 62a6169dc364b3d2968b0ab3144c70eac9743778

Desk tools v1.0.87, attestation medici-finance/assay#7099. The delivering merge dfbd883d58f18a00c36e665f860e69507044219f (PR 458) is an ancestor of this source. Since the 2026-11-16 source 0240956217eb, nothing under the staged activation directory or the five live workflows changed; the only commits touching this brief's inputs are this brief's own Evidence landing and two verify-runner image fixes.

Rows 3, 6, 9, 10 and 11 (the check:ci rows other than the prose-led 3b) ran in one closed admission bracket. The host opened the bracket with a fresh module cache. The pinned verify-runner v1.0.87 image, named by the Container-Image digest below and run natively as linux/arm64, ran its own statusgen verifyrun with the container-netns sandbox against the home mounted read-only, and the host closed the bracket. The container ran with network none, a read-only root, every capability dropped, no-new-privileges, a non-root user, the Module-Cache below mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and -mod=readonly. The bracket digest check reports verdict=match. Row 3b stays out of the bracket because verifyrun records it could-not-run (prose-led), and a bracket carrying it is refused at close (2026-10-27 and 2026-11-18).

Tree-Digest: sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7099 run=863544de1c6ac3244ad8e384d7d5a6c46791e569847b3074b126466b40ea0990 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=863544de1c6ac3244ad8e384d7d5a6c46791e569847b3074b126466b40ea0990 source=62a6169dc364b3d2968b0ab3144c70eac9743778 tree=sha256:7cfc256c7b4590e7e5b1a9f54296a203f927f0f91b9585705d579af019d71098 witness=sha256:2ea807fe6b9febac08b1f0dac5dae2a0b29415efc06227c786c94729ade607c6 opened=2026-11-19T00:55:47Z closed=2026-11-19T00:56:49Z before=receipt after=check-verifier

Rows 2, 4, 5, 7 and 8 ran on the darwin desk host through statusgen verifyrun --rows 2,4,5,7,8 --dry-run, with the verifier App's installation token set for that one command only. The table is the tool's output, copied unchanged. Rows 2 and 7 exit 4, which is gh's authentication-required status: the token did not reach the row's shell, and `$PR` is empty there in any case because row 1 sets it (medici-finance/assay#1922). Row 1 was not run through verifyrun: its witness row cannot land while its Command cell names an App login (medici-finance/assay#5796), and its obligation is post-activation.

Verification-Attestation: medici-finance/assay#7099 run=863544de1c6ac3244ad8e384d7d5a6c46791e569847b3074b126466b40ea0990 source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong

Supplemental reads (no credit). The forge reads for rows 1, 2 and 7 were stopped by a host writeguard refusal of the read command ("writeguard: BLOCKED — gh output filter reads beyond the JSON output"), and were not re-attempted in another form, so this run has no fresh forge read of the post-activation state. S4 to S6 are local reads of the home. S7 to S9 ran in the same pinned image with the same container settings after the bracket closed. S10 and S11 ran on the host with the bracket's module cache, GOPROXY=off and -mod=readonly.

- S4, local, row 4. The last commit to touch the live ci workflow is 1f8b93cdb8 (2026-11-15, the Go 1.27.4 merge, PR 6258, 77 files). It is not the activation landing. Across that anchor the witness shows exit 0 with a two-file diffstat, one line in each leak workflow (the `GO_VERSION` bump from PR 6258, output sha256:3565f49ead51), so the literal Expect ("no output") is unmet, and the row still says nothing about the activation because the anchor is not the landing.
- S5, local, row 5. The live assay-qualgen and assay-statusgen workflows still read cancel-in-progress: false (lines 55 and 96). The Expect needs both conditioned on the pull_request event. This is the pre-activation state.
- S6, local, row 8. All five staged copies still differ from their live workflows, by 499 (ci), 19 (plugin-drift), 813 (assay-statusgen), 41 (assay-qualgen) and 39 (evidence-automerge) diff lines. The human copy has not landed (medici-finance/assay#1185, open), and the staged copies are stale against live (medici-finance/assay#1187, open).
- S7, container, row 3. The path-semantics probe prints, for both ci.yml and plugin-drift.yml: docs-only skipped=True, mixed skipped=False, go-only skipped=False, status-regen skipped=True, plugin-only skipped=False; last line PASS; exit 0.
- S8, container, row 3b mutation. On a scratch copy of the staged ci-load directory outside the home, line 83 of the path-semantics script was changed from `return all(any(` to `return any(any(`. The mutant prints `FAIL mixed: skipped=True (want False)` for both workflows, last line FAIL, exit 1. With the script restored (byte-identical to the home's copy) it prints PASS and exits 0. A first mutation attempt did not apply its edit (the scratch sed took the wrong in-place syntax) and printed PASS on the unmutated script; it was discarded and re-run.
- S9, container, row 6. TestWouldFire prints 1 top-level PASS line and TestZeroCI 16, so both runs execute tests.
- S10, host, row 10. The command ends in `echo $?`, so its exit status is always 0 and the witness pass carries no information. The printed status is 1: `LINT: FAIL 3 problem(s)`, all "--acceptance-forge is required" acceptance-transition problems on desk-tools/37, desktools-v2/65 and forge-neutral/54, the main-wide red tracked at medici-finance/assay#4823. No PROBLEM line names this brief or any file under the ci-load tools directory. In the container the same command printed `LINT: REFUSED configuration` because the image has no roster.
- S11, host, row 11. As written, the consumers report against merged main prints "no brief files in the diff", so the grep matches nothing and exits 1. With `--brief desk-supervision/09` alone the tool now reports could-not-check (no Verification-Table marker names the delivery). With `--delivery dfbd883d58f1… --base afd0346d21de…` (the delivering merge and its first parent) it exits 0 and prints the block the Expect describes: the activation staged copies CORROBORATED, and zeroci.go, the flip.go checks-green condition and the leak-sweep required check UNCHECKED as out-of-scope (summary: 1 corroborated, 0 disproved, 3 unchecked). The row's command is the defect (medici-finance/assay#4682, open). In the container the consumers report could not read git at all: the home's gitfile points at a gitdir that is not mounted.

Per-row disposition. Attempt 1 is the container bracket (2026-11-19T00:55:25Z to 00:56:49Z). Attempt 2 is the host dry-run (2026-11-19T00:56:59Z to 00:57:02Z).

| # | Disposition | Basis | Date | Runner |
|---|-------------|-------|------|--------|
| 1 | could-not-check | Not run through verifyrun (medici-finance/assay#5796); the supplemental forge read was stopped by a writeguard refusal. The activation has not landed (medici-finance/assay#1185). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 2 | could-not-check | Witness fail exit=4: no forge credential in the row shell, and `$PR` is empty (medici-finance/assay#1922). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 3 | MET | Witness pass exit=0 in the container bracket; S7 shows the three cases that must not skip do not skip. | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 3b | could-not-run | Prose-led command with no cmd: span, so it is outside the bracket. S8 kills the mutant, with no credit. | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 4 | could-not-check | Witness pass exit=0 with a two-file diffstat (the PR 6258 `GO_VERSION` bump), not empty output, so the literal Expect is unmet; the derived anchor is the Go 1.27.4 merge, not an activation landing (S4). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 5 | could-not-check | Witness pass exit=0 on the grep exit only; the live settings are pre-activation (S5). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 6 | MET | Witness pass exit=0 in the container bracket; S9 shows both runs execute tests. | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 7 | could-not-check | Witness fail exit=4, same cause as row 2 (medici-finance/assay#1922). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 8 | could-not-check | Witness fail exit=1, the expected pre-landing state (S6; medici-finance/assay#1185, medici-finance/assay#1187). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 9 | MET | Witness pass exit=0 in the container bracket. | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 10 | could-not-check | Witness pass is vacuous (`echo $?`); the printed status is 1 from three other briefs (S10, medici-finance/assay#4823). The brief-specific half holds. | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |
| 11 | could-not-check | Witness fail exit=1 from the stale grep id; S11 meets the Expect only with the delivery named (medici-finance/assay#4682). | 2026-11-19 | assay-verifier-app[bot] @ 62a6169dc364 (on-behalf-of human:ian) |

Fail-first: all four risk answers are no and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so verifyrun's fail-first selection holds no row. Row 3b's mutation is the brief's own fail-first, recorded as S8 with no credit.

RISK-VALUE enumeration, re-read in the staged copies at this source: ci.yml:55 push branches [main]; ci.yml:56,62 paths-ignore; ci.yml:72 group ci-${{ github.ref }}; ci.yml:75 conditioned cancel; plugin-drift.yml:46 paths-ignore (pull_request only), :52 push branches [main], :58-59 group plugin-drift-${{ github.ref }} with cancel true; assay-statusgen.yml:60-61 group statusgen-board-${{ github.ref }} with conditioned cancel; assay-qualgen.yml:61-62 group quality-report-${{ github.ref }} with conditioned cancel; evidence-automerge.yml:48-49 group evidence-automerge-main with cancel false; evidence-automerge.yml:89,187 EVIDENCE_AUTHOR. Ranked by blast radius: paths-ignore on the required-check workflow first, then cancel on the board writers, then EVIDENCE_AUTHOR, then plugin-drift.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the leak-sweep ruleset was last read on 2026-11-16 as requiring build-test and changelog, so a docs-only PR skipped by this filter would leave a required check unreported; this run could not re-read the ruleset (writeguard refusal), and the staged design does not show how build-test reports on a skipped run.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — pull_request leg only; the push-main leg (:52) has no filter, so rot detection on main is unchanged, and plugin-drift is not a required check.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and tools/ci-load/activation/assay-qualgen.yml:62 — each group is keyed on github.ref and the cancel is true only for pull_request events, so a main push is never cancelled.
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the staged copy is 813 diff lines from live (medici-finance/assay#1187), so the value that would land is not the one reviewed.
RISK-VALUE: DERIVED — EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89,187 — the identity the Evidence lane opens its PRs under; the staged copy still has no job-level if: from Task 5.

Tally: 12 rows. 3 MET (3, 6, 9), 0 FAIL, 8 could-not-check (1, 2, 4, 5, 7, 8, 10, 11), 1 could-not-run (3b). gate: model; status stays implemented.

**VERIFY: BLOCKED** — 3 MET, 0 FAIL, 9 not credited. The rows that depend on activation wait on a human workflows copy that has not landed (medici-finance/assay#1185), and the staged copies need a refresh first (medici-finance/assay#1187). Row-definition defects are tracked in medici-finance/assay#1922, medici-finance/assay#4682, medici-finance/assay#4823 and medici-finance/assay#5796.

### Non-implementer verifier re-run: 2026-11-26, verifier App (claude-opus-5-5 verifier, strong tier), merged main 94ab49cdf5ead6be787f6e9154d967c63fe6b592

Desk tools v1.0.94, attestation medici-finance/assay#7826. The delivering merge dfbd883d58f18a00c36e665f860e69507044219f (PR 458) is an ancestor of this source. Since the 2026-11-19 source 62a6169dc364, nothing under the staged ci-load directory changed. Four merges changed the live ci workflow in that range: 3c1b18db72 (PR 7130), a9bac80063 (PR 7403), 68226ab892 (PR 5935) and c390a492ab (PR 7545, which carries 2374ade78764, the graph-execution/41 workflow promotion). Two merges changed the live assay-statusgen workflow: 3c1b18db72 and 6027711201 (PR 7639). None of them is the activation of this brief: their combined diff to those two files touches no paths-ignore, concurrency or cancel-in-progress line, the settings this brief stages.

Rows 3, 6, 9, 10 and 11 (the check:ci rows other than the prose-led 3b) ran in one closed admission bracket. The host opened the bracket with a fresh module cache and a roster copy. The pinned verify-runner v1.0.94 image, named by the Container-Image digest below and run natively as linux/arm64, ran its own statusgen verifyrun with the container-netns sandbox and the --rows 3,6,9,10,11 selector, against the home mounted read-only. The host then closed the bracket. The container ran with network none, a read-only root, every capability dropped, no-new-privileges, a non-root user, the Module-Cache below mounted read-only, GOPROXY=off, GOTOOLCHAIN=local and -mod=readonly. The bracket digest check reports verdict=match. The --rows selector left row 3b out of the bracket, because a bracket carrying the prose-led row is refused at close (2026-10-27 and 2026-11-18).

Tree-Digest: sha256:3614b10dad4ee486568f22aa57c6f3b276c6aa1a29c47359780d6da1ab481e84
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7826 run=1138dc8c2bc4ba75ad506f25460f6cdd1a5d36bf353835f5dcbe362385e80435 source=94ab49cdf5ead6be787f6e9154d967c63fe6b592 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1138dc8c2bc4ba75ad506f25460f6cdd1a5d36bf353835f5dcbe362385e80435 source=94ab49cdf5ead6be787f6e9154d967c63fe6b592 tree=sha256:3614b10dad4ee486568f22aa57c6f3b276c6aa1a29c47359780d6da1ab481e84 witness=sha256:7bbfb5ff470d7fc754c65b83bd871b6096479db6e2139fe62d26dbca17cf1229 opened=2026-11-26T21:12:21Z closed=2026-11-26T21:13:12Z before=receipt after=check-verifier

Rows 2, 4, 5, 7 and 8 ran on the darwin desk host through statusgen verifyrun --rows 2,4,5,7,8 --dry-run, with an empty gh configuration directory and no forge credential in the environment. The table is the tool's output, copied unchanged. The tool refused rows 2 and 7 before execution because each reads `$PR`, which an admitted run removes from every row's environment; row 1 is where `$PR` is set (medici-finance/assay#1922). Row 1 did not go through verifyrun. Its witness row cannot land while its Command cell names an App login (medici-finance/assay#5796), and its obligation is post-activation.

Verification-Attestation: medici-finance/assay#7826 run=1138dc8c2bc4ba75ad506f25460f6cdd1a5d36bf353835f5dcbe362385e80435 source=94ab49cdf5ead6be787f6e9154d967c63fe6b592 brief=docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md model=claude-opus-5-5 tier=strong

Supplemental reads (no credit). This run made no forge reads, so the post-activation state on the forge was observed only through the home's own tree, and the states of the tracking issues cited below were not re-read. S4 to S6 are local reads of the home. S7 to S9 ran after the bracket closed, in the same pinned image with the same container settings (2026-11-26T21:13:48Z to 21:13:59Z). S10 and S11 ran on the host with the bracket's module cache, GOPROXY=off, -mod=readonly and the bracket's roster copy as the config-home roster (2026-11-26T21:14:08Z to 21:15:46Z).

- S4, local, row 4. The derived anchor is 2374ade78764dcc3044ec333039c01b3d3993471 (2026-11-24), the last commit to touch the live ci workflow. It changed one line each in the ci workflow, the loopadmin-journal workflow and one citrigger test. Across that anchor the two leak workflows show no diff (witness pass exit=0, empty output, sha256:e3b0c44298fc). The literal Expect is met, but the anchor is not the activation landing, so the row says nothing about the activation.
- S5, local, row 5. The live assay-qualgen and assay-statusgen workflows still read cancel-in-progress: false (lines 55 and 96). The Expect needs both conditioned on the pull_request event, so this is the pre-activation state. The live ci workflow already carries the conditioned cancel at line 48, which landed separately from this brief. The row's enumerated list has drifted from the tree. The docker-publish workflow carries no cancel setting, pin-consistency (bare true) and release-object-qualification (false) are new, and truth-suite is conditioned on the push event while having no push trigger.
- S6, local, row 8. All five staged copies still differ from their live workflows, by 530 (ci), 19 (plugin-drift), 814 (assay-statusgen), 41 (assay-qualgen) and 39 (evidence-automerge) diff lines. The human copy has not landed (medici-finance/assay#1185), and the staged copies are stale against live (medici-finance/assay#1187).
- S7, container, row 3. The path-semantics probe prints, for both ci.yml and plugin-drift.yml: docs-only skipped=True, mixed skipped=False, go-only skipped=False, status-regen skipped=True, plugin-only skipped=False. The last line is PASS and the exit is 0.
- S8, container, row 3b mutation. A scratch copy of the staged ci-load directory was made outside the home. Line 83 of its path-semantics script was changed from `return all(any(` to `return any(any(`. The mutant prints `FAIL mixed: skipped=True (want False)` for both workflows, last line FAIL, exit 1. With the script restored (cmp reports it identical to the home's copy) it prints PASS and exits 0.
- S9, container, row 6. TestWouldFire prints 1 top-level PASS line and TestZeroCI prints 16, so both runs execute tests.
- S10, host, row 10. The command ends in `echo $?`, so its exit status is always 0 and the witness pass carries no information. The printed status is 1: `LINT: FAIL 3 problem(s)`. All three are "--acceptance-forge is required" acceptance-transition problems on desk-tools/37, desktools-v2/65 and forge-neutral/54, the main-wide red tracked at medici-finance/assay#4823. No PROBLEM line names this brief or any file under the ci-load tools directory. The one line naming desk-supervision/09 is an ordering-gate NOTICE on desk-supervision/13 that lists every desk-supervision id.
- S11, host, row 11. As written, the consumers report against merged main prints "no brief files in the diff", so the grep matches nothing and the row exits 1 (container witness: empty output). With `--brief desk-supervision/09` alone, v1.0.94 now derives the delivery from history: dfbd883d58f1, pinned to its first parent afd0346d21de. It exits 0 and prints the block the Expect describes. The activation staged copies are CORROBORATED, and zeroci.go, the flip.go checks-green condition and the leak-sweep required check are UNCHECKED as out-of-scope (summary: 1 corroborated, 0 disproved, 3 unchecked). Naming --delivery and --base explicitly prints the same block. The row's command is the defect (medici-finance/assay#4682).

Per-row disposition. Attempt 1 is the container bracket (2026-11-26T21:11:57Z to 21:13:12Z, rows 3, 6, 9, 10, 11; bracket opened 21:12:21Z, closed 21:13:12Z). Attempt 2 is the host dry-run (2026-11-26T21:13:26Z to 21:13:29Z, rows 2, 4, 5, 7, 8). Before landing, the credit check reports credit=could-not-check because the witness file is outside a git work tree.

| # | Disposition | Basis | Date | Runner |
|---|-------------|-------|------|--------|
| 1 | could-not-check | Kept out of verifyrun (medici-finance/assay#5796). No forge read this run. The activation has not landed (S6; medici-finance/assay#1185). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 2 | could-not-check | Witness could-not-run: the row reads `$PR`, which admission removes, and row 1 sets it (medici-finance/assay#1922). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 3 | MET | Witness pass exit=0 in the container bracket. S7 shows the three cases that must not skip do not skip. | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 3b | could-not-run | Prose-led command with no cmd: span. The --rows selector left it out of the bracket. S8 kills the mutant, with no credit. | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 4 | could-not-check | Witness pass exit=0 with empty output, but the derived anchor is the graph-execution/41 promotion, not an activation landing (S4). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 5 | could-not-check | Witness pass exit=0 on the grep exit only. The live settings are pre-activation (S5). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 6 | MET | Witness pass exit=0 in the container bracket. S9 shows both runs execute tests. | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 7 | could-not-check | Witness could-not-run, same cause as row 2 (medici-finance/assay#1922). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 8 | could-not-check | Witness fail exit=1, the expected pre-landing state (S6; medici-finance/assay#1185, medici-finance/assay#1187). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 9 | MET | Witness pass exit=0 in the container bracket. | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 10 | could-not-check | The witness pass is vacuous (`echo $?`). The printed status is 1, from three other briefs (S10, medici-finance/assay#4823). The brief-specific half holds. | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |
| 11 | could-not-check | Witness fail exit=1 from the command as written. S11 meets the Expect once the brief is named (medici-finance/assay#4682). | 2026-11-26 | assay-verifier-app[bot] @ 94ab49cdf5ea (on-behalf-of human:ian) |

Fail-first: all four risk answers are no, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so this run made no --fail-first run. Row 3b's mutation is the brief's own fail-first, recorded as S8 with no credit.

RISK-VALUE enumeration, re-read in the staged copies at this source (unchanged since 62a6169dc364): ci.yml:55 push branches [main]; ci.yml:56,62 paths-ignore; ci.yml:72 group ci-${{ github.ref }}; ci.yml:75 conditioned cancel; plugin-drift.yml:46 paths-ignore (pull_request only), :52 push branches [main], :58-59 group plugin-drift-${{ github.ref }} with cancel true; assay-statusgen.yml:60-61 group statusgen-board-${{ github.ref }} with conditioned cancel; assay-qualgen.yml:61-62 group quality-report-${{ github.ref }} with conditioned cancel; evidence-automerge.yml:48-49 group evidence-automerge-main with cancel false; evidence-automerge.yml:89,187 EVIDENCE_AUTHOR. Ranked by blast radius: paths-ignore on the required-check workflow comes first, then cancel on the board writers, then EVIDENCE_AUTHOR, then plugin-drift.

RISK-VALUE: NAMED, NOT DERIVED — paths-ignore = ["docs/**", "changelog/**", "CHANGELOG.md", "STATUS.md"] @ tools/ci-load/activation/ci.yml:56,62 — the ruleset was last read on 2026-11-16 as requiring build-test and changelog. A docs-only PR skipped by this filter would then leave a required check unreported. This run made no forge read of the ruleset, and the staged design does not show how build-test reports on a skipped run.
RISK-VALUE: DERIVED — paths-ignore (same four entries) @ tools/ci-load/activation/plugin-drift.yml:46 — it applies to the pull_request leg only. The push-main leg (:52) has no filter, so rot detection on main is unchanged, and plugin-drift is not a required check.
RISK-VALUE: DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} @ tools/ci-load/activation/ci.yml:75 and tools/ci-load/activation/assay-qualgen.yml:62 — each group is keyed on github.ref, and the cancel is true only for pull_request events, so a main push is never cancelled.
RISK-VALUE: NAMED, NOT DERIVED — cancel-in-progress = ${{ github.event_name == 'pull_request' }} with group statusgen-board-${{ github.ref }} @ tools/ci-load/activation/assay-statusgen.yml:60-61 — the staged copy is 814 diff lines from live (medici-finance/assay#1187), so the value that would land is not the one reviewed.
RISK-VALUE: DERIVED — EVIDENCE_AUTHOR = assay-verifier-app[bot] @ tools/ci-load/activation/evidence-automerge.yml:89,187 — this is the identity the Evidence lane opens its PRs under. The staged enable job's if: (:127) gates on the main ref and the discover output, not on the PR author as Task 5 described.

Tally: 12 rows. 3 MET (3, 6, 9), 0 FAIL, 8 could-not-check (1, 2, 4, 5, 7, 8, 10, 11), 1 could-not-run (3b). gate: model; status stays implemented.

**VERIFY: BLOCKED** — 3 MET, 0 FAIL, 9 not credited. The rows that depend on activation wait on a human workflows copy that has not landed (medici-finance/assay#1185), and the staged copies need a refresh first (medici-finance/assay#1187). Row-definition defects are tracked in medici-finance/assay#1922, medici-finance/assay#4682, medici-finance/assay#4823 and medici-finance/assay#5796.

## Review

Gate: model (from frontmatter; all four risk answers are `no`). Reviewer records verdict +
date in the stream README table.

**The risk×files cross-read fires on this brief, and the disposition is recorded here rather
than engineered around.** `statusgen --lint` NOTICEs that a brief answering all four risk
questions `no` names `.github/workflows/` — that is correct and expected, and it is the
input the check exists to put in front of a human. The answer offered, for the reviewer to
accept or reject: the paths are named as the destination of a human copy, not as something
this diff writes (the authoring identity holds no `workflows` permission); the change is
trigger selection with no assertion, guard or step altered anywhere; the two leak workflows
and the one required status check are provably untouched (Verify rows 2 and 4); and a revert
is a single `git revert` with no state to unwind. If a reviewer disagrees with any of those
four, the correct outcome is `gate: human` on this brief, not a quieter notice.

Two further questions this brief asks its reviewer to answer explicitly, because they are
where a CI-selection change goes wrong:

1. **Did any control lose coverage?** Read the diff for a `paths`, `paths-ignore`, `if:` or
   `concurrency` added to a workflow that ASSERTS something, as opposed to one that selects.
   The claim under review is that all five edits are selection-only: `leaksweep-control.yml`
   and `leaksweep-pattern.yml` are absent from the diff, the `leak-sweep` required status is
   not a workflow in this repo, and the one `if:` added
   (`evidence-automerge.yml`) sits in FRONT of an unchanged default-deny guard rather than
   replacing any part of it.
2. **Can any pull request now reach zero checks?** A filtered workflow produces no check run
   at all, not a `skipped` one, and an empty rollup is `Unverifiable` to `deskflip` on a
   CI-required repo — a PR that can never flip. The claim is that the smallest post-change
   fan-out is four (`changelog-check`, both leak legs, `statusgen-board lint` for anything
   under `docs/**`); check that claim against a diff shape the table above does not list.
