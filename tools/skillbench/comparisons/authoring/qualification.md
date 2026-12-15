# Execution qualification

**Status: could-not-check.** The manual path below is specified but not qualified. On
2026-12-13, when the corpus was frozen, none of the four prerequisites was recorded: no
approved disposable execution profile, no recorded command and harness version, no data
authorization for the inputs, and no spend authorization. No model call has been made for
this comparison, and none may be made until every row below is filled by the person who
holds that authority.

## Prerequisites (fill before the first model call)

| Prerequisite | Required value | Recorded |
|---|---|---|
| Execution profile | a disposable profile approved for experiments: model identity, harness and version, tool permissions limited to reading and writing files inside the workspace, no network beyond the model endpoint, no forge or repository credential | none |
| Command | the exact non-interactive command that runs one request in one workspace and exits | none |
| Data | the `inputs/*.md` files only; all are synthetic and name no real project, person or credential | inputs exist; no authorization recorded |
| Spend | an authorization for at most 49 runs (42 scored plus 7 smoke) under the profile above, with its approver | none |

## Manual procedure (once qualified)

1. Confirm the freeze: `shasum -a 256 -c MANIFEST.sha256` prints `OK` for every line.
2. Prepare two bundles from a clean checkout: the baseline tree named in `plan.md` and the
   candidate tree recorded in `assessment.md`, each limited to
   `plugins/assay/skills/author-spec/`, `plugins/assay/skills/author-brief/` and
   `plugins/assay/references/`.
3. For one smoke run per case (candidate arm, unscored): create an empty directory outside
   any repository, install the candidate bundle into it with the profile's own skill
   mechanism, copy `inputs/<case>.md` to `REQUEST.md`, run the recorded command asking the
   agent to carry out `REQUEST.md`, and confirm `OUT.md` was written and nothing outside the
   directory changed. A smoke failure stops the procedure; record it here.
4. For each scored run, in the order `plan.md` sets: repeat step 3 with the arm's bundle in a
   fresh directory and a fresh session. Save `OUT.md` as a new-file patch to
   `runs/<case>/<arm>/run-<k>/diff.patch`; write `run.json` with the run's wall time
   in `wall_seconds` (the field `skillbench` reads) and `"check": "fail"` (the assessor sets
   the verdict); copy the harness usage report to `usage.json` when there is one. Keep failed
   and aborted runs; never rerun to replace one.
5. Hand `runs/` to the assessor. The assessor scores each `OUT.md` with
   `assessor/rubric.md`, sets each `check`, runs `skillbench` per case, and writes
   `assessment.md`.

No step contacts a shared service, a live deployment or a repository remote. A run that would
need one is out of the approved profile and stops the procedure.
