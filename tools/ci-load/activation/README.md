# Activation — per-push CI fan-out

The two `*.yml` files in this directory are changed copies of workflows that live in
`.github/workflows/`. They are **staged, not active**: GitHub runs workflows only from
`.github/workflows/`, so nothing here runs until a person copies it there. The identity
that wrote the change does not hold the `workflows` permission.

`ci-load.diff` is the whole difference between the two and the live files. Read it, but
apply the files. Check 8 of `desk-supervision/09` fails when the live file has moved on and
the staged copy was not rebuilt from it.

## What the change is

| File | Change |
|---|---|
| `plugin-drift.yml` | `paths-ignore` on the `pull_request` leg only, for `docs/**`, `changelog/**`, `CHANGELOG.md` and `STATUS.md`. The `push: main` leg keeps no filter: it is the one that must look again when nothing in the repository changed |
| `assay-qualgen.yml` | `cancel-in-progress` goes from `false` to `${{ github.event_name == 'pull_request' }}`. The `main` job that writes QUALITY.md stays uncancellable; a superseded pull-request render, which discards its output, is cancelled. The copy also carries the classified board push (#2910) of its `ci/staged-workflows/` twin, so copying it cannot bring back a push loop that reads an expired credential as a moved main |

Neither changes what a workflow checks. What they save, measured on 2026-12-30:

- 51 of the last 100 pull requests changed only documentation or changelog files, so about
  half of the `plugin-drift` pull-request runs could not have found anything.
- 23 of the 93 `assay-qualgen` pull-request runs since 2026-08-30 were still waiting or
  running when a newer run started on the same branch. The median run takes 1.5 minutes, so
  this saving is small.

## The rules these edits are held to

**No required check sits behind a filter.** The rulesets require `leak-sweep`, `build-test`
and `changelog`. GitHub reports nothing for a workflow that a filter skipped, so a required
check in it would stay pending and the pull request could not merge. `plugin-drift.yml` has
one job, `paired-versions`, and it is not required. If it becomes required, its filter goes.
`python3 tools/ci-load/pathsemantics.py` refuses a staged file that breaks this rule.

**No security or leak workflow gains a filter.** `leaksweep-control.yml` and
`leaksweep-pattern.yml` are not in this directory.

**A job that writes to `main` is never cancelled.** That is why the cancel in
`assay-qualgen.yml` depends on the event.

## Landing it — a person's act

The two are independent. Each can be landed, and reverted, without the other.

```sh
cp tools/ci-load/activation/plugin-drift.yml  .github/workflows/plugin-drift.yml
cp tools/ci-load/activation/assay-qualgen.yml .github/workflows/assay-qualgen.yml
```

Run these first. The first must end in `PASS`:

```sh
# No required check is behind a filter, and the filter skips only what it should.
python3 tools/ci-load/pathsemantics.py

# The required checks. The list must not hold paired-versions, the job of plugin-drift.yml.
gh api repos/medici-finance/assay/rules/branches/main \
  --jq '.[]|select(.type=="required_status_checks")|.parameters.required_status_checks[].context'
```

After the copy, a pull request that changes only files under `docs/` has no
`plugin-drift/pull_request` run and still has `leak-sweep`, `build-test` and `changelog`.
To undo it, revert the commit. Nothing here keeps state.

## What was here before

- **`ci.yml`** was removed (#10207). Its `docs/**` filter came before `build-test` was a
  required check. Landed today, it would leave a docs-only pull request without that check
  and unmergeable, and it would skip tests that read `docs/`. The two parts that still held
  are live: `push` runs on `main` only and skips `STATUS.md`, and a superseded pull-request
  run is cancelled. The live file's `scope` job decides what a docs-only pull request runs.
- **`evidence-automerge.yml`** was removed (#10207). The poll in
  `ci/board-writer-migration/README.md` replaced it.
- **`assay-statusgen.yml`** was removed earlier. It called the statusgen from before the
  rebuild; `ci/staged-workflows/assay-statusgen.yml` is the one to edit.

## What was deliberately not done

- **The `statusgen-board` lint job stays on the self-hosted pool.** `changelog-check.yml`
  moved to `ubuntu-latest` in #3939; this directory never staged a runner move.
- **`verify-gate-open.yml` gets no `paths:` filter.** It opens the sign-off issue for a
  verified brief, and a missed issue is a brief that never reaches its gate. Whoever owns
  the verify lane decides that.
