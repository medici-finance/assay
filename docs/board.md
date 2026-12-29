# The Awaiting board: who moves what

`statusgen` renders the `## Awaiting verification / review` section of `STATUS.md` from every brief at
`implemented` or `verified`. Each brief stands in exactly one bucket, every bucket has one owner, and
every row names the next act. The rules are one table in `statusgen/board/wait.go`; the first row that
fits wins. It decides from the tree and, where one was made, the read of the forge. `statusgen
decisions` prints the same answers as JSON, with the kind of each act.

## The buckets

| Bucket | Owner | Holds |
|---|---|---|
| only a person | driver | something no agent may do and no yes on a card settles: a person has to do it, answer it or lift a hold |
| human gate | driver | everything is there but the person's yes: close the sign-off card, answer the questions on it, or type the approval |
| implementer rework | worker | a check that failed and nothing that says what blocks it; a blocker in the implementation or in the check itself, with the issue that carries the fix; or a card that a person sent back |
| environment-blocked | operator | a check that needs a place no offline runner has, or a blocker of kind `environment` |
| runner-pending | CI or the verify runner | the auto-flip of a `gate: model` brief, or checks that run offline without anybody |
| desk-actionable | verify-desk | a check only a judge can settle, a hold nobody explained, a failure of checks that were reworded since, evidence that has to be gathered, or anything else |
| could-not-check | verify-desk | a brief whose page or records cannot be read, so nobody can tell whose move it is |
| shelved | nobody | the stream is paused or parked |

The headline counts the briefs per owner. An empty bucket is still shown, so an empty queue reads
differently from a missing one.

## What the order means

- **A yes comes last.** A brief reaches the human gate only when nothing else is missing. A yes before
  that would finish nothing.
- **The board asks what the card asks.** Both read the same function of the gate, so a brief waits for a
  person here exactly when its card does.
- **A blocker stands until the check passes.** A run that fails or is held names what blocked it. A later
  pass of the same check on landed code ends it; the date does not.
- **A failure is an answer.** A run in which a check failed has failed, whatever the run calls itself, and
  is never shown as could-not-check. Where nothing says what blocks it, the row names the failed checks and
  is the worker's: the work is wrong, or the check is. The failure is over once each of those checks has
  passed. A failed check that the brief no longer has is out of the way once a later run has passed all
  the others. A sign-off from before stays, with the run beside it.
- **A hold is not a failure.** After a hold that nobody explained, running the check again only repeats
  it. The desk explains it first.
- **A person's own act** (`human-action`) needs an issue or a line that says it was done. Until then it is
  the driver's; after it, the desk runs the checks again.

## When something could not be read

A brief whose own page or records cannot be read is could-not-check, and the row names the file. If a failed
check or a blocker is known all the same, the row shows that first and then the file.

A question that only the forge can answer is could-not-check when the forge was not read, or its list
was cut off. The row says so, and the brief is never moved on. The board job reads the forge; a run at
the desk needs `--forge` or `--forge-snapshot`.
