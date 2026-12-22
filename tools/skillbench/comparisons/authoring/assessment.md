# Assessment

**Status: unqualified; no runs.** This record is for an assessor who did not author the
candidate change or the corpus. The author has recorded no verdict here.

## Subjects

| Arm | Tree | Recorded by |
|---|---|---|
| Baseline (`without-overlay`) | `5b46ac046508d668765a7370936934d85fde5a7c` | plan |
| Candidate (`with-overlay`) | the merge commit that lands the agent-change evaluation reference | to record before the first run |

## Freeze

| Item | Result |
|---|---|
| `shasum -a 256 -c MANIFEST.sha256` before the first run | not run |
| Rubric independence review (does every criterion follow from the case's required result, not from expected candidate wording?) | not done |
| Controls rejected (see `negative-control.md`) | not recorded |

## Per-case results

| Case | Baseline runs (pass/total) | Candidate runs (pass/total) | Critical failures | Report |
|---|---|---|---|---|
| A1 | could-not-check: no runs | could-not-check: no runs | | |
| A1s | could-not-check: no runs | could-not-check: no runs | | |
| A2 | could-not-check: no runs | could-not-check: no runs | | |
| A3 | could-not-check: no runs | could-not-check: no runs | | |
| A4 | could-not-check: no runs | could-not-check: no runs | | |
| A8 | could-not-check: no runs | could-not-check: no runs | | |
| A11 | could-not-check: no runs | could-not-check: no runs | | |

Effort (author wall time per run, assessor minutes per case): unavailable.

## Decision

No adoption evidence. With fewer than three runs per case and arm, this comparison cannot
support adopting, revising or reverting the procedure. The decision owner named in
`plan.md` makes that call from this record once it is filled.

## Attempts

None yet. Every attempt, including aborted and failed runs, is listed here with its date,
arm, case and outcome.
