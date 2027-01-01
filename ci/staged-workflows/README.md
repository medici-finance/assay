# Staged workflows — pending human promotion

CI workflow files under `.github/workflows/` are added and changed by a **maintainer**, not
by automation: no bot or App in this project holds workflow-push permission, and GitHub
hard-rejects any App push that creates or updates a `.github/workflows/*` file. That is a
deliberate boundary — an identity that can rewrite CI is a supply-chain surface — so a
prepared workflow lands here first, in the ordinary pull-request flow, and a maintainer
**promotes** it into place.

## Promoting a staged workflow

```
git mv ci/staged-workflows/<name>.yml .github/workflows/<name>.yml
git commit -m "ci: activate <name> workflow"
git push
```

The push that lands the file under `.github/workflows/` must come from a maintainer's
credential (or a narrowly-scoped promote credential), which is what makes activation a
human's act. Until a file here is promoted it runs nowhere; the staged copy is the
reviewable artifact, not a run.

## Contents

- `assay-qualgen.yml` — live workflow twin with the board-writer Environment
  restriction, plus the classified board push (#2910): the QUALITY.md commit step
  sources `statusgen/pushcred.sh`, preflights the push credential (a dry-run push)
  before the commit and before each retry, and retries only a non-fast-forward
  rejection; an expired, revoked, under-scoped or otherwise refused push fails once
  with its own line and never reads as "main moved". **Pending promotion**
  (`declared-changes.json` mode `pending`); its push step is tested by
  `statusgen/wiring/pushcred_test.go`.
- `assay-statusgen.yml` — live workflow twin whose `model-autoflip` job says could-not-check
  when the forge could not be read, instead of counting 0 and naming a possible crash (#10690).
  The job is red either way. **Pending promotion** (`declared-changes.json` mode `pending`):
  check with `diff -u` that only the exit policy of that job differs from the live file, then copy
  it over the live one and set the mode back to `identical`.
- `evidence-automerge-tests.yml` — offline refusal-classifier, step-shell and poll suites,
  including the errexit status-capture class guard across staged, activation and live
  workflow copies. The live `ci.yml` build-test job already runs all three suites
  through `tools/desk/internal/regression/evidenceautomerge_test.go` on every PR
  and push. This optional standalone workflow is **staged, not live**; promotion
  would add a separate check for changes under those workflow directories or
  `tools/evidence-automerge/`.
- `evidence-automerge.yml` — merges reviewed Evidence pull requests and, once switched on,
  the release App's version pull requests. An older version is **live**. The staged copy
  replaces it: the release App merges instead of the workflow's own token, which `main`'s
  list of who can push keeps out; it also runs on every push to `main`; it merges one at a
  time, retries once, and no longer arms GitHub's auto-merge. **Pending promotion**
  (`declared-changes.json` mode `pending`), and only after the steps under "Activation" in
  `tools/evidence-automerge/README.md`. Then
  `cp ci/staged-workflows/evidence-automerge.yml .github/workflows/evidence-automerge.yml`
  in a maintainer's commit.
- `truth-suite.yml` — the standing truth suite (`docs/test-policy.md` § "Standing truth
  suite"): the test corpus plus the release mutation gate, on a nightly schedule and on manual
  dispatch, reporting three-state. **Already live** — promoted to
  `.github/workflows/truth-suite.yml` on 2026-09-10; a change to it is authored here first
  and re-promoted by a maintainer commit. **Pending promotion (#3292):** the staged twin adds
  `internal/cellop/mutations.json` (the `cellctl` plan/apply guards), and
  `internal/train/mutations.json` and `internal/repin/mutations.json` (the release train's), to the
  `mutation-gate` matrix, which no workflow runs today; it was otherwise byte-identical to the live file when
  staged, and `truth-suite.yml.pending` classifies the difference. Because a `pending` twin is
  no longer compared with live by the drift guard, a change made to the live file on main
  after staging would be silently reverted by a bare copy. So promote it in two steps, in a
  maintainer-credentialled commit: first review the full `diff -u` against live and confirm it
  shows only those three matrix lines, their two comment blocks and two comments on muhar's exit code (anything else is a live change
  made since; re-base the twin on the live file, three-way, before copying), then copy it
  over the live one:
  ```
  diff -u .github/workflows/truth-suite.yml ci/staged-workflows/truth-suite.yml
  cp ci/staged-workflows/truth-suite.yml .github/workflows/truth-suite.yml
  git commit -m "ci: promote truth-suite.yml"
  git push
  ```
  Until then these sweeps run only by hand
  (`cd tools/desk && go run ./cmd/muhar -j 0 -spec internal/cellop/mutations.json`); their
  anchors are still dry-run on every PR by the muhar stale-anchor guard.
- `fleet.yml` — the fleet service's tests (`gofmt`, `go vet`, `go test` with a PostgreSQL service), on path triggers for
  `fleet/`. **New, not live** — a maintainer promotes it to `.github/workflows/fleet.yml`.
- `loopadmin.yml` — the loopadmin module's test job (graph-execution/20): `gofmt`, `go vet`,
  `go test` and the mutation gate (`go run ./mutate`) from `loopadmin/`, on path triggers for the
  module, `spec/loop-admin-runner-v1.md` and `schemas/loop-admin-runner-v1.json`. **Staged, not
  live** — a maintainer promotes it to `.github/workflows/loopadmin.yml`. Until then `ci.yml`'s
  build-test job still builds and vets the module (it discovers every `go.mod`) but runs no tests.
- `workspace.yml` — the shared workspace contract module's job (`spec/cell-workspaces-v1.md`):
  `gofmt`, `go vet`, `go test` and the mutation gates (`muhar -spec mutations.json` and
  `muhar -spec local/mutations.json`, harness built from `tools/desk`) from `workspace/`, on path triggers for the module, its spec, its schema and
  `docs/workspace-callers.md`. **Staged, not live** — a maintainer promotes it to
  `.github/workflows/workspace.yml`. Until then `ci.yml` builds and vets the module, and the desk
  suite runs its tests on every change (`TestWorkspaceModuleSuite` in
  `tools/desk/internal/regression`); only the mutation gate runs nowhere.
- `cellcache-mutate.yml` — the cell Go-cache mutation gate (#3148). Runs
  `python3 internal/cellcache/mutate.py --shard i/3` from `tools/desk` on path triggers for the
  cache, process and launcher packages, and fails on any `MISSED` mutant and on any
  `COULD-NOT-MUTATE` one (a mutant that does not compile, a `file` that escapes the module, a
  stale anchor, a suite timeout). No existing job runs it: a full run takes hours (90 suite
  runs, each capped by the suite limit in `docs/cellctl-go-cache.md`), far past what `ci.yml`'s
  `build-test` job should absorb per PR. That job instead runs the
  `TestMutateGate*` tests, which prove each state the gate reports against a throwaway module.
  **Staged, not live** - a maintainer promotes it (`git mv ci/staged-workflows/cellcache-mutate.yml
  .github/workflows/cellcache-mutate.yml`); until then the gate is run by hand, as
  `docs/cellctl-go-cache.md` ("Mutation gate") says.
- `forge-surface-control.yml` — identical twin of the live forge-surface job, which carries `forgeread/**` in
  both path filters (`pull_request` and `push`) and a step running the shared fact reader's
  controls (the module's tests, the ambient-token rule over `forgeread/`, the lower-layer scope
  check, statusgen's import-path guard), and notes that `forge-ban.sh` exits non-zero on a
  `forgeread` site. Its statusgen tests are in `statusgen/wiring`.
  The same maintainer commit applied the forgeread part of the `assay-statusgen.yml`
  staged change to the live file: the `forgeread/**` path filters, and the base-tree archive that
  carries the sibling module, without which the corroboration guard cannot build a base that
  already has `forgeread/`. The rest of that staged change (the hourly `reconcile` job and the
  board-writer Environment) was promoted with it, as described below.
- `release-train.yml` — starts `release.yml` by itself when a release is due. The rules are in
  `tools/desk/internal/train/due.go`; a person still approves every release. **Staged, not
  live.** It goes live together with `tools/release/release-train.yml.patch`, which makes
  `release.yml` wait for the smoke test before it asks for approval, and name the person who
  approved. After the approval it asks the standing orders once more, so that an order that was
  merged meanwhile holds the release too. The patch also puts the reader of the standing orders (`orders-check`) into the
  linux-amd64 desk tools, because the house merges no pins without it.
  Without that patch the train starts nothing. A maintainer promotes both:
  ```
  git apply tools/release/release-train.yml.patch
  git mv ci/staged-workflows/release-train.yml .github/workflows/release-train.yml
  git rm ci/staged-workflows/release-train.yml.pending
  git commit -m "ci: activate the release train" -- .github/workflows ci/staged-workflows
  git push
  ```
  It then stands still until the repository variable `ASSAY_RELEASE_TRAIN` is `on`. Any other
  value stops it again. Before switching it on, check that the environment `release` accepts
  deployments only from `main` and from protected `v*` tags.
- `gremlins-daily.yml` — the daily Gremlins mutation sweep (#2647) over the desk tools'
  muhar-spec packages (`tools/gremlins/run.sh`). **Discovery, never a gate**: surviving
  mutants go to the job summary and the uploaded JSON artifact as leads, and survivors in
  code no muhar spec covers are listed as candidate guards with file:line. The job fails
  only when the sweep itself broke (install or pin check, a Gremlins failure, a package red
  in the mutant copy layout, or no evidence at all). Daily cron at 03:43 UTC plus
  `workflow_dispatch`, `contents: read`, one concurrency group, an estimated 60 to 80 runner-minutes a
  day on the 2-CPU public runner. See `tools/gremlins/README.md`. **Staged, not live** —
  a maintainer promotes it:
  ```
  git mv ci/staged-workflows/gremlins-daily.yml .github/workflows/gremlins-daily.yml
  git commit -m "ci: activate gremlins-daily.yml"
  git push
  ```
- `go-analysis-debt-report.yml` — the weekly Go analysis debt report (#7421). The
  pull-request `go-lint` gate compares each head with its merge base and fails only on what
  the head adds, so main's existing findings no longer show on pull requests; this job lists
  them. It runs `./actions/go-analysis` with `mode: report` on main only, exits 0 on any
  complete scan whatever it found, and fails only when the scan could not complete.
  **Reporting, never a gate**: it must not become a required check. Weekly cron at 04:29 UTC
  on Mondays plus `workflow_dispatch`, `contents: read`, one concurrency group, writes
  nothing to the repository. `go-analysis-debt-report.yml.pending` classifies it. **Staged,
  not live** — a maintainer promotes it:
  ```
  git mv ci/staged-workflows/go-analysis-debt-report.yml .github/workflows/go-analysis-debt-report.yml
  git rm ci/staged-workflows/go-analysis-debt-report.yml.pending
  git commit -m "ci: activate go-analysis-debt-report.yml"
  git push
  ```
- `winparity.yml` — the Windows-build ↔ Makefile target-parity gate (#665). Runs
  `cd tools/winparity && go run . --root ../..` on the self-hosted `medici-builder-public` runner
  (hand-installed Go, no `make`), asserting that `scripts/build-windows.ps1`'s declared target set
  equals the root `Makefile`'s `.PHONY` set — so a target added on one side and not the other
  reddens rather than shipping a Windows build that fell behind the Unix target set. The Windows
  script runs the same `tools/winparity` guard as a preflight; this leg is the Linux-CI half, so a
  Makefile-only edit (the change that never runs the Windows script) is still caught. Promote it to
  `.github/workflows/winparity.yml` to activate.
- `windows-ci-leg.yml` — **retired** (#4106), with the live `.github/workflows/windows-ci-leg.yml`,
  `celllaunch-windows.yml`, `git-maintenance-windows.yml` and
  `scripts/windows-bootstrap-hashcheck-smoke.ps1`. Every CI job that needed a native Windows runner
  is gone, and so are the other jobs that lived in that file. Nothing in CI now executes on native
  Windows: not the desk suite, the `statusgen --lint`/`--version` smoke, the Windows PowerShell 5.1
  parse check, or the bootstrap's runtime sha256 refusal of a tampered download. What remains
  runs on Linux: the Windows release assets are still cross-compiled and checksummed in
  `release.yml`, `ci.yml`'s `desk-platform-compile` job vets the desk tools and compiles their
  test binaries for `windows/amd64` without running them, `winparity.yml` (above) still guards the Windows build's target set, and
  `TestPS1EncodingIs51Safe` in `tools/desk/internal/deskkit` (run by `ci.yml`'s build-test job)
  still fails any `*.ps1` carrying a byte above 0x7F without a UTF-8 BOM. That byte scan is not a
  parser: any other 5.1-only parse error is no longer caught by CI.
- `release-on-merge.yml` — the "release by merge" merge-detector (iso-9001/07). **New,
  pending promotion.** On `push: branches: [main]` it detects that the pushed commit is the
  merge of a release PR (title `release: vX.Y.Z` + a `RELEASE: vX.Y.Z` body line, merged with
  `merge_commit_sha` == the pushed commit), mints a release-cutter App token, and creates
  `refs/tags/assay/vX.Y.Z` then `refs/tags/vX.Y.Z` at the merge commit via the git-data API. The
  plain `vX.Y.Z` tag — created by an App installation token, a distinct identity — triggers
  `release.yml`'s `push: tags: ['v*']` build; a GITHUB_TOKEN-created tag would NOT (GitHub's
  recursion guard). This job's own GITHUB_TOKEN stays read-only. **Prerequisite (repo-admin
  act):** a release-cutter GitHub App (contents:write; no workflows/actions/administration
  write) with its key wired as the Actions secrets `RELEASE_APP_ID` / `RELEASE_APP_PRIVATE_KEY`
  (a human may instead point these at the existing board-writer App's `BOARD_APP_*`). **Not with the
  key of the App that merges Evidence:** `evidence-automerge.yml` uses the same two names, and there
  they may exist only in the Environment `release-app`. Promote it:
  ```
  git mv ci/staged-workflows/release-on-merge.yml .github/workflows/release-on-merge.yml
  git commit -m "ci: activate release-on-merge.yml"
  git push
  ```
- `release.yml` — an identical twin of the live `.github/workflows/release.yml`.
  One approved `release` job owns image pushes, tag creation and GitHub release
  publication on the dedicated Docker-capable release runner. The former
  `docker-publish.yml` workflow and its pending companion are retired. Changes
  to the twin and live workflow must land together through the maintainer lane.
  The separate `release-on-merge.yml` above remains inactive.
- `assay-statusgen.yml`, `verify-gate-open.yml` and `verify-gate-close.yml` — the board workflows for
  the rebuilt statusgen. Twins of the live files, identical except where an entry above says
  **Pending promotion**:
  [the runsheet](../../docs/runsheets/reconcile-lane-hunk.md) says what a maintainer has to set for them.
  - **Reads.** statusgen reads the forge through deskread alone, with the job's own token, whose
    rights each job spells out: `contents`, `issues` and `pull-requests`, read only. No job hands
    deskread a token that can write. A kind of read that fails as a whole ends the job red with exit
    2, and each job says how many requests its reads took.
  - **Lint.** The job `statusgen-lint` runs on every pull request, with no filter on paths, so that a
    ruleset can require it. The slow tests of the jobs run inside it, only when the tool or its
    workflows change.
  - **Guards.** `corroborate` runs statusgen built from the base commit, for `--corroborate` and
    `--decision-gate`.
  - **Board.** `regen` writes STATUS.md and the status history on main. `reconcile` records every hour
    what landed and which briefs a person signed off, and pushes one commit to main itself,
    fast-forward only, with no pull request. Three more ticks an hour ask one question first (`due`)
    and go on only when a sign-off card was closed, so a yes shows within about a quarter of an hour.
    `model-autoflip` only lists what it would close until the repository variable
    `ASSAY_AUTOFLIP_CLOSES` is `true`; `ASSAY_AUTOFLIP_STUCK_FAILS=true` makes it fail on a brief that
    it had to leave open. In both, a lint problem keeps only the brief it is about off main and the
    job summary names that brief; the rest lands (`statusgen/landing.sh`). A problem that may be of
    any brief, or a source that could not be read, lands nothing, and the job is red. So does a commit
    that does more than add records and bring the tables up to date. In a stream whose table is still
    kept by hand, a problem of one brief leaves out every brief of that stream.
  - **Sign-off.** `verify-gate-open` lets the board-writer App open a card for each brief that a
    person's yes would finish. The gate counts a close on no other card. `verify-gate-close` answers
    on the card: the close counts and the board job will record it, or why it does not. It holds no
    credential of the App, because anybody who may close an issue can start it.
  - **Who may write main.** Only a job that starts on a push to main or a version tag, on the clock,
    or by hand (`TestOnlyMainAndTheClockReachMain`).
  - **Pushes.** Every push goes through `statusgen/pushcred.sh`: a trial push before the commit, a
    retry only when main moved, and one clear line for a credential that does not work.
  - **Tests.** `statusgen/wiring` runs the jobs' own texts: `boardjob_test.go` every job from start
    to end with the real statusgen against a forge that answers, refuses or is used up;
    `reconcilejob_test.go` the reconcile with a list of edits that each must turn a test red;
    `pushcred_test.go` the pushes. A job that mints the App token must be isolated from what an
    earlier job left on the runner; `regen` and `model-autoflip` are exempt, and that list may only
    shrink.

- `main-rerun.yml` — the checks of delivered briefs, run again on main every night. Identical
  twin of the live file. It runs on GitHub's own machines (`ubuntu-24.04`), because
  `medici-builder-public` lets no process make a user namespace and every check needs one. With the
  rebuilt statusgen a pass on record no longer goes stale when a file that its check reads changes;
  this job finds out instead whether the check still passes.
  - **What it runs.** For each brief that is implemented, verified or done and not archived, every
    check whose last answer at its present text is a pass, in statusgen's closed sandbox: no network,
    no file of the machine but its system folders, no variable of the job. statusgen decides which
    checks need more than that, such as a login, a cluster, another machine or a person.
  - **What it says.** A check that does not pass is run once more, and then on the same machine at the
    commit where it passed last. If it passes there, main broke it: the job is red and names it with its
    brief in the job summary and as an error (GitHub shows at most 10 errors a step; the summary has
    all). One that was not reached in time is red too. Every night names it again until it is
    repaired. If it does not pass there either, the cause is outside this repository, mostly a
    program that the machine lacks: the summary lists it with both reasons, beside what else was left out.
  - **What it may do.** Read this repository. It writes no record, no state, no issue and no comment.
  - **Time.** Twenty parts, ten at once, each up to four hours of checks. By the times on record all
    checks together take about 46 hours of one machine, so a part needs about two and a half hours and
    the night about five. A check without a time on record counts as 30 seconds. Set the number of parts
    by what the first nights show. GitHub ends a job after six hours, and bills none for a public repository.
  - **What it needs.** The converted records: without passes on record the job is red.
    The machine must let statusgen make user and network namespaces; where it does not, the job is red
    at once and says so. On `ubuntu-24.04` an AppArmor profile allows it for two programs in a folder
    that only root can write, statusgen and the `unshare` that tries it first; the setting for the whole
    machine stays as it is, as in the job `statusgen-sandbox` of `ci.yml`. Of the 14 GB of disk that
    such a machine promises, what the checks share takes about 3 and the largest check about 4. The first runs name
    checks that the switch itself broke: two dozen read the text of a brief, a stream's README or
    STATUS.md, whose tables look different now. Repair those first.
  - **Tests.** `python3 -I .github/scripts/main-rerun.test.py`, with planted faults; `statusgen/wiring` runs it
    with `--cases`, without them.

## Declared changes and drift guard

`declared-changes.json` inventories every staged YAML file. `identical` means no
pending change: the file must equal its live counterpart byte for byte. `pending`
classifies an intentional proposal documented above; its promotion requires a
separate review of the full `diff -u` against live. Pending proposals are excluded
from the parity check, rather than certified as drift-free or activated here.
The manifest records the sibling scope decisions, without pinning unrelated bases.

`go test ./internal/deskkit -run '^TestStagedDrift'` from `tools/desk` checks every
staged YAML has a classification and every identical twin equals live. New staged
files require explicit classification: either a manifest entry or a nonempty
`<filename>.pending` companion stating the proposal and pending promotion, which
lets parallel proposals avoid editing one shared inventory. A manifest entry takes
precedence over a companion, so a parity twin cannot be exempted by adding one. A
companion whose YAML file is gone, a manifest entry with no staged file, an empty
pending reason and an unknown mode each fail the guard.
The existing unconditional `ci.yml`
build-test job runs this guard on every PR and main push.

## Release image ownership and one approval

The live `release.yml` and its identical staged twin build binary artifacts
first, then use one protected `release` job to build/check/push all nine images
and publish the immutable GitHub release. The job holds `contents: write` and
`packages: write` behind one `release` Environment approval, plus `id-token: write`
and `attestations: write` for the SLSA build-provenance attestation it makes over
every published asset before the tag is written; it publishes the Sigstore bundle
beside each asset as `<asset>.sigstore.json` and refuses to publish a release
missing one (`tools/release/bundles.py`). No other job holds either permission. It serializes on
the normalized umbrella version before registry absence checks; image and
reference validation finish before the tag or GitHub release is written.

The old reusable `docker-publish.yml` is retired, so it cannot create a second
approval or an independent image-publication route. Consumers never dispatch an
image build. `release-on-merge.yml` is dropped (DR-release-by-merge) and is not activated.
An already-published immutable release cannot acquire metadata later; use a
complete later release and never move or reuse a published version.

When changing this twin, update `.github/workflows/release.yml` in the same
reviewed maintainer commit. The drift guard requires them to remain identical.
