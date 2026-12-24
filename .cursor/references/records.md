<!-- GENERATED from plugins/assay/references/records.md by deskinstall --harness cursor. Do not edit. -->
# Streams that keep records

<!-- assay:harnesslint non-matrix-reference — harness-neutral description of the record files statusgen writes and what each role does with them, not a per-harness capability binding -->

A stream keeps records when the directory `docs/streams/<stream>/records/` exists. There,
statusgen writes one small file for each delivery, run, approval and change of state, and derives
the board from those files. In such a stream this page replaces every instruction in a role skill
to fill an Evidence table, write an outcome record, or edit a row or a cell. Every other rule of
the role stays: who may act, what must be independent, and where a change may be pushed.

A stream without that directory works as the role skills describe.

## What nobody writes by hand

- A file under `records/`. Only statusgen makes one. It is never edited or removed; a mistake is
  corrected by a new record.
- The brief table in the stream README, and `STATUS.md`. The board job on main renders both.
- A result, a date or a runner, anywhere in the brief.

## Author

- The checks are the `checks:` list in the brief's frontmatter: `id`, `class`, `run` and
  `expect`, or `target` with the question when a person or a model answers. Write no Verify or Evidence table.
- `files:` in the frontmatter lists what the brief may change.
- A pass counts only for a check as it is worded now. Changing a check of a delivered brief needs
  a second person's approval, and the check runs again.
- Run `statusgen --root . --lint` before the pull request.

## Worker

- The pull request carries `Brief: <stream>/<NN>`, as before. statusgen records the delivery and
  the move to `implemented` after the merge. Add no record and no status to the branch.

## Reviewer

- A pull request that edits or removes a file under `records/` is sent back. One that adds a file
  there is admitted only from a tool that lands records: the scheduled reconcile, the verifier's
  landing, or a sign-off job.
- Any change between the markers of the stream README's brief table is sent back, unless it comes
  from the reconcile branch. The exceptions for single rows are for streams without records.

## Verifier

1. In the admitted home, with nothing changed, run
   `deskdispatch --run-checks --root <home> --brief <path>`. It starts `statusgen verifyrun` with
   the model, the tier and the person that the admission states. Do not set these yourself: a
   record that names another tier is refused. `--rows <ids>` runs some of the checks. The token in
   use must be the verifier role's, because the record names its account.
   On a host without a working sandbox, add
   `--sandbox container --image <repository>@sha256:<digest>`; the opening and closing steps
   around a container run are for streams without records.
2. It prints `record: <path>` and `VERIFY: PASS`, `FAIL` or `UNKNOWN`. UNKNOWN is a blocked run. It
   is never a pass.
3. Move the record file out of the home, unchanged, and land it with
   `deskevidence <owner/repo> <branch> --run-record <absolute path> --root <home>`. The record is
   the evidence and the outcome in one, so no outcome record follows. Where a direct push to main
   is not allowed, the draft pull request lane of the role skill applies as it stands.
4. A record that is refused is not edited. Repair the cause and run the checks again.
5. `deskevidence flip` moves a brief to `verified` when statusgen agrees that it may. A guarded
   brief needs a run admitted with `--tier strong`, for a model that is strong. That
   is the second run the role skill describes. Its human comes after it.
6. Closing the sign-off card is the person's yes. A question that the card marks for a typed answer
   needs that person's own comment first; a close without it approves nothing. Never write, edit or
   suggest as done an answer for them.

`statusgen decisions` shows where each brief stands, what holds it, and whose turn it is. A brief
with an open hold cannot pass `implemented`: report the reason of the hold and do not try again.
